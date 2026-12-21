package bundlevalidator

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
)

// RFC 7230 Section 3.2.6 header field-name token characters.
var rfc7230HeaderRegex = regexp.MustCompile(`^[!#$%&'*+\-.^_` + "`" + `|~0-9A-Za-z]+$`)

// htmlTagRegex matches HTML/XML tags (including <script>, <img ...>, </script>)
// without false-positiving on plain comparisons like "a < b".
var htmlTagRegex = regexp.MustCompile(`(?i)</?[a-z][a-z0-9-]*(?:\s[^>]*)?/?>|javascript:|vbscript:|on[a-z]+\s*=`)

var templateExprRegex = regexp.MustCompile(`\{\{[^{}]+\}\}|\$\{[^{}]+\}`)

var knownSecretPrefixes = []string{
	"sk-",
	"sk_live_",
	"sk_test_",
	"pk_live_",
	"ghp_",
	"gho_",
	"ghu_",
	"ghs_",
	"ghr_",
	"github_pat_",
	"xoxb-",
	"xoxp-",
	"xoxa-",
	"xoxr-",
	"xoxs-",
	"AIza",
	"SG.",
	"sq0atp-",
	"sq0csp-",
	"npm_",
	"pypi-",
	"-----BEGIN ",
}

var awsKeyRegex = regexp.MustCompile(`^(?:AKIA|ASIA)[0-9A-Z]{16}$`)
var jwtRegex = regexp.MustCompile(`^eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}$`)
var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var secretKeySubstrings = []string{
	"key",
	"token",
	"secret",
	"password",
	"passwd",
	"pwd",
	"authorization",
	"auth",
	"credential",
	"bearer",
	"private",
}

var placeholderWords = []string{
	"your_",
	"your-",
	"example",
	"placeholder",
	"changeme",
	"replace_me",
	"replace-me",
	"dummy",
	"sample",
	"test_key",
	"test-key",
}

// IsValidHeaderName reports whether name is a valid RFC 7230 HTTP header name.
func IsValidHeaderName(name string) bool {
	if len(name) == 0 || len(name) > 128 {
		return false
	}
	return rfc7230HeaderRegex.MatchString(name)
}

// ValidateMetadataText checks human-facing metadata strings (displayName,
// description, labels, etc.) for Trojan Source bidi characters, dangerous
// control characters, and embedded HTML/script payloads.
func ValidateMetadataText(path, value string) []Diagnostic {
	if value == "" {
		return nil
	}

	var diags []Diagnostic
	hasBidi := false
	hasControl := false

	for _, r := range value {
		if isBidiControlRune(r) {
			hasBidi = true
		} else if isUnsafeControlRune(r) {
			hasControl = true
		}
	}

	if hasBidi {
		diags = append(diags, Diagnostic{
			Path:     path,
			Code:     "unsafe_bidi_char",
			Message:  fmt.Sprintf("%s contains disallowed Unicode bidirectional control characters", path),
			Severity: SeverityError,
		})
	}
	if hasControl {
		diags = append(diags, Diagnostic{
			Path:     path,
			Code:     "unsafe_control_char",
			Message:  fmt.Sprintf("%s contains disallowed control characters", path),
			Severity: SeverityError,
		})
	}
	if htmlTagRegex.MatchString(value) {
		diags = append(diags, Diagnostic{
			Path:     path,
			Code:     "unsafe_html_content",
			Message:  fmt.Sprintf("%s must not contain HTML tags or script content", path),
			Severity: SeverityError,
		})
	}

	return diags
}

// ValidateIconURL validates an optional iconUrl field: must be https:// with a
// valid public host, <= 500 characters, and free of control/bidi characters.
func ValidateIconURL(path, iconURL string) []Diagnostic {
	if iconURL == "" {
		return nil
	}

	var diags []Diagnostic
	if len(iconURL) > 500 {
		diags = append(diags, Diagnostic{
			Path:     path,
			Code:     "icon_url_too_long",
			Message:  "iconUrl must be 500 characters or less",
			Severity: SeverityError,
		})
	}

	for _, r := range iconURL {
		if isBidiControlRune(r) {
			diags = append(diags, Diagnostic{
				Path:     path,
				Code:     "unsafe_bidi_char",
				Message:  "iconUrl contains disallowed Unicode bidirectional control characters",
				Severity: SeverityError,
			})
			break
		}
		if isUnsafeControlRune(r) {
			diags = append(diags, Diagnostic{
				Path:     path,
				Code:     "unsafe_control_char",
				Message:  "iconUrl contains disallowed control characters",
				Severity: SeverityError,
			})
			break
		}
	}

	if _, err := parseHTTPSHost(iconURL); err != nil {
		diags = append(diags, Diagnostic{
			Path:     path,
			Code:     "invalid_icon_url",
			Message:  fmt.Sprintf("invalid iconUrl: %v", err),
			Severity: SeverityError,
		})
	}

	return diags
}

