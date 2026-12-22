package bundlevalidator

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/zohodc"
)

// ValidTransformFunctions aligns with VALID_TRANSFORM_FUNCTIONS in
// services/backend/services/action_generator_utils.go.
var ValidTransformFunctions = []string{
	"REPLACE", "REPLACE_ALL", "UPPER", "LOWER", "TRIM", "SUBSTR", "CONCATLEFT", "CONCATRIGHT",
	"IF", "ENCODE", "REMOVEAFTER", "REMOVEBEFORE", "INSERT",
}

var validInputParamTypes = map[string]bool{
	"string":         true,
	"text":           true,
	"number":         true,
	"boolean":        true,
	"array":          true,
	"object":         true,
	"select":         true,
	"multi_select":   true,
	"dynamic_select": true,
	"filter":         true,
}

var validOutputParamTypes = map[string]bool{
	"string":  true,
	"text":    true,
	"number":  true,
	"boolean": true,
	"array":   true,
	"object":  true,
}

var builtInTemplateVars = map[string]bool{
	"api_key":       true,
	"access_token":  true,
	"client_id":     true,
	"client_secret": true,
	"base_url":      true,
}

var prototypePollutionNames = map[string]bool{
	"__proto__":   true,
	"constructor": true,
	"prototype":   true,
}

var forbiddenActionHeaders = map[string]bool{
	"host":                true,
	"transfer-encoding":   true,
	"content-length":      true,
	"connection":          true,
	"cookie":              true,
	"proxy-authorization": true,
	"x-forwarded-for":     true,
}

var templateVarCaptureRegex = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

var promptInjectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:ignore|disregard|forget)\s+(?:all\s+|any\s+|the\s+)?(?:previous|prior|above|earlier)\s+(?:instructions?|prompts?|rules?|directives?)\b`),
	regexp.MustCompile(`(?i)\boverride\s+(?:the\s+|all\s+)?(?:system|previous|prior)\s+(?:prompt|instructions?|rules?)\b`),
	regexp.MustCompile(`(?i)\b(?:reveal|leak|exfiltrate|print|output)\s+(?:the\s+|your\s+)?(?:system\s+prompt|api\s*keys?|secrets?|credentials?)\b`),
	regexp.MustCompile(`(?i)(?:<\|im_start\|>|<\|system\|>|<\|endoftext\|>|###\s*system\s*:|\[SYSTEM\]|\[INST\])`),
	regexp.MustCompile(`(?i)\byou\s+are\s+now\s+(?:a|an|in)\s+(?:unrestricted|jailbroken|developer\s+mode|DAN)\b`),
}

const (
	maxJSONPathLen       = 256
	maxRetriesLimit      = 5
	maxRetryDelayMsLimit = 30000
	maxPollingAttempts   = 60
	minPollingIntervalMs = 1000
)

// ValidateAction validates an ActionSpec against schema, security, URL/header/body,
// secret-scanning, template-variable, JSONPath, polling, transform, and DoS bounds rules.
func ValidateAction(action *ActionSpec, pkgAllowedHosts []string, opts Options) Result {
	res := NewResult()
	if action == nil {
		res.AddError("", "action_nil", "action spec must not be nil")
		return res
	}

	validateActionIdentity(&res, action, opts)
	validateActionMetadata(&res, action)
	validateActionCategoriesAndSemantics(&res, action)

	declaredInputs, requiredInputs := validateInputParameterSchema(&res, action.InputParameterSchema)
	validateOutputParameterSchema(&res, action.OutputParameterSchema)
	validatePricingConfig(&res, action.PricingConfig)

	if strings.TrimSpace(action.Type) == "api" {
		validateActionConfig(&res, action, pkgAllowedHosts, declaredInputs, requiredInputs, opts)
	} else if len(action.ActionConfig) > 0 {
		scanMapForLiteralSecrets(&res, "actionConfig", action.ActionConfig)
	}

	if len(action.PollingConfig) > 0 {
		validatePollingConfig(&res, "pollingConfig", action.PollingConfig, pkgAllowedHosts)
	}

	return res
}

func validateActionIdentity(res *Result, action *ActionSpec, opts Options) {
	validateKeyField(res, "actionKey", action.ActionKey, "missing_action_key", "action_key_too_long", "invalid_action_key", opts)
	validateKeyField(res, "packageKey", action.PackageKey, "missing_package_key", "package_key_too_long", "invalid_package_key", opts)

	if action.Version < 0 {
		res.AddError("version", "invalid_version", "version must be >= 1")
	}

	if strings.TrimSpace(action.Type) == "" {
		res.AddError("type", "missing_action_type", "type is required")
	} else if !opts.AllowNonAPIActionTypes {
		switch action.Type {
		case "api":
			// valid in bundle mode
		case "custom_function", "webhook":
			res.AddError("type", "disallowed_action_type", fmt.Sprintf("action type %q is not allowed in bundles; only 'api' actions are permitted", action.Type))
		default:
			res.AddError("type", "invalid_action_type", fmt.Sprintf("action type %q is invalid; must be 'api'", action.Type))
		}
	} else {
		if action.Type != "api" && action.Type != "custom_function" && action.Type != "webhook" {
			res.AddError("type", "invalid_action_type", "type must be one of: api, custom_function, webhook")
		}
	}
}

