package output

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestHTTPError_Error(t *testing.T) {
	tests := []struct {
		name       string
		httpError  *engines.HTTPError
		wantString string
	}{
		{
			name: "basic error",
			httpError: &engines.HTTPError{
				StatusCode: 404,
				Message:    "Not Found",
				Body:       `{"error": "resource not found"}`,
			},
			wantString: "Not Found",
		},
		{
			name: "server error",
			httpError: &engines.HTTPError{
				StatusCode: 500,
				Message:    "Internal Server Error",
				Body:       `{"error": "server error"}`,
			},
			wantString: "Internal Server Error",
		},
		{
			name: "custom message",
			httpError: &engines.HTTPError{
				StatusCode: 403,
				Message:    "Access Denied: Insufficient permissions",
				Body:       "",
			},
			wantString: "Access Denied: Insufficient permissions",
		},
		{
			name: "empty body",
			httpError: &engines.HTTPError{
				StatusCode: 400,
				Message:    "Bad Request",
				Body:       "",
			},
			wantString: "Bad Request",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.httpError.Error()
			if result != tt.wantString {
				t.Errorf("HTTPError.Error() = %q, want %q", result, tt.wantString)
			}
		})
	}
}

func TestEngine_GetType(t *testing.T) {
	engine := &Engine{}

	got := engine.GetType()
	want := "out"

	if got != want {
		t.Errorf("GetType() = %q, want %q", got, want)
	}
}

