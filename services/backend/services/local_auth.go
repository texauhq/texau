package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

// ErrSessionCheckUnavailable means the revocation store could not be read, so the token cannot be
// proven valid. Callers must reject the request rather than accept the token.
var ErrSessionCheckUnavailable = errors.New("session revocation check unavailable")

// VerifyLocalToken verifies a backend-issued token and returns its user id.
// A revoked token id, an ended session generation, or a revocation store that cannot be read
// (Redis down or not configured) all reject the token: the check fails closed.
func (s *service) VerifyLocalToken(ctx context.Context, token string) (string, error) {
	claims, err := localauth.ParseToken(s.config.JWTSecret, token, time.Now())
	if err != nil {
		return "", err
	}
	if s.redisClient == nil {
		return "", fmt.Errorf("%w: redis is not configured", ErrSessionCheckUnavailable)
	}
	n, err := s.redisClient.Exists(ctx, localauth.RevokedKey(claims.JTI))
	if err != nil {
		return "", fmt.Errorf("%w: token revocation: %w", ErrSessionCheckUnavailable, err)
	}
	if n > 0 {
		return "", errors.New("token revoked")
	}
	generation, err := s.sessionGeneration(ctx, claims.UserID)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSessionCheckUnavailable, err)
	}
	if claims.Generation < generation {
		return "", errors.New("token revoked by ending all sessions")
	}
	if !claims.HasGeneration {
		ended, err := s.sessionEndedByReset(ctx, claims)
		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrSessionCheckUnavailable, err)
		}
		if ended {
			return "", errors.New("token revoked by password reset")
		}
	}
	return claims.UserID, nil
}

// firstUserLockKey guards the "no users yet" sign-up path; firstUserLockTTL bounds how long a
// crashed holder can block it.
const (
	firstUserLockKey = "auth:first-user-lock"
	firstUserLockTTL = 60 * time.Second
)

// acquireFirstUserLock takes the lock that serialises first-user sign-up and returns its release
// function. A sign-up that arrives while another first sign-up is running is refused with a 409
// the caller can retry; a Redis failure refuses the sign-up rather than risk two admins.
func (s *service) acquireFirstUserLock(ctx context.Context) (func(), error) {
	if s.redisClient == nil {
		return nil, fmt.Errorf("first user lock: %w: redis is not configured", ErrSessionCheckUnavailable)
	}
	owner := uuid.NewString()
	acquired, err := s.redisClient.SetNX(ctx, firstUserLockKey, owner, firstUserLockTTL)
	if err != nil {
		return nil, fmt.Errorf("first user lock: %w", err)
	}
	if !acquired {
		return nil, backendErrors.NewDomainError(backendErrors.CodeInvalidInput, "Another first sign-up is in progress, try again in a moment", http.StatusConflict, nil)
	}
	return func() {
		releaseCtx := context.WithoutCancel(ctx)
		current, err := s.redisClient.Get(releaseCtx, firstUserLockKey)
		if err != nil || current != owner {
			return
		}
		if err := s.redisClient.Del(releaseCtx, firstUserLockKey); err != nil {
			s.logger.WithError(releaseCtx, err).Warn("Failed to release first user lock")
		}
	}, nil
}

const (
	localUserRole  = "user"
	localAdminRole = "admin"
	// dummyPasswordHash is compared when the account has no password, so a
	// missing user pays the same bcrypt cost as a wrong password. It is not a
	// password anyone can sign in with.
	dummyPasswordHash = "$2a$10$DDnD89Gr8rMl23XlhMjt8Oq9ElhrjpAW3BxSpEfMg4IqAl3Hf3IP2"

	// Per (email, client IP) failure cap, in addition to the per-IP limiter.
	// Success deletes the key. An attacker on another IP cannot lock the account.
	localAuthEmailAttemptLimit = 5
	localAuthEmailWindow       = 15 * time.Minute
)

// compareLocalPassword is the bcrypt compare. Tests replace it to prove the
// unknown-email path still compares the dummy hash.
var compareLocalPassword = localauth.CheckPassword

