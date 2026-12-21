# Normalize and Deduplicate List

## Overview
The Normalize and Deduplicate List function standardizes data formats and removes duplicate entries from lists, enhancing data quality and consistency. It accepts both JSON arrays and comma-separated strings as input.

## Endpoint
```
POST /api/v1/custom-functions/normalize-deduplicate-list
```

## Request Parameters

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `input` | string | Yes | - | The list of values to normalize and deduplicate. Can be a JSON array or comma-separated string (max 1MB) |
| `remove_empty_values` | boolean | No | `true` | Whether to remove empty values from the list before returning it |

## Response

| Field | Type | Description |
|-------|------|-------------|
| `original_count` | integer | Number of items in the original input |
| `deduplicated_count` | integer | Number of unique items after deduplication |
| `deduped_list` | array | Array of unique values |
| `deduped_string` | string | Comma-separated string of unique values |

## Functionality

### Normalization Process
1. **Input Parsing**: Detects if input is JSON array or comma-separated string
2. **Whitespace Trimming**: Removes leading and trailing whitespace from all items
3. **Empty Value Removal**: Optionally removes empty strings (default: enabled)
4. **Type Conversion**: Converts non-string values in JSON arrays to strings

### Deduplication Process
1. **Preserves Order**: First occurrence of each unique value is retained
2. **Case Sensitive**: "Apple" and "apple" are treated as different values
3. **Exact Matching**: Only identical strings (after normalization) are considered duplicates

## Edge Cases and Validations

### Input Validation
- **Empty Input**: Returns error if input is empty or only whitespace
- **Maximum Size**: Input limited to 1MB (1,048,576 characters)
- **Whitespace Only Input**: Returns error if entire input is only whitespace
- **Whitespace Items**: Individual items with only whitespace are normalized to empty strings

### JSON Array Handling
- **Auto-Detection**: Detects JSON arrays by `[` and `]` brackets
- **Type Conversion**: Non-string values (numbers, booleans) are converted to strings
- **Null Values**: JSON `null` is treated as empty string `""`
- **Objects/Arrays**: Nested objects and arrays are converted to string representation
- **Invalid JSON**: Falls back to comma-separated parsing if JSON is malformed
- **Empty Array**: `[]` returns zero items (valid, not an error)
- **Mixed Types**: `["apple", 123, true, null]` → `["apple", "123", "true", ""]`

### Comma-Separated Handling
- **Flexible Spacing**: Handles inconsistent spacing around commas
- **Empty Items**: `"a,,b"` contains an empty item between commas
- **Single Item**: `"apple"` is treated as a list with one item
- **No Commas**: Single value treated as one-item list

### Empty Value Handling
- **Default Behavior**: Empty values removed by default
- **Preserve Empty**: Set `remove_empty_values: false` to keep empty strings
- **Whitespace Normalization**: `"  "` becomes `""` (empty string)

### Output Guarantees
- **Consistent Format**: `deduped_string` always uses comma-space (`, `) separator
- **Order Preservation**: First occurrence order is maintained
- **Array Output**: `deduped_list` is always a valid JSON array
- **Count Accuracy**: Counts reflect actual processing with empty value removal

## Examples

### Example 1: Basic Comma-Separated List
**Request:**
```json
{
  "input": "apple, banana, apple, orange, banana"
}
```

**Response:**
```json
{
  "original_count": 5,
  "deduplicated_count": 3,
  "deduped_list": ["apple", "banana", "orange"],
  "deduped_string": "apple, banana, orange"
}
```

### Example 2: JSON Array Input
**Request:**
```json
{
  "input": "[\"apple\", \"banana\", \"apple\", \"orange\"]"
}
```

**Response:**
```json
{
  "original_count": 4,
  "deduplicated_count": 3,
  "deduped_list": ["apple", "banana", "orange"],
  "deduped_string": "apple, banana, orange"
}
```

### Example 3: With Whitespace and Empty Values
**Request:**
```json
{
  "input": " apple ,  , banana,  apple  , , orange  "
}
```

**Response:**
```json
{
  "original_count": 6,
  "deduplicated_count": 3,
  "deduped_list": ["apple", "banana", "orange"],
  "deduped_string": "apple, banana, orange"
}
```

### Example 4: Preserve Empty Values
**Request:**
```json
{
  "input": "apple, , banana, apple",
  "remove_empty_values": false
}
```

**Response:**
```json
{
  "original_count": 4,
  "deduplicated_count": 3,
  "deduped_list": ["apple", "", "banana"],
  "deduped_string": "apple, , banana"
}
```

### Example 5: Case Sensitivity
**Request:**
```json
{
  "input": "Apple, apple, APPLE, banana"
}
```

**Response:**
```json
{
  "original_count": 4,
  "deduplicated_count": 4,
  "deduped_list": ["Apple", "apple", "APPLE", "banana"],
  "deduped_string": "Apple, apple, APPLE, banana"
}
```

### Example 6: Mixed Type JSON Array
**Request:**
```json
{
  "input": "[\"apple\", 123, true, \"apple\", 123]"
}
```

