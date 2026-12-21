package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewPerplexityProvider(t *testing.T) {
	provider := NewPerplexityProvider()
	if provider == nil {
		t.Fatal("NewPerplexityProvider() returned nil")
	}
	if provider.GetProviderName() != "perplexity" {
		t.Errorf("GetProviderName() = %q, want %q", provider.GetProviderName(), "perplexity")
	}
}

func TestPerplexityProvider_ValidateConfig(t *testing.T) {
	provider := NewPerplexityProvider()

	tests := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
	}{
		{name: "valid sonar model", config: &ModelConfig{Provider: "perplexity", ModelKey: "sonar"}, wantErr: false},
		{name: "valid anthropic model", config: &ModelConfig{Provider: "perplexity", ModelKey: "anthropic/claude-sonnet-4-5"}, wantErr: false},
		{name: "valid openai model", config: &ModelConfig{Provider: "perplexity", ModelKey: "openai/gpt-5.2"}, wantErr: false},
		{name: "wrong provider", config: &ModelConfig{Provider: "openai", ModelKey: "sonar"}, wantErr: true},
		{name: "empty model key", config: &ModelConfig{Provider: "perplexity", ModelKey: ""}, wantErr: true},
		{name: "invalid model key", config: &ModelConfig{Provider: "perplexity", ModelKey: "invalid"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := provider.ValidateConfig(tt.config)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPerplexityProvider_Call_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("path = %q, want %q", r.URL.Path, "/v1/responses")
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("expected Bearer test-key, got %s", r.Header.Get("Authorization"))
		}

		var reqBody perplexityRequest
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if reqBody.Model != "sonar" {
			t.Errorf("expected model sonar, got %s", reqBody.Model)
		}
		if reqBody.Input != "What is 2+2?" {
			t.Errorf("expected input user prompt, got %q", reqBody.Input)
		}
		if reqBody.Instructions != "You are a helpful assistant" {
			t.Errorf("expected instructions from system prompt, got %q", reqBody.Instructions)
		}

		resp := map[string]any{
			"id":     "resp_1",
			"model":  "sonar",
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"content": []map[string]any{
						{
							"type": "output_text",
							"text": "Test response content",
							"annotations": []map[string]any{
								{"type": "citation", "url": "https://example.com/a"},
							},
						},
					},
				},
			},
			"usage": map[string]any{
				"input_tokens":  10,
				"output_tokens": 5,
				"total_tokens":  15,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{
		SystemPrompt:    "You are a helpful assistant",
		UserPrompt:      "What is 2+2?",
		MaxOutputTokens: 1000,
		OutputType:      "text",
		APIKey:          "test-key",
		ModelKey:        "sonar",
	}

	resp, err := provider.Call(t.Context(), req)
	if err != nil {
		t.Fatalf("Call() unexpected error: %v", err)
	}
	if resp.Content != "Test response content" {
		t.Errorf("Content = %q, want %q", resp.Content, "Test response content")
	}
	if resp.TokensUsed != 15 || resp.InputTokens != 10 || resp.OutputTokens != 5 {
		t.Errorf("unexpected token usage: %+v", resp)
	}
	if resp.FinishReason != "completed" {
		t.Errorf("FinishReason = %q, want %q", resp.FinishReason, "completed")
	}
	if len(resp.Citations) != 1 || resp.Citations[0] != "https://example.com/a" {
		t.Errorf("unexpected citations: %#v", resp.Citations)
	}
}

func TestPerplexityProvider_Call_WithToolsAndFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody perplexityRequest
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if len(reqBody.Tools) != 1 || reqBody.Tools[0].Type != "web_search" {
			t.Errorf("expected web_search tool, got %#v", reqBody.Tools)
		}
		if len(reqBody.Tools[0].SearchDomainFilter) != 1 || reqBody.Tools[0].SearchDomainFilter[0] != "example.com" {
			t.Errorf("unexpected search_domain_filter: %#v", reqBody.Tools[0].SearchDomainFilter)
		}
		if reqBody.Tools[0].SearchRecencyFilter != "week" {
			t.Errorf("unexpected search_recency_filter: %q", reqBody.Tools[0].SearchRecencyFilter)
		}

		resp := map[string]any{
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"content": []map[string]any{
						{"type": "output_text", "text": "web search result"},
					},
				},
			},
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{
		SystemPrompt:        "Search",
		UserPrompt:          "Latest",
		MaxOutputTokens:     100,
		OutputType:          "text",
		APIKey:              "test-key",
		ModelKey:            "sonar",
		Tools:               []ToolConfig{{Type: "web_search"}},
		SearchDomainFilter:  []string{"example.com"},
		SearchRecencyFilter: "week",
	}

	resp, err := provider.Call(t.Context(), req)
	if err != nil {
		t.Fatalf("Call() unexpected error: %v", err)
	}
	if resp.Content != "web search result" {
		t.Errorf("Content = %q, want %q", resp.Content, "web search result")
	}
}

