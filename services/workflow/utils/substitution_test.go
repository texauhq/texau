package utils

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// MockDataManager is a simple mock for testing
type MockDataManager struct {
	data           map[string]*entities.CellData
	crossTableData map[string]*entities.CellData // key: "tableInstanceId:columnId:rowIndex"
}

func (m *MockDataManager) GetCell(ctx context.Context, rowID string, columnID string) (*entities.CellData, error) {
	if m.data == nil {
		return nil, nil
	}
	if cell, ok := m.data[columnID]; ok {
		return cell, nil
	}
	return nil, nil
}

func (m *MockDataManager) GetCellByTableAndColumn(ctx context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error) {
	if m.crossTableData == nil {
		return nil, nil
	}
	key := tableInstanceID + ":" + columnID + ":" + fmt.Sprintf("%d", rowIndex)
	if cell, ok := m.crossTableData[key]; ok {
		return cell, nil
	}
	return nil, nil
}

func (m *MockDataManager) LookupCellByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error) {
	return nil, nil
}

func (m *MockDataManager) LookupCountByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error) {
	return 0, nil
}

func TestResolveValue_ColumnIDMode(t *testing.T) {
	tests := []struct {
		name     string
		varName  string
		req      *ExecutionRequest
		opts     SubstitutionOptions
		expected string
		found    bool
	}{
		{
			name:    "nil request returns not found",
			varName: "test",
			req:     nil,
			opts:    SubstitutionOptions{},
			found:   false,
		},
		{
			name:    "resolve from InputMapping with columnId mode",
			varName: "email",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"email": "col-uuid-123",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					"col-uuid-123": {Value: "test@example.com"},
				},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			expected: "test@example.com",
			found:    true,
		},
		{
			name:    "resolve from ColumnMapping fallback",
			varName: "email",
			req: &ExecutionRequest{
				ColumnMapping: map[string]string{
					"email": "col-uuid-456",
				},
				CellData: map[string]*entities.CellData{
					"col-uuid-456": {Value: "fallback@example.com"},
				},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			expected: "fallback@example.com",
			found:    true,
		},
		{
			name:    "resolve from CellData using varName as UUID",
			varName: "col-uuid-789",
			req: &ExecutionRequest{
				CellData: map[string]*entities.CellData{
					"col-uuid-789": {Value: "direct@example.com"},
				},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			expected: "direct@example.com",
			found:    true,
		},
		{
			name:    "resolve from DataManager when not in CellData",
			varName: "email",
			req: &ExecutionRequest{
				RowId: "row-123",
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"email": "col-uuid-db",
						},
					},
				},
				CellData: map[string]*entities.CellData{},
				DataManager: &MockDataManager{
					data: map[string]*entities.CellData{
						"col-uuid-db": {Value: "fromdb@example.com"},
					},
				},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			expected: "fromdb@example.com",
			found:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, found := resolveValue(tt.varName, tt.req, tt.opts)
			assert.Equal(t, tt.found, found)
			if tt.found {
				assert.Equal(t, tt.expected, value)
			}
		})
	}
}

func TestResolveValue_DirectMode(t *testing.T) {
	tests := []struct {
		name     string
		varName  string
		req      *ExecutionRequest
		opts     SubstitutionOptions
		expected string
		found    bool
	}{
		{
			name:    "direct mode uses InputMapping value directly",
			varName: "apiKey",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"apiKey": "sk-test-12345",
						},
					},
				},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expected: "sk-test-12345",
			found:    true,
		},
		{
			name:    "direct mode with transforms returns raw value (transforms applied in SubstituteString)",
			varName: "text",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"text": "hello world",
						},
					},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
				TransformMap: map[string][]interface{}{
					"text": {
						map[string]interface{}{"function": "UPPER"},
					},
				},
			},
			expected: "hello world",
			found:    true,
		},
		{
			name:    "direct mode empty string remains resolved",
			varName: "phone",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"phone": "",
						},
					},
				},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expected: "",
			found:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, found := resolveValue(tt.varName, tt.req, tt.opts)
			assert.Equal(t, tt.found, found)
			if tt.found {
				assert.Equal(t, tt.expected, value)
			}
		})
	}
}

func TestResolveValue_FieldModeOverride(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"email":  "col-email",
					"apiKey": "sk-12345",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-email": {Value: "test@example.com"},
		},
	}

	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeDirect, // Global default
		FieldInputMappingMode: map[string]string{
			"email": InputMappingModeColumnID, // Override email to use columnId mode
		},
	}

	// email should use columnId mode (from CellData)
	value, found := resolveValue("email", req, opts)
	assert.True(t, found)
	assert.Equal(t, "test@example.com", value)

	// apiKey should use direct mode (from InputMapping directly)
	value, found = resolveValue("apiKey", req, opts)
	assert.True(t, found)
	assert.Equal(t, "sk-12345", value)
}

func TestBuildFieldInputMappingModes(t *testing.T) {
	tests := []struct {
		name     string
		schema   string
		expected map[string]string
	}{
		{
			name:     "empty schema",
			schema:   "",
			expected: map[string]string{},
		},
		{
			name:     "invalid schema json",
			schema:   "{not json",
			expected: map[string]string{},
		},
		{
			name:     "input_type direct is direct",
			schema:   `[{"name":"limit","type":"number","input_type":"direct"}]`,
			expected: map[string]string{"limit": InputMappingModeDirect},
		},
		{
			name:     "input_type column falls back to caller default",
			schema:   `[{"name":"query","type":"string","input_type":"column"}]`,
			expected: map[string]string{},
		},
		{
			name:     "omitted input_type falls back to caller default",
			schema:   `[{"name":"query","type":"string"}]`,
			expected: map[string]string{},
		},
		{
			name:     "select and dynamic_select stay direct without input_type",
			schema:   `[{"name":"status","type":"select"},{"name":"campaignId","type":"dynamic_select"}]`,
			expected: map[string]string{"status": InputMappingModeDirect, "campaignId": InputMappingModeDirect},
		},
		{
			name: "mixed schema marks only direct fields",
			schema: `[{"name":"limit","type":"number","input_type":"direct"},
			          {"name":"email","type":"string"},
			          {"name":"status","type":"select"}]`,
			expected: map[string]string{"limit": InputMappingModeDirect, "status": InputMappingModeDirect},
		},
		{
			name:     "param without a name is skipped",
			schema:   `[{"type":"number","input_type":"direct"}]`,
			expected: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, BuildFieldInputMappingModes(tt.schema))
		})
	}
}

