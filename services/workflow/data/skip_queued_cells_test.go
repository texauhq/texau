package data

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// SkipQueuedCells marks only the empty queued cells of the job as skipped. A queued cell that
// holds a value stays queued, so the completion release restores it instead of hiding the value.
func TestSkipQueuedCells_OnlyEmptyQueuedCellsOfJob(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)
	job := insertJob(t, db, f.TableID, entities.JobStatusRunning, nil, time.Now())

	insert := func(col string, value *string) {
		require.NoError(t, db.Exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "jobId", "createdAt", "updatedAt", "rowVersion")
			VALUES (gen_random_uuid(), ?, ?, ?, 'queued', ?, now(), now(), 1)`, f.RowID, col, value, job).Error)
	}
	kept := "existing"
	insert(f.ColA, nil)
	insert(f.ColB, &kept)

	require.NoError(t, m.SkipQueuedCells(context.Background(), job, []string{f.RowID}, "limit reached"))

	type cell struct {
		Status  string  `gorm:"column:processingStatus"`
		UserMsg *string `gorm:"column:userErrorMessage"`
		JobID   *string `gorm:"column:jobId"`
	}
	get := func(col string) cell {
		var c cell
		require.NoError(t, db.Raw(`SELECT "processingStatus", "userErrorMessage", "jobId"::text AS "jobId" FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, f.RowID, col).Scan(&c).Error)
		return c
	}
	a := get(f.ColA)
	assert.Equal(t, entities.CellStatusSkipped, a.Status)
	require.NotNil(t, a.UserMsg)
	assert.Equal(t, "limit reached", *a.UserMsg)
	require.NotNil(t, a.JobID, "jobId stays so job progress counts the cell as not run")
	assert.Equal(t, job, *a.JobID)

	assert.Equal(t, "queued", get(f.ColB).Status)
}
