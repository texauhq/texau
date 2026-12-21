package processor

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ohler55/ojg/jp"
)

// MockDataGenerator generates dynamic mock data based on schemas and AI models
// Uses a three-tier strategy:
// 1. Schema-based for regular actions (generic, maintainable)
// 2. Model-specific for AI (GPT-4 vs Claude behavior)
// 3. Schema-based for waterfalls (reuses action logic)
type MockDataGenerator interface {
	// GenerateFromOutputParams creates mock data based on OutputParameterSchema array from ActionRegistry
	// This is the PRIMARY method for all regular actions (Apollo, Hunter, etc.)
	// The schema is an array of objects with: name, outputPath (JSONPath), type
	GenerateFromOutputParams(outputParams []map[string]interface{}, requestData map[string]interface{}) (map[string]interface{}, error)

	// GenerateAIResponse creates model-specific AI mock responses
	// Used for OpenAI, Anthropic, Google Gemini - requires model-specific behavior
	GenerateAIResponse(model string, provider string, requestData map[string]interface{}) (map[string]interface{}, error)
}

// DefaultMockDataGenerator provides deterministic mock data based on inputs and schemas
type DefaultMockDataGenerator struct{}

// NewMockDataGenerator creates a new mock data generator
func NewMockDataGenerator() MockDataGenerator {
	return &DefaultMockDataGenerator{}
}

// hashInput creates a deterministic hash from input data
// Same inputs will ALWAYS produce the same hash (ensures consistency across runs)
func (g *DefaultMockDataGenerator) hashInput(data map[string]interface{}) string {
	// Convert to JSON for consistent hashing
	jsonBytes, _ := json.Marshal(data)
	hash := md5.Sum(jsonBytes)
	return hex.EncodeToString(hash[:])[:8] // Use first 8 chars
}

// GenerateFromOutputParams creates mock data based on OutputParameterSchema array from ActionRegistry
// The schema format is an array of parameter objects:
// [
//
//	{"name": "email", "outputPath": "$.person.email", "type": "string"},
//	{"name": "company", "outputPath": "$.person.organization.name", "type": "string"}
//
// ]
// This generates a nested JSON structure that matches the JSONPaths
func (g *DefaultMockDataGenerator) GenerateFromOutputParams(outputParams []map[string]interface{}, requestData map[string]interface{}) (map[string]interface{}, error) {
	if len(outputParams) == 0 {
		// Fallback to generic mock if no schema
		hash := g.hashInput(requestData)
		return map[string]interface{}{
			"status":    "success",
			"data":      requestData,
			"result":    fmt.Sprintf("Mock result for hash: %s", hash),
			"timestamp": time.Now().Unix(),
			"mock_data": true,
			"mock_hash": hash,
			"mock_note": "No schema provided - add OutputParameterSchema to ActionRegistry for realistic mocks",
		}, nil
	}

	hash := g.hashInput(requestData)
	mockResponse := make(map[string]interface{})

	// Process each output parameter and create values at the JSONPath location
	for _, param := range outputParams {
		paramName, _ := param["name"].(string)
		outputPath, _ := param["outputPath"].(string)
		paramType, _ := param["type"].(string)
		dataSemanticType, _ := param["dataSemanticType"].(string)

		if paramName == "" || outputPath == "" {
			continue
		}

		// Generate mock value based on semantic type (priority), field name, and type hint
		// Semantic type provides the most accurate indication of what data to generate
		mockValue := g.generateMockValue(paramName, paramType, dataSemanticType, hash)

		// Set the value at the JSONPath location using the SAME library as real API flow
		// This ensures mock responses have identical structure to real API responses
		if err := g.setValueAtJSONPath(mockResponse, outputPath, mockValue); err != nil {
			// Log error but continue - we want to generate as much mock data as possible
			continue
		}
	}

	// Add metadata to identify this as mock data
	mockResponse["mock_data"] = true
	mockResponse["mock_hash"] = hash
	mockResponse["mock_schema_based"] = true

	return mockResponse, nil
}

