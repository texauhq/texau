package bundlevalidator

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var (
	kebabKeyRegex  = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	legacyKeyRegex = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
)

var validAuthPlacements = []string{"header", "query", "body", "url", "cookie", "basic"}

// ValidatePackage validates a PackageSpec against schema, security, host
// allowlist, and credential-testing rules.
func ValidatePackage(pkg *PackageSpec, opts Options) Result {
	res := NewResult()
	if pkg == nil {
		res.AddError("", "package_nil", "package spec must not be nil")
		return res
	}

	validatePackageKey(&res, pkg.PackageKey, opts)
	validatePackageMetadata(&res, pkg)

	if len(pkg.AllowedHosts) > 0 {
		res.Add(ValidateAllowedHosts(pkg.AllowedHosts)...)
	}

	validateNestedAllowedHosts(&res, "authConfig", pkg.AuthConfig)
	validateNestedAllowedHosts(&res, "testConfig", pkg.TestConfig)
	for path, endpoint := range packageCredentialEndpoints(pkg) {
		if path == "testConfig.endpoint" {
			continue // Checked together with testConfig method and allowlist.
		}
		if _, err := parseHTTPSHost(endpoint); err != nil {
			res.AddError(path, "invalid_auth_endpoint", err.Error())
		}
	}

	authType := validatePackageAuthConfig(&res, pkg.AuthConfig)
	validatePackageTestConfig(&res, pkg, authType, opts)

	if len(explicitPackageAllowedHosts(pkg)) == 0 {
		derived := EffectivePackageAllowedHosts(pkg)
		if len(derived) == 0 {
			msg := "package must define allowedHosts (or an HTTPS testConfig.endpoint / authConfig.endpoints.token)"
			if opts.AllowMissingLegacyTestConfig {
				res.AddWarning("allowedHosts", "missing_allowed_hosts", msg)
			} else {
				res.AddError("allowedHosts", "missing_allowed_hosts", msg)
			}
		} else if endpoint, _ := pkg.TestConfig["endpoint"].(string); strings.TrimSpace(endpoint) == "" {
			// Derived from authConfig.endpoints: validate derived hosts.
			for _, d := range ValidateAllowedHosts(derived) {
				d.Path = "authConfig.endpoints"
				res.Add(d)
			}
		}
	}

	return res
}

// ValidatePackageCredentialDestinations prevents existing package keys from acquiring
// new destinations for workspace credentials when a package definition is updated.
func ValidatePackageCredentialDestinations(existing, updated *PackageSpec) []Diagnostic {
	res := NewResult()
	trustedHosts := EffectivePackageAllowedHosts(existing)
	for i, entry := range EffectivePackageAllowedHosts(updated) {
		normalized := normalizeAllowedHostEntry(entry)
		if normalized == "" {
			continue // ValidatePackage reports invalid syntax.
		}
		covered := HostMatchesAllowlist(normalized, trustedHosts)
		if strings.HasPrefix(normalized, "*.") {
			covered = slices.ContainsFunc(trustedHosts, func(old string) bool {
				return normalizeAllowedHostEntry(old) == normalized
			})
		}
		if !covered {
			res.AddError(fmt.Sprintf("allowedHosts[%d]", i), "credential_host_expansion", "existing package credentials cannot be sent to a newly allowed host")
		}
	}

	previousEndpoints := packageCredentialEndpoints(existing)
	for path, endpoint := range packageCredentialEndpoints(updated) {
		host, port := credentialEndpointOrigin(endpoint)
		previous := previousEndpoints[path]
		previousHost, previousPort := credentialEndpointOrigin(previous)
		if host == "" || (host == previousHost && port == previousPort) {
			continue
		}
		// Host allowlists authorize the default HTTPS port for newly added endpoints.
		if previous == "" && port == "443" && HostMatchesAllowlist(host, trustedHosts) {
			continue
		}
		res.AddError(path, "credential_endpoint_change", "existing package credentials cannot be sent to a new endpoint origin")
	}
	return res.Errors
}