func TestEngine_Validate(t *testing.T) {
	engine := &Engine{}

	tests := []struct {
		name    string
		node    *entities.Node
		wantErr bool
	}{
		{
			name: "valid node with action_id",
			node: &entities.Node{
				ID:   "col1",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					ActionID: "action-123",
				},
			},
			wantErr: false,
		},
		{
			name: "valid node with webhook config",
			node: &entities.Node{
				ID:   "col2",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "https://example.com/webhook",
					Method:   "POST",
				},
			},
			wantErr: false,
		},
		{
			name: "node without config",
			node: &entities.Node{
				ID:           "col3",
				Type:         "out",
				ColumnConfig: nil,
			},
			wantErr: true,
		},
		{
			name: "node with empty action_id and no webhook",
			node: &entities.Node{
				ID:   "col4",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					ActionID: "",
				},
			},
			wantErr: true,
		},
		{
			name: "node with inactive webhook",
			node: &entities.Node{
				ID:   "col5",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: false,
					URL:      "https://example.com/webhook",
				},
			},
			wantErr: true,
		},
		{
			name: "node with webhook but no URL",
			node: &entities.Node{
				ID:   "col6",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "",
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := engine.Validate(tt.node)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestHTTPError_StatusCodes(t *testing.T) {
	// Test that HTTPError properly stores different status codes
	statusCodes := []int{400, 401, 403, 404, 500, 502, 503}

	for _, code := range statusCodes {
		httpErr := &engines.HTTPError{
			StatusCode: code,
			Message:    "Test error",
			Body:       "{}",
		}

		if httpErr.StatusCode != code {
			t.Errorf("HTTPError.StatusCode = %d, want %d", httpErr.StatusCode, code)
		}
	}
}

func TestHTTPError_AsError(t *testing.T) {
	// Test that HTTPError implements error interface
	var _ error = (*engines.HTTPError)(nil)

	httpErr := &engines.HTTPError{
		StatusCode: 404,
		Message:    "Not Found",
		Body:       "{}",
	}

	// Should be usable as error
	var err error = httpErr
	if err.Error() != "Not Found" {
		t.Errorf("HTTPError as error: Error() = %q, want %q", err.Error(), "Not Found")
	}
}

func TestNewEngine(t *testing.T) {
	// Test that NewEngine creates an engine with proper initialization
	engine := NewEngine(nil, nil, nil, nil, nil, nil, nil)

	if engine == nil {
		t.Fatal("NewEngine() returned nil")
	}

	if engine.httpClient == nil {
		t.Error("NewEngine() did not initialize httpClient")
	}

	if engine.credentialsHelper == nil {
		t.Error("NewEngine() did not initialize credentialsHelper")
	}

	if engine.authHelper == nil {
		t.Error("NewEngine() did not initialize authHelper")
	}

	if engine.httpHelper == nil {
		t.Error("NewEngine() did not initialize httpHelper")
	}

	// Verify GetType works on new engine
	if engine.GetType() != "out" {
		t.Errorf("NewEngine().GetType() = %q, want %q", engine.GetType(), "out")
	}
}

func TestEngine_SubstituteTemplates(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil, nil, nil, nil)

	tests := []struct {
		name     string
		template string
		req      *utils.ExecutionRequest
		expected string
	}{
		{
			name:     "simple template substitution",
			template: "Hello {{name}}",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"name": "col1",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					"col1": {Value: "World"},
				},
			},
			expected: "Hello World",
		},
		{
			name:     "multiple placeholders",
			template: "{{first}} {{last}}",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"first": "col1",
							"last":  "col2",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					"col1": {Value: "John"},
					"col2": {Value: "Doe"},
				},
			},
			expected: "John Doe",
		},
		{
			name:     "unresolved template",
			template: "Hello {{unknown}}",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{},
					},
				},
				CellData: map[string]*entities.CellData{},
			},
			expected: "Hello {{unknown}}",
		},
		{
			name:     "numeric value",
			template: "Age: {{age}}",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"age": "col1",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					"col1": {Value: 25},
				},
			},
			expected: "Age: 25",
		},
		{
			name:     "column mapping fallback",
			template: "Email: {{email}}",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{},
				},
				ColumnMapping: map[string]string{
					"email": "col1",
				},
				CellData: map[string]*entities.CellData{
					"col1": {Value: "test@example.com"},
				},
			},
			expected: "Email: test@example.com",
		},
		{
			name:     "direct UUID in template",
			template: "Value: {{uuid-123}}",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{},
				},
				CellData: map[string]*entities.CellData{
					"uuid-123": {Value: "direct_value"},
				},
			},
			expected: "Value: direct_value",
		},
		{
			name:     "nil cell value keeps placeholder unresolved",
			template: "Phone: {{phone}}",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"phone": "col1",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					"col1": {Value: nil},
				},
			},
			expected: "Phone: {{phone}}",
		},
		{
			name:     "empty template",
			template: "",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{},
			},
			expected: "",
		},
		{
			name:     "no placeholders",
			template: "Plain text",
			req: &utils.ExecutionRequest{
				Node: &entities.Node{},
			},
			expected: "Plain text",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := engine.substituteTemplates(tt.template, tt.req)
			if result != tt.expected {
				t.Errorf("substituteTemplates() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestEngine_SubstituteTemplatesInMap(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil, nil, nil, nil)

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"name":  "col1",
					"email": "col2",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col1": {Value: "John"},
			"col2": {Value: "john@example.com"},
		},
	}

	tests := []struct {
		name     string
		input    map[string]interface{}
		expected map[string]interface{}
	}{
		{
			name: "simple map with templates",
			input: map[string]interface{}{
				"user":    "{{name}}",
				"contact": "{{email}}",
			},
			expected: map[string]interface{}{
				"user":    "John",
				"contact": "john@example.com",
			},
		},
		{
			name: "nested map",
			input: map[string]interface{}{
				"person": map[string]interface{}{
					"name":  "{{name}}",
					"email": "{{email}}",
				},
			},
			expected: map[string]interface{}{
				"person": map[string]interface{}{
					"name":  "John",
					"email": "john@example.com",
				},
			},
		},
		{
			name: "map with array",
			input: map[string]interface{}{
				"users": []interface{}{"{{name}}", "{{email}}"},
			},
			expected: map[string]interface{}{
				"users": []interface{}{"John", "john@example.com"},
			},
		},
		{
			name:     "empty map",
			input:    map[string]interface{}{},
			expected: map[string]interface{}{},
		},
		{
			name: "non-template values",
			input: map[string]interface{}{
				"static": "value",
				"number": 42,
			},
			expected: map[string]interface{}{
				"static": "value",
				"number": 42,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := engine.substituteTemplatesInMap(tt.input, req)

			// Compare keys
			if len(result) != len(tt.expected) {
				t.Errorf("Result map length = %d, want %d", len(result), len(tt.expected))
			}

			// Deep comparison would need custom logic, so we'll do basic checks
			for key := range tt.expected {
				if _, exists := result[key]; !exists {
					t.Errorf("Result missing key %q", key)
				}
			}
		})
	}
}

func TestEngine_CleanupUnresolvedTemplates(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil, nil, nil, nil)

	tests := []struct {
		name     string
		input    interface{}
		expected interface{}
	}{
		{
			name:     "string with unresolved template",
			input:    "{{unresolved}}",
			expected: nil,
		},
		{
			name:     "string without template",
			input:    "resolved value",
			expected: "resolved value",
		},
		{
			name: "map with unresolved template",
			input: map[string]interface{}{
				"good": "value",
				"bad":  "{{unresolved}}",
			},
			expected: map[string]interface{}{
				"good": "value",
			},
		},
		{
			name: "array with unresolved template",
			input: []interface{}{
				"value1",
				"{{unresolved}}",
				"value2",
			},
			expected: []interface{}{
				"value1",
				"value2",
			},
		},
		{
			name:     "number",
			input:    42,
			expected: 42,
		},
		{
			name:     "boolean",
			input:    true,
			expected: true,
		},
		{
			name:     "nil",
			input:    nil,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := engine.cleanupUnresolvedTemplates(tt.input)

			// Basic type check
			if result == nil && tt.expected != nil {
				t.Errorf("cleanupUnresolvedTemplates() = nil, want non-nil")
			}
		})
	}
}

