package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// unconnectedRepo records the cells written for skipped columns and the cells the repo holds.
type unconnectedRepo struct {
	runShapesRepo
	written  []*models.CellData
	existing []models.CellData
}

func (r *unconnectedRepo) BulkUpsertCellData(_ context.Context, cells []*models.CellData) error {
	r.written = append(r.written, cells...)
	return nil
}

func (r *unconnectedRepo) GetCellsByColumnIDsAndRowIDs(_ context.Context, _, _ string, columnIDs, rowIDs []string) ([]models.CellData, error) {
	var out []models.CellData
	for _, c := range r.existing {
		if contains(columnIDs, c.ColumnID) && contains(rowIDs, c.RowID) {
			out = append(out, c)
		}
	}
	return out, nil
}

func contains(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func newUnconnectedService() (*service, *unconnectedRepo) {
	svc, shapes := newRunShapesService(false, false)
	repo := &unconnectedRepo{runShapesRepo: *shapes}
	svc.repo = repo
	return svc, repo
}

// Run all with one unconnected column runs the connected ones and writes the missing-connection
// error as a failed cell of the skipped column on every row of the run.
func TestRunTable_UnconnectedColumnIsSkippedWithFailedCells(t *testing.T) {
	for _, req := range []*requests.RunTableRequest{
		runShapeRequest(requests.JobTargetTypeTable, nil),
		runShapeRequest(requests.JobTargetTypeRow, []string{"r1", "r2"}),
	} {
		svc, repo := newUnconnectedService()
		_, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", req)
		require.NoError(t, err)

		want := backenderr.MissingIntegrationAccount("HubSpot").GetMessage()
		require.Len(t, repo.written, 2, "one failed cell per row")
		for _, c := range repo.written {
			assert.Equal(t, "hub", c.ColumnID)
			assert.Equal(t, "failed", c.ProcessingStatus)
			require.NotNil(t, c.ValidationError)
			assert.Equal(t, want, *c.ValidationError)
		}
		assert.ElementsMatch(t, []string{"r1", "r2"}, []string{repo.written[0].RowID, repo.written[1].RowID})
	}
}

// A cell that holds a result is not replaced by the error.
func TestRunTable_UnconnectedColumnKeepsCompletedCells(t *testing.T) {
	svc, repo := newUnconnectedService()
	repo.existing = []models.CellData{{RowID: "r1", ColumnID: "hub", ProcessingStatus: "completed", ValueText: strPtr("kept")}}
	_, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", runShapeRequest(requests.JobTargetTypeTable, nil))
	require.NoError(t, err)
	require.Len(t, repo.written, 1)
	assert.Equal(t, "r2", repo.written[0].RowID)
}

// Running the unconnected column alone, or a run in which nothing can run, is still refused.
func TestRunTable_UnconnectedColumnAloneIsRefused(t *testing.T) {
	svc, repo := newUnconnectedService()
	_, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", runShapeRequest(requests.JobTargetTypeColumn, nil, "hub"))
	var be *backenderr.DomainError
	require.True(t, errors.As(err, &be), "%v", err)
	assert.Equal(t, backenderr.CodeMissingIntegrationAccount, be.Code)
	assert.Empty(t, repo.written)

	// Table of one runnable column, unconnected.
	svc, repo = newUnconnectedService()
	only := runShapesTable(false)
	only.Columns = []models.TableColumn{only.Columns[0], only.Columns[1]}
	repo.table = only
	_, err = svc.RunTable(context.Background(), "t1", "user-1", "ws1", runShapeRequest(requests.JobTargetTypeTable, nil))
	require.True(t, errors.As(err, &be), "%v", err)
	assert.Equal(t, backenderr.CodeMissingIntegrationAccount, be.Code)
	assert.Empty(t, repo.written)
}
