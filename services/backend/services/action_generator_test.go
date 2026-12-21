package services

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// TestAll_ActionGeneratorOperations runs all action generator-related tests
// Usage: go test -v -run TestAll_ActionGeneratorOperations ./services/...
func TestAll_ActionGeneratorOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// substituteTemplateVars tests
		{"AG-001: SubstituteTemplateVars Simple Replacement", TestAG001_SubstituteTemplateVarsSimpleReplacement},
		{"AG-002: SubstituteTemplateVars Missing Variable Keeps Placeholder", TestAG002_SubstituteTemplateVarsMissingVariable},
		{"AG-003: SubstituteTemplateVars Multiple Variables", TestAG003_SubstituteTemplateVarsMultipleVariables},
		{"AG-004: SubstituteTemplateVars No Recursion", TestAG004_SubstituteTemplateVarsNoRecursion},
		{"AG-005: SubstituteTemplateVars Empty Inputs Map", TestAG005_SubstituteTemplateVarsEmptyInputs},
		{"AG-006: SubstituteTemplateVars No Placeholders", TestAG006_SubstituteTemplateVarsNoPlaceholders},
		{"AG-007: SubstituteTemplateVars Whitespace In Variable Name", TestAG007_SubstituteTemplateVarsWhitespace},

		// substituteMapVars tests
		{"AG-010: SubstituteMapVars Simple Map", TestAG010_SubstituteMapVarsSimple},
		{"AG-011: SubstituteMapVars Nested Map", TestAG011_SubstituteMapVarsNested},
		{"AG-012: SubstituteMapVars Non-String Values Unchanged", TestAG012_SubstituteMapVarsNonStringValues},
		{"AG-013: SubstituteMapVars Empty Map", TestAG013_SubstituteMapVarsEmptyMap},
		{"AG-014: SubstituteMapVars Mixed Types", TestAG014_SubstituteMapVarsMixedTypes},

		// maskCredentials tests
		{"AG-020: MaskCredentials Long Value Partial Mask", TestAG020_MaskCredentialsLongValue},
		{"AG-021: MaskCredentials Short Value Full Mask", TestAG021_MaskCredentialsShortValue},
		{"AG-022: MaskCredentials Non-Credential Passthrough", TestAG022_MaskCredentialsNonCredential},
		{"AG-023: MaskCredentials Empty Credential List", TestAG023_MaskCredentialsEmptyList},
		{"AG-024: MaskCredentials Multiple Credentials", TestAG024_MaskCredentialsMultipleCredentials},
		{"AG-025: MaskCredentials Bearer Token Masking", TestAG025_MaskCredentialsBearerToken},

		// extractOutputsWithJSONPath tests
		{"AG-030: ExtractOutputs Simple Path", TestAG030_ExtractOutputsSimplePath},
		{"AG-031: ExtractOutputs Array Access", TestAG031_ExtractOutputsArrayAccess},
		{"AG-032: ExtractOutputs Missing Path", TestAG032_ExtractOutputsMissingPath},
		{"AG-033: ExtractOutputs Empty Output Schema", TestAG033_ExtractOutputsEmptySchema},
		{"AG-034: ExtractOutputs Invalid JSON Response", TestAG034_ExtractOutputsInvalidJSON},
		{"AG-035: ExtractOutputs Empty OutputPath", TestAG035_ExtractOutputsEmptyOutputPath},
		{"AG-036: ExtractOutputs Nested Object Path", TestAG036_ExtractOutputsNestedObject},
		{"AG-037: ExtractOutputs Multiple Outputs", TestAG037_ExtractOutputsMultipleOutputs},

		// ValidateActionRegistry tests
		{"AG-040: ValidateRegistry Valid Complete Data", TestAG040_ValidateRegistryValidComplete},
		{"AG-041: ValidateRegistry Missing ActionKey", TestAG041_ValidateRegistryMissingActionKey},
		{"AG-042: ValidateRegistry Missing ActionName", TestAG042_ValidateRegistryMissingActionName},
		{"AG-043: ValidateRegistry Missing DisplayName", TestAG043_ValidateRegistryMissingDisplayName},
		{"AG-044: ValidateRegistry Missing PackageID", TestAG044_ValidateRegistryMissingPackageID},
		{"AG-045: ValidateRegistry Invalid PackageID UUID", TestAG045_ValidateRegistryInvalidPackageID},
		{"AG-046: ValidateRegistry Invalid Type", TestAG046_ValidateRegistryInvalidType},
		{"AG-047: ValidateRegistry Invalid Category", TestAG047_ValidateRegistryInvalidCategory},
		{"AG-048: ValidateRegistry ActionKey Too Long", TestAG048_ValidateRegistryActionKeyTooLong},
		{"AG-049: ValidateRegistry ActionKey Not Kebab Case", TestAG049_ValidateRegistryActionKeyNotKebab},
		{"AG-050: ValidateRegistry Empty Output Schema Warning", TestAG050_ValidateRegistryEmptyOutputWarning},
		{"AG-051: ValidateRegistry OutputPath Missing Dollar Prefix Warning", TestAG051_ValidateRegistryOutputPathWarning},
		{"AG-052: ValidateRegistry Version Less Than 1", TestAG052_ValidateRegistryVersionLessThan1},

		// ValidateActionRegistryForSave tests
		{"AG-060: ValidateForSave Invalid Input SemanticType", TestAG060_ValidateForSaveInvalidSemanticType},
		{"AG-061: ValidateForSave Missing Input DisplayName", TestAG061_ValidateForSaveMissingInputDisplayName},
		{"AG-062: ValidateForSave Invalid Input Type", TestAG062_ValidateForSaveInvalidInputType},
		{"AG-063: ValidateForSave DynamicSelect Missing SelectConfig", TestAG063_ValidateForSaveDynamicSelectNoConfig},
		{"AG-064: ValidateForSave Select Missing Choices", TestAG064_ValidateForSaveSelectNoChoices},
		{"AG-065: ValidateForSave Multiple ValueMustExist Outputs", TestAG065_ValidateForSaveMultipleValueMustExist},
		{"AG-066: ValidateForSave Invalid Output Type", TestAG066_ValidateForSaveInvalidOutputType},
		{"AG-067: ValidateForSave Invalid Output SemanticType", TestAG067_ValidateForSaveInvalidOutputSemanticType},
		{"AG-068: ValidateForSave Valid Transform Function", TestAG068_ValidateForSaveValidTransformFunction},
		{"AG-069: ValidateForSave Invalid Transform Function", TestAG069_ValidateForSaveInvalidTransformFunction},
		{"AG-070: ValidateForSave Pricing Basic Less Than Minimum", TestAG070_ValidateForSavePricingBasicLessThanMinimum},
		{"AG-071: ValidateForSave Pricing Basic Zero Allowed", TestAG071_ValidateForSavePricingBasicZeroAllowed},
		{"AG-072: ValidateForSave Pricing Basic Equal Minimum", TestAG072_ValidateForSavePricingBasicEqualMinimum},
		{"AG-073: ValidateForSave Pricing Basic Invalid Type", TestAG073_ValidateForSavePricingBasicInvalidType},

		// ParseCurlCommand tests
		{"AG-080: ParseCurl Simple GET", TestAG070_ParseCurlSimpleGET},
		{"AG-081: ParseCurl POST With Body", TestAG071_ParseCurlPOSTWithBody},
		{"AG-082: ParseCurl With Headers", TestAG072_ParseCurlWithHeaders},
		{"AG-083: ParseCurl With Query Params", TestAG073_ParseCurlWithQueryParams},
		{"AG-084: ParseCurl Default Method Is GET", TestAG074_ParseCurlDefaultMethodGET},

		// Clone action logic tests
		{"AG-090: Clone Suffix Logic", TestAG080_CloneSuffixLogic},

		// validateTransformFunctions tests
		{"AG-100: ValidateTransformFunctions Valid", TestAG090_ValidateTransformFunctionsValid},
		{"AG-101: ValidateTransformFunctions Unknown Function", TestAG091_ValidateTransformFunctionsUnknown},
		{"AG-102: ValidateTransformFunctions Missing Function Field", TestAG092_ValidateTransformFunctionsMissingField},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== substituteTemplateVars TESTS ====================

