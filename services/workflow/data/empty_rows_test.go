package data

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// A row whose only cells are value-less run bookkeeping (queued, idle) is still blank and must be
// reused by datasource and multi-output fills (ReserveExpansionRowsWithCells); a row holding a value is not.
func TestReserveExpansionRows_IgnoresValuelessCells(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)
	filled := uuid.NewString()
	require.NoError(t, db.Exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "updatedAt") VALUES (?, ?, now())`, filled, f.TableID).Error)

	cell := func(row, col string, value *string, status string) {
		require.NoError(t, db.Exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion")
			VALUES (gen_random_uuid(), ?, ?, ?, ?::"CellDataStatus", now(), now(), 1)`, row, col, value, status).Error)
	}
	v := "acme"
	cell(f.RowID, f.ColA, nil, "queued")
	cell(f.RowID, f.ColB, nil, "idle")
	cell(filled, f.ColA, &v, "completed")

	ids, reused, err := m.ReserveExpansionRowsWithCells(context.Background(), f.TableID,
		[]entities.ExpansionRow{{Cells: []entities.CellData{{ColumnID: f.ColB, ProcessingStatus: "completed", ValueText: &v}}}}, "")
	require.NoError(t, err)
	require.Equal(t, []string{f.RowID}, ids)
	require.Equal(t, 1, reused)
}

// Two runs that reserve rows on one table at the same time must not get the same blank rows:
// the advisory lock serialises them, so the second sees the rows the first already filled.
// Needs a committed handle (real concurrency), so it runs only with TEST_DATABASE_URL.
func TestReserveExpansionRows_ConcurrentCallsGetDistinctRows(t *testing.T) {
	db := openTestPool(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db) // 1 blank row
	for i := 0; i < 2; i++ {          // 2 more blank rows, 3 in total
		require.NoError(t, db.Exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "updatedAt") VALUES (?, ?, now())`, uuid.NewString(), f.TableID).Error)
	}
	var blank []string
	require.NoError(t, db.Raw(`SELECT id FROM "TableRow" WHERE "tableInstanceId" = ?`, f.TableID).Scan(&blank).Error)
	require.Len(t, blank, 3)

	owners := []string{"run-a", "run-b"}
	ids := make([][]string, len(owners))
	reused := make([]int, len(owners))
	errs := make([]error, len(owners))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, owner := range owners {
		wg.Add(1)
		go func(i int, owner string) {
			defer wg.Done()
			v := owner
			rowCells := make([]entities.ExpansionRow, 3)
			for r := range rowCells {
				rowCells[r].Cells = []entities.CellData{{ColumnID: f.ColA, ProcessingStatus: "completed", ValueText: &v}}
			}
			<-start
			ids[i], reused[i], errs[i] = m.ReserveExpansionRowsWithCells(context.Background(), f.TableID, rowCells, "")
		}(i, owner)
	}
	// Hold a row lock on one blank row so both runs are in flight at once: the lock holder
	// stops at its cell write and the other run waits for the advisory lock. Without the
	// advisory lock both would already have picked the same blank rows by the time this
	// releases, which is the race; run back to back they almost never overlap.
	hold := db.Begin()
	require.NoError(t, hold.Error)
	defer hold.Rollback()
	require.NoError(t, hold.Exec(`SELECT id FROM "TableRow" WHERE id = ? FOR UPDATE`, f.RowID).Error)
	close(start)
	time.Sleep(300 * time.Millisecond)
	require.NoError(t, hold.Rollback().Error)
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	all := append(append([]string{}, ids[0]...), ids[1]...)
	require.Len(t, all, 6)
	seen := map[string]bool{}
	for _, id := range all {
		require.False(t, seen[id], "row %s was handed to both runs", id)
		seen[id] = true
	}
	require.Equal(t, 3, reused[0]+reused[1], "the 3 blank rows are reused exactly once in total")

	// Each blank row holds the cell of exactly one run.
	for _, row := range blank {
		var owners []string
		require.NoError(t, db.Raw(`SELECT "valueText" FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, row, f.ColA).Scan(&owners).Error)
		require.Len(t, owners, 1, "row %s must hold one cell", row)
	}
}

func TestReserveExpansionRows_RefreshesMatchedPlacesAndKeepsOtherColumns(t *testing.T) {
	db := openTestDB(t)
	m := newTestManager(db)
	f := seedRowWithTwoColumns(t, db)
	ctx := context.Background()
	place := func(key, title string) entities.ExpansionRow {
		return entities.ExpansionRow{Key: key, Cells: []entities.CellData{{ColumnID: f.ColA, ProcessingStatus: "completed", ValueText: &title}}}
	}
	first, reused, err := m.ReserveExpansionRowsWithCells(ctx, f.TableID, []entities.ExpansionRow{place("place:A", "Same"), place("place:B", "Same")}, "")
	require.NoError(t, err)
	require.Equal(t, 1, reused)
	require.Equal(t, f.RowID, first[0])
	require.NoError(t, db.Exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "valueText", "processingStatus", "createdAt", "updatedAt", "rowVersion") VALUES(gen_random_uuid(),?,?, 'My note', 'completed', now(), now(), 1)`, first[0], f.ColB).Error)
	second, reused, err := m.ReserveExpansionRowsWithCells(ctx, f.TableID, []entities.ExpansionRow{place("place:C", "New"), place("place:B", "B refreshed"), place("place:A", "A refreshed")}, "")
	require.NoError(t, err)
	require.Equal(t, 2, reused)
	require.Equal(t, []string{first[1], first[0]}, second[:2])
	var values []string
	require.NoError(t, db.Raw(`SELECT "valueText" FROM "CellData" WHERE "rowId" = ? ORDER BY "valueText"`, first[0]).Scan(&values).Error)
	require.Equal(t, []string{"A refreshed", "My note"}, values)
	require.NoError(t, db.Exec(`UPDATE "TableRow" SET "deletedAt"=now() WHERE id=?`, first[0]).Error)
	afterDelete, reused, err := m.ReserveExpansionRowsWithCells(ctx, f.TableID, []entities.ExpansionRow{place("place:A", "Back")}, "")
	require.NoError(t, err)
	require.Zero(t, reused)
	require.NotEqual(t, first[0], afterDelete[0])
}
