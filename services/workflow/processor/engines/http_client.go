package engines

import (
	"net/http"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils/ssrf"
)

// NewCatalogHTTPClient returns the SSRF-guarded HTTP client for catalog/provider
// actions, or the non-production QA mock transport wrapper when configured.
func NewCatalogHTTPClient(timeout time.Duration, config *entities.Config) *http.Client {
	var mockBaseURL, appEnv string
	var skipHosts []string
	if config != nil {
		mockBaseURL = config.QAMockProviderURL
		skipHosts = config.QAMockSkipHosts
		appEnv = config.AppEnv
	}
	return ssrf.NewCatalogProviderClientOrFailClosed(timeout, mockBaseURL, skipHosts, appEnv)
}
