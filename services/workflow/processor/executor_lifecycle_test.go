package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// newLifecycleTestExecutor builds an executor that can run ExecuteWorkflow against a mock
// data manager: unregistered metrics and a noop tracer.
func newLifecycleTestExecutor(t *testing.T, dm *MockDataManager) *WorkflowExecutor {
	t.Helper()
	we := createTestExecutor(dm)
	tc, err := tracing.NewClient(tracing.Config{})
	assert.NoError(t, err)
	we.tracingClient = tc
	we.metricsClient = &clients.MetricsClient{
		TotalJobs:      prometheus.NewCounter(prometheus.CounterOpts{Name: "t_total"}),
		CompletedJobs:  prometheus.NewCounter(prometheus.CounterOpts{Name: "t_completed"}),
		FailedJobs:     prometheus.NewCounter(prometheus.CounterOpts{Name: "t_failed"}),
		JobDuration:    prometheus.NewHistogram(prometheus.HistogramOpts{Name: "t_duration"}),
		JobsInProgress: prometheus.NewGauge(prometheus.GaugeOpts{Name: "t_in_progress"}),
	}
	r := &MockRedisClient{}
	r.mock.On("XAdd", mock.Anything, mock.Anything, mock.Anything).Return("1-0", nil).Maybe()
	r.mock.On("Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	r.mock.On("Get", mock.Anything, mock.Anything, mock.Anything).Return(errors.New("not found")).Maybe()
	we.redisClient = r
	return we
}

// A column deleted between Run and execution must end the job as failed and put the table
// back to completed, not leave both "running" forever.
func TestExecuteWorkflow_MissingRequestedColumn_TerminatesJob(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload

	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).
		Return([]*entities.TableColumn{{ID: "other-col", TableInstanceID: p.TableInstanceID}}, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	err := we.ExecuteWorkflow(context.Background(), msg)

	assert.Error(t, err)
	dm.mock.AssertCalled(t, "UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, entities.TableInstanceStatusCompleted)
	dm.mock.AssertCalled(t, "UpdateJobQueue", mock.Anything, mock.MatchedBy(func(j entities.JobQueue) bool {
		return j.Status == entities.JobStatusFailed
	}))
}

// A cancel whose pub/sub signal never reached this pod must still be seen: the row loop
// falls back to re-reading the job status from the DB, at most once per poll interval.
func TestIsJobCancelled_FallsBackToDB(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	ctx := context.Background()

	dm.mock.On("GetJobQueueStatus", mock.Anything, "job-1").Return(entities.JobStatusRunning, nil).Once()
	assert.False(t, we.isJobCancelled(ctx, "job-1"))
	// Within the poll interval: no second DB read.
	assert.False(t, we.isJobCancelled(ctx, "job-1"))
	dm.mock.AssertNumberOfCalls(t, "GetJobQueueStatus", 1)

	dm.mock.On("GetJobQueueStatus", mock.Anything, "job-1").Return(entities.JobStatusCancelled, nil).Once()
	assert.True(t, we.jobCancelledInDB(ctx, "job-1"))
	// Once seen, the result sticks without further DB reads.
	assert.True(t, we.isJobCancelled(ctx, "job-1"))
	dm.mock.AssertNumberOfCalls(t, "GetJobQueueStatus", 2)
}

// A message for a job the sweeper (or a cancel) already ended must not run it: the job is not
// moved back to running, no row is processed, and ErrJobAlreadyEnded is returned so the consumer
// releases any local/Redis state.
func TestExecuteWorkflow_JobAlreadyEnded_DoesNotRun(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload

	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusFailed, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(false, nil)
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return([]*entities.TableColumn{}, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	err := we.ExecuteWorkflow(context.Background(), msg)

	assert.ErrorIs(t, err, entities.ErrJobAlreadyEnded)
	dm.mock.AssertNotCalled(t, "UpdateJobQueue", mock.Anything, mock.MatchedBy(func(j entities.JobQueue) bool {
		return j.Status == entities.JobStatusRunning
	}))
	dm.mock.AssertNotCalled(t, "GetTableColumns", mock.Anything, mock.Anything)
}

// A job that another path ended mid-run (swept as failed, or completed) stops on the next poll,
// not only a cancelled one.
func TestIsJobCancelled_StopsOnAnyTerminalStatus(t *testing.T) {
	for _, status := range []string{entities.JobStatusFailed, entities.JobStatusCompleted, entities.JobStatusCancelled} {
		dm := new(MockDataManager)
		we := newLifecycleTestExecutor(t, dm)
		dm.mock.On("GetJobQueueStatus", mock.Anything, "job-1").Return(status, nil)
		assert.True(t, we.isJobCancelled(context.Background(), "job-1"), status)
	}
}

// The queued -> running write failed (DB error): the job must not run or charge, and the caller
// gets ErrJobNotStarted so it can retry the job later.
func TestExecuteWorkflow_StartJobError_DoesNotRun(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload

	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(false, errors.New("connection refused"))
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return([]*entities.TableColumn{}, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	err := we.ExecuteWorkflow(context.Background(), msg)

	assert.ErrorIs(t, err, entities.ErrJobNotStarted)
	dm.mock.AssertNotCalled(t, "GetTableColumns", mock.Anything, mock.Anything)
	dm.mock.AssertNotCalled(t, "UpdateJobQueue", mock.Anything, mock.Anything)
}

// Lost the compare-and-set: distinguish an already-running job (ErrJobAlreadyClaimed) from an
// already-ended job (ErrJobAlreadyEnded) so consumers handle local and Redis ZSET cleanup properly.
func TestExecuteWorkflow_JobNoLongerQueued_IsDropped(t *testing.T) {
	t.Run("running elsewhere returns ErrJobAlreadyClaimed", func(t *testing.T) {
		dm := new(MockDataManager)
		we := newLifecycleTestExecutor(t, dm)
		msg := createTestWorkflowMessage(true)
		p := msg.EventPayload

		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil).Once()
		dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(false, nil).Once()
		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusRunning, nil).Once()

		err := we.ExecuteWorkflow(context.Background(), msg)
		assert.ErrorIs(t, err, entities.ErrJobAlreadyClaimed)
		assert.NotErrorIs(t, err, entities.ErrJobAlreadyEnded)
		dm.mock.AssertNotCalled(t, "GetTableColumns", mock.Anything, mock.Anything)
	})

	for _, terminalStatus := range []string{entities.JobStatusCompleted, entities.JobStatusFailed, entities.JobStatusCancelled} {
		t.Run("ended_"+terminalStatus+"_returns_ErrJobAlreadyEnded", func(t *testing.T) {
			dm := new(MockDataManager)
			we := newLifecycleTestExecutor(t, dm)
			msg := createTestWorkflowMessage(true)
			p := msg.EventPayload

			dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil).Once()
			dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(false, nil).Once()
			dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(terminalStatus, nil).Once()

			err := we.ExecuteWorkflow(context.Background(), msg)
			assert.ErrorIs(t, err, entities.ErrJobAlreadyEnded)
			assert.NotErrorIs(t, err, entities.ErrJobAlreadyClaimed)
			dm.mock.AssertNotCalled(t, "GetTableColumns", mock.Anything, mock.Anything)
		})
	}
}

type capturePostHogStub struct {
	posthog.Client
	events chan posthog.CaptureEvent
}

func (s *capturePostHogStub) Capture(_ context.Context, event posthog.CaptureEvent) error {
	s.events <- event
	return nil
}

func TestTerminateWorkflow_PassesWorkspaceIDToTableCompletionEvent(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	ph := &capturePostHogStub{events: make(chan posthog.CaptureEvent, 2)}
	we.postHogClient = ph
	msg := createTestWorkflowMessage(true)
	msg.EventPayload.WorkspaceID = "ws-early-term-123"

	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, msg.EventPayload.JobId).Return(0, nil)
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, msg.EventPayload.TableInstanceID, entities.TableInstanceStatusCompleted).Return(nil)

	captured := make(chan tableCompletionPayload, 1)
	we.tableCompletionPublishHook = func(payload tableCompletionPayload) {
		captured <- payload
	}

	errMsg := "missing columns"
	we.terminateWorkflow(context.Background(), msg, entities.JobStatusFailed, entities.TableInstanceStatusCompleted, &errMsg, "manual", time.Now())

	select {
	case got := <-captured:
		assert.Equal(t, "ws-early-term-123", got.WorkspaceID)
		assert.Equal(t, msg.EventPayload.OrganizationID, got.OrganizationID)
		assert.Equal(t, msg.EventPayload.JobId, got.JobID)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tableCompletionPayload")
	}

	select {
	case ev := <-ph.events:
		assert.Equal(t, "Job Failed", ev.Event)
		assert.Equal(t, "ws-early-term-123", ev.Context["group_id"])
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Job Failed PostHog event")
	}
	_ = json.Marshal
}

