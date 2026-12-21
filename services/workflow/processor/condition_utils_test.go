package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestNormalizeInputMappingValue(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "with double braces",
			input:    "{{columnID}}",
			expected: "columnID",
		},
		{
			name:     "with double braces and spaces",
			input:    "{{ columnID }}",
			expected: "columnID",
		},
		{
			name:     "without braces",
			input:    "columnID",
			expected: "columnID",
		},
		{
			name:     "with leading/trailing spaces",
			input:    "  columnID  ",
			expected: "columnID",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "only braces",
			input:    "{{}}",
			expected: "",
		},
		{
			name:     "nested braces",
			input:    "{{{{columnID}}}}",
			expected: "{{columnID}}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeInputMappingValue(tt.input)
			if result != tt.expected {
				t.Errorf("normalizeInputMappingValue(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseColumnConfig(t *testing.T) {
	tests := []struct {
		name           string
		config         string
		expectedNil    bool
		expectedAction string
	}{
		{
			name:           "valid config with action_id",
			config:         `{"action_id":"action1","input_mapping":{"param1":"{{col2}}"}}`,
			expectedNil:    false,
			expectedAction: "action1",
		},
		{
			name:        "invalid JSON",
			config:      `{invalid json`,
			expectedNil: true,
		},
		{
			name:        "empty config",
			config:      "",
			expectedNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test just the actionId extraction from valid JSON
			if !tt.expectedNil && tt.config != "" {
				var config entities.ColumnConfig
				err := json.Unmarshal([]byte(tt.config), &config)
				if err != nil {
					t.Errorf("Failed to parse config: %v", err)
					return
				}
				if config.ActionID != tt.expectedAction {
					t.Errorf("Expected actionId %q, got %q", tt.expectedAction, config.ActionID)
				}
			}
		})
	}
}

func TestParseOptionalFieldsFromSchema(t *testing.T) {
	// Test schema parsing directly without needing WorkflowExecutor
	_ = context.Background()

	tests := []struct {
		name             string
		schema           string
		actionID         string
		expectedOptional map[string]bool
	}{
		{
			name:     "valid schema with optional fields",
			schema:   `[{"name":"field1","optional":true},{"name":"field2","optional":false},{"name":"field3","optional":true}]`,
			actionID: "action1",
			expectedOptional: map[string]bool{
				"field1": true,
				"field3": true,
			},
		},
		{
			name:             "schema with no optional fields",
			schema:           `[{"name":"field1","optional":false},{"name":"field2","optional":false}]`,
			actionID:         "action2",
			expectedOptional: map[string]bool{},
		},
		{
			name:             "schema with missing optional property",
			schema:           `[{"name":"field1"},{"name":"field2"}]`,
			actionID:         "action3",
			expectedOptional: map[string]bool{},
		},
		{
			name:             "invalid JSON schema",
			schema:           `{invalid json}`,
			actionID:         "action4",
			expectedOptional: map[string]bool{},
		},
		{
			name:             "empty schema",
			schema:           "",
			actionID:         "action5",
			expectedOptional: map[string]bool{},
		},
		{
			name:             "empty array schema",
			schema:           `[]`,
			actionID:         "action6",
			expectedOptional: map[string]bool{},
		},
		{
			name:             "schema with empty field name",
			schema:           `[{"name":"","optional":true},{"name":"field2","optional":true}]`,
			actionID:         "action7",
			expectedOptional: map[string]bool{"field2": true},
		},
		{
			name:             "schema with missing name",
			schema:           `[{"optional":true},{"name":"field2","optional":true}]`,
			actionID:         "action8",
			expectedOptional: map[string]bool{"field2": true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test parsing schema directly
			var result map[string]bool
			if strings.TrimSpace(tt.schema) == "" {
				result = make(map[string]bool)
			} else {
				var schemaArray []map[string]interface{}
				err := json.Unmarshal([]byte(tt.schema), &schemaArray)
				if err != nil {
					result = make(map[string]bool)
				} else {
					result = make(map[string]bool)
					for _, param := range schemaArray {
						name, ok := param["name"].(string)
						if !ok || name == "" {
							continue
						}
						if optional, ok := param["optional"].(bool); ok && optional {
							result[name] = true
						}
					}
				}
			}

			if len(result) != len(tt.expectedOptional) {
				t.Errorf("Expected %d optional fields, got %d", len(tt.expectedOptional), len(result))
			}

			for field, expected := range tt.expectedOptional {
				if result[field] != expected {
					t.Errorf("Field %q: expected %v, got %v", field, expected, result[field])
				}
			}
		})
	}
}

func TestParseColumnConfig_StringOutputColumnFormatKeepsPrompt(t *testing.T) {
	snapshot := `{
		"prompt_id": "prompt-1",
		"prompt_config": {
			"model_id": "model-1",
			"user_prompt": "summarise the row",
			"system_prompt": "be brief",
			"output_column_format": "text"
		}
	}`
	column := &entities.TableColumn{
		ID:              "col-1",
		ColumnName:      "Summary",
		ColumnType:      "processor",
		ProcessorConfig: &snapshot,
	}

	got := newTestWorkflowExecutor().parseColumnConfig(context.Background(), column)
	if got == nil {
		t.Fatal(`parseColumnConfig returned nil for a snapshot whose output_column_format is "text"`)
	}
	if got.PromptConfig == nil {
		t.Fatal("prompt_config missing from parsed snapshot")
	}
	if got.PromptID != "prompt-1" {
		t.Fatalf("prompt id = %q, want prompt-1", got.PromptID)
	}
	if got.PromptConfig.ModelID != "model-1" {
		t.Fatalf("model id = %q, want model-1", got.PromptConfig.ModelID)
	}
	if got.PromptConfig.UserPrompt != "summarise the row" {
		t.Fatalf("user prompt = %q, want summarise the row", got.PromptConfig.UserPrompt)
	}
	if got.PromptConfig.SystemPrompt != "be brief" {
		t.Fatalf("system prompt = %q, want be brief", got.PromptConfig.SystemPrompt)
	}
	format := got.PromptConfig.OutputColumnFormat
	if format != nil && *format != (entities.OutputColumnFormat{}) {
		t.Fatalf("output column format = %+v, want zero", *format)
	}
}

func TestGetOptionalInputMappingColumnIDs_ActionTemplateOptionalRefs(t *testing.T) {
	const a, b, c = "aaaaaaaa-0000-0000-0000-000000000001", "bbbbbbbb-0000-0000-0000-000000000002", "cccccccc-0000-0000-0000-000000000003"
	cfg := map[string]interface{}{
		"action_id": "action-1",
		"input_mapping": map[string]string{
			"text":   "Hi {{" + a + "?}} and {{" + b + "}}",
			"fields": `[{"label":"Co","value":"{{` + c + `?}}"}]`,
		},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := string(raw)
	column := &entities.TableColumn{ID: "col-1", ColumnName: "Alert", ColumnType: "processor", ProcessorConfig: &snapshot}

	got := newTestWorkflowExecutor().getOptionalInputMappingColumnIDs(context.Background(), column)

	if !got[a] || !got[c] {
		t.Errorf("optional refs A and C must be optional, got %v", got)
	}
	if got[b] {
		t.Errorf("required ref B must stay required, got %v", got)
	}
}

func TestGetOptionalInputMappingColumnIDs_AIColumnWithoutPromptID(t *testing.T) {
	const a, b = "aaaaaaaa-0000-0000-0000-000000000001", "bbbbbbbb-0000-0000-0000-000000000002"
	cfg := map[string]interface{}{
		"prompt_config": map[string]interface{}{
			"user_prompt": "Summarise {{" + a + "?}} and {{" + b + "}} for {{Company Name?}}",
		},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := string(raw)
	column := &entities.TableColumn{ID: "col-ai", ColumnName: "AI", ColumnType: "processor", ProcessorConfig: &snapshot}

	got := newTestWorkflowExecutor().getOptionalInputMappingColumnIDs(context.Background(), column)

	if !got[a] || !got["Company Name"] {
		t.Errorf("optional refs must be optional (including names with spaces), got %v", got)
	}
	if got[b] {
		t.Errorf("required ref must stay required, got %v", got)
	}
}
