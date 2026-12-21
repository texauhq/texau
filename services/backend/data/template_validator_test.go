package data

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidationError_Error(t *testing.T) {
	tests := []struct {
		name     string
		field    string
		message  string
		expected string
	}{
		{
			name:     "With field",
			field:    "username",
			message:  "is required",
			expected: "username: is required",
		},
		{
			name:     "Without field",
			field:    "",
			message:  "validation failed",
			expected: "validation failed",
		},
		{
			name:     "Empty field and message",
			field:    "",
			message:  "",
			expected: "",
		},
		{
			name:     "Field with dot notation",
			field:    "user.email",
			message:  "invalid format",
			expected: "user.email: invalid format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &ValidationError{
				Field:   tt.field,
				Message: tt.message,
			}
			assert.Equal(t, tt.expected, err.Error())
		})
	}
}

func TestValidationResult_HasErrors(t *testing.T) {
	tests := []struct {
		name     string
		errors   []*ValidationError
		expected bool
	}{
		{
			name:     "No errors",
			errors:   nil,
			expected: false,
		},
		{
			name:     "Empty errors slice",
			errors:   []*ValidationError{},
			expected: false,
		},
		{
			name: "With one error",
			errors: []*ValidationError{
				{Field: "field1", Message: "error1"},
			},
			expected: true,
		},
		{
			name: "With multiple errors",
			errors: []*ValidationError{
				{Field: "field1", Message: "error1"},
				{Field: "field2", Message: "error2"},
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &ValidationResult{
				Errors: tt.errors,
			}
			assert.Equal(t, tt.expected, result.HasErrors())
		})
	}
}

func TestValidationResult_AddError(t *testing.T) {
	result := &ValidationResult{}

	assert.Equal(t, 0, len(result.Errors))

	result.AddError("field1", "error1")
	assert.Equal(t, 1, len(result.Errors))
	assert.Equal(t, "field1", result.Errors[0].Field)
	assert.Equal(t, "error1", result.Errors[0].Message)

	result.AddError("field2", "error2")
	assert.Equal(t, 2, len(result.Errors))
	assert.Equal(t, "field2", result.Errors[1].Field)
	assert.Equal(t, "error2", result.Errors[1].Message)
}

func TestValidationResult_AddWarning(t *testing.T) {
	result := &ValidationResult{}

	assert.Equal(t, 0, len(result.Warnings))

	result.AddWarning("field1", "warning1")
	assert.Equal(t, 1, len(result.Warnings))
	assert.Equal(t, "field1", result.Warnings[0].Field)
	assert.Equal(t, "warning1", result.Warnings[0].Message)

	result.AddWarning("field2", "warning2")
	assert.Equal(t, 2, len(result.Warnings))
	assert.Equal(t, "field2", result.Warnings[1].Field)
	assert.Equal(t, "warning2", result.Warnings[1].Message)
}

func TestValidationResult_Error(t *testing.T) {
	tests := []struct {
		name     string
		errors   []*ValidationError
		expected string
	}{
		{
			name:     "No errors",
			errors:   nil,
			expected: "",
		},
		{
			name: "One error with field",
			errors: []*ValidationError{
				{Field: "username", Message: "is required"},
			},
			expected: "username: is required",
		},
		{
			name: "One error without field",
			errors: []*ValidationError{
				{Field: "", Message: "validation failed"},
			},
			expected: "validation failed",
		},
		{
			name: "Multiple errors",
			errors: []*ValidationError{
				{Field: "username", Message: "is required"},
				{Field: "email", Message: "invalid format"},
			},
			expected: "username: is required; email: invalid format",
		},
		{
			name: "Three errors",
			errors: []*ValidationError{
				{Field: "field1", Message: "error1"},
				{Field: "field2", Message: "error2"},
				{Field: "field3", Message: "error3"},
			},
			expected: "field1: error1; field2: error2; field3: error3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &ValidationResult{
				Errors: tt.errors,
			}
			assert.Equal(t, tt.expected, result.Error())
		})
	}
}

