package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// helpers

func openAISuccessBody(content string) map[string]any {
	return map[string]any{
		"id":    "chatcmpl-1",
		"model": "gpt-4o",
		"choices": []map[string]any{
			{
				"index": 0,
				"message": map[string]any{
					"role":    "assistant",
					"content": content,
				},
				"finish_reason": "stop",
			},
		},
		"usage": map[string]any{
			"prompt_tokens":     10,
			"completion_tokens": 5,
			"total_tokens":      15,
		},
	}
}

func openAIResponsesSuccessBody(content string) map[string]any {
	return map[string]any{
		"id":    "resp-1",
		"model": "gpt-4o",
		"output": []map[string]any{
			{
				"type": "message",
				"content": []map[string]any{
					{"type": "text", "text": content},
				},
			},
		},
		"usage": map[string]any{
			"input_tokens":  10,
			"output_tokens": 5,
			"total_tokens":  15,
		},
	}
}

func newOpenAITestProvider(server *httptest.Server) *OpenAIProvider {
	return &OpenAIProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}
}

// ─── Chat Completions API ────────────────────────────────────────────────────

func TestOpenAIProvider_Call_ChatCompletions_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected auth header: %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(openAISuccessBody("Hello!"))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{
		SystemPrompt:    "You are helpful",
		UserPrompt:      "Say hello",
		ModelKey:        "gpt-4o",
		APIKey:          "test-key",
		MaxOutputTokens: 100,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Hello!" {
		t.Errorf("Content = %q, want %q", resp.Content, "Hello!")
	}
	if resp.TokensUsed != 15 || resp.InputTokens != 10 || resp.OutputTokens != 5 {
		t.Errorf("unexpected tokens: used=%d in=%d out=%d", resp.TokensUsed, resp.InputTokens, resp.OutputTokens)
	}
	if resp.FinishReason != "stop" {
		t.Errorf("FinishReason = %q, want stop", resp.FinishReason)
	}
	if resp.RawResponse == "" {
		t.Error("RawResponse should not be empty on success")
	}
	if resp.CachedResponse {
		t.Error("CachedResponse should be false")
	}
}

func TestOpenAIProvider_Call_ChatCompletions_JSONOutputFormat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body openAIRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.ResponseFormat == nil || body.ResponseFormat.Type != "json_object" {
			t.Errorf("expected json_object response_format, got %v", body.ResponseFormat)
		}
		_ = json.NewEncoder(w).Encode(openAISuccessBody(`{"key":"value"}`))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{
		UserPrompt:      "return json",
		ModelKey:        "gpt-4o",
		APIKey:          "test-key",
		MaxOutputTokens: 100,
		OutputType:      "json",
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != `{"key":"value"}` {
		t.Errorf("Content = %q", resp.Content)
	}
}

