package middleware

import (
	"context"

	"github.com/gin-gonic/gin"

	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// ClientIPContext stores the caller's client IP in the request context so the service
// layer can record it on audit rows. c.ClientIP() honours X-Forwarded-For only from the
// proxies in TRUSTED_PROXIES.
func ClientIPContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), contextkeys.ClientIP, c.ClientIP()))
		c.Next()
	}
}

// setAuthenticatedUser records the signed-in user on the Gin context and on the request
// context, where the service layer reads it as the actor of audit rows.
func setAuthenticatedUser(c *gin.Context, userID string) {
	c.Set("user_id", userID)
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), contextkeys.UserID, userID))
}
