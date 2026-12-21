package engines

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/utils/ssrf"
)

const maxChunkHTTPResponseBytes = 1024 * 1024 // 1 MiB cap per chunk response

var reSheetsA1Range = regexp.MustCompile(`^(?:([^!]+)!)?([A-Za-z]+)(\d+)(?::([A-Za-z]+)(\d+))?$`)

// ExecuteChunkedHTTPBatch splits items into bounded chunks (count + bytes) and sends each chunk
// to endpointURL via httpClient. When wrapField is non-empty (e.g. "values" for Google Sheets),
// each chunk is sent as {wrapField: chunk}; when wrapField is empty (e.g. Apify dataset items),
// the chunk array is sent directly. Partial chunk failures are recorded in BatchExecutionSummary.
func ExecuteChunkedHTTPBatch[T any](
	ctx context.Context,
	httpClient *http.Client,
	method string,
	endpointURL string,
	headers map[string]string,
	items []T,
	wrapField string,
	cfg ChunkConfig,
) (*BatchExecutionSummary, error) {
	return executeChunkedHTTPBatchWithPayload(ctx, httpClient, method, endpointURL, headers, items, wrapField, nil, nil, cfg)
}

func executeChunkedHTTPBatchWithPayload[T any](
	ctx context.Context,
	httpClient *http.Client,
	method string,
	endpointURL string,
	headers map[string]string,
	items []T,
	wrapField string,
	siblingFields map[string]any,
	urlForChunk func(chunkIdx int, rowOffset int, chunkLen int) string,
	cfg ChunkConfig,
) (*BatchExecutionSummary, error) {
	if httpClient == nil {
		if err := ssrf.ValidateURL(endpointURL); err != nil {
			return nil, fmt.Errorf("ssrf validation failed: %w", err)
		}
		httpClient = ssrf.NewClient(60 * time.Second)
	}
	if method == "" {
		method = http.MethodPost
	}

	rowOffset := 0
	return ExecuteChunkedBatch(ctx, items, cfg, func(ctx context.Context, chunkIdx int, chunk []T) (any, error) {
		targetURL := endpointURL
		if urlForChunk != nil {
			targetURL = urlForChunk(chunkIdx, rowOffset, len(chunk))
		}
		rowOffset += len(chunk)

		var payload any = chunk
		if wrapField != "" {
			bodyMap := make(map[string]any, len(siblingFields)+1)
			for k, v := range siblingFields {
				bodyMap[k] = v
			}
			bodyMap[wrapField] = chunk
			payload = bodyMap
		}
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal chunk %d: %w", chunkIdx, err)
		}

		req, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("build request for chunk %d: %w", chunkIdx, err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("chunk %d request failed: %w", chunkIdx, err)
		}
		defer func() { _ = resp.Body.Close() }()

		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxChunkHTTPResponseBytes))
		if readErr != nil {
			return nil, fmt.Errorf("read chunk %d response: %w", chunkIdx, readErr)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, &HTTPError{
				StatusCode: resp.StatusCode,
				// "API returned status" is the form the user error converter reads the status from; any other form shows a short reply to the user as written.
				Message: fmt.Sprintf("chunk %d: API returned status %d: %s", chunkIdx, resp.StatusCode, string(respBytes)),
				Body:    string(respBytes),
			}
		}

		var decoded any
		if len(respBytes) > 0 && json.Unmarshal(respBytes, &decoded) == nil {
			return decoded, nil
		}
		return string(respBytes), nil
	})
}

// advanceSheetsPutRangeURL rewrites a Google Sheets PUT .../values/{range} URL so each chunk
// writes to a non-overlapping row range starting at startRow + rowOffset.
func advanceSheetsPutRangeURL(rawURL string, rowOffset, chunkLen int) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	const marker = "/values/"
	idx := strings.Index(u.Path, marker)
	if idx < 0 {
		return rawURL
	}
	rangePart := u.Path[idx+len(marker):]
	// Ignore :append / :clear suffixes if any.
	if colonIdx := strings.Index(rangePart, ":"); colonIdx >= 0 {
		// Only treat colon as action suffix if it's after digits/letters not part of A1:B2
		// Sheets PUT update URLs do not have :append.
		if strings.HasSuffix(rangePart, ":append") || strings.HasSuffix(rangePart, ":clear") {
			return rawURL
		}
	}
	matches := reSheetsA1Range.FindStringSubmatch(rangePart)
	if len(matches) != 6 {
		return rawURL
	}
	sheetPrefix := matches[1]
	startCol := matches[2]
	startRow, err := strconv.Atoi(matches[3])
	if err != nil || startRow <= 0 {
		return rawURL
	}
	endCol := matches[4]
	if endCol == "" {
		endCol = startCol
	}

	chunkStartRow := startRow + rowOffset
	chunkEndRow := chunkStartRow + chunkLen - 1
	newRange := fmt.Sprintf("%s%d:%s%d", startCol, chunkStartRow, endCol, chunkEndRow)
	if sheetPrefix != "" {
		newRange = sheetPrefix + "!" + newRange
	}
	u.Path = u.Path[:idx+len(marker)] + newRange
	u.RawPath = u.Path
	return u.String()
}

