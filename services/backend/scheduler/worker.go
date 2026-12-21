package scheduler

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/hibiken/asynq"
	goredis "github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"gorm.io/gorm"
)

// Worker processes scheduled job tasks from the Asynq queue
type Worker struct {
	server          *asynq.Server
	repo            data.RepositoryManager
	service         services.Service
	logger          *clients.Logger
	config          *entities.Config
	redis           clients.RedisClient
	db              *gorm.DB
	schedulerClient *SchedulerService
	// stopCh ends the one-off first update check when the worker stops before it fires.
	stopCh   chan struct{}
	stopOnce sync.Once
}

// NewWorker creates a new Asynq worker
func NewWorker(
	config *entities.Config,
	repo data.RepositoryManager,
	service services.Service,
	logger *clients.Logger,
	redis clients.RedisClient,
	db *gorm.DB,
	schedulerClient *SchedulerService,
) *Worker {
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
		logger.Info(context.Background(), "TLS enabled for Asynq worker Redis connection")
	}

	server := asynq.NewServer(
		redisOpt,
		asynq.Config{
			Concurrency: func() int {
				if config.WorkerConcurrency > 0 {
					return config.WorkerConcurrency
				}
				return 10
			}(),
			Queues: func() map[string]int {
				if len(config.WorkerQueuePriorities) > 0 {
					return config.WorkerQueuePriorities
				}
				return map[string]int{
					"critical":  6,
					"scheduled": 3,
					"default":   1,
				}
			}(),
			RetryDelayFunc: func(n int, e error, t *asynq.Task) time.Duration {
				// Exponential backoff: 1min, 2min, 4min, 8min...
				return time.Duration(1<<uint(n)) * time.Minute
			},
			ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
				logger.WithFields(ctx, map[string]interface{}{
					"task_type": task.Type(),
					"error":     err.Error(),
				}).Error("Asynq task failed")
			}),
		},
	)

	return &Worker{
		server:          server,
		repo:            repo,
		service:         service,
		logger:          logger,
		config:          config,
		redis:           redis,
		db:              db,
		schedulerClient: schedulerClient,
		stopCh:          make(chan struct{}),
	}
}

// Start begins processing tasks
func (w *Worker) Start(ctx context.Context) error {
	mux := asynq.NewServeMux()

	// Register task handlers
	mux.HandleFunc(TypeScheduledJobRun, w.handleScheduledJobRun)
	mux.HandleFunc(TypeProviderUsageSync, w.handleProviderUsageSync)
	mux.HandleFunc(TypeInviteReminder, w.handleInviteReminder)
	mux.HandleFunc(TypePruneRawLogs, func(ctx context.Context, _ *asynq.Task) error {
		return w.service.PruneExpiredRawLogs(ctx)
	})
	mux.HandleFunc(TypeMeterWorkspaceBytes, func(ctx context.Context, _ *asynq.Task) error {
		return w.service.MeterWorkspaceStorageBytes(ctx)
	})

	mux.HandleFunc(TypeUpdateCheck, w.handleUpdateCheck)
	mux.HandleFunc(TypePruneCellHistory, w.handlePruneCellHistory)
	mux.HandleFunc(TypeCRMSyncPoll, w.handleCRMSyncPoll)
	mux.HandleFunc(TypeWorkflowDripResume, w.handleWorkflowDripResume)

	w.logger.Info(ctx, "Starting Asynq worker for scheduled jobs")

	if err := w.server.Start(mux); err != nil {
		w.logger.WithError(ctx, err).Error("Failed to start Asynq worker")
		return fmt.Errorf("failed to start asynq worker: %w", err)
	}

	w.scheduleFirstUpdateCheck()
	w.startDripResumeBridge()
	return nil
}

const dripResumePendingKey = "workflow:drip_resume:pending"

// dripLastAttempt reports whether Asynq will not retry this task again. A var so tests can set it.
var dripLastAttempt = func(ctx context.Context) bool {
	retried, ok1 := asynq.GetRetryCount(ctx)
	maxRetry, ok2 := asynq.GetMaxRetry(ctx)
	return ok1 && ok2 && retried >= maxRetry
}

// startDripResumeBridge drains due workflow:drip_resume:pending entries from Redis into Asynq.
func (w *Worker) startDripResumeBridge() {
	if w.redis == nil || w.redis.GetRawClient() == nil || w.schedulerClient == nil || w.schedulerClient.client == nil || w.schedulerClient.client.client == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				return
			case <-ticker.C:
				w.drainDripResumePending(context.Background())
			}
		}
	}()
}

