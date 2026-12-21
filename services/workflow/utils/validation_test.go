package utils

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseInputParameterSchema_EmptyString(t *testing.T) {
	schema, warnings, err := ParseInputParameterSchema("")
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Empty(t, warnings)
	assert.NotNil(t, schema.params)
	assert.Equal(t, 0, len(schema.params))
}

func TestParseInputParameterSchema_ValidJSON(t *testing.T) {
	schemaJSON := `[
		{"name": "param1", "optional": false},
		{"name": "param2", "optional": true},
		{"name": "param3", "optional": false, "pattern": "^[a-z]+$"}
	]`

	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Empty(t, warnings)
	assert.Equal(t, 3, len(schema.params))

	// Check param1
	info1, found := schema.params["param1"]
	assert.True(t, found)
	assert.False(t, info1.Optional)
	assert.Nil(t, info1.Pattern)

	// Check param2
	info2, found := schema.params["param2"]
	assert.True(t, found)
	assert.True(t, info2.Optional)
	assert.Nil(t, info2.Pattern)

	// Check param3
	info3, found := schema.params["param3"]
	assert.True(t, found)
	assert.False(t, info3.Optional)
	assert.NotNil(t, info3.Pattern)
	assert.True(t, info3.Pattern.MatchString("hello"))
	assert.False(t, info3.Pattern.MatchString("HELLO"))
}

func TestParseInputParameterSchema_InvalidJSON(t *testing.T) {
	schemaJSON := `invalid json`
	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.Error(t, err)
	assert.Nil(t, schema)
	assert.Nil(t, warnings)
}

func TestParseInputParameterSchema_InvalidPattern(t *testing.T) {
	schemaJSON := `[
		{"name": "param1", "optional": false, "pattern": "[invalid(regex"}
	]`

	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Equal(t, 1, len(warnings))
	assert.Contains(t, warnings[0], "param1")
	assert.Contains(t, warnings[0], "invalid pattern")

	// Pattern should be nil but param should exist
	info, found := schema.params["param1"]
	assert.True(t, found)
	assert.False(t, info.Optional)
	assert.Nil(t, info.Pattern)
}

func TestParseInputParameterSchema_JavaScriptLookaheadPatternCompatibility(t *testing.T) {
	schemaJSON := `[
		{"name": "limit", "optional": false, "pattern": "^(?!0+$)\\d+(?:00|50)$"}
	]`

	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Empty(t, warnings)

	info, found := schema.params["limit"]
	assert.True(t, found)
	assert.NotNil(t, info.Pattern)
	assert.True(t, info.Pattern.MatchString("50"))
	assert.True(t, info.Pattern.MatchString("150"))
	assert.False(t, info.Pattern.MatchString("23"))
	assert.False(t, info.Pattern.MatchString("0"))
}

func TestParseInputParameterSchema_EmptyName(t *testing.T) {
	schemaJSON := `[
		{"name": "", "optional": false},
		{"name": "valid", "optional": true}
	]`

	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Empty(t, warnings)
	// Empty name should be skipped
	assert.Equal(t, 1, len(schema.params))

	_, found := schema.params[""]
	assert.False(t, found)

	info, found := schema.params["valid"]
	assert.True(t, found)
	assert.True(t, info.Optional)
}

func TestParseInputParameterSchema_MissingFields(t *testing.T) {
	schemaJSON := `[
		{"name": "param1"},
		{"optional": true}
	]`

	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Empty(t, warnings)

	// param1 should exist with default values
	info, found := schema.params["param1"]
	assert.True(t, found)
	assert.False(t, info.Optional) // Default is false
	assert.Nil(t, info.Pattern)

	// Entry without name should be skipped
	assert.Equal(t, 1, len(schema.params))
}

func TestOptionalFields_NilSchema(t *testing.T) {
	var schema *ValidationSchema
	result := schema.OptionalFields()
	assert.Nil(t, result)
}

func TestOptionalFields_EmptyParams(t *testing.T) {
	schema := &ValidationSchema{params: make(map[string]ParamInfo)}
	result := schema.OptionalFields()
	assert.NotNil(t, result)
	assert.Empty(t, result)
}

