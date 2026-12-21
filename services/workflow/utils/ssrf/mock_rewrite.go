package ssrf

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
)

// AllowedCatalogProviderHosts lists every external SaaS provider hostname that
// may be routed to QA_MOCK_PROVIDER_URL in non-production environments.
var AllowedCatalogProviderHosts = qamock.AllowedCatalogProviderHosts

// NewCatalogProviderClient builds an HTTP client for catalog/provider calls.
// When mockBaseURL is empty, it returns ssrf.NewClient(timeout) unchanged.
// When mockBaseURL is non-empty, it fails closed in production/prod appEnv and
// otherwise rewrites only AllowedCatalogProviderHosts (minus skipHosts) to
// mockBaseURL, keeping all other hosts and redirects strictly SSRF-guarded.
func NewCatalogProviderClient(timeout time.Duration, mockBaseURL string, skipHosts []string, appEnv string) (*http.Client, error) {
	if _, err := qamock.ValidateConfig(mockBaseURL, appEnv); err != nil {
		return nil, err
	}
	if strings.TrimSpace(mockBaseURL) == "" {
		return NewClient(timeout), nil
	}
	return newCatalogProviderClientWithDirectTransport(timeout, mockBaseURL, skipHosts, appEnv, NewClient(timeout).Transport)
}

func newCatalogProviderClientWithDirectTransport(
	timeout time.Duration,
	mockBaseURL string,
	skipHosts []string,
	appEnv string,
	directTransport http.RoundTripper,
) (*http.Client, error) {
	return qamock.NewCatalogClient(
		timeout,
		mockBaseURL,
		skipHosts,
		appEnv,
		directTransport,
		CheckRedirectPolicy,
		func(u *url.URL) error {
			return ValidateURL(u.String())
		},
	)
}

// NewCatalogProviderClientOrFailClosed constructs NewCatalogProviderClient and
// returns a fail-closed client (all requests error) rather than falling back to
// an unguarded client if mock configuration is invalid.
func NewCatalogProviderClientOrFailClosed(timeout time.Duration, mockBaseURL string, skipHosts []string, appEnv string) *http.Client {
	client, err := NewCatalogProviderClient(timeout, mockBaseURL, skipHosts, appEnv)
	if err != nil {
		return qamock.NewFailClosedClient(timeout, err)
	}
	return client
}
