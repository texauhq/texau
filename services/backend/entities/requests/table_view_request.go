package requests

// CreateTableViewRequest saves a named filter+sort configuration on a table.
// A table holds at most three views, shared across the workspace.
type CreateTableViewRequest struct {
	// WorkspaceID is always taken from the X-Workspace-Id request header, not the body.
	WorkspaceID string `json:"-"`

	Name string `json:"name" binding:"required,max=255"`
	// AdvancedFilter is the inner filter object: { operator, conditions[], groups[] }.
	// It is the same schema used by CSV export and scheduled jobs.
	AdvancedFilter map[string]interface{} `json:"advancedFilter" binding:"required"`
	// SortBy is a column ID, matching the sortBy query param on GET /tables/:tableId/data.
	SortBy    *string `json:"sortBy,omitempty" binding:"omitempty,uuid"`
	SortOrder *string `json:"sortOrder,omitempty" binding:"omitempty,oneof=asc desc"`
}

// UpdateTableViewRequest fully replaces a view (PUT semantics). The view's id,
// createdAt and createdByUserId are preserved.
type UpdateTableViewRequest struct {
	// WorkspaceID is always taken from the X-Workspace-Id request header, not the body.
	WorkspaceID string `json:"-"`

	Name           string                 `json:"name" binding:"required,max=255"`
	AdvancedFilter map[string]interface{} `json:"advancedFilter" binding:"required"`
	SortBy         *string                `json:"sortBy,omitempty" binding:"omitempty,uuid"`
	SortOrder      *string                `json:"sortOrder,omitempty" binding:"omitempty,oneof=asc desc"`
}

// TableViewURI binds the :tableId/:viewId path params on view update and delete.
type TableViewURI struct {
	TableID string `uri:"tableId" binding:"required,uuid"`
	ViewID  string `uri:"viewId" binding:"required,uuid"`
}

// CopyColumnsFromTableRequest copies selected columns (and, by default, their data)
// from another table in the same workbook. It powers the guided table setup
// "Get data from existing table" option on POST /tables/copy-columns-from, in two modes
// selected by the optional ?tableId=<uuid> query param:
//
//   - Existing target (?tableId set): copy the columns into that existing table.
//   - New target (?tableId omitted): create a new table (NewTableName required) and copy
//     into it in a single call.
type CopyColumnsFromTableRequest struct {
	// WorkspaceID is always taken from the X-Workspace-Id request header, not the body.
	// It is not part of the JSON payload — the handler populates it after binding.
	WorkspaceID string `json:"-"`

	SourceTableID string `json:"sourceTableId" binding:"required,uuid"`
	// ColumnIDs are the source columns to copy. At least one is required —
	// no columns are pre-selected, so copying is always explicit.
	ColumnIDs []string `json:"columnIds" binding:"required,min=1,dive,uuid"`
	// CopyData controls whether source row data is copied too (default true).
	CopyData *bool `json:"copyData,omitempty"`

	// New-target mode only (ignored when copying into an existing ?tableId):
	// NewTableName is the name of the table to create; required in new-target mode.
	NewTableName *string `json:"newTableName,omitempty" binding:"omitempty,max=255"`
	// WorkbookID is optional; defaults to the source table's workbook. If set, it must
	// match the source table's workbook.
	WorkbookID *string `json:"workbookId,omitempty" binding:"omitempty,uuid"`
	// Description is applied to the newly created table.
	Description *string `json:"description,omitempty"`
}
