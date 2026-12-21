package mcpbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// I4-1: on a table with an active schedule or an incoming webhook (or one whose flags cannot be
// read), every write that makes the next scheduled run process more is refused unless
// TEXAU_MCP_ALLOW_AUTO_RUN=true and the call passes acknowledge_scheduled_table: true. With both,
// what one scheduled run would spend on what the call added or changed is estimated, checked
// against the per-call credit cap and reserved from the session budget, once.

// scheduledPaidTable makes a table with a paid enrichment column (auto-run off) and turns its
// schedule on. It returns the table id and the column ids by name.
func scheduledPaidTable(t *testing.T, h *fakeHarness) (string, map[string]string) {
	t.Helper()
	tableID, ids := h.newTable(t)
	col := h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Profile", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
	})
	ids["Profile"] = col["column"].(map[string]any)["id"].(string)
	// One row with data, so the per-row price of a scheduled run can be estimated.
	h.ok(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{ids["Domain"]: "seed.example"}}})
	h.fake.SetScheduler(tableID, true)
	return tableID, ids
}

func budgetUsed(t *testing.T, h *fakeHarness) (float64, float64) {
	t.Helper()
	who := roundTrip(t, h.ok(t, "whoami", map[string]any{}))
	b := who["sessionBudget"].(map[string]any)
	return b["creditsUsed"].(float64), b["runsUsed"].(float64)
}

func TestAddRowsToScheduledTableNeedsBothYesesAndIsPriced(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID)
	tableID, ids := scheduledPaidTable(t, h)
	before := h.fake.TableRowCount(tableID)
	rows := []any{map[string]any{ids["Domain"]: "a.example"}, map[string]any{ids["Domain"]: "b.example"}}

	res := h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": rows}, "scheduled_table_refused")
	assert.Contains(t, res["message"], "add 2 row(s)")
	h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": rows, "acknowledge_scheduled_table": true}, "scheduled_table_refused")
	assert.Equal(t, before, h.fake.TableRowCount(tableID), "nothing was created")

	on := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids = scheduledPaidTable(t, on)
	rows = []any{map[string]any{ids["Domain"]: "a.example"}, map[string]any{ids["Domain"]: "b.example"}}
	on.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": rows}, "scheduled_table_refused")
	got := roundTrip(t, on.ok(t, "add_rows", map[string]any{"table_id": tableID, "rows": rows, "acknowledge_scheduled_table": true}))
	tick := got["scheduledRun"].(map[string]any)
	assert.Equal(t, float64(4), tick["credits"], "2 rows at 2 credits a row")
	assert.Contains(t, tick["note"], "outside every texau-mcp cap")
	credits, runs := budgetUsed(t, on)
	assert.Equal(t, float64(4), credits)
	assert.Equal(t, float64(1), runs)
}

func TestAddRowsToScheduledTableOverTheCapCreatesNothing(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 30}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids := scheduledPaidTable(t, h)
	before := h.fake.TableRowCount(tableID)
	rows := []any{map[string]any{ids["Domain"]: "a.example"}, map[string]any{ids["Domain"]: "b.example"}}
	res := h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": rows, "acknowledge_scheduled_table": true}, "over_credit_cap")
	assert.Contains(t, res["message"], "scheduled")
	assert.Equal(t, before, h.fake.TableRowCount(tableID))

	// The session budget is checked too.
	h = newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID, allowAutoRun, func(c *Config) {
		zero := 3.0
		c.MaxCreditsPerSession = &zero
	})
	tableID, ids = scheduledPaidTable(t, h)
	h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{
		map[string]any{ids["Domain"]: "a.example"}, map[string]any{ids["Domain"]: "b.example"},
	}, "acknowledge_scheduled_table": true}, "session_budget_exceeded")
}

