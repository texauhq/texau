package data

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDetectErrorType(t *testing.T) {
	tests := []struct {
		name         string
		errorMsg     string
		expectedType ErrorType
	}{
		// Rate limit errors
		{
			name:         "rate limit exceeded",
			errorMsg:     "Error: rate limit exceeded",
			expectedType: ErrorTypeRateLimit,
		},
		{
			name:         "too many requests",
			errorMsg:     "Too many requests. Please try again later",
			expectedType: ErrorTypeRateLimit,
		},
		{
			name:         "status 429",
			errorMsg:     "API returned status 429",
			expectedType: ErrorTypeRateLimit,
		},
		// Permission errors
		{
			name:         "forbidden access",
			errorMsg:     "Access forbidden",
			expectedType: ErrorTypePermission,
		},
		{
			name:         "status 403",
			errorMsg:     "API returned status 403",
			expectedType: ErrorTypePermission,
		},
		{
			name:         "permission denied",
			errorMsg:     "Permission denied: insufficient permissions",
			expectedType: ErrorTypePermission,
		},
		// Authentication errors
		{
			name:         "oauth2 error",
			errorMsg:     "oauth2 authorization_code flow requires user authorization",
			expectedType: ErrorTypeAuthentication,
		},
		{
			name:         "token not found",
			errorMsg:     "access_token not found in response",
			expectedType: ErrorTypeAuthentication,
		},
		{
			name:         "unauthorized",
			errorMsg:     "Unauthorized: Invalid credentials",
			expectedType: ErrorTypeAuthentication,
		},
		// Data not found errors
		{
			name:         "not found",
			errorMsg:     "Data not found",
			expectedType: ErrorTypeDataNotFound,
		},
		{
			name:         "no result",
			errorMsg:     "No result returned from API",
			expectedType: ErrorTypeDataNotFound,
		},
		{
			name:         "profile not found",
			errorMsg:     "Profile not found for this email",
			expectedType: ErrorTypeDataNotFound,
		},
		{
			name:         "extracted value not found",
			errorMsg:     "Extracted value not found in response",
			expectedType: ErrorTypeDataNotFound,
		},
		// API call errors
		{
			name:         "status 500",
			errorMsg:     "API returned status 500",
			expectedType: ErrorTypeAPICall,
		},
		{
			name:         "status 400",
			errorMsg:     "Bad request: returned status 400",
			expectedType: ErrorTypeAPICall,
		},
		// Configuration errors
		{
			name:         "no action_id",
			errorMsg:     "Configuration error: no action_id provided",
			expectedType: ErrorTypeConfiguration,
		},
		{
			name:         "failed to parse config",
			errorMsg:     "failed to parse configuration",
			expectedType: ErrorTypeConfiguration,
		},
		{
			name:         "no formula",
			errorMsg:     "Error: no formula specified",
			expectedType: ErrorTypeConfiguration,
		},
		// Formula evaluation errors
		{
			name:         "formula evaluation failed",
			errorMsg:     "Formula evaluation failed: invalid syntax",
			expectedType: ErrorTypeFormulaEvaluation,
		},
		{
			name:         "arithmetic error",
			errorMsg:     "Arithmetic expression error",
			expectedType: ErrorTypeFormulaEvaluation,
		},
		// Network errors
		{
			name:         "connection timeout",
			errorMsg:     "Connection timeout after 30s",
			expectedType: ErrorTypeNetwork,
		},
		{
			name:         "connection refused",
			errorMsg:     "Connection refused by host",
			expectedType: ErrorTypeNetwork,
		},
		{
			name:         "no such host",
			errorMsg:     "No such host: api.example.com",
			expectedType: ErrorTypeNetwork,
		},
		// Dependency errors
		{
			name:         "condition not met",
			errorMsg:     "condition_not_met: required column not completed",
			expectedType: ErrorTypeDependency,
		},
		{
			name:         "dependency error",
			errorMsg:     "Dependency error: prerequisite column failed",
			expectedType: ErrorTypeDependency,
		},
		{
			name:         "dependency value empty",
			errorMsg:     "dependency_value_empty",
			expectedType: ErrorTypeDependency,
		},
		{
			name:         "run condition not met",
			errorMsg:     "run_condition_not_met",
			expectedType: ErrorTypeDependency,
		},
		// Validation errors
		{
			name:         "validation failed prefix",
			errorMsg:     "validation_failed: email, phone",
			expectedType: ErrorTypeValidation,
		},
		{
			name:         "validation error",
			errorMsg:     "Validation error: invalid input",
			expectedType: ErrorTypeValidation,
		},
		{
			name:         "invalid schema",
			errorMsg:     "Invalid schema provided",
			expectedType: ErrorTypeValidation,
		},
		// Unknown errors
		{
			name:         "unknown error",
			errorMsg:     "Something went wrong",
			expectedType: ErrorTypeUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := detectErrorType(tt.errorMsg)
			assert.Equal(t, tt.expectedType, result)
		})
	}
}