// setValueAtJSONPath sets a value in a nested map structure based on a JSONPath
// Uses the same ojg/jp library as the real API flow for consistency
// Supports all JSONPath formats: dot notation ($.person.email), bracket notation ($.data['ESP']), etc.
func (g *DefaultMockDataGenerator) setValueAtJSONPath(target map[string]interface{}, jsonPath string, value interface{}) error {
	// Parse the JSONPath using the standard library (same as real API flow)
	path, err := jp.ParseString(jsonPath)
	if err != nil {
		return fmt.Errorf("invalid JSONPath '%s': %w", jsonPath, err)
	}

	// Convert path to string representation to navigate manually
	// Since jp.Set doesn't exist, we need to build the structure ourselves
	// But we use jp library's parsing to ensure consistency
	pathStr := path.String()

	// Remove leading "$." or "$"
	pathStr = strings.TrimPrefix(pathStr, "$.")
	pathStr = strings.TrimPrefix(pathStr, "$")

	if pathStr == "" || pathStr == "." {
		// Root level, can't set
		return fmt.Errorf("cannot set value at root level")
	}

	// Use jp library to parse, then extract the path components
	// The library gives us properly parsed components that handle all edge cases
	parts := extractPathComponents(path)

	if len(parts) == 0 {
		return fmt.Errorf("no path components found")
	}

	// Navigate/create the nested structure
	current := target
	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]

		// Check if this part exists
		if _, exists := current[part]; !exists {
			// Create new map for this level
			current[part] = make(map[string]interface{})
		}

		// Navigate deeper (if it's a map)
		if nextMap, ok := current[part].(map[string]interface{}); ok {
			current = nextMap
		} else {
			// Can't navigate further, path is blocked
			return fmt.Errorf("path blocked at '%s'", part)
		}
	}

	// Set the value at the final key
	finalKey := parts[len(parts)-1]
	current[finalKey] = value
	return nil
}

// extractPathComponents extracts path components from a jp.Expr
// This uses the jp library's internal parsing to handle all JSONPath edge cases
func extractPathComponents(path jp.Expr) []string {
	var parts []string
	pathStr := path.String()

	// Remove leading "$." or "$"
	pathStr = strings.TrimPrefix(pathStr, "$.")
	pathStr = strings.TrimPrefix(pathStr, "$")

	if pathStr == "" {
		return parts
	}

	// Parse path into components
	// The jp library handles bracket notation internally, so we parse its string representation
	currentPart := ""
	inBrackets := false

	for i := 0; i < len(pathStr); i++ {
		char := pathStr[i]

		if char == '[' {
			if currentPart != "" {
				parts = append(parts, currentPart)
				currentPart = ""
			}
			inBrackets = true
			// Skip opening bracket and quotes
			if i+1 < len(pathStr) && (pathStr[i+1] == '\'' || pathStr[i+1] == '"') {
				i++
			}
		} else if char == ']' {
			if currentPart != "" {
				parts = append(parts, currentPart)
				currentPart = ""
			}
			inBrackets = false
		} else if char == '.' && !inBrackets {
			if currentPart != "" {
				parts = append(parts, currentPart)
				currentPart = ""
			}
		} else if char != '\'' && char != '"' {
			currentPart += string(char)
		}
	}

	if currentPart != "" {
		parts = append(parts, currentPart)
	}

	return parts
}

// generateMockValue generates realistic mock values based on semantic type (priority), field name, and type hint
// Priority: dataSemanticType > field name pattern > type hint
// This ensures the most accurate mock data generation
func (g *DefaultMockDataGenerator) generateMockValue(key string, typeHint string, semanticType string, hash string) interface{} {
	// First, try semantic type (most reliable indicator)
	if semanticType != "" && semanticType != "text" {
		if value := g.generateFromSemanticType(semanticType, key, hash); value != nil {
			return value
		}
	}

	// Fallback to field name pattern matching
	return g.generateMockValueByKeyName(key, typeHint, hash)
}

