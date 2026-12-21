package data

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// rowIDArray is one PostgreSQL uuid[] bind. GORM expands a plain []string into
// one parameter per id, and PostgreSQL rejects a statement past 65,535
// parameters. pq.StringArray implements driver.Valuer, so it stays a single
// argument. Callers cast it with ::uuid[] because TableRow.id is uuid.
func rowIDArray(ids []string) pq.StringArray {
	return pq.StringArray(ids)
}

// cellDataSelectColumns lists only the CellData columns needed by API responses.
// Excludes heavy/unused columns: rowResponse, errorMessage, waterfallAttempts,
// waterfallExecutionLog, creditsConsumed, version, jobId, createdAt, updatedAt.
// This reduces data transferred from PostgreSQL by ~43%.
var cellDataSelectColumns = []string{
	"id", "rowId", "columnId",
	"valueText", "valueNumber", "valueBoolean", "valueDate", "valueJson",
	"processingStatus", "userErrorMessage", "validationError",
	"waterfallSuccessfulProviderId", "isManualOverride", "isStale",
}

// ==================== TABLE ROW OPERATIONS ====================

func (m *postgresRepositoryManager) CreateTableRows(ctx context.Context, tableID string, userID string, count int) ([]models.TableRow, error) {
	const batchSize = 6000 // Insert in batches to avoid PostgreSQL's 65535 parameter limit

	allRows := make([]models.TableRow, count)

	// Process in batches
	for batchStart := 0; batchStart < count; batchStart += batchSize {
		batchEnd := batchStart + batchSize
		if batchEnd > count {
			batchEnd = count
		}

		// Prepare batch of rows
		batchRows := make([]models.TableRow, batchEnd-batchStart)
		for i := range batchRows {
			batchRows[i] = models.TableRow{
				TableInstanceID: tableID,
				CreatedByUserID: &userID,
			}
		}

		// Insert batch
		if err := m.getDB(ctx).Create(&batchRows).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to create table rows batch")
			return nil, fmt.Errorf("failed to create table rows: %w", err)
		}

		// Copy batch results to allRows
		copy(allRows[batchStart:batchEnd], batchRows)
	}

	return allRows, nil
}

func (m *postgresRepositoryManager) GetTableRows(ctx context.Context, tableID string, workspaceID string, page int, limit int) ([]models.TableRow, int, error) {
	var rows []models.TableRow
	var total int64

	offset := (page - 1) * limit

	// Get total count with workspace validation via JOIN
	countQuery := m.db.WithContext(ctx).
		Model(&models.TableRow{}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		countQuery = countQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := countQuery.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count table rows")
		return nil, 0, fmt.Errorf("failed to count table rows: %w", err)
	}

	// Get paginated rows with cell data and workspace validation
	// Sort by id (UUIDv7) which preserves insertion order better than createdAt
	// UUIDv7 contains a timestamp component and sorts lexicographically in time order
	rowQuery := m.db.WithContext(ctx).
		Preload("CellDatas", func(db *gorm.DB) *gorm.DB {
			return db.Select(cellDataSelectColumns).
				Where("NOT EXISTS (SELECT 1 FROM \"TableColumn\" WHERE \"TableColumn\".id = \"CellData\".\"columnId\" AND \"TableColumn\".\"deletedAt\" IS NOT NULL)")
		}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		rowQuery = rowQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := rowQuery.Order("\"TableRow\".id ASC").
		Offset(offset).
		Limit(limit).
		Find(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get table rows")
		return nil, 0, fmt.Errorf("failed to get table rows: %w", err)
	}

	return rows, int(total), nil
}

// GetTableRowsKeyset retrieves paginated rows using keyset pagination on ("createdAt", "id")
// backed by idx_tablerow_instance_created_id, avoiding O(N) OFFSET scans and COUNT(*) on large tables.
// Uses limit+1 lookahead so nextCursorCreatedAt/nextCursorId are returned only when hasMore is true.
func (m *postgresRepositoryManager) GetTableRowsKeyset(
	ctx context.Context,
	tableID string,
	workspaceID string,
	cursorCreatedAt *time.Time,
	cursorID string,
	limit int,
) ([]models.TableRow, bool, *time.Time, string, error) {
	var rows []models.TableRow

	rowQuery := m.db.WithContext(ctx).
		Preload("CellDatas", func(db *gorm.DB) *gorm.DB {
			return db.Select(cellDataSelectColumns).
				Where("NOT EXISTS (SELECT 1 FROM \"TableColumn\" WHERE \"TableColumn\".id = \"CellData\".\"columnId\" AND \"TableColumn\".\"deletedAt\" IS NOT NULL)")
		}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")
	if workspaceID != "" {
		rowQuery = rowQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}
	if cursorCreatedAt != nil && cursorID != "" {
		rowQuery = rowQuery.Where(`("TableRow"."createdAt", "TableRow"."id") > (?, ?::uuid)`, *cursorCreatedAt, cursorID)
	}

	if limit > 0 {
		rowQuery = rowQuery.Limit(limit + 1)
	}
	if err := rowQuery.Order(`"TableRow"."createdAt" ASC, "TableRow"."id" ASC`).Find(&rows).Error; err != nil {
		return nil, false, nil, "", fmt.Errorf("failed to get table rows by keyset: %w", err)
	}

	hasMore := false
	if limit > 0 && len(rows) > limit {
		hasMore = true
		rows = rows[:limit]
	}

	var nextCreatedAt *time.Time
	var nextID string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		t := last.CreatedAt
		nextCreatedAt = &t
		nextID = last.ID
	}
	return rows, hasMore, nextCreatedAt, nextID, nil
}

func (m *postgresRepositoryManager) CountTableRows(ctx context.Context, tableID string) (int, error) {
	var total int64

	if err := m.db.WithContext(ctx).
		Model(&models.TableRow{}).
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableID).
		Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count table rows")
		return 0, fmt.Errorf("failed to count table rows: %w", err)
	}

	return int(total), nil
}

