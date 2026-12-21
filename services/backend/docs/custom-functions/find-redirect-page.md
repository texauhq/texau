# Find Redirect Page

## Overview
Follows HTTP redirects to discover the final destination URL when given a link that may contain one or more redirects. Particularly useful for resolving shortened URLs (bit.ly, tinyurl.com), tracking links, and multi-step redirect chains.

## Endpoint
```
POST /api/v1/custom-functions/find-redirect-page
```

## Request Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `link` | string | Yes | URL to resolve (max 2048 characters). Must be a valid URL with proper domain. |

## Response

| Field | Type | Description |
|-------|------|-------------|
| `original_link` | string | The original input URL provided in the request |
| `redirect_link` | string | The final destination URL after following all redirects |
| `redirect_chain` | array[string] | Complete chain of URLs from original to final destination |
| `redirect_count` | integer | Number of redirects followed (0 if no redirects) |
| `final_status_code` | integer | HTTP status code of the final destination (200, 301, 302, etc.) |
| `is_redirected` | boolean | Whether the URL was redirected (true if redirect_count > 0) |
| `resolved_successfully` | boolean | Whether the redirect chain was successfully resolved |

## Functionality

### Redirect Following
- **HEAD Request**: Uses HTTP HEAD request by default to avoid downloading full page content
- **GET Fallback**: Falls back to GET request if HEAD fails
- **Max Redirects**: Follows up to 10 redirects to prevent infinite loops
- **30-Second Timeout**: Requests timeout after 30 seconds
- **Chain Tracking**: Records every URL in the redirect chain

