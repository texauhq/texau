package processor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	pkglua "github.com/texauhq/texau-v3-workflows/pkg/lua"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	// ComposioAuthType is the canonical auth_type value for Composio-backed connections and actions.
	ComposioAuthType = "composio"

	// ComposioMonthlyCapEnvVar configures the per-workspace calendar-month Composio call cap (0 = unlimited).
	ComposioMonthlyCapEnvVar = "COMPOSIO_MONTHLY_WORKSPACE_CAP"

	// DefaultComposioCapTTLSeconds is the TTL applied to monthly cap counter keys (35 days).
	DefaultComposioCapTTLSeconds int64 = 35 * 24 * 3600
)

var (
	// ErrComposioCapExceeded is returned when a workspace reaches its monthly Composio fair-use cap.
	// Callers should fail the affected cell/batch without aborting unrelated columns.
	ErrComposioCapExceeded = errors.New("composio monthly workspace fair-use cap exceeded")

	// ErrComposioRateLimited is returned when Composio or the upstream provider responds with HTTP 429.
	ErrComposioRateLimited = errors.New("composio rate limit exceeded")

	// ErrComposioUnavailable is returned when Composio is unreachable, times out, or responds with 5xx.
	ErrComposioUnavailable = errors.New("composio service unavailable")

	// ErrComposioNotConfigured is returned when Composio execution is attempted without a configured client.
	ErrComposioNotConfigured = errors.New("composio client is not configured")
)

// ComposioCapExceededError provides structured details when a workspace exceeds its monthly Composio cap.
type ComposioCapExceededError struct {
	WorkspaceID string
	Month       string
	Cap         int64
	Current     int64
}

func (e *ComposioCapExceededError) Error() string {
	if e == nil {
		return ErrComposioCapExceeded.Error()
	}
	return fmt.Sprintf(
		"composio monthly fair-use cap exceeded for workspace %s in %s (%d/%d calls)",
		e.WorkspaceID, e.Month, e.Current, e.Cap,
	)
}

func (e *ComposioCapExceededError) Unwrap() error {
	return ErrComposioCapExceeded
}

// ComposioLuaRunner abstracts Lua script execution so pkglua.ScriptRepository can be
// swapped with an in-memory atomic stub in unit/concurrency tests.
type ComposioLuaRunner interface {
	EvalWithAutoReload(ctx context.Context, filename string, keys []string, args []interface{}) (interface{}, error)
}

// ComposioExecutorConfig configures a ComposioExecutor instance.
type ComposioExecutorConfig struct {
	// MonthlyWorkspaceCap is the maximum Composio calls (tools/execute + proxy) per workspace
	// per calendar month. 0 means unlimited.
	MonthlyWorkspaceCap int64
	// CapTTLSeconds is the TTL for the Redis monthly counter key (defaults to DefaultComposioCapTTLSeconds).
	CapTTLSeconds int64
	// Now optionally overrides time.Now for deterministic month-key calculation in tests.
	Now func() time.Time
}

// ComposioExecutor executes Composio tool and proxy actions with atomic per-workspace
// monthly fair-use cap enforcement and clear cell-facing error mapping.
type ComposioExecutor struct {
	client        composio.Client
	scripts       ComposioLuaRunner
	monthlyCap    int64
	capTTLSeconds int64
	now           func() time.Time
}

