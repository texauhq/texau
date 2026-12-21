package middleware

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const (
	agentWS    = "11111111-1111-4111-8111-111111111111"
	agentOther = "22222222-2222-4222-8222-222222222222"
)

// validAgentToken has the exact personal token shape.
var validAgentToken = "txp_" + strings.Repeat("A", 43)

// fakeAgentAccess is a scripted services.AgentAccessService.
type fakeAgentAccess struct {
	principal  *services.AgentPrincipal
	authErr    error
	rateErr    error
	runErr     error
	authCalls  int
	rateCalls  int
	runCalls   int
	usedIPs    []string
	lastWrites []bool
	reauthErr  error
	reauthed   []*services.AgentPrincipal
}

func (f *fakeAgentAccess) Reauthorize(_ context.Context, p *services.AgentPrincipal) error {
	f.reauthed = append(f.reauthed, p)
	return f.reauthErr
}

func (f *fakeAgentAccess) CreatePersonalToken(context.Context, string, *requests.CreateAgentTokenRequest) (*responses.CreatedAgentTokenResponse, error) {
	panic("not used")
}
func (f *fakeAgentAccess) ListPersonalTokens(context.Context, string, string) ([]responses.AgentTokenResponse, error) {
	panic("not used")
}
func (f *fakeAgentAccess) RevokePersonalToken(context.Context, string, string) error {
	panic("not used")
}
func (f *fakeAgentAccess) Authenticate(_ context.Context, token string) (*services.AgentPrincipal, error) {
	f.authCalls++
	if f.authErr != nil {
		return nil, f.authErr
	}
	return f.principal, nil
}
func (f *fakeAgentAccess) CheckRateLimit(_ context.Context, _ *services.AgentPrincipal, write bool) error {
	f.rateCalls++
	f.lastWrites = append(f.lastWrites, write)
	return f.rateErr
}
func (f *fakeAgentAccess) CheckRunBrake(context.Context, *services.AgentPrincipal) error {
	f.runCalls++
	return f.runErr
}
func (f *fakeAgentAccess) RecordUse(_ context.Context, _ *services.AgentPrincipal, ip string) {
	f.usedIPs = append(f.usedIPs, ip)
}

// spyService records whether session-token verification ran. Any other call panics.
type spyService struct {
	services.Service
	clerkCalls, localCalls int
}

func (s *spyService) VerifyClerkToken(context.Context, string) (string, error) {
	s.clerkCalls++
	return "", assert.AnError
}
func (s *spyService) VerifyLocalToken(context.Context, string) (string, error) {
	s.localCalls++
	return "", assert.AnError
}

func newPrincipal(role models.WorkspaceRole, scopes ...models.AgentScope) *services.AgentPrincipal {
	return &services.AgentPrincipal{
		GrantID: "grant-1", TokenID: "token-1", Name: "laptop", UserID: "user-1", WorkspaceID: agentWS,
		OrganizationID: "org-1", MembershipID: "m-1", Role: role, Scopes: scopes,
		ExpiresAt: time.Now().Add(time.Hour),
		User:      &models.User{ID: "user-1", Email: "owner@example.com", Role: "admin"},
	}
}

type agentHarness struct {
	engine *gin.Engine
	agent  *fakeAgentAccess
	spy    *spyService
	config *entities.Config
	seen   map[string]interface{}
	// hold, when set, makes write handlers signal entered and wait (in-flight tests).
	hold    chan struct{}
	entered chan struct{}
}

