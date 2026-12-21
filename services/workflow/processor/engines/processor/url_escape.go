package processor

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// urlValueEscaper returns a substitution transform that escapes each row value with escape,
// except values whose ENCODE transform already escaped them.
func urlValueEscaper(transformMap map[string][]interface{}, escape func(varName, value string) (string, error)) func(string, string) (string, error) {
	return func(varName, value string) (string, error) {
		if utils.HasEncodeTransform(transformMap[varName]) {
			return value, nil
		}
		return escape(varName, value)
	}
}

// escapeURLPathValue escapes a value placed in a URL path, so "/", "?" and "#" cannot change
// the endpoint. A value of "." or ".." would still walk the path and is refused.
func escapeURLPathValue(varName, value string) (string, error) {
	if v := strings.TrimSpace(value); v == "." || v == ".." {
		return "", fmt.Errorf("invalid value for %q in the request path", varName)
	}
	return url.PathEscape(value), nil
}

// escapeURLQueryValue escapes a value placed in a query string, so "&" and "=" cannot add parameters.
func escapeURLQueryValue(_, value string) (string, error) {
	return url.QueryEscape(value), nil
}
