package data

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

// PostgreSQL's extended protocol is limited to 65535 bind parameters per
// statement. Chunk sizes are chosen so that (chunk × fields_per_record) stays
// comfortably below that ceiling.
//
//	TableRow  : 9 stored fields  → 5000 × 9  = 45 000  ✓
//	CellData  : 15 stored fields → 2000 × 15 = 30 000  ✓
const (
	rowInsertChunkSize                      = 5000
	cellInsertChunkSize                     = 2000
	expansionReservationLockNamespace int32 = 0x72657376 // "resv"
)

// batchInsert inserts items in chunks so that the total number of PostgreSQL
// bind parameters never exceeds 65 535 in a single statement.
// Returns an error immediately if chunkSize <= 0 to prevent an infinite loop.
func batchInsert[T any](tx *gorm.DB, items []T, chunkSize int) error {
	if chunkSize <= 0 {
		return fmt.Errorf("batchInsert: chunkSize must be > 0, got %d", chunkSize)
	}
	for i := 0; i < len(items); i += chunkSize {
		end := i + chunkSize
		if end > len(items) {
			end = len(items)
		}
		chunk := items[i:end]
		if err := tx.Create(&chunk).Error; err != nil {
			return err
		}
	}
	return nil
}

// emptyRowAntiJoinClause matches live rows with no cell that holds a value or is processing.
// A run writes value-less queued cells on every row it covers and leaves them idle afterwards,
// so "no CellData at all" would stop blank rows from ever being reused.
func emptyRowAntiJoinClause() string {
	return fmt.Sprintf(`tr."tableInstanceId" = ? AND tr."deletedAt" IS NULL AND tr."expansionKey" IS NULL AND NOT EXISTS (
		SELECT 1
		FROM %s AS c
		WHERE c."rowId" = tr.id
		  AND (COALESCE(c."valueText", '') <> '' OR c."valueNumber" IS NOT NULL OR c."valueBoolean" IS NOT NULL
		    OR c."valueDate" IS NOT NULL OR c."valueJson" IS NOT NULL OR c."processingStatus" = 'processing')
	)`, entities.TableCellData)
}

// BulkCreateTableRows creates multiple TableRow records in a single batch insert
func (m *PostgresManager) BulkCreateTableRows(ctx context.Context, rows []entities.TableRow) error {
	if len(rows) == 0 {
		return nil
	}

	for i := range rows {
		if rows[i].ID == "" {
			id, _ := uuid.NewV7()
			rows[i].ID = id.String()
		}
		if rows[i].Version == 0 {
			rows[i].Version = 1
		}
		if rows[i].CreatedAt.IsZero() {
			rows[i].CreatedAt = time.Now()
		}
		rows[i].UpdatedAt = time.Now()
	}

	// Wrap in a transaction so all batches are atomic:
	// if any chunk fails, previously inserted chunks are rolled back.
	tx := m.DB.WithContext(ctx).Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	if err := tx.Error; err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}

	if err := batchInsert(tx, rows, rowInsertChunkSize); err != nil {
		tx.Rollback()
		m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"row_count": len(rows),
		}).Error("Failed to bulk create TableRow records")
		return fmt.Errorf("failed to bulk create table rows: %w", err)
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("failed to commit table rows: %w", err)
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"row_count": len(rows),
	}).Info("Successfully bulk created TableRow records")

	return nil
}

// GetTableRowCount returns the number of non-deleted rows for a table instance
func (m *PostgresManager) GetTableRowCount(ctx context.Context, tableInstanceID string) (int, error) {
	var count int64
	err := m.DB.WithContext(ctx).
		Table(entities.TableTableRow).
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableInstanceID).
		Count(&count).Error

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_instance_id": tableInstanceID,
		}).Error("Failed to get table row count")
		return 0, fmt.Errorf("failed to get table row count: %w", err)
	}

	return int(count), nil
}

