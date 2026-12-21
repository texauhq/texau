package data

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

func textCell(rowID, columnID, value string) *models.CellData {
	return &models.CellData{RowID: rowID, ColumnID: columnID, ValueText: &value, ProcessingStatus: "idle"}
}

func loadRow(t *testing.T, db *gorm.DB, rowID string) models.TableRow {
	t.Helper()
	var row models.TableRow
	require.NoError(t, db.Raw(`SELECT * FROM "TableRow" WHERE id = ?`, rowID).Scan(&row).Error)
	return row
}

func loadCell(t *testing.T, db *gorm.DB, rowID, columnID string) models.CellData {
	t.Helper()
	var cell models.CellData
	require.NoError(t, db.Raw(`SELECT * FROM "CellData" WHERE "rowId" = ? AND "columnId" = ?`, rowID, columnID).Scan(&cell).Error)
	return cell
}

func TestUpsertCellVersioned_BumpsRowVersionAndStampsCell(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	f := seedRowWithTwoColumns(t, db) // row.version == 1
	ctx := context.Background()

	v, old, err := repo.UpsertCellVersioned(ctx, textCell(f.RowID, f.ColA, "a1"))
	require.NoError(t, err)
	assert.Equal(t, 2, v)
	assert.Nil(t, old)
	assert.Equal(t, 2, loadRow(t, db, f.RowID).Version)
	assert.Equal(t, 2, loadCell(t, db, f.RowID, f.ColA).RowVersion)

	v, old, err = repo.UpsertCellVersioned(ctx, textCell(f.RowID, f.ColA, "a2"))
	require.NoError(t, err)
	assert.Equal(t, 3, v)
	require.NotNil(t, old)
	require.NotNil(t, old.ValueText)
	assert.Equal(t, "a1", *old.ValueText)
	assert.Equal(t, "a2", *loadCell(t, db, f.RowID, f.ColA).ValueText)
}

func TestUpsertCellVersioned_MissingRow(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	f := seedRowWithTwoColumns(t, db)

	_, _, err := repo.UpsertCellVersioned(context.Background(), textCell("00000000-0000-0000-0000-000000000001", f.ColA, "x"))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestUpsertCellVersioned_ConcurrentDifferentCells(t *testing.T) {
	pool := openTestPool(t)
	repo := newTestRepo(pool)
	f := seedRowWithTwoColumns(t, pool)
	ctx := context.Background()

	const writers = 20
	var wg sync.WaitGroup
	errs := make([]error, writers)
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			col := f.ColA
			if i%2 == 1 {
				col = f.ColB
			}
			_, _, errs[i] = repo.UpsertCellVersioned(ctx, textCell(f.RowID, col, fmt.Sprintf("%d", i)))
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	row := loadRow(t, pool, f.RowID)
	assert.Equal(t, 1+writers, row.Version)
	a, b := loadCell(t, pool, f.RowID, f.ColA), loadCell(t, pool, f.RowID, f.ColB)
	require.NotNil(t, a.ValueText)
	require.NotNil(t, b.ValueText)
	assert.Contains(t, []string{"0", "2", "4", "6", "8", "10", "12", "14", "16", "18"}, *a.ValueText)
	assert.Contains(t, []string{"1", "3", "5", "7", "9", "11", "13", "15", "17", "19"}, *b.ValueText)
	assert.NotEqual(t, a.RowVersion, b.RowVersion)
	assert.Equal(t, row.Version, max(a.RowVersion, b.RowVersion))
}

func TestUpsertCellVersioned_ConcurrentSameCell_LastWriteWins(t *testing.T) {
	pool := openTestPool(t)
	repo := newTestRepo(pool)
	f := seedRowWithTwoColumns(t, pool)
	ctx := context.Background()

	const writers = 20
	var wg sync.WaitGroup
	versions := make([]int, writers)
	errs := make([]error, writers)
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			versions[i], _, errs[i] = repo.UpsertCellVersioned(ctx, textCell(f.RowID, f.ColA, fmt.Sprint(i)))
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	winner := 0
	for i, v := range versions {
		if v > versions[winner] {
			winner = i
		}
	}
	cell := loadCell(t, pool, f.RowID, f.ColA)
	require.NotNil(t, cell.ValueText)
	assert.Equal(t, fmt.Sprint(winner), *cell.ValueText)
	assert.Equal(t, 1+writers, versions[winner])
	assert.Equal(t, 1+writers, cell.RowVersion)
}

func TestBulkUpsertCellsVersioned_SharesRowVersionAndReturnsOlds(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	f := seedRowWithTwoColumns(t, db)
	ctx := context.Background()

	cells := []*models.CellData{textCell(f.RowID, f.ColA, "a1"), textCell(f.RowID, f.ColB, "b1")}
	versions, olds, err := repo.BulkUpsertCellsVersioned(ctx, cells)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{f.RowID: 3}, versions) // 1 + 2 cells
	assert.Empty(t, olds)
	assert.Equal(t, 3, cells[0].RowVersion)
	assert.Equal(t, 3, cells[1].RowVersion)
	assert.Equal(t, 3, loadRow(t, db, f.RowID).Version)
	assert.Equal(t, 3, loadCell(t, db, f.RowID, f.ColA).RowVersion)
	assert.Equal(t, 3, loadCell(t, db, f.RowID, f.ColB).RowVersion)

	versions, olds, err = repo.BulkUpsertCellsVersioned(ctx, []*models.CellData{textCell(f.RowID, f.ColA, "a2")})
	require.NoError(t, err)
	assert.Equal(t, map[string]int{f.RowID: 4}, versions)
	old := olds[f.RowID+":"+f.ColA]
	require.NotNil(t, old)
	require.NotNil(t, old.ValueText)
	assert.Equal(t, "a1", *old.ValueText)
	assert.Equal(t, "a2", *loadCell(t, db, f.RowID, f.ColA).ValueText)

	// Legacy entry points keep working and also bump versions.
	require.NoError(t, repo.BulkUpsertCellData(ctx, []*models.CellData{textCell(f.RowID, f.ColB, "b2")}))
	assert.Equal(t, 5, loadRow(t, db, f.RowID).Version)
}

