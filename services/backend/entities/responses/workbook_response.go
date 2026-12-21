package responses

import "time"

// WorkbookResponse is the API response for a single workbook
type WorkbookResponse struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspaceId"`
	Name        string          `json:"name"`
	Description *string         `json:"description,omitempty"`
	Settings    interface{}     `json:"settings"`
	IsActive    bool            `json:"isActive"`
	IsFavorite  bool            `json:"isFavorite"`
	TableCount  int             `json:"tableCount"`
	TableID     *string         `json:"tableId,omitempty"`
	Tables      []TableResponse `json:"tables,omitempty"`
	CreatedBy   *UserResponse   `json:"createdBy,omitempty"`
	UpdatedBy   *UserResponse   `json:"updatedBy,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// WorkbookListResponse is the paginated list response for workbooks
type WorkbookListResponse struct {
	Workbooks []WorkbookResponse `json:"workbooks"`
	Total     int                `json:"total"`
	Page      int                `json:"page"`
	Limit     int                `json:"limit"`
}

// WorkbookGraphResponse describes the connection topology of tables in a workbook
type WorkbookGraphResponse struct {
	WorkbookID string      `json:"workbookId"`
	Nodes      []GraphNode `json:"nodes"`
	Edges      []GraphEdge `json:"edges"`
}

// GraphNode represents a table in the workbook graph
type GraphNode struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ColumnCount int    `json:"columnCount"`
	RowCount    int    `json:"rowCount"`
}

// GraphEdge represents a relationship between two tables.
// Type values:
//   - "cross_table_input"  — a column in FromTable reads input from a column in ToTable
//   - "cross_table_output" — a column in FromTable writes output to a column in ToTable
type GraphEdge struct {
	Type           string `json:"type"`
	FromTableID    string `json:"fromTableId"`
	ToTableID      string `json:"toTableId"`
	FromColumnID   string `json:"fromColumnId,omitempty"`
	FromColumnName string `json:"fromColumnName,omitempty"`
	ToColumnID     string `json:"toColumnId,omitempty"`
	ToColumnName   string `json:"toColumnName,omitempty"`
	FieldName      string `json:"fieldName,omitempty"`
}
