package consumer

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	workflow "github.com/texauhq/texau-v3-workflows/services/workflow/processor"
)

func TestNewConsumer(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})

	tests := []struct {
		name              string
		config            *entities.Config
		expectedQueueSize int
		expectedWorkers   int
	}{
		{
			name: "with configured worker pool size",
			config: &entities.Config{
				WorkerPoolSize: 15,
			},
			expectedQueueSize: 30, // workerCount * 2
			expectedWorkers:   15,
		},
		{
			name: "with zero worker pool size - should use default",
			config: &entities.Config{
				WorkerPoolSize: 0,
			},
			expectedQueueSize: 20, // 10 * 2 (default)
			expectedWorkers:   10,
		},
		{
			name: "with large worker pool size",
			config: &entities.Config{
				WorkerPoolSize: 100,
			},
			expectedQueueSize: 200, // 100 * 2
			expectedWorkers:   100,
		},
		{
			name: "with small worker pool size",
			config: &entities.Config{
				WorkerPoolSize: 1,
			},
			expectedQueueSize: 2, // 1 * 2
			expectedWorkers:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			consumer := NewConsumer(nil, nil, tt.config, logger, nil, nil)

			if consumer == nil {
				t.Fatal("NewConsumer() returned nil")
			}

			if consumer.config != tt.config {
				t.Error("Config not set correctly")
			}

			if consumer.logger != logger {
				t.Error("Logger not set correctly")
			}

			if consumer.stopChan == nil {
				t.Error("stopChan should be initialized")
			}

			if consumer.workQueue == nil {
				t.Error("workQueue should be initialized")
			}

			// Verify work queue capacity
			queueCap := cap(consumer.workQueue)
			if queueCap != tt.expectedQueueSize {
				t.Errorf("workQueue capacity = %d, want %d", queueCap, tt.expectedQueueSize)
			}
		})
	}
}

func TestNewConsumer_ChannelInitialization(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})
	config := &entities.Config{
		WorkerPoolSize: 5,
	}

	consumer := NewConsumer(nil, nil, config, logger, nil, nil)

	// Test that channels are properly initialized and can be used
	select {
	case <-consumer.stopChan:
		t.Error("stopChan should not have any data initially")
	default:
		// Expected - channel is empty
	}

	// Test work queue is writable
	testMsg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{
			JobId: "test-job",
		},
	}

	select {
	case consumer.workQueue <- testMsg:
		// Successfully sent to queue
	default:
		t.Error("Should be able to write to workQueue")
	}

	// Read back to verify
	select {
	case msg := <-consumer.workQueue:
		if msg.EventPayload.JobId != "test-job" {
			t.Errorf("JobId = %q, want %q", msg.EventPayload.JobId, "test-job")
		}
	default:
		t.Error("Should be able to read from workQueue")
	}
}

type mockAcknowledger struct {
	mu      sync.Mutex
	acks    int
	nacks   int
	requeue bool
}

func (m *mockAcknowledger) Ack(_ uint64, _ bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acks++
	return nil
}

func (m *mockAcknowledger) Nack(_ uint64, _ bool, requeue bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nacks++
	m.requeue = requeue
	return nil
}

func (m *mockAcknowledger) Reject(_ uint64, _ bool) error { return nil }

func (m *mockAcknowledger) counts() (acks, nacks int, requeue bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.acks, m.nacks, m.requeue
}

func TestConsumer_DefersAckUntilExecuteWorkflowCompletes(t *testing.T) {
	c, exec := newE2EConsumer(t)
	ack := &mockAcknowledger{}
	delivery := makeDelivery("ws-1", "teams_plan", "job-ack-1", 1)
	delivery.Acknowledger = ack
	delivery.DeliveryTag = 1

	stopped := c.handleDelivery(context.Background(), delivery)
	require.False(t, stopped)

	// Must NOT be acked before ExecuteWorkflow reaches a terminal state.
	acks, nacks, _ := ack.counts()
	assert.Equal(t, 0, acks, "Ack must be deferred until ExecuteWorkflow completes")
	assert.Equal(t, 0, nacks)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()
	go c.workflowWorker(ctx, 1)

	assert.Eventually(t, func() bool {
		return exec.count() == 1
	}, time.Second, 5*time.Millisecond)

	assert.Eventually(t, func() bool {
		a, _, _ := ack.counts()
		return a == 1
	}, time.Second, 5*time.Millisecond, "Ack(false) must be called after ExecuteWorkflow reaches terminal state")
}

