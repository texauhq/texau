package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type webhookHandlerServiceMock struct {
	services.Service
	capturedIngest *requests.WebhookIngestRequest
	replayResp     *responses.WebhookEventResponse
	replayErr      error
	replayArgs     [3]string
}

func (m *webhookHandlerServiceMock) IngestWebhook(ctx context.Context, req *requests.WebhookIngestRequest) (*responses.WebhookIngestResponse, error) {
	m.capturedIngest = req
	return &responses.WebhookIngestResponse{Status: responses.WebhookIngestStatusAccepted, EventID: "evt-1"}, nil
}

func (m *webhookHandlerServiceMock) GetWebhookPresets() []services.WebhookPreset {
	return services.GetWebhookPresets()
}

func (m *webhookHandlerServiceMock) ReplayWebhookEvent(ctx context.Context, workspaceID, webhookID, eventID string) (*responses.WebhookEventResponse, error) {
	m.replayArgs = [3]string{workspaceID, webhookID, eventID}
	return m.replayResp, m.replayErr
}

func TestWebhookSignature_HeaderPrecedence(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{"authorization only", map[string]string{"Authorization": "Bearer s3cret"}, "Bearer s3cret"},
		{"signature header wins over authorization", map[string]string{"X-Webhook-Signature": "wrong", "Authorization": "Bearer s3cret"}, "wrong"},
		{"no headers", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/", nil)
			for k, v := range tt.headers {
				c.Request.Header.Set(k, v)
			}
			assert.Equal(t, tt.want, webhookSignature(c))
		})
	}
}

func TestIngestWebhook_PassesCustomHeaders(t *testing.T) {
	svc := &webhookHandlerServiceMock{}
	h := newSecretTestHandler(&entities.Config{WebhookMaxPayloadBytes: 1 << 20}, svc, nil)

	router := gin.New()
	router.POST("/webhooks/:endpoint_id", h.IngestWebhook)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/ep-1", strings.NewReader(`{"ok":true}`))
	req.Header.Set("Typeform-Signature", "sha256=abc123==")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	require.NotNil(t, svc.capturedIngest)
	assert.Equal(t, "sha256=abc123==", svc.capturedIngest.Headers.Get("Typeform-Signature"))
}

func TestListWebhookPresets_Handler(t *testing.T) {
	svc := &webhookHandlerServiceMock{}
	h := newSecretTestHandler(&entities.Config{}, svc, nil)

	router := gin.New()
	router.GET("/api/v1/webhooks/presets", h.ListWebhookPresets)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/webhooks/presets", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var body struct {
		Data []services.WebhookPreset `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Len(t, body.Data, 6)
}

func TestReplayWebhookEvent_Handler(t *testing.T) {
	wsID := "019aa605-0000-7000-8000-0000000000f1"
	whID := "019aa605-0000-7000-8000-0000000000c1"
	evID := "019aa605-0000-7000-8000-0000000000e1"

	svc := &webhookHandlerServiceMock{
		replayResp: &responses.WebhookEventResponse{
			ID:              evID,
			WebhookConfigID: whID,
			Status:          models.WebhookEventStatusSuccess,
		},
	}
	h := newSecretTestHandler(&entities.Config{}, svc, nil)

	router := gin.New()
	router.POST("/api/v1/workspaces/:workspaceId/webhooks/:webhookId/events/:eventId/replay", h.ReplayWebhookEvent)

	t.Run("valid UUIDs replay event", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+wsID+"/webhooks/"+whID+"/events/"+evID+"/replay", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, [3]string{wsID, whID, evID}, svc.replayArgs)

		var body struct {
			Data responses.WebhookEventResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, models.WebhookEventStatusSuccess, body.Data.Status)
		assert.Equal(t, evID, body.Data.ID)
	})

	t.Run("invalid UUID returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+wsID+"/webhooks/"+whID+"/events/not-a-uuid/replay", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}
