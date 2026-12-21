package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// SchedulerService handles scheduled job task management
type SchedulerService struct {
	client            *Client
	periodicScheduler *PeriodicScheduler
	repo              data.RepositoryManager
	logger            *clients.Logger
	config            *entities.Config
}

// NewSchedulerService creates a new scheduler service
func NewSchedulerService(
	config *entities.Config,
	repo data.RepositoryManager,
	logger *clients.Logger,
) (*SchedulerService, error) {
	client, err := NewClient(config, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create asynq client: %w", err)
	}

	periodicScheduler, err := NewPeriodicScheduler(config, repo, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create periodic scheduler: %w", err)
	}

	return &SchedulerService{
		client:            client,
		periodicScheduler: periodicScheduler,
		repo:              repo,
		logger:            logger,
		config:            config,
	}, nil
}

// Close closes the scheduler service
func (s *SchedulerService) Close() error {
	return s.client.Close()
}

// GetPeriodicScheduler returns the periodic scheduler for startup
func (s *SchedulerService) GetPeriodicScheduler() *PeriodicScheduler {
	return s.periodicScheduler
}

// ScheduleJob schedules a job based on its mode (once or interval)
func (s *SchedulerService) ScheduleJob(ctx context.Context, job *models.ScheduledJob, organizationID string) error {
	payload := newScheduledJobPayload(job, organizationID)

	switch job.Mode {
	case models.ScheduledJobModeOnce:
		return s.scheduleOnceJob(ctx, job, payload)
	case models.ScheduledJobModeInterval:
		return s.scheduleIntervalJob(ctx, job, payload, organizationID)
	default:
		return fmt.Errorf("unsupported job mode: %s", job.Mode)
	}
}

// scheduleOnceJob schedules a one-time job
func (s *SchedulerService) scheduleOnceJob(ctx context.Context, job *models.ScheduledJob, payload *ScheduledJobPayload) error {
	if job.ScheduledAt == nil {
		return fmt.Errorf("scheduledAt is required for once mode")
	}

	// Frontend sends time in UTC, use it directly
	processAt := *job.ScheduledAt

	// Enqueue the task
	info, err := s.client.EnqueueScheduledJob(ctx, payload, processAt)
	if err != nil {
		return fmt.Errorf("failed to enqueue one-time job: %w", err)
	}

	// Update job with next execution time (in UTC)
	updates := map[string]interface{}{
		"nextExecutionAt": processAt,
	}

	if err := s.repo.UpdateScheduledJob(ctx, job.ID, updates); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update scheduled job with next execution time")
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"scheduled_job_id": job.ID,
		"task_id":          info.ID,
		"scheduled_at":     job.ScheduledAt,
		"process_at_utc":   processAt,
	}).Info("One-time job scheduled")

	return nil
}

// scheduleIntervalJob schedules a periodic cron job
func (s *SchedulerService) scheduleIntervalJob(ctx context.Context, job *models.ScheduledJob, payload *ScheduledJobPayload, organizationID string) error {
	if job.CronExpression == nil || *job.CronExpression == "" {
		return fmt.Errorf("cronExpression is required for interval mode")
	}

	// Register with periodic scheduler
	entryID, err := s.periodicScheduler.RegisterJob(job, organizationID)
	if err != nil {
		return fmt.Errorf("failed to register periodic job: %w", err)
	}

	// Calculate next execution time (frontend sends cron in UTC)
	nextExecution, err := CalculateNextExecution(*job.CronExpression, "UTC", firstRunFrom(job, time.Now()))
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to calculate next execution time for scheduled job")
		return fmt.Errorf("failed to calculate next execution time: %w", err)
	}

	// Update job with next execution time and provider info
	provider := "asynq"
	updates := map[string]interface{}{
		"nextExecutionAt": nextExecution,
		"provider":        provider,
		"providerId":      entryID,
	}

	if err := s.repo.UpdateScheduledJob(ctx, job.ID, updates); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update scheduled job with next execution time")
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"scheduled_job_id": job.ID,
		"entry_id":         entryID,
		"cron_expression":  *job.CronExpression,
		"next_execution":   nextExecution,
	}).Info("Periodic job scheduled")

	return nil
}

// CancelJob cancels a scheduled job
func (s *SchedulerService) CancelJob(ctx context.Context, job *models.ScheduledJob) error {
	switch job.Mode {
	case models.ScheduledJobModeOnce:
		if err := s.client.CancelScheduledJob(ctx, job.ID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to cancel one-time job task")
		}
	case models.ScheduledJobModeInterval:
		if job.ProviderID == nil || *job.ProviderID == "" {
			s.logger.WithFields(ctx, map[string]interface{}{
				"scheduled_job_id": job.ID,
			}).Warn("No provider ID found for periodic job")
			return nil
		}
		if err := s.periodicScheduler.UnregisterJob(*job.ProviderID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to unregister periodic job")
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"scheduled_job_id": job.ID,
		"mode":             job.Mode,
	}).Info("Scheduled job cancelled")

	return nil
}

// ScheduleInviteReminders enqueues a 48h reminder and a 5-day final reminder for an invite.
// Both tasks are no-ops if the invite has already been accepted or deleted when they fire.
func (s *SchedulerService) ScheduleInviteReminders(ctx context.Context, inviteID, workspaceID string) error {
	reminder48h := &InviteReminderPayload{
		InviteID:    inviteID,
		WorkspaceID: workspaceID,
		IsFinal:     false,
	}
	reminderFinal := &InviteReminderPayload{
		InviteID:    inviteID,
		WorkspaceID: workspaceID,
		IsFinal:     true,
	}

	now := time.Now()

	if _, err := s.client.EnqueueInviteReminder(ctx, reminder48h, now.Add(48*time.Hour)); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"invite_id": inviteID,
		}).Warn("Failed to schedule 48h invite reminder")
		// Non-fatal — don't block invite creation
	}

	if _, err := s.client.EnqueueInviteReminder(ctx, reminderFinal, now.Add(5*24*time.Hour)); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"invite_id": inviteID,
		}).Warn("Failed to schedule 5-day invite reminder")
		// Non-fatal — don't block invite creation
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"invite_id":    inviteID,
		"workspace_id": workspaceID,
		"reminder_48h": now.Add(48 * time.Hour),
		"reminder_5d":  now.Add(5 * 24 * time.Hour),
	}).Info("Invite reminders scheduled")

	return nil
}

// RescheduleJob cancels existing schedule and creates new one
func (s *SchedulerService) RescheduleJob(ctx context.Context, job *models.ScheduledJob, organizationID string) error {
	// Cancel existing schedule
	if err := s.CancelJob(ctx, job); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to cancel existing job during reschedule")
	}

	// Create new schedule
	return s.ScheduleJob(ctx, job, organizationID)
}

// PauseJob pauses a scheduled job (cancels pending tasks)
func (s *SchedulerService) PauseJob(ctx context.Context, job *models.ScheduledJob) error {
	return s.CancelJob(ctx, job)
}

// ResumeJob resumes a paused scheduled job
func (s *SchedulerService) ResumeJob(ctx context.Context, job *models.ScheduledJob, organizationID string) error {
	return s.ScheduleJob(ctx, job, organizationID)
}