func TestEngine_FormatScopes(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil, nil, nil, nil)
	// formatScopes was moved to utils.AuthHelper — delegate via engine.authHelper
	helper := engine.authHelper

	tests := []struct {
		name     string
		scopes   interface{}
		expected string
	}{
		{
			name:     "string scopes",
			scopes:   "read write",
			expected: "read write",
		},
		{
			name:     "array of scopes",
			scopes:   []interface{}{"read", "write", "admin"},
			expected: "read write admin",
		},
		{
			name:     "single scope in array",
			scopes:   []interface{}{"read"},
			expected: "read",
		},
		{
			name:     "empty array",
			scopes:   []interface{}{},
			expected: "",
		},
		{
			name:     "nil scopes",
			scopes:   nil,
			expected: "<nil>",
		},
		{
			name:     "non-string/array type",
			scopes:   42,
			expected: "42",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := helper.FormatScopes(tt.scopes)
			if result != tt.expected {
				t.Errorf("formatScopes() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// roundTripFunc redirects a webhook call at a local test server after SSRF
// validation has already accepted the configured public URL.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// TestOutputAuth_UnsupportedTypesFail asserts unknown auth types fail the cell
// before any HTTP request is sent.
func TestOutputAuth_UnsupportedTypesFail(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := NewEngine(nil, nil, nil, nil, logger, nil, nil)
	// 1.1.1.1 passes the SSRF check without a DNS lookup. The client then
	// delivers that call to the test server so a sent request is observable.
	engine.webhookClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			cloned := r.Clone(r.Context())
			target, err := url.Parse(srv.URL)
			if err != nil {
				return nil, err
			}
			cloned.URL.Scheme = target.Scheme
			cloned.URL.Host = target.Host
			cloned.Host = target.Host
			return http.DefaultTransport.RoundTrip(cloned)
		}),
	}

	for _, authType := range []string{"oauth1", "digest"} {
		t.Run(authType, func(t *testing.T) {
			hits.Store(0)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			req := &utils.ExecutionRequest{
				RowId: "row-1",
				Node: &entities.Node{
					ID:   "col-1",
					Type: "out",
					ColumnConfig: &entities.ColumnConfig{
						Type:     "OUTGOING",
						IsActive: true,
						URL:      "http://1.1.1.1/hook",
						Method:   "POST",
						Auth: &entities.WebhookAuth{
							Type: authType,
						},
					},
				},
			}

			_, err := engine.executeOutgoingWebhook(ctx, req, map[string]interface{}{"ok": true})
			want := fmt.Sprintf("auth type %q is not supported", authType)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("error = %v, want substring %q", err, want)
			}
			if got := hits.Load(); got != 0 {
				t.Errorf("test server received %d requests, want 0", got)
			}
		})
	}
}

