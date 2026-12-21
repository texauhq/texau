package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

const (
	// cellInsertBatch keeps one INSERT under PostgreSQL's 65535 parameter limit (13 per cell).
	cellInsertBatch = 3000
	// rowLockBatch bounds the parameters of one row lock or version bump statement.
	rowLockBatch = 5000
)

// upsertCellVersionedSQL writes one cell and bumps its row's version in one statement.
// The UPDATE of "TableRow" takes that row's lock, which serialises writers of the same row (and
// only that row) and makes the version a total order per row. prev reads the cell as it was when
// the statement started, so under a same-cell race the previous value is best effort.
const upsertCellVersionedSQL = `
WITH params AS (
	SELECT ?::boolean AS force_overwrite
), v AS (
	UPDATE "TableRow" SET "version" = "version" + 1, "updatedAt" = now()
	WHERE "id" = ?::uuid RETURNING "version"
), prev AS (
	SELECT * FROM "CellData" WHERE "rowId" = ?::uuid AND "columnId" = ?::uuid
)
INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "valueNumber", "valueBoolean", "valueDate",
	"valueJson", "processingStatus", "validationError", "createdAt", "updatedAt", "rowVersion",
	"inputHash", "isManualOverride", "isStale")
SELECT ?::uuid, ?::uuid, ?::uuid, ?::text, ?::numeric, ?::boolean, ?::timestamptz,
	?::jsonb, ?::"CellDataStatus", ?::text, now(), now(), v."version",
	?::text, ?::boolean, ?::boolean FROM v
ON CONFLICT ("rowId", "columnId") DO UPDATE SET
	"valueText" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueText" ELSE EXCLUDED."valueText" END,
	"valueNumber" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueNumber" ELSE EXCLUDED."valueNumber" END,
	"valueBoolean" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueBoolean" ELSE EXCLUDED."valueBoolean" END,
	"valueDate" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueDate" ELSE EXCLUDED."valueDate" END,
	"valueJson" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueJson" ELSE EXCLUDED."valueJson" END,
	"processingStatus" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."processingStatus" ELSE EXCLUDED."processingStatus" END,
	"validationError" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."validationError" ELSE EXCLUDED."validationError" END,
	"userErrorMessage" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."userErrorMessage" ELSE NULL END,
	"waterfallSuccessfulProviderId" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."waterfallSuccessfulProviderId" ELSE NULL END,
	"rowVersion" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."rowVersion" ELSE EXCLUDED."rowVersion" END,
	"inputHash" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."inputHash" ELSE COALESCE(EXCLUDED."inputHash", "CellData"."inputHash") END,
	"isManualOverride" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."isManualOverride" ELSE EXCLUDED."isManualOverride" END,
	"isStale" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."isStale" ELSE EXCLUDED."isStale" END,
	"updatedAt" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."updatedAt" ELSE now() END
RETURNING "id", "rowVersion", (SELECT row_to_json(prev) FROM prev)`

// cellValueArgs returns the typed value columns of a cell as SQL arguments.
func cellValueArgs(cell *models.CellData) (text, number, boolean, date, jsonValue interface{}, err error) {
	if cell.ValueText != nil {
		text = *cell.ValueText
	}
	number = nilIfNilValue(cell.ValueNumber)
	if cell.ValueBoolean != nil {
		boolean = *cell.ValueBoolean
	}
	if cell.ValueDate != nil {
		date = *cell.ValueDate
	}
	if v := nilIfNilValue(cell.ValueJson); v != nil {
		switch typed := v.(type) {
		case string:
			jsonValue = typed
		case []byte:
			jsonValue = string(typed)
		default:
			b, marshalErr := json.Marshal(typed)
			if marshalErr != nil {
				return nil, nil, nil, nil, nil, fmt.Errorf("failed to marshal cell json value: %w", marshalErr)
			}
			jsonValue = string(b)
		}
	}
	return text, number, boolean, date, jsonValue, nil
}

// nilIfNilValue turns nil pointers, maps and slices held in an interface into an untyped nil.
func nilIfNilValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map:
		if rv.IsNil() {
			return nil
		}
	}
	return v
}

func cellStatusOrIdle(cell *models.CellData) string {
	if cell.ProcessingStatus == "" {
		return "idle"
	}
	return cell.ProcessingStatus
}

