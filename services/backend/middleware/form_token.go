package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// FormTokenAsBearer copies a "token" form field into the Authorization header, so the auth
// middleware can check a browser form post (a top-level navigation cannot set headers).
func FormTokenAsBearer() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			if token := strings.TrimSpace(c.PostForm("token")); token != "" {
				c.Request.Header.Set("Authorization", "Bearer "+token)
			}
		}
		c.Next()
	}
}
