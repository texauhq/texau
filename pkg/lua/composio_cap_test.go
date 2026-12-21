package lua

import (
	"bufio"
	"context"
	"crypto/sha1"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestComposioCapCheckEmbedded(t *testing.T) {
	sr := NewScriptRepository(nil)

	scriptWithExt, err := sr.loadScript(ScriptComposioCapCheck)
	if err != nil {
		t.Fatalf("failed to load embedded %s: %v", ScriptComposioCapCheck, err)
	}
	if strings.TrimSpace(scriptWithExt) == "" {
		t.Fatalf("embedded %s is empty", ScriptComposioCapCheck)
	}

	// Loading without .lua suffix must yield identical content.
	scriptNoExt, err := sr.loadScript("composio_cap_check")
	if err != nil {
		t.Fatalf("failed to load embedded script without extension: %v", err)
	}
	if scriptNoExt != scriptWithExt {
		t.Fatal("expected identical script content with and without .lua suffix")
	}

	// Verify content hash matches SHA1.
	h := sha1.Sum([]byte(scriptWithExt))
	wantHash := fmt.Sprintf("%x", h)
	if got := sr.computeContentHash(scriptWithExt); got != wantHash {
		t.Fatalf("content hash mismatch: got %q, want %q", got, wantHash)
	}
}

func TestComposioCapCheckContractAndSyntax(t *testing.T) {
	sr := NewScriptRepository(nil)
	script, err := sr.loadScript(ScriptComposioCapCheck)
	if err != nil {
		t.Fatalf("loadScript failed: %v", err)
	}

	// Verify required Redis/Lua contract elements.
	requiredTokens := []string{
		"KEYS[1]",
		"ARGV[1]",
		"ARGV[2]",
		"ARGV[3]",
		`redis.call("GET"`,
		`redis.call("INCRBY"`,
		`redis.call("TTL"`,
		`redis.call("EXPIRE"`,
		"return {0, current}",
		"return {1, new_count}",
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(script, tok) {
			t.Errorf("composio_cap_check.lua missing expected token %q", tok)
		}
	}

	// Verify balanced Lua if/then/end blocks (ignoring comments).
	var ifCount, thenCount, endCount int
	for _, rawLine := range strings.Split(script, "\n") {
		line := strings.TrimSpace(rawLine)
		if idx := strings.Index(line, "--"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		for _, field := range strings.Fields(line) {
			switch field {
			case "if":
				ifCount++
			case "then":
				thenCount++
			case "end":
				endCount++
			}
		}
	}
	if ifCount == 0 || ifCount != thenCount || ifCount != endCount {
		t.Fatalf("unbalanced Lua blocks: if=%d then=%d end=%d", ifCount, thenCount, endCount)
	}
}

// mockRedisServer is a minimal RESP2 server supporting CLIENT/HELLO/SCRIPT LOAD/EVALSHA
// so we can test ScriptRepository SHA loading, caching, and NOSCRIPT auto-reload without
// requiring an external redis-server binary.
type mockRedisServer struct {
	ln           net.Listener
	scriptLoads  atomic.Int32
	evalCalls    atomic.Int32
	failFirstSHA atomic.Bool
	loadedSHA    string
	mu           sync.Mutex
}

func startMockRedis(t *testing.T) *mockRedisServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	m := &mockRedisServer{ln: ln}
	go m.serve()
	t.Cleanup(func() { _ = ln.Close() })
	return m
}

func (m *mockRedisServer) addr() string {
	return m.ln.Addr().String()
}

func (m *mockRedisServer) serve() {
	for {
		conn, err := m.ln.Accept()
		if err != nil {
			return
		}
		go m.handleConn(conn)
	}
}

func (m *mockRedisServer) handleConn(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	for {
		args, err := readRESPArray(r)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}
		cmd := strings.ToUpper(args[0])
		switch cmd {
		case "HELLO":
			_, _ = conn.Write([]byte("-ERR unknown command 'HELLO'\r\n"))
		case "CLIENT", "AUTH", "SELECT":
			_, _ = conn.Write([]byte("+OK\r\n"))
		case "PING":
			_, _ = conn.Write([]byte("+PONG\r\n"))
		case "SCRIPT":
			if len(args) >= 3 && strings.ToUpper(args[1]) == "LOAD" {
				m.scriptLoads.Add(1)
				sum := sha1.Sum([]byte(args[2]))
				sha := fmt.Sprintf("%x", sum)
				m.mu.Lock()
				m.loadedSHA = sha
				m.mu.Unlock()
				_, _ = fmt.Fprintf(conn, "$%d\r\n%s\r\n", len(sha), sha)
			} else {
				_, _ = conn.Write([]byte("-ERR unsupported SCRIPT subcommand\r\n"))
			}
		case "EVALSHA":
			m.evalCalls.Add(1)
			if m.failFirstSHA.Swap(false) {
				_, _ = conn.Write([]byte("-NOSCRIPT No matching script. Please use EVAL.\r\n"))
				continue
			}
			// Return {1, 1} as a RESP array of two integers.
			_, _ = conn.Write([]byte("*2\r\n:1\r\n:1\r\n"))
		default:
			_, _ = conn.Write([]byte("+OK\r\n"))
		}
	}
}

