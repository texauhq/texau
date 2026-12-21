package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type task10OpenRouterTransport func(*http.Request) (*http.Response, error)

func (f task10OpenRouterTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestTask10OpenRouterScrubsErrors(t *testing.T) {
	const detail = "request failed fixture-key Bearer fixture-bearer https://example.invalid/?access_token=fixture-query"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"` + detail + `"}}`))
	}))
	defer server.Close()

	cases := map[string]Provider{
		"HTTP": NewOpenRouterProviderWithConfig(server.URL, server.Client()),
		"transport": NewOpenRouterProviderWithConfig("https://example.invalid", &http.Client{Transport: task10OpenRouterTransport(func(*http.Request) (*http.Response, error) {
			return nil, errors.New(detail)
		})}),
	}
	for name, provider := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := provider.Call(context.Background(), &ProviderRequest{APIKey: "fixture-key", UserPrompt: "test", ModelKey: "test/model"})
			if err == nil {
				t.Fatal("expected an upstream error")
			}
			for _, secret := range []string{"fixture-key", "fixture-bearer", "fixture-query"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error includes fixture %s", secret)
				}
			}
		})
	}
}
