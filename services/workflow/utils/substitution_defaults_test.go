package utils

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyInputDefaults(t *testing.T) {
	schema := []InputParameter{
		{Name: "offset", Type: "number", Optional: true, DefaultValue: 0},
		{Name: "limit", Type: "number", Optional: true, DefaultValue: 10},
	}

	t.Run("fills missing defaults on empty or nil mapping", func(t *testing.T) {
		got := ApplyInputDefaults(nil, schema)
		assert.Equal(t, map[string]interface{}{
			"offset": 0,
			"limit":  10,
		}, got)
	})

	t.Run("preserves explicit user values including zero and false", func(t *testing.T) {
		schemaWithBool := append(schema, InputParameter{Name: "active", Type: "boolean", Optional: true, DefaultValue: true})
		orig := map[string]interface{}{
			"offset": 20,
			"limit":  0,
			"active": false,
		}
		got := ApplyInputDefaults(orig, schemaWithBool)
		assert.Equal(t, map[string]interface{}{
			"offset": 20,
			"limit":  0,
			"active": false,
		}, got)
	})

	t.Run("does not mutate input map", func(t *testing.T) {
		orig := map[string]interface{}{"limit": 50}
		got := ApplyInputDefaults(orig, schema)
		assert.Equal(t, map[string]interface{}{"limit": 50}, orig)
		assert.Equal(t, map[string]interface{}{"offset": 0, "limit": 50}, got)
	})
}

func TestSubstituteMap_InputDefaultsFallback(t *testing.T) {
	heyreachGetAllCampaignsSchema := `[
		{"name": "offset", "type": "number", "optional": true, "input_type": "direct", "description": "Offset", "displayName": "Offset", "defaultValue": 0},
		{"name": "limit", "type": "number", "optional": true, "input_type": "direct", "description": "Limit", "displayName": "Limit", "defaultValue": 10}
	]`

	parsedSchema, warnings, err := ParseInputParameterSchema(heyreachGetAllCampaignsSchema)
	require.NoError(t, err)
	require.Empty(t, warnings)

	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeDirect,
		OptionalFields:   parsedSchema.OptionalFields(),
		DefaultValues:    BuildInputDefaultsFromSchema(heyreachGetAllCampaignsSchema, nil, context.Background()),
		VariableTypes:    BuildVariableTypesFromSchema(heyreachGetAllCampaignsSchema, nil, context.Background()),
	}

	bodyTemplate := map[string]interface{}{
		"limit":  "{{limit}}",
		"offset": "{{offset}}",
	}

	t.Run("substitutes defaults when inputMapping is empty", func(t *testing.T) {
		emptyReq := &ExecutionRequest{}
		out, res := SubstituteMap(bodyTemplate, emptyReq, opts)
		assert.True(t, res.AllReplaced)
		assert.Empty(t, res.ValidationErrors)
		assert.Equal(t, map[string]interface{}{
			"offset": float64(0),
			"limit":  float64(10),
		}, out)

		marshaled, err := json.Marshal(out)
		require.NoError(t, err)
		assert.JSONEq(t, `{"offset": 0, "limit": 10}`, string(marshaled))
	})

	t.Run("ignores defaults for required params and depends-gated params", func(t *testing.T) {
		mixedSchema := `[
			{"name": "required_field", "type": "text", "optional": false, "defaultValue": "should_not_autofill"},
			{"name": "email_primary", "type": "boolean", "optional": true, "depends": ["email"], "defaultValue": true},
			{"name": "limit", "type": "number", "optional": true, "defaultValue": 10}
		]`
		defaults := BuildInputDefaultsFromSchema(mixedSchema, nil, context.Background())
		assert.Equal(t, map[string]interface{}{"limit": float64(10)}, defaults)
	})
}
