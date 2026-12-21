package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// maxResponseBytes is the largest response body accepted. Tests may lower it.
var maxResponseBytes int64 = 64 * 1024 * 1024

// maxUpstreamMessageBytes caps an error message copied from a response body.
const maxUpstreamMessageBytes = 500

const responseTooLargeMessage = "response larger than 64 MB; ask for fewer rows"

const hostedLoginMessage = "Login is available only on a self-hosted TexAu server. TEXAU_API_URL must point at that server and end in /api/v1."

// Client calls the TexAu REST API with the local session token.
type Client struct {
	cfg        Config
	tokens     TokenStore
	logger     *logrus.Logger
	httpClient *http.Client
	limiter    *rate.Limiter

	// actionVerdicts caches how each catalog action classifies, per workspace, for
	// actionVerdictTTL, so a session does not look the same action up on every tool call.
	verdictMu      sync.Mutex
	actionVerdicts map[string]cachedVerdict
	listedPackages map[string]listedPackage

	// budget is this process's session credit and run budget.
	budget *sessionBudget

	// api is what the client knows about the personal access token it uses, if any.
	api apiTokenState

	// credentialOverride, when non-nil, supplies an in-memory credential (used by hosted MCP)
	// without touching disk TokenStore files.
	credentialOverride *Credential
}

// listedPackage is one listedPackages entry: the action ids list_actions offers for a package.
type listedPackage struct {
	ids map[string]bool
	at  time.Time
}

// cachedVerdict is one actionVerdicts entry.
type cachedVerdict struct {
	v  verdict
	at time.Time
}

// actionVerdictTTL is how long a catalog action's classification is reused.
const actionVerdictTTL = 5 * time.Minute

func (c *Client) cachedActionVerdict(key string) (verdict, bool) {
	c.verdictMu.Lock()
	defer c.verdictMu.Unlock()
	e, ok := c.actionVerdicts[key]
	if !ok || time.Since(e.at) > actionVerdictTTL {
		return verdict{}, false
	}
	return e.v, true
}

func (c *Client) storeActionVerdict(key string, v verdict) {
	c.verdictMu.Lock()
	defer c.verdictMu.Unlock()
	if c.actionVerdicts == nil {
		c.actionVerdicts = map[string]cachedVerdict{}
	}
	c.actionVerdicts[key] = cachedVerdict{v: v, at: time.Now()}
}

// NewClient builds a client with a 30s timeout and a limiter of one request per second, burst 10.
func NewClient(cfg Config, tokens TokenStore, logger *logrus.Logger) *Client {
	if logger == nil {
		logger = logrus.New()
		logger.SetOutput(io.Discard)
	}
	return &Client{
		cfg:    cfg,
		tokens: tokens,
		logger: logger,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			// No redirect is followed: one to another host or from https to http is refused before
			// anything is sent there; one on the same host comes back as an error (see roundTrip).
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > 0 && (!strings.EqualFold(req.URL.Host, via[0].URL.Host) ||
					!strings.EqualFold(req.URL.Scheme, via[0].URL.Scheme)) {
					return errRedirectRefused
				}
				return http.ErrUseLastResponse
			},
		},
		limiter: rate.NewLimiter(rate.Every(time.Second), 10),
		budget:  newSessionBudget(cfg),
	}
}

// ResolveWorkspace returns arg if non-empty, else the configured workspace,
// else an invalid_arguments error telling the agent to call list_workspaces.
func (c *Client) ResolveWorkspace(ctx context.Context, arg string) (string, error) {
	if ws, isToken, err := c.tokenWorkspace(ctx); isToken {
		// An API token works in its own workspace only: it is the default, and any other is refused.
		if err != nil {
			return "", err
		}
		if arg != "" && !strings.EqualFold(arg, ws) {
			return "", &ToolError{Code: "invalid_arguments", Message: "texau-mcp is signed in with an API token for workspace " +
				ws + " and works only there; leave workspace_id out"}
		}
		if c.cfg.WorkspaceID != "" && !strings.EqualFold(c.cfg.WorkspaceID, ws) {
			return "", &ToolError{Code: "invalid_arguments", Message: "TEXAU_WORKSPACE_ID names another workspace than the " +
				"API token's (" + ws + "): the person must unset it or set it to the token's workspace"}
		}
		return ws, nil
	}
	if arg != "" {
		return arg, nil
	}
	if c.cfg.WorkspaceID != "" {
		return c.cfg.WorkspaceID, nil
	}
	return "", &ToolError{
		Code:    "invalid_arguments",
		Message: "workspace_id is required; call list_workspaces and pass workspace_id",
	}
}

