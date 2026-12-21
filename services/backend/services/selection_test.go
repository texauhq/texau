package services

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

const (
	selectionTableID = "table-1"
	selectionWSID    = "ws-1"
	selectionColID   = "11111111-1111-4111-8111-111111111111"
)

func newSelectionService(repo *selectionMockRepo) *service {
	return &service{
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
}

// selectionMockRepo is an in-memory table. GetRowMetadataByIDs returns only rows
// that belong to this table, which is how the real query scopes by table id.
type selectionMockRepo struct {
	nopRepo
	rows      []models.TableRow
	cells     []models.CellData
	rowIDs    []string
	metaCalls [][]string
	listCalls int
}

func (r *selectionMockRepo) GetTableByIDWithColumns(context.Context, string, string) (*models.TableInstance, error) {
	return &models.TableInstance{
		ID:      selectionTableID,
		Columns: []models.TableColumn{{ID: selectionColID}},
	}, nil
}

func (r *selectionMockRepo) GetColumnByID(_ context.Context, columnID string) (*models.TableColumn, error) {
	if columnID == selectionColID {
		return &models.TableColumn{ID: selectionColID, DataType: "text"}, nil
	}
	return nil, fmt.Errorf("column %s not found", columnID)
}

func (r *selectionMockRepo) GetAllTableRows(context.Context, string, string) ([]models.TableRow, error) {
	return r.rows, nil
}

func (r *selectionMockRepo) GetCellsByColumnIDs(context.Context, string, string, []string) ([]models.CellData, error) {
	return r.cells, nil
}

func (r *selectionMockRepo) SearchTableCells(_ context.Context, _, _, query string) ([]string, error) {
	if query == "" {
		return nil, nil
	}
	needle := strings.ToLower(query)
	seen := map[string]bool{}
	var ids []string
	for _, cell := range r.cells {
		if cell.ValueText == nil || !strings.Contains(strings.ToLower(*cell.ValueText), needle) {
			continue
		}
		if seen[cell.RowID] {
			continue
		}
		seen[cell.RowID] = true
		ids = append(ids, cell.RowID)
	}
	return ids, nil
}

func (r *selectionMockRepo) GetTableRowsByIDs(_ context.Context, _, _ string, rowIDs []string, page, limit int) ([]models.TableRow, int, error) {
	total := len(rowIDs)
	if page < 1 || limit < 1 {
		return []models.TableRow{}, total, nil
	}
	start := (page - 1) * limit
	if start >= len(rowIDs) {
		return []models.TableRow{}, total, nil
	}
	end := start + limit
	if end > len(rowIDs) {
		end = len(rowIDs)
	}
	out := make([]models.TableRow, 0, end-start)
	for _, id := range rowIDs[start:end] {
		out = append(out, models.TableRow{ID: id})
	}
	return out, total, nil
}

func (r *selectionMockRepo) GetTableRowIDs(_ context.Context, _, _ string, limit int) ([]string, int, error) {
	r.listCalls++
	ids := r.rowIDs
	if ids == nil {
		ids = make([]string, len(r.rows))
		for i, row := range r.rows {
			ids[i] = row.ID
		}
	}
	out := append([]string(nil), ids...)
	if limit >= 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, len(ids), nil
}

func (r *selectionMockRepo) GetRowMetadataByIDs(_ context.Context, _, _ string, rowIDs []string) ([]models.TableRow, error) {
	r.metaCalls = append(r.metaCalls, append([]string(nil), rowIDs...))
	have := make(map[string]bool, len(r.rows))
	for _, row := range r.rows {
		have[row.ID] = true
	}
	var out []models.TableRow
	for _, id := range rowIDs {
		if have[id] {
			out = append(out, models.TableRow{ID: id})
		}
	}
	return out, nil
}

func collectSelectedIDs(t *testing.T, svc *service, sel *requests.RowSelection) (int, [][]string) {
	t.Helper()
	var batches [][]string
	total, err := svc.forEachSelectedRowIDBatch(context.Background(), selectionTableID, selectionWSID, sel, func(ids []string) error {
		batches = append(batches, append([]string(nil), ids...))
		return nil
	})
	require.NoError(t, err)
	return total, batches
}

func flattenBatches(batches [][]string) []string {
	var ids []string
	for _, batch := range batches {
		ids = append(ids, batch...)
	}
	return ids
}

func TestForEachSelectedRowIDBatch_IDsModeDropsOtherTables(t *testing.T) {
	inTable := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	alsoInTable := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	otherTable := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	repo := &selectionMockRepo{rows: []models.TableRow{{ID: inTable}, {ID: alsoInTable}}}
	svc := newSelectionService(repo)

	total, batches := collectSelectedIDs(t, svc, &requests.RowSelection{
		Mode:   "ids",
		RowIDs: []string{otherTable, inTable, alsoInTable},
	})

	got := flattenBatches(batches)
	require.Equal(t, []string{inTable, alsoInTable}, got)
	require.Equal(t, len(got), total)
	require.NotEmpty(t, repo.metaCalls)
	require.Zero(t, repo.listCalls)
}

func TestForEachSelectedRowIDBatch_AllWithoutFilterSubtractsExcluded(t *testing.T) {
	keepLow := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	drop := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	keepHigh := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	repo := &selectionMockRepo{rowIDs: []string{keepHigh, drop, keepLow}}
	svc := newSelectionService(repo)

	total, batches := collectSelectedIDs(t, svc, &requests.RowSelection{
		Mode:           "all",
		ExcludedRowIDs: []string{drop},
	})

	got := flattenBatches(batches)
	require.Equal(t, []string{keepLow, keepHigh}, got)
	require.Equal(t, 2, total)
	require.Equal(t, 1, repo.listCalls)
	require.Empty(t, repo.metaCalls)
}

func TestForEachSelectedRowIDBatch_FilterMatchesGetTableDataPages(t *testing.T) {
	// Ids are chosen so filter+search intersection order is not id order.
	// 0003 sorts after 0001, and its cell is stored first so search returns it first.
	rowEarly := "00000000-0000-4000-8000-000000000001"
	rowMiddle := "00000000-0000-4000-8000-000000000002"
	rowLate := "00000000-0000-4000-8000-000000000003"
	rowOther := "00000000-0000-4000-8000-000000000004"
	text := func(rowID, value string) models.CellData {
		v := value
		return models.CellData{RowID: rowID, ColumnID: selectionColID, ValueText: &v}
	}
	repo := &selectionMockRepo{
		rows: []models.TableRow{{ID: rowEarly}, {ID: rowMiddle}, {ID: rowLate}, {ID: rowOther}},
		cells: []models.CellData{
			text(rowLate, "Acme north"),
			text(rowEarly, "Acme north"),
			text(rowMiddle, "Acme south"),
			text(rowOther, "Beta north"),
		},
	}
	svc := newSelectionService(repo)
	filter := map[string]interface{}{
		"advancedFilter": map[string]interface{}{
			"operator": "and",
			"conditions": []interface{}{
				map[string]interface{}{
					"columnId": selectionColID,
					"operator": "is",
					"value":    "Acme north",
				},
			},
		},
	}
	const search = "north"

	var pages []string
	for page := 1; ; page++ {
		result, err := svc.GetTableData(context.Background(), selectionTableID, selectionWSID, page, 1, filter, search, "", "")
		require.NoError(t, err)
		data := result["data"].([]map[string]interface{})
		for _, row := range data {
			pages = append(pages, row["id"].(string))
		}
		totalPages := result["pagination"].(map[string]interface{})["totalPages"].(int)
		if page >= totalPages || len(data) == 0 {
			break
		}
	}
	require.Equal(t, []string{rowLate, rowEarly}, pages, "GetTableData page order follows the search intersection, not id order")

	total, batches := collectSelectedIDs(t, svc, &requests.RowSelection{
		Mode:   "all",
		Filter: filter,
		Search: search,
	})
	got := flattenBatches(batches)
	require.True(t, sort.StringsAreSorted(got))
	sort.Strings(pages)
	require.Equal(t, pages, got)
	require.Equal(t, len(got), total)
}

func TestForEachSelectedRowIDBatch_BatchesOf5000(t *testing.T) {
	const n = 12000
	ids := make([]string, n)
	for i := n - 1; i >= 0; i-- {
		ids[i] = fmt.Sprintf("row-%05d", i)
	}
	repo := &selectionMockRepo{rowIDs: ids}
	svc := newSelectionService(repo)

	total, batches := collectSelectedIDs(t, svc, &requests.RowSelection{Mode: "all"})

	require.Equal(t, n, total)
	require.Len(t, batches, 3)
	require.Len(t, batches[0], 5000)
	require.Len(t, batches[1], 5000)
	require.Len(t, batches[2], 2000)
	flat := flattenBatches(batches)
	require.True(t, sort.StringsAreSorted(flat))
	require.Equal(t, "row-00000", flat[0])
	require.Equal(t, "row-11999", flat[len(flat)-1])
}

func TestRowSelectionValidate(t *testing.T) {
	id := uuid.NewString()
	okIDs := &requests.RowSelection{Mode: "ids", RowIDs: []string{id}}
	require.NoError(t, okIDs.Validate())

	okAll := &requests.RowSelection{
		Mode:           "all",
		Filter:         map[string]interface{}{"advancedFilter": map[string]interface{}{"operator": "and"}},
		Search:         "acme",
		ExcludedRowIDs: []string{id},
	}
	require.NoError(t, okAll.Validate())

	withFilter := &requests.RowSelection{
		Mode:   "ids",
		RowIDs: []string{id},
		Filter: map[string]interface{}{"advancedFilter": map[string]interface{}{}},
	}
	require.ErrorContains(t, withFilter.Validate(), "filter")

	withRowIDs := &requests.RowSelection{Mode: "all", RowIDs: []string{id}}
	require.ErrorContains(t, withRowIDs.Validate(), "rowIds")

	excluded := make([]string, 5001)
	for i := range excluded {
		excluded[i] = uuid.NewString()
	}
	tooMany := &requests.RowSelection{Mode: "all", ExcludedRowIDs: excluded}
	require.ErrorContains(t, tooMany.Validate(), "excludedRowIds")

	unknown := &requests.RowSelection{Mode: "table"}
	require.ErrorContains(t, unknown.Validate(), "mode")
}
