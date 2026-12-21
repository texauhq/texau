package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

type scheduledJobCallerKey struct{}

type scheduledJobCaller struct {
	workspaceID string
	userID      string
	role        models.WorkspaceRole
}

// WithScheduledJobCaller carries the workspace identity authorized by the router
// to schedule methods whose existing signatures do not take a caller.
func WithScheduledJobCaller(ctx context.Context, workspaceID, userID string, role models.WorkspaceRole) context.Context {
	return context.WithValue(ctx, scheduledJobCallerKey{}, scheduledJobCaller{workspaceID: workspaceID, userID: userID, role: role})
}

func (s *service) requireScheduledTableRole(ctx context.Context, table *models.TableInstance, workspaceID, userID string, minRole models.WorkspaceRole) error {
	caller, fromRequest := ctx.Value(scheduledJobCallerKey{}).(scheduledJobCaller)
	if !fromRequest {
		if userID == "" {
			return backendErrors.NewForbiddenError("Workspace membership is required", nil)
		}
		if table != nil && table.WorkbookID != nil && *table.WorkbookID != "" {
			return s.requireWorkbookRoleIfRestricted(ctx, *table.WorkbookID, workspaceID, userID, minRole)
		}
		return nil
	}
	if table == nil || table.DeletedAt.Valid || table.WorkspaceID != workspaceID {
		return backendErrors.NewNotFoundError("scheduled table not found")
	}
	if caller.workspaceID != workspaceID || caller.userID == "" || (userID != "" && caller.userID != userID) {
		return backendErrors.NewForbiddenError("Workspace membership is required", nil)
	}
	role := caller.role
	if table.WorkbookID != nil && *table.WorkbookID != "" {
		var err error
		role, err = s.GetEffectiveWorkbookRole(ctx, *table.WorkbookID, workspaceID, caller.userID, role)
		if err != nil {
			return err
		}
	}
	if !models.HasWorkspaceRoleOrAbove(role, minRole) {
		return backendErrors.NewForbiddenError("You do not have permission to perform this action on this scheduled table", nil)
	}
	return nil
}

// requireScheduledJobAccess also lets workspace admins inspect or remove
// schedules left behind after their table was deleted.
func (s *service) requireScheduledJobAccess(ctx context.Context, job *models.ScheduledJob, workspaceID string, minRole models.WorkspaceRole) error {
	table := job.TableInstance
	if table == nil || (table.WorkspaceID == workspaceID && table.DeletedAt.Valid) {
		caller, fromRequest := ctx.Value(scheduledJobCallerKey{}).(scheduledJobCaller)
		if fromRequest && caller.workspaceID == workspaceID && caller.userID != "" &&
			models.HasWorkspaceRoleOrAbove(caller.role, models.WorkspaceRoleAdmin) {
			return nil
		}
	}
	return s.requireScheduledTableRole(ctx, table, workspaceID, "", minRole)
}

// CheckScheduledTableRunAccess revalidates the schedule creator against the table
// and its current workbook on each tick.
func CheckScheduledTableRunAccess(ctx context.Context, repo data.RepositoryManager, workspaceID, tableID, userID string, role models.WorkspaceRole) error {
	table, err := repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return err
	}
	s := service{repo: repo}
	return s.requireScheduledTableRole(WithScheduledJobCaller(ctx, workspaceID, userID, role), table, workspaceID, userID, models.WorkspaceRoleEditor)
}

