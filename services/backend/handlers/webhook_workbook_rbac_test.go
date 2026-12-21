package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	playgroundValidator "github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/validation"
)

type webhookRBACContextMockService struct {
	services.Service
	lastUserID string
	lastRole   string
	lastMethod string
}

func (m *webhookRBACContextMockService) capture(ctx context.Context, method string) {
	m.lastMethod = method
	m.lastUserID, _ = ctx.Value(contextkeys.UserID).(string)
	m.lastRole, _ = ctx.Value(contextkeys.WorkspaceRole).(string)
}

func (m *webhookRBACContextMockService) GetWebhooksByWorkspace(ctx context.Context, _ string, _ *requests.ListWebhooksQuery) (*responses.WebhookListResponse, error) {
	m.capture(ctx, "GetWebhooksByWorkspace")
	return &responses.WebhookListResponse{Data: []responses.WebhookListItemResponse{}}, nil
}

func (m *webhookRBACContextMockService) GetWebhookByID(ctx context.Context, _, webhookID string) (*responses.WebhookResponse, error) {
	m.capture(ctx, "GetWebhookByID")
	return &responses.WebhookResponse{ID: webhookID}, nil
}

func (m *webhookRBACContextMockService) CreateWebhook(ctx context.Context, _, _, _ string, _ *requests.CreateWebhookRequest) (*responses.WebhookResponse, error) {
	m.capture(ctx, "CreateWebhook")
	return &responses.WebhookResponse{ID: "wh-1"}, nil
}

func (m *webhookRBACContextMockService) UpdateWebhook(ctx context.Context, _, webhookID string, _ *requests.UpdateWebhookRequest) (*responses.WebhookResponse, error) {
	m.capture(ctx, "UpdateWebhook")
	return &responses.WebhookResponse{ID: webhookID}, nil
}

func (m *webhookRBACContextMockService) DeleteWebhook(ctx context.Context, _, _ string) error {
	m.capture(ctx, "DeleteWebhook")
	return nil
}

func (m *webhookRBACContextMockService) GetWebhookEvents(ctx context.Context, _, _ string, _ *requests.WebhookEventsQuery) (*responses.WebhookEventListResponse, error) {
	m.capture(ctx, "GetWebhookEvents")
	return &responses.WebhookEventListResponse{Data: []responses.WebhookEventResponse{}}, nil
}

func (m *webhookRBACContextMockService) ReplayWebhookEvent(ctx context.Context, _, _, eventID string) (*responses.WebhookEventResponse, error) {
	m.capture(ctx, "ReplayWebhookEvent")
	return &responses.WebhookEventResponse{ID: eventID, Status: models.WebhookEventStatusSuccess}, nil
}

func (m *webhookRBACContextMockService) CreateWaterfallGroup(ctx context.Context, _, _ string, _ *requests.CreateWaterfallGroupRequest) (*responses.WaterfallGroupResponse, error) {
	m.capture(ctx, "CreateWaterfallGroup")
	return &responses.WaterfallGroupResponse{ID: "wf-1"}, nil
}

func (m *webhookRBACContextMockService) UpdateWaterfallGroup(ctx context.Context, _, _, groupID string, _ *requests.UpdateWaterfallGroupRequest) (*responses.WaterfallGroupResponse, error) {
	m.capture(ctx, "UpdateWaterfallGroup")
	return &responses.WaterfallGroupResponse{ID: groupID}, nil
}

