package mcpbridge

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// fakeHarness runs the tools against the in-memory fake API with a real login.
type fakeHarness struct {
	fake   *fakeapi.Fake
	cfg    Config
	tools  map[string]Tool
	token  string
	client *Client
}

// setLimiter replaces the client's local rate limiter (tests use an unlimited one by default).
func (h *fakeHarness) setLimiter(l *rate.Limiter) {
	h.client.limiter = l
}

// newFakeHarness builds the tools with a test Config; mods change it before the tools are built.
func newFakeHarness(t *testing.T, opts fakeapi.Options, writes bool, workspaceID string, mods ...func(*Config)) *fakeHarness {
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
	client := NewClient(cfg, store, nil)
	client.limiter = rate.NewLimiter(rate.Inf, 1)
	_, err := client.Login(context.Background(), fakeapi.Email, fakeapi.Password)
	require.NoError(t, err)
	token, err := store.Load()
	require.NoError(t, err)

	h := &fakeHarness{fake: fake, cfg: cfg, tools: map[string]Tool{}, token: token, client: client}
	for _, tool := range BuildTools(cfg, client) {
		h.tools[tool.Name] = tool
	}
	return h
}

var importDirs sync.Map

// testImportDir is one import folder per top-level test, shared by its subtests and harnesses.
func testImportDir(t *testing.T) string {
	t.Helper()
	root := strings.SplitN(t.Name(), "/", 2)[0]
	if dir, ok := importDirs.Load(root); ok {
		return dir.(string)
	}
	dir, err := os.MkdirTemp("", "texau-mcp-import-")
	require.NoError(t, err)
	actual, loaded := importDirs.LoadOrStore(root, dir)
	if loaded {
		_ = os.RemoveAll(dir)
		return actual.(string)
	}
	t.Cleanup(func() {
		importDirs.Delete(root)
		_ = os.RemoveAll(dir)
	})
	return dir
}

func noImportDir(cfg *Config) { cfg.ImportDir = "" }

func allowSideEffects(cfg *Config) { cfg.AllowSideEffectActions = true }

func allowAutoRun(cfg *Config) { cfg.AllowAutoRun = true }

// call runs a tool and returns its structured result, the stable code (empty on success) and
// the whole wire JSON.
func (h *fakeHarness) call(t *testing.T, name string, args any) (map[string]any, string, string) {
	t.Helper()
	tool, ok := h.tools[name]
	require.True(t, ok, "tool %q not registered", name)
	raw, err := json.Marshal(args)
	require.NoError(t, err)
	srv := NewServer(nil, nil)
	res := srv.invokeTool(context.Background(), tool, raw)
	wire, err := json.Marshal(formatToolResult(res))
	require.NoError(t, err)
	require.LessOrEqual(t, len(wire), MaxResultBytes, "%s result is %d bytes on the wire", name, len(wire))
	require.NotContains(t, string(wire), h.token, "%s result contains the session token", name)
	code := ""
	if res.IsError {
		code, _ = res.Structured["code"].(string)
	}
	return res.Structured, code, string(wire)
}

func (h *fakeHarness) ok(t *testing.T, name string, args any) map[string]any {
	t.Helper()
	res, code, wire := h.call(t, name, args)
	require.Empty(t, code, "%s failed: %s", name, wire)
	return res
}

func (h *fakeHarness) fails(t *testing.T, name string, args any, wantCode string) map[string]any {
	t.Helper()
	res, code, wire := h.call(t, name, args)
	require.Equal(t, wantCode, code, "%s: %s", name, wire)
	return res
}

// roundTrip re-decodes a structured result the way a client sees it.
func roundTrip(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}
