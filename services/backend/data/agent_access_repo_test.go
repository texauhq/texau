package data

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// seedAgentOwner inserts an organization, a workspace and a user; the transaction rollback removes them.
func seedAgentOwner(t *testing.T, db *gorm.DB) (userID, workspaceID string) {
	t.Helper()
	orgID := uuid.NewString()
	workspaceID, userID = uuid.NewString(), uuid.NewString()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO "Organization" (id, name, slug, "updatedAt") VALUES (?, 'test', ?, now())`, []any{orgID, "test-" + orgID}},
		{`INSERT INTO "Workspace" (id, name, "orgId", "updatedAt") VALUES (?, 'test', ?, now())`, []any{workspaceID, orgID}},
		{`INSERT INTO "User" (id, email, "clerkUserId", "firstName", "lastName", "updatedAt") VALUES (?, ?, ?, 'a', 'b', now())`, []any{userID, userID + "@example.com", "local_" + userID}},
	} {
		require.NoError(t, db.Exec(q.sql, q.args...).Error, q.sql)
	}
	return userID, workspaceID
}

func newPersonalToken(userID, workspaceID string, expiresAt time.Time) (*models.AgentGrant, *models.AgentToken) {
	grant := &models.AgentGrant{
		ID: uuid.NewString(), UserID: userID, WorkspaceID: workspaceID, ClientName: "laptop",
		ClientKind: models.AgentClientKindPersonal, Scopes: pq.StringArray{"tables:read"}, ExpiresAt: &expiresAt,
	}
	token := &models.AgentToken{ID: uuid.NewString(), Kind: models.AgentTokenKindPersonal, TokenHash: uuid.NewString(), ExpiresAt: expiresAt}
	return grant, token
}

func TestAgentAccessRepository_CreateLookupRevokeTouch(t *testing.T) {
	db := openTestDB(t)
	repo := NewAgentAccessRepository(db)
	ctx := context.Background()
	now := time.Now().UTC()
	userID, workspaceID := seedAgentOwner(t, db)

	grant, token := newPersonalToken(userID, workspaceID, now.Add(24*time.Hour))
	require.NoError(t, repo.CreatePersonalToken(ctx, grant, token, 20, now))

	got, err := repo.GetTokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, grant.ID, got.Grant.ID)
	assert.Equal(t, pq.StringArray{"tables:read"}, got.Grant.Scopes)

	missing, err := repo.GetTokenByHash(ctx, "no-such-hash")
	require.NoError(t, err)
	assert.Nil(t, missing)

	first, err := repo.TouchTokenUsage(ctx, token.ID, grant.ID, "127.0.0.1", now)
	require.NoError(t, err)
	assert.True(t, first)
	first, err = repo.TouchTokenUsage(ctx, token.ID, grant.ID, "127.0.0.2", now.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, first)

	live, err := repo.IsGrantLive(ctx, grant.ID, now)
	require.NoError(t, err)
	assert.True(t, live)

	ok, err := repo.RevokeGrant(ctx, grant.ID, userID, "user_revoked", now)
	require.NoError(t, err)
	assert.True(t, ok)
	live, err = repo.IsGrantLive(ctx, grant.ID, now)
	require.NoError(t, err)
	assert.False(t, live, "a revoked grant is not live")
	ok, err = repo.RevokeGrant(ctx, grant.ID, userID, "user_revoked", now)
	require.NoError(t, err)
	assert.False(t, ok, "a second revoke changes nothing")

	list, err := repo.ListPersonalTokensByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.NotNil(t, list[0].Grant.RevokedAt)
	assert.Equal(t, "127.0.0.2", *list[0].Token.LastUsedIP)
}

func TestAgentAccessRepository_LiveLimit(t *testing.T) {
	db := openTestDB(t)
	repo := NewAgentAccessRepository(db)
	ctx := context.Background()
	now := time.Now().UTC()
	userID, workspaceID := seedAgentOwner(t, db)

	// An expired grant does not count against the limit.
	expired, expiredTok := newPersonalToken(userID, workspaceID, now.Add(-time.Hour))
	require.NoError(t, db.Create(expired).Error)
	expiredTok.GrantID = expired.ID
	require.NoError(t, db.Create(expiredTok).Error)

	var first *models.AgentGrant
	for i := 0; i < 2; i++ {
		g, tok := newPersonalToken(userID, workspaceID, now.Add(time.Hour))
		require.NoError(t, repo.CreatePersonalToken(ctx, g, tok, 2, now))
		if first == nil {
			first = g
		}
	}
	g, tok := newPersonalToken(userID, workspaceID, now.Add(time.Hour))
	assert.ErrorIs(t, repo.CreatePersonalToken(ctx, g, tok, 2, now), ErrAgentTokenLimit)

	// A revoked grant frees its slot.
	_, err := repo.RevokeGrant(ctx, first.ID, userID, "user_revoked", now)
	require.NoError(t, err)
	require.NoError(t, repo.CreatePersonalToken(ctx, g, tok, 2, now))

	list, err := repo.ListPersonalTokensByWorkspace(ctx, workspaceID)
	require.NoError(t, err)
	assert.Len(t, list, 4)
}

// Migration 0036: the constraints the service relies on hold in the schema itself.
func TestAgentAccessMigration_ConstraintsAndCascades(t *testing.T) {
	db := openTestDB(t)
	repo := NewAgentAccessRepository(db)
	ctx := context.Background()
	now := time.Now().UTC()
	userID, workspaceID := seedAgentOwner(t, db)

	grant, token := newPersonalToken(userID, workspaceID, now.Add(time.Hour))
	require.NoError(t, repo.CreatePersonalToken(ctx, grant, token, 20, now))

	// Token hashes are unique, and kinds and client kinds are a closed set. Each failing
	// statement runs in a savepoint so the test transaction stays usable.
	refused := func(name, sql string, args ...any) {
		t.Helper()
		sp := "sp_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
		require.NoError(t, db.Exec("SAVEPOINT "+sp).Error)
		assert.Error(t, db.Exec(sql, args...).Error, name)
		require.NoError(t, db.Exec("ROLLBACK TO SAVEPOINT "+sp).Error)
	}
	refused("duplicate token hash", `INSERT INTO "AgentToken" (id, "grantId", kind, "tokenHash", "expiresAt") VALUES (?, ?, 'personal', ?, now())`,
		uuid.NewString(), grant.ID, token.TokenHash)
	refused("unknown token kind", `INSERT INTO "AgentToken" (id, "grantId", kind, "tokenHash", "expiresAt") VALUES (?, ?, 'other', ?, now())`,
		uuid.NewString(), grant.ID, uuid.NewString())
	refused("unknown client kind", `INSERT INTO "AgentGrant" (id, "userId", "workspaceId", "clientName", "clientKind") VALUES (?, ?, ?, 'x', 'other')`,
		uuid.NewString(), userID, workspaceID)

	// Deleting the user removes the grant and its tokens: nothing is left to authenticate.
	require.NoError(t, db.Exec(`DELETE FROM "User" WHERE id = ?`, userID).Error)
	got, err := repo.GetTokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	assert.Nil(t, got)
	live, err := repo.IsGrantLive(ctx, grant.ID, now)
	require.NoError(t, err)
	assert.False(t, live)
}
