package services

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Incoming webhook auth types, stored in WebhookConfig.Auth["type"]
const (
	webhookAuthTypeNone             = "none"
	webhookAuthTypeHMAC             = "hmac"
	webhookAuthTypeHMACSHA1         = "hmac_sha1"
	webhookAuthTypeHMACSHA256Base64 = "hmac_sha256_base64"
	webhookAuthTypeHMACCalendly     = "hmac_calendly"
	webhookAuthTypeBearer           = "bearer"
	// webhookAuthTypeAPIKey is the legacy name the web form saved for a shared secret. It is
	// stored as bearer from now on, and enforced as bearer when an old config still has it.
	webhookAuthTypeAPIKey = "api-key"
)

// minWebhookSecretLength is the shortest shared secret accepted for hmac and bearer auth.
const minWebhookSecretLength = 16

// maxWebhookHeaderNameLength caps custom signature header names stored in auth["header"].
const maxWebhookHeaderNameLength = 128

// calendlySignatureMaxAge is the 5-minute replay window for Calendly's "t=" timestamp.
const calendlySignatureMaxAge = 5 * time.Minute

// webhookReplayWindow is the accepted clock skew for signed timestamps on custom hmac webhooks.
const webhookReplayWindow = 5 * time.Minute

// WebhookTimestampHeader carries the unix-seconds timestamp a custom hmac sender signs into the request.
const WebhookTimestampHeader = "X-Webhook-Timestamp"

// webhookSignatureIsTimestamped reports whether the request's signature covers a timestamp, so a
// captured copy can be rejected as a replay: hmac_calendly always, custom hmac when the sender
// supplied X-Webhook-Timestamp.
func webhookSignatureIsTimestamped(auth models.Base64JSONB, timestamp string) bool {
	authType, _ := auth["type"].(string)
	return authType == webhookAuthTypeHMACCalendly || (authType == webhookAuthTypeHMAC && timestamp != "")
}

// WebhookSignatureHeader carries the HMAC signature or bearer token of an incoming webhook request
const WebhookSignatureHeader = "X-Webhook-Signature"

// authenticateWebhook verifies an incoming webhook request against the config's auth settings.
//   - hmac: hex SHA-256 HMAC of the raw body (optionally prefixed with "sha256="). When the sender adds
//     X-Webhook-Timestamp (unix seconds), the HMAC covers "<timestamp>.<body>" and must be within 5 minutes;
//     auth["require_timestamp"]=true makes that mandatory so a body-only signature is refused
//   - hmac_sha1: hex SHA-1 HMAC of the raw body (optionally prefixed with "sha1=", e.g. Intercom X-Hub-Signature)
//   - hmac_sha256_base64: base64 SHA-256 HMAC of the raw body (optionally prefixed with "sha256=", e.g. Typeform Typeform-Signature)
//   - hmac_calendly: timestamped hex SHA-256 HMAC in "t=<timestamp>,v1=<hex>" format over "<t>.<body>" (Calendly-Webhook-Signature)
//   - bearer (or legacy api-key): shared secret (optionally prefixed with "Bearer ")
//
// A config with no auth, or type "none", is open by design. Any other type, or any authenticated
// type without a secret, is rejected so a misconfigured webhook never silently accepts
// unauthenticated requests.
func authenticateWebhook(auth models.Base64JSONB, body []byte, signature, timestamp string) error {
	return authenticateWebhookAt(auth, body, signature, timestamp, time.Now())
}

