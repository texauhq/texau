package composio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseBackoff   = 250 * time.Millisecond
	defaultMaxBackoff    = 10 * time.Second
	defaultMaxRetryAfter = 30 * time.Second
	maxErrorMessageBytes = 512
	redactedToken        = "[REDACTED]"
)

// HTTPClient is the concrete HTTP implementation of Client.
type HTTPClient struct {
	apiKey        string
	baseURL       string
	httpClient    *http.Client
	maxRetries    int
	baseBackoff   time.Duration
	maxBackoff    time.Duration
	maxRetryAfter time.Duration
}

var _ Client = (*HTTPClient)(nil)

// NewClient constructs a new Composio REST v3/v3.1 HTTP client.
func NewClient(cfg Config) *HTTPClient {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	maxRetries := cfg.MaxRetries
	if maxRetries == 0 {
		maxRetries = DefaultMaxRetries
	} else if maxRetries < 0 {
		maxRetries = 0
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}

	return &HTTPClient{
		apiKey:        strings.TrimSpace(cfg.APIKey),
		baseURL:       baseURL,
		httpClient:    httpClient,
		maxRetries:    maxRetries,
		baseBackoff:   defaultBaseBackoff,
		maxBackoff:    defaultMaxBackoff,
		maxRetryAfter: defaultMaxRetryAfter,
	}
}

// HealthCheck verifies connectivity and API key validity against GET /v3/toolkits?limit=1.
func (c *HTTPClient) HealthCheck(ctx context.Context) error {
	if c.apiKey == "" {
		return errors.New("composio: API key is not configured")
	}
	return c.doJSON(ctx, http.MethodGet, "/v3/toolkits?limit=1", nil, nil)
}

