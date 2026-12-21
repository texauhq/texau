package mcpbridge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	testWorkspaceID = "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22"
	testTableID     = "2f1f0b1e-8c52-4b25-9a1d-1f6a0c9f8a11"
	testColumnID    = "b6f8e2a4-3c1d-4e5f-8a9b-0c1d2e3f4a5b"
)

type seenRequest struct {
	Method    string
	Path      string
	Query     url.Values
	Workspace string
	HasWSHdr  bool
}

type fakeAPI struct {
	mu       sync.Mutex
	requests []seenRequest
	handler  http.HandlerFunc
}

func (f *fakeAPI) seen() []seenRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]seenRequest, len(f.requests))
	copy(out, f.requests)
	return out
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, body any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	require.NoError(t, json.NewEncoder(w).Encode(body))
}

// newReadToolsFixture starts a fake API, saves a token and returns the read tools by name.
func newReadToolsFixture(t *testing.T, workspaceDefault string, handler http.HandlerFunc) (map[string]Tool, *fakeAPI) {
	t.Helper()
	api := &fakeAPI{handler: handler}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasWS := r.Header[http.CanonicalHeaderKey("X-Workspace-Id")]
		api.mu.Lock()
		api.requests = append(api.requests, seenRequest{
			Method:    r.Method,
			Path:      r.URL.Path,
			Query:     r.URL.Query(),
			Workspace: r.Header.Get("X-Workspace-Id"),
			HasWSHdr:  hasWS,
		})
		api.mu.Unlock()
		api.handler(w, r)
	}))
	t.Cleanup(srv.Close)

	store := TokenStore{Path: filepath.Join(t.TempDir(), "texau", "token")}
	require.NoError(t, store.Save("tok-read", srv.URL+"/api/v1"))
	cfg := Config{
		APIURL:           srv.URL + "/api/v1",
		WorkspaceID:      workspaceDefault,
		MaxCreditsPerRun: 50,
		TokenFile:        store.Path,
	}
	client := NewClient(cfg, store, nil)
	// Paging walks make many calls; the limiter has its own tests.
	client.limiter = rate.NewLimiter(rate.Inf, 1)
	byName := map[string]Tool{}
	for _, tool := range BuildTools(cfg, client) {
		byName[tool.Name] = tool
	}
	return byName, api
}

func callTool(t *testing.T, tools map[string]Tool, name string, args string) *ToolResult {
	t.Helper()
	tool, ok := tools[name]
	require.True(t, ok, "tool %s not built", name)
	res, err := tool.Handler(context.Background(), json.RawMessage(args))
	if err != nil {
		return errorToToolResult(err)
	}
	require.NotNil(t, res)
	return res
}

func requireCode(t *testing.T, res *ToolResult, code string) string {
	t.Helper()
	require.True(t, res.IsError, "expected error result, got %v", res.Structured)
	assert.Equal(t, code, res.Structured["code"])
	msg, _ := res.Structured["message"].(string)
	return msg
}

// roundTripStructured marshals and decodes structuredContent the way an MCP client sees it.
func roundTripStructured(t *testing.T, res *ToolResult) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(res.Structured)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(encoded, &out))
	return out
}

func notCalled(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected HTTP call %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// readToolNames are the tools served without TEXAU_MCP_ENABLE_WRITES, in order.
var readToolNames = []string{
	"list_workspaces", "list_tables", "get_table_schema", "read_rows", "get_run_status",
	"whoami", "get_credit_balance", "list_integrations", "list_actions", "list_templates",
	"get_integration_schemas", "validate_integration_bundle", "export_integration_bundle",
}

// writeToolNames are the tools TEXAU_MCP_ENABLE_WRITES=true adds, in order.
var writeToolNames = []string{
	"update_cells", "add_rows", "estimate_run", "run_table", "cancel_run",
	"create_table", "clone_template", "add_column", "update_column", "import_rows", "test_column",
	"test_package_auth", "test_action_draft", "import_integration_bundle",
}

func TestBuildToolsReadOnlyNamesAndSchemas(t *testing.T) {
	tools := BuildTools(Config{APIURL: "http://localhost:8080/api/v1"}, NewClient(Config{}, TokenStore{}, nil))
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
		assert.True(t, tool.ReadOnly, tool.Name)
		assert.NotEmpty(t, tool.Description, tool.Name)
		require.NotNil(t, tool.Handler, tool.Name)
		assert.Equal(t, "object", tool.InputSchema["type"], tool.Name)
		assert.Equal(t, false, tool.InputSchema["additionalProperties"], tool.Name)
		_, hasRequired := tool.InputSchema["required"]
		assert.True(t, hasRequired, tool.Name)
	}
	assert.Equal(t, readToolNames, names)

	byName := map[string]Tool{}
	for _, tool := range tools {
		byName[tool.Name] = tool
	}
	assert.Equal(t, []string{"table_id"}, byName["read_rows"].InputSchema["required"])
	assert.Equal(t, []string{"table_id"}, byName["get_table_schema"].InputSchema["required"])
	assert.Equal(t, []string{"table_id"}, byName["get_run_status"].InputSchema["required"])
	assert.Equal(t, []string{}, byName["list_tables"].InputSchema["required"])
}