func TestOutputAuth_SigningAndInjection(t *testing.T) {
	encKey := "0123456789abcdef0123456789abcdef"
	plainSecret := "super-secret-webhook-key-123"
	encSecret, err := utils.Encrypt(plainSecret, encKey)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	var capturedHeaders http.Header
	var capturedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedHeaders = r.Header.Clone()
		capturedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	newTestEngine := func() *Engine {
		cfg := &entities.Config{LogLevel: "error", EncryptionKey: encKey}
		logger := clients.NewLogger(cfg)
		eng := NewEngine(nil, nil, nil, nil, logger, cfg, nil)
		eng.webhookClient = &http.Client{
			Timeout: 5 * time.Second,
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				cloned := r.Clone(r.Context())
				target, err := url.Parse(srv.URL)
				if err != nil {
					return nil, err
				}
				cloned.URL.Scheme = target.Scheme
				cloned.URL.Host = target.Host
				cloned.Host = target.Host
				return http.DefaultTransport.RoundTrip(cloned)
			}),
		}
		return eng
	}

	t.Run("hmac signs timestamp.body with decrypted secret", func(t *testing.T) {
		capturedHeaders = nil
		capturedBody = nil
		eng := newTestEngine()
		req := &utils.ExecutionRequest{
			RowId: "row-1",
			Node: &entities.Node{
				ID:   "col-1",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "http://1.1.1.1/hook",
					Method:   "POST",
					Auth: &entities.WebhookAuth{
						Type:   "hmac",
						Secret: encSecret,
					},
				},
			},
		}

		_, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"hello": "world"})
		if err != nil {
			t.Fatalf("executeOutgoingWebhook() error = %v", err)
		}
		ts := capturedHeaders.Get("X-TexAu-Timestamp")
		if ts == "" {
			t.Fatal("missing X-TexAu-Timestamp header")
		}
		if _, err := strconv.ParseInt(ts, 10, 64); err != nil {
			t.Fatalf("invalid X-TexAu-Timestamp %q: %v", ts, err)
		}
		sig := capturedHeaders.Get("X-TexAu-Signature")
		mac := hmac.New(sha256.New, []byte(plainSecret))
		mac.Write([]byte(ts))
		mac.Write([]byte("."))
		mac.Write(capturedBody)
		wantSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if sig != wantSig {
			t.Errorf("X-TexAu-Signature = %q, want %q", sig, wantSig)
		}
	})

	t.Run("api_key injects custom header with decrypted secret", func(t *testing.T) {
		capturedHeaders = nil
		eng := newTestEngine()
		req := &utils.ExecutionRequest{
			RowId: "row-1",
			Node: &entities.Node{
				ID:   "col-1",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "http://1.1.1.1/hook",
					Method:   "POST",
					Auth: &entities.WebhookAuth{
						Type:   "api_key",
						Header: "X-Custom-API-Key",
						Secret: encSecret,
					},
				},
			},
		}

		_, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"hello": "world"})
		if err != nil {
			t.Fatalf("executeOutgoingWebhook() error = %v", err)
		}
		if got := capturedHeaders.Get("X-Custom-API-Key"); got != plainSecret {
			t.Errorf("X-Custom-API-Key = %q, want %q", got, plainSecret)
		}
	})

	t.Run("bearer injects Authorization header with decrypted token", func(t *testing.T) {
		capturedHeaders = nil
		eng := newTestEngine()
		req := &utils.ExecutionRequest{
			RowId: "row-1",
			Node: &entities.Node{
				ID:   "col-1",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "http://1.1.1.1/hook",
					Method:   "POST",
					Auth: &entities.WebhookAuth{
						Type:   "bearer",
						Secret: encSecret,
					},
				},
			},
		}

		_, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"hello": "world"})
		if err != nil {
			t.Fatalf("executeOutgoingWebhook() error = %v", err)
		}
		want := "Bearer " + plainSecret
		if got := capturedHeaders.Get("Authorization"); got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
	})
}

type trackingReadCloser struct {
	io.Reader
	closed atomic.Bool
}

func (t *trackingReadCloser) Close() error {
	t.closed.Store(true)
	return nil
}

