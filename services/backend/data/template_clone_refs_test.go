package data

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/fieldenc"
)

func TestConvertFormulaIDsToUUIDs_FollowsMultiOutputInputColumnID(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"parent-uuid": {Key: "enrich_company", Sequence: 1, inputColumnID: "child-desc-uuid"},
		"child-desc-uuid": {
			Key:      "description",
			Sequence: 2,
			child:    true,
		},
		"static-uuid": {Key: "domain", Sequence: 3},
	}

	got := convertFormulaIDsToUUIDs("CONCAT({{domain}}, ': ', {{enrich_company}})", mapping)
	require.Equal(t, "CONCAT({{static-uuid}}, ': ', {{child-desc-uuid}})", got)
}

func TestTranslateRunConditionsColumnIDsToUUIDs_FollowsMultiOutputInputColumnID(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"parent-uuid": {Key: "find_email", Sequence: 1, inputColumnID: "child-email-uuid"},
		"child-email-uuid": {
			Key:      "email",
			Sequence: 2,
			child:    true,
		},
		"static-uuid": {Key: "status", Sequence: 3},
	}

	conditions := map[string]interface{}{
		"logic": "AND",
		"rules": []interface{}{
			map[string]interface{}{
				"columnId": "find_email",
				"operator": "is_not_empty",
			},
			map[string]interface{}{
				"columnId": "status",
				"operator": "equals",
				"value":    "active",
			},
		},
	}

	translated, ok := translateRunConditionsColumnIDsToUUIDs(conditions, mapping).(map[string]interface{})
	require.True(t, ok)

	rules, ok := translated["rules"].([]interface{})
	require.True(t, ok)
	require.Len(t, rules, 2)

	rule0, ok := rules[0].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "child-email-uuid", rule0["columnId"])

	rule1, ok := rules[1].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "static-uuid", rule1["columnId"])
}

func TestBuildAIProcessorConfig_FollowsMultiOutputInputColumnID(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"parent-uuid": {Key: "company_research", Sequence: 1, inputColumnID: "child-summary-uuid"},
		"child-summary-uuid": {
			Key:      "summary",
			Sequence: 2,
			child:    true,
		},
		"ai-out-uuid": {Key: "outreach_email", Sequence: 3},
	}

	prompt := &models.Prompt{
		ModelID:    "model-1",
		UserPrompt: "Write an email using {{company_research}}.",
		OutputType: "text",
	}
	runSettings := &RunSettings{
		DependsOn: []string{"company_research"},
	}

	cfg := buildAIProcessorConfig("prompt-1", &ColumnConfig{}, prompt, "ai-out-uuid", runSettings, mapping)

	promptCfg, ok := cfg["prompt_config"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Write an email using {{child-summary-uuid}}.", promptCfg["user_prompt"])

	inputMapping, ok := cfg["input_mapping"].(map[string]string)
	require.True(t, ok)
	require.Equal(t, map[string]string{"company_research": "child-summary-uuid"}, inputMapping)
}

func TestResolveInputMapping_DirectAndDynamicSelectResolvesColumnKeys(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"col-channel-uuid": {Key: "slack_channel_id", Sequence: 1},
		"parent-uuid":      {Key: "lookup_campaign", Sequence: 2, inputColumnID: "child-campaign-uuid"},
		"child-campaign-uuid": {
			Key:      "campaign_id",
			Sequence: 3,
			child:    true,
		},
		"child-status-uuid": {
			Key:      "status",
			Sequence: 4,
			child:    true,
		},
	}

	selectDirectFields := map[string]bool{
		"channel":     true,
		"campaign_id": true,
		"object_type": true,
		"status":      true,
	}

	input := map[string]string{
		"channel":     "slack_channel_id", // top-level static column node key -> resolve to UUID
		"campaign_id": "lookup_campaign",  // multi-output parent node key -> follow inputColumnID
		"object_type": "Lead",             // literal value -> preserve as-is
		"status":      "status",           // matches only a child field name, not a top-level node -> preserve literal
	}

	got := resolveInputMapping(input, mapping, selectDirectFields)
	require.Equal(t, map[string]string{
		"channel":     "col-channel-uuid",
		"campaign_id": "child-campaign-uuid",
		"object_type": "Lead",
		"status":      "status",
	}, got)
}

