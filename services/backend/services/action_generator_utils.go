package services

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// ParsedCurl represents a parsed curl command
type ParsedCurl struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    interface{}       `json:"body,omitempty"`
	Query   map[string]string `json:"query,omitempty"`
}

// ParsedResponse represents a parsed API response
type ParsedResponse struct {
	StatusCode int               `json:"statusCode,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       interface{}       `json:"body"`
	IsJSON     bool              `json:"isJson"`
}

// ValidationResult contains validation errors and warnings
type ValidationResult struct {
	IsValid  bool     `json:"isValid"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

// ParseCurlCommand parses a curl command string
func ParseCurlCommand(curlCommand string) (*ParsedCurl, error) {
	result := &ParsedCurl{
		Method:  "GET",
		Headers: make(map[string]string),
		Query:   make(map[string]string),
	}

	// Normalize whitespace
	command := strings.TrimSpace(curlCommand)
	command = regexp.MustCompile(`\s+`).ReplaceAllString(command, " ")

	// Extract method (-X flag)
	methodRegex := regexp.MustCompile(`-X\s+(\w+)`)
	if match := methodRegex.FindStringSubmatch(command); match != nil {
		result.Method = strings.ToUpper(match[1])
	}

	// Extract URL
	urlRegex := regexp.MustCompile(`--url\s+['"]?([^'"\s]+)['"]?|['"](https?://[^'"]+)['"]|(https?://[^\s]+)`)
	if match := urlRegex.FindStringSubmatch(command); match != nil {
		rawURL := ""
		for i := 1; i < len(match); i++ {
			if match[i] != "" {
				rawURL = match[i]
				break
			}
		}

		// Parse URL and extract query parameters
		parsedURL, err := url.Parse(rawURL)
		if err == nil {
			result.URL = parsedURL.Scheme + "://" + parsedURL.Host + parsedURL.Path

			// Extract query parameters
			for key, values := range parsedURL.Query() {
				if len(values) > 0 {
					result.Query[key] = values[0]
				}
			}
		} else {
			result.URL = rawURL
		}
	}

	// Extract headers (-H or --header flags)
	headerRegex := regexp.MustCompile(`-H\s+['"]([^'"]+)['"]|--header\s+['"]([^'"]+)['"]`)
	matches := headerRegex.FindAllStringSubmatch(command, -1)
	for _, match := range matches {
		headerStr := match[1]
		if headerStr == "" {
			headerStr = match[2]
		}

		if colonIndex := strings.Index(headerStr, ":"); colonIndex > 0 {
			key := strings.TrimSpace(headerStr[:colonIndex])
			value := strings.TrimSpace(headerStr[colonIndex+1:])
			result.Headers[key] = value
		}
	}

	// Extract body data (-d, --data, --data-raw, --data-binary)
	bodyRegex := regexp.MustCompile(`-d\s+['"]([^'"]+)['"]|--data\s+['"]([^'"]+)['"]|--data-raw\s+['"]([^'"]+)['"]|--data-binary\s+['"]([^'"]+)['"]`)
	if match := bodyRegex.FindStringSubmatch(command); match != nil {
		bodyStr := ""
		for i := 1; i < len(match); i++ {
			if match[i] != "" {
				bodyStr = match[i]
				break
			}
		}

		// Try to parse as JSON
		var jsonBody interface{}
		if err := json.Unmarshal([]byte(bodyStr), &jsonBody); err == nil {
			result.Body = jsonBody
		} else {
			// Try to parse as form data
			if strings.Contains(bodyStr, "=") {
				formData := make(map[string]string)
				pairs := strings.Split(bodyStr, "&")
				for _, pair := range pairs {
					if kv := strings.SplitN(pair, "=", 2); len(kv) == 2 {
						key, _ := url.QueryUnescape(kv[0])
						value, _ := url.QueryUnescape(kv[1])
						formData[key] = value
					}
				}
				if len(formData) > 0 {
					result.Body = formData
				} else {
					result.Body = bodyStr
				}
			} else {
				result.Body = bodyStr
			}
		}
	}

	return result, nil
}

// ParseAPIResponse parses an API response string
func ParseAPIResponse(response string) (*ParsedResponse, error) {
	result := &ParsedResponse{
		Headers: make(map[string]string),
		IsJSON:  false,
	}

	// Try to parse as HTTP response with headers
	httpResponseRegex := regexp.MustCompile(`HTTP/[\d.]+\s+(\d+)`)
	if match := httpResponseRegex.FindStringSubmatch(response); match != nil {
		statusCode := 0
		if _, err := fmt.Sscanf(match[1], "%d", &statusCode); err == nil {
			result.StatusCode = statusCode
		}
	}

	// Extract headers if present
	headerRegex := regexp.MustCompile(`([^\r\n]+:\s*[^\r\n]+(?:\r?\n)?)`)
	headerMatches := headerRegex.FindAllString(response, -1)
	for _, line := range headerMatches {
		if colonIndex := strings.Index(line, ":"); colonIndex > 0 {
			key := strings.TrimSpace(line[:colonIndex])
			value := strings.TrimSpace(line[colonIndex+1:])
			result.Headers[key] = value
		}
	}

	// Extract JSON body
	jsonRegex := regexp.MustCompile(`(\{[\s\S]*\}|\[[\s\S]*\])`)
	if match := jsonRegex.FindStringSubmatch(response); match != nil {
		var jsonBody interface{}
		if err := json.Unmarshal([]byte(match[1]), &jsonBody); err == nil {
			result.Body = jsonBody
			result.IsJSON = true
			return result, nil
		}
	}

	// If no JSON found, try to extract body after headers
	bodyRegex := regexp.MustCompile(`\r?\n\r?\n([\s\S]*)$`)
	if match := bodyRegex.FindStringSubmatch(response); match != nil {
		bodyStr := strings.TrimSpace(match[1])
		var jsonBody interface{}
		if err := json.Unmarshal([]byte(bodyStr), &jsonBody); err == nil {
			result.Body = jsonBody
			result.IsJSON = true
		} else {
			result.Body = bodyStr
		}
	} else {
		result.Body = strings.TrimSpace(response)
	}

	return result, nil
}

// DATA_SEMANTIC_TYPES contains all valid semantic types
var DATA_SEMANTIC_TYPES = []string{
	"id",
	"firstName", "lastName", "fullName", "namePrefix", "nameSuffix",
	"email",
	"phone",
	"jobTitle", "jobLevel", "department", "seniorityLevel", "employmentStatus", "yearsExperience",
	"linkedinProfileUrl",
	"twitterUrl", "twitterHandle",
	"githubUsername",
	"companyName", "companyDomain", "companyWebsite", "companyLinkedinUrl", "companyDescription", "companyTagline",
	"stockTicker", "crunchbaseUrl",
	"employeeCount", "employeeRange",
	"city", "state", "country", "countryCode", "postalCode",
	"date",
	"currency", "number",
	"text",
	"url",
	"boolean",
}

// VALID_ACTION_CATEGORIES contains the only allowed categories for actions
var VALID_ACTION_CATEGORIES = []string{"crm", "enrichment", "integration", "monitors"}

// VALID_TRANSFORM_FUNCTIONS contains all valid transform function names
// These must match the functions implemented in services/workflow/utils/transform_utils.go
var VALID_TRANSFORM_FUNCTIONS = []string{
	"REPLACE", "REPLACE_ALL", "UPPER", "LOWER", "TRIM", "SUBSTR", "CONCATLEFT", "CONCATRIGHT",
	"IF", "ENCODE", "REMOVEAFTER", "REMOVEBEFORE", "INSERT",
}

// validateTransformFunctions validates that all transform functions in the given
// raw JSON messages reference valid, supported function names.
// Returns a list of error strings for any invalid functions found.
func validateTransformFunctions(transforms []json.RawMessage, schemaType string, paramIndex int) []string {
	var errs []string

	// Build valid functions map
	validFuncs := make(map[string]bool)
	for _, fn := range VALID_TRANSFORM_FUNCTIONS {
		validFuncs[fn] = true
	}

	for j, rawTransform := range transforms {
		var transformObj map[string]interface{}
		if err := json.Unmarshal(rawTransform, &transformObj); err != nil {
			errs = append(errs, fmt.Sprintf("%s[%d].transform[%d]: invalid JSON format", schemaType, paramIndex, j))
			continue
		}

		fnValue, ok := transformObj["function"]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s[%d].transform[%d]: missing 'function' field", schemaType, paramIndex, j))
			continue
		}

		fnStr, ok := fnValue.(string)
		if !ok {
			errs = append(errs, fmt.Sprintf("%s[%d].transform[%d]: 'function' must be a string", schemaType, paramIndex, j))
			continue
		}

		// Extract function name (everything before '(')
		funcName := fnStr
		if idx := strings.Index(fnStr, "("); idx > 0 {
			funcName = fnStr[:idx]
		}

		if !validFuncs[funcName] {
			errs = append(errs, fmt.Sprintf("%s[%d].transform[%d]: unknown function %q. Valid functions: %s",
				schemaType, paramIndex, j, funcName, strings.Join(VALID_TRANSFORM_FUNCTIONS, ", ")))
		}
	}

	return errs
}

