package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// ID regex: supports UUID, numeric IDs, alphanumeric IDs
var uuidRegex = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var numericIDRegex = regexp.MustCompile(`^\d+$`)
var alphanumericIDRegex = regexp.MustCompile(`^[a-zA-Z0-9\-_]+$`)

// FormatID formats an ID by normalizing case and separators
func FormatID(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty ID")
	}

	// Check if it's a UUID (case-insensitive)
	if matched, _ := regexp.MatchString(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`, trimmed); matched {
		// Format UUID to lowercase
		return strings.ToLower(trimmed), nil
	}

	// For other IDs, trim and validate
	formatted := strings.TrimSpace(trimmed)

	// Basic validation: must be alphanumeric with common separators
	if !alphanumericIDRegex.MatchString(formatted) {
		return "", fmt.Errorf("invalid ID format")
	}

	return formatted, nil
}

// ValidateID validates an ID format (UUID, numeric, or alphanumeric)
func ValidateID(value string) error {
	if value == "" {
		return fmt.Errorf("ID cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("ID cannot be empty")
	}

	// Check UUID format (case-insensitive)
	if matched, _ := regexp.MatchString(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`, trimmed); matched {
		return nil
	}

	// Check numeric ID
	if numericIDRegex.MatchString(trimmed) {
		return nil
	}

	// Check alphanumeric ID
	if alphanumericIDRegex.MatchString(trimmed) {
		return nil
	}

	return fmt.Errorf("invalid ID format")
}