func authenticateWebhookAt(auth models.Base64JSONB, body []byte, signature, timestamp string, now time.Time) error {
	authType, _ := auth["type"].(string)
	secret, _ := auth["secret"].(string)
	if authType == webhookAuthTypeAPIKey {
		authType = webhookAuthTypeBearer
	}

	switch authType {
	case "", webhookAuthTypeNone:
		return nil
	case webhookAuthTypeHMAC, webhookAuthTypeHMACSHA1, webhookAuthTypeHMACSHA256Base64, webhookAuthTypeHMACCalendly, webhookAuthTypeBearer:
		if secret == "" {
			return fmt.Errorf("webhook auth type %q has no secret configured", authType)
		}
	default:
		return fmt.Errorf("unsupported webhook auth type %q", authType)
	}

	switch authType {
	case webhookAuthTypeHMAC:
		sig, err := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
		if err != nil {
			return fmt.Errorf("invalid signature encoding: %w", err)
		}
		signed := body
		switch required, _ := auth["require_timestamp"].(bool); {
		case timestamp != "":
			tsSec, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
			if err != nil {
				return fmt.Errorf("invalid webhook timestamp: %w", err)
			}
			if ts := time.Unix(tsSec, 0); ts.Before(now.Add(-webhookReplayWindow)) || ts.After(now.Add(webhookReplayWindow)) {
				return errors.New("webhook timestamp outside 5-minute replay window")
			}
			signed = []byte(strings.TrimSpace(timestamp) + "." + string(body))
		case required:
			return errors.New("webhook timestamp header is required")
		}
		if !hmac.Equal(sig, signWebhookPayload(signed, secret)) {
			return errors.New("invalid HMAC signature")
		}
	case webhookAuthTypeHMACSHA1:
		sig, err := hex.DecodeString(strings.TrimPrefix(signature, "sha1="))
		if err != nil {
			return fmt.Errorf("invalid signature encoding: %w", err)
		}
		if !hmac.Equal(sig, signWebhookPayloadSHA1(body, secret)) {
			return errors.New("invalid HMAC-SHA1 signature")
		}
	case webhookAuthTypeHMACSHA256Base64:
		sig, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(signature, "sha256="))
		if err != nil {
			return fmt.Errorf("invalid signature encoding: %w", err)
		}
		if !hmac.Equal(sig, signWebhookPayload(body, secret)) {
			return errors.New("invalid HMAC-SHA256 base64 signature")
		}
	case webhookAuthTypeHMACCalendly:
		if err := verifyCalendlyWebhookSignatureAt(body, secret, signature, now); err != nil {
			return err
		}
	case webhookAuthTypeBearer:
		token := signature
		if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
			token = token[7:]
		}
		if subtle.ConstantTimeCompare([]byte(token), []byte(secret)) != 1 {
			return errors.New("invalid bearer token")
		}
	}

	return nil
}

// verifyCalendlyWebhookSignatureAt validates Calendly's "Calendly-Webhook-Signature" header
// ("t=<timestamp>,v1=<hex_sig>"), enforcing a ±5 minute replay window around now and computing
// HMAC-SHA256("<t>." + body, secret) in constant time.
func verifyCalendlyWebhookSignatureAt(body []byte, secret, signature string, now time.Time) error {
	var timestamp, v1Hex string
	for _, part := range strings.Split(signature, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "t":
			timestamp = strings.TrimSpace(v)
		case "v1":
			v1Hex = strings.TrimSpace(v)
		}
	}
	if timestamp == "" || v1Hex == "" {
		return errors.New("invalid Calendly signature format: missing t or v1")
	}
	tsSec, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid Calendly timestamp: %w", err)
	}
	ts := time.Unix(tsSec, 0)
	if ts.Before(now.Add(-calendlySignatureMaxAge)) || ts.After(now.Add(calendlySignatureMaxAge)) {
		return errors.New("Calendly webhook timestamp outside 5-minute replay window") //nolint:staticcheck // user-facing message
	}
	sig, err := hex.DecodeString(v1Hex)
	if err != nil {
		return fmt.Errorf("invalid Calendly signature encoding: %w", err)
	}
	signedPayload := make([]byte, 0, len(timestamp)+1+len(body))
	signedPayload = append(signedPayload, timestamp...)
	signedPayload = append(signedPayload, '.')
	signedPayload = append(signedPayload, body...)
	if !hmac.Equal(sig, signWebhookPayload(signedPayload, secret)) {
		return errors.New("invalid Calendly HMAC signature")
	}
	return nil
}

// webhookVendorSignatureHeaders is the header each vendor-specific auth type signs with by default.
// Keep it in step with defaultHeaderForAuthType in the web app's webhookAuthUtils.ts.
var webhookVendorSignatureHeaders = map[string]string{
	webhookAuthTypeHMACSHA1:         "X-Hub-Signature",
	webhookAuthTypeHMACSHA256Base64: "Typeform-Signature",
	webhookAuthTypeHMACCalendly:     "Calendly-Webhook-Signature",
}

// resolveWebhookSignature selects the signature/token header value to verify for an incoming
// webhook request. When auth["header"] is configured, only that header is inspected (case-insensitively)
// so a missing custom header fails closed instead of falling back to X-Webhook-Signature or Authorization.
// When auth["header"] is unset, defaultSig (typically X-Webhook-Signature with Authorization fallback) is used.
func resolveWebhookSignature(auth models.Base64JSONB, defaultSig string, headers http.Header) string {
	if customHeader, _ := auth["header"].(string); strings.TrimSpace(customHeader) != "" {
		return lookupHeaderCaseInsensitive(headers, strings.TrimSpace(customHeader))
	}
	// The vendor-specific types have their own default header, which the web form shows when the
	// header field is left blank. Read it first so a config saved that way accepts the vendor's requests.
	authType, _ := auth["type"].(string)
	if vendorHeader := webhookVendorSignatureHeaders[authType]; vendorHeader != "" {
		if sig := lookupHeaderCaseInsensitive(headers, vendorHeader); sig != "" {
			return sig
		}
	}
	if defaultSig != "" {
		return defaultSig
	}
	if sig := lookupHeaderCaseInsensitive(headers, WebhookSignatureHeader); sig != "" {
		return sig
	}
	return lookupHeaderCaseInsensitive(headers, "Authorization")
}

