package processor

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ohler55/ojg/jp"
)

// TestUnifiedJSONPathApproach verifies that mock generation and real extraction use the same library
func TestUnifiedJSONPathApproach(t *testing.T) {
	generator := &DefaultMockDataGenerator{}

	testCases := []struct {
		name     string
		path     string
		value    interface{}
		expected interface{}
	}{
		{"Dot notation", "$.data.email", "test@example.com", "test@example.com"},
		{"Bracket notation", "$.data['ESP']", "google", "google"},
		{"Mixed notation", "$.person['first name']", "John", "John"},
		{"Nested dot", "$.user.profile.bio", "Test bio", "Test bio"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mockResponse := make(map[string]interface{})

			// Step 1: Set value using mock generator's method
			err := generator.setValueAtJSONPath(mockResponse, tc.path, tc.value)
			if err != nil {
				t.Fatalf("Failed to set value at path %s: %v", tc.path, err)
			}

			// Step 2: Extract value using the SAME library (jp) that real API flow uses
			path, err := jp.ParseString(tc.path)
			if err != nil {
				t.Fatalf("Failed to parse JSONPath %s: %v", tc.path, err)
			}

			results := path.Get(mockResponse)
			if len(results) == 0 {
				t.Fatalf("Failed to extract value at path %s", tc.path)
			}

			// Verify extracted value matches
			if results[0] != tc.expected {
				t.Errorf("Expected %v, got %v", tc.expected, results[0])
			}
		})
	}
}

// TestGenerateFromOutputParams verifies the full mock generation flow
func TestGenerateFromOutputParams(t *testing.T) {
	generator := &DefaultMockDataGenerator{}

	// User's exact schema with bracket notation and semantic types
	outputParams := []map[string]interface{}{
		{"name": "email", "type": "text", "outputPath": "$.data.email", "dataSemanticType": "email"},
		{"name": "status", "type": "text", "outputPath": "$.data.status", "dataSemanticType": "text"},
		{"name": "verifier", "type": "text", "outputPath": "$.data.verifier", "dataSemanticType": "text"},
		{"name": "esp", "type": "text", "outputPath": "$.data['ESP']", "dataSemanticType": "text"},
	}

	requestData := map[string]interface{}{
		"test": "data",
	}

	// Generate mock response
	mockResponse, err := generator.GenerateFromOutputParams(outputParams, requestData)
	if err != nil {
		t.Fatalf("Failed to generate mock response: %v", err)
	}

	// Verify structure
	data, ok := mockResponse["data"].(map[string]interface{})
	if !ok {
		t.Fatal("Mock response missing 'data' field")
	}

	// Verify all fields are present
	requiredFields := []string{"email", "status", "verifier", "ESP"}
	for _, field := range requiredFields {
		if data[field] == nil {
			t.Errorf("Missing field: %s", field)
		}
	}

	// Verify ESP field specifically (bracket notation test)
	if data["ESP"] == nil {
		t.Error("ESP field missing - bracket notation parsing failed")
	}

	// Verify metadata
	if mockResponse["mock_data"] != true {
		t.Error("Missing mock_data flag")
	}

	// Verify extraction works with jp library (same as real API)
	for _, param := range outputParams {
		outputPath := param["outputPath"].(string)
		path, _ := jp.ParseString(outputPath)
		results := path.Get(mockResponse)
		if len(results) == 0 {
			t.Errorf("Failed to extract %s using jp library", outputPath)
		}
	}

	t.Logf("Generated mock response: %s", toJSON(mockResponse))
}

