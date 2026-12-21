package data

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func auditQuerySQL(t *testing.T, filters map[string]interface{}) (string, []interface{}) {
	t.Helper()
	query := applyAuditLogUserAndTimeFilters(newActionQueryDryRun(t).Model(&models.AuditLog{}), filters)
	var logs []models.AuditLog
	statement := query.Find(&logs).Statement
	return statement.SQL.String(), statement.Vars
}

func TestApplyAuditLogUserAndTimeFilters_NoFiltersAddsNoPredicate(t *testing.T) {
	sql, vars := auditQuerySQL(t, map[string]interface{}{"userId": "", "workspaceId": ""})
	require.NotContains(t, sql, "WHERE")
	require.Empty(t, vars)
}

func TestApplyAuditLogUserAndTimeFilters_UserMatchesAffectedOrInitiator(t *testing.T) {
	sql, vars := auditQuerySQL(t, map[string]interface{}{"userId": "u1"})
	require.Contains(t, sql, `("affectedUserId" = $1 OR "initiatedByUserId" = $2)`)
	require.Equal(t, []interface{}{"u1", "u1"}, vars)
}

func TestApplyAuditLogUserAndTimeFilters_TimeBoundsAreInclusive(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	sql, vars := auditQuerySQL(t, map[string]interface{}{"createdFrom": from, "createdTo": to})
	require.Contains(t, sql, `"createdAt" >= $1`)
	require.Contains(t, sql, `"createdAt" <= $2`)
	require.Equal(t, []interface{}{from, to}, vars)
}

func TestApplyAuditLogUserAndTimeFilters_ExcludesEventTypes(t *testing.T) {
	sql, vars := auditQuerySQL(t, map[string]interface{}{"excludeEventTypes": []string{"a", "b"}})
	require.Contains(t, sql, `"eventType" NOT IN ($1,$2)`)
	require.Equal(t, []interface{}{"a", "b"}, vars)
}
