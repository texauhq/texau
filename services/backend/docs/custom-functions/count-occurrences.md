# Count Occurrences of Items

## Overview

The **Count Occurrences** custom function analyzes text or arrays to identify and quantify repeated elements, providing a frequency count of each unique item.

## Purpose

This function provides a quick and efficient way to quantify data elements, useful for word frequency analysis, list item tallying, duplicate detection, and analytical tasks.

## API Specification

### Endpoint
```
POST /api/v1/custom-functions/count-occurrences
```

### Authentication
No authentication required (public endpoint)

### Request Body

```json
{
  "input": "string (required, max 1MB)",
  "separator": "string (optional, default: ',')",
  "case_insensitive": "boolean (optional, default: true)",
  "limit": "integer (optional, default: 0, max: 1000)"
}
```

**Parameters:**
- `input` (string, required): Text block or comma-separated list of items to analyze
  - Must not be empty
  - Maximum length: 1,048,576 bytes (1MB)
  - Whitespace will be trimmed before processing

- `separator` (string, optional): Character(s) used to split the input
  - Default: `,` (comma)
  - Common values: `,` (comma), ` ` (space), `;` (semicolon), `|` (pipe), `\t` (tab), `\n` (newline)
  - Can be multi-character (e.g., `", "` or `::`)

- `case_insensitive` (boolean, optional): Whether to ignore letter case
  - Default: `true`
  - When `true`: "Apple", "APPLE", "apple" are counted as the same item
  - When `false`: Each variation is counted separately

- `limit` (integer, optional): Maximum number of results to return
  - Default: `0` (no limit, return all)
  - Range: 0-1000
  - Results are ordered by highest occurrence count first
  - Useful for "top N" queries

### Response Body

**Success (200 OK):**
```json
{
  "total_items": 10,
  "unique_items": 4,
  "results": [
    {"item": "apple", "count": 4},
    {"item": "banana", "count": 3},
    {"item": "orange", "count": 2},
    {"item": "grape", "count": 1}
  ]
}
```

**Error (400 Bad Request):**
```json
{
  "message": "input is required"
}
```

```json
{
  "message": "input cannot be empty or only whitespace"
}
```

```json
{
  "message": "limit must be between 0 and 1000"
}
```

## Response Fields

- `total_items` (integer): Total number of items processed (including duplicates)
- `unique_items` (integer): Number of unique/distinct items found
- `results` (array): List of items with their occurrence counts
  - Sorted by count (descending) - most frequent first
  - Each result contains:
    - `item` (string): The item text
    - `count` (integer): Number of occurrences

## Use Cases

### 1. Word Frequency Analysis
```
Input: "the quick brown fox jumps over the lazy dog the"
Use: Analyze most common words in text
```

### 2. Tag Counting
```
Input: "javascript,react,javascript,node,react,javascript"
Use: Count tag usage in articles or posts
```

### 3. Survey Response Analysis
```
Input: "Yes,No,Yes,Yes,Maybe,No,Yes"
Use: Tally survey responses
```

### 4. Email Domain Analysis
```
Input: "user@gmail.com,admin@yahoo.com,test@gmail.com,info@gmail.com"
Use: Count email domains (after domain extraction)
```

### 5. CSV Column Analysis
```
Input: "Active,Inactive,Active,Active,Pending,Active"
Use: Count status values in datasets
```

## Examples

### Basic Examples

#### Example 1: Simple Comma-Separated List
```json
// Request
{
  "input": "apple,banana,apple,orange,banana,apple"
}

// Response
{
  "total_items": 6,
  "unique_items": 3,
  "results": [
    {"item": "apple", "count": 3},
    {"item": "banana", "count": 2},
    {"item": "orange", "count": 1}
  ]
}
```

#### Example 2: Case-Insensitive (Default)
```json
// Request
{
  "input": "Apple,BANANA,apple,Orange,banana,APPLE",
  "case_insensitive": true
}

// Response
{
  "total_items": 6,
  "unique_items": 3,
  "results": [
    {"item": "apple", "count": 3},
    {"item": "banana", "count": 2},
    {"item": "orange", "count": 1}
  ]
}
```

#### Example 3: Case-Sensitive
```json
// Request
{
  "input": "Apple,BANANA,apple,Orange,banana,APPLE",
  "case_insensitive": false
}

// Response
{
  "total_items": 6,
  "unique_items": 5,
  "results": [
    {"item": "Apple", "count": 1},
    {"item": "APPLE", "count": 1},
    {"item": "BANANA", "count": 1},
    {"item": "Orange", "count": 1},
    {"item": "apple", "count": 1},
    {"item": "banana", "count": 1}
  ]
}
```

