package data

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetTexauProviderApiKey_OnlyActiveProviderRows(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()
	orgID, wsID, pkgID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, db.Exec(`SET LOCAL session_replication_role = replica`).Error)
	insert := func(active, provider bool) string {
		id := uuid.NewString()
		require.NoError(t, db.Exec(`INSERT INTO "OrganizationApiKey" (id, "organizationId", "packageId", "workspaceId", "keyName", "isActive", "isTexauProvider", "updatedAt")
			VALUES (?, ?, ?, ?, 'k', ?, ?, now())`, id, orgID, pkgID, wsID, active, provider).Error)
		return id
	}
	insert(false, true)
	insert(true, false)

	_, err := repo.GetTexauProviderApiKey(ctx, wsID, pkgID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	want := insert(true, true)
	key, err := repo.GetTexauProviderApiKey(ctx, wsID, pkgID)
	require.NoError(t, err)
	assert.Equal(t, want, key.ID)

	row, err := repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, want, wsID)
	require.NoError(t, err)
	assert.True(t, row.IsTexauProvider)
}

func TestGetWorkspaceApiKeyByIDAndWorkspace_NotFoundIsDistinct(t *testing.T) {
	repo := newTestRepo(openTestDB(t))
	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		_, err := repo.GetWorkspaceApiKeyByIDAndWorkspace(context.Background(), id, uuid.NewString())
		require.ErrorIs(t, err, gorm.ErrRecordNotFound, id)
	}
}

func TestClonedColumnAccountID(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()
	require.NoError(t, db.Exec(`SET LOCAL session_replication_role = replica`).Error)
	texauWS, customerWS, pkgID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	insert := func(ws, status string, provider bool) string {
		id := uuid.NewString()
		require.NoError(t, db.Exec(`INSERT INTO "OrganizationApiKey" (id, "organizationId", "packageId", "workspaceId", "keyName", "isActive", "isTexauProvider", "verificationStatus", "updatedAt")
			VALUES (?, ?, ?, ?, 'k', true, ?, ?, now())`, id, uuid.NewString(), pkgID, ws, provider, status).Error)
		return id
	}
	account := func(ws string) string {
		id, err := repo.clonedColumnAccountID(ctx, ws, texauWS, pkgID)
		require.NoError(t, err)
		return id
	}

	plain := insert(texauWS, "pending", false)
	assert.Empty(t, account(customerWS), "a key TexAu does not provide is not bound")
	assert.Equal(t, plain, account(texauWS), "the system workspace uses its own key, as a self-hosted install may")

	provider := insert(texauWS, "verified", true)
	assert.Equal(t, provider, account(customerWS))
	insert(customerWS, "verified", false)
	assert.Equal(t, provider, account(customerWS), "the workspace's own key is not used")
}