// Do calls method on path (relative to APIURL, starting with "/") with query and a JSON body.
// Either query or body may be nil. It sends the bearer token and, when workspaceID is set,
// X-Workspace-Id, then decodes the response "data" member into out. out may be nil.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, workspaceID string, body, out any) error {
	return c.call(ctx, method, path, query, workspaceID, body, out, true)
}

// DoRaw is Do for handlers that write their body without the {"message","data"} envelope:
// it decodes the whole response body into out.
func (c *Client) DoRaw(ctx context.Context, method, path string, query url.Values, workspaceID string, body, out any) error {
	return c.call(ctx, method, path, query, workspaceID, body, out, false)
}

// DoPaced is Do for a tool that makes many calls in one invocation (import batches, polling):
// instead of failing at the local rate limit it waits for it, until ctx ends.
func (c *Client) DoPaced(ctx context.Context, method, path string, query url.Values, workspaceID string, body, out any) error {
	if err := c.waitLimiter(ctx); err != nil {
		return err
	}
	return c.send(ctx, method, path, query, workspaceID, body, out, true)
}

// DoRawPaced is DoRaw that waits for the local rate limit like DoPaced.
func (c *Client) DoRawPaced(ctx context.Context, method, path string, query url.Values, workspaceID string, body, out any) error {
	if err := c.waitPause(ctx, true); err != nil {
		return err
	}
	if err := c.waitLimiter(ctx); err != nil {
		return err
	}
	return c.send(ctx, method, path, query, workspaceID, body, out, false)
}

func (c *Client) waitLimiter(ctx context.Context) error {
	if err := c.limiter.Wait(ctx); err != nil {
		return &ToolError{Code: "rate_limited", Message: "local rate limit: no request slot before the deadline"}
	}
	return nil
}

// pacedKey marks a context whose calls wait for the local rate limit instead of failing.
type pacedKey struct{}

// withPacing makes every call made with ctx wait for the local rate limit (until ctx ends).
// Write tools run with it, so the limit can never stop one between two of its writes.
func withPacing(ctx context.Context) context.Context {
	return context.WithValue(ctx, pacedKey{}, true)
}

// writeTrackerKey carries the writeTracker of one tool call.
type writeTrackerKey struct{}

// writeTracker counts the writes of one tool call that reached the server: landed got a 2xx
// answer, maybe got no clear answer. A call with either is never reported as not started.
type writeTracker struct {
	mu     sync.Mutex
	landed int
	maybe  int
}

// withWriteTracker makes every write sent with ctx count in the returned tracker.
func withWriteTracker(ctx context.Context) (context.Context, *writeTracker) {
	t := &writeTracker{}
	return context.WithValue(ctx, writeTrackerKey{}, t), t
}

func (t *writeTracker) counts() (landed, maybe int) {
	if t == nil {
		return 0, 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.landed, t.maybe
}

func noteWrite(ctx context.Context, definite bool) {
	t, _ := ctx.Value(writeTrackerKey{}).(*writeTracker)
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if definite {
		t.landed++
	} else {
		t.maybe++
	}
}

// call applies the local rate limit, loads the token and performs the request. Outside a
// paced context it fails at once when no request slot is free.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, workspaceID string, body, out any, unwrapData bool) error {
	if err := c.waitPause(ctx, false); err != nil {
		return err
	}
	if paced, _ := ctx.Value(pacedKey{}).(bool); paced {
		if err := c.waitLimiter(ctx); err != nil {
			return err
		}
	} else if !c.limiter.Allow() {
		return &ToolError{Code: "rate_limited", Message: "local rate limit exceeded"}
	}
	return c.send(ctx, method, path, query, workspaceID, body, out, unwrapData)
}

