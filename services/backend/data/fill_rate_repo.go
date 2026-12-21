package data

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// GetActionFillRates returns, per action, how many of its cells updated since `since` found
// data. Only cells of top-level action columns count (not the derived child columns).
// An empty workspaceID means every workspace. Actions with fewer than minAttempts are dropped.
// Scans CellData by updatedAt with no index on it; fine for the workspace scope, and the
// global scope is cached by the service. Add a rollup table if the global query gets slow.
func (m *postgresRepositoryManager) GetActionFillRates(ctx context.Context, workspaceID string, since time.Time, minAttempts int) ([]models.ActionFillRate, error) {
	scope, args := "", []any{since}
	if workspaceID != "" {
		scope = `AND t."workspaceId" = ?`
		args = append(args, workspaceID)
	}
	args = append(args, minAttempts)

	var out []models.ActionFillRate
	err := m.getDB(ctx).Raw(`
SELECT action_id, action_key, action_name, provider_name,
       found + not_found + failed AS attempts, found, not_found, failed,
       CASE WHEN found + not_found = 0 THEN 0 ELSE found::float8 / (found + not_found) END AS fill_rate
FROM (
	SELECT ar.id::text AS action_id, ar."actionKey" AS action_key, ar."displayName" AS action_name,
	       ap."displayName" AS provider_name,
	       count(*) FILTER (WHERE c."processingStatus" = 'completed' AND `+cellHasValue+`)::int AS found,
	       count(*) FILTER (WHERE c."processingStatus" = 'not_found'
	                           OR (c."processingStatus" = 'completed' AND NOT `+cellHasValue+`))::int AS not_found,
	       count(*) FILTER (WHERE c."processingStatus" IN ('failed', 'validation_failed'))::int AS failed
	FROM "CellData" c
	JOIN "TableColumn" col ON col.id = c."columnId" AND col."actionId" IS NOT NULL AND col."parentColumnId" IS NULL
	JOIN "TableInstance" t ON t.id = col."tableInstanceId"
	JOIN "ActionRegistry" ar ON ar.id = col."actionId"
	LEFT JOIN "ActionPackage" ap ON ap.id = ar."packageId"
	WHERE c."updatedAt" >= ? `+scope+`
	  AND c."processingStatus" IN ('completed', 'not_found', 'failed', 'validation_failed')
	GROUP BY ar.id, ar."actionKey", ar."displayName", ap."displayName"
) per_action
WHERE found + not_found + failed >= ?
ORDER BY attempts DESC, action_name`, args...).Scan(&out).Error
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to compute action fill rates")
		return nil, fmt.Errorf("failed to compute action fill rates: %w", err)
	}
	return out, nil
}
