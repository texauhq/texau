package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// Personal access tokens (texau-mcp login --token).
//
// A token is created in the web app (Settings → API tokens) for one workspace with a set of
// scopes, and the server checks it on every request: the route must be on its allow-list,
// the scope and the owner's role must allow it, the workspace comes from the token, and
// tables come back without column settings but with the server's own verdict for each column
// (agentRunnable, autoRun, dependsOn). texau-mcp keeps every guard it has for a session and
// feeds them from those verdicts: see adoptAgentColumns.

// APITokenInfo is GET /agent-tokens/self.
type APITokenInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	WorkspaceID string   `json:"workspaceId"`
	Scopes      []string `json:"scopes"`
	ExpiresAt   string   `json:"expiresAt"`
}

// apiTokenState is what the client keeps about the personal access token it uses.
type apiTokenState struct {
	mu sync.Mutex
	// infoToken is the token info was read for.
	infoToken string
	info      *APITokenInfo
	// verdicts are the server's agentRunnable verdicts by lower-case column id.
	verdicts map[string]tokenVerdict
	// pausedUntil is the end of a Retry-After the server sent: no request goes out before it.
	pausedUntil time.Time
}

type tokenVerdict struct {
	runnable bool
	reason   string
}

// apiTokenInvalidMessage is the one message for a token the server no longer accepts.
const apiTokenInvalidMessage = "The server refused the API token: it has expired or been revoked, its owner lost access to " +
	"the workspace, the workspace became read-only, or API tokens were switched off on the server (the server gives the " +
	"same answer for all of these). Do not retry: ask the person to create a new token in Settings → API tokens and run " +
	"texau-mcp login --token with it."

// nilOrganizationID is sent as RunTable's organizationId with a token: the route requires the
// field, a token cannot read its organization, and the server uses the organization it
// resolved for the token's workspace instead of the one sent.
const nilOrganizationID = "00000000-0000-0000-0000-000000000000"

// credential returns the saved token and its kind. A token saved for another API URL, or in a
// file that does not record one, is refused: it is never sent to a server it was not checked
// against.
func (c *Client) credential() (Credential, error) {
	if c.credentialOverride != nil {
		return *c.credentialOverride, nil
	}
	cred, err := c.tokens.LoadCredential()
	if err != nil {
		return Credential{}, err
	}
	if cred.APIURL == "" {
		return Credential{}, ErrTokenNoServer
	}
	if !sameAPIURL(cred.APIURL, c.cfg.APIURL) {
		return Credential{}, ErrTokenOtherServer
	}
	return cred, nil
}

// apiMode reports whether texau-mcp signs in with a personal access token.
func (c *Client) apiMode() bool {
	if c == nil {
		return false
	}
	cred, err := c.credential()
	return err == nil && cred.Kind == AuthAPIToken
}

// APITokenInfo returns what the server says about the saved token, read once per token.
// fresh reads it again.
func (c *Client) APITokenInfo(ctx context.Context, fresh bool) (APITokenInfo, error) {
	cred, err := c.credential()
	if err != nil {
		return APITokenInfo{}, tokenLoadError(err)
	}
	if cred.Kind != AuthAPIToken {
		return APITokenInfo{}, &ToolError{Code: "invalid_arguments", Message: "texau-mcp is not signed in with an API token"}
	}
	c.api.mu.Lock()
	if !fresh && c.api.info != nil && c.api.infoToken == cred.Token {
		info := *c.api.info
		c.api.mu.Unlock()
		return info, nil
	}
	c.api.mu.Unlock()
	if err := c.waitPause(ctx, false); err != nil {
		return APITokenInfo{}, err
	}
	if !c.limiter.Allow() {
		if err := c.waitLimiter(ctx); err != nil {
			return APITokenInfo{}, err
		}
	}
	info, err := c.fetchTokenInfo(ctx, cred.Token)
	if err != nil {
		return APITokenInfo{}, err
	}
	c.api.mu.Lock()
	c.api.info, c.api.infoToken = &info, cred.Token
	c.api.mu.Unlock()
	return info, nil
}