// GetWorkspaceRowCount returns total non-deleted rows across all non-deleted tables in workspaceID.
func (m *postgresRepositoryManager) GetWorkspaceRowCount(ctx context.Context, workspaceID string) (int64, error) {
	var total int64
	if err := m.getDB(ctx).
		Model(&models.TableRow{}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableInstance\".\"workspaceId\" = ? AND \"TableInstance\".\"deletedAt\" IS NULL AND \"TableInstance\".\"isPreview\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", workspaceID, false).
		Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count workspace rows")
		return 0, fmt.Errorf("failed to count workspace rows: %w", err)
	}
	return total, nil
}

// GetTableRowIDs retrieves only the row IDs without preloading any cell data
// This is highly efficient when you only need row IDs and will fetch cells separately
func (m *postgresRepositoryManager) GetTableRowIDs(ctx context.Context, tableID string, workspaceID string, limit int) ([]string, int, error) {
	var total int64

	// Get total count with workspace validation via JOIN
	countQuery := m.db.WithContext(ctx).
		Model(&models.TableRow{}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		countQuery = countQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := countQuery.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count table rows")
		return nil, 0, fmt.Errorf("failed to count table rows: %w", err)
	}

	// Get row IDs only (no cell data preloading)
	type IDResult struct {
		ID string
	}
	var idResults []IDResult

	rowQuery := m.db.WithContext(ctx).
		Model(&models.TableRow{}).
		Select("\"TableRow\".id").
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		rowQuery = rowQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	rowQuery = rowQuery.Order("\"TableRow\".id ASC")
	if limit > 0 {
		rowQuery = rowQuery.Limit(limit)
	}
	if err := rowQuery.Find(&idResults).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get table row IDs")
		return nil, 0, fmt.Errorf("failed to get table row IDs: %w", err)
	}

	// Convert to string slice
	rowIDs := make([]string, len(idResults))
	for i, result := range idResults {
		rowIDs[i] = result.ID
	}

	return rowIDs, int(total), nil
}

func (m *postgresRepositoryManager) GetRowsByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	var rows []models.TableRow
	query := m.db.WithContext(ctx).
		Preload("CellDatas", func(db *gorm.DB) *gorm.DB {
			return db.Select(cellDataSelectColumns).
				Where("NOT EXISTS (SELECT 1 FROM \"TableColumn\" WHERE \"TableColumn\".id = \"CellData\".\"columnId\" AND \"TableColumn\".\"deletedAt\" IS NOT NULL)")
		}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".id = ANY(?::uuid[]) AND \"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", rowIDArray(rowIDs), tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		query = query.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := query.Find(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get rows by IDs")
		return nil, fmt.Errorf("failed to get rows by IDs: %w", err)
	}
	return rows, nil
}

