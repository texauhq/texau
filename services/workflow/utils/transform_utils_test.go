package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestApplyTransforms(t *testing.T) {
	tests := []struct {
		name       string
		value      string
		transforms []interface{}
		expected   string
	}{
		{
			name:  "REPLACE function",
			value: "hello world",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "REPLACE('world','universe')",
				},
			},
			expected: "hello universe",
		},
		{
			name:  "REPLACE_ALL function",
			value: "foo bar foo baz",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "REPLACE_ALL('foo','qux')",
				},
			},
			expected: "qux bar qux baz",
		},
		{
			name:  "UPPER function",
			value: "hello world",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "UPPER()",
				},
			},
			expected: "HELLO WORLD",
		},
		{
			name:  "LOWER function",
			value: "HELLO WORLD",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "LOWER()",
				},
			},
			expected: "hello world",
		},
		{
			name:  "TRIM function",
			value: "***hello***",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "TRIM('*')",
				},
			},
			expected: "hello",
		},
		{
			name:  "SUBSTR function",
			value: "hello world",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "SUBSTR('0','5')",
				},
			},
			expected: "hello",
		},
		{
			name:  "CONCATLEFT function",
			value: "world",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "CONCATLEFT('hello')",
				},
			},
			expected: "helloworld",
		},
		{
			name:  "CONCATRIGHT function",
			value: "hello",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "CONCATRIGHT('world')",
				},
			},
			expected: "helloworld",
		},
		{
			name:  "multiple transforms",
			value: "  Hello World  ",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "TRIM(' ')",
				},
				map[string]interface{}{
					"function": "UPPER()",
				},
				map[string]interface{}{
					"function": "REPLACE('WORLD','UNIVERSE')",
				},
			},
			expected: "HELLO UNIVERSE",
		},
		{
			name:       "empty transforms",
			value:      "hello world",
			transforms: []interface{}{},
			expected:   "hello world",
		},
		{
			name:  "invalid transform format",
			value: "hello world",
			transforms: []interface{}{
				"not a map",
			},
			expected: "hello world",
		},
		{
			name:  "missing function key",
			value: "hello world",
			transforms: []interface{}{
				map[string]interface{}{
					"notFunction": "UPPER()",
				},
			},
			expected: "hello world",
		},
		{
			name:  "invalid function type",
			value: "hello world",
			transforms: []interface{}{
				map[string]interface{}{
					"function": 123,
				},
			},
			expected: "hello world",
		},
		{
			name:  "unknown function",
			value: "hello world",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "UNKNOWN()",
				},
			},
			expected: "hello world",
		},

		{
			name:  "IF function true condition",
			value: "nill",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "IF('nill','Post','Repost')",
				},
			},
			expected: "Post",
		},
		{
			name:  "IF function false condition",
			value: "something else",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "IF('nill','Post','Repost')",
				},
			},
			expected: "Repost",
		},
		{
			name:  "IF function empty true condition",
			value: "",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "IF('','Post','Repost')",
				},
			},
			expected: "Post",
		},
		{
			name:  "INSERT function basic",
			value: "03032026",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "INSERT('2','-')",
				},
			},
			expected: "03-032026",
		},
		{
			name:  "INSERT function position 0 prepends",
			value: "hello",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "INSERT('0','>> ')",
				},
			},
			expected: ">> hello",
		},
		{
			name:  "INSERT function position beyond end appends",
			value: "hello",
			transforms: []interface{}{
				map[string]interface{}{
					"function": "INSERT('100','!')",
				},
			},
			expected: "hello!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ApplyTransforms(tt.value, tt.transforms)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "three arguments",
			input:    "IF('nill','Post','Repost')",
			expected: []string{"nill", "Post", "Repost"},
		},
		{
			name:     "two arguments",
			input:    "REPLACE('old','new')",
			expected: []string{"old", "new"},
		},
		{
			name:     "single argument",
			input:    "TRIM(' ')",
			expected: []string{" "},
		},
		{
			name:     "no arguments",
			input:    "UPPER()",
			expected: []string{""},
		},
		{
			name:     "arguments with spaces",
			input:    "REPLACE('a b','c d')",
			expected: []string{"a b", "c d"},
		},
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
		{
			name:     "no parentheses",
			input:    "UPPER",
			expected: nil,
		},
		{
			name:     "mismatched parentheses",
			input:    "UPPER(",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseArgs(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyReplace(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		old      string
		newStr   string
		expected string
	}{
		{
			name:     "basic replace",
			value:    "hello world world",
			old:      "world",
			newStr:   "universe",
			expected: "hello universe world",
		},
		{
			name:     "no match",
			value:    "hello world",
			old:      "foo",
			newStr:   "bar",
			expected: "hello world",
		},
		{
			name:     "empty old string",
			value:    "hello",
			old:      "",
			newStr:   "x",
			expected: "xhello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyReplace(tt.value, tt.old, tt.newStr)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyReplaceAll(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		old      string
		newStr   string
		expected string
	}{
		{
			name:     "replace all occurrences",
			value:    "foo bar foo baz foo",
			old:      "foo",
			newStr:   "qux",
			expected: "qux bar qux baz qux",
		},
		{
			name:     "no match",
			value:    "hello world",
			old:      "foo",
			newStr:   "bar",
			expected: "hello world",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyReplaceAll(tt.value, tt.old, tt.newStr)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyUpper(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected string
	}{
		{"lowercase", "hello world", "HELLO WORLD"},
		{"mixed case", "HeLLo WoRLd", "HELLO WORLD"},
		{"already uppercase", "HELLO", "HELLO"},
		{"empty string", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyUpper(tt.value)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyLower(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected string
	}{
		{"uppercase", "HELLO WORLD", "hello world"},
		{"mixed case", "HeLLo WoRLd", "hello world"},
		{"already lowercase", "hello", "hello"},
		{"empty string", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyLower(tt.value)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyTrim(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		cutset   string
		expected string
	}{
		{"trim spaces", "  hello  ", " ", "hello"},
		{"trim asterisks", "***hello***", "*", "hello"},
		{"trim multiple chars", "xyzheloxyz", "xyz", "helo"},
		{"no trim needed", "hello", " ", "hello"},
		{"empty string", "", " ", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyTrim(tt.value, tt.cutset)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplySubstr(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		start    int
		length   int
		expected string
	}{
		{"basic substring", "hello world", 0, 5, "hello"},
		{"substring from middle", "hello world", 6, 5, "world"},
		{"length exceeds string", "hello", 0, 10, "hello"},
		{"start at end", "hello", 5, 1, ""},
		{"negative start", "hello", -1, 3, ""},
		{"negative length", "hello", 0, -1, ""},
		{"start beyond length", "hello", 10, 5, ""},
		{"zero length", "hello", 0, 0, ""},
		{"substring entire string", "hello", 0, 5, "hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applySubstr(tt.value, tt.start, tt.length)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyConcatLeft(t *testing.T) {
	tests := []struct {
		name     string
		val      string
		val1     string
		expected string
	}{
		{"basic concat", "world", "hello ", "hello world"},
		{"empty left", "world", "", "world"},
		{"empty right", "", "hello", "hello"},
		{"both empty", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyConcatLeft(tt.val, tt.val1)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyConcatRight(t *testing.T) {
	tests := []struct {
		name     string
		val      string
		val1     string
		expected string
	}{
		{"basic concat", "hello", " world", "hello world"},
		{"empty right", "hello", "", "hello"},
		{"empty left", "", "world", "world"},
		{"both empty", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyConcatRight(tt.val, tt.val1)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyIf(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		condition string
		trueVal   string
		falseVal  string
		expected  string
	}{
		{"condition met", "nill", "nill", "Post", "Repost", "Post"},
		{"condition not met", "something", "nill", "Post", "Repost", "Repost"},
		{"empty value matches empty condition", "", "", "true", "false", "true"},
		{"empty value does not match non-empty", "", "something", "true", "false", "false"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyIf(tt.value, tt.condition, tt.trueVal, tt.falseVal)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestApplyTransforms_ComplexChain(t *testing.T) {
	// Test a complex chain of transformations
	value := "  HELLO world  "
	transforms := []interface{}{
		map[string]interface{}{"function": "TRIM(' ')"},
		map[string]interface{}{"function": "LOWER()"},
		map[string]interface{}{"function": "REPLACE('world','universe')"},
		map[string]interface{}{"function": "UPPER()"},
		map[string]interface{}{"function": "CONCATLEFT('>>> ')"},
		map[string]interface{}{"function": "CONCATRIGHT(' <<<')"},
	}

	result := ApplyTransforms(value, transforms)
	assert.Equal(t, ">>> HELLO UNIVERSE <<<", result)
}

func TestApplyInsert(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		pos       int
		insertStr string
		expected  string
	}{
		{"insert at position 2", "03032026", 2, "-", "03-032026"},
		{"insert at position 0 (prepend)", "hello", 0, ">> ", ">> hello"},
		{"insert at position -1 (clamp to prepend)", "hello", -1, ">> ", ">> hello"},
		{"insert at end of string", "hello", 5, "!", "hello!"},
		{"insert beyond length (append)", "hello", 100, "!", "hello!"},
		{"insert in middle", "helloworld", 5, " ", "hello world"},
		{"insert empty string", "hello", 2, "", "hello"},
		{"insert into empty string", "", 0, "x", "x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyInsert(tt.value, tt.pos, tt.insertStr)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func transformChain(fns ...string) []interface{} {
	out := make([]interface{}, len(fns))
	for i, f := range fns {
		out[i] = map[string]interface{}{"function": f}
	}
	return out
}

// The chain on texau-post-comments.urn (db/migrations/0031): RichAPI only accepts
// "urn:li:activity:<id>", but users paste post URLs.
func TestApplyTransforms_LinkedInPostURLToURN(t *testing.T) {
	chain := transformChain(
		"REMOVEAFTER('?')",
		"REMOVEBEFORE('activity-')",
		"REPLACE_ALL('activity-','urn:li:activity:')",
		"REMOVEBEFORE('urn:li:')",
		"REMOVEAFTER('-')",
		"REMOVEAFTER('/')",
	)
	want := "urn:li:activity:7495891740617449472"
	for _, in := range []string{
		"https://www.linkedin.com/feed/update/urn:li:activity:7495891740617449472",
		"https://www.linkedin.com/feed/update/urn:li:activity:7495891740617449472/",
		"https://www.linkedin.com/posts/patrickcollison_some-title-activity-7495891740617449472-AbCd?utm_source=share",
		"urn:li:activity:7495891740617449472",
	} {
		if got := ApplyTransforms(in, chain); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

// The chain on texau-linkedin-company-employees-search.company_linkedin_url (0031):
// job search returns ".../company/amazon/life", which RichAPI rejects.
func TestApplyTransforms_CompanyURLDropsLifeSuffix(t *testing.T) {
	chain := transformChain(
		"CONCATRIGHT('|')",
		"REPLACE_ALL('/life|','')",
		"REPLACE_ALL('/|','')",
		"REPLACE_ALL('|','')",
	)
	cases := map[string]string{
		"https://www.linkedin.com/company/amazon/life":  "https://www.linkedin.com/company/amazon",
		"https://www.linkedin.com/company/amazon/":      "https://www.linkedin.com/company/amazon",
		"https://www.linkedin.com/company/amazon":       "https://www.linkedin.com/company/amazon",
		"https://www.linkedin.com/company/lifelock":     "https://www.linkedin.com/company/lifelock",
		"https://www.linkedin.com/company/life-at-acme": "https://www.linkedin.com/company/life-at-acme",
	}
	for in, want := range cases {
		if got := ApplyTransforms(in, chain); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
