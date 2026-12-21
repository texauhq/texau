package bundlevalidator

import (
	"encoding/json"
	"testing"
)

func hasCode(diags []Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestValidatePackage_ValidAPIKeyWithTestConfig(t *testing.T) {
	pkg := &PackageSpec{
		PackageKey:  "acme",
		DisplayName: "Acme",
		Description: "Acme enrichment API",
		IconURL:     "https://cdn.acme.example.com/logo.png",
		AuthConfig: map[string]any{
			"type": "api_key",
			"fields": []any{
				map[string]any{
					"name":      "X-API-Key",
					"placement": "header",
				},
			},
		},
		TestConfig: map[string]any{
			"endpoint": "https://api.acme.example.com/v1/me",
			"method":   "GET",
			"headers": map[string]any{
				"X-API-Key": "{{api_key}}",
			},
		},
	}

	res := ValidatePackage(pkg, Options{})
	if !res.Valid {
		t.Fatalf("expected Valid == true, got errors: %+v", res.Errors)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("expected 0 errors, got %+v", res.Errors)
	}
}

func TestValidatePackage_NonOAuthMissingTestConfig(t *testing.T) {
	requiredTypes := []string{"api_key", "bearer_token", "basic"}
	for _, authType := range requiredTypes {
		t.Run("requires_test_config_"+authType, func(t *testing.T) {
			pkg := &PackageSpec{
				PackageKey:  "acme",
				DisplayName: "Acme",
				AuthConfig: map[string]any{
					"type": authType,
				},
			}
			res := ValidatePackage(pkg, Options{})
			if res.Valid {
				t.Fatalf("expected Valid == false for authType %q without testConfig", authType)
			}
			if !hasCode(res.Errors, "missing_test_config") {
				t.Fatalf("expected error code missing_test_config, got: %+v", res.Errors)
			}
		})
	}

	t.Run("legacy_missing_test_config_warning", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme",
			AuthConfig: map[string]any{
				"type": "api_key",
			},
		}
		res := ValidatePackage(pkg, Options{AllowMissingLegacyTestConfig: true})
		if !res.Valid {
			t.Fatalf("expected Valid == true with AllowMissingLegacyTestConfig, got errors: %+v", res.Errors)
		}
		if !hasCode(res.Warnings, "missing_test_config") {
			t.Fatalf("expected warning code missing_test_config, got: %+v", res.Warnings)
		}
	})

	t.Run("missing_method_with_endpoint_fails", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme",
			AuthConfig: map[string]any{
				"type": "api_key",
			},
			TestConfig: map[string]any{
				"endpoint": "https://api.acme.example.com/v1/me",
			},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false when testConfig.method is missing for api_key")
		}
		if !hasCode(res.Errors, "missing_test_config") {
			t.Fatalf("expected error code missing_test_config, got: %+v", res.Errors)
		}

		legacyRes := ValidatePackage(pkg, Options{AllowMissingLegacyTestConfig: true})
		if !legacyRes.Valid {
			t.Fatalf("expected Valid == true with AllowMissingLegacyTestConfig, got errors: %+v", legacyRes.Errors)
		}
		if !hasCode(legacyRes.Warnings, "missing_test_config") {
			t.Fatalf("expected warning code missing_test_config, got: %+v", legacyRes.Warnings)
		}
	})

	exemptTypes := []string{"oauth2", "none", "composio"}
	for _, authType := range exemptTypes {
		t.Run("exempt_without_test_config_"+authType, func(t *testing.T) {
			pkg := &PackageSpec{
				PackageKey:   "acme",
				DisplayName:  "Acme",
				AllowedHosts: []string{"api.acme.example.com"},
				AuthConfig: map[string]any{
					"type": authType,
				},
			}
			res := ValidatePackage(pkg, Options{})
			if !res.Valid {
				t.Fatalf("expected Valid == true for authType %q without testConfig when allowedHosts is set, got errors: %+v", authType, res.Errors)
			}

			// Without allowedHosts or derivable endpoints, must fail closed.
			pkgNoHosts := &PackageSpec{
				PackageKey:  "acme",
				DisplayName: "Acme",
				AuthConfig: map[string]any{
					"type": authType,
				},
			}
			failRes := ValidatePackage(pkgNoHosts, Options{})
			if failRes.Valid || !hasCode(failRes.Errors, "missing_allowed_hosts") {
				t.Fatalf("expected missing_allowed_hosts for authType %q without allowedHosts, got valid=%v errors=%+v", authType, failRes.Valid, failRes.Errors)
			}
		})
	}
}

