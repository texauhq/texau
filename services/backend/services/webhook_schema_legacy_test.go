package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func TestValidateWebhookPayload(t *testing.T) {
	explicit := models.Base64JSONB{
		"type":       "object",
		"properties": map[string]interface{}{"email": map[string]interface{}{"type": "string"}},
		"required":   []interface{}{"email"},
	}
	assert.Error(t, validateWebhookPayload(explicit, map[string]interface{}{"name": "x"}))
	assert.Error(t, validateWebhookPayload(explicit, map[string]interface{}{"email": 5}))
	assert.NoError(t, validateWebhookPayload(explicit, map[string]interface{}{"email": "a@b.co"}))

	// no schema: numbers, nulls and missing fields are accepted
	assert.NoError(t, validateWebhookPayload(nil, map[string]interface{}{"email": 5, "name": nil}))
	assert.NoError(t, validateWebhookPayload(models.Base64JSONB{}, map[string]interface{}{}))
}

func TestLegacyGeneratedWebhookSchemaIsIgnored(t *testing.T) {
	mapping := models.Base64JSONB{"email": true, "form.id": "{{col1}}", "form.name": true}
	legacy := models.Base64JSONB(legacyGeneratedWebhookSchema(mapping))
	require.NotEmpty(t, legacy)
	require.True(t, isLegacyGeneratedWebhookSchema(legacy, mapping))

	cfg := &models.WebhookConfig{BodyMapping: mapping, ValidationSchema: legacy}
	assert.Empty(t, effectiveWebhookSchema(cfg))

	// a different, user-set schema is still enforced
	custom := models.Base64JSONB{"type": "object", "required": []interface{}{"email"}}
	cfg.ValidationSchema = custom
	assert.Equal(t, custom, effectiveWebhookSchema(cfg))
	// the legacy schema of another mapping is not the legacy schema of this one
	assert.False(t, isLegacyGeneratedWebhookSchema(legacy, models.Base64JSONB{"other": true}))
}

func TestIngestWebhook_LegacySchemaDoesNotRejectNormalPayload(t *testing.T) {
	cfg := newWebhookConfig(nil, models.Base64JSONB{"age": true})
	cfg.ValidationSchema = models.Base64JSONB(legacyGeneratedWebhookSchema(cfg.BodyMapping))
	svc, _, _ := newIngestTestService(cfg)
	_, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{"age": 42}`)})
	assert.NoError(t, err)
}

func TestIngestWebhook_BearerAuth(t *testing.T) {
	bearer := newWebhookConfig(nil, nil)
	bearer.Auth = models.Base64JSONB{"type": "bearer", "secret": "s3cret"}
	hmacCfg := newWebhookConfig(nil, nil)
	hmacCfg.Auth = models.Base64JSONB{"type": "hmac", "secret": "s3cret"}

	tests := []struct {
		name      string
		config    *models.WebhookConfig
		signature string
		want      int
	}{
		{"bearer ok", bearer, "Bearer s3cret", 0},
		{"bearer wrong", bearer, "Bearer nope", http.StatusUnauthorized},
		{"hmac with bearer header", hmacCfg, "Bearer s3cret", http.StatusUnauthorized},
		{"none without headers", newWebhookConfig(nil, nil), "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, _ := newIngestTestService(tt.config)
			_, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{}`), Signature: tt.signature})
			if tt.want == 0 {
				assert.NoError(t, err)
				return
			}
			assertDomainStatus(t, err, tt.want)
		})
	}
}

func TestSyncWebhookChildColumns_CreateFailureIsReturned(t *testing.T) {
	cfg := newWebhookConfig(nil, nil)
	svc := newWebhookTestService(newWebhookRepo(cfg), &webhookProducerFake{})
	// the fake workspace has no account for the request, so CreateTableColumn fails
	err := svc.syncWebhookChildColumns(context.Background(), cfg, map[string]interface{}{"newField": true})
	assert.Error(t, err)
}
