package requests_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin/binding"
	playgroundValidator "github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/validation"
)

// TestCreateWebhookRequest_RejectsInternalURLs mirrors the router's validator
// registration and asserts the outgoing webhook URL refuses internal targets.
func TestCreateWebhookRequest_RejectsInternalURLs(t *testing.T) {
	engine, ok := binding.Validator.Engine().(*playgroundValidator.Validate)
	require.True(t, ok)
	require.NoError(t, engine.RegisterValidation("is_valid_url", validation.IsValidURL))

	const tableInstanceID = "0f5f5f5f-5f5f-4f5f-8f5f-5f5f5f5f5f5f"

	tests := []struct {
		name      string
		url       string
		wantError bool
	}{
		{name: "metadata IP rejected", url: "http://169.254.169.254/", wantError: true},
		{name: "loopback rejected", url: "http://127.0.0.1:8080/x", wantError: true},
		{name: "localhost rejected", url: "http://localhost/x", wantError: true},
		{name: "file scheme rejected", url: "file:///etc/passwd", wantError: true},
		{name: "embedded credentials rejected", url: "http://user:pass@evil.com/", wantError: true},
		{name: "public https accepted", url: "https://hooks.example.com/abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"tableInstanceId":"` + tableInstanceID + `","type":"OUTGOING","method":"POST","url":"` + tt.url + `"}`
			httpRequest, err := http.NewRequest(http.MethodPost, "/api/v1/webhooks/ws", bytes.NewBufferString(body))
			require.NoError(t, err)
			httpRequest.Header.Set("Content-Type", "application/json")

			var request requests.CreateWebhookRequest
			err = binding.JSON.Bind(httpRequest, &request)
			if tt.wantError {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

// TestUpdateWebhookRequest_RejectsInternalURLs covers the update write path.
func TestUpdateWebhookRequest_RejectsInternalURLs(t *testing.T) {
	engine, ok := binding.Validator.Engine().(*playgroundValidator.Validate)
	require.True(t, ok)
	require.NoError(t, engine.RegisterValidation("is_valid_url", validation.IsValidURL))

	tests := []struct {
		name      string
		body      string
		wantError bool
	}{
		{name: "metadata IP rejected", body: `{"url":"http://169.254.169.254/"}`, wantError: true},
		{name: "loopback rejected", body: `{"url":"http://127.0.0.1:8080/x"}`, wantError: true},
		{name: "unknown method rejected", body: `{"url":"https://hooks.example.com/abc","method":"TRACE"}`, wantError: true},
		{name: "public https accepted", body: `{"url":"https://hooks.example.com/abc","method":"POST"}`},
		{name: "empty body accepted", body: `{}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			httpRequest, err := http.NewRequest(http.MethodPut, "/api/v1/webhooks/ws/id", bytes.NewBufferString(tt.body))
			require.NoError(t, err)
			httpRequest.Header.Set("Content-Type", "application/json")

			var request requests.UpdateWebhookRequest
			err = binding.JSON.Bind(httpRequest, &request)
			if tt.wantError {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}
