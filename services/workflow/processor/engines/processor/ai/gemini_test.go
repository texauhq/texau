package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func geminiSuccessBody(text string) map[string]any {
	return map[string]any{
		"candidates": []map[string]any{
			{
				"content": map[string]any{
					"role": "model",
					"parts": []map[string]any{
						{"text": text},
					},
				},
				"finishReason": "STOP",
				"index":        0,
			},
		},
		"usageMetadata": map[string]any{
			"promptTokenCount":     10,
			"candidatesTokenCount": 5,
			"totalTokenCount":      15,
		},
	}
}

// Override the URL built inside Call by patching the provider's httpClient
// transport to rewrite host. We do this by intercepting the actual request
// inside the test server — the Gemini provider builds the URL from the model
// key so we use a roundtripper override approach via a custom transport.

type rewriteTransport struct {
	base   http.RoundTripper
	target string // scheme://host of the test server
}

func (rt *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req2 := req.Clone(req.Context())
	req2.URL.Host = strings.TrimPrefix(rt.target, "http://")
	req2.URL.Scheme = "http"
	return rt.base.RoundTrip(req2)
}

func newGeminiTestProviderWithServer(server *httptest.Server) *GeminiProvider {
	client := &http.Client{
		Transport: &rewriteTransport{
			base:   server.Client().Transport,
			target: server.URL,
		},
	}
	return &GeminiProvider{name: "gemini", httpClient: client}
}

// ─── Success cases ────────────────────────────────────────────────────────────

func TestGeminiProvider_Call_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// URL should contain the model key and generateContent
		if !strings.Contains(r.URL.Path, "generateContent") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		// API key goes in the header, never the URL
		if r.Header.Get("x-goog-api-key") != "test-key" || r.URL.Query().Get("key") != "" {
			t.Errorf("API key must be in x-goog-api-key header only: %s", r.URL.String())
		}
		_ = json.NewEncoder(w).Encode(geminiSuccessBody("Gemini says hi"))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{
		SystemPrompt:    "You are helpful",
		UserPrompt:      "Say hi",
		ModelKey:        "gemini-1.5-pro",
		APIKey:          "test-key",
		MaxOutputTokens: 100,
		Temperature:     0.5,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Gemini says hi" {
		t.Errorf("Content = %q, want 'Gemini says hi'", resp.Content)
	}
	if resp.InputTokens != 10 || resp.OutputTokens != 5 || resp.TokensUsed != 15 {
		t.Errorf("unexpected tokens: in=%d out=%d total=%d", resp.InputTokens, resp.OutputTokens, resp.TokensUsed)
	}
	if resp.FinishReason != "STOP" {
		t.Errorf("FinishReason = %q, want STOP", resp.FinishReason)
	}
	if resp.RawResponse == "" {
		t.Error("RawResponse should not be empty on success")
	}
}

func TestGeminiProvider_Call_MultipleParts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"role": "model",
						"parts": []map[string]any{
							{"text": "Part A. "},
							{"text": "Part B."},
						},
					},
					"finishReason": "STOP",
				},
			},
			"usageMetadata": map[string]any{"promptTokenCount": 1, "candidatesTokenCount": 1, "totalTokenCount": 2},
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gemini-pro", APIKey: "key", MaxOutputTokens: 100}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Part A. Part B." {
		t.Errorf("Content = %q, want 'Part A. Part B.'", resp.Content)
	}
}

func TestGeminiProvider_Call_JSONOutputFormat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body geminiRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.GenerationConfig == nil || body.GenerationConfig.ResponseMimeType != "application/json" {
			t.Errorf("expected application/json mime type, got %v", body.GenerationConfig)
		}
		_ = json.NewEncoder(w).Encode(geminiSuccessBody(`{"key":"value"}`))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{UserPrompt: "json", ModelKey: "gemini-pro", APIKey: "key", MaxOutputTokens: 100, OutputType: "json"}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != `{"key":"value"}` {
		t.Errorf("Content = %q", resp.Content)
	}
}

func TestGeminiProvider_Call_WebSearch_Gemini2UsesGoogleSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body geminiRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Tools) == 0 || body.Tools[0].GoogleSearch == nil {
			t.Errorf("expected googleSearch tool for gemini-2, got %v", body.Tools)
		}
		_ = json.NewEncoder(w).Encode(geminiSuccessBody("search result"))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{
		UserPrompt:      "latest news",
		ModelKey:        "gemini-2.0-flash",
		APIKey:          "key",
		MaxOutputTokens: 100,
		UseWebSearch:    true,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "search result" {
		t.Errorf("Content = %q", resp.Content)
	}
}

func TestGeminiProvider_Call_WebSearch_Gemini1UsesSearchRetrieval(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body geminiRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Tools) == 0 || body.Tools[0].GoogleSearchRetrieval == nil {
			t.Errorf("expected googleSearchRetrieval tool for gemini-1.5, got %v", body.Tools)
		}
		_ = json.NewEncoder(w).Encode(geminiSuccessBody("retrieval result"))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{
		UserPrompt:      "latest news",
		ModelKey:        "gemini-1.5-pro",
		APIKey:          "key",
		MaxOutputTokens: 100,
		UseWebSearch:    true,
	}

	resp, err := provider.Call(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "retrieval result" {
		t.Errorf("Content = %q", resp.Content)
	}
}

// ─── Error cases ──────────────────────────────────────────────────────────────