// generateFromSemanticType generates mock data based on dataSemanticType field
// Common semantic types: email, phone, url, date, boolean, number, etc.
func (g *DefaultMockDataGenerator) generateFromSemanticType(semanticType string, key string, hash string) interface{} {
	lowerSemanticType := strings.ToLower(semanticType)

	// Calculate hash int for deterministic selection
	hashInt := 0
	for _, char := range hash[:4] {
		hashInt += int(char)
	}

	// Shared data pools
	firstNames := []string{"John", "Sarah", "Michael", "Emma", "David", "Lisa", "James", "Emily", "Robert", "Jessica"}
	lastNames := []string{"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis", "Rodriguez", "Martinez"}
	companies := []string{"TechCorp", "Innovate Inc", "DataSystems", "CloudWorks", "SoftSolutions", "GlobalTech", "NextGen", "Quantum Labs", "Peak Industries", "Apex Group"}

	switch lowerSemanticType {
	case "email":
		firstName := strings.ToLower(firstNames[hashInt%len(firstNames)])
		lastName := strings.ToLower(lastNames[(hashInt+1)%len(lastNames)])
		company := strings.ToLower(strings.ReplaceAll(companies[hashInt%len(companies)], " ", ""))
		return fmt.Sprintf("%s.%s@%s.com", firstName, lastName, company)

	case "phone", "phone_number", "mobile":
		areaCode := 200 + (hashInt % 800)
		prefix := 200 + ((hashInt * 7) % 800)
		line := 1000 + (hashInt % 9000)
		return fmt.Sprintf("+1 (%d) %d-%d", areaCode, prefix, line)

	case "url", "link", "website":
		if strings.Contains(strings.ToLower(key), "linkedin") {
			firstName := strings.ToLower(firstNames[hashInt%len(firstNames)])
			lastName := strings.ToLower(lastNames[(hashInt+1)%len(lastNames)])
			return fmt.Sprintf("https://linkedin.com/in/%s-%s-%s", firstName, lastName, hash[:6])
		}
		company := strings.ToLower(strings.ReplaceAll(companies[hashInt%len(companies)], " ", ""))
		return fmt.Sprintf("https://www.%s.com", company)

	case "date", "datetime", "timestamp":
		baseTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		daysOffset := hashInt % 730 // Last 2 years
		return baseTime.AddDate(0, 0, -daysOffset).Format(time.RFC3339)

	case "boolean", "bool":
		return hashInt%2 == 0

	case "number", "integer", "int":
		return hashInt % 1000

	case "float", "double", "decimal":
		return float64(hashInt%10000) / 100.0

	case "name", "full_name", "person_name":
		return fmt.Sprintf("%s %s", firstNames[hashInt%len(firstNames)], lastNames[(hashInt+1)%len(lastNames)])

	case "first_name", "given_name":
		return firstNames[hashInt%len(firstNames)]

	case "last_name", "surname", "family_name":
		return lastNames[hashInt%len(lastNames)]

	case "company", "organization", "company_name":
		return companies[hashInt%len(companies)]

	case "address", "street_address":
		streetNum := 100 + (hashInt % 9900)
		streets := []string{"Main St", "Oak Ave", "Park Rd", "Washington Blvd", "Maple Dr", "Broadway", "1st Ave", "Market St", "Cedar Ln", "Elm St"}
		return fmt.Sprintf("%d %s", streetNum, streets[hashInt%len(streets)])

	case "city":
		cities := []string{"San Francisco", "New York", "Austin", "Seattle", "Boston", "Chicago", "Denver", "Portland", "Atlanta", "Miami"}
		return cities[hashInt%len(cities)]

	case "state", "province":
		states := []string{"CA", "NY", "TX", "WA", "MA", "IL", "CO", "OR", "GA", "FL"}
		return states[hashInt%len(states)]

	case "country":
		return "United States"

	case "zip", "postal_code", "zipcode":
		return fmt.Sprintf("%d", 10000+(hashInt%90000))

	case "domain":
		company := strings.ToLower(strings.ReplaceAll(companies[hashInt%len(companies)], " ", ""))
		return fmt.Sprintf("%s.com", company)

	case "job_title", "title", "position":
		titles := []string{"Software Engineer", "Product Manager", "Data Analyst", "Marketing Director", "Sales Executive", "Operations Manager", "UX Designer", "Account Executive", "DevOps Engineer", "Business Analyst"}
		return titles[hashInt%len(titles)]

	case "industry", "sector":
		industries := []string{"Technology", "Finance", "Healthcare", "Education", "Manufacturing", "Retail", "Consulting", "Real Estate", "Media", "Transportation"}
		return industries[hashInt%len(industries)]

	case "uuid", "guid", "id":
		return fmt.Sprintf("%s-%s-%s-%s", hash[:8], hash[:4], hash[4:8], hash[:6])

	case "status":
		statuses := []string{"active", "verified", "pending", "completed", "valid", "deliverable", "risky", "unverified"}
		return statuses[hashInt%len(statuses)]

	case "description", "bio", "summary":
		descriptions := []string{
			"Experienced professional with a track record of delivering results",
			"Passionate about innovation and driving growth",
			"Dedicated team player with strong analytical skills",
			"Results-driven leader focused on excellence",
			"Creative problem solver with attention to detail",
		}
		return descriptions[hashInt%len(descriptions)]

	case "language":
		languages := []string{"English", "Spanish", "French", "German", "Chinese", "Japanese", "Portuguese", "Hindi"}
		return languages[hashInt%len(languages)]

	case "timezone":
		timezones := []string{"America/Los_Angeles", "America/New_York", "Europe/London", "Asia/Tokyo", "Australia/Sydney"}
		return timezones[hashInt%len(timezones)]

	case "currency":
		currencies := []string{"USD", "EUR", "GBP", "JPY", "AUD", "CAD", "CHF", "CNY"}
		return currencies[hashInt%len(currencies)]

	case "gender":
		genders := []string{"male", "female", "non-binary", "prefer not to say"}
		return genders[hashInt%len(genders)]

	default:
		// Return nil to indicate no semantic type match, will fallback to field name matching
		return nil
	}
}

