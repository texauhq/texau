package data

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ColumnUsageRow is credit usage for one action on one table. Columns lists the table's
// top-level columns that run the action (usually one).
type ColumnUsageRow struct {
	TableID      string                `gorm:"column:table_id"`
	TableName    string                `gorm:"column:table_name"`
	TableDeleted bool                  `gorm:"column:table_deleted"`
	ActionID     *string               `gorm:"column:action_id"`
	ActionName   *string               `gorm:"column:action_name"`
	ProviderName *string               `gorm:"column:provider_name"`
	ColumnsJSON  []byte                `gorm:"column:columns"`
	Columns      []models.RunLogColumn `gorm:"-"`
	EventCount   int                   `gorm:"column:event_count"`
	TotalUnits   float64               `gorm:"column:total_units"`
	LastActivity *time.Time            `gorm:"column:last_activity"`
}

// GetUsageByColumn sums the workspace's usage events per table and action between start and
// end (zero times mean no bound). Usage events carry no column id, so the action's columns on
// that table are attached; two columns running one action on one table share a row.
func (m *postgresRepositoryManager) GetUsageByColumn(ctx context.Context, workspaceID string, start, end time.Time) ([]ColumnUsageRow, error) {
	where, args := `cue."workspaceId" = ? AND cue."tableId" IS NOT NULL`, []any{workspaceID}
	if !start.IsZero() {
		where += ` AND cue."eventTime" >= ?`
		args = append(args, start)
	}
	if !end.IsZero() {
		where += ` AND cue."eventTime" <= ?`
		args = append(args, end)
	}

	var rows []ColumnUsageRow
	err := m.getDB(ctx).Raw(`
SELECT u.table_id::text AS table_id, t.name AS table_name, t."deletedAt" IS NOT NULL AS table_deleted,
       u.action_id::text AS action_id, ar."displayName" AS action_name, ap."displayName" AS provider_name,
       COALESCE((SELECT json_agg(json_build_object('id', c.id, 'name', COALESCE(NULLIF(c."displayName", ''), c."columnName"))
                                 ORDER BY c."columnOrder")
                 FROM "TableColumn" c
                 WHERE c."tableInstanceId" = u.table_id AND c."actionId" = u.action_id
                   AND c."parentColumnId" IS NULL AND c."deletedAt" IS NULL), '[]') AS columns,
       u.event_count, u.total_units, u.last_activity
FROM (
	SELECT cue."tableId" AS table_id, cue."actionId" AS action_id, count(*) AS event_count,
	       COALESCE(sum(cue.units), 0) AS total_units, max(cue."eventTime") AS last_activity
	FROM "CustomerUsageEvent" cue
	WHERE `+where+`
	GROUP BY cue."tableId", cue."actionId"
) u
JOIN "TableInstance" t ON t.id = u.table_id AND t."workspaceId" = ?
LEFT JOIN "ActionRegistry" ar ON ar.id = u.action_id
LEFT JOIN "ActionPackage" ap ON ap.id = ar."packageId"
ORDER BY u.total_units DESC, t.name`, append(args, workspaceID)...).Scan(&rows).Error
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get usage by column")
		return nil, fmt.Errorf("failed to get usage by column: %w", err)
	}
	for i := range rows {
		if err := json.Unmarshal(rows[i].ColumnsJSON, &rows[i].Columns); err != nil {
			return nil, fmt.Errorf("failed to decode usage columns: %w", err)
		}
	}
	return rows, nil
}
