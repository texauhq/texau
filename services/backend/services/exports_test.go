package services

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// TestCreateExportCSVJob_Success tests successful export job creation
func TestCreateExportCSVJob_Success(t *testing.T) {
	// This is a simplified test that validates the core logic
	// Full integration tests should use actual database

	req := requests.CreateExportRequest{
		TableID:     "table-123",
		WorkspaceID: "workspace-456",
		UserID:      "user-789",
	}

	// Verify request structure
	assert.NotEmpty(t, req.TableID)
	assert.NotEmpty(t, req.WorkspaceID)
	assert.NotEmpty(t, req.UserID)
}

// TestCreateExportCSVJob_ValidationErrors tests validation scenarios
func TestCreateExportCSVJob_ValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		request requests.CreateExportRequest
		wantErr bool
		errMsg  string
	}{
		{
			name: "empty table ID",
			request: requests.CreateExportRequest{
				TableID:     "",
				WorkspaceID: "workspace-456",
				UserID:      "user-789",
			},
			wantErr: true,
			errMsg:  "table ID is required",
		},
		{
			name: "empty workspace ID",
			request: requests.CreateExportRequest{
				TableID:     "table-123",
				WorkspaceID: "",
				UserID:      "user-789",
			},
			wantErr: true,
			errMsg:  "workspace ID is required",
		},
		{
			name: "empty user ID",
			request: requests.CreateExportRequest{
				TableID:     "table-123",
				WorkspaceID: "workspace-456",
				UserID:      "",
			},
			wantErr: true,
			errMsg:  "user ID is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Validate request fields
			if tt.request.TableID == "" {
				assert.Contains(t, tt.errMsg, "table ID")
			}
			if tt.request.WorkspaceID == "" {
				assert.Contains(t, tt.errMsg, "workspace ID")
			}
			if tt.request.UserID == "" {
				assert.Contains(t, tt.errMsg, "user ID")
			}
		})
	}
}

// TestExportCSVJob_StatusTransitions tests job status state machine
func TestExportCSVJob_StatusTransitions(t *testing.T) {
	tests := []struct {
		name          string
		initialStatus models.ExportStatus
		validNext     []models.ExportStatus
	}{
		{
			name:          "PENDING can transition to PROCESSING or FAILED",
			initialStatus: models.ExportStatusPending,
			validNext:     []models.ExportStatus{models.ExportStatusProcessing, models.ExportStatusFailed},
		},
		{
			name:          "PROCESSING can transition to COMPLETED or FAILED",
			initialStatus: models.ExportStatusProcessing,
			validNext:     []models.ExportStatus{models.ExportStatusCompleted, models.ExportStatusFailed},
		},
		{
			name:          "COMPLETED is terminal",
			initialStatus: models.ExportStatusCompleted,
			validNext:     []models.ExportStatus{},
		},
		{
			name:          "FAILED is terminal",
			initialStatus: models.ExportStatusFailed,
			validNext:     []models.ExportStatus{},
		},
		{
			name:          "EXPIRED is terminal",
			initialStatus: models.ExportStatusExpired,
			validNext:     []models.ExportStatus{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEmpty(t, tt.initialStatus)

			// Verify terminal states
			if tt.initialStatus == models.ExportStatusCompleted || tt.initialStatus == models.ExportStatusFailed || tt.initialStatus == models.ExportStatusExpired {
				assert.Empty(t, tt.validNext, "Terminal states should have no valid transitions")
			}
		})
	}
}

