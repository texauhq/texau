package data

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== CELL DATA OPERATIONS ====================

// UpsertCell writes one cell. It is UpsertCellVersioned without the version and previous value.
func (m *postgresRepositoryManager) UpsertCell(ctx context.Context, cell *models.CellData) error {
	_, _, err := m.UpsertCellVersioned(ctx, cell)
	return err
}

func (m *postgresRepositoryManager) GetCellByID(ctx context.Context, cellID string) (*models.CellData, error) {
	var cell models.CellData
	if err := m.db.WithContext(ctx).Where("id = ?", cellID).First(&cell).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("cell not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get cell by ID")
		return nil, fmt.Errorf("failed to get cell by ID: %w", err)
	}
	return &cell, nil
}

func (m *postgresRepositoryManager) GetCellsByRowID(ctx context.Context, rowID string) ([]models.CellData, error) {
	var cells []models.CellData
	if err := m.db.WithContext(ctx).Where("\"rowId\" = ?", rowID).Find(&cells).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get cells by row ID")
		return nil, fmt.Errorf("failed to get cells by row ID: %w", err)
	}
	return cells, nil
}

func (m *postgresRepositoryManager) GetCellsByColumnID(ctx context.Context, tableID string, columnID string) ([]models.CellData, error) {
	var cells []models.CellData
	// Sort by row id (UUIDv7) which preserves insertion order better than createdAt
	query := `
		SELECT c.*
		FROM "CellData" c
		INNER JOIN "TableRow" r ON c."rowId" = r.id
		WHERE c."columnId" = ? AND r."tableInstanceId" = ? AND r."deletedAt" IS NULL
		ORDER BY r.id ASC
	`
	if err := m.db.WithContext(ctx).Raw(query, columnID, tableID).Scan(&cells).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get cells by column ID")
		return nil, fmt.Errorf("failed to get cells by column ID: %w", err)
	}
	return cells, nil
}

// GetCellsByColumnIDs retrieves all cells for multiple columns in a single query
// This is more efficient than calling GetCellsByColumnID multiple times
func (m *postgresRepositoryManager) GetCellsByColumnIDs(ctx context.Context, tableID string, workspaceID string, columnIDs []string) ([]models.CellData, error) {
	if len(columnIDs) == 0 {
		return []models.CellData{}, nil
	}

	var cells []models.CellData

	// Use GORM's query builder instead of Raw SQL to properly handle JSONB types
	// This ensures ValueJson is correctly parsed from JSONB to interface{}
	query := m.db.WithContext(ctx).
		Model(&models.CellData{}).
		Select(`"CellData".id, "CellData"."rowId", "CellData"."columnId",
		        "CellData"."valueText", "CellData"."valueNumber", "CellData"."valueBoolean",
		        "CellData"."valueDate", "CellData"."valueJson",
		        "CellData"."processingStatus", "CellData"."jobId", "CellData"."queuedFromStatus",
		        "CellData"."userErrorMessage",
		        "CellData"."validationError", "CellData"."waterfallSuccessfulProviderId",
		        "CellData"."isManualOverride", "CellData"."isStale"`).
		Joins(`INNER JOIN "TableRow" ON "CellData"."rowId" = "TableRow".id`).
		Joins(`INNER JOIN "TableInstance" ON "TableRow"."tableInstanceId" = "TableInstance".id`).
		Where(`"CellData"."columnId" IN ? AND "TableRow"."tableInstanceId" = ? AND "TableRow"."deletedAt" IS NULL AND "TableInstance"."deletedAt" IS NULL`,
			columnIDs, tableID)

	if workspaceID != "" {
		query = query.Where(`"TableInstance"."workspaceId" = ?`, workspaceID)
	}

	if err := query.Order(`"TableRow".id ASC`).Find(&cells).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":     tableID,
			"workspace_id": workspaceID,
			"column_ids":   columnIDs,
		}).Error("Failed to get cells by column IDs")
		return nil, fmt.Errorf("failed to get cells by column IDs: %w", err)
	}
	return cells, nil
}