func TestListWorkspaces(t *testing.T) {
	role := "owner"
	tools, api := newReadToolsFixture(t, testWorkspaceID, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"message": "Workspaces Fetched Successfully",
			"data": []responses.WorkspaceResponse{{
				ID:        testWorkspaceID,
				Name:      "Sales",
				OrgID:     "org-1",
				Role:      &role,
				IsActive:  true,
				CreatedAt: time.Now(),
			}},
		})
	})

	res := callTool(t, tools, "list_workspaces", `{}`)
	require.False(t, res.IsError, res.Structured)
	out := roundTripStructured(t, res)
	assert.Equal(t, []any{map[string]any{
		"id":             testWorkspaceID,
		"name":           "Sales",
		"organizationId": "org-1",
		"role":           "owner",
	}}, out["workspaces"])

	seen := api.seen()
	require.Len(t, seen, 1)
	assert.Equal(t, http.MethodGet, seen[0].Method)
	assert.Equal(t, "/api/v1/workspaces", seen[0].Path)
	assert.False(t, seen[0].HasWSHdr, "list_workspaces must not send X-Workspace-Id")
}

func TestListTables(t *testing.T) {
	workbookID := "wb-1"
	tools, api := newReadToolsFixture(t, "", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"data": []responses.TableResponse{{
				ID:           testTableID,
				Name:         "Leads",
				WorkbookID:   &workbookID,
				WorkbookName: "Q4",
				RowCount:     12,
				ColumnCount:  4,
				Columns:      []responses.ColumnResponse{},
			}},
			"pagination": responses.PaginationResponse{Total: 1, Page: 1, Limit: 100, TotalPages: 1},
		})
	})

	res := callTool(t, tools, "list_tables", `{"workspace_id":"`+testWorkspaceID+`"}`)
	require.False(t, res.IsError, res.Structured)
	out := roundTripStructured(t, res)
	assert.Equal(t, []any{map[string]any{
		"id":           testTableID,
		"name":         "Leads",
		"workbookId":   "wb-1",
		"workbookName": "Q4",
		"rowCount":     float64(12),
		"columnCount":  float64(4),
	}}, out["tables"])
	assert.Equal(t, false, out["truncated"])

	seen := api.seen()
	require.Len(t, seen, 1)
	assert.Equal(t, http.MethodGet, seen[0].Method)
	assert.Equal(t, "/api/v1/workspaces/"+testWorkspaceID+"/tables", seen[0].Path)
	assert.Equal(t, "100", seen[0].Query.Get("limit"))
	assert.Equal(t, "1", seen[0].Query.Get("page"))
	assert.Equal(t, testWorkspaceID, seen[0].Workspace)
}

