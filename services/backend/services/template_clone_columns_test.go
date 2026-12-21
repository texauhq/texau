package services

import (
	"context"
	"errors"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestClonedColumnNames(t *testing.T) {
	parent := "c1"
	var gotWS string
	repo := &nopRepo{getAllTableColumnsFn: func(ctx context.Context, tableID, workspaceID string, f *data.ColumnFilters) ([]models.TableColumn, error) {
		gotWS = workspaceID
		return []models.TableColumn{
			{ID: "c1", DisplayName: "Name", IsVisible: true},
			{ID: "c2", DisplayName: "Email", IsVisible: true, ParentColumnID: &parent},
			{ID: "c3", DisplayName: "Hidden", IsVisible: false},
			{ID: "c4", DisplayName: "Company", IsVisible: true},
		}, nil
	}}
	s := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	got := s.clonedColumnNames(context.Background(), "t1", "ws-1")
	if gotWS != "ws-1" || len(got) != 2 || got[0] != "Name" || got[1] != "Company" {
		t.Fatalf("got %v (ws %s)", got, gotWS)
	}

	repo.getAllTableColumnsFn = func(ctx context.Context, tableID, workspaceID string, f *data.ColumnFilters) ([]models.TableColumn, error) {
		return nil, errors.New("db down")
	}
	if got := s.clonedColumnNames(context.Background(), "t1", "ws-1"); got == nil || len(got) != 0 {
		t.Fatalf("failure must give an empty list, got %v", got)
	}
}
