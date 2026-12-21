package services

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nyaruka/phonenumbers"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// ==================== PACKAGE-LEVEL CONSTANTS ====================

// Whitespace characters to normalize (Issue #2 - performance optimization)
var whitespaceChars = []rune{
	'\t',     // Horizontal tab (U+0009)
	'\n',     // Line feed (U+000A)
	'\r',     // Carriage return (U+000D)
	'\f',     // Form feed (U+000C)
	'\v',     // Vertical tab (U+000B)
	'\u00A0', // Non-breaking space (U+00A0)
	'\u1680', // Ogham space mark (U+1680)
	'\u2000', // En quad (U+2000)
	'\u2001', // Em quad (U+2001)
	'\u2002', // En space (U+2002)
	'\u2003', // Em space (U+2003)
	'\u2004', // Three-per-em space (U+2004)
	'\u2005', // Four-per-em space (U+2005)
	'\u2006', // Six-per-em space (U+2006)
	'\u2007', // Figure space (U+2007)
	'\u2008', // Punctuation space (U+2008)
	'\u2009', // Thin space (U+2009)
	'\u200A', // Hair space (U+200A)
	'\u200B', // Zero-width space (U+200B)
	'\u202F', // Narrow no-break space (U+202F)
	'\u205F', // Medium mathematical space (U+205F)
	'\u3000', // Ideographic space (U+3000)
	'\uFEFF', // Zero-width no-break space / BOM (U+FEFF)
}

// Regular expression for collapsing multiple spaces (Issue #10 - performance optimization)
var multipleSpacesRegex = regexp.MustCompile(` {2,}`)

// Month names for English locale (Issue #7 - performance optimization)
var monthNamesEnglish = map[time.Month]string{
	time.January:   "January",
	time.February:  "February",
	time.March:     "March",
	time.April:     "April",
	time.May:       "May",
	time.June:      "June",
	time.July:      "July",
	time.August:    "August",
	time.September: "September",
	time.October:   "October",
	time.November:  "November",
	time.December:  "December",
}

// Unix timestamp boundaries for date parsing (Issue #5 - document magic numbers)
const (
	// maxUnixTimestampSeconds represents Jan 1, 2100 00:00:00 UTC in Unix seconds
	// Used as upper bound for reasonable Unix timestamp values
	maxUnixTimestampSeconds = 4102444800

	// maxUnixTimestampMilliseconds represents Jan 1, 2100 00:00:00 UTC in Unix milliseconds
	maxUnixTimestampMilliseconds = 4102444800000

	// minUnixTimestampMilliseconds represents Sep 9, 2001 01:46:40 UTC (13-digit threshold)
	// Used to distinguish millisecond timestamps from second timestamps
	minUnixTimestampMilliseconds = 1000000000000
)

// CleanDomain cleans a URL and validates the domain
func (s *service) CleanDomain(ctx context.Context, req *requests.CleanDomainRequest) (*responses.CleanDomainResponse, error) {
	// Pre-validate the URL structure
	if !s.isValidURLStructure(req.MessyURL) {
		return &responses.CleanDomainResponse{
			ValidatedDomain: false,
		}, nil
	}

	cleanURL := s.cleanURL(req.MessyURL)
	cleanDomain := s.extractRootDomain(req.MessyURL)
	validatedDomain := false

	if cleanURL != nil && cleanDomain != nil {
		validatedDomain = s.validateDomain(*cleanDomain)
	}

	response := &responses.CleanDomainResponse{
		ValidatedDomain: validatedDomain,
	}

	// Only return clean URL and domain if validation passes
	if validatedDomain {
		response.CleanURL = cleanURL
		response.CleanDomain = cleanDomain
	}

	return response, nil
}

// isValidURLStructure performs pre-validation on URL structure before parsing
func (s *service) isValidURLStructure(urlStr string) bool {
	if urlStr == "" {
		return false
	}

	urlStr = strings.TrimSpace(urlStr)
	urlStr = strings.ReplaceAll(urlStr, " ", "")

	// Minimum length check
	if len(urlStr) < 4 {
		return false
	}

	// Block dangerous schemes
	lowerURL := strings.ToLower(urlStr)
	dangerousSchemes := []string{
		"javascript:", "data:", "vbscript:", "file:", "ftp://",
		"mailto:", "about:", "blob:", "tel:", "ssh://", "git://",
	}
	for _, scheme := range dangerousSchemes {
		if strings.HasPrefix(lowerURL, scheme) {
			return false
		}
	}

	// Check for invalid characters that shouldn't appear in URLs
	invalidChars := []string{"<", ">", "{", "}", "|", "\\", "^", "`", "[", "]"}
	for _, char := range invalidChars {
		if strings.Contains(urlStr, char) {
			return false
		}
	}

	// Check for non-ASCII characters (emojis, unicode, etc.) in the domain part
	// First, add protocol if missing to parse properly
	urlToParse := urlStr
	if !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") {
		// Only allow URLs that start with valid schemes or can have https:// added
		// Check if it looks like a domain (contains a dot and valid domain chars)
		if !s.looksLikeDomain(urlStr) {
			return false
		}
		urlToParse = "https://" + urlStr
	}

	// Validate scheme is only http or https
	if strings.HasPrefix(lowerURL, "http://") || strings.HasPrefix(lowerURL, "https://") {
		// OK
	} else if !strings.Contains(urlStr, "://") {
		// No scheme, we'll add https://
	} else {
		// Has some other scheme
		return false
	}

	// Parse URL
	parsedURL, err := url.Parse(urlToParse)
	if err != nil {
		return false
	}

	hostname := parsedURL.Hostname()
	if hostname == "" {
		return false
	}

	// Check for non-ASCII characters in hostname (including emojis)
	for _, r := range hostname {
		if r > 127 {
			return false
		}
	}

	// Check for invalid hostname patterns
	// Double dots
	if strings.Contains(hostname, "..") {
		return false
	}

	// Leading or trailing dots
	if strings.HasPrefix(hostname, ".") || strings.HasSuffix(hostname, ".") {
		return false
	}

	// Leading or trailing hyphens in domain labels
	labels := strings.Split(hostname, ".")
	for _, label := range labels {
		if label == "" {
			return false
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
	}

	// Validate port if present
	if parsedURL.Port() != "" {
		port, err := strconv.Atoi(parsedURL.Port())
		if err != nil {
			return false
		}
		// Port must be between 1 and 65535
		if port < 1 || port > 65535 {
			return false
		}
	}

	// Check for URL with only TLD (like "https://com" or "https://co.uk")
	// These are not valid target domains
	if s.isOnlyTLD(hostname) {
		return false
	}

	// Check for invalid characters after the hostname that could indicate malformed URL
	// Multiple question marks, ampersands, etc.
	if parsedURL.RawQuery != "" {
		// Check for obviously malformed query strings
		if strings.Contains(parsedURL.RawQuery, "??") ||
			strings.HasPrefix(parsedURL.RawQuery, "&") ||
			strings.HasPrefix(parsedURL.RawQuery, "=") {
			return false
		}
	}

	// Check for userinfo in URL (potential security issue like https://google.com@evil.com)
	if parsedURL.User != nil && parsedURL.User.String() != "" {
		return false
	}

	return true
}

// looksLikeDomain checks if a string looks like it could be a domain
func (s *service) looksLikeDomain(str string) bool {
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

// isOnlyTLD checks if a hostname consists only of a TLD (no actual domain name)
func (s *service) isOnlyTLD(hostname string) bool {
	// Common TLDs and ccTLDs that shouldn't be standalone
	commonTLDs := map[string]bool{
		"com": true, "org": true, "net": true, "edu": true, "gov": true,
		"co.uk": true, "co.jp": true, "co.in": true, "co.nz": true,
		"com.au": true, "com.br": true, "com.cn": true,
	}

	hostname = strings.ToLower(hostname)

	// Check if it's just a TLD
	if commonTLDs[hostname] {
		return true
	}

	// Check for two-letter ccTLDs
	if len(hostname) == 2 {
		return true
	}

	return false
}

// cleanURL cleans a URL by normalizing it
func (s *service) cleanURL(urlStr string) *string {
	if urlStr == "" {
		return nil
	}

	urlStr = strings.TrimSpace(urlStr)
	urlStr = strings.ReplaceAll(urlStr, " ", "")

	lowerURL := strings.ToLower(urlStr)

	// Add protocol if missing - always normalize to https for URLs without scheme
	if !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") {
		urlStr = "https://" + urlStr
	}

	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return nil
	}

	hostname := parsedURL.Hostname()
	if hostname == "" {
		return nil
	}

	// Normalize hostname to lowercase
	hostname = strings.ToLower(hostname)

	// Build clean URL with normalized hostname and preserve path if meaningful
	path := parsedURL.Path
	// Clean up multiple slashes but keep single slashes
	path = strings.ReplaceAll(path, "//", "/")

	// Preserve original scheme when present; default to https only if missing
	scheme := parsedURL.Scheme
	if scheme == "" {
		scheme = "https"
	}

	// Build the clean URL
	cleanedURL := fmt.Sprintf("%s://%s", scheme, hostname)

	// Add path if it's not empty or just "/"
	if path != "" && path != "/" {
		cleanedURL += path
	}

	return &cleanedURL
}

// extractRootDomain extracts the root domain from a URL (handles subdomains and ccTLDs)
func (s *service) extractRootDomain(urlStr string) *string {
	if urlStr == "" {
		return nil
	}

	urlStr = strings.TrimSpace(urlStr)
	urlStr = strings.ReplaceAll(urlStr, " ", "")

	// Add protocol if missing
	lowerURL := strings.ToLower(urlStr)
	if !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") {
		urlStr = "https://" + urlStr
	}

	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return nil
	}

	hostname := parsedURL.Hostname()
	if hostname == "" {
		return nil
	}

	// Normalize to lowercase
	hostname = strings.ToLower(hostname)

	// Remove www. prefix
	hostname = strings.TrimPrefix(hostname, "www.")

	// Extract root domain handling multi-part TLDs like co.uk, com.au, etc.
	rootDomain := s.getRootDomain(hostname)

	return &rootDomain
}

