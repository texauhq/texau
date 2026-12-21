package scheduler

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/hibiken/asynq"
	"github.com/robfig/cron/v3"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// PeriodicScheduler manages cron-based periodic scheduled jobs
type PeriodicScheduler struct {
	scheduler      *asynq.Scheduler
	manager        *asynq.PeriodicTaskManager
	repo           data.RepositoryManager
	logger         *clients.Logger
	config         *entities.Config
	mu             sync.Mutex
	lastConfigs    []*asynq.PeriodicTaskConfig
	lastJobConfigs map[string]*asynq.PeriodicTaskConfig
}

const periodicSyncInterval = 60 * time.Second

// NewPeriodicScheduler creates a new periodic scheduler for cron jobs
func NewPeriodicScheduler(
	config *entities.Config,
	repo data.RepositoryManager,
	logger *clients.Logger,
) (*PeriodicScheduler, error) {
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
		logger.Info(context.Background(), "TLS enabled for Asynq scheduler Redis connection")
	}

	schedulerOpts := &asynq.SchedulerOpts{
		LogLevel: asynq.WarnLevel,
		Location: time.UTC,
		PreEnqueueFunc: func(task *asynq.Task, opts []asynq.Option) {
			logger.WithFields(context.Background(), map[string]interface{}{
				"task_type": task.Type(),
			}).Debug("Enqueueing periodic task")
		},
		PostEnqueueFunc: func(info *asynq.TaskInfo, err error) {
			if err != nil {
				logger.WithError(context.Background(), err).Error("Failed to enqueue periodic task")
			}
		},
	}

	scheduler := asynq.NewScheduler(redisOpt, schedulerOpts)

	ps := &PeriodicScheduler{
		scheduler: scheduler,
		repo:      repo,
		logger:    logger,
		config:    config,
	}

	manager, err := asynq.NewPeriodicTaskManager(asynq.PeriodicTaskManagerOpts{
		PeriodicTaskConfigProvider: ps,
		RedisConnOpt:               redisOpt,
		SchedulerOpts:              schedulerOpts,
		SyncInterval:               periodicSyncInterval,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create periodic task manager: %w", err)
	}
	ps.manager = manager

	return ps, nil
}

// GetConfigs implements asynq.PeriodicTaskConfigProvider so every backend replica
// periodically syncs its in-memory Asynq entries against the database.
// On DB or workspace lookup failures it logs and falls back to the last good configs
// (or an empty slice on first boot) so asynq.PeriodicTaskManager never aborts startup
// or shuts down system billing crons.
func (ps *PeriodicScheduler) GetConfigs() ([]*asynq.PeriodicTaskConfig, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	jobs, err := ps.repo.GetAllActivePeriodicJobs(ctx)
	if err != nil {
		if ps.logger != nil {
			ps.logger.WithError(ctx, err).Error("Failed to fetch active periodic jobs for sync")
		}
		return ps.cachedConfigs(), nil
	}

	ps.mu.Lock()
	prevByJob := ps.lastJobConfigs
	ps.mu.Unlock()

	configs := make([]*asynq.PeriodicTaskConfig, 0, len(jobs))
	nextByJob := make(map[string]*asynq.PeriodicTaskConfig, len(jobs))
	for _, job := range jobs {
		if job.CronExpression == nil || *job.CronExpression == "" {
			continue
		}
		if _, err := cron.ParseStandard(*job.CronExpression); err != nil {
			if ps.logger != nil {
				ps.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"scheduled_job_id": job.ID,
				}).Warn("Skipping periodic job with invalid cron expression")
			}
			continue
		}

		workspace, err := ps.repo.GetWorkspaceByID(ctx, job.WorkspaceID)
		if err != nil || workspace == nil {
			if ps.logger != nil {
				ps.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"scheduled_job_id": job.ID,
					"workspace_id":     job.WorkspaceID,
				}).Error("Failed to get workspace for periodic job")
			}
			if err != nil && !isWorkspaceNotFoundError(err) {
				if prev, ok := prevByJob[job.ID]; ok {
					configs = append(configs, prev)
					nextByJob[job.ID] = prev
				}
			}
			continue
		}

		task, err := NewScheduledJobTask(newScheduledJobPayload(&job, workspace.OrgID))
		if err != nil {
			if ps.logger != nil {
				ps.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"scheduled_job_id": job.ID,
				}).Error("Failed to create periodic task")
			}
			continue
		}

		cfg := &asynq.PeriodicTaskConfig{
			Cronspec: *job.CronExpression,
			Task:     task,
			Opts:     periodicTaskOpts(),
		}
		configs = append(configs, cfg)
		nextByJob[job.ID] = cfg
	}

	ps.mu.Lock()
	ps.lastConfigs = clonePeriodicConfigs(configs)
	ps.lastJobConfigs = nextByJob
	ps.mu.Unlock()

	return clonePeriodicConfigs(configs), nil
}

