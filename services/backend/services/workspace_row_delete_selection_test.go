package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func deleteTestRowID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

func deleteTestRowIDs(n int) []string {
	ids := make([]string, n)
	for i := 0; i < n; i++ {
		ids[i] = deleteTestRowID(i + 1)
	}
	return ids
}

// deleteRowsRepo records each DeleteTableRows call. The embedded selection repo
// answers the id lookup that a selection resolves before those calls.
type deleteRowsRepo struct {
	selectionMockRepo
	batches [][]string
	fail    error
}

func (r *deleteRowsRepo) DeleteTableRows(_ context.Context, rowIDs []string) (int, error) {
	r.batches = append(r.batches, append([]string(nil), rowIDs...))
	if r.fail != nil {
		return 0, r.fail
	}
	return len(rowIDs), nil
}

func newDeleteRowsService(repo *deleteRowsRepo) *service {
	return &service{
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
}

func TestDeleteRowsRequest_RejectsBothRowIDsAndSelection(t *testing.T) {
	req := &requests.DeleteRowsRequest{
		RowIDs:    []string{deleteTestRowID(1)},
		Selection: &requests.RowSelection{Mode: "all"},
	}

	_, err := req.ToSelection()

	require.Error(t, err)
	require.Contains(t, err.Error(), "exactly one of rowIds or selection")
}

func TestDeleteRowsRequest_RejectsNeitherRowIDsNorSelection(t *testing.T) {
	_, err := (&requests.DeleteRowsRequest{}).ToSelection()

	require.Error(t, err)
	require.Contains(t, err.Error(), "exactly one of rowIds or selection")
}

func TestDeleteRowsRequest_BareRowIDsBecomeIDsSelection(t *testing.T) {
	rowID := deleteTestRowID(1)
	sel, err := (&requests.DeleteRowsRequest{RowIDs: []string{rowID}}).ToSelection()

	require.NoError(t, err)
	require.Equal(t, "ids", sel.Mode)
	require.Equal(t, []string{rowID}, sel.RowIDs)
}

func TestDeleteTableRowsFromWorkspace_AllModeDeletesInBatchesOf5000(t *testing.T) {
	const rowCount = 12000
	repo := &deleteRowsRepo{}
	repo.rowIDs = deleteTestRowIDs(rowCount)
	svc := newDeleteRowsService(repo)

	result, err := svc.DeleteTableRowsFromWorkspace(context.Background(), "ws-a", "tbl-a",
		&requests.RowSelection{Mode: "all"})

	require.NoError(t, err)
	require.Len(t, repo.batches, 3, "12,000 rows are deleted in three batches")
	require.Equal(t, []int{5000, 5000, 2000}, batchLengths(repo.batches))
	for _, batch := range repo.batches {
		require.LessOrEqual(t, len(batch), 5000)
	}
	require.Equal(t, rowCount, result["deletedCount"])
	_, hasRowIDs := result["rowIds"]
	require.False(t, hasRowIDs, "all mode returns deletedCount only")
}

func TestDeleteTableRowsFromWorkspace_ExcludedRowIDsAreNeverDeleted(t *testing.T) {
	const rowCount = 12000
	excluded := []string{deleteTestRowID(1), deleteTestRowID(5001), deleteTestRowID(12000)}
	repo := &deleteRowsRepo{}
	repo.rowIDs = deleteTestRowIDs(rowCount)
	svc := newDeleteRowsService(repo)

	result, err := svc.DeleteTableRowsFromWorkspace(context.Background(), "ws-a", "tbl-a",
		&requests.RowSelection{Mode: "all", ExcludedRowIDs: excluded})

	require.NoError(t, err)
	require.Equal(t, rowCount-len(excluded), result["deletedCount"])
	for _, batch := range repo.batches {
		for _, id := range excluded {
			require.NotContains(t, batch, id)
		}
		require.LessOrEqual(t, len(batch), 5000)
	}
}

func TestDeleteTableRowsFromWorkspace_IDsModeReturnsDeletedRowIDs(t *testing.T) {
	inScope := deleteTestRowID(1)
	outside := deleteTestRowID(2)
	repo := &deleteRowsRepo{}
	repo.rows = []models.TableRow{{ID: inScope}}
	svc := newDeleteRowsService(repo)

	result, err := svc.DeleteTableRowsFromWorkspace(context.Background(), "ws-a", "tbl-a",
		&requests.RowSelection{Mode: "ids", RowIDs: []string{inScope, outside}})

	require.NoError(t, err)
	require.Equal(t, 1, result["deletedCount"])
	require.Equal(t, []string{inScope}, result["rowIds"])
	require.Len(t, repo.batches, 1)
	require.Equal(t, []string{inScope}, repo.batches[0])
}

func TestDeleteTableRowsFromWorkspace_AllModeMatchingNothingDeletesNothing(t *testing.T) {
	repo := &deleteRowsRepo{}
	svc := newDeleteRowsService(repo)

	result, err := svc.DeleteTableRowsFromWorkspace(context.Background(), "ws-a", "tbl-a",
		&requests.RowSelection{Mode: "all"})

	require.NoError(t, err)
	require.Empty(t, repo.batches)
	require.Equal(t, 0, result["deletedCount"])
	_, hasRowIDs := result["rowIds"]
	require.False(t, hasRowIDs)
}

func TestDeleteTableRowsFromWorkspace_SumsRepoDeletedCounts(t *testing.T) {
	inner := &deleteRowsRepo{}
	inner.rows = []models.TableRow{{ID: deleteTestRowID(1)}, {ID: deleteTestRowID(2)}}
	// One of the two rows is already gone. The count is what the repo deleted.
	repo := &countingDeleteRepo{deleteRowsRepo: inner, deleted: 1}
	svc := newDeleteRowsService(inner)
	svc.repo = repo

	result, err := svc.DeleteTableRowsFromWorkspace(context.Background(), "ws-a", "tbl-a",
		&requests.RowSelection{Mode: "ids", RowIDs: []string{deleteTestRowID(1), deleteTestRowID(2)}})

	require.NoError(t, err)
	require.Equal(t, 1, result["deletedCount"])
	require.Len(t, inner.batches, 1)
}

type countingDeleteRepo struct {
	*deleteRowsRepo
	deleted int
}

func (r *countingDeleteRepo) DeleteTableRows(ctx context.Context, rowIDs []string) (int, error) {
	if _, err := r.deleteRowsRepo.DeleteTableRows(ctx, rowIDs); err != nil {
		return 0, err
	}
	return r.deleted, nil
}

func batchLengths(batches [][]string) []int {
	lengths := make([]int, len(batches))
	for i, batch := range batches {
		lengths[i] = len(batch)
	}
	return lengths
}