func (c *Client) fetchTokenInfo(ctx context.Context, token string) (APITokenInfo, error) {
	var info APITokenInfo
	if err := c.roundTrip(ctx, http.MethodGet, "/agent-tokens/self", nil, "", nil, token, &info, true); err != nil {
		return APITokenInfo{}, err
	}
	if _, err := parseUUID("workspaceId", info.WorkspaceID); err != nil {
		return APITokenInfo{}, &ToolError{Code: "upstream_error", Message: "the server's answer about the API token has no valid workspace id"}
	}
	info.WorkspaceID = strings.ToLower(info.WorkspaceID)
	return info, nil
}

// LoginWithAPIToken checks token with the server, then saves it. TEXAU_WORKSPACE_ID, when set,
// must be the token's workspace. Errors never contain the token.
func (c *Client) LoginWithAPIToken(ctx context.Context, token string) (APITokenInfo, error) {
	token = strings.TrimSpace(token)
	if !IsAPIToken(token) {
		return APITokenInfo{}, &ToolError{Code: "invalid_arguments", Message: "that is not a TexAu API token: an API token starts " +
			"with txp_ followed by 43 letters, digits, - or _. Create one in Settings → API tokens"}
	}
	info, err := c.fetchTokenInfo(ctx, token)
	if err != nil {
		var te *ToolError
		if errors.As(err, &te) {
			switch te.Code {
			case "api_token_invalid":
				return APITokenInfo{}, c.explainRefusedToken(ctx)
			case "not_found":
				return APITokenInfo{}, &ToolError{Code: "not_found", Message: noAPITokensMessage}
			}
		}
		return APITokenInfo{}, err
	}
	if c.cfg.WorkspaceID != "" && !strings.EqualFold(c.cfg.WorkspaceID, info.WorkspaceID) {
		return APITokenInfo{}, &ToolError{Code: "invalid_arguments", Message: fmt.Sprintf("TEXAU_WORKSPACE_ID (%s) names another "+
			"workspace than this API token's (%s). An API token works only in its own workspace: unset TEXAU_WORKSPACE_ID or "+
			"set it to %s", c.cfg.WorkspaceID, info.WorkspaceID, info.WorkspaceID)}
	}
	// A password sign-in this token replaces is ended on the server, not just forgotten.
	if old, err := c.credential(); err == nil && old.Kind == AuthSession {
		if err := c.roundTrip(ctx, http.MethodPost, "/auth/logout", nil, "", nil, old.Token, nil, false); err != nil {
			c.logger.WithFields(logrus.Fields{
				"error": err.Error(),
			}).Debug("could not end the replaced session")
		}
	}
	if err := c.tokens.SaveAPIToken(token, c.cfg.APIURL); err != nil {
		return APITokenInfo{}, &ToolError{Code: "upstream_error", Message: "failed to save the token: " + err.Error()}
	}
	c.api.mu.Lock()
	c.api.info, c.api.infoToken = &info, token
	c.api.mu.Unlock()
	return info, nil
}

const noAPITokensMessage = "This server does not support API tokens: it needs a TexAu version with personal access " +
	"tokens, run with AGENT_ACCESS_ENABLED=true. Sign in with texau-mcp login (email and password) instead, or ask the operator"

// explainRefusedToken tells a refused token from a server with tokens switched off, using the
// public GET /config.
func (c *Client) explainRefusedToken(ctx context.Context) error {
	var cfg map[string]any
	if err := c.roundTrip(ctx, http.MethodGet, "/config", nil, "", nil, "", &cfg, false); err == nil {
		switch on := cfg["agentAccessEnabled"].(type) {
		case bool:
			if !on {
				return &ToolError{Code: "api_token_invalid", Message: "API tokens are switched off on this server " +
					"(AGENT_ACCESS_ENABLED is not true). Ask the operator to turn them on, or sign in with texau-mcp login " +
					"(email and password)"}
			}
		case nil:
			return &ToolError{Code: "not_found", Message: noAPITokensMessage}
		}
	}
	return &ToolError{Code: "api_token_invalid", Message: apiTokenInvalidMessage}
}

