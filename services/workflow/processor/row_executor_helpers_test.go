package workflow

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// Helper to create a WorkflowExecutor for testing
func newTestWorkflowExecutor() *WorkflowExecutor {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &WorkflowExecutor{
		logger: logger,
	}
}

// Tests for utils.IsAuthError
func TestIsAuthError(t *testing.T) {
	tests := []struct {
		name     string
		errorMsg string
		expected bool
	}{
		{
			name:     "empty error message",
			errorMsg: "",
			expected: false,
		},
		{
			name:     "status 401",
			errorMsg: "Request failed with status 401",
			expected: true,
		},
		{
			name:     "status 403",
			errorMsg: "Access denied: status 403",
			expected: true,
		},
		{
			name:     "401 unauthorized",
			errorMsg: "Error: 401 Unauthorized",
			expected: true,
		},
		{
			name:     "403 forbidden",
			errorMsg: "403 Forbidden - Access Denied",
			expected: true,
		},
		{
			name:     "authentication credentials not found",
			errorMsg: "Authentication credentials not found",
			expected: true,
		},
		{
			name:     "invalid_authentication",
			errorMsg: "invalid_authentication",
			expected: true,
		},
		{
			name:     "non-auth error",
			errorMsg: "Network timeout",
			expected: false,
		},
		{
			name:     "status 500",
			errorMsg: "Internal server error: status 500",
			expected: false,
		},
		{
			name:     "status 404",
			errorMsg: "Not found: status 404",
			expected: false,
		},
		{
			name:     "case insensitive status 401",
			errorMsg: "STATUS 401 UNAUTHORIZED",
			expected: true,
		},
		{
			name:     "case insensitive authentication",
			errorMsg: "AUTHENTICATION CREDENTIALS NOT FOUND",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.IsAuthError(tt.errorMsg)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for FilterEquals
func TestFilterEquals(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{
			name:     "both nil",
			a:        nil,
			b:        nil,
			expected: true,
		},
		{
			name:     "first nil",
			a:        nil,
			b:        "value",
			expected: false,
		},
		{
			name:     "second nil",
			a:        "value",
			b:        nil,
			expected: false,
		},
		{
			name:     "equal strings",
			a:        "hello",
			b:        "hello",
			expected: true,
		},
		{
			name:     "case insensitive match",
			a:        "Hello",
			b:        "hello",
			expected: true,
		},
		{
			name:     "different strings",
			a:        "hello",
			b:        "world",
			expected: false,
		},
		{
			name:     "equal numbers",
			a:        42,
			b:        42,
			expected: true,
		},
		{
			name:     "number as string",
			a:        42,
			b:        "42",
			expected: true,
		},
		{
			name:     "different numbers",
			a:        42,
			b:        43,
			expected: false,
		},
		{
			name:     "empty strings",
			a:        "",
			b:        "",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FilterEquals(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for FilterContains
func TestFilterContains(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{
			name:     "contains substring",
			a:        "hello world",
			b:        "world",
			expected: true,
		},
		{
			name:     "case insensitive contains",
			a:        "Hello World",
			b:        "world",
			expected: true,
		},
		{
			name:     "does not contain",
			a:        "hello world",
			b:        "foo",
			expected: false,
		},
		{
			name:     "first nil",
			a:        nil,
			b:        "world",
			expected: false,
		},
		{
			name:     "second nil",
			a:        "hello",
			b:        nil,
			expected: false,
		},
		{
			name:     "both nil",
			a:        nil,
			b:        nil,
			expected: false,
		},
		{
			name:     "empty string contains empty",
			a:        "",
			b:        "",
			expected: true,
		},
		{
			name:     "number contains substring",
			a:        123456,
			b:        "234",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FilterContains(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for FilterStartsWith
func TestFilterStartsWith(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{
			name:     "starts with prefix",
			a:        "hello world",
			b:        "hello",
			expected: true,
		},
		{
			name:     "case insensitive starts with",
			a:        "Hello World",
			b:        "hello",
			expected: true,
		},
		{
			name:     "does not start with",
			a:        "hello world",
			b:        "world",
			expected: false,
		},
		{
			name:     "first nil",
			a:        nil,
			b:        "hello",
			expected: false,
		},
		{
			name:     "second nil",
			a:        "hello",
			b:        nil,
			expected: false,
		},
		{
			name:     "empty prefix",
			a:        "hello",
			b:        "",
			expected: true,
		},
		{
			name:     "number starts with",
			a:        12345,
			b:        "123",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FilterStartsWith(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for FilterEndsWith
func TestFilterEndsWith(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{
			name:     "ends with suffix",
			a:        "hello world",
			b:        "world",
			expected: true,
		},
		{
			name:     "case insensitive ends with",
			a:        "Hello World",
			b:        "world",
			expected: true,
		},
		{
			name:     "does not end with",
			a:        "hello world",
			b:        "hello",
			expected: false,
		},
		{
			name:     "first nil",
			a:        nil,
			b:        "world",
			expected: false,
		},
		{
			name:     "second nil",
			a:        "world",
			b:        nil,
			expected: false,
		},
		{
			name:     "empty suffix",
			a:        "hello",
			b:        "",
			expected: true,
		},
		{
			name:     "number ends with",
			a:        12345,
			b:        "345",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FilterEndsWith(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for FilterIsEmpty
func TestFilterIsEmpty(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected bool
	}{
		{
			name:     "nil value",
			input:    nil,
			expected: true,
		},
		{
			name:     "empty string",
			input:    "",
			expected: true,
		},
		{
			name:     "non-empty string",
			input:    "hello",
			expected: false,
		},
		{
			name:     "empty slice",
			input:    []interface{}{},
			expected: true,
		},
		{
			name:     "non-empty slice",
			input:    []interface{}{1, 2, 3},
			expected: false,
		},
		{
			name:     "zero number",
			input:    0,
			expected: false,
		},
		{
			name:     "non-zero number",
			input:    42,
			expected: false,
		},
		{
			name:     "false boolean",
			input:    false,
			expected: false,
		},
		{
			name:     "true boolean",
			input:    true,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FilterIsEmpty(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for FilterIsAnyOf
func TestFilterIsAnyOf(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		values   []interface{}
		expected bool
	}{
		{
			name:     "value in list",
			value:    "apple",
			values:   []interface{}{"apple", "banana", "orange"},
			expected: true,
		},
		{
			name:     "value not in list",
			value:    "grape",
			values:   []interface{}{"apple", "banana", "orange"},
			expected: false,
		},
		{
			name:     "case insensitive match",
			value:    "Apple",
			values:   []interface{}{"apple", "banana", "orange"},
			expected: true,
		},
		{
			name:     "empty list",
			value:    "apple",
			values:   []interface{}{},
			expected: false,
		},
		{
			name:     "number in list",
			value:    42,
			values:   []interface{}{1, 42, 100},
			expected: true,
		},
		{
			name:     "number as string match",
			value:    "42",
			values:   []interface{}{1, 42, 100},
			expected: true,
		},
		{
			name:     "nil value",
			value:    nil,
			values:   []interface{}{nil, "a", "b"},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FilterIsAnyOf(tt.value, tt.values)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for FilterCompare
func TestFilterCompare(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected int
	}{
		{
			name:     "both nil",
			a:        nil,
			b:        nil,
			expected: 0,
		},
		{
			name:     "first nil",
			a:        nil,
			b:        "value",
			expected: -1,
		},
		{
			name:     "second nil",
			a:        "value",
			b:        nil,
			expected: 1,
		},
		{
			name:     "equal numbers",
			a:        42,
			b:        42,
			expected: 0,
		},
		{
			name:     "first less than second",
			a:        10,
			b:        20,
			expected: -1,
		},
		{
			name:     "first greater than second",
			a:        20,
			b:        10,
			expected: 1,
		},
		{
			name:     "float comparison",
			a:        10.5,
			b:        10.6,
			expected: -1,
		},
		{
			name:     "mixed int and float",
			a:        10,
			b:        10.5,
			expected: -1,
		},
		{
			name:     "string comparison",
			a:        "apple",
			b:        "banana",
			expected: -1,
		},
		{
			name:     "equal strings",
			a:        "apple",
			b:        "apple",
			expected: 0,
		},
		{
			name:     "numeric strings",
			a:        "10",
			b:        "20",
			expected: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.FilterCompare(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Tests for ToFloat64
func TestToFloat64(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected float64
		expectOk bool
	}{
		{
			name:     "float64",
			input:    42.5,
			expected: 42.5,
			expectOk: true,
		},
		{
			name:     "float32",
			input:    float32(42.5),
			expected: 42.5,
			expectOk: true,
		},
		{
			name:     "int",
			input:    42,
			expected: 42.0,
			expectOk: true,
		},
		{
			name:     "int64",
			input:    int64(42),
			expected: 42.0,
			expectOk: true,
		},
		{
			name:     "int32",
			input:    int32(42),
			expected: 42.0,
			expectOk: true,
		},
		{
			name:     "string number",
			input:    "42.5",
			expected: 42.5,
			expectOk: true,
		},
		{
			name:     "string integer",
			input:    "42",
			expected: 42.0,
			expectOk: true,
		},
		{
			name:     "invalid string",
			input:    "not a number",
			expected: 0,
			expectOk: false,
		},
		{
			name:     "bool",
			input:    true,
			expected: 0,
			expectOk: false,
		},
		{
			name:     "nil",
			input:    nil,
			expected: 0,
			expectOk: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := utils.ToFloat64(tt.input)
			assert.Equal(t, tt.expectOk, ok)
			if ok {
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

// Tests for deriveWaterfallParentStatus
func TestDeriveWaterfallParentStatus(t *testing.T) {
	we := newTestWorkflowExecutor()

	tests := []struct {
		name             string
		providerStatuses []string
		expectedStatus   string
	}{
		{
			name:             "empty statuses",
			providerStatuses: []string{},
			expectedStatus:   entities.CellStatusFailed,
		},
		{
			name:             "all completed",
			providerStatuses: []string{entities.CellStatusCompleted, entities.CellStatusCompleted},
			expectedStatus:   entities.CellStatusCompleted,
		},
		{
			name:             "all failed",
			providerStatuses: []string{entities.CellStatusFailed, entities.CellStatusFailed},
			expectedStatus:   entities.CellStatusFailed,
		},
		{
			name:             "failed takes priority over completed",
			providerStatuses: []string{entities.CellStatusCompleted, entities.CellStatusFailed},
			expectedStatus:   entities.CellStatusFailed,
		},
		{
			name:             "failed takes priority over not_found",
			providerStatuses: []string{entities.CellStatusNotFound, entities.CellStatusFailed},
			expectedStatus:   entities.CellStatusFailed,
		},
		{
			name:             "failed takes priority over skipped",
			providerStatuses: []string{entities.CellStatusSkipped, entities.CellStatusFailed},
			expectedStatus:   entities.CellStatusFailed,
		},
		{
			name:             "failed takes priority over condition_not_met",
			providerStatuses: []string{entities.CellStatusConditionNotMet, entities.CellStatusFailed},
			expectedStatus:   entities.CellStatusFailed,
		},
		{
			name:             "not_found takes priority over skipped",
			providerStatuses: []string{entities.CellStatusSkipped, entities.CellStatusNotFound},
			expectedStatus:   entities.CellStatusNotFound,
		},
		{
			name:             "not_found takes priority over condition_not_met",
			providerStatuses: []string{entities.CellStatusConditionNotMet, entities.CellStatusNotFound},
			expectedStatus:   entities.CellStatusNotFound,
		},
		{
			name:             "skipped takes priority over condition_not_met",
			providerStatuses: []string{entities.CellStatusConditionNotMet, entities.CellStatusSkipped},
			expectedStatus:   entities.CellStatusSkipped,
		},
		{
			name:             "all condition_not_met",
			providerStatuses: []string{entities.CellStatusConditionNotMet, entities.CellStatusConditionNotMet},
			expectedStatus:   entities.CellStatusConditionNotMet,
		},
		{
			name: "multiple mixed statuses",
			providerStatuses: []string{
				entities.CellStatusCompleted,
				entities.CellStatusFailed,
				entities.CellStatusNotFound,
				entities.CellStatusSkipped,
			},
			expectedStatus: entities.CellStatusFailed,
		},
		{
			name:             "single completed status",
			providerStatuses: []string{entities.CellStatusCompleted},
			expectedStatus:   entities.CellStatusCompleted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := we.deriveWaterfallParentStatus(tt.providerStatuses)
			assert.Equal(t, tt.expectedStatus, result)
		})
	}
}