// unverifiedLocalEmail is true when sign-in is local. Those addresses are not
// verified, so domain-org join and email-matched invites must not be trusted.
func (s *service) unverifiedLocalEmail() bool {
	return s.config != nil && s.config.Features.AuthProvider == edition.AuthProviderLocal
}

// LocalSignup creates the first admin, or a normal user, and returns a session token.
func (s *service) LocalSignup(ctx context.Context, req *requests.LocalSignupRequest) (*responses.LocalAuthResponse, error) {
	email, name, err := normalizeLocalIdentity(req.Email, req.Name)
	if err != nil {
		return nil, err
	}
	failKey := localAuthFailKey("signup", email, req.ClientIP)
	if err := s.localAuthBlocked(ctx, failKey); err != nil {
		return nil, err
	}
	if err := validateLocalPassword(req.Password); err != nil {
		_ = s.localAuthFail(ctx, failKey)
		return nil, err
	}

	_, total, err := s.repo.AdminListUsers(ctx, "", 1, 1)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	if total == 0 {
		// The first account becomes the admin. Serialise the empty-table path so two concurrent
		// first sign-ups cannot both see no users and both take the admin role.
		release, err := s.acquireFirstUserLock(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		if _, total, err = s.repo.AdminListUsers(ctx, "", 1, 1); err != nil {
			return nil, fmt.Errorf("list users: %w", err)
		}
	}
	if !s.config.AllowSignup && total > 0 && !s.signupInviteAllows(ctx, email, req.InviteToken) {
		_ = s.localAuthFail(ctx, failKey)
		return nil, backendErrors.NewDomainError(backendErrors.CodeSignupClosed, "Sign-up is closed", http.StatusForbidden, nil)
	}

	existing, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	if existing != nil {
		_ = s.localAuthFail(ctx, failKey)
		return nil, backendErrors.NewDomainError(backendErrors.CodeEmailTaken, "An account with this email already exists", http.StatusConflict, nil)
	}

	hash, err := localauth.HashPassword(req.Password)
	if err != nil {
		return nil, backendErrors.NewDomainError(backendErrors.CodeValidationFailed, err.Error(), http.StatusBadRequest, nil)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate user id: %w", err)
	}
	firstName, lastName := splitLocalName(name)
	role := localUserRole
	if total == 0 {
		role = localAdminRole
	}
	user := &models.User{
		ID:          id.String(),
		Email:       email,
		ClerkUserID: "local:" + id.String(),
		FirstName:   firstName,
		LastName:    lastName,
		Password:    &hash,
		Status:      "ACTIVE",
		Role:        role,
	}

	if _, err := s.registerUser(ctx, user); err != nil {
		return nil, err
	}
	s.localAuthSuccess(ctx, failKey)
	s.auditSelf(ctx, models.EventTypeUserSignup, user.ID, email, req.ClientIP, map[string]interface{}{"role": role})
	if err := s.SendLocalVerifyEmail(ctx, user.ID); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to send verify email after signup")
	}
	return s.issueLocalSession(ctx, user.ID, email, name)
}

// LocalLogin checks the password and returns a session token.
// Unknown, passwordless, deleted and wrong-password accounts all return the same error.
func (s *service) LocalLogin(ctx context.Context, req *requests.LocalLoginRequest) (*responses.LocalAuthResponse, error) {
	email, err := normalizeLocalEmail(req.Email)
	if err != nil {
		return nil, err
	}
	failKey := localAuthFailKey("login", email, req.ClientIP)
	if err := s.localAuthBlocked(ctx, failKey); err != nil {
		return nil, err
	}
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}

	hash := dummyPasswordHash
	if user != nil && user.Password != nil {
		hash = *user.Password
	}
	ok := compareLocalPassword(hash, req.Password)
	if user == nil || user.Password == nil || user.DeletedAt != nil || !ok {
		_ = s.localAuthFail(ctx, failKey)
		s.recordAudit(ctx, models.AuditLog{
			EventType: models.EventTypeUserLoginFailed,
			Status:    models.AuditStatusFailed,
			SourceIP:  stringPtr(req.ClientIP),
			Details:   map[string]interface{}{"email": email},
		})
		return nil, backendErrors.NewDomainError(backendErrors.CodeInvalidCredentials, "Invalid email or password", http.StatusUnauthorized, nil)
	}

	s.localAuthSuccess(ctx, failKey)
	if err := s.repo.UpdateUserLastLogin(ctx, user.ClerkUserID); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to update last login")
	}
	s.auditSelf(ctx, models.EventTypeUserLogin, user.ID, user.Email, req.ClientIP, nil)
	return s.issueLocalSession(ctx, user.ID, user.Email, localDisplayName(user.FirstName, user.LastName))
}

