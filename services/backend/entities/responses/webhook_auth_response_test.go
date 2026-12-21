package responses

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestToWebhookResponseMasksAuthSecret(t *testing.T) {
	authTypes := []string{"hmac", "hmac_sha1", "hmac_sha256_base64", "hmac_calendly", "bearer"}
	for _, authType := range authTypes {
		t.Run(authType, func(t *testing.T) {
			webhook := &models.WebhookConfig{
				ID: "7c9e6679-7425-40de-944b-e07fc1f90ae7",
				Auth: models.Base64JSONB{
					"type":     authType,
					"secret":   "super-secret-value-123",
					"ssm_path": "/x",
					"header":   "X-Custom-Sig",
				},
			}

			raw, err := json.Marshal(ToWebhookResponse(webhook))
			require.NoError(t, err)

			assert.NotContains(t, string(raw), "super-secret-value-123")
			assert.NotContains(t, string(raw), "ssm_path")
			var out struct {
				Auth map[string]interface{} `json:"auth"`
			}
			require.NoError(t, json.Unmarshal(raw, &out))
			assert.Equal(t, authType, out.Auth["type"])
			assert.Equal(t, true, out.Auth["secretSet"])
			assert.Equal(t, "X-Custom-Sig", out.Auth["header"])
			_, hasSecret := out.Auth["secret"]
			assert.False(t, hasSecret)
		})
	}

	t.Run("none without secret omits secretSet", func(t *testing.T) {
		webhook := &models.WebhookConfig{
			ID:   "7c9e6679-7425-40de-944b-e07fc1f90ae7",
			Auth: models.Base64JSONB{"type": "none"},
		}
		raw, err := json.Marshal(ToWebhookResponse(webhook))
		require.NoError(t, err)
		var out struct {
			Auth map[string]interface{} `json:"auth"`
		}
		require.NoError(t, json.Unmarshal(raw, &out))
		assert.Equal(t, "none", out.Auth["type"])
		_, hasSecretSet := out.Auth["secretSet"]
		assert.False(t, hasSecretSet)
	})
}
