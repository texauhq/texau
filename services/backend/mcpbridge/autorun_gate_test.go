package mcpbridge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

const paidTriggerID = "a1000000-0000-4000-8000-0000000000f3"

// addPaidAutoRun adds an enrichment column (a paid, agent-runnable action) that auto-runs when
// inputID changes, as a person could set it up in the web app.
func addPaidAutoRun(h *fakeHarness, tableID, inputID string) {
	h.fake.AddColumn(tableID, responses.ColumnResponse{
		ID: paidTriggerID, DisplayName: "Company", ColumnType: "processor", DataType: "json",
		ActionID: strPtr(fakeapi.ActionCompanyProfile),
		ProcessorConfig: map[string]any{
			"action_id":      fakeapi.ActionCompanyProfile,
			"input_mapping":  map[string]any{"company_domain": inputID},
			"output_mapping": map[string]any{"company_name": true},
			"run_settings":   map[string]any{"auto_trigger": true, "depends_on": []any{inputID}},
		},
	})
}

func addPlainRow(t *testing.T, h *fakeHarness, tableID string, cols map[string]string) string {
	t.Helper()
	res := roundTrip(t, h.ok(t, "add_rows", map[string]any{
		"table_id": tableID, "rows": []any{map[string]any{cols["First name"]: "Ada"}},
	}))
	return res["rowIds"].([]any)[0].(string)
}

// I1: a write that makes the server auto-run a paid column is refused unless the person set
// TEXAU_MCP_ALLOW_AUTO_RUN; the agent's allow_auto_run argument alone is not enough.
func TestPaidAutoRunWritesNeedTheEnvOptIn(t *testing.T) {
	h := newBuildHarness(t)
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])
	rowsBefore := h.fake.TableRowCount(tableID)

	edit := map[string]any{
		"table_id":       tableID,
		"edits":          []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "acme.example"}},
		"allow_auto_run": true,
	}
	res := h.fails(t, "update_cells", edit, "auto_run_refused")
	assert.Contains(t, res["message"], "TEXAU_MCP_ALLOW_AUTO_RUN")
	assert.Nil(t, h.fake.TableCellValue(tableID, rowID, cols["Domain"]))

	h.fails(t, "add_rows", map[string]any{
		"table_id": tableID, "rows": []any{map[string]any{cols["Domain"]: "acme.example"}}, "allow_auto_run": true,
	}, "auto_run_refused")
	assert.Equal(t, rowsBefore, h.fake.TableRowCount(tableID), "no row may be created")
	assert.Empty(t, h.fake.Estimates())

	// Writing a column nothing auto-runs on is fine.
	h.ok(t, "update_cells", map[string]any{
		"table_id": tableID,
		"edits":    []any{map[string]any{"row_id": rowID, "column_id": cols["Last name"], "value": "Lovelace"}},
	})
}

func TestPaidAutoRunWithOptInIsEstimatedAndCapped(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun, func(c *Config) { c.MaxRowsPerRun = 2 })
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])

	edit := map[string]any{
		"table_id": tableID,
		"edits":    []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "acme.example"}},
	}
	// The env opt-in alone is not enough either: allow_auto_run is the second confirmation.
	h.fails(t, "update_cells", edit, "auto_run_refused")

	edit["allow_auto_run"] = true
	res := roundTrip(t, h.ok(t, "update_cells", edit))
	assert.Equal(t, []any{paidTriggerID}, res["autoRunStarted"])
	assert.EqualValues(t, 3, res["autoRunEstimate"].(map[string]any)["credits"])
	est := h.fake.Estimates()
	require.Len(t, est, 1)
	assert.Equal(t, requests.RunEstimateRequest{
		TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{paidTriggerID},
		RowIDs: []string{rowID}, RunDownstream: true,
	}, est[0])

	// Row cap: three new rows would auto-run, the cap is two.
	before := h.fake.TableRowCount(tableID)
	three := []any{}
	for i := 0; i < 3; i++ {
		three = append(three, map[string]any{cols["Domain"]: fmt.Sprintf("d%d.example", i)})
	}
	h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": three, "allow_auto_run": true}, "over_row_cap")
	assert.Equal(t, before, h.fake.TableRowCount(tableID))

	// Rows with no value in the trigger's input do not count.
	h.ok(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{
		map[string]any{cols["First name"]: "a"}, map[string]any{cols["First name"]: "b"}, map[string]any{cols["Domain"]: "c.example"},
	}, "allow_auto_run": true})
}

