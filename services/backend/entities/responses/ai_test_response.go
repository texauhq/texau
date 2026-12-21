package responses

// TestAIRowResult represents the result for a single test
type TestAIRowResult struct {
	Content interface{} `json:"content"`
	Error   *string     `json:"error,omitempty"`
}

// TestAIResponse represents the response from testing AI prompts
type TestAIResponse struct {
	Results []TestAIRowResult `json:"results"`
}
