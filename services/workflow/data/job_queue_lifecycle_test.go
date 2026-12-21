package data

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

// insertJob adds a job to the fixture's table with the given status, heartbeat and age.
func insertJob(t *testing.T, db *gorm.DB, tableID, status string, heartbeatAt *time.Time, createdAt time.Time) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, db.Exec(`
		INSERT INTO "JobQueue" (id, "organizationId", "tableInstanceId", "jobType", "targetType", status, "heartbeatAt", "createdAt", "queuedAt")
		SELECT ?, w."orgId", t.id, 'enrichment', 'column', ?, ?, ?, ?
		FROM "TableInstance" t JOIN "Workspace" w ON w.id = t."workspaceId" WHERE t.id = ?`,
		id, status, heartbeatAt, createdAt, createdAt, tableID).Error)
	return id
}

func jobStatus(t *testing.T, db *gorm.DB, id string) string {
	t.Helper()
	var status string
	require.NoError(t, db.Raw(`SELECT status FROM "JobQueue" WHERE id = ?`, id).Scan(&status).Error)
	return status
}

// A job the sweep failed is not resurrected: it cannot be started, and a late completed write
// does not overwrite it.
func TestJobQueue_EndedJobStaysEnded(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	ctx := context.Background()
	f := seedRowWithTwoColumns(t, db)
	now := time.Now()

	queued := insertJob(t, db, f.TableID, entities.JobStatusQueued, nil, now)
	started, err := m.StartJob(ctx, queued, now)
	require.NoError(t, err)
	assert.True(t, started)
	started, err = m.StartJob(ctx, queued, now)
	require.NoError(t, err)
	assert.False(t, started, "a running job is not started twice")

	failed := insertJob(t, db, f.TableID, entities.JobStatusFailed, nil, now)
	started, err = m.StartJob(ctx, failed, now)
	require.NoError(t, err)
	assert.False(t, started)

	err = m.UpdateJobQueue(ctx, entities.JobQueue{ID: failed, Status: entities.JobStatusCompleted, CompletedAt: &now})
	assert.True(t, errors.Is(err, entities.ErrJobStatusChanged))
	assert.Equal(t, entities.JobStatusFailed, jobStatus(t, db, failed))

	require.NoError(t, m.UpdateJobQueue(ctx, entities.JobQueue{ID: queued, Status: entities.JobStatusCompleted, CompletedAt: &now}))
	assert.Equal(t, entities.JobStatusCompleted, jobStatus(t, db, queued))
}

func TestJobQueue_QueuedCanTransitionToFailed(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	ctx := context.Background()
	f := seedRowWithTwoColumns(t, db)
	now := time.Now()

	queued := insertJob(t, db, f.TableID, entities.JobStatusQueued, nil, now)
	errMsg := "broker publish failed"
	require.NoError(t, m.UpdateJobQueue(ctx, entities.JobQueue{
		ID:           queued,
		Status:       entities.JobStatusFailed,
		ErrorMessage: &errMsg,
	}))
	assert.Equal(t, entities.JobStatusFailed, jobStatus(t, db, queued))

	// A cancelled job must still reject a late failed transition.
	cancelled := insertJob(t, db, f.TableID, entities.JobStatusCancelled, nil, now)
	err := m.UpdateJobQueue(ctx, entities.JobQueue{
		ID:           cancelled,
		Status:       entities.JobStatusFailed,
		ErrorMessage: &errMsg,
	})
	assert.True(t, errors.Is(err, entities.ErrJobStatusChanged))
	assert.Equal(t, entities.JobStatusCancelled, jobStatus(t, db, cancelled))
}

// The sweep sees jobs by heartbeat: a running job whose heartbeat is stale, and a queued job no
// pod received within the long cutoff. A fresh heartbeat or a recently queued job is left alone,
// and a job that heartbeats after being listed is not claimed.
func TestJobQueue_StaleJobsByHeartbeat(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	ctx := context.Background()
	f := seedRowWithTwoColumns(t, db)
	now := time.Now()
	old := now.Add(-5 * time.Minute)
	cutoff := entities.StaleJobCutoff{HeartbeatBefore: now.Add(-90 * time.Second), CreatedBefore: now.Add(-time.Hour)}

	staleRunning := insertJob(t, db, f.TableID, entities.JobStatusRunning, &old, now.Add(-2*time.Hour))
	insertJob(t, db, f.TableID, entities.JobStatusRunning, &now, now.Add(-2*time.Hour)) // live
	unclaimedQueued := insertJob(t, db, f.TableID, entities.JobStatusQueued, nil, now.Add(-2*time.Hour))
	insertJob(t, db, f.TableID, entities.JobStatusQueued, nil, now.Add(-30*time.Minute))  // still in RabbitMQ
	insertJob(t, db, f.TableID, entities.JobStatusCompleted, &old, now.Add(-2*time.Hour)) // ended
	beatsLate := insertJob(t, db, f.TableID, entities.JobStatusRunning, &old, now.Add(-2*time.Hour))

	var ids []string
	afterID := ""
	for {
		page, err := m.ListStaleJobs(ctx, cutoff, afterID, 2)
		require.NoError(t, err)
		for _, j := range page {
			if j.TableInstanceID == f.TableID {
				ids = append(ids, j.ID)
			}
		}
		if len(page) < 2 {
			break
		}
		afterID = page[len(page)-1].ID
	}
	assert.ElementsMatch(t, []string{staleRunning, unclaimedQueued, beatsLate}, ids)

	require.NoError(t, m.TouchJobs(ctx, []string{beatsLate}))

	claimed, err := m.FailLostJob(ctx, staleRunning, f.TableID, "lost", cutoff)
	require.NoError(t, err)
	assert.True(t, claimed)
	claimed, err = m.FailLostJob(ctx, staleRunning, f.TableID, "lost", cutoff)
	require.NoError(t, err)
	assert.False(t, claimed, "claimed once")
	claimed, err = m.FailLostJob(ctx, beatsLate, f.TableID, "lost", cutoff)
	require.NoError(t, err)
	assert.False(t, claimed, "heartbeat after listing keeps the job")

	assert.Equal(t, entities.JobStatusFailed, jobStatus(t, db, staleRunning))
	assert.Equal(t, entities.JobStatusRunning, jobStatus(t, db, beatsLate))
}
