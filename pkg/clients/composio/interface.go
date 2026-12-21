package composio

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const (
	// DefaultBaseURL is the default Composio REST API base URL.
	DefaultBaseURL = "https://backend.composio.dev/api"
	// DefaultTimeout is the default HTTP request timeout.
	DefaultTimeout = 30 * time.Second
	// DefaultMaxRetries is the default number of retries on 429/5xx/transient errors.
	DefaultMaxRetries = 3
	// MaxResponseBytes caps response body reads to 5 MiB to prevent unbounded memory growth.
	MaxResponseBytes = 5 * 1024 * 1024
)

// Config holds configuration for the Composio REST v3/v3.1 client.
type Config struct {
	// APIKey is sent via the x-api-key request header. Never logged or included in errors.
	APIKey string
	// BaseURL overrides the API base URL (defaults to DefaultBaseURL).
	BaseURL string
	// Timeout sets the HTTP client timeout (defaults to DefaultTimeout).
	Timeout time.Duration
	// MaxRetries sets the maximum number of retry attempts on 429/5xx responses
	// (0 defaults to DefaultMaxRetries; negative disables retries).
	MaxRetries int
	// HTTPClient optionally supplies a custom *http.Client. When nil, a new
	// *http.Client with Timeout is created.
	HTTPClient *http.Client
}

// Client defines the Composio REST v3/v3.1 API operations.
type Client interface {
	// HealthCheck verifies connectivity and API key validity against the Composio API.
	HealthCheck(ctx context.Context) error
	// CreateConnectLink initiates a hosted OAuth/connection link via POST /v3/connected_accounts/link.
	CreateConnectLink(ctx context.Context, req ConnectLinkRequest) (*ConnectLinkResponse, error)
	// ManagedAuthConfigID returns the ID of a Composio-managed auth config for the toolkit,
	// and creates one if the project has none. Connect links require an auth config ID.
	ManagedAuthConfigID(ctx context.Context, toolkit string) (string, error)
	// GetConnectedAccount fetches a connected account by ID via GET /v3/connected_accounts/{id}.
	GetConnectedAccount(ctx context.Context, connectedAccountID string) (*ConnectedAccount, error)
	// DeleteConnectedAccount removes a connected account via DELETE /v3/connected_accounts/{id}.
	DeleteConnectedAccount(ctx context.Context, connectedAccountID string) error
	// ExecuteTool invokes a Composio tool via POST /v3/tools/execute/{tool_slug}.
	ExecuteTool(ctx context.Context, toolSlug string, req ExecuteToolRequest) (*ExecuteToolResponse, error)
	// ExecuteProxy proxies an authenticated HTTP request via POST /v3.1/tools/execute/proxy.
	ExecuteProxy(ctx context.Context, req ExecuteProxyRequest) (*ExecuteProxyResponse, error)
}

// ConnectLinkRequest is the payload for POST /v3/connected_accounts/link.
type ConnectLinkRequest struct {
	AuthConfigID   string         `json:"auth_config_id,omitempty"`
	Toolkit        string         `json:"toolkit,omitempty"`
	UserID         string         `json:"user_id"`
	CallbackURL    string         `json:"callback_url,omitempty"`
	ConnectionData map[string]any `json:"connection_data,omitempty"`
}

// ConnectLinkResponse is the response from POST /v3/connected_accounts/link.
type ConnectLinkResponse struct {
	ConnectedAccountID string `json:"connected_account_id"`
	RedirectURL        string `json:"redirect_url"`
	ExpiresAt          string `json:"expires_at,omitempty"`
}

// ConnectedAccountAuthConfig describes the auth config attached to a connected account.
type ConnectedAccountAuthConfig struct {
	ID         string `json:"id"`
	AuthScheme string `json:"auth_scheme,omitempty"`
}

// ConnectedAccountToolkit describes the toolkit attached to a connected account.
type ConnectedAccountToolkit struct {
	Slug string `json:"slug"`
}

// ConnectedAccount is the response from GET /v3/connected_accounts/{id}.
type ConnectedAccount struct {
	ID         string                      `json:"id"`
	Status     string                      `json:"status"`
	UserID     string                      `json:"user_id,omitempty"`
	AuthConfig *ConnectedAccountAuthConfig `json:"auth_config,omitempty"`
	Toolkit    *ConnectedAccountToolkit    `json:"toolkit,omitempty"`
	Data       map[string]any              `json:"data,omitempty"`
	CreatedAt  string                      `json:"created_at,omitempty"`
	UpdatedAt  string                      `json:"updated_at,omitempty"`
}

// ExecuteToolRequest is the payload for POST /v3/tools/execute/{tool_slug}.
type ExecuteToolRequest struct {
	ConnectedAccountID string         `json:"connected_account_id,omitempty"`
	UserID             string         `json:"user_id,omitempty"`
	EntityID           string         `json:"entity_id,omitempty"`
	Arguments          map[string]any `json:"arguments,omitempty"`
	Version            string         `json:"version,omitempty"`
	Text               string         `json:"text,omitempty"`
	CustomAuthParams   map[string]any `json:"custom_auth_params,omitempty"`
}

// ExecuteToolResponse is the response from POST /v3/tools/execute/{tool_slug}.
type ExecuteToolResponse struct {
	Data        map[string]any `json:"data,omitempty"`
	Error       any            `json:"error,omitempty"`
	Successful  bool           `json:"successful"`
	LogID       string         `json:"log_id,omitempty"`
	SessionInfo map[string]any `json:"session_info,omitempty"`
}

// ProxyParameter represents a header or query parameter passed to ExecuteProxy.
type ProxyParameter struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	In    string `json:"in"` // "header" or "query"
}

// ProxyBinaryBody represents a base64-encoded binary body for ExecuteProxy.
type ProxyBinaryBody struct {
	ContentType string `json:"content_type"`
	Base64      string `json:"base64"`
}

// ExecuteProxyRequest is the payload for POST /v3.1/tools/execute/proxy.
type ExecuteProxyRequest struct {
	ConnectedAccountID string           `json:"connected_account_id"`
	Endpoint           string           `json:"endpoint"`
	Method             string           `json:"method"`
	Body               any              `json:"body,omitempty"`
	Parameters         []ProxyParameter `json:"parameters,omitempty"`
	BinaryBody         *ProxyBinaryBody `json:"binary_body,omitempty"`
}

// ProxyBinaryData describes binary response metadata from ExecuteProxy.
type ProxyBinaryData struct {
	ContentType string `json:"content_type,omitempty"`
	Size        int64  `json:"size,omitempty"`
	URL         string `json:"url,omitempty"`
	ExpiresAt   string `json:"expires_at,omitempty"`
}

// ExecuteProxyResponse is the response from POST /v3.1/tools/execute/proxy.
type ExecuteProxyResponse struct {
	Status     int               `json:"status"`
	Data       any               `json:"data,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	BinaryData *ProxyBinaryData  `json:"binary_data,omitempty"`
}

// APIError represents a non-2xx HTTP error returned by the Composio API.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Retryable  bool
	RetryAfter time.Duration
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e == nil {
		return "composio: api error"
	}
	if e.Code != "" && e.Message != "" {
		return fmt.Sprintf("composio: api error (status %d, code %s): %s", e.StatusCode, e.Code, e.Message)
	}
	if e.Message != "" {
		return fmt.Sprintf("composio: api error (status %d): %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("composio: api error (status %d)", e.StatusCode)
}

// IsRetryable reports whether the error is eligible for retry.
func (e *APIError) IsRetryable() bool {
	return e != nil && e.Retryable
}
