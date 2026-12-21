package formatters

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var currencyRegex = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// FormatCurrency formats a currency value by stripping currency symbols, commas, and whitespace
// Returns a numeric string representation
func FormatCurrency(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty currency value")
	}

	// Remove currency symbols ($, €, £, ¥, etc.)
	cleaned := strings.ReplaceAll(trimmed, "$", "")
	cleaned = strings.ReplaceAll(cleaned, "€", "")
	cleaned = strings.ReplaceAll(cleaned, "£", "")
	cleaned = strings.ReplaceAll(cleaned, "¥", "")
	cleaned = strings.ReplaceAll(cleaned, "₹", "")

	// Remove commas (thousand separators)
	cleaned = strings.ReplaceAll(cleaned, ",", "")

	// Remove whitespace
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	// Validate it's a valid number
	if !currencyRegex.MatchString(cleaned) {
		return "", fmt.Errorf("invalid currency format")
	}

	// Parse to validate it's a valid number
	_, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return "", fmt.Errorf("invalid currency format")
	}

	return cleaned, nil
}

// ValidateCurrency validates that a currency value is a valid number
func ValidateCurrency(value string) error {
	if value == "" {
		return fmt.Errorf("currency cannot be empty")
	}

	// Check if it matches numeric pattern (with optional decimal)
	if !currencyRegex.MatchString(value) {
		return fmt.Errorf("invalid currency format")
	}

	// Try to parse as float
	_, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fmt.Errorf("invalid currency format")
	}

	return nil
}