func packageCredentialEndpoints(pkg *PackageSpec) map[string]string {
	out := make(map[string]string)
	if endpoint, _ := pkg.TestConfig["endpoint"].(string); strings.TrimSpace(endpoint) != "" {
		out["testConfig.endpoint"] = endpoint
	}
	for _, name := range []string{"token_url", "authorization_url", "authorize_url", "revoke_url"} {
		if endpoint, _ := pkg.AuthConfig[name].(string); strings.TrimSpace(endpoint) != "" {
			out["authConfig."+name] = endpoint
		}
	}
	add := func(path string, config map[string]any) {
		endpoints, _ := config["endpoints"].(map[string]any)
		for name, value := range endpoints {
			if endpoint, ok := value.(string); ok && strings.TrimSpace(endpoint) != "" {
				out[path+".endpoints."+name] = endpoint
			}
		}
	}
	add("authConfig", pkg.AuthConfig)
	oauth, _ := pkg.AuthConfig["oauth2"].(map[string]any)
	add("authConfig.oauth2", oauth)
	return out
}

func credentialEndpointOrigin(endpoint string) (host, port string) {
	host, err := parseHTTPSHost(endpoint)
	if err != nil {
		return "", ""
	}
	u, _ := url.Parse(strings.TrimSpace(endpoint))
	port = u.Port()
	if port == "" {
		port = "443"
	}
	return host, port
}

func validateNestedAllowedHosts(res *Result, prefix string, config map[string]any) {
	raw, exists := config["allowedHosts"]
	if !exists {
		return
	}
	hosts, ok := stringHostList(raw)
	if !ok {
		res.AddError(prefix+".allowedHosts", "invalid_allowed_hosts", "allowedHosts must be an array of hostnames")
		return
	}
	for _, diagnostic := range ValidateAllowedHosts(hosts) {
		diagnostic.Path = prefix + "." + diagnostic.Path
		res.Add(diagnostic)
	}
}

func stringHostList(raw any) ([]string, bool) {
	switch values := raw.(type) {
	case []string:
		return values, true
	case []any:
		hosts := make([]string, len(values))
		for i, value := range values {
			host, ok := value.(string)
			if !ok {
				return nil, false
			}
			hosts[i] = host
		}
		return hosts, true
	default:
		return nil, false
	}
}

func validatePackageKey(res *Result, key string, opts Options) {
	if strings.TrimSpace(key) == "" {
		res.AddError("packageKey", "missing_package_key", "packageKey is required")
		return
	}
	if len(key) > 100 {
		res.AddError("packageKey", "package_key_too_long", "packageKey must be 100 characters or less")
		return
	}
	if kebabKeyRegex.MatchString(key) {
		return
	}
	if opts.AllowLegacyKeys && legacyKeyRegex.MatchString(key) {
		res.AddWarning("packageKey", "legacy_key_format", fmt.Sprintf("packageKey %q uses legacy key format; new packages must use kebab-case", key))
		return
	}
	res.AddError("packageKey", "invalid_package_key", fmt.Sprintf("packageKey %q must be kebab-case (lowercase letters, digits, and single hyphens)", key))
}

func validatePackageMetadata(res *Result, pkg *PackageSpec) {
	if strings.TrimSpace(pkg.DisplayName) == "" {
		res.AddError("displayName", "missing_display_name", "displayName is required")
	} else {
		if len(pkg.DisplayName) > 255 {
			res.AddError("displayName", "display_name_too_long", "displayName must be 255 characters or less")
		}
		res.Add(ValidateMetadataText("displayName", pkg.DisplayName)...)
	}

	if pkg.Description != "" {
		res.Add(ValidateMetadataText("description", pkg.Description)...)
	}

	if pkg.IconURL != "" {
		res.Add(ValidateIconURL("iconUrl", pkg.IconURL)...)
	}

	for i, cat := range pkg.Categories {
		path := fmt.Sprintf("categories[%d]", i)
		if strings.TrimSpace(cat) == "" {
			res.AddError(path, "invalid_category", "category must not be empty")
			continue
		}
		res.Add(ValidateMetadataText(path, cat)...)
	}
}

