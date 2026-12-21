package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// rowVersionBatchSize bounds the parameters of one row lock or version bump statement.
const rowVersionBatchSize = 5000

var bulkCellUpsertOnConflict = clause.OnConflict{
	Columns: []clause.Column{{Name: "rowId"}, {Name: "columnId"}},
	DoUpdates: clause.AssignmentColumns([]string{
		"valueText",
		"valueNumber",
		"valueBoolean",
		"valueDate",
		"valueJson",
		"rowResponse",
		"processingStatus",
		"errorMessage",
		"userErrorMessage",
		"validationError",
		"waterfallSuccessfulProviderId",
		"waterfallExecutionLog",
		"waterfallAttempts",
		"jobId",
		"rowVersion",
		"inputHash",
		"isManualOverride",
		"isStale",
		"updatedAt",
	}),
	Where: clause.Where{
		Exprs: []clause.Expression{
			gorm.Expr(`"CellData"."isManualOverride" = false OR EXCLUDED."isManualOverride" = true`),
		},
	},
}

// saveCellResultVersionedSQL writes one cell and bumps its row's version in one statement. The
// UPDATE of "TableRow" takes that row's lock, which serialises writers of the same row (and only
// that row) and makes the version a total order per row. The backend service writes the same
// shape (services/backend/data/cell_repo_version.go); the modules do not import each other.
const saveCellResultVersionedSQL = `
WITH v AS (
	UPDATE "TableRow" SET "version" = "version" + 1, "updatedAt" = now()
	WHERE "id" = ?::uuid RETURNING "version"
)
INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "valueNumber", "valueBoolean", "valueDate",
	"valueJson", "rowResponse", "processingStatus", "jobId", "errorMessage", "userErrorMessage", "validationError",
	"waterfallSuccessfulProviderId", "waterfallExecutionLog", "waterfallAttempts", "createdAt", "updatedAt", "rowVersion",
	"inputHash", "isManualOverride", "isStale")
SELECT ?::uuid, ?::uuid, ?::uuid, ?::text, ?::numeric, ?::boolean, ?::timestamptz,
	?::jsonb, ?::jsonb, ?::"CellDataStatus", NULLIF(?::text, '')::uuid, ?::text, ?::text, ?::text,
	?::uuid, ?::jsonb, ?::int, ?::timestamptz, ?::timestamptz, v."version",
	?::text, ?::boolean, ?::boolean FROM v
ON CONFLICT ("rowId", "columnId") DO UPDATE SET
	"valueText" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."valueText" ELSE EXCLUDED."valueText" END,
	"valueNumber" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."valueNumber" ELSE EXCLUDED."valueNumber" END,
	"valueBoolean" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."valueBoolean" ELSE EXCLUDED."valueBoolean" END,
	"valueDate" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."valueDate" ELSE EXCLUDED."valueDate" END,
	"valueJson" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."valueJson" ELSE EXCLUDED."valueJson" END,
	"rowResponse" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."rowResponse" ELSE EXCLUDED."rowResponse" END,
	"processingStatus" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."processingStatus" ELSE EXCLUDED."processingStatus" END,
	"errorMessage" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."errorMessage" ELSE EXCLUDED."errorMessage" END,
	"userErrorMessage" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."userErrorMessage" ELSE EXCLUDED."userErrorMessage" END,
	"validationError" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."validationError" ELSE EXCLUDED."validationError" END,
	"waterfallSuccessfulProviderId" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."waterfallSuccessfulProviderId" ELSE EXCLUDED."waterfallSuccessfulProviderId" END,
	"waterfallExecutionLog" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."waterfallExecutionLog" ELSE EXCLUDED."waterfallExecutionLog" END,
	"waterfallAttempts" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."waterfallAttempts" ELSE EXCLUDED."waterfallAttempts" END,
	"jobId" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."jobId" ELSE EXCLUDED."jobId" END,
	"rowVersion" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."rowVersion" ELSE EXCLUDED."rowVersion" END,
	"inputHash" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."inputHash" ELSE EXCLUDED."inputHash" END,
	"isManualOverride" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."isManualOverride" ELSE EXCLUDED."isManualOverride" END,
	"isStale" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."isStale" ELSE EXCLUDED."isStale" END,
	"updatedAt" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."updatedAt" ELSE EXCLUDED."updatedAt" END
RETURNING "rowVersion"`

// SaveCellResult writes a cell outcome. It is SaveCellResultVersioned without the version.
func (m *PostgresManager) SaveCellResult(ctx context.Context, cell entities.CellData) error {
	_, err := m.SaveCellResultVersioned(ctx, cell)
	return err
}

