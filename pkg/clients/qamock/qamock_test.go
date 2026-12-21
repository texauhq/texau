package qamock

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestIsProductionAppEnv(t *testing.T) {
	prodCases := []string{"production", "PRODUCTION", "Production", "prod", "PROD", "  prod  "}
	for _, env := range prodCases {
		if !IsProductionAppEnv(env) {
			t.Errorf("IsProductionAppEnv(%q) = false, want true", env)
		}
	}

	nonProdCases := []string{"", "development", "dev", "qa", "staging", "local", "test"}
	for _, env := range nonProdCases {
		if IsProductionAppEnv(env) {
			t.Errorf("IsProductionAppEnv(%q) = true, want false", env)
		}
	}
}

func TestValidateConfig(t *testing.T) {
	if u, err := ValidateConfig("", "production"); err != nil || u != nil {
		t.Fatalf("empty mockBaseURL in production returned (%v, %v), want (nil, nil)", u, err)
	}
	if u, err := ValidateConfig("   ", "prod"); err != nil || u != nil {
		t.Fatalf("whitespace mockBaseURL in prod returned (%v, %v), want (nil, nil)", u, err)
	}

	if _, err := ValidateConfig("http://127.0.0.1:9900", "production"); err == nil {
		t.Fatal("expected error for non-empty mockBaseURL in production")
	}
	if _, err := ValidateConfig("http://127.0.0.1:9900", "PROD"); err == nil {
		t.Fatal("expected error for non-empty mockBaseURL in PROD")
	}

	invalidURLs := []string{
		"ftp://127.0.0.1:9900",
		"file:///tmp/mock",
		"127.0.0.1:9900",
		"http://bob@127.0.0.1:9900",
		"https:///missing-host",
	}
	for _, raw := range invalidURLs {
		if _, err := ValidateConfig(raw, "development"); err == nil {
			t.Errorf("ValidateConfig(%q, development) = nil error, want error", raw)
		}
	}

	parsed, err := ValidateConfig("http://127.0.0.1:9900/", "qa")
	if err != nil {
		t.Fatalf("ValidateConfig valid URL failed: %v", err)
	}
	if parsed == nil || parsed.String() != "http://127.0.0.1:9900" {
		t.Fatalf("parsed = %v, want http://127.0.0.1:9900", parsed)
	}
}

