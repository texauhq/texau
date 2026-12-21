package ratelimit

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// DripResumeTaskType is the Asynq task type used for non-blocking rate-limit retries.
const DripResumeTaskType = "workflow:drip_resume"

// ErrScheduledRetry indicates the execution was parked as scheduled_retry via workflow:drip_resume
// instead of sleeping in a worker goroutine.
var ErrScheduledRetry = errors.New("rate limit: scheduled retry via workflow:drip_resume")

// AcquireDecision is the non-blocking result of TryAcquire.
type AcquireDecision struct {
	Allowed    bool
	RetryAfter time.Duration
	Reason     string
}

// DripResumePayload carries the context needed to resume a parked cell/row via workflow:drip_resume.
type DripResumePayload struct {
	JobID           string `json:"jobId"`
	TableInstanceID string `json:"tableInstanceId"`
	WorkspaceID     string `json:"workspaceId"`
	OrganizationID  string `json:"organizationId,omitempty"`
	UserID          string `json:"userId,omitempty"`
	RowID           string `json:"rowId"`
	ColumnID        string `json:"columnId"`
	ActionID        string `json:"actionId,omitempty"`
	Provider        string `json:"provider,omitempty"`
	Attempt         int    `json:"attempt"`
	ScheduledAt     int64  `json:"scheduledAt"`
	ResumeAt        int64  `json:"resumeAt"`

	AgentRestricted        bool     `json:"agentRestricted,omitempty"`
	AgentApprovedColumnIDs []string `json:"agentApprovedColumnIds,omitempty"`
	AgentGrantID           string   `json:"agentGrantId,omitempty"`

	// DownstreamColumnIDs are the later columns of the parked job that read this column. The
	// resume runs them on the row after this column, so they do not stay skipped.
	DownstreamColumnIDs []string `json:"downstreamColumnIds,omitempty"`
}

type dripCallerKey struct{}

type dripDownstreamKey struct{}

// WithDripDownstream carries a lazy lookup of the columns a resume must run after the parked column.
func WithDripDownstream(ctx context.Context, downstream func() []string) context.Context {
	return context.WithValue(ctx, dripDownstreamKey{}, downstream)
}

// WithDripCaller carries the original caller identity to deferred retries.
func WithDripCaller(ctx context.Context, payload *entities.EventPayload) context.Context {
	return context.WithValue(ctx, dripCallerKey{}, payload)
}

func dripCaller(ctx context.Context) *entities.EventPayload {
	caller, _ := ctx.Value(dripCallerKey{}).(*entities.EventPayload)
	return caller
}

// DripScheduler enqueues delayed workflow:drip_resume tasks without blocking worker goroutines.
type DripScheduler interface {
	ScheduleDripResume(ctx context.Context, payload DripResumePayload, delay time.Duration) error
}

// ScheduleDripRetry stamps timing metadata on payload, enqueues a non-blocking workflow:drip_resume
// task via scheduler, and returns ErrScheduledRetry so callers can park the cell cleanly.
func ScheduleDripRetry(ctx context.Context, scheduler DripScheduler, payload DripResumePayload, delay time.Duration) error {
	if scheduler == nil {
		return errors.New("drip scheduler is nil")
	}
	if caller := dripCaller(ctx); caller != nil {
		if caller.OrganizationID != "" {
			payload.OrganizationID = caller.OrganizationID
		}
		if caller.UserID != "" {
			payload.UserID = caller.UserID
		}
		payload.AgentRestricted = payload.AgentRestricted || caller.AgentRestricted
		if caller.AgentRestricted || len(caller.AgentApprovedColumnIDs) > 0 {
			payload.AgentApprovedColumnIDs = caller.AgentApprovedColumnIDs
		}
		if caller.AgentRestricted || caller.AgentGrantID != "" {
			payload.AgentGrantID = caller.AgentGrantID
		}
	}
	if downstream, ok := ctx.Value(dripDownstreamKey{}).(func() []string); ok && downstream != nil && len(payload.DownstreamColumnIDs) == 0 {
		payload.DownstreamColumnIDs = downstream()
	}
	if delay < time.Second {
		delay = time.Second
	}
	now := time.Now().UTC()
	payload.ScheduledAt = now.Unix()
	payload.ResumeAt = now.Add(delay).Unix()
	if err := scheduler.ScheduleDripResume(ctx, payload, delay); err != nil {
		return err
	}
	return ErrScheduledRetry
}

