package data

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (m *postgresRepositoryManager) GetPlanByKey(ctx context.Context, planKey string) (*models.Plan, error) {
	var plan models.Plan
	if err := m.getDB(ctx).
		Where("\"key\" = ? AND \"isCurrent\" = ?", planKey, true).
		First(&plan).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get plan by key")
		return nil, fmt.Errorf("failed to get plan by key: %w", err)
	}
	return &plan, nil
}

func (m *postgresRepositoryManager) GetPlanByID(ctx context.Context, planID string, fields ...string) (*models.Plan, error) {
	var plan models.Plan
	query := m.getDB(ctx)
	if len(fields) > 0 {
		query = query.Select(fields)
	}
	if err := query.Where("\"id\" = ?", planID).First(&plan).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get plan by ID")
		return nil, fmt.Errorf("failed to get plan by ID: %w", err)
	}
	return &plan, nil
}

// ─── Workspace entitlements ───────────────────────────────────────────────────

// workspaceEntitlementUpsertColumns lists every WorkspaceEntitlement column overwritten on plan change.
var workspaceEntitlementUpsertColumns = []string{
	"totalLiveTables", "totalDraftTables", "rowsPerTable", "totalMembers",
	"integrationsStandard", "integrationsPremium",
	"crmSyncDirection", "crmSyncSchedule", "outboundSyncDirection",
	"webhooksEnabled", "webhookCreditCost",
	"httpApiEnabled", "httpApiCreditCost",
	"schedulingInterval", "minIntervalSeconds", "maxConcurrentSchedules",
	"aiModelsStandard", "aiModelsPremium",
	"enrichmentsStandard", "enrichmentsPremium",
	"supportLevel", "migrationSupport",
	"maxWorkbooks", "maxTotalTables", "maxWorkspaceRows", "maxWorkspaceDbBytes",
	"maxCellPayloadBytes", "maxColumnsPerTable", "maxProcessorColumnsPerTable",
	"monthlyCellRunsLimit", "scheduledRunsPerMonth",
	"maxWebhooks", "webhookEndpointRps", "webhookWorkspaceRps",
	"webhookMaxPayloadBytes", "webhookEventsPerMonth",
	"webhookRetentionDays", "rawLogRetentionDays",
	"maxIntegrations", "maxConcurrentTableRuns", "maxConcurrentSse",
	"maxFileUploadBytes", "maxWorkspaceStorageBytes",
	"sourcePlanId", "planKey", "snapshotAt", "addons", "updatedAt",
}

func (m *postgresRepositoryManager) UpsertWorkspaceEntitlement(ctx context.Context, entitlement *models.WorkspaceEntitlement) error {
	if err := m.getDB(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "workspaceId"}},
			DoUpdates: clause.AssignmentColumns(workspaceEntitlementUpsertColumns),
		}).
		Create(entitlement).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to upsert workspace entitlement")
		return fmt.Errorf("failed to upsert workspace entitlement: %w", err)
	}
	return nil
}

// ─── Subscriptions ────────────────────────────────────────────────────────────

func (m *postgresRepositoryManager) CreateSubscription(ctx context.Context, subscription *models.Subscription) error {
	if err := m.getDB(ctx).Create(subscription).Error; err != nil {
		if !strings.Contains(err.Error(), "23505") {
			m.logger.WithError(ctx, err).Error("Failed to create subscription")
		}
		return fmt.Errorf("failed to create subscription: %w", err)
	}
	return nil
}

// FindSubscriptionByWorkspaceID returns (nil, nil) when the workspace has no subscription
func (m *postgresRepositoryManager) FindSubscriptionByWorkspaceID(ctx context.Context, workspaceID string) (*models.Subscription, error) {
	var subscription models.Subscription
	if err := m.getDB(ctx).
		Where("\"workspaceId\" = ?", workspaceID).
		First(&subscription).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get subscription by workspace ID")
		return nil, fmt.Errorf("failed to get subscription by workspace ID: %w", err)
	}
	return &subscription, nil
}

// GetSubscriptionByWorkspaceID returns an error when the workspace has no subscription.
// Use FindSubscriptionByWorkspaceID when "no subscription" is a normal case.
func (m *postgresRepositoryManager) GetSubscriptionByWorkspaceID(ctx context.Context, workspaceID string) (*models.Subscription, error) {
	subscription, err := m.FindSubscriptionByWorkspaceID(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if subscription == nil {
		return nil, fmt.Errorf("failed to get subscription by workspace ID: %w", gorm.ErrRecordNotFound)
	}
	return subscription, nil
}

func (m *postgresRepositoryManager) GetAllCurrentPlans(ctx context.Context) ([]models.Plan, error) {
	var plans []models.Plan
	if err := m.getDB(ctx).Where("\"isCurrent\" = ?", true).Find(&plans).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get current plans")
		return nil, fmt.Errorf("failed to get current plans: %w", err)
	}
	return plans, nil
}
