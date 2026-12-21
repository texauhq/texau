package ratelimit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	pkglua "github.com/texauhq/texau-v3-workflows/pkg/lua"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"golang.org/x/time/rate"
)

// ProviderRateLimiter gates outbound API calls to stay within provider rate limits.
type ProviderRateLimiter interface {
	WaitForPermission(ctx context.Context, config RateLimitConfig) error
	// TryAcquire checks rate limits non-blockingly using Redis token bucket / hourly / daily limits.
	TryAcquire(ctx context.Context, config RateLimitConfig) (*AcquireDecision, error)
	// RecordExternalRateLimit stores a provider 429 Retry-After under a bucket key (RateLimitConfig.Key()).
	RecordExternalRateLimit(key string, retryAfter time.Duration)
	// ScopeCredential returns credentialID, or "" when it is a platform-workspace key shared by all
	// workspaces (so it gets the global bucket plus per-workspace fair share).
	ScopeCredential(ctx context.Context, credentialID string) string
}

// luaScriptRunner abstracts Lua script execution so the concrete pkglua.ScriptRepository
// can be swapped for a lightweight stub in unit tests.
type luaScriptRunner interface {
	EvalWithAutoReload(ctx context.Context, filename string, keys []string, args []interface{}) (interface{}, error)
}

// RateLimitConfig holds the rate limit values and the bucket scope of one call.
type RateLimitConfig struct {
	ActionID          string
	RequestsPerSecond float64
	PerMinuteLimit    int
	PerHourLimit      int
	PerDayLimit       int
	// Provider is the action's package key. When set, all actions of the provider share a bucket.
	// When empty the bucket is keyed by ActionID (used by the HTTP column).
	Provider string
	// WorkspaceID is used for the fair-share bucket on shared platform keys.
	WorkspaceID string
	// CredentialID is the workspace-owned credential (OAuth/BYOK account or Composio connected
	// account). Empty means the call uses a shared platform key.
	CredentialID string
}

// Key is the primary bucket key (also the 429 backoff key): per provider + credential for
// workspace-owned credentials, one global bucket per provider for shared platform keys.
func (c RateLimitConfig) Key() string {
	switch {
	case c.Provider == "":
		return c.ActionID
	case c.CredentialID != "":
		return c.Provider + ":cred:" + c.CredentialID
	default:
		return c.Provider + ":global"
	}
}

// WithScope returns c scoped to a provider and credential for the given workspace.
func (c RateLimitConfig) WithScope(provider, workspaceID, credentialID string) RateLimitConfig {
	c.Provider, c.WorkspaceID, c.CredentialID = provider, workspaceID, credentialID
	return c
}

// bucket modes, mirrored by pkg/lua/scripts/provider_rate_limit_multi.lua.
const (
	modePlain    = 0
	modeGrow     = 1 // limit = max limit ever seen for the bucket (provider-wide bucket)
	modeSoftGrow = 3 // enforced only while the bucket at index ref is contended
)

type bucket struct {
	key            string
	perMinuteLimit int
	perDayLimit    int
	mode           int
	ref            int // 1-based index of the bucket gating a soft bucket
}

// buckets lists every bucket a call must pass; they are checked and recorded atomically.
//   - HTTP columns (no Provider): one bucket keyed by ActionID.
//   - action bucket: enforces this action's own limits, so a low-limit action is never denied by
//     other actions' usage below its own limit.
//   - provider bucket (Key()): shared by all actions of the provider; its limit is the largest
//     per-action limit seen, i.e. the provider-wide ceiling.
//   - fair share (shared platform keys only): soft per-workspace cap, enforced only while the
//     provider bucket is above 50% usage, so an uncontended key can still be used fully.
func (rl *rateLimiter) buckets(c RateLimitConfig) []bucket {
	if c.Provider == "" {
		return []bucket{{key: c.Key(), perMinuteLimit: c.PerMinuteLimit, perDayLimit: c.PerDayLimit}}
	}
	bs := []bucket{
		{key: c.Key() + ":act:" + c.ActionID, perMinuteLimit: c.PerMinuteLimit, perDayLimit: c.PerDayLimit},
		{key: c.Key(), perMinuteLimit: c.PerMinuteLimit, perDayLimit: c.PerDayLimit, mode: modeGrow},
	}
	if c.CredentialID != "" || c.WorkspaceID == "" || c.PerMinuteLimit <= 0 {
		return bs
	}
	pct := rl.fairSharePct
	if pct < 1 {
		pct = 20
	}
	share := c.PerMinuteLimit * pct / 100
	if share < 1 {
		share = 1
	}
	return append(bs, bucket{key: c.Provider + ":ws:" + c.WorkspaceID, perMinuteLimit: share, mode: modeSoftGrow, ref: 2})
}

