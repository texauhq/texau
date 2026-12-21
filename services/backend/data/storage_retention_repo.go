package data

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func (m *postgresRepositoryManager) ListAllWorkspaceEntitlements(ctx context.Context) ([]models.WorkspaceEntitlement, error) {
	var list []models.WorkspaceEntitlement
	if err := m.getDB(ctx).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("failed to list workspace entitlements: %w", err)
	}
	return list, nil
}

// PruneExpiredCellRawLogs clears rowResponse and waterfallExecutionLog on CellData rows older than cutoff
// for a given workspace, bounded by batchLimit to prevent long table locks.
func (m *postgresRepositoryManager) PruneExpiredCellRawLogs(ctx context.Context, workspaceID string, cutoff time.Time, batchLimit int) (int64, error) {
	if batchLimit <= 0 {
		batchLimit = 5000
	}
	res := m.getDB(ctx).Exec(`
		UPDATE public."CellData" c
		SET "rowResponse" = NULL,
		    "waterfallExecutionLog" = '[]'::jsonb
		WHERE c.id IN (
			SELECT cd.id
			FROM public."CellData" cd
			INNER JOIN public."TableRow" tr ON tr.id = cd."rowId"
			INNER JOIN public."TableInstance" ti ON ti.id = tr."tableInstanceId"
			WHERE ti."workspaceId" = ?
			  AND cd."updatedAt" < ?
			  AND (cd."rowResponse" IS NOT NULL OR cd."waterfallExecutionLog" <> '[]'::jsonb)
			LIMIT ?
		)
	`, workspaceID, cutoff, batchLimit)
	if res.Error != nil {
		return 0, fmt.Errorf("failed to prune expired cell raw logs: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// PruneExpiredWebhookEvents deletes WebhookEvent rows older than cutoff for a given workspace in batches.
func (m *postgresRepositoryManager) PruneExpiredWebhookEvents(ctx context.Context, workspaceID string, cutoff time.Time, batchLimit int) (int64, error) {
	if batchLimit <= 0 {
		batchLimit = 5000
	}
	res := m.getDB(ctx).Exec(`
		DELETE FROM public."WebhookEvent" we
		WHERE we.id IN (
			SELECT e.id
			FROM public."WebhookEvent" e
			INNER JOIN public."WebhookConfig" wc ON wc.id = e."webhookConfigId"
			WHERE wc."workspaceId" = ?
			  AND e."createdAt" < ?
			LIMIT ?
		)
	`, workspaceID, cutoff, batchLimit)
	if res.Error != nil {
		return 0, fmt.Errorf("failed to prune expired webhook events: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// EstimateWorkspaceDbBytes estimates stored payload + row bytes per workspace across CellData and WebhookEvent.
func (m *postgresRepositoryManager) EstimateWorkspaceDbBytes(ctx context.Context) (map[string]int64, error) {
	type row struct {
		WorkspaceID string `gorm:"column:workspaceId"`
		TotalBytes  int64  `gorm:"column:totalBytes"`
	}
	var cellRows []row
	if err := m.getDB(ctx).Raw(`
		SELECT ti."workspaceId" AS "workspaceId",
		       COALESCE(SUM(
		           octet_length(COALESCE(cd."valueText", '')) +
		           COALESCE(pg_column_size(cd."valueJson"), 0) +
		           COALESCE(pg_column_size(cd."rowResponse"), 0) +
		           COALESCE(pg_column_size(cd."waterfallExecutionLog"), 0) +
		           256
		       ), 0)::bigint AS "totalBytes"
		FROM public."TableInstance" ti
		INNER JOIN public."TableRow" tr ON tr."tableInstanceId" = ti.id AND tr."deletedAt" IS NULL
		INNER JOIN public."CellData" cd ON cd."rowId" = tr.id
		WHERE ti."deletedAt" IS NULL
		GROUP BY ti."workspaceId"
	`).Scan(&cellRows).Error; err != nil {
		return nil, fmt.Errorf("failed to estimate cell bytes: %w", err)
	}

	var webhookRows []row
	if err := m.getDB(ctx).Raw(`
		SELECT wc."workspaceId" AS "workspaceId",
		       COALESCE(SUM(COALESCE(pg_column_size(we.payload), 0) + 128), 0)::bigint AS "totalBytes"
		FROM public."WebhookConfig" wc
		INNER JOIN public."WebhookEvent" we ON we."webhookConfigId" = wc.id
		GROUP BY wc."workspaceId"
	`).Scan(&webhookRows).Error; err != nil {
		return nil, fmt.Errorf("failed to estimate webhook bytes: %w", err)
	}

	totals := make(map[string]int64, len(cellRows))
	for _, r := range cellRows {
		totals[r.WorkspaceID] += r.TotalBytes
	}
	for _, r := range webhookRows {
		totals[r.WorkspaceID] += r.TotalBytes
	}
	return totals, nil
}
