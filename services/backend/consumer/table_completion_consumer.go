package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TableCompletionConsumer listens on the "texau.events" exchange with routing
// key "table.completion". It is published by the workflow service when a job
// finishes (success, failure, or cancellation). The consumer decides whether to
// create an AuditLog — and therefore an in-app notification — based on the
// outcome and target type:
//
//   - table_ran: created only when target_type == "table" AND there were failures
//     (failed_rows > 0 or status == "failed"). Partial runs (row/column/cell)
//     are intentionally ignored.
//   - scheduled_job_failed: created additionally when the job was scheduled
//     (ScheduledJobID != nil) and the job failed (status == "failed").
type TableCompletionConsumer struct {
	rabbitMQ *clients.RabbitMQClient
	repo     data.RepositoryManager
	logger   *clients.Logger
	stopChan chan struct{}
	channel  *amqp.Channel
}

// NewTableCompletionConsumer creates a new table completion consumer.
func NewTableCompletionConsumer(
	rabbitMQ *clients.RabbitMQClient,
	repo data.RepositoryManager,
	logger *clients.Logger,
) *TableCompletionConsumer {
	return &TableCompletionConsumer{
		rabbitMQ: rabbitMQ,
		repo:     repo,
		logger:   logger,
		stopChan: make(chan struct{}),
	}
}

func (c *TableCompletionConsumer) setupConsumerChannel(ctx context.Context) (<-chan amqp.Delivery, error) {
	ch, err := c.rabbitMQ.OpenChannel()
	if err != nil {
		return nil, err
	}

	if err = ch.ExchangeDeclare(events.ExchangeTexauEvents, "topic", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare exchange: %w", err)
	}

	if _, err = ch.QueueDeclare(
		events.QueueTableCompletion,
		true, false, false, false,
		amqp.Table{"x-dead-letter-exchange": events.ExchangeDLX},
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare queue: %w", err)
	}

	if err = ch.QueueBind(
		events.QueueTableCompletion,
		events.RoutingTableCompletion,
		events.ExchangeTexauEvents,
		false, nil,
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to bind queue: %w", err)
	}

	if err = ch.Qos(5, 0, false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to set QoS: %w", err)
	}

	msgs, err := ch.Consume(events.QueueTableCompletion, "", false, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to register consumer: %w", err)
	}

	if c.channel != nil {
		_ = c.channel.Close()
	}
	c.channel = ch
	return msgs, nil
}

// Start begins consuming from the table completion queue.
func (c *TableCompletionConsumer) Start(ctx context.Context) error {
	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":       events.QueueTableCompletion,
		"routing_key": events.RoutingTableCompletion,
		"exchange":    events.ExchangeTexauEvents,
	}).Info("Starting table completion consumer")

	msgs, err := c.setupConsumerChannel(ctx)
	if err != nil {
		return err
	}

	c.logger.Info(ctx, "Table completion consumer started")
	go c.processMessages(context.Background(), msgs)
	return nil
}

func (c *TableCompletionConsumer) processMessages(ctx context.Context, initialMsgs <-chan amqp.Delivery) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("Table completion consumer recovered from panic")
		}
	}()

	currentMsgs := initialMsgs

	for {
		select {
		case <-c.stopChan:
			c.logger.Info(ctx, "Table completion consumer stopping")
			return
		case <-ctx.Done():
			return
		case msg, ok := <-currentMsgs:
			if !ok {
				c.logger.Warn(ctx, "Table completion consumer channel closed, reconnecting...")
				backoff := time.Second
				const maxBackoff = 30 * time.Second
			reconnectLoop:
				for {
					select {
					case <-c.stopChan:
						return
					default:
					}
					c.rabbitMQ.Reconnect(ctx)
					newMsgs, err := c.setupConsumerChannel(ctx)
					if err != nil {
						c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
							"backoff": backoff.String(),
						}).Warn("Table completion consumer reconnect failed, retrying...")
						select {
						case <-c.stopChan:
							return
						case <-time.After(backoff):
						}
						if backoff < maxBackoff {
							backoff *= 2
						}
						continue
					}
					c.logger.Info(ctx, "Table completion consumer reconnected successfully")
					currentMsgs = newMsgs
					break reconnectLoop
				}
				continue
			}
			if err := c.handleMessage(context.Background(), msg); err != nil {
				c.logger.WithError(ctx, err).Error("Failed to handle table completion message, sending to DLX")
				_ = msg.Nack(false, false)
			} else {
				_ = msg.Ack(false)
			}
		}
	}
}

