package processor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

const (
	maxHTTPEndpointRetries      = 5
	maxHTTPRetryAfter           = 90 * time.Second
	maxHTTPEndpointWallClock    = 90 * time.Second
	defaultHTTPRetryBaseBackoff = 200 * time.Millisecond
)

// resolveVariables replaces {{column_id}} placeholders with values from cellData
// For URL paths, values are URL-encoded; for JSON body, values are JSON-encoded
func resolveVariables(template string, cellData map[string]*entities.CellData, isURLPath bool) string {
	var encode func(string) string
	if isURLPath {
		// PathEscape for URL path segments (encodes spaces as %20, not +)
		encode = url.PathEscape
	}
	return resolveVariablesWithEncoder(template, cellData, encode)
}

// resolveFormVariables replaces {{column_id}} placeholders in an
// application/x-www-form-urlencoded body, URL-encoding each substituted value
// with url.QueryEscape so characters like '&' and '=' cannot inject form parameters.
func resolveFormVariables(template string, cellData map[string]*entities.CellData) string {
	return resolveVariablesWithEncoder(template, cellData, url.QueryEscape)
}

func resolveVariablesWithEncoder(template string, cellData map[string]*entities.CellData, encode func(string) string) string {
	if template == "" {
		return template
	}

	// Regex to find all {{column_id}} patterns
	re := regexp.MustCompile(`\{\{([a-zA-Z0-9_.\[\]-]+)\}\}`)

	result := re.ReplaceAllStringFunc(template, func(match string) string {
		// Extract column ID from {{column_id}}
		columnID := match[2 : len(match)-2]

		// Get value from cellData
		if cellData[columnID] == nil || cellData[columnID].Value == nil {
			// If column not found or value is nil, return empty string
			return ""
		}

		// Convert value to string
		var strValue string
		switch v := cellData[columnID].Value.(type) {
		case string:
			strValue = v
		case float64:
			strValue = fmt.Sprintf("%v", v)
		case bool:
			strValue = fmt.Sprintf("%v", v)
		case map[string]any, []any:
			// For complex types, marshal to JSON
			if jsonBytes, err := json.Marshal(v); err == nil {
				strValue = string(jsonBytes)
			} else {
				strValue = ""
			}
		default:
			strValue = fmt.Sprintf("%v", v)
		}

		if encode != nil {
			return encode(strValue)
		}

		// For unencoded contexts (e.g., plain text), return as-is
		return strValue
	})

	return result
}

// resolveHeaders replaces {{column_id}} variables in header values
func resolveHeaders(headers map[string]string, cellData map[string]*entities.CellData) map[string]string {
	if headers == nil {
		return nil
	}

	resolved := make(map[string]string)
	for key, value := range headers {
		resolved[key] = resolveVariables(value, cellData, false)
	}
	return resolved
}

// resolveQueryParams replaces {{column_id}} variables in query parameter values.
// Returns a map with resolved values (not yet URL-encoded; encoding happens in buildFinalURL).
func resolveQueryParams(queryParams map[string]string, cellData map[string]*entities.CellData) map[string]string {
	if queryParams == nil {
		return nil
	}
	resolved := make(map[string]string, len(queryParams))
	for key, value := range queryParams {
		resolved[key] = resolveVariables(value, cellData, false)
	}
	return resolved
}

// resolvePathParams replaces {{column_id}} variables in path parameter values.
// Values are path-encoded (url.PathEscape) after substitution since they will be used as URL path segments.
func resolvePathParams(pathParams map[string]string, cellData map[string]*entities.CellData) map[string]string {
	if pathParams == nil {
		return nil
	}
	resolved := make(map[string]string, len(pathParams))
	for key, value := range pathParams {
		// First resolve any {{column_id}} placeholders without applying path-specific escaping,
		// then path-escape the fully resolved value so that both substituted and static content
		// are safely usable as a single URL path segment.
		resolvedValue := resolveVariables(value, cellData, false)
		resolved[key] = url.PathEscape(resolvedValue)
	}
	return resolved
}

