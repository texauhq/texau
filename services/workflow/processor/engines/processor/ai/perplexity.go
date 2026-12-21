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

// PerplexityProvider implements the Perplexity Responses API.
// Supports both Sonar models and Agent API models (Anthropic, OpenAI, Google, xAI).
type PerplexityProvider struct {
	httpClient *http.Client
	baseURL    string
}

const defaultPerplexityBaseURL = "https://api.perplexity.ai"

// NewPerplexityProvider creates a new Perplexity provider.
func NewPerplexityProvider() Provider {
	return &PerplexityProvider{
		httpClient: &http.Client{
			// 5 minute timeout to accommodate sonar-deep-research which can take 3-5 minutes.
			Timeout: 5 * time.Minute,
		},
		baseURL: defaultPerplexityBaseURL,
	}
}

// NewPerplexityProviderWithConfig creates a Perplexity provider with custom baseURL and HTTP client.
func NewPerplexityProviderWithConfig(baseURL string, httpClient *http.Client) Provider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultPerplexityBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Minute}
	}
	return &PerplexityProvider{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(baseURL, "/"),
	}
}

// Perplexity Responses API request/response structures.
type perplexityRequest struct {
	Model           string                    `json:"model"`
	Input           string                    `json:"input"`
	Instructions    string                    `json:"instructions,omitempty"`
	MaxOutputTokens int                       `json:"max_output_tokens,omitempty"`
	Tools           []perplexityTool          `json:"tools,omitempty"`
	ResponseFormat  *perplexityResponseFormat `json:"response_format,omitempty"`
}

type perplexityTool struct {
	Type                string   `json:"type"` // "web_search"
	SearchDomainFilter  []string `json:"search_domain_filter,omitempty"`
	SearchRecencyFilter string   `json:"search_recency_filter,omitempty"`
}

type perplexityResponseFormat struct {
	Type       string                          `json:"type"` // "json_schema"
	JSONSchema *perplexityJSONSchemaDefinition `json:"json_schema,omitempty"`
}

type perplexityJSONSchemaDefinition struct {
	Name   string      `json:"name"`
	Schema interface{} `json:"schema"`
}

type perplexityResponse struct {
	ID        string `json:"id"`
	Object    string `json:"object"`
	CreatedAt int64  `json:"created_at"`
	Model     string `json:"model"`
	Status    string `json:"status"`
	Output    []struct {
		Type    string `json:"type"`
		ID      string `json:"id,omitempty"`
		Role    string `json:"role,omitempty"`
		Status  string `json:"status,omitempty"`
		Content []struct {
			Type        string `json:"type"`
			Text        string `json:"text,omitempty"`
			Annotations []struct {
				Type       string `json:"type"`
				StartIndex int    `json:"start_index,omitempty"`
				EndIndex   int    `json:"end_index,omitempty"`
				URL        string `json:"url,omitempty"`
				Title      string `json:"title,omitempty"`
			} `json:"annotations,omitempty"`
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

// Call makes an API call to Perplexity.
func (p *PerplexityProvider) Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	reqPayload := perplexityRequest{
		Model:           request.ModelKey,
		Input:           request.UserPrompt,
		Instructions:    request.SystemPrompt,
		MaxOutputTokens: request.MaxOutputTokens,
	}

	// Add tools and map search filters to web_search tool options.
	if len(request.Tools) > 0 {
		for _, tool := range request.Tools {
			pt := perplexityTool{Type: tool.Type}
			if tool.Type == "web_search" {
				if len(request.SearchDomainFilter) > 0 {
					pt.SearchDomainFilter = request.SearchDomainFilter
				}
				if request.SearchRecencyFilter != "" {
					pt.SearchRecencyFilter = request.SearchRecencyFilter
				}
			}
			reqPayload.Tools = append(reqPayload.Tools, pt)
		}
	}
	// Backward-compatible toggle: ensure web_search tool is present when enabled.
	if request.UseWebSearch {
		hasWebSearch := false
		for _, tool := range reqPayload.Tools {
			if tool.Type == "web_search" {
				hasWebSearch = true
				break
			}
		}
		if !hasWebSearch {
			pt := perplexityTool{Type: "web_search"}
			if len(request.SearchDomainFilter) > 0 {
				pt.SearchDomainFilter = request.SearchDomainFilter
			}
			if request.SearchRecencyFilter != "" {
				pt.SearchRecencyFilter = request.SearchRecencyFilter
			}
			reqPayload.Tools = append(reqPayload.Tools, pt)
		}
	}

	// Add response format if specified (e.g., json_schema).
	if request.ResponseFormat != nil {
		prf := &perplexityResponseFormat{
			Type: request.ResponseFormat.Type,
		}
		if request.ResponseFormat.JSONSchema != nil {
			prf.JSONSchema = &perplexityJSONSchemaDefinition{
				Name:   request.ResponseFormat.JSONSchema.Name,
				Schema: request.ResponseFormat.JSONSchema.Schema,
			}
		}
		reqPayload.ResponseFormat = prf
	} else if strings.ToLower(request.OutputType) == "json" {
		// Fallback: Responses API requires json_schema for structured output.
		reqPayload.ResponseFormat = &perplexityResponseFormat{
			Type: "json_schema",
			JSONSchema: &perplexityJSONSchemaDefinition{
				Name: "generic_json_response",
				Schema: map[string]any{
					"type":                 "object",
					"additionalProperties": true,
				},
			},
		}
	}

	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal Perplexity request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/v1/responses", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create Perplexity request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+request.APIKey)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("perplexity API call failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read Perplexity response: %w", err)
	}

	if resp.StatusCode != 200 {
		var errResp perplexityResponse
		if json.Unmarshal(respBody, &errResp) == nil && errResp.Error != nil {
			return nil, newProviderError(string(respBody), "%s",
				perplexityFriendlyErrorMessage(resp.StatusCode, errResp.Error.Type, errResp.Error.Code))
		}
		return nil, newProviderError(string(respBody), "%s", perplexityFriendlyErrorMessage(resp.StatusCode, "", ""))
	}

	var apiResp perplexityResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, newProviderError(string(respBody), "failed to parse Perplexity response: %s", err.Error())
	}

	if apiResp.Error != nil {
		return nil, newProviderError(string(respBody), "%s", perplexityFriendlyErrorMessage(resp.StatusCode, apiResp.Error.Type, apiResp.Error.Code))
	}
	if apiResp.Status == "failed" {
		return nil, newProviderError(string(respBody), "The Perplexity AI service encountered an issue. Please try again or select a different model")
	}

	var contentBuilder strings.Builder
	citations := make([]string, 0)
	seenCitations := make(map[string]struct{})

	for _, outputItem := range apiResp.Output {
		if outputItem.Type != "message" {
			continue
		}
		for _, contentItem := range outputItem.Content {
			if contentItem.Type != "output_text" {
				continue
			}
			contentBuilder.WriteString(contentItem.Text)
			for _, ann := range contentItem.Annotations {
				if ann.Type == "citation" && ann.URL != "" {
					if _, exists := seenCitations[ann.URL]; !exists {
						seenCitations[ann.URL] = struct{}{}
						citations = append(citations, ann.URL)
					}
				}
			}
		}
	}

	content := contentBuilder.String()
	if content == "" {
		return nil, newProviderError(string(respBody), "The Perplexity AI response could not be processed. Please try again or select a different model")
	}

	return &ProviderResponse{
		Content:        content,
		TokensUsed:     apiResp.Usage.TotalTokens,
		InputTokens:    apiResp.Usage.InputTokens,
		OutputTokens:   apiResp.Usage.OutputTokens,
		FinishReason:   apiResp.Status,
		RawResponse:    string(respBody),
		CachedResponse: false,
		Citations:      citations,
	}, nil
}