func TestPerplexityProvider_Call_WithResponseFormat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody perplexityRequest
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if reqBody.ResponseFormat == nil || reqBody.ResponseFormat.Type != "json_schema" {
			t.Fatalf("expected json_schema response_format, got %#v", reqBody.ResponseFormat)
		}

		resp := map[string]any{
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"content": []map[string]any{
						{"type": "output_text", "text": `{"result":"structured"}`},
					},
				},
			},
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{
		SystemPrompt:    "Return JSON",
		UserPrompt:      "Get data",
		MaxOutputTokens: 100,
		OutputType:      "json",
		APIKey:          "test-key",
		ModelKey:        "sonar",
		ResponseFormat: &ResponseFormatConfig{
			Type: "json_schema",
			JSONSchema: &JSONSchemaConfig{
				Name: "test_schema",
				Schema: map[string]any{
					"type": "object",
				},
			},
		},
	}

	resp, err := provider.Call(t.Context(), req)
	if err != nil {
		t.Fatalf("Call() unexpected error: %v", err)
	}
	if resp.Content != `{"result":"structured"}` {
		t.Errorf("Content = %q, want %q", resp.Content, `{"result":"structured"}`)
	}
}

func TestPerplexityProvider_Call_APIErrorInBody_RawResponsePreserved(t *testing.T) {
	respMap := map[string]any{
		"status": "completed",
		"error": map[string]any{
			"message": "Invalid API key",
			"type":    "authentication_error",
			"code":    "invalid_api_key",
		},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(respMap)
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{
		SystemPrompt: "test",
		UserPrompt:   "test",
		APIKey:       "bad-key",
		ModelKey:     "sonar",
	}

	_, err := provider.Call(t.Context(), req)
	if err == nil {
		t.Fatal("Call() expected error for API error response, got nil")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse == "" {
		t.Error("RawResponse should be set on API error")
	}
}

func TestPerplexityProvider_Call_HTTPErrorStatus_RawResponsePreserved(t *testing.T) {
	rawBody := `{"error":{"message":"rate limit exceeded","type":"rate_limit_error","code":"rate_limit_exceeded"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "sonar", APIKey: "key"}

	_, err := provider.Call(t.Context(), req)
	if err == nil {
		t.Fatal("expected error for 429 status")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
	if pe.Message == "" {
		t.Error("Message should not be empty")
	}
}

func TestPerplexityProvider_Call_FailedStatus_RawResponsePreserved(t *testing.T) {
	rawBody := `{"status":"failed","output":[],"usage":{"input_tokens":0,"output_tokens":0,"total_tokens":0}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "sonar", APIKey: "key"}

	_, err := provider.Call(t.Context(), req)
	if err == nil {
		t.Fatal("expected error for failed status")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
}

func TestPerplexityProvider_Call_EmptyContent_RawResponsePreserved(t *testing.T) {
	rawBody := `{"status":"completed","output":[{"type":"message","content":[]}],"usage":{"input_tokens":1,"output_tokens":0,"total_tokens":1}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "sonar", APIKey: "key"}

	_, err := provider.Call(t.Context(), req)
	if err == nil {
		t.Fatal("expected error for empty content")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
}

func TestPerplexityProvider_Call_InvalidJSON_RawResponsePreserved(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not valid json"))
	}))
	defer server.Close()

	provider := &PerplexityProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}

	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "sonar", APIKey: "key"}

	_, err := provider.Call(t.Context(), req)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != "not valid json" {
		t.Errorf("RawResponse = %q, want 'not valid json'", pe.RawResponse)
	}
}

func TestPerplexityProvider_Call_UseWebSearch_FallbackAddsWebSearchTool(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody perplexityRequest
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		hasWebSearch := false
		for _, tool := range reqBody.Tools {
			if tool.Type == "web_search" {
				hasWebSearch = true
			}
		}
		if !hasWebSearch {
			t.Error("expected web_search tool when UseWebSearch=true")
		}
		resp := map[string]any{
			"status": "completed",
			"output": []map[string]any{
				{"type": "message", "content": []map[string]any{
					{"type": "output_text", "text": "result"},
				}},
			},
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	provider := &PerplexityProvider{httpClient: server.Client(), baseURL: server.URL}
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "sonar", APIKey: "key", UseWebSearch: true}

	resp, err := provider.Call(t.Context(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "result" {
		t.Errorf("Content = %q", resp.Content)
	}
}

func TestPerplexityProvider_Call_FallbackJSONFormat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody perplexityRequest
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		if reqBody.ResponseFormat == nil || reqBody.ResponseFormat.Type != "json_schema" {
			t.Errorf("expected json_schema fallback when OutputType=json, got %v", reqBody.ResponseFormat)
		}
		resp := map[string]any{
			"status": "completed",
			"output": []map[string]any{
				{"type": "message", "content": []map[string]any{
					{"type": "output_text", "text": `{"ok":true}`},
				}},
			},
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	provider := &PerplexityProvider{httpClient: server.Client(), baseURL: server.URL}
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "sonar", APIKey: "key", OutputType: "json"}

	resp, err := provider.Call(t.Context(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != `{"ok":true}` {
		t.Errorf("Content = %q", resp.Content)
	}
}

func TestPerplexityProvider_Call_DedupsCitations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"content": []map[string]any{
						{
							"type": "output_text",
							"text": "result",
							"annotations": []map[string]any{
								{"type": "citation", "url": "https://example.com"},
								{"type": "citation", "url": "https://example.com"}, // duplicate
								{"type": "citation", "url": "https://other.com"},
							},
						},
					},
				},
			},
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	provider := &PerplexityProvider{httpClient: server.Client(), baseURL: server.URL}
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "sonar", APIKey: "key"}

	resp, err := provider.Call(t.Context(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Citations) != 2 {
		t.Errorf("expected 2 deduplicated citations, got %d: %v", len(resp.Citations), resp.Citations)
	}
}

func TestPerplexityProvider_ImplementsInterface(t *testing.T) {
	var _ Provider = (*PerplexityProvider)(nil)
}