func (c *TableCompletionConsumer) handleMessage(ctx context.Context, msg amqp.Delivery) (retErr error) {
	defer func() {
		if r := recover(); r != nil {
			retErr = fmt.Errorf("panic in table completion handler: %v", r)
		}
	}()

	var payload events.TableRunCompletionPayload
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"job_id":    payload.JobID,
		"table_id":  payload.TableInstanceID,
		"status":    payload.Status,
		"failed":    payload.FailedRows,
		"total":     payload.TotalRows,
		"scheduled": payload.ScheduledJobID != nil,
	}).Info("Received table completion event")

	// The queue is not an authority: bind every identifier in the event to the job row the
	// engine created, and take tenant fields from the database, never from the message.
	job, err := c.bindCompletionToJob(ctx, &payload)
	if err != nil {
		return err
	}

	// Cells the job never reached stay queued; reset them so the grid does not show them waiting forever.
	if err := c.repo.ReleaseQueuedCells(ctx, []string{payload.JobID}); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id": payload.JobID,
		}).Warn("Table completion consumer: failed to release queued cells")
	}

	// Partial runs (row/column/cell target types) must not create notifications.
	isFullTableRun := job.TargetType == models.JobTargetTypeTable

	hasFailed := payload.Status == "failed" || payload.FailedRows > 0

	// Audit rows carry the workspace from the event, so it must own the table.
	if (isFullTableRun && hasFailed) || (payload.ScheduledJobID != nil && payload.Status == "failed") {
		if _, err := c.repo.GetTableByID(ctx, payload.TableInstanceID, payload.WorkspaceID); err != nil {
			return fmt.Errorf("table completion event workspace %q does not own table %q: %w", payload.WorkspaceID, payload.TableInstanceID, err)
		}
	}

	// table_ran AuditLog: full-table runs with at least one failure.
	if isFullTableRun && hasFailed {
		if err := c.createTableRanAuditLog(ctx, payload); err != nil {
			c.logger.WithError(ctx, err).Error("Table completion consumer: failed to create table_ran audit log")
			// Non-fatal — continue to check for scheduled_job_failed.
		}
	}

	if payload.ScheduledJobID != nil {
		c.recordScheduledRunOutcome(ctx, payload)
	}

	// scheduled_job_failed AuditLog: any scheduled run that failed entirely.
	if payload.ScheduledJobID != nil && payload.Status == "failed" {
		if err := c.createScheduledJobFailedAuditLog(ctx, payload); err != nil {
			c.logger.WithError(ctx, err).Error("Table completion consumer: failed to create scheduled_job_failed audit log")
		}
	}

	return nil
}

// bindCompletionToJob loads the job named by the event and rejects the event unless its table,
// organization and scheduled job match the job row. On success the organization and user are
// overwritten with the job's values.
func (c *TableCompletionConsumer) bindCompletionToJob(ctx context.Context, p *events.TableRunCompletionPayload) (*models.JobQueue, error) {
	if p.JobID == "" {
		return nil, fmt.Errorf("table completion event has no job_id")
	}
	job, err := c.repo.GetJobByID(ctx, p.JobID)
	if err != nil || job == nil {
		return nil, fmt.Errorf("table completion event job %q not found: %v", p.JobID, err)
	}
	sameSched := (p.ScheduledJobID == nil && job.ScheduledJobID == nil) ||
		(p.ScheduledJobID != nil && job.ScheduledJobID != nil && *p.ScheduledJobID == *job.ScheduledJobID)
	if job.TableInstanceID != p.TableInstanceID || job.OrganizationID != p.OrganizationID || !sameSched {
		return nil, fmt.Errorf("table completion event does not match job %q (table, organization or scheduled job differ)", p.JobID)
	}
	if job.CreatedByUserID != nil {
		p.UserID = *job.CreatedByUserID
	}
	return job, nil
}

