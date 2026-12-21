package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEvaluateFilterCondition(t *testing.T) {
	tests := []struct {
		name        string
		condMap     map[string]interface{}
		cellDataMap map[string]interface{}
		expected    bool
	}{
		{
			name: "is_any_of with values but nil cellValue",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "is_any_of",
				"values":   []interface{}{"a", "b"},
			},
			cellDataMap: map[string]interface{}{},
			expected:    false,
		},
		{
			name: "is_any_of without value matches values",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "is_any_of",
				"values":   []interface{}{"apple", "banana"},
			},
			cellDataMap: map[string]interface{}{
				"col1": "apple",
			},
			expected: true,
		},
		{
			name: "is_none_of without value matches",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "is_none_of",
				"values":   []interface{}{"apple", "banana"},
			},
			cellDataMap: map[string]interface{}{
				"col1": "orange",
			},
			expected: true,
		},
		{
			name: "between without value matches bounds",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "between",
				"values":   []interface{}{10, 20},
			},
			cellDataMap: map[string]interface{}{
				"col1": 15,
			},
			expected: true,
		},
		{
			name: "between without value outside bounds",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "between",
				"values":   []interface{}{10, 20},
			},
			cellDataMap: map[string]interface{}{
				"col1": 25,
			},
			expected: false,
		},
		{
			name: "is_empty with nil condValue and nil cellValue",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "is_empty",
			},
			cellDataMap: map[string]interface{}{},
			expected:    true,
		},
		{
			name: "is_not_empty with nil condValue and valid cellValue",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "is_not_empty",
			},
			cellDataMap: map[string]interface{}{
				"col1": "data",
			},
			expected: true,
		},
		{
			name: "standard operator fails without condValue",
			condMap: map[string]interface{}{
				"columnId": "col1",
				"operator": "is",
			},
			cellDataMap: map[string]interface{}{
				"col1": "data",
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := EvaluateFilterCondition(tt.condMap, tt.cellDataMap)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEvaluateFilterForRow(t *testing.T) {
	tests := []struct {
		name        string
		filterMap   map[string]interface{}
		cellDataMap map[string]interface{}
		expected    bool
	}{
		{
			name:        "empty filter returns true",
			filterMap:   map[string]interface{}{},
			cellDataMap: map[string]interface{}{"col1": "a"},
			expected:    true,
		},
		{
			name: "nested group evaluation (OR)",
			filterMap: map[string]interface{}{
				"operator": "or",
				"conditions": []interface{}{
					map[string]interface{}{"columnId": "col1", "operator": "is", "value": "x"},
				},
				"groups": []interface{}{
					map[string]interface{}{
						"operator": "and",
						"conditions": []interface{}{
							map[string]interface{}{"columnId": "col2", "operator": "is", "value": "y"},
							map[string]interface{}{"columnId": "col3", "operator": "is", "value": "z"},
						},
					},
				},
			},
			cellDataMap: map[string]interface{}{
				"col1": "diff", // makes first condition false
				"col2": "y",
				"col3": "z",
			},
			expected: true, // the group matches, operator is OR
		},
		{
			name: "nested group evaluation (AND)",
			filterMap: map[string]interface{}{
				"operator": "and",
				"conditions": []interface{}{
					map[string]interface{}{"columnId": "col1", "operator": "is", "value": "x"},
				},
				"groups": []interface{}{
					map[string]interface{}{
						"operator": "or",
						"conditions": []interface{}{
							map[string]interface{}{"columnId": "col2", "operator": "is", "value": "y"},
							map[string]interface{}{"columnId": "col3", "operator": "is", "value": "z"},
						},
					},
				},
			},
			cellDataMap: map[string]interface{}{
				"col1": "x",
				"col2": "diff",
				"col3": "z", // matches OR group
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := EvaluateFilterForRow(tt.filterMap, tt.cellDataMap)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestToFilterMap(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		wantErr bool
	}{
		{
			name:    "already map",
			input:   map[string]interface{}{"a": "b"},
			wantErr: false,
		},
		{
			name: "struct to map",
			input: struct {
				A string `json:"a"`
			}{A: "b"},
			wantErr: false,
		},
		{
			name:    "invalid to map (string)",
			input:   "just string",
			wantErr: true,
		},
		{
			name:    "invalid to map (array)",
			input:   []string{"a", "b"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ToFilterMap(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}