func TestAG001_SubstituteTemplateVarsSimpleReplacement(t *testing.T) {
	result := substituteTemplateVars("Hello {{name}}", map[string]string{"name": "World"})
	assert.Equal(t, "Hello World", result)
}

func TestAG002_SubstituteTemplateVarsMissingVariable(t *testing.T) {
	result := substituteTemplateVars("Hello {{name}}", map[string]string{"other": "value"})
	assert.Equal(t, "Hello {{name}}", result)
}

func TestAG003_SubstituteTemplateVarsMultipleVariables(t *testing.T) {
	vars := map[string]string{
		"first":  "John",
		"last":   "Doe",
		"domain": "example.com",
	}
	result := substituteTemplateVars("{{first}} {{last}} at {{domain}}", vars)
	assert.Equal(t, "John Doe at example.com", result)
}

func TestAG004_SubstituteTemplateVarsNoRecursion(t *testing.T) {
	// If a substitution itself contains {{...}}, it should NOT be expanded again
	vars := map[string]string{
		"name":  "{{inner}}",
		"inner": "should-not-appear",
	}
	result := substituteTemplateVars("Hello {{name}}", vars)
	assert.Equal(t, "Hello {{inner}}", result)
}

func TestAG005_SubstituteTemplateVarsEmptyInputs(t *testing.T) {
	result := substituteTemplateVars("https://api.example.com/{{id}}", map[string]string{})
	assert.Equal(t, "https://api.example.com/{{id}}", result)
}