const runBatchPageSize = 500

// recordScheduledRunOutcome replaces the "running" status the scheduler set before it
// started the run with how the run ended, once every batch of that run is terminal.
// The run is every job row of the schedule created since lastExecutionAt (the worker
// writes it before RunTable creates any row), so the outcome does not depend on the
// order in which the worker's write and the completion events arrive.
// Non-fatal: failures are only logged.
func (c *TableCompletionConsumer) recordScheduledRunOutcome(ctx context.Context, p events.TableRunCompletionPayload) {
	fields := map[string]interface{}{"scheduled_job_id": *p.ScheduledJobID, "job_id": p.JobID}

	job, err := c.repo.GetScheduledJobByID(ctx, *p.ScheduledJobID)
	if err != nil || job == nil {
		c.logger.WithError(ctx, err).WithFields(fields).Warn("Table completion consumer: scheduled job not found")
		return
	}
	// Only a running run gets an outcome; a finished one (including a run that failed
	// to start) is never overwritten by a late event.
	if job.LastExecutionStatus == nil || *job.LastExecutionStatus != models.JobStatusRunning || job.LastExecutionAt == nil {
		return
	}

	var batches []models.JobQueue
	for page := 1; ; page++ {
		jobs, total, err := c.repo.GetJobQueueByScheduledJobID(ctx, job.ID, page, runBatchPageSize)
		if err != nil {
			c.logger.WithError(ctx, err).WithFields(fields).Warn("Table completion consumer: failed to load scheduled run batches")
			return
		}
		older := false
		for _, j := range jobs { // newest first
			if j.CreatedAt.Before(*job.LastExecutionAt) {
				older = true
				break
			}
			batches = append(batches, j)
		}
		if older || len(jobs) == 0 || page*runBatchPageSize >= total {
			break
		}
	}

	status, msg := scheduledRunOutcome(batches)
	if status == "" {
		return
	}
	updates := map[string]interface{}{"lastExecutionStatus": status}
	if status == models.JobStatusFailed {
		if r := []rune(msg); len(r) > 255 { // errorMsg is varchar(255)
			msg = string(r[:255])
		}
		updates["errorMsg"] = msg
	}
	// Conditional: a newer tick may have started since we read the schedule; its run must keep its own status.
	updated, err := c.repo.UpdateRunningScheduledJob(ctx, job.ID, *job.LastExecutionAt, updates)
	if err != nil {
		c.logger.WithError(ctx, err).WithFields(fields).Warn("Table completion consumer: failed to record scheduled run outcome")
		return
	}
	if !updated {
		c.logger.WithFields(ctx, fields).Info("Table completion consumer: schedule moved on to a newer run, outcome not recorded")
	}
}

// scheduledRunOutcome is "" while any batch is still queued or running (or there are
// none), else failed if any batch failed, cancelled if any was cancelled, else completed.
func scheduledRunOutcome(batches []models.JobQueue) (models.JobStatus, string) {
	if len(batches) == 0 {
		return "", ""
	}
	failedMsg, cancelled := "", false
	for _, b := range batches {
		switch models.JobStatus(b.Status) {
		case models.JobStatusFailed:
			if failedMsg == "" {
				failedMsg = "Scheduled run failed"
				if b.ErrorMessage != nil && *b.ErrorMessage != "" {
					failedMsg = *b.ErrorMessage
				}
			}
		case models.JobStatusCancelled:
			cancelled = true
		case models.JobStatusCompleted:
			if everyRowFailed(b.ResultSummary) && failedMsg == "" {
				failedMsg = "Scheduled run failed"
			}
		default:
			return "", ""
		}
	}
	switch {
	case failedMsg != "":
		return models.JobStatusFailed, failedMsg
	case cancelled:
		return models.JobStatusCancelled, ""
	}
	return models.JobStatusCompleted, ""
}