// GetCellsByColumnIDsAndRowIDs retrieves cells for multiple columns filtered by specific row IDs
// This is highly efficient for CSV exports where we need cells for specific columns AND specific rows
func (m *postgresRepositoryManager) GetCellsByColumnIDsAndRowIDs(ctx context.Context, tableID string, workspaceID string, columnIDs []string, rowIDs []string) ([]models.CellData, error) {
	if len(columnIDs) == 0 || len(rowIDs) == 0 {
		return []models.CellData{}, nil
	}

	var cells []models.CellData

	// Use GORM's query builder instead of Raw SQL to properly handle JSONB types
	// This ensures ValueJson is correctly parsed from JSONB to interface{}
	query := m.db.WithContext(ctx).
		Model(&models.CellData{}).
		Select(`"CellData".id, "CellData"."rowId", "CellData"."columnId",
		        "CellData"."valueText", "CellData"."valueNumber", "CellData"."valueBoolean",
		        "CellData"."valueDate", "CellData"."valueJson",
		        "CellData"."processingStatus", "CellData"."jobId", "CellData"."userErrorMessage",
		        "CellData"."validationError", "CellData"."waterfallSuccessfulProviderId",
		        "CellData"."isManualOverride", "CellData"."isStale"`).
		Joins(`INNER JOIN "TableRow" ON "CellData"."rowId" = "TableRow".id`).
		Joins(`INNER JOIN "TableInstance" ON "TableRow"."tableInstanceId" = "TableInstance".id`).
		Where(`"CellData"."columnId" IN ? AND "CellData"."rowId" IN ? AND "TableRow"."tableInstanceId" = ? AND "TableRow"."deletedAt" IS NULL AND "TableInstance"."deletedAt" IS NULL`,
			columnIDs, rowIDs, tableID)

	if workspaceID != "" {
		query = query.Where(`"TableInstance"."workspaceId" = ?`, workspaceID)
	}

	if err := query.Order(`"TableRow".id ASC`).Find(&cells).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":     tableID,
			"workspace_id": workspaceID,
			"column_count": len(columnIDs),
			"row_count":    len(rowIDs),
		}).Error("Failed to get cells by column IDs and row IDs")
		return nil, fmt.Errorf("failed to get cells by column IDs and row IDs: %w", err)
	}
	return cells, nil
}

// CountEnrichmentCacheHits returns how many elements of inputHashes currently have a non-expired
// positive (non-not_found) entry in "EnrichmentCache" for the given provider and actionType.
// Duplicate hashes in inputHashes are counted once per matching input row.
func (m *postgresRepositoryManager) CountEnrichmentCacheHits(ctx context.Context, provider, actionType string, inputHashes []string) (int, error) {
	if len(inputHashes) == 0 || provider == "" || actionType == "" {
		return 0, nil
	}
	unique := make([]string, 0, len(inputHashes))
	seen := make(map[string]struct{}, len(inputHashes))
	for _, h := range inputHashes {
		if h == "" {
			continue
		}
		if _, ok := seen[h]; !ok {
			seen[h] = struct{}{}
			unique = append(unique, h)
		}
	}
	if len(unique) == 0 {
		return 0, nil
	}
	const batchSize = 1000
	hitSet := make(map[string]struct{}, len(unique))
	for start := 0; start < len(unique); start += batchSize {
		end := start + batchSize
		if end > len(unique) {
			end = len(unique)
		}
		var matched []string
		err := m.db.WithContext(ctx).
			Table(`"EnrichmentCache"`).
			Where(`provider = ? AND "actionType" = ? AND "inputHash" IN ? AND "expiresAt" > now() AND ("resultNormalized" IS NULL OR "resultNormalized" != ?)`,
				provider, actionType, unique[start:end], "__texau_not_found__").
			Pluck(`"inputHash"`, &matched).Error
		if err != nil {
			return 0, fmt.Errorf("failed to count enrichment cache hits: %w", err)
		}
		for _, h := range matched {
			hitSet[h] = struct{}{}
		}
	}
	count := 0
	for _, h := range inputHashes {
		if _, ok := hitSet[h]; ok {
			count++
		}
	}
	return count, nil
}

