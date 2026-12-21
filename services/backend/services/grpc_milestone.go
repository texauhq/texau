package services

import (
	"context"
	"encoding/json"
	"fmt"

	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type MilestoneResult struct {
	Success        bool
	AlreadyAwarded bool
	CreditsAwarded int32
	Message        string
}

type ProgressMilestone struct {
	AwardedMilestones []string `json:"awarded_milestones,omitempty"`
}

// MilestoneConfig holds the configuration for a single milestone
type MilestoneConfig struct {
	Name        string
	DisplayName string
	Description string
	Credits     int32
}

// getAllMilestoneConfigs returns all milestone configurations
// This is the single source of truth for milestone types, descriptions, and credits
// Milestones are returned in the desired display order
func getAllMilestoneConfigs() []MilestoneConfig {
	return []MilestoneConfig{
		{
			Name:        "MILESTONE_TYPE_RUN_TABLE_WATERFALL",
			DisplayName: "Run Table with Waterfall",
			Description: "Run a table with at least one waterfall group and 75+ rows",
			Credits:     50_000, // 50 credits in milicredits
		},
		{
			Name:        "MILESTONE_TYPE_SAVE_TABLE_TEMPLATE",
			DisplayName: "Save Table as a Template",
			Description: "Save a table as a template with at least 2 action columns",
			Credits:     50_000, // 50 credits in milicredits
		},
		{
			Name:        "MILESTONE_TYPE_RUN_TABLE_WEBHOOK",
			DisplayName: "Run Table with Webhook",
			Description: "Run a table with at least one webhook column and 100+ rows",
			Credits:     50_000, // 50 credits in milicredits
		},
		{
			Name:        "MILESTONE_TYPE_RUN_TABLE_SCHEDULER",
			DisplayName: "Run Table with Scheduler",
			Description: "Run a table using a scheduler with 100+ rows",
			Credits:     50_000, // 50 credits in milicredits
		},
		{
			Name:        "MILESTONE_TYPE_IMPORT_CRM_DATA",
			DisplayName: "Import CRM Data",
			Description: "Import at least 100 rows of data into a table",
			Credits:     100_000, // 100 credits in milicredits
		},
	}
}

func getMilestoneCredits(milestoneType pb.MilestoneType) (int32, bool) {
	creditsMap := map[pb.MilestoneType]int32{
		pb.MilestoneType_MILESTONE_TYPE_IMPORT_CRM_DATA:     100_000, // 100 credits in milicredits
		pb.MilestoneType_MILESTONE_TYPE_RUN_TABLE_WATERFALL: 50_000,  // 50 credits in milicredits
		pb.MilestoneType_MILESTONE_TYPE_RUN_TABLE_WEBHOOK:   50_000,  // 50 credits in milicredits
		pb.MilestoneType_MILESTONE_TYPE_RUN_TABLE_SCHEDULER: 50_000,  // 50 credits in milicredits
		pb.MilestoneType_MILESTONE_TYPE_SAVE_TABLE_TEMPLATE: 50_000,  // 50 credits in milicredits
	}
	credits, ok := creditsMap[milestoneType]
	return credits, ok
}

func (s *service) CheckAndAwardMilestone(ctx context.Context, workspaceID string, milestoneType string, metadata map[string]string) (*MilestoneResult, error) {
	s.logger.Infof(ctx, "gRPC call: CheckAndAwardMilestone - workspace_id=%s, milestone_type=%s", workspaceID, milestoneType)

	if workspaceID == "" {
		return nil, fmt.Errorf("workspace_id is required")
	}
	if milestoneType == "" {
		return nil, fmt.Errorf("milestone_type is required")
	}

	_, ok := pb.MilestoneType_value[milestoneType]
	if !ok {
		return nil, fmt.Errorf("unknown milestone type: %s", milestoneType)
	}
	var credits int32
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}

	settingsMap := workspace.Settings
	if settingsMap == nil {
		settingsMap = make(map[string]interface{})
	}

	var progressMilestone ProgressMilestone
	if pm, ok := settingsMap["progress_milestone"].(map[string]interface{}); ok {
		pmBytes, _ := json.Marshal(pm)
		if err := json.Unmarshal(pmBytes, &progressMilestone); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to unmarshal progress milestone")
		}
	}

	if progressMilestone.AwardedMilestones == nil {
		progressMilestone.AwardedMilestones = []string{}
	}

	for _, awarded := range progressMilestone.AwardedMilestones {
		if awarded == milestoneType {
			s.logger.Infof(ctx, "Milestone %s already awarded for workspace %s", milestoneType, workspaceID)
			return &MilestoneResult{
				Success:        true,
				AlreadyAwarded: true,
				CreditsAwarded: 0,
				Message:        fmt.Sprintf("Milestone %s already awarded", milestoneType),
			}, nil
		}
	}

	progressMilestone.AwardedMilestones = append(progressMilestone.AwardedMilestones, milestoneType)

	// Ensure settingsMap is initialized before assignment
	if settingsMap == nil {
		settingsMap = make(map[string]interface{})
	}
	settingsMap["progress_milestone"] = progressMilestone

	if err := s.repo.UpdateWorkspace(ctx, workspaceID, map[string]interface{}{
		"settings": settingsMap,
	}); err != nil {
		return nil, fmt.Errorf("failed to update workspace settings: %w", err)
	}

	displayCredits := credits / 1000
	s.logger.Infof(ctx, "Awarded %d credits for milestone %s to workspace %s", displayCredits, milestoneType, workspaceID)
	message := fmt.Sprintf("Awarded %d credits for milestone %s", displayCredits, milestoneType)

	source := models.AuditSourceSystem
	auditLog := models.AuditLog{
		EventType:   models.EventTypeTableColumnUpdated,
		WorkspaceID: &workspaceID,
		Message:     &message,
		Source:      &source,
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log")
	}

	return &MilestoneResult{
		Success:        true,
		AlreadyAwarded: false,
		CreditsAwarded: credits,
		Message:        fmt.Sprintf("Successfully awarded %d credits for %s milestone", displayCredits, milestoneType),
	}, nil
}
