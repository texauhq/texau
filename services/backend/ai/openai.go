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

// OpenAIProvider implements the OpenAI API
type OpenAIProvider struct {
	httpClient *http.Client
	baseURL    string
}

// NewOpenAIProvider creates a new OpenAI provider
func NewOpenAIProvider() Provider {
	return &OpenAIProvider{
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		baseURL: "https://api.openai.com/v1",
	}
}

// NewOpenAIProviderWithConfig creates an OpenAI provider with custom baseURL and HTTP client.
func NewOpenAIProviderWithConfig(baseURL string, httpClient *http.Client) Provider {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &OpenAIProvider{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(baseURL, "/"),
	}
}

// OpenAI API request/response structures
type openAIRequest struct {
	Model          string                `json:"model"`
	Messages       []openAIMessage       `json:"messages"`
	Temperature    float64               `json:"temperature,omitempty"`
	MaxTokens      int                   `json:"max_tokens,omitempty"`
	ResponseFormat *openAIResponseFormat `json:"response_format,omitempty"`
	Tools          []openAITool          `json:"tools,omitempty"`
}

type openAITool struct {
	Type     string      `json:"type"`
	Function interface{} `json:"function,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponseFormat struct {
	Type string `json:"type"` // "text" or "json_object"
}

type openAIResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

// Responses API structures (for web search support)
type openAIResponsesRequest struct {
	Model           string       `json:"model"`
	Input           string       `json:"input"`
	Temperature     float64      `json:"temperature,omitempty"`
	MaxOutputTokens int          `json:"max_output_tokens,omitempty"`
	Tools           []openAITool `json:"tools,omitempty"`
}

type openAIResponsesResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Output  []struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text,omitempty"`
		} `json:"content,omitempty"`
	} `json:"output"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

// Call makes an API call to OpenAI
func (p *OpenAIProvider) Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	// Use Responses API for web search with supported models only
	// Supported models: gpt-4o, gpt-4.1, gpt-5, and newer
	// Not supported: gpt-4-turbo, gpt-4 (original), gpt-3.5-turbo
	if request.UseWebSearch {
		modelKey := strings.ToLower(request.ModelKey)
		supportsWebSearch := strings.Contains(modelKey, "gpt-4o") ||
			strings.Contains(modelKey, "gpt-4.1") ||
			strings.Contains(modelKey, "gpt-5")

		if supportsWebSearch {
			return p.callResponsesAPI(ctx, request)
		}
		// For older models, fall back to Chat Completions without web search
	}
	return p.callChatCompletionsAPI(ctx, request)
}

// callChatCompletionsAPI uses the Chat Completions API
func (p *OpenAIProvider) callChatCompletionsAPI(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	// Build messages array
	messages := []openAIMessage{
		{
			Role:    "system",
			Content: request.SystemPrompt,
		},
		{
			Role:    "user",
			Content: request.UserPrompt,
		},
	}

	// Build request payload
	reqPayload := openAIRequest{
		Model:       request.ModelKey,
		Messages:    messages,
		Temperature: request.Temperature,
		MaxTokens:   request.MaxOutputTokens,
	}

	// Set response format for JSON output
	// Only use json_object for models that support it
	// Supported: gpt-4o, gpt-4-turbo, gpt-3.5-turbo (1106+)
	// NOT supported: original gpt-4, gpt-4-vision, o1/o3 models
	if strings.ToLower(request.OutputType) == "json" {
		modelKey := strings.ToLower(request.ModelKey)

		// Only these specific models support json_object mode
		supportsJsonMode := strings.Contains(modelKey, "gpt-4o") ||
			strings.Contains(modelKey, "gpt-4-turbo") ||
			(strings.Contains(modelKey, "gpt-3.5-turbo") &&
				(strings.Contains(modelKey, "1106") || strings.Contains(modelKey, "0125") ||
					!strings.Contains(modelKey, "0301") && !strings.Contains(modelKey, "0613")))

		// Exclude models that don't support response_format
		isUnsupportedModel := strings.Contains(modelKey, "o1") ||
			strings.Contains(modelKey, "o3") ||
			(modelKey == "gpt-4" || strings.Contains(modelKey, "gpt-4-vision"))

		if supportsJsonMode && !isUnsupportedModel {
			reqPayload.ResponseFormat = &openAIResponseFormat{
				Type: "json_object",
			}
		}
	}

	// Marshal request
	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal OpenAI request: %w", err)
	}

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create OpenAI request: %w", err)
	}

	// Set headers
	httpReq.Header.Set("Content-Type", "application/json")
	if request.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+request.APIKey)
	}

	// Execute request
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("OpenAI API call failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Read response
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read OpenAI response: %w", err)
	}

	// Parse response
	var apiResp openAIResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse OpenAI response: %w", err)
	}

	// Check for API errors
	if apiResp.Error != nil {
		// Provide user-friendly error messages
		switch apiResp.Error.Code {
		case "rate_limit_exceeded":
			return nil, fmt.Errorf("The OpenAI service is currently experiencing high demand. Please try again in a few moments or select a different model") //nolint:staticcheck // user-facing message
		case "invalid_api_key", "invalid_request_error":
			return nil, fmt.Errorf("There's a configuration issue with the OpenAI service. Please contact support or try a different model") //nolint:staticcheck // user-facing message
		case "insufficient_quota":
			return nil, fmt.Errorf("The OpenAI service quota has been reached. Please contact support or try a different model") //nolint:staticcheck // user-facing message
		case "model_not_found":
			return nil, fmt.Errorf("The selected OpenAI model is not available. Please choose a different model from the list") //nolint:staticcheck // user-facing message
		default:
			return nil, fmt.Errorf("The OpenAI service encountered an issue. Please try a different model or contact support") //nolint:staticcheck // user-facing message
		}
	}

	// Check for valid response
	if resp.StatusCode != 200 {
		switch resp.StatusCode {
		case 429:
			return nil, fmt.Errorf("The OpenAI service is currently experiencing high demand. Please try again in a few moments or select a different model") //nolint:staticcheck // user-facing message
		case 401:
			return nil, fmt.Errorf("There's a configuration issue with the OpenAI service. Please contact support or try a different model") //nolint:staticcheck // user-facing message
		case 403:
			return nil, fmt.Errorf("The OpenAI model is not accessible at the moment. Please try a different model or contact support") //nolint:staticcheck // user-facing message
		case 404:
			return nil, fmt.Errorf("The selected OpenAI model is not available. Please choose a different model from the list") //nolint:staticcheck // user-facing message
		case 500, 502, 503:
			return nil, fmt.Errorf("The OpenAI service is temporarily unavailable. Please try again in a few moments or select a different model") //nolint:staticcheck // user-facing message
		default:
			return nil, fmt.Errorf("The OpenAI service is unavailable. Please try a different model or contact support") //nolint:staticcheck // user-facing message
		}
	}

	if len(apiResp.Choices) == 0 {
		return nil, fmt.Errorf("OpenAI API returned no choices")
	}

	// Extract content
	content := apiResp.Choices[0].Message.Content
	finishReason := apiResp.Choices[0].FinishReason

	// Build response
	return &ProviderResponse{
		Content:        content,
		TokensUsed:     apiResp.Usage.TotalTokens,
		InputTokens:    apiResp.Usage.PromptTokens,
		OutputTokens:   apiResp.Usage.CompletionTokens,
		FinishReason:   finishReason,
		RawResponse:    string(respBody),
		CachedResponse: false,
	}, nil
}

// callResponsesAPI uses the Responses API (for web search support)
func (p *OpenAIProvider) callResponsesAPI(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	// Combine system and user prompts for the input field
	input := request.UserPrompt
	if request.SystemPrompt != "" {
		input = request.SystemPrompt + "\n\n" + request.UserPrompt
	}

	// Build request payload for Responses API
	reqPayload := openAIResponsesRequest{
		Model:           request.ModelKey,
		Input:           input,
		Temperature:     request.Temperature,
		MaxOutputTokens: request.MaxOutputTokens,
		Tools: []openAITool{
			{
				Type: "web_search_preview",
			},
		},
	}

	// Marshal request
	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal OpenAI Responses request: %w", err)
	}

	// Create HTTP request to Responses API endpoint
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/responses", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create OpenAI Responses request: %w", err)
	}

	// Set headers
	httpReq.Header.Set("Content-Type", "application/json")
	if request.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+request.APIKey)
	}

	// Execute request
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("OpenAI Responses API call failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Read response
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read OpenAI Responses response: %w", err)
	}

	// Parse response
	var apiResp openAIResponsesResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse OpenAI Responses response: %w", err)
	}

	// Check for API errors
	if apiResp.Error != nil {
		return nil, fmt.Errorf("OpenAI Responses API error: %s (type: %s, code: %s)",
			apiResp.Error.Message, apiResp.Error.Type, apiResp.Error.Code)
	}

	// Check for valid response
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("OpenAI Responses API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Extract content from output array
	// The output array can contain multiple items: web_search_call, message, etc.
	// We need to find the message type and extract text from it
	var content string
	for _, output := range apiResp.Output {
		if output.Type == "message" && len(output.Content) > 0 {
			content = output.Content[0].Text
			break
		}
	}

	if content == "" {
		// Return the raw response for debugging
		return nil, fmt.Errorf("OpenAI Responses API returned empty content. Output length: %d, Raw response: %s",
			len(apiResp.Output), string(respBody))
	}

	// Build response
	return &ProviderResponse{
		Content:        content,
		TokensUsed:     apiResp.Usage.TotalTokens,
		InputTokens:    apiResp.Usage.InputTokens,
		OutputTokens:   apiResp.Usage.OutputTokens,
		FinishReason:   "stop", // Responses API doesn't provide finish_reason in the same way
		RawResponse:    string(respBody),
		CachedResponse: false,
	}, nil
}

// ValidateConfig validates OpenAI-specific configuration
func (p *OpenAIProvider) ValidateConfig(config *ModelConfig) error {
	if config.Provider != "openai" {
		return fmt.Errorf("invalid provider: expected 'openai', got '%s'", config.Provider)
	}

	if config.ModelKey == "" {
		return fmt.Errorf("model_key is required for OpenAI")
	}

	// Validate model key format (openai models typically start with "gpt-")
	if !strings.HasPrefix(config.ModelKey, "gpt-") &&
		!strings.HasPrefix(config.ModelKey, "o1-") &&
		!strings.HasPrefix(config.ModelKey, "o3-") {
		return fmt.Errorf("invalid OpenAI model key: %s (expected gpt-*, o1-*, or o3-*)", config.ModelKey)
	}

	return nil
}

// GetProviderName returns the provider name
func (p *OpenAIProvider) GetProviderName() string {
	return "openai"
}
