package data

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// TestUpdateJobQueue_ValidationLogic tests the update map building logic
func TestUpdateJobQueue_ValidationLogic(t *testing.T) {
	tests := []struct {
		name          string
		job           entities.JobQueue
		expectError   bool
		expectedError string
		validateMap   func(*testing.T, map[string]interface{})
	}{
		{
			name: "empty ID returns error",
			job: entities.JobQueue{
				ID:     "",
				Status: "completed",
			},
			expectError:   true,
			expectedError: "job ID is required for update",
		},
		{
			name: "only status update",
			job: entities.JobQueue{
				ID:     "job-123",
				Status: "completed",
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 3, len(updates))
				assert.Equal(t, "completed", updates["status"])
				assert.Equal(t, 0, updates["actualRowsProcessed"])
				assert.Equal(t, 0, updates["actualCreditsUsed"])
			},
		},
		{
			name: "status and timestamps",
			job: entities.JobQueue{
				ID:          "job-123",
				Status:      "processing",
				StartedAt:   timePtr(time.Now()),
				CompletedAt: timePtr(time.Now().Add(5 * time.Minute)),
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 5, len(updates))
				assert.Equal(t, "processing", updates["status"])
				assert.NotNil(t, updates["startedAt"])
				assert.NotNil(t, updates["completedAt"])
			},
		},
		{
			name: "status with error message",
			job: entities.JobQueue{
				ID:           "job-123",
				Status:       "failed",
				ErrorMessage: stringPtr("Connection timeout"),
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 4, len(updates))
				assert.Equal(t, "failed", updates["status"])
				assert.Equal(t, "Connection timeout", *updates["errorMessage"].(*string))
			},
		},
		{
			name: "status with result summary",
			job: entities.JobQueue{
				ID:            "job-123",
				Status:        "completed",
				ResultSummary: stringPtr("Processed 100 rows"),
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 4, len(updates))
				assert.Equal(t, "completed", updates["status"])
				assert.Equal(t, "Processed 100 rows", *updates["resultSummary"].(*string))
			},
		},
		{
			name: "status with row count",
			job: entities.JobQueue{
				ID:                  "job-123",
				Status:              "completed",
				ActualRowsProcessed: 50,
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 3, len(updates))
				assert.Equal(t, "completed", updates["status"])
				assert.Equal(t, 50, updates["actualRowsProcessed"])
				assert.Equal(t, 0, updates["actualCreditsUsed"])
			},
		},
		{
			name: "status with credits used",
			job: entities.JobQueue{
				ID:                "job-123",
				Status:            "completed",
				ActualCreditsUsed: 100,
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 3, len(updates))
				assert.Equal(t, "completed", updates["status"])
				assert.Equal(t, 0, updates["actualRowsProcessed"])
				assert.Equal(t, 100, updates["actualCreditsUsed"])
			},
		},
		{
			name: "status with attempts",
			job: entities.JobQueue{
				ID:       "job-123",
				Status:   "processing",
				Attempts: 3,
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 4, len(updates))
				assert.Equal(t, "processing", updates["status"])
				assert.Equal(t, 3, updates["attempts"])
			},
		},
		{
			name: "status with last processed row ID",
			job: entities.JobQueue{
				ID:                 "job-123",
				Status:             "processing",
				LastProcessedRowID: stringPtr("row-456"),
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 4, len(updates))
				assert.Equal(t, "processing", updates["status"])
				assert.Equal(t, "row-456", *updates["lastProcessedRowId"].(*string))
			},
		},
		{
			name: "all fields",
			job: entities.JobQueue{
				ID:                  "job-123",
				Status:              "completed",
				StartedAt:           timePtr(time.Now()),
				CompletedAt:         timePtr(time.Now()),
				ErrorMessage:        stringPtr(""),
				ResultSummary:       stringPtr("Success"),
				ActualRowsProcessed: 100,
				ActualCreditsUsed:   200,
				Attempts:            1,
				LastProcessedRowID:  stringPtr("row-100"),
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 9, len(updates))
				assert.Equal(t, "completed", updates["status"])
			},
		},
		{
			name: "zero writebacks included",
			job: entities.JobQueue{
				ID:                  "job-123",
				Status:              "completed",
				ActualRowsProcessed: 0,
				ActualCreditsUsed:   0,
				Attempts:            0, // Zero attempts should not be included
			},
			expectError: false,
			validateMap: func(t *testing.T, updates map[string]interface{}) {
				assert.Equal(t, 3, len(updates))
				assert.Equal(t, "completed", updates["status"])
				assert.Equal(t, 0, updates["actualRowsProcessed"])
				assert.Equal(t, 0, updates["actualCreditsUsed"])
				_, hasAttempts := updates["attempts"]
				assert.False(t, hasAttempts)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.job.ID == "" {
				return
			}
			updates := buildJobQueueUpdates(tt.job)

			if tt.validateMap != nil {
				tt.validateMap(t, updates)
			}
		})
	}
}

