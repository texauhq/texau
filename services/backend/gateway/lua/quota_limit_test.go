package lua

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// Exercise the same shared counter and hard limit as the workspace middleware.
func TestCheckQuota_WorkspaceLimitAcrossInstances(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer func() { _ = client.Close() }()
	now := time.Now()
	key := fmt.Sprintf("rl:ws:test-%d:read", now.UnixNano())
	defer client.Del(ctx, key)
	for _, allowed := range []bool{true, false} {
		result, err := NewRedisLuaLimitsEnforcer(client).CheckQuota(ctx, key, 1, int(now.Unix()), 60, interfaces.QuotaTypeHard)
		require.NoError(t, err)
		require.Equal(t, allowed, result.Allowed)
		require.Equal(t, 1, result.QuotaUsed.Used)
		require.Positive(t, result.ResetSec)
	}
}
