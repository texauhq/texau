package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/agenttest"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/fakeredis"
)

// ---- fakes ----

// agentRepo implements only the RepositoryManager methods the agent service uses; any other
// call panics through the nil embedded interface.
type agentRepo struct {
	data.RepositoryManager
	mu       sync.Mutex
	users    map[string]*models.User
	members  map[string]models.WorkspaceRole // workspaceID|userID -> role
	readOnly map[string]bool
	audits   []models.AuditLog
	dbDown   bool
}

func newAgentRepo() *agentRepo {
	return &agentRepo{users: map[string]*models.User{}, members: map[string]models.WorkspaceRole{}, readOnly: map[string]bool{}}
}

func (r *agentRepo) GetUserByID(_ context.Context, id string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dbDown {
		return nil, errors.New("db down")
	}
	return r.users[id], nil
}

func (r *agentRepo) GetWorkspaceMemberWithWorkspace(_ context.Context, ws, user string) (*models.WorkspaceMember, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dbDown {
		return nil, "", errors.New("db down")
	}
	role, ok := r.members[ws+"|"+user]
	if !ok {
		return nil, "", nil
	}
	return &models.WorkspaceMember{ID: "m-" + user, WorkspaceID: ws, UserID: user, Role: role}, "org-1", nil
}

func (r *agentRepo) GetWorkspaceFields(_ context.Context, ws string, _ ...string) (*models.Workspace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return &models.Workspace{ID: ws, OrgID: "org-1", IsReadOnly: r.readOnly[ws]}, nil
}

func (r *agentRepo) CreateAuditLog(_ context.Context, l models.AuditLog) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audits = append(r.audits, l)
	return nil
}

func (r *agentRepo) setRole(ws, user string, role models.WorkspaceRole) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if role == "" {
		delete(r.members, ws+"|"+user)
		return
	}
	r.members[ws+"|"+user] = role
}

type agentFixture struct {
	svc    *agentAccessService
	store  *agenttest.MemStore
	repo   *agentRepo
	redis  *fakeredis.Client
	config *entities.Config
	clock  *time.Time
}

const (
	testWS    = "11111111-1111-4111-8111-111111111111"
	testOther = "22222222-2222-4222-8222-222222222222"
	testUser  = "33333333-3333-4333-8333-333333333333"
	testAdmin = "44444444-4444-4444-8444-444444444444"
)

func newAgentFixture(t *testing.T) *agentFixture {
	t.Helper()
	base := logrus.New()
	base.SetOutput(io.Discard)
	cfg := &entities.Config{AgentAccessEnabled: true, BackendURL: "https://api.example.com/"}
	repo := newAgentRepo()
	repo.users[testUser] = &models.User{ID: testUser, Email: "owner@example.com"}
	repo.users[testAdmin] = &models.User{ID: testAdmin, Email: "admin@example.com"}
	repo.setRole(testWS, testUser, models.WorkspaceRoleEditor)
	repo.setRole(testWS, testAdmin, models.WorkspaceRoleAdmin)
	store := agenttest.NewMemStore()
	rc := fakeredis.New()
	clock := time.Date(2026, 12, 12, 10, 0, 30, 0, time.UTC)
	f := &agentFixture{store: store, repo: repo, redis: rc, config: cfg, clock: &clock}
	f.svc = NewAgentAccessService(cfg, store, repo, rc, &clients.Logger{Logger: base}).(*agentAccessService)
	f.svc.now = func() time.Time { return *f.clock }
	return f
}

func toJSON(t *testing.T, v interface{}) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func (f *agentFixture) create(t *testing.T, user string, scopes ...string) (token, id string) {
	t.Helper()
	res, err := f.svc.CreatePersonalToken(context.Background(), user, &requests.CreateAgentTokenRequest{
		Name: "laptop", WorkspaceID: testWS, Scopes: scopes,
	})
	require.NoError(t, err)
	return res.Token, res.ID
}

