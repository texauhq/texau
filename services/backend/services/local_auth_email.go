package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
	tablesse "github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

// Email-backed local auth: forgot/reset password and verify email.
// Tokens live in Redis under a SHA-256 of the token, so a Redis dump does not hand out links.

const (
	resetTokenTTL  = 30 * time.Minute
	verifyTokenTTL = 24 * time.Hour
)

func resetKey(hash string) string  { return "auth:reset:" + hash }
func verifyKey(hash string) string { return "auth:verify:" + hash }

// resetPendingKey and verifyPendingKey point from a user to the hash of that user's one
// outstanding reset or verify token, so the token can be deleted without knowing its value.
func resetPendingKey(userID string) string  { return "auth:reset-pending:" + userID }
func verifyPendingKey(userID string) string { return "auth:verify-pending:" + userID }
func sessionsAfterKey(userID string) string { return "auth:sessions-after:" + userID }

// sessionGenerationKey holds the user's session generation counter.
func sessionGenerationKey(userID string) string { return "auth:session-gen:" + userID }

// sessionGenerationTTL is the lifetime of the generation counter. It must outlive every token
// it has revoked: an expired counter reads as generation 0 and would accept those tokens again.
// A century is longer than any deployment, so the key is effectively permanent.
const sessionGenerationTTL = 100 * 365 * 24 * time.Hour

func newEmailToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = hex.EncodeToString(b)
	return token, hashEmailToken(token), nil
}

func hashEmailToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// emailTokenSeparator splits a stored token value into the user id and the email it was issued
// for. User ids are UUIDs and never contain it, so everything after the first one is the email.
const emailTokenSeparator = "|"

// storeEmailToken saves a one-time token for userID bound to email, and drops that user's
// previous outstanding token of the same kind so only the newest link works.
func (s *service) storeEmailToken(ctx context.Context, tokenKey func(string) string, pendingKey func(string) string, hash, userID, email string, ttl time.Duration) error {
	if err := s.dropPendingEmailToken(ctx, tokenKey, pendingKey, userID); err != nil {
		return err
	}
	if err := s.redisClient.Set(ctx, tokenKey(hash), userID+emailTokenSeparator+email, ttl); err != nil {
		return fmt.Errorf("store token: %w", err)
	}
	if err := s.redisClient.Set(ctx, pendingKey(userID), hash, ttl); err != nil {
		return fmt.Errorf("store pending token: %w", err)
	}
	return nil
}

func (s *service) dropPendingEmailToken(ctx context.Context, tokenKey func(string) string, pendingKey func(string) string, userID string) error {
	pending, err := s.redisClient.Get(ctx, pendingKey(userID))
	if err != nil {
		return fmt.Errorf("read pending token: %w", err)
	}
	if pending == "" {
		return nil
	}
	if err := s.redisClient.Del(ctx, tokenKey(pending), pendingKey(userID)); err != nil {
		return fmt.Errorf("delete pending token: %w", err)
	}
	return nil
}

// revokeEmailTokens deletes the user's outstanding reset and verify links. It runs when the
// password or the email changes, so a link issued before the change cannot be used after it.
func (s *service) revokeEmailTokens(ctx context.Context, userID string) error {
	if err := s.dropPendingEmailToken(ctx, resetKey, resetPendingKey, userID); err != nil {
		return err
	}
	return s.dropPendingEmailToken(ctx, verifyKey, verifyPendingKey, userID)
}

func (s *service) emailOff() error {
	if s.config.EmailConfigured() && s.redisClient != nil {
		return nil
	}
	return backendErrors.NewDomainError(backendErrors.CodeFeatureNotAvailable, "Email is not set up on this server", http.StatusNotImplemented, nil)
}

func (s *service) appLink(path, token string) string {
	base := strings.TrimRight(s.config.AppURL, "/")
	if base == "" {
		base = strings.TrimRight(s.config.FrontendURL, "/")
	}
	return base + path + "?token=" + url.QueryEscape(token)
}

