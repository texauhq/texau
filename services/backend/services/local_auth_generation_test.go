package services

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

func newGenerationService(t *testing.T) (*service, *auditedAuthRepo) {
	t.Helper()
	hash, err := localauth.HashPassword("old-password-123")
	require.NoError(t, err)
	svc, repo := newAuditedAuthService(t)
	repo.users = map[string]*models.User{"ada@x.io": {ID: "u1", Email: "ada@x.io", Password: &hash}}
	return svc, repo
}

func mintSessionToken(t *testing.T, svc *service) string {
	t.Helper()
	session, err := svc.issueLocalSession(context.Background(), "u1", "ada@x.io", "Ada")
	require.NoError(t, err)
	return session.Token
}

func TestSessionGeneration_TokenIssuedBeforeEndIsRejectedInTheSameInstant(t *testing.T) {
	svc, _ := newGenerationService(t)
	ctx := context.Background()
	before := mintSessionToken(t, svc)

	require.NoError(t, svc.endLocalSessions(ctx, "u1"))
	after := mintSessionToken(t, svc)

	_, err := svc.VerifyLocalToken(ctx, before)
	assert.Error(t, err, "a token minted before the event is rejected even in the same second")
	userID, err := svc.VerifyLocalToken(ctx, after)
	require.NoError(t, err)
	assert.Equal(t, "u1", userID)
}

func TestSessionGeneration_ChangePasswordKeepsOnlyTheReturnedToken(t *testing.T) {
	svc, _ := newGenerationService(t)
	ctx := auditCtx("u1")
	caller := mintSessionToken(t, svc)
	other := mintSessionToken(t, svc)

	session, err := svc.LocalChangePassword(ctx, "u1", "old-password-123", "new-password-123")
	require.NoError(t, err)

	_, err = svc.VerifyLocalToken(ctx, other)
	assert.Error(t, err)
	_, err = svc.VerifyLocalToken(ctx, caller)
	assert.Error(t, err)
	_, err = svc.VerifyLocalToken(ctx, session.Token)
	assert.NoError(t, err)
}

func TestSessionGeneration_LegacyTokenWorksUntilTheNextEnd(t *testing.T) {
	svc, _ := newGenerationService(t)
	ctx := context.Background()
	legacy, _, err := localauth.IssueToken(svc.config.JWTSecret, "u1", time.Now())
	require.NoError(t, err)

	_, err = svc.VerifyLocalToken(ctx, legacy)
	require.NoError(t, err, "a token without the claim keeps working before any end event")

	require.NoError(t, svc.endLocalSessions(ctx, "u1"))

	_, err = svc.VerifyLocalToken(ctx, legacy)
	assert.Error(t, err, "and is rejected after one, even issued in the same second")
}

func TestSessionGeneration_LogoutOfOneTokenLeavesAnotherValid(t *testing.T) {
	svc, _ := newGenerationService(t)
	ctx := context.Background()
	first := mintSessionToken(t, svc)
	second := mintSessionToken(t, svc)

	require.NoError(t, svc.LocalLogout(ctx, first))

	_, err := svc.VerifyLocalToken(ctx, first)
	assert.Error(t, err)
	_, err = svc.VerifyLocalToken(ctx, second)
	assert.NoError(t, err)
}

func TestSessionGeneration_ConcurrentEndsLoseNoGeneration(t *testing.T) {
	svc, _ := newGenerationService(t)
	ctx := context.Background()
	const ends = 20

	var wg sync.WaitGroup
	for i := 0; i < ends; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.NoError(t, svc.endLocalSessions(ctx, "u1"))
		}()
	}
	wg.Wait()

	raw, err := svc.redisClient.Get(ctx, sessionGenerationKey("u1"))
	require.NoError(t, err)
	assert.Equal(t, "20", raw)
}