type dripPendingZSet interface {
	ZRangeByScore(ctx context.Context, key string, opt *goredis.ZRangeBy) *goredis.StringSliceCmd
	ZRem(ctx context.Context, key string, members ...interface{}) *goredis.IntCmd
}

func (w *Worker) drainDripResumePending(ctx context.Context) {
	w.drainDripResumePendingWith(ctx, w.redis.GetRawClient(), func(ctx context.Context, task *asynq.Task) error {
		_, err := w.schedulerClient.client.client.EnqueueContext(ctx, task)
		return err
	})
}

func (w *Worker) drainDripResumePendingWith(ctx context.Context, zset dripPendingZSet, enqueue func(context.Context, *asynq.Task) error) {
	nowScore := strconv.FormatInt(timeNow().UTC().Unix(), 10)
	items, err := zset.ZRangeByScore(ctx, dripResumePendingKey, &goredis.ZRangeBy{
		Min:   "-inf",
		Max:   nowScore,
		Count: 100,
	}).Result()
	if err != nil || len(items) == 0 {
		return
	}
	for _, member := range items {
		var payload WorkflowDripResumePayload
		if uErr := json.Unmarshal([]byte(member), &payload); uErr != nil {
			if _, rErr := zset.ZRem(ctx, dripResumePendingKey, member).Result(); rErr != nil && w.logger != nil {
				w.logger.WithError(ctx, rErr).Warn("Failed to remove malformed workflow:drip_resume entry")
			}
			continue
		}
		task, tErr := NewWorkflowDripResumeTask(&payload)
		if tErr != nil {
			if _, rErr := zset.ZRem(ctx, dripResumePendingKey, member).Result(); rErr != nil && w.logger != nil {
				w.logger.WithError(ctx, rErr).Warn("Failed to remove invalid workflow:drip_resume task")
			}
			continue
		}
		if eErr := enqueue(ctx, task); eErr != nil {
			if w.logger != nil {
				w.logger.WithError(ctx, eErr).Warn("Failed to enqueue workflow:drip_resume task")
			}
			continue
		}
		if _, rErr := zset.ZRem(ctx, dripResumePendingKey, member).Result(); rErr != nil && w.logger != nil {
			w.logger.WithError(ctx, rErr).Warn("Failed to remove enqueued workflow:drip_resume entry")
		}
	}
}

// updateCheckFirstRunDelay is how long after start the first update check runs, so an install
// does not wait a day for its first answer.
const updateCheckFirstRunDelay = 60 * time.Second

// scheduleFirstUpdateCheck runs one update check shortly after start. The daily cron does the rest.
func (w *Worker) scheduleFirstUpdateCheck() {
	if !w.config.UpdateCheckActive() {
		return
	}
	go func() {
		timer := time.NewTimer(updateCheckFirstRunDelay)
		defer timer.Stop()
		select {
		case <-timer.C:
			// The service already logs a failed check as a warning.
			_ = w.service.RefreshUpdateStatus(context.Background())
		case <-w.stopCh:
		}
	}()
}

// handleUpdateCheck refreshes the cached update status. A failed check (GitHub down or rate
// limiting) is logged by the service and is not an Asynq failure: the next daily run retries.
func (w *Worker) handleUpdateCheck(ctx context.Context, _ *asynq.Task) error {
	_ = w.service.RefreshUpdateStatus(ctx)
	return nil
}

// handlePruneCellHistory deletes cell history past the retention window. A failure is returned so
// Asynq records it; the task is not retried and the next daily run continues the work.
func (w *Worker) handlePruneCellHistory(ctx context.Context, _ *asynq.Task) error {
	if _, err := w.service.PruneCellHistory(ctx); err != nil {
		w.logger.WithError(ctx, err).Error("Cell history prune failed")
		return fmt.Errorf("failed to prune cell history: %w", err)
	}
	return nil
}

// handleCRMSyncPoll runs every active HubSpot sync config. Per-config failures are logged by the
// service and are not an Asynq failure: the next 15-minute run retries from the saved cursor.
func (w *Worker) handleCRMSyncPoll(ctx context.Context, _ *asynq.Task) error {
	return w.service.RunCRMSyncPoll(ctx)
}

const maxDripResumeAttempt = 10