// A processor action can mix both input styles: a literal typed into a direct field
// and a column reference mapped into a normal field.
func TestResolveValue_ProcessorMixedDirectAndColumnFields(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"limit": "25",
					"email": "col-email",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-email": {Value: "test@example.com"},
		},
	}

	schema := `[{"name":"limit","type":"number","input_type":"direct"},
	            {"name":"email","type":"string"}]`
	opts := SubstitutionOptions{
		InputMappingMode:      InputMappingModeColumnID, // processor default
		FieldInputMappingMode: BuildFieldInputMappingModes(schema),
	}

	// limit is declared direct, so the literal is used as-is instead of being
	// looked up as a column ID (which is what used to fail).
	value, found := resolveValue("limit", req, opts)
	assert.True(t, found)
	assert.Equal(t, "25", value)

	// email keeps the processor default and still resolves through CellData.
	value, found = resolveValue("email", req, opts)
	assert.True(t, found)
	assert.Equal(t, "test@example.com", value)
}

func TestSubstituteString(t *testing.T) {
	tests := []struct {
		name                string
		template            string
		req                 *ExecutionRequest
		opts                SubstitutionOptions
		expectedResult      string
		expectedAllReplaced bool
		expectedErrors      []string
	}{
		{
			name:     "simple substitution",
			template: "Hello {{name}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"name": "John Doe",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "Hello John Doe",
			expectedAllReplaced: true,
		},
		{
			name:     "multiple substitutions",
			template: "{{first}} {{last}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"first": "John",
							"last":  "Doe",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "John Doe",
			expectedAllReplaced: true,
		},
		{
			name:     "missing variable not replaced",
			template: "Hello {{name}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "Hello {{name}}",
			expectedAllReplaced: false,
		},
		{
			name:     "with validation error",
			template: "{{apiKey}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"apiKey": "",
						},
					},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
				Validator: func(varName, value string, found bool) []string {
					if value == "" {
						return []string{varName + " is required"}
					}
					return nil
				},
			},
			expectedResult:      "",
			expectedAllReplaced: true,
			expectedErrors:      []string{"apiKey is required"},
		},
		{
			name:     "whitespace handling in variable names",
			template: "Value: {{ name }}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"name": "test",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "Value: test",
			expectedAllReplaced: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, res := SubstituteString(tt.template, tt.req, tt.opts)
			assert.Equal(t, tt.expectedResult, result)
			assert.Equal(t, tt.expectedAllReplaced, res.AllReplaced)
			assert.Equal(t, tt.expectedErrors, res.ValidationErrors)
		})
	}
}

// TestSubstituteString_TransformAfterValidation verifies that the validator receives the raw
// input value and the final substituted string contains the transformed value.
// This guards against regressions in the validation → transform ordering introduced when
// transforms were moved out of resolveValue() and into SubstituteString().
func TestSubstituteString_TransformAfterValidation(t *testing.T) {
	var validatorReceivedValue string

	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"email": "USER@EXAMPLE.COM",
				},
			},
		},
	}
	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeDirect,
		TransformMap: map[string][]interface{}{
			"email": {map[string]interface{}{"function": "LOWER"}},
		},
		Validator: func(varName, value string, found bool) []string {
			validatorReceivedValue = value
			return nil
		},
	}

	result, res := SubstituteString("{{email}}", req, opts)

	// Validator must have seen the raw value, not the transformed one
	assert.Equal(t, "USER@EXAMPLE.COM", validatorReceivedValue, "validator should receive raw value before transform")
	// Final substitution must use the transformed value
	assert.Equal(t, "user@example.com", result, "substituted string should use transformed value")
	assert.True(t, res.AllReplaced)
	assert.Empty(t, res.ValidationErrors)
}

func TestSubstituteMap(t *testing.T) {
	tests := []struct {
		name                string
		input               map[string]interface{}
		req                 *ExecutionRequest
		opts                SubstitutionOptions
		expectedKeys        []string
		expectedAllReplaced bool
	}{
		{
			name: "simple map substitution",
			input: map[string]interface{}{
				"name":  "{{name}}",
				"email": "{{email}}",
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"name":  "John Doe",
							"email": "john@example.com",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedKeys:        []string{"name", "email"},
			expectedAllReplaced: true,
		},
		{
			name: "nested map substitution",
			input: map[string]interface{}{
				"user": map[string]interface{}{
					"name": "{{name}}",
					"age":  "30",
				},
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"name": "Jane",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedKeys:        []string{"user"},
			expectedAllReplaced: true,
		},
		{
			name: "array in map",
			input: map[string]interface{}{
				"items": []interface{}{
					"{{item1}}",
					"{{item2}}",
				},
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"item1": "apple",
							"item2": "banana",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedKeys:        []string{"items"},
			expectedAllReplaced: true,
		},
		{
			name: "optional fields - empty optional field omitted",
			input: map[string]interface{}{
				"required": "{{required}}",
				"optional": "{{optional}}",
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"required": "value",
						},
					},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
				OptionalFields:   map[string]bool{"optional": true},
			},
			expectedKeys:        []string{"required"},
			expectedAllReplaced: false, // AllReplaced is false because optional placeholder wasn't replaced
		},
		{
			name: "optional fields - nil optional field omitted",
			input: map[string]interface{}{
				"required": "{{required}}",
				"optional": nil,
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"required": "value",
						},
					},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
				OptionalFields:   map[string]bool{"optional": true},
			},
			expectedKeys:        []string{"required"},
			expectedAllReplaced: true,
		},
		{
			name: "missing values without optional fields",
			input: map[string]interface{}{
				"found":   "{{found}}",
				"missing": "{{missing}}",
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"found": "value",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedKeys:        []string{"found"},
			expectedAllReplaced: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, res := SubstituteMap(tt.input, tt.req, tt.opts)
			assert.Equal(t, tt.expectedAllReplaced, res.AllReplaced)

			// Check that expected keys are present
			resultKeys := make([]string, 0, len(result))
			for k := range result {
				resultKeys = append(resultKeys, k)
			}
			assert.ElementsMatch(t, tt.expectedKeys, resultKeys)
		})
	}
}

