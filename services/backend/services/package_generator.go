package services

import (
	"encoding/json"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// BuildGeneratePackagePrompt builds the prompt for generating an ActionPackage.
// backendURL is written into the oauth2 example redirect; the model is not the
// runtime source of that URI (see integration_service redirect construction).
func BuildGeneratePackagePrompt(req *requests.GeneratePackageRequest, backendURL string) string {
	apiDocSection := ""
	if req.APIDocumentation != "" {
		apiDocSection = fmt.Sprintf("\n\nAPI Documentation:\n%s", req.APIDocumentation)
	}

	curlSection := ""
	if req.CurlCommand != "" {
		curlSection = fmt.Sprintf("\n\nSample cURL Command:\n%s", req.CurlCommand)
	}

	categoriesSection := ""
	if len(req.Categories) > 0 {
		categoriesJSON, _ := json.Marshal(req.Categories)
		categoriesSection = fmt.Sprintf("\n\nSuggested Categories: %s", string(categoriesJSON))
	}

	authTypeSection := ""
	switch req.AuthType {
	case "api_key":
		authTypeSection = `
### AuthConfig Type: api_key
{
  "type": "api_key",
  "fields": [
    {
      "name": "X-API-KEY",  // or "Authorization" or other header/query param name
      "type": "string",
      "label": "API Key",  // Display label for UI
      "placement": "header" | "query",  // Where to place the key
      "description": "Get your API key from [service] Dashboard",
      "required": true,
      "placeholder": "Enter your [service] API key"
    }
  ]
}
- Use "header" placement if API key goes in HTTP headers
- Use "query" placement if API key goes in URL query parameters (e.g., ?token=xxx)
- Field name should match exact header/parameter name expected by the API (case-sensitive)`

	case "bearer_token":
		authTypeSection = `
### AuthConfig Type: bearer_token
{
  "type": "bearer_token",
  "fields": [
    {
      "name": "Authorization",
      "type": "string",
      "label": "API Key",  // Display label (e.g., "API Key", "Bearer Token")
      "placement": "header",  // Always "header" for bearer tokens
      "description": "Get your API key from [service] dashboard",
      "required": true,
      "placeholder": "Enter your [service] API key"
    }
  ]
}
- Bearer token is sent in Authorization header as "Bearer {token}"
- Field name should be "Authorization"`

	case "oauth2":
		authTypeSection = fmt.Sprintf(`
### AuthConfig Type: oauth2
For authorization_code grant type:
{
  "type": "oauth2",
  "grantType": "authorization_code",
  "fields": [],
  "client": {
    "idEnv": "SERVICE_CLIENT_ID",
    "secretEnv": "SERVICE_CLIENT_SECRET"
  },
  "endpoints": {
    "auth": "https://api.example.com/oauth/authorize",
    "token": "https://api.example.com/oauth/token",
    "revoke": "https://api.example.com/oauth/revoke"  // optional
  },
  "params": {
    "redirectUriKey": "redirect_uri",
    "defaultRedirectUri": "%s/api/v1/integrations/callback/<packageKey>",
    "scopes": ["read", "write"],
    "extraAuthParams": {},
    "extraTokenParams": {
      "grant_type": "authorization_code"
    }
  },
  "tokenStrategy": {
    "refresh": true,
    "expiresInField": "expires_in",
    "accessTokenField": "access_token",
    "refreshTokenField": "refresh_token"
  }
}

For client_credentials grant type:
{
  "type": "oauth2",
  "grantType": "client_credentials",
  "fields": [
    {
      "name": "client_id",
      "label": "API User ID",
      "description": "API User ID",
      "placeholder": "Paste your API User ID",
      "type": "string",
      "placement": "body"
    },
    {
      "name": "client_secret",
      "label": "API Secret",
      "description": "API Secret",
      "placeholder": "Paste your API secret",
      "type": "string",
      "placement": "body"
    }
  ],
  "client": {},
  "params": {
    "extraTokenParams": {
      "grant_type": "client_credentials"
    }
  },
  "endpoints": {
    "token": "https://api.example.com/v1/oauth/access_token"
  },
  "tokenStrategy": {
    "refresh": false,
    "accessTokenField": "access_token"
  }
}`, backendURL)
	}

	return fmt.Sprintf(`You are an expert API integration specialist. Your task is to generate a complete ActionPackage JSON object based on the provided information.

## ActionPackage Schema Requirements:

### Required Fields:
- packageKey (string, required): Unique identifier in kebab-case, max 100 chars. Format: typically "{ServiceName}Package" (e.g., "HunterPackage", "ApolloPackage")
- displayName (string, required): Human-readable name displayed to users (e.g., "Hunter.io", "Apollo")
- description (string, required): Brief description of what the package does or what service it integrates with
- iconUrl (string, required): URL to the icon/image representing the package. Use the format: https://logos-api.apistemic.com/domain:{domain} where {domain} is the service's domain (e.g., https://logos-api.apistemic.com/domain:hubspot.io)
- categories (array of strings, required): Array of category tags. Common values: "enrichment", "crm", "automation", "scraping", "utility", "integration"
- authConfig (object, required): Configuration for authentication (see AuthConfig section below)
- testConfig (object, required): Configuration for testing authentication/connection. Can be empty object {} if no test is configured

### Optional Fields:
- isTexauProvided (boolean, optional): Default false
- isActive (boolean, optional): Default true
- isSystemPackage (boolean, optional): Default true

### TestConfig Schema:
{
  "method": "GET" | "POST" | "PUT" | "DELETE",  // optional, default "GET"
  "endpoint": "https://api.example.com/v1/test",  // or use "url" field
  "url": "https://api.example.com/v1/test",  // alternative to "endpoint"
  "headers": {
    "X-API-KEY": "{api_key}",  // Use {api_key}, {Authorization}, {token}, or any field name from authConfig
    "Content-Type": "application/json"
  },
  "body": {}  // optional, for POST/PUT requests
}

Placeholder Variables in testConfig:
- {api_key} - Replaced with API key value from authConfig
- {Authorization} - Replaced with Authorization field value
- {token} - Replaced with token value
- Any field name from authConfig.fields can be referenced using {field_name}

%s

## Input Information:
Provider Name: %s
Authentication Type: %s%s%s%s

## Important Notes:
1. Field names in authConfig.fields must match exact header/parameter names expected by the API (case-sensitive)
2. For iconUrl, always use the format: https://logos-api.apistemic.com/domain:{service_domain} (e.g., https://logos-api.apistemic.com/domain:apollo.io)
3. Categories should be relevant to the service type (enrichment, crm, automation, etc.)
4. testConfig can be an empty object {} if no test endpoint is available
5. Ensure all required fields are present and properly formatted

Generate a complete ActionPackage JSON object that strictly follows the schema above. Return ONLY valid JSON, no markdown formatting, no code blocks, no explanations.`,
		authTypeSection,
		req.ProviderName,
		req.AuthType,
		apiDocSection,
		curlSection,
		categoriesSection)
}

// BuildEditPackagePrompt builds the prompt for editing an ActionPackage with AI
func BuildEditPackagePrompt(currentPkg *models.ActionPackage, instruction string) string {
	// Convert current package to JSON for context
	pkgJSON, _ := json.MarshalIndent(currentPkg, "", "  ")

	return fmt.Sprintf(`You are an expert API integration specialist. Your task is to edit an existing ActionPackage based on the provided instruction.

## Current ActionPackage:
%s

## Instruction:
%s

## ActionPackage Schema Reference:

### Required Fields:
- packageKey (string, required): Unique identifier in kebab-case, max 100 chars. Format: typically "{ServiceName}Package"
- displayName (string, required): Human-readable name displayed to users
- description (string, required): Brief description of what the package does
- iconUrl (string, required): URL to the icon/image representing the package. Use the format: https://logos-api.apistemic.com/domain:{domain}
- categories (array of strings, required): Array of category tags. Common values: "enrichment", "crm", "automation", "scraping", "utility", "integration"
- authConfig (object, required): Configuration for authentication
- testConfig (object, required): Configuration for testing. Can be empty object {} if no test is configured

### Optional Fields:
- isTexauProvided (boolean, optional): Default false
- isActive (boolean, optional): Default true
- isSystemPackage (boolean, optional): Default true

### AuthConfig Types:
- api_key: { "type": "api_key", "fields": [{ "name": "...", "type": "string", "label": "...", "placement": "header"|"query", "description": "...", "required": true, "placeholder": "..." }] }
- bearer_token: { "type": "bearer_token", "fields": [{ "name": "Authorization", "type": "string", "label": "...", "placement": "header", "description": "...", "required": true, "placeholder": "..." }] }
- oauth2: Supports authorization_code and client_credentials grant types with appropriate structure (client, endpoints, params, tokenStrategy)
- none: { "type": "none" }

### TestConfig:
- method (string, optional): HTTP method, default "GET"
- endpoint or url (string, optional): Test endpoint URL
- headers (object, optional): Headers with placeholders like {api_key}, {Authorization}, {token}, or any field name from authConfig
- body (object, optional): Request body for POST/PUT

### Important Notes:
1. Field names in authConfig.fields must match exact header/parameter names expected by the API (case-sensitive)
2. testConfig can be an empty object {} if no test endpoint is available
3. Maintain schema compliance when applying changes

Apply the instruction to the current package while maintaining schema compliance. Return the complete updated ActionPackage JSON object. Return ONLY valid JSON, no markdown formatting, no code blocks, no explanations.`,
		string(pkgJSON),
		instruction)
}

// ConvertAIPackageToUpdateRequest converts AI-generated package data to UpdatePackageRequest
func ConvertAIPackageToUpdateRequest(aiData map[string]interface{}) (*requests.UpdatePackageRequest, error) {
	updateReq := &requests.UpdatePackageRequest{}

	if displayName, ok := aiData["displayName"].(string); ok && displayName != "" {
		updateReq.DisplayName = &displayName
	}

	if description, ok := aiData["description"].(string); ok {
		updateReq.Description = &description
	}

	if isTexauProvided, ok := aiData["isTexauProvided"].(bool); ok {
		updateReq.IsTexauProvided = &isTexauProvided
	}

	if iconURL, ok := aiData["iconUrl"].(string); ok {
		updateReq.IconURL = &iconURL
	}

	if categories, ok := aiData["categories"].([]interface{}); ok {
		cats := []string{}
		for _, cat := range categories {
			if catStr, ok := cat.(string); ok {
				cats = append(cats, catStr)
			}
		}
		if len(cats) > 0 {
			updateReq.Categories = cats
		}
	}

	if testConfig, ok := aiData["testConfig"].(map[string]interface{}); ok {
		updateReq.TestConfig = testConfig
	}

	if authConfig, ok := aiData["authConfig"].(map[string]interface{}); ok {
		updateReq.AuthConfig = authConfig
	}

	if isActive, ok := aiData["isActive"].(bool); ok {
		updateReq.IsActive = &isActive
	}

	if isSystemPackage, ok := aiData["isSystemPackage"].(bool); ok {
		updateReq.IsSystemPackage = &isSystemPackage
	}

	return updateReq, nil
}