**Response:**
```json
{
  "original_count": 5,
  "deduplicated_count": 3,
  "deduped_list": ["apple", "123", "true"],
  "deduped_string": "apple, 123, true"
}
```

### Example 7: Single Item
**Request:**
```json
{
  "input": "apple"
}
```

**Response:**
```json
{
  "original_count": 1,
  "deduplicated_count": 1,
  "deduped_list": ["apple"],
  "deduped_string": "apple"
}
```

### Example 8: All Duplicates
**Request:**
```json
{
  "input": "apple, apple, apple, apple"
}
```

**Response:**
```json
{
  "original_count": 4,
  "deduplicated_count": 1,
  "deduped_list": ["apple"],
  "deduped_string": "apple"
}
```

### Example 9: All Empty Values (with default removal)
**Request:**
```json
{
  "input": " , , ,  "
}
```

**Response:**
```json
{
  "original_count": 4,
  "deduplicated_count": 0,
  "deduped_list": [],
  "deduped_string": ""
}
```

### Example 10: Special Characters and Unicode
**Request:**
```json
{
  "input": "café, naïve, café, résumé, naïve"
}
```

**Response:**
```json
{
  "original_count": 5,
  "deduplicated_count": 3,
  "deduped_list": ["café", "naïve", "résumé"],
  "deduped_string": "café, naïve, résumé"
}
```

### Example 11: Numbers and Strings
**Request:**
```json
{
  "input": "123, 456, 123, apple, 456"
}
```

**Response:**
```json
{
  "original_count": 5,
  "deduplicated_count": 3,
  "deduped_list": ["123", "456", "apple"],
  "deduped_string": "123, 456, apple"
}
```

### Example 12: Long List with Duplicates
**Request:**
```json
{
  "input": "a, b, c, d, e, a, b, c, d, e, f, g, h"
}
```

**Response:**
```json
{
  "original_count": 13,
  "deduplicated_count": 8,
  "deduped_list": ["a", "b", "c", "d", "e", "f", "g", "h"],
  "deduped_string": "a, b, c, d, e, f, g, h"
}
```

### Example 13: Empty JSON Array
**Request:**
```json
{
  "input": "[]"
}
```

**Response:**
```json
{
  "original_count": 0,
  "deduplicated_count": 0,
  "deduped_list": [],
  "deduped_string": ""
}
```

### Example 14: JSON Array with Null Values
**Request:**
```json
{
  "input": "[null, \"apple\", null, \"banana\"]"
}
```

**Response:**
```json
{
  "original_count": 4,
  "deduplicated_count": 2,
  "deduped_list": ["apple", "banana"],
  "deduped_string": "apple, banana"
}
```
**Note:** `null` values are treated as empty strings and removed by default.

### Example 15: JSON Array with Nested Objects
**Request:**
```json
{
  "input": "[{\"name\":\"test\"}, \"apple\", {\"name\":\"test\"}]"
}
```

**Response:**
```json
{
  "original_count": 3,
  "deduplicated_count": 2,
  "deduped_list": ["map[name:test]", "apple"],
  "deduped_string": "map[name:test], apple"
}
```
**Note:** Objects are converted to string representation for deduplication.

## Use Cases

1. **Data Cleaning**: Remove duplicate entries from scraped or extracted data
2. **Email Lists**: Deduplicate email addresses from multiple sources
3. **Tag Management**: Clean up duplicate tags or categories
4. **Inventory Lists**: Consolidate product names or SKUs
5. **Contact Lists**: Merge and deduplicate contact information
6. **Keyword Lists**: Remove duplicate keywords for SEO or advertising
7. **URL Lists**: Deduplicate URLs from multiple sitemaps or crawls

## Performance Considerations

- **Maximum Input Size**: 1MB (1,048,576 characters)
- **Memory Usage**: O(n) where n is the number of items
- **Time Complexity**: O(n) for normalization and deduplication
- **Large Lists**: Efficiently handles lists with thousands of items

## Error Responses

### 400 Bad Request - Empty Input
```json
{
  "message": "Key: 'NormalizeDeduplicateListRequest.Input' Error:Field validation for 'Input' failed on the 'required' tag"
}
```

### 400 Bad Request - Whitespace Only Input
```json
{
  "message": "input cannot be empty or only whitespace"
}
```

### 400 Bad Request - Input Too Large
```json
{
  "message": "Key: 'NormalizeDeduplicateListRequest.Input' Error:Field validation for 'Input' failed on the 'max' tag"
}
```

## Best Practices

1. **Input Format**: Use JSON arrays for structured data, comma-separated for simple lists
2. **Empty Values**: Keep default `remove_empty_values: true` unless you specifically need to preserve empty entries
3. **Case Handling**: Apply case normalization before this function if case-insensitive deduplication is needed
4. **Large Lists**: Consider pagination or chunking for lists approaching 1MB limit
5. **Validation**: Validate deduplication results by comparing `original_count` and `deduplicated_count`

## Related Functions

- **Count Occurrences**: Count frequency of items before deduplication
- **Find Sitemap URLs**: Often used with deduplication to remove duplicate URLs
