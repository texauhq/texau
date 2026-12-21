package ratelimit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
)

type sharedMemoryRedis struct {
	mu   sync.Mutex
	vals map[string]string
	exp  map[string]time.Time
}

func newSharedMemoryRedis() *sharedMemoryRedis {
	return &sharedMemoryRedis{
		vals: make(map[string]string),
		exp:  make(map[string]time.Time),
	}
}

func (r *sharedMemoryRedis) Get(_ context.Context, key string, dest *string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if expAt, ok := r.exp[key]; ok && !expAt.IsZero() && time.Now().After(expAt) {
		delete(r.vals, key)
		delete(r.exp, key)
		return redis.Nil
	}
	v, ok := r.vals[key]
	if !ok {
		return redis.Nil
	}
	*dest = v
	return nil
}

func (r *sharedMemoryRedis) Set(_ context.Context, key, val string, ttl time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.vals[key] = val
	if ttl > 0 {
		r.exp[key] = time.Now().Add(ttl)
	}
	return nil
}

func (r *sharedMemoryRedis) XAdd(_ context.Context, _ string, _ map[string]interface{}) (string, error) {
	return "", nil
}
func (r *sharedMemoryRedis) Eval(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
	return []interface{}{int64(1), int64(0)}, nil
}
func (r *sharedMemoryRedis) Subscribe(_ context.Context, _ ...string) *redis.PubSub { return nil }
func (r *sharedMemoryRedis) Publish(_ context.Context, _, _ string) error           { return nil }
func (r *sharedMemoryRedis) Del(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.vals, key)
	delete(r.exp, key)
	return nil
}
func (r *sharedMemoryRedis) RawClient() *redis.Client { return nil }

var _ clients.RedisClient = (*sharedMemoryRedis)(nil)

func TestRateLimiter_DistributedRedis429RetryAfter(t *testing.T) {
	sharedRedis := newSharedMemoryRedis()
	scripts := &mockScriptRunner{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			return []interface{}{int64(1), int64(0)}, nil
		},
	}

	rl1 := &rateLimiter{
		redisClient: sharedRedis,
		scripts:     scripts,
		logger:      newTestLogger(),
		enabled:     true,
	}
	rl2 := &rateLimiter{
		redisClient: sharedRedis,
		scripts:     scripts,
		logger:      newTestLogger(),
		enabled:     true,
	}

	cfg := RateLimitConfig{
		ActionID:       "act-1",
		Provider:       "apollo",
		PerMinuteLimit: 60,
	}

	// Worker 1 records a 429 Retry-After from the provider.
	rl1.RecordExternalRateLimit(cfg.Key(), 500*time.Millisecond)

	// Worker 2 (fresh in-memory backoffState) must see the distributed Redis backoff and reject
	// when its wait budget is smaller than the remaining Retry-After.
	ctx := WithWaitBudget(context.Background(), 50*time.Millisecond)
	err := rl2.WaitForPermission(ctx, cfg)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrWaitBudgetExceeded), "expected ErrWaitBudgetExceeded from distributed Redis backoff, got %v", err)

	// Recording a shorter Retry-After must not shrink an active longer cooldown.
	rl2.RecordExternalRateLimit(cfg.Key(), 20*time.Millisecond)
	ctx2 := WithWaitBudget(context.Background(), 50*time.Millisecond)
	err2 := rl2.WaitForPermission(ctx2, cfg)
	require.Error(t, err2)
	require.True(t, errors.Is(err2, ErrWaitBudgetExceeded), "expected active longer cooldown not to be shrunk, got %v", err2)
}

func TestTryAcquire_DistributedRedis429Backoff(t *testing.T) {
	sharedRedis := newSharedMemoryRedis()
	var scriptCalls int
	scripts := &mockScriptRunner{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			scriptCalls++
			return []interface{}{int64(1), int64(0), "ok"}, nil
		},
	}

	rl1 := &rateLimiter{redisClient: sharedRedis, scripts: scripts, logger: newTestLogger(), enabled: true}
	rl2 := &rateLimiter{redisClient: sharedRedis, scripts: scripts, logger: newTestLogger(), enabled: true}

	cfg := RateLimitConfig{
		ActionID:          "act-2",
		Provider:          "apollo",
		RequestsPerSecond: 1,
	}

	rl1.RecordExternalRateLimit(cfg.Key(), 500*time.Millisecond)

	decision, err := rl2.TryAcquire(context.Background(), cfg)
	require.NoError(t, err)
	require.False(t, decision.Allowed, "TryAcquire on another pod must respect distributed Redis 429 backoff")
	require.Equal(t, "provider_429_backoff", decision.Reason)
	require.Greater(t, decision.RetryAfter, time.Duration(0))
	require.Equal(t, 0, scriptCalls, "TryAcquire should short-circuit before calling token bucket Lua script")
}

func TestWaitForPermission_EnforcesRequestsPerSecondAndHourlyLimits(t *testing.T) {
	t.Run("RPS_only_limit_not_bypassed", func(t *testing.T) {
		var calls int
		scripts := &mockScriptRunner{
			evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
				calls++
				return []interface{}{int64(0), int64(2000), "rps_bucket"}, nil
			},
		}
		rl := &rateLimiter{scripts: scripts, logger: newTestLogger(), enabled: true}

		ctx := WithWaitBudget(context.Background(), 50*time.Millisecond)
		err := rl.WaitForPermission(ctx, RateLimitConfig{
			ActionID:          "act-rps",
			RequestsPerSecond: 0.5,
		})
		require.Error(t, err)
		require.True(t, errors.Is(err, ErrWaitBudgetExceeded), "expected ErrWaitBudgetExceeded, got %v", err)
		require.Equal(t, 1, calls)
	})

	t.Run("hourly_only_limit_not_bypassed", func(t *testing.T) {
		var calls int
		scripts := &mockScriptRunner{
			evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
				calls++
				return []interface{}{int64(0), int64(1800000), "hour_limit"}, nil
			},
		}
		rl := &rateLimiter{scripts: scripts, logger: newTestLogger(), enabled: true}

		ctx := WithWaitBudget(context.Background(), 50*time.Millisecond)
		err := rl.WaitForPermission(ctx, RateLimitConfig{
			ActionID:     "act-hour",
			PerHourLimit: 100,
		})
		require.Error(t, err)
		require.True(t, errors.Is(err, ErrWaitBudgetExceeded), "expected ErrWaitBudgetExceeded, got %v", err)
		require.Equal(t, 1, calls)
	})
}
