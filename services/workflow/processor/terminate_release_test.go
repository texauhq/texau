package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// I2: a job ended early (column deleted, no rows, datasource failure, cancelled before start)
// must give its credit hold back, like a job that ran to the end.
func TestTerminateWorkflow_ReleasesCreditHold(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	r := &MockRedisClient{}
	we.redisClient = r
	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload
	p.WorkspaceID = "ws-1"
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)
	completed := make(chan tableCompletionPayload, 1)
	we.tableCompletionPublishHook = func(payload tableCompletionPayload) { completed <- payload }

	we.terminateWorkflow(context.Background(), msg, entities.JobStatusCancelled, entities.TableInstanceStatusCompleted, nil, "manual", p.Timestamp)

	select {
	case got := <-completed:
		assert.Equal(t, p.JobId, got.JobID)
		assert.Equal(t, entities.JobStatusCancelled, got.Status)
	case <-time.After(time.Second):
		t.Fatal("missing cancellation notification")
	}
	r.mock.AssertExpectations(t)
}

// A job another writer already ended is released by that writer's path, not twice here.
func TestTerminateWorkflow_EndedElsewhereSendsNoRelease(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	r := &MockRedisClient{}
	we.redisClient = r
	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(entities.ErrJobStatusChanged)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	we.terminateWorkflow(context.Background(), msg, entities.JobStatusFailed, entities.TableInstanceStatusError, nil, "manual", p.Timestamp)

	r.mock.AssertNotCalled(t, "XAdd", mock.Anything, mock.Anything, mock.Anything)
}

// The lost-job sweep's message is built from the job row, which has no workspace: the sweep
// looks it up so the release message is not dropped for a missing workspace_id.
func TestFailLostJob_ReleasesCreditHoldWithWorkspace(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	r := &MockRedisClient{}
	we.redisClient = r
	recoveryMocks(dm)
	dm.mock.On("FailLostJob", mock.Anything, "lost", "t1", lostJobError, mock.Anything).Return(true, nil)

	lost, ok := we.failLostJob(context.Background(), entities.JobQueue{ID: "lost", TableInstanceID: "t1", OrganizationID: "org-1", Status: entities.JobStatusRunning}, entities.StaleJobCutoff{})

	assert.True(t, ok)
	assert.Equal(t, entities.LostJob{ID: "lost", WorkspaceID: "ws-1"}, lost)
	r.mock.AssertExpectations(t)
}