// TestRichAPIInsufficientCreditsErrorPassesThroughExactly checks that when the engine
// emits a "richapi_insufficient_credits:" marker (from 402 handling in
// services/workflow/processor/engines/processor/engine.go), ConvertErrorToUserFriendly
// returns the exact, unparaphrased user-facing sentence regardless of length.
func TestRichAPIInsufficientCreditsErrorPassesThroughExactly(t *testing.T) {
	const wantHostedMsg = "Your RichAPI key has no credits to continue using the platform. Try removing your RichAPI key from Integrations to use platform credits instead."

	assert.Equal(t, ErrorTypeRichAPICredits, detectErrorType("richapi_insufficient_credits: "+wantHostedMsg))
	assert.Equal(t, wantHostedMsg, ConvertErrorToUserFriendly("richapi_insufficient_credits: "+wantHostedMsg))

	const wantBYOKMsg = "Your RichAPI key has no credits remaining. Top up your RichAPI balance or update your RichAPI key in Integrations."

	assert.Equal(t, ErrorTypeRichAPICredits, detectErrorType("richapi_insufficient_credits_byok: "+wantBYOKMsg))
	assert.Equal(t, wantBYOKMsg, ConvertErrorToUserFriendly("richapi_insufficient_credits_byok: "+wantBYOKMsg))
}

func TestConvertErrorToUserFriendly_RichAPINotConnected(t *testing.T) {
	msg := RichAPINotConnectedPrefix + " workspace has no verified RichAPI key"

	assert.Equal(t, ErrorTypeRichAPINotConnected, detectErrorType(msg))
	assert.Equal(t, "Connect your RichAPI key in Integrations to run enrichments.", ConvertErrorToUserFriendly(msg))
}

