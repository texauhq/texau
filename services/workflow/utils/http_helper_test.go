package utils

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestBuildHTTPRequest_AttachesInternalSecretOnlyForCustomFunctionsBackend(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	helper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))
	helper.ConfigureInternalBackend("shared-secret-xyz", "backend:5050")

	t.Run("attaches_header_for_custom_functions_package_targeting_configured_backend", func(t *testing.T) {
		req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "http://backend:8080/api/v1/custom-functions/clean-domain",
			Method:    http.MethodPost,
			BodyBytes: []byte(`{"messy_url":"https://example.com"}`),
		})
		require.NoError(t, err)
		assert.Equal(t, "shared-secret-xyz", req.Header.Get(InternalSecretHeader))
	})

	t.Run("never_leaks_secret_to_external_host_even_with_custom_functions_package", func(t *testing.T) {
		req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "https://evil.example/api/v1/custom-functions/clean-domain",
			Method:    http.MethodPost,
			BodyBytes: []byte(`{}`),
		})
		require.NoError(t, err)
		assert.Empty(t, req.Header.Get(InternalSecretHeader))
	})

	t.Run("never_attaches_secret_outside_custom_functions_path", func(t *testing.T) {
		req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "http://backend:8080/api/v1/admin/users",
			Method:    http.MethodGet,
		})
		require.NoError(t, err)
		assert.Empty(t, req.Header.Get(InternalSecretHeader))
	})

	t.Run("never_attaches_secret_for_other_packages", func(t *testing.T) {
		req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: "11111111-1111-4111-8111-111111111111",
			URL:       "http://backend:8080/api/v1/custom-functions/clean-domain",
			Method:    http.MethodPost,
		})
		require.NoError(t, err)
		assert.Empty(t, req.Header.Get(InternalSecretHeader))
	})

	t.Run("rewrites_seeded_backend_host_to_loopback_in_local_dev", func(t *testing.T) {
		devHelper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))
		devHelper.ConfigureInternalBackend("dev-secret", "localhost:5050")
		req, err := devHelper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "http://backend:8080/api/v1/custom-functions/clean-domain",
			Method:    http.MethodPost,
		})
		require.NoError(t, err)
		assert.Equal(t, "http://localhost:8080/api/v1/custom-functions/clean-domain", req.URL.String())
		assert.Equal(t, "dev-secret", req.Header.Get(InternalSecretHeader))
	})

	t.Run("rewrites_seeded_backend_origin_using_loopback_webhook_base_url", func(t *testing.T) {
		devHelper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))
		devHelper.ConfigureInternalBackend("dev-secret", "localhost:5050")
		devHelper.ConfigureInternalBackendOrigin("http://127.0.0.1:18080/webhooks")
		req, err := devHelper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "http://backend:8080/api/v1/custom-functions/clean-domain",
			Method:    http.MethodPost,
		})
		require.NoError(t, err)
		assert.Equal(t, "http://127.0.0.1:18080/api/v1/custom-functions/clean-domain", req.URL.String())
		assert.Equal(t, "dev-secret", req.Header.Get(InternalSecretHeader))
	})

	// docker-compose: the workflow container has WEBHOOK_BASE_URL=http://localhost:8080 (the
	// browser-facing backend URL), but its own loopback is the workflow service, not the backend.
	t.Run("keeps_backend_host_in_compose_despite_loopback_webhook_base_url", func(t *testing.T) {
		composeHelper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))
		composeHelper.ConfigureInternalBackend("compose-secret", "backend:5050")
		composeHelper.ConfigureInternalBackendOrigin("http://localhost:8080")
		req, err := composeHelper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "http://backend:8080/api/v1/custom-functions/remove-extra-whitespace",
			Method:    http.MethodPost,
		})
		require.NoError(t, err)
		assert.Equal(t, "http://backend:8080/api/v1/custom-functions/remove-extra-whitespace", req.URL.String())
		assert.Equal(t, "compose-secret", req.Header.Get(InternalSecretHeader))
	})

	t.Run("ignores_non_loopback_webhook_base_url_for_internal_secret", func(t *testing.T) {
		prodHelper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))
		prodHelper.ConfigureInternalBackend("prod-secret", "backend:5050")
		prodHelper.ConfigureInternalBackendOrigin("https://api.texau.com")

		reqInternal, err := prodHelper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "http://backend:8080/api/v1/custom-functions/clean-domain",
			Method:    http.MethodPost,
		})
		require.NoError(t, err)
		assert.Equal(t, "http://backend:8080/api/v1/custom-functions/clean-domain", reqInternal.URL.String())
		assert.Equal(t, "prod-secret", reqInternal.Header.Get(InternalSecretHeader))

		reqExternal, err := prodHelper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			PackageID: CustomFunctionsPackageID,
			URL:       "https://api.texau.com/api/v1/custom-functions/clean-domain",
			Method:    http.MethodPost,
		})
		require.NoError(t, err)
		assert.Empty(t, reqExternal.Header.Get(InternalSecretHeader))
	})
}