// schedulingCronParser parses standard 5-field cron expressions for interval validation
var schedulingCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// getCronIntervalSeconds returns the MINIMUM interval in seconds between any two consecutive
// executions of the cron expression, scanning a 7-day window from now.
//
// Scanning is necessary for windowed expressions like "30/3 3-11 * * *" which fires
// every 3 minutes inside the window but has gaps of ~15 h between the last tick of one
// day and the first of the next.  Checking only the next two ticks would give a
// non-deterministic result depending on the time of day the API is called.
func getCronIntervalSeconds(cronExpr string) (int64, error) {
	schedule, err := schedulingCronParser.Parse(cronExpr)
	if err != nil {
		return 0, backendErrors.NewValidationError("invalid cron expression", nil)
	}

	// Scan up to 7 days to capture weekly patterns (e.g. weekday-only schedules)
	deadline := time.Now().Add(7 * 24 * time.Hour)
	minInterval := int64(7 * 24 * 3600) // sentinel: one week in seconds

	prev := schedule.Next(time.Now())
	for {
		next := schedule.Next(prev)
		if next.After(deadline) {
			break
		}
		diff := int64(next.Sub(prev).Seconds())
		if diff < minInterval {
			minInterval = diff
		}
		prev = next
	}

	return minInterval, nil
}

func rejectScheduledDatasourceRowScope(columnIDs []string, columns []models.TableColumn) error {
	for _, col := range columns {
		if col.ColumnType == "datasource" && slices.Contains(columnIDs, col.ID) {
			return backendErrors.NewValidationError("scheduled datasource columns do not support row filters or selected rows", nil)
		}
	}
	return nil
}

func (s *service) validateScheduledJobFilter(ctx context.Context, tableID string, filter map[string]any) error {
	advanced, err := utils.ParseAdvancedFilter(filter["advancedFilter"])
	if err != nil {
		return backendErrors.NewValidationError("invalid schedule filter: "+err.Error(), nil)
	}
	if filter["columnIds"] == nil {
		return nil
	}

	var scope struct {
		ColumnIDs []string `json:"columnIds"`
		RowIDs    []string `json:"rowIds"`
	}
	raw, err := json.Marshal(filter)
	if err != nil {
		return backendErrors.NewValidationError("invalid schedule filter: "+err.Error(), nil)
	}
	if err := json.Unmarshal(raw, &scope); err != nil {
		return backendErrors.NewValidationError("invalid schedule filter: "+err.Error(), nil)
	}
	hasAdvanced := advanced != nil && (len(advanced.Conditions) > 0 || len(advanced.Groups) > 0)
	if len(scope.ColumnIDs) == 0 || (!hasAdvanced && len(scope.RowIDs) == 0) {
		return nil
	}

	columns, err := s.repo.GetColumnsByIDs(ctx, scope.ColumnIDs, tableID)
	if err != nil {
		return backendErrors.NewInternalError("failed to validate schedule columns", err)
	}
	return rejectScheduledDatasourceRowScope(scope.ColumnIDs, columns)
}

// ==================== SCHEDULED JOB OPERATIONS ====================