func TestSubstituteArray(t *testing.T) {
	tests := []struct {
		name                string
		input               []interface{}
		req                 *ExecutionRequest
		opts                SubstitutionOptions
		expectedLength      int
		expectedAllReplaced bool
	}{
		{
			name: "simple array substitution",
			input: []interface{}{
				"{{item1}}",
				"{{item2}}",
				"{{item3}}",
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"item1": "one",
							"item2": "two",
							"item3": "three",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedLength:      3,
			expectedAllReplaced: true,
		},
		{
			name: "nested maps in array",
			input: []interface{}{
				map[string]interface{}{
					"name": "{{name1}}",
				},
				map[string]interface{}{
					"name": "{{name2}}",
				},
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"name1": "Alice",
							"name2": "Bob",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedLength:      2,
			expectedAllReplaced: true,
		},
		{
			name: "missing value without optional fields",
			input: []interface{}{
				"{{found}}",
				"{{missing}}",
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"found": "value",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedLength:      1,
			expectedAllReplaced: false,
		},
		{
			name: "missing value with optional fields",
			input: []interface{}{
				"{{found}}",
				"{{missing}}",
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"found": "value",
						},
					},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
				OptionalFields:   map[string]bool{"missing": true},
			},
			expectedLength:      1,
			expectedAllReplaced: false,
		},
		{
			name: "nested arrays",
			input: []interface{}{
				[]interface{}{
					"{{nested1}}",
					"{{nested2}}",
				},
			},
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"nested1": "a",
							"nested2": "b",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedLength:      1,
			expectedAllReplaced: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, res := SubstituteArray(tt.input, tt.req, tt.opts)
			assert.Equal(t, tt.expectedLength, len(result))
			assert.Equal(t, tt.expectedAllReplaced, res.AllReplaced)
		})
	}
}

func TestHasUnreplacedOptionalPlaceholders(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		optionalFields map[string]bool
		expectedResult bool
	}{
		{
			name:           "no placeholders",
			input:          "just plain text",
			optionalFields: map[string]bool{"optional": true},
			expectedResult: false,
		},
		{
			name:           "placeholder but not optional",
			input:          "{{required}}",
			optionalFields: map[string]bool{"optional": true},
			expectedResult: false,
		},
		{
			name:           "optional placeholder present",
			input:          "{{optional}}",
			optionalFields: map[string]bool{"optional": true},
			expectedResult: true,
		},
		{
			name:           "multiple placeholders with optional",
			input:          "{{required}} and {{optional}}",
			optionalFields: map[string]bool{"optional": true},
			expectedResult: true,
		},
		{
			name:           "nil optional fields",
			input:          "{{anything}}",
			optionalFields: nil,
			expectedResult: false,
		},
		{
			name:           "whitespace in placeholder",
			input:          "{{ optional }}",
			optionalFields: map[string]bool{"optional": true},
			expectedResult: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := hasUnreplacedOptionalPlaceholders(tt.input, tt.optionalFields)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestBuildTransformMapFromSchema(t *testing.T) {
	tests := []struct {
		name           string
		schemaJSON     string
		expectedResult map[string][]interface{}
	}{
		{
			name:           "empty schema returns nil",
			schemaJSON:     "",
			expectedResult: nil,
		},
		{
			name:           "invalid JSON returns nil",
			schemaJSON:     "invalid json",
			expectedResult: nil,
		},
		{
			name: "valid schema with transforms",
			schemaJSON: `[
				{"name": "email", "transform": [{"function": "LOWER"}]},
				{"name": "name", "transform": [{"function": "UPPER"}]}
			]`,
			expectedResult: map[string][]interface{}{
				"email": {map[string]interface{}{"function": "LOWER"}},
				"name":  {map[string]interface{}{"function": "UPPER"}},
			},
		},
		{
			name: "schema with mixed transforms and non-transforms",
			schemaJSON: `[
				{"name": "email", "transform": [{"function": "LOWER"}]},
				{"name": "id"},
				{"name": "name", "transform": [{"function": "UPPER"}]}
			]`,
			expectedResult: map[string][]interface{}{
				"email": {map[string]interface{}{"function": "LOWER"}},
				"name":  {map[string]interface{}{"function": "UPPER"}},
			},
		},
		{
			name: "schema with empty transforms",
			schemaJSON: `[
				{"name": "email", "transform": []},
				{"name": "name", "transform": [{"function": "UPPER"}]}
			]`,
			expectedResult: map[string][]interface{}{
				"name": {map[string]interface{}{"function": "UPPER"}},
			},
		},
		{
			name: "schema with missing name",
			schemaJSON: `[
				{"transform": [{"function": "LOWER"}]},
				{"name": "name", "transform": [{"function": "UPPER"}]}
			]`,
			expectedResult: map[string][]interface{}{
				"name": {map[string]interface{}{"function": "UPPER"}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := BuildTransformMapFromSchema(tt.schemaJSON, nil, nil)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestBuildTransformMapFromSchema_WithLogger(t *testing.T) {
	// Test with logger to ensure it doesn't panic
	config := &entities.Config{LogLevel: "info"}
	logger := clients.NewLogger(config)
	ctx := context.Background()

	// Invalid JSON should log warning but not panic
	result := BuildTransformMapFromSchema("invalid json", logger, ctx)
	assert.Nil(t, result)

	// Valid JSON should work fine
	schemaJSON := `[{"name": "test", "transform": [{"function": "UPPER"}]}]`
	result = BuildTransformMapFromSchema(schemaJSON, logger, ctx)
	assert.NotNil(t, result)
	assert.Contains(t, result, "test")
}

// Integration tests for complex scenarios
func TestSubstituteMap_Integration(t *testing.T) {
	// Test a complex nested structure with mixed types
	input := map[string]interface{}{
		"apiKey": "{{apiKey}}",
		"user": map[string]interface{}{
			"name":  "{{userName}}",
			"email": "{{userEmail}}",
		},
		"tags": []interface{}{
			"{{tag1}}",
			"{{tag2}}",
		},
		"metadata": map[string]interface{}{
			"count":  42,
			"active": true,
		},
	}

	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"apiKey":    "sk-12345",
					"userName":  "John Doe",
					"userEmail": "john@example.com",
					"tag1":      "important",
					"tag2":      "customer",
				},
			},
		},
	}

	opts := SubstitutionOptions{InputMappingMode: InputMappingModeDirect}
	result, res := SubstituteMap(input, req, opts)

	assert.True(t, res.AllReplaced)
	assert.Equal(t, "sk-12345", result["apiKey"])
	assert.Equal(t, 4, len(result))
}

func TestSubstituteString_EdgeCases(t *testing.T) {
	tests := []struct {
		name           string
		template       string
		req            *ExecutionRequest
		opts           SubstitutionOptions
		expectedResult string
	}{
		{
			name:           "empty template",
			template:       "",
			req:            &ExecutionRequest{},
			opts:           SubstitutionOptions{},
			expectedResult: "",
		},
		{
			name:           "no placeholders",
			template:       "plain text",
			req:            &ExecutionRequest{},
			opts:           SubstitutionOptions{},
			expectedResult: "plain text",
		},
		{
			name:     "consecutive placeholders",
			template: "{{a}}{{b}}{{c}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"a": "1",
							"b": "2",
							"c": "3",
						},
					},
				},
			},
			opts:           SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult: "123",
		},
		{
			name:     "placeholder with special chars in value",
			template: "Value: {{value}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"value": "test with $pecial ch@rs",
						},
					},
				},
			},
			opts:           SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult: "Value: test with $pecial ch@rs",
		},
		{
			name:     "malformed placeholder - missing closing brace",
			template: "{{value",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"value": "test",
						},
					},
				},
			},
			opts:           SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult: "{{value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, _ := SubstituteString(tt.template, tt.req, tt.opts)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestResolveValue_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		varName  string
		req      *ExecutionRequest
		opts     SubstitutionOptions
		expected string
		found    bool
	}{
		{
			name:    "empty varName found in InputMapping",
			varName: "",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"": "value",
						},
					},
				},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expected: "value",
			found:    true,
		},
		{
			name:    "whitespace only varName trimmed to empty",
			varName: "   ",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"something": "value",
						},
					},
				},
			},
			opts:  SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			found: false,
		},
		{
			name:    "nil CellData with columnId mode",
			varName: "test",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"test": "col-uuid",
						},
					},
				},
				CellData: nil,
			},
			opts:  SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			found: false,
		},
		{
			name:    "nil value in CellData",
			varName: "test",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"test": "col-123",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					"col-123": nil,
				},
			},
			opts:  SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			found: false,
		},
		{
			name:    "cell exists but value is nil",
			varName: "test",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"test": "col-123",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					"col-123": {Value: nil},
				},
			},
			opts:  SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			found: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, found := resolveValue(tt.varName, tt.req, tt.opts)
			assert.Equal(t, tt.found, found)
			if tt.found {
				assert.Equal(t, tt.expected, value)
			}
		})
	}
}