// handleWorkflowDripResume re-enqueues a single cell/row run after a non-blocking rate-limit delay.
func (w *Worker) handleWorkflowDripResume(ctx context.Context, task *asynq.Task) error {
	payload, err := ParseWorkflowDripResumePayload(task)
	if err != nil {
		return fmt.Errorf("invalid workflow:drip_resume payload: %w", asynq.SkipRetry)
	}
	if payload.TableInstanceID == "" || payload.WorkspaceID == "" || payload.RowID == "" {
		return fmt.Errorf("incomplete workflow:drip_resume payload: %w", asynq.SkipRetry)
	}
	// Restricted agent runs are currently blocked from entering workflow:drip_resume:pending
	// (errRestrictedDripResume in services/workflow/ratelimit/drip_scheduler.go). If queued drip
	// resume is ever enabled for restricted agent callers, reload and verify payload.AgentGrantID
	// and attach models.ActorAgent + AgentPolicy to ctx before invoking RunTable.
	if payload.AgentRestricted || payload.AgentGrantID != "" || len(payload.AgentApprovedColumnIDs) > 0 {
		if !payload.AgentRestricted || payload.UserID == "" || payload.AgentGrantID == "" ||
			payload.ColumnID == "" || !slices.Contains(payload.AgentApprovedColumnIDs, payload.ColumnID) {
			return fmt.Errorf("incomplete or unauthorized restricted drip resume: %w", asynq.SkipRetry)
		}
	}
	if payload.Attempt > maxDripResumeAttempt {
		if payload.ColumnID != "" {
			errMsg := fmt.Sprintf("Rate limit retry limit (%d) exceeded", maxDripResumeAttempt)
			_, _, _ = w.repo.UpsertCellVersioned(ctx, &models.CellData{
				RowID:            payload.RowID,
				ColumnID:         payload.ColumnID,
				ProcessingStatus: "failed",
				UserErrorMessage: &errMsg,
			})
		}
		return fmt.Errorf("workflow:drip_resume max attempts (%d) exceeded: %w", maxDripResumeAttempt, asynq.SkipRetry)
	}
	ws, err := w.repo.GetWorkspaceByID(ctx, payload.WorkspaceID)
	if err != nil {
		return fmt.Errorf("failed to load workspace for drip resume: %w", err)
	}
	if ws == nil || ws.IsReadOnly {
		return nil
	}
	orgID := payload.OrganizationID
	if orgID == "" {
		orgID = ws.OrgID
	}
	targetType := requests.JobTargetTypeRow
	var colIDs []string
	if payload.ColumnID != "" {
		targetType = requests.JobTargetTypeCell
		colIDs = []string{payload.ColumnID}
	}
	req := &requests.RunTableRequest{
		OrganizationID:         orgID,
		TargetType:             targetType,
		RowIDs:                 []string{payload.RowID},
		ColumnIDs:              colIDs,
		JobType:                "drip_resume",
		DripAttempt:            payload.Attempt,
		AgentRestricted:        payload.AgentRestricted,
		AgentApprovedColumnIDs: payload.AgentApprovedColumnIDs,
		AgentGrantID:           payload.AgentGrantID,
	}
	// Later columns of the parked job that read this column were skipped while it waited, so
	// they run after it on this row, in one job. Restricted runs never drip, so they keep one cell.
	var plainReq *requests.RunTableRequest
	if len(payload.DownstreamColumnIDs) > 0 && payload.ColumnID != "" && !payload.AgentRestricted {
		cellReq := *req
		plainReq = &cellReq
		req.TargetType = requests.JobTargetTypeColumn
		req.ColumnIDs = append([]string{payload.ColumnID}, payload.DownstreamColumnIDs...)
		// Two parked columns of one row can share a reader. Their resumes then wait for each
		// other: the row is refused while one runs, and the conflict below retries the other later.
		req.SkipInFlightCells = true
	}
	_, err = w.service.RunTable(ctx, payload.TableInstanceID, payload.UserID, payload.WorkspaceID, req)
	if err != nil && plainReq != nil {
		if domainErr, ok := backendErrors.IsDomainError(err); ok && domainErr.StatusCode == http.StatusConflict && !dripLastAttempt(ctx) {
			return fmt.Errorf("drip resume waits for a run on this row: %w", err)
		} else if ok && domainErr.StatusCode >= 400 && domainErr.StatusCode < 500 && domainErr.StatusCode != 429 {
			// A later column was deleted, credits cover the parked cell only, or the row stayed
			// busy through every retry: still resume the parked cell so it never stays parked.
			if w.logger != nil {
				w.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"table_instance_id": payload.TableInstanceID,
					"row_id":            payload.RowID,
					"column_id":         payload.ColumnID,
				}).Warn("Drip resume runs the parked cell only; its readers were refused")
			}
			_, err = w.service.RunTable(ctx, payload.TableInstanceID, payload.UserID, payload.WorkspaceID, plainReq)
		}
	}
	if err != nil {
		if domainErr, ok := backendErrors.IsDomainError(err); ok && domainErr.StatusCode >= 400 && domainErr.StatusCode < 500 && domainErr.StatusCode != 429 {
			return fmt.Errorf("permanent drip resume failure: %v: %w", err, asynq.SkipRetry)
		}
		return fmt.Errorf("failed to resume drip workflow: %w", err)
	}
	return nil
}

