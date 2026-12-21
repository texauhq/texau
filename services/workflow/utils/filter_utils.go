package utils

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FilterEquals reports whether a and b are equal (case-insensitive string comparison).
func FilterEquals(a, b interface{}) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(fmt.Sprintf("%v", a), fmt.Sprintf("%v", b))
}

// FilterContains reports whether the string representation of a contains b (case-insensitive).
func FilterContains(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.Contains(strings.ToLower(fmt.Sprintf("%v", a)), strings.ToLower(fmt.Sprintf("%v", b)))
}

// FilterStartsWith reports whether the string representation of a starts with b (case-insensitive).
func FilterStartsWith(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.HasPrefix(strings.ToLower(fmt.Sprintf("%v", a)), strings.ToLower(fmt.Sprintf("%v", b)))
}

// FilterEndsWith reports whether the string representation of a ends with b (case-insensitive).
func FilterEndsWith(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(fmt.Sprintf("%v", a)), strings.ToLower(fmt.Sprintf("%v", b)))
}

// FilterIsEmpty reports whether a is nil, an empty string, or an empty slice.
func FilterIsEmpty(a interface{}) bool {
	if a == nil {
		return true
	}
	switch v := a.(type) {
	case string:
		return v == ""
	case []interface{}:
		return len(v) == 0
	default:
		str := fmt.Sprintf("%v", a)
		return str == "" || str == "<nil>"
	}
}

// FilterIsAnyOf reports whether a equals any value in the provided list.
func FilterIsAnyOf(a interface{}, values []interface{}) bool {
	for _, v := range values {
		if FilterEquals(a, v) {
			return true
		}
	}
	return false
}

// FilterCompare compares a and b numerically when possible, otherwise lexicographically.
// Returns -1, 0, or 1.
func FilterCompare(a, b interface{}) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}

	aFloat, aOk := ToFloat64(a)
	bFloat, bOk := ToFloat64(b)
	if aOk && bOk {
		if aFloat < bFloat {
			return -1
		} else if aFloat > bFloat {
			return 1
		}
		return 0
	}

	return strings.Compare(fmt.Sprintf("%v", a), fmt.Sprintf("%v", b))
}

// ToFloat64 converts a numeric or numeric-string value to float64.
func ToFloat64(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case string:
		var f float64
		_, err := fmt.Sscanf(n, "%f", &f)
		return f, err == nil
	default:
		return 0, false
	}
}

// EvaluateFilterForRow evaluates an AdvancedFilter-like map against a cell data map.
// filterMap should contain an "operator" key ("and"/"or"), a "conditions" key, and
// optionally a "groups" key for nested groups.
func EvaluateFilterForRow(filterMap map[string]interface{}, cellDataMap map[string]interface{}) bool {
	operator := "and"
	if op, ok := filterMap["operator"].(string); ok && op != "" {
		operator = op
	}

	var results []bool

	if conditions, ok := filterMap["conditions"].([]interface{}); ok {
		for _, cond := range conditions {
			if condMap, ok := cond.(map[string]interface{}); ok {
				results = append(results, EvaluateFilterCondition(condMap, cellDataMap))
			}
		}
	}

	if groups, ok := filterMap["groups"].([]interface{}); ok {
		for _, group := range groups {
			if groupMap, ok := group.(map[string]interface{}); ok {
				results = append(results, EvaluateFilterForRow(groupMap, cellDataMap))
			}
		}
	}

	if len(results) == 0 {
		return true
	}

	if operator == "or" {
		for _, r := range results {
			if r {
				return true
			}
		}
		return false
	}

	// Default: AND
	for _, r := range results {
		if !r {
			return false
		}
	}
	return true
}

// EvaluateFilterCondition evaluates a single filter condition map against cell data.
// The condMap should contain "columnId", "operator", and "value"/"values" keys.
func EvaluateFilterCondition(condMap map[string]interface{}, cellDataMap map[string]interface{}) bool {
	columnID, _ := condMap["columnId"].(string)
	operator, _ := condMap["operator"].(string)
	condValue := condMap["value"]
	condValues, _ := condMap["values"].([]interface{})

	cellValue := cellDataMap[columnID]

	switch operator {
	case "is_empty":
		return FilterIsEmpty(cellValue)
	case "is_not_empty":
		return !FilterIsEmpty(cellValue)
	case "is_any_of":
		return FilterIsAnyOf(cellValue, condValues)
	case "is_none_of":
		return !FilterIsAnyOf(cellValue, condValues)
	case "between":
		if cellValue == nil {
			return false
		}
		if len(condValues) >= 2 {
			return FilterCompare(cellValue, condValues[0]) >= 0 && FilterCompare(cellValue, condValues[1]) <= 0
		}
		return false
	}

	if cellValue == nil || condValue == nil {
		return false
	}

	switch operator {
	case "is":
		return FilterEquals(cellValue, condValue)
	case "is_not":
		return !FilterEquals(cellValue, condValue)
	case "contains":
		return FilterContains(cellValue, condValue)
	case "not_contains":
		return !FilterContains(cellValue, condValue)
	case "starts_with":
		return FilterStartsWith(cellValue, condValue)
	case "ends_with":
		return FilterEndsWith(cellValue, condValue)
	case "greater_than":
		return FilterCompare(cellValue, condValue) > 0
	case "less_than":
		return FilterCompare(cellValue, condValue) < 0
	case "greater_or_equal":
		return FilterCompare(cellValue, condValue) >= 0
	case "less_or_equal":
		return FilterCompare(cellValue, condValue) <= 0
	default:
		return true // Unknown operator, proceed with execution
	}
}

// ToFilterMap coerces an arbitrary interface{} into a map[string]interface{}.
// Returns an error if the value is not a map and cannot be marshalled as one.
func ToFilterMap(v interface{}) (map[string]interface{}, error) {
	if m, ok := v.(map[string]interface{}); ok {
		return m, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal to JSON: %w", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON into map: %w", err)
	}
	return m, nil
}
