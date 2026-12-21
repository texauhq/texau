package notifsse

import (
	"encoding/json"
	"time"
)

// Event is the wire format for an in-app notification broadcast over SSE.
type Event struct {
	AuditLogID string                 `json:"auditLogId"`
	EventType  string                 `json:"eventType"`
	Title      string                 `json:"title"`
	Body       string                 `json:"body"`
	Category   string                 `json:"category"`
	Details    map[string]interface{} `json:"details,omitempty"`
	CreatedAt  time.Time              `json:"createdAt"`
}

// ToSSEFormat formats the event using the named "notification" SSE event so that
// the browser can subscribe via EventSource.addEventListener("notification", ...).
func (e *Event) ToSSEFormat() []byte {
	return FormatSSE("notification", e)
}

// UnreadCountEvent is pushed whenever a user's unread count changes.
type UnreadCountEvent struct {
	Count int `json:"count"`
}

func (e *UnreadCountEvent) ToSSEFormat() []byte {
	return FormatSSE("unread_count", e)
}

// KeepAliveFormat mirrors sse.KeepAliveFormat so the notification stream uses the
// same no-op heartbeat payload as the table stream.
func KeepAliveFormat() []byte {
	return FormatSSE("keep-alive", map[string]string{})
}

// FormatSSE serialises an event+payload pair to the "event: X\ndata: Y\n\n" format.
func FormatSSE(event string, data interface{}) []byte {
	const (
		prefix        = "event: "
		dataPrefix    = "data: "
		newline       = "\n"
		doubleNewline = "\n\n"
	)

	var msg string
	if event != "" {
		msg += prefix + event + newline
	}

	jsonData, err := json.Marshal(data)
	if err != nil {
		jsonData = []byte("{}")
	}
	msg += dataPrefix + string(jsonData) + doubleNewline

	return []byte(msg)
}
