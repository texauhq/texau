package data

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== TTL HARD DELETION OPERATIONS ====================

// modelTableMap maps model names to their GORM models for soft-delete queries.
// Models using gorm.DeletedAt are queried with Unscoped() to include soft-deleted records.
// Models using *time.Time for DeletedAt are queried with a manual WHERE clause.
var modelTableMap = map[string]struct {
	tableName   string
	usesGormDAt bool // true if model uses gorm.DeletedAt (auto-filtered by GORM)
}{
	"TableInstance": {tableName: "TableInstance", usesGormDAt: true},
	"TableColumn":   {tableName: "TableColumn", usesGormDAt: true},
	"TableRow":      {tableName: "TableRow", usesGormDAt: true},
	"Workspace":     {tableName: "Workspace", usesGormDAt: false},
	"TableTemplate": {tableName: "TableTemplate", usesGormDAt: false},
	"Prompt":        {tableName: "Prompt", usesGormDAt: false},
}

// GetSoftDeletedRecordsBefore returns IDs of soft-deleted records for a model
// where deletedAt is before the given time
func (m *postgresRepositoryManager) GetSoftDeletedRecordsBefore(ctx context.Context, modelName string, before time.Time) ([]string, error) {
	meta, ok := modelTableMap[modelName]
	if !ok {
		return nil, fmt.Errorf("unknown model for TTL deletion: %s", modelName)
	}

	var ids []string
	query := m.db.WithContext(ctx).Table(fmt.Sprintf(`"%s"`, meta.tableName))

	// Models using gorm.DeletedAt need Unscoped() to see soft-deleted records
	if meta.usesGormDAt {
		query = query.Unscoped()
	}

	err := query.
		Where(`"deletedAt" IS NOT NULL AND "deletedAt" <= ?`, before).
		Pluck("id", &ids).Error
	if err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"model_name": modelName,
			"before":     before,
		}).Error("Failed to get soft-deleted records")
		return nil, fmt.Errorf("failed to get soft-deleted records for %s: %w", modelName, err)
	}

	return ids, nil
}

// HardDeleteTableInstance permanently deletes a table instance and all its children
// (columns, rows, cell data). Skips if the record has been restored (deletedAt is null).
func (m *postgresRepositoryManager) HardDeleteTableInstance(ctx context.Context, id string) error {
	return m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)

		// Verify the table is still soft-deleted (may have been restored)
		var table models.TableInstance
		err := db.Unscoped().Where("id = ? AND \"deletedAt\" IS NOT NULL", id).First(&table).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				m.logger.WithFields(ctx, map[string]interface{}{
					"table_instance_id": id,
				}).Warn("TableInstance not found or already restored, skipping hard delete")
				return nil
			}
			return fmt.Errorf("failed to find table instance: %w", err)
		}

		// Get all columns for this table
		var columnIDs []string
		if err := db.Unscoped().Model(&models.TableColumn{}).
			Where(`"tableInstanceId" = ?`, id).
			Pluck("id", &columnIDs).Error; err != nil {
			return fmt.Errorf("failed to get column IDs: %w", err)
		}

		// Delete all cell data for these columns in batches
		if len(columnIDs) > 0 {
			if err := m.batchDeleteByField(txCtx, "CellData", "columnId", columnIDs); err != nil {
				return fmt.Errorf("failed to delete cell data by columns: %w", err)
			}
		}

		// Delete all rows in batches
		var rowIDs []string
		if err := db.Unscoped().Model(&models.TableRow{}).
			Where(`"tableInstanceId" = ?`, id).
			Pluck("id", &rowIDs).Error; err != nil {
			return fmt.Errorf("failed to get row IDs: %w", err)
		}

		if len(rowIDs) > 0 {
			if err := m.batchDeleteByField(txCtx, "TableRow", "id", rowIDs); err != nil {
				return fmt.Errorf("failed to delete rows: %w", err)
			}
		}

		// Delete all columns
		if len(columnIDs) > 0 {
			if err := db.Unscoped().Where("id IN ?", columnIDs).Delete(&models.TableColumn{}).Error; err != nil {
				return fmt.Errorf("failed to delete columns: %w", err)
			}
		}

		// Delete the table instance itself
		if err := db.Unscoped().Where("id = ?", id).Delete(&models.TableInstance{}).Error; err != nil {
			return fmt.Errorf("failed to delete table instance: %w", err)
		}

		m.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": id,
			"columns_deleted":   len(columnIDs),
			"rows_deleted":      len(rowIDs),
		}).Info("TableInstance hard deleted successfully")

		return nil
	})
}

// HardDeleteTableColumn permanently deletes a column and its cell data
func (m *postgresRepositoryManager) HardDeleteTableColumn(ctx context.Context, id string) error {
	return m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)

		// Verify the column is still soft-deleted (may have been restored)
		var column models.TableColumn
		err := db.Unscoped().Where("id = ? AND \"deletedAt\" IS NOT NULL", id).First(&column).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				m.logger.WithFields(ctx, map[string]interface{}{
					"column_id": id,
				}).Warn("TableColumn not found or already restored, skipping hard delete")
				return nil
			}
			return fmt.Errorf("failed to find table column: %w", err)
		}

		// Delete all cell data for this column in batches
		if err := m.batchDeleteByField(txCtx, "CellData", "columnId", []string{id}); err != nil {
			return fmt.Errorf("failed to delete cell data: %w", err)
		}

		// Delete the column
		if err := db.Unscoped().Where("id = ?", id).Delete(&models.TableColumn{}).Error; err != nil {
			return fmt.Errorf("failed to delete column: %w", err)
		}

		m.logger.WithFields(ctx, map[string]interface{}{
			"column_id": id,
		}).Info("TableColumn hard deleted successfully")

		return nil
	})
}

