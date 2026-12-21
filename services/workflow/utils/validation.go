package utils

import (
	"encoding/json"
	"regexp"
	"strings"
)

const jsPositiveMultipleOf50Pattern = `^(?!0+$)\d+(?:00|50)$`
const goPositiveMultipleOf50Pattern = `^(?:50|[1-9]\d*(?:00|50))$`

// ValidationMissingPrefix marks a validation error entry caused by a missing or empty
// required parameter, distinguishing it from an actual regex pattern mismatch.
const ValidationMissingPrefix = "missing:"

// ParamInfo holds parsed input parameter schema entry (optional flag and optional pattern).
type ParamInfo struct {
	Optional bool
	Pattern  *regexp.Regexp
	Depends  []string
	// SplitOnComma opts an array-placeholder input into comma splitting ("splitOnComma": true).
	SplitOnComma bool
}

// ResolvedInputValue holds a resolved input value and whether it was found.
type ResolvedInputValue struct {
	Value string
	Found bool
}

// ValidationSchema holds parsed InputParameterSchema for validation (no entity dependency).
type ValidationSchema struct {
	params map[string]ParamInfo
}

// ParseInputParameterSchema parses InputParameterSchema JSON and returns a ValidationSchema.
// On regex compile failure, the pattern is skipped and a warning is appended to the returned slice.
// Callers may log warnings. Returns (nil, nil, err) if JSON parsing fails.
func ParseInputParameterSchema(schemaJSON string) (*ValidationSchema, []string, error) {
	var warnings []string
	if schemaJSON == "" {
		return &ValidationSchema{params: make(map[string]ParamInfo)}, warnings, nil
	}
	var schemaArray []map[string]interface{}
	if err := json.Unmarshal([]byte(schemaJSON), &schemaArray); err != nil {
		return nil, nil, err
	}
	params := make(map[string]ParamInfo)
	for _, param := range schemaArray {
		name, _ := param["name"].(string)
		if name == "" {
			continue
		}
		optional, _ := param["optional"].(bool)
		depends := parseDepends(param["depends"])
		patternStr, _ := param["pattern"].(string)
		var pattern *regexp.Regexp
		if patternStr != "" {
			compiled, err := compileValidationPattern(patternStr)
			if err != nil {
				warnings = append(warnings, "parameter "+name+": invalid pattern - skipped")
				params[name] = ParamInfo{Optional: optional, Pattern: nil, Depends: depends}
			} else {
				pattern = compiled
				params[name] = ParamInfo{Optional: optional, Pattern: pattern, Depends: depends}
			}
		} else {
			params[name] = ParamInfo{Optional: optional, Pattern: nil, Depends: depends}
		}
		if split, _ := param["splitOnComma"].(bool); split {
			info := params[name]
			info.SplitOnComma = true
			params[name] = info
		}
	}
	return &ValidationSchema{params: params}, warnings, nil
}

func compileValidationPattern(pattern string) (*regexp.Regexp, error) {
	compiled, err := regexp.Compile(pattern)
	if err == nil {
		return compiled, nil
	}

	// Some action schemas use JS-style lookaheads that Go's regexp engine does not support.
	// Normalize the known "positive multiple of 50 excluding zero" pattern so workflow-side
	// validation can still enforce it for pagination limit fields.
	if pattern == jsPositiveMultipleOf50Pattern {
		return regexp.Compile(goPositiveMultipleOf50Pattern)
	}

	return nil, err
}

