package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenRouterProvider_FactoryAndMetadata(t *testing.T) {
	factory := NewProviderFactory()
	provider, err := factory.GetProvider("openrouter")
	if err != nil {
		t.Fatalf("NewProviderFactory().GetProvider(\"openrouter\") error = %v", err)
	}
	if provider == nil {
		t.Fatal("NewProviderFactory().GetProvider(\"openrouter\") returned nil")
	}
	if got := provider.GetProviderName(); got != "openrouter" {
		t.Errorf("GetProviderName() = %q, want %q", got, "openrouter")
	}
}

func TestOpenRouterProvider_ValidateConfig(t *testing.T) {
	provider := NewOpenRouterProvider()

	tests := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
	}{
		{
			name:    "valid openrouter config",
			config:  &ModelConfig{Provider: "openrouter", ModelKey: "openai/gpt-4o-mini"},
			wantErr: false,
		},
		{
			name:    "valid anthropic model on openrouter",
			config:  &ModelConfig{Provider: "openrouter", ModelKey: "anthropic/claude-3.5-sonnet"},
			wantErr: false,
		},
		{
			name:    "wrong provider",
			config:  &ModelConfig{Provider: "openai", ModelKey: "openai/gpt-4o-mini"},
			wantErr: true,
		},
		{
			name:    "empty model key",
			config:  &ModelConfig{Provider: "openrouter", ModelKey: ""},
			wantErr: true,
		},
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

func TestOpenRouterProvider_Call_Success(t *testing.T) {
	var capturedPath string
	var capturedAuth string
	var capturedReferer string
	var capturedTitle string
	var capturedBody openRouterRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedAuth = r.Header.Get("Authorization")
		capturedReferer = r.Header.Get("HTTP-Referer")
		capturedTitle = r.Header.Get("X-Title")
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "gen-123",
			"object":  "chat.completion",
			"created": 1730000000,
			"model":   "openai/gpt-4o-mini",
			"choices": []map[string]any{
				{
					"index": 0,
					"message": map[string]any{
						"role":    "assistant",
						"content": "LOWER({{email}})",
					},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{
				"prompt_tokens":     18,
				"completion_tokens": 7,
				"total_tokens":      25,
			},
		})
	}))
	defer server.Close()

	provider := NewOpenRouterProviderWithConfig(server.URL, server.Client())
	resp, err := provider.Call(context.Background(), &ProviderRequest{
		SystemPrompt:    "You generate formulas",
		UserPrompt:      "Lowercase the email column",
		Temperature:     0.2,
		MaxOutputTokens: 300,
		OutputType:      "text",
		APIKey:          "sk-or-test-key",
		ModelKey:        "openai/gpt-4o-mini",
	})
	if err != nil {
		t.Fatalf("Call() unexpected error: %v", err)
	}

	if capturedPath != "/chat/completions" {
		t.Errorf("request path = %q, want %q", capturedPath, "/chat/completions")
	}
	if capturedAuth != "Bearer sk-or-test-key" {
		t.Errorf("Authorization = %q, want %q", capturedAuth, "Bearer sk-or-test-key")
	}
	if capturedReferer == "" {
		t.Error("expected non-empty HTTP-Referer header")
	}
	if capturedTitle == "" {
		t.Error("expected non-empty X-Title header")
	}
	if capturedBody.Model != "openai/gpt-4o-mini" {
		t.Errorf("request model = %q, want %q", capturedBody.Model, "openai/gpt-4o-mini")
	}
	if len(capturedBody.Messages) != 2 {
		t.Fatalf("request messages len = %d, want 2", len(capturedBody.Messages))
	}
	if capturedBody.Messages[0].Role != "system" || capturedBody.Messages[1].Role != "user" {
		t.Errorf("unexpected messages roles: %+v", capturedBody.Messages)
	}
	if resp.Content != "LOWER({{email}})" {
		t.Errorf("Content = %q, want %q", resp.Content, "LOWER({{email}})")
	}
	if resp.TokensUsed != 25 || resp.InputTokens != 18 || resp.OutputTokens != 7 {
		t.Errorf("unexpected token usage: %+v", resp)
	}
	if resp.FinishReason != "stop" {
		t.Errorf("FinishReason = %q, want %q", resp.FinishReason, "stop")
	}
}

func TestOpenRouterProvider_Call_NumericErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"No auth credentials found","code":401}}`))
	}))
	defer server.Close()

	provider := NewOpenRouterProviderWithConfig(server.URL, server.Client())
	_, err := provider.Call(context.Background(), &ProviderRequest{
		UserPrompt: "hi",
		APIKey:     "bad-key",
		ModelKey:   "openai/gpt-4o-mini",
	})
	if err == nil {
		t.Fatal("expected error for 401 response, got nil")
	}
}
