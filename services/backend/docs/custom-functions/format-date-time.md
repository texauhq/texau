# Format Date/Time

## Overview
Parses, validates, and formats date/time values with timezone conversion and localization support. Accepts various input formats including ISO 8601, Unix timestamps, and common date formats, and converts them to standardized outputs with comprehensive metadata.

## Endpoint
```
POST /api/v1/custom-functions/format-date-time
```

## Request Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `date` | string | Yes | Date/time value to format (max 500 characters). Supports ISO 8601, Unix timestamps, and common formats |
| `format` | string | No | Output format using Go time layout (e.g., "2006-01-02 15:04:05"). Defaults to "2006-01-02 15:04:05" |
| `original_timezone` | string | No | IANA timezone name for input date (e.g., "America/New_York", "Europe/London"). Defaults to "UTC" |
| `new_timezone` | string | No | IANA timezone name to convert to (e.g., "America/Los_Angeles"). If not provided, uses original_timezone |
| `locale` | string | No | Locale for localized outputs (e.g., "en"). Currently only English is supported. Defaults to "en" |

## Response

### Text Outputs (9 fields)

| Field | Type | Description |
|-------|------|-------------|
| `formatted_date` | string | Date formatted using the specified `format` parameter |
| `localized_short_date` | string | Short date format (e.g., "01/15/2024") |
| `localized_date_with_month_name` | string | Date with full month name (e.g., "January 15, 2024") |
| `localized_date_with_weekday` | string | Date with weekday and month name (e.g., "Monday, January 15, 2024") |
| `full_date_time` | string | Full date and time in ISO format (e.g., "2024-01-15 14:30:00") |
| `localized_time` | string | Time in 12-hour format (e.g., "2:30:00 PM") |
| `localized_date_time` | string | Combined date and time with month name (e.g., "January 15, 2024 2:30:00 PM") |
| `month_name` | string | Full month name (e.g., "January") |
| `time` | string | Time in 24-hour format (e.g., "14:30:00") |

### Numeric Outputs (5 fields)

| Field | Type | Description |
|-------|------|-------------|
| `year` | integer | Four-digit year (e.g., 2024) |
| `short_year` | integer | Two-digit year (e.g., 24) |
| `day` | integer | Day of month (1-31) |
| `month_number` | integer | Month number (1-12) |
| `unix_timestamp` | integer | Unix timestamp in seconds |

### Metadata (4 fields)

| Field | Type | Description |
|-------|------|-------------|
| `original_input` | string | The original date string provided in the request |
| `parsed_successfully` | boolean | Whether the date was successfully parsed |
| `applied_timezone` | string | The timezone applied to the output |
| `applied_locale` | string | The locale used for localized outputs |

## Functionality

### Input Format Support
The service supports 35+ date/time formats including:

**Unix Timestamps:**
- Seconds: `1705329000` (10 digits)
- Milliseconds: `1705329000000` (13 digits)

**ISO 8601 / RFC3339:**
- `2024-01-15T14:30:00Z`
- `2024-01-15T14:30:00+05:30`
- `2024-01-15T14:30:00.000Z`
- `2024-01-15 14:30:00`

**Date Only (Hyphens):**
- ISO format: `2024-01-15`
- US format: `01-15-2024`, `1-15-2024`
- European: `15-01-2024`, `15-1-2024`
- Year-Month-Day: `2026-1-9` (without leading zeros)

**Date Only (Slashes):**
- US format: `01/15/2024`, `1/15/2024`
- European: `15/01/2024`, `15/1/2024`
- Year/Month/Day: `2026/01/09`, `2026/1/9` (with/without leading zeros)

**Date with Time:**
- `01/15/2024 14:30:00`
- `01/15/2024 2:30:00 PM`

**Month Names (Standard):**
- `January 15, 2024`
- `Jan 15, 2024`
- `15 January 2024`
- `January 15, 2024 14:30:00`

