package postgres

import (
	"context"
	"database/sql"
	"sync"
)

// MockClient is a mock implementation of the PostgreSQL raw client for testing
type MockClient struct {
	mu sync.RWMutex

	// Executed queries are stored here for assertion
	ExecutedQueries []ExecutedQuery
	QueriedQueries  []ExecutedQuery

	// Errors to return for specific methods
	ExecError       error
	QueryError      error
	QueryRowError   error
	BeginTxError    error
	PingError       error
	InitSchemaError error

	// Mock data to return
	ExecResult sql.Result
	QueryRows  *sql.Rows

	// Control flags
	Connected bool
}

// ExecutedQuery represents a query that was executed through the mock
type ExecutedQuery struct {
	Query   string
	Args    []interface{}
	Context context.Context
}

// NewMockClient creates a new mock PostgreSQL client
func NewMockClient() *MockClient {
	return &MockClient{
		ExecutedQueries: make([]ExecutedQuery, 0),
		QueriedQueries:  make([]ExecutedQuery, 0),
		Connected:       true,
	}
}

// ExecContext executes a query without returning rows
func (m *MockClient) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.ExecError != nil {
		return nil, m.ExecError
	}

	m.ExecutedQueries = append(m.ExecutedQueries, ExecutedQuery{
		Query:   query,
		Args:    args,
		Context: ctx,
	})

	if m.ExecResult != nil {
		return m.ExecResult, nil
	}

	return &mockResult{rowsAffected: 1}, nil
}

// QueryContext executes a query that returns rows
func (m *MockClient) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.QueryError != nil {
		return nil, m.QueryError
	}

	m.QueriedQueries = append(m.QueriedQueries, ExecutedQuery{
		Query:   query,
		Args:    args,
		Context: ctx,
	})

	return m.QueryRows, nil
}

// QueryRowContext executes a query that returns at most one row
func (m *MockClient) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.QueriedQueries = append(m.QueriedQueries, ExecutedQuery{
		Query:   query,
		Args:    args,
		Context: ctx,
	})

	// Note: sql.Row cannot be mocked easily, return nil
	// For proper testing, use QueryContext instead or use sqlmock library
	return nil
}

// BeginTx starts a transaction
func (m *MockClient) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	if m.BeginTxError != nil {
		return nil, m.BeginTxError
	}

	// Note: sql.Tx cannot be easily mocked
	// For proper transaction testing, use sqlmock library
	return nil, nil
}

// DB returns nil for mock (not applicable)
func (m *MockClient) DB() *sql.DB {
	return nil
}

// Close closes the mock client
func (m *MockClient) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Connected = false
	return nil
}

// Ping verifies the connection
func (m *MockClient) Ping(ctx context.Context) error {
	if m.PingError != nil {
		return m.PingError
	}
	return nil
}

// Stats returns mock database stats
func (m *MockClient) Stats() sql.DBStats {
	return sql.DBStats{
		OpenConnections: 1,
	}
}

// InitSchema initializes schema from SQL file
func (m *MockClient) InitSchema(ctx context.Context, schemaPath string) error {
	if m.InitSchemaError != nil {
		return m.InitSchemaError
	}
	return nil
}

// Helper methods for testing

// GetExecutedQueries returns all executed queries (for assertions)
func (m *MockClient) GetExecutedQueries() []ExecutedQuery {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.ExecutedQueries
}

// GetQueriedQueries returns all queried queries (for assertions)
func (m *MockClient) GetQueriedQueries() []ExecutedQuery {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.QueriedQueries
}

// ClearQueries clears all stored queries
func (m *MockClient) ClearQueries() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ExecutedQueries = make([]ExecutedQuery, 0)
	m.QueriedQueries = make([]ExecutedQuery, 0)
}

// SetExecError sets the error to return from ExecContext
func (m *MockClient) SetExecError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ExecError = err
}

// SetQueryError sets the error to return from QueryContext
func (m *MockClient) SetQueryError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.QueryError = err
}

// SetExecResult sets the result to return from ExecContext
func (m *MockClient) SetExecResult(result sql.Result) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ExecResult = result
}

// SetQueryRows sets the rows to return from QueryContext
func (m *MockClient) SetQueryRows(rows *sql.Rows) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.QueryRows = rows
}

// mockResult implements sql.Result for testing
type mockResult struct {
	lastInsertId int64
	rowsAffected int64
}

func (m *mockResult) LastInsertId() (int64, error) {
	return m.lastInsertId, nil
}

func (m *mockResult) RowsAffected() (int64, error) {
	return m.rowsAffected, nil
}

// NewMockResult creates a mock sql.Result
func NewMockResult(lastInsertId, rowsAffected int64) sql.Result {
	return &mockResult{
		lastInsertId: lastInsertId,
		rowsAffected: rowsAffected,
	}
}
