package formatters

import (
	"fmt"
	"regexp"
	"strings"
)

// Valid name suffixes
var validSuffixes = map[string]string{
	"jr":      "Jr.",
	"junior":  "Jr.",
	"sr":      "Sr.",
	"senior":  "Sr.",
	"ii":      "II",
	"iii":     "III",
	"iv":      "IV",
	"v":       "V",
	"vi":      "VI",
	"vii":     "VII",
	"viii":    "VIII",
	"ix":      "IX",
	"x":       "X",
	"esq":     "Esq.",
	"esquire": "Esq.",
	"phd":     "Ph.D.",
	"md":      "M.D.",
	"dds":     "D.D.S.",
	"dvm":     "D.V.M.",
	"cpa":     "CPA",
	"pe":      "P.E.",
	"cfa":     "CFA",
}

// Suffix regex: allows letters, dots, numbers, and Roman numerals
var suffixRegex = regexp.MustCompile(`^[a-zA-Z0-9\.]+$`)

// FormatNameSuffix formats a name suffix by standardizing to common format
func FormatNameSuffix(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty name suffix")
	}

	// Convert to lowercase for lookup
	lower := strings.ToLower(trimmed)

	// Remove trailing period if present for lookup
	lookupKey := strings.TrimSuffix(lower, ".")

	// Check if it's a valid suffix
	if standard, ok := validSuffixes[lookupKey]; ok {
		return standard, nil
	}

	// Handle Roman numerals (I, II, III, IV, V, etc.)
	if isRomanNumeral(trimmed) {
		return strings.ToUpper(trimmed), nil
	}

	// If not in our list but matches pattern, format appropriately
	if suffixRegex.MatchString(trimmed) {
		// For numeric suffixes, keep as-is
		if regexp.MustCompile(`^\d+$`).MatchString(trimmed) {
			return trimmed, nil
		}

		// For letter-based suffixes, capitalize appropriately
		upper := strings.ToUpper(trimmed)
		// If it's a short abbreviation (1-3 letters), add period if needed
		if len(upper) <= 3 && !strings.HasSuffix(upper, ".") {
			// Check if it should have a period (common abbreviations)
			if strings.HasSuffix(upper, "R") || strings.HasSuffix(upper, "S") {
				// Jr., Sr. already handled above
			} else if len(upper) == 2 || len(upper) == 3 {
				upper += "."
			}
		}

		return upper, nil
	}

	return "", fmt.Errorf("invalid name suffix format")
}

// ValidateNameSuffix validates a name suffix format
func ValidateNameSuffix(value string) error {
	if value == "" {
		return fmt.Errorf("name suffix cannot be empty")
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("name suffix cannot be empty")
	}

	// Convert to lowercase for lookup
	lower := strings.ToLower(trimmed)
	lookupKey := strings.TrimSuffix(lower, ".")

	// Check if it's a valid suffix
	if _, ok := validSuffixes[lookupKey]; ok {
		return nil
	}

	// Check if it's a Roman numeral
	if isRomanNumeral(trimmed) {
		return nil
	}

	// Check if it matches the pattern
	if suffixRegex.MatchString(trimmed) {
		return nil
	}

	return fmt.Errorf("invalid name suffix format")
}

// isRomanNumeral checks if a string is a valid Roman numeral
func isRomanNumeral(s string) bool {
	upper := strings.ToUpper(s)
	// Valid Roman numerals: I, II, III, IV, V, VI, VII, VIII, IX, X, etc.
	romanRegex := regexp.MustCompile(`^[IVXLCDM]+$`)
	if !romanRegex.MatchString(upper) {
		return false
	}

	// Basic validation: check for invalid patterns
	// This is a simplified check - full validation would be more complex
	invalidPatterns := []string{
		"IIII", "VV", "XXXX", "LL", "CCCC", "DD", "MMMM",
		"IL", "IC", "ID", "IM",
		"VX", "VL", "VC", "VD", "VM",
		"XD", "XM",
		"LC", "LD", "LM",
		"DM",
	}

	for _, pattern := range invalidPatterns {
		if strings.Contains(upper, pattern) {
			return false
		}
	}

	return true
}
