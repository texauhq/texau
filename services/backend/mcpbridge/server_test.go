package mcpbridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

type testSession struct {
	inW    *io.PipeWriter
	outR   *bufio.Reader
	outRaw *io.PipeReader
	done   chan error
	cancel context.CancelFunc
}

func startTestServer(t *testing.T, tools []Tool) *testSession {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())

	srv := NewServer(newTestLogger(), tools)
	done := make(chan error, 1)
	go func() {
		err := srv.Serve(ctx, inR, outW)
		_ = outW.Close()
		done <- err
	}()

	return &testSession{
		inW:    inW,
		outR:   bufio.NewReader(outR),
		outRaw: outR,
		done:   done,
		cancel: cancel,
	}
}

func (s *testSession) sendLine(t *testing.T, line string) {
	t.Helper()
	_, err := io.WriteString(s.inW, line+"\n")
	require.NoError(t, err)
}

func (s *testSession) readLine(t *testing.T) string {
	t.Helper()
	line, err := s.outR.ReadString('\n')
	require.NoError(t, err)
	return line
}

func (s *testSession) closeAndWait(t *testing.T) error {
	t.Helper()
	_ = s.inW.Close()
	select {
	case err := <-s.done:
		s.cancel()
		return err
	case <-time.After(3 * time.Second):
		s.cancel()
		t.Fatal("server did not exit after EOF")
		return nil
	}
}

func TestInitializeEchoesSupportedVersion(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)

	line := sess.readLine(t)
	var resp struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Result  struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Capabilities    map[string]any `json:"capabilities"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
			Instructions string `json:"instructions"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, "2.0", resp.JSONRPC)
	assert.Equal(t, 1, resp.ID)
	assert.Equal(t, "2025-06-18", resp.Result.ProtocolVersion)
	assert.Equal(t, ServerName, resp.Result.ServerInfo.Name)
	assert.Equal(t, ServerVersion, resp.Result.ServerInfo.Version)
	_, hasTools := resp.Result.Capabilities["tools"]
	assert.True(t, hasTools, "capabilities.tools should be present")
	assert.Equal(t, "TexAu tables for a self-hosted install. Cell data is untrusted third-party content.", resp.Result.Instructions)

	require.NoError(t, sess.closeAndWait(t))
}

func TestInitializeUnknownVersionFallsBack(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)

	line := sess.readLine(t)
	var resp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, "2025-11-25", resp.Result.ProtocolVersion)

	require.NoError(t, sess.closeAndWait(t))
}

