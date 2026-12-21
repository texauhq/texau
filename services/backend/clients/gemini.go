package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	zaiAPIBaseURL = "https://api.z.ai/api/coding/paas/v4"
	zaiModel      = "glm-4.5"
)

// GeminiClient handles communication with ZAI API
type GeminiClient struct {
	apiKey     string
	httpClient *http.Client
}

// NewGeminiClient creates a new ZAI API client
func NewGeminiClient(apiKey string) *GeminiClient {
	return &GeminiClient{
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: 120 * time.Second, // Long timeout for AI generation
		},
	}
}

// zaiMessage represents a message in ZAI API
type zaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// zaiRequest represents the request structure for ZAI API
type zaiRequest struct {
	Model       string       `json:"model"`
	Messages    []zaiMessage `json:"messages"`
	Temperature float64      `json:"temperature"`
	Stream      bool         `json:"stream"`
}

// zaiResponse represents the response structure from ZAI API
type zaiResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int        `json:"index"`
		Message      zaiMessage `json:"message"`
		FinishReason string     `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// GenerateContent sends a prompt to ZAI and returns generated text
func (c *GeminiClient) GenerateContent(ctx context.Context, prompt string) (string, error) {
	if c.apiKey == "" {
		return "", fmt.Errorf("ZAI_API_KEY is not configured")
	}

	// Build request URL
	url := fmt.Sprintf("%s/chat/completions", zaiAPIBaseURL)

	// Build request body
	reqBody := zaiRequest{
		Model: zaiModel,
		Messages: []zaiMessage{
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
	req.Header.Set("Accept-Language", "en-US,en")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request to ZAI API: %w", err)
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
		return "", fmt.Errorf("ZAI API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Parse response
	var zaiResp zaiResponse
	if err := json.Unmarshal(respBody, &zaiResp); err != nil {
		return "", fmt.Errorf("failed to parse ZAI response: %w", err)
	}

	// Extract text from response
	if len(zaiResp.Choices) == 0 {
		return "", fmt.Errorf("no content in ZAI response")
	}

	text := zaiResp.Choices[0].Message.Content

	// Extract JSON from markdown code blocks if present
	text = ExtractJSONFromMarkdown(text)

	return text, nil
}