// buildFinalURL assembles the final URL by:
//  1. Substituting :param_name segments in the URL using resolvedPathParams
//  2. Appending resolvedQueryParams as a URL-encoded query string, merging with any
//     query params already present in the base URL
//
// resolvedPathParams values must already be path-escaped (produced by resolvePathParams).
// resolvedQueryParams values are URL-encoded here via url.Values.Encode().
func buildFinalURL(baseURL string, resolvedPathParams map[string]string, resolvedQueryParams map[string]string) (string, error) {
	result := baseURL

	// Step 1: Substitute :param_name segments.
	// Use a single regex pass so that a short name (e.g. :id) cannot partially
	// match a longer placeholder (e.g. :id2), and map iteration order has no
	// effect on the result.
	if len(resolvedPathParams) > 0 {
		re := regexp.MustCompile(`:[a-zA-Z0-9_]+`)
		result = re.ReplaceAllStringFunc(result, func(match string) string {
			name := match[1:] // strip leading ':'
			if val, ok := resolvedPathParams[name]; ok {
				return val
			}
			return match // leave unknown placeholders untouched
		})
	}

	// Step 2: Append / merge query params
	if len(resolvedQueryParams) == 0 {
		return result, nil
	}

	parsed, err := url.Parse(result)
	if err != nil {
		return "", fmt.Errorf("failed to parse URL for query param assembly: %w", err)
	}

	// Merge with any existing query string already in the URL
	existing := parsed.Query()
	for k, v := range resolvedQueryParams {
		existing.Set(k, v)
	}
	parsed.RawQuery = existing.Encode()

	return parsed.String(), nil
}

// extractDomain extracts the domain from a full URL
// e.g., "https://api.example.com/path" -> "api.example.com"
func extractDomain(urlString string) string {
	if u, err := url.Parse(urlString); err == nil {
		return u.Host
	}
	return ""
}

// buildJSONBody converts a map to JSON string, handling variable substitution
// Variables are resolved and JSON-encoded properly
func buildJSONBody(bodyTemplate string, cellData map[string]*entities.CellData) (string, error) {
	if bodyTemplate == "" {
		return "", nil
	}

	// Try to parse as JSON to validate structure
	var bodyObj interface{}
	if err := json.Unmarshal([]byte(bodyTemplate), &bodyObj); err != nil {
		return "", fmt.Errorf("invalid JSON in request body: %w", err)
	}

	// Replace variables using regex
	re := regexp.MustCompile(`\{\{([a-zA-Z0-9_.\[\]-]+)\}\}`)
	result := bodyTemplate

	// For each variable match, get the value and JSON-encode it
	matches := re.FindAllStringSubmatch(bodyTemplate, -1)
	for _, match := range matches {
		if len(match) > 1 {
			columnID := match[1]
			fullMatch := match[0] // {{column_id}}

			// Get value from cellData
			var strValue string
			if cellData[columnID] != nil && cellData[columnID].Value != nil {
				v := cellData[columnID].Value
				switch val := v.(type) {
				case string:
					strValue = escapeJSONString(val)
				case float64:
					strValue = fmt.Sprintf("%v", val)
				case bool:
					strValue = fmt.Sprintf("%v", val)
				case nil:
					strValue = "null"
				default:
					// For objects/arrays, marshal to JSON
					if jsonBytes, err := json.Marshal(val); err == nil {
						strValue = string(jsonBytes)
					} else {
						strValue = "null"
					}
				}
			} else {
				strValue = "null"
			}

			// Replace in body (careful with quotes)
			result = strings.ReplaceAll(result, fullMatch, strValue)
		}
	}

	// Validate final JSON
	var validationObj interface{}
	if err := json.Unmarshal([]byte(result), &validationObj); err != nil {
		return "", fmt.Errorf("invalid JSON after variable substitution: %w", err)
	}

	return result, nil
}

// escapeJSONString escapes special characters in a string for JSON
func escapeJSONString(s string) string {
	b, _ := json.Marshal(s)
	// Remove the quotes that Marshal adds
	return string(b[1 : len(b)-1])
}

// clampMaxRetries bounds configured max retries to [0, maxHTTPEndpointRetries].
func clampMaxRetries(n int) int {
	if n < 0 {
		return 0
	}
	if n > maxHTTPEndpointRetries {
		return maxHTTPEndpointRetries
	}
	return n
}

// canRetryHTTPTransportError reports whether a transport or body-read error may be retried.
// Non-idempotent write methods (POST, PUT, PATCH) are only retried when SendIdempotencyKey
// is enabled so we never silently duplicate side effects.
func canRetryHTTPTransportError(method string, sendIdempotencyKey bool) bool {
	return !isIdempotentWriteMethod(method) || sendIdempotencyKey
}

// canRetryHTTPStatus reports whether an HTTP status code may be retried for the given method.
// 429 (Too Many Requests) may always retry because the server rejected the request before
// processing; 5xx on write methods (POST, PUT, PATCH) only retries when SendIdempotencyKey
// is enabled.
func canRetryHTTPStatus(method string, sendIdempotencyKey bool, statusCode int) bool {
	if statusCode == http.StatusTooManyRequests {
		return true
	}
	if statusCode >= 500 && statusCode <= 599 {
		return !isIdempotentWriteMethod(method) || sendIdempotencyKey
	}
	return false
}

// isIdempotentWriteMethod reports whether method should receive an automatic
// Idempotency-Key header when SendIdempotencyKey is enabled.
func isIdempotentWriteMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		return true
	default:
		return false
	}
}

