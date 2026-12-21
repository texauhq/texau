# Identify Email Type and Extract Company Domain

## Overview
The Identify Email Type function analyzes email addresses to extract domain information, identify the email provider, and classify the email type (personal, company, or education). This is useful for lead qualification, customer segmentation, and data enrichment.

## Endpoint
```
POST /api/v1/custom-functions/identify-email-type
```

## Request Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `email` | string | Yes | Valid email address to analyze |

## Response

| Field | Type | Description |
|-------|------|-------------|
| `guessed_name` | string | Inferred name from email username |
| `address` | string | Original email address |
| `username` | string | Local part of email (before @) |
| `domain` | string | Domain portion (after @) |
| `email_provider` | string | Identified service provider name |
| `is_gmail` | boolean | True if Gmail or GoogleMail |
| `is_hotmail` | boolean | True if Hotmail/Outlook/Live/MSN |
| `is_yahoo` | boolean | True if Yahoo/Ymail/Rocketmail |
| `is_icloud` | boolean | True if iCloud/Me/Mac |
| `is_proton` | boolean | True if Proton Mail |
| `is_yandex` | boolean | True if Yandex |
| `is_likely_education_email` | boolean | True if from educational institution |
| `is_likely_personal_email` | boolean | True if from personal email provider |
| `is_likely_company_email` | boolean | True if from company domain |

## Functionality

### Email Type Classification

The function categorizes emails into three mutually exclusive types:

1. **Education Email** (`is_likely_education_email: true`)
   - Domains ending in `.edu` (US)
   - Domains ending in `.ac.uk` (UK)
   - International education domains (`.edu.au`, `.edu.cn`, `.ac.in`, etc.)
   - 20+ education TLD patterns recognized

2. **Personal Email** (`is_likely_personal_email: true`)
   - Gmail, Hotmail, Yahoo, iCloud, Proton, Yandex
   - AOL, Mail.com, Zoho, GMX, FastMail
   - 25+ personal email providers recognized

3. **Company Email** (`is_likely_company_email: true`)
   - Any domain that is neither education nor personal
   - Typically custom company domains

### Name Guessing Logic

The function attempts to extract a human-readable name from the email username:

1. Replaces common separators (`.`, `_`, `-`, `+`) with spaces
2. Removes numbers and special characters
3. Title-cases each word
4. Returns original username if parsing fails

**Examples:**
- `john.doe@company.com` → `"John Doe"`
- `jane_smith123@company.com` → `"Jane Smith"`
- `robert-williams@company.com` → `"Robert Williams"`
- `admin@company.com` → `"Admin"`

### Email Provider Identification

The function identifies specific email providers:

**Gmail**: `gmail.com`, `googlemail.com`

**Hotmail/Outlook**: `hotmail.com`, `outlook.com`, `live.com`, `msn.com`, and international variants (`.co.uk`, `.fr`, `.de`, `.it`, `.es`)

**Yahoo**: `yahoo.com`, `yahoo.co.uk`, `yahoo.fr`, `ymail.com`, `rocketmail.com`, and other international variants

**iCloud**: `icloud.com`, `me.com`, `mac.com`

**Proton Mail**: `protonmail.com`, `proton.me`, `pm.me`

**Yandex**: `yandex.com`, `yandex.ru`, `ya.ru`

**Other Personal Providers**: AOL, Mail.com, Zoho, GMX, FastMail, Hey, Tutanota, and 15+ more

## Edge Cases and Validations

### Input Validation
- **Empty email**: Returns 400 error
- **Whitespace only**: Returns error "email cannot be empty or only whitespace"
- **Invalid format**: Returns error if email doesn't contain exactly one `@`
- **Multiple @ symbols**: Returns 400 error via Gin validation
- **Missing username**: Email like `@domain.com` returns error "email username cannot be empty"
- **Missing domain**: Email like `user@` returns error "email domain cannot be empty"
- **Email format validation**: Uses Gin's built-in email validation (`binding:"email"`)
- **Whitespace trimming**: Leading/trailing whitespace automatically removed
- **Case handling**: Domain normalized to lowercase for matching, original email preserved in response

### Username Parsing
- **Numbers removed**: `user123` → `"User"`
- **Separators replaced**: `.`, `_`, `-`, `+` converted to spaces
- **Special characters**: Removed during name guessing
- **Empty result**: Returns original username if parsing fails
- **Title casing**: Each word capitalized

