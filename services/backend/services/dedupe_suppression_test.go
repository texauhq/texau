package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/formula/validator"
)

type dedupeSuppressionRepoFake struct {
	nopRepo
	table        *models.TableInstance
	rows         []models.TableRow
	cellsByRow   map[string][]models.CellData
	deletedRows  []string
	upserted     []models.CellData
	suppressions []models.SuppressionList
}

func newDedupeSuppressionRepoFake(tableID, workspaceID string) *dedupeSuppressionRepoFake {
	return &dedupeSuppressionRepoFake{
		table:      &models.TableInstance{ID: tableID, WorkspaceID: workspaceID, Name: "Contacts"},
		cellsByRow: make(map[string][]models.CellData),
	}
}

func (r *dedupeSuppressionRepoFake) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	if r.table != nil && r.table.ID == tableID && (workspaceID == "" || r.table.WorkspaceID == workspaceID) {
		return r.table, nil
	}
	return nil, nil
}

func (r *dedupeSuppressionRepoFake) GetAllTableRows(_ context.Context, tableID, _ string) ([]models.TableRow, error) {
	var out []models.TableRow
	for _, row := range r.rows {
		if row.TableInstanceID == tableID {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *dedupeSuppressionRepoFake) WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (r *dedupeSuppressionRepoFake) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	if tableID == "tbl-1" && (columnID == "col-email" || columnID == "col-name" || columnID == "col-title") {
		return &models.TableColumn{ID: columnID, TableInstanceID: tableID}, nil
	}
	return nil, nil
}

func (r *dedupeSuppressionRepoFake) GetAllTableColumns(_ context.Context, tableID, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
	if tableID != "tbl-1" {
		return nil, nil
	}
	return []models.TableColumn{
		{ID: "col-email", TableInstanceID: tableID},
		{ID: "col-name", TableInstanceID: tableID},
		{ID: "col-title", TableInstanceID: tableID},
	}, nil
}

func (r *dedupeSuppressionRepoFake) GetCellsByColumnID(_ context.Context, _ string, columnID string) ([]models.CellData, error) {
	var out []models.CellData
	for _, cells := range r.cellsByRow {
		for _, c := range cells {
			if c.ColumnID == columnID {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func (r *dedupeSuppressionRepoFake) GetCellsByColumnIDs(_ context.Context, _ string, _ string, columnIDs []string) ([]models.CellData, error) {
	want := make(map[string]bool, len(columnIDs))
	for _, id := range columnIDs {
		want[id] = true
	}
	var out []models.CellData
	for _, cells := range r.cellsByRow {
		for _, c := range cells {
			if want[c.ColumnID] {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func (r *dedupeSuppressionRepoFake) GetCellsByRowID(_ context.Context, rowID string) ([]models.CellData, error) {
	return r.cellsByRow[rowID], nil
}

func (r *dedupeSuppressionRepoFake) UpsertCellVersioned(_ context.Context, cell *models.CellData) (int, *models.CellData, error) {
	r.upserted = append(r.upserted, *cell)
	cells := r.cellsByRow[cell.RowID]
	for i := range cells {
		if cells[i].ColumnID == cell.ColumnID {
			old := cells[i]
			cells[i] = *cell
			r.cellsByRow[cell.RowID] = cells
			return 2, &old, nil
		}
	}
	r.cellsByRow[cell.RowID] = append(cells, *cell)
	return 1, nil, nil
}

func (r *dedupeSuppressionRepoFake) DeleteTableRows(_ context.Context, rowIDs []string) (int, error) {
	delSet := make(map[string]bool, len(rowIDs))
	for _, id := range rowIDs {
		delSet[id] = true
		r.deletedRows = append(r.deletedRows, id)
	}
	var kept []models.TableRow
	for _, row := range r.rows {
		if !delSet[row.ID] {
			kept = append(kept, row)
		}
	}
	r.rows = kept
	return len(rowIDs), nil
}

func (r *dedupeSuppressionRepoFake) AddSuppressionEntries(_ context.Context, entries []models.SuppressionList) error {
	for _, e := range entries {
		e.Kind = strings.ToLower(strings.TrimSpace(e.Kind))
		e.Value = strings.ToLower(strings.TrimSpace(e.Value))
		r.suppressions = append(r.suppressions, e)
	}
	return nil
}

func (r *dedupeSuppressionRepoFake) ListSuppressionEntries(_ context.Context, workspaceID, kind string) ([]models.SuppressionList, error) {
	var out []models.SuppressionList
	for _, s := range r.suppressions {
		if s.WorkspaceID == workspaceID && (kind == "" || s.Kind == kind) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *dedupeSuppressionRepoFake) IsSuppressed(_ context.Context, workspaceID, kind, value string) (bool, error) {
	norm := strings.ToLower(strings.TrimSpace(value))
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		k = "email"
	}
	for _, s := range r.suppressions {
		if s.WorkspaceID == workspaceID && s.Kind == k && strings.ToLower(s.Value) == norm {
			return true, nil
		}
	}
	return false, nil
}

func TestDedupeTable_Strategies(t *testing.T) {
	now := time.Now().UTC()
	seed := func() *dedupeSuppressionRepoFake {
		repo := newDedupeSuppressionRepoFake("tbl-1", "ws-1")
		repo.rows = []models.TableRow{
			{ID: "r1", TableInstanceID: "tbl-1", CreatedAt: now.Add(-2 * time.Hour)},
			{ID: "r2", TableInstanceID: "tbl-1", CreatedAt: now.Add(-1 * time.Hour)},
			{ID: "r3", TableInstanceID: "tbl-1", CreatedAt: now},
			{ID: "r4", TableInstanceID: "tbl-1", CreatedAt: now.Add(time.Minute)},
		}
		repo.cellsByRow["r1"] = []models.CellData{
			{ID: "c1", RowID: "r1", ColumnID: "col-email", ValueText: strPtr("alice@example.com")},
			{ID: "c2", RowID: "r1", ColumnID: "col-name", ValueText: strPtr("Alice")},
		}
		repo.cellsByRow["r2"] = []models.CellData{
			{ID: "c3", RowID: "r2", ColumnID: "col-email", ValueText: strPtr("ALICE@example.com")},
			{ID: "c4", RowID: "r2", ColumnID: "col-title", ValueText: strPtr("VP Sales")},
		}
		repo.cellsByRow["r3"] = []models.CellData{
			{ID: "c5", RowID: "r3", ColumnID: "col-email", ValueText: strPtr("bob@example.com")},
		}
		repo.cellsByRow["r4"] = []models.CellData{
			{ID: "c6", RowID: "r4", ColumnID: "col-email", ValueNumber: nil},
		}
		return repo
	}

	t.Run("keep_first", func(t *testing.T) {
		repo := seed()
		svc := &service{repo: repo}
		res, err := svc.DedupeTable(context.Background(), DedupeTableRequest{
			WorkspaceID: "ws-1",
			TableID:     "tbl-1",
			KeyColumnID: "col-email",
			Strategy:    DedupeKeepFirst,
		})
		require.NoError(t, err)
		assert.Equal(t, 1, res.DuplicateGroups)
		assert.Equal(t, []string{"r2"}, res.DeletedRowIDs)
	})

	t.Run("keep_newest", func(t *testing.T) {
		repo := seed()
		svc := &service{repo: repo}
		res, err := svc.DedupeTable(context.Background(), DedupeTableRequest{
			WorkspaceID: "ws-1",
			TableID:     "tbl-1",
			KeyColumnID: "col-email",
			Strategy:    DedupeKeepNewest,
		})
		require.NoError(t, err)
		assert.Equal(t, 1, res.DuplicateGroups)
		assert.Equal(t, []string{"r1"}, res.DeletedRowIDs)
	})

	t.Run("merge_non_empty", func(t *testing.T) {
		repo := seed()
		svc := &service{repo: repo}
		res, err := svc.DedupeTable(context.Background(), DedupeTableRequest{
			WorkspaceID: "ws-1",
			TableID:     "tbl-1",
			KeyColumnID: "col-email",
			Strategy:    DedupeMergeNonEmpty,
		})
		require.NoError(t, err)
		assert.Equal(t, 1, res.DuplicateGroups)
		assert.Equal(t, 1, res.MergedRows)
		assert.Equal(t, []string{"r2"}, res.DeletedRowIDs)
		require.Len(t, repo.upserted, 1)
		assert.Empty(t, repo.upserted[0].ID, "upserted merged cell must clear primary key ID")
		assert.Equal(t, "r1", repo.upserted[0].RowID)
		assert.Equal(t, "col-title", repo.upserted[0].ColumnID)
		assert.Equal(t, "VP Sales", *repo.upserted[0].ValueText)
	})
}

func TestSuppressionList_AddCheckAndFormulaRegistration(t *testing.T) {
	repo := newDedupeSuppressionRepoFake("tbl-1", "ws-1")
	svc := &service{repo: repo}

	err := svc.AddSuppressionEntries(context.Background(), "ws-1", "user-1", []SuppressionEntryInput{
		{Kind: "email", Value: "Blocked@Example.com", Reason: "opted out"},
		{Kind: "domain", Value: "competitor.io", Reason: "competitor"},
	})
	require.NoError(t, err)

	suppressed, err := svc.IsSuppressedValue(context.Background(), "ws-1", "email", "blocked@example.com")
	require.NoError(t, err)
	assert.True(t, suppressed)

	notSuppressed, err := svc.IsSuppressedValue(context.Background(), "ws-1", "email", "ok@example.com")
	require.NoError(t, err)
	assert.False(t, notSuppressed)

	// Verify RANK_BY_GROUP and IS_SUPPRESSED are registered in formula validator.
	_, okRank := validator.AllowedFunctions["RANK_BY_GROUP"]
	assert.True(t, okRank, "RANK_BY_GROUP must be registered in formula validator")
	_, okSup := validator.AllowedFunctions["IS_SUPPRESSED"]
	assert.True(t, okSup, "IS_SUPPRESSED must be registered in formula validator")
}
