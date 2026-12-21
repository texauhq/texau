package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// The run plan cases are shared with the workflow service: its test
// (services/workflow/processor/run_plan_fixture_test.go) records, for the payload this test
// records, the columns the engine plans. Together they show that for every target type, with
// and without auto-trigger and waterfalls, the columns RunTable checks, stamps on a token's
// run and prices are the columns the workflow executes.
//
// Regenerate both halves (backend first, then workflow) with UPDATE_RUN_PLAN_FIXTURE=1.
const runPlanFixture = "../../workflow/processor/testdata/run_plan_cases.json"

type runPlanFixtureColumn struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Order       int    `json:"order"`
	Group       string `json:"group,omitempty"`
	Parent      string `json:"parent,omitempty"`
	AutoTrigger bool   `json:"auto_trigger,omitempty"`
}

type runPlanFixturePayload struct {
	ColumnID      *string  `json:"column_id"`
	ColumnIDs     []string `json:"column_ids"`
	RunDownstream bool     `json:"run_downstream"`
	HasRows       bool     `json:"has_rows"`
}

type runPlanFixtureEngine struct {
	All         bool     `json:"all"`
	Columns     []string `json:"columns"`
	RunsNothing bool     `json:"runs_nothing"`
}

type runPlanFixtureCase struct {
	Name          string                 `json:"name"`
	Table         string                 `json:"table"`
	Target        string                 `json:"target"`
	ColumnIDs     []string               `json:"column_ids"`
	RunDownstream bool                   `json:"run_downstream"`
	Payload       *runPlanFixturePayload `json:"payload,omitempty"`
	Engine        *runPlanFixtureEngine  `json:"engine,omitempty"`
}

type runPlanFixtureFile struct {
	Comment string                            `json:"_comment"`
	Tables  map[string][]runPlanFixtureColumn `json:"tables"`
	Cases   []runPlanFixtureCase              `json:"cases"`
}

func loadRunPlanFixture(t *testing.T) *runPlanFixtureFile {
	t.Helper()
	raw, err := os.ReadFile(runPlanFixture)
	require.NoError(t, err)
	var f runPlanFixtureFile
	require.NoError(t, json.Unmarshal(raw, &f))
	require.NotEmpty(t, f.Cases)
	return &f
}

// runPlanFixtureTable builds the table of a fixture. Every column has its own price, so a
// credit total names the columns it was computed for: a waterfall group costs its group
// estimate once when its parent runs it, a waterfall provider is a processor with its own
// action price (what it costs when it runs without its parent, as the web can send it), any
// other non-static column is a processor whose action costs a power of two, and a waterfall
// parent's regular child costs nothing.
func runPlanFixtureTable(cols []runPlanFixtureColumn) (*models.TableInstance, map[string]*models.ActionRegistry, map[string]int) {
	table := &models.TableInstance{ID: "tbl", WorkspaceID: "ws"}
	actions := map[string]*models.ActionRegistry{}
	unitCost := map[string]int{}
	next := 1
	groups := map[string]*models.WaterfallGroup{}
	for _, fc := range cols {
		c := models.TableColumn{ID: fc.ID, TableInstanceID: table.ID, ColumnType: fc.Type, ColumnOrder: fc.Order}
		var rs map[string]interface{}
		if fc.AutoTrigger {
			rs = map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}
		}
		switch {
		case fc.Group != "":
			g, ok := groups[fc.Group]
			if !ok {
				next *= 2
				g = &models.WaterfallGroup{ID: fc.Group, CreditCostEstimate: next * milicreditsPerCredit}
				groups[fc.Group] = g
				unitCost["group:"+fc.Group] = next * milicreditsPerCredit
			}
			c.WaterfallGroupID, c.WaterfallGroup = strp(fc.Group), g
			c.DerivedConfig = rs
			if fc.Parent != "" {
				// A provider: a processor with its own action price.
				c.ParentColumnID = strp(fc.Parent)
				next *= 2
				act := "act-" + fc.ID
				c.ColumnType, c.ActionID, c.DerivedConfig, c.ProcessorConfig = "processor", strp(act), nil, rs
				actions[act] = &models.ActionRegistry{ID: act, PricingConfig: models.JSONBRaw(fmt.Sprintf(`{"credits":{"basic":%d}}`, next))}
				unitCost["column:"+fc.ID] = next * milicreditsPerCredit
			}
		case fc.Type == "derived" && fc.Parent == "":
			next *= 2
			act := "act-" + fc.ID
			c.ColumnType, c.ActionID = "processor", strp(act)
			actions[act] = &models.ActionRegistry{ID: act, PricingConfig: models.JSONBRaw(fmt.Sprintf(`{"credits":{"basic":%d}}`, next))}
			unitCost["column:"+fc.ID] = next * milicreditsPerCredit // pricing config is in credits
			c.ProcessorConfig = rs
		case fc.Type == "derived":
			c.ParentColumnID = strp(fc.Parent)
			c.DerivedConfig = rs
		case fc.Type == "datasource":
			c.DatasourceConfig = rs
		}
		table.Columns = append(table.Columns, c)
	}
	return table, actions, unitCost
}

