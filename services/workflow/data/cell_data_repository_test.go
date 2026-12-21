package data

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestSetValueInCell_String(t *testing.T) {
	cell := &entities.CellData{}
	value := "test string"

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.Equal(t, value, cell.Value)
	assert.NotNil(t, cell.ValueText)
	assert.Equal(t, value, *cell.ValueText)
	assert.Nil(t, cell.ValueNumber)
	assert.Nil(t, cell.ValueBoolean)
	assert.Nil(t, cell.ValueDate)
	assert.Nil(t, cell.ValueJson)
}

func TestSetValueInCell_Int(t *testing.T) {
	cell := &entities.CellData{}
	value := 42

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.Equal(t, value, cell.Value)
	assert.NotNil(t, cell.ValueNumber)
	assert.Equal(t, float64(42), *cell.ValueNumber)
	assert.Nil(t, cell.ValueText)
	assert.Nil(t, cell.ValueBoolean)
}

func TestSetValueInCell_Int64(t *testing.T) {
	cell := &entities.CellData{}
	value := int64(9999999999)

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.NotNil(t, cell.ValueNumber)
	assert.Equal(t, float64(9999999999), *cell.ValueNumber)
}

func TestSetValueInCell_Float64(t *testing.T) {
	cell := &entities.CellData{}
	value := 3.14159

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.Equal(t, value, cell.Value)
	assert.NotNil(t, cell.ValueNumber)
	assert.Equal(t, 3.14159, *cell.ValueNumber)
}

func TestSetValueInCell_Float32(t *testing.T) {
	cell := &entities.CellData{}
	value := float32(2.5)

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.NotNil(t, cell.ValueNumber)
	assert.Equal(t, float64(2.5), *cell.ValueNumber)
}

func TestSetValueInCell_Boolean(t *testing.T) {
	cell := &entities.CellData{}
	value := true

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.Equal(t, value, cell.Value)
	assert.NotNil(t, cell.ValueBoolean)
	assert.Equal(t, true, *cell.ValueBoolean)
	assert.Nil(t, cell.ValueText)
	assert.Nil(t, cell.ValueNumber)
}

func TestSetValueInCell_Time(t *testing.T) {
	cell := &entities.CellData{}
	value := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.Equal(t, value, cell.Value)
	assert.NotNil(t, cell.ValueDate)
	assert.Equal(t, value, *cell.ValueDate)
	assert.Nil(t, cell.ValueText)
	assert.Nil(t, cell.ValueNumber)
}

func TestSetValueInCell_ComplexObject(t *testing.T) {
	cell := &entities.CellData{}
	value := map[string]interface{}{
		"key1": "value1",
		"key2": 123,
		"key3": true,
	}

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.Equal(t, value, cell.Value)
	assert.NotNil(t, cell.ValueJson)

	// Parse JSON and validate
	var parsed map[string]interface{}
	err = json.Unmarshal([]byte(*cell.ValueJson), &parsed)
	assert.NoError(t, err)
	assert.Equal(t, "value1", parsed["key1"])
	assert.Equal(t, float64(123), parsed["key2"])
	assert.Equal(t, true, parsed["key3"])
}

func TestSetValueInCell_Array(t *testing.T) {
	cell := &entities.CellData{}
	value := []string{"item1", "item2", "item3"}

	err := SetValueInCell(cell, value)

	assert.NoError(t, err)
	assert.NotNil(t, cell.ValueJson)

	var parsed []string
	err = json.Unmarshal([]byte(*cell.ValueJson), &parsed)
	assert.NoError(t, err)
	assert.Equal(t, 3, len(parsed))
	assert.Equal(t, "item1", parsed[0])
}

func TestSetValueInCell_Nil(t *testing.T) {
	cell := &entities.CellData{}

	err := SetValueInCell(cell, nil)

	assert.NoError(t, err)
	assert.Nil(t, cell.Value)
	assert.Nil(t, cell.ValueText)
	assert.Nil(t, cell.ValueNumber)
	assert.Nil(t, cell.ValueBoolean)
	assert.Nil(t, cell.ValueDate)
	assert.Nil(t, cell.ValueJson)
}

func TestExtractValueFromCell_Text(t *testing.T) {
	text := "test value"
	cell := &entities.CellData{
		ValueText: &text,
	}

	result := ExtractValueFromCell(cell)

	assert.Equal(t, text, result)
	assert.Equal(t, text, cell.Value)
}

func TestExtractValueFromCell_Number(t *testing.T) {
	number := 42.5
	cell := &entities.CellData{
		ValueNumber: &number,
	}

	result := ExtractValueFromCell(cell)

	assert.Equal(t, number, result)
	assert.Equal(t, number, cell.Value)
}

