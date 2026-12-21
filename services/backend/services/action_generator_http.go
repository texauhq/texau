package services

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ohler55/ojg/jp"
	"github.com/ohler55/ojg/oj"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// maxAdminRedirects is the maximum number of redirects allowed for admin HTTP requests
const maxAdminRedirects = 10

// defaultMaxResponseBodySize is the post-decompression response body limit (2MB)
const defaultMaxResponseBodySize = 2 * 1024 * 1024

// errResponseTooLarge is returned when an HTTP response exceeds the bounded size limit.
var errResponseTooLarge = errors.New("response_too_large: response body exceeded 2 MB limit")

// adminSSRFValidator validates URLs against SSRF rules. Overridden only in package-internal unit tests
// to avoid live DNS lookups when testing with mock transports.
var adminSSRFValidator = validateURLForSSRF

// defaultHTTPTimeoutSeconds is the default HTTP timeout for admin requests
const defaultHTTPTimeoutSeconds = 30

// templateVarRegex matches {{variable}} placeholders
var templateVarRegex = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// getAdminHTTPTimeout returns the configured HTTP timeout or the default
func (s *service) getAdminHTTPTimeout() time.Duration {
	if s.config != nil && s.config.AdminHTTPTimeoutSeconds > 0 {
		return time.Duration(s.config.AdminHTTPTimeoutSeconds) * time.Second
	}
	return defaultHTTPTimeoutSeconds * time.Second
}

// getAdminMaxResponseBodySize returns the configured max response body size capped at 2 MB
func (s *service) getAdminMaxResponseBodySize() int64 {
	if s.config != nil && s.config.AdminMaxResponseBodySize > 0 && int64(s.config.AdminMaxResponseBodySize) < defaultMaxResponseBodySize {
		return int64(s.config.AdminMaxResponseBodySize)
	}
	return defaultMaxResponseBodySize
}

// getAdminHTTPClient returns the service's shared http.Client for admin requests.
// The client is initialized once in initAdminHTTPClient (called from NewService).
func (s *service) getAdminHTTPClient() *http.Client {
	return s.adminHTTPClient
}

// newCatalogProviderHTTPClient builds an SSRF-guarded HTTP client that wraps
// allowlisted catalog hosts in QA_MOCK_PROVIDER_URL in non-production environments.
func newCatalogProviderHTTPClient(cfg *entities.Config, timeout time.Duration) *http.Client {
	if cfg == nil || strings.TrimSpace(cfg.QAMockProviderURL) == "" {
		return newSSRFGuardedClient(timeout)
	}
	client, err := qamock.NewCatalogClient(
		timeout,
		cfg.QAMockProviderURL,
		cfg.QAMockSkipHosts,
		cfg.AppEnv,
		ssrfPinnedTransport(),
		stripCredentialsOnCrossHostRedirect,
		validateURLForSSRF,
	)
	if err != nil {
		return qamock.NewFailClosedClient(timeout, err)
	}
	return client
}

// newCatalogAIProviderFactory constructs an ai.ProviderFactory wired through the
// QA mock transport when QA_MOCK_PROVIDER_URL is configured.
func newCatalogAIProviderFactory(cfg *entities.Config, timeout time.Duration) ai.ProviderFactory {
	var httpClient *http.Client
	if cfg != nil && strings.TrimSpace(cfg.QAMockProviderURL) != "" {
		httpClient = newCatalogProviderHTTPClient(cfg, timeout)
	}
	if onlyPlatformAIKeys(cfg) {
		return ai.NewPlatformProviderFactory(httpClient)
	}
	return ai.NewProviderFactoryWithHTTPClient(httpClient)
}

// getIntegrationHTTPClient keeps provider key checks and OAuth exchanges on their
// original origin, including credentials carried in queries or request bodies.
func (s *service) getIntegrationHTTPClient() *http.Client {
	base := s.integrationHTTPClient
	if base == nil {
		base = newCatalogProviderHTTPClient(s.config, 30*time.Second)
	}
	client := *base
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 {
			origin := via[0].URL
			if !strings.EqualFold(req.URL.Scheme, origin.Scheme) || !strings.EqualFold(req.URL.Host, origin.Host) {
				return fmt.Errorf("provider credential redirect changed origin")
			}
		}
		if base.CheckRedirect != nil {
			return base.CheckRedirect(req, via)
		}
		if len(via) >= maxOutboundRedirects {
			return fmt.Errorf("stopped after %d redirects", maxOutboundRedirects)
		}
		return nil
	}
	return &client
}

