package datasource

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteChunkedApifyDatasetRead_BoundsAndPartialFailure(t *testing.T) {
	calls := make([][2]int, 0)
	res, err := ExecuteChunkedApifyDatasetRead(context.Background(), 5, 2, 1024*1024, func(_ context.Context, offset, limit int) ([]map[string]any, error) {
		calls = append(calls, [2]int{offset, limit})
		if offset == 2 {
			return nil, errors.New("apify chunk 2 timeout")
		}
		if offset == 4 {
			return []map[string]any{{"id": 5}}, nil
		}
		return []map[string]any{{"id": offset + 1}, {"id": offset + 2}}, nil
	})

	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, [][2]int{{0, 2}, {2, 2}, {4, 1}}, calls)
	assert.True(t, res.PartialFailure)
	assert.Len(t, res.Items, 3)
	assert.Equal(t, 2, res.SucceededChunks)
	assert.Equal(t, 1, res.FailedChunks)
	assert.Len(t, res.Errors, 1)

	// Byte-bounded stop prevents unbounded memory buffering
	_, byteErr := ExecuteChunkedApifyDatasetRead(context.Background(), 10, 2, 50, func(_ context.Context, offset, _ int) ([]map[string]any, error) {
		return []map[string]any{{"id": offset, "data": strings.Repeat("x", 80)}}, nil
	})
	require.ErrorIs(t, byteErr, ErrApifyBatchBytesExceeded)

	// Nil callback rejected cleanly
	_, nilErr := ExecuteChunkedApifyDatasetRead(context.Background(), 5, 2, 1024, nil)
	require.Error(t, nilErr)
}
