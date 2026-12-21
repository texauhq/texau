package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

const (
	scopeTableA = "aaaaaaaa-0000-4000-8000-000000000001"
	scopeTableB = "bbbbbbbb-0000-4000-8000-000000000002"
	scopeColX   = "aaaaaaaa-0000-4000-8000-0000000000a1" // in table A, being changed
	scopeColA2  = "aaaaaaaa-0000-4000-8000-0000000000a2" // in table A
	scopeColY   = "bbbbbbbb-0000-4000-8000-0000000000b1" // in table B (another tenant)
)

// sideWriteRepo stores columns of two tables and records every column the service writes.
type sideWriteRepo struct {
	nopRepoBase
	cols    map[string]*models.TableColumn
	written []string
}

func (r *sideWriteRepo) GetColumnByID(_ context.Context, id string) (*models.TableColumn, error) {
	if c, ok := r.cols[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, fmt.Errorf("column not found")
}

func (r *sideWriteRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, id string) (*models.TableColumn, error) {
	if c, ok := r.cols[id]; ok && c.TableInstanceID == tableID {
		cp := *c
		return &cp, nil
	}
	return nil, fmt.Errorf("column not found")
}

func (r *sideWriteRepo) UpdateTableColumn(_ context.Context, id string, _ map[string]interface{}) error {
	r.written = append(r.written, id)
	return nil
}

func newSideWriteService() (*service, *sideWriteRepo) {
	repo := &sideWriteRepo{nopRepoBase: nopRepoBase{&nopRepo{}}, cols: map[string]*models.TableColumn{
		scopeColX:  {ID: scopeColX, TableInstanceID: scopeTableA, ColumnType: "derived", DerivedConfig: map[string]interface{}{"formula": "1"}},
		scopeColA2: {ID: scopeColA2, TableInstanceID: scopeTableA, ColumnType: "static"},
		scopeColY:  {ID: scopeColY, TableInstanceID: scopeTableB, ColumnType: "static", ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{}}},
	}}
	return &service{repo: repo, logger: quietLogger()}, repo
}

// N3 (everyone): the trigger_columns cascade after a column change writes into the columns the
// change references. It must only write into live columns of the table being changed; a
// reference to another table's column id (another tenant's) must not modify that column.
func TestColumnSideWrites_StayInTheTable(t *testing.T) {
	yes := true
	ctx := context.Background()

	t.Run("input mapping change", func(t *testing.T) {
		s, repo := newSideWriteService()
		col := *repo.cols[scopeColX]
		req := &requests.UpdateColumnRequest{AutoUpdate: &yes, DerivedConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{"a": "{{" + scopeColY + "}}", "b": "{{" + scopeColA2 + "}}"},
		}}
		require.NoError(t, s.handleInputMappingChanges(ctx, &col, req))
		assert.NotContains(t, repo.written, scopeColY)
	})

	t.Run("config change", func(t *testing.T) {
		s, repo := newSideWriteService()
		col := *repo.cols[scopeColX]
		req := &requests.UpdateColumnRequest{AutoUpdate: &yes, DerivedConfig: map[string]interface{}{
			"formula":      "1",
			"run_settings": map[string]interface{}{"depends_on": []interface{}{scopeColY, scopeColA2}},
		}}
		require.NoError(t, s.handleConfigChanges(ctx, scopeTableA, scopeColX, &col, req))
		assert.NotContains(t, repo.written, scopeColY)
	})

	t.Run("column create", func(t *testing.T) {
		s, repo := newSideWriteService()
		req := &requests.CreateColumnRequest{ColumnType: "derived", AutoUpdate: &yes, DerivedConfig: map[string]interface{}{
			"formula":      "1",
			"run_settings": map[string]interface{}{"depends_on": []interface{}{scopeColY, scopeColA2}},
		}}
		require.NoError(t, s.handlePostColumnCreate(ctx, scopeTableA, "aaaaaaaa-0000-4000-8000-0000000000a9", req, true))
		assert.NotContains(t, repo.written, scopeColY)
		assert.Contains(t, repo.written, scopeColA2, "a column of the same table is still updated")
	})
}

// R4-m8: each helper that writes into another column is scoped to the table on its own, so
// reverting any one of them to an unscoped lookup fails here.
func TestColumnSideWrites_EachHelperIsScoped(t *testing.T) {
	ctx := context.Background()
	withTrigger := func(repo *sideWriteRepo) {
		repo.cols[scopeColY].ProcessorConfig = map[string]interface{}{
			"run_settings": map[string]interface{}{"trigger_columns": []interface{}{scopeColX}},
		}
	}

	t.Run("removeFromTriggerColumns", func(t *testing.T) {
		s, repo := newSideWriteService()
		withTrigger(repo)
		_ = s.removeFromTriggerColumns(ctx, scopeTableA, scopeColY, scopeColX)
		assert.NotContains(t, repo.written, scopeColY)

		s, repo = newSideWriteService()
		repo.cols[scopeColA2].ProcessorConfig = map[string]interface{}{
			"run_settings": map[string]interface{}{"trigger_columns": []interface{}{scopeColX}},
		}
		require.NoError(t, s.removeFromTriggerColumns(ctx, scopeTableA, scopeColA2, scopeColX))
		assert.Contains(t, repo.written, scopeColA2, "a column of the same table is still updated")
	})

	t.Run("addToTriggerColumns", func(t *testing.T) {
		s, repo := newSideWriteService()
		_ = s.addToTriggerColumns(ctx, scopeTableA, scopeColY, scopeColX)
		assert.NotContains(t, repo.written, scopeColY)
	})

	t.Run("ensureProcessorConfigOnStaticColumn", func(t *testing.T) {
		s, repo := newSideWriteService()
		repo.cols[scopeColY].ProcessorConfig = nil
		_ = s.ensureProcessorConfigOnStaticColumn(ctx, scopeTableA, scopeColY)
		assert.NotContains(t, repo.written, scopeColY)
	})
}