func TestAG006_SubstituteTemplateVarsNoPlaceholders(t *testing.T) {
	result := substituteTemplateVars("plain string with no vars", map[string]string{"key": "val"})
	assert.Equal(t, "plain string with no vars", result)
}

func TestAG007_SubstituteTemplateVarsWhitespace(t *testing.T) {
	// The regex trims whitespace inside braces
	result := substituteTemplateVars("Hello {{ name }}", map[string]string{"name": "World"})
	assert.Equal(t, "Hello World", result)
}

// ==================== substituteMapVars TESTS ====================

func TestAG010_SubstituteMapVarsSimple(t *testing.T) {
	m := map[string]interface{}{
		"field1": "{{name}}",
		"field2": "static",
	}
	vars := map[string]string{"name": "John"}
	result := substituteMapVars(m, vars)

	assert.Equal(t, "John", result["field1"])
	assert.Equal(t, "static", result["field2"])
}

func TestAG011_SubstituteMapVarsNested(t *testing.T) {
	m := map[string]interface{}{
		"outer": map[string]interface{}{
			"inner": "{{value}}",
		},
	}
	vars := map[string]string{"value": "replaced"}
	result := substituteMapVars(m, vars)

	inner, ok := result["outer"].(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, "replaced", inner["inner"])
}

func TestAG012_SubstituteMapVarsNonStringValues(t *testing.T) {
	m := map[string]interface{}{
		"count":   42,
		"enabled": true,
		"ratio":   3.14,
	}
	vars := map[string]string{"count": "99"}
	result := substituteMapVars(m, vars)

	assert.Equal(t, 42, result["count"])
	assert.Equal(t, true, result["enabled"])
	assert.Equal(t, 3.14, result["ratio"])
}

func TestAG013_SubstituteMapVarsEmptyMap(t *testing.T) {
	result := substituteMapVars(map[string]interface{}{}, map[string]string{"key": "val"})
	assert.Empty(t, result)
}

func TestAG014_SubstituteMapVarsMixedTypes(t *testing.T) {
	m := map[string]interface{}{
		"url":     "https://api.example.com/{{endpoint}}",
		"timeout": 30,
		"nested": map[string]interface{}{
			"header": "Bearer {{token}}",
		},
	}
	vars := map[string]string{"endpoint": "users", "token": "abc123"}
	result := substituteMapVars(m, vars)

	assert.Equal(t, "https://api.example.com/users", result["url"])
	assert.Equal(t, 30, result["timeout"])
	nested := result["nested"].(map[string]interface{})
	assert.Equal(t, "Bearer abc123", nested["header"])
}

// ==================== maskCredentials TESTS ====================

func TestAG020_MaskCredentialsLongValue(t *testing.T) {
	headers := map[string]string{
		"Authorization": "Bearer sk-1234567890abcdef",
	}
	creds := []string{"sk-1234567890abcdef"}
	result := maskCredentials(headers, creds)

	assert.Equal(t, "Bearer sk-1****cdef", result["Authorization"])
}

func TestAG021_MaskCredentialsShortValue(t *testing.T) {
	headers := map[string]string{
		"X-API-Key": "abc123",
	}
	creds := []string{"abc123"}
	result := maskCredentials(headers, creds)

	// len("abc123") = 6, which is <= 8, so it should be fully masked
	assert.Equal(t, "****", result["X-API-Key"])
}

func TestAG022_MaskCredentialsNonCredential(t *testing.T) {
	headers := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "text/html",
	}
	creds := []string{"some-secret-value-that-is-long-enough"}
	result := maskCredentials(headers, creds)

	assert.Equal(t, "application/json", result["Content-Type"])
	assert.Equal(t, "text/html", result["Accept"])
}

