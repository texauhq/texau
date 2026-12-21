package events

// RabbitMQ routing constants for CSV export
const (
	RoutingCSVExport = "csv.export"
	QueueCSVExport   = "csv.export.queue"
)

// ExportJobEvent represents the event published to RabbitMQ for async export processing
type ExportJobEvent struct {
	ExportJobID string `json:"exportJobId"`
	TableID     string `json:"tableId"`
	WorkspaceID string `json:"workspaceId"`
	UserID      string `json:"userId"`

	// Optional: Specific columns to export (if empty, exports all visible columns)
	ColumnIDs []string `json:"columnIds,omitempty"`

	// Optional: Advanced filter to apply (if empty, exports all rows)
	Filter map[string]interface{} `json:"filter,omitempty"`
}
