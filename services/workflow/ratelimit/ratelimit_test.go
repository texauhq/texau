package ratelimit

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	pkglua "github.com/texauhq/texau-v3-workflows/pkg/lua"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// mockRedisClient implements clients.RedisClient for testing.
type mockRedisClient struct {
	evalFunc func(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error)
}

func (m *mockRedisClient) Get(_ context.Context, _ string, _ *string) error { return nil }
func (m *mockRedisClient) Set(_ context.Context, _ string, _ string, _ time.Duration) error {
	return nil
}
func (m *mockRedisClient) XAdd(_ context.Context, _ string, _ map[string]interface{}) (string, error) {
	return "", nil
}
func (m *mockRedisClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
	return m.evalFunc(ctx, script, keys, args...)
}
func (m *mockRedisClient) Subscribe(_ context.Context, _ ...string) *redis.PubSub { return nil }
func (m *mockRedisClient) Publish(_ context.Context, _ string, _ string) error    { return nil }
func (m *mockRedisClient) Del(_ context.Context, _ string) error                  { return nil }
func (m *mockRedisClient) RawClient() *redis.Client                               { return nil }

func newTestLogger() *clients.Logger {
	l := logrus.New()
	l.SetLevel(logrus.DebugLevel)
	return &clients.Logger{Logger: l}
}

// mockScriptRunner implements luaScriptRunner for tests by delegating to
// the mockRedisClient's evalFunc, bridging the old Eval-based test style.
type mockScriptRunner struct {
	evalFunc func(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error)
}

func (m *mockScriptRunner) EvalWithAutoReload(ctx context.Context, filename string, keys []string, args []interface{}) (interface{}, error) {
	return m.evalFunc(ctx, filename, keys, args...)
}

func newEnabledLimiter(rc clients.RedisClient) *rateLimiter {
	mrc := rc.(*mockRedisClient)
	return &rateLimiter{
		redisClient: rc,
		scripts: &mockScriptRunner{
			evalFunc: mrc.evalFunc,
		},
		logger:  newTestLogger(),
		enabled: true,
	}
}

func TestWaitForPermission_KillSwitch(t *testing.T) {
	rl := &rateLimiter{enabled: false, logger: newTestLogger()}
	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    100,
	})
	assert.NoError(t, err)
}

func TestWaitForPermission_ZeroLimits(t *testing.T) {
	// No Eval call should be made when limits are zero
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			t.Fatal("Eval should not be called when limits are zero")
			return nil, nil
		},
	}
	rl := newEnabledLimiter(rc)

	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 0,
		PerDayLimit:    0,
	})
	assert.NoError(t, err)
}

func TestWaitForPermission_Allowed(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			// {allowed=1, min_remaining=9, day_remaining=99, wait=0}
			return []interface{}{int64(1), int64(9), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    100,
	})
	assert.NoError(t, err)
}

func TestWaitForPermission_MinuteBlocked_ThenAllowed(t *testing.T) {
	call := 0
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			call++
			if call == 1 {
				// Blocked, wait 1 second
				return []interface{}{int64(0), int64(0), int64(99), int64(1)}, nil
			}
			// Second call: allowed
			return []interface{}{int64(1), int64(9), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	start := time.Now()
	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    100,
	})
	elapsed := time.Since(start)

	assert.NoError(t, err)
	assert.Equal(t, 2, call)
	// Should have waited at least 1s (the floor) plus some stagger
	assert.GreaterOrEqual(t, elapsed, 1*time.Second)
}

func TestWaitForPermission_DayBlocked_ThenAllowed(t *testing.T) {
	call := 0
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			call++
			if call == 1 {
				// Day limit hit, wait 1s
				return []interface{}{int64(0), int64(5), int64(0), int64(1)}, nil
			}
			return []interface{}{int64(1), int64(5), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    100,
	})
	assert.NoError(t, err)
	assert.Equal(t, 2, call)
}

