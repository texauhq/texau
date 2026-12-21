package responses

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

func TestTableAndColumnResponses_SanitizeOutConfigAuthSecrets(t *testing.T) {
	origOutConfig := map[string]interface{}{
		"webhookId": "wh-1",
		"type":      "OUTGOING",
		"url":       "https://hooks.example.com/ingest",
		"auth": map[string]interface{}{
			"type":         "API_KEY",
			"api_key_name": "X-API-Key",
			"secret":       "super-secret-outgoing-token",
			"ssm_path":     "/texau/prod/webhooks/wh-1",
		},
	}
	col := models.TableColumn{
		ID:         "col-out-1",
		ColumnName: "webhook_out",
		ColumnType: "out",
		OutConfig:  origOutConfig,
	}
	table := &models.TableInstance{
		ID:      "tbl-1",
		Columns: []models.TableColumn{col},
	}

	assertSanitized := func(t *testing.T, outCfg map[string]interface{}) {
		t.Helper()
		require.NotNil(t, outCfg)
		authMap, ok := outCfg["auth"].(map[string]interface{})
		if !ok {
			if jb, jbOK := outCfg["auth"].(models.JSONB); jbOK {
				authMap = map[string]interface{}(jb)
			}
		}
		require.NotNil(t, authMap, "auth map must remain present")
		assert.Equal(t, "API_KEY", authMap["type"])
		assert.Equal(t, "X-API-Key", authMap["api_key_name"])
		assert.Equal(t, true, authMap["secretSet"])
		assert.NotContains(t, authMap, "secret")
		assert.NotContains(t, authMap, "ssm_path")
	}

	t.Run("ToTableResponse", func(t *testing.T) {
		resp := ToTableResponse(table, "0123456789abcdef0123456789abcdef")
		require.Len(t, resp.Columns, 1)
		assertSanitized(t, resp.Columns[0].OutConfig)
	})

	t.Run("ToColumnResponse", func(t *testing.T) {
		resp := ToColumnResponse(&col)
		assertSanitized(t, resp.OutConfig)
	})

	t.Run("ToColumnConfigResponse", func(t *testing.T) {
		resp := ToColumnConfigResponse(&col)
		assertSanitized(t, resp.OutConfig)
	})

	// Ensure original in-memory model map was not mutated.
	origAuth := origOutConfig["auth"].(map[string]interface{})
	assert.Equal(t, "super-secret-outgoing-token", origAuth["secret"])
}

func TestTableAndColumnResponses_MaskEncryptedHTTPHeadersWhenKeyEmpty(t *testing.T) {
	const encKey = "0123456789abcdef0123456789abcdef"
	ciphertext, err := utils.Encrypt("Bearer sk-live-secret-999", encKey)
	require.NoError(t, err)

	origProcConfig := map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":    "https://api.example.com/v1/enrich",
			"method": "POST",
			"headers": map[string]interface{}{
				"Authorization": ciphertext,
				"X-Dynamic-Ref": "{{11111111-1111-4111-8111-111111111111}}",
			},
		},
	}
	col := models.TableColumn{
		ID:              "col-http-1",
		ColumnName:      "http_enrich",
		ColumnType:      "processor",
		ProcessorConfig: origProcConfig,
	}
	table := &models.TableInstance{
		ID:      "tbl-1",
		Columns: []models.TableColumn{col},
	}

	t.Run("viewer_or_empty_key_masks_to_sentinel", func(t *testing.T) {
		resp := ToTableResponse(table, "")
		headers := resp.Columns[0].ProcessorConfig["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
		assert.Equal(t, "__ENCRYPTED__", headers["Authorization"])
		assert.Equal(t, "{{11111111-1111-4111-8111-111111111111}}", headers["X-Dynamic-Ref"])

		colResp := ToColumnResponse(&col)
		colHeaders := colResp.ProcessorConfig["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
		assert.Equal(t, "__ENCRYPTED__", colHeaders["Authorization"])

		cfgResp := ToColumnConfigResponse(&col)
		cfgHeaders := cfgResp.ProcessorConfig["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
		assert.Equal(t, "__ENCRYPTED__", cfgHeaders["Authorization"])
	})

	t.Run("editor_with_key_decrypts_without_mutating_source", func(t *testing.T) {
		resp := ToTableResponse(table, encKey)
		headers := resp.Columns[0].ProcessorConfig["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
		assert.Equal(t, "Bearer sk-live-secret-999", headers["Authorization"])

		// Source map must still hold ciphertext.
		srcHeaders := origProcConfig["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
		assert.Equal(t, ciphertext, srcHeaders["Authorization"])
	})
}