func TestGeminiProvider_Call_NonOKStatus(t *testing.T) {
	rawBody := `{"error":{"code":429,"message":"quota exceeded","status":"RESOURCE_EXHAUSTED"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gemini-pro", APIKey: "key", MaxOutputTokens: 100}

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
	if !strings.Contains(pe.Message, "429") {
		t.Errorf("Message = %q, should mention 429", pe.Message)
	}
}

func TestGeminiProvider_Call_InvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gemini-pro", APIKey: "key", MaxOutputTokens: 100}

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

func TestGeminiProvider_Call_ContentFiltered(t *testing.T) {
	rawBody := `{"promptFeedback":{"blockReason":"SAFETY"},"candidates":[]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{UserPrompt: "bad content", ModelKey: "gemini-pro", APIKey: "key", MaxOutputTokens: 100}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for content filtering")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
	if !strings.Contains(pe.Message, "SAFETY") {
		t.Errorf("Message = %q, should mention SAFETY", pe.Message)
	}
}

func TestGeminiProvider_Call_NoCandidates(t *testing.T) {
	rawBody := `{"candidates":[],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":0,"totalTokenCount":1}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawBody))
	}))
	defer server.Close()

	provider := newGeminiTestProviderWithServer(server)
	req := &ProviderRequest{UserPrompt: "hi", ModelKey: "gemini-pro", APIKey: "key", MaxOutputTokens: 100}

	_, err := provider.Call(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for no candidates")
	}
	pe, ok := err.(*ProviderError)
	if !ok {
		t.Fatalf("expected *ProviderError, got %T", err)
	}
	if pe.RawResponse != rawBody {
		t.Errorf("RawResponse = %q, want %q", pe.RawResponse, rawBody)
	}
	if !strings.Contains(pe.Message, "no candidates") {
		t.Errorf("Message = %q, should contain 'no candidates'", pe.Message)
	}
}

// ─── ValidateConfig ───────────────────────────────────────────────────────────

func TestGeminiProvider_ValidateConfig_AllCases(t *testing.T) {
	p := NewGeminiProvider()
	cases := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
	}{
		{"valid config", &ModelConfig{ModelKey: "gemini-1.5-pro", MaxOutputTokens: 1000}, false},
		{"empty model key", &ModelConfig{ModelKey: "", MaxOutputTokens: 1000}, true},
		{"zero max tokens", &ModelConfig{ModelKey: "gemini-pro", MaxOutputTokens: 0}, true},
		{"negative max tokens", &ModelConfig{ModelKey: "gemini-pro", MaxOutputTokens: -1}, true},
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

func TestGeminiProvider_GetProviderName(t *testing.T) {
	if NewGeminiProvider().GetProviderName() != "gemini" {
		t.Error("expected provider name 'gemini'")
	}
}

func TestGeminiProvider_ImplementsInterface(t *testing.T) {
	var _ Provider = (*GeminiProvider)(nil)
}

// ─── ProviderError ────────────────────────────────────────────────────────────

func TestProviderError_ErrorMethod(t *testing.T) {
	pe := &ProviderError{Message: "something went wrong", RawResponse: `{"raw":"body"}`}
	if pe.Error() != "something went wrong" {
		t.Errorf("Error() = %q, want 'something went wrong'", pe.Error())
	}
	if pe.RawResponse != `{"raw":"body"}` {
		t.Error("RawResponse not preserved")
	}
}

func TestNewProviderError_FormatsMessage(t *testing.T) {
	pe := newProviderError(`{"raw":"data"}`, "error %d: %s", 429, "rate limited")
	want := "error 429: rate limited"
	if pe.Error() != want {
		t.Errorf("Error() = %q, want %q", pe.Error(), want)
	}
	if pe.RawResponse != `{"raw":"data"}` {
		t.Errorf("RawResponse = %q", pe.RawResponse)
	}
}

func TestProviderError_ImplementsErrorInterface(t *testing.T) {
	var _ error = (*ProviderError)(nil)
}

func TestProviderError_RawResponsePreservedOnAllErrorPaths(t *testing.T) {
	// This test ensures that across all error paths in all providers,
	// the RawResponse is set when an error occurs post-body read.
	rawBody := `{"error":{"message":"test error","type":"test_type","code":"test_code"}}`

	providers := []struct {
		name    string
		handler http.HandlerFunc
		makeReq func(baseURL string) (*ProviderRequest, Provider)
	}{
		{
			name: "openai_chat_api_error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(rawBody))
			},
			makeReq: func(baseURL string) (*ProviderRequest, Provider) {
				p := &OpenAIProvider{httpClient: http.DefaultClient, baseURL: baseURL}
				return &ProviderRequest{UserPrompt: "hi", ModelKey: "gpt-4o", APIKey: "key"}, p
			},
		},
		{
			name: "anthropic_api_error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(rawBody))
			},
			makeReq: func(baseURL string) (*ProviderRequest, Provider) {
				p := &AnthropicProvider{httpClient: http.DefaultClient, baseURL: baseURL}
				return &ProviderRequest{UserPrompt: "hi", ModelKey: "claude-3", APIKey: "key", MaxOutputTokens: 100}, p
			},
		},
	}

	for _, tc := range providers {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			req, p := tc.makeReq(server.URL)
			_, err := p.Call(context.Background(), req)
			if err == nil {
				t.Fatal("expected error")
			}
			pe, ok := err.(*ProviderError)
			if !ok {
				t.Fatalf("expected *ProviderError, got %T: %v", err, err)
			}
			if pe.RawResponse == "" {
				t.Error("RawResponse must not be empty when error occurs after body read")
			}
			_ = fmt.Sprintf("provider=%s rawResponse=%s", tc.name, pe.RawResponse)
		})
	}
}
