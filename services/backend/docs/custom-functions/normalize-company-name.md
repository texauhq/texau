# Normalize Company Name

## Overview
Standardizes company names by removing corporate suffixes (Inc, LLC, Ltd, Corp, etc.) and optionally normalizing case to Title Case. Improves data consistency, facilitates accurate matching across datasets, and enhances overall data quality in workflows.

## Endpoint
```
POST /api/v1/custom-functions/normalize-company-name
```

## Request Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `company_name` | string | Yes | Company name to normalize (max 500 characters) |
| `normalize_case` | boolean | No | Convert ALL CAPS or all lowercase to Title Case. Defaults to `true` |

## Response

| Field | Type | Description |
|-------|------|-------------|
| `original_name` | string | The unmodified input company name |
| `normalized_name` | string | The cleaned and normalized company name |
| `removed_suffixes` | array | List of corporate suffixes that were removed |
| `case_normalized` | boolean | Whether case normalization was applied |
| `changes_applied` | boolean | Whether any changes were made to the original name |

## Functionality

### Suffix Removal
Removes 100+ common corporate suffixes including:

**US/International Full Forms:**
- Incorporated, Corporation, Limited Liability Company, Limited Liability Partnership
- Professional Limited Liability Company, Limited Partnership, Limited Company
- Public Limited Company, Private Limited Company, Professional Corporation
- Professional Association, Proprietary Limited, Sociedad Anónima
- Società per Azioni, Aktiengesellschaft, Gesellschaft mit beschränkter Haftung

**Abbreviations with Periods:**
- Inc., Corp., Ltd., L.L.C., LLC., L.L.P., LLP., L.P., P.L.L.C., PLLC.
- P.C., P.A., S.A., S.p.A., A.G., GmbH., Co., Pty., Pvt., N.V., B.V.

**Abbreviations without Periods:**
- Inc, Corp, Ltd, LLC, LLP, LP, PLLC, PC, PA, SA, SpA, AG, GmbH
- Co, Pty, Pvt, NV, BV, AB, AS, KK, YK, GK

**Common Generic Terms:**
- Limited, Company, Group, Holdings, Holding, International, Global, Worldwide
- Enterprises, Industries, Solutions, Services, Technologies, Tech, Systems
- Partners, Associates, Consulting, Consultants

**Suffix Detection Patterns:**
- Comma-separated: "Company Name, LLC"
- Space-separated: "Company Name Inc"
- Hyphen-separated: "Company Name-Corp"
- Multiple suffixes: "Company Name, LLC, Inc." (removes all)

### Case Normalization
When `normalize_case` is true (default):

**Converts ALL CAPS:**
- SALESFORCE → Salesforce
- IBM CORPORATION → IBM Corporation
- MICROSOFT INC → Microsoft

**Converts all lowercase:**
- salesforce → Salesforce
- microsoft inc → Microsoft
- google llc → Google

**Preserves Mixed Case:**
- Salesforce → Salesforce (unchanged)
- McDonald's → McDonald's (unchanged)
- eBay → eBay (unchanged)

**Smart Title Casing:**
- Articles remain lowercase: "of", "and", "the", "in", "for", etc. (except first word)
- Known acronyms stay uppercase: AI, API, AWS, IBM, SAP, USA, UK, UAE, CRM, ERP, CEO, CFO, CTO, IT, HR, SEO, UX, UI, IoT, SaaS, PaaS, IaaS
- Apostrophes handled correctly: "McDonald's", "O'Reilly"

## Edge Cases and Validations

### Input Validation
- **Empty name**: Returns error "company name cannot be empty or only whitespace"
- **Whitespace only**: Trimmed and rejected as empty
- **Maximum length**: 500 characters
- **Trimming**: Leading/trailing whitespace automatically removed
- **Special characters**: Leading/trailing special characters and emojis removed
- **Emoji handling**: Emojis at start/end automatically stripped (e.g., "🚀 Tesla Inc" → "Tesla")
- **Empty after normalization**: Returns error if name becomes empty after cleanup (e.g., "Inc", "🚀 LLC ®")

