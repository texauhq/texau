package data

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== TABLE INSTANCE OPERATIONS ====================
func (m *postgresRepositoryManager) GetWorkspaceTablesWithPagination(ctx context.Context, workspaceID string, page int, limit int, search string, workbookID string, sortBy string, sortOrder string) ([]models.TableInstance, int, map[string]map[string]int, error) {
	var tables []models.TableInstance
	var total int64

	offset := (page - 1) * limit

	// Get total count
	countQuery := m.db.WithContext(ctx).
		Model(&models.TableInstance{}).
		Where("\"workspaceId\" = ? AND \"deletedAt\" IS NULL AND \"isPreview\" = ?", workspaceID, false)

	if workbookID != "" {
		countQuery = countQuery.Where("\"workbookId\" = ?", workbookID)
	}

	if search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" {
			searchPattern := "%" + searchLower + "%"
			escapedSearch := regexp.QuoteMeta(searchLower)

			// Handle singular/plural forms
			var regexPattern string
			if strings.HasSuffix(searchLower, "s") && len(searchLower) > 1 {
				singular := strings.TrimSuffix(searchLower, "s")
				escapedSingular := regexp.QuoteMeta(singular)
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSingular, escapedSingular)
			} else {
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSearch, escapedSearch)
			}

			// Fuzzy search for queries with 3+ characters
			if len(searchLower) >= 3 {
				countQuery = countQuery.Where(
					"LOWER(\"name\") ILIKE ? OR LOWER(\"name\") ~* ? OR "+
						"word_similarity(?, LOWER(\"name\")) > 0.3 OR "+
						"similarity(LOWER(\"name\"), ?) > 0.3",
					searchPattern, regexPattern,
					searchLower, searchLower,
				)
			} else {
				// For short queries, use only exact and regex matching
				countQuery = countQuery.Where(
					"LOWER(\"name\") ILIKE ? OR LOWER(\"name\") ~* ?",
					searchPattern, regexPattern,
				)
			}
		}
	}

	if err := countQuery.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count workspace tables")
		return nil, 0, nil, fmt.Errorf("failed to count tables: %w", err)
	}
	// Get paginated tables with user relations only (columns removed for performance)
	// Loading columns with all their JSON configs (processorConfig, datasourceConfig, etc.) is very slow
	// For list view, we only need column count which can be queried separately if needed
	findQuery := m.db.WithContext(ctx).
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Preload("Workbook").
		Where("\"workspaceId\" = ? AND \"deletedAt\" IS NULL AND \"isPreview\" = ?", workspaceID, false)

	if workbookID != "" {
		findQuery = findQuery.Where("\"workbookId\" = ?", workbookID)
	}

	if search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" {
			searchPattern := "%" + searchLower + "%"
			escapedSearch := regexp.QuoteMeta(searchLower)

			// Handle singular/plural forms
			var regexPattern string
			if strings.HasSuffix(searchLower, "s") && len(searchLower) > 1 {
				singular := strings.TrimSuffix(searchLower, "s")
				escapedSingular := regexp.QuoteMeta(singular)
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSingular, escapedSingular)
			} else {
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSearch, escapedSearch)
			}

			// Fuzzy search for queries with 3+ characters
			if len(searchLower) >= 3 {
				findQuery = findQuery.Where(
					"LOWER(\"name\") ILIKE ? OR LOWER(\"name\") ~* ? OR "+
						"word_similarity(?, LOWER(\"name\")) > 0.3 OR "+
						"similarity(LOWER(\"name\"), ?) > 0.3",
					searchPattern, regexPattern,
					searchLower, searchLower,
				)
				// Add relevance sorting
				findQuery = findQuery.Order(gorm.Expr(
					"GREATEST(word_similarity(?, LOWER(\"name\")), similarity(LOWER(\"name\"), ?)) DESC",
					searchLower, searchLower,
				))
			} else {
				// For short queries, use only exact and regex matching
				findQuery = findQuery.Where(
					"LOWER(\"name\") ILIKE ? OR LOWER(\"name\") ~* ?",
					searchPattern, regexPattern,
				)
			}
		}
	}

	allowedSortFields := map[string]string{
		"createdAt": "\"createdAt\"",
		"updatedAt": "\"updatedAt\"",
		"name":      "\"name\"",
	}
	col, ok := allowedSortFields[sortBy]
	if !ok {
		col = "\"updatedAt\""
	}
	order := "DESC"
	if sortOrder == "asc" {
		order = "ASC"
	}

	if err := findQuery.
		Order(col + " " + order).
		Offset(offset).
		Limit(limit).
		Find(&tables).Error; err != nil {

		m.logger.WithError(ctx, err).Error("Failed to get workspace tables")
		return nil, 0, nil, fmt.Errorf("failed to get tables: %w", err)
	}
	// Collect table IDs and initialize countData
	countData := make(map[string]map[string]int)
	tableIDs := make([]string, len(tables))
	for i, table := range tables {
		tableIDs[i] = table.ID
		countData[table.ID] = map[string]int{
			"columns": 0,
			"rows":    0,
		}
	}

	if len(tableIDs) > 0 {
		// Get column counts using GROUP BY
		var columnCounts []struct {
			TableInstanceID string `gorm:"column:tableInstanceId"`
			Count           int    `gorm:"column:count"`
		}
		if err := m.db.WithContext(ctx).Model(&models.TableColumn{}).
			Select("\"tableInstanceId\", COUNT(*) as count").
			Where("\"tableInstanceId\" IN ? AND \"deletedAt\" IS NULL", tableIDs).
			Group("\"tableInstanceId\"").
			Scan(&columnCounts).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to count table columns")
			return nil, 0, nil, fmt.Errorf("failed to count table columns: %w", err)
		}

		// Get row counts using GROUP BY
		var rowCounts []struct {
			TableInstanceID string `gorm:"column:tableInstanceId"`
			Count           int    `gorm:"column:count"`
		}
		if err := m.db.WithContext(ctx).Model(&models.TableRow{}).
			Select("\"tableInstanceId\", COUNT(*) as count").
			Where("\"tableInstanceId\" IN ? AND \"deletedAt\" IS NULL", tableIDs).
			Group("\"tableInstanceId\"").
			Scan(&rowCounts).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to count table rows")
			return nil, 0, nil, fmt.Errorf("failed to count table rows: %w", err)
		}

		// Populate countData from column counts
		for _, cc := range columnCounts {
			countData[cc.TableInstanceID]["columns"] = cc.Count
		}

		// Populate row counts
		for _, rc := range rowCounts {
			countData[rc.TableInstanceID]["rows"] = rc.Count
		}
	}

	return tables, int(total), countData, nil
}

