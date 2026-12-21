package data

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Cancelling a run (or the batches of a run that failed to publish) must not rewrite jobs that
// already ended: a completed batch stays completed.
func TestBulkUpdateJobStatus_OnlyMovesActiveJobs(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	f := seedRowWithTwoColumns(t, db)

	ids := map[string]string{}
	for _, status := range []string{"queued", "running", "completed", "failed"} {
		id := uuid.NewString()
		require.NoError(t, db.Exec(`
			INSERT INTO "JobQueue" (id, "organizationId", "tableInstanceId", "jobType", "targetType", status)
			SELECT ?, w."orgId", t.id, 'enrichment', 'column', ?
			FROM "TableInstance" t JOIN "Workspace" w ON w.id = t."workspaceId" WHERE t.id = ?`,
			id, status, f.TableID).Error)
		ids[status] = id
	}

	require.NoError(t, repo.BulkUpdateJobStatus(context.Background(),
		[]string{ids["queued"], ids["running"], ids["completed"], ids["failed"]}, "cancelled"))

	got := map[string]string{}
	for before, id := range ids {
		var status string
		require.NoError(t, db.Raw(`SELECT status FROM "JobQueue" WHERE id = ?`, id).Scan(&status).Error)
		got[before] = status
	}
	require.Equal(t, map[string]string{
		"queued": "cancelled", "running": "cancelled", "completed": "completed", "failed": "failed",
	}, got)
}
