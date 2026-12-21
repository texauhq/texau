package data

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Two deliveries of the same tick (old and new pods in a rolling deploy, or a replica with a
// skewed clock) claim the same minute slot: only the first one wins. The next minute's tick wins.
func TestClaimScheduledJobRun_OncePerTickSlot(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()
	f := seedRowWithTwoColumns(t, db)
	var wsID string
	require.NoError(t, db.Raw(`SELECT "workspaceId" FROM "TableInstance" WHERE id = ?`, f.TableID).Scan(&wsID).Error)
	jobID := uuid.NewString()
	require.NoError(t, db.Exec(`INSERT INTO "ScheduledJob" (id, name, "workspaceId", "tableInstanceId", mode, "cronExpression", "updatedAt")
		VALUES (?, 'claim', ?, ?, 'interval', '* * * * *', now())`, jobID, wsID, f.TableID).Error)

	slot := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	won, err := repo.ClaimScheduledJobRun(ctx, jobID, slot, slot.Add(2*time.Second))
	require.NoError(t, err)
	assert.True(t, won, "first delivery of the tick claims it")

	won, err = repo.ClaimScheduledJobRun(ctx, jobID, slot, slot.Add(40*time.Second))
	require.NoError(t, err)
	assert.False(t, won, "second delivery of the same tick must not run")

	var job models.ScheduledJob
	require.NoError(t, db.Where("id = ?", jobID).First(&job).Error)
	require.NotNil(t, job.LastExecutionAt)
	assert.True(t, job.LastExecutionAt.Equal(slot.Add(2*time.Second)), "the claim records the winning run's start")
	require.NotNil(t, job.LastExecutionStatus)
	assert.Equal(t, models.JobStatusRunning, *job.LastExecutionStatus)

	next := slot.Add(time.Minute)
	won, err = repo.ClaimScheduledJobRun(ctx, jobID, next, next.Add(time.Second))
	require.NoError(t, err)
	assert.True(t, won, "the next tick runs")
}
