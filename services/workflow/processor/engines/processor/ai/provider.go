package ai

import (
	"context"
	"fmt"
	"net/http"
)

// ProviderError is returned by provider Call methods when an API-level error
// occurs after the HTTP response body has been read. It preserves the raw
// response body so callers can store it for debugging even on failure.
type ProviderError struct {
	Message     string
	RawResponse string
}

func (e *ProviderError) Error() string {
	return e.Message
}

// newProviderError constructs a ProviderError with formatted message.
func newProviderError(rawResponse string, format string, args ...any) *ProviderError {
	return &ProviderError{
		Message:     fmt.Sprintf(format, args...),
		RawResponse: rawResponse,
	}
}

// Provider defines the interface for AI providers
type Provider interface {
	// Call makes an API call to the AI provider
	Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error)
	// ValidateConfig validates the provider-specific configuration
	ValidateConfig(config *ModelConfig) error
	// GetProviderName returns the provider name (openai, anthropic, etc.)
	GetProviderName() string
}

// ProviderRequest contains the request data for AI providers
type ProviderRequest struct {
	SystemPrompt    string
	UserPrompt      string
	Temperature     float64
	MaxOutputTokens int
	OutputType      string // text, json, etc.
	APIKey          string
	ModelKey        string // e.g., "gpt-4", "claude-3-opus-20240229", "sonar"
	UseWebSearch    bool   // Enable native web search/grounding
	// Perplexity-specific fields (zero values = omitted, backward compatible)
	Tools               []ToolConfig          `json:"tools,omitempty"`                 // e.g., [{"type": "web_search"}]
	ResponseFormat      *ResponseFormatConfig `json:"response_format,omitempty"`       // JSON schema for structured output
	SearchDomainFilter  []string              `json:"search_domain_filter,omitempty"`  // Limit web search to specific domains
	SearchRecencyFilter string                `json:"search_recency_filter,omitempty"` // Filter by time: day, week, month
}

// ToolConfig defines a tool available to the AI provider
type ToolConfig struct {
	Type string `json:"type"` // e.g., "web_search"
}

// ResponseFormatConfig defines the expected response format
type ResponseFormatConfig struct {
	Type       string            `json:"type"`        // e.g., "json_schema"
	JSONSchema *JSONSchemaConfig `json:"json_schema"` // Schema definition
}

// JSONSchemaConfig holds the JSON schema definition for structured output
type JSONSchemaConfig struct {
	Name   string      `json:"name"`   // Schema name identifier
	Schema interface{} `json:"schema"` // The actual JSON schema
}

// ProviderResponse contains the response from AI providers
type ProviderResponse struct {
	Content        string
	TokensUsed     int // Total tokens (input + output)
	InputTokens    int
	OutputTokens   int
	FinishReason   string
	RawResponse    string   // Store full JSON response for debugging
	CachedResponse bool     // Whether response was from cache
	Citations      []string // Perplexity-specific: web source URLs used for grounded responses
}

// ModelConfig contains the model configuration from database
type ModelConfig struct {
	ModelID           string
	ModelKey          string
	Provider          string
	Name              string
	MaxTokens         *int
	MaxInputCharacter int
	MaxOutputTokens   int
	IsActive          bool
}

// PromptConfig contains the prompt configuration from database
type PromptConfig struct {
	PromptID           string
	Name               string
	ModelID            string
	UserPrompt         string
	SystemPrompt       string
	Temperature        string
	MaxOutputTokens    int
	MaxInputCharacter  int
	CreditCostEstimate int
	OutputType         string
	OutputColumnFormat interface{}
}

// ProcessorConfig represents the AI column processor config structure
type ProcessorConfig struct {
	// Run settings
	AutoRunOnInsert bool                   `json:"auto_run_on_insert"`
	RunConditions   map[string]interface{} `json:"run_conditions,omitempty"`

	// Prompt configuration
	PromptConfig *PromptConfig `json:"prompt_config"`

	// Input/Output mapping
	InputColumns   []string          `json:"input_columns,omitempty"`
	InputMapping   map[string]string `json:"input_mapping,omitempty"` // template var -> column_id
	OutputColumnID string            `json:"output_column_id,omitempty"`

	// Credits and timeout
	CreditsEstimate int `json:"credits_estimate"`
	TimeoutSeconds  int `json:"timeout_seconds,omitempty"`

	// Retry config (optional)
	RetryConfig *RetryConfig `json:"retry_config,omitempty"`
}

// RetryConfig defines retry behavior for AI calls
type RetryConfig struct {
	MaxRetries        int      `json:"max_retries"`
	RetryDelaySeconds int      `json:"retry_delay_seconds"`
	RetryableErrors   []string `json:"retryable_errors,omitempty"`
}

// ProviderFactory creates AI provider instances
type ProviderFactory interface {
	GetProvider(providerName string) (Provider, error)
}

// providerFactory implements ProviderFactory
type providerFactory struct {
	providers map[string]Provider
}

// NewProviderFactory creates a new provider factory
func NewProviderFactory() ProviderFactory {
	return NewProviderFactoryWithHTTPClient(nil)
}

// NewProviderFactoryWithHTTPClient creates a provider factory whose providers route HTTP
// traffic through httpClient when non-nil (for example the non-prod QA mock transport).
func NewProviderFactoryWithHTTPClient(httpClient *http.Client) ProviderFactory {
	factory := &providerFactory{
		providers: make(map[string]Provider),
	}

	// Register providers
	factory.providers["openai"] = NewOpenAIProvider()
	factory.providers["anthropic"] = NewAnthropicProvider()
	factory.providers["gemini"] = NewGeminiProvider()
	if httpClient != nil {
		factory.providers["perplexity"] = NewPerplexityProviderWithConfig("", httpClient)
		factory.providers["openrouter"] = NewOpenRouterProviderWithConfig("", httpClient)
	} else {
		factory.providers["perplexity"] = NewPerplexityProvider()
		factory.providers["openrouter"] = NewOpenRouterProvider()
	}

	return factory
}

// GetProvider returns a provider by name
func (f *providerFactory) GetProvider(providerName string) (Provider, error) {
	provider, exists := f.providers[providerName]
	if !exists {
		return nil, fmt.Errorf("unsupported AI provider: %s", providerName)
	}
	return provider, nil
}
