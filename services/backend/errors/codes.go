package errors

// ErrorCode represents standardized error codes for the API
type ErrorCode string

// Authentication & Authorization Error Codes
const (
	CodeUnauthorized           ErrorCode = "UNAUTHORIZED"
	CodeInvalidCredentials     ErrorCode = "INVALID_CREDENTIALS"
	CodeEmailTaken             ErrorCode = "EMAIL_TAKEN"
	CodeSignupClosed           ErrorCode = "SIGNUP_CLOSED"
	CodeForbidden              ErrorCode = "FORBIDDEN"
	CodePermissionDenied       ErrorCode = "PERMISSION_DENIED"
	CodeSelfDemotionDenied     ErrorCode = "SELF_DEMOTION_DENIED"
	CodeEmailMismatch          ErrorCode = "EMAIL_MISMATCH"
	CodeSelfInviteBlocked      ErrorCode = "SELF_INVITE_BLOCKED"
	CodePersonalEmailBlocked   ErrorCode = "PERSONAL_EMAIL_BLOCKED"
	CodeEmailNotVerified       ErrorCode = "EMAIL_NOT_VERIFIED"
	CodeDisposableEmail        ErrorCode = "DISPOSABLE_EMAIL"
	CodeEmailAlreadyRegistered ErrorCode = "EMAIL_ALREADY_REGISTERED"
	CodeAccountInactive        ErrorCode = "ACCOUNT_INACTIVE"
)

// Resource Error Codes
const (
	CodeNotFound             ErrorCode = "NOT_FOUND"
	CodeConflict             ErrorCode = "CONFLICT"
	CodeAlreadyExists        ErrorCode = "ALREADY_EXISTS"
	CodeInvalidTableID       ErrorCode = "INVALID_TABLE_ID"
	CodeDuplicateWorkbook    ErrorCode = "DUPLICATE_WORKBOOK"
	CodeWorkbookLimitReached ErrorCode = "WORKBOOK_LIMIT_REACHED"
)

// Validation Error Codes
const (
	CodeValidationFailed ErrorCode = "VALIDATION_FAILED"
	CodeInvalidInput     ErrorCode = "INVALID_INPUT"
	CodeInvalidAPIKey    ErrorCode = "invalid_api_key"
	CodeMissingField     ErrorCode = "MISSING_FIELD"
	CodeInvalidFormat    ErrorCode = "INVALID_FORMAT"
	CodeInvalidDateTime  ErrorCode = "INVALID_DATETIME"
	CodeEmptyPayload     ErrorCode = "EMPTY_PAYLOAD"
	CodeMissingModelID   ErrorCode = "MISSING_MODEL_ID"
)

// Business Logic Error Codes
const (
	CodeQuotaExceeded                   ErrorCode = "QUOTA_EXCEEDED"
	CodeLimitRows                       ErrorCode = "limit_rows"
	CodeLimitColumns                    ErrorCode = "limit_columns"
	CodeLimitWorkbooks                  ErrorCode = "limit_workbooks"
	CodeLimitScheduleRuns               ErrorCode = "limit_schedule_runs"
	CodeLimitWebhooks                   ErrorCode = "limit_webhooks"
	CodeLimitWebhookEvents              ErrorCode = "limit_webhook_events"
	CodeLimitStorageBytes               ErrorCode = "limit_storage_bytes"
	CodeLimitIntegrations               ErrorCode = "limit_integrations"
	CodeLimitCellRuns                   ErrorCode = "limit_cell_runs"
	CodeFeatureNotAvailable             ErrorCode = "FEATURE_NOT_AVAILABLE"
	CodeDependencyExists                ErrorCode = "DEPENDENCY_EXISTS"
	CodeColumnHasDependencies           ErrorCode = "COLUMN_HAS_DEPENDENCIES"
	CodeDAGCycleDetected                ErrorCode = "dag_cycle_detected"
	CodeConditionNotMet                 ErrorCode = "CONDITION_NOT_MET"
	CodeRowLimitExceeded                ErrorCode = "ROW_LIMIT_EXCEEDED"
	CodeMemberLimitReached              ErrorCode = "MEMBER_LIMIT_REACHED"
	CodeInsufficientCredits             ErrorCode = "INSUFFICIENT_CREDITS"
	CodeCreditsConcurrentlyConsumed     ErrorCode = "CREDITS_CONCURRENTLY_CONSUMED"
	CodeAgentDailyCreditCeilingExceeded ErrorCode = "AGENT_DAILY_CREDIT_CEILING_EXCEEDED"
	CodeAuthenticationFailed            ErrorCode = "AUTHENTICATION_FAILED"
	CodeCalculationError                ErrorCode = "CALCULATION_ERROR"
	CodeIncompleteMapping               ErrorCode = "INCOMPLETE_MAPPING"
	CodeMissingSecretToken              ErrorCode = "MISSING_SECRET_TOKEN"
	CodeHMACTestFailed                  ErrorCode = "HMAC_TEST_FAILED"
)