// NewComposioExecutor constructs a ComposioExecutor with an injected Lua script runner.
func NewComposioExecutor(client composio.Client, scripts ComposioLuaRunner, cfg ComposioExecutorConfig) *ComposioExecutor {
	ttl := cfg.CapTTLSeconds
	if ttl <= 0 {
		ttl = DefaultComposioCapTTLSeconds
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	monthlyCap := cfg.MonthlyWorkspaceCap
	if monthlyCap < 0 {
		monthlyCap = 0
	}
	return &ComposioExecutor{
		client:        client,
		scripts:       scripts,
		monthlyCap:    monthlyCap,
		capTTLSeconds: ttl,
		now:           nowFn,
	}
}

// NewComposioExecutorWithRedis constructs a ComposioExecutor backed by pkglua.ScriptRepository.
func NewComposioExecutorWithRedis(client composio.Client, redisClient *redis.Client, cfg ComposioExecutorConfig) *ComposioExecutor {
	var scripts ComposioLuaRunner
	if redisClient != nil {
		scripts = pkglua.NewScriptRepository(redisClient)
	}
	return NewComposioExecutor(client, scripts, cfg)
}

// ParseComposioMonthlyCapFromEnv reads COMPOSIO_MONTHLY_WORKSPACE_CAP from the environment.
// Unset, empty, invalid, or negative values return 0 (unlimited).
func ParseComposioMonthlyCapFromEnv() int64 {
	raw := strings.TrimSpace(os.Getenv(ComposioMonthlyCapEnvVar))
	if raw == "" {
		return 0
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// IsComposioAction reports whether an action/connection auth_type is Composio-backed.
func IsComposioAction(authType string) bool {
	return strings.EqualFold(strings.TrimSpace(authType), ComposioAuthType)
}

// ShouldSkipGlobalEnrichmentCache reports whether an action must be excluded from the
// shared cross-tenant global enrichment cache. Composio actions are ALWAYS excluded (AG5)
// because they operate on tenant-scoped connected accounts and private app data.
func ShouldSkipGlobalEnrichmentCache(authType string) bool {
	return IsComposioAction(authType)
}

// isComposioActionConfig reports whether an action's ActionConfig declares provider == "composio".
func isComposioActionConfig(actionConfig map[string]interface{}) bool {
	if actionConfig == nil {
		return false
	}
	provider, ok := actionConfig["provider"].(string)
	if !ok {
		return false
	}
	return IsComposioAction(provider)
}

// ComposioCapKey builds the Redis counter key for a workspace in the UTC calendar month of t.
func ComposioCapKey(workspaceID string, t time.Time) string {
	return fmt.Sprintf("composio:cap:%s:%s", strings.TrimSpace(workspaceID), t.UTC().Format("2006-01"))
}

// CheckAndIncrementCap atomically checks and increments the workspace's monthly Composio call
// counter via pkg/lua's composio_cap_check.lua script.
// When MonthlyWorkspaceCap == 0 (unlimited), no Redis call is made and (0, nil) is returned.
func (e *ComposioExecutor) CheckAndIncrementCap(ctx context.Context, workspaceID string) (int64, error) {
	if e == nil {
		return 0, ErrComposioNotConfigured
	}
	if e.monthlyCap <= 0 {
		return 0, nil
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return 0, errors.New("composio cap check requires workspace_id")
	}
	if e.scripts == nil {
		return 0, errors.New("composio cap checker requires a Redis Lua script runner when monthly cap is enabled")
	}

	now := e.now().UTC()
	month := now.Format("2006-01")
	key := ComposioCapKey(wsID, now)

	res, err := e.scripts.EvalWithAutoReload(
		ctx,
		pkglua.ScriptComposioCapCheck,
		[]string{key},
		[]interface{}{e.monthlyCap, int64(1), e.capTTLSeconds},
	)
	if err != nil {
		return 0, fmt.Errorf("composio cap check failed: %w", err)
	}

	allowed, count, err := parseCapScriptResult(res)
	if err != nil {
		return 0, fmt.Errorf("composio cap check returned unexpected result: %w", err)
	}
	if !allowed {
		return count, &ComposioCapExceededError{
			WorkspaceID: wsID,
			Month:       month,
			Cap:         e.monthlyCap,
			Current:     count,
		}
	}
	return count, nil
}

// ExecuteComposioAction enforces the atomic monthly fair-use cap and invokes Composio's
// POST /v3/tools/execute/{tool_slug} endpoint.
func (e *ComposioExecutor) ExecuteComposioAction(
	ctx context.Context,
	workspaceID string,
	connectedAccountID string,
	toolSlug string,
	args map[string]any,
) (*composio.ExecuteToolResponse, error) {
	if e == nil || e.client == nil {
		return nil, ErrComposioNotConfigured
	}
	connID := strings.TrimSpace(connectedAccountID)
	if connID == "" {
		return nil, errors.New("composio connected_account_id is required")
	}
	slug := strings.TrimSpace(toolSlug)
	if slug == "" {
		return nil, errors.New("composio tool_slug is required")
	}

	if _, err := e.CheckAndIncrementCap(ctx, workspaceID); err != nil {
		return nil, err
	}

	resp, err := e.client.ExecuteTool(ctx, slug, composio.ExecuteToolRequest{
		ConnectedAccountID: connID,
		Arguments:          args,
	})
	if err != nil {
		e.refundCap(ctx, workspaceID)
		return nil, mapComposioError(err, slug)
	}
	if resp == nil {
		e.refundCap(ctx, workspaceID)
		return nil, fmt.Errorf("%w: empty response from composio tool %s", ErrComposioUnavailable, slug)
	}
	if !resp.Successful {
		e.refundCap(ctx, workspaceID)
		errMsg := strings.TrimSpace(fmt.Sprintf("%v", resp.Error))
		if resp.Error == nil || errMsg == "" {
			errMsg = "unknown tool execution error"
		}
		return resp, &composioToolExecutionError{Slug: slug, Message: errMsg}
	}
	return resp, nil
}

// refundCap decrements the workspace's monthly counter after a counted call failed, so failed
// calls do not consume fair-use quota. Best-effort: a Redis error is ignored (counter stays
// over-counted, which is the safe direction). No-op when the cap is unlimited.
func (e *ComposioExecutor) refundCap(ctx context.Context, workspaceID string) {
	wsID := strings.TrimSpace(workspaceID)
	if e == nil || e.monthlyCap <= 0 || e.scripts == nil || wsID == "" {
		return
	}
	_, _ = e.scripts.EvalWithAutoReload(
		context.WithoutCancel(ctx),
		pkglua.ScriptComposioCapCheck,
		[]string{ComposioCapKey(wsID, e.now())},
		[]interface{}{e.monthlyCap, int64(-1), e.capTTLSeconds},
	)
}

// ExecuteComposioProxy enforces the atomic monthly fair-use cap and invokes Composio's
// POST /v3.1/tools/execute/proxy endpoint.
func (e *ComposioExecutor) ExecuteComposioProxy(
	ctx context.Context,
	workspaceID string,
	connectedAccountID string,
	req composio.ExecuteProxyRequest,
) (*composio.ExecuteProxyResponse, error) {
	if e == nil || e.client == nil {
		return nil, ErrComposioNotConfigured
	}
	connID := strings.TrimSpace(connectedAccountID)
	if connID == "" {
		return nil, errors.New("composio connected_account_id is required")
	}
	if strings.TrimSpace(req.Endpoint) == "" {
		return nil, errors.New("composio proxy endpoint is required")
	}

	if _, err := e.CheckAndIncrementCap(ctx, workspaceID); err != nil {
		return nil, err
	}

	req.ConnectedAccountID = connID
	resp, err := e.client.ExecuteProxy(ctx, req)
	if err != nil {
		e.refundCap(ctx, workspaceID)
		return nil, mapComposioError(err, req.Endpoint)
	}
	if resp == nil {
		e.refundCap(ctx, workspaceID)
		return nil, fmt.Errorf("%w: empty response from composio proxy %s", ErrComposioUnavailable, req.Endpoint)
	}
	if resp.Status >= 400 {
		e.refundCap(ctx, workspaceID)
		return resp, mapComposioProxyStatusError(resp.Status, req.Endpoint)
	}
	return resp, nil
}

func mapComposioError(err error, target string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: request timed out for %s: %w", ErrComposioUnavailable, target, err)
	}

	var apiErr *composio.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.StatusCode == 429:
			if apiErr.RetryAfter > 0 {
				return fmt.Errorf("%w for %s (retry after %s): %w", ErrComposioRateLimited, target, apiErr.RetryAfter, apiErr)
			}
			return fmt.Errorf("%w for %s: %w", ErrComposioRateLimited, target, apiErr)
		case apiErr.StatusCode >= 500 || apiErr.StatusCode == 408:
			return fmt.Errorf("%w (HTTP %d) for %s: %w", ErrComposioUnavailable, apiErr.StatusCode, target, apiErr)
		case apiErr.StatusCode == 401 || apiErr.StatusCode == 403:
			return fmt.Errorf("composio authentication failed (HTTP %d) for %s — please reconnect the integration: %w", apiErr.StatusCode, target, apiErr)
		default:
			return fmt.Errorf("composio request failed (HTTP %d) for %s: %w", apiErr.StatusCode, target, apiErr)
		}
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		return fmt.Errorf("%w: network error for %s: %w", ErrComposioUnavailable, target, err)
	}

	return fmt.Errorf("composio execution failed for %s: %w", target, err)
}

