package semantic_formatter

import (
	"github.com/texauhq/texau-v3-workflows/pkg/semantic_formatter/formatters"
)

// FormatAndValidateCellValue formats and validates a cell value based on semantic type.
// Returns:
//   - formattedValue: the formatted value (or original if skipFormatting or formatting failed)
//   - validationError: error message if invalid, empty string if valid
func FormatAndValidateCellValue(
	semanticType string,
	value string,
	skipFormatting bool,
) (formattedValue string, validationError string) {
	// If semanticType is empty or unknown, return value as-is with no error
	if semanticType == "" {
		return value, ""
	}

	// Check if semantic type exists in registry
	st, err := GetSemanticType(semanticType)
	if err != nil {
		// Registry load error - return as-is, no validation
		return value, ""
	}

	// If semantic type not found in registry, return as-is
	if st == nil {
		return value, ""
	}

	// Handle formatting and validation based on semantic type
	switch semanticType {
	case "email":
		return formatAndValidateEmail(value, skipFormatting)
	case "currency":
		return formatAndValidateCurrency(value, skipFormatting)
	case "url":
		return formatAndValidateURL(value, skipFormatting)
	case "date":
		return formatAndValidateDate(value, skipFormatting)
	case "phone":
		return formatAndValidatePhone(value, skipFormatting)
	case "postalCode":
		return formatAndValidatePostalCode(value, skipFormatting)
	case "linkedinProfileUrl", "companyLinkedinUrl":
		return formatAndValidateLinkedinURL(value, skipFormatting)
	case "twitterUrl":
		return formatAndValidateTwitterURL(value, skipFormatting)
	case "crunchbaseUrl":
		return formatAndValidateCrunchbaseURL(value, skipFormatting)
	case "companyDomain":
		return formatAndValidateDomain(value, skipFormatting)
	case "stockTicker":
		return formatAndValidateStockTicker(value, skipFormatting)
	case "employeeCount", "yearsExperience":
		return formatAndValidateInteger(value, skipFormatting)
	case "employeeRange":
		return formatAndValidateRange(value, skipFormatting)
	case "id":
		return formatAndValidateID(value, skipFormatting)
	case "number":
		return formatAndValidateNumber(value, skipFormatting)
	case "firstName":
		return formatAndValidateFirstName(value, skipFormatting)
	case "lastName":
		return formatAndValidateLastName(value, skipFormatting)
	case "fullName":
		return formatAndValidateFullName(value, skipFormatting)
	case "namePrefix":
		return formatAndValidateNamePrefix(value, skipFormatting)
	case "nameSuffix":
		return formatAndValidateNameSuffix(value, skipFormatting)
	default:
		// Unknown semantic type - return as-is, no validation
		return value, ""
	}
}

// formatAndValidateEmail handles email formatting and validation
func formatAndValidateEmail(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		// Skip formatting, but still validate
		if err := formatters.ValidateEmail(value); err != nil {
			return value, "Invalid email format. Example: name@example.com"
		}
		return value, ""
	}

	// Try to format
	formatted, err := formatters.FormatEmail(value)
	if err != nil {
		// Formatting failed = validation error
		return value, "Invalid email format. Example: name@example.com"
	}

	// Validate formatted result
	if err := formatters.ValidateEmail(formatted); err != nil {
		return value, "Invalid email format. Example: name@example.com"
	}

	return formatted, ""
}

// formatAndValidateCurrency handles currency formatting and validation
func formatAndValidateCurrency(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		// Skip formatting, but still validate
		if err := formatters.ValidateCurrency(value); err != nil {
			return value, "Invalid currency. Only numbers allowed. Example: 1234.50"
		}
		return value, ""
	}

	// Try to format
	formatted, err := formatters.FormatCurrency(value)
	if err != nil {
		// Formatting failed = validation error
		return value, "Invalid currency. Only numbers allowed. Example: 1234.50"
	}

	// Validate formatted result
	if err := formatters.ValidateCurrency(formatted); err != nil {
		return value, "Invalid currency. Only numbers allowed. Example: 1234.50"
	}

	return formatted, ""
}

// formatAndValidateURL handles URL formatting and validation
func formatAndValidateURL(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		// Skip formatting, but still validate
		if err := formatters.ValidateURL(value); err != nil {
			return value, "Invalid URL format. Example: https://example.com"
		}
		return value, ""
	}

	// Try to format
	formatted, err := formatters.FormatURL(value)
	if err != nil {
		// Formatting failed = validation error
		return value, "Invalid URL format. Example: https://example.com"
	}

	// Validate formatted result
	if err := formatters.ValidateURL(formatted); err != nil {
		return value, "Invalid URL format. Example: https://example.com"
	}

	return formatted, ""
}

