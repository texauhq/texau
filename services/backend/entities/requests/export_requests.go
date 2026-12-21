package requests

import "fmt"

// CreateExportRequest represents the request to create a CSV export job
type CreateExportRequest struct {
	TableID     string
	WorkspaceID string
	UserID      string

	// Optional: Specific columns to export (if empty, exports all visible columns)
	ColumnIDs []string `json:"columnIds,omitempty"`

	// Optional: Advanced filter to apply (if empty, exports all rows)
	// Same structure as table filtering: {"operator": "and", "conditions": [...], "groups": [...]}
	Filter map[string]interface{} `json:"filter,omitempty"`

	// DEPRECATED: rowIds field - kept only to detect and reject old API usage
	RowIDs []string `json:"rowIds,omitempty"`
}

// Validate validates the CreateExportRequest
func (r *CreateExportRequest) Validate() error {
	// Reject deprecated rowIds field with clear error message
	if len(r.RowIDs) > 0 {
		return fmt.Errorf("rowIds field is deprecated and no longer supported. Please use filter instead. For exporting specific rows, use a filter with 'is_any_of' operator")
	}

	// columnIds and filter can be used independently or together
	return nil
}
