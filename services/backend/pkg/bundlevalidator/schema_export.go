package bundlevalidator

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	jsonSchemaDraft202012 = "https://json-schema.org/draft/2020-12/schema"
	kebabKeyPattern       = "^[a-z0-9]+(?:-[a-z0-9]+)*$"
)

// GenerateJSONSchema returns a Draft 2020-12 JSON Schema document for the
// requested kind ("bundle", "package", "action", or "waterfall").
func GenerateJSONSchema(kind string) ([]byte, error) {
	var schema map[string]any

	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "bundle":
		schema = bundleSchemaDocument()
	case "package":
		schema = standaloneSchemaDocument(
			"https://texau.com/schemas/integration-bundle/v1/package.schema.json",
			"TexAu Integration Package",
			"Portable ActionPackage specification for TexAu V3 integrations.",
			packageSchemaObject(),
		)
	case "action":
		schema = standaloneSchemaDocument(
			"https://texau.com/schemas/integration-bundle/v1/action.schema.json",
			"TexAu Integration Action",
			"Portable ActionRegistry specification for TexAu V3 integrations.",
			actionSchemaObject(),
		)
	case "waterfall":
		schema = standaloneSchemaDocument(
			"https://texau.com/schemas/integration-bundle/v1/waterfall.schema.json",
			"TexAu Waterfall Template",
			"Portable WaterfallTemplate specification for TexAu V3 integrations.",
			waterfallSchemaObject(),
		)
	default:
		return nil, fmt.Errorf("unknown schema kind %q: must be one of bundle, package, action, waterfall", kind)
	}

	return json.MarshalIndent(schema, "", "  ")
}

func standaloneSchemaDocument(id, title, description string, body map[string]any) map[string]any {
	doc := map[string]any{
		"$schema":     jsonSchemaDraft202012,
		"$id":         id,
		"title":       title,
		"description": description,
	}
	for k, v := range body {
		doc[k] = v
	}
	return doc
}

func bundleSchemaDocument() map[string]any {
	return map[string]any{
		"$schema":     jsonSchemaDraft202012,
		"$id":         "https://texau.com/schemas/integration-bundle/v1/bundle.schema.json",
		"title":       "TexAu Integration Bundle",
		"description": "Portable JSON bundle containing TexAu integration packages, actions, and waterfall templates.",
		"type":        "object",
		"required":    []string{"format", "version"},
		"properties": map[string]any{
			"format": map[string]any{
				"type":  "string",
				"const": BundleFormat,
			},
			"version": map[string]any{
				"type":  "integer",
				"const": BundleVersion,
			},
			"exportedAt": map[string]any{
				"type":   "string",
				"format": "date-time",
			},
			"metadata": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":        map[string]any{"type": "string", "maxLength": 255},
					"description": map[string]any{"type": "string"},
					"author":      map[string]any{"type": "string", "maxLength": 255},
					"source":      map[string]any{"type": "string", "maxLength": 255},
					"tags": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "string"},
					},
				},
			},
			"packages": map[string]any{
				"type":     "array",
				"maxItems": MaxBundlePackages,
				"items":    map[string]any{"$ref": "#/$defs/package"},
			},
			"actions": map[string]any{
				"type":     "array",
				"maxItems": MaxBundleActions,
				"items":    map[string]any{"$ref": "#/$defs/action"},
			},
			"waterfalls": map[string]any{
				"type":     "array",
				"maxItems": MaxBundleWaterfalls,
				"items":    map[string]any{"$ref": "#/$defs/waterfall"},
			},
		},
		"$defs": map[string]any{
			"package":   packageSchemaObject(),
			"action":    actionSchemaObject(),
			"waterfall": waterfallSchemaObject(),
		},
	}
}