func clonePeriodicConfigs(src []*asynq.PeriodicTaskConfig) []*asynq.PeriodicTaskConfig {
	out := make([]*asynq.PeriodicTaskConfig, len(src))
	copy(out, src)
	return out
}

func (ps *PeriodicScheduler) cachedConfigs() []*asynq.PeriodicTaskConfig {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return clonePeriodicConfigs(ps.lastConfigs)
}

func isWorkspaceNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "workspace not found")
}

// RegisterJob validates a cron job; PeriodicTaskManager syncs it across all replicas from the DB.
func (ps *PeriodicScheduler) RegisterJob(job *models.ScheduledJob, organizationID string) (string, error) {
	if job.CronExpression == nil || *job.CronExpression == "" {
		return "", fmt.Errorf("cron expression is required for interval mode")
	}

	if _, err := cron.ParseStandard(*job.CronExpression); err != nil {
		return "", fmt.Errorf("invalid cron expression: %w", err)
	}

	if _, err := NewScheduledJobTask(newScheduledJobPayload(job, organizationID)); err != nil {
		return "", fmt.Errorf("failed to create task: %w", err)
	}

	ps.logger.WithFields(context.Background(), map[string]interface{}{
		"scheduled_job_id": job.ID,
		"cron_expression":  *job.CronExpression,
		"timezone":         "UTC",
	}).Info("Periodic job validated for DB sync")

	return job.ID, nil
}

// UnregisterJob is a no-op because PeriodicTaskManager syncs active jobs from the DB.
func (ps *PeriodicScheduler) UnregisterJob(_ string) error {
	return nil
}

// Start begins the periodic scheduler
func (ps *PeriodicScheduler) Start(ctx context.Context) error {
	ps.logger.Info(ctx, "Starting periodic scheduler")

	// Register system-level cron jobs before starting
	ps.registerSystemCrons(ctx)

	// Update nextExecutionAt metadata for active interval jobs
	if err := ps.loadActivePeriodicJobs(ctx); err != nil {
		ps.logger.WithError(ctx, err).Error("Failed to load active periodic jobs")
		// Don't fail startup, jobs can be synced on the next poll
	}

	if err := ps.scheduler.Start(); err != nil {
		return fmt.Errorf("failed to start scheduler: %w", err)
	}

	if ps.manager != nil {
		if err := ps.manager.Start(); err != nil {
			ps.scheduler.Shutdown()
			return fmt.Errorf("failed to start periodic task manager: %w", err)
		}
	}

	return nil
}

// registerSystemCrons registers system-level periodic tasks
func (ps *PeriodicScheduler) registerSystemCrons(ctx context.Context) {
	ps.registerProviderUsageSyncCron(ctx)
	ps.registerUpdateCheckCron(ctx)
	ps.registerCellHistoryPruneCron(ctx)
	ps.registerCRMSyncPollCron(ctx)
}

