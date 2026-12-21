package data

import (
	"fmt"
	"regexp"
	"strings"
)

// Pre-compiled regexes for error message parsing.
// Declared at package level to avoid recompiling on every error conversion (runs per cell failure).
var (
	reStatusCode         = regexp.MustCompile(`status (\d{3})`)
	reReturnedStatusCode = regexp.MustCompile(`returned status \d{3}`)
	reAPIStatusPrefix    = regexp.MustCompile(`API returned status (\d{3})`)
)

// ErrorType represents the category of error
type ErrorType int

const (
	ErrorTypeUnknown ErrorType = iota
	ErrorTypeAPICall
	ErrorTypeAuthentication
	ErrorTypeConfiguration
	ErrorTypeDataNotFound
	ErrorTypeFormulaEvaluation
	ErrorTypeNetwork
	ErrorTypeDependency
	ErrorTypeValidation
	ErrorTypeRateLimit
	ErrorTypePermission
	ErrorTypeWebhookCallback
	ErrorTypeRichAPICredits
	ErrorTypeRichAPINotConnected
)

// RichAPINotConnectedPrefix marks a cell failure when platform providers are off
// and the workspace has no verified RichAPI key. detectErrorType checks it first
// so the message is not reclassified (it contains "api key").
const RichAPINotConnectedPrefix = "RICHAPI_NOT_CONNECTED:"

const (
	RichAPIActionForbiddenPrefix = "richapi_action_forbidden:"
	RichAPIInvalidKeyPrefix      = "richapi_invalid_key:"
)

// ConvertErrorToUserFriendly converts technical error messages to user-friendly messages
// This function is designed to be called whenever we set ErrorMessage in CellData or a job.
// The result never carries the provider's reply: users must not see provider text, and
// a reply can quote the key that was sent. The engines log the redacted reply.
func ConvertErrorToUserFriendly(errorMsg string) string {
	// These engine markers are followed by internal detail. Return fixed remedies.
	switch {
	case strings.HasPrefix(errorMsg, ProviderFailurePrefix):
		return strings.TrimPrefix(errorMsg, ProviderFailurePrefix)
	case strings.HasPrefix(errorMsg, RichAPIActionForbiddenPrefix):
		return "RichAPI denied this action for your connected key. Check your plan and permissions in RichAPI."
	case strings.HasPrefix(errorMsg, "Partial import saved ") || strings.HasPrefix(errorMsg, "Partial Salesforce import."):
		return errorMsg
	case strings.HasPrefix(errorMsg, "limit_cell_runs:"):
		// The monthly cell run limit. Its counts can contain "429" or "403", which the
		// keyword checks below read as a rate limit or a permission error.
		return errorMsg
	case strings.HasPrefix(errorMsg, RichAPIInvalidKeyPrefix):
		return "RichAPI rejected your key. Update or reconnect it in Integrations."
	}
	return convertErrorToUserFriendly(errorMsg)
}

// providerNotFoundMarker starts the engine's not-found result; a provider body follows it.
const providerNotFoundMarker = "API returned not found response:"

func convertErrorToUserFriendly(errorMsg string) string {
	if errorMsg == "" {
		return ""
	}

	// Already written for the user, with the limit and the fix.
	if strings.HasPrefix(errorMsg, "AI prompt input is too large") {
		return errorMsg
	}

	if msg, ok := missingAIKeyMessage(errorMsg); ok {
		return msg
	}

	if msg, ok := requestBuildFailureMessage(errorMsg); ok {
		return msg
	}

	// Detect error type and convert accordingly
	errorType := detectErrorType(errorMsg)

	switch errorType {
	case ErrorTypeDataNotFound:
		return convertNotFoundError(errorMsg)
	case ErrorTypeAPICall:
		return convertAPIError(errorMsg)
	case ErrorTypeAuthentication:
		return convertAuthError(errorMsg)
	case ErrorTypeConfiguration:
		return convertConfigError(errorMsg)
	case ErrorTypeFormulaEvaluation:
		return convertFormulaError(errorMsg)
	case ErrorTypeNetwork:
		return convertNetworkError(errorMsg)
	case ErrorTypeDependency:
		return convertDependencyError(errorMsg)
	case ErrorTypeValidation:
		return convertValidationError(errorMsg)
	case ErrorTypeRateLimit:
		return convertRateLimitError(errorMsg)
	case ErrorTypePermission:
		return convertPermissionError(errorMsg)
	case ErrorTypeWebhookCallback:
		return convertWebhookCallbackError(errorMsg)
	case ErrorTypeRichAPICredits:
		return convertRichAPICreditsError(errorMsg)
	case ErrorTypeRichAPINotConnected:
		return convertRichAPINotConnectedError(errorMsg)
	default:
		return convertGenericError(errorMsg)
	}
}