func TestConsumer_DoesNotAckOnErrJobNotStartedUntilRetrySucceeds(t *testing.T) {
	c, _ := newE2EConsumer(t)
	exec := &startFailsOnceExecutor{}
	c.workflowExecutor = exec
	prev := jobStartRetryDelay
	jobStartRetryDelay = 30 * time.Millisecond
	defer func() { jobStartRetryDelay = prev }()

	ack := &mockAcknowledger{}
	delivery := makeDelivery("ws-1", "teams_plan", "job-retry-ack", 1)
	delivery.Acknowledger = ack
	delivery.DeliveryTag = 2

	require.False(t, c.handleDelivery(context.Background(), delivery))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()
	go c.workflowWorker(ctx, 1)

	// First attempt returns ErrJobNotStarted -> must NOT ack yet.
	assert.Eventually(t, func() bool { return exec.calls.Load() == 1 }, time.Second, 5*time.Millisecond)
	acks, _, _ := ack.counts()
	assert.Equal(t, 0, acks, "must not Ack when ExecuteWorkflow returns ErrJobNotStarted")

	// Second attempt succeeds -> now Ack must be called.
	assert.Eventually(t, func() bool {
		a, _, _ := ack.counts()
		return a == 1
	}, time.Second, 5*time.Millisecond)
}

func TestConsumer_NacksPendingDeliveriesOnStop(t *testing.T) {
	c, _ := newE2EConsumer(t)
	ack := &mockAcknowledger{}
	delivery := makeDelivery("ws-1", "teams_plan", "job-stop-nack", 1)
	delivery.Acknowledger = ack
	delivery.DeliveryTag = 3

	require.False(t, c.handleDelivery(context.Background(), delivery))

	close(c.stopChan)
	c.nackPendingDeliveries()

	acks, nacks, requeue := ack.counts()
	assert.Equal(t, 0, acks)
	assert.Equal(t, 1, nacks, "pending deliveries must be Nacked on shutdown")
	assert.True(t, requeue, "Nack on shutdown must set requeue=true")
	assert.True(t, errors.Is(entities.ErrJobNotStarted, entities.ErrJobNotStarted))
}

func TestConsumer_Stop_DrainsActiveWorkersBeforeNackingPending(t *testing.T) {
	c, _ := newE2EConsumer(t)
	started := make(chan struct{})
	release := make(chan struct{})
	c.workflowExecutor = &blockingExecutor{started: started, release: release}

	activeAck := &mockAcknowledger{}
	d1 := makeDelivery("ws-1", "trial_plan", "job-active", 1)
	d1.Acknowledger = activeAck
	d1.DeliveryTag = 1

	pendingAck := &mockAcknowledger{}
	d2 := makeDelivery("ws-1", "trial_plan", "job-pending", 1)
	d2.Acknowledger = pendingAck
	d2.DeliveryTag = 2

	c.dispatcher.Start(context.Background())
	c.workerWG.Add(1)
	go func() {
		defer c.workerWG.Done()
		c.workflowWorker(context.Background(), 1)
	}()

	require.False(t, c.handleDelivery(context.Background(), d1))
	<-started
	require.False(t, c.handleDelivery(context.Background(), d2))

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- c.Stop(context.Background())
	}()

	// Pending delivery must not be Nacked until active worker drains.
	time.Sleep(20 * time.Millisecond)
	_, nacksBeforeDrain, _ := pendingAck.counts()
	assert.Equal(t, 0, nacksBeforeDrain)

	close(release)
	require.NoError(t, <-stopDone)

	a1, n1, _ := activeAck.counts()
	assert.Equal(t, 1, a1, "active worker must Ack after finishing")
	assert.Equal(t, 0, n1)

	a2, n2, requeue2 := pendingAck.counts()
	assert.Equal(t, 0, a2)
	assert.Equal(t, 1, n2, "pending delivery must be Nacked after worker drains")
	assert.True(t, requeue2)
}

type blockingExecutor struct {
	stubExecutor
	started chan struct{}
	release chan struct{}
}

func (b *blockingExecutor) ExecuteWorkflow(_ context.Context, _ *entities.WorkflowMessage) error {
	close(b.started)
	<-b.release
	return nil
}

type alreadyClaimedExecutor struct {
	stubExecutor
	calls atomic.Int64
}

func (e *alreadyClaimedExecutor) ExecuteWorkflow(_ context.Context, msg *entities.WorkflowMessage) error {
	e.calls.Add(1)
	return fmt.Errorf("start job %s: %w", msg.EventPayload.JobId, entities.ErrJobAlreadyClaimed)
}

type primaryThenDuplicateExecutor struct {
	stubExecutor
	calls   atomic.Int64
	started chan struct{}
	release chan struct{}
}