// tokenWorkspace returns the workspace of the saved API token, or "" with a session. The first
// read of the token's details ends with ctx (the tool call), and in 30 seconds at most.
func (c *Client) tokenWorkspace(ctx context.Context) (string, bool, error) {
	cred, err := c.credential()
	if err != nil || cred.Kind != AuthAPIToken {
		return "", false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	info, err := c.APITokenInfo(ctx, false)
	if err != nil {
		return "", true, err
	}
	return info.WorkspaceID, true, nil
}

// --- Retry-After ---

// pauseFor makes texau-mcp send nothing for the next seconds.
func (c *Client) pauseFor(seconds int) {
	if seconds <= 0 {
		return
	}
	until := time.Now().Add(time.Duration(seconds) * time.Second)
	c.api.mu.Lock()
	if until.After(c.api.pausedUntil) {
		c.api.pausedUntil = until
	}
	c.api.mu.Unlock()
}

// waitPause fails while a Retry-After from the server is running: nothing is sent before it ends.
func (c *Client) waitPause(_ context.Context, _ bool) error {
	c.api.mu.Lock()
	left := time.Until(c.api.pausedUntil)
	c.api.mu.Unlock()
	if left <= 0 {
		return nil
	}
	secs := int((left + time.Second - 1) / time.Second)
	return &ToolError{Code: "rate_limited", NotStarted: true, RetryAfterSeconds: secs, Message: fmt.Sprintf(
		"the server asked texau-mcp to wait (Retry-After), so no request was sent. Nothing was done. Do not retry before "+
			"%d seconds have passed", secs)}
}

// --- The server's refusals ---

type serverErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// agentRefusal maps the personal access token refusals (and 413) to a ToolError, or nil.
// Each is a definite refusal: nothing was written or started.
func agentRefusal(status int, body []byte, retryAfter int, withToken bool) *ToolError {
	var parsed serverErrorBody
	_ = json.Unmarshal(body, &parsed)
	code := parsed.Code
	refused := func(c, msg string) *ToolError {
		return &ToolError{Code: c, Message: msg, NotStarted: true, RetryAfterSeconds: retryAfter}
	}
	switch {
	case status == http.StatusRequestEntityTooLarge:
		return refused("payload_too_large", "the request was too large for the server. Nothing was done. Do not retry the "+
			"same call: send fewer rows or edits per call")
	case !withToken:
		return nil
	case status == http.StatusUnauthorized && code == "AGENT_TOKEN_INSECURE_TRANSPORT":
		return refused("insecure_transport", "the server refuses API tokens sent over plain HTTP from another machine. "+
			"Nothing was done. Do not retry: the person must point TEXAU_API_URL at an https address of the server (or the "+
			"operator must change the server's settings)")
	case status == http.StatusUnauthorized:
		return refused("api_token_invalid", apiTokenInvalidMessage)
	case code == "agent_route_not_allowed":
		return refused("route_not_allowed", "the server does not let API tokens call the route this tool needs. Nothing was "+
			"done. Do not retry: this needs a password sign-in (texau-mcp login) or the web app")
	case code == "insufficient_scope":
		return refused("insufficient_scope", "the API token does not have the scope this call needs (whoami lists its "+
			"scopes). Nothing was done. Do not retry: ask the person for a token with that scope")
	case code == "insufficient_role":
		return refused("insufficient_role", "the token owner's role in the workspace is too low for this call (a viewer "+
			"can only read). Nothing was done. Do not retry")
	case code == "agent_workspace_mismatch":
		return refused("workspace_mismatch", "the request named a workspace other than the API token's. Nothing was done. "+
			"Do not retry with another workspace: the token works only in its own (whoami)")
	case code == "agent_column_not_allowed":
		return refused("column_not_allowed", "the server refused: the call would create, change, run or reach a column an "+
			"API token may not use (HTTP, output, AI or non-enrichment action columns, or settings outside the token rules). "+
			"Nothing was done. Do not retry; a person can do it in the web app")
	case code == "duplicate_json_key":
		return refused("invalid_arguments", "the server refused a request body with a repeated key. Nothing was done. Do "+
			"not retry the same call")
	case status == http.StatusTooManyRequests && code == "agent_run_limit":
		return refused("run_limit", "the API token's run limit was reached (20 runs an hour; each row of a cell write that "+
			"starts an auto-run counts as one). Nothing was started. Do not retry before retryAfterSeconds have passed; to "+
			"fill many rows, run the column once with run_table")
	case status == http.StatusTooManyRequests && code == "agent_too_many_inflight_writes":
		return refused("too_many_inflight_writes", "too many write requests from this API token (or its owner) were still "+
			"running on the server. Nothing was done. Send write tools one at a time; wait retryAfterSeconds, then retry once")
	case status == http.StatusTooManyRequests:
		return refused("rate_limited", "the server's request limit for this API token was reached (60 a minute and 600 "+
			"an hour, shared by all of its owner's tokens). Nothing was done. Do not retry before retryAfterSeconds have passed")
	case status == http.StatusServiceUnavailable && code == "agent_table_busy":
		return refused("table_busy", "another API token request held this table for 15 seconds. Nothing was done. Wait "+
			"retryAfterSeconds, then try once more; do not retry in a loop")
	case status == http.StatusServiceUnavailable && code == "SERVICE_UNAVAILABLE" &&
		strings.Contains(strings.ToLower(parsed.Message), "agent access"):
		// The token check itself is down (its store is unreachable): every request would fail.
		return refused("agent_access_unavailable", "API token access is unavailable on the server for now. Nothing was "+
			"done. Do not retry before retryAfterSeconds (or a minute) have passed")
	case status == http.StatusServiceUnavailable && code == "SERVICE_UNAVAILABLE":
		// The server refused before doing anything: it could not check credits, or it is busy.
		return refused("service_unavailable", "the server could not handle this request for now (it could not check "+
			"credits, or it is busy). Nothing was started. Wait retryAfterSeconds (or a minute), then try once more; do "+
			"not retry in a loop")
	}
	return nil
}

// pausesEveryRequest reports whether a refusal's Retry-After holds back every request, not
// only the same kind of call: the request limit and the service being down do.
func pausesEveryRequest(te *ToolError) bool {
	return te.Code == "rate_limited" || te.Code == "agent_access_unavailable"
}

// --- Columns as a token sees them ---

// adoptAgentColumns rewrites a response body for the column guards. A token's tables come
// without column settings, with the server's verdict per column instead. For each column it
// records the verdict (the column guard uses it in place of its own reading of the settings,
// see columnGuard.column) and writes settings back that hold only what the server said about
// running: auto_trigger, depends_on, and the action id. An auto-run column is treated as
// started by a write to any column of its table, because the server does not say which
// columns trigger it: that can only find more auto-runs, never fewer.
//
// Only column objects are touched: the members of a "columns" list, and a "data" object that
// is itself a column (a column create or update). Row data (paths ending in /data) is never
// read, so a cell value shaped like a column stays exact and is never taken as a verdict.
func (c *Client) adoptAgentColumns(path string, body []byte) []byte {
	if strings.HasSuffix(path, "/data") || !bytes.Contains(body, []byte(`"agentRunnable"`)) {
		return body
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return body
	}
	verdicts := map[string]tokenVerdict{}
	adopt := func(m map[string]any, siblings []string) {
		if _, ok := m["agentRunnable"]; !ok {
			return
		}
		id, ok := m["id"].(string)
		if !ok {
			return
		}
		synthesizeAgentColumn(m, siblings)
		runnable, _ := m["agentRunnable"].(bool)
		reason, _ := m["agentBlockedReason"].(string)
		verdicts[strings.ToLower(id)] = tokenVerdict{runnable: runnable, reason: reason}
	}
	var walk func(x any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if cols, ok := t["columns"].([]any); ok {
				var ids []string
				for _, col := range cols {
					if m, ok := col.(map[string]any); ok {
						if id, ok := m["id"].(string); ok {
							ids = append(ids, id)
						}
					}
				}
				for _, col := range cols {
					if m, ok := col.(map[string]any); ok {
						adopt(m, ids)
					}
				}
			}
			for k, val := range t {
				if k != "columns" {
					walk(val)
				}
			}
		case []any:
			for _, item := range t {
				walk(item)
			}
		}
	}
	if top, ok := v.(map[string]any); ok {
		if data, ok := top["data"].(map[string]any); ok {
			adopt(data, nil)
		}
	}
	walk(v)
	out, err := json.Marshal(v)
	if err != nil {
		return body
	}
	c.api.mu.Lock()
	if c.api.verdicts == nil {
		c.api.verdicts = map[string]tokenVerdict{}
	}
	for id, tv := range verdicts {
		c.api.verdicts[id] = tv
	}
	c.api.mu.Unlock()
	return out
}

