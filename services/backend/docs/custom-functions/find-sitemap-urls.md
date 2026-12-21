# Find Sitemap URLs

## Overview

The **Find Sitemap URLs** custom function retrieves subpage URLs from a company's website by analyzing their sitemap(s). This is particularly useful for comprehensive website analysis, content auditing, or competitive research purposes.

## Purpose

This function automatically discovers and parses XML sitemaps from a given domain, extracting all listed URLs. It supports keyword filtering to find specific pages and can handle complex sitemap structures including sitemap indexes.

## API Specification

### Endpoint
```
POST /api/v1/custom-functions/find-sitemap-urls
```

### Authentication
No authentication required (public endpoint)

### Request Body

```json
{
  "domain": "string (required)",
  "keywords": "string (optional)",
  "exact_match": "boolean (optional, default: false)"
}
```

**Parameters:**
- `domain` (string, required): The website domain to analyze
  - Must be a valid URL or domain name
  - Protocol (http/https) is optional, defaults to https
  - Examples: "example.com", "https://example.com", "www.example.com"

- `keywords` (string, optional): Comma-separated list of keywords to filter URLs
  - Example: "pricing,blog,careers"
  - Case-insensitive matching
  - Empty string or omitted = no filtering

- `exact_match` (boolean, optional): When enabled with keywords, only the last part of the URL path will be checked for an exact match
  - Default: `false`
  - When `false`: Matches keywords anywhere in the URL path
  - When `true`: Matches keywords only in the last URL segment
  - Example with `exact_match=true` and keyword "pricing":
    - Matches: `/pricing`, `/en/pricing`
    - Does NOT match: `/pricing/plans`, `/solutions/pricing-calculator`

### Response Body

**Success (200 OK):**
```json
{
  "domain": "https://example.com",
  "sitemap_urls": [
    "https://example.com/sitemap.xml"
  ],
  "total_urls": 150,
  "filtered_urls": 12,
  "urls": [
    "https://example.com/pricing",
    "https://example.com/blog/article-1",
    "https://example.com/careers"
  ]
}
```

**Error (400 Bad Request):**
```json
{
  "message": "domain is required"
}
```

```json
{
  "message": "no sitemap found for domain"
}
```

```json
{
  "message": "failed to parse sitemap: invalid XML"
}
```

## Response Fields

- `domain` (string): The normalized domain that was analyzed
- `sitemap_urls` (array): List of sitemap URLs that were found and parsed
- `total_urls` (integer): Total number of URLs found in all sitemaps
- `filtered_urls` (integer): Number of URLs after applying keyword filter (0 if no filter)
- `urls` (array): List of URLs from the sitemap(s), filtered if keywords provided

## How It Works

### Sitemap Discovery Process

1. **Check robots.txt**
   - Fetches `/robots.txt`
   - Looks for `Sitemap:` directives
   - Extracts sitemap URLs

2. **Check Common Locations** (if not found in robots.txt)
   - `/sitemap.xml`
   - `/sitemap_index.xml`
   - `/sitemap-index.xml`
   - `/sitemap1.xml`

3. **Parse Sitemaps**
   - Parses XML sitemap format
   - Handles sitemap indexes (sitemaps that reference other sitemaps)
   - Recursively fetches nested sitemaps
   - Extracts `<loc>` elements

4. **Apply Filters**
   - Filters by keywords if provided
   - Applies exact match logic if enabled
   - Returns filtered or complete URL list

### Sitemap Formats Supported

- **XML Sitemap**: Standard sitemap protocol
- **Sitemap Index**: Container for multiple sitemaps
- **Nested Sitemaps**: Automatically follows sitemap references

## Use Cases

### 1. Content Auditing
```
Input: "example.com"
Use: Get all pages for content inventory
```

### 2. Competitive Research
```
Input: "competitor.com", keywords: "pricing,product"
Use: Find competitor's product and pricing pages
```

### 3. Blog Analysis
```
Input: "company.com", keywords: "blog,article,post"
Use: Extract all blog posts for content analysis
```

### 4. SEO Analysis
```
Input: "website.com"
Use: Get complete site structure for SEO audit
```

### 5. Job Board Scraping
```
Input: "company.com", keywords: "careers,jobs", exact_match: true
Use: Find career pages only
```

## Examples

### Basic Examples

#### Example 1: Get All URLs
```json
// Request
{
  "domain": "example.com"
}

// Response
{
  "domain": "https://example.com",
  "sitemap_urls": [
    "https://example.com/sitemap.xml"
  ],
  "total_urls": 50,
  "filtered_urls": 0,
  "urls": [
    "https://example.com/",
    "https://example.com/about",
    "https://example.com/contact",
    "https://example.com/pricing",
    "https://example.com/blog/post-1",
    "..."
  ]
}
```

