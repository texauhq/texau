package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

func newEmailTokenService(t *testing.T) (*service, *emailAuthRepo, *capturedEmails, *models.User) {
	t.Helper()
	pw := "old-password-123"
	user := &models.User{ID: "u1", Email: "ada@example.com", Password: &pw}
	repo := &emailAuthRepo{localAuthRepo: localAuthRepo{users: map[string]*models.User{user.Email: user}}}
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo
	mail := &capturedEmails{}
	svc.eventProducer = mail
	svc.redisClient = &memRedisClient{data: map[string]string{}}
	svc.config.EmailProvider = "smtp"
	svc.config.SMTPHost = "smtp.example.com"
	svc.config.SMTPFrom = "noreply@example.com"
	svc.config.AppURL = "https://texau.example.com"
	return svc, repo, mail, user
}

func TestEmailTokens_ResetLinkRejectedAfterEmailChange(t *testing.T) {
	svc, repo, mail, user := newEmailTokenService(t)
	ctx := context.Background()
	require.NoError(t, svc.LocalForgotPassword(ctx, user.Email))
	reset := linkToken(t, mail.sent[0].Text)

	user.Email = "new@example.com"

	assert.Error(t, svc.LocalResetPassword(ctx, reset, "new-password-123"), "a link issued for the old address must not reset the account")
	assert.Empty(t, repo.passwordSet)
}

func TestEmailTokens_VerifyLinkRejectedAfterEmailChange(t *testing.T) {
	svc, repo, mail, user := newEmailTokenService(t)
	ctx := context.Background()
	require.NoError(t, svc.SendLocalVerifyEmail(ctx, user.ID))
	verify := linkToken(t, mail.sent[0].Text)

	user.Email = "attacker@example.com"

	assert.Error(t, svc.LocalVerifyEmail(ctx, verify), "a verify link must not verify a different address")
	assert.Nil(t, repo.verifiedAt)
}

func TestEmailTokens_NewResetLinkReplacesTheOldOne(t *testing.T) {
	svc, _, mail, user := newEmailTokenService(t)
	ctx := context.Background()
	require.NoError(t, svc.LocalForgotPassword(ctx, user.Email))
	require.NoError(t, svc.LocalForgotPassword(ctx, user.Email))
	require.Len(t, mail.sent, 2)

	assert.Error(t, svc.LocalResetPassword(ctx, linkToken(t, mail.sent[0].Text), "new-password-123"))
	assert.NoError(t, svc.LocalResetPassword(ctx, linkToken(t, mail.sent[1].Text), "new-password-123"))
}

func TestEmailTokens_PasswordChangeDeletesOutstandingLinks(t *testing.T) {
	svc, repo, mail, user := newEmailTokenService(t)
	hash, err := localauthHash("old-password-123")
	require.NoError(t, err)
	user.Password = &hash
	ctx := context.Background()
	require.NoError(t, svc.LocalForgotPassword(ctx, user.Email))
	require.NoError(t, svc.SendLocalVerifyEmail(ctx, user.ID))
	require.Len(t, mail.sent, 2)
	reset, verify := linkToken(t, mail.sent[0].Text), linkToken(t, mail.sent[1].Text)

	_, err = svc.LocalChangePassword(ctx, user.ID, "old-password-123", "changed-password-123")
	require.NoError(t, err)

	repo.passwordSet = ""
	assert.Error(t, svc.LocalResetPassword(ctx, reset, "attacker-password-123"), "a reset link issued before the change is dead")
	assert.Empty(t, repo.passwordSet)
	assert.Error(t, svc.LocalVerifyEmail(ctx, verify), "a verify link issued before the change is dead")
}

func localauthHash(password string) (string, error) { return localauth.HashPassword(password) }
