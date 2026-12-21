package data

import (
	"context"
	"fmt"
	"testing"

	"github.com/lib/pq"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TestGetTableRowsSortedFiltered_BindsSeventyThousandIDsAsOneArray pins the
// sorted-filter page query so a match set larger than PostgreSQL's 65,535
// parameter limit is one uuid[] bind, not one parameter per id.
func TestGetTableRowsSortedFiltered_BindsSeventyThousandIDsAsOneArray(t *testing.T) {
	const idCount = 70000

	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  "host=localhost user=test dbname=test sslmode=disable",
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		DryRun:                 true,
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)

	type captured struct {
		sql  string
		vars []interface{}
	}
	var queries []captured
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("capture_sorted_filtered", func(tx *gorm.DB) {
		vars := make([]interface{}, len(tx.Statement.Vars))
		copy(vars, tx.Statement.Vars)
		queries = append(queries, captured{sql: tx.Statement.SQL.String(), vars: vars})
	}))

	lr := logrus.New()
	lr.SetLevel(logrus.PanicLevel)
	repo := &postgresRepositoryManager{db: db, logger: &clients.Logger{Logger: lr}}

	rowIDs := make([]string, idCount)
	for i := range rowIDs {
		rowIDs[i] = fmt.Sprintf("00000000-0000-7000-8000-%012d", i)
	}

	rows, total, err := repo.GetTableRowsSortedFiltered(
		context.Background(),
		"table-1",
		"ws-1",
		rowIDs,
		"col-sort",
		"asc",
		"text",
		1,
		100,
	)
	require.NoError(t, err)
	require.Equal(t, idCount, total)
	require.Empty(t, rows)

	var page *captured
	for i := range queries {
		if len(queries[i].vars) == 0 {
			continue
		}
		page = &queries[i]
		break
	}
	require.NotNil(t, page, "sorted filter page query was not built")

	var idLists int
	for _, v := range page.vars {
		ids, ok := v.(pq.StringArray)
		if ok && len(ids) == idCount {
			idLists++
		}
	}
	require.Equal(t, 1, idLists, "row id list must be one bind parameter, got %d vars in %s", len(page.vars), page.sql)
	require.Contains(t, page.sql, `"TableRow".id = ANY(`)
	require.Contains(t, page.sql, "LIMIT")
}

func TestGetTableRowsSortedFiltered_RealDatabaseBoundaries(t *testing.T) {
	db := openTestDB(t)
	fixture := seedRowWithTwoColumns(t, db)
	repo := newTestRepo(db)
	var workspaceID string
	require.NoError(t, db.Raw(`SELECT "workspaceId" FROM "TableInstance" WHERE id = ?`, fixture.TableID).Scan(&workspaceID).Error)
	require.NoError(t, db.Exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "updatedAt")
		SELECT gen_random_uuid(), ?, now() FROM generate_series(1, 65535)`, fixture.TableID).Error)

	ctx := context.Background()
	allIDs, total, err := repo.GetTableRowIDs(ctx, fixture.TableID, workspaceID, 0)
	require.NoError(t, err)
	require.Equal(t, 65536, total)
	require.Len(t, allIDs, total)
	for _, n := range []int{5000, 50000, 65534, 65535, 65536} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			selection := allIDs[total-n:]
			rows, matched, err := repo.GetTableRowsSortedFiltered(ctx, fixture.TableID, workspaceID, selection, fixture.ColA, "asc", "text", 1, 2)
			require.NoError(t, err)
			require.Equal(t, n, matched)
			require.Len(t, rows, 2)
			require.Equal(t, selection[0], rows[0].ID)
			require.Equal(t, selection[1], rows[1].ID)
		})
	}
}
