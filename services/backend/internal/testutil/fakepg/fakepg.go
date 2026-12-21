// Package fakepg opens a *gorm.DB that uses the real GORM postgres dialector over a fake
// database/sql driver, for tests that need values in the exact shape GORM gives them on a
// real load (for example a jsonb column scanned into an interface{} field arrives as a
// *interface{}). Only queries are supported; each query is answered by a callback.
package fakepg

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Rows is the result of one query: column names and row values (string, []byte, int64,
// float64, bool, time.Time or nil, as a database/sql driver returns them).
type Rows struct {
	Columns []string
	Data    [][]driver.Value
}

// Responder answers a SQL query.
type Responder func(query string) Rows

// Open returns a GORM postgres DB whose queries are answered by respond.
func Open(t testing.TB, respond Responder) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(connector{respond: respond})
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger:                 logger.Discard,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		t.Fatalf("fakepg: open gorm: %v", err)
	}
	return db
}

type connector struct{ respond Responder }

func (c connector) Connect(context.Context) (driver.Conn, error) { return conn(c), nil }
func (c connector) Driver() driver.Driver                        { return drv(c) }

type drv struct{ respond Responder }

func (d drv) Open(string) (driver.Conn, error) { return conn(d), nil }

type conn struct{ respond Responder }

func (c conn) Prepare(q string) (driver.Stmt, error) { return stmt{q: q, respond: c.respond}, nil }
func (c conn) Close() error                          { return nil }
func (c conn) Begin() (driver.Tx, error)             { return nil, io.EOF }

type stmt struct {
	q       string
	respond Responder
}

func (s stmt) Close() error                               { return nil }
func (s stmt) NumInput() int                              { return -1 }
func (s stmt) Exec([]driver.Value) (driver.Result, error) { return nil, io.EOF }
func (s stmt) Query([]driver.Value) (driver.Rows, error) {
	r := s.respond(s.q)
	return &rows{cols: r.Columns, data: r.Data}, nil
}

type rows struct {
	cols []string
	data [][]driver.Value
	i    int
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.i >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.i])
	r.i++
	return nil
}
