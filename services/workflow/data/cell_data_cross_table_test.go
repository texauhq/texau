package data

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// addTableInWorkspaceOf inserts a table in the same workspace as tableID, with one column and one
// row whose cell holds value. It returns the new table, column and row ids.
func addTableInWorkspaceOf(t *testing.T, db *gorm.DB, tableID, value string) (string, string, string) {
	t.Helper()
	newTable, col, row := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		require.NoError(t, db.Exec(query, args...).Error, query)
	}
	exec(`INSERT INTO "TableInstance" (id, "workspaceId", name, "updatedAt")
		SELECT ?, "workspaceId", 'sibling', now() FROM "TableInstance" WHERE id = ?`, newTable, tableID)
	exec(`INSERT INTO "TableColumn" (id, "tableInstanceId", "columnName", "displayName", "columnType", "columnOrder", "updatedAt")
		VALUES (?, ?, ?, ?, 'static', 0, now())`, col, newTable, "c"+col, "c"+col)
	exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "updatedAt") VALUES (?, ?, now())`, row, newTable)
	exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion")
		VALUES (gen_random_uuid(), ?, ?, ?, 'completed', now(), now(), 1)`, row, col, value)
	return newTable, col, row
}

// A cross-table reference reads a cell only from a table in the executing table's workspace, and
// only through a column of the referenced table.
func TestGetCellByTableAndColumn_ScopedToSourceWorkspace(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	ctx := context.Background()

	// Workspace A: the executing table and a sibling table holding a value.
	a := seedRowWithTwoColumns(t, db)
	siblingTable, siblingCol, siblingRow := addTableInWorkspaceOf(t, db, a.TableID, "same-workspace")
	// A stray cell in the sibling row under a column of another table.
	require.NoError(t, db.Exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion")
		VALUES (gen_random_uuid(), ?, ?, 'stray', 'completed', now(), now(), 1)`, siblingRow, a.ColA).Error)

	// Workspace B: another organization's table holding a value.
	b := seedRowWithTwoColumns(t, db)
	foreignTable, foreignCol, _ := addTableInWorkspaceOf(t, db, b.TableID, "other-workspace")

	cell, err := m.GetCellByTableAndColumn(ctx, a.TableID, siblingTable, siblingCol, 0)
	require.NoError(t, err)
	require.NotNil(t, cell)
	assert.Equal(t, "same-workspace", cell.Value)

	cell, err = m.GetCellByTableAndColumn(ctx, a.TableID, foreignTable, foreignCol, 0)
	assert.ErrorIs(t, err, ErrCrossTableRefOutOfScope)
	assert.Nil(t, cell)

	// The column must belong to the referenced table, even inside the workspace.
	cell, err = m.GetCellByTableAndColumn(ctx, a.TableID, siblingTable, a.ColA, 0)
	assert.Error(t, err)
	assert.Nil(t, cell)

	// No executing table: nothing is read.
	cell, err = m.GetCellByTableAndColumn(ctx, "", siblingTable, siblingCol, 0)
	assert.ErrorIs(t, err, ErrCrossTableRefOutOfScope)
	assert.Nil(t, cell)
}

// CheckCrossTableTarget accepts a column of a table in the run table's workspace (including the
// run table itself) and refuses another workspace's table or a column of a different table.
func TestCheckCrossTableTarget_ScopedToSourceWorkspace(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	ctx := context.Background()

	a := seedRowWithTwoColumns(t, db)
	siblingTable, siblingCol, _ := addTableInWorkspaceOf(t, db, a.TableID, "x")
	b := seedRowWithTwoColumns(t, db)
	foreignTable, foreignCol, _ := addTableInWorkspaceOf(t, db, b.TableID, "y")

	assert.NoError(t, m.CheckCrossTableTarget(ctx, a.TableID, a.TableID, a.ColA))
	assert.NoError(t, m.CheckCrossTableTarget(ctx, a.TableID, siblingTable, siblingCol))
	assert.ErrorIs(t, m.CheckCrossTableTarget(ctx, a.TableID, foreignTable, foreignCol), ErrCrossTableRefOutOfScope)
	assert.ErrorIs(t, m.CheckCrossTableTarget(ctx, a.TableID, siblingTable, a.ColA), ErrCrossTableRefOutOfScope)
	assert.ErrorIs(t, m.CheckCrossTableTarget(ctx, a.TableID, a.TableID, b.ColA), ErrCrossTableRefOutOfScope)
	assert.ErrorIs(t, m.CheckCrossTableTarget(ctx, "", siblingTable, siblingCol), ErrCrossTableRefOutOfScope)
}
