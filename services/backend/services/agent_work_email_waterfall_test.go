package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type workEmailRepo struct{ *policyRepo }

func (r workEmailRepo) GetWaterfallTemplate(context.Context, string) (*data.WaterfallTemplate, error) {
	return &data.WaterfallTemplate{ID: workEmailWaterfallTemplateID,
		ActionSequence: models.StringArray{workEmailLinkedinActionID, richAPIEmailFinderLinkedinActionID}}, nil
}

func TestAgentCreatesWorkEmailWaterfallButNotStandaloneFinder(t *testing.T) {
	s, repo := newPolicyService(t, staticCol(1, 0))
	// Categories as seeded: db/migrations/0058 keeps the first provider out of the enrichment
	// menu with {integration}; the RichAPI finder is {enrichment}.
	finder := func(id, category string) *models.ActionRegistry {
		return &models.ActionRegistry{ID: id, IsActive: true, Categories: models.StringArray{category}, InputParameterSchema: schema("linkedin_url")}
	}
	repo.actions[workEmailLinkedinActionID] = finder(workEmailLinkedinActionID, "integration")
	repo.actions[richAPIEmailFinderLinkedinActionID] = finder(richAPIEmailFinderLinkedinActionID, "enrichment")
	s.repo = workEmailRepo{repo}
	s.config = &entities.Config{}
	s.config.Features.PlatformProvidersEnabled = true

	wf := func(id string) *requests.CreateColumnRequest {
		return &requests.CreateColumnRequest{ColumnType: "processor", WaterfallTemplateID: strp(id),
			ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"linkedin_url": "{{" + colID(1) + "}}"}}}
	}
	assert.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, wf(workEmailWaterfallTemplateID)))
	requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, wf("019e0056-0000-7000-8000-0000000000ff")), "any other waterfall stays refused")

	// The waterfall it created runs; the hidden first provider on its own does not.
	group, parent := "group-1", colID(2)
	provider := func(n int, action string) models.TableColumn {
		c := actionCol(n, n, action)
		c.ProcessorConfig = map[string]interface{}{"waterfall_template_id": workEmailWaterfallTemplateID, "action_id": action}
		c.ParentColumnID, c.WaterfallGroupID = &parent, &group
		return c
	}
	parentCol := models.TableColumn{ID: parent, TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 1, WaterfallGroupID: &group}
	table := &models.TableInstance{ID: polTable, WorkspaceID: polWS, Columns: []models.TableColumn{staticCol(1, 0), parentCol,
		provider(3, workEmailLinkedinActionID), provider(4, richAPIEmailFinderLinkedinActionID), actionCol(5, 5, workEmailLinkedinActionID)}}
	assert.NoError(t, s.agentGuardRun(agentCtx(), table, colRun(false, parent), []string{parent}))
	requireRefused(t, s.agentGuardRun(agentCtx(), table, colRun(false, colID(5)), []string{colID(5)}), "standalone hidden provider")
	standalone := workEmailLinkedinActionID
	requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, &requests.CreateColumnRequest{ColumnType: "processor", ActionID: &standalone,
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"linkedin_url": "{{" + colID(1) + "}}"}}}), "standalone hidden provider")

	// A token may rename a provider column but not swap its action (the finder first, say).
	repo.columns = table.Columns
	assert.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(3), &requests.UpdateColumnRequest{DisplayName: strp("n")}))
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(3),
		&requests.UpdateColumnRequest{ActionID: strp(richAPIEmailFinderLinkedinActionID)}), "provider swap")
	repo.columns = []models.TableColumn{staticCol(1, 0)}

	// Off hosted the waterfall would bind the workspace's own provider key: refused.
	s.config.Features.PlatformProvidersEnabled = false
	requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, wf(workEmailWaterfallTemplateID)), "hosted only")
	s.config.Features.PlatformProvidersEnabled = true

	// A provider the token may not run makes the Work Email waterfall refused too.
	repo.actions[richAPIEmailFinderLinkedinActionID].Categories = models.StringArray{"crm"}
	requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, wf(workEmailWaterfallTemplateID)))
	repo.actions[richAPIEmailFinderLinkedinActionID].Categories = models.StringArray{"enrichment"}
	repo.actions[workEmailLinkedinActionID].ActionConfig = models.JSONBRaw(`{"provider":"composio"}`)
	requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, wf(workEmailWaterfallTemplateID)), "only the category rule is skipped")
	repo.actions[workEmailLinkedinActionID].ActionConfig = nil

	// The standalone finder passes the token guard but not the hosted finder rule.
	id := richAPIEmailFinderLinkedinActionID
	req := &requests.CreateColumnRequest{ColumnType: "processor", ActionID: &id,
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"linkedin_url": "{{" + colID(1) + "}}"}}}
	require.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, req))
	assert.Error(t, s.refuseStandaloneEmailFinder(nil, req.ActionID, nil, nil))
}
