package engines

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSelfHostTracksTotalsWithoutRedis(t *testing.T) {
	SetCreditStreamEnabled(true)
	require.False(t, CreditStreamEnabled())
	var total int64
	err := SendCreditMessage(context.Background(), nil, nil, CreditMessageParams{
		Action: "success", Credits: 10, CreditAccumulator: &total,
	})
	require.NoError(t, err)
	require.Equal(t, int64(10), total)
}
