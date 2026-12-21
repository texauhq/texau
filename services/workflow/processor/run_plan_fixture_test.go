package workflow

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// The run plan cases are shared with the backend (services/backend/services/
// run_plan_fixture_test.go), which records the payload RunTable publishes for each run and
// checks that its run plan (what it checks, stamps on a token's run and prices) equals the
// columns recorded here: the columns this service plans for that payload (executor.go, step
// 2a), plus the waterfall parent a planned provider completes (markProviderExecutedAndCheckParent).
// runs_nothing marks a payload whose job has no rows to run (a datasource column run that
// goes downstream). Regenerate with UPDATE_RUN_PLAN_FIXTURE=1 after the backend half.
const runPlanFixture = "testdata/run_plan_cases.json"

func TestRunPlanFixture_EngineColumns(t *testing.T) {
	raw, err := os.ReadFile(runPlanFixture)
	require.NoError(t, err)
	var f map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &f))
	var typed struct {
		Tables map[string][]struct {
			ID          string `json:"id"`
			Type        string `json:"type"`
			Order       int    `json:"order"`
			Group       string `json:"group"`
			Parent      string `json:"parent"`
			AutoTrigger bool   `json:"auto_trigger"`
		} `json:"tables"`
		Cases []struct {
			Name    string `json:"name"`
			Table   string `json:"table"`
			Payload *struct {
				ColumnID      *string  `json:"column_id"`
				ColumnIDs     []string `json:"column_ids"`
				RunDownstream bool     `json:"run_downstream"`
				HasRows       bool     `json:"has_rows"`
			} `json:"payload"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &typed))
	update := os.Getenv("UPDATE_RUN_PLAN_FIXTURE") == "1"
	cases, _ := f["cases"].([]interface{})
	require.Len(t, cases, len(typed.Cases))

	for i, tc := range typed.Cases {
		require.NotNil(t, tc.Payload, "%s: the backend half has not been recorded", tc.Name)
		mockData := new(MockDataManager)
		mockData.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "ws", nil)
		executor := createTestExecutor(mockData)

		// Columns as the repository loads them (columnOrder ASC) and getOrCreateJobCache
		// prepares them.
		fixtureCols := typed.Tables[tc.Table]
		sort.SliceStable(fixtureCols, func(a, b int) bool { return fixtureCols[a].Order < fixtureCols[b].Order })
		var cols []*entities.TableColumn
		for _, fc := range fixtureCols {
			c := &entities.TableColumn{ID: fc.ID, TableInstanceID: "tbl", ColumnType: fc.Type}
			if fc.Group != "" {
				g := fc.Group
				c.WaterfallGroupID = &g
			}
			if fc.Parent != "" {
				p := fc.Parent
				c.ParentColumnID = &p
			}
			if fc.AutoTrigger {
				cfg := `{"run_settings":{"auto_trigger":true}}`
				switch fc.Type {
				case "datasource":
					c.DatasourceConfig = &cfg
				case "derived":
					c.DerivedConfig = &cfg
				default:
					c.ProcessorConfig = &cfg
				}
			}
			cols = append(cols, c)
		}
		jobCache := executor.getOrCreateJobCache(context.Background(), "job-"+tc.Name, "tbl", cols)
		payload := &entities.EventPayload{ColumnID: tc.Payload.ColumnID, ColumnIDs: tc.Payload.ColumnIDs, RunDownstream: tc.Payload.RunDownstream}
		if tc.Payload.HasRows {
			payload.RowIDs = []string{"r1"}
		}

		// executor.go step 2a.
		engine := map[string]interface{}{"all": false, "runs_nothing": false}
		var seq []string
		switch {
		case payload.IsMultiColumnExecution():
			seq = selectColumnSequence(jobCache, payload.ColumnIDs)
		case payload.ColumnID != nil:
			seq, _ = executor.filterColumnsByDependencies(context.Background(), *payload.ColumnID, jobCache, payload.RunDownstream)
		default:
			engine["all"] = true
		}
		if engine["all"] == false {
			datasourceOnce := len(seq) == 1 && payload.IsColumnLevelExecution() && jobCache.Columns[seq[0]].ColumnType == "datasource"
			engine["runs_nothing"] = len(payload.RowIDs) == 0 && !datasourceOnce
			planned := map[string]bool{}
			for _, id := range seq {
				planned[id] = true
				if c := jobCache.Columns[id]; c.IsWaterfallProvider() {
					if parent := jobCache.Columns[*c.ParentColumnID]; parent != nil && parent.IsWaterfallParent() {
						planned[parent.ID] = true
					}
				}
			}
			out := []string{}
			for id := range planned {
				out = append(out, id)
			}
			sort.Strings(out)
			engine["columns"] = out
		}

		entry := cases[i].(map[string]interface{})
		if update {
			entry["engine"] = engine
			continue
		}
		recorded, ok := entry["engine"].(map[string]interface{})
		require.True(t, ok, "%s: regenerate the fixture", tc.Name)
		want, _ := json.Marshal(recorded)
		got, _ := json.Marshal(engine)
		assert.JSONEq(t, string(want), string(got), tc.Name)
	}

	if update {
		out, err := json.MarshalIndent(f, "", " ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(runPlanFixture, append(out, '\n'), 0o644))
	}
}
