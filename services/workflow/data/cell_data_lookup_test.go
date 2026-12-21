package data

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLookupCellByKey_And_UpsertRowByKey_Postgres(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	ctx := context.Background()

	src := seedRowWithTwoColumns(t, db)
	destTable, destKeyCol, row1 := addTableInWorkspaceOf(t, db, src.TableID, "Acme.com")
	destValCol := uuid.NewString()
	require.NoError(t, db.Exec(`INSERT INTO "TableColumn" (id, "tableInstanceId", "columnName", "displayName", "columnType", "columnOrder", "updatedAt")
		VALUES (?, ?, 'tier', 'tier', 'static', 1, now())`, destValCol, destTable).Error)

	t1 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	require.NoError(t, db.Exec(`UPDATE "TableRow" SET "createdAt" = ? WHERE id = ?`, t1, row1).Error)
	require.NoError(t, db.Exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion")
		VALUES (gen_random_uuid(), ?, ?, 'Enterprise', 'completed', ?, ?, 1)`, row1, destValCol, t1, t1).Error)

	row2 := uuid.NewString()
	require.NoError(t, db.Exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "createdAt", "updatedAt") VALUES (?, ?, ?, ?)`, row2, destTable, t2, t2).Error)
	require.NoError(t, db.Exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion")
		VALUES (gen_random_uuid(), ?, ?, 'ACME.COM', 'completed', ?, ?, 1)`, row2, destKeyCol, t2, t2).Error)
	require.NoError(t, db.Exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion")
		VALUES (gen_random_uuid(), ?, ?, 'Starter', 'completed', ?, ?, 1)`, row2, destValCol, t2, t2).Error)

	// Earliest createdAt ASC match returned, case-insensitively.
	cell, err := m.LookupCellByKey(ctx, src.TableID, destTable, destKeyCol, "acme.com", destValCol)
	require.NoError(t, err)
	require.NotNil(t, cell)
	assert.Equal(t, row1, cell.RowID)
	assert.Equal(t, "Enterprise", cell.Value)

	cnt, err := m.LookupCountByKey(ctx, src.TableID, destTable, destKeyCol, "acme.com")
	require.NoError(t, err)
	assert.Equal(t, 2, cnt)

	// Soft-deleting row1 leaves row2 as earliest match.
	require.NoError(t, db.Exec(`UPDATE "TableRow" SET "deletedAt" = now() WHERE id = ?`, row1).Error)
	cell, err = m.LookupCellByKey(ctx, src.TableID, destTable, destKeyCol, "acme.com", destValCol)
	require.NoError(t, err)
	require.NotNil(t, cell)
	assert.Equal(t, row2, cell.RowID)
	assert.Equal(t, "Starter", cell.Value)

	// UpsertRowByKey updates existing row2 by dedup key instead of inserting a duplicate.
	upsertedID, created, err := m.UpsertRowByKey(ctx, src.TableID, destTable, destKeyCol, "acme.com", "", map[string]any{
		destKeyCol: "acme.com",
		destValCol: "Growth",
	})
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, row2, upsertedID)

	// UpsertRowByKey inserts a new row when dedup key has no match.
	newRowID, created, err := m.UpsertRowByKey(ctx, src.TableID, destTable, destKeyCol, "beta.io", "", map[string]any{
		destKeyCol: "beta.io",
		destValCol: "Pro",
	})
	require.NoError(t, err)
	assert.True(t, created)
	assert.NotEmpty(t, newRowID)

	// Cross-workspace lookup is refused.
	foreign := seedRowWithTwoColumns(t, db)
	_, err = m.LookupCellByKey(ctx, foreign.TableID, destTable, destKeyCol, "acme.com", destValCol)
	assert.ErrorIs(t, err, ErrCrossTableRefOutOfScope)
}