func TestValidatePackage_RejectsUrlTypoInTestConfig(t *testing.T) {
	pkg := &PackageSpec{
		PackageKey:  "acme",
		DisplayName: "Acme",
		AuthConfig: map[string]any{
			"type": "api_key",
		},
		TestConfig: map[string]any{
			"url":    "https://api.acme.example.com/v1/me",
			"method": "GET",
		},
	}

	res := ValidatePackage(pkg, Options{})
	if res.Valid {
		t.Fatalf("expected Valid == false when testConfig uses 'url' instead of 'endpoint'")
	}
	if !hasCode(res.Errors, "test_config_use_endpoint") {
		t.Fatalf("expected error code test_config_use_endpoint, got: %+v", res.Errors)
	}
}

func TestValidatePackage_LegacyPascalCaseGrandfathering(t *testing.T) {
	basePkg := func(key string) *PackageSpec {
		return &PackageSpec{
			PackageKey:   key,
			DisplayName:  "Pipedrive",
			AllowedHosts: []string{"api.pipedrive.com"},
			AuthConfig:   map[string]any{"type": "oauth2"},
		}
	}

	t.Run("legacy_key_fails_by_default", func(t *testing.T) {
		res := ValidatePackage(basePkg("PipedrivePackage"), Options{AllowLegacyKeys: false})
		if res.Valid {
			t.Fatalf("expected PipedrivePackage to fail when AllowLegacyKeys is false")
		}
		if !hasCode(res.Errors, "invalid_package_key") {
			t.Fatalf("expected error code invalid_package_key, got: %+v", res.Errors)
		}
	})

	t.Run("legacy_key_passes_with_warning_when_allowed", func(t *testing.T) {
		res := ValidatePackage(basePkg("PipedrivePackage"), Options{AllowLegacyKeys: true})
		if !res.Valid {
			t.Fatalf("expected PipedrivePackage to pass when AllowLegacyKeys is true, got errors: %+v", res.Errors)
		}
		if !hasCode(res.Warnings, "legacy_key_format") {
			t.Fatalf("expected warning code legacy_key_format, got: %+v", res.Warnings)
		}
	})

	t.Run("new_pascal_key_fails_by_default", func(t *testing.T) {
		res := ValidatePackage(basePkg("MyNewPkg"), Options{AllowLegacyKeys: false})
		if res.Valid {
			t.Fatalf("expected MyNewPkg to fail when AllowLegacyKeys is false")
		}
	})
}

func TestValidatePackage_AllowedHostsAndPSL(t *testing.T) {
	badHosts := []string{
		"*",
		"*.com",
		"*.workers.dev",
		"*.ngrok.io",
		"127.0.0.1",
		"192.168.1.10",
		"::1",
		"localhost",
		"*.localhost",
		"https://api.acme.example.com",
		"api.acme.example.com/v1",
	}

	for _, h := range badHosts {
		t.Run("reject_allowed_host_"+h, func(t *testing.T) {
			diags := ValidateAllowedHosts([]string{h})
			if len(diags) == 0 {
				t.Fatalf("expected host %q to be rejected, got 0 diagnostics", h)
			}
		})
	}

	goodHosts := []string{
		"api.acme.example.com",
		"*.acme.example.com",
	}
	if diags := ValidateAllowedHosts(goodHosts); len(diags) != 0 {
		t.Fatalf("expected valid hosts %v to pass, got: %+v", goodHosts, diags)
	}

	t.Run("rejects_endpoint_outside_allowed_hosts", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:   "acme",
			DisplayName:  "Acme",
			AllowedHosts: []string{"api.acme.example.com"},
			AuthConfig:   map[string]any{"type": "api_key"},
			TestConfig: map[string]any{
				"endpoint": "https://evil.other.example.com/v1/me",
				"method":   "GET",
			},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false when endpoint host is outside allowedHosts")
		}
		if !hasCode(res.Errors, "endpoint_host_not_allowed") {
			t.Fatalf("expected error code endpoint_host_not_allowed, got: %+v", res.Errors)
		}
	})

	t.Run("accepts_subdomain_matching_wildcard_allowed_host", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:   "acme",
			DisplayName:  "Acme",
			AllowedHosts: []string{"*.acme.example.com"},
			AuthConfig:   map[string]any{"type": "api_key"},
			TestConfig: map[string]any{
				"endpoint": "https://api.acme.example.com/v1/me",
				"method":   "GET",
			},
		}
		res := ValidatePackage(pkg, Options{})
		if !res.Valid {
			t.Fatalf("expected Valid == true for subdomain matching wildcard, got: %+v", res.Errors)
		}
	})
}