func TestOptionalFields_MixedParams(t *testing.T) {
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"required1": {Optional: false},
			"optional1": {Optional: true},
			"required2": {Optional: false},
			"optional2": {Optional: true},
		},
	}

	result := schema.OptionalFields()
	assert.NotNil(t, result)
	assert.Equal(t, 2, len(result))
	assert.True(t, result["optional1"])
	assert.True(t, result["optional2"])
	assert.False(t, result["required1"])
	assert.False(t, result["required2"])
}

func TestValidateParam_NilSchema(t *testing.T) {
	result := ValidateParam(nil, "param1", "value", true)
	assert.Nil(t, result)
}

func TestValidateParam_NilParams(t *testing.T) {
	schema := &ValidationSchema{params: nil}
	result := ValidateParam(schema, "param1", "value", true)
	assert.Nil(t, result)
}

func TestValidateParam_ParamNotInSchema(t *testing.T) {
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: false},
		},
	}

	result := ValidateParam(schema, "param2", "value", true)
	assert.Nil(t, result)
}

func TestValidateParam_RequiredParamNotFound(t *testing.T) {
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: false},
		},
	}

	result := ValidateParam(schema, "param1", "", false)
	assert.NotNil(t, result)
	assert.Equal(t, []string{ValidationMissingPrefix + "param1"}, result)
}

func TestValidateParam_OptionalParamNotFound(t *testing.T) {
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: true},
		},
	}

	result := ValidateParam(schema, "param1", "", false)
	assert.Nil(t, result)
}

func TestValidateParam_RequiredParamFoundValid(t *testing.T) {
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: false},
		},
	}

	result := ValidateParam(schema, "param1", "value", true)
	assert.Nil(t, result)
}

func TestValidateParam_WithPattern_ValidValue(t *testing.T) {
	pattern := MustCompile("^[0-9]+$")
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: false, Pattern: pattern},
		},
	}

	result := ValidateParam(schema, "param1", "12345", true)
	assert.Nil(t, result)
}

func TestValidateParam_WithPattern_InvalidValue(t *testing.T) {
	pattern := MustCompile("^[0-9]+$")
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: false, Pattern: pattern},
		},
	}

	result := ValidateParam(schema, "param1", "abc123", true)
	assert.NotNil(t, result)
	assert.Equal(t, []string{"param1"}, result)
}

func TestValidateParam_OptionalWithPattern_EmptyValue(t *testing.T) {
	pattern := MustCompile("^[0-9]+$")
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: true, Pattern: pattern},
		},
	}

	// Empty value with optional should pass even with pattern
	result := ValidateParam(schema, "param1", "", true)
	assert.Nil(t, result)
}

func TestValidateParam_OptionalWithPattern_NonEmptyInvalidValue(t *testing.T) {
	pattern := MustCompile("^[0-9]+$")
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: true, Pattern: pattern},
		},
	}

	// Non-empty value with optional must match pattern
	result := ValidateParam(schema, "param1", "abc", true)
	assert.NotNil(t, result)
	assert.Equal(t, []string{"param1"}, result)
}

func TestValidateParam_RequiredWithPattern_EmptyValue(t *testing.T) {
	pattern := MustCompile("^[0-9]+$")
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"param1": {Optional: false, Pattern: pattern},
		},
	}

	// Empty required value is reported as missing, not a pattern mismatch
	result := ValidateParam(schema, "param1", "", true)
	assert.NotNil(t, result)
	assert.Equal(t, []string{ValidationMissingPrefix + "param1"}, result)
}

func TestValidateParam_RequiredWithWhitespace_ReportedAsMissing(t *testing.T) {
	pattern := MustCompile(`^https?://`)
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"messy_url": {Optional: false, Pattern: pattern},
			"plain_req": {Optional: false},
			"opt_url":   {Optional: true, Pattern: pattern},
		},
	}

	assert.Equal(t, []string{ValidationMissingPrefix + "messy_url"}, ValidateParam(schema, "messy_url", "   ", true))
	assert.Equal(t, []string{ValidationMissingPrefix + "plain_req"}, ValidateParam(schema, "plain_req", "   ", true))
	assert.Nil(t, ValidateParam(schema, "opt_url", "   ", true))
	// Non-empty value failing pattern is reported without missing prefix
	assert.Equal(t, []string{"messy_url"}, ValidateParam(schema, "messy_url", "not-a-url", true))
}

