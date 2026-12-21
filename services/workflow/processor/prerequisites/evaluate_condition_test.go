package prerequisites

import (
	"context"
	"testing"
)

func TestEvaluator_EvaluateCondition(t *testing.T) {
	evaluator := NewEvaluator()

	tests := []struct {
		name      string
		condition string
		data      map[string]any
		expected  bool
		wantErr   bool
	}{
		// Empty condition tests
		{
			name:      "empty condition always passes",
			condition: "",
			data:      map[string]any{},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "whitespace only condition passes",
			condition: "   ",
			data:      map[string]any{},
			expected:  true,
			wantErr:   false,
		},
		// Basic equality tests
		{
			name:      "string equality - true",
			condition: `{{email}} == "test@example.com"`,
			data:      map[string]any{"email": "test@example.com"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "string equality - false",
			condition: `{{email}} == "test@example.com"`,
			data:      map[string]any{"email": "other@example.com"},
			expected:  false,
			wantErr:   false,
		},
		// Null comparisons
		{
			name:      "null equality - both null",
			condition: `{{email}} == null`,
			data:      map[string]any{"email": nil},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "null inequality - value not null",
			condition: `{{email}} != null`,
			data:      map[string]any{"email": "test@example.com"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "null inequality - value is null",
			condition: `{{email}} != null`,
			data:      map[string]any{"email": nil},
			expected:  false,
			wantErr:   false,
		},
		{
			name:      "missing column treated as null",
			condition: `{{missing}} == null`,
			data:      map[string]any{},
			expected:  true,
			wantErr:   false,
		},
		// String comparisons
		{
			name:      "not equal strings - true",
			condition: `{{status}} != "inactive"`,
			data:      map[string]any{"status": "active"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "not equal strings - false",
			condition: `{{status}} != "active"`,
			data:      map[string]any{"status": "active"},
			expected:  false,
			wantErr:   false,
		},
		{
			name:      "empty string equality",
			condition: `{{name}} == ""`,
			data:      map[string]any{"name": ""},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "empty string inequality",
			condition: `{{name}} != ""`,
			data:      map[string]any{"name": "John"},
			expected:  true,
			wantErr:   false,
		},
		// Numeric equality comparisons
		{
			name:      "numeric equality - equal",
			condition: `{{age}} == "25"`,
			data:      map[string]any{"age": 25},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "numeric equality - not equal",
			condition: `{{age}} == "18"`,
			data:      map[string]any{"age": 25},
			expected:  false,
			wantErr:   false,
		},
		// Logical AND tests
		{
			name:      "AND - both true",
			condition: `{{email}} != null && {{email}} != ""`,
			data:      map[string]any{"email": "test@example.com"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "AND - first false",
			condition: `{{email}} != null && {{email}} != ""`,
			data:      map[string]any{"email": nil},
			expected:  false,
			wantErr:   false,
		},
		{
			name:      "AND - second false",
			condition: `{{email}} != null && {{email}} != ""`,
			data:      map[string]any{"email": ""},
			expected:  false,
			wantErr:   false,
		},
		{
			name:      "AND - both false",
			condition: `{{email}} == "test" && {{name}} == "John"`,
			data:      map[string]any{"email": "other", "name": "Jane"},
			expected:  false,
			wantErr:   false,
		},
		// Logical OR tests
		{
			name:      "OR - both true",
			condition: `{{status}} == "active" || {{verified}} == "true"`,
			data:      map[string]any{"status": "active", "verified": "true"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "OR - first true",
			condition: `{{status}} == "active" || {{verified}} == "true"`,
			data:      map[string]any{"status": "active", "verified": "false"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "OR - second true",
			condition: `{{status}} == "active" || {{verified}} == "true"`,
			data:      map[string]any{"status": "inactive", "verified": "true"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "OR - both false",
			condition: `{{status}} == "active" || {{verified}} == "true"`,
			data:      map[string]any{"status": "inactive", "verified": "false"},
			expected:  false,
			wantErr:   false,
		},
		// Complex logical expressions
		{
			name:      "complex AND OR combination",
			condition: `{{email}} != null && {{email}} != "" || {{phone}} != null`,
			data:      map[string]any{"email": "", "phone": "123456"},
			expected:  true,
			wantErr:   false,
		},
		{
			name:      "multiple ANDs",
			condition: `{{a}} == "1" && {{b}} == "2" && {{c}} == "3"`,
			data:      map[string]any{"a": "1", "b": "2", "c": "3"},
			expected:  true,
			wantErr:   false,
		},
		// Parentheses tests
		{
			name:      "parentheses grouping",
			condition: `({{email}} != null)`,
			data:      map[string]any{"email": "test@example.com"},
			expected:  true,
			wantErr:   false,
		},
		// UUID column IDs (with hyphens)
		{
			name:      "UUID column ID",
			condition: `{{550e8400-e29b-41d4-a716-446655440000}} != null`,
			data:      map[string]any{"550e8400-e29b-41d4-a716-446655440000": "value"},
			expected:  true,
			wantErr:   false,
		},
		// Single quotes
		{
			name:      "single quoted string",
			condition: `{{name}} == 'John Doe'`,
			data:      map[string]any{"name": "John Doe"},
			expected:  true,
			wantErr:   false,
		},
		// Boolean values
		{
			name:      "boolean true comparison",
			condition: `{{active}} == "true"`,
			data:      map[string]any{"active": "true"},
			expected:  true,
			wantErr:   false,
		},
		// Error cases
		{
			name:      "invalid operator",
			condition: `{{email}} @ "test"`,
			data:      map[string]any{"email": "test"},
			expected:  false,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := evaluator.EvaluateCondition(tt.condition, tt.data)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestEvaluator_ValidateCondition(t *testing.T) {
	evaluator := NewEvaluator()

	tests := []struct {
		name      string
		condition string
		wantErr   bool
	}{
		{
			name:      "valid condition",
			condition: `{{email}} != null && {{email}} != ""`,
			wantErr:   false,
		},
		{
			name:      "empty condition",
			condition: "",
			wantErr:   false,
		},
		{
			name:      "valid comparison with column and column",
			condition: `{{age}} == {{minAge}}`,
			wantErr:   false,
		},
		{
			name:      "valid OR condition",
			condition: `{{a}} == "1" || {{b}} == "2"`,
			wantErr:   false,
		},
		{
			name:      "invalid syntax - no operator",
			condition: `{{email}} "test"`,
			wantErr:   true,
		},
		{
			name:      "invalid syntax - operator at end",
			condition: `{{email}} ==`,
			wantErr:   true,
		},
		{
			name:      "invalid syntax - operator at start",
			condition: `== "test"`,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := evaluator.ValidateCondition(tt.condition)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
			}
		})
	}
}

func TestToFloat64(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		expected float64
		ok       bool
	}{
		{
			name:     "float64",
			input:    float64(42.5),
			expected: 42.5,
			ok:       true,
		},
		{
			name:     "float32",
			input:    float32(42.5),
			expected: 42.5,
			ok:       true,
		},
		{
			name:     "int",
			input:    int(42),
			expected: 42.0,
			ok:       true,
		},
		{
			name:     "int32",
			input:    int32(42),
			expected: 42.0,
			ok:       true,
		},
		{
			name:     "int64",
			input:    int64(42),
			expected: 42.0,
			ok:       true,
		},
		{
			name:     "string not convertible",
			input:    "42",
			expected: 0,
			ok:       false,
		},
		{
			name:     "bool not convertible",
			input:    true,
			expected: 0,
			ok:       false,
		},
		{
			name:     "nil not convertible",
			input:    nil,
			expected: 0,
			ok:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := toFloat64(tt.input)

			if ok != tt.ok {
				t.Errorf("Expected ok=%v, got ok=%v", tt.ok, ok)
			}

			if ok && result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestComparisonExpression_IsEqual(t *testing.T) {
	expr := &ComparisonExpression{}

	tests := []struct {
		name     string
		left     any
		right    any
		expected bool
	}{
		{
			name:     "both nil",
			left:     nil,
			right:    nil,
			expected: true,
		},
		{
			name:     "left nil",
			left:     nil,
			right:    "test",
			expected: false,
		},
		{
			name:     "right nil",
			left:     "test",
			right:    nil,
			expected: false,
		},
		{
			name:     "equal strings",
			left:     "test",
			right:    "test",
			expected: true,
		},
		{
			name:     "unequal strings",
			left:     "test1",
			right:    "test2",
			expected: false,
		},
		{
			name:     "equal numbers",
			left:     42,
			right:    42,
			expected: true,
		},
		{
			name:     "unequal numbers",
			left:     42,
			right:    43,
			expected: false,
		},
		{
			name:     "equal booleans",
			left:     true,
			right:    true,
			expected: true,
		},
		{
			name:     "unequal booleans",
			left:     true,
			right:    false,
			expected: false,
		},
		{
			name:     "mixed types - fall back to string comparison",
			left:     42,
			right:    "42",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := expr.isEqual(tt.left, tt.right)
			if result != tt.expected {
				t.Errorf("isEqual(%v, %v) = %v, want %v", tt.left, tt.right, result, tt.expected)
			}
		})
	}
}

func TestLogicalExpression_Evaluate(t *testing.T) {
	tests := []struct {
		name     string
		expr     *LogicalExpression
		data     map[string]any
		expected bool
		wantErr  bool
	}{
		{
			name: "AND short-circuit - first false",
			expr: &LogicalExpression{
				Left: &ComparisonExpression{
					Left:     &ColumnExpression{ColumnID: "a"},
					Operator: "==",
					Right:    &LiteralExpression{Value: "1"},
				},
				Operator: "&&",
				Right: &ComparisonExpression{
					Left:     &ColumnExpression{ColumnID: "b"},
					Operator: "==",
					Right:    &LiteralExpression{Value: "2"},
				},
			},
			data:     map[string]any{"a": "0", "b": "2"},
			expected: false,
			wantErr:  false,
		},
		{
			name: "OR short-circuit - first true",
			expr: &LogicalExpression{
				Left: &ComparisonExpression{
					Left:     &ColumnExpression{ColumnID: "a"},
					Operator: "==",
					Right:    &LiteralExpression{Value: "1"},
				},
				Operator: "||",
				Right: &ComparisonExpression{
					Left:     &ColumnExpression{ColumnID: "b"},
					Operator: "==",
					Right:    &LiteralExpression{Value: "2"},
				},
			},
			data:     map[string]any{"a": "1", "b": "0"},
			expected: true,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := tt.expr.Evaluate(tt.data)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestColumnExpression_Evaluate(t *testing.T) {
	expr := &ColumnExpression{ColumnID: "test"}
	_, err := expr.Evaluate(map[string]any{})

	if err == nil {
		t.Error("Expected error when evaluating column expression alone")
	}
}

func TestLiteralExpression_Evaluate(t *testing.T) {
	expr := &LiteralExpression{Value: "test"}
	_, err := expr.Evaluate(map[string]any{})

	if err == nil {
		t.Error("Expected error when evaluating literal expression alone")
	}
}

func TestValidateCondition_UnifiedFormulaParity(t *testing.T) {
	eval := NewEvaluator()
	if err := eval.ValidateCondition(`{{score}} > 50 AND STATUS({{col}}) == "completed"`); err != nil {
		t.Errorf("expected valid condition, got error: %v", err)
	}
	if err := eval.ValidateCondition(`{{email}} "test"`); err == nil {
		t.Errorf("expected syntax error for trailing string literal")
	}
	if err := eval.ValidateCondition(`{{a}} == 1 {{b}} == 2`); err == nil {
		t.Errorf("expected syntax error for multi-expression condition")
	}
}

func TestEvaluateCondition_LookupPanic_ReturnsError(t *testing.T) {
	e := NewEvaluator()
	e.SetSuppressionChecker("workspace", func(context.Context, string, string, string) (bool, error) {
		panic("test callback")
	})
	defer func() {
		if recover() != nil {
			t.Error("lookup panic escaped condition evaluation")
		}
	}()
	got, err := e.EvaluateCondition(`IS_SUPPRESSED("user@example.com")`, nil)
	if got || err == nil {
		t.Errorf("expected a failed evaluation, got %v, %v", got, err)
	}
}
