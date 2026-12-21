package errors

import "net/http"

// ErrorTemplate defines the structure for error message templates
type ErrorTemplate struct {
	Code       ErrorCode
	Message    string
	StatusCode int
}

// ErrorMessages maps error patterns to user-friendly messages
// This is the SINGLE source of truth for all error messages
var ErrorMessages = map[string]ErrorTemplate{
	// Workspace errors
	"self_demotion": {
		Code:       CodeSelfDemotionDenied,
		Message:    "You cannot change your own role because you are not the workspace owner or admin. Please ask admin to change your role.",
		StatusCode: http.StatusForbidden,
	},
	"duplicate_table": {
		Code:       CodeConflict,
		Message:    "A table named '%s' already exists in this workspace. Please choose a different name.",
		StatusCode: http.StatusConflict,
	},
	"duplicate_workbook": {
		Code:       CodeDuplicateWorkbook,
		Message:    "A workbook named '%s' already exists in this workspace. Please choose a different name.",
		StatusCode: http.StatusConflict,
	},
	"workbook_limit_reached": {
		Code:       CodeWorkbookLimitReached,
		Message:    "You've reached the maximum of %d workbooks on the %s plan. Upgrade your plan or delete an existing workbook to create a new one.",
		StatusCode: http.StatusForbidden,
	},
	"row_limit_exceeded": {
		Code:       CodeRowLimitExceeded,
		Message:    "Row limit exceeded: You're trying to add %d rows, but your plan allows a maximum of %d rows per table.\n\nCurrent plan: %s - (%d rows)\nTo add more rows, please:\n- Upgrade to %s (%d rows)\n- Or split your data across multiple tables",
		StatusCode: http.StatusForbidden,
	},
	"trial_expired": {
		Code:       CodeWorkspaceTrialExpired,
		Message:    "Your free trial has ended. Upgrade to a paid plan to continue accessing this workspace and its data.",
		StatusCode: http.StatusForbidden,
	},
	"member_removed": {
		Code:       CodeWorkspaceMemberRemoved,
		Message:    "You no longer have access to this workspace. You were removed by the workspace owner on %s. Contact %s : %s for access.",
		StatusCode: http.StatusForbidden,
	},
	"workspace_deleted": {
		Code:       CodeWorkspaceDeleted,
		Message:    "This workspace has been permanently deleted by its owner. All associated data is no longer available.",
		StatusCode: http.StatusNotFound,
	},
	"insufficient_permissions": {
		Code:       CodePermissionDenied,
		Message:    "Access denied: You don't have permission to edit this workspace. Required role: %s. Your role: %s.",
		StatusCode: http.StatusForbidden,
	},
	"invalid_table_id": {
		Code:       CodeInvalidTableID,
		Message:    "Table not found: The table ID '%s' is invalid or has been deleted.",
		StatusCode: http.StatusNotFound,
	},
	"unauthorized_table_access": {
		Code:       CodeForbidden,
		Message:    "Access denied: You don't have permission to view this table. It may belong to a different workspace or have been shared with restricted access.",
		StatusCode: http.StatusForbidden,
	},
	"subscription_cancelled": {
		Code:       CodeSubscriptionCancelled,
		Message:    "Subscription cancelled: This workspace's subscription ended on %s. Contact the %s or %s to reactivate.",
		StatusCode: http.StatusForbidden,
	},

	// Invitation errors
	"invite_expired": {
		Code:       CodeInviteExpired,
		Message:    "This invitation link has expired. Invitation links are valid for %d days. Please ask %s to send a new invitation.",
		StatusCode: http.StatusGone,
	},
	"invite_already_accepted": {
		Code:       CodeInviteAlreadyUsed,
		Message:    "You've already accepted this invitation and joined '%s'. Check your workspace list to access it.",
		StatusCode: http.StatusConflict,
	},
	"invite_invalid": {
		Code:       CodeInviteInvalid,
		Message:    "Invalid invitation link: This link is malformed or has been revoked. Please request a new invitation from the workspace owner.",
		StatusCode: http.StatusBadRequest,
	},
	"member_limit_reached": {
		Code:       CodeMemberLimitReached,
		Message:    "Cannot join workspace: '%s' has reached its member limit (%d members on %s plan). Ask the owner to upgrade or remove inactive members.",
		StatusCode: http.StatusForbidden,
	},
	"invite_revoked": {
		Code:       CodeInviteRevoked,
		Message:    "This invitation was revoked by %s on %s. Please request a new invitation if you still need access.",
		StatusCode: http.StatusGone,
	},
	"email_mismatch": {
		Code:       CodeEmailMismatch,
		Message:    "Email mismatch: This invitation was sent to %s, but you're signed in as %s. Sign in with the correct email or ask for a new invitation.",
		StatusCode: http.StatusForbidden,
	},
	"self_invite_blocked": {
		Code:       CodeSelfInviteBlocked,
		Message:    "You cannot accept your own invitation. Invitations must be sent to other users.",
		StatusCode: http.StatusBadRequest,
	},
	"email_not_verified": {
		Code:       CodeEmailNotVerified,
		Message:    "Verify your email address to continue.",
		StatusCode: http.StatusForbidden,
	},
	"disposable_email": {
		Code:       CodeDisposableEmail,
		Message:    "Temporary email addresses cannot be used. Sign up with your work or personal email.",
		StatusCode: http.StatusForbidden,
	},
	"email_already_registered": {
		Code:       CodeEmailAlreadyRegistered,
		Message:    "An account with this email already exists. Sign in the way you did before.",
		StatusCode: http.StatusConflict,
	},
	"account_inactive": {
		Code:       CodeAccountInactive,
		Message:    "This account is not active. Contact TexAu support.",
		StatusCode: http.StatusUnauthorized,
	},
	"personal_email_blocked": {
		Code:       CodePersonalEmailBlocked,
		Message:    "Sign-ups with personal email addresses (Gmail, Yahoo, Outlook, etc.) are not allowed. Please use a work email, or ask your team to send you a workspace invitation.",
		StatusCode: http.StatusForbidden,
	},

	// Column errors
	"column_has_dependencies": {
		Code:       CodeColumnHasDependencies,
		Message:    "Unable to delete column '%s' because:\n- It is being used as input in %d active enrichment(s)\n- It is referenced in %d formula(s)\n- It is mapped in %d action(s)\n\nPlease remove these dependencies before deleting this column.",
		StatusCode: http.StatusConflict,
	},

	// Webhook errors
	"webhook_empty_payload": {
		Code:       CodeEmptyPayload,
		Message:    "Webhook request body is empty. Please ensure your webhook sends a valid JSON payload.",
		StatusCode: http.StatusBadRequest,
	},
	"webhook_incomplete_mapping": {
		Code:       CodeIncompleteMapping,
		Message:    "Column mapping incomplete: Field '%s' must be mapped to a table column. Please select a column from the dropdown.",
		StatusCode: http.StatusBadRequest,
	},
	"webhook_missing_secret": {
		Code:       CodeMissingSecretToken,
		Message:    "HMAC authentication requires a secret token. Generate a new token in the webhook settings to secure your endpoint.",
		StatusCode: http.StatusBadRequest,
	},
	"webhook_hmac_failed": {
		Code:       CodeHMACTestFailed,
		Message:    "HMAC test failed: Please verify your secret token and ensure your payload format is correct.",
		StatusCode: http.StatusUnauthorized,
	},
	"webhook_invalid_endpoint": {
		Code:       CodeInvalidFormat,
		Message:    "Invalid webhook endpoint ID format.",
		StatusCode: http.StatusBadRequest,
	},
	"webhook_not_found": {
		Code:       CodeNotFound,
		Message:    "Webhook configuration not found.",
		StatusCode: http.StatusNotFound,
	},
	"webhook_inactive": {
		Code:       CodeForbidden,
		Message:    "Webhook is not active.",
		StatusCode: http.StatusForbidden,
	},
	"webhook_rate_limited": {
		Code:       CodeRateLimited,
		Message:    "Rate limit exceeded for this webhook endpoint.",
		StatusCode: http.StatusTooManyRequests,
	},
	"webhook_auth_failed": {
		Code:       CodeAuthenticationFailed,
		Message:    "Webhook authentication failed.",
		StatusCode: http.StatusUnauthorized,
	},
	"webhook_invalid_json": {
		Code:       CodeInvalidFormat,
		Message:    "Invalid JSON payload.",
		StatusCode: http.StatusBadRequest,
	},
	"webhook_payload_too_large": {
		Code:       CodeInvalidInput,
		Message:    "Webhook payload exceeds the maximum size of %d bytes.",
		StatusCode: http.StatusRequestEntityTooLarge,
	},
	"webhook_schema_failed": {
		Code:       CodeValidationFailed,
		Message:    "Validation failed: %s",
		StatusCode: http.StatusBadRequest,
	},
	"webhook_queue_failed": {
		Code:       CodeUnavailable,
		Message:    "Failed to queue webhook. Please retry.",
		StatusCode: http.StatusServiceUnavailable,
	},

	// Scheduling errors
	"schedule_missing_start_date": {
		Code:       CodeMissingField,
		Message:    "Start date is required. Please select when you want this schedule to begin.",
		StatusCode: http.StatusBadRequest,
	},
	"schedule_invalid_datetime": {
		Code:       CodeInvalidDateTime,
		Message:    "Start time cannot be in the past. Please select a future date and time. Current time in %s: %s",
		StatusCode: http.StatusBadRequest,
	},

	// AI Testing errors
	"ai_model_id_required": {
		Code:       CodeMissingModelID,
		Message:    "Model ID is required. Please select an AI model to test with.",
		StatusCode: http.StatusBadRequest,
	},

	// Integration errors
	"missing_api_token": {
		Code:       CodeMissingAPIToken,
		Message:    "API key is required to connect to the %s. Please enter your API key in the Integrations Tab under Settings to proceed.",
		StatusCode: http.StatusBadRequest,
	},
	"missing_integration_account": {
		Code:       CodeMissingIntegrationAccount,
		Message:    "Column '%s' requires an integration account for this package. Please connect an account in the workspace integrations before running.",
		StatusCode: http.StatusBadRequest,
	},

	// Row errors
	"row_input_empty": {
		Code:       CodeInputEmpty,
		Message:    "Skipped (Row %d): Input column '%s' is empty. Add data to this cell to run the enrichment.",
		StatusCode: http.StatusBadRequest,
	},
	"row_invalid_format": {
		Code:       CodeInputInvalidFormat,
		Message:    "Failed (Row %d): '%s' is not a valid %s. Expected format: %s",
		StatusCode: http.StatusBadRequest,
	},
	"row_condition_not_met": {
		Code:       CodeConditionNotMet,
		Message:    "Skipped (Row %d): Condition '%s' not met. Current value: '%s', Required: '%s'",
		StatusCode: http.StatusBadRequest,
	},
	"row_dependency_missing": {
		Code:       CodeDependencyMissing,
		Message:    "Cannot run (Row %d): Required column '%s' must be populated first.",
		StatusCode: http.StatusBadRequest,
	},
	"row_rate_limit": {
		Code:       CodeConditionNotMet,
		Message:    "Paused (Row %d): Rate limit reached for %s. Retrying in %d seconds...",
		StatusCode: http.StatusTooManyRequests,
	},
	"row_insufficient_credits": {
		Code:       CodeInsufficientCredits,
		Message:    "Row %d: Need %d credits, only %d available",
		StatusCode: http.StatusPaymentRequired,
	},
	"row_auth_failed": {
		Code:       CodeAuthenticationFailed,
		Message:    "Row %d: Authentication failed for %s. Reconnect in Settings > Integrations",
		StatusCode: http.StatusUnauthorized,
	},

	// Formula errors
	"formula_calculation_error": {
		Code:       CodeCalculationError,
		Message:    "Formula calculation error in '%s':\nExpected result: %v\nActual result: %v\n\nPlease verify:\n- All weights sum to 100%% (Current: %.2f%%)\n- Input columns contain numeric values\n- Formula syntax: WEIGHTED_SCORE(value1*weight1, value2*weight2, ...)\n\nNeed help? View formula examples in documentation.",
		StatusCode: http.StatusBadRequest,
	},

	// CSV errors
	"csv_first_row_missing": {
		Code:       CodeFirstRowMissing,
		Message:    "First data row missing: Your CSV appears to have headers only. Verify your file contains data rows, or adjust the 'Start importing from row' setting.",
		StatusCode: http.StatusBadRequest,
	},
	"csv_row_limit_exceeded": {
		Code:       CodeUploadLimitExceeded,
		Message:    "Row limit exceeded: %s plan allows %s rows per CSV upload. Your file contains %s rows. Please:\n- Split your file into smaller uploads\n- Or upgrade to Enterprise for unlimited rows",
		StatusCode: http.StatusForbidden,
	},

	// Generic errors
	"not_found": {
		Code:       CodeNotFound,
		Message:    "Resource not found",
		StatusCode: http.StatusNotFound,
	},
	"unauthorized": {
		Code:       CodeUnauthorized,
		Message:    "Unauthorized access",
		StatusCode: http.StatusUnauthorized,
	},
	"forbidden": {
		Code:       CodeForbidden,
		Message:    "Access denied",
		StatusCode: http.StatusForbidden,
	},
	"conflict": {
		Code:       CodeConflict,
		Message:    "Resource already exists",
		StatusCode: http.StatusConflict,
	},
	"validation_failed": {
		Code:       CodeValidationFailed,
		Message:    "Validation failed",
		StatusCode: http.StatusBadRequest,
	},
	"internal_error": {
		Code:       CodeInternalError,
		Message:    "Internal server error occurred",
		StatusCode: http.StatusInternalServerError,
	},
	"database_error": {
		Code:       CodeDatabaseError,
		Message:    "A database error occurred. Please try again.",
		StatusCode: http.StatusInternalServerError,
	},
	"request_timeout": {
		Code:       CodeRequestTimeout,
		Message:    "The request timed out. Please try again.",
		StatusCode: http.StatusRequestTimeout,
	},
	"service_unavailable": {
		Code:       CodeUnavailable,
		Message:    "Service temporarily unavailable due to high load. Please retry shortly.",
		StatusCode: http.StatusServiceUnavailable,
	},
}
