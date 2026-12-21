package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"gorm.io/gorm"
)

const selfHostPlanKey = "self_host_plan"

// ensureSelfHostSubscription gives a workspace the unlimited self-host plan.
// It is idempotent: an existing subscription is returned unchanged. The plan row
// comes from db/seeds/0008_self_host_plan.sql; without that seed this returns an error.
func (s *service) ensureSelfHostSubscription(ctx context.Context, workspaceID string) (*models.Subscription, error) {
	existing, err := s.repo.FindSubscriptionByWorkspaceID(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("find subscription for workspace %s: %w", workspaceID, err)
	}
	if existing != nil {
		if err := s.repairMissingSelfHostEntitlement(ctx, workspaceID, existing); err != nil {
			return nil, err
		}
		return existing, nil
	}

	plan, err := s.repo.GetPlanByKey(ctx, selfHostPlanKey)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("get self_host_plan: %w", err)
	}
	if err != nil || plan == nil {
		return nil, fmt.Errorf("self_host_plan not found: apply db/seeds/0008_self_host_plan.sql")
	}

	now := time.Now()
	sub := &models.Subscription{
		WorkspaceId:        workspaceID,
		PlanId:             &plan.ID,
		Status:             "active",
		CurrentPeriodStart: &now,
		Term:               models.SubscriptionTermMonthly,
	}
	if err := s.repo.CreateSubscription(ctx, sub); err != nil {
		return nil, fmt.Errorf("create self-host subscription: %w", err)
	}
	if err := s.repo.UpdateWorkspace(ctx, workspaceID, map[string]interface{}{"subscriptionId": sub.ID}); err != nil {
		return nil, fmt.Errorf("link self-host subscription: %w", err)
	}
	if err := s.createSelfHostEntitlementSnapshot(ctx, workspaceID, plan.ID); err != nil {
		return nil, fmt.Errorf("create self-host entitlement snapshot: %w", err)
	}
	return sub, nil
}

// repairMissingSelfHostEntitlement creates the snapshot when a subscription exists
// but the insert failed on a database that was missing planKey. A later call used
// to return the subscription and never retry.
func (s *service) repairMissingSelfHostEntitlement(ctx context.Context, workspaceID string, existing *models.Subscription) error {
	ent, err := s.repo.GetWorkspaceEntitlement(ctx, workspaceID)
	if err == nil && ent != nil {
		return nil
	}
	if err != nil && !strings.Contains(err.Error(), "not found") {
		return fmt.Errorf("get workspace entitlement: %w", err)
	}
	planID := ""
	if existing != nil && existing.PlanId != nil {
		planID = *existing.PlanId
	}
	if planID == "" {
		plan, planErr := s.repo.GetPlanByKey(ctx, selfHostPlanKey)
		if planErr != nil || plan == nil {
			return fmt.Errorf("self_host_plan not found: apply db/seeds/0008_self_host_plan.sql")
		}
		planID = plan.ID
	}
	if err := s.createSelfHostEntitlementSnapshot(ctx, workspaceID, planID); err != nil {
		return fmt.Errorf("repair self-host entitlement snapshot: %w", err)
	}
	return nil
}

func (s *service) createSelfHostEntitlementSnapshot(ctx context.Context, workspaceID, planID string) error {
	ent, err := s.buildEntitlementSnapshot(ctx, workspaceID, planID)
	if err != nil {
		return err
	}
	return s.saveEntitlementSnapshot(ctx, ent)
}

func (s *service) buildEntitlementSnapshot(ctx context.Context, workspaceID, planID string) (*models.WorkspaceEntitlement, error) {
	planEnt, err := s.repo.GetPlanWorkspaceEntitlement(ctx, planID)
	if err != nil || planEnt == nil {
		return nil, fmt.Errorf("plan workspace entitlement not found for plan %s", planID)
	}

	planKey := ""
	if plan, pErr := s.repo.GetPlanByID(ctx, planID, "id", "key"); pErr == nil && plan != nil {
		planKey = plan.Key
	}

	return workspaceEntitlementFromPlan(workspaceID, planID, planKey, planEnt), nil

}

func (s *service) saveEntitlementSnapshot(ctx context.Context, wsEnt *models.WorkspaceEntitlement) error {
	if err := s.repo.UpsertWorkspaceEntitlement(ctx, wsEnt); err != nil {
		return err
	}
	s.invalidateWorkspaceWebhookLimitsCache(ctx, wsEnt.WorkspaceID)
	return nil
}

