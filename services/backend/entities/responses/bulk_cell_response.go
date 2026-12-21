package responses

// BulkUpdateCellsResponse is the response body for PATCH /tables/:tableId/cells/bulk
type BulkUpdateCellsResponse struct {
	Message     string           `json:"message"`
	RequestID   string           `json:"requestId"`
	TableID     string           `json:"tableId"`
	Atomic      bool             `json:"atomic"`
	Summary     BulkCellSummary  `json:"summary"`
	UpdatedRows []BulkUpdatedRow `json:"updatedRows"`
	Errors      []BulkCellError  `json:"errors"`
	// RowVersions maps each written row id to the row version its cells now carry.
	RowVersions map[string]int `json:"rowVersions,omitempty"`
}

// BulkCellSummary holds counts for a bulk cell update operation
type BulkCellSummary struct {
	Received     int `json:"received"`
	Deduplicated int `json:"deduplicated"`
	Applied      int `json:"applied"`
	Failed       int `json:"failed"`
}

// BulkUpdatedRow is a minimal row reference returned in UpdatedRows
type BulkUpdatedRow struct {
	ID string `json:"id"`
}

// BulkCellError describes a per-cell failure within a bulk update
type BulkCellError struct {
	RowID    string `json:"rowId"`
	ColumnID string `json:"columnId"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}