// initAdminHTTPClient creates the admin HTTP client with dial-time SSRF IP pinning,
// SSRF-safe redirect handling, and connection pooling.
func (s *service) initAdminHTTPClient() {
	transport := ssrfPinnedTransport()
	transport.MaxIdleConns = 20
	transport.MaxIdleConnsPerHost = 10
	transport.IdleConnTimeout = 90 * time.Second

	s.adminHTTPClient = &http.Client{
		Timeout:   s.getAdminHTTPTimeout(),
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Enforce package allowedHosts on redirects before issuing DNS lookups
			if allowed := allowedHostsFromContext(req.Context()); len(allowed) > 0 {
				if !bundlevalidator.HostMatchesAllowlist(req.URL.Hostname(), allowed) {
					return fmt.Errorf("redirect blocked: host %q is not in package allowedHosts", req.URL.Hostname())
				}
			}
			// SSRF protection: validate every redirect URL
			if err := adminSSRFValidator(req.URL); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			// Disallow cross-host redirects when Secrets Manager credentials were injected, so
			// they are never forwarded to another host. Redirected requests keep the original context.
			if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) && hasInjectedAdminCredentials(req.Context()) {
				return fmt.Errorf("cross-host redirect blocked")
			}
			if len(via) >= maxAdminRedirects {
				return fmt.Errorf("stopped after %d redirects", maxAdminRedirects)
			}
			return stripCredentialsOnCrossHostRedirect(req, via)
		},
	}
}

// adminRateLimitScript is an atomic Lua script that increments a counter and sets TTL in one round-trip.
// This avoids the race condition where INCR succeeds but EXPIRE fails, leaving a key without TTL.
// KEYS[1] = rate limit key, ARGV[1] = TTL in seconds, ARGV[2] = max requests
// Returns: current count after increment
var adminRateLimitScript = `
local count = redis.call("INCR", KEYS[1])
if count == 1 then
  redis.call("EXPIRE", KEYS[1], tonumber(ARGV[1]))
end
return count
`

// checkAdminRateLimit enforces 30 requests/minute per rate limit key using an atomic Lua script.
// The key should include a user/session identifier to avoid cross-admin contention.
func (s *service) checkAdminRateLimit(ctx context.Context, key string) error {
	if s.redisClient == nil {
		return nil
	}
	rawClient := s.redisClient.GetRawClient()
	if rawClient == nil {
		return nil
	}
	result, err := rawClient.Eval(ctx, adminRateLimitScript, []string{key}, 60, 30).Int64()
	if err != nil {
		return fmt.Errorf("rate limit check failed: %w", err)
	}
	if result > 30 {
		return fmt.Errorf("rate limit exceeded: max 30 requests/minute")
	}
	return nil
}

type adminWorkspaceIDKey struct{}

// WithAdminWorkspaceID attaches the active workspace ID (from X-Workspace-Id) to ctx
// so admin test runners resolve credentials from the admin's workspace before falling back.
func WithAdminWorkspaceID(ctx context.Context, workspaceID string) context.Context {
	ws := strings.TrimSpace(workspaceID)
	if ws == "" {
		return ctx
	}
	return context.WithValue(ctx, adminWorkspaceIDKey{}, ws)
}

func adminWorkspaceIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if ws, ok := ctx.Value(adminWorkspaceIDKey{}).(string); ok {
		return strings.TrimSpace(ws)
	}
	return ""
}

type allowedHostsContextKey struct{}

func withAllowedHosts(ctx context.Context, hosts []string) context.Context {
	if len(hosts) == 0 {
		return ctx
	}
	return context.WithValue(ctx, allowedHostsContextKey{}, hosts)
}

func allowedHostsFromContext(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	hosts, _ := ctx.Value(allowedHostsContextKey{}).([]string)
	return hosts
}

// extractPackageAllowedHosts uses the same destination policy as bundle validation.
func extractPackageAllowedHosts(pkg *models.ActionPackage) []string {
	if pkg == nil {
		return nil
	}
	var spec bundlevalidator.PackageSpec
	_ = json.Unmarshal(pkg.TestConfig, &spec.TestConfig)
	_ = json.Unmarshal(pkg.AuthConfig, &spec.AuthConfig)
	return bundlevalidator.EffectivePackageAllowedHosts(&spec)
}