// backoffEntry tracks a 429 Retry-After received from a provider.
type backoffEntry struct {
	retryAfter time.Time
}

// rateLimiter is the concrete implementation backed by Redis.
type rateLimiter struct {
	redisClient  clients.RedisClient
	scripts      luaScriptRunner
	logger       *clients.Logger
	enabled      bool
	fairSharePct int
	dataManager  data.Manager
	platformWS   string
	platformAccs sync.Map // credential ID -> platformEntry
	fallback     sync.Map // bucket key -> *rate.Limiter, used when Redis is unavailable
	fallbackWarn sync.Map // bucket key -> time.Time of the last Redis-down warning
	backoffState sync.Map // actionID → *backoffEntry, stores 429 retry-after times from providers
	waitCounters sync.Map // actionID → *atomic.Int64, tracks how many goroutines are waiting per action
}

// NewProviderRateLimiter creates a new rate limiter (FX-compatible constructor).
func NewProviderRateLimiter(
	redisClient clients.RedisClient,
	logger *clients.Logger,
	config *entities.Config,
	dataManager data.Manager,
) ProviderRateLimiter {
	return &rateLimiter{
		redisClient: redisClient,
		scripts:     pkglua.NewScriptRepository(redisClient.RawClient()),
		logger:      logger,
		enabled:     config.RateLimiterEnabled,

		fairSharePct: config.RateLimitWorkspaceFairSharePct,
		dataManager:  dataManager,
		platformWS:   config.TexauWorkspaceID,
	}
}

type platformEntry struct {
	platform bool
	expires  time.Time
}

const platformAccountTTL = 10 * time.Minute

// ScopeCredential implements ProviderRateLimiter. Platform keys are OrganizationApiKey rows owned
// by the platform workspace; every workspace uses them, so they must not get a per-key bucket.
// Lookups are cached for platformAccountTTL; on a lookup error the stale entry is used, or the key is
// treated as shared when nothing is cached.
func (rl *rateLimiter) ScopeCredential(ctx context.Context, credentialID string) string {
	if credentialID == "" || rl.dataManager == nil || rl.platformWS == "" {
		return credentialID
	}
	cached, hasCached := rl.platformAccs.Load(credentialID)
	if hasCached {
		if e := cached.(platformEntry); time.Now().Before(e.expires) {
			if e.platform {
				return ""
			}
			return credentialID
		}
	}
	apiKey, err := rl.dataManager.GetOrganizationApiKeyByID(ctx, credentialID)
	if err != nil {
		// Never give a platform key its own full budget because of a transient lookup error:
		// reuse the last known answer (even expired), else assume shared.
		if hasCached && !cached.(platformEntry).platform {
			return credentialID
		}
		if !hasCached {
			rl.logger.WithFields(ctx, map[string]interface{}{
				"credential_id": credentialID,
				"error":         err.Error(),
			}).Warn("Credential lookup failed for rate limiting, treating as shared platform key")
		}
		return ""
	}
	platform := apiKey != nil && apiKey.WorkspaceID != nil && *apiKey.WorkspaceID == rl.platformWS
	rl.platformAccs.Store(credentialID, platformEntry{platform, time.Now().Add(platformAccountTTL)})
	if platform {
		return ""
	}
	return credentialID
}

// ParseRateLimitConfig extracts rate limit values from ActionRegistry.PricingConfig JSON.
// Returns zero-value limits if the fields are absent (no rate limiting for that action).
func ParseRateLimitConfig(pricingConfigJSON string, actionID string) RateLimitConfig {
	cfg := RateLimitConfig{ActionID: actionID}
	if pricingConfigJSON == "" {
		return cfg
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingConfigJSON), &parsed); err != nil {
		return cfg
	}

	if v, ok := parsed["rate_limit_per_second"].(float64); ok {
		cfg.RequestsPerSecond = v
	}
	if v, ok := parsed["rate_limit_per_minute"].(float64); ok {
		cfg.PerMinuteLimit = int(v)
	}
	if v, ok := parsed["rate_limit_per_hour"].(float64); ok {
		cfg.PerHourLimit = int(v)
	}
	if v, ok := parsed["rate_limit_per_day"].(float64); ok {
		cfg.PerDayLimit = int(v)
	}

	return cfg
}

