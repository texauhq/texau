package engines

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	credsWorkspaceA  = "11111111-1111-1111-1111-111111111111"
	credsWorkspaceB  = "22222222-2222-2222-2222-222222222222"
	credsPlatformWS  = "99999999-9999-9999-9999-999999999999"
	credsAccountInA  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	credsAPIKeyValue = "sk-test-value"
)

// secretsStub returns a plain API key and counts how often a secret is read, so a test
// can prove a rejected connection never reached Secrets Manager.
type secretsStub struct{ gets int }

func (s *secretsStub) Get(context.Context, string, string) (interface{}, error) {
	s.gets++
	return credsAPIKeyValue, nil
}
func (s *secretsStub) Update(context.Context, string, string, interface{}) error { return nil }
func (s *secretsStub) DeleteKey(context.Context, string, string) error           { return nil }
func (s *secretsStub) DeleteWorkspaceKeys(context.Context, string, string) error { return nil }
func (s *secretsStub) DeleteSecret(context.Context, string, int64) error         { return nil }
func (s *secretsStub) List(context.Context, ...string) ([]secretsmanager.SecretMetadata, error) {
	return nil, nil
}

func newCredentialsHelperForTest(t *testing.T, key *entities.OrganizationApiKey) (*CredentialsHelper, *secretsStub) {
	t.Helper()
	dm := mocks.NewMockDataManager(t)
	dm.EXPECT().GetOrganizationApiKeyByID(context.Background(), credsAccountInA).Return(key, nil)
	secrets := &secretsStub{}
	h := NewCredentialsHelper(dm, secrets, clients.NewLogger(&entities.Config{LogLevel: "error"}), nil)
	h.platformWorkspaceID = credsPlatformWS
	return h, secrets
}

func credsKey(workspaceID *string) *entities.OrganizationApiKey {
	ref := "workspace/provider"
	return &entities.OrganizationApiKey{
		ID:                      credsAccountInA,
		OrganizationID:          "org-a",
		IsActive:                true,
		WorkspaceID:             workspaceID,
		ExternalSecretReference: &ref,
	}
}

var apiKeyAuthConfig = map[string]interface{}{
	"type":   "api_key",
	"fields": []interface{}{map[string]interface{}{"name": "X-Api-Key"}},
}

func TestGetCredentials_RejectsConnectionFromAnotherWorkspace(t *testing.T) {
	ws := credsWorkspaceA
	h, secrets := newCredentialsHelperForTest(t, credsKey(&ws))

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceB, credsAccountInA, "", "api_key", apiKeyAuthConfig)

	require.Error(t, err)
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets, "the secret of another workspace's connection must not be read")
}

func TestGetCredentials_RejectsConnectionWithoutWorkspace(t *testing.T) {
	h, secrets := newCredentialsHelperForTest(t, credsKey(nil))

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "api_key", apiKeyAuthConfig)

	require.Error(t, err)
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets)
}

func TestGetCredentials_RejectsEmptyExecutingWorkspace(t *testing.T) {
	ws := credsWorkspaceA
	h, secrets := newCredentialsHelperForTest(t, credsKey(&ws))

	_, err := h.GetCredentials(context.Background(), "", credsAccountInA, "", "api_key", apiKeyAuthConfig)

	require.Error(t, err)
	assert.Zero(t, secrets.gets)
}

func TestGetCredentials_AllowsOwnWorkspaceConnection(t *testing.T) {
	ws := credsWorkspaceA
	h, _ := newCredentialsHelperForTest(t, credsKey(&ws))

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "api_key", apiKeyAuthConfig)

	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"X-Api-Key": credsAPIKeyValue}, creds)
}

func TestGetCredentials_AllowsPlatformProvidedConnection(t *testing.T) {
	ws := credsPlatformWS
	key := credsKey(&ws)
	key.IsTexauProvider = true
	h, secrets := newCredentialsHelperForTest(t, key)

	_, err := h.GetCredentials(context.Background(), credsWorkspaceB, credsAccountInA, "", "api_key", apiKeyAuthConfig)
	require.Error(t, err)
	assert.Zero(t, secrets.gets)

	h, _ = newCredentialsHelperForTest(t, key)
	h.platformProvidersEnabled = true
	creds, err := h.GetCredentials(context.Background(), credsWorkspaceB, credsAccountInA, "", "api_key", apiKeyAuthConfig)

	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"X-Api-Key": credsAPIKeyValue}, creds)
}

func composioKey(workspaceID *string, authConfigJSON string) *entities.OrganizationApiKey {
	var authCfg *string
	if authConfigJSON != "" {
		cfg := authConfigJSON
		authCfg = &cfg
	}
	return &entities.OrganizationApiKey{
		ID:                      credsAccountInA,
		OrganizationID:          "org-a",
		IsActive:                true,
		WorkspaceID:             workspaceID,
		ExternalSecretReference: nil, // Composio connections do not store secrets in AWS Secrets Manager
		AuthConfig:              authCfg,
	}
}

