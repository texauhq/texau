package mcpbridge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// Review 5, m5-1: every paid kind is priced from its own catalog entry, and a kind texau-mcp
// cannot price is refused, never priced at 0.
func TestNewPaidColumnOnScheduledTableIsPricedPerKind(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   map[string]any
		perRow float64
	}{
		{"ai", map[string]any{"kind": "ai", "prompt": "Pitch {{Domain}}", "model_id": fakeapi.ModelID}, 0.5},
		{"waterfall", map[string]any{"kind": "waterfall", "waterfall_template_id": fakeapi.WaterfallTemplateID,
			"inputs": map[string]any{"full_name": map[string]any{"column": "First name"}, "company_domain": map[string]any{"column": "Domain"}}}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
			tableID, _ := scheduledPaidTable(t, h)
			args := map[string]any{"table_id": tableID, "name": "New " + tc.name, "acknowledge_scheduled_table": true}
			for k, v := range tc.args {
				args[k] = v
			}
			got := roundTrip(t, h.ok(t, "add_column", args))
			tick := got["scheduledRun"].(map[string]any)
			rows := float64(h.fake.TableRowCount(tableID))
			require.Positive(t, rows)
			assert.InDelta(t, tc.perRow*rows, tick["credits"].(float64), 1e-9)
		})
	}

	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	for _, kind := range []string{"text", "formula", "something_new"} {
		_, err := newColumnPerRow(context.Background(), h.client, fakeapi.WorkspaceID, addColumnArgs{Kind: kind}, requests.CreateColumnRequest{})
		_ = requireToolCode(t, err, "unpriced_columns")
	}
	_, err := newColumnPerRow(context.Background(), h.client, fakeapi.WorkspaceID, addColumnArgs{Kind: "ai"},
		requests.CreateColumnRequest{ProcessorConfig: map[string]any{"promptConfig": map[string]any{"modelId": "no-such-model"}}})
	_ = requireToolCode(t, err, "unpriced_columns")
}

// Review 5, m5-2: a hidden character in a key is flagged even when the cleaned key would
// collide with another key.
func TestHiddenCharacterInACollidingKeyIsFlagged(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	h.fake.SetCell(fakeapi.TableID, fakeapi.Row1, fakeapi.ColScore, map[string]any{"a\u200b": "x", "a": "y"})
	_, code, wire := h.call(t, "read_rows", map[string]any{"table_id": fakeapi.TableID, "limit": 1})
	require.Empty(t, code, wire)
	assert.Contains(t, wire, `"containsHiddenCharacters":true`)
	assert.True(t, hasHiddenText(map[string]any{"a\u200b": "x", "a": "y"}))
	assert.True(t, hasHiddenText([]any{1, map[string]any{"k": "v\u202e"}}))
	assert.False(t, hasHiddenText(map[string]any{"a": []any{"b", 2.0, nil}}))
}

// Review 5, m5-3: in token mode cell values come back exact, and a cell shaped like a column
// does not change a column's verdict.
func TestTokenModeCellValuesAreExactAndNeverVerdicts(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	fakeCol := map[string]any{"id": fakeapi.ColNotify, "agentRunnable": true, "autoRun": true, "columnType": "processor"}
	h.fake.SetCell(fakeapi.TableID, fakeapi.Row1, fakeapi.ColScore, fakeCol)
	h.ok(t, "get_table_schema", map[string]any{"table_id": fakeapi.TableID})
	before, ok := h.client.tokenVerdictFor(fakeapi.ColNotify)
	require.True(t, ok)
	require.False(t, before.runnable)

	_, code, wire := h.call(t, "read_rows", map[string]any{"table_id": fakeapi.TableID, "limit": 1})
	require.Empty(t, code, wire)
	assert.NotContains(t, wire, "run_settings", "the cell value was rewritten")
	after, _ := h.client.tokenVerdictFor(fakeapi.ColNotify)
	assert.Equal(t, before, after, "a cell value changed a column's verdict")
}

