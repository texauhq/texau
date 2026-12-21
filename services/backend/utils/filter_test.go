package utils

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestEvaluateCondition_Failed(t *testing.T) {
	cond := FilterCondition{ColumnID: "c1", Operator: ConditionOpFailed}
	failed := map[string]*models.CellData{"c1": {ProcessingStatus: "failed"}}
	done := map[string]*models.CellData{"c1": {ProcessingStatus: "completed"}}

	require.True(t, EvaluateCondition(context.Background(), cond, failed, nil))
	require.False(t, EvaluateCondition(context.Background(), cond, done, nil))
	require.False(t, EvaluateCondition(context.Background(), cond, map[string]*models.CellData{}, nil))
}