// CreateScheduledJob creates a new scheduled job
func (s *service) CreateScheduledJob(ctx context.Context, workspaceID string, userID string, req *requests.CreateScheduledJobRequest) (*models.ScheduledJob, error) {
	// Verify workspace exists and user has access
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, backendErrors.NewNotFoundError("workspace not found")
	}

	// Verify table exists and belongs to the workspace
	table, err := s.repo.GetTableByID(ctx, req.TableInstanceID, workspaceID)
	if err != nil {
		return nil, backendErrors.NewNotFoundError("table not found or does not belong to this workspace")
	}

	if err := s.requireScheduledTableRole(ctx, table, workspaceID, userID, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	if err := s.validateScheduledJobFilter(ctx, table.ID, req.Filter); err != nil {
		return nil, err
	}

	// Reject scheduling for tables that have no runnable columns.
	// A table with only static columns has nothing to execute on schedule.
	runnableColumns, err := s.repo.GetAllTableColumns(ctx, req.TableInstanceID, workspaceID, &data.ColumnFilters{
		ColumnTypes: []string{"datasource", "processor", "derived", "out"},
		OnlyIDs:     true,
		Limit:       1,
	})
	if err != nil {
		return nil, backendErrors.NewInternalError("Failed to validate table columns", err)
	}
	if len(runnableColumns) == 0 {
		return nil, backendErrors.NewValidationError("cannot create scheduled job: table has only static columns", nil)
	}

	// Fetch entitlement once; used for both live table quota and interval checks below.
	entitlement, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return nil, backendErrors.NewInternalError("Unable to verify workspace plan", err)
	}

	// If the table is not yet active (not a live table), verify the workspace has
	// live table quota available before allowing the scheduled job.
	if !table.IsActive {
		activeTableCount, err := s.repo.GetWorkspaceActiveTableCount(ctx, workspaceID)
		if err != nil {
			return nil, backendErrors.NewInternalError("Failed to check live table quota", err)
		}
		if activeTableCount >= entitlement.TotalLiveTables {
			return nil, backendErrors.NewForbiddenError(fmt.Sprintf("you have reached your active table limit (%d/%d). Please upgrade your plan to use more live tables",
				activeTableCount, entitlement.TotalLiveTables), nil)
		}
	}

	// Check if scheduler name already exists in the workspace
	nameExists, err := s.repo.ScheduledJobExistsByNameAndWorkspace(ctx, req.Name, workspaceID)
	if err != nil {
		return nil, backendErrors.NewInternalError("Failed to check scheduler name uniqueness", err)
	}
	if nameExists {
		return nil, backendErrors.NewConflictError("a scheduler with this name already exists in the workspace", nil)
	}

	// Check if table already has an active or paused scheduled job
	existingJob, err := s.repo.GetActiveScheduledJobByTableID(ctx, req.TableInstanceID)
	if err != nil {
		return nil, backendErrors.NewInternalError("Failed to check existing scheduled jobs", err)
	}
	if existingJob != nil {
		return nil, backendErrors.NewConflictError("table already has an active scheduled job", nil)
	}

	// Enforce minimum scheduling interval for interval jobs.
	// Note: concurrent schedule quota is enforced via RequireQuota(QuotaSchedules) middleware on this route.
	if req.Mode == models.ScheduledJobModeInterval && req.CronExpression != nil {
		intervalSec, err := getCronIntervalSeconds(*req.CronExpression)
		if err != nil {
			return nil, err
		}

		if intervalSec < int64(entitlement.MinIntervalSeconds) {
			minMinutes := entitlement.MinIntervalSeconds / 60
			return nil, backendErrors.NewForbiddenError(fmt.Sprintf("scheduling interval too short: minimum allowed interval is %d minutes for your plan", minMinutes), nil)
		}
	}

	// Build scheduled job model
	job := &models.ScheduledJob{
		Name:            req.Name,
		WorkspaceID:     workspace.ID,
		TableInstanceID: req.TableInstanceID,
		CreatedByUserID: &userID,
		Mode:            req.Mode,
		Status:          models.ScheduledJobStatusActive,
		Priority:        5, // Default priority
	}

	// Set optional fields
	if req.Filter != nil {
		job.Filter = req.Filter
	}
	if req.CronExpression != nil {
		job.CronExpression = req.CronExpression
	}
	if req.UserTimezone != nil {
		job.UserTimezone = req.UserTimezone
	} else {
		defaultTz := "UTC"
		job.UserTimezone = &defaultTz
	}
	if req.StartDate != nil {
		job.StartDate = req.StartDate
	}
	if req.EndDate != nil {
		job.EndDate = req.EndDate
	}
	if req.RetryAttempt != nil {
		job.RetryAttempt = req.RetryAttempt
	}
	if req.ScheduledAt != nil {
		job.ScheduledAt = req.ScheduledAt
	}
	if req.Priority != nil {
		job.Priority = *req.Priority
	}
	if req.EstimatedCreditsPerRun != nil {
		job.EstimatedCreditsPerRun = req.EstimatedCreditsPerRun
	}

	// Create the scheduled job in database
	if err := s.repo.CreateScheduledJob(ctx, job); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create scheduled job")
		return nil, backendErrors.NewInternalError("Failed to create scheduled job", err)
	}

	// Schedule with Asynq (after job is committed to DB)
	if s.schedulerClient != nil {
		if err := s.schedulerClient.ScheduleJob(ctx, job, workspace.OrgID); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to schedule job with Asynq")
			// Delete the job since scheduling failed
			_ = s.repo.DeleteScheduledJob(ctx, job.ID)
			return nil, backendErrors.NewInternalError("Failed to schedule job with Asynq", err)
		}
	}

	// Mark the table as active (live) when a scheduled job is configured on a draft table.
	// This claims the live table slot immediately at trigger-config time, so the quota is
	// consumed before the first execution and stays consistent regardless of execution path.
	if !table.IsActive {
		if err := s.repo.UpdateTable(ctx, table.ID, workspaceID, map[string]interface{}{"isActive": true}); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"table_id": table.ID,
				"job_id":   job.ID,
			}).Error("Failed to activate table on scheduled job creation")
			// Don't fail the whole operation — job is already scheduled. Log and continue.
		} else {
			s.logger.WithFields(ctx, map[string]interface{}{
				"table_id": table.ID,
				"job_id":   job.ID,
			}).Info("Table activated on scheduled job creation")
		}
	}

	// Track scheduler configured event in PostHog (async)
	scheduleFrequency := string(job.Mode) // Convert mode to string: "cron" or "one_time"
	if job.CronExpression != nil {
		scheduleFrequency = *job.CronExpression // Use actual cron expression if available
	}
	timezone := "UTC"
	if job.UserTimezone != nil {
		timezone = *job.UserTimezone
	}
	isActive := job.Status == models.ScheduledJobStatusActive

	go func() {
		if err := s.TrackSchedulerConfigured(context.Background(), userID, workspaceID, req.TableInstanceID, job.ID, scheduleFrequency, timezone, isActive); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"user_id":      userID,
				"workspace_id": workspaceID,
				"job_id":       job.ID,
			}).Warn("Failed to track scheduler configured event")
		}
	}()

	return job, nil
}