func (s *service) sendLinkEmail(ctx context.Context, to, subject, intro, label, link string) error {
	body := fmt.Sprintf(
		`<p>%s</p><p><a href="%s">%s</a></p><p>If you did not ask for this, ignore this email.</p>`,
		html.EscapeString(intro), html.EscapeString(link), html.EscapeString(label),
	)
	return s.publishEmail(ctx, events.SendEmailPayload{
		To:      to,
		Subject: subject,
		HTML:    body,
		Text:    intro + "\n\n" + link + "\n\nIf you did not ask for this, ignore this email.",
		Meta:    events.EmailMeta{IdempotencyKey: subject + ":" + hashEmailToken(link)},
	})
}

// LocalForgotPassword emails a reset link. It answers the same whether or not the account exists.
func (s *service) LocalForgotPassword(ctx context.Context, rawEmail string) error {
	if err := s.emailOff(); err != nil {
		return err
	}
	email, err := normalizeLocalEmail(rawEmail)
	if err != nil {
		return err
	}
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil || user == nil || user.Password == nil {
		return nil
	}
	s.auditSelf(ctx, models.EventTypePasswordResetRequested, user.ID, user.Email, "", nil)
	if err := s.sendLocalResetLink(ctx, user.ID, user.Email); err != nil {
		if errors.Is(err, errSendResetEmail) {
			// Same answer as a missing account: the caller learns nothing from a send failure.
			s.logger.WithError(ctx, err).Error("Failed to send password reset email")
			return nil
		}
		return err
	}
	return nil
}

// errSendResetEmail marks a reset link that was stored but could not be emailed.
var errSendResetEmail = errors.New("send reset email")

// sendLocalResetLink stores a one-time reset token for the user and emails the link.
// The caller checks emailOff first. A send failure wraps errSendResetEmail.
func (s *service) sendLocalResetLink(ctx context.Context, userID, email string) error {
	token, hash, err := newEmailToken()
	if err != nil {
		return fmt.Errorf("reset token: %w", err)
	}
	if err := s.storeEmailToken(ctx, resetKey, resetPendingKey, hash, userID, email, resetTokenTTL); err != nil {
		return fmt.Errorf("store reset token: %w", err)
	}
	if err := s.sendLinkEmail(ctx, email, "Reset your TexAu password",
		"Someone asked to reset your TexAu password. The link works once and expires in 30 minutes.",
		"Reset password", s.appLink("/reset-password", token)); err != nil {
		return fmt.Errorf("%w: %w", errSendResetEmail, err)
	}
	return nil
}

// LocalResetPassword sets a new password from a reset token and signs out every existing session.
func (s *service) LocalResetPassword(ctx context.Context, token, password string) error {
	if err := s.emailOff(); err != nil {
		return err
	}
	if err := validateLocalPassword(password); err != nil {
		return err
	}
	user, err := s.takeEmailTokenUser(ctx, resetKey(hashEmailToken(token)))
	if err != nil {
		return err
	}
	userID := user.ID
	hash, err := localauth.HashPassword(password)
	if err != nil {
		return backendErrors.NewDomainError(backendErrors.CodeValidationFailed, err.Error(), http.StatusBadRequest, nil)
	}
	if err := s.repo.SetUserPassword(ctx, userID, hash); err != nil {
		return err
	}
	if err := s.endLocalSessions(ctx, userID); err != nil {
		return err
	}
	s.auditSelf(ctx, models.EventTypePasswordResetCompleted, userID, "", "", nil)
	return nil
}

// endLocalSessions makes every token issued before this call stop working by raising the
// user's session generation; tokens carry the generation they were issued under. The increment
// is atomic, so concurrent calls each raise it. It also deletes the user's outstanding reset and
// verify links, because every caller is a password change. It fails when either cannot be done,
// so a password change never reports success while old sessions or links stay valid.
func (s *service) endLocalSessions(ctx context.Context, userID string) error {
	if s.redisClient == nil {
		return fmt.Errorf("end sessions: %w: redis is not configured", ErrSessionCheckUnavailable)
	}
	if _, err := s.redisClient.IncrExpire(ctx, sessionGenerationKey(userID), sessionGenerationTTL); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}
	if err := s.revokeEmailTokens(ctx, userID); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}
	// Streams opened with the old session must not outlive it.
	disconnectUserStreams(userID)
	return nil
}