func agentDomainErr(t *testing.T, err error) (int, string) {
	t.Helper()
	de, ok := backendErrors.IsDomainError(err)
	require.True(t, ok, "want a domain error, got %v", err)
	return de.StatusCode, string(de.Code)
}

// ---- token format ----

func TestGeneratePersonalToken_FormatAndHash(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		plain, hash, prefix, err := GeneratePersonalToken()
		require.NoError(t, err)
		assert.True(t, IsPersonalTokenFormat(plain))
		assert.True(t, strings.HasPrefix(plain, "txp_"))
		assert.Len(t, plain, 47)
		assert.Equal(t, HashAgentToken(plain), hash)
		assert.Len(t, hash, 64)
		assert.NotContains(t, hash, plain[4:])
		assert.Equal(t, plain[:12], prefix)
		assert.False(t, seen[plain])
		seen[plain] = true
	}
	for _, bad := range []string{"", "txp_", "txp_short", "eyJhbGciOiJIUzI1NiJ9.e30.x", "txp_" + strings.Repeat("a", 42) + "!", "TXP_" + strings.Repeat("a", 43)} {
		assert.False(t, IsPersonalTokenFormat(bad), bad)
	}
}

// ---- create ----

func TestCreatePersonalToken_HappyPath(t *testing.T) {
	f := newAgentFixture(t)
	res, err := f.svc.CreatePersonalToken(context.Background(), testUser, &requests.CreateAgentTokenRequest{
		Name: "  my agent  ", WorkspaceID: testWS, Scopes: []string{"rows:write", "tables:read", "tables:read"},
	})
	require.NoError(t, err)
	assert.True(t, IsPersonalTokenFormat(res.Token))
	assert.Equal(t, "my agent", res.Name)
	assert.Equal(t, []string{"tables:read", "rows:write"}, res.Scopes, "deduplicated, canonical order")
	assert.Equal(t, res.Token[:12], res.TokenPrefix)
	assert.Equal(t, "active", res.Status)
	assert.Equal(t, f.clock.Add(30*24*time.Hour), res.ExpiresAt, "30 days by default")

	stored := f.store.Tokens[res.ID]
	require.NotNil(t, stored)
	assert.Equal(t, HashAgentToken(res.Token), stored.TokenHash, "stored as SHA-256 only")
	assert.NotEqual(t, res.Token, stored.TokenHash)
	assert.Equal(t, "https://api.example.com/api/v1", *stored.Resource)

	require.Len(t, f.repo.audits, 1)
	assert.Equal(t, models.EventTypeAgentGrantCreated, f.repo.audits[0].EventType)
	assert.Equal(t, models.AuditSourceAgent, *f.repo.audits[0].Source)
	assert.NotContains(t, strings.ToLower(toJSON(t, f.repo.audits[0])), strings.ToLower(res.Token[4:]))
}