// newAgentHarness wires the auth middleware on a few routes that share the real paths of the
// allow-list, so c.FullPath() matches exactly as in the real router.
func newAgentHarness(t *testing.T, features edition.Features, mutate ...func(*entities.Config)) *agentHarness {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &entities.Config{AppEnv: "production", LogLevel: "error", Features: features, AgentAccessEnabled: true}
	for _, m := range mutate {
		m(cfg)
	}
	base := logrus.New()
	base.SetOutput(io.Discard)
	h := &agentHarness{agent: &fakeAgentAccess{principal: newPrincipal(models.WorkspaceRoleEditor, models.AgentScopeTablesRead, models.AgentScopeRunsExecute, models.AgentScopeTablesWrite)}, spy: &spyService{}, config: cfg, seen: map[string]interface{}{}}
	auth := NewAuthWithAgentAccess(h.spy, nil, &clients.Logger{Logger: base}, cfg, h.agent)
	r := gin.New()
	record := func(c *gin.Context) {
		if h.hold != nil && c.Request.Method != http.MethodGet {
			// in-flight tests: no shared map writes from concurrent requests
			h.entered <- struct{}{}
			<-h.hold
			c.Status(http.StatusOK)
			return
		}
		for _, k := range []string{"user_id", "user_role", "user_email", "workspace_id", "organization_id", "membership_role", CtxAgentGrantID} {
			h.seen[k], _ = c.Get(k)
		}
		h.seen["header_ws"] = c.GetHeader("X-Workspace-Id")
		if a, ok := models.ActorFromContext(c.Request.Context()); ok {
			h.seen["actor"] = a
		}
		if pol, ok := models.AgentPolicyFromContext(c.Request.Context()); ok {
			h.seen["agent_policy"] = pol
		}
		if brake := services.AgentRunBrakeFrom(c.Request.Context()); brake != nil {
			h.seen["run_brake"] = brake
		}
		if re := services.AgentReauthorizeFrom(c.Request.Context()); re != nil {
			h.seen["reauthorize"] = re
		}
		c.Status(http.StatusOK)
	}
	r.GET("/api/v1/tables/:tableId", auth.Handler(), record)
	r.GET("/api/v1/workspaces/:workspaceId/tables", auth.Handler(), record)
	r.PATCH("/api/v1/tables/:tableId/cells/bulk", auth.Handler(), record)
	r.POST("/api/v1/tables/:tableId/run", auth.Handler(), record)
	r.POST("/api/v1/tables/:tableId/rows", auth.Handler(), record)
	r.DELETE("/api/v1/tables/:tableId/views/:viewId", auth.Handler(), record)
	r.POST("/api/v1/agent-tokens", auth.Handler(), RejectAgentTokens(), record)
	r.GET("/api/v1/agent-tokens/self", auth.Handler(), auth.Handler(), record)
	h.engine = r
	return h
}

type agentReq struct {
	method, path, token, remote string
	headers                     map[string]string
	tls                         bool
	body                        string
}

func (h *agentHarness) do(r agentReq) *httptest.ResponseRecorder {
	if r.method == "" {
		r.method = http.MethodGet
	}
	if r.token == "" {
		r.token = validAgentToken
	}
	body := r.body
	if body == "" {
		body = "{}"
	}
	req := httptest.NewRequest(r.method, r.path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+r.token)
	req.RemoteAddr = "127.0.0.1:50000"
	if r.remote != "" {
		req.RemoteAddr = r.remote
	}
	if r.tls {
		req.TLS = &tls.ConnectionState{}
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.engine.ServeHTTP(rec, req)
	return rec
}

func code(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body responses.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body.Code
}

func TestAgentAuth_ValidTokenOnAllowedRoute(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	rec := h.do(agentReq{path: "/api/v1/tables/t1"})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "user-1", h.seen["user_id"])
	assert.Equal(t, agentWS, h.seen["workspace_id"])
	assert.Equal(t, agentWS, h.seen["header_ws"], "X-Workspace-Id is set to the grant's workspace for the existing middleware")
	assert.Equal(t, "org-1", h.seen["organization_id"])
	assert.Equal(t, "EDITOR", h.seen["membership_role"])
	assert.Equal(t, "grant-1", h.seen[CtxAgentGrantID])
	assert.Nil(t, h.seen["user_role"], "a token never carries the owner's platform role")
	assert.Equal(t, models.Actor{Type: models.ActorAgent, ID: "grant-1", Label: "laptop"}, h.seen["actor"])
	assert.Equal(t, []string{"127.0.0.1"}, h.agent.usedIPs)
	assert.Equal(t, []bool{false}, h.agent.lastWrites, "a GET counts once")
}

