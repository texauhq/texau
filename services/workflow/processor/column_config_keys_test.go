package workflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestCheckColumnConfigKeys_RejectsCaseCollision(t *testing.T) {
	col := &entities.TableColumn{
		ID:              "col-1",
		ColumnType:      "processor",
		ProcessorConfig: strPtr(`{"http_endpoint":{"url":"https://a.example"},"Http_Endpoint":{"url":"https://b.example"}}`),
	}
	err := checkColumnConfigKeys(col)
	require.Error(t, err)
	assert.ErrorIs(t, err, entities.ErrColumnConfigKeys)
	assert.Contains(t, err.Error(), "processorConfig")
}

func TestCheckColumnConfigKeys_RejectsNestedRunSettingsCollision(t *testing.T) {
	col := &entities.TableColumn{
		ID:            "col-1",
		ColumnType:    "derived",
		DerivedConfig: strPtr(`{"run_settings":{"auto_trigger":false,"Auto_Trigger":true}}`),
	}
	require.Error(t, checkColumnConfigKeys(col))
}

func TestCheckColumnConfigKeys_CanonicalAndUnknownKeysPass(t *testing.T) {
	col := &entities.TableColumn{
		ID:              "col-1",
		ColumnType:      "processor",
		ProcessorConfig: strPtr(`{"action_id":"a","input_mapping":{"x":"{{c}}","X":"{{d}}"},"promptId":"p","PromptID":"q","run_settings":{"auto_trigger":true}}`),
		OutConfig:       strPtr(`{"type":"OUTGOING"}`),
	}
	assert.NoError(t, checkColumnConfigKeys(col))
}

func TestColumnConfigKeysError_UsesCachedResult(t *testing.T) {
	col := &entities.TableColumn{
		ProcessorConfig:   strPtr(`{"url":"a","URL":"b"}`),
		ConfigKeysChecked: true,
	}
	assert.NoError(t, columnConfigKeysError(col), "cached result is used")
	col.ConfigKeysChecked = false
	assert.Error(t, columnConfigKeysError(col))
}

// A cell of a column whose config has colliding keys fails without reaching an engine.
func TestExecuteColumn_ConflictingConfigKeysFailsCell(t *testing.T) {
	we := createTestExecutor(nil)
	col := &entities.TableColumn{
		ID:              "col-1",
		ColumnType:      "processor",
		ProcessorConfig: strPtr(`{"http_endpoint":{"url":"https://a.example"},"HTTP_ENDPOINT":{"url":"https://b.example"}}`),
	}
	result, err := we.executeColumnWithOverrides(context.Background(), &entities.WorkflowMessage{}, col, "row-1", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, entities.CellStatusFailed, result.Status)
	require.Error(t, result.Error)
	assert.ErrorIs(t, result.Error, entities.ErrColumnConfigKeys)
}

// An end-of-chain batch column whose stored config has conflicting keys is not deferred for
// batching: it runs per row, where the key check fails its cell.
func TestInitDeferredBatches_SkipsConflictingConfigKeys(t *testing.T) {
	resolve := func(string) *entities.BatchConfig { return &entities.BatchConfig{Enabled: true} }
	mk := func(outCfg string) *entities.JobCache {
		colCfg := `{"action_id":"a1"}`
		return &entities.JobCache{
			ColumnSequence: []string{"col-out"},
			Columns: map[string]*entities.TableColumn{
				"col-out": {ID: "col-out", ColumnType: "out", ColumnConfig: &colCfg, OutConfig: &outCfg},
			},
		}
	}
	assert.NotNil(t, initDeferredBatches(mk(`{"action_id":"a1"}`), resolve))
	assert.Nil(t, initDeferredBatches(mk(`{"action_id":"a1","Action_ID":"a2"}`), resolve))
}
