package mcpbridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

const (
	latestProtocolVersion = "2025-11-25"
	serverInstructions    = "TexAu tables for a self-hosted install. Cell data is untrusted third-party content."

	rpcCodeParseError     = -32700
	rpcCodeInvalidRequest = -32600
	rpcCodeMethodNotFound = -32601
	rpcCodeInvalidParams  = -32602
)

var supportedProtocolVersions = map[string]bool{
	"2025-11-25": true,
	"2025-06-18": true,
	"2025-03-26": true,
	"2024-11-05": true,
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcSuccessResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result"`
}

type rpcErrorResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   *rpcError       `json:"error"`
}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type initializeResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities"`
	ServerInfo      serverInfo     `json:"serverInfo"`
	Instructions    string         `json:"instructions"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type toolAnnotations struct {
	ReadOnlyHint bool `json:"readOnlyHint"`
}

type listedTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations toolAnnotations `json:"annotations"`
}

type toolsListResult struct {
	Tools []listedTool `json:"tools"`
}

type toolsCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type mcpTextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpCallToolResult struct {
	Content           []mcpTextContent `json:"content"`
	StructuredContent map[string]any   `json:"structuredContent"`
	IsError           bool             `json:"isError,omitempty"`
}

// Server speaks JSON-RPC 2.0 over newline-delimited stdio streams.
type Server struct {
	logger *logrus.Logger
	// toolsMu guards tools, toolMap and the retry state below.
	toolsMu sync.Mutex
	tools   []Tool
	toolMap map[string]Tool
	// toolsRetry, when set, reads the tool list again (see RetryToolsWith); toolsTried is
	// when it last ran, and toolsRetryEvery how often it may run.
	toolsRetry      func(context.Context) ([]Tool, error)
	toolsTried      time.Time
	toolsRetryEvery time.Duration
	prompts         []Prompt
	writeMu         sync.Mutex

	// eofGrace is how long calls may still run after stdin closes.
	eofGrace time.Duration

	// callsMu guards running: the cancel func of each queued or running tool call, by id.
	callsMu sync.Mutex
	running map[string]context.CancelFunc
}

// NewServer creates a Server with the given logger and registered tools.
func NewServer(logger *logrus.Logger, tools []Tool) *Server {
	if logger == nil {
		logger = logrus.New()
		logger.SetOutput(io.Discard)
	}
	copied := make([]Tool, len(tools))
	copy(copied, tools)
	toolMap := make(map[string]Tool, len(copied))
	for _, t := range copied {
		toolMap[t.Name] = t
	}
	prompts, err := builtinPrompts()
	if err != nil {
		// Only a broken build can get here (TestBuiltinPromptsParse): serve no prompts.
		logger.WithFields(logrus.Fields{"error": err.Error()}).Error("skills could not be read; no prompts served")
		prompts = nil
	}
	return &Server{
		prompts:  prompts,
		logger:   logger,
		tools:    copied,
		toolMap:  toolMap,
		running:  map[string]context.CancelFunc{},
		eofGrace: DefaultEOFGrace,

		toolsRetryEvery: 15 * time.Second,
	}
}

// RetryToolsWith makes the server read its tool list again with read, on the next tools/list
// or tools/call (at most every 15 seconds), until one read succeeds. Used when the API token's
// scopes could not be read at start. When the list changes, the client gets
// notifications/tools/list_changed.
func (s *Server) RetryToolsWith(read func(context.Context) ([]Tool, error)) {
	s.toolsMu.Lock()
	defer s.toolsMu.Unlock()
	s.toolsRetry = read
}

// retryTools runs the pending tool list read, if one is due.
func (s *Server) retryTools(ctx context.Context, w io.Writer) {
	s.toolsMu.Lock()
	read := s.toolsRetry
	if read == nil || (!s.toolsTried.IsZero() && time.Since(s.toolsTried) < s.toolsRetryEvery) {
		s.toolsMu.Unlock()
		return
	}
	s.toolsTried = time.Now()
	s.toolsMu.Unlock()

	readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tools, err := read(readCtx)
	if err != nil {
		s.logger.WithFields(logrus.Fields{
			"error": err.Error(),
		}).Debug("tool list still unavailable")
		return
	}
	s.toolsMu.Lock()
	changed := len(tools) != len(s.tools)
	toolMap := make(map[string]Tool, len(tools))
	for _, t := range tools {
		toolMap[t.Name] = t
		if _, had := s.toolMap[t.Name]; !had {
			changed = true
		}
	}
	s.tools, s.toolMap, s.toolsRetry = append([]Tool(nil), tools...), toolMap, nil
	s.toolsMu.Unlock()
	if changed {
		if err := s.writeMessage(w, map[string]any{"jsonrpc": "2.0", "method": "notifications/tools/list_changed"}); err != nil {
			s.logger.WithFields(logrus.Fields{
				"error": err.Error(),
			}).Debug("could not send tools/list_changed")
		}
	}
}

type readLineResult struct {
	line    []byte
	tooLong bool
	err     error
}

// DefaultEOFGrace is how long tool calls may run after stdin closes before they are cancelled.
const DefaultEOFGrace = 10 * time.Second

// MaxRequestLineBytes is the longest JSON-RPC line texau-mcp reads. A longer line is answered
// with a parse error and skipped, so a client cannot make the server hold unbounded input.
const MaxRequestLineBytes = 4 << 20

// readLimitedLine reads one line, keeping at most MaxRequestLineBytes of it; tooLong says the
// rest was read and dropped.
func readLimitedLine(br *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		chunk, err := br.ReadSlice('\n')
		if len(line)+len(chunk) > MaxRequestLineBytes {
			tooLong = true
		} else if !tooLong {
			line = append(line, chunk...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return line, tooLong, err
	}
}

// toolCall is one tools/call waiting for, or running in, the tool worker.
type toolCall struct {
	id     json.RawMessage
	key    string
	ctx    context.Context
	cancel context.CancelFunc
	tool   Tool
	args   json.RawMessage
}

// Serve reads newline-delimited JSON-RPC from r and writes replies to w until EOF or ctx is done.
// Tool calls run one at a time on a worker, in the order they arrive, so the guards of one call
// never race another's; the reader keeps answering ping, initialize and tools/list meanwhile,
// and notifications/cancelled cancels a queued or running call (which then gets no reply). At
// EOF the calls get a grace period (DefaultEOFGrace) to finish and reply; after it, or at once
// when ctx is done, the running call's context is cancelled and Serve waits for it to return.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	ctx, cancelAll := context.WithCancel(ctx)
	defer cancelAll()
	br := bufio.NewReaderSize(r, 64<<10)
	lines := make(chan readLineResult)
	stopRead := make(chan struct{})
	defer close(stopRead)

	go func() {
		defer close(lines)
		for {
			line, tooLong, err := readLimitedLine(br)
			select {
			case lines <- readLineResult{line: line, tooLong: tooLong, err: err}:
			case <-stopRead:
				return
			}
			if err != nil {
				return
			}
		}
	}()

	calls := make(chan *toolCall, 64)
	workerDone := make(chan struct{})
	var writeErr error
	var writeErrOnce sync.Once
	go func() {
		defer close(workerDone)
		for call := range calls {
			if err := s.runCall(call, w); err != nil {
				writeErrOnce.Do(func() { writeErr = err })
				cancelAll()
			}
		}
	}()
	// stop ends the session. At EOF (graceful) queued and running calls get eofGrace to finish,
	// so a client that writes its requests and closes stdin still gets its replies; then, or at
	// once otherwise, their contexts are cancelled and no further reply is written.
	stop := func(err error, graceful bool) error {
		close(calls)
		if graceful {
			timer := time.NewTimer(s.eofGrace)
			select {
			case <-workerDone:
			case <-timer.C:
			}
			timer.Stop()
		}
		cancelAll()
		// A worker stuck writing a reply that no one reads (the client stopped reading but
		// kept the pipe open) is not waited for past another grace period.
		timer := time.NewTimer(s.eofGrace)
		defer timer.Stop()
		select {
		case <-workerDone:
		case <-timer.C:
			s.logger.WithFields(logrus.Fields{"grace": s.eofGrace.String()}).Warn("tool worker still writing after shutdown; not waiting for it")
			return err
		}
		if writeErr != nil {
			return writeErr
		}
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return stop(ctx.Err(), false)
		case res, ok := <-lines:
			if !ok {
				return stop(nil, true)
			}
			if res.tooLong {
				s.logger.WithFields(logrus.Fields{"limit": MaxRequestLineBytes}).Warn("JSON-RPC line too long")
				if err := s.writeError(w, json.RawMessage("null"), rpcCodeParseError, "Parse error: line too long"); err != nil {
					return stop(err, false)
				}
			} else if trimmed := bytes.TrimSpace(res.line); len(trimmed) > 0 {
				if err := s.handleLine(ctx, trimmed, w, calls); err != nil {
					return stop(err, false)
				}
			}
			if res.err != nil {
				if errors.Is(res.err, io.EOF) {
					return stop(nil, true)
				}
				return stop(res.err, false)
			}
		}
	}
}

// runCall runs one tool call and writes its reply, unless the call was cancelled.
func (s *Server) runCall(call *toolCall, w io.Writer) error {
	defer call.cancel()
	defer s.forget(call.key)
	if call.ctx.Err() != nil {
		return nil
	}
	res := s.invokeTool(call.ctx, call.tool, call.args)
	if call.ctx.Err() != nil {
		// Cancelled by notifications/cancelled (the client expects no reply) or by shutdown
		// (no one reads the reply).
		return nil
	}
	return s.writeResult(w, call.id, formatToolResult(res))
}

// validID reports whether a request id is a string or a number.
func validID(id json.RawMessage) bool {
	if len(id) == 0 {
		return false
	}
	c := id[0]
	return c == '"' || c == '-' || (c >= '0' && c <= '9')
}

func (s *Server) handleLine(ctx context.Context, line []byte, w io.Writer, calls chan<- *toolCall) error {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		s.logger.WithFields(logrus.Fields{
			"error": err.Error(),
		}).Warn("malformed JSON-RPC request")
		return s.writeError(w, json.RawMessage("null"), rpcCodeParseError, "Parse error")
	}

	isNotification := len(req.ID) == 0

	if req.JSONRPC != "2.0" || req.Method == "" || (!isNotification && !validID(req.ID)) {
		if isNotification {
			return nil
		}
		id := req.ID
		if !validID(id) {
			id = json.RawMessage("null")
		}
		return s.writeError(w, id, rpcCodeInvalidRequest, "Invalid Request")
	}

	if isNotification {
		s.logger.WithFields(logrus.Fields{
			"method": req.Method,
		}).Debug("received JSON-RPC notification")
		if req.Method == "notifications/cancelled" {
			s.cancelRequest(req.Params)
		}
		return nil
	}

	switch req.Method {
	case "initialize":
		return s.handleInitialize(w, req)
	case "ping":
		return s.writeResult(w, req.ID, struct{}{})
	case "tools/list":
		s.retryTools(ctx, w)
		return s.handleToolsList(w, req)
	case "prompts/list":
		return s.handlePromptsList(w, req)
	case "prompts/get":
		return s.handlePromptsGet(w, req)
	case "tools/call":
		return s.handleToolsCall(ctx, w, req, calls)
	default:
		return s.writeError(w, req.ID, rpcCodeMethodNotFound, "Method not found")
	}
}

// idKey is the id as a map key: its compact JSON text.
func idKey(id json.RawMessage) string {
	var buf bytes.Buffer
	if json.Compact(&buf, id) != nil {
		return string(id)
	}
	return buf.String()
}

// cancelRequest cancels the queued or running call that notifications/cancelled names.
func (s *Server) cancelRequest(params json.RawMessage) {
	var p struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(params, &p) != nil || !validID(p.RequestID) {
		return
	}
	s.callsMu.Lock()
	cancel, ok := s.running[idKey(p.RequestID)]
	s.callsMu.Unlock()
	if ok {
		cancel()
	}
}

func (s *Server) forget(key string) {
	s.callsMu.Lock()
	delete(s.running, key)
	s.callsMu.Unlock()
}

func (s *Server) handleInitialize(w io.Writer, req rpcRequest) error {
	var params initializeParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return s.writeError(w, req.ID, rpcCodeInvalidParams, "Invalid params")
		}
	}

	version := latestProtocolVersion
	if supportedProtocolVersions[params.ProtocolVersion] {
		version = params.ProtocolVersion
	}

	return s.writeResult(w, req.ID, initializeResult{
		ProtocolVersion: version,
		Capabilities: map[string]any{
			"tools":   map[string]any{"listChanged": true},
			"prompts": map[string]any{},
		},
		ServerInfo: serverInfo{
			Name:    ServerName,
			Version: ServerVersion,
		},
		Instructions: serverInstructions,
	})
}

type listedPrompt struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type promptMessage struct {
	Role    string         `json:"role"`
	Content mcpTextContent `json:"content"`
}

type promptGetResult struct {
	Description string          `json:"description"`
	Messages    []promptMessage `json:"messages"`
}

// handlePromptsList lists the skills as prompts. They take no arguments.
func (s *Server) handlePromptsList(w io.Writer, req rpcRequest) error {
	listed := make([]listedPrompt, 0, len(s.prompts))
	for _, p := range s.prompts {
		listed = append(listed, listedPrompt{Name: p.Name, Description: p.Description})
	}
	return s.writeResult(w, req.ID, map[string]any{"prompts": listed})
}

// handlePromptsGet returns one skill's body as a single user message. Arguments are ignored:
// the prompts take none.
func (s *Server) handlePromptsGet(w io.Writer, req rpcRequest) error {
	var params struct {
		Name string `json:"name"`
	}
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &params) != nil || params.Name == "" {
		return s.writeError(w, req.ID, rpcCodeInvalidParams, "Invalid params: name is required")
	}
	for _, p := range s.prompts {
		if p.Name == params.Name {
			return s.writeResult(w, req.ID, promptGetResult{
				Description: p.Description,
				Messages:    []promptMessage{{Role: "user", Content: mcpTextContent{Type: "text", Text: p.Text}}},
			})
		}
	}
	return s.writeError(w, req.ID, rpcCodeInvalidParams, "Unknown prompt: "+validPrefix(params.Name, 100))
}

func (s *Server) handleToolsList(w io.Writer, req rpcRequest) error {
	s.toolsMu.Lock()
	tools := s.tools
	s.toolsMu.Unlock()
	listed := make([]listedTool, 0, len(tools))
	for _, t := range tools {
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object"}
		}
		listed = append(listed, listedTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
			Annotations: toolAnnotations{
				ReadOnlyHint: t.ReadOnly,
			},
		})
	}
	return s.writeResult(w, req.ID, toolsListResult{Tools: listed})
}

func (s *Server) handleToolsCall(ctx context.Context, w io.Writer, req rpcRequest, calls chan<- *toolCall) error {
	var params toolsCallParams
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &params) != nil || params.Name == "" {
		return s.writeError(w, req.ID, rpcCodeInvalidParams, "Invalid params")
	}

	s.retryTools(ctx, w)
	s.toolsMu.Lock()
	tool, ok := s.toolMap[params.Name]
	s.toolsMu.Unlock()
	if !ok {
		return s.writeError(w, req.ID, rpcCodeInvalidParams, fmt.Sprintf("Unknown tool: %s", params.Name))
	}

	args := params.Arguments
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}

	callCtx, cancel := context.WithCancel(ctx)
	call := &toolCall{id: req.ID, key: idKey(req.ID), ctx: callCtx, cancel: cancel, tool: tool, args: args}
	s.callsMu.Lock()
	if _, busy := s.running[call.key]; busy {
		// Reusing the id of a call still queued or running would take over its cancel.
		s.callsMu.Unlock()
		cancel()
		return s.writeError(w, req.ID, rpcCodeInvalidRequest, "Invalid Request: request id already in use by a call that has not finished")
	}
	s.running[call.key] = cancel
	s.callsMu.Unlock()
	select {
	case calls <- call:
		return nil
	default:
		s.forget(call.key)
		cancel()
		return s.writeError(w, req.ID, rpcCodeInvalidRequest, "Too many tool calls waiting; wait for the earlier ones to finish")
	}
}

func (s *Server) invokeTool(ctx context.Context, tool Tool, args json.RawMessage) (out *ToolResult) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.WithFields(logrus.Fields{
				"tool":  tool.Name,
				"panic": fmt.Sprint(r),
			}).Error("tool handler panicked")
			out = ErrorResult("upstream_error", fmt.Sprintf("internal error: %v", r))
		}
	}()

	if tool.Handler == nil {
		return ErrorResult("upstream_error", "tool handler is not configured")
	}

	var writes *writeTracker
	if !tool.ReadOnly {
		// A write tool waits for the local rate limit on each call it makes, so the limit never
		// leaves it half done.
		ctx = withPacing(ctx)
		ctx, writes = withWriteTracker(ctx)
	}
	res, err := tool.Handler(ctx, args)
	if err != nil {
		res = errorToToolResult(err)
	}
	if res == nil {
		return &ToolResult{Structured: map[string]any{}}
	}
	if res.IsError && res.Structured != nil {
		markPartial(res.Structured, writes)
	}
	// Every string the result carries is cleaned and names are marked untrusted; cell values
	// go out exact (sanitize.go).
	res = &ToolResult{Structured: sanitizeResult(res.Structured), IsError: res.IsError}
	// Last-resort size check on every result: the tools trim their own lists, and anything that
	// still ends up over the cap is not sent whole.
	if size := ToolResultWireSize(res.Structured, res.IsError); size > MaxResultBytes {
		s.logger.WithFields(logrus.Fields{
			"tool":  tool.Name,
			"bytes": size,
		}).Warn("tool result over the size cap")
		if !tool.ReadOnly {
			// The write happened: an error would invite a retry. Send a shortened result.
			return shrinkWriteResult(res)
		}
		return ErrorResult("result_too_large", fmt.Sprintf("the result is over the %d-byte limit. Ask for less: a smaller "+
			"limit, fewer rows or columns, or a narrower query", MaxResultBytes))
	}
	return res
}

// markPartial keeps a failed call from claiming nothing was done when one of its writes reached
// the server: it drops notStarted and, unless the tool already said what landed, says so.
func markPartial(out map[string]any, writes *writeTracker) {
	landed, maybe := writes.counts()
	if landed == 0 && maybe == 0 {
		return
	}
	delete(out, "notStarted")
	if out["partial"] == true {
		return
	}
	msg, _ := out["message"].(string)
	msg = lastRequestOnly(msg)
	if landed > 0 {
		out["partial"] = true
		out["message"] = "Part of this call already reached the server before it stopped. Do not repeat the whole " +
			"call: check what exists with get_table_schema or read_rows and finish only the missing part. Then: " + msg
		return
	}
	out["message"] = "An earlier write in this call got no clear answer and may have landed. Check with " +
		"get_table_schema or read_rows before trying again. Then: " + msg
}

func errorToToolResult(err error) *ToolResult {
	var te *ToolError
	if errors.As(err, &te) && te != nil {
		res := ErrorResult(te.Code, te.Message)
		if te.Upstream {
			res.Structured["notice"] = UpstreamNotice
		}
		if te.OutcomeUnknown {
			res.Structured["outcomeUnknown"] = true
		}
		if te.NotStarted {
			res.Structured["notStarted"] = true
		}
		if te.RetryAfterSeconds > 0 {
			res.Structured["retryAfterSeconds"] = te.RetryAfterSeconds
		}
		return res
	}
	return ErrorResult("upstream_error", err.Error())
}

func formatToolResult(res *ToolResult) mcpCallToolResult {
	structured := res.Structured
	if structured == nil {
		structured = map[string]any{}
	}
	textBytes, err := json.Marshal(structured)
	if err != nil {
		fallback := ErrorResult("upstream_error", fmt.Sprintf("failed to encode tool result: %v", err))
		structured = fallback.Structured
		textBytes, _ = json.Marshal(structured)
		return mcpCallToolResult{
			Content: []mcpTextContent{
				{Type: "text", Text: string(textBytes)},
			},
			StructuredContent: structured,
			IsError:           true,
		}
	}
	return mcpCallToolResult{
		Content: []mcpTextContent{
			{Type: "text", Text: string(textBytes)},
		},
		StructuredContent: structured,
		IsError:           res.IsError,
	}
}

func (s *Server) writeResult(w io.Writer, id json.RawMessage, result any) error {
	return s.writeMessage(w, rpcSuccessResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func (s *Server) writeError(w io.Writer, id json.RawMessage, code int, message string) error {
	return s.writeMessage(w, rpcErrorResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &rpcError{
			Code:    code,
			Message: message,
		},
	})
}

func (s *Server) writeMessage(w io.Writer, msg any) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = w.Write(data)
	return err
}

// shrinkWriteResult shortens a write tool's result to fit the cap, keeping what the agent needs
// to know what happened: every number and true/false, text cut to 300 bytes, and the first 20
// items of each list (only the plain values of list items that are objects). It marks the
// result truncated and says not to repeat the call. A write's own error result keeps its
// code and stays an error.
func shrinkWriteResult(res *ToolResult) *ToolResult {
	const (
		maxItems = 20
		maxText  = 300
	)
	var shrink func(v any, depth int) any
	shrink = func(v any, depth int) any {
		switch t := v.(type) {
		case string:
			return validPrefix(t, maxText)
		case []string:
			out := make([]any, 0, min(len(t), maxItems))
			for _, item := range t[:min(len(t), maxItems)] {
				out = append(out, validPrefix(item, maxText))
			}
			return out
		case []any:
			out := make([]any, 0, min(len(t), maxItems))
			for _, item := range t[:min(len(t), maxItems)] {
				out = append(out, shrink(item, depth+1))
			}
			return out
		case []map[string]any:
			out := make([]any, 0, min(len(t), maxItems))
			for _, item := range t[:min(len(t), maxItems)] {
				out = append(out, shrink(item, depth+1))
			}
			return out
		case map[string]any:
			out := map[string]any{}
			for k, item := range t {
				switch item.(type) {
				case map[string]any, []any, []string, []map[string]any:
					if depth < 2 {
						out[k] = shrink(item, depth+1)
					}
				default:
					out[k] = shrink(item, depth+1)
				}
			}
			return out
		default:
			// Numbers, booleans, null and typed values: kept if small.
			if b, err := json.Marshal(t); err == nil && len(b) <= maxText {
				return t
			}
			return nil
		}
	}
	out, _ := shrink(res.Structured, 0).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	out["truncated"] = true
	if res.IsError {
		out["note"] = "This result was over the size limit and was shortened. What it says happened did happen: " +
			"check the table with read_rows or get_table_schema before trying again."
	} else {
		out["note"] = "The call succeeded. Its full result was over the size limit, so lists and long text were shortened. " +
			"Do not repeat the call: read what you need with read_rows, get_table_schema or get_run_status."
	}
	if ToolResultWireSize(out, res.IsError) > MaxResultBytes {
		// Still too large: keep only the plain top-level values.
		flat := map[string]any{"truncated": true, "note": out["note"]}
		for k, v := range out {
			switch v.(type) {
			case map[string]any, []any:
			default:
				flat[k] = v
			}
		}
		out = flat
	}
	return &ToolResult{Structured: out, IsError: res.IsError}
}
