package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"github.com/texauhq/texau-v3-workflows/services/backend/validation"
)

// handleValidationError is a helper function to handle validation errors uniformly across all handlers
// It transforms raw Gin validation errors into user-friendly messages
func handleValidationError(ctx *gin.Context, err error) {
	domainErr := validation.HandleValidationError(err)
	ctx.JSON(domainErr.StatusCode, gin.H{
		"message": domainErr.Message,
		"code":    domainErr.GetCode(),
	})
}

// handleDomainError is a helper function to handle domain errors uniformly
func handleDomainError(ctx *gin.Context, err *errors.DomainError) {
	response := gin.H{
		"message": err.Message,
		"code":    err.GetCode(),
	}

	if err.Details != nil {
		response["details"] = err.Details
	}

	ctx.JSON(err.StatusCode, response)
}

// handleError is a generic error handler that determines the error type and handles it appropriately
func handleError(ctx *gin.Context, err error, defaultMessage string) {
	if err == nil {
		return
	}

	// Check if it's already a DomainError
	if domainErr, ok := errors.IsDomainError(err); ok {
		handleDomainError(ctx, domainErr)
		return
	}

	// Transform unknown errors
	domainErr := errors.Transform(err)

	// Override message if a default was provided and the error is generic
	if defaultMessage != "" && domainErr.Code == errors.CodeInternalError {
		domainErr.Message = defaultMessage
	}

	handleDomainError(ctx, domainErr)
}

// respondSuccess sends a successful JSON response with optional data
func respondSuccess(ctx *gin.Context, statusCode int, message string, data interface{}) {
	response := gin.H{
		"message": message,
	}

	if data != nil {
		response["data"] = data
	}

	ctx.JSON(statusCode, response)
}

// respondCreated is a convenience function for 201 Created responses
func respondCreated(ctx *gin.Context, message string, data interface{}) {
	respondSuccess(ctx, http.StatusCreated, message, data)
}

// isAllowedRedirectURL validates that a URL belongs to the allowed frontend domain.
// Prevents open redirect attacks where an attacker sets successUrl/cancelUrl to a phishing site.
func isAllowedRedirectURL(redirectURL string, frontendURL string) bool {
	return utils.IsAllowedRedirectURL(redirectURL, frontendURL)
}

// stringContains checks if a string contains a substring
func stringContains(s, substr string) bool {
	if len(s) < len(substr) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// categorizeAIError determines the appropriate HTTP status code for AI-related errors
// based on the error message content
func categorizeAIError(errMsg string) int {
	if stringContains(errMsg, "not found") {
		return http.StatusNotFound
	} else if stringContains(errMsg, "API key not configured") || stringContains(errMsg, "configuration issue") {
		return http.StatusServiceUnavailable
	} else if stringContains(errMsg, "high demand") || stringContains(errMsg, "overloaded") {
		return http.StatusTooManyRequests
	} else if stringContains(errMsg, "not available") || stringContains(errMsg, "choose a different model") {
		return http.StatusBadRequest
	} else if stringContains(errMsg, "not accessible") || stringContains(errMsg, "quota has been reached") || stringContains(errMsg, "quota") {
		return http.StatusServiceUnavailable
	} else if stringContains(errMsg, "temporarily unavailable") {
		return http.StatusServiceUnavailable
	} else if stringContains(errMsg, "too large") {
		return http.StatusBadRequest
	} else if stringContains(errMsg, "invalid") || stringContains(errMsg, "required") {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}
