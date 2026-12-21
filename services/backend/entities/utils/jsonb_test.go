package utils

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestUnmarshalJSONBToMap tests unmarshaling JSONB to map[string]interface{}
func TestUnmarshalJSONBToMap(t *testing.T) {
	tests := []struct {
		name     string
		input    json.RawMessage
		expected map[string]interface{}
	}{
		{
			name:  "Simple JSON object",
			input: json.RawMessage(`{"name": "John", "age": 30}`),
			expected: map[string]interface{}{
				"name": "John",
				"age":  float64(30), // JSON numbers are unmarshaled as float64
			},
		},
		{
			name:  "Double-escaped JSON string",
			input: json.RawMessage(`"{\"name\": \"Jane\", \"age\": 25}"`),
			expected: map[string]interface{}{
				"name": "Jane",
				"age":  float64(25),
			},
		},
		{
			name:     "Empty JSON object",
			input:    json.RawMessage(`{}`),
			expected: map[string]interface{}{},
		},
		{
			name:     "Null JSON",
			input:    json.RawMessage(`null`),
			expected: nil,
		},
		{
			name:     "Empty input",
			input:    json.RawMessage(``),
			expected: nil,
		},
		{
			name:  "Nested JSON object",
			input: json.RawMessage(`{"user": {"name": "Alice", "email": "alice@example.com"}}`),
			expected: map[string]interface{}{
				"user": map[string]interface{}{
					"name":  "Alice",
					"email": "alice@example.com",
				},
			},
		},
		{
			name:  "JSON with array",
			input: json.RawMessage(`{"tags": ["tag1", "tag2", "tag3"]}`),
			expected: map[string]interface{}{
				"tags": []interface{}{"tag1", "tag2", "tag3"},
			},
		},
		{
			name:  "JSON with boolean and null values",
			input: json.RawMessage(`{"active": true, "deleted": false, "metadata": null}`),
			expected: map[string]interface{}{
				"active":   true,
				"deleted":  false,
				"metadata": nil,
			},
		},
		{
			name:     "Invalid JSON - returns nil",
			input:    json.RawMessage(`{"invalid": }`),
			expected: nil,
		},
		{
			name:     "Invalid double-escaped JSON - returns nil",
			input:    json.RawMessage(`"{"invalid": }"`),
			expected: nil,
		},
		{
			name:  "JSON with numbers",
			input: json.RawMessage(`{"int": 42, "float": 3.14, "negative": -10}`),
			expected: map[string]interface{}{
				"int":      float64(42),
				"float":    float64(3.14),
				"negative": float64(-10),
			},
		},
		{
			name:  "Double-escaped complex object",
			input: json.RawMessage(`"{\"config\": {\"timeout\": 30, \"retries\": 3}}"`),
			expected: map[string]interface{}{
				"config": map[string]interface{}{
					"timeout": float64(30),
					"retries": float64(3),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := UnmarshalJSONBToMap(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestUnmarshalJSONB tests unmarshaling JSONB to interface{}
func TestUnmarshalJSONB(t *testing.T) {
	tests := []struct {
		name     string
		input    json.RawMessage
		expected interface{}
	}{
		{
			name:  "Simple JSON object",
			input: json.RawMessage(`{"name": "John"}`),
			expected: map[string]interface{}{
				"name": "John",
			},
		},
		{
			name:     "JSON array",
			input:    json.RawMessage(`[1, 2, 3]`),
			expected: []interface{}{float64(1), float64(2), float64(3)},
		},
		{
			name:     "JSON string",
			input:    json.RawMessage(`"hello"`),
			expected: "hello",
		},
		{
			name:     "JSON number",
			input:    json.RawMessage(`42`),
			expected: float64(42),
		},
		{
			name:     "JSON boolean",
			input:    json.RawMessage(`true`),
			expected: true,
		},
		{
			name:     "JSON null",
			input:    json.RawMessage(`null`),
			expected: nil,
		},
		{
			name:     "Empty input",
			input:    json.RawMessage(``),
			expected: nil,
		},
		{
			name:  "Double-escaped JSON object",
			input: json.RawMessage(`"{\"key\": \"value\"}"`),
			expected: map[string]interface{}{
				"key": "value",
			},
		},
		{
			name:     "Double-escaped JSON array",
			input:    json.RawMessage(`"[1, 2, 3]"`),
			expected: []interface{}{float64(1), float64(2), float64(3)},
		},
		{
			name:     "Plain string (not JSON)",
			input:    json.RawMessage(`"just a string"`),
			expected: "just a string",
		},
		{
			name:  "Nested object",
			input: json.RawMessage(`{"user": {"id": 1, "name": "Alice"}}`),
			expected: map[string]interface{}{
				"user": map[string]interface{}{
					"id":   float64(1),
					"name": "Alice",
				},
			},
		},
		{
			name:  "Double-escaped nested object",
			input: json.RawMessage(`"{\"user\": {\"id\": 1, \"name\": \"Alice\"}}"`),
			expected: map[string]interface{}{
				"user": map[string]interface{}{
					"id":   float64(1),
					"name": "Alice",
				},
			},
		},
		{
			name:  "Array of objects",
			input: json.RawMessage(`[{"id": 1}, {"id": 2}]`),
			expected: []interface{}{
				map[string]interface{}{"id": float64(1)},
				map[string]interface{}{"id": float64(2)},
			},
		},
		{
			name:     "Double-escaped string that's not JSON",
			input:    json.RawMessage(`"not JSON at all"`),
			expected: "not JSON at all",
		},
		{
			name:  "JSON with special characters",
			input: json.RawMessage(`{"message": "Hello\nWorld"}`),
			expected: map[string]interface{}{
				"message": "Hello\nWorld",
			},
		},
		{
			name:     "Invalid JSON - returns raw string",
			input:    json.RawMessage(`{invalid}`),
			expected: "{invalid}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := UnmarshalJSONB(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestUnmarshalJSONBToMap_RealWorldScenarios tests real-world database scenarios
func TestUnmarshalJSONBToMap_RealWorldScenarios(t *testing.T) {
	t.Run("Postgres JSONB field - direct storage", func(t *testing.T) {
		// Simulating how Postgres stores JSONB directly
		data := json.RawMessage(`{"api_key": "secret123", "base_url": "https://api.example.com"}`)
		result := UnmarshalJSONBToMap(data)

		assert.NotNil(t, result)
		assert.Equal(t, "secret123", result["api_key"])
		assert.Equal(t, "https://api.example.com", result["base_url"])
	})

	t.Run("Postgres JSONB field - double-escaped from legacy code", func(t *testing.T) {
		// Simulating legacy code that stored JSON as string
		data := json.RawMessage(`"{\"api_key\": \"secret456\", \"base_url\": \"https://api2.example.com\"}"`)
		result := UnmarshalJSONBToMap(data)

		assert.NotNil(t, result)
		assert.Equal(t, "secret456", result["api_key"])
		assert.Equal(t, "https://api2.example.com", result["base_url"])
	})

	t.Run("Integration config with OAuth tokens", func(t *testing.T) {
		data := json.RawMessage(`{"access_token": "tok_abc123", "refresh_token": "ref_xyz789", "expires_in": 3600}`)
		result := UnmarshalJSONBToMap(data)

		assert.NotNil(t, result)
		assert.Equal(t, "tok_abc123", result["access_token"])
		assert.Equal(t, "ref_xyz789", result["refresh_token"])
		assert.Equal(t, float64(3600), result["expires_in"])
	})
}

// TestUnmarshalJSONB_RealWorldScenarios tests real-world scenarios for generic unmarshaling
func TestUnmarshalJSONB_RealWorldScenarios(t *testing.T) {
	t.Run("Webhook payload - array of events", func(t *testing.T) {
		data := json.RawMessage(`[{"event": "user.created", "data": {"id": 1}}, {"event": "user.updated", "data": {"id": 1}}]`)
		result := UnmarshalJSONB(data)

		assert.NotNil(t, result)
		arr, ok := result.([]interface{})
		assert.True(t, ok)
		assert.Len(t, arr, 2)
	})

	t.Run("Dynamic field value - could be any type", func(t *testing.T) {
		tests := []struct {
			name     string
			input    json.RawMessage
			typeTest func(interface{}) bool
		}{
			{
				name:  "String value",
				input: json.RawMessage(`"John Doe"`),
				typeTest: func(v interface{}) bool {
					_, ok := v.(string)
					return ok
				},
			},
			{
				name:  "Number value",
				input: json.RawMessage(`42`),
				typeTest: func(v interface{}) bool {
					_, ok := v.(float64)
					return ok
				},
			},
			{
				name:  "Object value",
				input: json.RawMessage(`{"name": "John"}`),
				typeTest: func(v interface{}) bool {
					_, ok := v.(map[string]interface{})
					return ok
				},
			},
			{
				name:  "Array value",
				input: json.RawMessage(`["a", "b", "c"]`),
				typeTest: func(v interface{}) bool {
					_, ok := v.([]interface{})
					return ok
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				result := UnmarshalJSONB(tt.input)
				assert.True(t, tt.typeTest(result))
			})
		}
	})
}

// TestUnmarshalJSONBToMap_EdgeCases tests edge cases
func TestUnmarshalJSONBToMap_EdgeCases(t *testing.T) {
	t.Run("Very large JSON object", func(t *testing.T) {
		// Create a large JSON object
		largeObj := map[string]interface{}{}
		for i := 0; i < 1000; i++ {
			largeObj[string(rune(i))] = i
		}
		data, _ := json.Marshal(largeObj)

		result := UnmarshalJSONBToMap(json.RawMessage(data))
		assert.NotNil(t, result)
		assert.Len(t, result, 1000)
	})

	t.Run("Triple-escaped JSON (edge case)", func(t *testing.T) {
		// This would only be double-unescaped once
		data := json.RawMessage(`"\\"{\\\"key\\\": \\\"value\\\"}\\""`)
		result := UnmarshalJSONBToMap(data)
		// Should return nil because after one level of unescaping, it's still a string, not an object
		assert.Nil(t, result)
	})

	t.Run("JSON object with empty values", func(t *testing.T) {
		data := json.RawMessage(`{"empty_string": "", "empty_array": [], "empty_object": {}}`)
		result := UnmarshalJSONBToMap(data)

		assert.NotNil(t, result)
		assert.Equal(t, "", result["empty_string"])
		assert.Equal(t, []interface{}{}, result["empty_array"])
		assert.Equal(t, map[string]interface{}{}, result["empty_object"])
	})
}

// TestUnmarshalJSONB_EdgeCases tests edge cases for generic unmarshaling
func TestUnmarshalJSONB_EdgeCases(t *testing.T) {
	t.Run("Very deep nesting", func(t *testing.T) {
		deepJSON := `{"a": {"b": {"c": {"d": {"e": "value"}}}}}`
		result := UnmarshalJSONB(json.RawMessage(deepJSON))

		assert.NotNil(t, result)
		obj, ok := result.(map[string]interface{})
		assert.True(t, ok)

		// Navigate to the deepest level
		a := obj["a"].(map[string]interface{})
		b := a["b"].(map[string]interface{})
		c := b["c"].(map[string]interface{})
		d := c["d"].(map[string]interface{})
		assert.Equal(t, "value", d["e"])
	})

	t.Run("JSON with Unicode characters", func(t *testing.T) {
		data := json.RawMessage(`{"message": "Hello 世界 🌍"}`)
		result := UnmarshalJSONB(data)

		obj, ok := result.(map[string]interface{})
		assert.True(t, ok)
		assert.Equal(t, "Hello 世界 🌍", obj["message"])
	})

	t.Run("Empty array", func(t *testing.T) {
		data := json.RawMessage(`[]`)
		result := UnmarshalJSONB(data)

		arr, ok := result.([]interface{})
		assert.True(t, ok)
		assert.Len(t, arr, 0)
	})

	t.Run("Zero value", func(t *testing.T) {
		data := json.RawMessage(`0`)
		result := UnmarshalJSONB(data)
		assert.Equal(t, float64(0), result)
	})

	t.Run("False boolean", func(t *testing.T) {
		data := json.RawMessage(`false`)
		result := UnmarshalJSONB(data)
		assert.Equal(t, false, result)
	})
}