// synthesizeAgentColumn writes the run settings the server described into the column object.
func synthesizeAgentColumn(m map[string]any, siblings []string) {
	auto, _ := m["autoRun"].(bool)
	var deps []any
	if list, ok := m["dependsOn"].([]any); ok {
		deps = list
	}
	rs := map[string]any{"auto_trigger": auto, "depends_on": deps}
	if auto {
		triggers := make([]any, 0, len(siblings))
		for _, id := range siblings {
			triggers = append(triggers, id)
		}
		rs["trigger_columns"] = triggers
	}
	cfg := map[string]any{"run_settings": rs}
	if action, ok := m["actionId"].(string); ok && action != "" {
		cfg["action_id"] = action
	}
	colType, _ := m["columnType"].(string)
	for _, k := range []string{"processorConfig", "derivedConfig", "datasourceConfig", "outConfig"} {
		delete(m, k)
	}
	switch colType {
	case "processor":
		m["processorConfig"] = cfg
	case "datasource":
		m["datasourceConfig"] = cfg
	case "derived":
		m["derivedConfig"] = map[string]any{"run_settings": rs}
	case "out":
		m["outConfig"] = cfg
	}
}

// tokenVerdictFor returns the server's verdict on a column, if it gave one.
func (c *Client) tokenVerdictFor(columnID string) (tokenVerdict, bool) {
	c.api.mu.Lock()
	defer c.api.mu.Unlock()
	tv, ok := c.api.verdicts[strings.ToLower(columnID)]
	return tv, ok
}

