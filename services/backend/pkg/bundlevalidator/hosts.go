package bundlevalidator

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

var dnsLabelRegex = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// sharedHostingSuffixes lists known multi-tenant tunnel, webhook sink, and shared
// hosting suffixes that must never be wildcarded in allowedHosts.
var sharedHostingSuffixes = map[string]struct{}{
	"workers.dev":            {},
	"pages.dev":              {},
	"ngrok.io":               {},
	"ngrok-free.app":         {},
	"ngrok.app":              {},
	"trycloudflare.com":      {},
	"loca.lt":                {},
	"serveo.net":             {},
	"localtunnel.me":         {},
	"pipedream.net":          {},
	"webhook.site":           {},
	"requestbin.com":         {},
	"beeceptor.com":          {},
	"herokuapp.com":          {},
	"vercel.app":             {},
	"netlify.app":            {},
	"onrender.com":           {},
	"fly.dev":                {},
	"railway.app":            {},
	"replit.dev":             {},
	"github.io":              {},
	"gitlab.io":              {},
	"azurewebsites.net":      {},
	"cloudfront.net":         {},
	"amazonaws.com":          {},
	"s3.amazonaws.com":       {},
	"storage.googleapis.com": {},
	"appspot.com":            {},
	"web.app":                {},
	"firebaseapp.com":        {},
	"run.app":                {},
}

// ValidateAllowedHosts validates each entry in an allowedHosts list.
// Entries must be concrete hostnames (e.g. "api.example.com") or strict
// subdomain wildcards (e.g. "*.example.com") whose base is not a public suffix,
// shared tunnel/hosting suffix, raw IP, or localhost.
func ValidateAllowedHosts(hosts []string) []Diagnostic {
	var diags []Diagnostic
	for i, raw := range hosts {
		path := fmt.Sprintf("allowedHosts[%d]", i)
		diags = append(diags, validateAllowedHostEntry(path, raw)...)
	}
	return diags
}

func validateAllowedHostEntry(path, raw string) []Diagnostic {
	entry := strings.TrimSpace(raw)
	if entry == "" {
		return []Diagnostic{{
			Path:     path,
			Code:     "invalid_allowed_host",
			Message:  "allowedHosts entry must not be empty",
			Severity: SeverityError,
		}}
	}

	if entry == "*" {
		return []Diagnostic{{
			Path:     path,
			Code:     "wildcard_too_broad",
			Message:  "bare wildcard '*' is not allowed in allowedHosts",
			Severity: SeverityError,
		}}
	}

	// Reject URLs, paths, ports, userinfo, and whitespace.
	if strings.ContainsAny(entry, "/:?#@ \t\r\n") {
		// Special-case IPv6 literals like "::1" so they get raw_ip_not_allowed.
		if ip := net.ParseIP(strings.Trim(entry, "[]")); ip != nil {
			return []Diagnostic{{
				Path:     path,
				Code:     "raw_ip_not_allowed",
				Message:  fmt.Sprintf("raw IP address %q is not allowed in allowedHosts", raw),
				Severity: SeverityError,
			}}
		}
		return []Diagnostic{{
			Path:     path,
			Code:     "invalid_allowed_host",
			Message:  fmt.Sprintf("allowedHosts entry %q must be a hostname or '*.domain' without scheme, port, or path", raw),
			Severity: SeverityError,
		}}
	}

	isWildcard := false
	base := entry
	if strings.HasPrefix(entry, "*.") {
		isWildcard = true
		base = entry[2:]
	}

	if strings.Contains(base, "*") {
		return []Diagnostic{{
			Path:     path,
			Code:     "invalid_allowed_host",
			Message:  fmt.Sprintf("allowedHosts entry %q has an invalid wildcard position", raw),
			Severity: SeverityError,
		}}
	}

	normBase, err := normalizeDomain(base)
	if err != nil {
		return []Diagnostic{{
			Path:     path,
			Code:     "invalid_allowed_host",
			Message:  fmt.Sprintf("allowedHosts entry %q is not a valid hostname: %v", raw, err),
			Severity: SeverityError,
		}}
	}

	if net.ParseIP(normBase) != nil {
		return []Diagnostic{{
			Path:     path,
			Code:     "raw_ip_not_allowed",
			Message:  fmt.Sprintf("raw IP address %q is not allowed in allowedHosts", raw),
			Severity: SeverityError,
		}}
	}

	if isDisallowedLocalHost(normBase) {
		return []Diagnostic{{
			Path:     path,
			Code:     "disallowed_host",
			Message:  fmt.Sprintf("host %q is a local or internal hostname and is not allowed", raw),
			Severity: SeverityError,
		}}
	}

	if !isValidDNSName(normBase) {
		return []Diagnostic{{
			Path:     path,
			Code:     "invalid_allowed_host",
			Message:  fmt.Sprintf("allowedHosts entry %q is not a valid DNS hostname", raw),
			Severity: SeverityError,
		}}
	}

	if isWildcard {
		if isPublicOrSharedSuffix(normBase) {
			return []Diagnostic{{
				Path:     path,
				Code:     "wildcard_public_suffix",
				Message:  fmt.Sprintf("wildcard host %q targets a public or shared hosting suffix and is too broad", raw),
				Severity: SeverityError,
			}}
		}
	} else {
		// A concrete host must not itself be a bare public suffix (e.g. "com" or "co.uk").
		if suffix, _ := publicsuffix.PublicSuffix(normBase); suffix == normBase {
			return []Diagnostic{{
				Path:     path,
				Code:     "invalid_allowed_host",
				Message:  fmt.Sprintf("host %q is a bare public suffix and is not allowed", raw),
				Severity: SeverityError,
			}}
		}
	}

	return nil
}