func validateKeyField(res *Result, path, key, missingCode, tooLongCode, invalidCode string, opts Options) {
	if strings.TrimSpace(key) == "" {
		res.AddError(path, missingCode, fmt.Sprintf("%s is required", path))
		return
	}
	if len(key) > 100 {
		res.AddError(path, tooLongCode, fmt.Sprintf("%s must be 100 characters or less", path))
		return
	}
	if kebabKeyRegex.MatchString(key) {
		return
	}
	if opts.AllowLegacyKeys && legacyKeyRegex.MatchString(key) {
		res.AddWarning(path, "legacy_key_format", fmt.Sprintf("%s %q uses legacy key format; new entries must use kebab-case", path, key))
		return
	}
	res.AddError(path, invalidCode, fmt.Sprintf("%s %q must be kebab-case (lowercase letters, digits, and single hyphens)", path, key))
}

func validateActionMetadata(res *Result, action *ActionSpec) {
	if action.ActionName != "" {
		if len(action.ActionName) > 255 {
			res.AddError("actionName", "action_name_too_long", "actionName must be 255 characters or less")
		}
		res.Add(ValidateMetadataText("actionName", action.ActionName)...)
	}

	if strings.TrimSpace(action.DisplayName) == "" {
		res.AddError("displayName", "missing_display_name", "displayName is required")
	} else {
		if len(action.DisplayName) > 255 {
			res.AddError("displayName", "display_name_too_long", "displayName must be 255 characters or less")
		}
		res.Add(ValidateMetadataText("displayName", action.DisplayName)...)
		validateNoPromptInjection(res, "displayName", action.DisplayName)
	}

	if action.Description != "" {
		res.Add(ValidateMetadataText("description", action.Description)...)
		validateNoPromptInjection(res, "description", action.Description)
	}

	if action.RagDescription != "" {
		res.Add(ValidateMetadataText("ragDescription", action.RagDescription)...)
		validateNoPromptInjection(res, "ragDescription", action.RagDescription)
	}

	if action.IconURL != "" {
		res.Add(ValidateIconURL("iconUrl", action.IconURL)...)
	}

	if action.DocumentationURL != "" {
		validateDocumentationURL(res, "documentationUrl", action.DocumentationURL)
	}
}

func validateNoPromptInjection(res *Result, path, value string) {
	for _, pat := range promptInjectionPatterns {
		if pat.MatchString(value) {
			res.AddError(path, "prompt_injection_detected", fmt.Sprintf("%s contains suspected prompt-injection instructions", path))
			return
		}
	}
}

func validateDocumentationURL(res *Result, path, docURL string) {
	if len(docURL) > 500 {
		res.AddError(path, "documentation_url_too_long", "documentationUrl must be 500 characters or less")
	}
	for _, r := range docURL {
		if isBidiControlRune(r) {
			res.AddError(path, "unsafe_bidi_char", "documentationUrl contains disallowed Unicode bidirectional control characters")
			break
		}
		if isUnsafeControlRune(r) {
			res.AddError(path, "unsafe_control_char", "documentationUrl contains disallowed control characters")
			break
		}
	}
	if _, err := parseHTTPSHost(docURL); err != nil {
		res.AddError(path, "invalid_documentation_url", fmt.Sprintf("invalid documentationUrl: %v", err))
	}
}

func validateActionCategoriesAndSemantics(res *Result, action *ActionSpec) {
	if len(action.Categories) == 0 {
		res.AddWarning("categories", "missing_categories", "categories should include at least one valid category")
	} else {
		for i, cat := range action.Categories {
			path := fmt.Sprintf("categories[%d]", i)
			if !slices.Contains(ValidActionCategories, cat) {
				res.AddError(path, "invalid_category", fmt.Sprintf("invalid category %q: must be one of %s", cat, strings.Join(ValidActionCategories, ", ")))
			}
		}
	}

	for i, st := range action.DataSemanticType {
		path := fmt.Sprintf("dataSemanticType[%d]", i)
		if !slices.Contains(ValidDataSemanticTypes, st) {
			res.AddError(path, "invalid_semantic_type", fmt.Sprintf("invalid dataSemanticType %q", st))
		}
	}
}

