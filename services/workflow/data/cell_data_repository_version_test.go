package data

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

// testJobID stands in for the job id a caller sets on the cells it writes. An empty job id is
// stored as NULL by the single-cell statement (NULLIF) and by the bulk write.
const testJobID = "00000000-0000-4000-8000-0000000000b1"

func workflowTextCell(rowID, columnID, value string) entities.CellData {
	return entities.CellData{RowID: rowID, ColumnID: columnID, ValueText: &value, ProcessingStatus: "completed", JobID: testJobID}
}

func loadRowVersion(t *testing.T, db *gorm.DB, rowID string) int {
	t.Helper()
	var v int
	require.NoError(t, db.Raw(`SELECT "version" FROM "TableRow" WHERE id = ?`, rowID).Scan(&v).Error)
	return v
}

func loadCellRowVersion(t *testing.T, db *gorm.DB, rowID, columnID string) int {
	t.Helper()
	var v int
	require.NoError(t, db.Raw(`SELECT "rowVersion" FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, rowID, columnID).Scan(&v).Error)
	return v
}

func TestSaveCellResult_BumpsRowVersion(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db) // row.version == 1
	ctx := context.Background()

	require.NoError(t, m.SaveCellResult(ctx, workflowTextCell(f.RowID, f.ColA, "a1")))
	assert.Equal(t, 2, loadRowVersion(t, db, f.RowID))
	assert.Equal(t, 2, loadCellRowVersion(t, db, f.RowID, f.ColA))

	// A status-only write (a cell moving to processing) bumps the version too.
	v, err := m.SaveCellResultVersioned(ctx, entities.CellData{RowID: f.RowID, ColumnID: f.ColA, ProcessingStatus: "processing"})
	require.NoError(t, err)
	assert.Equal(t, 3, v)
	assert.Equal(t, 3, loadRowVersion(t, db, f.RowID))
	assert.Equal(t, 3, loadCellRowVersion(t, db, f.RowID, f.ColA))
}

func TestSaveCellResult_MissingRow(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)

	_, err := m.SaveCellResultVersioned(context.Background(), workflowTextCell("00000000-0000-0000-0000-000000000001", f.ColA, "x"))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestBulkUpsertCells_BumpsRowVersionByCellCount(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)

	require.NoError(t, m.BulkUpsertCells(context.Background(), []entities.CellData{
		workflowTextCell(f.RowID, f.ColA, "a"),
		workflowTextCell(f.RowID, f.ColB, "b"),
	}))
	assert.Equal(t, 3, loadRowVersion(t, db, f.RowID)) // 1 + 2 cells
	assert.Equal(t, 3, loadCellRowVersion(t, db, f.RowID, f.ColA))
	assert.Equal(t, 3, loadCellRowVersion(t, db, f.RowID, f.ColB))
}

// TestBulkUpsertCells_EmptyJobIDStoredAsNull matches the single-cell statement: an empty job id
// is stored as NULL, including when a later bulk write clears a job id that was already stored.
func TestBulkUpsertCells_EmptyJobIDStoredAsNull(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)
	ctx := context.Background()

	emptyVal := "empty"
	setVal := "set"
	require.NoError(t, m.BulkUpsertCells(ctx, []entities.CellData{
		{RowID: f.RowID, ColumnID: f.ColA, ValueText: &emptyVal, ProcessingStatus: "completed"},
		{RowID: f.RowID, ColumnID: f.ColB, ValueText: &setVal, ProcessingStatus: "completed", JobID: testJobID},
	}))
	assert.True(t, cellJobIDIsNull(t, db, f.RowID, f.ColA))
	assert.Equal(t, testJobID, loadCellJobIDText(t, db, f.RowID, f.ColB))
	assert.Equal(t, 3, loadRowVersion(t, db, f.RowID))

	cleared := "cleared"
	require.NoError(t, m.BulkUpsertCells(ctx, []entities.CellData{
		{RowID: f.RowID, ColumnID: f.ColB, ValueText: &cleared, ProcessingStatus: "completed"},
	}))
	assert.True(t, cellJobIDIsNull(t, db, f.RowID, f.ColB))
	assert.Equal(t, "cleared", loadCellValueText(t, db, f.RowID, f.ColB))
	assert.Equal(t, 4, loadRowVersion(t, db, f.RowID))
}

func cellJobIDIsNull(t *testing.T, db *gorm.DB, rowID, columnID string) bool {
	t.Helper()
	var isNull bool
	require.NoError(t, db.Raw(`SELECT "jobId" IS NULL FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, rowID, columnID).Scan(&isNull).Error)
	return isNull
}

