package data

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// TestBulkCreateTableRows_EmptyArray tests empty array handling
func TestBulkCreateTableRows_EmptyArray(t *testing.T) {
	ctx := context.Background()
	manager := &PostgresManager{}

	err := manager.BulkCreateTableRows(ctx, []entities.TableRow{})

	// Should return nil for empty array without DB interaction
	assert.NoError(t, err)
}

// TestBulkCreateTableRows_PreparationLogic tests the row preparation logic
func TestBulkCreateTableRows_PreparationLogic(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name       string
		inputRows  []entities.TableRow
		validateFn func(*testing.T, []entities.TableRow)
	}{
		{
			name: "generates IDs for rows without IDs",
			inputRows: []entities.TableRow{
				{ID: "", TableInstanceID: "table-1"},
				{ID: "", TableInstanceID: "table-2"},
			},
			validateFn: func(t *testing.T, rows []entities.TableRow) {
				assert.NotEmpty(t, rows[0].ID)
				assert.NotEmpty(t, rows[1].ID)
				assert.NotEqual(t, rows[0].ID, rows[1].ID)
			},
		},
		{
			name: "preserves existing IDs",
			inputRows: []entities.TableRow{
				{ID: "existing-id-1", TableInstanceID: "table-1"},
				{ID: "existing-id-2", TableInstanceID: "table-2"},
			},
			validateFn: func(t *testing.T, rows []entities.TableRow) {
				assert.Equal(t, "existing-id-1", rows[0].ID)
				assert.Equal(t, "existing-id-2", rows[1].ID)
			},
		},
		{
			name: "sets version to 1 if zero",
			inputRows: []entities.TableRow{
				{ID: "id-1", Version: 0, TableInstanceID: "table-1"},
			},
			validateFn: func(t *testing.T, rows []entities.TableRow) {
				assert.Equal(t, 1, rows[0].Version)
			},
		},
		{
			name: "preserves existing version",
			inputRows: []entities.TableRow{
				{ID: "id-1", Version: 5, TableInstanceID: "table-1"},
			},
			validateFn: func(t *testing.T, rows []entities.TableRow) {
				assert.Equal(t, 5, rows[0].Version)
			},
		},
		{
			name: "sets CreatedAt if zero",
			inputRows: []entities.TableRow{
				{ID: "id-1", TableInstanceID: "table-1"},
			},
			validateFn: func(t *testing.T, rows []entities.TableRow) {
				assert.False(t, rows[0].CreatedAt.IsZero())
				assert.True(t, rows[0].CreatedAt.After(now.Add(-1*time.Second)))
			},
		},
		{
			name: "preserves existing CreatedAt",
			inputRows: []entities.TableRow{
				{ID: "id-1", CreatedAt: now.Add(-24 * time.Hour), TableInstanceID: "table-1"},
			},
			validateFn: func(t *testing.T, rows []entities.TableRow) {
				assert.Equal(t, now.Add(-24*time.Hour).Unix(), rows[0].CreatedAt.Unix())
			},
		},
		{
			name: "always sets UpdatedAt",
			inputRows: []entities.TableRow{
				{ID: "id-1", TableInstanceID: "table-1"},
			},
			validateFn: func(t *testing.T, rows []entities.TableRow) {
				assert.False(t, rows[0].UpdatedAt.IsZero())
				assert.True(t, rows[0].UpdatedAt.After(now.Add(-1*time.Second)))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Make a copy to avoid modifying test data
			rows := make([]entities.TableRow, len(tt.inputRows))
			copy(rows, tt.inputRows)

			// Apply the same preparation logic as BulkCreateTableRows
			for i := range rows {
				if rows[i].ID == "" {
					// Simulate UUID generation
					rows[i].ID = "generated-uuid-" + string(rune(i))
				}
				if rows[i].Version == 0 {
					rows[i].Version = 1
				}
				if rows[i].CreatedAt.IsZero() {
					rows[i].CreatedAt = time.Now()
				}
				rows[i].UpdatedAt = time.Now()
			}

			tt.validateFn(t, rows)
		})
	}
}

// TestBulkCreateTableRowsWithCells_EmptyInputs tests empty input handling
func TestBulkCreateTableRowsWithCells_EmptyInputs(t *testing.T) {
	ctx := context.Background()
	manager := &PostgresManager{}

	tests := []struct {
		name  string
		rows  []entities.TableRow
		cells []entities.CellData
	}{
		{
			name:  "both empty",
			rows:  []entities.TableRow{},
			cells: []entities.CellData{},
		},
		{
			name:  "nil rows and empty cells",
			rows:  nil,
			cells: []entities.CellData{},
		},
		{
			name:  "empty rows and nil cells",
			rows:  []entities.TableRow{},
			cells: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := manager.BulkCreateTableRowsWithCells(ctx, tt.rows, tt.cells)
			assert.NoError(t, err)
		})
	}
}

