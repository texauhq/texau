package mcpbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// I3-1: a paid column on a table with an active schedule or an incoming webhook runs on every
// scheduled run and every webhook row, outside texau-mcp's caps. add_column (paid kinds) and
// update_column (auto_run on) refuse such a table, or one texau-mcp cannot read the flags of,
// unless TEXAU_MCP_ALLOW_AUTO_RUN=true and the call passes acknowledge_scheduled_table: true.
// Both server generations are covered: an older one that sends the flags only in the table
// list, and a newer one (#920) that also fills them on GET /tables/:id.
func TestPaidColumnOnScheduledTableIsRefused(t *testing.T) {
	enrich := func(tableID, name string, extra map[string]any) map[string]any {
		args := map[string]any{
			"table_id": tableID, "name": name, "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
			"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
		}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	for _, gen := range []struct {
		name string
		opts fakeapi.Options
	}{{"older server", fakeapi.Options{}}, {"newer server", fakeapi.Options{TableFlagsOnGet: true}}} {
		t.Run(gen.name, func(t *testing.T) {
			for _, set := range []string{"schedule", "webhook"} {
				h := newFakeHarness(t, gen.opts, true, fakeapi.WorkspaceID)
				tableID, _ := h.newTable(t)
				if set == "schedule" {
					h.fake.SetScheduler(tableID, true)
				} else {
					h.fake.SetWebhook(tableID, true)
				}
				before := len(h.fake.ColumnCreates())
				res := h.fails(t, "add_column", enrich(tableID, "Profile", nil), "scheduled_table_refused")
				assert.Contains(t, res["message"], "every scheduled run")
				assert.Contains(t, res["message"], "acknowledge_scheduled_table")
				// The acknowledgement alone is not enough without the env opt-in.
				h.fails(t, "add_column", enrich(tableID, "Profile", map[string]any{"acknowledge_scheduled_table": true}), "scheduled_table_refused")
				assert.Len(t, h.fake.ColumnCreates(), before, "nothing was created")
				// Free kinds are not refused.
				h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "Upper", "kind": "formula", "formula": "UPPER({{Domain}})"})
				h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "Notes", "kind": "text"})

				on := newFakeHarness(t, gen.opts, true, fakeapi.WorkspaceID, allowAutoRun)
				tableID, _ = on.newTable(t)
				on.fake.SetScheduler(tableID, true)
				on.fails(t, "add_column", enrich(tableID, "Profile", nil), "scheduled_table_refused")
				ok := on.ok(t, "add_column", enrich(tableID, "Profile", map[string]any{"acknowledge_scheduled_table": true}))
				assert.Contains(t, ok["scheduleNote"], "schedule")
			}
		})
	}

	// A table with neither is not refused, and the argument is harmless there.
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	h.ok(t, "add_column", enrich(tableID, "Profile", nil))
	h.ok(t, "add_column", enrich(tableID, "Profile 2", map[string]any{"acknowledge_scheduled_table": true}))
}

func TestScheduleFlagsTrustTrueFromTheTableAndFallBackOnFalse(t *testing.T) {
	enrich := map[string]any{
		"table_id": fakeapi.TableID, "name": "Profile", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": fakeapi.ColDomain}},
	}
	// Newer server, list down: a true on GET /tables/:id is enough to know.
	h := newFakeHarness(t, fakeapi.Options{TableFlagsOnGet: true, FailTableList: true}, true, fakeapi.WorkspaceID)
	h.fake.SetScheduler(fakeapi.TableID, true)
	res := h.fails(t, "add_column", enrich, "scheduled_table_refused")
	assert.Contains(t, res["message"], "has an active schedule")
	schema := h.ok(t, "get_table_schema", map[string]any{"table_id": fakeapi.TableID})
	assert.NotContains(t, schema["scheduleNote"], "could not tell")

	// Newer server says false, list down: false proves nothing (older servers always send it).
	h = newFakeHarness(t, fakeapi.Options{TableFlagsOnGet: true, FailTableList: true}, true, fakeapi.WorkspaceID)
	res = h.fails(t, "add_column", enrich, "scheduled_table_refused")
	assert.Contains(t, res["message"], "could not tell")
}

func TestAutoRunOnScheduledTableNeedsAcknowledgement(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, _ := h.newTable(t)
	col := h.ok(t, "add_column", map[string]any{
		"table_id": tableID, "name": "Profile", "kind": "enrichment", "action_id": fakeapi.ActionCompanyProfile,
		"inputs": map[string]any{"company_domain": map[string]any{"column": "Domain"}},
	})
	colID := col["column"].(map[string]any)["id"].(string)
	h.fake.SetWebhook(tableID, true)
	h.fails(t, "update_column", map[string]any{"table_id": tableID, "column_id": colID, "auto_run": true}, "scheduled_table_refused")
	// Turning auto-run off, renaming and rewiring are not refused.
	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": colID, "auto_run": false})
	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": colID, "name": "Company"})
	res := h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": colID, "auto_run": true, "acknowledge_scheduled_table": true})
	require.Equal(t, true, res["column"].(map[string]any)["autoRun"])
}
