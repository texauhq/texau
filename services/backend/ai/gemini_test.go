package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type geminiRoundTripper func(*http.Request) (*http.Response, error)

func (f geminiRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGeminiKeyInHeaderNotURL(t *testing.T) {
	const key = "AIza-SECRET-key"
	var gotURL, gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL, gotHeader = r.URL.String(), r.Header.Get("x-goog-api-key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"hi"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"totalTokenCount":2}}`))
	}))
	defer srv.Close()
	p := &GeminiProvider{name: "gemini", httpClient: &http.Client{Transport: geminiRoundTripper(func(r *http.Request) (*http.Response, error) {
		r2 := r.Clone(r.Context())
		r2.URL.Scheme, r2.URL.Host = "http", strings.TrimPrefix(srv.URL, "http://")
		return http.DefaultTransport.RoundTrip(r2)
	})}}
	if _, err := p.Call(context.Background(), &ProviderRequest{UserPrompt: "hi", ModelKey: "gemini-pro", APIKey: key, MaxOutputTokens: 10}); err != nil {
		t.Fatal(err)
	}
	if gotHeader != key {
		t.Errorf("x-goog-api-key = %q, want the key", gotHeader)
	}
	if strings.Contains(gotURL, key) || strings.Contains(gotURL, "key=") {
		t.Errorf("key leaked into URL: %s", gotURL)
	}
}

func TestGeminiErrorNeverContainsKey(t *testing.T) {
	const key = "AIza-SECRET-key"
	p := &GeminiProvider{name: "gemini", httpClient: &http.Client{Transport: geminiRoundTripper(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("dial failed for " + r.URL.String() + " with " + r.Header.Get("x-goog-api-key"))
	})}}
	_, err := p.Call(context.Background(), &ProviderRequest{UserPrompt: "hi", ModelKey: "gemini-pro", APIKey: key})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), key) {
		t.Errorf("error leaks key: %v", err)
	}
}
