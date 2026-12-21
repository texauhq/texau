package data

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== WORKBOOK OPERATIONS ====================

func (m *postgresRepositoryManager) CreateWorkbook(ctx context.Context, workbook *models.Workbook) error {
	return m.getDB(ctx).Create(workbook).Error
}

func (m *postgresRepositoryManager) GetWorkbookByID(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error) {
	var workbook models.Workbook
	query := m.db.WithContext(ctx).
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Where(`id = ? AND "deletedAt" IS NULL`, workbookID)
	if workspaceID != "" {
		query = query.Where(`"workspaceId" = ?`, workspaceID)
	}
	if err := query.First(&workbook).Error; err != nil {
		return nil, fmt.Errorf("workbook not found: %w", err)
	}
	return &workbook, nil
}

// LockWorkbookForUpdate takes a FOR UPDATE row lock on the parent Workbook inside a transaction.
func (m *postgresRepositoryManager) LockWorkbookForUpdate(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error) {
	var workbook models.Workbook
	query := m.getDB(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(`id = ? AND "deletedAt" IS NULL`, workbookID)
	if workspaceID != "" {
		query = query.Where(`"workspaceId" = ?`, workspaceID)
	}
	if err := query.First(&workbook).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, fmt.Errorf("failed to lock workbook for update: %w", err)
	}
	return &workbook, nil
}

func (m *postgresRepositoryManager) GetWorkbookWithTables(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error) {
	var workbook models.Workbook
	query := m.db.WithContext(ctx).
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Where(`id = ? AND "deletedAt" IS NULL`, workbookID)
	if workspaceID != "" {
		query = query.Where(`"workspaceId" = ?`, workspaceID)
	}
	err := query.Preload("Tables", func(db *gorm.DB) *gorm.DB {
		return db.Where(`"deletedAt" IS NULL`).Order(`"workbookOrder" ASC`)
	}).First(&workbook).Error
	if err != nil {
		return nil, fmt.Errorf("workbook not found: %w", err)
	}
	return &workbook, nil
}

func (m *postgresRepositoryManager) GetWorkspaceWorkbooks(ctx context.Context, workspaceID string, page int, limit int, search string, sortBy string, sortOrder string, favoriteIDs []string) ([]models.Workbook, int64, error) {
	offset := (page - 1) * limit
	query := m.db.WithContext(ctx).Model(&models.Workbook{}).
		Where(`"workspaceId" = ? AND "deletedAt" IS NULL`, workspaceID)
	if search != "" {
		query = query.Where(`name ILIKE ?`, "%"+search+"%")
	}
	if len(favoriteIDs) > 0 {
		query = query.Where(`id IN ?`, favoriteIDs)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count workbooks: %w", err)
	}

	// Build ORDER BY clause
	allowedSortColumns := map[string]string{
		"name":      "name",
		"createdAt": `"createdAt"`,
		"updatedAt": `"updatedAt"`,
	}
	col, ok := allowedSortColumns[sortBy]
	if !ok {
		col = `"createdAt"`
	}
	order := "DESC"
	if sortOrder == "asc" {
		order = "ASC"
	}

	var workbooks []models.Workbook
	err := query.
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Order(col + " " + order).Limit(limit).Offset(offset).Find(&workbooks).Error
	return workbooks, total, err
}

// GetTableCountsByWorkbookIDs returns a map of workbookID -> active (non-deleted) table count
// for the given workbook IDs. Workbooks with no tables are not present in the map.
func (m *postgresRepositoryManager) GetTableCountsByWorkbookIDs(ctx context.Context, workbookIDs []string) (map[string]int, error) {
	result := make(map[string]int)
	if len(workbookIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		WorkbookID string `gorm:"column:workbookId"`
		Count      int    `gorm:"column:count"`
	}
	err := m.db.WithContext(ctx).
		Model(&models.TableInstance{}).
		Select(`"workbookId", COUNT(*) AS count`).
		Where(`"workbookId" IN ? AND "deletedAt" IS NULL`, workbookIDs).
		Group(`"workbookId"`).
		Scan(&rows).Error
	if err != nil {
		m.logger.WithError(ctx, err).Error("failed to batch count tables by workbook IDs")
		return nil, fmt.Errorf("failed to count tables by workbook IDs: %w", err)
	}
	for _, r := range rows {
		result[r.WorkbookID] = r.Count
	}
	return result, nil
}