// GetTableRowIDs returns the first N row IDs for a table instance (ordered by created_at)
func (m *PostgresManager) GetTableRowIDs(
	ctx context.Context,
	tableInstanceID string,
	limit int,
) ([]string, error) {
	var rowIDs []string

	err := m.DB.WithContext(ctx).
		Table(entities.TableTableRow).
		Select("id").
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableInstanceID).
		Order("\"createdAt\" ASC").
		Limit(limit).
		Pluck("id", &rowIDs).Error

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"limit":             limit,
		}).Error("Failed to get table row IDs")
		return nil, fmt.Errorf("failed to get table row IDs: %w", err)
	}

	return rowIDs, nil
}

type rowExpansionKey struct {
	ID  string
	Key string
}

// GetRowExpansionKeys returns the expansionKey of each listed row that has one.
func (m *PostgresManager) GetRowExpansionKeys(ctx context.Context, rowIDs []string) (map[string]string, error) {
	out := make(map[string]string)
	if len(rowIDs) == 0 {
		return out, nil
	}
	var rows []rowExpansionKey
	if err := m.DB.WithContext(ctx).Raw(`SELECT id, "expansionKey" AS key FROM "TableRow"
 WHERE id IN ? AND "expansionKey" IS NOT NULL`, rowIDs).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("load row expansion keys: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = r.Key
	}
	return out, nil
}

// MatchExpansionKeys maps each key that a live row of the table holds to that row's ID.
func (m *PostgresManager) MatchExpansionKeys(ctx context.Context, tableInstanceID string, keys []string) (map[string]string, error) {
	out := make(map[string]string)
	if len(keys) == 0 {
		return out, nil
	}
	var rows []rowExpansionKey
	if err := m.DB.WithContext(ctx).Raw(`SELECT id, "expansionKey" AS key FROM "TableRow"
 WHERE "tableInstanceId"=? AND "deletedAt" IS NULL AND "expansionKey" IN ?`, tableInstanceID, keys).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("match expansion keys: %w", err)
	}
	for _, r := range rows {
		out[r.Key] = r.ID
	}
	return out, nil
}

// SetRowExpansionKey sets the key on a row that has none; a row that already has a key keeps it.
func (m *PostgresManager) SetRowExpansionKey(ctx context.Context, rowID, key string) error {
	if err := m.DB.WithContext(ctx).Exec(`UPDATE "TableRow" SET "expansionKey"=?
 WHERE id=? AND "expansionKey" IS NULL AND "deletedAt" IS NULL`, key, rowID).Error; err != nil {
		return fmt.Errorf("set row expansion key: %w", err)
	}
	return nil
}

// GetExpansionChildRowIDs returns the live rows that columnID created from sourceRowID in
// jobID: their key starts with <sourceRowID>:<columnID>: and their list cell carries jobID.
// Rows an earlier run created and this job only refreshed keep an older list cell.
func (m *PostgresManager) GetExpansionChildRowIDs(ctx context.Context, tableInstanceID, sourceRowID, columnID, jobID string) ([]string, error) {
	var ids []string
	if err := m.DB.WithContext(ctx).Raw(`SELECT tr.id FROM "TableRow" tr
 JOIN "CellData" cd ON cd."rowId"=tr.id AND cd."columnId"=? AND cd."jobId"=?
 WHERE tr."tableInstanceId"=? AND tr."deletedAt" IS NULL AND tr.id<>?
   AND tr."expansionKey" IS NOT NULL AND starts_with(tr."expansionKey", ?)
 ORDER BY tr."createdAt", tr.id`, columnID, jobID, tableInstanceID, sourceRowID, sourceRowID+":"+columnID+":").
		Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("load expansion child rows: %w", err)
	}
	return ids, nil
}

