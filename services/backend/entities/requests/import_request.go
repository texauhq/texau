package requests

// Valid data types for column mapping
var ValidDataTypes = []string{"text", "number", "boolean", "date", "json"}

// ColumnMapping represents the mapping between CSV column and table column
type ColumnMapping struct {
	CSVColumn        string  `json:"csvColumn" binding:"required"`
	TableColumnID    *string `json:"tableColumnId,omitempty" binding:"omitempty,uuid"`
	DisplayName      *string `json:"displayName,omitempty"`
	DataType         *string `json:"dataType,omitempty" binding:"omitempty,oneof=text number boolean date json"`
	DataSemanticType *string `json:"dataSemanticType,omitempty"` // Optional semantic type (can use recommendation from upload response)
}

// CreateImportRequest represents the request to create an import job
type CreateImportRequest struct {
	FileID            string          `json:"fileId" binding:"required"`
	WorkspaceID       string          `json:"workspaceId" binding:"required,uuid"`
	TargetTableID     *string         `json:"targetTableId,omitempty" binding:"omitempty,uuid"`
	WorkbookID        *string         `json:"workbookId,omitempty" binding:"omitempty,uuid"`
	TableName         *string         `json:"tableName,omitempty"`
	ColumnMappings    []ColumnMapping `json:"columnMappings" binding:"required,min=1,dive"`
	ImportMode        string          `json:"importMode,omitempty" binding:"omitempty,oneof=append upsert replace"`
	UpsertKeyColumnID *string         `json:"upsertKeyColumnId,omitempty" binding:"omitempty,uuid"`
}