func TestAgentAuth_PathsAreSeparate(t *testing.T) {
	for name, features := range map[string]edition.Features{"oss": edition.Defaults(edition.OSS), "hosted": edition.Defaults(edition.Hosted)} {
		t.Run(name, func(t *testing.T) {
			h := newAgentHarness(t, features)
			rec := h.do(agentReq{path: "/api/v1/tables/t1"})
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Zero(t, h.spy.clerkCalls+h.spy.localCalls, "a txp_ bearer never reaches JWT parsing")

			rec = h.do(agentReq{path: "/api/v1/tables/t1", token: fakeJWTShape()})
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Equal(t, 1, h.agent.authCalls, "a JWT-looking bearer never enters the token path")
			assert.Equal(t, 1, h.spy.clerkCalls+h.spy.localCalls)
		})
	}
}

func TestAgentAuth_UniformUnauthorized(t *testing.T) {
	// Flag off, no service wired, and a refused token all produce the same body as a bad session token.
	flagOff := newAgentHarness(t, edition.Defaults(edition.OSS), func(c *entities.Config) { c.AgentAccessEnabled = false })
	offRec := flagOff.do(agentReq{path: "/api/v1/tables/t1"})
	assert.Zero(t, flagOff.agent.authCalls, "with the flag off the token is not even looked up")

	refused := newAgentHarness(t, edition.Defaults(edition.OSS))
	refused.agent.authErr = services.ErrAgentTokenInvalid
	refusedRec := refused.do(agentReq{path: "/api/v1/tables/t1"})

	jwtRec := refused.do(agentReq{path: "/api/v1/tables/t1", token: "not-a-real-token"})

	for _, rec := range []*httptest.ResponseRecorder{offRec, refusedRec, jwtRec} {
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	assert.JSONEq(t, offRec.Body.String(), refusedRec.Body.String())
	assert.JSONEq(t, offRec.Body.String(), jwtRec.Body.String())
}

func TestAgentAuth_UnavailableFailsClosed(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	h.agent.authErr = services.ErrAgentAccessUnavailable
	assert.Equal(t, http.StatusServiceUnavailable, h.do(agentReq{path: "/api/v1/tables/t1"}).Code)

	h = newAgentHarness(t, edition.Defaults(edition.OSS))
	h.agent.rateErr = services.ErrAgentAccessUnavailable
	assert.Equal(t, http.StatusServiceUnavailable, h.do(agentReq{path: "/api/v1/tables/t1"}).Code)

	h = newAgentHarness(t, edition.Defaults(edition.OSS))
	h.agent.runErr = services.ErrAgentAccessUnavailable
	assert.Equal(t, http.StatusServiceUnavailable, h.do(agentReq{method: http.MethodPost, path: "/api/v1/tables/t1/run"}).Code)
}

func TestAgentAuth_RouteNotAllowed(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	rec := h.do(agentReq{method: http.MethodDelete, path: "/api/v1/tables/t1/views/v1"})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "agent_route_not_allowed", code(t, rec))

	rec = h.do(agentReq{method: http.MethodPost, path: "/api/v1/agent-tokens"})
	assert.Equal(t, http.StatusForbidden, rec.Code, "a token cannot mint tokens")
	assert.Equal(t, "agent_route_not_allowed", code(t, rec))
}

func TestAgentAuth_ScopeAndRole(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	rec := h.do(agentReq{method: http.MethodPost, path: "/api/v1/tables/t1/rows"})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "insufficient_scope", code(t, rec))

	h.agent.principal = newPrincipal(models.WorkspaceRoleViewer, models.AgentScopeTablesRead, models.AgentScopeTablesWrite)
	rec = h.do(agentReq{method: http.MethodPatch, path: "/api/v1/tables/t1/cells/bulk"})
	assert.Equal(t, http.StatusForbidden, rec.Code, "the owner was downgraded to viewer after the token was created")
	assert.Equal(t, "insufficient_role", code(t, rec))

	rec = h.do(agentReq{path: "/api/v1/tables/t1"})
	assert.Equal(t, http.StatusOK, rec.Code, "reads still work for a viewer")
}

