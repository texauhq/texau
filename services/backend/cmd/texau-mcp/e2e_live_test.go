//go:build e2e_live

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestE2ELiveReadSession logs in to a running self-hosted backend and runs the read tools only.
// It writes nothing and starts no run. Set TEXAU_E2E_API_URL (ending in /api/v1),
// TEXAU_E2E_EMAIL and TEXAU_E2E_PASSWORD to run it:
//
//	go test -tags e2e_live ./cmd/texau-mcp/ -run Live -count=1 -v
func TestE2ELiveReadSession(t *testing.T) {
	apiURL := os.Getenv("TEXAU_E2E_API_URL")
	email := os.Getenv("TEXAU_E2E_EMAIL")
	password := os.Getenv("TEXAU_E2E_PASSWORD")
	if apiURL == "" || email == "" || password == "" {
		t.Skip("set TEXAU_E2E_API_URL, TEXAU_E2E_EMAIL and TEXAU_E2E_PASSWORD to run against a live backend")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "texau-mcp")
	goBin, err := exec.LookPath("go")
	if err != nil {
		goBin = filepath.Join(runtime.GOROOT(), "bin", "go")
	}
	build := exec.Command(goBin, "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	require.NoError(t, build.Run())

	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "TEXAU_") {
			env = append(env, kv)
		}
	}
	env = append(env, "TEXAU_API_URL="+apiURL, "TEXAU_MCP_TOKEN_FILE="+filepath.Join(dir, "cfg", "token"))

	login := exec.Command(bin, "login", "--email", email)
	login.Env = env
	login.Stdin = strings.NewReader(password + "\n")
	var loginErr bytes.Buffer
	login.Stderr = &loginErr
	require.NoError(t, login.Run(), "login: %s", loginErr.String())
	t.Cleanup(func() {
		logout := exec.Command(bin, "logout")
		logout.Env = env
		_ = logout.Run()
	})

	cmd := exec.Command(bin, "serve")
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = stdin.Close()
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
		}
	})
	reader := bufio.NewReaderSize(stdout, 1<<20)

	id := 0
	call := func(method string, params any) json.RawMessage {
		t.Helper()
		id++
		raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		require.NoError(t, err)
		_, err = stdin.Write(append(raw, '\n'))
		require.NoError(t, err)
		line, err := reader.ReadBytes('\n')
		require.NoError(t, err, "stderr: %s", stderr.String())
		require.LessOrEqual(t, len(line), 65536+200, "%s response line too large", method)
		var resp struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		require.NoError(t, json.Unmarshal(line, &resp))
		require.JSONEq(t, fmt.Sprint(id), string(resp.ID))
		require.Nil(t, resp.Error, "%s: %+v", method, resp.Error)
		return resp.Result
	}
	tool := func(name string, args map[string]any) map[string]any {
		t.Helper()
		raw := call("tools/call", map[string]any{"name": name, "arguments": args})
		var res struct {
			StructuredContent map[string]any `json:"structuredContent"`
			IsError           bool           `json:"isError"`
		}
		require.NoError(t, json.Unmarshal(raw, &res))
		require.False(t, res.IsError, "%s failed: %v", name, res.StructuredContent)
		return res.StructuredContent
	}

	call("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "e2e-live", "version": "1"}})
	_, err = stdin.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"))
	require.NoError(t, err)

	workspaces, _ := tool("list_workspaces", map[string]any{})["workspaces"].([]any)
	require.NotEmpty(t, workspaces, "the user has no workspace")
	wsID, _ := workspaces[0].(map[string]any)["id"].(string)
	require.NotEmpty(t, wsID)

	tables, _ := tool("list_tables", map[string]any{"workspace_id": wsID})["tables"].([]any)
	if len(tables) == 0 {
		t.Log("the first workspace has no table; skipping get_table_schema and read_rows")
		return
	}
	tableID, _ := tables[0].(map[string]any)["id"].(string)
	require.NotEmpty(t, tableID)
	schema := tool("get_table_schema", map[string]any{"workspace_id": wsID, "table_id": tableID})
	require.NotNil(t, schema["columns"])
	rows := tool("read_rows", map[string]any{"workspace_id": wsID, "table_id": tableID, "limit": 5})
	require.NotNil(t, rows["notice"])
	data, _ := rows["data"].([]any)
	require.LessOrEqual(t, len(data), 5)
}