// generateMockValueByKeyName generates realistic mock values based on field name patterns
// Detects 15+ common patterns: email, URL, phone, ID, date, etc.
// Uses hash to generate deterministic but realistic-looking data
func (g *DefaultMockDataGenerator) generateMockValueByKeyName(key string, schemaHint string, hash string) interface{} {
	lowerKey := strings.ToLower(key)

	// Generate deterministic names from hash
	firstNames := []string{"John", "Sarah", "Michael", "Emma", "David", "Lisa", "James", "Emily", "Robert", "Jessica"}
	lastNames := []string{"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis", "Rodriguez", "Martinez"}
	companies := []string{"TechCorp", "Innovate Inc", "DataSystems", "CloudWorks", "SoftSolutions", "GlobalTech", "NextGen", "Quantum Labs", "Peak Industries", "Apex Group"}

	// Use hash to deterministically pick from arrays
	hashInt := 0
	for _, char := range hash[:4] {
		hashInt += int(char)
	}

	// Email patterns (email, user_email, contact_email)
	if strings.Contains(lowerKey, "email") {
		firstName := strings.ToLower(firstNames[hashInt%len(firstNames)])
		lastName := strings.ToLower(lastNames[(hashInt+1)%len(lastNames)])
		return fmt.Sprintf("%s.%s@%s.com", firstName, lastName, strings.ToLower(companies[hashInt%len(companies)]))
	}

	// URL patterns (url, link, profile_url, website)
	if strings.Contains(lowerKey, "url") || strings.Contains(lowerKey, "link") {
		if strings.Contains(lowerKey, "linkedin") {
			firstName := strings.ToLower(firstNames[hashInt%len(firstNames)])
			lastName := strings.ToLower(lastNames[(hashInt+1)%len(lastNames)])
			return fmt.Sprintf("https://linkedin.com/in/%s-%s-%s", firstName, lastName, hash[:6])
		}
		if strings.Contains(lowerKey, "website") {
			company := strings.ToLower(companies[hashInt%len(companies)])
			return fmt.Sprintf("https://www.%s.com", strings.ReplaceAll(company, " ", ""))
		}
		return fmt.Sprintf("https://example.com/profile/%s", hash[:8])
	}

	// Name patterns (name, title, full_name)
	if strings.Contains(lowerKey, "first") && strings.Contains(lowerKey, "name") {
		return firstNames[hashInt%len(firstNames)]
	}
	if strings.Contains(lowerKey, "last") && strings.Contains(lowerKey, "name") {
		return lastNames[hashInt%len(lastNames)]
	}
	if (strings.Contains(lowerKey, "full") && strings.Contains(lowerKey, "name")) || lowerKey == "name" {
		return fmt.Sprintf("%s %s", firstNames[hashInt%len(firstNames)], lastNames[(hashInt+1)%len(lastNames)])
	}

	// Job title patterns
	if strings.Contains(lowerKey, "title") || strings.Contains(lowerKey, "position") {
		titles := []string{"Software Engineer", "Product Manager", "Data Analyst", "Marketing Director", "Sales Executive", "Operations Manager", "UX Designer", "Account Executive", "DevOps Engineer", "Business Analyst"}
		return titles[hashInt%len(titles)]
	}

	// ID patterns (id, user_id, record_id)
	if strings.Contains(lowerKey, "id") || strings.Contains(lowerKey, "_id") || strings.HasSuffix(lowerKey, "id") {
		// Generate UUID-like ID
		return fmt.Sprintf("%s-%s-%s-%s", hash[:8], hash[:4], hash[4:8], hash[:6])
	}

	// Phone patterns (phone, phone_number, mobile)
	if strings.Contains(lowerKey, "phone") || strings.Contains(lowerKey, "mobile") {
		// Generate realistic US phone number
		areaCode := 200 + (hashInt % 800)
		prefix := 200 + ((hashInt * 7) % 800)
		line := 1000 + (hashInt % 9000)
		return fmt.Sprintf("+1 (%d) %d-%d", areaCode, prefix, line)
	}

	// Address patterns (address, location, street)
	if strings.Contains(lowerKey, "address") || strings.Contains(lowerKey, "street") {
		streetNum := 100 + (hashInt % 9900)
		streets := []string{"Main St", "Oak Ave", "Park Rd", "Washington Blvd", "Maple Dr", "Broadway", "1st Ave", "Market St", "Cedar Ln", "Elm St"}
		return fmt.Sprintf("%d %s", streetNum, streets[hashInt%len(streets)])
	}
	if strings.Contains(lowerKey, "city") {
		cities := []string{"San Francisco", "New York", "Austin", "Seattle", "Boston", "Chicago", "Denver", "Portland", "Atlanta", "Miami"}
		return cities[hashInt%len(cities)]
	}
	if strings.Contains(lowerKey, "state") {
		states := []string{"CA", "NY", "TX", "WA", "MA", "IL", "CO", "OR", "GA", "FL"}
		return states[hashInt%len(states)]
	}
	if strings.Contains(lowerKey, "country") {
		return "United States"
	}
	if strings.Contains(lowerKey, "zip") || strings.Contains(lowerKey, "postal") {
		return fmt.Sprintf("%d", 10000+(hashInt%90000))
	}

	// Company patterns (company, organization, employer)
	if strings.Contains(lowerKey, "company") || strings.Contains(lowerKey, "organization") || strings.Contains(lowerKey, "employer") {
		return companies[hashInt%len(companies)]
	}

	// Domain patterns (domain, website_domain)
	if strings.Contains(lowerKey, "domain") {
		company := strings.ToLower(companies[hashInt%len(companies)])
		return fmt.Sprintf("%s.com", strings.ReplaceAll(company, " ", ""))
	}

	// Boolean patterns (is_*, has_*, active, verified)
	if strings.HasPrefix(lowerKey, "is_") || strings.HasPrefix(lowerKey, "has_") ||
		strings.Contains(lowerKey, "active") || strings.Contains(lowerKey, "verified") {
		return hashInt%2 == 0
	}

	// Numeric patterns (count, score, rating, number, size, employees)
	if strings.Contains(lowerKey, "count") || strings.Contains(lowerKey, "size") || strings.Contains(lowerKey, "total") {
		if strings.Contains(lowerKey, "employee") {
			// Employee count: 10-10000
			return 10 + (hashInt % 9990)
		}
		return hashInt % 1000
	}
	if strings.Contains(lowerKey, "score") || strings.Contains(lowerKey, "rating") {
		// Ratings 1-5 or scores 0-100
		if strings.Contains(lowerKey, "rating") {
			return 1 + (hashInt % 5)
		}
		return hashInt % 100
	}
	if strings.Contains(lowerKey, "revenue") || strings.Contains(lowerKey, "salary") {
		return 50000 + (hashInt % 950000) // $50k - $1M
	}

	// Date patterns (date, created_at, updated_at, timestamp)
	if strings.Contains(lowerKey, "date") || strings.Contains(lowerKey, "created") ||
		strings.Contains(lowerKey, "updated") || strings.Contains(lowerKey, "timestamp") {
		// Generate date in last 2 years
		baseTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		daysOffset := hashInt % 730 // Last 2 years
		return baseTime.AddDate(0, 0, -daysOffset).Format(time.RFC3339)
	}

	// Description/text patterns (description, bio, summary)
	if strings.Contains(lowerKey, "description") || strings.Contains(lowerKey, "bio") ||
		strings.Contains(lowerKey, "summary") || strings.Contains(lowerKey, "about") {
		descriptions := []string{
			"Experienced professional with a track record of delivering results",
			"Passionate about innovation and driving growth",
			"Dedicated team player with strong analytical skills",
			"Results-driven leader focused on excellence",
			"Creative problem solver with attention to detail",
		}
		return descriptions[hashInt%len(descriptions)]
	}

	// Industry patterns
	if strings.Contains(lowerKey, "industry") || strings.Contains(lowerKey, "sector") {
		industries := []string{"Technology", "Finance", "Healthcare", "Education", "Manufacturing", "Retail", "Consulting", "Real Estate", "Media", "Transportation"}
		return industries[hashInt%len(industries)]
	}

	// Status patterns (status, account_status, verification_status)
	if strings.Contains(lowerKey, "status") {
		statuses := []string{"active", "verified", "pending", "completed", "valid", "deliverable", "risky", "unverified"}
		return statuses[hashInt%len(statuses)]
	}

	// Verifier patterns (verifier, verified_by, validator)
	if strings.Contains(lowerKey, "verifier") || strings.Contains(lowerKey, "validator") {
		verifiers := []string{"smtp", "mx", "disposable", "catch_all", "role", "free", "syntax"}
		return verifiers[hashInt%len(verifiers)]
	}

	// ESP (Email Service Provider) patterns
	if lowerKey == "esp" || strings.Contains(lowerKey, "email") && strings.Contains(lowerKey, "provider") {
		esps := []string{"google", "microsoft", "yahoo", "zoho", "godaddy", "rackspace", "amazon_ses", "sendgrid", "mailgun", "custom"}
		return esps[hashInt%len(esps)]
	}

	// Source patterns (source, data_source, lead_source)
	if strings.Contains(lowerKey, "source") {
		sources := []string{"website", "linkedin", "referral", "api", "import", "manual", "webhook", "integration"}
		return sources[hashInt%len(sources)]
	}

	// Type patterns (type, account_type, contact_type)
	if lowerKey == "type" || strings.HasSuffix(lowerKey, "_type") {
		types := []string{"business", "personal", "professional", "corporate", "individual", "enterprise", "standard", "premium"}
		return types[hashInt%len(types)]
	}

	// Role patterns (role, user_role, job_role)
	if strings.Contains(lowerKey, "role") && !strings.Contains(lowerKey, "linkedin") {
		roles := []string{"admin", "user", "manager", "executive", "director", "analyst", "engineer", "specialist"}
		return roles[hashInt%len(roles)]
	}

	// Level/Seniority patterns
	if strings.Contains(lowerKey, "level") || strings.Contains(lowerKey, "seniority") {
		levels := []string{"junior", "mid", "senior", "lead", "principal", "staff", "executive", "entry"}
		return levels[hashInt%len(levels)]
	}

	// Department patterns
	if strings.Contains(lowerKey, "department") || strings.Contains(lowerKey, "dept") {
		departments := []string{"Engineering", "Sales", "Marketing", "Operations", "Finance", "HR", "Product", "Customer Success", "Legal", "IT"}
		return departments[hashInt%len(departments)]
	}

	// Gender patterns
	if strings.Contains(lowerKey, "gender") {
		genders := []string{"male", "female", "non-binary", "prefer not to say"}
		return genders[hashInt%len(genders)]
	}

	// Language patterns
	if strings.Contains(lowerKey, "language") {
		languages := []string{"English", "Spanish", "French", "German", "Chinese", "Japanese", "Portuguese", "Hindi"}
		return languages[hashInt%len(languages)]
	}

	// Timezone patterns
	if strings.Contains(lowerKey, "timezone") || strings.Contains(lowerKey, "tz") {
		timezones := []string{"America/Los_Angeles", "America/New_York", "Europe/London", "Asia/Tokyo", "Australia/Sydney"}
		return timezones[hashInt%len(timezones)]
	}

	// Default: return realistic generic value based on type hint
	if schemaHint == "boolean" || schemaHint == "bool" {
		return hashInt%2 == 0
	}
	if schemaHint == "number" || schemaHint == "integer" || schemaHint == "int" {
		return hashInt % 1000
	}
	if schemaHint == "float" || schemaHint == "double" {
		return float64(hashInt%10000) / 100.0
	}

	// Default text: capitalize the key name properly
	words := strings.Split(key, "_")
	for i := range words {
		if len(words[i]) > 0 {
			words[i] = strings.ToUpper(string(words[i][0])) + strings.ToLower(words[i][1:])
		}
	}
	return strings.Join(words, " ")
}

