package processor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// TestResolveVariablesInURL tests variable substitution in URLs with proper URL encoding
func TestResolveVariablesInURL(t *testing.T) {
	tests := []struct {
		name     string
		template string
		cellData map[string]*entities.CellData
		expected string
	}{
		{
			name:     "Simple string substitution",
			template: "https://api.example.com/users/{{user_id}}",
			cellData: map[string]*entities.CellData{
				"user_id": {Value: "john-doe"},
			},
			expected: "https://api.example.com/users/john-doe",
		},
		{
			name:     "URL encoding spaces",
			template: "https://api.example.com/search?q={{query}}",
			cellData: map[string]*entities.CellData{
				"query": {Value: "hello world"},
			},
			expected: "https://api.example.com/search?q=hello%20world",
		},
		{
			name:     "Multiple substitutions",
			template: "https://api.example.com/users/{{user_id}}/posts/{{post_id}}",
			cellData: map[string]*entities.CellData{
				"user_id": {Value: "123"},
				"post_id": {Value: "456"},
			},
			expected: "https://api.example.com/users/123/posts/456",
		},
		{
			name:     "Missing variable defaults to empty",
			template: "https://api.example.com/users/{{user_id}}",
			cellData: map[string]*entities.CellData{},
			expected: "https://api.example.com/users/",
		},
		{
			name:     "Numeric value",
			template: "https://api.example.com/items/{{item_id}}",
			cellData: map[string]*entities.CellData{
				"item_id": {Value: float64(789)},
			},
			expected: "https://api.example.com/items/789",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := resolveVariables(tt.template, tt.cellData, true)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestBuildJSONBody tests JSON body building with proper escaping
func TestBuildJSONBody(t *testing.T) {
	tests := []struct {
		name     string
		template string
		cellData map[string]*entities.CellData
		expected string
		wantErr  bool
	}{
		{
			name:     "Simple string substitution",
			template: `{"name":"{{name}}"}`,
			cellData: map[string]*entities.CellData{
				"name": {Value: "John"},
			},
			expected: `{"name":"John"}`,
			wantErr:  false,
		},
		{
			name:     "String with special characters properly escaped",
			template: `{"name":"{{name}}"}`,
			cellData: map[string]*entities.CellData{
				"name": {Value: `O'Brien "Bob"`},
			},
			expected: `{"name":"O'Brien \"Bob\""}`,
			wantErr:  false,
		},
		{
			name:     "Numeric value as string",
			template: `{"count":"{{count}}"}`,
			cellData: map[string]*entities.CellData{
				"count": {Value: float64(42)},
			},
			expected: `{"count":"42"}`,
			wantErr:  false,
		},
		{
			name:     "Null value",
			template: `{"value":"{{missing}}"}`,
			cellData: map[string]*entities.CellData{},
			expected: `{"value":"null"}`,
			wantErr:  false,
		},
		{
			name:     "Multiple substitutions",
			template: `{"user":"{{user}}","msg":"done"}`,
			cellData: map[string]*entities.CellData{
				"user": {Value: "alice"},
			},
			expected: `{"user":"alice","msg":"done"}`,
			wantErr:  false,
		},
		{
			name:     "Invalid JSON template",
			template: `{"incomplete":`,
			cellData: map[string]*entities.CellData{},
			wantErr:  true,
		},
		{
			name:     "Empty template",
			template: ``,
			cellData: map[string]*entities.CellData{},
			expected: ``,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := buildJSONBody(tt.template, tt.cellData)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestValidateSSRFBlocking tests SSRF protection against various attack vectors
func TestValidateSSRFBlocking(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		// Blocked private IPs
		{
			name:    "Localhost 127.0.0.1",
			url:     "http://127.0.0.1:8080/api",
			wantErr: true,
		},
		{
			name:    "Localhost loopback",
			url:     "http://localhost/api",
			wantErr: true,
		},
		{
			name:    "Private IP 10.0.0.0/8",
			url:     "http://10.0.0.5/admin",
			wantErr: true,
		},
		{
			name:    "Private IP 192.168.0.0/16",
			url:     "http://192.168.1.1/internal",
			wantErr: true,
		},
		{
			name:    "Private IP 172.16.0.0/12",
			url:     "http://172.16.0.10/secret",
			wantErr: true,
		},
		{
			name:    "AWS metadata endpoint",
			url:     "http://169.254.169.254/latest/meta-data/",
			wantErr: true,
		},
		{
			name:    "GCP metadata hostname",
			url:     "http://metadata.google.internal/computeMetadata/v1/",
			wantErr: true,
		},
		{
			name:    "Alibaba metadata endpoint",
			url:     "http://100.100.100.200/latest/meta-data/",
			wantErr: true,
		},
		// Blocked schemes
		{
			name:    "File scheme",
			url:     "file:///etc/passwd",
			wantErr: true,
		},
		{
			name:    "FTP scheme",
			url:     "ftp://example.com/file",
			wantErr: true,
		},
		{
			name:    "Gopher scheme",
			url:     "gopher://example.com/",
			wantErr: true,
		},
		// Blocked credentials in URL
		{
			name:    "Embedded credentials",
			url:     "http://user:pass@example.com/api",
			wantErr: true,
		},
		// Valid public URLs (using public IPs instead of domain names to avoid DNS resolution)
		{
			name:    "Valid HTTPS public IP",
			url:     "https://8.8.8.8/data",
			wantErr: false,
		},
		{
			name:    "Valid HTTP public IP",
			url:     "http://1.1.1.1/endpoint",
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSSRF(tt.url)
			if tt.wantErr {
				assert.Error(t, err, "expected SSRF validation to fail for: %s", tt.url)
			} else {
				assert.NoError(t, err, "expected SSRF validation to pass for: %s", tt.url)
			}
		})
	}
}

// TestSanitizeHeaderValue tests header value sanitization against header injection
func TestSanitizeHeaderValue(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Normal header value",
			input:    "Bearer token123",
			expected: "Bearer token123",
		},
		{
			name:     "Header with CRLF injection",
			input:    "Bearer token\r\nSet-Cookie: malicious",
			expected: "Bearer tokenSet-Cookie: malicious",
		},
		{
			name:     "Header with newline",
			input:    "Value1\nValue2",
			expected: "Value1Value2",
		},
		{
			name:     "Header with carriage return",
			input:    "Value1\rValue2",
			expected: "Value1Value2",
		},
		{
			name:     "Header with null bytes",
			input:    "Value1\x00Value2",
			expected: "Value1Value2",
		},
		{
			name:     "Multiple injection attempts",
			input:    "Bearer\r\n\r\nX-Custom: injected\x00malware",
			expected: "BearerX-Custom: injectedmalware",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sanitizeHeaderValue(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestSanitizeHeaders tests that blocked headers are removed
func TestSanitizeHeaders(t *testing.T) {
	tests := []struct {
		name     string
		headers  map[string]string
		expected map[string]string
	}{
		{
			name: "Remove Host header",
			headers: map[string]string{
				"Host":          "malicious.com",
				"Authorization": "Bearer token",
			},
			expected: map[string]string{
				"Authorization": "Bearer token",
			},
		},
		{
			name: "Remove Transfer-Encoding header",
			headers: map[string]string{
				"Transfer-Encoding": "chunked",
				"Content-Type":      "application/json",
			},
			expected: map[string]string{
				"Content-Type": "application/json",
			},
		},
		{
			name: "Remove multiple blocked headers",
			headers: map[string]string{
				"Host":            "malicious.com",
				"Content-Length":  "100",
				"Connection":      "close",
				"Authorization":   "Bearer token",
				"X-Custom-Header": "value",
			},
			expected: map[string]string{
				"Authorization":   "Bearer token",
				"X-Custom-Header": "value",
			},
		},
		{
			name: "Case insensitive header blocking",
			headers: map[string]string{
				"host":          "malicious.com",
				"HOST":          "another.com",
				"Authorization": "Bearer token",
			},
			expected: map[string]string{
				"Authorization": "Bearer token",
			},
		},
		{
			name:     "Empty headers",
			headers:  nil,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sanitizeHeaders(tt.headers)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestResolveQueryParams tests variable substitution in query parameter values
func TestResolveQueryParams(t *testing.T) {
	tests := []struct {
		name        string
		queryParams map[string]string
		cellData    map[string]*entities.CellData
		expected    map[string]string
	}{
		{
			name:        "Nil map returns nil",
			queryParams: nil,
			cellData:    map[string]*entities.CellData{},
			expected:    nil,
		},
		{
			name:        "Empty map returns empty map",
			queryParams: map[string]string{},
			cellData:    map[string]*entities.CellData{},
			expected:    map[string]string{},
		},
		{
			name: "Simple column substitution",
			queryParams: map[string]string{
				"search": "{{col_id}}",
			},
			cellData: map[string]*entities.CellData{
				"col_id": {Value: "john doe"},
			},
			expected: map[string]string{
				"search": "john doe",
			},
		},
		{
			name: "Static value unchanged",
			queryParams: map[string]string{
				"page": "1",
				"size": "10",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"page": "1",
				"size": "10",
			},
		},
		{
			name: "Missing column resolves to empty string",
			queryParams: map[string]string{
				"filter": "{{missing_col}}",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"filter": "",
			},
		},
		{
			name: "Multiple params with mixed references",
			queryParams: map[string]string{
				"q":    "{{query_col}}",
				"page": "2",
				"sort": "{{sort_col}}",
			},
			cellData: map[string]*entities.CellData{
				"query_col": {Value: "hello"},
				"sort_col":  {Value: "asc"},
			},
			expected: map[string]string{
				"q":    "hello",
				"page": "2",
				"sort": "asc",
			},
		},
		{
			name: "Special characters in value (not encoded at this stage)",
			queryParams: map[string]string{
				"q": "{{search_col}}",
			},
			cellData: map[string]*entities.CellData{
				"search_col": {Value: "hello & world"},
			},
			expected: map[string]string{
				"q": "hello & world",
			},
		},
		{
			name: "Numeric column value",
			queryParams: map[string]string{
				"limit": "{{limit_col}}",
			},
			cellData: map[string]*entities.CellData{
				"limit_col": {Value: float64(50)},
			},
			expected: map[string]string{
				"limit": "50",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := resolveQueryParams(tt.queryParams, tt.cellData)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestResolvePathParams tests variable substitution in path parameter values with path-encoding
func TestResolvePathParams(t *testing.T) {
	tests := []struct {
		name       string
		pathParams map[string]string
		cellData   map[string]*entities.CellData
		expected   map[string]string
	}{
		{
			name:       "Nil map returns nil",
			pathParams: nil,
			cellData:   map[string]*entities.CellData{},
			expected:   nil,
		},
		{
			name:       "Empty map returns empty map",
			pathParams: map[string]string{},
			cellData:   map[string]*entities.CellData{},
			expected:   map[string]string{},
		},
		{
			name: "Simple substitution without special chars",
			pathParams: map[string]string{
				"user_id": "{{col_uuid}}",
			},
			cellData: map[string]*entities.CellData{
				"col_uuid": {Value: "john-doe"},
			},
			expected: map[string]string{
				"user_id": "john-doe",
			},
		},
		{
			name: "Space in value is path-encoded as %20",
			pathParams: map[string]string{
				"name": "{{name_col}}",
			},
			cellData: map[string]*entities.CellData{
				"name_col": {Value: "John Doe"},
			},
			expected: map[string]string{
				"name": "John%20Doe",
			},
		},
		{
			name: "Special URL chars are path-encoded",
			pathParams: map[string]string{
				"email": "{{email_col}}",
			},
			cellData: map[string]*entities.CellData{
				"email_col": {Value: "john@example.com"},
			},
			expected: map[string]string{
				"email": "john@example.com",
			},
		},
		{
			name: "Slash in value is path-encoded",
			pathParams: map[string]string{
				"segment": "{{seg_col}}",
			},
			cellData: map[string]*entities.CellData{
				"seg_col": {Value: "a/b"},
			},
			expected: map[string]string{
				"segment": "a%2Fb",
			},
		},
		{
			name: "Static value unchanged",
			pathParams: map[string]string{
				"version": "v2",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"version": "v2",
			},
		},
		{
			name: "Missing column resolves to empty string",
			pathParams: map[string]string{
				"id": "{{missing}}",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"id": "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := resolvePathParams(tt.pathParams, tt.cellData)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestBuildFinalURL tests URL assembly from base URL, path params, and query params
func TestBuildFinalURL(t *testing.T) {
	tests := []struct {
		name                string
		baseURL             string
		resolvedPathParams  map[string]string
		resolvedQueryParams map[string]string
		expected            string
		wantErr             bool
	}{
		{
			name:                "No params — base URL returned unchanged",
			baseURL:             "https://api.example.com/users",
			resolvedPathParams:  nil,
			resolvedQueryParams: nil,
			expected:            "https://api.example.com/users",
		},
		{
			name:    "Path param substitution only",
			baseURL: "https://api.example.com/users/:user_id/posts",
			resolvedPathParams: map[string]string{
				"user_id": "john-doe",
			},
			resolvedQueryParams: nil,
			expected:            "https://api.example.com/users/john-doe/posts",
		},
		{
			name:               "Query params only — appended to URL",
			baseURL:            "https://api.example.com/search",
			resolvedPathParams: nil,
			resolvedQueryParams: map[string]string{
				"q":    "hello world",
				"page": "1",
			},
			// url.Values.Encode() sorts keys alphabetically: page, q
			expected: "https://api.example.com/search?page=1&q=hello+world",
		},
		{
			name:    "Both path params and query params",
			baseURL: "https://api.example.com/users/:user_id/messages",
			resolvedPathParams: map[string]string{
				"user_id": "abc123",
			},
			resolvedQueryParams: map[string]string{
				"filter": "active",
			},
			expected: "https://api.example.com/users/abc123/messages?filter=active",
		},
		{
			name:    "Multiple path params substituted",
			baseURL: "https://api.example.com/orgs/:org_id/users/:user_id",
			resolvedPathParams: map[string]string{
				"org_id":  "my-org",
				"user_id": "john",
			},
			resolvedQueryParams: nil,
			expected:            "https://api.example.com/orgs/my-org/users/john",
		},
		{
			name:               "Existing query string in base URL is preserved and merged",
			baseURL:            "https://api.example.com/search?existing=true",
			resolvedPathParams: nil,
			resolvedQueryParams: map[string]string{
				"new_param": "value",
			},
			expected: "https://api.example.com/search?existing=true&new_param=value",
		},
		{
			name:                "Empty path and query params maps — base URL returned unchanged",
			baseURL:             "https://api.example.com/users",
			resolvedPathParams:  map[string]string{},
			resolvedQueryParams: map[string]string{},
			expected:            "https://api.example.com/users",
		},
		{
			name:                "Path param with already-encoded value",
			baseURL:             "https://api.example.com/users/:id",
			resolvedPathParams:  map[string]string{"id": "john%20doe"},
			resolvedQueryParams: nil,
			expected:            "https://api.example.com/users/john%20doe",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := buildFinalURL(tt.baseURL, tt.resolvedPathParams, tt.resolvedQueryParams)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestBuildFinalURLPrefixCollision verifies that a short placeholder name (e.g. :id)
// is never substituted inside a longer placeholder (e.g. :id2), regardless of the
// order Go iterates over the resolvedPathParams map.
func TestBuildFinalURLPrefixCollision(t *testing.T) {
	tests := []struct {
		name               string
		baseURL            string
		resolvedPathParams map[string]string
		expected           string
	}{
		{
			// :id must not corrupt :id2 → the longer token must survive intact
			name:    "Short name is not substituted inside longer placeholder",
			baseURL: "https://api.example.com/orgs/:id2/users/:id",
			resolvedPathParams: map[string]string{
				"id":  "alice",
				"id2": "acme",
			},
			expected: "https://api.example.com/orgs/acme/users/alice",
		},
		{
			// :user is not a prefix collision risk for :user_id, but confirm both resolve
			name:    "Overlapping prefix names both resolved correctly",
			baseURL: "https://api.example.com/users/:user_id/profile/:user",
			resolvedPathParams: map[string]string{
				"user":    "bob",
				"user_id": "42",
			},
			expected: "https://api.example.com/users/42/profile/bob",
		},
		{
			// :org appears in :org_id — short name must not bleed into the longer token
			name:    "Short name does not partially replace longer token",
			baseURL: "https://api.example.com/orgs/:org_id/members/:org",
			resolvedPathParams: map[string]string{
				"org":    "texau",
				"org_id": "99",
			},
			expected: "https://api.example.com/orgs/99/members/texau",
		},
		{
			// Placeholder not in map must be left untouched
			name:    "Unknown placeholder is left untouched",
			baseURL: "https://api.example.com/users/:user_id/posts/:unknown",
			resolvedPathParams: map[string]string{
				"user_id": "7",
			},
			expected: "https://api.example.com/users/7/posts/:unknown",
		},
		{
			// Same placeholder appears twice — both occurrences replaced
			name:    "Repeated placeholder replaced everywhere",
			baseURL: "https://api.example.com/:tenant/users/:tenant",
			resolvedPathParams: map[string]string{
				"tenant": "acme",
			},
			expected: "https://api.example.com/acme/users/acme",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run multiple times to surface any map-iteration ordering issue
			for i := 0; i < 20; i++ {
				result, err := buildFinalURL(tt.baseURL, tt.resolvedPathParams, nil)
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result,
					"iteration %d: unexpected result for base URL %q", i, tt.baseURL)
			}
		})
	}
}

// TestResolvePathParamsStaticEncoding verifies that static path-param values
// (i.e. those with no {{column_id}} placeholders) are still path-escaped so
// that spaces and reserved characters produce valid URL path segments.
func TestResolvePathParamsStaticEncoding(t *testing.T) {
	tests := []struct {
		name       string
		pathParams map[string]string
		cellData   map[string]*entities.CellData
		expected   map[string]string
	}{
		{
			name: "Static value with space is path-encoded",
			pathParams: map[string]string{
				"name": "John Doe",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"name": "John%20Doe",
			},
		},
		{
			name: "Static value with slash is path-encoded",
			pathParams: map[string]string{
				"segment": "foo/bar",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"segment": "foo%2Fbar",
			},
		},
		{
			name: "Static value with percent sign is path-encoded",
			pathParams: map[string]string{
				"ratio": "50%",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"ratio": "50%25",
			},
		},
		{
			name: "Static value with hash is path-encoded",
			pathParams: map[string]string{
				"ref": "section#intro",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"ref": "section%23intro",
			},
		},
		{
			name: "Mixed: static prefix + column substitution both encoded",
			pathParams: map[string]string{
				"tag": "prefix {{col}}",
			},
			cellData: map[string]*entities.CellData{
				"col": {Value: "my value"},
			},
			// After substitution: "prefix my value" → url.PathEscape → "prefix%20my%20value"
			expected: map[string]string{
				"tag": "prefix%20my%20value",
			},
		},
		{
			name: "Safe static value passes through unchanged",
			pathParams: map[string]string{
				"version": "v2",
			},
			cellData: map[string]*entities.CellData{},
			expected: map[string]string{
				"version": "v2",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := resolvePathParams(tt.pathParams, tt.cellData)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestExtractDomain tests domain extraction from URLs
func TestExtractDomain(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		expected string
	}{
		{
			name:     "Simple domain",
			url:      "https://api.example.com/path",
			expected: "api.example.com",
		},
		{
			name:     "Domain with port",
			url:      "http://api.example.com:8080/path",
			expected: "api.example.com:8080",
		},
		{
			name:     "Domain with query",
			url:      "https://api.example.com/path?key=value",
			expected: "api.example.com",
		},
		{
			name:     "Invalid URL",
			url:      "not a url",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractDomain(tt.url)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestEscapeJSONString tests JSON string escaping
func TestEscapeJSONString(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Simple string",
			input:    "hello",
			expected: "hello",
		},
		{
			name:     "String with quotes",
			input:    `He said "hello"`,
			expected: `He said \"hello\"`,
		},
		{
			name:     "String with backslash",
			input:    `C:\Users\John`,
			expected: `C:\\Users\\John`,
		},
		{
			name:     "String with newline",
			input:    "line1\nline2",
			expected: `line1\nline2`,
		},
		{
			name:     "Empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "String with tab",
			input:    "col1\tcol2",
			expected: `col1\tcol2`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := escapeJSONString(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestValidateRedirectSSRF tests that redirects to private IPs are blocked
func TestValidateRedirectSSRF(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{
			name:    "Redirect to localhost",
			url:     "http://127.0.0.1/internal",
			wantErr: true,
		},
		{
			name:    "Redirect to private IP",
			url:     "http://192.168.1.1/admin",
			wantErr: true,
		},
		{
			name:    "Redirect to public IP",
			url:     "https://8.8.8.8/data",
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRedirectSSRF(tt.url)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestIsIPAllowed tests IP validation for SSRF protection
func TestIsIPAllowed(t *testing.T) {
	tests := []struct {
		name    string
		ip      string
		allowed bool
	}{
		// Blocked IPs
		{name: "Localhost", ip: "127.0.0.1", allowed: false},
		{name: "Private 10.x", ip: "10.0.0.5", allowed: false},
		{name: "Private 192.168.x", ip: "192.168.1.1", allowed: false},
		{name: "Private 172.16.x", ip: "172.16.0.10", allowed: false},
		{name: "AWS metadata", ip: "169.254.169.254", allowed: false},
		{name: "Zero address", ip: "0.0.0.0", allowed: false},
		// Allowed IPs
		{name: "Public IP 1", ip: "8.8.8.8", allowed: true},
		{name: "Public IP 2", ip: "1.1.1.1", allowed: true},
		{name: "Public IP 3", ip: "208.67.222.222", allowed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ip := parseIP(tt.ip)
			result := isIPAllowed(ip)
			assert.Equal(t, tt.allowed, result, "IP %s should have allowed=%v", tt.ip, tt.allowed)
		})
	}
}

// Helper function to parse IP
func parseIP(ipStr string) net.IP {
	return net.ParseIP(ipStr)
}

func TestHTTPColumn_RateLimitKeyIncludesWorkspace(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	limiter := &errRateLimiter{}
	httpClient := &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    req,
		}, nil
	})}
	engine := &Engine{
		logger:      logger,
		config:      &entities.Config{},
		redisClient: &stubRedisClient{},
		rateLimiter: limiter,
		httpClient:  httpClient,
	}

	for _, workspaceID := range []string{"ws-a", "ws-b"} {
		req := &utils.ExecutionRequest{
			JobID:          "job-http",
			RowId:          "row-" + workspaceID,
			OrganizationID: "org-1",
			WorkspaceID:    workspaceID,
			UserID:         "user-1",
			TableID:        "table-1",
			Node: &entities.Node{
				ID: "col-http",
			},
		}
		httpConfig := &entities.HTTPEndpointConfig{
			URL:    "https://example.com/lookup",
			Method: "GET",
		}

		result, err := engine.executeHTTPEndpoint(context.Background(), req, httpConfig)
		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, result.Status)
	}

	require.Len(t, limiter.configs, 2)
	require.NotEqual(t, limiter.configs[0].ActionID, limiter.configs[1].ActionID)
	require.Contains(t, limiter.configs[0].ActionID, "ws-a")
	require.Contains(t, limiter.configs[1].ActionID, "ws-b")
	require.Equal(t, 60, limiter.configs[0].PerMinuteLimit)
	require.Equal(t, 60, limiter.configs[1].PerMinuteLimit)
}

func newTestHTTPEndpointEngine(transport http.RoundTripper) *Engine {
	return &Engine{
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		config:      &entities.Config{},
		redisClient: &stubRedisClient{},
		rateLimiter: &errRateLimiter{},
		httpClient:  &http.Client{Transport: transport},
	}
}

func newTestHTTPEndpointExecReq(jobID, rowID, nodeID string, cellData map[string]*entities.CellData) *utils.ExecutionRequest {
	return &utils.ExecutionRequest{
		JobID:          jobID,
		RowId:          rowID,
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		UserID:         "user-1",
		TableID:        "table-1",
		Node: &entities.Node{
			ID: nodeID,
		},
		CellData: cellData,
	}
}

func TestHTTPEndpoint_Retry429WithRetryAfter(t *testing.T) {
	var attempts atomic.Int32
	engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
		n := attempts.Add(1)
		if n == 1 {
			h := make(http.Header)
			h.Set("Retry-After", "1")
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     h,
				Body:       io.NopCloser(strings.NewReader(`{"error":"rate limited"}`)),
				Request:    req,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"status":"ok"}`)),
			Request:    req,
		}, nil
	}))

	start := time.Now()
	result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
		URL:        "https://8.8.8.8/api/enrich",
		Method:     "GET",
		MaxRetries: 2,
	})
	elapsed := time.Since(start)

	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	require.Equal(t, int32(2), attempts.Load())
	require.GreaterOrEqual(t, elapsed, 900*time.Millisecond)
	assert.Equal(t, map[string]any{"status": "ok"}, result.Value)
}

func TestHTTPEndpoint_RetryTransientNetworkErrorAnd5xx(t *testing.T) {
	var attempts atomic.Int32
	var receivedBodies []string
	engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
		bodyBytes, _ := io.ReadAll(req.Body)
		receivedBodies = append(receivedBodies, string(bodyBytes))
		n := attempts.Add(1)
		switch n {
		case 1:
			return nil, errors.New("temporary dial error")
		case 2:
			h := make(http.Header)
			h.Set("Retry-After", "0")
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     h,
				Body:       io.NopCloser(strings.NewReader(`unavailable`)),
				Request:    req,
			}, nil
		default:
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Request:    req,
			}, nil
		}
	}))

	result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-2", "row-2", "node-2", nil), &entities.HTTPEndpointConfig{
		URL:                "https://8.8.8.8/api/submit",
		Method:             "POST",
		Body:               json.RawMessage(`{"email":"alice@example.com"}`),
		MaxRetries:         3,
		SendIdempotencyKey: true,
	})

	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	require.Equal(t, int32(3), attempts.Load())
	require.Len(t, receivedBodies, 3)
	for i, b := range receivedBodies {
		assert.Equal(t, `{"email":"alice@example.com"}`, b, "attempt %d body should be intact", i+1)
	}
}

func TestHTTPEndpoint_DoesNotRetryNonRetryable4xx(t *testing.T) {
	codes := []int{
		http.StatusBadRequest,          // 400
		http.StatusUnauthorized,        // 401
		http.StatusForbidden,           // 403
		http.StatusNotFound,            // 404
		http.StatusUnprocessableEntity, // 422
	}

	for _, code := range codes {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var attempts atomic.Int32
			engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
				attempts.Add(1)
				return &http.Response{
					StatusCode: code,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"error":"client error"}`)),
					Request:    req,
				}, nil
			}))

			result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
				URL:        "https://8.8.8.8/api/resource",
				Method:     "GET",
				MaxRetries: 3,
			})

			require.NoError(t, err)
			require.Equal(t, entities.CellStatusFailed, result.Status)
			assert.Equal(t, int32(1), attempts.Load(), "HTTP %d must not retry", code)
		})
	}
}

func TestHTTPEndpoint_MaxRetriesClampedTo5(t *testing.T) {
	var attempts atomic.Int32
	engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
		attempts.Add(1)
		h := make(http.Header)
		h.Set("Retry-After", "0")
		return &http.Response{
			StatusCode: http.StatusInternalServerError,
			Header:     h,
			Body:       io.NopCloser(strings.NewReader(`server error`)),
			Request:    req,
		}, nil
	}))

	result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
		URL:        "https://8.8.8.8/api/fail",
		Method:     "GET",
		MaxRetries: 20, // should clamp to 5 => 6 total attempts
	})

	require.NoError(t, err)
	require.Equal(t, entities.CellStatusFailed, result.Status)
	assert.Equal(t, int32(6), attempts.Load())
}

func TestHTTPEndpoint_RetryRespectsContextCancellation(t *testing.T) {
	var attempts atomic.Int32
	engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
		attempts.Add(1)
		h := make(http.Header)
		h.Set("Retry-After", "60")
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     h,
			Body:       io.NopCloser(strings.NewReader(`rate limited`)),
			Request:    req,
		}, nil
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()

	start := time.Now()
	result, err := engine.executeHTTPEndpoint(ctx, newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
		URL:        "https://8.8.8.8/api/slow-retry",
		Method:     "GET",
		MaxRetries: 2,
	})
	elapsed := time.Since(start)

	require.NoError(t, err)
	require.Equal(t, entities.CellStatusFailed, result.Status)
	assert.Equal(t, int32(1), attempts.Load())
	assert.Less(t, elapsed, time.Second)
}

func TestHTTPEndpoint_ExplicitContentTypePreserved(t *testing.T) {
	tests := []struct {
		name        string
		headerKey   string
		contentType string
		body        json.RawMessage
		cellData    map[string]*entities.CellData
		wantBody    string
	}{
		{
			name:        "Standard casing form-urlencoded",
			headerKey:   "Content-Type",
			contentType: "application/x-www-form-urlencoded",
			body:        json.RawMessage(`"grant_type=client_credentials&client_id={{cid}}"`),
			cellData:    map[string]*entities.CellData{"cid": {Value: "abc123"}},
			wantBody:    "grant_type=client_credentials&client_id=abc123",
		},
		{
			name:        "Lowercase content-type header preserved",
			headerKey:   "content-type",
			contentType: "application/x-www-form-urlencoded; charset=utf-8",
			body:        json.RawMessage(`"foo=bar"`),
			cellData:    nil,
			wantBody:    "foo=bar",
		},
		{
			name:        "Form-urlencoded substitutes variables with url.QueryEscape to prevent parameter injection",
			headerKey:   "Content-Type",
			contentType: "application/x-www-form-urlencoded",
			body:        json.RawMessage(`"user={{user}}&scope=read"`),
			cellData:    map[string]*entities.CellData{"user": {Value: "a&role=admin"}},
			wantBody:    "user=a%26role%3Dadmin&scope=read",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const encKey = "0123456789abcdef0123456789abcdef"
			encContentType, err := utils.EncryptV1WithKey(tt.contentType, encKey)
			require.NoError(t, err)

			var gotContentType string
			var gotBody string
			engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
				gotContentType = req.Header.Get("Content-Type")
				b, _ := io.ReadAll(req.Body)
				gotBody = string(b)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
					Request:    req,
				}, nil
			}))
			engine.config.EncryptionKey = encKey

			result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", tt.cellData), &entities.HTTPEndpointConfig{
				URL:     "https://8.8.8.8/oauth/token",
				Method:  "POST",
				Headers: map[string]string{tt.headerKey: encContentType},
				Body:    tt.body,
			})

			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, result.Status)
			assert.Equal(t, tt.contentType, gotContentType)
			assert.Equal(t, tt.wantBody, gotBody)
		})
	}
}