type composioProxyStatusError struct {
	Status   int
	Endpoint string
}

func (e *composioProxyStatusError) Error() string {
	return fmt.Sprintf("composio proxy request failed (HTTP %d) for %s", e.Status, e.Endpoint)
}

type composioToolExecutionError struct {
	Slug    string
	Message string
}

func (e *composioToolExecutionError) Error() string {
	return fmt.Sprintf("composio tool %s failed: %s", e.Slug, e.Message)
}

var httpNotFoundPhrases = []string{
	"no_result", "no result", "not found", "no data found", "no matches found",
	"profile not found", "user not found", "company not found", "person not found",
	"email not found", "no records found", "no enrichment data", "data not available",
	"not_found", "no_data", "no information", "no_match", "unavailable",
	"invalid_datapoints", "invalid_email", "invalid_domain",
	"invalid_first_name", "invalid_last_name", "invalid_full_name",
	"does not exist", "no matching records",
}

func containsHTTPNotFoundPhrase(lower string) bool {
	for _, phrase := range httpNotFoundPhrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

func isComposioNotFoundError(err error) bool {
	var apiErr *composio.APIError
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == 404 {
			return true
		}
		if (apiErr.StatusCode == 400 || apiErr.StatusCode == 422) && containsHTTPNotFoundPhrase(strings.ToLower(apiErr.Message)) {
			return true
		}
		return false
	}
	var proxyErr *composioProxyStatusError
	if errors.As(err, &proxyErr) {
		return proxyErr.Status == 404
	}
	var toolErr *composioToolExecutionError
	if errors.As(err, &toolErr) {
		return containsHTTPNotFoundPhrase(strings.ToLower(toolErr.Message))
	}
	return false
}

