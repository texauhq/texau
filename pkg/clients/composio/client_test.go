package composio

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(serverURL string, apiKey string, maxRetries int) *HTTPClient {
	c := NewClient(Config{
		APIKey:     apiKey,
		BaseURL:    serverURL,
		Timeout:    5 * time.Second,
		MaxRetries: maxRetries,
	})
	c.baseBackoff = time.Millisecond
	c.maxBackoff = 5 * time.Millisecond
	c.maxRetryAfter = 20 * time.Millisecond
	return c
}

func TestNewClientDefaults(t *testing.T) {
	c := NewClient(Config{APIKey: "test-key"})
	if c.baseURL != DefaultBaseURL {
		t.Fatalf("expected baseURL %q, got %q", DefaultBaseURL, c.baseURL)
	}
	if c.httpClient.Timeout != DefaultTimeout {
		t.Fatalf("expected timeout %v, got %v", DefaultTimeout, c.httpClient.Timeout)
	}
	if c.maxRetries != DefaultMaxRetries {
		t.Fatalf("expected maxRetries %d, got %d", DefaultMaxRetries, c.maxRetries)
	}

	cNoRetry := NewClient(Config{APIKey: "test-key", MaxRetries: -1, BaseURL: "https://example.com/api/"})
	if cNoRetry.maxRetries != 0 {
		t.Fatalf("expected maxRetries 0 for negative config, got %d", cNoRetry.maxRetries)
	}
	if cNoRetry.baseURL != "https://example.com/api" {
		t.Fatalf("expected trailing slash stripped, got %q", cNoRetry.baseURL)
	}
}

func TestHealthCheck(t *testing.T) {
	t.Run("missing api key", func(t *testing.T) {
		c := NewClient(Config{})
		if err := c.HealthCheck(context.Background()); err == nil {
			t.Fatal("expected error when APIKey is empty")
		}
	})

	t.Run("success", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("expected GET, got %s", r.Method)
			}
			if r.URL.Path != "/v3/toolkits" || r.URL.RawQuery != "limit=1" {
				t.Errorf("unexpected URL: %s", r.URL.String())
			}
			if got := r.Header.Get("x-api-key"); got != "secret-key" {
				t.Errorf("expected x-api-key=secret-key, got %q", got)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"items":[]}`))
		}))
		defer srv.Close()

		c := newTestClient(srv.URL, "secret-key", -1)
		if err := c.HealthCheck(context.Background()); err != nil {
			t.Fatalf("unexpected HealthCheck error: %v", err)
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid API key","code":"UNAUTHORIZED"}}`))
		}))
		defer srv.Close()

		c := newTestClient(srv.URL, "bad-key", 2)
		err := c.HealthCheck(context.Background())
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T: %v", err, err)
		}
		if apiErr.StatusCode != http.StatusUnauthorized || apiErr.IsRetryable() {
			t.Fatalf("unexpected APIError: %+v", apiErr)
		}
	})
}

func TestCreateConnectLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v3/connected_accounts/link" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("x-api-key"); got != "key-123" {
			t.Errorf("missing x-api-key, got %q", got)
		}
		var req ConnectLinkRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode req: %v", err)
		}
		if req.AuthConfigID != "ac_1" || req.UserID != "ws_42" || req.CallbackURL != "https://app.texau.com/cb" {
			t.Errorf("unexpected req: %+v", req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"connected_account_id":"ca_99","redirect_url":"https://connect.composio.dev/link/abc","expires_at":"2026-12-10T00:00:00Z"}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 1)
	resp, err := c.CreateConnectLink(context.Background(), ConnectLinkRequest{
		AuthConfigID: "ac_1",
		UserID:       "ws_42",
		CallbackURL:  "https://app.texau.com/cb",
	})
	if err != nil {
		t.Fatalf("CreateConnectLink failed: %v", err)
	}
	if resp.ConnectedAccountID != "ca_99" || resp.RedirectURL != "https://connect.composio.dev/link/abc" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestGetConnectedAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v3/connected_accounts/ca_99" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ca_99","status":"ACTIVE","user_id":"ws_42","toolkit":{"slug":"hubspot"},"auth_config":{"id":"ac_1","auth_scheme":"OAUTH2"}}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 1)
	acct, err := c.GetConnectedAccount(context.Background(), "ca_99")
	if err != nil {
		t.Fatalf("GetConnectedAccount failed: %v", err)
	}
	if acct.ID != "ca_99" || acct.Status != "ACTIVE" || acct.Toolkit == nil || acct.Toolkit.Slug != "hubspot" {
		t.Fatalf("unexpected connected account: %+v", acct)
	}
}