// Workspace Error Codes
const (
	CodeWorkspaceTrialExpired  ErrorCode = "WORKSPACE_TRIAL_EXPIRED"
	CodeWorkspaceMemberRemoved ErrorCode = "WORKSPACE_MEMBER_REMOVED"
	CodeWorkspaceDeleted       ErrorCode = "WORKSPACE_DELETED"
	CodeWorkspaceSuspended     ErrorCode = "WORKSPACE_SUSPENDED"
	CodeWorkspaceNotFound      ErrorCode = "WORKSPACE_NOT_FOUND"
	CodeWorkspaceNameConflict  ErrorCode = "WORKSPACE_NAME_CONFLICT"
	CodeSubscriptionCancelled  ErrorCode = "SUBSCRIPTION_CANCELLED"
)

// Invitation Error Codes
const (
	CodeInviteExpired     ErrorCode = "INVITE_EXPIRED"
	CodeInviteAlreadyUsed ErrorCode = "INVITE_ALREADY_USED"
	CodeAlreadyMember     ErrorCode = "ALREADY_MEMBER"
	CodeInviteRevoked     ErrorCode = "INVITE_REVOKED"
	CodeInviteInvalid     ErrorCode = "INVITE_INVALID"
)

// Integration Error Codes
const (
	CodeMissingAPIToken           ErrorCode = "MISSING_API_TOKEN"
	CodeMissingIntegrationAccount ErrorCode = "MISSING_INTEGRATION_ACCOUNT"
	CodeRichAPINotConnected       ErrorCode = "RICHAPI_NOT_CONNECTED"
	CodeAIKeyNotConnected         ErrorCode = "AI_KEY_NOT_CONNECTED"
)

// Row Error Codes
const (
	CodeInputEmpty         ErrorCode = "INPUT_EMPTY"
	CodeInputInvalidFormat ErrorCode = "INPUT_INVALID_FORMAT"
	CodeDependencyMissing  ErrorCode = "DEPENDENCY_MISSING"
)

// Internal Error Codes
const (
	CodeInternalError  ErrorCode = "INTERNAL_ERROR"
	CodeDatabaseError  ErrorCode = "DATABASE_ERROR"
	CodeServerError    ErrorCode = "SERVER_ERROR"
	CodeRequestTimeout ErrorCode = "REQUEST_TIMEOUT"
	CodeRateLimited    ErrorCode = "RATE_LIMITED"
	CodeUnavailable    ErrorCode = "SERVICE_UNAVAILABLE"
)

// Upload/Import Error Codes
const (
	CodeFirstRowMissing     ErrorCode = "FIRST_ROW_MISSING"
	CodeUploadLimitExceeded ErrorCode = "UPLOAD_LIMIT_EXCEEDED"
)