// GenerateAIResponse creates model-specific AI mock responses
// Different AI models have different response formats and token counts
func (g *DefaultMockDataGenerator) GenerateAIResponse(model string, provider string, requestData map[string]interface{}) (map[string]interface{}, error) {
	hash := g.hashInput(requestData)

	// Extract prompt from request (different formats for different providers)
	prompt := g.getString(requestData, "prompt", "")
	if prompt == "" {
		// Try messages format (OpenAI/Anthropic style)
		if messages, ok := requestData["messages"].([]interface{}); ok && len(messages) > 0 {
			if lastMsg, ok := messages[len(messages)-1].(map[string]interface{}); ok {
				if content, ok := lastMsg["content"].(string); ok {
					prompt = content
				}
			}
		}
	}

	// Generate provider-specific response format
	switch strings.ToLower(provider) {
	case "openai", "gpt", "openrouter", "perplexity":
		return g.generateOpenAIModelResponse(model, prompt, hash), nil
	case "anthropic", "claude":
		return g.generateAnthropicModelResponse(model, prompt, hash), nil
	case "gemini", "google":
		return g.generateGeminiModelResponse(model, prompt, hash), nil
	default:
		// Fallback to OpenAI format (most common)
		return g.generateOpenAIModelResponse(model, prompt, hash), nil
	}
}