func validateInputParameterSchema(res *Result, params []map[string]any) (map[string]bool, []string) {
	declared := make(map[string]bool, len(params))
	var required []string

	for i, param := range params {
		prefix := fmt.Sprintf("inputParameterSchema[%d]", i)
		name, _ := param["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			res.AddError(prefix+".name", "missing_parameter_name", fmt.Sprintf("%s.name is required", prefix))
		} else if prototypePollutionNames[name] {
			res.AddError(prefix+".name", "prototype_pollution_param", fmt.Sprintf("parameter name %q is forbidden to prevent prototype pollution", name))
		} else {
			if declared[name] {
				res.AddError(prefix+".name", "duplicate_parameter_name", fmt.Sprintf("duplicate input parameter name %q", name))
			}
			declared[name] = true
			if req, ok := param["required"].(bool); ok && req {
				required = append(required, name)
			}
		}

		displayName, _ := param["displayName"].(string)
		if strings.TrimSpace(displayName) == "" {
			res.AddError(prefix+".displayName", "missing_parameter_display_name", fmt.Sprintf("%s.displayName is required", prefix))
		} else {
			res.Add(ValidateMetadataText(prefix+".displayName", displayName)...)
		}

		if desc, ok := param["description"].(string); ok && desc != "" {
			res.Add(ValidateMetadataText(prefix+".description", desc)...)
		}

		paramType, _ := param["type"].(string)
		if strings.TrimSpace(paramType) == "" {
			res.AddError(prefix+".type", "missing_parameter_type", fmt.Sprintf("%s.type is required", prefix))
		} else if !validInputParamTypes[paramType] {
			res.AddError(prefix+".type", "invalid_parameter_type", fmt.Sprintf("%s.type %q must be one of: string, text, number, boolean, array, object, select, dynamic_select, filter", prefix, paramType))
		}

		if inputType, ok := param["input_type"].(string); ok && inputType != "" {
			if inputType != "column" && inputType != "direct" {
				res.AddError(prefix+".input_type", "invalid_input_type", fmt.Sprintf("%s.input_type must be one of: column, direct (got: %s)", prefix, inputType))
			}
		}

		if semType, ok := param["dataSemanticType"].(string); ok && semType != "" {
			if !slices.Contains(ValidDataSemanticTypes, semType) {
				res.AddError(prefix+".dataSemanticType", "invalid_semantic_type", fmt.Sprintf("%s.dataSemanticType %q is not a valid semantic type", prefix, semType))
			}
		}

		if rawTransform, exists := param["transform"]; exists && rawTransform != nil {
			validateTransforms(res, prefix+".transform", rawTransform)
		}

		switch paramType {
		case "dynamic_select":
			validateDynamicSelectConfig(res, prefix, param["selectConfig"])
		case "select":
			validateLabelValueSlice(res, prefix+".choices", param["choices"], "choices is required when type is 'select'")
		case "multi_select":
			validateLabelValueSlice(res, prefix+".choices", param["choices"], "choices is required when type is 'multi_select'")
		case "filter":
			validateLabelValueSlice(res, prefix+".field", param["field"], "field is required when type is 'filter'")
			validateLabelValueSlice(res, prefix+".operator", param["operator"], "operator is required when type is 'filter'")
		}
	}

	return declared, required
}

func validateDynamicSelectConfig(res *Result, prefix string, raw any) {
	cfg, ok := raw.(map[string]any)
	if !ok || len(cfg) == 0 {
		res.AddError(prefix+".selectConfig", "missing_select_config", fmt.Sprintf("%s.selectConfig is required when type is 'dynamic_select'", prefix))
		return
	}
	actionID, _ := cfg["actionId"].(string)
	actionKey, _ := cfg["actionKey"].(string)
	if strings.TrimSpace(actionID) == "" && strings.TrimSpace(actionKey) == "" {
		res.AddError(prefix+".selectConfig.actionKey", "missing_select_config_field", fmt.Sprintf("%s.selectConfig.actionKey (or actionId) is required", prefix))
	}
	if labelPath, _ := cfg["labelPath"].(string); strings.TrimSpace(labelPath) == "" {
		res.AddError(prefix+".selectConfig.labelPath", "missing_select_config_field", fmt.Sprintf("%s.selectConfig.labelPath is required", prefix))
	} else {
		validateJSONPath(res, prefix+".selectConfig.labelPath", labelPath, false)
	}
	if valuePath, _ := cfg["valuePath"].(string); strings.TrimSpace(valuePath) == "" {
		res.AddError(prefix+".selectConfig.valuePath", "missing_select_config_field", fmt.Sprintf("%s.selectConfig.valuePath is required", prefix))
	} else {
		validateJSONPath(res, prefix+".selectConfig.valuePath", valuePath, false)
	}
}

func validateLabelValueSlice(res *Result, path string, raw any, missingMsg string) {
	items, ok := toMapSlice(raw)
	if !ok || len(items) == 0 {
		res.AddError(path, "missing_parameter_options", fmt.Sprintf("%s: %s", path, missingMsg))
		return
	}
	for j, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, j)
		if _, hasLabel := item["label"]; !hasLabel {
			res.AddError(itemPath, "missing_option_label", fmt.Sprintf("%s: missing 'label' property", itemPath))
		}
		if _, hasValue := item["value"]; !hasValue {
			res.AddError(itemPath, "missing_option_value", fmt.Sprintf("%s: missing 'value' property", itemPath))
		}
	}
}