// columnSendsHTTP is ColumnSendsHTTP, plus, with an API token (whose tables come without
// settings), the server's word that the column sends data out.
func (c *Client) columnSendsHTTP(col responses.ColumnResponse) bool {
	if ColumnSendsHTTP(col) {
		return true
	}
	if !c.apiMode() {
		return false
	}
	tv, ok := c.tokenVerdictFor(col.ID)
	return ok && tokenSendsData(tv.reason)
}

// tokenSendsData reports reasons the server gives for columns that send data out of TexAu.
func tokenSendsData(reason string) bool {
	switch reason {
	case "http_endpoint", "output_column", "webhook", "custom_destination":
		return true
	}
	return false
}

// --- Tools a token may use ---

// toolScopes are the scopes a tool needs with an API token: every route it calls. A tool
// missing from the map is not offered with a token, because a route it needs is not open to
// tokens (GET /workspaces, /users/me, /actions/:id, /ai-models, /waterfall-templates,
// /integrations).
var toolScopes = map[string][]string{
	"whoami":             nil,
	"list_workspaces":    nil,
	"list_tables":        {"tables:read"},
	"get_table_schema":   {"tables:read"},
	"read_rows":          {"tables:read"},
	"get_run_status":     {"tables:read"},
	"get_credit_balance": {"tables:read"},
	"update_cells":       {"tables:read", "tables:write"},
	"add_rows":           {"tables:read", "rows:write", "tables:write"},
	"import_rows":        {"tables:read", "rows:write", "tables:write"},
	"estimate_run":       {"tables:read", "runs:execute"},
	"run_table":          {"tables:read", "runs:execute"},
	"cancel_run":         {"tables:read", "runs:execute"},
	"test_column":        {"tables:read", "runs:execute"},
	"list_actions":       {"tables:read"},
	"list_templates":     {"tables:build"},
	"create_table":       {"tables:read", "tables:build"},
	"clone_template":     {"tables:read", "tables:build"},
	"add_column":         {"tables:read", "tables:build"},
	"update_column":      {"tables:read", "tables:build"},
}

// ToolsForSession is BuildTools for the saved sign-in. With an API token it keeps only the
// tools the token's scopes allow, and only whoami when the server cannot be asked about the
// token (whoami then says why).
func ToolsForSession(ctx context.Context, cfg Config, c *Client) ([]Tool, error) {
	cred, err := c.credential()
	if err == nil && cred.Kind == AuthAPIToken {
		cfg.PlatformProviders = c.platformProviders(ctx)
	}
	all := BuildTools(cfg, c)
	if err != nil || cred.Kind != AuthAPIToken {
		return all, nil
	}
	info, infoErr := c.APITokenInfo(ctx, false)
	if infoErr != nil {
		var out []Tool
		for _, tool := range all {
			if _, offered := toolScopes[tool.Name]; offered && tool.Name == "whoami" {
				out = append(out, tool)
			}
		}
		return out, infoErr
	}
	out := filterToolsByScopes(all, info.Scopes)
	if cfg.WorkspaceID != "" && !strings.EqualFold(cfg.WorkspaceID, info.WorkspaceID) {
		return out, &ToolError{Code: "invalid_arguments", Message: "TEXAU_WORKSPACE_ID names another workspace than the API " +
			"token's (" + info.WorkspaceID + "): unset it or set it to the token's workspace"}
	}
	return out, nil
}