// HardDeleteTableRow permanently deletes a row and its cell data
func (m *postgresRepositoryManager) HardDeleteTableRow(ctx context.Context, id string) error {
	return m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)

		// Verify the row is still soft-deleted (may have been restored)
		var row models.TableRow
		err := db.Unscoped().Where("id = ? AND \"deletedAt\" IS NOT NULL", id).First(&row).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				m.logger.WithFields(ctx, map[string]interface{}{
					"row_id": id,
				}).Warn("TableRow not found or already restored, skipping hard delete")
				return nil
			}
			return fmt.Errorf("failed to find table row: %w", err)
		}

		// Delete all cell data for this row in batches
		if err := m.batchDeleteByField(txCtx, "CellData", "rowId", []string{id}); err != nil {
			return fmt.Errorf("failed to delete cell data: %w", err)
		}

		// Delete the row
		if err := db.Unscoped().Where("id = ?", id).Delete(&models.TableRow{}).Error; err != nil {
			return fmt.Errorf("failed to delete row: %w", err)
		}

		m.logger.WithFields(ctx, map[string]interface{}{
			"row_id": id,
		}).Info("TableRow hard deleted successfully")

		return nil
	})
}

// HardDeleteWorkspace permanently deletes a workspace
func (m *postgresRepositoryManager) HardDeleteWorkspace(ctx context.Context, id string) error {
	db := m.getDB(ctx)

	// Verify the workspace is still soft-deleted
	var workspace models.Workspace
	if err := db.Where("id = ? AND \"deletedAt\" IS NOT NULL", id).First(&workspace).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			m.logger.WithFields(ctx, map[string]interface{}{
				"workspace_id": id,
			}).Warn("Workspace not found or already restored, skipping hard delete")
			return nil
		}
		return fmt.Errorf("failed to find workspace: %w", err)
	}

	if err := db.Where("id = ?", id).Delete(&models.Workspace{}).Error; err != nil {
		return fmt.Errorf("failed to delete workspace: %w", err)
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"workspace_id": id,
	}).Info("Workspace hard deleted successfully")

	return nil
}

// HardDeleteTableTemplate permanently deletes a template
func (m *postgresRepositoryManager) HardDeleteTableTemplate(ctx context.Context, id string) error {
	db := m.getDB(ctx)

	// Verify the template is still soft-deleted
	var template models.TableTemplate
	if err := db.Where("id = ? AND \"deletedAt\" IS NOT NULL", id).First(&template).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			m.logger.WithFields(ctx, map[string]interface{}{
				"template_id": id,
			}).Warn("TableTemplate not found or already restored, skipping hard delete")
			return nil
		}
		return fmt.Errorf("failed to find template: %w", err)
	}

	if err := db.Where("id = ?", id).Delete(&models.TableTemplate{}).Error; err != nil {
		return fmt.Errorf("failed to delete template: %w", err)
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"template_id": id,
	}).Info("TableTemplate hard deleted successfully")

	return nil
}

// HardDeletePrompt permanently deletes a prompt
func (m *postgresRepositoryManager) HardDeletePrompt(ctx context.Context, id string) error {
	db := m.getDB(ctx)

	// Verify the prompt is still soft-deleted
	var prompt models.Prompt
	if err := db.Where("id = ? AND \"deletedAt\" IS NOT NULL", id).First(&prompt).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			m.logger.WithFields(ctx, map[string]interface{}{
				"prompt_id": id,
			}).Warn("Prompt not found or already restored, skipping hard delete")
			return nil
		}
		return fmt.Errorf("failed to find prompt: %w", err)
	}

	if err := db.Where("id = ?", id).Delete(&models.Prompt{}).Error; err != nil {
		return fmt.Errorf("failed to delete prompt: %w", err)
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"prompt_id": id,
	}).Info("Prompt hard deleted successfully")

	return nil
}

// batchDeleteByField deletes records from a table in batches of 1000,
// filtering by a specific field matching any of the given values
func (m *postgresRepositoryManager) batchDeleteByField(ctx context.Context, tableName string, fieldName string, fieldValues []string) error {
	db := m.getDB(ctx)
	batchSize := 1000

	for {
		// Find a batch of IDs to delete
		var batchIDs []string
		err := db.Table(fmt.Sprintf(`"%s"`, tableName)).
			Where(fmt.Sprintf(`"%s" IN ?`, fieldName), fieldValues).
			Limit(batchSize).
			Pluck("id", &batchIDs).Error
		if err != nil {
			return fmt.Errorf("failed to find %s records: %w", tableName, err)
		}

		if len(batchIDs) == 0 {
			break
		}

		// Delete this batch
		if err := db.Table(fmt.Sprintf(`"%s"`, tableName)).
			Where("id IN ?", batchIDs).
			Delete(nil).Error; err != nil {
			return fmt.Errorf("failed to delete %s batch: %w", tableName, err)
		}

		m.logger.WithFields(ctx, map[string]interface{}{
			"table":         tableName,
			"batch_deleted": len(batchIDs),
		}).Debug("Batch delete completed")

		if len(batchIDs) < batchSize {
			break
		}
	}

	return nil
}
