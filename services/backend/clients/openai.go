package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	pkgopenai "github.com/texauhq/texau-v3-workflows/pkg/clients/openai"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

const (
	openAIAPIBaseURL = "https://api.openai.com/v1"
)

// OpenAIClient handles communication with OpenAI API
type OpenAIClient struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

// NewOpenAIClient creates a new OpenAI API client
func NewOpenAIClient(apiKey string, model string) *OpenAIClient {
	// Default to gpt-4o-min if model is not specified
	if model == "" {
		model = "gpt-4o-min"
	}
	return &OpenAIClient{
		apiKey: apiKey,
		model:  model,
		httpClient: &http.Client{
			Timeout: 120 * time.Second, // Long timeout for AI generation
		},
	}
}

// openAIMessage represents a message in OpenAI API
type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// openAIRequest represents the request structure for OpenAI API
type openAIRequest struct {
	Model          string                `json:"model"`
	Messages       []openAIMessage       `json:"messages"`
	Temperature    float64               `json:"temperature"`
	Stream         bool                  `json:"stream"`
	ResponseFormat *openAIResponseFormat `json:"response_format,omitempty"`
}

// openAIResponseFormat specifies JSON output format
type openAIResponseFormat struct {
	Type string `json:"type"`
}

// openAIResponse represents the response structure from OpenAI API
type openAIResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int           `json:"index"`
		Message      openAIMessage `json:"message"`
		FinishReason string        `json:"finish_reason"`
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

// GenerateContent sends a prompt to OpenAI and returns generated text
func (c *OpenAIClient) GenerateContent(ctx context.Context, prompt string) (string, error) {
	if c.apiKey == "" {
		return "", fmt.Errorf("OPENAI_API_KEY is not configured")
	}

	// Build request URL
	url := fmt.Sprintf("%s/chat/completions", openAIAPIBaseURL)

	// Build request body
	reqBody := openAIRequest{
		Model: c.model,
		Messages: []openAIMessage{
			{
				Role:    "system",
				Content: "You are a helpful AI assistant.",
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		Temperature: 1.0,
		Stream:      false,
		ResponseFormat: &openAIResponseFormat{
			Type: "json_object",
		},
	}

	bodyJSON, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(bodyJSON))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request to OpenAI API: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for errors
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("OpenAI API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Parse response
	var openAIResp openAIResponse
	if err := json.Unmarshal(respBody, &openAIResp); err != nil {
		return "", fmt.Errorf("failed to parse OpenAI response: %w", err)
	}

	// Check for API errors
	if openAIResp.Error != nil {
		return "", fmt.Errorf("OpenAI API error: %s (type: %s, code: %s)",
			openAIResp.Error.Message, openAIResp.Error.Type, openAIResp.Error.Code)
	}

	// Extract text from response
	if len(openAIResp.Choices) == 0 {
		return "", fmt.Errorf("no content in OpenAI response")
	}

	text := openAIResp.Choices[0].Message.Content

	// Extract JSON from markdown code blocks if present
	text = ExtractJSONFromMarkdown(text)

	return text, nil
}

// NewPkgOpenAIClient creates a new OpenAI client from pkg/clients/openai
func NewPkgOpenAIClient(config *entities.Config) *pkgopenai.Client {
	model := config.OpenAIModel
	if model == "" {
		model = "gpt-4o-mini"
	}
	return pkgopenai.NewClient(pkgopenai.Config{
		APIKey:  config.OpenAIAPIKey,
		BaseURL: "",
		Model:   model,
		Timeout: 30 * time.Second,
	})
}