func TestGetCredentials_ComposioResolvesWithNilExternalSecretReference(t *testing.T) {
	ws := credsWorkspaceA
	key := composioKey(&ws, `{"auth_type":"composio","composio_connected_account_id":"ca_sf_123","composio_user_id":"ws_11111111","toolkit":"salesforce"}`)
	h, secrets := newCredentialsHelperForTest(t, key)

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio"})

	require.NoError(t, err)
	assert.Zero(t, secrets.gets, "Composio credential resolution must not call Secrets Manager")
	assert.Equal(t, map[string]interface{}{
		"auth_type":                     "composio",
		"composio_connected_account_id": "ca_sf_123",
		"composio_user_id":              "ws_11111111",
		"toolkit":                       "salesforce",
	}, creds)
}

func TestGetCredentials_ComposioRejectsCrossWorkspace(t *testing.T) {
	ws := credsWorkspaceA
	key := composioKey(&ws, `{"auth_type":"composio","composio_connected_account_id":"ca_sf_123","composio_user_id":"ws_11111111","toolkit":"salesforce"}`)
	h, secrets := newCredentialsHelperForTest(t, key)

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceB, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio"})

	require.Error(t, err)
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets, "cross-workspace Composio lookup must be rejected before any secret/metadata read")
}

func TestGetCredentials_ComposioRejectsMissingConnectedAccountID(t *testing.T) {
	ws := credsWorkspaceA
	key := composioKey(&ws, `{"auth_type":"composio","composio_user_id":"ws_11111111","toolkit":"salesforce"}`)
	h, secrets := newCredentialsHelperForTest(t, key)

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio"})

	require.Error(t, err)
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets)
}

func TestGetCredentials_ComposioRejectsNilAuthConfig(t *testing.T) {
	ws := credsWorkspaceA
	key := composioKey(&ws, "")
	h, secrets := newCredentialsHelperForTest(t, key)

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio"})

	require.Error(t, err)
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets)
}

func TestGetCredentials_ComposioRejectsNilWorkspaceID(t *testing.T) {
	key := composioKey(nil, `{"auth_type":"composio","composio_connected_account_id":"ca_sf_123","composio_user_id":"ws_11111111","toolkit":"salesforce"}`)
	h, secrets := newCredentialsHelperForTest(t, key)

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio", "toolkit": "salesforce"})

	require.Error(t, err)
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets)
}

func TestGetCredentials_ComposioRejectsPlatformWorkspaceKey(t *testing.T) {
	ws := credsPlatformWS
	key := composioKey(&ws, `{"auth_type":"composio","composio_connected_account_id":"ca_sf_platform","composio_user_id":"ws_platform","toolkit":"salesforce"}`)
	key.IsTexauProvider = true
	h, secrets := newCredentialsHelperForTest(t, key)
	h.platformProvidersEnabled = true

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceB, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio", "toolkit": "salesforce"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not bound to workspace")
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets)
}

func TestGetCredentials_ComposioRejectsToolkitMismatch(t *testing.T) {
	ws := credsWorkspaceA
	key := composioKey(&ws, `{"auth_type":"composio","composio_connected_account_id":"ca_sf_123","composio_user_id":"ws_11111111","toolkit":"salesforce"}`)
	h, secrets := newCredentialsHelperForTest(t, key)

	creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio", "toolkit": "google_docs"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not match expected toolkit")
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets)
}

func TestGetCredentials_ComposioAllowsMatchingToolkitAndRejectsWrongStoredAuthType(t *testing.T) {
	t.Run("matching toolkit succeeds", func(t *testing.T) {
		ws := credsWorkspaceA
		key := composioKey(&ws, `{"auth_type":"composio","composio_connected_account_id":"ca_sf_123","composio_user_id":"ws_11111111","toolkit":"salesforce"}`)
		h, secrets := newCredentialsHelperForTest(t, key)

		creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio", "toolkit": "Salesforce"})

		require.NoError(t, err)
		assert.Zero(t, secrets.gets)
		assert.Equal(t, "ca_sf_123", creds["composio_connected_account_id"])
		assert.Equal(t, "salesforce", creds["toolkit"])
	})

	t.Run("non-composio auth_type in stored AuthConfig is rejected", func(t *testing.T) {
		ws := credsWorkspaceA
		key := composioKey(&ws, `{"auth_type":"oauth2","composio_connected_account_id":"ca_sf_123","toolkit":"salesforce"}`)
		h, secrets := newCredentialsHelperForTest(t, key)

		creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "composio", map[string]interface{}{"type": "composio", "toolkit": "salesforce"})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid auth_type")
		assert.Nil(t, creds)
		assert.Zero(t, secrets.gets)
	})
}