// getRootDomain extracts the root domain from a hostname
// Handles multi-part TLDs like co.uk, com.au, co.jp, etc.
func (s *service) getRootDomain(hostname string) string {
	// List of known multi-part TLDs (second-level domains that act as TLDs)
	multiPartTLDs := map[string]bool{
		"co.uk": true, "org.uk": true, "me.uk": true, "ac.uk": true, "gov.uk": true,
		"co.jp": true, "ne.jp": true, "or.jp": true, "ac.jp": true, "go.jp": true,
		"co.nz": true, "org.nz": true, "net.nz": true, "govt.nz": true,
		"com.au": true, "net.au": true, "org.au": true, "edu.au": true, "gov.au": true,
		"co.in": true, "net.in": true, "org.in": true, "gen.in": true, "firm.in": true, "ind.in": true,
		"com.br": true, "net.br": true, "org.br": true, "gov.br": true,
		"com.cn": true, "net.cn": true, "org.cn": true, "gov.cn": true, "edu.cn": true,
		"co.za": true, "org.za": true, "net.za": true, "gov.za": true,
		"co.kr": true, "or.kr": true, "ne.kr": true, "go.kr": true,
		"com.sg": true, "net.sg": true, "org.sg": true, "gov.sg": true, "edu.sg": true,
		"com.hk": true, "net.hk": true, "org.hk": true, "gov.hk": true, "edu.hk": true,
		"com.tw": true, "net.tw": true, "org.tw": true, "gov.tw": true, "edu.tw": true,
		"co.il": true, "org.il": true, "net.il": true, "ac.il": true, "gov.il": true,
		"com.mx": true, "net.mx": true, "org.mx": true, "gob.mx": true, "edu.mx": true,
		"com.ar": true, "net.ar": true, "org.ar": true, "gov.ar": true, "edu.ar": true,
		"co.id": true, "or.id": true, "web.id": true, "ac.id": true, "go.id": true,
		"co.th": true, "or.th": true, "ac.th": true, "go.th": true, "in.th": true,
		"com.my": true, "net.my": true, "org.my": true, "gov.my": true, "edu.my": true,
		"com.ph": true, "net.ph": true, "org.ph": true, "gov.ph": true, "edu.ph": true,
		"com.vn": true, "net.vn": true, "org.vn": true, "gov.vn": true, "edu.vn": true,
		"co.ke": true, "or.ke": true, "ne.ke": true, "ac.ke": true, "go.ke": true,
		"co.tz": true, "or.tz": true, "ne.tz": true, "ac.tz": true, "go.tz": true,
		"com.ng": true, "net.ng": true, "org.ng": true, "gov.ng": true, "edu.ng": true,
		"com.eg": true, "net.eg": true, "org.eg": true, "gov.eg": true, "edu.eg": true,
		"co.ae": true, "net.ae": true, "org.ae": true, "gov.ae": true, "ac.ae": true,
		"com.sa": true, "net.sa": true, "org.sa": true, "gov.sa": true, "edu.sa": true,
		"co.ve": true, "com.ve": true, "net.ve": true, "org.ve": true, "gov.ve": true,
		"com.co": true, "net.co": true, "org.co": true, "gov.co": true, "edu.co": true,
		"com.pe": true, "net.pe": true, "org.pe": true, "gob.pe": true, "edu.pe": true,
		"com.ec": true, "net.ec": true, "org.ec": true, "gob.ec": true, "edu.ec": true,
	}

	parts := strings.Split(hostname, ".")
	if len(parts) < 2 {
		return hostname
	}

	// Check if last two parts form a multi-part TLD
	if len(parts) >= 2 {
		lastTwo := parts[len(parts)-2] + "." + parts[len(parts)-1]
		if multiPartTLDs[lastTwo] {
			// Return domain + multi-part TLD when there is a label before the multi-part TLD.
			// If there is no label before the TLD (e.g., "co.uk"), return empty string to
			// indicate that there is no valid root domain.
			if len(parts) >= 3 {
				return parts[len(parts)-3] + "." + lastTwo
			}
			return ""
		}
	}

	// Standard TLD - return last two parts
	return parts[len(parts)-2] + "." + parts[len(parts)-1]
}

// validateDomain validates a domain by performing DNS lookup
func (s *service) validateDomain(domain string) bool {
	if domain == "" {
		return false
	}

	// Try A records (IPv4)
	_, err := net.LookupIP(domain)
	if err == nil {
		return true
	}

	// Try MX records
	_, err = net.LookupMX(domain)
	if err == nil {
		return true
	}

	// Try TXT records
	_, err = net.LookupTXT(domain)
	return err == nil
}

// PredictGender predicts gender based on first name using genderize.io API
func (s *service) PredictGender(ctx context.Context, req *requests.PredictGenderRequest) (*responses.PredictGenderResponse, error) {
	name := strings.TrimSpace(req.Name)

	// Default response
	response := &responses.PredictGenderResponse{
		Name:        name,
		Gender:      "unknown",
		Probability: nil,
		Count:       nil,
	}

	if name == "" {
		return response, nil
	}

	// Call genderize.io API
	apiURL := fmt.Sprintf("https://api.genderize.io?name=%s", url.QueryEscape(name))

	httpReq, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create request for gender prediction")
		return response, nil // Return unknown instead of error
	}

	client := &http.Client{}
	resp, err := client.Do(httpReq)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to fetch gender prediction")
		return response, nil // Return unknown instead of error
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		s.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
		}).Error("Gender prediction API returned non-200 status")
		return response, nil // Return unknown instead of error
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to read gender prediction response")
		return response, nil // Return unknown instead of error
	}

	var apiResponse struct {
		Name        string   `json:"name"`
		Gender      *string  `json:"gender"`
		Probability *float64 `json:"probability"`
		Count       *int     `json:"count"`
	}

	if err := json.Unmarshal(body, &apiResponse); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse gender prediction response")
		return response, nil // Return unknown instead of error
	}

	// Update response with API data
	if apiResponse.Gender != nil && *apiResponse.Gender != "" {
		response.Gender = *apiResponse.Gender
	}
	response.Probability = apiResponse.Probability
	response.Count = apiResponse.Count

	return response, nil
}

// EncodeURIComponents encodes a string to be safely used as a URI component
// following RFC 3986 standards, similar to JavaScript's encodeURIComponent()
func (s *service) EncodeURIComponents(ctx context.Context, req *requests.EncodeURIComponentsRequest) (*responses.EncodeURIComponentsResponse, error) {
	// Trim leading and trailing whitespace
	trimmedValue := strings.TrimSpace(req.Value)

	// Validate that the value is not empty after trimming
	if trimmedValue == "" {
		return nil, fmt.Errorf("value cannot be empty or only whitespace")
	}

	// Encode the value using url.QueryEscape
	encodedValue := url.QueryEscape(trimmedValue)

	// Replace + with %20 to match JavaScript's encodeURIComponent() behavior
	// and RFC 3986 compliance (QueryEscape uses + for spaces)
	encodedValue = strings.ReplaceAll(encodedValue, "+", "%20")

	response := &responses.EncodeURIComponentsResponse{
		OriginalValue: trimmedValue,
		EncodedValue:  encodedValue,
	}

	return response, nil
}

// CountOccurrences counts the occurrences of items in a delimited string
func (s *service) CountOccurrences(ctx context.Context, req *requests.CountOccurrencesRequest) (*responses.CountOccurrencesResponse, error) {
	// Trim leading and trailing whitespace from input
	trimmedInput := strings.TrimSpace(req.Input)

	// Validate that the input is not empty after trimming
	if trimmedInput == "" {
		return nil, fmt.Errorf("input cannot be empty or only whitespace")
	}

	// Set defaults
	separator := req.Separator
	if separator == "" {
		separator = ","
	}

	caseInsensitive := true
	if req.CaseInsensitive != nil {
		caseInsensitive = *req.CaseInsensitive
	}

	// Split the input by separator
	items := strings.Split(trimmedInput, separator)

	// Count occurrences
	occurrenceMap := make(map[string]int)
	totalCount := 0

	for _, item := range items {
		// Trim whitespace from each item
		trimmedItem := strings.TrimSpace(item)

		// Skip empty items
		if trimmedItem == "" {
			continue
		}

		// Normalize case if case_insensitive is true
		if caseInsensitive {
			trimmedItem = strings.ToLower(trimmedItem)
		}

		occurrenceMap[trimmedItem]++
		totalCount++
	}

	// Convert map to sorted slice
	type itemCount struct {
		item  string
		count int
	}

	itemCounts := make([]itemCount, 0, len(occurrenceMap))
	for item, count := range occurrenceMap {
		itemCounts = append(itemCounts, itemCount{item: item, count: count})
	}

	// Sort by count (descending), then by item name (alphabetically)
	sort.Slice(itemCounts, func(i, j int) bool {
		if itemCounts[i].count == itemCounts[j].count {
			return itemCounts[i].item < itemCounts[j].item
		}
		return itemCounts[i].count > itemCounts[j].count
	})

	// Apply limit if specified
	limit := req.Limit
	if limit > 0 && limit < len(itemCounts) {
		itemCounts = itemCounts[:limit]
	}

	// Build response
	results := make([]responses.OccurrenceItem, len(itemCounts))
	for i, ic := range itemCounts {
		results[i] = responses.OccurrenceItem{
			Item:  ic.item,
			Count: ic.count,
		}
	}

	response := &responses.CountOccurrencesResponse{
		TotalItems:  totalCount,
		UniqueItems: len(occurrenceMap),
		Results:     results,
	}

	return response, nil
}

// XML structures for sitemap parsing
type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc string `xml:"loc"`
}

type sitemapIndex struct {
	XMLName  xml.Name     `xml:"sitemapindex"`
	Sitemaps []sitemapRef `xml:"sitemap"`
}

type sitemapRef struct {
	Loc string `xml:"loc"`
}

