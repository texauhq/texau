package consumer

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/middleware"
	workflow "github.com/texauhq/texau-v3-workflows/services/workflow/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
)

type Consumer struct {
	rabbitMQ         *clients.RabbitMQClient
	workflowExecutor workflow.Executor
	config           *entities.Config
	logger           *clients.Logger
	tracingClient    tracing.Client
	tracingMW        *middleware.TracingMiddleware
	stopChan         chan struct{}
	workQueue        chan *entities.WorkflowMessage
	dispatcher       *JobDispatcher
	limiter          *WorkspaceLimiter
	maxPending       int
	workerWG         sync.WaitGroup
	heldJobs         sync.Map // jobIDs this pod holds (queued in memory or running) → struct{}
	heldWorkspaces   sync.Map // jobID → workspaceID for jobs that hold an active ZSET slot
	runningMu        sync.Mutex
	runningJobs      map[string]int // jobID → count of workers on this pod executing ExecuteWorkflow
	deliveries       sync.Map       // *entities.WorkflowMessage → amqp091.Delivery (deferred Ack)
}

func NewConsumer(
	rabbitMQ *clients.RabbitMQClient,
	workflowExecutor workflow.Executor,
	config *entities.Config,
	logger *clients.Logger,
	tracingClient tracing.Client,
	redis clients.RedisClient,
) *Consumer {
	workerCount := 10 // Default worker count
	if config.WorkerPoolSize > 0 {
		workerCount = config.WorkerPoolSize
	}

	workQueue := make(chan *entities.WorkflowMessage, workerCount*2)
	limiter := NewWorkspaceLimiter(redis, logger, config.WorkspaceConcurrencyLimit)
	dispatcher := NewJobDispatcher(workQueue, limiter, logger, config.DispatcherPlanPriority)

	c := &Consumer{
		rabbitMQ:         rabbitMQ,
		workflowExecutor: workflowExecutor,
		config:           config,
		logger:           logger,
		tracingClient:    tracingClient,
		tracingMW:        middleware.NewTracingMiddleware(tracingClient),
		stopChan:         make(chan struct{}),
		workQueue:        workQueue,
		dispatcher:       dispatcher,
		limiter:          limiter,
		maxPending:       config.DispatcherMaxPending,
		runningJobs:      make(map[string]int),
	}
	dispatcher.onSlotAcquired = c.trackActiveSlot
	dispatcher.onSlotReleased = c.untrackActiveSlot
	return c
}

func (c *Consumer) Start(ctx context.Context) error {
	workerCount := c.config.WorkerPoolSize
	if workerCount == 0 {
		workerCount = 10
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":            c.config.RabbitMQWorkflowQueue,
		"workflow_workers": workerCount,
	}).Info("Starting RabbitMQ consumer")

	// Use ConsumeWithReconnect for both priority and standard workflow queues
	messages := c.rabbitMQ.ConsumeWithReconnect(context.Background())
	priorityMessages := c.rabbitMQ.ConsumeWithReconnectQueue(context.Background(), c.config.RabbitMQWorkflowQueue+".priority")

	// Start priority wise dispatching in a separate goroutine
	c.dispatcher.Start(context.Background())

	// Start workflow workers
	for i := range workerCount {
		c.workerWG.Add(1)
		go func(id int) {
			defer c.workerWG.Done()
			c.workflowWorker(context.Background(), id)
		}(i + 1)
	}
	// Start message dispatcher
	go c.dispatchMessagesWithPriority(context.Background(), messages, priorityMessages)

	// Keep held jobs marked alive and fail jobs a stopped pod lost
	go c.heartbeatHeldJobs(context.Background())
	go c.sweepLostJobs(context.Background())

	c.logger.Info(ctx, "RabbitMQ consumer started successfully")
	return nil
}

