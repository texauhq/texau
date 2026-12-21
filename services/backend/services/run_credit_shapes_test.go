package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// creditShapeTable, webRunShapes and reserve only use code that also exists on the release
// branch (origin/v3/0.00-security), so the same shapes can be priced there: copy them into a
// scratch copy of that branch and log cs.reserve for each shape to get the release numbers
// that TestRunCredits_WebRunShapes pins.

type shapeActionRepo struct {
	data.RepositoryManager
	actions map[string]*models.ActionRegistry
}

func (r *shapeActionRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	if a, ok := r.actions[id]; ok {
		return a, nil
	}
	return nil, fmt.Errorf("no action %s", id)
}

// creditShapeTable is a table with two waterfalls whose providers carry their own action
// prices, laid out the way waterfall creation lays them out (providers before their parent):
//
//	s0 static | p1 (1) p2 (5) -> wp (group estimate 5) | ai (7, auto_trigger) | en (11) |
//	q1 (3) q2 (2) -> wq (group estimate 3)
//
// Prices are in credits per row.
func creditShapeTable() (*service, *models.TableInstance) {
	g, h, wp, wq := "g", "h", "wp", "wq"
	act := func(id string, credits int) *models.ActionRegistry {
		return &models.ActionRegistry{ID: id, PricingConfig: models.JSONBRaw(fmt.Sprintf(`{"credits":{"basic":%d}}`, credits))}
	}
	auto := map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}
	autoFromAI := map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{"ai"}}}
	gg := &models.WaterfallGroup{ID: g, CreditCostEstimate: 5 * milicreditsPerCredit}
	hh := &models.WaterfallGroup{ID: h, CreditCostEstimate: 3 * milicreditsPerCredit}
	sp := func(s string) *string { return &s }
	table := &models.TableInstance{ID: "tbl", WorkspaceID: "ws", Columns: []models.TableColumn{
		{ID: "s0", ColumnType: "static", ColumnOrder: 0},
		{ID: "p1", ColumnType: "processor", ColumnOrder: 1, ActionID: sp("a1"), WaterfallGroupID: &g, ParentColumnID: &wp, WaterfallGroup: gg},
		{ID: "p2", ColumnType: "processor", ColumnOrder: 2, ActionID: sp("a2"), WaterfallGroupID: &g, ParentColumnID: &wp, WaterfallGroup: gg},
		{ID: "wp", ColumnType: "derived", ColumnOrder: 3, WaterfallGroupID: &g, WaterfallGroup: gg},
		{ID: "ai", ColumnType: "processor", ColumnOrder: 4, ActionID: sp("a3"), ProcessorConfig: auto},
		{ID: "en", ColumnType: "processor", ColumnOrder: 5, ActionID: sp("a4"), ProcessorConfig: autoFromAI},
		{ID: "q1", ColumnType: "processor", ColumnOrder: 6, ActionID: sp("b1"), WaterfallGroupID: &h, ParentColumnID: &wq, WaterfallGroup: hh},
		{ID: "q2", ColumnType: "processor", ColumnOrder: 7, ActionID: sp("b2"), WaterfallGroupID: &h, ParentColumnID: &wq, WaterfallGroup: hh},
		{ID: "wq", ColumnType: "derived", ColumnOrder: 8, WaterfallGroupID: &h, WaterfallGroup: hh, DerivedConfig: autoFromAI},
	}}
	s := &service{repo: &shapeActionRepo{actions: map[string]*models.ActionRegistry{
		"a1": act("a1", 1), "a2": act("a2", 5), "a3": act("a3", 7), "a4": act("a4", 11),
		"b1": act("b1", 3), "b2": act("b2", 2),
	}}, logger: quietLogger()}
	return s, table
}

type creditShape struct {
	name string
	req  requests.RunTableRequest
	rows int
}

// webRunShapes are the requests the web app sends (web/apps/app/lib/runPlan.ts columnRunBody,
// useColumnRunner.ts), plus the waterfall orderings the toolbar can produce.
func webRunShapes() []creditShape {
	col, cell := requests.JobTargetTypeColumn, requests.JobTargetTypeCell
	return []creditShape{
		{"toolbar Run all, table order", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"p1", "p2", "wp", "ai", "en", "q1", "q2", "wq"}}, 10},
		{"selected: parent only per group", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"wp", "en", "wq"}}, 10},
		{"selected: providers before parent", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"p2", "p1", "wp"}}, 10},
		{"selected: providers only", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"p1", "p2"}}, 10},
		{"selected: mix across two groups", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"p2", "en", "q1", "wq"}}, 10},
		{"selected: parent and auto column", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"wp", "ai"}}, 10},
		{"Run column on waterfall parent", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"wp"}}, 10},
		{"Run column, plain", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"en"}}, 10},
		{"Run column, auto_trigger", requests.RunTableRequest{TargetType: col, ColumnIDs: []string{"ai"}}, 10},
		{"Run row", requests.RunTableRequest{TargetType: requests.JobTargetTypeRow, RowIDs: []string{"r1", "r2", "r3"}}, 3},
		{"Run table", requests.RunTableRequest{TargetType: requests.JobTargetTypeTable}, 10},
		{"Run cell, plain", requests.RunTableRequest{TargetType: cell, RowIDs: []string{"r1"}, ColumnIDs: []string{"en"}}, 1},
		{"Run cell, waterfall parent", requests.RunTableRequest{TargetType: cell, RowIDs: []string{"r1"}, ColumnIDs: []string{"wp"}}, 1},
		{"Run cell, auto_trigger", requests.RunTableRequest{TargetType: cell, RowIDs: []string{"r1"}, ColumnIDs: []string{"ai"}}, 1},
	}
}

