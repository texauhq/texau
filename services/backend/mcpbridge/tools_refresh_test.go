package mcpbridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Review 5, m5-7: when the token's scopes could not be read at start, the tool list is read
// again later, and the client is told when it changes.
func TestToolListIsReadAgainAfterAFailedStart(t *testing.T) {
	ok := func(context.Context, json.RawMessage) (*ToolResult, error) {
		return &ToolResult{Structured: map[string]any{"ok": true}}, nil
	}
	whoami := Tool{Name: "whoami", ReadOnly: true, Handler: ok}
	tables := Tool{Name: "list_tables", ReadOnly: true, Handler: ok}
	var attempts atomic.Int32
	refresh := func(context.Context) ([]Tool, error) {
		if attempts.Add(1) == 1 {
			return []Tool{whoami}, errors.New("network down")
		}
		return []Tool{whoami, tables}, nil
	}

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	srv := NewServer(newTestLogger(), []Tool{whoami})
	srv.RetryToolsWith(refresh)
	srv.toolsRetryEvery = 0
	go func() { _ = srv.Serve(context.Background(), inR, outW); _ = outW.Close() }()
	s := &testSession{inW: inW, outR: bufio.NewReader(outR), outRaw: outR}
	t.Cleanup(func() { _ = inW.Close() })

	s.sendLine(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	first := s.readLine(t)
	assert.NotContains(t, first, "list_tables", "the first retry failed")

	// A tools/call retries too; the list changed, so the client is told.
	s.sendLine(t, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whoami","arguments":{}}}`)
	var lines []string
	for len(lines) < 2 {
		lines = append(lines, s.readLine(t))
	}
	joined := strings.Join(lines, "")
	assert.Contains(t, joined, `"method":"notifications/tools/list_changed"`)
	assert.Contains(t, joined, `"id":2`)

	s.sendLine(t, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	assert.Contains(t, s.readLine(t), "list_tables")
	require.Equal(t, int32(2), attempts.Load(), "no more reads after one succeeded")

	s.sendLine(t, `{"jsonrpc":"2.0","id":4,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	assert.Contains(t, s.readLine(t), `"listChanged":true`)
}