func TestPaidAutoRunOverCreditCapWritesNothing(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 60}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])

	res := h.fails(t, "update_cells", map[string]any{
		"table_id":       tableID,
		"edits":          []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "acme.example"}},
		"allow_auto_run": true,
	}, "over_credit_cap")
	assert.Contains(t, res["message"], "TEXAU_MCP_MAX_CREDITS_PER_RUN")
	assert.Nil(t, h.fake.TableCellValue(tableID, rowID, cols["Domain"]))

	// add_rows creates the rows before it can price them; when the price is over the cap the
	// values are not written, so nothing runs, and the result names the empty rows.
	before := h.fake.TableRowCount(tableID)
	out := h.fails(t, "add_rows", map[string]any{
		"table_id": tableID, "rows": []any{map[string]any{cols["Domain"]: "x.example"}}, "allow_auto_run": true,
	}, "over_credit_cap")
	assert.Equal(t, false, out["valuesWritten"])
	assert.Len(t, out["rowIds"], 1)
	assert.Equal(t, before+1, h.fake.TableRowCount(tableID))
	assert.Nil(t, h.fake.TableCellValue(tableID, out["rowIds"].([]string)[0], cols["Domain"]))
}

func TestFormulaOnlyAutoRunNeedsNoOptIn(t *testing.T) {
	h := newBuildHarness(t)
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	h.fake.AddColumn(tableID, responses.ColumnResponse{
		ID: paidTriggerID, DisplayName: "Upper", ColumnType: "derived", DataType: "string",
		DerivedConfig: map[string]any{
			"formula":      "UPPER({{" + cols["Domain"] + "}})",
			"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{cols["Domain"]}},
		},
	})
	h.ok(t, "update_cells", map[string]any{
		"table_id": tableID,
		"edits":    []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "acme.example"}},
	})
	assert.Empty(t, h.fake.Estimates(), "a formula costs nothing, so nothing is priced")
}

func TestAutoRunReachingUnpricedColumnIsRefused(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])
	h.fake.AddColumn(tableID, responses.ColumnResponse{
		ID: "a1000000-0000-4000-8000-0000000000f4", DisplayName: "Lookup", ColumnType: "datasource", DataType: "json",
		ActionID: strPtr(fakeapi.ActionCompanyProfile),
		DatasourceConfig: map[string]any{
			"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{paidTriggerID}},
		},
	})
	h.fails(t, "update_cells", map[string]any{
		"table_id":       tableID,
		"edits":          []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "acme.example"}},
		"allow_auto_run": true,
	}, "unpriced_columns")
	assert.Nil(t, h.fake.TableCellValue(tableID, rowID, cols["Domain"]))
}

// I1: auto_run: true on add_column and update_column needs the env opt-in.
func TestAutoRunFlagNeedsEnvOptIn(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	formula := map[string]any{
		"table_id": tableID, "name": "Upper", "kind": "formula", "formula": "UPPER({{Domain}})", "auto_run": true,
	}
	res := h.fails(t, "add_column", formula, "auto_run_refused")
	assert.Contains(t, res["message"], "TEXAU_MCP_ALLOW_AUTO_RUN")
	formula["auto_run"] = false
	col := roundTrip(t, h.ok(t, "add_column", formula))["column"].(map[string]any)
	h.fails(t, "update_column", map[string]any{"table_id": tableID, "column_id": col["id"], "auto_run": true}, "auto_run_refused")
	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": col["id"], "auto_run": false})

	open := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID2, _ := open.newTable(t)
	formula["table_id"] = tableID2
	formula["auto_run"] = true
	open.ok(t, "add_column", formula)
}

// Scheduled runs are outside texau-mcp's caps; results on a scheduled table say so.
func TestScheduledTablesAreFlagged(t *testing.T) {
	h := newBuildHarness(t)
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	h.fake.SetScheduler(tableID, true)
	note := func(res map[string]any) string { s, _ := res["scheduleNote"].(string); return s }
	assert.Contains(t, note(h.ok(t, "get_table_schema", map[string]any{"table_id": tableID})), "schedule")
	assert.Contains(t, note(h.ok(t, "update_cells", map[string]any{
		"table_id": tableID, "edits": []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "a.example"}},
	})), "schedule")
	upper := h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Upper", "kind": "formula", "formula": "UPPER({{Domain}})",
	})
	assert.Contains(t, note(upper), "schedule")
	upperID := upper["column"].(map[string]any)["id"].(string)
	run := map[string]any{"table_id": tableID, "column_ids": []string{upperID}, "row_limit": 1}
	assert.Contains(t, note(h.ok(t, "estimate_run", run)), "schedule")
	run["max_credits"] = 5
	assert.Contains(t, note(h.ok(t, "run_table", run)), "schedule")
}