// Stop gracefully shuts down the worker
func (w *Worker) Stop() {
	w.stopOnce.Do(func() {
		if w.stopCh != nil {
			close(w.stopCh)
		}
	})
	w.server.Shutdown()
}

// handleInviteReminder sends a reminder email for a pending workspace invite
func (w *Worker) handleInviteReminder(ctx context.Context, task *asynq.Task) error {
	payload, err := ParseInviteReminderPayload(task)
	if err != nil {
		w.logger.WithError(ctx, err).Error("Failed to parse invite reminder payload")
		return fmt.Errorf("failed to parse payload: %w", err)
	}

	w.logger.WithFields(ctx, map[string]interface{}{
		"invite_id": payload.InviteID,
		"is_final":  payload.IsFinal,
	}).Info("Processing invite reminder")

	if err := w.service.SendInviteReminderEmail(ctx, payload.InviteID, payload.IsFinal); err != nil {
		w.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"invite_id": payload.InviteID,
		}).Error("Failed to send invite reminder email")
		return fmt.Errorf("failed to send invite reminder email: %w", err)
	}

	return nil
}

// timeNow is the handler's clock; tests replace it.
var timeNow = time.Now

// handleScheduledJobRun processes a scheduled job execution task
func (w *Worker) handleScheduledJobRun(ctx context.Context, task *asynq.Task) error {
	payload, err := ParseScheduledJobPayload(task)
	if err != nil {
		w.logger.WithError(ctx, err).Error("Failed to parse scheduled job payload")
		return fmt.Errorf("failed to parse payload: %w", err)
	}

	w.logger.WithFields(ctx, map[string]interface{}{
		"scheduled_job_id": payload.ScheduledJobID,
		"table_id":         payload.TableInstanceID,
		"workspace_id":     payload.WorkspaceID,
	}).Info("Processing scheduled job")

	startTime := timeNow()

	// Get the scheduled job from database
	scheduledJob, err := w.repo.GetScheduledJobByID(ctx, payload.ScheduledJobID)
	if err != nil {
		w.logger.WithError(ctx, err).Error("Scheduled job not found")
		return fmt.Errorf("scheduled job not found: %w", err)
	}

	// Verify task payload matches the authoritative DB record to prevent cross-tenant/cross-table spoofing.
	if scheduledJob.WorkspaceID != payload.WorkspaceID || scheduledJob.TableInstanceID != payload.TableInstanceID {
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id":     payload.ScheduledJobID,
			"payload_workspace_id": payload.WorkspaceID,
			"job_workspace_id":     scheduledJob.WorkspaceID,
			"payload_table_id":     payload.TableInstanceID,
			"job_table_id":         scheduledJob.TableInstanceID,
		}).Error("Skipping scheduled job - payload workspace/table mismatch")
		return fmt.Errorf("scheduled job payload mismatch: %w", asynq.SkipRetry)
	}

	// Check if job is still active
	if scheduledJob.Status != models.ScheduledJobStatusActive {
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": payload.ScheduledJobID,
			"status":           scheduledJob.Status,
		}).Info("Skipping scheduled job - not active")
		return nil // Don't retry, job was paused/cancelled
	}

	// Another replica may still hold this schedule's previous cron: only the current
	// one runs. Stale entries live until that replica restarts; an asynq
	// PeriodicTaskManager synced from the DB would remove them.
	if payload.CronExpression != "" && (scheduledJob.CronExpression == nil || *scheduledJob.CronExpression != payload.CronExpression) {
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": payload.ScheduledJobID,
			"payload_cron":     payload.CronExpression,
		}).Info("Skipping scheduled job - stale registration, cron has changed")
		return nil
	}

	// Recurring schedules only run between their start and end dates. Compare at
	// minute resolution: the tick fires on the minute and is processed seconds later.
	if scheduledJob.Mode == models.ScheduledJobModeInterval {
		tick := startTime.Truncate(time.Minute)
		if scheduledJob.StartDate != nil && tick.Before(*scheduledJob.StartDate) {
			w.logger.WithFields(ctx, map[string]interface{}{
				"scheduled_job_id": scheduledJob.ID,
				"start_date":       scheduledJob.StartDate,
			}).Info("Skipping scheduled job - before start date")
			return nil
		}
		if scheduledJob.EndDate != nil && tick.After(*scheduledJob.EndDate) {
			w.stopScheduledJob(ctx, scheduledJob, models.ScheduledJobStatusCompleted, "end_date_passed")
			return nil
		}
	}

	// Re-verify workspace state (e.g., read-only due to billing/suspension) before running.
	workspace, err := w.repo.GetWorkspaceByID(ctx, scheduledJob.WorkspaceID)
	if err != nil {
		w.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"scheduled_job_id": scheduledJob.ID,
			"workspace_id":     scheduledJob.WorkspaceID,
		}).Error("Failed to fetch workspace for scheduled job")
		return fmt.Errorf("failed to get workspace: %w", err)
	}
	if workspace == nil {
		w.stopScheduledJob(ctx, scheduledJob, models.ScheduledJobStatusPaused, "workspace_not_found")
		return nil
	}
	if workspace.IsReadOnly {
		// Skip this tick only: read-only is usually a billing state that clears on payment,
		// and nothing resumes a paused schedule when the workspace becomes writable again.
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": scheduledJob.ID,
			"workspace_id":     scheduledJob.WorkspaceID,
		}).Warn("Skipping scheduled job tick - workspace is read-only")
		return nil
	}

	// Enforce monthly scheduler run quota (fail open if Redis is unavailable; unlimited for self_host_plan).
	if skip, reason := w.checkMonthlyScheduledRunQuota(ctx, scheduledJob.WorkspaceID); skip {
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": scheduledJob.ID,
			"workspace_id":     scheduledJob.WorkspaceID,
			"reason":           reason,
		}).Warn("Skipping scheduled job tick - monthly scheduled run quota exceeded")
		return nil
	}

	// Re-verify the job creator's workspace membership and effective table role.
	creatorUserID := ""
	if scheduledJob.CreatedByUserID != nil {
		creatorUserID = *scheduledJob.CreatedByUserID
	}
	if creatorUserID == "" || (payload.UserID != "" && payload.UserID != creatorUserID) {
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": scheduledJob.ID,
			"workspace_id":     scheduledJob.WorkspaceID,
			"payload_user_id":  payload.UserID,
			"creator_user_id":  creatorUserID,
		}).Warn("Pausing scheduled job - missing or mismatched creator user ID")
		w.stopScheduledJob(ctx, scheduledJob, models.ScheduledJobStatusPaused, "invalid_job_user")
		return nil
	}
	member, err := w.repo.GetWorkspaceMember(ctx, scheduledJob.WorkspaceID, creatorUserID)
	if err != nil {
		w.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"scheduled_job_id": scheduledJob.ID,
			"workspace_id":     scheduledJob.WorkspaceID,
			"user_id":          creatorUserID,
		}).Error("Failed to verify workspace membership for scheduled job")
		return fmt.Errorf("failed to get workspace member: %w", err)
	}
	if member == nil {
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": scheduledJob.ID,
			"workspace_id":     scheduledJob.WorkspaceID,
			"user_id":          creatorUserID,
		}).Warn("Pausing scheduled job - creator is no longer a workspace member")
		w.stopScheduledJob(ctx, scheduledJob, models.ScheduledJobStatusPaused, "insufficient_permissions")
		return nil
	}

	if scheduledJob.TableInstanceID != "" {
		err := services.CheckScheduledTableRunAccess(ctx, w.repo, scheduledJob.WorkspaceID, scheduledJob.TableInstanceID, creatorUserID, member.Role)
		if err != nil {
			domain, isDomain := backendErrors.IsDomainError(err)
			if errors.Is(err, data.ErrTableNotFound) || (isDomain && (domain.StatusCode == http.StatusForbidden || domain.StatusCode == http.StatusNotFound)) {
				w.stopScheduledJob(ctx, scheduledJob, models.ScheduledJobStatusPaused, "insufficient_permissions")
				return nil
			}
			return fmt.Errorf("failed to verify scheduled table permissions: %w", err)
		}
	} else if !models.HasWorkspaceRoleOrAbove(member.Role, models.WorkspaceRoleEditor) {
		w.stopScheduledJob(ctx, scheduledJob, models.ScheduledJobStatusPaused, "insufficient_permissions")
		return nil
	}

	// Parse filter from scheduled job (not payload, as payload may have stale data for periodic jobs)
	filter, err := ParseFilter(scheduledJob.Filter)
	if err != nil {
		return w.failRun(ctx, scheduledJob, fmt.Errorf("failed to parse filter: %w", err))
	}

	// Get row IDs based on advanced filter if present
	rowIDs := filter.RowIDs
	hasAdvancedFilter := filter.AdvancedFilter != nil && (len(filter.AdvancedFilter.Conditions) > 0 || len(filter.AdvancedFilter.Groups) > 0)

	if hasAdvancedFilter {
		// Evaluate advanced filter to get matching row IDs
		filterEvaluator := NewFilterEvaluator(w.repo, w.logger)
		filteredRowIDs, evalErr := filterEvaluator.EvaluateFilter(ctx, payload.TableInstanceID, payload.WorkspaceID, filter.AdvancedFilter)
		if evalErr != nil {
			return w.failRun(ctx, scheduledJob, fmt.Errorf("failed to evaluate advanced filter: %w", evalErr))
		}

		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": payload.ScheduledJobID,
			"filtered_rows":    len(filteredRowIDs),
		}).Info("Advanced filter applied")

		// If no rows match the filter, skip execution
		if len(filteredRowIDs) == 0 {
			w.logger.WithFields(ctx, map[string]interface{}{
				"scheduled_job_id": payload.ScheduledJobID,
			}).Info("No rows match the filter, skipping execution")
			// Update execution tracking but don't fail
			w.handleExecutionSuccess(ctx, scheduledJob, nil, startTime)
			return nil
		}

		rowIDs = filteredRowIDs
	}

	// If no filter is applied (no rowIDs, no advanced filter, and no columnIDs), run all rows
	// by ensuring TargetType is "table"
	if len(rowIDs) == 0 && !hasAdvancedFilter && len(filter.ColumnIDs) == 0 {
		filter.TargetType = "table"
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id": payload.ScheduledJobID,
		}).Info("No filter applied, running all rows")
	}

	// Build RunTableRequest
	scheduledJobID := scheduledJob.ID
	req := &requests.RunTableRequest{
		OrganizationID: payload.OrganizationID,
		TargetType:     requests.JobTargetType(filter.TargetType),
		RowIDs:         rowIDs,
		ColumnIDs:      filter.ColumnIDs,
		RowLimit:       filter.RowLimit,
		StartingRow:    filter.StartingRow,
		JobType:        filter.JobType,
		Priority:       &scheduledJob.Priority,
		ScheduledJobID: &scheduledJobID,
	}

	// Row runs dispatch across columns. A filter narrows the rows without
	// dropping a saved column target.
	if hasAdvancedFilter && (req.TargetType == requests.JobTargetTypeTable || req.TargetType == requests.JobTargetTypeRow) {
		req.TargetType = requests.JobTargetTypeRow
		if len(req.ColumnIDs) > 0 {
			req.TargetType = requests.JobTargetTypeColumn
		}
	}

	// Claim the tick and mark the run started before RunTable creates any job row: the
	// completion consumer treats every job row created since lastExecutionAt as this run's
	// batches. The claim only lands when no run started in this tick's minute, so the same
	// tick delivered twice (old TaskID and new Unique pods in a rolling deploy, or a replica
	// with a skewed clock) runs and charges once; cron fires at most once a minute.
	claimed, err := w.repo.ClaimScheduledJobRun(ctx, scheduledJob.ID, startTime.Truncate(time.Minute), startTime)
	if err != nil {
		return fmt.Errorf("failed to claim scheduled run: %w", err)
	}
	if !claimed {
		w.logger.WithFields(ctx, map[string]interface{}{
			"scheduled_job_id":  scheduledJob.ID,
			"last_execution_at": scheduledJob.LastExecutionAt,
		}).Info("Skipping scheduled job - this tick already ran")
		return nil
	}

	// Execute via RunTable service
	results, err := w.service.RunTable(ctx, payload.TableInstanceID, payload.UserID, payload.WorkspaceID, req)
	if err != nil {
		return w.failRun(ctx, scheduledJob, fmt.Errorf("failed to run table: %w", err))
	}

	// Update execution tracking on success
	w.handleExecutionSuccess(ctx, scheduledJob, results, startTime)

	return nil
}