// BuildGeneratePrompt builds the prompt for generating ActionRegistry
func BuildGeneratePrompt(parsedCurl *ParsedCurl, parsedResponse *ParsedResponse, packageID string, overrides map[string]interface{}, packageInfo *models.ActionPackage, exampleAction *models.ActionRegistry) string {
	semanticTypesStr := strings.Join(DATA_SEMANTIC_TYPES, ", ")

	curlJSON, _ := json.MarshalIndent(parsedCurl, "", "  ")
	responseJSON, _ := json.MarshalIndent(parsedResponse, "", "  ")

	overrideSection := ""
	if len(overrides) > 0 {
		overridesJSON, _ := json.MarshalIndent(overrides, "", "  ")
		overrideSection = fmt.Sprintf("\n\n## Overrides (use these values exactly):\n%s", string(overridesJSON))
	}

	// Build package context section
	packageSection := ""
	if packageInfo != nil {
		desc := ""
		if packageInfo.Description != nil {
			desc = *packageInfo.Description
		}

		// Parse auth config to get type
		var authType string
		var authConfig map[string]interface{}

		if len(packageInfo.AuthConfig) > 0 {
			if err := json.Unmarshal(packageInfo.AuthConfig, &authConfig); err == nil {
				if t, ok := authConfig["type"].(string); ok {
					authType = t
				}
			}
		}

		packageSection = fmt.Sprintf(`

## Context from Package (Do NOT copy verbatim, use as reference):
- Package Key: %s
- Display Name: %s
- Description: %s
- Auth Type: %s
- Package ID: %s`,
			packageInfo.PackageKey, packageInfo.DisplayName, desc, authType, packageInfo.ID)
	}

	// Build example action section
	exampleSection := ""
	if exampleAction != nil {
		// Create a deep copy so that nested slice/JSON fields are not aliased.
		var cleanExample models.ActionRegistry
		if b, err := json.Marshal(exampleAction); err == nil {
			if err := json.Unmarshal(b, &cleanExample); err == nil {
				// Nullify fields we don't want copied
				cleanExample.ID = ""
				cleanExample.ActionKey = ""
				cleanExample.ActionName = ""
				cleanExample.DisplayName = ""
				cleanExample.Description = nil

				exampleJSON, err := json.MarshalIndent(cleanExample, "", "  ")
				if err == nil {
					exampleSection = fmt.Sprintf(`

## Example Action from Same Package:
Below is an existing action from the same package. Use it as a reference for naming conventions, structure, and style (e.g. how inputs/outputs are defined). Do NOT copy it — generate a new action for the provided curl/response.
%s`, string(exampleJSON))
				}
			}
		}
	}

	return fmt.Sprintf(`You are an expert API integration specialist. Your task is to analyze a curl command and its API response, then generate a complete ActionRegistry record that matches the Prisma schema.

## ActionRegistry Schema Requirements:

### Required Fields:
- actionKey: string (kebab-case, max 100 chars, e.g., "hunter-find-email")
- actionName: string (same as actionKey, max 255 chars)
- displayName: string (human-readable, max 255 chars, e.g., "Find Email")
- description: string (optional, describes what the action does)
- type: "api" | "custom_function" | "webhook" (default: "api")
- packageId: string (UUID, provided: %s)
- version: number (default: 1)
- categories: string[] - MUST only contain values from: ["crm", "enrichment", "integration"]. No other values are allowed.
- dataSemanticType: DataSemanticType[] (array of semantic types from enum)
- inputParameterSchema: array of parameter objects
- outputParameterSchema: array of output objects
- actionConfig: object (API configuration)
- pricingConfig: object (pricing information)
- actionLabels: object (UI labels and metadata)
- outputsMultipleResults: boolean (true if the API returns an array of results, false if it returns a single object. Default: false)
- isAsync: boolean (true if the action uses polling/async pattern where initial request returns an ID and you poll for results. Default: false)
- pollingConfig: object (REQUIRED only when isAsync is true. Configuration for polling the API for results)
- isPublic: boolean (whether the action is publicly visible. Default: true)
- isActive: boolean (whether the action is active and can be used. Default: true)

### Polling Config Format (only when isAsync is true):
If the API returns an ID on the initial request and you must poll a separate endpoint for the result, set isAsync to true and include pollingConfig:
{
  "enabled": true,
  "pollingUrl": "https://api.example.com/v1/results",
  "pollingMethod": "GET",
  "pollingQueryParam": "id",
  "idPath": "$.id",
  "dataPath": "$.data",
  "pollingInterval": 2000,
  "maxPollingAttempts": 50,
  "successCondition": {
    "statusPath": "$.status",
    "successValue": "success"
  },
  "failureCondition": {
    "statusPath": "$.status",
    "failureValues": ["failed", "error"]
  }
}

### Input Parameter Schema Format:
	Each parameter object MUST have:
{
  "name": "field_name",
  "type": "string" | "text" | "number" | "boolean" | "array" | "object" | "select" | "dynamic_select" | "filter",
  "optional": boolean,
  "description": "Human-readable description",
  "displayName": "Display Name",
  "dataSemanticType": "DataSemanticType enum value" (REQUIRED - see DataSemanticType Enum Values section below),
  "defaultValue": any (optional),
  "input_type": "column" | "direct" (optional, defaults to "column")
}

"input_type" describes how the parameter value is sourced at runtime:
- "column": the value is a reference to a table column (e.g. the parameter maps to an upstream column). Default.
- "direct": the value is supplied directly as a literal or template variable.
Omit "input_type" when unsure — it defaults to "column".


For "dynamic_select" type, a "selectConfig" object is REQUIRED:
{
  "name": "campaignId",
  "type": "dynamic_select",
  "optional": false,
  "description": "The ID of the campaign",
  "displayName": "Campaign ID",
  "dataSemanticType": "id",
  "selectConfig": {
    "actionId": "<UUID of the action that provides the choices>",
    "labelPath": "<field name or JSONPath for display label>",
    "valuePath": "<field name or JSONPath for the value>",
    "valueType": "number" | "boolean" | "string"  // REQUIRED: declare the type of the resolved value.
                                                   // Use "number" when valuePath points to an integer/ID field.
                                                   // Use "boolean" when the value is true/false.
                                                   // Use "string" when the value is a text identifier.
  }
}

For "select" type, a "choices" array is REQUIRED with {label, value} objects:
{
  "name": "dealstage",
  "type": "select",
  "optional": true,
  "description": "Deal stage",
  "displayName": "Deal Stage",
  "dataSemanticType": "text",
  "defaultValue": "appointmentscheduled",
  "choices": [
    {"label": "Appointment Scheduled", "value": "appointmentscheduled", "type": "string"},
    {"label": "Qualified To Buy",       "value": "qualifiedtobuy",       "type": "string"},
    {"label": "Closed Won",             "value": "closedwon",             "type": "string"}
  ]
}

For choices with numeric values (e.g. IDs, visibility levels), use "type": "number":
  {"label": "All users", "value": 7, "type": "number"}
For choices with boolean values, use "type": "boolean":
  {"label": "Yes", "value": true, "type": "boolean"}

For "filter" type, "field" and "operator" arrays are REQUIRED with {label, value} objects:
{
  "name": "criteria",
  "type": "filter",
  "optional": true,
  "description": "Filter criteria",
  "displayName": "Search Criteria",
  "dataSemanticType": "text",
  "field": [
    {"label": "Record ID", "value": "id"},
    {"label": "First Name", "value": "First_Name"}
  ],
  "operator": [
    {"label": "Equals", "value": "equals"},
    {"label": "Greater Than", "value": "greater_than"}
  ]
}

Conditional dependency constraint:
A parameter may define a "depends" array listing strings of prerequisite param names:
{
  "name": "value_amount",
  "depends": ["value_currency"],
  ...
}

IMPORTANT: The "type" field must be EXACTLY one of: "string", "text", "number", "boolean", "array", "object", "select", "dynamic_select", or "filter".
Use "string" or "text" for text, email, url, and date fields. Use "number" for numeric values. Use "boolean" for true/false.
Use "dynamic_select" when the parameter choices come from another action's output (requires selectConfig).
Use "select" for static selection from predefined options (requires choices array with label/value objects).
Use "filter" for complex logical condition building (requires field and operator arrays with label/value objects).
The dataSemanticType provides the semantic meaning (see full list below), while type specifies the data type.

### Output Parameter Schema Format:
Each output object MUST have:
{
  "name": "output_field_name",
  "type": "string" | "text" | "number" | "boolean" | "array" | "object",
  "outputPath": "JSONPath expression",
  "displayName": "Display Name",
  "optional": boolean,
  "dataSemanticType": "DataSemanticType enum value" (REQUIRED - see DataSemanticType Enum Values section below)
}

### JSONPath Rules:
- For single objects: use "$.field.path" (e.g., "$.data.email")
- For arrays that return multiple items: use "$.array[*].field" (e.g., "$.results[*].id")
- NEVER use "$.array[0].field" - always use "$.array[*].field" for array outputs

### Action Config Format:
The actionConfig object MUST contain the API request configuration, retry settings, and rate limit settings:
{
  "url": "https://api.example.com/v1/endpoint",
  "method": "GET" | "POST" | "PUT" | "PATCH" | "DELETE",
  "headers": {
    "Content-Type": "application/json",
    "Authorization": "Bearer {{api_key}}"
  },
  "body": {
    "field1": "{{variable_name}}",
    "field2": "static_value"
  },
  "query": {
    "param1": "{{variable_name}}"
  },
  "retryConfig": {
    "maxRetries": 3,
    "retryDelay": 1000,
    "retryBackoff": "exponential" | "linear" | "fixed",
    "maxRetryDelay": 10000,
    "retryableErrors": ["ECONNRESET", "ETIMEDOUT", "ENOTFOUND"],
    "backoffMultiplier": 2,
    "retryOnNetworkError": true,
    "retryableStatusCodes": [429, 500, 502, 503, 504]
  },
  "rateLimitConfig": {
    "requestsPerSecond": 10,
    "requestsPerMinute": 600,
    "requestsPerHour": 36000,
    "rateLimitWaitTime": 1000
  }
}

IMPORTANT: 
- Use template variables ({{variable_name}}) for dynamic values in body, query, and headers
- The retryConfig is REQUIRED and should be included in every actionConfig
- The rateLimitConfig is REQUIRED and should be included in every actionConfig
- Set retryableStatusCodes based on common API error patterns (429 for rate limits, 5xx for server errors)
- Use exponential backoff for rate-limited APIs, fixed for simple retries
- Set rateLimitConfig values based on the API's actual rate limits, with some buffer for safety

### DataSemanticType Enum Values:
%s

## Curl Command Analysis:
%s

## API Response Analysis:
%s%s

## Instructions:

1. Generate appropriate field names using kebab-case for actionKey
2. Infer dataSemanticType (REQUIRED for all parameters)
3. Generate JSONPath expressions (use [*] for arrays, NOT [0])
4. Convert request body/query to template variables ({{variable_name}})
5. Set categories - MUST only use values from: ["crm", "enrichment", "integration"]. Do not use any other category values.
6. Generate actionConfig with url, method, headers, body/query, retryConfig, and rateLimitConfig
7. Generate actionLabels and pricingConfig
8. Do not consider auth related fields for the inputParameterSchema and outputParameterSchema unless they are explicitly mentioned in the user instruction

Example:
  "actionConfig": {
    "url": "https://api.example.com/v1/find-email",
    "method": "POST",
    "headers": {
      "Content-Type": "application/json",
      "Authorization": "Bearer {{api_key}}"
    },
    "body": {
      "domain": "{{domain}}",
      "first_name": "{{first_name}}",
      "last_name": "{{last_name}}"
    },
    "retryConfig": {
      "maxRetries": 3,
      "retryDelay": 1000,
      "retryBackoff": "exponential",
      "maxRetryDelay": 10000,
      "retryableErrors": ["ECONNRESET", "ETIMEDOUT", "ENOTFOUND"],
      "backoffMultiplier": 2,
      "retryOnNetworkError": true,
      "retryableStatusCodes": [429, 500, 502, 503, 504]
    },
    "rateLimitConfig": {
      "requestsPerSecond": 10,
      "requestsPerMinute": 600,
      "requestsPerHour": 36000,
      "rateLimitWaitTime": 1000
    }
  },
  "pricingConfig": {
    "credits": {
      "basic": 1,
      "success_only": false
    },
    "rate_limit_per_minute": 60,
    "rate_limit_per_day": 10000
  },
  "actionLabels": {
    "type": "Enrich Data",
    "tags": [
      "Email",
      "Contact"
    ],
    "categories": [
      "Person",
      "Company"
    ],
    "isNew": false,
    "isPopular": true,
    "requiresApiKey": true
  }
7. Do not consider auth related fields for the inputParameterSchema and outputParameterSchema unless they are explicitly mentioned in the user instruction.

## Output Format:
Return ONLY a valid JSON object matching the ActionRegistry structure. Do not include markdown or explanatory text.%s%s`, packageID, semanticTypesStr, string(curlJSON), string(responseJSON), overrideSection, packageSection, exampleSection)
}