#### Example 4: Space Separator
```json
// Request
{
  "input": "the quick brown fox jumps over the lazy dog",
  "separator": " "
}

// Response
{
  "total_items": 9,
  "unique_items": 8,
  "results": [
    {"item": "the", "count": 2},
    {"item": "brown", "count": 1},
    {"item": "dog", "count": 1},
    {"item": "fox", "count": 1},
    {"item": "jumps", "count": 1},
    {"item": "lazy", "count": 1},
    {"item": "over", "count": 1},
    {"item": "quick", "count": 1}
  ]
}
```

#### Example 5: Custom Separator
```json
// Request
{
  "input": "apple|banana|apple|orange|banana|apple",
  "separator": "|"
}

// Response
{
  "total_items": 6,
  "unique_items": 3,
  "results": [
    {"item": "apple", "count": 3},
    {"item": "banana", "count": 2},
    {"item": "orange", "count": 1}
  ]
}
```

#### Example 6: Limit Results (Top 2)
```json
// Request
{
  "input": "apple,banana,cherry,apple,date,banana,apple,cherry",
  "limit": 2
}

// Response
{
  "total_items": 8,
  "unique_items": 4,
  "results": [
    {"item": "apple", "count": 3},
    {"item": "banana", "count": 2}
  ]
}
```

#### Example 7: Multi-Character Separator
```json
// Request
{
  "input": "apple :: banana :: apple :: orange",
  "separator": " :: "
}

// Response
{
  "total_items": 4,
  "unique_items": 3,
  "results": [
    {"item": "apple", "count": 2},
    {"item": "banana", "count": 1},
    {"item": "orange", "count": 1}
  ]
}
```

#### Example 8: Newline Separator
```json
// Request
{
  "input": "apple\nbanana\napple\norange\nbanana",
  "separator": "\n"
}

// Response
{
  "total_items": 5,
  "unique_items": 3,
  "results": [
    {"item": "apple", "count": 2},
    {"item": "banana", "count": 2},
    {"item": "orange", "count": 1}
  ]
}
```

#### Example 9: Tab Separator
```json
// Request
{
  "input": "Name\tAge\tCity\nJohn\t30\tNY\nJane\t25\tLA",
  "separator": "\t"
}

// Response
{
  "total_items": 9,
  "unique_items": 9,
  "results": [
    {"item": "25", "count": 1},
    {"item": "30", "count": 1},
    {"item": "Age", "count": 1},
    {"item": "City", "count": 1},
    {"item": "Jane", "count": 1},
    {"item": "John", "count": 1},
    {"item": "LA", "count": 1},
    {"item": "NY", "count": 1},
    {"item": "Name", "count": 1}
  ]
}
```

### Advanced Examples

#### Example 10: Survey Responses
```json
// Request
{
  "input": "Yes,No,Yes,Maybe,Yes,No,Yes,Maybe,Yes",
  "limit": 3
}

// Response
{
  "total_items": 9,
  "unique_items": 3,
  "results": [
    {"item": "Yes", "count": 5},
    {"item": "No", "count": 2},
    {"item": "Maybe", "count": 2}
  ]
}
```

#### Example 11: Email Domains
```json
// Request
{
  "input": "gmail.com,yahoo.com,gmail.com,outlook.com,gmail.com,yahoo.com",
  "case_insensitive": true
}

// Response
{
  "total_items": 6,
  "unique_items": 3,
  "results": [
    {"item": "gmail.com", "count": 3},
    {"item": "yahoo.com", "count": 2},
    {"item": "outlook.com", "count": 1}
  ]
}
```

#### Example 12: Product Categories
```json
// Request
{
  "input": "Electronics,Clothing,Electronics,Home,Clothing,Electronics,Books",
  "limit": 2
}

// Response
{
  "total_items": 7,
  "unique_items": 4,
  "results": [
    {"item": "Electronics", "count": 3},
    {"item": "Clothing", "count": 2}
  ]
}
```

## Edge Cases & Validations

### 1. Empty Input
```json
// Request
{
  "input": ""
}

// Response: 400 Bad Request
{
  "message": "input is required"
}
```

### 2. Whitespace Only
```json
// Request
{
  "input": "   "
}

// Response: 400 Bad Request
{
  "message": "input cannot be empty or only whitespace"
}
```

### 3. Single Item
```json
// Request
{
  "input": "apple"
}

// Response
{
  "total_items": 1,
  "unique_items": 1,
  "results": [
    {"item": "apple", "count": 1}
  ]
}
```

### 4. Empty Items After Split
```json
// Request
{
  "input": "apple,,banana,,orange",
  "separator": ","
}

// Response (empty strings are filtered out)
{
  "total_items": 3,
  "unique_items": 3,
  "results": [
    {"item": "apple", "count": 1},
    {"item": "banana", "count": 1},
    {"item": "orange", "count": 1}
  ]
}
```