func TestPruneNilAndEmpty(t *testing.T) {
	input := map[string]interface{}{
		"name":         "John",
		"phone":        "",
		"nickname":     "<nil>",
		"empty_marker": "null",
		"age":          0,
		"active":       false,
		"meta": map[string]interface{}{
			"optional": "",
			"valid":    "x",
		},
		"items": []interface{}{
			"",
			"value",
			map[string]interface{}{"drop": ""},
			map[string]interface{}{"keep": "ok"},
			nil,
		},
	}

	pruned := PruneNilAndEmpty(input)
	result, ok := pruned.(map[string]interface{})
	assert.True(t, ok)

	assert.Equal(t, "John", result["name"])
	assert.Equal(t, 0, result["age"])
	assert.Equal(t, false, result["active"])
	assert.NotContains(t, result, "phone")
	assert.NotContains(t, result, "nickname")
	assert.NotContains(t, result, "empty_marker")

	meta, ok := result["meta"].(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, "x", meta["valid"])
	assert.NotContains(t, meta, "optional")

	items, ok := result["items"].([]interface{})
	assert.True(t, ok)
	assert.Len(t, items, 2)
	assert.Equal(t, "value", items[0])
	assert.Equal(t, map[string]interface{}{"keep": "ok"}, items[1])
}

func TestPruneNilAndEmpty_AllRemovedReturnsNil(t *testing.T) {
	input := map[string]interface{}{
		"phone":    "",
		"metadata": map[string]interface{}{"x": ""},
		"items":    []interface{}{nil, ""},
	}

	assert.Nil(t, PruneNilAndEmpty(input))
}

func TestResolveInputsForSchema(t *testing.T) {
	schema := &ValidationSchema{params: map[string]ParamInfo{
		"currency": {Optional: true},
		"value":    {Optional: true, Depends: []string{"currency"}},
	}}

	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"currency": "USD",
					"value":    "1500",
				},
			},
		},
	}

	resolved := ResolveInputsForSchema(schema, req, SubstitutionOptions{InputMappingMode: InputMappingModeDirect})
	assert.NotNil(t, resolved)
	assert.Equal(t, "USD", resolved["currency"].Value)
	assert.True(t, resolved["currency"].Found)
	assert.Equal(t, "1500", resolved["value"].Value)
	assert.True(t, resolved["value"].Found)
}

// Test that constants are properly defined
func TestConstants(t *testing.T) {
	assert.Equal(t, "columnId", InputMappingModeColumnID)
	assert.Equal(t, "direct", InputMappingModeDirect)
}

func TestSubstituteString_OptionalPlaceholders(t *testing.T) {
	tests := []struct {
		name                string
		template            string
		req                 *ExecutionRequest
		opts                SubstitutionOptions
		expectedResult      string
		expectedAllReplaced bool
		expectedErrors      []string
	}{
		{
			name:     "optional present - replaces with value",
			template: "Company: {{company?}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"company": "Acme Corp",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "Company: Acme Corp",
			expectedAllReplaced: true,
		},
		{
			name:     "optional missing - replaces with empty string, AllReplaced stays true",
			template: "Name: {{name}}, Company: {{company?}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"name": "Alice",
							// "company" intentionally absent
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "Name: Alice, Company: ",
			expectedAllReplaced: true,
		},
		{
			name:     "required missing - AllReplaced false",
			template: "{{required}} {{optional?}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							// neither key present
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "{{required}} ",
			expectedAllReplaced: false,
		},
		{
			name:     "multiple optionals all missing - AllReplaced stays true",
			template: "{{a?}} {{b?}} {{c?}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "  ",
			expectedAllReplaced: true,
		},
		{
			name:     "multiple optionals mixed present and missing",
			template: "{{a?}}-{{b?}}-{{c?}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"a": "alpha",
							"c": "gamma",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "alpha--gamma",
			expectedAllReplaced: true,
		},
		{
			name:     "optional with validator - validator receives stripped varName",
			template: "{{website?}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"website": "https://example.com",
						},
					},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
				Validator: func(varName, value string, found bool) []string {
					// varName must not include the ? suffix
					if varName != "website" {
						return []string{"unexpected varName: " + varName}
					}
					return nil
				},
			},
			expectedResult:      "https://example.com",
			expectedAllReplaced: true,
			expectedErrors:      nil,
		},
		{
			name:     "optional with internal whitespace - {{ foo ? }} normalized to foo",
			template: "Value: {{ company ? }}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"company": "Acme Corp",
						},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "Value: Acme Corp",
			expectedAllReplaced: true,
		},
		{
			name:     "optional missing with internal whitespace - empty string, AllReplaced stays true",
			template: "{{ missing ? }}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{},
					},
				},
			},
			opts:                SubstitutionOptions{InputMappingMode: InputMappingModeDirect},
			expectedResult:      "",
			expectedAllReplaced: true,
		},
		{
			name:     "optional missing with validator - validator called with found=false",
			template: "{{website?}}",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{},
					},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
				Validator: func(varName, value string, found bool) []string {
					// Validator must be called even for optional-missing placeholders
					if !found {
						return []string{"not_found:" + varName}
					}
					return nil
				},
			},
			expectedResult:      "",
			expectedAllReplaced: true,
			expectedErrors:      []string{"not_found:website"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, res := SubstituteString(tt.template, tt.req, tt.opts)
			assert.Equal(t, tt.expectedResult, result)
			assert.Equal(t, tt.expectedAllReplaced, res.AllReplaced)
			assert.Equal(t, tt.expectedErrors, res.ValidationErrors)
		})
	}
}

