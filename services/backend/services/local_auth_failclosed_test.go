package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

// flakyRedis is a Redis that fails the operations named in fail. Everything else works.
type flakyRedis struct {
	memRedisClient
	fail map[string]bool
}

var errRedisDown = errors.New("redis down")

func (r *flakyRedis) Exists(ctx context.Context, keys ...string) (int64, error) {
	if r.fail["exists"] {
		return 0, errRedisDown
	}
	return r.memRedisClient.Exists(ctx, keys...)
}

func (r *flakyRedis) Get(ctx context.Context, key string) (string, error) {
	if r.fail["get"] || (r.fail["get-reset-time"] && strings.HasPrefix(key, "auth:sessions-after:")) {
		return "", errRedisDown
	}
	return r.memRedisClient.Get(ctx, key)
}

func (r *flakyRedis) IncrExpire(ctx context.Context, key string, expiration time.Duration) (int64, error) {
	if r.fail["incr"] {
		return 0, errRedisDown
	}
	return r.memRedisClient.IncrExpire(ctx, key, expiration)
}

func newFlakyService(t *testing.T) (*service, *flakyRedis) {
	t.Helper()
	svc, _ := newGenerationService(t)
	flaky := &flakyRedis{memRedisClient: memRedisClient{data: map[string]string{}}, fail: map[string]bool{}}
	svc.redisClient = flaky
	return svc, flaky
}

func TestVerifyLocalToken_FailsClosedWhenRedisIsDown(t *testing.T) {
	ctx := context.Background()
	for _, op := range []string{"exists", "get"} {
		t.Run(op, func(t *testing.T) {
			svc, flaky := newFlakyService(t)
			token := mintSessionToken(t, svc)
			_, err := svc.VerifyLocalToken(ctx, token)
			require.NoError(t, err, "a healthy store accepts the token")

			flaky.fail[op] = true
			_, err = svc.VerifyLocalToken(ctx, token)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrSessionCheckUnavailable)
		})
	}
}

func TestVerifyLocalToken_LegacyTokenFailsClosedWhenResetTimeUnreadable(t *testing.T) {
	svc, flaky := newFlakyService(t)
	legacy, _, err := localauth.IssueToken(svc.config.JWTSecret, "u1", time.Now())
	require.NoError(t, err)
	_, err = svc.VerifyLocalToken(context.Background(), legacy)
	require.NoError(t, err)

	flaky.fail["get-reset-time"] = true
	_, err = svc.VerifyLocalToken(context.Background(), legacy)
	assert.ErrorIs(t, err, ErrSessionCheckUnavailable)
}

func TestVerifyLocalToken_FailsClosedWithoutRedis(t *testing.T) {
	svc, _ := newGenerationService(t)
	token := mintSessionToken(t, svc)
	svc.redisClient = nil

	_, err := svc.VerifyLocalToken(context.Background(), token)
	assert.ErrorIs(t, err, ErrSessionCheckUnavailable)
}

func TestLocalChangePassword_FailsWhenSessionsCannotBeEnded(t *testing.T) {
	svc, flaky := newFlakyService(t)
	flaky.fail["incr"] = true

	_, err := svc.LocalChangePassword(auditCtx("u1"), "u1", "old-password-123", "new-password-123")
	assert.Error(t, err)
}

func TestEndLocalSessions_FailsWithoutRedis(t *testing.T) {
	svc, _ := newGenerationService(t)
	svc.redisClient = nil
	assert.ErrorIs(t, svc.endLocalSessions(context.Background(), "u1"), ErrSessionCheckUnavailable)
}

func TestLocalResetPassword_FailsWhenSessionsCannotBeEnded(t *testing.T) {
	ctx := context.Background()
	pw := "old-password-123"
	user := &models.User{ID: "u1", Email: "ada@example.com", Password: &pw}
	repo := &emailAuthRepo{localAuthRepo: localAuthRepo{users: map[string]*models.User{user.Email: user}}}
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo
	mail := &capturedEmails{}
	svc.eventProducer = mail
	flaky := &flakyRedis{memRedisClient: memRedisClient{data: map[string]string{}}, fail: map[string]bool{"incr": true}}
	svc.redisClient = flaky
	svc.config.EmailProvider = "smtp"
	svc.config.SMTPHost = "smtp.example.com"
	svc.config.SMTPFrom = "noreply@example.com"
	svc.config.AppURL = "https://texau.example.com"

	require.NoError(t, svc.LocalForgotPassword(ctx, user.Email))
	require.Len(t, mail.sent, 1)

	err := svc.LocalResetPassword(ctx, linkToken(t, mail.sent[0].Text), "new-password-123")
	assert.Error(t, err, "a reset that cannot end old sessions must not report success")
}