// A large run on a busy key waits instead of failing fast: up to maxWaitAttempts retries within
// maxWaitTotal, then the call fails.
const (
	maxWaitAttempts = 20
	maxWaitTotal    = 10 * time.Minute
)

// ErrWaitBudgetExceeded is returned when a call (or the whole job, see WithWaitBudget) has waited
// as long as allowed. The message contains "rate limit" so data.error_converter classifies it as
// ErrorTypeRateLimit (retryable "try again in a few minutes").
var ErrWaitBudgetExceeded = errors.New("rate limit: wait budget exceeded")

// waitBudget bounds the wall-clock time a job spends with at least one goroutine waiting on the
// limiter. Overlapping waits of parallel rows count once, so a wide job is not penalised.
type waitBudget struct {
	mu     sync.Mutex
	total  time.Duration
	used   time.Duration
	active int
	since  time.Time
}

type waitBudgetKey struct{}

// WithWaitBudget returns a ctx carrying a fresh wait budget; d <= 0 means unlimited.
func WithWaitBudget(ctx context.Context, d time.Duration) context.Context {
	if d <= 0 {
		return ctx
	}
	return context.WithValue(ctx, waitBudgetKey{}, &waitBudget{total: d})
}

// enter marks the caller as waiting; the returned func ends it.
func (b *waitBudget) enter() func() {
	b.mu.Lock()
	if b.active == 0 {
		b.since = time.Now()
	}
	b.active++
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		if b.active--; b.active == 0 {
			b.used += time.Since(b.since)
		}
		b.mu.Unlock()
	}
}

func (b *waitBudget) remaining() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	used := b.used
	if b.active > 0 {
		used += time.Since(b.since)
	}
	return b.total - used
}

// TryAcquire checks sub-1-RPS token bucket, hourly, daily, and per-minute limits without sleeping.
func (rl *rateLimiter) TryAcquire(ctx context.Context, config RateLimitConfig) (*AcquireDecision, error) {
	if !rl.enabled {
		return &AcquireDecision{Allowed: true, Reason: "ok"}, nil
	}

	if entry, ok := rl.backoffState.Load(config.Key()); ok {
		bo := entry.(*backoffEntry)
		if rem := time.Until(bo.retryAfter); rem > 0 {
			return &AcquireDecision{
				Allowed:    false,
				RetryAfter: rem,
				Reason:     "provider_429_backoff",
			}, nil
		}
	}

	if rl.redisClient != nil {
		backoffKey := "ratelimit:backoff:" + config.Key()
		var rawUntil string
		if err := rl.redisClient.Get(ctx, backoffKey, &rawUntil); err == nil && rawUntil != "" {
			if nanos, parseErr := strconv.ParseInt(rawUntil, 10, 64); parseErr == nil {
				retryUntil := time.Unix(0, nanos)
				if rem := time.Until(retryUntil); rem > 0 {
					rl.backoffState.Store(config.Key(), &backoffEntry{retryAfter: retryUntil})
					return &AcquireDecision{
						Allowed:    false,
						RetryAfter: rem,
						Reason:     "provider_429_backoff",
					}, nil
				}
			}
		}
	}

	if config.RequestsPerSecond <= 0 && config.PerMinuteLimit <= 0 && config.PerHourLimit <= 0 && config.PerDayLimit <= 0 {
		return &AcquireDecision{Allowed: true, Reason: "ok"}, nil
	}

	now := time.Now().UTC()
	decision, err := rl.tryTokenBucket(ctx, config, now)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		rl.warnFallback(ctx, config, err)
		return rl.tryFallbackAcquire(config), nil
	}
	return decision, nil
}