func TestWaitForPermission_RedisError_FallsBackToInProcessLimit(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			return nil, errors.New("connection refused")
		},
	}
	rl := newEnabledLimiter(rc)
	cfg := RateLimitConfig{ActionID: "action-1", PerMinuteLimit: 1}

	// First call uses the burst, second must be limited instead of allowed.
	assert.NoError(t, rl.WaitForPermission(context.Background(), cfg))
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	assert.Error(t, rl.WaitForPermission(ctx, cfg))
}

// recordingLimiter allows everything and records the sliding keys and per-minute limits it saw.
func recordingLimiter(deny func(key string) bool) (*rateLimiter, *[]string, *[]int) {
	var keys []string
	var limits []int
	var mu sync.Mutex
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, k []string, args ...interface{}) (interface{}, error) {
			mu.Lock()
			defer mu.Unlock()
			for i := 0; i < len(k); i += 3 {
				keys = append(keys, k[i])
				limits = append(limits, args[4+i/3*4].(int))
			}
			if deny != nil && deny(k[0]) {
				return []interface{}{int64(0), int64(0), int64(0), int64(1)}, nil
			}
			return []interface{}{int64(1), int64(9), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)
	rl.fairSharePct = 20
	return rl, &keys, &limits
}

func TestKey_SameProviderSharesBucket(t *testing.T) {
	a := RateLimitConfig{ActionID: "a1"}.WithScope("hubspot", "ws1", "cred1")
	b := RateLimitConfig{ActionID: "a2"}.WithScope("hubspot", "ws1", "cred1")
	assert.Equal(t, a.Key(), b.Key())
	assert.NotEqual(t, a.Key(), RateLimitConfig{ActionID: "a1"}.WithScope("apollo", "ws1", "cred1").Key())
}

func TestWaitForPermission_OwnCredentialsDoNotShareAcrossWorkspaces(t *testing.T) {
	rl, keys, _ := recordingLimiter(nil)
	base := RateLimitConfig{ActionID: "a1", PerMinuteLimit: 100}
	assert.NoError(t, rl.WaitForPermission(context.Background(), base.WithScope("hubspot", "ws1", "credA")))
	assert.NoError(t, rl.WaitForPermission(context.Background(), base.WithScope("hubspot", "ws2", "credB")))
	assert.Equal(t, []string{
		"ratelimit:hubspot:cred:credA:act:a1:sliding", "ratelimit:hubspot:cred:credA:sliding",
		"ratelimit:hubspot:cred:credB:act:a1:sliding", "ratelimit:hubspot:cred:credB:sliding",
	}, *keys)
}

func TestWaitForPermission_SharedKeyAddsWorkspaceFairShare(t *testing.T) {
	rl, keys, limits := recordingLimiter(nil)
	cfg := RateLimitConfig{ActionID: "a1", PerMinuteLimit: 100}.WithScope("apollo", "ws1", "")
	assert.NoError(t, rl.WaitForPermission(context.Background(), cfg))
	assert.Equal(t, []string{
		"ratelimit:apollo:global:act:a1:sliding", "ratelimit:apollo:global:sliding", "ratelimit:apollo:ws:ws1:sliding",
	}, *keys)
	assert.Equal(t, []int{100, 100, 20}, *limits)
}

func TestFairShare_MinimumOne(t *testing.T) {
	rl := &rateLimiter{fairSharePct: 20}
	bs := rl.buckets(RateLimitConfig{PerMinuteLimit: 2}.WithScope("p", "ws", ""))
	assert.Equal(t, 1, bs[2].perMinuteLimit)
}

