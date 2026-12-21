package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestNormalizeURLLinkedInExactHost(t *testing.T) {
	g := NewCacheKeyGenerator()
	real := g.normalizeURL("https://www.linkedin.com/in/Amanda-White/?trk=x")
	if real != "https://linkedin.com/in/amanda-white" {
		t.Fatalf("real profile: got %q", real)
	}
	if got := g.normalizeURL("https://uk.linkedin.com/in/Amanda-White"); got != real {
		t.Errorf("subdomain: got %q", got)
	}
	for _, u := range []string{"https://linkedin.com.evil.example/in/amanda-white", "https://notlinkedin.com/in/amanda-white"} {
		if got := g.normalizeURL(u); got == real {
			t.Errorf("%s must not share the real profile's key", u)
		}
	}
}

func TestNormalizeNonLinkedInProfilePaths(t *testing.T) {
	g := NewCacheKeyGenerator()
	for _, input := range []string{
		"https://example.com/in/Sample-Person/?trk=origin#fragment",
		"https://example.com/in/%53ample-Person#fragment",
		"example.com/foo/in/sample-person",
		"https://example.com/in/sample-person/details",
		"https://example.com/in/%2e%2e",
		"https://example@example.com/in/sample-person",
	} {
		want := "https://" + strings.TrimPrefix(input, "https://")
		if got := g.normalizeURL(input); got != want {
			t.Errorf("non-LinkedIn profile for %q = %q, want %q", input, got, want)
		}
	}
}

func TestNormalizeDomainPreservesNonDomainInputs(t *testing.T) {
	g := NewCacheKeyGenerator()
	if got := g.normalizeDomain(" HTTPS://WWW.EVIL.COM "); got != "evil.com" {
		t.Fatalf("plain host = %q", got)
	}
	for _, input := range []string{
		"evil.com:8080", "https://evil.com/path", "evil.com?query",
		"https://evil.com#fragment", "https://example@evil.com",
	} {
		if got := g.normalizeDomain(input); got != input {
			t.Errorf("non-domain input %q = %q", input, got)
		}
	}
}

func TestNormalizePhoneParameterBoundaries(t *testing.T) {
	g := NewCacheKeyGenerator()
	for _, key := range []string{"hotel", "telemetry", "intel"} {
		if got := g.normalizeValue(key, "Suite 123"); got != "Suite 123" {
			t.Errorf("%s = %q", key, got)
		}
	}
	for _, key := range []string{"tel", "contact_tel", "telephone", "phone", "mobile"} {
		if got := g.normalizeValue(key, "+1 234"); got != "+1234" {
			t.Errorf("%s = %q", key, got)
		}
	}
}

func TestGenerateEnrichmentCacheKey_UsesVersionedHash(t *testing.T) {
	g := NewCacheKeyGenerator()
	_, _, hash, _ := g.GenerateCacheKey("test", "lookup", map[string]any{"domain": "example.com"})
	legacy := sha256.Sum256([]byte(`{"domain":"example.com"}`))
	if hash == hex.EncodeToString(legacy[:]) {
		t.Fatal("the hardened key can still read entries created under the old normalization")
	}
}
