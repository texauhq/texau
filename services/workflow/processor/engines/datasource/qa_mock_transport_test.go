package datasource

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

func TestNewEngineWithConfig_QAMockProviderTransport(t *testing.T) {
	var hits atomic.Int32
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		assert.Equal(t, "/sheets.googleapis.com/v4/spreadsheets/1Mock", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"spreadsheetId":"1Mock"}`))
	}))
	t.Cleanup(mockSrv.Close)

	cfg := &entities.Config{
		LogLevel:          "error",
		AppEnv:            "qa",
		QAMockProviderURL: mockSrv.URL,
	}
	eng := NewEngineWithConfig(nil, nil, nil, nil, clients.NewLogger(cfg), nil, cfg)
	req, err := http.NewRequest(http.MethodGet, "https://sheets.googleapis.com/v4/spreadsheets/1Mock", nil)
	require.NoError(t, err)
	resp, err := eng.httpClient.Do(req)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, `{"spreadsheetId":"1Mock"}`, string(body))
	assert.Equal(t, int32(1), hits.Load())

	prodCfg := &entities.Config{
		LogLevel:          "error",
		AppEnv:            "production",
		QAMockProviderURL: mockSrv.URL,
	}
	prodEng := NewEngineWithConfig(nil, nil, nil, nil, clients.NewLogger(prodCfg), nil, prodCfg)
	_, err = prodEng.httpClient.Do(req)
	require.Error(t, err)
	assert.Equal(t, int32(1), hits.Load())
}