func mapComposioProxyStatusError(status int, endpoint string) error {
	switch {
	case status == 429:
		return fmt.Errorf("%w for proxy %s (upstream HTTP 429)", ErrComposioRateLimited, endpoint)
	case status >= 500 || status == 408:
		return fmt.Errorf("%w for proxy %s (upstream HTTP %d)", ErrComposioUnavailable, endpoint, status)
	case status == 401 || status == 403:
		return fmt.Errorf("composio proxy authentication failed (HTTP %d) for %s — please reconnect the integration", status, endpoint)
	default:
		return &composioProxyStatusError{Status: status, Endpoint: endpoint}
	}
}

func parseCapScriptResult(res interface{}) (bool, int64, error) {
	items, ok := res.([]interface{})
	if !ok || len(items) < 2 {
		return false, 0, fmt.Errorf("expected 2-element slice, got %T", res)
	}
	allowedNum, err := toInt64(items[0])
	if err != nil {
		return false, 0, fmt.Errorf("invalid allowed flag: %w", err)
	}
	count, err := toInt64(items[1])
	if err != nil {
		return false, 0, fmt.Errorf("invalid count value: %w", err)
	}
	return allowedNum == 1, count, nil
}

func toInt64(v interface{}) (int64, error) {
	switch n := v.(type) {
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case float64:
		return int64(n), nil
	case string:
		return strconv.ParseInt(n, 10, 64)
	default:
		return 0, fmt.Errorf("unsupported numeric type %T", v)
	}
}

// composioNotConfiguredMessage is the user-facing error message when Composio execution is
// attempted without COMPOSIO_API_KEY configured.
const composioNotConfiguredMessage = "Composio is not configured (set COMPOSIO_API_KEY)"

func (e *Engine) composioRateConfigs(actionID string, actionRegistry *entities.ActionRegistry, workspaceID, connectedAccountID string) (own, platform ratelimit.RateLimitConfig, hasPlatform bool) {
	own = ratelimit.ParseRateLimitConfig(actionRegistry.PricingConfig, actionID).
		WithScope(actionRegistry.PackageID, workspaceID, connectedAccountID)
	if e.config != nil && e.config.ComposioPlatformRatePerMinute > 0 {
		platform = ratelimit.RateLimitConfig{ActionID: actionID, PerMinuteLimit: e.config.ComposioPlatformRatePerMinute}.
			WithScope("composio", workspaceID, "")
		hasPlatform = true
	}
	return own, platform, hasPlatform
}

// WaitComposioPermission gates one outbound Composio call in batch contexts where per-cell
// drip_resume does not apply (always uses blocking WaitForPermission).
func (e *Engine) WaitComposioPermission(ctx context.Context, actionID string, actionRegistry *entities.ActionRegistry, workspaceID, connectedAccountID string) error {
	if e == nil || e.rateLimiter == nil || actionRegistry == nil {
		return nil
	}
	own, platform, hasPlatform := e.composioRateConfigs(actionID, actionRegistry, workspaceID, connectedAccountID)
	if own.RequestsPerSecond > 0 || own.PerMinuteLimit > 0 || own.PerHourLimit > 0 || own.PerDayLimit > 0 {
		if err := e.rateLimiter.WaitForPermission(ctx, own); err != nil {
			return err
		}
	}
	if hasPlatform {
		return e.rateLimiter.WaitForPermission(ctx, platform)
	}
	return nil
}