// send loads the token and performs the request.
func (c *Client) send(ctx context.Context, method, path string, query url.Values, workspaceID string, body, out any, unwrapData bool) error {
	cred, err := c.credential()
	if err != nil {
		return tokenLoadError(err)
	}
	return c.roundTrip(ctx, method, path, query, workspaceID, body, cred.Token, out, unwrapData)
}

// errRedirectRefused stops a redirect to another host or scheme before anything is sent there.
var errRedirectRefused = errors.New("redirect to another host refused")

// redirectError is the error for an answer that redirects: texau-mcp follows none, because
// the request carries the token. Nothing was done at the redirect's target.
func redirectError() *ToolError {
	return &ToolError{Code: "upstream_error", Message: "the server answered with a redirect, which texau-mcp does not " +
		"follow (the request carries your token). Check that TEXAU_API_URL is the server's exact API address, " +
		"with https:// and ending in /api/v1"}
}

// Login posts email and password to /auth/login and saves the returned token.
// It returns the expiry string. The login body is the LocalAuthResponse itself, not a data envelope.
func (c *Client) Login(ctx context.Context, email, password string) (string, error) {
	if !c.limiter.Allow() {
		return "", &ToolError{Code: "rate_limited", Message: "local rate limit exceeded"}
	}
	var resp responses.LocalAuthResponse
	err := c.roundTrip(ctx, http.MethodPost, "/auth/login", nil, "", requests.LocalLoginRequest{
		Email:    email,
		Password: password,
	}, "", &resp, false)
	if err != nil {
		var te *ToolError
		if errors.As(err, &te) && te.Code == "not_found" {
			return "", &ToolError{Code: "not_found", Message: hostedLoginMessage}
		}
		if errors.As(err, &te) && te.Code == "token_expired" {
			return "", loginRejected(te.Message)
		}
		if errors.As(err, &te) && te.OutcomeUnknown {
			// Signing in changes nothing in the workspace: a failed answer is just a failure.
			return "", &ToolError{Code: "upstream_error", Message: "login failed: the server's answer could not be read; try again"}
		}
		return "", err
	}
	if strings.TrimSpace(resp.Token) == "" {
		return "", &ToolError{Code: "upstream_error", Message: "login response did not include a token"}
	}
	if err := c.tokens.Save(resp.Token, c.cfg.APIURL); err != nil {
		return "", err
	}
	return resp.ExpiresAt, nil
}

// Logout calls POST /auth/logout (best effort) and deletes the token file.
func (c *Client) Logout(ctx context.Context) error {
	// A token saved for another server, or with an insecure transport, is not sent: the file
	// is still deleted.
	cred, err := c.credential()
	token := cred.Token
	if err != nil && !errors.Is(err, ErrNoToken) && !errors.Is(err, ErrInsecureTokenFile) &&
		!errors.Is(err, ErrTokenOtherServer) && !errors.Is(err, ErrTokenNoServer) {
		c.logger.WithFields(logrus.Fields{
			"error": err.Error(),
		}).Warn("failed to read token before logout")
	}
	// An API token is not a session: there is nothing to sign out of on the server, and it
	// stays valid until it expires or someone revokes it in Settings → API tokens.
	if token != "" && !IsAPIToken(token) {
		if !c.limiter.Allow() {
			c.logger.WithFields(logrus.Fields{
				"code": "rate_limited",
			}).Debug("skipped logout request")
		} else if callErr := c.roundTrip(ctx, http.MethodPost, "/auth/logout", nil, c.cfg.WorkspaceID, nil, token, nil, false); callErr != nil {
			c.logger.WithFields(logrus.Fields{
				"error": callErr.Error(),
			}).Debug("logout request failed")
		}
	}
	return c.tokens.Delete()
}