func TestGetTableSchema(t *testing.T) {
	tools, api := newReadToolsFixture(t, testWorkspaceID, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"message": "Table instance retrieved successfully",
			"data": responses.TableResponse{
				ID:   testTableID,
				Name: "Leads",
				Columns: []responses.ColumnResponse{
					{ID: "c-input", ColumnName: "email", DisplayName: "Email", ColumnType: "static", DataType: "string"},
					{ID: "c-http", ColumnName: "hook", DisplayName: "Hook", ColumnType: "processor", DataType: "json",
						ProcessorConfig: map[string]interface{}{"http_endpoint": map[string]interface{}{
							"url":     "https://example.com",
							"headers": map[string]interface{}{"Authorization": "secret-value"},
						}}},
					{ID: "c-formula", ColumnName: "domain", DisplayName: "Domain", ColumnType: "derived", DataType: "string"},
				},
			},
		})
	})

	res := callTool(t, tools, "get_table_schema", `{"table_id":"`+testTableID+`"}`)
	require.False(t, res.IsError, res.Structured)
	whole := roundTripStructured(t, res)
	assert.Equal(t, UntrustedNotice, whole["notice"])
	out := whole["data"].(map[string]any)
	assert.Equal(t, map[string]any{"id": testTableID, "name": "Leads"}, out["table"])
	cols, ok := out["columns"].([]any)
	require.True(t, ok)
	require.Len(t, cols, 3)
	assert.Equal(t, map[string]any{
		"id": "c-input", "name": "email", "displayName": "Email", "columnType": "static",
		"dataType": "string", "runnable": false, "sendsHttp": false, "autoRun": false,
		"agentRunnable": true,
	}, cols[0])
	assert.Equal(t, true, cols[1].(map[string]any)["runnable"])
	assert.Equal(t, true, cols[1].(map[string]any)["sendsHttp"])
	assert.Equal(t, false, cols[1].(map[string]any)["agentRunnable"])
	assert.Equal(t, true, cols[2].(map[string]any)["runnable"])
	assert.Equal(t, false, cols[2].(map[string]any)["sendsHttp"])

	encoded, err := json.Marshal(res.Structured)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "secret-value", "processor config must not leak")

	seen := api.seen()
	require.Len(t, seen, 2)
	assert.Equal(t, http.MethodGet, seen[0].Method)
	assert.Equal(t, "/api/v1/tables/"+testTableID, seen[0].Path)
	assert.Equal(t, testWorkspaceID, seen[0].Workspace)
	// The schedule flags come from the table list (GET by id never fills them); this fixture
	// answers the list with the table response, which does not list it, so the state is unknown.
	assert.Equal(t, "/api/v1/workspaces/"+testWorkspaceID+"/tables", seen[1].Path)
	assert.Equal(t, testWorkspaceID, seen[1].Workspace)
	assert.Contains(t, whole["scheduleNote"], "could not tell")
}

func TestReadRowsInvalidArguments(t *testing.T) {
	tools, api := newReadToolsFixture(t, testWorkspaceID, notCalled(t))
	cases := map[string]string{
		"limit zero":        `{"table_id":"` + testTableID + `","limit":0}`,
		"negative limit":    `{"table_id":"` + testTableID + `","limit":-5}`,
		"negative offset":   `{"table_id":"` + testTableID + `","offset":-1}`,
		"fractional offset": `{"table_id":"` + testTableID + `","offset":1.5}`,
		"page is gone":      `{"table_id":"` + testTableID + `","page":1}`,
		"non-uuid table":    `{"table_id":"../../workspaces"}`,
		"missing table":     `{}`,
		"unknown field":     `{"table_id":"` + testTableID + `","filter":"x"}`,
		"bad workspace id":  `{"table_id":"` + testTableID + `","workspace_id":"nope"}`,
		"not an object":     `[1,2]`,
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			res := callTool(t, tools, "read_rows", args)
			requireCode(t, res, "invalid_arguments")
		})
	}
	assert.Empty(t, api.seen())
}

func TestNonUUIDTableIDMakesNoHTTPCall(t *testing.T) {
	tools, api := newReadToolsFixture(t, testWorkspaceID, notCalled(t))
	for _, name := range []string{"get_table_schema", "read_rows", "get_run_status"} {
		res := callTool(t, tools, name, `{"table_id":"not-a-uuid"}`)
		msg := requireCode(t, res, "invalid_arguments")
		assert.Contains(t, msg, "table_id", name)
	}
	assert.Empty(t, api.seen())
}

func TestNoWorkspaceAnywhere(t *testing.T) {
	tools, api := newReadToolsFixture(t, "", notCalled(t))
	for name, args := range map[string]string{
		"list_tables":      `{}`,
		"get_table_schema": `{"table_id":"` + testTableID + `"}`,
		"read_rows":        `{"table_id":"` + testTableID + `"}`,
		"get_run_status":   `{"table_id":"` + testTableID + `"}`,
	} {
		res := callTool(t, tools, name, args)
		msg := requireCode(t, res, "invalid_arguments")
		assert.Contains(t, msg, "list_workspaces", name)
	}
	assert.Empty(t, api.seen())
}