// workspaceEntitlementFromPlan copies a plan's entitlement template into a workspace snapshot.
// The plan template has no draft-tables field, so the draft cap starts equal to the live cap.
func workspaceEntitlementFromPlan(workspaceID, planID, planKey string, planEnt *models.PlanWorkspaceEntitlement) *models.WorkspaceEntitlement {
	return &models.WorkspaceEntitlement{
		WorkspaceID:                 workspaceID,
		TotalLiveTables:             planEnt.TotalLiveTables,
		TotalDraftTables:            planEnt.TotalLiveTables,
		RowsPerTable:                planEnt.RowsPerTable,
		TotalMembers:                planEnt.TotalMembers,
		IntegrationsStandard:        planEnt.IntegrationsStandard,
		IntegrationsPremium:         planEnt.IntegrationsPremium,
		CrmSyncDirection:            planEnt.CrmSyncDirection,
		CrmSyncSchedule:             planEnt.CrmSyncSchedule,
		OutboundSyncDirection:       planEnt.OutboundSyncDirection,
		WebhooksEnabled:             planEnt.WebhooksEnabled,
		WebhookCreditCost:           planEnt.WebhookCreditCost,
		HTTPAPIEnabled:              planEnt.HTTPAPIEnabled,
		HTTPAPICreditCost:           planEnt.HTTPAPICreditCost,
		SchedulingInterval:          planEnt.SchedulingInterval,
		MinIntervalSeconds:          planEnt.MinIntervalSeconds,
		MaxConcurrentSchedules:      planEnt.MaxConcurrentSchedules,
		AIModelsStandard:            planEnt.AIModelsStandard,
		AIModelsPremium:             planEnt.AIModelsPremium,
		EnrichmentsStandard:         planEnt.EnrichmentsStandard,
		EnrichmentsPremium:          planEnt.EnrichmentsPremium,
		SupportLevel:                planEnt.SupportLevel,
		MigrationSupport:            planEnt.MigrationSupport,
		MaxWorkbooks:                planEnt.MaxWorkbooks,
		MaxTotalTables:              planEnt.MaxTotalTables,
		MaxWorkspaceRows:            planEnt.MaxWorkspaceRows,
		MaxWorkspaceDbBytes:         planEnt.MaxWorkspaceDbBytes,
		MaxCellPayloadBytes:         planEnt.MaxCellPayloadBytes,
		MaxColumnsPerTable:          planEnt.MaxColumnsPerTable,
		MaxProcessorColumnsPerTable: planEnt.MaxProcessorColumnsPerTable,
		MonthlyCellRunsLimit:        planEnt.MonthlyCellRunsLimit,
		ScheduledRunsPerMonth:       planEnt.ScheduledRunsPerMonth,
		MaxWebhooks:                 planEnt.MaxWebhooks,
		WebhookEndpointRps:          planEnt.WebhookEndpointRps,
		WebhookWorkspaceRps:         planEnt.WebhookWorkspaceRps,
		WebhookMaxPayloadBytes:      planEnt.WebhookMaxPayloadBytes,
		WebhookEventsPerMonth:       planEnt.WebhookEventsPerMonth,
		WebhookRetentionDays:        planEnt.WebhookRetentionDays,
		RawLogRetentionDays:         planEnt.RawLogRetentionDays,
		MaxIntegrations:             planEnt.MaxIntegrations,
		MaxConcurrentTableRuns:      planEnt.MaxConcurrentTableRuns,
		MaxConcurrentSse:            planEnt.MaxConcurrentSse,
		MaxFileUploadBytes:          planEnt.MaxFileUploadBytes,
		MaxWorkspaceStorageBytes:    planEnt.MaxWorkspaceStorageBytes,
		SourcePlanID:                &planID,
		PlanKey:                     planKey,
		SnapshotAt:                  time.Now(),
	}
}

func (s *service) GetSubscriptionStatus(ctx context.Context, workspaceID string) (*responses.SubscriptionStatusResponse, error) {
	sub, err := s.repo.FindSubscriptionByWorkspaceID(ctx, workspaceID)
	if err != nil || sub == nil {
		return nil, fmt.Errorf("subscription not found for workspace %s", workspaceID)
	}

	resp := &responses.SubscriptionStatusResponse{
		Status: sub.Status,
		Term:   string(sub.Term),
	}

	// Plan info with description
	if sub.PlanId != nil {
		plan, err := s.repo.GetPlanByID(ctx, *sub.PlanId)
		if err == nil && plan != nil {
			desc := ""
			if plan.Description != nil {
				desc = *plan.Description
			}
			resp.Plan = &responses.SubscriptionPlanInfo{
				Key:         plan.Key,
				Title:       plan.Title,
				Description: desc,
			}
		}
	}

	// Entitlements
	ent, err := s.repo.GetWorkspaceEntitlement(ctx, workspaceID)
	if err == nil && ent != nil {
		resp.Entitlements = ent
	}

	return resp, nil
}