func packageSchemaObject() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"packageKey", "displayName", "authConfig"},
		"properties": map[string]any{
			"packageKey": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 100,
				"pattern":   kebabKeyPattern,
			},
			"displayName": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 255,
			},
			"description": map[string]any{
				"type": "string",
			},
			"isTexauProvided": map[string]any{
				"type": "boolean",
			},
			"iconUrl": map[string]any{
				"type":      "string",
				"format":    "uri",
				"maxLength": 500,
			},
			"categories": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string", "minLength": 1},
			},
			"allowedHosts": map[string]any{
				"type":        "array",
				"description": "Permitted outbound hostnames or strict subdomain wildcards (*.example.com).",
				"items":       map[string]any{"type": "string", "minLength": 1},
			},
			"authConfig": map[string]any{
				"type":     "object",
				"required": []string{"type"},
				"properties": map[string]any{
					"type": map[string]any{
						"type": "string",
						"enum": ValidAuthTypes,
					},
					"placement": map[string]any{
						"type": "string",
						"enum": validAuthPlacements,
					},
					"fields": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"name"},
							"properties": map[string]any{
								"name":        map[string]any{"type": "string", "minLength": 1},
								"label":       map[string]any{"type": "string"},
								"description": map[string]any{"type": "string"},
								"placement": map[string]any{
									"type": "string",
									"enum": validAuthPlacements,
								},
								"required": map[string]any{"type": "boolean"},
							},
						},
					},
				},
			},
			"testConfig": map[string]any{
				"type":     "object",
				"required": []string{"endpoint", "method"},
				"properties": map[string]any{
					"endpoint": map[string]any{
						"type":   "string",
						"format": "uri",
					},
					"method": map[string]any{
						"type": "string",
						"enum": ValidHTTPMethods,
					},
					"headers": map[string]any{
						"type":                 "object",
						"additionalProperties": map[string]any{"type": "string"},
					},
				},
			},
			"isActive":        map[string]any{"type": "boolean"},
			"isSystemPackage": map[string]any{"type": "boolean"},
		},
	}
}

func actionSchemaObject() map[string]any {
	inputTypes := []string{"string", "text", "number", "boolean", "array", "object", "select", "multi_select", "dynamic_select", "filter"}
	outputTypes := []string{"string", "text", "number", "boolean", "array", "object"}

	transformSchema := map[string]any{
		"type": "array",
		"items": map[string]any{
			"type":     "object",
			"required": []string{"function"},
			"properties": map[string]any{
				"function": map[string]any{
					"type": "string",
					"enum": ValidTransformFunctions,
				},
				"pattern": map[string]any{"type": "string"},
				"regex":   map[string]any{"type": "string"},
			},
		},
	}

	return map[string]any{
		"type":     "object",
		"required": []string{"actionKey", "displayName", "packageKey", "type", "actionConfig"},
		"properties": map[string]any{
			"actionKey": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 100,
				"pattern":   kebabKeyPattern,
			},
			"actionName": map[string]any{
				"type":      "string",
				"maxLength": 255,
			},
			"displayName": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 255,
			},
			"description":    map[string]any{"type": "string"},
			"ragDescription": map[string]any{"type": "string"},
			"packageKey": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 100,
				"pattern":   kebabKeyPattern,
			},
			"type": map[string]any{
				"type": "string",
				"enum": []string{"api"},
			},
			"version": map[string]any{
				"type":    "integer",
				"minimum": 1,
			},
			"iconUrl": map[string]any{
				"type":      "string",
				"format":    "uri",
				"maxLength": 500,
			},
			"documentationUrl": map[string]any{
				"type":      "string",
				"format":    "uri",
				"maxLength": 500,
			},
			"categories": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "string",
					"enum": ValidActionCategories,
				},
			},
			"dataSemanticType": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "string",
					"enum": ValidDataSemanticTypes,
				},
			},
			"inputParameterSchema": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"name", "displayName", "type"},
					"properties": map[string]any{
						"name":        map[string]any{"type": "string", "minLength": 1},
						"displayName": map[string]any{"type": "string", "minLength": 1},
						"description": map[string]any{"type": "string"},
						"type": map[string]any{
							"type": "string",
							"enum": inputTypes,
						},
						"input_type": map[string]any{
							"type": "string",
							"enum": []string{"column", "direct"},
						},
						"required": map[string]any{"type": "boolean"},
						"dataSemanticType": map[string]any{
							"type": "string",
							"enum": ValidDataSemanticTypes,
						},
						"transform": transformSchema,
						"selectConfig": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"actionKey": map[string]any{"type": "string", "minLength": 1},
								"actionId":  map[string]any{"type": "string", "minLength": 1},
								"labelPath": map[string]any{"type": "string", "maxLength": maxJSONPathLen},
								"valuePath": map[string]any{"type": "string", "maxLength": maxJSONPathLen},
							},
						},
					},
				},
			},
			"outputParameterSchema": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"name", "displayName", "type", "outputPath"},
					"properties": map[string]any{
						"name":        map[string]any{"type": "string", "minLength": 1},
						"displayName": map[string]any{"type": "string", "minLength": 1},
						"description": map[string]any{"type": "string"},
						"type": map[string]any{
							"type": "string",
							"enum": outputTypes,
						},
						"outputPath": map[string]any{
							"type":      "string",
							"minLength": 1,
							"maxLength": maxJSONPathLen,
						},
						"dataSemanticType": map[string]any{
							"type": "string",
							"enum": ValidDataSemanticTypes,
						},
						"valueMustExist": map[string]any{"type": "boolean"},
						"transform":      transformSchema,
					},
				},
			},
			"pricingConfig": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"credits": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"basic": map[string]any{"type": "number", "minimum": 0},
						},
					},
				},
			},
			"actionLabels": map[string]any{"type": "object"},
			"actionConfig": map[string]any{
				"type":     "object",
				"required": []string{"url", "method"},
				"properties": map[string]any{
					"url": map[string]any{
						"type":   "string",
						"format": "uri",
					},
					"method": map[string]any{
						"type": "string",
						"enum": ValidHTTPMethods,
					},
					"headers": map[string]any{
						"type":                 "object",
						"additionalProperties": map[string]any{"type": "string"},
					},
					"query":         map[string]any{"type": "object"},
					"queryParams":   map[string]any{"type": "object"},
					"body":          map[string]any{},
					"maxRetries":    map[string]any{"type": "integer", "minimum": 0, "maximum": maxRetriesLimit},
					"maxRetryDelay": map[string]any{"type": "integer", "minimum": 0, "maximum": maxRetryDelayMsLimit},
					"responsePath":  map[string]any{"type": "string", "maxLength": maxJSONPathLen},
					"dataPath":      map[string]any{"type": "string", "maxLength": maxJSONPathLen},
					"resultsPath":   map[string]any{"type": "string", "maxLength": maxJSONPathLen},
				},
			},
			"outputsMultipleResults": map[string]any{"type": "boolean"},
			"isAsync":                map[string]any{"type": "boolean"},
			"pollingConfig": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"maxAttempts": map[string]any{"type": "integer", "minimum": 1, "maximum": maxPollingAttempts},
					"intervalMs":  map[string]any{"type": "integer", "minimum": minPollingIntervalMs},
					"statusPath":  map[string]any{"type": "string", "maxLength": maxJSONPathLen},
					"resultPath":  map[string]any{"type": "string", "maxLength": maxJSONPathLen},
					"jobIdPath":   map[string]any{"type": "string", "maxLength": maxJSONPathLen},
					"errorPath":   map[string]any{"type": "string", "maxLength": maxJSONPathLen},
				},
			},
			"isPublic":     map[string]any{"type": "boolean"},
			"isActive":     map[string]any{"type": "boolean"},
			"maxLatencyMs": map[string]any{"type": "integer", "minimum": 0},
		},
	}
}

