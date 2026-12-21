package utils

// GetString safely extracts a string value from a map.
func GetString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if str, ok := v.(string); ok {
			return str
		}
	}
	return ""
}

// IsArrayParam reports whether an output parameter schema has type "array".
// Array-typed params pack all extracted values into a single cell (comma-separated in UI)
// instead of creating one row per extracted value.
func IsArrayParam(param map[string]interface{}) bool {
	return GetString(param, "type") == "array"
}

// GetIntFromInterface safely converts interface{} to int, handling int, float64, int64, int32.
func GetIntFromInterface(v interface{}) int {
	switch val := v.(type) {
	case int:
		return val
	case float64:
		return int(val)
	case int64:
		return int(val)
	case int32:
		return int(val)
	default:
		return 0
	}
}