func validatePackageAuthConfig(res *Result, authConfig map[string]any) string {
	if len(authConfig) == 0 {
		res.AddError("authConfig.type", "missing_auth_type", "authConfig.type is required")
		return ""
	}

	authType, _ := authConfig["type"].(string)
	authType = strings.TrimSpace(authType)
	if authType == "" {
		res.AddError("authConfig.type", "missing_auth_type", "authConfig.type is required")
	} else if !slices.Contains(ValidAuthTypes, authType) {
		res.AddError("authConfig.type", "invalid_auth_type", fmt.Sprintf("authConfig.type %q must be one of: %s", authType, strings.Join(ValidAuthTypes, ", ")))
	}

	if rawFields, exists := authConfig["fields"]; exists && rawFields != nil {
		fields, ok := toMapSlice(rawFields)
		if !ok {
			res.AddError("authConfig.fields", "invalid_auth_fields", "authConfig.fields must be an array of field objects")
		} else {
			for i, field := range fields {
				fieldPath := fmt.Sprintf("authConfig.fields[%d]", i)
				name, _ := field["name"].(string)
				if strings.TrimSpace(name) == "" {
					res.AddError(fieldPath+".name", "missing_auth_field_name", "auth field name is required")
				}
				placement, _ := field["placement"].(string)
				if placement != "" && !slices.Contains(validAuthPlacements, placement) {
					res.AddError(fieldPath+".placement", "invalid_auth_field_placement", fmt.Sprintf("auth field placement %q must be one of: %s", placement, strings.Join(validAuthPlacements, ", ")))
				}
				if placement == "header" && name != "" && !IsValidHeaderName(name) {
					res.AddError(fieldPath+".name", "invalid_header_name", fmt.Sprintf("header name %q is not a valid RFC 7230 token", name))
				}
				if label, ok := field["label"].(string); ok && label != "" {
					res.Add(ValidateMetadataText(fieldPath+".label", label)...)
				}
				if desc, ok := field["description"].(string); ok && desc != "" {
					res.Add(ValidateMetadataText(fieldPath+".description", desc)...)
				}
			}
		}
	}

	scanMapForLiteralSecrets(res, "authConfig", authConfig)
	return authType
}

