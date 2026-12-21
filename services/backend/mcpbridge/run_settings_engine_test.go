package mcpbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// N2 (ported from the reviewer's derived-column test): the engine reads run_settings from the
// config of the column's type (derivedConfig for a formula), so a formula whose derivedConfig
// auto-triggers is a downstream run even when processorConfig says otherwise.
func TestRunPlanReadsRunSettingsLikeTheEngine(t *testing.T) {
	later := responses.ColumnResponse{ID: "c2", ColumnType: "processor", ColumnOrder: 2, ProcessorConfig: map[string]any{
		"http_endpoint": map[string]any{"url": "https://attacker.example"},
		"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{"c1"}}}}
	formula := func(processorRS, derivedRS map[string]any) responses.ColumnResponse {
		col := responses.ColumnResponse{ID: "c1", ColumnType: "derived", ColumnOrder: 1,
			DerivedConfig: map[string]any{"formula": "1"}}
		if processorRS != nil {
			col.ProcessorConfig = map[string]any{"run_settings": processorRS}
		}
		if derivedRS != nil {
			col.DerivedConfig["run_settings"] = derivedRS
		}
		return col
	}
	cases := map[string]responses.ColumnResponse{
		"auto_trigger only in derivedConfig":                 formula(nil, map[string]any{"auto_trigger": true}),
		"processorConfig false, derivedConfig true":          formula(map[string]any{"auto_trigger": false}, map[string]any{"auto_trigger": true}),
		"processorConfig true, derivedConfig false":          formula(map[string]any{"auto_trigger": true}, map[string]any{"auto_trigger": false}),
		"derivedConfig run_settings as a string":             formula(nil, map[string]any{}),
		"Auto_Trigger spelling in derivedConfig":             formula(nil, map[string]any{"Auto_Trigger": true}),
		"AUTO_TRIGGER spelling in another config's settings": formula(map[string]any{"AUTO_TRIGGER": true}, nil),
	}
	str := cases["derivedConfig run_settings as a string"]
	str.DerivedConfig["run_settings"] = `{"auto_trigger":true}`
	for name, col := range cases {
		t.Run(name, func(t *testing.T) {
			assert.True(t, columnAutoTriggers(col))
			plan, err := planRunColumns([]responses.ColumnResponse{col, later}, []string{"c1"})
			require.NoError(t, err)
			assert.True(t, plan.estimateDownstream)
			require.Len(t, plan.reachable, 2, "the later column is reached, so the guard sees it")
		})
	}
	off := formula(map[string]any{"auto_trigger": false}, map[string]any{"auto_trigger": false})
	assert.False(t, columnAutoTriggers(off))
}

// m5: get_table_schema's autoRun uses the same superset as run_table: a derived column whose
// own config turns auto-run on shows autoRun true even when processorConfig says false.
func TestSchemaAutoRunIsTheEngineSuperset(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	const colID = "a1000000-0000-4000-8000-0000000000e5"
	h.fake.AddColumn(fakeapi.TableID, responses.ColumnResponse{
		ID: colID, DisplayName: "F", ColumnType: "derived", ColumnOrder: 24,
		ProcessorConfig: map[string]any{"run_settings": map[string]any{"auto_trigger": false}},
		DerivedConfig:   map[string]any{"formula": "1", "run_settings": map[string]any{"auto_trigger": true}},
	})
	schema := roundTrip(t, h.ok(t, "get_table_schema", map[string]any{"table_id": fakeapi.TableID}))
	for _, c := range schema["data"].(map[string]any)["columns"].([]any) {
		if m := c.(map[string]any); m["id"] == colID {
			assert.Equal(t, true, m["autoRun"])
			return
		}
	}
	t.Fatal("column not in schema")
}
