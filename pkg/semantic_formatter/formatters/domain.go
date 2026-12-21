package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// Domain regex: valid domain name (RFC 1035)
var domainRegex = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$`)

// FormatDomain formats a domain name by converting to lowercase and removing protocol
func FormatDomain(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty domain")
	}

	// Remove protocol if present
	trimmed = strings.TrimPrefix(trimmed, "http://")
	trimmed = strings.TrimPrefix(trimmed, "https://")
	trimmed = strings.TrimPrefix(trimmed, "www.")

	// Convert to lowercase
	formatted := strings.ToLower(trimmed)

	// Remove path if present (keep only domain)
	if idx := strings.Index(formatted, "/"); idx != -1 {
		formatted = formatted[:idx]
	}

	// Basic validation
	if !domainRegex.MatchString(formatted) {
		return "", fmt.Errorf("invalid domain format")
	}

	return formatted, nil
}

// ValidateDomain validates a domain name format
func ValidateDomain(value string) error {
	if value == "" {
		return fmt.Errorf("domain cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("domain cannot be empty")
	}

	// Remove protocol if present for validation
	trimmed = strings.TrimPrefix(trimmed, "http://")
	trimmed = strings.TrimPrefix(trimmed, "https://")
	trimmed = strings.TrimPrefix(trimmed, "www.")

	// Remove path if present
	if idx := strings.Index(trimmed, "/"); idx != -1 {
		trimmed = trimmed[:idx]
	}

	// Convert to lowercase for validation
	trimmed = strings.ToLower(trimmed)

	// Check format
	if !domainRegex.MatchString(trimmed) {
		return fmt.Errorf("invalid domain format")
	}

	return nil
}