// matchExpansionRows runs under the target table lock. Put matches first so
// the existing row_updated / row_added event split also covers refreshes.
func matchExpansionRows(tx *gorm.DB, tableID string, rows []entities.ExpansionRow) ([]string, []entities.ExpansionRow, error) {
	var keys []string
	for _, row := range rows {
		if row.Key != "" {
			keys = append(keys, row.Key)
		}
	}
	if len(keys) == 0 {
		return nil, rows, nil
	}
	var existing []struct {
		ID  string
		Key string
	}
	if err := tx.Raw(`SELECT id, "expansionKey" AS key FROM "TableRow"
 WHERE "tableInstanceId"=? AND "deletedAt" IS NULL AND "expansionKey" IN ? FOR UPDATE`, tableID, keys).Scan(&existing).Error; err != nil {
		return nil, nil, fmt.Errorf("match expansion records: %w", err)
	}
	byKey := make(map[string]string, len(existing))
	for _, row := range existing {
		byKey[row.Key] = row.ID
	}
	ids := make([]string, 0, len(existing))
	ordered := make([]entities.ExpansionRow, 0, len(rows))
	for _, row := range rows {
		if id, ok := byKey[row.Key]; ok {
			ids = append(ids, id)
			ordered = append(ordered, row)
		}
	}
	for _, row := range rows {
		if _, ok := byKey[row.Key]; !ok {
			ordered = append(ordered, row)
		}
	}
	return ids, ordered, nil
}

// ReserveExpansionRowsWithCells refreshes matching provider rows, fills blank
// rows and creates overflow rows in the same transaction. The first n returned
// IDs identify existing rows, followed by newly inserted IDs.
func (m *PostgresManager) ReserveExpansionRowsWithCells(
	ctx context.Context,
	tableInstanceID string,
	rowCells []entities.ExpansionRow,
	createdByUserID string,
) ([]string, int, error) {
	count := len(rowCells)
	if count <= 0 {
		return []string{}, 0, nil
	}

	reservedRowIDs := make([]string, 0, count)
	existingReservedCount := 0

	txErr := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			"SELECT pg_advisory_xact_lock(?, hashtext(?))",
			expansionReservationLockNamespace, tableInstanceID,
		).Error; err != nil {
			return fmt.Errorf("failed to acquire expansion reservation lock: %w", err)
		}

		matched, ordered, err := matchExpansionRows(tx, tableInstanceID, rowCells)
		if err != nil {
			return err
		}
		var blankIDs []string
		if len(matched) < count {
			if err := tx.Table(entities.TableTableRow+" AS tr").
				Select("tr.id").
				Where(emptyRowAntiJoinClause(), tableInstanceID).
				Order(`tr."createdAt" ASC, tr.id ASC`).
				Limit(count-len(matched)).
				Pluck("tr.id", &blankIDs).Error; err != nil {
				return fmt.Errorf("failed to select empty expansion rows: %w", err)
			}
		}
		reservedRowIDs = append(reservedRowIDs, matched...)
		reservedRowIDs = append(reservedRowIDs, blankIDs...)
		existingReservedCount = len(reservedRowIDs)
		rowsToCreate := count - existingReservedCount
		m.Logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id":       tableInstanceID,
			"requested_row_count":     count,
			"existing_reserved_count": existingReservedCount,
			"rows_to_create":          rowsToCreate,
			"reserved_existing_ids":   append([]string(nil), reservedRowIDs...),
		}).Debug("processor expansion reservation: selected target rows")
		if rowsToCreate > 0 {
			newRows := make([]entities.TableRow, 0, rowsToCreate)
			baseTime := time.Now()
			var userPtr *string
			if createdByUserID != "" {
				uid := createdByUserID
				userPtr = &uid
			}
			for i := 0; i < rowsToCreate; i++ {
				id, _ := uuid.NewV7()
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
				reservedRowIDs = append(reservedRowIDs, id.String())
			}

			if err := tx.Create(&newRows).Error; err != nil {
				return fmt.Errorf("failed to create overflow expansion rows: %w", err)
			}

			m.Logger.WithFields(ctx, map[string]interface{}{
				"table_instance_id": tableInstanceID,
				"created_row_ids":   reservedRowIDs[existingReservedCount:],
			}).Debug("processor expansion reservation: created overflow target rows")
		}

		// Assign IDs to blank and newly inserted rows together. Leave existing
		// identities alone even when a run maps a different set of output fields.
		assigned := make(map[string]string)
		for i := len(matched); i < count; i++ {
			if ordered[i].Key != "" {
				assigned[reservedRowIDs[i]] = ordered[i].Key
			}
		}
		if len(assigned) > 0 {
			payload, err := json.Marshal(assigned)
			if err != nil {
				return err
			}
			updated := tx.Exec(`UPDATE "TableRow" AS tr SET "expansionKey"=kv.value
    FROM jsonb_each_text(?::jsonb) AS kv WHERE tr.id=kv.key::uuid
    AND tr."tableInstanceId"=? AND tr."deletedAt" IS NULL AND tr."expansionKey" IS NULL`, string(payload), tableInstanceID)
			if updated.Error != nil {
				return fmt.Errorf("assign expansion identities: %w", updated.Error)
			}
			if updated.RowsAffected != int64(len(assigned)) {
				return fmt.Errorf("target rows changed during expansion")
			}
		}
		cellsToUpsert := make([]entities.CellData, 0)
		for i, rowID := range reservedRowIDs {
			for _, cell := range ordered[i].Cells {
				cell.RowID = rowID
				cellsToUpsert = append(cellsToUpsert, cell)
			}
		}

		m.Logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"reserved_row_ids":  reservedRowIDs,
			"cells_to_upsert":   len(cellsToUpsert),
		}).Debug("processor expansion reservation: writing reserved target cells")

		if err := bulkUpsertCellsWithDB(tx.WithContext(ctx), cellsToUpsert); err != nil {
			return fmt.Errorf("failed to write reserved expansion cells: %w", err)
		}

		m.Logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id":       tableInstanceID,
			"reserved_row_ids":        reservedRowIDs,
			"existing_reserved_count": existingReservedCount,
			"upserted_cells_count":    len(cellsToUpsert),
		}).Debug("processor expansion reservation: reserved target cells committed in transaction")

		return nil
	})
	if txErr != nil {
		return nil, 0, txErr
	}

	return reservedRowIDs, existingReservedCount, nil
}

