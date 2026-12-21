# Encode URI Components

## Overview

The **Encode URI Components** custom function encodes a string to be safely used as a URI component by converting special characters into percent-encoded format (RFC 3986 compliant).

## Purpose

URI component encoding (URL encoding) is essential when you need to include user data, search queries, or special characters as part of a URL. URLs can only contain certain characters from the ASCII character set. This function ensures that any string can be safely transmitted in URLs.

## API Specification

### Endpoint
```
POST /api/v1/custom-functions/encode-uri-components
```

### Authentication
No authentication required (public endpoint)

### Request Body

```json
{
  "value": "string (required, max 1MB)"
}
```

**Parameters:**
- `value` (string, required): The string to be URI-encoded
  - Must not be empty
  - Maximum length: 1,048,576 bytes (1MB)
  - Whitespace will be trimmed before processing
  - Cannot be only whitespace

### Response Body

**Success (200 OK):**
```json
{
  "original_value": "hello world!",
  "encoded_value": "hello%20world%21"
}
```

**Error (400 Bad Request):**
```json
{
  "message": "value is required"
}
```

```json
{
  "message": "value cannot be empty or only whitespace"
}
```

```json
{
  "message": "value exceeds maximum length of 1MB"
}
```

## Encoding Rules

### Characters That Get Encoded

According to RFC 3986, the following characters are encoded:

| Character | Name | Encoded As | Reason |
|-----------|------|------------|--------|
| ` ` (space) | Space | `%20` | Not allowed in URLs |
| `!` | Exclamation | `%21` | Reserved character |
| `#` | Hash | `%23` | Fragment identifier |
| `$` | Dollar | `%24` | Reserved character |
| `%` | Percent | `%25` | Escape character |
| `&` | Ampersand | `%26` | Query parameter separator |
| `'` | Apostrophe | `%27` | Reserved character |
| `(` `)` | Parentheses | `%28` `%29` | Reserved characters |
| `*` | Asterisk | `%2A` | Reserved character |
| `+` | Plus | `%2B` | Alternative space encoding |
| `,` | Comma | `%2C` | Reserved character |
| `/` | Slash | `%2F` | Path separator |
| `:` | Colon | `%3A` | Scheme/port separator |
| `;` | Semicolon | `%3B` | Reserved character |
| `=` | Equals | `%3D` | Key-value separator |
| `?` | Question mark | `%3F` | Query string delimiter |
| `@` | At sign | `%40` | User info separator |
| `[` `]` | Brackets | `%5B` `%5D` | IPv6 addresses |
| `\` | Backslash | `%5C` | Unsafe character |
| `^` | Caret | `%5E` | Unsafe character |
| `` ` `` | Backtick | `%60` | Unsafe character |
| `{` `}` | Braces | `%7B` `%7D` | Unsafe characters |
| `|` | Pipe | `%7C` | Unsafe character |

### Characters That DON'T Get Encoded (Unreserved Characters)

According to RFC 3986, these characters are safe and remain unchanged:

| Character Set | Description |
|--------------|-------------|
| `A-Z` `a-z` | Uppercase and lowercase letters |
| `0-9` | Digits |
| `-` | Hyphen |
| `_` | Underscore |
| `.` | Period/dot |
| `~` | Tilde |

### Unicode & Multi-byte Characters

Non-ASCII characters (accented letters, emojis, Chinese, Arabic, etc.) are encoded as their UTF-8 byte sequences:

- `é` → `%C3%A9`
- `你` → `%E4%BD%A0`
- `👋` → `%F0%9F%91%8B`

## Use Cases

### 1. Building API URLs with Query Parameters
```
Input: "hello world"
Use: https://api.example.com/search?q=hello%20world
```

### 2. Encoding Email Addresses
```
Input: "user@example.com"
Use: https://example.com/api?email=user%40example.com
```

### 3. OAuth Redirect URLs
```
Input: "https://myapp.com/callback?token=abc123"
Use: redirect_uri=https%3A%2F%2Fmyapp.com%2Fcallback%3Ftoken%3Dabc123
```

### 4. Social Media Sharing
```
Input: "Check out this amazing article!"
Use: https://twitter.com/share?text=Check%20out%20this%20amazing%20article%21
```

### 5. Encoding Complex Query Strings
```
Input: "name=John Doe&email=john@example.com"
Output: "name%3DJohn%20Doe%26email%3Djohn%40example.com"
```

## Examples

### Basic Examples

| Input | Output | Description |
|-------|--------|-------------|
| `hello` | `hello` | No special characters |
| `hello world` | `hello%20world` | Space encoded |
| `user@example.com` | `user%40example.com` | @ sign encoded |
| `100%` | `100%25` | Percent sign encoded |
| `a=b&c=d` | `a%3Db%26c%3Dd` | Equals and ampersand encoded |

### Advanced Examples

#### Example 1: Email in Query Parameter
```json
// Request
{
  "value": "user@example.com"
}

// Response
{
  "original_value": "user@example.com",
  "encoded_value": "user%40example.com"
}
```

#### Example 2: Complex Query String
```json
// Request
{
  "value": "name=John Doe&age=30&email=j@d.com"
}

// Response
{
  "original_value": "name=John Doe&age=30&email=j@d.com",
  "encoded_value": "name%3DJohn%20Doe%26age%3D30%26email%3Dj%40d.com"
}
```

#### Example 3: Unicode Characters
```json
// Request
{
  "value": "café ☕"
}

// Response
{
  "original_value": "café ☕",
  "encoded_value": "caf%C3%A9%20%E2%98%95"
}
```

