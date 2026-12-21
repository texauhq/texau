package utils

import (
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
)

func TestExtractTemplateID(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "valid SQL with UUID",
			input:    "INSERT INTO workflow_templates (id, name) VALUES ('123e4567-e89b-12d3-a456-426614174000', 'Test Template')",
			expected: "123e4567-e89b-12d3-a456-426614174000",
		},
		{
			name:     "valid SQL with different UUID",
			input:    "INSERT INTO workflow_templates (id) VALUES ('550e8400-e29b-41d4-a716-446655440000')",
			expected: "550e8400-e29b-41d4-a716-446655440000",
		},
		{
			name:     "no UUID in SQL",
			input:    "INSERT INTO workflow_templates (name) VALUES ('Test')",
			expected: "",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractTemplateID(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractTemplateName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "valid SQL with name",
			input:    "INSERT INTO workflow_templates (id, name) VALUES ('123e4567-e89b-12d3-a456-426614174000', 'Test Template')",
			expected: "Test Template",
		},
		{
			name:     "no name in SQL",
			input:    "INSERT INTO workflow_templates (id) VALUES ('123e4567-e89b-12d3-a456-426614174000')",
			expected: "",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractTemplateName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractWorkflowInstanceID(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "valid workflow instance SQL",
			input:    "INSERT INTO workflow_instances (id, status) VALUES ('123e4567-e89b-12d3-a456-426614174000', 'active')",
			expected: "123e4567-e89b-12d3-a456-426614174000",
		},
		{
			name:     "no UUID",
			input:    "INSERT INTO workflow_instances (status) VALUES ('active')",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractWorkflowInstanceID(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractTableInstanceID(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "valid table instance SQL",
			input:    "INSERT INTO table_instances (id, name) VALUES ('123e4567-e89b-12d3-a456-426614174000', 'test_table')",
			expected: "123e4567-e89b-12d3-a456-426614174000",
		},
		{
			name:     "no UUID",
			input:    "INSERT INTO table_instances (name) VALUES ('test_table')",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractTableInstanceID(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGenerateTemplateKey(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "complex template name",
			input:    "2-Way CRM Data Enrichment (HubSpot/SFDC)",
			expected: "2-way-crm-data-enrichment-hubspotsfdc",
		},
		{
			name:     "simple name",
			input:    "Simple Template",
			expected: "simple-template",
		},
		{
			name:     "name with special characters",
			input:    "Test@#$%Template!!!",
			expected: "testtemplate",
		},
		{
			name:     "name with multiple spaces",
			input:    "Test   Multiple   Spaces",
			expected: "test-multiple-spaces",
		},
		{
			name:     "name with hyphens",
			input:    "Test---Multiple---Hyphens",
			expected: "test-multiple-hyphens",
		},
		{
			name:     "uppercase name",
			input:    "UPPERCASE TEMPLATE",
			expected: "uppercase-template",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GenerateTemplateKey(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestReplacePlaceholderIDs(t *testing.T) {
	tests := []struct {
		name           string
		sqlContent     string
		organizationID string
		expected       string
	}{
		{
			name:           "replace single placeholder",
			sqlContent:     "INSERT INTO orgs (id) VALUES ('00000000-0000-0000-0000-000000000000')",
			organizationID: "123e4567-e89b-12d3-a456-426614174000",
			expected:       "INSERT INTO orgs (id) VALUES ('123e4567-e89b-12d3-a456-426614174000')",
		},
		{
			name:           "replace multiple placeholders",
			sqlContent:     "INSERT INTO orgs (id, parent_id) VALUES ('00000000-0000-0000-0000-000000000000', '00000000-0000-0000-0000-000000000000')",
			organizationID: "123e4567-e89b-12d3-a456-426614174000",
			expected:       "INSERT INTO orgs (id, parent_id) VALUES ('123e4567-e89b-12d3-a456-426614174000', '123e4567-e89b-12d3-a456-426614174000')",
		},
		{
			name:           "no placeholders",
			sqlContent:     "INSERT INTO orgs (id) VALUES ('550e8400-e29b-41d4-a716-446655440000')",
			organizationID: "123e4567-e89b-12d3-a456-426614174000",
			expected:       "INSERT INTO orgs (id) VALUES ('550e8400-e29b-41d4-a716-446655440000')",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ReplacePlaceholderIDs(tt.sqlContent, tt.organizationID)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRemoveTemplateInsert(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name: "remove workflow_templates insert",
			input: `INSERT INTO workflow_templates (id, name) VALUES ('123e4567-e89b-12d3-a456-426614174000', 'Test');
INSERT INTO workflow_instances (id) VALUES ('456');`,
			expected: `INSERT INTO workflow_instances (id) VALUES ('456');`,
		},
		{
			name: "remove WorkflowTemplate insert with quotes",
			input: `INSERT INTO "WorkflowTemplate" (id, name) VALUES ('123e4567-e89b-12d3-a456-426614174000', 'Test');
INSERT INTO workflow_instances (id) VALUES ('456');`,
			expected: `INSERT INTO workflow_instances (id) VALUES ('456');`,
		},
		{
			name:     "no template insert",
			input:    "INSERT INTO workflow_instances (id) VALUES ('456');",
			expected: "INSERT INTO workflow_instances (id) VALUES ('456');",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := RemoveTemplateInsert(tt.input)
			assert.Contains(t, result, "INSERT INTO workflow_instances")
			assert.NotContains(t, result, "workflow_templates")
		})
	}
}

func TestParseYAMLToJSON(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expected    map[string]interface{}
		expectError bool
	}{
		{
			name:  "valid YAML",
			input: "name: test\nvalue: 123",
			expected: map[string]interface{}{
				"name":  "test",
				"value": 123,
			},
			expectError: false,
		},
		{
			name:        "invalid YAML",
			input:       "name: test\n  invalid: yaml: structure",
			expected:    nil,
			expectError: true,
		},
		{
			name:        "empty YAML",
			input:       "",
			expected:    nil,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseYAMLToJSON(tt.input)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.expected != nil {
					assert.Equal(t, tt.expected["name"], result["name"])
				}
			}
		})
	}
}

func TestMarshalJSON(t *testing.T) {
	tests := []struct {
		name        string
		input       interface{}
		expectError bool
	}{
		{
			name:        "valid map",
			input:       map[string]string{"key": "value"},
			expectError: false,
		},
		{
			name:        "valid struct",
			input:       struct{ Name string }{"test"},
			expectError: false,
		},
		{
			name:        "nil value",
			input:       nil,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := MarshalJSON(tt.input)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

func TestUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name        string
		input       []byte
		expectError bool
	}{
		{
			name:        "valid JSON",
			input:       []byte(`{"key":"value"}`),
			expectError: false,
		},
		{
			name:        "invalid JSON",
			input:       []byte(`{invalid json}`),
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result map[string]interface{}
			err := UnmarshalJSON(tt.input, &result)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestGetStringFromMap(t *testing.T) {
	tests := []struct {
		name         string
		inputMap     map[string]interface{}
		key          string
		defaultValue string
		expected     string
	}{
		{
			name:         "existing string key",
			inputMap:     map[string]interface{}{"name": "test"},
			key:          "name",
			defaultValue: "default",
			expected:     "test",
		},
		{
			name:         "non-existing key",
			inputMap:     map[string]interface{}{"name": "test"},
			key:          "missing",
			defaultValue: "default",
			expected:     "default",
		},
		{
			name:         "nil map",
			inputMap:     nil,
			key:          "name",
			defaultValue: "default",
			expected:     "default",
		},
		{
			name:         "non-string value",
			inputMap:     map[string]interface{}{"count": 123},
			key:          "count",
			defaultValue: "default",
			expected:     "default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetStringFromMap(tt.inputMap, tt.key, tt.defaultValue)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetStringPtrFromMap(t *testing.T) {
	tests := []struct {
		name     string
		inputMap map[string]interface{}
		key      string
		expected *string
	}{
		{
			name:     "existing string key",
			inputMap: map[string]interface{}{"name": "test"},
			key:      "name",
			expected: stringPtr("test"),
		},
		{
			name:     "non-existing key",
			inputMap: map[string]interface{}{"name": "test"},
			key:      "missing",
			expected: nil,
		},
		{
			name:     "nil map",
			inputMap: nil,
			key:      "name",
			expected: nil,
		},
		{
			name:     "empty string",
			inputMap: map[string]interface{}{"name": ""},
			key:      "name",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetStringPtrFromMap(tt.inputMap, tt.key)
			if tt.expected == nil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
				assert.Equal(t, *tt.expected, *result)
			}
		})
	}
}

func TestGetBoolFromMap(t *testing.T) {
	tests := []struct {
		name         string
		inputMap     map[string]interface{}
		key          string
		defaultValue bool
		expected     bool
	}{
		{
			name:         "existing bool key true",
			inputMap:     map[string]interface{}{"enabled": true},
			key:          "enabled",
			defaultValue: false,
			expected:     true,
		},
		{
			name:         "existing bool key false",
			inputMap:     map[string]interface{}{"enabled": false},
			key:          "enabled",
			defaultValue: true,
			expected:     false,
		},
		{
			name:         "non-existing key",
			inputMap:     map[string]interface{}{"enabled": true},
			key:          "missing",
			defaultValue: true,
			expected:     true,
		},
		{
			name:         "nil map",
			inputMap:     nil,
			key:          "enabled",
			defaultValue: false,
			expected:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetBoolFromMap(tt.inputMap, tt.key, tt.defaultValue)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetIntPtrFromMap(t *testing.T) {
	tests := []struct {
		name     string
		inputMap map[string]interface{}
		key      string
		expected *int
	}{
		{
			name:     "existing int key",
			inputMap: map[string]interface{}{"count": 42},
			key:      "count",
			expected: intPtr(42),
		},
		{
			name:     "existing float64 key",
			inputMap: map[string]interface{}{"count": 42.0},
			key:      "count",
			expected: intPtr(42),
		},
		{
			name:     "non-existing key",
			inputMap: map[string]interface{}{"count": 42},
			key:      "missing",
			expected: nil,
		},
		{
			name:     "nil map",
			inputMap: nil,
			key:      "count",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetIntPtrFromMap(tt.inputMap, tt.key)
			if tt.expected == nil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
				assert.Equal(t, *tt.expected, *result)
			}
		})
	}
}

func TestGetStringArrayFromMap(t *testing.T) {
	tests := []struct {
		name     string
		inputMap map[string]interface{}
		key      string
		expected pq.StringArray
	}{
		{
			name:     "existing array",
			inputMap: map[string]interface{}{"tags": []interface{}{"tag1", "tag2", "tag3"}},
			key:      "tags",
			expected: pq.StringArray{"tag1", "tag2", "tag3"},
		},
		{
			name:     "non-existing key",
			inputMap: map[string]interface{}{"tags": []interface{}{"tag1"}},
			key:      "missing",
			expected: pq.StringArray{},
		},
		{
			name:     "nil map",
			inputMap: nil,
			key:      "tags",
			expected: pq.StringArray{},
		},
		{
			name:     "empty array",
			inputMap: map[string]interface{}{"tags": []interface{}{}},
			key:      "tags",
			expected: pq.StringArray{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetStringArrayFromMap(tt.inputMap, tt.key)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetFloatFromMap(t *testing.T) {
	tests := []struct {
		name         string
		inputMap     map[string]interface{}
		key          string
		defaultValue float64
		expected     float64
	}{
		{
			name:         "existing float key",
			inputMap:     map[string]interface{}{"price": 19.99},
			key:          "price",
			defaultValue: 0.0,
			expected:     19.99,
		},
		{
			name:         "existing int key",
			inputMap:     map[string]interface{}{"price": 20},
			key:          "price",
			defaultValue: 0.0,
			expected:     20.0,
		},
		{
			name:         "non-existing key",
			inputMap:     map[string]interface{}{"price": 19.99},
			key:          "missing",
			defaultValue: 10.0,
			expected:     10.0,
		},
		{
			name:         "nil map",
			inputMap:     nil,
			key:          "price",
			defaultValue: 5.0,
			expected:     5.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetFloatFromMap(tt.inputMap, tt.key, tt.defaultValue)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetIntFromMap(t *testing.T) {
	tests := []struct {
		name         string
		inputMap     map[string]interface{}
		key          string
		defaultValue int
		expected     int
	}{
		{
			name:         "existing int key",
			inputMap:     map[string]interface{}{"count": 42},
			key:          "count",
			defaultValue: 0,
			expected:     42,
		},
		{
			name:         "existing float key",
			inputMap:     map[string]interface{}{"count": 42.0},
			key:          "count",
			defaultValue: 0,
			expected:     42,
		},
		{
			name:         "non-existing key",
			inputMap:     map[string]interface{}{"count": 42},
			key:          "missing",
			defaultValue: 10,
			expected:     10,
		},
		{
			name:         "nil map",
			inputMap:     nil,
			key:          "count",
			defaultValue: 5,
			expected:     5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetIntFromMap(tt.inputMap, tt.key, tt.defaultValue)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Helper functions
func stringPtr(s string) *string {
	return &s
}

func intPtr(i int) *int {
	return &i
}