func (c *Consumer) Stop(ctx context.Context) error {
	c.logger.Info(ctx, "Stopping RabbitMQ consumer")
	close(c.stopChan)
	c.dispatcher.Stop()
	close(c.workQueue)
	c.workerWG.Wait()
	c.nackPendingDeliveries()
	if c.rabbitMQ != nil {
		return c.rabbitMQ.Close()
	}
	return nil
}

// dispatchMessagesWithPriority drains priorityMessages ahead of standard messages.
func (c *Consumer) dispatchMessagesWithPriority(ctx context.Context, messages <-chan amqp091.Delivery, priorityMessages <-chan amqp091.Delivery) {
	c.logger.Info(ctx, "Message dispatcher started")

	for {
		var msg amqp091.Delivery
		var ok bool

		// Backpressure: leave deliveries in RabbitMQ (bounded by prefetch) while this pod
		// already holds a full queue, so a backlog cannot drain into pod memory.
		if c.waitForCapacity(ctx) {
			return
		}

		// Always prefer ready priority deliveries first before blocking on either channel.
		select {
		case msg, ok = <-priorityMessages:
			if !ok {
				priorityMessages = nil
				continue
			}
		default:
			select {
			case <-c.stopChan:
				c.logger.Info(ctx, "Message dispatcher stopping due to stop signal")
				return
			case <-ctx.Done():
				c.logger.Info(ctx, "Message dispatcher stopping due to context cancellation")
				return
			case msg, ok = <-priorityMessages:
				if !ok {
					priorityMessages = nil
					continue
				}
			case msg, ok = <-messages:
				if !ok {
					c.logger.Info(ctx, "Messages channel closed, dispatcher exiting")
					return
				}
			}
		}

		if c.handleDelivery(ctx, msg) {
			return
		}
	}
}

// waitForCapacity blocks while the dispatcher holds maxPending messages or more.
// It returns true when the consumer is stopping.
func (c *Consumer) waitForCapacity(ctx context.Context) bool {
	if c.maxPending <= 0 {
		return false
	}
	for c.dispatcher.Pending() >= c.maxPending {
		select {
		case <-c.stopChan:
			return true
		case <-ctx.Done():
			return true
		case <-time.After(dispatchInterval):
		}
	}
	return false
}

func (c *Consumer) handleDelivery(ctx context.Context, msg amqp091.Delivery) bool {
	c.logger.WithFields(ctx, map[string]interface{}{
		"message_id": msg.MessageId,
	}).Debug("Received message from RabbitMQ")

	// Add message context
	msgCtx := clients.WithValue(ctx, clients.RequestIDKey, msg.MessageId)
	if msg.CorrelationId != "" {
		msgCtx = clients.WithValue(msgCtx, clients.CorrelationIDKey, msg.CorrelationId)
	}

	// Validate schema and parse
	validatedMsg, err := c.validateAndParse(msgCtx, msg)
	if err != nil {
		c.logger.WithError(msgCtx, err).Error("Message validation failed")
		_ = msg.Nack(false, false)
		return false
	}

	c.logger.WithFields(msgCtx, map[string]interface{}{
		"table_instance_id": validatedMsg.EventPayload.TableInstanceID,
		"event_type":        validatedMsg.EventPayload.EventType,
	}).Debug("Message validated successfully, routing to appropriate worker pool")

	// Gate the delivery on the stop signal: if shutdown has begun, NACK+requeue
	// so the message is not lost to the in-memory dispatcher queue that is
	// no longer being drained. Otherwise defer Ack(false) until ExecuteWorkflow
	// reaches a terminal state.
	select {
	case <-c.stopChan:
		_ = msg.Nack(false, true)
		c.logger.Debug(msgCtx, "Message NACKed and requeued: consumer is stopping")
		return true
	default:
		c.holdJob(validatedMsg.EventPayload.JobId)
		if c.limiter != nil && c.limiter.redis != nil && validatedMsg.EventPayload.JobId != "" {
			_ = c.limiter.redis.Set(msgCtx, "workflow:job:"+validatedMsg.EventPayload.JobId+":payload", string(msg.Body), 24*time.Hour)
		}
		c.storeDelivery(validatedMsg, msg)
		c.dispatcher.Enqueue(validatedMsg)
		c.logger.Debug(msgCtx, "Message enqueued to fair dispatcher (Ack deferred)")
	}
	return false
}