func TestIsValidUUID(t *testing.T) {
	tests := []struct {
		name     string
		uuid     string
		expected bool
	}{
		// Valid UUIDs
		{"Valid UUID v4", "550e8400-e29b-41d4-a716-446655440000", true},
		{"Valid UUID v1", "c9bf9e58-4c70-11e3-8f96-0800200c9a66", true},
		{"Valid UUID all lowercase", "a0a1a2a3-b4b5-c6c7-d8d9-eaebecedeeef", true},
		{"Valid UUID all uppercase", "A0A1A2A3-B4B5-C6C7-D8D9-EAEBECEDEEEF", true},
		{"Valid UUID mixed case", "A0a1A2a3-B4b5-C6c7-D8d9-EaEbEcEdEeEf", true},

		// Invalid UUIDs
		{"Empty string", "", false},
		{"Too short", "550e8400-e29b-41d4-a716", false},
		{"Too long", "550e8400-e29b-41d4-a716-446655440000-extra", false},
		{"Missing hyphens", "550e8400e29b41d4a716446655440000", false},
		{"Wrong hyphen positions", "550e84-00e29b-41d4a716-446655440000", false},
		{"Invalid characters", "550e840g-e29b-41d4-a716-446655440000", false},
		{"Spaces", "550e8400 e29b 41d4 a716 446655440000", false},
		{"Special characters", "550e8400-e29b-41d4-a716-44665544000!", false},
		{"Nil UUID", "00000000-0000-0000-0000-000000000000", true}, // Still valid UUID format
		{"Just hyphens", "----", false},
		{"Partial UUID", "550e8400-e29b-41d4-a716-44665544", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidUUID(tt.uuid)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGenerateMockUUID(t *testing.T) {
	t.Run("Generates nil UUID", func(t *testing.T) {
		uuid := generateMockUUID()
		assert.Equal(t, "00000000-0000-0000-0000-000000000000", uuid)
	})

	t.Run("Generated UUID is valid", func(t *testing.T) {
		uuid := generateMockUUID()
		assert.True(t, isValidUUID(uuid))
	})

	t.Run("Multiple calls return same UUID", func(t *testing.T) {
		uuid1 := generateMockUUID()
		uuid2 := generateMockUUID()
		assert.Equal(t, uuid1, uuid2)
	})
}

func TestExtractFormulaReferences(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		expected []string
	}{
		{
			name:     "No references",
			formula:  "1 + 2",
			expected: []string{},
		},
		{
			name:     "Single reference",
			formula:  "{{field1}} + 10",
			expected: []string{"field1"},
		},
		{
			name:     "Multiple references",
			formula:  "{{field1}} + {{field2}}",
			expected: []string{"field1", "field2"},
		},
		{
			name:     "Duplicate references",
			formula:  "{{field1}} + {{field1}} * 2",
			expected: []string{"field1"},
		},
		{
			name:     "References with underscores",
			formula:  "{{first_name}} + {{last_name}}",
			expected: []string{"first_name", "last_name"},
		},
		{
			name:     "References with numbers",
			formula:  "{{field_1}} + {{field_2}}",
			expected: []string{"field_1", "field_2"},
		},
		{
			name:     "References with dots",
			formula:  "{{user.email}} + {{user.name}}",
			expected: []string{"user.email", "user.name"},
		},
		{
			name:     "References with brackets",
			formula:  "{{array[0]}} + {{array[1]}}",
			expected: []string{"array[0]", "array[1]"},
		},
		{
			name:     "References with hyphens",
			formula:  "{{field-name}} + {{other-field}}",
			expected: []string{"field-name", "other-field"},
		},
		{
			name:     "Complex formula",
			formula:  "SUM({{revenue}}, {{cost}}) / {{count}}",
			expected: []string{"revenue", "cost", "count"},
		},
		{
			name:     "Empty formula",
			formula:  "",
			expected: []string{},
		},
		{
			name:     "Only braces no content",
			formula:  "{{}}",
			expected: []string{},
		},
		{
			name:     "Malformed single braces",
			formula:  "{field1}",
			expected: []string{},
		},
		{
			name:     "Three references with duplicates",
			formula:  "{{a}} + {{b}} + {{c}} + {{a}}",
			expected: []string{"a", "b", "c"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractFormulaReferences(tt.formula)
			assert.Equal(t, len(tt.expected), len(result))

			// Convert to map for order-independent comparison
			expectedMap := make(map[string]bool)
			for _, ref := range tt.expected {
				expectedMap[ref] = true
			}

			for _, ref := range result {
				assert.True(t, expectedMap[ref], "Unexpected reference: %s", ref)
			}
		})
	}
}

func TestExtractWebhookColumns(t *testing.T) {
	tests := []struct {
		name     string
		node     *Node
		expected []string
	}{
		{
			name:     "Nil node",
			node:     nil,
			expected: nil,
		},
		{
			name: "Node without column config",
			node: &Node{
				ID:   "test",
				Type: "datasource",
			},
			expected: nil,
		},
		{
			name: "Node without webhook config",
			node: &Node{
				ID:   "test",
				Type: "datasource",
				ColumnConfig: &ColumnConfig{
					Type: "static",
				},
			},
			expected: nil,
		},
		{
			name: "Webhook with empty body mapping",
			node: &Node{
				ID:   "test",
				Type: "datasource",
				ColumnConfig: &ColumnConfig{
					Type: "webhook",
					Webhook: &WebhookConfig{
						BodyMapping: map[string]interface{}{},
					},
				},
			},
			expected: nil,
		},
		{
			name: "Webhook with single column",
			node: &Node{
				ID:   "test",
				Type: "datasource",
				ColumnConfig: &ColumnConfig{
					Type: "webhook",
					Webhook: &WebhookConfig{
						BodyMapping: map[string]interface{}{
							"email": "$.email",
						},
					},
				},
			},
			expected: []string{"email"},
		},
		{
			name: "Webhook with multiple columns",
			node: &Node{
				ID:   "test",
				Type: "datasource",
				ColumnConfig: &ColumnConfig{
					Type: "webhook",
					Webhook: &WebhookConfig{
						BodyMapping: map[string]interface{}{
							"email":      "$.email",
							"first_name": "$.first_name",
							"last_name":  "$.last_name",
						},
					},
				},
			},
			expected: []string{"email", "first_name", "last_name"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractWebhookColumns(tt.node)

			if tt.expected == nil {
				assert.Nil(t, result)
			} else {
				assert.Equal(t, len(tt.expected), len(result))

				// Convert to map for order-independent comparison
				expectedMap := make(map[string]bool)
				for _, col := range tt.expected {
					expectedMap[col] = true
				}

				for _, col := range result {
					assert.True(t, expectedMap[col], "Unexpected column: %s", col)
				}
			}
		})
	}
}

func TestExtractFormulaReferences_EdgeCases(t *testing.T) {
	t.Run("Nested braces", func(t *testing.T) {
		formula := "{{outer_{{inner}}_field}}"
		result := extractFormulaReferences(formula)
		// Should extract both if they match the pattern
		assert.Greater(t, len(result), 0)
	})

	t.Run("Very long formula", func(t *testing.T) {
		formula := "{{field1}} + {{field2}} + {{field3}} + {{field4}} + {{field5}} + {{field6}}"
		result := extractFormulaReferences(formula)
		assert.Equal(t, 6, len(result))
	})

	t.Run("Formula with spaces in braces", func(t *testing.T) {
		formula := "{{ field1 }}"
		result := extractFormulaReferences(formula)
		// Spaces are not captured by the regex pattern [a-zA-Z0-9_.\[\]-]+
		assert.Equal(t, 0, len(result))
	})

	t.Run("Formula with special characters", func(t *testing.T) {
		formula := "{{field@#$}}"
		result := extractFormulaReferences(formula)
		// Special chars not in allowed set won't match
		assert.Equal(t, 0, len(result))
	})
}

func TestIsValidUUID_EdgeCases(t *testing.T) {
	t.Run("UUID with extra spaces", func(t *testing.T) {
		uuid := " 550e8400-e29b-41d4-a716-446655440000 "
		assert.False(t, isValidUUID(uuid))
	})

	t.Run("UUID with newline", func(t *testing.T) {
		uuid := "550e8400-e29b-41d4-a716-446655440000\n"
		assert.False(t, isValidUUID(uuid))
	})

	t.Run("Two UUIDs concatenated", func(t *testing.T) {
		uuid := "550e8400-e29b-41d4-a716-446655440000550e8400-e29b-41d4-a716-446655440000"
		assert.False(t, isValidUUID(uuid))
	})
}