// GetScheduledJobByID retrieves a scheduled job by its ID within a workspace
func (s *service) GetScheduledJobByID(ctx context.Context, workspaceID string, scheduledJobID string) (*models.ScheduledJob, error) {
	job, err := s.repo.GetScheduledJobByIDAndWorkspace(ctx, scheduledJobID, workspaceID)
	if err != nil {
		return nil, err
	}
	if err := s.requireScheduledJobAccess(ctx, job, workspaceID, models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}
	return job, nil
}

// GetScheduledJobsByWorkspace retrieves scheduled jobs for a workspace with pagination and filters
func (s *service) GetScheduledJobsByWorkspace(ctx context.Context, workspaceID string, req *requests.ListScheduledJobsQuery) (*responses.ScheduledJobListResponse, error) {
	// Set defaults
	req.SetDefaults()

	jobs, total, err := s.listAuthorizedScheduledJobs(ctx, workspaceID, req)
	if err != nil {
		return nil, err
	}

	// Convert to response format
	jobResponses := make([]responses.ScheduledJobListItemResponse, len(jobs))
	for i, job := range jobs {
		jobResponses[i] = *responses.ToScheduledJobListItemResponse(&job)
	}

	// Calculate total pages
	totalPages := (total + req.Limit - 1) / req.Limit

	return &responses.ScheduledJobListResponse{
		Data: jobResponses,
		Pagination: responses.PaginationResponse{
			Page:       req.Page,
			Limit:      req.Limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

func (s *service) listAuthorizedScheduledJobs(ctx context.Context, workspaceID string, req *requests.ListScheduledJobsQuery) ([]models.ScheduledJob, int, error) {
	caller, fromRequest := ctx.Value(scheduledJobCallerKey{}).(scheduledJobCaller)
	fetch := func(page, limit int) ([]models.ScheduledJob, int, error) {
		jobs, total, err := s.repo.GetScheduledJobsByWorkspace(ctx, workspaceID, page, limit, req.TableInstanceID, req.Status, req.Mode)
		if err != nil {
			return nil, 0, backendErrors.NewInternalError("Failed to get scheduled jobs", err)
		}
		return jobs, total, nil
	}
	if !fromRequest || caller.workspaceID != workspaceID || caller.userID == "" {
		return nil, 0, backendErrors.NewForbiddenError("Workspace membership is required", nil)
	}
	if models.HasWorkspaceRoleOrAbove(caller.role, models.WorkspaceRoleAdmin) {
		return fetch(req.Page, req.Limit)
	}
	if req.TableInstanceID != "" {
		table, err := s.repo.GetTableByID(ctx, req.TableInstanceID, workspaceID)
		if err != nil {
			return nil, 0, err
		}
		if err := s.requireScheduledTableRole(ctx, table, workspaceID, "", models.WorkspaceRoleViewer); err != nil {
			return nil, 0, err
		}
		return fetch(req.Page, req.Limit)
	}

	// Count and paginate only the schedules the caller can see. The repository
	// already preloads the tables, so cache access decisions by workbook.
	const batchSize = 100
	jobs := make([]models.ScheduledJob, 0, req.Limit)
	visible := 0
	decisions := make(map[string]error)
	for page := 1; ; page++ {
		batch, total, err := fetch(page, batchSize)
		if err != nil {
			return nil, 0, err
		}
		for _, job := range batch {
			table := job.TableInstance
			if table == nil || table.DeletedAt.Valid || table.WorkspaceID != workspaceID {
				continue
			}
			workbookID := ""
			if table.WorkbookID != nil {
				workbookID = *table.WorkbookID
			}
			accessErr, checked := decisions[workbookID]
			if !checked {
				accessErr = s.requireScheduledTableRole(ctx, table, workspaceID, "", models.WorkspaceRoleViewer)
				decisions[workbookID] = accessErr
			}
			if accessErr != nil {
				if domain, ok := backendErrors.IsDomainError(accessErr); ok && (domain.StatusCode == http.StatusForbidden || domain.StatusCode == http.StatusNotFound) {
					continue
				}
				return nil, 0, accessErr
			}
			if visible/req.Limit+1 == req.Page {
				jobs = append(jobs, job)
			}
			visible++
		}
		if len(batch) < batchSize || page >= (total+batchSize-1)/batchSize {
			return jobs, visible, nil
		}
	}
}

// UpdateScheduledJob updates an existing scheduled job
func (s *service) UpdateScheduledJob(ctx context.Context, workspaceID string, scheduledJobID string, userID string, req *requests.UpdateScheduledJobRequest) (*models.ScheduledJob, error) {
	// Verify the job exists and belongs to the workspace
	existingJob, err := s.repo.GetScheduledJobByIDAndWorkspace(ctx, scheduledJobID, workspaceID)
	if err != nil {
		return nil, err
	}

	if err := s.requireScheduledTableRole(ctx, existingJob.TableInstance, workspaceID, userID, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}
	if err := s.validateScheduledJobFilter(ctx, existingJob.TableInstanceID, req.Filter); err != nil {
		return nil, err
	}

	// Validate request (includes cron expression validation, scheduledAt validation, etc.)
	if err := req.Validate(existingJob); err != nil {
		return nil, err
	}

	// Enforce minimum interval when the cron expression is being updated
	if req.CronExpression != nil {
		effectiveMode := existingJob.Mode
		if req.Mode != nil {
			effectiveMode = *req.Mode
		}
		if effectiveMode == models.ScheduledJobModeInterval {
			ent, err := s.getWorkspaceEntitlement(ctx, workspaceID)
			if err != nil {
				return nil, backendErrors.NewInternalError("Failed to verify scheduling entitlement", err)
			}
			intervalSec, err := getCronIntervalSeconds(*req.CronExpression)
			if err != nil {
				return nil, err
			}
			if intervalSec < int64(ent.MinIntervalSeconds) {
				minMinutes := ent.MinIntervalSeconds / 60
				return nil, backendErrors.NewForbiddenError(fmt.Sprintf("scheduling interval too short: minimum allowed interval is %d minutes for your plan", minMinutes), nil)
			}
		}
	}

	// Get workspace for organization ID
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, backendErrors.NewNotFoundError("workspace not found")
	}

	// Track if scheduling-related fields changed
	needsReschedule := false
	statusChanged := false
	// Check if mode changed
	modeChanged := req.Mode != nil && *req.Mode != existingJob.Mode

	// Build updates map
	updates := make(map[string]interface{})
	updates["updatedByUserId"] = userID

	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Mode != nil {
		updates["mode"] = *req.Mode
		needsReschedule = true
	}
	if req.Filter != nil {
		updates["filter"] = req.Filter
	}
	if req.CronExpression != nil {
		updates["cronExpression"] = *req.CronExpression
		needsReschedule = true
	}
	if req.UserTimezone != nil {
		updates["userTimezone"] = *req.UserTimezone
		needsReschedule = true
	}
	if req.StartDate != nil {
		updates["startDate"] = *req.StartDate
	}
	if req.EndDate != nil {
		updates["endDate"] = *req.EndDate
	} else if req.ClearEndDate {
		updates["endDate"] = nil
	}
	if req.RetryAttempt != nil {
		updates["retryAttempt"] = *req.RetryAttempt
	}
	if req.Status != nil {
		updates["status"] = *req.Status
		statusChanged = true
	}
	if req.ScheduledAt != nil {
		updates["scheduledAt"] = *req.ScheduledAt
		needsReschedule = true
	}
	// A schedule change re-arms a failed or completed schedule. A paused schedule stays
	// paused (the new config applies on resume), and an explicit status always wins.
	if needsReschedule && req.Status == nil &&
		(existingJob.Status == models.ScheduledJobStatusFailed || existingJob.Status == models.ScheduledJobStatusCompleted) {
		updates["status"] = models.ScheduledJobStatusActive
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if req.EstimatedCreditsPerRun != nil {
		updates["estimatedCreditsPerRun"] = *req.EstimatedCreditsPerRun
	}

	// Reviving a failed or completed schedule makes it live again: apply create's checks
	// (one live schedule per table, unique live name). Its own row is neither active nor
	// paused, so it never conflicts with itself.
	if updates["status"] == models.ScheduledJobStatusActive &&
		(existingJob.Status == models.ScheduledJobStatusFailed || existingJob.Status == models.ScheduledJobStatusCompleted) {
		name := existingJob.Name
		if req.Name != nil {
			name = *req.Name
		}
		nameExists, err := s.repo.ScheduledJobExistsByNameAndWorkspace(ctx, name, workspaceID)
		if err != nil {
			return nil, backendErrors.NewInternalError("Failed to check scheduler name uniqueness", err)
		}
		if nameExists {
			return nil, backendErrors.NewConflictError("a scheduler with this name already exists in the workspace", nil)
		}
		liveJob, err := s.repo.GetActiveScheduledJobByTableID(ctx, existingJob.TableInstanceID)
		if err != nil {
			return nil, backendErrors.NewInternalError("Failed to check existing scheduled jobs", err)
		}
		if liveJob != nil {
			return nil, backendErrors.NewConflictError("table already has an active scheduled job", nil)
		}
		// Create enforces the plan's concurrent-schedule cap; reviving must too (paused ones already count).
		if ent, entErr := s.getWorkspaceEntitlement(ctx, workspaceID); entErr != nil {
			return nil, backendErrors.NewInternalError("Failed to check plan limits", entErr)
		} else if ent != nil && ent.MaxConcurrentSchedules != nil {
			count, cErr := s.repo.GetWorkspaceActiveScheduleCount(ctx, workspaceID)
			if cErr != nil {
				return nil, backendErrors.NewInternalError("Failed to check plan limits", cErr)
			}
			if count >= *ent.MaxConcurrentSchedules {
				return nil, backendErrors.NewDomainError(backendErrors.CodeQuotaExceeded, "scheduled job limit reached for your plan", http.StatusForbidden, nil)
			}
		}
	}

	// Update the scheduled job in database
	if err := s.repo.UpdateScheduledJob(ctx, scheduledJobID, updates); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update scheduled job")
		return nil, backendErrors.NewInternalError("Failed to update scheduled job", err)
	}

	// Fetch and return updated job
	updatedJob, err := s.repo.GetScheduledJobByIDAndWorkspace(ctx, scheduledJobID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get updated scheduled job")
		return nil, backendErrors.NewInternalError("Failed to get updated scheduled job", err)
	}

	// Handle scheduler updates
	if s.schedulerClient != nil {
		switch {
		case updatedJob.Status != models.ScheduledJobStatusActive:
			// Paused, failed or completed: drop any pending run. Edits made while paused
			// are saved and applied on resume.
			if statusChanged {
				if err := s.schedulerClient.CancelJob(ctx, existingJob); err != nil {
					s.logger.WithError(ctx, err).Error("Failed to cancel job in scheduler")
				}
			}
		case existingJob.Status != models.ScheduledJobStatusActive || modeChanged || needsReschedule:
			// Resumed or re-armed, or the schedule changed: drop the old registration
			// (by the old mode) and register the current config.
			if err := s.schedulerClient.CancelJob(ctx, existingJob); err != nil {
				s.logger.WithError(ctx, err).Error("Failed to cancel old job before rescheduling")
			}
			if err := s.schedulerClient.ScheduleJob(ctx, updatedJob, workspace.OrgID); err != nil {
				// The settings are saved but nothing will run: say so instead of reporting success.
				s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"scheduled_job_id": updatedJob.ID,
				}).Error("Failed to schedule job after update")
				msg := "Could not activate schedule: " + err.Error()
				if r := []rune(msg); len(r) > 255 {
					msg = string(r[:255])
				}
				if uerr := s.repo.UpdateScheduledJob(ctx, scheduledJobID, map[string]interface{}{
					"status":   models.ScheduledJobStatusFailed,
					"errorMsg": msg,
				}); uerr != nil {
					s.logger.WithError(ctx, uerr).Error("Failed to mark scheduled job as failed")
				}
				return nil, backendErrors.NewInternalError("Schedule saved but could not be activated, please try again", err)
			}
		}
	}

	// Preserve user info from existing job if not refreshed
	if updatedJob.CreatedBy == nil && existingJob.CreatedBy != nil {
		updatedJob.CreatedBy = existingJob.CreatedBy
	}

	return updatedJob, nil
}