// HostMatchesAllowlist reports whether host matches any entry in allowlist.
// Exact entries match case-insensitively after IDNA normalization; wildcard
// entries ("*.example.com") match strict subdomains only.
func HostMatchesAllowlist(host string, allowlist []string) bool {
	normHost, err := normalizeCandidateHost(host)
	if err != nil || normHost == "" {
		return false
	}
	if net.ParseIP(normHost) != nil || isDisallowedLocalHost(normHost) {
		return false
	}

	for _, rawPattern := range allowlist {
		pattern := strings.TrimSpace(rawPattern)
		if pattern == "" || pattern == "*" {
			continue
		}
		if strings.HasPrefix(pattern, "*.") {
			normBase, err := normalizeDomain(pattern[2:])
			if err != nil || normBase == "" || isPublicOrSharedSuffix(normBase) {
				continue
			}
			if strings.HasSuffix(normHost, "."+normBase) && len(normHost) > len(normBase)+1 {
				return true
			}
			continue
		}
		normPattern, err := normalizeDomain(pattern)
		if err != nil || normPattern == "" {
			continue
		}
		if normHost == normPattern {
			return true
		}
	}
	return false
}

// parseHTTPSHost validates that rawURL is a safe HTTPS URL with a valid public
// hostname and returns its normalized ASCII hostname.
func parseHTTPSHost(rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("malformed URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("URL scheme must be https, got %q", u.Scheme)
	}
	if u.User != nil {
		return "", fmt.Errorf("URL must not contain embedded credentials")
	}
	hostname := u.Hostname()
	if hostname == "" {
		return "", fmt.Errorf("URL must include a hostname")
	}
	normHost, err := normalizeDomain(hostname)
	if err != nil {
		return "", fmt.Errorf("invalid hostname %q: %w", hostname, err)
	}
	if net.ParseIP(normHost) != nil {
		return "", fmt.Errorf("raw IP address %q is not allowed", hostname)
	}
	if isDisallowedLocalHost(normHost) {
		return "", fmt.Errorf("local/internal hostname %q is not allowed", hostname)
	}
	if !isValidDNSName(normHost) {
		return "", fmt.Errorf("invalid DNS hostname %q", hostname)
	}
	return normHost, nil
}

func normalizeCandidateHost(host string) (string, error) {
	h := strings.TrimSpace(host)
	if h == "" {
		return "", fmt.Errorf("empty host")
	}
	if strings.Contains(h, ":") && net.ParseIP(strings.Trim(h, "[]")) == nil {
		splitHost, _, err := net.SplitHostPort(h)
		if err == nil {
			h = splitHost
		}
	}
	return normalizeDomain(h)
}

func normalizeDomain(host string) (string, error) {
	h := strings.TrimSpace(host)
	h = strings.TrimSuffix(h, ".")
	if h == "" {
		return "", fmt.Errorf("empty hostname")
	}
	if net.ParseIP(strings.Trim(h, "[]")) != nil {
		return strings.Trim(h, "[]"), nil
	}
	ascii, err := idna.Lookup.ToASCII(strings.ToLower(h))
	if err != nil {
		return "", err
	}
	return strings.ToLower(ascii), nil
}

func isDisallowedLocalHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".arpa") {
		return true
	}
	// Single-label hosts have no dot and are not public DNS names.
	return !strings.Contains(host, ".")
}

func isValidDNSName(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !dnsLabelRegex.MatchString(label) {
			return false
		}
	}
	return true
}

func isPublicOrSharedSuffix(base string) bool {
	if _, ok := sharedHostingSuffixes[base]; ok {
		return true
	}
	if suffix, _ := publicsuffix.PublicSuffix(base); suffix == base {
		return true
	}
	if _, err := publicsuffix.EffectiveTLDPlusOne(base); err != nil {
		return true
	}
	return false
}
