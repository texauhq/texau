package data

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== SCHEDULED JOB OPERATIONS ====================

func (m *postgresRepositoryManager) CreateScheduledJob(ctx context.Context, job *models.ScheduledJob) error {
	if err := m.getDB(ctx).Create(job).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create scheduled job")
		return fmt.Errorf("failed to create scheduled job: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetScheduledJobByID(ctx context.Context, scheduledJobID string) (*models.ScheduledJob, error) {
	var job models.ScheduledJob
	if err := m.db.WithContext(ctx).
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Where("id = ? AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?", scheduledJobID, false).
		First(&job).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("scheduled job not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get scheduled job by ID")
		return nil, fmt.Errorf("failed to get scheduled job: %w", err)
	}
	return &job, nil
}

func (m *postgresRepositoryManager) GetScheduledJobByIDAndWorkspace(ctx context.Context, scheduledJobID string, workspaceID string) (*models.ScheduledJob, error) {
	var job models.ScheduledJob
	if err := m.db.WithContext(ctx).
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Preload("TableInstance").
		Where("id = ? AND \"workspaceId\" = ? AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?", scheduledJobID, workspaceID, false).
		First(&job).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("scheduled job not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get scheduled job by ID and workspace")
		return nil, fmt.Errorf("failed to get scheduled job: %w", err)
	}
	return &job, nil
}

func (m *postgresRepositoryManager) GetScheduledJobsByWorkspace(ctx context.Context, workspaceID string, page int, limit int, tableInstanceID string, status models.ScheduledJobStatus, mode models.ScheduledJobMode) ([]models.ScheduledJob, int, error) {
	var jobs []models.ScheduledJob
	var total int64

	offset := (page - 1) * limit

	query := m.db.WithContext(ctx).Model(&models.ScheduledJob{}).
		Where("\"workspaceId\" = ? AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?", workspaceID, false)

	// Apply optional filters
	if tableInstanceID != "" {
		query = query.Where("\"tableInstanceId\" = ?", tableInstanceID)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if mode != "" {
		query = query.Where("mode = ?", mode)
	}

	// Get total count
	if err := query.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count scheduled jobs")
		return nil, 0, fmt.Errorf("failed to count scheduled jobs: %w", err)
	}

	// Get paginated results
	if err := query.
		Preload("TableInstance").
		Order("\"createdAt\" DESC").
		Offset(offset).
		Limit(limit).
		Find(&jobs).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get scheduled jobs")
		return nil, 0, fmt.Errorf("failed to get scheduled jobs: %w", err)
	}

	return jobs, int(total), nil
}

