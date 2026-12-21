package data

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

const cellHistoryInsertBatch = 1000

// CreateCellHistory inserts history entries.
func (m *postgresRepositoryManager) CreateCellHistory(ctx context.Context, entries []models.CellHistory) error {
	if len(entries) == 0 {
		return nil
	}
	if err := m.getDB(ctx).CreateInBatches(&entries, cellHistoryInsertBatch).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create cell history")
		return fmt.Errorf("failed to create cell history: %w", err)
	}
	return nil
}

// ListRowHistory returns one page of a row's history, newest first, and the total count.
// The table id is part of the filter, so a row id from another table matches nothing.
func (m *postgresRepositoryManager) ListRowHistory(ctx context.Context, tableID, rowID string, page, limit int) ([]models.CellHistory, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	db := m.getDB(ctx)

	var total int64
	if err := db.Model(&models.CellHistory{}).
		Where(`"tableInstanceId" = ? AND "rowId" = ?`, tableID, rowID).
		Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count row history: %w", err)
	}

	var items []models.CellHistory
	if err := db.Where(`"tableInstanceId" = ? AND "rowId" = ?`, tableID, rowID).
		Order(`"rowVersion" DESC, "createdAt" DESC, id DESC`).
		Offset((page - 1) * limit).Limit(limit).
		Find(&items).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to list row history")
		return nil, 0, fmt.Errorf("failed to list row history: %w", err)
	}
	return items, int(total), nil
}

// DeleteCellHistoryBefore deletes up to batch entries created before cutoff and returns how
// many it deleted. Callers loop until it returns 0. Batching keeps each delete short.
func (m *postgresRepositoryManager) DeleteCellHistoryBefore(ctx context.Context, cutoff time.Time, batch int) (int64, error) {
	if batch < 1 {
		batch = 5000
	}
	res := m.getDB(ctx).Exec(`DELETE FROM "CellHistory" WHERE id IN (
		SELECT id FROM "CellHistory" WHERE "createdAt" < ? ORDER BY "createdAt" LIMIT ?)`, cutoff, batch)
	if res.Error != nil {
		return 0, fmt.Errorf("failed to delete old cell history: %w", res.Error)
	}
	return res.RowsAffected, nil
}
