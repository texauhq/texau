package data

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type capturedRawQuery struct {
	query string
	args  []driver.Value
}

type rawSQLCapture struct {
	mu      sync.Mutex
	queries []capturedRawQuery
}

type rawCaptureDriver struct{ cap *rawSQLCapture }

func (d *rawCaptureDriver) Open(string) (driver.Conn, error) {
	return &rawCaptureConn{cap: d.cap}, nil
}

type rawCaptureConnector struct{ cap *rawSQLCapture }

func (c *rawCaptureConnector) Connect(context.Context) (driver.Conn, error) {
	return &rawCaptureConn{cap: c.cap}, nil
}
func (c *rawCaptureConnector) Driver() driver.Driver { return &rawCaptureDriver{cap: c.cap} }

type rawCaptureConn struct{ cap *rawSQLCapture }

func (c *rawCaptureConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *rawCaptureConn) Close() error                        { return nil }
func (c *rawCaptureConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }
func (c *rawCaptureConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.cap.mu.Lock()
	c.cap.queries = append(c.cap.queries, capturedRawQuery{query: query, args: vals})
	c.cap.mu.Unlock()
	return &rawEmptyRows{}, nil
}

type rawEmptyRows struct{}

func (r *rawEmptyRows) Columns() []string         { return []string{"rowId"} }
func (r *rawEmptyRows) Close() error              { return nil }
func (r *rawEmptyRows) Next([]driver.Value) error { return io.EOF }

func TestFindRowIDByCellValue_ScopesToTableAndExcludesDeletedRows(t *testing.T) {
	cap := &rawSQLCapture{}
	sqlDB := sql.OpenDB(&rawCaptureConnector{cap: cap})
	defer func() { _ = sqlDB.Close() }()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)

	lr := logrus.New()
	lr.SetLevel(logrus.PanicLevel)
	repo := &postgresRepositoryManager{db: db, logger: &clients.Logger{Logger: lr}}

	_, err = repo.FindRowIDByCellValue(context.Background(), "tbl-1", "col-1", "alice@example.com")
	require.NoError(t, err)
	require.Len(t, cap.queries, 1)
	sqlStr := cap.queries[0].query
	require.Contains(t, sqlStr, `INNER JOIN "TableRow" ON "CellData"."rowId" = "TableRow".id`)
	require.Contains(t, sqlStr, `"TableRow"."tableInstanceId" =`)
	require.Contains(t, sqlStr, `"TableRow"."deletedAt" IS NULL`)
	require.Contains(t, sqlStr, `"CellData"."columnId" =`)
	require.Contains(t, sqlStr, `"CellData"."valueText" =`)
	require.Contains(t, sqlStr, `ORDER BY "CellData"."createdAt" DESC`)
	require.Equal(t, []driver.Value{"tbl-1", "col-1", "alice@example.com"}, cap.queries[0].args)

	// Number, boolean, and JSON values keep the table scope too.
	_, err = repo.FindRowIDByCellValue(context.Background(), "tbl-1", "col-num", float64(42))
	require.NoError(t, err)
	require.Contains(t, cap.queries[1].query, `"CellData"."valueNumber" =`)
	require.Equal(t, []driver.Value{"tbl-1", "col-num", float64(42)}, cap.queries[1].args)

	_, err = repo.FindRowIDByCellValue(context.Background(), "tbl-1", "col-bool", true)
	require.NoError(t, err)
	require.Contains(t, cap.queries[2].query, `"CellData"."valueBoolean" =`)
	require.Equal(t, []driver.Value{"tbl-1", "col-bool", true}, cap.queries[2].args)

	_, err = repo.FindRowIDByCellValue(context.Background(), "tbl-1", "col-json", map[string]string{"k": "v"})
	require.NoError(t, err)
	require.Contains(t, cap.queries[3].query, `"CellData"."valueJson"::text =`)
	require.Equal(t, []driver.Value{"tbl-1", "col-json", `{"k":"v"}`}, cap.queries[3].args)

	// Missing tableID fails closed without querying.
	countBefore := len(cap.queries)
	_, err = repo.FindRowIDByCellValue(context.Background(), "  ", "col-1", "alice@example.com")
	require.Error(t, err)
	require.Len(t, cap.queries, countBefore)
}
