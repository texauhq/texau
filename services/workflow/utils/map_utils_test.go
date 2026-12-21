package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetString(t *testing.T) {
	tests := []struct {
		name     string
		inputMap map[string]interface{}
		key      string
		expected string
	}{
		{
			name:     "existing string key",
			inputMap: map[string]interface{}{"name": "John Doe"},
			key:      "name",
			expected: "John Doe",
		},
		{
			name:     "non-existing key",
			inputMap: map[string]interface{}{"name": "John Doe"},
			key:      "email",
			expected: "",
		},
		{
			name:     "non-string value",
			inputMap: map[string]interface{}{"age": 30},
			key:      "age",
			expected: "",
		},
		{
			name:     "nil map",
			inputMap: nil,
			key:      "name",
			expected: "",
		},
		{
			name:     "empty key",
			inputMap: map[string]interface{}{"": "empty key value"},
			key:      "",
			expected: "empty key value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetString(tt.inputMap, tt.key)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetIntFromInterface(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected int
	}{
		{
			name:     "int value",
			input:    42,
			expected: 42,
		},
		{
			name:     "float64 value",
			input:    42.7,
			expected: 42,
		},
		{
			name:     "int64 value",
			input:    int64(100),
			expected: 100,
		},
		{
			name:     "int32 value",
			input:    int32(50),
			expected: 50,
		},
		{
			name:     "string value",
			input:    "not a number",
			expected: 0,
		},
		{
			name:     "nil value",
			input:    nil,
			expected: 0,
		},
		{
			name:     "bool value",
			input:    true,
			expected: 0,
		},
		{
			name:     "negative int",
			input:    -42,
			expected: -42,
		},
		{
			name:     "negative float64",
			input:    -42.9,
			expected: -42,
		},
		{
			name:     "zero int",
			input:    0,
			expected: 0,
		},
		{
			name:     "zero float64",
			input:    0.0,
			expected: 0,
		},
		{
			name:     "large int",
			input:    999999,
			expected: 999999,
		},
		{
			name:     "float with decimal",
			input:    123.456,
			expected: 123,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetIntFromInterface(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetString_WithComplexMap(t *testing.T) {
	complexMap := map[string]interface{}{
		"user": map[string]interface{}{
			"name": "John",
		},
		"items": []string{"item1", "item2"},
		"count": 42,
	}

	// Test nested map - should return empty string since value is not a string
	result := GetString(complexMap, "user")
	assert.Equal(t, "", result)

	// Test array - should return empty string since value is not a string
	result = GetString(complexMap, "items")
	assert.Equal(t, "", result)

	// Test integer - should return empty string since value is not a string
	result = GetString(complexMap, "count")
	assert.Equal(t, "", result)
}

func TestGetIntFromInterface_EdgeCases(t *testing.T) {
	// Test with very large float64
	result := GetIntFromInterface(float64(2147483647))
	assert.Equal(t, 2147483647, result)

	// Test with very small negative float64
	result = GetIntFromInterface(float64(-2147483648))
	assert.Equal(t, -2147483648, result)

	// Test with struct
	type CustomStruct struct {
		Value int
	}
	result = GetIntFromInterface(CustomStruct{Value: 42})
	assert.Equal(t, 0, result)

	// Test with pointer
	val := 42
	result = GetIntFromInterface(&val)
	assert.Equal(t, 0, result)

	// Test with empty interface
	var emptyInterface interface{}
	result = GetIntFromInterface(emptyInterface)
	assert.Equal(t, 0, result)
}