// SaveCellResultVersioned writes a cell outcome with INSERT ... ON CONFLICT DO UPDATE, increments
// the row's version in the same statement, stamps the cell with it and returns it. Handles both
// fresh runs (INSERT) and re-runs (UPDATE) atomically in a single round-trip. Status-only writes
// (PROCESSING, failed, skipped, ...) bump the version too, so a browser can order them.
// Value columns are always overwritten: pass nil value fields to record a status-only outcome.
// UserErrorMessage is cleared automatically when ErrorMessage is nil because the cell struct's
// zero value for *string is nil. A missing row is an error.
func (m *PostgresManager) SaveCellResultVersioned(ctx context.Context, cell entities.CellData) (int, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "save_cell_result")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.row_id", cell.RowID)
	m.setSpanAttribute(span, "db.column_id", cell.ColumnID)
	m.setSpanAttribute(span, "db.job_id", cell.JobID)
	m.setSpanAttribute(span, "db.processing_status", cell.ProcessingStatus)

	if cell.ID == "" {
		id, _ := uuid.NewV7()
		cell.ID = id.String()
	}

	if cell.WaterfallExecutionLog == "" {
		cell.WaterfallExecutionLog = "[]"
	}

	// Derive user-friendly error; UserErrorMessage stays nil when there is no error
	// (Go zero value for *string), which clears any stale value from a prior run.
	if cell.ErrorMessage != nil && *cell.ErrorMessage != "" {
		friendly := ConvertErrorToUserFriendly(*cell.ErrorMessage)
		cell.UserErrorMessage = &friendly
	}

	if cell.CreatedAt.IsZero() {
		cell.CreatedAt = time.Now()
	}
	cell.UpdatedAt = time.Now()
	if cell.ProcessingStatus == "" {
		cell.ProcessingStatus = "idle"
	}

	var rowVersion int
	err := m.DB.WithContext(ctx).Raw(saveCellResultVersionedSQL,
		cell.RowID,
		cell.ID, cell.RowID, cell.ColumnID, cell.ValueText, cell.ValueNumber, cell.ValueBoolean, cell.ValueDate,
		cell.ValueJson, cell.RowResponse, cell.ProcessingStatus, cell.JobID, cell.ErrorMessage, cell.UserErrorMessage, cell.ValidationError,
		cell.WaterfallSuccessfulProviderID, cell.WaterfallExecutionLog, cell.WaterfallAttempts, cell.CreatedAt, cell.UpdatedAt,
		cell.InputHash, cell.IsManualOverride, cell.IsStale,
	).Row().Scan(&rowVersion)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("row %s does not exist: %w", cell.RowID, gorm.ErrRecordNotFound)
	}

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(logrus.Fields{
			"row_id":            cell.RowID,
			"column_id":         cell.ColumnID,
			"processing_status": cell.ProcessingStatus,
		}).Error("Failed to save cell result")
		m.setSpanError(span, err)
		return 0, fmt.Errorf("failed to save cell result: %w", err)
	}

	m.Logger.WithFields(ctx, logrus.Fields{
		"row_id":            cell.RowID,
		"column_id":         cell.ColumnID,
		"processing_status": cell.ProcessingStatus,
		"job_id":            cell.JobID,
		"row_version":       rowVersion,
	}).Debug("Saved cell result")

	return rowVersion, nil
}

// BulkUpsertCells creates or updates multiple CellData records in a single database operation
// This is optimized for bulk operations like saving child column values from parent processing
func (m *PostgresManager) BulkUpsertCells(ctx context.Context, cells []entities.CellData) error {
	// Start tracing span
	spanCtx, span := m.startDataOperationSpan(ctx, "bulk_upsert_cells")
	defer m.endSpan(span)
	ctx = spanCtx

	if len(cells) == 0 {
		m.Logger.WithFields(ctx, logrus.Fields{}).Debug("BulkUpsertCells called with empty cells array, skipping")
		return nil
	}

	m.setSpanAttribute(span, "db.cells_count", len(cells))

	err := bulkUpsertCellsWithDB(m.DB.WithContext(ctx), cells)

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(logrus.Fields{
			"cells_count": len(cells),
		}).Error("Failed to bulk upsert CellData records")
		m.setSpanError(span, err)
		return fmt.Errorf("failed to bulk upsert cells: %w", err)
	}

	m.Logger.WithFields(ctx, logrus.Fields{
		"cells_count": len(cells),
	}).Debug("Successfully bulk upserted CellData records")

	return nil
}

// SkipQueuedCells marks the cells of rowIDs that jobID still holds "queued" and that have no value
// as "skipped" with message, so the grid shows why they did not run. Cells with a value stay
// queued and the job's completion restores their previous status, so no data is hidden.
// Cells are locked in (rowId, columnId) order, the order the other cell writers use.
func (m *PostgresManager) SkipQueuedCells(ctx context.Context, jobID string, rowIDs []string, message string) error {
	if jobID == "" || len(rowIDs) == 0 {
		return nil
	}
	for i := 0; i < len(rowIDs); i += rowVersionBatchSize {
		batch := rowIDs[i:min(i+rowVersionBatchSize, len(rowIDs))]
		if err := m.DB.WithContext(ctx).Exec(`
			UPDATE "CellData" SET "processingStatus" = 'skipped', "errorMessage" = ?, "userErrorMessage" = ?,
				"queuedFromStatus" = NULL, "waitingOnColumnId" = NULL, "updatedAt" = NOW()
			WHERE "id" IN (
				SELECT "id" FROM "CellData"
				WHERE "jobId" = ? AND "rowId" IN ? AND "processingStatus" = 'queued'
					AND COALESCE("valueText", '') = '' AND "valueNumber" IS NULL AND "valueBoolean" IS NULL
					AND "valueDate" IS NULL AND "valueJson" IS NULL
				ORDER BY "rowId", "columnId" FOR UPDATE
			) AND "processingStatus" = 'queued'`, message, message, jobID, batch).Error; err != nil {
			return fmt.Errorf("failed to mark queued cells skipped: %w", err)
		}
	}
	return nil
}

