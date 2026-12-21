package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestEmailSemanticInput_UsesFirstItemOfArray(t *testing.T) {
	const schemaJSON = `[
		{"name":"email","type":"string","optional":false,"dataSemanticType":"email"},
		{"name":"note","type":"string","optional":true}
	]`
	types := BuildVariableTypesFromSchema(schemaJSON, nil, nil)

	run := func(emailCell, noteCell interface{}) (string, string) {
		req := &ExecutionRequest{
			Node: &entities.Node{ID: "c", ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{"email": "col-e", "note": "col-n"},
			}},
			CellData: map[string]*entities.CellData{
				"col-e": {Value: emailCell}, "col-n": {Value: noteCell},
			},
		}
		opts := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID, VariableTypes: types}
		e, res := SubstituteString("{{email}}", req, opts)
		require.True(t, res.AllReplaced)
		n, _ := SubstituteString("{{note}}", req, opts)
		return e, n
	}

	e, n := run([]interface{}{"a@b.com", "c@d.com"}, []interface{}{"x", "y"})
	assert.Equal(t, "a@b.com", e)
	assert.Equal(t, `["x","y"]`, n, "non-email string fields keep JSON")

	e, _ = run([]interface{}{"", " ", "c@d.com"}, "n")
	assert.Equal(t, "c@d.com", e, "empty items skipped")

	e, _ = run(`["a@b.com","c@d.com"]`, "n")
	assert.Equal(t, "a@b.com", e, "JSON-array string")

	e, _ = run("plain@x.com", "n")
	assert.Equal(t, "plain@x.com", e)
}
