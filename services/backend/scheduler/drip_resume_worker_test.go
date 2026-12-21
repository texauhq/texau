package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hibiken/asynq"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type dripWorkerServiceFake struct {
	services.Service
	lastTableID string
	lastWSID    string
	lastReq     *requests.RunTableRequest
	runErr      error
}

func (f *dripWorkerServiceFake) RunTable(_ context.Context, tableID, _, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
	f.lastTableID = tableID
	f.lastWSID = workspaceID
	f.lastReq = req
	if f.runErr != nil {
		return nil, f.runErr
	}
	return []map[string]interface{}{{"jobId": "job-resumed"}}, nil
}

func TestHandleWorkflowDripResume_CellTargetAndOrgFallback(t *testing.T) {
	repo := &mocks.RepositoryManager{}
	repo.On("GetWorkspaceByID", context.Background(), "ws-1").Return(&models.Workspace{
		ID:    "ws-1",
		OrgID: "org-from-ws",
	}, nil)

	svc := &dripWorkerServiceFake{}
	w := &Worker{repo: repo, service: svc}

	task, err := NewWorkflowDripResumeTask(&WorkflowDripResumePayload{
		JobID:           "job-1",
		TableInstanceID: "tbl-1",
		WorkspaceID:     "ws-1",
		RowID:           "row-1",
		ColumnID:        "col-1",
		Attempt:         1,
	})
	require.NoError(t, err)

	err = w.handleWorkflowDripResume(context.Background(), task)
	require.NoError(t, err)
	require.NotNil(t, svc.lastReq)
	assert.Equal(t, requests.JobTargetTypeCell, svc.lastReq.TargetType)
	assert.Equal(t, []string{"row-1"}, svc.lastReq.RowIDs)
	assert.Equal(t, []string{"col-1"}, svc.lastReq.ColumnIDs)
	assert.Equal(t, "org-from-ws", svc.lastReq.OrganizationID)
	assert.Equal(t, "drip_resume", svc.lastReq.JobType)
	assert.Equal(t, 1, svc.lastReq.DripAttempt)
}

func TestHandleWorkflowDripResume_PermanentErrorAndAttemptCapSkipRetry(t *testing.T) {
	repo := &mocks.RepositoryManager{}
	repo.On("GetWorkspaceByID", context.Background(), "ws-1").Return(&models.Workspace{
		ID:    "ws-1",
		OrgID: "org-1",
	}, nil)
	repo.On("UpsertCellVersioned", context.Background(), mock.MatchedBy(func(c *models.CellData) bool {
		return c.RowID == "row-1" && c.ColumnID == "col-1" && c.ProcessingStatus == "failed"
	})).Return(1, (*models.CellData)(nil), nil)

	svc := &dripWorkerServiceFake{runErr: backendErrors.NewNotFoundError("table not found")}
	w := &Worker{repo: repo, service: svc}

	task, err := NewWorkflowDripResumeTask(&WorkflowDripResumePayload{
		TableInstanceID: "tbl-1",
		WorkspaceID:     "ws-1",
		RowID:           "row-1",
		ColumnID:        "col-1",
		Attempt:         1,
	})
	require.NoError(t, err)
	err = w.handleWorkflowDripResume(context.Background(), task)
	require.Error(t, err)
	assert.ErrorIs(t, err, asynq.SkipRetry)

	// Exceeding max attempts also skips retry without hitting RunTable.
	overTask, err := NewWorkflowDripResumeTask(&WorkflowDripResumePayload{
		TableInstanceID: "tbl-1",
		WorkspaceID:     "ws-1",
		RowID:           "row-1",
		ColumnID:        "col-1",
		Attempt:         maxDripResumeAttempt + 1,
	})
	require.NoError(t, err)
	err = w.handleWorkflowDripResume(context.Background(), overTask)
	require.Error(t, err)
	assert.ErrorIs(t, err, asynq.SkipRetry)
	repo.AssertCalled(t, "UpsertCellVersioned", context.Background(), mock.MatchedBy(func(c *models.CellData) bool {
		return c.RowID == "row-1" && c.ColumnID == "col-1" && c.ProcessingStatus == "failed"
	}))
}

type fakeDripZSet struct {
	members []string
}

func (f *fakeDripZSet) ZRangeByScore(ctx context.Context, _ string, _ *goredis.ZRangeBy) *goredis.StringSliceCmd {
	cmd := goredis.NewStringSliceCmd(ctx)
	cmd.SetVal(append([]string(nil), f.members...))
	return cmd
}

func (f *fakeDripZSet) ZRem(ctx context.Context, _ string, members ...interface{}) *goredis.IntCmd {
	var removed int64
	for _, m := range members {
		s, _ := m.(string)
		for i := len(f.members) - 1; i >= 0; i-- {
			if f.members[i] == s {
				f.members = append(f.members[:i], f.members[i+1:]...)
				removed++
			}
		}
	}
	cmd := goredis.NewIntCmd(ctx)
	cmd.SetVal(removed)
	return cmd
}

func TestDrainDripResumePending_KeepsItemInZSetWhenEnqueueFails(t *testing.T) {
	payloadBytes, err := json.Marshal(WorkflowDripResumePayload{
		TableInstanceID: "tbl-1",
		WorkspaceID:     "ws-1",
		RowID:           "row-1",
		ColumnID:        "col-1",
		Attempt:         1,
	})
	require.NoError(t, err)
	member := string(payloadBytes)

	zset := &fakeDripZSet{members: []string{member}}
	w := &Worker{}

	// When EnqueueContext fails, item must remain in the ZSET so it is retried on the next tick.
	w.drainDripResumePendingWith(context.Background(), zset, func(_ context.Context, _ *asynq.Task) error {
		return errors.New("redis unavailable")
	})
	assert.Equal(t, []string{member}, zset.members, "item must stay in ZSET when enqueue fails")

	// Once EnqueueContext succeeds, item is removed from the ZSET.
	w.drainDripResumePendingWith(context.Background(), zset, func(_ context.Context, _ *asynq.Task) error {
		return nil
	})
	assert.Empty(t, zset.members, "item must be removed from ZSET after enqueue succeeds")
}
