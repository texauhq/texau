package formatters

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Twitter/X URL patterns
var twitterURLRegex = regexp.MustCompile(`^(https?://)?(www\.)?(twitter\.com|x\.com)/[a-zA-Z0-9_]{1,15}/?$`)

// FormatTwitterURL formats a Twitter/X URL by ensuring it has https:// scheme and proper format
func FormatTwitterURL(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty Twitter URL")
	}

	// Remove trailing slash
	trimmed = strings.TrimSuffix(trimmed, "/")

	// If no scheme, add https://
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}

	// Normalize domain (x.com or twitter.com)
	if strings.Contains(trimmed, "twitter.com") {
		// Keep twitter.com
	} else if strings.Contains(trimmed, "x.com") {
		// Keep x.com
	} else {
		// Default to x.com
		if !strings.Contains(trimmed, "www.") {
			trimmed = strings.Replace(trimmed, "https://", "https://www.", 1)
		}
		trimmed = strings.Replace(trimmed, "www.x.com", "x.com", 1)
		trimmed = strings.Replace(trimmed, "www.twitter.com", "twitter.com", 1)
	}

	// Parse to validate
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid Twitter URL format")
	}

	// Must be twitter.com or x.com domain
	if !strings.HasSuffix(parsed.Host, "twitter.com") && !strings.HasSuffix(parsed.Host, "x.com") {
		return "", fmt.Errorf("invalid Twitter URL domain")
	}

	// Validate path format
	if !twitterURLRegex.MatchString(trimmed) {
		return "", fmt.Errorf("invalid Twitter URL format")
	}

	// Reconstruct URL
	result := parsed.Scheme + "://" + parsed.Host + parsed.Path
	if parsed.RawQuery != "" {
		result += "?" + parsed.RawQuery
	}

	return result, nil
}

// ValidateTwitterURL validates a Twitter/X URL format
func ValidateTwitterURL(value string) error {
	if value == "" {
		return fmt.Errorf("Twitter URL cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("Twitter URL cannot be empty")
	}

	// Check if it matches Twitter URL pattern
	if !twitterURLRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid Twitter URL format")
	}

	// Try to parse as URL
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid Twitter URL format")
	}

	// Must be twitter.com or x.com domain
	if parsed.Host != "" && !strings.HasSuffix(parsed.Host, "twitter.com") && !strings.HasSuffix(parsed.Host, "x.com") {
		return fmt.Errorf("invalid Twitter URL domain")
	}

	return nil
}