// updateNextExecutionAt calculates and updates the next execution time for interval jobs
func (w *Worker) updateNextExecutionAt(ctx context.Context, job *models.ScheduledJob, updates map[string]interface{}, fromTime time.Time) {
	if job.Mode != models.ScheduledJobModeInterval {
		return
	}
	if job.CronExpression == nil || *job.CronExpression == "" {
		return
	}

	timezone := "UTC" // Crons are UTC unless prefixed with CRON_TZ=, which CalculateNextExecution reads itself

	nextExecution, err := CalculateNextExecution(*job.CronExpression, timezone, fromTime)
	if err != nil {
		w.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"scheduled_job_id": job.ID,
			"cron_expression":  *job.CronExpression,
		}).Warn("Failed to calculate next execution time")
		return
	}

	updates["nextExecutionAt"] = nextExecution
}

// handleExecutionSuccess updates the scheduled job after successful execution
func (w *Worker) handleExecutionSuccess(ctx context.Context, job *models.ScheduledJob, results []map[string]interface{}, startTime time.Time) {
	now := time.Now()
	updates := map[string]interface{}{"executionCount": job.ExecutionCount + 1}

	if len(results) == 0 {
		// Nothing matched the filter: the run is done.
		updates["lastExecutionAt"] = now
		updates["lastExecutionStatus"] = models.JobStatusCompleted
		updates["errorMsg"] = nil
	} else if jobID, ok := results[0]["jobId"].(string); ok {
		// The run was marked running before RunTable and the table completion consumer
		// records how it ended (possibly already), so its status is not written here.
		updates["lastExecutedJobId"] = jobID
	}

	switch job.Mode {
	case models.ScheduledJobModeOnce:
		// For one-time jobs, mark as completed
		updates["status"] = models.ScheduledJobStatusCompleted
		updates["nextExecutionAt"] = nil // No next execution
	case models.ScheduledJobModeInterval:
		// For interval jobs, calculate next execution time
		w.updateNextExecutionAt(ctx, job, updates, now)
	}

	if err := w.repo.UpdateScheduledJob(ctx, job.ID, updates); err != nil {
		w.logger.WithError(ctx, err).Error("Failed to update scheduled job after execution")
	}
}

