package mcpbridge

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

func newBuildHarness(t *testing.T) *fakeHarness {
	t.Helper()
	return newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
}

// newTable creates an empty table with First name, Last name and Domain columns.
func (h *fakeHarness) newTable(t *testing.T) (string, map[string]string) {
	t.Helper()
	res := roundTrip(t, h.ok(t, "create_table", map[string]any{
		"name": "Prospects",
		"columns": []any{
			map[string]any{"name": "First name"},
			map[string]any{"name": "Last name"},
			map[string]any{"name": "Domain"},
		},
	}))
	ids := map[string]string{}
	for _, c := range res["columns"].([]any) {
		m := c.(map[string]any)
		ids[m["name"].(string)] = m["id"].(string)
	}
	return res["tableId"].(string), ids
}

func lastCreate(t *testing.T, h *fakeHarness) requests.CreateColumnRequest {
	t.Helper()
	creates := h.fake.ColumnCreates()
	require.NotEmpty(t, creates)
	return creates[len(creates)-1]
}

func TestBuildToolsNeedWrites(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	for _, name := range []string{"create_table", "clone_template", "add_column", "update_column"} {
		_, ok := h.tools[name]
		assert.False(t, ok, name)
	}
}

func TestCreateTable(t *testing.T) {
	h := newBuildHarness(t)
	res := roundTrip(t, h.ok(t, "create_table", map[string]any{
		"name":    "Prospects",
		"columns": []any{map[string]any{"name": "Name"}, map[string]any{"name": "Employees", "data_type": "number"}},
	}))
	tableID := res["tableId"].(string)
	assert.Equal(t, true, res["workbookCreated"])
	assert.Equal(t, 0, h.fake.TableRowCount(tableID), "no default row")
	cols := h.fake.Columns(tableID)
	require.Len(t, cols, 2, "no default column")
	assert.Equal(t, "Name", cols[0].DisplayName)
	assert.Equal(t, "static", cols[0].ColumnType)
	assert.Equal(t, "number", cols[1].DataType)

	into := roundTrip(t, h.ok(t, "create_table", map[string]any{"name": "Second", "workbook_id": fakeapi.WorkbookID}))
	assert.Equal(t, fakeapi.WorkbookID, into["workbookId"])
	assert.Equal(t, false, into["workbookCreated"])

	h.fails(t, "create_table", map[string]any{"name": "x", "workbook_id": fakeapi.WorkbookID, "workbook_name": "y"}, "invalid_arguments")
	h.fails(t, "create_table", map[string]any{"name": "x", "columns": []any{map[string]any{"name": "A"}, map[string]any{"name": "a"}}}, "invalid_arguments")
	h.fails(t, "create_table", map[string]any{"name": "x", "columns": []any{map[string]any{"name": "A", "data_type": "money"}}}, "invalid_arguments")
	h.fails(t, "create_table", map[string]any{"name": " "}, "invalid_arguments")
	h.fails(t, "create_table", map[string]any{"name": "x", "workbook_id": "00000000-0000-4000-8000-000000000000"}, "not_found")
}

func TestCloneTemplate(t *testing.T) {
	h := newBuildHarness(t)
	plain := roundTrip(t, h.ok(t, "clone_template", map[string]any{"template_id": fakeapi.TemplateID, "name": "My leads"}))
	assert.Equal(t, UntrustedNotice, plain["notice"])
	data := plain["data"].(map[string]any)
	assert.Equal(t, "My leads", data["name"])
	assert.Empty(t, plain["warnings"])
	assert.Len(t, data["columns"], 2)

	risky := roundTrip(t, h.ok(t, "clone_template", map[string]any{"template_id": fakeapi.TemplateWithHTTPID}))
	warnings := risky["warnings"].([]any)
	require.Len(t, warnings, 2)
	assert.Contains(t, warnings[0], "HTTP")
	assert.Contains(t, warnings[1], "auto-runs")
	notify := risky["data"].(map[string]any)["columns"].([]any)[2].(map[string]any)
	assert.Equal(t, true, notify["sendsHttp"])
	assert.Equal(t, true, notify["autoRun"])
	assert.Equal(t, false, notify["agentRunnable"])

	h.fails(t, "clone_template", map[string]any{"template_id": "00000000-0000-4000-8000-000000000000"}, "not_found")
}