func TestCreatePersonalToken_Validation(t *testing.T) {
	f := newAgentFixture(t)
	for name, req := range map[string]requests.CreateAgentTokenRequest{
		"empty name":      {Name: "   ", WorkspaceID: testWS, Scopes: []string{"tables:read"}},
		"long name":       {Name: strings.Repeat("x", 81), WorkspaceID: testWS, Scopes: []string{"tables:read"}},
		"bad workspace":   {Name: "a", WorkspaceID: "nope", Scopes: []string{"tables:read"}},
		"no scopes":       {Name: "a", WorkspaceID: testWS},
		"unknown scope":   {Name: "a", WorkspaceID: testWS, Scopes: []string{"billing:write"}},
		"zero days":       {Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read"}, ExpiresInDays: intPtr(0)},
		"too many days":   {Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read"}, ExpiresInDays: intPtr(91)},
		"negative days":   {Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read"}, ExpiresInDays: intPtr(-1)},
		"schedules scope": {Name: "a", WorkspaceID: testWS, Scopes: []string{"schedules:write"}},
	} {
		req := req
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.CreatePersonalToken(context.Background(), testUser, &req)
			status, _ := agentDomainErr(t, err)
			assert.Equal(t, http.StatusBadRequest, status)
		})
	}
	// Bounds that are allowed.
	for _, days := range []int{1, 90} {
		res, err := f.svc.CreatePersonalToken(context.Background(), testUser, &requests.CreateAgentTokenRequest{
			Name: strings.Repeat("x", 80), WorkspaceID: testWS, Scopes: []string{"tables:read"}, ExpiresInDays: intPtr(days),
		})
		require.NoError(t, err)
		assert.Equal(t, f.clock.Add(time.Duration(days)*24*time.Hour), res.ExpiresAt)
	}
}

func TestCreatePersonalToken_MembershipAndRole(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()

	_, err := f.svc.CreatePersonalToken(ctx, testUser, &requests.CreateAgentTokenRequest{Name: "a", WorkspaceID: testOther, Scopes: []string{"tables:read"}})
	status, _ := agentDomainErr(t, err)
	assert.Equal(t, http.StatusForbidden, status, "a non-member cannot create a token for the workspace")

	f.repo.setRole(testWS, testUser, models.WorkspaceRoleViewer)
	for _, scope := range []string{"tables:write", "rows:write", "runs:execute", "tables:build"} {
		_, err = f.svc.CreatePersonalToken(ctx, testUser, &requests.CreateAgentTokenRequest{Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read", scope}})
		status, code := agentDomainErr(t, err)
		assert.Equal(t, http.StatusForbidden, status, scope)
		assert.Equal(t, "insufficient_role", code)
	}
	_, err = f.svc.CreatePersonalToken(ctx, testUser, &requests.CreateAgentTokenRequest{Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read"}})
	assert.NoError(t, err, "a viewer may create a read-only token")

	f.repo.readOnly[testWS] = true
	_, err = f.svc.CreatePersonalToken(ctx, testUser, &requests.CreateAgentTokenRequest{Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read"}})
	_, code := agentDomainErr(t, err)
	assert.Equal(t, "WORKSPACE_READ_ONLY", code)
}

func TestCreatePersonalToken_LiveLimit(t *testing.T) {
	f := newAgentFixture(t)
	var firstID string
	for i := 0; i < AgentTokenMaxLivePerUser; i++ {
		_, id := f.create(t, testUser, "tables:read")
		if firstID == "" {
			firstID = id
		}
	}
	_, err := f.svc.CreatePersonalToken(context.Background(), testUser, &requests.CreateAgentTokenRequest{Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read"}})
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "agent_token_limit", code)

	require.NoError(t, f.svc.RevokePersonalToken(context.Background(), testUser, firstID))
	f.create(t, testUser, "tables:read")
}

func TestCreatePersonalToken_FlagOff(t *testing.T) {
	f := newAgentFixture(t)
	f.config.AgentAccessEnabled = false
	_, err := f.svc.CreatePersonalToken(context.Background(), testUser, &requests.CreateAgentTokenRequest{Name: "a", WorkspaceID: testWS, Scopes: []string{"tables:read"}})
	status, _ := agentDomainErr(t, err)
	assert.Equal(t, http.StatusNotFound, status)
}

// ---- list and revoke ----

func TestListPersonalTokens_NoSecretsAndAdminScope(t *testing.T) {
	f := newAgentFixture(t)
	token, _ := f.create(t, testUser, "tables:read")
	f.create(t, testAdmin, "tables:read")
	ctx := context.Background()

	own, err := f.svc.ListPersonalTokens(ctx, testUser, "")
	require.NoError(t, err)
	require.Len(t, own, 1)
	body := toJSON(t, own)
	assert.NotContains(t, body, token[12:], "list never carries the secret part")
	assert.NotContains(t, body, HashAgentToken(token))

	_, err = f.svc.ListPersonalTokens(ctx, testUser, testWS)
	status, _ := agentDomainErr(t, err)
	assert.Equal(t, http.StatusForbidden, status, "an editor cannot list the whole workspace")

	all, err := f.svc.ListPersonalTokens(ctx, testAdmin, testWS)
	require.NoError(t, err)
	assert.Len(t, all, 2)
}

func TestRevokePersonalToken_Permissions(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	stranger := uuid.NewString()
	f.repo.users[stranger] = &models.User{ID: stranger}
	f.repo.setRole(testWS, stranger, models.WorkspaceRoleEditor)

	_, id := f.create(t, testUser, "tables:read")
	err := f.svc.RevokePersonalToken(ctx, stranger, id)
	status, _ := agentDomainErr(t, err)
	assert.Equal(t, http.StatusNotFound, status, "another editor cannot revoke it")

	err = f.svc.RevokePersonalToken(ctx, testUser, uuid.NewString())
	status, _ = agentDomainErr(t, err)
	assert.Equal(t, http.StatusNotFound, status)

	require.NoError(t, f.svc.RevokePersonalToken(ctx, testAdmin, id), "a workspace admin can revoke it")
	assert.Equal(t, "admin_revoked", *f.store.Grants[id].RevokeReason)
	require.NoError(t, f.svc.RevokePersonalToken(ctx, testUser, id), "revoking twice is harmless")

	var revoked int
	for _, a := range f.repo.audits {
		if a.EventType == models.EventTypeAgentGrantRevoked {
			revoked++
			assert.Equal(t, testAdmin, a.Details.(map[string]interface{})["revokedBy"])
		}
	}
	assert.Equal(t, 1, revoked)
}

// ---- authenticate ----

func TestAuthenticate_ValidToken(t *testing.T) {
	f := newAgentFixture(t)
	token, id := f.create(t, testUser, "tables:read", "rows:write")
	p, err := f.svc.Authenticate(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, id, p.GrantID)
	assert.Equal(t, testWS, p.WorkspaceID)
	assert.Equal(t, testUser, p.UserID)
	assert.Equal(t, "org-1", p.OrganizationID)
	assert.Equal(t, models.WorkspaceRoleEditor, p.Role)
	assert.True(t, p.HasScope(models.AgentScopeRowsWrite))
	assert.False(t, p.HasScope(models.AgentScopeRunsExecute))

	key := agentTokenCacheKey(HashAgentToken(token))
	assert.True(t, f.redis.Has(key))
	assert.Equal(t, 30*time.Second, f.redis.TTL(key))
	cached, _ := f.redis.Get(context.Background(), key)
	assert.NotContains(t, cached, token[4:], "the cache holds no secret")

	_, err = f.svc.Authenticate(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, 1, f.store.Lookups, "the second call is served from the cache")
}

func TestAuthenticate_Refusals(t *testing.T) {
	ctx := context.Background()
	cases := map[string]func(f *agentFixture, token, id string){
		"unknown": func(f *agentFixture, token, id string) { f.store.Tokens[id].TokenHash = "x" },
		"expired": func(f *agentFixture, token, id string) { *f.clock = f.clock.Add(31 * 24 * time.Hour) },
		"revoked": func(f *agentFixture, token, id string) {
			require.NoError(t, f.svc.RevokePersonalToken(ctx, testUser, id))
		},
		"flag off":      func(f *agentFixture, token, id string) { f.config.AgentAccessEnabled = false },
		"other install": func(f *agentFixture, token, id string) { f.config.BackendURL = "https://other.example.com" },
		"user deleted": func(f *agentFixture, token, id string) {
			now := time.Now()
			f.repo.users[testUser].DeletedAt = &now
		},
		"user suspended": func(f *agentFixture, token, id string) { f.repo.users[testUser].Status = "SUSPENDED" },
		"removed":        func(f *agentFixture, token, id string) { f.repo.setRole(testWS, testUser, "") },
		"read-only":      func(f *agentFixture, token, id string) { f.repo.readOnly[testWS] = true },
	}
	for name, breakIt := range cases {
		breakIt := breakIt
		t.Run(name, func(t *testing.T) {
			f := newAgentFixture(t)
			token, id := f.create(t, testUser, "tables:read")
			breakIt(f, token, id)
			_, err := f.svc.Authenticate(ctx, token)
			assert.ErrorIs(t, err, ErrAgentTokenInvalid)
		})
	}
	f := newAgentFixture(t)
	_, err := f.svc.Authenticate(ctx, "txp_"+strings.Repeat("A", 43))
	assert.ErrorIs(t, err, ErrAgentTokenInvalid)
	_, err = f.svc.Authenticate(ctx, "eyJhbGciOiJSUzI1NiJ9.e30.sig")
	assert.ErrorIs(t, err, ErrAgentTokenInvalid)
}

func TestAuthenticate_RevokeBeatsCache(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	token, id := f.create(t, testUser, "tables:read")
	_, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	require.True(t, f.redis.Has(agentTokenCacheKey(HashAgentToken(token))))

	require.NoError(t, f.svc.RevokePersonalToken(ctx, testUser, id))
	assert.False(t, f.redis.Has(agentTokenCacheKey(HashAgentToken(token))), "revoke drops the cache entry")
	_, err = f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentTokenInvalid)
}

// failingDelRedis is a Redis whose deletes always fail.
type failingDelRedis struct{ *fakeredis.Client }

func (failingDelRedis) Del(context.Context, ...string) error { return assert.AnError }

func TestAuthenticate_RevokedEvenWhenCacheDeleteFails(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	token, id := f.create(t, testUser, "tables:read")
	_, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)

	f.svc.redis = failingDelRedis{f.redis}
	require.NoError(t, f.svc.RevokePersonalToken(ctx, testUser, id), "the revoke itself succeeds")
	require.True(t, f.redis.Has(agentTokenCacheKey(HashAgentToken(token))), "the cache entry survived")

	_, err = f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentTokenInvalid, "a revoked grant is refused on a cache hit")
}

func TestAuthenticate_RevokedInStoreRefusedOnCacheHit(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	token, id := f.create(t, testUser, "tables:read")
	_, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	// Another instance revoked the grant and its cache delete was lost.
	_, err = f.store.RevokeGrant(ctx, id, testUser, "owner_revoked", time.Now())
	require.NoError(t, err)
	_, err = f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentTokenInvalid)
}

func TestAuthenticate_GrantCheckFailsClosed(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	token, _ := f.create(t, testUser, "tables:read")
	_, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	f.store.FailGrantCheck = true
	_, err = f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentAccessUnavailable)
}

func TestAuthenticate_MembershipRecheckedDespiteCache(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	token, _ := f.create(t, testUser, "tables:read")
	_, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	f.repo.setRole(testWS, testUser, "")
	_, err = f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentTokenInvalid)
}

func TestAuthenticate_FailsClosed(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	token, _ := f.create(t, testUser, "tables:read")
	f.redis.SetDown(true)
	_, err := f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentAccessUnavailable)

	f.redis.SetDown(false)
	f.repo.dbDown = true
	_, err = f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentAccessUnavailable)

	f.svc.redis = nil
	_, err = f.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, ErrAgentAccessUnavailable)
}

