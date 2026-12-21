package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

type outgoingWebhookTestRepo struct {
	nopRepo
	table       *models.TableInstance
	entitlement *models.WorkspaceEntitlement
	columns     map[string]*models.TableColumn
	webhooks    map[string]*models.WebhookConfig
}

func newOutgoingWebhookTestRepo(tableID, workspaceID string) *outgoingWebhookTestRepo {
	return &outgoingWebhookTestRepo{
		table: &models.TableInstance{
			ID:          tableID,
			WorkspaceID: workspaceID,
			IsActive:    true,
			Columns:     []models.TableColumn{},
		},
		entitlement: &models.WorkspaceEntitlement{
			WorkspaceID:      workspaceID,
			PlanKey:          "platform_plan",
			CrmSyncDirection: "two_way",
		},
		columns:  make(map[string]*models.TableColumn),
		webhooks: make(map[string]*models.WebhookConfig),
	}
}

func (r *outgoingWebhookTestRepo) GetTableByID(_ context.Context, tableID string, workspaceID string) (*models.TableInstance, error) {
	if r.table != nil && r.table.ID == tableID && r.table.WorkspaceID == workspaceID {
		return r.table, nil
	}
	return nil, assert.AnError
}

func (r *outgoingWebhookTestRepo) GetWorkspaceEntitlement(_ context.Context, _ string) (*models.WorkspaceEntitlement, error) {
	return r.entitlement, nil
}

func (r *outgoingWebhookTestRepo) GetWebhooksByTableID(_ context.Context, _ string) ([]models.WebhookConfig, error) {
	var out []models.WebhookConfig
	for _, w := range r.webhooks {
		out = append(out, *w)
	}
	return out, nil
}

func (r *outgoingWebhookTestRepo) GetAllTableColumns(_ context.Context, _ string, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
	var out []models.TableColumn
	for _, c := range r.columns {
		out = append(out, *c)
	}
	return out, nil
}

func (r *outgoingWebhookTestRepo) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *outgoingWebhookTestRepo) CreateTableColumn(_ context.Context, column *models.TableColumn) error {
	cp := *column
	r.columns[column.ID] = &cp
	return nil
}

func (r *outgoingWebhookTestRepo) UpdateTableColumn(_ context.Context, columnID string, updates map[string]interface{}) error {
	col, ok := r.columns[columnID]
	if !ok {
		return assert.AnError
	}
	if oc, ok := updates["outConfig"].(map[string]interface{}); ok {
		col.OutConfig = oc
	}
	return nil
}

func (r *outgoingWebhookTestRepo) UpdateTable(_ context.Context, _ string, _ string, _ map[string]interface{}) error {
	return nil
}

func (r *outgoingWebhookTestRepo) CreateWebhookConfig(_ context.Context, webhook *models.WebhookConfig) error {
	cp := *webhook
	r.webhooks[webhook.ID] = &cp
	return nil
}

func (r *outgoingWebhookTestRepo) GetWebhookByID(_ context.Context, workspaceID string, webhookID string) (*models.WebhookConfig, error) {
	w, ok := r.webhooks[webhookID]
	if !ok || w.WorkspaceID != workspaceID {
		return nil, assert.AnError
	}
	cp := *w
	return &cp, nil
}

func (r *outgoingWebhookTestRepo) UpdateWebhookConfig(_ context.Context, webhookID string, workspaceID string, updates map[string]interface{}) (*models.WebhookConfig, error) {
	w, ok := r.webhooks[webhookID]
	if !ok || w.WorkspaceID != workspaceID {
		return nil, assert.AnError
	}
	if auth, ok := updates["auth"]; ok {
		w.Auth = models.ToBase64JSONB(auth)
	}
	if url, ok := updates["url"].(string); ok {
		w.URL = url
	}
	cp := *w
	return &cp, nil
}