// BulkCreateTableRowsWithCells creates multiple TableRow records and CellData records in a single transaction
// This ensures atomicity - if cell upsert fails, rows are rolled back
func (m *PostgresManager) BulkCreateTableRowsWithCells(
	ctx context.Context,
	rows []entities.TableRow,
	cells []entities.CellData,
) error {
	if len(rows) == 0 && len(cells) == 0 {
		return nil
	}

	// Start transaction
	tx := m.DB.WithContext(ctx).Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	if err := tx.Error; err != nil {
		m.Logger.WithError(ctx, err).Error("Failed to start transaction")
		return fmt.Errorf("failed to start transaction: %w", err)
	}

	// Prepare rows
	for i := range rows {
		if rows[i].ID == "" {
			id, _ := uuid.NewV7()
			rows[i].ID = id.String()
		}
		if rows[i].Version == 0 {
			rows[i].Version = 1
		}
		if rows[i].CreatedAt.IsZero() {
			rows[i].CreatedAt = time.Now()
		}
		rows[i].UpdatedAt = time.Now()
	}

	// Prepare cells - generate IDs and timestamps
	for i := range cells {
		if cells[i].ID == "" {
			id, _ := uuid.NewV7()
			cells[i].ID = id.String()
		}
		if cells[i].CreatedAt.IsZero() {
			cells[i].CreatedAt = time.Now()
		}
		cells[i].UpdatedAt = time.Now()
	}

	// Create rows in chunks to stay under PostgreSQL's 65535-parameter limit
	if len(rows) > 0 {
		if err := batchInsert(tx, rows, rowInsertChunkSize); err != nil {
			tx.Rollback()
			m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"row_count": len(rows),
			}).Error("Failed to create rows in transaction")
			return fmt.Errorf("failed to create rows: %w", err)
		}
	}

	// Create cells in chunks to stay under PostgreSQL's 65535-parameter limit
	if len(cells) > 0 {
		if err := batchInsert(tx, cells, cellInsertChunkSize); err != nil {
			tx.Rollback()
			m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"cell_count": len(cells),
			}).Error("Failed to create cells in transaction")
			return fmt.Errorf("failed to create cells: %w", err)
		}
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		m.Logger.WithError(ctx, err).Error("Failed to commit transaction")
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"rows_created":  len(rows),
		"cells_created": len(cells),
	}).Info("Successfully created rows and cells in transaction")

	return nil
}
