package generator

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractColumnIDsFromFormula(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		expected []string
	}{
		{
			name:     "Empty formula",
			formula:  "",
			expected: nil,
		},
		{
			name:     "No column IDs",
			formula:  "1 + 2",
			expected: nil,
		},
		{
			name:     "Single column ID",
			formula:  "{{column1}}",
			expected: []string{"column1"},
		},
		{
			name:     "Multiple column IDs",
			formula:  "{{column1}} + {{column2}}",
			expected: []string{"column1", "column2"},
		},
		{
			name:     "Column ID with underscores",
			formula:  "{{first_name}} + {{last_name}}",
			expected: []string{"first_name", "last_name"},
		},
		{
			name:     "Column ID with numbers",
			formula:  "{{field_1}} * {{field_2}}",
			expected: []string{"field_1", "field_2"},
		},
		{
			name:     "Column ID with spaces (trimmed)",
			formula:  "{{ column1 }} + {{ column2 }}",
			expected: []string{"column1", "column2"},
		},
		{
			name:     "Column ID in complex expression",
			formula:  "SUM({{revenue}}, {{cost}}) / {{count}}",
			expected: []string{"revenue", "cost", "count"},
		},
		{
			name:     "Column ID with dots",
			formula:  "{{user.email}} + {{user.name}}",
			expected: []string{"user.email", "user.name"},
		},
		{
			name:     "Duplicate column IDs",
			formula:  "{{column1}} + {{column1}} * 2",
			expected: []string{"column1", "column1"}, // Keeps duplicates
		},
		{
			name:     "Empty braces",
			formula:  "{{}} + 1",
			expected: nil, // Empty IDs are skipped, returns nil
		},
		{
			name:     "Malformed - single braces",
			formula:  "{column1}",
			expected: nil,
		},
		{
			name:     "Malformed - only opening braces",
			formula:  "{{column1",
			expected: nil,
		},
		{
			name:     "Malformed - only closing braces",
			formula:  "column1}}",
			expected: nil,
		},
		{
			name:     "Multiple occurrences mixed",
			formula:  "{{a}} + {{b}} + {{a}} + {{c}}",
			expected: []string{"a", "b", "a", "c"}, // Keeps all occurrences
		},
		{
			name:     "Column ID with hyphens",
			formula:  "{{field-name}} + {{other-field}}",
			expected: []string{"field-name", "other-field"},
		},
		{
			name:     "Long formula with many IDs",
			formula:  "{{field1}} + {{field2}} + {{field3}} + {{field4}} + {{field5}}",
			expected: []string{"field1", "field2", "field3", "field4", "field5"},
		},
		{
			name:     "Column ID with brackets",
			formula:  "{{array[0]}} + {{array[1]}}",
			expected: []string{"array[0]", "array[1]"},
		},
		{
			name:     "Nested braces (not valid but test behavior)",
			formula:  "{{outer{{inner}}}}",
			expected: []string{"outer{{inner"}, // Extracts what's between first {{ and first }}
		},
		{
			name:     "Column IDs at start and end",
			formula:  "{{start}} + middle + {{end}}",
			expected: []string{"start", "end"},
		},
		{
			name:     "Formula with newlines",
			formula:  "{{field1}}\n + \n{{field2}}",
			expected: []string{"field1", "field2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractColumnIDsFromFormula(tt.formula)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExtractColumnIDsFromFormula_EdgeCases(t *testing.T) {
	t.Run("Very long formula", func(t *testing.T) {
		formula := ""
		expected := make([]string, 0, 100)
		for i := 0; i < 100; i++ {
			colID := "field" + string(rune(i))
			formula += "{{" + colID + "}} + "
			expected = append(expected, colID)
		}
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, len(expected), len(result))
	})

	t.Run("Column ID with only spaces", func(t *testing.T) {
		formula := "{{   }}"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, 0, len(result)) // Empty after trim
	})

	t.Run("Multiple consecutive column IDs", func(t *testing.T) {
		formula := "{{a}}{{b}}{{c}}"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"a", "b", "c"}, result)
	})

	t.Run("Column ID with special characters", func(t *testing.T) {
		formula := "{{field_$#@}}"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"field_$#@"}, result)
	})

	t.Run("Formula with triple braces", func(t *testing.T) {
		formula := "{{{field}}}"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"{field"}, result) // Extracts between first {{ and first }}
	})

	t.Run("Empty string column ID after trim", func(t *testing.T) {
		formula := "{{     }} + {{valid}}"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"valid"}, result) // Skips empty, keeps valid
	})
}