// FindSitemapURLs finds and parses sitemap URLs from a domain
func (s *service) FindSitemapURLs(ctx context.Context, req *requests.FindSitemapURLsRequest) (*responses.FindSitemapURLsResponse, error) {
	// Normalize domain
	domain := strings.TrimSpace(req.Domain)
	if domain == "" {
		return nil, fmt.Errorf("domain cannot be empty")
	}

	// Add protocol if missing
	if !strings.HasPrefix(domain, "http://") && !strings.HasPrefix(domain, "https://") {
		domain = "https://" + domain
	}

	// Parse and validate URL
	parsedURL, err := url.Parse(domain)
	if err != nil {
		return nil, fmt.Errorf("invalid domain format")
	}

	// Reconstruct base URL
	baseURL := fmt.Sprintf("%s://%s", parsedURL.Scheme, parsedURL.Host)

	// SSRF protection: validate the domain doesn't point to private/internal networks
	if err := validateURLForSSRF(parsedURL); err != nil {
		return nil, fmt.Errorf("URL validation failed: %w", err)
	}

	// Find sitemaps
	sitemapURLs, err := s.findSitemaps(ctx, baseURL)
	if err != nil {
		return nil, err
	}

	// Parse all sitemaps and collect URLs within bounded memory/bandwidth budgets.
	urlCap := maxSitemapURLsDefault
	if req.Keywords != "" {
		urlCap = maxSitemapURLsPreFilter
	}
	allURLs, err := s.collectSitemapURLsWithBudget(ctx, sitemapURLs, baseURL, urlCap)
	if err != nil {
		return nil, err
	}

	// Deduplicate URLs
	allURLs = s.deduplicateURLs(allURLs)

	totalURLs := len(allURLs)
	filteredURLs := allURLs

	// Apply keyword filtering if specified
	if req.Keywords != "" {
		filteredURLs = s.filterURLsByKeywords(allURLs, req.Keywords, req.ExactMatch)
	}

	// Limit to 10,000 URLs
	if len(filteredURLs) > 10000 {
		filteredURLs = filteredURLs[:10000]
	}

	response := &responses.FindSitemapURLsResponse{
		Domain:       baseURL,
		SitemapURLs:  sitemapURLs,
		TotalURLs:    totalURLs,
		FilteredURLs: len(filteredURLs),
		URLs:         filteredURLs,
	}

	return response, nil
}

// findSitemaps discovers sitemap URLs from robots.txt or common locations
func (s *service) findSitemaps(ctx context.Context, baseURL string) ([]string, error) {
	// Try robots.txt first
	robotsSitemaps := s.getSitemapsFromRobotsTxt(ctx, baseURL)
	if len(robotsSitemaps) > 0 {
		return robotsSitemaps, nil
	}

	// Fallback to common locations
	commonPaths := []string{
		"/sitemap.xml",
		"/sitemap_index.xml",
		"/sitemap-index.xml",
		"/sitemap1.xml",
	}

	for _, path := range commonPaths {
		sitemapURL := baseURL + path
		if s.urlExists(ctx, sitemapURL) {
			return []string{sitemapURL}, nil
		}
	}

	return nil, fmt.Errorf("no sitemap found for domain")
}

// getSitemapsFromRobotsTxt parses robots.txt for sitemap URLs
func (s *service) getSitemapsFromRobotsTxt(ctx context.Context, baseURL string) []string {
	robotsURL := baseURL + "/robots.txt"

	client := newSSRFGuardedClient(10 * time.Second)

	req, err := http.NewRequestWithContext(ctx, "GET", robotsURL, nil)
	if err != nil {
		return nil
	}

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()

	// Limit read to 1MB
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil
	}

	var sitemaps []string
	lines := strings.Split(string(body), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(line), "sitemap:") {
			sitemapURL := strings.TrimSpace(line[8:])
			// Convert relative URLs to absolute
			if strings.HasPrefix(sitemapURL, "/") {
				sitemapURL = baseURL + sitemapURL
			}
			sitemaps = append(sitemaps, sitemapURL)
		}
	}

	return sitemaps
}

// urlExists checks if a URL returns 200 OK
func (s *service) urlExists(ctx context.Context, urlStr string) bool {
	client := newSSRFGuardedClient(10 * time.Second)

	req, err := http.NewRequestWithContext(ctx, "HEAD", urlStr, nil)
	if err != nil {
		return false
	}

	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()

	return resp.StatusCode == http.StatusOK
}

const (
	maxSitemapCount         = 15
	maxSingleSitemapBytes   = 5 * 1024 * 1024  // 5 MiB per sitemap
	maxTotalSitemapBytes    = 10 * 1024 * 1024 // 10 MiB cumulative per request
	maxSitemapURLsDefault   = 10000
	maxSitemapURLsPreFilter = 50000
)

type sitemapCrawlBudget struct {
	visited        map[string]bool
	seenURLs       map[string]struct{}
	urls           []string
	maxURLs        int
	bytesRemaining int64
	client         *http.Client
}

func (s *service) collectSitemapURLsWithBudget(ctx context.Context, sitemapURLs []string, baseURL string, maxURLs int) ([]string, error) {
	if maxURLs <= 0 {
		maxURLs = maxSitemapURLsDefault
	}
	client := s.sitemapHTTPClient
	if client == nil {
		client = newSSRFGuardedClient(30 * time.Second)
	}
	budget := &sitemapCrawlBudget{
		visited:        make(map[string]bool),
		seenURLs:       make(map[string]struct{}),
		maxURLs:        maxURLs,
		bytesRemaining: maxTotalSitemapBytes,
		client:         client,
	}
	s.crawlSitemaps(ctx, sitemapURLs, baseURL, 0, budget)
	return budget.urls, nil
}

// parseAllSitemaps recursively parses sitemaps while enforcing sitemap count, byte, and URL caps.
func (s *service) parseAllSitemaps(ctx context.Context, sitemapURLs []string, baseURL string, visited map[string]bool, depth int) ([]string, error) {
	client := s.sitemapHTTPClient
	if client == nil {
		client = newSSRFGuardedClient(30 * time.Second)
	}
	if visited == nil {
		visited = make(map[string]bool)
	}
	budget := &sitemapCrawlBudget{
		visited:        visited,
		seenURLs:       make(map[string]struct{}),
		maxURLs:        maxSitemapURLsDefault,
		bytesRemaining: maxTotalSitemapBytes,
		client:         client,
	}
	s.crawlSitemaps(ctx, sitemapURLs, baseURL, depth, budget)
	return budget.urls, nil
}

func (s *service) crawlSitemaps(ctx context.Context, sitemapURLs []string, baseURL string, depth int, budget *sitemapCrawlBudget) {
	// Prevent infinite recursion
	if depth > 5 {
		return
	}

	for _, sitemapURL := range sitemapURLs {
		if len(budget.visited) >= maxSitemapCount || budget.bytesRemaining <= 0 || len(budget.urls) >= budget.maxURLs {
			return
		}
		if budget.visited[sitemapURL] {
			continue
		}
		budget.visited[sitemapURL] = true

		// SSRF protection: sitemap locations come from fetched content and choose the next request target
		parsedSitemapURL, parseErr := url.Parse(sitemapURL)
		if parseErr != nil {
			continue
		}
		if validationErr := validateURLForSSRF(parsedSitemapURL); validationErr != nil {
			s.logger.WithError(ctx, validationErr).WithField("sitemap_url", sitemapURL).Warn("Skipping blocked sitemap URL")
			continue
		}

		maxRead := int64(maxSingleSitemapBytes)
		if budget.bytesRemaining < maxRead {
			maxRead = budget.bytesRemaining
		}
		urls, childSitemaps, bytesRead, err := s.parseSitemapWithLimit(ctx, budget.client, sitemapURL, maxRead)
		budget.bytesRemaining -= bytesRead
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse sitemap: " + sitemapURL)
			continue
		}

		for _, u := range urls {
			if len(budget.urls) >= budget.maxURLs {
				break
			}
			if _, exists := budget.seenURLs[u]; !exists {
				budget.seenURLs[u] = struct{}{}
				budget.urls = append(budget.urls, u)
			}
		}

		if len(childSitemaps) > 0 && len(budget.urls) < budget.maxURLs && budget.bytesRemaining > 0 && len(budget.visited) < maxSitemapCount {
			s.crawlSitemaps(ctx, childSitemaps, baseURL, depth+1, budget)
		}
	}
}

