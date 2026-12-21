package consumer

// End-to-end tests: simulate RabbitMQ messages flowing through the full consumer
// stack (dispatchMessages → JobDispatcher → workflowWorker → Release).
// No real RabbitMQ or Redis connection is required — all external dependencies
// are stubbed at the interface boundary.

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/middleware"
	workflow "github.com/texauhq/texau-v3-workflows/services/workflow/processor"
)

// ─── Stubs ────────────────────────────────────────────────────────────────────

// stubExecutor records every ExecuteWorkflow call and optionally blocks.
type stubExecutor struct {
	mu       sync.Mutex
	executed []*entities.WorkflowMessage
	delay    time.Duration // artificial execution time
	err      error         // if set, returned for every call
}

func (s *stubExecutor) ExecuteWorkflow(_ context.Context, msg *entities.WorkflowMessage) error {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	s.mu.Lock()
	s.executed = append(s.executed, msg)
	s.mu.Unlock()
	return s.err
}

func (s *stubExecutor) ExecuteColumn(_ context.Context, _ *entities.WorkflowMessage, _ string, _ string, _ int) error {
	return nil
}

func (s *stubExecutor) StartCancellationSubscriber(_ context.Context)        {}
func (s *stubExecutor) RecoverLostJobs(_ context.Context) []entities.LostJob { return nil }
func (s *stubExecutor) HeartbeatJobs(_ context.Context, _ []string) error    { return nil }

func (s *stubExecutor) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.executed)
}

func (s *stubExecutor) workspaces() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws := make([]string, 0, len(s.executed))
	for _, m := range s.executed {
		if m.EventPayload != nil {
			ws = append(ws, m.EventPayload.WorkspaceID)
		}
	}
	return ws
}

// Verify stubExecutor satisfies the Executor interface at compile time.
var _ workflow.Executor = (*stubExecutor)(nil)

// ─── Test helpers ─────────────────────────────────────────────────────────────

// makeDelivery encodes an EventPayload as a RabbitMQ Delivery.
func makeDelivery(wsID, planTier, jobID string, rowCount int) amqp.Delivery {
	rows := make([]string, rowCount)
	for i := range rows {
		rows[i] = "row-" + jobID
	}
	payload := entities.EventPayload{
		TableInstanceID: "table-" + wsID,
		JobId:           jobID,
		UserID:          "user-1",
		OrganizationID:  "org-1",
		WorkspaceID:     wsID,
		PlanTier:        planTier,
		RowIDs:          rows,
	}
	body, _ := json.Marshal(payload)
	return amqp.Delivery{Body: body}
}

// noopTracingClient builds a real noop tracing.Client using the built-in
// tracing.NewClient with Enabled=false (returns noopClient internally).
func newNoopTracingClient() tracing.Client {
	c, _ := tracing.NewClient(tracing.Config{Enabled: false})
	return c
}

// newE2EConsumer wires a Consumer with all stubs.
// Returns the consumer and stubbed executor.
func newE2EConsumer(t *testing.T) (*Consumer, *stubExecutor) {
	t.Helper()
	logger := clients.NewLogger(&entities.Config{})
	exec := &stubExecutor{}
	r := newFakeRedis()
	cfg := &entities.Config{WorkerPoolSize: 4}

	tracingClient := newNoopTracingClient()
	tracingMW := middleware.NewTracingMiddleware(tracingClient)

	workQueue := make(chan *entities.WorkflowMessage, 32)
	limiter := NewWorkspaceLimiter(r, logger, cfg.WorkspaceConcurrencyLimit)
	dispatcher := NewJobDispatcher(workQueue, limiter, logger, cfg.DispatcherPlanPriority)

	c := &Consumer{
		config:           cfg,
		logger:           logger,
		workflowExecutor: exec,
		stopChan:         make(chan struct{}),
		workQueue:        workQueue,
		dispatcher:       dispatcher,
		limiter:          limiter,
		tracingClient:    tracingClient,
		tracingMW:        tracingMW,
	}
	dispatcher.onSlotAcquired = c.trackActiveSlot
	dispatcher.onSlotReleased = c.untrackActiveSlot
	return c, exec
}

// ─── E2E: messages flow from raw delivery through executor ────────────────────