// getPackageCredentialsAndInject retrieves credentials from Secrets Manager and injects them into the request.
// Human callers can fall back to TEXAU_WORKSPACE_ID only after a membership check.
func (s *service) getPackageCredentialsAndInject(ctx context.Context, packageID string, headers map[string]string, query map[string]string) ([]string, error) {
	if packageID == "" {
		return nil, fmt.Errorf("package ID is required for credentials")
	}
	activeWS := adminWorkspaceIDFromContext(ctx)
	actor, _ := models.ActorFromContext(ctx)
	_, hasAgentPolicy := models.AgentPolicyFromContext(ctx)
	pinned := actor.Type == models.ActorAgent || hasAgentPolicy

	var candidates []string
	if activeWS != "" {
		candidates = append(candidates, activeWS)
	}
	var fallbackWS string
	if s.config != nil {
		fallbackWS = strings.TrimSpace(s.config.TexauWorkspaceID)
	}
	if !pinned && fallbackWS != "" && fallbackWS != activeWS {
		candidates = append(candidates, fallbackWS)
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no authorized workspace for package credentials")
	}

	pkg, err := s.repo.GetPackageByID(ctx, packageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get package: %w", err)
	}
	if pkg == nil || pkg.ID != packageID {
		return nil, fmt.Errorf("package not found")
	}

	var creds *clients.CrmCredentials
	var lastErr error
	for _, workspaceID := range candidates {
		if !pinned && workspaceID == fallbackWS {
			userID, _ := ctx.Value(contextkeys.UserID).(string)
			if userID == "" {
				continue
			}
			member, _, err := s.repo.GetWorkspaceMemberWithWorkspace(ctx, workspaceID, userID)
			if err != nil || member == nil || member.DeletedAt.Valid {
				continue
			}
		}

		apiKey, err := s.repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, pkg.ID)
		if err != nil {
			lastErr = fmt.Errorf("no credentials found for package: %w", err)
			continue
		}
		if apiKey == nil || !apiKey.IsActive || apiKey.PackageID != pkg.ID ||
			apiKey.ExternalSecretReference == nil || *apiKey.ExternalSecretReference == "" {
			continue
		}
		fetched, err := clients.GetCrmCredentials(ctx, s.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID)
		if err != nil {
			lastErr = fmt.Errorf("failed to get credentials: %w", err)
			continue
		}
		creds = fetched
		break
	}
	if creds == nil {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("no credentials found for package")
	}

	var authConfig map[string]interface{}
	if len(pkg.AuthConfig) > 0 {
		if err := json.Unmarshal(pkg.AuthConfig, &authConfig); err != nil {
			return nil, fmt.Errorf("failed to parse authConfig: %w", err)
		}
	}

	// Read canonical "type" first, falling back to legacy "auth_type"
	authType, _ := authConfig["type"].(string)
	authType = strings.TrimSpace(authType)
	if authType == "" {
		authType, _ = authConfig["auth_type"].(string)
		authType = strings.TrimSpace(authType)
	}
	var sensitiveValues []string

	switch authType {
	case "oauth2":
		if creds.AccessToken != "" {
			headers["Authorization"] = "Bearer " + creds.AccessToken
			sensitiveValues = append(sensitiveValues, creds.AccessToken)
		}
	case "api_key":
		if fields, ok := authConfig["fields"].([]interface{}); ok && len(fields) > 0 {
			if fieldMap, ok := fields[0].(map[string]interface{}); ok {
				fieldName, _ := fieldMap["name"].(string)
				// Read canonical "placement" first, falling back to legacy "location"
				placement, _ := fieldMap["placement"].(string)
				placement = strings.TrimSpace(placement)
				if placement == "" {
					placement, _ = fieldMap["location"].(string)
					placement = strings.TrimSpace(placement)
				}
				if fieldName != "" && creds.APIKey != "" {
					switch placement {
					case "query":
						query[fieldName] = creds.APIKey
					default:
						headers[fieldName] = creds.APIKey
					}
					sensitiveValues = append(sensitiveValues, creds.APIKey)
				}
			}
		}
	case "bearer_token":
		if creds.APIKey != "" {
			token := creds.APIKey
			if !strings.HasPrefix(token, "Bearer ") {
				token = "Bearer " + token
			}
			headers["Authorization"] = token
			sensitiveValues = append(sensitiveValues, creds.APIKey)
		}
	}

	return sensitiveValues, nil
}

// adminCredentialsInjectedKey marks a request context whose admin HTTP request carries
// credentials injected from Secrets Manager.
type adminCredentialsInjectedKey struct{}

