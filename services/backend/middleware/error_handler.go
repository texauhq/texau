package middleware

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// ErrorHandler is a centralized middleware for handling errors
// It should be registered early in the middleware chain to catch errors from subsequent handlers
func ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Process the request
		c.Next()

		// Check if there are any errors
		if len(c.Errors) > 0 {
			// Get the last error
			err := c.Errors.Last().Err

			// Transform and handle the error
			domainErr := errors.Transform(err)
			writeDomainError(c, domainErr)
		}
	}
}

// HandleError is a helper function for handlers to use for consistent error handling
// This is the ERROR INTERCEPTOR - it automatically transforms any error into user-friendly messages
// You can pass ANY error here and it will be converted to a proper response
func HandleError(c *gin.Context, err error) {
	if err == nil {
		return
	}

	// Transform any error into a DomainError (this is the magic part!)
	// - If it's already a DomainError, it returns as-is
	// - If it's a database error, it becomes "database_error"
	// - If it's a "not found" error, it becomes "not_found"
	// - etc.
	domainErr := errors.Transform(err)
	if domainErr.StatusCode == http.StatusTooManyRequests || domainErr.StatusCode == http.StatusServiceUnavailable {
		if secs, ok := domainErr.Details["retryAfterSeconds"].(int); ok && secs > 0 {
			c.Header("Retry-After", strconv.Itoa(secs))
		}
	}

	writeDomainError(c, domainErr)
	c.Abort()
}

// AbortWithDomainError aborts the request with a domain error
// This is useful for middleware that needs to stop request processing
func AbortWithDomainError(c *gin.Context, err *errors.DomainError) {
	writeDomainError(c, err)
	c.Abort()
}

func writeDomainError(c *gin.Context, err *errors.DomainError) {
	field, _ := err.Details["field"].(string)
	c.JSON(err.StatusCode, responses.ErrorResponse{
		Success: false,
		Error:   err.GetMessage(),
		Code:    err.GetCode(),
		Field:   field,
	})
}
