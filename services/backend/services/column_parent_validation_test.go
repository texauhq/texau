package services

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type columnHierarchyRepo struct {
	nopRepo
	columns      []models.TableColumn
	seenChildren map[string]bool
}

func (r *columnHierarchyRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, id string) (*models.TableColumn, error) {
	for _, column := range r.columns {
		if strings.EqualFold(column.ID, id) && column.TableInstanceID == tableID {
			return &column, nil
		}
	}
	return nil, fmt.Errorf("column not found")
}

func (r *columnHierarchyRepo) GetColumnsByParentColumnID(_ context.Context, tableID, id string) ([]models.TableColumn, error) {
	if r.seenChildren[id] {
		return nil, fmt.Errorf("children for %s were already fetched", id)
	}
	r.seenChildren[id] = true
	var children []models.TableColumn
	for _, column := range r.columns {
		if column.TableInstanceID == tableID && column.ParentColumnID != nil && *column.ParentColumnID == id {
			children = append(children, column)
		}
	}
	return children, nil
}

func TestValidateColumnUpdate_ParentCycleReturnsValidationError(t *testing.T) {
	rootID, childID := "root", "child"
	root := models.TableColumn{ID: rootID, TableInstanceID: "table", ColumnType: "derived"}
	child := models.TableColumn{ID: childID, TableInstanceID: "table", ColumnType: "derived", ParentColumnID: &rootID}
	s := &service{repo: &columnHierarchyRepo{columns: []models.TableColumn{root, child}}}
	for _, parentID := range []string{rootID, childID} {
		t.Run(parentID, func(t *testing.T) {
			err := s.validateColumnUpdate(context.Background(), "table", root.ID, &root, &requests.UpdateColumnRequest{ParentColumnID: &parentID})
			var validation *backenderr.DomainError
			require.ErrorAs(t, err, &validation)
			require.ErrorContains(t, err, "cycle")
			require.Equal(t, http.StatusBadRequest, validation.StatusCode)
		})
	}
}

func TestCollectAllChildColumnIDs_VisitsStoredColumnsOnce(t *testing.T) {
	rootID, childID := "root", "child"
	repo := &columnHierarchyRepo{
		columns: []models.TableColumn{
			{ID: rootID, TableInstanceID: "table", ParentColumnID: &childID},
			{ID: childID, TableInstanceID: "table", ParentColumnID: &rootID},
			{ID: "leaf", TableInstanceID: "table", ParentColumnID: &childID},
		},
		seenChildren: make(map[string]bool),
	}
	ids, err := (&service{repo: repo}).collectAllChildColumnIDs(context.Background(), "table", rootID)
	require.NoError(t, err)
	require.Equal(t, []string{childID, "leaf"}, ids)
}

func TestValidateColumnCreate_RejectsCyclicAncestors(t *testing.T) {
	rootID, childID := "root", "child"
	repo := &columnHierarchyRepo{columns: []models.TableColumn{
		{ID: rootID, TableInstanceID: "table", ParentColumnID: &childID},
		{ID: childID, TableInstanceID: "table", ParentColumnID: &rootID},
	}}
	s := &service{repo: repo}
	name := "new_column"
	err := s.validateColumnCreate(context.Background(), "table", "workspace", &name, &requests.CreateColumnRequest{
		ColumnType: "static", ParentColumnID: &rootID,
	}, nil)
	var validation *backenderr.DomainError
	require.ErrorAs(t, err, &validation)
	require.Equal(t, http.StatusBadRequest, validation.StatusCode)
}

func TestValidateColumnUpdate_CanonicalParentIdentity(t *testing.T) {
	column := models.TableColumn{ID: "019636fa-20b9-7feb-a525-f5ef488f98bd", TableInstanceID: "table", ColumnType: "derived"}
	parent := strings.ToUpper(column.ID)
	s := &service{repo: &columnHierarchyRepo{columns: []models.TableColumn{column}}}
	err := s.validateColumnUpdate(context.Background(), "table", column.ID, &column, &requests.UpdateColumnRequest{ParentColumnID: &parent})
	var validation *backenderr.DomainError
	require.ErrorAs(t, err, &validation)
	require.Equal(t, http.StatusBadRequest, validation.StatusCode)
}

func TestValidateColumnUpdate_CanonicalAncestorCycle(t *testing.T) {
	rootID := "019636fa-20b9-7feb-a525-f5ef488f98bd"
	childID := "019636fa-20b9-7feb-a525-f5ef488f98be"
	upperRoot := "  " + strings.ToUpper(rootID) + "  "
	upperChild := strings.ToUpper(childID)
	root := models.TableColumn{ID: rootID, TableInstanceID: "table", ColumnType: "derived"}
	child := models.TableColumn{ID: childID, TableInstanceID: "table", ColumnType: "derived", ParentColumnID: &upperRoot}
	s := &service{repo: &columnHierarchyRepo{columns: []models.TableColumn{root, child}}}
	err := s.validateColumnUpdate(context.Background(), "table", rootID, &root, &requests.UpdateColumnRequest{ParentColumnID: &upperChild})
	var validation *backenderr.DomainError
	require.ErrorAs(t, err, &validation)
	require.ErrorContains(t, err, "cycle")
	require.Equal(t, http.StatusBadRequest, validation.StatusCode)
}

func TestCollectAllChildColumnIDs_CanonicalUUIDVariants(t *testing.T) {
	rootID := "019636fa-20b9-7feb-a525-f5ef488f98bd"
	childID := "019636fa-20b9-7feb-a525-f5ef488f98be"
	leafID := "019636fa-20b9-7feb-a525-f5ef488f98bf"
	repo := &columnHierarchyRepo{
		columns: []models.TableColumn{
			{ID: strings.ToUpper(rootID), TableInstanceID: "table", ParentColumnID: &childID},
			{ID: childID, TableInstanceID: "table", ParentColumnID: &rootID},
			{ID: leafID, TableInstanceID: "table", ParentColumnID: &childID},
		},
		seenChildren: make(map[string]bool),
	}
	ids, err := (&service{repo: repo}).collectAllChildColumnIDs(context.Background(), "table", strings.ToUpper(rootID))
	require.NoError(t, err)
	require.Equal(t, []string{childID, leafID}, ids)
}
