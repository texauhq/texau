package consumer

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	redis "github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// ─── concurrencyLimitForPlan ─────────────────────────────────────────────────

func TestConcurrencyLimitForPlan(t *testing.T) {
	tests := []struct {
		planTier string
		want     int
	}{
		{"teams_plan", 10},
		{"starter_plan", 5},
		{"solo_plan", 3},
		{"", defaultConcurrencyLimit},
		{"unknown_plan", defaultConcurrencyLimit},
		{"FREE", defaultConcurrencyLimit}, // case-sensitive — no match
	}

	for _, tt := range tests {
		t.Run(tt.planTier, func(t *testing.T) {
			got := concurrencyLimitForPlanMap(defaultPlanConcurrencyLimit, tt.planTier)
			if got != tt.want {
				t.Errorf("concurrencyLimitForPlanMap(%q) = %d, want %d", tt.planTier, got, tt.want)
			}
		})
	}
}

func TestNewWorkspaceLimiter_ClonesConcurrencyLimitMap(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})
	input := map[string]int{
		"teams_plan":   11,
		"starter_plan": 7,
		"solo_plan":    4,
	}

	limiter := NewWorkspaceLimiter(newFakeRedis(), logger, input)
	input["teams_plan"] = 1

	if limiter.planConcurrencyLimit["teams_plan"] != 11 {
		t.Fatalf("limiter concurrency limit changed after caller mutation: got %d, want 11", limiter.planConcurrencyLimit["teams_plan"])
	}
}

// ─── fakeRedis stub ───────────────────────────────────────────────────────────

// fakeRedis is an in-memory stub that satisfies clients.RedisClient.
// It simulates the atomic ZSET acquire/heartbeat/release Lua scripts locally.
type fakeRedis struct {
	mu        sync.Mutex
	zsets     map[string]map[string]int64
	markers   map[string]bool
	evalCalls int
	evalErr   error // if set, Eval returns this error
}

func newFakeRedis() *fakeRedis {
	return &fakeRedis{
		zsets:   make(map[string]map[string]int64),
		markers: make(map[string]bool),
	}
}

func (f *fakeRedis) zset(key string) map[string]int64 {
	z, ok := f.zsets[key]
	if !ok {
		z = make(map[string]int64)
		f.zsets[key] = z
	}
	return z
}

// Eval simulates the ZSET Lua scripts used by WorkspaceLimiter:
//   - acquireScript:   5 args (max, now, cutoff, jobID, ttl) → returns int64 1 or 0
//   - heartbeatScript: 3 args (now, jobID, ttl)              → returns int64 1 or 0
//   - releaseJobScript: 1 arg (jobID)                        → removes jobID, returns ZCARD
//   - releaseScript:   0 args                                → removes one entry, returns ZCARD
func (f *fakeRedis) Eval(_ context.Context, _ string, keys []string, args ...interface{}) (interface{}, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.evalCalls++

	if f.evalErr != nil {
		return nil, f.evalErr
	}
	key := keys[0]
	z := f.zset(key)

	switch len(args) {
	case 5:
		// acquireScript: ARGV[1]=max, ARGV[2]=now, ARGV[3]=cutoff, ARGV[4]=jobID, ARGV[5]=ttl
		max := int(toInt64(args[0]))
		now := toInt64(args[1])
		cutoff := toInt64(args[2])
		jobID, _ := args[3].(string)

		for id, score := range z {
			if score <= cutoff {
				delete(z, id)
			}
		}
		if _, exists := z[jobID]; exists {
			z[jobID] = now
			return int64(1), nil
		}
		if len(z) < max {
			z[jobID] = now
			return int64(1), nil
		}
		return int64(0), nil

	case 3:
		// heartbeatScript: ARGV[1]=now, ARGV[2]=jobID, ARGV[3]=ttl
		now := toInt64(args[0])
		jobID, _ := args[1].(string)
		if _, exists := z[jobID]; exists {
			z[jobID] = now
			return int64(1), nil
		}
		return int64(0), nil

	case 1:
		// releaseJobScript: ARGV[1]=jobID
		jobID, _ := args[0].(string)
		delete(z, jobID)
		return int64(len(z)), nil

	default:
		// releaseScript: ZPOPMIN 1
		for id := range z {
			delete(z, id)
			break
		}
		return int64(len(z)), nil
	}
}

func (f *fakeRedis) Get(_ context.Context, _ string, _ *string) error { return nil }
func (f *fakeRedis) Set(_ context.Context, key string, _ string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.markers[key] = true
	return nil
}
func (f *fakeRedis) XAdd(_ context.Context, _ string, _ map[string]interface{}) (string, error) {
	return "", nil
}
func (f *fakeRedis) Subscribe(_ context.Context, _ ...string) *redis.PubSub { return nil }
func (f *fakeRedis) Publish(_ context.Context, _ string, _ string) error    { return nil }
func (f *fakeRedis) Del(_ context.Context, _ string) error                  { return nil }
func (f *fakeRedis) RawClient() *redis.Client                               { return nil }

func toInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case string:
		i, _ := strconv.ParseInt(n, 10, 64)
		return i
	}
	return 0
}

func newTestLimiter(r clients.RedisClient) *WorkspaceLimiter {
	logger := clients.NewLogger(&entities.Config{})
	return NewWorkspaceLimiter(r, logger, defaultPlanConcurrencyLimit)
}

// ─── TryAcquire ───────────────────────────────────────────────────────────────

func TestTryAcquire_EmptyWorkspaceID_AlwaysAllowed(t *testing.T) {
	limiter := newTestLimiter(newFakeRedis())
	got, err := limiter.TryAcquire(context.Background(), "", "teams_plan", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Error("empty workspaceID should always be allowed through")
	}
}

func TestTryAcquire_WithinLimit(t *testing.T) {
	tests := []struct {
		planTier string
		limit    int
	}{
		{"teams_plan", 10},
		{"starter_plan", 5},
		{"solo_plan", 3},
		{"", defaultConcurrencyLimit},
	}

	for _, tt := range tests {
		t.Run(tt.planTier, func(t *testing.T) {
			r := newFakeRedis()
			limiter := newTestLimiter(r)
			ctx := context.Background()

			// Fill all slots.
			for i := 0; i < tt.limit; i++ {
				got, err := limiter.TryAcquire(ctx, "ws-1", tt.planTier, "")
				if err != nil {
					t.Fatalf("slot %d: unexpected error: %v", i, err)
				}
				if !got {
					t.Fatalf("slot %d: expected acquired=true, got false", i)
				}
			}

			// One more must be rejected — workspace is at capacity.
			got, err := limiter.TryAcquire(ctx, "ws-1", tt.planTier, "")
			if err != nil {
				t.Fatalf("unexpected error at capacity: %v", err)
			}
			if got {
				t.Errorf("expected acquired=false at capacity (%d/%d), got true", tt.limit, tt.limit)
			}
		})
	}
}

func TestTryAcquire_IndependentWorkspaces(t *testing.T) {
	r := newFakeRedis()
	limiter := newTestLimiter(r)
	ctx := context.Background()

	// Fill ws-A to its solo_plan limit (3).
	for i := 0; i < 3; i++ {
		got, _ := limiter.TryAcquire(ctx, "ws-A", "solo_plan", "")
		if !got {
			t.Fatalf("slot %d for ws-A: expected true", i)
		}
	}
	// ws-A is full.
	got, _ := limiter.TryAcquire(ctx, "ws-A", "solo_plan", "")
	if got {
		t.Error("ws-A should be at capacity")
	}

	// ws-B on teams_plan must be completely unaffected.
	got, _ = limiter.TryAcquire(ctx, "ws-B", "teams_plan", "")
	if !got {
		t.Error("ws-B should not be affected by ws-A being at capacity")
	}
}

func TestTryAcquire_RedisError_AllowsThrough(t *testing.T) {
	r := newFakeRedis()
	r.evalErr = errors.New("redis connection lost")
	limiter := newTestLimiter(r)

	got, err := limiter.TryAcquire(context.Background(), "ws-1", "teams_plan", "")
	if err == nil {
		t.Error("expected an error to be returned on Redis failure")
	}
	if !got {
		t.Error("on Redis error, job must be allowed through (fail-open)")
	}
}

// ─── Release ──────────────────────────────────────────────────────────────────

func TestRelease_DecrementsCounter(t *testing.T) {
	r := newFakeRedis()
	limiter := newTestLimiter(r)
	ctx := context.Background()

	// Acquire all solo_plan slots (3).
	for i := 0; i < 3; i++ {
		limiter.TryAcquire(ctx, "ws-1", "solo_plan", "") //nolint:errcheck
	}
	// Full — next acquire fails.
	got, _ := limiter.TryAcquire(ctx, "ws-1", "solo_plan", "")
	if got {
		t.Fatal("precondition: should be at capacity before Release")
	}

	// Release one.
	limiter.Release(ctx, "ws-1")

	// Now one slot must be free again.
	got, _ = limiter.TryAcquire(ctx, "ws-1", "solo_plan", "")
	if !got {
		t.Error("after Release, one slot should be available")
	}
}

func TestRelease_EmptyWorkspaceID_IsNoOp(t *testing.T) {
	r := newFakeRedis()
	limiter := newTestLimiter(r)
	// Must not panic.
	limiter.Release(context.Background(), "")
}

