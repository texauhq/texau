package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type bundleServiceStub struct {
	services.Service
	exportFn func(ctx context.Context, params services.BundleExportParams) (*bundlevalidator.IntegrationBundle, error)
	importFn func(ctx context.Context, bundle *bundlevalidator.IntegrationBundle, opts services.BundleImportOptions) (*services.BundleImportResult, error)
}

func (s *bundleServiceStub) ExportBundle(ctx context.Context, params services.BundleExportParams) (*bundlevalidator.IntegrationBundle, error) {
	return s.exportFn(ctx, params)
}

func (s *bundleServiceStub) ImportBundle(ctx context.Context, bundle *bundlevalidator.IntegrationBundle, opts services.BundleImportOptions) (*services.BundleImportResult, error) {
	return s.importFn(ctx, bundle, opts)
}

func newBundleHandlerTestEngine(svc services.Service) *gin.Engine {
	gin.SetMode(gin.TestMode)
	base := logrus.New()
	base.SetOutput(io.Discard)
	h := &handler{
		service: svc,
		logger:  &clients.Logger{Logger: base},
	}
	r := gin.New()
	r.GET("/api/v1/admin/bundles/export", h.ExportBundle)
	r.POST("/api/v1/admin/bundles/import", h.ImportBundle)
	return r
}

func TestBundleHandler_Export(t *testing.T) {
	t.Run("400_on_empty_filter", func(t *testing.T) {
		r := newBundleHandlerTestEngine(&bundleServiceStub{
			exportFn: func(context.Context, services.BundleExportParams) (*bundlevalidator.IntegrationBundle, error) {
				return nil, services.ErrBundleExportEmptyFilter
			},
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/bundles/export", nil)
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("404_on_not_found", func(t *testing.T) {
		r := newBundleHandlerTestEngine(&bundleServiceStub{
			exportFn: func(context.Context, services.BundleExportParams) (*bundlevalidator.IntegrationBundle, error) {
				return nil, services.ErrBundleExportNotFound
			},
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/bundles/export?packageKey=missing", nil)
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("200_returns_bundle_json", func(t *testing.T) {
		r := newBundleHandlerTestEngine(&bundleServiceStub{
			exportFn: func(_ context.Context, p services.BundleExportParams) (*bundlevalidator.IntegrationBundle, error) {
				assert.Equal(t, "acme-crm", p.PackageKey)
				return &bundlevalidator.IntegrationBundle{
					Format:  bundlevalidator.BundleFormat,
					Version: bundlevalidator.BundleVersion,
				}, nil
			},
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/bundles/export?packageKey=acme-crm", nil)
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		var got bundlevalidator.IntegrationBundle
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, bundlevalidator.BundleFormat, got.Format)
	})
}

func TestBundleHandler_Import(t *testing.T) {
	t.Run("413_when_payload_exceeds_5mb", func(t *testing.T) {
		r := newBundleHandlerTestEngine(&bundleServiceStub{
			importFn: func(context.Context, *bundlevalidator.IntegrationBundle, services.BundleImportOptions) (*services.BundleImportResult, error) {
				t.Fatal("service should not be called when payload exceeds 5MB")
				return nil, nil
			},
		})
		oversized := bytes.Repeat([]byte("a"), bundlevalidator.MaxBundleSizeBytes+1024)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/bundles/import?dryRun=true", bytes.NewReader(oversized))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	})

	t.Run("422_when_invalid_and_not_dry_run", func(t *testing.T) {
		r := newBundleHandlerTestEngine(&bundleServiceStub{
			importFn: func(_ context.Context, _ *bundlevalidator.IntegrationBundle, opts services.BundleImportOptions) (*services.BundleImportResult, error) {
				assert.False(t, opts.DryRun)
				return &services.BundleImportResult{
					Valid:  false,
					DryRun: false,
					Items: []services.BundleImportItem{
						{Kind: "action", Key: "bad", Action: services.BundleImportActionInvalid},
					},
				}, nil
			},
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/bundles/import?dryRun=false", strings.NewReader(`{"format":"texau.integration-bundle","version":1}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("200_on_dry_run_even_when_invalid", func(t *testing.T) {
		r := newBundleHandlerTestEngine(&bundleServiceStub{
			importFn: func(_ context.Context, _ *bundlevalidator.IntegrationBundle, opts services.BundleImportOptions) (*services.BundleImportResult, error) {
				assert.True(t, opts.DryRun)
				assert.True(t, opts.Overwrite)
				assert.True(t, opts.AllowSystemOverwrite)
				return &services.BundleImportResult{
					Valid:         false,
					DryRun:        true,
					OutboundHosts: []string{"api.acme.example"},
					Items:         []services.BundleImportItem{},
				}, nil
			},
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/bundles/import?dryRun=true&overwrite=true&allowSystemOverwrite=true", strings.NewReader(`{"format":"texau.integration-bundle","version":1}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}
