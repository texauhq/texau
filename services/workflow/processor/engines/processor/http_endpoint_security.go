package processor

import (
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/utils/ssrf"
)

// Constants for HTTP endpoint security
const (
	// MaxHTTPResponseBodySize is the maximum size of HTTP response body (1MB safety cap)
	MaxHTTPResponseBodySize = 1 * 1024 * 1024
)

// blockedHeaderKeys contains header keys that users must not override
var blockedHeaderKeys = map[string]bool{
	"host":              true,
	"transfer-encoding": true,
	"content-length":    true,
	"connection":        true,
	"upgrade":           true,
	"te":                true,
	"trailer":           true,
}

// validateSSRF validates a resolved URL against SSRF attack vectors.
// Must be called AFTER variable substitution (on the final URL).
func validateSSRF(resolvedURL string) error {
	return ssrf.ValidateURL(resolvedURL)
}

// sanitizeHeaderValue removes characters that could enable header injection (\r, \n, null bytes).
func sanitizeHeaderValue(value string) string {
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.ReplaceAll(value, "\n", "")
	value = strings.ReplaceAll(value, "\x00", "")
	return value
}

// sanitizeHeaders sanitizes all header values and removes blocked headers.
// Returns the cleaned headers map.
func sanitizeHeaders(headers map[string]string) map[string]string {
	if headers == nil {
		return nil
	}
	cleaned := make(map[string]string, len(headers))
	for k, v := range headers {
		if blockedHeaderKeys[strings.ToLower(k)] {
			continue // skip blocked headers
		}
		cleaned[k] = sanitizeHeaderValue(v)
	}
	return cleaned
}

// validateRedirectSSRF validates redirect URLs to prevent SSRF attacks via redirects.
// This function is called by CheckRedirect to re-validate each redirect target.
func validateRedirectSSRF(redirectURL string) error {
	// Validate the redirect URL with the same SSRF rules
	return ssrf.ValidateURL(redirectURL)
}