func TestExtractColumnIDsFromFormula_RealWorldScenarios(t *testing.T) {
	t.Run("Weighted score formula", func(t *testing.T) {
		formula := "WEIGHTED_SCORE({{score1}}*0.3, {{score2}}*0.4, {{score3}}*0.3)"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"score1", "score2", "score3"}, result)
	})

	t.Run("Conditional formula", func(t *testing.T) {
		formula := "IF({{status}} == 'active', {{revenue}}, 0)"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"status", "revenue"}, result)
	})

	t.Run("Date calculation", func(t *testing.T) {
		formula := "DAYS_BETWEEN({{start_date}}, {{end_date}})"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"start_date", "end_date"}, result)
	})

	t.Run("String concatenation", func(t *testing.T) {
		formula := "CONCAT({{first_name}}, ' ', {{last_name}})"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"first_name", "last_name"}, result)
	})

	t.Run("Nested function calls", func(t *testing.T) {
		formula := "ROUND(SUM({{value1}}, {{value2}}, {{value3}}) / {{count}}, 2)"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"value1", "value2", "value3", "count"}, result)
	})

	t.Run("Complex business logic", func(t *testing.T) {
		formula := "IF({{is_premium}} == true, {{price}} * 0.9, {{price}})"
		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, []string{"is_premium", "price", "price"}, result)
	})
}

func TestExtractColumnIDsFromFormula_Performance(t *testing.T) {
	t.Run("Performance with large formula", func(t *testing.T) {
		// Create a formula with 1000 column references
		formula := ""
		for i := 0; i < 1000; i++ {
			formula += "{{field}} + "
		}

		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, 1000, len(result))
	})

	t.Run("Performance with no matches", func(t *testing.T) {
		// Create a very long formula with no column IDs
		formula := ""
		for i := 0; i < 10000; i++ {
			formula += "a + "
		}

		result := extractColumnIDsFromFormula(formula)
		assert.Equal(t, 0, len(result))
	})
}

func TestGenerateFromYAML_DepthLimit(t *testing.T) {
	var workflow strings.Builder
	workflow.WriteString("nodes:\n  - id: n0\n")
	for i := 1; i <= 512; i++ {
		fmt.Fprintf(&workflow, "  - id: n%d\n    run_settings:\n      depends_on: [n%d]\n", i, i-1)
	}
	layout, err := GenerateFromYAML(workflow.String())
	if err != nil || !strings.Contains(layout, `"max_depth":512`) {
		t.Fatalf("expected depth 512 to be accepted: %v", err)
	}

	workflow.WriteString("  - id: n513\n    run_settings:\n      depends_on: [n512]\n")
	_, err = GenerateFromYAML(workflow.String())
	assert.ErrorContains(t, err, "maximum depth of 512")
}

func TestCalculateNodeDepths_RejectsCycle(t *testing.T) {
	dependencies := map[string][]string{
		"first":  {"second"},
		"second": {"first"},
	}
	_, _, err := calculateNodeDepths(dependencies)
	assert.ErrorContains(t, err, "cycle")
}

func TestGenerateFromYAML_RejectsCycle(t *testing.T) {
	tests := []struct {
		name string
		yaml string
	}{
		{
			name: "two-node cycle via depends_on",
			yaml: `
nodes:
  - id: node_a
    run_settings:
      depends_on: [node_b]
  - id: node_b
    run_settings:
      depends_on: [node_a]
`,
		},
		{
			name: "self-cycle via formula",
			yaml: `
nodes:
  - id: self_node
    column_config:
      formula: "{{self_node}} + 1"
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout, err := GenerateFromYAML(tt.yaml)
			assert.Empty(t, layout)
			assert.ErrorContains(t, err, "cycle")
		})
	}
}