// ---- limits ----

func TestCheckRateLimit_PerMinuteAndWritesCountDouble(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	for i := 0; i < AgentRateLimitPerMinute; i++ {
		require.NoError(t, f.svc.CheckRateLimit(ctx, pr("g1", "u-g1"), false), "read %d", i+1)
	}
	err := f.svc.CheckRateLimit(ctx, pr("g1", "u-g1"), false)
	var limit *AgentLimitError
	require.ErrorAs(t, err, &limit)
	assert.False(t, limit.Run)
	assert.Equal(t, 30, limit.RetryAfterSeconds, "clock is at :30, the window resets in 30 s")

	for i := 0; i < AgentRateLimitPerMinute/2; i++ {
		require.NoError(t, f.svc.CheckRateLimit(ctx, pr("g2", "u-g2"), true), "write %d", i+1)
	}
	assert.ErrorAs(t, f.svc.CheckRateLimit(ctx, pr("g2", "u-g2"), true), &limit, "the 31st write is over 60")

	*f.clock = f.clock.Add(time.Minute)
	assert.NoError(t, f.svc.CheckRateLimit(ctx, pr("g1", "u-g1"), false), "a new minute starts a new window")
}

func TestCheckRateLimit_PerHour(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	*f.clock = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for m := 0; m < 10; m++ {
		for i := 0; i < AgentRateLimitPerMinute; i++ {
			require.NoError(t, f.svc.CheckRateLimit(ctx, pr("g1", "u-g1"), false))
		}
		*f.clock = f.clock.Add(time.Minute)
	}
	var limit *AgentLimitError
	require.ErrorAs(t, f.svc.CheckRateLimit(ctx, pr("g1", "u-g1"), false), &limit, "601st call in the hour")
	assert.Equal(t, 3000, limit.RetryAfterSeconds)
}