func validateOutputParameterSchema(res *Result, params []map[string]any) {
	if len(params) == 0 {
		res.AddWarning("outputParameterSchema", "empty_output_schema", "outputParameterSchema is empty - no output fields defined")
		return
	}

	seen := make(map[string]bool, len(params))
	valueMustExistCount := 0

	for i, param := range params {
		prefix := fmt.Sprintf("outputParameterSchema[%d]", i)
		name, _ := param["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			res.AddError(prefix+".name", "missing_parameter_name", fmt.Sprintf("%s.name is required", prefix))
		} else if prototypePollutionNames[name] {
			res.AddError(prefix+".name", "prototype_pollution_param", fmt.Sprintf("parameter name %q is forbidden to prevent prototype pollution", name))
		} else {
			if seen[name] {
				res.AddError(prefix+".name", "duplicate_parameter_name", fmt.Sprintf("duplicate output parameter name %q", name))
			}
			seen[name] = true
		}

		displayName, _ := param["displayName"].(string)
		if strings.TrimSpace(displayName) == "" {
			res.AddError(prefix+".displayName", "missing_parameter_display_name", fmt.Sprintf("%s.displayName is required", prefix))
		} else {
			res.Add(ValidateMetadataText(prefix+".displayName", displayName)...)
		}

		if desc, ok := param["description"].(string); ok && desc != "" {
			res.Add(ValidateMetadataText(prefix+".description", desc)...)
		}

		paramType, _ := param["type"].(string)
		if strings.TrimSpace(paramType) == "" {
			res.AddError(prefix+".type", "missing_parameter_type", fmt.Sprintf("%s.type is required", prefix))
		} else if !validOutputParamTypes[paramType] {
			res.AddError(prefix+".type", "invalid_parameter_type", fmt.Sprintf("%s.type %q must be one of: string, text, number, boolean, array, object", prefix, paramType))
		}

		outputPath, _ := param["outputPath"].(string)
		if strings.TrimSpace(outputPath) == "" {
			res.AddError(prefix+".outputPath", "missing_output_path", fmt.Sprintf("%s.outputPath is required", prefix))
		} else {
			validateJSONPath(res, prefix+".outputPath", outputPath, true)
		}

		if semType, ok := param["dataSemanticType"].(string); ok && semType != "" {
			if !slices.Contains(ValidDataSemanticTypes, semType) {
				res.AddError(prefix+".dataSemanticType", "invalid_semantic_type", fmt.Sprintf("%s.dataSemanticType %q is not a valid semantic type", prefix, semType))
			}
		}

		if rawTransform, exists := param["transform"]; exists && rawTransform != nil {
			validateTransforms(res, prefix+".transform", rawTransform)
		}

		if vme, ok := param["valueMustExist"].(bool); ok && vme {
			valueMustExistCount++
		}
	}

	if valueMustExistCount > 1 {
		res.AddError("outputParameterSchema", "multiple_value_must_exist", fmt.Sprintf("at most one output parameter can have valueMustExist set to true (found %d)", valueMustExistCount))
	}
}

func validateJSONPath(res *Result, path, expr string, warnIfNoPrefix bool) {
	if len(expr) > maxJSONPathLen {
		res.AddError(path, "jsonpath_too_long", fmt.Sprintf("%s exceeds maximum length of %d characters", path, maxJSONPathLen))
	}
	if strings.Contains(expr, "?(") {
		res.AddError(path, "jsonpath_script_predicate_not_allowed", fmt.Sprintf("%s must not contain filter/script predicates '?('", path))
	}
	if strings.Contains(expr, "..") {
		res.AddError(path, "jsonpath_recursive_descent_not_allowed", fmt.Sprintf("%s must not contain recursive descent '..'", path))
	}
	for _, r := range expr {
		if isBidiControlRune(r) {
			res.AddError(path, "unsafe_bidi_char", fmt.Sprintf("%s contains disallowed Unicode bidirectional control characters", path))
			break
		}
		if isUnsafeControlRune(r) {
			res.AddError(path, "unsafe_control_char", fmt.Sprintf("%s contains disallowed control characters", path))
			break
		}
	}
	if warnIfNoPrefix && !strings.HasPrefix(expr, "$.") && !strings.HasPrefix(expr, "$[") && expr != "$" {
		res.AddWarning(path, "output_path_format", fmt.Sprintf("%s should start with '$.' (current: %s)", path, expr))
	}
}

func validateTransforms(res *Result, path string, raw any) {
	items, ok := toMapSlice(raw)
	if !ok {
		res.AddError(path, "unsafe_transform_function", fmt.Sprintf("%s must be an array of transform objects", path))
		return
	}

	for j, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, j)
		fnVal, exists := item["function"]
		if !exists {
			res.AddError(itemPath, "unsafe_transform_function", fmt.Sprintf("%s: missing 'function' field", itemPath))
			continue
		}
		fnStr, ok := fnVal.(string)
		if !ok || strings.TrimSpace(fnStr) == "" {
			res.AddError(itemPath, "unsafe_transform_function", fmt.Sprintf("%s: 'function' must be a non-empty string", itemPath))
			continue
		}

		funcName := strings.TrimSpace(fnStr)
		if idx := strings.Index(funcName, "("); idx > 0 {
			funcName = strings.TrimSpace(funcName[:idx])
		}
		if !slices.Contains(ValidTransformFunctions, funcName) {
			res.AddError(itemPath, "unsafe_transform_function", fmt.Sprintf("%s: unknown or unsafe transform function %q; allowed: %s", itemPath, funcName, strings.Join(ValidTransformFunctions, ", ")))
			continue
		}

		// Ensure any optional regex/pattern argument compiles cleanly under Go RE2.
		for _, regexKey := range []string{"pattern", "regex"} {
			if pat, ok := item[regexKey].(string); ok && pat != "" {
				if _, err := regexp.Compile(pat); err != nil {
					res.AddError(itemPath+"."+regexKey, "invalid_transform_regex", fmt.Sprintf("%s.%s must be a valid RE2 regular expression: %v", itemPath, regexKey, err))
				}
			}
		}
	}
}

