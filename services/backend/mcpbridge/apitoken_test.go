package mcpbridge

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

var allScopes = []string{"tables:read", "tables:write", "rows:write", "runs:execute", "tables:build"}

// tokenHarness is a fakeHarness signed in with a personal access token instead of a password.
func tokenHarness(t *testing.T, opts fakeapi.Options, scopes []string, writes bool, workspaceID string, mods ...func(*Config)) (*fakeHarness, *bytes.Buffer) {
	t.Helper()
	fake := fakeapi.New(opts)
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	store := TokenStore{Path: filepath.Join(t.TempDir(), "texau", "token")}
	cfg := Config{
		APIURL:           srv.URL + "/api/v1",
		WorkspaceID:      workspaceID,
		EnableWrites:     writes,
		MaxCreditsPerRun: 50,
		MaxRowsPerRun:    100,
		TokenFile:        store.Path,
		ImportDir:        testImportDir(t),
	}
	for _, mod := range mods {
		mod(&cfg)
	}
	logs := &bytes.Buffer{}
	logger := logrus.New()
	logger.SetOutput(logs)
	logger.SetLevel(logrus.DebugLevel)
	logger.SetFormatter(&logrus.JSONFormatter{})
	client := NewClient(cfg, store, logger)
	client.limiter = rate.NewLimiter(rate.Inf, 1)
	token := fake.IssueAPIToken("Claude Desktop", scopes, time.Now().Add(24*time.Hour))
	info, err := client.LoginWithAPIToken(context.Background(), token)
	require.NoError(t, err)
	require.Equal(t, fakeapi.WorkspaceID, info.WorkspaceID)

	tools, err := ToolsForSession(context.Background(), cfg, client)
	require.NoError(t, err)
	h := &fakeHarness{fake: fake, cfg: cfg, tools: map[string]Tool{}, token: token, client: client}
	for _, tool := range tools {
		h.tools[tool.Name] = tool
	}
	t.Cleanup(func() {
		assert.NotContains(t, logs.String(), token, "the API token is in the logs")
		assert.NotContains(t, logs.String(), token[4:20], "part of the API token is in the logs")
	})
	return h, logs
}

func toolNames(h *fakeHarness) []string {
	var out []string
	for name := range h.tools {
		out = append(out, name)
	}
	return out
}

func TestAPITokenFileRecordsTheKindWithTheSamePermissions(t *testing.T) {
	store := TokenStore{Path: filepath.Join(t.TempDir(), "texau", "token")}
	token := "txp_" + strings.Repeat("A", 43)
	require.NoError(t, store.SaveAPIToken(token, "http://localhost:8080/api/v1"))
	cred, err := store.LoadCredential()
	require.NoError(t, err)
	assert.Equal(t, AuthAPIToken, cred.Kind)
	assert.Equal(t, token, cred.Token)
	loaded, err := store.Load()
	require.NoError(t, err)
	assert.Equal(t, token, loaded)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(store.Path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		dir, err := os.Stat(filepath.Dir(store.Path))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
	}

	// A session token keeps the old one-line file.
	require.NoError(t, store.Save("abc123", "http://localhost:8080/api/v1"))
	cred, err = store.LoadCredential()
	require.NoError(t, err)
	assert.Equal(t, AuthSession, cred.Kind)

	// Not an API token: refused before anything is written.
	assert.Error(t, store.SaveAPIToken("txp_short", "http://localhost:8080/api/v1"))
	assert.Error(t, store.SaveAPIToken(token+"\nkind=session", "http://localhost:8080/api/v1"))

	// A damaged file is not used.
	require.NoError(t, os.WriteFile(store.Path, []byte("kind=api_token\nnot-a-token\n"), 0o600))
	_, err = store.LoadCredential()
	assert.ErrorIs(t, err, ErrDamagedTokenFile)
}

