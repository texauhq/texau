package events

import "github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"

// CSV Import event constants
const (
	RoutingCSVImport = "csv.import"
	QueueCSVImport   = "csv.import.queue"
)

// CSVImportPayload represents the payload for CSV import events
type CSVImportPayload struct {
	FileID            string                   `json:"fileId"`
	WorkspaceID       string                   `json:"workspaceId"`
	TargetTableID     *string                  `json:"targetTableId,omitempty"`
	TableName         *string                  `json:"tableName,omitempty"`
	ColumnMappings    []requests.ColumnMapping `json:"columnMappings"`
	UserID            string                   `json:"userId"`
	ImportMode        string                   `json:"importMode,omitempty"`
	UpsertKeyColumnID *string                  `json:"upsertKeyColumnId,omitempty"`
}