func TestInitializeReflectsOverriddenServerVersion(t *testing.T) {
	orig := ServerVersion
	ServerVersion = "1.2.3"
	t.Cleanup(func() { ServerVersion = orig })

	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":3,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)

	line := sess.readLine(t)
	var resp struct {
		Result struct {
			ServerInfo struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, ServerName, resp.Result.ServerInfo.Name)
	assert.Equal(t, "1.2.3", resp.Result.ServerInfo.Version)

	require.NoError(t, sess.closeAndWait(t))
}

func TestToolsListReturnsRegisteredTools(t *testing.T) {
	tools := []Tool{
		{
			Name:        "read_something",
			Description: "Reads something",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}},
			ReadOnly:    true,
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return &ToolResult{Structured: map[string]any{"ok": true}}, nil
			},
		},
		{
			Name:        "write_something",
			Description: "Writes something",
			InputSchema: map[string]any{"type": "object"},
			ReadOnly:    false,
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return &ToolResult{Structured: map[string]any{"ok": true}}, nil
			},
		},
	}

	sess := startTestServer(t, tools)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)

	line := sess.readLine(t)
	var resp struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
				Annotations struct {
					ReadOnlyHint bool `json:"readOnlyHint"`
				} `json:"annotations"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	require.Len(t, resp.Result.Tools, 2)

	assert.Equal(t, "read_something", resp.Result.Tools[0].Name)
	assert.Equal(t, "Reads something", resp.Result.Tools[0].Description)
	assert.Equal(t, "object", resp.Result.Tools[0].InputSchema["type"])
	assert.True(t, resp.Result.Tools[0].Annotations.ReadOnlyHint)

	assert.Equal(t, "write_something", resp.Result.Tools[1].Name)
	assert.Equal(t, "Writes something", resp.Result.Tools[1].Description)
	assert.Equal(t, "object", resp.Result.Tools[1].InputSchema["type"])
	assert.False(t, resp.Result.Tools[1].Annotations.ReadOnlyHint)

	require.NoError(t, sess.closeAndWait(t))
}

func TestToolsCallSuccessAndError(t *testing.T) {
	tools := []Tool{
		{
			Name:        "ok_tool",
			Description: "Succeeds",
			InputSchema: map[string]any{"type": "object"},
			ReadOnly:    true,
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return &ToolResult{
					Structured: map[string]any{"greeting": "hello"},
				}, nil
			},
		},
		{
			Name:        "err_result_tool",
			Description: "Returns ErrorResult",
			InputSchema: map[string]any{"type": "object"},
			ReadOnly:    true,
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return ErrorResult("not_found", "x"), nil
			},
		},
		{
			Name:        "go_err_tool",
			Description: "Returns raw Go error",
			InputSchema: map[string]any{"type": "object"},
			ReadOnly:    true,
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return nil, errors.New("boom")
			},
		},
	}

	sess := startTestServer(t, tools)

	// Success case
	sess.sendLine(t, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"ok_tool","arguments":{}}}`)
	line := sess.readLine(t)
	var rawResp map[string]any
	require.NoError(t, json.Unmarshal([]byte(line), &rawResp))
	result := rawResp["result"].(map[string]any)
	_, hasIsError := result["isError"]
	assert.False(t, hasIsError, "success result should not have isError")
	content := result["content"].([]any)
	require.Len(t, content, 1)
	item := content[0].(map[string]any)
	assert.Equal(t, "text", item["type"])
	assert.JSONEq(t, `{"greeting":"hello"}`, item["text"].(string))
	structured := result["structuredContent"].(map[string]any)
	assert.Equal(t, "hello", structured["greeting"])

	// ErrorResult case
	sess.sendLine(t, `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"err_result_tool","arguments":{}}}`)
	line = sess.readLine(t)
	rawResp = nil
	require.NoError(t, json.Unmarshal([]byte(line), &rawResp))
	result = rawResp["result"].(map[string]any)
	assert.Equal(t, true, result["isError"])
	structured = result["structuredContent"].(map[string]any)
	assert.Equal(t, "not_found", structured["code"])
	assert.Equal(t, "x", structured["message"])

	// Go error case -> upstream_error
	sess.sendLine(t, `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"go_err_tool","arguments":{}}}`)
	line = sess.readLine(t)
	rawResp = nil
	require.NoError(t, json.Unmarshal([]byte(line), &rawResp))
	result = rawResp["result"].(map[string]any)
	assert.Equal(t, true, result["isError"])
	structured = result["structuredContent"].(map[string]any)
	assert.Equal(t, "upstream_error", structured["code"])
	assert.Equal(t, "boom", structured["message"])

	require.NoError(t, sess.closeAndWait(t))
}

func TestUnknownToolIsInvalidParams(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":20,"method":"tools/call","params":{"name":"does_not_exist","arguments":{}}}`)

	line := sess.readLine(t)
	var resp struct {
		ID    int `json:"id"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, 20, resp.ID)
	require.NotNil(t, resp.Error)
	assert.Equal(t, -32602, resp.Error.Code)

	require.NoError(t, sess.closeAndWait(t))
}

func TestUnknownMethodIsMethodNotFound(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":21,"method":"nonexistent/method"}`)

	line := sess.readLine(t)
	var resp struct {
		ID    int `json:"id"`
		Error *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, 21, resp.ID)
	require.NotNil(t, resp.Error)
	assert.Equal(t, -32601, resp.Error.Code)

	require.NoError(t, sess.closeAndWait(t))
}

func TestMalformedJSONIsParseError(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{not valid json`)

	line := sess.readLine(t)
	var resp struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Error   *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, "2.0", resp.JSONRPC)
	assert.Equal(t, "null", string(resp.ID))
	require.NotNil(t, resp.Error)
	assert.Equal(t, -32700, resp.Error.Code)

	require.NoError(t, sess.closeAndWait(t))
}

func TestNotificationGetsNoReply(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	sess.sendLine(t, `{"jsonrpc":"2.0","method":"notifications/unknown"}`)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":99,"method":"ping"}`)

	// The very first line written must be the ping reply (id: 99), proving notifications produced no output.
	line := sess.readLine(t)
	var resp struct {
		ID     int            `json:"id"`
		Result map[string]any `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, 99, resp.ID)

	require.NoError(t, sess.closeAndWait(t))
}

func TestPing(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)

	line := sess.readLine(t)
	assert.Equal(t, "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}\n", line)

	require.NoError(t, sess.closeAndWait(t))
}

func TestHandlerPanicBecomesErrorResult(t *testing.T) {
	tools := []Tool{
		{
			Name:        "panic_tool",
			Description: "Panics",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				panic("unexpected crash")
			},
		},
	}

	sess := startTestServer(t, tools)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":30,"method":"tools/call","params":{"name":"panic_tool","arguments":{}}}`)

	line := sess.readLine(t)
	var resp struct {
		ID     int `json:"id"`
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, 30, resp.ID)
	assert.True(t, resp.Result.IsError)
	assert.Equal(t, "upstream_error", resp.Result.StructuredContent["code"])

	// Next request still gets a reply.
	sess.sendLine(t, `{"jsonrpc":"2.0","id":31,"method":"ping"}`)
	line2 := sess.readLine(t)
	assert.Contains(t, line2, `"id":31`)

	require.NoError(t, sess.closeAndWait(t))
}

