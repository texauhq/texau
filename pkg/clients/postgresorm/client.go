package postgresorm

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// NewClient creates a new PostgreSQL client using GORM
// This client is recommended for:
// - CRUD operations with models
// - Relationships and associations
// - Automatic migrations
// - Soft deletes and hooks
// For high-performance raw SQL operations, use pkg/clients/postgres
func NewClient(cfg *config.PostgresConfig, log *logging.Logger) (*gorm.DB, error) {
	if log == nil {
		panic("logger is required for PostgreSQL client")
	}

	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s",
		cfg.Host,
		cfg.User,
		cfg.Password,
		cfg.Database,
		cfg.Port,
		cfg.SSLMode,
	)

	gormConfig := &gorm.Config{}

	// Set log level based on environment
	if cfg.Environment == "development" {
		gormConfig.Logger = gormlogger.Default.LogMode(gormlogger.Info)
	} else {
		gormConfig.Logger = gormlogger.Default.LogMode(gormlogger.Silent)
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

	// Set connection pool settings
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)

	log.Info(context.Background(), "Successfully connected to PostgreSQL database")
	return db, nil
}
