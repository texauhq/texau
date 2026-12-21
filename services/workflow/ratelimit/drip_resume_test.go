package ratelimit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type recordingDripScheduler struct {
	mu    sync.Mutex
	calls []scheduledDripCall
	err   error
}

type scheduledDripCall struct {
	payload DripResumePayload
	delay   time.Duration
}

func (r *recordingDripScheduler) ScheduleDripResume(_ context.Context, payload DripResumePayload, delay time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.calls = append(r.calls, scheduledDripCall{payload: payload, delay: delay})
	return nil
}

func TestParseRateLimitConfig_Sub1RPSAndHourly(t *testing.T) {
	cfg := ParseRateLimitConfig(`{
		"rate_limit_per_second": 0.2,
		"rate_limit_per_minute": 12,
		"rate_limit_per_hour": 200,
		"rate_limit_per_day": 1000
	}`, "act-1")

	assert.InDelta(t, 0.2, cfg.RequestsPerSecond, 0.0001)
	assert.Equal(t, 12, cfg.PerMinuteLimit)
	assert.Equal(t, 200, cfg.PerHourLimit)
	assert.Equal(t, 1000, cfg.PerDayLimit)
}

func TestTryAcquire_Sub1RPSTokenBucketNonBlocking(t *testing.T) {
	// 0.2 RPS = 1 token every 5 seconds.
	// Single atomic Eval checks both action and provider buckets (KEYS has 8 entries = 2 buckets x 4 keys).
	var callCount int
	var seenKeys []string
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
			callCount++
			seenKeys = append(seenKeys, keys...)
			if callCount == 1 {
				return []interface{}{int64(1), int64(0), "ok"}, nil
			}
			return []interface{}{int64(0), int64(5000), "rps_bucket"}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	cfg := RateLimitConfig{
		ActionID:          "act-sub1",
		Provider:          "apollo",
		RequestsPerSecond: 0.2,
		PerHourLimit:      100,
		PerDayLimit:       500,
	}

	start := time.Now()
	d1, err := rl.TryAcquire(context.Background(), cfg)
	require.NoError(t, err)
	assert.True(t, d1.Allowed)
	assert.Zero(t, d1.RetryAfter)

	d2, err := rl.TryAcquire(context.Background(), cfg)
	require.NoError(t, err)
	assert.False(t, d2.Allowed)
	assert.Equal(t, 5*time.Second, d2.RetryAfter)
	assert.Equal(t, "rps_bucket", d2.Reason)
	assert.Less(t, time.Since(start), 200*time.Millisecond, "TryAcquire must be non-blocking")
	assert.Contains(t, seenKeys, "ratelimit:apollo:global:act:act-sub1:tb")
	assert.Contains(t, seenKeys, "ratelimit:apollo:global:tb")
}

func TestTryAcquire_HourlyAndDailyDenial(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			return []interface{}{int64(0), int64(1800000), "hour_limit"}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	d, err := rl.TryAcquire(context.Background(), RateLimitConfig{
		ActionID:     "act-hour",
		PerHourLimit: 50,
		PerDayLimit:  200,
	})
	require.NoError(t, err)
	assert.False(t, d.Allowed)
	assert.Equal(t, 30*time.Minute, d.RetryAfter)
	assert.Equal(t, "hour_limit", d.Reason)
}

type denyingDripRateLimiter struct {
	ProviderRateLimiter
	tryCalls  int
	waitCalls int
}

func (r *denyingDripRateLimiter) TryAcquire(context.Context, RateLimitConfig) (*AcquireDecision, error) {
	r.tryCalls++
	return &AcquireDecision{RetryAfter: time.Second}, nil
}

func (r *denyingDripRateLimiter) WaitForPermission(context.Context, RateLimitConfig) error {
	r.waitCalls++
	return nil
}

