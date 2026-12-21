package derived

import (
	"context"
	"strings"
	"testing"
)

func TestFormulaEvaluator_ExistingFormulas(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
		wantErr  bool
	}{
		// Existing functionality - String templates
		{
			name:     "simple string template",
			formula:  "Hello {{name}}",
			values:   map[string]any{"name": "World"},
			expected: "Hello World",
		},
		{
			name:     "string template with multiple placeholders",
			formula:  "{{first}} {{last}}",
			values:   map[string]any{"first": "John", "last": "Doe"},
			expected: "John Doe",
		},
		// Existing functionality - IF statements
		{
			name:     "simple IF true",
			formula:  `IF({{active}} == "true", "Active", "Inactive")`,
			values:   map[string]any{"active": "true"},
			expected: "Active",
		},
		{
			name:     "simple IF false",
			formula:  `IF({{active}} == "true", "Active", "Inactive")`,
			values:   map[string]any{"active": "false"},
			expected: "Inactive",
		},
		{
			name:     "nested IF statements",
			formula:  `IF({{level}} == "1", "Basic", IF({{level}} == "2", "Premium", "Enterprise"))`,
			values:   map[string]any{"level": "2"},
			expected: "Premium",
		},
		{
			name:     "nested IF with third level",
			formula:  `IF({{level}} == "1", "Basic", IF({{level}} == "2", "Premium", "Enterprise"))`,
			values:   map[string]any{"level": "3"},
			expected: "Enterprise",
		},
		// Existing functionality - String functions
		{
			name:     "LOWER function",
			formula:  `LOWER({{text}})`,
			values:   map[string]any{"text": "HELLO WORLD"},
			expected: "hello world",
		},
		{
			name:     "UPPER function",
			formula:  `UPPER({{text}})`,
			values:   map[string]any{"text": "hello world"},
			expected: "HELLO WORLD",
		},
		{
			name:     "CONTAINS function - true",
			formula:  `CONTAINS({{email}}, "gmail")`,
			values:   map[string]any{"email": "user@gmail.com"},
			expected: true,
		},
		{
			name:     "CONTAINS function - false",
			formula:  `CONTAINS({{email}}, "yahoo")`,
			values:   map[string]any{"email": "user@gmail.com"},
			expected: false,
		},
		{
			name:     "CONCAT function",
			formula:  `CONCAT({{first}}, " ", {{last}})`,
			values:   map[string]any{"first": "John", "last": "Doe"},
			expected: "John Doe",
		},
		{
			name:     "SPLIT function",
			formula:  `SPLIT({{email}}, "@", 0)`,
			values:   map[string]any{"email": "user@example.com"},
			expected: "user",
		},
		{
			name:     "SPLIT function - get domain",
			formula:  `SPLIT({{email}}, "@", 1)`,
			values:   map[string]any{"email": "user@example.com"},
			expected: "example.com",
		},
		{
			name:     "SUBSTRING function",
			formula:  `SUBSTRING({{text}}, 0, 5)`,
			values:   map[string]any{"text": "Hello World"},
			expected: "Hello",
		},
		{
			name:     "AFTER function",
			formula:  `AFTER({{email}}, "@")`,
			values:   map[string]any{"email": "user@example.com"},
			expected: "example.com",
		},
		// Existing functionality - Logical operators
		{
			name:     "AND operator - both true",
			formula:  `IF({{a}} == "true" AND {{b}} == "true", "Both", "Not both")`,
			values:   map[string]any{"a": "true", "b": "true"},
			expected: "Both",
		},
		{
			name:     "AND operator - one false",
			formula:  `IF({{a}} == "true" AND {{b}} == "true", "Both", "Not both")`,
			values:   map[string]any{"a": "true", "b": "false"},
			expected: "Not both",
		},
		{
			name:     "OR operator - one true",
			formula:  `IF({{a}} == "true" OR {{b}} == "false", "At least one", "None")`,
			values:   map[string]any{"a": "true", "b": "false"},
			expected: "At least one",
		},
		{
			name:     "OR operator - both false",
			formula:  `IF({{a}} == "false" OR {{b}} == "false", "At least one", "None")`,
			values:   map[string]any{"a": "false", "b": "false"},
			expected: "At least one",
		},
		// Existing functionality - Arithmetic
		{
			name:     "addition",
			formula:  `{{a}} + {{b}}`,
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(8),
		},
		{
			name:     "subtraction",
			formula:  `{{a}} - {{b}}`,
			values:   map[string]any{"a": 10, "b": 3},
			expected: float64(7),
		},
		{
			name:     "multiplication",
			formula:  `{{a}} * {{b}}`,
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(15),
		},
		{
			name:     "division",
			formula:  `{{a}} / {{b}}`,
			values:   map[string]any{"a": 10, "b": 2},
			expected: float64(5),
		},
		{
			name:     "complex arithmetic",
			formula:  `({{a}} + {{b}}) * {{c}}`,
			values:   map[string]any{"a": 2, "b": 3, "c": 4},
			expected: float64(20),
		},
		// Existing functionality - Equality
		{
			name:     "equality true",
			formula:  `{{a}} == {{b}}`,
			values:   map[string]any{"a": "test", "b": "test"},
			expected: true,
		},
		{
			name:     "equality false",
			formula:  `{{a}} == {{b}}`,
			values:   map[string]any{"a": "test", "b": "other"},
			expected: false,
		},
		{
			name:     "not equal true",
			formula:  `{{a}} != {{b}}`,
			values:   map[string]any{"a": "test", "b": "other"},
			expected: true,
		},
		{
			name:     "not equal false",
			formula:  `{{a}} != {{b}}`,
			values:   map[string]any{"a": "test", "b": "test"},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("expected %v (type %T), got %v (type %T)", tt.expected, tt.expected, result, result)
			}
		})
	}
}

