package responses

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestTask10TemplateDetailScrubsStoredNodes(t *testing.T) {
	tmpl := &models.TableTemplate{Nodes: `[{"column_config":{"http_endpoint":{"headers":{"Authorization":"Bearer fixture-auth {{column}}","X-Bearer-Ref":"Bearer {{column}}","X-Dynamic":"{{column}}"},"curl_command":"fixture-curl","body":{"entry":"enc:fixture-value"}}}}]`}
	original := tmpl.Nodes
	nodes, ok := ToTemplateResponse(tmpl).Nodes.(string)
	require.True(t, ok)
	for _, secret := range []string{"fixture-auth", "curl_command", "fixture-curl", "fixture-value"} {
		require.NotContains(t, nodes, secret)
	}
	require.Contains(t, nodes, `"{{column}}"`)
	require.Contains(t, nodes, `"Bearer {{column}}"`)
	require.Equal(t, original, tmpl.Nodes)
}

func TestTemplateDetailPreservesInputAndOutputMappings(t *testing.T) {
	tmpl := &models.TableTemplate{Nodes: `[{"column_config":{
		"input_mapping":{"apiKey":"node_1","token":"node_2","webhookUrl":"node_3","encrypted":"enc:fixture-mapping-enc"},
		"output_mapping":{"token":"node_4","authorization":"{{node_4}}"},
		"out_config_webhook":{"webhookUrl":"https://example.invalid/fixture-secret","authConfig":{"token":"fixture-token"},"body_example":"{\"payload\":\"enc:fixture-example\",\"client_secret\":\"fixture-example-secret\"}","body_mapping":{"token":"fixture-body-map-secret"}},
		"http_endpoint":{"body":{"token":"{{node_2}}","client_secret":"fixture-body-secret","encrypted":"enc:fixture-encrypted"}}
	}}]`}

	nodes := ToTemplateResponse(tmpl).Nodes.(string)
	require.JSONEq(t, `[{"column_config":{
		"input_mapping":{"apiKey":"node_1","token":"node_2","webhookUrl":"node_3","encrypted":"***REDACTED***"},
		"output_mapping":{"token":"node_4","authorization":"{{node_4}}"},
		"out_config_webhook":{"body_example":"{\"payload\":\"***REDACTED***\"}","body_mapping":{}},
		"http_endpoint":{"body":{"token":"{{node_2}}","encrypted":"***REDACTED***"}}
	}}]`, nodes)
}

func TestTask10RedactStoredConfigScrubsCredentialsAcrossAllScopes(t *testing.T) {
	input := map[string]interface{}{
		"processorConfig": map[string]interface{}{
			"apiKey": "fixture-processor-apikey",
			"input_mapping": map[string]interface{}{
				"apiKey":    "node_1",
				"token":     "node_2",
				"encrypted": "enc:fixture-input-enc",
			},
			"output_mapping": map[string]interface{}{
				"secret":        "node_3",
				"authorization": "{{node_3}}",
			},
			"http_endpoint": map[string]interface{}{
				"url":  "https://example.invalid/api",
				"body": `{"client_secret":"fixture-json-string-secret","token":"{{node_2}}"}`,
			},
		},
		"datasourceConfig": map[string]interface{}{
			"token": "fixture-datasource-token",
			"inputMapping": map[string]interface{}{
				"password": "col_a",
			},
		},
		"outConfig": map[string]interface{}{
			"type": "OUTGOING",
			"url":  "https://example.invalid/fixture-outgoing-url",
			"nested": map[string]interface{}{
				"token":      "fixture-nested-token",
				"webhookUrl": "https://example.invalid/fixture-nested-webhook",
			},
			"outputMapping": map[string]interface{}{
				"clientSecret": "col_b",
			},
		},
	}

	got := string(RedactStoredConfig(input))
	for _, secret := range []string{
		"fixture-processor-apikey",
		"fixture-input-enc",
		"fixture-json-string-secret",
		"fixture-datasource-token",
		"fixture-outgoing-url",
		"fixture-nested-token",
		"fixture-nested-webhook",
	} {
		require.NotContains(t, got, secret)
	}
	require.JSONEq(t, `{
		"processorConfig": {
			"input_mapping": {
				"apiKey": "node_1",
				"token": "node_2",
				"encrypted": "***REDACTED***"
			},
			"output_mapping": {
				"secret": "node_3",
				"authorization": "{{node_3}}"
			},
			"http_endpoint": {
				"url": "https://example.invalid/api",
				"body": "{\"token\":\"{{node_2}}\"}"
			}
		},
		"datasourceConfig": {
			"inputMapping": {
				"password": "col_a"
			}
		},
		"outConfig": {
			"type": "OUTGOING",
			"nested": {},
			"outputMapping": {
				"clientSecret": "col_b"
			}
		}
	}`, got)
}
