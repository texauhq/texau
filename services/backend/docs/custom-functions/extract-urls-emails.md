# Extract URLs and Emails from Text

## Overview
Extracts URLs and email addresses from text input, enabling efficient identification and isolation of web links and email addresses embedded within larger bodies of text. Useful for processing scraped content, documents, or any text containing contact information.

## Endpoint
```
POST /api/v1/custom-functions/extract-urls-emails
```

## Request Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `text` | string | Yes | Body of text to extract URLs and emails from (max 10MB) |

## Response

| Field | Type | Description |
|-------|------|-------------|
| `urls` | array | List of unique URLs found in text |
| `emails` | array | List of unique email addresses found (lowercase) |
| `url_count` | integer | Number of URLs extracted |
| `email_count` | integer | Number of emails extracted |
| `total_count` | integer | Combined count of URLs and emails |
| `urls_and_emails` | array | Combined deduplicated list of all URLs and emails |
| `urls_string` | string | Comma-separated string of all URLs (for easier workflow consumption) |
| `emails_string` | string | Comma-separated string of all emails (for easier workflow consumption) |

## Functionality

### URL Extraction
- **Protocols**: Detects `http://`, `https://`, `ftp://`, and protocol-less URLs
- **Formats**: Matches `www.example.com`, `example.com/path`, `https://example.com`
- **Validation**: Ensures valid TLD (at least 2 chars), domain structure
- **Email Filtering**: Automatically excludes emails from URL results (no @ symbols in URLs)
- **Deduplication**: Case-insensitive deduplication
- **Preservation**: Returns URLs with original casing

### Email Extraction
- **RFC 5322 Compliant**: Uses robust email regex pattern
- **Validation**: Verifies username, @ symbol, domain with TLD
- **Normalization**: Returns emails in lowercase
- **Deduplication**: Case-insensitive deduplication
- **Format Check**: Validates TLD length (min 2 chars)

## Edge Cases and Validations

### Input Validation
- **Empty text**: Returns error "text cannot be empty or only whitespace"
- **Whitespace only**: Trimmed and validated
- **Maximum size**: 10MB (10,485,760 characters)
- **Special characters**: Handled correctly in regex patterns

### URL Validation
- **Minimum length**: Must be at least 3 chars after trimming special chars
- **TLD requirement**: Must have valid 2+ character TLD
- **Dot requirement**: Must contain at least one dot
- **Invalid patterns**: Filters out strings like `...`, `.-_`
- **Query params**: Preserved in extracted URLs
- **Fragments**: Preserved (e.g., `#section`)

### Email Validation
- **@ symbol**: Must have exactly one @
- **Domain structure**: Must have dot after @
- **TLD length**: Minimum 2 characters
- **Username**: Must not be empty
- **Domain**: Must not be empty

### Security Validations
The function includes comprehensive security filtering to protect against malicious content:

#### Blocked URL Schemes (13+ dangerous protocols)
- **Script execution**: `javascript:`, `data:`, `vbscript:`, `x-script:`
- **File access**: `file:`, `jar:`, `blob:`, `res:`
- **Browser internals**: `about:`, `view-source:`, `wyciwyg:`
- **Archive formats**: `ms-its:`, `mhtml:`

#### Script Injection Detection
Automatically filters URLs containing:
- **HTML/JavaScript**: `<script`, `onerror=`, `onload=`, `onclick=`, etc.
- **JavaScript functions**: `eval(`, `alert(`, `confirm(`, `prompt(`, `expression(`
- **URL encoded scripts**: `%3cscript`, `%3e` (encoded `<script>`)
- **HTML entities**: `&#` (potential obfuscation)

#### Phishing and Malicious Patterns
- **Localhost/loopback**: Blocks `localhost`, `127.0.0.1`, `0.0.0.0`, `::1`
- **IP addresses**: Rejects IPv4 addresses (e.g., `192.168.1.1`) often used in phishing
- **Punycode domains**: Filters `xn--` (Unicode/IDN homograph attacks)

#### Obfuscation Detection
- **Excessive encoding**: Rejects URLs with >10 percent-encoded characters
- **Double encoding**: Blocks `%25` (encoded percent sign)
- **Null bytes**: Filters `\x00` or `%00` (path traversal attempts)

**Note**: Malicious URLs are silently filtered and not included in results. No error is returned; they are simply excluded from the extracted list.

### Deduplication
- **URLs**: Case-insensitive (stores original casing)
- **Emails**: Case-insensitive (returns lowercase)
- **Combined list**: No duplicates between URLs and emails

## Examples

### Example 1: Extract from webpage content
**Request:**
```json
{
  "text": "Visit our website at https://example.com or contact us at info@example.com for more information. You can also check out www.sample.org"
}
```

**Response:**
```json
{
  "urls": ["https://example.com", "www.sample.org"],
  "emails": ["info@example.com"],
  "url_count": 2,
  "email_count": 1,
  "total_count": 3,
  "urls_and_emails": ["https://example.com", "www.sample.org", "info@example.com"],
  "urls_string": "https://example.com, www.sample.org",
  "emails_string": "info@example.com"
}
```