func TestDeleteConnectedAccount(t *testing.T) {
	var called atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Add(1)
		if r.Method != http.MethodDelete || r.URL.Path != "/v3/connected_accounts/ca_99" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 1)
	if err := c.DeleteConnectedAccount(context.Background(), "ca_99"); err != nil {
		t.Fatalf("DeleteConnectedAccount failed: %v", err)
	}
	if called.Load() != 1 {
		t.Fatalf("expected 1 call, got %d", called.Load())
	}
}

func TestExecuteTool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v3/tools/execute/HUBSPOT_CREATE_CONTACT" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		var req ExecuteToolRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode req: %v", err)
		}
		if req.ConnectedAccountID != "ca_99" || req.Arguments["email"] != "a@example.com" {
			t.Errorf("unexpected req: %+v", req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"successful":true,"log_id":"log_1","data":{"id":"contact_123"}}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 1)
	resp, err := c.ExecuteTool(context.Background(), "HUBSPOT_CREATE_CONTACT", ExecuteToolRequest{
		ConnectedAccountID: "ca_99",
		Arguments:          map[string]any{"email": "a@example.com"},
	})
	if err != nil {
		t.Fatalf("ExecuteTool failed: %v", err)
	}
	if !resp.Successful || resp.LogID != "log_1" || resp.Data["id"] != "contact_123" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestExecuteProxy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v3.1/tools/execute/proxy" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		var req ExecuteProxyRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode req: %v", err)
		}
		if req.ConnectedAccountID != "ca_99" || req.Endpoint != "/crm/v3/objects/contacts" || req.Method != "GET" {
			t.Errorf("unexpected req: %+v", req)
		}
		if len(req.Parameters) != 1 || req.Parameters[0].Name != "limit" || req.Parameters[0].In != "query" {
			t.Errorf("unexpected params: %+v", req.Parameters)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":200,"data":{"results":[{"id":"1"}]},"headers":{"x-ratelimit-remaining":"99"}}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 1)
	resp, err := c.ExecuteProxy(context.Background(), ExecuteProxyRequest{
		ConnectedAccountID: "ca_99",
		Endpoint:           "/crm/v3/objects/contacts",
		Method:             http.MethodGet,
		Parameters:         []ProxyParameter{{Name: "limit", Value: "10", In: "query"}},
	})
	if err != nil {
		t.Fatalf("ExecuteProxy failed: %v", err)
	}
	if resp.Status != 200 || resp.Headers["x-ratelimit-remaining"] != "99" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestRetryOn429WithRetryAfter(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n <= 2 {
			w.Header().Set("Retry-After", "0.005")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"rate limited"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ca_ok","status":"ACTIVE"}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 3)
	acct, err := c.GetConnectedAccount(context.Background(), "ca_ok")
	if err != nil {
		t.Fatalf("expected retry to succeed, got error: %v", err)
	}
	if acct.ID != "ca_ok" {
		t.Fatalf("unexpected account: %+v", acct)
	}
	if attempts.Load() != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts.Load())
	}
}

func TestRetryOn5xxExhausted(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"upstream unavailable"}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 2)
	_, err := c.GetConnectedAccount(context.Background(), "ca_1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != http.StatusServiceUnavailable || !apiErr.IsRetryable() {
		t.Fatalf("expected retryable 503 APIError, got %+v", apiErr)
	}
	if attempts.Load() != 3 {
		t.Fatalf("expected 3 attempts (1 initial + 2 retries), got %d", attempts.Load())
	}
}

func TestNoRetryOnNon429ClientErrors(t *testing.T) {
	codes := []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
	}

	for _, code := range codes {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				w.WriteHeader(code)
				_, _ = w.Write([]byte(`{"message":"client error"}`))
			}))
			defer srv.Close()

			c := newTestClient(srv.URL, "key-123", 3)
			_, err := c.GetConnectedAccount(context.Background(), "ca_1")
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("expected *APIError, got %T: %v", err, err)
			}
			if apiErr.StatusCode != code {
				t.Fatalf("expected status %d, got %d", code, apiErr.StatusCode)
			}
			if apiErr.IsRetryable() {
				t.Fatalf("expected non-retryable error for status %d", code)
			}
			if attempts.Load() != 1 {
				t.Fatalf("expected 1 attempt (no retry) for status %d, got %d", code, attempts.Load())
			}
		})
	}
}