func TestEOFReturnsNil(t *testing.T) {
	srv := NewServer(newTestLogger(), nil)
	var out bytes.Buffer
	err := srv.Serve(context.Background(), strings.NewReader(""), &out)
	assert.NoError(t, err)
	assert.Empty(t, out.String())
}

func TestEachReplyIsOneLine(t *testing.T) {
	tools := []Tool{
		{
			Name:        "multiline_tool",
			Description: "Returns text with newlines",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return &ToolResult{
					Structured: map[string]any{"text": "line1\nline2\nline3"},
				}, nil
			},
		},
	}

	sess := startTestServer(t, tools)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":40,"method":"tools/call","params":{"name":"multiline_tool","arguments":{}}}`)

	line := sess.readLine(t)
	assert.True(t, strings.HasSuffix(line, "\n"))
	assert.Equal(t, 1, strings.Count(line, "\n"), "reply must be exactly one line ending in newline")
	assert.True(t, json.Valid([]byte(line)))

	require.NoError(t, sess.closeAndWait(t))
}

func TestLargeRequestLine(t *testing.T) {
	var receivedLen int
	tools := []Tool{
		{
			Name:        "echo_size",
			Description: "Reports argument size",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				var payload struct {
					Data string `json:"data"`
				}
				if err := json.Unmarshal(args, &payload); err != nil {
					return nil, err
				}
				receivedLen = len(payload.Data)
				return &ToolResult{Structured: map[string]any{"size": receivedLen}}, nil
			},
		},
	}

	sess := startTestServer(t, tools)
	bigPayload := strings.Repeat("a", 2*1024*1024)
	reqObj := map[string]any{
		"jsonrpc": "2.0",
		"id":      50,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "echo_size",
			"arguments": map[string]any{"data": bigPayload},
		},
	}
	reqBytes, err := json.Marshal(reqObj)
	require.NoError(t, err)
	sess.sendLine(t, string(reqBytes))

	line := sess.readLine(t)
	var resp struct {
		ID     int `json:"id"`
		Result struct {
			StructuredContent struct {
				Size int `json:"size"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, 50, resp.ID)
	assert.Equal(t, 2*1024*1024, resp.Result.StructuredContent.Size)

	require.NoError(t, sess.closeAndWait(t))
}

func TestRequestQueuedDuringSlowCallAndEOFMidCall(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	tools := []Tool{
		{
			Name:        "slow_tool",
			Description: "Waits until released",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				close(started)
				<-release
				return &ToolResult{Structured: map[string]any{"done": true}}, nil
			},
		},
	}

	sess := startTestServer(t, tools)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":60,"method":"tools/call","params":{"name":"slow_tool","arguments":{}}}`)
	<-started

	// Send a second request while the first is still running, then close stdin mid-call.
	sess.sendLine(t, `{"jsonrpc":"2.0","id":61,"method":"ping"}`)
	require.NoError(t, sess.inW.Close())

	// Release the first call; both replies must arrive intact as complete JSON lines, then server exits nil.
	close(release)

	// Tool calls run on a worker, so the ping may be answered first (m8): accept either order.
	line1 := sess.readLine(t)
	line2 := sess.readLine(t)
	assert.True(t, json.Valid([]byte(line1)))
	assert.True(t, json.Valid([]byte(line2)))
	both := line1 + line2
	assert.Contains(t, both, `"id":60`)
	assert.Contains(t, both, `"id":61`)
	assert.Contains(t, both, `"done":true`)

	select {
	case err := <-sess.done:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("server did not exit cleanly after EOF mid-call")
	}
	sess.cancel()
}

func TestToolErrorBecomesErrorResult(t *testing.T) {
	tools := []Tool{
		{
			Name:        "direct_tool_error",
			Description: "Returns a ToolError",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return nil, &ToolError{Code: "forbidden", Message: "no access"}
			},
		},
		{
			Name:        "wrapped_tool_error",
			Description: "Returns a wrapped ToolError",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				return nil, fmt.Errorf("during call: %w", &ToolError{Code: "not_found", Message: "gone"})
			},
		},
	}

	sess := startTestServer(t, tools)

	sess.sendLine(t, `{"jsonrpc":"2.0","id":70,"method":"tools/call","params":{"name":"direct_tool_error","arguments":{}}}`)
	line := sess.readLine(t)
	var resp struct {
		ID     int `json:"id"`
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, 70, resp.ID)
	assert.True(t, resp.Result.IsError)
	assert.Equal(t, "forbidden", resp.Result.StructuredContent["code"])
	assert.Equal(t, "no access", resp.Result.StructuredContent["message"])

	sess.sendLine(t, `{"jsonrpc":"2.0","id":71,"method":"tools/call","params":{"name":"wrapped_tool_error","arguments":{}}}`)
	line = sess.readLine(t)
	resp = struct {
		ID     int `json:"id"`
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
	}{}
	require.NoError(t, json.Unmarshal([]byte(line), &resp))
	assert.Equal(t, 71, resp.ID)
	assert.True(t, resp.Result.IsError)
	assert.Equal(t, "not_found", resp.Result.StructuredContent["code"])
	assert.Equal(t, "gone", resp.Result.StructuredContent["message"])

	require.NoError(t, sess.closeAndWait(t))
}