func TestRelease_NeverGoesNegative(t *testing.T) {
	r := newFakeRedis()
	limiter := newTestLimiter(r)
	ctx := context.Background()

	// Release without any prior acquire.
	limiter.Release(ctx, "ws-fresh")
	limiter.Release(ctx, "ws-fresh")

	// Counter must be 0, not negative — slot should still be acquirable.
	got, _ := limiter.TryAcquire(ctx, "ws-fresh", "solo_plan", "")
	if !got {
		t.Error("counter must not go negative; slot should be acquirable after spurious releases")
	}
}

// The slot marker is written by the acquire script itself, so a job that got a slot always has
// its marker and a job refused at capacity has none.
func TestTryAcquire_LeavesJobSlotMarker(t *testing.T) {
	r := newFakeRedis()
	limiter := NewWorkspaceLimiter(r, clients.NewLogger(&entities.Config{}), map[string]int{"solo_plan": 1})
	ctx := context.Background()
	key := activeJobsKeyPrefix + "ws-1" + activeJobsKeySuffix

	got, err := limiter.TryAcquire(ctx, "ws-1", "solo_plan", "job-1")
	if err != nil || !got {
		t.Fatalf("first acquire = %v, %v; want true", got, err)
	}
	if _, ok := r.zsets[key]["job-1"]; !ok {
		t.Fatal("acquired slot has no job entry in ZSET")
	}

	got, _ = limiter.TryAcquire(ctx, "ws-1", "solo_plan", "job-2")
	if _, ok := r.zsets[key]["job-2"]; got || ok {
		t.Fatal("refused acquire must not leave a ZSET entry")
	}
}

func TestStrategicPlanConcurrencyLimitsAndPriorities(t *testing.T) {
	tests := []struct {
		planTier string
		wantCap  int
	}{
		{"trial_plan", 1},
		{"platform_plan", 2},
		{"cloud_plan", 5},
		{"enterprise_plan", 15},
		{"self_host_plan", 100},
	}
	for _, tt := range tests {
		if got := concurrencyLimitForPlanMap(defaultPlanConcurrencyLimit, tt.planTier); got != tt.wantCap {
			t.Errorf("defaultPlanConcurrencyLimit[%q] = %d, want %d", tt.planTier, got, tt.wantCap)
		}
	}

	if defaultPlanPriority["enterprise_plan"] <= defaultPlanPriority["cloud_plan"] ||
		defaultPlanPriority["cloud_plan"] <= defaultPlanPriority["platform_plan"] ||
		defaultPlanPriority["platform_plan"] <= defaultPlanPriority["trial_plan"] {
		t.Fatalf("unexpected priority ordering: %+v", defaultPlanPriority)
	}

	// Verify TryAcquireWithLimit overrides plan map limit.
	r := newFakeRedis()
	limiter := newTestLimiter(r)
	ctx := context.Background()

	got, err := limiter.TryAcquireWithLimit(ctx, "ws-plat", "platform_plan", "job-override-1", 1)
	if err != nil || !got {
		t.Fatalf("first TryAcquireWithLimit = %v, %v; want true", got, err)
	}
	got, _ = limiter.TryAcquireWithLimit(ctx, "ws-plat", "platform_plan", "job-override-2", 1)
	if got {
		t.Fatal("expected second slot to be rejected under explicitLimit=1 even though platform_plan default is 2")
	}
}

func TestWorkspaceLimiter_ZSET_HeartbeatPreventsExpiryAndStaleSlotExpires(t *testing.T) {
	r := newFakeRedis()
	limiter := newTestLimiter(r)
	now := time.Unix(1_700_000_000, 0)
	limiter.nowFunc = func() time.Time { return now }
	ctx := context.Background()

	// Acquire 1/1 slot for job-1.
	got, err := limiter.TryAcquireWithLimit(ctx, "ws-zset", "trial_plan", "job-1", 1)
	if err != nil || !got {
		t.Fatalf("initial acquire = %v, %v; want true", got, err)
	}

	// Advance 60s (< 90s stale threshold) and heartbeat job-1.
	now = now.Add(60 * time.Second)
	if err := limiter.HeartbeatJob(ctx, "ws-zset", "job-1"); err != nil {
		t.Fatalf("HeartbeatJob error: %v", err)
	}

	// Advance another 60s (120s since acquire, 60s since heartbeat): job-1 must still hold its slot.
	now = now.Add(60 * time.Second)
	got, err = limiter.TryAcquireWithLimit(ctx, "ws-zset", "trial_plan", "job-2", 1)
	if err != nil {
		t.Fatalf("second acquire error: %v", err)
	}
	if got {
		t.Fatal("expected job-1 to still hold slot after heartbeat refresh")
	}

	// Advance 95s without heartbeating job-1: job-1's ZSET score is now stale and must be pruned.
	now = now.Add(95 * time.Second)
	got, err = limiter.TryAcquireWithLimit(ctx, "ws-zset", "trial_plan", "job-2", 1)
	if err != nil || !got {
		t.Fatalf("expected stale job-1 slot to expire and allow job-2, got %v, %v", got, err)
	}
}
