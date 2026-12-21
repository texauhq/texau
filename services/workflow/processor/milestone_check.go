package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// checkAndAwardMilestones checks if a job qualifies for any milestones and awards credits
// This function checks all milestone conditions (import, webhook, waterfall, scheduler) and makes gRPC calls for applicable milestones
func (we *WorkflowExecutor) checkAndAwardMilestones(ctx context.Context, jobCache *entities.JobCache, workflowMsg *entities.WorkflowMessage, completedRows int) {
	// Check all milestone conditions - backend service will handle duplicate detection
	we.checkImportCRMDataMilestone(ctx, jobCache, completedRows)
	we.checkWebhookMilestone(ctx, jobCache, completedRows)
	we.checkWaterfallMilestone(ctx, jobCache, completedRows)
	we.checkSchedulerMilestone(ctx, jobCache, workflowMsg, completedRows)
}

// checkImportCRMDataMilestone checks if a job qualifies for the import CRM data milestone
// Condition: Job must contain at least one datasource column whose action has a CRM category AND at least 100 rows completed
func (we *WorkflowExecutor) checkImportCRMDataMilestone(ctx context.Context, jobCache *entities.JobCache, completedRows int) {
	datasourceColumn := getDatasourceColumn(jobCache.Columns)
	if datasourceColumn == nil {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id": jobCache.WorkspaceID,
		}).Debug("Skipping import CRM data milestone check - no datasource column found")
		return
	}

	if datasourceColumn.ActionID == nil || *datasourceColumn.ActionID == "" {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id": jobCache.WorkspaceID,
			"column_id":    datasourceColumn.ID,
		}).Debug("Skipping import CRM data milestone check - datasource column has no action")
		return
	}

	actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, *datasourceColumn.ActionID)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{
			"workspace_id": jobCache.WorkspaceID,
			"column_id":    datasourceColumn.ID,
			"action_id":    *datasourceColumn.ActionID,
		}).Warn("Failed to load datasource action while checking import CRM data milestone")
		return
	}

	if !actionRegistryHasCRMCategory(actionRegistry) {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id": jobCache.WorkspaceID,
			"column_id":    datasourceColumn.ID,
			"action_id":    *datasourceColumn.ActionID,
		}).Debug("Skipping import CRM data milestone check - datasource action is not categorized as CRM")
		return
	}

	// Check minimum row count requirement (100 rows)
	if completedRows < 100 {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id":   jobCache.WorkspaceID,
			"completed_rows": completedRows,
			"required_rows":  100,
		}).Debug("Skipping import CRM data milestone check - minimum row count not met")
		return
	}

	// Call backend gRPC to check and award milestone
	we.callMilestoneGRPC(ctx, jobCache.WorkspaceID, backend.MilestoneType_MILESTONE_TYPE_IMPORT_CRM_DATA, "import CRM data milestone check")
}

func getDatasourceColumn(columns map[string]*entities.TableColumn) *entities.TableColumn {
	for _, column := range columns {
		if column != nil && column.ColumnType == "datasource" {
			return column
		}
	}

	return nil
}

func actionRegistryHasCRMCategory(actionRegistry *entities.ActionRegistry) bool {
	if actionRegistry == nil {
		return false
	}

	for _, category := range actionRegistry.Categories {
		if strings.EqualFold(strings.TrimSpace(category), "crm") {
			return true
		}
	}

	return false
}

// checkWebhookMilestone checks if a job qualifies for the webhook milestone
// Condition: Job must contain at least one webhook column AND at least 100 rows completed
func (we *WorkflowExecutor) checkWebhookMilestone(ctx context.Context, jobCache *entities.JobCache, completedRows int) {
	// Check if any column has a WebhookConfigId (webhook column)
	hasWebhookColumn := false
	for _, column := range jobCache.Columns {
		if column.WebhookConfigId != nil && *column.WebhookConfigId != "" {
			hasWebhookColumn = true
			break
		}
	}

	if !hasWebhookColumn {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id": jobCache.WorkspaceID,
		}).Debug("Skipping webhook milestone check - no webhook columns found")
		return
	}

	// Check minimum row count requirement (100 rows)
	if completedRows < 100 {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id":   jobCache.WorkspaceID,
			"completed_rows": completedRows,
			"required_rows":  100,
		}).Debug("Skipping webhook milestone check - minimum row count not met")
		return
	}

	// Call backend gRPC to check and award milestone
	we.callMilestoneGRPC(ctx, jobCache.WorkspaceID, backend.MilestoneType_MILESTONE_TYPE_RUN_TABLE_WEBHOOK, "webhook milestone check")
}

