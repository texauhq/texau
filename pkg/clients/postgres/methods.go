package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"os"
)

// BeginTx starts a new transaction
func (c *Client) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	return c.db.BeginTx(ctx, opts)
}

// ExecContext executes a query without returning any rows
func (c *Client) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	result, err := c.db.ExecContext(ctx, query, args...)
	if err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"query": query,
		}).Debug("Query execution failed")
		return nil, err
	}
	return result, nil
}

// QueryContext executes a query that returns rows
func (c *Client) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	rows, err := c.db.QueryContext(ctx, query, args...)
	if err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"query": query,
		}).Debug("Query execution failed")
		return nil, err
	}
	return rows, nil
}

// QueryRowContext executes a query that is expected to return at most one row
func (c *Client) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	return c.db.QueryRowContext(ctx, query, args...)
}

// InitSchema initializes the database schema from SQL file
// This is useful for setting up tables, indexes, and other schema objects
func (c *Client) InitSchema(ctx context.Context, schemaPath string) error {
	// Read schema file
	schemaBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"schema_path": schemaPath,
		}).Error("Failed to read schema file")
		return fmt.Errorf("failed to read schema file: %w", err)
	}

	// Execute schema
	_, err = c.db.ExecContext(ctx, string(schemaBytes))
	if err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"schema_path": schemaPath,
		}).Error("Failed to initialize schema")
		return fmt.Errorf("failed to initialize schema: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"schema_path": schemaPath,
	}).Info("Database schema initialized successfully")

	return nil
}