// CreateConnectLink initiates a hosted connection link via POST /v3/connected_accounts/link.
func (c *HTTPClient) CreateConnectLink(ctx context.Context, req ConnectLinkRequest) (*ConnectLinkResponse, error) {
	if strings.TrimSpace(req.AuthConfigID) == "" && strings.TrimSpace(req.Toolkit) == "" {
		return nil, errors.New("composio: auth_config_id or toolkit is required")
	}
	if strings.TrimSpace(req.UserID) == "" {
		return nil, errors.New("composio: user_id is required")
	}
	var out ConnectLinkResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v3/connected_accounts/link", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ManagedAuthConfigID returns a Composio-managed auth config ID for the toolkit
// (GET /v3/auth_configs), and creates one when none exists (POST /v3/auth_configs).
func (c *HTTPClient) ManagedAuthConfigID(ctx context.Context, toolkit string) (string, error) {
	toolkit = strings.TrimSpace(toolkit)
	if toolkit == "" {
		return "", errors.New("composio: toolkit is required")
	}
	var list struct {
		Items []struct {
			ID                string `json:"id"`
			Status            string `json:"status"`
			IsComposioManaged bool   `json:"is_composio_managed"`
		} `json:"items"`
	}
	q := url.Values{"toolkit_slug": {toolkit}, "is_composio_managed": {"true"}}
	if err := c.doJSON(ctx, http.MethodGet, "/v3/auth_configs?"+q.Encode(), nil, &list); err != nil {
		return "", err
	}
	for _, it := range list.Items {
		if it.IsComposioManaged && it.ID != "" && !strings.EqualFold(it.Status, "DISABLED") {
			return it.ID, nil
		}
	}
	var created struct {
		AuthConfig struct {
			ID string `json:"id"`
		} `json:"auth_config"`
	}
	body := map[string]any{
		"toolkit":     map[string]string{"slug": toolkit},
		"auth_config": map[string]string{"type": "use_composio_managed_auth"},
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v3/auth_configs", body, &created); err != nil {
		return "", err
	}
	if created.AuthConfig.ID == "" {
		return "", errors.New("composio: auth config create returned no id")
	}
	return created.AuthConfig.ID, nil
}

// GetConnectedAccount fetches a connected account by ID via GET /v3/connected_accounts/{id}.
func (c *HTTPClient) GetConnectedAccount(ctx context.Context, connectedAccountID string) (*ConnectedAccount, error) {
	id := strings.TrimSpace(connectedAccountID)
	if id == "" {
		return nil, errors.New("composio: connected_account_id is required")
	}
	var out ConnectedAccount
	path := fmt.Sprintf("/v3/connected_accounts/%s", url.PathEscape(id))
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteConnectedAccount deletes a connected account via DELETE /v3/connected_accounts/{id}.
func (c *HTTPClient) DeleteConnectedAccount(ctx context.Context, connectedAccountID string) error {
	id := strings.TrimSpace(connectedAccountID)
	if id == "" {
		return errors.New("composio: connected_account_id is required")
	}
	path := fmt.Sprintf("/v3/connected_accounts/%s", url.PathEscape(id))
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

// ExecuteTool executes a Composio tool via POST /v3/tools/execute/{tool_slug}.
func (c *HTTPClient) ExecuteTool(ctx context.Context, toolSlug string, req ExecuteToolRequest) (*ExecuteToolResponse, error) {
	slug := strings.TrimSpace(toolSlug)
	if slug == "" {
		return nil, errors.New("composio: tool_slug is required")
	}
	var out ExecuteToolResponse
	path := fmt.Sprintf("/v3/tools/execute/%s", url.PathEscape(slug))
	if err := c.doJSON(ctx, http.MethodPost, path, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ExecuteProxy proxies an authenticated HTTP request via POST /v3.1/tools/execute/proxy.
func (c *HTTPClient) ExecuteProxy(ctx context.Context, req ExecuteProxyRequest) (*ExecuteProxyResponse, error) {
	if strings.TrimSpace(req.ConnectedAccountID) == "" {
		return nil, errors.New("composio: connected_account_id is required")
	}
	if strings.TrimSpace(req.Endpoint) == "" {
		return nil, errors.New("composio: endpoint is required")
	}
	if strings.TrimSpace(req.Method) == "" {
		return nil, errors.New("composio: method is required")
	}
	var out ExecuteProxyResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v3.1/tools/execute/proxy", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPClient) doJSON(ctx context.Context, method, path string, reqBody any, out any) error {
	var encodedBody []byte
	if reqBody != nil {
		var err error
		encodedBody, err = json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("composio: failed to marshal request: %w", err)
		}
	}

	endpoint := c.baseURL + path

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		var bodyReader io.Reader
		if encodedBody != nil {
			bodyReader = bytes.NewReader(encodedBody)
		}

		httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
		if err != nil {
			return c.sanitizeError(fmt.Errorf("composio: failed to create request: %w", err))
		}

		httpReq.Header.Set("Accept", "application/json")
		if encodedBody != nil {
			httpReq.Header.Set("Content-Type", "application/json")
		}
		if c.apiKey != "" {
			httpReq.Header.Set("x-api-key", c.apiKey)
		}

		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			sanitized := c.sanitizeError(err)
			if isIdempotentTransportRetryMethod(method) && attempt < c.maxRetries {
				if sleepErr := c.sleep(ctx, c.backoffDuration(attempt, 0)); sleepErr != nil {
					return sleepErr
				}
				continue
			}
			return fmt.Errorf("composio: request failed: %w", sanitized)
		}

		respBody, readErr := readLimited(resp.Body, MaxResponseBytes)
		_ = resp.Body.Close()

		if readErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("composio: failed to read response: %w", c.sanitizeError(readErr))
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if out == nil || len(bytes.TrimSpace(respBody)) == 0 {
				return nil
			}
			if err := json.Unmarshal(respBody, out); err != nil {
				return fmt.Errorf("composio: failed to decode response: %w", c.sanitizeError(err))
			}
			return nil
		}

		apiErr := c.parseAPIError(method, resp.StatusCode, resp.Header.Get("Retry-After"), respBody)
		if apiErr.Retryable && attempt < c.maxRetries {
			delay := c.backoffDuration(attempt, apiErr.RetryAfter)
			if sleepErr := c.sleep(ctx, delay); sleepErr != nil {
				return sleepErr
			}
			continue
		}
		return apiErr
	}

	return errors.New("composio: request exhausted retries")
}

func readLimited(r io.Reader, maxBytes int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("response body exceeded maximum size of %d bytes", maxBytes)
	}
	return data, nil
}

func isRetryableStatusForMethod(method string, statusCode int) bool {
	if statusCode == http.StatusTooManyRequests {
		return true
	}
	if method == http.MethodPost {
		return false
	}
	return statusCode >= 500 && statusCode <= 599
}

func isIdempotentTransportRetryMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodDelete
}