func TestAddColumnTextAndFormula(t *testing.T) {
	h := newBuildHarness(t)
	tableID, ids := h.newTable(t)

	text := roundTrip(t, h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "Notes", "kind": "text"}))
	assert.Equal(t, "static", text["column"].(map[string]any)["columnType"])
	h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "N", "kind": "text", "auto_run": true}, "invalid_arguments")

	res := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Full name", "kind": "formula",
		"formula": `CONCAT({{First name}}, " ", {{ last name }})`,
	}))
	sent := lastCreate(t, h)
	assert.Equal(t, "derived", sent.ColumnType)
	assert.Equal(t, `CONCAT({{`+ids["First name"]+`}}, " ", {{`+ids["Last name"]+`}})`, sent.DerivedConfig["formula"])
	rs := sent.DerivedConfig["run_settings"].(map[string]any)
	assert.Equal(t, false, rs["auto_trigger"])
	assert.ElementsMatch(t, []any{ids["First name"], ids["Last name"]}, rs["depends_on"])
	assert.Equal(t, false, res["column"].(map[string]any)["autoRun"])
	assert.Contains(t, res["notes"], "Auto-run is off.")

	before := len(h.fake.ColumnCreates())
	bad := h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "Bad", "kind": "formula", "formula": "UPPER({{Nope}})"}, "invalid_arguments")
	assert.Contains(t, bad["message"], "Nope")
	h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "Bad", "kind": "formula", "formula": "1", "action_id": fakeapi.ActionEmailFinder}, "invalid_arguments")
	assert.Len(t, h.fake.ColumnCreates(), before, "a refused column sends nothing")
}

func TestAddColumnEnrichment(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids := h.newTable(t)

	res := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Company", "kind": "enrichment",
		"action_id":      fakeapi.ActionCompanyProfile,
		"inputs":         map[string]any{"company_domain": map[string]any{"column": "Domain"}},
		"integration_id": fakeapi.IntegrationID,
	}))
	sent := lastCreate(t, h)
	assert.Equal(t, "processor", sent.ColumnType)
	require.NotNil(t, sent.ActionID)
	assert.Equal(t, fakeapi.ActionCompanyProfile, *sent.ActionID)
	require.NotNil(t, sent.AccountID)
	assert.Equal(t, fakeapi.IntegrationID, *sent.AccountID)
	assert.Equal(t, map[string]any{"company_domain": ids["Domain"]}, sent.ProcessorConfig["input_mapping"])
	assert.Equal(t, map[string]any{"company_name": true, "industry": true}, sent.ProcessorConfig["output_mapping"])
	assert.Equal(t, false, sent.ProcessorConfig["run_settings"].(map[string]any)["auto_trigger"])
	assert.Len(t, res["childColumns"], 2)
	assert.NotContains(t, res["notes"].([]any)[0], "Earlier columns")

	cases := []struct {
		name   string
		args   map[string]any
		expect string
	}{
		{"missing required input", map[string]any{"inputs": map[string]any{}}, "company_domain"},
		{"unknown input", map[string]any{"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}, "zip": map[string]any{"value": "1"}}}, "no input"},
		{"literal api key", map[string]any{"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}, "api_key": map[string]any{"value": "abc123"}}}, "integration_id"},
		{"bearer literal", map[string]any{"inputs": map[string]any{"company_domain": map[string]any{"value": "Bearer abc"}}}, "credential"},
		{"column and value", map[string]any{"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain", "value": "x.com"}}}, "exactly one"},
		{"value for a column input", map[string]any{"inputs": map[string]any{"company_domain": map[string]any{"value": "acme.example"}}}, "takes a column"},
		{"unknown output", map[string]any{"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}}, "outputs": []any{"revenue"}}, "revenue"},
		{"unknown integration", map[string]any{"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}}, "integration_id": "00000000-0000-4000-8000-000000000000"}, "list_integrations"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := map[string]any{"table_id": tableID, "name": "X", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile}
			for k, v := range tc.args {
				args[k] = v
			}
			res := h.fails(t, "add_column", args, "invalid_arguments")
			assert.Contains(t, res["message"], tc.expect)
		})
	}

	dup := h.fails(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Email", "kind": "enrichment", "action_id": fakeapi.ActionEmailFinder,
		"inputs": map[string]any{"full_name": map[string]any{"column": "Domain"}, "company_domain": map[string]any{"column": ids["Domain"]}},
	}, "invalid_arguments")
	assert.Contains(t, dup["message"], "one column can feed only one input")

	h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "X", "kind": "enrichment", "action_id": "00000000-0000-4000-8000-000000000000"}, "invalid_arguments")

	on := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Email", "kind": "enrichment", "action_id": fakeapi.ActionEmailFinder, "auto_run": true,
		"inputs":  map[string]any{"full_name": map[string]any{"column": "First name"}, "company_domain": map[string]any{"column": "Domain"}},
		"outputs": []any{"email"},
	}))
	assert.Equal(t, true, lastCreate(t, h).ProcessorConfig["run_settings"].(map[string]any)["auto_trigger"])
	assert.Equal(t, true, on["column"].(map[string]any)["autoRun"])
	assert.Contains(t, on["notes"].([]any)[0], "Auto-run is ON")
}