func TestFormulaEvaluator_NewFunctions(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
		wantErr  bool
	}{
		// New string functions
		{
			name:     "INCLUDES alias for CONTAINS",
			formula:  `INCLUDES({{text}}, "hello")`,
			values:   map[string]any{"text": "hello world"},
			expected: true,
		},
		{
			name:     "LEN function",
			formula:  `LEN({{text}})`,
			values:   map[string]any{"text": "hello"},
			expected: float64(5),
		},
		{
			name:     "LENGTH alias",
			formula:  `LENGTH({{text}})`,
			values:   map[string]any{"text": "hello"},
			expected: float64(5),
		},
		{
			name:     "TRIM function",
			formula:  `TRIM({{text}})`,
			values:   map[string]any{"text": "  hello  "},
			expected: "hello",
		},
		{
			name:     "REPLACE function",
			formula:  `REPLACE({{text}}, "world", "universe")`,
			values:   map[string]any{"text": "hello world"},
			expected: "hello universe",
		},
		// New mathematical functions
		{
			name:     "MIN with 2 args",
			formula:  `MIN({{a}}, {{b}})`,
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(3),
		},
		{
			name:     "MIN with 3 args",
			formula:  `MIN({{a}}, {{b}}, {{c}})`,
			values:   map[string]any{"a": 5, "b": 3, "c": 7},
			expected: float64(3),
		},
		{
			name:     "MAX with 2 args",
			formula:  `MAX({{a}}, {{b}})`,
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(5),
		},
		{
			name:     "MAX with 3 args",
			formula:  `MAX({{a}}, {{b}}, {{c}})`,
			values:   map[string]any{"a": 5, "b": 3, "c": 7},
			expected: float64(7),
		},
		{
			name:     "ABS positive",
			formula:  `ABS({{num}})`,
			values:   map[string]any{"num": 5},
			expected: float64(5),
		},
		{
			name:     "ABS negative via subtraction",
			formula:  `ABS(0 - {{num}})`,
			values:   map[string]any{"num": 5},
			expected: float64(5),
		},
		{
			name:     "ROUND with no decimals",
			formula:  `ROUND({{num}})`,
			values:   map[string]any{"num": 5.7},
			expected: float64(6),
		},
		{
			name:     "ROUND with 2 decimals",
			formula:  `ROUND({{num}}, 2)`,
			values:   map[string]any{"num": 5.678},
			expected: float64(5.68),
		},
		{
			name:     "FLOOR function",
			formula:  `FLOOR({{num}})`,
			values:   map[string]any{"num": 5.9},
			expected: float64(5),
		},
		{
			name:     "CEIL function",
			formula:  `CEIL({{num}})`,
			values:   map[string]any{"num": 5.1},
			expected: float64(6),
		},
		// New logical functions
		{
			name:     "NOT function - true",
			formula:  `NOT({{val}} == "false")`,
			values:   map[string]any{"val": "false"},
			expected: false,
		},
		{
			name:     "NOT function - false",
			formula:  `NOT({{val}} == "true")`,
			values:   map[string]any{"val": "false"},
			expected: true,
		},
		{
			name:     "AND function - all true",
			formula:  `AND({{a}} == "true", {{b}} == "true", {{c}} == "true")`,
			values:   map[string]any{"a": "true", "b": "true", "c": "true"},
			expected: true,
		},
		{
			name:     "AND function - one false",
			formula:  `AND({{a}} == "true", {{b}} == "true", {{c}} == "true")`,
			values:   map[string]any{"a": "true", "b": "false", "c": "true"},
			expected: false,
		},
		{
			name:     "OR function - all false",
			formula:  `OR({{a}} == "true", {{b}} == "true")`,
			values:   map[string]any{"a": "false", "b": "false"},
			expected: false,
		},
		{
			name:     "OR function - one true",
			formula:  `OR({{a}} == "false", {{b}} == "true")`,
			values:   map[string]any{"a": "false", "b": "true"},
			expected: true,
		},
		// New comparison operators (wrapped in IF for proper evaluation)
		{
			name:     "less than - true",
			formula:  `IF({{a}} < {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 3, "b": 5},
			expected: "yes",
		},
		{
			name:     "less than - false",
			formula:  `IF({{a}} < {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 5, "b": 3},
			expected: "no",
		},
		{
			name:     "greater than - true",
			formula:  `IF({{a}} > {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 5, "b": 3},
			expected: "yes",
		},
		{
			name:     "greater than - false",
			formula:  `IF({{a}} > {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 3, "b": 5},
			expected: "no",
		},
		{
			name:     "less than or equal - equal",
			formula:  `IF({{a}} <= {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 5, "b": 5},
			expected: "yes",
		},
		{
			name:     "less than or equal - less",
			formula:  `IF({{a}} <= {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 3, "b": 5},
			expected: "yes",
		},
		{
			name:     "greater than or equal - equal",
			formula:  `IF({{a}} >= {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 5, "b": 5},
			expected: "yes",
		},
		{
			name:     "greater than or equal - greater",
			formula:  `IF({{a}} >= {{b}}, "yes", "no")`,
			values:   map[string]any{"a": 7, "b": 5},
			expected: "yes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("expected %v (type %T), got %v (type %T)", tt.expected, tt.expected, result, result)
			}
		})
	}
}

func TestFormulaEvaluator_DocumentationExamples(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "Seniority scoring",
			formula:  `IF({{Seniority}} == "C-Level", 10, IF({{Seniority}} == "VP", 8, IF({{Seniority}} == "Director", 6, 4)))`,
			values:   map[string]any{"Seniority": "VP"},
			expected: float64(8), // Unified pkg/formula returns numbers as float64
		},
		{
			name:     "Decision maker classification",
			formula:  `IF(CONTAINS({{Job_Title}}, "VP") OR CONTAINS({{Job_Title}}, "Chief"), "Decision Maker", "Non-Decision Maker")`,
			values:   map[string]any{"Job_Title": "VP of Sales"},
			expected: "Decision Maker",
		},
		{
			name:     "Company size categorization - SMB",
			formula:  `IF({{Employee_Count}} < 50, "SMB", IF({{Employee_Count}} < 500, "Mid-Market", "Enterprise"))`,
			values:   map[string]any{"Employee_Count": 30},
			expected: "SMB",
		},
		{
			name:     "Company size categorization - Mid-Market",
			formula:  `IF({{Employee_Count}} < 50, "SMB", IF({{Employee_Count}} < 500, "Mid-Market", "Enterprise"))`,
			values:   map[string]any{"Employee_Count": 200},
			expected: "Mid-Market",
		},
		{
			name:     "Company size categorization - Enterprise",
			formula:  `IF({{Employee_Count}} < 50, "SMB", IF({{Employee_Count}} < 500, "Mid-Market", "Enterprise"))`,
			values:   map[string]any{"Employee_Count": 1000},
			expected: "Enterprise",
		},
		{
			name:     "Email domain classification",
			formula:  `IF(CONTAINS({{Domain}}, "gmail") OR CONTAINS({{Domain}}, "yahoo"), "Personal", "Work")`,
			values:   map[string]any{"Domain": "user@gmail.com"},
			expected: "Personal",
		},
		{
			name:     "Scoring system with MIN",
			formula:  `({{Open_Rate}} * 40) + ({{Click_Rate}} * 40) + (MIN({{Tenure_Days}} / 365, 1) * 20)`,
			values:   map[string]any{"Open_Rate": 0.5, "Click_Rate": 0.3, "Tenure_Days": 730},
			expected: float64(52), // (0.5*40) + (0.3*40) + (1*20) = 20 + 12 + 20 = 52
		},
		{
			name:     "Complex decision tree",
			formula:  `IF({{Tier}} == "1" AND {{Temperature}} == "Hot", "Sales Call", IF({{Tier}} == "1" AND {{Temperature}} == "Warm", "Demo Offer", "Email Nurture"))`,
			values:   map[string]any{"Tier": "1", "Temperature": "Hot"},
			expected: "Sales Call",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("expected %v (type %T), got %v (type %T)", tt.expected, tt.expected, result, result)
			}
		})
	}
}

func TestFormulaEvaluator_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
		wantErr  bool
	}{
		{
			name:     "null value handling in string template",
			formula:  `Value: {{missing}}`,
			values:   map[string]any{},
			expected: "Value: ", // Missing values are replaced with empty string in templates
		},
		{
			name:     "empty string template",
			formula:  "",
			values:   map[string]any{},
			expected: "",
		},
		{
			name:    "division by zero",
			formula: `{{a}} / 0`,
			values:  map[string]any{"a": 10},
			wantErr: true,
		},
		{
			name:     "string to number conversion in arithmetic",
			formula:  `{{a}} + {{b}}`,
			values:   map[string]any{"a": "5", "b": "3"},
			expected: float64(8),
		},
		{
			name:     "nested function calls",
			formula:  `UPPER(CONCAT({{first}}, " ", LOWER({{last}})))`,
			values:   map[string]any{"first": "john", "last": "DOE"},
			expected: "JOHN DOE",
		},
		{
			name:     "whitespace in formulas",
			formula:  `IF(  {{a}}  ==  "test"  ,  "yes"  ,  "no"  )`,
			values:   map[string]any{"a": "test"},
			expected: "yes",
		},
		{
			name:     "IF with comparison",
			formula:  `IF({{num}} > 5, "high", "low")`,
			values:   map[string]any{"num": 10},
			expected: "high",
		},
		// Test negative number handling in math functions
		{
			name:     "ROUND with negative number",
			formula:  `ROUND(0 - {{num}}, 1)`,
			values:   map[string]any{"num": 2.75},
			expected: float64(-2.8),
		},
		{
			name:     "FLOOR with negative number",
			formula:  `FLOOR(0 - {{num}})`,
			values:   map[string]any{"num": 2.5},
			expected: float64(-3),
		},
		{
			name:     "CEIL with negative number",
			formula:  `CEIL(0 - {{num}})`,
			values:   map[string]any{"num": 2.5},
			expected: float64(-2),
		},
		{
			name:     "ABS with negative number",
			formula:  `ABS(0 - {{num}})`,
			values:   map[string]any{"num": 5.5},
			expected: float64(5.5),
		},
		{
			name:    "ROUND with negative decimals should error",
			formula: `ROUND({{num}}, 0 - 2)`,
			values:  map[string]any{"num": 1234},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("expected %v (type %T), got %v (type %T)", tt.expected, tt.expected, result, result)
			}
		})
	}
}

func TestFormulaBugReport(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "BUG: numeric addition with placeholders",
			formula:  "{{column1}} + {{column2}}",
			values:   map[string]any{"column1": 2, "column2": 1},
			expected: float64(3),
		},
		{
			name:     "BUG: string values with arithmetic operator",
			formula:  "{{column1}} + {{column2}}",
			values:   map[string]any{"column1": "Harvey", "column2": "Specter"},
			expected: "HarveySpecter", // Should it concatenate or error?
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			t.Logf("Formula: %s", tt.formula)
			t.Logf("Values: %v", tt.values)
			t.Logf("Result: %v (type: %T)", result, result)
			t.Logf("Expected: %v (type: %T)", tt.expected, tt.expected)
			if err != nil {
				t.Logf("Error: %v", err)
			}
		})
	}
}

func TestArithmeticWithoutSpaces(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "addition with spaces",
			formula:  "{{a}} + {{b}}",
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(8),
		},
		{
			name:     "addition without spaces",
			formula:  "{{a}}+{{b}}",
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(8),
		},
		{
			name:     "addition with minimal spaces",
			formula:  "{{a}}+ {{b}}",
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(8),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			t.Logf("Formula: '%s'", tt.formula)
			t.Logf("Result: %v (type: %T)", result, result)
			t.Logf("Expected: %v (type: %T)", tt.expected, tt.expected)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestStringTemplatesWithOperatorLikeChars(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "string template with plus sign in text",
			formula:  "Email: {{email}}+tag@example.com",
			values:   map[string]any{"email": "user"},
			expected: "Email: user+tag@example.com",
		},
		{
			name:     "string template with minus in text",
			formula:  "Name: {{name}}-suffix",
			values:   map[string]any{"name": "John"},
			expected: "Name: John-suffix",
		},
		{
			name:     "string template with asterisk",
			formula:  "Status: {{status}} *active*",
			values:   map[string]any{"status": "Current"},
			expected: "Status: Current *active*",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestArithmeticWithLiterals(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "literal addition",
			formula:  "1+2",
			values:   map[string]any{},
			expected: float64(3),
		},
		{
			name:     "literal with placeholder",
			formula:  "10+{{value}}",
			values:   map[string]any{"value": 5},
			expected: float64(15),
		},
		{
			name:     "placeholder with literal",
			formula:  "{{value}}+20",
			values:   map[string]any{"value": 10},
			expected: float64(30),
		},
		{
			name:     "complex expression no spaces",
			formula:  "{{a}}+{{b}}*2",
			values:   map[string]any{"a": 5, "b": 3},
			expected: float64(11), // 5 + (3*2) = 11
		},
		{
			name:     "all operators without spaces",
			formula:  "{{a}}-{{b}}",
			values:   map[string]any{"a": 10, "b": 3},
			expected: float64(7),
		},
		{
			name:     "multiplication without spaces",
			formula:  "{{a}}*{{b}}",
			values:   map[string]any{"a": 4, "b": 5},
			expected: float64(20),
		},
		{
			name:     "division without spaces",
			formula:  "{{a}}/{{b}}",
			values:   map[string]any{"a": 20, "b": 4},
			expected: float64(5),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestWeightedScoreFormula(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "weighted score with literals",
			formula:  "(5*5) + (5*6) + (9*7)",
			values:   map[string]any{},
			expected: float64(118), // 25 + 30 + 63 = 118
		},
		{
			name:     "weighted score with placeholders",
			formula:  "({{a}}*5) + ({{b}}*6) + ({{c}}*7)",
			values:   map[string]any{"a": 5, "b": 5, "c": 9},
			expected: float64(118), // (5*5) + (5*6) + (9*7) = 25 + 30 + 63 = 118
		},
		{
			name:     "weighted score no spaces",
			formula:  "({{a}}*5)+({{b}}*6)+({{c}}*7)",
			values:   map[string]any{"a": 5, "b": 5, "c": 9},
			expected: float64(118),
		},
		{
			name:     "weighted score mixed spacing",
			formula:  "({{a}} * 5)+({{b}} * 6)+({{c}} * 7)",
			values:   map[string]any{"a": 5, "b": 5, "c": 9},
			expected: float64(118),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			t.Logf("Formula: %s", tt.formula)
			t.Logf("Values: %v", tt.values)
			t.Logf("Result: %v (type: %T)", result, result)
			t.Logf("Expected: %v", tt.expected)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestSingleEqualsComparison(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "single equals comparison - true",
			formula:  `IF({{column}} = "Bill", "Domestic", "International")`,
			values:   map[string]any{"column": "Bill"},
			expected: "Domestic",
		},
		{
			name:     "single equals comparison - false",
			formula:  `IF({{column}} = "Bill", "Domestic", "International")`,
			values:   map[string]any{"column": "John"},
			expected: "International",
		},
		{
			name:     "single equals with numbers",
			formula:  `IF({{age}} = 18, "Adult", "Minor")`,
			values:   map[string]any{"age": 18},
			expected: "Adult",
		},
		{
			name:     "double equals still works",
			formula:  `IF({{column}} == "Bill", "Domestic", "International")`,
			values:   map[string]any{"column": "Bill"},
			expected: "Domestic",
		},
		{
			name:     "direct comparison with single equals",
			formula:  `{{a}} = {{b}}`,
			values:   map[string]any{"a": 5, "b": 5},
			expected: true,
		},
		{
			name:     "direct comparison with single equals - false",
			formula:  `{{a}} = {{b}}`,
			values:   map[string]any{"a": 5, "b": 10},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestAmpersandConcatenation(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "ampersand concatenation with strings",
			formula:  `{{first}} & " " & {{last}}`,
			values:   map[string]any{"first": "John", "last": "Doe"},
			expected: "John Doe",
		},
		{
			name:     "ampersand concatenation with numbers",
			formula:  `{{a}} & {{b}}`,
			values:   map[string]any{"a": 5, "b": 3},
			expected: "53",
		},
		{
			name:     "ampersand concatenation mixed types",
			formula:  `{{name}} & " is " & {{age}} & " years old"`,
			values:   map[string]any{"name": "Alice", "age": 25},
			expected: "Alice is 25 years old",
		},
		{
			name:     "ampersand with IF",
			formula:  `IF({{status}} = "active", {{name}} & " (Active)", {{name}} & " (Inactive)")`,
			values:   map[string]any{"status": "active", "name": "Bob"},
			expected: "Bob (Active)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConcatenateFunction(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "CONCATENATE function",
			formula:  `CONCATENATE({{first}}, " ", {{last}})`,
			values:   map[string]any{"first": "Jane", "last": "Smith"},
			expected: "Jane Smith",
		},
		{
			name:     "CONCAT still works",
			formula:  `CONCAT({{first}}, " ", {{last}})`,
			values:   map[string]any{"first": "Jane", "last": "Smith"},
			expected: "Jane Smith",
		},
		{
			name:     "CONCATENATE with numbers",
			formula:  `CONCATENATE("Total: ", {{count}})`,
			values:   map[string]any{"count": 42},
			expected: "Total: 42",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestFormulaEvaluator_DotNotation(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
		wantErr  bool
	}{
		// Basic property access
		{
			name:    "simple property access - string template",
			formula: "{{user}}.email",
			values: map[string]any{
				"user": map[string]any{
					"name":  "John Doe",
					"email": "john@example.com",
				},
			},
			expected: "john@example.com",
		},
		{
			name:    "simple property access - formula",
			formula: `{{user}}.email == "john@example.com"`,
			values: map[string]any{
				"user": map[string]any{
					"name":  "John Doe",
					"email": "john@example.com",
				},
			},
			expected: true,
		},
		// Nested property access
		{
			name:    "nested property access",
			formula: "{{data}}.profile.name",
			values: map[string]any{
				"data": map[string]any{
					"profile": map[string]any{
						"name": "Jane Smith",
						"age":  30,
					},
				},
			},
			expected: "Jane Smith",
		},
		{
			name:    "deeply nested property access",
			formula: "{{response}}.data.user.address.city",
			values: map[string]any{
				"response": map[string]any{
					"data": map[string]any{
						"user": map[string]any{
							"address": map[string]any{
								"city":    "New York",
								"country": "USA",
							},
						},
					},
				},
			},
			expected: "New York",
		},
		// Property access with functions
		{
			name:    "property access with LOWER function",
			formula: `LOWER({{user}}.email)`,
			values: map[string]any{
				"user": map[string]any{
					"email": "JOHN@EXAMPLE.COM",
				},
			},
			expected: "john@example.com",
		},
		{
			name:    "property access with CONCAT",
			formula: `CONCAT({{user}}.first, " ", {{user}}.last)`,
			values: map[string]any{
				"user": map[string]any{
					"first": "John",
					"last":  "Doe",
				},
			},
			expected: "John Doe",
		},
		{
			name:    "property access with IF",
			formula: `IF({{user}}.verified == "true", "Verified", "Not Verified")`,
			values: map[string]any{
				"user": map[string]any{
					"verified": "true",
				},
			},
			expected: "Verified",
		},
		// Mixed property access and regular placeholders
		{
			name:    "mixed property and regular placeholder",
			formula: `{{name}}: {{user}}.email`,
			values: map[string]any{
				"name": "Contact",
				"user": map[string]any{
					"email": "test@example.com",
				},
			},
			expected: "Contact: test@example.com",
		},
		// Property access with numbers
		{
			name:    "property access with numeric value",
			formula: "{{user}}.age",
			values: map[string]any{
				"user": map[string]any{
					"age": 30,
				},
			},
			expected: 30, // Will be int, not float64
		},
		{
			name:    "property access with arithmetic",
			formula: `({{user}}.age + 5)`,
			values: map[string]any{
				"user": map[string]any{
					"age": 25,
				},
			},
			expected: float64(30),
		},
		// Property access with boolean
		{
			name:    "property access with boolean",
			formula: "{{user}}.active",
			values: map[string]any{
				"user": map[string]any{
					"active": true,
				},
			},
			expected: true,
		},
		// Null/missing property handling
		{
			name:    "missing property returns null in string template",
			formula: "{{user}}.missing",
			values: map[string]any{
				"user": map[string]any{
					"name": "John",
				},
			},
			expected: "",
		},
		{
			name:     "missing column returns null",
			formula:  "{{missing}}.property",
			values:   map[string]any{},
			expected: "",
		},
		// Real-world use case: row_response with email
		{
			name:    "real world: accessing email from row_response",
			formula: "{{colId}}.email",
			values: map[string]any{
				"colId": map[string]any{
					"email":      "user@texau.com",
					"first_name": "John",
					"last_name":  "Doe",
				},
			},
			expected: "user@texau.com",
		},
		{
			name:    "real world: combining multiple properties from row_response",
			formula: `CONCAT({{profile}}.first_name, " ", {{profile}}.last_name)`,
			values: map[string]any{
				"profile": map[string]any{
					"first_name": "Jane",
					"last_name":  "Smith",
					"email":      "jane@example.com",
				},
			},
			expected: "Jane Smith",
		},
		// Edge cases
		{
			name:    "empty map at property path",
			formula: "{{data}}.nested.property",
			values: map[string]any{
				"data": map[string]any{
					"nested": map[string]any{},
				},
			},
			expected: "",
		},
		{
			name:    "property access with special characters in value",
			formula: "{{data}}.message",
			values: map[string]any{
				"data": map[string]any{
					"message": "Hello, World! @#$%",
				},
			},
			expected: "Hello, World! @#$%",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v (type %T), want %v (type %T)", result, result, tt.expected, tt.expected)
			}
		})
	}
}

func TestFormulaEvaluator_COALESCE(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
		wantErr  bool
	}{
		// Basic COALESCE functionality
		{
			name:     "COALESCE returns first non-null value",
			formula:  `COALESCE(NULL, NULL, "first value", "second value")`,
			values:   map[string]any{},
			expected: "first value",
		},
		{
			name:     "COALESCE returns first value if non-null",
			formula:  `COALESCE("first", "second", "third")`,
			values:   map[string]any{},
			expected: "first",
		},
		{
			name:     "COALESCE returns last value if all null",
			formula:  `COALESCE(NULL, NULL, NULL)`,
			values:   map[string]any{},
			expected: nil,
		},
		{
			name:     "COALESCE with single argument",
			formula:  `COALESCE("only value")`,
			values:   map[string]any{},
			expected: "only value",
		},
		// COALESCE with placeholders
		{
			name:     "COALESCE with placeholder - first non-null",
			formula:  `COALESCE({{col1}}, {{col2}}, {{col3}})`,
			values:   map[string]any{"col1": nil, "col2": nil, "col3": "value"},
			expected: "value",
		},
		{
			name:     "COALESCE with placeholder - first has value",
			formula:  `COALESCE({{col1}}, {{col2}}, {{col3}})`,
			values:   map[string]any{"col1": "first", "col2": "second", "col3": "third"},
			expected: "first",
		},
		// COALESCE with dot notation (your use case!)
		{
			name:    "COALESCE with dot notation - user example",
			formula: `COALESCE(NULL, NULL, NULL, "W3Schools.com", NULL, {{user}}.email)`,
			values: map[string]any{
				"user": map[string]any{
					"email": "user@example.com",
				},
			},
			expected: "W3Schools.com",
		},
		{
			name:    "COALESCE with dot notation - all null before email",
			formula: `COALESCE(NULL, NULL, NULL, NULL, {{user}}.email)`,
			values: map[string]any{
				"user": map[string]any{
					"email": "user@example.com",
				},
			},
			expected: "user@example.com",
		},
		{
			name:    "COALESCE with dot notation - email is null",
			formula: `COALESCE(NULL, {{user}}.email, "default")`,
			values: map[string]any{
				"user": map[string]any{
					"name": "John",
				},
			},
			expected: "default",
		},
		{
			name:    "COALESCE with nested dot notation",
			formula: `COALESCE({{data}}.fallback, {{data}}.user.email, "no-email@example.com")`,
			values: map[string]any{
				"data": map[string]any{
					"fallback": nil,
					"user": map[string]any{
						"email": "actual@example.com",
					},
				},
			},
			expected: "actual@example.com",
		},
		// COALESCE with mixed types
		{
			name:     "COALESCE with numbers",
			formula:  `COALESCE(NULL, 42, 100)`,
			values:   map[string]any{},
			expected: float64(42), // Unified pkg/formula returns numbers as float64
		},
		{
			name:     "COALESCE with booleans",
			formula:  `COALESCE(NULL, TRUE, FALSE)`,
			values:   map[string]any{},
			expected: true,
		},
		// COALESCE with empty strings
		{
			name:     "COALESCE treats empty string as null",
			formula:  `COALESCE("", "default")`,
			values:   map[string]any{},
			expected: "default",
		},
		// Real-world use cases
		{
			name:    "real world: fallback for missing email",
			formula: `COALESCE({{primary}}.email, {{secondary}}.email, "no-email@example.com")`,
			values: map[string]any{
				"primary":   map[string]any{},
				"secondary": map[string]any{},
			},
			expected: "no-email@example.com",
		},
		{
			name:    "real world: first source has email",
			formula: `COALESCE({{primary}}.email, {{secondary}}.email, "no-email@example.com")`,
			values: map[string]any{
				"primary": map[string]any{
					"email": "primary@example.com",
				},
				"secondary": map[string]any{
					"email": "secondary@example.com",
				},
			},
			expected: "primary@example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("FAIL: got %v (type %T), want %v (type %T)", result, result, tt.expected, tt.expected)
			}
		})
	}
}

func TestParseNumber_CurrencyAndCommas(t *testing.T) {
	validTests := []struct {
		name     string
		input    string
		expected float64
	}{
		{name: "plain integer", input: "42", expected: 42},
		{name: "trimmed whitespace", input: "  79.99  ", expected: 79.99},
		{name: "currency decimal", input: "$79.99", expected: 79.99},
		{name: "currency with whitespace", input: "  $79.99 ", expected: 79.99},
		{name: "currency with space after symbol", input: "$ 79.99", expected: 79.99},
		{name: "currency thousands", input: "$2,000", expected: 2000},
		{name: "currency thousands with decimals", input: "$2,500.50", expected: 2500.5},
		{name: "negative with comma", input: "-1,200", expected: -1200},
		{name: "negative before currency", input: "-$1,200.50", expected: -1200.5},
		{name: "currency before negative", input: "$-1,200.50", expected: -1200.5},
		{name: "positive before currency", input: "+$1,200", expected: 1200},
		{name: "millions with commas", input: "$1,000,000.25", expected: 1000000.25},
		{name: "leading decimal with currency", input: "$.50", expected: 0.5},
	}

	for _, tt := range validTests {
		t.Run("valid/"+tt.name, func(t *testing.T) {
			got, err := parseNumber(tt.input)
			if err != nil {
				t.Fatalf("parseNumber(%q) unexpected error: %v", tt.input, err)
			}
			if got != tt.expected {
				t.Errorf("parseNumber(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}

	invalidInputs := []struct {
		name  string
		input string
	}{
		{name: "empty", input: ""},
		{name: "whitespace only", input: "   "},
		{name: "alpha", input: "abc"},
		{name: "currency alpha", input: "$abc"},
		{name: "bare currency", input: "$"},
		{name: "negative currency only", input: "-$"},
		{name: "currency negative only", input: "$-"},
		{name: "double currency", input: "$$100"},
		{name: "double sign around currency", input: "-$-100"},
		{name: "double comma", input: "12,,34"},
		{name: "leading comma", input: ",123"},
		{name: "trailing comma", input: "123,"},
		{name: "two digits after comma", input: "1,23"},
		{name: "four digits before comma", input: "1234,567"},
		{name: "comma in fraction", input: "1,234.56,7"},
		{name: "multiple dots", input: "12.34.56"},
		{name: "bare dot", input: "."},
		{name: "currency dot", input: "$."},
		{name: "trailing text", input: "$1,200 USD"},
	}

	for _, tt := range invalidInputs {
		t.Run("invalid/"+tt.name, func(t *testing.T) {
			if got, err := parseNumber(tt.input); err == nil {
				t.Errorf("parseNumber(%q) = %v, expected error", tt.input, got)
			}
		})
	}
}

func TestFormulaEvaluator_CurrencyBreakEvenAndCoalesce(t *testing.T) {
	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
		wantErr  bool
	}{
		{
			name:    "units_needed_to_break_even with currency strings",
			formula: `CEIL({{service_price_usd}} / MAX({{unit_price_usd}}, 1))`,
			values: map[string]any{
				"service_price_usd": "$2,000",
				"unit_price_usd":    "$79.99",
			},
			expected: float64(26),
		},
		{
			name:    "units_needed_to_break_even with zero unit price falls back to MAX(..., 1)",
			formula: `CEIL({{service_price_usd}} / MAX({{unit_price_usd}}, 1))`,
			values: map[string]any{
				"service_price_usd": "$2,500.50",
				"unit_price_usd":    "$0.00",
			},
			expected: float64(2501),
		},
		{
			name:    "COALESCE fallback with nil and empty currency inputs",
			formula: `CEIL(COALESCE({{service_price_usd}}, "$2,000") / MAX(COALESCE({{unit_price_usd}}, "$79.99"), 1))`,
			values: map[string]any{
				"service_price_usd": nil,
				"unit_price_usd":    "",
			},
			expected: float64(26),
		},
		{
			name:     "COALESCE fallback to numeric zero with missing currency inputs",
			formula:  `CEIL(COALESCE({{service_price_usd}}, 0) / MAX(COALESCE({{unit_price_usd}}, 1), 1))`,
			values:   map[string]any{},
			expected: float64(0),
		},
		{
			name:    "COALESCE selects first non-empty currency input",
			formula: `COALESCE({{primary_price}}, {{secondary_price}}, "$1,500")`,
			values: map[string]any{
				"primary_price":   "",
				"secondary_price": "$2,500.50",
			},
			expected: "$2,500.50",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("got %v (type %T), want %v (type %T)", result, result, tt.expected, tt.expected)
			}
		})
	}
}

func TestFormulaEvaluator_QuotesAndParensHardening(t *testing.T) {
	t.Run("valueToFormulaString escapes quotes and backslashes for strings and default types", func(t *testing.T) {
		fe := NewFormulaEvaluator(nil)

		gotStr := fe.valueToFormulaString(`Acme "Pro" \ (Inc)`)
		wantStr := `"Acme \"Pro\" \\ (Inc)"`
		if gotStr != wantStr {
			t.Errorf("string: got %s, want %s", gotStr, wantStr)
		}

		gotSlice := fe.valueToFormulaString([]string{`a"b`, `c\d`})
		wantSlice := `"[a\"b c\\d]"`
		if gotSlice != wantSlice {
			t.Errorf("slice: got %s, want %s", gotSlice, wantSlice)
		}

		gotMap := fe.valueToFormulaString(map[string]string{"k": `v"1\2`})
		wantMap := `"map[k:v\"1\\2]"`
		if gotMap != wantMap {
			t.Errorf("map: got %s, want %s", gotMap, wantMap)
		}
	})

	t.Run("findMatchingParen ignores parens inside quoted strings and respects escapes", func(t *testing.T) {
		fe := NewFormulaEvaluator(nil)

		cases := []struct {
			name  string
			input string
			want  int
		}{
			{
				name:  "balanced parens inside string",
				input: `LOWER("Acme (Inc)"), "acme")`,
				want:  len(`LOWER("Acme (Inc)"), "acme")`) - 1,
			},
			{
				name:  "unmatched open paren inside string",
				input: `LOWER("Acme (Inc"), "acme")`,
				want:  len(`LOWER("Acme (Inc"), "acme")`) - 1,
			},
			{
				name:  "unmatched close paren inside string",
				input: `LOWER("Acme Inc)"), "acme")`,
				want:  len(`LOWER("Acme Inc)"), "acme")`) - 1,
			},
			{
				name:  "escaped quotes around parens",
				input: `LOWER("Acme \"(Inc)\""), "acme")`,
				want:  len(`LOWER("Acme \"(Inc)\""), "acme")`) - 1,
			},
			{
				name:  "escaped backslash before closing quote",
				input: `LOWER("Acme \\"), "acme")`,
				want:  len(`LOWER("Acme \\"), "acme")`) - 1,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if got := fe.findMatchingParen(tc.input); got != tc.want {
					t.Errorf("findMatchingParen(%q) = %d, want %d", tc.input, got, tc.want)
				}
			})
		}
	})

	tests := []struct {
		name     string
		formula  string
		values   map[string]any
		expected any
	}{
		{
			name:     "literal parens inside string in nested function",
			formula:  `CONTAINS(LOWER("Acme (Inc)"), "acme")`,
			values:   map[string]any{},
			expected: true,
		},
		{
			name:     "unmatched open paren literal inside string",
			formula:  `CONTAINS(LOWER("Acme (Inc"), "acme")`,
			values:   map[string]any{},
			expected: true,
		},
		{
			name:    "interpolated string with quotes, backslashes, and unmatched parens",
			formula: `CONTAINS(LOWER({{company}}), "acme")`,
			values: map[string]any{
				"company": `Acme "Pro" (Inc \ Lab`,
			},
			expected: true,
		},
		{
			name:    "interpolated map with quotes, backslashes, and parens",
			formula: `CONTAINS(LOWER({{meta}}), "acme")`,
			values: map[string]any{
				"meta": map[string]string{"name": `Acme "Pro" (Inc) \ Lab`},
			},
			expected: true,
		},
		{
			name:    "concatenation when string ends with backslash",
			formula: `{{left}} & {{right}}`,
			values: map[string]any{
				"left":  `C:\dir\`,
				"right": `"quoted"(1)`,
			},
			expected: `C:\dir\"quoted"(1)`,
		},
		{
			name:     "comparison with unmatched open paren inside quoted strings",
			formula:  `"Acme (Inc" == "Acme (Inc"`,
			values:   map[string]any{},
			expected: true,
		},
		{
			name:     "comparison with operator substring inside quoted string - false",
			formula:  `"a == b" == "c"`,
			values:   map[string]any{},
			expected: false,
		},
		{
			name:     "comparison with operator substring inside quoted string - true",
			formula:  `"a == b" == "a == b"`,
			values:   map[string]any{},
			expected: true,
		},
		{
			name:    "IF comparison with interpolated unmatched paren and escaped backslash",
			formula: `IF({{name}} == "Acme (Inc\\", "match", "no")`,
			values: map[string]any{
				"name": `Acme (Inc\`,
			},
			expected: "match",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewFormulaEvaluator(tt.values)
			result, err := evaluator.Evaluate(tt.formula)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("got %v (type %T), want %v (type %T)", result, result, tt.expected, tt.expected)
			}
		})
	}
}

func TestFormulaEvaluator_ReferenceStringLimit(t *testing.T) {
	const limit = 1 << 20
	for _, size := range []int{limit, limit + 1} {
		value := strings.Repeat("x", size)
		got, err := NewFormulaEvaluator(map[string]any{"text": value}).Evaluate("{{text}}")
		if size == limit && (err != nil || got != value) {
			t.Errorf("result at the limit was rejected: %v", err)
		}
		if size > limit && (err == nil || got != nil) {
			t.Error("result above the limit was accepted")
		}
	}
}

func TestFormulaEvaluator_LookupPanic_ReturnsError(t *testing.T) {
	fe := NewFormulaEvaluator(nil)
	fe.SetSuppressionChecker("workspace", func(context.Context, string, string, string) (bool, error) {
		panic("test callback")
	})
	defer func() {
		if recover() != nil {
			t.Error("lookup panic escaped formula evaluation")
		}
	}()
	got, err := fe.Evaluate(`IS_SUPPRESSED("user@example.com")`)
	if got != nil || err == nil {
		t.Errorf("expected a failed evaluation, got %v, %v", got, err)
	}
}