func TestWebhookAndWaterfallHandlers_ThreadCallerContext(t *testing.T) {
	if v, ok := binding.Validator.Engine().(*playgroundValidator.Validate); ok {
		require.NoError(t, v.RegisterValidation("is_valid_url", validation.IsValidURL))
	}
	const (
		wsID   = "019aa605-0000-7000-8000-000000000001"
		whID   = "019aa605-0000-7000-8000-000000000002"
		evID   = "019aa605-0000-7000-8000-000000000003"
		tblID  = "019aa605-0000-7000-8000-000000000004"
		grpID  = "019aa605-0000-7000-8000-000000000005"
		actID  = "019aa605-0000-7000-8000-000000000006"
		userID = "user-caller-1"
		role   = "EDITOR"
	)

	svc := &webhookRBACContextMockService{}
	h := newSecretTestHandler(&entities.Config{}, svc, nil)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("organization_id", "org-1")
		c.Set("workspace_id", wsID)
		c.Set("membership_role", role)
		c.Next()
	})
	r.GET("/api/v1/workspaces/:workspaceId/webhooks", h.ListWebhooks)
	r.GET("/api/v1/workspaces/:workspaceId/webhooks/:webhookId", h.GetWebhook)
	r.POST("/api/v1/workspaces/:workspaceId/webhooks", h.CreateWebhook)
	r.PUT("/api/v1/workspaces/:workspaceId/webhooks/:webhookId", h.UpdateWebhook)
	r.DELETE("/api/v1/workspaces/:workspaceId/webhooks/:webhookId", h.DeleteWebhook)
	r.GET("/api/v1/workspaces/:workspaceId/webhooks/:webhookId/events", h.GetWebhookEvents)
	r.POST("/api/v1/workspaces/:workspaceId/webhooks/:webhookId/events/:eventId/replay", h.ReplayWebhookEvent)
	r.POST("/api/v1/tables/:tableId/waterfall-groups", h.CreateWaterfallGroup)
	r.PATCH("/api/v1/tables/:tableId/waterfall-groups/:groupId", h.UpdateWaterfallGroup)

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantMethod string
	}{
		{"ListWebhooks", http.MethodGet, "/api/v1/workspaces/" + wsID + "/webhooks", "", http.StatusOK, "GetWebhooksByWorkspace"},
		{"GetWebhook", http.MethodGet, "/api/v1/workspaces/" + wsID + "/webhooks/" + whID, "", http.StatusOK, "GetWebhookByID"},
		{"CreateWebhook", http.MethodPost, "/api/v1/workspaces/" + wsID + "/webhooks", `{"tableInstanceId":"` + tblID + `","type":"INCOMING"}`, http.StatusCreated, "CreateWebhook"},
		{"UpdateWebhook", http.MethodPut, "/api/v1/workspaces/" + wsID + "/webhooks/" + whID, `{"isActive":false}`, http.StatusOK, "UpdateWebhook"},
		{"DeleteWebhook", http.MethodDelete, "/api/v1/workspaces/" + wsID + "/webhooks/" + whID, "", http.StatusOK, "DeleteWebhook"},
		{"GetWebhookEvents", http.MethodGet, "/api/v1/workspaces/" + wsID + "/webhooks/" + whID + "/events", "", http.StatusOK, "GetWebhookEvents"},
		{"ReplayWebhookEvent", http.MethodPost, "/api/v1/workspaces/" + wsID + "/webhooks/" + whID + "/events/" + evID + "/replay", "", http.StatusOK, "ReplayWebhookEvent"},
		{"CreateWaterfallGroup", http.MethodPost, "/api/v1/tables/" + tblID + "/waterfall-groups", `{"name":"wf","waterFallActionSequences":[{"actionId":"` + actID + `","actionOutKey":"email","attributeType":"text","sequenceOrder":1}]}`, http.StatusCreated, "CreateWaterfallGroup"},
		{"UpdateWaterfallGroup", http.MethodPatch, "/api/v1/tables/" + tblID + "/waterfall-groups/" + grpID, `{"name":"wf2"}`, http.StatusOK, "UpdateWaterfallGroup"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc.lastUserID = ""
			svc.lastRole = ""
			svc.lastMethod = ""

			var req *http.Request
			if tc.body != "" {
				req = httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
			} else {
				req = httptest.NewRequest(tc.method, tc.path, nil)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tc.wantMethod, svc.lastMethod)
			assert.Equal(t, userID, svc.lastUserID, "user_id must be threaded into context")
			assert.Equal(t, role, svc.lastRole, "membership_role must be threaded into context")
		})
	}
}