func TestAddColumnAI(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids := h.newTable(t)

	res := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Pitch", "kind": "ai", "prompt": "Write a one-line pitch for {{Domain}}.",
	}))
	sent := lastCreate(t, h)
	pc := sent.ProcessorConfig["promptConfig"].(map[string]any)
	assert.Equal(t, "Write a one-line pitch for {{"+ids["Domain"]+"}}.", pc["userPrompt"])
	assert.Equal(t, fakeapi.ModelID, pc["modelId"])
	assert.Equal(t, "text", pc["outputType"])
	assert.Equal(t, false, res["column"].(map[string]any)["autoRun"])
	assert.Empty(t, h.fake.ColumnUpdates())

	on := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Pitch 2", "kind": "ai", "prompt": "Pitch {{Domain}}", "auto_run": true, "model_id": fakeapi.ModelID,
	}))
	updates := h.fake.ColumnUpdates()
	require.Len(t, updates, 1, "auto-run is turned on with a follow-up PATCH")
	rs := updates[0].ProcessorConfig["run_settings"].(map[string]any)
	assert.Equal(t, true, rs["auto_trigger"])
	assert.Equal(t, []any{ids["Domain"]}, rs["depends_on"], "the whole run_settings is sent back")
	assert.Equal(t, true, on["column"].(map[string]any)["autoRun"])

	h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "X", "kind": "ai", "prompt": "Say hi"}, "invalid_arguments")
	h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "X", "kind": "ai", "prompt": "{{Domain}}", "model_id": "00000000-0000-4000-8000-000000000000"}, "invalid_arguments")
}

func TestAddColumnWaterfall(t *testing.T) {
	h := newBuildHarness(t)
	tableID, ids := h.newTable(t)
	res := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Work email", "kind": "waterfall", "waterfall_template_id": fakeapi.WaterfallTemplateID,
		"inputs": map[string]any{"full_name": map[string]any{"column": "First name"}, "company_domain": map[string]any{"column": "Domain"}},
	}))
	sent := lastCreate(t, h)
	require.NotNil(t, sent.WaterfallTemplateID)
	assert.Equal(t, map[string]any{"full_name": ids["First name"], "company_domain": ids["Domain"]}, sent.ProcessorConfig["input_mapping"])
	assert.Equal(t, false, sent.ProcessorConfig["run_settings"].(map[string]any)["auto_trigger"])
	assert.Len(t, res["childColumns"], 2)
	assert.Equal(t, "derived", res["column"].(map[string]any)["columnType"])

	h.fails(t, "add_column", map[string]any{
		"table_id": tableID, "name": "W", "kind": "waterfall", "waterfall_template_id": fakeapi.WaterfallTemplateID,
		"inputs": map[string]any{"full_name": map[string]any{"column": "First name"}},
	}, "invalid_arguments")
}

func TestAddColumnWarnsAboutEarlierAutoRun(t *testing.T) {
	h := newBuildHarness(t)
	res := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": fakeapi.TableID, "name": "Upper name", "kind": "formula", "formula": "UPPER({{Name}})",
	}))
	notes := res["notes"].([]any)
	assert.Contains(t, notes[0], "Earlier columns auto-run")
	assert.Contains(t, notes[0], fakeapi.ColScore)
}

func TestUpdateColumn(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)

	renamed := roundTrip(t, h.ok(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "name": "Describe"}))
	assert.Equal(t, "Describe", renamed["column"].(map[string]any)["name"])

	res := h.fails(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColNotify, "name": "x"}, "http_column_refused")
	assert.Contains(t, res["message"], "web app")
	updates := len(h.fake.ColumnUpdates())

	// Turning auto_run on Enrich reaches Notify when Notify auto-triggers on Enrich.
	h.fake.RemoveColumn(fakeapi.TableID, fakeapi.ColNotify)
	h.fake.AddColumn(fakeapi.TableID, responses.ColumnResponse{
		ID: fakeapi.ColNotify, DisplayName: "Notify", ColumnType: "processor", DataType: "json", ColumnOrder: 3,
		ProcessorConfig: map[string]any{
			"http_endpoint": map[string]any{"url": "https://hooks.example.com/notify", "method": "POST"},
			"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{fakeapi.ColEnrich}},
		},
	})
	res = h.fails(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "auto_run": true}, "http_column_refused")
	assert.Contains(t, res["message"], fakeapi.ColNotify)
	assert.Len(t, h.fake.ColumnUpdates(), updates, "a refused update sends nothing")

	off := roundTrip(t, h.ok(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColScore, "auto_run": false}))
	assert.Equal(t, false, off["column"].(map[string]any)["autoRun"])
	last := h.fake.ColumnUpdates()[len(h.fake.ColumnUpdates())-1]
	assert.Equal(t, false, last.ProcessorConfig["run_settings"].(map[string]any)["auto_trigger"])

	h.fails(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColName}, "invalid_arguments")
	h.fails(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColName, "auto_run": true}, "invalid_arguments")
	h.fails(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "formula": "1"}, "invalid_arguments")
	h.fails(t, "update_column", map[string]any{"table_id": fakeapi.TableID, "column_id": "00000000-0000-4000-8000-000000000000", "name": "x"}, "not_found")
}

