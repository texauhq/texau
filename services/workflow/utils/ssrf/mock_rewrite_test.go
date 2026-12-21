package ssrf

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMockRewriteTransport_RefusesProdAndPreservesUserSSRF(t *testing.T) {
	t.Run("refuses non-empty QA_MOCK_PROVIDER_URL in production and prod", func(t *testing.T) {
		for _, env := range []string{"production", "PRODUCTION", "prod", "  Prod "} {
			c, err := NewCatalogProviderClient(5*time.Second, "http://127.0.0.1:9900", nil, env)
			if err == nil || c != nil {
				t.Fatalf("appEnv=%q: expected (nil, error), got (%v, %v)", env, c, err)
			}
		}
	})

	t.Run("empty mockBaseURL returns direct SSRF client unchanged", func(t *testing.T) {
		c, err := NewCatalogProviderClient(5*time.Second, "", nil, "production")
		if err != nil {
			t.Fatalf("empty mockBaseURL failed in production: %v", err)
		}
		if c == nil || c.Timeout != 5*time.Second {
			t.Fatalf("unexpected client: %+v", c)
		}
		// Must still block loopback/private targets.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)
		if _, err := c.Get(srv.URL); err == nil {
			t.Fatal("expected direct SSRF client to block loopback httptest server")
		}
	})

	t.Run("rewrites allowlisted host preserving method, headers, query, and body", func(t *testing.T) {
		var gotMethod, gotPath, gotQuery, gotAuth, gotBody string
		var hitCount atomic.Int32

		mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hitCount.Add(1)
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotQuery = r.URL.RawQuery
			gotAuth = r.Header.Get("Authorization")
			bodyBytes, _ := io.ReadAll(r.Body)
			gotBody = string(bodyBytes)

			if r.URL.Path == "/api.hubapi.com/redirect-ssrf" {
				http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"1000","properties":{"email":"jane@stripe.com"}}`))
		}))
		t.Cleanup(mockSrv.Close)

		c, err := NewCatalogProviderClient(5*time.Second, mockSrv.URL, []string{"api.richapi.ai"}, "development")
		if err != nil {
			t.Fatalf("NewCatalogProviderClient: %v", err)
		}

		req, err := http.NewRequest(
			http.MethodPost,
			"https://api.hubapi.com/crm/v3/objects/contacts/1000?archived=false",
			strings.NewReader(`{"properties":{"firstname":"Jane"}}`),
		)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		req.Header.Set("Authorization", "Bearer mock-hubspot-token")
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("allowlisted Do failed: %v", err)
		}
		_ = resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		if gotMethod != http.MethodPost {
			t.Fatalf("method = %q, want POST", gotMethod)
		}
		if gotPath != "/api.hubapi.com/crm/v3/objects/contacts/1000" {
			t.Fatalf("path = %q, want /api.hubapi.com/crm/v3/objects/contacts/1000", gotPath)
		}
		if gotQuery != "archived=false" {
			t.Fatalf("query = %q, want archived=false", gotQuery)
		}
		if gotAuth != "Bearer mock-hubspot-token" {
			t.Fatalf("Authorization = %q, want Bearer mock-hubspot-token", gotAuth)
		}
		if gotBody != `{"properties":{"firstname":"Jane"}}` {
			t.Fatalf("body = %q", gotBody)
		}

		// Redirect from mock server to metadata/private IP must still be blocked by SSRF policy.
		_, err = c.Get("https://api.hubapi.com/redirect-ssrf")
		if err == nil {
			t.Fatal("expected redirect from mock server to 169.254.169.254 to be blocked")
		}

		// Non-allowlisted private/metadata hosts MUST NOT be rewritten and must be rejected by SSRF guard.
		beforeHits := hitCount.Load()
		blockedTargets := []string{
			"http://127.0.0.1:8080/admin",
			"http://169.254.169.254/latest/meta-data/",
			mockSrv.URL + "/api.hubapi.com/crm/v3/objects/contacts/1000",
		}
		for _, target := range blockedTargets {
			if _, err := c.Get(target); err == nil {
				t.Errorf("expected SSRF client to reject non-allowlisted target %q", target)
			}
		}
		if hitCount.Load() != beforeHits {
			t.Fatalf("mockSrv received hits for blocked targets: before=%d after=%d", beforeHits, hitCount.Load())
		}
	})

	t.Run("skipHosts bypasses mock rewrite and delegates to direct transport", func(t *testing.T) {
		var mockHits atomic.Int32
		mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mockHits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(mockSrv.Close)

		directErr := errors.New("reached direct transport")
		var directHost string
		directRT := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			directHost = r.URL.Hostname()
			return nil, directErr
		})

		c, err := newCatalogProviderClientWithDirectTransport(5*time.Second, mockSrv.URL, []string{"api.richapi.ai"}, "development", directRT)
		if err != nil {
			t.Fatalf("newCatalogProviderClientWithDirectTransport: %v", err)
		}

		_, err = c.Get("https://api.richapi.ai/api/v1/usage/allowance")
		if !errors.Is(err, directErr) {
			t.Fatalf("expected directErr for skipped host, got: %v", err)
		}
		if directHost != "api.richapi.ai" {
			t.Fatalf("directHost = %q, want api.richapi.ai", directHost)
		}
		if mockHits.Load() != 0 {
			t.Fatalf("expected 0 hits on mockSrv for skipped host, got %d", mockHits.Load())
		}
	})
}

func TestAllowedCatalogProviderHosts_CoversAllFixtures(t *testing.T) {
	// Ensure private/metadata/internal hosts are never in AllowedCatalogProviderHosts.
	for _, forbidden := range []string{"127.0.0.1", "localhost", "169.254.169.254", "backend", "backend:8080"} {
		if AllowedCatalogProviderHosts[forbidden] {
			t.Errorf("forbidden host %q must not be in AllowedCatalogProviderHosts", forbidden)
		}
	}

	// Verify ValidateURL is compatible with AllowedCatalogProviderHosts keys being bare hostnames.
	for host := range AllowedCatalogProviderHosts {
		if _, err := url.Parse("https://" + host + "/"); err != nil {
			t.Errorf("invalid hostname %q in AllowedCatalogProviderHosts: %v", host, err)
		}
	}

	t.Run("covers all fixture hosts", func(t *testing.T) {
		fixturesDir := filepath.Join("..", "..", "..", "..", "scripts", "qa", "fixtures")
		if _, err := os.Stat(fixturesDir); err != nil {
			if os.Getenv("QA_REQUIRE_FIXTURES") == "1" {
				t.Fatalf("QA_REQUIRE_FIXTURES=1 but %s is missing: %v", fixturesDir, err)
			}
			if os.IsNotExist(err) {
				t.Skip("scripts/qa/fixtures not present (exported OSS tree); skipping private fixture host check")
			}
			t.Fatalf("Stat(%q): %v", fixturesDir, err)
		}

		fixturesPattern := filepath.Join(fixturesDir, "*.json")
		files, err := filepath.Glob(fixturesPattern)
		if err != nil {
			t.Fatalf("Glob(%q): %v", fixturesPattern, err)
		}
		if len(files) == 0 {
			t.Fatalf("no fixture files matched %q", fixturesPattern)
		}

		type fixtureAction struct {
			ExpectedRequest struct {
				Host string `json:"host"`
			} `json:"expectedRequest"`
		}
		type fixtureDoc struct {
			Actions map[string]fixtureAction `json:"actions"`
		}

		seen := 0
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile(%q): %v", path, err)
			}
			var doc fixtureDoc
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("Unmarshal(%q): %v", path, err)
			}
			for actionKey, act := range doc.Actions {
				host := strings.ToLower(strings.TrimSpace(act.ExpectedRequest.Host))
				if host == "" {
					continue
				}
				// Internal custom-functions backend host and logical Composio key are not external SaaS domains.
				if host == "backend:8080" || host == "composio" {
					continue
				}
				seen++
				if !AllowedCatalogProviderHosts[host] {
					t.Errorf("%s (%s): external fixture host %q missing from AllowedCatalogProviderHosts", filepath.Base(path), actionKey, host)
				}
			}
		}
		if seen == 0 {
			t.Fatal("expected non-zero external fixture hosts")
		}
	})
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (fn roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}