func parseDepends(raw interface{}) []string {
	if raw == nil {
		return nil
	}

	switch v := raw.(type) {
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			item = strings.TrimSpace(item)
			if item != "" {
				out = append(out, item)
			}
		}
		return out
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			str, ok := item.(string)
			if !ok {
				continue
			}
			str = strings.TrimSpace(str)
			if str != "" {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func isEmptyResolvedValue(v string, found bool) bool {
	if !found {
		return true
	}
	return strings.TrimSpace(v) == ""
}

// ValidateDependsRequirements validates depends-based conditional requirements.
// Rule: if any dependency has a non-empty resolved value, the parameter becomes required.
func ValidateDependsRequirements(schema *ValidationSchema, resolved map[string]ResolvedInputValue) []string {
	if schema == nil || schema.params == nil || len(schema.params) == 0 {
		return nil
	}

	errs := make([]string, 0)
	for paramName, info := range schema.params {
		if len(info.Depends) == 0 {
			continue
		}

		dependencyTriggered := false
		for _, dep := range info.Depends {
			depValue, ok := resolved[dep]
			if !ok {
				continue
			}
			if !isEmptyResolvedValue(depValue.Value, depValue.Found) {
				dependencyTriggered = true
				break
			}
		}

		if !dependencyTriggered {
			continue
		}

		paramValue, ok := resolved[paramName]
		if !ok || isEmptyResolvedValue(paramValue.Value, paramValue.Found) {
			errs = append(errs, paramName)
		}
	}

	return errs
}

// SplitOnComma reports whether the named input opted into comma splitting.
func (s *ValidationSchema) SplitOnComma(name string) bool {
	if s == nil {
		return false
	}
	return s.params[name].SplitOnComma
}

// HasSplitOnComma reports whether any input opted into comma splitting.
func (s *ValidationSchema) HasSplitOnComma() bool {
	if s == nil {
		return false
	}
	for _, info := range s.params {
		if info.SplitOnComma {
			return true
		}
	}
	return false
}

// SplitOnCommaFields returns a map of parameter names that opted into comma splitting.
func (s *ValidationSchema) SplitOnCommaFields() map[string]bool {
	if s == nil || s.params == nil {
		return nil
	}
	var out map[string]bool
	for name, info := range s.params {
		if info.SplitOnComma {
			if out == nil {
				out = make(map[string]bool)
			}
			out[name] = true
		}
	}
	return out
}

// OptionalFields returns a map of parameter names that are optional.
func (s *ValidationSchema) OptionalFields() map[string]bool {
	if s == nil || s.params == nil {
		return nil
	}
	out := make(map[string]bool)
	for name, info := range s.params {
		if info.Optional {
			out[name] = true
		}
	}
	return out
}

// HasEmptyRequiredInputMappings returns true if any required parameter in the schema
// has an empty string value in the input mapping (meaning the user didn't map it).
func HasEmptyRequiredInputMappings(inputMapping map[string]string, schemaJSON string) bool {
	if len(inputMapping) == 0 || schemaJSON == "" {
		return false
	}
	schema, _, err := ParseInputParameterSchema(schemaJSON)
	if err != nil || schema == nil {
		return false
	}
	for paramName, mappedValue := range inputMapping {
		info, inSchema := schema.params[paramName]
		if !inSchema {
			continue
		}
		if !info.Optional && strings.TrimSpace(mappedValue) == "" {
			return true
		}
	}
	return false
}

// ValidateParam validates a single parameter.
// Returns [ValidationMissingPrefix+varName] when a required parameter is missing or empty,
// [varName] when a non-empty value fails its regex pattern, or nil when valid.
func ValidateParam(schema *ValidationSchema, varName, value string, found bool) []string {
	if schema == nil || schema.params == nil {
		return nil
	}
	info, inSchema := schema.params[varName]
	if !inSchema {
		return nil
	}
	if !found || strings.TrimSpace(value) == "" {
		if !info.Optional {
			return []string{ValidationMissingPrefix + varName}
		}
		return nil
	}
	// Found and non-empty: validate pattern if present
	if info.Pattern != nil && !info.Pattern.MatchString(value) {
		return []string{varName}
	}
	return nil
}

// ValidateResolvedParams validates a pre-resolved set of parameter values against the schema.
// This is useful for system-supplied values, such as pagination variables, that bypass normal
// placeholder resolution but should still honor inputParameterSchema validation rules.
func ValidateResolvedParams(schema *ValidationSchema, resolved map[string]ResolvedInputValue) []string {
	if schema == nil || schema.params == nil || len(resolved) == 0 {
		return nil
	}

	errs := make([]string, 0)
	for varName, input := range resolved {
		errs = append(errs, ValidateParam(schema, varName, input.Value, input.Found)...)
	}

	return errs
}