### 5. All Duplicates
```json
// Request
{
  "input": "apple,apple,apple,apple"
}

// Response
{
  "total_items": 4,
  "unique_items": 1,
  "results": [
    {"item": "apple", "count": 4}
  ]
}
```

### 6. Whitespace Around Items
```json
// Request
{
  "input": " apple , banana , apple "
}

// Response (items are trimmed)
{
  "total_items": 3,
  "unique_items": 2,
  "results": [
    {"item": "apple", "count": 2},
    {"item": "banana", "count": 1}
  ]
}
```

### 7. Unicode Characters
```json
// Request
{
  "input": "café,résumé,café,naïve,café",
  "case_insensitive": false
}

// Response
{
  "total_items": 5,
  "unique_items": 3,
  "results": [
    {"item": "café", "count": 3},
    {"item": "naïve", "count": 1},
    {"item": "résumé", "count": 1}
  ]
}
```

### 8. Numbers
```json
// Request
{
  "input": "100,200,100,300,200,100"
}

// Response
{
  "total_items": 6,
  "unique_items": 3,
  "results": [
    {"item": "100", "count": 3},
    {"item": "200", "count": 2},
    {"item": "300", "count": 1}
  ]
}
```

### 9. Limit Exceeds Unique Items
```json
// Request
{
  "input": "apple,banana",
  "limit": 10
}

// Response (returns all items if limit > unique count)
{
  "total_items": 2,
  "unique_items": 2,
  "results": [
    {"item": "apple", "count": 1},
    {"item": "banana", "count": 1}
  ]
}
```

### 10. Limit is Zero
```json
// Request
{
  "input": "apple,banana,cherry",
  "limit": 0
}

// Response (limit=0 means no limit)
{
  "total_items": 3,
  "unique_items": 3,
  "results": [
    {"item": "apple", "count": 1},
    {"item": "banana", "count": 1},
    {"item": "cherry", "count": 1}
  ]
}
```

## Validation Rules

The function implements the following validation rules:

1. **Required Input**: The `input` field must be present and non-empty
2. **Not Whitespace Only**: After trimming, input must contain at least one character
3. **Maximum Length**: Input cannot exceed 1MB (1,048,576 bytes)
4. **Limit Range**: If provided, limit must be between 0 and 1000
   - 0 means no limit (return all results)
   - Values > 1000 are rejected
5. **Separator**: Can be any string (including empty string for character-by-character split)
6. **Case Insensitive**: Must be boolean (defaults to `true`)

## Implementation Details

### Processing Algorithm
1. Trim leading/trailing whitespace from input
2. Split input by separator
3. For each item:
   - Trim whitespace
   - Skip empty items
   - Normalize case if case_insensitive=true
   - Increment count in frequency map
4. Convert map to sorted array (by count, descending)
5. Apply limit if specified
6. Return results with statistics

### Sorting Behavior
- Primary sort: By count (descending - highest first)
- Secondary sort: By item name (alphabetically) for items with same count

### Case Normalization
When `case_insensitive=true`:
- All items converted to lowercase for counting
- Original case is lost in results
- "Apple" + "APPLE" + "apple" = 3 occurrences of "apple"

When `case_insensitive=false`:
- Items with different cases are counted separately
- Original case preserved in results

## Error Handling

| Error Case | HTTP Status | Error Message |
|------------|-------------|---------------|
| Missing `input` field | 400 | "input is required" |
| Empty string | 400 | "input is required" |
| Whitespace only | 400 | "input cannot be empty or only whitespace" |
| Exceeds max length | 400 | "input exceeds maximum length of 1MB" |
| Invalid limit (< 0) | 400 | "limit must be between 0 and 1000" |
| Invalid limit (> 1000) | 400 | "limit must be between 0 and 1000" |

## Performance Considerations

- **Time Complexity**: O(n) where n is the number of items
- **Space Complexity**: O(u) where u is the number of unique items
- **Maximum Input Size**: 1MB to prevent memory exhaustion
- **Maximum Results**: 1000 items (when limit is applied)
- **Sorting**: O(u log u) for sorting results by count

## Notes

- This function is stateless and idempotent
- No external API calls are made
- No database queries are performed
- Function is safe for concurrent use
- Empty items (after trimming) are automatically filtered out
- Results are always sorted by count (descending)

## Related Functions

- **Encode URI Components**: Encodes strings for URLs
- **Clean Domain**: Cleans and validates domain URLs
- **Predict Gender**: Predicts gender from names

## Version History

- **v1.0.0** (2025-12-27): Initial implementation
  - Basic counting with customizable separator
  - Case-insensitive option
  - Result limiting
  - Comprehensive validation