func TestHTTPEndpoint_DefaultContentTypeApplicationJSON(t *testing.T) {
	var gotContentType string
	var gotBody string
	engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
		gotContentType = req.Header.Get("Content-Type")
		b, _ := io.ReadAll(req.Body)
		gotBody = string(b)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    req,
		}, nil
	}))

	result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
		URL:    "https://8.8.8.8/api/items",
		Method: "POST",
		Body:   json.RawMessage(`{"name":"widget"}`),
	})

	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "application/json", gotContentType)
	assert.Equal(t, `{"name":"widget"}`, gotBody)
}

func TestHTTPEndpoint_ResponseExtractPath(t *testing.T) {
	payload := `{
		"data": {
			"user": {"id": 42, "email": "alice@example.com", "active": true},
			"items": [
				{"name": "first", "tags": ["a", "b"]},
				{"name": "second", "tags": ["c"]}
			]
		}
	}`

	tests := []struct {
		name     string
		body     string
		path     string
		expected any
	}{
		{
			name:     "Nested primitive string",
			body:     payload,
			path:     "data.user.email",
			expected: "alice@example.com",
		},
		{
			name:     "Nested primitive number",
			body:     payload,
			path:     "data.user.id",
			expected: float64(42),
		},
		{
			name:     "Nested primitive bool",
			body:     payload,
			path:     "data.user.active",
			expected: true,
		},
		{
			name:     "Nested object",
			body:     payload,
			path:     "data.user",
			expected: map[string]any{"id": float64(42), "email": "alice@example.com", "active": true},
		},
		{
			name:     "Array element via dot index (gjson style)",
			body:     payload,
			path:     "data.items.1.name",
			expected: "second",
		},
		{
			name:     "Array element via bracket index",
			body:     payload,
			path:     "data.items[0].tags[1]",
			expected: "b",
		},
		{
			name:     "Leading $. prefix supported",
			body:     payload,
			path:     "$.data.items[0].name",
			expected: "first",
		},
		{
			name:     "Whitespace-only path falls back to full parsed JSON",
			body:     `{"ok":true}`,
			path:     "   ",
			expected: map[string]any{"ok": true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(tt.body)),
					Request:    req,
				}, nil
			}))

			result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
				URL:                 "https://8.8.8.8/api/data",
				Method:              "GET",
				ResponseExtractPath: tt.path,
			})

			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, result.Status)
			assert.Equal(t, tt.expected, result.Value)
		})
	}
}