// getHeaderCI performs a case-insensitive header lookup on a header map.
func getHeaderCI(headers map[string]string, key string) (string, bool) {
	for k, v := range headers {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return "", false
}

// buildHTTPIdempotencyKey constructs a deterministic Idempotency-Key scoped to
// the job, row, node, and a 12-character hex SHA-256 digest of the resolved body.
func buildHTTPIdempotencyKey(jobID, rowID, nodeID, resolvedBody string) string {
	sum := sha256.Sum256([]byte(resolvedBody))
	bodyHash12 := hex.EncodeToString(sum[:])[:12]
	return fmt.Sprintf("%s:%s:%s:%s", jobID, rowID, nodeID, bodyHash12)
}

// isJSONContentType reports whether a Content-Type header should be treated as JSON.
// An empty Content-Type defaults to JSON.
func isJSONContentType(contentType string) bool {
	ct := strings.TrimSpace(contentType)
	return ct == "" || strings.Contains(strings.ToLower(ct), "json")
}

// isFormURLEncodedContentType reports whether a Content-Type header is
// application/x-www-form-urlencoded (with or without media type parameters).
func isFormURLEncodedContentType(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	return ct == "application/x-www-form-urlencoded"
}

// parseHTTPRetryAfter parses an RFC 7231 Retry-After header (either delta-seconds
// or HTTP-date) relative to now, clamping the result to [0, maxHTTPRetryAfter].
func parseHTTPRetryAfter(headerVal string, now time.Time) (time.Duration, bool) {
	trimmed := strings.TrimSpace(headerVal)
	if trimmed == "" {
		return 0, false
	}
	if secs, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if secs <= 0 {
			return 0, true
		}
		maxSecs := int64(maxHTTPRetryAfter / time.Second)
		if secs >= maxSecs {
			return maxHTTPRetryAfter, true
		}
		return time.Duration(secs) * time.Second, true
	} else if errors.Is(err, strconv.ErrRange) {
		if strings.HasPrefix(trimmed, "-") {
			return 0, true
		}
		return maxHTTPRetryAfter, true
	}
	if parsedTime, err := http.ParseTime(trimmed); err == nil {
		d := parsedTime.Sub(now)
		if d < 0 {
			d = 0
		}
		if d > maxHTTPRetryAfter {
			d = maxHTTPRetryAfter
		}
		return d, true
	}
	return 0, false
}

// httpRetryDelay returns the backoff delay before the next retry attempt.
// If a valid Retry-After header is present it is honored (clamped to 90s);
// otherwise bounded exponential backoff is used.
func httpRetryDelay(attempt int, retryAfterHeader string, now time.Time) time.Duration {
	if d, ok := parseHTTPRetryAfter(retryAfterHeader, now); ok {
		return d
	}
	if attempt < 0 {
		attempt = 0
	}
	d := defaultHTTPRetryBaseBackoff << uint(attempt)
	if d > maxHTTPRetryAfter {
		d = maxHTTPRetryAfter
	}
	return d
}

// sleepWithContext waits for d or returns early if ctx is canceled.
func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// splitJSONPath tokenizes a dotted/bracket JSON path such as
// "data.items.0.email", "data.items[0].email", or "$.data.user.id".
func splitJSONPath(path string) []string {
	p := strings.TrimSpace(path)
	if strings.HasPrefix(p, "$.") {
		p = p[2:]
	} else if strings.HasPrefix(p, "$") {
		p = p[1:]
	}
	p = strings.TrimPrefix(p, ".")
	if p == "" {
		return nil
	}

	var tokens []string
	var cur strings.Builder
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '.':
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
		case '[':
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			end := strings.IndexByte(p[i+1:], ']')
			if end < 0 {
				// Unclosed bracket: treat remainder as literal token
				cur.WriteString(p[i:])
				i = len(p)
				break
			}
			seg := strings.TrimSpace(p[i+1 : i+1+end])
			seg = strings.Trim(seg, `"'`)
			if seg != "" {
				tokens = append(tokens, seg)
			}
			i += end + 1
		default:
			cur.WriteByte(p[i])
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// extractJSONPath extracts a nested value from raw JSON bytes using a dotted/array path.
// Returns (nil, false) if raw is not valid JSON or the path does not exist.
func extractJSONPath(raw []byte, path string) (any, bool) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return nil, false
	}

	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false
	}

	segments := splitJSONPath(trimmedPath)
	if len(segments) == 0 {
		return root, true
	}

	current := root
	for _, seg := range segments {
		if current == nil {
			return nil, false
		}
		switch node := current.(type) {
		case map[string]any:
			val, ok := node[seg]
			if !ok {
				return nil, false
			}
			current = val
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			current = node[idx]
		default:
			return nil, false
		}
	}
	return current, true
}
