package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"gorm.io/gorm"
)

// Maximum rows allowed per export (prevents OOM)
const maxExportRows = 50000

// maxFilterScanRows bounds how many rows a filtered export may scan in memory.
const maxFilterScanRows = 10 * maxExportRows

// CreateExportCSVJob creates an export job and publishes it to RabbitMQ for async processing
func (s *service) CreateExportCSVJob(ctx context.Context, req requests.CreateExportRequest) (*models.ExportCSVJob, error) {
	// 1. Validate table exists and user has access
	table, err := s.repo.GetTableByID(ctx, req.TableID, req.WorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("table not found")
	}

	// 2. Determine row count based on filters
	totalCount, err := s.getExportRowCount(ctx, req)
	if err != nil {
		return nil, err
	}

	// 3. Check if total rows exceed maximum allowed
	if totalCount > maxExportRows {
		return nil, fmt.Errorf("table has %d rows, maximum export size is %d rows. Please filter your data before exporting", totalCount, maxExportRows)
	}

	// 4. Generate filename: sanitize table name
	fileName := sanitizeFileName(table.Name)

	// 5. Create export job record
	job := &models.ExportCSVJob{
		ID:                   uuid.New().String(),
		WorkspaceID:          req.WorkspaceID,
		TableInstanceID:      req.TableID,
		UserID:               req.UserID,
		FileName:             fileName,
		Status:               models.ExportStatusPending,
		TotalRecordsCount:    totalCount,
		RecordsExportedCount: 0,
	}

	if err := s.repo.CreateExportCSVJob(ctx, job); err != nil {
		return nil, fmt.Errorf("failed to create export job")
	}

	// 6. Publish to RabbitMQ for async processing
	event := events.ExportJobEvent{
		ExportJobID: job.ID,
		TableID:     req.TableID,
		WorkspaceID: req.WorkspaceID,
		UserID:      req.UserID,
		ColumnIDs:   req.ColumnIDs,
		Filter:      req.Filter,
	}

	// Use goroutine to avoid blocking on event publishing, with timeout
	go func() {
		publishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := s.eventProducer.PublishCSVExport(publishCtx, &event); err != nil {
			s.logger.WithError(publishCtx, err).Error("Failed to publish export job event")
			// TODO: Implement retry mechanism or mark job as failed
		}
	}()

	return job, nil
}

// GetExportCSVJob retrieves an export job by ID and generates presigned URL if completed
func (s *service) GetExportCSVJob(ctx context.Context, exportID, workspaceID, userID string) (*models.ExportCSVJob, error) {
	// Access failures are a 404 that ends the client's polling; lookup failures are wrapped and
	// answered with a 500, so the client polls again instead of giving up on a ready file.
	notFound := backendErrors.NewNotFoundError("export job not found")
	job, err := s.repo.GetExportCSVJobByID(ctx, exportID, workspaceID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("load export job: %w", err)
	}
	if err != nil || job == nil || userID == "" || job.UserID != userID || workspaceID == "" || job.WorkspaceID != workspaceID {
		return nil, notFound
	}

	// Generate presigned URL if status is COMPLETED and file exists
	if job.Status == models.ExportStatusCompleted && job.UploadedFilePath != nil {
		// A legacy timestamp key could belong to several jobs. Never sign or delete it.
		if *job.UploadedFilePath != job.ObjectKey() {
			job.Status = models.ExportStatusExpired
			job.UploadedFilePath = nil
			return job, nil
		}
		expired := job.ExpiresAt != nil && time.Now().After(*job.ExpiresAt)
		var table *models.TableInstance
		if !expired {
			table, err = s.repo.GetTableByID(ctx, job.TableInstanceID, workspaceID)
			if errors.Is(err, data.ErrTableNotFound) {
				expired = true
			} else if err != nil {
				return nil, fmt.Errorf("load export table: %w", err)
			} else if table == nil || table.DeletedAt.Valid || table.WorkspaceID != workspaceID {
				return nil, notFound
			}
		}
		if expired {
			// Expired or source deleted: report it, drop the file, never mint a new download link.
			if delErr := s.s3Client.Delete(ctx, *job.UploadedFilePath); delErr != nil {
				s.logger.WithError(ctx, delErr).Warn("Failed to delete expired export file")
			}
			job.Status = models.ExportStatusExpired
			return job, nil
		}
		// Membership may have changed since the job was queued.
		member, err := s.repo.GetWorkspaceMember(ctx, workspaceID, userID)
		if err != nil {
			return nil, fmt.Errorf("load export workspace member: %w", err)
		}
		if member == nil || !models.HasWorkspaceRoleOrAbove(member.Role, models.WorkspaceRoleViewer) {
			return nil, notFound
		}
		if table.WorkbookID != nil && *table.WorkbookID != "" {
			role, err := s.GetEffectiveWorkbookRole(ctx, *table.WorkbookID, workspaceID, userID, member.Role)
			if _, denied := backendErrors.IsDomainError(err); denied {
				return nil, notFound
			}
			if err != nil {
				return nil, fmt.Errorf("load export workbook role: %w", err)
			}
			if !models.HasWorkspaceRoleOrAbove(role, models.WorkspaceRoleViewer) {
				return nil, notFound
			}
		}
		url, err := s.s3Client.GetPresignedURL(ctx, *job.UploadedFilePath, 300) // 5 minutes
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to generate presigned URL for export")
			// Don't fail the request, just log the error
		} else {
			job.DownloadURL = &url
		}
	}

	return job, nil
}

