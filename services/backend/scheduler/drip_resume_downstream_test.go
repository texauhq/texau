package scheduler

import (
	"context"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type dripDownstreamFake struct {
	services.Service
	reqs     []requests.RunTableRequest
	firstErr error
}

func (f *dripDownstreamFake) RunTable(_ context.Context, _, _, _ string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
	f.reqs = append(f.reqs, *req)
	if len(f.reqs) == 1 && f.firstErr != nil {
		return nil, f.firstErr
	}
	return nil, nil
}

func runDripResume(t *testing.T, svc *dripDownstreamFake) error {
	repo := &mocks.RepositoryManager{}
	repo.On("GetWorkspaceByID", context.Background(), "ws-1").Return(&models.Workspace{ID: "ws-1", OrgID: "org-1"}, nil)
	w := &Worker{repo: repo, service: svc}
	task, err := NewWorkflowDripResumeTask(&WorkflowDripResumePayload{
		JobID: "job-1", TableInstanceID: "tbl-1", WorkspaceID: "ws-1", RowID: "row-1",
		ColumnID: "col-1", Attempt: 1, DownstreamColumnIDs: []string{"col-2", "col-3"},
	})
	require.NoError(t, err)
	return w.handleWorkflowDripResume(context.Background(), task)
}

func TestHandleWorkflowDripResume_RunsDownstreamColumnsOnTheRow(t *testing.T) {
	svc := &dripDownstreamFake{}
	require.NoError(t, runDripResume(t, svc))
	require.Len(t, svc.reqs, 1)
	assert.Equal(t, requests.JobTargetTypeColumn, svc.reqs[0].TargetType)
	assert.Equal(t, []string{"col-1", "col-2", "col-3"}, svc.reqs[0].ColumnIDs)
	assert.Equal(t, []string{"row-1"}, svc.reqs[0].RowIDs)
	assert.False(t, svc.reqs[0].RunDownstream)
	assert.Equal(t, "drip_resume", svc.reqs[0].JobType)
	assert.True(t, svc.reqs[0].SkipInFlightCells)
}

func TestHandleWorkflowDripResume_RetriesWhenRowIsBusy(t *testing.T) {
	svc := &dripDownstreamFake{firstErr: backendErrors.NewConflictError("These cells are already running. Wait for the current run to finish.", nil)}
	err := runDripResume(t, svc)
	require.Error(t, err)
	assert.NotErrorIs(t, err, asynq.SkipRetry)
	assert.Len(t, svc.reqs, 1)
}

func TestHandleWorkflowDripResume_LastRetryOnBusyRowResumesParkedCell(t *testing.T) {
	orig := dripLastAttempt
	dripLastAttempt = func(context.Context) bool { return true }
	t.Cleanup(func() { dripLastAttempt = orig })
	svc := &dripDownstreamFake{firstErr: backendErrors.NewConflictError("These cells are already running. Wait for the current run to finish.", nil)}
	require.NoError(t, runDripResume(t, svc))
	require.Len(t, svc.reqs, 2)
	assert.Equal(t, requests.JobTargetTypeCell, svc.reqs[1].TargetType)
	assert.False(t, svc.reqs[1].SkipInFlightCells)
}

func TestHandleWorkflowDripResume_FallsBackToCellWhenDownstreamRefused(t *testing.T) {
	svc := &dripDownstreamFake{firstErr: backendErrors.NewValidationError("one or more columnIds do not belong to this table", nil)}
	require.NoError(t, runDripResume(t, svc))
	require.Len(t, svc.reqs, 2)
	assert.Equal(t, requests.JobTargetTypeCell, svc.reqs[1].TargetType)
	assert.Equal(t, []string{"col-1"}, svc.reqs[1].ColumnIDs)
}
