package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestNewChoicesHandler_QAMockProviderTransport(t *testing.T) {
	var hits atomic.Int32
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		assert.Equal(t, "/api.hubapi.com/crm/v3/owners", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	t.Cleanup(mockSrv.Close)

	cfg := &entities.Config{
		LogLevel:          "error",
		AppEnv:            "development",
		QAMockProviderURL: mockSrv.URL,
	}
	h := NewChoicesHandler(clients.NewLogger(cfg), nil, nil, cfg, nil, nil)
	req, err := http.NewRequest(http.MethodGet, "https://api.hubapi.com/crm/v3/owners", nil)
	require.NoError(t, err)
	resp, err := h.clientFor(req).Do(req)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, `{"results":[]}`, string(body))
	assert.Equal(t, int32(1), hits.Load())

	// Fail closed in production even if someone constructs handler directly.
	prodCfg := &entities.Config{
		LogLevel:          "error",
		AppEnv:            "prod",
		QAMockProviderURL: mockSrv.URL,
	}
	prodH := NewChoicesHandler(clients.NewLogger(prodCfg), nil, nil, prodCfg, nil, nil)
	_, err = prodH.clientFor(req).Do(req)
	require.Error(t, err)
	assert.Equal(t, int32(1), hits.Load())
}