func (m *postgresRepositoryManager) UpdateScheduledJob(ctx context.Context, scheduledJobID string, updates map[string]interface{}) error {
	// Rely on GORM's autoUpdateTime for updatedAt

	if err := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Where("id = ?", scheduledJobID).
		Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update scheduled job")
		return fmt.Errorf("failed to update scheduled job: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) UpdateRunningScheduledJob(ctx context.Context, scheduledJobID string, lastExecutionAt time.Time, updates map[string]interface{}) (bool, error) {
	res := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Where(`id = ? AND "lastExecutionStatus" = ? AND "lastExecutionAt" = ?`, scheduledJobID, models.JobStatusRunning, lastExecutionAt).
		Updates(updates)
	if res.Error != nil {
		return false, fmt.Errorf("failed to update running scheduled job: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

func (m *postgresRepositoryManager) ClaimScheduledJobRun(ctx context.Context, scheduledJobID string, tickStart, startTime time.Time) (bool, error) {
	res := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Where(`id = ? AND ("lastExecutionAt" IS NULL OR "lastExecutionAt" < ?)`, scheduledJobID, tickStart).
		Updates(map[string]interface{}{
			"lastExecutionAt":     startTime,
			"lastExecutionStatus": models.JobStatusRunning,
			"errorMsg":            nil,
		})
	if res.Error != nil {
		return false, fmt.Errorf("failed to claim scheduled job run: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

// GetScheduledJobsByTableID retrieves all scheduled jobs for a specific table
func (m *postgresRepositoryManager) GetScheduledJobsByTableID(ctx context.Context, tableInstanceID string) ([]models.ScheduledJob, error) {
	var jobs []models.ScheduledJob

	if err := m.db.WithContext(ctx).
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?", tableInstanceID, false).
		Find(&jobs).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get scheduled jobs by table ID")
		return nil, fmt.Errorf("failed to get scheduled jobs by table ID: %w", err)
	}

	return jobs, nil
}

func (m *postgresRepositoryManager) DeleteScheduledJob(ctx context.Context, scheduledJobID string) error {
	now := time.Now()
	updates := map[string]interface{}{
		"deletedAt": now,
		"isDeleted": true,
	}
	if err := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Where("id = ?", scheduledJobID).
		Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete scheduled job")
		return fmt.Errorf("failed to delete scheduled job: %w", err)
	}
	return nil
}

// GetAllActivePeriodicJobs fetches all active interval jobs across all workspaces
// Used by the scheduler to load jobs on startup
func (m *postgresRepositoryManager) GetAllActivePeriodicJobs(ctx context.Context) ([]models.ScheduledJob, error) {
	var jobs []models.ScheduledJob

	if err := m.db.WithContext(ctx).
		Where("status = ? AND mode = ? AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?",
			models.ScheduledJobStatusActive, models.ScheduledJobModeInterval, false).
		Find(&jobs).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get all active periodic jobs")
		return nil, fmt.Errorf("failed to get active periodic jobs: %w", err)
	}

	return jobs, nil
}

// ScheduledJobExistsByNameAndWorkspace checks if a live (active or paused) scheduled job with
// the given name exists in the workspace. Finished schedules don't hold their name, so a table
// whose schedule completed can get a new one under the default "<table>-schedule" name.
func (m *postgresRepositoryManager) ScheduledJobExistsByNameAndWorkspace(ctx context.Context, name string, workspaceID string) (bool, error) {
	var count int64

	err := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Where("name = ? AND \"workspaceId\" = ? AND status IN (?, ?) AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?",
			name, workspaceID, models.ScheduledJobStatusActive, models.ScheduledJobStatusPaused, false).
		Count(&count).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to check scheduled job name uniqueness")
		return false, fmt.Errorf("failed to check scheduled job name uniqueness: %w", err)
	}

	return count > 0, nil
}

// GetActiveScheduledJobByTableID checks if a table already has an active or paused scheduled job
func (m *postgresRepositoryManager) GetActiveScheduledJobByTableID(ctx context.Context, tableInstanceID string) (*models.ScheduledJob, error) {
	var job models.ScheduledJob

	err := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Where("\"tableInstanceId\" = ? AND status IN (?, ?) AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?",
			tableInstanceID, models.ScheduledJobStatusActive, models.ScheduledJobStatusPaused, false).
		First(&job).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get active scheduled job by table ID")
		return nil, fmt.Errorf("failed to get active scheduled job by table ID: %w", err)
	}

	return &job, nil
}

// GetWorkspaceActiveScheduleCount returns the count of active or paused scheduled jobs in a workspace
func (m *postgresRepositoryManager) GetWorkspaceActiveScheduleCount(ctx context.Context, workspaceID string) (int, error) {
	var count int64
	if err := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Where("\"workspaceId\" = ? AND status IN (?, ?) AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?",
			workspaceID, models.ScheduledJobStatusActive, models.ScheduledJobStatusPaused, false).
		Count(&count).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count active scheduled jobs")
		return 0, fmt.Errorf("failed to count active scheduled jobs: %w", err)
	}
	return int(count), nil
}

// GetSchedulerStatusByTableIDs checks which tables have active or paused scheduled jobs (batch operation)
func (m *postgresRepositoryManager) GetSchedulerStatusByTableIDs(ctx context.Context, tableInstanceIDs []string) (map[string]bool, error) {
	if len(tableInstanceIDs) == 0 {
		return make(map[string]bool), nil
	}

	// Query to get distinct table IDs that have active/paused schedulers
	var results []struct {
		TableInstanceID string `gorm:"column:tableInstanceId"`
	}

	err := m.db.WithContext(ctx).
		Model(&models.ScheduledJob{}).
		Select("DISTINCT \"tableInstanceId\"").
		Where("\"tableInstanceId\" IN ? AND status IN (?, ?) AND \"deletedAt\" IS NULL AND \"isDeleted\" = ?",
			tableInstanceIDs, models.ScheduledJobStatusActive, models.ScheduledJobStatusPaused, false).
		Find(&results).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get scheduler status by table IDs")
		return nil, fmt.Errorf("failed to get scheduler status: %w", err)
	}

	// Build map with results
	statusMap := make(map[string]bool, len(tableInstanceIDs))
	for _, id := range tableInstanceIDs {
		statusMap[id] = false
	}
	for _, result := range results {
		statusMap[result.TableInstanceID] = true
	}

	return statusMap, nil
}