func TestExecuteWorkflow_PassesWorkspaceIDToTrackJobStartedAndFailed(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	ph := &capturePostHogStub{events: make(chan posthog.CaptureEvent, 4)}
	we.postHogClient = ph
	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload
	p.WorkspaceID = "ws-exec-123"

	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).
		Return([]*entities.TableColumn{{ID: "other-col", TableInstanceID: p.TableInstanceID}}, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-exec-123", nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	err := we.ExecuteWorkflow(context.Background(), msg)
	assert.Error(t, err)

	seen := map[string]string{}
	for i := 0; i < 2; i++ {
		select {
		case ev := <-ph.events:
			groupID, _ := ev.Context["group_id"].(string)
			seen[ev.Event] = groupID
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for PostHog events (got %d)", i)
		}
	}
	assert.Equal(t, "ws-exec-123", seen["Job Started"])
	assert.Equal(t, "ws-exec-123", seen["Job Failed"])
}

// A failed job's stored error must be the friendly message, never the provider reply
// (which can quote the API key that was sent).
func TestTerminateWorkflow_FailedJobErrorHasNoProviderBody(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	raw := `datasource execution failed: API returned status 401: {"error":"invalid api key sk-test-ABC123"}`
	we.terminateWorkflow(context.Background(), msg, entities.JobStatusFailed, entities.TableInstanceStatusError, &raw, "manual", time.Now())

	dm.mock.AssertCalled(t, "UpdateJobQueue", mock.Anything, mock.MatchedBy(func(j entities.JobQueue) bool {
		return j.Status == entities.JobStatusFailed && j.ErrorMessage != nil &&
			*j.ErrorMessage != "" &&
			!strings.Contains(*j.ErrorMessage, "sk-test-ABC123") &&
			!strings.Contains(*j.ErrorMessage, "invalid api key") &&
			!strings.Contains(*j.ErrorMessage, "{")
	}))
}

