package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	linkedInCachePattern = regexp.MustCompile(`linkedin\.com/(in|company)/([^/]+)`)
	multiSpacePattern    = regexp.MustCompile(`\s+`)
)

// estimateCacheKeyGenerator mirrors services/workflow/utils.CacheKeyGenerator so
// run-estimate produces identical inputHash values to runtime enrichment cache lookups.
type estimateCacheKeyGenerator struct{}

func (g estimateCacheKeyGenerator) GenerateInputHash(inputParams map[string]interface{}) string {
	normalized := g.NormalizeInputParams(inputParams)
	canonicalJSON, err := json.Marshal(normalized)
	if err != nil {
		keys := sortedMapKeys(normalized)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%q=%#v", k, normalized[k]))
		}
		canonicalJSON = []byte(strings.Join(parts, "&"))
	}
	sum := sha256.Sum256(canonicalJSON)
	return hex.EncodeToString(sum[:])
}

func (g estimateCacheKeyGenerator) NormalizeInputParams(inputParams map[string]interface{}) map[string]interface{} {
	normalized := make(map[string]interface{}, len(inputParams))
	for _, key := range sortedMapKeys(inputParams) {
		normalized[g.normalizeKey(key)] = g.normalizeAny(key, inputParams[key])
	}
	return normalized
}

func (g estimateCacheKeyGenerator) normalizeAny(key string, value interface{}) interface{} {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return g.normalizeValue(key, v)
	case []byte:
		return g.normalizeValue(key, string(v))
	case []interface{}:
		out := make([]interface{}, 0, len(v))
		for _, item := range v {
			out = append(out, g.normalizeAny(key, item))
		}
		return out
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			out = append(out, g.normalizeValue(key, item))
		}
		return out
	case map[string]interface{}:
		return g.NormalizeInputParams(v)
	default:
		return value
	}
}

func (g estimateCacheKeyGenerator) normalizeKey(key string) string {
	key = strings.ToLower(key)
	key = strings.ReplaceAll(key, "-", "_")
	key = strings.ReplaceAll(key, " ", "_")
	return key
}

func (g estimateCacheKeyGenerator) normalizeValue(key, value string) string {
	if value == "" {
		return ""
	}
	switch g.getParameterType(key) {
	case "email":
		return strings.ToLower(strings.TrimSpace(value))
	case "domain":
		return g.normalizeDomain(value)
	case "url":
		return g.normalizeURL(value)
	case "name":
		return multiSpacePattern.ReplaceAllString(strings.TrimSpace(value), " ")
	case "phone":
		return g.normalizePhone(value)
	default:
		return strings.TrimSpace(value)
	}
}

func (g estimateCacheKeyGenerator) getParameterType(key string) string {
	keyLower := strings.ToLower(key)
	switch {
	case strings.Contains(keyLower, "email"):
		return "email"
	case strings.Contains(keyLower, "domain"):
		return "domain"
	case strings.Contains(keyLower, "url") || strings.Contains(keyLower, "link"):
		return "url"
	case strings.Contains(keyLower, "name"):
		return "name"
	case strings.Contains(keyLower, "phone") || strings.Contains(keyLower, "mobile") || strings.Contains(keyLower, "tel"):
		return "phone"
	default:
		return "text"
	}
}

func (g estimateCacheKeyGenerator) normalizeDomain(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if strings.HasPrefix(domain, "http://") || strings.HasPrefix(domain, "https://") {
		if u, err := url.Parse(domain); err == nil {
			domain = u.Host
		}
	}
	domain = strings.TrimPrefix(domain, "www.")
	if idx := strings.Index(domain, ":"); idx >= 0 {
		domain = domain[:idx]
	}
	if idx := strings.Index(domain, "/"); idx >= 0 {
		domain = domain[:idx]
	}
	return domain
}

func (g estimateCacheKeyGenerator) normalizeURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return strings.ToLower(rawURL)
	}
	u.Host = strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	normalizedURL := u.String()
	if h := u.Hostname(); h == "linkedin.com" || strings.HasSuffix(h, ".linkedin.com") {
		normalizedURL = g.normalizeLinkedInURL(normalizedURL)
	}
	return normalizedURL
}

func (g estimateCacheKeyGenerator) normalizeLinkedInURL(linkedinURL string) string {
	linkedinURL = strings.TrimSuffix(linkedinURL, "/")
	if idx := strings.Index(linkedinURL, "?"); idx >= 0 {
		linkedinURL = linkedinURL[:idx]
	}
	if matches := linkedInCachePattern.FindStringSubmatch(linkedinURL); len(matches) >= 3 {
		return fmt.Sprintf("https://linkedin.com/%s/%s", matches[1], strings.ToLower(matches[2]))
	}
	return linkedinURL
}

func (g estimateCacheKeyGenerator) normalizePhone(phone string) string {
	phone = strings.TrimSpace(phone)
	hasPlus := strings.HasPrefix(phone, "+")
	var digits strings.Builder
	for _, r := range phone {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		}
	}
	if hasPlus {
		return "+" + digits.String()
	}
	return digits.String()
}

func sortedMapKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func containsSensitiveEstimateCacheKeys(params map[string]interface{}) bool {
	sensitive := []string{"api_key", "apikey", "token", "secret", "password", "cookie", "auth", "credential", "bearer", "session"}
	for k := range params {
		kl := strings.ToLower(k)
		for _, s := range sensitive {
			if strings.Contains(kl, s) {
				return true
			}
		}
	}
	return false
}