// storeDelivery holds the un-acked AMQP delivery until ExecuteWorkflow finishes.
// Note: RabbitMQ 3.13 enforces consumer_timeout (default 30 minutes) for un-acked deliveries;
// production brokers serving long-running workflows (>30m) must raise or disable consumer_timeout
// in rabbitmq.conf so active jobs are not redelivered mid-execution.
func (c *Consumer) storeDelivery(msg *entities.WorkflowMessage, d amqp091.Delivery) {
	if msg != nil {
		c.deliveries.Store(msg, d)
	}
}

func (c *Consumer) ackDelivery(msg *entities.WorkflowMessage) {
	if msg == nil {
		return
	}
	if val, ok := c.deliveries.LoadAndDelete(msg); ok {
		if d, ok := val.(amqp091.Delivery); ok {
			_ = d.Ack(false)
		}
	}
}

func (c *Consumer) nackDelivery(msg *entities.WorkflowMessage) {
	if msg == nil {
		return
	}
	if val, ok := c.deliveries.LoadAndDelete(msg); ok {
		if d, ok := val.(amqp091.Delivery); ok {
			_ = d.Nack(false, true)
		}
	}
}

func (c *Consumer) nackPendingDeliveries() {
	c.deliveries.Range(func(key, _ any) bool {
		if msg, ok := key.(*entities.WorkflowMessage); ok {
			c.nackDelivery(msg)
		}
		return true
	})
}