func validatePricingConfig(res *Result, pricingConfig map[string]any) {
	if len(pricingConfig) == 0 {
		return
	}
	if creditsMap, ok := pricingConfig["credits"].(map[string]any); ok {
		if basicValue, hasBasic := creditsMap["basic"]; hasBasic {
			basicCredits, parsed := parseNumericValue(basicValue)
			if !parsed {
				res.AddError("pricingConfig.credits.basic", "invalid_pricing_credits", "pricingConfig.credits.basic must be a valid number")
			} else if basicCredits != 0 && basicCredits < 0.001 {
				res.AddError("pricingConfig.credits.basic", "invalid_pricing_credits", "pricingConfig.credits.basic must be 0 or greater than or equal to 0.001")
			}
		}
	}
	scanMapForLiteralSecrets(res, "pricingConfig", pricingConfig)
}

func validateActionConfig(
	res *Result,
	action *ActionSpec,
	pkgAllowedHosts []string,
	declaredInputs map[string]bool,
	requiredInputs []string,
	opts Options,
) {
	cfg := action.ActionConfig
	if len(cfg) == 0 {
		res.AddError("actionConfig", "missing_action_config", "actionConfig is required for 'api' actions")
		return
	}

	referencedVars := make(map[string]bool)
	queryAuthAllowed := authAllowsQueryPlacement(action, opts)

	// 1. Validate URL
	rawURL, _ := cfg["url"].(string)
	validateActionURL(res, rawURL, pkgAllowedHosts, declaredInputs, referencedVars, queryAuthAllowed)

	// 2. Validate HTTP method
	method := ""
	rawMethod, hasMethod := cfg["method"]
	if !hasMethod || rawMethod == nil {
		res.AddError("actionConfig.method", "missing_http_method", "actionConfig.method is required")
	} else if m, ok := rawMethod.(string); !ok || strings.TrimSpace(m) == "" {
		res.AddError("actionConfig.method", "invalid_http_method", fmt.Sprintf("actionConfig.method must be one of: %s", strings.Join(ValidHTTPMethods, ", ")))
	} else {
		method = strings.ToUpper(strings.TrimSpace(m))
		if !slices.Contains(ValidHTTPMethods, method) {
			res.AddError("actionConfig.method", "invalid_http_method", fmt.Sprintf("actionConfig.method %q must be one of: %s", m, strings.Join(ValidHTTPMethods, ", ")))
		}
	}

	// 3. Validate headers
	if rawHeaders, exists := cfg["headers"]; exists && rawHeaders != nil {
		headers, ok := toStringMap(rawHeaders)
		if !ok {
			res.AddError("actionConfig.headers", "invalid_action_headers", "actionConfig.headers must be a map of header names to string values")
		} else {
			for k, v := range headers {
				headerPath := fmt.Sprintf("actionConfig.headers.%s", k)
				if forbiddenActionHeaders[strings.ToLower(strings.TrimSpace(k))] {
					res.AddError(headerPath, "forbidden_header", fmt.Sprintf("header %q is forbidden in action definitions", k))
				} else if !IsValidHeaderName(k) {
					res.AddError(headerPath, "invalid_header_name", fmt.Sprintf("header name %q is not a valid RFC 7230 token", k))
				}
				if containsCRLFOrNull(v) {
					res.AddError(headerPath, "header_crlf_injection", fmt.Sprintf("header %q value must not contain CR, LF, or NUL characters", k))
				}
				if ScanLiteralSecret(k, v) {
					res.AddError(headerPath, "literal_secret_detected", fmt.Sprintf("header %q appears to contain a literal secret; use a template placeholder such as '{{api_key}}'", k))
				}
				checkTemplateVarsInString(res, headerPath, v, declaredInputs, referencedVars)
			}
		}
	}

	// 4. Validate query / queryParams
	for _, queryField := range []string{"query", "queryParams"} {
		if rawQuery, exists := cfg[queryField]; exists && rawQuery != nil {
			validateActionQueryMap(res, "actionConfig."+queryField, rawQuery, declaredInputs, referencedVars, queryAuthAllowed)
		}
	}

	// 5. Validate body
	if rawBody, exists := cfg["body"]; exists && rawBody != nil {
		if (method == "GET" || method == "HEAD") && isNonEmptyBody(rawBody) {
			res.AddError("actionConfig.body", "body_not_allowed_for_method", fmt.Sprintf("non-empty body is not allowed for HTTP %s requests", method))
		}
		if bodyStr, ok := rawBody.(string); ok {
			trimmedBody := strings.TrimSpace(bodyStr)
			if strings.HasPrefix(trimmedBody, "{") || strings.HasPrefix(trimmedBody, "[") {
				var parsed any
				if err := json.Unmarshal([]byte(trimmedBody), &parsed); err == nil {
					walkActionValue(res, "actionConfig.body", "body", parsed, declaredInputs, referencedVars)
				} else {
					walkActionValue(res, "actionConfig.body", "body", rawBody, declaredInputs, referencedVars)
				}
			} else {
				walkActionValue(res, "actionConfig.body", "body", rawBody, declaredInputs, referencedVars)
			}
		} else {
			walkActionValue(res, "actionConfig.body", "body", rawBody, declaredInputs, referencedVars)
		}
	}

	// 6. Validate DoS bounds (maxRetries, maxRetryDelay, nested retryConfig, pollingConfig)
	validateRetryBounds(res, "actionConfig", cfg)
	if retryCfg, ok := cfg["retryConfig"].(map[string]any); ok {
		validateRetryBounds(res, "actionConfig.retryConfig", retryCfg)
	}
	for key, value := range cfg {
		if !strings.EqualFold(key, "pollingConfig") {
			continue
		}
		if nestedPolling, ok := value.(map[string]any); ok {
			validatePollingConfig(res, "actionConfig."+key, nestedPolling, pkgAllowedHosts)
		} else if value != nil {
			res.AddError("actionConfig."+key, "invalid_polling_config", "pollingConfig must be an object")
		}
	}

	// 7. Validate optional JSONPath fields in actionConfig
	for _, jpField := range []string{"responsePath", "dataPath", "resultsPath"} {
		if jp, ok := cfg[jpField].(string); ok && jp != "" {
			validateJSONPath(res, "actionConfig."+jpField, jp, false)
		}
	}

	// 8. Scan remaining fields in actionConfig for secrets and template vars
	for k, v := range cfg {
		switch k {
		case "url", "method", "headers", "query", "queryParams", "body", "maxRetries", "maxRetryDelay", "retryConfig", "pollingConfig":
			continue
		}
		walkActionValue(res, "actionConfig."+k, k, v, declaredInputs, referencedVars)
	}

	// 9. Warn on unreferenced required input parameters
	for _, reqName := range requiredInputs {
		if !referencedVars[reqName] {
			res.AddWarning("inputParameterSchema", "unreferenced_required_input", fmt.Sprintf("required input parameter %q is not referenced in actionConfig", reqName))
		}
	}
}

