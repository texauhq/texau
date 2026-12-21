package services

import (
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestAuthenticateWebhook(t *testing.T) {
	body := []byte(`{"key": "value", "nested": {"data": 123}}`)
	validSig := hex.EncodeToString(signWebhookPayload(body, "secret123"))
	validSHA1Sig := hex.EncodeToString(signWebhookPayloadSHA1(body, "secret123"))
	validBase64Sig := base64.StdEncoding.EncodeToString(signWebhookPayload(body, "secret123"))
	nowUnix := time.Now().Unix()
	calendlyTimestamp := strconv.FormatInt(nowUnix, 10)
	calendlyTamperedTimestamp := strconv.FormatInt(nowUnix+1, 10)
	calendlyStaleTimestamp := strconv.FormatInt(nowUnix-int64((6*time.Minute).Seconds()), 10)
	validCalendlySig := "t=" + calendlyTimestamp + ",v1=" + hex.EncodeToString(signWebhookPayload([]byte(calendlyTimestamp+"."+string(body)), "secret123"))
	staleCalendlySig := "t=" + calendlyStaleTimestamp + ",v1=" + hex.EncodeToString(signWebhookPayload([]byte(calendlyStaleTimestamp+"."+string(body)), "secret123"))
	hmacAuth := models.Base64JSONB{"type": "hmac", "secret": "secret123"}
	hmacSHA1Auth := models.Base64JSONB{"type": "hmac_sha1", "secret": "secret123"}
	hmacBase64Auth := models.Base64JSONB{"type": "hmac_sha256_base64", "secret": "secret123"}
	hmacCalendlyAuth := models.Base64JSONB{"type": "hmac_calendly", "secret": "secret123"}
	bearerAuth := models.Base64JSONB{"type": "bearer", "secret": "token123"}

	tests := []struct {
		name      string
		auth      models.Base64JSONB
		body      []byte
		signature string
		wantErr   bool
	}{
		{"hmac valid signature", hmacAuth, body, validSig, false},
		{"hmac valid signature with sha256= prefix", hmacAuth, body, "sha256=" + validSig, false},
		{"hmac wrong secret", models.Base64JSONB{"type": "hmac", "secret": "other"}, body, validSig, true},
		{"hmac tampered body", hmacAuth, []byte(`{"key": "other"}`), validSig, true},
		{"hmac malformed signature", hmacAuth, body, "not-hex-encoded", true},
		{"hmac missing signature", hmacAuth, body, "", true},
		{"hmac_sha1 valid signature", hmacSHA1Auth, body, validSHA1Sig, false},
		{"hmac_sha1 valid signature with sha1= prefix", hmacSHA1Auth, body, "sha1=" + validSHA1Sig, false},
		{"hmac_sha1 wrong secret", models.Base64JSONB{"type": "hmac_sha1", "secret": "other"}, body, validSHA1Sig, true},
		{"hmac_sha1 tampered body", hmacSHA1Auth, []byte(`{"key": "other"}`), validSHA1Sig, true},
		{"hmac_sha1 malformed signature", hmacSHA1Auth, body, "not-hex-encoded", true},
		{"hmac_sha1 missing signature", hmacSHA1Auth, body, "", true},
		{"hmac_sha1 without secret is rejected", models.Base64JSONB{"type": "hmac_sha1"}, body, validSHA1Sig, true},
		{"hmac_sha256_base64 valid signature", hmacBase64Auth, body, validBase64Sig, false},
		{"hmac_sha256_base64 valid signature with sha256= prefix", hmacBase64Auth, body, "sha256=" + validBase64Sig, false},
		{"hmac_sha256_base64 wrong secret", models.Base64JSONB{"type": "hmac_sha256_base64", "secret": "other"}, body, validBase64Sig, true},
		{"hmac_sha256_base64 tampered body", hmacBase64Auth, []byte(`{"key": "other"}`), validBase64Sig, true},
		{"hmac_sha256_base64 malformed signature", hmacBase64Auth, body, "!!!not-base64!!!", true},
		{"hmac_sha256_base64 missing signature", hmacBase64Auth, body, "", true},
		{"hmac_sha256_base64 without secret is rejected", models.Base64JSONB{"type": "hmac_sha256_base64"}, body, validBase64Sig, true},
		{"hmac_calendly valid signature", hmacCalendlyAuth, body, validCalendlySig, false},
		{"hmac_calendly valid signature with spaces", hmacCalendlyAuth, body, "t=" + calendlyTimestamp + ", v1=" + hex.EncodeToString(signWebhookPayload([]byte(calendlyTimestamp+"."+string(body)), "secret123")), false},
		{"hmac_calendly wrong secret", models.Base64JSONB{"type": "hmac_calendly", "secret": "other"}, body, validCalendlySig, true},
		{"hmac_calendly tampered body", hmacCalendlyAuth, []byte(`{"key": "other"}`), validCalendlySig, true},
		{"hmac_calendly tampered timestamp", hmacCalendlyAuth, body, "t=" + calendlyTamperedTimestamp + ",v1=" + hex.EncodeToString(signWebhookPayload([]byte(calendlyTimestamp+"."+string(body)), "secret123")), true},
		{"hmac_calendly expired timestamp", hmacCalendlyAuth, body, staleCalendlySig, true},
		{"hmac_calendly missing timestamp", hmacCalendlyAuth, body, "v1=" + validSig, true},
		{"hmac_calendly missing v1", hmacCalendlyAuth, body, "t=" + calendlyTimestamp, true},
		{"hmac_calendly non-numeric timestamp", hmacCalendlyAuth, body, "t=not-a-number,v1=" + validSig, true},
		{"hmac_calendly invalid hex", hmacCalendlyAuth, body, "t=" + calendlyTimestamp + ",v1=not-hex", true},
		{"hmac_calendly empty signature", hmacCalendlyAuth, body, "", true},
		{"hmac_calendly without secret is rejected", models.Base64JSONB{"type": "hmac_calendly"}, body, validCalendlySig, true},
		{"bearer valid token", bearerAuth, body, "token123", false},
		{"bearer valid token with prefix", bearerAuth, body, "Bearer token123", false},
		{"bearer invalid token", bearerAuth, body, "wrong", true},
		{"bearer empty token", bearerAuth, body, "", true},
		{"none is not enforced", models.Base64JSONB{"type": "none"}, body, "", false},
		{"missing auth is not enforced", nil, body, "", false},
		{"legacy api-key is enforced like bearer", models.Base64JSONB{"type": "api-key", "secret": "token123"}, body, "token123", false},
		{"legacy api-key with prefix", models.Base64JSONB{"type": "api-key", "secret": "token123"}, body, "Bearer token123", false},
		{"legacy api-key wrong token", models.Base64JSONB{"type": "api-key", "secret": "token123"}, body, "wrong", true},
		{"legacy api-key without secret is rejected", models.Base64JSONB{"type": "api-key"}, body, "", true},
		{"unknown type is rejected", models.Base64JSONB{"type": "basic", "secret": "token123"}, body, "token123", true},
		{"hmac without secret is rejected", models.Base64JSONB{"type": "hmac"}, body, hex.EncodeToString(signWebhookPayload(body, "")), true},
		{"bearer without secret is rejected", models.Base64JSONB{"type": "bearer"}, body, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := authenticateWebhook(tt.auth, tt.body, tt.signature, "")
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestNormalizeIncomingWebhookAuth(t *testing.T) {
	long := "0123456789abcdef"
	stored := models.Base64JSONB{"type": "bearer", "secret": "stored-secret-value"}

	tests := []struct {
		name    string
		auth    interface{}
		stored  models.Base64JSONB
		want    map[string]interface{}
		wantErr bool
	}{
		{"absent", nil, nil, nil, false},
		{"none", map[string]interface{}{"type": "none", "secret": "ignored"}, nil, nil, false},
		{"empty type", map[string]interface{}{}, nil, nil, false},
		{"hmac", map[string]interface{}{"type": "hmac", "secret": long, "extra": "dropped"}, nil, map[string]interface{}{"type": "hmac", "secret": long}, false},
		{"bearer", map[string]interface{}{"type": "bearer", "secret": long}, nil, map[string]interface{}{"type": "bearer", "secret": long}, false},
		{"secret too short", map[string]interface{}{"type": "bearer", "secret": "short"}, nil, nil, true},
		{"secret missing", map[string]interface{}{"type": "hmac"}, nil, nil, true},
		{"api-key is stored as bearer", map[string]interface{}{"type": "api-key", "secret": long}, nil, map[string]interface{}{"type": "bearer", "secret": long}, false},
		{"api-key secret too short", map[string]interface{}{"type": "api-key", "secret": "short"}, nil, nil, true},
		{"api-key keeps stored legacy secret", map[string]interface{}{"type": "api-key"}, models.Base64JSONB{"type": "api-key", "secret": "stored-secret-value"}, map[string]interface{}{"type": "bearer", "secret": "stored-secret-value"}, false},
		{"unknown type", map[string]interface{}{"type": "basic", "secret": long}, nil, nil, true},
		{"not an object", "bearer", nil, nil, true},
		{"omitted secret keeps stored one of same type", map[string]interface{}{"type": "bearer"}, stored, map[string]interface{}{"type": "bearer", "secret": "stored-secret-value"}, false},
		{"omitted secret does not borrow across types", map[string]interface{}{"type": "hmac"}, stored, nil, true},
		{"hmac_sha1 with custom header", map[string]interface{}{"type": "hmac_sha1", "secret": long, "header": "X-Hub-Signature"}, nil, map[string]interface{}{"type": "hmac_sha1", "secret": long, "header": "X-Hub-Signature"}, false},
		{"hmac_sha256_base64 with custom header trimmed", map[string]interface{}{"type": "hmac_sha256_base64", "secret": long, "header": "  Typeform-Signature  "}, nil, map[string]interface{}{"type": "hmac_sha256_base64", "secret": long, "header": "Typeform-Signature"}, false},
		{"hmac_sha1 secret too short", map[string]interface{}{"type": "hmac_sha1", "secret": "short"}, nil, nil, true},
		{"hmac_sha256_base64 secret too short", map[string]interface{}{"type": "hmac_sha256_base64", "secret": "short"}, nil, nil, true},
		{"hmac_sha1 keeps stored secret of same type", map[string]interface{}{"type": "hmac_sha1", "header": "X-Hub-Signature"}, models.Base64JSONB{"type": "hmac_sha1", "secret": long}, map[string]interface{}{"type": "hmac_sha1", "secret": long, "header": "X-Hub-Signature"}, false},
		{"hmac_sha1 does not borrow hmac secret", map[string]interface{}{"type": "hmac_sha1"}, models.Base64JSONB{"type": "hmac", "secret": long}, nil, true},
		{"hmac_calendly with custom header", map[string]interface{}{"type": "hmac_calendly", "secret": long, "header": "Calendly-Webhook-Signature"}, nil, map[string]interface{}{"type": "hmac_calendly", "secret": long, "header": "Calendly-Webhook-Signature"}, false},
		{"hmac_calendly secret too short", map[string]interface{}{"type": "hmac_calendly", "secret": "short"}, nil, nil, true},
		{"omitted header preserves stored custom header when auth type matches", map[string]interface{}{"type": "hmac_sha256_base64"}, models.Base64JSONB{"type": "hmac_sha256_base64", "secret": long, "header": "Typeform-Signature"}, map[string]interface{}{"type": "hmac_sha256_base64", "secret": long, "header": "Typeform-Signature"}, false},
		{"omitted header does not borrow stored header across different auth types", map[string]interface{}{"type": "hmac", "secret": long}, models.Base64JSONB{"type": "hmac_sha1", "secret": long, "header": "X-Hub-Signature"}, map[string]interface{}{"type": "hmac", "secret": long}, false},
		{"explicit empty header clears stored custom header", map[string]interface{}{"type": "hmac_sha1", "header": "   "}, models.Base64JSONB{"type": "hmac_sha1", "secret": long, "header": "X-Hub-Signature"}, map[string]interface{}{"type": "hmac_sha1", "secret": long}, false},
		{"explicit nil header clears stored custom header", map[string]interface{}{"type": "hmac_sha1", "header": nil}, models.Base64JSONB{"type": "hmac_sha1", "secret": long, "header": "X-Hub-Signature"}, map[string]interface{}{"type": "hmac_sha1", "secret": long}, false},
		{"empty header omitted", map[string]interface{}{"type": "hmac", "secret": long, "header": "   "}, nil, map[string]interface{}{"type": "hmac", "secret": long}, false},
		{"non-string header rejected", map[string]interface{}{"type": "hmac", "secret": long, "header": 123}, nil, nil, true},
		{"invalid header with spaces rejected", map[string]interface{}{"type": "hmac", "secret": long, "header": "Bad Header"}, nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeIncomingWebhookAuth(tt.auth, tt.stored)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestResolveWebhookSignature(t *testing.T) {
	headers := http.Header{}
	headers.Set("Typeform-Signature", "sha256=tf-sig")
	headers.Set("X-Hub-Signature", "sha1=ic-sig")
	headers.Set("X-Webhook-Signature", "default-sig")
	headers.Set("Authorization", "Bearer auth-sig")

	tests := []struct {
		name       string
		auth       models.Base64JSONB
		defaultSig string
		headers    http.Header
		want       string
	}{
		{
			name:       "custom header Typeform-Signature wins over default",
			auth:       models.Base64JSONB{"type": "hmac_sha256_base64", "header": "Typeform-Signature"},
			defaultSig: "default-sig",
			headers:    headers,
			want:       "sha256=tf-sig",
		},
		{
			name:       "custom header lookup is case-insensitive",
			auth:       models.Base64JSONB{"type": "hmac_sha1", "header": "x-hub-signature"},
			defaultSig: "default-sig",
			headers:    headers,
			want:       "sha1=ic-sig",
		},
		{
			name:       "missing custom header fails closed without falling back to default",
			auth:       models.Base64JSONB{"type": "hmac", "header": "X-Missing-Header"},
			defaultSig: "default-sig",
			headers:    headers,
			want:       "",
		},
		{
			name:       "unset custom header uses defaultSig",
			auth:       models.Base64JSONB{"type": "hmac"},
			defaultSig: "default-sig",
			headers:    headers,
			want:       "default-sig",
		},
		{
			name:       "unset custom header with empty defaultSig reads X-Webhook-Signature from headers",
			auth:       models.Base64JSONB{"type": "hmac"},
			defaultSig: "",
			headers:    headers,
			want:       "default-sig",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, resolveWebhookSignature(tt.auth, tt.defaultSig, tt.headers))
		})
	}
}

func TestAuthenticateWebhook_GoldenVendorFormats(t *testing.T) {
	secret := "0123456789abcdef"

	t.Run("Calendly t=<unix>,v1=<hex>", func(t *testing.T) {
		body := []byte(`{"event":"invitee.created","payload":{"email":"jordan@northstar.co"}}`)
		fixedNow := time.Unix(1700000000, 0)
		// Golden HMAC-SHA256("1700000000." + body, "0123456789abcdef")
		sigHex := hex.EncodeToString(signWebhookPayload([]byte("1700000000."+string(body)), secret))
		headerVal := "t=1700000000,v1=" + sigHex

		auth := models.Base64JSONB{
			"type":   webhookAuthTypeHMACCalendly,
			"secret": secret,
			"header": "Calendly-Webhook-Signature",
		}
		headers := http.Header{}
		headers.Set("Calendly-Webhook-Signature", headerVal)

		resolved := resolveWebhookSignature(auth, "", headers)
		assert.Equal(t, headerVal, resolved)
		assert.NoError(t, verifyCalendlyWebhookSignatureAt(body, secret, resolved, fixedNow))
		assert.NoError(t, verifyCalendlyWebhookSignatureAt(body, secret, resolved, fixedNow.Add(5*time.Minute)))
		assert.NoError(t, verifyCalendlyWebhookSignatureAt(body, secret, resolved, fixedNow.Add(-5*time.Minute)))
		assert.Error(t, verifyCalendlyWebhookSignatureAt(body, secret, resolved, fixedNow.Add(5*time.Minute+time.Second)))
		assert.Error(t, verifyCalendlyWebhookSignatureAt(body, secret, resolved, fixedNow.Add(-5*time.Minute-time.Second)))
		assert.Error(t, authenticateWebhook(auth, body, resolved, "")) // stale vs wall clock
	})

	t.Run("Intercom sha1=<hex>", func(t *testing.T) {
		body := []byte(`{"topic":"contact.user.created","data":{"item":{"email":"sam.chen@globex.io"}}}`)
		headerVal := "sha1=" + hex.EncodeToString(signWebhookPayloadSHA1(body, secret))

		auth := models.Base64JSONB{
			"type":   webhookAuthTypeHMACSHA1,
			"secret": secret,
			"header": "X-Hub-Signature",
		}
		headers := http.Header{}
		headers.Set("X-Hub-Signature", headerVal)

		resolved := resolveWebhookSignature(auth, "", headers)
		assert.Equal(t, headerVal, resolved)
		assert.NoError(t, authenticateWebhook(auth, body, resolved, ""))
	})

	t.Run("Typeform sha256=<b64>", func(t *testing.T) {
		body := []byte(`{"event_id":"01J1TYPEFORMEVENT00001","event_type":"form_response"}`)
		headerVal := "sha256=" + base64.StdEncoding.EncodeToString(signWebhookPayload(body, secret))

		auth := models.Base64JSONB{
			"type":   webhookAuthTypeHMACSHA256Base64,
			"secret": secret,
			"header": "Typeform-Signature",
		}
		headers := http.Header{}
		headers.Set("Typeform-Signature", headerVal)

		resolved := resolveWebhookSignature(auth, "", headers)
		assert.Equal(t, headerVal, resolved)
		assert.NoError(t, authenticateWebhook(auth, body, resolved, ""))
	})
}

func TestAuthenticateWebhookHMACTimestamp(t *testing.T) {
	secret := "0123456789abcdef-secret"
	now := time.Unix(1_700_000_000, 0)
	body := []byte(`{"a":1}`)
	ts := strconv.FormatInt(now.Unix(), 10)
	sign := func(b []byte) string { return hex.EncodeToString(signWebhookPayload(b, secret)) }
	auth := models.Base64JSONB{"type": "hmac", "secret": secret}
	strict := models.Base64JSONB{"type": "hmac", "secret": secret, "require_timestamp": true}

	// legacy body-only signature still works when a timestamp is not required
	assert.NoError(t, authenticateWebhookAt(auth, body, sign(body), "", now))
	// signed timestamp accepted inside the window, refused outside it
	assert.NoError(t, authenticateWebhookAt(auth, body, sign([]byte(ts+"."+string(body))), ts, now))
	old := strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10)
	assert.Error(t, authenticateWebhookAt(auth, body, sign([]byte(old+"."+string(body))), old, now))
	// a timestamp header cannot be bolted onto a body-only signature
	assert.Error(t, authenticateWebhookAt(auth, body, sign(body), ts, now))
	// require_timestamp refuses the body-only form
	assert.Error(t, authenticateWebhookAt(strict, body, sign(body), "", now))
	assert.NoError(t, authenticateWebhookAt(strict, body, sign([]byte(ts+"."+string(body))), ts, now))
	assert.True(t, webhookSignatureIsTimestamped(auth, ts))
	assert.False(t, webhookSignatureIsTimestamped(auth, ""))
}