### Example 2: Multiple emails
**Request:**
```json
{
  "text": "Contact: john@company.com, jane@company.com, support@example.org"
}
```

**Response:**
```json
{
  "urls": [],
  "emails": ["john@company.com", "jane@company.com", "support@example.org"],
  "url_count": 0,
  "email_count": 3,
  "total_count": 3,
  "urls_and_emails": ["john@company.com", "jane@company.com", "support@example.org"],
  "urls_string": "",
  "emails_string": "john@company.com, jane@company.com, support@example.org"
}
```

### Example 3: Mixed protocols
**Request:**
```json
{
  "text": "Resources: http://docs.example.com, https://api.example.com, ftp://files.example.com"
}
```

**Response:**
```json
{
  "urls": ["http://docs.example.com", "https://api.example.com", "ftp://files.example.com"],
  "emails": [],
  "url_count": 3,
  "email_count": 0,
  "total_count": 3,
  "urls_and_emails": ["http://docs.example.com", "https://api.example.com", "ftp://files.example.com"]
}
```

### Example 4: Duplicates (case insensitive)
**Request:**
```json
{
  "text": "Email John@Example.com or john@example.com. Visit Example.com or example.com"
}
```

**Response:**
```json
{
  "urls": ["Example.com"],
  "emails": ["john@example.com"],
  "url_count": 1,
  "email_count": 1,
  "total_count": 2,
  "urls_and_emails": ["Example.com", "john@example.com"]
}
```

### Example 5: URLs with paths and query params
**Request:**
```json
{
  "text": "Check https://example.com/path/to/page?id=123&ref=home#section"
}
```

**Response:**
```json
{
  "urls": ["https://example.com/path/to/page?id=123&ref=home#section"],
  "emails": [],
  "url_count": 1,
  "email_count": 0,
  "total_count": 1,
  "urls_and_emails": ["https://example.com/path/to/page?id=123&ref=home#section"]
}
```

### Example 6: No matches
**Request:**
```json
{
  "text": "This is just plain text with no URLs or emails."
}
```

**Response:**
```json
{
  "urls": [],
  "emails": [],
  "url_count": 0,
  "email_count": 0,
  "total_count": 0,
  "urls_and_emails": []
}
```

### Example 7: International domains
**Request:**
```json
{
  "text": "Visit café.fr or contact info@münchen.de"
}
```

**Response:**
```json
{
  "urls": ["café.fr"],
  "emails": ["info@münchen.de"],
  "url_count": 1,
  "email_count": 1,
  "total_count": 2,
  "urls_and_emails": ["café.fr", "info@münchen.de"]
}
```

## Use Cases

1. **Web Scraping**: Extract contact information from scraped web pages
2. **Document Processing**: Find URLs and emails in PDF or text documents
3. **Lead Generation**: Collect contact information from various sources
4. **Data Enrichment**: Extract structured data from unstructured text
5. **Content Analysis**: Identify references and citations in articles
6. **Email Marketing**: Build email lists from collected content
7. **Research**: Gather resources and references from research materials

## Performance Considerations

- **Maximum Input**: 10MB of text
- **Regex Performance**: Optimized patterns for large text processing
- **Memory Usage**: O(n) where n is number of matches
- **Deduplication**: Hash-based for O(1) lookup
- **Large Documents**: Handles multi-page documents efficiently

## Error Responses

### 400 Bad Request - Empty Text
```json
{
  "message": "Key: 'ExtractURLsEmailsRequest.Text' Error:Field validation for 'Text' failed on the 'required' tag"
}
```

### 400 Bad Request - Whitespace Only
```json
{
  "message": "text cannot be empty or only whitespace"
}
```

### 400 Bad Request - Text Too Large
```json
{
  "message": "Key: 'ExtractURLsEmailsRequest.Text' Error:Field validation for 'Text' failed on the 'max' tag"
}
```

## Best Practices

1. **Text Preprocessing**: Clean HTML tags before extraction if needed
2. **Validation**: Verify extracted emails/URLs for critical use cases
3. **Deduplication**: Function already handles this automatically
4. **Large Files**: Consider chunking very large documents
5. **False Positives**: Review extracted data for edge cases
6. **Privacy**: Handle extracted emails according to privacy regulations

## Technical Details

### URL Regex Pattern
```
(?i)\b(?:(?:https?|ftp):\/\/)?(?:www\.)?[-a-zA-Z0-9@:%._\+~#=]{1,256}\.[a-zA-Z0-9()]{1,6}\b(?:[-a-zA-Z0-9()@:%_\+.~#?&\/=]*)
```

### Email Regex Pattern (RFC 5322 Simplified)
```
\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Z|a-z]{2,}\b
```

## Related Functions

- **Identify Email Type**: Classify extracted emails by type
- **Clean Domain**: Validate extracted URLs
- **Normalize and Deduplicate List**: Further process extracted lists