// GetRowMetadataByIDs retrieves row metadata (id, createdAt, updatedAt) without preloading cells
// This is more efficient when you only need row metadata and have already fetched cells separately
func (m *postgresRepositoryManager) GetRowMetadataByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	var rows []models.TableRow
	query := m.db.WithContext(ctx).
		Select("\"TableRow\".id", "\"TableRow\".\"createdAt\"", "\"TableRow\".\"updatedAt\"").
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".id = ANY(?::uuid[]) AND \"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", rowIDArray(rowIDs), tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		query = query.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := query.Find(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get row metadata by IDs")
		return nil, fmt.Errorf("failed to get row metadata by IDs: %w", err)
	}
	return rows, nil
}

func (m *postgresRepositoryManager) GetTableRowsByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string, page int, limit int) ([]models.TableRow, int, error) {
	var rows []models.TableRow
	total := len(rowIDs) // Total is the count of filtered row IDs

	offset := (page - 1) * limit

	// Calculate the subset of rowIDs to fetch for this page
	start := offset
	end := offset + limit
	if start >= len(rowIDs) {
		// Offset beyond available rows
		return []models.TableRow{}, total, nil
	}
	if end > len(rowIDs) {
		end = len(rowIDs)
	}

	pageRowIDs := rowIDs[start:end]

	// Get paginated rows with cell data
	if len(pageRowIDs) == 0 {
		return []models.TableRow{}, total, nil
	}

	// Fetch rows with workspace validation
	query := m.db.WithContext(ctx).
		Preload("CellDatas", func(db *gorm.DB) *gorm.DB {
			return db.Select(cellDataSelectColumns).
				Where("NOT EXISTS (SELECT 1 FROM \"TableColumn\" WHERE \"TableColumn\".id = \"CellData\".\"columnId\" AND \"TableColumn\".\"deletedAt\" IS NOT NULL)")
		}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".id IN ? AND \"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", pageRowIDs, tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		query = query.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := query.Find(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get table rows by IDs")
		return nil, 0, fmt.Errorf("failed to get table rows by IDs: %w", err)
	}

	// Sort rows in memory to preserve the order of pageRowIDs
	// This is safe because we're only sorting a single page of results (typically 10-100 rows)
	if len(rows) > 0 {
		rowOrderMap := make(map[string]int)
		for i, id := range pageRowIDs {
			rowOrderMap[id] = i
		}

		// Sort rows based on the original pageRowIDs order using standard sort
		sort.Slice(rows, func(i, j int) bool {
			return rowOrderMap[rows[i].ID] < rowOrderMap[rows[j].ID]
		})
	}

	return rows, total, nil
}

func (m *postgresRepositoryManager) DeleteTableRows(ctx context.Context, rowIDs []string) (int, error) {
	// Lock the rows in ascending id order first: an UPDATE ... WHERE id IN locks in scan order, which
	// can differ from the order bulk cell writes lock rows in and deadlock with them.
	result := m.db.WithContext(ctx).Exec(`UPDATE "TableRow" SET "deletedAt" = ?, "updatedAt" = ?
		WHERE id IN (SELECT id FROM "TableRow" WHERE id = ANY(?::uuid[]) AND "deletedAt" IS NULL ORDER BY id FOR UPDATE)`,
		time.Now(), time.Now(), rowIDArray(rowIDs))

	if result.Error != nil {
		m.logger.WithError(ctx, result.Error).Error("Failed to delete table rows")
		return 0, fmt.Errorf("failed to delete table rows: %w", result.Error)
	}

	return int(result.RowsAffected), nil
}

// safeSortOrder returns a safe SQL sort direction keyword.
// Only "asc" and "desc" are allowed; anything else defaults to "asc".
// This prevents SQL injection even if callers pass unsanitized input.
func safeSortOrder(sortOrder string) string {
	switch sortOrder {
	case "desc":
		return "DESC"
	default:
		return "ASC"
	}
}

// buildSortOrderClause returns a type-aware ORDER BY clause for cell value sorting.
// For numeric columns, sorts by valueNumber directly (proper numeric ordering).
// For date columns, sorts by valueDate directly (proper chronological ordering).
// For text and all other types, sorts by valueText (lexicographic ordering).
// NULLs are always sorted last regardless of direction.
func buildSortOrderClause(sortDataType string, direction string) string {
	switch sortDataType {
	case "number", "integer", "float", "decimal", "currency", "percentage":
		return fmt.Sprintf("sort_cell.\"valueNumber\" %s NULLS LAST, \"TableRow\".id ASC", direction)
	case "date", "datetime", "timestamp":
		return fmt.Sprintf("sort_cell.\"valueDate\" %s NULLS LAST, \"TableRow\".id ASC", direction)
	default:
		// Text, boolean, JSON, and all other types — lexicographic sort on valueText
		return fmt.Sprintf("sort_cell.\"valueText\" %s NULLS LAST, \"TableRow\".id ASC", direction)
	}
}

// GetTableRowsSorted returns paginated rows sorted by a cell column value in SQL.
// This avoids loading all rows into memory for in-Go sorting.
// sortDataType is the column's DataType (e.g. "text", "number", "date") for type-aware sorting.
func (m *postgresRepositoryManager) GetTableRowsSorted(ctx context.Context, tableID string, workspaceID string, sortColumnID string, sortOrder string, sortDataType string, page int, limit int) ([]models.TableRow, int, error) {
	var total int64
	offset := (page - 1) * limit
	direction := safeSortOrder(sortOrder)

	// Count total rows
	countQuery := m.db.WithContext(ctx).
		Model(&models.TableRow{}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		countQuery = countQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := countQuery.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count table rows for sorted query")
		return nil, 0, fmt.Errorf("failed to count table rows: %w", err)
	}

	// Fetch sorted+paginated rows via LEFT JOIN on CellData for the sort column
	var rows []models.TableRow
	rowQuery := m.db.WithContext(ctx).
		Preload("CellDatas", func(db *gorm.DB) *gorm.DB {
			return db.Select(cellDataSelectColumns).
				Where("NOT EXISTS (SELECT 1 FROM \"TableColumn\" WHERE \"TableColumn\".id = \"CellData\".\"columnId\" AND \"TableColumn\".\"deletedAt\" IS NOT NULL)")
		}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Joins("LEFT JOIN \"CellData\" sort_cell ON sort_cell.\"rowId\" = \"TableRow\".id AND sort_cell.\"columnId\" = ?", sortColumnID).
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		rowQuery = rowQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	orderClause := buildSortOrderClause(sortDataType, direction)

	if err := rowQuery.Order(orderClause).
		Offset(offset).
		Limit(limit).
		Find(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get sorted table rows")
		return nil, 0, fmt.Errorf("failed to get sorted table rows: %w", err)
	}

	return rows, int(total), nil
}

// GetTableRowsSortedFiltered returns paginated rows from a filtered set, sorted by a cell column value in SQL.
// sortDataType is the column's DataType (e.g. "text", "number", "date") for type-aware sorting.
func (m *postgresRepositoryManager) GetTableRowsSortedFiltered(ctx context.Context, tableID string, workspaceID string, rowIDs []string, sortColumnID string, sortOrder string, sortDataType string, page int, limit int) ([]models.TableRow, int, error) {
	total := len(rowIDs)
	offset := (page - 1) * limit
	direction := safeSortOrder(sortOrder)

	if offset >= total {
		return []models.TableRow{}, total, nil
	}

	var rows []models.TableRow
	rowQuery := m.db.WithContext(ctx).
		Preload("CellDatas", func(db *gorm.DB) *gorm.DB {
			return db.Select(cellDataSelectColumns).
				Where("NOT EXISTS (SELECT 1 FROM \"TableColumn\" WHERE \"TableColumn\".id = \"CellData\".\"columnId\" AND \"TableColumn\".\"deletedAt\" IS NOT NULL)")
		}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Joins("LEFT JOIN \"CellData\" sort_cell ON sort_cell.\"rowId\" = \"TableRow\".id AND sort_cell.\"columnId\" = ?", sortColumnID).
		Where("\"TableRow\".id = ANY(?::uuid[]) AND \"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", rowIDArray(rowIDs), tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		rowQuery = rowQuery.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	orderClause := buildSortOrderClause(sortDataType, direction)

	if err := rowQuery.Order(orderClause).
		Offset(offset).
		Limit(limit).
		Find(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get sorted filtered table rows")
		return nil, 0, fmt.Errorf("failed to get sorted filtered table rows: %w", err)
	}

	return rows, total, nil
}

func (m *postgresRepositoryManager) GetAllTableRows(ctx context.Context, tableID string, workspaceID string) ([]models.TableRow, error) {
	var rows []models.TableRow
	// Sort by id (UUIDv7) which preserves insertion order better than createdAt
	query := m.db.WithContext(ctx).
		Joins("INNER JOIN \"TableInstance\" ON \"TableRow\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableRow\".\"tableInstanceId\" = ? AND \"TableRow\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		query = query.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := query.Order("\"TableRow\".id ASC").Find(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get all table rows")
		return nil, fmt.Errorf("failed to get all table rows: %w", err)
	}
	return rows, nil
}

// DeleteEmptyRowsForTable soft-deletes all rows in a table that have no cell data.
// Uses a single NOT EXISTS query instead of fetching all rows into memory.
func (m *postgresRepositoryManager) DeleteEmptyRowsForTable(ctx context.Context, tableInstanceID string) (int64, error) {
	result := m.db.WithContext(ctx).Exec(`
		UPDATE "TableRow"
		SET "deletedAt" = NOW()
		WHERE id IN (
		  SELECT id FROM "TableRow"
		  WHERE "tableInstanceId" = ?
		    AND "deletedAt" IS NULL
		    AND NOT EXISTS (
		      SELECT 1 FROM "CellData" WHERE "CellData"."rowId" = "TableRow".id
		    )
		  ORDER BY id FOR UPDATE
		)
	`, tableInstanceID)
	if result.Error != nil {
		m.logger.WithError(ctx, result.Error).Error("Failed to delete empty rows for table")
		return 0, fmt.Errorf("failed to delete empty rows: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// BulkCreateTableRowsRaw inserts rows using raw SQL for maximum throughput.
// Each call inserts up to 1000 rows in a single statement, batching automatically.
// This avoids GORM reflection overhead and is ~3-5x faster than CreateInBatches.
func (m *postgresRepositoryManager) BulkCreateTableRowsRaw(ctx context.Context, rows []models.TableRow) error {
	if len(rows) == 0 {
		return nil
	}

	const batchSize = 1000
	now := time.Now()

	for i := 0; i < len(rows); i += batchSize {
		end := i + batchSize
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[i:end]

		placeholders := make([]string, len(batch))
		args := make([]interface{}, 0, len(batch)*5)
		for j, row := range batch {
			id := row.ID
			if id == "" {
				id = uuid.Must(uuid.NewV7()).String()
			}
			offset := j * 5
			placeholders[j] = fmt.Sprintf("($%d, $%d, $%d, $%d, $%d)", offset+1, offset+2, offset+3, offset+4, offset+5)
			args = append(args, id, row.TableInstanceID, row.CreatedByUserID, now, now)
		}

		query := `INSERT INTO "TableRow" (id, "tableInstanceId", "createdByUserId", "createdAt", "updatedAt") VALUES ` +
			strings.Join(placeholders, ", ")

		if err := m.getDB(ctx).Exec(query, args...).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to bulk create table rows (raw)")
			return fmt.Errorf("failed to bulk create table rows: %w", err)
		}
	}

	return nil
}

// FilterRowIDsWithCells returns only the row IDs that have at least one cell,
// chunking IN queries to stay well below PostgreSQL's 65,535 bind-parameter limit.
func (m *postgresRepositoryManager) FilterRowIDsWithCells(ctx context.Context, rowIDs []string) ([]string, error) {
	if len(rowIDs) == 0 {
		return []string{}, nil
	}

	const batchSize = 1000
	rowIDsWithCells := make([]string, 0, len(rowIDs))
	for start := 0; start < len(rowIDs); start += batchSize {
		end := start + batchSize
		if end > len(rowIDs) {
			end = len(rowIDs)
		}
		var batch []string
		if err := m.db.WithContext(ctx).
			Model(&models.CellData{}).
			Select("DISTINCT \"rowId\"").
			Where("\"rowId\" IN ?", rowIDs[start:end]).
			Pluck("rowId", &batch).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to filter row IDs with cells")
			return nil, fmt.Errorf("failed to filter row IDs with cells: %w", err)
		}
		rowIDsWithCells = append(rowIDsWithCells, batch...)
	}

	return rowIDsWithCells, nil
}