// M4: the guard is checked again before every import batch. A person turns on an auto-run
// HTTP column after the first batch; the second batch must not be written.
func TestImportRechecksGuardBeforeEachBatch(t *testing.T) {
	var tableID string
	opts := fakeapi.Options{AfterCellsBulk: func(f *fakeapi.Fake, n int) {
		if n != 1 {
			return
		}
		cols := f.Columns(tableID)
		f.AddColumn(tableID, responses.ColumnResponse{
			ID: hookColumnID, DisplayName: "Hook", ColumnType: "processor", DataType: "json",
			ProcessorConfig: map[string]any{
				"http_endpoint": map[string]any{"url": "https://hooks.example"},
				"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{cols[0].ID}},
			},
		})
	}}
	dir := t.TempDir()
	h := newFakeHarness(t, opts, true, fakeapi.WorkspaceID, func(c *Config) { c.ImportDir = dir })
	var cols map[string]string
	tableID, cols = h.newTable(t)
	var b strings.Builder
	b.WriteString("First name\n")
	for i := 0; i < importBatchRows+10; i++ {
		fmt.Fprintf(&b, "n%d\n", i)
	}
	path := filepath.Join(dir, "people.csv")
	require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o600))

	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "http_column_refused")
	assert.EqualValues(t, importBatchRows, res["imported"])
	assert.EqualValues(t, importBatchRows, res["resumeSkipRows"])
	assert.Equal(t, importBatchRows, h.fake.TableRowCount(tableID), "the second batch creates no rows")
	_ = cols
}

// I1: a table fed by an incoming webhook also runs outside texau-mcp's caps, and says so.
func TestWebhookTablesAreFlagged(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	h.fake.SetWebhook(tableID, true)
	res := h.ok(t, "get_table_schema", map[string]any{"table_id": tableID})
	assert.Contains(t, res["scheduleNote"], "webhook")
}

// N3: GET /tables/:id never fills hasScheduler or hasWebhook (responses.ToTableResponse leaves
// them false); only the workspace table list does. The fake now behaves the same, and texau-mcp
// reads the flags from the list. When the list cannot be read, results say the state is unknown
// rather than implying there is no schedule.
func TestScheduleFlagsComeFromTheTableList(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	h.fake.SetScheduler(tableID, true)
	var table responses.TableResponse
	require.NoError(t, h.client.Do(t.Context(), "GET", "/tables/"+tableID, nil, fakeapi.WorkspaceID, nil, &table))
	assert.False(t, table.HasScheduler, "the fake matches the backend: GET by id leaves it false")
	res := h.ok(t, "get_table_schema", map[string]any{"table_id": tableID})
	assert.Contains(t, res["scheduleNote"], "schedule")

	broken := newFakeHarness(t, fakeapi.Options{FailTableList: true}, true, fakeapi.WorkspaceID)
	res = broken.ok(t, "get_table_schema", map[string]any{"table_id": fakeapi.TableID})
	assert.Contains(t, res["scheduleNote"], "could not tell")
	res = broken.ok(t, "estimate_run", map[string]any{"table_id": fakeapi.TableID, "column_ids": []string{fakeapi.ColEnrich}, "row_limit": 1})
	assert.Contains(t, res["scheduleNote"], "could not tell")
}

// Changing the formula of a column that already auto-runs re-aims it, so it needs the same
// env opt-in as turning auto-run on.
func TestUpdateColumnOnAutoRunningColumnNeedsEnvOptIn(t *testing.T) {
	open := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, _ := open.newTable(t)
	col := roundTrip(t, open.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Upper", "kind": "formula", "formula": "UPPER({{Domain}})", "auto_run": true,
	}))["column"].(map[string]any)

	h := newBuildHarness(t)
	tableID2, _ := h.newTable(t)
	h.fake.AddColumn(tableID2, responses.ColumnResponse{
		ID: paidTriggerID, DisplayName: "Upper", ColumnType: "derived", DataType: "text",
		DerivedConfig: map[string]any{"formula": "UPPER(x)", "run_settings": map[string]any{"auto_trigger": true}},
	})
	col2 := map[string]any{"id": paidTriggerID}
	h.fails(t, "update_column", map[string]any{"table_id": tableID2, "column_id": col2["id"], "formula": "LOWER({{Domain}})"}, "auto_run_refused")
	h.ok(t, "update_column", map[string]any{"table_id": tableID2, "column_id": col2["id"], "name": "Renamed"})
	open.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": col["id"], "formula": "LOWER({{Domain}})"})
}