// parseSitemapWithLimit parses a single sitemap file up to maxBytes.
func (s *service) parseSitemapWithLimit(ctx context.Context, client *http.Client, sitemapURL string, maxBytes int64) ([]string, []string, int64, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", sitemapURL, nil)
	if err != nil {
		return nil, nil, 0, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, 0, fmt.Errorf("sitemap returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	bytesRead := int64(len(body))
	if err != nil {
		return nil, nil, bytesRead, err
	}

	// Try to parse as sitemap index first
	var sitemapIdx sitemapIndex
	if err := xml.Unmarshal(body, &sitemapIdx); err == nil && len(sitemapIdx.Sitemaps) > 0 {
		var childSitemaps []string
		for _, sitemap := range sitemapIdx.Sitemaps {
			if sitemap.Loc != "" {
				childSitemaps = append(childSitemaps, strings.TrimSpace(sitemap.Loc))
			}
		}
		return nil, childSitemaps, bytesRead, nil
	}

	// Try to parse as regular sitemap
	var urlSet sitemapURLSet
	if err := xml.Unmarshal(body, &urlSet); err != nil {
		return nil, nil, bytesRead, fmt.Errorf("failed to parse sitemap XML: %w", err)
	}

	var urls []string
	for _, urlEntry := range urlSet.URLs {
		if urlEntry.Loc != "" {
			urls = append(urls, strings.TrimSpace(urlEntry.Loc))
		}
	}

	return urls, nil, bytesRead, nil
}

// deduplicateURLs removes duplicate URLs
func (s *service) deduplicateURLs(urls []string) []string {
	seen := make(map[string]bool)
	var unique []string

	for _, url := range urls {
		if !seen[url] {
			seen[url] = true
			unique = append(unique, url)
		}
	}

	return unique
}

// filterURLsByKeywords filters URLs based on keywords
func (s *service) filterURLsByKeywords(urls []string, keywordsStr string, exactMatch bool) []string {
	keywords := strings.Split(keywordsStr, ",")
	for i, kw := range keywords {
		keywords[i] = strings.TrimSpace(strings.ToLower(kw))
	}

	var filtered []string
	for _, urlStr := range urls {
		parsedURL, err := url.Parse(urlStr)
		if err != nil {
			continue
		}

		urlPath := strings.ToLower(parsedURL.Path)

		if exactMatch {
			// Match only last segment
			lastSegment := s.getLastPathSegment(urlPath)
			for _, keyword := range keywords {
				if lastSegment == keyword {
					filtered = append(filtered, urlStr)
					break
				}
			}
		} else {
			// Match anywhere in path
			for _, keyword := range keywords {
				if strings.Contains(urlPath, keyword) {
					filtered = append(filtered, urlStr)
					break
				}
			}
		}
	}

	return filtered
}

// getLastPathSegment extracts the last segment from a URL path
func (s *service) getLastPathSegment(path string) string {
	path = strings.TrimSuffix(path, "/")
	parts := strings.Split(path, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}

// NormalizeDeduplicateList normalizes and deduplicates a list of values
func (s *service) NormalizeDeduplicateList(ctx context.Context, req *requests.NormalizeDeduplicateListRequest) (*responses.NormalizeDeduplicateListResponse, error) {
	// Validate input is not empty or only whitespace
	trimmedInput := strings.TrimSpace(req.Input)
	if trimmedInput == "" {
		return nil, fmt.Errorf("input cannot be empty or only whitespace")
	}

	// Default: remove empty values = true
	removeEmpty := true
	if req.RemoveEmptyValues != nil {
		removeEmpty = *req.RemoveEmptyValues
	}

	// Parse input - try JSON array first, fallback to comma-separated
	var items []string

	// Try to parse as JSON array
	if strings.HasPrefix(trimmedInput, "[") && strings.HasSuffix(trimmedInput, "]") {
		var jsonArray []interface{}
		if err := json.Unmarshal([]byte(trimmedInput), &jsonArray); err == nil {
			// Successfully parsed as JSON array
			for _, item := range jsonArray {
				if item == nil {
					// Treat null as empty string
					items = append(items, "")
				} else if str, ok := item.(string); ok {
					items = append(items, str)
				} else {
					// Convert non-string to string (numbers, booleans, objects, arrays)
					items = append(items, fmt.Sprintf("%v", item))
				}
			}
		} else {
			// Failed to parse as JSON, treat as comma-separated
			items = strings.Split(trimmedInput, ",")
		}
	} else {
		// Not a JSON array, treat as comma-separated
		items = strings.Split(trimmedInput, ",")
	}

	originalCount := len(items)

	// Normalize: trim whitespace from all items
	normalized := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		normalized = append(normalized, trimmed)
	}

	// Remove empty values if requested
	if removeEmpty {
		filtered := make([]string, 0, len(normalized))
		for _, item := range normalized {
			if item != "" {
				filtered = append(filtered, item)
			}
		}
		normalized = filtered
	}

	// Deduplicate while preserving order (first occurrence)
	seen := make(map[string]bool)
	deduplicated := make([]string, 0, len(normalized))
	for _, item := range normalized {
		if !seen[item] {
			seen[item] = true
			deduplicated = append(deduplicated, item)
		}
	}

	// Create comma-separated string output
	dedupedString := strings.Join(deduplicated, ", ")

	return &responses.NormalizeDeduplicateListResponse{
		OriginalCount:     originalCount,
		DeduplicatedCount: len(deduplicated),
		DedupedList:       deduplicated,
		DedupedString:     dedupedString,
	}, nil
}

// IdentifyEmailType identifies the type of email and extracts domain information
func (s *service) IdentifyEmailType(ctx context.Context, req *requests.IdentifyEmailTypeRequest) (*responses.IdentifyEmailTypeResponse, error) {
	// Validate and normalize email
	email := strings.ToLower(cleanEmail(req.Email))
	if email == "" {
		return nil, fmt.Errorf("email cannot be empty or only whitespace")
	}

	// Split email into username and domain
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid email format")
	}

	username := parts[0]
	domain := parts[1]

	// Validate username and domain are not empty
	if username == "" {
		return nil, fmt.Errorf("email username cannot be empty")
	}
	if domain == "" {
		return nil, fmt.Errorf("email domain cannot be empty")
	}

	// Guess name from username
	guessedName := s.guessNameFromUsername(username)

	// Identify email provider and type
	emailProvider := s.identifyEmailProvider(domain)
	isGmail := s.isGmailDomain(domain)
	isHotmail := s.isHotmailDomain(domain)
	isYahoo := s.isYahooDomain(domain)
	isICloud := s.isICloudDomain(domain)
	isProton := s.isProtonDomain(domain)
	isYandex := s.isYandexDomain(domain)

	// Determine email type category
	isLikelyEducation := s.isEducationEmail(domain)
	isLikelyPersonal := !isLikelyEducation && s.isPersonalEmail(domain)
	isLikelyCompany := !isLikelyEducation && !isLikelyPersonal

	return &responses.IdentifyEmailTypeResponse{
		GuessedName:       guessedName,
		Address:           req.Email, // Return original email with original casing
		Username:          username,
		Domain:            domain,
		EmailProvider:     emailProvider,
		IsGmail:           isGmail,
		IsHotmail:         isHotmail,
		IsYahoo:           isYahoo,
		IsICloud:          isICloud,
		IsProton:          isProton,
		IsYandex:          isYandex,
		IsLikelyEducation: isLikelyEducation,
		IsLikelyPersonal:  isLikelyPersonal,
		IsLikelyCompany:   isLikelyCompany,
	}, nil
}

// guessNameFromUsername attempts to extract a human-readable name from email username
func (s *service) guessNameFromUsername(username string) string {
	// Remove common separators and numbers
	name := username
	name = strings.ReplaceAll(name, ".", " ")
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.ReplaceAll(name, "+", " ")

	// Remove numbers
	var result strings.Builder
	for _, char := range name {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || char == ' ' {
			result.WriteRune(char)
		}
	}

	name = strings.TrimSpace(result.String())

	// Title case each word
	words := strings.Fields(name)
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(string(word[0])) + word[1:]
		}
	}

	guessed := strings.Join(words, " ")
	if guessed == "" {
		return username // Return original if we couldn't parse
	}
	return guessed
}

// ExtractURLsEmails extracts URLs and email addresses from text
func (s *service) ExtractURLsEmails(ctx context.Context, req *requests.ExtractURLsEmailsRequest) (*responses.ExtractURLsEmailsResponse, error) {
	// Validate text is not empty or only whitespace
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return nil, fmt.Errorf("text cannot be empty or only whitespace")
	}

	// Extract emails first
	emails := s.extractEmails(text)

	// Extract URLs (passing emails to filter them out)
	urls := s.extractURLs(text, emails)

	// Combine URLs and emails (deduplicated)
	combinedMap := make(map[string]bool)
	var urlsAndEmails []string

	for _, u := range urls {
		if !combinedMap[u] {
			combinedMap[u] = true
			urlsAndEmails = append(urlsAndEmails, u)
		}
	}
	for _, e := range emails {
		if !combinedMap[e] {
			combinedMap[e] = true
			urlsAndEmails = append(urlsAndEmails, e)
		}
	}

	// Create comma-separated strings for easier consumption in workflows
	urlsString := strings.Join(urls, ", ")
	emailsString := strings.Join(emails, ", ")

	return &responses.ExtractURLsEmailsResponse{
		URLs:          urls,
		Emails:        emails,
		URLCount:      len(urls),
		EmailCount:    len(emails),
		TotalCount:    len(urlsAndEmails),
		URLsAndEmails: urlsAndEmails,
		URLsString:    urlsString,
		EmailsString:  emailsString,
	}, nil
}

// extractURLs extracts and deduplicates URLs from text, filtering out emails
func (s *service) extractURLs(text string, emails []string) []string {
	// Create a map of emails for quick lookup (case-insensitive)
	emailMap := make(map[string]bool)
	for _, email := range emails {
		emailMap[strings.ToLower(email)] = true
	}

	// Comprehensive URL regex pattern
	// Matches http://, https://, ftp://, and URLs without protocol
	urlPattern := `(?i)\b(?:(?:https?|ftp):\/\/)?(?:www\.)?[-a-zA-Z0-9@:%._\+~#=]{1,256}\.[a-zA-Z0-9()]{1,6}\b(?:[-a-zA-Z0-9()@:%_\+.~#?&\/=]*)`

	re := regexp.MustCompile(urlPattern)
	matches := re.FindAllString(text, -1)

	// Deduplicate and clean URLs
	seen := make(map[string]bool)
	var urls []string

	for _, match := range matches {
		// Normalize URL
		normalized := strings.TrimSpace(match)
		normalizedLower := strings.ToLower(normalized)

		// Skip if already seen
		if seen[normalizedLower] {
			continue
		}

		// Skip if this is an email address
		if emailMap[normalizedLower] {
			continue
		}

		// Skip if it contains @ (likely an email or email domain)
		if strings.Contains(normalized, "@") {
			continue
		}

		// Security check: Skip malicious URL schemes
		if s.isMaliciousURL(normalizedLower) {
			continue
		}

		// Validate it's a reasonable URL (has at least one dot and valid TLD)
		if s.isValidURL(normalizedLower) {
			seen[normalizedLower] = true
			// Add original casing match, not normalized
			urls = append(urls, normalized)
		}
	}

	return urls
}

// extractEmails extracts and deduplicates email addresses from text
func (s *service) extractEmails(text string) []string {
	// RFC 5322 compliant email regex (simplified but robust)
	emailPattern := `\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Z|a-z]{2,}\b`

	re := regexp.MustCompile(emailPattern)
	matches := re.FindAllString(text, -1)

	// Deduplicate emails (case-insensitive)
	seen := make(map[string]bool)
	var emails []string

	for _, match := range matches {
		normalized := strings.ToLower(strings.TrimSpace(match))

		// Skip if already seen
		if seen[normalized] {
			continue
		}

		// Additional validation: must have @ and at least one dot after @
		if strings.Contains(normalized, "@") && s.isValidEmailFormat(normalized) {
			seen[normalized] = true
			emails = append(emails, normalized)
		}
	}

	return emails
}

// isValidURL checks if a string is a valid URL format
func (s *service) isValidURL(urlStr string) bool {
	// Must contain at least one dot
	if !strings.Contains(urlStr, ".") {
		return false
	}

	// Must not be just dots or special chars
	trimmed := strings.Trim(urlStr, ".-_")
	if len(trimmed) < 3 {
		return false
	}

	// Check for valid TLD (at least 2 chars after last dot)
	parts := strings.Split(urlStr, ".")
	if len(parts) < 2 {
		return false
	}

	lastPart := parts[len(parts)-1]
	// Remove query params and fragments
	lastPart = strings.Split(lastPart, "?")[0]
	lastPart = strings.Split(lastPart, "#")[0]
	lastPart = strings.Split(lastPart, "/")[0]

	// TLD should be at least 2 chars and alphanumeric
	if len(lastPart) < 2 {
		return false
	}

	for _, char := range lastPart {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') {
			return false
		}
	}

	return true
}

// isValidEmailFormat validates basic email format
func (s *service) isValidEmailFormat(email string) bool {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return false
	}

	username := parts[0]
	domain := parts[1]

	// Username and domain must not be empty
	if len(username) == 0 || len(domain) == 0 {
		return false
	}

	// Domain must have at least one dot
	if !strings.Contains(domain, ".") {
		return false
	}

	// Domain parts after @ should be valid
	domainParts := strings.Split(domain, ".")
	if len(domainParts) < 2 {
		return false
	}

	// Last part (TLD) should be at least 2 chars
	tld := domainParts[len(domainParts)-1]
	return len(tld) >= 2
}

