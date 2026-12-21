package middleware

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// Gin context keys set for a request authenticated with a personal access token.
const (
	ctxAgentPrincipal = "agent_principal"
	// CtxAgentGrantID holds the grant id of a personal access token request.
	CtxAgentGrantID = "agent_grant_id"
)

// agentInvalidTokenMessage is the body of every 401 for a personal access token, so the answer
// does not tell whether the token exists, expired, was revoked or the feature is off. It is the
// same text the session path uses for a bad token.
const agentInvalidTokenMessage = "Invalid or expired token"

// agentInsecureTransportMessage is the only 401 that differs: it names the setting to change.
const agentInsecureTransportMessage = "Personal access tokens are refused over plain HTTP from another machine. " +
	"Serve the API over HTTPS, or set AGENT_PERSONAL_TOKENS_ALLOW_HTTP=true (the token then travels in clear)."

// IsAgentRequest reports whether the request was authenticated with a personal access token.
func IsAgentRequest(c *gin.Context) bool {
	_, ok := c.Get(ctxAgentPrincipal)
	return ok
}

// AgentPrincipalFrom returns the principal of a personal access token request, or nil.
func AgentPrincipalFrom(c *gin.Context) *services.AgentPrincipal {
	v, ok := c.Get(ctxAgentPrincipal)
	if !ok {
		return nil
	}
	p, _ := v.(*services.AgentPrincipal)
	return p
}

// RejectAgentTokens refuses any request authenticated with a personal access token. Token
// management routes use it so a token can never mint, list or revoke tokens, even if a later
// change put them on the allow-list.
func RejectAgentTokens() gin.HandlerFunc {
	return func(c *gin.Context) {
		if IsAgentRequest(c) {
			abortAgent(c, http.StatusForbidden, "agent_route_not_allowed", "Personal access tokens cannot call this route.")
			return
		}
		c.Next()
	}
}

func abortAgent(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, responses.ErrorResponse{Success: false, Error: msg, Code: code})
}

// parseTrustedProxies turns TRUSTED_PROXIES (IPs or CIDRs) into networks. Invalid entries are
// skipped here; router.applyTrustedProxies already refuses to start with one.
func parseTrustedProxies(entries []string) []*net.IPNet {
	var nets []*net.IPNet
	for _, e := range entries {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if !strings.Contains(e, "/") {
			if ip := net.ParseIP(e); ip != nil {
				bits := 128
				if ip.To4() != nil {
					ip, bits = ip.To4(), 32
				}
				nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			}
			continue
		}
		if _, n, err := net.ParseCIDR(e); err == nil {
			nets = append(nets, n)
		}
	}
	return nets
}

// agentTransport decides whether a personal access token may be used on this request and
// returns the client IP to record. HTTPS is accepted from anywhere. Plain HTTP is accepted from
// loopback, or from anywhere with AGENT_PERSONAL_TOKENS_ALLOW_HTTP. X-Forwarded-Proto and the
// forwarded client IP are believed only from a peer listed in TRUSTED_PROXIES; with that list
// empty no forwarded header is believed (stricter than Gin's hosted default, which trusts all).
func (a *Auth) agentTransport(c *gin.Context) (allowed bool, clientIP string) {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		host = c.Request.RemoteAddr
	}
	peer := net.ParseIP(host)
	trustedPeer := false
	if peer != nil {
		for _, n := range a.trustedProxies {
			if n.Contains(peer) {
				trustedPeer = true
				break
			}
		}
	}
	client := peer
	if trustedPeer {
		// Gin resolves X-Forwarded-For through the same TRUSTED_PROXIES list.
		if ip := net.ParseIP(c.ClientIP()); ip != nil {
			client = ip
		}
	}
	if client != nil {
		clientIP = client.String()
	}

	https := c.Request.TLS != nil
	if !https && trustedPeer {
		proto := c.GetHeader("X-Forwarded-Proto")
		if i := strings.IndexByte(proto, ','); i >= 0 {
			proto = proto[:i]
		}
		https = strings.EqualFold(strings.TrimSpace(proto), "https")
	}
	if https || a.config.AgentPersonalTokensAllowHTTP {
		return true, clientIP
	}
	// Loopback is local only when nothing forwarded the request: a reverse proxy on the same
	// host that is not in TRUSTED_PROXIES connects from loopback on behalf of every client.
	return client != nil && client.IsLoopback() && !hasForwardingHeaders(c.Request), clientIP
}

// agentForwardingHeaders are the headers a proxy adds when it forwards a request.
var agentForwardingHeaders = []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "Forwarded", "X-Real-IP"}

func hasForwardingHeaders(r *http.Request) bool {
	for _, h := range agentForwardingHeaders {
		if _, ok := r.Header[http.CanonicalHeaderKey(h)]; ok {
			return true
		}
	}
	return false
}

// agentMaxBodyBytes bounds how much of a token request body is read to look for repeated keys.
const agentMaxBodyBytes = 32 << 20

const (
	defaultAgentInflightWritesPerToken = 4
	defaultAgentInflightWritesPerUser  = 8
)