// LocalLogout marks the token id revoked until it would have expired.
func (s *service) LocalLogout(ctx context.Context, token string) error {
	claims, err := localauth.ParseToken(s.config.JWTSecret, token, time.Now())
	if err != nil {
		return backendErrors.NewDomainError(backendErrors.CodeUnauthorized, "Invalid or expired token", http.StatusUnauthorized, nil)
	}
	if s.redisClient == nil {
		return fmt.Errorf("redis client is not configured")
	}
	ttl := time.Until(claims.ExpiresAt)
	if ttl < time.Second {
		ttl = time.Second
	}
	if err := s.redisClient.Set(ctx, localauth.RevokedKey(claims.JTI), "1", ttl); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	disconnectUserStreams(claims.UserID)
	s.auditSelf(ctx, models.EventTypeUserLogout, claims.UserID, "", "", nil)
	return nil
}

// LocalChangePassword sets a new password for a signed-in local user after checking the
// current one. Wrong attempts count against the same per-account limit as login.
// On success every session the user had is ended and a fresh session is returned for the
// caller, so only the device that changed the password stays signed in.
func (s *service) LocalChangePassword(ctx context.Context, userID, currentPassword, newPassword string) (*responses.LocalAuthResponse, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil || user.DeletedAt != nil || user.Password == nil {
		return nil, invalidCredentialsError()
	}
	failKey := localAuthFailKey("change-password", user.Email, clientIPFromContext(ctx))
	if err := s.localAuthBlocked(ctx, failKey); err != nil {
		return nil, err
	}
	if !compareLocalPassword(*user.Password, currentPassword) {
		_ = s.localAuthFail(ctx, failKey)
		return nil, invalidCredentialsError()
	}
	if err := validateLocalPassword(newPassword); err != nil {
		return nil, err
	}
	hash, err := localauth.HashPassword(newPassword)
	if err != nil {
		return nil, backendErrors.NewDomainError(backendErrors.CodeValidationFailed, err.Error(), http.StatusBadRequest, nil)
	}
	if err := s.repo.SetUserPassword(ctx, user.ID, hash); err != nil {
		return nil, fmt.Errorf("set password: %w", err)
	}
	s.localAuthSuccess(ctx, failKey)
	s.auditSelf(ctx, models.EventTypePasswordChanged, user.ID, user.Email, "", nil)
	if err := s.endLocalSessions(ctx, user.ID); err != nil {
		return nil, err
	}
	return s.issueLocalSession(ctx, user.ID, user.Email, localDisplayName(user.FirstName, user.LastName))
}

// SignupOpen reports whether a new visitor may create an account: sign-up is allowed, or
// no account exists yet so the first visitor becomes the admin.
func (s *service) SignupOpen(ctx context.Context) (bool, error) {
	if s.config.AllowSignup {
		return true, nil
	}
	_, total, err := s.repo.AdminListUsers(ctx, "", 1, 1)
	if err != nil {
		return false, fmt.Errorf("list users: %w", err)
	}
	return total == 0, nil
}

func invalidCredentialsError() error {
	return backendErrors.NewDomainError(backendErrors.CodeInvalidCredentials, "Invalid email or password", http.StatusUnauthorized, nil)
}

// issueLocalSession signs a token under the user's current session generation.
func (s *service) issueLocalSession(ctx context.Context, userID, email, name string) (*responses.LocalAuthResponse, error) {
	generation, err := s.sessionGeneration(ctx, userID)
	if err != nil {
		return nil, err
	}
	token, claims, err := localauth.IssueTokenWithGeneration(s.config.JWTSecret, userID, time.Now(), generation)
	if err != nil {
		return nil, fmt.Errorf("issue token: %w", err)
	}
	return &responses.LocalAuthResponse{
		Token:     token,
		ExpiresAt: claims.ExpiresAt.UTC().Format(time.RFC3339),
		User: responses.LocalAuthUser{
			ID:    userID,
			Email: email,
			Name:  name,
		},
	}, nil
}