func TestNormalizeOutgoingWebhookAuth(t *testing.T) {
	encKey := "0123456789abcdef0123456789abcdef"
	s := &service{config: &entities.Config{EncryptionKey: encKey}}

	t.Run("encrypts plaintext secret for hmac, api_key, and bearer", func(t *testing.T) {
		for _, authType := range []string{"hmac", "api_key", "bearer"} {
			t.Run(authType, func(t *testing.T) {
				got, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
					"type":   authType,
					"secret": "my-plain-secret-123",
					"header": "X-Custom-Auth",
				}, nil)
				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Equal(t, authType, got["type"])
				assert.Equal(t, "X-Custom-Auth", got["header"])

				encVal, ok := got["secret"].(string)
				require.True(t, ok)
				assert.True(t, utils.IsEncrypted(encVal), "expected encrypted secret, got %q", encVal)
				assert.NotEqual(t, "my-plain-secret-123", encVal)

				plain, err := utils.Decrypt(encVal, encKey)
				require.NoError(t, err)
				assert.Equal(t, "my-plain-secret-123", plain)

				// Redaction via ToWebhookResponse masks secret and sets secretSet
				resp := responses.ToWebhookResponse(&models.WebhookConfig{
					ID:   "7c9e6679-7425-40de-944b-e07fc1f90ae7",
					Auth: models.ToBase64JSONB(got),
				})
				authMap, ok := resp.Auth.(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, true, authMap["secretSet"])
				_, hasSecret := authMap["secret"]
				assert.False(t, hasSecret)
			})
		}
	})

	t.Run("preserves stored encrypted secret when omitted on update", func(t *testing.T) {
		storedEnc, err := utils.Encrypt("existing-secret", encKey)
		require.NoError(t, err)
		stored := models.Base64JSONB{
			"type":   "bearer",
			"secret": storedEnc,
			"header": "X-Old-Header",
		}

		got, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type": "bearer",
		}, stored)
		require.NoError(t, err)
		assert.Equal(t, storedEnc, got["secret"])
		assert.Equal(t, "X-Old-Header", got["header"])
	})

	t.Run("clears stored header when empty header string is sent on update", func(t *testing.T) {
		storedEnc, err := utils.Encrypt("existing-secret", encKey)
		require.NoError(t, err)
		stored := models.Base64JSONB{
			"type":   "api_key",
			"secret": storedEnc,
			"header": "X-Old-Header",
		}

		got, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type":   "api_key",
			"header": "",
		}, stored)
		require.NoError(t, err)
		assert.Equal(t, storedEnc, got["secret"])
		_, hasHeader := got["header"]
		assert.False(t, hasHeader)
	})

	t.Run("rejects auth-type switch when secret is omitted", func(t *testing.T) {
		storedEnc, err := utils.Encrypt("existing-secret", encKey)
		require.NoError(t, err)
		stored := models.Base64JSONB{
			"type":   "bearer",
			"secret": storedEnc,
		}

		_, err = s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type": "hmac",
		}, stored)
		require.Error(t, err)
	})

	t.Run("re-encrypts client-supplied enc: prefix", func(t *testing.T) {
		stolenCiphertext, err := utils.Encrypt("victim-secret", encKey)
		require.NoError(t, err)

		got, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type":   "bearer",
			"secret": stolenCiphertext,
		}, nil)
		require.NoError(t, err)

		storedCipher, ok := got["secret"].(string)
		require.True(t, ok)
		assert.NotEqual(t, stolenCiphertext, storedCipher)
		decryptedOnce, err := utils.Decrypt(storedCipher, encKey)
		require.NoError(t, err)
		assert.Equal(t, stolenCiphertext, decryptedOnce)
	})

	t.Run("rejects invalid header name", func(t *testing.T) {
		_, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type":   "api_key",
			"secret": "my-secret",
			"header": "Invalid Header\r\n",
		}, nil)
		require.Error(t, err)
	})

	t.Run("fails closed when EncryptionKey is unset", func(t *testing.T) {
		sNoKey := &service{config: &entities.Config{EncryptionKey: ""}}
		_, err := sNoKey.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type":   "bearer",
			"secret": "my-secret",
		}, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "encryption key is not configured")
	})

	t.Run("rejects missing secret on create", func(t *testing.T) {
		_, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type": "bearer",
		}, nil)
		require.Error(t, err)
	})

	t.Run("rejects unsupported auth type", func(t *testing.T) {
		_, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type":   "oauth1",
			"secret": "abc",
		}, nil)
		require.Error(t, err)
	})

	t.Run("none clears secret", func(t *testing.T) {
		got, err := s.normalizeOutgoingWebhookAuth(map[string]interface{}{
			"type": "none",
		}, nil)
		require.NoError(t, err)
		assert.Equal(t, map[string]interface{}{"type": "none"}, got)
	})
}

