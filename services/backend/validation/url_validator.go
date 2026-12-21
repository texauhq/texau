package validation

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	playgroundValidator "github.com/go-playground/validator/v10"
)

var (
	// httpSchemeRegex matches HTTP/HTTPS scheme at the start of a URL
	httpSchemeRegex = regexp.MustCompile(`(?i)^https?://`)

	// ipv4Regex matches IPv4 addresses
	ipv4Regex = regexp.MustCompile(`^((25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)$`)

	// ipv6Regex matches IPv6 addresses (comprehensive - matches full, compressed, and IPv6-mapped IPv4 addresses)
	ipv6Regex = regexp.MustCompile(`^(([0-9A-Fa-f]{1,4}:){7}([0-9A-Fa-f]{1,4}|:)|(([0-9A-Fa-f]{1,4}:){1,7}:)|(([0-9A-Fa-f]{1,4}:){1,6}:[0-9A-Fa-f]{1,4})|(([0-9A-Fa-f]{1,4}:){1,5}(:[0-9A-Fa-f]{1,4}){1,2})|(([0-9A-Fa-f]{1,4}:){1,4}(:[0-9A-Fa-f]{1,4}){1,3})|(([0-9A-Fa-f]{1,4}:){1,3}(:[0-9A-Fa-f]{1,4}){1,4})|(([0-9A-Fa-f]{1,4}:){1,2}(:[0-9A-Fa-f]{1,4}){1,5})|([0-9A-Fa-f]{1,4}:)((:[0-9A-Fa-f]{1,4}){1,6})|(:)((:[0-9A-Fa-f]{1,4}){1,7}|:)|fe80:(:[0-9A-Fa-f]{0,4}){0,4}%[0-9a-zA-Z]{1,}|::(ffff(:0{1,4}){0,1}:){0,1}((25[0-5]|(2[0-4]|1{0,1}[0-9])?[0-9])\.){3,3}(25[0-5]|(2[0-4]|1{0,1}[0-9])?[0-9])|([0-9A-Fa-f]{1,4}:){1,4}:((25[0-5]|(2[0-4]|1{0,1}[0-9])?[0-9])\.){3,3}(25[0-5]|(2[0-4]|1{0,1}[0-9])?[0-9]))$`)

	// domainRegex validates domain name format - allows single character labels
	domainRegex = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$`)

	// singleCharDomainRegex - relaxed regex that allows single character labels
	singleCharDomainRegex = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)*[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.[a-zA-Z]{2,}$`)

	// dangerousSchemes lists schemes that should be blocked
	dangerousSchemes = []string{
		"javascript:", "data:", "vbscript:", "file:", "ftp://",
		"mailto:", "about:", "blob:", "tel:", "ssh://", "git://",
	}

	// invalidURLChars lists characters that shouldn't appear in URLs
	invalidURLChars = []string{"<", ">", "{", "}", "|", "\\", "^", "`", "[", "]"}
)

func IsValidURL(fl playgroundValidator.FieldLevel) bool {
	value := fl.Field().String()

	// Trim and remove spaces
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, " ", "")

	if value == "" {
		return false
	}

	// Minimum length check
	if len(value) < 4 {
		return false
	}

	lowerValue := strings.ToLower(value)

	// Block dangerous schemes
	for _, scheme := range dangerousSchemes {
		if strings.HasPrefix(lowerValue, scheme) {
			return false
		}
	}

	// Check for invalid characters
	for _, char := range invalidURLChars {
		if strings.Contains(value, char) {
			return false
		}
	}

	// Check for non-ASCII characters (emojis, unicode)
	for _, r := range value {
		if r > 127 {
			return false
		}
	}

	// Add protocol if missing to make URL parsing work
	urlToParse := value
	if !httpSchemeRegex.MatchString(value) {
		// Check if it looks like a domain before adding protocol
		if !looksLikeDomain(value) {
			return false
		}
		urlToParse = "https://" + value
	}

	// Validate scheme is only http or https
	if strings.Contains(value, "://") && !httpSchemeRegex.MatchString(value) {
		return false
	}

	// Parse URL
	urlObj, err := url.Parse(urlToParse)
	if err != nil {
		return false
	}

	hostname := urlObj.Hostname()
	if hostname == "" {
		return false
	}

	// Reject IP addresses
	if isValidIPAddress(hostname) {
		return false
	}

	// Reject localhost
	if hostname == "localhost" {
		return false
	}

	// Validate port if present
	if urlObj.Port() != "" {
		port, err := strconv.Atoi(urlObj.Port())
		if err != nil {
			return false
		}
		// Port must be between 1 and 65535.
		// Note: port 0 is valid in some low-level networking contexts (meaning "choose any available port"),
		// but for URL validation in this service we intentionally reject port 0 and require an explicit port.
		if port < 1 || port > 65535 {
			return false
		}
	}

	// Check for userinfo (potential security issue like https://google.com@evil.com)
	if urlObj.User != nil && urlObj.User.String() != "" {
		return false
	}

	// Check for invalid hostname patterns
	if strings.Contains(hostname, "..") {
		return false
	}
	if strings.HasPrefix(hostname, ".") || strings.HasSuffix(hostname, ".") {
		return false
	}

	// Check each label for leading/trailing hyphens
	labels := strings.Split(hostname, ".")
	for _, label := range labels {
		if label == "" {
			return false
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
	}

	// Validate domain name format
	return isValidDomainName(hostname)
}

// looksLikeDomain checks if a string looks like it could be a domain
func looksLikeDomain(str string) bool {
	// Must contain at least one dot
	if !strings.Contains(str, ".") {
		return false
	}

	// Extract just the domain part (before any path/query)
	domainPart := strings.Split(str, "/")[0]
	domainPart = strings.Split(domainPart, "?")[0]
	domainPart = strings.Split(domainPart, "#")[0]

	// Check for valid domain characters
	for _, r := range domainPart {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') &&
			(r < '0' || r > '9') && r != '.' && r != '-' && r != ':' {
			return false
		}
	}

	return len(domainPart) >= 4 // minimum like "a.co"
}

// isValidIPAddress validates if a string is a valid IP address (IPv4 or IPv6)
func isValidIPAddress(hostname string) bool {
	if ipv4Regex.MatchString(hostname) {
		return true
	}
	return ipv6Regex.MatchString(hostname)
}

// isValidDomainName validates if a string is a valid domain name
// Must contain at least one dot (for TLD) to be considered valid
func isValidDomainName(hostname string) bool {
	// Domain must contain at least one dot (for TLD)
	// This prevents strings like "hhuehue" from passing
	if !strings.Contains(hostname, ".") {
		return false
	}

	// Try standard domain regex first
	if domainRegex.MatchString(hostname) {
		return true
	}

	// Try relaxed regex that allows single character labels
	return singleCharDomainRegex.MatchString(hostname)
}
