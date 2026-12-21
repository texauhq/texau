package services

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/pkg/semantic_formatter"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

const (
	MaxCSVCols       = 100
	MaxUploadCSVCols = 1000
	MaxFileSize      = 10 * 1024 * 1024 // 10MB
)

const maxCSVImportSSERowIDs = 1000

// isRowEmptyForMappings reports whether all mapped CSV columns in record are empty or whitespace.
func isRowEmptyForMappings(record []string, mappedIndices []int) bool {
	for _, idx := range mappedIndices {
		if idx >= 0 && idx < len(record) && strings.TrimSpace(record[idx]) != "" {
			return false
		}
	}
	return true
}

// Embeddings cache for CSV import
var (
	embeddingsCache     []semantic_formatter.EmbeddingData
	embeddingsCacheOnce sync.Once
	embeddingsCacheErr  error
)

// loadEmbeddingsForImport loads semantic type embeddings from embedded data with caching
func loadEmbeddingsForImport() ([]semantic_formatter.EmbeddingData, error) {
	embeddingsCacheOnce.Do(func() {
		embeddings, err := semantic_formatter.LoadEmbeddings()
		if err != nil {
			embeddingsCacheErr = fmt.Errorf("failed to load embedded embeddings: %w", err)
			return
		}
		embeddingsCache = embeddings
	})

	if embeddingsCacheErr != nil {
		return nil, embeddingsCacheErr
	}

	return embeddingsCache, nil
}

// detectAndConvertEncoding detects the character encoding of CSV data and converts it to UTF-8
// This handles CSV files exported from Excel/Windows systems that use Windows-1252 or ISO-8859-1 encoding
func detectAndConvertEncoding(data []byte) ([]byte, error) {
	// If data is already valid UTF-8, return as-is
	if utf8.Valid(data) {
		return data, nil
	}

	// List of encodings to try, in order of likelihood for CSV files
	// Windows-1252 is the most common for Excel exports on Windows
	encodings := []encoding.Encoding{
		charmap.Windows1252, // Most common for Excel/Windows
		charmap.ISO8859_1,   // Latin-1, common in older systems
		charmap.CodePage437, // Original IBM PC character set
		unicode.UTF8,        // Should already be checked above, but include for completeness
	}

	// Try each encoding
	for _, enc := range encodings {
		decoder := enc.NewDecoder()
		result, err := decoder.Bytes(data)
		if err != nil {
			continue
		}

		// Check if the result is valid UTF-8
		if utf8.Valid(result) {
			return result, nil
		}
	}

	// If all else fails, try to sanitize by replacing invalid UTF-8 sequences
	// This is a last resort that will lose some data but prevent crashes
	reader := transform.NewReader(bytes.NewReader(data), unicode.UTF8.NewDecoder())
	sanitized, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to sanitize encoding: %w", err)
	}

	return sanitized, nil
}

