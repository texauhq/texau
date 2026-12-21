package processor

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor/ai"
)

func TestNewEngine_QAMockProviderSeparationAndFailClosed(t *testing.T) {
	var actionHits atomic.Int32
	var aiHits atomic.Int32

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api.hubapi.com/crm/v3/objects/contacts/1000":
			actionHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"1000"}`))
		case "/openrouter.ai/api/v1/chat/completions":
			aiHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"gen-1","choices":[{"message":{"role":"assistant","content":"mock-ai-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(mockSrv.Close)

	cfg := &entities.Config{
		LogLevel:          "error",
		AppEnv:            "development",
		QAMockProviderURL: mockSrv.URL,
	}
	logger := clients.NewLogger(cfg)
	eng := NewEngine(nil, nil, nil, nil, logger, cfg, nil, nil, nil, nil)

	require.NotNil(t, eng.httpClient)
	require.NotNil(t, eng.httpEndpointClient)
	assert.Equal(t, time.Duration(0), eng.httpClient.Timeout, "processor httpClient must preserve 0 timeout (relying on context deadlines)")
	assert.Equal(t, time.Duration(0), eng.httpEndpointClient.Timeout, "httpEndpointClient must preserve 0 timeout")
	assert.NotSame(t, eng.httpClient, eng.httpEndpointClient, "catalog client and user http_endpoint client must be separate")
	require.NotNil(t, eng.aiHTTPClient)

	// 1. ActionRegistry client routes allowlisted host through mockSrv.
	actionReq, err := http.NewRequest(http.MethodGet, "https://api.hubapi.com/crm/v3/objects/contacts/1000", nil)
	require.NoError(t, err)
	resp, err := eng.clientForActionRequest(actionReq).Do(actionReq)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, `{"id":"1000"}`, string(body))
	assert.Equal(t, int32(1), actionHits.Load())

	// 2. http_endpoint client must NOT bypass SSRF or rewrite hosts to mockSrv.
	privateReq, err := http.NewRequest(http.MethodGet, mockSrv.URL+"/api.hubapi.com/crm/v3/objects/contacts/1000", nil)
	require.NoError(t, err)
	_, err = eng.endpointHTTPClient().Do(privateReq)
	require.Error(t, err)
	assert.Equal(t, int32(1), actionHits.Load(), "http_endpoint must not reach mock server")

	// 3. AI client routes openrouter.ai through mockSrv.
	factory := ai.NewProviderFactoryWithHTTPClient(eng.aiHTTPClient)
	orProvider, err := factory.GetProvider("openrouter")
	require.NoError(t, err)
	aiResp, err := orProvider.Call(context.Background(), &ai.ProviderRequest{
		APIKey:     "mock-or-key",
		ModelKey:   "openai/gpt-4o-mini",
		UserPrompt: "say ok",
	})
	require.NoError(t, err)
	assert.Equal(t, "mock-ai-ok", strings.TrimSpace(aiResp.Content))
	assert.Equal(t, int32(1), aiHits.Load())

	// 4. Production AppEnv fails closed on catalog & AI clients without touching mockSrv.
	prodCfg := &entities.Config{
		LogLevel:          "error",
		AppEnv:            "production",
		QAMockProviderURL: mockSrv.URL,
	}
	prodEng := NewEngine(nil, nil, nil, nil, clients.NewLogger(prodCfg), prodCfg, nil, nil, nil, nil)
	assert.Equal(t, time.Duration(0), prodEng.httpClient.Timeout, "prod processor httpClient must preserve 0 timeout")
	_, err = prodEng.clientForActionRequest(actionReq).Do(actionReq)
	require.Error(t, err)
	assert.Equal(t, int32(1), actionHits.Load())
	if prodEng.aiHTTPClient != nil {
		prodFactory := ai.NewProviderFactoryWithHTTPClient(prodEng.aiHTTPClient)
		prodOR, gErr := prodFactory.GetProvider("openrouter")
		require.NoError(t, gErr)
		_, aiErr := prodOR.Call(context.Background(), &ai.ProviderRequest{APIKey: "k", ModelKey: "openai/gpt-4o-mini", UserPrompt: "x"})
		require.Error(t, aiErr)
	}
	assert.Equal(t, int32(1), aiHits.Load())
}
