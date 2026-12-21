package validator

// FunctionTypeRequirements defines the type requirements for each function
// Key: function name (uppercase)
// Value: slice of expected argument types. Use "any" for any type, "number*" for variable number args all must be number
var FunctionTypeRequirements = map[string][]string{
	// Logical functions
	"IF":  {"boolean", "any", "any"}, // condition must be boolean, consequence/alternative can be any
	"AND": {"boolean*"},              // all args must be boolean
	"OR":  {"boolean*"},              // all args must be boolean
	"NOT": {"boolean"},               // single boolean arg

	// String functions
	"INCLUDES":    {"text", "text"},             // text, substring
	"CONTAINS":    {"text", "text"},             // text, substring
	"CONCAT":      {"any*"},                     // all args can be any (will be converted to string)
	"CONCATENATE": {"any*"},                     // all args can be any (will be converted to string)
	"LEN":         {"text"},                     // text
	"LENGTH":      {"text"},                     // text
	"UPPER":       {"text"},                     // text
	"LOWER":       {"text"},                     // text
	"TRIM":        {"text"},                     // text
	"REPLACE":     {"text", "text", "text"},     // text, old, new
	"SPLIT":       {"text", "text", "number"},   // text, delimiter, index
	"SUBSTRING":   {"text", "number", "number"}, // text, start, length
	"AFTER":       {"text", "text"},             // text, delimiter
	"COALESCE":    {"any*"},                     // returns first non-null argument

	// Cross-table / row lookup functions
	"LOOKUP":        {"text", "text", "any", "text"}, // targetTableId, matchColumnId, searchValue, returnColumnId
	"LOOKUP_COUNT":  {"text", "text", "any"},         // targetTableId, matchColumnId, searchValue
	"LOOKUP_ROW_ID": {"text", "text", "any"},         // targetTableId, matchColumnId, searchValue
	"ROW_ID":        {},                              // no arguments
	"RANK_BY_GROUP": {"any", "any", "text"},          // groupVal, sortVal, [order]
	"IS_SUPPRESSED": {"any", "text"},                 // value, [kind]

	// Mathematical functions
	"ABS":   {"number"},           // number
	"MIN":   {"number*"},          // all args must be number
	"MAX":   {"number*"},          // all args must be number
	"ROUND": {"number", "number"}, // number, [decimals] (optional second arg)
	"FLOOR": {"number"},           // number
	"CEIL":  {"number"},           // number

	// Cell metadata functions
	"STATUS":   {"any"},
	"ERROR":    {"any"},
	"PROVIDER": {"any"},

	// GTM stdlib functions
	"DOMAIN":         {"text"},
	"EXTRACT_DOMAIN": {"text"},
	"CLEAN_URL":      {"text"},
	"EXTRACT_EMAIL":  {"text"},
	"SLUGIFY":        {"text"},
	"TITLE_CASE":     {"text"},
	"FIRST_NAME":     {"text"},
	"LAST_NAME":      {"text"},
	"IS_VALID_EMAIL": {"text"},
	"REGEX_EXTRACT":  {"text", "text"},
	"JSON_GET":       {"any", "text"},
}

// OperatorTypeRequirements defines the type requirements for operators
// Key: operator symbol
// Value: struct with LeftType, RightType, and ReturnType
type OperatorTypeRequirement struct {
	LeftType   string // "number", "text", "boolean", "any", "number|text" (union)
	RightType  string // same as LeftType
	ReturnType string // return type of the operation
}

var OperatorTypeRequirements = map[string]OperatorTypeRequirement{
	// Arithmetic operators - require number operands
	"+": {"number", "number", "number"},
	"-": {"number", "number", "number"},
	"*": {"number", "number", "number"},
	"/": {"number", "number", "number"},
	"%": {"number", "number", "number"},
	"^": {"number", "number", "number"}, // power

	// Comparison operators - allow number or text (same type on both sides)
	">":  {"number|text", "number|text", "boolean"},
	"<":  {"number|text", "number|text", "boolean"},
	">=": {"number|text", "number|text", "boolean"},
	"<=": {"number|text", "number|text", "boolean"},
	"==": {"any", "any", "boolean"}, // equality works with any type
	"=":  {"any", "any", "boolean"}, // single-equals alias for equality
	"!=": {"any", "any", "boolean"}, // inequality works with any type
	"&":  {"any", "any", "text"},    // string concatenation

	// Logical operators - require boolean operands
	"&&":  {"boolean", "boolean", "boolean"},
	"||":  {"boolean", "boolean", "boolean"},
	"AND": {"boolean", "boolean", "boolean"},
	"OR":  {"boolean", "boolean", "boolean"},
}

// PrefixOperatorTypeRequirements defines type requirements for prefix operators
var PrefixOperatorTypeRequirements = map[string]PrefixOperatorTypeRequirement{
	"!": {"boolean", "boolean"}, // NOT operator
	"-": {"number", "number"},   // unary minus
	"+": {"number", "number"},   // unary plus (rare but valid)
}

type PrefixOperatorTypeRequirement struct {
	OperandType string
	ReturnType  string
}

// GetFunctionTypeRequirements returns the type requirements for a function
func GetFunctionTypeRequirements(funcName string) ([]string, bool) {
	reqs, ok := FunctionTypeRequirements[funcName]
	return reqs, ok
}

// GetOperatorTypeRequirements returns the type requirements for an operator
func GetOperatorTypeRequirements(operator string) (OperatorTypeRequirement, bool) {
	req, ok := OperatorTypeRequirements[operator]
	return req, ok
}

// GetPrefixOperatorTypeRequirements returns the type requirements for a prefix operator
func GetPrefixOperatorTypeRequirements(operator string) (PrefixOperatorTypeRequirement, bool) {
	req, ok := PrefixOperatorTypeRequirements[operator]
	return req, ok
}

// IsTypeCompatible checks if an actual type is compatible with an expected type
// Handles special cases like "any", "number*", "number|text"
func IsTypeCompatible(actualType, expectedType string) bool {
	if expectedType == "any" {
		return true
	}

	// Handle union types like "number|text"
	if expectedType == "number|text" {
		return actualType == "number" || actualType == "text"
	}

	// Handle variable args with type requirement (e.g., "number*")
	if len(expectedType) > 0 && expectedType[len(expectedType)-1] == '*' {
		baseType := expectedType[:len(expectedType)-1]
		return actualType == baseType
	}

	// Exact match
	return actualType == expectedType
}
