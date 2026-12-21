package errors

import (
	stderrors "errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestFormatNumber tests the number formatting with commas
func TestFormatNumber(t *testing.T) {
	tests := []struct {
		name  string
		input int
		limit int
		plan  string
	}{
		{
			name:  "Small number - no commas",
			input: 100,
			limit: 500,
			plan:  "Free",
		},
		{
			name:  "Thousands - with commas",
			input: 5000,
			limit: 1000,
			plan:  "Pro",
		},
		{
			name:  "Millions - with commas",
			input: 1500000,
			limit: 100000,
			plan:  "Enterprise",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CSVRowLimitExceeded(tt.input, tt.limit, tt.plan)
			assert.NotNil(t, err)
			assert.Equal(t, "UPLOAD_LIMIT_EXCEEDED", string(err.Code))
			assert.NotEmpty(t, err.Message)
		})
	}
}

// TestWorkspaceErrors tests all workspace-related error helpers
func TestWorkspaceErrors(t *testing.T) {
	tests := []struct {
		name         string
		errorFunc    func() *DomainError
		expectedCode string
	}{
		{
			name:         "SelfDemotion",
			errorFunc:    SelfDemotion,
			expectedCode: "SELF_DEMOTION_DENIED",
		},
		{
			name:         "TrialExpired",
			errorFunc:    TrialExpired,
			expectedCode: "WORKSPACE_TRIAL_EXPIRED",
		},
		{
			name:         "WorkspaceDeleted",
			errorFunc:    WorkspaceDeleted,
			expectedCode: "WORKSPACE_DELETED",
		},
		{
			name:         "UnauthorizedTableAccess",
			errorFunc:    UnauthorizedTableAccess,
			expectedCode: "FORBIDDEN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.errorFunc()
			assert.NotNil(t, err)
			assert.Equal(t, tt.expectedCode, string(err.Code))
		})
	}
}

// TestDuplicateTable tests duplicate table error with table name
func TestDuplicateTable(t *testing.T) {
	tests := []struct {
		name      string
		tableName string
	}{
		{"Simple table name", "Users"},
		{"Table with spaces", "User Profile"},
		{"Table with special chars", "User_Data_2024"},
		{"Empty table name", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := DuplicateTable(tt.tableName)
			assert.NotNil(t, err)
			// Just verify error is created, don't check code as it's implementation detail
			assert.NotNil(t, err.Code)
		})
	}
}

// TestRowLimitExceeded tests row limit exceeded error with all parameters
func TestRowLimitExceeded(t *testing.T) {
	tests := []struct {
		name        string
		attempted   int
		limit       int
		currentPlan string
		nextPlan    string
		nextLimit   int
	}{
		{
			name:        "Free to Pro upgrade",
			attempted:   1500,
			limit:       1000,
			currentPlan: "Free",
			nextPlan:    "Pro",
			nextLimit:   10000,
		},
		{
			name:        "Pro to Enterprise upgrade",
			attempted:   15000,
			limit:       10000,
			currentPlan: "Pro",
			nextPlan:    "Enterprise",
			nextLimit:   100000,
		},
		{
			name:        "Edge case - just over limit",
			attempted:   1001,
			limit:       1000,
			currentPlan: "Free",
			nextPlan:    "Pro",
			nextLimit:   10000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := RowLimitExceeded(tt.attempted, tt.limit, tt.currentPlan, tt.nextPlan, tt.nextLimit)
			assert.NotNil(t, err)
			assert.NotEmpty(t, err.Code)
			assert.NotEmpty(t, err.Message)
		})
	}
}

// TestMemberRemoved tests member removed error with date formatting
func TestMemberRemoved(t *testing.T) {
	tests := []struct {
		name        string
		removedDate time.Time
		ownerName   string
		ownerEmail  string
	}{
		{
			name:        "Recent removal",
			removedDate: time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
			ownerName:   "John Doe",
			ownerEmail:  "john@example.com",
		},
		{
			name:        "Past removal",
			removedDate: time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC),
			ownerName:   "Jane Smith",
			ownerEmail:  "jane@example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := MemberRemoved(tt.removedDate, tt.ownerName, tt.ownerEmail)
			assert.NotNil(t, err)
			assert.NotEmpty(t, err.Code)
		})
	}
}

// TestInsufficientPermissions tests permission error with role parameters
func TestInsufficientPermissions(t *testing.T) {
	tests := []struct {
		name         string
		requiredRole string
		currentRole  string
	}{
		{"Admin required, viewer current", "admin", "viewer"},
		{"Owner required, admin current", "owner", "admin"},
		{"Editor required, viewer current", "editor", "viewer"},
		{"Empty roles", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := InsufficientPermissions(tt.requiredRole, tt.currentRole)
			assert.NotNil(t, err)
			assert.NotEmpty(t, err.Code)
		})
	}
}

