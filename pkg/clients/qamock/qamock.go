// Package qamock provides a fail-closed, non-production HTTP transport wrapper
// that rewrites requests for allowlisted catalog provider hosts to a local QA
// mock server (QA_MOCK_PROVIDER_URL) while keeping non-allowlisted and
// skipped hosts on the caller's SSRF-guarded direct transport.
package qamock

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AllowedCatalogProviderHosts is the closed set of third-party SaaS provider
// hostnames that QA_MOCK_PROVIDER_URL is permitted to intercept.
// Loopback, link-local, metadata, and internal hosts must never appear here.
var AllowedCatalogProviderHosts = map[string]bool{
	"accounts.zoho.com":            true,
	"accounts.zoho.in":             true,
	"accounts.zoho.eu":             true,
	"accounts.zoho.com.au":         true,
	"accounts.zoho.jp":             true,
	"accounts.zoho.sa":             true,
	"accounts.zoho.com.cn":         true,
	"accounts.zohocloud.ca":        true,
	"accounts.zoho.uk":             true,
	"accounts.zoho.ae":             true,
	"accounts.zoho.sg":             true,
	"api.ai-ark.com":               true,
	"api.attio.com":                true,
	"api.github.com":               true,
	"api.gong.io":                  true,
	"api.heyreach.io":              true,
	"api.hubapi.com":               true,
	"api.instantly.ai":             true,
	"api.intercom.io":              true,
	"api.lemlist.com":              true,
	"api.perplexity.ai":            true,
	"api.pipedrive.com":            true,
	"api.reply.io":                 true,
	"api.richapi.ai":               true,
	"oauth2.googleapis.com":        true,
	"openrouter.ai":                true,
	"server.smartlead.ai":          true,
	"services.leadconnectorhq.com": true,
	"sheets.googleapis.com":        true,
	"slack.com":                    true,
	"www.zohoapis.com":             true,
	"www.zohoapis.in":              true,
	"www.zohoapis.eu":              true,
	"www.zohoapis.com.au":          true,
	"www.zohoapis.jp":              true,
	"www.zohoapis.ca":              true,
	"www.zohoapis.sa":              true,
	"www.zohoapis.com.cn":          true,
	"www.zohoapis.uk":              true,
	"www.zohoapis.ae":              true,
	"www.zohoapis.sg":              true,
}

// IsProductionAppEnv returns true when appEnv identifies a production deployment.
func IsProductionAppEnv(appEnv string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(appEnv))
	return trimmed == "production" || trimmed == "prod"
}