func TestAgentAuth_WorkspacePinning(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	for name, r := range map[string]agentReq{
		"header":        {path: "/api/v1/tables/t1", headers: map[string]string{"X-Workspace-Id": agentOther}},
		"legacy header": {path: "/api/v1/tables/t1", headers: map[string]string{"workspaceId": agentOther}},
		"path":          {path: "/api/v1/workspaces/" + agentOther + "/tables"},
		"query":         {path: "/api/v1/tables/t1?workspaceId=" + agentOther},
	} {
		rec := h.do(r)
		assert.Equal(t, http.StatusForbidden, rec.Code, name)
		assert.Equal(t, "agent_workspace_mismatch", code(t, rec), name)
	}
	assert.Equal(t, http.StatusOK, h.do(agentReq{path: "/api/v1/workspaces/" + agentWS + "/tables"}).Code)
	assert.Equal(t, http.StatusOK, h.do(agentReq{path: "/api/v1/tables/t1", headers: map[string]string{"X-Workspace-Id": agentWS}}).Code)
}

func TestAgentAuth_PlainHTTPRule(t *testing.T) {
	insecure := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Contains(t, rec.Body.String(), "AGENT_PERSONAL_TOKENS_ALLOW_HTTP")
		assert.Equal(t, "AGENT_TOKEN_INSECURE_TRANSPORT", code(t, rec))
	}

	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	assert.Equal(t, http.StatusOK, h.do(agentReq{path: "/api/v1/tables/t1", remote: "127.0.0.1:1"}).Code, "IPv4 loopback")
	assert.Equal(t, http.StatusOK, h.do(agentReq{path: "/api/v1/tables/t1", remote: "[::1]:1"}).Code, "IPv6 loopback")
	insecure(t, h.do(agentReq{path: "/api/v1/tables/t1", remote: "192.168.1.20:1"}))
	assert.Zero(t, h.agent.authCalls-2, "the insecure request is refused before any lookup")
	assert.Equal(t, http.StatusOK, h.do(agentReq{path: "/api/v1/tables/t1", remote: "192.168.1.20:1", tls: true}).Code, "TLS to the backend")

	// Untrusted peers cannot claim HTTPS or loopback through forwarded headers.
	insecure(t, h.do(agentReq{path: "/api/v1/tables/t1", remote: "203.0.113.9:1", headers: map[string]string{"X-Forwarded-Proto": "https"}}))
	insecure(t, h.do(agentReq{path: "/api/v1/tables/t1", remote: "203.0.113.9:1", headers: map[string]string{"X-Forwarded-For": "127.0.0.1"}}))

	// Hosted mode with TRUSTED_PROXIES unset: Gin trusts everyone for ClientIP, this check does not.
	hosted := newAgentHarness(t, edition.Defaults(edition.Hosted))
	insecure(t, hosted.do(agentReq{path: "/api/v1/tables/t1", remote: "203.0.113.9:1", headers: map[string]string{"X-Forwarded-Proto": "https", "X-Forwarded-For": "127.0.0.1"}}))

	// A trusted proxy's X-Forwarded-Proto is believed.
	proxied := newAgentHarness(t, edition.Defaults(edition.OSS), func(c *entities.Config) { c.TrustedProxies = []string{"10.0.0.0/8"} })
	require.NoError(t, proxied.engine.SetTrustedProxies([]string{"10.0.0.0/8"}))
	assert.Equal(t, http.StatusOK, proxied.do(agentReq{path: "/api/v1/tables/t1", remote: "10.1.2.3:1", headers: map[string]string{"X-Forwarded-Proto": "https", "X-Forwarded-For": "198.51.100.7"}}).Code)
	assert.Equal(t, "198.51.100.7", proxied.agent.usedIPs[len(proxied.agent.usedIPs)-1], "the forwarded client IP is recorded")
	insecure(t, proxied.do(agentReq{path: "/api/v1/tables/t1", remote: "10.1.2.3:1", headers: map[string]string{"X-Forwarded-Proto": "http", "X-Forwarded-For": "198.51.100.7"}}))
	insecure(t, proxied.do(agentReq{path: "/api/v1/tables/t1", remote: "10.1.2.3:1", headers: map[string]string{"X-Forwarded-For": "198.51.100.7"}}))

	// The operator opt-in accepts plain HTTP from anywhere.
	optIn := newAgentHarness(t, edition.Defaults(edition.OSS), func(c *entities.Config) { c.AgentPersonalTokensAllowHTTP = true })
	assert.Equal(t, http.StatusOK, optIn.do(agentReq{path: "/api/v1/tables/t1", remote: "192.168.1.20:1"}).Code)
}