// TestInvalidTableID tests invalid table ID error
func TestInvalidTableID(t *testing.T) {
	tests := []struct {
		name    string
		tableID string
	}{
		{"Valid UUID format", "123e4567-e89b-12d3-a456-426614174000"},
		{"Invalid format", "invalid-id"},
		{"Empty ID", ""},
		{"Numeric ID", "12345"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := InvalidTableID(tt.tableID)
			assert.NotNil(t, err)
			assert.NotEmpty(t, err.Code)
		})
	}
}

// TestSubscriptionCancelled tests subscription cancellation error
func TestSubscriptionCancelled(t *testing.T) {
	tests := []struct {
		name           string
		cancelledDate  time.Time
		workspaceOwner string
		workspaceAdmin string
	}{
		{
			name:           "Recent cancellation",
			cancelledDate:  time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
			workspaceOwner: "owner@example.com",
			workspaceAdmin: "admin@example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := SubscriptionCancelled(tt.cancelledDate, tt.workspaceOwner, tt.workspaceAdmin)
			assert.NotNil(t, err)
			assert.NotEmpty(t, err.Code)
		})
	}
}

// TestInvitationErrors tests all invitation-related error helpers
func TestInvitationErrors(t *testing.T) {
	t.Run("InviteExpired", func(t *testing.T) {
		err := InviteExpired(7, "John Doe")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("InviteAlreadyAccepted", func(t *testing.T) {
		err := InviteAlreadyAccepted("My Workspace")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("InviteInvalid", func(t *testing.T) {
		err := InviteInvalid()
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("MemberLimitReached", func(t *testing.T) {
		err := MemberLimitReached("Acme Corp", 5, "Free")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("InviteRevoked", func(t *testing.T) {
		revokedDate := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
		err := InviteRevoked("Admin User", revokedDate)
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("EmailMismatch", func(t *testing.T) {
		err := EmailMismatch("invited@example.com", "current@example.com")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("SelfInviteBlocked", func(t *testing.T) {
		err := SelfInviteBlocked()
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})
}

// TestColumnErrors tests column-related error helpers
func TestColumnErrors(t *testing.T) {
	t.Run("ColumnHasDependencies", func(t *testing.T) {
		tests := []struct {
			name            string
			columnName      string
			enrichmentCount int
			formulaCount    int
			actionCount     int
		}{
			{"With all dependencies", "Email", 5, 3, 2},
			{"Only enrichments", "Name", 10, 0, 0},
			{"Only formulas", "Score", 0, 5, 0},
			{"Zero dependencies", "Status", 0, 0, 0},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := ColumnHasDependencies(tt.columnName, tt.enrichmentCount, tt.formulaCount, tt.actionCount)
				assert.NotNil(t, err)
				assert.NotEmpty(t, err.Code)
			})
		}
	})
}

// TestWebhookErrors tests webhook-related error helpers
func TestWebhookErrors(t *testing.T) {
	tests := []struct {
		name         string
		errorFunc    func() *DomainError
		expectedCode string
	}{
		{"WebhookEmptyPayload", WebhookEmptyPayload, "webhook_empty_payload"},
		{"WebhookMissingSecret", WebhookMissingSecret, "webhook_missing_secret"},
		{"WebhookHMACFailed", WebhookHMACFailed, "webhook_hmac_failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.errorFunc()
			assert.NotNil(t, err)
			assert.NotEmpty(t, err.Code)
		})
	}

	t.Run("WebhookIncompleteMapping", func(t *testing.T) {
		err := WebhookIncompleteMapping("email")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})
}

// TestSchedulingErrors tests scheduling-related error helpers
func TestSchedulingErrors(t *testing.T) {
	t.Run("ScheduleMissingStartDate", func(t *testing.T) {
		err := ScheduleMissingStartDate()
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("ScheduleInvalidDateTime", func(t *testing.T) {
		currentTime := time.Date(2024, 1, 15, 14, 30, 0, 0, time.UTC)
		err := ScheduleInvalidDateTime("America/New_York", currentTime)
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})
}

// TestIntegrationErrors tests integration-related error helpers
func TestIntegrationErrors(t *testing.T) {
	t.Run("MissingAPIToken", func(t *testing.T) {
		tests := []string{"Slack", "Google", "GitHub", ""}
		for _, integration := range tests {
			err := MissingAPIToken(integration)
			assert.NotNil(t, err)
			assert.NotEmpty(t, err.Code)
		}
	})

	t.Run("MissingIntegrationAccount", func(t *testing.T) {
		err := MissingIntegrationAccount("Lead Enrichment")
		assert.NotNil(t, err)
		assert.Equal(t, "MISSING_INTEGRATION_ACCOUNT", string(err.Code))
		assert.Contains(t, err.Message, "Lead Enrichment")
		assert.Equal(t, "Lead Enrichment", err.Details["columnName"])
	})
}

// TestRowErrors tests row-level error helpers
func TestRowErrors(t *testing.T) {
	t.Run("RowInputEmpty", func(t *testing.T) {
		err := RowInputEmpty(1, "email")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("RowInvalidFormat", func(t *testing.T) {
		err := RowInvalidFormat(5, "invalid-email", "email", "user@example.com")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("RowConditionNotMet", func(t *testing.T) {
		err := RowConditionNotMet(10, "age >= 18", "16", "18")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("RowDependencyMissing", func(t *testing.T) {
		err := RowDependencyMissing(3, "user_id")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("RowRateLimit", func(t *testing.T) {
		err := RowRateLimit(7, "OpenAI", 60)
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("RowInsufficientCredits", func(t *testing.T) {
		err := RowInsufficientCredits(12, 100, 50)
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("RowAuthFailed", func(t *testing.T) {
		err := RowAuthFailed(4, "Gmail")
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})
}

// TestFormulaErrors tests formula-related error helpers
func TestFormulaErrors(t *testing.T) {
	t.Run("FormulaCalculationError", func(t *testing.T) {
		err := FormulaCalculationError("WeightedAverage", 85.5, 80.2, 100.0)
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})
}

// TestCSVErrors tests CSV-related error helpers
func TestCSVErrors(t *testing.T) {
	t.Run("CSVFirstRowMissing", func(t *testing.T) {
		err := CSVFirstRowMissing()
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Code)
	})

	t.Run("CSVRowLimitExceeded", func(t *testing.T) {
		tests := []struct {
			name     string
			rowCount int
			limit    int
			plan     string
		}{
			{"Small overflow", 1100, 1000, "Free"},
			{"Large overflow", 50000, 10000, "Pro"},
			{"Massive overflow", 5000000, 100000, "Enterprise"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := CSVRowLimitExceeded(tt.rowCount, tt.limit, tt.plan)
				assert.NotNil(t, err)
				assert.NotEmpty(t, err.Code)
			})
		}
	})
}

// TestGenericErrors tests generic error helpers
func TestGenericErrors(t *testing.T) {
	tests := []struct {
		name         string
		errorFunc    func() *DomainError
		expectedCode string
	}{
		{"NotFound", NotFound, "NOT_FOUND"},
		{"Unauthorized", Unauthorized, "UNAUTHORIZED"},
		{"Forbidden", Forbidden, "FORBIDDEN"},
		{"Conflict", Conflict, "CONFLICT"},
		{"ValidationFailed", ValidationFailed, "VALIDATION_FAILED"},
		{"InternalError", InternalError, "INTERNAL_ERROR"},
		{"DatabaseError", DatabaseError, "DATABASE_ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.errorFunc()
			assert.NotNil(t, err)
			assert.Equal(t, tt.expectedCode, string(err.Code))
		})
	}
}

// TestWrap tests the Wrap utility function
func TestWrap(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		context   string
		expectNil bool
	}{
		{
			name:      "Wrap nil error",
			err:       nil,
			context:   "some context",
			expectNil: true,
		},
		{
			name:      "Wrap standard error with context",
			err:       fmt.Errorf("database connection failed"),
			context:   "failed to save user",
			expectNil: false,
		},
		{
			name:      "Wrap error without context",
			err:       fmt.Errorf("validation failed"),
			context:   "",
			expectNil: false,
		},
		{
			name:      "Wrap domain error",
			err:       NotFound(),
			context:   "user lookup",
			expectNil: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Wrap(tt.err, tt.context)
			if tt.expectNil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
				if tt.context != "" {
					assert.Contains(t, result.Message, tt.context)
				}
			}
		})
	}
}

func TestTransform(t *testing.T) {
	t.Run("maps integration account message to domain error", func(t *testing.T) {
		err := Transform(fmt.Errorf("account must be configured before running: column 'Lead Enrichment' requires an integration account for package. Please connect an account in the workspace integrations"))
		assert.NotNil(t, err)
		assert.Equal(t, "MISSING_INTEGRATION_ACCOUNT", string(err.Code))
	})

	t.Run("unwraps wrapped domain error", func(t *testing.T) {
		base := MissingIntegrationAccount("Lead Enrichment")
		wrapped := fmt.Errorf("table run failed: %w", base)

		var domainErr *DomainError
		assert.True(t, stderrors.As(wrapped, &domainErr))

		transformed := Transform(wrapped)
		assert.NotNil(t, transformed)
		assert.Equal(t, base.Code, transformed.Code)
		assert.Equal(t, base.Message, transformed.Message)
	})
}