// TestSemanticTypePriority verifies that semantic types take priority over field name patterns
func TestSemanticTypePriority(t *testing.T) {
	generator := &DefaultMockDataGenerator{}

	testCases := []struct {
		name        string
		params      []map[string]interface{}
		expectEmail bool
		expectPhone bool
		expectURL   bool
	}{
		{
			name: "Semantic type overrides field name",
			params: []map[string]interface{}{
				// Field name says "contact" but semantic type says "email"
				{"name": "contact", "type": "text", "outputPath": "$.email", "dataSemanticType": "email"},
				// Field name says "number" but semantic type says "phone"
				{"name": "number", "type": "text", "outputPath": "$.phone", "dataSemanticType": "phone"},
				// Field name says "link" with semantic type "url"
				{"name": "link", "type": "text", "outputPath": "$.website", "dataSemanticType": "url"},
			},
			expectEmail: true,
			expectPhone: true,
			expectURL:   true,
		},
		{
			name: "Falls back to field name when semantic type is 'text'",
			params: []map[string]interface{}{
				// Semantic type is generic "text", so should use field name pattern
				{"name": "email", "type": "text", "outputPath": "$.email", "dataSemanticType": "text"},
				{"name": "phone", "type": "text", "outputPath": "$.phone", "dataSemanticType": "text"},
			},
			expectEmail: true,
			expectPhone: true,
			expectURL:   false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			requestData := map[string]interface{}{"test": "data"}
			mockResponse, err := generator.GenerateFromOutputParams(tc.params, requestData)
			if err != nil {
				t.Fatalf("Failed to generate mock: %v", err)
			}

			// Verify email format
			if tc.expectEmail {
				if email, ok := mockResponse["email"].(string); ok {
					if !strings.Contains(email, "@") || !strings.Contains(email, ".com") {
						t.Errorf("Expected email format, got: %s", email)
					}
				} else {
					t.Error("Email field missing or wrong type")
				}
			}

			// Verify phone format
			if tc.expectPhone {
				if phone, ok := mockResponse["phone"].(string); ok {
					if !strings.Contains(phone, "+1") || !strings.Contains(phone, "(") {
						t.Errorf("Expected phone format, got: %s", phone)
					}
				} else {
					t.Error("Phone field missing or wrong type")
				}
			}

			// Verify URL format
			if tc.expectURL {
				if url, ok := mockResponse["website"].(string); ok {
					if !strings.HasPrefix(url, "https://") {
						t.Errorf("Expected URL format, got: %s", url)
					}
				} else {
					t.Error("Website field missing or wrong type")
				}
			}

			t.Logf("Generated: %s", toJSON(mockResponse))
		})
	}
}

// TestSemanticTypes verifies all supported semantic types
func TestSemanticTypes(t *testing.T) {
	generator := &DefaultMockDataGenerator{}

	semanticTypes := []struct {
		semanticType string
		validator    func(interface{}) bool
	}{
		{"email", func(v interface{}) bool {
			s, ok := v.(string)
			return ok && strings.Contains(s, "@")
		}},
		{"phone", func(v interface{}) bool {
			s, ok := v.(string)
			return ok && strings.Contains(s, "+1")
		}},
		{"url", func(v interface{}) bool {
			s, ok := v.(string)
			return ok && strings.HasPrefix(s, "https://")
		}},
		{"date", func(v interface{}) bool {
			s, ok := v.(string)
			return ok && strings.Contains(s, "T")
		}},
		{"boolean", func(v interface{}) bool {
			_, ok := v.(bool)
			return ok
		}},
		{"number", func(v interface{}) bool {
			_, ok := v.(int)
			return ok
		}},
	}

	for _, tc := range semanticTypes {
		t.Run(tc.semanticType, func(t *testing.T) {
			params := []map[string]interface{}{
				{"name": "test_field", "type": "text", "outputPath": "$.value", "dataSemanticType": tc.semanticType},
			}

			requestData := map[string]interface{}{"test": "data"}
			mockResponse, err := generator.GenerateFromOutputParams(params, requestData)
			if err != nil {
				t.Fatalf("Failed to generate mock: %v", err)
			}

			value := mockResponse["value"]
			if !tc.validator(value) {
				t.Errorf("Semantic type '%s' generated invalid value: %v (type: %T)", tc.semanticType, value, value)
			} else {
				t.Logf("✓ %s: %v", tc.semanticType, value)
			}
		})
	}
}

