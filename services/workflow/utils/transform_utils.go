package utils

import (
	"fmt"
	"net/url"
	"strings"
)

// applyReplace replaces the first occurrence of old with newStr in value.
func applyReplace(value, old, newStr string) string {
	return strings.Replace(value, old, newStr, 1)
}

// applyReplaceAll replaces all occurrences of old with newStr in value.
func applyReplaceAll(value, old, newStr string) string {
	return strings.ReplaceAll(value, old, newStr)
}

// applyUpper converts the value to uppercase.
func applyUpper(value string) string {
	return strings.ToUpper(value)
}

// applyLower converts the value to lowercase.
func applyLower(value string) string {
	return strings.ToLower(value)
}

// applyTrim trims the leading and trailing characters of cutset from value.
func applyTrim(value, cutset string) string {
	return strings.Trim(value, cutset)
}

// applySubstr returns a substring of value starting at index start with length length.
func applySubstr(value string, start, length int) string {
	if start < 0 || start >= len(value) || length < 0 {
		return ""
	}
	end := start + length
	if end > len(value) {
		end = len(value)
	}
	return value[start:end]
}

// applyConcatLeft concatenates val1 and val.
func applyConcatLeft(val, val1 string) string {
	return val1 + val
}

// applyConcatRight concatenates val and val1.
func applyConcatRight(val, val1 string) string {
	return val + val1
}

// parseArgs parses function arguments from a string like "REPLACE('a','b')".
func parseArgs(fn string) []string {
	start := strings.Index(fn, "(")
	end := strings.LastIndex(fn, ")")
	if start == -1 || end == -1 || end <= start {
		return nil
	}

	argStr := fn[start+1 : end]
	var args []string
	var current strings.Builder
	inQuote := false

	for i := 0; i < len(argStr); i++ {
		char := argStr[i]
		if char == '\'' {
			inQuote = !inQuote
			current.WriteByte(char)
		} else if char == ',' && !inQuote {
			args = append(args, strings.Trim(strings.TrimSpace(current.String()), "'"))
			current.Reset()
		} else {
			current.WriteByte(char)
		}
	}

	args = append(args, strings.Trim(strings.TrimSpace(current.String()), "'"))
	return args
}

func applyIf(value, condition, trueVal, falseVal string) string {
	if value == condition {
		return trueVal
	}
	return falseVal
}

// applyEncode percent-encodes all special characters in value for safe use in a URL query parameter.
// All reserved/special characters are encoded (e.g. ':' → %3A, '/' → %2F, '"' → %22, '(' → %28, ')' → %29).
// Spaces are encoded as %20 (not +).
// Example: `site: linkedin.com/in ("TexAu") ("CEO")` → `site%3A%20linkedin.com%2Fin%20%28%22TexAu%22%29%20%28%22CEO%22%29`
func applyEncode(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

// applyInsert inserts insertStr into value at position pos (0-based, byte index).
// If pos <= 0, insertStr is prepended. If pos >= len(value), it is appended.
// Example: INSERT('2','-') on '03032026' → '03-032026'
func applyInsert(value string, pos int, insertStr string) string {
	if pos <= 0 {
		return insertStr + value
	}
	if pos >= len(value) {
		return value + insertStr
	}
	return value[:pos] + insertStr + value[pos:]
}

// applyRemoveAfter removes everything at and after the first occurrence of delimiter in value.
// If delimiter is not found, value is returned unchanged.
// Example: REMOVEAFTER('https://example.com?q=foo&sessionId=abc','&sessionId') → 'https://example.com?q=foo'
func applyRemoveAfter(value, delimiter string) string {
	if idx := strings.Index(value, delimiter); idx != -1 {
		return value[:idx]
	}
	return value
}

// applyRemoveBefore removes everything before the first occurrence of delimiter in value (delimiter is kept).
// If delimiter is not found, value is returned unchanged.
// Example: REMOVEBEFORE('https://example.com?q=foo&sessionId=abc','&sessionId') → '&sessionId=abc'
func applyRemoveBefore(value, delimiter string) string {
	if idx := strings.Index(value, delimiter); idx != -1 {
		return value[idx:]
	}
	return value
}

// ApplyTransforms applies a list of string transform functions to the input value.
// example : "transforms": [ { "function": "REPLACE('a','b')" },{ "function": "UPPER()" } ]

func ApplyTransforms(value string, transforms []interface{}) string {
	for _, t := range transforms {
		tf, ok := t.(map[string]interface{})
		if !ok {
			continue
		}
		fn, ok := tf["function"].(string)
		if !ok {
			continue
		}
		if strings.HasPrefix(fn, "REPLACE") && !strings.HasPrefix(fn, "REPLACE_ALL") {
			args := parseArgs(fn)
			if len(args) == 2 {
				value = applyReplace(value, args[0], args[1])
			}
		} else if strings.HasPrefix(fn, "REPLACE_ALL") {
			args := parseArgs(fn)
			if len(args) == 2 {
				value = applyReplaceAll(value, args[0], args[1])
			}
		} else if strings.HasPrefix(fn, "UPPER") {
			value = applyUpper(value)
		} else if strings.HasPrefix(fn, "LOWER") {
			value = applyLower(value)
		} else if strings.HasPrefix(fn, "TRIM") {
			args := parseArgs(fn)
			if len(args) == 1 {
				value = applyTrim(value, args[0])
			}
		} else if strings.HasPrefix(fn, "SUBSTR") {
			args := parseArgs(fn)
			if len(args) == 2 {
				// Convert args to integers
				start := 0
				length := 0
				_, _ = fmt.Sscanf(args[0], "%d", &start)
				_, _ = fmt.Sscanf(args[1], "%d", &length)
				value = applySubstr(value, start, length)
			}
		} else if strings.HasPrefix(fn, "CONCATLEFT") {
			args := parseArgs(fn)
			if len(args) == 1 {
				value = applyConcatLeft(value, args[0])
			}
		} else if strings.HasPrefix(fn, "CONCATRIGHT") {
			args := parseArgs(fn)
			if len(args) == 1 {
				value = applyConcatRight(value, args[0])
			}
		} else if strings.HasPrefix(fn, "IF") {
			args := parseArgs(fn)
			if len(args) == 3 {
				value = applyIf(value, args[0], args[1], args[2])
			}
		} else if strings.HasPrefix(fn, "ENCODE") {
			value = applyEncode(value)
		} else if strings.HasPrefix(fn, "REMOVEAFTER") {
			args := parseArgs(fn)
			if len(args) == 1 {
				value = applyRemoveAfter(value, args[0])
			}
		} else if strings.HasPrefix(fn, "REMOVEBEFORE") {
			args := parseArgs(fn)
			if len(args) == 1 {
				value = applyRemoveBefore(value, args[0])
			}
		} else if strings.HasPrefix(fn, "INSERT") {
			args := parseArgs(fn)
			if len(args) == 2 {
				pos := 0
				_, _ = fmt.Sscanf(args[0], "%d", &pos)
				value = applyInsert(value, pos, args[1])
			}
		}
	}
	// Add more transform types here as needed
	return value
}

// HasEncodeTransform reports whether transforms include ENCODE, which already URL-escapes the value.
func HasEncodeTransform(transforms []interface{}) bool {
	for _, t := range transforms {
		if tf, ok := t.(map[string]interface{}); ok {
			if fn, _ := tf["function"].(string); strings.HasPrefix(fn, "ENCODE") {
				return true
			}
		}
	}
	return false
}