// registerCRMSyncPollCron registers the 15-minute HubSpot sync poll. Active in every edition: with
// no sync configs the run is a cheap no-op. Overlapping runs are guarded by the per-config lock.
func (ps *PeriodicScheduler) registerCRMSyncPollCron(ctx context.Context) {
	entryID, err := ps.scheduler.Register("*/15 * * * *", NewCRMSyncPollTask(),
		asynq.Queue("default"),
		asynq.TaskID("system:crm_sync_poll"),
	)
	if err != nil {
		if errors.Is(err, asynq.ErrTaskIDConflict) || strings.Contains(strings.ToLower(err.Error()), "task id") {
			ps.logger.WithError(ctx, err).Info("CRM sync poll cron already registered, skipping duplicate registration")
			return
		}
		ps.logger.WithError(ctx, err).Error("Failed to register CRM sync poll cron")
		return
	}
	ps.logger.WithFields(ctx, map[string]interface{}{"entry_id": entryID}).Info("CRM sync poll cron registered")
}

// registerCellHistoryPruneCron registers the daily cell history prune. Off when
// CELL_HISTORY_RETENTION_DAYS is 0: history is then kept forever.
func (ps *PeriodicScheduler) registerCellHistoryPruneCron(ctx context.Context) {
	if ps.config.CellHistoryRetentionDays <= 0 {
		ps.logger.Info(ctx, "Cell history retention is unlimited, skipping prune cron registration")
		return
	}
	entryID, err := ps.scheduler.Register("30 3 * * *", NewPruneCellHistoryTask(),
		asynq.Queue("default"),
		asynq.TaskID("system:prune_cell_history"),
	)
	if err != nil {
		if errors.Is(err, asynq.ErrTaskIDConflict) || strings.Contains(strings.ToLower(err.Error()), "task id") {
			ps.logger.WithError(ctx, err).Info("Cell history prune cron already registered, skipping duplicate registration")
			return
		}
		ps.logger.WithError(ctx, err).Error("Failed to register cell history prune cron")
		return
	}
	ps.logger.WithFields(ctx, map[string]interface{}{
		"entry_id":       entryID,
		"retention_days": ps.config.CellHistoryRetentionDays,
	}).Info("Cell history prune cron registered")
}

// registerUpdateCheckCron registers the daily update check. Self-host only; off when
// UPDATE_CHECK_ENABLED=false.
func (ps *PeriodicScheduler) registerUpdateCheckCron(ctx context.Context) {
	if !ps.config.UpdateCheckActive() {
		ps.logger.Info(ctx, "Update check disabled, skipping cron registration")
		return
	}
	entryID, err := ps.scheduler.Register("@every 24h", NewUpdateCheckTask(),
		asynq.Queue("default"),
		asynq.TaskID("system:update_check"),
	)
	if err != nil {
		if errors.Is(err, asynq.ErrTaskIDConflict) || strings.Contains(strings.ToLower(err.Error()), "task id") {
			ps.logger.WithError(ctx, err).Info("Update check cron already registered, skipping duplicate registration")
			return
		}
		ps.logger.WithError(ctx, err).Error("Failed to register update check cron")
		return
	}
	ps.logger.WithFields(ctx, map[string]interface{}{
		"entry_id": entryID,
		"interval": "24h",
	}).Info("Update check cron registered")
}

func (ps *PeriodicScheduler) registerProviderUsageSyncCron(ctx context.Context) {
	if !ps.config.ProviderSyncEnabled {
		ps.logger.Info(ctx, "Provider usage sync disabled, skipping cron registration")
		return
	}

	task, err := NewProviderUsageSyncTask()
	if err != nil {
		ps.logger.WithError(ctx, err).Error("Failed to create provider usage sync task")
		return
	}

	entryID, err := ps.scheduler.Register("@every 2h", task,
		asynq.Queue("default"),
		asynq.TaskID("system:provider_usage_sync"),
	)
	if err != nil {
		if errors.Is(err, asynq.ErrTaskIDConflict) || strings.Contains(strings.ToLower(err.Error()), "task id") {
			ps.logger.WithError(ctx, err).Info("Provider usage sync cron already registered, skipping duplicate registration")
			return
		}
		ps.logger.WithError(ctx, err).Error("Failed to register provider usage sync cron")
		return
	}

	ps.logger.WithFields(ctx, map[string]interface{}{
		"entry_id": entryID,
		"interval": "2h",
	}).Info("Provider usage sync cron registered")
}

