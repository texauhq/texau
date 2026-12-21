package clients

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// queryTimeoutPlugin adds automatic query timeouts to prevent infinite blocking
// when the connection pool is exhausted
type queryTimeoutPlugin struct {
	timeout time.Duration
}

func (p *queryTimeoutPlugin) Name() string {
	return "query_timeout"
}

func (p *queryTimeoutPlugin) Initialize(db *gorm.DB) error {
	// Register callback for all query operations
	callback := func(db *gorm.DB) {
		if db.Statement.Context == nil {
			// No context provided - create one with timeout
			ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
			db.Statement.Context = ctx
			// Store cancel function for cleanup (optional, context will auto-cancel on timeout)
			db.InstanceSet("timeout_cancel", cancel)
		} else if _, hasDeadline := db.Statement.Context.Deadline(); !hasDeadline {
			// Context exists but has no deadline - add timeout
			ctx, cancel := context.WithTimeout(db.Statement.Context, p.timeout)
			db.Statement.Context = ctx
			db.InstanceSet("timeout_cancel", cancel)
		}
	}

	// Register for all CRUD operations
	if err := db.Callback().Query().Before("gorm:query").Register("timeout:before_query", callback); err != nil {
		return fmt.Errorf("failed to register query timeout callback: %w", err)
	}
	if err := db.Callback().Create().Before("gorm:create").Register("timeout:before_create", callback); err != nil {
		return fmt.Errorf("failed to register create timeout callback: %w", err)
	}
	if err := db.Callback().Update().Before("gorm:update").Register("timeout:before_update", callback); err != nil {
		return fmt.Errorf("failed to register update timeout callback: %w", err)
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register("timeout:before_delete", callback); err != nil {
		return fmt.Errorf("failed to register delete timeout callback: %w", err)
	}
	if err := db.Callback().Row().Before("gorm:row").Register("timeout:before_row", callback); err != nil {
		return fmt.Errorf("failed to register row timeout callback: %w", err)
	}
	if err := db.Callback().Raw().Before("gorm:raw").Register("timeout:before_raw", callback); err != nil {
		return fmt.Errorf("failed to register raw timeout callback: %w", err)
	}

	return nil
}

func NewPostgres(config *entities.Config, log *Logger) (*gorm.DB, error) {

	dsn := fmt.Sprintf("host=%s user=%s password='%s' dbname=%s port=%s sslmode=%s connect_timeout=30 TimeZone=UTC",
		config.DBHost,
		config.DBUser,
		config.DBPassword,
		config.DBName,
		config.DBPort,
		config.DBSSLMode,
	)

	// NowFunc ensures all autoCreateTime/autoUpdateTime fields use UTC regardless of
	// the server's local timezone. Without this, GORM calls time.Now() which returns
	// local time — on ECS (Alpine, UTC) this is a no-op, but on local machines in
	// non-UTC zones (e.g. GST +04) timestamps get stored and returned with the wrong
	// offset, causing inconsistency between create responses and subsequent GET responses.
	gormConfig := &gorm.Config{
		Logger:  logger.Default.LogMode(logger.Silent),
		NowFunc: func() time.Time { return time.Now().UTC() },
	}

	db, err := gorm.Open(postgres.Open(dsn), gormConfig)
	if err != nil {
		log.WithError(context.Background(), err).Error("Failed to connect to PostgreSQL database")
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.WithError(context.Background(), err).Error("Failed to get underlying sql.DB from gorm.DB")
		return nil, err
	}

	// Connection pool settings
	sqlDB.SetMaxOpenConns(config.DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(config.DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(config.DBConnMaxLifetimeSec) * time.Second)
	sqlDB.SetConnMaxIdleTime(time.Duration(config.DBConnMaxIdleTimeSec) * time.Second)

	// Add query timeout plugin to prevent infinite blocking when pool is exhausted
	queryTimeout := time.Duration(config.DBQueryTimeoutSec) * time.Second
	if err := db.Use(&queryTimeoutPlugin{timeout: queryTimeout}); err != nil {
		log.WithError(context.Background(), err).Error("Failed to register query timeout plugin")
		return nil, fmt.Errorf("failed to register query timeout plugin: %w", err)
	}

	log.Info(context.Background(), "Successfully connected to PostgreSQL database",
		"max_open_conns", config.DBMaxOpenConns,
		"max_idle_conns", config.DBMaxIdleConns,
		"query_timeout_sec", config.DBQueryTimeoutSec,
	)
	return db, nil
}
