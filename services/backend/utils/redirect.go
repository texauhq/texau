package utils

import (
	"net/url"
	"strings"
)

// IsAllowedRedirectURL reports whether redirectURL is an http(s) URL on the same host
// as frontendURL or a subdomain of frontendURL.
func IsAllowedRedirectURL(redirectURL string, frontendURL string) bool {
	if redirectURL == "" || frontendURL == "" {
		return false
	}

	parsed, err := url.Parse(redirectURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}

	allowed, err := url.Parse(frontendURL)
	if err != nil || allowed.Host == "" {
		return false
	}

	return parsed.Host == allowed.Host || strings.HasSuffix(parsed.Host, "."+allowed.Host)
}