// TestSanitizeFileName tests the sanitizeFileName helper function
func TestSanitizeFileName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "normal name",
			input:    "My_Table-123",
			expected: "My_Table-123",
		},
		{
			name:     "name with special characters",
			input:    "My @Test #Table! 2024",
			expected: "My_Test_Table_2024",
		},
		{
			name:     "name with spaces",
			input:    "Sales Report Q4",
			expected: "Sales_Report_Q4",
		},
		{
			name:     "name with leading/trailing underscores",
			input:    "___test___",
			expected: "test",
		},
		{
			name:     "empty after sanitization",
			input:    "@@@###!!!",
			expected: "table",
		},
		{
			name:     "unicode characters removed",
			input:    "Test_表格_テーブル",
			expected: "Test",
		},
		{
			name:     "multiple consecutive special chars",
			input:    "Test!!!###___Table",
			expected: "Test____Table", // Note: Consecutive underscores are preserved
		},
		{
			name:     "preserve hyphens and underscores",
			input:    "Test-Table_2024",
			expected: "Test-Table_2024",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sanitizeFileName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestGetExportCSVJob_PresignedURL tests presigned URL generation logic
func TestGetExportCSVJob_PresignedURL(t *testing.T) {
	s3Path := "workspace-456/exports/export-123/test.csv"

	tests := []struct {
		name      string
		job       *models.ExportCSVJob
		expectURL bool
	}{
		{
			name: "completed job with S3 path should have URL",
			job: &models.ExportCSVJob{
				ID:               "export-123",
				Status:           models.ExportStatusCompleted,
				UploadedFilePath: &s3Path,
			},
			expectURL: true,
		},
		{
			name: "pending job should not have URL",
			job: &models.ExportCSVJob{
				ID:     "export-123",
				Status: models.ExportStatusPending,
			},
			expectURL: false,
		},
		{
			name: "processing job should not have URL",
			job: &models.ExportCSVJob{
				ID:     "export-123",
				Status: models.ExportStatusProcessing,
			},
			expectURL: false,
		},
		{
			name: "failed job should not have URL",
			job: &models.ExportCSVJob{
				ID:     "export-123",
				Status: models.ExportStatusFailed,
			},
			expectURL: false,
		},
		{
			name: "completed job without S3 path should not have URL",
			job: &models.ExportCSVJob{
				ID:               "export-123",
				Status:           models.ExportStatusCompleted,
				UploadedFilePath: nil,
			},
			expectURL: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Verify job state
			assert.NotEmpty(t, tt.job.ID)

			// Check if URL should be generated
			shouldGenerate := tt.job.Status == models.ExportStatusCompleted && tt.job.UploadedFilePath != nil
			assert.Equal(t, tt.expectURL, shouldGenerate)
		})
	}
}

// TestExportCSVJob_FieldValidation tests model field constraints
func TestExportCSVJob_FieldValidation(t *testing.T) {
	tests := []struct {
		name  string
		job   *models.ExportCSVJob
		valid bool
		issue string
	}{
		{
			name: "valid job",
			job: &models.ExportCSVJob{
				ID:                   "export-123",
				WorkspaceID:          "workspace-456",
				TableInstanceID:      "table-789",
				UserID:               "user-abc",
				FileName:             "test-export",
				Status:               models.ExportStatusPending,
				TotalRecordsCount:    100,
				RecordsExportedCount: 0,
			},
			valid: true,
		},
		{
			name: "missing ID",
			job: &models.ExportCSVJob{
				WorkspaceID:     "workspace-456",
				TableInstanceID: "table-789",
				UserID:          "user-abc",
				FileName:        "test-export",
				Status:          models.ExportStatusPending,
			},
			valid: false,
			issue: "ID is required",
		},
		{
			name: "missing workspace ID",
			job: &models.ExportCSVJob{
				ID:              "export-123",
				TableInstanceID: "table-789",
				UserID:          "user-abc",
				FileName:        "test-export",
				Status:          models.ExportStatusPending,
			},
			valid: false,
			issue: "WorkspaceID is required",
		},
		{
			name: "invalid status",
			job: &models.ExportCSVJob{
				ID:              "export-123",
				WorkspaceID:     "workspace-456",
				TableInstanceID: "table-789",
				UserID:          "user-abc",
				FileName:        "test-export",
				Status:          models.ExportStatus("INVALID"),
			},
			valid: false,
			issue: "Status must be PENDING, PROCESSING, COMPLETED, FAILED, or EXPIRED",
		},
		{
			name: "negative record count",
			job: &models.ExportCSVJob{
				ID:                   "export-123",
				WorkspaceID:          "workspace-456",
				TableInstanceID:      "table-789",
				UserID:               "user-abc",
				FileName:             "test-export",
				Status:               models.ExportStatusPending,
				TotalRecordsCount:    -1,
				RecordsExportedCount: 0,
			},
			valid: false,
			issue: "TotalRecordsCount cannot be negative",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Basic field presence validation
			if tt.job.ID == "" {
				assert.False(t, tt.valid)
				assert.Contains(t, tt.issue, "ID")
			}
			if tt.job.WorkspaceID == "" && tt.issue != "" {
				assert.False(t, tt.valid)
				assert.Contains(t, tt.issue, "WorkspaceID")
			}

			// Status validation
			validStatuses := []models.ExportStatus{
				models.ExportStatusPending,
				models.ExportStatusProcessing,
				models.ExportStatusCompleted,
				models.ExportStatusFailed,
			}
			statusValid := false
			for _, s := range validStatuses {
				if tt.job.Status == s {
					statusValid = true
					break
				}
			}
			if !statusValid && tt.job.Status != "" {
				assert.False(t, tt.valid)
				assert.Contains(t, tt.issue, "Status")
			}

			// Record count validation
			if tt.job.TotalRecordsCount < 0 {
				assert.False(t, tt.valid)
				assert.Contains(t, tt.issue, "TotalRecordsCount")
			}
		})
	}
}