func TestConvertErrorToUserFriendly(t *testing.T) {
	tests := []struct {
		name     string
		errorMsg string
		expected string
	}{
		// Empty error
		{
			name:     "empty error",
			errorMsg: "",
			expected: "",
		},
		// Data not found errors
		{
			name:     "404 not found",
			errorMsg: "API returned status 404 - not found",
			expected: "Data not found - The requested information is not available from this provider",
		},
		{
			name:     "extracted value not found",
			errorMsg: "Extracted value not found in response",
			expected: "No data available - The provider returned a response but the expected information was not present",
		},
		{
			name:     "generic not found",
			errorMsg: "Profile not found",
			expected: "Data not found - The requested information is not available",
		},
		// API errors
		{
			name:     "status 400",
			errorMsg: "API returned status 400",
			expected: "Bad request - The API request was invalid. Please check your configuration",
		},
		{
			name:     "status 401",
			errorMsg: "API returned status 401",
			expected: "Authentication failed - Please verify your API credentials",
		},
		{
			name:     "status 429",
			errorMsg: "API returned status 429",
			expected: "Rate limit exceeded - Too many requests to the API provider. Please try again in a few minutes",
		},
		{
			name:     "status 500",
			errorMsg: "Server returned status 500",
			expected: "Server error - The API provider is experiencing issues. Please try again later",
		},
		{
			name:     "status 503",
			errorMsg: "Service returned status 503",
			expected: "Service unavailable - The API provider is temporarily unavailable. Please try again later",
		},
		// Authentication errors
		{
			name:     "oauth2 authorization required",
			errorMsg: "oauth2 authorization_code flow requires user authorization",
			expected: "Authentication required - Please connect your account to continue. Go to Settings to authenticate",
		},
		{
			name:     "access token not found",
			errorMsg: "access_token not found in response",
			expected: "Invalid token response - The authentication provider returned an unexpected response. Please re-authenticate",
		},
		{
			name:     "failed to get oauth2 token",
			errorMsg: "Failed to get oauth2 token",
			expected: "Authentication failed - Unable to obtain access token. Please re-authenticate in Settings",
		},
		{
			name:     "token refresh failed",
			errorMsg: "Token refresh failed",
			expected: "Authentication expired - Your session has expired. Please re-authenticate in Settings",
		},
		{
			name:     "unauthorized",
			errorMsg: "Unauthorized access",
			expected: "Authentication failed - Your credentials are invalid or expired. Please re-authenticate",
		},
		// Configuration errors
		{
			name:     "no action_id",
			errorMsg: "Configuration error: no action_id",
			expected: "Configuration error - This column is not properly configured. Please check the column settings",
		},
		{
			name:     "failed to parse config",
			errorMsg: "Failed to parse configuration JSON",
			expected: "Configuration error - Invalid configuration format. Please check the column settings",
		},
		{
			name:     "no formula",
			errorMsg: "Error: no formula specified",
			expected: "Configuration error - This derived column requires a formula. Please add a formula in column settings",
		},
		{
			name:     "no output_mapping",
			errorMsg: "Configuration: no output_mapping",
			expected: "Configuration error - Output mapping is missing. Please configure the output mapping",
		},
		// Formula errors
		{
			name:     "formula evaluation failed - division by zero",
			errorMsg: "Formula evaluation failed: division by zero",
			expected: "Formula error - Division by zero. Please check your formula",
		},
		{
			name:     "formula evaluation failed - undefined variable",
			errorMsg: "Formula evaluation failed: undefined variable 'column_name'",
			expected: "Formula error - Referenced column not found. Please check your formula dependencies",
		},
		{
			name:     "formula evaluation failed - generic",
			errorMsg: "Formula evaluation failed",
			expected: "Formula error - Unable to evaluate the formula. Please check your formula syntax",
		},
		// Network errors
		{
			name:     "timeout",
			errorMsg: "Request timeout after 30 seconds",
			expected: "Request timeout - The API request took too long to respond. Please try again",
		},
		{
			name:     "connection refused",
			errorMsg: "Connection refused by server",
			expected: "Connection failed - Unable to connect to the API provider. Please try again later",
		},
		{
			name:     "no such host",
			errorMsg: "Error: no such host api.example.com",
			expected: "Connection failed - Unable to reach the API provider. Please check your internet connection",
		},
		// Dependency errors
		{
			name:     "condition not met",
			errorMsg: "condition_not_met: required fields missing",
			expected: "Skipped - This column was skipped because its run conditions were not met",
		},
		{
			name:     "dependency not met",
			errorMsg: "Dependency error: prerequisite column not completed",
			expected: "Dependency not met - This column requires data from other columns to be completed first",
		},
		{
			name:     "dependency value empty",
			errorMsg: "dependency_value_empty",
			expected: "Dependency not met - This column was skipped because required dependency values are empty",
		},
		{
			name:     "dependency failed upstream",
			errorMsg: "dependency_value_empty: failed: Work Email",
			expected: `Skipped - "Work Email" failed on this row, so this column had no input`,
		},
		{
			name:     "dependency empty upstream",
			errorMsg: "dependency_value_empty: empty: Company Domain",
			expected: `Skipped - "Company Domain" is empty on this row, so this column had no input`,
		},
		{
			name:     "dependency not run yet",
			errorMsg: "dependency_value_empty: not_run: Full Name",
			expected: `Skipped - "Full Name" has not run on this row yet. Run it first`,
		},
		{
			name:     "run condition not met",
			errorMsg: "run_condition_not_met",
			expected: "Skipped - This column was skipped because its run conditions were not met",
		},
		// Validation errors
		{
			name:     "validation failed single param",
			errorMsg: "validation_failed: email",
			expected: "Validation failed - The parameter 'email' does not match the required pattern. Please check your input data.",
		},
		{
			name:     "validation failed multiple params",
			errorMsg: "validation_failed: email, phone, address",
			expected: "Validation failed - The parameters email, phone and address do not match the required patterns. Please check your input data.",
		},
		{
			name:     "validation error generic",
			errorMsg: "Validation error: invalid input",
			expected: "Validation error - The provided data is invalid. Please check your input",
		},
		// Rate limit errors
		{
			name:     "rate limit exceeded",
			errorMsg: "Rate limit exceeded for this API",
			expected: "Rate limit exceeded - Too many requests to the API provider. Please try again in a few minutes",
		},
		// Permission errors
		{
			name:     "access denied",
			errorMsg: "Access denied: forbidden",
			expected: "Access denied - You don't have permission to access this resource. Please check your account permissions",
		},
		// Webhook callback errors
		{
			name:     "webhook callback timeout",
			errorMsg: "webhook callback timed out after 90000ms waiting for correlationID abc-123",
			expected: "The provider did not respond in time. This may be a temporary issue — please try again. If it continues, check the provider's service status.",
		},
		{
			name:     "webhook base url not configured",
			errorMsg: "WEBHOOK_BASE_URL is not configured — cannot execute webhook action my_action",
			expected: "Webhook callback URL is not configured. Please contact support to enable webhook-based actions.",
		},
		{
			name:     "malformed webhook config",
			errorMsg: "malformed webhookConfig in actionConfig — cannot determine dispatch mode",
			expected: "This action has an invalid webhook configuration. Please contact support.",
		},
		{
			name:     "webhook callback not received",
			errorMsg: "webhook callback channel closed unexpectedly",
			expected: "The provider callback was not received. Please try again or contact support if this persists.",
		},
		// Generic errors
		{
			name:     "user friendly error",
			errorMsg: "This is a clear error message",
			expected: "This is a clear error message",
		},
		{
			name:     "technical error",
			errorMsg: "Failed to process data: unexpected error occurred",
			expected: "An unexpected error occurred. Please try again or contact support if the issue persists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertErrorToUserFriendly(tt.errorMsg)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetErrorSuggestion(t *testing.T) {
	tests := []struct {
		name        string
		errorMsg    string
		expectedMsg string
	}{
		{
			name:        "data not found",
			errorMsg:    "Profile not found",
			expectedMsg: "Try using a different data provider or check if the input data is correct",
		},
		{
			name:        "authentication error",
			errorMsg:    "oauth2 token expired",
			expectedMsg: "Go to Settings > Integrations to re-authenticate your account",
		},
		{
			name:        "configuration error",
			errorMsg:    "no action_id specified",
			expectedMsg: "Check the column configuration in the workflow editor",
		},
		{
			name:        "formula error",
			errorMsg:    "Formula evaluation failed",
			expectedMsg: "Review your formula syntax and ensure all referenced columns exist",
		},
		{
			name:        "network error",
			errorMsg:    "Connection timeout",
			expectedMsg: "Check your internet connection and try again",
		},
		{
			name:        "rate limit error",
			errorMsg:    "Rate limit exceeded",
			expectedMsg: "Wait a few minutes before trying again, or upgrade your plan for higher limits",
		},
		{
			name:        "permission error",
			errorMsg:    "Access forbidden",
			expectedMsg: "Contact your administrator to grant the necessary permissions",
		},
		{
			name:        "unknown error",
			errorMsg:    "Something unexpected happened",
			expectedMsg: "Contact support if this error persists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetErrorSuggestion(tt.errorMsg)
			assert.Equal(t, tt.expectedMsg, result)
		})
	}
}

func TestConvertAPIError_AllStatusCodes(t *testing.T) {
	statusCodeTests := []struct {
		statusCode string
		errorMsg   string
		contains   string
	}{
		{"400", "API returned status 400", "Bad request"},
		{"401", "API returned status 401", "Authentication failed"},
		{"403", "API returned status 403", "Access denied"},
		{"404", "API returned status 404", "Resource not found"},
		{"429", "API returned status 429", "Rate limit exceeded"},
		{"500", "API returned status 500", "Server error"},
		{"502", "API returned status 502", "Service unavailable"},
		{"503", "API returned status 503", "Service unavailable"},
		{"504", "API returned status 504", "Service unavailable"},
		{"418", "API returned status 418", "API request failed with status 418"},
	}

	for _, tt := range statusCodeTests {
		t.Run("status_"+tt.statusCode, func(t *testing.T) {
			result := ConvertErrorToUserFriendly(tt.errorMsg)
			assert.Contains(t, result, tt.contains)
		})
	}
}

// A provider's 400 body names fields like "pagination_token" and carries request ids
// with any digits. The status code decides the error type, not words in the body.
func TestConvertAPIError_BodyWordsDoNotOverrideStatus(t *testing.T) {
	tests := []struct {
		name     string
		errorMsg string
		contains string
	}{
		{"400 naming a token field", `API returned status 400: {"error": "Unknown input field(s): size, useCache", "supported_fields": {"accepted": ["limit", "pagination_token", "type", "urn"]}}`, "Bad request"},
		{"400 with 429 inside a request id", `API returned status 400: {"error": "url must be a valid HTTP or HTTPS URL", "richapi_meta": {"request_id": "req-aad1429e"}}`, "Bad request"},
		{"500 mentioning authorization header", `API returned status 500: {"error": "upstream rejected the Authorization header"}`, "Server error"},
		{"401 still authentication", `API returned status 401: {"error": "invalid api key"}`, "Authentication"},
		{"502 saying unavailable is not 'data not found'", `API returned status 502: {"error": "The upstream service is temporarily unavailable. Please try again later."}`, "Service unavailable"},
		{"404 is still data not found", `API returned status 404: {"error": "The requested resource was not found."}`, "not found"},
		{"AI input too large names the limit", "AI prompt input is too large (583868 characters). Maximum allowed: 500000 characters. To fix: (1) Reduce input data, or (2) Increase 'max_input_character' in AI column settings", "too large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, ConvertErrorToUserFriendly(tt.errorMsg), tt.contains)
		})
	}
}

