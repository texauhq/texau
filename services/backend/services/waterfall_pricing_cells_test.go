package services

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// A column downstream of a left-out waterfall stays in the table but never runs, so the job must
// not wait for its cells.
func TestActionCellsPerRow_LeavesOutSkippedColumns(t *testing.T) {
	action := "act"
	wf := "wf"
	table := &models.TableInstance{Columns: []models.TableColumn{
		{ID: "en", ColumnType: "processor", ActionID: &action},
		{ID: "down", ColumnType: "processor", ActionID: &action},
		{ID: "p1", ColumnType: "processor", ActionID: &action, ParentColumnID: &wf},
	}}

	assert.Equal(t, int64(3), actionCellsPerRow(table, nil))
	assert.Equal(t, int64(1), actionCellsPerRow(table, []string{"down", "wf"}))
}
