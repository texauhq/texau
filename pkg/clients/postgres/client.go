package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Client represents PostgreSQL client using database/sql
// This is a low-level client for high-performance operations
// For ORM operations, use pkg/clients/postgresorm (GORM-based)
type Client struct {
	db           *sql.DB
	logger       *logging.Logger
	queryTimeout time.Duration // Default timeout for queries
}

// NewClient creates a new PostgreSQL client using database/sql
// This client is recommended for:
// - High-throughput operations
// - PostgreSQL-specific features (arrays, custom types)
// - Fine-grained query control
// - Custom tracing/observability
func NewClient(cfg *config.PostgresConfig, log *logging.Logger) (*Client, error) {
	if log == nil {
		panic("logger is required for PostgreSQL client")
	}

	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.Database, cfg.SSLMode,
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.WithError(context.Background(), err).Error("Failed to open PostgreSQL database")
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)

	// Set connection lifetime defaults if not configured
	if cfg.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetime) * time.Second)
	} else {
		db.SetConnMaxLifetime(time.Hour)
	}

	if cfg.ConnMaxIdleTime > 0 {
		db.SetConnMaxIdleTime(time.Duration(cfg.ConnMaxIdleTime) * time.Second)
	} else {
		db.SetConnMaxIdleTime(10 * time.Minute)
	}

	// Verify connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		log.WithError(context.Background(), err).Error("Failed to ping PostgreSQL database")
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Set query timeout (default 30 seconds if not configured)
	queryTimeout := 30 * time.Second
	if cfg.QueryTimeout > 0 {
		queryTimeout = time.Duration(cfg.QueryTimeout) * time.Second
	}

	log.Info(context.Background(), "Successfully connected to PostgreSQL database (database/sql)",
		"max_open_conns", cfg.MaxOpenConns,
		"max_idle_conns", cfg.MaxIdleConns,
		"query_timeout_sec", int(queryTimeout.Seconds()),
	)

	return &Client{
		db:           db,
		logger:       log,
		queryTimeout: queryTimeout,
	}, nil
}

// DB returns the underlying sql.DB instance for advanced operations
func (c *Client) DB() *sql.DB {
	return c.db
}

// Close closes the database connection
func (c *Client) Close() error {
	return c.db.Close()
}

// Ping verifies the database connection
func (c *Client) Ping(ctx context.Context) error {
	return c.db.PingContext(ctx)
}

// WithTimeout creates a context with the configured query timeout if no deadline exists
// This helps prevent infinite blocking when the connection pool is exhausted
// Usage: ctx, cancel := client.WithTimeout(ctx); defer cancel()
func (c *Client) WithTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		// Context already has a deadline, return as-is with no-op cancel
		return ctx, func() {}
	}
	// Add configured timeout
	return context.WithTimeout(ctx, c.queryTimeout)
}

// Stats returns database connection pool statistics
func (c *Client) Stats() sql.DBStats {
	return c.db.Stats()
}