// Stop gracefully shuts down the scheduler
func (ps *PeriodicScheduler) Stop() {
	if ps.manager != nil {
		ps.manager.Shutdown()
	}
	ps.scheduler.Shutdown()
}

// loadActivePeriodicJobs loads all active interval jobs and registers them
func (ps *PeriodicScheduler) loadActivePeriodicJobs(ctx context.Context) error {
	// Get all active interval jobs across all workspaces
	jobs, err := ps.repo.GetAllActivePeriodicJobs(ctx)
	if err != nil {
		return fmt.Errorf("failed to fetch periodic jobs: %w", err)
	}

	ps.logger.WithFields(ctx, map[string]interface{}{
		"job_count": len(jobs),
	}).Info("Loading active periodic jobs")

	for _, job := range jobs {
		// Get organization ID from workspace
		workspace, err := ps.repo.GetWorkspaceByID(ctx, job.WorkspaceID)
		if err != nil || workspace == nil {
			ps.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"scheduled_job_id": job.ID,
				"workspace_id":     job.WorkspaceID,
			}).Error("Failed to get workspace for periodic job")
			continue
		}

		entryID, err := ps.RegisterJob(&job, workspace.OrgID)
		if err != nil {
			ps.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"scheduled_job_id": job.ID,
			}).Error("Failed to register periodic job")
		} else {
			// Calculate next execution time (frontend sends cron in UTC)
			nextExecution, err := CalculateNextExecution(*job.CronExpression, "UTC", firstRunFrom(&job, time.Now()))
			if err != nil {
				// One bad row must not stop the rest from loading at startup.
				ps.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"scheduled_job_id": job.ID,
				}).Warn("Failed to calculate next execution time for scheduled job")
				continue
			}

			// Update job with next execution time and provider info
			provider := "asynq"
			updates := map[string]interface{}{
				"nextExecutionAt": nextExecution,
				"provider":        provider,
				"providerId":      entryID,
			}

			if err := ps.repo.UpdateScheduledJob(ctx, job.ID, updates); err != nil {
				ps.logger.WithError(ctx, err).Error("Failed to update scheduled job with next execution time")
			}
		}
	}

	return nil
}

// periodicTaskOpts are the enqueue options for every tick of a user schedule.
// No fixed TaskID: a failed tick sits in the retry/archive set under that id and
// every later tick would conflict with it. Unique dedupes the same tick enqueued by
// several backend replicas; the TTL stays under the 1 minute cron resolution so the
// next tick is never blocked. No retries: the next tick is the retry.
func periodicTaskOpts() []asynq.Option {
	return []asynq.Option{
		asynq.Queue("scheduled"),
		asynq.Unique(30 * time.Second),
		asynq.MaxRetry(0),
	}
}

// firstRunFrom is where to look for the next run: the start date when it is still
// ahead (one second before it, so a tick exactly on the start date counts), else now.
func firstRunFrom(job *models.ScheduledJob, now time.Time) time.Time {
	if job.StartDate != nil && job.StartDate.After(now) {
		return job.StartDate.Add(-time.Second)
	}
	return now
}

// CalculateNextExecution calculates the next execution time for a cron expression
func CalculateNextExecution(cronExpr string, timezone string, fromTime time.Time) (time.Time, error) {
	parser := cron.NewParser(
		cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow,
	)

	schedule, err := parser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid cron expression: %w", err)
	}

	next := schedule.Next(fromTime.UTC())

	return next.UTC(), nil
}