// bulkUpsertCellsWithDB writes cells in one transaction (a savepoint when db is already a
// transaction): it locks the affected rows in ascending id order, so two bulk writes cannot
// deadlock, bumps each row's version by its number of cells in the call, then upserts the cells
// stamped with their row's new version. The backend service uses the same order
// (services/backend/data/cell_repo_version.go).
func bulkUpsertCellsWithDB(db *gorm.DB, cells []entities.CellData) error {
	if len(cells) == 0 {
		return nil
	}

	cellsToInsert := prepareCellsForUpsert(cells)
	return db.Transaction(func(tx *gorm.DB) error {
		counts := make(map[string]int)
		for _, cell := range cellsToInsert {
			counts[cell.RowID]++
		}
		rowIDs := make([]string, 0, len(counts))
		for id := range counts {
			rowIDs = append(rowIDs, id)
		}
		sort.Strings(rowIDs)

		locked := 0
		for i := 0; i < len(rowIDs); i += rowVersionBatchSize {
			batch := rowIDs[i:min(i+rowVersionBatchSize, len(rowIDs))]
			var ids []string
			if err := tx.Raw(`SELECT id FROM "TableRow" WHERE id IN ? ORDER BY id FOR UPDATE`, batch).Scan(&ids).Error; err != nil {
				return fmt.Errorf("failed to lock rows: %w", err)
			}
			locked += len(ids)
		}
		if locked != len(rowIDs) {
			return fmt.Errorf("failed to lock rows: %d of %d rows exist: %w", locked, len(rowIDs), gorm.ErrRecordNotFound)
		}

		versions := make(map[string]int, len(rowIDs))
		for i := 0; i < len(rowIDs); i += rowVersionBatchSize {
			batch := rowIDs[i:min(i+rowVersionBatchSize, len(rowIDs))]
			placeholders := make([]string, len(batch))
			args := make([]interface{}, 0, len(batch)*2)
			for j, id := range batch {
				placeholders[j] = "(?::uuid, ?::int)"
				args = append(args, id, counts[id])
			}
			var bumped []struct {
				ID      string `gorm:"column:id"`
				Version int    `gorm:"column:version"`
			}
			if err := tx.Raw(`UPDATE "TableRow" t SET "version" = t."version" + n.cnt, "updatedAt" = now()
				FROM (VALUES `+strings.Join(placeholders, ", ")+`) AS n(id, cnt)
				WHERE t."id" = n.id RETURNING t."id" AS id, t."version" AS version`, args...).Scan(&bumped).Error; err != nil {
				return fmt.Errorf("failed to bump row versions: %w", err)
			}
			for _, b := range bumped {
				versions[b.ID] = b.Version
			}
		}
		for i := range cellsToInsert {
			cellsToInsert[i].RowVersion = versions[cellsToInsert[i].RowID]
		}

		// Upsert in (rowId, columnId) order, the order the backend writers lock cells in, so two
		// bulk writes cannot deadlock on each other's cells.
		sort.Slice(cellsToInsert, func(i, j int) bool {
			if cellsToInsert[i].RowID != cellsToInsert[j].RowID {
				return cellsToInsert[i].RowID < cellsToInsert[j].RowID
			}
			return cellsToInsert[i].ColumnID < cellsToInsert[j].ColumnID
		})

		for i := 0; i < len(cellsToInsert); i += cellInsertChunkSize {
			end := i + cellInsertChunkSize
			if end > len(cellsToInsert) {
				end = len(cellsToInsert)
			}
			chunk := cellsToInsert[i:end]
			if err := tx.Clauses(bulkCellUpsertOnConflict).Create(&chunk).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func prepareCellsForUpsert(cells []entities.CellData) []entities.CellData {
	cellsToInsert := make([]entities.CellData, 0, len(cells))
	for _, cell := range cells {
		if cell.ID == "" {
			cellID, _ := uuid.NewV7()
			cell.ID = cellID.String()
		}
		if cell.WaterfallExecutionLog == "" {
			cell.WaterfallExecutionLog = "[]"
		}
		if cell.ErrorMessage != nil && *cell.ErrorMessage != "" {
			userFriendlyError := ConvertErrorToUserFriendly(*cell.ErrorMessage)
			cell.UserErrorMessage = &userFriendlyError
		}
		if cell.CreatedAt.IsZero() {
			cell.CreatedAt = time.Now()
		}
		cell.UpdatedAt = time.Now()
		cellsToInsert = append(cellsToInsert, cell)
	}

	return cellsToInsert
}

// GetCell retrieves a specific cell by rowId and columnId
func (m *PostgresManager) GetCell(ctx context.Context, rowID string, columnID string) (*entities.CellData, error) {
	// Start tracing span
	spanCtx, span := m.startDataOperationSpan(ctx, "get_cell")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.row_id", rowID)
	m.setSpanAttribute(span, "db.column_id", columnID)

	var cell entities.CellData
	err := m.DB.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Select("cd.*").
		Joins("JOIN "+entities.TableColumn{}.TableName()+" tc ON tc.id = cd.\"columnId\" AND tc.\"deletedAt\" IS NULL").
		Joins("JOIN "+entities.TableRow{}.TableName()+" tr ON tr.id = cd.\"rowId\" AND tr.\"deletedAt\" IS NULL").
		Where("cd.\"rowId\" = ? AND cd.\"columnId\" = ?", rowID, columnID).
		First(&cell).Error

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(logrus.Fields{
			"row_id":    rowID,
			"column_id": columnID,
		}).Error("Failed to get CellData record")
		m.setSpanError(span, err)
		return nil, fmt.Errorf("failed to get cell_data: %w", err)
	}

	// Populate the Value field from typed fields
	PopulateCellValue(&cell)

	return &cell, nil
}

// crossTableRowLockNamespace is the Postgres advisory-lock namespace for per-table
// serialization of cross-table placeholder-row creation. Using a dedicated namespace
// isolates this feature from any other pg_advisory_xact_lock callers in the system,
// so a hashtext collision on a table ID can't deadlock against an unrelated user.
const crossTableRowLockNamespace int32 = 0x7461626C // "tabl"

// Row ordering contract: rows within a table are ordered by (createdAt ASC, id ASC).
// id is a UUIDv7 (time-ordered) so it is a stable, deterministic tie-breaker when two
// rows share a microsecond-precision createdAt timestamp. Every query that maps
// between a row's absolute position and its ID MUST use this composite ordering.

// GetRowIDByIndex returns the row ID at the given 0-based index in a table.
// Used for cross-table output_mapping writes.
func (m *PostgresManager) GetRowIDByIndex(ctx context.Context, tableInstanceID string, rowIndex int) (string, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "get_row_id_by_index")
	defer m.endSpan(span)
	ctx = spanCtx

	var rowID string
	err := m.DB.WithContext(ctx).
		Table("\"TableRow\"").
		Select("id").
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableInstanceID).
		Order("\"createdAt\" ASC, id ASC").
		Offset(rowIndex).
		Limit(1).
		Scan(&rowID).Error
	if err != nil || rowID == "" {
		return "", fmt.Errorf("row not found (tableInstanceId=%s, rowIndex=%d): %w", tableInstanceID, rowIndex, err)
	}
	return rowID, nil
}

// GetRowIndexByID returns the 0-based position of a row within its table.
// Used to find the source row's actual position so cross-table output writes target the correct row
// even when the job processes a subset of rows (e.g. single-row trigger).
func (m *PostgresManager) GetRowIndexByID(ctx context.Context, tableInstanceID string, rowID string) (int, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "get_row_index_by_id")
	defer m.endSpan(span)
	ctx = spanCtx

	// Step 1: fetch both createdAt AND id of the row whose index we need.
	// Both fields are needed because ordering uses (createdAt, id) as a composite key;
	// counting "rows before me" must use the same tuple comparison to be consistent.
	var target struct {
		CreatedAt time.Time `gorm:"column:createdAt"`
		ID        string    `gorm:"column:id"`
	}
	err := m.DB.WithContext(ctx).
		Table("\"TableRow\"").
		Select("\"createdAt\", id").
		Where("id = ? AND \"deletedAt\" IS NULL", rowID).
		Scan(&target).Error
	if err != nil {
		return 0, fmt.Errorf("failed to get row createdAt (rowId=%s): %w", rowID, err)
	}
	if target.ID == "" {
		return 0, fmt.Errorf("row not found (rowId=%s)", rowID)
	}

	// Step 2: count how many non-deleted rows in the same table precede this row under
	// the (createdAt ASC, id ASC) ordering. That count is the 0-based index.
	// Row-value comparison `(a, b) < (x, y)` is the SQL-standard way to express
	// "a < x OR (a = x AND b < y)" without risking an off-by-one on ties.
	var count int64
	err = m.DB.WithContext(ctx).
		Table("\"TableRow\"").
		Where(`"tableInstanceId" = ? AND "deletedAt" IS NULL AND ("createdAt", id) < (?, ?)`,
			tableInstanceID, target.CreatedAt, target.ID).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count preceding rows (tableInstanceId=%s, rowId=%s): %w", tableInstanceID, rowID, err)
	}
	return int(count), nil
}

