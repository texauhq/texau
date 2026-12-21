package mcpbridge

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// Review 5, I5-2: add_rows created the row, then the server refused the cell write. The result
// said "Nothing was done" and carried notStarted, so an agent would add the rows again.
func TestAddRowsRefusedAfterTheRowsLandedIsReportedAsPartial(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	tableID, cols := h.newTable(t)
	h.fake.SetAgentRefusal(http.MethodPatch, "/cells/bulk", fakeapi.AgentRefusal{Status: 503, Code: "agent_table_busy", RetryAfter: 2})
	res := h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{cols["Domain"]: "y.example"}}}, "table_busy")
	assert.Nil(t, res["notStarted"], "rows were created: notStarted must not be set")
	assert.Equal(t, true, res["partial"])
	require.Len(t, res["rowIds"], 1)
	msg := res["message"].(string)
	assert.NotContains(t, msg, "Nothing was done")
	assert.Contains(t, msg, "created 1 empty row")
	assert.Contains(t, msg, "update_cells")
	assert.Contains(t, msg, "Do not call add_rows again")
}

func TestCreateTableColumnRefusedAfterTheTableLandedIsReportedAsPartial(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	h.fake.SetAgentRefusal(http.MethodPost, "/columns", fakeapi.AgentRefusal{Status: 409, Code: "agent_column_not_allowed"})
	res := roundTrip(t, h.fails(t, "create_table", map[string]any{"name": "Leads", "columns": []any{
		map[string]any{"name": "First"}, map[string]any{"name": "Second"},
	}}, "column_not_allowed"))
	assert.Nil(t, res["notStarted"])
	assert.Equal(t, true, res["partial"])
	assert.NotEmpty(t, res["tableId"])
	assert.Equal(t, []any{"First", "Second"}, res["columnsMissing"])
	msg := res["message"].(string)
	assert.NotContains(t, msg, "Nothing was done")
	assert.Contains(t, msg, "Do not call create_table again")
	assert.Contains(t, msg, "add_column")
}

func TestCreateTableRefusedAfterTheWorkbookLandedIsReportedAsPartial(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	h.fake.SetAgentRefusal(http.MethodPost, "/tables", fakeapi.AgentRefusal{Status: 503, Code: "agent_table_busy", RetryAfter: 1})
	res := h.fails(t, "create_table", map[string]any{"name": "Leads"}, "table_busy")
	assert.Nil(t, res["notStarted"])
	assert.Equal(t, true, res["partial"])
	assert.NotEmpty(t, res["workbookId"])
	assert.Contains(t, res["message"], "workbook_id")
}

// Any tool: once a write reached the server, an error never says notStarted.
func TestNotStartedIsDroppedOnceAWriteLanded(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	tool := Tool{Name: "two_writes", Handler: func(ctx context.Context, _ json.RawMessage) (*ToolResult, error) {
		body := map[string]any{"workspaceId": fakeapi.WorkspaceID, "name": "WB"}
		if err := h.client.Do(ctx, http.MethodPost, "/workbooks", nil, "", body, nil); err != nil {
			return nil, err
		}
		return nil, &ToolError{Code: "table_busy", NotStarted: true, Message: "Nothing was done. Wait."}
	}}
	res := NewServer(nil, nil).invokeTool(context.Background(), tool, json.RawMessage(`{}`))
	assert.Nil(t, res.Structured["notStarted"])
	assert.Equal(t, true, res.Structured["partial"])
	assert.NotContains(t, res.Structured["message"], "Nothing was done")
	assert.Contains(t, res.Structured["message"], "Do not repeat the whole call")

	// A refusal before any write keeps notStarted.
	first := Tool{Name: "refused", Handler: func(ctx context.Context, _ json.RawMessage) (*ToolResult, error) {
		return nil, &ToolError{Code: "table_busy", NotStarted: true, Message: "Nothing was done."}
	}}
	res = NewServer(nil, nil).invokeTool(context.Background(), first, json.RawMessage(`{}`))
	assert.Equal(t, true, res.Structured["notStarted"])
	assert.Nil(t, res.Structured["partial"])
}