### Provider Detection
- **International domains**: Recognizes country-specific variants (`.co.uk`, `.fr`, `.de`, etc.)
- **Multiple domains per provider**: Handles all common aliases (e.g., `me.com`, `mac.com` for iCloud)
- **Unknown providers**: Returns `"Other"` as provider name
- **Case insensitive**: Domain matching is case-insensitive

### Classification Logic
- **Mutually exclusive**: Only one type flag is true (personal, company, or education)
- **Priority order**: Education → Personal → Company
- **Default behavior**: Unknown domains classified as company
- **No ambiguity**: Clear classification for all inputs

## Examples

### Example 1: Gmail Personal Email
**Request:**
```json
{
  "email": "john.doe@gmail.com"
}
```

**Response:**
```json
{
  "guessed_name": "John Doe",
  "address": "john.doe@gmail.com",
  "username": "john.doe",
  "domain": "gmail.com",
  "email_provider": "Gmail",
  "is_gmail": true,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": true,
  "is_likely_company_email": false
}
```

### Example 2: Company Email
**Request:**
```json
{
  "email": "jane.smith@company.com"
}
```

**Response:**
```json
{
  "guessed_name": "Jane Smith",
  "address": "jane.smith@company.com",
  "username": "jane.smith",
  "domain": "company.com",
  "email_provider": "Other",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": false,
  "is_likely_company_email": true
}
```

### Example 3: Education Email
**Request:**
```json
{
  "email": "student@university.edu"
}
```

**Response:**
```json
{
  "guessed_name": "Student",
  "address": "student@university.edu",
  "username": "student",
  "domain": "university.edu",
  "email_provider": "Education",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": true,
  "is_likely_personal_email": false,
  "is_likely_company_email": false
}
```

### Example 4: Hotmail with Numbers
**Request:**
```json
{
  "email": "robert_williams123@hotmail.com"
}
```

**Response:**
```json
{
  "guessed_name": "Robert Williams",
  "address": "robert_williams123@hotmail.com",
  "username": "robert_williams123",
  "domain": "hotmail.com",
  "email_provider": "Hotmail/Outlook",
  "is_gmail": false,
  "is_hotmail": true,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": true,
  "is_likely_company_email": false
}
```

### Example 5: Yahoo International
**Request:**
```json
{
  "email": "user@yahoo.co.uk"
}
```

**Response:**
```json
{
  "guessed_name": "User",
  "address": "user@yahoo.co.uk",
  "username": "user",
  "domain": "yahoo.co.uk",
  "email_provider": "Yahoo",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": true,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": true,
  "is_likely_company_email": false
}
```

### Example 6: iCloud Email
**Request:**
```json
{
  "email": "user@icloud.com"
}
```

**Response:**
```json
{
  "guessed_name": "User",
  "address": "user@icloud.com",
  "username": "user",
  "domain": "icloud.com",
  "email_provider": "iCloud",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": true,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": true,
  "is_likely_company_email": false
}
```

### Example 7: UK University
**Request:**
```json
{
  "email": "professor@cambridge.ac.uk"
}
```

**Response:**
```json
{
  "guessed_name": "Professor",
  "address": "professor@cambridge.ac.uk",
  "username": "professor",
  "domain": "cambridge.ac.uk",
  "email_provider": "Education",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": true,
  "is_likely_personal_email": false,
  "is_likely_company_email": false
}
```

### Example 8: Proton Mail
**Request:**
```json
{
  "email": "secure.user@proton.me"
}
```

**Response:**
```json
{
  "guessed_name": "Secure User",
  "address": "secure.user@proton.me",
  "username": "secure.user",
  "domain": "proton.me",
  "email_provider": "Proton Mail",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": true,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": true,
  "is_likely_company_email": false
}
```

### Example 9: Complex Username
**Request:**
```json
{
  "email": "first.middle.last+tag@company.com"
}
```

**Response:**
```json
{
  "guessed_name": "First Middle Last Tag",
  "address": "first.middle.last+tag@company.com",
  "username": "first.middle.last+tag",
  "domain": "company.com",
  "email_provider": "Other",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": false,
  "is_likely_company_email": true
}
```

### Example 10: AOL Email
**Request:**
```json
{
  "email": "user@aol.com"
}
```

