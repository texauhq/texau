package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

const (
	// CustomFunctionsPackageID is the seeded ActionPackage ID for TexAu Custom Functions.
	CustomFunctionsPackageID = "019ab53b-65de-79c0-afee-72370da6de1b"

	// InternalSecretHeader authenticates internal workflow-to-backend custom-function requests.
	InternalSecretHeader = "X-TexAu-Internal-Secret"
)

// HTTPHelper provides shared HTTP request building functionality
type HTTPHelper struct {
	logger                      *clients.Logger
	authHelper                  *AuthHelper
	internalSecret              string
	internalBackendHost         string
	internalBackendOriginScheme string
	internalBackendOriginHost   string
}

// NewHTTPHelper creates a new HTTP helper
func NewHTTPHelper(logger *clients.Logger, authHelper *AuthHelper) *HTTPHelper {
	return &HTTPHelper{
		logger:     logger,
		authHelper: authHelper,
	}
}

// ConfigureInternalBackend configures the shared secret and internal backend address
// used strictly when calling CustomFunctionsPackage endpoints on the backend service.
func (h *HTTPHelper) ConfigureInternalBackend(secret, backendGRPCAddress string) {
	if h == nil {
		return
	}
	h.internalSecret = strings.TrimSpace(secret)
	host := strings.TrimSpace(backendGRPCAddress)
	if strings.HasPrefix(strings.ToLower(host), "grpcs://") {
		if target, err := url.Parse(host); err == nil {
			host = target.Host
		}
	}
	if splitHost, _, err := net.SplitHostPort(host); err == nil && splitHost != "" {
		host = splitHost
	}
	h.internalBackendHost = host
}

