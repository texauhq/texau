package utils

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestQA02MatchNumericFilter(t *testing.T) {
	value := any("5000")
	pointer := &value
	for _, test := range []struct {
		actual   any
		operator string
		expected any
		want     bool
	}{
		{pointer, "greater_than", "100", true},
		{json.Number("100.125"), "greater_than", "100", true},
		{(*float64)(nil), "less_than", 100, false},
		{nil, "greater_or_equal", 0, false},
		{"", "less_or_equal", 0, false},
		{"100 people", "greater_than", 20, false},
		{-0.5, "between", []any{"-1", 0}, true},
		{0, "is", "0.00", true},
		{100, "greater_than", "100", false},
	} {
		got, err := MatchNumericFilter(test.actual, test.operator, test.expected)
		require.NoError(t, err)
		require.Equal(t, test.want, got)
	}
	for _, invalid := range []any{nil, "", "100 people", "NaN", "Inf", []any{100}} {
		_, err := MatchNumericFilter(nil, "greater_than", invalid)
		require.Error(t, err)
	}
}

func TestQA02NumericFilterValidation(t *testing.T) {
	_, err := ParseAdvancedFilter(`{"groups":[{"operator":"or","conditions":[{"columnId":"employees","operator":"greater_than","value":"100 people"}]}]}`)
	require.Error(t, err)

	filter, err := ParseAdvancedFilter(`{"conditions":[{"columnId":"employees","operator":"greater_than","value":"2026-12-01"}]}`)
	require.NoError(t, err)
	require.Error(t, ValidateAdvancedFilterForColumns(filter, map[string]string{"employees": "number"}))
	require.NoError(t, ValidateAdvancedFilterForColumns(filter, map[string]string{"employees": "date"}))
}

func TestQA02FilterListCannotExcludeEverythingFromAnEmptyOperand(t *testing.T) {
	_, err := ParseAdvancedFilter(`{"conditions":[{"columnId":"status","operator":"is_none_of"}]}`)
	require.Error(t, err)

	for _, operand := range []string{`"values":[]`, `"values":["","  ",null]`, `"value":"  "`, `"values":[{}]`} {
		_, err := ParseAdvancedFilter(`{"conditions":[{"columnId":"status","operator":"is_none_of",` + operand + `}]}`)
		require.Error(t, err)
	}

	for _, operand := range []string{`"values":["1058","123"]`, `"value":["1058","123"]`, `"value":"1058, 123"`} {
		filter, err := ParseAdvancedFilter(`{"conditions":[{"columnId":"status","operator":"is_none_of",` + operand + `}]}`)
		require.NoError(t, err)
		cellValue := "1058"
		require.False(t, EvaluateCondition(context.Background(), filter.Conditions[0],
			map[string]*models.CellData{"status": {ValueText: &cellValue}}, nil))
	}
}