// BuildEditPrompt builds the prompt for editing ActionRegistry
func BuildEditPrompt(currentJSON map[string]interface{}, instruction string) string {
	semanticTypesStr := strings.Join(DATA_SEMANTIC_TYPES, ", ")
	currentJSONStr, _ := json.MarshalIndent(currentJSON, "", "  ")

	return fmt.Sprintf(`You are an expert API integration specialist. Your task is to edit an existing ActionRegistry JSON object based on natural language instructions.

## Current ActionRegistry JSON:
%s

## User Instruction:
%s

## DataSemanticType Enum Values:
%s

## Instructions:

1. Preserve packageId exactly as it is
2. Make ONLY the changes requested in the user instruction
3. Maintain all required fields
4. Ensure dataSemanticType values are from the enum: %s
5. Categories MUST only contain values from: ["crm", "enrichment", "integration"]. No other values are allowed.
6. Use proper JSONPath syntax (use [*] for arrays, not [0])

## Critical Validation Rules:

### For inputParameterSchema and outputParameterSchema:
- The "type" field must be EXACTLY one of: "string", "text", "number", "boolean", "array", "object", "select", "dynamic_select", or "filter"
- Use "string" or "text" for text, email, url, and date fields
- Use "number" for numeric values
- Use "boolean" for true/false values
- Use "object" for JSON objects
- Use "array" for lists
- Use "dynamic_select" when choices come from another action (requires "selectConfig" with "actionId", "labelPath", "valuePath", and "valueType" set to \"number\", \"boolean\", or \"string\")
- Use "select" for static selection from predefined options (requires "choices" array with {label, value, type} objects where type is \"number\", \"boolean\", or \"string\")
- Use "filter" for logic filtering (requires "field" and "operator" arrays with {label, value} objects)
- The "dataSemanticType" field (REQUIRED) must be from the DataSemanticType enum list (see above)
- The "displayName" field is REQUIRED for all parameters
- The "name" field is REQUIRED for all parameters
- For outputParameterSchema, the "outputPath" field is REQUIRED
- The "input_type" field (optional) must be either "column" or "direct". Use "column" when the parameter sources its value from a table column reference (default); use "direct" when the value is supplied as a literal or template variable. Omit if not applicable.

## Output Format:
Return ONLY a valid JSON object. Do not include markdown or explanatory text.`, string(currentJSONStr), instruction, semanticTypesStr, semanticTypesStr)
}