// GetOrCreateRowIDByIndex returns the row ID at the given 0-based index in a table, creating
// empty placeholder rows up to that index if the table has fewer rows. Used by cross-table
// output_mapping so every source row has a 1:1 corresponding target row — source row 0 writes
// into target row 0, source row N writes into target row N, creating target rows on-demand.
//
// Concurrency: wrapped in a transaction with a per-table advisory lock so parallel row workers
// never produce duplicate rows at the same index. createdByUserID may be empty ("") for
// system-created placeholders.
func (m *PostgresManager) GetOrCreateRowIDByIndex(
	ctx context.Context,
	tableInstanceID string,
	rowIndex int,
	createdByUserID string,
) (string, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "get_or_create_row_id_by_index")
	defer m.endSpan(span)
	ctx = spanCtx

	if rowIndex < 0 {
		return "", fmt.Errorf("rowIndex must be >= 0, got %d", rowIndex)
	}

	// Fast path: row already exists. Skips the transaction overhead for the common case.
	if rowID, err := m.GetRowIDByIndex(ctx, tableInstanceID, rowIndex); err == nil && rowID != "" {
		return rowID, nil
	}

	var resultRowID string
	txErr := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Advisory lock held until transaction commits/rolls back. Two concurrent calls for the
		// same table serialize here so they can't both decide to create a row at the same index.
		// The 2-arg form with a dedicated namespace isolates this feature from any other
		// advisory-lock callers so hashtext collisions on table IDs can't cause false contention
		// with unrelated subsystems.
		if err := tx.Exec(
			"SELECT pg_advisory_xact_lock(?, hashtext(?))",
			crossTableRowLockNamespace, tableInstanceID,
		).Error; err != nil {
			return fmt.Errorf("failed to acquire advisory lock: %w", err)
		}

		// Re-check row count under the lock (double-checked locking).
		var count int64
		if err := tx.Table("\"TableRow\"").
			Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableInstanceID).
			Count(&count).Error; err != nil {
			return fmt.Errorf("failed to count target rows: %w", err)
		}

		if int(count) > rowIndex {
			// Another worker filled the gap while we were waiting; just read the row.
			// Ordering must match GetRowIDByIndex/GetRowIndexByID — composite key.
			var id string
			readErr := tx.Table("\"TableRow\"").
				Select("id").
				Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableInstanceID).
				Order("\"createdAt\" ASC, id ASC").
				Offset(rowIndex).
				Limit(1).
				Scan(&id).Error
			if readErr != nil || id == "" {
				return fmt.Errorf("row not found after lock (tableInstanceId=%s, rowIndex=%d): %w", tableInstanceID, rowIndex, readErr)
			}
			resultRowID = id
			return nil
		}

		// Create enough placeholder rows to reach (and include) rowIndex.
		toCreate := rowIndex - int(count) + 1
		newRows := make([]entities.TableRow, 0, toCreate)
		baseTime := time.Now()
		var userPtr *string
		if createdByUserID != "" {
			uid := createdByUserID
			userPtr = &uid
		}
		for i := 0; i < toCreate; i++ {
			id, _ := uuid.NewV7()
			// Stagger timestamps by 1µs so createdAt ASC ordering is deterministic.
			ts := baseTime.Add(time.Duration(i) * time.Microsecond)
			newRows = append(newRows, entities.TableRow{
				ID:              id.String(),
				TableInstanceID: tableInstanceID,
				Version:         1,
				ExecutionCount:  0,
				CreatedByUserID: userPtr,
				UpdatedByUserID: userPtr,
				CreatedAt:       ts,
				UpdatedAt:       ts,
			})
		}
		if err := tx.Create(&newRows).Error; err != nil {
			return fmt.Errorf("failed to create placeholder target rows: %w", err)
		}

		// The row at the requested index is the last one we just created.
		resultRowID = newRows[len(newRows)-1].ID
		return nil
	})
	if txErr != nil {
		return "", txErr
	}
	return resultRowID, nil
}