// DeleteScheduledJob soft deletes a scheduled job
func (s *service) DeleteScheduledJob(ctx context.Context, workspaceID string, scheduledJobID string) error {
	// Verify the job exists and belongs to the workspace
	job, err := s.repo.GetScheduledJobByIDAndWorkspace(ctx, scheduledJobID, workspaceID)
	if err != nil {
		return err
	}

	table := job.TableInstance
	if caller, fromRequest := ctx.Value(scheduledJobCallerKey{}).(scheduledJobCaller); fromRequest {
		minRole := models.WorkspaceRoleAdmin
		if !models.HasWorkspaceRoleOrAbove(caller.role, models.WorkspaceRoleAdmin) &&
			table != nil && !table.DeletedAt.Valid && table.WorkbookID != nil && *table.WorkbookID != "" {
			count, err := s.repo.CountWorkbookMembers(ctx, *table.WorkbookID)
			if err != nil {
				return backendErrors.NewInternalError("Failed to verify schedule permissions", err)
			}
			if count > 0 {
				minRole = models.WorkspaceRoleEditor
			}
		}
		if err := s.requireScheduledJobAccess(ctx, job, workspaceID, minRole); err != nil {
			return err
		}
	}

	// Cancel the scheduled task in Asynq
	if s.schedulerClient != nil {
		if err := s.schedulerClient.CancelJob(ctx, job); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to cancel scheduled task")
			// Continue with deletion even if cancellation fails
		}
	}

	// Delete the scheduled job from database
	if err := s.repo.DeleteScheduledJob(ctx, scheduledJobID); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to delete scheduled job")
		return backendErrors.NewInternalError("Failed to delete scheduled job", err)
	}

	// If the schedule belonged to a draft table, mark that table as inactive again.
	if table != nil && !table.DeletedAt.Valid && table.Status == models.TableInstanceStatusDraft {
		if err := s.repo.UpdateTable(ctx, job.TableInstanceID, workspaceID, map[string]interface{}{"isActive": false}); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"table_id":         job.TableInstanceID,
				"scheduled_job_id": scheduledJobID,
			}).Error("Failed to deactivate draft table after deleting scheduled job")
			// Don't fail the delete operation if table deactivation fails.
		}
	}

	return nil
}

