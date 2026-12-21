package formatters

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Integer regex: whole numbers only
var integerRegex = regexp.MustCompile(`^-?\d+$`)

// FormatInteger formats an integer by removing commas, spaces, and decimal parts
func FormatInteger(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty integer")
	}

	// Remove commas (thousand separators)
	cleaned := strings.ReplaceAll(trimmed, ",", "")

	// Remove spaces
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	// Remove decimal part if present (truncate, don't round)
	if idx := strings.Index(cleaned, "."); idx != -1 {
		cleaned = cleaned[:idx]
	}

	// Validate it's a valid integer
	if !integerRegex.MatchString(cleaned) {
		return "", fmt.Errorf("invalid integer format")
	}

	// Parse to validate it's a valid integer
	_, err := strconv.ParseInt(cleaned, 10, 64)
	if err != nil {
		return "", fmt.Errorf("invalid integer format")
	}

	return cleaned, nil
}

// ValidateInteger validates that a value is a valid integer
func ValidateInteger(value string) error {
	if value == "" {
		return fmt.Errorf("integer cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("integer cannot be empty")
	}

	// Remove commas and spaces for validation
	cleaned := strings.ReplaceAll(trimmed, ",", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	// Remove decimal part if present
	if idx := strings.Index(cleaned, "."); idx != -1 {
		cleaned = cleaned[:idx]
	}

	// Check if it matches integer pattern
	if !integerRegex.MatchString(cleaned) {
		return fmt.Errorf("invalid integer format")
	}

	// Try to parse as integer
	_, err := strconv.ParseInt(cleaned, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid integer format")
	}

	return nil
}

