package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// =============================================================
// Minimal mock repo for CopyColumnsFromTable tests.
// Embeds nopRepo and overrides only the methods the flow touches.
// =============================================================

type copyColumnsMockRepo struct {
	nopRepo

	tablesByID    map[string]*models.TableInstance
	createdCols   []models.TableColumn
	rowIDs        []string
	copyRowsCalls int
	copiedColMaps []map[string]string
}

func (m *copyColumnsMockRepo) GetTableByIDWithColumns(ctx context.Context, id, wsID string) (*models.TableInstance, error) {
	if t, ok := m.tablesByID[id]; ok {
		return t, nil
	}
	return nil, errors.New("table not found")
}

func (m *copyColumnsMockRepo) CreateTableColumn(ctx context.Context, column *models.TableColumn) error {
	m.createdCols = append(m.createdCols, *column)
	return nil
}

func (m *copyColumnsMockRepo) GetTableRowIDs(ctx context.Context, tableID, wsID string, limit int) ([]string, int, error) {
	return m.rowIDs, len(m.rowIDs), nil
}

func (m *copyColumnsMockRepo) CopyRowsAndCells(ctx context.Context, sourceTableID, destTableID string, rowIDs []string, columnIDMap map[string]string) (int, error) {
	m.copyRowsCalls++
	m.copiedColMaps = append(m.copiedColMaps, columnIDMap)
	return len(rowIDs), nil
}

func newCopyColumnsTestService(repo *copyColumnsMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger, repo: repo}
}

// =============================================================
// Tests
// =============================================================

func TestCopyColumnsFromTable_DifferentWorkbook_Errors(t *testing.T) {
	repo := &copyColumnsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			"target": {ID: "target", WorkspaceID: "ws", WorkbookID: strPtr("wb-1")},
			"source": {ID: "source", WorkspaceID: "ws", WorkbookID: strPtr("wb-2")},
		},
	}
	s := newCopyColumnsTestService(repo)

	_, err := s.CopyColumnsFromTable(context.Background(), "target", &requests.CopyColumnsFromTableRequest{
		WorkspaceID:   "ws",
		SourceTableID: "source",
		ColumnIDs:     []string{"col-1"},
	}, "user-1")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "same workbook")
	assert.Empty(t, repo.createdCols, "no columns should be cloned when workbooks differ")
}

func TestCopyColumnsFromTable_NewTargetMissingName_Errors(t *testing.T) {
	repo := &copyColumnsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			"source": {ID: "source", WorkspaceID: "ws", WorkbookID: strPtr("wb-1")},
		},
	}
	s := newCopyColumnsTestService(repo)

	// Empty targetTableID = create-new mode; newTableName is required.
	_, err := s.CopyColumnsFromTable(context.Background(), "", &requests.CopyColumnsFromTableRequest{
		WorkspaceID:   "ws",
		SourceTableID: "source",
		ColumnIDs:     []string{"col-1"},
	}, "user-1")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "newTableName is required")
	assert.Empty(t, repo.createdCols)
}

func TestCopyColumnsFromTable_NewTargetWorkbookMismatch_Errors(t *testing.T) {
	repo := &copyColumnsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			"source": {ID: "source", WorkspaceID: "ws", WorkbookID: strPtr("wb-1")},
		},
	}
	s := newCopyColumnsTestService(repo)

	// Explicit workbookId that does not match the source table's workbook.
	_, err := s.CopyColumnsFromTable(context.Background(), "", &requests.CopyColumnsFromTableRequest{
		WorkspaceID:   "ws",
		SourceTableID: "source",
		ColumnIDs:     []string{"col-1"},
		NewTableName:  strPtr("Table 2"),
		WorkbookID:    strPtr("wb-2"),
	}, "user-1")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "same workbook")
	assert.Empty(t, repo.createdCols)
}

func TestCopyColumnsFromTable_UnknownColumn_Errors(t *testing.T) {
	repo := &copyColumnsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			"target": {ID: "target", WorkspaceID: "ws", WorkbookID: strPtr("wb-1")},
			"source": {
				ID: "source", WorkspaceID: "ws", WorkbookID: strPtr("wb-1"),
				Columns: []models.TableColumn{{ID: "col-1", DisplayName: "Company"}},
			},
		},
	}
	s := newCopyColumnsTestService(repo)

	_, err := s.CopyColumnsFromTable(context.Background(), "target", &requests.CopyColumnsFromTableRequest{
		WorkspaceID:   "ws",
		SourceTableID: "source",
		ColumnIDs:     []string{"col-1", "col-missing"},
	}, "user-1")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "do not exist")
}

func TestCopyColumnsFromTable_CopiesSelectedColumnsAndData(t *testing.T) {
	repo := &copyColumnsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			"target": {ID: "target", WorkspaceID: "ws", WorkbookID: strPtr("wb-1")},
			"source": {
				ID: "source", WorkspaceID: "ws", WorkbookID: strPtr("wb-1"),
				Columns: []models.TableColumn{
					{ID: "col-1", DisplayName: "Full Name"},
					{ID: "col-2", DisplayName: "Company"},
					{ID: "col-3", DisplayName: "LinkedIn URL"},
				},
			},
		},
		rowIDs: []string{"row-1", "row-2"},
	}
	s := newCopyColumnsTestService(repo)

	_, err := s.CopyColumnsFromTable(context.Background(), "target", &requests.CopyColumnsFromTableRequest{
		WorkspaceID:   "ws",
		SourceTableID: "source",
		ColumnIDs:     []string{"col-2", "col-3"},
	}, "user-1")

	require.NoError(t, err)
	// Only the two selected columns are cloned, into the target table.
	require.Len(t, repo.createdCols, 2)
	for _, c := range repo.createdCols {
		assert.Equal(t, "target", c.TableInstanceID)
		assert.Nil(t, c.ParentColumnID)
		assert.Nil(t, c.WaterfallGroupID)
	}
	// Row data copied by default, with a 2-entry old→new column map.
	assert.Equal(t, 1, repo.copyRowsCalls)
	require.Len(t, repo.copiedColMaps, 1)
	assert.Len(t, repo.copiedColMaps[0], 2)
}

func TestCopyColumnsFromTable_CopyDataFalse_SkipsRows(t *testing.T) {
	repo := &copyColumnsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			"target": {ID: "target", WorkspaceID: "ws", WorkbookID: strPtr("wb-1")},
			"source": {
				ID: "source", WorkspaceID: "ws", WorkbookID: strPtr("wb-1"),
				Columns: []models.TableColumn{{ID: "col-1", DisplayName: "Company"}},
			},
		},
		rowIDs: []string{"row-1"},
	}
	s := newCopyColumnsTestService(repo)

	_, err := s.CopyColumnsFromTable(context.Background(), "target", &requests.CopyColumnsFromTableRequest{
		WorkspaceID:   "ws",
		SourceTableID: "source",
		ColumnIDs:     []string{"col-1"},
		CopyData:      boolPtr(false),
	}, "user-1")

	require.NoError(t, err)
	require.Len(t, repo.createdCols, 1)
	assert.Equal(t, 0, repo.copyRowsCalls, "rows must not be copied when CopyData is false")
}