// ValidateAndUploadCSV validates and uploads a CSV file to S3
func (s *service) ValidateAndUploadCSV(ctx context.Context, fileBuffer []byte, filename string, mimetype string, workspaceID string, maxRows int) (*responses.UploadCSVResponse, error) {
	// Enforce plan-level file size and workspace storage caps when an entitlement snapshot exists.
	if ent, eErr := s.getWorkspaceEntitlement(ctx, workspaceID); eErr == nil && ent != nil && !ent.IsSelfHost() {
		if ent.MaxFileUploadBytes != nil && *ent.MaxFileUploadBytes > 0 && len(fileBuffer) > *ent.MaxFileUploadBytes {
			return nil, backenderr.NewPlanLimitError(
				backenderr.CodeUploadLimitExceeded,
				fmt.Sprintf("file size exceeds plan upload limit (%d bytes)", *ent.MaxFileUploadBytes),
				int64(*ent.MaxFileUploadBytes),
				int64(len(fileBuffer)),
			)
		}
		if ent.MaxWorkspaceStorageBytes != nil && *ent.MaxWorkspaceStorageBytes > 0 && s.redisClient != nil {
			s3Key := workspaceS3BytesRedisKey(workspaceID)
			raw, rErr := s.redisClient.Get(ctx, s3Key)
			if rErr != nil {
				if errors.Is(rErr, redis.Nil) {
					s.logger.WithFields(ctx, map[string]interface{}{"workspace_id": workspaceID}).Debug("S3 byte meter key missing in Redis; failing open until hourly meter runs")
				} else {
					s.logger.WithError(ctx, rErr).WithFields(map[string]interface{}{"workspace_id": workspaceID}).Warn("Failed to read S3 byte meter from Redis; failing open")
				}
			} else if raw != "" {
				usedBytes, pErr := strconv.ParseInt(raw, 10, 64)
				if pErr != nil {
					s.logger.WithError(ctx, pErr).WithFields(map[string]interface{}{"workspace_id": workspaceID, "raw": raw}).Warn("Malformed S3 byte meter value in Redis; failing open")
				} else if usedBytes+int64(len(fileBuffer)) > *ent.MaxWorkspaceStorageBytes {
					return nil, backenderr.NewPlanLimitError(
						backenderr.CodeLimitStorageBytes,
						"workspace storage limit reached. Delete unused files or upgrade your plan.",
						*ent.MaxWorkspaceStorageBytes,
						usedBytes,
					)
				}
			}
		}
	}

	// Validate MIME type
	allowedMimeTypes := []string{"text/csv", "application/vnd.ms-excel"}
	validMime := false
	for _, allowed := range allowedMimeTypes {
		if mimetype == allowed {
			validMime = true
			break
		}
	}
	if !validMime {
		return nil, backenderr.NewValidationError("invalid file type. Only CSV files are allowed", nil)
	}

	// Binary check - check for null bytes in sample
	sampleSize := 300
	if len(fileBuffer) < sampleSize {
		sampleSize = len(fileBuffer)
	}
	sampleChunk := string(fileBuffer[:sampleSize])
	if strings.Contains(sampleChunk, "\x00") {
		return nil, backenderr.NewValidationError("invalid file. Expected text-based CSV format", nil)
	}

	// Detect and convert encoding to UTF-8
	utf8Data, err := detectAndConvertEncoding(fileBuffer)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to auto-detect encoding, using original data")
		utf8Data = fileBuffer
	}

	// Parse CSV
	reader := csv.NewReader(bytes.NewReader(utf8Data))
	reader.TrimLeadingSpace = true

	// Read headers
	headers, err := reader.Read()
	if err != nil {
		return nil, backenderr.NewValidationError("failed to read CSV headers", nil)
	}

	// Validate headers
	if len(headers) == 0 {
		return nil, backenderr.NewValidationError("no headers found", nil)
	}
	if len(headers) > MaxUploadCSVCols {
		return nil, backenderr.NewValidationError(fmt.Sprintf("too many columns (max: %d)", MaxUploadCSVCols), nil)
	}

	// Trim headers and check for empty
	for i := range headers {
		headers[i] = strings.TrimSpace(headers[i])
		if headers[i] == "" {
			return nil, backenderr.NewValidationError("column headers cannot be empty or contain only whitespace", nil)
		}
	}

	// Check for duplicate headers (case-insensitive)
	headerMap := make(map[string]bool)
	var duplicates []string
	for _, header := range headers {
		lowerHeader := strings.ToLower(header)
		if headerMap[lowerHeader] {
			duplicates = append(duplicates, header)
		}
		headerMap[lowerHeader] = true
	}
	if len(duplicates) > 0 {
		return nil, backenderr.NewConflictError(fmt.Sprintf("duplicate columns: %s", strings.Join(duplicates, ", ")), nil)
	}

	// Count rows, validate data, and collect sample rows
	rowCount := 0
	invalidCharPattern := regexp.MustCompile("[\x00-\x08\x0E-\x1F]")
	const maxSampleRows = 10
	var sampleRows []map[string]string

	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, backenderr.NewValidationError("error reading CSV", nil)
		}

		// Check for invalid characters in row data
		for _, cell := range row {
			if invalidCharPattern.MatchString(cell) {
				return nil, backenderr.NewValidationError("invalid characters found in CSV data", nil)
			}
		}

		// Collect first 10 rows as sample data for datatype detection
		if len(sampleRows) < maxSampleRows {
			sampleRow := make(map[string]string)
			for i, header := range headers {
				if i < len(row) {
					sampleRow[header] = strings.TrimSpace(row[i])
				} else {
					sampleRow[header] = ""
				}
			}
			sampleRows = append(sampleRows, sampleRow)
		}

		rowCount++
		if rowCount > maxRows {
			return nil, backenderr.NewForbiddenError(fmt.Sprintf("row limit exceeded (max: %d)", maxRows), nil)
		}
	}

	// Generate S3 key
	now := time.Now()
	uuidStr := uuid.Must(uuid.NewV7()).String()
	fileID := fmt.Sprintf("%s/%s/%s_%s", workspaceID, now.Format("06/01/02"), uuidStr[len(uuidStr)-4:], filename)

	// Upload to S3
	if err := s.s3Client.Upload(ctx, fileID, fileBuffer, "text/csv"); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to upload CSV to S3")
		return nil, fmt.Errorf("failed to upload file")
	}

	// Best-effort bump cached S3 byte total atomically so parallel uploads before the hourly meter run are reflected.
	if s.redisClient != nil && workspaceID != "" {
		s3Key := workspaceS3BytesRedisKey(workspaceID)
		if rawClient := s.redisClient.GetRawClient(); rawClient != nil {
			if newTotal, iErr := rawClient.IncrBy(ctx, s3Key, int64(len(fileBuffer))).Result(); iErr == nil && newTotal == int64(len(fileBuffer)) {
				_ = rawClient.Expire(ctx, s3Key, workspaceDbBytesCacheTTL).Err()
			}
		} else if raw, rErr := s.redisClient.Get(ctx, s3Key); rErr == nil && raw != "" {
			if usedBytes, pErr := strconv.ParseInt(raw, 10, 64); pErr == nil {
				_ = s.redisClient.Set(ctx, s3Key, strconv.FormatInt(usedBytes+int64(len(fileBuffer)), 10), workspaceDbBytesCacheTTL)
			}
		}
	}

	// Generate presigned URL (15 minutes expiration)
	presignedURL, err := s.s3Client.GetPresignedURL(ctx, fileID, 15*60)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to generate presigned URL")
		return nil, fmt.Errorf("failed to upload file")
	}

	// Generate semantic type recommendations for each column when Cohere is configured.
	columnRecommendations := make([]responses.ColumnRecommendation, 0, len(headers))

	var embeddings []semantic_formatter.EmbeddingData
	if s.config != nil && s.config.CohereAPIKey != "" {
		embeddings, err = loadEmbeddingsForImport()
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to load embeddings for semantic type recommendations")
			// Continue without recommendations if embeddings fail to load
		}
	}
	if len(embeddings) > 0 {
		// Batch process columns in groups of 3 to reduce API calls
		const batchSize = 3
		for i := 0; i < len(headers); i += batchSize {
			end := i + batchSize
			if end > len(headers) {
				end = len(headers)
			}
			batch := headers[i:end]

			// Prepare column queries for this batch
			columnQueries := make([]semantic_formatter.ColumnQuery, 0, len(batch))
			for _, columnName := range batch {
				// Extract sample data from already-collected sampleRows (no need to re-parse CSV)
				samples := make([]string, 0, len(sampleRows))
				for _, row := range sampleRows {
					if value, ok := row[columnName]; ok && value != "" {
						samples = append(samples, value)
					}
				}

				if len(samples) > 0 {
					columnQueries = append(columnQueries, semantic_formatter.ColumnQuery{
						ColumnName: columnName,
						SampleData: samples,
					})
				}
			}

			if len(columnQueries) == 0 {
				continue
			}

			// Batch process this group of columns
			batchResults, err := semantic_formatter.BatchRecommendSemanticType(
				ctx,
				s.config.CohereAPIKey,
				embeddings,
				columnQueries,
				3,     // topK: 3 (return top 3 recommendations)
				false, // useRerank: false (for performance)
			)

			if err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to get batch semantic type recommendations", "batch_start", i, "batch_size", len(batch))
				// Fallback to individual processing for this batch
				for _, cq := range columnQueries {
					recommendations, err := semantic_formatter.RecommendSemanticType(
						ctx,
						s.config.CohereAPIKey,
						embeddings,
						cq.ColumnName,
						cq.SampleData,
						3, // topK: 3 (return top 3 recommendations)
						false,
					)
					if err != nil {
						s.logger.WithError(ctx, err).Warn("Failed to get semantic type recommendation for column", "column", cq.ColumnName)
						continue
					}
					if len(recommendations) > 0 {
						// Convert to response format (top 3 recommendations)
						recList := make([]responses.SemanticTypeRecommendation, 0, len(recommendations))
						for _, rec := range recommendations {
							recList = append(recList, responses.SemanticTypeRecommendation{
								SemanticType: rec.SemanticType,
								Confidence:   rec.Confidence,
								NameScore:    rec.NameScore,
								DataScore:    rec.DataScore,
							})
						}
						columnRecommendations = append(columnRecommendations, responses.ColumnRecommendation{
							ColumnName:      cq.ColumnName,
							Recommendations: recList,
						})
					}
				}
				continue
			}

			// Process batch results
			for _, cq := range columnQueries {
				if recs, ok := batchResults[cq.ColumnName]; ok && len(recs) > 0 {
					// Convert to response format (top 3 recommendations)
					recommendations := make([]responses.SemanticTypeRecommendation, 0, len(recs))
					for _, rec := range recs {
						recommendations = append(recommendations, responses.SemanticTypeRecommendation{
							SemanticType: rec.SemanticType,
							Confidence:   rec.Confidence,
							NameScore:    rec.NameScore,
							DataScore:    rec.DataScore,
						})
					}
					columnRecommendations = append(columnRecommendations, responses.ColumnRecommendation{
						ColumnName:      cq.ColumnName,
						Recommendations: recommendations,
					})
				}
			}
		}
	}

	return &responses.UploadCSVResponse{
		FileID:                fileID,
		S3URL:                 presignedURL,
		Columns:               headers,
		RowCount:              rowCount,
		SampleRows:            sampleRows,
		ColumnRecommendations: columnRecommendations,
	}, nil
}

