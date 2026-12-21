package formatters

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// LinkedIn URL patterns
var linkedinURLRegex = regexp.MustCompile(`^(https?://)?(www\.)?linkedin\.com/(in|company|school|pub)/[a-zA-Z0-9\-_/]+/?$`)

// FormatLinkedinURL formats a LinkedIn URL by ensuring it has https:// scheme and proper format
func FormatLinkedinURL(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty LinkedIn URL")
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
		return "", fmt.Errorf("invalid LinkedIn URL format")
	}

	// Must be linkedin.com domain
	if !strings.HasSuffix(parsed.Host, "linkedin.com") {
		return "", fmt.Errorf("invalid LinkedIn URL domain")
	}

	// Validate path format
	if !linkedinURLRegex.MatchString(trimmed) {
		return "", fmt.Errorf("invalid LinkedIn URL format")
	}

	// Reconstruct URL
	result := parsed.Scheme + "://" + parsed.Host + parsed.Path
	if parsed.RawQuery != "" {
		result += "?" + parsed.RawQuery
	}

	return result, nil
}

// ValidateLinkedinURL validates a LinkedIn URL format
func ValidateLinkedinURL(value string) error {
	if value == "" {
		return fmt.Errorf("LinkedIn URL cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("LinkedIn URL cannot be empty")
	}

	// Check if it matches LinkedIn URL pattern
	if !linkedinURLRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid LinkedIn URL format")
	}

	// Try to parse as URL
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid LinkedIn URL format")
	}

	// Must be linkedin.com domain
	if parsed.Host != "" && !strings.HasSuffix(parsed.Host, "linkedin.com") {
		return fmt.Errorf("invalid LinkedIn URL domain")
	}

	return nil
}
