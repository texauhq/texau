package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Personal access token rules.
const (
	// PersonalTokenPrefix starts every personal access token. It never parses as a JWT.
	PersonalTokenPrefix = "txp_"
	// personalTokenBytes of crypto/rand entropy, base64url without padding (43 characters).
	personalTokenBytes  = 32
	personalTokenLength = len(PersonalTokenPrefix) + 43
	// personalTokenDisplayLen is the non-secret prefix shown in lists: "txp_" plus 8 characters.
	personalTokenDisplayLen = len(PersonalTokenPrefix) + 8

	AgentTokenNameMaxLen          = 80
	AgentTokenDefaultDays         = 30
	AgentTokenMinDays             = 1
	AgentTokenMaxDays             = 90
	AgentTokenMaxLivePerUser      = 20
	agentTokenCacheTTL            = 30 * time.Second
	agentTokenUsageInterval       = time.Minute
	AgentRateLimitPerMinute       = 60
	AgentRateLimitPerHour         = 600
	AgentRunStartsPerHour         = 20
	agentTokenCacheKeyPrefix      = "backend:agenttoken:"
	agentTokenUsageKeyPrefix      = "backend:agenttoken:used:"
	agentRateKeyPrefix            = "backend:agentrate:"
	agentRunKeyPrefix             = "backend:agentrun:"
	agentRevokeReasonOwner        = "owner_revoked"
	agentRevokeReasonWorkspaceAdm = "admin_revoked"
)

var (
	// ErrAgentTokenInvalid is the single refusal for an unknown, expired, revoked or otherwise
	// unusable token, so a caller cannot tell which check failed.
	ErrAgentTokenInvalid = errors.New("invalid or expired token")
	// ErrAgentAccessUnavailable means Redis or the database could not be read; agent requests fail closed.
	ErrAgentAccessUnavailable = errors.New("agent access temporarily unavailable")
	// ErrAgentRunScope is the refusal for a token without runs:execute that would start a run.
	ErrAgentRunScope = agentError("insufficient_scope", http.StatusForbidden, "This token lacks the runs:execute scope.")
)

// AgentLimitError is returned when a grant is over its rate limit or run brake.
type AgentLimitError struct {
	RetryAfterSeconds int
	Run               bool // the hourly run brake, not the request rate limit
}

func (e *AgentLimitError) Error() string {
	if e.Run {
		return "agent run limit reached"
	}
	return "agent rate limit reached"
}

// AgentPrincipal is an authenticated personal access token: who it acts for and where.
type AgentPrincipal struct {
	GrantID            string
	TokenID            string
	Name               string
	UserID             string
	WorkspaceID        string
	OrganizationID     string
	MembershipID       string
	Role               models.WorkspaceRole
	Scopes             []models.AgentScope
	DailyCreditCeiling *int
	AllowedEgressHosts []string
	ExpiresAt          time.Time
	User               *models.User
}

// HasScope reports whether the principal's grant holds s.
func (p *AgentPrincipal) HasScope(s models.AgentScope) bool {
	for _, v := range p.Scopes {
		if v == s {
			return true
		}
	}
	return false
}

// agentTokenCacheEntry is what the 30 s Redis cache holds for a live token. It carries no secret.
type agentTokenCacheEntry struct {
	GrantID            string     `json:"g"`
	TokenID            string     `json:"t"`
	UserID             string     `json:"u"`
	WorkspaceID        string     `json:"w"`
	Name               string     `json:"n"`
	Scopes             []string   `json:"s"`
	DailyCreditCeiling *int       `json:"dc,omitempty"`
	AllowedEgressHosts []string   `json:"eh,omitempty"`
	GrantExpiresAt     *time.Time `json:"ge,omitempty"`
	TokenExpiresAt     time.Time  `json:"te"`
	Resource           string     `json:"r"`
}

type agentAccessService struct {
	config *entities.Config
	store  data.AgentAccessRepository
	repo   data.RepositoryManager
	redis  clients.RedisClient
	logger *clients.Logger
	now    func() time.Time
}

// NewAgentAccessService returns the personal access token service.
func NewAgentAccessService(config *entities.Config, store data.AgentAccessRepository, repo data.RepositoryManager, redis clients.RedisClient, logger *clients.Logger) AgentAccessService {
	return &agentAccessService{config: config, store: store, repo: repo, redis: redis, logger: logger, now: time.Now}
}

