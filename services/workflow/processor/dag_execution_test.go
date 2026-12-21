package workflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func strPtrDAG(s string) *string { return &s }

func TestDAGExecution_TopologicalOrderBeatsColumnOrder(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("GetTableInstance", mock.Anything, "tbl-1").Return(nil, "ws-1", nil)
	executor := createTestExecutor(mockData)

	// colB has ColumnOrder 1, but depends on colC which has ColumnOrder 2.
	cols := []*entities.TableColumn{
		{
			ID:          "colA",
			ColumnType:  "static",
			ColumnOrder: 0,
		},
		{
			ID:              "colB",
			ColumnType:      "processor",
			ColumnOrder:     1,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"depends_on":["colC"]}}`),
		},
		{
			ID:              "colC",
			ColumnType:      "processor",
			ColumnOrder:     2,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"depends_on":["colA"]}}`),
		},
	}

	jobCache := executor.getOrCreateJobCache(context.Background(), "job-topo", "tbl-1", cols)
	require.NotNil(t, jobCache)
	assert.Equal(t, []string{"colA", "colC", "colB"}, jobCache.ColumnSequence)
}

func TestDAGExecution_LegacyCycleBreaksGracefullyByColumnOrder(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("GetTableInstance", mock.Anything, "tbl-cycle").Return(nil, "ws-1", nil)
	executor := createTestExecutor(mockData)

	// Legacy DB cycle: colA (order 1) <-> colB (order 2), plus colC (order 3) depending on colB.
	cols := []*entities.TableColumn{
		{
			ID:          "col0",
			ColumnType:  "static",
			ColumnOrder: 0,
		},
		{
			ID:            "colA",
			ColumnType:    "derived",
			ColumnOrder:   1,
			DerivedConfig: strPtrDAG(`{"formula":"{{colB}}","run_settings":{"depends_on":["colB"]}}`),
		},
		{
			ID:            "colB",
			ColumnType:    "derived",
			ColumnOrder:   2,
			DerivedConfig: strPtrDAG(`{"formula":"{{colA}}","run_settings":{"depends_on":["colA"]}}`),
		},
		{
			ID:              "colC",
			ColumnType:      "processor",
			ColumnOrder:     3,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"depends_on":["colB"]}}`),
		},
	}

	jobCache := executor.getOrCreateJobCache(context.Background(), "job-cycle", "tbl-cycle", cols)
	require.NotNil(t, jobCache)
	assert.Equal(t, []string{"col0", "colA", "colB", "colC"}, jobCache.ColumnSequence)

	// Verify tiebreaker uses ColumnOrder even when input slice order is reversed (colB at order 1 < colA at order 2).
	reversedCols := []*entities.TableColumn{
		{
			ID:              "colC",
			ColumnType:      "processor",
			ColumnOrder:     3,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"depends_on":["colB"]}}`),
		},
		{
			ID:            "colA",
			ColumnType:    "derived",
			ColumnOrder:   2,
			DerivedConfig: strPtrDAG(`{"formula":"{{colB}}","run_settings":{"depends_on":["colB"]}}`),
		},
		{
			ID:            "colB",
			ColumnType:    "derived",
			ColumnOrder:   1,
			DerivedConfig: strPtrDAG(`{"formula":"{{colA}}","run_settings":{"depends_on":["colA"]}}`),
		},
		{
			ID:          "col0",
			ColumnType:  "static",
			ColumnOrder: 0,
		},
	}
	reversedCache := executor.getOrCreateJobCache(context.Background(), "job-cycle-rev", "tbl-cycle", reversedCols)
	require.NotNil(t, reversedCache)
	assert.Equal(t, []string{"col0", "colB", "colA", "colC"}, reversedCache.ColumnSequence)
}

func buildCascadeTestJobCache(t *testing.T) (*WorkflowExecutor, *entities.JobCache) {
	t.Helper()
	mockData := new(MockDataManager)
	mockData.mock.On("GetTableInstance", mock.Anything, "tbl-cascade").Return(nil, "ws-1", nil)
	executor := createTestExecutor(mockData)

	cols := []*entities.TableColumn{
		{
			ID:              "colA",
			ColumnType:      "processor",
			ColumnOrder:     0,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"auto_trigger":true,"depends_on":[]}}`),
		},
		{
			ID:              "colB",
			ColumnType:      "processor",
			ColumnOrder:     1,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"auto_trigger":false,"depends_on":["colA"]}}`),
		},
		{
			ID:              "colC",
			ColumnType:      "processor",
			ColumnOrder:     2,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"auto_trigger":true,"depends_on":["colA"]}}`),
		},
		{
			ID:              "colD",
			ColumnType:      "processor",
			ColumnOrder:     3,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"auto_trigger":true,"depends_on":["colC"]}}`),
		},
		{
			ID:            "colE",
			ColumnType:    "derived",
			ColumnOrder:   4,
			DerivedConfig: strPtrDAG(`{"formula":"{{colA}}","run_settings":{"auto_trigger":false,"depends_on":["colA"]}}`),
		},
		{
			ID:              "colF",
			ColumnType:      "processor",
			ColumnOrder:     5,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"auto_trigger":true,"depends_on":["colE"]}}`),
		},
		{
			ID:            "colG",
			ColumnType:    "derived",
			ColumnOrder:   6,
			DerivedConfig: strPtrDAG(`{"formula":"{{colA}}","run_settings":{"auto_trigger":false,"depends_on":["colA"]}}`),
		},
		{
			ID:              "colH",
			ColumnType:      "processor",
			ColumnOrder:     7,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"auto_trigger":false,"depends_on":["colG"]}}`),
		},
		{
			ID:              "colX",
			ColumnType:      "processor",
			ColumnOrder:     8,
			ProcessorConfig: strPtrDAG(`{"run_settings":{"auto_trigger":true,"depends_on":[]}}`),
		},
	}

	jobCache := executor.getOrCreateJobCache(context.Background(), "job-cascade", "tbl-cascade", cols)
	return executor, jobCache
}

func TestDAGExecution_AutoTriggerCascadesOnlyToAutoTriggerDescendantsAndFeedingDerived(t *testing.T) {
	executor, jobCache := buildCascadeTestJobCache(t)

	// Single-column auto_trigger cascade (runDownstream=false):
	// Must run colA, auto_trigger descendants colC -> colD, and pure derived colE feeding auto_trigger colF.
	// Must NOT run colB (auto_trigger=false), colG/colH (colG feeds non-auto_trigger colH), or independent colX.
	ordered, upstream := executor.filterColumnsByDependencies(context.Background(), "colA", jobCache, false)
	assert.Equal(t, []string{"colA", "colC", "colD", "colE", "colF"}, ordered)
	assert.Empty(t, upstream)
}

func TestDAGExecution_ExplicitRunDownstreamRunsAllTransitiveDescendantsOnly(t *testing.T) {
	executor, jobCache := buildCascadeTestJobCache(t)

	// Explicit runDownstream=true:
	// Must run all transitive descendants of colA (including auto_trigger=false colB, colG, colH),
	// and MUST exclude independent non-descendant colX.
	ordered, upstream := executor.filterColumnsByDependencies(context.Background(), "colA", jobCache, true)
	assert.Equal(t, []string{"colA", "colB", "colC", "colD", "colE", "colF", "colG", "colH"}, ordered)
	assert.Empty(t, upstream)
}
