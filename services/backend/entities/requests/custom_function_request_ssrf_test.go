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

// TestFindSitemapURLsRequest_RejectsInternalDomains mirrors the router's validator
// registration and asserts the domain field refuses IP literals and localhost.
func TestFindSitemapURLsRequest_RejectsInternalDomains(t *testing.T) {
	engine, ok := binding.Validator.Engine().(*playgroundValidator.Validate)
	require.True(t, ok)
	require.NoError(t, engine.RegisterValidation("is_valid_url", validation.IsValidURL))

	tests := []struct {
		name      string
		body      string
		wantError bool
	}{
		{name: "metadata IP rejected", body: `{"domain":"http://169.254.169.254"}`, wantError: true},
		{name: "loopback rejected", body: `{"domain":"http://127.0.0.1:8080"}`, wantError: true},
		{name: "localhost rejected", body: `{"domain":"http://localhost:8081"}`, wantError: true},
		{name: "private range rejected", body: `{"domain":"http://10.0.0.1"}`, wantError: true},
		{name: "bare domain accepted", body: `{"domain":"example.com"}`},
		{name: "https domain accepted", body: `{"domain":"https://example.com"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			httpRequest, err := http.NewRequest(http.MethodPost, "/api/v1/custom-functions/find-sitemap-urls", bytes.NewBufferString(tt.body))
			require.NoError(t, err)
			httpRequest.Header.Set("Content-Type", "application/json")

			var request requests.FindSitemapURLsRequest
			err = binding.JSON.Bind(httpRequest, &request)
			if tt.wantError {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}
