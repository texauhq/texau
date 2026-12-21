package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Every terminal status frees the cells the job left queued.
func TestTableCompletion_ReleasesQueuedCells(t *testing.T) {
	for _, status := range []string{"completed", "failed", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			repo := datamocks.NewRepositoryManager(t)
			repo.On("ReleaseQueuedCells", mock.Anything, []string{"j1"}).Return(nil).Once()
			repo.On("GetJobByID", mock.Anything, "j1").Return(&models.JobQueue{ID: "j1", TableInstanceID: "t1", TargetType: models.JobTargetTypeRow}, nil)
			c := NewTableCompletionConsumer(nil, repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))

			body, err := json.Marshal(events.TableRunCompletionPayload{JobID: "j1", TableInstanceID: "t1", Status: status})
			require.NoError(t, err)
			require.NoError(t, c.handleMessage(context.Background(), amqp.Delivery{Body: body}))
		})
	}
}

var runStart = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

func batch(id, status string, offset time.Duration) models.JobQueue {
	return models.JobQueue{ID: id, Status: status, CreatedAt: runStart.Add(offset)}
}

// scheduledRun mocks a schedule whose latest run started at runStart with the given
// status, and the job rows the database holds for that schedule.
func scheduledRun(t *testing.T, status models.JobStatus, eventJobID string, batches ...models.JobQueue) *datamocks.RepositoryManager {
	t.Helper()
	at := runStart
	repo := datamocks.NewRepositoryManager(t)
	repo.On("ReleaseQueuedCells", mock.Anything, []string{eventJobID}).Return(nil)
	repo.On("GetJobByID", mock.Anything, eventJobID).Return(&models.JobQueue{ID: eventJobID, TableInstanceID: "t1", ScheduledJobID: func() *string { s := "s1"; return &s }(), TargetType: models.JobTargetTypeRow}, nil)
	repo.On("GetScheduledJobByID", mock.Anything, "s1").Return(&models.ScheduledJob{ID: "s1", LastExecutionStatus: &status, LastExecutionAt: &at}, nil)
	repo.On("GetJobQueueByScheduledJobID", mock.Anything, "s1", mock.Anything, mock.Anything).Return(batches, len(batches), nil).Maybe()
	return repo
}