// requestBuildFailureMessage names the fix for engine-side request failures. It runs before
// detectErrorType, which would read "forbidden" or "invalid" in these messages as a
// permission or validation error. The message never carries provider text.
func requestBuildFailureMessage(errorMsg string) (string, bool) {
	lower := strings.ToLower(errorMsg)
	switch {
	case strings.Contains(lower, "forbidden control characters"):
		return "The saved credential contains a line break or hidden character. Re-enter it in Integrations.", true
	case strings.HasPrefix(lower, "failed to read response"):
		return "The provider's reply could not be read. Please try again.", true
	case strings.HasPrefix(lower, "failed to build http request"):
		return "The request could not be built from the column inputs. Check the values mapped to this action, such as IDs and slugs.", true
	}
	return "", false
}

// Preserve the approved wording for RichAPI 402 credit errors verbatim.
func convertRichAPICreditsError(errorMsg string) string {
	if strings.HasPrefix(errorMsg, "richapi_insufficient_credits_byok:") {
		return "Your RichAPI key has no credits remaining. Top up your RichAPI balance or update your RichAPI key in Integrations."
	}
	return "Your RichAPI key has no credits to continue using the platform. Try removing your RichAPI key from Integrations to use platform credits instead."
}

// convertRichAPINotConnectedError is the user-facing text for a RichAPI cell that
// ran with platform providers off and no verified workspace key.
func convertRichAPINotConnectedError(_ string) string {
	return "Connect your RichAPI key in Integrations to run enrichments."
}

// convertWebhookCallbackError converts webhook callback errors
func convertWebhookCallbackError(errorMsg string) string {
	lowerMsg := strings.ToLower(errorMsg)

	if strings.Contains(lowerMsg, "timed out") || strings.Contains(lowerMsg, "timeout") {
		return "The provider did not respond in time. This may be a temporary issue — please try again. If it continues, check the provider's service status."
	}

	if strings.Contains(lowerMsg, "webhook_base_url") || strings.Contains(lowerMsg, "not configured") {
		return "Webhook callback URL is not configured. Please contact support to enable webhook-based actions."
	}

	if strings.Contains(lowerMsg, "webhookconfig") || strings.Contains(lowerMsg, "malformed") {
		return "This action has an invalid webhook configuration. Please contact support."
	}

	return "The provider callback was not received. Please try again or contact support if this persists."
}