// previousCellJSON is the row_to_json form of a "CellData" row.
type previousCellJSON struct {
	ID               string          `json:"id"`
	RowID            string          `json:"rowId"`
	ColumnID         string          `json:"columnId"`
	ValueText        *string         `json:"valueText"`
	ValueNumber      interface{}     `json:"valueNumber"`
	ValueBoolean     *bool           `json:"valueBoolean"`
	ValueDate        *time.Time      `json:"valueDate"`
	ValueJson        json.RawMessage `json:"valueJson"`
	ProcessingStatus string          `json:"processingStatus"`
	ValidationError  *string         `json:"validationError"`
	RowVersion       int             `json:"rowVersion"`
	InputHash        *string         `json:"inputHash"`
	IsManualOverride bool            `json:"isManualOverride"`
	IsStale          bool            `json:"isStale"`
}

func (p *previousCellJSON) toCell() (*models.CellData, error) {
	cell := &models.CellData{
		ID: p.ID, RowID: p.RowID, ColumnID: p.ColumnID,
		ValueText: p.ValueText, ValueNumber: p.ValueNumber, ValueBoolean: p.ValueBoolean, ValueDate: p.ValueDate,
		ProcessingStatus: p.ProcessingStatus, ValidationError: p.ValidationError, RowVersion: p.RowVersion,
		InputHash: p.InputHash, IsManualOverride: p.IsManualOverride, IsStale: p.IsStale,
	}
	if len(p.ValueJson) > 0 && string(p.ValueJson) != "null" {
		var decoded interface{}
		if err := json.Unmarshal(p.ValueJson, &decoded); err != nil {
			return nil, fmt.Errorf("failed to decode previous json value: %w", err)
		}
		cell.ValueJson = decoded
	}
	return cell, nil
}

// UpsertCellVersioned writes one cell, increments its row's version in the same statement and
// stamps the cell with it. old is nil when the cell did not exist. A missing row returns
// gorm.ErrRecordNotFound. No write is refused because of a version.
func (m *postgresRepositoryManager) UpsertCellVersioned(ctx context.Context, cell *models.CellData) (int, *models.CellData, error) {
	text, number, boolean, date, jsonValue, err := cellValueArgs(cell)
	if err != nil {
		return 0, nil, err
	}
	id := cell.ID
	if id == "" {
		id = uuid.Must(uuid.NewV7()).String()
	}

	var (
		newID      string
		rowVersion int
		prevJSON   []byte
	)
	row := m.getDB(ctx).Raw(upsertCellVersionedSQL,
		cell.ForceOverwriteManualOverride,
		cell.RowID,
		cell.RowID, cell.ColumnID,
		id, cell.RowID, cell.ColumnID, text, number, boolean, date, jsonValue, cellStatusOrIdle(cell), cell.ValidationError,
		cell.InputHash, cell.IsManualOverride, cell.IsStale,
	).Row()
	if scanErr := row.Scan(&newID, &rowVersion, &prevJSON); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return 0, nil, fmt.Errorf("failed to upsert cell: row %s: %w", cell.RowID, gorm.ErrRecordNotFound)
		}
		m.logger.WithError(ctx, scanErr).Error("Failed to upsert cell")
		return 0, nil, fmt.Errorf("failed to upsert cell: %w", scanErr)
	}

	var old *models.CellData
	if len(prevJSON) > 0 {
		var decoded previousCellJSON
		if err := json.Unmarshal(prevJSON, &decoded); err != nil {
			return 0, nil, fmt.Errorf("failed to decode previous cell: %w", err)
		}
		if old, err = decoded.toCell(); err != nil {
			return 0, nil, err
		}
	}
	cell.ID = newID
	cell.RowVersion = rowVersion
	return rowVersion, old, nil
}