**Month Names (Day-Month-Year):**
- `09-Jan-2026`, `9-Jan-2026` (with/without leading zero)
- `09-January-2026`, `9-January-2026` (full month name)

**Standard Formats:**
- RFC1123: `Mon, 15 Jan 2024 14:30:00 MST`
- RFC822: `15 Jan 24 14:30 MST`
- ANSIC: `Mon Jan 15 14:30:00 2024`
- Unix Date: `Mon Jan 15 14:30:00 MST 2024`

**Compact Formats:**
- `20240115`
- `20240115143000`

### Timezone Conversion
- **Automatic Detection**: Uses `original_timezone` to interpret the input date
- **IANA Names**: Supports all IANA timezone names (e.g., "America/New_York", "Europe/Paris", "Asia/Tokyo")
- **Conversion**: Converts to `new_timezone` if provided
- **Fallback**: Invalid timezones default to UTC with warning logged
- **DST Handling**: Automatically handles Daylight Saving Time transitions

### Output Formatting
- **Custom Format**: Uses Go's time layout format (reference time: `2006-01-02 15:04:05`)
- **Localized Outputs**: Provides 7 pre-formatted localized outputs
- **All Fields**: Always returns all 14 output fields plus metadata
- **Consistent**: All outputs reflect the same moment in time after timezone conversion

### Parsing Behavior
- **Multi-Format Attempt**: Tries 35+ formats in order of likelihood
- **Unix Timestamp Priority**: Attempts Unix timestamp parsing first
- **Range Validation**: Unix timestamps must be between 1970 and 2100
- **Graceful Failure**: Returns `parsed_successfully: false` for invalid inputs
- **No Exceptions**: Never throws errors for unparseable dates

## Edge Cases and Validations

### Input Validation
- **Empty date**: Returns error "date cannot be empty or only whitespace"
- **Whitespace only**: Trimmed and rejected as empty
- **Maximum length**: 500 characters
- **Special characters**: Handled by format parsers

### Parsing Failures
When parsing fails (invalid format, nonsensical date):
- `parsed_successfully` = false
- All text fields = empty string or null
- All numeric fields = 0
- `original_input` = preserved
- No error returned (graceful failure)

### Timezone Handling
- **Invalid original_timezone**: Defaults to UTC
- **Invalid new_timezone**: Logs warning, uses original_timezone
- **Case sensitivity**: Timezone names are case-sensitive ("America/New_York", not "america/new_york")
- **Abbreviations**: Use full IANA names (not "EST" or "PST")

### Locale Handling
- **Currently**: Only English locale is supported
- **Future**: Full i18n would require additional dependencies
- **Default**: Defaults to "en" if not provided
- **Invalid locale**: Uses "en" as fallback

### Date Ambiguity
- **01/02/2006**: Interpreted as US format (MM/DD/YYYY)
- **02/01/2006**: Could be US (Feb 1) or European (Jan 2) - US format used
- **Recommendation**: Use ISO 8601 format (YYYY-MM-DD) for clarity

### Unix Timestamp Ranges
- **Seconds**: 0 to 4102444800 (Jan 1, 1970 to Jan 1, 2100)
- **Milliseconds**: 1000000000000 to 4102444800000
- **Out of range**: Treated as regular number string, likely fails parsing

### Custom Format Strings
- **Go Layout**: Uses Go's reference time format
- **Reference**: Mon Jan 2 15:04:05 MST 2006
- **Examples**:
  - `2006-01-02` → "2024-01-15"
  - `01/02/06` → "01/15/24"
  - `Jan 2, 2006` → "Jan 15, 2024"
  - `3:04 PM` → "2:30 PM"
- **Invalid format**: May produce unexpected output

## Examples

