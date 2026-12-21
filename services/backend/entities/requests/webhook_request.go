package requests

import (
	"errors"
	"net/http"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// WebhookURI represents the URL parameters for webhook routes
type WebhookURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	WebhookID   string `uri:"webhookId" binding:"required,uuid"`
}

// WebhookEventURI represents the URL parameters for webhook event routes
type WebhookEventURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	WebhookID   string `uri:"webhookId" binding:"required,uuid"`
	EventID     string `uri:"eventId" binding:"required,uuid"`
}

// ListWebhooksQuery represents the query parameters for listing webhooks
type ListWebhooksQuery struct {
	PaginationQuery
	TableInstanceID string                  `form:"tableInstanceId" binding:"omitempty,uuid"`
	Type            models.WebhookDirection `form:"type" binding:"omitempty,oneof=INCOMING OUTGOING"`
}

// CreateWebhookRequest represents the request body for creating a webhook
type CreateWebhookRequest struct {
	TableInstanceID string                  `json:"tableInstanceId" binding:"required,uuid"`
	Type            models.WebhookDirection `json:"type" binding:"required,oneof=INCOMING OUTGOING"`
	URL             *string                 `json:"url,omitempty" binding:"omitempty,is_valid_url,max=2048"`
	Method          *models.HTTPMethod      `json:"method,omitempty" binding:"omitempty,oneof=GET POST PUT PATCH DELETE"`
	Auth            interface{}             `json:"auth,omitempty"`
	Event           interface{}             `json:"event,omitempty"`
	BodyMapping     interface{}             `json:"bodyMapping,omitempty"`
	ExamplePayload  interface{}             `json:"examplePayload,omitempty"`
	RunConditions   interface{}             `json:"runConditions,omitempty"`
	IsActive        *bool                   `json:"isActive,omitempty"`
}

// Validate validates the CreateWebhookRequest
func (r *CreateWebhookRequest) Validate() error {
	if r.Type == models.WebhookDirectionOutgoing {
		if r.URL == nil || *r.URL == "" {
			return errors.New("url is required for outgoing webhooks")
		}
		if r.Method == nil || *r.Method == "" {
			return errors.New("method is required for outgoing webhooks")
		}
	}
	return nil
}

// UpdateWebhookRequest represents the request body for updating a webhook
type UpdateWebhookRequest struct {
	Type           models.WebhookDirection `json:"type,omitempty"`
	URL            *string                 `json:"url,omitempty" binding:"omitempty,is_valid_url,max=2048"`
	Method         *models.HTTPMethod      `json:"method,omitempty" binding:"omitempty,oneof=GET POST PUT PATCH DELETE"`
	Auth           interface{}             `json:"auth,omitempty"`
	Event          interface{}             `json:"event,omitempty"`
	BodyMapping    interface{}             `json:"bodyMapping,omitempty"`
	ExamplePayload interface{}             `json:"examplePayload,omitempty"`
	RunConditions  interface{}             `json:"runConditions,omitempty"`
	IsActive       *bool                   `json:"isActive,omitempty"`
}

// WebhookEventsQuery represents the query parameters for listing webhook events
type WebhookEventsQuery struct {
	PaginationQuery
	Status models.WebhookEventStatus `form:"status" binding:"omitempty,oneof=PENDING PROCESSING SUCCESS FAILED RETRYING"`
}

// WebhookIngestRequest carries an incoming delivery to the public POST /webhooks/:endpoint_id endpoint
type WebhookIngestRequest struct {
	EndpointID     string      // WebhookConfig ID, as a UUID or "wh_" slug
	Body           []byte      // Raw request body (used for signature verification)
	Signature      string      // Default X-Webhook-Signature (or Authorization) header value
	Headers        http.Header // Full request headers, used when auth["header"] specifies a custom header
	IdempotencyKey string      // Idempotency-Key header; falls back to payload.idempotency_key
}