// AcquireOrScheduleDrip uses TryAcquire and schedules a delayed retry when possible.
// It waits for permission for restricted callers or when the scheduler is unavailable
// or rejects the retry because of its restriction fields.
func AcquireOrScheduleDrip(ctx context.Context, rl ProviderRateLimiter, ds DripScheduler, cfg RateLimitConfig, payload DripResumePayload) error {
	if rl == nil {
		return nil
	}
	caller := dripCaller(ctx)
	if ds == nil || (caller != nil && caller.AgentRestricted) {
		return rl.WaitForPermission(ctx, cfg)
	}
	decision, err := rl.TryAcquire(ctx, cfg)
	if err != nil {
		return err
	}
	if decision == nil || decision.Allowed {
		return nil
	}
	err = ScheduleDripRetry(ctx, ds, payload, decision.RetryAfter)
	if errors.Is(err, errRestrictedDripResume) {
		return rl.WaitForPermission(ctx, cfg)
	}
	return err
}

// HTTPOutcomeKind separates rate-limit responses (429) from provider data-not-found responses.
type HTTPOutcomeKind string

const (
	HTTPOutcomeOK          HTTPOutcomeKind = "ok"
	HTTPOutcomeRateLimited HTTPOutcomeKind = "rate_limited"
	HTTPOutcomeNotFound    HTTPOutcomeKind = "not_found"
	HTTPOutcomeError       HTTPOutcomeKind = "error"
)

// HTTPOutcome is the classified outcome of an outbound provider HTTP response.
type HTTPOutcome struct {
	Kind       HTTPOutcomeKind
	RetryAfter time.Duration
}

// ClassifyHTTPOutcome separates 429 rate-limit responses from 404/400/422 not_found responses.
// A 429 response is NEVER classified as not_found even if its body mentions "not found".
func ClassifyHTTPOutcome(statusCode int, body string, retryAfterHeader string) HTTPOutcome {
	if statusCode == http.StatusTooManyRequests {
		return HTTPOutcome{
			Kind:       HTTPOutcomeRateLimited,
			RetryAfter: parseRetryAfterHeader(retryAfterHeader, 5*time.Second),
		}
	}
	if statusCode >= 200 && statusCode < 300 {
		return HTTPOutcome{Kind: HTTPOutcomeOK}
	}
	if statusCode == http.StatusNotFound {
		return HTTPOutcome{Kind: HTTPOutcomeNotFound}
	}
	if statusCode == http.StatusBadRequest || statusCode == http.StatusUnprocessableEntity {
		lower := strings.ToLower(body)
		for _, phrase := range []string{"not found", "not_found", "no results", "no data", "does not exist"} {
			if strings.Contains(lower, phrase) {
				return HTTPOutcome{Kind: HTTPOutcomeNotFound}
			}
		}
	}
	return HTTPOutcome{Kind: HTTPOutcomeError}
}

const maxRetryAfter = 24 * time.Hour

func parseRetryAfterHeader(header string, fallback time.Duration) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return fallback
	}
	if secs, err := strconv.ParseFloat(header, 64); err == nil && !math.IsNaN(secs) && !math.IsInf(secs, 0) && secs > 0 {
		if secs >= float64(maxRetryAfter/time.Second) {
			return maxRetryAfter
		}
		d := time.Duration(math.Ceil(secs)) * time.Second
		if d <= 0 || d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	if t, err := http.ParseTime(header); err == nil {
		if d := time.Until(t); d > 0 {
			if d > maxRetryAfter {
				return maxRetryAfter
			}
			return d
		}
	}
	return fallback
}