### Suffix Removal Edge Cases
- **Multiple suffixes**: Removes all detected suffixes iteratively
- **Case insensitive**: Matches suffixes regardless of case (inc, Inc, INC all match)
- **Punctuation cleanup**: Removes trailing punctuation after suffix removal
- **Name-only companies**: If name IS the suffix (e.g., "Limited"), returns as-is
- **Partial matches**: Only removes suffixes at end of name, not mid-name
- **International suffixes**: Handles Spanish (S.A.), Italian (S.p.A.), German (GmbH, AG)

### Case Normalization Edge Cases
- **Mixed case input**: Preserved unchanged (e.g., "eBay Inc" → "eBay")
- **All caps with acronyms**: "IBM CLOUD SERVICES" → "IBM Cloud Services"
- **Lowercase with acronyms**: "ibm cloud services" → "IBM Cloud Services"
- **Special characters**: Preserves apostrophes, hyphens, ampersands correctly
- **Numbers**: Preserved as-is (e.g., "3M Company" → "3M")
- **Disable normalization**: Set `normalize_case: false` to skip case changes

### Multiple Suffixes Handling
The function iteratively removes suffixes up to 10 times to handle cases like:
- "Company Name, LLC, Inc." → "Company Name"
- "Company Name Inc Corp" → "Company Name"
- "Company Name Ltd Company" → "Company Name"

### Trailing Punctuation
After suffix removal, trailing punctuation is cleaned up:
- "Company Name, " → "Company Name"
- "Company Name." → "Company Name"
- "Company Name;" → "Company Name"

## Examples

### Example 1: Remove common suffix with case normalization
**Request:**
```json
{
  "company_name": "SALESFORCE INC"
}
```

**Response:**
```json
{
  "original_name": "SALESFORCE INC",
  "normalized_name": "Salesforce",
  "removed_suffixes": ["INC"],
  "case_normalized": true,
  "changes_applied": true
}
```

### Example 2: Remove suffix, preserve mixed case
**Request:**
```json
{
  "company_name": "McDonald's Corporation"
}
```