func TestScopeCredential_PlatformAccountIsShared(t *testing.T) {
	platformWS, otherWS := "platform-ws", "customer-ws"
	dm := &fakeKeyLookup{keys: map[string]*string{"platform-key": &platformWS, "own-key": &otherWS}}
	rl := &rateLimiter{dataManager: dm, platformWS: platformWS, logger: newTestLogger()}
	ctx := context.Background()
	assert.Equal(t, "", rl.ScopeCredential(ctx, "platform-key"))
	assert.Equal(t, "own-key", rl.ScopeCredential(ctx, "own-key"))
	assert.Equal(t, "", rl.ScopeCredential(ctx, ""))
	assert.Equal(t, "", rl.ScopeCredential(ctx, "missing")) // lookup error with no cache: shared
	rl.ScopeCredential(ctx, "platform-key")
	assert.Equal(t, 3, dm.calls, "platform-key lookup is cached")

	// Two workspaces using the platform key get the global bucket plus their own fair share.
	cfg := RateLimitConfig{ActionID: "a", PerMinuteLimit: 100}
	for _, ws := range []string{"w1", "w2"} {
		c := cfg.WithScope("apollo", ws, rl.ScopeCredential(ctx, "platform-key"))
		assert.Equal(t, "apollo:global", c.Key())
		assert.Equal(t, "apollo:ws:"+ws, rl.buckets(c)[2].key)
	}
}

type fakeKeyLookup struct {
	data.Manager
	keys  map[string]*string
	calls int
}

func (f *fakeKeyLookup) GetOrganizationApiKeyByID(_ context.Context, id string) (*entities.OrganizationApiKey, error) {
	f.calls++
	ws, ok := f.keys[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return &entities.OrganizationApiKey{ID: id, WorkspaceID: ws}, nil
}

func TestFallback_BurstIsSmall(t *testing.T) {
	rc := &mockRedisClient{evalFunc: func(context.Context, string, []string, ...interface{}) (interface{}, error) {
		return nil, errors.New("down")
	}}
	rl := newEnabledLimiter(rc)
	cfg := RateLimitConfig{ActionID: "a", PerMinuteLimit: 600}.WithScope("p", "w", "c")
	allowed := 0
	for i := 0; i < 30; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
		if rl.WaitForPermission(ctx, cfg) == nil {
			allowed++
		}
		cancel()
	}
	assert.LessOrEqual(t, allowed, 61, "burst is limit/10, not the full per-minute limit")
}

// --- real Redis tests (TEST_REDIS_ADDR, default localhost:6393) ---

func redisLimiter(t *testing.T, fairPct int) (*rateLimiter, *redis.Client) {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6393"
	}
	c := redis.NewClient(&redis.Options{Addr: addr})
	if err := c.Ping(context.Background()).Err(); err != nil {
		t.Skipf("redis not available at %s", addr)
	}
	c.FlushDB(context.Background())
	t.Cleanup(func() { c.FlushDB(context.Background()); _ = c.Close() })
	return &rateLimiter{
		scripts: pkglua.NewScriptRepository(c), logger: newTestLogger(), enabled: true, fairSharePct: fairPct,
	}, c
}

// try makes one non-waiting attempt; true when allowed.
func try(rl *rateLimiter, cfg RateLimitConfig) bool {
	vals, err := rl.checkBuckets(context.Background(), cfg, time.Now().UTC())
	if err != nil {
		panic(err)
	}
	return vals[0].(int64) == 1
}

func TestRedis_PerActionLimitEnforcedWhileProviderBucketShared(t *testing.T) {
	rl, c := redisLimiter(t, 20)
	hi := RateLimitConfig{ActionID: "hi", PerMinuteLimit: 10}.WithScope("hubspot", "w", "cred")
	lo := RateLimitConfig{ActionID: "lo", PerMinuteLimit: 3}.WithScope("hubspot", "w", "cred")
	// seed provider max with the high action, then lo gets exactly 3
	assert.True(t, try(rl, hi))
	for i := 0; i < 3; i++ {
		assert.True(t, try(rl, lo), "lo call %d", i)
	}
	assert.False(t, try(rl, lo), "lo is capped at its own limit")
	// provider bucket is shared: 1 (hi) + 3 (lo) recorded
	n, _ := c.ZCard(context.Background(), "ratelimit:hubspot:cred:cred:sliding").Result()
	assert.EqualValues(t, 4, n)
}