// isMaliciousURL checks for potentially malicious URL schemes and patterns
func (s *service) isMaliciousURL(urlStr string) bool {
	urlLower := strings.ToLower(urlStr)

	// Block dangerous protocol schemes
	dangerousSchemes := []string{
		"javascript:",
		"data:",
		"vbscript:",
		"file:",
		"about:",
		"blob:",
		"ms-its:",
		"mhtml:",
		"view-source:",
		"jar:",
		"wyciwyg:",
		"res:",
		"x-script:",
	}

	for _, scheme := range dangerousSchemes {
		if strings.HasPrefix(urlLower, scheme) {
			return true
		}
	}

	// Check for script injection patterns
	scriptPatterns := []string{
		"<script",
		"javascript:",
		"onerror=",
		"onload=",
		"onclick=",
		"onfocus=",
		"onblur=",
		"onmouseover=",
		"eval(",
		"expression(",
		"alert(",
		"confirm(",
		"prompt(",
		"%3cscript", // URL encoded <script
		"%3e",       // URL encoded >
		"&#",        // HTML entity encoding (potential obfuscation)
	}

	for _, pattern := range scriptPatterns {
		if strings.Contains(urlLower, pattern) {
			return true
		}
	}

	// Block localhost and loopback addresses (common in phishing/testing)
	localhostPatterns := []string{
		"localhost",
		"127.0.0.1",
		"0.0.0.0",
		"::1",
		"[::1]",
	}

	for _, pattern := range localhostPatterns {
		if strings.Contains(urlLower, pattern) {
			return true
		}
	}

	// Check for IP addresses (often used in phishing)
	// More precise IPv4 regex that matches proper IP format with word boundaries
	// This prevents false positives like "domain123.com" or "example.com/api/v1"
	ipPattern := regexp.MustCompile(`^https?://(?:\d{1,3}\.){3}\d{1,3}(?:[:/]|$)`)
	if ipPattern.MatchString(urlStr) {
		return true
	}

	// Check for excessive URL encoding (obfuscation attempt)
	percentCount := strings.Count(urlStr, "%")
	if percentCount > 10 { // More than 10 encoded chars is suspicious
		return true
	}

	// Check for unicode/punycode obfuscation (xn--)
	if strings.Contains(urlLower, "xn--") {
		return true
	}

	// Check for double encoding
	if strings.Contains(urlLower, "%25") { // %25 is encoded %
		return true
	}

	// Check for null bytes (obfuscation)
	if strings.Contains(urlStr, "\x00") || strings.Contains(urlStr, "%00") {
		return true
	}

	return false
}

// NormalizePhoneNumber normalizes and validates phone numbers
func (s *service) NormalizePhoneNumber(ctx context.Context, req *requests.NormalizePhoneNumberRequest) (*responses.NormalizePhoneNumberResponse, error) {
	// Trim and validate input
	phoneNumber := strings.TrimSpace(req.PhoneNumber)
	if phoneNumber == "" {
		return nil, fmt.Errorf("phone number cannot be empty or only whitespace")
	}

	// Determine country code
	var num *phonenumbers.PhoneNumber
	var err error

	if req.CountryCode != nil && *req.CountryCode != "" {
		// Use provided country code
		countryCode := strings.ToUpper(strings.TrimSpace(*req.CountryCode))
		num, err = phonenumbers.Parse(phoneNumber, countryCode)
	} else {
		// No country code provided - try to detect from the number itself
		// First, try parsing with international format (e.g., +91..., +1...)
		num, err = phonenumbers.Parse(phoneNumber, "")

		// If that fails, try common country codes based on number pattern
		if err != nil {
			num, err = s.parsePhoneNumberWithDetection(phoneNumber)
		}
	}

	// Initialize response with default values
	response := &responses.NormalizePhoneNumberResponse{
		SuccessfullyParsed:         false,
		IsValid:                    false,
		IsPossible:                 false,
		CanBeInternationallyDialed: false,
	}

	// If parsing failed, return response with successfully_parsed = false
	if err != nil {
		return response, nil
	}

	// Parsing succeeded
	response.SuccessfullyParsed = true

	// Validate the number
	response.IsValid = phonenumbers.IsValidNumber(num)
	response.IsPossible = phonenumbers.IsPossibleNumber(num)

	// Get region code
	regionCode := phonenumbers.GetRegionCodeForNumber(num)
	if regionCode != "ZZ" && regionCode != "" { // ZZ means unknown region
		response.RegionCode = &regionCode
	}

	// Get country code
	cc := int(num.GetCountryCode())
	response.CountryCode = &cc

	// Check if can be internationally dialed (generally true for valid mobile and non-geographical numbers)
	// Note: This is a simplified heuristic based on number type. The Go port of libphonenumber
	// doesn't expose CanBeInternationallyDialled, so we use common patterns.
	// Some fixed lines in certain countries may also be internationally dialable.
	numberType := phonenumbers.GetNumberType(num)
	response.CanBeInternationallyDialed = response.IsValid && (numberType == phonenumbers.MOBILE || numberType == phonenumbers.FIXED_LINE_OR_MOBILE || numberType == phonenumbers.TOLL_FREE || numberType == phonenumbers.VOIP)

	// Format the number in different formats (only if valid)
	if response.IsValid {
		// E.164 format (international standard)
		e164 := phonenumbers.Format(num, phonenumbers.E164)
		response.E164Format = &e164

		// International format
		international := phonenumbers.Format(num, phonenumbers.INTERNATIONAL)
		response.InternationalFormat = &international

		// National format
		national := phonenumbers.Format(num, phonenumbers.NATIONAL)
		response.NationalFormat = &national

		// RFC3966 format (tel: URI)
		rfc3966 := phonenumbers.Format(num, phonenumbers.RFC3966)
		response.RFC3966Format = &rfc3966
	}

	// Get number type string
	typeStr := s.getPhoneNumberTypeString(numberType)
	response.NumberType = &typeStr

	return response, nil
}

// parsePhoneNumberWithDetection attempts to detect the country code from the phone number
func (s *service) parsePhoneNumberWithDetection(phoneNumber string) (*phonenumbers.PhoneNumber, error) {
	// List of common countries to try, ordered by likelihood
	// This helps when no country code is provided and number doesn't start with +
	countriesToTry := []string{
		"IN", // India (91) - 10 digits starting with 6-9
		"US", // United States (1) - 10 digits
		"GB", // United Kingdom (44)
		"AU", // Australia (61)
		"CA", // Canada (1)
		"DE", // Germany (49)
		"FR", // France (33)
		"BR", // Brazil (55)
		"IT", // Italy (39)
		"ES", // Spain (34)
		"MX", // Mexico (52)
		"AR", // Argentina (54)
		"CO", // Colombia (57)
		"PH", // Philippines (63)
		"ID", // Indonesia (62)
		"PK", // Pakistan (92)
		"BD", // Bangladesh (880)
		"NG", // Nigeria (234)
		"EG", // Egypt (20)
		"TR", // Turkey (90)
		"TH", // Thailand (66)
		"MY", // Malaysia (60)
		"SG", // Singapore (65)
		"CN", // China (86)
		"JP", // Japan (81)
		"KR", // South Korea (82)
		"SA", // Saudi Arabia (966)
		"AE", // UAE (971)
		"ZA", // South Africa (27)
		"RU", // Russia (7)
	}

	var lastErr error
	for _, country := range countriesToTry {
		num, err := phonenumbers.Parse(phoneNumber, country)
		if err != nil {
			lastErr = err
			continue
		}

		// Check if the parsed number is valid for this country
		if phonenumbers.IsValidNumber(num) {
			return num, nil
		}

		// Even if not strictly valid, if it's possible, return it
		if phonenumbers.IsPossibleNumber(num) {
			return num, nil
		}
	}

	// If all attempts failed, return the last error
	return nil, lastErr
}

// getPhoneNumberTypeString converts phonenumbers.PhoneNumberType to string
func (s *service) getPhoneNumberTypeString(numberType phonenumbers.PhoneNumberType) string {
	switch numberType {
	case phonenumbers.FIXED_LINE:
		return "FIXED_LINE"
	case phonenumbers.MOBILE:
		return "MOBILE"
	case phonenumbers.FIXED_LINE_OR_MOBILE:
		return "FIXED_LINE_OR_MOBILE"
	case phonenumbers.TOLL_FREE:
		return "TOLL_FREE"
	case phonenumbers.PREMIUM_RATE:
		return "PREMIUM_RATE"
	case phonenumbers.SHARED_COST:
		return "SHARED_COST"
	case phonenumbers.VOIP:
		return "VOIP"
	case phonenumbers.PERSONAL_NUMBER:
		return "PERSONAL_NUMBER"
	case phonenumbers.PAGER:
		return "PAGER"
	case phonenumbers.UAN:
		return "UAN"
	case phonenumbers.VOICEMAIL:
		return "VOICEMAIL"
	default:
		return "UNKNOWN"
	}
}

// NormalizeCompanyName normalizes a company name by removing corporate suffixes and optionally normalizing case
func (s *service) NormalizeCompanyName(ctx context.Context, req *requests.NormalizeCompanyNameRequest) (*responses.NormalizeCompanyNameResponse, error) {
	// Validate company name is not empty or only whitespace
	companyName := strings.TrimSpace(req.CompanyName)
	if companyName == "" {
		return nil, fmt.Errorf("company name cannot be empty or only whitespace")
	}

	originalName := companyName
	normalizedName := companyName
	caseNormalized := false
	changesApplied := false

	// Determine if we should normalize case (default: true)
	shouldNormalizeCase := true
	if req.NormalizeCase != nil {
		shouldNormalizeCase = *req.NormalizeCase
	}

	// Step 1: Remove corporate suffixes
	normalizedName, removedSuffixes := s.removeCompanySuffixes(normalizedName)
	if len(removedSuffixes) > 0 {
		changesApplied = true
	}

	// Step 2: Normalize case if requested
	if shouldNormalizeCase {
		beforeCase := normalizedName
		normalizedName = s.normalizeCompanyCase(normalizedName)
		if normalizedName != beforeCase {
			caseNormalized = true
			changesApplied = true
		}
	}

	// Final cleanup: trim any extra whitespace
	normalizedName = strings.TrimSpace(normalizedName)

	// Validate that normalized name is not empty after cleanup
	if normalizedName == "" {
		return nil, fmt.Errorf("company name becomes empty after normalization (original: %s)", originalName)
	}

	return &responses.NormalizeCompanyNameResponse{
		OriginalName:    originalName,
		NormalizedName:  normalizedName,
		RemovedSuffixes: removedSuffixes,
		CaseNormalized:  caseNormalized,
		ChangesApplied:  changesApplied,
	}, nil
}