// TestAIResponseJSON verifies that AI mock responses return proper JSON structure
func TestAIResponseJSON(t *testing.T) {
	generator := &DefaultMockDataGenerator{}

	testCases := []struct {
		name     string
		model    string
		provider string
	}{
		{"OpenAI GPT-4", "gpt-4o-mini", "openai"},
		{"OpenAI GPT-3.5", "gpt-3.5-turbo", "openai"},
		{"Anthropic Claude Opus", "claude-3-opus-20240229", "anthropic"},
		{"Anthropic Claude Sonnet", "claude-3-sonnet-20240229", "anthropic"},
		{"Google Gemini Pro", "gemini-pro", "google"},
		{"Google Gemini Ultra", "gemini-ultra", "google"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			requestData := map[string]interface{}{
				"prompt": "Write the roles and responsibilities of a software engineer",
			}

			mockResponse, err := generator.GenerateAIResponse(tc.model, tc.provider, requestData)
			if err != nil {
				t.Fatalf("Failed to generate AI mock: %v", err)
			}

			// Verify mock metadata
			if mockResponse["mock_data"] != true {
				t.Error("Missing mock_data flag")
			}
			if mockResponse["mock_hash"] == nil {
				t.Error("Missing mock_hash")
			}
			if mockResponse["mock_model"] != tc.model {
				t.Errorf("Expected model %s, got %v", tc.model, mockResponse["mock_model"])
			}

			// Extract the content field based on provider
			var contentStr string
			switch tc.provider {
			case "openai":
				choices, ok := mockResponse["choices"].([]map[string]interface{})
				if !ok || len(choices) == 0 {
					t.Fatal("OpenAI response missing choices")
				}
				message, ok := choices[0]["message"].(map[string]interface{})
				if !ok {
					t.Fatal("OpenAI response missing message")
				}
				contentStr, ok = message["content"].(string)
				if !ok {
					t.Fatal("OpenAI response content is not a string")
				}

			case "anthropic":
				content, ok := mockResponse["content"].([]map[string]interface{})
				if !ok || len(content) == 0 {
					t.Fatal("Anthropic response missing content")
				}
				contentStr, ok = content[0]["text"].(string)
				if !ok {
					t.Fatal("Anthropic response text is not a string")
				}

			case "google":
				candidates, ok := mockResponse["candidates"].([]map[string]interface{})
				if !ok || len(candidates) == 0 {
					t.Fatal("Gemini response missing candidates")
				}
				candidateContent, ok := candidates[0]["content"].(map[string]interface{})
				if !ok {
					t.Fatal("Gemini response missing content")
				}
				parts, ok := candidateContent["parts"].([]map[string]interface{})
				if !ok || len(parts) == 0 {
					t.Fatal("Gemini response missing parts")
				}
				contentStr, ok = parts[0]["text"].(string)
				if !ok {
					t.Fatal("Gemini response text is not a string")
				}
			}

			// Parse the content as JSON
			var contentJSON map[string]interface{}
			if err := json.Unmarshal([]byte(contentStr), &contentJSON); err != nil {
				t.Fatalf("Content is not valid JSON: %v\nContent: %s", err, contentStr)
			}

			// Verify JSON structure
			if contentJSON["response"] == nil {
				t.Error("Missing 'response' field in content JSON")
			}
			if contentJSON["mock"] != true {
				t.Error("Missing or incorrect 'mock' field in content JSON")
			}
			if contentJSON["hash"] == nil {
				t.Error("Missing 'hash' field in content JSON")
			}
			if contentJSON["model"] != tc.model {
				t.Errorf("Expected model %s in content, got %v", tc.model, contentJSON["model"])
			}
			if contentJSON["provider"] != tc.provider {
				t.Errorf("Expected provider %s in content, got %v", tc.provider, contentJSON["provider"])
			}

			t.Logf("✓ %s response content is valid JSON with required fields", tc.name)
			t.Logf("  Content JSON: %s", toJSON(contentJSON))
		})
	}
}

func toJSON(v interface{}) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