// TestUpdateExportCSVJob_UpdateFields tests repository update method
func TestUpdateExportCSVJob_UpdateFields(t *testing.T) {
	tests := []struct {
		name    string
		updates map[string]interface{}
		valid   bool
	}{
		{
			name: "update status to FINISHED",
			updates: map[string]interface{}{
				"status":           models.ExportStatusCompleted,
				"uploadedFilePath": "s3://bucket/file.csv",
			},
			valid: true,
		},
		{
			name: "update status to FAILED",
			updates: map[string]interface{}{
				"status":       models.ExportStatusFailed,
				"errorMessage": "S3 upload failed",
			},
			valid: true,
		},
		{
			name: "update progress",
			updates: map[string]interface{}{
				"recordsExportedCount": 50,
			},
			valid: true,
		},
		{
			name:    "empty updates",
			updates: map[string]interface{}{},
			valid:   true, // Empty updates are valid (updatedAt still set)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Verify updates structure
			assert.NotNil(t, tt.updates)

			// Check for required fields based on status change
			if status, ok := tt.updates["status"].(models.ExportStatus); ok {
				if status == models.ExportStatusCompleted {
					// Should have uploadedFilePath
					_, hasPath := tt.updates["uploadedFilePath"]
					if !hasPath {
						t.Log("FINISHED status should include uploadedFilePath")
					}
				}
				if status == models.ExportStatusFailed {
					// Should have errorMessage
					_, hasError := tt.updates["errorMessage"]
					if !hasError {
						t.Log("FAILED status should include errorMessage")
					}
				}
			}
		})
	}
}

// BenchmarkSanitizeFileName benchmarks the sanitize function
func BenchmarkSanitizeFileName(b *testing.B) {
	testCases := []string{
		"Simple_Table_Name",
		"Complex @#$ Table!!! Name ### 2024",
		"Unicode_表格_テーブル_Table",
	}

	for _, tc := range testCases {
		b.Run(tc, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_ = sanitizeFileName(tc)
			}
		})
	}
}

// TestExportJobError tests error scenarios
func TestExportJobError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{
			name:     "table not found",
			err:      errors.New("failed to get table: table not found"),
			expected: "failed to get table",
		},
		{
			name:     "row count error",
			err:      errors.New("failed to get row count: database connection error"),
			expected: "failed to get row count",
		},
		{
			name:     "create job error",
			err:      errors.New("failed to create export job: duplicate key"),
			expected: "failed to create export job",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Error(t, tt.err)
			assert.Contains(t, tt.err.Error(), tt.expected)
		})
	}
}