// runPlanFixturePrice is what pricing the given columns must cost: a waterfall group once when
// its parent runs the group (groupRuns), otherwise each provider at its own price and the
// parent at nothing; each processor's action; nothing for static, datasource and child
// columns.
func runPlanFixturePrice(table *models.TableInstance, unitCost map[string]int, ids []string, groupRuns func(parentID string) bool) int {
	seen := map[string]bool{}
	total := 0
	for _, id := range ids {
		for i := range table.Columns {
			c := &table.Columns[i]
			if c.ID != id {
				continue
			}
			unit := "column:" + c.ID
			if c.WaterfallGroupID != nil {
				parent := c.ID
				if c.ParentColumnID != nil {
					parent = *c.ParentColumnID
				}
				switch {
				case groupRuns(parent):
					unit = "group:" + *c.WaterfallGroupID
				case c.ParentColumnID == nil:
					unit = "" // a parent that only finishes a provider's run costs nothing
				}
			}
			if !seen[unit] {
				seen[unit] = true
				total += unitCost[unit]
			}
		}
	}
	return total
}

func TestRunPlan_MatchesEngineStampAndCredits(t *testing.T) {
	f := loadRunPlanFixture(t)
	update := os.Getenv("UPDATE_RUN_PLAN_FIXTURE") == "1"

	for ci := range f.Cases {
		tc := &f.Cases[ci]
		t.Run(tc.Name, func(t *testing.T) {
			table, actions, unitCost := runPlanFixtureTable(f.Tables[tc.Table])
			s := &service{repo: &policyRepo{actions: actions}, logger: quietLogger()}
			req := &requests.RunTableRequest{TargetType: requests.JobTargetType(tc.Target), ColumnIDs: tc.ColumnIDs, RunDownstream: tc.RunDownstream}
			datasourceRun := false
			for i := range table.Columns {
				if req.TargetType == requests.JobTargetTypeColumn && len(tc.ColumnIDs) > 0 && table.Columns[i].ID == tc.ColumnIDs[0] && table.Columns[i].ColumnType == "datasource" {
					datasourceRun = true
				}
			}
			var rows []string
			if !datasourceRun {
				rows = []string{"r1"}
			}

			// The payload RunTable publishes for the run (createJobBatches).
			p := s.workflowPayload("j", "u", "ws", "", table, req, tc.ColumnIDs, rows)
			got := &runPlanFixturePayload{ColumnID: p.ColumnID, ColumnIDs: p.ColumnIDs, RunDownstream: p.RunDownstream, HasRows: len(p.RowIDs) > 0}
			if update {
				tc.Payload = got
				return
			}
			require.NotNil(t, tc.Payload, "regenerate the fixture")
			assert.Equal(t, tc.Payload, got, "payload")
			require.NotNil(t, tc.Engine, "regenerate the fixture (workflow half)")

			plan := s.planRun(req, table, tc.ColumnIDs)

			// What the plan says runs is what the engine plans.
			assert.Equal(t, tc.Engine.All, plan.All, "all columns")
			if !plan.All {
				ran := append(append([]string{}, plan.Columns...), plan.FollowingUnrun...)
				sort.Strings(ran)
				assert.Equal(t, tc.Engine.Columns, ran, "planned columns")
				assert.Equal(t, tc.Engine.RunsNothing, len(plan.FollowingUnrun) > 0, "the engine runs nothing")
			}

			// The stamp on a token's run is the plan (the engine runs nothing else).
			stamp := plan.approvedColumns(table)
			if plan.All {
				assert.Len(t, stamp, len(table.Columns))
			} else {
				want := append([]string{}, plan.Columns...)
				sort.Strings(want)
				assert.Equal(t, want, stamp, "stamp")
			}

			// The account check and the RichAPI gate look at the same columns.
			assert.Equal(t, plan.checkedColumns(), func() []string {
				if plan.All {
					return nil
				}
				return plan.Columns
			}())

			// Credits are the price of the planned columns. A datasource column run that goes
			// downstream executes nothing at all, not even the datasource; with runDownstream
			// requested it is still priced for the later columns (as on the release branch: an
			// over-reservation, never less).
			priced := plan.Columns
			if plan.All {
				priced = nil
				for i := range table.Columns {
					priced = append(priced, table.Columns[i].ID)
				}
			}
			if len(plan.FollowingUnrun) > 0 && req.RunDownstream {
				priced = append(append([]string{}, priced...), plan.FollowingUnrun...)
			}
			// A waterfall group is priced at its estimate when its parent runs it: the run covers
			// every column, names the parent in a multi-column run, or starts at it. A run going
			// downstream is priced as a set (calculateCreditsForColumns, as on the release
			// branch), where any member of a group costs the group estimate once.
			groupRuns := func(parentID string) bool {
				switch {
				case plan.All, plan.pricesDownstream(req, tc.ColumnIDs, datasourceRun):
					return true
				case isMultiColumnRun(req):
					return slices.Contains(tc.ColumnIDs, parentID)
				default:
					return len(tc.ColumnIDs) > 0 && tc.ColumnIDs[0] == parentID
				}
			}
			want := runPlanFixturePrice(table, unitCost, priced, groupRuns)
			credits, err := s.runCredits(context.Background(), table, "ws", req, tc.ColumnIDs, 1, datasourceRun)
			require.NoError(t, err)
			assert.Equal(t, want, credits, "credits")
			if !datasourceRun {
				perRow, err := s.calculateCreditsPerRow(context.Background(), table, req, tc.ColumnIDs)
				require.NoError(t, err)
				assert.Equal(t, want, perRow, "credits per row")
			}
		})
	}

	if update {
		raw, err := json.MarshalIndent(f, "", " ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(runPlanFixture, append(raw, '\n'), 0o644))
	}
}

// A session's run payload is byte-for-byte what createJobBatches built before the personal
// access token merge. testdata/session_payloads_fd04e8fb.json holds the payloads the code of
// commit fd04e8fb built (buildPayload plus the multi-column fields), for every fixture case
// and for rows / no rows, onlyEmpty, a failed-only retry and a scheduled run; the rest of
// createJobBatches is unchanged since that commit apart from the failure cleanup context.
func TestWorkflowPayload_SessionMatchesPreMergeGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/session_payloads_fd04e8fb.json")
	require.NoError(t, err)
	var golden map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &golden))
	delete(golden, "_comment")

	f := loadRunPlanFixture(t)
	s := &service{logger: quietLogger()}
	checked := 0
	for _, tc := range f.Cases {
		table, _, _ := runPlanFixtureTable(f.Tables[tc.Table])
		for _, rows := range [][]string{nil, {"r1", "r2"}} {
			for _, onlyEmpty := range []bool{false, true} {
				for _, statusIn := range [][]string{nil, {"failed"}} {
					for _, sched := range []*string{nil, strp("sj-1")} {
						key := fmt.Sprintf("%s|rows=%d|onlyEmpty=%t|failed=%t|scheduled=%t", tc.Name, len(rows), onlyEmpty, statusIn != nil, sched != nil)
						want, ok := golden[key]
						if !ok {
							continue // a fixture case added after the golden was taken
						}
						req := &requests.RunTableRequest{TargetType: requests.JobTargetType(tc.Target), ColumnIDs: tc.ColumnIDs,
							RunDownstream: tc.RunDownstream, OrganizationID: "org", ScheduledJobID: sched, OnlyEmpty: onlyEmpty, StatusIn: statusIn}
						p := s.workflowPayload("j", "u", "ws", "pro", table, req, tc.ColumnIDs, rows)
						p.Timestamp = ""
						got, err := json.Marshal(p)
						require.NoError(t, err)
						assert.Equal(t, string(want), string(got), key)
						checked++
					}
				}
			}
		}
	}
	assert.Equal(t, len(golden), checked, "every golden payload was compared")
}