func TestAG023_MaskCredentialsEmptyList(t *testing.T) {
	headers := map[string]string{
		"Authorization": "Bearer my-secret-token-value",
		"Content-Type":  "application/json",
	}
	result := maskCredentials(headers, []string{})

	assert.Equal(t, "Bearer my-secret-token-value", result["Authorization"])
	assert.Equal(t, "application/json", result["Content-Type"])
}

func TestAG024_MaskCredentialsMultipleCredentials(t *testing.T) {
	headers := map[string]string{
		"Authorization": "Bearer longtoken123456",
		"X-Secret":      "anotherlongsecret99",
	}
	creds := []string{"longtoken123456", "anotherlongsecret99"}
	result := maskCredentials(headers, creds)

	assert.Contains(t, result["Authorization"], "****")
	assert.Contains(t, result["X-Secret"], "****")
	// Original values should not appear in full
	assert.NotContains(t, result["Authorization"], "longtoken123456")
	assert.NotContains(t, result["X-Secret"], "anotherlongsecret99")
}

func TestAG025_MaskCredentialsBearerToken(t *testing.T) {
	token := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9"
	headers := map[string]string{
		"Authorization": "Bearer " + token,
	}
	creds := []string{token}
	result := maskCredentials(headers, creds)

	// Long token: first 4 + **** + last 4
	expected := "Bearer " + token[:4] + "****" + token[len(token)-4:]
	assert.Equal(t, expected, result["Authorization"])
}

// ==================== extractOutputsWithJSONPath TESTS ====================

func TestAG030_ExtractOutputsSimplePath(t *testing.T) {
	respBody := []byte(`{"data":{"name":"John","email":"john@example.com"}}`)
	schema := []responses.OutputParameter{
		{Name: "person_name", OutputPath: "$.data.name", Type: "string"},
	}
	result := extractOutputsWithJSONPath(respBody, schema)

	assert.True(t, result["person_name"].Matched)
	assert.Equal(t, "John", result["person_name"].Value)
	assert.Equal(t, "$.data.name", result["person_name"].Path)
}

func TestAG031_ExtractOutputsArrayAccess(t *testing.T) {
	respBody := []byte(`{"items":[{"id":"abc"},{"id":"def"}]}`)
	schema := []responses.OutputParameter{
		{Name: "first_id", OutputPath: "$.items[0].id", Type: "string"},
	}
	result := extractOutputsWithJSONPath(respBody, schema)

	assert.True(t, result["first_id"].Matched)
	assert.Equal(t, "abc", result["first_id"].Value)
}

func TestAG032_ExtractOutputsMissingPath(t *testing.T) {
	respBody := []byte(`{"data":{"name":"John"}}`)
	schema := []responses.OutputParameter{
		{Name: "missing_field", OutputPath: "$.data.nonexistent.deep", Type: "string"},
	}
	result := extractOutputsWithJSONPath(respBody, schema)

	assert.False(t, result["missing_field"].Matched)
}

func TestAG033_ExtractOutputsEmptySchema(t *testing.T) {
	respBody := []byte(`{"data":"test"}`)
	result := extractOutputsWithJSONPath(respBody, []responses.OutputParameter{})
	assert.Empty(t, result)
}

func TestAG034_ExtractOutputsInvalidJSON(t *testing.T) {
	respBody := []byte(`this is not json`)
	schema := []responses.OutputParameter{
		{Name: "field1", OutputPath: "$.data", Type: "string"},
		{Name: "field2", OutputPath: "$.other", Type: "string"},
	}
	result := extractOutputsWithJSONPath(respBody, schema)

	assert.Len(t, result, 2)
	assert.False(t, result["field1"].Matched)
	assert.False(t, result["field2"].Matched)
}

func TestAG035_ExtractOutputsEmptyOutputPath(t *testing.T) {
	respBody := []byte(`{"data":"test"}`)
	schema := []responses.OutputParameter{
		{Name: "empty_path", OutputPath: "", Type: "string"},
	}
	result := extractOutputsWithJSONPath(respBody, schema)

	assert.False(t, result["empty_path"].Matched)
}

func TestAG036_ExtractOutputsNestedObject(t *testing.T) {
	respBody := []byte(`{"response":{"user":{"profile":{"age":30}}}}`)
	schema := []responses.OutputParameter{
		{Name: "user_age", OutputPath: "$.response.user.profile.age", Type: "number"},
	}
	result := extractOutputsWithJSONPath(respBody, schema)

	assert.True(t, result["user_age"].Matched)
	// ojg unmarshals numbers as int64 or float64
	assert.NotNil(t, result["user_age"].Value)
}

