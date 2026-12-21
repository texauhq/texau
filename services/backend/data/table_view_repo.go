package data

import (
	"context"
	"errors"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== TABLE VIEW OPERATIONS ====================

// ErrTableNotFound lets callers distinguish a missing table from a database failure.
var ErrTableNotFound = errors.New("table not found")

// LockTableForUpdate takes a row lock on the TableInstance and returns it (views included).
// It must be called inside a transaction: view mutations are read-modify-write of the
// views array, so concurrent writers must serialize on this row or updates are lost.
func (m *postgresRepositoryManager) LockTableForUpdate(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	var table models.TableInstance
	query := m.getDB(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND \"deletedAt\" IS NULL", id)

	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}

	if err := query.First(&table).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTableNotFound
		}
		m.logger.WithError(ctx, err).Error("Failed to lock table for update")
		return nil, fmt.Errorf("failed to lock table for update: %w", err)
	}
	return &table, nil
}

// UpdateTableViews replaces the saved views array on a table.
func (m *postgresRepositoryManager) UpdateTableViews(ctx context.Context, id string, workspaceID string, views models.TableViewList) error {
	query := m.getDB(ctx).Model(&models.TableInstance{}).Where("id = ?", id)

	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}

	if err := query.Update("views", views).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update table views")
		return fmt.Errorf("failed to update table views: %w", err)
	}
	return nil
}