// removeCompanySuffixes removes common corporate suffixes from company names
func (s *service) removeCompanySuffixes(name string) (string, []string) {
	// Comprehensive list of corporate suffixes (sorted by length descending for proper matching)
	suffixes := []string{
		// US/International - Full forms
		"Incorporated",
		"Corporation",
		"Limited Liability Company",
		"Limited Liability Partnership",
		"Professional Limited Liability Company",
		"Limited Partnership",
		"Limited Company",
		"Public Limited Company",
		"Private Limited Company",
		"Professional Corporation",
		"Professional Association",
		"Proprietary Limited",
		"Sociedad Anónima",
		"Società per Azioni",
		"Aktiengesellschaft",
		"Gesellschaft mit beschränkter Haftung",

		// US/International - Abbreviations with periods
		"Inc.",
		"Corp.",
		"Ltd.",
		"L.L.C.",
		"LLC.",
		"L.L.P.",
		"LLP.",
		"L.P.",
		"P.L.L.C.",
		"PLLC.",
		"P.C.",
		"P.A.",
		"S.A.",
		"S.p.A.",
		"A.G.",
		"GmbH.",
		"Co.",
		"Pty.",
		"Pvt.",
		"N.V.",
		"B.V.",

		// US/International - Abbreviations without periods
		"Inc",
		"Corp",
		"Ltd",
		"LLC",
		"LLP",
		"LP",
		"PLLC",
		"PC",
		"PA",
		"SA",
		"SpA",
		"AG",
		"GmbH",
		"Co",
		"Pty",
		"Pvt",
		"NV",
		"BV",
		"AB",
		"AS",
		"KK",
		"YK",
		"GK",

		// Additional common variations
		"Limited",
		"Company",
		"Group",
		"Holdings",
		"Holding",
		"International",
		"Global",
		"Worldwide",
		"Enterprises",
		"Industries",
		"Solutions",
		"Services",
		"Technologies",
		"Tech",
		"Systems",
		"Partners",
		"Associates",
		"Consulting",
		"Consultants",
	}

	removed := []string{}
	currentName := name

	// Keep removing suffixes until no more are found
	// This handles cases like "Company Name, LLC, Inc."
	maxIterations := 10 // Prevent infinite loops
	for i := 0; i < maxIterations; i++ {
		found := false

		for _, suffix := range suffixes {
			// Try multiple patterns:
			// 1. ", Suffix" (comma separated)
			// 2. " Suffix" (space separated at end)
			// 3. "-Suffix" (hyphen separated)

			patterns := []string{
				", " + suffix,
				" " + suffix,
				"-" + suffix,
			}

			for _, pattern := range patterns {
				// Case-insensitive suffix matching at the end of the string
				if strings.HasSuffix(strings.ToLower(currentName), strings.ToLower(pattern)) {
					// Remove the suffix
					currentName = currentName[:len(currentName)-len(pattern)]
					currentName = strings.TrimSpace(currentName)

					// Track what was removed (without leading comma/space/hyphen)
					if !s.containsSuffix(removed, suffix) {
						removed = append(removed, suffix)
					}
					found = true
					break
				}
			}

			if found {
				break
			}
		}

		if !found {
			break
		}
	}

	// Clean up any trailing punctuation and special characters
	currentName = strings.TrimRight(currentName, ".,;:- !?")

	// Remove leading/trailing special characters and emojis
	currentName = s.cleanSpecialCharacters(currentName)

	return currentName, removed
}

// cleanSpecialCharacters removes leading/trailing special characters and emojis
func (s *service) cleanSpecialCharacters(name string) string {
	// Trim leading/trailing whitespace first
	name = strings.TrimSpace(name)

	// Remove leading special characters, emojis, and symbols
	// Keep alphanumeric and common business characters
	for len(name) > 0 {
		firstRune := []rune(name)[0]
		// Allow: letters, numbers, and opening brackets/parens for special cases
		if (firstRune >= 'a' && firstRune <= 'z') ||
			(firstRune >= 'A' && firstRune <= 'Z') ||
			(firstRune >= '0' && firstRune <= '9') ||
			firstRune == '(' || firstRune == '[' || firstRune == '{' {
			break
		}
		// Remove the first character if it's a special char/emoji
		name = string([]rune(name)[1:])
	}

	// Remove trailing special characters and emojis
	for len(name) > 0 {
		runes := []rune(name)
		lastRune := runes[len(runes)-1]
		// Allow: letters, numbers, closing brackets/parens, and some punctuation
		if (lastRune >= 'a' && lastRune <= 'z') ||
			(lastRune >= 'A' && lastRune <= 'Z') ||
			(lastRune >= '0' && lastRune <= '9') ||
			lastRune == ')' || lastRune == ']' || lastRune == '}' {
			break
		}
		// Remove the last character if it's a special char/emoji
		name = string(runes[:len(runes)-1])
	}

	return strings.TrimSpace(name)
}

// containsSuffix checks if a suffix is already in the removed list (case-insensitive)
func (s *service) containsSuffix(list []string, suffix string) bool {
	for _, item := range list {
		if strings.EqualFold(item, suffix) {
			return true
		}
	}
	return false
}

// normalizeCompanyCase normalizes the case of a company name
func (s *service) normalizeCompanyCase(name string) string {
	// Check if the name is all uppercase or all lowercase
	isAllUpper := name == strings.ToUpper(name)
	isAllLower := name == strings.ToLower(name)

	// Only normalize if it's all uppercase or all lowercase
	if !isAllUpper && !isAllLower {
		return name // Mixed case, leave as is
	}

	// Convert to title case
	return s.toTitleCase(name)
}

// toTitleCase converts a string to title case with smart handling
func (s *service) toTitleCase(name string) string {
	// Split by spaces to handle each word
	words := strings.Fields(name)

	// Words that should remain lowercase (unless they're the first word)
	lowercaseWords := map[string]bool{
		"a": true, "an": true, "and": true, "as": true, "at": true,
		"but": true, "by": true, "for": true, "from": true, "in": true,
		"of": true, "on": true, "or": true, "the": true, "to": true,
		"with": true, "via": true, "per": true,
	}

	// Known acronyms that should remain uppercase
	acronyms := map[string]bool{
		"ai": true, "api": true, "aws": true, "bmw": true, "crm": true,
		"erp": true, "ibm": true, "sap": true, "usa": true, "uk": true,
		"uae": true, "eu": true, "un": true, "ipo": true, "ceo": true,
		"cfo": true, "cto": true, "coo": true, "vp": true, "hr": true,
		"it": true, "pr": true, "seo": true, "ux": true, "ui": true,
		"io": true, "db": true, "ml": true, "ar": true, "vr": true,
		"iot": true, "saas": true, "paas": true, "iaas": true,
	}

	titleCased := make([]string, len(words))

	for i, word := range words {
		lowerWord := strings.ToLower(word)

		// Check if it's a known acronym
		if acronyms[lowerWord] {
			titleCased[i] = strings.ToUpper(word)
			continue
		}

		// Check if it should be lowercase (but not if it's the first word)
		if i > 0 && lowercaseWords[lowerWord] {
			titleCased[i] = lowerWord
			continue
		}

		// Title case the word
		if len(word) > 0 {
			// Special handling for words with apostrophes (e.g., "McDonald's")
			if strings.Contains(word, "'") {
				parts := strings.Split(word, "'")
				for j, part := range parts {
					if len(part) > 0 {
						parts[j] = strings.ToUpper(part[0:1]) + strings.ToLower(part[1:])
					}
				}
				titleCased[i] = strings.Join(parts, "'")
			} else {
				// Standard title case
				titleCased[i] = strings.ToUpper(word[0:1]) + strings.ToLower(word[1:])
			}
		}
	}

	return strings.Join(titleCased, " ")
}

// RemoveExtraWhitespace removes extra whitespace, tabs, and line breaks from text
func (s *service) RemoveExtraWhitespace(ctx context.Context, req *requests.RemoveExtraWhitespaceRequest) (*responses.RemoveExtraWhitespaceResponse, error) {
	originalText := req.InputText
	originalLength := len(originalText)

	// Handle empty input - return as-is with no changes
	if originalText == "" {
		return &responses.RemoveExtraWhitespaceResponse{
			OriginalText:      originalText,
			NormalizedText:    originalText,
			OriginalLength:    0,
			NormalizedLength:  0,
			CharactersRemoved: 0,
			ChangesApplied:    false,
		}, nil
	}

	// Step 1: Normalize all whitespace characters to single spaces
	// This handles: tabs, newlines, carriage returns, form feeds, vertical tabs, non-breaking spaces, etc.
	normalizedText := s.normalizeWhitespaceChars(originalText)

	// Step 2: Replace multiple consecutive spaces with a single space
	normalizedText = s.collapseMultipleSpaces(normalizedText)

	// Step 3: Trim leading and trailing whitespace
	normalizedText = strings.TrimSpace(normalizedText)

	// Calculate metrics
	normalizedLength := len(normalizedText)
	charactersRemoved := originalLength - normalizedLength
	changesApplied := originalText != normalizedText

	return &responses.RemoveExtraWhitespaceResponse{
		OriginalText:      originalText,
		NormalizedText:    normalizedText,
		OriginalLength:    originalLength,
		NormalizedLength:  normalizedLength,
		CharactersRemoved: charactersRemoved,
		ChangesApplied:    changesApplied,
	}, nil
}

// normalizeWhitespaceChars converts all whitespace characters to single spaces
// Uses package-level whitespaceChars constant (Issue #2 - performance optimization)
func (s *service) normalizeWhitespaceChars(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))

	for _, char := range text {
		isWhitespace := false
		for _, ws := range whitespaceChars {
			if char == ws {
				builder.WriteRune(' ')
				isWhitespace = true
				break
			}
		}
		if !isWhitespace {
			builder.WriteRune(char)
		}
	}

	return builder.String()
}

// collapseMultipleSpaces replaces multiple consecutive spaces with a single space
// Uses package-level multipleSpacesRegex - performance optimization
func (s *service) collapseMultipleSpaces(text string) string {
	return multipleSpacesRegex.ReplaceAllString(text, " ")
}

// ==================== FORMAT DATE/TIME ====================