func TestAcquireOrScheduleDrip_RestrictedRun_WaitsForPermission(t *testing.T) {
	t.Run("restricted caller skips scheduling", func(t *testing.T) {
		limiter := &denyingDripRateLimiter{}
		scheduler := &recordingDripScheduler{}
		ctx := WithDripCaller(context.Background(), &entities.EventPayload{AgentRestricted: true})

		require.NoError(t, AcquireOrScheduleDrip(ctx, limiter, scheduler, RateLimitConfig{}, DripResumePayload{}))
		assert.Equal(t, 1, limiter.waitCalls)
		assert.Zero(t, limiter.tryCalls)
		assert.Empty(t, scheduler.calls)
	})

	t.Run("legacy scheduler rejects restricted payload", func(t *testing.T) {
		limiter := &denyingDripRateLimiter{}
		scheduler := NewRedisDripScheduler(nil, nil)
		payload := DripResumePayload{AgentRestricted: true}

		require.NoError(t, AcquireOrScheduleDrip(context.Background(), limiter, scheduler, RateLimitConfig{}, payload))
		assert.Equal(t, 1, limiter.waitCalls)
		assert.Equal(t, 1, limiter.tryCalls)
	})
}

func TestScheduleDripRetry_EnqueuesNonBlockingDripResume(t *testing.T) {
	sched := &recordingDripScheduler{}
	payload := DripResumePayload{
		JobID:           "job-1",
		TableInstanceID: "tbl-1",
		WorkspaceID:     "ws-1",
		RowID:           "row-1",
		ColumnID:        "col-1",
		ActionID:        "act-1",
		Provider:        "apollo",
		Attempt:         1,
	}

	err := ScheduleDripRetry(context.Background(), sched, payload, 15*time.Second)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrScheduledRetry))

	require.Len(t, sched.calls, 1)
	assert.Equal(t, 15*time.Second, sched.calls[0].delay)
	assert.Equal(t, "job-1", sched.calls[0].payload.JobID)
	assert.Equal(t, "row-1", sched.calls[0].payload.RowID)
	assert.Equal(t, "col-1", sched.calls[0].payload.ColumnID)
	assert.Greater(t, sched.calls[0].payload.ResumeAt, sched.calls[0].payload.ScheduledAt)
}

func TestScheduleDripRetry_EmptyCallerIDs_PreservesPayloadIdentity(t *testing.T) {
	ctx := WithDripCaller(context.Background(), &entities.EventPayload{})
	scheduler := &recordingDripScheduler{}
	payload := DripResumePayload{
		OrganizationID:         "org-1",
		UserID:                 "user-1",
		AgentRestricted:        true,
		AgentApprovedColumnIDs: []string{"col-1"},
		AgentGrantID:           "grant-1",
	}

	require.ErrorIs(t, ScheduleDripRetry(ctx, scheduler, payload, time.Second), ErrScheduledRetry)
	require.Len(t, scheduler.calls, 1)
	scheduled := scheduler.calls[0].payload
	assert.Equal(t, payload.OrganizationID, scheduled.OrganizationID)
	assert.Equal(t, payload.UserID, scheduled.UserID)
	assert.Equal(t, payload.AgentRestricted, scheduled.AgentRestricted)
	assert.Equal(t, payload.AgentApprovedColumnIDs, scheduled.AgentApprovedColumnIDs)
	assert.Equal(t, payload.AgentGrantID, scheduled.AgentGrantID)
}

func TestClassifyHTTPOutcome_Separates429FromNotFound(t *testing.T) {
	// 429 with "not found" in body MUST be classified as rate limited, NEVER not_found.
	o429 := ClassifyHTTPOutcome(429, `{"error":"user not found, rate limit exceeded"}`, "12")
	assert.Equal(t, HTTPOutcomeRateLimited, o429.Kind)
	assert.Equal(t, 12*time.Second, o429.RetryAfter)

	// 404 is not_found, NEVER rate limited.
	o404 := ClassifyHTTPOutcome(404, `{"error":"profile not found"}`, "")
	assert.Equal(t, HTTPOutcomeNotFound, o404.Kind)
	assert.Zero(t, o404.RetryAfter)

	// 422 with not found phrase is not_found.
	o422 := ClassifyHTTPOutcome(422, `{"message":"no results found for domain"}`, "")
	assert.Equal(t, HTTPOutcomeNotFound, o422.Kind)
}

