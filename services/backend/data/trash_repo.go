package data

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// TrashRetention is how long deleted workbooks and tables stay restorable. It matches the
// TTL purge of deleted tables (services/ttl_delete_cron.go).
const TrashRetention = 30 * 24 * time.Hour

// deletedTogether is the slack between a workbook's deletedAt and the deletedAt of the tables
// its delete soft-deleted in the same transaction.
const deletedTogether = time.Minute

// TableInstance."deletedAt" is a timestamp without time zone holding the app's local wall
// time (pgx drops the zone when it writes), while Workbook."deletedAt" is a timestamptz.
// Comparing them in SQL would depend on the DB session zone, so tables are matched to their
// workbook here in Go, and SQL bounds on the table column are passed as app-local times.
func tableWallTime(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.Local)
}

func deletedWith(tableDeletedAt, workbookDeletedAt time.Time) bool {
	d := tableWallTime(tableDeletedAt).Sub(workbookDeletedAt)
	return d >= -deletedTogether && d <= deletedTogether
}

type trashTableRow struct {
	ID                string     `gorm:"column:id"`
	Name              string     `gorm:"column:name"`
	DeletedAt         time.Time  `gorm:"column:deleted_at"`
	WorkbookID        *string    `gorm:"column:workbook_id"`
	WorkbookName      *string    `gorm:"column:workbook_name"`
	WorkbookDeletedAt *time.Time `gorm:"column:workbook_deleted_at"`
}

// ListTrash returns the workspace's workbooks and tables deleted since `since`, newest first.
// Tables deleted with a workbook are not listed on their own; they come back with it.
// Tables deleted earlier inside a now-deleted workbook are hidden: restoring them alone
// would put them in a deleted workbook.
func (m *postgresRepositoryManager) ListTrash(ctx context.Context, workspaceID string, since time.Time) ([]models.TrashItem, error) {
	var items []models.TrashItem
	if err := m.getDB(ctx).Raw(`
SELECT 'workbook' AS type, id::text AS id, regexp_replace(name, '__deleted_' || id::text || '$', '') AS name,
       "deletedAt" AS deleted_at
FROM "Workbook" WHERE "workspaceId" = ? AND "deletedAt" >= ?`, workspaceID, since).Scan(&items).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to list deleted workbooks")
		return nil, fmt.Errorf("failed to list deleted workbooks: %w", err)
	}

	var tables []trashTableRow
	if err := m.getDB(ctx).Raw(`
SELECT t.id::text AS id, t.name, t."deletedAt" AS deleted_at, t."workbookId"::text AS workbook_id,
       w.name AS workbook_name, w."deletedAt" AS workbook_deleted_at
FROM "TableInstance" t
LEFT JOIN "Workbook" w ON w.id = t."workbookId"
WHERE t."workspaceId" = ? AND t."deletedAt" >= ? AND NOT t."isPreview"`, workspaceID, since).Scan(&tables).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to list deleted tables")
		return nil, fmt.Errorf("failed to list deleted tables: %w", err)
	}

	workbookAt := make(map[string]int, len(items))
	for i := range items {
		workbookAt[items[i].ID] = i
	}
	for _, t := range tables {
		if t.WorkbookDeletedAt != nil {
			if i, ok := workbookAt[deref(t.WorkbookID)]; ok && deletedWith(t.DeletedAt, *t.WorkbookDeletedAt) {
				items[i].TableCount++
			}
			continue
		}
		items = append(items, models.TrashItem{
			Type: "table", ID: t.ID, Name: t.Name, DeletedAt: tableWallTime(t.DeletedAt),
			WorkbookID: t.WorkbookID, WorkbookName: t.WorkbookName,
		})
	}

	sort.SliceStable(items, func(a, b int) bool { return items[a].DeletedAt.After(items[b].DeletedAt) })
	for i := range items {
		items[i].PurgeAt = items[i].DeletedAt.Add(TrashRetention)
	}
	return items, nil
}

// RestoreWorkbook brings back a workbook deleted since `since`, with the tables deleted
// together with it. Tables deleted on their own before stay deleted. If the workbook's
// name was freed on delete, it gets the old name back, or "Name N" when that is taken.
// It returns an error wrapping gorm.ErrRecordNotFound when the workbook is not in the trash.
func (m *postgresRepositoryManager) CountWorkbookTablesToRestore(ctx context.Context, workbookID, workspaceID string, since time.Time) (int, error) {
	var wb struct {
		DeletedAt time.Time `gorm:"column:deleted_at"`
	}
	res := m.getDB(ctx).Raw(`SELECT "deletedAt" AS deleted_at FROM "Workbook" WHERE id = ? AND "workspaceId" = ? AND "deletedAt" >= ?`,
		workbookID, workspaceID, since).Scan(&wb)
	if res.Error != nil {
		return 0, fmt.Errorf("failed to load deleted workbook: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return 0, fmt.Errorf("deleted workbook not found: %w", gorm.ErrRecordNotFound)
	}
	at := wb.DeletedAt.In(time.Local)
	var n int64
	if err := m.getDB(ctx).Raw(`SELECT count(*) FROM "TableInstance"
		WHERE "workbookId" = ? AND "workspaceId" = ? AND NOT "isPreview" AND "deletedAt" BETWEEN ? AND ?`,
		workbookID, workspaceID, at.Add(-deletedTogether), at.Add(deletedTogether)).Scan(&n).Error; err != nil {
		return 0, fmt.Errorf("failed to count workbook tables: %w", err)
	}
	return int(n), nil
}

func (m *postgresRepositoryManager) RestoreWorkbook(ctx context.Context, workbookID, workspaceID string, since time.Time) error {
	return m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)

		var wb struct {
			Name      string    `gorm:"column:name"`
			BaseName  string    `gorm:"column:base_name"`
			DeletedAt time.Time `gorm:"column:deleted_at"`
		}
		res := db.Raw(`SELECT name, regexp_replace(name, '__deleted_' || id::text || '$', '') AS base_name, "deletedAt" AS deleted_at
			FROM "Workbook" WHERE id = ? AND "workspaceId" = ? AND "deletedAt" >= ? FOR UPDATE`,
			workbookID, workspaceID, since).Scan(&wb)
		if res.Error != nil {
			m.logger.WithError(ctx, res.Error).Error("Failed to load deleted workbook")
			return fmt.Errorf("failed to load deleted workbook: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("deleted workbook not found: %w", gorm.ErrRecordNotFound)
		}

		// A name never freed still holds its unique slot; a freed one may have been reused.
		name := wb.Name
		if wb.Name != wb.BaseName {
			name = m.GenerateUniqueWorkbookName(txCtx, workspaceID, wb.BaseName)
		}

		at := wb.DeletedAt.In(time.Local)
		if err := db.Exec(`UPDATE "TableInstance" SET "deletedAt" = NULL
			WHERE "workbookId" = ? AND "workspaceId" = ? AND NOT "isPreview" AND "deletedAt" BETWEEN ? AND ?`,
			workbookID, workspaceID, at.Add(-deletedTogether), at.Add(deletedTogether)).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to restore workbook tables")
			return fmt.Errorf("failed to restore workbook tables: %w", err)
		}
		if err := db.Exec(`UPDATE "Workbook" SET "deletedAt" = NULL, name = ?, "updatedAt" = now() WHERE id = ?`,
			name, workbookID).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to restore workbook")
			return fmt.Errorf("failed to restore workbook: %w", err)
		}
		return nil
	})
}