// generateContextualAIResponse generates a contextual AI response based on the prompt content
// Uses pattern matching to provide realistic responses for common tasks
func (g *DefaultMockDataGenerator) generateContextualAIResponse(prompt string, model string) string {
	lowerPrompt := strings.ToLower(prompt)

	// Pattern matching for common AI tasks
	switch {
	case strings.Contains(lowerPrompt, "role") && strings.Contains(lowerPrompt, "responsibilit"):
		return "Mock: Roles and responsibilities:\n1. Sales lead: assign accounts.\n2. Rep: schedule demos."

	case strings.Contains(lowerPrompt, "summarize") || strings.Contains(lowerPrompt, "summary"):
		return "Mock: Summary:\n- Two teams requested demos.\n- Sam will send dates on Friday."

	case strings.Contains(lowerPrompt, "explain") || strings.Contains(lowerPrompt, "what is"):
		return "Mock: Explanation: Deduplication merges records that share a key, such as an email address."

	case strings.Contains(lowerPrompt, "write") || strings.Contains(lowerPrompt, "create") || strings.Contains(lowerPrompt, "generate"):
		return "Mock: Generated Content: Hi Sam, does Tuesday work for a demo?"

	case strings.Contains(lowerPrompt, "analyze") || strings.Contains(lowerPrompt, "analysis"):
		return "Mock: Analysis: Replies rose from 10 to 15, a 50% increase."

	case strings.Contains(lowerPrompt, "compare") || strings.Contains(lowerPrompt, "difference"):
		return "Mock: Comparison: Both plans include email support. Only Pro includes phone support."

	case strings.Contains(lowerPrompt, "list") || strings.Contains(lowerPrompt, "enumerate"):
		return "Mock: List of Items:\n1. Name\n2. Email\n3. Company"

	case strings.Contains(lowerPrompt, "translate"):
		return "Mock: Translation: Buenos días."

	case strings.Contains(lowerPrompt, "code") || strings.Contains(lowerPrompt, "function"):
		return "Mock: ```js\nfunction double(n) { return n * 2; }\n```"

	default:
		// Generic response that includes part of the prompt for context
		promptPreview := truncateString(prompt, 100)
		return fmt.Sprintf("Mock response to %q: Schedule a follow-up call.", promptPreview)
	}
}

