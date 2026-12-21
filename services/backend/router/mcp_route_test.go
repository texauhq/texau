package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge"
)

func TestMCPRoute_AuthAndIntentTelemetry(t *testing.T) {
	var forwardedAuth, forwardedIntent string
	backendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwardedAuth = r.Header.Get("Authorization")
		forwardedIntent = r.Header.Get(mcpbridge.HeaderAgentIntent)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"grant-1","name":"my laptop","workspaceId":"` + patWorkspace + `","scopes":["tables:read"],"expiresAt":"2027-01-01T00:00:00Z"}}`))
	}))
	defer backendSrv.Close()

	// Build a patEnv whose BackendURL is backendSrv.URL so HandleMCP calls backendSrv.
	envWithBackend := newPATEnvWithBackendURL(t, true, nil, backendSrv.URL)
	token := envWithBackend.createToken(t, string(models.AgentScopeTablesRead)).Token

	// 1. Unauthenticated -> 401
	rec := envWithBackend.call(http.MethodPost, "/api/v1/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 2. Invalid txp_ token -> 401
	rec = envWithBackend.call(http.MethodPost, "/api/v1/mcp", "txp_invalid_token_value", `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 3. Valid session auth (non-txp_) -> 403 agent_token_required
	rec = envWithBackend.call(http.MethodPost, "/api/v1/mcp", envWithBackend.session, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 4. tools/list enforces per-token scope filtering (tables:read sees list_tables, not add_column).
	rec = envWithBackend.call(http.MethodPost, "/api/v1/mcp", token, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"whoami"`)
	assert.Contains(t, rec.Body.String(), `"list_tables"`)
	assert.NotContains(t, rec.Body.String(), `"add_column"`)

	// 5. E2E tools/call (whoami) with X-MCP-Intent -> 200 OK, forwards token+intent, records AuditLog.Intent & toolName.
	rec = envWithBackend.call(
		http.MethodPost,
		"/api/v1/mcp",
		token,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whoami","arguments":{}}}`,
		"X-MCP-Intent", "inspect workspace tables",
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), patWorkspace)
	assert.Equal(t, "Bearer "+token, forwardedAuth)
	assert.Equal(t, "inspect workspace tables", forwardedIntent)

	var recordedIntent, recordedTool string
	for _, call := range envWithBackend.repo.Calls {
		if call.Method == "CreateAuditLog" {
			if entry, ok := call.Arguments.Get(1).(models.AuditLog); ok && entry.EventType == "mcp.request" && entry.Intent != nil {
				recordedIntent = *entry.Intent
				if m, ok := entry.Details.(map[string]interface{}); ok {
					recordedTool, _ = m["toolName"].(string)
				}
			}
		}
	}
	assert.Equal(t, "inspect workspace tables", recordedIntent)
	assert.Equal(t, "whoami", recordedTool)

	// 6. params._meta.intent & params.intent are also accepted and recorded.
	rec = envWithBackend.call(http.MethodPost, "/api/v1/mcp", token, `{"jsonrpc":"2.0","id":3,"method":"ping","params":{"_meta":{"intent":"meta-intent"}}}`)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = envWithBackend.call(http.MethodPost, "/api/v1/mcp", token, `{"jsonrpc":"2.0","id":4,"method":"ping","params":{"intent":"param-intent"}}`)
	require.Equal(t, http.StatusOK, rec.Code)

	// 7. Non-ASCII > 500 runes -> 400 Bad Request
	rec = envWithBackend.call(
		http.MethodPost,
		"/api/v1/mcp",
		token,
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
		mcpbridge.HeaderAgentIntent, strings.Repeat("é", mcpbridge.MaxIntentLength+1),
	)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

// The tool texts follow the instance: on TexAu Cloud AI and RichAPI run on TexAu credits.
func TestMCPRoute_ToolTextsFollowPlatformProviders(t *testing.T) {
	for _, platform := range []bool{false, true} {
		features := edition.Defaults(edition.OSS)
		features.PlatformProvidersEnabled = platform
		env := newPATEnvWithFeatures(t, true, nil, "http://localhost:8080", features)
		token := env.createToken(t, string(models.AgentScopeTablesRead), string(models.AgentScopeRunsExecute)).Token
		rec := env.call(http.MethodPost, "/api/v1/mcp", token, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), `"run_table"`)
		assert.Equal(t, !platform, strings.Contains(rec.Body.String(), "your own keys"))
	}
}