func (c *HTTPClient) parseAPIError(method string, statusCode int, retryAfterHeader string, body []byte) *APIError {
	apiErr := &APIError{
		StatusCode: statusCode,
		Retryable:  isRetryableStatusForMethod(method, statusCode),
		RetryAfter: c.parseRetryAfter(retryAfterHeader),
	}

	// Composio error responses can use {"error": {"message": ..., "slug": ...}},
	// {"error": "msg"}, or {"message": ..., "code": ...}.
	var structured struct {
		Message string          `json:"message"`
		Code    string          `json:"code"`
		Slug    string          `json:"slug"`
		Error   json.RawMessage `json:"error"`
	}
	if len(body) > 0 && json.Unmarshal(body, &structured) == nil {
		apiErr.Message = structured.Message
		apiErr.Code = structured.Code
		if apiErr.Code == "" {
			apiErr.Code = structured.Slug
		}
		if len(structured.Error) > 0 && string(structured.Error) != "null" {
			var errStr string
			if json.Unmarshal(structured.Error, &errStr) == nil && errStr != "" {
				if apiErr.Message == "" {
					apiErr.Message = errStr
				}
			} else {
				var errObj struct {
					Message string `json:"message"`
					Code    string `json:"code"`
					Slug    string `json:"slug"`
				}
				if json.Unmarshal(structured.Error, &errObj) == nil {
					if apiErr.Message == "" && errObj.Message != "" {
						apiErr.Message = errObj.Message
					}
					if apiErr.Code == "" {
						if errObj.Code != "" {
							apiErr.Code = errObj.Code
						} else {
							apiErr.Code = errObj.Slug
						}
					}
				}
			}
		}
	}

	if apiErr.Message == "" {
		raw := strings.TrimSpace(string(body))
		if len(raw) > maxErrorMessageBytes {
			raw = raw[:maxErrorMessageBytes] + "..."
		}
		if raw != "" {
			apiErr.Message = raw
		} else {
			apiErr.Message = http.StatusText(statusCode)
		}
	}

	apiErr.Message = c.scrubSecrets(apiErr.Message)
	apiErr.Code = c.scrubSecrets(apiErr.Code)
	return apiErr
}

func (c *HTTPClient) parseRetryAfter(val string) time.Duration {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0
	}

	var d time.Duration
	if secs, err := strconv.ParseFloat(val, 64); err == nil {
		if secs <= 0 {
			return 0
		}
		d = time.Duration(secs * float64(time.Second))
	} else if t, err := http.ParseTime(val); err == nil {
		d = time.Until(t)
		if d <= 0 {
			return 0
		}
	} else {
		return 0
	}

	if c.maxRetryAfter > 0 && d > c.maxRetryAfter {
		return c.maxRetryAfter
	}
	return d
}

func (c *HTTPClient) backoffDuration(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	base := c.baseBackoff
	if base <= 0 {
		base = defaultBaseBackoff
	}
	maxB := c.maxBackoff
	if maxB <= 0 {
		maxB = defaultMaxBackoff
	}

	delay := base
	for i := 0; i < attempt; i++ {
		if delay >= maxB/2 {
			delay = maxB
			break
		}
		delay *= 2
	}
	if delay > maxB {
		delay = maxB
	}

	// Equal jitter in [delay/2, delay].
	half := delay / 2
	if half <= 0 {
		return delay
	}
	return half + time.Duration(rand.Int64N(int64(half)+1))
}

func (c *HTTPClient) sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *HTTPClient) sanitizeError(err error) error {
	if err == nil {
		return nil
	}

	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		sanitizedURL := sanitizeURL(urlErr.URL)
		inner := c.sanitizeError(urlErr.Err)
		return &url.Error{
			Op:  urlErr.Op,
			URL: c.scrubSecrets(sanitizedURL),
			Err: inner,
		}
	}

	if c.apiKey != "" && strings.Contains(err.Error(), c.apiKey) {
		return errors.New(c.scrubSecrets(err.Error()))
	}
	return err
}

func (c *HTTPClient) scrubSecrets(s string) string {
	if s == "" {
		return s
	}
	if c.apiKey != "" {
		s = strings.ReplaceAll(s, c.apiKey, redactedToken)
	}
	return s
}

func sanitizeURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		// Strip query string defensively even if url.Parse fails.
		if idx := strings.IndexByte(raw, '?'); idx >= 0 {
			return raw[:idx]
		}
		return raw
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.User = nil
	return u.String()
}