// workflowWorker: receive from workflow channel → execute workflow
func (c *Consumer) workflowWorker(ctx context.Context, workerID int) {
	for {
		select {
		case <-c.stopChan:
			return
		case validatedMsg, ok := <-c.workQueue:
			if !ok {
				return
			}

			select {
			case <-c.stopChan:
				c.nackDelivery(validatedMsg)
				if validatedMsg.EventPayload != nil && !c.isJobRunningLocally(validatedMsg.EventPayload.JobId) {
					c.releaseJob(validatedMsg.EventPayload.JobId)
					c.limiter.ReleaseJob(ctx, validatedMsg.EventPayload.WorkspaceID, validatedMsg.EventPayload.JobId)
					c.dispatcher.NotifySlotAvailable()
				}
				return
			default:
			}

			// Start a trace span for this message processing
			messageID := ""
			if validatedMsg.EventPayload != nil {
				messageID = validatedMsg.EventPayload.JobId
			}

			spanCtx, span := c.tracingMW.StartConsumerSpan(ctx, c.config.RabbitMQWorkflowQueue, messageID)

			// Create a fresh context for each workflow execution
			// This ensures no deadlines from parent context affect the workflow
			spanCtx = clients.WithValue(spanCtx, "worker_id", fmt.Sprintf("worker-%d", workerID))
			// Bound the total time this message may spend waiting on provider rate limits.
			spanCtx = ratelimit.WithWaitBudget(spanCtx, time.Duration(c.config.RateLimitMaxWaitPerJobSec)*time.Second)

			// Add workflow identifiers to context for logging and tracing
			if validatedMsg.EventPayload != nil {
				spanCtx = clients.WithValue(spanCtx, "table_instance_id", validatedMsg.EventPayload.TableInstanceID)
				spanCtx = clients.WithValue(spanCtx, "job_id", validatedMsg.EventPayload.JobId)
				spanCtx = clients.WithValue(spanCtx, "user_id", validatedMsg.EventPayload.UserID)

				// Add span attributes
				c.tracingClient.SetSpanAttribute(span, "workflow.table_instance_id", validatedMsg.EventPayload.TableInstanceID)
				c.tracingClient.SetSpanAttribute(span, "workflow.job_id", validatedMsg.EventPayload.JobId)
				c.tracingClient.SetSpanAttribute(span, "workflow.user_id", validatedMsg.EventPayload.UserID)
				c.tracingClient.SetSpanAttribute(span, "workflow.event_type", validatedMsg.EventPayload.EventType)
			}

			c.logger.WithFields(spanCtx, map[string]interface{}{
				"table_instance_id": validatedMsg.EventPayload.TableInstanceID,
			}).Debug("Workflow worker received message, starting workflow execution")

			jobID := ""
			if validatedMsg.EventPayload != nil {
				jobID = validatedMsg.EventPayload.JobId
			}
			c.acquireRunningJob(jobID)

			// Execute workflow with independent context
			err := c.workflowExecutor.ExecuteWorkflow(spanCtx, validatedMsg)
			stillRunningLocally := c.releaseRunningJob(jobID)

			if err != nil {
				switch {
				case errors.Is(err, entities.ErrJobAlreadyClaimed):
					c.logger.WithError(spanCtx, err).Warn("Duplicate workflow delivery skipped; acking without releasing active Redis slot")
				case errors.Is(err, entities.ErrJobAlreadyEnded):
					c.logger.WithError(spanCtx, err).Info("Late workflow delivery skipped; job already ended")
				case errors.Is(err, ratelimit.ErrScheduledRetry):
					c.logger.WithError(spanCtx, err).Info("Workflow parked for non-blocking drip_resume; freeing worker slot")
				default:
					// The error can end in a provider's reply: keep keys out of the log and the trace.
					safeErr := errors.New(redact.Error(err.Error(), 500))
					c.logger.WithError(spanCtx, safeErr).Error("Failed to execute workflow")
					c.tracingClient.SetSpanError(span, safeErr)
					c.tracingClient.SetSpanAttribute(span, "error", true)
				}
			} else {
				c.logger.Debug(spanCtx, "Workflow execution completed successfully")
			}

			// Release the workspace concurrency slot and wake the dispatcher
			// so it can immediately schedule the next job for this workspace.
			switch {
			case errors.Is(err, entities.ErrJobNotStarted):
				select {
				case <-c.stopChan:
					c.nackDelivery(validatedMsg)
				default:
					c.retryJobLater(validatedMsg)
				}
				if validatedMsg.EventPayload != nil {
					c.untrackActiveSlot(jobID)
					c.limiter.ReleaseJob(spanCtx, validatedMsg.EventPayload.WorkspaceID, jobID)
					c.dispatcher.NotifySlotAvailable()
				}
			case errors.Is(err, entities.ErrJobAlreadyClaimed):
				// Duplicate delivery of a job that is currently running: always Ack.
				// If this pod is not running the job, clear only its local heldJobs and
				// heldWorkspaces entries — never release the Redis ZSET slot owned by the
				// running pod. If this pod is running it, preserve local state too.
				c.ackDelivery(validatedMsg)
				if !stillRunningLocally && validatedMsg.EventPayload != nil {
					c.releaseJob(jobID)
					c.untrackActiveSlot(jobID)
				}
			case errors.Is(err, entities.ErrJobAlreadyEnded):
				c.completeDeliveryAndRelease(spanCtx, validatedMsg)
			default:
				c.completeDeliveryAndRelease(spanCtx, validatedMsg)
			}

			// End the span
			c.tracingClient.EndSpan(span)
		}
	}
}

func (c *Consumer) completeDeliveryAndRelease(ctx context.Context, msg *entities.WorkflowMessage) {
	c.ackDelivery(msg)
	if msg != nil && msg.EventPayload != nil {
		c.releaseJob(msg.EventPayload.JobId)
		c.untrackActiveSlot(msg.EventPayload.JobId)
		c.limiter.ReleaseJob(ctx, msg.EventPayload.WorkspaceID, msg.EventPayload.JobId)
		c.dispatcher.NotifySlotAvailable()
	}
}
