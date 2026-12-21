package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func TestWorkflowPayload_PreservesDripAttemptWithoutAgentRestriction(t *testing.T) {
	svc := &service{}
	table := &models.TableInstance{ID: "tbl-1", WorkspaceID: "ws-1"}
	req := &requests.RunTableRequest{
		OrganizationID: "org-1",
		TargetType:     requests.JobTargetTypeCell,
		RowIDs:         []string{"row-1"},
		ColumnIDs:      []string{"col-1"},
		JobType:        "drip_resume",
		DripAttempt:    3,
	}

	payload := svc.workflowPayload("job-1", "user-1", "ws-1", "teams_plan", table, req, []string{"col-1"}, []string{"row-1"})
	assert.False(t, payload.AgentRestricted)
	assert.Equal(t, 3, payload.DripAttempt)
}