// withInjectedAdminCredentials marks ctx when credentialValues is non-empty.
func withInjectedAdminCredentials(ctx context.Context, credentialValues []string) context.Context {
	if len(credentialValues) == 0 {
		return ctx
	}
	return context.WithValue(ctx, adminCredentialsInjectedKey{}, true)
}

// hasInjectedAdminCredentials reports whether ctx was marked by withInjectedAdminCredentials.
func hasInjectedAdminCredentials(ctx context.Context) bool {
	injected, _ := ctx.Value(adminCredentialsInjectedKey{}).(bool)
	return injected
}

// maskString masks any sensitive credential values (raw or URL-encoded) within a string
func maskString(s string, credentialValues []string) string {
	maskedVal := s
	for _, cred := range credentialValues {
		if cred == "" {
			continue
		}
		var replacement string
		if len(cred) > 8 {
			replacement = cred[:4] + "****" + cred[len(cred)-4:]
		} else {
			replacement = "****"
		}
		if strings.Contains(maskedVal, cred) {
			maskedVal = strings.ReplaceAll(maskedVal, cred, replacement)
		}
		if encoded := url.QueryEscape(cred); encoded != cred && strings.Contains(maskedVal, encoded) {
			maskedVal = strings.ReplaceAll(maskedVal, encoded, replacement)
		}
	}
	return maskedVal
}

// maskCredentials masks sensitive values in headers for display
func maskCredentials(headers map[string]string, credentialValues []string) map[string]string {
	masked := make(map[string]string, len(headers))
	for k, v := range headers {
		maskedVal := v
		for _, cred := range credentialValues {
			if cred != "" && strings.Contains(maskedVal, cred) {
				if len(cred) > 8 {
					maskedVal = strings.ReplaceAll(maskedVal, cred, cred[:4]+"****"+cred[len(cred)-4:])
				} else {
					maskedVal = strings.ReplaceAll(maskedVal, cred, "****")
				}
			}
		}
		masked[k] = maskedVal
	}
	return masked
}

// substituteTemplateVars replaces {{variable}} placeholders in a string
func substituteTemplateVars(template string, vars map[string]string) string {
	return templateVarRegex.ReplaceAllStringFunc(template, func(match string) string {
		name := strings.TrimSpace(match[2 : len(match)-2])
		if val, ok := vars[name]; ok {
			return val
		}
		return match
	})
}

// substituteMapVars replaces {{variable}} placeholders in all string values recursively
func substituteMapVars(m map[string]interface{}, vars map[string]string) map[string]interface{} {
	result := make(map[string]interface{}, len(m))
	for k, v := range m {
		result[k] = substituteAnyVars(v, vars)
	}
	return result
}

func substituteAnyVars(v interface{}, vars map[string]string) interface{} {
	switch val := v.(type) {
	case string:
		return substituteTemplateVars(val, vars)
	case map[string]interface{}:
		return substituteMapVars(val, vars)
	case []interface{}:
		out := make([]interface{}, len(val))
		for i, item := range val {
			out[i] = substituteAnyVars(item, vars)
		}
		return out
	default:
		return v
	}
}

// validateHeadersNoCRLF rejects any header name or value containing CR, LF, or NUL bytes.
func validateHeadersNoCRLF(headers map[string]string) error {
	for k, v := range headers {
		if strings.ContainsAny(k, "\r\n\x00") {
			return fmt.Errorf("invalid header name %q: contains forbidden control characters", k)
		}
		if strings.ContainsAny(v, "\r\n\x00") {
			return fmt.Errorf("invalid header %q: value contains forbidden control characters (CR, LF, or NUL)", k)
		}
	}
	return nil
}