// detectErrorType determines the type of error based on the error message
func detectErrorType(errorMsg string) ErrorType {
	// Checked first: the engine emits this prefix only for the platform-providers-off
	// gate. The rest of the message contains "api key", which would otherwise match
	// the authentication patterns below.
	if strings.HasPrefix(errorMsg, RichAPINotConnectedPrefix) {
		return ErrorTypeRichAPINotConnected
	}

	lowerMsg := strings.ToLower(errorMsg)
	if strings.HasPrefix(strings.TrimSpace(lowerMsg), "formula evaluation failed:") {
		return ErrorTypeFormulaEvaluation
	}

	// Check for the RichAPI insufficient-credits marker FIRST (most specific: a
	// fixed prefix the engine emits only for this exact case, see
	// services/workflow/processor/engines/processor/engine.go's 402 handling).
	if strings.HasPrefix(errorMsg, "richapi_insufficient_credits_byok:") ||
		strings.HasPrefix(errorMsg, "richapi_insufficient_credits:") {
		return ErrorTypeRichAPICredits
	}

	// Check for engine-emitted validation prefixes before generic keyword matching so
	// parameter names like "token", "config", or "connection_id" are not misclassified.
	if strings.HasPrefix(errorMsg, "validation_missing:") || strings.HasPrefix(errorMsg, "validation_failed:") {
		return ErrorTypeValidation
	}

	// "API returned status 400: <body>": the status code decides the type. Words in the
	// provider's body ("pagination_token", "temporarily unavailable", a request id that
	// contains "429") must not. 401, 403, 429 and 404 keep the keyword checks below,
	// which give them their specific messages.
	// The engine's not-found result; its body can contain words like "token".
	if strings.Contains(errorMsg, providerNotFoundMarker) {
		return ErrorTypeDataNotFound
	}
	if m := reAPIStatusPrefix.FindStringSubmatch(errorMsg); m != nil {
		switch m[1] {
		case "401", "403", "429", "404":
		default:
			return ErrorTypeAPICall
		}
	}

	// Check for webhook callback errors FIRST (very specific patterns)
	webhookPatterns := []string{
		"webhook callback timed out",
		"webhook callback",
		"webhook_base_url",
		"webhookconfig",
	}
	for _, pattern := range webhookPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeWebhookCallback
		}
	}

	// Check for rate limit errors FIRST (before general API errors)
	rateLimitPatterns := []string{
		"rate limit", "too many requests", "429", "quota exceeded",
		"throttled", "rate exceeded",
	}
	for _, pattern := range rateLimitPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeRateLimit
		}
	}

	// Check for permission errors BEFORE general API errors
	permissionPatterns := []string{
		"forbidden", "403", "permission denied", "access denied",
		"insufficient permissions", "not authorized",
	}
	for _, pattern := range permissionPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypePermission
		}
	}

	// Check for authentication errors
	authPatterns := []string{
		"oauth2", "token", "authentication", "unauthorized",
		"access_token", "refresh_token", "authorization",
		"credential", "api key", "bearer", "client_id", "client_secret",
	}
	for _, pattern := range authPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeAuthentication
		}
	}

	// Check for data not found patterns (before general API errors with status codes)
	notFoundPatterns := []string{
		"not found", "no_result", "no result", "no data found",
		"no matches found", "profile not found", "user not found",
		"company not found", "person not found", "email not found",
		"no records found", "no enrichment data", "data not available",
		"not_found", "no_data", "no information", "unavailable",
		"does not exist", "extracted value not found",
	}
	for _, pattern := range notFoundPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeDataNotFound
		}
	}

	// Check for API call errors with status codes (check after specific status codes like 429, 403)
	if reStatusCode.MatchString(lowerMsg) ||
		reReturnedStatusCode.MatchString(lowerMsg) {
		return ErrorTypeAPICall
	}

	// Check for configuration errors
	configPatterns := []string{
		"configuration", "config", "invalid column", "must have",
		"failed to parse", "failed to get", "no action_id",
		"no waterfall_template_id", "no formula", "no output_mapping",
	}
	for _, pattern := range configPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeConfiguration
		}
	}

	// Check for formula evaluation errors
	formulaPatterns := []string{
		"formula", "evaluation failed", "coalesce", "arithmetic",
		"expression", "calculation",
	}
	for _, pattern := range formulaPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeFormulaEvaluation
		}
	}

	// Check for network errors
	networkPatterns := []string{
		"connection", "timeout", "network", "dial", "refused",
		"no such host", "api call failed", "request failed",
	}
	for _, pattern := range networkPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeNetwork
		}
	}

	// Check for dependency errors
	dependencyPatterns := []string{
		"dependency", "depends_on", "condition_not_met", "run_condition_not_met", "dependency_value_empty",
		"prerequisite", "required column",
	}
	for _, pattern := range dependencyPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeDependency
		}
	}

	// Check for validation errors (check for "validation_failed:" prefix first for specificity)
	if strings.HasPrefix(errorMsg, "validation_failed:") {
		return ErrorTypeValidation
	}
	validationPatterns := []string{
		"validation", "invalid", "malformed", "schema",
	}
	for _, pattern := range validationPatterns {
		if strings.Contains(lowerMsg, pattern) {
			return ErrorTypeValidation
		}
	}

	return ErrorTypeUnknown
}