### Example 1: ISO 8601 date with timezone conversion
**Request:**
```json
{
  "date": "2024-01-15T14:30:00Z",
  "new_timezone": "America/New_York"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 09:30:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 09:30:00",
  "localized_time": "9:30:00 AM",
  "localized_date_time": "January 15, 2024 9:30:00 AM",
  "month_name": "January",
  "time": "09:30:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705316400,
  "original_input": "2024-01-15T14:30:00Z",
  "parsed_successfully": true,
  "applied_timezone": "America/New_York",
  "applied_locale": "en"
}
```

### Example 2: Unix timestamp (seconds)
**Request:**
```json
{
  "date": "1705329000",
  "original_timezone": "UTC",
  "new_timezone": "Asia/Tokyo"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 23:30:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 23:30:00",
  "localized_time": "11:30:00 PM",
  "localized_date_time": "January 15, 2024 11:30:00 PM",
  "month_name": "January",
  "time": "23:30:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705329000,
  "original_input": "1705329000",
  "parsed_successfully": true,
  "applied_timezone": "Asia/Tokyo",
  "applied_locale": "en"
}
```

### Example 3: US date format with custom output format
**Request:**
```json
{
  "date": "01/15/2024 2:30 PM",
  "format": "Jan 2, 2006 at 3:04 PM"
}
```

**Response:**
```json
{
  "formatted_date": "Jan 15, 2024 at 2:30 PM",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 14:30:00",
  "localized_time": "2:30:00 PM",
  "localized_date_time": "January 15, 2024 2:30:00 PM",
  "month_name": "January",
  "time": "14:30:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705329000,
  "original_input": "01/15/2024 2:30 PM",
  "parsed_successfully": true,
  "applied_timezone": "UTC",
  "applied_locale": "en"
}
```

### Example 4: Month name format
**Request:**
```json
{
  "date": "January 15, 2024"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 00:00:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 00:00:00",
  "localized_time": "12:00:00 AM",
  "localized_date_time": "January 15, 2024 12:00:00 AM",
  "month_name": "January",
  "time": "00:00:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705276800,
  "original_input": "January 15, 2024",
  "parsed_successfully": true,
  "applied_timezone": "UTC",
  "applied_locale": "en"
}
```

### Example 5: Invalid date (parsing failure)
**Request:**
```json
{
  "date": "not a valid date"
}
```

**Response:**
```json
{
  "formatted_date": "",
  "localized_short_date": null,
  "localized_date_with_month_name": null,
  "localized_date_with_weekday": null,
  "full_date_time": "",
  "localized_time": null,
  "localized_date_time": null,
  "month_name": "",
  "time": "",
  "year": 0,
  "short_year": 0,
  "day": 0,
  "month_number": 0,
  "unix_timestamp": 0,
  "original_input": "not a valid date",
  "parsed_successfully": false,
  "applied_timezone": null,
  "applied_locale": null
}
```

### Example 6: European format date
**Request:**
```json
{
  "date": "15/01/2024"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 00:00:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 00:00:00",
  "localized_time": "12:00:00 AM",
  "localized_date_time": "January 15, 2024 12:00:00 AM",
  "month_name": "January",
  "time": "00:00:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705276800,
  "original_input": "15/01/2024",
  "parsed_successfully": true,
  "applied_timezone": "UTC",
  "applied_locale": "en"
}
```
**Note**: May be ambiguous with US format. Use ISO 8601 for clarity.

### Example 7: Compact date format
**Request:**
```json
{
  "date": "20240115143000"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 14:30:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 14:30:00",
  "localized_time": "2:30:00 PM",
  "localized_date_time": "January 15, 2024 2:30:00 PM",
  "month_name": "January",
  "time": "14:30:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705329000,
  "original_input": "20240115143000",
  "parsed_successfully": true,
  "applied_timezone": "UTC",
  "applied_locale": "en"
}
```