// disconnectUserStreams closes the user's live SSE streams on this process.
func disconnectUserStreams(userID string) {
	tablesse.Disconnect(userID, "")
	notifsse.DisconnectUser(userID)
}

// sessionGeneration returns the user's current session generation, 0 if none was ever raised
// or there is no Redis.
func (s *service) sessionGeneration(ctx context.Context, userID string) (int64, error) {
	if s.redisClient == nil {
		return 0, nil
	}
	raw, err := s.redisClient.Get(ctx, sessionGenerationKey(userID))
	if err != nil {
		return 0, fmt.Errorf("read session generation: %w", err)
	}
	if raw == "" {
		return 0, nil
	}
	generation, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse session generation: %w", err)
	}
	return generation, nil
}

// SendLocalVerifyEmail emails a verify link. A no-op when email is off or the address is verified.
func (s *service) SendLocalVerifyEmail(ctx context.Context, userID string) error {
	if s.emailOff() != nil {
		return nil
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil || user == nil || user.EmailVerifiedAt != nil {
		return err
	}
	token, hash, err := newEmailToken()
	if err != nil {
		return fmt.Errorf("verify token: %w", err)
	}
	if err := s.storeEmailToken(ctx, verifyKey, verifyPendingKey, hash, user.ID, user.Email, verifyTokenTTL); err != nil {
		return fmt.Errorf("store verify token: %w", err)
	}
	return s.sendLinkEmail(ctx, user.Email, "Verify your TexAu email",
		"Confirm this is your email address. The link expires in 24 hours.",
		"Verify email", s.appLink("/verify-email", token))
}

// LocalVerifyEmail marks the address verified from a verify token.
func (s *service) LocalVerifyEmail(ctx context.Context, token string) error {
	if err := s.emailOff(); err != nil {
		return err
	}
	user, err := s.takeEmailTokenUser(ctx, verifyKey(hashEmailToken(token)))
	if err != nil {
		return err
	}
	if err := s.repo.MarkUserEmailVerified(ctx, user.ID, time.Now()); err != nil {
		return err
	}
	s.auditSelf(ctx, models.EventTypeEmailVerified, user.ID, "", "", nil)
	return nil
}

// takeEmailTokenUser reads and deletes a one-time token in one atomic step, so a link cannot be
// used twice, then returns the user it was issued for. The token is rejected, like a missing
// one, when the user no longer exists or no longer has the email it was issued for. Both are a 400.
func (s *service) takeEmailTokenUser(ctx context.Context, key string) (*models.User, error) {
	value, err := s.redisClient.GetDel(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("use token: %w", err)
	}
	invalid := backendErrors.NewDomainError(backendErrors.CodeInvalidInput, "This link is invalid or has expired", http.StatusBadRequest, nil)
	userID, email, found := strings.Cut(value, emailTokenSeparator)
	if !found || userID == "" || email == "" {
		return nil, invalid
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load token user: %w", err)
	}
	if user == nil || !strings.EqualFold(user.Email, email) {
		return nil, invalid
	}
	return user, nil
}

// sessionEndedByReset is true when a token without a generation claim was issued before a
// password reset recorded by an earlier version, which stored a time instead of a generation.
// A store or parse error is returned so the caller rejects the token.
func (s *service) sessionEndedByReset(ctx context.Context, claims localauth.Claims) (bool, error) {
	raw, err := s.redisClient.Get(ctx, sessionsAfterKey(claims.UserID))
	if err != nil {
		return false, fmt.Errorf("read session reset time: %w", err)
	}
	if raw == "" {
		return false, nil
	}
	after, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return false, fmt.Errorf("parse session reset time: %w", err)
	}
	issued := claims.ExpiresAt.Add(-localauth.TokenTTL).Unix()
	return issued < after, nil
}