const zohoAPIDomainPlaceholder = "{{zoho_api_domain}}"

func validateActionURL(
	res *Result,
	rawURL string,
	pkgAllowedHosts []string,
	declaredInputs map[string]bool,
	referencedVars map[string]bool,
	queryAuthAllowed bool,
) {
	trimmed := strings.TrimSpace(rawURL)
	// Zoho actions take their host from the connection's data center at run time (always an
	// allowlisted Zoho host), so they are checked here as the India host.
	if strings.HasPrefix(trimmed, zohoAPIDomainPlaceholder) {
		trimmed = zohodc.DefaultAPIDomain + strings.TrimPrefix(trimmed, zohoAPIDomainPlaceholder)
	}
	if trimmed == "" {
		res.AddError("actionConfig.url", "missing_action_url", "actionConfig.url is required")
		return
	}

	if containsCRLFOrNull(trimmed) {
		res.AddError("actionConfig.url", "invalid_action_url", "actionConfig.url must not contain CR, LF, or NUL characters")
		return
	}

	if strings.Contains(trimmed, `\`) {
		res.AddError("actionConfig.url", "invalid_url_backslash", "actionConfig.url must not contain backslashes")
		return
	}

	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "https://") {
		res.AddError("actionConfig.url", "insecure_url_scheme", "actionConfig.url must use the https:// scheme")
		return
	}

	rest := trimmed[len("https://"):]
	authorityEnd := strings.IndexAny(rest, "/?#")
	authority := rest
	pathAndQuery := ""
	if authorityEnd >= 0 {
		authority = rest[:authorityEnd]
		pathAndQuery = rest[authorityEnd:]
	}

	if strings.Contains(authority, "@") {
		res.AddError("actionConfig.url", "url_userinfo_not_allowed", "actionConfig.url must not contain embedded userinfo ('@')")
		return
	}

	if strings.Contains(authority, "{{") || strings.Contains(authority, "}}") || strings.Contains(authority, "${") {
		res.AddError("actionConfig.url", "url_host_template_not_allowed", "actionConfig.url must not contain template variables in scheme, host, or port")
		return
	}

	host, err := parseHTTPSHost("https://" + authority)
	if err != nil {
		res.AddError("actionConfig.url", "invalid_action_url", fmt.Sprintf("invalid actionConfig.url: %v", err))
		return
	}

	if len(pkgAllowedHosts) == 0 {
		res.AddError("actionConfig.url", "missing_package_allowed_hosts", "package must define allowedHosts (or testConfig.endpoint) before api actions can be validated")
	} else if !HostMatchesAllowlist(host, pkgAllowedHosts) {
		res.AddError("actionConfig.url", "action_host_not_allowed", fmt.Sprintf("actionConfig.url host %q is not permitted by package allowedHosts", host))
	}

	if pathAndQuery != "" {
		checkTemplateVarsInString(res, "actionConfig.url", pathAndQuery, declaredInputs, referencedVars)

		if qIdx := strings.Index(pathAndQuery, "?"); qIdx >= 0 {
			rawQuery := pathAndQuery[qIdx+1:]
			if hashIdx := strings.Index(rawQuery, "#"); hashIdx >= 0 {
				rawQuery = rawQuery[:hashIdx]
			}
			if parsedQ, err := url.ParseQuery(rawQuery); err == nil {
				for k, vals := range parsedQ {
					for _, v := range vals {
						if ScanLiteralSecret(k, v) {
							res.AddError("actionConfig.url", "literal_secret_detected", fmt.Sprintf("URL query parameter %q appears to contain a literal secret", k))
						}
						if !queryAuthAllowed && referencesVar(v, "api_key") {
							res.AddError("actionConfig.url", "api_key_in_query_not_allowed", "passing {{api_key}} in URL query parameters is not allowed unless package authConfig uses 'query' placement")
						}
					}
				}
			} else if !queryAuthAllowed && referencesVar(rawQuery, "api_key") {
				res.AddError("actionConfig.url", "api_key_in_query_not_allowed", "passing {{api_key}} in URL query parameters is not allowed unless package authConfig uses 'query' placement")
			}
		}
	}
}

func validateActionQueryMap(
	res *Result,
	path string,
	raw any,
	declaredInputs map[string]bool,
	referencedVars map[string]bool,
	queryAuthAllowed bool,
) {
	m, ok := raw.(map[string]any)
	if !ok {
		if sm, ok2 := raw.(map[string]string); ok2 {
			m = make(map[string]any, len(sm))
			for k, v := range sm {
				m[k] = v
			}
		} else {
			res.AddError(path, "invalid_query_params", fmt.Sprintf("%s must be an object", path))
			return
		}
	}

	for k, v := range m {
		entryPath := fmt.Sprintf("%s.%s", path, k)
		if s, ok := v.(string); ok {
			if containsCRLFOrNull(s) {
				res.AddError(entryPath, "invalid_query_value", fmt.Sprintf("%s must not contain CR, LF, or NUL characters", entryPath))
			}
			if !queryAuthAllowed && referencesVar(s, "api_key") {
				res.AddError(entryPath, "api_key_in_query_not_allowed", "passing {{api_key}} in query parameters is not allowed unless package authConfig uses 'query' placement")
			}
		}
		walkActionValue(res, entryPath, k, v, declaredInputs, referencedVars)
	}
}

func walkActionValue(
	res *Result,
	path, key string,
	val any,
	declaredInputs map[string]bool,
	referencedVars map[string]bool,
) {
	switch v := val.(type) {
	case string:
		if ScanLiteralSecret(key, v) {
			res.AddError(path, "literal_secret_detected", fmt.Sprintf("%s appears to contain a literal secret; use a template placeholder instead", path))
		}
		checkTemplateVarsInString(res, path, v, declaredInputs, referencedVars)
	case map[string]any:
		for k, child := range v {
			walkActionValue(res, path+"."+k, k, child, declaredInputs, referencedVars)
		}
	case map[string]string:
		for k, s := range v {
			walkActionValue(res, path+"."+k, k, s, declaredInputs, referencedVars)
		}
	case []any:
		for i, item := range v {
			walkActionValue(res, fmt.Sprintf("%s[%d]", path, i), key, item, declaredInputs, referencedVars)
		}
	case []map[string]any:
		for i, item := range v {
			walkActionValue(res, fmt.Sprintf("%s[%d]", path, i), key, item, declaredInputs, referencedVars)
		}
	}
}

func checkTemplateVarsInString(
	res *Result,
	path, s string,
	declaredInputs map[string]bool,
	referencedVars map[string]bool,
) {
	matches := templateVarCaptureRegex.FindAllStringSubmatch(s, -1)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		rawVar := strings.TrimSpace(m[1])
		rootVar := extractRootVarName(rawVar)
		if rootVar == "" {
			continue
		}
		referencedVars[rootVar] = true
		if !builtInTemplateVars[rootVar] && !declaredInputs[rootVar] {
			res.AddError(path, "undeclared_template_var", fmt.Sprintf("template variable %q is not declared in inputParameterSchema or built-ins", rawVar))
		}
	}
}

func extractRootVarName(expr string) string {
	idx := strings.IndexAny(expr, ".[")
	if idx > 0 {
		return strings.TrimSpace(expr[:idx])
	}
	return strings.TrimSpace(expr)
}

func referencesVar(s, target string) bool {
	matches := templateVarCaptureRegex.FindAllStringSubmatch(s, -1)
	for _, m := range matches {
		if len(m) >= 2 && extractRootVarName(m[1]) == target {
			return true
		}
	}
	return false
}

func authAllowsQueryPlacement(action *ActionSpec, opts Options) bool {
	authCfg := opts.PackageAuthConfig
	if authCfg == nil && opts.Lookup != nil && action.PackageKey != "" {
		if pkg, ok := opts.Lookup.PackageByKey(action.PackageKey); ok && pkg != nil {
			authCfg = pkg.AuthConfig
		}
	}
	if len(authCfg) == 0 {
		return false
	}
	if p, ok := authCfg["placement"].(string); ok && strings.EqualFold(strings.TrimSpace(p), "query") {
		return true
	}
	if rawFields, exists := authCfg["fields"]; exists && rawFields != nil {
		if fields, ok := toMapSlice(rawFields); ok {
			for _, f := range fields {
				if p, ok := f["placement"].(string); ok && strings.EqualFold(strings.TrimSpace(p), "query") {
					return true
				}
			}
		}
	}
	return false
}

func validateRetryBounds(res *Result, prefix string, cfg map[string]any) {
	if rawRetries, exists := cfg["maxRetries"]; exists && rawRetries != nil {
		retries, ok := parseNumericValue(rawRetries)
		if !ok {
			res.AddError(prefix+".maxRetries", "invalid_dos_bound", fmt.Sprintf("%s.maxRetries must be a number", prefix))
		} else if retries < 0 {
			res.AddError(prefix+".maxRetries", "invalid_dos_bound", fmt.Sprintf("%s.maxRetries must be >= 0", prefix))
		} else if retries > maxRetriesLimit {
			res.AddError(prefix+".maxRetries", "max_retries_exceeded", fmt.Sprintf("%s.maxRetries must be <= %d (got %v)", prefix, maxRetriesLimit, retries))
		}
	}

	if rawDelay, exists := cfg["maxRetryDelay"]; exists && rawDelay != nil {
		delay, ok := parseNumericValue(rawDelay)
		if !ok {
			res.AddError(prefix+".maxRetryDelay", "invalid_dos_bound", fmt.Sprintf("%s.maxRetryDelay must be a number", prefix))
		} else if delay < 0 {
			res.AddError(prefix+".maxRetryDelay", "invalid_dos_bound", fmt.Sprintf("%s.maxRetryDelay must be >= 0", prefix))
		} else if delay > maxRetryDelayMsLimit {
			res.AddError(prefix+".maxRetryDelay", "max_retry_delay_exceeded", fmt.Sprintf("%s.maxRetryDelay must be <= %d ms (got %v)", prefix, maxRetryDelayMsLimit, delay))
		}
	}
}

func validatePollingConfig(res *Result, prefix string, cfg map[string]any, pkgAllowedHosts []string) {
	for key, value := range cfg {
		if !strings.EqualFold(key, "pollingUrl") {
			continue
		}
		pollingURL, _ := value.(string)
		host, err := parseHTTPSHost(pollingURL)
		if err != nil {
			res.AddError(prefix+"."+key, "invalid_polling_url", err.Error())
		} else if !HostMatchesAllowlist(host, pkgAllowedHosts) {
			res.AddError(prefix+"."+key, "polling_host_not_allowed", "polling URL host must be permitted by the package allowlist")
		}
	}

	if rawAttempts, exists := cfg["maxAttempts"]; exists && rawAttempts != nil {
		attempts, ok := parseNumericValue(rawAttempts)
		if !ok {
			res.AddError(prefix+".maxAttempts", "invalid_polling_config", fmt.Sprintf("%s.maxAttempts must be a number", prefix))
		} else if attempts < 1 {
			res.AddError(prefix+".maxAttempts", "invalid_polling_config", fmt.Sprintf("%s.maxAttempts must be >= 1", prefix))
		} else if attempts > maxPollingAttempts {
			res.AddError(prefix+".maxAttempts", "polling_max_attempts_exceeded", fmt.Sprintf("%s.maxAttempts must be <= %d (got %v)", prefix, maxPollingAttempts, attempts))
		}
	}

	if rawInterval, exists := cfg["intervalMs"]; exists && rawInterval != nil {
		interval, ok := parseNumericValue(rawInterval)
		if !ok {
			res.AddError(prefix+".intervalMs", "invalid_polling_config", fmt.Sprintf("%s.intervalMs must be a number", prefix))
		} else if interval < minPollingIntervalMs {
			res.AddError(prefix+".intervalMs", "polling_interval_too_short", fmt.Sprintf("%s.intervalMs must be >= %d ms (got %v)", prefix, minPollingIntervalMs, interval))
		}
	}

	for _, jpField := range []string{"statusPath", "resultPath", "jobIdPath", "errorPath"} {
		if jp, ok := cfg[jpField].(string); ok && jp != "" {
			validateJSONPath(res, prefix+"."+jpField, jp, false)
		}
	}

	scanMapForLiteralSecrets(res, prefix, cfg)
}

func isNonEmptyBody(raw any) bool {
	if raw == nil {
		return false
	}
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case map[string]any:
		return len(v) > 0
	case map[string]string:
		return len(v) > 0
	case []any:
		return len(v) > 0
	default:
		return true
	}
}

func containsCRLFOrNull(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

func parseNumericValue(value any) (float64, bool) {
	var parsed float64
	switch v := value.(type) {
	case float64:
		parsed = v
	case float32:
		parsed = float64(v)
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		parsed = f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		parsed = f
	default:
		return 0, false
	}
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, false
	}
	return parsed, true
}
