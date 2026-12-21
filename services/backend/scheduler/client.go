package scheduler

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// Client wraps Asynq client for enqueueing scheduled job tasks
type Client struct {
	client    *asynq.Client
	inspector *asynq.Inspector
	logger    *clients.Logger
}

// NewClient creates a new Asynq client
func NewClient(config *entities.Config, logger *clients.Logger) (*Client, error) {
	redisOpt := asynq.RedisClientOpt{
		Addr:     fmt.Sprintf("%s:%s", config.RedisHost, config.RedisPort),
		Password: config.RedisPassword,
		DB:       config.RedisDB,
	}

	// TLS to Redis only when REDIS_TLS_ENABLED=true (e.g. ElastiCache)
	if config.RedisTLSEnabled {
		redisOpt.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			// AWS ElastiCache uses AWS-managed certificates
			// No custom certificates needed - system CA bundle is used
		}
		logger.Info(context.Background(), "TLS enabled for Asynq Redis connection")
	}

	client := asynq.NewClient(redisOpt)
	inspector := asynq.NewInspector(redisOpt)

	logger.Info(context.Background(), "Asynq client initialized",
		"env", config.AppEnv,
		"tls", config.RedisTLSEnabled,
	)

	return &Client{
		client:    client,
		inspector: inspector,
		logger:    logger,
	}, nil
}

// Close closes the Asynq client connection
func (c *Client) Close() error {
	return c.client.Close()
}

// EnqueueScheduledJob enqueues a one-time scheduled job to run at a specific time
func (c *Client) EnqueueScheduledJob(ctx context.Context, payload *ScheduledJobPayload, processAt time.Time) (*asynq.TaskInfo, error) {
	task, err := NewScheduledJobTask(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to create task: %w", err)
	}

	// Schedule task to run at specific time
	info, err := c.client.EnqueueContext(ctx, task,
		asynq.ProcessAt(processAt),
		asynq.TaskID(fmt.Sprintf("scheduled_job:%s", payload.ScheduledJobID)),
		asynq.Unique(24*time.Hour), // Prevent duplicate tasks within 24 hours
	)
	if err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"scheduled_job_id": payload.ScheduledJobID,
			"process_at":       processAt,
		}).Error("Failed to enqueue scheduled job")
		return nil, fmt.Errorf("failed to enqueue task: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"scheduled_job_id": payload.ScheduledJobID,
		"task_id":          info.ID,
		"process_at":       processAt,
		"queue":            info.Queue,
	}).Info("Scheduled job enqueued")

	return info, nil
}

// EnqueueInviteReminder schedules a delayed invite reminder email task
func (c *Client) EnqueueInviteReminder(ctx context.Context, payload *InviteReminderPayload, processAt time.Time) (*asynq.TaskInfo, error) {
	task, err := NewInviteReminderTask(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to create invite reminder task: %w", err)
	}

	reminderType := "48h"
	if payload.IsFinal {
		reminderType = "5d"
	}

	info, err := c.client.EnqueueContext(ctx, task,
		asynq.ProcessAt(processAt),
		asynq.TaskID(fmt.Sprintf("invite_reminder:%s:%s", payload.InviteID, reminderType)),
		asynq.Unique(7*24*time.Hour),
	)
	if err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"invite_id":     payload.InviteID,
			"reminder_type": reminderType,
			"process_at":    processAt,
		}).Error("Failed to enqueue invite reminder task")
		return nil, fmt.Errorf("failed to enqueue invite reminder task: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"invite_id":     payload.InviteID,
		"task_id":       info.ID,
		"reminder_type": reminderType,
		"process_at":    processAt,
	}).Info("Invite reminder task enqueued")

	return info, nil
}

// CancelScheduledJob cancels a pending scheduled job task
func (c *Client) CancelScheduledJob(ctx context.Context, scheduledJobID string) error {
	taskID := fmt.Sprintf("scheduled_job:%s", scheduledJobID)

	// Try to delete from scheduled queue
	if err := c.inspector.DeleteTask("scheduled", taskID); err != nil {
		// Task might be in different state, try other queues
		if err == asynq.ErrTaskNotFound {
			c.logger.WithFields(ctx, map[string]interface{}{
				"scheduled_job_id": scheduledJobID,
				"task_id":          taskID,
			}).Warn("Task not found in queue - may have already been processed")
			return nil
		}
		return fmt.Errorf("failed to cancel task: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"scheduled_job_id": scheduledJobID,
		"task_id":          taskID,
	}).Info("Scheduled job cancelled")

	return nil
}