func (e *Engine) resolveProviderKey(ctx context.Context, actionRegistry *entities.ActionRegistry, actionConfig map[string]any) string {
	if e != nil && e.cacheManager != nil && actionRegistry != nil && actionRegistry.PackageID != "" {
		if pkg, err := e.cacheManager.GetActionPackage(ctx, actionRegistry.PackageID); err == nil && pkg != nil && strings.TrimSpace(pkg.PackageKey) != "" {
			return canonicalProviderKey(pkg.PackageKey)
		}
	}
	if tk := strings.TrimSpace(utils.GetString(actionConfig, "toolkit")); tk != "" {
		return canonicalProviderKey(tk)
	}
	if actionRegistry != nil {
		return canonicalProviderKey(actionRegistry.PackageID)
	}
	return ""
}

func (e *Engine) waitComposioPermissionForCell(ctx context.Context, req *utils.ExecutionRequest, actionID string, actionRegistry *entities.ActionRegistry, connectedAccountID string) error {
	if e == nil || e.rateLimiter == nil || actionRegistry == nil {
		return nil
	}
	own, platform, hasPlatform := e.composioRateConfigs(actionID, actionRegistry, req.WorkspaceID, connectedAccountID)
	payload := ratelimit.DripResumePayload{
		JobID:           req.JobID,
		TableInstanceID: req.TableID,
		WorkspaceID:     req.WorkspaceID,
		OrganizationID:  req.OrganizationID,
		UserID:          req.UserID,
		RowID:           req.RowId,
		ColumnID:        req.Node.ID,
		ActionID:        actionID,
		Provider:        actionRegistry.PackageID,
		Attempt:         req.DripAttempt + 1,
	}
	if err := ratelimit.AcquireOrScheduleDrip(ctx, e.rateLimiter, e.dripSchedulerForRequest(req), own, payload); err != nil {
		return err
	}
	if hasPlatform {
		return ratelimit.AcquireOrScheduleDrip(ctx, e.rateLimiter, e.dripSchedulerForRequest(req), platform, payload)
	}
	return nil
}

// composio429Backoff is used because Composio does not surface the provider's Retry-After.
const composio429Backoff = 30 * time.Second

// NoteComposioError records a Composio 429 as a backoff on the account and platform buckets so
// other goroutines stop hammering the provider.
func (e *Engine) NoteComposioError(actionID string, actionRegistry *entities.ActionRegistry, workspaceID, connectedAccountID string, err error) {
	if e == nil || e.rateLimiter == nil || actionRegistry == nil || !errors.Is(err, ErrComposioRateLimited) {
		return
	}
	own, platform, hasPlatform := e.composioRateConfigs(actionID, actionRegistry, workspaceID, connectedAccountID)
	e.rateLimiter.RecordExternalRateLimit(own.Key(), composio429Backoff)
	if hasPlatform {
		e.rateLimiter.RecordExternalRateLimit(platform.Key(), composio429Backoff)
	}
}