func TestAgentAuth_RateLimitAndRunBrake(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	h.agent.rateErr = &services.AgentLimitError{RetryAfterSeconds: 17}
	rec := h.do(agentReq{path: "/api/v1/tables/t1"})
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "17", rec.Header().Get("Retry-After"))

	h = newAgentHarness(t, edition.Defaults(edition.OSS))
	h.do(agentReq{method: http.MethodPatch, path: "/api/v1/tables/t1/cells/bulk"})
	assert.Equal(t, []bool{true}, h.agent.lastWrites, "a write is flagged so it counts double")

	assert.Equal(t, http.StatusOK, h.do(agentReq{method: http.MethodPost, path: "/api/v1/tables/t1/run"}).Code)
	assert.Equal(t, 1, h.agent.runCalls, "only the run route uses the run brake")
	h.agent.runErr = &services.AgentLimitError{RetryAfterSeconds: 600, Run: true}
	rec = h.do(agentReq{method: http.MethodPost, path: "/api/v1/tables/t1/run"})
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "agent_run_limit", code(t, rec))
	assert.Equal(t, "600", rec.Header().Get("Retry-After"))
}

func TestAgentAuth_DoubleAuthMiddlewareCountsOnce(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	rec := h.do(agentReq{path: "/api/v1/agent-tokens/self"})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, h.agent.authCalls)
	assert.Equal(t, 1, h.agent.rateCalls)
}