// ValidateActionRegistry validates the generated ActionRegistry data
func ValidateActionRegistry(data *responses.ActionRegistryData) *ValidationResult {
	result := &ValidationResult{
		IsValid:  true,
		Errors:   []string{},
		Warnings: []string{},
	}

	// Validate required fields
	if data.ActionKey == "" {
		result.Errors = append(result.Errors, "actionKey is required")
	} else {
		if len(data.ActionKey) > 100 {
			result.Errors = append(result.Errors, "actionKey must be 100 characters or less")
		}
		if !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(data.ActionKey) {
			result.Errors = append(result.Errors, "actionKey must be in kebab-case (lowercase letters, numbers, and hyphens only)")
		}
	}

	if data.ActionName == "" {
		result.Errors = append(result.Errors, "actionName is required")
	} else if len(data.ActionName) > 255 {
		result.Errors = append(result.Errors, "actionName must be 255 characters or less")
	}

	if data.DisplayName == "" {
		result.Errors = append(result.Errors, "displayName is required")
	} else if len(data.DisplayName) > 255 {
		result.Errors = append(result.Errors, "displayName must be 255 characters or less")
	}

	if data.PackageID == "" {
		result.Errors = append(result.Errors, "packageId is required")
	} else if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(strings.ToLower(data.PackageID)) {
		result.Errors = append(result.Errors, "packageId must be a valid UUID")
	}

	if data.Type == "" {
		result.Errors = append(result.Errors, "type is required")
	} else if data.Type != "api" && data.Type != "custom_function" && data.Type != "webhook" {
		result.Errors = append(result.Errors, "type must be one of: api, custom_function, webhook")
	}

	if len(data.Categories) == 0 {
		result.Errors = append(result.Errors, "categories must be an array")
	} else {
		validCategories := make(map[string]bool, len(VALID_ACTION_CATEGORIES))
		for _, cat := range VALID_ACTION_CATEGORIES {
			validCategories[cat] = true
		}
		for _, cat := range data.Categories {
			if !validCategories[cat] {
				result.Errors = append(result.Errors, fmt.Sprintf("invalid category %q: must be one of %s", cat, strings.Join(VALID_ACTION_CATEGORIES, ", ")))
			}
		}
	}

	if data.DataSemanticType == nil {
		result.Errors = append(result.Errors, "dataSemanticType must be an array")
	}

	// Validate inputParameterSchema
	if data.InputParameterSchema == nil {
		result.Errors = append(result.Errors, "inputParameterSchema must be an array")
	} else {
		for i, param := range data.InputParameterSchema {
			if param.Name == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].name is required", i))
			}
			if param.Type == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].type is required", i))
			}
		}
	}

	// Validate outputParameterSchema
	if data.OutputParameterSchema == nil {
		result.Errors = append(result.Errors, "outputParameterSchema must be an array")
	} else {
		if len(data.OutputParameterSchema) == 0 {
			result.Warnings = append(result.Warnings, "outputParameterSchema is empty - no output fields defined")
		}
		for i, param := range data.OutputParameterSchema {
			if param.Name == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("outputParameterSchema[%d].name is required", i))
			}
			if param.Type == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("outputParameterSchema[%d].type is required", i))
			}
			if param.OutputPath == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("outputParameterSchema[%d].outputPath is required", i))
			} else if !strings.HasPrefix(param.OutputPath, "$.") {
				result.Warnings = append(result.Warnings, fmt.Sprintf("outputParameterSchema[%d].outputPath should start with '$.' (current: %s)", i, param.OutputPath))
			}
		}
	}

	if data.Version < 1 {
		result.Errors = append(result.Errors, "version must be >= 1")
	}

	if len(data.IconURL) > 500 {
		result.Errors = append(result.Errors, "iconUrl must be 500 characters or less")
	}

	result.IsValid = len(result.Errors) == 0
	return result
}

