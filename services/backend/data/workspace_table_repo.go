package data

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func (m *postgresRepositoryManager) DeleteTablePermanently(ctx context.Context, tableID string) error {
	now := time.Now()
	if err := m.getDB(ctx).Model(&models.TableInstance{}).
		Where("\"id\" = ?", tableID).
		Update("deletedAt", now).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to permanently delete table")
		return fmt.Errorf("failed to permanently delete table: %w", err)
	}
	return nil
}

// GetWorkspaceByIDIncludingDeleted also returns soft-deleted workspaces.
func (m *postgresRepositoryManager) GetWorkspaceByIDIncludingDeleted(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	var workspace models.Workspace
	if err := m.getDB(ctx).Where("\"id\" = ?", workspaceID).First(&workspace).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("workspace not found: %s", workspaceID)
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace by ID")
		return nil, fmt.Errorf("failed to get workspace by ID: %w", err)
	}
	return &workspace, nil
}

func (m *postgresRepositoryManager) GetActiveTablesByWorkspaceID(ctx context.Context, workspaceID string) ([]models.TableInstance, error) {
	var tables []models.TableInstance
	if err := m.getDB(ctx).
		Select("id", "name", "\"updatedAt\"", "\"isReadOnly\"").
		Where("\"workspaceId\" = ? AND \"deletedAt\" IS NULL AND \"isReadOnly\" = ?", workspaceID, false).
		Order("\"updatedAt\" DESC").
		Find(&tables).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get active tables by workspace ID")
		return nil, fmt.Errorf("failed to get active tables: %w", err)
	}
	return tables, nil
}