func TestBuildHTTPRequest_RuntimeSecurityEnforcement(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	helper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))

	t.Run("rejects_crlf_and_null_in_header_values", func(t *testing.T) {
		_, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			URL:     "https://api.example.com/v1/items",
			Method:  http.MethodGet,
			Headers: map[string]string{"X-Custom": "ok\r\nX-Injected: evil"},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "control characters")

		_, err = helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			URL:     "https://api.example.com/v1/items",
			Method:  http.MethodGet,
			Headers: map[string]string{"X-Null": "val\x00bad"},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "control characters")
	})

	t.Run("enforces_allowed_hosts_when_defined", func(t *testing.T) {
		req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			URL:          "https://api.example.com/v1/items",
			Method:       http.MethodGet,
			AllowedHosts: []string{"api.example.com", "*.acme.dev"},
		})
		require.NoError(t, err)
		assert.Equal(t, "api.example.com", req.URL.Hostname())

		reqWild, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			URL:          "https://sub.acme.dev/v1/items",
			Method:       http.MethodGet,
			AllowedHosts: []string{"api.example.com", "*.acme.dev"},
		})
		require.NoError(t, err)
		assert.Equal(t, "sub.acme.dev", reqWild.URL.Hostname())

		_, err = helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			URL:          "https://evil.example.net/steal",
			Method:       http.MethodGet,
			AllowedHosts: []string{"api.example.com", "*.acme.dev"},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "allowedHosts")
	})

	t.Run("allows_legacy_packages_without_allowed_hosts", func(t *testing.T) {
		req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			URL:    "https://legacy.example.com/v1/items",
			Method: http.MethodGet,
		})
		require.NoError(t, err)
		assert.Equal(t, "legacy.example.com", req.URL.Hostname())
	})

	t.Run("extracts_allowed_hosts_from_package_test_config_json", func(t *testing.T) {
		hosts := ExtractPackageAllowedHosts(`{"allowedHosts":["api.example.com","*.sub.example.com"]}`, `{}`)
		assert.Equal(t, []string{"api.example.com", "*.sub.example.com"}, hosts)
	})
}

func TestBuildHTTPRequest_RecognizesGRPCSBackendHost(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	helper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))
	helper.ConfigureInternalBackend("shared-secret-test", "grpcs://internal-backend:5050")
	req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
		PackageID: CustomFunctionsPackageID,
		URL:       "http://internal-backend:8080/api/v1/custom-functions/clean-domain",
		Method:    http.MethodPost,
	})
	require.NoError(t, err)
	assert.Equal(t, "shared-secret-test", req.Header.Get(InternalSecretHeader))
}

// An empty placeholder body is dropped on GET and HEAD, and kept on every other method.
func TestBuildHTTPRequest_GetAndHeadDropEmptyPlaceholderBody(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	helper := NewHTTPHelper(logger, NewAuthHelper(logger, &http.Client{}))
	build := func(method, body string) *http.Request {
		req, err := helper.BuildHTTPRequest(context.Background(), BuildHTTPRequestOptions{
			URL: "https://api.test/records/1", Method: method, BodyBytes: []byte(body),
		})
		require.NoError(t, err)
		return req
	}
	for _, method := range []string{http.MethodGet, "get", http.MethodHead} {
		for _, body := range []string{"{}", "[]"} {
			assert.Nil(t, build(method, body).Body, "%s %s", method, body)
		}
	}
	assert.EqualValues(t, 7, build(http.MethodGet, `{"a":1}`).ContentLength)
	assert.EqualValues(t, 2, build(http.MethodPost, "{}").ContentLength)
}