// pr is a principal for limiter tests.
func pr(grantID, userID string) *AgentPrincipal {
	return &AgentPrincipal{GrantID: grantID, UserID: userID, Scopes: []models.AgentScope{models.AgentScopeRunsExecute}}
}

func TestCheckRateLimit_PerUserAcrossTokens(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	// Three tokens of one user share one budget of 60 a minute.
	for i := 0; i < AgentRateLimitPerMinute; i++ {
		grant := []string{"g1", "g2", "g3"}[i%3]
		require.NoError(t, f.svc.CheckRateLimit(ctx, pr(grant, "u1"), false), "call %d", i+1)
	}
	var limit *AgentLimitError
	require.ErrorAs(t, f.svc.CheckRateLimit(ctx, pr("g4", "u1"), false), &limit, "a fresh token of the same user is over the user budget")
	assert.NoError(t, f.svc.CheckRateLimit(ctx, pr("g5", "u2"), false), "another user is not affected")

	// Writes count double against the user budget too.
	for i := 0; i < AgentRateLimitPerMinute/2; i++ {
		require.NoError(t, f.svc.CheckRateLimit(ctx, pr([]string{"g6", "g7"}[i%2], "u3"), true))
	}
	assert.ErrorAs(t, f.svc.CheckRateLimit(ctx, pr("g8", "u3"), false), &limit)
}