// formatAndValidateDate handles date formatting and validation
func formatAndValidateDate(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		// Skip formatting, but still validate
		if err := formatters.ValidateDate(value); err != nil {
			return value, "Invalid date format. Example: 2025-01-15"
		}
		return value, ""
	}

	// Try to format
	formatted, err := formatters.FormatDate(value)
	if err != nil {
		// Formatting failed = validation error
		return value, "Invalid date format. Example: 2025-01-15"
	}

	// Validate formatted result
	if err := formatters.ValidateDate(formatted); err != nil {
		return value, "Invalid date format. Example: 2025-01-15"
	}

	return formatted, ""
}

// formatAndValidatePhone handles phone formatting and validation
func formatAndValidatePhone(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidatePhone(value); err != nil {
			return value, "Invalid phone number format. Example: +1234567890"
		}
		return value, ""
	}

	formatted, err := formatters.FormatPhone(value)
	if err != nil {
		return value, "Invalid phone number format. Example: +1234567890"
	}

	if err := formatters.ValidatePhone(formatted); err != nil {
		return value, "Invalid phone number format. Example: +1234567890"
	}

	return formatted, ""
}

// formatAndValidatePostalCode handles postal code formatting and validation
func formatAndValidatePostalCode(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidatePostalCode(value); err != nil {
			return value, "Invalid postal code format. Example: 12345 or SW1A 1AA"
		}
		return value, ""
	}

	formatted, err := formatters.FormatPostalCode(value)
	if err != nil {
		return value, "Invalid postal code format. Example: 12345 or SW1A 1AA"
	}

	if err := formatters.ValidatePostalCode(formatted); err != nil {
		return value, "Invalid postal code format. Example: 12345 or SW1A 1AA"
	}

	return formatted, ""
}

// formatAndValidateLinkedinURL handles LinkedIn URL formatting and validation
func formatAndValidateLinkedinURL(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateLinkedinURL(value); err != nil {
			return value, "Invalid LinkedIn URL format. Example: https://www.linkedin.com/in/username"
		}
		return value, ""
	}

	formatted, err := formatters.FormatLinkedinURL(value)
	if err != nil {
		return value, "Invalid LinkedIn URL format. Example: https://www.linkedin.com/in/username"
	}

	if err := formatters.ValidateLinkedinURL(formatted); err != nil {
		return value, "Invalid LinkedIn URL format. Example: https://www.linkedin.com/in/username"
	}

	return formatted, ""
}

// formatAndValidateTwitterURL handles Twitter URL formatting and validation
func formatAndValidateTwitterURL(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateTwitterURL(value); err != nil {
			return value, "Invalid Twitter URL format. Example: https://x.com/username"
		}
		return value, ""
	}

	formatted, err := formatters.FormatTwitterURL(value)
	if err != nil {
		return value, "Invalid Twitter URL format. Example: https://x.com/username"
	}

	if err := formatters.ValidateTwitterURL(formatted); err != nil {
		return value, "Invalid Twitter URL format. Example: https://x.com/username"
	}

	return formatted, ""
}

// formatAndValidateCrunchbaseURL handles Crunchbase URL formatting and validation
func formatAndValidateCrunchbaseURL(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateCrunchbaseURL(value); err != nil {
			return value, "Invalid Crunchbase URL format. Example: https://www.crunchbase.com/organization/company"
		}
		return value, ""
	}

	formatted, err := formatters.FormatCrunchbaseURL(value)
	if err != nil {
		return value, "Invalid Crunchbase URL format. Example: https://www.crunchbase.com/organization/company"
	}

	if err := formatters.ValidateCrunchbaseURL(formatted); err != nil {
		return value, "Invalid Crunchbase URL format. Example: https://www.crunchbase.com/organization/company"
	}

	return formatted, ""
}

// formatAndValidateDomain handles domain formatting and validation
func formatAndValidateDomain(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateDomain(value); err != nil {
			return value, "Invalid domain format. Example: example.com"
		}
		return value, ""
	}

	formatted, err := formatters.FormatDomain(value)
	if err != nil {
		return value, "Invalid domain format. Example: example.com"
	}

	if err := formatters.ValidateDomain(formatted); err != nil {
		return value, "Invalid domain format. Example: example.com"
	}

	return formatted, ""
}

// formatAndValidateStockTicker handles stock ticker formatting and validation
func formatAndValidateStockTicker(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateStockTicker(value); err != nil {
			return value, "Invalid stock ticker format. Example: AAPL"
		}
		return value, ""
	}

	formatted, err := formatters.FormatStockTicker(value)
	if err != nil {
		return value, "Invalid stock ticker format. Example: AAPL"
	}

	if err := formatters.ValidateStockTicker(formatted); err != nil {
		return value, "Invalid stock ticker format. Example: AAPL"
	}

	return formatted, ""
}

