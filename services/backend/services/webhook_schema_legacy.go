package services

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Older versions auto-generated a JSON schema from a webhook's body mapping that required every
// mapped field to be a string. Webhooks saved back then still carry it. The helpers below
// recognise exactly that output so it can be ignored, while schemas set on purpose stay enforced.

// legacyGeneratedWebhookSchema rebuilds what the old generator produced for a body mapping
func legacyGeneratedWebhookSchema(mapping models.Base64JSONB) map[string]interface{} {
	properties := map[string]interface{}{}
	required := []string{}
	for fieldPath, value := range mapping {
		_, isRef := value.(string)
		boolVal, isBool := value.(bool)
		if !isRef && (!isBool || !boolVal) {
			continue
		}
		parts := strings.Split(fieldPath, ".")
		legacySetNestedProperty(properties, parts)
		if len(parts) == 1 {
			required = append(required, fieldPath)
		}
	}
	if len(properties) == 0 {
		return nil
	}
	return map[string]interface{}{"type": "object", "properties": properties, "required": required}
}

func legacySetNestedProperty(properties map[string]interface{}, parts []string) {
	key := parts[0]
	if len(parts) == 1 {
		properties[key] = map[string]interface{}{"type": "string"}
		return
	}
	if _, ok := properties[key]; !ok {
		properties[key] = map[string]interface{}{"type": "object", "properties": map[string]interface{}{}, "required": []string{}}
	}
	parent, ok := properties[key].(map[string]interface{})
	if !ok {
		return
	}
	nested, _ := parent["properties"].(map[string]interface{})
	nestedRequired, _ := parent["required"].([]string)
	legacySetNestedProperty(nested, parts[1:])
	if len(parts) == 2 {
		for _, r := range nestedRequired {
			if r == parts[1] {
				return
			}
		}
		parent["required"] = append(nestedRequired, parts[1])
	}
}

// isLegacyGeneratedWebhookSchema reports whether schema is exactly the old auto-generated schema
// for the given body mapping
func isLegacyGeneratedWebhookSchema(schema, mapping models.Base64JSONB) bool {
	if len(schema) == 0 {
		return false
	}
	want := legacyGeneratedWebhookSchema(mapping)
	if want == nil {
		return false
	}
	return reflect.DeepEqual(normalizeSchemaJSON(map[string]interface{}(schema)), normalizeSchemaJSON(want))
}

// normalizeSchemaJSON round-trips through JSON and sorts every "required" list, because the old
// generator built them in map iteration order
func normalizeSchemaJSON(v map[string]interface{}) interface{} {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out interface{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	sortRequired(out)
	return out
}

func sortRequired(v interface{}) {
	m, ok := v.(map[string]interface{})
	if !ok {
		return
	}
	for k, c := range m {
		if k == "required" {
			if list, ok := c.([]interface{}); ok {
				sort.Slice(list, func(i, j int) bool {
					a, _ := list[i].(string)
					b, _ := list[j].(string)
					return a < b
				})
			}
			continue
		}
		sortRequired(c)
	}
}

// effectiveWebhookSchema returns the schema to enforce: none when it is the old auto-generated one
func effectiveWebhookSchema(config *models.WebhookConfig) models.Base64JSONB {
	if isLegacyGeneratedWebhookSchema(config.ValidationSchema, config.BodyMapping) {
		return nil
	}
	return config.ValidationSchema
}
