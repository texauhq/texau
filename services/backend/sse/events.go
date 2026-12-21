package sse

import (
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

// TableDataEvent represents an event when table data is modified
type TableDataEvent struct {
	EventType string          `json:"eventType"` // "row_added", "row_updated", "row_deleted"
	TableID   string          `json:"tableId"`
	RowIDs    []string        `json:"rowIds"`
	Timestamp time.Time       `json:"timestamp"`
	Rows      json.RawMessage `json:"rows,omitempty"` // rowId → { columnId → cellData } — same format as GET /data
	// Cells is set on "cell_updated" events: each changed cell with its row version and actor.
	Cells []events.CellChange `json:"cells,omitempty"`
}

// SSEEvent represents an SSE message sent to clients
type SSEEvent struct {
	Event string      `json:"event,omitempty"` // event type (e.g., "message", "keep-alive")
	Data  interface{} `json:"data"`            // event data
}

// ExecutionStatusEvent is sent when a job reaches a terminal state (completed/failed/cancelled).
// Uses the SSE named event "execution_status" so the frontend can listen with
// EventSource.addEventListener("execution_status", ...) independently from row data events.
type ExecutionStatusEvent struct {
	TableID      string `json:"tableId"`
	JobID        string `json:"jobId"`
	Status       string `json:"status"`                 // "completed" | "failed" | "cancelled"
	ErrorMessage string `json:"errorMessage,omitempty"` // optional error or reason message for non-success terminal states
}

// ToSSEFormat serialises the event using the named "execution_status" SSE event type.
func (e *ExecutionStatusEvent) ToSSEFormat() []byte {
	return FormatSSE("execution_status", e)
}

// JobProgressEvent is the "job_progress" SSE event: run progress of one column in one job.
// Reason is set only on the last event of a job.
type JobProgressEvent struct {
	JobID    string  `json:"jobId"`
	ColumnID string  `json:"columnId"`
	Kind     string  `json:"kind"` // "lookup" | "ai" | "verify"
	Total    int     `json:"total"`
	Done     int     `json:"done"`
	Found    int     `json:"found"`
	NoMatch  int     `json:"noMatch"`
	Failed   int     `json:"failed"`
	NotRun   int     `json:"notRun"`
	Spent    float64 `json:"spent"`
	Reason   string  `json:"reason,omitempty"` // "finished" | "user_stopped" | "out_of_balance" | "interrupted"
}

// ToSSEFormat serialises the event using the named "job_progress" SSE event type.
func (e *JobProgressEvent) ToSSEFormat() []byte {
	return FormatSSE("job_progress", e)
}

// ToSSEFormat converts the event to SSE format string
func (e *TableDataEvent) ToSSEFormat() []byte {
	return FormatSSE("message", e)
}

// ToSSEFormatWithID converts the event to an SSE frame with an id: header for Last-Event-ID replay.
func (e *TableDataEvent) ToSSEFormatWithID(id string) []byte {
	return FormatSSEWithID(id, "message", e)
}

// KeepAliveFormat returns a keep-alive SSE message
func KeepAliveFormat() []byte {
	return FormatSSE("keep-alive", map[string]string{})
}

// FormatSSE formats an SSE message with event type and data.
// Exported so other packages (e.g. handlers) can use it for streaming responses.
func FormatSSE(event string, data interface{}) []byte {
	return FormatSSEWithID("", event, data)
}

// FormatSSEWithID formats an SSE message with an optional id: line, event type, and JSON data.
func FormatSSEWithID(id, event string, data interface{}) []byte {
	const (
		idPrefix      = "id: "
		prefix        = "event: "
		dataPrefix    = "data: "
		newline       = "\n"
		doubleNewline = "\n\n"
	)

	var msg string
	if id != "" {
		msg += idPrefix + id + newline
	}
	if event != "" {
		msg += prefix + event + newline
	}

	// Convert data to JSON with proper escaping
	jsonData, err := json.Marshal(data)
	if err != nil {
		// Fallback to empty object on error
		jsonData = []byte("{}")
	}
	msg += dataPrefix + string(jsonData) + doubleNewline

	return []byte(msg)
}