func TestBuildProcessorConfig_PreservesHTTPEndpointType(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"col-domain-uuid": {Key: "domain", Sequence: 1},
		"col-http-uuid":   {Key: "api_call", Sequence: 2},
	}

	colCfg := &ColumnConfig{
		Type: "http_endpoint",
		HTTPEndpoint: &HTTPEndpointConfig{
			URL:    "https://api.example.com/enrich?domain={{domain}}",
			Method: "GET",
		},
	}

	cfg, err := buildProcessorConfig(colCfg, "col-http-uuid", nil, "", mapping, false)
	require.NoError(t, err)
	require.Equal(t, "http_endpoint", cfg["type"])

	ep, ok := cfg["http_endpoint"].(HTTPEndpointConfig)
	require.True(t, ok)
	require.Equal(t, "https://api.example.com/enrich?domain={{col-domain-uuid}}", ep.URL)
}

func TestBuildProcessorConfig_EncryptsHTTPEndpointHeadersWhenKeySet(t *testing.T) {
	const encKey = "0123456789abcdef0123456789abcdef"
	t.Setenv("ENCRYPTION_KEY", encKey)

	mapping := map[string]ColumnMappingEntry{
		"col-domain-uuid": {Key: "domain", Sequence: 1},
		"col-http-uuid":   {Key: "api_call", Sequence: 2},
	}

	colCfg := &ColumnConfig{
		Type: "http_endpoint",
		HTTPEndpoint: &HTTPEndpointConfig{
			URL:    "https://api.example.com/enrich",
			Method: "GET",
			Headers: map[string]string{
				"Accept":        "application/json",
				"Authorization": "Bearer {{domain}}",
			},
		},
	}

	cfg, err := buildProcessorConfig(colCfg, "col-http-uuid", nil, "", mapping, false)
	require.NoError(t, err)
	ep, ok := cfg["http_endpoint"].(HTTPEndpointConfig)
	require.True(t, ok)
	require.True(t, strings.HasPrefix(ep.Headers["Accept"], "enc:v1:"))
	require.True(t, strings.HasPrefix(ep.Headers["Authorization"], "enc:v1:"))
}

func TestBuildProcessorConfig_FailsClosedWhenEncryptionKeyMissingOrInvalid(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"col-http-uuid": {Key: "api_call", Sequence: 1},
	}
	colCfg := &ColumnConfig{
		Type: "http_endpoint",
		HTTPEndpoint: &HTTPEndpointConfig{
			URL:    "https://api.example.com/enrich",
			Method: "GET",
			Headers: map[string]string{
				"Authorization": "Bearer secret",
			},
		},
	}

	t.Setenv("ENCRYPTION_KEY", "")
	_, err := buildProcessorConfig(colCfg, "col-http-uuid", nil, "", mapping, false)
	require.Error(t, err)

	t.Setenv("ENCRYPTION_KEY", "too-short")
	_, err = buildProcessorConfig(colCfg, "col-http-uuid", nil, "", mapping, false)
	require.Error(t, err)
}

func legacyTemplateEncForTest(t *testing.T, plaintext, key string) string {
	t.Helper()
	block, err := aes.NewCipher([]byte(key))
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)
	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	require.NoError(t, err)
	ct := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return "enc:" + base64.StdEncoding.EncodeToString(ct)
}