func TestRedis_LowLimitActionNotDeniedByOthersBelowItsLimit(t *testing.T) {
	rl, _ := redisLimiter(t, 20)
	hi := RateLimitConfig{ActionID: "hi", PerMinuteLimit: 100}.WithScope("hubspot", "w", "cred")
	lo := RateLimitConfig{ActionID: "lo", PerMinuteLimit: 5}.WithScope("hubspot", "w", "cred")
	for i := 0; i < 50; i++ { // far above lo's limit, below hi's
		assert.True(t, try(rl, hi))
	}
	assert.True(t, try(rl, lo), "lo has used none of its own budget")
}

func TestRedis_AtomicScriptRecordsNothingWhenAnyBucketDenies(t *testing.T) {
	rl, c := redisLimiter(t, 20)
	hi := RateLimitConfig{ActionID: "hi", PerMinuteLimit: 4}.WithScope("p", "w", "cred")
	lo := RateLimitConfig{ActionID: "lo", PerMinuteLimit: 2}.WithScope("p", "w", "cred")
	for i := 0; i < 4; i++ {
		assert.True(t, try(rl, hi)) // provider bucket now full (4/4)
	}
	lo.PerDayLimit = 10
	assert.False(t, try(rl, lo), "provider bucket denies")
	ctx := context.Background()
	n, _ := c.ZCard(ctx, "ratelimit:p:cred:cred:act:lo:sliding").Result()
	assert.EqualValues(t, 0, n, "action token not spent when provider bucket denied")
	keys, _ := c.Keys(ctx, "ratelimit:p:cred:cred:act:lo:day:*").Result()
	assert.Empty(t, keys, "daily counter not incremented on denial")
}

func TestRedis_SoftFairShare(t *testing.T) {
	rl, _ := redisLimiter(t, 20) // 100/min global -> 20 per workspace when contended
	cfg := func(ws string) RateLimitConfig {
		return RateLimitConfig{ActionID: "a", PerMinuteLimit: 100}.WithScope("apollo", ws, "")
	}
	// uncontended: one workspace may use well beyond its 20% share (until global is 50% used)
	n := 0
	for try(rl, cfg("w1")) && n < 100 {
		n++
	}
	assert.Greater(t, n, 20, "uncontended workspace is not capped at fair share")
	assert.LessOrEqual(t, n, 100)
	// now global is > 50% used (contended): w1 is over its share and denied, w2 still allowed
	assert.False(t, try(rl, cfg("w1")), "contended: w1 over its fair share")
	assert.True(t, try(rl, cfg("w2")), "contended: w2 is within its fair share")
}

func TestRedis_HTTPColumnsWithDifferentLimitsDoNotShare(t *testing.T) {
	rl, _ := redisLimiter(t, 20)
	a := RateLimitConfig{ActionID: "http:w:example.com:600", PerMinuteLimit: 600}
	b := RateLimitConfig{ActionID: "http:w:example.com:2", PerMinuteLimit: 2}
	for i := 0; i < 100; i++ {
		assert.True(t, try(rl, a))
	}
	assert.True(t, try(rl, b), "low-limit column unaffected by high-limit column's usage")
	assert.True(t, try(rl, b))
	assert.False(t, try(rl, b))
}

func TestRedis_DailyLimit(t *testing.T) {
	rl, _ := redisLimiter(t, 20)
	cfg := RateLimitConfig{ActionID: "a", PerDayLimit: 2}.WithScope("p", "w", "c")
	assert.True(t, try(rl, cfg))
	assert.True(t, try(rl, cfg))
	vals, _ := rl.checkBuckets(context.Background(), cfg, time.Now().UTC())
	assert.EqualValues(t, 0, vals[0])
	assert.EqualValues(t, 0, vals[2])
}

