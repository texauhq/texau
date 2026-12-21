package formatters

import (
	"fmt"
	"strings"
	"time"
)

// Common date formats to try parsing
var dateFormats = []string{
	time.RFC3339,
	time.RFC3339Nano,
	"2006-01-02",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04:05Z",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02 15:04:05",
	"2006/01/02",
	"01/02/2006",
	"02/01/2006", // European format
	"2006-01-02 15:04:05.000000",
	time.RFC822,
	time.RFC822Z,
	time.RFC1123,
	time.RFC1123Z,
}

// FormatDate formats a date string into ISO 8601 format (2006-01-02)
func FormatDate(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty date")
	}

	// Try parsing with various formats
	var parsedTime time.Time
	var err error
	parsed := false

	for _, format := range dateFormats {
		parsedTime, err = time.Parse(format, trimmed)
		if err == nil {
			parsed = true
			break
		}
	}

	if !parsed {
		return "", fmt.Errorf("invalid date format")
	}

	// Format as ISO 8601 (YYYY-MM-DD)
	return parsedTime.Format("2006-01-02"), nil
}

// ValidateDate validates that a date string is parseable
func ValidateDate(value string) error {
	if value == "" {
		return fmt.Errorf("date cannot be empty")
	}

	trimmed := strings.TrimSpace(value)

	// Try parsing with various formats
	for _, format := range dateFormats {
		_, err := time.Parse(format, trimmed)
		if err == nil {
			return nil
		}
	}

	return fmt.Errorf("invalid date format")
}