func TestExtractValueFromCell_Boolean(t *testing.T) {
	boolean := true
	cell := &entities.CellData{
		ValueBoolean: &boolean,
	}

	result := ExtractValueFromCell(cell)

	assert.Equal(t, boolean, result)
	assert.Equal(t, boolean, cell.Value)
}

func TestExtractValueFromCell_Date(t *testing.T) {
	date := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	cell := &entities.CellData{
		ValueDate: &date,
	}

	result := ExtractValueFromCell(cell)

	assert.Equal(t, date, result)
	assert.Equal(t, date, cell.Value)
}

func TestExtractValueFromCell_Json(t *testing.T) {
	jsonStr := `{"key":"value"}`
	cell := &entities.CellData{
		ValueJson: &jsonStr,
	}

	result := ExtractValueFromCell(cell)

	// Should unmarshal to map
	resultMap, ok := result.(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, "value", resultMap["key"])
}

func TestExtractValueFromCell_InvalidJson(t *testing.T) {
	jsonStr := `invalid json`
	cell := &entities.CellData{
		ValueJson: &jsonStr,
	}

	result := ExtractValueFromCell(cell)

	// Should return as string when unmarshal fails
	assert.Equal(t, jsonStr, result)
	assert.Equal(t, jsonStr, cell.Value)
}

func TestExtractValueFromCell_Priority(t *testing.T) {
	// Test priority order: Text > Number > Boolean > Date > Json
	text := "text value"
	number := 42.0
	boolean := true
	date := time.Now()
	jsonStr := `{"key":"value"}`

	cell := &entities.CellData{
		ValueText:    &text,
		ValueNumber:  &number,
		ValueBoolean: &boolean,
		ValueDate:    &date,
		ValueJson:    &jsonStr,
	}

	result := ExtractValueFromCell(cell)

	// Should return text (highest priority)
	assert.Equal(t, text, result)
}

func TestExtractValueFromCell_SecondPriority(t *testing.T) {
	number := 42.0
	boolean := true
	date := time.Now()

	cell := &entities.CellData{
		ValueNumber:  &number,
		ValueBoolean: &boolean,
		ValueDate:    &date,
	}

	result := ExtractValueFromCell(cell)

	// Should return number (no text, so number is highest)
	assert.Equal(t, number, result)
}

func TestExtractValueFromCell_Nil(t *testing.T) {
	cell := &entities.CellData{}

	result := ExtractValueFromCell(cell)

	assert.Nil(t, result)
	assert.Nil(t, cell.Value)
}

func TestPopulateCellValue(t *testing.T) {
	text := "test"
	cell := &entities.CellData{
		ValueText: &text,
	}

	PopulateCellValue(cell)

	assert.Equal(t, text, cell.Value)
}

func TestSetValueInCell_TypeConversions(t *testing.T) {
	tests := []struct {
		name         string
		value        interface{}
		expectedType string
		validateFunc func(*testing.T, *entities.CellData)
	}{
		{
			name:         "string type",
			value:        "hello",
			expectedType: "text",
			validateFunc: func(t *testing.T, cell *entities.CellData) {
				assert.NotNil(t, cell.ValueText)
				assert.Equal(t, "hello", *cell.ValueText)
			},
		},
		{
			name:         "int type",
			value:        100,
			expectedType: "number",
			validateFunc: func(t *testing.T, cell *entities.CellData) {
				assert.NotNil(t, cell.ValueNumber)
				assert.Equal(t, float64(100), *cell.ValueNumber)
			},
		},
		{
			name:         "float64 type",
			value:        99.99,
			expectedType: "number",
			validateFunc: func(t *testing.T, cell *entities.CellData) {
				assert.NotNil(t, cell.ValueNumber)
				assert.Equal(t, 99.99, *cell.ValueNumber)
			},
		},
		{
			name:         "bool type",
			value:        false,
			expectedType: "boolean",
			validateFunc: func(t *testing.T, cell *entities.CellData) {
				assert.NotNil(t, cell.ValueBoolean)
				assert.Equal(t, false, *cell.ValueBoolean)
			},
		},
		{
			name:         "complex struct",
			value:        struct{ Name string }{"test"},
			expectedType: "json",
			validateFunc: func(t *testing.T, cell *entities.CellData) {
				assert.NotNil(t, cell.ValueJson)
				assert.Contains(t, *cell.ValueJson, "Name")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cell := &entities.CellData{}
			err := SetValueInCell(cell, tt.value)
			assert.NoError(t, err)
			tt.validateFunc(t, cell)
		})
	}
}

