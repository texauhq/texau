package data

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== WORKSPACE ENTITLEMENT OPERATIONS ====================

// GetWorkspaceEntitlement retrieves the entitlement configuration for a workspace
func (m *postgresRepositoryManager) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	var entitlement models.WorkspaceEntitlement

	q := m.getDB(ctx).Where("\"workspaceId\" = ?", workspaceID)

	// When called inside a transaction, lock entitlement row so concurrent seat-claim
	// operations serialize on the same workspace.
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	if err := q.First(&entitlement).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("workspace entitlement not found for workspace: %s: %w", workspaceID, gorm.ErrRecordNotFound)
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace entitlement")
		return nil, fmt.Errorf("failed to get workspace entitlement: %w", err)
	}
	return &entitlement, nil
}

// GetWorkspaceIDsWithFreeSeat returns those of the given workspaces that have a seat left after
// their members and open invites. No limit means there always is one. It takes no lock, so a join
// must still check the seat under the entitlement lock.
func (m *postgresRepositoryManager) GetWorkspaceIDsWithFreeSeat(ctx context.Context, workspaceIDs []string) ([]string, error) {
	var ids []string
	if len(workspaceIDs) == 0 {
		return ids, nil
	}
	if err := m.getDB(ctx).Raw(`
		SELECT e."workspaceId"
		FROM "WorkspaceEntitlement" e
		CROSS JOIN LATERAL (
			SELECT (SELECT count(*) FROM "WorkspaceMember" wm
			         WHERE wm."workspaceId" = e."workspaceId" AND wm."deletedAt" IS NULL)
			     + (SELECT count(*) FROM "WorkspaceInvite" i
			         WHERE i."workspaceId" = e."workspaceId" AND i."acceptedAt" IS NULL
			           AND i."deletedAt" IS NULL AND i."expiresAt" > NOW()) AS used
		) seats
		WHERE e."workspaceId" IN ?
		  AND (e."totalMembers" IS NULL OR seats.used < e."totalMembers")`, workspaceIDs).
		Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("failed to list workspaces with a free seat: %w", err)
	}
	return ids, nil
}

// GetWorkspaceMemberCount returns the count of active members in a workspace
// GetWorkspaceMemberCounts counts members per workspace in one query. Workspaces with no
// members are absent from the map.
func (m *postgresRepositoryManager) GetWorkspaceMemberCounts(ctx context.Context, workspaceIDs []string) (map[string]int, error) {
	counts := make(map[string]int, len(workspaceIDs))
	if len(workspaceIDs) == 0 {
		return counts, nil
	}
	var rows []struct {
		WorkspaceID string `gorm:"column:workspaceId"`
		Count       int    `gorm:"column:count"`
	}
	if err := m.getDB(ctx).
		Model(&models.WorkspaceMember{}).
		Select("\"workspaceId\", COUNT(*) AS count").
		Where("\"workspaceId\" IN ?", workspaceIDs).
		Group("\"workspaceId\"").
		Scan(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count workspace members")
		return nil, fmt.Errorf("failed to count workspace members: %w", err)
	}
	for _, r := range rows {
		counts[r.WorkspaceID] = r.Count
	}
	return counts, nil
}

func (m *postgresRepositoryManager) GetWorkspaceMemberCount(ctx context.Context, workspaceID string) (int, error) {
	var count int64
	if err := m.getDB(ctx).
		Model(&models.WorkspaceMember{}).
		Where("\"workspaceId\" = ?", workspaceID).
		Count(&count).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count workspace members")
		return 0, fmt.Errorf("failed to count workspace members: %w", err)
	}
	return int(count), nil
}

// GetWorkspaceActiveTableCount returns the count of active (live) tables in a workspace
func (m *postgresRepositoryManager) GetWorkspaceActiveTableCount(ctx context.Context, workspaceID string) (int, error) {
	var count int64
	if err := m.db.WithContext(ctx).
		Model(&models.TableInstance{}).
		Where("\"workspaceId\" = ? AND \"deletedAt\" IS NULL AND \"isActive\" = ? AND \"isPreview\" = ?", workspaceID, true, false).
		Count(&count).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count active tables")
		return 0, fmt.Errorf("failed to count active tables: %w", err)
	}
	return int(count), nil
}

// CreateWorkspaceEntitlement inserts a new entitlement record for a workspace
func (m *postgresRepositoryManager) CreateWorkspaceEntitlement(ctx context.Context, entitlement *models.WorkspaceEntitlement) error {
	if err := m.getDB(ctx).Create(entitlement).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create workspace entitlement")
		return fmt.Errorf("failed to create workspace entitlement: %w", err)
	}
	return nil
}

// UpdateWorkspaceEntitlement updates specific fields of the entitlement for a workspace
func (m *postgresRepositoryManager) UpdateWorkspaceEntitlement(ctx context.Context, workspaceID string, updates map[string]interface{}) error {
	if err := m.db.WithContext(ctx).
		Model(&models.WorkspaceEntitlement{}).
		Where("\"workspaceId\" = ?", workspaceID).
		Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update workspace entitlement")
		return fmt.Errorf("failed to update workspace entitlement: %w", err)
	}
	return nil
}

// GetPlanWorkspaceEntitlement retrieves the entitlement template for a plan
func (m *postgresRepositoryManager) GetPlanWorkspaceEntitlement(ctx context.Context, planID string) (*models.PlanWorkspaceEntitlement, error) {
	var entitlement models.PlanWorkspaceEntitlement
	if err := m.getDB(ctx).
		Where("\"planId\" = ?", planID).
		First(&entitlement).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("plan entitlement not found for plan: %s", planID)
		}
		m.logger.WithError(ctx, err).Error("Failed to get plan entitlement")
		return nil, fmt.Errorf("failed to get plan entitlement: %w", err)
	}
	return &entitlement, nil
}