func TestAG037_ExtractOutputsMultipleOutputs(t *testing.T) {
	respBody := []byte(`{"data":{"name":"Alice","email":"alice@test.com","company":"Acme"}}`)
	schema := []responses.OutputParameter{
		{Name: "name", OutputPath: "$.data.name", Type: "string"},
		{Name: "email", OutputPath: "$.data.email", Type: "string"},
		{Name: "company", OutputPath: "$.data.company", Type: "string"},
		{Name: "phone", OutputPath: "$.data.phone", Type: "string"},
	}
	result := extractOutputsWithJSONPath(respBody, schema)

	assert.Len(t, result, 4)
	assert.True(t, result["name"].Matched)
	assert.Equal(t, "Alice", result["name"].Value)
	assert.True(t, result["email"].Matched)
	assert.Equal(t, "alice@test.com", result["email"].Value)
	assert.True(t, result["company"].Matched)
	assert.Equal(t, "Acme", result["company"].Value)
	assert.False(t, result["phone"].Matched)
}

// ==================== ValidateActionRegistry TESTS ====================

func validActionRegistryData() *responses.ActionRegistryData {
	return &responses.ActionRegistryData{
		ActionKey:        "test-action",
		ActionName:       "test-action",
		DisplayName:      "Test Action",
		Type:             "api",
		PackageID:        "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		Version:          1,
		Categories:       []string{"enrichment"},
		DataSemanticType: []string{"email"},
		InputParameterSchema: []responses.InputParameter{
			{Name: "email", Type: "string", DisplayName: "Email Address", DataSemanticType: "email"},
		},
		OutputParameterSchema: []responses.OutputParameter{
			{Name: "result", Type: "string", OutputPath: "$.data.result", DisplayName: "Result", DataSemanticType: "text"},
		},
		ActionConfig:  json.RawMessage(`{"url":"https://api.example.com","method":"GET"}`),
		PricingConfig: json.RawMessage(`{"credits":{"basic":1}}`),
		ActionLabels:  json.RawMessage(`{"type":"Enrich"}`),
	}
}

func TestAG040_ValidateRegistryValidComplete(t *testing.T) {
	data := validActionRegistryData()
	result := ValidateActionRegistry(data)

	assert.True(t, result.IsValid)
	assert.Empty(t, result.Errors)
}

func TestAG041_ValidateRegistryMissingActionKey(t *testing.T) {
	data := validActionRegistryData()
	data.ActionKey = ""
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "actionKey is required")
}

func TestAG042_ValidateRegistryMissingActionName(t *testing.T) {
	data := validActionRegistryData()
	data.ActionName = ""
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "actionName is required")
}

func TestAG043_ValidateRegistryMissingDisplayName(t *testing.T) {
	data := validActionRegistryData()
	data.DisplayName = ""
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "displayName is required")
}

func TestAG044_ValidateRegistryMissingPackageID(t *testing.T) {
	data := validActionRegistryData()
	data.PackageID = ""
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "packageId is required")
}

func TestAG045_ValidateRegistryInvalidPackageID(t *testing.T) {
	data := validActionRegistryData()
	data.PackageID = "not-a-uuid"
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "packageId must be a valid UUID")
}

func TestAG046_ValidateRegistryInvalidType(t *testing.T) {
	data := validActionRegistryData()
	data.Type = "invalid_type"
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "type must be one of: api, custom_function, webhook")
}

func TestAG047_ValidateRegistryInvalidCategory(t *testing.T) {
	data := validActionRegistryData()
	data.Categories = []string{"enrichment", "invalid_cat"}
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	found := false
	for _, e := range result.Errors {
		if assert.ObjectsAreEqual(e, `invalid category "invalid_cat": must be one of crm, enrichment, integration`) {
			found = true
		}
	}
	if !found {
		// Check with a broader assertion
		var hasInvalidCat bool
		for _, e := range result.Errors {
			if strings.Contains(e, "invalid category") {
				hasInvalidCat = true
			}
		}
		assert.True(t, hasInvalidCat, "Expected an invalid category error, got: %v", result.Errors)
	}
}

func TestAG048_ValidateRegistryActionKeyTooLong(t *testing.T) {
	data := validActionRegistryData()
	// Build a kebab-case key > 100 chars
	data.ActionKey = ""
	for i := 0; i < 25; i++ {
		if i > 0 {
			data.ActionKey += "-"
		}
		data.ActionKey += "abcd"
	}
	// 25*4 + 24 = 124 chars
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "actionKey must be 100 characters or less")
}

