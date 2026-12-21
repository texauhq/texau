package services

import "testing"

func TestExtractWebhookPayloadValue_FlatKey(t *testing.T) {
	payload := map[string]interface{}{
		"email": "test@example.com",
		"name":  "John Doe",
		"age":   30,
	}

	// Test simple string
	val, exists := extractWebhookPayloadValue(payload, "email")
	if !exists {
		t.Fatalf("expected email to exist")
	}
	if val.(string) != "test@example.com" {
		t.Fatalf("expected 'test@example.com', got %v", val)
	}

	// Test number
	val, exists = extractWebhookPayloadValue(payload, "age")
	if !exists {
		t.Fatalf("expected age to exist")
	}
	if val.(int) != 30 {
		t.Fatalf("expected 30, got %v", val)
	}

	// Test non-existent key
	_, exists = extractWebhookPayloadValue(payload, "nonexistent")
	if exists {
		t.Fatalf("expected nonexistent key to not exist")
	}
}

func TestExtractWebhookPayloadValue_NestedObject(t *testing.T) {
	payload := map[string]interface{}{
		"user": map[string]interface{}{
			"email": "user@example.com",
			"profile": map[string]interface{}{
				"name": "Jane Smith",
				"age":  25,
			},
		},
	}

	// Test nested path
	val, exists := extractWebhookPayloadValue(payload, "user.email")
	if !exists {
		t.Fatalf("expected user.email to exist")
	}
	if val.(string) != "user@example.com" {
		t.Fatalf("expected 'user@example.com', got %v", val)
	}

	// Test deeply nested path
	val, exists = extractWebhookPayloadValue(payload, "user.profile.name")
	if !exists {
		t.Fatalf("expected user.profile.name to exist")
	}
	if val.(string) != "Jane Smith" {
		t.Fatalf("expected 'Jane Smith', got %v", val)
	}
}

func TestExtractWebhookPayloadValue_ArrayAccess(t *testing.T) {
	payload := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"id": 1, "name": "Item 1"},
			map[string]interface{}{"id": 2, "name": "Item 2"},
			map[string]interface{}{"id": 3, "name": "Item 3"},
		},
	}

	// Test array index access with bracket notation
	val, exists := extractWebhookPayloadValue(payload, "items[0].name")
	if !exists {
		t.Fatalf("expected items[0].name to exist")
	}
	if val.(string) != "Item 1" {
		t.Fatalf("expected 'Item 1', got %v", val)
	}

	// Test array index access with dot notation
	val, exists = extractWebhookPayloadValue(payload, "items.1.name")
	if !exists {
		t.Fatalf("expected items.1.name to exist")
	}
	if val.(string) != "Item 2" {
		t.Fatalf("expected 'Item 2', got %v", val)
	}
}

func TestExtractWebhookPayloadValue_TypeformPayload(t *testing.T) {
	// Real-world Typeform webhook payload structure
	payload := map[string]interface{}{
		"event_id":   "01KBDC156TE39MGMEC5KKA63QB",
		"event_type": "form_response",
		"form_response": map[string]interface{}{
			"form_id":      "NdYrXrD8",
			"submitted_at": "2025-12-01T16:30:45Z",
			"answers": []interface{}{
				map[string]interface{}{
					"type":  "email",
					"email": "j@gmail.com",
					"field": map[string]interface{}{
						"id":   "f8jpsC9XXj2l",
						"type": "email",
					},
				},
				map[string]interface{}{
					"type": "text",
					"text": "hubspot",
					"field": map[string]interface{}{
						"id":   "GuxXIpt4pd5X",
						"type": "short_text",
					},
				},
			},
		},
	}

	// Test extracting email from first answer
	val, exists := extractWebhookPayloadValue(payload, "form_response.answers[0].email")
	if !exists {
		t.Fatalf("expected form_response.answers[0].email to exist")
	}
	if val.(string) != "j@gmail.com" {
		t.Fatalf("expected 'j@gmail.com', got %v", val)
	}

	// Test extracting text from second answer
	val, exists = extractWebhookPayloadValue(payload, "form_response.answers[1].text")
	if !exists {
		t.Fatalf("expected form_response.answers[1].text to exist")
	}
	if val.(string) != "hubspot" {
		t.Fatalf("expected 'hubspot', got %v", val)
	}

	// Test extracting submitted_at
	val, exists = extractWebhookPayloadValue(payload, "form_response.submitted_at")
	if !exists {
		t.Fatalf("expected form_response.submitted_at to exist")
	}
	if val.(string) != "2025-12-01T16:30:45Z" {
		t.Fatalf("expected '2025-12-01T16:30:45Z', got %v", val)
	}

	// Test dot notation for array index
	val, exists = extractWebhookPayloadValue(payload, "form_response.answers.0.field.type")
	if !exists {
		t.Fatalf("expected form_response.answers.0.field.type to exist")
	}
	if val.(string) != "email" {
		t.Fatalf("expected 'email', got %v", val)
	}
}

