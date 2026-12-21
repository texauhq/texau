package data

import (
	"context"
	"fmt"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"

	observability_tracing "github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

const (
	tracingClientKey = "tracing:client"
	tracingSpanKey   = "tracing:span"
	tracingLoggerKey = "tracing:logger"
)

// RegisterTracingCallbacks registers GORM callbacks for automatic tracing
func RegisterTracingCallbacks(db *gorm.DB, tracingClient observability_tracing.Client, logger *clients.Logger) {
	if tracingClient == nil {
		return
	}

	// Register callbacks for each operation type
	registerQueryCallbacks(db, tracingClient, logger)
	registerCreateCallbacks(db, tracingClient, logger)
	registerUpdateCallbacks(db, tracingClient, logger)
	registerDeleteCallbacks(db, tracingClient, logger)
}

func registerQueryCallbacks(db *gorm.DB, tracingClient observability_tracing.Client, logger *clients.Logger) {
	// Before query
	if err := db.Callback().Query().Before("gorm:query").Register("tracing:before_query", func(db *gorm.DB) {
		startSpan(db, tracingClient, "SELECT")
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:before_query callback")
	}

	// After query
	if err := db.Callback().Query().After("gorm:query").Register("tracing:after_query", func(db *gorm.DB) {
		endSpan(db)
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:after_query callback")
	}
}

func registerCreateCallbacks(db *gorm.DB, tracingClient observability_tracing.Client, logger *clients.Logger) {
	// Before create
	if err := db.Callback().Create().Before("gorm:create").Register("tracing:before_create", func(db *gorm.DB) {
		startSpan(db, tracingClient, "INSERT")
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:before_create callback")
	}

	// After create
	if err := db.Callback().Create().After("gorm:create").Register("tracing:after_create", func(db *gorm.DB) {
		endSpan(db)
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:after_create callback")
	}
}

func registerUpdateCallbacks(db *gorm.DB, tracingClient observability_tracing.Client, logger *clients.Logger) {
	// Before update
	if err := db.Callback().Update().Before("gorm:update").Register("tracing:before_update", func(db *gorm.DB) {
		startSpan(db, tracingClient, "UPDATE")
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:before_update callback")
	}

	// After update
	if err := db.Callback().Update().After("gorm:update").Register("tracing:after_update", func(db *gorm.DB) {
		endSpan(db)
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:after_update callback")
	}
}

func registerDeleteCallbacks(db *gorm.DB, tracingClient observability_tracing.Client, logger *clients.Logger) {
	// Before delete
	if err := db.Callback().Delete().Before("gorm:delete").Register("tracing:before_delete", func(db *gorm.DB) {
		startSpan(db, tracingClient, "DELETE")
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:before_delete callback")
	}

	// After delete
	if err := db.Callback().Delete().After("gorm:delete").Register("tracing:after_delete", func(db *gorm.DB) {
		endSpan(db)
	}); err != nil {
		logger.WithError(context.Background(), err).Error("Failed to register tracing:after_delete callback")
	}
}

func startSpan(db *gorm.DB, tracingClient observability_tracing.Client, operation string) {
	ctx := db.Statement.Context
	if ctx == nil {
		return
	}

	// Extract table name
	tableName := db.Statement.Table
	if tableName == "" && db.Statement.Schema != nil {
		tableName = db.Statement.Schema.Table
	}

	// Create span name
	spanName := fmt.Sprintf("data.%s.%s", strings.ToLower(operation), tableName)

	// Start span
	spanCtx, span := tracingClient.StartSpan(ctx, spanName,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", operation),
			attribute.String("db.table", tableName),
		),
	)

	// Store span in GORM instance context
	db.InstanceSet(tracingClientKey, tracingClient)
	db.InstanceSet(tracingSpanKey, span)

	// Update context in statement
	db.Statement.Context = spanCtx
}

func endSpan(db *gorm.DB) {
	// Retrieve span from GORM instance
	spanVal, exists := db.InstanceGet(tracingSpanKey)
	if !exists {
		return
	}

	span, ok := spanVal.(trace.Span)
	if !ok {
		return
	}

	// Retrieve tracing client
	clientVal, exists := db.InstanceGet(tracingClientKey)
	if !exists {
		return
	}

	tracingClient, ok := clientVal.(observability_tracing.Client)
	if !ok {
		return
	}

	// Add row count if available
	if db.Statement.RowsAffected >= 0 {
		tracingClient.SetSpanAttribute(span, "db.rows_affected", db.Statement.RowsAffected)
	}

	// Add SQL query (only in development/debug mode to avoid PII leaks)
	// Uncomment if needed for debugging:
	// tracingClient.SetSpanAttribute(span, "db.statement", db.Statement.SQL.String())

	// Handle errors
	if db.Error != nil && db.Error != gorm.ErrRecordNotFound {
		tracingClient.SetSpanError(span, db.Error)
	}

	// End span
	tracingClient.EndSpan(span)
}
