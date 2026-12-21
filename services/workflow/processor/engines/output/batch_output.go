package output

import (
	"context"
	"net/http"

	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
)

// ExecuteChunkedHTTPBatch delegates to engines.ExecuteChunkedHTTPBatch so output callers
// share the unified SSRF-guarded, bounded chunking implementation.
func ExecuteChunkedHTTPBatch[T any](
	ctx context.Context,
	httpClient *http.Client,
	method string,
	endpointURL string,
	headers map[string]string,
	items []T,
	wrapField string,
	cfg engines.ChunkConfig,
) (*engines.BatchExecutionSummary, error) {
	return engines.ExecuteChunkedHTTPBatch(ctx, httpClient, method, endpointURL, headers, items, wrapField, cfg)
}
