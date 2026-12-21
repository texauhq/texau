package clients

import (
	"regexp"
	"strings"
)

var (
	placeholderRe = regexp.MustCompile(`\{\{([^}]+)\}\}`)
	markdownRe    = regexp.MustCompile("(?s)```(?:json)?\\s*([\\s\\S]*?)\\s*```")
)

// ExtractJSONFromMarkdown removes markdown code blocks from the response
// It handles both ```json and ``` code blocks and extracts the content
func ExtractJSONFromMarkdown(text string) string {
	matches := markdownRe.FindStringSubmatch(text)

	if len(matches) > 1 {
		return matches[1]
	}

	return text
}

// ExtractPlaceholdersFromPrompt extracts all placeholders in the format {{placeholder_name}}
// from a prompt text and returns them as a concatenated string
func ExtractPlaceholdersFromPrompt(promptText string) string {
	matches := placeholderRe.FindAllString(promptText, -1)

	if len(matches) == 0 {
		return ""
	}

	// Concatenate all placeholders
	result := ""
	for _, match := range matches {
		result += match
	}

	return result
}

// ExtractPlaceholderNames extracts all placeholder names in the format {{placeholder_name}}
// or {{placeholder_name?}} from a prompt text and returns them as a deduplicated slice of strings.
// The optional marker ? is stripped so callers always receive clean variable names.
// Surrounding whitespace is trimmed from each name so that {{ name }} and {{name}}
// are treated as the same variable, matching the runtime substitution behaviour.
// Placeholders that are empty after trimming (e.g. {{ }}) are silently dropped.
func ExtractPlaceholderNames(promptText string) []string {
	matches := placeholderRe.FindAllStringSubmatch(promptText, -1)

	seen := make(map[string]struct{})
	names := []string{}
	for _, m := range matches {
		if len(m) > 1 {
			name := strings.TrimSuffix(strings.TrimSpace(m[1]), "?")
			if name == "" {
				continue
			}
			if _, exists := seen[name]; !exists {
				seen[name] = struct{}{}
				names = append(names, name)
			}
		}
	}
	return names
}
