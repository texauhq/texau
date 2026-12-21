package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// Valid name prefixes
var validPrefixes = map[string]string{
	"mr":        "Mr.",
	"mrs":       "Mrs.",
	"miss":      "Miss",
	"ms":        "Ms.",
	"dr":        "Dr.",
	"prof":      "Prof.",
	"professor": "Prof.",
	"rev":       "Rev.",
	"reverend":  "Rev.",
	"hon":       "Hon.",
	"honorable": "Hon.",
	"sir":       "Sir",
	"madam":     "Madam",
	"dame":      "Dame",
	"lord":      "Lord",
	"lady":      "Lady",
}

// Prefix regex: allows letters, dots, and common prefix formats
var prefixRegex = regexp.MustCompile(`^[a-zA-Z\.]+$`)

// FormatNamePrefix formats a name prefix by standardizing to common format
func FormatNamePrefix(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty name prefix")
	}

	// Convert to lowercase for lookup
	lower := strings.ToLower(trimmed)

	// Remove trailing period if present for lookup
	lookupKey := strings.TrimSuffix(lower, ".")

	// Check if it's a valid prefix
	if standard, ok := validPrefixes[lookupKey]; ok {
		return standard, nil
	}

	// If not in our list but matches pattern, capitalize and add period if needed
	if prefixRegex.MatchString(trimmed) {
		// Capitalize first letter
		var formatted string
		if len(trimmed) == 1 {
			formatted = strings.ToUpper(string(trimmed[0]))
		} else {
			formatted = strings.ToUpper(string(trimmed[0])) + strings.ToLower(trimmed[1:])
		}

		// Add period if it's a short abbreviation (1-3 letters) and doesn't have one
		if len(formatted) <= 3 && !strings.HasSuffix(formatted, ".") {
			formatted += "."
		}

		return formatted, nil
	}

	return "", fmt.Errorf("invalid name prefix format")
}

// ValidateNamePrefix validates a name prefix format
func ValidateNamePrefix(value string) error {
	if value == "" {
		return fmt.Errorf("name prefix cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("name prefix cannot be empty")
	}

	// Convert to lowercase for lookup
	lower := strings.ToLower(trimmed)
	lookupKey := strings.TrimSuffix(lower, ".")

	// Check if it's a valid prefix
	if _, ok := validPrefixes[lookupKey]; ok {
		return nil
	}

	// If not in our list, check if it matches the pattern
	if prefixRegex.MatchString(trimmed) {
		return nil
	}

	return fmt.Errorf("invalid name prefix format")
}