// Review 5, m5-4: a token without runs:execute is refused before add_rows or import_rows
// write anything when the write would need a price (paid auto-runs), instead of failing
// after the rows exist.
func TestTokenWithoutRunsExecuteIsRefusedBeforeRowsAreCreated(t *testing.T) {
	scopes := []string{"tables:read", "tables:write", "rows:write", "tables:build"}
	h, _ := tokenHarness(t, fakeapi.Options{}, scopes, true, "", allowAutoRun)
	tableID, cols := h.newTable(t)
	addPaidAutoRun(h, tableID, cols["Domain"])
	before := h.fake.TableRowCount(tableID)
	res := h.fails(t, "add_rows", map[string]any{"table_id": tableID, "allow_auto_run": true,
		"rows": []any{map[string]any{cols["Domain"]: "y.example"}}}, "insufficient_scope")
	assert.Equal(t, true, res["notStarted"])
	assert.Contains(t, res["message"], "runs:execute")
	assert.Equal(t, before, h.fake.TableRowCount(tableID), "rows were created before the refusal")

	path := writeCSV(t, "leads.csv", "Domain\na.example\nb.example\n")
	h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "allow_auto_run": true}, "insufficient_scope")
	assert.Equal(t, before, h.fake.TableRowCount(tableID))
}

// Review 5, m5-5: list_actions and list_templates are offered with a token, as the server
// allows GET /actions and GET /templates; the parts that need other routes are refused.
func TestTokenModeOffersTheCatalogRoutesTheServerAllows(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	names := toolNames(h)
	assert.Contains(t, names, "list_actions")
	assert.Contains(t, names, "list_templates")
	assert.NotContains(t, names, "list_integrations")
	res := roundTrip(t, h.ok(t, "list_actions", map[string]any{}))
	require.NotEmpty(t, res["data"])
	first := res["data"].([]any)[0].(map[string]any)
	assert.NotEmpty(t, first["id"])
	assert.NotEmpty(t, first["name"], "the token list carries the display name")
	assert.Contains(t, res["tokenNote"], "add_column")
	h.fails(t, "list_actions", map[string]any{"catalog": "ai_models"}, "route_not_allowed")
	h.fails(t, "list_actions", map[string]any{"action_id": fakeapi.ActionCompanyProfile}, "route_not_allowed")
	tpl := roundTrip(t, h.ok(t, "list_templates", map[string]any{}))
	assert.NotNil(t, tpl["data"])
	h.fails(t, "list_templates", map[string]any{"kind": "waterfall"}, "route_not_allowed")

	readOnly, _ := tokenHarness(t, fakeapi.Options{}, []string{"tables:read"}, false, "")
	assert.Contains(t, toolNames(readOnly), "list_actions")
	assert.NotContains(t, toolNames(readOnly), "list_templates", "GET /templates needs tables:build")
}

// Review 5, m5-10: cancelling a tool call also stops the first read of the token's details.
func TestTokenWorkspaceReadEndsWithTheCall(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	apiURL := srv.URL + "/api/v1"
	store := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	require.NoError(t, store.SaveAPIToken(testAPIToken, apiURL))
	c := NewClient(Config{APIURL: apiURL, MaxCreditsPerRun: 50}, store, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.ResolveWorkspace(ctx, "")
	require.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second, "the read did not end with the call")
}

// With a token the server sends templates as {id, templateName} only (review 2026-12-12).
func TestTokenListTemplatesIsMinimal(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, false, "")
	res := roundTrip(t, h.ok(t, "list_templates", map[string]any{}))
	items := res["data"].([]any)
	require.NotEmpty(t, items)
	first := items[0].(map[string]any)
	assert.NotEmpty(t, first["id"])
	assert.NotEmpty(t, first["name"])
	assert.NotContains(t, first, "description")
	assert.NotEmpty(t, res["tokenNote"])
}
