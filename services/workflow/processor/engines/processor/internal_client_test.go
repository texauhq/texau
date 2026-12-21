package processor

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestClientForActionRequest_UsesInternalClientOnlyForAuthenticatedCustomFunctions(t *testing.T) {
	cfg := &entities.Config{
		LogLevel:           "error",
		GRPCSharedSecret:   "internal-secret-123",
		BackendGRPCAddress: "backend:5050",
	}
	logger := clients.NewLogger(cfg)
	eng := NewEngine(nil, nil, nil, nil, logger, cfg, nil, nil, nil, nil)

	t.Run("custom_function_with_internal_secret_uses_internal_client", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, "http://backend:8080/api/v1/custom-functions/clean-domain", nil)
		require.NoError(t, err)
		req.Header.Set(utils.InternalSecretHeader, "internal-secret-123")

		got := eng.clientForActionRequest(req)
		assert.Same(t, eng.internalHTTPClient, got)
		assert.NotSame(t, eng.httpClient, got)
	})

	t.Run("third_party_action_without_internal_secret_uses_ssrf_guarded_client", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, "https://api.apollo.io/v1/people/match", nil)
		require.NoError(t, err)

		got := eng.clientForActionRequest(req)
		assert.Same(t, eng.httpClient, got)
	})
}