// GetCellsByColumnAndRowIDs retrieves cells for a specific column filtered by row IDs
// This is more efficient than GetCellsByColumnID when you only need cells for specific rows
func (m *postgresRepositoryManager) GetCellsByColumnAndRowIDs(ctx context.Context, tableID string, columnID string, rowIDs []string) ([]models.CellData, error) {
	if len(rowIDs) == 0 {
		return []models.CellData{}, nil
	}

	var cells []models.CellData
	// Select only columns needed for sorting (value extraction + row association)
	query := `
		SELECT c.id, c."rowId", c."columnId",
		       c."valueText", c."valueNumber", c."valueBoolean", c."valueDate", c."valueJson",
		       c."processingStatus"
		FROM "CellData" c
		INNER JOIN "TableRow" r ON c."rowId" = r.id
		WHERE c."columnId" = ? AND c."rowId" IN ? AND r."tableInstanceId" = ? AND r."deletedAt" IS NULL
		ORDER BY r.id ASC
	`
	if err := m.db.WithContext(ctx).Raw(query, columnID, rowIDs, tableID).Scan(&cells).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":  tableID,
			"column_id": columnID,
			"row_count": len(rowIDs),
		}).Error("Failed to get cells by column and row IDs")
		return nil, fmt.Errorf("failed to get cells by column and row IDs: %w", err)
	}
	return cells, nil
}

// BulkCreateCellData creates multiple cell data entries in batches
// Uses CreateInBatches to stay within PostgreSQL's 65535 parameter limit
// CellData has ~18 fields, so max ~3000 cells per batch to be safe
func (m *postgresRepositoryManager) BulkCreateCellData(ctx context.Context, cells []models.CellData) error {
	if len(cells) == 0 {
		return nil
	}
	// PostgreSQL has a limit of 65535 parameters per query
	// CellData has approximately 18 fields, so 65535/18 ≈ 3640
	// Using 3000 to be safe and account for any overhead
	const batchSize = 3000
	if err := m.getDB(ctx).CreateInBatches(&cells, batchSize).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to bulk create cell data")
		return fmt.Errorf("failed to bulk create cell data: %w", err)
	}
	return nil
}

// BulkUpsertCellData performs bulk upsert (INSERT ... ON CONFLICT DO UPDATE) for cell data.
// It is BulkUpsertCellsVersioned without the versions and previous values, so every caller
// bumps the affected row versions.
func (m *postgresRepositoryManager) BulkUpsertCellData(ctx context.Context, cells []*models.CellData) error {
	_, _, err := m.BulkUpsertCellsVersioned(ctx, cells)
	return err
}