// convertNotFoundError converts data not found errors
func convertNotFoundError(errorMsg string) string {
	// Check for specific status codes
	if strings.Contains(strings.ToLower(errorMsg), "404") {
		return "Data not found - The requested information is not available from this provider"
	}

	// Check if it mentions extracted value
	if strings.Contains(strings.ToLower(errorMsg), "extracted value") {
		return "No data available - The provider returned a response but the expected information was not present"
	}

	// Generic not found message
	return "Data not found - The requested information is not available"
}

// convertAPIError converts API-related errors
func convertAPIError(errorMsg string) string {
	lowerMsg := strings.ToLower(errorMsg)

	// Extract status code if present
	matches := reStatusCode.FindStringSubmatch(lowerMsg)

	if len(matches) > 1 {
		statusCode := matches[1]
		switch statusCode {
		case "400":
			return "Bad request - The API request was invalid. Please check your configuration"
		case "401":
			return "Authentication failed - Please verify your API credentials"
		case "402":
			// A platform key out of credits: no balance or provider detail for the user.
			return "Service temporarily unavailable - Please try again later or contact support"
		case "403":
			return "Access denied - You don't have permission to access this resource"
		case "404":
			return "Resource not found - The requested API endpoint or data doesn't exist"
		case "429":
			return "Rate limit exceeded - Too many requests. Please try again later"
		case "500":
			return "Server error - The API provider is experiencing issues. Please try again later"
		case "502", "503", "504":
			return "Service unavailable - The API provider is temporarily unavailable. Please try again later"
		case "409":
			return "Conflict - Data already exists. Please check your input or try again with different data"
		default:
			return fmt.Sprintf("API request failed with status %s - Please contact support if the issue persists", statusCode)
		}
	}

	// Check for specific API error patterns
	if strings.Contains(lowerMsg, "api call failed") {
		return "API request failed - Unable to complete the API call. Please try again"
	}

	return "API request failed - There was an error communicating with the data provider"
}

// missingAIKeyMessage names the AI provider whose key is missing. The engine
// reports it as "API key for provider <name> not found ..." or "... is empty".
func missingAIKeyMessage(errorMsg string) (string, bool) {
	const marker = "API key for provider "
	_, rest, found := strings.Cut(errorMsg, marker)
	if !found {
		return "", false
	}
	name, tail, _ := strings.Cut(rest, " ")
	if !strings.HasPrefix(tail, "not found") && !strings.HasPrefix(tail, "is empty") {
		return "", false
	}
	display := map[string]string{
		"openrouter": "OpenRouter", "openai": "OpenAI", "anthropic": "Anthropic",
		"gemini": "Gemini", "perplexity": "Perplexity",
	}[strings.ToLower(name)]
	if display == "" {
		display = name
	}
	return fmt.Sprintf("Add your %s key in Integrations to use AI columns.", display), true
}

// convertAuthError converts authentication errors
func convertAuthError(errorMsg string) string {
	lowerMsg := strings.ToLower(errorMsg)

	if strings.Contains(lowerMsg, "oauth2 authorization_code flow requires user authorization") {
		return "Authentication required - Please connect your account to continue. Go to Settings to authenticate"
	}

	if strings.Contains(lowerMsg, "insufficient credentials") {
		return "Missing credentials - Please add your API credentials in Settings"
	}

	if strings.Contains(lowerMsg, "access_token not found") || strings.Contains(lowerMsg, "token not found") {
		return "Invalid token response - The authentication provider returned an unexpected response. Please re-authenticate"
	}

	if strings.Contains(lowerMsg, "failed to get oauth2 token") {
		return "Authentication failed - Unable to obtain access token. Please re-authenticate in Settings"
	}

	if strings.Contains(lowerMsg, "token request failed") || strings.Contains(lowerMsg, "token refresh failed") {
		return "Authentication expired - Your session has expired. Please re-authenticate in Settings"
	}

	if strings.Contains(lowerMsg, "unauthorized") {
		return "Authentication failed - Your credentials are invalid or expired. Please re-authenticate"
	}

	return "Authentication error - Please verify your credentials in Settings"
}