// ConfigureInternalBackendOrigin configures the loopback HTTP origin (such as WEBHOOK_BASE_URL)
// used when rewriting seeded http://backend:8080 CustomFunctionsPackage URLs on host-mode dev runs.
// Non-loopback URLs are ignored so external domains never receive the internal secret.
func (h *HTTPHelper) ConfigureInternalBackendOrigin(originURL string) {
	if h == nil {
		return
	}
	h.internalBackendOriginScheme = ""
	h.internalBackendOriginHost = ""
	parsed, err := url.Parse(strings.TrimSpace(originURL))
	if err != nil || parsed.Host == "" {
		return
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || !isLoopbackHostname(parsed.Hostname()) {
		return
	}
	h.internalBackendOriginScheme = parsed.Scheme
	h.internalBackendOriginHost = parsed.Host
}

func isLoopbackHostname(host string) bool {
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
}

// hasLoopbackBackendTarget reports host-mode dev, where the backend gRPC address is loopback.
// A loopback WEBHOOK_BASE_URL alone is not enough: in docker-compose it is the browser-facing
// URL, and the workflow container's own loopback is not the backend.
func (h *HTTPHelper) hasLoopbackBackendTarget() bool {
	return h != nil && isLoopbackHostname(h.internalBackendHost)
}

func (h *HTTPHelper) shouldAttachInternalSecret(packageID, rawURL string) bool {
	if h == nil || h.internalSecret == "" || packageID != CustomFunctionsPackageID {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false
	}
	if !strings.HasPrefix(u.Path, "/api/v1/custom-functions/") {
		return false
	}
	reqHost := u.Hostname()
	if reqHost == "" {
		return false
	}
	if h.internalBackendHost != "" && strings.EqualFold(reqHost, h.internalBackendHost) {
		return true
	}
	// Host-mode dev sets BACKEND_GRPC_ADDRESS=localhost:5050 while ActionRegistry seeds
	// http://backend:8080/...
	if h.hasLoopbackBackendTarget() && (isLoopbackHostname(reqHost) || strings.EqualFold(reqHost, "backend")) {
		return true
	}
	return false
}

// BuildHTTPRequestOptions contains options for building HTTP requests
type BuildHTTPRequestOptions struct {
	// PackageID identifies the ActionPackage owning the action (optional)
	PackageID string
	// ActionConfig contains the action configuration (url, method, query, headers, body)
	ActionConfig map[string]interface{}
	// AuthConfig contains authentication configuration
	AuthConfig map[string]interface{}
	// AuthCredentials contains authentication credentials
	AuthCredentials map[string]interface{}
	// URL is pre-substituted URL (optional, will override actionConfig url if provided)
	URL string
	// Method is pre-substituted HTTP method (optional, will override actionConfig method if provided)
	Method string
	// QueryParams are pre-built query parameters (optional, will override actionConfig query if provided)
	QueryParams map[string]string
	// Headers are pre-built headers (optional, will override actionConfig headers if provided)
	Headers map[string]string
	// BodyBytes are pre-built body bytes (optional, will override actionConfig body if provided)
	BodyBytes []byte
	// AllowedHosts optionally restricts the outbound request host to the package's allowlist.
	// When empty, BuildHTTPRequest also checks AuthConfig["allowedHosts"]; if still empty,
	// legacy seeded packages without allowedHosts continue to execute.
	AllowedHosts []string
	// UseURLParse if true, uses url.Parse for building query params (more robust)
	// if false, uses string concatenation (simpler, used by processor engine)
	UseURLParse bool
	// QueryEscapeValues if true, URL-escapes query parameter values (used by datasource engine)
	QueryEscapeValues bool
}

// BuildHTTPRequest builds an HTTP request from actionConfig with optional auth injection.
// This is a simplified version without template substitution - use engine-specific
// buildHTTPRequest methods for template substitution.
func (h *HTTPHelper) BuildHTTPRequest(ctx context.Context, opts BuildHTTPRequestOptions) (*http.Request, error) {
	// Get URL and method - use pre-substituted values if provided, otherwise from actionConfig
	requestURL := opts.URL
	if requestURL == "" {
		requestURL = GetString(opts.ActionConfig, "url")
	}
	method := opts.Method
	if method == "" {
		method = GetString(opts.ActionConfig, "method")
		if method == "" {
			method = "GET"
		}
	}

	// Build query parameters
	queryParams := make(map[string]string)
	if opts.QueryParams != nil {
		// Use pre-built query params (override actionConfig)
		for k, v := range opts.QueryParams {
			queryParams[k] = v
		}
	} else {
		// Fall back to actionConfig query if pre-built params not provided
		if queryMap, ok := opts.ActionConfig["query"].(map[string]interface{}); ok {
			for k, v := range queryMap {
				if vStr, ok := v.(string); ok {
					queryParams[k] = vStr
				}
			}
		}
	}

	// Build headers
	headers := make(map[string]string)
	if opts.Headers != nil {
		// Use pre-built headers (override actionConfig)
		for k, v := range opts.Headers {
			headers[k] = v
		}
	} else {
		// Fall back to actionConfig headers if pre-built headers not provided
		if headerMap, ok := opts.ActionConfig["headers"].(map[string]interface{}); ok {
			for k, v := range headerMap {
				if vStr, ok := v.(string); ok {
					headers[k] = vStr
				}
			}
		}
	}

	// Build body
	var bodyBytes []byte
	if opts.BodyBytes != nil {
		bodyBytes = opts.BodyBytes
	} else if opts.ActionConfig["body"] != nil {
		var err error
		bodyBytes, err = json.Marshal(opts.ActionConfig["body"])
		if err != nil {
			return nil, fmt.Errorf("failed to marshal body: %w", err)
		}
	}

	// Inject auth credentials
	if opts.AuthConfig != nil && opts.AuthCredentials != nil && h.authHelper != nil {
		h.authHelper.InjectAuth(queryParams, headers, &bodyBytes, opts.AuthConfig, opts.AuthCredentials)
	}

	// The engines send "{}" or "[]" when a configured body is empty after substitution.
	// A GET or HEAD must not carry it: Attio's edge answers 400 and resets the stream,
	// which the engines report as an unreadable reply.
	if m := strings.ToUpper(method); m == http.MethodGet || m == http.MethodHead {
		if b := string(bytes.TrimSpace(bodyBytes)); b == "{}" || b == "[]" {
			bodyBytes = nil
		}
	}

	// Reject CR, LF, or NUL in any header name or value after template substitution and auth injection.
	if err := validateHeadersNoCRLF(headers); err != nil {
		return nil, err
	}

	// Build URL with query params
	if len(queryParams) > 0 {
		if opts.UseURLParse {
			// Use url.Parse for robust query building
			u, err := url.Parse(requestURL)
			if err != nil {
				return nil, fmt.Errorf("invalid URL: %w", err)
			}
			q := u.Query()
			for k, v := range queryParams {
				q.Set(k, v)
			}
			u.RawQuery = q.Encode()
			requestURL = u.String()
		} else {
			// Use string concatenation (simpler, used by processor engine)
			// Use "&" if the URL already contains a "?" (params baked into the URL template)
			if strings.Contains(requestURL, "?") {
				requestURL += "&"
			} else {
				requestURL += "?"
			}
			for k, v := range queryParams {
				value := v
				if opts.QueryEscapeValues {
					value = url.QueryEscape(v)
				}
				requestURL += fmt.Sprintf("%s=%s&", k, value)
			}
			requestURL = strings.TrimSuffix(requestURL, "&")
		}
	}

	// In host-based local dev (BACKEND_GRPC_ADDRESS=localhost:5050), rewrite the seeded Docker
	// service hostname "backend" to the loopback WEBHOOK_BASE_URL origin, or the gRPC host.
	attachSecret := h.shouldAttachInternalSecret(opts.PackageID, requestURL)
	if attachSecret && h.hasLoopbackBackendTarget() {
		if u, parseErr := url.Parse(requestURL); parseErr == nil && strings.EqualFold(u.Hostname(), "backend") {
			if h.internalBackendOriginHost != "" {
				u.Scheme = h.internalBackendOriginScheme
				u.Host = h.internalBackendOriginHost
			} else if isLoopbackHostname(h.internalBackendHost) {
				if port := u.Port(); port != "" {
					u.Host = net.JoinHostPort(h.internalBackendHost, port)
				} else {
					u.Host = h.internalBackendHost
				}
			}
			requestURL = u.String()
		}
	}

	// Enforce package allowedHosts when declared (skipping internal backend requests).
	if !attachSecret {
		allowedHosts := opts.AllowedHosts
		if len(allowedHosts) == 0 && opts.AuthConfig != nil {
			allowedHosts = extractAllowedHostsFromMap(opts.AuthConfig)
		}
		if len(allowedHosts) > 0 {
			parsed, parseErr := url.Parse(requestURL)
			if parseErr != nil || parsed.Hostname() == "" {
				return nil, fmt.Errorf("invalid request URL for allowedHosts check")
			}
			if !HostMatchesAllowlist(parsed.Hostname(), allowedHosts) {
				return nil, fmt.Errorf("request host %q is not permitted by package allowedHosts", parsed.Hostname())
			}
		}
	}

	// Create HTTP request
	var httpReq *http.Request
	var err error
	if len(bodyBytes) > 0 {
		httpReq, err = http.NewRequestWithContext(ctx, method, requestURL, bytes.NewReader(bodyBytes))
	} else {
		httpReq, err = http.NewRequestWithContext(ctx, method, requestURL, nil)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}

	if attachSecret {
		httpReq.Header.Set(InternalSecretHeader, h.internalSecret)
	}

	return httpReq, nil
}

// AttachPackageAllowedHosts attaches any declared package allowedHosts onto authConfig
// (if not already present) so BuildHTTPRequest enforces them at runtime.
func AttachPackageAllowedHosts(authConfig map[string]interface{}, testConfigJSON, authConfigJSON string) map[string]interface{} {
	hosts := ExtractPackageAllowedHosts(testConfigJSON, authConfigJSON)
	if len(hosts) == 0 {
		return authConfig
	}
	if authConfig == nil {
		authConfig = make(map[string]interface{})
	}
	if _, exists := authConfig["allowedHosts"]; !exists {
		authConfig["allowedHosts"] = hosts
	}
	return authConfig
}

// ExtractPackageAllowedHosts returns explicit allowedHosts from a package's
// testConfig or authConfig JSON, falling back to nil for legacy seeded packages
// that do not declare allowedHosts.
func ExtractPackageAllowedHosts(testConfigJSON, authConfigJSON string) []string {
	if strings.TrimSpace(testConfigJSON) != "" {
		var testCfg map[string]interface{}
		if err := json.Unmarshal([]byte(testConfigJSON), &testCfg); err == nil {
			if hosts := extractAllowedHostsFromMap(testCfg); len(hosts) > 0 {
				return hosts
			}
		}
	}
	if strings.TrimSpace(authConfigJSON) != "" {
		var authCfg map[string]interface{}
		if err := json.Unmarshal([]byte(authConfigJSON), &authCfg); err == nil {
			if hosts := extractAllowedHostsFromMap(authCfg); len(hosts) > 0 {
				return hosts
			}
		}
	}
	return nil
}

func extractAllowedHostsFromMap(m map[string]interface{}) []string {
	if len(m) == 0 {
		return nil
	}
	raw, ok := m["allowedHosts"]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		out := make([]string, 0, len(v))
		for _, s := range v {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
		return out
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					out = append(out, t)
				}
			}
		}
		return out
	default:
		return nil
	}
}