// FormatDateTime formats a date/time value with timezone conversion and localization
func (s *service) FormatDateTime(ctx context.Context, req *requests.FormatDateTimeRequest) (*responses.FormatDateTimeResponse, error) {
	// Trim and validate input
	dateStr := strings.TrimSpace(req.Date)
	if dateStr == "" {
		return nil, fmt.Errorf("date cannot be empty or only whitespace")
	}

	// Set defaults
	defaultFormat := "2006-01-02 15:04:05"
	format := defaultFormat
	if req.Format != nil && *req.Format != "" {
		format = strings.TrimSpace(*req.Format)
	}

	originalTZ := "UTC"
	if req.OriginalTimezone != nil && *req.OriginalTimezone != "" {
		originalTZ = strings.TrimSpace(*req.OriginalTimezone)
	}

	locale := "en"
	if req.Locale != nil && *req.Locale != "" {
		locale = strings.TrimSpace(*req.Locale)
	}

	// Parse the date with multiple format attempts
	parsedTime, parseErr := s.parseDateWithMultipleFormats(dateStr, originalTZ)

	// If parsing failed, return response with parsed_successfully = false
	if parseErr != nil {
		s.logger.WithError(ctx, parseErr).Warn("Failed to parse date/time")
		return &responses.FormatDateTimeResponse{
			OriginalInput:              req.Date,
			ParsedSuccessfully:         false,
			FormattedDate:              "",
			LocalizedShortDate:         nil, // Pointer field - use nil instead of empty string
			LocalizedDateWithMonthName: nil, // Pointer field - use nil instead of empty string
			LocalizedDateWithWeekday:   nil, // Pointer field - use nil instead of empty string
			FullDateTime:               "",
			LocalizedTime:              nil, // Pointer field - use nil instead of empty string
			LocalizedDateTime:          nil, // Pointer field - use nil instead of empty string
			MonthName:                  "",
			Time:                       "",
			Year:                       0,
			ShortYear:                  0,
			Day:                        0,
			MonthNumber:                0,
			UnixTimestamp:              0,
			AppliedTimezone:            &originalTZ,
			AppliedLocale:              &locale,
		}, nil
	}

	// Apply timezone conversion if requested
	finalTime := parsedTime
	appliedTZ := originalTZ
	if req.NewTimezone != nil && *req.NewTimezone != "" {
		newTZ := strings.TrimSpace(*req.NewTimezone)
		loc, err := time.LoadLocation(newTZ)
		if err != nil {
			// Log warning but continue with original timezone
			s.logger.WithError(ctx, err).Warn(fmt.Sprintf("Invalid new_timezone '%s', using original timezone", newTZ))
		} else {
			finalTime = parsedTime.In(loc)
			appliedTZ = newTZ
		}
	}

	// Extract all required fields
	year := finalTime.Year()
	shortYear := year % 100
	day := finalTime.Day()
	monthNumber := int(finalTime.Month())
	unixTimestamp := finalTime.Unix()

	// Format text outputs
	formattedDate := finalTime.Format(format)
	fullDateTime := finalTime.Format("2006-01-02 15:04:05")
	monthName := s.getMonthName(finalTime.Month(), locale)
	timeStr := finalTime.Format("15:04:05")

	// Localized outputs (basic English localization)
	localizedShortDate := finalTime.Format("01/02/2006")
	localizedDateWithMonthName := finalTime.Format("January 2, 2006")
	localizedDateWithWeekday := finalTime.Format("Monday, January 2, 2006")
	localizedTime := finalTime.Format("3:04:05 PM")
	localizedDateTime := finalTime.Format("January 2, 2006 3:04:05 PM")

	return &responses.FormatDateTimeResponse{
		// Text outputs
		FormattedDate:              formattedDate,
		LocalizedShortDate:         &localizedShortDate,
		LocalizedDateWithMonthName: &localizedDateWithMonthName,
		LocalizedDateWithWeekday:   &localizedDateWithWeekday,
		FullDateTime:               fullDateTime,
		LocalizedTime:              &localizedTime,
		LocalizedDateTime:          &localizedDateTime,
		MonthName:                  monthName,
		Time:                       timeStr,

		// Numeric outputs
		Year:          year,
		ShortYear:     shortYear,
		Day:           day,
		MonthNumber:   monthNumber,
		UnixTimestamp: unixTimestamp,

		// Metadata
		OriginalInput:      req.Date,
		ParsedSuccessfully: true,
		AppliedTimezone:    &appliedTZ,
		AppliedLocale:      &locale,
	}, nil
}

// parseDateWithMultipleFormats attempts to parse a date string using multiple common formats
func (s *service) parseDateWithMultipleFormats(dateStr, timezone string) (time.Time, error) {
	// Load the timezone
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		// Default to UTC if timezone is invalid
		loc = time.UTC
	}

	// Try parsing as Unix timestamp first (seconds)
	if unixSec, err := strconv.ParseInt(dateStr, 10, 64); err == nil {
		// Check if it's in reasonable range (between 1970 and 2100)
		if unixSec > 0 && unixSec < maxUnixTimestampSeconds {
			return time.Unix(unixSec, 0).In(loc), nil
		}
	}

	// Try parsing as Unix timestamp in milliseconds
	if unixMs, err := strconv.ParseInt(dateStr, 10, 64); err == nil {
		// Check if it's in millisecond range (13+ digits, up to year 2100)
		if unixMs > minUnixTimestampMilliseconds && unixMs < maxUnixTimestampMilliseconds {
			return time.Unix(unixMs/1000, (unixMs%1000)*1000000).In(loc), nil
		}
	}

	// These cover ~80% of real-world use cases
	commonFormats := []string{
		time.RFC3339,          // "2006-01-02T15:04:05Z07:00" - ISO 8601 with timezone
		"2006-01-02 15:04:05", // Standard datetime
		"2006-01-02",          // Date only
		"01/02/2006",          // US date format
		"2006-01-02T15:04:05", // ISO 8601 without timezone
	}

	for _, format := range commonFormats {
		parsed, err := time.ParseInLocation(format, dateStr, loc)
		if err == nil {
			return parsed, nil
		}
	}

	// List of all date/time formats to try (if fast-path didn't match)
	formats := []string{
		// ISO 8601 and RFC3339
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05.000",

		// Date only formats with hyphens
		"2006-01-02",
		"01-02-2006",
		"1-2-2006",
		"02-01-2006",
		"2-1-2006",
		"2006-1-2", // Year-Month-Day without leading zeros

		// Date only formats with slashes
		"01/02/2006",
		"1/2/2006",
		"02/01/2006", // European format
		"2/1/2006",
		"2006/01/02", // Year/Month/Day with slashes
		"2006/1/2",   // Year/Month/Day without leading zeros

		// US formats with time
		"01/02/2006 15:04:05",
		"1/2/2006 15:04:05",
		"01/02/2006 3:04:05 PM",
		"1/2/2006 3:04:05 PM",

		// Other common formats
		time.RFC1123,
		time.RFC1123Z,
		time.RFC822,
		time.RFC822Z,
		time.ANSIC,
		time.UnixDate,
		time.RubyDate,

		// Month name formats
		"January 2, 2006",
		"Jan 2, 2006",
		"2 January 2006",
		"2 Jan 2006",
		"January 2, 2006 15:04:05",
		"Jan 2, 2006 15:04:05",
		"January 2, 2006 3:04:05 PM",
		"Jan 2, 2006 3:04:05 PM",

		// Day-Month-Year with month name
		"02-Jan-2006",     // Day-Mon-Year with short month name
		"2-Jan-2006",      // Day-Mon-Year without leading zero
		"02-January-2006", // Day-Month-Year with full month name
		"2-January-2006",  // Day-Month-Year without leading zero

		// Compact formats
		"20060102",
		"20060102150405",
	}

	// Try each format
	var lastErr error
	for _, format := range formats {
		parsed, err := time.ParseInLocation(format, dateStr, loc)
		if err == nil {
			return parsed, nil
		}
		lastErr = err
	}

	// If all formats failed, return the last error
	return time.Time{}, fmt.Errorf("unable to parse date '%s' with any known format: %w", dateStr, lastErr)
}

// getMonthName returns the month name based on locale (currently supports English only)
// Uses package-level monthNamesEnglish map
func (s *service) getMonthName(month time.Month, locale string) string {
	// For now, we only support English locale
	// Full i18n would require golang.org/x/text or similar library
	return monthNamesEnglish[month]
}

// ==================== FIND REDIRECT PAGE ====================

// User-Agent header for HTTP requests
const customUserAgent = "Texau-Workflow-Bot/1.0 (+https://texau.com)"

// isPrivateIP checks if an IP address is in a private/internal range (SSRF protection)
func isPrivateIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}

	// Check private IPv4 ranges
	privateIPBlocks := []*net.IPNet{
		{IP: net.IPv4(10, 0, 0, 0), Mask: net.CIDRMask(8, 32)},      // 10.0.0.0/8
		{IP: net.IPv4(172, 16, 0, 0), Mask: net.CIDRMask(12, 32)},   // 172.16.0.0/12
		{IP: net.IPv4(192, 168, 0, 0), Mask: net.CIDRMask(16, 32)},  // 192.168.0.0/16
		{IP: net.IPv4(127, 0, 0, 0), Mask: net.CIDRMask(8, 32)},     // 127.0.0.0/8 (localhost)
		{IP: net.IPv4(169, 254, 0, 0), Mask: net.CIDRMask(16, 32)},  // 169.254.0.0/16 (link-local)
		{IP: net.IPv4(0, 0, 0, 0), Mask: net.CIDRMask(8, 32)},       // 0.0.0.0/8
		{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)},   // 100.64.0.0/10 (CGNAT)
		{IP: net.IPv4(192, 0, 0, 0), Mask: net.CIDRMask(24, 32)},    // 192.0.0.0/24 (IETF)
		{IP: net.IPv4(192, 0, 2, 0), Mask: net.CIDRMask(24, 32)},    // 192.0.2.0/24 (TEST-NET-1)
		{IP: net.IPv4(198, 51, 100, 0), Mask: net.CIDRMask(24, 32)}, // 198.51.100.0/24 (TEST-NET-2)
		{IP: net.IPv4(203, 0, 113, 0), Mask: net.CIDRMask(24, 32)},  // 203.0.113.0/24 (TEST-NET-3)
		{IP: net.IPv4(224, 0, 0, 0), Mask: net.CIDRMask(4, 32)},     // 224.0.0.0/4 (multicast)
		{IP: net.IPv4(240, 0, 0, 0), Mask: net.CIDRMask(4, 32)},     // 240.0.0.0/4 (reserved)
	}

	for _, block := range privateIPBlocks {
		if block.Contains(ip) {
			return true
		}
	}
	for _, block := range blockedIPv6Prefixes {
		if block.Contains(ip) {
			return true
		}
	}

	return false
}