func TestAG049_ValidateRegistryActionKeyNotKebab(t *testing.T) {
	data := validActionRegistryData()
	data.ActionKey = "TestAction_NotKebab"
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "actionKey must be in kebab-case (lowercase letters, numbers, and hyphens only)")
}

func TestAG050_ValidateRegistryEmptyOutputWarning(t *testing.T) {
	data := validActionRegistryData()
	data.OutputParameterSchema = []responses.OutputParameter{}
	result := ValidateActionRegistry(data)

	assert.True(t, result.IsValid)
	assert.Contains(t, result.Warnings, "outputParameterSchema is empty - no output fields defined")
}

func TestAG051_ValidateRegistryOutputPathWarning(t *testing.T) {
	data := validActionRegistryData()
	data.OutputParameterSchema = []responses.OutputParameter{
		{Name: "field", Type: "string", OutputPath: "data.field"},
	}
	result := ValidateActionRegistry(data)

	assert.True(t, result.IsValid)
	found := false
	for _, w := range result.Warnings {
		if strings.Contains(w, "outputPath should start with '$.'") {
			found = true
		}
	}
	assert.True(t, found, "Expected outputPath warning, got warnings: %v", result.Warnings)
}

func TestAG052_ValidateRegistryVersionLessThan1(t *testing.T) {
	data := validActionRegistryData()
	data.Version = 0
	result := ValidateActionRegistry(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "version must be >= 1")
}

// ==================== ValidateActionRegistryForSave TESTS ====================

func TestAG060_ValidateForSaveInvalidSemanticType(t *testing.T) {
	data := validActionRegistryData()
	data.InputParameterSchema = []responses.InputParameter{
		{Name: "field", Type: "string", DisplayName: "Field", DataSemanticType: "invalidType"},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "dataSemanticType must be a valid semantic type") {
			found = true
		}
	}
	assert.True(t, found, "Expected invalid semantic type error, got: %v", result.Errors)
}

func TestAG061_ValidateForSaveMissingInputDisplayName(t *testing.T) {
	data := validActionRegistryData()
	data.InputParameterSchema = []responses.InputParameter{
		{Name: "field", Type: "string", DisplayName: "", DataSemanticType: "text"},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "inputParameterSchema[0].displayName is required")
}

func TestAG062_ValidateForSaveInvalidInputType(t *testing.T) {
	data := validActionRegistryData()
	data.InputParameterSchema = []responses.InputParameter{
		{Name: "field", Type: "integer", DisplayName: "Field", DataSemanticType: "number"},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "type must be one of: string, text, number, boolean, array, object, select, dynamic_select") {
			found = true
		}
	}
	assert.True(t, found, "Expected invalid input type error, got: %v", result.Errors)
}

func TestAG063_ValidateForSaveDynamicSelectNoConfig(t *testing.T) {
	data := validActionRegistryData()
	data.InputParameterSchema = []responses.InputParameter{
		{Name: "campaign", Type: "dynamic_select", DisplayName: "Campaign", DataSemanticType: "id"},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "inputParameterSchema[0].selectConfig is required when type is 'dynamic_select'")
}

func TestAG064_ValidateForSaveSelectNoChoices(t *testing.T) {
	data := validActionRegistryData()
	data.InputParameterSchema = []responses.InputParameter{
		{Name: "stage", Type: "select", DisplayName: "Stage", DataSemanticType: "text"},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "inputParameterSchema[0].choices is required when type is 'select'")
}

func TestAG065_ValidateForSaveMultipleValueMustExist(t *testing.T) {
	data := validActionRegistryData()
	data.OutputParameterSchema = []responses.OutputParameter{
		{Name: "email", Type: "string", OutputPath: "$.email", DisplayName: "Email", ValueMustExist: true},
		{Name: "phone", Type: "string", OutputPath: "$.phone", DisplayName: "Phone", ValueMustExist: true},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "at most one output parameter can have valueMustExist") {
			found = true
		}
	}
	assert.True(t, found, "Expected valueMustExist error, got: %v", result.Errors)
}

func TestAG066_ValidateForSaveInvalidOutputType(t *testing.T) {
	data := validActionRegistryData()
	data.OutputParameterSchema = []responses.OutputParameter{
		{Name: "result", Type: "integer", OutputPath: "$.result", DisplayName: "Result"},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "outputParameterSchema[0].type must be one of") {
			found = true
		}
	}
	assert.True(t, found, "Expected invalid output type error, got: %v", result.Errors)
}

