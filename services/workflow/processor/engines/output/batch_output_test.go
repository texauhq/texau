package output

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
)

func TestExecuteChunkedSheetsAppend_AndPartialFailure(t *testing.T) {
	var callNum atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := callNum.Add(1)
		var payload map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		values, ok := payload["values"].([]any)
		require.True(t, ok)
		require.LessOrEqual(t, len(values), 2)

		if n == 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"updates":{"updatedRows":` + string(rune('0'+len(values))) + `}}`))
	}))
	defer srv.Close()

	rows := [][]any{
		{"a@example.com", "=1+1"},
		{"b@example.com", "ok"},
		{"c@example.com", "ok"},
		{"d@example.com", "ok"},
		{"e@example.com", "ok"},
	}

	summary, err := ExecuteChunkedHTTPBatch(context.Background(), srv.Client(), http.MethodPost, srv.URL, nil, rows, "values", engines.ChunkConfig{
		MaxItemsPerChunk: 2,
		MaxBytesPerChunk: 1024 * 1024,
	})
	require.NoError(t, err)
	require.NotNil(t, summary)
	assert.Equal(t, 3, summary.TotalChunks)
	assert.Equal(t, 2, summary.SucceededChunks)
	assert.Equal(t, 1, summary.FailedChunks)
	assert.True(t, summary.PartialFailure)
	assert.Equal(t, 3, summary.SucceededItems)
	assert.Equal(t, 2, summary.FailedItems)
}

func TestExecuteChunkedApifyPush_ArrayBody(t *testing.T) {
	var chunkSizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&items))
		chunkSizes = append(chunkSizes, len(items))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	items := []any{
		map[string]any{"url": "https://a.com"},
		map[string]any{"url": "https://b.com"},
		map[string]any{"url": "https://c.com"},
	}

	summary, err := ExecuteChunkedHTTPBatch(context.Background(), srv.Client(), http.MethodPost, srv.URL, nil, items, "", engines.ChunkConfig{
		MaxItemsPerChunk: 2,
		MaxBytesPerChunk: 1024 * 1024,
	})
	require.NoError(t, err)
	assert.Equal(t, []int{2, 1}, chunkSizes)
	assert.Equal(t, 2, summary.SucceededChunks)
	assert.False(t, summary.PartialFailure)
}
