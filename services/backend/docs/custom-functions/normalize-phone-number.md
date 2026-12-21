# Normalize Phone Number

## Overview
Parses, validates, and formats phone numbers to international standards using Google's libphonenumber library. Converts phone numbers from various formats into standardized E.164, international, and national formats while providing comprehensive validation and metadata.

## Endpoint
```
POST /api/v1/custom-functions/normalize-phone-number
```

## Request Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `phone_number` | string | Yes | Phone number to normalize (max 50 characters) |
| `country_code` | string | No | ISO 3166-1 alpha-2 country code (e.g., "US", "GB"). Defaults to "US" |

## Response

| Field | Type | Description |
|-------|------|-------------|
| `successfully_parsed` | boolean | Whether the phone number could be parsed |
| `is_valid` | boolean | Whether the number is valid for its region |
| `is_possible` | boolean | Whether the number is possible (correct length) |
| `region_code` | string | ISO region code (e.g., "US", "GB"), null if unknown |
| `country_code` | integer | International dialing code (e.g., 1 for US/CA, 44 for UK) |
| `can_be_internationally_dialed` | boolean | Whether the number can be dialed internationally |
| `e164_format` | string | E.164 format (e.g., "+14155552671"), null if invalid |
| `international_format` | string | International format (e.g., "+1 415-555-2671"), null if invalid |
| `national_format` | string | National format (e.g., "(415) 555-2671"), null if invalid |
| `rfc3966_format` | string | RFC3966 tel: URI format (e.g., "tel:+1-415-555-2671"), null if invalid |
| `number_type` | string | Type of phone number (see types below) |

### Number Types
- `FIXED_LINE` - Fixed landline number
- `MOBILE` - Mobile number
- `FIXED_LINE_OR_MOBILE` - Could be either fixed or mobile
- `TOLL_FREE` - Toll-free number
- `PREMIUM_RATE` - Premium rate number
- `SHARED_COST` - Shared cost number
- `VOIP` - VoIP number
- `PERSONAL_NUMBER` - Personal number
- `PAGER` - Pager number
- `UAN` - Universal Access Number
- `VOICEMAIL` - Voicemail access number
- `UNKNOWN` - Type cannot be determined

## Functionality

### Parsing
- **Format Recognition**: Accepts various input formats (with/without country code, different separators)
- **Country Code Defaulting**: Uses provided country_code or defaults to "US"
- **Intelligent Parsing**: Handles parentheses, dashes, spaces, plus signs, extensions
- **Vanity Number Support**: Automatically converts letters to digits (e.g., 1-800-FLOWERS → 1-800-356-9377)
- **International Support**: Supports phone numbers from all countries

### Validation
- **Format Validation**: Checks if number matches valid patterns for the region
- **Length Validation**: Verifies correct number of digits
- **Region Detection**: Automatically detects region from country code
- **Possibility Check**: Determines if number length is possible for region

### Formatting
All formats are provided when the number is valid:
- **E.164**: International standard (+14155552671)
- **International**: Human-readable international (+1 415-555-2671)
- **National**: Country-specific format ((415) 555-2671)
- **RFC3966**: URI format for tel: links (tel:+1-415-555-2671)

### Number Type Detection
- Identifies if number is mobile, landline, toll-free, etc.
- Useful for routing, validation, or business logic
- Based on number pattern and range analysis

## Edge Cases and Validations

### Input Validation
- **Empty phone number**: Returns error "phone number cannot be empty or only whitespace"
- **Whitespace only**: Trimmed and rejected as empty
- **Maximum length**: 50 characters
- **Invalid country code**: Must be 2-character ISO code if provided
- **Special characters**: Parentheses, dashes, spaces, dots are handled correctly

### Parsing Failures
When parsing fails:
- `successfully_parsed` = false
- `is_valid` = false
- `is_possible` = false
- `can_be_internationally_dialed` = false
- All format fields = null
- `number_type` may still be provided if determinable

### Country Code Handling
- **Explicit country code**: Uses provided ISO code (e.g., "GB", "IN", "AU")
- **Default country**: Defaults to "US" if not provided
- **Case insensitive**: "us", "US", "Us" all work
- **Leading/trailing spaces**: Automatically trimmed

### Number Format Variations
The parser handles:
- **With country code**: +1 415 555 2671, +1-415-555-2671
- **Without country code**: (415) 555-2671, 415.555.2671
- **International format**: 00 1 415 555 2671
- **Extensions**: 415-555-2671 ext. 123 (extension may be included)
- **Toll-free**: 1-800-555-1234, 800-555-1234

### Special Number Types
- **Mobile numbers**: Correctly identified based on range
- **Toll-free**: Identified as TOLL_FREE type
- **Premium rate**: Identified as PREMIUM_RATE
- **Short codes**: May not be valid depending on region
- **Emergency numbers**: May not be valid (e.g., 911, 112)

