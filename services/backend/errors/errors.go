package errors

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// DomainError represents a business logic error with structured information
type DomainError struct {
	Code       ErrorCode              `json:"code"`
	Message    string                 `json:"message"`
	Details    map[string]interface{} `json:"details,omitempty"`
	StatusCode int                    `json:"-"`
	Cause      error                  `json:"-"`
}

// Error implements the error interface
func (e *DomainError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

// Unwrap returns the underlying cause error
func (e *DomainError) Unwrap() error {
	return e.Cause
}

// GetMessage returns the user-friendly error message
func (e *DomainError) GetMessage() string {
	return e.Message
}

// GetCode returns the error code as a string
func (e *DomainError) GetCode() string {
	return string(e.Code)
}

// New creates an error from an error key and optional parameters
// This is the MAIN function to use - it handles the transformation automatically
//
// Usage:
//
//	errors.New("duplicate_table", tableName)
//	errors.New("invite_expired", validityDays, inviterName)
func New(errorKey string, params ...interface{}) *DomainError {
	template, exists := ErrorMessages[errorKey]
	if !exists {
		// Fallback to internal error if template not found
		template = ErrorMessages["internal_error"]
	}

	// Format message with parameters
	message := template.Message
	if len(params) > 0 {
		message = fmt.Sprintf(template.Message, params...)
	}

	return &DomainError{
		Code:       template.Code,
		Message:    message,
		StatusCode: template.StatusCode,
	}
}

// NewWithDetails creates an error with additional details
func NewWithDetails(errorKey string, details map[string]interface{}, params ...interface{}) *DomainError {
	err := New(errorKey, params...)
	err.Details = details
	return err
}

// Transform converts any error into a user-friendly DomainError
// This is the ERROR INTERCEPTOR - it automatically detects error patterns
// and prevents showing raw database/internal errors to users
func Transform(err error) *DomainError {
	if err == nil {
		return nil
	}

	// If already a DomainError, return it even when wrapped.
	var domainErr *DomainError
	if errors.As(err, &domainErr) {
		return domainErr
	}

	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return &DomainError{
			Code:       "PAYLOAD_TOO_LARGE",
			Message:    "Request body too large",
			StatusCode: http.StatusRequestEntityTooLarge,
			Cause:      err,
		}
	}

	errMsg := err.Error()
	errMsgLower := strings.ToLower(errMsg)

	// Pattern matching for automatic transformation

	// JSON binding/unmarshaling errors (must check before database errors)
	if strings.Contains(errMsgLower, "invalid character") ||
		strings.Contains(errMsgLower, "unexpected eof") ||
		strings.Contains(errMsgLower, "cannot unmarshal") ||
		strings.Contains(errMsgLower, "json") && strings.Contains(errMsgLower, "invalid") {
		return New("validation_failed")
	}

	// Required field errors
	if strings.Contains(errMsgLower, "is required") ||
		strings.Contains(errMsgLower, "required field") ||
		strings.Contains(errMsgLower, "missing required") {
		return New("validation_failed")
	}

	// Timeout errors
	if strings.Contains(errMsgLower, "timeout") ||
		strings.Contains(errMsgLower, "timed out") ||
		strings.Contains(errMsgLower, "deadline exceeded") {
		return New("request_timeout")
	}

	// Database errors
	if strings.Contains(errMsgLower, "sql") ||
		strings.Contains(errMsgLower, "database") ||
		strings.Contains(errMsgLower, "connection") ||
		strings.Contains(errMsgLower, "postgres") {
		return New("database_error")
	}

	// Not found errors (including specific cases like "no sitemap found")
	if strings.Contains(errMsgLower, "not found") ||
		strings.Contains(errMsgLower, "does not exist") ||
		strings.Contains(errMsgLower, "no sitemap found") {
		return New("not_found")
	}

	// Already exists / duplicate errors (including "already taken")
	if strings.Contains(errMsgLower, "already exists") ||
		strings.Contains(errMsgLower, "already taken") ||
		strings.Contains(errMsgLower, "duplicate") ||
		strings.Contains(errMsgLower, "unique constraint") {
		return New("conflict")
	}

	// Unauthorized errors
	if strings.Contains(errMsgLower, "unauthorized") ||
		strings.Contains(errMsgLower, "invalid token") ||
		strings.Contains(errMsgLower, "authentication failed") {
		return New("unauthorized")
	}

	// Permission errors
	if strings.Contains(errMsgLower, "permission") ||
		strings.Contains(errMsgLower, "forbidden") ||
		strings.Contains(errMsgLower, "access denied") {
		return New("forbidden")
	}

	// Integration account errors
	if strings.Contains(errMsgLower, "requires an integration account") ||
		strings.Contains(errMsgLower, "connect an account in the workspace integrations") {
		return New("missing_integration_account")
	}

	// Validation errors
	if strings.Contains(errMsgLower, "validation") ||
		strings.Contains(errMsgLower, "invalid input") ||
		strings.Contains(errMsgLower, "invalid format") {
		return New("validation_failed")
	}

	// Workspace-specific errors
	if strings.Contains(errMsgLower, "trial") && strings.Contains(errMsgLower, "expired") {
		return New("trial_expired")
	}

	if strings.Contains(errMsgLower, "workspace") && strings.Contains(errMsgLower, "deleted") {
		return New("workspace_deleted")
	}

	// Default to internal error for unknown errors
	// This prevents exposing internal error messages to users
	return New("internal_error")
}

