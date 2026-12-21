package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// Range regex: supports formats like "10-50", "10 to 50", "10-50 employees", etc.
var rangeRegex = regexp.MustCompile(`^(\d+)\s*(-|~|to)\s*(\d+)$`)

// FormatRange formats a range value by normalizing separators
func FormatRange(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty range")
	}

	// Convert to lowercase
	trimmed = strings.ToLower(trimmed)

	// Normalize separators: "to", "~", "-" -> "-"
	formatted := regexp.MustCompile(`\s+to\s+`).ReplaceAllString(trimmed, "-")
	formatted = regexp.MustCompile(`\s*~\s*`).ReplaceAllString(formatted, "-")
	formatted = regexp.MustCompile(`\s*-\s*`).ReplaceAllString(formatted, "-")

	// Remove common suffixes like "employees", "people", etc.
	formatted = regexp.MustCompile(`\s*(employees?|people|staff|workers?)$`).ReplaceAllString(formatted, "")

	// Validate format
	if !rangeRegex.MatchString(formatted) {
		return "", fmt.Errorf("invalid range format")
	}

	// Extract numbers and validate order
	matches := rangeRegex.FindStringSubmatch(formatted)
	if len(matches) != 3 {
		return "", fmt.Errorf("invalid range format")
	}

	return matches[1] + "-" + matches[2], nil
}

// ValidateRange validates a range format
func ValidateRange(value string) error {
	if value == "" {
		return fmt.Errorf("range cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("range cannot be empty")
	}

	// Convert to lowercase
	trimmed = strings.ToLower(trimmed)

	// Normalize separators
	formatted := regexp.MustCompile(`\s+to\s+`).ReplaceAllString(trimmed, "-")
	formatted = regexp.MustCompile(`\s*~\s*`).ReplaceAllString(formatted, "-")
	formatted = regexp.MustCompile(`\s*-\s*`).ReplaceAllString(formatted, "-")

	// Remove common suffixes
	formatted = regexp.MustCompile(`\s*(employees?|people|staff|workers?)$`).ReplaceAllString(formatted, "")

	// Check format
	if !rangeRegex.MatchString(formatted) {
		return fmt.Errorf("invalid range format")
	}

	return nil
}
