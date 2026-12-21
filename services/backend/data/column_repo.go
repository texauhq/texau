package data

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== TABLE COLUMN OPERATIONS ====================

func (m *postgresRepositoryManager) DeleteTableColumn(ctx context.Context, tableID string, columnID string) error {
	// Soft delete the column
	if err := m.getDB(ctx).
		Where("id = ? AND \"tableInstanceId\" = ?", columnID, tableID).
		Delete(&models.TableColumn{}).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete table column")
		return fmt.Errorf("failed to delete column: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetDeletedColumnsByTableID(ctx context.Context, tableID string, since time.Time) ([]models.TableColumn, error) {
	var cols []models.TableColumn
	// TableColumn."deletedAt" is timestamp without time zone (UTC wall clock), so normalize since to UTC.
	if err := m.getDB(ctx).Unscoped().
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NOT NULL AND (\"deletedAt\" AT TIME ZONE 'UTC') >= ?", tableID, since.UTC()).
		Order("\"deletedAt\" DESC").
		Find(&cols).Error; err != nil {
		return nil, fmt.Errorf("failed to list deleted columns: %w", err)
	}
	return cols, nil
}

func (m *postgresRepositoryManager) GetColumnByIDUnscoped(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	var col models.TableColumn
	if err := m.getDB(ctx).Unscoped().
		Where("id = ? AND \"tableInstanceId\" = ?", columnID, tableID).
		First(&col).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get column unscoped: %w", err)
	}
	return &col, nil
}

func (m *postgresRepositoryManager) RestoreTableColumn(ctx context.Context, tableID string, columnID string) error {
	res := m.getDB(ctx).Unscoped().
		Model(&models.TableColumn{}).
		Where("id = ? AND \"tableInstanceId\" = ?", columnID, tableID).
		Updates(map[string]interface{}{
			"deletedAt":       nil,
			"deletedMetadata": nil,
			"updatedAt":       time.Now().UTC(),
		})
	if res.Error != nil {
		return fmt.Errorf("failed to restore table column: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *postgresRepositoryManager) GetColumnByID(ctx context.Context, columnID string) (*models.TableColumn, error) {
	var column models.TableColumn
	if err := m.getDB(ctx).Where("id = ? AND \"deletedAt\" IS NULL", columnID).First(&column).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("column not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get column by ID")
		return nil, fmt.Errorf("failed to get column by ID: %w", err)
	}
	return &column, nil
}

func (m *postgresRepositoryManager) CreateTableColumn(ctx context.Context, column *models.TableColumn) error {
	return m.inTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)
		if err := db.Create(column).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to create table column")
			return fmt.Errorf("failed to create table column: %w", err)
		}
		return touchParentWorkbooks(db, []string{column.TableInstanceID})
	})
}

// touchParentWorkbooks sets "Last edited" on the workbooks that own the given tables.
func touchParentWorkbooks(db *gorm.DB, tableIDs []string) error {
	parent := db.Model(&models.TableInstance{}).Select(`"workbookId"`).Where("id IN ?", tableIDs)
	if err := db.Model(&models.Workbook{}).Where("id IN (?)", parent).UpdateColumn("updatedAt", time.Now()).Error; err != nil {
		return fmt.Errorf("update workbook edit time: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) UpdateTableColumn(ctx context.Context, columnID string, updates map[string]interface{}) error {
	if err := m.getDB(ctx).Model(&models.TableColumn{}).Where("id = ?", columnID).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update table column")
		return fmt.Errorf("failed to update table column: %w", err)
	}
	return nil
}

// BulkUpdateColumnVisibility updates the isVisible field for multiple columns in a table.
// If columnIDs is empty, it updates all non-deleted columns in the table.
func (m *postgresRepositoryManager) BulkUpdateColumnVisibility(ctx context.Context, tableID string, columnIDs []string, isVisible bool) error {
	query := m.db.WithContext(ctx).Model(&models.TableColumn{}).
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableID)
	if len(columnIDs) > 0 {
		query = query.Where("id IN ?", columnIDs)
	}
	if err := query.Update("isVisible", isVisible).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to bulk update column visibility")
		return fmt.Errorf("failed to bulk update column visibility: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetColumnByTableIDAndColumnID(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	var column models.TableColumn
	// getDB: inside a transaction this sees the transaction's own writes, as GetColumnByID does.
	if err := m.getDB(ctx).Where("id = ? AND \"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", columnID, tableID).First(&column).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("column not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get column by table ID and column ID")
		return nil, fmt.Errorf("failed to get column by table ID and column ID: %w", err)
	}
	return &column, nil
}

func (m *postgresRepositoryManager) GetColumnByTableIDAndDisplayName(ctx context.Context, tableID string, displayName string) (*models.TableColumn, error) {
	var column models.TableColumn
	// Use LOWER() for case-insensitive comparison - "Phone" and "phone" are considered duplicates
	if err := m.db.WithContext(ctx).Where("\"tableInstanceId\" = ? AND LOWER(\"displayName\") = LOWER(?) AND \"deletedAt\" IS NULL", tableID, displayName).First(&column).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get column by table ID and display name")
		return nil, fmt.Errorf("failed to get column by table ID and display name: %w", err)
	}
	return &column, nil
}

