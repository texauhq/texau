package router

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/agenttest"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/fakeredis"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

const (
	patWorkspace = "5b0d7c1e-6a1f-4c0e-9d2a-1f2e3d4c5b6a"
	patOther     = "6c1e8d2f-7b2a-4d1f-8e3b-2a3f4e5d6c7b"
	patTable     = "7d2f9e3a-8c3b-4e2a-9f4c-3b4a5f6e7d8c"
	patOwner     = "8e3a0f4b-9d4c-4f3b-8a5d-4c5b6a7f8e9d"
)

// patTableService serves GetTableByID for the end-to-end tests and records the workspace it
// was asked for. Any other method panics through the nil embedded interface.
type patTableService struct {
	services.Service
	mu         sync.Mutex
	workspaces []string
}

func (s *patTableService) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaces = append(s.workspaces, workspaceID)
	secret := map[string]interface{}{"http_endpoint": map[string]interface{}{"headers": map[string]interface{}{"Authorization": "Bearer sk-live-plain"}}}
	raw, _ := json.Marshal(secret)
	return &models.TableInstance{
		ID: tableID, WorkspaceID: workspaceID, Name: "Leads",
		CreatedBy: &models.User{ID: "someone", Email: "someone-else@example.com"},
		Columns:   []models.TableColumn{{ID: "c1", ColumnName: "email", DisplayName: "Email", ColumnType: "processor", ProcessorConfig: raw}},
	}, nil
}

// GetTableByIDWithFlags is what the table read handler calls since #920.
func (s *patTableService) GetTableByIDWithFlags(ctx context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	return s.GetTableByID(ctx, tableID, workspaceID)
}

func (s *patTableService) GetWorkspaceTables(ctx context.Context, workspaceID string, _, _ int, _, _, _, _, _ string) (map[string]interface{}, error) {
	table, _ := s.GetTableByID(ctx, patTable, workspaceID)
	return map[string]interface{}{
		"data":       []*responses.TableResponse{responses.ToTableResponse(table, "")},
		"pagination": map[string]interface{}{"page": 1},
	}, nil
}

func (s *patTableService) AgentColumnInsights(_ context.Context, cols []models.TableColumn) map[string]responses.AgentColumnInfo {
	return services.ComputeAgentColumnInsights(cols, nil)
}

type patEnv struct {
	engine  *gin.Engine
	repo    *mocks.RepositoryManager
	store   *agenttest.MemStore
	redis   *fakeredis.Client
	svc     *patTableService
	logs    *bytes.Buffer
	mu      sync.Mutex
	role    models.WorkspaceRole // "" = not a member
	session string
}

func (e *patEnv) setRole(r models.WorkspaceRole) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.role = r
}

func (e *patEnv) member(ws, user string) *models.WorkspaceMember {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ws != patWorkspace || user != patOwner || e.role == "" {
		return nil
	}
	return &models.WorkspaceMember{ID: "m1", WorkspaceID: ws, UserID: user, Role: e.role}
}

// newPATEnv builds the real router (local edition) with the real auth middleware, the real
// agent access service on an in-memory store and Redis, and a recording logger.
func newPATEnv(t *testing.T, enabled bool, shared *patEnv) *patEnv {
	return newPATEnvWithBackendURL(t, enabled, shared, "http://localhost:8080")
}

func newPATEnvWithBackendURL(t *testing.T, enabled bool, shared *patEnv, backendURL string) *patEnv {
	t.Helper()
	return newPATEnvWithFeatures(t, enabled, shared, backendURL, edition.Defaults(edition.OSS))
}