func TestContextCancelAndTimeout(t *testing.T) {
	t.Run("cancel during request", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		defer srv.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()

		c := newTestClient(srv.URL, "key-123", 3)
		_, err := c.GetConnectedAccount(ctx, "ca_1")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
	})

	t.Run("cancel during retry backoff", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "10")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer srv.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()

		c := newTestClient(srv.URL, "key-123", 3)
		c.maxRetryAfter = 5 * time.Second
		_, err := c.GetConnectedAccount(ctx, "ca_1")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded during backoff, got %v", err)
		}
	})
}

func TestResponseSizeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		chunk := strings.Repeat("a", 64*1024)
		for written := 0; written <= MaxResponseBytes; written += len(chunk) {
			_, _ = w.Write([]byte(chunk))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", -1)
	_, err := c.GetConnectedAccount(context.Background(), "ca_big")
	if err == nil || !strings.Contains(err.Error(), "exceeded maximum size") {
		t.Fatalf("expected max response size error, got %v", err)
	}
}

func TestErrorSanitizationNeverLeaksSecrets(t *testing.T) {
	const secretKey = "ak_super_secret_composio_key_987654321"

	t.Run("APIError scrubs echoed api key", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"rejected token ` + secretKey + `"}`))
		}))
		defer srv.Close()

		c := newTestClient(srv.URL, secretKey, -1)
		err := c.HealthCheck(context.Background())
		if err == nil {
			t.Fatal("expected error")
		}
		if strings.Contains(err.Error(), secretKey) {
			t.Fatalf("error leaked API key: %s", err.Error())
		}
		if !strings.Contains(err.Error(), redactedToken) {
			t.Fatalf("expected redacted token in error: %s", err.Error())
		}
	})

	t.Run("url.Error strips query secrets and api key", func(t *testing.T) {
		c := newTestClient("http://127.0.0.1:1", secretKey, -1)
		rawErr := &url.Error{
			Op:  "Get",
			URL: "https://user:pass@backend.composio.dev/api/v3/toolkits?api_key=topsecret&token=" + secretKey,
			Err: errors.New("dial failed with key " + secretKey),
		}
		sanitized := c.sanitizeError(rawErr)
		msg := sanitized.Error()
		for _, forbidden := range []string{secretKey, "topsecret", "user:pass", "api_key="} {
			if strings.Contains(msg, forbidden) {
				t.Fatalf("sanitized error leaked %q: %s", forbidden, msg)
			}
		}
	})
}

func TestRetryAfterClamping(t *testing.T) {
	c := newTestClient("http://example.com", "k", 1)
	c.maxRetryAfter = 2 * time.Second

	if got := c.parseRetryAfter("120"); got != 2*time.Second {
		t.Fatalf("expected clamped Retry-After 2s, got %v", got)
	}
	if got := c.parseRetryAfter("0"); got != 0 {
		t.Fatalf("expected 0 for Retry-After=0, got %v", got)
	}
	futureDate := time.Now().Add(10 * time.Minute).UTC().Format(http.TimeFormat)
	if got := c.parseRetryAfter(futureDate); got != 2*time.Second {
		t.Fatalf("expected clamped HTTP-date Retry-After 2s, got %v", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestTransportErrorRetryPolicy(t *testing.T) {
	t.Run("POST does not retry transport errors", func(t *testing.T) {
		var attempts atomic.Int32
		c := newTestClient("https://composio.test/api", "key-123", 3)
		c.httpClient = &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				attempts.Add(1)
				return nil, errors.New("connection reset by peer")
			}),
		}

		_, err := c.ExecuteTool(context.Background(), "HUBSPOT_CREATE_CONTACT", ExecuteToolRequest{
			ConnectedAccountID: "ca_1",
		})
		if err == nil {
			t.Fatal("expected transport error")
		}
		if attempts.Load() != 1 {
			t.Fatalf("POST must not retry transport errors: got %d attempts, want 1", attempts.Load())
		}
	})

	t.Run("GET retries transport errors", func(t *testing.T) {
		var attempts atomic.Int32
		c := newTestClient("https://composio.test/api", "key-123", 2)
		c.httpClient = &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				attempts.Add(1)
				return nil, errors.New("temporary dial error")
			}),
		}

		_, err := c.GetConnectedAccount(context.Background(), "ca_1")
		if err == nil {
			t.Fatal("expected transport error")
		}
		if attempts.Load() != 3 {
			t.Fatalf("GET should retry transport errors: got %d attempts, want 3", attempts.Load())
		}
	})

	t.Run("POST retries 429 HTTP responses", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"message":"rate limited"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"successful":true,"data":{"ok":true}}`))
		}))
		defer srv.Close()

		c := newTestClient(srv.URL, "key-123", 2)
		resp, err := c.ExecuteTool(context.Background(), "HUBSPOT_CREATE_CONTACT", ExecuteToolRequest{
			ConnectedAccountID: "ca_1",
		})
		if err != nil {
			t.Fatalf("expected retry to succeed, got %v", err)
		}
		if !resp.Successful || attempts.Load() != 2 {
			t.Fatalf("unexpected resp=%+v attempts=%d", resp, attempts.Load())
		}
	})

	t.Run("POST does not retry 500 or 502 HTTP responses", func(t *testing.T) {
		for _, statusCode := range []int{http.StatusInternalServerError, http.StatusBadGateway} {
			t.Run(http.StatusText(statusCode), func(t *testing.T) {
				var attempts atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					attempts.Add(1)
					w.WriteHeader(statusCode)
					_, _ = w.Write([]byte(`{"message":"upstream failure"}`))
				}))
				defer srv.Close()

				c := newTestClient(srv.URL, "key-123", 3)
				_, err := c.ExecuteTool(context.Background(), "HUBSPOT_CREATE_CONTACT", ExecuteToolRequest{
					ConnectedAccountID: "ca_1",
				})
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("expected *APIError, got %T: %v", err, err)
				}
				if apiErr.StatusCode != statusCode {
					t.Fatalf("expected status %d, got %d", statusCode, apiErr.StatusCode)
				}
				if apiErr.IsRetryable() {
					t.Fatalf("POST %d must not be marked retryable", statusCode)
				}
				if attempts.Load() != 1 {
					t.Fatalf("POST must not retry %d: got %d attempts, want 1", statusCode, attempts.Load())
				}
			})
		}
	})

	t.Run("GET still retries 503 HTTP responses", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"message":"temporarily unavailable"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"ca_1","status":"ACTIVE"}`))
		}))
		defer srv.Close()

		c := newTestClient(srv.URL, "key-123", 2)
		acct, err := c.GetConnectedAccount(context.Background(), "ca_1")
		if err != nil {
			t.Fatalf("expected GET 503 retry to succeed, got %v", err)
		}
		if acct.ID != "ca_1" || attempts.Load() != 2 {
			t.Fatalf("unexpected acct=%+v attempts=%d", acct, attempts.Load())
		}
	})
}

func TestManagedAuthConfigID_ReusesExistingThenCreates(t *testing.T) {
	var existing string
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v3/auth_configs":
			if r.URL.Query().Get("toolkit_slug") != "salesforce" {
				t.Errorf("toolkit_slug = %q", r.URL.Query().Get("toolkit_slug"))
			}
			if existing == "" {
				_, _ = w.Write([]byte(`{"items":[{"id":"ac_custom","is_composio_managed":false}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"items":[{"id":"` + existing + `","status":"ENABLED","is_composio_managed":true}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v3/auth_configs":
			posts++
			var body map[string]map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["toolkit"]["slug"] != "salesforce" || body["auth_config"]["type"] != "use_composio_managed_auth" {
				t.Errorf("unexpected create body: %+v", body)
			}
			existing = "ac_new"
			_, _ = w.Write([]byte(`{"auth_config":{"id":"ac_new"}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "key-123", 1)
	for i := 0; i < 2; i++ {
		id, err := c.ManagedAuthConfigID(context.Background(), "salesforce")
		if err != nil || id != "ac_new" {
			t.Fatalf("call %d: id=%q err=%v", i, id, err)
		}
	}
	if posts != 1 {
		t.Fatalf("expected 1 create, got %d", posts)
	}
}
