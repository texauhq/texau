package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"golang.org/x/time/rate"
)

const (
	// InternalSecretHeader authenticates internal service-to-service HTTP calls
	// from services/workflow to /api/v1/custom-functions/* using GRPC_SHARED_SECRET.
	InternalSecretHeader = "X-TexAu-Internal-Secret"

	customFunctionsMaxBodyBytes int64 = 1 << 20 // 1 MiB
)

// CustomFunctionsAuth bounds request body size and requires either the constant-time
// verified internal shared secret (from services/workflow) or a valid user Bearer token.
func CustomFunctionsAuth(config *entities.Config, authMW *Auth) gin.HandlerFunc {
	var authHandler gin.HandlerFunc
	if authMW != nil {
		authHandler = authMW.Handler()
	}

	// Internal calls are exempt; Bearer callers get a per-user limit in every edition.
	userLimit := PerUserRateLimit(rate.Limit(20), 40)

	return func(c *gin.Context) {
		if c.Request != nil && c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, customFunctionsMaxBodyBytes)
		}

		if internalSecret := c.GetHeader(InternalSecretHeader); internalSecret != "" {
			if config != nil && config.GRPCSharedSecret != "" &&
				subtle.ConstantTimeCompare([]byte(internalSecret), []byte(config.GRPCSharedSecret)) == 1 {
				c.Next()
				return
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
				Success: false,
				Error:   "Invalid internal authentication secret",
				Code:    "UNAUTHORIZED",
			})
			return
		}

		if authHandler != nil {
			authHandler(c)
			if !c.IsAborted() {
				userLimit(c)
			}
			return
		}

		c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
			Success: false,
			Error:   "Authentication required",
			Code:    "UNAUTHORIZED",
		})
	}
}