func loadCellJobIDText(t *testing.T, db *gorm.DB, rowID, columnID string) string {
	t.Helper()
	var jobID string
	require.NoError(t, db.Raw(`SELECT "jobId"::text FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, rowID, columnID).Scan(&jobID).Error)
	return jobID
}

func loadCellValueText(t *testing.T, db *gorm.DB, rowID, columnID string) string {
	t.Helper()
	var value string
	require.NoError(t, db.Raw(`SELECT "valueText" FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, rowID, columnID).Scan(&value).Error)
	return value
}

// backendUpsertSQL is the backend service's single-cell statement (services/backend/data/cell_repo_version.go),
// reduced to the columns this test writes. The modules do not import each other, so it is repeated here.
const backendUpsertSQL = `
WITH v AS (
	UPDATE "TableRow" SET "version" = "version" + 1, "updatedAt" = now() WHERE "id" = ?::uuid RETURNING "version"
)
INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion")
SELECT gen_random_uuid(), ?::uuid, ?::uuid, ?::text, 'idle'::"CellDataStatus", now(), now(), v."version" FROM v
ON CONFLICT ("rowId", "columnId") DO UPDATE SET
	"valueText" = EXCLUDED."valueText", "processingStatus" = EXCLUDED."processingStatus",
	"rowVersion" = EXCLUDED."rowVersion", "updatedAt" = now()
RETURNING "rowVersion"`

func TestBackendAndWorkflowWritesInterleave(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)
	ctx := context.Background()

	last := 1
	for i := 0; i < 6; i++ {
		var v int
		if i%2 == 0 {
			require.NoError(t, db.Raw(backendUpsertSQL, f.RowID, f.RowID, f.ColA, "backend").Row().Scan(&v))
		} else {
			var err error
			v, err = m.SaveCellResultVersioned(ctx, workflowTextCell(f.RowID, f.ColB, "workflow"))
			require.NoError(t, err)
		}
		assert.Equal(t, last+1, v, "write %d", i)
		last = v
	}
	assert.Equal(t, 7, loadRowVersion(t, db, f.RowID))
}

func TestCellUpsertSQL_PreservesManualOverrideLock(t *testing.T) {
	// Single-cell upsert must guard every mutable column so a non-override write
	// (EXCLUDED."isManualOverride" = false) cannot overwrite a locked cell or clear its lock.
	guardedCols := []string{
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
	}
	for _, col := range guardedCols {
		needle := `"` + col + `" = CASE WHEN "CellData"."isManualOverride" AND NOT EXCLUDED."isManualOverride" THEN "CellData"."` + col + `" ELSE EXCLUDED."` + col + `" END`
		assert.True(t, strings.Contains(saveCellResultVersionedSQL, needle), "saveCellResultVersionedSQL missing manual-override guard for %s", col)
	}
	require.NotEmpty(t, bulkCellUpsertOnConflict.Where.Exprs)
}

func TestSaveCellResult_PreservesManualOverrideOnNonOverrideWrite(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)
	ctx := context.Background()

	manualVal := "manual-value"
	err := m.SaveCellResult(ctx, entities.CellData{
		RowID:            f.RowID,
		ColumnID:         f.ColA,
		ValueText:        &manualVal,
		ProcessingStatus: entities.CellStatusCompleted,
		IsManualOverride: true,
		JobID:            testJobID,
	})
	require.NoError(t, err)

	// Non-override workflow write (e.g. processing/completed) must NOT overwrite locked cell.
	errMsg := "should-not-overwrite"
	_, err = m.SaveCellResultVersioned(ctx, entities.CellData{
		RowID:            f.RowID,
		ColumnID:         f.ColA,
		ProcessingStatus: entities.CellStatusFailed,
		ErrorMessage:     &errMsg,
		IsManualOverride: false,
		JobID:            testJobID,
	})
	require.NoError(t, err)

	var locked bool
	var status string
	require.NoError(t, db.Raw(`SELECT "isManualOverride", "processingStatus"::text FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, f.RowID, f.ColA).Row().Scan(&locked, &status))
	assert.True(t, locked)
	assert.Equal(t, entities.CellStatusCompleted, status)
	assert.Equal(t, manualVal, loadCellValueText(t, db, f.RowID, f.ColA))

	// BulkUpsertCells non-override write must also preserve locked cell.
	bulkVal := "bulk-overwrite"
	require.NoError(t, m.BulkUpsertCells(ctx, []entities.CellData{
		{
			RowID:            f.RowID,
			ColumnID:         f.ColA,
			ValueText:        &bulkVal,
			ProcessingStatus: entities.CellStatusIdle,
			IsManualOverride: false,
		},
	}))
	assert.Equal(t, manualVal, loadCellValueText(t, db, f.RowID, f.ColA))
}