func TestBuildProcessorConfig_ReEncryptsEncryptedHeadersWithCurrentKey(t *testing.T) {
	const prevKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const currKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	t.Setenv("ENCRYPTION_KEY", currKey)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", prevKey)

	prevV1, err := fieldenc.EncryptV1WithKey("Bearer {{domain}}", prevKey)
	require.NoError(t, err)
	legacyV0 := legacyTemplateEncForTest(t, "legacy-secret", prevKey)
	currV1, err := fieldenc.EncryptV1WithKey("curr-secret", currKey)
	require.NoError(t, err)

	mapping := map[string]ColumnMappingEntry{
		"col-domain-uuid": {Key: "domain", Sequence: 1},
		"col-http-uuid":   {Key: "api_call", Sequence: 2},
	}
	colCfg := &ColumnConfig{
		Type: "http_endpoint",
		HTTPEndpoint: &HTTPEndpointConfig{
			URL:    "https://api.example.com/enrich",
			Method: "GET",
			Headers: map[string]string{
				"X-Prev-V1":   prevV1,
				"X-Legacy-V0": legacyV0,
				"X-Curr-V1":   currV1,
			},
		},
	}

	cfg, err := buildProcessorConfig(colCfg, "col-http-uuid", nil, "", mapping, false)
	require.NoError(t, err)
	ep, ok := cfg["http_endpoint"].(HTTPEndpointConfig)
	require.True(t, ok)

	for _, name := range []string{"X-Prev-V1", "X-Legacy-V0", "X-Curr-V1"} {
		require.True(t, fieldenc.IsEncryptedWithCurrentKey(ep.Headers[name], currKey),
			"%s must be re-encrypted under current key, got %q", name, ep.Headers[name])
	}

	ptPrev, err := fieldenc.DecryptStrictWithKeys(ep.Headers["X-Prev-V1"], currKey)
	require.NoError(t, err)
	require.Equal(t, "Bearer {{col-domain-uuid}}", ptPrev)

	ptLegacy, err := fieldenc.DecryptStrictWithKeys(ep.Headers["X-Legacy-V0"], currKey)
	require.NoError(t, err)
	require.Equal(t, "legacy-secret", ptLegacy)

	ptCurr, err := fieldenc.DecryptStrictWithKeys(ep.Headers["X-Curr-V1"], currKey)
	require.NoError(t, err)
	require.Equal(t, "curr-secret", ptCurr)
}

func TestBuildProcessorConfig_RejectsUndecryptableEncryptedHeaders(t *testing.T) {
	const currKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const wrongKey = "cccccccccccccccccccccccccccccccc"

	unknownV1, err := fieldenc.EncryptV1WithKey("secret", wrongKey)
	require.NoError(t, err)

	mapping := map[string]ColumnMappingEntry{
		"col-http-uuid": {Key: "api_call", Sequence: 1},
	}

	for _, tc := range []struct {
		name    string
		currKey string
		prevKey string
		header  string
	}{
		{name: "wrong key ciphertext", currKey: currKey, header: unknownV1},
		{name: "malformed enc prefix", currKey: currKey, header: "enc:not-base64!!!"},
		{name: "missing current key with previous key", currKey: "", prevKey: wrongKey, header: unknownV1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ENCRYPTION_KEY", tc.currKey)
			t.Setenv("ENCRYPTION_KEY_PREVIOUS", tc.prevKey)
			colCfg := &ColumnConfig{
				Type: "http_endpoint",
				HTTPEndpoint: &HTTPEndpointConfig{
					URL:    "https://api.example.com/enrich",
					Method: "GET",
					Headers: map[string]string{
						"Authorization": tc.header,
					},
				},
			}
			_, err := buildProcessorConfig(colCfg, "col-http-uuid", nil, "", mapping, false)
			require.Error(t, err)
		})
	}
}

func TestConvertFormulaIDsToUUIDs_KeepsOptionalMarker(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"uuid-1": {Key: "company_name", Sequence: 1},
	}
	require.Equal(t, "{{uuid-1?}}", convertFormulaIDsToUUIDs("{{company_name?}}", mapping))
	require.Equal(t, "{{uuid-1}}", convertFormulaIDsToUUIDs("{{company_name}}", mapping))
	require.Equal(t, "{{nope?}}", convertFormulaIDsToUUIDs("{{nope?}}", mapping))
}