func TestOpenAIProvider_Call_ChatCompletions_APIErrorInBody(t *testing.T) {
	rawBody := `{"error":{"message":"invalid api key","type":"auth_error","code":"invalid_api_key"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK) // some providers return 200 with error body
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "bad"}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
	if !strings.Contains(pe.Message, "invalid api key") {
		t.Errorf("Message = %q, should contain 'invalid api key'", pe.Message)
	}
}

func TestOpenAIProvider_Call_ChatCompletions_NonOKStatus(t *testing.T) {
	rawBody := `{"error":{"message":"rate limit exceeded","type":"rate_limit","code":"429"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No error field in parsed struct — triggers status code path
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "key"}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse == "" {
		t.Error("RawResponse should be set on non-200 error")
	}
	if !strings.Contains(pe.Message, "429") {
		t.Errorf("Message = %q, should mention status 429", pe.Message)
	}
}

func TestOpenAIProvider_Call_ChatCompletions_NoChoices(t *testing.T) {
	rawBody := `{"id":"x","model":"gpt-4o","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":0,"total_tokens":1}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "key"}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for empty choices")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
	if !strings.Contains(pe.Message, "no choices") {
		t.Errorf("Message = %q, should contain 'no choices'", pe.Message)
	}
}

func TestOpenAIProvider_Call_ChatCompletions_InvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "key"}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != "not json" {
		t.Errorf("RawResponse = %q, want 'not json'", pe.RawResponse)
	}
}

// ─── Responses API (web search) ──────────────────────────────────────────────

func TestOpenAIProvider_Call_ResponsesAPI_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(openAIResponsesSuccessBody("web answer"))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{
		UserPrompt:   "latest news",
		ModelKey:     "gpt-4o",
		APIKey:       "test-key",
		UseWebSearch: true,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "web answer" {
		t.Errorf("Content = %q, want 'web answer'", resp.Content)
	}
	if resp.RawResponse == "" {
		t.Error("RawResponse should not be empty on success")
	}
}

func TestOpenAIProvider_Call_ResponsesAPI_APIError(t *testing.T) {
	rawBody := `{"error":{"message":"quota exceeded","type":"quota_error","code":"quota"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "key", UseWebSearch: true}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q", pe.RawResponse)
	}
	if !strings.Contains(pe.Message, "quota exceeded") {
		t.Errorf("Message = %q", pe.Message)
	}
}

func TestOpenAIProvider_Call_ResponsesAPI_EmptyContent(t *testing.T) {
	rawBody := `{"id":"x","model":"gpt-4o","output":[{"type":"web_search_call"}],"usage":{"input_tokens":1,"output_tokens":0,"total_tokens":1}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "key", UseWebSearch: true}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for empty content")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q", pe.RawResponse)
	}
	if !strings.Contains(pe.Message, "empty content") {
		t.Errorf("Message = %q, should contain 'empty content'", pe.Message)
	}
}

func TestOpenAIProvider_Call_ResponsesAPI_NonOKStatus(t *testing.T) {
	rawBody := `{"error":{"message":"server error","type":"server_error","code":"500"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "key", UseWebSearch: true}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse == "" {
		t.Error("RawResponse should be set")
	}
}

// ─── Web search model gating ─────────────────────────────────────────────────

func TestOpenAIProvider_Call_WebSearch_OlderModelFallsBackToChatAPI(t *testing.T) {
	calledPath := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calledPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(openAISuccessBody("fallback response"))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{
		UserPrompt:   "hi",
		ModelKey:     "gpt-3.5-turbo", // older model — no web search support
		APIKey:       "key",
		UseWebSearch: true,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calledPath != "/chat/completions" {
		t.Errorf("expected /chat/completions, got %s", calledPath)
	}
	if resp.Content != "fallback response" {
		t.Errorf("Content = %q", resp.Content)
	}
}

func TestOpenAIProvider_Call_WebSearch_Gpt4oUsesResponsesAPI(t *testing.T) {
	calledPath := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calledPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(openAIResponsesSuccessBody("web result"))
	}))
	defer server.Close()

	provider := newOpenAITestProvider(server)
	req := &ProviderRequest{
		UserPrompt:   "latest news",
		ModelKey:     "gpt-4o",
		APIKey:       "key",
		UseWebSearch: true,
	}

	_, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calledPath != "/responses" {
		t.Errorf("expected /responses, got %s", calledPath)
	}
}

// ─── ValidateConfig ───────────────────────────────────────────────────────────

func TestOpenAIProvider_ValidateConfig_AllCases(t *testing.T) {
	p := NewOpenAIProvider()
	cases := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
	}{
		{"valid gpt-4", &ModelConfig{Provider: "openai", ModelKey: "gpt-4"}, false},
		{"valid o1", &ModelConfig{Provider: "openai", ModelKey: "o1-mini"}, false},
		{"valid o3", &ModelConfig{Provider: "openai", ModelKey: "o3-mini"}, false},
		{"wrong provider", &ModelConfig{Provider: "anthropic", ModelKey: "gpt-4"}, true},
		{"empty model", &ModelConfig{Provider: "openai", ModelKey: ""}, true},
		{"invalid model", &ModelConfig{Provider: "openai", ModelKey: "claude-3"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := p.ValidateConfig(tc.config)
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidateConfig() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestOpenAIProvider_GetProviderName(t *testing.T) {
	if NewOpenAIProvider().GetProviderName() != "openai" {
		t.Error("expected provider name 'openai'")
	}
}

func TestOpenAIProvider_ImplementsInterface(t *testing.T) {
	var _ Provider = (*OpenAIProvider)(nil)
}
