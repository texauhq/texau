package clients

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestExtractJSONFromMarkdown tests JSON extraction from markdown code blocks
func TestExtractJSONFromMarkdown(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "JSON code block with json marker",
			input:    "```json\n{\"name\": \"John\", \"age\": 30}\n```",
			expected: "{\"name\": \"John\", \"age\": 30}",
		},
		{
			name:     "JSON code block without json marker",
			input:    "```\n{\"name\": \"Jane\", \"age\": 25}\n```",
			expected: "{\"name\": \"Jane\", \"age\": 25}",
		},
		{
			name:     "Plain JSON without code blocks",
			input:    "{\"name\": \"Bob\", \"age\": 35}",
			expected: "{\"name\": \"Bob\", \"age\": 35}",
		},
		{
			name:     "Multiline JSON in code block",
			input:    "```json\n{\n  \"name\": \"Alice\",\n  \"age\": 28,\n  \"email\": \"alice@example.com\"\n}\n```",
			expected: "{\n  \"name\": \"Alice\",\n  \"age\": 28,\n  \"email\": \"alice@example.com\"\n}",
		},
		{
			name:     "Empty code block",
			input:    "```json\n\n```",
			expected: "",
		},
		{
			name:     "Empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "Code block with extra spaces",
			input:    "```json   \n   {\"key\": \"value\"}   \n   ```",
			expected: "{\"key\": \"value\"}",
		},
		{
			name:     "JSON array in code block",
			input:    "```json\n[{\"id\": 1}, {\"id\": 2}]\n```",
			expected: "[{\"id\": 1}, {\"id\": 2}]",
		},
		{
			name:     "Text before and after code block",
			input:    "Here is the JSON:\n```json\n{\"data\": \"value\"}\n```\nThat's all!",
			expected: "{\"data\": \"value\"}",
		},
		{
			name:     "Nested JSON objects",
			input:    "```json\n{\"user\": {\"name\": \"Test\", \"details\": {\"age\": 30}}}\n```",
			expected: "{\"user\": {\"name\": \"Test\", \"details\": {\"age\": 30}}}",
		},
		{
			name:     "JSON with special characters",
			input:    "```json\n{\"message\": \"Hello\\nWorld\", \"path\": \"/api/v1\"}\n```",
			expected: "{\"message\": \"Hello\\nWorld\", \"path\": \"/api/v1\"}",
		},
		{
			name:     "Multiple code blocks - extracts first",
			input:    "```json\n{\"first\": 1}\n```\nSome text\n```json\n{\"second\": 2}\n```",
			expected: "{\"first\": 1}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractJSONFromMarkdown(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestExtractPlaceholdersFromPrompt tests placeholder extraction from prompts
func TestExtractPlaceholdersFromPrompt(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Single placeholder",
			input:    "Hello {{name}}!",
			expected: "{{name}}",
		},
		{
			name:     "Multiple placeholders",
			input:    "Hello {{name}}, your email is {{email}}",
			expected: "{{name}}{{email}}",
		},
		{
			name:     "No placeholders",
			input:    "Hello world!",
			expected: "",
		},
		{
			name:     "Empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "Placeholder with underscores",
			input:    "User {{first_name}} {{last_name}}",
			expected: "{{first_name}}{{last_name}}",
		},
		{
			name:     "Placeholder with numbers",
			input:    "Item {{item_1}} and {{item_2}}",
			expected: "{{item_1}}{{item_2}}",
		},
		{
			name:     "Nested curly braces (not valid placeholder)",
			input:    "{{outer {{inner}} }}",
			expected: "{{outer {{inner}}",
		},
		{
			name:     "Placeholder at start",
			input:    "{{greeting}} world!",
			expected: "{{greeting}}",
		},
		{
			name:     "Placeholder at end",
			input:    "Hello {{greeting}}",
			expected: "{{greeting}}",
		},
		{
			name:     "Multiple same placeholders",
			input:    "{{name}} loves {{name}}",
			expected: "{{name}}{{name}}",
		},
		{
			name:     "Placeholder with spaces",
			input:    "{{ name }}",
			expected: "{{ name }}",
		},
		{
			name:     "Placeholder with special characters",
			input:    "Email: {{user.email}}",
			expected: "{{user.email}}",
		},
		{
			name:     "Complex prompt with multiple placeholders",
			input:    "Send email to {{recipient}} with subject {{subject}} and body {{message_body}}",
			expected: "{{recipient}}{{subject}}{{message_body}}",
		},
		{
			name:     "Malformed placeholder - single brace",
			input:    "Hello {name}",
			expected: "",
		},
		{
			name:     "Malformed placeholder - triple brace",
			input:    "Hello {{{name}}}",
			expected: "{{{name}}",
		},
		{
			name: "Multiline prompt with placeholders",
			input: `Hello {{name}},
This is a test message.
Your email: {{email}}
Your phone: {{phone}}`,
			expected: "{{name}}{{email}}{{phone}}",
		},
		{
			name:     "Placeholder with hyphen",
			input:    "User {{user-id}} logged in",
			expected: "{{user-id}}",
		},
		{
			name:     "Empty placeholder",
			input:    "Hello {{}}",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractPlaceholdersFromPrompt(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestExtractJSONFromMarkdown_EdgeCases tests edge cases for JSON extraction
func TestExtractJSONFromMarkdown_EdgeCases(t *testing.T) {
	t.Run("Very large JSON", func(t *testing.T) {
		largeJSON := "```json\n{"
		for i := 0; i < 1000; i++ {
			largeJSON += "\"key" + string(rune(i)) + "\": \"value\","
		}
		largeJSON += "\"last\": \"value\"}\n```"
		result := ExtractJSONFromMarkdown(largeJSON)
		assert.NotEmpty(t, result)
		assert.NotContains(t, result, "```")
	})

	t.Run("Code block with backticks in JSON string", func(t *testing.T) {
		input := "```json\n{\"code\": \"use `backticks` here\"}\n```"
		result := ExtractJSONFromMarkdown(input)
		assert.Contains(t, result, "\"code\"")
	})
}

// TestExtractPlaceholdersFromPrompt_EdgeCases tests edge cases for placeholder extraction
func TestExtractPlaceholdersFromPrompt_EdgeCases(t *testing.T) {
	t.Run("Very long prompt with many placeholders", func(t *testing.T) {
		prompt := ""
		for i := 0; i < 50; i++ {
			prompt += "{{placeholder" + string(rune(i)) + "}} "
		}
		result := ExtractPlaceholdersFromPrompt(prompt)
		assert.NotEmpty(t, result)
		assert.Contains(t, result, "{{")
		assert.Contains(t, result, "}}")
	})

	t.Run("Placeholder with Unicode characters", func(t *testing.T) {
		input := "Hello {{名前}}"
		result := ExtractPlaceholdersFromPrompt(input)
		assert.Equal(t, "{{名前}}", result)
	})

	t.Run("Consecutive placeholders without space", func(t *testing.T) {
		input := "{{first}}{{second}}{{third}}"
		result := ExtractPlaceholdersFromPrompt(input)
		assert.Equal(t, "{{first}}{{second}}{{third}}", result)
	})
}

// TestExtractJSONFromMarkdown_Performance tests performance with various inputs
func TestExtractJSONFromMarkdown_Performance(t *testing.T) {
	t.Run("Repeated calls with same input", func(t *testing.T) {
		input := "```json\n{\"test\": \"value\"}\n```"
		for i := 0; i < 100; i++ {
			result := ExtractJSONFromMarkdown(input)
			assert.Equal(t, "{\"test\": \"value\"}", result)
		}
	})
}

// TestExtractPlaceholdersFromPrompt_Performance tests performance with various inputs
func TestExtractPlaceholdersFromPrompt_Performance(t *testing.T) {
	t.Run("Repeated calls with same input", func(t *testing.T) {
		input := "Hello {{name}}, welcome to {{app_name}}"
		for i := 0; i < 100; i++ {
			result := ExtractPlaceholdersFromPrompt(input)
			assert.Equal(t, "{{name}}{{app_name}}", result)
		}
	})
}