func TestValidateResolvedParams_MissingVsPatternMismatch(t *testing.T) {
	pattern := MustCompile(`^https?://`)
	schema := &ValidationSchema{
		params: map[string]ParamInfo{
			"messy_url":            {Optional: false, Pattern: pattern},
			"profile_linkedin_url": {Optional: false, Pattern: pattern},
		},
	}

	missingErrs := ValidateResolvedParams(schema, map[string]ResolvedInputValue{
		"messy_url": {Value: "", Found: true},
	})
	assert.Equal(t, []string{ValidationMissingPrefix + "messy_url"}, missingErrs)

	patternErrs := ValidateResolvedParams(schema, map[string]ResolvedInputValue{
		"profile_linkedin_url": {Value: "invalid-url", Found: true},
	})
	assert.Equal(t, []string{"profile_linkedin_url"}, patternErrs)
}

func TestParseInputParameterSchema_ComplexPatterns(t *testing.T) {
	schemaJSON := `[
		{"name": "email", "optional": false, "pattern": "^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\\.[a-zA-Z]{2,}$"},
		{"name": "phone", "optional": true, "pattern": "^\\+?[1-9]\\d{1,14}$"},
		{"name": "url", "optional": false, "pattern": "^https?://"}
	]`

	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Empty(t, warnings)
	assert.Equal(t, 3, len(schema.params))

	// Test email pattern
	emailInfo := schema.params["email"]
	assert.NotNil(t, emailInfo.Pattern)
	assert.True(t, emailInfo.Pattern.MatchString("test@example.com"))
	assert.False(t, emailInfo.Pattern.MatchString("invalid-email"))

	// Test phone pattern
	phoneInfo := schema.params["phone"]
	assert.NotNil(t, phoneInfo.Pattern)
	assert.True(t, phoneInfo.Pattern.MatchString("+1234567890"))
	assert.False(t, phoneInfo.Pattern.MatchString("0123")) // Leading 0 is invalid
	assert.False(t, phoneInfo.Pattern.MatchString("abc"))  // Letters are invalid

	// Test URL pattern
	urlInfo := schema.params["url"]
	assert.NotNil(t, urlInfo.Pattern)
	assert.True(t, urlInfo.Pattern.MatchString("https://example.com"))
	assert.True(t, urlInfo.Pattern.MatchString("http://example.com"))
	assert.False(t, urlInfo.Pattern.MatchString("ftp://example.com"))
}

func TestHasEmptyRequiredInputMappings_EmptyMapping(t *testing.T) {
	result := HasEmptyRequiredInputMappings(map[string]string{}, `[{"name":"linkedin_url","optional":false}]`)
	assert.False(t, result)
}

func TestHasEmptyRequiredInputMappings_EmptySchema(t *testing.T) {
	result := HasEmptyRequiredInputMappings(map[string]string{"linkedin_url": ""}, "")
	assert.False(t, result)
}

func TestHasEmptyRequiredInputMappings_RequiredFieldEmpty(t *testing.T) {
	schema := `[{"name":"linkedin_url","optional":false}]`
	result := HasEmptyRequiredInputMappings(map[string]string{"linkedin_url": ""}, schema)
	assert.True(t, result)
}

func TestHasEmptyRequiredInputMappings_RequiredFieldWhitespace(t *testing.T) {
	schema := `[{"name":"linkedin_url","optional":false}]`
	result := HasEmptyRequiredInputMappings(map[string]string{"linkedin_url": "  "}, schema)
	assert.True(t, result)
}

func TestHasEmptyRequiredInputMappings_OptionalFieldEmpty(t *testing.T) {
	schema := `[{"name":"linkedin_url","optional":true}]`
	result := HasEmptyRequiredInputMappings(map[string]string{"linkedin_url": ""}, schema)
	assert.False(t, result)
}