func TestBulkUpsertCellsVersioned_MissingRowWritesNothing(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	f := seedRowWithTwoColumns(t, db)

	_, _, err := repo.BulkUpsertCellsVersioned(context.Background(), []*models.CellData{
		textCell(f.RowID, f.ColA, "a"),
		textCell("00000000-0000-0000-0000-000000000001", f.ColA, "x"),
	})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	assert.Equal(t, 1, loadRow(t, db, f.RowID).Version)
}

func TestBulkUpsertCellsVersioned_OppositeOrderNoDeadlock(t *testing.T) {
	pool := openTestPool(t)
	repo := newTestRepo(pool)
	f := seedRowWithTwoColumns(t, pool)
	rowIDs := seedRows(t, pool, f.TableID, 50)
	ctx := context.Background()

	build := func(descending bool, round int) []*models.CellData {
		cells := make([]*models.CellData, len(rowIDs))
		for i := range rowIDs {
			id := rowIDs[i]
			if descending {
				id = rowIDs[len(rowIDs)-1-i]
			}
			cells[i] = textCell(id, f.ColA, fmt.Sprintf("%v-%d", descending, round))
		}
		return cells
	}

	const rounds = 20
	var wg sync.WaitGroup
	errs := make(chan error, 2*rounds)
	for _, descending := range []bool{false, true} {
		wg.Add(1)
		go func(descending bool) {
			defer wg.Done()
			for round := 0; round < rounds; round++ {
				if _, _, err := repo.BulkUpsertCellsVersioned(ctx, build(descending, round)); err != nil {
					errs <- err
				}
			}
		}(descending)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err) // a deadlock surfaces as SQLSTATE 40P01
	}
	for _, id := range rowIDs {
		assert.Equal(t, 1+2*rounds, loadRow(t, pool, id).Version)
	}
}

func TestUpsertCellVersioned_PreservesManualOverrideOnNonUserWrites(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	f := seedRowWithTwoColumns(t, db)
	ctx := context.Background()

	// Seed a manually overridden cell.
	manualCell := textCell(f.RowID, f.ColA, "manual-value")
	manualCell.IsManualOverride = true
	manualCell.ProcessingStatus = "completed"
	_, _, err := repo.UpsertCellVersioned(ctx, manualCell)
	require.NoError(t, err)

	// Non-user single upsert (e.g., webhook, dedupe, drip fail) must NOT overwrite locked cell.
	nonUserSingle := textCell(f.RowID, f.ColA, "webhook-value")
	nonUserSingle.ProcessingStatus = "failed"
	_, _, err = repo.UpsertCellVersioned(ctx, nonUserSingle)
	require.NoError(t, err)

	got := loadCell(t, db, f.RowID, f.ColA)
	require.NotNil(t, got.ValueText)
	assert.Equal(t, "manual-value", *got.ValueText)
	assert.Equal(t, "completed", got.ProcessingStatus)
	assert.True(t, got.IsManualOverride)

	// Non-user bulk upsert (e.g., CSV import) must NOT overwrite locked cell.
	nonUserBulk := textCell(f.RowID, f.ColA, "csv-value")
	_, _, err = repo.BulkUpsertCellsVersioned(ctx, []*models.CellData{nonUserBulk})
	require.NoError(t, err)

	got = loadCell(t, db, f.RowID, f.ColA)
	require.NotNil(t, got.ValueText)
	assert.Equal(t, "manual-value", *got.ValueText)
	assert.True(t, got.IsManualOverride)

	// Explicit user unlock (ForceOverwriteManualOverride) DOES clear the lock.
	unlockCell := textCell(f.RowID, f.ColA, "")
	unlockCell.IsManualOverride = false
	unlockCell.ForceOverwriteManualOverride = true
	_, _, err = repo.UpsertCellVersioned(ctx, unlockCell)
	require.NoError(t, err)

	got = loadCell(t, db, f.RowID, f.ColA)
	assert.False(t, got.IsManualOverride)
}