func TestExtractWebhookPayloadValue_EdgeCases(t *testing.T) {
	payload := map[string]interface{}{
		"data": map[string]interface{}{
			"list": []interface{}{},
		},
		"empty": "",
		"null":  nil,
	}

	// Test empty array access
	_, exists := extractWebhookPayloadValue(payload, "data.list[0]")
	if exists {
		t.Fatalf("expected data.list[0] to not exist (empty array)")
	}

	// Test empty string (should exist but be empty)
	val, exists := extractWebhookPayloadValue(payload, "empty")
	if !exists {
		t.Fatalf("expected 'empty' key to exist")
	}
	if val.(string) != "" {
		t.Fatalf("expected empty string, got %v", val)
	}

	// Test null value
	val, exists = extractWebhookPayloadValue(payload, "null")
	if !exists {
		t.Fatalf("expected 'null' key to exist")
	}
	if val != nil {
		t.Fatalf("expected nil value, got %v", val)
	}
}

func TestNormalizeWebhookJSONPath(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"answers[0].email", "answers.0.email"},
		{"form.data[1]", "form.data.1"},
		{"items[*].name", "items.#.name"},
		{"user.profile", "user.profile"},
		{".leading.dot", "leading.dot"},
		{"nested[0][1].value", "nested.0.1.value"},
	}

	for _, test := range tests {
		result := normalizeWebhookJSONPath(test.input)
		if result != test.expected {
			t.Errorf("normalizeWebhookJSONPath(%q) = %q, expected %q", test.input, result, test.expected)
		}
	}
}
func TestExtractWebhookPayloadValue_ComplexNested(t *testing.T) {
	// Test with deeply nested structure
	payload := map[string]interface{}{
		"level1": map[string]interface{}{
			"level2": map[string]interface{}{
				"level3": map[string]interface{}{
					"value": "found it",
				},
			},
		},
	}

	val, exists := extractWebhookPayloadValue(payload, "level1.level2.level3.value")
	if !exists {
		t.Fatal("Should find deeply nested value")
	}

	if val.(string) != "found it" {
		t.Errorf("Got %v, want 'found it'", val)
	}
}

func TestExtractWebhookPayloadValue_NestedArrays(t *testing.T) {
	payload := map[string]interface{}{
		"data": []interface{}{
			[]interface{}{
				[]interface{}{
					"deep value",
				},
			},
		},
	}

	val, exists := extractWebhookPayloadValue(payload, "data[0][0][0]")
	if !exists {
		t.Fatal("Should find value in nested arrays")
	}

	if val.(string) != "deep value" {
		t.Errorf("Got %v, want 'deep value'", val)
	}
}

func TestExtractWebhookPayloadValue_MixedNotation(t *testing.T) {
	payload := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"nested": []interface{}{
					map[string]interface{}{"id": "a"},
					map[string]interface{}{"id": "b"},
				},
			},
		},
	}

	val, exists := extractWebhookPayloadValue(payload, "items[0].nested[1].id")
	if !exists {
		t.Fatal("Should find value with mixed notation")
	}

	if val.(string) != "b" {
		t.Errorf("Got %v, want 'b'", val)
	}
}