func TestHasEmptyRequiredInputMappings_RequiredFieldNonEmpty(t *testing.T) {
	schema := `[{"name":"linkedin_url","optional":false}]`
	result := HasEmptyRequiredInputMappings(map[string]string{"linkedin_url": "col-uuid-123"}, schema)
	assert.False(t, result)
}

func TestHasEmptyRequiredInputMappings_MixedFields(t *testing.T) {
	schema := `[
		{"name":"firstname","optional":false},
		{"name":"lastname","optional":false},
		{"name":"linkedin_url","optional":false}
	]`
	mapping := map[string]string{
		"firstname":    "col-1",
		"lastname":     "col-2",
		"linkedin_url": "",
	}
	result := HasEmptyRequiredInputMappings(mapping, schema)
	assert.True(t, result)
}

func TestHasEmptyRequiredInputMappings_AllRequiredMapped(t *testing.T) {
	schema := `[
		{"name":"firstname","optional":false},
		{"name":"linkedin_url","optional":true}
	]`
	mapping := map[string]string{
		"firstname":    "col-1",
		"linkedin_url": "",
	}
	result := HasEmptyRequiredInputMappings(mapping, schema)
	assert.False(t, result)
}

func TestHasEmptyRequiredInputMappings_FieldNotInSchema(t *testing.T) {
	schema := `[{"name":"firstname","optional":false}]`
	mapping := map[string]string{"unknown_field": ""}
	result := HasEmptyRequiredInputMappings(mapping, schema)
	assert.False(t, result)
}

func TestHasEmptyRequiredInputMappings_InvalidSchema(t *testing.T) {
	result := HasEmptyRequiredInputMappings(map[string]string{"field": ""}, "invalid json")
	assert.False(t, result)
}

func TestParseInputParameterSchema_DependsArray(t *testing.T) {
	schemaJSON := `[
		{"name": "currency", "optional": true},
		{"name": "value", "optional": true, "depends": ["currency"]}
	]`

	schema, warnings, err := ParseInputParameterSchema(schemaJSON)
	assert.NoError(t, err)
	assert.NotNil(t, schema)
	assert.Empty(t, warnings)

	valueInfo, found := schema.params["value"]
	assert.True(t, found)
	assert.Equal(t, []string{"currency"}, valueInfo.Depends)
}

func TestValidateDependsRequirements_DependencyTriggeredMissingValue(t *testing.T) {
	schema := &ValidationSchema{params: map[string]ParamInfo{
		"currency": {Optional: true},
		"value":    {Optional: true, Depends: []string{"currency"}},
	}}

	resolved := map[string]ResolvedInputValue{
		"currency": {Value: "USD", Found: true},
		"value":    {Value: "", Found: true},
	}

	errs := ValidateDependsRequirements(schema, resolved)
	assert.Equal(t, []string{"value"}, errs)
}

func TestValidateDependsRequirements_DependencyNotTriggered(t *testing.T) {
	schema := &ValidationSchema{params: map[string]ParamInfo{
		"currency": {Optional: true},
		"value":    {Optional: true, Depends: []string{"currency"}},
	}}

	resolved := map[string]ResolvedInputValue{
		"currency": {Value: "", Found: true},
		"value":    {Value: "", Found: true},
	}

	errs := ValidateDependsRequirements(schema, resolved)
	assert.Empty(t, errs)
}

func TestValidateDependsRequirements_DependencyTriggeredWithValue(t *testing.T) {
	schema := &ValidationSchema{params: map[string]ParamInfo{
		"currency": {Optional: true},
		"value":    {Optional: true, Depends: []string{"currency"}},
	}}

	resolved := map[string]ResolvedInputValue{
		"currency": {Value: "USD", Found: true},
		"value":    {Value: "1500", Found: true},
	}

	errs := ValidateDependsRequirements(schema, resolved)
	assert.Empty(t, errs)
}

// Helper function to compile regex patterns for tests
func MustCompile(pattern string) *regexp.Regexp {
	return regexp.MustCompile(pattern)
}