func (rl *rateLimiter) tryTokenBucket(ctx context.Context, c RateLimitConfig, now time.Time) (*AcquireDecision, error) {
	if rl.scripts == nil {
		return nil, errors.New("lua script runner unavailable")
	}
	bs := rl.buckets(c)
	capacity := math.Ceil(c.RequestsPerSecond)
	if capacity < 1 {
		capacity = 1
	}
	nextHour := now.Truncate(time.Hour).Add(time.Hour)
	nextDay := now.Truncate(24 * time.Hour).Add(24 * time.Hour)

	keys := make([]string, 0, len(bs)*5)
	args := []interface{}{
		now.UnixMilli(),
		nextHour.Sub(now).Milliseconds(),
		nextDay.Sub(now).Milliseconds(),
		now.Add(-60 * time.Second).Unix(),
		uuid.New().String(),
	}
	for _, b := range bs {
		rps := c.RequestsPerSecond
		capVal := capacity
		hourLimit := c.PerHourLimit
		if b.mode >= 2 {
			// Soft fair-share bucket: only enforces its 20% per-minute cap when provider bucket `ref` >50% contended.
			rps = 0
			capVal = 1
			hourLimit = 0
		}
		keys = append(keys,
			fmt.Sprintf("ratelimit:%s:tb", b.key),
			fmt.Sprintf("ratelimit:%s:hour:%s", b.key, now.Format("2006010215")),
			fmt.Sprintf("ratelimit:%s:day:%s", b.key, now.Format("20060102")),
			fmt.Sprintf("ratelimit:%s:sliding", b.key),
			fmt.Sprintf("ratelimit:%s:max", b.key),
		)
		args = append(args, rps, capVal, b.perMinuteLimit, hourLimit, b.perDayLimit, b.mode, b.ref)
	}

	res, err := rl.scripts.EvalWithAutoReload(ctx, pkglua.ScriptProviderTokenBucket, keys, args)
	if err != nil {
		return nil, err
	}
	vals, ok := res.([]interface{})
	if !ok || len(vals) < 2 {
		return &AcquireDecision{Allowed: true, Reason: "ok"}, nil
	}
	allowed, _ := toInt(vals[0])
	if allowed == 1 {
		return &AcquireDecision{Allowed: true, Reason: "ok"}, nil
	}
	waitMs, _ := toInt(vals[1])
	if waitMs < 1 {
		waitMs = 1000
	}
	reason := "rate_limit"
	if len(vals) >= 3 {
		if r, ok := vals[2].(string); ok && r != "" {
			reason = r
		}
	}
	return &AcquireDecision{
		Allowed:    false,
		RetryAfter: time.Duration(waitMs) * time.Millisecond,
		Reason:     reason,
	}, nil
}

func (rl *rateLimiter) tryFallbackAcquire(c RateLimitConfig) *AcquireDecision {
	rps := c.RequestsPerSecond
	if rps <= 0 && c.PerMinuteLimit > 0 {
		rps = float64(c.PerMinuteLimit) / 60.0
	}
	if rps <= 0 {
		return &AcquireDecision{Allowed: true, Reason: "ok"}
	}
	burst := int(math.Ceil(rps))
	if burst < 1 {
		burst = 1
	}
	v, _ := rl.fallback.LoadOrStore(c.Key()+":tb", rate.NewLimiter(rate.Limit(rps), burst))
	l := v.(*rate.Limiter)
	res := l.Reserve()
	if !res.OK() {
		return &AcquireDecision{Allowed: false, RetryAfter: time.Second, Reason: "fallback_limiter"}
	}
	delay := res.Delay()
	if delay > 0 {
		res.Cancel()
		return &AcquireDecision{Allowed: false, RetryAfter: delay, Reason: "fallback_limiter"}
	}
	return &AcquireDecision{Allowed: true, Reason: "ok"}
}