func TestAddRowsToScheduledTableWithoutRowsToPriceFromIsRefused(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids := h.newTable(t)
	h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Profile", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
	})
	h.fake.SetWebhook(tableID, true)
	res := h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{ids["Domain"]: "a.example"}},
		"acknowledge_scheduled_table": true}, "unpriced_columns")
	assert.Contains(t, res["message"], "no row")
	assert.Equal(t, 0, h.fake.TableRowCount(tableID))
}

func TestFreeScheduledTableAndUnscheduledTableAreNotGated(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	// Only plain columns: a scheduled run spends nothing.
	tableID, ids := h.newTable(t)
	h.fake.SetScheduler(tableID, true)
	got := h.ok(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{ids["Domain"]: "a.example"}}})
	assert.NotContains(t, got, "scheduledRun")
	assert.Contains(t, got["scheduleNote"], "schedule")

	// A paid table with no schedule.
	tableID, ids = h.newTable(t)
	h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Profile", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
	})
	got = h.ok(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{ids["Domain"]: "a.example"}}})
	assert.NotContains(t, got, "scheduledRun")
}

func TestUnknownScheduleStateGatesRows(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	tableID, ids := h.newTable(t)
	h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Profile", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
	})
	h.fake.SetFailTableList(true)
	res := h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{ids["Domain"]: "a.example"}}}, "scheduled_table_refused")
	assert.Contains(t, res["message"], "could not tell")
}

func TestImportIntoScheduledTableIsGatedAndPricedOnce(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 1}, true, fakeapi.WorkspaceID)
	tableID, _ := scheduledPaidTable(t, h)
	path := writeCSV(t, "sched.csv", csvRows(30))
	before := h.fake.TableRowCount(tableID)
	h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "scheduled_table_refused")
	assert.Equal(t, before, h.fake.TableRowCount(tableID))

	on := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 1}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, _ = scheduledPaidTable(t, on)
	got := roundTrip(t, on.ok(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "acknowledge_scheduled_table": true}))
	assert.Equal(t, float64(30), got["imported"])
	assert.Equal(t, float64(30), got["scheduledRun"].(map[string]any)["credits"])
	credits, runs := budgetUsed(t, on)
	assert.Equal(t, float64(30), credits)
	assert.Equal(t, float64(1), runs, "counted once for the whole import")

	// Over the per-call cap (50): nothing is imported.
	big := writeCSV(t, "sched-big.csv", csvRows(60))
	before = on.fake.TableRowCount(tableID)
	on.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": big, "acknowledge_scheduled_table": true}, "over_credit_cap")
	assert.Equal(t, before, on.fake.TableRowCount(tableID))
}

func TestImportGatesAScheduleTurnedOnMidImport(t *testing.T) {
	var tableID string
	h := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 1, AfterCellsBulk: func(f *fakeapi.Fake, n int) {
		if n == 2 { // the add_rows seed write is 1, the first import batch 2
			f.SetScheduler(tableID, true)
		}
	}}, true, fakeapi.WorkspaceID)
	var ids map[string]string
	tableID, ids = h.newTable(t)
	h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Profile", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
	})
	h.ok(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{ids["Domain"]: "seed.example"}}})
	path := writeCSV(t, "midway.csv", csvRows(importBatchRows+5))
	res := roundTrip(t, h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "scheduled_table_refused"))
	assert.Equal(t, float64(importBatchRows), res["imported"])
}

