package workflow

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// A run a personal access token caused carries the columns the backend approved for it. A
// payload without the field (sessions, schedules, webhooks) is not restricted.
func TestEventPayload_AgentApprovedColumns(t *testing.T) {
	var plain entities.EventPayload
	require.NoError(t, json.Unmarshal([]byte(`{"table_instance_id":"t","job_id":"j","user_id":"u","row_ids":[]}`), &plain))
	assert.True(t, plain.ColumnApproved("any"), "no field: no restriction")

	var restricted entities.EventPayload
	require.NoError(t, json.Unmarshal([]byte(`{"agent_restricted":true,"agent_approved_column_ids":["a","b"]}`), &restricted))
	assert.True(t, restricted.ColumnApproved("a"))
	assert.False(t, restricted.ColumnApproved("c"))

	var none entities.EventPayload
	require.NoError(t, json.Unmarshal([]byte(`{"agent_restricted":true}`), &none))
	assert.False(t, none.ColumnApproved("a"), "restricted with an empty set runs nothing")

	assert.Equal(t, []string{"a", "b"}, restrictToApproved(&restricted, []string{"a", "x", "b"}, nil))
	assert.Equal(t, []string{"a", "x"}, restrictToApproved(&plain, []string{"a", "x"}, nil))
}

// executeRow does not execute a column outside the approved set: the cell is marked skipped
// with a reason, and the column's engine never runs.
func TestExecuteRow_SkipsColumnNotApprovedForAgentRun(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	rowID := uuid.New().String()
	blocked := uuid.New().String()
	formula := `{"formula":"1"}`
	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			blocked: {ID: blocked, ColumnType: "derived", DerivedConfig: &formula},
		},
		ColumnSequence: []string{blocked},
	}
	workflowMsg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
		JobId: uuid.New().String(), AgentRestricted: true, AgentApprovedColumnIDs: []string{uuid.New().String()},
	}}

	var saved []entities.CellData
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		saved = append(saved, args.Get(1).(entities.CellData))
	}).Return(1, nil)

	err := executor.executeRow(context.Background(), workflowMsg, jobCache, rowID, 0, map[string]*entities.CellData{})
	require.NoError(t, err)
	require.Len(t, saved, 1)
	assert.Equal(t, blocked, saved[0].ColumnID)
	assert.Equal(t, entities.CellStatusSkipped, saved[0].ProcessingStatus)
	require.NotNil(t, saved[0].ErrorMessage)
	assert.Equal(t, AgentColumnNotApprovedMessage, *saved[0].ErrorMessage)
}

