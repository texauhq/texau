package consumer

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
)

const (
	// activeJobsKeyPrefix is the Redis key prefix for per-workspace active job ZSETs.
	// Full key: workflow:ws:{workspaceID}:active_jobs
	activeJobsKeyPrefix = "workflow:ws:"
	activeJobsKeySuffix = ":active_jobs"

	// activeJobsTTL is the safety-net TTL on the Redis ZSET key.
	activeJobsTTL = time.Hour

	// jobSlotStaleAfter is how long a job slot may go without a 30s heartbeat before
	// being pruned as stale (3 missed heartbeats).
	jobSlotStaleAfter = 90 * time.Second
)

// defaultPlanConcurrencyLimit maps plan tier to the maximum number of concurrent jobs
// allowed for any workspace on that plan. Derived from plan entitlement tiers.
// When Option A/C (DB-backed MaxConcurrentJobs) is implemented, this map can be removed.
var defaultPlanConcurrencyLimit = map[string]int{
	"enterprise_plan": 15,
	"cloud_plan":      5,
	"platform_plan":   2,
	"trial_plan":      1,
	"self_host_plan":  100,
	"teams_plan":      10,
	"starter_plan":    5,
	"solo_plan":       3,
}

// defaultConcurrencyLimit is used when the plan tier is unrecognised or empty.
const defaultConcurrencyLimit = 3

func concurrencyLimitForPlanMap(planLimits map[string]int, planTier string) int {
	if limit, ok := planLimits[planTier]; ok {
		return limit
	}
	return defaultConcurrencyLimit
}

// acquireScript atomically prunes stale job slots (score <= cutoff) from the workspace ZSET,
// refreshes an existing job's timestamp, or adds jobID with score=now if ZCARD < max.
// Returns 1 if acquired, 0 if at capacity.
var acquireScript = `
local key = KEYS[1]
local max = tonumber(ARGV[1])
local now = tonumber(ARGV[2])
local cutoff = tonumber(ARGV[3])
local jobID = ARGV[4]
local ttl = tonumber(ARGV[5])

redis.call('ZREMRANGEBYSCORE', key, '-inf', cutoff)
if redis.call('ZSCORE', key, jobID) ~= false then
    redis.call('ZADD', key, now, jobID)
    redis.call('EXPIRE', key, ttl)
    return 1
end
local current = redis.call('ZCARD', key)
if current < max then
    redis.call('ZADD', key, now, jobID)
    redis.call('EXPIRE', key, ttl)
    return 1
end
return 0
`

// heartbeatScript refreshes jobID's score in the workspace ZSET if it still holds a slot.
// Returns 1 if refreshed, 0 if not present.
var heartbeatScript = `
local key = KEYS[1]
local now = tonumber(ARGV[1])
local jobID = ARGV[2]
local ttl = tonumber(ARGV[3])
if redis.call('ZSCORE', key, jobID) ~= false then
    redis.call('ZADD', key, now, jobID)
    redis.call('EXPIRE', key, ttl)
    return 1
end
return 0
`

// releaseScript pops one slot from the workspace ZSET (legacy Release without jobID).
var releaseScript = `
local key = KEYS[1]
redis.call('ZPOPMIN', key, 1)
return redis.call('ZCARD', key)
`

// WorkspaceLimiter enforces a maximum number of concurrently running jobs per workspace.
// The limit is derived from the workspace's plan tier.
// State is stored in a Redis ZSET (jobID -> unixTimestamp) so the limit is respected across pods
// and stale slots from crashed pods expire automatically.
type WorkspaceLimiter struct {
	redis                clients.RedisClient
	logger               *clients.Logger
	planConcurrencyLimit map[string]int
	nowFunc              func() time.Time
	staleAfter           time.Duration
	anonSeq              atomic.Uint64
}

// NewWorkspaceLimiter creates a WorkspaceLimiter.
func NewWorkspaceLimiter(redis clients.RedisClient, logger *clients.Logger, planConcurrencyLimit map[string]int) *WorkspaceLimiter {
	if len(planConcurrencyLimit) == 0 {
		planConcurrencyLimit = defaultPlanConcurrencyLimit
	}

	return &WorkspaceLimiter{
		redis:                redis,
		logger:               logger,
		planConcurrencyLimit: cloneConcurrencyLimitMap(planConcurrencyLimit),
		nowFunc:              time.Now,
		staleAfter:           jobSlotStaleAfter,
	}
}

func (w *WorkspaceLimiter) now() time.Time {
	if w.nowFunc != nil {
		return w.nowFunc()
	}
	return time.Now()
}

func (w *WorkspaceLimiter) staleDuration() time.Duration {
	if w.staleAfter > 0 {
		return w.staleAfter
	}
	return jobSlotStaleAfter
}