// generateOpenAIModelResponse generates model-specific OpenAI responses
// Different GPT models have different token counts and behavior
func (g *DefaultMockDataGenerator) generateOpenAIModelResponse(model string, prompt string, hash string) map[string]interface{} {
	// Model-specific token counts and behavior
	var promptTokens, completionTokens int

	// Generate contextual mock response based on the prompt
	aiResponse := g.generateContextualAIResponse(prompt, model)

	modelLower := strings.ToLower(model)
	switch {
	case strings.Contains(modelLower, "gpt-4"):
		promptTokens = 150
		completionTokens = 100
	case strings.Contains(modelLower, "gpt-3.5"):
		promptTokens = 100
		completionTokens = 75
	case strings.Contains(modelLower, "gpt-3"):
		promptTokens = 80
		completionTokens = 60
	default:
		promptTokens = 100
		completionTokens = 50
	}

	responseContent := map[string]interface{}{
		"response": aiResponse,
		"mock":     true,
		"hash":     hash,
		"model":    model,
		"provider": "openai",
		"prompt":   truncateString(prompt, 100),
	}

	// Convert response content to JSON string for the message content field
	responseJSON, _ := json.Marshal(responseContent)

	return map[string]interface{}{
		"id":      fmt.Sprintf("mock_openai_%s", hash),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]interface{}{
			{
				"index": 0,
				"message": map[string]interface{}{
					"role":    "assistant",
					"content": string(responseJSON),
				},
				"finish_reason": "stop",
			},
		},
		"usage": map[string]interface{}{
			"prompt_tokens":     promptTokens,
			"completion_tokens": completionTokens,
			"total_tokens":      promptTokens + completionTokens,
		},
		"mock_data":  true,
		"mock_hash":  hash,
		"mock_model": model,
	}
}