// IsDomainError checks if an error is a DomainError
func IsDomainError(err error) (*DomainError, bool) {
	var domainErr *DomainError
	if errors.As(err, &domainErr) {
		return domainErr, true
	}
	return nil, false
}

// Helper functions for backward compatibility

func NewUnauthorizedError(message string) *DomainError {
	return &DomainError{
		Code:       CodeUnauthorized,
		Message:    message,
		StatusCode: http.StatusUnauthorized,
	}
}

func NewForbiddenError(message string, details map[string]interface{}) *DomainError {
	return &DomainError{
		Code:       CodeForbidden,
		Message:    message,
		Details:    details,
		StatusCode: http.StatusForbidden,
	}
}

func NewNotFoundError(message string) *DomainError {
	return &DomainError{
		Code:       CodeNotFound,
		Message:    message,
		StatusCode: http.StatusNotFound,
	}
}

func NewConflictError(message string, details map[string]interface{}) *DomainError {
	return &DomainError{
		Code:       CodeConflict,
		Message:    message,
		Details:    details,
		StatusCode: http.StatusConflict,
	}
}

func NewValidationError(message string, details map[string]interface{}) *DomainError {
	return &DomainError{
		Code:       CodeValidationFailed,
		Message:    message,
		Details:    details,
		StatusCode: http.StatusBadRequest,
	}
}

func NewFieldValidationError(field, message string) *DomainError {
	return NewValidationError(message, map[string]interface{}{"field": field})
}

func NewInternalError(message string, cause error) *DomainError {
	return &DomainError{
		Code:       CodeInternalError,
		Message:    message,
		Cause:      cause,
		StatusCode: http.StatusInternalServerError,
	}
}

// NewInsufficientCreditsError is returned when a workspace does not have enough credits
// to run all targeted rows. affordableRows indicates the maximum rows that can be run.
func NewInsufficientCreditsError(affordableRows int) *DomainError {
	message := fmt.Sprintf("you don't have enough credits to run all rows. Only %d rows can be run with your current balance.", affordableRows)
	if affordableRows == 0 {
		message = "you don't have enough credits to run any rows. Please top up your credits to continue."
	}
	return &DomainError{
		Code:       CodeInsufficientCredits,
		Message:    message,
		Details:    map[string]interface{}{"affordableRows": affordableRows},
		StatusCode: http.StatusPaymentRequired,
	}
}

// NewCreditsConcurrentlyConsumedError is returned when a pre-flight credit check passed
// but a concurrent job consumed the credits before this job could reserve them.
func NewCreditsConcurrentlyConsumedError() *DomainError {
	return &DomainError{
		Code:       CodeCreditsConcurrentlyConsumed,
		Message:    "credits were consumed by a concurrent operation while your job was starting. Please try again.",
		StatusCode: http.StatusConflict,
	}
}

// NewAgentDailyCreditCeilingExceededError is returned when an agent grant's daily credit ceiling is reached.
func NewAgentDailyCreditCeilingExceededError() *DomainError {
	return &DomainError{
		Code:       CodeAgentDailyCreditCeilingExceeded,
		Message:    "agent grant daily credit ceiling exceeded",
		StatusCode: http.StatusForbidden,
	}
}

// NewRichAPINotConnectedError is returned when platform providers are off and the
// workspace has no verified RichAPI key for an enrichment run.
func NewRichAPINotConnectedError() *DomainError {
	return &DomainError{
		Code:       CodeRichAPINotConnected,
		Message:    "Connect your RichAPI key in Integrations to run enrichments.",
		StatusCode: http.StatusConflict,
	}
}

// NewAIKeyNotConnectedError is returned when an AI prompt runs for a provider
// that has no key. provider is the display name, for example "OpenRouter".
func NewAIKeyNotConnectedError(provider string) *DomainError {
	return &DomainError{
		Code:       CodeAIKeyNotConnected,
		Message:    fmt.Sprintf("Add your %s key in Integrations to use AI columns.", provider),
		StatusCode: http.StatusConflict,
	}
}

func NewDomainError(code ErrorCode, message string, statusCode int, details map[string]interface{}) *DomainError {
	return &DomainError{
		Code:       code,
		Message:    message,
		Details:    details,
		StatusCode: statusCode,
	}
}

// NewPlanLimitError builds an HTTP 402 DomainError carrying limit and current usage.
func NewPlanLimitError(code ErrorCode, message string, limit, current int64) *DomainError {
	return &DomainError{
		Code:       code,
		Message:    message,
		StatusCode: http.StatusPaymentRequired,
		Details: map[string]interface{}{
			"limit":   limit,
			"current": current,
		},
	}
}