func (m *postgresRepositoryManager) GetMaxColumnOrder(ctx context.Context, tableID string) (int, error) {
	var maxOrder int
	err := m.getDB(ctx).
		Model(&models.TableColumn{}).
		Where("\"tableInstanceId\" = ?", tableID).
		Select("COALESCE(MAX(\"columnOrder\"), -1) + 1").
		Scan(&maxOrder).Error
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get max column order")
		return 0, fmt.Errorf("failed to get max column order: %w", err)
	}
	return maxOrder, nil
}

// ReorderColumnsOnInsertByCount shifts existing columns by a given count (for bulk inserts)
func (m *postgresRepositoryManager) ReorderColumnsOnInsertByCount(ctx context.Context, tableID string, newColumnOrder int, count int) error {
	if count <= 0 {
		return nil
	}
	// Increment columnOrder of existing columns that are >= newColumnOrder by the count
	if err := m.getDB(ctx).
		Model(&models.TableColumn{}).
		Where("\"tableInstanceId\" = ? AND \"columnOrder\" >= ? AND \"deletedAt\" IS NULL", tableID, newColumnOrder).
		Update("\"columnOrder\"", gorm.Expr("\"columnOrder\" + ?", count)).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to reorder columns on insert by count")
		return fmt.Errorf("failed to reorder columns on insert by count: %w", err)
	}
	return nil
}

// CountColumnsByNames counts the number of columns with the given names in a table
func (m *postgresRepositoryManager) CountColumnsByNames(ctx context.Context, tableID string, columnNames []string) (int, error) {
	var count int64
	err := m.db.WithContext(ctx).
		Model(&models.TableColumn{}).
		Where("\"tableInstanceId\" = ? AND \"columnName\" IN ?", tableID, columnNames).
		Count(&count).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count columns by names")
		return 0, fmt.Errorf("failed to count columns by names: %w", err)
	}

	return int(count), nil
}

// CountColumnsByType counts the number of columns with a given type in a table
func (m *postgresRepositoryManager) CountColumnsByType(ctx context.Context, tableID string, columnType string) (int, error) {
	var count int64
	err := m.db.WithContext(ctx).
		Model(&models.TableColumn{}).
		Where("\"tableInstanceId\" = ? AND \"columnType\" = ? AND \"deletedAt\" IS NULL", tableID, columnType).
		Count(&count).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count columns by type")
		return 0, fmt.Errorf("failed to count columns by type: %w", err)
	}

	return int(count), nil
}

// BulkCreateTableColumns creates multiple table columns in a single batch
func (m *postgresRepositoryManager) BulkCreateTableColumns(ctx context.Context, columns []models.TableColumn) error {
	if len(columns) == 0 {
		return nil
	}
	return m.inTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)
		if err := db.Create(&columns).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to bulk create table columns")
			return fmt.Errorf("failed to bulk create table columns: %w", err)
		}
		tableIDs := make([]string, len(columns))
		for i := range columns {
			tableIDs[i] = columns[i].TableInstanceID
		}
		return touchParentWorkbooks(db, tableIDs)
	})
}

// GetColumnsByIDs retrieves columns by their IDs for a specific table instance
func (m *postgresRepositoryManager) GetColumnsByIDs(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error) {
	var columns []models.TableColumn
	if err := m.db.WithContext(ctx).
		Where("id IN ? AND \"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", columnIDs, tableInstanceID).
		Find(&columns).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get columns by IDs")
		return nil, fmt.Errorf("failed to get columns by IDs: %w", err)
	}
	return columns, nil
}

// GetColumnsByParentColumnID retrieves all columns that have the specified parent column ID
func (m *postgresRepositoryManager) GetColumnsByParentColumnID(ctx context.Context, tableID string, parentColumnID string) ([]models.TableColumn, error) {
	var columns []models.TableColumn
	if err := m.db.WithContext(ctx).
		Where("\"parentColumnId\" = ? AND \"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", parentColumnID, tableID).
		Find(&columns).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get columns by parent column ID")
		return nil, fmt.Errorf("failed to get columns by parent column ID: %w", err)
	}
	return columns, nil
}

// GetColumnsByWaterfallGroupID retrieves all columns that belong to the specified waterfall group
func (m *postgresRepositoryManager) GetColumnsByWaterfallGroupID(ctx context.Context, tableID string, waterfallGroupID string) ([]models.TableColumn, error) {
	var columns []models.TableColumn
	if err := m.getDB(ctx).
		Where("\"waterfallGroupId\" = ? AND \"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", waterfallGroupID, tableID).
		Find(&columns).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get columns by waterfall group ID")
		return nil, fmt.Errorf("failed to get columns by waterfall group ID: %w", err)
	}
	return columns, nil
}

// ColumnFilters defines optional filters for column queries
type ColumnFilters struct {
	ColumnType  string
	ColumnTypes []string
	OnlyIDs     bool
	Limit       int
}

