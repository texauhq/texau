package scheduler

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestParseAdvancedFilter tests the ParseAdvancedFilter function
func TestParseAdvancedFilter(t *testing.T) {
	tests := []struct {
		name        string
		input       interface{}
		expectNil   bool
		expectError bool
		validate    func(*testing.T, *AdvancedFilter)
	}{
		{
			name:      "Nil input",
			input:     nil,
			expectNil: true,
		},
		{
			name: "JSON bytes input",
			input: []byte(`{
				"operator": "and",
				"conditions": [{"columnId": "col1", "operator": "is", "value": "test"}]
			}`),
			validate: func(t *testing.T, f *AdvancedFilter) {
				assert.Equal(t, FilterOperatorAnd, f.Operator)
				assert.Len(t, f.Conditions, 1)
				assert.Equal(t, "col1", f.Conditions[0].ColumnID)
			},
		},
		{
			name: "String input",
			input: `{
				"operator": "or",
				"conditions": [{"columnId": "col2", "operator": "contains", "value": "search"}]
			}`,
			validate: func(t *testing.T, f *AdvancedFilter) {
				assert.Equal(t, FilterOperatorOr, f.Operator)
				assert.Len(t, f.Conditions, 1)
			},
		},
		{
			name: "Map input",
			input: map[string]interface{}{
				"operator": "and",
				"conditions": []interface{}{
					map[string]interface{}{
						"columnId": "col3",
						"operator": "is_empty",
					},
				},
			},
			validate: func(t *testing.T, f *AdvancedFilter) {
				assert.Equal(t, FilterOperatorAnd, f.Operator)
				assert.Len(t, f.Conditions, 1)
			},
		},
		{
			name: "Default operator when not specified",
			input: map[string]interface{}{
				"conditions": []interface{}{
					map[string]interface{}{
						"columnId": "col1",
						"operator": "is",
						"value":    "test",
					},
				},
			},
			validate: func(t *testing.T, f *AdvancedFilter) {
				assert.Equal(t, FilterOperatorAnd, f.Operator)
			},
		},
		{
			name:        "Invalid type",
			input:       12345,
			expectError: true,
		},
		{
			name:        "Invalid JSON string",
			input:       `{invalid json}`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseAdvancedFilter(tt.input)

			if tt.expectError {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)

			if tt.expectNil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}
		})
	}
}

