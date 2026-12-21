package errors

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Helper functions to ensure all required parameters are passed for error messages
// These make it impossible to forget parameters

// Workspace Errors

func SelfDemotion() *DomainError {
	return New("self_demotion")
}

func DuplicateTable(tableName string) *DomainError {
	return New("duplicate_table", tableName)
}

func DuplicateWorkbook(name string) *DomainError {
	return New("duplicate_workbook", name)
}

func WorkbookLimitReached(limit int, plan string) *DomainError {
	return New("workbook_limit_reached", limit, plan)
}

func RowLimitExceeded(attempted, limit int, currentPlan, nextPlan string, nextLimit int) *DomainError {
	return New("row_limit_exceeded", attempted, limit, currentPlan, limit, nextPlan, nextLimit)
}

func TrialExpired() *DomainError {
	return New("trial_expired")
}

func MemberRemoved(removedDate time.Time, ownerName, ownerEmail string) *DomainError {
	return New("member_removed", removedDate.Format("January 2, 2006"), ownerName, ownerEmail)
}

func WorkspaceDeleted() *DomainError {
	return New("workspace_deleted")
}

func InsufficientPermissions(requiredRole, currentRole string) *DomainError {
	return New("insufficient_permissions", requiredRole, currentRole)
}

func InvalidTableID(tableID string) *DomainError {
	return New("invalid_table_id", tableID)
}

func UnauthorizedTableAccess() *DomainError {
	return New("unauthorized_table_access")
}

func SubscriptionCancelled(cancelledDate time.Time, workspaceOwner, workspaceAdmin string) *DomainError {
	return New("subscription_cancelled", cancelledDate.Format("January 2, 2006"), workspaceOwner, workspaceAdmin)
}

// Invitation Errors

// InviteExpired is 410 INVITE_EXPIRED. The inviter's email is never shown to the invitee.
func InviteExpired(validityDays int, inviterName string) *DomainError {
	if inviterName == "" {
		inviterName = "the person who invited you"
	}
	return New("invite_expired", validityDays, inviterName)
}

// CannotInviteSelf is 400 SELF_INVITE_BLOCKED for an admin inviting their own email.
func CannotInviteSelf() *DomainError {
	return NewDomainError(CodeSelfInviteBlocked, "You cannot invite yourself. Invite a teammate's email instead.", http.StatusBadRequest, nil)
}

// AlreadyMember is 409 ALREADY_MEMBER for inviting someone who is in the workspace.
func AlreadyMember() *DomainError {
	return NewDomainError(CodeAlreadyMember, "This person is already a member of the workspace.", http.StatusConflict, nil)
}

func InviteAlreadyAccepted(workspaceName string) *DomainError {
	return New("invite_already_accepted", workspaceName)
}

func InviteInvalid() *DomainError {
	return New("invite_invalid")
}

func MemberLimitReached(workspaceName string, limit int, plan string) *DomainError {
	return New("member_limit_reached", workspaceName, limit, plan)
}

// SeatLimitReached is MEMBER_LIMIT_REACHED for the person who joins as well as the one who invites.
func SeatLimitReached(used, limit int) *DomainError {
	return NewDomainError(CodeMemberLimitReached, fmt.Sprintf("This workspace has reached its member limit (%d/%d). Upgrade its plan or remove a member to add someone.", used, limit), http.StatusForbidden, nil)
}

func InviteRevoked(adminName string, revokedDate time.Time) *DomainError {
	return New("invite_revoked", adminName, revokedDate.Format("January 2, 2006"))
}

func EmailMismatch(invitedEmail, currentEmail string) *DomainError {
	return New("email_mismatch", invitedEmail, currentEmail)
}

func SelfInviteBlocked() *DomainError {
	return New("self_invite_blocked")
}

func PersonalEmailBlocked() *DomainError {
	return New("personal_email_blocked")
}

// Sign-up Errors

func EmailNotVerified() *DomainError {
	return New("email_not_verified")
}

func DisposableEmail() *DomainError {
	return New("disposable_email")
}

// AccountInactive means that the account is suspended or deleted. A bad token is UNAUTHORIZED.
func AccountInactive() *DomainError {
	return New("account_inactive")
}

// EmailAlreadyRegistered means the address belongs to an account with another sign-in.
func EmailAlreadyRegistered() *DomainError {
	return New("email_already_registered")
}

// Column Errors

func ColumnHasDependencies(columnName string, enrichmentCount, formulaCount, actionCount int) *DomainError {
	return New("column_has_dependencies", columnName, enrichmentCount, formulaCount, actionCount)
}

// Webhook Errors

func WebhookEmptyPayload() *DomainError {
	return New("webhook_empty_payload")
}