func newPATEnvWithFeatures(t *testing.T, enabled bool, shared *patEnv, backendURL string, features edition.Features) *patEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	config := &entities.Config{
		AppEnv: "production", LogLevel: "debug", JWTSecret: adminRouteTestSecret,
		Features: features, AgentAccessEnabled: enabled, BackendURL: backendURL,
	}
	logs := &bytes.Buffer{}
	base := logrus.New()
	base.SetOutput(logs)
	base.SetLevel(logrus.DebugLevel)
	base.SetFormatter(&clients.OrderedJSONFormatter{})
	logger := &clients.Logger{Logger: base}

	env := shared
	if env == nil {
		env = &patEnv{store: agenttest.NewMemStore(), redis: fakeredis.New(), svc: &patTableService{}, role: models.WorkspaceRoleEditor}
		now := time.Now()
		owner := &models.User{ID: patOwner, Email: "owner@example.com", Role: "admin", EmailVerifiedAt: &now}
		repo := &mocks.RepositoryManager{}
		repo.On("GetUserByID", mock.Anything, patOwner).Return(owner, nil).Maybe()
		repo.On("GetWorkspaceMemberWithWorkspace", mock.Anything, mock.Anything, mock.Anything).Return(
			func(_ context.Context, ws, user string) (*models.WorkspaceMember, string, error) {
				return env.member(ws, user), "org-1", nil
			}).Maybe()
		repo.On("GetWorkspaceMember", mock.Anything, mock.Anything, mock.Anything).Return(
			func(_ context.Context, ws, user string) (*models.WorkspaceMember, error) {
				return env.member(ws, user), nil
			}).Maybe()
		repo.On("GetWorkspaceFields", mock.Anything, patWorkspace, "id", "orgId", "isReadOnly").
			Return(&models.Workspace{ID: patWorkspace, OrgID: "org-1"}, nil).Maybe()
		repo.On("GetTableByID", mock.Anything, mock.Anything, mock.Anything).
			Return(&models.TableInstance{ID: "tbl-1", WorkspaceID: patWorkspace}, nil).Maybe()
		repo.On("CreateAuditLog", mock.Anything, mock.Anything).Return(nil).Maybe()
		repo.On("GetWorkspaceEntitlement", mock.Anything, patWorkspace).Return(&models.WorkspaceEntitlement{}, nil).Maybe()
		env.repo = repo
		env.session = tokenFor(t, patOwner)
	}
	env.logs = logs

	agentSvc := services.NewAgentAccessService(config, env.store, env.repo, env.redis, logger)
	authSvc := services.NewService(config, env.repo, logger, nil,
		nil, nil, nil, nil, nil, emptyRevocationRedis{}, nil, nil, nil)
	sseManager := sse.NewSSEManager(logger)
	handler := handlers.NewHandler(env.repo, env.svc, nil, nil, nil, logger, config, nil, nil, nil, sseManager)
	env.engine = SetupRouter(
		config, handler,
		middleware.NewRecovery(logger), middleware.NewRequestID(), middleware.NewTracing(nil, logger),
		middleware.NewLogging(logger), middleware.NewCORS(config), middleware.NewCacheControl(),
		middleware.NewAuthWithAgentAccess(authSvc, env.repo, logger, config, agentSvc),
		middleware.NewAPIGateway(config, logger),
		middleware.NewWorkspaceMember(env.repo, logger), middleware.NewWorkspaceReadOnly(env.repo, logger),
		middleware.NewWorkspaceEntitlement(env.repo, logger, nil), middleware.NewBackpressure(config, logger),
		sse.NewHandler(sseManager, logger, nil), notifsse.NewHandler(notifsse.NewManager(logger), logger),
		handlers.NewAgentTokenHandler(agentSvc, logger),
		nil, logger,
	)
	return env
}