// GetTableRowAndColumnCountsByTableIDs returns row and column counts for each table ID.
// Result map: tableID → {"rows": N, "columns": M}
func (m *postgresRepositoryManager) GetTableRowAndColumnCountsByTableIDs(ctx context.Context, tableIDs []string) (map[string]map[string]int, error) {
	countData := make(map[string]map[string]int, len(tableIDs))
	for _, id := range tableIDs {
		countData[id] = map[string]int{"rows": 0, "columns": 0}
	}
	if len(tableIDs) == 0 {
		return countData, nil
	}

	var columnCounts []struct {
		TableInstanceID string `gorm:"column:tableInstanceId"`
		Count           int    `gorm:"column:count"`
	}
	if err := m.getDB(ctx).Model(&models.TableColumn{}).
		Select("\"tableInstanceId\", COUNT(*) as count").
		Where("\"tableInstanceId\" IN ? AND \"deletedAt\" IS NULL", tableIDs).
		Group("\"tableInstanceId\"").
		Scan(&columnCounts).Error; err != nil {
		return nil, fmt.Errorf("failed to count table columns: %w", err)
	}

	var rowCounts []struct {
		TableInstanceID string `gorm:"column:tableInstanceId"`
		Count           int    `gorm:"column:count"`
	}
	if err := m.getDB(ctx).Model(&models.TableRow{}).
		Select("\"tableInstanceId\", COUNT(*) as count").
		Where("\"tableInstanceId\" IN ? AND \"deletedAt\" IS NULL", tableIDs).
		Group("\"tableInstanceId\"").
		Scan(&rowCounts).Error; err != nil {
		return nil, fmt.Errorf("failed to count table rows: %w", err)
	}

	for _, cc := range columnCounts {
		countData[cc.TableInstanceID]["columns"] = cc.Count
	}
	for _, rc := range rowCounts {
		countData[rc.TableInstanceID]["rows"] = rc.Count
	}
	return countData, nil
}