### HTTP Methods
- **Primary**: HEAD request (lightweight, doesn't download body)
- **Fallback**: GET request (if HEAD not supported)
- **Redirect Types**: Handles 301 (permanent), 302 (temporary), 303, 307, 308 redirects

### URL Handling
- **Scheme Auto-Add**: Automatically adds "https://" if scheme is missing
- **URL Validation**: Validates URL format before making requests
- **Trailing Slashes**: Preserves URL structure as returned by server
- **Query Parameters**: Maintains query parameters through redirect chain

### Error Handling
- **DNS Failures**: Returns `resolved_successfully: false`
- **Connection Errors**: Returns gracefully with original URL
- **Too Many Redirects**: Returns successfully with available redirect chain
- **Timeout**: Returns gracefully after 30 seconds
- **Invalid URLs**: Returns validation error

## Edge Cases and Validations

### Input Validation
- **Empty link**: Returns error "link cannot be empty or only whitespace"
- **Whitespace only**: Trimmed and rejected as empty
- **Invalid URL**: Returns error "invalid URL format"
- **No scheme**: Automatically adds "https://" prefix
- **IP addresses**: Blocked by `is_valid_url` validator (same as Clean Domain)
- **Localhost**: Blocked by `is_valid_url` validator
- **Maximum length**: 2048 characters

### Redirect Limits
- **Max 10 redirects**: Prevents infinite redirect loops
- **Circular redirects**: Stopped after 10 iterations
- **Meta refresh**: Not followed (only HTTP-level redirects)
- **JavaScript redirects**: Not followed (only HTTP headers)

### Network Errors
When network errors occur:
- `resolved_successfully` = false
- `redirect_link` = original link
- `redirect_chain` = [original link]
- `redirect_count` = 0
- `is_redirected` = false
- `final_status_code` = 0

### Too Many Redirects
When hitting the 10-redirect limit:
- `resolved_successfully` = true
- `redirect_link` = last URL in chain
- `redirect_chain` = all URLs encountered
- `redirect_count` = number of redirects
- `is_redirected` = true
- `final_status_code` = 0

### No Redirects
When URL doesn't redirect:
- `redirect_link` = same as original (or with scheme added)
- `redirect_chain` = [original URL, final URL] (may differ if scheme was added)
- `redirect_count` = 0 or 1 (depending on scheme normalization)
- `is_redirected` = false or true
- `final_status_code` = 200 (typically)

## Examples

### Example 1: Shortened URL (bit.ly)
**Request:**
```json
{
  "link": "https://bit.ly/3example"
}
```

**Response:**
```json
{
  "original_link": "https://bit.ly/3example",
  "redirect_link": "https://www.example.com/full-article-url",
  "redirect_chain": [
    "https://bit.ly/3example",
    "https://www.example.com/full-article-url"
  ],
  "redirect_count": 1,
  "final_status_code": 200,
  "is_redirected": true,
  "resolved_successfully": true
}
```

### Example 2: Multiple redirects (marketing link)
**Request:**
```json
{
  "link": "https://click.email-provider.com/track?id=12345"
}
```

**Response:**
```json
{
  "original_link": "https://click.email-provider.com/track?id=12345",
  "redirect_link": "https://www.destination-site.com/landing-page",
  "redirect_chain": [
    "https://click.email-provider.com/track?id=12345",
    "https://tracking.intermediate.com/redirect",
    "https://www.destination-site.com/landing-page"
  ],
  "redirect_count": 2,
  "final_status_code": 200,
  "is_redirected": true,
  "resolved_successfully": true
}
```

### Example 3: No redirects (direct URL)
**Request:**
```json
{
  "link": "https://www.example.com/page"
}
```

**Response:**
```json
{
  "original_link": "https://www.example.com/page",
  "redirect_link": "https://www.example.com/page",
  "redirect_chain": [
    "https://www.example.com/page"
  ],
  "redirect_count": 0,
  "final_status_code": 200,
  "is_redirected": false,
  "resolved_successfully": true
}
```

### Example 4: URL without scheme (auto-added)
**Request:**
```json
{
  "link": "www.example.com"
}
```

**Response:**
```json
{
  "original_link": "www.example.com",
  "redirect_link": "https://www.example.com/",
  "redirect_chain": [
    "https://www.example.com",
    "https://www.example.com/"
  ],
  "redirect_count": 1,
  "final_status_code": 200,
  "is_redirected": true,
  "resolved_successfully": true
}
```

### Example 5: HTTP to HTTPS redirect
**Request:**
```json
{
  "link": "http://www.example.com"
}
```

**Response:**
```json
{
  "original_link": "http://www.example.com",
  "redirect_link": "https://www.example.com/",
  "redirect_chain": [
    "http://www.example.com",
    "https://www.example.com/"
  ],
  "redirect_count": 1,
  "final_status_code": 200,
  "is_redirected": true,
  "resolved_successfully": true
}
```

### Example 6: Invalid/unreachable URL
**Request:**
```json
{
  "link": "https://this-domain-does-not-exist-12345.com"
}
```

**Response:**
```json
{
  "original_link": "https://this-domain-does-not-exist-12345.com",
  "redirect_link": "https://this-domain-does-not-exist-12345.com",
  "redirect_chain": [
    "https://this-domain-does-not-exist-12345.com"
  ],
  "redirect_count": 0,
  "final_status_code": 0,
  "is_redirected": false,
  "resolved_successfully": false
}
```

### Example 7: Too many redirects (redirect loop)
**Request:**
```json
{
  "link": "https://circular-redirect.example.com"
}
```

**Response:**
```json
{
  "original_link": "https://circular-redirect.example.com",
  "redirect_link": "https://redirect-10.example.com",
  "redirect_chain": [
    "https://circular-redirect.example.com",
    "https://redirect-1.example.com",
    "https://redirect-2.example.com",
    "https://redirect-3.example.com",
    "https://redirect-4.example.com",
    "https://redirect-5.example.com",
    "https://redirect-6.example.com",
    "https://redirect-7.example.com",
    "https://redirect-8.example.com",
    "https://redirect-9.example.com",
    "https://redirect-10.example.com"
  ],
  "redirect_count": 10,
  "final_status_code": 0,
  "is_redirected": true,
  "resolved_successfully": true
}
```

### Example 8: URL with query parameters
**Request:**
```json
{
  "link": "https://short.url/abc?utm_source=email&utm_campaign=promo"
}
```

**Response:**
```json
{
  "original_link": "https://short.url/abc?utm_source=email&utm_campaign=promo",
  "redirect_link": "https://www.destination.com/product?id=123&utm_source=email&utm_campaign=promo",
  "redirect_chain": [
    "https://short.url/abc?utm_source=email&utm_campaign=promo",
    "https://www.destination.com/product?id=123&utm_source=email&utm_campaign=promo"
  ],
  "redirect_count": 1,
  "final_status_code": 200,
  "is_redirected": true,
  "resolved_successfully": true
}
```

### Example 9: URL with trailing slash normalization
**Request:**
```json
{
  "link": "https://www.example.com/page"
}
```

**Response:**
```json
{
  "original_link": "https://www.example.com/page",
  "redirect_link": "https://www.example.com/page/",
  "redirect_chain": [
    "https://www.example.com/page",
    "https://www.example.com/page/"
  ],
  "redirect_count": 1,
  "final_status_code": 200,
  "is_redirected": true,
  "resolved_successfully": true
}
```

### Example 10: Shortened URL with fragment
**Request:**
```json
{
  "link": "https://tinyurl.com/example#section"
}
```

**Response:**
```json
{
  "original_link": "https://tinyurl.com/example#section",
  "redirect_link": "https://www.example.com/full-page#section",
  "redirect_chain": [
    "https://tinyurl.com/example#section",
    "https://www.example.com/full-page#section"
  ],
  "redirect_count": 1,
  "final_status_code": 200,
  "is_redirected": true,
  "resolved_successfully": true
}
```

## Use Cases

1. **Link Analysis**: Discover where shortened or obfuscated links actually lead
2. **Marketing Attribution**: Track complete redirect chains for marketing links
3. **Security**: Identify malicious redirects before clicking
4. **Data Enrichment**: Resolve shortened URLs in datasets to full URLs
5. **SEO Analysis**: Check redirect chains for optimization
6. **Link Validation**: Verify links resolve to expected destinations
7. **Compliance**: Ensure affiliate/tracking links lead to authorized sites
8. **Analytics**: Map URL shortener usage to final destinations
9. **Content Moderation**: Check if short links violate policies
10. **Archival**: Store final destinations of time-limited shortened URLs

## Performance Considerations

- **Request Type**: HEAD requests are faster than GET (no body download)
- **Timeout**: 30-second timeout per request
- **Redirect Limit**: Maximum 10 redirects prevents infinite loops
- **Network Latency**: Performance depends on server response times
- **DNS Lookups**: Each redirect may require new DNS lookup
- **Connection Reuse**: Go's HTTP client reuses connections when possible

## Common URL Shorteners Supported

- **bit.ly** - One of the most popular URL shorteners
- **tinyurl.com** - Classic URL shortener
- **goo.gl** - Google URL shortener (deprecated but still resolves)
- **ow.ly** - Hootsuite's URL shortener
- **buff.ly** - Buffer's URL shortener
- **t.co** - Twitter's URL shortener
- **amzn.to** - Amazon's short links
- **youtu.be** - YouTube's short links
- **Custom domains** - Any domain implementing HTTP redirects

## Error Responses

### 400 Bad Request - Empty Link
```json
{
  "message": "Key: 'FindRedirectPageRequest.Link' Error:Field validation for 'Link' failed on the 'required' tag"
}
```

### 400 Bad Request - Whitespace Only
```json
{
  "message": "link cannot be empty or only whitespace"
}
```

### 400 Bad Request - Invalid URL
```json
{
  "message": "invalid URL format: parse \"not-a-valid-url\": invalid URI for request"
}
```

### 400 Bad Request - IP Address (blocked)
```json
{
  "message": "URL must be a valid URL with a valid domain name. IP addresses and localhost are not allowed."
}
```

### 400 Bad Request - URL Too Long
```json
{
  "message": "Key: 'FindRedirectPageRequest.Link' Error:Field validation for 'Link' failed on the 'max' tag"
}
```

### Graceful Failure - Network Error (200 OK)
When URL is unreachable, returns 200 OK with:
```json
{
  "resolved_successfully": false,
  "redirect_link": "<original URL>",
  ...
}
```

## Best Practices

1. **Check Success Flag**: Always check `resolved_successfully` before using results
2. **Inspect Chain**: Use `redirect_chain` to verify redirect path is expected
3. **Monitor Count**: High `redirect_count` may indicate suspicious behavior
4. **Validate Destination**: Verify `redirect_link` domain is trusted
5. **Handle Failures**: Have fallback logic for `resolved_successfully: false`
6. **Rate Limiting**: Don't overwhelm external servers with rapid requests
7. **Cache Results**: Cache resolved URLs to reduce redundant requests
8. **Security Checks**: Verify final destination isn't on blocklist
9. **Timeout Handling**: 30-second timeout may not be enough for slow servers
10. **Log Chain**: Store `redirect_chain` for audit/debugging purposes

## Security Considerations

### Phishing Protection
- **Check Final Domain**: Verify `redirect_link` domain before trusting
- **Multiple Redirects**: Long chains may indicate obfuscation attempts
- **Domain Mismatch**: Be suspicious if final domain differs significantly from shortened domain's brand

### Privacy
- **Tracking Parameters**: Redirect chains may include tracking parameters
- **IP Exposure**: Making requests reveals your server's IP to all domains in chain
- **User Agent**: HTTP requests include server's user agent string

### Malware Protection
- **Don't Auto-Follow**: Don't automatically visit `redirect_link` without validation
- **Blocklist Check**: Check final URL against malware/phishing databases
- **HTTPS Enforcement**: Prefer HTTPS final destinations

## Technical Details

### Implementation
- **Language**: Go (Golang)
- **HTTP Client**: Standard library `net/http`
- **Timeout**: 30 seconds
- **Redirect Policy**: Custom `CheckRedirect` function
- **Request Method**: HEAD (with GET fallback)

### HTTP Status Codes
- **200 OK**: Final destination reached
- **301 Moved Permanently**: Permanent redirect
- **302 Found**: Temporary redirect
- **303 See Other**: Redirect to different resource
- **307 Temporary Redirect**: Temporary redirect (preserves method)
- **308 Permanent Redirect**: Permanent redirect (preserves method)

### Limitations
1. **JavaScript Redirects**: Not followed (only HTTP-level)
2. **Meta Refresh**: HTML meta refresh tags not followed
3. **Client-Side Redirects**: Window.location redirects not detected
4. **Frame/Iframe**: Content in frames not analyzed
5. **Shortened URLs with Auth**: May fail if login required
6. **Rate Limits**: Some shorteners may rate-limit our requests
7. **CAPTCHA**: Cannot bypass CAPTCHA-protected redirects
8. **GeoIP Redirects**: May see different destination than end users

## Related Functions

- **Clean Domain**: Validate and extract domain names
- **Find Sitemap URLs**: Discover sitemap locations
- **Extract URLs and Emails**: Extract links from text
- **Identify Email Type**: Classify email addresses

## Changelog

### Version 1.0.0
- Initial implementation
- Support for HTTP/HTTPS redirects
- HEAD request with GET fallback
- Maximum 10 redirects
- 30-second timeout
- Complete redirect chain tracking
- Graceful error handling
