package formatters

import (
	"fmt"
	"net/url"
	"strings"
)

// FormatURL formats a URL by ensuring it has a valid scheme (defaults to https://)
func FormatURL(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty URL")
	}

	// Remove leading/trailing whitespace
	trimmed = strings.TrimSpace(trimmed)

	// If no scheme, try to add https://
	if !strings.Contains(trimmed, "://") {
		// Remove www. prefix if present (we'll add it back if needed)
		trimmed = strings.TrimPrefix(trimmed, "www.")
		trimmed = strings.TrimPrefix(trimmed, "WWW.")
		trimmed = strings.TrimPrefix(trimmed, "Www.")

		// Add https:// scheme
		trimmed = "https://" + trimmed
	}

	// Parse to validate
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid URL format")
	}

	// Must have a host
	if parsed.Host == "" {
		return "", fmt.Errorf("invalid URL format")
	}

	// Reconstruct URL with normalized scheme
	result := parsed.Scheme + "://" + parsed.Host
	if parsed.Path != "" {
		result += parsed.Path
	}
	if parsed.RawQuery != "" {
		result += "?" + parsed.RawQuery
	}
	if parsed.Fragment != "" {
		result += "#" + parsed.Fragment
	}

	return result, nil
}

// ValidateURL validates that a URL has a valid structure
func ValidateURL(value string) error {
	if value == "" {
		return fmt.Errorf("URL cannot be empty")
	}

	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("invalid URL format")
	}

	// Must have a scheme
	if parsed.Scheme == "" {
		return fmt.Errorf("URL must have a scheme (http:// or https://)")
	}

	// Must have a host
	if parsed.Host == "" {
		return fmt.Errorf("URL must have a host")
	}

	return nil
}