func TestValidatePackage_SanitizesMetadataAndIcon(t *testing.T) {
	t.Run("rejects_javascript_icon_url", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme",
			IconURL:     "javascript:alert(1)",
			AuthConfig:  map[string]any{"type": "none"},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected javascript: iconUrl to be rejected")
		}
		if !hasCode(res.Errors, "invalid_icon_url") {
			t.Fatalf("expected error code invalid_icon_url, got: %+v", res.Errors)
		}
	})

	t.Run("rejects_data_icon_url", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme",
			IconURL:     "data:image/svg+xml,<svg onload=alert(1)>",
			AuthConfig:  map[string]any{"type": "none"},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected data: iconUrl to be rejected")
		}
		if !hasCode(res.Errors, "invalid_icon_url") {
			t.Fatalf("expected error code invalid_icon_url, got: %+v", res.Errors)
		}
	})

	t.Run("rejects_script_in_display_name", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme <script>alert(1)</script>",
			AuthConfig:  map[string]any{"type": "none"},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected <script> in displayName to be rejected")
		}
		if !hasCode(res.Errors, "unsafe_html_content") {
			t.Fatalf("expected error code unsafe_html_content, got: %+v", res.Errors)
		}
	})

	t.Run("rejects_trojan_source_bidi_in_description", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme",
			Description: "Safe description \u202Egnirts",
			AuthConfig:  map[string]any{"type": "none"},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected Trojan Source U+202E bidi char in description to be rejected")
		}
		if !hasCode(res.Errors, "unsafe_bidi_char") {
			t.Fatalf("expected error code unsafe_bidi_char, got: %+v", res.Errors)
		}
	})
}

func TestHostMatchesAllowlist(t *testing.T) {
	allowlist := []string{"api.acme.example.com", "*.sub.example.com"}

	cases := []struct {
		host string
		want bool
	}{
		{"api.acme.example.com", true},
		{"API.ACME.EXAMPLE.COM", true},
		{"v2.sub.example.com", true},
		{"a.b.sub.example.com", true},
		{"sub.example.com", false},
		{"evil-sub.example.com", false},
		{"other.example.com", false},
		{"127.0.0.1", false},
		{"localhost", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := HostMatchesAllowlist(tc.host, allowlist); got != tc.want {
			t.Errorf("HostMatchesAllowlist(%q, %v) = %v, want %v", tc.host, allowlist, got, tc.want)
		}
	}
}

func TestScanLiteralSecret(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
		want  bool
	}{
		{"template_bearer", "Authorization", "Bearer {{api_key}}", false},
		{"template_header", "X-API-Key", "{{api_key}}", false},
		{"content_type", "Content-Type", "application/json", false},
		{"url_value", "endpoint", "https://api.acme.example.com/v1/me", false},
		{"openai_key", "Authorization", "Bea" + "rer " + "sk-" + "proj-1234567890abcdefghijklmnopqrstuvwxyz", true},
		{"github_pat", "X-Token", "gh" + "p_" + "1234567890abcdefghijklmnopqrstuvwxyz", true},
		{"high_entropy_api_key", "X-API-Key", "a8f5f167f44f4964e6c998dee827110c", true},
		{"placeholder_value", "X-API-Key", "your_api_key_here", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ScanLiteralSecret(tc.key, tc.value); got != tc.want {
				t.Errorf("ScanLiteralSecret(%q, %q) = %v, want %v", tc.key, tc.value, got, tc.want)
			}
		})
	}
}

func TestValidatePackage_RejectsLiteralSecretAndInvalidHeader(t *testing.T) {
	t.Run("literal_secret_in_test_headers", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme",
			AuthConfig:  map[string]any{"type": "api_key"},
			TestConfig: map[string]any{
				"endpoint": "https://api.acme.example.com/v1/me",
				"method":   "GET",
				"headers": map[string]any{
					"Authorization": "Bea" + "rer " + "sk-" + "live-9876543210abcdef9876543210abcdef",
				},
			},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected literal secret in testConfig.headers to be rejected")
		}
		if !hasCode(res.Errors, "literal_secret_detected") {
			t.Fatalf("expected error code literal_secret_detected, got: %+v", res.Errors)
		}
	})

	t.Run("invalid_rfc7230_header_name", func(t *testing.T) {
		pkg := &PackageSpec{
			PackageKey:  "acme",
			DisplayName: "Acme",
			AuthConfig: map[string]any{
				"type": "api_key",
				"fields": []any{
					map[string]any{
						"name":      "Bad Header\r\nInjected",
						"placement": "header",
					},
				},
			},
			TestConfig: map[string]any{
				"endpoint": "https://api.acme.example.com/v1/me",
				"method":   "GET",
			},
		}
		res := ValidatePackage(pkg, Options{})
		if res.Valid {
			t.Fatalf("expected invalid RFC 7230 header name to be rejected")
		}
		if !hasCode(res.Errors, "invalid_header_name") {
			t.Fatalf("expected error code invalid_header_name, got: %+v", res.Errors)
		}
	})
}