**Response:**
```json
{
  "original_name": "McDonald's Corporation",
  "normalized_name": "McDonald's",
  "removed_suffixes": ["Corporation"],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 3: Multiple suffixes with comma separation
**Request:**
```json
{
  "company_name": "Acme Industries, LLC, Inc."
}
```

**Response:**
```json
{
  "original_name": "Acme Industries, LLC, Inc.",
  "normalized_name": "Acme Industries",
  "removed_suffixes": ["LLC", "Inc."],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 4: All lowercase with case normalization
**Request:**
```json
{
  "company_name": "microsoft corporation"
}
```

**Response:**
```json
{
  "original_name": "microsoft corporation",
  "normalized_name": "Microsoft",
  "removed_suffixes": ["corporation"],
  "case_normalized": true,
  "changes_applied": true
}
```

### Example 5: Preserve acronym in title case
**Request:**
```json
{
  "company_name": "IBM CLOUD SERVICES LLC"
}
```

**Response:**
```json
{
  "original_name": "IBM CLOUD SERVICES LLC",
  "normalized_name": "IBM Cloud Services",
  "removed_suffixes": ["LLC"],
  "case_normalized": true,
  "changes_applied": true
}
```

### Example 6: International suffix (German)
**Request:**
```json
{
  "company_name": "Siemens AG"
}
```

**Response:**
```json
{
  "original_name": "Siemens AG",
  "normalized_name": "Siemens",
  "removed_suffixes": ["AG"],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 7: Disable case normalization
**Request:**
```json
{
  "company_name": "TESLA INC",
  "normalize_case": false
}
```

**Response:**
```json
{
  "original_name": "TESLA INC",
  "normalized_name": "TESLA",
  "removed_suffixes": ["INC"],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 8: No changes needed
**Request:**
```json
{
  "company_name": "Apple"
}
```

**Response:**
```json
{
  "original_name": "Apple",
  "normalized_name": "Apple",
  "removed_suffixes": [],
  "case_normalized": false,
  "changes_applied": false
}
```

### Example 9: Suffix with period
**Request:**
```json
{
  "company_name": "Google Inc."
}
```

**Response:**
```json
{
  "original_name": "Google Inc.",
  "normalized_name": "Google",
  "removed_suffixes": ["Inc."],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 10: Generic term removal
**Request:**
```json
{
  "company_name": "Oracle Systems International"
}
```

**Response:**
```json
{
  "original_name": "Oracle Systems International",
  "normalized_name": "Oracle",
  "removed_suffixes": ["Systems", "International"],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 11: Lowercase with articles
**Request:**
```json
{
  "company_name": "bank of america corporation"
}
```

**Response:**
```json
{
  "original_name": "bank of america corporation",
  "normalized_name": "Bank of America",
  "removed_suffixes": ["corporation"],
  "case_normalized": true,
  "changes_applied": true
}
```

### Example 12: Mixed case preserved
**Request:**
```json
{
  "company_name": "eBay Inc"
}
```

**Response:**
```json
{
  "original_name": "eBay Inc",
  "normalized_name": "eBay",
  "removed_suffixes": ["Inc"],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 13: Emoji and special characters removed
**Request:**
```json
{
  "company_name": "🚀 Tesla Inc ®"
}
```

**Response:**
```json
{
  "original_name": "🚀 Tesla Inc ®",
  "normalized_name": "Tesla",
  "removed_suffixes": ["Inc"],
  "case_normalized": false,
  "changes_applied": true
}
```

### Example 14: Unicode characters preserved
**Request:**
```json
{
  "company_name": "Café Solutions Inc"
}
```

**Response:**
```json
{
  "original_name": "Café Solutions Inc",
  "normalized_name": "Café Solutions",
  "removed_suffixes": ["Inc"],
  "case_normalized": false,
  "changes_applied": true
}
```

## Use Cases

1. **Data Deduplication**: Standardize company names before matching to identify duplicates
2. **CRM Integration**: Normalize company names before importing into CRM systems
3. **Lead Enrichment**: Clean company names from various sources for consistency
4. **Database Normalization**: Standardize company names across datasets
5. **Search and Matching**: Improve search accuracy by removing legal suffixes
6. **Data Quality**: Maintain consistent company name formatting across workflows
7. **Analytics**: Group and analyze companies by normalized names
8. **API Integration**: Standardize company names before sending to external APIs
9. **Report Generation**: Display clean company names in reports and dashboards
10. **Data Migration**: Normalize company names during system migrations

## Best Practices

1. **Default Case Normalization**: Keep `normalize_case: true` (default) for most use cases
2. **Preserve Branding**: Set `normalize_case: false` when preserving brand-specific casing (e.g., "eBay")
3. **Check Changes**: Review `changes_applied` and `removed_suffixes` to understand modifications
4. **Handle Empty Results**: Validate that `normalized_name` is not empty after normalization
5. **Combine with Deduplication**: Use with "Normalize and Deduplicate List" for batch processing
6. **Store Original**: Keep `original_name` for reference and audit trails
7. **International Names**: Function handles global company suffixes (German, Spanish, Italian, etc.)
8. **Acronyms**: Trust the built-in acronym list for common tech companies (IBM, SAP, AWS, etc.)
9. **Multiple Suffixes**: Function automatically handles stacked suffixes
10. **Whitespace**: Input is automatically trimmed, no need to pre-process

## Performance Considerations

- **Suffix List**: 100+ suffixes checked iteratively
- **Max Iterations**: Up to 10 suffix removal passes to handle multiple suffixes
- **Case Detection**: O(1) check for all-uppercase or all-lowercase
- **Title Casing**: O(n) where n is number of words
- **Memory**: Minimal overhead (~1KB per company name)
- **Processing Time**: Sub-millisecond for most company names
- **Batch Processing**: Can process thousands per second

## Error Responses

### 400 Bad Request - Empty Company Name
```json
{
  "message": "Key: 'NormalizeCompanyNameRequest.CompanyName' Error:Field validation for 'CompanyName' failed on the 'required' tag"
}
```

### 400 Bad Request - Whitespace Only
```json
{
  "message": "company name cannot be empty or only whitespace"
}
```

### 400 Bad Request - Company Name Too Long
```json
{
  "message": "Key: 'NormalizeCompanyNameRequest.CompanyName' Error:Field validation for 'CompanyName' failed on the 'max' tag"
}
```

## Technical Details

### Suffix Matching Algorithm
1. Iterates through comprehensive suffix list (100+ entries)
2. Checks for comma, space, and hyphen separators
3. Performs case-insensitive matching at end of string
4. Removes suffix and trims whitespace
5. Repeats until no more suffixes found (max 10 iterations)
6. Cleans up trailing punctuation

### Case Normalization Algorithm
1. Detects if input is all-uppercase or all-lowercase
2. Preserves mixed-case input unchanged
3. Applies title case with smart word handling:
   - Articles/conjunctions lowercase (except first word)
   - Known acronyms remain uppercase
   - Apostrophes handled correctly (McDonald's)
4. Returns normalized result

### Supported Suffixes Categories
- **US Business Entities**: Inc, Corp, LLC, LLP, LP, PC, PA, PLLC
- **UK/Commonwealth**: Ltd, Limited, PLC, Proprietary, Pty, Pvt
- **European**: AG, GmbH, SA, SpA, NV, BV, AB, AS
- **Asian**: KK, YK, GK (Japanese)
- **Generic Terms**: Company, Group, Holdings, International, Global, Services, etc.

### Smart Title Casing Rules
- **Lowercase articles**: a, an, and, as, at, but, by, for, from, in, of, on, or, the, to, with
- **Uppercase acronyms**: AI, API, AWS, CRM, ERP, IBM, SAP, IT, HR, SEO, SaaS, IoT (40+ acronyms)
- **First word**: Always capitalized regardless of article rules
- **Apostrophes**: Each part capitalized (e.g., O'Reilly → O'Reilly)

## Related Functions

- **Normalize and Deduplicate List**: Process lists of company names
- **Clean Domain**: Extract clean domain from company website
- **Identify Email Type**: Classify email addresses by company domain

## Limitations

1. **Name-Only Companies**: If company name is just a suffix (e.g., "Limited"), returns as-is
2. **Mid-Name Suffixes**: Only removes suffixes at end of name (e.g., "Limited Brands" keeps "Limited")
3. **Acronym List**: Limited to ~40 common tech/business acronyms
4. **Language Support**: Optimized for English, some support for European languages
5. **Brand-Specific Casing**: May not preserve all brand-specific casing (e.g., "iPod" → "Ipod")
6. **Short Names**: Very short company names (1-2 chars) may not normalize well
7. **Numbers**: Numeric company names handled but not specially formatted
8. **Special Characters**: Preserves most special characters but may clean some punctuation

## Suffix Reference

### Complete List of Removed Suffixes

**Full Forms (16):**
Incorporated, Corporation, Limited Liability Company, Limited Liability Partnership, Professional Limited Liability Company, Limited Partnership, Limited Company, Public Limited Company, Private Limited Company, Professional Corporation, Professional Association, Proprietary Limited, Sociedad Anónima, Società per Azioni, Aktiengesellschaft, Gesellschaft mit beschränkter Haftung

**Abbreviations with Periods (21):**
Inc., Corp., Ltd., L.L.C., LLC., L.L.P., LLP., L.P., P.L.L.C., PLLC., P.C., P.A., S.A., S.p.A., A.G., GmbH., Co., Pty., Pvt., N.V., B.V.

**Abbreviations without Periods (24):**
Inc, Corp, Ltd, LLC, LLP, LP, PLLC, PC, PA, SA, SpA, AG, GmbH, Co, Pty, Pvt, NV, BV, AB, AS, KK, YK, GK

**Generic Terms (20):**
Limited, Company, Group, Holdings, Holding, International, Global, Worldwide, Enterprises, Industries, Solutions, Services, Technologies, Tech, Systems, Partners, Associates, Consulting, Consultants

**Total: 81+ unique suffixes** (some variations with/without periods)
