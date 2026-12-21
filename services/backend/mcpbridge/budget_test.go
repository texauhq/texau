package mcpbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// I3-2: the per-run caps hold one call; the session budget holds the process. Every paid start
// reserves its estimate first and is refused with session_budget_exceeded when it would not
// fit. A definite failure before the server took the run gives the reservation back; an
// unknown outcome keeps it.
func TestSessionCreditBudget(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 20}, true, fakeapi.WorkspaceID, func(c *Config) {
		c.MaxCreditsPerSession = floatPtr(50)
	})
	run := map[string]any{"table_id": fakeapi.TableID, "column_ids": []string{fakeapi.ColEnrich}, "row_limit": 1, "max_credits": 25}
	h.ok(t, "run_table", run)
	h.ok(t, "cancel_run", map[string]any{"table_id": fakeapi.TableID})
	h.ok(t, "run_table", run)
	h.ok(t, "cancel_run", map[string]any{"table_id": fakeapi.TableID})
	runsBefore := len(h.fake.Runs())
	res := h.fails(t, "run_table", run, "session_budget_exceeded")
	assert.Contains(t, res["message"], "TEXAU_MCP_MAX_CREDITS_PER_SESSION")
	assert.Len(t, h.fake.Runs(), runsBefore, "refused before POST /run")

	me := h.ok(t, "whoami", map[string]any{})
	budget := me["sessionBudget"].(map[string]any)
	assert.EqualValues(t, 50, budget["credits"])
	assert.EqualValues(t, 40, budget["creditsUsed"])
	assert.EqualValues(t, 10, budget["creditsLeft"])
	assert.EqualValues(t, 2, budget["runsUsed"])
	bal := h.ok(t, "get_credit_balance", map[string]any{})
	assert.EqualValues(t, 10, bal["sessionBudget"].(map[string]any)["creditsLeft"])
}

func TestSessionRunCap(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, func(c *Config) { c.MaxRunsPerSession = 1 })
	run := map[string]any{"table_id": fakeapi.TableID, "column_ids": []string{fakeapi.ColEnrich}, "row_limit": 1, "max_credits": 5}
	h.ok(t, "run_table", run)
	h.ok(t, "cancel_run", map[string]any{"table_id": fakeapi.TableID})
	res := h.fails(t, "run_table", run, "session_budget_exceeded")
	assert.Contains(t, res["message"], "TEXAU_MCP_MAX_RUNS_PER_SESSION")
}

func TestSessionBudgetZeroMeansNoPaidRuns(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, func(c *Config) { c.MaxCreditsPerSession = floatPtr(0) })
	h.fails(t, "run_table", map[string]any{"table_id": fakeapi.TableID, "column_ids": []string{fakeapi.ColEnrich}, "row_limit": 1, "max_credits": 5}, "session_budget_exceeded")
	assert.Empty(t, h.fake.Runs())
}

func TestSessionBudgetReleaseAndKeep(t *testing.T) {
	run := map[string]any{"table_id": fakeapi.TableID, "column_ids": []string{fakeapi.ColEnrich}, "row_limit": 1, "max_credits": 25}
	budget := func(h *fakeHarness) map[string]any {
		return h.ok(t, "whoami", map[string]any{})["sessionBudget"].(map[string]any)
	}
	// A 409 is a definite refusal: the reservation is given back.
	h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 20, FailRunStatus: 409}, true, fakeapi.WorkspaceID)
	h.fails(t, "run_table", run, "upstream_error")
	assert.EqualValues(t, 0, budget(h)["creditsUsed"])
	assert.EqualValues(t, 0, budget(h)["runsUsed"])

	// A 502 or 500 may have started the run: the reservation is kept, and the hint names get_run_status.
	for _, status := range []int{502, 500} {
		h = newFakeHarness(t, fakeapi.Options{EstimateCredits: 20, FailRunStatus: status}, true, fakeapi.WorkspaceID)
		res := h.fails(t, "run_table", run, "upstream_error")
		assert.Contains(t, res["message"], "get_run_status")
		assert.Equal(t, true, res["outcomeUnknown"])
		assert.EqualValues(t, 20, budget(h)["creditsUsed"])
		assert.EqualValues(t, 1, budget(h)["runsUsed"])
	}
}

func TestAutoRunWritesReserveFromTheSessionBudget(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 20}, true, fakeapi.WorkspaceID, allowAutoRun, func(c *Config) {
		c.MaxCreditsPerSession = floatPtr(30)
	})
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])
	edit := func(v string) map[string]any {
		return map[string]any{
			"table_id":       tableID,
			"edits":          []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": v}},
			"allow_auto_run": true,
		}
	}
	h.ok(t, "update_cells", edit("a.example"))
	res := h.fails(t, "update_cells", edit("b.example"), "session_budget_exceeded")
	require.NotNil(t, res)
	assert.Equal(t, "a.example", h.fake.TableCellValue(tableID, rowID, cols["Domain"]), "the refused write was not sent")
	h.fails(t, "add_rows", map[string]any{
		"table_id": tableID, "rows": []any{map[string]any{cols["Domain"]: "c.example"}}, "allow_auto_run": true,
	}, "session_budget_exceeded")
}

func floatPtr(f float64) *float64 { return &f }