// ValidateConfig validates Perplexity-specific configuration.
func (p *PerplexityProvider) ValidateConfig(config *ModelConfig) error {
	if config.Provider != "perplexity" {
		return fmt.Errorf("invalid provider: expected 'perplexity', got '%s'", config.Provider)
	}

	if config.ModelKey == "" {
		return fmt.Errorf("model_key is required for Perplexity")
	}

	validPrefixes := []string{
		"sonar",
		"anthropic/",
		"openai/",
		"google/",
		"xai/",
	}

	valid := false
	for _, prefix := range validPrefixes {
		if strings.HasPrefix(config.ModelKey, prefix) {
			valid = true
			break
		}
	}

	if !valid {
		return fmt.Errorf("invalid Perplexity model key: %s (expected sonar*, anthropic/*, openai/*, google/*, or xai/*)", config.ModelKey)
	}

	return nil
}

// GetProviderName returns the provider name.
func (p *PerplexityProvider) GetProviderName() string {
	return "perplexity"
}

func perplexityFriendlyErrorMessage(statusCode int, errorType string, errorCode string) string {
	errorType = strings.ToLower(errorType)
	errorCode = strings.ToLower(errorCode)

	switch {
	case errorType == "rate_limit_error" || errorCode == "rate_limit_exceeded" || statusCode == 429:
		return "The Perplexity AI service is currently experiencing high demand. Please try again in a few moments or select a different model"
	case errorType == "authentication_error" || errorCode == "invalid_api_key" || statusCode == 401:
		return "There's a configuration issue with the Perplexity AI service. Please contact support or try a different model"
	case errorType == "permission_error" || statusCode == 403:
		return "The Perplexity model is not accessible at the moment. Please try a different model or contact support"
	case errorType == "invalid_request" || errorType == "invalid_request_error" || statusCode == 400:
		return "Unable to process your request with Perplexity. Please review the prompt configuration or try a different model"
	case errorType == "not_found_error" || errorCode == "model_not_found" || statusCode == 404:
		return "The selected Perplexity model is not available. Please choose a different model from the list"
	case statusCode == 500 || statusCode == 502 || statusCode == 503 || statusCode == 504:
		return "The Perplexity AI service is temporarily unavailable. Please try again in a few moments or select a different model"
	default:
		return "The Perplexity AI service encountered an issue. Please try a different model or contact support"
	}
}