// ParseSkipHosts splits a comma-separated QA_MOCK_SKIP_HOSTS value into
// normalized lowercase hostnames.
func ParseSkipHosts(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"'`)
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// NewSkipHostSet converts a skip-host slice into a normalized lowercase lookup set.
func NewSkipHostSet(skipHosts []string) map[string]struct{} {
	set := make(map[string]struct{}, len(skipHosts))
	for _, h := range skipHosts {
		norm := strings.ToLower(strings.TrimSpace(h))
		if norm != "" {
			set[norm] = struct{}{}
		}
	}
	return set
}

// IsAllowedCatalogHost reports whether host belongs to AllowedCatalogProviderHosts.
func IsAllowedCatalogHost(host string) bool {
	return AllowedCatalogProviderHosts[strings.ToLower(strings.TrimSpace(host))]
}

// ValidateConfig validates QA_MOCK_PROVIDER_URL against APP_ENV.
// It fails closed in production and rejects malformed or non-HTTP(S) URLs.
func ValidateConfig(mockBaseURL, appEnv string) (*url.URL, error) {
	trimmed := strings.TrimSpace(mockBaseURL)
	if trimmed == "" {
		return nil, nil
	}
	if IsProductionAppEnv(appEnv) {
		return nil, fmt.Errorf("insecure configuration, refusing to start: QA_MOCK_PROVIDER_URL cannot be set when APP_ENV=%q", strings.TrimSpace(appEnv))
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid QA_MOCK_PROVIDER_URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("QA_MOCK_PROVIDER_URL must use http or https scheme, got %q", parsed.Scheme)
	}
	if parsed.User != nil {
		return nil, errors.New("QA_MOCK_PROVIDER_URL must not contain embedded credentials")
	}
	if strings.TrimSpace(parsed.Hostname()) == "" {
		return nil, errors.New("QA_MOCK_PROVIDER_URL must include a hostname")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = strings.TrimRight(parsed.RawPath, "/")
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	return parsed, nil
}

// ShouldRewriteURL reports whether u targets an allowlisted catalog provider host
// and is not excluded by skipSet.
func ShouldRewriteURL(u *url.URL, skipSet map[string]struct{}) bool {
	if u == nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || !AllowedCatalogProviderHosts[host] {
		return false
	}
	if _, skipped := skipSet[host]; skipped {
		return false
	}
	return true
}

// RewriteRequest returns a cloned request rewritten to <mockBase>/<origHost><origPath>?<origQuery>
// if req targets an eligible catalog provider host; otherwise it returns req untouched and false.
func RewriteRequest(req *http.Request, mockBase *url.URL, skipSet map[string]struct{}) (*http.Request, bool) {
	if req == nil || mockBase == nil || !ShouldRewriteURL(req.URL, skipSet) {
		return req, false
	}
	cloned := req.Clone(req.Context())
	origHost := strings.ToLower(strings.TrimSpace(req.URL.Hostname()))

	origPath := req.URL.Path
	if origPath != "" && !strings.HasPrefix(origPath, "/") {
		origPath = "/" + origPath
	}

	prefix := strings.TrimRight(mockBase.Path, "/")
	cloned.URL.Scheme = mockBase.Scheme
	cloned.URL.Host = mockBase.Host
	cloned.URL.Path = prefix + "/" + origHost + origPath

	if req.URL.RawPath != "" {
		rawOrigPath := req.URL.RawPath
		if !strings.HasPrefix(rawOrigPath, "/") {
			rawOrigPath = "/" + rawOrigPath
		}
		rawPrefix := strings.TrimRight(mockBase.EscapedPath(), "/")
		cloned.URL.RawPath = rawPrefix + "/" + origHost + rawOrigPath
	} else {
		cloned.URL.RawPath = ""
	}

	cloned.Host = mockBase.Host
	return cloned, true
}

// ResolveComposioBaseURL returns explicitBaseURL when configured, or
// <mockBaseURL>/composio when non-prod mock mode is active and neither
// "composio" nor "backend.composio.dev" is in skipHosts.
func ResolveComposioBaseURL(explicitBaseURL, mockBaseURL string, skipHosts []string, appEnv string) (string, error) {
	mockBase, err := ValidateConfig(mockBaseURL, appEnv)
	if err != nil {
		return "", err
	}
	if trimmed := strings.TrimSpace(explicitBaseURL); trimmed != "" {
		return trimmed, nil
	}
	if mockBase == nil {
		return "", nil
	}
	skipSet := NewSkipHostSet(skipHosts)
	if _, skipped := skipSet["composio"]; skipped {
		return "", nil
	}
	if _, skipped := skipSet["backend.composio.dev"]; skipped {
		return "", nil
	}
	return strings.TrimRight(mockBase.String(), "/") + "/composio", nil
}

// NewFailClosedClient returns an *http.Client that fails every request with err.
func NewFailClosedClient(timeout time.Duration, err error) *http.Client {
	if err == nil {
		err = errors.New("http client misconfigured")
	}
	return &http.Client{
		Timeout: timeout,
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, err
		}),
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type catalogRoundTripper struct {
	mockBase        *url.URL
	skipSet         map[string]struct{}
	mockTransport   http.RoundTripper
	directTransport http.RoundTripper
}

func (rt *catalogRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if rewritten, ok := RewriteRequest(req, rt.mockBase, rt.skipSet); ok {
		return rt.mockTransport.RoundTrip(rewritten)
	}
	return rt.directTransport.RoundTrip(req)
}

// NewCatalogClient constructs an *http.Client that routes allowlisted catalog
// provider hosts (minus skipHosts) through mockBaseURL, and keeps all other
// hosts and redirects strictly guarded by directTransport / checkRedirectPolicy /
// validateDirectURL.
func NewCatalogClient(
	timeout time.Duration,
	mockBaseURL string,
	skipHosts []string,
	appEnv string,
	directTransport http.RoundTripper,
	checkRedirectPolicy func(*http.Request, []*http.Request) error,
	validateDirectURL func(*url.URL) error,
) (*http.Client, error) {
	mockBase, err := ValidateConfig(mockBaseURL, appEnv)
	if err != nil {
		return nil, err
	}
	if directTransport == nil {
		directTransport = http.DefaultTransport
	}
	if mockBase == nil {
		return &http.Client{
			Timeout:   timeout,
			Transport: directTransport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > 10 {
					return errors.New("too many redirects")
				}
				if checkRedirectPolicy != nil {
					if err := checkRedirectPolicy(req, via); err != nil {
						return err
					}
				}
				if validateDirectURL != nil {
					if err := validateDirectURL(req.URL); err != nil {
						return fmt.Errorf("redirect target blocked by security policy: %w", err)
					}
				}
				return nil
			},
		}, nil
	}

	skipSet := NewSkipHostSet(skipHosts)
	mockTransport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}

	return &http.Client{
		Timeout: timeout,
		Transport: &catalogRoundTripper{
			mockBase:        mockBase,
			skipSet:         skipSet,
			mockTransport:   mockTransport,
			directTransport: directTransport,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 10 {
				return errors.New("too many redirects")
			}
			if checkRedirectPolicy != nil {
				if err := checkRedirectPolicy(req, via); err != nil {
					return err
				}
			}
			if ShouldRewriteURL(req.URL, skipSet) {
				return nil
			}
			if validateDirectURL != nil {
				if err := validateDirectURL(req.URL); err != nil {
					return fmt.Errorf("redirect target blocked by security policy: %w", err)
				}
			}
			if len(via) > 0 && (ShouldRewriteURL(via[0].URL, skipSet) || strings.EqualFold(via[0].URL.Host, mockBase.Host)) {
				return fmt.Errorf("redirect from mocked provider to non-allowlisted host %q is blocked", req.URL.Hostname())
			}
			return nil
		},
	}, nil
}
