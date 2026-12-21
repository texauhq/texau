package workflow

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestSelectColumnSequence_KeepsTableOrderAndProviders(t *testing.T) {
	group, parent := "g1", "wf"
	cache := &entities.JobCache{
		ColumnSequence: []string{"src", "a", "wf", "wf-p1", "b", "c"},
		Columns: map[string]*entities.TableColumn{
			"src":   {ID: "src", ColumnType: "static"},
			"a":     {ID: "a", ColumnType: "processor"},
			"wf":    {ID: "wf", ColumnType: "derived", WaterfallGroupID: &group},
			"wf-p1": {ID: "wf-p1", ColumnType: "processor", WaterfallGroupID: &group, ParentColumnID: &parent},
			"b":     {ID: "b", ColumnType: "processor"},
			"c":     {ID: "c", ColumnType: "derived"},
		},
	}
	// The request order does not matter; table order does.
	require.Equal(t, []string{"a", "wf", "wf-p1", "c"}, selectColumnSequence(cache, []string{"c", "wf", "a"}))
}

func TestCellFilterSkips(t *testing.T) {
	group, parent := "g1", "wf"
	col := &entities.TableColumn{ID: "a", ColumnType: "processor"}
	provider := &entities.TableColumn{ID: "p", ColumnType: "processor", WaterfallGroupID: &group, ParentColumnID: &parent}
	empty := &entities.EventPayload{JobId: "job1", ColumnIDs: []string{"a", "b"}, OnlyEmpty: true}
	failed := &entities.EventPayload{JobId: "job1", ColumnIDs: []string{"a", "b"}, FailedOnly: true}
	cells := func(c *entities.CellData) map[string]*entities.CellData {
		return map[string]*entities.CellData{"a": c, "wf": c}
	}

	require.False(t, cellFilterSkips(empty, col, nil), "missing cell is empty")
	require.True(t, cellFilterSkips(empty, col, cells(&entities.CellData{ProcessingStatus: "completed", Value: "x"})))
	require.False(t, cellFilterSkips(empty, col, cells(&entities.CellData{ProcessingStatus: "completed", Value: ""})))
	require.False(t, cellFilterSkips(empty, col, cells(&entities.CellData{ProcessingStatus: "queued", JobID: "job1", Value: "old"})))
	require.True(t, cellFilterSkips(empty, col, cells(&entities.CellData{ProcessingStatus: "queued", JobID: "other"})))
	require.True(t, cellFilterSkips(empty, col, cells(&entities.CellData{ProcessingStatus: "processing"})))
	require.False(t, cellFilterSkips(empty, col, cells(&entities.CellData{ProcessingStatus: "not_found"})))

	require.False(t, cellFilterSkips(failed, col, cells(&entities.CellData{ProcessingStatus: "failed"})))
	require.True(t, cellFilterSkips(failed, col, nil))
	require.True(t, cellFilterSkips(failed, col, cells(&entities.CellData{ProcessingStatus: "completed", Value: "x"})))

	// A provider follows its parent's cell.
	require.True(t, cellFilterSkips(empty, provider, map[string]*entities.CellData{"wf": {ProcessingStatus: "completed", Value: "x"}}))

	// No filter, or a one-column run: nothing is skipped here.
	require.False(t, cellFilterSkips(&entities.EventPayload{ColumnIDs: []string{"a", "b"}}, col, cells(&entities.CellData{Value: "x"})))
	require.False(t, cellFilterSkips(&entities.EventPayload{ColumnIDs: []string{"a"}, OnlyEmpty: true}, col, cells(&entities.CellData{Value: "x"})))
}