// MarkCellsQueued sets every rowIDs x columnIDs cell to "queued" for jobID, creating missing cells.
// waitingOn maps a column to the column it waits on. Cells already processing or queued keep their state,
// except a queued cell whose job has ended: a job that died without a completion event leaves it stuck.
func (m *postgresRepositoryManager) MarkCellsQueued(ctx context.Context, jobID string, rowIDs []string, columnIDs []string, waitingOn map[string]string) error {
	const fields = 5
	const batchSize = 3000
	values := make([]interface{}, 0, batchSize*fields)
	placeholders := make([]string, 0, batchSize)

	flush := func() error {
		if len(placeholders) == 0 {
			return nil
		}
		err := m.getDB(ctx).Exec(`
			INSERT INTO "CellData" (id, "rowId", "columnId", "jobId", "waitingOnColumnId", "processingStatus", "createdAt", "updatedAt")
			VALUES `+strings.Join(placeholders, ", ")+`
			ON CONFLICT ("rowId", "columnId")
			DO UPDATE SET
				"processingStatus" = 'queued',
				"queuedFromStatus" = CASE WHEN "CellData"."processingStatus" = 'queued'
					THEN "CellData"."queuedFromStatus" ELSE "CellData"."processingStatus" END,
				"jobId" = EXCLUDED."jobId",
				"waitingOnColumnId" = EXCLUDED."waitingOnColumnId",
				"updatedAt" = NOW()
			WHERE "CellData"."processingStatus" NOT IN ('processing', 'queued')
				OR ("CellData"."processingStatus" = 'queued' AND NOT EXISTS (
					SELECT 1 FROM "JobQueue" j WHERE j.id = "CellData"."jobId" AND j.status IN ('queued', 'running')))
		`, values...).Error
		values = values[:0]
		placeholders = placeholders[:0]
		if err != nil {
			return fmt.Errorf("failed to mark cells queued: %w", err)
		}
		return nil
	}

	// Lock cells in (rowId, columnId) order, the order bulk upserts use, so the two cannot deadlock.
	rowIDs = sortedLower(rowIDs)
	columnIDs = sortedLower(columnIDs)
	for _, rowID := range rowIDs {
		for _, columnID := range columnIDs {
			var waiting *string
			if dep, ok := waitingOn[columnID]; ok {
				waiting = &dep
			}
			n := len(values)
			placeholders = append(placeholders, fmt.Sprintf("($%d, $%d, $%d, $%d, $%d, 'queued', NOW(), NOW())", n+1, n+2, n+3, n+4, n+5))
			values = append(values, uuid.Must(uuid.NewV7()).String(), rowID, columnID, jobID, waiting)
			if len(placeholders) == batchSize {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	return flush()
}

// ReleaseQueuedCells resets cells still "queued" by these jobs to the status they had before
// they were queued. Without one (cells created by the queueing): "completed" when the cell
// keeps a value, else "idle". It clears jobId, so CountJobCellStatuses
// only counts cells the job touched. Used when a job ends or is cancelled
// before the workflow touched the cell. The cells are locked in (rowId, columnId) order, the order
// the bulk writers and MarkCellsQueued use, so a release cannot deadlock with them.
func (m *postgresRepositoryManager) ReleaseQueuedCells(ctx context.Context, jobIDs []string) error {
	if len(jobIDs) == 0 {
		return nil
	}
	if err := m.getDB(ctx).Exec(`
		UPDATE "CellData" SET
			"processingStatus" = COALESCE("queuedFromStatus", CASE
				WHEN COALESCE("valueText", '') <> '' OR "valueNumber" IS NOT NULL OR "valueBoolean" IS NOT NULL
					OR "valueDate" IS NOT NULL OR "valueJson" IS NOT NULL THEN 'completed'::"CellDataStatus"
				ELSE 'idle'::"CellDataStatus" END),
			"queuedFromStatus" = NULL, "waitingOnColumnId" = NULL, "jobId" = NULL, "updatedAt" = NOW()
		WHERE "id" IN (
			SELECT "id" FROM "CellData" WHERE "jobId" IN ? AND "processingStatus" = 'queued'
			ORDER BY "rowId", "columnId" FOR UPDATE
		) AND "processingStatus" = 'queued'
	`, jobIDs).Error; err != nil {
		return fmt.Errorf("failed to release queued cells: %w", err)
	}
	return nil
}

// FindRowIDByCellValue returns the ID of the most recently created non-deleted row in tableID
// whose cell in the given column holds value. Strings, numbers and booleans match their typed
// column; anything else is compared as JSON. Returns "" when no row matches.
func (m *postgresRepositoryManager) FindRowIDByCellValue(ctx context.Context, tableID string, columnID string, value interface{}) (string, error) {
	if strings.TrimSpace(tableID) == "" {
		return "", fmt.Errorf("tableID is required")
	}

	var valueColumn string
	arg := value
	switch v := value.(type) {
	case string:
		valueColumn = `"valueText"`
	case float64, float32, int, int32, int64:
		valueColumn = `"valueNumber"`
	case bool:
		valueColumn = `"valueBoolean"`
	default:
		jsonValue, err := json.Marshal(v)
		if err != nil {
			return "", fmt.Errorf("failed to marshal lookup value: %w", err)
		}
		valueColumn = `"valueJson"::text`
		arg = string(jsonValue)
	}

	var rowIDs []string
	query := `
		SELECT "CellData"."rowId"
		FROM "CellData"
		INNER JOIN "TableRow" ON "CellData"."rowId" = "TableRow".id
		WHERE "TableRow"."tableInstanceId" = ? AND "TableRow"."deletedAt" IS NULL AND "CellData"."columnId" = ? AND "CellData".` + valueColumn + ` = ?
		ORDER BY "CellData"."createdAt" DESC
		LIMIT 1
	`
	if err := m.getDB(ctx).Raw(query, tableID, columnID, arg).Scan(&rowIDs).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to find row by cell value")
		return "", fmt.Errorf("failed to find row by cell value: %w", err)
	}
	if len(rowIDs) == 0 {
		return "", nil
	}
	return rowIDs[0], nil
}

// FindRowIDByCellValueNormalized looks up a row by cell value using case-insensitive trimmed matching for strings.
func (m *postgresRepositoryManager) FindRowIDByCellValueNormalized(ctx context.Context, tableID string, columnID string, value interface{}) (string, error) {
	if strings.TrimSpace(tableID) == "" {
		return "", fmt.Errorf("tableID is required")
	}

	var whereExpr string
	arg := value
	switch v := value.(type) {
	case string:
		whereExpr = `LOWER(TRIM("CellData"."valueText")) = LOWER(TRIM(?))`
	case float64, float32, int, int32, int64:
		whereExpr = `"CellData"."valueNumber" = ?`
	case bool:
		whereExpr = `"CellData"."valueBoolean" = ?`
	default:
		jsonValue, err := json.Marshal(v)
		if err != nil {
			return "", fmt.Errorf("failed to marshal lookup value: %w", err)
		}
		whereExpr = `"CellData"."valueJson"::text = ?`
		arg = string(jsonValue)
	}

	var rowIDs []string
	query := `
		SELECT "CellData"."rowId"
		FROM "CellData"
		INNER JOIN "TableRow" ON "CellData"."rowId" = "TableRow".id
		WHERE "TableRow"."tableInstanceId" = ? AND "TableRow"."deletedAt" IS NULL AND "CellData"."columnId" = ? AND ` + whereExpr + `
		ORDER BY "CellData"."createdAt" DESC
		LIMIT 1
	`
	if err := m.getDB(ctx).Raw(query, tableID, columnID, arg).Scan(&rowIDs).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to find row by cell value")
		return "", fmt.Errorf("failed to find row by cell value: %w", err)
	}
	if len(rowIDs) == 0 {
		return "", nil
	}
	return rowIDs[0], nil
}

// CountJobCellStatuses counts the cells a job owns, as columnId -> processingStatus -> count.
func (m *postgresRepositoryManager) CountJobCellStatuses(ctx context.Context, jobID string) (map[string]map[string]int, error) {
	var rows []struct {
		ColumnID string `gorm:"column:columnId"`
		Status   string `gorm:"column:processingStatus"`
		Count    int    `gorm:"column:count"`
	}
	if err := m.getDB(ctx).Raw(`
		SELECT "columnId", "processingStatus", COUNT(*) AS count
		FROM "CellData" WHERE "jobId" = ?
		GROUP BY "columnId", "processingStatus"
	`, jobID).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to count job cell statuses: %w", err)
	}
	counts := map[string]map[string]int{}
	for _, row := range rows {
		if counts[row.ColumnID] == nil {
			counts[row.ColumnID] = map[string]int{}
		}
		counts[row.ColumnID][row.Status] = row.Count
	}
	return counts, nil
}