func TestWaitForPermission_ContextCancelled(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			// Always blocked, wait 60s
			return []interface{}{int64(0), int64(0), int64(0), int64(60)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := rl.WaitForPermission(ctx, RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    100,
	})
	assert.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestWaitForPermission_BackoffFromExternal429(t *testing.T) {
	callCount := 0
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			callCount++
			return []interface{}{int64(1), int64(9), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	// Record a 429 backoff for 1 second
	rl.RecordExternalRateLimit("action-1", 1*time.Second)

	start := time.Now()
	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    100,
	})
	elapsed := time.Since(start)

	assert.NoError(t, err)
	assert.Equal(t, 1, callCount)
	// Should have waited ~1s for the backoff
	assert.GreaterOrEqual(t, elapsed, 900*time.Millisecond)
}

func TestWaitForPermission_OnlyMinuteLimit(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, args ...interface{}) (interface{}, error) {
			return []interface{}{int64(1), int64(9), int64(0), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    0,
	})
	assert.NoError(t, err)
}

func TestWaitForPermission_OnlyDayLimit(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, args ...interface{}) (interface{}, error) {
			return []interface{}{int64(1), int64(0), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 0,
		PerDayLimit:    100,
	})
	assert.NoError(t, err)
}

func TestParseRateLimitConfig(t *testing.T) {
	tests := []struct {
		name     string
		json     string
		actionID string
		wantMin  int
		wantDay  int
	}{
		{
			name:     "both limits",
			json:     `{"rate_limit_per_minute":60,"rate_limit_per_day":10000,"credits":{"basic":10}}`,
			actionID: "action-1",
			wantMin:  60,
			wantDay:  10000,
		},
		{
			name:     "only minute",
			json:     `{"rate_limit_per_minute":30}`,
			actionID: "action-2",
			wantMin:  30,
			wantDay:  0,
		},
		{
			name:     "no rate limits",
			json:     `{"credits":{"basic":10}}`,
			actionID: "action-3",
			wantMin:  0,
			wantDay:  0,
		},
		{
			name:     "empty string",
			json:     "",
			actionID: "action-4",
			wantMin:  0,
			wantDay:  0,
		},
		{
			name:     "empty object",
			json:     "{}",
			actionID: "action-5",
			wantMin:  0,
			wantDay:  0,
		},
		{
			name:     "invalid json",
			json:     "not json",
			actionID: "action-6",
			wantMin:  0,
			wantDay:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := ParseRateLimitConfig(tt.json, tt.actionID)
			assert.Equal(t, tt.actionID, cfg.ActionID)
			assert.Equal(t, tt.wantMin, cfg.PerMinuteLimit)
			assert.Equal(t, tt.wantDay, cfg.PerDayLimit)
		})
	}
}

func TestRecordExternalRateLimit(t *testing.T) {
	rl := &rateLimiter{}

	rl.RecordExternalRateLimit("action-1", 5*time.Second)

	entry, ok := rl.backoffState.Load("action-1")
	assert.True(t, ok)
	bo := entry.(*backoffEntry)
	assert.WithinDuration(t, time.Now().Add(5*time.Second), bo.retryAfter, 100*time.Millisecond)
}

