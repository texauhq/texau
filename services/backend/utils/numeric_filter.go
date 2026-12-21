package utils

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// IsOrderedFilterOperator identifies operators shared by numeric and date columns.
func IsOrderedFilterOperator(operator string) bool {
	switch operator {
	case "greater_than", "greater_or_equal", "less_than", "less_or_equal", "between":
		return true
	}
	return false
}

// MatchFilterComparison covers ordered filters and type-specific numeric equality.
func MatchFilterComparison(actual any, cond FilterCondition, columnType string) (match, handled bool, err error) {
	operator := string(cond.Operator)
	expected := cond.Value
	if operator == "between" {
		expected = cond.Values
	}

	ordered := IsOrderedFilterOperator(operator)
	switch columnType {
	case "number", "integer", "decimal", "float":
		if ordered || operator == "is" || operator == "is_not" {
			match, err = MatchNumericFilter(actual, operator, expected)
			return match, true, err
		}
	}
	if ordered {
		match, err = MatchOrderedFilter(actual, operator, expected)
		return match, true, err
	}
	return false, false, nil
}

// MatchNumericFilter validates the operands and compares a stored number with a filter value.
// A blank or nonnumeric cell has no numeric value and does not match.
func MatchNumericFilter(actual any, operator string, expected any) (bool, error) {
	if operator == "between" {
		values, ok := expected.([]any)
		if !ok || len(values) != 2 {
			return false, fmt.Errorf("numeric filter between needs two values")
		}
		lower, err := MatchNumericFilter(actual, "greater_or_equal", values[0])
		if err != nil {
			return false, err
		}
		upper, err := MatchNumericFilter(actual, "less_or_equal", values[1])
		return lower && upper, err
	}
	right, valid := filterNumber(expected)
	if !valid {
		return false, fmt.Errorf("%s requires a finite number", operator)
	}
	left, valid := filterNumber(actual)
	if !valid {
		return false, nil
	}
	switch operator {
	case "is":
		return left == right, nil
	case "is_not":
		return left != right, nil
	case "greater_than":
		return left > right, nil
	case "greater_or_equal":
		return left >= right, nil
	case "less_than":
		return left < right, nil
	case "less_or_equal":
		return left <= right, nil
	default:
		return false, fmt.Errorf("unsupported numeric filter operator %q", operator)
	}
}

func filterNumber(v any) (float64, bool) {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		rv = rv.Elem()
	}
	var number float64
	switch rv.Kind() {
	case reflect.String: // Includes json.Number and PostgreSQL numeric text.
		var err error
		number, err = strconv.ParseFloat(strings.TrimSpace(rv.String()), 64)
		if err != nil {
			return 0, false
		}
	case reflect.Float32, reflect.Float64:
		number = rv.Float()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		number = float64(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		number = float64(rv.Uint())
	default:
		return 0, false
	}
	return number, !math.IsNaN(number) && !math.IsInf(number, 0)
}

// MatchOrderedFilter handles the ordered operators also used by date columns.
func MatchOrderedFilter(actual any, operator string, expected any) (bool, error) {
	if right, ok := filterDate(expected); ok && operator != "between" {
		left, ok := filterDate(actual)
		if !ok {
			return false, nil
		}
		switch operator {
		case "greater_than":
			return left.After(right), nil
		case "greater_or_equal":
			return !left.Before(right), nil
		case "less_than":
			return left.Before(right), nil
		case "less_or_equal":
			return !left.After(right), nil
		}
	}
	return MatchNumericFilter(actual, operator, expected)
}

func filterDate(v any) (time.Time, bool) {
	switch value := v.(type) {
	case time.Time:
		return value, true
	case *time.Time:
		if value != nil {
			return *value, true
		}
	case string:
		for _, layout := range []string{time.RFC3339, "2006-01-02", "01/02/2006", "02-01-2006"} {
			if parsed, err := time.Parse(layout, value); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}