func TestLoginWithAPITokenChecksTheTokenAndTheWorkspace(t *testing.T) {
	fake := fakeapi.New(fakeapi.Options{})
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	newClient := func(ws string) (*Client, TokenStore) {
		store := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
		c := NewClient(Config{APIURL: srv.URL + "/api/v1", WorkspaceID: ws, MaxCreditsPerRun: 50, TokenFile: store.Path}, store, nil)
		return c, store
	}
	token := fake.IssueAPIToken("ci", []string{"tables:read"}, time.Now().Add(time.Hour))

	c, store := newClient("")
	info, err := c.LoginWithAPIToken(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, "ci", info.Name)
	assert.Equal(t, []string{"tables:read"}, info.Scopes)
	cred, err := store.LoadCredential()
	require.NoError(t, err)
	assert.Equal(t, AuthAPIToken, cred.Kind)

	// A TEXAU_WORKSPACE_ID that names another workspace is refused, and nothing is saved.
	c, store = newClient("11111111-1111-4111-8111-111111111111")
	_, err = c.LoginWithAPIToken(context.Background(), token)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "TEXAU_WORKSPACE_ID")
	_, err = store.Load()
	assert.ErrorIs(t, err, ErrNoToken)

	// Not shaped like a token.
	c, _ = newClient("")
	_, err = c.LoginWithAPIToken(context.Background(), "hunter2")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "hunter2")

	// Revoked or expired: one message.
	fake.RevokeAPIToken(token)
	_, err = c.LoginWithAPIToken(context.Background(), token)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Settings → API tokens")
	assert.NotContains(t, err.Error(), token)

	// The server has API tokens switched off.
	other := fake.IssueAPIToken("x", []string{"tables:read"}, time.Now().Add(time.Hour))
	fake.SetAgentAccess(false)
	_, err = c.LoginWithAPIToken(context.Background(), other)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "AGENT_ACCESS_ENABLED")
}

func TestLoginWithAPITokenOnAServerWithoutTokens(t *testing.T) {
	fake := fakeapi.New(fakeapi.Options{NoAgentTokens: true})
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	store := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	c := NewClient(Config{APIURL: srv.URL + "/api/v1", MaxCreditsPerRun: 50, TokenFile: store.Path}, store, nil)
	_, err := c.LoginWithAPIToken(context.Background(), "txp_"+strings.Repeat("b", 43))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support API tokens")
}

func TestAPITokenToolsFollowTheScopes(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, []string{"tables:read"}, true, "")
	names := toolNames(h)
	assert.ElementsMatch(t, []string{"whoami", "list_workspaces", "list_tables", "get_table_schema", "read_rows",
		"get_run_status", "get_credit_balance", "list_actions"}, names)

	h, _ = tokenHarness(t, fakeapi.Options{}, allScopes, false, "")
	for _, name := range toolNames(h) {
		assert.True(t, h.tools[name].ReadOnly, "%s is listed without TEXAU_MCP_ENABLE_WRITES", name)
	}

	h, _ = tokenHarness(t, fakeapi.Options{}, []string{"tables:read", "runs:execute"}, true, "")
	assert.Contains(t, toolNames(h), "run_table")
	assert.Contains(t, toolNames(h), "estimate_run")
	assert.NotContains(t, toolNames(h), "update_cells")
	assert.NotContains(t, toolNames(h), "add_column")

	h, _ = tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	// GET /integrations is not on the server's allow-list: never listed.
	assert.NotContains(t, toolNames(h), "list_integrations")
	assert.Contains(t, toolNames(h), "add_rows")
	assert.Contains(t, toolNames(h), "create_table")
}

func TestAPITokenSessionUsesTheTokensWorkspace(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	res := roundTrip(t, h.ok(t, "read_rows", map[string]any{"table_id": fakeapi.TableID}))
	assert.NotEmpty(t, res["data"])
	for _, line := range h.fake.AgentRequests() {
		assert.True(t, strings.HasSuffix(line, " "), "texau-mcp sent X-Workspace-Id with a token: %s", line)
	}
	h.fails(t, "read_rows", map[string]any{"table_id": fakeapi.TableID, "workspace_id": "11111111-1111-4111-8111-111111111111"},
		"invalid_arguments")

	ws := roundTrip(t, h.ok(t, "list_workspaces", map[string]any{}))
	list := ws["workspaces"].([]any)
	require.Len(t, list, 1)
	assert.Equal(t, fakeapi.WorkspaceID, list[0].(map[string]any)["id"])
}

func TestAPITokenWhoamiNeverShowsTheToken(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, []string{"tables:read", "rows:write"}, true, "")
	res := roundTrip(t, h.ok(t, "whoami", map[string]any{}))
	assert.Equal(t, "api_token", res["authKind"])
	tok := res["apiToken"].(map[string]any)
	assert.Equal(t, []any{"tables:read", "rows:write"}, tok["scopes"])
	assert.NotEmpty(t, tok["expiresAt"])
	assert.Equal(t, fakeapi.WorkspaceID, res["workspace"].(map[string]any)["id"])
	data := res["data"].(map[string]any)
	assert.Equal(t, "Claude Desktop", data["tokenName"])
}

func TestAPITokenRevokedMidSessionGivesOneClearMessage(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	h.ok(t, "read_rows", map[string]any{"table_id": fakeapi.TableID})
	h.fake.RevokeAPIToken(h.token)
	res := h.fails(t, "read_rows", map[string]any{"table_id": fakeapi.TableID}, "api_token_invalid")
	assert.Contains(t, res["message"], "Settings → API tokens")
	assert.Contains(t, res["message"], "Do not retry")

	h2, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	h2.fake.ExpireAPIToken(h2.token)
	res = h2.fails(t, "whoami", map[string]any{}, "api_token_invalid")
	assert.Contains(t, res["message"], "Settings → API tokens")
}

