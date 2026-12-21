package mcpbridge

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// failNth answers status to the nth request (1-based) matching method and path suffix.
func failNth(method, suffix string, n int32, status int) func(string, string) int {
	var seen atomic.Int32
	return func(m, p string) int {
		if m == method && strings.HasSuffix(p, suffix) && seen.Add(1) == n {
			return status
		}
		return 0
	}
}

// A create_table that fails after the workbook landed says what was created, so the agent
// does not create it again; one that fails after some columns says which.
func TestCreateTablePartialFailuresSayWhatLanded(t *testing.T) {
	t.Run("table create fails after a new workbook", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{FailRequest: failNth(http.MethodPost, "/api/v1/tables", 1, http.StatusUnprocessableEntity)}, true, fakeapi.WorkspaceID)
		res := h.fails(t, "create_table", map[string]any{"name": "T", "workbook_name": "W",
			"columns": []map[string]any{{"name": "A"}}}, "upstream_error")
		assert.NotEmpty(t, res["workbookId"])
		assert.Contains(t, res["message"], "the workbook was created but the table was not")
		assert.Equal(t, UpstreamNotice, res["notice"], "the message quotes the server's error text")
	})
	t.Run("table create fails in an existing workbook", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
		wb := h.ok(t, "create_table", map[string]any{"name": "T0", "workbook_name": "W", "columns": []map[string]any{{"name": "A"}}})["workbookId"]
		h2 := newFakeHarness(t, fakeapi.Options{FailRequest: failNth(http.MethodPost, "/api/v1/tables", 1, http.StatusUnprocessableEntity)}, true, fakeapi.WorkspaceID)
		res := h2.fails(t, "create_table", map[string]any{"name": "T", "workbook_id": wb,
			"columns": []map[string]any{{"name": "A"}}}, "upstream_error")
		assert.Nil(t, res["workbookId"], "nothing landed: a plain error")
	})
	t.Run("second column fails", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{FailRequest: failNth(http.MethodPost, "/columns", 2, http.StatusUnprocessableEntity)}, true, fakeapi.WorkspaceID)
		res := roundTrip(t, h.fails(t, "create_table", map[string]any{"name": "T", "workbook_name": "W",
			"columns": []map[string]any{{"name": "A"}, {"name": "B"}, {"name": "C"}}}, "upstream_error"))
		assert.NotEmpty(t, res["tableId"])
		assert.Len(t, res["columnsCreated"], 1)
		assert.Equal(t, []any{"B", "C"}, res["columnsMissing"])
		assert.Contains(t, res["message"], "the table (tableId) and 1 of 3 column(s) were created")
		assert.Nil(t, res["outcomeUnknown"])
	})
	t.Run("second column gets no answer", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{FailRequest: failNth(http.MethodPost, "/columns", 2, http.StatusBadGateway)}, true, fakeapi.WorkspaceID)
		res := roundTrip(t, h.fails(t, "create_table", map[string]any{"name": "T", "workbook_name": "W",
			"columns": []map[string]any{{"name": "A"}, {"name": "B"}}}, "upstream_error"))
		assert.Equal(t, true, res["outcomeUnknown"], "the second column may exist")
		assert.Len(t, res["columnsCreated"], 1)
		assert.Contains(t, res["message"], "get_table_schema")
	})
}

// An AI column whose auto-run could not be turned on after it was created is reported as
// created with auto-run off, not as a failure to create it.
func TestAddAIColumnAutoRunOnFailureSaysTheColumnExists(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{FailRequest: failNth(http.MethodPatch, "", 1, http.StatusUnprocessableEntity)}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, _ := h.newTable(t)
	res := roundTrip(t, h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "Opener", "kind": "ai",
		"prompt": "Write about {{Domain}}", "auto_run": true}, "upstream_error"))
	col := res["column"].(map[string]any)
	assert.NotEmpty(t, col["id"])
	assert.Equal(t, false, col["autoRun"])
	assert.Contains(t, res["message"], "the column was created with auto-run off")
}

// add_rows that created rows and then could not price their auto-run says what landed (empty
// rows, no values) and carries the notice for the quoted server text.
func TestAddRowsStoppedBeforeValuesKeepsTheNotice(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{FailEstimate: true}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, cols := h.newTable(t)
	addPaidAutoRun(h, tableID, cols["Domain"])
	res := roundTrip(t, h.fails(t, "add_rows", map[string]any{"table_id": tableID,
		"rows": []any{map[string]any{cols["Domain"]: "acme.example"}}, "allow_auto_run": true}, "upstream_error"))
	assert.Equal(t, false, res["valuesWritten"])
	assert.Len(t, res["rowIds"], 1)
	assert.Equal(t, UpstreamNotice, res["notice"])
	assert.Empty(t, h.fake.Runs())
}

// The estimate does not price an out column that runs an action (the backend skips it unless
// it is an outgoing webhook, which is refused earlier), so a run whose auto-run reaches one is
// refused as unpriced, even with side effects allowed. Without that check the run would spend
// on the action with no estimate.
func TestRunReachingAnActionOutColumnIsUnpriced(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowSideEffects)
	tableID, cols := h.newTable(t)
	addPaidAutoRun(h, tableID, cols["Domain"])
	const outID = "a1000000-0000-4000-8000-0000000000f7"
	h.fake.AddColumn(tableID, responses.ColumnResponse{
		ID: outID, DisplayName: "Push", ColumnType: "out", DataType: "json", ColumnOrder: 99,
		ActionID: strPtr(fakeapi.ActionCompanyProfile),
		OutConfig: map[string]any{
			"action_id":    fakeapi.ActionCompanyProfile,
			"type":         "ACTION",
			"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{paidTriggerID}},
		},
	})
	addPlainRow(t, h, tableID, cols)
	res := h.fails(t, "run_table", map[string]any{"table_id": tableID, "column_ids": []string{paidTriggerID},
		"row_limit": 1, "max_credits": 5}, "unpriced_columns")
	assert.Contains(t, res["message"], outID)
	assert.Empty(t, h.fake.Runs())
}