func TestWaitForPermission_PositionCounterReleasedOnSuccess(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			return []interface{}{int64(1), int64(9), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	config := RateLimitConfig{ActionID: "action-1", PerMinuteLimit: 10, PerDayLimit: 100}

	// Call multiple times sequentially — counter should return to 0 each time
	for i := 0; i < 3; i++ {
		err := rl.WaitForPermission(context.Background(), config)
		assert.NoError(t, err)
	}

	// Counter should be 0 after all calls complete
	counterVal, ok := rl.waitCounters.Load("action-1")
	assert.True(t, ok)
	assert.Equal(t, int64(0), counterVal.(*atomic.Int64).Load())
}

func TestWaitForPermission_PositionCounterReleasedOnContextCancel(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			// Always denied, wait 1s
			return []interface{}{int64(0), int64(0), int64(99), int64(1)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	// Short timeout — we only care that the counter is released, not that all attempts run
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	err := rl.WaitForPermission(ctx, RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 100,
		PerDayLimit:    100,
	})
	assert.Error(t, err)

	// Counter must be 0 — no leaked positions
	counterVal, _ := rl.waitCounters.Load("action-1")
	assert.Equal(t, int64(0), counterVal.(*atomic.Int64).Load())
}

func TestWaitForPermission_ConcurrentGoroutinesGetDifferentPositions(t *testing.T) {
	// Track the maximum concurrent counter value seen
	var maxPosition atomic.Int64
	var currentWaiters atomic.Int64

	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			pos := currentWaiters.Add(1)
			// Track the max concurrent position we've seen
			for {
				old := maxPosition.Load()
				if pos <= old || maxPosition.CompareAndSwap(old, pos) {
					break
				}
			}
			time.Sleep(10 * time.Millisecond) // simulate small latency
			currentWaiters.Add(-1)
			return []interface{}{int64(1), int64(9), int64(99), int64(0)}, nil
		},
	}
	rl := newEnabledLimiter(rc)

	config := RateLimitConfig{ActionID: "action-1", PerMinuteLimit: 100, PerDayLimit: 100}

	// Launch 5 goroutines concurrently
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := rl.WaitForPermission(context.Background(), config)
			assert.NoError(t, err)
		}()
	}
	wg.Wait()

	// Multiple goroutines should have been concurrent
	assert.Greater(t, maxPosition.Load(), int64(1))

	// All positions released
	counterVal, _ := rl.waitCounters.Load("action-1")
	assert.Equal(t, int64(0), counterVal.(*atomic.Int64).Load())
}

func TestWaitForPermission_UnexpectedResult_GracefulDegradation(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			return "unexpected", nil
		},
	}
	rl := newEnabledLimiter(rc)

	err := rl.WaitForPermission(context.Background(), RateLimitConfig{
		ActionID:       "action-1",
		PerMinuteLimit: 10,
		PerDayLimit:    100,
	})
	// Should allow through on unexpected result
	assert.NoError(t, err)
}

func TestScopeCredential_LookupErrorUsesStaleCache(t *testing.T) {
	platformWS, otherWS := "platform-ws", "customer-ws"
	dm := &fakeKeyLookup{keys: map[string]*string{"platform-key": &platformWS, "own-key": &otherWS}}
	rl := &rateLimiter{dataManager: dm, platformWS: platformWS, logger: newTestLogger()}
	ctx := context.Background()
	assert.Equal(t, "", rl.ScopeCredential(ctx, "platform-key"))
	assert.Equal(t, "own-key", rl.ScopeCredential(ctx, "own-key"))
	// expire both entries and break the lookup
	rl.platformAccs.Range(func(k, v any) bool {
		e := v.(platformEntry)
		e.expires = time.Now().Add(-time.Second)
		rl.platformAccs.Store(k, e)
		return true
	})
	dm.keys = map[string]*string{}
	assert.Equal(t, "", rl.ScopeCredential(ctx, "platform-key"), "stale platform entry stays shared")
	assert.Equal(t, "own-key", rl.ScopeCredential(ctx, "own-key"), "stale own entry stays own")
	assert.Equal(t, "", rl.ScopeCredential(ctx, "never-seen"), "no cache: shared fallback")
}

func TestWaitForPermission_JobWaitBudgetStopsWaiting(t *testing.T) {
	mrc := &mockRedisClient{evalFunc: func(context.Context, string, []string, ...interface{}) (interface{}, error) {
		return []interface{}{int64(0), int64(0), int64(1), int64(30)}, nil // denied, 30s wait
	}}
	rl := newEnabledLimiter(mrc)
	ctx := WithWaitBudget(context.Background(), 5*time.Second)
	start := time.Now()
	err := rl.WaitForPermission(ctx, RateLimitConfig{ActionID: "a", PerMinuteLimit: 10})
	assert.ErrorIs(t, err, ErrWaitBudgetExceeded)
	assert.Contains(t, err.Error(), "rate limit")
	assert.Less(t, time.Since(start), 2*time.Second, "returns instead of sleeping")
}

