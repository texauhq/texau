package mcpbridge

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

func fastPolling(t *testing.T, timeout time.Duration) {
	t.Helper()
	interval, limit := testColumnPollInterval, testColumnTimeout
	testColumnPollInterval, testColumnTimeout = 5*time.Millisecond, timeout
	t.Cleanup(func() { testColumnPollInterval, testColumnTimeout = interval, limit })
}

func TestTestColumnRunsOneColumnOnOneRow(t *testing.T) {
	fastPolling(t, 5*time.Second)
	h := newFakeHarness(t, fakeapi.Options{CompleteRuns: true, PollsBeforeDone: 2, EstimateCredits: 0.5}, true, fakeapi.WorkspaceID)

	res, code, wire := h.call(t, "test_column", map[string]any{
		"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "row_id": fakeapi.Row1, "max_credits": 1,
	})
	require.Empty(t, code, wire)
	got := roundTrip(t, res)
	assert.Equal(t, "completed", got["status"])
	assert.Equal(t, UntrustedNotice, got["notice"])
	cell := got["data"].(map[string]any)["cell"].(map[string]any)
	assert.Equal(t, "ran:enrich", cell["value"])
	assert.Equal(t, 0.5, got["estimate"].(map[string]any)["credits"])

	runs := h.fake.Runs()
	require.Len(t, runs, 1)
	assert.Equal(t, []string{fakeapi.ColEnrich}, runs[0].ColumnIDs)
	assert.Equal(t, []string{fakeapi.Row1}, runs[0].RowIDs)
	assert.False(t, runs[0].RunDownstream)
	assert.Equal(t, "table_execution", runs[0].JobType)
	ests := h.fake.Estimates()
	require.Len(t, ests, 1)
	assert.Equal(t, []string{fakeapi.Row1}, ests[0].RowIDs)
}

func TestTestColumnByRowOffset(t *testing.T) {
	fastPolling(t, 5*time.Second)
	h := newFakeHarness(t, fakeapi.Options{CompleteRuns: true, PollsBeforeDone: 1}, true, fakeapi.WorkspaceID)
	got := roundTrip(t, h.ok(t, "test_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "row_offset": 2, "max_credits": 5}))
	assert.Equal(t, fakeapi.Row3, got["data"].(map[string]any)["rowId"])
	assert.Equal(t, []string{fakeapi.Row3}, h.fake.Runs()[0].RowIDs)
	h.fails(t, "test_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "row_offset": 3, "max_credits": 1}, "invalid_arguments")
}

// M6: a job not yet listed on the first poll is not taken as finished. test_column keeps
// polling until it has seen the job and then seen it gone.
func TestTestColumnWaitsForALateListedJob(t *testing.T) {
	fastPolling(t, 5*time.Second)
	h := newFakeHarness(t, fakeapi.Options{CompleteRuns: true, PollsBeforeDone: 1, JobListedAfterPolls: 2}, true, fakeapi.WorkspaceID)
	got := roundTrip(t, h.ok(t, "test_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "row_id": fakeapi.Row1, "max_credits": 5}))
	assert.Equal(t, "completed", got["status"])
	assert.Equal(t, "ran:enrich", got["data"].(map[string]any)["cell"].(map[string]any)["value"])
}

// M6: a job never seen in the active list is reported as unconfirmed, not completed.
func TestTestColumnNeverSeenJobIsUnconfirmed(t *testing.T) {
	fastPolling(t, 5*time.Second)
	h := newFakeHarness(t, fakeapi.Options{CompleteRuns: true, JobListedAfterPolls: 100}, true, fakeapi.WorkspaceID)
	got := roundTrip(t, h.ok(t, "test_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "row_id": fakeapi.Row1, "max_credits": 5}))
	assert.Equal(t, "unconfirmed", got["status"])
	assert.Contains(t, got["hint"], "read_rows")
}

func TestTestColumnStillRunning(t *testing.T) {
	fastPolling(t, 50*time.Millisecond)
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	got := roundTrip(t, h.ok(t, "test_column", map[string]any{"table_id": fakeapi.TableID, "column_id": fakeapi.ColEnrich, "row_id": fakeapi.Row1, "max_credits": 5}))
	assert.Equal(t, "still_running", got["status"])
	assert.Contains(t, got["hint"], "get_run_status")
}

// test_column goes through run_table's checks: HTTP, hidden setup, caps, active runs.
func TestTestColumnSharesRunTableRefusals(t *testing.T) {
	fastPolling(t, time.Second)
	h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 5}, true, fakeapi.WorkspaceID)
	base := func(col string, extra map[string]any) map[string]any {
		args := map[string]any{"table_id": fakeapi.TableID, "column_id": col, "row_id": fakeapi.Row1, "max_credits": 10}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	h.fails(t, "test_column", base(fakeapi.ColNotify, nil), "http_column_refused")
	h.fails(t, "test_column", base(fakeapi.ColEnrich, map[string]any{"max_credits": 51}), "over_credit_cap")
	h.fails(t, "test_column", base(fakeapi.ColEnrich, map[string]any{"max_credits": 1}), "over_credit_cap")
	h.fails(t, "test_column", base(fakeapi.ColEnrich, map[string]any{"max_credits": nil}), "invalid_arguments")
	h.fails(t, "test_column", base(fakeapi.ColName, nil), "invalid_arguments")
	h.fails(t, "test_column", base(fakeapi.ColEnrich, map[string]any{"row_offset": 0}), "invalid_arguments")
	assert.Empty(t, h.fake.Runs())

	// Score auto-runs and the run reaches Company, a column the estimate cannot price.
	h.fails(t, "test_column", base(fakeapi.ColScore, nil), "unpriced_columns")
	assert.Empty(t, h.fake.Runs())

	h.ok(t, "test_column", base(fakeapi.ColEnrich, nil))
	h.fails(t, "test_column", base(fakeapi.ColEnrich, nil), "run_already_active")
	assert.Len(t, h.fake.Runs(), 1)
}

func TestTestColumnRefusesAutoRunColumns(t *testing.T) {
	fastPolling(t, time.Second)
	h := newFakeHarness(t, fakeapi.Options{CompleteRuns: true, PollsBeforeDone: 1}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, _ := h.newTable(t)
	h.ok(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "one.csv", csvRows(1))})
	first := roundTrip(t, h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "A", "kind": "formula", "formula": "UPPER({{First name}})", "auto_run": true}))
	h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "B", "kind": "formula", "formula": "LOWER({{A}})", "auto_run": true})
	rowID := h.fake.TableRowIDs(tableID)[0]

	res := h.fails(t, "test_column", map[string]any{
		"table_id": tableID, "column_id": first["column"].(map[string]any)["id"], "row_id": rowID, "max_credits": 1,
	}, "auto_run_refused")
	assert.Contains(t, res["message"], "run_table")
	assert.Empty(t, h.fake.Runs())
}