func (m *postgresRepositoryManager) GetWorkspaceTableCount(ctx context.Context, workspaceID string) (int64, error) {
	var total int64
	if err := m.getDB(ctx).Model(&models.TableInstance{}).
		Where("\"workspaceId\" = ? AND \"deletedAt\" IS NULL AND \"isPreview\" = ?", workspaceID, false).
		Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count workspace tables")
		return 0, fmt.Errorf("failed to count tables: %w", err)
	}
	return total, nil

}
func (m *postgresRepositoryManager) CreateTable(ctx context.Context, table *models.TableInstance) error {
	if err := m.getDB(ctx).Create(table).Error; err != nil {
		var workbookID string
		if table.WorkbookID != nil {
			workbookID = *table.WorkbookID
		}
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":     table.ID,
			"table_name":   table.Name,
			"workspace_id": table.WorkspaceID,
			"workbook_id":  workbookID,
		}).Error("Failed to create table")
		return fmt.Errorf("failed to create table: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	var table models.TableInstance
	query := m.db.WithContext(ctx).Where("id = ? AND \"deletedAt\" IS NULL", id)

	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}

	if err := query.First(&table).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, ErrTableNotFound
		}
		m.logger.WithError(ctx, err).Error("Failed to get table by ID")
		return nil, fmt.Errorf("failed to get table by ID: %w", err)
	}
	return &table, nil
}

func (m *postgresRepositoryManager) GetTableByIDWithColumns(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	var table models.TableInstance
	query := m.db.WithContext(ctx).
		Preload("Workbook").
		Preload("Columns", "\"deletedAt\" IS NULL", func(db *gorm.DB) *gorm.DB {
			return db.Preload("WaterfallGroup").Order("\"columnOrder\" ASC")
		}).
		Where("id = ? AND \"deletedAt\" IS NULL", id)

	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}

	if err := query.First(&table).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("table not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get table with columns")
		return nil, fmt.Errorf("failed to get table with columns: %w", err)
	}
	return &table, nil
}

func (m *postgresRepositoryManager) UpdateTable(ctx context.Context, id string, workspaceID string, updates map[string]interface{}) error {
	query := m.getDB(ctx).Model(&models.TableInstance{}).Where("id = ?", id)

	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}

	if err := query.Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update table")
		return fmt.Errorf("failed to update table: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) DeleteTable(ctx context.Context, id string, workspaceID string, hard bool) ([]string, error) {
	now := time.Now()
	pastDate := now.AddDate(0, 0, -30) // 30 days ago for hard delete

	deletedAt := now
	if hard {
		deletedAt = pastDate
	}

	var cancelled []string
	err := m.WithTransaction(ctx, func(txCtx context.Context) error {
		tx := m.getDB(txCtx)

		// Update table - only if it's not a preview table and belongs to workspace
		result := tx.Model(&models.TableInstance{}).
			Where("id = ? AND \"workspaceId\" = ? AND \"isPreview\" = ?", id, workspaceID, false).
			Update("deletedAt", deletedAt)
		if result.Error != nil {
			m.logger.WithError(ctx, result.Error).Error("Failed to delete table")
			return fmt.Errorf("failed to delete table: %w", result.Error)
		}

		// No rows affected: the table is a preview, does not exist, or is not in the workspace
		if result.RowsAffected == 0 {
			return fmt.Errorf("cannot delete preview tables, table not found, or table not in workspace")
		}
		// Update columns
		if err := tx.Model(&models.TableColumn{}).
			Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", id).
			Update("deletedAt", deletedAt).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to delete table columns")
			return fmt.Errorf("failed to delete table columns: %w", err)
		}

		jobIDs, err := m.disableDeletedTableWork(txCtx, []models.TableInstance{{ID: id}})
		cancelled = jobIDs
		return err
	})
	if err != nil {
		return nil, err
	}
	return cancelled, nil
}