func TestWaitBudget_OverlappingWaitsCountOnce(t *testing.T) {
	b := &waitBudget{total: time.Minute}
	leave1, leave2 := b.enter(), b.enter()
	time.Sleep(50 * time.Millisecond)
	leave1()
	time.Sleep(50 * time.Millisecond)
	leave2()
	used := b.total - b.remaining()
	assert.GreaterOrEqual(t, used, 100*time.Millisecond)
	assert.Less(t, used, 190*time.Millisecond, "two overlapping waiters are not double-charged")
}

func TestWaitForPermission_DayDeniedFailsFastWithoutOwnDayLimit(t *testing.T) {
	calls := 0
	mrc := &mockRedisClient{evalFunc: func(context.Context, string, []string, ...interface{}) (interface{}, error) {
		calls++
		return []interface{}{int64(0), int64(0), int64(0), int64(7200)}, nil // provider daily ceiling denied
	}}
	rl := newEnabledLimiter(mrc)
	err := rl.WaitForPermission(context.Background(), RateLimitConfig{ActionID: "a", PerMinuteLimit: 10}) // PerDayLimit 0
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "try again in 2h")
	assert.Equal(t, 1, calls)
}

func TestWaitForPermission_CanceledCtxDoesNotEnterFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  RateLimitConfig
	}{
		{
			name: "day-only limit",
			cfg:  RateLimitConfig{ActionID: "day-only-act", PerDayLimit: 100},
		},
		{
			name: "minute and day limits",
			cfg:  RateLimitConfig{ActionID: "min-day-act", PerMinuteLimit: 60, PerDayLimit: 100},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			rc := &mockRedisClient{
				evalFunc: func(evalCtx context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
					// Simulate cancellation happening while Redis call is in flight.
					cancel()
					return nil, evalCtx.Err()
				},
			}
			rl := newEnabledLimiter(rc)

			err := rl.WaitForPermission(ctx, tc.cfg)
			assert.ErrorIs(t, err, context.Canceled)

			_, warned := rl.fallbackWarn.Load(tc.cfg.Key())
			assert.False(t, warned, "canceled context must not log Redis-unavailable fallback warning")
		})
	}
}

func TestWaitFallback_CanceledCtxDayOnlyLimit(t *testing.T) {
	rl := newEnabledLimiter(&mockRedisClient{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := rl.waitFallback(ctx, "day-only-act", bucket{
		key:            "day-only-act",
		perMinuteLimit: 0,
		perDayLimit:    100,
	}, nil)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestWaitForPermission_RedisErrorFallbackRespectsWaitBudget(t *testing.T) {
	rc := &mockRedisClient{
		evalFunc: func(_ context.Context, _ string, _ []string, _ ...interface{}) (interface{}, error) {
			return nil, errors.New("connection refused")
		},
	}
	rl := newEnabledLimiter(rc)
	cfg := RateLimitConfig{ActionID: "budget-fallback-act", PerMinuteLimit: 1}

	// Consume the burst of 1 token immediately.
	assert.NoError(t, rl.WaitForPermission(context.Background(), cfg))

	// Next call requires waiting ~60s in-process; a 30ms job wait budget must bound it cleanly.
	ctx := WithWaitBudget(context.Background(), 30*time.Millisecond)
	start := time.Now()
	err := rl.WaitForPermission(ctx, cfg)
	assert.ErrorIs(t, err, ErrWaitBudgetExceeded)
	assert.Less(t, time.Since(start), time.Second, "fallback wait must be bounded by job wait budget")
}