// agentInflight counts the token writes in flight in this process, per token (grant) and per
// user, so one caller's slow writes (each may wait up to 15 s for a busy table) cannot fill the
// process's table-lock capacity that other callers need.
type agentInflight struct {
	mu     sync.Mutex
	tokens map[string]int
	users  map[string]int
}

func (f *agentInflight) enter(grantID, userID string, cfg *entities.Config) (done func(), ok bool) {
	perToken, perUser := defaultAgentInflightWritesPerToken, defaultAgentInflightWritesPerUser
	if cfg != nil && cfg.AgentMaxInflightWritesPerToken > 0 {
		perToken = cfg.AgentMaxInflightWritesPerToken
	}
	if cfg != nil && cfg.AgentMaxInflightWritesPerUser > 0 {
		perUser = cfg.AgentMaxInflightWritesPerUser
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tokens == nil {
		f.tokens, f.users = map[string]int{}, map[string]int{}
	}
	if f.tokens[grantID] >= perToken || f.users[userID] >= perUser {
		return nil, false
	}
	f.tokens[grantID]++
	f.users[userID]++
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.tokens[grantID]--; f.tokens[grantID] <= 0 {
			delete(f.tokens, grantID)
		}
		if f.users[userID]--; f.users[userID] <= 0 {
			delete(f.users, userID)
		}
	}, true
}

// CtxCheckedJSONBody holds the bytes of a token request's body after refuseDuplicateJSONKeys
// read them and found no repeated key. The column handlers (bindJSONRejectingDuplicateKeys)
// bind these bytes, so a token body is read and scanned once.
const CtxCheckedJSONBody = "agent_checked_json_body"

// refuseDuplicateJSONKeys reports whether a token's JSON body repeats a key in one object
// (columncfg.CheckDuplicateKeys, the same check the column routes use for every caller).
// encoding/json keeps only the last of repeated keys, so what a check reads and what is stored
// could differ. The body is restored for the handler, and a body that passed is kept under
// CtxCheckedJSONBody.
func refuseDuplicateJSONKeys(c *gin.Context) (refused bool, tooLarge bool) {
	if c.Request.Body == nil || c.Request.Body == http.NoBody {
		return false, false
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, agentMaxBodyBytes+1))
	_ = c.Request.Body.Close()
	if err != nil {
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))
		return false, false
	}
	if len(raw) > agentMaxBodyBytes {
		return false, true
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	if columncfg.CheckDuplicateKeys(raw) != nil {
		return true, false
	}
	c.Set(CtxCheckedJSONBody, raw)
	return false, false
}