func TestSubstituteMap_OptionalPlaceholderSuffix(t *testing.T) {
	// Verify that {{key?}} in a map value is substituted correctly.
	// Note: checkSingleVariable returns the inner content verbatim (e.g. "score?"),
	// so tryConvertType receives "score?" not "score" and VariableTypes["score"] won't
	// match — type conversion does not apply to optional-suffixed single-variable fields.
	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"score": "42",
					// "label" intentionally absent to test optional-missing path
				},
			},
		},
	}

	input := map[string]interface{}{
		"score": "{{score?}}",
		"label": "{{label?}}",
	}

	opts := SubstitutionOptions{InputMappingMode: InputMappingModeDirect}

	result, res := SubstituteMap(input, req, opts)

	assert.True(t, res.AllReplaced, "AllReplaced must be true: both placeholders are fully resolved")
	// "score" present → substituted to "42" (string; type coercion bypassed because varName="score?")
	assert.Equal(t, "42", result["score"])
	// "label" missing → optional, substituted to ""; key is still emitted with empty string value
	assert.Equal(t, "", result["label"])
}

// ==================== Cross-Table Reference Tests ====================

func TestParseCrossTableRef(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantOK  bool
		wantRef CrossTableRef
	}{
		{
			name:   "plain column ID is not a cross-table ref",
			raw:    "col-uuid-123",
			wantOK: false,
		},
		{
			name:   "empty string",
			raw:    "",
			wantOK: false,
		},
		{
			name:   "valid cross-table ref",
			raw:    `{"tableInstanceId":"tbl-uuid-abc","columnId":"col-uuid-456"}`,
			wantOK: true,
			wantRef: CrossTableRef{
				TableInstanceID: "tbl-uuid-abc",
				ColumnID:        "col-uuid-456",
			},
		},
		{
			name:   "object without tableInstanceId is not cross-table",
			raw:    `{"columnId":"col-uuid-456"}`,
			wantOK: false,
		},
		{
			name:   "malformed JSON",
			raw:    `{invalid}`,
			wantOK: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, ok := ParseCrossTableRef(tt.raw)
			assert.Equal(t, tt.wantOK, ok)
			if tt.wantOK {
				assert.Equal(t, tt.wantRef, ref)
			}
		})
	}
}

func TestResolveValue_CrossTableRef(t *testing.T) {
	crossTableData := map[string]*entities.CellData{
		"tbl-other:col-email:0": {Value: "cross@example.com"},
		"tbl-other:col-email:1": {Value: "cross2@example.com"},
	}

	tests := []struct {
		name     string
		varName  string
		req      *ExecutionRequest
		opts     SubstitutionOptions
		expected string
		found    bool
	}{
		{
			name:    "cross-table ref resolves via DataManager",
			varName: "email",
			req: &ExecutionRequest{
				TableID:  "tbl-run",
				RowIndex: 0,
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"email": `{"tableInstanceId":"tbl-other","columnId":"col-email"}`,
						},
					},
				},
				DataManager: &MockDataManager{crossTableData: crossTableData},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			expected: "cross@example.com",
			found:    true,
		},
		{
			name:    "cross-table ref with row index 1",
			varName: "email",
			req: &ExecutionRequest{
				TableID:  "tbl-run",
				RowIndex: 1,
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"email": `{"tableInstanceId":"tbl-other","columnId":"col-email"}`,
						},
					},
				},
				DataManager: &MockDataManager{crossTableData: crossTableData},
			},
			opts:     SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			expected: "cross2@example.com",
			found:    true,
		},
		{
			name:    "cross-table ref with nil DataManager returns not found",
			varName: "email",
			req: &ExecutionRequest{
				TableID:  "tbl-run",
				RowIndex: 0,
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"email": `{"tableInstanceId":"tbl-other","columnId":"col-email"}`,
						},
					},
				},
			},
			opts:  SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			found: false,
		},
		{
			name:    "cross-table ref with missing cell returns not found",
			varName: "email",
			req: &ExecutionRequest{
				TableID:  "tbl-run",
				RowIndex: 99, // no data at this index
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"email": `{"tableInstanceId":"tbl-other","columnId":"col-email"}`,
						},
					},
				},
				DataManager: &MockDataManager{crossTableData: crossTableData},
			},
			opts:  SubstitutionOptions{InputMappingMode: InputMappingModeColumnID},
			found: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, found := resolveValue(tt.varName, tt.req, tt.opts)
			assert.Equal(t, tt.found, found)
			if tt.found {
				assert.Equal(t, tt.expected, value)
			}
		})
	}
}

func TestResolveValue_CrossTableCaching(t *testing.T) {
	callCount := 0
	crossTableData := map[string]*entities.CellData{
		"tbl-other:col-email:0": {Value: "cached@example.com"},
	}
	dm := &MockDataManager{crossTableData: crossTableData}
	// Wrap to count calls
	countingDM := &countingDataManager{inner: dm, callCount: &callCount}

	req := &ExecutionRequest{
		TableID:  "tbl-run",
		RowIndex: 0,
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"email": `{"tableInstanceId":"tbl-other","columnId":"col-email"}`,
					"name":  `{"tableInstanceId":"tbl-other","columnId":"col-email"}`,
				},
			},
		},
		DataManager: countingDM,
	}
	opts := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID}

	// First call fetches from DataManager
	val1, found1 := resolveValue("email", req, opts)
	assert.True(t, found1)
	assert.Equal(t, "cached@example.com", val1)
	assert.Equal(t, 1, *countingDM.callCount)

	// Second call with same cross-table ref should use cache
	val2, found2 := resolveValue("name", req, opts)
	assert.True(t, found2)
	assert.Equal(t, "cached@example.com", val2)
	// Should NOT have made another DB call (cached)
	assert.Equal(t, 1, *countingDM.callCount)
}