// generateAnthropicModelResponse generates model-specific Anthropic (Claude) responses
// Different Claude models have different token counts and capabilities
func (g *DefaultMockDataGenerator) generateAnthropicModelResponse(model string, prompt string, hash string) map[string]interface{} {
	var inputTokens, outputTokens int

	// Generate contextual mock response based on the prompt
	aiResponse := g.generateContextualAIResponse(prompt, model)

	modelLower := strings.ToLower(model)
	switch {
	case strings.Contains(modelLower, "claude-3-opus"):
		inputTokens = 200
		outputTokens = 150
	case strings.Contains(modelLower, "claude-3-sonnet"):
		inputTokens = 150
		outputTokens = 100
	case strings.Contains(modelLower, "claude-3-haiku"):
		inputTokens = 100
		outputTokens = 75
	case strings.Contains(modelLower, "claude-2"):
		inputTokens = 120
		outputTokens = 80
	default:
		inputTokens = 100
		outputTokens = 50
	}

	responseContent := map[string]interface{}{
		"response": aiResponse,
		"mock":     true,
		"hash":     hash,
		"model":    model,
		"provider": "anthropic",
		"prompt":   truncateString(prompt, 100),
	}

	// Convert response content to JSON string
	responseJSON, _ := json.Marshal(responseContent)

	return map[string]interface{}{
		"id":    fmt.Sprintf("mock_anthropic_%s", hash),
		"type":  "message",
		"role":  "assistant",
		"model": model,
		"content": []map[string]interface{}{
			{
				"type": "text",
				"text": string(responseJSON),
			},
		},
		"stop_reason": "end_turn",
		"usage": map[string]interface{}{
			"input_tokens":  inputTokens,
			"output_tokens": outputTokens,
		},
		"mock_data":  true,
		"mock_hash":  hash,
		"mock_model": model,
	}
}

// generateGeminiModelResponse generates model-specific Google Gemini responses
func (g *DefaultMockDataGenerator) generateGeminiModelResponse(model string, prompt string, hash string) map[string]interface{} {
	var promptTokens, candidateTokens int

	// Generate contextual mock response based on the prompt
	aiResponse := g.generateContextualAIResponse(prompt, model)

	modelLower := strings.ToLower(model)
	switch {
	case strings.Contains(modelLower, "gemini-pro"):
		promptTokens = 120
		candidateTokens = 80
	case strings.Contains(modelLower, "gemini-ultra"):
		promptTokens = 150
		candidateTokens = 100
	default:
		promptTokens = 100
		candidateTokens = 50
	}

	responseContent := map[string]interface{}{
		"response": aiResponse,
		"mock":     true,
		"hash":     hash,
		"model":    model,
		"provider": "google",
		"prompt":   truncateString(prompt, 100),
	}

	// Convert response content to JSON string
	responseJSON, _ := json.Marshal(responseContent)

	return map[string]interface{}{
		"candidates": []map[string]interface{}{
			{
				"content": map[string]interface{}{
					"parts": []map[string]interface{}{
						{
							"text": string(responseJSON),
						},
					},
					"role": "model",
				},
				"finishReason": "STOP",
			},
		},
		"usageMetadata": map[string]interface{}{
			"promptTokenCount":     promptTokens,
			"candidatesTokenCount": candidateTokens,
			"totalTokenCount":      promptTokens + candidateTokens,
		},
		"mock_data":  true,
		"mock_hash":  hash,
		"mock_model": model,
	}
}

// Helper methods

func (g *DefaultMockDataGenerator) getString(data map[string]interface{}, key string, defaultValue string) string {
	if val, ok := data[key]; ok {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return defaultValue
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