func TestAPITokenRefusalCodesAreMapped(t *testing.T) {
	cases := []struct {
		refusal fakeapi.AgentRefusal
		code    string
		retry   bool
	}{
		{fakeapi.AgentRefusal{Status: 403, Code: "insufficient_scope"}, "insufficient_scope", false},
		{fakeapi.AgentRefusal{Status: 403, Code: "insufficient_role"}, "insufficient_role", false},
		{fakeapi.AgentRefusal{Status: 403, Code: "agent_route_not_allowed"}, "route_not_allowed", false},
		{fakeapi.AgentRefusal{Status: 403, Code: "agent_workspace_mismatch"}, "workspace_mismatch", false},
		{fakeapi.AgentRefusal{Status: 403, Code: "agent_column_not_allowed"}, "column_not_allowed", false},
		{fakeapi.AgentRefusal{Status: 400, Code: "duplicate_json_key"}, "invalid_arguments", false},
		{fakeapi.AgentRefusal{Status: 413, Code: "payload_too_large"}, "payload_too_large", false},
		{fakeapi.AgentRefusal{Status: 401, Code: "AGENT_TOKEN_INSECURE_TRANSPORT"}, "insecure_transport", false},
		{fakeapi.AgentRefusal{Status: 429, Code: "RATE_LIMITED", RetryAfter: 7}, "rate_limited", true},
		{fakeapi.AgentRefusal{Status: 429, Code: "agent_run_limit", RetryAfter: 1800}, "run_limit", true},
		{fakeapi.AgentRefusal{Status: 429, Code: "agent_too_many_inflight_writes", RetryAfter: 1}, "too_many_inflight_writes", true},
		{fakeapi.AgentRefusal{Status: 503, Code: "agent_table_busy", RetryAfter: 2}, "table_busy", true},
		{fakeapi.AgentRefusal{Status: 503, Code: "SERVICE_UNAVAILABLE", Message: "Agent access is temporarily unavailable", RetryAfter: 5}, "agent_access_unavailable", true},
		// Review 5, m5-8: RunTable's credit check (and backpressure) send the same code.
		{fakeapi.AgentRefusal{Status: 503, Code: "SERVICE_UNAVAILABLE", Message: "Could not check credits. Try again.", RetryAfter: 3}, "service_unavailable", true},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			h, _ := tokenHarness(t, fakeapi.Options{EstimateCredits: 4}, allScopes, true, "")
			h.fake.SetAgentRefusal(http.MethodPost, "/run", tc.refusal)
			res := roundTrip(t, h.fails(t, "run_table", map[string]any{
				"table_id": fakeapi.TableID, "column_ids": []any{fakeapi.ColEmail}, "row_limit": 1, "max_credits": 10,
			}, tc.code))
			assert.Equal(t, true, res["notStarted"], "a refusal is a definite 'not started'")
			assert.Nil(t, res["outcomeUnknown"])
			assert.Contains(t, res["message"], "retry")
			if tc.retry {
				assert.Equal(t, float64(tc.refusal.RetryAfter), res["retryAfterSeconds"])
			}
			b := h.client.budget.summary()
			assert.Zero(t, b["creditsUsed"], "the reservation is released")
			assert.Zero(t, b["runsUsed"])
			assert.Empty(t, h.fake.Runs())
		})
	}
}

func TestAPITokenRetryAfterIsHonoured(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	h.fake.SetAgentRefusal(http.MethodGet, "/data", fakeapi.AgentRefusal{Status: 429, Code: "RATE_LIMITED", RetryAfter: 30})
	h.fails(t, "read_rows", map[string]any{"table_id": fakeapi.TableID}, "rate_limited")
	before := len(h.fake.AgentRequests())
	res := roundTrip(t, h.fails(t, "read_rows", map[string]any{"table_id": fakeapi.TableID}, "rate_limited"))
	assert.Len(t, h.fake.AgentRequests(), before, "no request is sent before Retry-After has passed")
	assert.Greater(t, res["retryAfterSeconds"], float64(25))
}