// convertConfigError converts configuration errors
func convertConfigError(errorMsg string) string {
	lowerMsg := strings.ToLower(errorMsg)

	if strings.Contains(lowerMsg, "no action_id") || strings.Contains(lowerMsg, "no waterfall_template_id") {
		return "Configuration error - This column is not properly configured. Please check the column settings"
	}

	if strings.Contains(lowerMsg, "failed to parse") {
		return "Configuration error - Invalid configuration format. Please check the column settings"
	}

	if strings.Contains(lowerMsg, "failed to get action registry") {
		return "Configuration error - The selected action is not available. Please select a different action"
	}

	if strings.Contains(lowerMsg, "failed to get action package") {
		return "Configuration error - The data provider is not available. Please contact support"
	}

	if strings.Contains(lowerMsg, "no formula") {
		return "Configuration error - This derived column requires a formula. Please add a formula in column settings"
	}

	if strings.Contains(lowerMsg, "no output_mapping") {
		return "Configuration error - Output mapping is missing. Please configure the output mapping"
	}

	return "Configuration error - This column is not properly configured. Please check the settings"
}

// convertFormulaError converts formula evaluation errors
func convertFormulaError(errorMsg string) string {
	lowerMsg := strings.ToLower(errorMsg)

	if strings.Contains(lowerMsg, "formula evaluation failed") {
		// Try to extract the specific error if present
		if strings.Contains(lowerMsg, "division by zero") {
			return "Formula error - Division by zero. Please check your formula"
		}
		if strings.Contains(lowerMsg, "undefined variable") || strings.Contains(lowerMsg, "column not found") {
			return "Formula error - Referenced column not found. Please check your formula dependencies"
		}
		// Pass through our own column-naming messages ("column 'X' is not a number ...").
		if i := strings.Index(errorMsg, "column '"); i >= 0 && (strings.Contains(lowerMsg, "is not a number") || strings.Contains(lowerMsg, "is empty;")) {
			return "Formula error - " + errorMsg[i:]
		}
		return "Formula error - Unable to evaluate the formula. Please check your formula syntax"
	}

	return "Formula error - There was an error evaluating the formula. Please verify your formula"
}

// convertNetworkError converts network-related errors
func convertNetworkError(errorMsg string) string {
	lowerMsg := strings.ToLower(errorMsg)

	if strings.Contains(lowerMsg, "timeout") {
		return "Request timeout - The API request took too long to respond. Please try again"
	}

	if strings.Contains(lowerMsg, "connection refused") {
		return "Connection failed - Unable to connect to the API provider. Please try again later"
	}

	if strings.Contains(lowerMsg, "no such host") {
		return "Connection failed - Unable to reach the API provider. Please check your internet connection"
	}

	if strings.Contains(lowerMsg, "api call failed") {
		return "Request failed - Unable to complete the request. Please try again"
	}

	return "Network error - Unable to connect to the data provider. Please check your connection and try again"
}

// convertDependencyError converts dependency-related errors
func convertDependencyError(errorMsg string) string {
	lowerMsg := strings.ToLower(errorMsg)

	if strings.Contains(lowerMsg, "dependency_value_empty") {
		// The workflow writes "dependency_value_empty: <state>: <column name>".
		if parts := strings.SplitN(errorMsg, ": ", 3); len(parts) == 3 {
			name := parts[2]
			switch parts[1] {
			case "failed":
				return fmt.Sprintf("Skipped - %q failed on this row, so this column had no input", name)
			case "skipped":
				return fmt.Sprintf("Skipped - %q was skipped on this row, so this column had no input", name)
			case "empty":
				return fmt.Sprintf("Skipped - %q is empty on this row, so this column had no input", name)
			case "not_run":
				return fmt.Sprintf("Skipped - %q has not run on this row yet. Run it first", name)
			}
		}
		return "Dependency not met - This column was skipped because required dependency values are empty"
	}

	if strings.Contains(lowerMsg, "run_condition_not_met") || strings.Contains(lowerMsg, "condition_not_met") {
		return "Skipped - This column was skipped because its run conditions were not met"
	}

	return "Dependency not met - This column requires data from other columns to be completed first"
}

