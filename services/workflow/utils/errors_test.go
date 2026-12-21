package utils

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidationError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *ValidationError
		expected string
	}{
		{
			name: "single error",
			err: &ValidationError{
				Message: "validation_failed",
				Errors:  []string{"field 'name' is required"},
			},
			expected: "validation_failed: field 'name' is required",
		},
		{
			name: "multiple errors",
			err: &ValidationError{
				Message: "validation_failed",
				Errors:  []string{"field 'name' is required", "field 'email' must be valid"},
			},
			expected: "validation_failed: field 'name' is required, field 'email' must be valid",
		},
		{
			name: "no errors list",
			err: &ValidationError{
				Message: "validation_failed",
				Errors:  []string{},
			},
			expected: "validation_failed",
		},
		{
			name: "nil errors list",
			err: &ValidationError{
				Message: "validation_failed",
				Errors:  nil,
			},
			expected: "validation_failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.err.Error()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestNewValidationError(t *testing.T) {
	tests := []struct {
		name   string
		errors []string
	}{
		{
			name:   "single error",
			errors: []string{"field 'name' is required"},
		},
		{
			name:   "multiple errors",
			errors: []string{"field 'name' is required", "field 'email' must be valid", "field 'age' must be positive"},
		},
		{
			name:   "empty errors",
			errors: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewValidationError(tt.errors)
			assert.NotNil(t, err)
			assert.Equal(t, "validation_failed", err.Message)
			assert.Equal(t, tt.errors, err.Errors)
		})
	}
}

func TestValidationError_ErrorsAs(t *testing.T) {
	// Create a validation error
	validationErr := NewValidationError([]string{"field 'name' is required"})

	// Test that errors.As works correctly
	var targetErr *ValidationError
	assert.True(t, errors.As(validationErr, &targetErr))
	assert.Equal(t, validationErr.Message, targetErr.Message)
	assert.Equal(t, validationErr.Errors, targetErr.Errors)

	// Test with a different error type
	normalErr := errors.New("normal error")
	var targetErr2 *ValidationError
	assert.False(t, errors.As(normalErr, &targetErr2))
}

func TestValidationError_Implementation(t *testing.T) {
	// Test that ValidationError implements the error interface
	var err error = NewValidationError([]string{"test error"})
	assert.NotNil(t, err)
	assert.Contains(t, err.Error(), "validation_failed")
	assert.Contains(t, err.Error(), "test error")
}

func TestNewValidationError_MissingVsPatternMismatch(t *testing.T) {
	t.Run("single missing required parameter", func(t *testing.T) {
		err := NewValidationError([]string{ValidationMissingPrefix + "messy_url"})
		assert.Equal(t, "validation_missing", err.Message)
		assert.Equal(t, []string{"messy_url"}, err.Errors)
		assert.Equal(t, "validation_missing: messy_url", err.Error())
	})

	t.Run("multiple missing required parameters deduplicated", func(t *testing.T) {
		err := NewValidationError([]string{
			ValidationMissingPrefix + "messy_url",
			ValidationMissingPrefix + "profile_linkedin_url",
			ValidationMissingPrefix + "messy_url",
		})
		assert.Equal(t, "validation_missing", err.Message)
		assert.Equal(t, []string{"messy_url", "profile_linkedin_url"}, err.Errors)
		assert.Equal(t, "validation_missing: messy_url, profile_linkedin_url", err.Error())
	})

	t.Run("pattern mismatch preserves validation_failed", func(t *testing.T) {
		err := NewValidationError([]string{"messy_url"})
		assert.Equal(t, "validation_failed", err.Message)
		assert.Equal(t, []string{"messy_url"}, err.Errors)
		assert.Equal(t, "validation_failed: messy_url", err.Error())
	})

	t.Run("mixed missing and pattern mismatch prioritizes missing without false pattern claim", func(t *testing.T) {
		err := NewValidationError([]string{"bad_url", ValidationMissingPrefix + "messy_url"})
		assert.Equal(t, "validation_missing", err.Message)
		assert.Equal(t, []string{"messy_url"}, err.Errors)
		assert.Equal(t, "validation_missing: messy_url", err.Error())
	})
}
