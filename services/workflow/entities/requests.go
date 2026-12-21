package entities

// TODO: Need to remove these entities in future
// TestAIRequest represents the request for testing AI prompts with value mapping
type TestAIRequest struct {
	RowIDs            []string          `json:"rowIds" validate:"required,min=1"`
	ModelID           string            `json:"modelId" validate:"required"`
	SystemPrompt      string            `json:"systemPrompt"`
	UserPrompt        string            `json:"userPrompt" validate:"required"`
	InputMapping      map[string]string `json:"inputMapping,omitempty"`
	MaxInputCharacter int               `json:"maxInputCharacter"`
	MaxOutputTokens   int               `json:"maxOutputTokens"`
	PromptID          string            `json:"promptId,omitempty"` // If provided, fetch prompts from backend
}

// TestAIRowResult represents the result for a single row
type TestAIRowResult struct {
	RowID   string  `json:"rowId"`
	Content string  `json:"content"`
	Error   *string `json:"error,omitempty"`
}

// TestAIResponse represents the response from testing AI prompts
type TestAIResponse struct {
	Results []TestAIRowResult `json:"results"`
}