// ErrCrossTableRefOutOfScope is returned when a cross-table reference points at a table outside the
// workspace of the table being run, or when the table being run is unknown.
var ErrCrossTableRefOutOfScope = errors.New("cross-table reference is outside the workspace of the table being run")

// GetCellByTableAndColumn fetches the cell for a specific column in a foreign table, matched
// by row-index (0-based). Rows are ordered by createdAt ASC so row 0 of table B aligns with
// row 0 of table A. This is used for cross-table input_mapping resolution at execution time.
//
// sourceTableID is the table being run. The referenced table must be in the same workspace as
// that table and the column must belong to the referenced table; both are part of the queries,
// so a reference to another workspace reads nothing and returns ErrCrossTableRefOutOfScope.
func (m *PostgresManager) GetCellByTableAndColumn(ctx context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "get_cell_by_table_and_column")
	defer m.endSpan(span)
	ctx = spanCtx

	if sourceTableID == "" {
		return nil, ErrCrossTableRefOutOfScope
	}

	var rowID string
	err := m.DB.WithContext(ctx).
		Table(`"TableRow" AS r`).
		Select("r.id").
		Joins(`JOIN "TableInstance" ref ON ref.id = r."tableInstanceId"`).
		Joins(`JOIN "TableInstance" src ON src.id = ? AND src."workspaceId" = ref."workspaceId"`, sourceTableID).
		Where(`r."tableInstanceId" = ? AND r."deletedAt" IS NULL`, tableInstanceID).
		Order(`r."createdAt" ASC, r.id ASC`).
		Offset(rowIndex).
		Limit(1).
		Scan(&rowID).Error
	if err != nil || rowID == "" {
		if err == nil && !m.tablesShareWorkspace(ctx, sourceTableID, tableInstanceID) {
			m.Logger.WithFields(ctx, map[string]interface{}{
				"source_table_id":     sourceTableID,
				"referenced_table_id": tableInstanceID,
				"referenced_column":   columnID,
			}).Warn("Cross-table reference outside the workspace of the table being run; not resolved")
			return nil, ErrCrossTableRefOutOfScope
		}
		return nil, fmt.Errorf("cross-table row not found (tableInstanceId=%s, rowIndex=%d): %w", tableInstanceID, rowIndex, err)
	}

	var cell entities.CellData
	err = m.DB.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Select("cd.*").
		Joins("JOIN "+entities.TableColumn{}.TableName()+" tc ON tc.id = cd.\"columnId\" AND tc.\"deletedAt\" IS NULL AND tc.\"tableInstanceId\" = ?", tableInstanceID).
		Where("cd.\"rowId\" = ? AND cd.\"columnId\" = ?", rowID, columnID).
		First(&cell).Error
	if err != nil {
		return nil, fmt.Errorf("cross-table cell not found (columnId=%s, rowId=%s): %w", columnID, rowID, err)
	}
	PopulateCellValue(&cell)
	return &cell, nil
}

const writeToTableLockNamespace int32 = 0x77747462 // "wttb"

func findEarliestMatchingRowID(ctx context.Context, db *gorm.DB, targetTableID, matchColumnID, searchValue string) (string, error) {
	var rowID string
	err := db.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Select("tr.id").
		Joins(`JOIN "TableRow" tr ON tr.id = cd."rowId" AND tr."deletedAt" IS NULL`).
		Where(`tr."tableInstanceId" = ? AND cd."columnId" = ? AND cd."valueText" IS NOT NULL AND lower(cd."valueText") = lower(?)`,
			targetTableID, matchColumnID, searchValue).
		Order(`tr."createdAt" ASC, cd."createdAt" ASC, tr.id ASC`).
		Limit(1).
		Scan(&rowID).Error
	if err != nil {
		return "", err
	}
	if rowID != "" {
		return rowID, nil
	}

	if num, parseErr := strconv.ParseFloat(strings.TrimSpace(searchValue), 64); parseErr == nil {
		err = db.WithContext(ctx).
			Table(entities.CellData{}.TableName()+" AS cd").
			Select("tr.id").
			Joins(`JOIN "TableRow" tr ON tr.id = cd."rowId" AND tr."deletedAt" IS NULL`).
			Where(`tr."tableInstanceId" = ? AND cd."columnId" = ? AND cd."valueText" IS NULL AND cd."valueNumber" = ?`,
				targetTableID, matchColumnID, num).
			Order(`tr."createdAt" ASC, cd."createdAt" ASC, tr.id ASC`).
			Limit(1).
			Scan(&rowID).Error
		if err != nil {
			return "", err
		}
		if rowID != "" {
			return rowID, nil
		}
	}

	if bVal, parseErr := parseLookupBool(searchValue); parseErr == nil {
		err = db.WithContext(ctx).
			Table(entities.CellData{}.TableName()+" AS cd").
			Select("tr.id").
			Joins(`JOIN "TableRow" tr ON tr.id = cd."rowId" AND tr."deletedAt" IS NULL`).
			Where(`tr."tableInstanceId" = ? AND cd."columnId" = ? AND cd."valueText" IS NULL AND cd."valueBoolean" = ?`,
				targetTableID, matchColumnID, bVal).
			Order(`tr."createdAt" ASC, cd."createdAt" ASC, tr.id ASC`).
			Limit(1).
			Scan(&rowID).Error
		if err != nil {
			return "", err
		}
	}

	return rowID, nil
}

func parseLookupBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("not a boolean")
	}
}

