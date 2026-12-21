package requests

import "strings"

// TableURI represents the URL parameters for table routes
type TableURI struct {
	TableID string `uri:"tableId" binding:"required,uuid"`
}

// RowHistoryURI represents the URL parameters for the row history route
type RowHistoryURI struct {
	TableID string `uri:"tableId" binding:"required,uuid"`
	RowID   string `uri:"rowId" binding:"required,uuid"`
}

// RowHistoryQuery represents the query parameters for the row history route
type RowHistoryQuery struct {
	Page  int `form:"page" binding:"omitempty,min=1,max=10000"`
	Limit int `form:"limit" binding:"omitempty,min=1"`
}

// TableColumnURI represents the URL parameters for table column routes
type TableColumnURI struct {
	TableID  string `uri:"tableId" binding:"required,uuid"`
	ColumnID string `uri:"columnId" binding:"required,uuid"`
}

// CreateTableRequest represents the request to create a new table
type CreateTableRequest struct {
	WorkspaceID     string                 `json:"workspaceId" binding:"required,uuid"`
	WorkbookID      *string                `json:"workbookId" binding:"required,uuid"`
	Name            string                 `json:"name" binding:"required"`
	Description     *string                `json:"description,omitempty"`
	TemplateID      *string                `json:"templateId,omitempty" binding:"omitempty,uuid"`
	DefaultRowLimit *int                   `json:"defaultRowLimit,omitempty"`
	MaxRowLimit     *int                   `json:"maxRowLimit,omitempty"`
	Settings        map[string]interface{} `json:"settings,omitempty"`
	IsActive        *bool                  `json:"isActive,omitempty"`
	// CreateDefaults controls whether a default column and row are created
	// alongside the table. Defaults to true when omitted to preserve existing behavior.
	CreateDefaults *bool `json:"createDefaults,omitempty"`
}

// UpdateTableRequest represents the request to update a table
type UpdateTableRequest struct {
	WorkspaceID     *string                `json:"workspaceId,omitempty" binding:"omitempty,uuid"`
	Name            *string                `json:"name,omitempty"`
	Description     *string                `json:"description,omitempty"`
	TemplateID      *string                `json:"templateId,omitempty" binding:"omitempty,uuid"`
	DefaultRowLimit *int                   `json:"defaultRowLimit,omitempty"`
	MaxRowLimit     *int                   `json:"maxRowLimit,omitempty"`
	Settings        map[string]interface{} `json:"settings,omitempty"`
	IsActive        *bool                  `json:"isActive,omitempty"`
}

// CreateTableRowRequest represents the request to add rows to a table
type CreateTableRowRequest struct {
	Count       int    `json:"count" binding:"required,min=1,max=1000"`
	SourceRowID string `json:"sourceRowId,omitempty" binding:"omitempty,uuid"`
}

// UpdateCellRequest represents the request to update a cell value
type UpdateCellRequest struct {
	RowID            string      `json:"rowId" binding:"required,uuid"`
	ColumnID         string      `json:"columnId" binding:"required,uuid"`
	Value            interface{} `json:"value"`
	IsManualOverride *bool       `json:"isManualOverride,omitempty"`
	OverrideOnly     bool        `json:"overrideOnly,omitempty"`
}

// SetCellLockRequest represents the request to toggle isManualOverride on a cell without changing its value or status.
type SetCellLockRequest struct {
	RowID            string `json:"rowId" binding:"required,uuid"`
	ColumnID         string `json:"columnId" binding:"required,uuid"`
	IsManualOverride bool   `json:"isManualOverride"`
}

// UpdateCellQueryRequest represents query parameters for updating a cell
type UpdateCellQueryRequest struct {
	OnlyUpdatedCell bool `form:"onlyUpdatedCell"`
}

// BulkUpdateCellsRequest represents the request to update many table cells in one call
type BulkUpdateCellsRequest struct {
	ClientRequestID string         `json:"clientRequestId" binding:"required,uuid"`
	Source          string         `json:"source" binding:"required,oneof=paste fill clear manual"`
	Atomic          bool           `json:"atomic"`
	Edits           []BulkCellEdit `json:"edits" binding:"required,min=1,max=5000,dive"`
}

// BulkCellEdit represents a single cell edit within a bulk update request
type BulkCellEdit struct {
	RowID    string      `json:"rowId" binding:"required,uuid"`
	ColumnID string      `json:"columnId" binding:"required,uuid"`
	Value    interface{} `json:"value"` // null = clear cell
}

// GetStatusRequest represents query parameters for getting status
type GetStatusRequest struct {
	TargetType string `form:"targetType" binding:"required,oneof=cell row column jobColumn"`
	RowIDs     string `form:"rowIds"`
	CellID     string `form:"cellId"`
	ColumnID   string `form:"columnId"`
	JobID      string `form:"jobId"`
}

// Validate validates the GetStatusRequest based on targetType
func (r *GetStatusRequest) Validate() map[string]string {
	errors := make(map[string]string)

	switch r.TargetType {
	case "row":
		if r.RowIDs == "" {
			errors["rowIds"] = "rowIds is required when targetType is 'row'"
		}
	case "cell":
		if r.CellID == "" {
			errors["cellId"] = "cellId is required when targetType is 'cell'"
		}
	case "column":
		if r.ColumnID == "" {
			errors["columnId"] = "columnId is required when targetType is 'column'"
		}
	case "jobColumn":
		if r.JobID == "" {
			errors["jobId"] = "jobId is required when targetType is 'jobColumn'"
		}
		if r.ColumnID == "" {
			errors["columnId"] = "columnId is required when targetType is 'jobColumn'"
		}
	}

	return errors
}

// ParseRowIDs parses and returns the comma-separated row IDs as a slice
func (r *GetStatusRequest) ParseRowIDs() []string {
	if r.RowIDs == "" {
		return nil
	}
	rowIDs := strings.Split(r.RowIDs, ",")
	for i := range rowIDs {
		rowIDs[i] = strings.TrimSpace(rowIDs[i])
	}
	return rowIDs
}