// substituteURLTemplateVars substitutes {{var}} placeholders in a URL template,
// applying url.PathEscape to path segments and url.QueryEscape to query parameters.
func substituteURLTemplateVars(rawURL string, vars map[string]string) string {
	if len(vars) == 0 || !strings.Contains(rawURL, "{{") {
		return rawURL
	}

	// Split off fragment if present
	fragment := ""
	beforeFrag := rawURL
	if hashIdx := strings.Index(rawURL, "#"); hashIdx >= 0 {
		beforeFrag = rawURL[:hashIdx]
		fragment = rawURL[hashIdx:]
	}

	// Split base+path and query string
	beforeQuery := beforeFrag
	queryPart := ""
	hasQuery := false
	if qIdx := strings.Index(beforeFrag, "?"); qIdx >= 0 {
		beforeQuery = beforeFrag[:qIdx]
		queryPart = beforeFrag[qIdx+1:]
		hasQuery = true
	}

	// Split scheme+host from path so path placeholders use url.PathEscape
	schemeHost := beforeQuery
	pathPart := ""
	if sep := strings.Index(beforeQuery, "://"); sep >= 0 {
		afterScheme := beforeQuery[sep+3:]
		if slashIdx := strings.Index(afterScheme, "/"); slashIdx >= 0 {
			splitAt := sep + 3 + slashIdx
			schemeHost = beforeQuery[:splitAt]
			pathPart = beforeQuery[splitAt:]
		}
	}

	resolvedHost := substituteTemplateVars(schemeHost, vars)
	resolvedPath := templateVarRegex.ReplaceAllStringFunc(pathPart, func(match string) string {
		name := strings.TrimSpace(match[2 : len(match)-2])
		if val, ok := vars[name]; ok {
			return url.PathEscape(val)
		}
		return match
	})

	result := resolvedHost + resolvedPath
	if hasQuery {
		resolvedQuery := templateVarRegex.ReplaceAllStringFunc(queryPart, func(match string) string {
			name := strings.TrimSpace(match[2 : len(match)-2])
			if val, ok := vars[name]; ok {
				return url.QueryEscape(val)
			}
			return match
		})
		result += "?" + resolvedQuery
	}
	if fragment != "" {
		resolvedFrag := templateVarRegex.ReplaceAllStringFunc(fragment[1:], func(match string) string {
			name := strings.TrimSpace(match[2 : len(match)-2])
			if val, ok := vars[name]; ok {
				return url.PathEscape(val)
			}
			return match
		})
		result += "#" + resolvedFrag
	}
	return result
}

// renderSafeJSONBody serializes an action body with safe JSON escaping for all interpolated values.
func renderSafeJSONBody(bodyConfig interface{}, vars map[string]string) ([]byte, error) {
	if bodyConfig == nil {
		return nil, nil
	}
	switch b := bodyConfig.(type) {
	case map[string]interface{}:
		substituted := substituteMapVars(b, vars)
		return json.Marshal(substituted)
	case []interface{}:
		substituted := substituteAnyVars(b, vars)
		return json.Marshal(substituted)
	case string:
		trimmed := strings.TrimSpace(b)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			rendered := substituteJSONStringTemplate(b, vars)
			if !json.Valid([]byte(rendered)) {
				return nil, fmt.Errorf("rendered JSON body is not valid JSON")
			}
			return []byte(rendered), nil
		}
		return []byte(substituteTemplateVars(b, vars)), nil
	default:
		return json.Marshal(b)
	}
}

// substituteJSONStringTemplate substitutes {{var}} placeholders inside a JSON string template
// while tracking JSON string literal context so quotes, backslashes, and control characters
// are always JSON-escaped and cannot break out of a string or inject keys.
func substituteJSONStringTemplate(tmpl string, vars map[string]string) string {
	var out strings.Builder
	out.Grow(len(tmpl))

	inString := false
	escaped := false
	for i := 0; i < len(tmpl); {
		ch := tmpl[i]
		if inString {
			if escaped {
				out.WriteByte(ch)
				escaped = false
				i++
				continue
			}
			if ch == '\\' {
				out.WriteByte(ch)
				escaped = true
				i++
				continue
			}
			if ch == '"' {
				out.WriteByte(ch)
				inString = false
				i++
				continue
			}
		} else if ch == '"' {
			out.WriteByte(ch)
			inString = true
			i++
			continue
		}

		if ch == '{' && i+1 < len(tmpl) && tmpl[i+1] == '{' {
			if endRel := strings.Index(tmpl[i+2:], "}}"); endRel >= 0 {
				varName := strings.TrimSpace(tmpl[i+2 : i+2+endRel])
				if val, ok := vars[varName]; ok {
					encoded, _ := json.Marshal(val)
					if inString && len(encoded) >= 2 {
						// Strip surrounding quotes because we are already inside a JSON string literal
						out.Write(encoded[1 : len(encoded)-1])
					} else {
						out.Write(encoded)
					}
					i = i + 2 + endRel + 2
					continue
				}
			}
		}

		out.WriteByte(ch)
		i++
	}
	return out.String()
}

// readBoundedResponseBody reads at most maxBytes from resp.Body after gzip decompression
// (when Content-Encoding: gzip is set), returning errResponseTooLarge if exceeded.
func readBoundedResponseBody(resp *http.Response, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = defaultMaxResponseBodySize
	}
	var reader io.Reader = resp.Body
	if strings.EqualFold(strings.TrimSpace(resp.Header.Get("Content-Encoding")), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to decompress gzip response: %w", err)
		}
		defer func() { _ = gz.Close() }()
		reader = gz
	}

	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errResponseTooLarge
	}
	return data, nil
}