// GetScheduledJobHistory retrieves the job queue history for a scheduled job
func (s *service) GetScheduledJobHistory(ctx context.Context, workspaceID string, scheduledJobID string, req *requests.ScheduledJobHistoryQuery) (*responses.ScheduledJobHistoryResponse, error) {
	// Verify the scheduled job exists and belongs to the workspace
	_, err := s.GetScheduledJobByID(ctx, workspaceID, scheduledJobID)
	if err != nil {
		return nil, err
	}

	// Set defaults
	req.SetDefaults()

	// Get job queue entries for the scheduled job
	jobs, total, err := s.repo.GetJobQueueByScheduledJobID(ctx, scheduledJobID, req.Page, req.Limit)
	if err != nil {
		return nil, backendErrors.NewInternalError("Failed to get job history", err)
	}

	// Convert to response format
	jobResponses := make([]responses.JobQueueHistoryResponse, len(jobs))
	for i, job := range jobs {
		jobResponses[i] = *responses.ToJobQueueHistoryResponse(&job)
	}

	// Calculate total pages
	totalPages := (total + req.Limit - 1) / req.Limit

	return &responses.ScheduledJobHistoryResponse{
		Data: jobResponses,
		Pagination: responses.PaginationResponse{
			Page:       req.Page,
			Limit:      req.Limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

// schedulingIntervalLabel derives the human-readable schedulingInterval string from seconds.
// This keeps the legacy schedulingInterval field in sync with minIntervalSeconds.
func schedulingIntervalLabel(seconds int) string {
	switch seconds {
	case 300:
		return "5_min"
	case 600:
		return "10_min"
	case 900:
		return "15_min"
	case 1200:
		return "20_min"
	case 1800:
		return "30_min"
	case 3600:
		return "1_hour"
	case 21600:
		return "6_hour"
	case 43200:
		return "12_hour"
	case 86400:
		return "24_hour"
	default:
		return fmt.Sprintf("custom_%d_sec", seconds)
	}
}

// UpdateWorkspaceSchedulingConfig updates the scheduling constraints on a workspace's entitlement
// snapshot directly. Allows admins to grant a specific workspace custom interval/schedule limits
// without changing the plan template (which would affect all workspaces on that plan).
// When minIntervalSeconds is provided, schedulingInterval is also updated to keep both fields in sync.
func (s *service) UpdateWorkspaceSchedulingConfig(ctx context.Context, workspaceID string, minIntervalSeconds *int, maxConcurrentSchedules *int) error {
	updates := map[string]interface{}{}

	if minIntervalSeconds != nil {
		if *minIntervalSeconds < 60 {
			return backendErrors.NewValidationError("minIntervalSeconds must be at least 60 (1 minute)", nil)
		}
		updates["minIntervalSeconds"] = *minIntervalSeconds
		updates["schedulingInterval"] = schedulingIntervalLabel(*minIntervalSeconds)
	}

	if maxConcurrentSchedules != nil {
		if *maxConcurrentSchedules < 1 {
			return backendErrors.NewValidationError("maxConcurrentSchedules must be at least 1", nil)
		}
		updates["maxConcurrentSchedules"] = *maxConcurrentSchedules
	}

	if len(updates) == 0 {
		return nil
	}

	return s.repo.UpdateWorkspaceEntitlement(ctx, workspaceID, updates)
}
