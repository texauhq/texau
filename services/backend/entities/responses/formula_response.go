package responses

// GenerateFormulaResponse represents the API response for formula generation.
type GenerateFormulaResponse struct {
	Formula          string   `json:"formula"`
	Explanation      string   `json:"explanation,omitempty"`
	SuggestedPrompts []string `json:"suggestedPrompts,omitempty"`
}

// FormulaGenerationResult is the internal result type used for logging and debugging
// Contains all details about the generation process, but not returned to the user
type FormulaGenerationResult struct {
	Formula             string          `json:"formula"`
	Explanation         string          `json:"explanation,omitempty"`
	Confidence          float64         `json:"confidence"`
	UsedColumns         []string        `json:"used_columns"`
	AlternativeFormulas []string        `json:"alternative_formulas,omitempty"`
	SuggestedPrompts    []string        `json:"suggested_prompts,omitempty"`
	Metadata            FormulaMetadata `json:"metadata"`
}

// FormulaMetadata contains metadata about the formula generation process
type FormulaMetadata struct {
	Model             string `json:"model"`
	TokensUsed        int    `json:"tokens_used"`
	LatencyMs         int64  `json:"latency_ms"`
	ExamplesRetrieved int    `json:"examples_retrieved"`
	ValidationPassed  bool   `json:"validation_passed"`
}

// FormulaValidationError represents a validation error
type FormulaValidationError struct {
	Error       string   `json:"error"`
	Message     string   `json:"message"`
	Suggestions []string `json:"suggestions,omitempty"`
}
