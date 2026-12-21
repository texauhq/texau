package responses

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type AuditLogResponse struct {
	ID                string      `json:"id"`
	EventType         string      `json:"eventType"`
	AffectedUserID    *string     `json:"affectedUserId,omitempty"`
	AffectedUserEmail *string     `json:"affectedUserEmail,omitempty"`
	InitiatedByUserID *string     `json:"initiatedByUserId,omitempty"`
	OrganizationID    *string     `json:"organizationId,omitempty"`
	WorkspaceID       *string     `json:"workspaceId,omitempty"`
	Message           *string     `json:"message,omitempty"`
	Details           interface{} `json:"details,omitempty"`
	Status            string      `json:"status"`
	ErrorMessage      *string     `json:"errorMessage,omitempty"`
	Source            *string     `json:"source,omitempty"`
	SourceIP          *string     `json:"sourceIp,omitempty"`
	CreatedAt         time.Time   `json:"createdAt"`
}

// ToAuditLogResponse maps the DB model to the Response DTO
// ToAuditLogResponse maps the DB model to the Response DTO
func ToAuditLogResponse(log *models.AuditLog) *AuditLogResponse {
	if log == nil {
		return nil
	}

	detailsMap := make(map[string]interface{})

	// Fix: Type assert log.Details to []byte to use len() and Unmarshal
	if detailsBytes, ok := log.Details.([]byte); ok && len(detailsBytes) > 0 {
		err := json.Unmarshal(detailsBytes, &detailsMap)
		if err != nil {
			fmt.Printf("Warning: Failed to unmarshal audit log %s details: %v\n", log.ID, err)
			detailsMap = make(map[string]interface{})
		}
	}

	var sourceStr *string
	if log.Source != nil {
		s := string(*log.Source)
		sourceStr = &s
	}

	return &AuditLogResponse{
		ID:                log.ID,
		EventType:         log.EventType,
		AffectedUserID:    log.AffectedUserID,
		AffectedUserEmail: log.AffectedUserEmail,
		InitiatedByUserID: log.InitiatedByUserID,
		OrganizationID:    log.OrganizationID,
		WorkspaceID:       log.WorkspaceID,
		Message:           log.Message,
		Details:           detailsMap, // Now correctly returns actual JSON
		Status:            log.Status,
		ErrorMessage:      log.ErrorMessage,
		Source:            sourceStr,
		SourceIP:          log.SourceIP,
		CreatedAt:         log.CreatedAt,
	}
}

type PaginationInfo struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

// PaginatedResponse is the standard envelope for list endpoints
type PaginatedResponse struct {
	Data       interface{}    `json:"data"`
	Pagination PaginationInfo `json:"pagination"`
	Message    string         `json:"message"`
}
