package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestProbeAPIKey_QAMockProviderRewriteAndSecurity(t *testing.T) {
	var hits atomic.Int32
	var gotKeyHeader string
	var gotPath string

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotPath = r.URL.Path
		gotKeyHeader = r.Header.Get("x-api-key")
		switch r.URL.Path {
		case "/api.richapi.ai/api/v1/usage/allowance":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"allowance":1000}`))
		case "/openrouter.ai/api/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"gen-1","choices":[{"message":{"role":"assistant","content":"backend-mock-ai"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(mockSrv.Close)

	svc := &service{
		config: &entities.Config{
			LogLevel:          "error",
			AppEnv:            "development",
			QAMockProviderURL: mockSrv.URL,
		},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	pkg := &models.ActionPackage{
		PackageKey: "richapi",
		TestConfig: json.RawMessage(`{
			"endpoint": "https://api.richapi.ai/api/v1/usage/allowance",
			"method": "GET",
			"headers": {"x-api-key": "{api_key}"}
		}`),
		AuthConfig: json.RawMessage(`{"type":"api_key","fields":[{"name":"x-api-key","placement":"header"}]}`),
	}

	body, err := svc.probeAPIKey(context.Background(), pkg, map[string]string{"api_key": "mock-richapi-key"})
	require.NoError(t, err)
	assert.Equal(t, "/api.richapi.ai/api/v1/usage/allowance", gotPath)
	assert.Equal(t, "mock-richapi-key", gotKeyHeader)
	assert.Contains(t, string(body), `"allowance":1000`)
	assert.Equal(t, int32(1), hits.Load())

	// Non-allowlisted private/metadata URLs still fail SSRF even when QA mock is enabled.
	ssrfPkg := &models.ActionPackage{
		PackageKey: "custom-ssrf-check",
		TestConfig: json.RawMessage(`{"endpoint": "http://127.0.0.1:8080/internal", "method": "GET"}`),
	}
	_, err = svc.probeAPIKey(context.Background(), ssrfPkg, map[string]string{"api_key": "k"})
	require.Error(t, err)
	assert.Equal(t, int32(1), hits.Load())

	// Direct mock server URL is ALSO non-allowlisted and blocked by SSRF.
	directMockPkg := &models.ActionPackage{
		PackageKey: "direct-mock-ssrf",
		TestConfig: json.RawMessage(`{"endpoint": "` + mockSrv.URL + `/api.richapi.ai/api/v1/usage/allowance", "method": "GET"}`),
	}
	_, err = svc.probeAPIKey(context.Background(), directMockPkg, map[string]string{"api_key": "k"})
	require.Error(t, err)
	assert.Equal(t, int32(1), hits.Load())

	// Production AppEnv fails closed and never hits mockSrv.
	prodSvc := &service{
		config: &entities.Config{
			LogLevel:          "error",
			AppEnv:            "production",
			QAMockProviderURL: mockSrv.URL,
		},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
	_, err = prodSvc.probeAPIKey(context.Background(), pkg, map[string]string{"api_key": "mock-richapi-key"})
	require.Error(t, err)
	assert.Equal(t, int32(1), hits.Load())

	// Backend AI provider factory routes openrouter.ai to mockSrv cleanly.
	orProvider, err := svc.getAIProvider("openrouter")
	require.NoError(t, err)
	aiResp, err := orProvider.Call(context.Background(), &ai.ProviderRequest{
		APIKey:     "mock-or-key",
		ModelKey:   "openai/gpt-4o-mini",
		UserPrompt: "ping",
	})
	require.NoError(t, err)
	assert.Equal(t, "backend-mock-ai", aiResp.Content)
	assert.Equal(t, int32(2), hits.Load())

	// FormulaService factory also routes openrouter.ai to mockSrv cleanly.
	fs := NewFormulaService(nil, nil, nil, nil, svc.logger, "gpt-4o-mini", nil, svc.config).(*formulaService)
	fsProvider, err := fs.getProviderFactory().GetProvider("openrouter")
	require.NoError(t, err)
	fsResp, err := fsProvider.Call(context.Background(), &ai.ProviderRequest{
		APIKey:     "mock-or-key",
		ModelKey:   "openai/gpt-4o-mini",
		UserPrompt: "formula",
	})
	require.NoError(t, err)
	assert.Equal(t, "backend-mock-ai", fsResp.Content)
	assert.Equal(t, int32(3), hits.Load())

	// testIntegrationEndpointWithAuthConfig also routes allowlisted host through mockSrv.
	err = svc.testIntegrationEndpointWithConfig(
		context.Background(),
		"https://api.richapi.ai/api/v1/usage/allowance",
		map[string]interface{}{
			"method":  "GET",
			"headers": map[string]interface{}{"x-api-key": "{api_key}"},
		},
		&clients.CrmCredentials{APIKey: "mock-richapi-key"},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(4), hits.Load())

	// Host in QA_MOCK_SKIP_HOSTS bypasses mockSrv cleanly (still SSRF-checked on direct path).
	skipSvc := &service{
		config: &entities.Config{
			LogLevel:          "error",
			AppEnv:            "development",
			QAMockProviderURL: mockSrv.URL,
			QAMockSkipHosts:   []string{"api.hubapi.com"},
		},
		logger: svc.logger,
	}
	assert.NotNil(t, skipSvc.getIntegrationHTTPClient())
}
