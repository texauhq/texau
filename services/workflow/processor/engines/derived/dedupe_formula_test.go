package derived

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type derivedHygieneDM struct {
	utils.DataManagerInterface
	suppressed map[string]bool
	rank       int
	lastGroup  string
	lastSort   string
	lastOrder  string
}

func (d *derivedHygieneDM) IsSuppressed(_ context.Context, _, kind, value string) (bool, error) {
	return d.suppressed[kind+":"+value], nil
}

func (d *derivedHygieneDM) RankByGroup(_ context.Context, _, groupColID, groupVal, sortColID, sortVal, _, order string) (int, error) {
	d.lastGroup = groupColID + "=" + groupVal
	d.lastSort = sortColID + "=" + sortVal
	d.lastOrder = order
	return d.rank, nil
}

func TestFormulaEvaluator_RankByGroupAndIsSuppressed_FailClosedWithoutDeps(t *testing.T) {
	fe := NewFormulaEvaluator(map[string]any{"col-email": "a@example.com", "col-score": 10})

	_, err := fe.Evaluate(`IS_SUPPRESSED({{col-email}})`)
	require.Error(t, err, "IS_SUPPRESSED must fail closed when suppressionChecker is nil")

	_, err = fe.Evaluate(`RANK_BY_GROUP({{col-email}}, {{col-score}}, "desc")`)
	require.Error(t, err, "RANK_BY_GROUP must fail closed when groupRankLookup is nil")
}

func TestDerivedEngine_WiresSuppressionCheckerAndGroupRankProvider(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	eng := NewEngine(nil, nil, logger)
	dm := &derivedHygieneDM{
		suppressed: map[string]bool{"email:blocked@example.com": true},
		rank:       2,
	}

	resSup, err := eng.Execute(context.Background(), &utils.ExecutionRequest{
		WorkspaceID: "ws-1",
		TableID:     "tbl-1",
		RowId:       "row-1",
		DataManager: dm,
		Node: &entities.Node{
			ID:           "col-out",
			ColumnConfig: &entities.ColumnConfig{Formula: `IS_SUPPRESSED({{col-email}}, "email")`},
		},
		CellData: map[string]*entities.CellData{
			"col-email": {Value: "blocked@example.com"},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, entities.CellStatusCompleted, resSup.Status)
	assert.Equal(t, true, resSup.Value)

	resRank, err := eng.Execute(context.Background(), &utils.ExecutionRequest{
		WorkspaceID: "ws-1",
		TableID:     "tbl-1",
		RowId:       "row-1",
		DataManager: dm,
		Node: &entities.Node{
			ID:           "col-rank",
			ColumnConfig: &entities.ColumnConfig{Formula: `RANK_BY_GROUP({{col-email}}, {{col-score}}, "desc")`},
		},
		CellData: map[string]*entities.CellData{
			"col-email": {Value: "blocked@example.com"},
			"col-score": {Value: 95},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, entities.CellStatusCompleted, resRank.Status)
	assert.Equal(t, 2, resRank.Value)
	assert.Equal(t, "col-email=blocked@example.com", dm.lastGroup)
	assert.Equal(t, "col-score=95", dm.lastSort)
	assert.Equal(t, "desc", dm.lastOrder)
}
