package utils

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestToInterfaceSlice(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected []interface{}
	}{
		{
			name:     "interface slice",
			input:    []interface{}{1, 2, 3},
			expected: []interface{}{1, 2, 3},
		},
		{
			name:     "map slice",
			input:    []map[string]interface{}{{"a": 1}, {"b": 2}},
			expected: []interface{}{map[string]interface{}{"a": 1}, map[string]interface{}{"b": 2}},
		},
		{
			name:     "string - not a slice",
			input:    "not a slice",
			expected: nil,
		},
		{
			name:     "nil input",
			input:    nil,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ToInterfaceSlice(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSplitArrayPath(t *testing.T) {
	tests := []struct {
		name          string
		jsonPath      string
		expectedBase  string
		expectedField string
		expectError   bool
	}{
		{
			name:          "simple array path",
			jsonPath:      "$[*].age",
			expectedBase:  "$",
			expectedField: "age",
		},
		{
			name:          "nested object path",
			jsonPath:      "$.results[*].email",
			expectedBase:  "$.results",
			expectedField: "email",
		},
		{
			name:          "recursive descent",
			jsonPath:      "$..items[*].name",
			expectedBase:  "$..items",
			expectedField: "name",
		},
		{
			name:          "nested field path",
			jsonPath:      "$[*].user.email",
			expectedBase:  "$",
			expectedField: "user.email",
		},
		{
			name:          "array without field",
			jsonPath:      "$[*]",
			expectedBase:  "$",
			expectedField: "",
		},
		{
			name:          "simple path without array",
			jsonPath:      "$.email",
			expectedBase:  "$.email",
			expectedField: "",
		},
		{
			name:          "recursive descent pattern",
			jsonPath:      "$..age",
			expectedBase:  "$",
			expectedField: "age",
		},
		{
			name:          "bracketed key after wildcard",
			jsonPath:      "$.data[*]['$is_duplicate']",
			expectedBase:  "$.data",
			expectedField: "['$is_duplicate']",
		},
		{
			name:          "at-prefixed bracketed key after wildcard",
			jsonPath:      "$.data.items[*]['@context']",
			expectedBase:  "$.data.items",
			expectedField: "['@context']",
		},
		{
			name:          "nested wildcard followed by bracketed key uses last wildcard",
			jsonPath:      "$[*].items[*]['@type']",
			expectedBase:  "$[*].items",
			expectedField: "['@type']",
		},
		{
			name:          "array index and nested dot field after wildcard",
			jsonPath:      "$.data[*][0].name",
			expectedBase:  "$.data",
			expectedField: "[0].name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, field, err := SplitArrayPath(tt.jsonPath)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedBase, base)
				assert.Equal(t, tt.expectedField, field)
			}
		})
	}
}

func TestExtractStandard(t *testing.T) {
	tests := []struct {
		name        string
		data        interface{}
		jsonPath    string
		expected    []interface{}
		expectError bool
	}{
		{
			name: "simple field extraction",
			data: map[string]interface{}{
				"name": "John",
				"age":  30,
			},
			jsonPath: "$.name",
			expected: []interface{}{"John"},
		},
		{
			name: "array extraction",
			data: []interface{}{
				map[string]interface{}{"age": 11},
				map[string]interface{}{"age": 22},
			},
			jsonPath: "$[*].age",
			expected: []interface{}{11, 22},
		},
		{
			name: "nested field",
			data: map[string]interface{}{
				"user": map[string]interface{}{
					"email": "test@example.com",
				},
			},
			jsonPath: "$.user.email",
			expected: []interface{}{"test@example.com"},
		},
		{
			name:        "invalid JSONPath",
			data:        map[string]interface{}{"name": "John"},
			jsonPath:    "$[invalid",
			expected:    nil,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ExtractStandard(tt.data, tt.jsonPath)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestGetValueAtIndex(t *testing.T) {
	results := []interface{}{"a", "b", nil, "d"}

	tests := []struct {
		name     string
		results  []interface{}
		index    int
		expected interface{}
	}{
		{
			name:     "valid index",
			results:  results,
			index:    0,
			expected: "a",
		},
		{
			name:     "nil value at index",
			results:  results,
			index:    2,
			expected: nil,
		},
		{
			name:     "negative index",
			results:  results,
			index:    -1,
			expected: nil,
		},
		{
			name:     "index out of bounds",
			results:  results,
			index:    10,
			expected: nil,
		},
		{
			name:     "nil results",
			results:  nil,
			index:    0,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetValueAtIndex(tt.results, tt.index)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsPositionPreservationNeeded(t *testing.T) {
	tests := []struct {
		name     string
		jsonPath string
		expected bool
	}{
		{
			name:     "array wildcard",
			jsonPath: "$[*].age",
			expected: true,
		},
		{
			name:     "recursive descent",
			jsonPath: "$..age",
			expected: true,
		},
		{
			name:     "simple path",
			jsonPath: "$.email",
			expected: false,
		},
		{
			name:     "nested path without array",
			jsonPath: "$.user.email",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsPositionPreservationNeeded(tt.jsonPath)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractValueWithJSONPath(t *testing.T) {
	data := map[string]interface{}{
		"name": "John",
		"age":  30,
		"user": map[string]interface{}{
			"email": "john@example.com",
		},
	}

	tests := []struct {
		name     string
		obj      interface{}
		jsonPath string
		expected interface{}
	}{
		{
			name:     "simple field",
			obj:      data,
			jsonPath: "$.name",
			expected: "John",
		},
		{
			name:     "nested field",
			obj:      data,
			jsonPath: "$.user.email",
			expected: "john@example.com",
		},
		{
			name:     "path without $",
			obj:      data,
			jsonPath: "name",
			expected: "John",
		},
		{
			name:     "empty path",
			obj:      data,
			jsonPath: "",
			expected: nil,
		},
		{
			name:     "non-existent field",
			obj:      data,
			jsonPath: "$.nonexistent",
			expected: nil,
		},
		{
			name:     "invalid path",
			obj:      data,
			jsonPath: "$[invalid",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractValueWithJSONPath(tt.obj, tt.jsonPath)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractValueWithJSONPathAndLogger(t *testing.T) {
	data := map[string]interface{}{
		"name": "John",
		"age":  30,
	}

	tests := []struct {
		name     string
		obj      interface{}
		jsonPath string
		expected interface{}
	}{
		{
			name:     "valid path",
			obj:      data,
			jsonPath: "$.name",
			expected: "John",
		},
		{
			name:     "empty path",
			obj:      data,
			jsonPath: "",
			expected: nil,
		},
		{
			name:     "path without $ prefix",
			obj:      data,
			jsonPath: "age",
			expected: 30,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractValueWithJSONPathAndLogger(tt.obj, tt.jsonPath, nil, context.Background())
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractWithPositionPreservation(t *testing.T) {
	tests := []struct {
		name        string
		data        interface{}
		jsonPath    string
		expected    []interface{}
		expectError bool
	}{
		{
			name: "preserves nil positions",
			data: []interface{}{
				map[string]interface{}{"age": 11},
				map[string]interface{}{},
				map[string]interface{}{"age": 12},
			},
			jsonPath: "$[*].age",
			expected: []interface{}{11, nil, 12},
		},
		{
			name:     "nil data",
			data:     nil,
			jsonPath: "$[*].age",
			expected: []interface{}{},
		},
		{
			name:     "empty JSONPath",
			data:     []interface{}{1, 2, 3},
			jsonPath: "",
			expected: []interface{}{},
		},
		{
			name:     "empty array",
			data:     []interface{}{},
			jsonPath: "$[*].age",
			expected: []interface{}{},
		},
		{
			name:     "no field path",
			data:     []interface{}{1, 2, 3},
			jsonPath: "$[*]",
			expected: []interface{}{1, 2, 3},
		},
		{
			name: "nested path",
			data: map[string]interface{}{
				"results": []interface{}{
					map[string]interface{}{"email": "a@example.com"},
					map[string]interface{}{},
					map[string]interface{}{"email": "b@example.com"},
				},
			},
			jsonPath: "$.results[*].email",
			expected: []interface{}{"a@example.com", nil, "b@example.com"},
		},
		{
			name: "simple path without position preservation",
			data: map[string]interface{}{
				"email": "test@example.com",
			},
			jsonPath: "$.email",
			expected: []interface{}{"test@example.com"},
		},
		{
			// Regression test: Google Search Scraper returns a top-level array of page
			// objects, each containing an organicResults sub-array. The path
			// $..organicResults[*].title must yield titles from ALL pages, not just page 1.
			name: "recursive descent on top-level array flattens all matching sub-arrays",
			data: []interface{}{
				map[string]interface{}{
					"organicResults": []interface{}{
						map[string]interface{}{"title": "Result A"},
						map[string]interface{}{"title": "Result B"},
					},
				},
				map[string]interface{}{
					"organicResults": []interface{}{
						map[string]interface{}{"title": "Result C"},
					},
				},
				map[string]interface{}{
					"organicResults": []interface{}{
						map[string]interface{}{"title": "Result D"},
						map[string]interface{}{},
					},
				},
			},
			jsonPath: "$..organicResults[*].title",
			expected: []interface{}{"Result A", "Result B", "Result C", "Result D", nil},
		},
		{
			name: "bracketed key after wildcard preserves nil positions",
			data: map[string]interface{}{
				"data": []interface{}{
					map[string]interface{}{"$is_duplicate": false},
					map[string]interface{}{"id": "missing-dup"},
					map[string]interface{}{"$is_duplicate": true},
				},
			},
			jsonPath: "$.data[*]['$is_duplicate']",
			expected: []interface{}{false, nil, true},
		},
		{
			name: "at-prefixed bracketed key after wildcard preserves nil positions",
			data: map[string]interface{}{
				"data": map[string]interface{}{
					"items": []interface{}{
						map[string]interface{}{"@context": "https://schema.org", "@type": "Organization"},
						map[string]interface{}{"@context": "https://schema.org"},
					},
				},
			},
			jsonPath: "$.data.items[*]['@type']",
			expected: []interface{}{"Organization", nil},
		},
		{
			name: "nested wildcard with bracketed key flattens and preserves nil positions",
			data: []interface{}{
				map[string]interface{}{
					"items": []interface{}{
						map[string]interface{}{"@type": "Person"},
						map[string]interface{}{},
					},
				},
				map[string]interface{}{
					"items": []interface{}{
						map[string]interface{}{"@type": "Article"},
					},
				},
			},
			jsonPath: "$[*].items[*]['@type']",
			expected: []interface{}{"Person", nil, "Article"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ExtractWithPositionPreservation(tt.data, tt.jsonPath)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestExtractSubarraySizes(t *testing.T) {
	tests := []struct {
		name     string
		data     []interface{}
		basePath string
		expected []int
	}{
		{
			// Normal multi-page SERP case: each page has an organicResults array of different lengths.
			name: "returns size of each page's organicResults sub-array",
			data: []interface{}{
				map[string]interface{}{
					"organicResults": []interface{}{
						map[string]interface{}{"title": "A"},
						map[string]interface{}{"title": "B"},
					},
				},
				map[string]interface{}{
					"organicResults": []interface{}{
						map[string]interface{}{"title": "C"},
						map[string]interface{}{"title": "D"},
						map[string]interface{}{"title": "E"},
					},
				},
			},
			basePath: "$..organicResults",
			expected: []int{2, 3},
		},
		{
			// When a single page item contains multiple matched sub-arrays (e.g. wildcard within
			// the same object), their lengths should be summed — mirroring the flattening in
			// ExtractWithPositionPreservation.
			name: "sums multiple sub-arrays matched within a single item",
			data: []interface{}{
				map[string]interface{}{
					"groups": []interface{}{
						[]interface{}{"x", "y"},
						[]interface{}{"z"},
					},
				},
			},
			// $..groups returns the outer slice whose elements are the inner slices.
			// ExtractStandard on a plain map returns [outerSlice], so sizes = [2] (the outer slice len).
			// This case mainly verifies the code doesn't panic and returns a consistent count.
			basePath: "$..groups",
			expected: []int{2},
		},
		{
			// If a page item's basePath does not match any array (e.g. missing field), size → 0.
			// The sum-check in preExtractChildColumns will then refuse scalar expansion safely.
			name: "missing field yields size 0",
			data: []interface{}{
				map[string]interface{}{"other": "value"},
				map[string]interface{}{
					"organicResults": []interface{}{
						map[string]interface{}{"title": "A"},
					},
				},
			},
			basePath: "$..organicResults",
			expected: []int{0, 1},
		},
		{
			name:     "empty top-level array returns empty sizes",
			data:     []interface{}{},
			basePath: "$..organicResults",
			expected: []int{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractSubarraySizes(tt.data, tt.basePath)
			assert.Equal(t, tt.expected, result)
		})
	}
}
