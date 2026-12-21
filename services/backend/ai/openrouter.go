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

const (
	defaultOpenRouterBaseURL = "https://openrouter.ai/api/v1"
	openRouterReferer        = "https://texau.com"
	openRouterAppTitle       = "TexAu"
)

// OpenRouterProvider implements the OpenAI-compatible OpenRouter Chat Completions API.
type OpenRouterProvider struct {
	httpClient *http.Client
	baseURL    string
	// platformKey: the calls run on TexAu's key, so an error must not ask the user to check it.
	platformKey bool
}

// NewOpenRouterProvider creates a new OpenRouter provider.
func NewOpenRouterProvider() Provider {
	return &OpenRouterProvider{
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		baseURL: defaultOpenRouterBaseURL,
	}
}

// NewOpenRouterProviderWithConfig creates an OpenRouter provider with custom baseURL and HTTP client.
func NewOpenRouterProviderWithConfig(baseURL string, httpClient *http.Client) Provider {
	if baseURL == "" {
		baseURL = defaultOpenRouterBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &OpenRouterProvider{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(baseURL, "/"),
	}
}

type openRouterRequest struct {
	Model          string                    `json:"model"`
	Messages       []openRouterMessage       `json:"messages"`
	Temperature    float64                   `json:"temperature,omitempty"`
	MaxTokens      int                       `json:"max_tokens,omitempty"`
	ResponseFormat *openRouterResponseFormat `json:"response_format,omitempty"`
	Plugins        []openRouterPlugin        `json:"plugins,omitempty"`
}

type openRouterMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openRouterResponseFormat struct {
	Type       string            `json:"type"`
	JSONSchema *JSONSchemaConfig `json:"json_schema,omitempty"`
}

type openRouterPlugin struct {
	ID string `json:"id"`
}

type openRouterResponse struct {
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
		Message string      `json:"message"`
		Type    string      `json:"type"`
		Code    interface{} `json:"code"`
	} `json:"error,omitempty"`
}

// Call makes an API call to OpenRouter.
func (p *OpenRouterProvider) Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	messages := make([]openRouterMessage, 0, 2)
	if request.SystemPrompt != "" {
		messages = append(messages, openRouterMessage{
			Role:    "system",
			Content: request.SystemPrompt,
		})
	}
	messages = append(messages, openRouterMessage{
		Role:    "user",
		Content: request.UserPrompt,
	})

	reqPayload := openRouterRequest{
		Model:       request.ModelKey,
		Messages:    messages,
		Temperature: request.Temperature,
		MaxTokens:   request.MaxOutputTokens,
	}

	if request.ResponseFormat != nil {
		reqPayload.ResponseFormat = &openRouterResponseFormat{
			Type:       request.ResponseFormat.Type,
			JSONSchema: request.ResponseFormat.JSONSchema,
		}
	} else if strings.ToLower(request.OutputType) == "json" {
		reqPayload.ResponseFormat = &openRouterResponseFormat{
			Type: "json_object",
		}
	}

	if request.UseWebSearch {
		reqPayload.Plugins = []openRouterPlugin{{ID: "web"}}
	}

	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal OpenRouter request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create OpenRouter request")
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+request.APIKey)
	httpReq.Header.Set("HTTP-Referer", openRouterReferer)
	httpReq.Header.Set("X-Title", openRouterAppTitle)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("OpenRouter API call failed: %w", ctx.Err())
		}
		return nil, fmt.Errorf("OpenRouter API call failed")
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("failed to read OpenRouter response: %w", ctx.Err())
		}
		return nil, fmt.Errorf("failed to read OpenRouter response")
	}

	var apiResp openRouterResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s", p.friendlyError(resp.StatusCode))
		}
		return nil, fmt.Errorf("failed to parse OpenRouter response")
	}

	if apiResp.Error != nil {
		return nil, fmt.Errorf("%s", p.friendlyError(resp.StatusCode))
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", p.friendlyError(resp.StatusCode))
	}

	if len(apiResp.Choices) == 0 {
		return nil, fmt.Errorf("OpenRouter API returned no choices")
	}

	return &ProviderResponse{
		Content:        apiResp.Choices[0].Message.Content,
		TokensUsed:     apiResp.Usage.TotalTokens,
		InputTokens:    apiResp.Usage.PromptTokens,
		OutputTokens:   apiResp.Usage.CompletionTokens,
		FinishReason:   apiResp.Choices[0].FinishReason,
		RawResponse:    string(respBody),
		CachedResponse: false,
	}, nil
}

// Upstream errors can echo request credentials, including values unknown to this client.
// Only the status code is used to select the user-facing message.
func (p *OpenRouterProvider) friendlyError(statusCode int) string {
	if p.platformKey {
		switch statusCode {
		case http.StatusUnauthorized:
			return "There's a configuration issue with the OpenRouter service. Please contact support or try a different model"
		case http.StatusForbidden:
			return "The OpenRouter model is not accessible at the moment. Please try a different model or contact support"
		}
	}
	switch statusCode {
	case http.StatusTooManyRequests:
		return "The OpenRouter service is currently experiencing high demand. Please try again in a few moments or select a different model"
	case http.StatusUnauthorized:
		return "There's a configuration issue with the OpenRouter service. Please check your OpenRouter API key or try a different model"
	case http.StatusForbidden:
		return "The OpenRouter model is not accessible at the moment. Please try a different model or check your API key"
	case http.StatusNotFound:
		return "The selected OpenRouter model is not available. Please choose a different model from the list"
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return "The OpenRouter service is temporarily unavailable. Please try again in a few moments or select a different model"
	default:
		return "The OpenRouter service encountered an issue. Please try a different model or contact support"
	}
}

// ValidateConfig validates OpenRouter-specific configuration.
func (p *OpenRouterProvider) ValidateConfig(config *ModelConfig) error {
	if config.Provider != "openrouter" {
		return fmt.Errorf("invalid provider: expected 'openrouter', got '%s'", config.Provider)
	}
	if config.ModelKey == "" {
		return fmt.Errorf("model_key is required for OpenRouter")
	}
	return nil
}

// GetProviderName returns the provider name.
func (p *OpenRouterProvider) GetProviderName() string {
	return "openrouter"
}