func TestHTTPEndpoint_ResponseExtractPath_NoMatchFails(t *testing.T) {
	payload := `{"data":{"items":[{"name":"first"}]}}`
	cases := []struct{ name, body, path string }{
		{"missing path", payload, "data.nonexistent.field"},
		{"out of bounds index", payload, "data.items.99.name"},
		{"non-JSON response", "plain text response", "data.user.email"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tt.body)), Request: req}, nil
			}))
			result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
				URL: "https://8.8.8.8/api/data", Method: "GET", ResponseExtractPath: tt.path,
			})
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusFailed, result.Status)
			assert.ErrorContains(t, result.Error, "response_extract_path")
		})
	}
}

func TestHTTPEndpoint_IdempotencyKey(t *testing.T) {
	t.Run("POST attaches deterministic Idempotency-Key consistently across retries", func(t *testing.T) {
		var keys []string
		var attempts atomic.Int32
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			keys = append(keys, req.Header.Get("Idempotency-Key"))
			if attempts.Add(1) == 1 {
				h := make(http.Header)
				h.Set("Retry-After", "0")
				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Header:     h,
					Body:       io.NopCloser(strings.NewReader(`retry`)),
					Request:    req,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"created":true}`)),
				Request:    req,
			}, nil
		}))

		result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-42", "row-99", "node-7", nil), &entities.HTTPEndpointConfig{
			URL:                "https://8.8.8.8/api/orders",
			Method:             "POST",
			Body:               json.RawMessage(`{"amount":100}`),
			MaxRetries:         2,
			SendIdempotencyKey: true,
		})

		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, result.Status)
		wantKey := buildHTTPIdempotencyKey("job-42", "row-99", "node-7", `{"amount":100}`)
		require.Len(t, strings.Split(wantKey, ":"), 4)
		require.Len(t, strings.Split(wantKey, ":")[3], 12)
		require.Equal(t, []string{wantKey, wantKey}, keys)
	})

	t.Run("Modified body produces a different Idempotency-Key for the same job/row/node", func(t *testing.T) {
		var keys []string
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			keys = append(keys, req.Header.Get("Idempotency-Key"))
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Request:    req,
			}, nil
		}))

		for _, amount := range []string{`{"amount":100}`, `{"amount":200}`} {
			result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-42", "row-99", "node-7", nil), &entities.HTTPEndpointConfig{
				URL:                "https://8.8.8.8/api/orders",
				Method:             "POST",
				Body:               json.RawMessage(amount),
				SendIdempotencyKey: true,
			})
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, result.Status)
		}

		require.Len(t, keys, 2)
		assert.NotEqual(t, keys[0], keys[1])
		assert.True(t, strings.HasPrefix(keys[0], "job-42:row-99:node-7:"))
		assert.True(t, strings.HasPrefix(keys[1], "job-42:row-99:node-7:"))
	})

	t.Run("GET does not attach Idempotency-Key", func(t *testing.T) {
		var gotKey string
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			gotKey = req.Header.Get("Idempotency-Key")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Request:    req,
			}, nil
		}))

		result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
			URL:                "https://8.8.8.8/api/orders",
			Method:             "GET",
			SendIdempotencyKey: true,
		})

		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, result.Status)
		assert.Empty(t, gotKey)
	})

	t.Run("Manual Idempotency-Key is preserved", func(t *testing.T) {
		const encKey = "0123456789abcdef0123456789abcdef"
		encHeader, err := utils.EncryptV1WithKey("custom-key-123", encKey)
		require.NoError(t, err)

		var gotKey string
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			gotKey = req.Header.Get("Idempotency-Key")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Request:    req,
			}, nil
		}))
		engine.config.EncryptionKey = encKey

		result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
			URL:                "https://8.8.8.8/api/orders",
			Method:             "PATCH",
			Headers:            map[string]string{"idempotency-key": encHeader},
			Body:               json.RawMessage(`{"status":"paid"}`),
			SendIdempotencyKey: true,
		})

		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, result.Status)
		assert.Equal(t, "custom-key-123", gotKey)
	})
}

func TestHTTPEndpoint_WriteMethodRetryGate(t *testing.T) {
	t.Run("POST without SendIdempotencyKey does NOT retry on 500", func(t *testing.T) {
		var attempts atomic.Int32
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`internal error`)),
				Request:    req,
			}, nil
		}))

		result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
			URL:                "https://8.8.8.8/api/orders",
			Method:             "POST",
			Body:               json.RawMessage(`{"amount":100}`),
			MaxRetries:         3,
			SendIdempotencyKey: false,
		})

		require.NoError(t, err)
		require.Equal(t, entities.CellStatusFailed, result.Status)
		assert.Equal(t, int32(1), attempts.Load(), "POST without SendIdempotencyKey must not retry on 500")
	})

	t.Run("POST without SendIdempotencyKey does NOT retry on transport error", func(t *testing.T) {
		var attempts atomic.Int32
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return nil, errors.New("connection reset by peer")
		}))

		result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
			URL:                "https://8.8.8.8/api/orders",
			Method:             "POST",
			Body:               json.RawMessage(`{"amount":100}`),
			MaxRetries:         3,
			SendIdempotencyKey: false,
		})

		require.NoError(t, err)
		require.Equal(t, entities.CellStatusFailed, result.Status)
		assert.Equal(t, int32(1), attempts.Load(), "POST without SendIdempotencyKey must not retry on transport error")
	})

	t.Run("POST with SendIdempotencyKey retries on 500 and succeeds", func(t *testing.T) {
		var attempts atomic.Int32
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				h := make(http.Header)
				h.Set("Retry-After", "0")
				return &http.Response{
					StatusCode: http.StatusInternalServerError,
					Header:     h,
					Body:       io.NopCloser(strings.NewReader(`internal error`)),
					Request:    req,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Request:    req,
			}, nil
		}))

		result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
			URL:                "https://8.8.8.8/api/orders",
			Method:             "POST",
			Body:               json.RawMessage(`{"amount":100}`),
			MaxRetries:         3,
			SendIdempotencyKey: true,
		})

		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, result.Status)
		assert.Equal(t, int32(2), attempts.Load())
	})

	t.Run("POST without SendIdempotencyKey still retries on 429", func(t *testing.T) {
		var attempts atomic.Int32
		engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				h := make(http.Header)
				h.Set("Retry-After", "0")
				return &http.Response{
					StatusCode: http.StatusTooManyRequests,
					Header:     h,
					Body:       io.NopCloser(strings.NewReader(`rate limited`)),
					Request:    req,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Request:    req,
			}, nil
		}))

		result, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
			URL:                "https://8.8.8.8/api/orders",
			Method:             "POST",
			Body:               json.RawMessage(`{"amount":100}`),
			MaxRetries:         2,
			SendIdempotencyKey: false,
		})

		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, result.Status)
		assert.Equal(t, int32(2), attempts.Load())
	})
}

func TestParseHTTPRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		header string
		want   time.Duration
		wantOK bool
	}{
		{name: "Empty", header: "", want: 0, wantOK: false},
		{name: "Integer seconds", header: "5", want: 5 * time.Second, wantOK: true},
		{name: "Integer zero", header: "0", want: 0, wantOK: true},
		{name: "Integer clamped to 90s", header: "300", want: 90 * time.Second, wantOK: true},
		{name: "Integer overflow guarded and clamped to 90s", header: "9223372036854775807", want: 90 * time.Second, wantOK: true},
		{name: "Integer beyond int64 max clamped to 90s", header: "99999999999999999999999999", want: 90 * time.Second, wantOK: true},
		{name: "Negative integer clamped to 0", header: "-5", want: 0, wantOK: true},
		{name: "HTTP-date future 15s", header: now.Add(15 * time.Second).Format(http.TimeFormat), want: 15 * time.Second, wantOK: true},
		{name: "HTTP-date future clamped to 90s", header: now.Add(5 * time.Minute).Format(http.TimeFormat), want: 90 * time.Second, wantOK: true},
		{name: "HTTP-date past clamped to 0", header: now.Add(-10 * time.Second).Format(http.TimeFormat), want: 0, wantOK: true},
		{name: "Garbage value", header: "not-a-date", want: 0, wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseHTTPRetryAfter(tt.header, now)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHTTPEndpoint_DecryptsV1HeadersBeforeTemplateSubstitution(t *testing.T) {
	const encKey = "0123456789abcdef0123456789abcdef"
	t.Setenv("ENCRYPTION_KEY", encKey)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")

	encHeader, err := utils.EncryptV1("Bearer {{col-token-uuid}}")
	require.NoError(t, err)

	var gotAuth string
	engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
		gotAuth = req.Header.Get("Authorization")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    req,
		}, nil
	}))
	engine.config.EncryptionKey = encKey

	cellData := map[string]*entities.CellData{
		"col-token-uuid": {Value: "live-api-token-999"},
	}
	httpCfg := &entities.HTTPEndpointConfig{
		URL:     "https://8.8.8.8/api/check",
		Method:  "GET",
		Headers: map[string]string{"Authorization": encHeader},
	}

	// Execute twice to also confirm httpCfg.Headers is not mutated across rows.
	for i := 0; i < 2; i++ {
		gotAuth = ""
		res, execErr := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", cellData), httpCfg)
		require.NoError(t, execErr)
		require.Equal(t, entities.CellStatusCompleted, res.Status)
		assert.Equal(t, "Bearer live-api-token-999", gotAuth)
		assert.Equal(t, encHeader, httpCfg.Headers["Authorization"], "shared httpCfg.Headers must not be mutated")
	}
}

func TestHTTPEndpoint_RejectsUnprefixedPlaintextHeaders(t *testing.T) {
	const encKey = "0123456789abcdef0123456789abcdef"
	var called atomic.Int32
	engine := newTestHTTPEndpointEngine(creditTestTransport(func(req *http.Request) (*http.Response, error) {
		called.Add(1)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    req,
		}, nil
	}))
	engine.config.EncryptionKey = encKey

	res, err := engine.executeHTTPEndpoint(context.Background(), newTestHTTPEndpointExecReq("job-1", "row-1", "node-1", nil), &entities.HTTPEndpointConfig{
		URL:     "https://8.8.8.8/api/check",
		Method:  "GET",
		Headers: map[string]string{"Authorization": "Bearer request-fixture"},
	})
	require.NoError(t, err)
	assert.Equal(t, entities.CellStatusFailed, res.Status)
	assert.Equal(t, int32(0), called.Load(), "must not send outbound request when header is unencrypted plaintext")
}
