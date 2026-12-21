package fakeapi

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Personal access tokens, as the backend with AGENT_ACCESS_ENABLED=true serves them
// (middleware/agent_auth.go, middleware/agent_routes.go, entities/responses/agent_projection.go):
// a `txp_` token is checked before every route, only the routes on the allow-list are open,
// each with its scope, the workspace comes from the token, and table and column bodies come
// back without column configuration, with the server's agentRunnable, autoRun and dependsOn.

// apiToken is one issued personal access token.
type apiToken struct {
	id        string
	name      string
	scopes    map[string]bool
	expiresAt time.Time
	revoked   bool
}

// AgentRefusal is an injected refusal for a token request: status, code and Retry-After
// seconds (0: no header).
type AgentRefusal struct {
	Status     int
	Code       string
	Message    string
	RetryAfter int
}

// agentRoute is one allow-list entry.
type agentRoute struct {
	method string
	path   *regexp.Regexp
	scope  string // "" means any token
}

const uuidRE = `[0-9a-fA-F-]{36}`

var agentRoutes = []agentRoute{
	{http.MethodGet, regexp.MustCompile(`^/api/v1/agent-tokens/self$`), ""},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/workspaces/(` + uuidRE + `)/tables$`), "tables:read"},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `$`), "tables:read"},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/data$`), "tables:read"},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/jobs/active$`), "tables:read"},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/billing/credits/current/(` + uuidRE + `)$`), "tables:read"},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/actions$`), "tables:read"},
	{http.MethodPatch, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/cells/bulk$`), "tables:write"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/rows$`), "rows:write"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/run-estimate$`), "runs:execute"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/run$`), "runs:execute"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/cancel-jobs$`), "runs:execute"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/workbooks$`), "tables:build"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/tables$`), "tables:build"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/columns$`), "tables:build"},
	{http.MethodPatch, regexp.MustCompile(`^/api/v1/tables/` + uuidRE + `/columns/` + uuidRE + `$`), "tables:build"},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/templates$`), "tables:build"},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/templates/` + uuidRE + `/clone$`), "tables:build"},
}

// IssueAPIToken creates a personal access token for the seeded user and workspace.
func (f *Fake) IssueAPIToken(name string, scopes []string, expiresAt time.Time) string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	tok := "txp_" + base64.RawURLEncoding.EncodeToString(buf)
	set := map[string]bool{}
	for _, s := range scopes {
		set[s] = true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.apiTokens == nil {
		f.apiTokens = map[string]*apiToken{}
	}
	f.apiTokens[tok] = &apiToken{id: uuid.NewString(), name: name, scopes: set, expiresAt: expiresAt}
	return tok
}

// RevokeAPIToken revokes a token: every later request with it gets 401.
func (f *Fake) RevokeAPIToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t := f.apiTokens[token]; t != nil {
		t.revoked = true
	}
}

// ExpireAPIToken moves a token's expiry into the past.
func (f *Fake) ExpireAPIToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t := f.apiTokens[token]; t != nil {
		t.expiresAt = time.Now().Add(-time.Minute)
	}
}

// SetAgentAccess turns personal access tokens on or off (AGENT_ACCESS_ENABLED).
func (f *Fake) SetAgentAccess(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agentAccessOff = !on
}

// SetAgentRefusal makes the next token request matching method and path suffix answer r.
// An empty method matches any method.
func (f *Fake) SetAgentRefusal(method, suffix string, r AgentRefusal) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agentRefusals = append(f.agentRefusals, pendingRefusal{method: method, suffix: suffix, r: r})
}

// AgentRequests returns "METHOD path X-Workspace-Id" for every request made with a token.
func (f *Fake) AgentRequests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.agentRequests...)
}

type pendingRefusal struct {
	method string
	suffix string
	r      AgentRefusal
}

// getConfig mirrors handlers.GetPublicConfig (written directly). An older server
// (Options.NoAgentTokens) has no agentAccessEnabled field.
func (f *Fake) getConfig(ctx *gin.Context) {
	f.mu.Lock()
	off := f.agentAccessOff
	f.mu.Unlock()
	body := gin.H{"billingEnabled": !f.opts.Unmetered, "edition": "oss", "authProvider": "local", "richApiRequired": !f.opts.PlatformProviders}
	if !f.opts.NoAgentTokens {
		body["agentAccessEnabled"] = !off
	}
	ctx.JSON(http.StatusOK, body)
}

// agentAuth runs before every route. Requests without a txp_ bearer token pass through.
func (f *Fake) agentAuth(ctx *gin.Context) {
	if f.opts.NoAgentTokens && ctx.Request.URL.Path == "/api/v1/agent-tokens/self" {
		ctx.AbortWithStatus(http.StatusNotFound)
		return
	}
	header := ctx.GetHeader("Authorization")
	tok, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || !strings.HasPrefix(strings.TrimSpace(tok), "txp_") || ctx.Request.URL.Path == "/api/v1/config" {
		if ctx.Request.URL.Path == "/api/v1/agent-tokens/self" && !f.opts.NoAgentTokens {
			f.mu.Lock()
			off := f.agentAccessOff
			f.mu.Unlock()
			if off {
				ctx.AbortWithStatus(http.StatusNotFound)
				return
			}
			errorBody(ctx, http.StatusForbidden, "agent_token_required", "Only a personal access token can call this route.")
		}
		return
	}
	tok = strings.TrimSpace(tok)
	method, path := ctx.Request.Method, ctx.Request.URL.Path
	f.mu.Lock()
	f.agentRequests = append(f.agentRequests, method+" "+path+" "+ctx.GetHeader("X-Workspace-Id"))
	t := f.apiTokens[tok]
	off := f.agentAccessOff || f.opts.NoAgentTokens
	var refusal *AgentRefusal
	if t != nil && !off && !t.revoked && time.Now().Before(t.expiresAt) {
		for i, p := range f.agentRefusals {
			if (p.method == "" || p.method == method) && strings.HasSuffix(path, p.suffix) {
				r := p.r
				refusal = &r
				f.agentRefusals = append(f.agentRefusals[:i], f.agentRefusals[i+1:]...)
				break
			}
		}
	}
	f.mu.Unlock()
	if t == nil || off || t.revoked || !time.Now().Before(t.expiresAt) {
		errorBody(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired token")
		return
	}
	if refusal != nil {
		if refusal.RetryAfter > 0 {
			ctx.Header("Retry-After", strconv.Itoa(refusal.RetryAfter))
		}
		msg := refusal.Message
		if msg == "" {
			msg = "refused: " + refusal.Code
		}
		errorBody(ctx, refusal.Status, refusal.Code, msg)
		return
	}
	var route *agentRoute
	var groups []string
	for i := range agentRoutes {
		r := &agentRoutes[i]
		if r.method != method {
			continue
		}
		if m := r.path.FindStringSubmatch(path); m != nil {
			route, groups = r, m
			break
		}
	}
	if route == nil {
		errorBody(ctx, http.StatusForbidden, "agent_route_not_allowed", "This route is not available to personal access tokens.")
		return
	}
	if route.scope != "" && !t.scopes[route.scope] {
		errorBody(ctx, http.StatusForbidden, "insufficient_scope", "This token lacks the "+route.scope+" scope.")
		return
	}
	if ws := ctx.GetHeader("X-Workspace-Id"); ws != "" && !strings.EqualFold(ws, WorkspaceID) {
		errorBody(ctx, http.StatusForbidden, "agent_workspace_mismatch", "This token belongs to another workspace.")
		return
	}
	if len(groups) > 1 && !strings.EqualFold(groups[1], WorkspaceID) {
		errorBody(ctx, http.StatusForbidden, "agent_workspace_mismatch", "This token belongs to another workspace.")
		return
	}
	if path == "/api/v1/agent-tokens/self" {
		scopes := make([]string, 0, len(t.scopes))
		for _, s := range []string{"tables:read", "tables:write", "rows:write", "runs:execute", "tables:build"} {
			if t.scopes[s] {
				scopes = append(scopes, s)
			}
		}
		ctx.AbortWithStatusJSON(http.StatusOK, gin.H{"data": gin.H{
			"id": t.id, "name": t.name, "workspaceId": WorkspaceID, "scopes": scopes, "expiresAt": t.expiresAt,
		}})
		return
	}
	// The workspace comes from the token.
	ctx.Request.Header.Set("X-Workspace-Id", WorkspaceID)
	ctx.Set("agent", true)
	ctx.Set("token", tok)
	ctx.Set("user_id", UserID)

	// Strip column configuration from what the handler writes.
	rec := &bodyRecorder{ResponseWriter: ctx.Writer}
	ctx.Writer = rec
	ctx.Next()
	ctx.Writer = rec.ResponseWriter
	out := rec.buf.Bytes()
	// Row data is sent as it is: only table and column answers are projected.
	if projected, ok := projectAgentBody(out, f.agentBlockedActions()); ok && !strings.HasSuffix(path, "/data") {
		out = projected
	}
	ctx.Writer.Header().Set("Content-Length", strconv.Itoa(len(out)))
	ctx.Writer.WriteHeader(rec.status())
	_, _ = ctx.Writer.Write(out)
}

func (f *Fake) agentBlockedActions() map[string]string {
	return map[string]string{
		strings.ToLower(ActionWebScrape): "action_takes_destination",
		strings.ToLower(ActionCRMDelete): "action_category",
		strings.ToLower(ActionCRMSearch): "action_category",
		strings.ToLower(ActionInactive):  "action_unknown",
	}
}

// bodyRecorder holds the handler's body so agentAuth can rewrite it.
type bodyRecorder struct {
	gin.ResponseWriter
	buf  bytes.Buffer
	code int
}

func (r *bodyRecorder) WriteHeader(code int) { r.code = code }
func (r *bodyRecorder) WriteHeaderNow()      {}
func (r *bodyRecorder) Write(b []byte) (int, error) {
	return r.buf.Write(b)
}
func (r *bodyRecorder) WriteString(s string) (int, error) { return r.buf.WriteString(s) }
func (r *bodyRecorder) Status() int                       { return r.status() }
func (r *bodyRecorder) Written() bool                     { return r.code != 0 || r.buf.Len() > 0 }
func (r *bodyRecorder) Size() int                         { return r.buf.Len() }
func (r *bodyRecorder) status() int {
	if r.code == 0 {
		return http.StatusOK
	}
	return r.code
}

// projectAgentBody replaces every column object in a JSON body with its token form.
func projectAgentBody(body []byte, blocked map[string]string) ([]byte, bool) {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, false
	}
	changed := false
	var walk func(any) any
	walk = func(x any) any {
		switch t := x.(type) {
		case map[string]any:
			if cols, ok := t["columns"].([]any); ok {
				ids := map[string]bool{}
				for _, c := range cols {
					if m, ok := c.(map[string]any); ok {
						if id, ok := m["id"].(string); ok {
							ids[strings.ToLower(id)] = true
						}
					}
				}
				for i, c := range cols {
					if m, ok := c.(map[string]any); ok && m["columnType"] != nil {
						cols[i] = agentColumn(m, ids, blocked)
						changed = true
					}
				}
			}
			if _, isCol := t["columnType"]; isCol && t["id"] != nil {
				changed = true
				return agentColumn(t, nil, blocked)
			}
			for k, val := range t {
				if k != "columns" {
					t[k] = walk(val)
				}
			}
			return t
		case []any:
			for i := range t {
				t[i] = walk(t[i])
			}
			return t
		}
		return x
	}
	v = walk(v)
	if !changed {
		return nil, false
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	return out, true
}

var refRE = regexp.MustCompile(`\{\{\s*([0-9a-fA-F-]{36})\s*\}\}`)

// agentColumn is responses.AgentSafeColumn for a column object.
func agentColumn(m map[string]any, inTable map[string]bool, blocked map[string]string) map[string]any {
	configs := map[string]map[string]any{}
	for _, k := range []string{"processorConfig", "derivedConfig", "datasourceConfig", "outConfig"} {
		if c, ok := m[k].(map[string]any); ok && c != nil {
			configs[k] = c
		}
	}
	runSettings := map[string]any{}
	for _, c := range configs {
		if rs, ok := c["run_settings"].(map[string]any); ok {
			runSettings = rs
			break
		}
	}
	id, _ := m["id"].(string)
	deps := []string{}
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if _, err := uuid.Parse(s); err != nil || s == strings.ToLower(id) || seen[s] {
			return
		}
		if inTable != nil && !inTable[s] {
			return
		}
		seen[s] = true
		deps = append(deps, s)
	}
	if list, ok := runSettings["depends_on"].([]any); ok {
		for _, x := range list {
			if s, ok := x.(string); ok {
				add(s)
			}
		}
	}
	for _, c := range configs {
		for _, key := range []string{"input_mapping", "output_mapping"} {
			if mp, ok := c[key].(map[string]any); ok {
				for _, x := range mp {
					if s, ok := x.(string); ok {
						add(s)
						for _, sub := range refRE.FindAllStringSubmatch(s, -1) {
							add(sub[1])
						}
					}
				}
			}
		}
		if f, ok := c["formula"].(string); ok {
			for _, sub := range refRE.FindAllStringSubmatch(f, -1) {
				add(sub[1])
			}
		}
	}
	colType, _ := m["columnType"].(string)
	runnable, reason := true, ""
	hasKey := func(name string) bool {
		for _, c := range configs {
			for k := range c {
				if strings.EqualFold(k, name) {
					return true
				}
			}
		}
		return false
	}
	switch {
	case colType == "static" || colType == "derived":
	case hasKey("http_endpoint"):
		runnable, reason = false, "http_endpoint"
	case colType == "out" || configs["outConfig"] != nil:
		runnable, reason = false, "output_column"
	case hasKey("prompt_id") || hasKey("promptId") || hasKey("prompt") || hasKey("source"):
		runnable, reason = false, "ai_column"
	case colType == "processor" || colType == "datasource":
		action, _ := m["actionId"].(string)
		if action == "" {
			for _, c := range configs {
				if a, ok := c["action_id"].(string); ok {
					action = a
				}
			}
		}
		if action == "" {
			runnable, reason = false, "unknown_kind"
		} else if r, bad := blocked[strings.ToLower(action)]; bad {
			runnable, reason = false, r
		}
	default:
		runnable, reason = false, "unknown_kind"
	}
	auto, _ := runSettings["auto_trigger"].(bool)
	out := map[string]any{}
	for _, k := range []string{"id", "columnName", "displayName", "columnType", "dataType", "dataSemanticType", "columnOrder",
		"isVisible", "isRequired", "isHiddenByDefault", "actionId", "parentColumnId", "waterfallGroupId", "credits",
		"createdAt", "updatedAt", "tableInstanceId"} {
		if v, ok := m[k]; ok && v != nil {
			out[k] = v
		}
	}
	out["runnable"] = colType != "static"
	out["autoRun"] = auto
	out["agentRunnable"] = runnable
	if !runnable {
		out["agentBlockedReason"] = reason
	}
	out["dependsOn"] = deps
	return out
}