func TestParseSkipHosts(t *testing.T) {
	got := ParseSkipHosts(` api.richapi.ai , OpenRouter.AI, , "slack.com" `)
	want := []string{"api.richapi.ai", "openrouter.ai", "slack.com"}
	if len(got) != len(want) {
		t.Fatalf("len(ParseSkipHosts) = %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParseSkipHosts[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if empty := ParseSkipHosts("   "); len(empty) != 0 {
		t.Fatalf("ParseSkipHosts blank = %v, want empty", empty)
	}
}

func TestRewriteRequest(t *testing.T) {
	mockBase, err := ValidateConfig("http://127.0.0.1:9900", "development")
	if err != nil {
		t.Fatalf("ValidateConfig: %v", err)
	}
	skip := NewSkipHostSet([]string{"api.richapi.ai"})

	req, err := http.NewRequest(
		http.MethodPost,
		"https://api.hubapi.com/crm/v3/objects/contacts/1000?archived=false&limit=10",
		strings.NewReader(`{"hello":"world"}`),
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer mock-tok")

	rewrittenReq, didRewrite := RewriteRequest(req, mockBase, skip)
	if !didRewrite {
		t.Fatal("expected api.hubapi.com request to be rewritten")
	}
	wantURL := "http://127.0.0.1:9900/api.hubapi.com/crm/v3/objects/contacts/1000?archived=false&limit=10"
	if rewrittenReq.URL.String() != wantURL {
		t.Fatalf("rewritten URL = %q, want %q", rewrittenReq.URL.String(), wantURL)
	}
	if rewrittenReq.Header.Get("Authorization") != "Bearer mock-tok" {
		t.Fatalf("Authorization header lost: %q", rewrittenReq.Header.Get("Authorization"))
	}
	if req.URL.String() != "https://api.hubapi.com/crm/v3/objects/contacts/1000?archived=false&limit=10" {
		t.Fatalf("original request URL mutated: %q", req.URL.String())
	}

	// Skipped host is not rewritten.
	skipReq, _ := http.NewRequest(http.MethodPost, "https://API.RichAPI.ai/api/v1/enrich", nil)
	if _, ok := RewriteRequest(skipReq, mockBase, skip); ok {
		t.Fatal("expected skipped host API.RichAPI.ai not to be rewritten")
	}

	// Non-allowlisted / internal / metadata hosts are never rewritten.
	for _, raw := range []string{
		"http://127.0.0.1:8080/admin",
		"http://localhost:8080/internal",
		"http://169.254.169.254/latest/meta-data/",
		"https://evil.example.com/steal",
	} {
		nonAllowedReq, _ := http.NewRequest(http.MethodGet, raw, nil)
		if _, ok := RewriteRequest(nonAllowedReq, mockBase, skip); ok {
			t.Errorf("expected %q NOT to be rewritten", raw)
		}
	}
}

func TestResolveComposioBaseURL(t *testing.T) {
	if _, err := ResolveComposioBaseURL("", "http://127.0.0.1:9900", nil, "production"); err == nil {
		t.Fatal("expected error in production when QA_MOCK_PROVIDER_URL is set")
	}

	got, err := ResolveComposioBaseURL("http://custom-composio:9900/composio", "http://127.0.0.1:9900", nil, "qa")
	if err != nil || got != "http://custom-composio:9900/composio" {
		t.Fatalf("explicit override got (%q, %v)", got, err)
	}

	got, err = ResolveComposioBaseURL("", "http://127.0.0.1:9900/", nil, "qa")
	if err != nil || got != "http://127.0.0.1:9900/composio" {
		t.Fatalf("auto composio mock URL got (%q, %v)", got, err)
	}

	got, err = ResolveComposioBaseURL("", "http://127.0.0.1:9900", []string{"backend.composio.dev"}, "qa")
	if err != nil || got != "" {
		t.Fatalf("skipped backend.composio.dev got (%q, %v), want empty", got, err)
	}
}

type stubRoundTripper func(*http.Request) (*http.Response, error)

func (fn stubRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func TestNewCatalogClient_RoutingAndRedirectSafety(t *testing.T) {
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api.hubapi.com/crm/v3/objects/contacts/1000":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"1000"}`))
		case "/api.hubapi.com/redirect-private":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/api.hubapi.com/redirect-evil":
			http.Redirect(w, r, "https://evil.example.com/steal", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(mockSrv.Close)

	directErr := errors.New("blocked by direct SSRF guard")
	directCalls := 0
	directTransport := stubRoundTripper(func(r *http.Request) (*http.Response, error) {
		directCalls++
		return nil, directErr
	})
	validateDirect := func(u *url.URL) error {
		if u.Hostname() == "169.254.169.254" || u.Hostname() == "127.0.0.1" {
			return directErr
		}
		return nil
	}

	client, err := NewCatalogClient(5*time.Second, mockSrv.URL, []string{"api.richapi.ai"}, "development", directTransport, nil, validateDirect)
	if err != nil {
		t.Fatalf("NewCatalogClient: %v", err)
	}

	// 1. Allowlisted host goes to mockSrv (not directTransport).
	resp, err := client.Get("https://api.hubapi.com/crm/v3/objects/contacts/1000?archived=false")
	if err != nil {
		t.Fatalf("allowlisted Get failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != `{"id":"1000"}` || directCalls != 0 {
		t.Fatalf("unexpected response %q or directCalls %d", string(body), directCalls)
	}

	// 2. Skipped host bypasses mock and goes to directTransport.
	_, err = client.Get("https://api.richapi.ai/api/v1/usage/allowance")
	if !errors.Is(err, directErr) || directCalls != 1 {
		t.Fatalf("skipped host got (%v, directCalls=%d), want directErr", err, directCalls)
	}

	// 3. Non-allowlisted private IP goes to directTransport (blocked by SSRF guard).
	_, err = client.Get("http://127.0.0.1:8080/admin")
	if !errors.Is(err, directErr) || directCalls != 2 {
		t.Fatalf("private IP got (%v, directCalls=%d), want directErr", err, directCalls)
	}

	// 4. Redirect from allowlisted mock response to 169.254.169.254 is blocked!
	_, err = client.Get("https://api.hubapi.com/redirect-private")
	if err == nil || !errors.Is(err, directErr) {
		t.Fatalf("expected redirect to private metadata IP to be blocked with directErr, got: %v", err)
	}

	// 5. Redirect from allowlisted mock response to non-allowlisted external host is blocked!
	_, err = client.Get("https://api.hubapi.com/redirect-evil")
	if err == nil || !strings.Contains(err.Error(), "non-allowlisted host") {
		t.Fatalf("expected redirect to evil.example.com to be blocked, got: %v", err)
	}
}
