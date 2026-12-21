package utils

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/lib/pq"
	"gopkg.in/yaml.v3"
)

// Pre-compiled regexes for SQL extraction and template key generation.
// Declared at package level to avoid recompiling on every function call (these run in hot paths).
var (
	reExtractTemplateID       = regexp.MustCompile(`INSERT INTO workflow_templates\s*\([^)]+\)\s*VALUES\s*\(\s*'([0-9a-f-]+)'`)
	reExtractTemplateName     = regexp.MustCompile(`INSERT INTO workflow_templates\s*\([^)]+\)\s*VALUES\s*\([^,]+,\s*'([^']+)'`)
	reExtractWorkflowInstance = regexp.MustCompile(`INSERT INTO workflow_instances\s*\([^)]+\)\s*VALUES\s*\(\s*'([0-9a-f-]+)'`)
	reExtractTableInstance    = regexp.MustCompile(`INSERT INTO table_instances\s*\([^)]+\)\s*VALUES\s*\(\s*'([0-9a-f-]+)'`)
	reNonAlphanumeric         = regexp.MustCompile(`[^a-z0-9\s-]+`)
	reMultipleHyphens         = regexp.MustCompile(`-+`)
	reRemoveWorkflowTemplate  = regexp.MustCompile(`(?s)INSERT INTO\s+"?WorkflowTemplate"?\s*\([^)]+\)\s*VALUES\s*\([^;]+\);?\s*`)
	reRemoveWorkflowTemplates = regexp.MustCompile(`(?s)INSERT INTO\s+workflow_templates\s*\([^)]+\)\s*VALUES\s*\([^;]+\);?\s*`)
)

// SQL Extraction Functions

// ExtractTemplateID extracts template_id from SQL INSERT statement
func ExtractTemplateID(sqlContent string) string {
	matches := reExtractTemplateID.FindStringSubmatch(sqlContent)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// ExtractTemplateName extracts template name from SQL INSERT statement
func ExtractTemplateName(sqlContent string) string {
	matches := reExtractTemplateName.FindStringSubmatch(sqlContent)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// ExtractWorkflowInstanceID extracts workflow_instance_id from SQL
func ExtractWorkflowInstanceID(sqlContent string) string {
	matches := reExtractWorkflowInstance.FindStringSubmatch(sqlContent)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// ExtractTableInstanceID extracts table_instance_id from SQL
func ExtractTableInstanceID(sqlContent string) string {
	matches := reExtractTableInstance.FindStringSubmatch(sqlContent)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// Template Key Generation

// GenerateTemplateKey generates template_key from template name
// Converts "2-Way CRM Data Enrichment (HubSpot/SFDC)" to "2-way-crm-data-enrichment-hubspot-sfdc"
func GenerateTemplateKey(name string) string {
	key := strings.ToLower(name)
	key = reNonAlphanumeric.ReplaceAllString(key, "")
	key = strings.ReplaceAll(key, " ", "-")
	key = reMultipleHyphens.ReplaceAllString(key, "-")
	key = strings.Trim(key, "-")
	return key
}

// SQL Manipulation Functions

// ReplacePlaceholderIDs replaces placeholder UUIDs with actual IDs
func ReplacePlaceholderIDs(sqlContent, organizationID string) string {
	return strings.ReplaceAll(sqlContent, "00000000-0000-0000-0000-000000000000", organizationID)
}

// RemoveTemplateInsert removes the WorkflowTemplate INSERT statement from SQL
// This is used when the template has already been inserted separately
func RemoveTemplateInsert(sqlContent string) string {
	sqlContent = reRemoveWorkflowTemplate.ReplaceAllString(sqlContent, "")
	return reRemoveWorkflowTemplates.ReplaceAllString(sqlContent, "")
}

// YAML and JSON Functions

// ParseYAMLToJSON parses YAML content and returns it as a map
func ParseYAMLToJSON(yamlContent string) (map[string]interface{}, error) {
	var result map[string]interface{}
	err := yaml.Unmarshal([]byte(yamlContent), &result)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// MarshalJSON marshals an interface to JSON bytes
func MarshalJSON(v interface{}) ([]byte, error) {
	return json.Marshal(v)
}

// UnmarshalJSON unmarshals JSON bytes into an interface
func UnmarshalJSON(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

// Map Helper Functions

// GetStringFromMap extracts a string value from a map with a default fallback
func GetStringFromMap(m map[string]interface{}, key string, defaultValue string) string {
	if m == nil {
		return defaultValue
	}
	if val, ok := m[key].(string); ok {
		return val
	}
	return defaultValue
}

// GetStringPtrFromMap extracts a string pointer from a map, returns nil if not found or empty
func GetStringPtrFromMap(m map[string]interface{}, key string) *string {
	if m == nil {
		return nil
	}
	if val, ok := m[key].(string); ok && val != "" {
		return &val
	}
	return nil
}

// GetBoolFromMap extracts a boolean value from a map with a default fallback
func GetBoolFromMap(m map[string]interface{}, key string, defaultValue bool) bool {
	if m == nil {
		return defaultValue
	}
	if val, ok := m[key].(bool); ok {
		return val
	}
	return defaultValue
}

// GetIntPtrFromMap extracts an int pointer from a map, returns nil if not found
func GetIntPtrFromMap(m map[string]interface{}, key string) *int {
	if m == nil {
		return nil
	}
	// Handle both int and float64 (from JSON unmarshaling)
	switch v := m[key].(type) {
	case int:
		return &v
	case float64:
		intVal := int(v)
		return &intVal
	}
	return nil
}

// GetStringArrayFromMap extracts a string array from a map
func GetStringArrayFromMap(m map[string]interface{}, key string) pq.StringArray {
	if m == nil {
		return pq.StringArray{}
	}
	if val, ok := m[key].([]interface{}); ok {
		strArray := make(pq.StringArray, 0, len(val))
		for _, item := range val {
			if str, ok := item.(string); ok {
				strArray = append(strArray, str)
			}
		}
		return strArray
	}
	return pq.StringArray{}
}

// GetFloatFromMap extracts a float64 value from a map with a default fallback
func GetFloatFromMap(m map[string]interface{}, key string, defaultValue float64) float64 {
	if m == nil {
		return defaultValue
	}
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return defaultValue
}

// GetIntFromMap extracts an int value from a map with a default fallback
func GetIntFromMap(m map[string]interface{}, key string, defaultValue int) int {
	if m == nil {
		return defaultValue
	}
	switch v := m[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return defaultValue
}