// WaitForPermission blocks until the rate limiter allows the API call, or the context expires.
func (rl *rateLimiter) WaitForPermission(ctx context.Context, config RateLimitConfig) error {
	// Kill-switch
	if !rl.enabled {
		return nil
	}

	budget, _ := ctx.Value(waitBudgetKey{}).(*waitBudget)

	// Check in-process 429 backoff before hitting Redis (even when static limits are 0)
	if entry, ok := rl.backoffState.Load(config.Key()); ok {
		bo := entry.(*backoffEntry)
		if time.Now().Before(bo.retryAfter) {
			if budget != nil && time.Until(bo.retryAfter) > budget.remaining() {
				return fmt.Errorf("%w for action %s (provider backoff)", ErrWaitBudgetExceeded, config.ActionID)
			}
			select {
			case <-time.After(time.Until(bo.retryAfter)):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}

	// Check distributed Redis 429 Retry-After backoff (loop to re-check in case another worker extends it)
	if rl.redisClient != nil {
		backoffKey := "ratelimit:backoff:" + config.Key()
		for {
			var rawUntil string
			if err := rl.redisClient.Get(ctx, backoffKey, &rawUntil); err != nil || rawUntil == "" {
				break
			}
			nanos, parseErr := strconv.ParseInt(rawUntil, 10, 64)
			if parseErr != nil {
				break
			}
			retryUntil := time.Unix(0, nanos)
			waitFor := time.Until(retryUntil)
			if waitFor <= 0 {
				break
			}
			rl.backoffState.Store(config.Key(), &backoffEntry{retryAfter: retryUntil})
			if budget != nil && waitFor > budget.remaining() {
				return fmt.Errorf("%w for action %s (distributed provider backoff)", ErrWaitBudgetExceeded, config.ActionID)
			}
			select {
			case <-time.After(waitFor):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}

	// No limits configured — skip Redis calls
	if config.RequestsPerSecond <= 0 && config.PerMinuteLimit <= 0 && config.PerHourLimit <= 0 && config.PerDayLimit <= 0 {
		return nil
	}

	if budget != nil {
		defer budget.enter()()
	}

	// When denied, all goroutines get the same wait time from Redis and wake up together,
	// causing them to all retry at once (thundering herd). To avoid this, each goroutine
	// gets a unique position number (1, 2, 3...) and adds extra delay based on that position.
	// This spreads out retries so they don't all hit Redis at the same time.
	counterVal, _ := rl.waitCounters.LoadOrStore(config.Key(), &atomic.Int64{})
	counter := counterVal.(*atomic.Int64)

	// How far apart each position should be spaced, based on the rate limit.
	// 60/min → 1s gap between positions, 120/min → 500ms gap.
	var slotInterval time.Duration
	if config.PerMinuteLimit > 0 {
		slotInterval = time.Duration(float64(time.Minute) / float64(config.PerMinuteLimit))
	} else if config.RequestsPerSecond > 0 {
		slotInterval = time.Duration(float64(time.Second) / config.RequestsPerSecond)
	} else {
		slotInterval = 2 * time.Second // fallback for hour/day-only limits
	}

	// Each goroutine grabs a unique position and releases it when done.
	// The position stays the same across retries — no need to re-grab it.
	position := counter.Add(1)
	defer counter.Add(-1)

	started := time.Now()
	useTokenBucket := config.RequestsPerSecond > 0 || config.PerHourLimit > 0
	for attempt := 0; attempt < maxWaitAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		var dayOK, waitSeconds int
		if useTokenBucket {
			decision, err := rl.tryTokenBucket(ctx, config, time.Now().UTC())
			if err != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return ctxErr
				}
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return err
				}
				rl.warnFallback(ctx, config, err)
				for _, b := range rl.buckets(config) {
					if b.mode >= 2 {
						continue
					}
					if err := rl.waitFallback(ctx, config.ActionID, b, budget); err != nil {
						return err
					}
				}
				return nil
			}
			if decision == nil || decision.Allowed {
				return nil
			}
			dayOK = 1
			if decision.Reason == "day_limit" {
				dayOK = 0
			}
			waitSeconds = int(math.Ceil(decision.RetryAfter.Seconds()))
		} else {
			vals, err := rl.checkBuckets(ctx, config, time.Now().UTC())
			if err != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return ctxErr
				}
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return err
				}
				// Redis failure: limit in-process instead of allowing everything.
				rl.warnFallback(ctx, config, err)
				for _, b := range rl.buckets(config) {
					if b.mode >= 2 {
						continue // soft buckets need shared contention data
					}
					if err := rl.waitFallback(ctx, config.ActionID, b, budget); err != nil {
						return err
					}
				}
				return nil
			}
			if v, _ := toInt(vals[0]); v == 1 {
				return nil
			}

			dayOK, _ = toInt(vals[2])
			waitSeconds, _ = toInt(vals[3])
		}

		// Daily limit exhausted and reset is far away — fail fast, no point looping for hours
		if dayOK == 0 && waitSeconds > 300 {
			rl.logger.WithFields(ctx, map[string]interface{}{
				"action_id":         config.ActionID,
				"resets_in_seconds": waitSeconds,
			}).Warn("Daily rate limit exhausted, failing fast")
			hours := waitSeconds / 3600
			mins := (waitSeconds % 3600) / 60
			var resetMsg string
			if hours > 0 {
				resetMsg = fmt.Sprintf("%dh %dm", hours, mins)
			} else {
				resetMsg = fmt.Sprintf("%dm", mins)
			}
			return fmt.Errorf("enrichment capacity for this provider has been reached. Please try again in %s", resetMsg)
		}

		// Denied — sleep with position-based stagger to avoid thundering herd.
		// Base wait from Lua (clamped to [1s, 60s])
		sleepDuration := time.Duration(waitSeconds) * time.Second
		if sleepDuration > 60*time.Second {
			sleepDuration = 60 * time.Second
		}
		if sleepDuration < 1*time.Second {
			sleepDuration = 1 * time.Second
		}

		// Extra delay so each goroutine wakes up at a different time.
		// position 1 wakes first, position 2 one slot later, etc.
		// On repeated denials, the gap grows (attempt 2 = 2x gap, attempt 3 = 3x gap).
		//
		// Example at 60/min (slot = 1s), attempt 1:
		//   pos 1 → +1s, pos 5 → +5s, pos 10 → +10s
		//
		// We don't cap the stagger per-position because that would make multiple
		// positions wait the same amount, causing them to wake up together again.
		attemptMultiplier := attempt + 1
		if attemptMultiplier > 5 {
			attemptMultiplier = 5 // keep the stagger bounded across many retries
		}
		stagger := time.Duration(position) * slotInterval * time.Duration(attemptMultiplier)

		// Small random delay to avoid exact ties between goroutines.
		jitterRange := int(slotInterval.Milliseconds()) * attemptMultiplier
		if jitterRange < 500 {
			jitterRange = 500
		}
		if jitterRange > 5000 {
			jitterRange = 5000
		}
		jitter := time.Duration(rand.Intn(jitterRange)) * time.Millisecond

		// Total = base wait (from Redis) + position stagger + jitter
		totalSleep := sleepDuration + stagger + jitter
		// Hard cap at 150s so no goroutine waits too long in a single attempt.
		maxTotalSleep := 150 * time.Second
		if totalSleep > maxTotalSleep {
			totalSleep = maxTotalSleep
		}

		rl.logger.WithFields(ctx, map[string]interface{}{
			"action_id":      config.ActionID,
			"wait_seconds":   waitSeconds,
			"attempt":        attempt + 1,
			"position":       position,
			"stagger_ms":     stagger.Milliseconds(),
			"total_sleep_ms": totalSleep.Milliseconds(),
		}).Info("Rate limit reached, waiting")

		if time.Since(started)+totalSleep > maxWaitTotal {
			break
		}
		if budget != nil && totalSleep > budget.remaining() {
			return fmt.Errorf("%w for action %s (job wait budget)", ErrWaitBudgetExceeded, config.ActionID)
		}
		select {
		case <-time.After(totalSleep):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return fmt.Errorf("%w for action %s", ErrWaitBudgetExceeded, config.ActionID)
}