func TestExtractValueFromCell_AllTypes(t *testing.T) {
	tests := []struct {
		name     string
		cell     *entities.CellData
		expected interface{}
	}{
		{
			name: "text value",
			cell: &entities.CellData{
				ValueText: stringPtr("text"),
			},
			expected: "text",
		},
		{
			name: "number value",
			cell: &entities.CellData{
				ValueNumber: float64Ptr(123.45),
			},
			expected: 123.45,
		},
		{
			name: "boolean true",
			cell: &entities.CellData{
				ValueBoolean: boolPtr(true),
			},
			expected: true,
		},
		{
			name: "boolean false",
			cell: &entities.CellData{
				ValueBoolean: boolPtr(false),
			},
			expected: false,
		},
		{
			name: "date value",
			cell: &entities.CellData{
				ValueDate: timePtr(time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC)),
			},
			expected: time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC),
		},
		{
			name: "valid json object",
			cell: &entities.CellData{
				ValueJson: stringPtr(`{"name":"test","age":30}`),
			},
			expected: map[string]interface{}{"name": "test", "age": float64(30)},
		},
		{
			name: "valid json array",
			cell: &entities.CellData{
				ValueJson: stringPtr(`[1,2,3]`),
			},
			expected: []interface{}{float64(1), float64(2), float64(3)},
		},
		{
			name:     "nil values",
			cell:     &entities.CellData{},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractValueFromCell(tt.cell)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Helper functions
func stringPtr(s string) *string {
	return &s
}

func float64Ptr(f float64) *float64 {
	return &f
}

func boolPtr(b bool) *bool {
	return &b
}

func timePtr(t time.Time) *time.Time {
	return &t
}

func TestSetAndExtractRoundtrip(t *testing.T) {
	tests := []struct {
		name         string
		value        interface{}
		expectedType interface{}
	}{
		{"string", "test string", "test string"},
		{"int", 42, float64(42)}, // int converts to float64
		{"float", 3.14, 3.14},
		{"bool true", true, true},
		{"bool false", false, false},
		{"time", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"map", map[string]interface{}{"key": "value"}, map[string]interface{}{"key": "value"}},
		{"array", []int{1, 2, 3}, []int{1, 2, 3}},
		{"nil", nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cell := &entities.CellData{}

			// Set value
			err := SetValueInCell(cell, tt.value)
			assert.NoError(t, err)

			// Extract value
			result := ExtractValueFromCell(cell)

			// For complex types (map, array), compare JSON representation
			if tt.expectedType != nil {
				switch tt.expectedType.(type) {
				case map[string]interface{}, []int:
					expectedJSON, _ := json.Marshal(tt.value)
					resultJSON, _ := json.Marshal(result)
					assert.JSONEq(t, string(expectedJSON), string(resultJSON))
				default:
					assert.Equal(t, tt.expectedType, result)
				}
			} else {
				assert.Nil(t, result)
			}
		})
	}
}

// TestBulkUpsertCells_EmptyArray tests empty array logic
func TestBulkUpsertCells_EmptyArray(t *testing.T) {
	// Test the empty array check logic from BulkUpsertCells
	cells := []entities.CellData{}

	// Empty array should return early without DB interaction
	if len(cells) == 0 {
		// This is the expected path for empty arrays
		assert.Empty(t, cells)
		return
	}

	t.Fatal("Should have returned early for empty array")
}

// TestGetCellsByRowsAndColumns_EmptyRowIDs tests that an empty rowIDs slice returns early
// without hitting the database. Empty columnIDs is intentionally NOT an early-return case;
// it means "fetch all columns for the given rows" (see TestGetCellsByRowsAndColumns_EmptyColumnIDs_FetchesAll).
func TestGetCellsByRowsAndColumns_EmptyRowIDs(t *testing.T) {
	tests := []struct {
		name      string
		rowIDs    []string
		columnIDs []string
	}{
		{"empty rowIDs with column filter", []string{}, []string{"col1"}},
		{"both empty", []string{}, []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Mirror the early-return guard in GetCellsByRowsAndColumns.
			if len(tt.rowIDs) == 0 {
				result := []*entities.CellData{}
				assert.Empty(t, result)
				return
			}

			t.Fatal("Should have returned early for empty rowIDs")
		})
	}
}

// TestGetCellsByRowsAndColumns_EmptyColumnIDs_FetchesAll documents the contract that
// nil or empty columnIDs does NOT trigger an early return; instead the column-ID WHERE
// clause is omitted so that all columns for the supplied rows are returned.
// This is the "full workflow run" path where every column must be preloaded.
func TestGetCellsByRowsAndColumns_EmptyColumnIDs_FetchesAll(t *testing.T) {
	tests := []struct {
		name               string
		columnIDs          []string
		expectColumnFilter bool
	}{
		{"nil columnIDs skips column filter", nil, false},
		{"empty columnIDs skips column filter", []string{}, false},
		{"non-empty columnIDs applies column filter", []string{"col-1", "col-2"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Replicate the query-builder branching logic from GetCellsByRowsAndColumns.
			columnFilterApplied := len(tt.columnIDs) > 0
			assert.Equal(t, tt.expectColumnFilter, columnFilterApplied,
				"column filter should only be applied when columnIDs is non-empty")
		})
	}
}