// validateImportFileID checks that a CSV import's fileId is an object ValidateAndUploadCSV
// stored for this workspace: it lives under "<workspaceID>/" and has no ".." segment. The
// id is client-supplied on the create call, so without this check a member of one
// workspace could import another workspace's uploaded file.
func validateImportFileID(workspaceID, fileID string) error {
	if !IsImportUploadKey(workspaceID, fileID) {
		return backenderr.NewValidationError("fileId is not a file uploaded to this workspace", nil)
	}
	return nil
}

// importUploadKeyRe matches the part after "<workspaceID>/" of a key written by
// ValidateAndUploadCSV: "<YY>/<MM>/<DD>/<4 hex>_<filename>". Other objects in the
// workspace prefix (such as "exports/...") never match.
var importUploadKeyRe = regexp.MustCompile(`^[0-9]{2}/[0-9]{2}/[0-9]{2}/[0-9a-f]{4}_[^/\\]+$`)

// IsImportUploadKey reports whether fileID is a CSV upload key owned by workspaceID.
func IsImportUploadKey(workspaceID, fileID string) bool {
	if workspaceID == "" || !strings.HasPrefix(fileID, workspaceID+"/") {
		return false
	}
	rest := strings.TrimPrefix(fileID, workspaceID+"/")
	return importUploadKeyRe.MatchString(rest)
}