func tokenLoadError(err error) error {
	if errors.Is(err, ErrNoToken) {
		return &ToolError{Code: "not_logged_in", Message: "not logged in; run texau-mcp login"}
	}
	if errors.Is(err, ErrInsecureTokenFile) {
		return &ToolError{Code: "not_logged_in", Message: "token file is readable by group or other; run chmod 600 on the token file"}
	}
	if errors.Is(err, ErrTokenOtherServer) {
		return &ToolError{Code: "not_logged_in", Message: "the saved sign-in was made for another server than " +
			"TEXAU_API_URL, so it is not sent there. Run texau-mcp login again with this TEXAU_API_URL (or set " +
			"TEXAU_API_URL back)"}
	}
	if errors.Is(err, ErrTokenNoServer) {
		return &ToolError{Code: "not_logged_in", Message: "the token file does not record which server it was made " +
			"for (an older texau-mcp wrote it), so it is not sent. Run texau-mcp login again"}
	}
	if errors.Is(err, ErrDamagedTokenFile) {
		return &ToolError{Code: "not_logged_in", Message: "the token file is damaged; run texau-mcp logout, then texau-mcp login again"}
	}
	return &ToolError{Code: "upstream_error", Message: "failed to read token"}
}

func (c *Client) roundTrip(ctx context.Context, method, path string, query url.Values, workspaceID string, body any, token string, out any, unwrapData bool) error {
	// A password or token never crosses the network in clear text without the opt-in.
	if token != "" || path == "/auth/login" {
		if err := c.cfg.TransportError(); err != nil {
			return err
		}
	}
	var bodyBytes []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return &ToolError{Code: "invalid_arguments", Message: "failed to encode request body"}
		}
		bodyBytes = encoded
	}
	endpoint, err := c.endpoint(path, query)
	if err != nil {
		return &ToolError{Code: "invalid_arguments", Message: "invalid request URL"}
	}

	attempts := 1
	if method == http.MethodGet {
		attempts = 2
	}
	// POST /run-estimate changes nothing: its failures are plain failures, not unknown outcomes.
	write := method != http.MethodGet && !strings.HasSuffix(path, "/run-estimate")
	unknown := func() error {
		noteWrite(ctx, false)
		return unknownOutcome()
	}
	for attempt := 0; attempt < attempts; attempt++ {
		status, respBody, retryAfter, callErr := c.exchange(ctx, method, endpoint, workspaceID, token, bodyBytes)
		if errors.Is(callErr, errRedirectRefused) {
			return redirectError()
		}
		if callErr == nil && status >= 300 && status < 400 {
			return redirectError()
		}
		if callErr != nil {
			var te *ToolError
			if errors.As(callErr, &te) {
				if write {
					// The answer was read in part (too large): the write was taken.
					return unknown()
				}
				return te
			}
			c.logger.WithFields(logrus.Fields{
				"method": method,
				"path":   path,
				"error":  callErr.Error(),
			}).Debug("upstream request failed")
			if ctx.Err() != nil || attempt+1 == attempts {
				break
			}
			continue
		}
		c.logger.WithFields(logrus.Fields{
			"method": method,
			"path":   path,
			"status": status,
		}).Debug("upstream request")
		if status < 200 || status >= 300 {
			// The personal access token refusals are definite: nothing was done.
			if te := agentRefusal(status, respBody, retryAfter, IsAPIToken(token)); te != nil {
				if pausesEveryRequest(te) {
					c.pauseFor(te.RetryAfterSeconds)
				}
				return te
			}
		}
		if write && (status == http.StatusInternalServerError || status == http.StatusBadGateway ||
			status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout) {
			// A proxy or load balancer answered, or the backend failed part way after it may have
			// committed: the write may have been applied.
			return unknown()
		}
		if status < 200 || status >= 300 {
			te := toolErrorForStatus(status, respBody)
			if status == http.StatusTooManyRequests && retryAfter > 0 {
				te.RetryAfterSeconds = retryAfter
				c.pauseFor(retryAfter)
			}
			return te
		}
		if write {
			noteWrite(ctx, true)
		}
		if IsAPIToken(token) {
			respBody = c.adoptAgentColumns(path, respBody)
		}
		if err := decodeResponse(respBody, out, unwrapData); err != nil {
			if write {
				// The server accepted the write; only its answer could not be read.
				return unknown()
			}
			return err
		}
		return nil
	}
	if write {
		// POST and PATCH are never retried, and a lost answer does not mean the write failed.
		return unknown()
	}
	return &ToolError{Code: "upstream_error", Message: "request failed"}
}