var blockedRuntimeWildcardSuffixes = map[string]struct{}{
	"amazonaws.com": {}, "herokuapp.com": {}, "workers.dev": {}, "ngrok.io": {},
	"ngrok-free.app": {}, "ngrok.app": {}, "trycloudflare.com": {}, "pages.dev": {},
	"vercel.app": {}, "netlify.app": {}, "onrender.com": {}, "fly.dev": {},
	"github.io": {}, "gitlab.io": {}, "web.app": {}, "firebaseapp.com": {},
	"azurewebsites.net": {}, "cloudfront.net": {}, "appspot.com": {},
	"run.app": {}, "s3.amazonaws.com": {}, "loca.lt": {}, "localtunnel.me": {},
}

func normalizeRuntimeHost(raw string) (string, bool) {
	trimmed := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n/\\:@") {
		return "", false
	}
	ascii, err := idna.Lookup.ToASCII(trimmed)
	if err != nil || ascii == "" {
		return "", false
	}
	ascii = strings.TrimSuffix(strings.ToLower(ascii), ".")
	if net.ParseIP(ascii) != nil {
		return "", false
	}
	if ascii == "localhost" || strings.HasSuffix(ascii, ".localhost") ||
		strings.HasSuffix(ascii, ".local") || strings.HasSuffix(ascii, ".internal") {
		return "", false
	}
	return ascii, true
}