// EnqueueImportJob validates the import request and enqueues it for processing
// If tableName is provided and targetTableId is not, it creates a workbook + table immediately and returns their IDs.
func (s *service) EnqueueImportJob(ctx context.Context, req *requests.CreateImportRequest, userID string) (*responses.CreateImportResponse, error) {
	if err := validateImportFileID(req.WorkspaceID, req.FileID); err != nil {
		return nil, err
	}
	maxCols := MaxCSVCols
	if ent, eErr := s.getWorkspaceEntitlement(ctx, req.WorkspaceID); eErr == nil && ent != nil {
		if ent.IsSelfHost() {
			maxCols = 0
		} else if ent.MaxColumnsPerTable != nil && *ent.MaxColumnsPerTable > 0 {
			maxCols = *ent.MaxColumnsPerTable
		}
	}
	if maxCols > 0 && len(req.ColumnMappings) > maxCols {
		return nil, backenderr.NewValidationError(fmt.Sprintf("too many columns selected (max: %d)", maxCols), nil)
	}

	var tableID *string
	var workbookID *string

	if req.TargetTableID != nil && *req.TargetTableID != "" {
		table, err := s.repo.GetTableByID(ctx, *req.TargetTableID, req.WorkspaceID)
		if err != nil || table == nil {
			return nil, backenderr.NewNotFoundError("invalid target table")
		}
		if table.WorkbookID != nil && *table.WorkbookID != "" {
			if err := s.requireWorkbookRoleIfRestricted(ctx, *table.WorkbookID, req.WorkspaceID, userID, models.WorkspaceRoleEditor); err != nil {
				return nil, err
			}
		}
	}

	// If creating a new table (no target table), resolve the workbook and create the table
	if req.TargetTableID == nil || *req.TargetTableID == "" {
		tableName := req.TableName
		if tableName != nil && *tableName != "" {
			// Resolve the target workbook: use the provided one (validating it exists)
			// or create a new one. A duplicate table name is not an error: createTableWithQuota
			// suffixes it with the next available number ("My Table" -> "My Table 1").
			if req.WorkbookID != nil && *req.WorkbookID != "" {
				workbook, err := s.repo.GetWorkbookByID(ctx, *req.WorkbookID, req.WorkspaceID)
				if err != nil {
					s.logger.WithError(ctx, err).Error("Failed to fetch workbook for import")
					return nil, backenderr.NewInternalError("Failed to validate workbook", err)
				}
				if workbook == nil {
					return nil, backenderr.NewNotFoundError("workbook not found in this workspace")
				}
				if err := s.requireWorkbookRoleIfRestricted(ctx, *req.WorkbookID, req.WorkspaceID, userID, models.WorkspaceRoleEditor); err != nil {
					return nil, err
				}
				workbookID = req.WorkbookID
			}

			// Check table quota before creating a new table
			if err := s.CheckTableQuota(ctx, req.WorkspaceID); err != nil {
				return nil, err
			}

			// Create the workbook when none was provided
			if workbookID == nil {
				workbookName := s.repo.GenerateUniqueWorkbookName(ctx, req.WorkspaceID, *tableName)
				workbook := &models.Workbook{
					WorkspaceID:     req.WorkspaceID,
					Name:            workbookName,
					Settings:        models.JSONB{},
					IsActive:        true,
					CreatedByUserID: &userID,
					UpdatedByUserID: &userID,
				}
				if err := s.repo.CreateWorkbook(ctx, workbook); err != nil {
					s.logger.WithError(ctx, err).Error("Failed to create workbook for import")
					return nil, backenderr.NewInternalError("Failed to create workbook", err)
				}
				workbookID = &workbook.ID
			}

			// Create the table inside the workbook
			description := fmt.Sprintf("Imported from CSV %s", req.FileID)
			newTable := &models.TableInstance{
				WorkspaceID:     req.WorkspaceID,
				WorkbookID:      workbookID,
				Name:            *tableName,
				Description:     &description,
				CreatedByUserID: &userID,
				UpdatedByUserID: &userID,
			}

			if err := s.createTableWithQuota(ctx, newTable); err != nil {
				s.logger.WithError(ctx, err).Error("Failed to create table for import")
				return nil, err
			}
			tableID = &newTable.ID
		}
	}

	// Use the created tableID if available, otherwise use the target table from request
	targetTableID := req.TargetTableID
	if tableID != nil {
		targetTableID = tableID
	}

	// Create the CSV import payload
	importMode := strings.ToLower(strings.TrimSpace(req.ImportMode))
	if importMode == "" {
		importMode = "append"
	}
	if importMode != "append" && importMode != "upsert" && importMode != "replace" {
		return nil, backenderr.NewValidationError(fmt.Sprintf("unsupported importMode %q", req.ImportMode), nil)
	}
	if importMode == "upsert" && (req.UpsertKeyColumnID == nil || *req.UpsertKeyColumnID == "") {
		return nil, backenderr.NewValidationError("upsertKeyColumnId is required when importMode is upsert", nil)
	}

	payload := &events.CSVImportPayload{
		FileID:            req.FileID,
		WorkspaceID:       req.WorkspaceID,
		TargetTableID:     targetTableID,
		TableName:         req.TableName,
		ColumnMappings:    req.ColumnMappings,
		UserID:            userID,
		ImportMode:        importMode,
		UpsertKeyColumnID: req.UpsertKeyColumnID,
	}

	// Publish to RabbitMQ
	if err := s.eventProducer.PublishCSVImport(ctx, payload); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to publish CSV import event")
		return nil, backenderr.NewInternalError("Failed to enqueue import job", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"file_id":      req.FileID,
		"workspace_id": req.WorkspaceID,
		"user_id":      userID,
		"table_id":     targetTableID,
	}).Info("CSV import job enqueued successfully")

	return &responses.CreateImportResponse{
		Message:    "Import job enqueued successfully",
		TableID:    tableID,
		WorkbookID: workbookID,
	}, nil
}

