package responses

import (
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// WebhookListItemResponse represents a webhook in a list response
type WebhookListItemResponse struct {
	ID              string                  `json:"id"`
	Slug            string                  `json:"slug"`
	TableInstanceID string                  `json:"tableInstanceId"`
	ColumnID        string                  `json:"columnId"`
	TableName       string                  `json:"tableName"`
	ColumnName      string                  `json:"columnName"`
	Type            models.WebhookDirection `json:"type"`
	URL             string                  `json:"url,omitempty"`
	IsActive        bool                    `json:"isActive"`
	CreatedAt       time.Time               `json:"createdAt"`
	UpdatedAt       time.Time               `json:"updatedAt"`
}

// WebhookResponse represents a single webhook detail response
type WebhookResponse struct {
	ID              string                  `json:"id"`
	Slug            string                  `json:"slug"`
	TableInstanceID string                  `json:"tableInstanceId"`
	ColumnID        string                  `json:"columnId"`
	WorkspaceID     string                  `json:"workspaceId"`
	TableName       string                  `json:"tableName"`
	ColumnName      string                  `json:"columnName"`
	Type            models.WebhookDirection `json:"type"`
	URL             string                  `json:"url,omitempty"`
	Auth            interface{}             `json:"auth,omitempty"`
	Event           interface{}             `json:"event,omitempty"`
	BodyMapping     interface{}             `json:"bodyMapping,omitempty"`
	ExamplePayload  interface{}             `json:"examplePayload,omitempty"`
	RunConditions   interface{}             `json:"runConditions,omitempty"`
	IsActive        bool                    `json:"isActive"`
	CreatedAt       time.Time               `json:"createdAt"`
	UpdatedAt       time.Time               `json:"updatedAt"`
}

// WebhookListResponse represents the response for listing webhooks
type WebhookListResponse struct {
	Data       []WebhookListItemResponse `json:"data"`
	Pagination PaginationResponse        `json:"pagination"`
}

// ToWebhookListItemResponse converts a WebhookConfig model to WebhookListItemResponse
func ToWebhookListItemResponse(webhook *models.WebhookConfig) *WebhookListItemResponse {
	response := &WebhookListItemResponse{
		ID:              webhook.ID,
		Slug:            utils.UUIDToSlug(webhook.ID),
		TableInstanceID: webhook.TableInstanceID,
		ColumnID:        webhook.ColumnID,
		Type:            webhook.Type,
		URL:             webhook.URL,
		IsActive:        webhook.IsActive,
		CreatedAt:       webhook.CreatedAt,
		UpdatedAt:       webhook.UpdatedAt,
	}

	// Add table name if available
	if webhook.TableInstance != nil {
		response.TableName = webhook.TableInstance.Name
	}

	// Add column name if available
	if webhook.Column != nil {
		response.ColumnName = webhook.Column.ColumnName
	}

	return response
}

// ToWebhookResponse converts a WebhookConfig model to WebhookResponse
func ToWebhookResponse(webhook *models.WebhookConfig) *WebhookResponse {
	response := &WebhookResponse{
		ID:              webhook.ID,
		Slug:            utils.UUIDToSlug(webhook.ID),
		TableInstanceID: webhook.TableInstanceID,
		ColumnID:        webhook.ColumnID,
		WorkspaceID:     webhook.WorkspaceID,
		Type:            webhook.Type,
		URL:             webhook.URL,
		Auth:            sanitizeAuth(webhook.Auth),
		Event:           toMapInterface(webhook.Event),
		BodyMapping:     toMapInterface(webhook.BodyMapping),
		ExamplePayload:  toMapInterface(webhook.ExamplePayload),
		RunConditions:   toMapInterface(webhook.RunConditions),
		IsActive:        webhook.IsActive,
		CreatedAt:       webhook.CreatedAt,
		UpdatedAt:       webhook.UpdatedAt,
	}

	// Add table name if available
	if webhook.TableInstance != nil {
		response.TableName = webhook.TableInstance.Name
	}

	// Add column name if available
	if webhook.Column != nil {
		response.ColumnName = webhook.Column.ColumnName
	}

	return response
}

// toMapInterface converts Base64JSONB to map[string]interface{} for JSON serialization
func toMapInterface(j models.Base64JSONB) interface{} {
	if j == nil {
		return nil
	}
	return map[string]interface{}(j)
}

// sanitizeAuth removes sensitive fields from the auth object: ssm_path and the secret itself.
// When a secret is stored, "secretSet": true tells the client one exists without revealing it.
func sanitizeAuth(auth models.Base64JSONB) interface{} {
	if auth == nil {
		return nil
	}

	sanitized := make(map[string]interface{})
	for k, v := range auth {
		if k == "ssm_path" || k == "secret" {
			continue
		}
		sanitized[k] = v
	}
	if secret, _ := auth["secret"].(string); secret != "" {
		sanitized["secretSet"] = true
	}

	return sanitized
}

// WebhookEventResponse represents a single webhook event in the response
type WebhookEventResponse struct {
	ID              string                    `json:"id"`
	WebhookConfigID string                    `json:"webhookConfigId"`
	Payload         interface{}               `json:"payload"`
	Status          models.WebhookEventStatus `json:"status"`
	ErrorMessage    *string                   `json:"errorMessage,omitempty"`
	CreatedAt       time.Time                 `json:"createdAt"`
	UpdatedAt       time.Time                 `json:"updatedAt"`
}

// WebhookEventListResponse represents the response for listing webhook events
type WebhookEventListResponse struct {
	Data       []WebhookEventResponse `json:"data"`
	Pagination PaginationResponse     `json:"pagination"`
}

// ToWebhookEventResponse converts a WebhookEvent model to WebhookEventResponse
func ToWebhookEventResponse(event *models.WebhookEvent) *WebhookEventResponse {
	return &WebhookEventResponse{
		ID:              event.ID,
		WebhookConfigID: event.WebhookConfigID,
		Payload:         event.Payload,
		Status:          event.Status,
		ErrorMessage:    event.ErrorMessage,
		CreatedAt:       event.CreatedAt,
		UpdatedAt:       event.UpdatedAt,
	}
}

// Incoming webhook ingest statuses
const (
	WebhookIngestStatusAccepted  = "accepted"
	WebhookIngestStatusDuplicate = "duplicate"
)

// WebhookIngestResponse is returned by the public POST /webhooks/:endpoint_id endpoint
type WebhookIngestResponse struct {
	Status        string   `json:"status"`
	EventID       string   `json:"event_id,omitempty"`
	EventIDs      []string `json:"event_ids,omitempty"`
	UnpackedCount int      `json:"unpacked_count,omitempty"`
}