// LookupCellByKey finds the earliest (createdAt ASC) non-deleted row in targetTableID whose
// matchColumnID matches searchValue (case-insensitive) and returns the cell for returnColumnID.
// When returnColumnID is empty, it returns a CellData carrying only the matched RowID.
// Scoped to the workspace of sourceTableID.
func (m *PostgresManager) LookupCellByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "lookup_cell_by_key")
	defer m.endSpan(span)
	ctx = spanCtx

	if err := m.CheckCrossTableTarget(ctx, sourceTableID, targetTableID, matchColumnID); err != nil {
		return nil, err
	}
	if returnColumnID != "" {
		if err := m.CheckCrossTableTarget(ctx, sourceTableID, targetTableID, returnColumnID); err != nil {
			return nil, err
		}
	}
	if searchValue == "" {
		return nil, nil
	}

	matchedRowID, err := findEarliestMatchingRowID(ctx, m.DB, targetTableID, matchColumnID, searchValue)
	if err != nil {
		return nil, fmt.Errorf("lookup cell by key (tableId=%s, columnId=%s): %w", targetTableID, matchColumnID, err)
	}
	if matchedRowID == "" {
		return nil, nil
	}
	if returnColumnID == "" {
		return &entities.CellData{RowID: matchedRowID}, nil
	}

	var cell entities.CellData
	err = m.DB.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Select("cd.*").
		Where(`cd."rowId" = ? AND cd."columnId" = ?`, matchedRowID, returnColumnID).
		First(&cell).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &entities.CellData{RowID: matchedRowID, ColumnID: returnColumnID}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to fetch lookup return cell (rowId=%s, columnId=%s): %w", matchedRowID, returnColumnID, err)
	}
	PopulateCellValue(&cell)
	return &cell, nil
}

// LookupCountByKey counts non-deleted rows in targetTableID whose matchColumnID matches searchValue.
// Scoped to the workspace of sourceTableID.
func (m *PostgresManager) LookupCountByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "lookup_count_by_key")
	defer m.endSpan(span)
	ctx = spanCtx

	if err := m.CheckCrossTableTarget(ctx, sourceTableID, targetTableID, matchColumnID); err != nil {
		return 0, err
	}
	if searchValue == "" {
		return 0, nil
	}

	var count int64
	err := m.DB.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Joins(`JOIN "TableRow" tr ON tr.id = cd."rowId" AND tr."deletedAt" IS NULL`).
		Where(`tr."tableInstanceId" = ? AND cd."columnId" = ? AND cd."valueText" IS NOT NULL AND lower(cd."valueText") = lower(?)`,
			targetTableID, matchColumnID, searchValue).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("lookup count by key (tableId=%s, columnId=%s): %w", targetTableID, matchColumnID, err)
	}
	if count > 0 {
		return int(count), nil
	}

	if num, parseErr := strconv.ParseFloat(strings.TrimSpace(searchValue), 64); parseErr == nil {
		err = m.DB.WithContext(ctx).
			Table(entities.CellData{}.TableName()+" AS cd").
			Joins(`JOIN "TableRow" tr ON tr.id = cd."rowId" AND tr."deletedAt" IS NULL`).
			Where(`tr."tableInstanceId" = ? AND cd."columnId" = ? AND cd."valueText" IS NULL AND cd."valueNumber" = ?`,
				targetTableID, matchColumnID, num).
			Count(&count).Error
		if err != nil {
			return 0, fmt.Errorf("lookup count numeric by key (tableId=%s, columnId=%s): %w", targetTableID, matchColumnID, err)
		}
		if count > 0 {
			return int(count), nil
		}
	}

	if bVal, parseErr := parseLookupBool(searchValue); parseErr == nil {
		err = m.DB.WithContext(ctx).
			Table(entities.CellData{}.TableName()+" AS cd").
			Joins(`JOIN "TableRow" tr ON tr.id = cd."rowId" AND tr."deletedAt" IS NULL`).
			Where(`tr."tableInstanceId" = ? AND cd."columnId" = ? AND cd."valueText" IS NULL AND cd."valueBoolean" = ?`,
				targetTableID, matchColumnID, bVal).
			Count(&count).Error
		if err != nil {
			return 0, fmt.Errorf("lookup count bool by key (tableId=%s, columnId=%s): %w", targetTableID, matchColumnID, err)
		}
	}

	return int(count), nil
}

// UpsertRowByKey finds the earliest row in targetTableID where dedupKeyColumnID matches dedupKeyValue
// (or creates a new TableRow when dedupKeyColumnID/dedupKeyValue is empty or no match exists) and
// atomically upserts all cells in cellValues. Scoped to sourceTableID's workspace.
func (m *PostgresManager) UpsertRowByKey(
	ctx context.Context,
	sourceTableID, targetTableID, dedupKeyColumnID, dedupKeyValue, createdByUserID string,
	cellValues map[string]any,
) (string, bool, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "upsert_row_by_key")
	defer m.endSpan(span)
	ctx = spanCtx

	if dedupKeyColumnID != "" {
		if err := m.CheckCrossTableTarget(ctx, sourceTableID, targetTableID, dedupKeyColumnID); err != nil {
			return "", false, err
		}
	}
	colIDs := make([]string, 0, len(cellValues))
	for colID := range cellValues {
		colIDs = append(colIDs, colID)
	}
	sort.Strings(colIDs)
	for _, colID := range colIDs {
		if err := m.CheckCrossTableTarget(ctx, sourceTableID, targetTableID, colID); err != nil {
			return "", false, err
		}
	}
	if len(colIDs) == 0 && !m.tablesShareWorkspace(ctx, sourceTableID, targetTableID) {
		return "", false, ErrCrossTableRefOutOfScope
	}

	var resultRowID string
	var created bool
	txErr := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if dedupKeyColumnID != "" && dedupKeyValue != "" {
			lockKey := targetTableID + ":" + strings.ToLower(dedupKeyValue)
			if err := tx.Exec(
				"SELECT pg_advisory_xact_lock(?, hashtext(?))",
				writeToTableLockNamespace, lockKey,
			).Error; err != nil {
				return fmt.Errorf("failed to acquire write-to-table advisory lock: %w", err)
			}
			matchedID, err := findEarliestMatchingRowID(ctx, tx, targetTableID, dedupKeyColumnID, dedupKeyValue)
			if err != nil {
				return fmt.Errorf("failed to lookup existing row for upsert: %w", err)
			}
			resultRowID = matchedID
		}

		if resultRowID == "" {
			id, _ := uuid.NewV7()
			now := time.Now()
			var userPtr *string
			if createdByUserID != "" {
				uid := createdByUserID
				userPtr = &uid
			}
			newRow := entities.TableRow{
				ID:              id.String(),
				TableInstanceID: targetTableID,
				Version:         1,
				ExecutionCount:  0,
				CreatedByUserID: userPtr,
				UpdatedByUserID: userPtr,
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			if err := tx.Create(&newRow).Error; err != nil {
				return fmt.Errorf("failed to create target row: %w", err)
			}
			resultRowID = newRow.ID
			created = true
		}

		if len(colIDs) > 0 {
			cells := make([]entities.CellData, 0, len(colIDs))
			for _, colID := range colIDs {
				cell := entities.CellData{
					RowID:            resultRowID,
					ColumnID:         colID,
					ProcessingStatus: entities.CellStatusCompleted,
				}
				if err := SetValueInCell(&cell, cellValues[colID]); err != nil {
					return fmt.Errorf("failed to encode cell value for column %s: %w", colID, err)
				}
				cells = append(cells, cell)
			}
			if err := bulkUpsertCellsWithDB(tx, cells); err != nil {
				return fmt.Errorf("failed to upsert target cells: %w", err)
			}
		}
		return nil
	})
	if txErr != nil {
		return "", false, txErr
	}
	return resultRowID, created, nil
}

