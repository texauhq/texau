package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenRouterProvider_FactoryAndMetadata(t *testing.T) {
	factory := NewProviderFactory()
	provider, err := factory.GetProvider("openrouter")
	if err != nil {
		t.Fatalf("GetProvider(\"openrouter\") error = %v", err)
	}
	if provider.GetProviderName() != "openrouter" {
		t.Errorf("GetProviderName() = %q, want %q", provider.GetProviderName(), "openrouter")
	}
}

func TestOpenRouterProvider_Call_Success(t *testing.T) {
	var capturedAuth, capturedReferer, capturedTitle string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q, want /chat/completions", r.URL.Path)
		}
		capturedAuth = r.Header.Get("Authorization")
		capturedReferer = r.Header.Get("HTTP-Referer")
		capturedTitle = r.Header.Get("X-Title")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message":       map[string]any{"role": "assistant", "content": "ok"},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{
				"prompt_tokens":     12,
				"completion_tokens": 3,
				"total_tokens":      15,
			},
		})
	}))
	defer server.Close()

	provider := NewOpenRouterProviderWithConfig(server.URL, server.Client())
	resp, err := provider.Call(context.Background(), &ProviderRequest{
		SystemPrompt: "sys",
		UserPrompt:   "usr",
		APIKey:       "sk-or-wf",
		ModelKey:     "openai/gpt-4o-mini",
	})
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if capturedAuth != "Bearer sk-or-wf" {
		t.Errorf("Authorization = %q, want Bearer sk-or-wf", capturedAuth)
	}
	if capturedReferer == "" || capturedTitle == "" {
		t.Errorf("expected HTTP-Referer and X-Title headers, got %q / %q", capturedReferer, capturedTitle)
	}
	if resp.Content != "ok" || resp.TokensUsed != 15 {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestOpenRouterProvider_Call_PreservesRawResponseOnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"Invalid key","code":401}}`))
	}))
	defer server.Close()

	provider := NewOpenRouterProviderWithConfig(server.URL, server.Client())
	_, err := provider.Call(context.Background(), &ProviderRequest{
		UserPrompt: "hi",
		APIKey:     "bad",
		ModelKey:   "openai/gpt-4o-mini",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.RawResponse == "" {
		t.Errorf("expected ProviderError with RawResponse, got %T (%v)", err, err)
	}
}
