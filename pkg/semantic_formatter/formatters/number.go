package formatters

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Number regex: supports integers and decimals
var numberRegex = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// FormatNumber formats a number by removing commas, spaces, and other formatting
func FormatNumber(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty number")
	}

	// Remove commas (thousand separators)
	cleaned := strings.ReplaceAll(trimmed, ",", "")

	// Remove spaces
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	// Validate it's a valid number
	if !numberRegex.MatchString(cleaned) {
		return "", fmt.Errorf("invalid number format")
	}

	// Parse to validate it's a valid number
	_, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return "", fmt.Errorf("invalid number format")
	}

	return cleaned, nil
}

// ValidateNumber validates that a value is a valid number
func ValidateNumber(value string) error {
	if value == "" {
		return fmt.Errorf("number cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("number cannot be empty")
	}

	// Remove commas and spaces for validation
	cleaned := strings.ReplaceAll(trimmed, ",", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	// Check if it matches numeric pattern
	if !numberRegex.MatchString(cleaned) {
		return fmt.Errorf("invalid number format")
	}

	// Try to parse as float
	_, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return fmt.Errorf("invalid number format")
	}

	return nil
}