// executeComposioAPICall routes a Composio-backed processor action through ComposioExecutor
// (either ExecuteComposioAction or ExecuteComposioProxy when actionConfig["mode"] == "proxy"),
// then maps the JSON response through processAPIResponse using outputParameterSchema / JSONPath.
// Global enrichment cache reads and writes are never performed for Composio actions (AG5).
func (e *Engine) executeComposioAPICall(
	ctx context.Context,
	req *utils.ExecutionRequest,
	actionID string,
	waterfallTemplateID string,
	isWaterfallProvider bool,
	richAPIVerified bool,
	actionRegistry *entities.ActionRegistry,
	actionConfig map[string]interface{},
	authCredentials map[string]interface{},
	waterfallTemplate *entities.WaterfallTemplate,
) (*utils.ExecutionResult, error) {
	cancelCredits := func() {
		creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
		if !req.SkipCreditDeduction && (!isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID)) {
			e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
		}
	}
	failWithCreditCancel := func(err error) (*utils.ExecutionResult, error) {
		cancelCredits()
		return utils.NewFailedResult(err), nil
	}

	if e.composioExecutor == nil {
		return failWithCreditCancel(errors.New(composioNotConfiguredMessage)) //nolint:staticcheck // user-facing message
	}

	connectedAccountID := strings.TrimSpace(utils.GetString(authCredentials, "composio_connected_account_id"))
	if connectedAccountID == "" {
		return failWithCreditCancel(errors.New("composio connected_account_id is required — please reconnect the integration"))
	}

	handleCallError := func(err error) (*utils.ExecutionResult, error) {
		e.NoteComposioError(actionID, actionRegistry, req.WorkspaceID, connectedAccountID, err)
		cancelCredits()
		if errors.Is(err, ErrComposioRateLimited) && e.dripSchedulerForRequest(req) != nil {
			if dripErr := ratelimit.ScheduleDripRetry(ctx, e.dripSchedulerForRequest(req), ratelimit.DripResumePayload{
				JobID:           req.JobID,
				TableInstanceID: req.TableID,
				WorkspaceID:     req.WorkspaceID,
				OrganizationID:  req.OrganizationID,
				UserID:          req.UserID,
				RowID:           req.RowId,
				ColumnID:        req.Node.ID,
				ActionID:        actionID,
				Provider:        actionRegistry.PackageID,
				Attempt:         req.DripAttempt + 1,
			}, composio429Backoff); errors.Is(dripErr, ratelimit.ErrScheduledRetry) {
				return nil, dripErr
			}
		}
		if isComposioNotFoundError(err) {
			return utils.NewNotFoundResult(err, map[string]any{"source": "composio"}), nil
		}
		return utils.NewFailedResult(err), nil
	}

	providerKey := e.resolveProviderKey(ctx, actionRegistry, actionConfig)
	if strings.EqualFold(providerKey, "salesforce") && IsSalesforceQuotaBreakerTripped(ctx, e.redisClient, req.WorkspaceID) {
		if e.dripSchedulerForRequest(req) != nil {
			if dripErr := ratelimit.ScheduleDripRetry(ctx, e.dripSchedulerForRequest(req), ratelimit.DripResumePayload{
				JobID:           req.JobID,
				TableInstanceID: req.TableID,
				WorkspaceID:     req.WorkspaceID,
				OrganizationID:  req.OrganizationID,
				UserID:          req.UserID,
				RowID:           req.RowId,
				ColumnID:        req.Node.ID,
				ActionID:        actionID,
				Provider:        providerKey,
				Attempt:         req.DripAttempt + 1,
			}, 5*time.Minute); errors.Is(dripErr, ratelimit.ErrScheduledRetry) {
				cancelCredits()
				return nil, dripErr
			}
		}
		return failWithCreditCancel(ErrSalesforceQuotaBreaker)
	}

	if err := e.waitComposioPermissionForCell(ctx, req, actionID, actionRegistry, connectedAccountID); err != nil {
		if errors.Is(err, ratelimit.ErrScheduledRetry) {
			cancelCredits()
			return nil, err
		}
		return failWithCreditCancel(err)
	}

	subOpts := e.buildComposioSubstitutionOptions(ctx, actionRegistry)
	mode := strings.ToLower(strings.TrimSpace(utils.GetString(actionConfig, "mode")))

	actionKey := actionID
	if actionRegistry != nil && strings.TrimSpace(actionRegistry.ActionKey) != "" {
		actionKey = actionRegistry.ActionKey
	}

	var respData any
	if mode == "proxy" {
		proxyReq, validationErrs, err := buildComposioProxyRequest(actionConfig, req, subOpts)
		if err != nil {
			return failWithCreditCancel(err)
		}
		if len(validationErrs) > 0 {
			return e.handleComposioValidationErrors(ctx, req, actionID, waterfallTemplateID, isWaterfallProvider, richAPIVerified, actionRegistry, waterfallTemplate, validationErrs), nil
		}

		if proxyReq.Body != nil {
			if bodyMap, ok := proxyReq.Body.(map[string]interface{}); ok {
				if gErr := GuardSequencerPayload(providerKey, bodyMap); gErr != nil {
					return failWithCreditCancel(gErr)
				}
			}
		}

		resp, err := e.composioExecutor.ExecuteComposioProxy(ctx, req.WorkspaceID, connectedAccountID, proxyReq)
		if resp != nil {
			respData = resp.Data
		}
		if providerKey == "salesforce" {
			CheckComposioSalesforceQuotaError(ctx, e.redisClient, req.WorkspaceID, err, respData)
		}
		if err != nil {
			return handleCallError(err)
		}
		respData = NormalizeCRMZeroMatchEnvelope(providerKey, actionKey, respData)
	} else {
		toolSlug := resolveComposioToolSlug(actionConfig, actionRegistry)
		if toolSlug == "" {
			return failWithCreditCancel(errors.New("composio action is missing tool_slug"))
		}

		args, validationErrs := buildComposioToolArguments(actionConfig, req, subOpts)
		if len(validationErrs) > 0 {
			return e.handleComposioValidationErrors(ctx, req, actionID, waterfallTemplateID, isWaterfallProvider, richAPIVerified, actionRegistry, waterfallTemplate, validationErrs), nil
		}

		if gErr := GuardSequencerPayload(providerKey, args); gErr != nil {
			return failWithCreditCancel(gErr)
		}

		resp, err := e.composioExecutor.ExecuteComposioAction(ctx, req.WorkspaceID, connectedAccountID, toolSlug, args)
		if resp != nil {
			respData = resp.Data
		}
		if providerKey == "salesforce" {
			CheckComposioSalesforceQuotaError(ctx, e.redisClient, req.WorkspaceID, err, respData)
		}
		if err != nil {
			return handleCallError(err)
		}
		lookupKey := actionKey
		if lookupKey == "" {
			lookupKey = toolSlug
		}
		respData = NormalizeCRMZeroMatchEnvelope(providerKey, lookupKey, respData)
	}

	responseBody, err := json.Marshal(map[string]any{"data": respData})
	if err != nil {
		return failWithCreditCancel(fmt.Errorf("failed to marshal composio response: %w", err))
	}

	return e.processAPIResponse(ctx, req, responseBody, false, actionRegistry, waterfallTemplate)
}