func TestParseRetryAfterHeader_ClampsOverflowAndFarFuture(t *testing.T) {
	fallback := 5 * time.Second

	assert.Equal(t, maxRetryAfter, parseRetryAfterHeader("1e20", fallback))
	assert.Equal(t, maxRetryAfter, parseRetryAfterHeader("999999999999", fallback))
	assert.Equal(t, fallback, parseRetryAfterHeader("NaN", fallback))
	assert.Equal(t, fallback, parseRetryAfterHeader("+Inf", fallback))
	assert.Equal(t, fallback, parseRetryAfterHeader("-10", fallback))

	farFuture := time.Now().UTC().Add(365 * 24 * time.Hour).Format(http.TimeFormat)
	assert.Equal(t, maxRetryAfter, parseRetryAfterHeader(farFuture, fallback))

	assert.Equal(t, 30*time.Second, parseRetryAfterHeader("29.2", fallback))
}

func TestClassifyHTTPOutcome_NaNInfAndOverflowRetryAfter(t *testing.T) {
	oNaN := ClassifyHTTPOutcome(429, "", "NaN")
	assert.Equal(t, HTTPOutcomeRateLimited, oNaN.Kind)
	assert.Equal(t, 5*time.Second, oNaN.RetryAfter)

	oInf := ClassifyHTTPOutcome(429, "", "+Inf")
	assert.Equal(t, HTTPOutcomeRateLimited, oInf.Kind)
	assert.Equal(t, 5*time.Second, oInf.RetryAfter)

	oHuge := ClassifyHTTPOutcome(429, "", "99999999999999")
	assert.Equal(t, HTTPOutcomeRateLimited, oHuge.Kind)
	assert.Equal(t, 24*time.Hour, oHuge.RetryAfter)
}

func TestDripResumePayload_PreservesRestrictedCallerIdentity(t *testing.T) {
	var payload DripResumePayload
	require.NoError(t, json.Unmarshal([]byte(`{"userId":"caller","agentRestricted":true,"agentApprovedColumnIds":["col-1"],"agentGrantId":"grant-1"}`), &payload))
	scheduler := &recordingDripScheduler{}
	require.ErrorIs(t, ScheduleDripRetry(context.Background(), scheduler, payload, time.Second), ErrScheduledRetry)
	raw, err := json.Marshal(scheduler.calls[0].payload)
	require.NoError(t, err)
	var message map[string]any
	require.NoError(t, json.Unmarshal(raw, &message))
	assert.Equal(t, "caller", message["userId"])
	assert.Equal(t, true, message["agentRestricted"])
	assert.Equal(t, []any{"col-1"}, message["agentApprovedColumnIds"])
	assert.Equal(t, "grant-1", message["agentGrantId"])
}

func TestScheduleDripRetry_RestrictedCallerCannotEnterLegacyQueue(t *testing.T) {
	key := "agent-grant"
	ctx := WithDripCaller(context.Background(), &entities.EventPayload{
		OrganizationID:         "org",
		UserID:                 "caller",
		AgentRestricted:        true,
		AgentApprovedColumnIDs: []string{"col"},
		AgentGrantID:           key,
	})
	recorder := &recordingDripScheduler{}
	require.ErrorIs(t, ScheduleDripRetry(ctx, recorder, DripResumePayload{}, time.Second), ErrScheduledRetry)
	require.Len(t, recorder.calls, 1)
	payload := recorder.calls[0].payload
	assert.True(t, payload.AgentRestricted)
	assert.Equal(t, []string{"col"}, payload.AgentApprovedColumnIDs)
	assert.Equal(t, key, payload.AgentGrantID)
	assert.Equal(t, "caller", payload.UserID)
	assert.Equal(t, "org", payload.OrganizationID)
	require.ErrorIs(t, ScheduleDripRetry(ctx, NewRedisDripScheduler(nil, nil), DripResumePayload{}, time.Second), errRestrictedDripResume)
}