// executeHTTPRequest executes an HTTP request and returns the response
func (s *service) executeHTTPRequest(ctx context.Context, method, requestURL string, headers map[string]string, body []byte) (*http.Response, int64, error) {
	if err := validateHeadersNoCRLF(headers); err != nil {
		return nil, 0, err
	}

	client := s.getAdminHTTPClient()

	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, requestURL, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to create request: %w", err)
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	start := time.Now()
	resp, err := client.Do(req)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		return nil, latencyMs, fmt.Errorf("request failed: %w", err)
	}

	return resp, latencyMs, nil
}

// extractOutputsWithJSONPath uses ohler55/ojg to extract values via JSONPath expressions
func extractOutputsWithJSONPath(respBody []byte, outputSchema []responses.OutputParameter) map[string]*responses.ExtractedOutput {
	outputs := make(map[string]*responses.ExtractedOutput, len(outputSchema))

	// Parse response using ojg
	var data interface{}
	if err := oj.Unmarshal(respBody, &data); err != nil {
		for _, param := range outputSchema {
			outputs[param.Name] = &responses.ExtractedOutput{
				Path:    param.OutputPath,
				Matched: false,
			}
		}
		return outputs
	}

	for _, param := range outputSchema {
		output := &responses.ExtractedOutput{
			Path:    param.OutputPath,
			Matched: false,
		}

		if param.OutputPath == "" {
			outputs[param.Name] = output
			continue
		}

		path, err := jp.ParseString(param.OutputPath)
		if err != nil {
			outputs[param.Name] = output
			continue
		}

		results := path.Get(data)
		if len(results) > 0 {
			output.Value = results[0]
			output.Matched = true
		}

		outputs[param.Name] = output
	}

	return outputs
}

// ExecuteCurl executes a cURL command with credential injection and SSRF prevention
func (s *service) ExecuteCurl(ctx context.Context, req *requests.ExecuteCurlRequest) (*responses.ExecuteCurlResponse, error) {
	s.logger.Info(ctx, "ExecuteCurl started", "packageId", req.PackageID)

	// Rate limit check
	rateLimitID := req.AdminUserID
	if rateLimitID == "" {
		rateLimitID = req.PackageID
	}
	if err := s.checkAdminRateLimit(ctx, fmt.Sprintf("admin:execute-curl:%s", rateLimitID)); err != nil {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{err.Error()},
		}, nil
	}

	// Parse the cURL command
	parsedCurl, err := ParseCurlCommand(req.CurlCommand)
	if err != nil {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("failed to parse curl command: %s", err.Error())},
		}, nil
	}

	// SSRF validation
	parsedURL, err := url.Parse(parsedCurl.URL)
	if err != nil {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("invalid URL: %s", err.Error())},
		}, nil
	}
	if !strings.EqualFold(parsedURL.Scheme, "https") {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{"only https:// URLs are allowed"},
		}, nil
	}

	// Enforce package allowedHosts when package is known (before DNS lookup)
	var allowedHosts []string
	if s.repo != nil && req.PackageID != "" {
		if pkg, pkgErr := s.repo.GetPackageByID(ctx, req.PackageID); pkgErr == nil {
			allowedHosts = extractPackageAllowedHosts(pkg)
		}
	}
	if len(allowedHosts) > 0 && !bundlevalidator.HostMatchesAllowlist(parsedURL.Hostname(), allowedHosts) {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("host %q is not in package allowedHosts", parsedURL.Hostname())},
		}, nil
	}

	if err := adminSSRFValidator(parsedURL); err != nil {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("SSRF protection: %s", err.Error())},
		}, nil
	}

	// Inject credentials from Secrets Manager
	var credentialValues []string
	credentialValues, err = s.getPackageCredentialsAndInject(ctx, req.PackageID, parsedCurl.Headers, parsedCurl.Query)
	if err != nil {
		s.logger.Warn(ctx, "Could not inject package credentials", "error", err.Error())
	}
	if len(credentialValues) > 0 && len(allowedHosts) == 0 {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{"cannot execute request with injected credentials: package has no allowedHosts configured"},
		}, nil
	}

	if err := validateHeadersNoCRLF(parsedCurl.Headers); err != nil {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{err.Error()},
		}, nil
	}

	// Build final URL with query params
	finalURL := parsedCurl.URL
	if len(parsedCurl.Query) > 0 {
		u, err := url.Parse(parsedCurl.URL)
		if err == nil {
			q := u.Query()
			for k, v := range parsedCurl.Query {
				q.Set(k, v)
			}
			u.RawQuery = q.Encode()
			finalURL = u.String()
		}
	}

	// Marshal body
	var bodyBytes []byte
	if parsedCurl.Body != nil {
		bodyBytes, _ = json.Marshal(parsedCurl.Body)
	}

	// Execute request
	reqCtx := withAllowedHosts(withInjectedAdminCredentials(ctx, credentialValues), allowedHosts)
	resp, latencyMs, err := s.executeHTTPRequest(reqCtx, parsedCurl.Method, finalURL, parsedCurl.Headers, bodyBytes)
	if err != nil {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{maskString(err.Error(), credentialValues)},
			RequestDetails: &responses.RequestDetails{
				URL:     maskString(parsedCurl.URL, credentialValues),
				Method:  parsedCurl.Method,
				Headers: maskCredentials(parsedCurl.Headers, credentialValues),
			},
		}, nil
	}
	defer func() { _ = resp.Body.Close() }()

	// Read response with post-decompression 2 MB limit
	respBody, err := readBoundedResponseBody(resp, s.getAdminMaxResponseBodySize())
	if err != nil {
		return &responses.ExecuteCurlResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("failed to read response body: %s", err.Error())},
		}, nil
	}

	var jsonBody json.RawMessage
	if json.Valid(respBody) {
		jsonBody = respBody
	} else {
		jsonBody, _ = json.Marshal(string(respBody))
	}

	maskedHeaders := maskCredentials(parsedCurl.Headers, credentialValues)

	s.logger.Info(ctx, "ExecuteCurl completed", "statusCode", resp.StatusCode, "latencyMs", latencyMs)

	return &responses.ExecuteCurlResponse{
		Success:    true,
		StatusCode: resp.StatusCode,
		LatencyMs:  latencyMs,
		Body:       jsonBody,
		RequestDetails: &responses.RequestDetails{
			URL:        parsedCurl.URL,
			Method:     parsedCurl.Method,
			Headers:    maskedHeaders,
			StatusCode: resp.StatusCode,
			LatencyMs:  latencyMs,
		},
	}, nil
}