func TestCheckRateLimit_PerUserHour(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	*f.clock = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for m := 0; m < 10; m++ {
		for i := 0; i < AgentRateLimitPerMinute; i++ {
			require.NoError(t, f.svc.CheckRateLimit(ctx, pr(fmt.Sprintf("g%d", m), "u1"), false))
		}
		*f.clock = f.clock.Add(time.Minute)
	}
	var limit *AgentLimitError
	require.ErrorAs(t, f.svc.CheckRateLimit(ctx, pr("g99", "u1"), false), &limit, "601st call of the user in the hour")
}

func TestCheckRunBrake_PerUser(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	for i := 0; i < AgentRunStartsPerHour; i++ {
		require.NoError(t, f.svc.CheckRunBrake(ctx, pr(fmt.Sprintf("g%d", i), "u1")))
	}
	var limit *AgentLimitError
	require.ErrorAs(t, f.svc.CheckRunBrake(ctx, pr("g-new", "u1")), &limit)
	assert.True(t, limit.Run)
	assert.NoError(t, f.svc.CheckRunBrake(ctx, pr("g-other", "u2")))
}

func TestCheckRunBrake(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	for i := 0; i < AgentRunStartsPerHour; i++ {
		require.NoError(t, f.svc.CheckRunBrake(ctx, pr("g1", "u-g1")))
	}
	var limit *AgentLimitError
	require.ErrorAs(t, f.svc.CheckRunBrake(ctx, pr("g1", "u-g1")), &limit)
	assert.True(t, limit.Run)
	assert.NoError(t, f.svc.CheckRunBrake(ctx, pr("g2", "u-g2")), "the brake is per grant")
}

