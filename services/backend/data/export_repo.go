package data

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// CreateExportCSVJob creates a new export job record
func (m *postgresRepositoryManager) CreateExportCSVJob(ctx context.Context, job *models.ExportCSVJob) error {
	return m.db.WithContext(ctx).Create(job).Error
}

// GetExportCSVJobByID retrieves an export job by ID with workspace validation
func (m *postgresRepositoryManager) GetExportCSVJobByID(ctx context.Context, exportID, workspaceID string) (*models.ExportCSVJob, error) {
	var job models.ExportCSVJob
	err := m.db.WithContext(ctx).
		Where("id = ? AND \"workspaceId\" = ?", exportID, workspaceID).
		First(&job).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// UpdateExportCSVJob performs a generic update on an export job with custom fields and workspace validation
func (m *postgresRepositoryManager) UpdateExportCSVJob(ctx context.Context, exportID, workspaceID string, updates map[string]interface{}) error {
	// Always update the updatedAt timestamp
	updates["updatedAt"] = time.Now()

	return m.db.WithContext(ctx).
		Model(&models.ExportCSVJob{}).
		Where("id = ? AND \"workspaceId\" = ?", exportID, workspaceID).
		Updates(updates).Error
}

// UpdateExportCSVJobProgress updates the progress count using a monotonic (always-increasing) pattern
// This prevents out-of-order concurrent updates from causing the count to move backwards
func (m *postgresRepositoryManager) UpdateExportCSVJobProgress(ctx context.Context, exportID, workspaceID string, processedCount int) error {
	return m.db.WithContext(ctx).
		Model(&models.ExportCSVJob{}).
		Where("id = ? AND \"workspaceId\" = ?", exportID, workspaceID).
		Where("\"recordsExportedCount\" < ?", processedCount).
		Updates(map[string]interface{}{
			"recordsExportedCount": processedCount,
			"updatedAt":            time.Now(),
		}).Error
}