### International Dialing
`can_be_internationally_dialed` is true when:
- Number is valid AND
- Number type is MOBILE, FIXED_LINE_OR_MOBILE, TOLL_FREE, or VOIP

Fixed landlines may not be internationally dialable depending on region.

## Examples

### Example 1: US mobile number (with country code)
**Request:**
```json
{
  "phone_number": "+1 415-555-2671"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "US",
  "country_code": 1,
  "can_be_internationally_dialed": true,
  "e164_format": "+14155552671",
  "international_format": "+1 415-555-2671",
  "national_format": "(415) 555-2671",
  "rfc3966_format": "tel:+1-415-555-2671",
  "number_type": "FIXED_LINE_OR_MOBILE"
}
```

### Example 2: US number without country code
**Request:**
```json
{
  "phone_number": "(650) 253-0000",
  "country_code": "US"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "US",
  "country_code": 1,
  "can_be_internationally_dialed": true,
  "e164_format": "+16502530000",
  "international_format": "+1 650-253-0000",
  "national_format": "(650) 253-0000",
  "rfc3966_format": "tel:+1-650-253-0000",
  "number_type": "FIXED_LINE_OR_MOBILE"
}
```

### Example 3: UK mobile number
**Request:**
```json
{
  "phone_number": "07911 123456",
  "country_code": "GB"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "GB",
  "country_code": 44,
  "can_be_internationally_dialed": true,
  "e164_format": "+447911123456",
  "international_format": "+44 7911 123456",
  "national_format": "07911 123456",
  "rfc3966_format": "tel:+44-7911-123456",
  "number_type": "MOBILE"
}
```

### Example 4: International format with explicit country code
**Request:**
```json
{
  "phone_number": "+44 20 7946 0958",
  "country_code": "GB"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "GB",
  "country_code": 44,
  "can_be_internationally_dialed": false,
  "e164_format": "+442079460958",
  "international_format": "+44 20 7946 0958",
  "national_format": "020 7946 0958",
  "rfc3966_format": "tel:+44-20-7946-0958",
  "number_type": "FIXED_LINE"
}
```

### Example 5: US toll-free number
**Request:**
```json
{
  "phone_number": "1-800-555-1234"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "US",
  "country_code": 1,
  "can_be_internationally_dialed": true,
  "e164_format": "+18005551234",
  "international_format": "+1 800-555-1234",
  "national_format": "(800) 555-1234",
  "rfc3966_format": "tel:+1-800-555-1234",
  "number_type": "TOLL_FREE"
}
```

### Example 6: Invalid phone number
**Request:**
```json
{
  "phone_number": "123"
}
```

**Response:**
```json
{
  "successfully_parsed": false,
  "is_valid": false,
  "is_possible": false,
  "region_code": null,
  "country_code": null,
  "can_be_internationally_dialed": false,
  "e164_format": null,
  "international_format": null,
  "national_format": null,
  "rfc3966_format": null,
  "number_type": "UNKNOWN"
}
```

### Example 7: Number too short
**Request:**
```json
{
  "phone_number": "555-1234",
  "country_code": "US"
}
```

**Response:**
```json
{
  "successfully_parsed": false,
  "is_valid": false,
  "is_possible": false,
  "region_code": null,
  "country_code": null,
  "can_be_internationally_dialed": false,
  "e164_format": null,
  "international_format": null,
  "national_format": null,
  "rfc3966_format": null,
  "number_type": "UNKNOWN"
}
```

### Example 8: Indian mobile number
**Request:**
```json
{
  "phone_number": "+91 98765 43210"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "IN",
  "country_code": 91,
  "can_be_internationally_dialed": true,
  "e164_format": "+919876543210",
  "international_format": "+91 98765 43210",
  "national_format": "098765 43210",
  "rfc3966_format": "tel:+91-98765-43210",
  "number_type": "MOBILE"
}
```

### Example 9: Number with extension (extension ignored)
**Request:**
```json
{
  "phone_number": "415-555-2671 ext. 123"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "US",
  "country_code": 1,
  "can_be_internationally_dialed": true,
  "e164_format": "+14155552671",
  "international_format": "+1 415-555-2671",
  "national_format": "(415) 555-2671",
  "rfc3966_format": "tel:+1-415-555-2671",
  "number_type": "FIXED_LINE_OR_MOBILE"
}
```

### Example 10: Default country code (US)
**Request:**
```json
{
  "phone_number": "650-253-0000"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "US",
  "country_code": 1,
  "can_be_internationally_dialed": true,
  "e164_format": "+16502530000",
  "international_format": "+1 650-253-0000",
  "national_format": "(650) 253-0000",
  "rfc3966_format": "tel:+1-650-253-0000",
  "number_type": "FIXED_LINE_OR_MOBILE"
}
```

### Example 11: Vanity number (letters converted to digits)
**Request:**
```json
{
  "phone_number": "1-800-FLOWERS"
}
```

