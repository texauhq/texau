package responses

import (
	"encoding/json"
	"time"
)

// NotificationResponse is a single in-app notification derived from an AuditLog row.
// ReadAt is nil when the notification is unread.
type NotificationResponse struct {
	ID        string          `json:"id"`
	EventType string          `json:"eventType"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Category  string          `json:"category"`
	Details   json.RawMessage `json:"details,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
	ReadAt    *time.Time      `json:"readAt,omitempty"`
}

// NotificationListResponse wraps a paginated slice of notifications.
type NotificationListResponse struct {
	Notifications []NotificationResponse `json:"notifications"`
	Total         int                    `json:"total"`
	Page          int                    `json:"page"`
	Limit         int                    `json:"limit"`
	HasMore       bool                   `json:"hasMore"`
}

// UnreadCountResponse holds the unread notification badge count.
type UnreadCountResponse struct {
	Count int `json:"count"`
}