func (e *Engine) handleComposioValidationErrors(
	ctx context.Context,
	req *utils.ExecutionRequest,
	actionID string,
	waterfallTemplateID string,
	isWaterfallProvider bool,
	richAPIVerified bool,
	actionRegistry *entities.ActionRegistry,
	waterfallTemplate *entities.WaterfallTemplate,
	validationErrs []string,
) *utils.ExecutionResult {
	creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
	if !req.SkipCreditDeduction && (!isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID)) {
		e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
	}
	return utils.NewValidationFailedResult(utils.NewValidationError(validationErrs))
}

func (e *Engine) buildComposioSubstitutionOptions(ctx context.Context, actionRegistry *entities.ActionRegistry) utils.SubstitutionOptions {
	var validationSchema *utils.ValidationSchema
	var optionalFields map[string]bool
	fieldInputMappingMode := make(map[string]string)
	var templateDirectFields map[string]bool
	transformMap := utils.BuildTransformMapFromSchema("", e.logger, ctx)
	variableTypes := utils.BuildVariableTypesFromSchema("", e.logger, ctx)
	defaultValues := utils.BuildInputDefaultsFromSchema("", e.logger, ctx)

	if actionRegistry != nil && actionRegistry.InputParameterSchema != "" {
		schema, warnings, err := utils.ParseInputParameterSchema(actionRegistry.InputParameterSchema)
		if err != nil {
			if e.logger != nil {
				e.logger.WithError(ctx, err).Warn("Failed to parse input parameter schema for composio action")
			}
		} else {
			validationSchema = schema
			optionalFields = schema.OptionalFields()
			for _, w := range warnings {
				if e.logger != nil {
					e.logger.WithFields(ctx, map[string]interface{}{"warning": w}).Warn("Input parameter schema warning")
				}
			}
		}
		transformMap = utils.BuildTransformMapFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)
		variableTypes = utils.BuildVariableTypesFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)
		defaultValues = utils.BuildInputDefaultsFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)
		fieldInputMappingMode = utils.BuildFieldInputMappingModes(actionRegistry.InputParameterSchema)
		templateDirectFields = utils.TemplateDirectInputFields(actionRegistry.InputParameterSchema)
	}

	subOpts := utils.SubstitutionOptions{
		InputMappingMode:             utils.InputMappingModeColumnID,
		FieldInputMappingMode:        fieldInputMappingMode,
		TemplateDirectFields:         templateDirectFields,
		OptionalFields:               optionalFields,
		TransformMap:                 transformMap,
		VariableTypes:                variableTypes,
		DefaultValues:                defaultValues,
		DisableColumnMappingFallback: true,
	}
	if validationSchema != nil {
		schema := validationSchema
		subOpts.Validator = func(varName, value string, found bool) []string {
			return utils.ValidateParam(schema, varName, value, found)
		}
	}
	return subOpts
}

func resolveComposioToolSlug(actionConfig map[string]interface{}, actionRegistry *entities.ActionRegistry) string {
	if slug := strings.TrimSpace(utils.GetString(actionConfig, "tool_slug")); slug != "" {
		return slug
	}
	if slug := strings.TrimSpace(utils.GetString(actionConfig, "toolSlug")); slug != "" {
		return slug
	}
	if actionRegistry != nil {
		return strings.TrimSpace(actionRegistry.ActionKey)
	}
	return ""
}