func TestAgentAuth_NoAgentServiceRefuses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &entities.Config{AgentAccessEnabled: true, Features: edition.Defaults(edition.OSS)}
	base := logrus.New()
	base.SetOutput(io.Discard)
	auth := NewAuth(nil, nil, &clients.Logger{Logger: base}, cfg)
	r := gin.New()
	r.GET("/api/v1/tables/:tableId", auth.Handler(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tables/t1", nil)
	req.Header.Set("Authorization", "Bearer "+validAgentToken)
	req.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// fakeJWTShape returns a string shaped like a JWT (three dot-separated base64url parts) with
// no valid signature. It is assembled at run time so the secret scanner sees no JWT literal.
func fakeJWTShape() string {
	return strings.Join([]string{"eyJhbGciOiJSUzI1NiJ9", "eyJzdWIiOiJ1MSJ9", "c2ln"}, ".")
}

// Verdict 7 / M1: a reverse proxy on the same host that is not in TRUSTED_PROXIES makes every
// client a loopback peer. Loopback is local only when no forwarding header is present.
func TestAgentAuth_LoopbackWithForwardingHeadersIsNotLocal(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	assert.Equal(t, http.StatusOK, h.do(agentReq{path: "/api/v1/tables/t1", remote: "127.0.0.1:1"}).Code, "plain loopback")
	for _, hdr := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "Forwarded", "X-Real-IP"} {
		for _, remote := range []string{"127.0.0.1:1", "[::1]:1"} {
			rec := h.do(agentReq{path: "/api/v1/tables/t1", remote: remote, headers: map[string]string{hdr: "203.0.113.9"}})
			assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s from %s", hdr, remote)
			assert.Equal(t, "AGENT_TOKEN_INSECURE_TRANSPORT", code(t, rec), hdr)
		}
	}

	// A same-host proxy listed in TRUSTED_PROXIES that says https is believed; one that says
	// the client is loopback is not.
	proxied := newAgentHarness(t, edition.Defaults(edition.OSS), func(c *entities.Config) { c.TrustedProxies = []string{"127.0.0.1"} })
	require.NoError(t, proxied.engine.SetTrustedProxies([]string{"127.0.0.1"}))
	assert.Equal(t, http.StatusOK, proxied.do(agentReq{path: "/api/v1/tables/t1", remote: "127.0.0.1:1",
		headers: map[string]string{"X-Forwarded-Proto": "https", "X-Forwarded-For": "198.51.100.7"}}).Code)
	assert.Equal(t, http.StatusUnauthorized, proxied.do(agentReq{path: "/api/v1/tables/t1", remote: "127.0.0.1:1",
		headers: map[string]string{"X-Forwarded-For": "127.0.0.1"}}).Code)
}

// C2: a token's JSON body may not repeat a key; encoding/json would keep only the last one.
func TestAgentAuth_DuplicateJSONKeysRefused(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	for name, body := range map[string]string{
		"top level": `{"edits":[],"edits":[]}`,
		"nested":    `{"edits":[{"rowId":"r","columnId":"c","value":{"a":1,"a":2}}]}`,
		"deep":      `{"x":{"y":{"z":[{"k":1,"k":1}]}}}`,
	} {
		rec := h.do(agentReq{method: http.MethodPatch, path: "/api/v1/tables/t1/cells/bulk", body: body})
		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Equal(t, "duplicate_json_key", code(t, rec), name)
	}
	ok := h.do(agentReq{method: http.MethodPatch, path: "/api/v1/tables/t1/cells/bulk", body: `{"edits":[{"rowId":"r","columnId":"c","value":{"a":1,"A":2}}]}`})
	assert.Equal(t, http.StatusOK, ok.Code, "different keys, even by case only, are data")
}

// Verdict 8 / M8: a request with an invalid or unknown token consumes no budget.
func TestAgentAuth_InvalidTokenConsumesNothing(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	h.agent.authErr = services.ErrAgentTokenInvalid
	for i := 0; i < 5; i++ {
		assert.Equal(t, http.StatusUnauthorized, h.do(agentReq{method: http.MethodPost, path: "/api/v1/tables/t1/run"}).Code)
	}
	assert.Zero(t, h.agent.rateCalls, "no rate limit counter is touched")
	assert.Zero(t, h.agent.runCalls, "no run brake counter is touched")
	assert.Empty(t, h.agent.usedIPs, "no use is recorded")
}

// I2: the service charges auto-runs started by a token's cell writes to the run brake; the
// middleware hands it the brake for this token.
func TestAgentAuth_RunBrakeInContext(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	require.Equal(t, http.StatusOK, h.do(agentReq{method: http.MethodPatch, path: "/api/v1/tables/t1/cells/bulk"}).Code)
	brake, ok := h.seen["run_brake"].(services.AgentRunBrake)
	require.True(t, ok)
	require.NoError(t, brake(context.Background()))
	assert.Equal(t, 1, h.agent.runCalls)
	h.agent.runErr = &services.AgentLimitError{RetryAfterSeconds: 99, Run: true}
	assert.Error(t, brake(context.Background()))
}

// R4-m3: work that outlives the request (auto-triggered runs) gets the re-check for this
// token's principal.
func TestAgentAuth_ReauthorizeInContext(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	require.Equal(t, http.StatusOK, h.do(agentReq{method: http.MethodPatch, path: "/api/v1/tables/t1/cells/bulk"}).Code)
	re, ok := h.seen["reauthorize"].(services.AgentReauthorize)
	require.True(t, ok)
	require.NoError(t, re(context.Background()))
	require.Len(t, h.agent.reauthed, 1)
	assert.Equal(t, h.agent.principal, h.agent.reauthed[0])
	h.agent.reauthErr = services.ErrAgentTokenInvalid
	assert.ErrorIs(t, re(context.Background()), services.ErrAgentTokenInvalid)
}

func TestHandleError_RetryAfterFromDomainError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	HandleError(c, services.AgentRunLimitError(42))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "42", rec.Header().Get("Retry-After"))
	assert.Equal(t, "agent_run_limit", code(t, rec))
}

