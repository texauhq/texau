package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestNewCompletedResult(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		metadata map[string]interface{}
	}{
		{
			name:     "string value",
			value:    "test value",
			metadata: map[string]interface{}{"provider": "test-provider"},
		},
		{
			name:     "numeric value",
			value:    42,
			metadata: map[string]interface{}{"credits": 10},
		},
		{
			name:     "nil metadata",
			value:    "test",
			metadata: nil,
		},
		{
			name:     "complex value",
			value:    map[string]interface{}{"key": "value"},
			metadata: map[string]interface{}{"provider": "api", "credits": 5},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewCompletedResult(tt.value, tt.metadata)

			assert.NotNil(t, result)
			assert.Equal(t, tt.value, result.Value)
			assert.Equal(t, entities.CellStatusCompleted, result.Status)
			assert.Equal(t, tt.metadata, result.Metadata)
			assert.Equal(t, 1.0, result.ConfidenceScore)
			assert.Nil(t, result.Error)
			assert.Empty(t, result.SkipReason)
		})
	}
}

func TestNewFailedResult(t *testing.T) {
	tests := []struct {
		name  string
		error error
	}{
		{
			name:  "simple error",
			error: assert.AnError,
		},
		{
			name:  "custom error",
			error: &ValidationError{Message: "test error"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewFailedResult(tt.error)

			assert.NotNil(t, result)
			assert.Equal(t, entities.CellStatusFailed, result.Status)
			assert.Equal(t, tt.error, result.Error)
			assert.Nil(t, result.Value)
			assert.Nil(t, result.Metadata)
		})
	}
}

func TestNewConditionNotMetResult(t *testing.T) {
	tests := []struct {
		name      string
		condition string
	}{
		{
			name:      "simple condition",
			condition: "status == 'active'",
		},
		{
			name:      "complex condition",
			condition: "age > 18 AND country == 'US'",
		},
		{
			name:      "empty condition",
			condition: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewConditionNotMetResult(tt.condition)

			assert.NotNil(t, result)
			assert.Equal(t, entities.CellStatusConditionNotMet, result.Status)
			assert.Contains(t, result.SkipReason, "Trigger condition not met")
			if tt.condition == "" {
				assert.Equal(t, "Trigger condition not met.", result.SkipReason)
			} else {
				assert.NotContains(t, result.SkipReason, "evaluated to false")
				assert.Contains(t, result.SkipReason, tt.condition)
			}
			assert.Nil(t, result.Error)
		})
	}
}

func TestNewConditionNotMetBecauseResult(t *testing.T) {
	tests := []struct {
		name      string
		condition string
	}{
		{
			name:      "simple condition",
			condition: "status == 'active'",
		},
		{
			name:      "complex condition",
			condition: "age > 18 AND country == 'US'",
		},
		{
			name:      "empty condition",
			condition: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewConditionNotMetBecauseResult(tt.condition)

			assert.NotNil(t, result)
			assert.Equal(t, entities.CellStatusConditionNotMet, result.Status)
			assert.Contains(t, result.SkipReason, "Condition not met")
			if tt.condition == "" {
				assert.Equal(t, "Condition not met.", result.SkipReason)
			} else {
				assert.Contains(t, result.SkipReason, "evaluated to false")
				assert.Contains(t, result.SkipReason, tt.condition)
			}
			assert.Nil(t, result.Error)
		})
	}
}

func TestNewSkippedResult(t *testing.T) {
	tests := []struct {
		name   string
		reason string
	}{
		{
			name:   "dependency missing",
			reason: "Required dependency not available",
		},
		{
			name:   "manual skip",
			reason: "Manually skipped by user",
		},
		{
			name:   "empty reason",
			reason: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewSkippedResult(tt.reason)

			assert.NotNil(t, result)
			assert.Equal(t, entities.CellStatusSkipped, result.Status)
			assert.Equal(t, tt.reason, result.SkipReason)
			assert.Nil(t, result.Error)
		})
	}
}

func TestNewNotFoundResult(t *testing.T) {
	tests := []struct {
		name     string
		error    error
		metadata map[string]interface{}
	}{
		{
			name:     "404 error with response",
			error:    assert.AnError,
			metadata: map[string]interface{}{"raw_response": "Not Found"},
		},
		{
			name:     "no metadata",
			error:    assert.AnError,
			metadata: nil,
		},
		{
			name:     "with status code",
			error:    assert.AnError,
			metadata: map[string]interface{}{"status_code": 404},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewNotFoundResult(tt.error, tt.metadata)

			assert.NotNil(t, result)
			assert.Equal(t, entities.CellStatusNotFound, result.Status)
			assert.Equal(t, tt.error, result.Error)
			assert.Equal(t, tt.metadata, result.Metadata)
		})
	}
}

func TestNewValidationFailedResult(t *testing.T) {
	tests := []struct {
		name  string
		error error
	}{
		{
			name:  "validation error",
			error: NewValidationError([]string{"email is invalid", "phone is required"}),
		},
		{
			name:  "simple error",
			error: assert.AnError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewValidationFailedResult(tt.error)

			assert.NotNil(t, result)
			assert.Equal(t, entities.CellStatusValidationFailed, result.Status)
			assert.Equal(t, tt.error, result.Error)
			assert.Nil(t, result.Value)
		})
	}
}

func TestExecutionResult_AllStatuses(t *testing.T) {
	// Test that all status constants are properly set
	completedResult := NewCompletedResult("test", nil)
	assert.Equal(t, entities.CellStatusCompleted, completedResult.Status)

	failedResult := NewFailedResult(assert.AnError)
	assert.Equal(t, entities.CellStatusFailed, failedResult.Status)

	conditionNotMetResult := NewConditionNotMetResult("test")
	assert.Equal(t, entities.CellStatusConditionNotMet, conditionNotMetResult.Status)

	skippedResult := NewSkippedResult("test")
	assert.Equal(t, entities.CellStatusSkipped, skippedResult.Status)

	notFoundResult := NewNotFoundResult(assert.AnError, nil)
	assert.Equal(t, entities.CellStatusNotFound, notFoundResult.Status)

	validationFailedResult := NewValidationFailedResult(assert.AnError)
	assert.Equal(t, entities.CellStatusValidationFailed, validationFailedResult.Status)
}

func TestExecutionResult_DefaultValues(t *testing.T) {
	// Test default values for completed result
	result := NewCompletedResult("test", map[string]interface{}{"key": "value"})
	assert.Equal(t, 1.0, result.ConfidenceScore)
	assert.Empty(t, result.SkipReason)
	assert.Nil(t, result.Error)

	// Test failed result has no default confidence
	failedResult := NewFailedResult(assert.AnError)
	assert.Equal(t, 0.0, failedResult.ConfidenceScore)
}
