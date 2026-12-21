package requests

// GenerateFormulaRequest represents a request to generate a formula from natural language
// Input format:
//
//	{
//	  "prompt": "some text {{uuid-1}} more {{uuid-2}}",
//	  "available_columns": { "columnName": "uuid-1", "otherCol": "uuid-2" },
//	  "table_instance_id": "table-uuid",
//	  "model": "optional",
//	  "options": "optional"
//	}
type GenerateFormulaRequest struct {
	Prompt           string                    `json:"prompt"`
	TableInstanceID  string                    `json:"table_instance_id"`
	AvailableColumns map[string]string         `json:"available_columns"` // columnName -> UUID
	Model            string                    `json:"model,omitempty"`   // e.g., "gpt-4o-mini", "gpt-4o"
	Options          *FormulaGenerationOptions `json:"options,omitempty"`
	WorkspaceID      string                    `json:"-"` // Populated from validated middleware context, never JSON body
}

// ColumnInfo represents column metadata for context (used internally after DB lookup)
type ColumnInfo struct {
	Name        string `json:"name" binding:"required"`
	Type        string `json:"type" binding:"required"` // "string", "number", "boolean", "date"
	Description string `json:"description,omitempty"`
}

// FormulaGenerationOptions represents additional options for formula generation
type FormulaGenerationOptions struct {
	IncludeExplanation  bool    `json:"include_explanation"`
	IncludeAlternatives bool    `json:"include_alternatives"`
	MaxAlternatives     int     `json:"max_alternatives"`
	Temperature         float64 `json:"temperature"` // 0.0 - 1.0
}
