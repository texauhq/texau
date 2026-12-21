// Package ssrf holds the shared SSRF guard used by every engine that dials a
// user-supplied URL (HTTP endpoint columns, outgoing webhooks).
package ssrf

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// blockedIPRanges contains private and reserved IP ranges that must not be accessed (SSRF prevention)
var blockedIPRanges = []net.IPNet{
	parseCIDR("10.0.0.0/8"),
	parseCIDR("172.16.0.0/12"),
	parseCIDR("192.168.0.0/16"),
	parseCIDR("127.0.0.0/8"),
	parseCIDR("169.254.0.0/16"),
	parseCIDR("0.0.0.0/8"),
	parseCIDR("100.64.0.0/10"),   // Carrier-grade NAT
	parseCIDR("192.0.0.0/24"),    // IETF protocol assignments
	parseCIDR("192.0.2.0/24"),    // TEST-NET-1
	parseCIDR("198.51.100.0/24"), // TEST-NET-2
	parseCIDR("203.0.113.0/24"),  // TEST-NET-3
	parseCIDR("fc00::/7"),        // IPv6 unique local
	parseCIDR("fe80::/10"),       // IPv6 link-local
	parseCIDR("::1/128"),         // IPv6 loopback
	parseCIDR("64:ff9b::/96"),    // NAT64, can map to internal IPv4
	parseCIDR("64:ff9b:1::/48"),  // local-use NAT64 (RFC 8215)
	parseCIDR("::/96"),           // deprecated IPv4-compatible
	parseCIDR("fec0::/10"),       // deprecated site-local
	parseCIDR("100::/64"),        // discard-only
	parseCIDR("198.18.0.0/15"),   // benchmarking
	parseCIDR("240.0.0.0/4"),     // reserved
}

// blockedHosts contains specific hostnames that must not be accessed (cloud metadata endpoints)
var blockedHosts = map[string]bool{
	"169.254.169.254":          true, // AWS/GCP metadata
	"metadata.google.internal": true, // GCP metadata
	"100.100.100.200":          true, // Alibaba Cloud metadata
	"metadata.azure.com":       true, // Azure metadata (IMDS uses IP but block hostname too)
}

func parseCIDR(cidr string) net.IPNet {
	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(fmt.Sprintf("invalid CIDR: %s", cidr))
	}
	return *ipNet
}

// ValidateURL validates a resolved URL against SSRF attack vectors.
// Must be called AFTER variable substitution (on the final URL).
func ValidateURL(resolvedURL string) error {
	parsed, err := url.Parse(resolvedURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}

	// Block non-HTTP(S) schemes
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("only http:// and https:// schemes are allowed, got: %s://", scheme)
	}

	// Block URLs with credentials
	if parsed.User != nil {
		return fmt.Errorf("URLs with embedded credentials are not allowed")
	}

	hostname := parsed.Hostname()
	if hostname == "" {
		return fmt.Errorf("URL must have a hostname")
	}

	// Check against blocked hostnames
	if blockedHosts[strings.ToLower(hostname)] {
		return fmt.Errorf("access to %s is not allowed (cloud metadata endpoint)", hostname)
	}

	// Resolve hostname to IP and check against blocked ranges
	ips, err := net.LookupIP(hostname)
	if err != nil {
		return fmt.Errorf("could not resolve hostname %s: %w", hostname, err)
	}

	for _, ip := range ips {
		if !IsIPAllowed(ip) {
			return fmt.Errorf("access to %s (%s) is not allowed (private/reserved IP range)", hostname, ip.String())
		}
	}

	return nil
}

// IsIPAllowed checks if an IP address is allowed (not in blocked ranges)
func IsIPAllowed(ip net.IP) bool {
	if ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	for _, blocked := range blockedIPRanges {
		if blocked.Contains(ip) {
			return false
		}
	}
	return true
}

// NewClient creates an HTTP client for dialing user-supplied URLs with security features:
// - Custom DialContext to prevent SSRF TOCTOU attacks by pinning resolved IP
// - CheckRedirect to validate redirect targets against SSRF rules
// A zero timeout relies on the per-request context timeout instead.
func NewClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				// Resolve hostname once and validate IP before connecting
				// This prevents TOCTOU attacks where DNS changes between validation and connection
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, fmt.Errorf("invalid address: %w", err)
				}

				// Resolve hostname to IPs
				ips, err := net.LookupIP(host)
				if err != nil {
					return nil, fmt.Errorf("failed to resolve hostname %s: %w", host, err)
				}

				if len(ips) == 0 {
					return nil, fmt.Errorf("no IPs resolved for hostname %s", host)
				}

				// Try each resolved IP and validate it against SSRF rules
				var lastErr error
				for _, ip := range ips {
					// Validate IP is not in blocked ranges
					if !IsIPAllowed(ip) {
						lastErr = fmt.Errorf("IP %s is in blocked range", ip.String())
						continue
					}

					// Attempt connection to this IP
					dialer := &net.Dialer{
						Timeout:   30 * time.Second,
						KeepAlive: 30 * time.Second,
					}
					conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
					if err != nil {
						lastErr = err
						continue
					}
					// Successfully connected
					return conn, nil
				}

				if lastErr != nil {
					return nil, lastErr
				}
				return nil, fmt.Errorf("no valid IPs found for %s", host)
			},
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Prevent redirect loops (limit to 10 redirects)
			if len(via) > 10 {
				return errors.New("too many redirects")
			}

			if err := CheckRedirectPolicy(req, via); err != nil {
				return err
			}

			// Re-validate each redirect URL against SSRF rules
			if err := ValidateURL(req.URL.String()); err != nil {
				return fmt.Errorf("redirect target blocked by security policy: %w", err)
			}

			return nil
		},
	}
}

// CheckRedirectPolicy blocks https->http downgrades and cross-origin
// 307/308 body replays, and strips every header except a small safe list when
// a redirect leaves the original host, so API keys in custom headers do not
// follow the redirect. Go itself only strips Authorization and Cookie.
func CheckRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	orig := via[0].URL
	if strings.EqualFold(orig.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return errors.New("redirect from https to http is blocked")
	}
	if strings.EqualFold(orig.Host, req.URL.Host) {
		return nil
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return errors.New("cross-host redirect blocked for non-GET request")
	}
	for k := range req.Header {
		switch http.CanonicalHeaderKey(k) {
		case "Accept", "Accept-Language", "Accept-Encoding", "User-Agent", "Content-Type":
		default:
			req.Header.Del(k)
		}
	}
	return nil
}