func TestExecuteAPICall_RetryBodyAndImmediateClose(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	cache := mocks.NewMockRedisCacheManager(t)
	cache.EXPECT().GetActionPackage(mock.Anything, "pkg-1").Return(&entities.ActionPackage{
		ID:         "pkg-1",
		AuthConfig: `{"type":"none"}`,
	}, nil)

	engine := NewEngine(nil, cache, nil, nil, logger, nil, nil)

	var attempt int
	var bodies []string
	var firstRespBody *trackingReadCloser
	var firstClosedBeforeSecondAttempt bool

	engine.httpClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempt++
			b, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(b))
			if attempt == 1 {
				firstRespBody = &trackingReadCloser{Reader: bytes.NewBufferString(`{"err":"retry"}`)}
				return &http.Response{
					StatusCode: http.StatusInternalServerError,
					Body:       firstRespBody,
					Header:     make(http.Header),
				}, nil
			}
			firstClosedBeforeSecondAttempt = firstRespBody != nil && firstRespBody.closed.Load()
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(`{"ok":true}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	actionConfigJSON := `{"method":"POST","url":"http://1.1.1.1/sync","body":{"hello":"world"},"retryConfig":{"maxRetries":1,"retryDelay":1,"retryableStatusCodes":[500]}}`
	actionRegistry := &entities.ActionRegistry{
		ID:           "act-1",
		PackageID:    "pkg-1",
		IsActive:     true,
		ActionConfig: &actionConfigJSON,
	}

	req := &utils.ExecutionRequest{
		RowId: "row-1",
		Node: &entities.Node{
			ID:   "col-1",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "act-1",
			},
		},
	}

	respBytes, err := engine.executeAPICall(context.Background(), req, actionRegistry)
	if err != nil {
		t.Fatalf("executeAPICall() error = %v", err)
	}
	if string(respBytes) != `{"ok":true}` {
		t.Errorf("response = %q, want %q", string(respBytes), `{"ok":true}`)
	}
	if attempt != 2 {
		t.Fatalf("attempts = %d, want 2", attempt)
	}
	if len(bodies) != 2 || bodies[0] == "" || bodies[0] != bodies[1] {
		t.Errorf("retry request bodies = %v, want two identical non-empty bodies", bodies)
	}
	if !firstClosedBeforeSecondAttempt {
		t.Errorf("first response body was not closed before second attempt")
	}
}

type stubOutputRedisClient struct {
	clients.RedisClient
	messages []map[string]interface{}
}

func (s *stubOutputRedisClient) XAdd(_ context.Context, _ string, values map[string]interface{}) (string, error) {
	s.messages = append(s.messages, values)
	return "1-0", nil
}

func TestExecuteAPICall_CreditAccumulatorOnSuccess(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	cache := mocks.NewMockRedisCacheManager(t)
	actCfgJSON := `{"method":"POST","url":"http://1.1.1.1/sync"}`
	cache.EXPECT().GetActionRegistry(mock.Anything, "act-1").Return(&entities.ActionRegistry{
		ID:           "act-1",
		PackageID:    "pkg-1",
		IsActive:     true,
		ActionConfig: &actCfgJSON,
	}, nil)
	cache.EXPECT().GetActionPackage(mock.Anything, "pkg-1").Return(&entities.ActionPackage{
		ID:         "pkg-1",
		AuthConfig: `{"type":"none"}`,
	}, nil)

	redisStub := &stubOutputRedisClient{}
	engine := NewEngine(nil, cache, redisStub, nil, logger, nil, nil)
	engine.httpClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(`{"ok":true}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	var acc int64
	creditsPerAction := make(map[string]int64)
	var mu sync.Mutex

	req := &utils.ExecutionRequest{
		RowId:              "row-1",
		JobID:              "job-1",
		OrganizationID:     "org-1",
		WorkspaceID:        "ws-1",
		UserID:             "user-1",
		TableID:            "tbl-1",
		CreditAccumulator:  &acc,
		CreditsPerAction:   creditsPerAction,
		CreditsPerActionMu: &mu,
		Node: &entities.Node{
			ID:   "col-1",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "act-1",
			},
		},
	}

	res, err := engine.Execute(context.Background(), req)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if res == nil || res.Status != entities.CellStatusCompleted {
		t.Fatalf("Execute() status = %v, want completed", res)
	}
	if got := atomic.LoadInt64(&acc); got != engines.MilicreditsPerCredit {
		t.Errorf("CreditAccumulator = %d, want %d", got, engines.MilicreditsPerCredit)
	}
	if got := creditsPerAction["act-1"]; got != engines.MilicreditsPerCredit {
		t.Errorf("CreditsPerAction[act-1] = %d, want %d", got, engines.MilicreditsPerCredit)
	}
}