// GetWorkbooksByIDs returns the non-deleted workbooks matching ids within the workspace.
// The result may be shorter than ids when some are missing or not owned by the workspace;
// callers should compare lengths to detect that.
func (m *postgresRepositoryManager) GetWorkbooksByIDs(ctx context.Context, ids []string, workspaceID string) ([]models.Workbook, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var workbooks []models.Workbook
	query := m.getDB(ctx).Model(&models.Workbook{}).Where(`id IN ?`, ids)
	if workspaceID != "" {
		query = query.Where(`"workspaceId" = ?`, workspaceID)
	}
	if err := query.Find(&workbooks).Error; err != nil {
		return nil, fmt.Errorf("failed to fetch workbooks by IDs: %w", err)
	}
	return workbooks, nil
}

// BulkDeleteWorkbooks soft-deletes the given workbooks together with their non-preview
// tables in a single transaction. Workbook names are suffixed so the unique name
// constraint is freed for reuse, matching single-workbook deletion.
// All work uses set-based statements instead of per-row queries.
func (m *postgresRepositoryManager) BulkDeleteWorkbooks(ctx context.Context, workbookIDs []string, workspaceID string) ([]string, error) {
	if len(workbookIDs) == 0 {
		return nil, nil
	}
	var cancelled []string
	err := m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)

		var lockedIDs []string
		if err := db.Model(&models.Workbook{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(`id IN ? AND "workspaceId" = ?`, workbookIDs, workspaceID).
			Order("id").Pluck("id", &lockedIDs).Error; err != nil {
			return fmt.Errorf("lock workbooks for deletion: %w", err)
		}
		if len(lockedIDs) == 0 {
			return nil
		}

		// Soft-delete the non-preview tables belonging to these workbooks in the workspace.
		var tables []models.TableInstance
		if err := db.Model(&tables).Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
			Where(`"workbookId" IN ? AND "workspaceId" = ? AND "isPreview" = ?`, lockedIDs, workspaceID, false).
			Delete(&tables).Error; err != nil {
			return fmt.Errorf("failed to delete tables: %w", err)
		}
		var err error
		cancelled, err = m.disableDeletedTableWork(txCtx, tables)
		if err != nil {
			return err
		}

		// Soft-delete the workbooks and free their unique names in a single update.
		if err := db.Model(&models.Workbook{}).
			Where(`id IN ? AND "workspaceId" = ?`, lockedIDs, workspaceID).
			Updates(map[string]interface{}{
				"name":      gorm.Expr(`name || '__deleted_' || id`),
				"deletedAt": time.Now(),
			}).Error; err != nil {
			return fmt.Errorf("failed to delete workbooks: %w", err)
		}
		return nil
	})
	return cancelled, err
}