// getExportRowCount determines the row count based on request parameters
func (s *service) getExportRowCount(ctx context.Context, req requests.CreateExportRequest) (int, error) {
	if len(req.Filter) > 0 {
		// Extract advancedFilter from the filter map
		advancedFilter, ok := req.Filter["advancedFilter"]
		if !ok || advancedFilter == nil {
			// No advancedFilter in the map, get all rows
			return s.getAllRowCount(ctx, req.TableID, req.WorkspaceID)
		}

		// Parse and evaluate filter using shared utils package
		parsedFilter, err := utils.ParseAdvancedFilter(advancedFilter)
		if err != nil {
			return 0, fmt.Errorf("failed to parse filter: %w", err)
		}

		if parsedFilter != nil && (len(parsedFilter.Conditions) > 0 || len(parsedFilter.Groups) > 0) {
			// The filter loads every row into memory; refuse tables too large to scan.
			total, err := s.getAllRowCount(ctx, req.TableID, req.WorkspaceID)
			if err != nil {
				return 0, err
			}
			if total > maxFilterScanRows {
				return 0, fmt.Errorf("table has %d rows, too many to filter for export (limit %d)", total, maxFilterScanRows)
			}
			// Evaluate filter using utils package
			filteredRowIDs, err := utils.EvaluateFilter(ctx, req.TableID, req.WorkspaceID, parsedFilter, s.repo, s.logger)
			if err != nil {
				return 0, fmt.Errorf("failed to evaluate filter: %w", err)
			}
			return len(filteredRowIDs), nil
		}

		// Empty filter, get all rows
		return s.getAllRowCount(ctx, req.TableID, req.WorkspaceID)
	}

	// No filter, get all rows
	return s.getAllRowCount(ctx, req.TableID, req.WorkspaceID)
}

// getAllRowCount fetches the total row count for a table
func (s *service) getAllRowCount(ctx context.Context, tableID, workspaceID string) (int, error) {
	totalCount, err := s.repo.CountTableRows(ctx, tableID)
	if err != nil {
		return 0, fmt.Errorf("failed to get table data")
	}
	return totalCount, nil
}

// sanitizeFileName removes invalid characters from filename
func sanitizeFileName(name string) string {
	// Replace any character that's not alphanumeric, underscore, or hyphen with underscore
	reg := regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
	sanitized := reg.ReplaceAllString(name, "_")

	// Remove leading/trailing underscores
	sanitized = strings.Trim(sanitized, "_")

	// If empty after sanitization, use default
	if sanitized == "" {
		sanitized = "table"
	}

	return sanitized
}

// SanitizeCSVCell prefixes a single quote to cells that spreadsheets would execute as a
// formula (=, +, -, @, tab, CR) while leaving valid numeric literals untouched.
func SanitizeCSVCell(v string) string {
	if v == "" {
		return v
	}
	trimmed := strings.TrimLeftFunc(v, func(r rune) bool {
		return r == '\ufeff' || unicode.IsSpace(r) || unicode.IsControl(r)
	})
	first, _ := utf8.DecodeRuneInString(v)
	firstTrimmed, _ := utf8.DecodeRuneInString(trimmed)
	if !strings.ContainsRune("=+-@\t\r\n\x00\ufeff", first) && !strings.ContainsRune("=+-@", firstTrimmed) {
		return v
	}
	if strings.Trim(v, "0123456789.eE+-") == "" {
		if _, err := strconv.ParseFloat(v, 64); err == nil {
			return v
		}
	}
	return "'" + v
}