func TestLimits_RedisDownFailsClosed(t *testing.T) {
	f := newAgentFixture(t)
	f.redis.SetDown(true)
	assert.ErrorIs(t, f.svc.CheckRateLimit(context.Background(), pr("g1", "u-g1"), false), ErrAgentAccessUnavailable)
	assert.ErrorIs(t, f.svc.CheckRunBrake(context.Background(), pr("g1", "u-g1")), ErrAgentAccessUnavailable)
}

// ---- last used ----

func TestRecordUse_AtMostOncePerMinuteAndFirstUseAudit(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	token, id := f.create(t, testUser, "tables:read")
	p, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)

	f.svc.RecordUse(ctx, p, "10.0.0.1")
	f.svc.RecordUse(ctx, p, "10.0.0.2")
	assert.Equal(t, 1, f.store.Touches, "one write per minute")
	assert.Equal(t, "10.0.0.1", *f.store.Tokens[id].LastUsedIP)

	f.redis.Expire(agentTokenUsageKeyPrefix + p.TokenID)
	f.svc.RecordUse(ctx, p, "10.0.0.3")
	assert.Equal(t, 2, f.store.Touches)

	var firstUsed int
	for _, a := range f.repo.audits {
		if a.EventType == models.EventTypeAgentGrantFirstUsed {
			firstUsed++
		}
	}
	assert.Equal(t, 1, firstUsed)
}

// R4-m3: the re-check an auto-triggered run makes when it fires refuses a revoked or expired
// token, a suspended, deleted or removed owner, and the flag being turned off.
func TestReauthorize(t *testing.T) {
	ctx := context.Background()
	cases := map[string]func(f *agentFixture, id string){
		"expired": func(f *agentFixture, id string) { *f.clock = f.clock.Add(31 * 24 * time.Hour) },
		"revoked": func(f *agentFixture, id string) {
			require.NoError(t, f.svc.RevokePersonalToken(ctx, testUser, id))
		},
		"flag off": func(f *agentFixture, id string) { f.config.AgentAccessEnabled = false },
		"user deleted": func(f *agentFixture, id string) {
			now := time.Now()
			f.repo.users[testUser].DeletedAt = &now
		},
		"user suspended": func(f *agentFixture, id string) { f.repo.users[testUser].Status = "SUSPENDED" },
		"removed":        func(f *agentFixture, id string) { f.repo.setRole(testWS, testUser, "") },
		// R5-m2: the same rules as the request-time check. The run comes from a write, which
		// needs an editor, and no write is allowed in a read-only workspace.
		"downgraded to viewer": func(f *agentFixture, id string) { f.repo.setRole(testWS, testUser, models.WorkspaceRoleViewer) },
		"workspace read-only":  func(f *agentFixture, id string) { f.repo.readOnly[testWS] = true },
	}
	for name, breakIt := range cases {
		breakIt := breakIt
		t.Run(name, func(t *testing.T) {
			f := newAgentFixture(t)
			token, id := f.create(t, testUser, "runs:execute")
			p, err := f.svc.Authenticate(ctx, token)
			require.NoError(t, err)
			require.NoError(t, f.svc.Reauthorize(ctx, p))
			breakIt(f, id)
			assert.ErrorIs(t, f.svc.Reauthorize(ctx, p), ErrAgentTokenInvalid)
		})
	}
	f := newAgentFixture(t)
	token, _ := f.create(t, testUser, "runs:execute")
	p, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	other := *p
	other.TokenID = "another-token"
	assert.ErrorIs(t, f.svc.Reauthorize(ctx, &other), ErrAgentTokenInvalid)
	f.store.FailGetToken = true
	assert.ErrorIs(t, f.svc.Reauthorize(ctx, p), ErrAgentAccessUnavailable)
}