// TestEvaluateFilterForRow tests the standalone row evaluation function
func TestEvaluateFilterForRow(t *testing.T) {
	tests := []struct {
		name           string
		filter         *AdvancedFilter
		cellData       map[string]interface{}
		columnTypes    map[string]string
		expectedResult bool
	}{
		{
			name:           "Nil filter matches all",
			filter:         nil,
			cellData:       map[string]interface{}{"col1": "value"},
			expectedResult: true,
		},
		{
			name: "Empty filter matches all",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{},
				Groups:     []FilterGroup{},
			},
			cellData:       map[string]interface{}{"col1": "value"},
			expectedResult: true,
		},
		{
			name: "Simple equals condition - match",
			filter: &AdvancedFilter{
				Operator: FilterOperatorAnd,
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpEquals, Value: "test"},
				},
			},
			cellData:       map[string]interface{}{"col1": "test"},
			expectedResult: true,
		},
		{
			name: "Simple equals condition - no match",
			filter: &AdvancedFilter{
				Operator: FilterOperatorAnd,
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpEquals, Value: "test"},
				},
			},
			cellData:       map[string]interface{}{"col1": "other"},
			expectedResult: false,
		},
		{
			name: "Multiple AND conditions - all match",
			filter: &AdvancedFilter{
				Operator: FilterOperatorAnd,
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpEquals, Value: "test"},
					{ColumnID: "col2", Operator: ConditionOpEquals, Value: "value"},
				},
			},
			cellData:       map[string]interface{}{"col1": "test", "col2": "value"},
			expectedResult: true,
		},
		{
			name: "Multiple AND conditions - one fails",
			filter: &AdvancedFilter{
				Operator: FilterOperatorAnd,
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpEquals, Value: "test"},
					{ColumnID: "col2", Operator: ConditionOpEquals, Value: "value"},
				},
			},
			cellData:       map[string]interface{}{"col1": "test", "col2": "other"},
			expectedResult: false,
		},
		{
			name: "Multiple OR conditions - one matches",
			filter: &AdvancedFilter{
				Operator: FilterOperatorOr,
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpEquals, Value: "test"},
					{ColumnID: "col2", Operator: ConditionOpEquals, Value: "value"},
				},
			},
			cellData:       map[string]interface{}{"col1": "other", "col2": "value"},
			expectedResult: true,
		},
		{
			name: "Multiple OR conditions - none match",
			filter: &AdvancedFilter{
				Operator: FilterOperatorOr,
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpEquals, Value: "test"},
					{ColumnID: "col2", Operator: ConditionOpEquals, Value: "value"},
				},
			},
			cellData:       map[string]interface{}{"col1": "other1", "col2": "other2"},
			expectedResult: false,
		},
		{
			name: "Contains operator",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpContains, Value: "sub"},
				},
			},
			cellData:       map[string]interface{}{"col1": "substring"},
			expectedResult: true,
		},
		{
			name: "Not contains operator",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpNotContains, Value: "xyz"},
				},
			},
			cellData:       map[string]interface{}{"col1": "substring"},
			expectedResult: true,
		},
		{
			name: "Starts with operator",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpStartsWith, Value: "pre"},
				},
			},
			cellData:       map[string]interface{}{"col1": "prefix"},
			expectedResult: true,
		},
		{
			name: "Ends with operator",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpEndsWith, Value: "fix"},
				},
			},
			cellData:       map[string]interface{}{"col1": "suffix"},
			expectedResult: true,
		},
		{
			name: "Is empty operator - empty string",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpIsEmpty},
				},
			},
			cellData:       map[string]interface{}{"col1": ""},
			expectedResult: true,
		},
		{
			name: "Is empty operator - nil value",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpIsEmpty},
				},
			},
			cellData:       map[string]interface{}{"col1": nil},
			expectedResult: true,
		},
		{
			name: "Is not empty operator",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpIsNotEmpty},
				},
			},
			cellData:       map[string]interface{}{"col1": "value"},
			expectedResult: true,
		},
		{
			name: "Is any of operator - matches",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpIsAnyOf, Values: []interface{}{"a", "b", "c"}},
				},
			},
			cellData:       map[string]interface{}{"col1": "b"},
			expectedResult: true,
		},
		{
			name: "Is any of operator - no match",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpIsAnyOf, Values: []interface{}{"a", "b", "c"}},
				},
			},
			cellData:       map[string]interface{}{"col1": "d"},
			expectedResult: false,
		},
		{
			name: "Is none of operator - matches",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpIsNoneOf, Values: []interface{}{"a", "b", "c"}},
				},
			},
			cellData:       map[string]interface{}{"col1": "d"},
			expectedResult: true,
		},
		{
			name: "Greater than - numeric",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpGreaterThan, Value: 10},
				},
			},
			cellData:       map[string]interface{}{"col1": 15},
			expectedResult: true,
		},
		{
			name: "Less than - numeric",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpLessThan, Value: 20},
				},
			},
			cellData:       map[string]interface{}{"col1": 15},
			expectedResult: true,
		},
		{
			name: "Greater or equal - numeric",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpGreaterOrEqual, Value: 10},
				},
			},
			cellData:       map[string]interface{}{"col1": 10},
			expectedResult: true,
		},
		{
			name: "Less or equal - numeric",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpLessOrEqual, Value: 20},
				},
			},
			cellData:       map[string]interface{}{"col1": 20},
			expectedResult: true,
		},
		{
			name: "Between operator",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpBetween, Values: []interface{}{10, 20}},
				},
			},
			cellData:       map[string]interface{}{"col1": 15},
			expectedResult: true,
		},
		{
			name: "Between operator - out of range",
			filter: &AdvancedFilter{
				Conditions: []FilterCondition{
					{ColumnID: "col1", Operator: ConditionOpBetween, Values: []interface{}{10, 20}},
				},
			},
			cellData:       map[string]interface{}{"col1": 25},
			expectedResult: false,
		},
		{
			name: "Nested groups - AND of ORs",
			filter: &AdvancedFilter{
				Operator: FilterOperatorAnd,
				Groups: []FilterGroup{
					{
						Operator: FilterOperatorOr,
						Conditions: []FilterCondition{
							{ColumnID: "col1", Operator: ConditionOpEquals, Value: "a"},
							{ColumnID: "col1", Operator: ConditionOpEquals, Value: "b"},
						},
					},
					{
						Operator: FilterOperatorOr,
						Conditions: []FilterCondition{
							{ColumnID: "col2", Operator: ConditionOpEquals, Value: "x"},
							{ColumnID: "col2", Operator: ConditionOpEquals, Value: "y"},
						},
					},
				},
			},
			cellData:       map[string]interface{}{"col1": "b", "col2": "x"},
			expectedResult: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := EvaluateFilterForRow(tt.filter, tt.cellData, tt.columnTypes)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

// TestComparisonHelpers tests individual comparison helper functions
func TestEqualsForRow(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{"Both nil", nil, nil, true},
		{"One nil", nil, "value", false},
		{"Numeric equality", 10, 10.0, true},
		{"Numeric inequality", 10, 20, false},
		{"Boolean equality", true, true, true},
		{"Boolean inequality", true, false, false},
		{"String equality - case insensitive", "Test", "test", true},
		{"String inequality", "test", "other", false},
		{"Float equality", 10.5, 10.5, true},
		{"Mixed numeric types", int64(10), float64(10.0), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := equalsForRow(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestContainsForRow(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{"Contains substring", "hello world", "world", true},
		{"Does not contain", "hello world", "xyz", false},
		{"Case insensitive", "Hello World", "WORLD", true},
		{"Nil values", nil, "test", false},
		{"Numeric contains", 12345, 234, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := containsForRow(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestStartsWithForRow(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{"Starts with prefix", "hello world", "hello", true},
		{"Does not start with", "hello world", "world", false},
		{"Case insensitive", "Hello World", "HELLO", true},
		{"Nil values", nil, "test", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := startsWithForRow(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEndsWithForRow(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{"Ends with suffix", "hello world", "world", true},
		{"Does not end with", "hello world", "hello", false},
		{"Case insensitive", "Hello World", "WORLD", true},
		{"Nil values", nil, "test", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := endsWithForRow(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsEmptyForRow(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"Nil value", nil, true},
		{"Empty string", "", true},
		{"Non-empty string", "value", false},
		{"Empty slice", []interface{}{}, true},
		{"Non-empty slice", []interface{}{1, 2}, false},
		{"Zero number", 0, false},
		{"String pointer nil", (*string)(nil), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isEmptyForRow(tt.value)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsAnyOfForRow(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		values   []interface{}
		expected bool
	}{
		{"Value in list", "b", []interface{}{"a", "b", "c"}, true},
		{"Value not in list", "d", []interface{}{"a", "b", "c"}, false},
		{"Numeric match", 10, []interface{}{5, 10, 15}, true},
		{"Empty list", "value", []interface{}{}, false},
		{"Case insensitive match", "Test", []interface{}{"test", "other"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isAnyOfForRow(tt.value, tt.values)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCompareForRow(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected int
	}{
		{"Both nil", nil, nil, 0},
		{"A nil", nil, 10, -1},
		{"B nil", 10, nil, 1},
		{"Numeric less", 5, 10, -1},
		{"Numeric greater", 15, 10, 1},
		{"Numeric equal", 10, 10, 0},
		{"String comparison", "apple", "banana", -1},
		{"Float comparison", 10.5, 10.2, 1},
		{"Mixed numeric types", int64(10), float64(10.0), 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := compareForRow(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestToFloat64ForRow(t *testing.T) {
	tests := []struct {
		name       string
		input      interface{}
		expectedOk bool
		expected   float64
	}{
		{"Float64", float64(10.5), true, 10.5},
		{"Float32", float32(10.5), true, 10.5},
		{"Int", 10, true, 10.0},
		{"Int64", int64(10), true, 10.0},
		{"String number", "10.5", true, 10.5},
		{"JSON number", json.Number("10.5"), true, 10.5},
		{"Invalid string", "not a number", false, 0},
		{"Boolean", true, false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := toFloat64ForRow(tt.input)
			assert.Equal(t, tt.expectedOk, ok)
			if ok {
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestToTimeForRow(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name      string
		input     interface{}
		expectNil bool
	}{
		{"Time.Time", now, false},
		{"*Time.Time", &now, false},
		{"RFC3339 string", "2024-01-15T10:30:00Z", false},
		{"Date string", "2024-01-15", false},
		{"US date format", "01/15/2024", false},
		{"Invalid string", "not a date", true},
		{"Number", 12345, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := toTimeForRow(tt.input)
			if tt.expectNil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
			}
		})
	}
}

func TestCompareDatesForRow(t *testing.T) {
	date1 := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	date2 := time.Date(2024, 1, 20, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected int
	}{
		{"Date before", date1, date2, -1},
		{"Date after", date2, date1, 1},
		{"Date equal", date1, date1, 0},
		{"Both nil", nil, nil, 0},
		{"A nil", nil, date1, -1},
		{"B nil", date1, nil, 1},
		{"String dates", "2024-01-15", "2024-01-20", -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := compareDatesForRow(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestComplexFilterScenarios tests realistic, complex filter scenarios
func TestComplexFilterScenarios(t *testing.T) {
	t.Run("E-commerce order filter", func(t *testing.T) {
		// Filter: (status = "completed" OR status = "shipped") AND amount > 100
		filter := &AdvancedFilter{
			Operator: FilterOperatorAnd,
			Groups: []FilterGroup{
				{
					Operator: FilterOperatorOr,
					Conditions: []FilterCondition{
						{ColumnID: "status", Operator: ConditionOpEquals, Value: "completed"},
						{ColumnID: "status", Operator: ConditionOpEquals, Value: "shipped"},
					},
				},
			},
			Conditions: []FilterCondition{
				{ColumnID: "amount", Operator: ConditionOpGreaterThan, Value: 100},
			},
		}

		// Should match
		cellData1 := map[string]interface{}{
			"status": "completed",
			"amount": 150,
		}
		assert.True(t, EvaluateFilterForRow(filter, cellData1, nil))

		// Should not match (amount too low)
		cellData2 := map[string]interface{}{
			"status": "completed",
			"amount": 50,
		}
		assert.False(t, EvaluateFilterForRow(filter, cellData2, nil))

		// Should not match (wrong status)
		cellData3 := map[string]interface{}{
			"status": "pending",
			"amount": 150,
		}
		assert.False(t, EvaluateFilterForRow(filter, cellData3, nil))
	})

	t.Run("User search filter", func(t *testing.T) {
		// Filter: name contains "john" OR email contains "john"
		filter := &AdvancedFilter{
			Operator: FilterOperatorOr,
			Conditions: []FilterCondition{
				{ColumnID: "name", Operator: ConditionOpContains, Value: "john"},
				{ColumnID: "email", Operator: ConditionOpContains, Value: "john"},
			},
		}

		// Should match (name contains john)
		cellData1 := map[string]interface{}{
			"name":  "John Doe",
			"email": "jane@example.com",
		}
		assert.True(t, EvaluateFilterForRow(filter, cellData1, nil))

		// Should match (email contains john)
		cellData2 := map[string]interface{}{
			"name":  "Jane Smith",
			"email": "johnny@example.com",
		}
		assert.True(t, EvaluateFilterForRow(filter, cellData2, nil))

		// Should not match
		cellData3 := map[string]interface{}{
			"name":  "Bob Wilson",
			"email": "bob@example.com",
		}
		assert.False(t, EvaluateFilterForRow(filter, cellData3, nil))
	})
}

func TestFilterEvaluatorCondition_Failed(t *testing.T) {
	fe := &FilterEvaluator{}
	cond := FilterCondition{ColumnID: "c1", Operator: ConditionOpFailed}

	assert.True(t, fe.evaluateCondition(context.Background(), cond, map[string]*models.CellData{"c1": {ProcessingStatus: "failed"}}, nil))
	assert.False(t, fe.evaluateCondition(context.Background(), cond, map[string]*models.CellData{"c1": {ProcessingStatus: "completed"}}, nil))
	assert.False(t, fe.evaluateCondition(context.Background(), cond, map[string]*models.CellData{}, nil))
}
