package data

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func newActionQueryDryRun(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  "host=localhost user=test dbname=test sslmode=disable",
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
	})
	require.NoError(t, err)

	return db.Model(&models.ActionRegistry{})
}

func TestApplyActionCRMDirectionFilter_UsesParameterizedDirectionKeyPredicate(t *testing.T) {
	for _, direction := range []string{"incoming", "outgoing"} {
		t.Run(direction, func(t *testing.T) {
			query, err := applyActionCRMDirectionFilter(newActionQueryDryRun(t), direction)
			require.NoError(t, err)

			var actions []models.ActionRegistry
			statement := query.Find(&actions).Statement

			require.Contains(t, statement.SQL.String(), `"actionLabels" ->> 'direction' = $1`)
			require.Equal(t, []interface{}{direction}, statement.Vars)
		})
	}
}

func TestApplyActionCRMDirectionFilter_OmittedDoesNotAddPredicate(t *testing.T) {
	query, err := applyActionCRMDirectionFilter(newActionQueryDryRun(t), "")
	require.NoError(t, err)

	var actions []models.ActionRegistry
	statement := query.Find(&actions).Statement

	require.NotContains(t, statement.SQL.String(), `"actionLabels" ->> 'direction'`)
	require.Empty(t, statement.Vars)
}

func TestApplyActionCRMDirectionFilter_CombinesFiltersAndAppliesToCount(t *testing.T) {
	buildQuery := func() *gorm.DB {
		query := newActionQueryDryRun(t).
			Where("? = ANY(categories)", "crm").
			Where(`EXISTS (SELECT 1 FROM jsonb_array_elements_text("actionLabels" -> 'tags') t WHERE LOWER(t) = LOWER(?))`, "gohighlevel").
			Where("\"outputsMultipleResults\" = ?", false).
			Where("\"isPublic\" = ?", true)

		query, err := applyActionCRMDirectionFilter(query, "outgoing")
		require.NoError(t, err)
		return query
	}

	var total int64
	countStatement := buildQuery().Count(&total).Statement
	var actions []models.ActionRegistry
	pageStatement := buildQuery().Offset(20).Limit(10).Find(&actions).Statement

	require.Contains(t, strings.ToUpper(countStatement.SQL.String()), "COUNT(*)")
	require.Contains(t, pageStatement.SQL.String(), "LIMIT $")
	require.Contains(t, pageStatement.SQL.String(), "OFFSET $")

	for _, statement := range []*gorm.Statement{countStatement, pageStatement} {
		sql := statement.SQL.String()
		require.Contains(t, sql, "= ANY(categories)")
		require.Contains(t, sql, `jsonb_array_elements_text("actionLabels" -> 'tags')`)
		require.Contains(t, sql, `"outputsMultipleResults" =`)
		require.Contains(t, sql, `"actionLabels" ->> 'direction' =`)
		require.Contains(t, sql, `"isPublic" =`)
		require.Contains(t, statement.Vars, "outgoing")
	}
}

func TestActionRegistryListSort_UsageCount(t *testing.T) {
	tests := []struct {
		name      string
		sortOrder string
		want      string
	}{
		{name: "descending", sortOrder: "desc", want: `"usageCount" DESC`},
		{name: "ascending", sortOrder: "asc", want: `"usageCount" ASC`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expression, ok := buildActionSortExpression("usageCount", tt.sortOrder)

			require.True(t, ok)
			require.Equal(t, tt.want, expression)
		})
	}
}
