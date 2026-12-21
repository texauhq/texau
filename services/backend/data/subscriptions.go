package data

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func (m *postgresRepositoryManager) GetSubscriptionsByWorkspaceIDs(ctx context.Context, ids []string) (map[string]*models.Subscription, error) {
	result := make(map[string]*models.Subscription)
	if len(ids) == 0 {
		return result, nil
	}
	var rows []*models.Subscription
	if err := m.getDB(ctx).Where(`"workspaceId" IN ?`, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to get subscriptions by workspace IDs: %w", err)
	}
	for _, row := range rows {
		result[row.WorkspaceId] = row
	}
	return result, nil
}

func (m *postgresRepositoryManager) GetPlanWorkspaceEntitlementsByPlanIDs(ctx context.Context, ids []string) (map[string]*models.PlanWorkspaceEntitlement, error) {
	result := make(map[string]*models.PlanWorkspaceEntitlement)
	if len(ids) == 0 {
		return result, nil
	}
	var rows []*models.PlanWorkspaceEntitlement
	if err := m.getDB(ctx).Where(`"planId" IN ?`, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to get plan entitlements by plan IDs: %w", err)
	}
	for _, row := range rows {
		result[row.PlanID] = row
	}
	return result, nil
}
