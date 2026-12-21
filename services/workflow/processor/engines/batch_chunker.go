package engines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	// DefaultBatchMaxItems is the default per-chunk item limit when none is specified.
	DefaultBatchMaxItems = 500

	// HardBatchMaxItems caps per-chunk item count to prevent unbounded memory/request sizes.
	HardBatchMaxItems = 1000

	// DefaultBatchMaxBytes is the default per-chunk JSON payload limit (2 MiB).
	DefaultBatchMaxBytes = 2 * 1024 * 1024

	// HardBatchMaxBytes caps per-chunk JSON payload size (5 MiB).
	HardBatchMaxBytes = 5 * 1024 * 1024

	// DefaultApifyMaxItems is the recommended per-chunk item limit for Apify dataset/actor batches.
	DefaultApifyMaxItems = 100

	// DefaultApifyMaxBytes is the recommended per-chunk payload limit for Apify API calls (1 MiB).
	DefaultApifyMaxBytes = 1 * 1024 * 1024

	// HardBatchMaxTotalItems caps total items accepted in a single batch request.
	HardBatchMaxTotalItems = HardBatchMaxItems * 20

	// HardBatchMaxChunks caps the maximum number of chunks in a single batch request.
	HardBatchMaxChunks = 50
)

// ParseBatchConfig extracts chunking bounds from an ActionRegistry actionConfig map
// ("batchConfig": {"maxItemsPerChunk": ..., "maxBytesPerChunk": ...}), falling back to defaults.
func ParseBatchConfig(actionConfig map[string]any, defaultMaxItems, defaultMaxBytes int) ChunkConfig {
	cfg := ChunkConfig{
		MaxItemsPerChunk: defaultMaxItems,
		MaxBytesPerChunk: defaultMaxBytes,
	}
	if actionConfig == nil {
		return cfg.Normalized()
	}
	raw, ok := actionConfig["batchConfig"].(map[string]any)
	if !ok {
		return cfg.Normalized()
	}
	if v, ok := toPositiveInt(raw["maxItemsPerChunk"]); ok {
		cfg.MaxItemsPerChunk = v
	}
	if v, ok := toPositiveInt(raw["maxBytesPerChunk"]); ok {
		cfg.MaxBytesPerChunk = v
	}
	return cfg.Normalized()
}

func toPositiveInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, n > 0
	case int64:
		return int(n), n > 0
	case float64:
		return int(n), int(n) > 0
	default:
		return 0, false
	}
}

var (
	// ErrBatchItemExceedsMaxBytes is returned when a single item's JSON representation exceeds MaxBytesPerChunk.
	ErrBatchItemExceedsMaxBytes = errors.New("batch item exceeds maximum chunk byte size")

	// ErrBatchAllChunksFailed is returned when every chunk in a batch fails.
	ErrBatchAllChunksFailed = errors.New("all batch chunks failed")
)

// BatchChunkError describes a chunked batch failure with per-chunk outcome details.
type BatchChunkError struct {
	Summary *BatchExecutionSummary
	Err     error
}

func (e *BatchChunkError) Error() string {
	if e == nil {
		return ""
	}
	if e.Summary == nil {
		if e.Err != nil {
			return e.Err.Error()
		}
		return "batch chunk execution failed"
	}
	var succeededIdx, failedDetails []string
	for _, out := range e.Summary.ChunkOutcomes {
		if out.Succeeded {
			succeededIdx = append(succeededIdx, fmt.Sprintf("%d", out.ChunkIndex))
		} else {
			failedDetails = append(failedDetails, fmt.Sprintf("%d (%s)", out.ChunkIndex, out.Error))
		}
	}
	base := "chunked batch failed"
	if e.Err != nil {
		base = e.Err.Error()
	}
	return fmt.Sprintf("%s [succeeded chunks: [%s], failed chunks: [%s]]",
		base,
		strings.Join(succeededIdx, ", "),
		strings.Join(failedDetails, "; "),
	)
}

func (e *BatchChunkError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ChunkConfig bounds chunked batch splitting by item count and serialized JSON byte size.
type ChunkConfig struct {
	MaxItemsPerChunk int
	MaxBytesPerChunk int
	StopOnFirstError bool
}

// Normalized returns a copy of ChunkConfig with defaults and hard upper bounds applied.
func (c ChunkConfig) Normalized() ChunkConfig {
	out := c
	if out.MaxItemsPerChunk <= 0 {
		out.MaxItemsPerChunk = DefaultBatchMaxItems
	} else if out.MaxItemsPerChunk > HardBatchMaxItems {
		out.MaxItemsPerChunk = HardBatchMaxItems
	}
	if out.MaxBytesPerChunk <= 0 {
		out.MaxBytesPerChunk = DefaultBatchMaxBytes
	} else if out.MaxBytesPerChunk > HardBatchMaxBytes {
		out.MaxBytesPerChunk = HardBatchMaxBytes
	}
	return out
}

// BatchChunkOutcome records the execution result for a single chunk.
type BatchChunkOutcome struct {
	ChunkIndex int    `json:"chunkIndex"`
	ItemCount  int    `json:"itemCount"`
	ByteSize   int    `json:"byteSize"`
	Succeeded  bool   `json:"succeeded"`
	Error      string `json:"error,omitempty"`
	Err        error  `json:"-"`
	Response   any    `json:"response,omitempty"`
}

// BatchExecutionSummary aggregates outcomes across all chunks in a batch.
type BatchExecutionSummary struct {
	TotalItems      int                 `json:"totalItems"`
	TotalChunks     int                 `json:"totalChunks"`
	SucceededChunks int                 `json:"succeededChunks"`
	FailedChunks    int                 `json:"failedChunks"`
	SucceededItems  int                 `json:"succeededItems"`
	FailedItems     int                 `json:"failedItems"`
	PartialFailure  bool                `json:"partialFailure"`
	ChunkOutcomes   []BatchChunkOutcome `json:"chunkOutcomes"`
}

// SplitItemsIntoChunks splits items into contiguous chunks bounded by both MaxItemsPerChunk
// and MaxBytesPerChunk (measured as serialized JSON array size including brackets and commas).
func SplitItemsIntoChunks[T any](items []T, cfg ChunkConfig) ([][]T, error) {
	if len(items) == 0 {
		return nil, nil
	}
	norm := cfg.Normalized()

	var chunks [][]T
	var current []T
	currentBytes := 2 // "[]"

	for idx, item := range items {
		encoded, err := json.Marshal(item)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal batch item %d: %w", idx, err)
		}
		itemBytes := len(encoded)
		// Single item plus outer "[]" must fit within MaxBytesPerChunk.
		if itemBytes+2 > norm.MaxBytesPerChunk {
			return nil, fmt.Errorf("%w: item %d is %d bytes (limit %d)", ErrBatchItemExceedsMaxBytes, idx, itemBytes+2, norm.MaxBytesPerChunk)
		}

		extraBytes := itemBytes
		if len(current) > 0 {
			extraBytes++ // comma separator
		}

		if len(current) > 0 && (len(current) >= norm.MaxItemsPerChunk || currentBytes+extraBytes > norm.MaxBytesPerChunk) {
			chunks = append(chunks, current)
			current = nil
			currentBytes = 2
			extraBytes = itemBytes
		}

		current = append(current, item)
		currentBytes += extraBytes
	}

	if len(current) > 0 {
		chunks = append(chunks, current)
	}
	return chunks, nil
}