func (e *patEnv) call(method, path, bearer, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.RemoteAddr = "127.0.0.1:41000"
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func (e *patEnv) createToken(t *testing.T, scopes ...string) responses.CreatedAgentTokenResponse {
	t.Helper()
	body, _ := json.Marshal(requests.CreateAgentTokenRequest{Name: "my laptop", WorkspaceID: patWorkspace, Scopes: scopes})
	rec := e.call(http.MethodPost, "/api/v1/agent-tokens", e.session, string(body))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var out struct {
		Data responses.CreatedAgentTokenResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out.Data
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body responses.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body.Code
}

func TestPAT_EndToEnd(t *testing.T) {
	env := newPATEnv(t, true, nil)
	created := env.createToken(t, "tables:read", "tables:write")
	require.True(t, services.IsPersonalTokenFormat(created.Token))
	tableURL := "/api/v1/tables/" + patTable

	rec := env.call(http.MethodGet, tableURL, created.Token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []string{patWorkspace}, env.svc.workspaces, "the handler looked the table up in the grant's workspace")
	assert.NotContains(t, rec.Body.String(), "sk-live-plain", "column configs are not shown to a token")
	assert.NotContains(t, rec.Body.String(), "someone-else@example.com", "other members' emails are not shown to a token")
	assert.Contains(t, rec.Body.String(), `"displayName":"Email"`)
	assert.Contains(t, rec.Body.String(), `"agentRunnable":false`)
	assert.Contains(t, rec.Body.String(), `"agentBlockedReason":"http_endpoint"`)

	// The same table for the owner's session still carries the full response.
	rec = env.call(http.MethodGet, tableURL, env.session, "", "X-Workspace-Id", patWorkspace)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "someone-else@example.com")

	rec = env.call(http.MethodGet, "/api/v1/agent-tokens/self", created.Token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), patWorkspace)
	assert.Equal(t, http.StatusForbidden, env.call(http.MethodGet, "/api/v1/agent-tokens/self", env.session, "").Code)

	// The plaintext is in the create response only.
	rec = env.call(http.MethodGet, "/api/v1/agent-tokens", env.session, "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), created.Token[12:])
	assert.Contains(t, rec.Body.String(), created.TokenPrefix)
	assert.Contains(t, rec.Body.String(), `"lastUsedIp":"127.0.0.1"`)

	// Neither the token nor its hash ever reaches the logs.
	logs := env.logs.String()
	require.NotEmpty(t, logs)
	assert.Contains(t, logs, created.ID, "the grant id is logged")
	assert.NotContains(t, logs, created.Token[4:])
	assert.NotContains(t, logs, services.HashAgentToken(created.Token))
	assert.NotContains(t, logs, "Bearer ")
}

func TestPAT_TokenRoutesRefuseTokens(t *testing.T) {
	env := newPATEnv(t, true, nil)
	created := env.createToken(t, "tables:read", "tables:build")
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/agent-tokens", `{"name":"x","workspaceId":"` + patWorkspace + `","scopes":["tables:read"]}`},
		{http.MethodGet, "/api/v1/agent-tokens", ""},
		{http.MethodDelete, "/api/v1/agent-tokens/" + created.ID, ""},
	} {
		rec := env.call(c.method, c.path, created.Token, c.body)
		assert.Equal(t, http.StatusForbidden, rec.Code, c.method+" "+c.path)
		assert.Equal(t, "agent_route_not_allowed", errCode(t, rec))
	}
	assert.Len(t, env.store.Grants, 1, "no token was minted with a token")
	assert.Nil(t, env.store.Grants[created.ID].RevokedAt)
}