// unknownOutcome is the error for a write whose outcome texau-mcp cannot know.
func unknownOutcome() *ToolError {
	return &ToolError{Code: "upstream_error", Message: outcomeUnknownMessage, OutcomeUnknown: true}
}

func (c *Client) endpoint(path string, query url.Values) (string, error) {
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u, err := url.Parse(strings.TrimRight(c.cfg.APIURL, "/") + path)
	if err != nil {
		return "", err
	}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}

func (c *Client) exchange(ctx context.Context, method, endpoint, workspaceID, token string, body []byte) (int, []byte, int, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, nil, 0, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if intent := IntentFromContext(ctx); intent != "" {
		req.Header.Set(HeaderAgentIntent, intent)
	}
	// With an API token the workspace comes from the token: the header is never sent.
	if workspaceID != "" && !IsAPIToken(token) {
		req.Header.Set("X-Workspace-Id", workspaceID)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	buf, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return 0, nil, 0, err
	}
	if int64(len(buf)) > maxResponseBytes {
		return 0, nil, 0, &ToolError{Code: "upstream_error", Message: responseTooLargeMessage}
	}
	return resp.StatusCode, buf, retryAfterSeconds(resp.Header.Get("Retry-After")), nil
}

// retryAfterSeconds reads a Retry-After header given in seconds (at most a day); 0 otherwise.
func retryAfterSeconds(v string) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0
	}
	return min(n, 86400)
}

func loginRejected(message string) *ToolError {
	const suffix = "; run texau-mcp login"
	message = strings.TrimSuffix(message, suffix)
	message = strings.TrimSpace(message)
	if message == "" || message == "token expired" {
		message = "invalid email or password"
	}
	return &ToolError{Code: "invalid_arguments", Message: message}
}

func toolErrorForStatus(status int, body []byte) *ToolError {
	code := "upstream_error"
	fallback := fmt.Sprintf("upstream request failed with status %d", status)
	switch status {
	case http.StatusUnauthorized:
		code = "token_expired"
		fallback = "token expired; run texau-mcp login"
	case http.StatusPaymentRequired:
		code = "insufficient_credits"
		fallback = "insufficient credits"
	case http.StatusForbidden:
		code = "forbidden"
		fallback = "forbidden"
	case http.StatusNotFound:
		code = "not_found"
		fallback = "not found"
	case http.StatusTooManyRequests:
		code = "rate_limited"
		fallback = "rate limited"
	}
	msg := messageFromBody(body)
	if msg == "" {
		return &ToolError{Code: code, Message: fallback}
	}
	if code == "token_expired" && !strings.Contains(msg, "texau-mcp login") {
		msg += "; run texau-mcp login"
	}
	return &ToolError{Code: code, Message: msg, Upstream: true}
}

func messageFromBody(body []byte) string {
	if len(bytes.TrimSpace(body)) == 0 {
		return ""
	}
	// Most handlers answer {"message": ...}; middleware.HandleError answers
	// {"success": false, "error": ..., "code": ...}.
	var payload struct {
		Message string `json:"message"`
		Error   any    `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	msg := strings.TrimSpace(payload.Message)
	if msg == "" {
		if s, ok := payload.Error.(string); ok {
			msg = strings.TrimSpace(s)
		}
	}
	return validPrefix(msg, maxUpstreamMessageBytes)
}

func decodeResponse(body []byte, out any, unwrapData bool) error {
	if out == nil {
		return nil
	}
	payload := body
	if unwrapData {
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			return &ToolError{Code: "upstream_error", Message: "invalid JSON response"}
		}
		if len(bytes.TrimSpace(env.Data)) == 0 {
			return &ToolError{Code: "upstream_error", Message: "response missing data"}
		}
		payload = env.Data
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return &ToolError{Code: "upstream_error", Message: "failed to decode response"}
	}
	return nil
}