func (m *postgresRepositoryManager) WorkbookNameExists(ctx context.Context, workspaceID string, name string, excludeWorkbookID string) (bool, error) {
	query := m.db.WithContext(ctx).Model(&models.Workbook{}).
		Where(`"workspaceId" = ? AND lower(name) = lower(?) AND "deletedAt" IS NULL`, workspaceID, name)
	if excludeWorkbookID != "" {
		query = query.Where(`id != ?`, excludeWorkbookID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, fmt.Errorf("failed to check workbook name: %w", err)
	}
	return count > 0, nil
}

// GenerateUniqueWorkbookName returns a workbook name that is unique within the workspace.
// If the provided name is already taken, it appends " N" (e.g. "New Workbook 1", "New Workbook 2")
// using the next available number. This mirrors GenerateUniqueTableName so workbooks and tables
// share the same auto-numbering behavior instead of surfacing a duplicate-name error.
// Matching is case-insensitive and includes soft-deleted rows to avoid unique-constraint violations.
func (m *postgresRepositoryManager) GenerateUniqueWorkbookName(ctx context.Context, workspaceID string, name string) string {
	// Fetch all workbook names matching the base name pattern in a single query.
	// This matches: exact name, or name followed by space and numbers (e.g., "New Workbook", "New Workbook 1").
	var names []string
	pattern := name + " %"

	err := m.getDB(ctx).Unscoped().Model(&models.Workbook{}).
		Where(`"workspaceId" = ? AND (lower(name) = lower(?) OR name LIKE ?)`, workspaceID, name, pattern).
		Pluck("name", &names).Error
	if err != nil {
		m.logger.WithError(ctx, err).Warn("Failed to fetch workbook names, using original name")
		return name
	}

	// If no matching names exist, base name is available.
	if len(names) == 0 {
		return name
	}

	// Check if exact base name exists and find the highest number suffix.
	baseNameExists := false
	maxNumber := 0
	prefix := name + " "

	for _, existing := range names {
		if strings.EqualFold(existing, name) {
			baseNameExists = true
			continue
		}
		// Extract number suffix from names like "New Workbook 1", "New Workbook 99".
		if strings.HasPrefix(existing, prefix) {
			suffix := strings.TrimPrefix(existing, prefix)
			if num, err := strconv.Atoi(suffix); err == nil && num > maxNumber {
				maxNumber = num
			}
		}
	}

	// If base name doesn't exist, use it.
	if !baseNameExists {
		return name
	}

	// Return base name with (highest number + 1).
	return fmt.Sprintf("%s %d", name, maxNumber+1)
}

func (m *postgresRepositoryManager) GetWorkspaceWorkbookCount(ctx context.Context, workspaceID string) (int64, error) {
	var count int64
	err := m.getDB(ctx).Model(&models.Workbook{}).
		Where(`"workspaceId" = ? AND "deletedAt" IS NULL`, workspaceID).
		Count(&count).Error
	return count, err
}

func (m *postgresRepositoryManager) UpdateWorkbook(ctx context.Context, workbookID string, workspaceID string, updates map[string]interface{}) (*models.Workbook, error) {
	err := m.db.WithContext(ctx).Model(&models.Workbook{}).
		Where(`id = ? AND "workspaceId" = ? AND "deletedAt" IS NULL`, workbookID, workspaceID).
		Updates(updates).Error
	if err != nil {
		return nil, fmt.Errorf("failed to update workbook: %w", err)
	}
	return m.GetWorkbookByID(ctx, workbookID, workspaceID)
}

func (m *postgresRepositoryManager) DeleteWorkbook(ctx context.Context, workbookID string, workspaceID string) ([]string, error) {
	var cancelled []string
	err := m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)
		if _, err := m.LockWorkbookForUpdate(txCtx, workbookID, workspaceID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		now := time.Now().UTC()

		// Soft-delete child non-preview tables in the workbook.
		var tables []models.TableInstance
		if err := db.Model(&tables).Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
			Where(`"workbookId" = ? AND "workspaceId" = ? AND "deletedAt" IS NULL`, workbookID, workspaceID).
			Updates(map[string]interface{}{
				"deletedAt": now,
				"isActive":  false,
			}).Error; err != nil {
			return fmt.Errorf("failed to soft-delete workbook tables: %w", err)
		}
		var err error
		cancelled, err = m.disableDeletedTableWork(txCtx, tables)
		if err != nil {
			return err
		}

		// Suffix name so unique workbook name constraint is freed for reuse, then soft-delete.
		return db.Model(&models.Workbook{}).
			Where(`id = ? AND "workspaceId" = ? AND "deletedAt" IS NULL`, workbookID, workspaceID).
			Updates(map[string]interface{}{
				"name":      gorm.Expr(`name || '__deleted_' || id`),
				"deletedAt": now,
				"isActive":  false,
			}).Error
	})
	return cancelled, err
}

func (m *postgresRepositoryManager) ReorderWorkbookTables(ctx context.Context, workbookID string, tableOrders []requests.WorkbookTableOrder) error {
	return m.WithTransaction(ctx, func(txCtx context.Context) error {
		for _, item := range tableOrders {
			err := m.db.WithContext(txCtx).Model(&models.TableInstance{}).
				Where(`id = ? AND "workbookId" = ?`, item.TableID, workbookID).
				Update("workbookOrder", item.Order).Error
			if err != nil {
				return fmt.Errorf("failed to reorder table %s: %w", item.TableID, err)
			}
		}
		return nil
	})
}

func (m *postgresRepositoryManager) GetTablesInWorkbook(ctx context.Context, workbookID string) ([]models.TableInstance, error) {
	var tables []models.TableInstance
	err := m.getDB(ctx).
		Where(`"workbookId" = ? AND "deletedAt" IS NULL`, workbookID).
		Order(`"workbookOrder" ASC`).
		Find(&tables).Error
	return tables, err
}

