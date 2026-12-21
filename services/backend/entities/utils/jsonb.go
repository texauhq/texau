package utils

import "encoding/json"

// UnmarshalJSONBToMap handles both normal JSON objects and double-escaped JSON strings
// Returns the unmarshaled map or nil if unmarshaling fails
// This is useful for JSONB fields that may have been stored as JSON strings containing JSON objects
func UnmarshalJSONBToMap(data json.RawMessage) map[string]interface{} {
	if len(data) == 0 {
		return nil
	}

	var configMap map[string]interface{}
	// First try to unmarshal directly as JSON object
	if err := json.Unmarshal(data, &configMap); err != nil {
		// If that fails, try unmarshaling as a JSON string first, then unmarshal the string content
		var jsonString string
		if err2 := json.Unmarshal(data, &jsonString); err2 == nil {
			// Successfully unmarshaled as string, now unmarshal the string content
			if err3 := json.Unmarshal([]byte(jsonString), &configMap); err3 == nil {
				return configMap
			}
		}
		return nil
	}
	return configMap
}

// UnmarshalJSONB handles both normal JSON objects and double-escaped JSON strings
// Returns the unmarshaled value as interface{} or nil if unmarshaling fails
// This is useful for JSONB fields that may contain any JSON type (object, array, string, etc.)
func UnmarshalJSONB(data json.RawMessage) interface{} {
	if len(data) == 0 {
		return nil
	}

	// First, try to unmarshal directly
	var parsed interface{}
	if err := json.Unmarshal(data, &parsed); err == nil {
		// Check if the result is a string (double-encoded case)
		if str, ok := parsed.(string); ok {
			// Try to unmarshal the string as JSON
			var doubleParsed interface{}
			if err2 := json.Unmarshal([]byte(str), &doubleParsed); err2 == nil {
				return doubleParsed
			}
			// If that fails, return the string as-is
			return str
		}
		// If it's not a string, return the parsed value directly
		return parsed
	}

	// If direct unmarshal fails, try as string
	var str string
	if err2 := json.Unmarshal(data, &str); err2 == nil {
		// Try to unmarshal the string as JSON
		var doubleParsed interface{}
		if err3 := json.Unmarshal([]byte(str), &doubleParsed); err3 == nil {
			return doubleParsed
		}
		return str
	}

	// Last resort: return as raw string
	return string(data)
}
