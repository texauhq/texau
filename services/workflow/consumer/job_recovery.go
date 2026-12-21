package consumer

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	workflow "github.com/texauhq/texau-v3-workflows/services/workflow/processor"
)

// jobStartRetryDelay spaces the retries of a job whose queued -> running write failed.
var jobStartRetryDelay = 10 * time.Second

const (
	// lostJobSweepDelay holds off a fresh pod's first sweep. During a rolling deploy the old pods
	// keep running jobs (and may not heartbeat them, if they predate the heartbeat) until they
	// stop; 10 minutes lets them drain before a new pod judges their jobs lost.
	lostJobSweepDelay    = 10 * time.Minute
	lostJobSweepInterval = time.Minute
)

// holdJob records a job this pod received (queued in memory or running); its heartbeat is
// stamped in the job row until releaseJob.
func (c *Consumer) holdJob(jobID string) {
	if jobID != "" {
		c.heldJobs.Store(jobID, struct{}{})
	}
}

func (c *Consumer) trackActiveSlot(jobID, workspaceID string) {
	if jobID != "" && workspaceID != "" {
		c.heldWorkspaces.Store(jobID, workspaceID)
	}
}

func (c *Consumer) untrackActiveSlot(jobID string) {
	if jobID != "" {
		c.heldWorkspaces.Delete(jobID)
	}
}

func (c *Consumer) releaseJob(jobID string) {
	c.heldJobs.Delete(jobID)
	c.heldWorkspaces.Delete(jobID)
}

func (c *Consumer) acquireRunningJob(jobID string) {
	if jobID == "" {
		return
	}
	c.runningMu.Lock()
	if c.runningJobs == nil {
		c.runningJobs = make(map[string]int)
	}
	c.runningJobs[jobID]++
	c.runningMu.Unlock()
}

// releaseRunningJob decrements this pod's active execution count for jobID and
// reports whether another worker on this pod is still executing it.
func (c *Consumer) releaseRunningJob(jobID string) bool {
	if jobID == "" {
		return false
	}
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	n := c.runningJobs[jobID]
	if n <= 1 {
		delete(c.runningJobs, jobID)
		return false
	}
	c.runningJobs[jobID] = n - 1
	return true
}

func (c *Consumer) isJobRunningLocally(jobID string) bool {
	if jobID == "" {
		return false
	}
	c.runningMu.Lock()
	defer c.runningMu.Unlock()
	return c.runningJobs[jobID] > 0
}

// retryJobLater hands a job that could not start (DB error on queued -> running) back to the
// dispatcher after a delay. Its delivery stays un-acked until a terminal state or shutdown.
func (c *Consumer) retryJobLater(msg *entities.WorkflowMessage) {
	time.AfterFunc(jobStartRetryDelay, func() {
		select {
		case <-c.stopChan:
			c.nackDelivery(msg)
			return
		default:
			c.dispatcher.Enqueue(msg)
		}
	})
}

// heartbeatHeld stamps the DB heartbeat and refreshes the Redis ZSET slot of every held job.
func (c *Consumer) heartbeatHeld(ctx context.Context) {
	var ids []string
	c.heldJobs.Range(func(key, _ any) bool {
		ids = append(ids, key.(string))
		return true
	})
	if err := c.workflowExecutor.HeartbeatJobs(ctx, ids); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]any{"jobs": len(ids)}).Warn("Failed to stamp job heartbeats")
	}
	c.heldWorkspaces.Range(func(key, value any) bool {
		jobID, _ := key.(string)
		wsID, _ := value.(string)
		if jobID != "" && wsID != "" {
			_ = c.limiter.HeartbeatJob(ctx, wsID, jobID)
		}
		return true
	})
}

// recoverLostJobs runs one sweep and gives back the slot of every job it failed. The release is
// per job and idempotent, so the job's own worker releasing too (a swept job that was still
// running here) does not free a second slot.
func (c *Consumer) recoverLostJobs(ctx context.Context) {
	lost := c.workflowExecutor.RecoverLostJobs(ctx)
	for _, job := range lost {
		c.limiter.ReleaseJob(ctx, job.WorkspaceID, job.ID)
	}
	if len(lost) > 0 {
		c.dispatcher.NotifySlotAvailable()
	}
}

func (c *Consumer) heartbeatHeldJobs(ctx context.Context) {
	ticker := time.NewTicker(workflow.JobHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopChan:
			return
		case <-ticker.C:
			c.heartbeatHeld(ctx)
		}
	}
}

func (c *Consumer) sweepLostJobs(ctx context.Context) {
	select {
	case <-c.stopChan:
		return
	case <-time.After(lostJobSweepDelay):
	}
	ticker := time.NewTicker(lostJobSweepInterval)
	defer ticker.Stop()
	for {
		c.recoverLostJobs(ctx)
		select {
		case <-c.stopChan:
			return
		case <-ticker.C:
		}
	}
}