#### Example 4: URL as Value
```json
// Request
{
  "value": "https://example.com/path?query=1"
}

// Response
{
  "original_value": "https://example.com/path?query=1",
  "encoded_value": "https%3A%2F%2Fexample.com%2Fpath%3Fquery%3D1"
}
```

#### Example 5: Special Characters
```json
// Request
{
  "value": "50% discount!"
}

// Response
{
  "original_value": "50% discount!",
  "encoded_value": "50%25%20discount%21"
}
```

## Edge Cases & Validations

### 1. Empty Input
```json
// Request
{
  "value": ""
}

// Response: 400 Bad Request
{
  "message": "value is required"
}
```

### 2. Whitespace Only
```json
// Request
{
  "value": "   "
}

// Response: 400 Bad Request
{
  "message": "value cannot be empty or only whitespace"
}
```

### 3. Already Encoded String (Double Encoding)
```json
// Request
{
  "value": "hello%20world"
}

// Response: 200 OK
// Note: This will be double-encoded
{
  "original_value": "hello%20world",
  "encoded_value": "hello%2520world"
}
```

### 4. Newlines and Tabs
```json
// Request
{
  "value": "line1\nline2\tcolumn"
}

// Response
{
  "original_value": "line1\nline2\tcolumn",
  "encoded_value": "line1%0Aline2%09column"
}
```

### 5. Unicode Emoji
```json
// Request
{
  "value": "Hello 👋 World 🌍"
}

// Response
{
  "original_value": "Hello 👋 World 🌍",
  "encoded_value": "Hello%20%F0%9F%91%8B%20World%20%F0%9F%8C%8D"
}
```

### 6. Very Long String
```json
// Request with string > 1MB
{
  "value": "very long string..."
}

// Response: 400 Bad Request
{
  "message": "value exceeds maximum length of 1MB"
}
```

### 7. Leading/Trailing Whitespace
```json
// Request
{
  "value": "  hello world  "
}

// Response (whitespace trimmed before encoding)
{
  "original_value": "hello world",
  "encoded_value": "hello%20world"
}
```

## Validation Rules

The function implements the following validation rules:

1. **Required Field**: The `value` field must be present in the request
2. **Not Empty**: The value cannot be an empty string
3. **Not Whitespace Only**: After trimming, the value must contain at least one non-whitespace character
4. **Maximum Length**: The value cannot exceed 1MB (1,048,576 bytes) to prevent abuse and memory issues
5. **Input Trimming**: Leading and trailing whitespace is automatically trimmed before encoding

## Implementation Details

### Encoding Algorithm
1. Input is trimmed of leading/trailing whitespace
2. If empty after trimming, return validation error
3. Use Go's `url.QueryEscape()` for initial encoding
4. Replace `+` with `%20` to match JavaScript's `encodeURIComponent()` behavior and RFC 3986 compliance

### Why Replace `+` with `%20`?
- Go's `url.QueryEscape()` follows `application/x-www-form-urlencoded` format where space is encoded as `+`
- RFC 3986 and JavaScript's `encodeURIComponent()` encode space as `%20`
- For consistency across platforms, we use `%20` for spaces

## Comparison with Other Encoding Functions

| Function | Space Encoding | Use Case |
|----------|----------------|----------|
| `encodeURIComponent()` (JS) | `%20` | URI components (this function matches this) |
| `encodeURI()` (JS) | `%20` | Full URIs (doesn't encode :/?#) |
| `url.QueryEscape()` (Go) | `+` | Query string values |
| `url.PathEscape()` (Go) | `%20` | URL path segments |

## Testing Scenarios Covered

### Functional Tests
- ✅ Empty string validation
- ✅ Whitespace-only validation
- ✅ Basic ASCII characters
- ✅ All special characters encoding
- ✅ Unicode character encoding (UTF-8)
- ✅ Emoji encoding (multi-byte UTF-8)
- ✅ Already-encoded strings (double encoding)
- ✅ Newlines and tabs
- ✅ Leading/trailing whitespace trimming
- ✅ Maximum length validation
- ✅ Mixed ASCII and Unicode
- ✅ Complete URLs as input
- ✅ Query strings as input
- ✅ Email addresses
- ✅ Special symbols (%, &, =, ?, etc.)

### Security Tests
- ✅ Prevent DoS with max length limit
- ✅ Handle null bytes
- ✅ Handle malicious patterns
- ✅ Proper UTF-8 encoding

### Performance Tests
- ✅ Large strings (near 1MB limit)
- ✅ Rapid successive requests

## Error Handling

| Error Case | HTTP Status | Error Message |
|------------|-------------|---------------|
| Missing `value` field | 400 | "value is required" |
| Empty string | 400 | "value is required" |
| Whitespace only | 400 | "value cannot be empty or only whitespace" |
| Exceeds max length | 400 | "value exceeds maximum length of 1MB" |

## Performance Considerations

- **Maximum Input Size**: 1MB to prevent memory exhaustion
- **Encoding Overhead**: Encoded output can be up to 3x the input size for non-ASCII characters
- **Time Complexity**: O(n) where n is the length of the input string
- **Memory Usage**: O(n) for the encoded output

## Notes

- This function is stateless and idempotent (same input always produces same output)
- No external API calls are made
- No database queries are performed
- Function is safe for concurrent use
- Compatible with JavaScript's `encodeURIComponent()`
- Follows RFC 3986 standard for URI encoding

## Related Functions

- **Clean Domain**: Cleans and validates domain URLs
- **Predict Gender**: Predicts gender from names

## Version History

- **v1.0.0** (2025-12-27): Initial implementation
  - Basic URI component encoding
  - Validation rules
  - Edge case handling
  - RFC 3986 compliance
