package consumer

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type lostJobsExecutor struct {
	stubExecutor
	lost []entities.LostJob
}

func (e *lostJobsExecutor) RecoverLostJobs(_ context.Context) []entities.LostJob { return e.lost }

func activeJobs(c *Consumer, workspaceID string) int64 {
	f := c.limiter.redis.(*fakeRedis)
	f.mu.Lock()
	defer f.mu.Unlock()
	return int64(len(f.zsets[activeJobsKeyPrefix+workspaceID+activeJobsKeySuffix]))
}

func jobMsg(jobID, workspaceID string) *entities.WorkflowMessage {
	return &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: jobID, WorkspaceID: workspaceID, PlanTier: "teams_plan"}}
}

// A pod stops with jobs dispatched into its worker queue (each holding a slot) and one job still
// pending in memory (no slot). The sweep fails all of them and gives back exactly the slots the
// dispatched jobs held, so another live job's slot is untouched.
func TestRecoverLostJobs_FreesSlotsOfDispatchedJobsOnly(t *testing.T) {
	c, _ := newE2EConsumer(t)
	ctx := context.Background()

	assert.True(t, mustAcquire(t, c, "ws-1")) // a live job on another pod

	c.dispatcher.Enqueue(jobMsg("job-1", "ws-1"))
	c.dispatcher.Enqueue(jobMsg("job-2", "ws-1"))
	c.dispatcher.tryDispatch(ctx) // one job per workspace per pass
	c.dispatcher.tryDispatch(ctx)
	assert.Len(t, c.workQueue, 2)
	assert.Equal(t, int64(3), activeJobs(c, "ws-1"))

	c.workflowExecutor = &lostJobsExecutor{lost: []entities.LostJob{
		{ID: "job-1", WorkspaceID: "ws-1"},
		{ID: "job-2", WorkspaceID: "ws-1"},
		{ID: "never-dispatched", WorkspaceID: "ws-1"},
	}}
	c.recoverLostJobs(ctx)

	assert.Equal(t, int64(1), activeJobs(c, "ws-1"))
}

// The sweep and the job's own worker may both release a swept job that was still running;
// only one of them frees the slot.
func TestReleaseJob_FreesSlotOnce(t *testing.T) {
	c, _ := newE2EConsumer(t)
	ctx := context.Background()

	assert.True(t, mustAcquire(t, c, "ws-1")) // a live job on another pod
	c.dispatcher.Enqueue(jobMsg("job-1", "ws-1"))
	c.dispatcher.tryDispatch(ctx)
	assert.Equal(t, int64(2), activeJobs(c, "ws-1"))

	c.limiter.ReleaseJob(ctx, "ws-1", "job-1") // sweep
	c.limiter.ReleaseJob(ctx, "ws-1", "job-1") // worker

	assert.Equal(t, int64(1), activeJobs(c, "ws-1"))
}

func mustAcquire(t *testing.T, c *Consumer, workspaceID string) bool {
	t.Helper()
	ok, err := c.limiter.TryAcquire(context.Background(), workspaceID, "teams_plan", "")
	assert.NoError(t, err)
	return ok
}

func TestHoldJob_TracksUntilReleased(t *testing.T) {
	c, _ := newE2EConsumer(t)

	c.holdJob("job-1")
	_, held := c.heldJobs.Load("job-1")
	assert.True(t, held)

	c.releaseJob("job-1")
	_, held = c.heldJobs.Load("job-1")
	assert.False(t, held)
}

// startFailsOnceExecutor fails the first start of every job like a DB error would, then runs it.
type startFailsOnceExecutor struct {
	stubExecutor
	calls atomic.Int64
}

func (e *startFailsOnceExecutor) ExecuteWorkflow(ctx context.Context, msg *entities.WorkflowMessage) error {
	if e.calls.Add(1) == 1 {
		return fmt.Errorf("start job %s: %w", msg.EventPayload.JobId, entities.ErrJobNotStarted)
	}
	return e.stubExecutor.ExecuteWorkflow(ctx, msg)
}

// A job whose start write failed was acked on receipt, so the pod requeues it itself: it stays
// held (heartbeated), gives its slot back while it waits, and runs once the DB answers.
func TestWorker_RetriesJobThatCouldNotStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, _ := newE2EConsumer(t)
	exec := &startFailsOnceExecutor{}
	c.workflowExecutor = exec
	prev := jobStartRetryDelay
	jobStartRetryDelay = 50 * time.Millisecond
	defer func() { jobStartRetryDelay = prev }()

	c.dispatcher.Start(ctx)
	defer c.dispatcher.Stop()
	go c.workflowWorker(ctx, 1)

	c.holdJob("job-1")
	c.dispatcher.Enqueue(jobMsg("job-1", "ws-1"))

	assert.Eventually(t, func() bool { return exec.calls.Load() == 1 }, time.Second, 5*time.Millisecond)
	assert.Eventually(t, func() bool { return activeJobs(c, "ws-1") == 0 }, time.Second, 5*time.Millisecond)
	_, held := c.heldJobs.Load("job-1")
	assert.True(t, held, "a job waiting to retry keeps its heartbeat")

	assert.Eventually(t, func() bool { return exec.count() == 1 }, 2*time.Second, 10*time.Millisecond)
	assert.Eventually(t, func() bool { _, held := c.heldJobs.Load("job-1"); return !held }, time.Second, 5*time.Millisecond)
	assert.Equal(t, int64(0), activeJobs(c, "ws-1"))
}

func TestConsumer_HeartbeatHeld_OnlyRefreshesDispatchedZSETSlots(t *testing.T) {
	c, _ := newE2EConsumer(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_000, 0)
	c.limiter.nowFunc = func() time.Time { return now }

	// job-active acquired a ZSET slot at t0; job-pending is only in heldJobs (un-dispatched).
	ok, err := c.limiter.TryAcquireWithLimit(ctx, "ws-1", "trial_plan", "job-active", 1)
	assert.NoError(t, err)
	assert.True(t, ok)

	c.holdJob("job-active")
	c.trackActiveSlot("job-active", "ws-1")
	c.holdJob("job-pending")

	f := c.limiter.redis.(*fakeRedis)
	f.mu.Lock()
	f.evalCalls = 0
	f.mu.Unlock()

	now = now.Add(45 * time.Second)
	c.heartbeatHeld(ctx)

	f.mu.Lock()
	evalCalls := f.evalCalls
	z := f.zsets[activeJobsKeyPrefix+"ws-1"+activeJobsKeySuffix]
	activeScore := z["job-active"]
	_, pendingInZSET := z["job-pending"]
	f.mu.Unlock()

	assert.Equal(t, 1, evalCalls, "heartbeatHeld must issue Redis EVAL only once (for dispatched job-active)")
	assert.Equal(t, now.Unix(), activeScore, "dispatched slot must have ZSET score refreshed")
	assert.False(t, pendingInZSET, "un-dispatched job must not be added to ZSET")
}