func TestUpdateColumnFormulaAndInputs(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, ids := h.newTable(t)
	formula := roundTrip(t, h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "F", "kind": "formula", "formula": "UPPER({{First name}})"}))
	formulaID := formula["column"].(map[string]any)["id"].(string)

	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": formulaID, "formula": "LOWER({{Last name}})", "auto_run": true})
	last := h.fake.ColumnUpdates()[len(h.fake.ColumnUpdates())-1]
	assert.Equal(t, "LOWER({{"+ids["Last name"]+"}})", last.DerivedConfig["formula"])
	rs := last.DerivedConfig["run_settings"].(map[string]any)
	assert.Equal(t, true, rs["auto_trigger"])
	assert.Equal(t, []any{ids["Last name"]}, rs["depends_on"])
	h.fails(t, "update_column", map[string]any{"table_id": tableID, "column_id": formulaID, "formula": "{{F}}"}, "invalid_arguments")

	enrich := roundTrip(t, h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Company", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
	}))
	enrichID := enrich["column"].(map[string]any)["id"].(string)
	h.ok(t, "update_column", map[string]any{
		"table_id": tableID, "column_id": enrichID,
		"inputs":         map[string]any{"company_domain": map[string]any{"column": "Last name"}},
		"integration_id": fakeapi.IntegrationID,
	})
	last = h.fake.ColumnUpdates()[len(h.fake.ColumnUpdates())-1]
	assert.Equal(t, map[string]any{"company_domain": ids["Last name"]}, last.ProcessorConfig["input_mapping"])
	require.NotNil(t, last.AccountID)
	h.fails(t, "update_column", map[string]any{
		"table_id": tableID, "column_id": enrichID,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}, "api_key": map[string]any{"value": "k"}},
	}, "invalid_arguments")
}

func TestCredentialName(t *testing.T) {
	for _, n := range []string{"Authorization", "cookie", "X-API-Key", "api-key", "api_key", "apiKey", "access_token", "client_secret", "password", "licenseKey", "key", "Proxy-Authorization"} {
		assert.True(t, credentialName(n), n)
	}
	for _, n := range []string{"keyword", "keywords", "company_domain", "monkey_name", "full_name"} {
		assert.False(t, credentialName(n), n)
	}
}

func TestCreateTableManyColumnsWaitsForTheLimiter(t *testing.T) {
	limited := newBuildHarness(t)
	limited.setLimiter(rate.NewLimiter(rate.Every(5*time.Millisecond), 2))
	cols := make([]any, 0, maxCreateTableColumns)
	for i := 0; i < maxCreateTableColumns; i++ {
		cols = append(cols, map[string]any{"name": fmt.Sprintf("C%d", i)})
	}
	res := roundTrip(t, limited.ok(t, "create_table", map[string]any{"name": "Wide", "columns": cols}))
	assert.Len(t, res["columns"], maxCreateTableColumns)
}

// M3/I3: add_column's result carries column names from the table, so it has the notice, and
// its childColumns list is fitted to the wire cap.
func TestAddColumnResultHasNotice(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	got := roundTrip(t, h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "Notes", "kind": "text"}))
	assert.Equal(t, NamesNotice, got["notice"])
	assert.NotNil(t, got["childColumns"])
}

// m4: add_column and update_column results carry column names, not a data field: the notice
// says so.
func TestColumnResultsNoticeNamesTheNameFields(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	res := h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "Notes", "kind": "text"})
	assert.Equal(t, NamesNotice, res["notice"])
	colID := res["column"].(map[string]any)["id"].(string)
	res = h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": colID, "name": "More notes"})
	assert.Equal(t, NamesNotice, res["notice"])
}
