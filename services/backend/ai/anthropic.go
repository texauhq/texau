package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AnthropicProvider implements the Anthropic (Claude) API
type AnthropicProvider struct {
	httpClient *http.Client
	baseURL    string
}

// NewAnthropicProvider creates a new Anthropic provider
func NewAnthropicProvider() Provider {
	return &AnthropicProvider{
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		baseURL: "https://api.anthropic.com/v1",
	}
}

// Anthropic API request/response structures
type anthropicRequest struct {
	Model       string             `json:"model"`
	Messages    []anthropicMessage `json:"messages"`
	System      string             `json:"system,omitempty"`
	MaxTokens   int                `json:"max_tokens"`
	Temperature float64            `json:"temperature,omitempty"`
	Tools       []anthropicTool    `json:"tools,omitempty"`
}

type anthropicTool struct {
	Type        string                `json:"type"`
	Name        string                `json:"name,omitempty"`
	Description string                `json:"description,omitempty"`
	InputSchema *anthropicInputSchema `json:"input_schema,omitempty"`
}

type anthropicInputSchema struct {
	Type       string                 `json:"type"`
	Properties map[string]interface{} `json:"properties,omitempty"`
	Required   []string               `json:"required,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Role    string `json:"role"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Model        string  `json:"model"`
	StopReason   string  `json:"stop_reason"`
	StopSequence *string `json:"stop_sequence,omitempty"`
	Usage        struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Call makes an API call to Anthropic
func (p *AnthropicProvider) Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	// Build system prompt with web search enhancement if enabled
	systemPrompt := request.SystemPrompt
	if request.UseWebSearch {
		systemPrompt += `

WEB SEARCH CAPABILITY ENABLED:
You have access to search the web for current information. When responding:

1. **When to search**: If the query requires:
   - Current events or recent news
   - Real-time data (stock prices, weather, etc.)
   - Information that may have changed since your knowledge cutoff
   - Verification of facts or current statistics

2. **How to use it**:
   - Clearly indicate when you're using web search results
   - Cite specific sources with URLs when available
   - Cross-reference multiple sources for accuracy
   - Distinguish between your training knowledge and web search results

3. **Search strategy**:
   - Form precise search queries
   - Evaluate source credibility
   - Synthesize information from multiple results
   - Provide recency context (e.g., "As of [date]...")

Use web search proactively when the query benefits from current information.`
	}

	// Build messages array (Anthropic uses separate system field)
	messages := []anthropicMessage{
		{
			Role:    "user",
			Content: request.UserPrompt,
		},
	}

	// Build request payload
	reqPayload := anthropicRequest{
		Model:       request.ModelKey,
		Messages:    messages,
		System:      systemPrompt,
		MaxTokens:   request.MaxOutputTokens,
		Temperature: request.Temperature,
	}

	// Add web search tool if enabled
	if request.UseWebSearch {
		reqPayload.Tools = []anthropicTool{
			{
				Type: "web_search_20250305",
				Name: "web_search",
			},
		}
	}

	// Marshal request
	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal Anthropic request: %w", err)
	}

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/messages", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create Anthropic request: %w", err)
	}

	// Set headers (Anthropic requires specific API version)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", request.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	// Add beta header for web search
	if request.UseWebSearch {
		httpReq.Header.Set("anthropic-beta", "web-search-2025-03-05")
	}

	// Execute request
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic API call failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Read response
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read Anthropic response: %w", err)
	}

	// Parse response
	var apiResp anthropicResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse Anthropic response: %w", err)
	}

	// Check for API errors
	if apiResp.Error != nil {
		// Provide user-friendly error messages
		switch apiResp.Error.Type {
		case "rate_limit_error":
			return nil, fmt.Errorf("The Claude AI service is currently experiencing high demand. Please try again in a few moments or select a different model") //nolint:staticcheck // user-facing message
		case "authentication_error", "invalid_request_error":
			return nil, fmt.Errorf("There's a configuration issue with the Claude AI service. Please contact support or try a different model") //nolint:staticcheck // user-facing message
		case "permission_error":
			return nil, fmt.Errorf("The Claude model is not accessible at the moment. Please try a different model or contact support") //nolint:staticcheck // user-facing message
		case "not_found_error":
			return nil, fmt.Errorf("The selected Claude model is not available. Please choose a different model from the list") //nolint:staticcheck // user-facing message
		case "overloaded_error":
			return nil, fmt.Errorf("The Claude AI service is currently overloaded. Please try again in a few moments or select a different model") //nolint:staticcheck // user-facing message
		default:
			return nil, fmt.Errorf("The Claude AI service encountered an issue. Please try a different model or contact support") //nolint:staticcheck // user-facing message
		}
	}

	// Check for valid response
	if resp.StatusCode != 200 {
		switch resp.StatusCode {
		case 429:
			return nil, fmt.Errorf("The Claude AI service is currently experiencing high demand. Please try again in a few moments or select a different model") //nolint:staticcheck // user-facing message
		case 401:
			return nil, fmt.Errorf("There's a configuration issue with the Claude AI service. Please contact support or try a different model") //nolint:staticcheck // user-facing message
		case 403:
			return nil, fmt.Errorf("The Claude model is not accessible at the moment. Please try a different model or contact support") //nolint:staticcheck // user-facing message
		case 404:
			return nil, fmt.Errorf("The selected Claude model is not available. Please choose a different model from the list") //nolint:staticcheck // user-facing message
		case 500, 502, 503, 529:
			return nil, fmt.Errorf("The Claude AI service is temporarily unavailable. Please try again in a few moments or select a different model") //nolint:staticcheck // user-facing message
		default:
			return nil, fmt.Errorf("The Claude AI service is unavailable. Please try a different model or contact support") //nolint:staticcheck // user-facing message
		}
	}

	if len(apiResp.Content) == 0 {
		return nil, fmt.Errorf("Anthropic API returned no content") //nolint:staticcheck // user-facing message
	}

	// Extract content (concatenate all text blocks)
	var content strings.Builder
	for _, block := range apiResp.Content {
		if block.Type == "text" {
			content.WriteString(block.Text)
		}
	}

	// Calculate total tokens
	totalTokens := apiResp.Usage.InputTokens + apiResp.Usage.OutputTokens

	// Build response
	return &ProviderResponse{
		Content:        content.String(),
		TokensUsed:     totalTokens,
		InputTokens:    apiResp.Usage.InputTokens,
		OutputTokens:   apiResp.Usage.OutputTokens,
		FinishReason:   apiResp.StopReason,
		RawResponse:    string(respBody),
		CachedResponse: false,
	}, nil
}

// ValidateConfig validates Anthropic-specific configuration
func (p *AnthropicProvider) ValidateConfig(config *ModelConfig) error {
	if config.Provider != "anthropic" {
		return fmt.Errorf("invalid provider: expected 'anthropic', got '%s'", config.Provider)
	}

	if config.ModelKey == "" {
		return fmt.Errorf("model_key is required for Anthropic")
	}

	// Validate model key format (Anthropic models typically start with "claude-")
	if !strings.HasPrefix(config.ModelKey, "claude-") {
		return fmt.Errorf("invalid Anthropic model key: %s (expected claude-*)", config.ModelKey)
	}

	return nil
}

// GetProviderName returns the provider name
func (p *AnthropicProvider) GetProviderName() string {
	return "anthropic"
}