// everyRowFailed reads the workflow's result summary. The workflow stores a batch whose
// rows all failed as "completed" and reports it as failed only in its completion event.
func everyRowFailed(summary interface{}) bool {
	var raw []byte
	switch v := summary.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	case map[string]interface{}:
		raw, _ = json.Marshal(v)
	default:
		return false
	}
	var s struct {
		Completed int `json:"completed_rows"`
		Failed    int `json:"failed_rows"`
	}
	return json.Unmarshal(raw, &s) == nil && s.Completed == 0 && s.Failed > 0
}

func (c *TableCompletionConsumer) createTableRanAuditLog(ctx context.Context, p events.TableRunCompletionPayload) error {
	source := models.AuditSourceSystem
	details := map[string]interface{}{
		"TableName":  p.TableName,
		"TotalRows":  p.TotalRows,
		"FailedRows": p.FailedRows,
	}
	if p.ErrorMessage != "" {
		details["ErrorMessage"] = p.ErrorMessage
	}

	log := models.AuditLog{
		CreatedAt:         time.Now(),
		EventType:         models.EventTypeTableRan,
		WorkspaceID:       nonEmpty(p.WorkspaceID),
		OrganizationID:    nonEmpty(p.OrganizationID),
		InitiatedByUserID: nonEmpty(p.UserID),
		Details:           &details,
		Source:            &source,
		Status:            models.AuditStatusFailed,
	}

	return c.repo.CreateAuditLog(ctx, withAgentGrant(log, p.AgentGrantID))
}

func (c *TableCompletionConsumer) createScheduledJobFailedAuditLog(ctx context.Context, p events.TableRunCompletionPayload) error {
	source := models.AuditSourceScheduledJob
	details := map[string]interface{}{
		"TableName":  p.TableName,
		"TotalRows":  p.TotalRows,
		"FailedRows": p.FailedRows,
	}
	if p.ErrorMessage != "" {
		details["ErrorMessage"] = p.ErrorMessage
	}

	log := models.AuditLog{
		CreatedAt:         time.Now(),
		EventType:         models.EventTypeScheduledJobFailed,
		WorkspaceID:       nonEmpty(p.WorkspaceID),
		OrganizationID:    nonEmpty(p.OrganizationID),
		InitiatedByUserID: nonEmpty(p.UserID),
		Details:           &details,
		Source:            &source,
		Status:            models.AuditStatusFailed,
	}

	return c.repo.CreateAuditLog(ctx, withAgentGrant(log, p.AgentGrantID))
}

// withAgentGrant marks a completion audit row of a run a personal access token caused:
// details.agentGrantId, and source agent unless the row has a specific source (a schedule).
func withAgentGrant(log models.AuditLog, grantID string) models.AuditLog {
	if grantID == "" {
		return log
	}
	if log.Source == nil || *log.Source == models.AuditSourceSystem || *log.Source == models.AuditSourceUser {
		source := models.AuditSourceAgent
		log.Source = &source
	}
	details := map[string]interface{}{}
	if d, ok := log.Details.(*map[string]interface{}); ok && d != nil {
		for k, v := range *d {
			details[k] = v
		}
	}
	details["agentGrantId"] = grantID
	log.Details = &details
	return log
}

// nonEmpty converts a non-empty string to a *string; returns nil for "".
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Stop gracefully stops the consumer.
func (c *TableCompletionConsumer) Stop(ctx context.Context) error {
	close(c.stopChan)
	if c.channel != nil {
		if err := c.channel.Close(); err != nil {
			return fmt.Errorf("failed to close table completion consumer channel: %w", err)
		}
	}
	return nil
}