// ExecuteChunkedBatch splits items into bounded chunks and invokes fn sequentially for each chunk.
// Partial chunk failures are recorded in BatchExecutionSummary without aborting remaining chunks
// unless cfg.StopOnFirstError is true or ctx is canceled.
func ExecuteChunkedBatch[T any](
	ctx context.Context,
	items []T,
	cfg ChunkConfig,
	fn func(ctx context.Context, chunkIdx int, chunk []T) (any, error),
) (*BatchExecutionSummary, error) {
	summary := &BatchExecutionSummary{
		TotalItems: len(items),
	}
	if len(items) == 0 {
		return summary, nil
	}
	if len(items) > HardBatchMaxTotalItems {
		return nil, fmt.Errorf("batch item count %d exceeds %d item limit", len(items), HardBatchMaxTotalItems)
	}

	chunks, err := SplitItemsIntoChunks(items, cfg)
	if err != nil {
		return nil, err
	}
	if len(chunks) > HardBatchMaxChunks {
		return nil, fmt.Errorf("batch chunk count %d exceeds %d chunk limit", len(chunks), HardBatchMaxChunks)
	}
	summary.TotalChunks = len(chunks)
	summary.ChunkOutcomes = make([]BatchChunkOutcome, 0, len(chunks))

	var firstChunkErr error
	for idx, chunk := range chunks {
		if ctxErr := ctx.Err(); ctxErr != nil {
			summary.PartialFailure = summary.SucceededChunks > 0 && summary.FailedChunks > 0
			return summary, ctxErr
		}

		encoded, err := json.Marshal(chunk)
		if err != nil {
			outcome := BatchChunkOutcome{
				ChunkIndex: idx,
				ItemCount:  len(chunk),
				Succeeded:  false,
				Error:      fmt.Sprintf("marshal chunk %d: %v", idx, err),
				Err:        err,
			}
			if firstChunkErr == nil {
				firstChunkErr = err
			}
			summary.FailedChunks++
			summary.FailedItems += len(chunk)
			summary.ChunkOutcomes = append(summary.ChunkOutcomes, outcome)
			if cfg.StopOnFirstError {
				summary.PartialFailure = summary.SucceededChunks > 0 && summary.FailedChunks > 0
				return summary, &BatchChunkError{Summary: summary, Err: err}
			}
			continue
		}
		resp, execErr := fn(ctx, idx, chunk)
		outcome := BatchChunkOutcome{
			ChunkIndex: idx,
			ItemCount:  len(chunk),
			ByteSize:   len(encoded),
		}
		if execErr != nil {
			outcome.Succeeded = false
			outcome.Error = execErr.Error()
			outcome.Err = execErr
			if firstChunkErr == nil {
				firstChunkErr = execErr
			}
			summary.FailedChunks++
			summary.FailedItems += len(chunk)
			summary.ChunkOutcomes = append(summary.ChunkOutcomes, outcome)
			if cfg.StopOnFirstError {
				summary.PartialFailure = summary.SucceededChunks > 0 && summary.FailedChunks > 0
				return summary, &BatchChunkError{Summary: summary, Err: execErr}
			}
			continue
		}

		outcome.Succeeded = true
		outcome.Response = resp
		summary.SucceededChunks++
		summary.SucceededItems += len(chunk)
		summary.ChunkOutcomes = append(summary.ChunkOutcomes, outcome)
	}

	summary.PartialFailure = summary.SucceededChunks > 0 && summary.FailedChunks > 0
	if summary.SucceededChunks == 0 && summary.FailedChunks > 0 {
		baseErr := fmt.Errorf("%w (%d/%d chunks failed)", ErrBatchAllChunksFailed, summary.FailedChunks, summary.TotalChunks)
		if firstChunkErr != nil {
			baseErr = fmt.Errorf("%w (%d/%d chunks failed): %w", ErrBatchAllChunksFailed, summary.FailedChunks, summary.TotalChunks, firstChunkErr)
		}
		return summary, &BatchChunkError{Summary: summary, Err: baseErr}
	}
	return summary, nil
}
