package data

import (
	"context"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm/clause"
)

func (m *postgresRepositoryManager) DeleteAllTableRows(ctx context.Context, tableID string) (int64, error) {
	res := m.getDB(ctx).
		Where("\"tableInstanceId\" = ? AND \"deletedAt\" IS NULL", tableID).
		Delete(&models.TableRow{})
	if res.Error != nil {
		return 0, fmt.Errorf("failed to delete all table rows: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (m *postgresRepositoryManager) AddSuppressionEntries(ctx context.Context, entries []models.SuppressionList) error {
	if len(entries) == 0 {
		return nil
	}
	for i := range entries {
		entries[i].Kind = normalizeSuppressionKind(entries[i].Kind)
		entries[i].Value = strings.ToLower(strings.TrimSpace(entries[i].Value))
	}
	return m.getDB(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		CreateInBatches(&entries, 500).Error
}

func (m *postgresRepositoryManager) RemoveSuppressionEntry(ctx context.Context, workspaceID string, entryID string) error {
	return m.getDB(ctx).
		Where("id = ? AND \"workspaceId\" = ?", entryID, workspaceID).
		Delete(&models.SuppressionList{}).Error
}

func (m *postgresRepositoryManager) ListSuppressionEntries(ctx context.Context, workspaceID string, kind string) ([]models.SuppressionList, error) {
	var out []models.SuppressionList
	q := m.getDB(ctx).Where("\"workspaceId\" = ?", workspaceID)
	if strings.TrimSpace(kind) != "" {
		q = q.Where("kind = ?", normalizeSuppressionKind(kind))
	}
	if err := q.Order("\"createdAt\" DESC").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list suppression entries: %w", err)
	}
	return out, nil
}

func (m *postgresRepositoryManager) IsSuppressed(ctx context.Context, workspaceID string, kind string, value string) (bool, error) {
	norm := strings.ToLower(strings.TrimSpace(value))
	if norm == "" {
		return false, nil
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	q := m.getDB(ctx).Model(&models.SuppressionList{}).
		Where("\"workspaceId\" = ? AND LOWER(value) = ?", workspaceID, norm)
	if k != "all" {
		q = q.Where("kind = ?", normalizeSuppressionKind(k))
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, fmt.Errorf("failed to check suppression list: %w", err)
	}
	return count > 0, nil
}

func normalizeSuppressionKind(kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case models.SuppressionKindDomain, models.SuppressionKindCompany:
		return k
	default:
		return models.SuppressionKindEmail
	}
}