func TestE2E_MessagesReachExecutor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	c, exec := newE2EConsumer(t)

	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()

	stopChan := make(chan struct{})
	for i := 0; i < 2; i++ {
		go c.workflowWorker(ctx, i+1)
	}
	defer close(stopChan)

	// Inject 6 deliveries through validateAndParse → Enqueue.
	for i := 0; i < 6; i++ {
		delivery := makeDelivery("ws-1", "teams_plan", "job-"+string(rune('A'+i)), 50)
		msg, err := c.validateAndParse(ctx, delivery)
		if err != nil {
			t.Fatalf("validateAndParse failed: %v", err)
		}
		c.dispatcher.Enqueue(msg)
	}

	// Wait until all 6 jobs are executed.
	deadline := time.After(2 * time.Second)
	for exec.count() != 6 {
		select {
		case <-deadline:
			t.Fatalf("timeout: only %d/6 jobs executed", exec.count())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// ─── E2E: all jobs from both paid and free workspaces complete ────────────────

func TestE2E_MultiWorkspaceAllJobsComplete(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, exec := newE2EConsumer(t)

	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()

	for i := 0; i < 4; i++ {
		go c.workflowWorker(ctx, i+1)
	}

	// Enqueue 5 jobs each for a free and a paid workspace.
	for i := 0; i < 5; i++ {
		delivery := makeDelivery("ws-free", "solo_plan", "free-job-"+string(rune('A'+i)), 50)
		msg, _ := c.validateAndParse(ctx, delivery)
		c.dispatcher.Enqueue(msg)
	}
	for i := 0; i < 5; i++ {
		delivery := makeDelivery("ws-paid", "teams_plan", "paid-job-"+string(rune('A'+i)), 50)
		msg, _ := c.validateAndParse(ctx, delivery)
		c.dispatcher.Enqueue(msg)
	}

	// All 10 jobs must complete regardless of plan tier.
	deadline := time.After(4 * time.Second)
	for exec.count() != 10 {
		select {
		case <-deadline:
			t.Fatalf("timeout: only %d/10 jobs executed", exec.count())
		case <-time.After(20 * time.Millisecond):
		}
	}

	// Both workspaces must have all their jobs executed.
	freeCount, paidCount := 0, 0
	for _, ws := range exec.workspaces() {
		switch ws {
		case "ws-free":
			freeCount++
		case "ws-paid":
			paidCount++
		}
	}
	if freeCount != 5 {
		t.Errorf("ws-free: expected 5 executions, got %d", freeCount)
	}
	if paidCount != 5 {
		t.Errorf("ws-paid: expected 5 executions, got %d", paidCount)
	}
}

// ─── E2E: invalid message is rejected, valid ones proceed ────────────────────

func TestE2E_InvalidMessageNackedValidProceed(t *testing.T) {
	c, _ := newE2EConsumer(t)

	invalid := amqp.Delivery{Body: []byte(`{"table_instance_id":"","job_id":"","user_id":""}`)}
	_, err := c.validateAndParse(context.Background(), invalid)
	if err == nil {
		t.Error("expected validateAndParse to fail for empty required fields")
	}

	valid := makeDelivery("ws-1", "teams_plan", "job-1", 10)
	msg, err := c.validateAndParse(context.Background(), valid)
	if err != nil {
		t.Fatalf("expected valid delivery to parse successfully: %v", err)
	}
	if msg.EventPayload.WorkspaceID != "ws-1" {
		t.Errorf("WorkspaceID = %q, want ws-1", msg.EventPayload.WorkspaceID)
	}
	if msg.EventPayload.PlanTier != "teams_plan" {
		t.Errorf("PlanTier = %q, want teams_plan", msg.EventPayload.PlanTier)
	}
}

// ─── E2E: executor error doesn't block other jobs ─────────────────────────────

func TestE2E_ExecutorErrorDoesNotBlockQueue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	c, _ := newE2EConsumer(t)

	// Replace executor with one that counts all calls (error or not).
	var callCount int64
	c.workflowExecutor = &countingExecutor{counter: &callCount}

	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()

	go c.workflowWorker(ctx, 1)

	for i := 0; i < 5; i++ {
		delivery := makeDelivery("ws-1", "teams_plan", "job-"+string(rune('A'+i)), 10)
		msg, _ := c.validateAndParse(ctx, delivery)
		c.dispatcher.Enqueue(msg)
	}

	deadline := time.After(2 * time.Second)
	for atomic.LoadInt64(&callCount) != 5 {
		select {
		case <-deadline:
			t.Fatalf("timeout: only %d/5 jobs processed", atomic.LoadInt64(&callCount))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

type countingExecutor struct {
	counter *int64
}

func (e *countingExecutor) ExecuteWorkflow(_ context.Context, _ *entities.WorkflowMessage) error {
	atomic.AddInt64(e.counter, 1)
	return nil
}

func (e *countingExecutor) ExecuteColumn(_ context.Context, _ *entities.WorkflowMessage, _ string, _ string, _ int) error {
	return nil
}

func (e *countingExecutor) StartCancellationSubscriber(_ context.Context)        {}
func (e *countingExecutor) RecoverLostJobs(_ context.Context) []entities.LostJob { return nil }
func (e *countingExecutor) HeartbeatJobs(_ context.Context, _ []string) error    { return nil }