// GetAllTableColumns retrieves all non-deleted columns for a table
// If workspaceID is provided, validates workspace ownership via JOIN
func (m *postgresRepositoryManager) GetAllTableColumns(ctx context.Context, tableID string, workspaceID string, filters *ColumnFilters) ([]models.TableColumn, error) {
	var columns []models.TableColumn
	query := m.getDB(ctx).
		Model(&models.TableColumn{}).
		Joins("INNER JOIN \"TableInstance\" ON \"TableColumn\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableColumn\".\"tableInstanceId\" = ? AND \"TableColumn\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		query = query.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if filters != nil {
		if len(filters.ColumnTypes) > 0 {
			query = query.Where("\"TableColumn\".\"columnType\" IN ?", filters.ColumnTypes)
		} else if filters.ColumnType != "" {
			query = query.Where("\"TableColumn\".\"columnType\" = ?", filters.ColumnType)
		}
		if filters.OnlyIDs {
			query = query.Select("\"TableColumn\".id")
		}
		if filters.Limit > 0 {
			query = query.Limit(filters.Limit)
		}
	}

	if err := query.Order("\"TableColumn\".\"columnOrder\" ASC").Find(&columns).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get all table columns")
		return nil, fmt.Errorf("failed to get all table columns: %w", err)
	}
	return columns, nil
}

// GetTableColumnNameMetadata retrieves only fields required for naming/order operations.
// This is intentionally lighter than GetAllTableColumns and avoids loading heavy JSON configs.
func (m *postgresRepositoryManager) GetTableColumnNameMetadata(ctx context.Context, tableID string, workspaceID string) ([]models.TableColumn, error) {
	var columns []models.TableColumn
	query := m.getDB(ctx).
		Model(&models.TableColumn{}).
		Select("\"TableColumn\".id, \"TableColumn\".\"columnName\", \"TableColumn\".\"displayName\", \"TableColumn\".\"columnOrder\"").
		Joins("INNER JOIN \"TableInstance\" ON \"TableColumn\".\"tableInstanceId\" = \"TableInstance\".id").
		Where("\"TableColumn\".\"tableInstanceId\" = ? AND \"TableColumn\".\"deletedAt\" IS NULL", tableID).
		Where("\"TableInstance\".\"deletedAt\" IS NULL")

	if workspaceID != "" {
		query = query.Where("\"TableInstance\".\"workspaceId\" = ?", workspaceID)
	}

	if err := query.Order("\"TableColumn\".\"columnOrder\" ASC").Find(&columns).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get table column name metadata")
		return nil, fmt.Errorf("failed to get table column name metadata: %w", err)
	}

	return columns, nil
}

// GetAllActionColumnsCount retrieves the count of effective action cells to be processed
// For waterfall derived columns (which have parentColumnId), it counts the unique parent once
// For standalone action columns (without parentColumnId), it counts each one individually
// This is because a waterfall with 3 child actions only processes 1 at a time
func (m *postgresRepositoryManager) GetAllActionColumnsCount(ctx context.Context, tableID string) (int64, error) {
	var count int64

	// Count unique parentColumnIds (for waterfall derived columns) + standalone action columns
	err := m.db.WithContext(ctx).
		Model(&models.TableColumn{}).
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL AND \"actionId\" IS NOT NULL AND \"columnType\" = 'processor'", tableID).
		Select("COUNT(DISTINCT CASE WHEN \"parentColumnId\" IS NOT NULL THEN \"parentColumnId\" END) + COUNT(CASE WHEN \"parentColumnId\" IS NULL THEN 1 END)").
		Scan(&count).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get all action columns")
		return 0, fmt.Errorf("failed to get all action columns: %w", err)
	}

	return count, nil
}

// ==================== WATERFALL GROUP OPERATIONS ====================

func (m *postgresRepositoryManager) CreateWaterfallGroup(ctx context.Context, group *models.WaterfallGroup) error {
	if err := m.getDB(ctx).Create(group).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create waterfall group")
		return fmt.Errorf("failed to create waterfall group: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetWaterfallGroupByID(ctx context.Context, id string) (*models.WaterfallGroup, error) {
	var group models.WaterfallGroup
	if err := m.db.WithContext(ctx).
		Preload("TableColumns", func(db *gorm.DB) *gorm.DB {
			return db.Order("\"columnOrder\" ASC")
		}).
		Where("id = ?", id).
		First(&group).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("waterfall group not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get waterfall group by ID")
		return nil, fmt.Errorf("failed to get waterfall group by ID: %w", err)
	}
	return &group, nil
}

func (m *postgresRepositoryManager) UpdateWaterfallGroup(ctx context.Context, id string, updates map[string]interface{}) error {
	if err := m.getDB(ctx).Model(&models.WaterfallGroup{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update waterfall group")
		return fmt.Errorf("failed to update waterfall group: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) DeleteWaterfallGroup(ctx context.Context, id string) error {
	if err := m.db.WithContext(ctx).Where("id = ?", id).Delete(&models.WaterfallGroup{}).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete waterfall group")
		return fmt.Errorf("failed to delete waterfall group: %w", err)
	}
	return nil
}
