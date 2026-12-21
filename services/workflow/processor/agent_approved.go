package workflow

import (
	"context"
	"errors"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// AgentColumnNotApprovedMessage is the error message on a cell this run skipped because the
// column is not in the set the backend approved for a run a personal access token caused.
const AgentColumnNotApprovedMessage = "agent_column_not_approved"

var errAgentColumnNotApproved = errors.New(AgentColumnNotApprovedMessage)

// restrictToApproved returns the columns of seq the payload lets this run execute, in order.
// onSkip, if set, is called with each column left out.
func restrictToApproved(p *entities.EventPayload, seq []string, onSkip func(columnID string)) []string {
	if p == nil || (!p.AgentRestricted && len(p.SkipColumnIDs) == 0) {
		return seq
	}
	out := make([]string, 0, len(seq))
	for _, id := range seq {
		if p.ColumnApproved(id) {
			out = append(out, id)
		} else if onSkip != nil {
			onSkip(id)
		}
	}
	return out
}

// warnNotApproved logs, with ids only, that a run skipped a column outside its approved set.
func (we *WorkflowExecutor) warnNotApproved(ctx context.Context, workflowMsg *entities.WorkflowMessage, columnID, rowID string) {
	fields := map[string]interface{}{
		"job_id":    workflowMsg.EventPayload.JobId,
		"table_id":  workflowMsg.EventPayload.TableInstanceID,
		"column_id": columnID,
	}
	if rowID != "" {
		fields["row_id"] = rowID
	}
	we.logger.WithFields(ctx, fields).Warn("Skipping a column the backend left out of this run")
}

// approvedSequence filters a column sequence to the approved set, logging each column left out.
func (we *WorkflowExecutor) approvedSequence(ctx context.Context, workflowMsg *entities.WorkflowMessage, seq []string) []string {
	return restrictToApproved(workflowMsg.EventPayload, seq, func(columnID string) {
		we.warnNotApproved(ctx, workflowMsg, columnID, "")
	})
}