// RestoreTable brings back a soft-deleted table of the workspace and the columns that were
// deleted with it. Columns deleted on their own before the table stay deleted. It returns an
// error wrapping gorm.ErrRecordNotFound when the workspace has no deleted table with this id.
func (m *postgresRepositoryManager) RestoreTable(ctx context.Context, id string, workspaceID string) error {
	return m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)

		// Only non-preview tables deleted inside the trash window can come back.
		since := time.Now().Add(-TrashRetention)
		var table models.TableInstance
		deletedTable := db.Unscoped().Select("workbookId").
			Where(`id = ? AND "workspaceId" = ? AND "deletedAt" >= ? AND "isPreview" = false`, id, workspaceID, since)
		if err := deletedTable.Take(&table).Error; err != nil {
			return fmt.Errorf("load deleted table: %w", err)
		}
		if table.WorkbookID != nil {
			// Acquire the parent before the child, in the same order as workbook delete and restore.
			if _, err := m.LockWorkbookForUpdate(txCtx, *table.WorkbookID, workspaceID); err != nil {
				return fmt.Errorf("restore table under live workbook: %w", err)
			}
		}
		if err := deletedTable.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(`"workbookId" IS NOT DISTINCT FROM ?`, table.WorkbookID).Take(&models.TableInstance{}).Error; err != nil {
			return fmt.Errorf("lock deleted table: %w", err)
		}

		// Columns first, while the table's deletedAt still tells us which ones went with it.
		// The table stores milliseconds and the columns microseconds, so match within a second.
		if err := db.Exec(`
			UPDATE "TableColumn" c SET "deletedAt" = NULL
			FROM "TableInstance" t
			WHERE t.id = ? AND t."workspaceId" = ? AND t."deletedAt" IS NOT NULL
			  AND t."isPreview" = false AND t."deletedAt" >= ?
			  AND c."tableInstanceId" = t.id
			  AND c."deletedAt" BETWEEN t."deletedAt" - interval '1 second' AND t."deletedAt" + interval '1 second'`,
			id, workspaceID, since).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to restore table columns")
			return fmt.Errorf("failed to restore table columns: %w", err)
		}

		result := db.Exec(`UPDATE "TableInstance" SET "deletedAt" = NULL WHERE id = ? AND "workspaceId" = ? AND "deletedAt" IS NOT NULL AND "isPreview" = false AND "deletedAt" >= ?`,
			id, workspaceID, since)
		if result.Error != nil {
			m.logger.WithError(ctx, result.Error).Error("Failed to restore table")
			return fmt.Errorf("failed to restore table: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("deleted table not found: %w", gorm.ErrRecordNotFound)
		}
		return nil
	})
}

// GetTableWithColumnCount retrieves a table and its column count in a single database round-trip.
// Uses a subquery for column count instead of Preload("Columns") to avoid loading
// full column rows with heavy JSONB config fields just to count them.
func (m *postgresRepositoryManager) GetTableWithColumnCount(ctx context.Context, tableID string, workspaceID string) (*models.TableInstance, int, error) {
	type tableWithCount struct {
		models.TableInstance
		ColumnCount int `gorm:"column:column_count"`
	}

	var result tableWithCount
	err := m.db.WithContext(ctx).
		Table("\"TableInstance\"").
		Select("\"TableInstance\".*, (SELECT COUNT(*) FROM \"TableColumn\" WHERE \"tableInstanceId\" = \"TableInstance\".id AND \"deletedAt\" IS NULL) as column_count").
		Where("\"TableInstance\".id = ? AND \"TableInstance\".\"workspaceId\" = ?", tableID, workspaceID).
		Take(&result).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, 0, fmt.Errorf("table not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get table with column count")
		return nil, 0, fmt.Errorf("failed to get table: %w", err)
	}

	return &result.TableInstance, result.ColumnCount, nil
}

func (m *postgresRepositoryManager) TableExistsByNameInWorkbook(ctx context.Context, workbookID string, tableName string) (bool, error) {
	var count int64
	err := m.db.WithContext(ctx).
		Unscoped().
		Model(&models.TableInstance{}).
		Where("\"workbookId\" = ? AND name = ?", workbookID, tableName).
		Count(&count).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to check table existence by name in workbook")
		return false, fmt.Errorf("failed to check table existence in workbook: %w", err)
	}

	return count > 0, nil
}