// The converter matches its markers at the start of the message, and it reads "429" and
// "403" anywhere as a rate limit or a permission error. A job error must keep its own text
// through both: behind the executor's wrappers, and with those digits in a count.
func TestTerminateWorkflow_FailedJobErrorKeepsItsMeaning(t *testing.T) {
	const wrap = "datasource execution failed: failed to execute datasource API: datasource execution failed: "
	for raw, want := range map[string]string{
		wrap + data.RichAPINotConnectedPrefix + " workspace has no verified RichAPI key":                 "Connect your RichAPI key in Integrations to run enrichments.",
		wrap + data.RichAPIInvalidKeyPrefix + " reconnect the RichAPI key in workspace integrations":     "RichAPI rejected your key. Update or reconnect it in Integrations.",
		wrap + "richapi_insufficient_credits_byok: RichAPI replied 402 to the workspace's own key":       "Your RichAPI key has no credits remaining. Top up your RichAPI balance or update your RichAPI key in Integrations.",
		"datasource execution failed: Partial import saved 1429 rows. A later page could not be loaded.": "Partial import saved 1429 rows. A later page could not be loaded.",
		// An engine error the converter does not know keeps its wrappers, so it is never shown as written.
		wrap + "apify chunk HTTP 500: upstream failure with secret value hunter2hunter2": "An unexpected error occurred. Please try again or contact support if the issue persists",
	} {
		dm := new(MockDataManager)
		we := newLifecycleTestExecutor(t, dm)
		msg := createTestWorkflowMessage(true)
		p := msg.EventPayload
		dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
		dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
		dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

		we.terminateWorkflow(context.Background(), msg, entities.JobStatusFailed, entities.TableInstanceStatusError, &raw, "manual", time.Now())

		dm.mock.AssertCalled(t, "UpdateJobQueue", mock.Anything, mock.MatchedBy(func(j entities.JobQueue) bool {
			return j.ErrorMessage != nil && *j.ErrorMessage == want
		}))
	}
}