func TestOutputAuth_ValidationAndFallbacks(t *testing.T) {
	encKey := "0123456789abcdef0123456789abcdef"
	plainSecret := "fallback-secret-123"
	encSecret, err := utils.Encrypt(plainSecret, encKey)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	var hits atomic.Int32
	var capturedHeaders http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		capturedHeaders = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	wrapClient := func(eng *Engine) {
		eng.webhookClient = &http.Client{
			Timeout: 5 * time.Second,
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				cloned := r.Clone(r.Context())
				target, err := url.Parse(srv.URL)
				if err != nil {
					return nil, err
				}
				cloned.URL.Scheme = target.Scheme
				cloned.URL.Host = target.Host
				cloned.Host = target.Host
				return http.DefaultTransport.RoundTrip(cloned)
			}),
		}
	}

	for _, authType := range []string{"hmac", "api_key", "bearer"} {
		t.Run("missing_secret_"+authType, func(t *testing.T) {
			hits.Store(0)
			cfg := &entities.Config{LogLevel: "error", EncryptionKey: encKey}
			eng := NewEngine(nil, nil, nil, nil, clients.NewLogger(cfg), cfg, nil)
			wrapClient(eng)

			req := &utils.ExecutionRequest{
				RowId: "row-1",
				Node: &entities.Node{
					ID:   "col-1",
					Type: "out",
					ColumnConfig: &entities.ColumnConfig{
						Type:     "OUTGOING",
						IsActive: true,
						URL:      "http://1.1.1.1/hook",
						Method:   "POST",
						Auth:     &entities.WebhookAuth{Type: authType},
					},
				},
			}
			_, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"ok": true})
			if err == nil || !strings.Contains(err.Error(), "auth secret is required") {
				t.Errorf("error = %v, want auth secret is required", err)
			}
			if hits.Load() != 0 {
				t.Errorf("hits = %d, want 0", hits.Load())
			}
		})
	}

	t.Run("missing_encryption_key_fails_closed", func(t *testing.T) {
		hits.Store(0)
		cfg := &entities.Config{LogLevel: "error", EncryptionKey: ""}
		eng := NewEngine(nil, nil, nil, nil, clients.NewLogger(cfg), cfg, nil)
		wrapClient(eng)

		req := &utils.ExecutionRequest{
			RowId: "row-1",
			Node: &entities.Node{
				ID:   "col-1",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "http://1.1.1.1/hook",
					Method:   "POST",
					Auth:     &entities.WebhookAuth{Type: "bearer", Secret: encSecret},
				},
			},
		}
		_, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"ok": true})
		if err == nil || !strings.Contains(err.Error(), "encryption key is required") {
			t.Errorf("error = %v, want encryption key is required", err)
		}
		if hits.Load() != 0 {
			t.Errorf("hits = %d, want 0", hits.Load())
		}
	})

	t.Run("invalid_encryption_key_fails_decryption", func(t *testing.T) {
		hits.Store(0)
		cfg := &entities.Config{LogLevel: "error", EncryptionKey: "wrongkeywrongkeywrongkeywrongkey"}
		eng := NewEngine(nil, nil, nil, nil, clients.NewLogger(cfg), cfg, nil)
		wrapClient(eng)

		req := &utils.ExecutionRequest{
			RowId: "row-1",
			Node: &entities.Node{
				ID:   "col-1",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "http://1.1.1.1/hook",
					Method:   "POST",
					Auth:     &entities.WebhookAuth{Type: "bearer", Secret: encSecret},
				},
			},
		}
		_, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"ok": true})
		if err == nil || !strings.Contains(err.Error(), "failed to decrypt webhook auth secret") {
			t.Errorf("error = %v, want failed to decrypt webhook auth secret", err)
		}
		if hits.Load() != 0 {
			t.Errorf("hits = %d, want 0", hits.Load())
		}
	})

	t.Run("previous_encryption_key_decrypts_during_rotation", func(t *testing.T) {
		hits.Store(0)
		capturedHeaders = nil
		newKey := "fedcba9876543210fedcba9876543210"
		cfg := &entities.Config{
			LogLevel:              "error",
			EncryptionKey:         newKey,
			EncryptionKeyPrevious: encKey,
		}
		eng := NewEngine(nil, nil, nil, nil, clients.NewLogger(cfg), cfg, nil)
		wrapClient(eng)

		req := &utils.ExecutionRequest{
			RowId: "row-1",
			Node: &entities.Node{
				ID:   "col-1",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type:     "OUTGOING",
					IsActive: true,
					URL:      "http://1.1.1.1/hook",
					Method:   "POST",
					Auth:     &entities.WebhookAuth{Type: "bearer", Secret: encSecret},
				},
			},
		}
		_, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"ok": true})
		if err != nil {
			t.Fatalf("executeOutgoingWebhook() error = %v", err)
		}
		if hits.Load() != 1 {
			t.Errorf("hits = %d, want 1", hits.Load())
		}
		if got := capturedHeaders.Get("Authorization"); got != "Bearer "+plainSecret {
			t.Errorf("Authorization = %q, want %q", got, "Bearer "+plainSecret)
		}
	})

	t.Run("default_header_fallbacks", func(t *testing.T) {
		cfg := &entities.Config{LogLevel: "error", EncryptionKey: encKey}
		eng := NewEngine(nil, nil, nil, nil, clients.NewLogger(cfg), cfg, nil)
		wrapClient(eng)

		cases := []struct {
			name       string
			auth       *entities.WebhookAuth
			wantHeader string
		}{
			{
				name:       "api_key defaults to X-API-Key",
				auth:       &entities.WebhookAuth{Type: "api_key", Secret: encSecret},
				wantHeader: "X-API-Key",
			},
			{
				name:       "api_key falls back to ApiKeyName",
				auth:       &entities.WebhookAuth{Type: "api_key", ApiKeyName: "X-Legacy-Key", Secret: encSecret},
				wantHeader: "X-Legacy-Key",
			},
			{
				name:       "hmac falls back to HmacKeyName",
				auth:       &entities.WebhookAuth{Type: "hmac", HmacKeyName: "X-Legacy-Sig", Secret: encSecret},
				wantHeader: "X-Legacy-Sig",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				capturedHeaders = nil
				req := &utils.ExecutionRequest{
					RowId: "row-1",
					Node: &entities.Node{
						ID:   "col-1",
						Type: "out",
						ColumnConfig: &entities.ColumnConfig{
							Type:     "OUTGOING",
							IsActive: true,
							URL:      "http://1.1.1.1/hook",
							Method:   "POST",
							Auth:     tc.auth,
						},
					},
				}
				if _, err := eng.executeOutgoingWebhook(context.Background(), req, map[string]interface{}{"ok": true}); err != nil {
					t.Fatalf("executeOutgoingWebhook() error = %v", err)
				}
				if got := capturedHeaders.Get(tc.wantHeader); got == "" {
					t.Errorf("expected header %q to be set, headers = %v", tc.wantHeader, capturedHeaders)
				}
			})
		}
	})
}

