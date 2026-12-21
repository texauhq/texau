package validation

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLooksLikeDomain(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		// Valid domains
		{"Valid domain", "example.com", true},
		{"Valid subdomain", "www.example.com", true},
		{"Valid with path", "example.com/path", true},
		{"Valid with query", "example.com?query=value", true},
		{"Valid with fragment", "example.com#fragment", true},
		{"Short domain", "a.co", true},
		{"Domain with port", "example.com:8080", true},
		{"Multiple subdomains", "api.v2.example.com", true},
		{"Domain with hyphen", "my-site.com", true},
		{"Domain with numbers", "test123.com", true},

		// Invalid domains
		{"No dot", "example", false},
		{"Just dot", ".", false},
		{"Too short", "a.c", false},
		{"Empty string", "", false},
		{"Only spaces", "   ", false},
		{"Invalid characters", "exam ple.com", false},
		{"With @", "user@example.com", false},
		{"With special chars", "exam!ple.com", false},
		{"Starting with dot", ".example.com", true}, // Domain part extraction allows this
		{"Ending with dot", "example.com.", true},   // This is actually valid in DNS
		{"Just numbers", "123", false},
		{"Unicode domain", "例え.com", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := looksLikeDomain(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsValidIPAddress(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		// Valid IPv4
		{"Valid IPv4 - standard", "192.168.1.1", true},
		{"Valid IPv4 - localhost", "127.0.0.1", true},
		{"Valid IPv4 - max values", "255.255.255.255", true},
		{"Valid IPv4 - zeros", "0.0.0.0", true},
		{"Valid IPv4 - Google DNS", "8.8.8.8", true},

		// Invalid IPv4
		{"Invalid IPv4 - out of range", "256.1.1.1", false},
		{"Invalid IPv4 - too few octets", "192.168.1", false},
		{"Invalid IPv4 - too many octets", "192.168.1.1.1", false},
		{"Invalid IPv4 - letters", "192.168.a.1", false},
		{"Invalid IPv4 - negative", "192.168.-1.1", false},

		// Valid IPv6
		{"Valid IPv6 - full", "2001:0db8:85a3:0000:0000:8a2e:0370:7334", true},
		{"Valid IPv6 - compressed", "2001:db8:85a3::8a2e:370:7334", true},
		{"Valid IPv6 - loopback", "::1", true},
		{"Valid IPv6 - all zeros", "::", true},
		{"Valid IPv6 - fe80", "fe80::1%eth0", true},

		// Invalid IPv6
		{"Invalid IPv6 - too many groups", "2001:0db8:85a3:0000:0000:8a2e:0370:7334:1234", false},
		{"Invalid IPv6 - invalid chars", "2001:0db8:85a3:0000:0000:8a2e:0370:xyz1", false},
		{"Invalid IPv6 - triple colon", "2001:::1", false},

		// Invalid general
		{"Not an IP", "example.com", false},
		{"Empty string", "", false},
		{"Just numbers", "123456", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidIPAddress(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsValidDomainName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		// Valid domains
		{"Standard domain", "example.com", true},
		{"Subdomain", "www.example.com", true},
		{"Multiple subdomains", "api.v2.example.com", true},
		{"Two letter TLD", "example.co", true},
		{"Three letter TLD", "example.com", true},
		{"Longer TLD", "example.museum", true},
		{"Short domain", "a.com", true},
		{"Domain with numbers", "test123.com", true},
		{"Domain with hyphens", "my-awesome-site.com", true},
		{"Single char subdomain", "a.example.com", true},

		// Invalid domains
		{"No TLD", "example", false},
		{"Just TLD", "com", false},
		{"Starting with hyphen", "-example.com", false},
		{"Ending with hyphen", "example-.com", false},
		{"Label starting with hyphen", "www.-example.com", false},
		{"Label ending with hyphen", "www.example-.com", false},
		{"Empty string", "", false},
		{"Just dot", ".", false},
		{"Double dots", "example..com", false},
		{"Starting with dot", ".example.com", false},
		{"Only numbers", "123", false},
		{"Numeric TLD", "example.123", false},
		{"Single letter TLD", "example.c", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidDomainName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsValidDomainName_EdgeCases(t *testing.T) {
	t.Run("Very long domain", func(t *testing.T) {
		// Domain with 63 character label (max allowed)
		longLabel := "abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxy"
		domain := longLabel + ".com"
		result := isValidDomainName(domain)
		assert.True(t, result)
	})

	t.Run("Many subdomains", func(t *testing.T) {
		domain := "a.b.c.d.e.f.g.h.i.j.k.example.com"
		result := isValidDomainName(domain)
		assert.True(t, result)
	})

	t.Run("Domain with all allowed characters", func(t *testing.T) {
		domain := "test-123-abc.example.com"
		result := isValidDomainName(domain)
		assert.True(t, result)
	})
}

func TestLooksLikeDomain_ComplexPaths(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"With path and query", "example.com/path?query=1", true},
		{"With complex path", "example.com/path/to/resource", true},
		{"With fragment", "example.com#section", true},
		{"With all components", "example.com/path?q=1#frag", true},
		{"Path with slashes", "example.com////path", true},
		{"Query only", "example.com?query", true},
		{"Fragment only", "example.com#fragment", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := looksLikeDomain(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsValidIPAddress_BoundaryValues(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		// IPv4 boundary tests
		{"IPv4 - all zeros", "0.0.0.0", true},
		{"IPv4 - all max", "255.255.255.255", true},
		{"IPv4 - one octet max", "255.0.0.0", true},
		{"IPv4 - just over max", "256.0.0.0", false},
		{"IPv4 - one octet over", "192.256.1.1", false},
		{"IPv4 - large number", "999.999.999.999", false},

		// IPv6 boundary tests
		{"IPv6 - all F", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", true},
		{"IPv6 - all zeros compressed", "::", true},
		{"IPv6 - loopback", "::1", true},
		{"IPv6 - mixed notation", "::ffff:192.0.2.1", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidIPAddress(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestLooksLikeDomain_SecurityCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"With spaces", "example .com", false},
		{"With tab", "example\t.com", false},
		{"With newline", "example\n.com", false},
		{"With null byte", "example\x00.com", false},
		{"SQL injection attempt", "example.com'; DROP TABLE", false},
		{"XSS attempt", "example.com<script>", false},
		{"Path traversal", "example.com/../etc", true}, // Domain part is valid
		{"With @ symbol", "user@example.com", false},
		{"With exclamation", "exam!ple.com", false},
		{"With parentheses", "exam(p)le.com", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := looksLikeDomain(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsValidDomainName_InternationalDomains(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		// These should all be false as we're testing ASCII validation
		{"Chinese domain", "例え.com", false},
		{"Arabic domain", "مثال.com", false},
		{"Russian domain", "пример.com", false},
		{"Emoji domain", "😀.com", false},
		{"Mixed ASCII and Unicode", "test例え.com", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidDomainName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsValidIPAddress_MalformedIPv6(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"Too many colons", "2001::db8::1", false},
		{"Trailing colon", "2001:db8::", true}, // This is valid (all zeros)
		{"Leading colon missing", ":2001:db8::1", false},
		{"Hex value too long", "20001:db8::1", false},
		{"Invalid hex", "200g:db8::1", false},
		{"Mixed case valid", "2001:Db8::1", true},
		{"All uppercase", "2001:DB8::1", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidIPAddress(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