// handleAgentToken authenticates a txp_ bearer. It never reaches JWT parsing, and the session
// path never reaches it. Order: 401 checks, rate limit, route allow-list and scope (403),
// workspace pinning (403), run brake (429), then the existing route middleware runs.
func (a *Auth) handleAgentToken(c *gin.Context, token string) {
	// A route with the auth middleware twice must not authenticate or count the call twice.
	if IsAgentRequest(c) {
		c.Next()
		return
	}
	if !a.config.AgentAccessEnabled || a.agent == nil {
		a.abortUnauthorized(c, agentInvalidTokenMessage)
		return
	}
	allowed, clientIP := a.agentTransport(c)
	if !allowed {
		abortAgent(c, http.StatusUnauthorized, "AGENT_TOKEN_INSECURE_TRANSPORT", agentInsecureTransportMessage)
		return
	}

	ctx := c.Request.Context()
	p, err := a.agent.Authenticate(ctx, token)
	if err != nil {
		if errors.Is(err, services.ErrAgentAccessUnavailable) {
			a.logger.WithContext(ctx).Error("agent token check unavailable, rejecting request")
			abortAgent(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Agent access is temporarily unavailable")
			return
		}
		a.abortUnauthorized(c, agentInvalidTokenMessage)
		return
	}
	ctx = clients.WithValue(ctx, clients.AgentGrantIDKey, p.GrantID)
	c.Request = c.Request.WithContext(ctx)

	method := c.Request.Method
	write := method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
	if err := a.agent.CheckRateLimit(ctx, p, write); err != nil {
		a.abortAgentLimit(c, err)
		return
	}

	rule, ok := agentRouteAllowList[method+" "+c.FullPath()]
	if !ok {
		a.logger.WithFields(ctx, map[string]interface{}{"route": method + " " + c.FullPath()}).Warn("personal access token refused on a route outside the allow-list")
		abortAgent(c, http.StatusForbidden, "agent_route_not_allowed", "Personal access tokens cannot call this route.")
		return
	}
	if rule.Scope != agentScopeAnyToken {
		if !p.HasScope(rule.Scope) {
			abortAgent(c, http.StatusForbidden, "insufficient_scope", "This token lacks the "+string(rule.Scope)+" scope.")
			return
		}
		if models.IsPlatformAdminScope(rule.Scope) && (p.User == nil || !p.User.IsPlatformAdmin()) {
			abortAgent(c, http.StatusForbidden, "FORBIDDEN", "Only platform administrators can use "+string(rule.Scope)+".")
			return
		}
		if minRole, _ := models.AgentScopeMinRole(rule.Scope); !HasRoleOrAbove(p.Role, minRole) {
			abortAgent(c, http.StatusForbidden, "insufficient_role", "Your workspace role no longer allows "+string(rule.Scope)+".")
			return
		}
	}
	if !a.pinAgentWorkspace(c, p.WorkspaceID) {
		abortAgent(c, http.StatusForbidden, "agent_workspace_mismatch", "This token is bound to another workspace.")
		return
	}
	if write {
		done, ok := a.inflight.enter(p.GrantID, p.UserID, a.config)
		if !ok {
			c.Header("Retry-After", "1")
			abortAgent(c, http.StatusTooManyRequests, "agent_too_many_inflight_writes", "Too many requests from this token or user are still running. Try again.")
			return
		}
		defer done()
		refused, tooLarge := refuseDuplicateJSONKeys(c)
		if tooLarge {
			abortAgent(c, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large.")
			return
		}
		if refused {
			abortAgent(c, http.StatusBadRequest, "duplicate_json_key", "A JSON object in the request repeats a key.")
			return
		}
	}
	if rule.RunStart {
		if err := a.agent.CheckRunBrake(ctx, p); err != nil {
			a.abortAgentLimit(c, err)
			return
		}
	}

	// The same values the session path and the workspace member middleware set. user_role is
	// left unset: a token never carries the owner's platform role.
	setAuthenticatedUser(c, p.UserID)
	if p.User != nil {
		c.Set("user_email", p.User.Email)
		c.Set("first_name", p.User.FirstName)
		c.Set("last_name", p.User.LastName)
		c.Set("is_onboarded", p.User.IsOnboarded)
	}
	c.Set("workspace_id", p.WorkspaceID)
	c.Set("organization_id", p.OrganizationID)
	c.Set("membership_id", p.MembershipID)
	c.Set("membership_role", string(p.Role))
	c.Set(ctxAgentPrincipal, p)
	c.Set(CtxAgentGrantID, p.GrantID)
	ctx = models.WithActor(c.Request.Context(), models.Actor{Type: models.ActorAgent, ID: p.GrantID, Label: p.Name})
	ctx = models.WithAgentPolicy(ctx, models.AgentPolicy{
		Scopes:             p.Scopes,
		AllowedEgressHosts: p.AllowedEgressHosts,
		DailyCreditCeiling: p.DailyCreditCeiling,
	})
	if intent := strings.TrimSpace(c.GetHeader("X-Agent-Intent")); intent != "" || strings.TrimSpace(c.GetHeader("X-MCP-Intent")) != "" {
		if intent == "" {
			intent = strings.TrimSpace(c.GetHeader("X-MCP-Intent"))
		}
		if utf8.RuneCountInString(intent) > 500 {
			abortAgent(c, http.StatusBadRequest, "invalid_intent", "intent must be at most 500 characters")
			return
		}
		ctx = models.WithAgentIntent(ctx, intent)
	}
	// Cell writes can start auto-triggered runs; the service charges them to this brake.
	ctx = services.WithAgentRunBrake(ctx, func(ctx context.Context) error { return a.agent.CheckRunBrake(ctx, p) })
	// Work that outlives the request (auto-triggered runs) authorises the token again.
	ctx = services.WithAgentReauthorize(ctx, func(ctx context.Context) error { return a.agent.Reauthorize(ctx, p) })
	c.Request = c.Request.WithContext(ctx)

	a.agent.RecordUse(c.Request.Context(), p, clientIP)
	c.Next()
}

// pinAgentWorkspace makes the grant's workspace the only one this request can name. A path
// parameter, header or query value naming another workspace is refused; otherwise
// X-Workspace-Id is set so the existing workspace middleware resolves the grant's workspace.
func (a *Auth) pinAgentWorkspace(c *gin.Context, workspaceID string) bool {
	for _, v := range []string{
		c.Param("workspaceId"), c.Param("innerWorkspaceId"), c.Param("workspaceID"),
		c.GetHeader("X-Workspace-Id"), c.GetHeader("workspaceId"), c.Query("workspaceId"),
	} {
		if v != "" && v != workspaceID {
			return false
		}
	}
	c.Request.Header.Del("workspaceId")
	c.Request.Header.Set("X-Workspace-Id", workspaceID)
	return true
}

func (a *Auth) abortAgentLimit(c *gin.Context, err error) {
	var limit *services.AgentLimitError
	if errors.As(err, &limit) {
		c.Header("Retry-After", strconv.Itoa(limit.RetryAfterSeconds))
		code, msg := "RATE_LIMITED", "Too many requests for this token"
		if limit.Run {
			code, msg = "agent_run_limit", "This token has started too many runs this hour"
		}
		abortAgent(c, http.StatusTooManyRequests, code, msg)
		return
	}
	a.logger.WithContext(c.Request.Context()).Error("agent rate limit unavailable, rejecting request")
	abortAgent(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Agent access is temporarily unavailable")
}
