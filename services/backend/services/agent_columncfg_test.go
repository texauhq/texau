package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// The config a token's column create or update is checked on is the config that is stored:
// the token guard replaces the request's configs with their canonical form, and the column
// config canonicalization that runs next (canonicalizeColumnConfigWrite) leaves them as they
// are. Nothing after the guard sees another config.
func TestAgentConfig_GuardOutputIsStoredConfig(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(2, 1, actEnrich))
	configs := map[string]map[string]interface{}{
		"mapping and run settings": {
			"action_id":      actEnrich,
			"input_mapping":  map[string]interface{}{"query": "{{" + colID(1) + "}}"},
			"output_mapping": map[string]interface{}{"Email": "email"},
			"run_settings":   map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{colID(1)}},
		},
		"run settings only": {"run_settings": map[string]interface{}{"trigger_columns": []interface{}{colID(1)}}},
	}
	for name, cfg := range configs {
		create := &requests.CreateColumnRequest{DisplayName: "x", ColumnType: "processor", DataType: "text", ActionID: strp(actEnrich), ProcessorConfig: cfg}
		require.NoError(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, create), name)
		guarded := create.ProcessorConfig
		canon, err := columncfg.Canonicalize(guarded)
		require.NoError(t, err, name)
		assert.Equal(t, guarded, canon, "%s: the guard's config is already canonical", name)
		require.NoError(t, s.canonicalizeCreateColumnConfigs(context.Background(), polWS, create), name)
		assert.Equal(t, guarded, create.ProcessorConfig, "%s: canonicalization stores the guard's config", name)

		update := &requests.UpdateColumnRequest{ProcessorConfig: cfg}
		require.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), update), name)
		guarded = update.ProcessorConfig
		canon, err = columncfg.Canonicalize(guarded)
		require.NoError(t, err, name)
		assert.Equal(t, guarded, canon, "%s: update", name)
	}
}

// A key the canonical table spells differently is refused for a token, not renamed: the token
// allow-list takes exact keys only (canonicalization would accept and rename it for a session).
func TestAgentConfig_VariantSpellingRefused(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(2, 1, actEnrich))
	for _, cfg := range []map[string]interface{}{
		{"Input_Mapping": map[string]interface{}{"query": "x"}},
		{"run_settings": map[string]interface{}{"Auto_Trigger": true}},
		{"RUN_SETTINGS": map[string]interface{}{"auto_trigger": true}},
		{"input_mapping": map[string]interface{}{"q": "x"}, "Input_Mapping": map[string]interface{}{"q": "y"}},
	} {
		_, err := columncfg.Canonicalize(cfg)
		sessionRenames := err == nil
		create := &requests.CreateColumnRequest{ColumnType: "processor", ActionID: strp(actEnrich), ProcessorConfig: cfg}
		requireRefused(t, s.agentGuardColumnCreate(agentCtx(), polTable, polWS, create), "%v (session canonicalization accepts it: %v)", cfg, sessionRenames)
		requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{ProcessorConfig: cfg}), "%v", cfg)
	}
}

// A column whose stored config has two keys for one field is never used by a token: not run,
// not changed, not started by a cell write. The load marks it (TableColumn.AfterFind sets
// ConfigKeyConflicts); a column that did not come through GORM is checked directly.
func TestAgentConfig_ConflictColumnRefused(t *testing.T) {
	marked := actionCol(2, 1, actEnrich)
	marked.ConfigKeyConflicts = []string{"processorConfig.input_mapping"}
	unmarked := actionCol(3, 2, actEnrich)
	unmarked.ProcessorConfig = map[string]interface{}{"input_mapping": map[string]interface{}{"q": "a"}, "Input_Mapping": map[string]interface{}{"q": "b"}}
	require.NotNil(t, columncfg.StoredConflict(unmarked.ProcessorConfig))

	for _, col := range []models.TableColumn{marked, unmarked} {
		ok, reason := agentColumnVerdict(&col, policyActions())
		assert.False(t, ok, col.ID)
		assert.Equal(t, "config_key_conflict", reason, col.ID)

		trigger := autoTrigger(col, colID(1))
		trigger.ConfigKeyConflicts = col.ConfigKeyConflicts
		s, _ := newPolicyService(t, staticCol(1, 0), trigger)
		table, err := s.repo.GetTableByIDWithColumns(context.Background(), polTable, polWS)
		require.NoError(t, err)
		requireRefused(t, s.agentGuardRun(agentCtx(), table, colRun(false, col.ID), []string{col.ID}), "run %s", col.ID)
		requireRefused(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, col.ID, &requests.UpdateColumnRequest{DisplayName: strp("y")}), "update %s", col.ID)
		requireRefused(t, s.agentGuardCellWrites(agentCtx(), polTable, polWS, edits(colID(1))), "cell write starting %s", col.ID)
		assert.NoError(t, s.agentGuardRun(context.Background(), table, colRun(false, col.ID), []string{col.ID}), "a session is not checked")
	}
}

// A datasource column run that goes downstream runs nothing for a session (the job has no
// rows). A token may not start it: its stamp would be narrowed to what the checks approved,
// and the run would then differ from what was planned and priced.
func TestAgentApproveRun_RefusesDatasourceRunGoingDownstream(t *testing.T) {
	ds := actionCol(2, 1, actEnrich)
	ds.ColumnType = "datasource"
	depEnrich := actionCol(3, 2, actEnrich)
	depEnrich.ProcessorConfig = map[string]interface{}{"run_settings": map[string]interface{}{"depends_on": []interface{}{colID(2)}}}
	s, _ := newPolicyService(t, staticCol(1, 0), ds, depEnrich)
	table, err := s.repo.GetTableByIDWithColumns(context.Background(), polTable, polWS)
	require.NoError(t, err)
	requireRefused(t, s.agentGuardRun(agentCtx(), table, colRun(true, colID(2)), []string{colID(2)}))
	assert.NoError(t, s.agentGuardRun(agentCtx(), table, colRun(false, colID(2)), []string{colID(2)}), "the datasource call alone")
	cell := &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell, ColumnIDs: []string{colID(2)}, RowIDs: []string{"r1"}, RunDownstream: true}
	assert.NoError(t, s.agentGuardRun(agentCtx(), table, cell, []string{colID(2)}), "a cell run has its row and runs downstream")
}