### Example 8: Multiple timezone conversion (India to California)
**Request:**
```json
{
  "date": "2024-01-15 20:00:00",
  "original_timezone": "Asia/Kolkata",
  "new_timezone": "America/Los_Angeles"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 06:30:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 06:30:00",
  "localized_time": "6:30:00 AM",
  "localized_date_time": "January 15, 2024 6:30:00 AM",
  "month_name": "January",
  "time": "06:30:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705329000,
  "original_input": "2024-01-15 20:00:00",
  "parsed_successfully": true,
  "applied_timezone": "America/Los_Angeles",
  "applied_locale": "en"
}
```

### Example 9: Unix timestamp in milliseconds
**Request:**
```json
{
  "date": "1705329000000"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 14:30:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 14:30:00",
  "localized_time": "2:30:00 PM",
  "localized_date_time": "January 15, 2024 2:30:00 PM",
  "month_name": "January",
  "time": "14:30:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705329000,
  "original_input": "1705329000000",
  "parsed_successfully": true,
  "applied_timezone": "UTC",
  "applied_locale": "en"
}
```

### Example 10: RFC3339 with timezone offset
**Request:**
```json
{
  "date": "2024-01-15T20:00:00+05:30"
}
```

**Response:**
```json
{
  "formatted_date": "2024-01-15 20:00:00",
  "localized_short_date": "01/15/2024",
  "localized_date_with_month_name": "January 15, 2024",
  "localized_date_with_weekday": "Monday, January 15, 2024",
  "full_date_time": "2024-01-15 20:00:00",
  "localized_time": "8:00:00 PM",
  "localized_date_time": "January 15, 2024 8:00:00 PM",
  "month_name": "January",
  "time": "20:00:00",
  "year": 2024,
  "short_year": 24,
  "day": 15,
  "month_number": 1,
  "unix_timestamp": 1705329000,
  "original_input": "2024-01-15T20:00:00+05:30",
  "parsed_successfully": true,
  "applied_timezone": "UTC",
  "applied_locale": "en"
}
```

## Use Cases

1. **Lead Enrichment**: Standardize date fields from various sources into consistent format
2. **Event Management**: Convert event times to local timezones for attendees
3. **Reporting**: Format dates for display in reports and dashboards
4. **Data Migration**: Parse and convert legacy date formats to modern standards
5. **API Integration**: Normalize date/time from external APIs
6. **Scheduling**: Convert user input dates to UTC for database storage
7. **Analytics**: Extract year, month, day for time-series analysis
8. **Internationalization**: Display dates in user's local timezone
9. **Form Validation**: Parse and validate user date inputs
10. **Historical Data**: Convert Unix timestamps to human-readable dates

## Performance Considerations

- **Parsing Speed**: Tries formats in order of likelihood (most common first)
- **Format Detection**: O(n) where n = number of formats (30+)
- **Timezone Loading**: Cached by Go's time package for fast lookups
- **Memory Usage**: Minimal - single date parsing in O(1) space
- **Thread Safety**: Fully thread-safe for concurrent requests
- **Worst Case**: All 30+ formats attempted for unparseable input

## Error Responses

### 400 Bad Request - Empty Date
```json
{
  "message": "Key: 'FormatDateTimeRequest.Date' Error:Field validation for 'Date' failed on the 'required' tag"
}
```

### 400 Bad Request - Whitespace Only
```json
{
  "message": "date cannot be empty or only whitespace"
}
```

### 400 Bad Request - Date Too Long
```json
{
  "message": "Key: 'FormatDateTimeRequest.Date' Error:Field validation for 'Date' failed on the 'max' tag"
}
```

### Graceful Failure - Invalid Date (200 OK)
When date cannot be parsed, returns 200 OK with:
```json
{
  "parsed_successfully": false,
  "original_input": "invalid date",
  ...
}
```

## Best Practices

