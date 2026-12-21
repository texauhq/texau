package utils

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ParseRetryAfter parses a Retry-After header value and returns the number of
// seconds to wait. Supports integer seconds (including 0) and HTTP-date format.
// Returns defaultSec if the header is empty or unparseable.
func ParseRetryAfter(header string, defaultSec int) int {
	header = strings.TrimSpace(header)
	if header == "" {
		return defaultSec
	}

	// Try integer seconds first (0 is valid per RFC — means retry immediately)
	if secs, err := strconv.Atoi(header); err == nil && secs >= 0 {
		return secs
	}

	// Try HTTP-date format (e.g. "Wed, 19 Feb 2026 12:00:00 GMT")
	if t, err := http.ParseTime(header); err == nil {
		wait := int(time.Until(t).Seconds())
		if wait >= 0 {
			return wait
		}
	}

	return defaultSec
}

// GetRetryConfig returns retry config from actionConfig with defaults applied.
// Defaults: maxRetries 3, retryDelay 1000, retryableStatusCodes [429, 500, 502, 503, 504].
func GetRetryConfig(actionConfig map[string]interface{}) map[string]interface{} {
	defaults := map[string]interface{}{
		"maxRetries":           3,
		"retryDelay":           1000,
		"retryableStatusCodes": []interface{}{429, 500, 502, 503, 504},
	}

	if retryConfig, ok := actionConfig["retryConfig"].(map[string]interface{}); ok {
		for k, v := range retryConfig {
			defaults[k] = v
		}
	}

	return defaults
}

// IsRetryableStatus returns true if statusCode is in retryableCodes.
// retryableCodes may be []int or []interface{} (e.g. from JSON float64).
func IsRetryableStatus(statusCode int, retryableCodes interface{}) bool {
	if codes, ok := retryableCodes.([]int); ok {
		for _, code := range codes {
			if statusCode == code {
				return true
			}
		}
		return false
	}
	if codes, ok := retryableCodes.([]interface{}); ok {
		for _, code := range codes {
			if statusCode == GetIntFromInterface(code) {
				return true
			}
		}
	}
	return false
}
