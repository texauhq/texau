package processor

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// sendCreditMessage sends a success or fail message to Redis Stream
// This method now delegates to the shared SendCreditMessage function
func (e *Engine) sendCreditMessage(ctx context.Context, req *utils.ExecutionRequest, action string, credits int, actionID string) {
	if req.SkipCreditDeduction {
		return
	}
	_ = engines.SendCreditMessage(ctx, e.redisClient, e.logger, engines.CreditMessageParams{
		Action:             action,
		Credits:            credits,
		JobID:              req.JobID,
		RowID:              req.RowId,
		ColumnID:           req.Node.ID,
		ActionID:           actionID,
		OrganizationID:     req.OrganizationID,
		CellID:             engines.BuildCellID(req.RowId, req.Node.ID),
		WorkspaceID:        req.WorkspaceID,
		UserID:             req.UserID,
		TableID:            req.TableID,
		ScheduledJobID:     req.ScheduledJobID,
		CreditAccumulator:  req.CreditAccumulator,
		CreditsPerAction:   req.CreditsPerAction,
		CreditsPerActionMu: req.CreditsPerActionMu,
	})
}

// isLastWaterfallProvider checks if the current action is the last provider in a waterfall sequence
// Returns true if this is the last provider, false otherwise
func (e *Engine) isLastWaterfallProvider(ctx context.Context, waterfallTemplateID, actionID string) bool {
	if waterfallTemplateID == "" {
		return false
	}

	waterfallTemplate, err := e.cacheManager.GetWaterfallTemplate(ctx, waterfallTemplateID)
	if err != nil {
		e.logger.WithError(ctx, err).Warn("Failed to get waterfall template")
		return false
	}

	if len(waterfallTemplate.ActionSequence) == 0 {
		return false
	}

	lastActionID := waterfallTemplate.ActionSequence[len(waterfallTemplate.ActionSequence)-1]
	return actionID == lastActionID
}