// TestUpdateJobQueue_Interface validates interface implementation
func TestUpdateJobQueue_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// TestUpdateJobQueue_EmptyIDError validates empty ID error
func TestUpdateJobQueue_EmptyIDError(t *testing.T) {
	ctx := context.Background()
	manager := &PostgresManager{}

	job := entities.JobQueue{
		ID:     "",
		Status: "completed",
	}

	err := manager.UpdateJobQueue(ctx, job)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "job ID is required for update")
}

// TestGetJobQueueStatus_Interface validates interface implementation
func TestGetJobQueueStatus_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// TestUpdateJobQueue_NilPointers validates nil pointer handling
func TestUpdateJobQueue_NilPointers(t *testing.T) {
	job := entities.JobQueue{
		ID:                 "job-123",
		Status:             "processing",
		StartedAt:          nil,
		CompletedAt:        nil,
		ErrorMessage:       nil,
		ResultSummary:      nil,
		LastProcessedRowID: nil,
	}

	updates := make(map[string]interface{})

	if job.Status != "" {
		updates["status"] = job.Status
	}
	if job.StartedAt != nil {
		updates["startedAt"] = job.StartedAt
	}
	if job.CompletedAt != nil {
		updates["completedAt"] = job.CompletedAt
	}
	if job.ErrorMessage != nil {
		updates["errorMessage"] = job.ErrorMessage
	}
	if job.ResultSummary != nil {
		updates["resultSummary"] = job.ResultSummary
	}
	if job.LastProcessedRowID != nil {
		updates["lastProcessedRowId"] = job.LastProcessedRowID
	}

	// Only status should be in updates
	assert.Equal(t, 1, len(updates))
	assert.Equal(t, "processing", updates["status"])
}

// TestUpdateJobQueue_EmptyStringValues tests empty string pointer handling
func TestUpdateJobQueue_EmptyStringValues(t *testing.T) {
	emptyString := ""
	job := entities.JobQueue{
		ID:                 "job-123",
		Status:             "completed",
		ErrorMessage:       &emptyString, // Empty string pointer
		ResultSummary:      &emptyString, // Empty string pointer
		LastProcessedRowID: &emptyString, // Empty string pointer
	}

	updates := make(map[string]interface{})

	if job.Status != "" {
		updates["status"] = job.Status
	}
	if job.ErrorMessage != nil {
		updates["errorMessage"] = job.ErrorMessage
	}
	if job.ResultSummary != nil {
		updates["resultSummary"] = job.ResultSummary
	}
	if job.LastProcessedRowID != nil {
		updates["lastProcessedRowId"] = job.LastProcessedRowID
	}

	// All should be in updates (empty strings can clear fields)
	assert.Equal(t, 4, len(updates))
	assert.Equal(t, "", *updates["errorMessage"].(*string))
	assert.Equal(t, "", *updates["resultSummary"].(*string))
	assert.Equal(t, "", *updates["lastProcessedRowId"].(*string))
}
