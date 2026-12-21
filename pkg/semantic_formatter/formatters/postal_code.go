package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// Postal code regex: supports US ZIP (5 or 5+4), Canadian (A1A 1A1), UK (SW1A 1AA), etc.
var postalCodeRegex = regexp.MustCompile(`^[A-Z0-9\s\-]{3,10}$`)

// FormatPostalCode formats a postal code by normalizing separators and converting to uppercase
func FormatPostalCode(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty postal code")
	}

	// Convert to uppercase
	formatted := strings.ToUpper(trimmed)

	// Normalize separators: keep single space or hyphen
	formatted = regexp.MustCompile(`[\s\-]+`).ReplaceAllString(formatted, " ")
	formatted = strings.TrimSpace(formatted)

	// Basic validation
	if len(formatted) < 3 || len(formatted) > 10 {
		return "", fmt.Errorf("invalid postal code length")
	}

	// Check format (alphanumeric with spaces/hyphens)
	if !postalCodeRegex.MatchString(formatted) {
		return "", fmt.Errorf("invalid postal code format")
	}

	return formatted, nil
}

// ValidatePostalCode validates a postal code format
func ValidatePostalCode(value string) error {
	if value == "" {
		return fmt.Errorf("postal code cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("postal code cannot be empty")
	}

	// Check length
	if len(trimmed) < 3 || len(trimmed) > 10 {
		return fmt.Errorf("invalid postal code length")
	}

	// Check format (alphanumeric with spaces/hyphens)
	if !postalCodeRegex.MatchString(strings.ToUpper(trimmed)) {
		return fmt.Errorf("invalid postal code format")
	}

	return nil
}
