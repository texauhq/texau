package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSharedKeyLimitIsPerWorkspace(t *testing.T) {
	t.Setenv("AI_SYSTEM_KEY_DAILY_LIMIT", "1")
	cache := newInMemRedis()
	ctx := context.Background()
	require.NoError(t, chargeSystemAIKey(ctx, nil, cache, "one"))
	require.Error(t, chargeSystemAIKey(ctx, nil, cache, "one"))
	require.NoError(t, chargeSystemAIKey(ctx, nil, cache, "two"))
}
