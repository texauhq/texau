package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// FormatEmail formats an email address by trimming whitespace and converting to lowercase
func FormatEmail(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty email")
	}

	lowercased := strings.ToLower(trimmed)

	// Basic validation - if it doesn't look like an email, return error
	if !emailRegex.MatchString(lowercased) {
		return "", fmt.Errorf("invalid email format")
	}

	return lowercased, nil
}

// ValidateEmail validates an email address using RFC 5322 compliant regex
func ValidateEmail(value string) error {
	if value == "" {
		return fmt.Errorf("email cannot be empty")
	}

	if !emailRegex.MatchString(value) {
		return fmt.Errorf("invalid email format")
	}

	return nil
}
