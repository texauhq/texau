package middleware

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Recovery middleware
type Recovery struct {
	logger *clients.Logger
}

// NewRecovery creates a new recovery middleware
func NewRecovery(logger *clients.Logger) *Recovery {
	return &Recovery{logger: logger}
}

// Handler returns the Gin recovery middleware handler
func (r *Recovery) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				// Get request ID
				requestID := c.GetString("request_id")

				// Log panic
				r.logger.WithFields(c.Request.Context(), map[string]interface{}{
					"error":      fmt.Sprintf("%v", err),
					"stack":      string(debug.Stack()),
					"method":     c.Request.Method,
					"path":       c.Request.URL.Path,
					"request_id": requestID,
				}).Error("Panic recovered")

				// Abort with error
				c.AbortWithStatusJSON(http.StatusInternalServerError, responses.ErrorResponse{
					Success: false,
					Error:   "Internal Server Error",
					Code:    string(errors.CodeInternalError),
				})
			}
		}()

		c.Next()
	}
}
