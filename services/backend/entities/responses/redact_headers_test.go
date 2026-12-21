package responses

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Listing builders call ToTableResponse without a key and then redact: a legacy plaintext
// header must not come back, an encrypted one stays masked.
func TestRedactTableHTTPHeaders_PlaintextAndEncrypted(t *testing.T) {
	table := &models.TableInstance{Columns: []models.TableColumn{{
		ID: "c1", ColumnType: "processor",
		ProcessorConfig: []byte(`{"http_endpoint":{"url":"u","headers":{"A":"plain","B":"enc:xyz","C":"{{col}}"}}}`),
	}}}
	resp := ToTableResponse(table, "")
	RedactTableHTTPHeaders(resp)
	headers := resp.Columns[0].ProcessorConfig["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", headers["A"])
	assert.Equal(t, "__ENCRYPTED__", headers["B"])
	assert.Equal(t, "{{col}}", headers["C"])
}

func TestRedactHTTPHeaderValues_RemovesCurlCommand(t *testing.T) {
	orig := map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":          "https://api.example.com/enrich",
			"method":       "POST",
			"curl_command": "curl -H 'Authorization: Bearer top-secret' https://api.example.com/enrich",
			"headers": map[string]interface{}{
				"Authorization": "Bearer top-secret",
			},
		},
		"Http_Endpoint": map[string]interface{}{
			"url":          "https://api.example.com/twin",
			"Curl_Command": "curl -H 'X-API-Key: secret-2' https://api.example.com/twin",
		},
	}

	redacted := RedactHTTPHeaderValues(orig)
	ep1 := redacted["http_endpoint"].(map[string]interface{})
	assert.NotContains(t, ep1, "curl_command")
	assert.Equal(t, "__ENCRYPTED__", ep1["headers"].(map[string]interface{})["Authorization"])

	ep2 := redacted["Http_Endpoint"].(map[string]interface{})
	assert.NotContains(t, ep2, "Curl_Command")

	// Input map must not be mutated.
	origEp1 := orig["http_endpoint"].(map[string]interface{})
	assert.Contains(t, origEp1, "curl_command")
}

func TestDecryptHTTPEndpointConfig_EmptyKeyRemovesCurlCommand(t *testing.T) {
	orig := map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":          "https://api.example.com/enrich",
			"curl_command": "curl -H 'Authorization: Bearer raw-curl-secret' https://api.example.com/enrich",
		},
	}

	// Empty key (viewer TableResponse) must strip curl_command even without headers.
	viewerCfg := decryptHTTPEndpointConfig(orig, "")
	viewerEp := viewerCfg["http_endpoint"].(map[string]interface{})
	assert.NotContains(t, viewerEp, "curl_command")
	assert.Contains(t, orig["http_endpoint"].(map[string]interface{}), "curl_command")

	// Non-empty key (editor) keeps curl_command.
	editorCfg := decryptHTTPEndpointConfig(orig, "0123456789abcdef0123456789abcdef")
	editorEp := editorCfg["http_endpoint"].(map[string]interface{})
	assert.Equal(t, "curl -H 'Authorization: Bearer raw-curl-secret' https://api.example.com/enrich", editorEp["curl_command"])
}

func TestColumnResponses_PreserveCurlCommandWhileMaskingEncryptedHeaders(t *testing.T) {
	col := models.TableColumn{
		ID:         "c1",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":          "https://api.example.com/enrich",
				"curl_command": "curl -H 'Authorization: Bearer editor-secret' https://api.example.com/enrich",
				"headers": map[string]interface{}{
					"Authorization": "enc:v1:secret",
				},
			},
		},
	}

	colResp := ToColumnResponse(&col)
	colEp := colResp.ProcessorConfig["http_endpoint"].(map[string]interface{})
	assert.Equal(t, "curl -H 'Authorization: Bearer editor-secret' https://api.example.com/enrich", colEp["curl_command"])
	assert.Equal(t, "__ENCRYPTED__", colEp["headers"].(map[string]interface{})["Authorization"])

	cfgResp := ToColumnConfigResponse(&col)
	cfgEp := cfgResp.ProcessorConfig["http_endpoint"].(map[string]interface{})
	assert.Equal(t, "curl -H 'Authorization: Bearer editor-secret' https://api.example.com/enrich", cfgEp["curl_command"])
	assert.Equal(t, "__ENCRYPTED__", cfgEp["headers"].(map[string]interface{})["Authorization"])
}