// blockedIPv6Prefixes are translation and special-use IPv6 ranges that Go's
// IP helpers treat as public but that can reach internal IPv4 hosts.
var blockedIPv6Prefixes = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"64:ff9b::/96", "64:ff9b:1::/48", "::/96", "fec0::/10", "100::/64", "198.18.0.0/15"} {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			continue
		}
		out = append(out, n)
	}
	return out
}()

// stripCredentialsOnCrossHostRedirect blocks https->http downgrades and
// cross-host non-GET redirects, and drops custom auth headers when a redirect
// changes host (Go only strips Authorization and Cookie).
func stripCredentialsOnCrossHostRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	orig := via[0].URL
	if strings.EqualFold(orig.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("redirect from https to http is blocked")
	}
	if strings.EqualFold(orig.Host, req.URL.Host) {
		return nil
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return fmt.Errorf("cross-host redirect blocked for non-GET request")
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

// blockedMetadataHosts lists cloud metadata hostnames that must never be fetched (SSRF protection)
var blockedMetadataHosts = map[string]bool{
	"metadata.google.internal": true,
	"metadata.azure.com":       true,
}

// maxOutboundRedirects caps how many redirects an SSRF-guarded client will follow
const maxOutboundRedirects = 10

// validateURLForSSRF validates URL to prevent SSRF attacks (Issues #1, #3)
func validateURLForSSRF(parsedURL *url.URL) error {
	// Only http(s) may leave the service
	scheme := strings.ToLower(parsedURL.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("only http and https schemes are allowed, got scheme %q", parsedURL.Scheme)
	}

	// Block URLs carrying embedded credentials (https://trusted.com@evil.com)
	if parsedURL.User != nil {
		return fmt.Errorf("URLs with embedded credentials are not allowed")
	}

	hostname := parsedURL.Hostname()
	if hostname == "" {
		return fmt.Errorf("URL must have a hostname")
	}

	// Block localhost
	if hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1" {
		return fmt.Errorf("localhost URLs are not allowed")
	}

	// Block cloud metadata endpoints
	if blockedMetadataHosts[strings.ToLower(hostname)] {
		return fmt.Errorf("access to %s is not allowed (cloud metadata endpoint)", hostname)
	}

	// Resolve hostname to IP addresses
	ips, err := net.LookupIP(hostname)
	if err != nil {
		// Fail closed: an unresolvable hostname must not be fetched
		return fmt.Errorf("could not resolve hostname %s: %w", hostname, err)
	}

	// Check if any resolved IP is private/internal
	for _, ip := range ips {
		if isPrivateIP(ip) {
			return fmt.Errorf("private/internal IP addresses are not allowed: %s resolves to %s", hostname, ip.String())
		}
	}

	return nil
}

// newSSRFGuardedClient builds an HTTP client that re-validates every redirect target,
// so a remote host cannot bounce a request into a private or link-local address.
// ssrfPinnedTransport resolves the host at dial time and connects only to an
// address that passes isPrivateIP. Checking the URL before the request is not
// enough, because DNS can return a different address when the request dials.
func ssrfPinnedTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid address %q: %w", addr, err)
		}
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", host, err)
		}
		lastErr := fmt.Errorf("no address found for %s", host)
		for _, ip := range ips {
			if isPrivateIP(ip) {
				lastErr = fmt.Errorf("address %s of %s is blocked", ip, host)
				continue
			}
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err != nil {
				lastErr = err
				continue
			}
			return conn, nil
		}
		return nil, lastErr
	}
	return transport
}

func newSSRFGuardedClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: ssrfPinnedTransport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if err := validateURLForSSRF(req.URL); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			if len(via) >= maxOutboundRedirects {
				return fmt.Errorf("stopped after %d redirects", maxOutboundRedirects)
			}
			return stripCredentialsOnCrossHostRedirect(req, via)
		},
	}
}

// FindRedirectPage follows HTTP redirects to find the final destination URL
func (s *service) FindRedirectPage(ctx context.Context, req *requests.FindRedirectPageRequest) (*responses.FindRedirectPageResponse, error) {
	// Trim and validate input
	link := strings.TrimSpace(req.Link)
	if link == "" {
		return nil, fmt.Errorf("link cannot be empty or only whitespace")
	}

	// Parse URL to validate
	parsedURL, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid URL format: %w", err)
	}

	// Ensure URL has a scheme
	if parsedURL.Scheme == "" {
		link = "https://" + link
		parsedURL, err = url.Parse(link)
		if err != nil {
			return nil, fmt.Errorf("invalid URL after adding scheme: %w", err)
		}
	}

	// SSRF protection: validate URL doesn't point to private/internal networks
	if err := validateURLForSSRF(parsedURL); err != nil {
		return nil, fmt.Errorf("URL validation failed: %w", err)
	}

	// Create HTTP client with custom redirect policy to track all redirects
	redirectChain := []string{link}
	var finalStatusCode int
	maxRedirects := maxOutboundRedirects

	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: ssrfPinnedTransport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// SSRF protection: validate redirect URL
			if err := validateURLForSSRF(req.URL); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}

			// Track redirect chain
			redirectChain = append(redirectChain, req.URL.String())

			// Prevent too many redirects
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			return stripCredentialsOnCrossHostRedirect(req, via)
		},
	}

	// Make HEAD request to follow redirects without downloading body
	headReq, err := http.NewRequest("HEAD", link, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	headReq.Header.Set("User-Agent", customUserAgent)

	resp, err := client.Do(headReq)
	if err != nil {
		// Check if error is due to too many redirects
		if strings.Contains(err.Error(), "stopped after") {
			// Still successful - we got the redirect chain
			finalURL := redirectChain[len(redirectChain)-1]
			return &responses.FindRedirectPageResponse{
				OriginalLink:         req.Link,
				RedirectLink:         finalURL,
				RedirectChain:        redirectChain,
				RedirectCount:        len(redirectChain) - 1,
				FinalStatusCode:      0,
				IsRedirected:         len(redirectChain) > 1,
				ResolvedSuccessfully: true,
			}, nil
		}

		// Check if error is due to SSRF protection
		if strings.Contains(err.Error(), "redirect blocked") {
			s.logger.WithError(ctx, err).Error("Redirect blocked by SSRF protection")
			return nil, err
		}

		// Other errors - try GET request as fallback
		getReq, err := http.NewRequest("GET", link, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create GET request: %w", err)
		}
		getReq.Header.Set("User-Agent", customUserAgent)

		resp, err = client.Do(getReq)
		if err != nil {
			// Check if GET also had SSRF block
			if strings.Contains(err.Error(), "redirect blocked") {
				return nil, err
			}

			s.logger.WithError(ctx, err).Error("Failed to resolve redirect URL")
			return &responses.FindRedirectPageResponse{
				OriginalLink:         req.Link,
				RedirectLink:         link,
				RedirectChain:        []string{link},
				RedirectCount:        0,
				FinalStatusCode:      0,
				IsRedirected:         false,
				ResolvedSuccessfully: false,
			}, nil
		}
	}
	defer func() { _ = resp.Body.Close() }()

	finalStatusCode = resp.StatusCode
	finalURL := resp.Request.URL.String()

	// If final URL is not already in chain, add it
	if len(redirectChain) == 0 || redirectChain[len(redirectChain)-1] != finalURL {
		redirectChain = append(redirectChain, finalURL)
	}

	return &responses.FindRedirectPageResponse{
		OriginalLink:         req.Link,
		RedirectLink:         finalURL,
		RedirectChain:        redirectChain,
		RedirectCount:        len(redirectChain) - 1,
		FinalStatusCode:      finalStatusCode,
		IsRedirected:         len(redirectChain) > 1,
		ResolvedSuccessfully: true,
	}, nil
}

// ==================== DISTRIBUTE LEADS ROUND-ROBIN ====================

// DistributeLeadsRoundRobin distributes leads in a round-robin fashion among team members
func (s *service) DistributeLeadsRoundRobin(ctx context.Context, req *requests.DistributeLeadsRoundRobinRequest) (*responses.DistributeLeadsRoundRobinResponse, error) {
	// Trim and validate values
	valuesStr := strings.TrimSpace(req.ValuesAssociatedWithLabels)
	if valuesStr == "" {
		return nil, fmt.Errorf("values_associated_with_labels cannot be empty or only whitespace")
	}

	// Parse values (required)
	values := s.parseCommaSeparatedList(valuesStr)
	if len(values) == 0 {
		return nil, fmt.Errorf("values_associated_with_labels must contain at least one value")
	}

	// Parse labels (optional)
	var labels []string
	if req.AssignmentLabels != nil && *req.AssignmentLabels != "" {
		labelsStr := strings.TrimSpace(*req.AssignmentLabels)
		if labelsStr != "" {
			labels = s.parseCommaSeparatedList(labelsStr)

			// Validate that label and value counts match
			if len(labels) != len(values) {
				return nil, fmt.Errorf("assignment_labels count (%d) must equal values_associated_with_labels count (%d)", len(labels), len(values))
			}
		}
	}

	// Determine current index (default to 0)
	currentIndex := 0
	if req.CurrentIndex != nil {
		currentIndex = *req.CurrentIndex
		// Validate current index is non-negative
		if currentIndex < 0 {
			currentIndex = 0
		}
	}

	// Calculate assignment index using modulo for round-robin
	assignmentIndex := currentIndex % len(values)
	nextIndex := (currentIndex + 1) % len(values)

	// Get assigned value
	assignedValue := values[assignmentIndex]

	// Get assigned label (or use value if no labels provided)
	assignedLabel := assignedValue
	if len(labels) > 0 {
		assignedLabel = labels[assignmentIndex]
	}

	return &responses.DistributeLeadsRoundRobinResponse{
		AssignedLabel:    assignedLabel,
		AssignedValue:    assignedValue,
		AssignmentIndex:  assignmentIndex,
		NextIndex:        nextIndex,
		TotalAssignments: len(values),
	}, nil
}

// parseCommaSeparatedList parses a comma-separated string into a trimmed list
func (s *service) parseCommaSeparatedList(input string) []string {
	if input == "" {
		return []string{}
	}

	parts := strings.Split(input, ",")
	result := make([]string, 0, len(parts))

	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}

	return result
}
