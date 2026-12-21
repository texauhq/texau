package requests

import (
	"errors"
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// cronParser is a reusable cron parser (supports standard 5-field cron expressions)
var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// ScheduledJobURI represents the URL parameters for scheduled job routes
type ScheduledJobURI struct {
	WorkspaceID    string `uri:"workspaceId" binding:"required,uuid"`
	ScheduledJobID string `uri:"scheduledJobId" binding:"required,uuid"`
}

// CreateScheduledJobRequest represents the request to create a scheduled job
type CreateScheduledJobRequest struct {
	Name                   string                  `json:"name" binding:"required,max=255"`
	TableInstanceID        string                  `json:"tableInstanceId" binding:"required,uuid"`
	Mode                   models.ScheduledJobMode `json:"mode" binding:"required,oneof=once interval"`
	Filter                 map[string]interface{}  `json:"filter,omitempty"`
	CronExpression         *string                 `json:"cronExpression,omitempty" binding:"omitempty,max=100"`
	UserTimezone           *string                 `json:"userTimezone,omitempty" binding:"omitempty,max=50"`
	StartDate              *time.Time              `json:"startDate,omitempty"`
	EndDate                *time.Time              `json:"endDate,omitempty"`
	RetryAttempt           *int                    `json:"retryAttempt,omitempty" binding:"omitempty,min=0,max=5"`
	ScheduledAt            *time.Time              `json:"scheduledAt,omitempty"`
	Priority               *int                    `json:"priority,omitempty" binding:"omitempty,min=1,max=10"`
	EstimatedCreditsPerRun *int                    `json:"estimatedCreditsPerRun,omitempty"`
}

// Validate validates mode-specific required fields and cross-field constraints
func (r *CreateScheduledJobRequest) Validate() error {
	if err := validateTimezone(r.UserTimezone); err != nil {
		return err
	}

	switch r.Mode {
	case models.ScheduledJobModeOnce:
		if r.ScheduledAt == nil {
			return errors.New("scheduledAt is required for 'once' mode")
		}
		if r.ScheduledAt.Before(time.Now()) {
			return errors.New("scheduledAt must be in the future")
		}
	case models.ScheduledJobModeInterval:
		if r.CronExpression == nil || *r.CronExpression == "" {
			return errors.New("cronExpression is required for 'interval' mode")
		}
		if _, err := cronParser.Parse(*r.CronExpression); err != nil {
			return fmt.Errorf("invalid cron expression: %w", err)
		}
	}

	// Validate date range
	if r.StartDate != nil && r.EndDate != nil && r.EndDate.Before(*r.StartDate) {
		return errors.New("endDate must be after startDate")
	}

	return nil
}

// UpdateScheduledJobRequest represents the request to update a scheduled job
type UpdateScheduledJobRequest struct {
	Name                   *string                    `json:"name,omitempty" binding:"omitempty,max=255"`
	Mode                   *models.ScheduledJobMode   `json:"mode,omitempty" binding:"omitempty,oneof=once interval"`
	Filter                 map[string]interface{}     `json:"filter,omitempty"`
	CronExpression         *string                    `json:"cronExpression,omitempty" binding:"omitempty,max=100"`
	UserTimezone           *string                    `json:"userTimezone,omitempty" binding:"omitempty,max=50"`
	StartDate              *time.Time                 `json:"startDate,omitempty"`
	EndDate                *time.Time                 `json:"endDate,omitempty"`
	ClearEndDate           bool                       `json:"clearEndDate,omitempty"` // removes the end date so the schedule runs indefinitely
	RetryAttempt           *int                       `json:"retryAttempt,omitempty" binding:"omitempty,min=0,max=5"`
	Status                 *models.ScheduledJobStatus `json:"status,omitempty" binding:"omitempty,oneof=active paused failed"`
	ScheduledAt            *time.Time                 `json:"scheduledAt,omitempty"`
	Priority               *int                       `json:"priority,omitempty" binding:"omitempty,min=1,max=10"`
	EstimatedCreditsPerRun *int                       `json:"estimatedCreditsPerRun,omitempty"`
}

// validateTimezone accepts an IANA zone name ("Asia/Kolkata") or empty.
func validateTimezone(tz *string) error {
	if tz == nil || *tz == "" {
		return nil
	}
	if *tz == "Local" {
		return errors.New("invalid userTimezone: use an IANA zone name")
	}
	if _, err := time.LoadLocation(*tz); err != nil {
		return fmt.Errorf("invalid userTimezone: %w", err)
	}
	return nil
}

// Validate validates update request fields
func (r *UpdateScheduledJobRequest) Validate(existingJob *models.ScheduledJob) error {
	if err := validateTimezone(r.UserTimezone); err != nil {
		return err
	}

	// Determine the effective mode after update
	effectiveMode := existingJob.Mode
	if r.Mode != nil {
		effectiveMode = *r.Mode
	}

	// Validate cron expression if provided or if switching to interval mode
	if effectiveMode == models.ScheduledJobModeInterval {
		// Get the effective cron expression
		var cronExpr string
		if r.CronExpression != nil {
			cronExpr = *r.CronExpression
		} else if existingJob.CronExpression != nil {
			cronExpr = *existingJob.CronExpression
		}

		if cronExpr == "" {
			return errors.New("cronExpression is required for 'interval' mode")
		}

		if _, err := cronParser.Parse(cronExpr); err != nil {
			return fmt.Errorf("invalid cron expression: %w", err)
		}
	}

	// Validate scheduledAt if switching to once mode
	if effectiveMode == models.ScheduledJobModeOnce {
		var scheduledAt *time.Time
		if r.ScheduledAt != nil {
			scheduledAt = r.ScheduledAt
		} else if existingJob.ScheduledAt != nil {
			scheduledAt = existingJob.ScheduledAt
		}

		if scheduledAt == nil {
			return errors.New("scheduledAt is required for 'once' mode")
		}

		// Only validate future time if a new scheduledAt is being set
		if r.ScheduledAt != nil && r.ScheduledAt.Before(time.Now()) {
			return errors.New("scheduledAt must be in the future")
		}

		// Resuming a one-time schedule whose time has passed would run it immediately.
		resuming := r.Status != nil && *r.Status == models.ScheduledJobStatusActive &&
			existingJob.Status != models.ScheduledJobStatusActive
		if resuming && r.ScheduledAt == nil && scheduledAt.Before(time.Now()) {
			return errors.New("scheduledAt has passed: pick a new time to resume this one-time schedule")
		}
	}

	// Validate date range if both are being updated
	startDate := existingJob.StartDate
	endDate := existingJob.EndDate
	if r.StartDate != nil {
		startDate = r.StartDate
	}
	if r.EndDate != nil {
		endDate = r.EndDate
	}
	if r.ClearEndDate {
		if r.EndDate != nil {
			return errors.New("endDate and clearEndDate cannot both be set")
		}
		endDate = nil
	}
	if startDate != nil && endDate != nil && endDate.Before(*startDate) {
		return errors.New("endDate must be after startDate")
	}

	return nil
}

// ListScheduledJobsQuery represents the query parameters for listing scheduled jobs
type ListScheduledJobsQuery struct {
	Page            int                       `form:"page" binding:"omitempty,min=1"`
	Limit           int                       `form:"limit" binding:"omitempty,min=1,max=100"`
	TableInstanceID string                    `form:"tableInstanceId" binding:"omitempty,uuid"`
	Status          models.ScheduledJobStatus `form:"status" binding:"omitempty,oneof=active paused failed"`
	Mode            models.ScheduledJobMode   `form:"mode" binding:"omitempty,oneof=once interval"`
}

// SetDefaults sets default values for the query
func (q *ListScheduledJobsQuery) SetDefaults() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 || q.Limit > 100 {
		q.Limit = 20
	}
}

// ScheduledJobHistoryQuery represents the query parameters for scheduled job history
type ScheduledJobHistoryQuery struct {
	Page  int `form:"page" binding:"omitempty,min=1"`
	Limit int `form:"limit" binding:"omitempty,min=1,max=100"`
}

// SetDefaults sets default values for the query
func (q *ScheduledJobHistoryQuery) SetDefaults() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 || q.Limit > 100 {
		q.Limit = 20
	}
}
