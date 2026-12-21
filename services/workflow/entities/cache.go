package entities

import (
	"sync"
	"time"
)

// OAuthTokenCacheEntry represents a cached OAuth2 access token with its expiry time
type OAuthTokenCacheEntry struct {
	Token     string
	ExpiresAt time.Time
}

// ColumnCacheEntry represents cached data for a single column in a row
type ColumnCacheEntry struct {
	CellData *CellData // For database updates
	Value    any       // For other columns to reference in dependencies and conditions
}

// RowCache represents the row-level cache
type RowCache struct {
	Columns  map[string]*ColumnCacheEntry      // Column data indexed by column ID
	APICache map[string]*APIResponseCacheEntry // Row-level API response cache (key: actionID)
}

// APIResponseCacheEntry represents a cached third-party API response
type APIResponseCacheEntry struct {
	Response any    // The actual API response data
	Error    error  // Any error that occurred during the API call
	CacheKey string // The key used to identify this cache entry
}

// JobCache represents the job-level cache that persists across all rows.
// Columns and ColumnMapping are initialized before publication and then read-only.
type JobCache struct {
	Columns             map[string]*TableColumn // All columns indexed by ID for O(1) lookup
	ColumnSequence      []string                // Ordered list of columnIDs by columnOrder for iteration
	ColumnMapping       map[string]string       // Maps normalized column keys to UUIDs (e.g., "messy_url" -> "uuid")
	WorkspaceID         string                  // Workspace ID for this job
	TableName           string                  // Human-readable name of the table instance (used in notifications)
	MaxCellPayloadBytes int                     // Per-cell stored payload byte cap (0 = unlimited)
	HasAuthError        bool                    // Flag to track if any auth error (401/403) occurred during execution

	// TotalCreditsUsed accumulates milicredits consumed during execution.
	// Engines increment this atomically via SendCreditMessage on "success" events.
	// Read with atomic.LoadInt64 at job completion time.
	TotalCreditsUsed int64

	// CreditsPerAction tracks milicredits consumed per actionID during execution.
	// Protected by CreditsPerActionMu since multiple goroutines (parallel row processing) write concurrently.
	CreditsPerAction   map[string]int64
	CreditsPerActionMu sync.Mutex

	// Rows added by list columns during this job, run inline by the source row's worker.
	// All updated with sync/atomic. Created counts toward the job's expansion cap; Run,
	// Completed, Failed and ScheduledRetry are added to the job's row totals.
	ExpandedRowsCreated        int64
	ExpandedRowsRun            int32
	ExpandedRowsCompleted      int32
	ExpandedRowsFailed         int32
	ExpandedRowsScheduledRetry int32

	// ExpansionKeys holds TableRow."expansionKey" for the job's rows that have one, loaded
	// once before the row loop and read-only afterwards.
	ExpansionKeys map[string]string
}
