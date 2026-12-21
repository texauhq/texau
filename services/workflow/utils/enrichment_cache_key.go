package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// CacheKeyGenerator generates cache keys for enrichment cache
type CacheKeyGenerator struct{}

// NewCacheKeyGenerator creates a new CacheKeyGenerator
func NewCacheKeyGenerator() *CacheKeyGenerator {
	return &CacheKeyGenerator{}
}

// GenerateCacheKey generates a cache key from provider, action type, and input parameters
// Returns: provider, actionType, inputHash, normalizedInput
func (g *CacheKeyGenerator) GenerateCacheKey(provider, actionType string, inputParams map[string]interface{}) (string, string, string, map[string]interface{}) {
	// Normalize the input parameters
	normalized := g.NormalizeInputParams(inputParams)

	// Generate hash from sorted and normalized inputs
	inputHash := g.GenerateInputHash(normalized)

	return provider, actionType, inputHash, normalized
}

// NormalizeInputParams normalizes input parameters recursively, preserving all
// JSON-compatible values (maps, slices, bytes, nil, numbers, booleans, strings).
func (g *CacheKeyGenerator) NormalizeInputParams(inputParams map[string]interface{}) map[string]interface{} {
	normalized := make(map[string]interface{}, len(inputParams))

	// Sort keys for deterministic ordering when distinct raw keys normalize to the same key
	sortedKeys := g.getSortedKeys(inputParams)

	for _, key := range sortedKeys {
		value := inputParams[key]
		normalizedKey := g.normalizeKey(key)
		normalized[normalizedKey] = g.normalizeAny(key, value)
	}

	return normalized
}

func (g *CacheKeyGenerator) normalizeAny(key string, value interface{}) interface{} {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return g.normalizeValue(key, v)
	case []byte:
		return g.normalizeValue(key, string(v))
	case []interface{}:
		normalizedArray := make([]interface{}, 0, len(v))
		for _, item := range v {
			normalizedArray = append(normalizedArray, g.normalizeAny(key, item))
		}
		return normalizedArray
	case []string:
		normalizedArray := make([]string, 0, len(v))
		for _, item := range v {
			normalizedArray = append(normalizedArray, g.normalizeValue(key, item))
		}
		return normalizedArray
	case map[string]interface{}:
		return g.NormalizeInputParams(v)
	default:
		return value
	}
}

// normalizeKey normalizes a parameter key to lowercase with underscores
func (g *CacheKeyGenerator) normalizeKey(key string) string {
	// Convert to lowercase
	key = strings.ToLower(key)

	// Replace hyphens and spaces with underscores
	key = strings.ReplaceAll(key, "-", "_")
	key = strings.ReplaceAll(key, " ", "_")

	return key
}

// normalizeValue normalizes a parameter value based on its type
func (g *CacheKeyGenerator) normalizeValue(key, value string) string {
	if value == "" {
		return ""
	}

	// Determine normalization based on parameter name
	paramType := g.getParameterType(key)

	switch paramType {
	case "email":
		return g.normalizeEmail(value)
	case "domain":
		return g.normalizeDomain(value)
	case "url", "linkedin_url", "linkedinurl", "profile_url", "profileurl":
		return g.normalizeURL(value)
	case "name", "first_name", "last_name", "full_name", "fullname":
		return g.normalizeName(value)
	case "phone":
		return g.normalizePhone(value)
	default:
		// Default: trim whitespace only
		return strings.TrimSpace(value)
	}
}

var telephoneParameterToken = regexp.MustCompile(`(?:^|[^\pL\pN])(?:tel|telephone)(?:$|[^\pL\pN])`)

// getParameterType determines the type of parameter based on the key name
func (g *CacheKeyGenerator) getParameterType(key string) string {
	keyLower := strings.ToLower(key)

	if strings.Contains(keyLower, "email") {
		return "email"
	}
	if strings.Contains(keyLower, "domain") {
		return "domain"
	}
	if strings.Contains(keyLower, "url") || strings.Contains(keyLower, "link") {
		return "url"
	}
	if strings.Contains(keyLower, "name") {
		return "name"
	}
	if strings.Contains(keyLower, "phone") || strings.Contains(keyLower, "mobile") || telephoneParameterToken.MatchString(keyLower) {
		return "phone"
	}

	return "text"
}

// normalizeEmail normalizes an email address
func (g *CacheKeyGenerator) normalizeEmail(email string) string {
	email = strings.TrimSpace(email)
	email = strings.ToLower(email)
	return email
}

