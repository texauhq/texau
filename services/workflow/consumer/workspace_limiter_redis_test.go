package consumer

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// Runs the limiter's Lua scripts on a real Redis. Set TEST_REDIS_ADDR (host:port) to run it.
func TestWorkspaceLimiter_RealRedis_AcquireMarksSlotAndReleaseFreesItOnce(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set")
	}
	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)
	logger := clients.NewLogger(&entities.Config{})
	r, err := clients.NewRedis(&entities.Config{RedisHost: host, RedisPort: port, RedisDialTimeoutSec: 2, RedisReadTimeoutSec: 2, RedisWriteTimeoutSec: 2, RedisPoolSize: 2}, logger)
	require.NoError(t, err)
	ctx := context.Background()
	raw := r.RawClient()
	zsetKey := activeJobsKeyPrefix + "ws-redis-test" + activeJobsKeySuffix
	raw.Del(ctx, zsetKey)
	defer raw.Del(ctx, zsetKey)

	limiter := NewWorkspaceLimiter(r, logger, map[string]int{"solo_plan": 1})
	now := time.Unix(1_700_000_000, 0)
	limiter.nowFunc = func() time.Time { return now }

	got, err := limiter.TryAcquire(ctx, "ws-redis-test", "solo_plan", "job-redis-test")
	require.NoError(t, err)
	require.True(t, got)

	score, err := raw.ZScore(ctx, zsetKey, "job-redis-test").Result()
	require.NoError(t, err)
	assert.Equal(t, float64(now.Unix()), score, "acquire must record jobID -> unixTimestamp in ZSET")

	// Heartbeat updates score and keeps slot alive.
	now = now.Add(60 * time.Second)
	require.NoError(t, limiter.HeartbeatJob(ctx, "ws-redis-test", "job-redis-test"))
	score, err = raw.ZScore(ctx, zsetKey, "job-redis-test").Result()
	require.NoError(t, err)
	assert.Equal(t, float64(now.Unix()), score)

	// ReleaseJob is idempotent.
	limiter.ReleaseJob(ctx, "ws-redis-test", "job-redis-test")
	limiter.ReleaseJob(ctx, "ws-redis-test", "job-redis-test")
	assert.Equal(t, int64(0), raw.ZCard(ctx, zsetKey).Val())

	// Stale slot without heartbeat is pruned on next TryAcquire.
	got, err = limiter.TryAcquire(ctx, "ws-redis-test", "solo_plan", "job-stale")
	require.NoError(t, err)
	require.True(t, got)
	now = now.Add(100 * time.Second)
	got, err = limiter.TryAcquire(ctx, "ws-redis-test", "solo_plan", "job-fresh")
	require.NoError(t, err)
	assert.True(t, got, "stale slot must be pruned from ZSET")
}