func waterfallSchemaObject() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"templateKey", "templateName", "actionSequence", "actionOutputFields"},
		"properties": map[string]any{
			"templateKey": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 100,
				"pattern":   kebabKeyPattern,
			},
			"templateName": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 255,
			},
			"description": map[string]any{"type": "string"},
			"category":    map[string]any{"type": "string", "maxLength": 100},
			"tags": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string", "minLength": 1},
			},
			"useCase": map[string]any{"type": "string"},
			"version": map[string]any{
				"type":    "integer",
				"minimum": 1,
			},
			"stopOnFirstSuccess": map[string]any{"type": "boolean"},
			"maxProvidersToTry": map[string]any{
				"type":    "integer",
				"minimum": 1,
				"maximum": MaxWaterfallActions,
			},
			"aggregatedInputMapping":  map[string]any{"type": "object"},
			"aggregatedOutputMapping": map[string]any{"type": "object"},
			"actionOutputFields": map[string]any{
				"type": "object",
				"additionalProperties": map[string]any{
					"oneOf": []any{
						map[string]any{"type": "string", "minLength": 1},
						map[string]any{
							"type":     "array",
							"minItems": 1,
							"items":    map[string]any{"type": "string", "minLength": 1},
						},
					},
				},
			},
			"validationConfig": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"enabled":             map[string]any{"type": "boolean"},
					"provider_key":        map[string]any{"type": "string", "maxLength": 100},
					"verifier_action_key": map[string]any{"type": "string", "maxLength": 100},
				},
			},
			"actionSequence": map[string]any{
				"type":        "array",
				"minItems":    1,
				"maxItems":    MaxWaterfallActions,
				"uniqueItems": true,
				"items": map[string]any{
					"type":      "string",
					"minLength": 1,
					"maxLength": 100,
				},
			},
			"additionalSettings": map[string]any{"type": "object"},
			"runSettings": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"auto_update":   map[string]any{"type": "boolean"},
					"run_condition": map[string]any{"type": "string", "maxLength": maxConditionLength},
				},
			},
			"conditionConfig":    map[string]any{"type": "object"},
			"isPremium":          map[string]any{"type": "boolean"},
			"creditCostEstimate": map[string]any{"type": "integer", "minimum": 0},
			"isPublic":           map[string]any{"type": "boolean"},
			"isActive":           map[string]any{"type": "boolean"},
			"isFeatured":         map[string]any{"type": "boolean"},
			"isSystemTemplate":   map[string]any{"type": "boolean"},
		},
	}
}