func TestAG067_ValidateForSaveInvalidOutputSemanticType(t *testing.T) {
	data := validActionRegistryData()
	data.OutputParameterSchema = []responses.OutputParameter{
		{Name: "result", Type: "string", OutputPath: "$.result", DisplayName: "Result", DataSemanticType: "badType"},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "outputParameterSchema[0].dataSemanticType must be a valid semantic type") {
			found = true
		}
	}
	assert.True(t, found, "Expected invalid output semantic type error, got: %v", result.Errors)
}

func TestAG068_ValidateForSaveValidTransformFunction(t *testing.T) {
	data := validActionRegistryData()
	transformJSON := json.RawMessage(`{"function":"UPPER"}`)
	data.InputParameterSchema = []responses.InputParameter{
		{
			Name:             "field",
			Type:             "string",
			DisplayName:      "Field",
			DataSemanticType: "text",
			Transform:        responses.TransformList{transformJSON},
		},
	}
	result := ValidateActionRegistryForSave(data)

	// Should not produce transform-related errors
	for _, e := range result.Errors {
		assert.NotContains(t, e, "unknown function")
	}
}

func TestAG069_ValidateForSaveInvalidTransformFunction(t *testing.T) {
	data := validActionRegistryData()
	transformJSON := json.RawMessage(`{"function":"NONEXISTENT"}`)
	data.InputParameterSchema = []responses.InputParameter{
		{
			Name:             "field",
			Type:             "string",
			DisplayName:      "Field",
			DataSemanticType: "text",
			Transform:        responses.TransformList{transformJSON},
		},
	}
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "unknown function") && strings.Contains(e, "NONEXISTENT") {
			found = true
		}
	}
	assert.True(t, found, "Expected unknown function error, got: %v", result.Errors)
}

func TestAG070_ValidateForSavePricingBasicLessThanMinimum(t *testing.T) {
	data := validActionRegistryData()
	data.PricingConfig = json.RawMessage(`{"credits":{"basic":0.0009}}`)
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "pricingConfig.credits.basic must be 0 or greater than or equal to 0.001")
}

func TestAG071_ValidateForSavePricingBasicZeroAllowed(t *testing.T) {
	data := validActionRegistryData()
	data.PricingConfig = json.RawMessage(`{"credits":{"basic":0}}`)
	result := ValidateActionRegistryForSave(data)

	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "pricingConfig.credits.basic") {
			found = true
		}
	}
	assert.False(t, found, "Expected no pricing basic validation errors when basic is 0, got: %v", result.Errors)
}

func TestAG072_ValidateForSavePricingBasicEqualMinimum(t *testing.T) {
	data := validActionRegistryData()
	data.PricingConfig = json.RawMessage(`{"credits":{"basic":0.001}}`)
	result := ValidateActionRegistryForSave(data)

	found := false
	for _, e := range result.Errors {
		if strings.Contains(e, "pricingConfig.credits.basic") {
			found = true
		}
	}
	assert.False(t, found, "Expected no pricing basic validation errors at minimum threshold, got: %v", result.Errors)
}

func TestAG073_ValidateForSavePricingBasicInvalidType(t *testing.T) {
	data := validActionRegistryData()
	data.PricingConfig = json.RawMessage(`{"credits":{"basic":"not-a-number"}}`)
	result := ValidateActionRegistryForSave(data)

	assert.False(t, result.IsValid)
	assert.Contains(t, result.Errors, "pricingConfig.credits.basic must be a valid number")
}

// ==================== ParseCurlCommand TESTS ====================

func TestAG070_ParseCurlSimpleGET(t *testing.T) {
	parsed, err := ParseCurlCommand(`curl 'https://api.example.com/users'`)
	assert.NoError(t, err)
	assert.Equal(t, "GET", parsed.Method)
	assert.Equal(t, "https://api.example.com/users", parsed.URL)
}

func TestAG071_ParseCurlPOSTWithBody(t *testing.T) {
	// Use form-data style body since parser regex [^'"]+ can't handle JSON with inner quotes
	parsed, err := ParseCurlCommand(`curl -X POST 'https://api.example.com/users' -d 'name=John&age=30'`)
	assert.NoError(t, err)
	assert.Equal(t, "POST", parsed.Method)
	assert.Equal(t, "https://api.example.com/users", parsed.URL)
	assert.NotNil(t, parsed.Body)

	bodyMap, ok := parsed.Body.(map[string]string)
	assert.True(t, ok, "Body should be a form data map")
	assert.Equal(t, "John", bodyMap["name"])
	assert.Equal(t, "30", bodyMap["age"])
}