func normalizeLocalIdentity(email, name string) (string, string, error) {
	email, err := normalizeLocalEmail(email)
	if err != nil {
		return "", "", err
	}
	name = strings.TrimSpace(name)
	runes := utf8.RuneCountInString(name)
	if runes < 1 || runes > 100 {
		return "", "", backendErrors.NewDomainError(backendErrors.CodeValidationFailed, "Name must be between 1 and 100 characters", http.StatusBadRequest, nil)
	}
	return email, name, nil
}

func normalizeLocalEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > 254 {
		return "", backendErrors.NewDomainError(backendErrors.CodeValidationFailed, "Invalid email", http.StatusBadRequest, nil)
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", backendErrors.NewDomainError(backendErrors.CodeValidationFailed, "Invalid email", http.StatusBadRequest, nil)
	}
	return email, nil
}

func validateLocalPassword(password string) error {
	switch {
	case len(password) < localauth.MinPasswordLen:
		return backendErrors.NewDomainError(backendErrors.CodeValidationFailed, fmt.Sprintf("Password must be at least %d characters", localauth.MinPasswordLen), http.StatusBadRequest, nil)
	case len(password) > localauth.MaxPasswordBytes:
		return backendErrors.NewDomainError(backendErrors.CodeValidationFailed, fmt.Sprintf("Password must be at most %d bytes", localauth.MaxPasswordBytes), http.StatusBadRequest, nil)
	default:
		return nil
	}
}

func splitLocalName(name string) (string, string) {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return "", ""
	}
	if len(fields) == 1 {
		return fields[0], ""
	}
	return fields[0], strings.Join(fields[1:], " ")
}

func localDisplayName(first, last string) string {
	return strings.TrimSpace(first + " " + last)
}

// localAuthFailKey is the failure bucket for one email from one client IP.
// Signup and login do not share a bucket. The per-IP limiter is the global guard.
func localAuthFailKey(kind, email, clientIP string) string {
	if clientIP == "" {
		clientIP = "unknown"
	}
	return fmt.Sprintf("auth:fail:%s:%s:%s", kind, email, clientIP)
}

func (s *service) localAuthBlocked(ctx context.Context, key string) error {
	if s.redisClient == nil {
		return nil
	}
	raw, err := s.redisClient.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("auth attempt limit: %w", err)
	}
	n, _ := strconv.Atoi(raw)
	if n >= localAuthEmailAttemptLimit {
		return backendErrors.NewDomainError(backendErrors.CodeRateLimited, "Too many attempts", http.StatusTooManyRequests, nil)
	}
	return nil
}

func (s *service) localAuthFail(ctx context.Context, key string) error {
	if s.redisClient == nil {
		return nil
	}
	if _, err := s.redisClient.IncrExpire(ctx, key, localAuthEmailWindow); err != nil {
		return fmt.Errorf("auth attempt limit: %w", err)
	}
	return nil
}

func (s *service) localAuthSuccess(ctx context.Context, key string) {
	if s.redisClient == nil {
		return
	}
	if err := s.redisClient.Del(ctx, key); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to reset auth failure count")
	}
}

// signupInviteAllows is true when ALLOW_SIGNUP is closed but the caller presents
// a valid local invite token for this email. A bad token is the same closed error.
func (s *service) signupInviteAllows(ctx context.Context, email, token string) bool {
	if !isInviteAcceptanceToken(token) {
		return false
	}
	invite, err := s.repo.GetWorkspaceInviteByAcceptanceTokenHash(ctx, hashInviteAcceptanceToken(token))
	if err != nil || invite == nil {
		return false
	}
	if invite.DeletedAt.Valid || invite.AcceptedAt != nil || time.Now().After(invite.ExpiresAt) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(invite.Email), email)
}
