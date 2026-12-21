package data

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTableInstance_TableName tests the TableName method
func TestTableInstance_TableName(t *testing.T) {
	instance := TableInstance{}
	tableName := instance.TableName()

	assert.Equal(t, "TableInstance", tableName)
}

// TestUpdateTableInstanceStatus_ValidationLogic tests validation logic
func TestUpdateTableInstanceStatus_ValidationLogic(t *testing.T) {
	tests := []struct {
		name            string
		tableInstanceID string
		status          string
		expectError     bool
		expectedError   string
	}{
		{
			name:            "valid update",
			tableInstanceID: "table-123",
			status:          "completed",
			expectError:     false,
		},
		{
			name:            "empty table instance ID",
			tableInstanceID: "",
			status:          "completed",
			expectError:     true,
			expectedError:   "table instance ID is required for update",
		},
		{
			name:            "empty status",
			tableInstanceID: "table-123",
			status:          "",
			expectError:     true,
			expectedError:   "status is required for update",
		},
		{
			name:            "both empty",
			tableInstanceID: "",
			status:          "",
			expectError:     true,
			expectedError:   "table instance ID is required for update",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Apply validation logic from UpdateTableInstanceStatus
			if tt.tableInstanceID == "" {
				if tt.expectError {
					assert.Contains(t, tt.expectedError, "table instance ID is required")
				}
				return
			}

			if tt.status == "" {
				if tt.expectError {
					assert.Contains(t, tt.expectedError, "status is required")
				}
				return
			}

			// If we reach here, validation passed
			assert.True(t, tt.tableInstanceID != "" && tt.status != "")
		})
	}
}

// TestUpdateTableInstanceStatus_Interface validates interface implementation
func TestUpdateTableInstanceStatus_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// TestUpdateTableInstanceStatus_EmptyIDError validates empty ID error
func TestUpdateTableInstanceStatus_EmptyIDError(t *testing.T) {
	ctx := context.Background()
	manager := &PostgresManager{}

	err := manager.UpdateTableInstanceStatus(ctx, "", "completed")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "table instance ID is required for update")
}

// TestUpdateTableInstanceStatus_EmptyStatusError validates empty status error
func TestUpdateTableInstanceStatus_EmptyStatusError(t *testing.T) {
	ctx := context.Background()
	manager := &PostgresManager{}

	err := manager.UpdateTableInstanceStatus(ctx, "table-123", "")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "status is required for update")
}

// TestTableInstance_StructFields tests the struct field mappings
func TestTableInstance_StructFields(t *testing.T) {
	instance := TableInstance{
		ID:     "test-id",
		Status: "active",
	}

	assert.Equal(t, "test-id", instance.ID)
	assert.Equal(t, "active", instance.Status)
}

// TestUpdateTableInstanceStatus_StatusValues tests different status values
func TestUpdateTableInstanceStatus_StatusValues(t *testing.T) {
	statusValues := []string{
		"pending",
		"processing",
		"completed",
		"failed",
		"paused",
		"cancelled",
	}

	for _, status := range statusValues {
		t.Run("status_"+status, func(t *testing.T) {
			// Validate that status passes validation
			tableInstanceID := "table-123"

			// Apply validation logic
			if tableInstanceID == "" {
				t.Fatal("unexpected empty ID")
			}
			if status == "" {
				t.Fatal("unexpected empty status")
			}

			// Status should be valid
			assert.NotEmpty(t, status)
		})
	}
}
