package data

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type cacheHitCapture struct {
	mu      sync.Mutex
	queries []capturedRawQuery
	rows    []string
}

type cacheHitDriver struct{ cap *cacheHitCapture }

func (d *cacheHitDriver) Open(string) (driver.Conn, error) {
	return &cacheHitConn{cap: d.cap}, nil
}

type cacheHitConn struct{ cap *cacheHitCapture }

func (c *cacheHitConn) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (c *cacheHitConn) Close() error                        { return nil }
func (c *cacheHitConn) Begin() (driver.Tx, error)           { return nil, nil }

func (c *cacheHitConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.cap.mu.Lock()
	c.cap.queries = append(c.cap.queries, capturedRawQuery{query: query, args: vals})
	matched := append([]string(nil), c.cap.rows...)
	c.cap.mu.Unlock()
	return &cacheHitRows{vals: matched}, nil
}

type cacheHitRows struct {
	vals []string
	idx  int
}

func (r *cacheHitRows) Columns() []string { return []string{"inputHash"} }
func (r *cacheHitRows) Close() error      { return nil }
func (r *cacheHitRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.vals) {
		return io.EOF
	}
	dest[0] = r.vals[r.idx]
	r.idx++
	return nil
}

var (
	cacheHitDriverOnce sync.Once
	cacheHitCap        = &cacheHitCapture{}
)

func openCacheHitTestDB(t *testing.T, matched []string) (*postgresRepositoryManager, *cacheHitCapture) {
	t.Helper()
	cacheHitDriverOnce.Do(func() {
		sql.Register("cache_hit_capture", &cacheHitDriver{cap: cacheHitCap})
	})
	cacheHitCap.mu.Lock()
	cacheHitCap.queries = nil
	cacheHitCap.rows = append([]string(nil), matched...)
	cacheHitCap.mu.Unlock()

	sqlDB, err := sql.Open("cache_hit_capture", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	return &postgresRepositoryManager{db: gdb}, cacheHitCap
}

func TestCountEnrichmentCacheHits_DuplicateHashesSentinelAndChunking(t *testing.T) {
	repo, cap := openCacheHitTestDB(t, []string{"hash-a"})

	// 3 duplicate rows of hash-a + 1 miss hash-b => 3 hits (not 1 distinct).
	count, err := repo.CountEnrichmentCacheHits(context.Background(), "apollo", "enrich_person", []string{
		"hash-a", "hash-a", "hash-b", "hash-a",
	})
	require.NoError(t, err)
	assert.Equal(t, 3, count)

	cap.mu.Lock()
	require.Len(t, cap.queries, 1)
	assert.Contains(t, cap.queries[0].query, `"resultNormalized" IS NULL OR "resultNormalized" !=`)
	assert.Contains(t, cap.queries[0].args, "__texau_not_found__")
	cap.mu.Unlock()

	// Over 1000 unique hashes must be chunked into multiple queries (1000 + 5).
	many := make([]string, 1005)
	for i := range many {
		many[i] = fmt.Sprintf("h-%d", i)
	}
	cap.mu.Lock()
	cap.queries = nil
	cap.rows = []string{"h-0"}
	cap.mu.Unlock()

	count2, err := repo.CountEnrichmentCacheHits(context.Background(), "apollo", "enrich_person", many)
	require.NoError(t, err)
	assert.Equal(t, 1, count2) // 1 matching hash across 2 chunked batches

	cap.mu.Lock()
	assert.Len(t, cap.queries, 2)
	cap.mu.Unlock()
}