func TestCreateAndUpdateOutgoingWebhook_EncryptsOutConfigAndRedactsTableResponse(t *testing.T) {
	encKey := "0123456789abcdef0123456789abcdef"
	tableID := "019aa605-0000-7000-8000-000000000099"
	wsID := "ws-1"
	repo := newOutgoingWebhookTestRepo(tableID, wsID)
	cfg := &entities.Config{LogLevel: "error", EncryptionKey: encKey}
	svc := &service{
		repo:   repo,
		config: cfg,
		logger: clients.NewLogger(cfg),
	}

	hookURL := "https://example.com/hook"
	method := models.HTTPMethod("POST")
	created, err := svc.CreateWebhook(context.Background(), wsID, "org-1", "user-1", &requests.CreateWebhookRequest{
		TableInstanceID: tableID,
		Type:            models.WebhookDirectionOutgoing,
		URL:             &hookURL,
		Method:          &method,
		Auth: map[string]interface{}{
			"type":   "hmac",
			"secret": "top-secret-hmac",
			"header": "X-My-Sig",
		},
	})
	require.NoError(t, err)

	// Response redacts secret and sets secretSet
	respAuth, ok := created.Auth.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, respAuth["secretSet"])
	_, hasRespSecret := respAuth["secret"]
	assert.False(t, hasRespSecret)

	// Column OutConfig stores encrypted secret
	col := repo.columns[created.ColumnID]
	require.NotNil(t, col)
	outConfigMap, ok := col.OutConfig.(map[string]interface{})
	require.True(t, ok)
	outAuth, ok := outConfigMap["auth"].(map[string]interface{})
	require.True(t, ok)
	encSecret, ok := outAuth["secret"].(string)
	require.True(t, ok)
	assert.True(t, utils.IsEncrypted(encSecret))
	plain, err := utils.Decrypt(encSecret, encKey)
	require.NoError(t, err)
	assert.Equal(t, "top-secret-hmac", plain)

	// ToTableResponse redacts OutConfig.auth.secret
	tblResp := responses.ToTableResponse(&models.TableInstance{
		ID:          tableID,
		WorkspaceID: wsID,
		Columns:     []models.TableColumn{*col},
	}, encKey)
	require.Len(t, tblResp.Columns, 1)
	tblOutAuth, ok := tblResp.Columns[0].OutConfig["auth"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, tblOutAuth["secretSet"])
	_, hasTblSecret := tblOutAuth["secret"]
	assert.False(t, hasTblSecret)

	// UpdateWebhook clearing header while keeping secret
	updated, err := svc.UpdateWebhook(context.Background(), wsID, created.ID, &requests.UpdateWebhookRequest{
		Auth: map[string]interface{}{
			"type":   "hmac",
			"header": "",
		},
	})
	require.NoError(t, err)
	updAuth, ok := updated.Auth.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, updAuth["secretSet"])
	_, hasUpdHeader := updAuth["header"]
	assert.False(t, hasUpdHeader)

	// Column OutConfig still has the preserved encrypted secret, without header
	colAfter := repo.columns[created.ColumnID]
	outConfigAfter, ok := colAfter.OutConfig.(map[string]interface{})
	require.True(t, ok)
	outAuthAfter, ok := outConfigAfter["auth"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, encSecret, outAuthAfter["secret"])
	_, hasOutHeader := outAuthAfter["header"]
	assert.False(t, hasOutHeader)
}