func TestCellWritesFeedingPaidColumnsOnScheduledTable(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID)
	tableID, ids := scheduledPaidTable(t, h)
	rowID := h.fake.TableRowIDs(tableID)[0]
	// Domain is the paid column's input: refused.
	res := h.fails(t, "update_cells", map[string]any{"table_id": tableID, "edits": []any{
		map[string]any{"row_id": rowID, "column_id": ids["Domain"], "value": ""},
	}}, "scheduled_table_refused")
	assert.Contains(t, res["message"], "change cells")
	// Clearing the paid column's own cell: refused.
	h.fails(t, "update_cells", map[string]any{"table_id": tableID, "edits": []any{
		map[string]any{"row_id": rowID, "column_id": ids["Profile"], "value": nil},
	}}, "scheduled_table_refused")
	// A column no paid column reads: allowed, with the schedule note.
	got := h.ok(t, "update_cells", map[string]any{"table_id": tableID, "edits": []any{
		map[string]any{"row_id": rowID, "column_id": ids["First name"], "value": "Ada"},
	}})
	assert.NotContains(t, got, "scheduledRun")

	on := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids = scheduledPaidTable(t, on)
	rowID = on.fake.TableRowIDs(tableID)[0]
	got = roundTrip(t, on.ok(t, "update_cells", map[string]any{"table_id": tableID, "acknowledge_scheduled_table": true, "edits": []any{
		map[string]any{"row_id": rowID, "column_id": ids["Domain"], "value": "new.example"},
	}}))
	assert.Equal(t, float64(2), got["scheduledRun"].(map[string]any)["credits"], "one row")
	credits, _ := budgetUsed(t, on)
	assert.Equal(t, float64(2), credits)
}

func TestUpdateColumnRewiringPaidColumnOnScheduledTable(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID)
	tableID, ids := scheduledPaidTable(t, h)
	rewire := map[string]any{"table_id": tableID, "column_id": ids["Profile"],
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Last name"}}}
	h.fails(t, "update_column", rewire, "scheduled_table_refused")
	updates := len(h.fake.ColumnUpdates())
	// A rename changes nothing a run spends.
	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": ids["Profile"], "name": "Company"})
	assert.Len(t, h.fake.ColumnUpdates(), updates+1)

	on := newFakeHarness(t, fakeapi.Options{EstimatePerRow: 2}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids = scheduledPaidTable(t, on)
	rewire["table_id"], rewire["column_id"] = tableID, ids["Profile"]
	on.fails(t, "update_column", rewire, "scheduled_table_refused")
	rewire["acknowledge_scheduled_table"] = true
	got := roundTrip(t, on.ok(t, "update_column", rewire))
	assert.Equal(t, float64(2), got["scheduledRun"].(map[string]any)["credits"], "the column over the table's one row")
	credits, runs := budgetUsed(t, on)
	assert.Equal(t, float64(2), credits)
	assert.Equal(t, float64(1), runs)
}

func TestAddPaidColumnToScheduledTableIsPriced(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids := scheduledPaidTable(t, h)
	h.ok(t, "add_rows", map[string]any{"table_id": tableID, "acknowledge_scheduled_table": true,
		"rows": []any{map[string]any{ids["Domain"]: "x.example"}, map[string]any{ids["Domain"]: "y.example"}}})
	usedBefore, _ := budgetUsed(t, h)
	got := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Profile 2", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs":                      map[string]any{"company_domain": map[string]any{"column": "Domain"}},
		"acknowledge_scheduled_table": true,
	}))
	tick := got["scheduledRun"].(map[string]any)
	rows := float64(h.fake.TableRowCount(tableID))
	price := tick["credits"].(float64)
	assert.Positive(t, price)
	assert.InDelta(t, rows*price/rows, price, 1e-9)
	after, _ := budgetUsed(t, h)
	assert.InDelta(t, usedBefore+price, after, 1e-9)
}

func TestScheduledRunReachingRefusedColumnsIsRefusedEvenWithBothYeses(t *testing.T) {
	// The seed table has an HTTP column and a hidden-settings column: a scheduled run would
	// send new rows to them, so the opt-in and acknowledgement do not let rows in.
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	h.fake.SetScheduler(fakeapi.TableID, true)
	_, code, wire := h.call(t, "add_rows", map[string]any{"table_id": fakeapi.TableID, "acknowledge_scheduled_table": true,
		"rows": []any{map[string]any{fakeapi.ColName: "Eve"}}})
	require.Contains(t, []string{"http_column_refused", "hidden_settings_refused"}, code, wire)
}