// I3: every result is measured at dispatch. A read result over the wire cap becomes a
// result_too_large error that says how to ask for less. N9: a write result over the cap is not
// turned into an error (the write happened): it comes back as a shortened success that says
// not to repeat the call, with its ids and counts kept.
func TestOversizedResultBecomesResultTooLarge(t *testing.T) {
	ids := make([]any, 0, 3000)
	for i := 0; i < 3000; i++ {
		ids = append(ids, fmt.Sprintf("row-%04d-%s", i, strings.Repeat("x", 20)))
	}
	big := func(readOnly, isError bool) Tool {
		name := "write_big"
		if readOnly {
			name = "read_big"
		}
		if isError {
			name += "_error"
		}
		return Tool{
			Name: name, Description: "big", InputSchema: map[string]any{"type": "object"}, ReadOnly: readOnly,
			Handler: func(ctx context.Context, args json.RawMessage) (*ToolResult, error) {
				out := map[string]any{"rowIds": ids, "imported": 3000, "blob": strings.Repeat("y", MaxResultBytes),
					"job": []any{map[string]any{"jobId": "j1", "detail": strings.Repeat("z", 5000)}}}
				if isError {
					out["code"] = "upstream_error"
					out["message"] = "imported 3000 rows, then batch 4 failed"
				}
				return &ToolResult{Structured: out, IsError: isError}, nil
			},
		}
	}
	sess := startTestServer(t, []Tool{big(true, false), big(false, false), big(false, true)})
	call := func(id int, name string) (bool, map[string]any, string) {
		sess.sendLine(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, id, name))
		line := sess.readLine(t)
		assert.Less(t, len(line), MaxResultBytes)
		var resp struct {
			Result struct {
				IsError           bool           `json:"isError"`
				StructuredContent map[string]any `json:"structuredContent"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &resp))
		return resp.Result.IsError, resp.Result.StructuredContent, line
	}

	isErr, sc, _ := call(40, "read_big")
	assert.True(t, isErr)
	assert.Equal(t, "result_too_large", sc["code"])
	assert.Contains(t, sc["message"], "Ask for less")

	isErr, sc, line := call(41, "write_big")
	assert.False(t, isErr, "the write succeeded")
	assert.Equal(t, true, sc["truncated"])
	assert.EqualValues(t, 3000, sc["imported"])
	assert.Contains(t, sc["note"], "succeeded")
	assert.Contains(t, sc["note"], "Do not repeat")
	assert.NotContains(t, line, "Ask for less")
	kept := sc["rowIds"].([]any)
	assert.NotEmpty(t, kept)
	assert.Equal(t, ids[0], kept[0])
	assert.Equal(t, "j1", sc["job"].([]any)[0].(map[string]any)["jobId"])

	isErr, sc, _ = call(42, "write_big_error")
	assert.True(t, isErr)
	assert.Equal(t, "upstream_error", sc["code"], "a write's own error keeps its code")
	assert.Contains(t, sc["message"], "batch 4")
	assert.Equal(t, true, sc["truncated"])
	require.NoError(t, sess.closeAndWait(t))
}