1. **Use ISO 8601**: Always prefer ISO 8601 format (YYYY-MM-DD or YYYY-MM-DDTHH:MM:SSZ) for clarity
2. **Specify Timezone**: Always provide `original_timezone` when you know the source timezone
3. **Store in UTC**: Use `unix_timestamp` for database storage (universal, no timezone issues)
4. **Display Localized**: Use localized outputs for user-facing displays
5. **Check Success**: Always check `parsed_successfully` before using output
6. **Custom Formats**: Test custom format strings with known dates first
7. **Timezone Names**: Use full IANA names, not abbreviations (EST/PST are ambiguous)
8. **Validation**: Validate inputs before sending (e.g., max length 500)
9. **Error Handling**: Handle both 400 errors and graceful failures (parsed_successfully: false)
10. **Documentation**: Document expected input formats for your users

## Go Time Layout Reference

Common format patterns using Go's reference time (Mon Jan 2 15:04:05 MST 2006):

| Pattern | Example Output |
|---------|----------------|
| `2006-01-02` | 2024-01-15 |
| `01/02/2006` | 01/15/2024 |
| `Jan 2, 2006` | Jan 15, 2024 |
| `January 2, 2006` | January 15, 2024 |
| `15:04:05` | 14:30:00 |
| `3:04 PM` | 2:30 PM |
| `2006-01-02 15:04:05` | 2024-01-15 14:30:00 |
| `Mon, Jan 2, 2006` | Mon, Jan 15, 2024 |
| `Monday, January 2, 2006` | Monday, January 15, 2024 |

## Common IANA Timezone Names

| Region | Timezone Name |
|--------|---------------|
| US Eastern | America/New_York |
| US Central | America/Chicago |
| US Mountain | America/Denver |
| US Pacific | America/Los_Angeles |
| UK | Europe/London |
| Central Europe | Europe/Paris |
| India | Asia/Kolkata |
| Japan | Asia/Tokyo |
| Australia | Australia/Sydney |
| Brazil | America/Sao_Paulo |

Full list: [IANA Time Zone Database](https://en.wikipedia.org/wiki/List_of_tz_database_time_zones)

## Technical Details

### Implementation
- **Language**: Go (Golang)
- **Standard Library**: `time` package
- **Timezone Data**: IANA Time Zone Database (built into Go)
- **Parsing**: Sequential format matching
- **Conversion**: Native timezone conversion via `time.In()`

### Format Support
- **35+ Formats**: Covers most common date/time representations
- **Unix Timestamps**: Both seconds and milliseconds
- **RFC Standards**: RFC3339, RFC1123, RFC822
- **Localized**: Month names, weekday names (English)
- **Flexible Formatting**: Supports dates with or without leading zeros
- **Multiple Separators**: Accepts hyphens, slashes for date separation

### Limitations
1. **Locale Support**: Currently English only (full i18n requires additional dependencies)
2. **Format Ambiguity**: 01/02/2006 always interpreted as US format (MM/DD/YYYY)
3. **Custom Formats**: Invalid format strings may produce unexpected results
4. **Parsing Order**: Formats tried sequentially, not intelligently selected
5. **No Validation**: Accepts nonsensical dates during parsing (e.g., Feb 30)
6. **Timezone Abbreviations**: Must use full IANA names, not EST/PST/etc.

## Related Functions

- **Clean Domain**: Validate and clean web domains
- **Normalize Phone Number**: Parse and format phone numbers
- **Identify Email Type**: Classify email addresses
- **Remove Extra Whitespace**: Clean text inputs

## Changelog

### Version 1.1.0
- Added support for Year/Month/Day formats with slashes (`2026/01/09`, `2026/1/9`)
- Added support for dates without leading zeros (`2026-1-9`)
- Added support for Day-Month-Year formats with month names (`09-Jan-2026`, `9-Jan-2026`)
- Total format support increased from 30+ to 35+ formats

### Version 1.0.0
- Initial implementation
- Support for 30+ date/time formats
- Unix timestamp support (seconds and milliseconds)
- Timezone conversion with IANA names
- 14 output fields (9 text + 5 numeric)
- English localization
- Graceful failure handling