func TestGetCredentials_RejectsInactiveAndUnlistedPlatformConnections(t *testing.T) {
	for _, tc := range []struct {
		name, owner string
		active      bool
	}{
		{"inactive", credsWorkspaceA, false},
		{"unlisted platform connection", credsPlatformWS, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := credsKey(&tc.owner)
			key.IsActive = tc.active
			h, secrets := newCredentialsHelperForTest(t, key)
			h.platformProvidersEnabled = true

			creds, err := h.GetCredentials(context.Background(), credsWorkspaceA, credsAccountInA, "", "api_key", apiKeyAuthConfig)

			assert.Error(t, err)
			assert.Nil(t, creds)
			assert.Zero(t, secrets.gets)
		})
	}
}

func TestResolveAuthCredentials_RejectsConnectionForAnotherPackage(t *testing.T) {
	ws := credsWorkspaceA
	key := credsKey(&ws)
	key.IsActive = true
	key.PackageID = "package-a"
	h, secrets := newCredentialsHelperForTest(t, key)
	auth := utils.NewAuthHelper(clients.NewLogger(&entities.Config{LogLevel: "error"}), nil)
	req := &utils.ExecutionRequest{
		WorkspaceID: ws,
		Node:        &entities.Node{ColumnConfig: &entities.ColumnConfig{AccountID: credsAccountInA}},
	}

	creds, err := auth.ResolveAuthCredentials(context.Background(), req, "api_key", apiKeyAuthConfig, "package-b", h)

	assert.Error(t, err)
	assert.Nil(t, creds)
	assert.Zero(t, secrets.gets)
}

// A hosted column runs on TexAu's account whether it stores no account or the customer's own
// old RichAPI or AI ARK account.
func TestResolveActionAccount_HostedUsesPlatformKeyWhateverIsStored(t *testing.T) {
	ws := credsPlatformWS
	key := credsKey(&ws)
	key.IsTexauProvider, key.PackageID = true, "pkg-1"
	cfg := &entities.Config{LogLevel: "error", Features: edition.Defaults(edition.Hosted), TexauOrganizationID: "org-a", TexauWorkspaceID: credsPlatformWS}
	for _, packageKey := range []string{RichAPIPackageKey, "ai-ark"} {
		for _, stored := range []string{"", "customer-own-account"} {
			t.Run(packageKey+", stored "+stored, func(t *testing.T) {
				dm := mocks.NewMockDataManager(t)
				dm.EXPECT().GetOrganizationApiKeyFromDB(context.Background(), "org-a", credsPlatformWS, "pkg-1").Return(key, nil)
				dm.EXPECT().GetOrganizationApiKeyByID(context.Background(), credsAccountInA).Return(key, nil)
				h := NewCredentialsHelper(dm, &secretsStub{}, clients.NewLogger(cfg), cfg)
				node := &entities.Node{ColumnConfig: &entities.ColumnConfig{AccountID: stored}}

				got, ownKeyPackage, err := ResolveActionAccount(context.Background(), nil, dm, cfg, h, credsWorkspaceB,
					&entities.ActionPackage{ID: "pkg-1", PackageKey: packageKey, IsTexauProvided: true}, node)

				require.NoError(t, err)
				assert.Empty(t, ownKeyPackage, "the run is charged in TexAu credits")
				creds, err := h.GetCredentials(context.Background(), credsWorkspaceB, got.ColumnConfig.AccountID, "pkg-1", "api_key", apiKeyAuthConfig)
				require.NoError(t, err)
				assert.Equal(t, map[string]interface{}{"X-Api-Key": credsAPIKeyValue}, creds)
			})
		}
	}
}

func TestApplyDataCenter(t *testing.T) {
	multi := map[string]interface{}{"multiDataCenter": true}
	str := func(s string) *string { return &s }

	t.Run("stored EU", func(t *testing.T) {
		c := map[string]interface{}{}
		applyDataCenter(c, str(`{"accounts_server":"https://accounts.zoho.eu","api_domain":"https://www.zohoapis.eu"}`), multi)
		require.Equal(t, "https://accounts.zoho.eu", c["accounts_server"])
		require.Equal(t, "https://www.zohoapis.eu", c["api_domain"])
	})
	t.Run("old connection defaults to India", func(t *testing.T) {
		c := map[string]interface{}{}
		applyDataCenter(c, str(`{"auth_type":"oauth2"}`), multi)
		require.Equal(t, "https://accounts.zoho.in", c["accounts_server"])
		require.Equal(t, "https://www.zohoapis.in", c["api_domain"])
	})
	t.Run("tampered stored host falls back", func(t *testing.T) {
		c := map[string]interface{}{}
		applyDataCenter(c, str(`{"accounts_server":"https://evil.com","api_domain":"https://evil.com"}`), multi)
		require.Equal(t, "https://www.zohoapis.in", c["api_domain"])
	})
	t.Run("other packages untouched", func(t *testing.T) {
		c := map[string]interface{}{}
		applyDataCenter(c, nil, map[string]interface{}{})
		require.Empty(t, c)
	})
}