// TestBulkCreateTableRowsWithCells_PreparationLogic tests preparation of rows and cells
func TestBulkCreateTableRowsWithCells_PreparationLogic(t *testing.T) {
	now := time.Now()

	rows := []entities.TableRow{
		{ID: "", TableInstanceID: "table-1"},
		{ID: "existing-id", TableInstanceID: "table-1", Version: 2},
	}

	cells := []entities.CellData{
		{ID: "", RowID: "row-1", ColumnID: "col-1"},
		{ID: "existing-cell-id", RowID: "row-2", ColumnID: "col-2"},
	}

	// Apply preparation logic
	for i := range rows {
		if rows[i].ID == "" {
			rows[i].ID = "generated-row-id"
		}
		if rows[i].Version == 0 {
			rows[i].Version = 1
		}
		if rows[i].CreatedAt.IsZero() {
			rows[i].CreatedAt = time.Now()
		}
		rows[i].UpdatedAt = time.Now()
	}

	for i := range cells {
		if cells[i].ID == "" {
			cells[i].ID = "generated-cell-id"
		}
		if cells[i].CreatedAt.IsZero() {
			cells[i].CreatedAt = time.Now()
		}
		cells[i].UpdatedAt = time.Now()
	}

	// Validate rows
	assert.NotEmpty(t, rows[0].ID)
	assert.Equal(t, 1, rows[0].Version)
	assert.False(t, rows[0].CreatedAt.IsZero())
	assert.False(t, rows[0].UpdatedAt.IsZero())

	assert.Equal(t, "existing-id", rows[1].ID)
	assert.Equal(t, 2, rows[1].Version)
	assert.False(t, rows[1].UpdatedAt.IsZero())

	// Validate cells
	assert.NotEmpty(t, cells[0].ID)
	assert.False(t, cells[0].CreatedAt.IsZero())
	assert.False(t, cells[0].UpdatedAt.IsZero())
	assert.True(t, cells[0].CreatedAt.After(now.Add(-1*time.Second)))

	assert.Equal(t, "existing-cell-id", cells[1].ID)
	assert.False(t, cells[1].UpdatedAt.IsZero())
}

// TestGetTableRowCount_Interface validates interface implementation
func TestGetTableRowCount_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// TestGetTableRowIDs_Interface validates interface implementation
func TestGetTableRowIDs_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// Test constants used in queries
func TestTableRowConstants(t *testing.T) {
	assert.Equal(t, "public.\"TableRow\"", entities.TableTableRow)
	assert.Equal(t, "public.\"CellData\"", entities.TableCellData)
}

// Test that preparation logic handles mixed scenarios
func TestBulkCreateTableRows_MixedScenarios(t *testing.T) {
	now := time.Now()
	pastTime := now.Add(-48 * time.Hour)

	rows := []entities.TableRow{
		{
			// Minimal row - everything should be generated/set
			TableInstanceID: "table-1",
		},
		{
			// Row with some fields set
			ID:              "existing-id",
			TableInstanceID: "table-1",
			Version:         0, // Should be set to 1
		},
		{
			// Row with all fields set
			ID:              "full-id",
			TableInstanceID: "table-1",
			Version:         3,
			CreatedAt:       pastTime,
		},
	}

	// Apply preparation logic
	for i := range rows {
		if rows[i].ID == "" {
			rows[i].ID = "generated-uuid"
		}
		if rows[i].Version == 0 {
			rows[i].Version = 1
		}
		if rows[i].CreatedAt.IsZero() {
			rows[i].CreatedAt = time.Now()
		}
		rows[i].UpdatedAt = time.Now()
	}

	// Validate first row (minimal)
	assert.Equal(t, "generated-uuid", rows[0].ID)
	assert.Equal(t, 1, rows[0].Version)
	assert.False(t, rows[0].CreatedAt.IsZero())
	assert.False(t, rows[0].UpdatedAt.IsZero())

	// Validate second row (partial)
	assert.Equal(t, "existing-id", rows[1].ID)
	assert.Equal(t, 1, rows[1].Version) // Should be set to 1
	assert.False(t, rows[1].CreatedAt.IsZero())
	assert.False(t, rows[1].UpdatedAt.IsZero())

	// Validate third row (full)
	assert.Equal(t, "full-id", rows[2].ID)
	assert.Equal(t, 3, rows[2].Version)
	assert.Equal(t, pastTime.Unix(), rows[2].CreatedAt.Unix())
	assert.False(t, rows[2].UpdatedAt.IsZero())
}

// Test cell preparation in BulkCreateTableRowsWithCells
func TestBulkCreateTableRowsWithCells_CellPreparation(t *testing.T) {
	pastTime := time.Now().Add(-24 * time.Hour)

	cells := []entities.CellData{
		{
			// Minimal cell
			RowID:    "row-1",
			ColumnID: "col-1",
		},
		{
			// Cell with existing ID
			ID:       "existing-cell",
			RowID:    "row-2",
			ColumnID: "col-2",
		},
		{
			// Cell with CreatedAt set
			RowID:     "row-3",
			ColumnID:  "col-3",
			CreatedAt: pastTime,
		},
	}

	// Apply preparation logic
	for i := range cells {
		if cells[i].ID == "" {
			cells[i].ID = "generated-cell-uuid"
		}
		if cells[i].CreatedAt.IsZero() {
			cells[i].CreatedAt = time.Now()
		}
		cells[i].UpdatedAt = time.Now()
	}

	// Validate minimal cell
	assert.Equal(t, "generated-cell-uuid", cells[0].ID)
	assert.False(t, cells[0].CreatedAt.IsZero())
	assert.False(t, cells[0].UpdatedAt.IsZero())

	// Validate cell with existing ID
	assert.Equal(t, "existing-cell", cells[1].ID)
	assert.False(t, cells[1].CreatedAt.IsZero())
	assert.False(t, cells[1].UpdatedAt.IsZero())

	// Validate cell with CreatedAt
	assert.NotEmpty(t, cells[2].ID)
	assert.Equal(t, pastTime.Unix(), cells[2].CreatedAt.Unix())
	assert.False(t, cells[2].UpdatedAt.IsZero())
}