// CopyRowsAndCells copies matching rows and their cells from source to dest table.
// columnIDMap maps sourceColumnID → destColumnID.
// Returns the number of rows copied.
func (m *postgresRepositoryManager) CopyRowsAndCells(ctx context.Context, sourceTableID string, destTableID string, rowIDs []string, columnIDMap map[string]string) (int, error) {
	if len(rowIDs) == 0 {
		return 0, nil
	}

	count := 0
	err := m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)
		// 1. Build new rows, tracking old→new row ID mapping
		newRows := make([]models.TableRow, 0, len(rowIDs))
		rowIDMap := make(map[string]string, len(rowIDs))
		for _, srcRowID := range rowIDs {
			newRowID := uuid.Must(uuid.NewV7()).String()
			rowIDMap[srcRowID] = newRowID
			newRows = append(newRows, models.TableRow{
				ID:              newRowID,
				TableInstanceID: destTableID,
			})
		}
		if err := db.CreateInBatches(newRows, 500).Error; err != nil {
			return fmt.Errorf("failed to copy rows: %w", err)
		}

		// 2. Collect source column IDs to fetch only relevant cells
		srcColIDs := make([]string, 0, len(columnIDMap))
		for srcColID := range columnIDMap {
			srcColIDs = append(srcColIDs, srcColID)
		}

		// 3. Copy cells in chunks of source rows so memory stays bounded for 50k-row tables.
		const rowChunkSize = 1000
		for start := 0; start < len(rowIDs); start += rowChunkSize {
			end := start + rowChunkSize
			if end > len(rowIDs) {
				end = len(rowIDs)
			}
			var srcCells []models.CellData
			if err := db.
				Where(`"rowId" IN ? AND "columnId" IN ?`, rowIDs[start:end], srcColIDs).
				Find(&srcCells).Error; err != nil {
				return fmt.Errorf("failed to fetch source cells: %w", err)
			}

			// 4. Build destination cells with remapped IDs
			destCells := make([]models.CellData, 0, len(srcCells))
			for _, cell := range srcCells {
				newRowID, rowOK := rowIDMap[cell.RowID]
				newColID, colOK := columnIDMap[cell.ColumnID]
				if !rowOK || !colOK {
					continue
				}
				newCell := cell
				newCell.ID = uuid.Must(uuid.NewV7()).String()
				newCell.RowID = newRowID
				newCell.ColumnID = newColID
				newCell.ProcessingStatus = "idle"
				newCell.JobID = nil
				if cell.WaterfallSuccessfulProviderID != nil {
					if mappedProviderID, ok := columnIDMap[*cell.WaterfallSuccessfulProviderID]; ok {
						newCell.WaterfallSuccessfulProviderID = &mappedProviderID
					}
				}
				destCells = append(destCells, newCell)
			}

			if len(destCells) > 0 {
				if err := db.CreateInBatches(destCells, 1000).Error; err != nil {
					return fmt.Errorf("failed to copy cells: %w", err)
				}
			}
		}

		count = len(newRows)
		return nil
	})
	return count, err
}

// Return the IDs to signal workers only after the outer transaction commits.
func (m *postgresRepositoryManager) disableDeletedTableWork(ctx context.Context, tables []models.TableInstance) ([]string, error) {
	if len(tables) == 0 {
		return nil, nil
	}
	ids := make([]string, len(tables))
	for i := range tables {
		ids[i] = tables[i].ID
	}
	db := m.getDB(ctx)
	if err := db.Model(&models.WebhookConfig{}).
		Where(`"tableInstanceId" IN ? AND "isActive" = true`, ids).
		Update("isActive", false).Error; err != nil {
		return nil, fmt.Errorf("disable deleted table webhooks: %w", err)
	}
	var jobs []string
	if err := db.Raw(`UPDATE "JobQueue" SET status = 'cancelled'
		WHERE "tableInstanceId" IN ? AND status IN ('queued', 'running') RETURNING id`, ids).Scan(&jobs).Error; err != nil {
		return nil, fmt.Errorf("cancel deleted table jobs: %w", err)
	}
	if err := m.ReleaseQueuedCells(ctx, jobs); err != nil {
		return nil, fmt.Errorf("release cells of cancelled jobs: %w", err)
	}
	return jobs, nil
}