// parseValidationParams splits a comma-separated list of parameter names after a prefix.
func parseValidationParams(errorMsg, prefix string) []string {
	paramsStr := strings.TrimSpace(strings.TrimPrefix(errorMsg, prefix))
	if paramsStr == "" {
		return nil
	}
	params := strings.Split(paramsStr, ",")
	paramList := make([]string, 0, len(params))
	for _, p := range params {
		p = strings.TrimSpace(p)
		if p != "" {
			paramList = append(paramList, p)
		}
	}
	return paramList
}

// convertValidationError converts validation errors
func convertValidationError(errorMsg string) string {
	// Missing or empty required parameters: "validation_missing: param1, param2"
	if strings.HasPrefix(errorMsg, "validation_missing:") {
		paramList := parseValidationParams(errorMsg, "validation_missing:")
		if len(paramList) == 1 {
			return fmt.Sprintf("Validation failed - The required parameter '%s' is missing or empty. Please check your input data.", paramList[0])
		} else if len(paramList) > 1 {
			paramsStr := strings.Join(paramList[:len(paramList)-1], ", ") + " and " + paramList[len(paramList)-1]
			return fmt.Sprintf("Validation failed - The required parameters %s are missing or empty. Please check your input data.", paramsStr)
		}
	}

	// Pattern mismatch validation errors: "validation_failed: param1, param2"
	if strings.HasPrefix(errorMsg, "validation_failed:") {
		paramList := parseValidationParams(errorMsg, "validation_failed:")
		if len(paramList) == 1 {
			return fmt.Sprintf("Validation failed - The parameter '%s' does not match the required pattern. Please check your input data.", paramList[0])
		} else if len(paramList) > 1 {
			paramsStr := strings.Join(paramList[:len(paramList)-1], ", ") + " and " + paramList[len(paramList)-1]
			return fmt.Sprintf("Validation failed - The parameters %s do not match the required patterns. Please check your input data.", paramsStr)
		}
	}

	return "Validation error - The provided data is invalid. Please check your input"
}

// convertRateLimitError converts rate limit errors
func convertRateLimitError(errorMsg string) string {
	return "Rate limit exceeded - Too many requests to the API provider. Please try again in a few minutes"
}

// convertPermissionError converts permission errors
func convertPermissionError(errorMsg string) string {
	return "Access denied - You don't have permission to access this resource. Please check your account permissions"
}

// convertGenericError converts any other errors
func convertGenericError(errorMsg string) string {
	// If the error is already user-friendly (doesn't contain technical terms), return as is
	lowerMsg := strings.ToLower(errorMsg)
	technicalTerms := []string{
		"failed to", "error:", "panic:", "nil pointer", "unmarsh",
		"%w", "%s", "%d", "context deadline", "goroutine",
	}

	hasTechnicalTerms := false
	for _, term := range technicalTerms {
		if strings.Contains(lowerMsg, term) {
			hasTechnicalTerms = true
			break
		}
	}

	if !hasTechnicalTerms && len(errorMsg) < 150 {
		// Error seems user-friendly already
		return errorMsg
	}

	// Return a generic user-friendly message
	return "An unexpected error occurred. Please try again or contact support if the issue persists"
}

// GetErrorSuggestion provides actionable suggestions based on error type
func GetErrorSuggestion(errorMsg string) string {
	errorType := detectErrorType(errorMsg)

	switch errorType {
	case ErrorTypeDataNotFound:
		return "Try using a different data provider or check if the input data is correct"
	case ErrorTypeAuthentication:
		return "Go to Settings > Integrations to re-authenticate your account"
	case ErrorTypeConfiguration:
		return "Check the column configuration in the workflow editor"
	case ErrorTypeFormulaEvaluation:
		return "Review your formula syntax and ensure all referenced columns exist"
	case ErrorTypeNetwork:
		return "Check your internet connection and try again"
	case ErrorTypeRateLimit:
		return "Wait a few minutes before trying again, or upgrade your plan for higher limits"
	case ErrorTypePermission:
		return "Contact your administrator to grant the necessary permissions"
	default:
		return "Contact support if this error persists"
	}
}