func (e *primaryThenDuplicateExecutor) ExecuteWorkflow(_ context.Context, msg *entities.WorkflowMessage) error {
	if e.calls.Add(1) == 1 {
		close(e.started)
		<-e.release
		return nil
	}
	return fmt.Errorf("start job %s: %w", msg.EventPayload.JobId, entities.ErrJobAlreadyClaimed)
}

type alreadyEndedExecutor struct {
	stubExecutor
	calls atomic.Int64
}

func (e *alreadyEndedExecutor) ExecuteWorkflow(_ context.Context, msg *entities.WorkflowMessage) error {
	e.calls.Add(1)
	return fmt.Errorf("start job %s: %w", msg.EventPayload.JobId, entities.ErrJobAlreadyEnded)
}

func newSharedRedisConsumer(t *testing.T, shared *fakeRedis, exec workflow.Executor) *Consumer {
	t.Helper()
	c, _ := newE2EConsumer(t)
	c.workflowExecutor = exec
	c.limiter = NewWorkspaceLimiter(shared, c.logger, c.config.WorkspaceConcurrencyLimit)
	c.dispatcher = NewJobDispatcher(c.workQueue, c.limiter, c.logger, c.config.DispatcherPlanPriority)
	c.dispatcher.onSlotAcquired = c.trackActiveSlot
	c.dispatcher.onSlotReleased = c.untrackActiveSlot
	return c
}

func TestConsumer_DuplicateDelivery_ErrJobAlreadyClaimed_AcksOnlyAndPreservesLimiterState(t *testing.T) {
	c, _ := newE2EConsumer(t)
	started := make(chan struct{})
	release := make(chan struct{})
	exec := &primaryThenDuplicateExecutor{started: started, release: release}
	c.workflowExecutor = exec

	const (
		wsID  = "ws-dup-1"
		jobID = "job-dup-1"
	)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()
	go c.workflowWorker(ctx, 1)
	go c.workflowWorker(ctx, 2)

	// Worker 1 claims and actively runs the job on this pod.
	ack1 := &mockAcknowledger{}
	primaryDelivery := makeDelivery(wsID, "trial_plan", jobID, 1)
	primaryDelivery.Acknowledger = ack1
	primaryDelivery.DeliveryTag = 1
	require.False(t, c.handleDelivery(context.Background(), primaryDelivery))
	<-started

	// Worker 2 receives a duplicate delivery of the same job on this same pod.
	ack2 := &mockAcknowledger{}
	dupDelivery := makeDelivery(wsID, "trial_plan", jobID, 1)
	dupDelivery.Acknowledger = ack2
	dupDelivery.DeliveryTag = 99
	require.False(t, c.handleDelivery(context.Background(), dupDelivery))

	assert.Eventually(t, func() bool {
		return exec.calls.Load() == 2
	}, time.Second, 5*time.Millisecond)

	assert.Eventually(t, func() bool {
		a, _, _ := ack2.counts()
		return a == 1
	}, time.Second, 5*time.Millisecond, "duplicate delivery must be Acked")

	_, nacks2, _ := ack2.counts()
	assert.Equal(t, 0, nacks2, "duplicate delivery must not be Nacked")

	_, stillHeld := c.heldJobs.Load(jobID)
	assert.True(t, stillHeld, "same-pod duplicate delivery must not clear heldJobs of the running job")

	trackedWS, stillTracked := c.heldWorkspaces.Load(jobID)
	assert.True(t, stillTracked, "same-pod duplicate delivery must not untrack active ZSET slot")
	assert.Equal(t, wsID, trackedWS)

	assert.Equal(t, int64(1), activeJobs(c, wsID), "same-pod duplicate delivery must not release Redis ZSET slot")
	secondAcquired, err := c.limiter.TryAcquire(context.Background(), wsID, "trial_plan", "job-other")
	require.NoError(t, err)
	assert.False(t, secondAcquired, "workspace concurrency limit must remain enforced by active job's slot")

	// Once the primary worker finishes, all state is released.
	close(release)
	assert.Eventually(t, func() bool {
		a, _, _ := ack1.counts()
		return a == 1
	}, time.Second, 5*time.Millisecond)
	assert.Eventually(t, func() bool {
		return activeJobs(c, wsID) == 0
	}, time.Second, 5*time.Millisecond)
	_, stillHeldAfter := c.heldJobs.Load(jobID)
	assert.False(t, stillHeldAfter)
	_, stillTrackedAfter := c.heldWorkspaces.Load(jobID)
	assert.False(t, stillTrackedAfter)
}

