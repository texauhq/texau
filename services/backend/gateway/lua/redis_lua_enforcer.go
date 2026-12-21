package lua

import (
	"context"
	"fmt"
	"math"

	"github.com/redis/go-redis/v9"
	pkglua "github.com/texauhq/texau-v3-workflows/pkg/lua"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// RedisLuaLimitsEnforcer implements rate limiting and quota enforcement using Lua scripts
type RedisLuaLimitsEnforcer struct {
	scripts *pkglua.ScriptRepository
}

// NewRedisLuaLimitsEnforcer creates a new Redis Lua limits enforcer
func NewRedisLuaLimitsEnforcer(redisClient *redis.Client) *RedisLuaLimitsEnforcer {
	return &RedisLuaLimitsEnforcer{
		scripts: pkglua.NewScriptRepository(redisClient),
	}
}

// CheckQuota checks if a request is allowed under the quota
func (e *RedisLuaLimitsEnforcer) CheckQuota(ctx context.Context, key string, limit, nowSec, windowSec int, quotaType interfaces.QuotaType) (*interfaces.QuotaCheckResult, error) {
	keys := []string{key}
	args := []interface{}{limit, nowSec, windowSec, string(quotaType)}

	result, err := e.scripts.EvalWithAutoReload(ctx, "quota_limit.lua", keys, args)
	if err != nil {
		return nil, fmt.Errorf("quota check failed: %w", err)
	}

	// Parse result: [allowed, billable, used, ttl]
	values, ok := result.([]interface{})
	if !ok || len(values) < 4 {
		return nil, fmt.Errorf("unexpected quota check result format")
	}

	allowed := parseInt64(values[0]) != 0
	billable := parseInt64(values[1]) != 0
	used := int(parseInt64(values[2]))
	resetSec := int(parseInt64(values[3]))

	return &interfaces.QuotaCheckResult{
		Allowed:  allowed,
		Billable: billable,
		QuotaUsed: interfaces.QuotaUsage{
			Used:     used,
			Reserved: 0,
		},
		ResetSec: resetSec,
	}, nil
}

// Helper functions to parse Redis responses
func parseInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(math.Round(val))
	case string:
		// Try to parse string as number
		var n int64
		if _, err := fmt.Sscanf(val, "%d", &n); err != nil {
			return 0
		}
		return n
	default:
		return 0
	}
}