// ValidateActionRegistryForSave performs comprehensive validation for saving to database
// This includes all validations from ValidateActionRegistry plus additional schema field validations
func ValidateActionRegistryForSave(data *responses.ActionRegistryData) *ValidationResult {
	// Start with base validation
	result := ValidateActionRegistry(data)

	// Valid semantic types - build map from DATA_SEMANTIC_TYPES
	validSemanticTypes := make(map[string]bool)
	for _, st := range DATA_SEMANTIC_TYPES {
		validSemanticTypes[st] = true
	}

	// Enhanced validation for inputParameterSchema
	if data.InputParameterSchema != nil {
		for i, param := range data.InputParameterSchema {
			// Validate displayName
			if param.DisplayName == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].displayName is required", i))
			}

			// Validate type is one of allowed values
			validTypes := map[string]bool{
				"string": true, "text": true, "number": true, "boolean": true, "array": true, "object": true, "select": true, "multi_select": true, "dynamic_select": true, "filter": true,
			}
			if param.Type != "" && !validTypes[param.Type] {
				result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].type must be one of: string, text, number, boolean, array, object, select, multi_select, dynamic_select, filter", i))
			}

			// Validate input_type if provided
			if param.InputType != "" && param.InputType != "column" && param.InputType != "direct" {
				result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].input_type must be one of: column, direct (got: %s)", i, param.InputType))
			}

			// Validate dataSemanticType if provided
			if param.DataSemanticType != "" && !validSemanticTypes[param.DataSemanticType] {
				result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].dataSemanticType must be a valid semantic type (got: %s). See DATA_SEMANTIC_TYPES for valid values", i, param.DataSemanticType))
			}

			// Validate transform functions if provided
			if len(param.Transform) > 0 {
				result.Errors = append(result.Errors, validateTransformFunctions([]json.RawMessage(param.Transform), "inputParameterSchema", i)...)
			}

			// Validate selectConfig for dynamic_select type
			if param.Type == "dynamic_select" {
				if param.SelectConfig == nil {
					result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].selectConfig is required when type is 'dynamic_select'", i))
				} else {
					if param.SelectConfig.ActionID == "" {
						result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].selectConfig.actionId is required", i))
					}
					if param.SelectConfig.LabelPath == "" {
						result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].selectConfig.labelPath is required", i))
					}
					if param.SelectConfig.ValuePath == "" {
						result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].selectConfig.valuePath is required", i))
					}
				}
			}

			// Validate choices for select and multi_select types
			if param.Type == "select" || param.Type == "multi_select" {
				if len(param.Choices) == 0 {
					result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].choices is required when type is '%s'", i, param.Type))
				} else {
					for j, rawChoice := range param.Choices {
						var choice map[string]interface{}
						if err := json.Unmarshal(rawChoice, &choice); err != nil {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].choices[%d]: invalid JSON format", i, j))
							continue
						}
						if _, ok := choice["label"]; !ok {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].choices[%d]: missing 'label' field", i, j))
						}
						if _, ok := choice["value"]; !ok {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].choices[%d]: missing 'value' field", i, j))
						}
					}
				}
			}

			// Validate field and operator for filter type
			if param.Type == "filter" {
				if len(param.Field) == 0 {
					result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].field is required when type is 'filter'", i))
				} else {
					for j, rawField := range param.Field {
						var field map[string]interface{}
						if err := json.Unmarshal(rawField, &field); err != nil {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].field[%d]: invalid JSON format", i, j))
							continue
						}
						if _, ok := field["label"]; !ok {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].field[%d]: missing 'label' property", i, j))
						}
						if _, ok := field["value"]; !ok {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].field[%d]: missing 'value' property", i, j))
						}
					}
				}

				if len(param.Operator) == 0 {
					result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].operator is required when type is 'filter'", i))
				} else {
					for j, rawOp := range param.Operator {
						var operator map[string]interface{}
						if err := json.Unmarshal(rawOp, &operator); err != nil {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].operator[%d]: invalid JSON format", i, j))
							continue
						}
						if _, ok := operator["label"]; !ok {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].operator[%d]: missing 'label' property", i, j))
						}
						if _, ok := operator["value"]; !ok {
							result.Errors = append(result.Errors, fmt.Sprintf("inputParameterSchema[%d].operator[%d]: missing 'value' property", i, j))
						}
					}
				}
			}
		}
	}

	// Validate that at most one output parameter has valueMustExist: true
	if data.OutputParameterSchema != nil {
		valueMustExistCount := 0
		for _, param := range data.OutputParameterSchema {
			if param.ValueMustExist {
				valueMustExistCount++
			}
		}
		if valueMustExistCount > 1 {
			result.Errors = append(result.Errors, fmt.Sprintf("at most one output parameter can have valueMustExist set to true (found %d)", valueMustExistCount))
		}
	}

	// Enhanced validation for outputParameterSchema
	if data.OutputParameterSchema != nil {
		for i, param := range data.OutputParameterSchema {
			// Validate displayName
			if param.DisplayName == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("outputParameterSchema[%d].displayName is required", i))
			}

			// Validate type is one of allowed values
			validTypes := map[string]bool{
				"string": true, "text": true, "number": true, "boolean": true, "array": true, "object": true,
			}
			if param.Type != "" && !validTypes[param.Type] {
				result.Errors = append(result.Errors, fmt.Sprintf("outputParameterSchema[%d].type must be one of: string, text, number, boolean, array, object", i))
			}

			// Validate dataSemanticType if provided
			if param.DataSemanticType != "" && !validSemanticTypes[param.DataSemanticType] {
				result.Errors = append(result.Errors, fmt.Sprintf("outputParameterSchema[%d].dataSemanticType must be a valid semantic type (got: %s). See DATA_SEMANTIC_TYPES for valid values", i, param.DataSemanticType))
			}

			// Validate transform functions if provided
			if len(param.Transform) > 0 {
				result.Errors = append(result.Errors, validateTransformFunctions([]json.RawMessage(param.Transform), "outputParameterSchema", i)...)
			}
		}
	}

	// Validate pricingConfig.credits.basic:
	// - allow free actions: 0
	// - otherwise enforce minimum: >= 0.001
	// Accepts numeric or numeric string values.
	if len(data.PricingConfig) > 0 {
		var pricingConfig map[string]interface{}

		// Try standard object first, then double-encoded JSON string fallback
		if err := json.Unmarshal(data.PricingConfig, &pricingConfig); err != nil {
			var tempStr string
			if err2 := json.Unmarshal(data.PricingConfig, &tempStr); err2 == nil {
				_ = json.Unmarshal([]byte(tempStr), &pricingConfig)
			}
		}

		if pricingConfig != nil {
			if creditsMap, ok := pricingConfig["credits"].(map[string]interface{}); ok {
				if basicValue, hasBasic := creditsMap["basic"]; hasBasic {
					basicCredits, parsed := parseCreditValueAsFloat(basicValue)
					if !parsed {
						result.Errors = append(result.Errors, "pricingConfig.credits.basic must be a valid number")
					} else if basicCredits != 0 && basicCredits < 0.001 {
						result.Errors = append(result.Errors, "pricingConfig.credits.basic must be 0 or greater than or equal to 0.001")
					}
				}
			}
		}
	}

	result.IsValid = len(result.Errors) == 0
	return result
}

