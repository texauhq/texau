package requests

// TestAIRequest represents the request for testing AI prompts with value mapping
type TestAIRequest struct {
	ValueMapping      map[string]string `json:"valueMapping" binding:"required"` // Map of column keys to values (for test execution)
	ModelID           string            `json:"modelId" binding:"required"`
	Source            string            `json:"source" binding:"omitempty,oneof=user system"` // "user" or "system" - source of the prompt
	SystemPrompt      string            `json:"systemPrompt"`
	UserPrompt        string            `json:"userPrompt"`               // Not required if source:system (will use stored mapping instead)
	Temperature       *float64          `json:"temperature"`              // Optional temperature (0.0 to 1.0), defaults to 0.1
	MaxInputCharacter int               `json:"maxInputCharacter"`        // Optional max input characters
	MaxOutputTokens   int               `json:"maxOutputTokens"`          // Optional max output tokens
	UseWebSearch      *bool             `json:"use_web_search,omitempty"` // Enable native web search (pointer to distinguish between false and not provided)
	PromptID          string            `json:"promptId,omitempty"`       // If provided, fetch prompts from backend
	InputMapping      map[string]string `json:"inputMapping,omitempty"`
}