// checkWaterfallMilestone checks if a job qualifies for the waterfall milestone
// Condition: Job must contain at least one action with "waterfall" tag in actionLabels AND at least 75 rows completed
func (we *WorkflowExecutor) checkWaterfallMilestone(ctx context.Context, jobCache *entities.JobCache, completedRows int) {
	// Check if any column has an action with "waterfall" tag
	hasWaterfallAction := false
	for _, column := range jobCache.Columns {
		if column.ActionID == nil || *column.ActionID == "" {
			continue
		}

		// Fetch action registry to check actionLabels
		actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, *column.ActionID)
		if err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]any{
				"workspace_id": jobCache.WorkspaceID,
				"column_id":    column.ID,
				"action_id":    *column.ActionID,
			}).Debug("Failed to fetch action registry for waterfall milestone check")
			continue
		}

		if actionRegistry == nil {
			continue
		}

		// Parse actionLabels JSON
		if actionRegistry.ActionLabels == "" || actionRegistry.ActionLabels == "{}" {
			continue
		}

		var labels map[string]interface{}
		if err := json.Unmarshal([]byte(actionRegistry.ActionLabels), &labels); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]any{
				"workspace_id": jobCache.WorkspaceID,
				"action_id":    *column.ActionID,
			}).Debug("Failed to parse actionLabels for waterfall milestone check")
			continue
		}

		// Check if "waterfall" is in the tags array
		if tagsRaw, ok := labels["tags"]; ok {
			if tagsArray, ok := tagsRaw.([]interface{}); ok {
				for _, tag := range tagsArray {
					if tagStr, ok := tag.(string); ok && tagStr == "waterfall" {
						hasWaterfallAction = true
						break
					}
				}
			}
		}

		if hasWaterfallAction {
			break
		}
	}

	if !hasWaterfallAction {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id": jobCache.WorkspaceID,
		}).Debug("Skipping waterfall milestone check - no waterfall actions found")
		return
	}

	// Check minimum row count requirement (75 rows)
	if completedRows < 75 {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id":   jobCache.WorkspaceID,
			"completed_rows": completedRows,
			"required_rows":  75,
		}).Debug("Skipping waterfall milestone check - minimum row count not met")
		return
	}

	// Call backend gRPC to check and award milestone
	we.callMilestoneGRPC(ctx, jobCache.WorkspaceID, backend.MilestoneType_MILESTONE_TYPE_RUN_TABLE_WATERFALL, "waterfall milestone check")
}

// checkSchedulerMilestone checks if a job qualifies for the scheduler milestone
// Condition: Job must be triggered by a scheduler (has SchedulerId) AND at least 100 rows completed
func (we *WorkflowExecutor) checkSchedulerMilestone(ctx context.Context, jobCache *entities.JobCache, workflowMsg *entities.WorkflowMessage, completedRows int) {
	// Check if job was triggered by a scheduler
	if workflowMsg.EventPayload.SchedulerId == nil || *workflowMsg.EventPayload.SchedulerId == "" {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id": jobCache.WorkspaceID,
		}).Debug("Skipping scheduler milestone check - job was not triggered by a scheduler")
		return
	}

	// Check minimum row count requirement (100 rows)
	if completedRows < 100 {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id":   jobCache.WorkspaceID,
			"completed_rows": completedRows,
			"required_rows":  100,
		}).Debug("Skipping scheduler milestone check - minimum row count not met")
		return
	}

	// Call backend gRPC to check and award milestone
	we.callMilestoneGRPC(ctx, jobCache.WorkspaceID, backend.MilestoneType_MILESTONE_TYPE_RUN_TABLE_SCHEDULER, "scheduler milestone check")
}

// callMilestoneGRPC makes the gRPC call to check and award a milestone
func (we *WorkflowExecutor) callMilestoneGRPC(ctx context.Context, workspaceID string, milestoneType backend.MilestoneType, logContext string) {
	// Create request using builder pattern for protogen:"open.v1" compatibility
	req := &backend.CheckMilestoneRequest{}
	req.WorkspaceId = workspaceID
	req.MilestoneType = milestoneType

	// Set a timeout for the gRPC call to prevent hanging goroutines
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	response, err := we.backendGRPCClient.GetClient().CheckAndAwardMilestone(callCtx, req)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{
			"workspace_id":   workspaceID,
			"milestone_type": milestoneType.String(),
			"context":        logContext,
		}).Error("Failed to check and award milestone")
		return
	}

	if response.Success && !response.AlreadyAwarded {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id":    workspaceID,
			"milestone_type":  milestoneType.String(),
			"credits_awarded": response.CreditsAwarded,
			"message":         response.Message,
		}).Info("Milestone awarded successfully")
	} else if response.AlreadyAwarded {
		we.logger.WithFields(ctx, map[string]any{
			"workspace_id":   workspaceID,
			"milestone_type": milestoneType.String(),
		}).Debug("Milestone already awarded")
	}
}
