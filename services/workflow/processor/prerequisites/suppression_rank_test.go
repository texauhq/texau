package prerequisites

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvaluator_SuppressionAndRankFunctions(t *testing.T) {
	e := NewEvaluator()
	data := map[string]any{"email": "blocked@example.com", "domain": "example.com", "score": 100}

	// Fail closed when hooks are unset.
	_, err := e.EvaluateCondition(`IS_SUPPRESSED({{email}}) == false`, data)
	require.Error(t, err)
	_, err = e.EvaluateCondition(`RANK_BY_GROUP({{domain}}, {{score}}, "desc") == 1`, data)
	require.Error(t, err)

	e.SetSuppressionChecker("ws-1", func(_ context.Context, _, _, val string) (bool, error) {
		return val == "blocked@example.com", nil
	})
	e.SetGroupRankLookup(func(_ context.Context, groupCol, groupVal, sortCol, _, order string) (int, error) {
		assert.Equal(t, "domain", groupCol)
		assert.Equal(t, "example.com", groupVal)
		assert.Equal(t, "score", sortCol)
		assert.Equal(t, "desc", order)
		return 1, nil
	})

	ok, err := e.EvaluateCondition(`!IS_SUPPRESSED({{email}})`, data)
	require.NoError(t, err)
	assert.False(t, ok)

	ok, err = e.EvaluateCondition(`RANK_BY_GROUP({{domain}}, {{score}}, "desc") == 1`, data)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestEvaluator_WithOptionsCompoundAndValidate(t *testing.T) {
	shared := NewEvaluator()
	opts := &EvaluateOptions{
		WorkspaceID: "ws-2",
		SuppressionChecker: func(_ context.Context, wsID, kind, val string) (bool, error) {
			assert.Equal(t, "ws-2", wsID)
			return val == "blocked@example.com" || val == "a,b@x.com", nil
		},
		GroupRankLookup: func(_ context.Context, _, _, _, _, _ string) (int, error) {
			return 1, nil
		},
	}

	data := map[string]any{"email": "ok@example.com", "domain": "example.com", "score": 50}
	ok, err := shared.EvaluateConditionWithOptions(context.Background(), `!IS_SUPPRESSED({{email}}) && {{email}} != null`, data, opts)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = shared.EvaluateConditionWithOptions(context.Background(), `RANK_BY_GROUP({{domain}}, {{score}}, "desc") == 1 && {{email}} != ""`, data, opts)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = shared.EvaluateConditionWithOptions(context.Background(), `! IS_SUPPRESSED("a,b@x.com", "email")`, data, opts)
	require.NoError(t, err)
	assert.False(t, ok)

	ok, err = shared.EvaluateConditionWithOptions(context.Background(), `!(IS_SUPPRESSED({{email}})) && {{email}} != null`, data, opts)
	require.NoError(t, err)
	assert.True(t, ok)

	// Shared singleton remains unmutated.
	_, err = shared.EvaluateCondition(`IS_SUPPRESSED({{email}})`, data)
	require.Error(t, err)

	// ValidateCondition recognizes IS_SUPPRESSED and RANK_BY_GROUP without needing runtime hooks.
	require.NoError(t, shared.ValidateCondition(`!IS_SUPPRESSED({{email}}) && {{email}} != null`))
	require.NoError(t, shared.ValidateCondition(`RANK_BY_GROUP({{domain}}, {{score}}, "desc") == 1 && {{email}} != ""`))
	require.Error(t, shared.ValidateCondition(`RANK_BY_GROUP({{domain}}) == 1`))

	// Numeric ordering on RANK_BY_GROUP (standalone and compound).
	ok, err = shared.EvaluateConditionWithOptions(context.Background(), `RANK_BY_GROUP({{domain}}, {{score}}, "desc") <= 2`, data, opts)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = shared.EvaluateConditionWithOptions(context.Background(), `RANK_BY_GROUP({{domain}}, {{score}}, "desc") <= 3 && !IS_SUPPRESSED({{email}})`, data, opts)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = shared.EvaluateConditionWithOptions(context.Background(), `RANK_BY_GROUP({{domain}}, {{score}}, "desc") > 2`, data, opts)
	require.NoError(t, err)
	assert.False(t, ok)
}
