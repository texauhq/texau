package formatters

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Name regex: allows letters, spaces, hyphens, apostrophes (for names like O'Brien, Mary-Jane)
var nameRegex = regexp.MustCompile(`^[a-zA-Z\s\-']+$`)

// FormatFirstName formats a first name by trimming and applying proper case
func FormatFirstName(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty first name")
	}

	// Basic validation
	if !nameRegex.MatchString(trimmed) {
		return "", fmt.Errorf("invalid first name format")
	}

	// Apply proper case: capitalize first letter of each word
	formatted := toProperCase(trimmed)

	return formatted, nil
}

// ValidateFirstName validates a first name format
func ValidateFirstName(value string) error {
	if value == "" {
		return fmt.Errorf("first name cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("first name cannot be empty")
	}

	// Check format
	if !nameRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid first name format")
	}

	return nil
}

// FormatLastName formats a last name by trimming and applying proper case
func FormatLastName(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty last name")
	}

	// Basic validation
	if !nameRegex.MatchString(trimmed) {
		return "", fmt.Errorf("invalid last name format")
	}

	// Apply proper case: capitalize first letter of each word
	formatted := toProperCase(trimmed)

	return formatted, nil
}

// ValidateLastName validates a last name format
func ValidateLastName(value string) error {
	if value == "" {
		return fmt.Errorf("last name cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("last name cannot be empty")
	}

	// Check format
	if !nameRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid last name format")
	}

	return nil
}

// FormatFullName formats a full name by trimming and applying proper case
func FormatFullName(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty full name")
	}

	// Basic validation
	if !nameRegex.MatchString(trimmed) {
		return "", fmt.Errorf("invalid full name format")
	}

	// Apply proper case: capitalize first letter of each word
	formatted := toProperCase(trimmed)

	// Normalize multiple spaces to single space
	formatted = regexp.MustCompile(`\s+`).ReplaceAllString(formatted, " ")

	return formatted, nil
}

// ValidateFullName validates a full name format
func ValidateFullName(value string) error {
	if value == "" {
		return fmt.Errorf("full name cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("full name cannot be empty")
	}

	// Check format
	if !nameRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid full name format")
	}

	return nil
}

// toProperCase converts a string to proper case (capitalize first letter of each word)
func toProperCase(s string) string {
	if s == "" {
		return s
	}

	words := strings.Fields(s)
	result := make([]string, 0, len(words))

	for _, word := range words {
		if word == "" {
			continue
		}

		// Handle hyphenated names (e.g., "Mary-Jane" -> "Mary-Jane")
		if strings.Contains(word, "-") {
			parts := strings.Split(word, "-")
			formattedParts := make([]string, 0, len(parts))
			for _, part := range parts {
				if part != "" {
					formattedParts = append(formattedParts, capitalizeFirst(part))
				}
			}
			word = strings.Join(formattedParts, "-")
		} else {
			word = capitalizeFirst(word)
		}

		result = append(result, word)
	}

	return strings.Join(result, " ")
}

// capitalizeFirst capitalizes the first letter and lowercases the rest
func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}

	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}

	// Capitalize first letter
	runes[0] = unicode.ToUpper(runes[0])

	// Lowercase the rest
	for i := 1; i < len(runes); i++ {
		runes[i] = unicode.ToLower(runes[i])
	}

	return string(runes)
}