// BulkUpsertCellsVersioned writes many cells in one transaction (the caller's, when ctx carries
// one). It locks the affected rows in ascending id order, so two bulk writes cannot deadlock,
// then bumps each row's version by its number of cells in this call, then upserts the cells.
// All cells of one row share that row's new version. versions is keyed by row id, olds by
// rowId + ":" + columnId (absent for cells that did not exist). Each cells[i].RowVersion is set.
func (m *postgresRepositoryManager) BulkUpsertCellsVersioned(ctx context.Context, cells []*models.CellData) (map[string]int, map[string]*models.CellData, error) {
	versions := map[string]int{}
	olds := map[string]*models.CellData{}
	if len(cells) == 0 {
		return versions, olds, nil
	}

	// Postgres returns lowercase uuids, so key everything by lowercase ids; an uppercase id from
	// the caller would otherwise miss its version and previous value.
	for _, cell := range cells {
		cell.RowID = strings.ToLower(cell.RowID)
		cell.ColumnID = strings.ToLower(cell.ColumnID)
	}
	// Upsert in (rowId, columnId) order, the same order MarkCellsQueued locks cells in, so the two
	// cannot deadlock. Sort a copy: the caller's slice order is not ours to change.
	cells = append([]*models.CellData(nil), cells...)
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].RowID != cells[j].RowID {
			return cells[i].RowID < cells[j].RowID
		}
		return cells[i].ColumnID < cells[j].ColumnID
	})

	err := m.inTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)

		counts := make(map[string]int)
		for _, cell := range cells {
			counts[cell.RowID]++
		}
		rowIDs := make([]string, 0, len(counts))
		for id := range counts {
			rowIDs = append(rowIDs, id)
		}
		sort.Strings(rowIDs)

		// 1. Lock the rows, ascending by id.
		locked := 0
		for i := 0; i < len(rowIDs); i += rowLockBatch {
			batch := rowIDs[i:min(i+rowLockBatch, len(rowIDs))]
			var ids []string
			if err := db.Raw(`SELECT id FROM "TableRow" WHERE id IN ? ORDER BY id FOR UPDATE`, batch).Scan(&ids).Error; err != nil {
				return fmt.Errorf("failed to lock rows: %w", err)
			}
			locked += len(ids)
		}
		if locked != len(rowIDs) {
			return fmt.Errorf("failed to lock rows: %d of %d rows exist: %w", locked, len(rowIDs), gorm.ErrRecordNotFound)
		}

		// 2. Previous values, read after the lock so they include every committed earlier write.
		for i := 0; i < len(cells); i += cellInsertBatch {
			batch := cells[i:min(i+cellInsertBatch, len(cells))]
			pairs := make([][]interface{}, len(batch))
			for j, cell := range batch {
				pairs[j] = []interface{}{cell.RowID, cell.ColumnID}
			}
			var existing []models.CellData
			if err := db.Select(`"id", "rowId", "columnId", "valueText", "valueNumber", "valueBoolean", "valueDate",
				"valueJson", "processingStatus", "validationError", "rowVersion", "inputHash", "isManualOverride", "isStale"`).
				Where(`("rowId", "columnId") IN ?`, pairs).Find(&existing).Error; err != nil {
				return fmt.Errorf("failed to read previous cells: %w", err)
			}
			for j := range existing {
				olds[existing[j].RowID+":"+existing[j].ColumnID] = &existing[j]
			}
		}

		// 3. Bump versions.
		for i := 0; i < len(rowIDs); i += rowLockBatch {
			batch := rowIDs[i:min(i+rowLockBatch, len(rowIDs))]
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
			if err := db.Raw(`UPDATE "TableRow" t SET "version" = t."version" + n.cnt, "updatedAt" = now()
				FROM (VALUES `+strings.Join(placeholders, ", ")+`) AS n(id, cnt)
				WHERE t."id" = n.id RETURNING t."id" AS id, t."version" AS version`, args...).Scan(&bumped).Error; err != nil {
				return fmt.Errorf("failed to bump row versions: %w", err)
			}
			for _, b := range bumped {
				versions[b.ID] = b.Version
			}
		}

		// 4. Upsert the cells, each stamped with its row's new version.
		for _, cell := range cells {
			cell.RowVersion = versions[cell.RowID]
		}
		for i := 0; i < len(cells); i += cellInsertBatch {
			batch := cells[i:min(i+cellInsertBatch, len(cells))]
			placeholders := make([]string, len(batch))
			args := make([]interface{}, 0, len(batch)*16)
			now := time.Now()
			for j, cell := range batch {
				text, number, boolean, date, jsonValue, err := cellValueArgs(cell)
				if err != nil {
					return err
				}
				if cell.ID == "" {
					cell.ID = uuid.Must(uuid.NewV7()).String()
				}
				placeholders[j] = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
				args = append(args, cell.ID, cell.RowID, cell.ColumnID, text, number, boolean, date, jsonValue,
					cellStatusOrIdle(cell), cell.ValidationError, now, now, cell.RowVersion,
					cell.InputHash, cell.IsManualOverride, cell.IsStale)
			}
			forceOverwrite := false
			for _, c := range batch {
				if c.ForceOverwriteManualOverride {
					forceOverwrite = true
					break
				}
			}
			execArgs := append([]interface{}{forceOverwrite}, args...)
			if err := db.Exec(`WITH params AS (SELECT ?::boolean AS force_overwrite)
				INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "valueNumber", "valueBoolean",
					"valueDate", "valueJson", "processingStatus", "validationError", "createdAt", "updatedAt", "rowVersion",
					"inputHash", "isManualOverride", "isStale")
				VALUES `+strings.Join(placeholders, ", ")+`
				ON CONFLICT ("rowId", "columnId") DO UPDATE SET
					"valueText" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueText" ELSE EXCLUDED."valueText" END,
					"valueNumber" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueNumber" ELSE EXCLUDED."valueNumber" END,
					"valueBoolean" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueBoolean" ELSE EXCLUDED."valueBoolean" END,
					"valueDate" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueDate" ELSE EXCLUDED."valueDate" END,
					"valueJson" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."valueJson" ELSE EXCLUDED."valueJson" END,
					"processingStatus" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."processingStatus" ELSE EXCLUDED."processingStatus" END,
					"validationError" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."validationError" ELSE EXCLUDED."validationError" END,
					"userErrorMessage" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."userErrorMessage" ELSE NULL END,
					"waterfallSuccessfulProviderId" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."waterfallSuccessfulProviderId" ELSE NULL END,
					"rowVersion" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."rowVersion" ELSE EXCLUDED."rowVersion" END,
					"inputHash" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."inputHash" ELSE COALESCE(EXCLUDED."inputHash", "CellData"."inputHash") END,
					"isManualOverride" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."isManualOverride" ELSE EXCLUDED."isManualOverride" END,
					"isStale" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."isStale" ELSE EXCLUDED."isStale" END,
					"updatedAt" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" AND NOT (SELECT force_overwrite FROM params) THEN "CellData"."updatedAt" ELSE EXCLUDED."updatedAt" END`, execArgs...).Error; err != nil {
				return fmt.Errorf("failed to upsert cells: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to bulk upsert cell data")
		return nil, nil, fmt.Errorf("failed to bulk upsert cell data: %w", err)
	}
	return versions, olds, nil
}