// R4-m8: the grant id the backend stamps on a token's run is read from the event and echoed
// in the completion event (backend events.TableRunCompletionPayload.AgentGrantID); other runs'
// completion events are unchanged on the wire.
func TestCompletionPayload_EchoesAgentGrant(t *testing.T) {
	var ep entities.EventPayload
	require.NoError(t, json.Unmarshal([]byte(`{"agent_restricted":true,"agent_grant_id":"grant-1"}`), &ep))
	assert.Equal(t, "grant-1", ep.AgentGrantID)

	raw, err := json.Marshal(tableCompletionPayload{JobID: "j", AgentGrantID: ep.AgentGrantID})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"agent_grant_id":"grant-1"`)
	raw, err = json.Marshal(tableCompletionPayload{JobID: "j"})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "agent_")
}

// R4-m11: for a single-column run the approved set the backend computes (the start, every
// column at or after it when the run goes downstream, and its waterfall group) keeps the
// whole sequence a session run would execute, static columns included; upstream columns are
// never in that sequence and are still preloaded for the columns that read them.
func TestSingleColumnRun_ApprovedSetKeepsSessionSequence(t *testing.T) {
	executor := createTestExecutor(new(MockDataManager))
	ids := make([]string, 5)
	for i := range ids {
		ids[i] = uuid.New().String()
	}
	formula := `{"formula":"1"}`
	dependsOnUpstreamAndStart := `{"depends_on":["` + ids[1] + `","` + ids[2] + `"]}`
	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			ids[0]: {ID: ids[0], ColumnType: "static"},
			ids[1]: {ID: ids[1], ColumnType: "derived", DerivedConfig: &formula},
			ids[2]: {ID: ids[2], ColumnType: "derived", DerivedConfig: &formula},
			ids[3]: {ID: ids[3], ColumnType: "static"},
			ids[4]: {ID: ids[4], ColumnType: "derived", DerivedConfig: &formula, RunSettings: &dependsOnUpstreamAndStart},
		},
		ColumnSequence: append([]string(nil), ids...),
	}
	session, upstream := executor.filterColumnsByDependencies(context.Background(), ids[2], jobCache, true)
	// The backend's reach for a downstream run of ids[2]: ids[2] and its DAG descendant ids[4] (excluding unrelated ids[3]).
	token := restrictToApproved(&entities.EventPayload{AgentRestricted: true, AgentApprovedColumnIDs: []string{ids[2], ids[4]}}, session, func(id string) {
		t.Errorf("column %s dropped from the token run", id)
	})
	assert.Equal(t, session, token)
	assert.Equal(t, []string{ids[2], ids[4]}, token)
	assert.Equal(t, []string{ids[1]}, upstream, "the upstream input is preloaded, not executed")
}

// Integration of the approved-column filter with the conflicting-config-key failure: the
// approval check comes first. A column outside a token run's approved set is saved as skipped
// (not approved) even when its config has conflicting keys, and an approved column with
// conflicting keys fails for its config, never as not approved. The deferred batch path
// takes neither (initDeferredBatches runs on the approved sequence and leaves conflicting
// columns to the per-row path).
func TestExecuteRow_NotApprovedBeforeConfigConflict(t *testing.T) {
	conflict := `{"formula":"1","Formula":"2"}`
	run := func(approved bool) entities.CellData {
		mockData := new(MockDataManager)
		executor := createTestExecutor(mockData)
		colID := uuid.New().String()
		col := &entities.TableColumn{ID: colID, ColumnType: "derived", DerivedConfig: &conflict}
		require.Error(t, columnConfigKeysError(col))
		jobCache := &entities.JobCache{Columns: map[string]*entities.TableColumn{colID: col}, ColumnSequence: []string{colID}}
		approvedIDs := []string{uuid.New().String()}
		if approved {
			approvedIDs = []string{colID}
		}
		workflowMsg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
			JobId: uuid.New().String(), AgentRestricted: true, AgentApprovedColumnIDs: approvedIDs,
		}}
		require.Nil(t, initDeferredBatches(jobCache, func(string) *entities.BatchConfig { return &entities.BatchConfig{} }))
		var saved []entities.CellData
		mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			saved = append(saved, args.Get(1).(entities.CellData))
		}).Return(1, nil)
		require.NoError(t, executor.executeRow(context.Background(), workflowMsg, jobCache, uuid.New().String(), 0, map[string]*entities.CellData{}))
		require.NotEmpty(t, saved)
		return saved[len(saved)-1]
	}

	skipped := run(false)
	assert.Equal(t, entities.CellStatusSkipped, skipped.ProcessingStatus)
	require.NotNil(t, skipped.ErrorMessage)
	assert.Equal(t, AgentColumnNotApprovedMessage, *skipped.ErrorMessage)

	failed := run(true)
	assert.Equal(t, entities.CellStatusFailed, failed.ProcessingStatus)
	require.NotNil(t, failed.ErrorMessage)
	assert.NotEqual(t, AgentColumnNotApprovedMessage, *failed.ErrorMessage)
	assert.Contains(t, *failed.ErrorMessage, "ormula")
}

// A column the backend left out of the run never executes, also when the job is started again from
// its stored payload. Nothing else is restricted.
func TestEventPayload_SkipColumns(t *testing.T) {
	var sent entities.EventPayload
	require.NoError(t, json.Unmarshal([]byte(`{"skip_column_ids":["wf","p1"]}`), &sent))
	raw, err := json.Marshal(sent)
	require.NoError(t, err)
	var p entities.EventPayload
	require.NoError(t, json.Unmarshal(raw, &p))
	assert.False(t, p.ColumnApproved("wf"))
	assert.True(t, p.ColumnApproved("en"))
	assert.Equal(t, []string{"a", "en"}, restrictToApproved(&p, []string{"a", "p1", "wf", "en"}, nil))

	p.AgentRestricted, p.AgentApprovedColumnIDs = true, []string{"wf", "en"}
	assert.Equal(t, []string{"en"}, restrictToApproved(&p, []string{"a", "wf", "en"}, nil))

	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)
	_, err = executor.executeColumnWithOverrides(context.Background(), &entities.WorkflowMessage{EventPayload: &p}, &entities.TableColumn{ID: "wf"}, "r1", 0, nil)
	require.Error(t, err)
	mockData.mock.AssertExpectations(t)
}
