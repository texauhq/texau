package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerServeHTTP_InitializeAndToolsCall(t *testing.T) {
	var seenIntent string
	srv := NewServer(nil, []Tool{
		{
			Name:        "echo_tool",
			Description: "Echoes a message",
			ReadOnly:    true,
			InputSchema: objectSchema(map[string]any{"msg": map[string]any{"type": "string"}}, "msg"),
			Handler: func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
				seenIntent = IntentFromContext(ctx)
				var in struct {
					Msg string `json:"msg"`
				}
				if err := decodeArgs(raw, &in); err != nil {
					return nil, err
				}
				return &ToolResult{Structured: map[string]any{"echo": in.Msg}}, nil
			},
		},
	})

	// 1. Non-POST is refused with 405.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/mcp", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)

	// 2. initialize
	initReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`))
	initReq.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, initReq)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	var initResp rpcSuccessResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &initResp))

	// 3. tools/list
	listReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, listReq)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "echo_tool")

	// 4. tools/call with valid intent header (<= 500 chars)
	callReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo_tool","arguments":{"msg":"hello"}}}`))
	callReq.Header.Set(HeaderAgentIntent, "enriching lead list")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, callReq)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "enriching lead list", seenIntent)
	assert.Contains(t, rec.Body.String(), "hello")

	// 5. Notification -> 202 Accepted
	notifReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, notifReq)
	assert.Equal(t, http.StatusAccepted, rec.Code)

	// 6. Malformed JSON -> 400 Bad Request
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", bytes.NewBufferString(`{not json`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, badReq)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestServerServeHTTP_IntentMax500Chars(t *testing.T) {
	srv := NewServer(nil, nil)

	// Exactly 500 runes -> accepted.
	exact500 := strings.Repeat("a", MaxIntentLength)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set(HeaderAgentIntent, exact500)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 501 runes -> rejected with 400.
	over500 := strings.Repeat("a", MaxIntentLength+1)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set(HeaderAgentIntent, over500)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// Non-ASCII rune boundary: 500 "é" runes (1000 bytes) -> accepted; 501 "é" runes -> 400.
	nonASCII500 := strings.Repeat("é", MaxIntentLength)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("X-MCP-Intent", nonASCII500)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	nonASCII501 := strings.Repeat("é", MaxIntentLength+1)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("X-MCP-Intent", nonASCII501)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// params._meta.intent and params.intent extraction.
	gotMeta, err := ExtractIntent(nil, json.RawMessage(`{"_meta":{"intent":"from-meta"}}`))
	require.NoError(t, err)
	assert.Equal(t, "from-meta", gotMeta)

	gotParam, err := ExtractIntent(nil, json.RawMessage(`{"intent":"from-param"}`))
	require.NoError(t, err)
	assert.Equal(t, "from-param", gotParam)
}

func TestServerServeHTTP_CanceledCallReturns499(t *testing.T) {
	started := make(chan struct{})
	srv := NewServer(nil, []Tool{
		{
			Name:     "slow_tool",
			ReadOnly: true,
			Handler: func(ctx context.Context, _ json.RawMessage) (*ToolResult, error) {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			},
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":"c1","method":"tools/call","params":{"name":"slow_tool","arguments":{}}}`)).WithContext(ctx)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.ServeHTTP(rec, req)
	}()

	<-started
	cancel()
	<-done

	assert.Equal(t, 499, rec.Code)
	assert.Contains(t, rec.Body.String(), `"code":-32800`)
}

func TestNewHostedServerForToken_ScopeFilteringAndIntentForwarding(t *testing.T) {
	var gotAuth, gotIntent string
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotIntent = r.Header.Get(HeaderAgentIntent)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"grant-1","name":"demo","workspaceId":"ws-1","scopes":["tables:read"],"expiresAt":"2027-01-01T00:00:00Z"}}`))
	}))
	defer apiSrv.Close()

	cfg := Config{APIURL: apiSrv.URL + "/api/v1", EnableWrites: true}
	token := "txp_" + strings.Repeat("a", 43)
	info := APITokenInfo{ID: "grant-1", Name: "demo", WorkspaceID: "ws-1", Scopes: []string{"tables:read"}}
	srv := NewHostedServerForToken(cfg, token, info, nil)

	// tools/list should include whoami and list_tables, but NOT add_column or update_cells.
	listReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, listReq)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"whoami"`)
	assert.Contains(t, rec.Body.String(), `"list_tables"`)
	assert.NotContains(t, rec.Body.String(), `"add_column"`)
	assert.NotContains(t, rec.Body.String(), `"update_cells"`)

	// tools/call whoami forwards Bearer token and X-Agent-Intent.
	callReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whoami","arguments":{}}}`))
	callReq.Header.Set(HeaderAgentIntent, "check token identity")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, callReq)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "Bearer "+token, gotAuth)
	assert.Equal(t, "check token identity", gotIntent)
}