func buildComposioToolArguments(
	actionConfig map[string]interface{},
	req *utils.ExecutionRequest,
	subOpts utils.SubstitutionOptions,
) (map[string]any, []string) {
	var templateMap map[string]interface{}
	if argMap, ok := actionConfig["arguments"].(map[string]interface{}); ok {
		templateMap = argMap
	} else if bodyMap, ok := actionConfig["body"].(map[string]interface{}); ok {
		templateMap = bodyMap
	} else if req != nil && req.Node != nil && req.Node.ColumnConfig != nil && len(req.Node.ColumnConfig.InputMapping) > 0 {
		templateMap = make(map[string]interface{}, len(req.Node.ColumnConfig.InputMapping))
		for k := range req.Node.ColumnConfig.InputMapping {
			templateMap[k] = "{{" + k + "}}"
		}
	}

	if len(templateMap) == 0 {
		return map[string]any{}, nil
	}

	substituted, res := utils.SubstituteMap(templateMap, req, subOpts)
	pruned := utils.PruneNilAndEmpty(substituted)
	if prunedMap, ok := pruned.(map[string]interface{}); ok {
		return prunedMap, res.ValidationErrors
	}
	return map[string]any{}, res.ValidationErrors
}

func buildComposioProxyRequest(
	actionConfig map[string]interface{},
	req *utils.ExecutionRequest,
	subOpts utils.SubstitutionOptions,
) (composio.ExecuteProxyRequest, []string, error) {
	var validationErrs []string

	endpoint := strings.TrimSpace(utils.GetString(actionConfig, "endpoint"))
	if endpoint == "" {
		endpoint = strings.TrimSpace(utils.GetString(actionConfig, "url"))
	}
	if endpoint == "" {
		return composio.ExecuteProxyRequest{}, nil, errors.New("composio proxy action is missing endpoint")
	}
	endpoint, epRes, err := utils.SubstituteEndpointString(endpoint, req, subOpts, sanitizeComposioProxyEndpointValue)
	if err != nil {
		return composio.ExecuteProxyRequest{}, nil, err
	}
	validationErrs = append(validationErrs, epRes.ValidationErrors...)

	method := strings.ToUpper(strings.TrimSpace(utils.GetString(actionConfig, "method")))
	if method == "" {
		method = "GET"
	}

	var params []composio.ProxyParameter
	if queryMap, ok := actionConfig["query"].(map[string]interface{}); ok {
		substitutedQuery, qRes := utils.SubstituteMap(queryMap, req, subOpts)
		validationErrs = append(validationErrs, qRes.ValidationErrors...)
		for k, v := range substitutedQuery {
			if str, ok := utils.FormatScalarValue(v); ok {
				params = append(params, composio.ProxyParameter{Name: k, Value: str, In: "query"})
			}
		}
	}
	if headerMap, ok := actionConfig["headers"].(map[string]interface{}); ok {
		substitutedHeaders, hRes := utils.SubstituteMap(headerMap, req, subOpts)
		validationErrs = append(validationErrs, hRes.ValidationErrors...)
		for k, v := range substitutedHeaders {
			if str, ok := utils.FormatScalarValue(v); ok {
				params = append(params, composio.ProxyParameter{Name: k, Value: str, In: "header"})
			}
		}
	}

	var body any
	if rawBody, exists := actionConfig["body"]; exists && rawBody != nil {
		switch b := rawBody.(type) {
		case map[string]interface{}:
			subBody, bRes := utils.SubstituteMap(b, req, subOpts)
			validationErrs = append(validationErrs, bRes.ValidationErrors...)
			body = utils.PruneNilAndEmpty(subBody)
		case []interface{}:
			subBody, bRes := utils.SubstituteArray(b, req, subOpts)
			validationErrs = append(validationErrs, bRes.ValidationErrors...)
			body = utils.PruneNilAndEmpty(subBody)
		case string:
			subBody, bRes := utils.SubstituteString(b, req, subOpts)
			validationErrs = append(validationErrs, bRes.ValidationErrors...)
			body = subBody
		default:
			body = rawBody
		}
	}

	return composio.ExecuteProxyRequest{
		Endpoint:   endpoint,
		Method:     method,
		Body:       body,
		Parameters: params,
	}, validationErrs, nil
}

// sanitizeComposioProxyEndpointValue rejects path traversal and URL-control characters in
// substituted endpoint values and escapes the segment for safe inclusion in a URL path.
func sanitizeComposioProxyEndpointValue(varName, value string) (string, error) {
	if strings.TrimSpace(value) == "." || strings.Contains(value, "..") || strings.ContainsAny(value, "/?#\\") {
		return "", fmt.Errorf("invalid endpoint parameter %q: path traversal or reserved characters are not allowed", varName)
	}
	if unescaped, err := url.PathUnescape(value); err == nil {
		if strings.TrimSpace(unescaped) == "." || strings.Contains(unescaped, "..") || strings.ContainsAny(unescaped, "/?#\\") {
			return "", fmt.Errorf("invalid endpoint parameter %q: encoded path traversal or reserved characters are not allowed", varName)
		}
	}
	return url.PathEscape(value), nil
}