func (cs creditShape) reserve(s *service, table *models.TableInstance) (int, error) {
	req := cs.req
	return s.runCredits(context.Background(), table, "ws", &req, req.ColumnIDs, cs.rows, false)
}

// F1 regression: for every run shape the web sends, the credits RunTable reserves (runCredits)
// and the estimate shows (calculateCreditsPerRow) cover what the engine can charge, and equal
// the release branch's reservation wherever the release branch was already exact.
//
// "release" numbers were obtained by running these shapes (this file plus a printing test)
// through runCredits in a scratch copy of origin/v3/0.00-security at 520f869a; they are
// hard-coded here. "engine" is what the workflow can charge per the run plan: a waterfall
// whose parent runs costs its group estimate once, a provider running without its parent
// costs its own action price, every other column its action price. Values are millicredits.
func TestRunCredits_WebRunShapes(t *testing.T) {
	want := map[string]struct{ release, engine int }{
		"toolbar Run all, table order":      {370000, 260000}, // release over-reserved (every provider and its group)
		"selected: parent only per group":   {190000, 190000},
		"selected: providers before parent": {110000, 50000},
		"selected: providers only":          {60000, 60000},
		"selected: mix across two groups":   {220000, 190000},
		"selected: parent and auto column":  {120000, 120000},
		"Run column on waterfall parent":    {50000, 50000},
		"Run column, plain":                 {110000, 110000},
		"Run column, auto_trigger":          {70000, 210000}, // release under-reserved (downstream not priced)
		"Run row":                           {78000, 78000},
		"Run table":                         {260000, 260000},
		"Run cell, plain":                   {26000, 11000}, // release priced the whole table
		"Run cell, waterfall parent":        {26000, 5000},
		"Run cell, auto_trigger":            {26000, 21000},
	}
	s, table := creditShapeTable()
	shapes := webRunShapes()
	require.Len(t, want, len(shapes))
	for _, cs := range shapes {
		w, ok := want[cs.name]
		require.True(t, ok, cs.name)
		got, err := cs.reserve(s, table)
		require.NoError(t, err, cs.name)
		assert.GreaterOrEqual(t, got, w.engine, "%s: reserves less than the engine can charge", cs.name)
		assert.Equal(t, w.engine, got, "%s: reserves what the engine can charge", cs.name)
		if w.release == w.engine {
			assert.Equal(t, w.release, got, "%s: same as the release branch", cs.name)
		}
		req := cs.req
		perRow, err := s.calculateCreditsPerRow(context.Background(), table, &req, req.ColumnIDs)
		require.NoError(t, err, cs.name)
		assert.Equal(t, got, perRow*cs.rows, "%s: the estimate uses the same pricing", cs.name)
	}
}

// The reviewer's reproduction of F1 (int-runplan-review.md), through the real runCredits: the
// toolbar's Run on [p1 (1), p2 (5), wp (group 5), ai (7, auto), en (11)] over 10 rows reserved
// 190000 (the group at its first provider's price). The engine can charge 230000.
func TestRunCredits_ReviewerToolbarRepro(t *testing.T) {
	g, wp := "g", "wp"
	act := func(id string, credits int) *models.ActionRegistry {
		return &models.ActionRegistry{ID: id, PricingConfig: models.JSONBRaw(fmt.Sprintf(`{"credits":{"basic":%d}}`, credits))}
	}
	auto := map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}
	group := &models.WaterfallGroup{ID: g, CreditCostEstimate: 5 * milicreditsPerCredit}
	table := &models.TableInstance{ID: "tbl", WorkspaceID: "ws", Columns: []models.TableColumn{
		{ID: "s0", ColumnType: "static", ColumnOrder: 0},
		{ID: "p1", ColumnType: "processor", ColumnOrder: 1, ActionID: strp("a1"), WaterfallGroupID: &g, ParentColumnID: &wp, WaterfallGroup: group},
		{ID: "p2", ColumnType: "processor", ColumnOrder: 2, ActionID: strp("a2"), WaterfallGroupID: &g, ParentColumnID: &wp, WaterfallGroup: group},
		{ID: "wp", ColumnType: "derived", ColumnOrder: 3, WaterfallGroupID: &g, WaterfallGroup: group},
		{ID: "ai", ColumnType: "processor", ColumnOrder: 4, ActionID: strp("a3"), ProcessorConfig: auto},
		{ID: "en", ColumnType: "processor", ColumnOrder: 5, ActionID: strp("a4")},
	}}
	s := &service{repo: &shapeActionRepo{actions: map[string]*models.ActionRegistry{"a1": act("a1", 1), "a2": act("a2", 5), "a3": act("a3", 7), "a4": act("a4", 11)}}, logger: quietLogger()}
	req := &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"p1", "p2", "wp", "ai", "en"}}
	got, err := s.runCredits(context.Background(), table, "ws", req, req.ColumnIDs, 10, false)
	require.NoError(t, err)
	assert.Equal(t, 230000, got)
}

func TestRunCredits_AutoTriggerJobPricesDownstreamColumns(t *testing.T) {
	s, table := creditShapeTable()
	// The static start has no auto-trigger setting or price of its own.
	table.Columns[4].ProcessorConfig = map[string]interface{}{
		"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{"s0"}},
	}
	req := &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeCell,
		ColumnIDs:  []string{"s0"},
		RowIDs:     []string{"r1"},
		JobType:    "auto_trigger",
	}
	got, err := s.runCredits(context.Background(), table, "ws", req, req.ColumnIDs, 1, false)
	require.NoError(t, err)
	require.Equal(t, 21000, got)
	perRow, err := s.calculateCreditsPerRow(context.Background(), table, req, req.ColumnIDs)
	require.NoError(t, err)
	require.Equal(t, 21000, perRow)
}
