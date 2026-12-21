package output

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
		assert.Equal(t, "/slack.com/api/chat.postMessage", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(mockSrv.Close)

	cfg := &entities.Config{
		LogLevel:          "error",
		AppEnv:            "qa",
		QAMockProviderURL: mockSrv.URL,
	}
	eng := NewEngineWithConfig(nil, nil, nil, nil, clients.NewLogger(cfg), cfg)

	req, err := http.NewRequest(http.MethodPost, "https://slack.com/api/chat.postMessage", nil)
	require.NoError(t, err)
	resp, err := eng.httpClient.Do(req)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, `{"ok":true}`, string(body))
	assert.Equal(t, int32(1), hits.Load())

	// Outgoing webhook client must remain strictly SSRF-guarded.
	_, err = eng.webhookClient.Get(mockSrv.URL)
	require.Error(t, err)
	assert.Equal(t, int32(1), hits.Load())
}