// countingDataManager wraps MockDataManager and counts GetCellByTableAndColumn calls
type countingDataManager struct {
	inner     *MockDataManager
	callCount *int
}

func (c *countingDataManager) GetCell(ctx context.Context, rowID string, columnID string) (*entities.CellData, error) {
	return c.inner.GetCell(ctx, rowID, columnID)
}

func (c *countingDataManager) GetCellByTableAndColumn(ctx context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error) {
	*c.callCount++
	return c.inner.GetCellByTableAndColumn(ctx, sourceTableID, tableInstanceID, columnID, rowIndex)
}

func (c *countingDataManager) LookupCellByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error) {
	return c.inner.LookupCellByKey(ctx, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID)
}

func (c *countingDataManager) LookupCountByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error) {
	return c.inner.LookupCountByKey(ctx, sourceTableID, targetTableID, matchColumnID, searchValue)
}

func TestResolveValue_BackwardCompatibility(t *testing.T) {
	// Old format: plain column UUID as input_mapping value
	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"email": "col-uuid-old",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-uuid-old": {Value: "old-format@example.com"},
		},
	}
	opts := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID}

	value, found := resolveValue("email", req, opts)
	assert.True(t, found)
	assert.Equal(t, "old-format@example.com", value)
}

func TestSubstituteString_CrossTableRef(t *testing.T) {
	crossTableData := map[string]*entities.CellData{
		"tbl-b:col-name:0": {Value: "Alice"},
	}

	req := &ExecutionRequest{
		TableID:  "tbl-run",
		RowIndex: 0,
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"full_name": `{"tableInstanceId":"tbl-b","columnId":"col-name"}`,
					"greeting":  "Hello",
				},
			},
		},
		DataManager: &MockDataManager{crossTableData: crossTableData},
	}

	// Mix of cross-table and direct mode
	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeDirect,
		FieldInputMappingMode: map[string]string{
			"full_name": InputMappingModeColumnID,
		},
	}

	result, res := SubstituteString("{{greeting}} {{full_name}}", req, opts)
	assert.True(t, res.AllReplaced)
	assert.Equal(t, "Hello Alice", result)
}

func TestResolveValue_CrossTableWithContext(t *testing.T) {
	crossTableData := map[string]*entities.CellData{
		"tbl-ctx:col-val:0": {Value: "ctx-value"},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := &ExecutionRequest{
		Ctx:      ctx,
		TableID:  "tbl-run",
		RowIndex: 0,
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"field": `{"tableInstanceId":"tbl-ctx","columnId":"col-val"}`,
				},
			},
		},
		DataManager: &MockDataManager{crossTableData: crossTableData},
	}
	opts := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID}

	value, found := resolveValue("field", req, opts)
	assert.True(t, found)
	assert.Equal(t, "ctx-value", value)
}

// ---------------------------------------------------------------------------
// Tests for BuildVariableTypesFromSchema — select / dynamic_select type rules
// ---------------------------------------------------------------------------

func TestBuildVariableTypesFromSchema_SelectAndDynamicSelect(t *testing.T) {
	tests := []struct {
		name     string
		schema   string
		expected map[string]string
	}{
		{
			name:     "empty schema returns nil",
			schema:   "",
			expected: nil,
		},
		{
			name:     "invalid JSON returns nil",
			schema:   "not json",
			expected: nil,
		},
		// plain number/boolean — unchanged baseline
		{
			name: "number and boolean params registered as before",
			schema: `[
				{"name":"count","type":"number"},
				{"name":"active","type":"boolean"}
			]`,
			expected: map[string]string{"count": "number", "active": "boolean"},
		},
		// ── select: explicit type field on choices ──
		{
			name: "select with numeric choice type field → number",
			schema: `[{
				"name": "visible_to",
				"type": "select",
				"choices": [
					{"label":"Item owner","value":1,"type":"number"},
					{"label":"All users","value":7,"type":"number"}
				]
			}]`,
			expected: map[string]string{"visible_to": "number"},
		},
		{
			name: "select with string choice type field → no entry (string is default)",
			schema: `[{
				"name": "email_label",
				"type": "select",
				"choices": [
					{"label":"Work","value":"work","type":"string"},
					{"label":"Home","value":"home","type":"string"}
				]
			}]`,
			expected: map[string]string{},
		},
		{
			name: "select with boolean choice type field → boolean",
			schema: `[{
				"name": "is_active",
				"type": "select",
				"choices": [
					{"label":"Yes","value":true,"type":"boolean"},
					{"label":"No","value":false,"type":"boolean"}
				]
			}]`,
			expected: map[string]string{"is_active": "boolean"},
		},
		// ── select: fallback — inspect JSON value type ──
		{
			name: "select with numeric JSON value (no type field) → no entry (explicit type required)",
			schema: `[{
				"name": "label_ids",
				"type": "select",
				"choices": [
					{"label":"Customer","value":14},
					{"label":"Hot lead","value":15}
				]
			}]`,
			expected: map[string]string{},
		},
		{
			name: "select with string JSON value (no type field) → no entry",
			schema: `[{
				"name": "phone_label",
				"type": "select",
				"choices": [
					{"label":"Mobile","value":"mobile"},
					{"label":"Work","value":"work"}
				]
			}]`,
			expected: map[string]string{},
		},
		{
			name:     "select with no choices → no entry",
			schema:   `[{"name":"kind","type":"select","choices":[]}]`,
			expected: map[string]string{},
		},
		// ── dynamic_select: explicit valueType ──
		{
			name: "dynamic_select with valueType number → number",
			schema: `[{
				"name": "org_id",
				"type": "dynamic_select",
				"selectConfig": {"actionId":"abc","labelPath":"name","valuePath":"id","valueType":"number"}
			}]`,
			expected: map[string]string{"org_id": "number"},
		},
		{
			name: "dynamic_select with valueType string → no entry (string skipped)",
			schema: `[{
				"name": "workspace_key",
				"type": "dynamic_select",
				"selectConfig": {"actionId":"abc","labelPath":"name","valuePath":"key","valueType":"string"}
			}]`,
			expected: map[string]string{},
		},
		{
			name: "dynamic_select with valueType boolean → boolean",
			schema: `[{
				"name": "is_primary",
				"type": "dynamic_select",
				"selectConfig": {"actionId":"abc","labelPath":"label","valuePath":"active","valueType":"boolean"}
			}]`,
			expected: map[string]string{"is_primary": "boolean"},
		},
		// ── dynamic_select: default (no valueType) → string ──
		{
			name: "dynamic_select without valueType → no entry (string default)",
			schema: `[{
				"name": "user_id",
				"type": "dynamic_select",
				"selectConfig": {"actionId":"abc","labelPath":"email","valuePath":"user_id"}
			}]`,
			expected: map[string]string{},
		},
		// ── mixed schema (Pipedrive create-person style) ──
		{
			name: "mixed schema: dynamic_select(number) + select(number) + select(string) + boolean",
			schema: `[
				{"name":"org_id","type":"dynamic_select","selectConfig":{"actionId":"x","labelPath":"name","valuePath":"id","valueType":"number"}},
				{"name":"visible_to","type":"select","choices":[{"label":"Owner","value":1,"type":"number"}]},
				{"name":"email_label","type":"select","choices":[{"label":"Work","value":"work","type":"string"}]},
				{"name":"email_primary","type":"boolean"},
				{"name":"name","type":"text"}
			]`,
			expected: map[string]string{
				"org_id":        "number",
				"visible_to":    "number",
				"email_primary": "boolean",
				// email_label → no entry (explicit "string")
				// name → no entry (text has no coercion)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := BuildVariableTypesFromSchema(tt.schema, nil, nil)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// ---------------------------------------------------------------------------
// End-to-end: SubstituteMap coerces select/dynamic_select values correctly
// ---------------------------------------------------------------------------

func TestSubstituteMap_SelectTypeCoercion(t *testing.T) {
	// Simulates a Pipedrive "create person" body:
	//   org_id        → dynamic_select, valueType:"number" → integer
	//   visible_to    → select with numeric choices        → integer
	//   email_label   → select with string choices         → string
	body := map[string]interface{}{
		"org_id":      "{{org_id}}",
		"visible_to":  "{{visible_to}}",
		"email_label": "{{email_label}}",
	}
	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"org_id":      "7",
					"visible_to":  "1",
					"email_label": "work",
				},
			},
		},
	}
	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeDirect,
		VariableTypes: map[string]string{
			"org_id":     "number", // from dynamic_select valueType:"number"
			"visible_to": "number", // from select with numeric choices
			// email_label has no entry → stays string
		},
	}

	result, res := SubstituteMap(body, req, opts)
	assert.True(t, res.AllReplaced)

	// org_id and visible_to must be numeric (float64 after JSON coercion)
	assert.Equal(t, float64(7), result["org_id"])
	assert.Equal(t, float64(1), result["visible_to"])
	// email_label must stay a string
	assert.Equal(t, "work", result["email_label"])
}

