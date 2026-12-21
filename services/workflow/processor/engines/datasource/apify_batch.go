package datasource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
)

const (
	// DefaultApifyMaxTotalBytes caps total buffered Apify dataset items in memory (10 MiB).
	DefaultApifyMaxTotalBytes = 10 * 1024 * 1024
	// DefaultApifyMaxTotalItems caps total items fetched in a single chunked Apify read.
	DefaultApifyMaxTotalItems = 10000
)

// ErrApifyBatchBytesExceeded is returned when buffered Apify dataset items exceed maxTotalBytes.
var ErrApifyBatchBytesExceeded = errors.New("apify chunked read exceeded maximum buffered byte limit")

// ApifyBatchReadResult holds the aggregated items and chunk status for a chunked Apify dataset read.
type ApifyBatchReadResult struct {
	Items           []map[string]any `json:"items"`
	TotalBytes      int              `json:"totalBytes"`
	SucceededChunks int              `json:"succeededChunks"`
	FailedChunks    int              `json:"failedChunks"`
	PartialFailure  bool             `json:"partialFailure"`
	Errors          []string         `json:"errors,omitempty"`
}

// ExecuteChunkedApifyDatasetRead fetches Apify dataset items in bounded offset/limit chunks,
// capping total items and total buffered JSON bytes, and recording partial chunk failures gracefully.
func ExecuteChunkedApifyDatasetRead(
	ctx context.Context,
	totalLimit int,
	chunkSize int,
	maxTotalBytes int,
	fetchChunk func(ctx context.Context, offset, limit int) ([]map[string]any, error),
) (*ApifyBatchReadResult, error) {
	if fetchChunk == nil {
		return nil, errors.New("apify fetchChunk callback is required")
	}
	if totalLimit <= 0 {
		totalLimit = DefaultApifyMaxTotalItems
	} else if totalLimit > DefaultApifyMaxTotalItems {
		totalLimit = DefaultApifyMaxTotalItems
	}
	if chunkSize <= 0 {
		chunkSize = engines.DefaultApifyMaxItems
	} else if chunkSize > engines.HardBatchMaxItems {
		chunkSize = engines.HardBatchMaxItems
	}
	if maxTotalBytes <= 0 || maxTotalBytes > DefaultApifyMaxTotalBytes {
		maxTotalBytes = DefaultApifyMaxTotalBytes
	}

	res := &ApifyBatchReadResult{
		Items: make([]map[string]any, 0),
	}

	for offset := 0; offset < totalLimit; offset += chunkSize {
		if err := ctx.Err(); err != nil {
			res.PartialFailure = res.SucceededChunks > 0 && res.FailedChunks > 0
			return res, err
		}
		limit := chunkSize
		if offset+limit > totalLimit {
			limit = totalLimit - offset
		}

		items, err := fetchChunk(ctx, offset, limit)
		if err != nil {
			res.FailedChunks++
			res.Errors = append(res.Errors, fmt.Sprintf("offset=%d limit=%d: %v", offset, limit, err))
			continue
		}

		res.SucceededChunks++
		if len(items) == 0 {
			break
		}

		encoded, err := json.Marshal(items)
		if err != nil {
			res.FailedChunks++
			res.Errors = append(res.Errors, fmt.Sprintf("offset=%d marshal: %v", offset, err))
			continue
		}
		if res.TotalBytes+len(encoded) > maxTotalBytes {
			res.PartialFailure = res.SucceededChunks > 0 && res.FailedChunks > 0
			return res, fmt.Errorf("%w (%d + %d > %d)", ErrApifyBatchBytesExceeded, res.TotalBytes, len(encoded), maxTotalBytes)
		}
		res.TotalBytes += len(encoded)
		res.Items = append(res.Items, items...)

		if len(items) < limit {
			break
		}
	}

	res.PartialFailure = res.SucceededChunks > 0 && res.FailedChunks > 0
	if res.SucceededChunks == 0 && res.FailedChunks > 0 {
		return res, fmt.Errorf("all apify dataset read chunks failed (%d errors)", res.FailedChunks)
	}
	return res, nil
}

// MaybeExecuteChunkedApifyRead intercepts Apify dataset GET requests whose requested limit
// exceeds batchConfig.maxItemsPerChunk (or when limit is omitted with batchConfig present)
// and fetches them in bounded offset/limit chunks starting from any existing offset query param.
func MaybeExecuteChunkedApifyRead(
	ctx context.Context,
	httpClient *http.Client,
	httpReq *http.Request,
	actionConfig map[string]any,
) (bool, []byte, error) {
	if httpClient == nil || httpReq == nil || httpReq.URL == nil || httpReq.Method != http.MethodGet {
		return false, nil, nil
	}
	rawURL := httpReq.URL.String()
	if !strings.HasPrefix(rawURL, "https://api.apify.com/v2/datasets/") {
		return false, nil, nil
	}
	_, hasBatchCfg := actionConfig["batchConfig"].(map[string]any)
	cfg := engines.ParseBatchConfig(actionConfig, engines.DefaultApifyMaxItems, engines.DefaultApifyMaxBytes)
	q := httpReq.URL.Query()
	rawLimit := strings.TrimSpace(q.Get("limit"))
	totalLimit, limitErr := strconv.Atoi(rawLimit)
	if rawLimit == "" || limitErr != nil || totalLimit <= 0 {
		if !hasBatchCfg {
			return false, nil, nil
		}
		totalLimit = DefaultApifyMaxTotalItems
	} else if totalLimit <= cfg.MaxItemsPerChunk {
		return false, nil, nil
	}

	baseOffset, _ := strconv.Atoi(strings.TrimSpace(q.Get("offset")))
	if baseOffset < 0 {
		baseOffset = 0
	}

	res, err := ExecuteChunkedApifyDatasetRead(ctx, totalLimit, cfg.MaxItemsPerChunk, DefaultApifyMaxTotalBytes, func(ctx context.Context, offset, limit int) ([]map[string]any, error) {
		chunkURL := *httpReq.URL
		cq := chunkURL.Query()
		cq.Set("offset", strconv.Itoa(baseOffset+offset))
		cq.Set("limit", strconv.Itoa(limit))
		chunkURL.RawQuery = cq.Encode()

		req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, chunkURL.String(), nil)
		if rErr != nil {
			return nil, rErr
		}
		req.Header = httpReq.Header.Clone()
		resp, dErr := httpClient.Do(req)
		if dErr != nil {
			return nil, dErr
		}
		defer func() { _ = resp.Body.Close() }()

		body, bErr := io.ReadAll(io.LimitReader(resp.Body, DefaultApifyMaxTotalBytes))
		if bErr != nil {
			return nil, bErr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("apify chunk returned status %d: %s", resp.StatusCode, string(body))
		}
		var items []map[string]any
		if uErr := json.Unmarshal(body, &items); uErr != nil {
			return nil, uErr
		}
		return items, nil
	})
	if err != nil {
		return true, nil, err
	}
	if res.PartialFailure {
		return true, nil, fmt.Errorf("apify chunked read partial failure (%d/%d chunks failed)", res.FailedChunks, res.SucceededChunks+res.FailedChunks)
	}
	encoded, mErr := json.Marshal(res.Items)
	if mErr != nil {
		return true, nil, mErr
	}
	return true, encoded, nil
}