// HandleImportMessage processes a CSV import job from the message queue
func (s *service) HandleImportMessage(ctx context.Context, payload *events.CSVImportPayload) error {
	if payload.TargetTableID == nil || *payload.TargetTableID == "" {
		return backenderr.NewValidationError("target table ID is required", nil)
	}

	var tableInstanceID string
	csvToTableColumn := make(map[string]string) // maps CSV column name to table column ID
	var columnCount int

	table, count, err := s.repo.GetTableWithColumnCount(ctx, *payload.TargetTableID, payload.WorkspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get target table")
		return backenderr.NewNotFoundError("invalid target table")
	}
	if table == nil || table.DeletedAt.Valid {
		return backenderr.NewNotFoundError("invalid target table")
	}
	if table.WorkbookID != nil && *table.WorkbookID != "" {
		member, err := s.repo.GetWorkspaceMember(ctx, payload.WorkspaceID, payload.UserID)
		if err != nil {
			return backenderr.NewInternalError("Failed to verify import permissions", err)
		}
		if member == nil {
			return backenderr.NewForbiddenError("Workspace membership is required to import rows", nil)
		}
		role, err := s.GetEffectiveWorkbookRole(ctx, *table.WorkbookID, payload.WorkspaceID, payload.UserID, member.Role)
		if err != nil {
			return err
		}
		if !models.HasWorkspaceRoleOrAbove(role, models.WorkspaceRoleEditor) {
			return backenderr.NewForbiddenError("You do not have permission to perform this action on this workbook", nil)
		}
	}
	tableInstanceID = table.ID
	columnCount = count

	// Step 2: Separate existing column mappings from new columns to create
	var newColumnsToCreate []requests.ColumnMapping
	var existingMappings []requests.ColumnMapping

	for _, mapping := range payload.ColumnMappings {
		if mapping.TableColumnID != nil && *mapping.TableColumnID != "" {
			existingMappings = append(existingMappings, mapping)
		} else {
			newColumnsToCreate = append(newColumnsToCreate, mapping)
		}
	}

	// Step 3: Validate existing column mappings (single batch query)
	if len(existingMappings) > 0 {
		existingIDs := make([]string, len(existingMappings))
		for i, m := range existingMappings {
			existingIDs[i] = *m.TableColumnID
		}

		validColumns, err := s.repo.GetColumnsByIDs(ctx, existingIDs, tableInstanceID)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to validate existing columns")
			return backenderr.NewInternalError("Failed to validate columns", err)
		}

		validSet := make(map[string]bool, len(validColumns))
		for _, col := range validColumns {
			validSet[col.ID] = true
		}

		var invalidIDs []string
		for _, id := range existingIDs {
			if !validSet[id] {
				invalidIDs = append(invalidIDs, id)
			}
		}
		if len(invalidIDs) > 0 {
			return backenderr.NewValidationError(fmt.Sprintf("invalid column IDs: %s", strings.Join(invalidIDs, ", ")), nil)
		}

		for _, m := range existingMappings {
			csvToTableColumn[m.CSVColumn] = *m.TableColumnID
		}
	}

	// Step 4: Create new columns and update semantic types for existing ones
	var columnsToInsert []models.TableColumn
	if len(newColumnsToCreate) > 0 {
		columnsToInsert = make([]models.TableColumn, len(newColumnsToCreate))
		for i, m := range newColumnsToCreate {
			columnID := uuid.Must(uuid.NewV7()).String()
			columnName := strings.ToLower(strings.ReplaceAll(m.CSVColumn, " ", "_"))
			displayName := m.CSVColumn
			if m.DisplayName != nil && *m.DisplayName != "" {
				displayName = *m.DisplayName
			}
			dataType := "text"
			if m.DataType != nil && *m.DataType != "" {
				dataType = *m.DataType
			}
			semanticType := "text"
			if m.DataSemanticType != nil && *m.DataSemanticType != "" {
				semanticType = *m.DataSemanticType
			}
			columnsToInsert[i] = models.TableColumn{
				ID:               columnID,
				TableInstanceID:  tableInstanceID,
				ColumnName:       columnName,
				DisplayName:      displayName,
				ColumnType:       "static",
				DataType:         dataType,
				DataSemanticType: &semanticType,
				ColumnOrder:      columnCount + i,
			}
			csvToTableColumn[m.CSVColumn] = columnID
		}

		// A CSV column that collides with an existing column (or another column in this
		// batch) is not an error: suffix displayName/columnName with the next available
		// number ("Email" -> "Email 1" / "email1").
		existingColumns, err := s.getTableColumnsForNaming(ctx, tableInstanceID, payload.WorkspaceID)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to fetch existing columns for name deduplication")
			existingColumns = nil
		}
		s.ensureUniqueNamesForColumns(columnsToInsert, existingColumns)

		if err := s.repo.BulkCreateTableColumns(ctx, columnsToInsert); err != nil {
			return backenderr.NewInternalError("Failed to create columns", err)
		}

		// Update columnMapping on the table instance
		table, err := s.repo.GetTableByID(ctx, tableInstanceID, payload.WorkspaceID)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to get table for column mapping update")
		} else {
			updatedMapping := make(models.JSONB)
			for colID, mapping := range table.ColumnMapping {
				updatedMapping[colID] = mapping
			}
			for i, m := range newColumnsToCreate {
				if colID, ok := csvToTableColumn[m.CSVColumn]; ok {
					updatedMapping[colID] = map[string]interface{}{
						"key":      columnsToInsert[i].ColumnName,
						"sequence": columnCount + i,
					}
				}
			}
			if err := s.repo.UpdateTable(ctx, tableInstanceID, payload.WorkspaceID, map[string]interface{}{
				"columnMapping": updatedMapping,
			}); err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to update column mapping on table")
			}
		}
	}

	// Update semantic type for existing columns
	if len(existingMappings) > 0 {
		existingIDs := make([]string, 0, len(existingMappings))
		for _, m := range existingMappings {
			existingIDs = append(existingIDs, *m.TableColumnID)
		}
		validColumns, err := s.repo.GetColumnsByIDs(ctx, existingIDs, tableInstanceID)
		if err == nil {
			// Build reverse map: columnID → CSV column name
			colIDToCSV := make(map[string]string, len(csvToTableColumn))
			for csvCol, colID := range csvToTableColumn {
				colIDToCSV[colID] = csvCol
			}
			csvToMapping := make(map[string]requests.ColumnMapping, len(existingMappings))
			for _, m := range existingMappings {
				csvToMapping[m.CSVColumn] = m
			}
			for _, col := range validColumns {
				csvCol := colIDToCSV[col.ID]
				if m, ok := csvToMapping[csvCol]; ok && m.DataSemanticType != nil && *m.DataSemanticType != "" {
					if err := s.repo.UpdateTableColumn(ctx, col.ID, map[string]interface{}{
						"dataSemanticType": *m.DataSemanticType,
					}); err != nil {
						s.logger.WithError(ctx, err).Warn("Failed to update column with semantic type", "column", col.ID)
					}
				}
			}
		}
	}

	// ---------------- ROW LIMIT CHECK -----------------
	workspaceEntitlement, err := s.getWorkspaceEntitlement(ctx, payload.WorkspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspace entitlement")
		return backenderr.NewInternalError("Failed to validate workspace", err)
	}
	maxRows := workspaceEntitlement.RowsPerTable

	importMode := strings.ToLower(strings.TrimSpace(payload.ImportMode))
	if importMode == "" {
		importMode = "append"
	}
	if importMode != "append" && importMode != "upsert" && importMode != "replace" {
		return backenderr.NewValidationError(fmt.Sprintf("unsupported importMode %q", payload.ImportMode), nil)
	}
	var upsertKeyColID string
	if importMode == "upsert" {
		if payload.UpsertKeyColumnID == nil || *payload.UpsertKeyColumnID == "" {
			return backenderr.NewValidationError("upsertKeyColumnId is required for upsert import", nil)
		}
		upsertKeyColID = *payload.UpsertKeyColumnID
		keyCol, kErr := s.repo.GetColumnByTableIDAndColumnID(ctx, tableInstanceID, upsertKeyColID)
		if kErr != nil || keyCol == nil {
			return backenderr.NewValidationError("upsertKeyColumnId does not belong to target table", nil)
		}
	}

	// For existing tables, get current row count (replace starts from 0 after validation passes)
	var currentRowCount int
	if importMode != "replace" && payload.TargetTableID != nil && *payload.TargetTableID != "" {
		currentRowCount, err = s.repo.CountTableRows(ctx, *payload.TargetTableID)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get current row count for table")
			return backenderr.NewInternalError("Failed to validate table rows", err)
		}
	}

	// ---------------- DOWNLOAD + DECODE CSV -----------------
	if err := validateImportFileID(payload.WorkspaceID, payload.FileID); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"file_id":      payload.FileID,
			"workspace_id": payload.WorkspaceID,
		}).Error("Import file does not belong to the import's workspace")
		return err
	}
	csvData, err := s.s3Client.Download(ctx, payload.FileID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to download CSV from S3")
		return backenderr.NewValidationError("failed to process CSV file", nil)
	}

	utf8Data, err := detectAndConvertEncoding(csvData)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to auto-detect encoding, using original data")
		utf8Data = csvData
	}

	// Read headers and resolve mapped CSV column indices before counting non-empty rows.
	countReader := csv.NewReader(bytes.NewReader(utf8Data))
	countReader.TrimLeadingSpace = true

	headers, err := countReader.Read()
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to read CSV headers")
		return backenderr.NewValidationError("failed to process CSV file", nil)
	}

	headerIndex := make(map[string]int, len(headers))
	for i, h := range headers {
		headerIndex[strings.TrimSpace(h)] = i
	}

	// Build column data type map
	columnDataTypes := make(map[string]string, len(payload.ColumnMappings))
	for _, m := range payload.ColumnMappings {
		dataType := "text"
		if m.DataType != nil && *m.DataType != "" {
			dataType = *m.DataType
		}
		if m.TableColumnID != nil && *m.TableColumnID != "" {
			columnDataTypes[*m.TableColumnID] = dataType
		} else if colID, ok := csvToTableColumn[m.CSVColumn]; ok {
			columnDataTypes[colID] = dataType
		}
	}

	type mappedColumn struct {
		columnID string
		index    int
		dataType string
	}

	var mappedColumns []mappedColumn
	mappedIndices := make([]int, 0, len(csvToTableColumn))
	for csvCol, columnID := range csvToTableColumn {
		if idx, ok := headerIndex[csvCol]; ok {
			dataType := columnDataTypes[columnID]
			if dataType == "" {
				dataType = "text"
			}
			mappedColumns = append(mappedColumns, mappedColumn{
				columnID: columnID,
				index:    idx,
				dataType: dataType,
			})
			mappedIndices = append(mappedIndices, idx)
		}
	}

	upsertKeyCSVIdx := -1
	upsertKeyDataType := "text"
	if upsertKeyColID != "" {
		for _, mc := range mappedColumns {
			if mc.columnID == upsertKeyColID {
				upsertKeyCSVIdx = mc.index
				upsertKeyDataType = mc.dataType
				break
			}
		}
		if upsertKeyCSVIdx < 0 {
			return backenderr.NewValidationError("upsertKeyColumnId must be mapped in columnMappings", nil)
		}
	}

	// Count non-empty mapped CSV rows (and net-new rows for upsert) before mutating table state.
	csvRowCount := 0
	netNewRowCount := 0
	seenUpsertKeys := make(map[string]bool)
	for {
		record, err := countReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to read CSV rows during row count")
			return backenderr.NewValidationError("failed to process CSV file", nil)
		}
		if isRowEmptyForMappings(record, mappedIndices) {
			continue
		}

		csvRowCount++
		isUpdate := false
		if importMode == "upsert" && upsertKeyCSVIdx >= 0 && upsertKeyCSVIdx < len(record) {
			rawKey := strings.TrimSpace(record[upsertKeyCSVIdx])
			if rawKey != "" {
				typedKey := parseTypedImportKey(rawKey, upsertKeyDataType)
				normKey := normalizedImportKeyString(typedKey)
				if seenUpsertKeys[normKey] {
					isUpdate = true
				} else {
					existingID, findErr := s.repo.FindRowIDByCellValueNormalized(ctx, tableInstanceID, upsertKeyColID, typedKey)
					if findErr != nil {
						return backenderr.NewInternalError("Failed to check upsert row", findErr)
					}
					if existingID != "" {
						isUpdate = true
					}
					seenUpsertKeys[normKey] = true
				}
			}
		}
		if !isUpdate {
			netNewRowCount++
		}
		if maxRows > 0 && currentRowCount+netNewRowCount > maxRows {
			return backenderr.NewForbiddenError(fmt.Sprintf("importing %d new rows would exceed your plan's limit of %d rows per table (current: %d)", netNewRowCount, maxRows, currentRowCount), nil)
		}
	}

	// Enforce workspace-wide row cap and DB byte quota (in addition to per-table cap).
	targetID := ""
	if payload.TargetTableID != nil {
		targetID = *payload.TargetTableID
	}
	if err := s.CheckRowLimit(ctx, payload.WorkspaceID, targetID, netNewRowCount, maxRows); err != nil {
		return err
	}

	// Clear existing rows ONLY after S3 download, CSV parsing, and row quota checks have all passed.
	if importMode == "replace" {
		if _, delErr := s.repo.DeleteAllTableRows(ctx, tableInstanceID); delErr != nil {
			s.logger.WithError(ctx, delErr).Error("Failed to clear existing table rows for CSV replace")
			return backenderr.NewInternalError("Failed to clear existing rows for replace", delErr)
		}
	}

	// Fetch all column metadata in one batch query (was N individual queries before)
	allColumnIDs := make([]string, 0, len(mappedColumns))
	for _, mc := range mappedColumns {
		allColumnIDs = append(allColumnIDs, mc.columnID)
	}
	columnMetadata := make(map[string]*models.TableColumn, len(allColumnIDs))
	if len(allColumnIDs) > 0 {
		cols, err := s.repo.GetColumnsByIDs(ctx, allColumnIDs, tableInstanceID)
		if err == nil {
			for i := range cols {
				columnMetadata[cols[i].ID] = &cols[i]
			}
		}
	}

	// ---------------- CONCURRENT PIPELINE -----------------
	// Producer reads CSV rows and sends batches to a channel.
	// Consumer inserts row + cell batches concurrently.
	//
	// Layout:
	//   CSV reader  →  batchCh  →  DB inserter goroutine
	//
	// Row batch size: 2000 rows → fewer round-trips, still fits in memory.

	const rowBatchSize = 2000

	type batch struct {
		rows  []models.TableRow
		cells []models.CellData
		ack   chan struct{}
	}

	batchCh := make(chan batch, 4) // buffer a few batches so producer rarely blocks
	errCh := make(chan error, 1)

	// Consumer: drain batchCh and insert into DB
	go func() {
		for b := range batchCh {
			// Insert rows first (FK dependency)
			if err := s.repo.BulkCreateTableRowsRaw(ctx, b.rows); err != nil {
				if b.ack != nil {
					close(b.ack)
				}
				select {
				case errCh <- backenderr.NewInternalError("Failed to import data", err):
				default:
				}
				return
			}
			// Insert cells
			if len(b.cells) > 0 {
				if err := s.repo.BulkCreateCellData(ctx, b.cells); err != nil {
					if b.ack != nil {
						close(b.ack)
					}
					select {
					case errCh <- backenderr.NewInternalError("Failed to import data", err):
					default:
					}
					return
				}
			}
			if b.ack != nil {
				close(b.ack)
			}
		}
		errCh <- nil
	}()

	// Producer: stream CSV and build batches
	dateFormats := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"01/02/2006",
		"02-01-2006",
		"Jan 2, 2006",
	}

	reader := csv.NewReader(bytes.NewReader(utf8Data))
	reader.TrimLeadingSpace = true
	// Discard header row (already parsed above)
	if _, err := reader.Read(); err != nil {
		close(batchCh)
		<-errCh
		s.logger.WithError(ctx, err).Error("Failed to skip CSV header")
		return backenderr.NewValidationError("failed to process CSV file", nil)
	}

	var (
		rowsBuf     []models.TableRow
		cellsBuf    []models.CellData
		sseRowIDs   = make([]string, 0)
		totalRows   int
		producerErr error
	)

	flushBatch := func(wait bool) {
		if len(rowsBuf) == 0 {
			return
		}
		var ack chan struct{}
		if wait {
			ack = make(chan struct{})
		}

		select {
		case <-ctx.Done():
			// Context was canceled; avoid blocking on batchCh and record the error if needed.
			if producerErr == nil {
				producerErr = ctx.Err()
			}
			return
		case batchCh <- batch{rows: rowsBuf, cells: cellsBuf, ack: ack}:
			// Sent successfully; reset buffers.
			rowsBuf = nil
			cellsBuf = nil
		}
		if ack != nil {
			select {
			case <-ack:
			case <-ctx.Done():
				if producerErr == nil {
					producerErr = ctx.Err()
				}
			}
		}
	}

	buildRowCells := func(targetRowID string, record []string, includeEmpty bool) []models.CellData {
		rowCells := make([]models.CellData, 0, len(mappedColumns))
		for _, mc := range mappedColumns {
			value := ""
			if mc.index < len(record) {
				value = strings.TrimSpace(record[mc.index])
			}
			if value == "" && !includeEmpty {
				continue
			}
			cellData := models.CellData{
				RowID:    targetRowID,
				ColumnID: mc.columnID,
			}

			var validationError *string
			if col, exists := columnMetadata[mc.columnID]; exists && col.DataSemanticType != nil && *col.DataSemanticType != "" {
				formattedValue, valErr := semantic_formatter.FormatAndValidateCellValue(
					*col.DataSemanticType,
					value,
					col.SkipFormatting,
				)
				value = formattedValue
				if valErr != "" {
					validationError = &valErr
				}
			}
			cellData.ValidationError = validationError

			if value != "" {
				switch mc.dataType {
				case "number":
					if num, parseErr := parseImportNumber(value); parseErr == nil {
						cellData.ValueNumber = num
					} else {
						v := value
						cellData.ValueText = &v
						if errors.Is(parseErr, errUnsafeImportNumber) {
							message := parseErr.Error()
							cellData.ValidationError = &message
						}
					}
				case "boolean":
					switch strings.ToLower(value) {
					case "true", "1", "yes":
						b := true
						cellData.ValueBoolean = &b
					case "false", "0", "no":
						b := false
						cellData.ValueBoolean = &b
					default:
						v := value
						cellData.ValueText = &v
					}
				case "date":
					var parsed bool
					for _, format := range dateFormats {
						if t, parseErr := time.Parse(format, value); parseErr == nil {
							tc := t
							cellData.ValueDate = &tc
							parsed = true
							break
						}
					}
					if !parsed {
						v := value
						cellData.ValueText = &v
					}
				case "json":
					var jsonVal interface{}
					if json.Unmarshal([]byte(value), &jsonVal) == nil {
						cellData.ValueJson = jsonVal
					} else {
						v := value
						cellData.ValueText = &v
					}
				default:
					v := value
					cellData.ValueText = &v
				}
			}
			rowCells = append(rowCells, cellData)
		}
		return rowCells
	}

	pendingKeyToRowID := make(map[string]string)
	pendingInBuf := make(map[string]bool)
	var insertedRows, updatedRows int

	for {
		record, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			s.logger.WithError(ctx, readErr).Error("Error reading CSV row")
			producerErr = backenderr.NewValidationError("failed to process CSV file", nil)
			break
		}

		if isRowEmptyForMappings(record, mappedIndices) {
			continue
		}

		if importMode == "upsert" && upsertKeyCSVIdx >= 0 && upsertKeyCSVIdx < len(record) {
			if rawKey := strings.TrimSpace(record[upsertKeyCSVIdx]); rawKey != "" {
				typedKey := parseTypedImportKey(rawKey, upsertKeyDataType)
				normKey := normalizedImportKeyString(typedKey)
				existingRowID := pendingKeyToRowID[normKey]
				inPendingBuf := existingRowID != "" && pendingInBuf[existingRowID]
				if existingRowID == "" {
					var findErr error
					existingRowID, findErr = s.repo.FindRowIDByCellValueNormalized(ctx, tableInstanceID, upsertKeyColID, typedKey)
					if findErr != nil {
						producerErr = backenderr.NewInternalError("Failed to lookup upsert row", findErr)
						break
					}
				}
				if existingRowID != "" {
					if inPendingBuf {
						// Intra-CSV duplicate still in rowsBuf/cellsBuf: update buffered cells directly.
						updatedCells := buildRowCells(existingRowID, record, true)
						byCol := make(map[string]models.CellData, len(updatedCells))
						for _, uc := range updatedCells {
							byCol[uc.ColumnID] = uc
						}
						for i := range cellsBuf {
							if cellsBuf[i].RowID == existingRowID {
								if uc, ok := byCol[cellsBuf[i].ColumnID]; ok {
									cellsBuf[i] = uc
									delete(byCol, cellsBuf[i].ColumnID)
								}
							}
						}
						for _, uc := range byCol {
							cellsBuf = append(cellsBuf, uc)
						}
					} else {
						for _, cellData := range buildRowCells(existingRowID, record, true) {
							c := cellData
							if _, _, upErr := s.repo.UpsertCellVersioned(ctx, &c); upErr != nil {
								producerErr = backenderr.NewInternalError("Failed to upsert cell data", upErr)
								break
							}
						}
						if producerErr != nil {
							break
						}
					}
					if len(sseRowIDs) < maxCSVImportSSERowIDs {
						sseRowIDs = append(sseRowIDs, existingRowID)
					}
					updatedRows++
					totalRows++
					continue
				}
				// New row in upsert mode: remember key for intra-CSV duplicates.
				rowID := uuid.Must(uuid.NewV7()).String()
				pendingKeyToRowID[normKey] = rowID
				pendingInBuf[rowID] = true
				rowsBuf = append(rowsBuf, models.TableRow{
					ID:              rowID,
					TableInstanceID: tableInstanceID,
					CreatedByUserID: &payload.UserID,
				})
				if len(sseRowIDs) < maxCSVImportSSERowIDs {
					sseRowIDs = append(sseRowIDs, rowID)
				}
				insertedRows++
				totalRows++
				cellsBuf = append(cellsBuf, buildRowCells(rowID, record, false)...)
				if len(rowsBuf) >= rowBatchSize {
					flushBatch(true)
					clear(pendingInBuf)
				}
				continue
			}
		}

		rowID := uuid.Must(uuid.NewV7()).String()
		rowsBuf = append(rowsBuf, models.TableRow{
			ID:              rowID,
			TableInstanceID: tableInstanceID,
			CreatedByUserID: &payload.UserID,
		})
		if len(sseRowIDs) < maxCSVImportSSERowIDs {
			sseRowIDs = append(sseRowIDs, rowID)
		}
		insertedRows++
		totalRows++

		cellsBuf = append(cellsBuf, buildRowCells(rowID, record, false)...)

		if len(rowsBuf) >= rowBatchSize {
			flushBatch(false)
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_id":      tableInstanceID,
		"import_mode":   importMode,
		"inserted_rows": insertedRows,
		"updated_rows":  updatedRows,
	}).Info("CSV import rows processed")

	// Flush remaining rows
	flushBatch(false)
	close(batchCh)

	// Wait for consumer to finish
	if consumerErr := <-errCh; consumerErr != nil {
		return consumerErr
	}
	if producerErr != nil {
		return producerErr
	}

	// ---------------- CLEAN UP EMPTY ROWS -----------------
	// Single NOT EXISTS query — no full table scan into memory
	s.logger.WithContext(ctx).Info("Cleaning up empty rows after CSV import")
	if deletedCount, err := s.repo.DeleteEmptyRowsForTable(ctx, tableInstanceID); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to clean up empty rows, but import was successful")
	} else if deletedCount > 0 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"deleted_count": deletedCount,
			"table_id":      tableInstanceID,
		}).Info("Deleted empty rows after CSV import")
	}

	s.logger.WithContext(ctx).Info("CSV import completed successfully")

	// Notify connected table clients to refresh metadata & rows. Best effort.
	if s.eventProducer != nil && (totalRows > 0 || len(newColumnsToCreate) > 0) {
		if err := s.eventProducer.PublishTableData(ctx, &events.TableDataEventPayload{
			EventType: "row_added",
			TableID:   tableInstanceID,
			RowIDs:    sseRowIDs,
			Timestamp: time.Now(),
		}); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"table_id": tableInstanceID,
			}).Warn("Failed to publish CSV import table data event")
		}
	}

	// Track PostHog event asynchronously
	columnsImported := len(csvToTableColumn)
	fileSizeMB := float64(len(csvData)) / (1024 * 1024)
	tableType := "workflow"
	if payload.TargetTableID != nil && *payload.TargetTableID != "" {
		tableType = "existing"
	}
	go func() {
		if err := s.TrackCSVImportSucceeded(context.Background(), payload.UserID, payload.WorkspaceID, tableInstanceID, tableType, totalRows, columnsImported, fileSizeMB); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"user_id":           payload.UserID,
				"workspace_id":      payload.WorkspaceID,
				"table_instance_id": tableInstanceID,
			}).Warn("Failed to track CSV import succeeded event")
		}
	}()

	return nil
}

var errUnsafeImportNumber = errors.New("number is too large to store accurately. Use a text column for long IDs")

func parseImportNumber(raw string) (float64, error) {
	if digits := strings.TrimLeft(raw, "+-"); digits != "" && strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) == -1 {
		number, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || number < -(1<<53-1) || number > 1<<53-1 {
			return 0, errUnsafeImportNumber
		}
		return float64(number), nil
	}
	number, err := strconv.ParseFloat(raw, 64)
	if math.IsInf(number, 0) || math.IsNaN(number) || math.Abs(number) > 1<<53-1 {
		return 0, errUnsafeImportNumber
	}
	return number, err
}

func parseTypedImportKey(raw string, dataType string) interface{} {
	switch dataType {
	case "number":
		if num, err := parseImportNumber(raw); err == nil {
			return num
		}
	case "boolean":
		switch strings.ToLower(raw) {
		case "true", "1", "yes":
			return true
		case "false", "0", "no":
			return false
		}
	}
	return raw
}

func normalizedImportKeyString(typedKey interface{}) string {
	switch v := typedKey.(type) {
	case string:
		return "s:" + strings.ToLower(strings.TrimSpace(v))
	case float64:
		return "n:" + strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return fmt.Sprintf("b:%v", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}
