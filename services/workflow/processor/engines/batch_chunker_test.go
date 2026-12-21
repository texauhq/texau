package engines

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitItemsIntoChunks_BoundsCountAndBytes(t *testing.T) {
	items := []map[string]any{
		{"id": 1, "payload": strings.Repeat("a", 40)},
		{"id": 2, "payload": strings.Repeat("b", 40)},
		{"id": 3, "payload": strings.Repeat("c", 40)},
		{"id": 4, "payload": strings.Repeat("d", 40)},
		{"id": 5, "payload": strings.Repeat("e", 40)},
	}

	// Count-bounded: max 2 items per chunk
	chunks, err := SplitItemsIntoChunks(items, ChunkConfig{
		MaxItemsPerChunk: 2,
		MaxBytesPerChunk: 1024 * 1024,
	})
	require.NoError(t, err)
	require.Len(t, chunks, 3)
	assert.Len(t, chunks[0], 2)
	assert.Len(t, chunks[1], 2)
	assert.Len(t, chunks[2], 1)

	// Byte-bounded: each item is ~62 bytes JSON; max 140 bytes fits 2 items (with array brackets/commas)
	byteChunks, err := SplitItemsIntoChunks(items, ChunkConfig{
		MaxItemsPerChunk: 100,
		MaxBytesPerChunk: 140,
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(byteChunks), 3)
	for _, ch := range byteChunks {
		assert.LessOrEqual(t, len(ch), 2)
	}
}

func TestSplitItemsIntoChunks_RejectsOversizedSingleItem(t *testing.T) {
	items := []map[string]any{
		{"id": 1, "payload": strings.Repeat("x", 500)},
	}
	_, err := SplitItemsIntoChunks(items, ChunkConfig{
		MaxItemsPerChunk: 10,
		MaxBytesPerChunk: 100,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrBatchItemExceedsMaxBytes)
}

func TestExecuteChunkedBatch_PartialFailureAndCancellation(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	summary, err := ExecuteChunkedBatch(context.Background(), items, ChunkConfig{
		MaxItemsPerChunk: 2,
		MaxBytesPerChunk: 1024,
	}, func(_ context.Context, chunkIdx int, chunk []int) (any, error) {
		if chunkIdx == 1 {
			return nil, errors.New("chunk 1 transient error")
		}
		return map[string]any{"count": len(chunk)}, nil
	})

	require.NoError(t, err)
	require.NotNil(t, summary)
	assert.Equal(t, 5, summary.TotalItems)
	assert.Equal(t, 3, summary.TotalChunks)
	assert.Equal(t, 2, summary.SucceededChunks)
	assert.Equal(t, 1, summary.FailedChunks)
	assert.Equal(t, 3, summary.SucceededItems)
	assert.Equal(t, 2, summary.FailedItems)
	assert.True(t, summary.PartialFailure)
	require.Len(t, summary.ChunkOutcomes, 3)
	assert.True(t, summary.ChunkOutcomes[0].Succeeded)
	assert.False(t, summary.ChunkOutcomes[1].Succeeded)
	assert.Contains(t, summary.ChunkOutcomes[1].Error, "chunk 1 transient error")
	assert.True(t, summary.ChunkOutcomes[2].Succeeded)

	// All chunks fail -> returns ErrBatchAllChunksFailed
	allFailSummary, allFailErr := ExecuteChunkedBatch(context.Background(), items, ChunkConfig{
		MaxItemsPerChunk: 2,
		MaxBytesPerChunk: 1024,
	}, func(_ context.Context, _ int, _ []int) (any, error) {
		return nil, errors.New("down")
	})
	require.ErrorIs(t, allFailErr, ErrBatchAllChunksFailed)
	assert.Equal(t, 3, allFailSummary.FailedChunks)

	// Context cancellation stops remaining chunks
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, cancelErr := ExecuteChunkedBatch(ctx, items, ChunkConfig{
		MaxItemsPerChunk: 2,
		MaxBytesPerChunk: 1024,
	}, func(_ context.Context, _ int, _ []int) (any, error) {
		return nil, nil
	})
	require.ErrorIs(t, cancelErr, context.Canceled)
}

func TestParseBatchConfig_AndMaybeExecuteChunkedHTTPRequest(t *testing.T) {
	cfg := ParseBatchConfig(map[string]any{
		"batchConfig": map[string]any{
			"maxItemsPerChunk": float64(2),
			"maxBytesPerChunk": float64(4096),
		},
	}, 500, 1024*1024)
	assert.Equal(t, 2, cfg.MaxItemsPerChunk)
	assert.Equal(t, 4096, cfg.MaxBytesPerChunk)

	// SSRF guard rejects loopback URL when httpClient is nil.
	_, ssrfErr := ExecuteChunkedHTTPBatch(context.Background(), nil, http.MethodPost, "http://127.0.0.1:8080/hook", nil, []int{1, 2}, "", cfg)
	require.Error(t, ssrfErr)
	assert.Contains(t, ssrfErr.Error(), "ssrf validation failed")

	// MaybeExecuteChunkedHTTPRequest chunks a batchConfig request exceeding maxItemsPerChunk,
	// preserves sibling fields, and merges provider response fields.
	var chunkCounts []int
	var seenDims []any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		vals := body["values"].([]any)
		chunkCounts = append(chunkCounts, len(vals))
		seenDims = append(seenDims, body["majorDimension"])
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"spreadsheetId":"sheet-123","updates":{"updatedRows":` + string(rune('0'+len(vals))) + `}}`))
	}))
	defer srv.Close()

	payload := []byte(`{"majorDimension":"ROWS","values":[["a"],["b"],["c"]]}`)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, bytes.NewReader(payload))
	require.NoError(t, err)

	handled, respBytes, execErr := MaybeExecuteChunkedHTTPRequest(context.Background(), srv.Client(), req, map[string]any{
		"batchConfig": map[string]any{"maxItemsPerChunk": 2},
	})
	require.NoError(t, execErr)
	assert.True(t, handled)
	assert.Equal(t, []int{2, 1}, chunkCounts)
	assert.Equal(t, []any{"ROWS", "ROWS"}, seenDims)
	assert.Contains(t, string(respBytes), `"spreadsheetId":"sheet-123"`)
	assert.Contains(t, string(respBytes), `"succeededChunks":2`)

	// Partial failure returns an error so credits are not charged as success.
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body["values"].([]any)) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer failSrv.Close()

	failReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, failSrv.URL, bytes.NewReader(payload))
	require.NoError(t, err)
	failHandled, _, failErr := MaybeExecuteChunkedHTTPRequest(context.Background(), failSrv.Client(), failReq, map[string]any{
		"batchConfig": map[string]any{"maxItemsPerChunk": 2},
	})
	assert.True(t, failHandled)
	require.Error(t, failErr)
	assert.Contains(t, failErr.Error(), "partial failure")
	assert.Contains(t, failErr.Error(), "succeeded chunks: [0]")
	assert.Contains(t, failErr.Error(), "failed chunks: [1")
	var bce *BatchChunkError
	require.ErrorAs(t, failErr, &bce)
	require.Len(t, bce.Summary.ChunkOutcomes, 2)
	assert.True(t, bce.Summary.ChunkOutcomes[0].Succeeded)
	assert.False(t, bce.Summary.ChunkOutcomes[1].Succeeded)

	// Rejects requests exceeding HardBatchMaxChunks (50 chunks).
	tooManyItems := make([]int, 102) // 51 chunks at maxItemsPerChunk=2
	for i := range tooManyItems {
		tooManyItems[i] = i
	}
	tooManyPayload, err := json.Marshal(map[string]any{"values": tooManyItems})
	require.NoError(t, err)
	tooManyReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, bytes.NewReader(tooManyPayload))
	require.NoError(t, err)
	tooManyHandled, _, tooManyErr := MaybeExecuteChunkedHTTPRequest(context.Background(), srv.Client(), tooManyReq, map[string]any{
		"batchConfig": map[string]any{"maxItemsPerChunk": 2},
	})
	assert.True(t, tooManyHandled)
	require.Error(t, tooManyErr)
	assert.Contains(t, tooManyErr.Error(), "chunk count")

	// Rejects requests exceeding HardBatchMaxTotalItems (20,000 items).
	oversizedItems := make([]int, HardBatchMaxTotalItems+1)
	oversizedPayload, err := json.Marshal(map[string]any{"values": oversizedItems})
	require.NoError(t, err)
	oversizedReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, bytes.NewReader(oversizedPayload))
	require.NoError(t, err)
	oversizedHandled, _, oversizedErr := MaybeExecuteChunkedHTTPRequest(context.Background(), srv.Client(), oversizedReq, map[string]any{
		"batchConfig": map[string]any{"maxItemsPerChunk": 1000},
	})
	assert.True(t, oversizedHandled)
	require.Error(t, oversizedErr)
	assert.Contains(t, oversizedErr.Error(), "item count")

	// advanceSheetsPutRangeURL advances A1 ranges per chunk so PUTs do not overwrite earlier chunks.
	assert.Equal(t,
		"https://sheets.googleapis.com/v4/spreadsheets/abc/values/Sheet1!A1:B2?valueInputOption=USER_ENTERED",
		advanceSheetsPutRangeURL("https://sheets.googleapis.com/v4/spreadsheets/abc/values/Sheet1!A1:B10?valueInputOption=USER_ENTERED", 0, 2),
	)
	assert.Equal(t,
		"https://sheets.googleapis.com/v4/spreadsheets/abc/values/Sheet1!A3:B3?valueInputOption=USER_ENTERED",
		advanceSheetsPutRangeURL("https://sheets.googleapis.com/v4/spreadsheets/abc/values/Sheet1!A1:B10?valueInputOption=USER_ENTERED", 2, 1),
	)
}