// TryAcquire attempts to claim one concurrency slot for the given workspace.
// planTier is used to determine the per-plan concurrency limit.
// Returns true if the slot was acquired, false if the workspace is at capacity.
func (w *WorkspaceLimiter) TryAcquire(ctx context.Context, workspaceID string, planTier string, jobID string) (bool, error) {
	return w.TryAcquireWithLimit(ctx, workspaceID, planTier, jobID, 0)
}

// TryAcquireWithLimit attempts to claim one concurrency slot using explicitLimit when > 0,
// falling back to the plan-tier concurrency map otherwise.
func (w *WorkspaceLimiter) TryAcquireWithLimit(ctx context.Context, workspaceID string, planTier string, jobID string, explicitLimit int) (bool, error) {
	if workspaceID == "" {
		// No workspace ID — allow through so legacy messages are never blocked.
		return true, nil
	}

	limit := explicitLimit
	if limit <= 0 {
		limit = concurrencyLimitForPlanMap(w.planConcurrencyLimit, planTier)
	}
	if jobID == "" {
		jobID = fmt.Sprintf("anon-%d", w.anonSeq.Add(1))
	}
	nowUnix := w.now().Unix()
	cutoffUnix := nowUnix - int64(w.staleDuration().Seconds())

	key := activeJobsKeyPrefix + workspaceID + activeJobsKeySuffix
	result, err := w.redis.Eval(ctx, acquireScript, []string{key},
		strconv.Itoa(limit),
		strconv.FormatInt(nowUnix, 10),
		strconv.FormatInt(cutoffUnix, 10),
		jobID,
		strconv.Itoa(int(activeJobsTTL.Seconds())),
	)
	if err != nil {
		// On Redis error, allow through to avoid deadlocking the queue.
		w.logger.WithFields(ctx, map[string]interface{}{
			"workspace_id": workspaceID,
			"error":        err.Error(),
		}).Warn("WorkspaceLimiter: Redis error during TryAcquire, allowing job through")
		return true, fmt.Errorf("redis eval error: %w", err)
	}

	acquired, ok := result.(int64)
	if !ok {
		return true, fmt.Errorf("unexpected redis result type: %T", result)
	}
	return acquired == 1, nil
}

// HeartbeatJob refreshes the job's unixTimestamp score in the workspace ZSET so its slot
// does not expire while the pod is still running or holding it.
func (w *WorkspaceLimiter) HeartbeatJob(ctx context.Context, workspaceID, jobID string) error {
	if workspaceID == "" || jobID == "" {
		return nil
	}
	key := activeJobsKeyPrefix + workspaceID + activeJobsKeySuffix
	nowUnix := w.now().Unix()
	_, err := w.redis.Eval(ctx, heartbeatScript, []string{key},
		strconv.FormatInt(nowUnix, 10),
		jobID,
		strconv.Itoa(int(activeJobsTTL.Seconds())),
	)
	if err != nil {
		w.logger.WithFields(ctx, map[string]interface{}{
			"workspace_id": workspaceID,
			"job_id":       jobID,
			"error":        err.Error(),
		}).Warn("WorkspaceLimiter: failed to heartbeat job slot")
		return fmt.Errorf("redis eval error: %w", err)
	}
	return nil
}

// Release decrements the active job counter for the workspace.
// Must be called exactly once when a job finishes (success or error).
func (w *WorkspaceLimiter) Release(ctx context.Context, workspaceID string) {
	if workspaceID == "" {
		return
	}

	key := activeJobsKeyPrefix + workspaceID + activeJobsKeySuffix

	if _, err := w.redis.Eval(ctx, releaseScript, []string{key}); err != nil {
		w.logger.WithFields(ctx, map[string]interface{}{
			"workspace_id": workspaceID,
			"error":        err.Error(),
		}).Warn("WorkspaceLimiter: failed to release slot")
	}
}

// releaseJobScript removes jobID from the workspace ZSET. Naturally idempotent.
var releaseJobScript = `
local key = KEYS[1]
local jobID = ARGV[1]
redis.call('ZREM', key, jobID)
return redis.call('ZCARD', key)
`

// ReleaseJob frees the slot held by one dispatched job. Safe to call more than once and from
// more than one path (worker, lost-job sweep): ZREM is naturally idempotent, and a job that
// never got a slot frees nothing.
func (w *WorkspaceLimiter) ReleaseJob(ctx context.Context, workspaceID, jobID string) {
	if workspaceID == "" || jobID == "" {
		return
	}
	key := activeJobsKeyPrefix + workspaceID + activeJobsKeySuffix
	if _, err := w.redis.Eval(ctx, releaseJobScript, []string{key}, jobID); err != nil {
		w.logger.WithFields(ctx, map[string]interface{}{
			"workspace_id": workspaceID,
			"job_id":       jobID,
			"error":        err.Error(),
		}).Warn("WorkspaceLimiter: failed to release job slot")
	}
}

func cloneConcurrencyLimitMap(src map[string]int) map[string]int {
	cloned := make(map[string]int, len(src))
	for tier, limit := range src {
		cloned[tier] = limit
	}
	return cloned
}