func TestHandleError_RetryAfterOnTableBusy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	HandleError(c, services.AgentTableBusyError())
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "2", rec.Header().Get("Retry-After"))
	assert.Equal(t, "agent_table_busy", code(t, rec))
}

// R5-1: a token, and a user across their tokens, may have only a few writes in flight in one
// process; the next gets 429 with Retry-After, for that caller only. Reads are not counted.
func TestAgentAuth_InflightWriteCaps(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS), func(c *entities.Config) {
		c.AgentMaxInflightWritesPerToken = 2
		c.AgentMaxInflightWritesPerUser = 3
	})
	h.hold, h.entered = make(chan struct{}), make(chan struct{})
	write := func() *httptest.ResponseRecorder {
		return h.do(agentReq{method: http.MethodPatch, path: "/api/v1/tables/t1/cells/bulk"})
	}
	done := make(chan int, 8)
	start := func() {
		go func() { done <- write().Code }()
		<-h.entered // admitted and now in flight
	}
	start()
	start()

	rec := write()
	assert.Equal(t, http.StatusTooManyRequests, rec.Code, "third write of one token")
	assert.Equal(t, "agent_too_many_inflight_writes", code(t, rec))
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Equal(t, http.StatusOK, h.do(agentReq{path: "/api/v1/tables/t1"}).Code, "reads are not capped")

	second := *h.agent.principal
	second.GrantID, second.TokenID = "grant-2", "token-2"
	h.agent.principal = &second
	start() // the user's third write, from another token
	assert.Equal(t, http.StatusTooManyRequests, write().Code, "the user's fourth write")

	other := second
	other.GrantID, other.TokenID, other.UserID = "grant-3", "token-3", "user-2"
	h.agent.principal = &other
	start() // another user is not affected

	close(h.hold)
	for i := 0; i < 4; i++ {
		assert.Equal(t, http.StatusOK, <-done)
	}
	h.hold = nil
	h.agent.principal = &second
	assert.Equal(t, http.StatusOK, write().Code, "slots are given back")
}

func TestAgentAuth_AttachesAgentPolicyToContext(t *testing.T) {
	h := newAgentHarness(t, edition.Defaults(edition.OSS))
	ceiling := 500
	h.agent.principal.DailyCreditCeiling = &ceiling
	h.agent.principal.AllowedEgressHosts = []string{"api.example.com"}
	h.agent.principal.Scopes = []models.AgentScope{models.AgentScopeTablesRead, models.AgentScopeColumnsHTTP}

	rec := h.do(agentReq{path: "/api/v1/tables/t1"})
	require.Equal(t, http.StatusOK, rec.Code)

	gotPolicy, hasPolicy := h.seen["agent_policy"].(models.AgentPolicy)
	assert.True(t, hasPolicy)
	require.NotNil(t, gotPolicy.DailyCreditCeiling)
	assert.Equal(t, 500, *gotPolicy.DailyCreditCeiling)
	assert.Equal(t, []string{"api.example.com"}, gotPolicy.AllowedEgressHosts)
	assert.True(t, gotPolicy.HasScope(models.AgentScopeColumnsHTTP))

	// Valid X-Agent-Intent is attached to context; >500 runes is rejected with 400.
	rec = h.do(agentReq{path: "/api/v1/tables/t1", headers: map[string]string{"X-Agent-Intent": "direct rest read"}})
	require.Equal(t, http.StatusOK, rec.Code)

	rec = h.do(agentReq{path: "/api/v1/tables/t1", headers: map[string]string{"X-Agent-Intent": strings.Repeat("é", 501)}})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "invalid_intent", code(t, rec))
}
