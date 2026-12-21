package formatters

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Crunchbase URL patterns
var crunchbaseURLRegex = regexp.MustCompile(`^(https?://)?(www\.)?crunchbase\.com/(organization|person|funding_round|acquisition|ipo)/[a-zA-Z0-9\-_/]+/?$`)

// FormatCrunchbaseURL formats a Crunchbase URL by ensuring it has https:// scheme and proper format
func FormatCrunchbaseURL(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty Crunchbase URL")
	}

	// Remove trailing slash
	trimmed = strings.TrimSuffix(trimmed, "/")

	// If no scheme, add https://
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}

	// Ensure www. prefix
	if !strings.Contains(trimmed, "www.") {
		trimmed = strings.Replace(trimmed, "https://", "https://www.", 1)
		trimmed = strings.Replace(trimmed, "http://", "http://www.", 1)
	}

	// Parse to validate
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid Crunchbase URL format")
	}

	// Must be crunchbase.com domain
	if !strings.HasSuffix(parsed.Host, "crunchbase.com") {
		return "", fmt.Errorf("invalid Crunchbase URL domain")
	}

	// Validate path format
	if !crunchbaseURLRegex.MatchString(trimmed) {
		return "", fmt.Errorf("invalid Crunchbase URL format")
	}

	// Reconstruct URL
	result := parsed.Scheme + "://" + parsed.Host + parsed.Path
	if parsed.RawQuery != "" {
		result += "?" + parsed.RawQuery
	}

	return result, nil
}

// ValidateCrunchbaseURL validates a Crunchbase URL format
func ValidateCrunchbaseURL(value string) error {
	if value == "" {
		return fmt.Errorf("Crunchbase URL cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("Crunchbase URL cannot be empty")
	}

	// Check if it matches Crunchbase URL pattern
	if !crunchbaseURLRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid Crunchbase URL format")
	}

	// Try to parse as URL
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid Crunchbase URL format")
	}

	// Must be crunchbase.com domain
	if parsed.Host != "" && !strings.HasSuffix(parsed.Host, "crunchbase.com") {
		return fmt.Errorf("invalid Crunchbase URL domain")
	}

	return nil
}

