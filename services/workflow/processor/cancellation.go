package workflow

import (
	"context"
	"time"
)

const jobCancelChannel = "job.cancel"

// StartCancellationSubscriber subscribes to the Redis "job.cancel" pub/sub channel and
// marks jobs as cancelled in-memory via cancelledJobs. Must be called once at service startup.
// Automatically reconnects if the subscription drops.
func (we *WorkflowExecutor) StartCancellationSubscriber(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
				we.runCancellationSubscriber(ctx)
				// Brief pause before reconnecting to avoid tight loop on persistent errors
				select {
				case <-ctx.Done():
					return
				case <-time.After(2 * time.Second):
				}
			}
		}
	}()
}

func (we *WorkflowExecutor) runCancellationSubscriber(ctx context.Context) {
	pubsub := we.redisClient.Subscribe(ctx, jobCancelChannel)
	defer func() { _ = pubsub.Close() }()

	we.logger.Info(ctx, "Job cancellation subscriber started")

	ch := pubsub.Channel()
	for {
		select {
		case msg, ok := <-ch:
			if !ok {
				// Channel closed — outer loop will reconnect
				we.logger.Warn(ctx, "Job cancellation pub/sub channel closed, reconnecting")
				return
			}
			jobID := msg.Payload
			we.cancelJob(jobID)
			we.logger.WithFields(ctx, map[string]interface{}{
				"job_id": jobID,
			}).Info("Job cancellation signal received via pub/sub")
		case <-ctx.Done():
			return
		}
	}
}

// registerJobCancel records a running job's cancel func so pub/sub or DB-polled
// cancellation can abort in-flight work immediately. If the job was already marked
// cancelled before registration, cancel is invoked right away.
func (we *WorkflowExecutor) registerJobCancel(jobID string, cancel context.CancelFunc) {
	if jobID == "" || cancel == nil {
		return
	}
	we.jobCancels.Store(jobID, cancel)
	if _, ok := we.cancelledJobs.Load(jobID); ok {
		cancel()
	}
}

func (we *WorkflowExecutor) cancelJob(jobID string) {
	if jobID == "" {
		return
	}
	we.cancelledJobs.Store(jobID, struct{}{})
	if cancelVal, ok := we.jobCancels.Load(jobID); ok {
		if cancel, ok := cancelVal.(context.CancelFunc); ok && cancel != nil {
			cancel()
		}
	}
}
