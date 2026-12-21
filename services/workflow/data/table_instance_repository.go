package data

import (
	"context"
	"fmt"
)

// TableInstance represents the TableInstance table structure
type TableInstance struct {
	ID     string `gorm:"column:id;primaryKey"`
	Status string `gorm:"column:status"`
}

// TableName specifies the table name for GORM
func (TableInstance) TableName() string {
	return "TableInstance"
}

// UpdateTableInstanceStatus updates the status of a table instance
func (m *PostgresManager) UpdateTableInstanceStatus(ctx context.Context, tableInstanceID string, status string) error {
	// Start tracing span
	spanCtx, span := m.startDataOperationSpan(ctx, "update_table_instance_status")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.table_instance_id", tableInstanceID)
	m.setSpanAttribute(span, "db.status", status)

	if tableInstanceID == "" {
		return fmt.Errorf("table instance ID is required for update")
	}

	if status == "" {
		return fmt.Errorf("status is required for update")
	}

	// Perform atomic update
	result := m.DB.WithContext(ctx).
		Model(&TableInstance{}).
		Where("id = ?", tableInstanceID).
		Update("status", status)

	if result.Error != nil {
		m.Logger.WithError(ctx, result.Error).WithFields(map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"status":            status,
		}).Error("Failed to update TableInstance status")
		m.setSpanError(span, result.Error)
		return fmt.Errorf("failed to update table instance status: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("table instance with ID %s not found", tableInstanceID)
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"status":            status,
	}).Info("Successfully updated TableInstance status")

	return nil
}