func TestConvertValidationError_MultipleParams(t *testing.T) {
	tests := []struct {
		name     string
		errorMsg string
		expected string
	}{
		{
			name:     "two params",
			errorMsg: "validation_failed: email, phone",
			expected: "Validation failed - The parameters email and phone do not match the required patterns. Please check your input data.",
		},
		{
			name:     "three params",
			errorMsg: "validation_failed: email, phone, address",
			expected: "Validation failed - The parameters email, phone and address do not match the required patterns. Please check your input data.",
		},
		{
			name:     "params with spaces",
			errorMsg: "validation_failed:  email  ,  phone  ",
			expected: "Validation failed - The parameters email and phone do not match the required patterns. Please check your input data.",
		},
		{
			name:     "validation_failed with no params",
			errorMsg: "validation_failed:",
			expected: "Validation error - The provided data is invalid. Please check your input",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertErrorToUserFriendly(tt.errorMsg)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestConvertValidationError_MissingParams(t *testing.T) {
	tests := []struct {
		name     string
		errorMsg string
		expected string
	}{
		{
			name:     "single missing param",
			errorMsg: "validation_missing: messy_url",
			expected: "Validation failed - The required parameter 'messy_url' is missing or empty. Please check your input data.",
		},
		{
			name:     "two missing params",
			errorMsg: "validation_missing: messy_url, profile_linkedin_url",
			expected: "Validation failed - The required parameters messy_url and profile_linkedin_url are missing or empty. Please check your input data.",
		},
		{
			name:     "three missing params",
			errorMsg: "validation_missing: email, phone, address",
			expected: "Validation failed - The required parameters email, phone and address are missing or empty. Please check your input data.",
		},
		{
			name:     "missing params with extra spaces",
			errorMsg: "validation_missing:  messy_url  ,  profile_linkedin_url  ",
			expected: "Validation failed - The required parameters messy_url and profile_linkedin_url are missing or empty. Please check your input data.",
		},
		{
			name:     "missing param whose name contains auth keyword",
			errorMsg: "validation_missing: access_token",
			expected: "Validation failed - The required parameter 'access_token' is missing or empty. Please check your input data.",
		},
		{
			name:     "validation_missing with no params",
			errorMsg: "validation_missing:",
			expected: "Validation error - The provided data is invalid. Please check your input",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, ErrorTypeValidation, detectErrorType(tt.errorMsg))
			result := ConvertErrorToUserFriendly(tt.errorMsg)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestErrorTypePriority(t *testing.T) {
	// Test that rate limit is detected before general API error
	t.Run("rate limit before api error", func(t *testing.T) {
		errorMsg := "API returned status 429 - rate limit exceeded"
		errorType := detectErrorType(errorMsg)
		assert.Equal(t, ErrorTypeRateLimit, errorType)
	})

	// Test that permission is detected before general API error
	t.Run("permission before api error", func(t *testing.T) {
		errorMsg := "API returned status 403 - forbidden"
		errorType := detectErrorType(errorMsg)
		assert.Equal(t, ErrorTypePermission, errorType)
	})

	// Test that data not found is detected before general API error
	t.Run("not found before api error", func(t *testing.T) {
		errorMsg := "API returned status 404 - not found"
		errorType := detectErrorType(errorMsg)
		assert.Equal(t, ErrorTypeDataNotFound, errorType)
	})
}

func TestConvertGenericError_TechnicalTermsDetection(t *testing.T) {
	tests := []struct {
		name          string
		errorMsg      string
		shouldConvert bool
	}{
		{
			name:          "technical error with 'failed to'",
			errorMsg:      "failed to connect to database",
			shouldConvert: true,
		},
		{
			name:          "technical error with error prefix",
			errorMsg:      "error: something went wrong",
			shouldConvert: true,
		},
		{
			name:          "technical error with panic",
			errorMsg:      "panic: runtime error",
			shouldConvert: true,
		},
		{
			name:          "user friendly short message",
			errorMsg:      "This is a clear message",
			shouldConvert: false,
		},
		{
			name:          "very long message gets converted",
			errorMsg:      "This is a very long error message that exceeds the 150 character limit and should be converted to a generic message even if it doesn't contain technical terms to make it more user friendly",
			shouldConvert: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ConvertErrorToUserFriendly(tt.errorMsg)
			if tt.shouldConvert {
				assert.Equal(t, "An unexpected error occurred. Please try again or contact support if the issue persists", result)
			} else {
				assert.Equal(t, tt.errorMsg, result)
			}
		})
	}
}

func TestConvertErrorToUserFriendly_MissingAIKeyNamesProvider(t *testing.T) {
	raw := "API key for provider openrouter not found in Secrets Manager: credstore: secret not found"
	assert.Equal(t, "Add your OpenRouter key in Integrations to use AI columns.", ConvertErrorToUserFriendly(raw))
	assert.Equal(t, "Add your OpenAI key in Integrations to use AI columns.", ConvertErrorToUserFriendly("API key for provider openai is empty"))
}

// Users never see provider text: the status code picks a fixed message and the reply is
// dropped. A body word like "token" must not pick the message either.
func TestConvertErrorToUserFriendly_NeverShowsProviderReply(t *testing.T) {
	tests := []struct {
		name, raw, want string
	}{
		{"400 json message", `API returned status 400: {"error":"Bad Request","message":"limit must be at least 1."}`,
			"Bad request - The API request was invalid. Please check your configuration"},
		{"422 json error", `API returned status 422: {"error":"The request data could not be processed. Please check your input."}`,
			"API request failed with status 422 - Please contact support if the issue persists"},
		{"404 not found body with token word", `API returned not found response: {"message":"The requested resource was not found.","pagination_token":null}`,
			"Data not found - The requested information is not available"},
		{"wrapped page error", `extract processor pagination page: API returned status 400: {"message":"Unknown input field(s): paginationToken"}`,
			"Bad request - The API request was invalid. Please check your configuration"},
		{"plain text body", "API returned status 500: upstream exploded",
			"Server error - The API provider is experiencing issues. Please try again later"},
		{"html body", "API returned status 502: <html><body>Bad Gateway</body></html>",
			"Service unavailable - The API provider is temporarily unavailable. Please try again later"},
		{"no body", "API returned status 400",
			"Bad request - The API request was invalid. Please check your configuration"},
		{"short apify reply", "apify chunk returned status 500: upstream exploded",
			"Server error - The API provider is experiencing issues. Please try again later"},
		{"platform key out of credits", `API returned status 402: {"error":"Insufficient credits","balance":3}`,
			"Service temporarily unavailable - Please try again later or contact support"},
		{"short chunked HTTP reply", `chunk 2: API returned status 400: {"message":"sheet is protected by jane@acme.com"}`,
			"Bad request - The API request was invalid. Please check your configuration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ConvertErrorToUserFriendly(tt.raw))
		})
	}
}

func TestConvertErrorToUserFriendly_FormulaErrorBeforeAuth(t *testing.T) {
	formulaErr := "formula evaluation failed: parse error: expected next token to be COMMA, got IDENT instead; unexpected trailing token OR"
	if got := ConvertErrorToUserFriendly(formulaErr); got != "Formula error - Unable to evaluate the formula. Please check your formula syntax" {
		t.Fatalf("formula error = %q", got)
	}
	if got := ConvertErrorToUserFriendly("authentication failed: invalid API key"); got != "Authentication error - Please verify your credentials in Settings" {
		t.Fatalf("auth error = %q", got)
	}
}

// A 401 or 403 reply can quote the key that was sent, which may be the platform's key.
func TestConvertErrorToUserFriendly_AuthReplyBodyIsNotShown(t *testing.T) {
	for _, status := range []string{"401", "403"} {
		got := ConvertErrorToUserFriendly(`API returned status ` + status + `: {"message":"Invalid API key sk-abc"}`)
		assert.NotContains(t, got, "sk-abc")

		got = ConvertErrorToUserFriendly("API returned status " + status + ": API returned not found response: private auth diagnostic")
		assert.NotContains(t, got, "private auth diagnostic")
	}
}

func TestConvertErrorToUserFriendly_RedactsProviderCredentials(t *testing.T) {
	fixtureURL := url.URL{Scheme: "https", Host: "example.test", Path: "/path", User: url.UserPassword("test-user", "SENSITIVE")}
	for _, prefix := range []string{"API returned status 400:", "API returned status 401:", "API returned status 403:", "API returned status 500:", "API returned not found response:"} {
		for _, fixture := range []string{
			`{"message":"Invalid Bearer SENSITIVE"}`,
			`{"message":"Invalid Basic SENSITIVE=="}`,
			"Invalid sk-SENSITIVE",
			"Invalid token=Bearer SENSITIVE",
			"Invalid Bear\u200ber SENSITIVE",
			"Invalid xoxb-SENSITIVE",
			"Invalid " + fixtureURL.String(),
			"Invalid https://example.test/?api_key=SENSITIVE",
			"Invalid https://example.test/?apikey=SENSITIVE",
			`Invalid {"access_token":"SENSITIVE","refresh_token":"SENSITIVE"}`,
			`Invalid {"client_secret":"abc\"SENSITIVE","secret":"SENSITIVE"}`,
			`Invalid password='SENSITIVE' token=SENSITIVE key=SENSITIVE`,
			`{"message":"Invalid {\"token\":{\"value\":\"SENSITIVE\"}}"}`,
		} {
			got := ConvertErrorToUserFriendly(prefix + " " + fixture)
			assert.NotContains(t, got, "SENSITIVE")
			assert.NotContains(t, got, "Invalid")
		}
	}
}

func TestQA21RichAPIProfileCredentialsShowSpecificRemedy(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"richapi_action_forbidden: provider denied access", "RichAPI denied this action for your connected key. Check your plan and permissions in RichAPI."},
		{"richapi_invalid_key: provider rejected authentication", "RichAPI rejected your key. Update or reconnect it in Integrations."},
	} {
		if got := ConvertErrorToUserFriendly(tc.input); got != tc.want {
			t.Errorf("ConvertErrorToUserFriendly(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestConvertFormulaError_NamesNonNumberColumn(t *testing.T) {
	got := convertFormulaError("formula evaluation failed: column 'TextNum' is not a number (got \"abc\"); operator + requires a number")
	if !strings.Contains(got, "'TextNum' is not a number") || strings.Contains(got, "syntax") {
		t.Fatalf("got %q", got)
	}
}

func TestConvertErrorToUserFriendly_RequestBuildFailuresNameTheFix(t *testing.T) {
	assert.Contains(t, ConvertErrorToUserFriendly(`failed to build HTTP request: header "Authorization" value contains forbidden control characters`), "Re-enter it in Integrations")
	assert.Contains(t, ConvertErrorToUserFriendly("failed to build HTTP request: invalid URL: parse"), "Check the values mapped")
	assert.Contains(t, ConvertErrorToUserFriendly("failed to read response: unexpected EOF"), "could not be read")
}

func TestProviderFailureReachesUser(t *testing.T) {
	msg, detail, failed := ProviderFailureMessage("Slack", map[string]any{"ok": false, "error": "channel_not_found"})
	assert.True(t, failed)
	assert.Empty(t, detail)
	assert.Equal(t, "Slack error: channel_not_found", ConvertErrorToUserFriendly(msg))

	msg, detail, _ = ProviderFailureMessage("Slack", map[string]any{"ok": false, "k": "secret"})
	assert.NotContains(t, ConvertErrorToUserFriendly(msg), "secret")
	assert.Contains(t, detail, "secret")

	_, _, failed = ProviderFailureMessage("Slack", map[string]any{"ok": true})
	assert.False(t, failed)
	_, _, failed = ProviderFailureMessage("Slack", map[string]any{"error": "x"})
	assert.False(t, failed)
}
