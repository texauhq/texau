package mcpbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

func autoCol(id, columnType string, order int, rs map[string]any) responses.ColumnResponse {
	col := responses.ColumnResponse{ID: id, DisplayName: id, ColumnType: columnType, ColumnOrder: order}
	if rs != nil {
		switch columnType {
		case "derived":
			col.DerivedConfig = map[string]any{"run_settings": rs}
		case "out":
			col.OutConfig = map[string]any{"run_settings": rs}
		default:
			col.ProcessorConfig = map[string]any{"run_settings": rs}
		}
	}
	return col
}

func TestAutoRunPlan(t *testing.T) {
	input := autoCol("input", "static", 0, nil)
	other := autoCol("other", "static", 1, nil)
	enrich := autoCol("enrich", "processor", 2, map[string]any{"auto_trigger": true, "depends_on": []any{"input"}})
	manual := autoCol("manual", "processor", 3, map[string]any{"auto_trigger": false, "depends_on": []any{"other"}})
	hook := autoCol("hook", "processor", 4, nil)
	hook.ProcessorConfig = map[string]any{"http_endpoint": map[string]any{"url": "https://x"}}
	cols := []responses.ColumnResponse{input, other, enrich, manual, hook}

	t.Run("edit of a depends_on column starts the auto-trigger column and only auto_trigger descendants", func(t *testing.T) {
		plan := autoRunPlan(cols, []string{"input"})
		require.True(t, plan.any())
		require.Len(t, plan.triggers, 1)
		assert.Equal(t, "enrich", plan.triggers[0].ID)
		ids := []string{}
		for _, c := range plan.runs {
			ids = append(ids, c.ID)
		}
		// manual (auto_trigger=false, depends_on other) and hook (unconnected) must NOT run.
		assert.Equal(t, []string{"enrich"}, ids)
		err := guardAutoRunColumns(t.Context(), newColumnGuard(Config{}, nil, ""), plan)
		var te *ToolError
		require.ErrorAs(t, err, &te)
		// enrich has no prompt or action: the guard cannot tell what it does and refuses first.
		assert.Equal(t, "http_column_refused", te.Code)
		assert.Contains(t, te.Message, "enrich")

		// A descendant with auto_trigger=true depending on enrich IS included in the auto-run cascade.
		autoHook := autoCol("auto-hook", "processor", 5, map[string]any{"auto_trigger": true, "depends_on": []any{"enrich"}})
		autoHook.ProcessorConfig["http_endpoint"] = map[string]any{"url": "https://x"}
		planWithDesc := autoRunPlan(append(cols, autoHook), []string{"input"})
		descIDs := make([]string, 0, len(planWithDesc.runs))
		for _, c := range planWithDesc.runs {
			descIDs = append(descIDs, c.ID)
		}
		assert.Equal(t, []string{"enrich", "auto-hook"}, descIDs)

		// Sibling auto_trigger columns depending on the same edited column must ALL trigger.
		sibling := autoCol("sibling", "processor", 6, map[string]any{"auto_trigger": true, "depends_on": []any{"input"}})
		siblingPlan := autoRunPlan(append(cols, sibling), []string{"input"})
		trigIDs := make([]string, 0, len(siblingPlan.triggers))
		for _, c := range siblingPlan.triggers {
			trigIDs = append(trigIDs, c.ID)
		}
		assert.ElementsMatch(t, []string{"enrich", "sibling"}, trigIDs)
	})

	t.Run("edit of a column nothing auto-triggers on starts nothing", func(t *testing.T) {
		plan := autoRunPlan(cols, []string{"other"})
		assert.False(t, plan.any())
		assert.NoError(t, guardAutoRunColumns(t.Context(), newColumnGuard(Config{}, nil, ""), plan))
	})

	t.Run("trigger_columns and the column itself also trigger", func(t *testing.T) {
		tc := autoCol("tc", "derived", 5, map[string]any{"auto_trigger": true, "trigger_columns": []any{"OTHER"}})
		plan := autoRunPlan(append(cols, tc), []string{"other"})
		require.Len(t, plan.triggers, 1)
		assert.Equal(t, "tc", plan.triggers[0].ID)

		self := autoCol("self", "out", 6, map[string]any{"auto_trigger": true})
		assert.True(t, autoRunPlan([]responses.ColumnResponse{self}, []string{"self"}).any())
	})

	t.Run("sibling triggers are ordered by ColumnOrder and datasource columns never trigger", func(t *testing.T) {
		a := autoCol("a", "processor", 9, map[string]any{"auto_trigger": true, "depends_on": []any{"input"}})
		b := autoCol("b", "processor", 8, map[string]any{"auto_trigger": true, "depends_on": []any{"input"}})
		ds := autoCol("ds", "datasource", 1, map[string]any{"auto_trigger": true, "depends_on": []any{"input"}})
		plan := autoRunPlan([]responses.ColumnResponse{input, a, b, ds}, []string{"input"})
		require.Len(t, plan.triggers, 2)
		assert.Equal(t, "b", plan.triggers[0].ID)
		assert.Equal(t, "a", plan.triggers[1].ID)
	})

	t.Run("run settings come from the first config that has them", func(t *testing.T) {
		col := autoCol("x", "processor", 2, map[string]any{"auto_trigger": false, "depends_on": []any{"input"}})
		col.DerivedConfig = map[string]any{"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{"input"}}}
		assert.False(t, autoRunPlan([]responses.ColumnResponse{input, col}, []string{"input"}).any())
	})
}