func TestAPITokenGuardsUseTheServersVerdicts(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "", allowSideEffects)
	schema := roundTrip(t, h.ok(t, "get_table_schema", map[string]any{"table_id": fakeapi.TableID}))
	cols := map[string]map[string]any{}
	for _, c := range schema["data"].(map[string]any)["columns"].([]any) {
		m := c.(map[string]any)
		cols[m["id"].(string)] = m
	}
	assert.Equal(t, false, cols[fakeapi.ColNotify]["agentRunnable"])
	assert.Equal(t, true, cols[fakeapi.ColNotify]["sendsHttp"])
	assert.Equal(t, false, cols[fakeapi.ColSummary]["agentRunnable"])
	assert.Equal(t, true, cols[fakeapi.ColEmail]["agentRunnable"])

	// Refused by texau-mcp before the server sees the run, even with the side-effect opt-in.
	h.fails(t, "run_table", map[string]any{"table_id": fakeapi.TableID, "column_ids": []any{fakeapi.ColNotify},
		"row_limit": 1, "max_credits": 10}, "column_not_allowed")
	h.fails(t, "estimate_run", map[string]any{"table_id": fakeapi.TableID, "column_ids": []any{fakeapi.ColEnrich},
		"row_limit": 1}, "column_not_allowed")
	assert.Empty(t, h.fake.Runs())

	// A run on an allowed column goes through, with its estimate, caps and budget.
	res := roundTrip(t, h.ok(t, "run_table", map[string]any{"table_id": fakeapi.TableID, "column_ids": []any{fakeapi.ColEmail},
		"row_limit": 1, "max_credits": 10}))
	assert.Equal(t, true, res["started"])
	require.Len(t, h.fake.Runs(), 1)
	assert.Equal(t, fakeapi.OrganizationID, h.fake.Runs()[0].OrganizationID, "the server uses its own organization")
	credits, runs := budgetUsed(t, h)
	assert.Equal(t, float64(3), credits)
	assert.Equal(t, float64(1), runs)
}

func TestAPITokenWritesStillCheckAutoRuns(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])
	h.fails(t, "update_cells", map[string]any{"table_id": tableID, "edits": []any{
		map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "x.example"},
	}}, "auto_run_refused")
	// Paid columns that need the catalog or AI models cannot be added with a token.
	h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "Co", "kind": "enrichment",
		"action_id": fakeapi.ActionCompanyProfile, "inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}}},
		"route_not_allowed")
	h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "Note", "kind": "text"})
}

func TestAPITokenScheduledTableIsStillGated(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{TableFlagsOnGet: true}, allScopes, true, "")
	tableID, cols := h.newTable(t)
	addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])
	h.fake.SetScheduler(tableID, true)
	h.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{map[string]any{cols["Domain"]: "y.example"}}},
		"scheduled_table_refused")
}

func TestAPITokenLogoutRemovesTheTokenWithoutCallingTheServer(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	before := len(h.fake.AgentRequests())
	require.NoError(t, h.client.Logout(context.Background()))
	_, err := TokenStore{Path: h.cfg.TokenFile}.Load()
	assert.ErrorIs(t, err, ErrNoToken)
	assert.Len(t, h.fake.AgentRequests(), before)
}

// A token never sees run_conditions or the stored trigger_columns, so update_column sends only
// the run_settings keys it changes and the stored rest survives (review 2026-12-12).
func TestTokenUpdateColumnKeepsStoredRunSettings(t *testing.T) {
	h, _ := tokenHarness(t, fakeapi.Options{}, allScopes, true, "")
	tableID, ids := h.newTable(t)
	formula := roundTrip(t, h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "F", "kind": "formula", "formula": "UPPER({{First name}})"}))
	formulaID := formula["column"].(map[string]any)["id"].(string)

	// A person limits the column in the web app.
	var col responses.ColumnResponse
	for _, c := range h.fake.Columns(tableID) {
		if c.ID == formulaID {
			col = c
		}
	}
	cond := map[string]any{"operator": "and", "rules": []any{}}
	col.DerivedConfig["run_settings"] = map[string]any{"auto_trigger": false, "depends_on": []any{ids["First name"]},
		"trigger_columns": []any{ids["Domain"]}, "run_conditions": cond}
	h.fake.RemoveColumn(tableID, formulaID)
	h.fake.AddColumn(tableID, col)

	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": formulaID, "formula": "LOWER({{Last name}})"})
	sent := h.fake.ColumnUpdates()[len(h.fake.ColumnUpdates())-1].DerivedConfig["run_settings"].(map[string]any)
	assert.Equal(t, map[string]any{"depends_on": []any{ids["Last name"]}}, sent)
	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": formulaID, "auto_run": false})
	sent = h.fake.ColumnUpdates()[len(h.fake.ColumnUpdates())-1].DerivedConfig["run_settings"].(map[string]any)
	assert.Equal(t, map[string]any{"auto_trigger": false}, sent)

	for _, c := range h.fake.Columns(tableID) {
		if c.ID == formulaID {
			rs := c.DerivedConfig["run_settings"].(map[string]any)
			assert.Equal(t, cond, rs["run_conditions"])
			assert.Equal(t, []any{ids["Domain"]}, rs["trigger_columns"])
			assert.Equal(t, []any{ids["Last name"]}, rs["depends_on"])
		}
	}
}