func TestGetRunStatus(t *testing.T) {
	started := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	tools, api := newReadToolsFixture(t, testWorkspaceID, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, responses.ActiveJobsResponse{Jobs: []responses.ActiveJob{{
			JobID:     "job-1",
			ColumnIDs: []string{testColumnID},
			StartedAt: started,
			Done:      3,
			Total:     10,
			Columns:   map[string]responses.ActiveJobColumnProgress{},
		}}})
	})

	res := callTool(t, tools, "get_run_status", `{"table_id":"`+testTableID+`"}`)
	require.False(t, res.IsError, res.Structured)
	out := roundTripStructured(t, res)
	assert.Equal(t, true, out["running"])
	assert.Equal(t, []any{map[string]any{
		"jobId":     "job-1",
		"columnIds": []any{testColumnID},
		"startedAt": started.Format(time.RFC3339),
		"done":      float64(3),
		"total":     float64(10),
	}}, out["activeJobs"])

	seen := api.seen()
	require.Len(t, seen, 1)
	assert.Equal(t, http.MethodGet, seen[0].Method)
	assert.Equal(t, "/api/v1/tables/"+testTableID+"/jobs/active", seen[0].Path)
	assert.Equal(t, testWorkspaceID, seen[0].Workspace)
}

func TestGetRunStatusIdle(t *testing.T) {
	tools, _ := newReadToolsFixture(t, testWorkspaceID, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, responses.ActiveJobsResponse{Jobs: []responses.ActiveJob{}})
	})
	res := callTool(t, tools, "get_run_status", `{"table_id":"`+testTableID+`"}`)
	require.False(t, res.IsError, res.Structured)
	out := roundTripStructured(t, res)
	assert.Equal(t, false, out["running"])
	assert.Equal(t, []any{}, out["activeJobs"])
}

func TestReadToolForbidden(t *testing.T) {
	tools, _ := newReadToolsFixture(t, testWorkspaceID, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusForbidden, map[string]any{"message": "not a member of this workspace"})
	})
	res := callTool(t, tools, "read_rows", `{"table_id":"`+testTableID+`"}`)
	msg := requireCode(t, res, "forbidden")
	assert.Equal(t, "not a member of this workspace", msg)
}

func TestReadToolNotLoggedIn(t *testing.T) {
	cfg := Config{
		APIURL:      "http://127.0.0.1:1/api/v1",
		WorkspaceID: testWorkspaceID,
		TokenFile:   filepath.Join(t.TempDir(), "missing", "token"),
	}
	client := NewClient(cfg, TokenStore{Path: cfg.TokenFile}, nil)
	byName := map[string]Tool{}
	for _, tool := range BuildTools(cfg, client) {
		byName[tool.Name] = tool
	}
	res := callTool(t, byName, "list_workspaces", `{}`)
	requireCode(t, res, "not_logged_in")
}

func TestColumnSendsHTTP(t *testing.T) {
	assert.False(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "processor"}))
	assert.False(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"prompt_config": map[string]interface{}{}}}))
	assert.True(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"http_endpoint": map[string]interface{}{"url": "https://x"}}}))
	assert.False(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"http_endpoint": nil}}))
}

func TestColumnSendsHTTPOutgoingWebhook(t *testing.T) {
	assert.True(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "out",
		OutConfig: map[string]interface{}{"type": "OUTGOING", "isActive": true}}))
	assert.True(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "out",
		OutConfig: map[string]interface{}{"type": "OUTGOING", "isActive": false}}),
		"an inactive outgoing webhook can be switched on without texau-mcp seeing it")
	wh := "a0000000-0000-4000-8000-000000000001"
	assert.True(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "out", WebhookConfigID: &wh}))
	assert.False(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "datasource", WebhookConfigID: &wh}),
		"an incoming-webhook datasource column receives HTTP, it does not send it")
	action := "a0000000-0000-4000-8000-000000000002"
	assert.False(t, ColumnSendsHTTP(responses.ColumnResponse{ColumnType: "out", ActionID: &action}))
}
