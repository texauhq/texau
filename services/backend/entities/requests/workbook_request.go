package requests

// CreateWorkbookRequest represents the request to create a new workbook
type CreateWorkbookRequest struct {
	WorkspaceID string                 `json:"workspaceId" binding:"required,uuid"`
	Name        string                 `json:"name" binding:"required,max=255"`
	Description *string                `json:"description,omitempty"`
	Settings    map[string]interface{} `json:"settings,omitempty"`
	// TableName names the default table. Empty means "New Table".
	TableName string `json:"tableName,omitempty" binding:"omitempty,max=255"`
	// CreateDefaultTable controls whether a default table is created inside the
	// workbook on creation. Populated from the `createDefaultTable` query param
	// (defaults to true when omitted).
	CreateDefaultTable bool `json:"-"`
	// CreateDefaults controls whether the default table (when created) is seeded
	// with a default column and row. Populated from the `createDefaults` query
	// param (defaults to true when omitted). Ignored when CreateDefaultTable is false.
	CreateDefaults bool `json:"-"`
}

// UpdateWorkbookRequest represents the request to update a workbook
type UpdateWorkbookRequest struct {
	Name        *string                `json:"name,omitempty" binding:"omitempty,max=255"`
	Description *string                `json:"description,omitempty"`
	Settings    map[string]interface{} `json:"settings,omitempty"`
	IsActive    *bool                  `json:"isActive,omitempty"`
}

// AddTablesToWorkbookRequest adds existing tables to a workbook
type AddTablesToWorkbookRequest struct {
	TableIDs []string `json:"tableIds" binding:"required,min=1,dive,uuid"`
}

// BulkDeleteWorkbooksRequest deletes multiple workbooks in one call
type BulkDeleteWorkbooksRequest struct {
	WorkbookIDs []string `json:"workbookIds" binding:"required,min=1,max=100,dive,uuid"`
}

// ReorderWorkbookTablesRequest sets the display order of tables inside a workbook
type ReorderWorkbookTablesRequest struct {
	TableOrders []WorkbookTableOrder `json:"tableOrders" binding:"required,min=1"`
}

// WorkbookTableOrder represents one table's order entry
type WorkbookTableOrder struct {
	TableID string `json:"tableId" binding:"required,uuid"`
	Order   int    `json:"order" binding:"min=0"`
}

// WorkbookListQuery represents query parameters for listing workbooks
type WorkbookListQuery struct {
	PaginationQuery
	SortQuery
	IsFavorite *bool `form:"isFavorite"`
}

// WorkbookURI holds the workbook ID from the URL path
type WorkbookURI struct {
	WorkbookID string `uri:"workbookId" binding:"required,uuid"`
}

// WorkbookTableURI holds both workbook and table IDs from the URL path
type WorkbookTableURI struct {
	WorkbookID string `uri:"workbookId" binding:"required,uuid"`
	TableID    string `uri:"tableId" binding:"required,uuid"`
}