#### Example 2: Filter by Keywords
```json
// Request
{
  "domain": "https://example.com",
  "keywords": "pricing,blog"
}

// Response
{
  "domain": "https://example.com",
  "sitemap_urls": [
    "https://example.com/sitemap.xml"
  ],
  "total_urls": 50,
  "filtered_urls": 12,
  "urls": [
    "https://example.com/pricing",
    "https://example.com/pricing/plans",
    "https://example.com/blog/post-1",
    "https://example.com/blog/post-2",
    "..."
  ]
}
```

#### Example 3: Exact Match
```json
// Request
{
  "domain": "example.com",
  "keywords": "pricing",
  "exact_match": true
}

// Response
{
  "domain": "https://example.com",
  "sitemap_urls": [
    "https://example.com/sitemap.xml"
  ],
  "total_urls": 50,
  "filtered_urls": 2,
  "urls": [
    "https://example.com/pricing",
    "https://example.com/en/pricing"
  ]
}
// Note: Does NOT include /pricing/plans or /solutions/pricing-calculator
```

#### Example 4: Multiple Keywords
```json
// Request
{
  "domain": "company.com",
  "keywords": "blog,news,press"
}

// Response
{
  "domain": "https://company.com",
  "sitemap_urls": [
    "https://company.com/sitemap-pages.xml",
    "https://company.com/sitemap-posts.xml"
  ],
  "total_urls": 200,
  "filtered_urls": 45,
  "urls": [
    "https://company.com/blog",
    "https://company.com/blog/article-1",
    "https://company.com/news",
    "https://company.com/press",
    "..."
  ]
}
```

#### Example 5: Domain Without Protocol
```json
// Request
{
  "domain": "example.com"
}

// Response
{
  "domain": "https://example.com",
  "sitemap_urls": [
    "https://example.com/sitemap.xml"
  ],
  "total_urls": 30,
  "filtered_urls": 0,
  "urls": ["..."]
}
```

#### Example 6: Domain with www
```json
// Request
{
  "domain": "www.example.com"
}

// Response
{
  "domain": "https://www.example.com",
  "sitemap_urls": [
    "https://www.example.com/sitemap.xml"
  ],
  "total_urls": 30,
  "filtered_urls": 0,
  "urls": ["..."]
}
```

### Advanced Examples

#### Example 7: Sitemap Index (Multiple Sitemaps)
```json
// Request
{
  "domain": "large-site.com"
}

// Response
{
  "domain": "https://large-site.com",
  "sitemap_urls": [
    "https://large-site.com/sitemap-index.xml",
    "https://large-site.com/sitemap-pages.xml",
    "https://large-site.com/sitemap-posts.xml",
    "https://large-site.com/sitemap-products.xml"
  ],
  "total_urls": 5000,
  "filtered_urls": 0,
  "urls": ["..."]
}
```

#### Example 8: Sitemap from robots.txt
```json
// Request
{
  "domain": "example.org"
}

// Response
{
  "domain": "https://example.org",
  "sitemap_urls": [
    "https://example.org/sitemap_index.xml"
  ],
  "total_urls": 100,
  "filtered_urls": 0,
  "urls": ["..."]
}
```

#### Example 9: Filter with Exact Match
```json
// Request
{
  "domain": "company.com",
  "keywords": "careers,jobs",
  "exact_match": true
}

// Response
{
  "domain": "https://company.com",
  "sitemap_urls": [
    "https://company.com/sitemap.xml"
  ],
  "total_urls": 75,
  "filtered_urls": 3,
  "urls": [
    "https://company.com/careers",
    "https://company.com/jobs",
    "https://company.com/en/careers"
  ]
}
// Note: Does NOT include /careers/engineering or /jobs/apply
```

## Edge Cases & Validations

### 1. Missing Domain
```json
// Request
{
  "keywords": "pricing"
}

// Response: 400 Bad Request
{
  "message": "domain is required"
}
```

### 2. Invalid Domain
```json
// Request
{
  "domain": "not-a-valid-domain"
}

// Response: 400 Bad Request
{
  "message": "invalid domain format"
}
```

### 3. No Sitemap Found
```json
// Request
{
  "domain": "example.com"
}

// Response: 404 Not Found
{
  "message": "no sitemap found for domain"
}
```

### 4. Empty Sitemap
```json
// Request
{
  "domain": "example.com"
}

// Response: 200 OK
{
  "domain": "https://example.com",
  "sitemap_urls": [
    "https://example.com/sitemap.xml"
  ],
  "total_urls": 0,
  "filtered_urls": 0,
  "urls": []
}
```

### 5. Invalid Sitemap XML
```json
// Request
{
  "domain": "example.com"
}

// Response: 400 Bad Request
{
  "message": "failed to parse sitemap: invalid XML"
}
```

### 6. No Matches for Keywords
```json
// Request
{
  "domain": "example.com",
  "keywords": "nonexistent"
}

// Response: 200 OK
{
  "domain": "https://example.com",
  "sitemap_urls": [
    "https://example.com/sitemap.xml"
  ],
  "total_urls": 50,
  "filtered_urls": 0,
  "urls": []
}
```