func WebhookIncompleteMapping(fieldName string) *DomainError {
	return New("webhook_incomplete_mapping", fieldName)
}

func WebhookMissingSecret() *DomainError {
	return New("webhook_missing_secret")
}

func WebhookHMACFailed() *DomainError {
	return New("webhook_hmac_failed")
}

func WebhookInvalidEndpoint() *DomainError {
	return New("webhook_invalid_endpoint")
}

func WebhookNotFound() *DomainError {
	return New("webhook_not_found")
}

func WebhookInactive() *DomainError {
	return New("webhook_inactive")
}

func WebhookRateLimited() *DomainError {
	return New("webhook_rate_limited")
}

func WebhookAuthFailed() *DomainError {
	return New("webhook_auth_failed")
}

func WebhookInvalidJSON() *DomainError {
	return New("webhook_invalid_json")
}

func WebhookPayloadTooLarge(maxBytes int) *DomainError {
	return New("webhook_payload_too_large", maxBytes)
}

func WebhookSchemaFailed(details string) *DomainError {
	return New("webhook_schema_failed", details)
}

func WebhookQueueFailed() *DomainError {
	return New("webhook_queue_failed")
}

// Scheduling Errors

func ScheduleMissingStartDate() *DomainError {
	return New("schedule_missing_start_date")
}

func ScheduleInvalidDateTime(timezone string, currentTime time.Time) *DomainError {
	return New("schedule_invalid_datetime", timezone, currentTime.Format("January 2, 2006 3:04 PM MST"))
}

// Integration Errors

func MissingAPIToken(integrationName string) *DomainError {
	return New("missing_api_token", integrationName)
}

func MissingIntegrationAccount(columnName string) *DomainError {
	return NewWithDetails("missing_integration_account", map[string]interface{}{
		"columnName": columnName,
	}, columnName)
}

// Row Errors

func RowInputEmpty(rowNum int, columnName string) *DomainError {
	return New("row_input_empty", rowNum, columnName)
}

func RowInvalidFormat(rowNum int, value, expectedFormat, example string) *DomainError {
	return New("row_invalid_format", rowNum, value, expectedFormat, example)
}

func RowConditionNotMet(rowNum int, condition, actualValue, requiredValue string) *DomainError {
	return New("row_condition_not_met", rowNum, condition, actualValue, requiredValue)
}

func RowDependencyMissing(rowNum int, dependencyColumn string) *DomainError {
	return New("row_dependency_missing", rowNum, dependencyColumn)
}

func RowRateLimit(rowNum int, service string, retrySeconds int) *DomainError {
	return New("row_rate_limit", rowNum, service, retrySeconds)
}

func RowInsufficientCredits(rowNum, required, available int) *DomainError {
	return New("row_insufficient_credits", rowNum, required, available)
}

func RowAuthFailed(rowNum int, service string) *DomainError {
	return New("row_auth_failed", rowNum, service)
}

// Formula Errors

func FormulaCalculationError(formulaName string, expected, actual interface{}, weightSum float64) *DomainError {
	return New("formula_calculation_error", formulaName, expected, actual, weightSum)
}

// CSV Errors

func CSVFirstRowMissing() *DomainError {
	return New("csv_first_row_missing")
}

func CSVRowLimitExceeded(rowCount, limit int, plan string) *DomainError {
	// Format numbers with commas
	rowCountStr := formatNumber(rowCount)
	limitStr := formatNumber(limit)
	return New("csv_row_limit_exceeded", plan, limitStr, rowCountStr)
}

// Generic Errors (these don't have placeholders but included for completeness)

func NotFound() *DomainError {
	return New("not_found")
}

func Unauthorized() *DomainError {
	return New("unauthorized")
}

func Forbidden() *DomainError {
	return New("forbidden")
}

func Conflict() *DomainError {
	return New("conflict")
}

func ValidationFailed() *DomainError {
	return New("validation_failed")
}

func InternalError() *DomainError {
	return New("internal_error")
}

func ServiceUnavailable() *DomainError {
	return New("service_unavailable")
}

func DatabaseError() *DomainError {
	return New("database_error")
}

// Utility functions

// formatNumber adds comma separators to numbers for better readability
func formatNumber(n int) string {
	str := strconv.Itoa(n)
	if len(str) <= 3 {
		return str
	}

	// Add commas
	var result string
	for i, digit := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			result += ","
		}
		result += string(digit)
	}
	return result
}

// Wrap is a convenience function to wrap existing errors with context
// It automatically transforms the error using the Transform function
func Wrap(err error, context string) *DomainError {
	if err == nil {
		return nil
	}

	transformed := Transform(err)

	// Add context to the message if provided
	if context != "" {
		transformed.Message = fmt.Sprintf("%s: %s", context, transformed.Message)
	}

	return transformed
}