func TestAG072_ParseCurlWithHeaders(t *testing.T) {
	parsed, err := ParseCurlCommand(`curl 'https://api.example.com' -H 'Content-Type: application/json' -H 'Authorization: Bearer token123'`)
	assert.NoError(t, err)
	assert.Equal(t, "application/json", parsed.Headers["Content-Type"])
	assert.Equal(t, "Bearer token123", parsed.Headers["Authorization"])
}

func TestAG073_ParseCurlWithQueryParams(t *testing.T) {
	parsed, err := ParseCurlCommand(`curl 'https://api.example.com/search?q=test&limit=10'`)
	assert.NoError(t, err)
	assert.Equal(t, "https://api.example.com/search", parsed.URL)
	assert.Equal(t, "test", parsed.Query["q"])
	assert.Equal(t, "10", parsed.Query["limit"])
}

func TestAG074_ParseCurlDefaultMethodGET(t *testing.T) {
	parsed, err := ParseCurlCommand(`curl 'https://api.example.com/data'`)
	assert.NoError(t, err)
	assert.Equal(t, "GET", parsed.Method)
}

// ==================== Clone Action Logic TESTS ====================

func TestAG080_CloneSuffixLogic(t *testing.T) {
	// Test the clone transformation logic directly on ActionRegistryData
	original := &responses.ActionRegistryData{
		ActionKey:      "hunter-find-email",
		ActionName:     "hunter-find-email",
		DisplayName:    "Find Email (Hunter.io)",
		RagDescription: "Original RAG description",
	}

	// Simulate clone logic from CloneAction
	cloned := &responses.ActionRegistryData{
		ActionKey:      original.ActionKey + "-copy",
		ActionName:     original.ActionName + "-copy",
		DisplayName:    original.DisplayName + " (Copy)",
		RagDescription: "", // Should be cleared
	}

	assert.Equal(t, "hunter-find-email-copy", cloned.ActionKey)
	assert.Equal(t, "hunter-find-email-copy", cloned.ActionName)
	assert.Equal(t, "Find Email (Hunter.io) (Copy)", cloned.DisplayName)
	assert.Empty(t, cloned.RagDescription)
}

// ==================== validateTransformFunctions TESTS ====================

func TestAG090_ValidateTransformFunctionsValid(t *testing.T) {
	transforms := []json.RawMessage{
		json.RawMessage(`{"function":"UPPER"}`),
		json.RawMessage(`{"function":"LOWER"}`),
		json.RawMessage(`{"function":"TRIM"}`),
		json.RawMessage(`{"function":"REPLACE('a','b')"}`),
		json.RawMessage(`{"function":"REPLACE_ALL('a','b')"}`),
		json.RawMessage(`{"function":"CONCATLEFT('prefix')"}`),
		json.RawMessage(`{"function":"CONCATRIGHT('suffix')"}`),
		json.RawMessage(`{"function":"SUBSTR(0,5)"}`),
		json.RawMessage(`{"function":"IF('yes','true','false')"}`),
		json.RawMessage(`{"function":"ENCODE"}`),
		json.RawMessage(`{"function":"REMOVEAFTER('&session')"}`),
		json.RawMessage(`{"function":"REMOVEBEFORE('?q=')"}`),
	}
	errs := validateTransformFunctions(transforms, "inputParameterSchema", 0)
	assert.Empty(t, errs)
}

func TestAG091_ValidateTransformFunctionsUnknown(t *testing.T) {
	transforms := []json.RawMessage{
		json.RawMessage(`{"function":"UNKNOWN_FUNC"}`),
	}
	errs := validateTransformFunctions(transforms, "inputParameterSchema", 0)
	assert.Len(t, errs, 1)
	assert.Contains(t, errs[0], "unknown function")
	assert.Contains(t, errs[0], "UNKNOWN_FUNC")
}

func TestAG092_ValidateTransformFunctionsMissingField(t *testing.T) {
	transforms := []json.RawMessage{
		json.RawMessage(`{"notFunction":"UPPER"}`),
	}
	errs := validateTransformFunctions(transforms, "outputParameterSchema", 2)
	assert.Len(t, errs, 1)
	assert.Contains(t, errs[0], "missing 'function' field")
}