func parseCreditValueAsFloat(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		parsed, err := v.Float64()
		if err != nil {
			return 0, false
		}
		return parsed, true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

// ConvertToActionRegistryModel converts ActionRegistryData to models.ActionRegistry
func ConvertToActionRegistryModel(data *responses.ActionRegistryData) (*models.ActionRegistry, error) {
	// Marshal schemas to JSON
	inputSchemaJSON, err := json.Marshal(data.InputParameterSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal inputParameterSchema: %w", err)
	}

	outputSchemaJSON, err := json.Marshal(data.OutputParameterSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal outputParameterSchema: %w", err)
	}

	var pricingConfigJSON models.JSONBRaw
	if data.PricingConfig != nil {
		pricingConfigJSON = models.JSONBRaw(data.PricingConfig)
	}

	var actionLabelsJSON models.JSONBRaw
	if data.ActionLabels != nil {
		actionLabelsJSON = models.JSONBRaw(data.ActionLabels)
	}

	var actionConfigJSON models.JSONBRaw
	if data.ActionConfig != nil {
		actionConfigJSON = models.JSONBRaw(data.ActionConfig)
	}

	var pollingConfigJSON models.JSONBRaw
	if data.PollingConfig != nil {
		pollingConfigJSON = models.JSONBRaw(data.PollingConfig)
	}

	// Convert to pointer types where needed
	var description *string
	if data.Description != "" {
		description = &data.Description
	}

	var ragDescription *string
	if data.RagDescription != "" {
		ragDescription = &data.RagDescription
	}

	var iconURL *string
	if data.IconURL != "" {
		iconURL = &data.IconURL
	}

	var documentationURL *string
	if data.DocumentationURL != "" {
		documentationURL = &data.DocumentationURL
	}

	var organizationID *string
	if data.OrganizationID != "" {
		organizationID = &data.OrganizationID
	}

	packageID := data.PackageID
	actionType := data.Type
	isPublic := true
	if data.IsPublic != nil {
		isPublic = *data.IsPublic
	}

	isActive := true
	if data.IsActive != nil {
		isActive = *data.IsActive
	}

	maxLatencyMs := data.MaxLatencyMs
	if maxLatencyMs <= 0 {
		maxLatencyMs = 2000 // Default to 2000ms
	}

	action := &models.ActionRegistry{
		ActionKey:              data.ActionKey,
		ActionName:             data.ActionName,
		DisplayName:            data.DisplayName,
		Description:            description,
		RagDescription:         ragDescription,
		PackageID:              &packageID,
		Type:                   &actionType,
		Version:                data.Version,
		IconURL:                iconURL,
		DocumentationURL:       documentationURL,
		OrganizationID:         organizationID,
		Categories:             models.StringArray(data.Categories),
		DataSemanticType:       models.StringArray(data.DataSemanticType),
		InputParameterSchema:   models.JSONBRaw(inputSchemaJSON),
		OutputParameterSchema:  models.JSONBRaw(outputSchemaJSON),
		PricingConfig:          pricingConfigJSON,
		ActionLabels:           actionLabelsJSON,
		ActionConfig:           actionConfigJSON,
		OutputsMultipleResults: data.OutputsMultipleResults,
		IsAsync:                data.IsAsync,
		PollingConfig:          pollingConfigJSON,
		IsPublic:               isPublic,
		IsActive:               isActive,
		MaxLatencyMs:           maxLatencyMs,
		UsageCount:             data.UsageCount,
	}

	if data.ID != "" {
		action.ID = data.ID
	}

	if data.CreatedAt != "" {
		if t, err := time.Parse(time.RFC3339, data.CreatedAt); err == nil {
			action.CreatedAt = t
		}
	}

	if data.UpdatedAt != "" {
		if t, err := time.Parse(time.RFC3339, data.UpdatedAt); err == nil {
			action.UpdatedAt = t
		}
	}

	return action, nil
}

// Helper comparison functions for shouldRegenerateRagDescription

// stringPtrEqual compares two string pointers for equality
func stringPtrEqual(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

// stringArrayEqual compares two StringArray slices for equality
func stringArrayEqual(a, b models.StringArray) bool {
	return slices.Equal([]string(a), []string(b))
}

// jsonEqual compares two JSONBRaw (json.RawMessage) for semantic equality.
// It unmarshals both values and does a deep comparison so that differences
// in key ordering or whitespace do not trigger false negatives.
func jsonEqual(a, b models.JSONBRaw) bool {
	// Treat two nil/empty values as equal
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) == 0 || len(b) == 0 {
		return false
	}

	var va, vb interface{}
	if err := json.Unmarshal(a, &va); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &vb); err != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}