// checkBuckets runs the multi-bucket Lua script for one call and returns
// {allowed, 0, day_ok, wait_seconds}. Nothing is recorded unless every bucket passes.
func (rl *rateLimiter) checkBuckets(ctx context.Context, c RateLimitConfig, now time.Time) ([]interface{}, error) {
	bs := rl.buckets(c)
	keys := make([]string, 0, len(bs)*3)
	args := []interface{}{now.Unix(), now.Add(-60 * time.Second).Unix(), uuid.New().String(), 90000}
	for _, b := range bs {
		keys = append(keys,
			fmt.Sprintf("ratelimit:%s:sliding", b.key),
			fmt.Sprintf("ratelimit:%s:day:%s", b.key, now.Format("20060102")),
			fmt.Sprintf("ratelimit:%s:max", b.key))
		args = append(args, b.perMinuteLimit, b.perDayLimit, b.mode, b.ref)
	}
	result, err := rl.scripts.EvalWithAutoReload(ctx, pkglua.ScriptProviderRateLimit, keys, args)
	if err != nil {
		return nil, err
	}
	vals, ok := result.([]interface{})
	if !ok || len(vals) < 4 {
		// Unexpected script output: treat as allowed (same as before).
		return []interface{}{int64(1), int64(0), int64(1), int64(0)}, nil
	}
	return vals, nil
}