// MaybeExecuteChunkedHTTPRequest inspects an outbound HTTP request and actionConfig.
// When batchConfig is present (or the URL targets Google Sheets values / Apify dataset items)
// and the JSON body array ("values" or top-level array) exceeds chunk bounds, it executes
// the request in bounded chunks and returns (true, mergedResponseJSON, err).
// Oversized bodies (>4*HardBatchMaxBytes) or partial chunk failures return a non-nil error.
func MaybeExecuteChunkedHTTPRequest(
	ctx context.Context,
	httpClient *http.Client,
	httpReq *http.Request,
	actionConfig map[string]any,
) (bool, []byte, error) {
	if httpReq == nil || httpReq.URL == nil || httpReq.GetBody == nil {
		return false, nil, nil
	}

	rawURL := httpReq.URL.String()
	isSheetsWrite := strings.HasPrefix(rawURL, "https://sheets.googleapis.com/v4/spreadsheets/") && strings.Contains(rawURL, "/values/")
	isApifyBatch := strings.HasPrefix(rawURL, "https://api.apify.com/v2/")
	_, hasBatchCfg := actionConfig["batchConfig"].(map[string]any)
	if !hasBatchCfg && !isSheetsWrite && !isApifyBatch {
		return false, nil, nil
	}

	defaultItems := DefaultBatchMaxItems
	defaultBytes := DefaultBatchMaxBytes
	if isApifyBatch {
		defaultItems = DefaultApifyMaxItems
		defaultBytes = DefaultApifyMaxBytes
	}
	cfg := ParseBatchConfig(actionConfig, defaultItems, defaultBytes)

	bodyReader, err := httpReq.GetBody()
	if err != nil {
		return false, nil, nil
	}
	defer func() { _ = bodyReader.Close() }()

	maxReadBytes := int64(HardBatchMaxBytes) * 4
	bodyBytes, err := io.ReadAll(io.LimitReader(bodyReader, maxReadBytes+1))
	if err != nil {
		return true, nil, fmt.Errorf("read batch request body: %w", err)
	}
	if int64(len(bodyBytes)) > maxReadBytes {
		return true, nil, fmt.Errorf("batch request body exceeds %d byte limit", maxReadBytes)
	}
	if len(bodyBytes) == 0 {
		return false, nil, nil
	}

	var items []any
	var wrapField string
	var siblingFields map[string]any

	var asArray []any
	if json.Unmarshal(bodyBytes, &asArray) == nil && len(asArray) > 0 {
		items = asArray
	} else {
		var asMap map[string]any
		if json.Unmarshal(bodyBytes, &asMap) == nil {
			for _, field := range []string{"values", "items"} {
				if arr, ok := asMap[field].([]any); ok && len(arr) > 0 {
					items = arr
					wrapField = field
					siblingFields = make(map[string]any, len(asMap))
					for k, v := range asMap {
						if k != field {
							siblingFields[k] = v
						}
					}
					break
				}
			}
		}
	}

	if len(items) == 0 || (len(items) <= cfg.MaxItemsPerChunk && len(bodyBytes) <= cfg.MaxBytesPerChunk) {
		return false, nil, nil
	}
	if len(items) > HardBatchMaxTotalItems {
		return true, nil, fmt.Errorf("batch request item count %d exceeds %d item limit", len(items), HardBatchMaxTotalItems)
	}

	headers := make(map[string]string, len(httpReq.Header))
	for k, vals := range httpReq.Header {
		if len(vals) > 0 {
			headers[k] = vals[0]
		}
	}

	var urlForChunk func(chunkIdx, rowOffset, chunkLen int) string
	if isSheetsWrite && httpReq.Method == http.MethodPut {
		urlForChunk = func(_ int, rowOffset, chunkLen int) string {
			return advanceSheetsPutRangeURL(rawURL, rowOffset, chunkLen)
		}
	}

	summary, execErr := executeChunkedHTTPBatchWithPayload(ctx, httpClient, httpReq.Method, rawURL, headers, items, wrapField, siblingFields, urlForChunk, cfg)
	if execErr != nil {
		var chunkErr *BatchChunkError
		if errors.As(execErr, &chunkErr) {
			return true, nil, execErr
		}
		if summary != nil {
			return true, nil, &BatchChunkError{Summary: summary, Err: execErr}
		}
		return true, nil, execErr
	}
	if summary.PartialFailure {
		var firstFailedErr error
		for _, out := range summary.ChunkOutcomes {
			if !out.Succeeded && out.Err != nil {
				firstFailedErr = out.Err
				break
			}
		}
		baseErr := fmt.Errorf("chunked batch partial failure (%d/%d chunks failed)", summary.FailedChunks, summary.TotalChunks)
		if firstFailedErr != nil {
			baseErr = fmt.Errorf("chunked batch partial failure (%d/%d chunks failed): %w", summary.FailedChunks, summary.TotalChunks, firstFailedErr)
		}
		return true, nil, &BatchChunkError{
			Summary: summary,
			Err:     baseErr,
		}
	}

	// Preserve provider response fields (e.g. spreadsheetId, updates) from the last chunk
	// alongside chunked summary metadata so OutputParameterSchema JSONPaths continue to resolve.
	merged := make(map[string]any)
	for _, out := range summary.ChunkOutcomes {
		if out.Succeeded {
			if m, ok := out.Response.(map[string]any); ok {
				for k, v := range m {
					merged[k] = v
				}
			}
		}
	}
	merged["chunked"] = true
	merged["totalItems"] = summary.TotalItems
	merged["totalChunks"] = summary.TotalChunks
	merged["succeededChunks"] = summary.SucceededChunks
	merged["failedChunks"] = summary.FailedChunks
	merged["chunkOutcomes"] = summary.ChunkOutcomes

	encoded, mErr := json.Marshal(merged)
	if mErr != nil {
		return true, nil, mErr
	}
	return true, encoded, nil
}