// normalizeDomain normalizes a domain name
func (g *CacheKeyGenerator) normalizeDomain(domain string) string {
	raw := strings.TrimSpace(domain)
	if strings.Contains(raw, "@") {
		return raw
	}
	domain = strings.ToLower(raw)
	switch {
	case strings.HasPrefix(domain, "https://"):
		domain = strings.TrimPrefix(domain, "https://")
	case strings.HasPrefix(domain, "http://"):
		domain = strings.TrimPrefix(domain, "http://")
	}
	if strings.ContainsAny(domain, "/?#:") {
		return raw
	}
	return strings.TrimPrefix(domain, "www.")
}

// normalizeURL normalizes a URL to canonical form
func (g *CacheKeyGenerator) normalizeURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)

	// If no protocol, add https://
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}

	// Parse URL
	u, err := url.Parse(rawURL)
	if err != nil {
		// If parsing fails, return as-is (lowercased)
		return strings.ToLower(rawURL)
	}

	// Normalize host
	u.Host = strings.ToLower(u.Host)

	// Remove www. prefix
	u.Host = strings.TrimPrefix(u.Host, "www.")

	// Rebuild URL
	normalizedURL := u.String()

	// For LinkedIn, normalize to canonical form
	// Exact host match: a substring match let "linkedin.com.evil.example" share a cache key with the real profile.
	if h := u.Hostname(); h == "linkedin.com" || strings.HasSuffix(h, ".linkedin.com") {
		normalizedURL = g.normalizeLinkedInURL(normalizedURL)
	}

	return normalizedURL
}

// normalizeLinkedInURL normalizes a LinkedIn URL to canonical form
func (g *CacheKeyGenerator) normalizeLinkedInURL(linkedinURL string) string {
	u, err := url.Parse(linkedinURL)
	if err != nil || u.User != nil || u.Port() != "" {
		return linkedinURL
	}

	// url.Parse decodes Path once. Cleaning must not remove or add path segments.
	cleanPath := path.Clean(u.Path)
	if cleanPath != strings.TrimSuffix(u.Path, "/") {
		return linkedinURL
	}
	kind, slug, ok := strings.Cut(strings.TrimPrefix(cleanPath, "/"), "/")
	if !ok || (kind != "in" && kind != "company") || slug == "" || strings.Contains(slug, "/") {
		return linkedinURL
	}

	// Rebuild the canonical link without the query or fragment.
	canonical := url.URL{Scheme: "https", Host: "linkedin.com", Path: "/" + kind + "/" + strings.ToLower(slug)}
	return canonical.String()
}

// normalizeName normalizes a person's name
func (g *CacheKeyGenerator) normalizeName(name string) string {
	name = strings.TrimSpace(name)

	// Collapse multiple spaces to single space
	spacePattern := regexp.MustCompile(`\s+`)
	name = spacePattern.ReplaceAllString(name, " ")

	// Preserve case for names (don't lowercase)
	// But trim whitespace

	return name
}

// normalizePhone normalizes a phone number
func (g *CacheKeyGenerator) normalizePhone(phone string) string {
	phone = strings.TrimSpace(phone)

	// Preserve leading + if present
	hasPlus := strings.HasPrefix(phone, "+")

	// Remove all non-digit characters
	var digits strings.Builder
	for _, r := range phone {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		}
	}

	result := digits.String()
	if hasPlus {
		result = "+" + result
	}

	return result
}

// GenerateInputHash generates a SHA-256 hash from canonical JSON serialization of
// normalized input parameters. Go's encoding/json deterministically sorts map keys.
func (g *CacheKeyGenerator) GenerateInputHash(normalizedParams map[string]interface{}) string {
	if normalizedParams == nil {
		normalizedParams = map[string]interface{}{}
	}

	canonicalJSON, err := json.Marshal(normalizedParams)
	if err != nil {
		sortedKeys := g.getSortedKeys(normalizedParams)
		var hashParts []string
		for _, key := range sortedKeys {
			hashParts = append(hashParts, fmt.Sprintf("%q=%#v", key, normalizedParams[key]))
		}
		canonicalJSON = []byte(strings.Join(hashParts, "&"))
	}

	// Invalidate entries derived with the previous normalization in both cache tiers.
	sum := sha256.Sum256(append([]byte("enrichment:v2\x00"), canonicalJSON...))
	return hex.EncodeToString(sum[:])
}

// getSortedKeys returns sorted keys from a map for deterministic ordering
func (g *CacheKeyGenerator) getSortedKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Simple bubble sort for small slices
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[i] > keys[j] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

// GenerateRedisKey generates a Redis cache key from provider, action type, and input hash
func (g *CacheKeyGenerator) GenerateRedisKey(provider, actionType, inputHash string) string {
	return fmt.Sprintf("enrichment:%s:%s:%s", provider, actionType, inputHash)
}