func isSafeRuntimeWildcardBase(base string) bool {
	if _, blocked := blockedRuntimeWildcardSuffixes[base]; blocked {
		return false
	}
	etld, err := publicsuffix.EffectiveTLDPlusOne(base)
	if err != nil || etld == "" {
		return false
	}
	// Reject bare public suffixes and any wildcard under a blocked shared suffix.
	if ps, _ := publicsuffix.PublicSuffix(base); ps == base {
		return false
	}
	if _, blocked := blockedRuntimeWildcardSuffixes[etld]; blocked {
		return false
	}
	return true
}

// HostMatchesAllowlist returns true if host matches a validated exact or "*.domain" entry in allowlist.
func HostMatchesAllowlist(host string, allowlist []string) bool {
	h, ok := normalizeRuntimeHost(host)
	if !ok || len(allowlist) == 0 {
		return false
	}
	for _, raw := range allowlist {
		entry := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
		if entry == "" || entry == "*" {
			continue
		}
		if strings.HasPrefix(entry, "*.") {
			base, validBase := normalizeRuntimeHost(entry[2:])
			if !validBase || !isSafeRuntimeWildcardBase(base) {
				continue
			}
			suffix := "." + base
			if len(h) > len(suffix) && strings.HasSuffix(h, suffix) {
				return true
			}
			continue
		}
		normEntry, validEntry := normalizeRuntimeHost(entry)
		if !validEntry {
			continue
		}
		if h == normEntry {
			return true
		}
	}
	return false
}

func validateHeadersNoCRLF(headers map[string]string) error {
	for k, v := range headers {
		if strings.ContainsAny(k, "\r\n\x00") {
			return fmt.Errorf("header name contains forbidden control characters")
		}
		if strings.ContainsAny(v, "\r\n\x00") {
			return fmt.Errorf("header %q value contains forbidden control characters", k)
		}
	}
	return nil
}