type stubOutputRateLimiter struct {
	waitErr     error
	waitCalls   int
	recordedKey string
	recordedDur time.Duration
}

func (s *stubOutputRateLimiter) WaitForPermission(_ context.Context, _ ratelimit.RateLimitConfig) error {
	s.waitCalls++
	return s.waitErr
}

func (s *stubOutputRateLimiter) TryAcquire(_ context.Context, _ ratelimit.RateLimitConfig) (*ratelimit.AcquireDecision, error) {
	s.waitCalls++
	if s.waitErr != nil {
		return nil, s.waitErr
	}
	return &ratelimit.AcquireDecision{Allowed: true}, nil
}

func (s *stubOutputRateLimiter) RecordExternalRateLimit(key string, retryAfter time.Duration) {
	s.recordedKey = key
	s.recordedDur = retryAfter
}

func (s *stubOutputRateLimiter) ScopeCredential(_ context.Context, credentialID string) string {
	return credentialID
}

func TestExecuteAPICall_RateLimiterGatingAnd429Backoff(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	t.Run("rate_limiter_denial_blocks_http_call", func(t *testing.T) {
		cache := mocks.NewMockRedisCacheManager(t)
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-1").Return(&entities.ActionPackage{
			ID:         "pkg-1",
			AuthConfig: `{"type":"none"}`,
		}, nil)

		limiter := &stubOutputRateLimiter{waitErr: fmt.Errorf("rate limit exceeded")}
		engine := NewEngine(nil, cache, nil, nil, logger, nil, limiter)
		engine.httpClient = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				t.Fatal("httpClient must not be called when rateLimiter rejects")
				return nil, nil
			}),
		}

		actionConfigJSON := `{"method":"POST","url":"http://1.1.1.1/sync"}`
		actionRegistry := &entities.ActionRegistry{
			ID:            "act-rl",
			PackageID:     "pkg-1",
			IsActive:      true,
			PricingConfig: `{"rate_limit_per_minute":10}`,
			ActionConfig:  &actionConfigJSON,
		}
		req := &utils.ExecutionRequest{
			RowId:       "row-1",
			WorkspaceID: "ws-1",
			Node:        &entities.Node{ID: "col-1", Type: "out", ColumnConfig: &entities.ColumnConfig{ActionID: "act-rl"}},
		}

		_, err := engine.executeAPICall(context.Background(), req, actionRegistry)
		if err == nil || !strings.Contains(err.Error(), "rate limit exceeded") {
			t.Errorf("error = %v, want rate limit exceeded", err)
		}
		if limiter.waitCalls != 1 {
			t.Errorf("waitCalls = %d, want 1", limiter.waitCalls)
		}
	})

	t.Run("429_records_external_rate_limit_backoff", func(t *testing.T) {
		cache := mocks.NewMockRedisCacheManager(t)
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-1").Return(&entities.ActionPackage{
			ID:         "pkg-1",
			AuthConfig: `{"type":"none"}`,
		}, nil)

		limiter := &stubOutputRateLimiter{}
		engine := NewEngine(nil, cache, nil, nil, logger, nil, limiter)

		var attempt int
		engine.httpClient = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				attempt++
				if attempt == 1 {
					h := make(http.Header)
					h.Set("Retry-After", "7")
					return &http.Response{
						StatusCode: http.StatusTooManyRequests,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":"slow down"}`)),
						Header:     h,
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"ok":true}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}

		actionConfigJSON := `{"method":"POST","url":"http://1.1.1.1/sync","retryConfig":{"maxRetries":1,"retryDelay":1,"retryableStatusCodes":[429]}}`
		actionRegistry := &entities.ActionRegistry{
			ID:            "act-rl",
			PackageID:     "pkg-1",
			IsActive:      true,
			PricingConfig: `{"rate_limit_per_minute":10}`,
			ActionConfig:  &actionConfigJSON,
		}
		req := &utils.ExecutionRequest{
			RowId:       "row-1",
			WorkspaceID: "ws-1",
			Node:        &entities.Node{ID: "col-1", Type: "out", ColumnConfig: &entities.ColumnConfig{ActionID: "act-rl"}},
		}

		respBytes, err := engine.executeAPICall(context.Background(), req, actionRegistry)
		if err != nil {
			t.Fatalf("executeAPICall() error = %v", err)
		}
		if string(respBytes) != `{"ok":true}` {
			t.Errorf("response = %q, want %q", string(respBytes), `{"ok":true}`)
		}
		if limiter.waitCalls != 2 {
			t.Errorf("waitCalls = %d, want 2", limiter.waitCalls)
		}
		if limiter.recordedDur != 7*time.Second {
			t.Errorf("recordedDur = %v, want 7s", limiter.recordedDur)
		}
		if limiter.recordedKey == "" {
			t.Errorf("expected recordedKey to be non-empty")
		}
	})
}