// lookupHeaderCaseInsensitive reads a header value by name, tolerating both canonical and
// non-canonical map keys in http.Header.
func lookupHeaderCaseInsensitive(headers http.Header, name string) string {
	if len(headers) == 0 || name == "" {
		return ""
	}
	if val := headers.Get(name); val != "" {
		return val
	}
	for k, vals := range headers {
		if strings.EqualFold(k, name) && len(vals) > 0 {
			return vals[0]
		}
	}
	return ""
}

// signWebhookPayload returns the HMAC-SHA256 of body keyed with secret
func signWebhookPayload(body []byte, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return mac.Sum(nil)
}

// signWebhookPayloadSHA1 returns the HMAC-SHA1 of body keyed with secret
func signWebhookPayloadSHA1(body []byte, secret string) []byte {
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write(body)
	return mac.Sum(nil)
}

// isValidWebhookHeaderName checks that a custom HTTP header name contains only valid RFC 7230 token characters.
func isValidWebhookHeaderName(name string) bool {
	if len(name) == 0 || len(name) > maxWebhookHeaderNameLength {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

// normalizeIncomingWebhookAuth validates the auth object of an incoming webhook and returns the
// value to store. Accepted types: none/absent, hmac, hmac_sha1, hmac_sha256_base64, hmac_calendly,
// bearer and the legacy api-key (stored as bearer); authenticated types need a secret of at least
// minWebhookSecretLength characters. When the secret or header is omitted and the stored config
// already uses the same type, the stored value is kept so an edit that does not resend them does
// not lose them. An optional custom signature header may be supplied in auth["header"]. A nil
// result means no authentication.
func normalizeIncomingWebhookAuth(auth interface{}, stored models.Base64JSONB) (map[string]interface{}, error) {
	if auth == nil {
		return nil, nil
	}
	raw, ok := auth.(map[string]interface{})
	if !ok {
		return nil, backenderr.NewValidationError("auth must be an object", nil)
	}
	authType, _ := raw["type"].(string)
	if authType == webhookAuthTypeAPIKey {
		authType = webhookAuthTypeBearer
	}
	switch authType {
	case "", webhookAuthTypeNone:
		return nil, nil
	case webhookAuthTypeHMAC, webhookAuthTypeHMACSHA1, webhookAuthTypeHMACSHA256Base64, webhookAuthTypeHMACCalendly, webhookAuthTypeBearer:
	default:
		return nil, backenderr.NewValidationError(`auth type must be "none", "hmac", "hmac_sha1", "hmac_sha256_base64", "hmac_calendly", "bearer" or "api-key"`, nil)
	}

	storedType, _ := stored["type"].(string)
	if storedType == webhookAuthTypeAPIKey {
		storedType = webhookAuthTypeBearer
	}

	secret, _ := raw["secret"].(string)
	if secret == "" && storedType == authType {
		secret, _ = stored["secret"].(string)
	}
	if len(secret) < minWebhookSecretLength {
		return nil, backenderr.NewValidationError(fmt.Sprintf("auth secret must be at least %d characters", minWebhookSecretLength), nil)
	}

	result := map[string]interface{}{
		"type":   authType,
		"secret": secret,
	}
	if authType == webhookAuthTypeHMAC {
		required, present := raw["require_timestamp"].(bool)
		if !present && storedType == authType {
			required, _ = stored["require_timestamp"].(bool)
		}
		if required {
			result["require_timestamp"] = true
		}
	}

	if rawHeader, exists := raw["header"]; exists {
		if rawHeader != nil {
			headerStr, ok := rawHeader.(string)
			if !ok {
				return nil, backenderr.NewValidationError("auth header must be a string", nil)
			}
			headerStr = strings.TrimSpace(headerStr)
			if headerStr != "" {
				if !isValidWebhookHeaderName(headerStr) {
					return nil, backenderr.NewValidationError("auth header must be a valid HTTP header name", nil)
				}
				result["header"] = headerStr
			}
		}
	} else if storedType == authType {
		if storedHeader, ok := stored["header"].(string); ok {
			storedHeader = strings.TrimSpace(storedHeader)
			if storedHeader != "" && isValidWebhookHeaderName(storedHeader) {
				result["header"] = storedHeader
			}
		}
	}

	return result, nil
}