func TestSubstituteEndpointString(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"sobject_type": "Lead",
					"record_id":    "00Q/../../admin",
					"label":        "Acme Corp",
				},
			},
		},
	}
	opts := SubstitutionOptions{InputMappingMode: InputMappingModeDirect}
	escape := func(varName, value string) (string, error) {
		if strings.Contains(value, "..") || strings.ContainsAny(value, "/?#") {
			return "", errors.New("unsafe segment: " + varName)
		}
		return url.PathEscape(value), nil
	}

	out, res, err := SubstituteEndpointString("/v1/sobjects/{{sobject_type}}/labels/{{label}}/{{opt?}}", req, opts, escape)
	assert.NoError(t, err)
	assert.True(t, res.AllReplaced)
	assert.Equal(t, "/v1/sobjects/Lead/labels/Acme%20Corp/", out)

	_, _, err = SubstituteEndpointString("/v1/sobjects/{{sobject_type}}/{{record_id}}", req, opts, escape)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unsafe segment: record_id")
}

// An upstream JSON column (an AI column with output_type json) mapped into a text
// field reached Slack as Go map syntax: "map[Description:map[MEDDPICC:...]]".
func TestSubstituteString_ObjectAndArrayValuesBecomeJSON(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{InputMapping: map[string]string{
			"text": "col-obj", "list": "col-arr",
		}}},
		CellData: map[string]*entities.CellData{
			"col-obj": {Value: map[string]interface{}{"Champion": "Jane", "Metrics": []interface{}{"ARR"}}},
			"col-arr": {Value: []interface{}{"a", "b"}},
		},
	}
	opts := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID}

	got, res := SubstituteString("{{text}}", req, opts)
	assert.True(t, res.AllReplaced)
	assert.JSONEq(t, `{"Champion":"Jane","Metrics":["ARR"]}`, got)

	got, _ = SubstituteString("items: {{list}}", req, opts)
	assert.Equal(t, `items: ["a","b"]`, got)
}

// google-sheets-append-rows maps a text column into "values", which Google wants as a
// list of rows. A plain string got a 400 from Sheets.
func TestSubstituteMap_ArrayInputs(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{InputMapping: map[string]string{
			"values": "col-text", "rows": "col-json", "blocks": "col-blocks",
		}}},
		CellData: map[string]*entities.CellData{
			"col-text":   {Value: "Welcome, Patrick"},
			"col-json":   {Value: `[["a","b"],["c","d"]]`},
			"col-blocks": {Value: `[{"type":"section"}]`},
		},
	}
	schema := `[{"name":"values","type":"array","array_depth":2},{"name":"rows","type":"array","array_depth":2},{"name":"blocks","type":"array"}]`
	opts := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID, VariableTypes: BuildVariableTypesFromSchema(schema, nil, nil)}

	out, _ := SubstituteMap(map[string]interface{}{"values": "{{values}}", "rows": "{{rows}}", "blocks": "{{blocks}}"}, req, opts)

	assert.Equal(t, []interface{}{[]interface{}{"Welcome, Patrick"}}, out["values"], "text becomes one row with one cell")
	assert.Equal(t, []interface{}{[]interface{}{"a", "b"}, []interface{}{"c", "d"}}, out["rows"], "a JSON array is sent as is")
	assert.Equal(t, []interface{}{map[string]interface{}{"type": "section"}}, out["blocks"])
}

func TestSubstituteMap_NestedTypedSliceAndObjectCoercion(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{InputMapping: map[string]string{
			"values":        "col-2d",
			"custom_fields": "col-obj",
		}}},
		CellData: map[string]*entities.CellData{
			"col-2d":  {Value: [][]interface{}{{"=HYPERLINK(\"x\")", "Jane"}}},
			"col-obj": {Value: map[string]interface{}{"Industry": "Software", "Tier": 1}},
		},
	}
	schema := `[{"name":"values","type":"array","array_depth":2},{"name":"custom_fields","type":"object"}]`
	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeColumnID,
		VariableTypes:    BuildVariableTypesFromSchema(schema, nil, nil),
	}

	out, res := SubstituteMap(map[string]interface{}{
		"values":        "{{values}}",
		"custom_fields": "{{custom_fields}}",
	}, req, opts)

	assert.True(t, res.AllReplaced)
	assert.Equal(t, []interface{}{[]interface{}{`=HYPERLINK("x")`, "Jane"}}, out["values"], "[][]interface{} cell value must preserve 2D array structure")
	assert.Equal(t, map[string]interface{}{"Industry": "Software", "Tier": float64(1)}, out["custom_fields"], "object-typed column input must coerce back to JSON object")
}