### 7. Large Sitemap (10,000+ URLs)
```json
// Request
{
  "domain": "very-large-site.com"
}

// Response: 200 OK (with limit applied)
{
  "domain": "https://very-large-site.com",
  "sitemap_urls": [
    "https://very-large-site.com/sitemap-index.xml"
  ],
  "total_urls": 50000,
  "filtered_urls": 0,
  "urls": ["... first 10000 URLs ..."]
}
```

### 8. Timeout Fetching Sitemap
```json
// Request
{
  "domain": "slow-site.com"
}

// Response: 408 Request Timeout
{
  "message": "timeout fetching sitemap"
}
```

### 9. HTTP vs HTTPS
```json
// Request
{
  "domain": "http://example.com"
}

// Response: 200 OK
{
  "domain": "http://example.com",
  "sitemap_urls": [
    "http://example.com/sitemap.xml"
  ],
  "total_urls": 30,
  "filtered_urls": 0,
  "urls": ["..."]
}
```

## Validation Rules

The function implements the following validation rules:

1. **Required Domain**: The `domain` field must be present
2. **Valid Domain Format**: Must be a valid URL or domain name
3. **Protocol Handling**: Defaults to HTTPS if no protocol specified
4. **Max URLs**: Returns maximum 10,000 URLs to prevent memory issues
5. **Timeout**: 30-second timeout for fetching sitemaps
6. **Keywords Format**: Comma-separated string (whitespace trimmed)
7. **Exact Match**: Boolean flag (defaults to false)

## Implementation Details

### Sitemap Discovery Algorithm
1. Try to fetch `/robots.txt`
2. Parse robots.txt for `Sitemap:` directives
3. If no sitemaps in robots.txt, try common locations
4. For each sitemap found:
   - Fetch and parse XML
   - If sitemap index, recursively fetch referenced sitemaps
   - Extract all `<loc>` elements
5. Deduplicate URLs
6. Apply keyword filtering if specified
7. Return results

### URL Filtering Logic

**Without Exact Match** (`exact_match=false`):
- Keyword matches anywhere in URL path
- Example: keyword "blog" matches:
  - `/blog`
  - `/en/blog`
  - `/blog/post-1`
  - `/about/blog-info`

**With Exact Match** (`exact_match=true`):
- Keyword matches only the last path segment
- Example: keyword "blog" matches:
  - `/blog`
  - `/en/blog`
- Does NOT match:
  - `/blog/post-1`
  - `/about/blog-info`

### XML Parsing
- Uses Go's `encoding/xml` package
- Supports standard sitemap protocol
- Handles both regular sitemaps and sitemap indexes
- Gracefully handles malformed XML with error reporting

## Error Handling

| Error Case | HTTP Status | Error Message |
|------------|-------------|---------------|
| Missing domain | 400 | "domain is required" |
| Invalid domain | 400 | "invalid domain format" |
| No sitemap found | 404 | "no sitemap found for domain" |
| Invalid XML | 400 | "failed to parse sitemap: invalid XML" |
| Timeout | 408 | "timeout fetching sitemap" |
| Network error | 500 | "failed to fetch sitemap: [error]" |

## Performance Considerations

- **Max URLs**: Limited to 10,000 URLs per response
- **Timeout**: 30-second timeout for HTTP requests
- **Memory**: Efficient XML streaming parser for large sitemaps
- **Concurrency**: Single-threaded sitemap fetching to avoid overwhelming target servers
- **Caching**: Consider caching sitemap results (not implemented in v1)

## Security Considerations

- **SSRF Protection**: Only fetches from publicly accessible HTTP/HTTPS URLs
- **No Authentication**: Does not send authentication headers
- **Respectful Crawling**: Uses appropriate User-Agent
- **Rate Limiting**: Single request per domain (no aggressive crawling)
- **Timeout Protection**: Prevents hanging on slow/unresponsive servers

## Limitations

1. **Public Sitemaps Only**: Only works with publicly accessible sitemaps
2. **XML Format**: Only supports XML sitemaps (not text or RSS formats)
3. **Size Limit**: Maximum 10,000 URLs returned
4. **No Authentication**: Cannot access authenticated sitemaps
5. **No JavaScript**: Cannot handle dynamically generated sitemaps
6. **Single Domain**: Processes one domain per request

## Notes

- This function is stateless and does not cache results
- Makes external HTTP requests to fetch sitemaps
- Function is safe for concurrent use
- Follows sitemap protocol standards (sitemaps.org)
- Respects robots.txt sitemap declarations

## Related Functions

- **Clean Domain**: Cleans and validates domain URLs
- **Encode URI Components**: Encodes strings for URLs
- **Count Occurrences**: Counts frequency of items
- **Predict Gender**: Predicts gender from names

## Version History

- **v1.0.0** (2025-12-27): Initial implementation
  - Basic sitemap discovery and parsing
  - Keyword filtering with exact match
  - Sitemap index support
  - robots.txt parsing
  - Comprehensive error handling
