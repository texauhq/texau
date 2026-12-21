package responses

// SemanticTypeRecommendation represents a single semantic type recommendation with scores
type SemanticTypeRecommendation struct {
	SemanticType string  `json:"semanticType"`
	Confidence   float64 `json:"confidence"`
	NameScore    float64 `json:"nameScore,omitempty"`
	DataScore    float64 `json:"dataScore,omitempty"`
}

// ColumnRecommendation represents semantic type recommendations for a CSV column
type ColumnRecommendation struct {
	ColumnName      string                       `json:"columnName"`
	Recommendations []SemanticTypeRecommendation `json:"recommendations"` // Top 3 recommendations
}

// UploadCSVResponse represents the response from CSV upload
type UploadCSVResponse struct {
	FileID                string                 `json:"fileId"`
	S3URL                 string                 `json:"s3Url"`
	Columns               []string               `json:"columns"`
	RowCount              int                    `json:"rowCount"`
	SampleRows            []map[string]string    `json:"sampleRows"`                      // First 10 rows for datatype detection
	ColumnRecommendations []ColumnRecommendation `json:"columnRecommendations,omitempty"` // Semantic type recommendations for each column
}

// CreateImportResponse represents the response from creating an import job
type CreateImportResponse struct {
	Message    string  `json:"message"`
	TableID    *string `json:"tableId,omitempty"`
	WorkbookID *string `json:"workbookId,omitempty"`
}
