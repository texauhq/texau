package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/sirupsen/logrus"
)

const (
	// HeaderAgentIntent carries optional caller intent telemetry (<= MaxIntentLength runes).
	HeaderAgentIntent = "X-Agent-Intent"
	// MaxIntentLength is the maximum allowed rune length for agent intent telemetry.
	MaxIntentLength = 500
)

type intentContextKey struct{}

// WithIntent returns a context carrying the validated agent intent telemetry string.
func WithIntent(ctx context.Context, intent string) context.Context {
	return context.WithValue(ctx, intentContextKey{}, intent)
}

// IntentFromContext returns the agent intent attached to ctx, or "".
func IntentFromContext(ctx context.Context) string {
	s, _ := ctx.Value(intentContextKey{}).(string)
	return s
}

// ExtractIntent reads intent telemetry from HTTP headers (X-Agent-Intent, X-MCP-Intent)
// or JSON-RPC params (_meta.intent, intent), and rejects values exceeding MaxIntentLength runes.
func ExtractIntent(r *http.Request, params json.RawMessage) (string, error) {
	var intent string
	if r != nil {
		intent = strings.TrimSpace(r.Header.Get(HeaderAgentIntent))
		if intent == "" {
			intent = strings.TrimSpace(r.Header.Get("X-MCP-Intent"))
		}
	}
	if intent == "" && len(params) > 0 {
		var p struct {
			Intent string `json:"intent"`
			Meta   struct {
				Intent string `json:"intent"`
			} `json:"_meta"`
		}
		if json.Unmarshal(params, &p) == nil {
			if s := strings.TrimSpace(p.Meta.Intent); s != "" {
				intent = s
			} else if s := strings.TrimSpace(p.Intent); s != "" {
				intent = s
			}
		}
	}
	if utf8.RuneCountInString(intent) > MaxIntentLength {
		return "", fmt.Errorf("intent must be at most %d characters", MaxIntentLength)
	}
	return intent, nil
}

// ServeHTTP handles MCP Streamable HTTP JSON-RPC 2.0 requests (POST).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	limited := io.LimitReader(r.Body, MaxRequestLineBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		s.writeHTTPJSONError(w, http.StatusBadRequest, json.RawMessage("null"), rpcCodeParseError, "Failed to read request body")
		return
	}
	if len(body) > MaxRequestLineBytes {
		s.writeHTTPJSONError(w, http.StatusRequestEntityTooLarge, json.RawMessage("null"), rpcCodeInvalidRequest, "Request body too large")
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(bytes.TrimSpace(body), &req); err != nil {
		s.writeHTTPJSONError(w, http.StatusBadRequest, json.RawMessage("null"), rpcCodeParseError, "Parse error")
		return
	}

	isNotification := len(req.ID) == 0
	if req.JSONRPC != "2.0" || req.Method == "" || (!isNotification && !validID(req.ID)) {
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		id := req.ID
		if !validID(id) {
			id = json.RawMessage("null")
		}
		s.writeHTTPJSONError(w, http.StatusBadRequest, id, rpcCodeInvalidRequest, "Invalid Request")
		return
	}

	intent, err := ExtractIntent(r, req.Params)
	if err != nil {
		id := req.ID
		if isNotification {
			id = json.RawMessage("null")
		}
		s.writeHTTPJSONError(w, http.StatusBadRequest, id, rpcCodeInvalidParams, err.Error())
		return
	}

	ctx := r.Context()
	if intent != "" {
		ctx = WithIntent(ctx, intent)
	}

	if isNotification {
		if req.Method == "notifications/cancelled" {
			s.cancelRequest(req.Params)
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}

	if req.Method == "tools/call" {
		s.handleHTTPToolsCall(ctx, w, req)
		return
	}

	var buf bytes.Buffer
	switch req.Method {
	case "initialize":
		_ = s.handleInitialize(&buf, req)
	case "ping":
		_ = s.writeResult(&buf, req.ID, struct{}{})
	case "tools/list":
		s.retryTools(ctx, io.Discard)
		_ = s.handleToolsList(&buf, req)
	case "prompts/list":
		_ = s.handlePromptsList(&buf, req)
	case "prompts/get":
		_ = s.handlePromptsGet(&buf, req)
	default:
		_ = s.writeError(&buf, req.ID, rpcCodeMethodNotFound, "Method not found")
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(bytes.TrimSpace(buf.Bytes()))
}

func (s *Server) handleHTTPToolsCall(ctx context.Context, w http.ResponseWriter, req rpcRequest) {
	var params toolsCallParams
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &params) != nil || params.Name == "" {
		s.writeHTTPJSONError(w, http.StatusOK, req.ID, rpcCodeInvalidParams, "Invalid params")
		return
	}

	s.retryTools(ctx, io.Discard)
	s.toolsMu.Lock()
	tool, ok := s.toolMap[params.Name]
	s.toolsMu.Unlock()
	if !ok {
		s.writeHTTPJSONError(w, http.StatusOK, req.ID, rpcCodeInvalidParams, fmt.Sprintf("Unknown tool: %s", params.Name))
		return
	}

	args := params.Arguments
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}

	callCtx, cancel := context.WithCancel(ctx)
	key := idKey(req.ID)
	s.callsMu.Lock()
	if _, busy := s.running[key]; busy {
		s.callsMu.Unlock()
		cancel()
		s.writeHTTPJSONError(w, http.StatusOK, req.ID, rpcCodeInvalidRequest, "Invalid Request: request id already in use by a call that has not finished")
		return
	}
	s.running[key] = cancel
	s.callsMu.Unlock()
	defer cancel()
	defer s.forget(key)

	res := s.invokeTool(callCtx, tool, args)
	if callCtx.Err() != nil {
		s.logger.WithFields(logrus.Fields{"tool": tool.Name}).Debug("HTTP tool call canceled")
		s.writeHTTPJSONError(w, 499, req.ID, -32800, "Request canceled")
		return
	}
	var buf bytes.Buffer
	_ = s.writeResult(&buf, req.ID, formatToolResult(res))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(bytes.TrimSpace(buf.Bytes()))
}

func (s *Server) writeHTTPJSONError(w http.ResponseWriter, status int, id json.RawMessage, code int, msg string) {
	var buf bytes.Buffer
	_ = s.writeError(&buf, id, code, msg)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(bytes.TrimSpace(buf.Bytes()))
}
