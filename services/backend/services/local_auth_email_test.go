package services

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

type emailAuthRepo struct {
	localAuthRepo
	passwordSet string
	verifiedAt  *time.Time
}

func (r *emailAuthRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	for _, u := range r.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, nil
}

func (r *emailAuthRepo) SetUserPassword(ctx context.Context, userID, hash string) error {
	r.passwordSet = hash
	return nil
}

func (r *emailAuthRepo) MarkUserEmailVerified(ctx context.Context, userID string, at time.Time) error {
	r.verifiedAt = &at
	return nil
}

type capturedEmails struct {
	stubEventProducer
	sent []*events.SendEmailPayload
}

func (c *capturedEmails) PublishSendEmail(_ context.Context, p *events.SendEmailPayload) error {
	c.sent = append(c.sent, p)
	return nil
}

func linkToken(t *testing.T, text string) string {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "http") {
			u, err := url.Parse(line)
			require.NoError(t, err)
			return u.Query().Get("token")
		}
	}
	t.Fatal("no link in email")
	return ""
}

func TestLocalEmailAuth_ForgotResetVerify(t *testing.T) {
	ctx := context.Background()
	pw := "old-password-123"
	user := &models.User{ID: "u1", Email: "ada@example.com", Password: &pw}
	repo := &emailAuthRepo{localAuthRepo: localAuthRepo{users: map[string]*models.User{user.Email: user}}}
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo
	mail := &capturedEmails{}
	svc.eventProducer = mail
	svc.redisClient = &memRedisClient{data: map[string]string{}}

	// Email off: forgot is refused, verify mail is silently skipped.
	require.Error(t, svc.LocalForgotPassword(ctx, user.Email))
	require.NoError(t, svc.SendLocalVerifyEmail(ctx, user.ID))
	assert.Empty(t, mail.sent)

	svc.config.EmailProvider = "smtp"
	svc.config.SMTPHost = "smtp.example.com"
	svc.config.SMTPFrom = "noreply@example.com"
	svc.config.AppURL = "https://texau.example.com"

	// Unknown email answers ok and sends nothing.
	require.NoError(t, svc.LocalForgotPassword(ctx, "nobody@example.com"))
	assert.Empty(t, mail.sent)

	oldToken, _, err := localauth.IssueToken(svc.config.JWTSecret, user.ID, time.Now().Add(-time.Minute))
	require.NoError(t, err)
	_, err = svc.VerifyLocalToken(ctx, oldToken)
	require.NoError(t, err)

	require.NoError(t, svc.LocalForgotPassword(ctx, "ADA@example.com "))
	require.Len(t, mail.sent, 1)
	assert.Contains(t, mail.sent[0].Text, "https://texau.example.com/reset-password?token=")
	reset := linkToken(t, mail.sent[0].Text)

	require.Error(t, svc.LocalResetPassword(ctx, "wrong", "new-password-123"))
	require.Error(t, svc.LocalResetPassword(ctx, reset, "short"))
	require.NoError(t, svc.LocalResetPassword(ctx, reset, "new-password-123"))
	assert.True(t, localauth.CheckPassword(repo.passwordSet, "new-password-123"))
	require.Error(t, svc.LocalResetPassword(ctx, reset, "new-password-123"), "a reset link works once")

	_, err = svc.VerifyLocalToken(ctx, oldToken)
	require.Error(t, err, "sessions from before the reset end")

	require.NoError(t, svc.SendLocalVerifyEmail(ctx, user.ID))
	require.Len(t, mail.sent, 2)
	verify := linkToken(t, mail.sent[1].Text)
	require.NoError(t, svc.LocalVerifyEmail(ctx, verify))
	assert.NotNil(t, repo.verifiedAt)
	require.Error(t, svc.LocalVerifyEmail(ctx, verify), "a verify link works once")
}