// TestAction tests an action end-to-end: validates, substitutes inputs, executes HTTP, extracts outputs via JSONPath
func (s *service) TestAction(ctx context.Context, req *requests.TestActionRequest) (*responses.TestActionResponse, error) {
	s.logger.Info(ctx, "TestAction started", "packageId", req.PackageID)

	// Rate limit check
	rateLimitID := req.AdminUserID
	if rateLimitID == "" {
		rateLimitID = req.PackageID
	}
	if err := s.checkAdminRateLimit(ctx, fmt.Sprintf("admin:test-action:%s", rateLimitID)); err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{err.Error()},
		}, nil
	}

	// Step 1: Parse and validate action data
	var actionData responses.ActionRegistryData
	if err := json.Unmarshal(req.ActionData, &actionData); err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("invalid actionData: %s", err.Error())},
		}, nil
	}

	validation := ValidateActionRegistry(&actionData)
	if !validation.IsValid {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  validation.Errors,
		}, nil
	}

	// Step 2: Parse actionConfig
	var actionConfig map[string]interface{}
	if err := json.Unmarshal(actionData.ActionConfig, &actionConfig); err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("invalid actionConfig: %s", err.Error())},
		}, nil
	}

	requestURL, _ := actionConfig["url"].(string)
	method, _ := actionConfig["method"].(string)
	if requestURL == "" {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{"actionConfig must contain url"},
		}, nil
	}
	if method == "" {
		method = "GET"
	}

	// Step 3: Substitute template variables with URL path/query escaping
	requestURL = substituteURLTemplateVars(requestURL, req.TestInputs)
	method = strings.ToUpper(method)

	headers := make(map[string]string)
	if hdrs, ok := actionConfig["headers"].(map[string]interface{}); ok {
		substituted := substituteMapVars(hdrs, req.TestInputs)
		for k, v := range substituted {
			if sv, ok := v.(string); ok {
				headers[k] = sv
			}
		}
	}

	queryParams := make(map[string]string)
	if queryConfig, ok := actionConfig["query"].(map[string]interface{}); ok {
		substituted := substituteMapVars(queryConfig, req.TestInputs)
		for k, v := range substituted {
			if sv, ok := v.(string); ok {
				queryParams[k] = sv
			}
		}
	}

	var bodyBytes []byte
	if bodyConfig, ok := actionConfig["body"]; ok && bodyConfig != nil {
		var bodyErr error
		bodyBytes, bodyErr = renderSafeJSONBody(bodyConfig, req.TestInputs)
		if bodyErr != nil {
			return &responses.TestActionResponse{
				Success: false,
				Errors:  []string{fmt.Sprintf("invalid body after substitution: %s", bodyErr.Error())},
			}, nil
		}
	}

	// Step 4: Inject credentials from Secrets Manager
	var credentialValues []string
	credentialValues, err := s.getPackageCredentialsAndInject(ctx, req.PackageID, headers, queryParams)
	if err != nil {
		s.logger.Warn(ctx, "Could not inject package credentials for test", "error", err.Error())
	}

	// Reject CR/LF/NUL in headers after substitution and credential injection
	if err := validateHeadersNoCRLF(headers); err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{err.Error()},
		}, nil
	}

	// Step 5: Build final URL with query params
	if len(queryParams) > 0 {
		parsedURL, err := url.Parse(requestURL)
		if err == nil {
			q := parsedURL.Query()
			for k, v := range queryParams {
				q.Set(k, v)
			}
			parsedURL.RawQuery = q.Encode()
			requestURL = parsedURL.String()
		}
	}

	// Step 6: allowedHosts & SSRF validation
	parsedURL, err := url.Parse(requestURL)
	if err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("invalid URL after substitution: %s", err.Error())},
		}, nil
	}
	if !strings.EqualFold(parsedURL.Scheme, "https") {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{"only https:// URLs are allowed"},
		}, nil
	}

	var allowedHosts []string
	if s.repo != nil && req.PackageID != "" {
		if pkg, pkgErr := s.repo.GetPackageByID(ctx, req.PackageID); pkgErr == nil {
			allowedHosts = extractPackageAllowedHosts(pkg)
		}
	}
	if len(credentialValues) > 0 && len(allowedHosts) == 0 {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{"cannot execute test with injected credentials: package has no allowedHosts configured"},
		}, nil
	}
	if len(allowedHosts) > 0 && !bundlevalidator.HostMatchesAllowlist(parsedURL.Hostname(), allowedHosts) {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("host %q is not in package allowedHosts", parsedURL.Hostname())},
		}, nil
	}

	if err := adminSSRFValidator(parsedURL); err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("SSRF protection: %s", err.Error())},
		}, nil
	}

	// Step 7: Execute HTTP request
	reqCtx := withAllowedHosts(withInjectedAdminCredentials(ctx, credentialValues), allowedHosts)
	resp, latencyMs, err := s.executeHTTPRequest(reqCtx, method, requestURL, headers, bodyBytes)
	if err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{maskString(err.Error(), credentialValues)},
			RequestDetails: &responses.RequestDetails{
				URL:     maskString(requestURL, credentialValues),
				Method:  method,
				Headers: maskCredentials(headers, credentialValues),
			},
		}, nil
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readBoundedResponseBody(resp, s.getAdminMaxResponseBodySize())
	if err != nil {
		return &responses.TestActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("failed to read response body: %s", err.Error())},
		}, nil
	}

	var rawJSON json.RawMessage
	if json.Valid(respBody) {
		rawJSON = respBody
	} else {
		rawJSON, _ = json.Marshal(string(respBody))
	}

	// Step 8: Extract outputs using JSONPath (ohler55/ojg — same as workflow service)
	var extractedOutputs map[string]*responses.ExtractedOutput
	if len(actionData.OutputParameterSchema) > 0 && json.Valid(respBody) {
		extractedOutputs = extractOutputsWithJSONPath(respBody, actionData.OutputParameterSchema)
	}

	maskedHeaders := maskCredentials(headers, credentialValues)

	s.logger.Info(ctx, "TestAction completed", "statusCode", resp.StatusCode, "latencyMs", latencyMs, "extractedCount", len(extractedOutputs))

	return &responses.TestActionResponse{
		Success: true,
		RequestDetails: &responses.RequestDetails{
			URL:        maskString(requestURL, credentialValues),
			Method:     method,
			Headers:    maskedHeaders,
			StatusCode: resp.StatusCode,
			LatencyMs:  latencyMs,
		},
		RawResponse:      rawJSON,
		ExtractedOutputs: extractedOutputs,
	}, nil
}