// SetCellManualOverride updates only isManualOverride (and rowVersion) for (rowID, columnID)
// without resetting cell value, processingStatus, or waterfall provider metadata.
func (m *postgresRepositoryManager) SetCellManualOverride(ctx context.Context, rowID, columnID string, isManualOverride bool) (int, error) {
	const setCellManualOverrideSQL = `
WITH v AS (
	UPDATE "TableRow" SET "version" = "version" + 1, "updatedAt" = now()
	WHERE "id" = ?::uuid RETURNING "version"
)
INSERT INTO "CellData" (id, "rowId", "columnId", "processingStatus", "createdAt", "updatedAt", "rowVersion", "isManualOverride")
SELECT ?::uuid, ?::uuid, ?::uuid, 'idle'::"CellDataStatus", now(), now(), v."version", ?::boolean FROM v
ON CONFLICT ("rowId", "columnId") DO UPDATE SET
	"isManualOverride" = EXCLUDED."isManualOverride",
	"rowVersion" = EXCLUDED."rowVersion",
	"updatedAt" = now()
RETURNING "rowVersion"`

	id := uuid.Must(uuid.NewV7()).String()
	var rowVersion int
	err := m.getDB(ctx).Raw(setCellManualOverrideSQL, rowID, id, rowID, columnID, isManualOverride).Row().Scan(&rowVersion)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("failed to set cell manual override: row %s: %w", rowID, gorm.ErrRecordNotFound)
		}
		m.logger.WithError(ctx, err).Error("Failed to set cell manual override")
		return 0, fmt.Errorf("failed to set cell manual override: %w", err)
	}
	return rowVersion, nil
}

// inTransaction runs fn in the transaction ctx already carries, or in a new one.
func (m *postgresRepositoryManager) inTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return m.WithTransaction(ctx, fn)
}
