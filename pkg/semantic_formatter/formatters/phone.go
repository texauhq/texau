package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// Phone regex: supports various formats
// E.164 format: +1234567890
// US format: (123) 456-7890, 123-456-7890, 123.456.7890
// International: +1-123-456-7890, +44 20 1234 5678
var phoneRegex = regexp.MustCompile(`^[\+]?[(]?[0-9]{1,4}[)]?[-\s\.]?[(]?[0-9]{1,4}[)]?[-\s\.]?[0-9]{1,9}$`)

// FormatPhone formats a phone number by removing common separators and normalizing
func FormatPhone(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty phone number")
	}

	// Remove common separators: spaces, dashes, dots, parentheses
	cleaned := strings.ReplaceAll(trimmed, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, ".", "")
	cleaned = strings.ReplaceAll(cleaned, "(", "")
	cleaned = strings.ReplaceAll(cleaned, ")", "")

	// If it doesn't start with +, and looks like a US number, format as E.164
	if !strings.HasPrefix(cleaned, "+") && len(cleaned) == 10 {
		// Assume US number, add +1
		cleaned = "+1" + cleaned
	} else if !strings.HasPrefix(cleaned, "+") && len(cleaned) == 11 && strings.HasPrefix(cleaned, "1") {
		// US number with country code
		cleaned = "+" + cleaned
	}

	// Basic validation
	if len(cleaned) < 7 || len(cleaned) > 15 {
		return "", fmt.Errorf("invalid phone number length")
	}

	// Check if it's all digits (after +)
	if cleaned[0] == '+' {
		if !regexp.MustCompile(`^\+[0-9]{7,14}$`).MatchString(cleaned) {
			return "", fmt.Errorf("invalid phone number format")
		}
	} else {
		if !regexp.MustCompile(`^[0-9]{7,14}$`).MatchString(cleaned) {
			return "", fmt.Errorf("invalid phone number format")
		}
	}

	return cleaned, nil
}

// ValidatePhone validates a phone number format
func ValidatePhone(value string) error {
	if value == "" {
		return fmt.Errorf("phone number cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("phone number cannot be empty")
	}

	// Remove common separators for validation
	cleaned := strings.ReplaceAll(trimmed, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, ".", "")
	cleaned = strings.ReplaceAll(cleaned, "(", "")
	cleaned = strings.ReplaceAll(cleaned, ")", "")

	// Check length (E.164: max 15 digits including country code)
	if len(cleaned) < 7 || len(cleaned) > 15 {
		return fmt.Errorf("invalid phone number length")
	}

	// Must be digits (with optional leading +)
	if cleaned[0] == '+' {
		if !regexp.MustCompile(`^\+[0-9]{7,14}$`).MatchString(cleaned) {
			return fmt.Errorf("invalid phone number format")
		}
	} else {
		if !regexp.MustCompile(`^[0-9]{7,14}$`).MatchString(cleaned) {
			return fmt.Errorf("invalid phone number format")
		}
	}

	return nil
}
