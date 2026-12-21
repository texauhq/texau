package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetWorkbookMember returns the active WorkbookMember for (workbookID, userID), or nil if not found.
func (m *postgresRepositoryManager) GetWorkbookMember(ctx context.Context, workbookID, userID string) (*models.WorkbookMember, error) {
	var member models.WorkbookMember
	err := m.getDB(ctx).
		Where(`"workbookId" = ? AND "userId" = ? AND "deletedAt" IS NULL`, workbookID, userID).
		First(&member).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get workbook member: %w", err)
	}
	return &member, nil
}

// CountWorkbookMembers returns the number of active WorkbookMember rows for workbookID.
func (m *postgresRepositoryManager) CountWorkbookMembers(ctx context.Context, workbookID string) (int64, error) {
	var count int64
	err := m.getDB(ctx).
		Model(&models.WorkbookMember{}).
		Where(`"workbookId" = ? AND "deletedAt" IS NULL`, workbookID).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count workbook members: %w", err)
	}
	return count, nil
}

// ListWorkbookMembers returns all active WorkbookMember rows for workbookID in workspaceID.
func (m *postgresRepositoryManager) ListWorkbookMembers(ctx context.Context, workbookID, workspaceID string) ([]models.WorkbookMember, error) {
	var members []models.WorkbookMember
	err := m.getDB(ctx).
		Preload("User").
		Where(`"workbookId" = ? AND "workspaceId" = ? AND "deletedAt" IS NULL`, workbookID, workspaceID).
		Order(`"createdAt" ASC`).
		Find(&members).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list workbook members: %w", err)
	}
	return members, nil
}

// UpsertWorkbookMember inserts or updates the active WorkbookMember role for (workbookId, userId).
func (m *postgresRepositoryManager) UpsertWorkbookMember(ctx context.Context, member *models.WorkbookMember) error {
	if member == nil {
		return fmt.Errorf("workbook member is required")
	}
	return m.getDB(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "workbookId"},
				{Name: "userId"},
			},
			TargetWhere: clause.Where{
				Exprs: []clause.Expression{
					clause.Expr{SQL: `"deletedAt" IS NULL`},
				},
			},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"role":      member.Role,
				"updatedAt": time.Now().UTC(),
			}),
		}).
		Create(member).Error
}

// DeleteWorkbookMember soft-deletes the WorkbookMember for (workbookID, workspaceID, userID).
func (m *postgresRepositoryManager) DeleteWorkbookMember(ctx context.Context, workbookID, workspaceID, userID string) error {
	res := m.getDB(ctx).
		Where(`"workbookId" = ? AND "workspaceId" = ? AND "userId" = ? AND "deletedAt" IS NULL`, workbookID, workspaceID, userID).
		Delete(&models.WorkbookMember{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
