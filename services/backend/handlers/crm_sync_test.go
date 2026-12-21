package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type crmSyncHandlerServiceMock struct {
	services.Service
	runErr      error
	capturedURI string
	webhookRes  *services.HubSpotWebhookProcessResult
	webhookErr  error
}

func (m *crmSyncHandlerServiceMock) RunTableCRMSync(_ context.Context, _, _ string) (*services.CRMSyncRunResult, error) {
	if m.runErr != nil {
		return nil, m.runErr
	}
	return &services.CRMSyncRunResult{}, nil
}

func (m *crmSyncHandlerServiceMock) ProcessHubSpotWebhook(_ context.Context, _, uri string, _ []byte, _, _ string) (*services.HubSpotWebhookProcessResult, error) {
	m.capturedURI = uri
	if m.webhookErr != nil {
		return nil, m.webhookErr
	}
	if m.webhookRes != nil {
		return m.webhookRes, nil
	}
	return &services.HubSpotWebhookProcessResult{}, nil
}

func TestRunTableCRMSync_RunInProgressReturns409(t *testing.T) {
	gin.SetMode(gin.TestMode)
	wsID := "019aa605-0000-7000-8000-0000000000f1"
	tblID := "019aa605-0000-7000-8000-000000000001"

	svc := &crmSyncHandlerServiceMock{
		runErr: fmt.Errorf("%w: sync config cfg-1 is already running", services.ErrCRMSyncRunInProgress),
	}
	h := newSecretTestHandler(&entities.Config{}, svc, nil)

	router := gin.New()
	router.POST("/api/v1/workspaces/:workspaceId/tables/:tableId/sync/run", h.RunTableCRMSync)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+wsID+"/tables/"+tblID+"/sync/run", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestHubSpotWebhook_UsesConfiguredBackendURLNotForwardedHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &crmSyncHandlerServiceMock{
		webhookRes: &services.HubSpotWebhookProcessResult{Processed: 1},
	}
	h := newSecretTestHandler(&entities.Config{BackendURL: "https://api.example.com"}, svc, nil)

	router := gin.New()
	router.POST("/webhooks/hubspot", h.HubSpotWebhook)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/hubspot?foo=bar", strings.NewReader(`[]`))
	req.Host = "internal:8080"
	req.Header.Set("X-Forwarded-Proto", " https , http ")
	req.Header.Set("X-Forwarded-Host", " evil.test , internal.proxy ")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "https://api.example.com/webhooks/hubspot?foo=bar", svc.capturedURI)
}