// warnFallback logs that Redis is down, at most once a minute per primary bucket.
func (rl *rateLimiter) warnFallback(ctx context.Context, c RateLimitConfig, err error) {
	if last, ok := rl.fallbackWarn.Load(c.Key()); ok && time.Since(last.(time.Time)) < time.Minute {
		return
	}
	rl.fallbackWarn.Store(c.Key(), time.Now())
	rl.logger.WithFields(ctx, map[string]interface{}{
		"action_id": c.ActionID,
		"bucket":    c.Key(),
		"error":     err.Error(),
	}).Warn("Redis unavailable for rate limiting, using in-process limiter")
}

// waitFallback blocks on a per-key in-process limiter with the same per-minute limit and a small
// burst (limit/10), so N pods x a full-limit burst cannot double the first minute.
// Limit is per process (N pods allow N x the limit) and daily limits are not enforced
// here; share via Redis again once it is back.
func (rl *rateLimiter) waitFallback(ctx context.Context, actionID string, b bucket, budget *waitBudget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.perMinuteLimit <= 0 {
		return nil
	}
	burst := b.perMinuteLimit / 10
	if burst < 1 {
		burst = 1
	}
	lim := rate.Limit(float64(b.perMinuteLimit) / 60)
	v, loaded := rl.fallback.LoadOrStore(b.key, rate.NewLimiter(lim, burst))
	l := v.(*rate.Limiter)
	if loaded && b.mode == modeGrow && lim > l.Limit() {
		// provider-wide bucket follows the largest per-action limit, like the Redis script
		l.SetLimit(lim)
		l.SetBurst(burst)
	}
	waitCtx := ctx
	if budget != nil {
		rem := budget.remaining()
		if rem <= 0 {
			return fmt.Errorf("%w for action %s (in-process fallback)", ErrWaitBudgetExceeded, actionID)
		}
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(ctx, rem)
		defer cancel()
	}
	if err := l.Wait(waitCtx); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("rate limit: in-process fallback for %s: %w", b.key, ctxErr)
		}
		if budget != nil {
			return fmt.Errorf("%w for action %s (in-process fallback): %v", ErrWaitBudgetExceeded, actionID, err)
		}
		return fmt.Errorf("rate limit: in-process fallback for %s: %w", b.key, err)
	}
	return nil
}

// RecordExternalRateLimit records a 429 Retry-After from a provider so other goroutines
// on this pod and across workers can respect it before hitting Redis. Never shrinks an active longer cooldown.
func (rl *rateLimiter) RecordExternalRateLimit(key string, retryAfter time.Duration) {
	retryUntil := time.Now().Add(retryAfter)
	if existing, ok := rl.backoffState.Load(key); ok {
		if bo, valid := existing.(*backoffEntry); valid && bo.retryAfter.After(retryUntil) {
			retryUntil = bo.retryAfter
		}
	}
	rl.backoffState.Store(key, &backoffEntry{
		retryAfter: retryUntil,
	})
	if rl.redisClient != nil && rl.enabled && retryAfter > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		backoffKey := "ratelimit:backoff:" + key
		var rawUntil string
		if err := rl.redisClient.Get(ctx, backoffKey, &rawUntil); err == nil && rawUntil != "" {
			if nanos, parseErr := strconv.ParseInt(rawUntil, 10, 64); parseErr == nil {
				existingUntil := time.Unix(0, nanos)
				if existingUntil.After(retryUntil) {
					rl.backoffState.Store(key, &backoffEntry{retryAfter: existingUntil})
					return
				}
			}
		}
		ttl := time.Until(retryUntil)
		if ttl > 0 {
			_ = rl.redisClient.Set(ctx, backoffKey, strconv.FormatInt(retryUntil.UnixNano(), 10), ttl)
		}
	}
}

// toInt converts a Lua script return value (typically int64) to int.
func toInt(v interface{}) (int, bool) {
	switch n := v.(type) {
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case int:
		return n, true
	default:
		return 0, false
	}
}

// ScopeCredential is a nil-safe wrapper around ProviderRateLimiter.ScopeCredential.
func ScopeCredential(ctx context.Context, rl ProviderRateLimiter, credentialID string) string {
	if rl == nil {
		return credentialID
	}
	return rl.ScopeCredential(ctx, credentialID)
}