// CountColumnCellStats counts, per column of a table, the cells of live rows that hold a value
// and the cells that failed. Columns with no cells are absent.
func (m *postgresRepositoryManager) CountColumnCellStats(ctx context.Context, tableID string) (map[string]models.ColumnCellStats, error) {
	var rows []struct {
		ColumnID string `gorm:"column:columnId"`
		Filled   int    `gorm:"column:filled"`
		Failed   int    `gorm:"column:failed"`
	}
	if err := m.getDB(ctx).Raw(`
		SELECT c."columnId",
			COUNT(*) FILTER (WHERE COALESCE(c."valueText", '') <> '' OR c."valueNumber" IS NOT NULL
				OR c."valueBoolean" IS NOT NULL OR c."valueDate" IS NOT NULL OR c."valueJson" IS NOT NULL) AS filled,
			COUNT(*) FILTER (WHERE c."processingStatus" = 'failed') AS failed
		FROM "CellData" c
		INNER JOIN "TableRow" r ON c."rowId" = r.id
		WHERE r."tableInstanceId" = ? AND r."deletedAt" IS NULL
		GROUP BY c."columnId"
	`, tableID).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to count column cell stats: %w", err)
	}
	stats := make(map[string]models.ColumnCellStats, len(rows))
	for _, row := range rows {
		stats[row.ColumnID] = models.ColumnCellStats{Filled: row.Filled, Failed: row.Failed}
	}
	return stats, nil
}

// sortedLower returns a lowercased, ascending copy of ids, matching how Postgres orders uuids.
func sortedLower(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strings.ToLower(id)
	}
	sort.Strings(out)
	return out
}