// formatAndValidateInteger handles integer formatting and validation
func formatAndValidateInteger(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateInteger(value); err != nil {
			return value, "Invalid integer format. Example: 123"
		}
		return value, ""
	}

	formatted, err := formatters.FormatInteger(value)
	if err != nil {
		return value, "Invalid integer format. Example: 123"
	}

	if err := formatters.ValidateInteger(formatted); err != nil {
		return value, "Invalid integer format. Example: 123"
	}

	return formatted, ""
}

// formatAndValidateRange handles range formatting and validation
func formatAndValidateRange(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateRange(value); err != nil {
			return value, "Invalid range format. Example: 10-50"
		}
		return value, ""
	}

	formatted, err := formatters.FormatRange(value)
	if err != nil {
		return value, "Invalid range format. Example: 10-50"
	}

	if err := formatters.ValidateRange(formatted); err != nil {
		return value, "Invalid range format. Example: 10-50"
	}

	return formatted, ""
}

// formatAndValidateID handles ID formatting and validation
func formatAndValidateID(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateID(value); err != nil {
			return value, "Invalid ID format. Example: 123 or abc-123-def"
		}
		return value, ""
	}

	formatted, err := formatters.FormatID(value)
	if err != nil {
		return value, "Invalid ID format. Example: 123 or abc-123-def"
	}

	if err := formatters.ValidateID(formatted); err != nil {
		return value, "Invalid ID format. Example: 123 or abc-123-def"
	}

	return formatted, ""
}

// formatAndValidateNumber handles number formatting and validation
func formatAndValidateNumber(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateNumber(value); err != nil {
			return value, "Invalid number format. Example: 123.45"
		}
		return value, ""
	}

	formatted, err := formatters.FormatNumber(value)
	if err != nil {
		return value, "Invalid number format. Example: 123.45"
	}

	if err := formatters.ValidateNumber(formatted); err != nil {
		return value, "Invalid number format. Example: 123.45"
	}

	return formatted, ""
}

// formatAndValidateFirstName handles first name formatting and validation
func formatAndValidateFirstName(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateFirstName(value); err != nil {
			return value, "Invalid first name format. Example: John"
		}
		return value, ""
	}

	formatted, err := formatters.FormatFirstName(value)
	if err != nil {
		return value, "Invalid first name format. Example: John"
	}

	if err := formatters.ValidateFirstName(formatted); err != nil {
		return value, "Invalid first name format. Example: John"
	}

	return formatted, ""
}

// formatAndValidateLastName handles last name formatting and validation
func formatAndValidateLastName(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateLastName(value); err != nil {
			return value, "Invalid last name format. Example: Smith"
		}
		return value, ""
	}

	formatted, err := formatters.FormatLastName(value)
	if err != nil {
		return value, "Invalid last name format. Example: Smith"
	}

	if err := formatters.ValidateLastName(formatted); err != nil {
		return value, "Invalid last name format. Example: Smith"
	}

	return formatted, ""
}

// formatAndValidateFullName handles full name formatting and validation
func formatAndValidateFullName(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateFullName(value); err != nil {
			return value, "Invalid full name format. Example: John Smith"
		}
		return value, ""
	}

	formatted, err := formatters.FormatFullName(value)
	if err != nil {
		return value, "Invalid full name format. Example: John Smith"
	}

	if err := formatters.ValidateFullName(formatted); err != nil {
		return value, "Invalid full name format. Example: John Smith"
	}

	return formatted, ""
}

// formatAndValidateNamePrefix handles name prefix formatting and validation
func formatAndValidateNamePrefix(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateNamePrefix(value); err != nil {
			return value, "Invalid name prefix format. Example: Mr. or Dr."
		}
		return value, ""
	}

	formatted, err := formatters.FormatNamePrefix(value)
	if err != nil {
		return value, "Invalid name prefix format. Example: Mr. or Dr."
	}

	if err := formatters.ValidateNamePrefix(formatted); err != nil {
		return value, "Invalid name prefix format. Example: Mr. or Dr."
	}

	return formatted, ""
}

// formatAndValidateNameSuffix handles name suffix formatting and validation
func formatAndValidateNameSuffix(value string, skipFormatting bool) (string, string) {
	if skipFormatting {
		if err := formatters.ValidateNameSuffix(value); err != nil {
			return value, "Invalid name suffix format. Example: Jr. or II"
		}
		return value, ""
	}

	formatted, err := formatters.FormatNameSuffix(value)
	if err != nil {
		return value, "Invalid name suffix format. Example: Jr. or II"
	}

	if err := formatters.ValidateNameSuffix(formatted); err != nil {
		return value, "Invalid name suffix format. Example: Jr. or II"
	}

	return formatted, ""
}
