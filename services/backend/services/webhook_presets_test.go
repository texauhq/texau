package services

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestPresetCatalog(t *testing.T) {
	presets := GetWebhookPresets()
	require.Len(t, presets, 6)

	expectedKeys := []string{"rb2b", "typeform", "intercom", "beehiiv", "calendly", "browse_ai"}
	actualKeys := make([]string, 0, len(presets))
	byKey := make(map[string]WebhookPreset, len(presets))
	for _, p := range presets {
		actualKeys = append(actualKeys, p.Key)
		byKey[p.Key] = p
	}
	assert.ElementsMatch(t, expectedKeys, actualKeys)

	validSecret := "0123456789abcdef"

	for _, p := range presets {
		t.Run(p.Key, func(t *testing.T) {
			assert.NotEmpty(t, p.Name)
			assert.NotEmpty(t, p.Description)
			assert.NotEmpty(t, p.AuthType)
			assert.NotEmpty(t, p.SetupInstructions)
			assert.NotEmpty(t, p.DefaultColumns)
			assert.NotEmpty(t, p.SamplePayload)

			// AuthType and SignatureHeader must be accepted by normalizeIncomingWebhookAuth
			authObj := map[string]interface{}{
				"type":   p.AuthType,
				"secret": validSecret,
			}
			if p.SignatureHeader != "" {
				authObj["header"] = p.SignatureHeader
			}
			_, err := normalizeIncomingWebhookAuth(authObj, nil)
			assert.NoError(t, err, "preset %s auth_type/signature_header must be valid", p.Key)

			// Every default column's payload_path must resolve against sample_payload
			for _, col := range p.DefaultColumns {
				assert.NotEmpty(t, col.Name)
				assert.NotEmpty(t, col.Type)
				assert.NotEmpty(t, col.PayloadPath)
				val, exists := extractWebhookPayloadValue(p.SamplePayload, col.PayloadPath)
				assert.True(t, exists, "preset %s column %q path %q should exist in sample_payload", p.Key, col.Name, col.PayloadPath)
				assert.NotNil(t, val, "preset %s column %q path %q should resolve to non-nil value", p.Key, col.Name, col.PayloadPath)
			}
		})
	}

	// Verify vendor-specific auth types & signature headers called out in spec
	assert.Equal(t, webhookAuthTypeHMACSHA1, byKey["intercom"].AuthType)
	assert.Equal(t, "X-Hub-Signature", byKey["intercom"].SignatureHeader)
	assert.Equal(t, webhookAuthTypeHMACSHA256Base64, byKey["typeform"].AuthType)
	assert.Equal(t, "Typeform-Signature", byKey["typeform"].SignatureHeader)
	assert.Equal(t, webhookAuthTypeHMACCalendly, byKey["calendly"].AuthType)
	assert.Equal(t, "Calendly-Webhook-Signature", byKey["calendly"].SignatureHeader)
	assert.Equal(t, webhookAuthTypeBearer, byKey["beehiiv"].AuthType)
	assert.Equal(t, "Authorization", byKey["beehiiv"].SignatureHeader)
}

func TestPresetCatalog_GoldenVendorSignatures(t *testing.T) {
	presets := GetWebhookPresets()
	byKey := make(map[string]WebhookPreset, len(presets))
	for _, p := range presets {
		byKey[p.Key] = p
	}
	secret := "0123456789abcdef"

	cases := []struct {
		key       string
		sign      func(body []byte) string
		tamperSig string
	}{
		{
			key: "calendly",
			sign: func(body []byte) string {
				ts := strconv.FormatInt(time.Now().Unix(), 10)
				return "t=" + ts + ",v1=" + hex.EncodeToString(signWebhookPayload([]byte(ts+"."+string(body)), secret))
			},
			tamperSig: "t=" + strconv.FormatInt(time.Now().Unix(), 10) + ",v1=deadbeef",
		},
		{
			key: "intercom",
			sign: func(body []byte) string {
				return "sha1=" + hex.EncodeToString(signWebhookPayloadSHA1(body, secret))
			},
			tamperSig: "sha1=deadbeef",
		},
		{
			key: "typeform",
			sign: func(body []byte) string {
				return "sha256=" + base64.StdEncoding.EncodeToString(signWebhookPayload(body, secret))
			},
			tamperSig: "sha256=" + base64.StdEncoding.EncodeToString([]byte("wrong")),
		},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			p := byKey[tc.key]
			body, err := json.Marshal(p.SamplePayload)
			require.NoError(t, err)

			normalized, err := normalizeIncomingWebhookAuth(map[string]interface{}{
				"type":   p.AuthType,
				"secret": secret,
				"header": p.SignatureHeader,
			}, nil)
			require.NoError(t, err)
			auth := models.Base64JSONB(normalized)

			headers := http.Header{}
			headers.Set(p.SignatureHeader, tc.sign(body))
			sig := resolveWebhookSignature(auth, "", headers)
			assert.NoError(t, authenticateWebhook(auth, body, sig, ""))

			badHeaders := http.Header{}
			badHeaders.Set(p.SignatureHeader, tc.tamperSig)
			badSig := resolveWebhookSignature(auth, "", badHeaders)
			assert.Error(t, authenticateWebhook(auth, body, badSig, ""))
		})
	}
}

func TestPresetCatalog_ReturnsIndependentCopy(t *testing.T) {
	first := GetWebhookPresets()
	first[0].Name = "mutated"
	first[0].DefaultColumns[0].Name = "mutated"
	first[0].SamplePayload["__mutated__"] = true

	second := GetWebhookPresets()
	assert.NotEqual(t, "mutated", second[0].Name)
	assert.NotEqual(t, "mutated", second[0].DefaultColumns[0].Name)
	_, leaked := second[0].SamplePayload["__mutated__"]
	assert.False(t, leaked)
}