// CheckCrossTableTarget is the scope check for cross-table output references and for
// reads of a referenced column outside the read path above. It returns nil only when
// columnID is a live column of targetTableID and targetTableID is in the same workspace as
// sourceTableID, the table being run. Otherwise it logs a warning with the ids and returns
// ErrCrossTableRefOutOfScope; callers must then write, read and publish nothing for it.
// Same-table use passes sourceTableID as targetTableID.
func (m *PostgresManager) CheckCrossTableTarget(ctx context.Context, sourceTableID, targetTableID, columnID string) error {
	spanCtx, span := m.startDataOperationSpan(ctx, "check_cross_table_target")
	defer m.endSpan(span)
	ctx = spanCtx

	var n int64
	if sourceTableID != "" && targetTableID != "" && columnID != "" {
		err := m.DB.WithContext(ctx).
			Table(`"TableColumn" AS tc`).
			Joins(`JOIN "TableInstance" ref ON ref.id = tc."tableInstanceId"`).
			Joins(`JOIN "TableInstance" src ON src."workspaceId" = ref."workspaceId"`).
			Where(`tc.id = ? AND tc."tableInstanceId" = ? AND tc."deletedAt" IS NULL AND src.id = ?`, columnID, targetTableID, sourceTableID).
			Count(&n).Error
		if err != nil {
			return fmt.Errorf("check cross-table target (sourceTableId=%s, targetTableId=%s): %w", sourceTableID, targetTableID, err)
		}
	}
	if n == 0 {
		m.Logger.WithFields(ctx, map[string]interface{}{
			"source_table_id":     sourceTableID,
			"referenced_table_id": targetTableID,
			"referenced_column":   columnID,
		}).Warn("Cross-table target outside the workspace of the table being run, or column not in the referenced table; skipped")
		return ErrCrossTableRefOutOfScope
	}
	return nil
}

// tablesShareWorkspace reports whether both tables exist and are in the same workspace. It is
// only used to tell an out-of-workspace reference from an empty table when a lookup finds no row.
func (m *PostgresManager) tablesShareWorkspace(ctx context.Context, tableA, tableB string) bool {
	var n int64
	err := m.DB.WithContext(ctx).
		Table(`"TableInstance" AS a`).
		Joins(`JOIN "TableInstance" b ON b."workspaceId" = a."workspaceId"`).
		Where("a.id = ? AND b.id = ?", tableA, tableB).
		Count(&n).Error
	return err == nil && n > 0
}

// qualifyCellDataFields prefixes bare CellData column names with `cd.` and quotes camelCase
// identifiers so JOIN queries against TableColumn / TableRow never fail with SQLSTATE 42702.
func qualifyCellDataFields(fields []string) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		trimmed := strings.TrimSpace(f)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, ".") || strings.Contains(trimmed, "(") || strings.Contains(trimmed, " ") || trimmed == "*" {
			out = append(out, trimmed)
			continue
		}
		clean := strings.Trim(trimmed, `"`)
		out = append(out, fmt.Sprintf(`cd."%s"`, clean))
	}
	return out
}

// GetCellsByRow retrieves all cells for a given rowId.
// Returns a map of columnId -> CellData for easy lookup.
// fields limits the columns returned; pass nil to select all columns.
func (m *PostgresManager) GetCellsByRow(ctx context.Context, rowID string, fields []string) (map[string]*entities.CellData, error) {
	// Start tracing span
	spanCtx, span := m.startDataOperationSpan(ctx, "get_cells_by_row")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.row_id", rowID)

	var cells []*entities.CellData
	q := m.DB.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Select("cd.*").
		Joins("JOIN "+entities.TableColumn{}.TableName()+" tc ON tc.id = cd.\"columnId\" AND tc.\"deletedAt\" IS NULL").
		Joins("JOIN "+entities.TableRow{}.TableName()+" tr ON tr.id = cd.\"rowId\" AND tr.\"deletedAt\" IS NULL").
		Where("cd.\"rowId\" = ?", rowID)
	if len(fields) > 0 {
		q = q.Select(qualifyCellDataFields(fields))
	}
	err := q.Find(&cells).Error

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(logrus.Fields{
			"row_id": rowID,
		}).Error("Failed to get CellData records by row")
		m.setSpanError(span, err)
		return nil, fmt.Errorf("failed to get cells by row: %w", err)
	}

	m.setSpanAttribute(span, "db.cells_count", len(cells))

	// Populate Value field for each cell
	for i := range cells {
		PopulateCellValue(cells[i])
	}

	// Convert to map for easy lookup
	cellMap := make(map[string]*entities.CellData)
	for i := range cells {
		cellMap[cells[i].ColumnID] = cells[i]
	}

	return cellMap, nil
}