// handleExecutionError updates the scheduled job after failed execution
func (w *Worker) handleExecutionError(ctx context.Context, job *models.ScheduledJob, execErr error) {
	now := time.Now()
	failedStatus := models.JobStatusFailed
	errMsg := execErr.Error()
	if r := []rune(errMsg); len(r) > 255 { // errorMsg is varchar(255); a longer value fails the whole update
		errMsg = string(r[:255])
	}

	updates := map[string]interface{}{
		"lastExecutionAt":     now,
		"lastExecutionStatus": failedStatus,
		"errorMsg":            errMsg,
		"lastExecutedJobId":   nil,
	}

	// For interval jobs, calculate next execution time even after failure
	w.updateNextExecutionAt(ctx, job, updates, now)

	if err := w.repo.UpdateScheduledJob(ctx, job.ID, updates); err != nil {
		w.logger.WithError(ctx, err).Error("Failed to update scheduled job after error")
	}
}

// stopScheduledJob sets a terminal or paused status and removes the job from Asynq.
func (w *Worker) stopScheduledJob(ctx context.Context, job *models.ScheduledJob, status models.ScheduledJobStatus, reason string) {
	fields := map[string]interface{}{"scheduled_job_id": job.ID, "status": status, "reason": reason}
	updates := map[string]interface{}{"status": status}
	if status == models.ScheduledJobStatusCompleted {
		updates["nextExecutionAt"] = nil
	}
	if err := w.repo.UpdateScheduledJob(ctx, job.ID, updates); err != nil {
		w.logger.WithError(ctx, err).WithFields(fields).Error("Failed to update scheduled job status")
	}

	if w.schedulerClient == nil {
		w.logger.WithFields(ctx, fields).Warn("Scheduler client not available, job status updated but not cancelled from Asynq")
		return
	}
	if err := w.schedulerClient.CancelJob(ctx, job); err != nil {
		// The worker skips non-active jobs, so a leftover registration cannot run.
		w.logger.WithError(ctx, err).WithFields(fields).Warn("Failed to cancel scheduled job in Asynq queue")
		return
	}
	w.logger.WithFields(ctx, fields).Info("Scheduled job stopped and cancelled from Asynq queue")
}