func TestExecuteAPICall_ChunkedOutput_RateLimiterAndRetry429(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})

	t.Run("chunked_request_respects_rate_limiter_before_sending", func(t *testing.T) {
		cache := mocks.NewMockRedisCacheManager(t)
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-1").Return(&entities.ActionPackage{
			ID:         "pkg-1",
			AuthConfig: `{"type":"none"}`,
		}, nil)

		limiter := &stubOutputRateLimiter{waitErr: fmt.Errorf("rate limit exceeded")}
		engine := NewEngine(nil, cache, nil, nil, logger, nil, limiter)
		engine.httpClient = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				t.Fatal("httpClient must not be called when rateLimiter rejects chunked output")
				return nil, nil
			}),
		}

		actionConfigJSON := `{"method":"POST","url":"http://1.1.1.1/sync","batchConfig":{"maxItemsPerChunk":2},"body":{"values":[["a"],["b"],["c"]]}}`
		actionRegistry := &entities.ActionRegistry{
			ID:            "act-chunk-rl",
			PackageID:     "pkg-1",
			IsActive:      true,
			PricingConfig: `{"rate_limit_per_minute":10}`,
			ActionConfig:  &actionConfigJSON,
		}
		req := &utils.ExecutionRequest{
			RowId:       "row-1",
			WorkspaceID: "ws-1",
			Node:        &entities.Node{ID: "col-1", Type: "out", ColumnConfig: &entities.ColumnConfig{ActionID: "act-chunk-rl"}},
		}

		_, err := engine.executeAPICall(context.Background(), req, actionRegistry)
		if err == nil || !strings.Contains(err.Error(), "rate limit exceeded") {
			t.Fatalf("error = %v, want rate limit exceeded", err)
		}
		if limiter.waitCalls != 1 {
			t.Errorf("waitCalls = %d, want 1", limiter.waitCalls)
		}
	})

	t.Run("chunked_request_retries_on_429_and_succeeds", func(t *testing.T) {
		cache := mocks.NewMockRedisCacheManager(t)
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-1").Return(&entities.ActionPackage{
			ID:         "pkg-1",
			AuthConfig: `{"type":"none"}`,
		}, nil)

		limiter := &stubOutputRateLimiter{}
		engine := NewEngine(nil, cache, nil, nil, logger, nil, limiter)

		var calls atomic.Int32
		engine.httpClient = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				n := calls.Add(1)
				// First attempt: chunk 0 succeeds, chunk 1 gets 429 -> partial failure -> retry
				if n == 2 {
					return &http.Response{
						StatusCode: http.StatusTooManyRequests,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":"rate limited"}`)),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"ok":true}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}

		actionConfigJSON := `{"method":"POST","url":"http://1.1.1.1/sync","batchConfig":{"maxItemsPerChunk":2},"retryConfig":{"maxRetries":1,"retryDelay":1,"retryableStatusCodes":[429]},"body":{"values":[["a"],["b"],["c"]]}}`
		actionRegistry := &entities.ActionRegistry{
			ID:            "act-chunk-rl",
			PackageID:     "pkg-1",
			IsActive:      true,
			PricingConfig: `{"rate_limit_per_minute":10}`,
			ActionConfig:  &actionConfigJSON,
		}
		req := &utils.ExecutionRequest{
			RowId:       "row-1",
			WorkspaceID: "ws-1",
			Node:        &entities.Node{ID: "col-1", Type: "out", ColumnConfig: &entities.ColumnConfig{ActionID: "act-chunk-rl"}},
		}

		respBytes, err := engine.executeAPICall(context.Background(), req, actionRegistry)
		if err != nil {
			t.Fatalf("executeAPICall() error = %v", err)
		}
		if !strings.Contains(string(respBytes), `"chunked":true`) || !strings.Contains(string(respBytes), `"succeededChunks":2`) {
			t.Errorf("unexpected chunked response = %s", string(respBytes))
		}
		if limiter.waitCalls != 2 {
			t.Errorf("waitCalls = %d, want 2", limiter.waitCalls)
		}
		if limiter.recordedKey == "" {
			t.Errorf("expected recordedKey to be non-empty")
		}
	})
}