func TestConsumer_DuplicateDeliveryOnSecondConsumer_ClearsLocalStateAndPreservesRedisSlot(t *testing.T) {
	shared := newFakeRedis()
	started := make(chan struct{})
	release := make(chan struct{})
	c1 := newSharedRedisConsumer(t, shared, &blockingExecutor{started: started, release: release})
	dupExec := &alreadyClaimedExecutor{}
	c2 := newSharedRedisConsumer(t, shared, dupExec)

	const (
		wsID  = "ws-dup-2"
		jobID = "job-dup-2"
	)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c1.dispatcher.Start(ctx)
	defer c1.dispatcher.Stop()
	c2.dispatcher.Start(ctx)
	defer c2.dispatcher.Stop()
	go c1.workflowWorker(ctx, 1)
	go c2.workflowWorker(ctx, 1)

	// Consumer 1 owns and is actively running the job.
	ack1 := &mockAcknowledger{}
	d1 := makeDelivery(wsID, "trial_plan", jobID, 1)
	d1.Acknowledger = ack1
	d1.DeliveryTag = 1
	require.False(t, c1.handleDelivery(context.Background(), d1))
	<-started

	// Duplicate delivery arrives on Consumer 2 (not running the job).
	ack2 := &mockAcknowledger{}
	d2 := makeDelivery(wsID, "trial_plan", jobID, 1)
	d2.Acknowledger = ack2
	d2.DeliveryTag = 2
	require.False(t, c2.handleDelivery(context.Background(), d2))

	assert.Eventually(t, func() bool {
		return dupExec.calls.Load() == 1
	}, time.Second, 5*time.Millisecond)
	assert.Eventually(t, func() bool {
		a, _, _ := ack2.counts()
		return a == 1
	}, time.Second, 5*time.Millisecond, "second consumer must Ack duplicate delivery")

	// Consumer 2 must clear its own local heldJobs and heldWorkspaces entries.
	assert.Eventually(t, func() bool {
		_, held := c2.heldJobs.Load(jobID)
		_, tracked := c2.heldWorkspaces.Load(jobID)
		return !held && !tracked
	}, time.Second, 5*time.Millisecond, "second consumer must clear its local heldJobs and heldWorkspaces")

	// Consumer 1's state and Redis ZSET slot must remain intact.
	_, c1Held := c1.heldJobs.Load(jobID)
	assert.True(t, c1Held, "owner consumer heldJobs must remain intact")
	_, c1Tracked := c1.heldWorkspaces.Load(jobID)
	assert.True(t, c1Tracked, "owner consumer heldWorkspaces must remain intact")
	assert.Equal(t, int64(1), activeJobs(c1, wsID), "second consumer must not release owner's Redis ZSET slot")

	otherAcquired, err := c2.limiter.TryAcquire(context.Background(), wsID, "trial_plan", "job-other")
	require.NoError(t, err)
	assert.False(t, otherAcquired, "workspace concurrency limit must still block new jobs")

	// When Consumer 1 finishes, Redis ZSET slot and Consumer 1 local state are cleaned up.
	close(release)
	assert.Eventually(t, func() bool {
		return activeJobs(c1, wsID) == 0
	}, time.Second, 5*time.Millisecond)
}

func TestConsumer_LateDelivery_ErrJobAlreadyEnded_AcksAndReleasesAllState(t *testing.T) {
	c, _ := newE2EConsumer(t)
	exec := &alreadyEndedExecutor{}
	c.workflowExecutor = exec

	const (
		wsID  = "ws-ended-1"
		jobID = "job-ended-1"
	)

	ack := &mockAcknowledger{}
	lateDelivery := makeDelivery(wsID, "trial_plan", jobID, 1)
	lateDelivery.Acknowledger = ack
	lateDelivery.DeliveryTag = 7

	require.False(t, c.handleDelivery(context.Background(), lateDelivery))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()
	go c.workflowWorker(ctx, 1)

	assert.Eventually(t, func() bool {
		return exec.calls.Load() == 1
	}, time.Second, 5*time.Millisecond)

	assert.Eventually(t, func() bool {
		a, _, _ := ack.counts()
		return a == 1
	}, time.Second, 5*time.Millisecond, "late delivery for ended job must be Acked")

	assert.Eventually(t, func() bool {
		return activeJobs(c, wsID) == 0
	}, time.Second, 5*time.Millisecond, "late delivery for ended job must release Redis ZSET slot")

	_, held := c.heldJobs.Load(jobID)
	assert.False(t, held, "late delivery for ended job must clear heldJobs")
	_, tracked := c.heldWorkspaces.Load(jobID)
	assert.False(t, tracked, "late delivery for ended job must clear heldWorkspaces")

	nextAcquired, err := c.limiter.TryAcquire(context.Background(), wsID, "trial_plan", "job-next")
	require.NoError(t, err)
	assert.True(t, nextAcquired, "workspace slot must be available after ended job releases it")
}
