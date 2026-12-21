package mcpbridge

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blockingTool waits until its context is cancelled or release is closed, and reports which.
func blockingTool(started chan<- struct{}, release <-chan struct{}, sawCancel chan<- bool) Tool {
	return Tool{
		Name: "slow", Description: "slow", InputSchema: map[string]any{"type": "object"}, ReadOnly: true,
		Handler: func(ctx context.Context, _ json.RawMessage) (*ToolResult, error) {
			started <- struct{}{}
			select {
			case <-ctx.Done():
				sawCancel <- true
				return nil, ctx.Err()
			case <-release:
				sawCancel <- false
				return &ToolResult{Structured: map[string]any{"done": true}}, nil
			}
		},
	}
}

// m8: a long tool call does not block ping, and notifications/cancelled stops it (no reply is
// sent for a cancelled request).
func TestPingAnswersDuringAToolCallAndCancelStopsIt(t *testing.T) {
	started, release, saw := make(chan struct{}, 1), make(chan struct{}), make(chan bool, 1)
	sess := startTestServer(t, []Tool{blockingTool(started, release, saw)})
	sess.sendLine(t, `{"jsonrpc":"2.0","id":"call-1","method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	<-started
	sess.sendLine(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":2,"result":{}}`, sess.readLine(t))
	sess.sendLine(t, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"call-1","reason":"user"}}`)
	select {
	case cancelled := <-saw:
		assert.True(t, cancelled)
	case <-time.After(3 * time.Second):
		t.Fatal("the tool call was not cancelled")
	}
	sess.sendLine(t, `{"jsonrpc":"2.0","id":3,"method":"ping"}`)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":3,"result":{}}`, sess.readLine(t), "no reply for the cancelled call")
	require.NoError(t, sess.closeAndWait(t))
}

// m8: when stdin closes, a running tool call gets the grace period and is then cancelled, so an import does not keep
// writing after the client has gone.
func TestEOFCancelsTheRunningToolCallAfterTheGrace(t *testing.T) {
	started, release, saw := make(chan struct{}, 1), make(chan struct{}), make(chan bool, 1)
	defer close(release)
	sess := startTestServerWith(t, []Tool{blockingTool(started, release, saw)}, func(s *Server) { s.eofGrace = 50 * time.Millisecond })
	sess.sendLine(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	<-started
	require.NoError(t, sess.closeAndWait(t))
	select {
	case cancelled := <-saw:
		assert.True(t, cancelled)
	case <-time.After(3 * time.Second):
		t.Fatal("the tool call was not cancelled at EOF")
	}
}

// m8: a line over MaxRequestLineBytes is refused with a parse error and the server goes on.
func TestOverlongLineIsRefused(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"`+strings.Repeat("a", MaxRequestLineBytes)+`"}}`)
	var resp struct {
		ID    any `json:"id"`
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(sess.readLine(t)), &resp))
	assert.Nil(t, resp.ID)
	assert.Equal(t, rpcCodeParseError, resp.Error.Code)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":2,"result":{}}`, sess.readLine(t))
	require.NoError(t, sess.closeAndWait(t))
}

// m8: a request id must be a string or a number.
func TestRequestIDMustBeStringOrNumber(t *testing.T) {
	sess := startTestServer(t, nil)
	for _, id := range []string{`{"a":1}`, `[1]`, `true`} {
		sess.sendLine(t, `{"jsonrpc":"2.0","id":`+id+`,"method":"ping"}`)
		assert.JSONEq(t, `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}`, sess.readLine(t), id)
	}
	sess.sendLine(t, `{"jsonrpc":"2.0","id":"x","method":"ping"}`)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":"x","result":{}}`, sess.readLine(t))
	require.NoError(t, sess.closeAndWait(t))
}

// startTestServerWith is startTestServer with a hook that adjusts the server before it serves.
func startTestServerWith(t *testing.T, tools []Tool, adjust func(*Server)) *testSession {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	srv := NewServer(newTestLogger(), tools)
	adjust(srv)
	done := make(chan error, 1)
	go func() {
		err := srv.Serve(ctx, inR, outW)
		_ = outW.Close()
		done <- err
	}()
	return &testSession{inW: inW, outR: bufio.NewReader(outR), outRaw: outR, done: done, cancel: cancel}
}

// m4-4: a tools/call whose id is already queued or running is refused (-32600), so a client
// that reuses an id cannot overwrite the first call's cancel, and cancelling the id still
// stops the first call.
func TestDuplicateRequestIDIsRefused(t *testing.T) {
	started, release, saw := make(chan struct{}, 2), make(chan struct{}), make(chan bool, 2)
	sess := startTestServer(t, []Tool{blockingTool(started, release, saw)})
	sess.sendLine(t, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	<-started
	sess.sendLine(t, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	var resp struct {
		ID    any `json:"id"`
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(sess.readLine(t)), &resp))
	assert.Equal(t, float64(7), resp.ID)
	assert.Equal(t, rpcCodeInvalidRequest, resp.Error.Code)
	assert.Contains(t, resp.Error.Message, "already in use")
	sess.sendLine(t, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}`)
	select {
	case cancelled := <-saw:
		assert.True(t, cancelled, "the first call was cancelled")
	case <-time.After(3 * time.Second):
		t.Fatal("cancelling id 7 did not reach the first call")
	}
	// The id is free again once the worker has finished the call (just after the cancel).
	close(release)
	for attempt := 0; ; attempt++ {
		sess.sendLine(t, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"slow","arguments":{}}}`)
		select {
		case <-started:
			<-saw
			line := sess.readLine(t)
			assert.Contains(t, line, `"id":7`)
			assert.Contains(t, line, `"done":true`)
			require.NoError(t, sess.closeAndWait(t))
			return
		case <-time.After(100 * time.Millisecond):
		}
		assert.Contains(t, sess.readLine(t), "already in use")
		require.Less(t, attempt, 30, "id 7 was never freed")
	}
}