func readRESPArray(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) == 0 || line[0] != '*' {
		return nil, fmt.Errorf("unexpected RESP line: %q", line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimSuffix(strings.TrimSuffix(lenLine, "\n"), "\r")
		if len(lenLine) == 0 || lenLine[0] != '$' {
			return nil, fmt.Errorf("unexpected bulk header: %q", lenLine)
		}
		sz, err := strconv.Atoi(lenLine[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, sz+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		out = append(out, string(buf[:sz]))
	}
	return out, nil
}

func TestComposioCapCheckSHALoadingAndAutoReload(t *testing.T) {
	srv := startMockRedis(t)
	rdb := redis.NewClient(&redis.Options{
		Addr:     srv.addr(),
		Protocol: 2,
	})
	t.Cleanup(func() { _ = rdb.Close() })

	sr := NewScriptRepository(rdb)
	ctx := context.Background()

	// First GetSHA loads into Redis.
	sha1Val, err := sr.GetSHA(ctx, ScriptComposioCapCheck)
	if err != nil {
		t.Fatalf("GetSHA failed: %v", err)
	}
	if len(sha1Val) != 40 {
		t.Fatalf("expected 40-char SHA1, got %q", sha1Val)
	}
	if srv.scriptLoads.Load() != 1 {
		t.Fatalf("expected 1 SCRIPT LOAD, got %d", srv.scriptLoads.Load())
	}

	// Second GetSHA hits cache without calling SCRIPT LOAD again.
	sha2Val, err := sr.GetSHA(ctx, ScriptComposioCapCheck)
	if err != nil {
		t.Fatalf("second GetSHA failed: %v", err)
	}
	if sha2Val != sha1Val {
		t.Fatalf("cached SHA mismatch: %q vs %q", sha2Val, sha1Val)
	}
	if srv.scriptLoads.Load() != 1 {
		t.Fatalf("expected cached GetSHA to avoid extra SCRIPT LOAD, got %d", srv.scriptLoads.Load())
	}

	// EvalWithAutoReload transparently recovers from NOSCRIPT.
	srv.failFirstSHA.Store(true)
	res, err := sr.EvalWithAutoReload(
		ctx,
		ScriptComposioCapCheck,
		[]string{"composio:cap:ws_1:2026-12"},
		[]interface{}{1000, 1, 3024000},
	)
	if err != nil {
		t.Fatalf("EvalWithAutoReload failed: %v", err)
	}
	slice, ok := res.([]interface{})
	if !ok || len(slice) != 2 {
		t.Fatalf("unexpected eval result: %#v", res)
	}
	if slice[0] != int64(1) || slice[1] != int64(1) {
		t.Fatalf("expected [1 1], got %#v", slice)
	}
	if srv.scriptLoads.Load() != 2 {
		t.Fatalf("expected NOSCRIPT reload to invoke SCRIPT LOAD a second time, got %d", srv.scriptLoads.Load())
	}
	if srv.evalCalls.Load() != 2 {
		t.Fatalf("expected 2 EVALSHA calls (1 NOSCRIPT + 1 retry), got %d", srv.evalCalls.Load())
	}
}
