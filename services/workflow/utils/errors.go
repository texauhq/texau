package utils

import (
	"fmt"
	"strings"
)

// ValidationError represents an input parameter validation failure
// This error type is used to distinguish validation failures from other error types
// Use errors.As to check for this error type:
//
//	var validationErr *utils.ValidationError
//	if errors.As(err, &validationErr) {
//	    // handle validation error
//	}
type ValidationError struct {
	Message string
	Errors  []string
}

// Error returns the error message for ValidationError
func (e *ValidationError) Error() string {
	if len(e.Errors) > 0 {
		return fmt.Sprintf("%s: %s", e.Message, strings.Join(e.Errors, ", "))
	}
	return e.Message
}

// NewValidationError creates a new ValidationError from raw validation entries.
// Entries prefixed with ValidationMissingPrefix represent missing/empty required
// parameters and produce Message "validation_missing"; all other entries represent
// pattern/value validation failures and produce Message "validation_failed".
func NewValidationError(errors []string) *ValidationError {
	var missing []string
	seenMissing := make(map[string]bool)
	for _, entry := range errors {
		if strings.HasPrefix(entry, ValidationMissingPrefix) {
			name := strings.TrimPrefix(entry, ValidationMissingPrefix)
			if name != "" && !seenMissing[name] {
				seenMissing[name] = true
				missing = append(missing, name)
			}
		}
	}
	if len(missing) > 0 {
		return &ValidationError{
			Message: "validation_missing",
			Errors:  missing,
		}
	}
	return &ValidationError{
		Message: "validation_failed",
		Errors:  errors,
	}
}

// authErrorPatterns is the canonical list of string patterns indicating
// authentication or authorization errors (401/403) in error messages.
// Previously these patterns were duplicated across isAuthError(), checkLRUCacheForAuthErrors(),
// and checkForAuthErrors() with inconsistent lists. Consolidated here as the single source of truth.
var authErrorPatterns = []string{
	"status 401",
	"status 403",
	"401 unauthorized",
	"403 forbidden",
	"authentication credentials not found",
	"invalid_authentication",
}

// authResponsePatterns is the canonical list of string patterns indicating
// authentication or authorization errors in JSON response bodies.
// Used by IsAuthErrorInResponse to check raw JSON payloads (where status codes appear as JSON fields).
var authResponsePatterns = []string{
	"\"status\":401",
	"\"status\":403",
	"\"statuscode\":401",
	"\"statuscode\":403",
	"status_code\":401",
	"status_code\":403",
}

// IsAuthError checks if an error message contains authentication/authorization
// error indicators (401/403 status codes or known auth error strings).
func IsAuthError(errorMsg string) bool {
	if errorMsg == "" {
		return false
	}
	lower := strings.ToLower(errorMsg)
	for _, pattern := range authErrorPatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}

// IsAuthErrorInResponse checks if a raw JSON response body contains
// authentication/authorization status codes (401/403).
func IsAuthErrorInResponse(responseBody string) bool {
	if responseBody == "" {
		return false
	}
	lower := strings.ToLower(responseBody)
	for _, pattern := range authResponsePatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}
