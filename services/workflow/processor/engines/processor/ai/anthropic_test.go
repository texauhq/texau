package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func anthropicSuccessBody(text string) map[string]any {
	return map[string]any{
		"id":          "msg-1",
		"type":        "message",
		"role":        "assistant",
		"stop_reason": "end_turn",
		"model":       "claude-3-opus-20240229",
		"content": []map[string]any{
			{"type": "text", "text": text},
		},
		"usage": map[string]any{
			"input_tokens":  10,
			"output_tokens": 5,
		},
	}
}

func newAnthropicTestProvider(server *httptest.Server) *AnthropicProvider {
	return &AnthropicProvider{
		httpClient: server.Client(),
		baseURL:    server.URL,
	}
}

// ─── Success cases ────────────────────────────────────────────────────────────

func TestAnthropicProvider_Call_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("unexpected api key header: %s", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("missing anthropic-version header")
		}
		_ = json.NewEncoder(w).Encode(anthropicSuccessBody("Hello from Claude"))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{
		SystemPrompt:    "You are helpful",
		UserPrompt:      "Say hi",
		ModelKey:        "claude-3-opus-20240229",
		APIKey:          "test-key",
		MaxOutputTokens: 100,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Hello from Claude" {
		t.Errorf("Content = %q, want 'Hello from Claude'", resp.Content)
	}
	if resp.InputTokens != 10 || resp.OutputTokens != 5 || resp.TokensUsed != 15 {
		t.Errorf("unexpected token counts: in=%d out=%d total=%d", resp.InputTokens, resp.OutputTokens, resp.TokensUsed)
	}
	if resp.FinishReason != "end_turn" {
		t.Errorf("FinishReason = %q, want end_turn", resp.FinishReason)
	}
	if resp.RawResponse == "" {
		t.Error("RawResponse should not be empty on success")
	}
	if resp.CachedResponse {
		t.Error("CachedResponse should be false")
	}
}

func TestAnthropicProvider_Call_MultipleTextBlocks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{
			"id":          "msg-2",
			"type":        "message",
			"role":        "assistant",
			"stop_reason": "end_turn",
			"model":       "claude-3-opus-20240229",
			"content": []map[string]any{
				{"type": "text", "text": "Part one. "},
				{"type": "tool_use", "id": "tool1"}, // non-text block should be skipped
				{"type": "text", "text": "Part two."},
			},
			"usage": map[string]any{"input_tokens": 5, "output_tokens": 3},
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3-opus", APIKey: "key", MaxOutputTokens: 100}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Part one. Part two." {
		t.Errorf("Content = %q, want 'Part one. Part two.'", resp.Content)
	}
}

func TestAnthropicProvider_Call_WebSearch_SendsBetaHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("anthropic-beta") != "web-search-2025-03-05" {
			t.Errorf("missing anthropic-beta header, got: %s", r.Header.Get("anthropic-beta"))
		}
		var body anthropicRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Tools) == 0 || body.Tools[0].Type != "web_search_20250305" {
			t.Errorf("expected web_search tool in request, got %v", body.Tools)
		}
		_ = json.NewEncoder(w).Encode(anthropicSuccessBody("web result"))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{
		UserPrompt:      "latest news",
		ModelKey:        "claude-3-opus-20240229",
		APIKey:          "key",
		MaxOutputTokens: 100,
		UseWebSearch:    true,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "web result" {
		t.Errorf("Content = %q", resp.Content)
	}
}

// ─── Error cases ──────────────────────────────────────────────────────────────

func TestAnthropicProvider_Call_APIErrorInBody(t *testing.T) {
	rawBody := `{"error":{"type":"authentication_error","message":"invalid x-api-key"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3-opus", APIKey: "bad"}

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
	if !strings.Contains(pe.Message, "invalid x-api-key") {
		t.Errorf("Message = %q, should contain error message", pe.Message)
	}
}

func TestAnthropicProvider_Call_NonOKStatus(t *testing.T) {
	// Anthropic returns error details in the body even on non-200 status.
	// The error body check fires before the status code check, so the message
	// reflects the error body content rather than the HTTP status.
	rawBody := `{"error":{"type":"rate_limit_error","message":"rate limit exceeded"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3-opus", APIKey: "key"}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
	if !strings.Contains(pe.Message, "rate limit exceeded") {
		t.Errorf("Message = %q, should contain 'rate limit exceeded'", pe.Message)
	}
}

func TestAnthropicProvider_Call_NonOKStatus_NoErrorBody(t *testing.T) {
	// Valid JSON but no error field → parse succeeds, status code check fires.
	rawBody := `{"type":"error","content":[]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3-opus", APIKey: "key", MaxOutputTokens: 100}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
	if !strings.Contains(pe.Message, "500") {
		t.Errorf("Message = %q, should mention status 500", pe.Message)
	}
}

func TestAnthropicProvider_Call_NoContent(t *testing.T) {
	rawBody := `{"id":"msg-x","type":"message","role":"assistant","stop_reason":"end_turn","model":"claude-3","content":[],"usage":{"input_tokens":1,"output_tokens":0}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3-opus", APIKey: "key", MaxOutputTokens: 100}

	_, err := provider.Call(context.Background(), req)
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
	if !strings.Contains(pe.Message, "no content") {
		t.Errorf("Message = %q, should contain 'no content'", pe.Message)
	}
}

func TestAnthropicProvider_Call_InvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json at all"))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3-opus", APIKey: "key", MaxOutputTokens: 100}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != "not json at all" {
		t.Errorf("RawResponse = %q", pe.RawResponse)
	}
}

func TestAnthropicProvider_Call_ServerError(t *testing.T) {
	rawBody := `internal server error`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newAnthropicTestProvider(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3-opus", APIKey: "key", MaxOutputTokens: 100}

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

// ─── ValidateConfig ───────────────────────────────────────────────────────────

func TestAnthropicProvider_ValidateConfig_AllCases(t *testing.T) {
	p := NewAnthropicProvider()
	cases := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
	}{
		{"valid claude model", &ModelConfig{Provider: "anthropic", ModelKey: "claude-3-opus-20240229"}, false},
		{"wrong provider", &ModelConfig{Provider: "openai", ModelKey: "claude-3"}, true},
		{"empty model", &ModelConfig{Provider: "anthropic", ModelKey: ""}, true},
		{"invalid model prefix", &ModelConfig{Provider: "anthropic", ModelKey: "gpt-4"}, true},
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

func TestAnthropicProvider_GetProviderName(t *testing.T) {
	if NewAnthropicProvider().GetProviderName() != "anthropic" {
		t.Error("expected provider name 'anthropic'")
	}
}

func TestAnthropicProvider_ImplementsInterface(t *testing.T) {
	var _ Provider = (*AnthropicProvider)(nil)
}
