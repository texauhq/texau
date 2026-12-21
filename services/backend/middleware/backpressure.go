package middleware

import (
	"sync/atomic"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Backpressure caps the number of concurrent in-flight requests on a route group and
// rejects the excess with 503 so callers retry later instead of piling up.
type Backpressure struct {
	maxInFlight int64
	inFlight    atomic.Int64
	logger      *clients.Logger
}

// NewBackpressure creates a backpressure middleware limited by WEBHOOK_MAX_INFLIGHT
func NewBackpressure(cfg *entities.Config, logger *clients.Logger) *Backpressure {
	return &Backpressure{
		maxInFlight: int64(cfg.WebhookMaxInFlight),
		logger:      logger,
	}
}

// Handler returns the Gin backpressure middleware handler
func (bp *Backpressure) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		if bp.inFlight.Add(1) > bp.maxInFlight {
			bp.inFlight.Add(-1)
			bp.logger.WithFields(c.Request.Context(), map[string]interface{}{
				"path":       c.Request.URL.Path,
				"request_id": c.GetString("request_id"),
			}).Warn("Rejecting request due to backpressure")

			c.Header("Retry-After", "5")
			AbortWithDomainError(c, errors.ServiceUnavailable())
			return
		}
		defer bp.inFlight.Add(-1)

		c.Next()
	}
}
