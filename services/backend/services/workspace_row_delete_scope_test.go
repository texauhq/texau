package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// newRowDeleteService wires a service around the generated repository mock with just the
// collaborators the row delete path touches.
func newRowDeleteService(repo *datamocks.RepositoryManager) *service {
	return &service{
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
}

func TestDeleteTableRowsFromWorkspace_SkipsRowsOutsideTheWorkspace(t *testing.T) {
	repo := &datamocks.RepositoryManager{}

	const inScope = "00000000-0000-4000-8000-000000000001"
	const otherWorkspace = "00000000-0000-4000-8000-000000000002"

	// Only inScope belongs to table "tbl-a" in workspace "ws-a".
	repo.On("GetRowMetadataByIDs", mock.Anything, "tbl-a", "ws-a", mock.Anything).
		Return([]models.TableRow{{ID: inScope}}, nil).Maybe()

	var deletedIDs []string
	repo.On("DeleteTableRows", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			deletedIDs = args.Get(1).([]string)
		}).
		Return(1, nil).Maybe()

	s := newRowDeleteService(repo)

	result, err := s.DeleteTableRowsFromWorkspace(context.Background(), "ws-a", "tbl-a",
		&requests.RowSelection{Mode: "ids", RowIDs: []string{inScope, otherWorkspace}})

	require.NoError(t, err)
	require.NotContains(t, deletedIDs, otherWorkspace,
		"a row that belongs to another workspace must never be handed to the delete query")
	require.Contains(t, deletedIDs, inScope)
	require.Equal(t, 1, result["deletedCount"])
}

func TestDeleteTableRowsFromWorkspace_DeletesNothingWhenNoRowIsInScope(t *testing.T) {
	repo := &datamocks.RepositoryManager{}

	repo.On("GetRowMetadataByIDs", mock.Anything, "tbl-a", "ws-a", mock.Anything).
		Return([]models.TableRow{}, nil).Maybe()
	repo.On("DeleteTableRows", mock.Anything, mock.Anything).Return(2, nil).Maybe()

	s := newRowDeleteService(repo)

	result, err := s.DeleteTableRowsFromWorkspace(context.Background(), "ws-a", "tbl-a",
		&requests.RowSelection{Mode: "ids", RowIDs: []string{
			"00000000-0000-4000-8000-000000000002",
			"00000000-0000-4000-8000-000000000003",
		}})

	require.NoError(t, err)
	repo.AssertNotCalled(t, "DeleteTableRows", mock.Anything, mock.Anything)
	require.Equal(t, 0, result["deletedCount"])
}
