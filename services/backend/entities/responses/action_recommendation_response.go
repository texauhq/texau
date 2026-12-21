package responses

// RecommendColumnsResponse represents the response for column recommendations
type RecommendColumnsResponse struct {
	ActionID   string             `json:"actionId"`
	ActionName string             `json:"actionName"`
	Mappings   []ParameterMapping `json:"mappings"`
}

// ParameterMapping represents recommendations for a single input parameter
type ParameterMapping struct {
	InputParameterName        string                  `json:"inputParameterName"`
	InputParameterDisplayName string                  `json:"inputParameterDisplayName"`
	RequiredSemanticType      string                  `json:"requiredSemanticType"`
	IsRequired                bool                    `json:"isRequired"`
	RecommendedColumns        []RecommendedColumn     `json:"recommendedColumns"`
	CreateColumn              *CreateColumnSuggestion `json:"createColumn,omitempty"`
}

// RecommendedColumn represents a recommended table column
type RecommendedColumn struct {
	ColumnID            string  `json:"columnId"`
	ColumnName          string  `json:"columnName"`
	DisplayName         string  `json:"displayName"`
	CurrentSemanticType *string `json:"currentSemanticType,omitempty"`
	MatchScore          float64 `json:"matchScore"`
	SemanticTypeMatch   bool    `json:"semanticTypeMatch"`
	NameScore           float64 `json:"nameScore"`
}

// CreateColumnSuggestion represents a suggestion to create a new column
type CreateColumnSuggestion struct {
	SuggestedDisplayName string `json:"suggestedDisplayName"`
	RequiredSemanticType string `json:"requiredSemanticType"`
}
