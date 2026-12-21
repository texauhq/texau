package validator

// FunctionSignature defines the signature of a function
type FunctionSignature struct {
	Name        string
	MinArgs     int
	MaxArgs     int // -1 for unlimited
	Description string
}

// AllowedFunctions is the registry of allowed functions
var AllowedFunctions = map[string]*FunctionSignature{
	// Logical functions
	"IF": {
		Name:        "IF",
		MinArgs:     3,
		MaxArgs:     3,
		Description: "Returns value based on condition: if(condition, true_value, false_value)",
	},
	"AND": {
		Name:        "AND",
		MinArgs:     1,
		MaxArgs:     -1,
		Description: "Logical AND operation",
	},
	"OR": {
		Name:        "OR",
		MinArgs:     1,
		MaxArgs:     -1,
		Description: "Logical OR operation",
	},
	"NOT": {
		Name:        "NOT",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Logical NOT operation",
	},

	// String functions
	"INCLUDES": {
		Name:        "INCLUDES",
		MinArgs:     2,
		MaxArgs:     2,
		Description: "Check if string contains substring",
	},
	"CONTAINS": {
		Name:        "CONTAINS",
		MinArgs:     2,
		MaxArgs:     2,
		Description: "Check if string contains substring",
	},
	"CONCAT": {
		Name:        "CONCAT",
		MinArgs:     1,
		MaxArgs:     -1,
		Description: "Concatenate strings",
	},
	"CONCATENATE": {
		Name:        "CONCATENATE",
		MinArgs:     1,
		MaxArgs:     -1,
		Description: "Concatenate strings",
	},
	"LEN": {
		Name:        "LEN",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Get length of string",
	},
	"LENGTH": {
		Name:        "LENGTH",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Get length of string",
	},
	"UPPER": {
		Name:        "UPPER",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Convert string to uppercase",
	},
	"LOWER": {
		Name:        "LOWER",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Convert string to lowercase",
	},
	"TRIM": {
		Name:        "TRIM",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Trim whitespace from string",
	},
	"REPLACE": {
		Name:        "REPLACE",
		MinArgs:     3,
		MaxArgs:     3,
		Description: "Replace substring in string",
	},
	"SPLIT": {
		Name:        "SPLIT",
		MinArgs:     3,
		MaxArgs:     3,
		Description: "Split string by delimiter and get index",
	},
	"SUBSTRING": {
		Name:        "SUBSTRING",
		MinArgs:     3,
		MaxArgs:     3,
		Description: "Extract substring from string",
	},
	"AFTER": {
		Name:        "AFTER",
		MinArgs:     2,
		MaxArgs:     2,
		Description: "Get substring after delimiter",
	},
	"COALESCE": {
		Name:        "COALESCE",
		MinArgs:     1,
		MaxArgs:     -1,
		Description: "Returns first non-null value from a list of arguments",
	},
	"LOOKUP": {
		Name:        "LOOKUP",
		MinArgs:     4,
		MaxArgs:     4,
		Description: "Keyed cross-table lookup returning earliest match",
	},
	"LOOKUP_COUNT": {
		Name:        "LOOKUP_COUNT",
		MinArgs:     3,
		MaxArgs:     3,
		Description: "Counts matching rows in another table by key",
	},
	"LOOKUP_ROW_ID": {
		Name:        "LOOKUP_ROW_ID",
		MinArgs:     3,
		MaxArgs:     3,
		Description: "Returns row ID of earliest matching row in another table",
	},
	"ROW_ID": {
		Name:        "ROW_ID",
		MinArgs:     0,
		MaxArgs:     0,
		Description: "Returns the current row ID",
	},
	"RANK_BY_GROUP": {
		Name:        "RANK_BY_GROUP",
		MinArgs:     2,
		MaxArgs:     3,
		Description: "Returns 1-based rank of a row within a group ordered by sortVal",
	},
	"IS_SUPPRESSED": {
		Name:        "IS_SUPPRESSED",
		MinArgs:     1,
		MaxArgs:     2,
		Description: "Returns true if value is in the workspace SuppressionList",
	},

	// Mathematical functions
	"ABS": {
		Name:        "ABS",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Absolute value",
	},
	"MIN": {
		Name:        "MIN",
		MinArgs:     1,
		MaxArgs:     -1,
		Description: "Minimum value",
	},
	"MAX": {
		Name:        "MAX",
		MinArgs:     1,
		MaxArgs:     -1,
		Description: "Maximum value",
	},
	"ROUND": {
		Name:        "ROUND",
		MinArgs:     1,
		MaxArgs:     2,
		Description: "Round number to specified decimal places",
	},
	"FLOOR": {
		Name:        "FLOOR",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Floor function",
	},
	"CEIL": {
		Name:        "CEIL",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Ceiling function",
	},

	// Cell metadata functions
	"STATUS": {
		Name:        "STATUS",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Returns the processing status of a referenced cell",
	},
	"ERROR": {
		Name:        "ERROR",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Returns the error message of a referenced cell",
	},
	"PROVIDER": {
		Name:        "PROVIDER",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Returns the winning waterfall provider of a referenced cell",
	},

	// GTM stdlib functions
	"DOMAIN": {
		Name:        "DOMAIN",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Extracts normalized lowercase domain from URL or email",
	},
	"EXTRACT_DOMAIN": {
		Name:        "EXTRACT_DOMAIN",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Extracts normalized lowercase domain from URL or email",
	},
	"CLEAN_URL": {
		Name:        "CLEAN_URL",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Normalizes URL and strips tracking parameters (utm_*, fbclid, gclid)",
	},
	"EXTRACT_EMAIL": {
		Name:        "EXTRACT_EMAIL",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Extracts the first email address from text",
	},
	"SLUGIFY": {
		Name:        "SLUGIFY",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Converts text into a lowercase URL-friendly slug",
	},
	"TITLE_CASE": {
		Name:        "TITLE_CASE",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Converts text to Title Case",
	},
	"FIRST_NAME": {
		Name:        "FIRST_NAME",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Extracts first name token from a full name",
	},
	"LAST_NAME": {
		Name:        "LAST_NAME",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Extracts last name token from a full name",
	},
	"IS_VALID_EMAIL": {
		Name:        "IS_VALID_EMAIL",
		MinArgs:     1,
		MaxArgs:     1,
		Description: "Returns true if string is a valid email address",
	},
	"REGEX_EXTRACT": {
		Name:        "REGEX_EXTRACT",
		MinArgs:     2,
		MaxArgs:     2,
		Description: "Extracts first regex match (or capture group 1) from text",
	},
	"JSON_GET": {
		Name:        "JSON_GET",
		MinArgs:     2,
		MaxArgs:     2,
		Description: "Extracts a dot-separated path from a JSON object",
	},
}

// IsFunctionAllowed checks if a function name is allowed
func IsFunctionAllowed(name string) bool {
	_, ok := AllowedFunctions[name]
	return ok
}

// GetFunctionSignature returns the function signature for a given function name
func GetFunctionSignature(name string) (*FunctionSignature, bool) {
	sig, ok := AllowedFunctions[name]
	return sig, ok
}