// platformProviders reads from the public GET /config whether the server runs RichAPI and AI on
// TexAu's keys. A server that does not say is self-hosted. Only tool texts depend on it.
func (c *Client) platformProviders(ctx context.Context) bool {
	var cfg struct {
		RichAPIRequired *bool `json:"richApiRequired"`
	}
	err := c.roundTrip(ctx, http.MethodGet, "/config", nil, "", nil, "", &cfg, false)
	return err == nil && cfg.RichAPIRequired != nil && !*cfg.RichAPIRequired
}

func filterToolsByScopes(all []Tool, scopes []string) []Tool {
	has := make(map[string]bool, len(scopes))
	for _, s := range scopes {
		has[s] = true
	}
	var out []Tool
	for _, tool := range all {
		need, offered := toolScopes[tool.Name]
		if !offered {
			continue
		}
		ok := true
		for _, s := range need {
			if !has[s] {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, tool)
		}
	}
	return out
}

// NewHostedServerForToken builds an isolated per-request MCP Server for a hosted personal
// access token, using an in-memory credential (never touching disk TokenStore) and filtering
// tools strictly to the token's granted scopes.
func NewHostedServerForToken(cfg Config, token string, info APITokenInfo, logger *logrus.Logger) *Server {
	if cfg.MaxCreditsPerRun <= 0 {
		cfg.MaxCreditsPerRun = 50.0
	}
	if cfg.MaxRowsPerRun <= 0 {
		cfg.MaxRowsPerRun = defaultMaxRowsPerRun
	}
	if cfg.MaxCreditsPerSession == nil {
		def := defaultMaxCreditsPerSession
		cfg.MaxCreditsPerSession = &def
	}
	if cfg.MaxRunsPerSession <= 0 {
		cfg.MaxRunsPerSession = defaultMaxRunsPerSession
	}
	client := NewClient(cfg, TokenStore{}, logger)
	client.credentialOverride = &Credential{
		Token:  token,
		Kind:   AuthAPIToken,
		APIURL: cfg.APIURL,
	}
	copiedInfo := info
	client.api.infoToken = token
	client.api.info = &copiedInfo

	filtered := filterToolsByScopes(BuildTools(cfg, client), info.Scopes)
	srv := NewServer(logger, filtered)
	if cfg.PlatformProviders {
		for i, p := range srv.prompts {
			if strings.Contains(p.Text, "BYOK") || strings.Contains(p.Text, "own API key") {
				srv.prompts[i].Text = platformProvidersNote + "\n\n" + p.Text
			}
		}
	}
	return srv
}

// requireTokenScope refuses, before any write, a call that will need a route of scope the
// saved API token does not have, so the call cannot stop half done. With a session it does
// nothing.
func (c *Client) requireTokenScope(ctx context.Context, scope, why string) error {
	if !c.apiMode() {
		return nil
	}
	info, err := c.APITokenInfo(ctx, false)
	if err != nil {
		return err
	}
	for _, s := range info.Scopes {
		if s == scope {
			return nil
		}
	}
	return &ToolError{Code: "insufficient_scope", NotStarted: true, Message: "this call needs the API token scope " + scope +
		" " + why + ", and the token does not have it. Nothing was done. Do not retry: ask the person for a token with " +
		scope + ", or write only columns that start no paid auto-run"}
}

// refuseInTokenMode is the error for a feature that needs a route tokens cannot call.
func refuseInTokenMode(what string) error {
	return &ToolError{Code: "route_not_allowed", NotStarted: true, Message: what + " needs server routes that API tokens " +
		"cannot call (the action catalog, AI models, waterfall templates or integrations), so texau-mcp cannot check it. " +
		"Nothing was done. Do not retry: use text or formula columns, or sign in with texau-mcp login, or use the web app"}
}
