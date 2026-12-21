package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEventPayload_GetRowIDs(t *testing.T) {
	tests := []struct {
		name     string
		payload  *EventPayload
		expected []string
	}{
		{
			name: "multiple row IDs",
			payload: &EventPayload{
				RowIDs: []string{"row-1", "row-2", "row-3"},
			},
			expected: []string{"row-1", "row-2", "row-3"},
		},
		{
			name: "single row ID",
			payload: &EventPayload{
				RowIDs: []string{"row-1"},
			},
			expected: []string{"row-1"},
		},
		{
			name: "empty row IDs",
			payload: &EventPayload{
				RowIDs: []string{},
			},
			expected: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.payload.GetRowIDs()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEventPayload_IsTemplateLevelExecution(t *testing.T) {
	tests := []struct {
		name     string
		payload  *EventPayload
		expected bool
	}{
		{
			name: "nil column ID",
			payload: &EventPayload{
				ColumnID: nil,
			},
			expected: true,
		},
		{
			name: "empty column ID",
			payload: &EventPayload{
				ColumnID: stringPtr(""),
			},
			expected: true,
		},
		{
			name: "non-empty column ID",
			payload: &EventPayload{
				ColumnID: stringPtr("col-123"),
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.payload.IsTemplateLevelExecution()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEventPayload_IsColumnLevelExecution(t *testing.T) {
	tests := []struct {
		name     string
		payload  *EventPayload
		expected bool
	}{
		{
			name: "nil column ID",
			payload: &EventPayload{
				ColumnID: nil,
			},
			expected: false,
		},
		{
			name: "empty column ID",
			payload: &EventPayload{
				ColumnID: stringPtr(""),
			},
			expected: false,
		},
		{
			name: "non-empty column ID",
			payload: &EventPayload{
				ColumnID: stringPtr("col-123"),
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.payload.IsColumnLevelExecution()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEventPayload_IsScheduledExecution(t *testing.T) {
	tests := []struct {
		name     string
		payload  *EventPayload
		expected bool
	}{
		{
			name: "empty row IDs",
			payload: &EventPayload{
				RowIDs: []string{},
			},
			expected: true,
		},
		{
			name: "nil row IDs",
			payload: &EventPayload{
				RowIDs: nil,
			},
			expected: true,
		},
		{
			name: "non-empty row IDs",
			payload: &EventPayload{
				RowIDs: []string{"row-1", "row-2"},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.payload.IsScheduledExecution()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEventPayload_IsWorkflowEvent(t *testing.T) {
	tests := []struct {
		name     string
		payload  *EventPayload
		expected bool
	}{
		{
			name: "empty event type defaults to workflow",
			payload: &EventPayload{
				EventType: "",
			},
			expected: true,
		},
		{
			name: "explicit workflow event type",
			payload: &EventPayload{
				EventType: "workflow",
			},
			expected: true,
		},
		{
			name: "template event type",
			payload: &EventPayload{
				EventType: "template",
			},
			expected: false,
		},
		{
			name: "other event type",
			payload: &EventPayload{
				EventType: "other",
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.payload.IsWorkflowEvent()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestWorkflowMessage_Validate(t *testing.T) {
	tests := []struct {
		name          string
		message       *WorkflowMessage
		expectedValid bool
		expectedError string
	}{
		{
			name: "valid workflow message",
			message: &WorkflowMessage{
				EventPayload: &EventPayload{
					TableInstanceID: "table-123",
					JobId:           "job-456",
					UserID:          "user-789",
					OrganizationID:  "org-101",
					RowIDs:          []string{"row-1", "row-2"},
				},
			},
			expectedValid: true,
		},
		{
			name: "nil event payload",
			message: &WorkflowMessage{
				EventPayload: nil,
			},
			expectedValid: false,
			expectedError: "event_payload",
		},
		{
			name: "missing table instance ID",
			message: &WorkflowMessage{
				EventPayload: &EventPayload{
					TableInstanceID: "",
					JobId:           "job-456",
					UserID:          "user-789",
					OrganizationID:  "org-101",
					RowIDs:          []string{"row-1"},
				},
			},
			expectedValid: false,
			expectedError: "table_instance_id",
		},
		{
			name: "missing job ID",
			message: &WorkflowMessage{
				EventPayload: &EventPayload{
					TableInstanceID: "table-123",
					JobId:           "",
					UserID:          "user-789",
					OrganizationID:  "org-101",
					RowIDs:          []string{"row-1"},
				},
			},
			expectedValid: false,
			expectedError: "execution_id",
		},
		{
			name: "missing user ID",
			message: &WorkflowMessage{
				EventPayload: &EventPayload{
					TableInstanceID: "table-123",
					JobId:           "job-456",
					UserID:          "",
					OrganizationID:  "org-101",
					RowIDs:          []string{"row-1"},
				},
			},
			expectedValid: false,
			expectedError: "user_id",
		},
		{
			name: "missing organization ID",
			message: &WorkflowMessage{
				EventPayload: &EventPayload{
					TableInstanceID: "table-123",
					JobId:           "job-456",
					UserID:          "user-789",
					OrganizationID:  "",
					RowIDs:          []string{"row-1"},
				},
			},
			expectedValid: false,
			expectedError: "organization_id",
		},
		{
			name: "empty row IDs for scheduled execution is valid",
			message: &WorkflowMessage{
				EventPayload: &EventPayload{
					TableInstanceID: "table-123",
					JobId:           "job-456",
					UserID:          "user-789",
					OrganizationID:  "org-101",
					RowIDs:          []string{}, // empty for scheduled execution
				},
			},
			expectedValid: true,
		},
		{
			name: "too many row IDs",
			message: &WorkflowMessage{
				EventPayload: &EventPayload{
					TableInstanceID: "table-123",
					JobId:           "job-456",
					UserID:          "user-789",
					OrganizationID:  "org-101",
					RowIDs:          make([]string, 1001),
				},
			},
			expectedValid: false,
			expectedError: "row_ids",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.message.Validate()
			assert.Equal(t, tt.expectedValid, result.IsValid)
			if !tt.expectedValid && tt.expectedError != "" {
				assert.True(t, len(result.Errors) > 0)
				errorStr := result.String()
				assert.Contains(t, errorStr, "validation failed")
			}
		})
	}
}

func TestValidationResult_String(t *testing.T) {
	tests := []struct {
		name     string
		result   ValidationResult
		contains []string
	}{
		{
			name: "valid result",
			result: ValidationResult{
				IsValid: true,
				Errors:  []ValidationError{},
			},
			contains: []string{"validation passed"},
		},
		{
			name: "single error",
			result: ValidationResult{
				IsValid: false,
				Errors: []ValidationError{
					{
						Field:   "name",
						Message: "is required",
					},
				},
			},
			contains: []string{"validation failed", "name", "is required"},
		},
		{
			name: "multiple errors",
			result: ValidationResult{
				IsValid: false,
				Errors: []ValidationError{
					{
						Field:   "name",
						Message: "is required",
					},
					{
						Field:   "email",
						Message: "must be valid",
					},
				},
			},
			contains: []string{"validation failed", "name", "email", "is required", "must be valid"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.result.String()
			for _, expected := range tt.contains {
				assert.Contains(t, result, expected)
			}
		})
	}
}

func TestWorkflowMessage_CompleteScenarios(t *testing.T) {
	t.Run("template level execution", func(t *testing.T) {
		msg := &WorkflowMessage{
			EventPayload: &EventPayload{
				TableInstanceID: "table-123",
				JobId:           "job-456",
				UserID:          "user-789",
				OrganizationID:  "org-101",
				ColumnID:        nil,
				RowIDs:          []string{"row-1"},
				Timestamp:       time.Now(),
			},
		}

		assert.True(t, msg.EventPayload.IsTemplateLevelExecution())
		assert.False(t, msg.EventPayload.IsColumnLevelExecution())
		assert.False(t, msg.EventPayload.IsScheduledExecution())
		assert.True(t, msg.EventPayload.IsWorkflowEvent())
	})

	t.Run("column level execution", func(t *testing.T) {
		columnID := "col-123"
		msg := &WorkflowMessage{
			EventPayload: &EventPayload{
				TableInstanceID: "table-123",
				JobId:           "job-456",
				UserID:          "user-789",
				OrganizationID:  "org-101",
				ColumnID:        &columnID,
				RowIDs:          []string{"row-1"},
			},
		}

		assert.False(t, msg.EventPayload.IsTemplateLevelExecution())
		assert.True(t, msg.EventPayload.IsColumnLevelExecution())
		assert.False(t, msg.EventPayload.IsScheduledExecution())
	})

	t.Run("scheduled execution", func(t *testing.T) {
		schedulerID := "scheduler-123"
		msg := &WorkflowMessage{
			EventPayload: &EventPayload{
				TableInstanceID: "table-123",
				JobId:           "job-456",
				UserID:          "user-789",
				OrganizationID:  "org-101",
				SchedulerId:     &schedulerID,
				RowIDs:          []string{}, // empty for scheduled
			},
		}

		assert.True(t, msg.EventPayload.IsScheduledExecution())
	})
}

// Helper function
func stringPtr(s string) *string {
	return &s
}