// blockedWriter never returns from Write after the first n writes, like a client that stopped
// reading but keeps the pipe open.
type blockedWriter struct {
	n       int
	blocked chan struct{}
}

func (b *blockedWriter) Write(p []byte) (int, error) {
	if b.n > 0 {
		b.n--
		return len(p), nil
	}
	<-b.blocked
	return 0, io.ErrClosedPipe
}

// m4-5: after EOF, Serve returns even when the worker is stuck writing a reply no one reads.
func TestServeReturnsWhenTheClientStopsReading(t *testing.T) {
	done := Tool{Name: "fast", Description: "fast", InputSchema: map[string]any{"type": "object"}, ReadOnly: true,
		Handler: func(context.Context, json.RawMessage) (*ToolResult, error) {
			return &ToolResult{Structured: map[string]any{"ok": true}}, nil
		}}
	srv := NewServer(newTestLogger(), []Tool{done})
	srv.eofGrace = 50 * time.Millisecond
	w := &blockedWriter{blocked: make(chan struct{})}
	defer close(w.blocked)
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"fast","arguments":{}}}` + "\n")
	finished := make(chan error, 1)
	go func() { finished <- srv.Serve(context.Background(), in, w) }()
	select {
	case err := <-finished:
		_ = err // any outcome is fine: it must only return
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return while the worker was stuck writing")
	}
}

// m4-11: the queue holds 64 calls behind the running one; the next is refused.
func TestToolCallQueueFullIsRefused(t *testing.T) {
	started, release, saw := make(chan struct{}, 100), make(chan struct{}), make(chan bool, 100)
	sess := startTestServer(t, []Tool{blockingTool(started, release, saw)})
	sess.sendLine(t, `{"jsonrpc":"2.0","id":0,"method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	<-started
	for i := 1; i <= 64; i++ {
		sess.sendLine(t, `{"jsonrpc":"2.0","id":`+strconv.Itoa(i)+`,"method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	}
	sess.sendLine(t, `{"jsonrpc":"2.0","id":65,"method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	line := sess.readLine(t)
	assert.Contains(t, line, `"id":65`)
	assert.Contains(t, line, "Too many tool calls waiting")
	close(release)
	for i := 0; i <= 64; i++ {
		_ = sess.readLine(t)
	}
	require.NoError(t, sess.closeAndWait(t))
}

// m4-11: a call cancelled while it waits in the queue never runs and gets no reply.
func TestCallCancelledWhileQueuedNeverRuns(t *testing.T) {
	started, release, saw := make(chan struct{}, 2), make(chan struct{}), make(chan bool, 2)
	sess := startTestServer(t, []Tool{blockingTool(started, release, saw)})
	sess.sendLine(t, `{"jsonrpc":"2.0","id":"a","method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	<-started
	sess.sendLine(t, `{"jsonrpc":"2.0","id":"b","method":"tools/call","params":{"name":"slow","arguments":{}}}`)
	sess.sendLine(t, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"b"}}`)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":"p","method":"ping"}`)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":"p","result":{}}`, sess.readLine(t))
	close(release)
	assert.Contains(t, sess.readLine(t), `"id":"a"`)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":"q","method":"ping"}`)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":"q","result":{}}`, sess.readLine(t), "b got no reply")
	select {
	case <-started:
		t.Fatal("the cancelled call ran")
	default:
	}
	require.NoError(t, sess.closeAndWait(t))
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// m4-11: a reply that cannot be written ends the session with that error.
func TestWriteErrorEndsTheSession(t *testing.T) {
	fast := Tool{Name: "fast", Description: "fast", InputSchema: map[string]any{"type": "object"}, ReadOnly: true,
		Handler: func(context.Context, json.RawMessage) (*ToolResult, error) {
			return &ToolResult{Structured: map[string]any{"ok": true}}, nil
		}}
	srv := NewServer(newTestLogger(), []Tool{fast})
	inR, inW := io.Pipe()
	defer func() { _ = inW.Close() }()
	finished := make(chan error, 1)
	go func() { finished <- srv.Serve(context.Background(), inR, failingWriter{}) }()
	_, err := inW.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"fast","arguments":{}}}` + "\n"))
	require.NoError(t, err)
	select {
	case err := <-finished:
		require.Error(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("a write error did not end the session")
	}
}
