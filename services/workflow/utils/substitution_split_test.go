package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestValidationSchema_SplitOnCommaFields(t *testing.T) {
	t.Run("nil schema returns nil", func(t *testing.T) {
		var s *ValidationSchema
		assert.Nil(t, s.SplitOnCommaFields())
	})

	t.Run("schema without splitOnComma returns nil", func(t *testing.T) {
		schema, _, err := ParseInputParameterSchema(`[{"name":"domain","type":"string","optional":false}]`)
		require.NoError(t, err)
		assert.Nil(t, schema.SplitOnCommaFields())
	})

	t.Run("extracts only splitOnComma fields", func(t *testing.T) {
		schema, _, err := ParseInputParameterSchema(`[
			{"name":"title","type":"string","optional":false,"splitOnComma":true},
			{"name":"seniority","type":"string","optional":true,"splitOnComma":true},
			{"name":"company_bio","type":"string","optional":true}
		]`)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{
			"title":     true,
			"seniority": true,
		}, schema.SplitOnCommaFields())
	})
}

func TestSubstituteMap_SplitOnCommaFields(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{
					"title":       "col-title",
					"seniority":   "col-seniority",
					"location":    "col-location",
					"company_bio": "col-bio",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-title":     {Value: "CTO, VP Engineering"},
			"col-seniority": {Value: " , vp , , director , c_suite "},
			"col-location":  {Value: " , , "},
			"col-bio":       {Value: "Acme, Inc."},
		},
	}

	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeColumnID,
		OptionalFields: map[string]bool{
			"seniority":   true,
			"location":    true,
			"company_bio": true,
		},
		SplitOnCommaFields: map[string]bool{
			"title":     true,
			"seniority": true,
			"location":  true,
		},
	}

	body := map[string]interface{}{
		"contact": map[string]interface{}{
			"title": map[string]interface{}{
				"mode":    "SMART",
				"content": []interface{}{"{{title}}"},
			},
			"seniority": []interface{}{"{{seniority}}"},
			"location": map[string]interface{}{
				"mode":    "SMART",
				"content": []interface{}{"{{location}}"},
			},
			"bio":          []interface{}{"{{company_bio}}"},
			"scalar_title": "{{title}}",
		},
	}

	substituted, res := SubstituteMap(body, req, opts)
	assert.True(t, res.AllReplaced)
	assert.Empty(t, res.ValidationErrors)

	pruned := PruneRequestBody(substituted, true)
	expected := map[string]interface{}{
		"contact": map[string]interface{}{
			"title": map[string]interface{}{
				"mode":    "SMART",
				"content": []interface{}{"CTO", "VP Engineering"},
			},
			"seniority":    []interface{}{"vp", "director", "c_suite"},
			"bio":          []interface{}{"Acme, Inc."},
			"scalar_title": "CTO, VP Engineering",
		},
	}
	assert.Equal(t, expected, pruned)
}

func TestSubstituteArray_SplitOnCommaOptionalPlaceholder(t *testing.T) {
	req := &ExecutionRequest{
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{
					"seniority": "vp, director",
				},
			},
		},
	}

	opts := SubstitutionOptions{
		InputMappingMode: InputMappingModeDirect,
		SplitOnCommaFields: map[string]bool{
			"seniority": true,
		},
	}

	out, res := SubstituteArray([]interface{}{"{{seniority?}}"}, req, opts)
	assert.True(t, res.AllReplaced)
	assert.Equal(t, []interface{}{"vp", "director"}, out)
}