func completeScheduled(t *testing.T, repo *datamocks.RepositoryManager, jobID, status string) {
	t.Helper()
	sched := "s1"
	c := NewTableCompletionConsumer(nil, repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
	body, err := json.Marshal(events.TableRunCompletionPayload{JobID: jobID, TableInstanceID: "t1", ScheduledJobID: &sched, Status: status})
	require.NoError(t, err)
	require.NoError(t, c.handleMessage(context.Background(), amqp.Delivery{Body: body}))
}

// The outcome is written only while the schedule still runs the run read (N1).
func expectRunStatus(repo *datamocks.RepositoryManager, updates map[string]interface{}) {
	repo.On("UpdateRunningScheduledJob", mock.Anything, "s1", runStart, updates).Return(true, nil).Once()
}

// A newer tick marked the schedule running after the consumer read it: the older run's
// outcome must not land on the newer run, so the conditional update matches no row.
func TestScheduledRunOutcome_NewerRunStartedMeanwhileIsNotOverwritten(t *testing.T) {
	repo := scheduledRun(t, models.JobStatusRunning, "j1", batch("j1", "completed", time.Second))
	repo.On("UpdateRunningScheduledJob", mock.Anything, "s1", runStart, mock.Anything).Return(false, nil).Once()
	completeScheduled(t, repo, "j1", "completed")
	repo.AssertNotCalled(t, "UpdateScheduledJob", mock.Anything, mock.Anything, mock.Anything)
}

// The run finishes before the worker has written the run's job id: the outcome comes
// from the job rows, and an older run's failed batch does not count.
func TestScheduledRunOutcome_FastCompletionBeforeWorkerWritesJobID(t *testing.T) {
	repo := scheduledRun(t, models.JobStatusRunning, "j1",
		batch("j1", "completed", time.Second), batch("j0", "failed", -time.Hour))
	expectRunStatus(repo, map[string]interface{}{"lastExecutionStatus": models.JobStatusCompleted})
	completeScheduled(t, repo, "j1", "completed")
}

func TestScheduledRunOutcome_WaitsForEveryBatch(t *testing.T) {
	repo := scheduledRun(t, models.JobStatusRunning, "j1",
		batch("j2", "running", 2*time.Second), batch("j1", "completed", time.Second))
	completeScheduled(t, repo, "j1", "completed")
	repo.AssertNotCalled(t, "UpdateScheduledJob", mock.Anything, mock.Anything, mock.Anything)
}

func TestScheduledRunOutcome_AnyFailedBatchFailsTheRun(t *testing.T) {
	boom := "boom"
	failed := batch("j1", "failed", time.Second)
	failed.ErrorMessage = &boom
	repo := scheduledRun(t, models.JobStatusRunning, "j2", batch("j2", "completed", 2*time.Second), failed)
	expectRunStatus(repo, map[string]interface{}{"lastExecutionStatus": models.JobStatusFailed, "errorMsg": "boom"})
	completeScheduled(t, repo, "j2", "completed")
}

// The workflow stores a batch whose rows all failed as "completed" with a summary.
func TestScheduledRunOutcome_BatchWhereEveryRowFailedFailsTheRun(t *testing.T) {
	allFailed := batch("j1", "completed", time.Second)
	allFailed.ResultSummary = []byte(`{"total_rows":3,"completed_rows":0,"failed_rows":3}`)
	repo := scheduledRun(t, models.JobStatusRunning, "j1", allFailed)
	expectRunStatus(repo, map[string]interface{}{"lastExecutionStatus": models.JobStatusFailed, "errorMsg": "Scheduled run failed"})
	completeScheduled(t, repo, "j1", "completed") // the outcome comes from the row, not the event
}

func TestScheduledRunOutcome_CancelledBatchCancelsTheRun(t *testing.T) {
	repo := scheduledRun(t, models.JobStatusRunning, "j2",
		batch("j2", "cancelled", 2*time.Second), batch("j1", "completed", time.Second))
	expectRunStatus(repo, map[string]interface{}{"lastExecutionStatus": models.JobStatusCancelled})
	completeScheduled(t, repo, "j2", "cancelled")
}

// A run that could not start is recorded as failed by the worker; a late completion
// from an older run must not turn it into completed or cancelled.
func TestScheduledRunOutcome_FinishedRunIsNeverOverwritten(t *testing.T) {
	repo := scheduledRun(t, models.JobStatusFailed, "j0", batch("j0", "cancelled", -time.Hour))
	completeScheduled(t, repo, "j0", "cancelled")
	repo.AssertNotCalled(t, "UpdateScheduledJob", mock.Anything, mock.Anything, mock.Anything)
}

// An event whose table, organization or scheduled job disagrees with the job row it names is rejected
// before any cell release or audit write.
func TestTableCompletion_RejectsEventNotBoundToJob(t *testing.T) {
	other := "s9"
	for name, p := range map[string]events.TableRunCompletionPayload{
		"other table":        {JobID: "j1", TableInstanceID: "t2", OrganizationID: "o1", Status: "failed"},
		"other organization": {JobID: "j1", TableInstanceID: "t1", OrganizationID: "o2", Status: "failed"},
		"foreign schedule":   {JobID: "j1", TableInstanceID: "t1", OrganizationID: "o1", ScheduledJobID: &other, Status: "failed"},
		"missing job id":     {TableInstanceID: "t1", OrganizationID: "o1", Status: "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := datamocks.NewRepositoryManager(t)
			if p.JobID != "" {
				repo.On("GetJobByID", mock.Anything, "j1").Return(&models.JobQueue{ID: "j1", TableInstanceID: "t1", OrganizationID: "o1", TargetType: models.JobTargetTypeTable}, nil)
			}
			c := NewTableCompletionConsumer(nil, repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
			body, _ := json.Marshal(p)
			require.Error(t, c.handleMessage(context.Background(), amqp.Delivery{Body: body}))
			repo.AssertNotCalled(t, "CreateAuditLog", mock.Anything, mock.Anything)
			repo.AssertNotCalled(t, "ReleaseQueuedCells", mock.Anything, mock.Anything)
		})
	}
}

// The workspace on an audit row must own the table; the user comes from the job, not the event.
func TestTableCompletion_AuditWorkspaceMustOwnTable(t *testing.T) {
	creator := "u-real"
	repo := datamocks.NewRepositoryManager(t)
	repo.On("GetJobByID", mock.Anything, "j1").Return(&models.JobQueue{ID: "j1", TableInstanceID: "t1", OrganizationID: "o1", CreatedByUserID: &creator, TargetType: models.JobTargetTypeTable}, nil)
	repo.On("ReleaseQueuedCells", mock.Anything, []string{"j1"}).Return(nil)
	repo.On("GetTableByID", mock.Anything, "t1", "ws-victim").Return(nil, errors.New("not found"))
	c := NewTableCompletionConsumer(nil, repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
	body, _ := json.Marshal(events.TableRunCompletionPayload{JobID: "j1", TableInstanceID: "t1", OrganizationID: "o1", WorkspaceID: "ws-victim", UserID: "u-fake", Status: "failed", FailedRows: 1})
	require.Error(t, c.handleMessage(context.Background(), amqp.Delivery{Body: body}))
	repo.AssertNotCalled(t, "CreateAuditLog", mock.Anything, mock.Anything)
}