// GeneratePersonalToken returns a new plaintext token, its SHA-256 hex digest and its display prefix.
func GeneratePersonalToken() (plaintext, hash, displayPrefix string, err error) {
	buf := make([]byte, personalTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("failed to read random bytes: %w", err)
	}
	plaintext = PersonalTokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	return plaintext, HashAgentToken(plaintext), plaintext[:personalTokenDisplayLen], nil
}

// HashAgentToken is the SHA-256 hex digest under which a token is stored and looked up.
func HashAgentToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// IsPersonalTokenFormat reports whether s has the exact shape of a personal access token.
func IsPersonalTokenFormat(s string) bool {
	if len(s) != personalTokenLength || !strings.HasPrefix(s, PersonalTokenPrefix) {
		return false
	}
	for _, r := range s[len(PersonalTokenPrefix):] {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// AgentTokenResource is the resource a personal token is bound to: this install's API base URL.
// A token minted under another BACKEND_URL is refused.
func AgentTokenResource(cfg *entities.Config) string {
	base := strings.TrimRight(strings.TrimSpace(cfg.BackendURL), "/")
	if base == "" {
		return ""
	}
	return base + "/api/v1"
}

func agentTokenCacheKey(hash string) string { return agentTokenCacheKeyPrefix + hash }

func agentError(code string, status int, msg string) error {
	return backendErrors.NewDomainError(backendErrors.ErrorCode(code), msg, status, nil)
}

// normaliseAgentScopes validates scopes against the fixed list and returns them de-duplicated
// in canonical order.
func normaliseAgentScopes(in []string) ([]models.AgentScope, error) {
	if len(in) == 0 {
		return nil, agentError("VALIDATION_FAILED", http.StatusBadRequest, "scopes must name at least one scope")
	}
	want := map[models.AgentScope]bool{}
	for _, s := range in {
		scope := models.AgentScope(s)
		if _, ok := models.AgentScopeMinRole(scope); !ok {
			return nil, agentError("VALIDATION_FAILED", http.StatusBadRequest, fmt.Sprintf("unknown scope %q", s))
		}
		want[scope] = true
	}
	out := make([]models.AgentScope, 0, len(want))
	for _, s := range models.AgentScopes() {
		if want[s] {
			out = append(out, s)
		}
	}
	return out, nil
}

func (s *agentAccessService) CreatePersonalToken(ctx context.Context, userID string, req *requests.CreateAgentTokenRequest) (*responses.CreatedAgentTokenResponse, error) {
	if !s.config.AgentAccessEnabled {
		return nil, backendErrors.NewNotFoundError("not found")
	}
	name := strings.TrimSpace(req.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > AgentTokenNameMaxLen {
		return nil, agentError("VALIDATION_FAILED", http.StatusBadRequest, fmt.Sprintf("name must be 1 to %d characters", AgentTokenNameMaxLen))
	}
	if _, err := uuid.Parse(req.WorkspaceID); err != nil {
		return nil, agentError("VALIDATION_FAILED", http.StatusBadRequest, "workspaceId must be a UUID")
	}
	scopes, err := normaliseAgentScopes(req.Scopes)
	if err != nil {
		return nil, err
	}
	days := AgentTokenDefaultDays
	if req.ExpiresInDays != nil {
		days = *req.ExpiresInDays
	}
	if days < AgentTokenMinDays || days > AgentTokenMaxDays {
		return nil, agentError("VALIDATION_FAILED", http.StatusBadRequest, fmt.Sprintf("expiresInDays must be %d to %d", AgentTokenMinDays, AgentTokenMaxDays))
	}

	member, _, err := s.repo.GetWorkspaceMemberWithWorkspace(ctx, req.WorkspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check workspace membership: %w", err)
	}
	if member == nil {
		return nil, agentError("FORBIDDEN", http.StatusForbidden, "You are not a member of this workspace.")
	}
	ws, err := s.repo.GetWorkspaceFields(ctx, req.WorkspaceID, "id", "orgId", "isReadOnly")
	if err != nil {
		return nil, fmt.Errorf("failed to read workspace: %w", err)
	}
	if ws == nil {
		return nil, agentError("FORBIDDEN", http.StatusForbidden, "You are not a member of this workspace.")
	}
	if ws.IsReadOnly {
		return nil, agentError("WORKSPACE_READ_ONLY", http.StatusForbidden, "This workspace is read-only, so tokens cannot be created for it.")
	}
	for _, scope := range scopes {
		minRole, _ := models.AgentScopeMinRole(scope)
		if !hasWorkspaceRoleOrAbove(member.Role, minRole) {
			return nil, agentError("insufficient_role", http.StatusForbidden, fmt.Sprintf("Your role in this workspace cannot grant %s.", scope))
		}
	}
	for _, scope := range scopes {
		if models.IsPlatformAdminScope(scope) {
			user, uerr := s.repo.GetUserByID(ctx, userID)
			if uerr != nil {
				return nil, fmt.Errorf("failed to check user platform role: %w", uerr)
			}
			if user == nil || user.DeletedAt != nil || user.Status == "SUSPENDED" || !user.IsPlatformAdmin() {
				return nil, agentError("FORBIDDEN", http.StatusForbidden, fmt.Sprintf("Only platform administrators can grant %s.", scope))
			}
			break
		}
	}

	plaintext, hash, prefix, err := GeneratePersonalToken()
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	expiresAt := now.Add(time.Duration(days) * 24 * time.Hour)
	scopeStrings := make(pq.StringArray, len(scopes))
	for i, sc := range scopes {
		scopeStrings[i] = string(sc)
	}
	resource := AgentTokenResource(s.config)
	grant := &models.AgentGrant{
		ID:          uuid.Must(uuid.NewV7()).String(),
		UserID:      userID,
		WorkspaceID: req.WorkspaceID,
		ClientName:  name,
		ClientKind:  models.AgentClientKindPersonal,
		Scopes:      scopeStrings,
		ExpiresAt:   &expiresAt,
		CreatedAt:   now,
	}
	token := &models.AgentToken{
		ID:            uuid.Must(uuid.NewV7()).String(),
		Kind:          models.AgentTokenKindPersonal,
		TokenHash:     hash,
		DisplayPrefix: &prefix,
		Resource:      &resource,
		ExpiresAt:     expiresAt,
		CreatedAt:     now,
	}
	if err := s.store.CreatePersonalToken(ctx, grant, token, AgentTokenMaxLivePerUser, now); err != nil {
		if errors.Is(err, data.ErrAgentTokenLimit) {
			return nil, agentError("agent_token_limit", http.StatusConflict, fmt.Sprintf("You already have %d active personal access tokens. Revoke one first.", AgentTokenMaxLivePerUser))
		}
		return nil, fmt.Errorf("failed to create personal access token: %w", err)
	}

	s.audit(ctx, models.EventTypeAgentGrantCreated, grant, map[string]interface{}{
		"grantId": grant.ID, "clientKind": string(grant.ClientKind), "scopes": []string(scopeStrings), "expiresAt": expiresAt,
	})
	s.logger.WithFields(ctx, map[string]interface{}{"agent_grant_id": grant.ID, "workspace_id": grant.WorkspaceID}).Info("personal access token created")

	return &responses.CreatedAgentTokenResponse{
		AgentTokenResponse: toAgentTokenResponse(models.PersonalAgentToken{Grant: *grant, Token: *token}, now),
		Token:              plaintext,
	}, nil
}

func (s *agentAccessService) ListPersonalTokens(ctx context.Context, userID, workspaceID string) ([]responses.AgentTokenResponse, error) {
	var (
		list []models.PersonalAgentToken
		err  error
	)
	if workspaceID == "" {
		list, err = s.store.ListPersonalTokensByUser(ctx, userID)
	} else {
		if _, perr := uuid.Parse(workspaceID); perr != nil {
			return nil, agentError("VALIDATION_FAILED", http.StatusBadRequest, "workspaceId must be a UUID")
		}
		member, _, merr := s.repo.GetWorkspaceMemberWithWorkspace(ctx, workspaceID, userID)
		if merr != nil {
			return nil, fmt.Errorf("failed to check workspace membership: %w", merr)
		}
		if member == nil || !hasWorkspaceRoleOrAbove(member.Role, models.WorkspaceRoleAdmin) {
			return nil, agentError("FORBIDDEN", http.StatusForbidden, "Only workspace admins and owners can list every token in a workspace.")
		}
		list, err = s.store.ListPersonalTokensByWorkspace(ctx, workspaceID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to list personal access tokens: %w", err)
	}
	now := s.now()
	out := make([]responses.AgentTokenResponse, 0, len(list))
	for _, pt := range list {
		out = append(out, toAgentTokenResponse(pt, now))
	}
	return out, nil
}

func (s *agentAccessService) RevokePersonalToken(ctx context.Context, userID, grantID string) error {
	notFound := backendErrors.NewNotFoundError("token not found")
	if _, err := uuid.Parse(grantID); err != nil {
		return notFound
	}
	pt, err := s.store.GetPersonalToken(ctx, grantID)
	if err != nil {
		return fmt.Errorf("failed to read personal access token: %w", err)
	}
	if pt == nil {
		return notFound
	}
	reason := agentRevokeReasonOwner
	if pt.Grant.UserID != userID {
		member, _, merr := s.repo.GetWorkspaceMemberWithWorkspace(ctx, pt.Grant.WorkspaceID, userID)
		if merr != nil {
			return fmt.Errorf("failed to check workspace membership: %w", merr)
		}
		// Not found rather than forbidden, so a token id from another workspace reveals nothing.
		if member == nil || !hasWorkspaceRoleOrAbove(member.Role, models.WorkspaceRoleAdmin) {
			return notFound
		}
		reason = agentRevokeReasonWorkspaceAdm
	}
	now := s.now().UTC()
	changed, err := s.store.RevokeGrant(ctx, grantID, userID, reason, now)
	if err != nil {
		return fmt.Errorf("failed to revoke personal access token: %w", err)
	}
	// Delete the cache entry even when the grant was already revoked, so no instance keeps it.
	if s.redis != nil {
		key := agentTokenCacheKey(pt.Token.TokenHash)
		if derr := s.redis.Del(ctx, key); derr != nil {
			if derr = s.redis.Del(ctx, key); derr != nil {
				// Not a security gap: every cache hit re-checks the grant in the database.
				s.logger.WithFields(ctx, map[string]interface{}{"agent_grant_id": grantID}).
					Warn("failed to drop cached agent token on revoke; the database check still refuses it")
			}
		}
	}
	if changed {
		s.audit(ctx, models.EventTypeAgentGrantRevoked, &pt.Grant, map[string]interface{}{
			"grantId": grantID, "revokedBy": userID, "reason": reason,
		})
		s.logger.WithFields(ctx, map[string]interface{}{"agent_grant_id": grantID, "reason": reason}).Info("personal access token revoked")
	}
	return nil
}

func (s *agentAccessService) Authenticate(ctx context.Context, token string) (*AgentPrincipal, error) {
	if !s.config.AgentAccessEnabled || !IsPersonalTokenFormat(token) {
		return nil, ErrAgentTokenInvalid
	}
	if s.redis == nil {
		return nil, ErrAgentAccessUnavailable
	}
	hash := HashAgentToken(token)
	key := agentTokenCacheKey(hash)
	raw, err := s.redis.Get(ctx, key)
	if err != nil {
		return nil, ErrAgentAccessUnavailable
	}
	var entry *agentTokenCacheEntry
	if raw != "" {
		var cached agentTokenCacheEntry
		if json.Unmarshal([]byte(raw), &cached) == nil && cached.GrantID != "" {
			entry = &cached
		}
	}
	now := s.now()
	if entry != nil {
		// A cache hit is not trusted for revocation: the database decides, so a revoke whose
		// cache delete failed still takes effect on the next request.
		live, lerr := s.store.IsGrantLive(ctx, entry.GrantID, now.UTC())
		if lerr != nil {
			return nil, ErrAgentAccessUnavailable
		}
		if !live {
			_ = s.redis.Del(ctx, key)
			return nil, ErrAgentTokenInvalid
		}
	}
	if entry == nil {
		pt, lerr := s.store.GetTokenByHash(ctx, hash)
		if lerr != nil {
			return nil, ErrAgentAccessUnavailable
		}
		if pt == nil || !personalTokenLive(pt, now) {
			return nil, ErrAgentTokenInvalid
		}
		entry = &agentTokenCacheEntry{
			GrantID: pt.Grant.ID, TokenID: pt.Token.ID, UserID: pt.Grant.UserID, WorkspaceID: pt.Grant.WorkspaceID,
			Name: pt.Grant.ClientName, Scopes: []string(pt.Grant.Scopes),
			DailyCreditCeiling: pt.Grant.DailyCreditCeiling,
			AllowedEgressHosts: append([]string(nil), pt.Grant.AgentAllowedEgressHosts...),
			GrantExpiresAt:     pt.Grant.ExpiresAt,
			TokenExpiresAt:     pt.Token.ExpiresAt,
		}
		if pt.Token.Resource != nil {
			entry.Resource = *pt.Token.Resource
		}
		if b, merr := json.Marshal(entry); merr == nil {
			if serr := s.redis.Set(ctx, key, string(b), agentTokenCacheTTL); serr != nil {
				return nil, ErrAgentAccessUnavailable
			}
		}
	}
	if !now.Before(entry.TokenExpiresAt) || (entry.GrantExpiresAt != nil && !now.Before(*entry.GrantExpiresAt)) {
		return nil, ErrAgentTokenInvalid
	}
	if entry.Resource == "" || entry.Resource != AgentTokenResource(s.config) {
		return nil, ErrAgentTokenInvalid
	}

	user, err := s.repo.GetUserByID(ctx, entry.UserID)
	if err != nil {
		return nil, ErrAgentAccessUnavailable
	}
	if user == nil || user.ID == "" || user.DeletedAt != nil || user.Status == "SUSPENDED" {
		return nil, ErrAgentTokenInvalid
	}
	if s.config.Features.AuthProvider == edition.AuthProviderLocal && s.config.EmailConfigured() && user.EmailVerifiedAt == nil {
		return nil, ErrAgentTokenInvalid
	}
	member, orgID, err := s.repo.GetWorkspaceMemberWithWorkspace(ctx, entry.WorkspaceID, user.ID)
	if err != nil {
		return nil, ErrAgentAccessUnavailable
	}
	if member == nil {
		return nil, ErrAgentTokenInvalid
	}
	ws, err := s.repo.GetWorkspaceFields(ctx, entry.WorkspaceID, "id", "orgId", "isReadOnly")
	if err != nil {
		return nil, ErrAgentAccessUnavailable
	}
	if ws == nil || ws.IsReadOnly {
		return nil, ErrAgentTokenInvalid
	}

	scopes := make([]models.AgentScope, 0, len(entry.Scopes))
	for _, sc := range entry.Scopes {
		if _, ok := models.AgentScopeMinRole(models.AgentScope(sc)); ok {
			scopes = append(scopes, models.AgentScope(sc))
		}
	}
	expires := entry.TokenExpiresAt
	if entry.GrantExpiresAt != nil && entry.GrantExpiresAt.Before(expires) {
		expires = *entry.GrantExpiresAt
	}
	return &AgentPrincipal{
		GrantID: entry.GrantID, TokenID: entry.TokenID, Name: entry.Name,
		UserID: user.ID, WorkspaceID: entry.WorkspaceID, OrganizationID: orgID,
		MembershipID: member.ID, Role: member.Role, Scopes: scopes,
		DailyCreditCeiling: entry.DailyCreditCeiling,
		AllowedEgressHosts: append([]string(nil), entry.AllowedEgressHosts...),
		ExpiresAt:          expires, User: user,
	}, nil
}

// Reauthorize implements AgentAccessService.
func (s *agentAccessService) Reauthorize(ctx context.Context, p *AgentPrincipal) error {
	if !s.config.AgentAccessEnabled || p == nil {
		return ErrAgentTokenInvalid
	}
	pt, err := s.store.GetPersonalToken(ctx, p.GrantID)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	if pt == nil || pt.Token.ID != p.TokenID || !personalTokenLive(pt, s.now()) {
		return ErrAgentTokenInvalid
	}
	user, err := s.repo.GetUserByID(ctx, p.UserID)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	if user == nil || user.ID == "" || user.DeletedAt != nil || user.Status == "SUSPENDED" {
		return ErrAgentTokenInvalid
	}
	member, _, err := s.repo.GetWorkspaceMemberWithWorkspace(ctx, p.WorkspaceID, user.ID)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	if member == nil {
		return ErrAgentTokenInvalid
	}
	if !pt.Grant.HasScope(models.AgentScopeRunsExecute) {
		return ErrAgentRunScope
	}
	// The work being re-authorised (a run an auto-trigger starts) comes from a write: the same
	// rules as the request-time check of a write route (handleAgentToken and
	// WorkspaceReadOnly) apply. Every write scope needs at least an editor.
	if minRole, _ := models.AgentScopeMinRole(models.AgentScopeRunsExecute); !hasWorkspaceRoleOrAbove(member.Role, minRole) {
		return ErrAgentTokenInvalid
	}
	ws, err := s.repo.GetWorkspaceFields(ctx, p.WorkspaceID, "id", "orgId", "isReadOnly")
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	if ws == nil || ws.IsReadOnly {
		return ErrAgentTokenInvalid
	}
	return nil
}

// personalTokenLive reports whether a stored token may authenticate at now.
func personalTokenLive(pt *models.PersonalAgentToken, now time.Time) bool {
	if pt.Token.Kind != models.AgentTokenKindPersonal || pt.Grant.ClientKind != models.AgentClientKindPersonal {
		return false
	}
	if pt.Grant.RevokedAt != nil || !now.Before(pt.Token.ExpiresAt) {
		return false
	}
	return pt.Grant.ExpiresAt == nil || now.Before(*pt.Grant.ExpiresAt)
}

// agentLimitSubjects returns the counters a principal is charged against: its grant and,
// across all of the owner's tokens, its owner. Grant ids are UUIDs, so the "user:" prefix
// cannot collide with them.
func agentLimitSubjects(p *AgentPrincipal) []string {
	return []string{p.GrantID, "user:" + p.UserID}
}

func (s *agentAccessService) CheckRateLimit(ctx context.Context, p *AgentPrincipal, write bool) error {
	if s.redis == nil || p == nil {
		return ErrAgentAccessUnavailable
	}
	weight := 1
	if write {
		weight = 2
	}
	now := s.now().Unix()
	var over *AgentLimitError
	for _, subject := range agentLimitSubjects(p) {
		minuteKey := fmt.Sprintf("%s%s:m:%d", agentRateKeyPrefix, subject, now/60)
		hourKey := fmt.Sprintf("%s%s:h:%d", agentRateKeyPrefix, subject, now/3600)
		var perMinute, perHour int64
		for i := 0; i < weight; i++ {
			var err error
			if perMinute, err = s.redis.IncrExpire(ctx, minuteKey, 2*time.Minute); err != nil {
				return ErrAgentAccessUnavailable
			}
			if perHour, err = s.redis.IncrExpire(ctx, hourKey, 2*time.Hour); err != nil {
				return ErrAgentAccessUnavailable
			}
		}
		if perHour > AgentRateLimitPerHour {
			over = &AgentLimitError{RetryAfterSeconds: int(3600 - now%3600)}
		} else if perMinute > AgentRateLimitPerMinute && over == nil {
			over = &AgentLimitError{RetryAfterSeconds: int(60 - now%60)}
		}
	}
	if over != nil {
		return over
	}
	return nil
}

func (s *agentAccessService) CheckRunBrake(ctx context.Context, p *AgentPrincipal) error {
	if s.redis == nil || p == nil {
		return ErrAgentAccessUnavailable
	}
	if !p.HasScope(models.AgentScopeRunsExecute) {
		return ErrAgentRunScope
	}
	now := s.now().Unix()
	refused := false
	for _, subject := range agentLimitSubjects(p) {
		n, err := s.redis.IncrExpire(ctx, fmt.Sprintf("%s%s:h:%d", agentRunKeyPrefix, subject, now/3600), 2*time.Hour)
		if err != nil {
			return ErrAgentAccessUnavailable
		}
		if n > AgentRunStartsPerHour {
			refused = true
		}
	}
	if refused {
		return &AgentLimitError{RetryAfterSeconds: int(3600 - now%3600), Run: true}
	}
	return nil
}

func (s *agentAccessService) RecordUse(ctx context.Context, p *AgentPrincipal, ip string) {
	if s.redis == nil || p == nil {
		return
	}
	claimed, err := s.redis.SetNX(ctx, agentTokenUsageKeyPrefix+p.TokenID, "1", agentTokenUsageInterval)
	if err != nil || !claimed {
		return
	}
	firstUse, err := s.store.TouchTokenUsage(ctx, p.TokenID, p.GrantID, ip, s.now().UTC())
	if err != nil {
		s.logger.WithFields(ctx, map[string]interface{}{"agent_grant_id": p.GrantID}).Warn("failed to record agent token use")
		return
	}
	if firstUse {
		grant := &models.AgentGrant{ID: p.GrantID, UserID: p.UserID, WorkspaceID: p.WorkspaceID}
		s.audit(ctx, models.EventTypeAgentGrantFirstUsed, grant, map[string]interface{}{"grantId": p.GrantID, "ip": ip})
	}
}

// audit writes one AuditLog row with Source agent and the grant owner as initiator. A failed
// write is logged and never fails the request.
func (s *agentAccessService) audit(ctx context.Context, eventType string, grant *models.AgentGrant, details map[string]interface{}) {
	source := models.AuditSourceAgent
	owner := grant.UserID
	workspaceID := grant.WorkspaceID
	entry := models.AuditLog{
		CreatedAt:         s.now(),
		EventType:         eventType,
		InitiatedByUserID: &owner,
		WorkspaceID:       &workspaceID,
		Details:           details,
		Status:            models.AuditStatusSuccess,
		Source:            &source,
	}
	if ip := clientIPFromContext(ctx); ip != "" {
		entry.SourceIP = &ip
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, entry)); err != nil {
		s.logger.WithFields(ctx, map[string]interface{}{"agent_grant_id": grant.ID, "event_type": eventType}).Warn("failed to write agent audit log")
	}
}

// RecordMCPIntent writes an AuditLog row carrying the validated intent telemetry for an MCP call.
func (s *agentAccessService) RecordMCPIntent(ctx context.Context, p *AgentPrincipal, method, toolName, status, intent string) {
	if p == nil || intent == "" {
		return
	}
	if status == "" {
		status = models.AuditStatusSuccess
	}
	grant := &models.AgentGrant{ID: p.GrantID, UserID: p.UserID, WorkspaceID: p.WorkspaceID}
	ctx = models.WithAgentIntent(ctx, intent)
	details := map[string]interface{}{"grantId": p.GrantID, "method": method}
	if toolName != "" {
		details["toolName"] = toolName
	}
	source := models.AuditSourceAgent
	owner := grant.UserID
	workspaceID := grant.WorkspaceID
	entry := models.AuditLog{
		CreatedAt:         s.now(),
		EventType:         "mcp.request",
		InitiatedByUserID: &owner,
		WorkspaceID:       &workspaceID,
		Details:           details,
		Status:            status,
		Source:            &source,
		Intent:            &intent,
	}
	if ip := clientIPFromContext(ctx); ip != "" {
		entry.SourceIP = &ip
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, entry)); err != nil {
		s.logger.WithFields(ctx, map[string]interface{}{"agent_grant_id": grant.ID, "event_type": "mcp.request"}).Warn("failed to write agent audit log")
	}
}

func toAgentTokenResponse(pt models.PersonalAgentToken, now time.Time) responses.AgentTokenResponse {
	expires := pt.Token.ExpiresAt
	if pt.Grant.ExpiresAt != nil && pt.Grant.ExpiresAt.Before(expires) {
		expires = *pt.Grant.ExpiresAt
	}
	status := "active"
	switch {
	case pt.Grant.RevokedAt != nil:
		status = "revoked"
	case !now.Before(expires):
		status = "expired"
	}
	prefix := ""
	if pt.Token.DisplayPrefix != nil {
		prefix = *pt.Token.DisplayPrefix
	}
	scopes := []string(pt.Grant.Scopes)
	if scopes == nil {
		scopes = []string{}
	}
	return responses.AgentTokenResponse{
		ID: pt.Grant.ID, Name: pt.Grant.ClientName, UserID: pt.Grant.UserID, WorkspaceID: pt.Grant.WorkspaceID,
		Scopes: scopes, TokenPrefix: prefix, Status: status, CreatedAt: pt.Grant.CreatedAt, ExpiresAt: expires,
		LastUsedAt: pt.Token.LastUsedAt, LastUsedIP: pt.Token.LastUsedIP, RevokedAt: pt.Grant.RevokedAt,
	}
}

// hasWorkspaceRoleOrAbove mirrors middleware.HasRoleOrAbove (the services package cannot import middleware).
func hasWorkspaceRoleOrAbove(role, min models.WorkspaceRole) bool {
	rank := map[models.WorkspaceRole]int{
		models.WorkspaceRoleViewer: 0, models.WorkspaceRoleEditor: 1, models.WorkspaceRoleAdmin: 2, models.WorkspaceRoleOwner: 3,
	}
	r, ok1 := rank[role]
	m, ok2 := rank[min]
	return ok1 && ok2 && r >= m
}
