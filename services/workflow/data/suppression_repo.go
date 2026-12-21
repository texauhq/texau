package data

import (
	"context"
	"fmt"
	"strings"
)

// IsSuppressed checks whether value is present in the workspace's SuppressionList table.
func (pm *PostgresManager) IsSuppressed(ctx context.Context, workspaceID, kind, value string) (bool, error) {
	if pm.DB == nil {
		return false, fmt.Errorf("postgres DB unavailable for suppression check")
	}
	if strings.TrimSpace(workspaceID) == "" {
		return false, fmt.Errorf("workspaceID is required for IS_SUPPRESSED")
	}
	norm := strings.ToLower(strings.TrimSpace(value))
	if norm == "" {
		return false, nil
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		k = "email"
	}

	var count int64
	q := pm.DB.WithContext(ctx).
		Table(`"SuppressionList"`).
		Where(`"workspaceId" = ? AND LOWER(value) = ?`, workspaceID, norm)
	if k != "all" {
		q = q.Where(`kind = ?`, k)
	}
	if err := q.Count(&count).Error; err != nil {
		return false, fmt.Errorf("failed to query SuppressionList: %w", err)
	}
	return count > 0, nil
}

// RankByGroup computes the 1-based rank of rowID among rows in tableID sharing the same groupVal
// on groupColID, ordered by sortColID (ASC or DESC, tie-broken by TableRow.createdAt ASC, id ASC).
func (pm *PostgresManager) RankByGroup(ctx context.Context, tableID, groupColID, groupVal, sortColID, sortVal, rowID, order string) (int, error) {
	if pm.DB == nil {
		return 0, fmt.Errorf("postgres DB unavailable for RANK_BY_GROUP")
	}
	if strings.TrimSpace(tableID) == "" || strings.TrimSpace(rowID) == "" {
		return 0, fmt.Errorf("tableID and rowID are required for RANK_BY_GROUP")
	}
	if strings.TrimSpace(groupColID) == "" || strings.TrimSpace(sortColID) == "" {
		return 0, fmt.Errorf("groupColID and sortColID must be non-empty column references for RANK_BY_GROUP")
	}

	var rank int
	query := rankByGroupQuery(order)
	if err := pm.DB.WithContext(ctx).Raw(query, groupColID, sortColID, tableID, groupVal, rowID).Scan(&rank).Error; err != nil {
		return 0, fmt.Errorf("failed to compute RANK_BY_GROUP: %w", err)
	}
	if rank <= 0 {
		return 1, nil
	}
	return rank, nil
}

func rankByGroupQuery(order string) string {
	dir := "ASC"
	if strings.EqualFold(strings.TrimSpace(order), "desc") {
		dir = "DESC"
	}
	return fmt.Sprintf(`
		WITH grouped AS (
			SELECT
				tr.id AS row_id,
				ROW_NUMBER() OVER (
					ORDER BY
						COALESCE(
							sc."valueNumber",
							CASE
								WHEN TRIM(COALESCE(sc."valueText", '')) ~ '^-?[0-9]+(\.[0-9]+)?$'
								THEN TRIM(sc."valueText")::double precision
								ELSE NULL
							END
						) %s NULLS LAST,
						COALESCE(sc."valueText", '') %s,
						tr."createdAt" ASC,
						tr.id ASC
				) AS rnk
			FROM "TableRow" tr
			JOIN "CellData" gc ON gc."rowId" = tr.id AND gc."columnId" = ?
			LEFT JOIN "CellData" sc ON sc."rowId" = tr.id AND sc."columnId" = ?
			WHERE tr."tableInstanceId" = ?
			  AND tr."deletedAt" IS NULL
			  AND LOWER(TRIM(COALESCE(gc."valueText", gc."valueNumber"::text, ''))) = LOWER(TRIM(?))
		)
		SELECT COALESCE((SELECT rnk FROM grouped WHERE row_id = ?), 0)
	`, dir, dir)
}
