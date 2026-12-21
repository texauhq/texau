package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GeminiProvider implements the Provider interface for Google Gemini
type GeminiProvider struct {
	name       string
	httpClient *http.Client
}

// NewGeminiProvider creates a new Gemini provider
func NewGeminiProvider() Provider {
	return &GeminiProvider{
		name:       "gemini",
		httpClient: &http.Client{Timeout: 120 * time.Second},
	}
}

// GetProviderName returns the provider name
func (p *GeminiProvider) GetProviderName() string {
	return p.name
}

// ValidateConfig validates the Gemini-specific configuration
func (p *GeminiProvider) ValidateConfig(config *ModelConfig) error {
	if config.ModelKey == "" {
		return fmt.Errorf("model_key is required for Gemini provider")
	}
	if config.MaxOutputTokens <= 0 {
		return fmt.Errorf("max_output_tokens must be greater than 0")
	}
	return nil
}

// Gemini API request/response structures
type geminiRequest struct {
	Contents          []geminiContent         `json:"contents"`
	GenerationConfig  *geminiGenerationConfig `json:"generationConfig,omitempty"`
	SystemInstruction *geminiContent          `json:"systemInstruction,omitempty"`
	Tools             []geminiTool            `json:"tools,omitempty"`
}

type geminiTool struct {
	GoogleSearchRetrieval *geminiGoogleSearchRetrieval `json:"googleSearchRetrieval,omitempty"`
	GoogleSearch          *geminiGoogleSearch          `json:"googleSearch,omitempty"`
}

type geminiGoogleSearchRetrieval struct {
	DynamicRetrievalConfig *geminiDynamicRetrievalConfig `json:"dynamicRetrievalConfig,omitempty"`
}

type geminiDynamicRetrievalConfig struct {
	Mode             string  `json:"mode"`
	DynamicThreshold float64 `json:"dynamicThreshold,omitempty"`
}

type geminiGoogleSearch struct {
	DisableAttribution bool `json:"disableAttribution,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenerationConfig struct {
	Temperature      float64 `json:"temperature,omitempty"`
	MaxOutputTokens  int     `json:"maxOutputTokens,omitempty"`
	ResponseMimeType string  `json:"responseMimeType,omitempty"`
}

type geminiResponse struct {
	Candidates     []geminiCandidate     `json:"candidates"`
	UsageMetadata  *geminiUsageMetadata  `json:"usageMetadata,omitempty"`
	PromptFeedback *geminiPromptFeedback `json:"promptFeedback,omitempty"`
}

type geminiCandidate struct {
	Content      geminiContent `json:"content"`
	FinishReason string        `json:"finishReason"`
	Index        int           `json:"index"`
}

type geminiUsageMetadata struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

type geminiPromptFeedback struct {
	BlockReason string `json:"blockReason,omitempty"`
}

// Call makes an API call to Google Gemini
func (p *GeminiProvider) Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	// Build request payload
	reqPayload := geminiRequest{
		Contents: []geminiContent{
			{
				Role: "user",
				Parts: []geminiPart{
					{Text: request.UserPrompt},
				},
			},
		},
		GenerationConfig: &geminiGenerationConfig{
			Temperature:     request.Temperature,
			MaxOutputTokens: request.MaxOutputTokens,
		},
	}

	// Add system instruction if provided
	if request.SystemPrompt != "" {
		systemPrompt := request.SystemPrompt

		// Enhance system prompt for web search
		if request.UseWebSearch {
			systemPrompt += `

GROUNDING WITH GOOGLE SEARCH ENABLED:
You have access to Google Search for real-time information. When responding:

1. **Automatic Grounding**: The system will automatically retrieve relevant web results for queries requiring current information
2. **Citation**: Always cite sources from the grounded search results
3. **Accuracy**: Prioritize information from the search results over your training data when they conflict
4. **Recency**: Indicate the timeframe of information when relevant
5. **Verification**: Cross-reference multiple search results for accuracy

The search results will be provided automatically based on your response needs.`
		}

		reqPayload.SystemInstruction = &geminiContent{
			Parts: []geminiPart{
				{Text: systemPrompt},
			},
		}
	}

	// Add Google Search grounding tool if enabled
	if request.UseWebSearch {
		// Check Gemini version for appropriate tool
		if strings.Contains(strings.ToLower(request.ModelKey), "gemini-2") {
			// Gemini 2.0 uses googleSearch
			reqPayload.Tools = []geminiTool{
				{
					GoogleSearch: &geminiGoogleSearch{
						DisableAttribution: false, // Keep citations
					},
				},
			}
		} else {
			// Gemini 1.5 uses googleSearchRetrieval
			reqPayload.Tools = []geminiTool{
				{
					GoogleSearchRetrieval: &geminiGoogleSearchRetrieval{
						DynamicRetrievalConfig: &geminiDynamicRetrievalConfig{
							Mode:             "MODE_DYNAMIC",
							DynamicThreshold: 0.7, // When confidence < 0.7, search the web
						},
					},
				},
			}
		}
	}

	// Set response MIME type for JSON output
	if request.OutputType == "json" {
		reqPayload.GenerationConfig.ResponseMimeType = "application/json"
	}

	// Marshal request
	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Build API URL
	// Gemini API URL format: https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent
	// The API key goes in the x-goog-api-key header so it never appears in a URL or error text.
	apiURL := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", request.ModelKey)

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", request.APIKey)

	// Execute request
	startTime := time.Now()
	httpResp, err := p.httpClient.Do(httpReq)
	if err != nil {
		// Unwrap *url.Error so the message cannot echo the request URL, and
		// mask the key in case the transport error text contains it.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		msg := err.Error()
		if request.APIKey != "" {
			msg = strings.ReplaceAll(msg, request.APIKey, "[REDACTED]")
		}
		return nil, fmt.Errorf("failed to execute HTTP request: %s", msg)
	}
	defer func() {
		_ = httpResp.Body.Close()
	}()

	// Read response body
	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Check HTTP status
	if httpResp.StatusCode != http.StatusOK {
		return nil, newProviderError(string(respBody), "gemini API returned status %d: %s", httpResp.StatusCode, string(respBody))
	}

	// Parse response
	var geminiResp geminiResponse
	if err := json.Unmarshal(respBody, &geminiResp); err != nil {
		return nil, newProviderError(string(respBody), "failed to unmarshal response: %s", err.Error())
	}

	// Check for prompt feedback (content filtering)
	if geminiResp.PromptFeedback != nil && geminiResp.PromptFeedback.BlockReason != "" {
		return nil, newProviderError(string(respBody), "content filtered by Gemini: %s", geminiResp.PromptFeedback.BlockReason)
	}

	// Extract content from first candidate
	if len(geminiResp.Candidates) == 0 {
		return nil, newProviderError(string(respBody), "no candidates in response")
	}

	candidate := geminiResp.Candidates[0]

	// Extract text from parts
	var content string
	for _, part := range candidate.Content.Parts {
		content += part.Text
	}

	// Build response
	response := &ProviderResponse{
		Content:      content,
		FinishReason: candidate.FinishReason,
		RawResponse:  string(respBody),
	}

	// Set token usage if available
	if geminiResp.UsageMetadata != nil {
		response.InputTokens = geminiResp.UsageMetadata.PromptTokenCount
		response.OutputTokens = geminiResp.UsageMetadata.CandidatesTokenCount
		response.TokensUsed = geminiResp.UsageMetadata.TotalTokenCount
	}

	duration := time.Since(startTime)
	_ = duration // For logging if needed

	return response, nil
}