// A token without runs:execute must not start runs through an auto-trigger, at request
// time (run brake) or when the run fires (Reauthorize).
func TestAgentRunsNeedRunsExecuteScope(t *testing.T) {
	ctx := context.Background()
	f := newAgentFixture(t)
	token, _ := f.create(t, testUser, "tables:write")
	p, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	assert.ErrorIs(t, f.svc.Reauthorize(ctx, p), ErrAgentRunScope)
	assert.ErrorIs(t, f.svc.CheckRunBrake(ctx, p), ErrAgentRunScope)
}

func TestAgentTokens_NonPlatformAdminCannotMintAdminIntegrationsScope(t *testing.T) {
	ctx := context.Background()
	f := newAgentFixture(t)

	// testAdmin is a workspace admin, NOT a platform admin (Role == "").
	for _, scope := range []string{
		string(models.AgentScopeAdminIntegrationsRead),
		string(models.AgentScopeAdminIntegrationsWrite),
	} {
		_, err := f.svc.CreatePersonalToken(ctx, testAdmin, &requests.CreateAgentTokenRequest{
			Name:        "ws-admin-attempt",
			WorkspaceID: testWS,
			Scopes:      []string{scope},
		})
		require.Error(t, err, "workspace admin must not mint %s", scope)
		var derr *backendErrors.DomainError
		require.ErrorAs(t, err, &derr)
		assert.Equal(t, http.StatusForbidden, derr.StatusCode, "expected 403 for %s", scope)
	}

	// Promote testAdmin to platform admin and verify minting succeeds.
	f.repo.users[testAdmin].Role = models.PlatformAdminRole
	created, err := f.svc.CreatePersonalToken(ctx, testAdmin, &requests.CreateAgentTokenRequest{
		Name:        "platform-admin-token",
		WorkspaceID: testWS,
		Scopes: []string{
			string(models.AgentScopeAdminIntegrationsRead),
			string(models.AgentScopeAdminIntegrationsWrite),
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		string(models.AgentScopeAdminIntegrationsRead),
		string(models.AgentScopeAdminIntegrationsWrite),
	}, created.Scopes)
}

func TestAuthenticate_PropagatesDailyCeilingAndEgressHostsThroughCache(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()

	// Mint token with columns:ai and columns:http scopes.
	token, grantID := f.create(t, testUser, string(models.AgentScopeColumnsAI), string(models.AgentScopeColumnsHTTP))

	// Configure DailyCreditCeiling and AgentAllowedEgressHosts on the grant.
	ceiling := 250
	grant := f.store.Grants[grantID]
	grant.DailyCreditCeiling = &ceiling
	grant.AgentAllowedEgressHosts = []string{"api.example.com", "*.trusted.io"}

	// Cache miss -> loads from store and caches in Redis.
	p1, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	require.NotNil(t, p1.DailyCreditCeiling)
	assert.Equal(t, 250, *p1.DailyCreditCeiling)
	assert.Equal(t, []string{"api.example.com", "*.trusted.io"}, p1.AllowedEgressHosts)
	assert.True(t, p1.HasScope(models.AgentScopeColumnsAI))
	assert.True(t, p1.HasScope(models.AgentScopeColumnsHTTP))

	// Cache hit -> clear store copy's fields to prove it came from Redis cache.
	grant.DailyCreditCeiling = nil
	grant.AgentAllowedEgressHosts = nil
	p2, err := f.svc.Authenticate(ctx, token)
	require.NoError(t, err)
	require.NotNil(t, p2.DailyCreditCeiling)
	assert.Equal(t, 250, *p2.DailyCreditCeiling)
	assert.Equal(t, []string{"api.example.com", "*.trusted.io"}, p2.AllowedEgressHosts)
}
