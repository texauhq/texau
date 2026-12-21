package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestProbeAPIKey_DoubleBraceAndAutoInject(t *testing.T) {
	t.Run("probeAPIKey supports double-brace {{api_key}} in headers and URL", func(t *testing.T) {
		var gotHeader, gotQuery string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHeader = r.Header.Get("Authorization")
			gotQuery = r.URL.Query().Get("token")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(srv.Close)

		svc := &service{
			integrationHTTPClient: srv.Client(),
			logger:                clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}

		pkg := &models.ActionPackage{
			PackageKey: "double-brace-pkg",
			TestConfig: json.RawMessage(`{
				"endpoint": "` + srv.URL + `/v1/me?token={{api_key}}",
				"method": "GET",
				"headers": {"Authorization": "Bearer {{api_key}}"}
			}`),
			AuthConfig: json.RawMessage(`{"type": "bearer_token"}`),
		}

		_, err := svc.probeAPIKey(context.Background(), pkg, map[string]string{"api_key": "sk-double-123"})
		require.NoError(t, err)
		assert.Equal(t, "Bearer sk-double-123", gotHeader)
		assert.Equal(t, "sk-double-123", gotQuery)
	})

	t.Run("probeAPIKey continues to support legacy single-brace {api_key}", func(t *testing.T) {
		var gotHeader string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHeader = r.Header.Get("X-API-Key")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(srv.Close)

		svc := &service{
			integrationHTTPClient: srv.Client(),
			logger:                clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}

		pkg := &models.ActionPackage{
			PackageKey: "single-brace-pkg",
			TestConfig: json.RawMessage(`{
				"endpoint": "` + srv.URL + `/v1/me",
				"method": "GET",
				"headers": {"X-API-Key": "{api_key}"}
			}`),
			AuthConfig: json.RawMessage(`{"type": "api_key", "fields": [{"name": "X-API-Key", "placement": "header"}]}`),
		}

		_, err := svc.probeAPIKey(context.Background(), pkg, map[string]string{"api_key": "sk-single-456"})
		require.NoError(t, err)
		assert.Equal(t, "sk-single-456", gotHeader)
	})

	t.Run("probeAPIKey auto-injects from pkg.AuthConfig when no placeholder is present", func(t *testing.T) {
		var gotCustomHeader, gotQueryKey string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotCustomHeader = r.Header.Get("X-Provider-Secret")
			gotQueryKey = r.URL.Query().Get("key")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(srv.Close)

		svc := &service{
			integrationHTTPClient: srv.Client(),
			logger:                clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}

		// Header placement auto-inject
		pkgHeader := &models.ActionPackage{
			PackageKey: "auto-header-pkg",
			TestConfig: json.RawMessage(`{"endpoint": "` + srv.URL + `/v1/me", "method": "GET"}`),
			AuthConfig: json.RawMessage(`{"type": "api_key", "fields": [{"name": "X-Provider-Secret", "placement": "header"}]}`),
		}
		_, err := svc.probeAPIKey(context.Background(), pkgHeader, map[string]string{"api_key": "auto-hdr-789"})
		require.NoError(t, err)
		assert.Equal(t, "auto-hdr-789", gotCustomHeader)

		// Query placement auto-inject
		gotCustomHeader = ""
		gotQueryKey = ""
		pkgQuery := &models.ActionPackage{
			PackageKey: "auto-query-pkg",
			TestConfig: json.RawMessage(`{"endpoint": "` + srv.URL + `/v1/me", "method": "GET"}`),
			AuthConfig: json.RawMessage(`{"type": "api_key", "fields": [{"name": "key", "placement": "query"}]}`),
		}
		_, err = svc.probeAPIKey(context.Background(), pkgQuery, map[string]string{"api_key": "auto-qry-321"})
		require.NoError(t, err)
		assert.Equal(t, "auto-qry-321", gotQueryKey)
	})

	t.Run("testIntegrationEndpointWithConfig supports {{api_key}} double-brace", func(t *testing.T) {
		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		svc := &service{
			integrationHTTPClient: srv.Client(),
			logger:                clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}

		err := svc.testIntegrationEndpointWithConfig(
			context.Background(),
			srv.URL+"/v1/check",
			map[string]interface{}{
				"method":  "GET",
				"headers": map[string]interface{}{"Authorization": "Bearer {{api_key}}"},
			},
			&clients.CrmCredentials{APIKey: "double-brace-secret"},
		)
		require.NoError(t, err)
		assert.Equal(t, "Bearer double-brace-secret", gotAuth)
	})
}