// isPermanentRunError reports run errors that only the user can fix (top up credits,
// connect RichAPI, restore the table). Anything else is retried on the next tick.
func isPermanentRunError(err error) bool {
	de, ok := backendErrors.IsDomainError(err)
	if !ok {
		return false
	}
	switch de.Code {
	case backendErrors.CodeInsufficientCredits, backendErrors.CodeQuotaExceeded,
		backendErrors.CodeRichAPINotConnected, backendErrors.CodeNotFound:
		return true
	}
	return false
}

// isFinalAttempt reports whether Asynq will not retry this task again.
func isFinalAttempt(ctx context.Context) bool {
	retried, ok := asynq.GetRetryCount(ctx)
	maxRetry, ok2 := asynq.GetMaxRetry(ctx)
	return ok && ok2 && retried >= maxRetry
}

// failRun records a failed run and decides what happens to the schedule.
// Permanent errors pause it; a one-time job that has used its retries is marked
// failed; anything else keeps the schedule active so the next attempt runs.
func (w *Worker) failRun(ctx context.Context, job *models.ScheduledJob, err error) error {
	w.handleExecutionError(ctx, job, err)
	if isPermanentRunError(err) {
		w.stopScheduledJob(ctx, job, models.ScheduledJobStatusPaused, "permanent_run_error")
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	if job.Mode == models.ScheduledJobModeOnce && isFinalAttempt(ctx) {
		if uErr := w.repo.UpdateScheduledJob(ctx, job.ID, map[string]interface{}{"status": models.ScheduledJobStatusFailed}); uErr != nil {
			w.logger.WithError(ctx, uErr).WithFields(map[string]interface{}{"scheduled_job_id": job.ID}).Error("Failed to mark one-time scheduled job failed")
		}
	}
	return err
}

// checkMonthlyScheduledRunQuota enforces the workspace's monthly scheduled run quota in Redis.
// Fails open if Redis is unavailable, skips for self_host_plan, and leaves the schedule active
// when exceeded so it automatically resumes on the 1st of the next UTC month.
func (w *Worker) checkMonthlyScheduledRunQuota(ctx context.Context, workspaceID string) (bool, string) {
	if w.repo == nil || w.redis == nil || workspaceID == "" {
		return false, ""
	}
	ent, err := w.repo.GetWorkspaceEntitlement(ctx, workspaceID)
	if err != nil || ent == nil || ent.IsSelfHost() {
		return false, ""
	}
	if ent.ScheduledRunsPerMonth == nil || *ent.ScheduledRunsPerMonth <= 0 {
		return false, ""
	}

	now := timeNow().UTC()
	monthKey := fmt.Sprintf("quota:ws:%s:sched_runs:%04d-%02d", workspaceID, now.Year(), now.Month())
	count, rErr := w.redis.IncrExpire(ctx, monthKey, 35*24*time.Hour)
	if rErr != nil {
		w.logger.WithError(ctx, rErr).WithFields(map[string]interface{}{
			"workspace_id": workspaceID,
		}).Warn("Monthly scheduled run quota check failed in Redis, failing open")
		return false, ""
	}
	if count == 0 {
		return false, ""
	}
	if count > int64(*ent.ScheduledRunsPerMonth) {
		notifyKey := fmt.Sprintf("quota:ws:%s:sched_runs_notified:%04d-%02d", workspaceID, now.Year(), now.Month())
		if firstNotice, nErr := w.redis.SetNX(ctx, notifyKey, "1", 35*24*time.Hour); nErr == nil && firstNotice {
			w.logger.WithFields(ctx, map[string]interface{}{
				"workspace_id": workspaceID,
				"limit":        *ent.ScheduledRunsPerMonth,
				"count":        count,
			}).Warn("Workspace monthly scheduled run quota exhausted; skipping runs until next UTC month")
		}
		return true, fmt.Sprintf("monthly scheduled run limit (%d) exceeded", *ent.ScheduledRunsPerMonth)
	}
	return false, ""
}