**Response:**
```json
{
  "successfully_parsed": true,
  "is_valid": true,
  "is_possible": true,
  "region_code": "US",
  "country_code": 1,
  "can_be_internationally_dialed": true,
  "e164_format": "+18003569377",
  "international_format": "+1 800-356-9377",
  "national_format": "(800) 356-9377",
  "rfc3966_format": "tel:+1-800-356-9377",
  "number_type": "TOLL_FREE"
}
```
**Note**: Letters are automatically converted using standard telephone keypad mapping (ABC=2, DEF=3, etc.)

## Use Cases

1. **Lead Enrichment**: Standardize phone numbers from various sources into consistent format
2. **Contact Management**: Validate and format customer phone numbers
3. **International Sales**: Convert local numbers to international format for global dialing
4. **Data Quality**: Detect invalid phone numbers before storage
5. **SMS/Call Routing**: Identify mobile vs landline for proper routing
6. **Form Validation**: Real-time validation of phone number inputs
7. **CRM Integration**: Normalize numbers before syncing to CRM systems
8. **Analytics**: Identify geographic regions from phone numbers
9. **Compliance**: Ensure phone numbers meet regional formatting requirements
10. **Multi-region Support**: Handle phone numbers from customers worldwide

## Performance Considerations

- **Parsing Speed**: Utilizes Google's highly optimized libphonenumber library
- **Memory Usage**: Minimal - single number parsing in O(1) space
- **Validation Speed**: Sub-millisecond for most numbers
- **Library Size**: ~2MB metadata for all countries
- **Thread Safety**: Fully thread-safe for concurrent requests
- **Caching**: Library internally caches metadata for fast lookups

## Error Responses

### 400 Bad Request - Empty Phone Number
```json
{
  "message": "Key: 'NormalizePhoneNumberRequest.PhoneNumber' Error:Field validation for 'PhoneNumber' failed on the 'required' tag"
}
```

### 400 Bad Request - Whitespace Only
```json
{
  "message": "phone number cannot be empty or only whitespace"
}
```

### 400 Bad Request - Phone Number Too Long
```json
{
  "message": "Key: 'NormalizePhoneNumberRequest.PhoneNumber' Error:Field validation for 'PhoneNumber' failed on the 'max' tag"
}
```

### 400 Bad Request - Invalid Country Code
```json
{
  "message": "Key: 'NormalizePhoneNumberRequest.CountryCode' Error:Field validation for 'CountryCode' failed on the 'len' tag"
}
```

## Best Practices

1. **Specify Country Code**: Always provide country_code when you know the region for better accuracy
2. **Handle Parsing Failures**: Check `successfully_parsed` before using formatted outputs
3. **Validate Before Use**: Check `is_valid` for critical operations (SMS, calls)
4. **Store E.164**: Use `e164_format` for database storage - it's the international standard
5. **Display National**: Show `national_format` to users in their own country
6. **Show International**: Use `international_format` for international contexts
7. **Type Awareness**: Use `number_type` for routing (mobile for SMS, landline for calls)
8. **Batch Processing**: For large datasets, consider implementing rate limiting
9. **Error Handling**: Always have fallback logic for unparseable numbers
10. **Documentation**: Document which country codes your application supports

## Technical Details

### Library
- **Implementation**: [nyaruka/phonenumbers](https://github.com/nyaruka/phonenumbers)
- **Based on**: Google's libphonenumber
- **Coverage**: 200+ countries and territories
- **Metadata**: Updated regularly with new number ranges
- **Standards**: E.164, RFC3966, ITU-T recommendations

### Format Specifications
- **E.164**: ITU-T E.164 international standard (max 15 digits)
- **RFC3966**: IETF RFC 3966 for tel: URI scheme
- **National**: Country-specific formatting rules
- **International**: E.123 international notation

### Validation Levels
1. **Parsing**: Can the input be interpreted as a phone number?
2. **Possible**: Does the length match expected ranges?
3. **Valid**: Does it match known valid patterns for the region?

## Related Functions

- **Clean Domain**: Validate and clean web domains
- **Identify Email Type**: Classify email addresses
- **Extract URLs and Emails**: Extract contact information from text

## Limitations

1. **Extensions**: Extensions are parsed but not included in formatted output
2. **Short Codes**: May not validate correctly depending on region
3. **Emergency Numbers**: Emergency numbers (911, 112) may not validate
4. **Private/Internal**: Corporate internal extensions won't validate
5. **Future Numbers**: New number ranges require metadata updates
6. **Historical Numbers**: Very old, decommissioned formats may not parse

## Country Code Reference

Common ISO 3166-1 alpha-2 codes:
- **US**: United States
- **GB**: United Kingdom
- **CA**: Canada
- **AU**: Australia
- **IN**: India
- **DE**: Germany
- **FR**: France
- **JP**: Japan
- **CN**: China
- **BR**: Brazil

Full list: [ISO 3166-1 alpha-2](https://en.wikipedia.org/wiki/ISO_3166-1_alpha-2)
