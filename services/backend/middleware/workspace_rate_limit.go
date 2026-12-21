package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// QuotaChecker is the one method of the Lua enforcer this middleware needs.
// The signature matches RedisLuaLimitsEnforcer.CheckQuota.
type QuotaChecker interface {
	CheckQuota(ctx context.Context, key string, limit, nowSec, windowSec int, quotaType interfaces.QuotaType) (*interfaces.QuotaCheckResult, error)
}

// WorkspaceRateLimit limits requests per workspace in a fixed window shared by all instances.
// bucket names the route family, for example "run" or "read".
// The middleware reads workspace_id from the Gin context and expects to run after workspaceMemberMW.
func WorkspaceRateLimit(enforcer QuotaChecker, logger *clients.Logger, bucket string, limit int, window time.Duration) gin.HandlerFunc {
	windowSec := int(window.Seconds())
	if windowSec < 1 {
		windowSec = 1
	}
	return func(c *gin.Context) {
		workspaceID := c.GetString("workspace_id")
		if workspaceID == "" || enforcer == nil || limit <= 0 {
			c.Next()
			return
		}

		key := fmt.Sprintf("rl:ws:%s:%s", workspaceID, bucket)
		result, err := enforcer.CheckQuota(c.Request.Context(), key, limit, int(time.Now().Unix()), windowSec, interfaces.QuotaTypeHard)
		if err != nil {
			warnRateLimitFailure(logger, c, workspaceID, bucket, key, err)
			c.Next()
			return
		}
		if result == nil || result.Allowed {
			c.Next()
			return
		}

		retry := result.ResetSec
		if retry < 1 {
			retry = 1
		}
		c.Header("Retry-After", strconv.Itoa(retry))
		AbortWithDomainError(c, &errors.DomainError{
			Code:       errors.CodeRateLimited,
			Message:    "Too many requests",
			StatusCode: http.StatusTooManyRequests,
		})
	}
}

func warnRateLimitFailure(logger *clients.Logger, c *gin.Context, workspaceID, bucket, key string, err error) {
	if logger == nil {
		return
	}
	logger.WithFields(c.Request.Context(), logrus.Fields{
		"workspace_id": workspaceID,
		"bucket":       bucket,
		"key":          key,
		"error":        err.Error(),
	}).Warn("workspace rate limit check failed; allowing request")
}