func TestSubstituteMap_ExplicitInputMappingDoesNotFallbackToColumnMapping(t *testing.T) {
	// Reproduces enrich-pipedrive-person-organization (update_org):
	// update_org maps only organization_id + website, while an earlier column
	// populated ColumnMapping["unique_name"] = "Jane Doe" and ColumnMapping["label_id"] = "[1]".
	pipedriveUpdateOrgSchema := `[
		{"name": "organization_id", "type": "number", "optional": false, "input_type": "column"},
		{"name": "unique_name", "type": "text", "optional": true, "input_type": "column"},
		{"name": "website", "type": "text", "optional": true, "input_type": "column"},
		{"name": "label_id", "type": "select", "optional": true, "input_type": "column", "choices": [{"label": "Customer", "value": 10, "type": "number"}]},
		{"name": "visible_to", "type": "select", "optional": true, "input_type": "column", "choices": [{"label": "Owner", "value": 1, "type": "number"}]}
	]`
	parsedSchema, warnings, err := ParseInputParameterSchema(pipedriveUpdateOrgSchema)
	assert.NoError(t, err)
	assert.Empty(t, warnings)

	req := &ExecutionRequest{
		Node: &entities.Node{
			ID:   "col-update-org",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "pipedrive-update-organization",
				InputMapping: map[string]string{
					"organization_id": "col-org-id",
					"website":         "col-company-website",
				},
			},
		},
		ColumnMapping: map[string]string{
			"organization_id": "col-org-id",
			"website":         "col-company-website",
			"unique_name":     "col-person-unique-name",
			"label_id":        "col-person-label-ids",
			"visible_to":      "col-person-visible-to",
		},
		CellData: map[string]*entities.CellData{
			"col-org-id":             {Value: "42"},
			"col-company-website":    {Value: "https://stripe.com"},
			"col-person-unique-name": {Value: "Jane Doe"},
			"col-person-label-ids":   {Value: "[1]"},
			"col-person-visible-to":  {Value: float64(3)},
		},
	}

	opts := SubstitutionOptions{
		InputMappingMode:      InputMappingModeColumnID,
		FieldInputMappingMode: BuildFieldInputMappingModes(pipedriveUpdateOrgSchema),
		OptionalFields:        parsedSchema.OptionalFields(),
		VariableTypes:         BuildVariableTypesFromSchema(pipedriveUpdateOrgSchema, nil, nil),
		DefaultValues:         BuildInputDefaultsFromSchema(pipedriveUpdateOrgSchema, nil, nil),
	}

	bodyTemplate := map[string]interface{}{
		"name":       "{{unique_name}}",
		"website":    "{{website}}",
		"label_ids":  []interface{}{"{{label_id}}"},
		"visible_to": "{{visible_to}}",
	}

	out, res := SubstituteMap(bodyTemplate, req, opts)
	assert.False(t, res.AllReplaced)
	assert.Empty(t, res.ValidationErrors)
	assert.Equal(t, map[string]interface{}{
		"website":   "https://stripe.com",
		"label_ids": []interface{}{},
	}, out, "unmapped optional params must not hijack ColumnMapping entries from other columns")

	// Pre-populated runtime variables in CellData (e.g., locationId, webhookURL) still resolve
	// even when DisableColumnMappingFallback is enabled.
	opts.DisableColumnMappingFallback = true
	req.CellData["locationId"] = &entities.CellData{Value: "loc_123"}
	locVal, locRes := SubstituteString("{{locationId}}", req, opts)
	assert.True(t, locRes.AllReplaced)
	assert.Equal(t, "loc_123", locVal)

	// AI prompts (AllowColumnMappingFallback: true) still resolve ColumnMapping keys even when
	// InputMapping is a non-nil empty map.
	aiReq := &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{},
			},
		},
		ColumnMapping: req.ColumnMapping,
		CellData:      req.CellData,
	}
	aiOut, aiRes := SubstituteString("Visit {{website}}", aiReq, SubstitutionOptions{
		InputMappingMode:           InputMappingModeColumnID,
		AllowColumnMappingFallback: true,
	})
	assert.True(t, aiRes.AllReplaced)
	assert.Equal(t, "Visit https://stripe.com", aiOut)
}

func TestResolveValue_DirectModeColumnMappingFallback(t *testing.T) {
	baseReq := func(withInputMapping bool) *ExecutionRequest {
		var inputMap map[string]string
		if withInputMapping {
			inputMap = map[string]string{"other_param": "literal-val"}
		}
		return &ExecutionRequest{
			Node: &entities.Node{
				ID:   "col-ds",
				Type: "datasource",
				ColumnConfig: &entities.ColumnConfig{
					InputMapping: inputMap,
				},
			},
			ColumnMapping: map[string]string{
				"col_name": "col-uuid-direct",
			},
			CellData: map[string]*entities.CellData{
				"col-uuid-direct": {Value: "resolved-via-column-mapping"},
			},
		}
	}

	t.Run("direct mode resolves ColumnMapping fallback when DisableColumnMappingFallback is false and InputMapping is nil", func(t *testing.T) {
		out, res := SubstituteString("val={{col_name}}", baseReq(false), SubstitutionOptions{
			InputMappingMode: InputMappingModeDirect,
		})
		assert.True(t, res.AllReplaced)
		assert.Equal(t, "val=resolved-via-column-mapping", out)
	})

	t.Run("direct mode resolves ColumnMapping fallback when DisableColumnMappingFallback is false and InputMapping has other keys", func(t *testing.T) {
		out, res := SubstituteString("val={{col_name}}", baseReq(true), SubstitutionOptions{
			InputMappingMode: InputMappingModeDirect,
		})
		assert.True(t, res.AllReplaced)
		assert.Equal(t, "val=resolved-via-column-mapping", out)
	})

	t.Run("direct mode refuses ColumnMapping fallback when DisableColumnMappingFallback is true", func(t *testing.T) {
		out, res := SubstituteString("val={{col_name}}", baseReq(false), SubstitutionOptions{
			InputMappingMode:             InputMappingModeDirect,
			DisableColumnMappingFallback: true,
		})
		assert.False(t, res.AllReplaced)
		assert.Equal(t, "val={{col_name}}", out)
	})
}
