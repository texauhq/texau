package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// Stock ticker regex: 1-5 uppercase letters/numbers
var stockTickerRegex = regexp.MustCompile(`^[A-Z0-9]{1,5}$`)

// FormatStockTicker formats a stock ticker by converting to uppercase and removing spaces
func FormatStockTicker(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty stock ticker")
	}

	// Remove spaces and convert to uppercase
	formatted := strings.ToUpper(strings.ReplaceAll(trimmed, " ", ""))

	// Basic validation
	if len(formatted) < 1 || len(formatted) > 5 {
		return "", fmt.Errorf("invalid stock ticker length")
	}

	if !stockTickerRegex.MatchString(formatted) {
		return "", fmt.Errorf("invalid stock ticker format")
	}

	return formatted, nil
}

// ValidateStockTicker validates a stock ticker format
func ValidateStockTicker(value string) error {
	if value == "" {
		return fmt.Errorf("stock ticker cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("stock ticker cannot be empty")
	}

	// Convert to uppercase for validation
	trimmed = strings.ToUpper(strings.ReplaceAll(trimmed, " ", ""))

	// Check length
	if len(trimmed) < 1 || len(trimmed) > 5 {
		return fmt.Errorf("invalid stock ticker length")
	}

	// Check format
	if !stockTickerRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid stock ticker format")
	}

	return nil
}