**Response:**
```json
{
  "guessed_name": "User",
  "address": "user@aol.com",
  "username": "user",
  "domain": "aol.com",
  "email_provider": "Other",
  "is_gmail": false,
  "is_hotmail": false,
  "is_yahoo": false,
  "is_icloud": false,
  "is_proton": false,
  "is_yandex": false,
  "is_likely_education_email": false,
  "is_likely_personal_email": true,
  "is_likely_company_email": false
}
```

## Use Cases

1. **Lead Qualification**: Filter out personal emails to focus on business contacts
2. **Customer Segmentation**: Categorize users by email type for targeted marketing
3. **Data Enrichment**: Extract names and domains from email addresses
4. **Email Validation**: Verify email format and identify provider
5. **CRM Integration**: Enhance contact records with email type information
6. **Student Verification**: Identify educational institution emails
7. **Spam Detection**: Classify emails by provider for filtering rules

## Recognized Email Providers

### Personal Email Providers (25+)
- Gmail (gmail.com, googlemail.com)
- Hotmail/Outlook (15+ domains)
- Yahoo (10+ domains)
- iCloud (icloud.com, me.com, mac.com)
- Proton Mail (protonmail.com, proton.me, pm.me)
- Yandex (yandex.com, yandex.ru, ya.ru)
- AOL (aol.com, aim.com)
- Mail.com network (mail.com, email.com, usa.com, myself.com)
- Zoho (zoho.com, zohomail.com)
- GMX (gmx.com, gmx.net, gmx.de, gmx.fr)
- FastMail (fastmail.com, fastmail.fm)
- Other: Inbox.com, Hey, Tutanota, Hushmail, Runbox, Posteo, Mailfence, Disroot

### Education Domains (20+ TLDs)
- United States: `.edu`
- United Kingdom: `.ac.uk`
- Australia: `.edu.au`
- China: `.edu.cn`
- India: `.edu.in`, `.ac.in`
- Singapore: `.edu.sg`
- Malaysia: `.edu.my`
- New Zealand: `.ac.nz`
- Hong Kong: `.edu.hk`
- Japan: `.ac.jp`
- Philippines: `.edu.ph`
- South Africa: `.ac.za`
- Pakistan: `.edu.pk`
- Bangladesh: `.edu.bd`
- Israel: `.ac.il`
- Egypt: `.edu.eg`
- South Korea: `.ac.kr`
- Taiwan: `.edu.tw`
- Thailand: `.ac.th`

## Error Responses

### 400 Bad Request - Invalid Email Format
```json
{
  "message": "Key: 'IdentifyEmailTypeRequest.Email' Error:Field validation for 'Email' failed on the 'email' tag"
}
```
**Triggered by**: Invalid email formats like `notanemail`, `user domain.com`, `user @domain.com`, `user@@domain.com`

### 400 Bad Request - Missing Email
```json
{
  "message": "Key: 'IdentifyEmailTypeRequest.Email' Error:Field validation for 'Email' failed on the 'required' tag"
}
```
**Triggered by**: Empty request body or missing `email` field

### 400 Bad Request - Whitespace Only
```json
{
  "message": "email cannot be empty or only whitespace"
}
```
**Triggered by**: Email containing only whitespace characters

### 400 Bad Request - Invalid Format (Missing @)
```json
{
  "message": "invalid email format"
}
```
**Triggered by**: Email without `@` symbol or with multiple `@` symbols

### 400 Bad Request - Missing Username
```json
{
  "message": "email username cannot be empty"
}
```
**Triggered by**: Email like `@domain.com`

### 400 Bad Request - Missing Domain
```json
{
  "message": "email domain cannot be empty"
}
```
**Triggered by**: Email like `user@`

## Best Practices

1. **Lead Filtering**: Use `is_likely_company_email` to filter B2B leads
2. **Personalization**: Use `guessed_name` for email personalization
3. **Segmentation**: Separate campaigns by email type
4. **Validation**: Always validate email format before processing
5. **Privacy**: Handle personal emails according to privacy regulations
6. **Fallback**: Use `email_provider: "Other"` as catch-all for unknown providers
7. **Name Parsing**: Don't rely solely on `guessed_name` for critical operations

## Performance Considerations

- **Execution Time**: O(1) - Constant time for all lookups
- **Memory Usage**: Minimal - Uses pre-defined lists
- **No External API**: All processing done locally
- **Case Insensitive**: Domain matching is case-insensitive
- **Validation**: Built-in email format validation

## Related Functions

- **Clean Domain**: Extract and validate domains from URLs
- **Normalize and Deduplicate List**: Clean email lists before processing