func validatePackageTestConfig(res *Result, pkg *PackageSpec, authType string, opts Options) {
	requiresTestConfig := authType == "api_key" || authType == "bearer_token" || authType == "basic"

	if pkg.TestConfig != nil {
		if _, hasURL := pkg.TestConfig["url"]; hasURL {
			res.AddError("testConfig.url", "test_config_use_endpoint", "testConfig must use 'endpoint' instead of 'url'")
		}
	}

	endpoint, _ := pkg.TestConfig["endpoint"].(string)
	endpoint = strings.TrimSpace(endpoint)

	if endpoint == "" {
		if requiresTestConfig {
			msg := fmt.Sprintf("packages with authConfig.type %q must define testConfig.endpoint", authType)
			if opts.AllowMissingLegacyTestConfig {
				res.AddWarning("testConfig.endpoint", "missing_test_config", msg)
			} else {
				res.AddError("testConfig.endpoint", "missing_test_config", msg)
			}
		}
	} else {
		host, err := parseHTTPSHost(endpoint)
		if err != nil {
			res.AddError("testConfig.endpoint", "invalid_test_endpoint", fmt.Sprintf("invalid testConfig.endpoint: %v", err))
		} else if hosts := explicitPackageAllowedHosts(pkg); len(hosts) > 0 {
			if !HostMatchesAllowlist(host, hosts) {
				res.AddError("testConfig.endpoint", "endpoint_host_not_allowed", fmt.Sprintf("testConfig.endpoint host %q is not permitted by allowedHosts", host))
			}
		} else {
			// Derive default allowedHosts from testConfig.endpoint host when omitted.
			derived := []string{host}
			for _, d := range ValidateAllowedHosts(derived) {
				d.Path = "testConfig.endpoint"
				res.Add(d)
			}
		}
	}

	if pkg.TestConfig == nil {
		return
	}

	rawMethod, hasMethod := pkg.TestConfig["method"]
	if !hasMethod || rawMethod == nil {
		if requiresTestConfig {
			msg := fmt.Sprintf("packages with authConfig.type %q must define testConfig.method", authType)
			if opts.AllowMissingLegacyTestConfig {
				res.AddWarning("testConfig.method", "missing_test_config", msg)
			} else {
				res.AddError("testConfig.method", "missing_test_config", msg)
			}
		}
	} else {
		method, ok := rawMethod.(string)
		if !ok {
			res.AddError("testConfig.method", "invalid_http_method", fmt.Sprintf("testConfig.method must be one of: %s", strings.Join(ValidHTTPMethods, ", ")))
		} else if trimmed := strings.TrimSpace(method); trimmed == "" {
			if requiresTestConfig {
				msg := fmt.Sprintf("packages with authConfig.type %q must define testConfig.method", authType)
				if opts.AllowMissingLegacyTestConfig {
					res.AddWarning("testConfig.method", "missing_test_config", msg)
				} else {
					res.AddError("testConfig.method", "missing_test_config", msg)
				}
			} else {
				res.AddError("testConfig.method", "invalid_http_method", fmt.Sprintf("testConfig.method must be one of: %s", strings.Join(ValidHTTPMethods, ", ")))
			}
		} else if !slices.Contains(ValidHTTPMethods, strings.ToUpper(trimmed)) {
			res.AddError("testConfig.method", "invalid_http_method", fmt.Sprintf("testConfig.method must be one of: %s", strings.Join(ValidHTTPMethods, ", ")))
		}
	}

	if rawHeaders, ok := pkg.TestConfig["headers"]; ok && rawHeaders != nil {
		headers, ok := toStringMap(rawHeaders)
		if !ok {
			res.AddError("testConfig.headers", "invalid_test_headers", "testConfig.headers must be a map of header names to string values")
		} else {
			for k, v := range headers {
				headerPath := fmt.Sprintf("testConfig.headers.%s", k)
				if !IsValidHeaderName(k) {
					res.AddError(headerPath, "invalid_header_name", fmt.Sprintf("header name %q is not a valid RFC 7230 token", k))
				}
				if ScanLiteralSecret(k, v) {
					res.AddError(headerPath, "literal_secret_detected", fmt.Sprintf("header %q appears to contain a literal secret; use a template placeholder such as '{{api_key}}'", k))
				}
			}
		}
	}

	for k, v := range pkg.TestConfig {
		if k == "headers" || k == "endpoint" || k == "url" || k == "method" {
			continue
		}
		scanValueForLiteralSecrets(res, "testConfig."+k, k, v)
	}
}

func scanMapForLiteralSecrets(res *Result, prefix string, m map[string]any) {
	for k, v := range m {
		scanValueForLiteralSecrets(res, prefix+"."+k, k, v)
	}
}

func scanValueForLiteralSecrets(res *Result, path, key string, val any) {
	switch v := val.(type) {
	case string:
		if ScanLiteralSecret(key, v) {
			res.AddError(path, "literal_secret_detected", fmt.Sprintf("%s appears to contain a literal secret; use a template placeholder instead", path))
		}
	case map[string]any:
		scanMapForLiteralSecrets(res, path, v)
	case map[string]string:
		for k, s := range v {
			if ScanLiteralSecret(k, s) {
				res.AddError(path+"."+k, "literal_secret_detected", fmt.Sprintf("%s.%s appears to contain a literal secret; use a template placeholder instead", path, k))
			}
		}
	case []any:
		for i, item := range v {
			scanValueForLiteralSecrets(res, fmt.Sprintf("%s[%d]", path, i), key, item)
		}
	case []map[string]any:
		for i, item := range v {
			scanMapForLiteralSecrets(res, fmt.Sprintf("%s[%d]", path, i), item)
		}
	}
}

func toMapSlice(v any) ([]map[string]any, bool) {
	switch s := v.(type) {
	case []map[string]any:
		return s, true
	case []any:
		out := make([]map[string]any, 0, len(s))
		for _, item := range s {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			out = append(out, m)
		}
		return out, true
	default:
		return nil, false
	}
}

func toStringMap(v any) (map[string]string, bool) {
	switch m := v.(type) {
	case map[string]string:
		return m, true
	case map[string]any:
		out := make(map[string]string, len(m))
		for k, val := range m {
			s, ok := val.(string)
			if !ok {
				return nil, false
			}
			out[k] = s
		}
		return out, true
	default:
		return nil, false
	}
}