func TestIntegrationBundle_UnmarshalFormatAndVersion(t *testing.T) {
	raw := []byte(`{"format":"texau.integration-bundle","version":1}`)
	var bundle IntegrationBundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatalf("expected clean unmarshal, got error: %v", err)
	}
	if BundleFormat != "texau.integration-bundle" {
		t.Fatalf("got BundleFormat %q, want %q", BundleFormat, "texau.integration-bundle")
	}
	if bundle.Format != BundleFormat {
		t.Fatalf("got format %q, want %q", bundle.Format, BundleFormat)
	}
	if BundleVersion != 1 {
		t.Fatalf("got BundleVersion %d, want 1", BundleVersion)
	}
	if bundle.Version != BundleVersion {
		t.Fatalf("got version %d, want %d", bundle.Version, BundleVersion)
	}
}

func TestValidatePackageRejectsInvalidNestedAllowedHosts(t *testing.T) {
	for _, field := range []string{"authConfig", "testConfig"} {
		t.Run(field, func(t *testing.T) {
			pkg := &PackageSpec{PackageKey: "example", DisplayName: "Example",
				AuthConfig: map[string]any{"type": "none"},
				TestConfig: map[string]any{"endpoint": "https://api.example.com/me"},
			}
			cfg := pkg.AuthConfig
			if field == "testConfig" {
				cfg = pkg.TestConfig
			}
			cfg["allowedHosts"] = []any{"api.example.com", "https://invalid.example.com"}
			if result := ValidatePackage(pkg, Options{}); result.Valid {
				t.Fatal("package accepted a malformed nested host allowlist")
			}
		})
	}
}

func TestPackageCredentialDestinations_FlatOAuthURLs_EnforceTrustedOrigins(t *testing.T) {
	for _, field := range []string{"token_url", "authorization_url", "authorize_url", "revoke_url"} {
		t.Run(field, func(t *testing.T) {
			for _, tc := range []struct {
				name     string
				previous string
				next     string
				reject   bool
			}{
				{name: "change to unapproved host", previous: "https://login.vendor.com/oauth", next: "https://other.example.com/oauth", reject: true},
				{name: "add unapproved host", next: "https://other.example.com/oauth", reject: true},
				{name: "add wildcard member", next: "https://login.vendor.com:443/oauth"},
				{name: "add on unapproved port", next: "https://login.vendor.com:8443/oauth", reject: true},
				{name: "change port", previous: "https://login.vendor.com/oauth", next: "https://login.vendor.com:8443/oauth", reject: true},
				{name: "keep existing custom port", previous: "https://login.vendor.com:8443/oauth", next: "https://login.vendor.com:8443/oauth/v2"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					existing := &PackageSpec{AllowedHosts: []string{"*.vendor.com"}, AuthConfig: map[string]any{field: tc.previous}}
					updated := &PackageSpec{AllowedHosts: existing.AllowedHosts, AuthConfig: map[string]any{field: tc.next}}
					diags := ValidatePackageCredentialDestinations(existing, updated)
					if tc.reject {
						if len(diags) != 1 || diags[0].Code != "credential_endpoint_change" || diags[0].Path != "authConfig."+field {
							t.Fatalf("expected credential_endpoint_change on %s, got %+v", field, diags)
						}
					} else if len(diags) != 0 {
						t.Fatalf("expected trusted credential endpoint to be accepted, got %+v", diags)
					}
				})
			}
		})
	}
}

func TestValidatePackage_FlatOAuthURLs_RequireHTTPS(t *testing.T) {
	for _, field := range []string{"token_url", "authorization_url", "authorize_url", "revoke_url"} {
		t.Run(field, func(t *testing.T) {
			pkg := &PackageSpec{
				PackageKey:   "vendor",
				DisplayName:  "Vendor",
				AllowedHosts: []string{"login.vendor.com"},
				AuthConfig:   map[string]any{"type": "oauth2", field: "http://login.vendor.com/oauth"},
			}
			result := ValidatePackage(pkg, Options{})
			if len(result.Errors) != 1 || result.Errors[0].Code != "invalid_auth_endpoint" || result.Errors[0].Path != "authConfig."+field {
				t.Fatalf("expected invalid_auth_endpoint on %s, got %+v", field, result.Errors)
			}
		})
	}
}
