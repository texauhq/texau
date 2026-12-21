package validation

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestHandleValidationError_NilError tests nil error handling
func TestHandleValidationError_NilError(t *testing.T) {
	result := HandleValidationError(nil)
	assert.Nil(t, result)
}

// TestHandleValidationError_BindingErrors tests common binding error transformations
func TestHandleValidationError_BindingErrors(t *testing.T) {
	tests := []struct {
		name             string
		inputError       error
		expectedContains string
	}{
		{
			name:             "Unmarshal error",
			inputError:       errors.New("cannot unmarshal string into Go value of type int"),
			expectedContains: "Invalid request format",
		},
		{
			name:             "Invalid character error",
			inputError:       errors.New("invalid character 'x' looking for beginning of value"),
			expectedContains: "Invalid JSON format",
		},
		{
			name:             "EOF error",
			inputError:       errors.New("EOF"),
			expectedContains: "Request body is empty or incomplete",
		},
		{
			name:             "Generic error",
			inputError:       errors.New("some other error"),
			expectedContains: "some other error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := HandleValidationError(tt.inputError)
			assert.NotNil(t, result)
			assert.Contains(t, result.Message, tt.expectedContains)
		})
	}
}

// TestHandleValidationError_EdgeCases tests edge cases
func TestHandleValidationError_EdgeCases(t *testing.T) {
	t.Run("Empty error message", func(t *testing.T) {
		err := errors.New("")
		result := HandleValidationError(err)
		assert.NotNil(t, result)
	})

	t.Run("Very long error message", func(t *testing.T) {
		longMsg := ""
		for i := 0; i < 1000; i++ {
			longMsg += "error "
		}
		err := errors.New(longMsg)
		result := HandleValidationError(err)
		assert.NotNil(t, result)
	})
}