func TestPAT_UniformUnauthorized(t *testing.T) {
	env := newPATEnv(t, true, nil)
	tableURL := "/api/v1/tables/" + patTable
	bodies := map[string]string{}

	bodies["unknown"] = env.call(http.MethodGet, tableURL, "txp_"+strings.Repeat("Z", 43), "").Body.String()

	expired := env.createToken(t, "tables:read")
	env.store.Tokens[expired.ID].ExpiresAt = time.Now().Add(-time.Minute)
	rec := env.call(http.MethodGet, tableURL, expired.Token, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	bodies["expired"] = rec.Body.String()

	revoked := env.createToken(t, "tables:read")
	require.Equal(t, http.StatusOK, env.call(http.MethodDelete, "/api/v1/agent-tokens/"+revoked.ID, env.session, "").Code)
	bodies["revoked"] = env.call(http.MethodGet, tableURL, revoked.Token, "").Body.String()

	live := env.createToken(t, "tables:read")
	off := newPATEnv(t, false, env)
	rec = off.call(http.MethodGet, tableURL, live.Token, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	bodies["flag off"] = rec.Body.String()
	assert.Equal(t, http.StatusNotFound, off.call(http.MethodGet, "/api/v1/agent-tokens", env.session, "").Code, "token routes 404 with the flag off")

	for name, body := range bodies {
		assert.JSONEq(t, bodies["unknown"], body, name)
	}
}

func TestPAT_RevokeIsImmediateDespiteCache(t *testing.T) {
	env := newPATEnv(t, true, nil)
	created := env.createToken(t, "tables:read")
	tableURL := "/api/v1/tables/" + patTable
	require.Equal(t, http.StatusOK, env.call(http.MethodGet, tableURL, created.Token, "").Code)
	require.NotEmpty(t, env.redis.Keys("backend:agenttoken:"+services.HashAgentToken(created.Token)), "the lookup is cached")

	require.Equal(t, http.StatusOK, env.call(http.MethodDelete, "/api/v1/agent-tokens/"+created.ID, env.session, "").Code)
	assert.Equal(t, http.StatusUnauthorized, env.call(http.MethodGet, tableURL, created.Token, "").Code)
}

func TestPAT_MembershipAndRoleAreRecheckedPerCall(t *testing.T) {
	env := newPATEnv(t, true, nil)
	created := env.createToken(t, "tables:read", "tables:write")
	tableURL := "/api/v1/tables/" + patTable
	require.Equal(t, http.StatusOK, env.call(http.MethodGet, tableURL, created.Token, "").Code)

	env.setRole(models.WorkspaceRoleViewer)
	rec := env.call(http.MethodPatch, tableURL+"/cells/bulk", created.Token, `{"edits":[]}`)
	assert.Equal(t, http.StatusForbidden, rec.Code, "a viewer's token cannot write")
	assert.Equal(t, http.StatusOK, env.call(http.MethodGet, tableURL, created.Token, "").Code, "reads still work")

	env.setRole("")
	assert.Equal(t, http.StatusUnauthorized, env.call(http.MethodGet, tableURL, created.Token, "").Code, "removed from the workspace")
}

func TestPAT_WorkspaceComesFromGrant(t *testing.T) {
	env := newPATEnv(t, true, nil)
	created := env.createToken(t, "tables:read")
	rec := env.call(http.MethodGet, "/api/v1/tables/"+patTable, created.Token, "", "X-Workspace-Id", patOther)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "agent_workspace_mismatch", errCode(t, rec))

	rec = env.call(http.MethodGet, "/api/v1/workspaces/"+patOther+"/tables", created.Token, "")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Empty(t, env.svc.workspaces, "no handler ran for another workspace")
}

func TestPAT_RouteOutsideAllowList(t *testing.T) {
	env := newPATEnv(t, true, nil)
	created := env.createToken(t, "tables:read", "tables:write", "rows:write", "runs:execute", "tables:build")
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/users/me"},
		{http.MethodGet, "/api/v1/workspaces"},
		{http.MethodPost, "/api/v1/tables/" + patTable + "/export"},
		{http.MethodGet, "/api/v1/workspaces/" + patWorkspace + "/integrations/connections"},
		{http.MethodPost, "/api/v1/workspaces/" + patWorkspace + "/schedules"},
		{http.MethodGet, "/api/v1/tables/" + patTable + "/subscribe"},
	} {
		rec := env.call(c.method, c.path, created.Token, "{}")
		assert.Equal(t, http.StatusForbidden, rec.Code, c.method+" "+c.path)
		assert.Equal(t, "agent_route_not_allowed", errCode(t, rec), c.method+" "+c.path)
	}
}

// acceptAllAgent authenticates every txp_ token as an owner holding every scope, so the sweep
// below sees only the allow-list decide.
type acceptAllAgent struct{ services.AgentAccessService }

func (acceptAllAgent) Authenticate(context.Context, string) (*services.AgentPrincipal, error) {
	return &services.AgentPrincipal{
		GrantID: "g", TokenID: "t", UserID: "u", WorkspaceID: zeroUUID, Role: models.WorkspaceRoleOwner,
		Scopes: models.AgentScopes(), User: &models.User{ID: "u"},
	}, nil
}
func (acceptAllAgent) CheckRateLimit(context.Context, *services.AgentPrincipal, bool) error {
	return nil
}
func (acceptAllAgent) CheckRunBrake(context.Context, *services.AgentPrincipal) error { return nil }
func (acceptAllAgent) RecordUse(context.Context, *services.AgentPrincipal, string)   {}