// ScanLiteralSecret reports whether (key, value) appears to contain a hardcoded
// credential or API secret instead of a template placeholder like "{{api_key}}".
func ScanLiteralSecret(key, value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}

	// Strip common auth scheme prefixes before inspecting the token payload.
	payload := stripAuthSchemePrefix(trimmed)
	if payload == "" {
		return false
	}

	// Template variables such as {{api_key}} or Bearer {{token}} are safe.
	if isTemplateOnly(payload) {
		return false
	}

	// Check well-known secret token formats regardless of key name.
	for _, prefix := range knownSecretPrefixes {
		if strings.HasPrefix(payload, prefix) && len(payload) >= len(prefix)+8 {
			return true
		}
	}
	if awsKeyRegex.MatchString(payload) || jwtRegex.MatchString(payload) {
		return true
	}

	// URLs, UUIDs, and obvious placeholders are not literal secrets.
	if looksLikeURL(payload) || uuidRegex.MatchString(payload) || looksLikePlaceholder(payload) {
		return false
	}

	// If the key name suggests a secret/auth field, apply a stricter entropy check.
	if isSecretLikeKey(key) {
		if len(payload) >= 12 && !strings.ContainsAny(payload, " \t\r\n") {
			if shannonEntropy(payload) >= 3.2 {
				return true
			}
		}
		return false
	}

	// For arbitrary keys, only flag very high-entropy opaque tokens with mixed classes.
	if len(payload) >= 32 && !strings.ContainsAny(payload, " \t\r\n") &&
		!strings.HasPrefix(payload, "$.") &&
		characterClasses(payload) >= 3 &&
		shannonEntropy(payload) >= 4.2 {
		return true
	}

	return false
}

func stripAuthSchemePrefix(s string) string {
	lower := strings.ToLower(s)
	for _, prefix := range []string{"bearer ", "basic ", "token ", "apikey ", "api-key ", "key "} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(s[len(prefix):])
		}
	}
	return s
}

func isTemplateOnly(s string) bool {
	if !strings.Contains(s, "{{") && !strings.Contains(s, "${") {
		return false
	}
	remainder := strings.TrimSpace(templateExprRegex.ReplaceAllString(s, ""))
	// Allow minor punctuation like ":" between two template vars (e.g. "{{user}}:{{pass}}").
	remainder = strings.Trim(remainder, ":.-_/ ")
	return remainder == ""
}

func looksLikeURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func looksLikePlaceholder(s string) bool {
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "<") && strings.HasSuffix(lower, ">") {
		return true
	}
	for _, w := range placeholderWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	// Repeated single character like "xxxxxxxxxxxx" or "************".
	if len(lower) > 0 && strings.Count(lower, string(lower[0])) == len(lower) {
		return true
	}
	return false
}

func isSecretLikeKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return false
	}
	for _, sub := range secretKeySubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

func shannonEntropy(s string) float64 {
	if len(s) == 0 {
		return 0
	}
	counts := make(map[rune]int, len(s))
	total := 0
	for _, r := range s {
		counts[r]++
		total++
	}
	entropy := 0.0
	for _, c := range counts {
		p := float64(c) / float64(total)
		entropy -= p * math.Log2(p)
	}
	return entropy
}

func characterClasses(s string) int {
	var hasLower, hasUpper, hasDigit, hasSymbol bool
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			hasLower = true
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= '0' && r <= '9':
			hasDigit = true
		default:
			hasSymbol = true
		}
	}
	count := 0
	for _, b := range []bool{hasLower, hasUpper, hasDigit, hasSymbol} {
		if b {
			count++
		}
	}
	return count
}

func isBidiControlRune(r rune) bool {
	switch {
	case r >= 0x202A && r <= 0x202E: // LRE, RLE, PDF, LRO, RLO (Trojan Source)
		return true
	case r >= 0x2066 && r <= 0x2069: // LRI, RLI, FSI, PDI
		return true
	case r == 0x200E || r == 0x200F || r == 0x061C: // LRM, RLM, ALM
		return true
	default:
		return false
	}
}

func isUnsafeControlRune(r rune) bool {
	if r == '\t' || r == '\n' || r == '\r' {
		return false
	}
	if r >= 0x00 && r < 0x20 {
		return true
	}
	if r == 0x7F || (r >= 0x80 && r <= 0x9F) {
		return true
	}
	return false
}