// GetLastNCellsByColumn retrieves the most recently created N cells for a given columnId.
// Used for incremental dedup: load the last page-worth of values to compare against
// newly fetched API results before appending.
// fields limits the columns returned; pass nil to select all columns.
func (m *PostgresManager) GetLastNCellsByColumn(ctx context.Context, columnID string, n int, fields []string) ([]*entities.CellData, error) {
	var cells []*entities.CellData
	q := m.DB.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Select("cd.*").
		Joins("JOIN "+entities.TableColumn{}.TableName()+" tc ON tc.id = cd.\"columnId\" AND tc.\"deletedAt\" IS NULL").
		Where("cd.\"columnId\" = ?", columnID).
		Order("cd.\"createdAt\" DESC").
		Limit(n)
	if len(fields) > 0 {
		q = q.Select(qualifyCellDataFields(fields))
	}
	err := q.Find(&cells).Error

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(logrus.Fields{
			"column_id": columnID,
			"limit":     n,
		}).Error("Failed to get last N CellData records by column")
		return nil, fmt.Errorf("failed to get last %d cells by column: %w", n, err)
	}

	return cells, nil
}

// GetCellsByRowsAndColumns retrieves cells for multiple rows in a single query.
// columnIDs is optional: pass a non-empty slice to filter to specific columns (e.g. for a
// column-level run where only ColumnSequence ∪ upstreamColumnIDs are needed), or pass nil/empty
// to fetch all columns for the given rows (e.g. for a full workflow run). Fetching all columns
// is less selective and will return more data, so prefer passing columnIDs when the execution
// scope is known.
// fields limits the DB columns returned; pass nil to select all fields.
func (m *PostgresManager) GetCellsByRowsAndColumns(ctx context.Context, rowIDs []string, columnIDs []string, fields []string) ([]*entities.CellData, error) {
	if len(rowIDs) == 0 {
		return []*entities.CellData{}, nil
	}

	var cells []*entities.CellData
	q := m.DB.WithContext(ctx).
		Table(entities.CellData{}.TableName()+" AS cd").
		Select("cd.*").
		Joins("JOIN "+entities.TableColumn{}.TableName()+" tc ON tc.id = cd.\"columnId\" AND tc.\"deletedAt\" IS NULL").
		Joins("JOIN "+entities.TableRow{}.TableName()+" tr ON tr.id = cd.\"rowId\" AND tr.\"deletedAt\" IS NULL").
		Where("cd.\"rowId\" IN ?", rowIDs)
	if len(columnIDs) > 0 {
		q = q.Where("cd.\"columnId\" IN ?", columnIDs)
	}
	if len(fields) > 0 {
		q = q.Select(qualifyCellDataFields(fields))
	}
	err := q.Find(&cells).Error

	columnScope := "all"
	if len(columnIDs) > 0 {
		columnScope = fmt.Sprintf("%d", len(columnIDs))
	}

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(logrus.Fields{
			"row_count":    len(rowIDs),
			"column_scope": columnScope,
		}).Error("Failed to get CellData records by rows and columns")
		return nil, fmt.Errorf("failed to get cells by rows and columns: %w", err)
	}

	// Populate Value field for each cell
	for i := range cells {
		PopulateCellValue(cells[i])
	}

	return cells, nil
}

// SetValueInCell automatically detects the type and sets the appropriate typed field
func SetValueInCell(cell *entities.CellData, value interface{}) error {
	cell.Value = value
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case string:
		cell.ValueText = &v
	case int:
		floatVal := float64(v)
		cell.ValueNumber = &floatVal
	case int64:
		floatVal := float64(v)
		cell.ValueNumber = &floatVal
	case float64:
		cell.ValueNumber = &v
	case float32:
		floatVal := float64(v)
		cell.ValueNumber = &floatVal
	case bool:
		cell.ValueBoolean = &v
	case time.Time:
		cell.ValueDate = &v
	case []byte:
		// Handle []byte specially - don't marshal it (would cause base64 encoding)
		// Instead, treat it as a JSON string directly
		jsonStr := string(v)
		cell.ValueJson = &jsonStr
	default:
		// Complex types (objects, arrays) → JSON
		jsonBytes, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("failed to marshal value to JSON: %w", err)
		}
		jsonStr := string(jsonBytes)
		cell.ValueJson = &jsonStr
	}

	return nil
}

// ExtractValueFromCell reads the value from typed fields in priority order
// It also populates the cell.Value field for convenient access
func ExtractValueFromCell(cell *entities.CellData) interface{} {
	// Priority order: Text → Number → Boolean → Date → Json
	if cell.ValueText != nil {
		cell.Value = *cell.ValueText
		return *cell.ValueText
	}
	if cell.ValueNumber != nil {
		cell.Value = *cell.ValueNumber
		return *cell.ValueNumber
	}
	if cell.ValueBoolean != nil {
		cell.Value = *cell.ValueBoolean
		return *cell.ValueBoolean
	}
	if cell.ValueDate != nil {
		cell.Value = *cell.ValueDate
		return *cell.ValueDate
	}
	if cell.ValueJson != nil {
		// Unmarshal JSON to interface{}
		var jsonValue interface{}
		if err := json.Unmarshal([]byte(*cell.ValueJson), &jsonValue); err == nil {
			cell.Value = jsonValue
			return jsonValue
		}
		// Return as string if unmarshal fails
		cell.Value = *cell.ValueJson
		return *cell.ValueJson
	}

	cell.Value = nil
	return nil
}

// PopulateCellValue is a helper that populates the cell.Value field from typed fields
// This should be called after reading a cell from the database
func PopulateCellValue(cell *entities.CellData) {
	ExtractValueFromCell(cell)
}