// sweepEngines is inventoryEngines with a token service that accepts every token.
func sweepEngines(t *testing.T) map[string]*gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}
	engines := map[string]*gin.Engine{}
	for name, ed := range map[string]edition.Edition{"hosted": edition.Hosted, "oss": edition.OSS} {
		features := edition.Defaults(ed)
		features.BillingEnabled = true
		features.CopilotEnabled = true
		config := &entities.Config{AppEnv: "local", RedisHost: "localhost", RedisPort: "6379", EnableAsynqmon: true, AgentAccessEnabled: true, Features: features}
		sseManager := sse.NewSSEManager(logger)
		engines[name] = SetupRouter(
			config, handlers.NewHandler(nil, nil, nil, nil, nil, logger, config, nil, nil, nil, sseManager),
			middleware.NewRecovery(logger), middleware.NewRequestID(), middleware.NewTracing(nil, logger),
			middleware.NewLogging(logger), middleware.NewCORS(config), middleware.NewCacheControl(),
			middleware.NewAuthWithAgentAccess(nil, nil, logger, config, acceptAllAgent{}),
			middleware.NewAPIGateway(config, logger), middleware.NewWorkspaceMember(nil, logger),
			middleware.NewWorkspaceReadOnly(nil, logger), middleware.NewWorkspaceEntitlement(nil, logger, nil),
			middleware.NewBackpressure(config, logger), sse.NewHandler(sseManager, logger, nil),
			notifsse.NewHandler(notifsse.NewManager(logger), logger),
			handlers.NewAgentTokenHandler(nil, logger), nil, logger,
		)
	}
	return engines
}

// Every registered route is either on the allow-list or refused to a personal access token,
// so a route added later is closed to tokens until someone lists it on purpose.
func TestPAT_EveryRouteIsDeniedUnlessAllowListed(t *testing.T) {
	classes := map[string]string{}
	for _, e := range goldenEntries(t) {
		classes[e.Method+" "+e.Path] = e.Class
	}
	allowed := middleware.AgentAllowedRoutes()
	token := "txp_" + strings.Repeat("A", 43)
	checked, passed, publicChecked := 0, 0, 0
	for name, engine := range sweepEngines(t) {
		for _, r := range engine.Routes() {
			key := r.Method + " " + r.Path
			class, ok := classes[key]
			require.True(t, ok, "route %s is missing from routes.golden", key)
			if class == "public" || class == "internal" {
				// Verdict 2: such a route must ignore the Authorization header (answer a token
				// exactly as it answers no header) or refuse the token; it may never treat a
				// token as a signed-in user. An allow-listed route is never in these classes.
				_, listed := allowed[key]
				assert.False(t, listed, "%s is allow-listed but classed %s", key, class)
				publicChecked++
				path := fillParams(r.Path)
				withToken := performFrom(engine, r.Method, path, token)
				without := performFrom(engine, r.Method, path, "")
				refused := withToken.Code == http.StatusUnauthorized || withToken.Code == http.StatusForbidden
				assert.True(t, refused || withToken.Code == without.Code,
					"%s/%s (%s) answers a token with %d but no header with %d", name, key, class, withToken.Code, without.Code)
				continue
			}
			checked++
			rec := performFrom(engine, r.Method, fillParams(r.Path), token)
			var body responses.ErrorResponse
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if _, ok := allowed[key]; ok {
				passed++
				assert.NotEqual(t, "agent_route_not_allowed", body.Code, "%s/%s is allow-listed but was refused", name, key)
				continue
			}
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s/%s must refuse a token: %s", name, key, rec.Body.String())
			assert.Equal(t, "agent_route_not_allowed", body.Code, "%s/%s", name, key)
		}
	}
	assert.Greater(t, checked, 150)
	assert.Greater(t, publicChecked, 0)
	assert.Equal(t, 2*len(allowed), passed, "every allow-listed route exists in both editions")
}

// The allow-list names only routes that exist, so a renamed route cannot leave a stale entry.
func TestPAT_AllowListNamesRealRoutes(t *testing.T) {
	registered := map[string]bool{}
	for _, engine := range sweepEngines(t) {
		for _, r := range engine.Routes() {
			registered[r.Method+" "+r.Path] = true
		}
	}
	for key := range middleware.AgentAllowedRoutes() {
		assert.True(t, registered[key], "allow-list entry %q matches no route", key)
	}
}

func performFrom(engine *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "127.0.0.1:41000"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestPAT_WorkspaceTablesAreProjected(t *testing.T) {
	env := newPATEnv(t, true, nil)
	created := env.createToken(t, "tables:read")
	rec := env.call(http.MethodGet, "/api/v1/workspaces/"+patWorkspace+"/tables", created.Token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"displayName":"Email"`)
	assert.Contains(t, rec.Body.String(), `"pagination"`)
	assert.NotContains(t, rec.Body.String(), "sk-live-plain")
	assert.NotContains(t, rec.Body.String(), "someone-else@example.com")
}
