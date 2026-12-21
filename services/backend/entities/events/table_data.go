package events

import (
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Table data event constants
const (
	ExchangeTableData = "texau.table.data"
	RoutingTableData  = "table.data.updated"
	QueueTableData    = "table.data.updated.queue"
)

// TableDataEventPayload represents the payload for table data update events.
// Published by backend incoming-webhook processing (row_added/row_updated) and by
// the workflow service (job_status_updated, cell_updated) to the texau.table.data fanout exchange.
type TableDataEventPayload struct {
	EventType   string    `json:"eventType"` // "row_added", "row_updated", "row_deleted", "job_status_updated", "cell_updated"
	TableID     string    `json:"tableId"`
	WorkspaceID string    `json:"workspaceId,omitempty"`
	RowIDs      []string  `json:"rowIds"`
	Timestamp   time.Time `json:"timestamp"`

	// Fields populated only for "job_status_updated" events
	JobID        string `json:"jobId,omitempty"`
	Status       string `json:"status,omitempty"`       // "completed" | "failed" | "cancelled"
	ErrorMessage string `json:"errorMessage,omitempty"` // non-empty when Status is "failed"

	// Cell data included in "row_updated" events so the frontend can update
	// the UI without an additional GET /data call.
	// Shape: { "<rowId>": { "<columnId>": { "value": ..., "status": "...", "userErrorMessage": ..., ... } } }
	// Cell objects use the same field names as the GET /tables/:tableId/data response.
	Rows json.RawMessage `json:"rows,omitempty"`

	// Cells lists the cells a "cell_updated" event changed, each with the row version the write
	// produced and who made it. A client keeps the highest rowVersion it has seen per cell.
	Cells []CellChange `json:"cells,omitempty"`
}

// CellChange is one cell written by one actor. Value is the cell value as in the GET /data response
// (JSON null for a cleared cell).
type CellChange struct {
	RowID      string          `json:"rowId"`
	ColumnID   string          `json:"columnId"`
	RowVersion int             `json:"rowVersion"`
	Value      json.RawMessage `json:"value"`
	Actor      models.Actor    `json:"actor"`
}
