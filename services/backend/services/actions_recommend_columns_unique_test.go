package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type recommendColumnsRepo struct {
	nopRepo
	action *models.ActionRegistry
	table  *models.TableInstance
}

func (r *recommendColumnsRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	return r.action, nil
}

func (r *recommendColumnsRepo) GetTableByIDWithColumns(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return r.table, nil
}

func mustInputSchema(t *testing.T, params []map[string]interface{}) models.JSONBRaw {
	t.Helper()
	b, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("failed to marshal schema: %v", err)
	}
	return models.JSONBRaw(b)
}

func TestRecommendColumns_AssignsColumnsUniquelyAcrossParameters(t *testing.T) {
	repo := &recommendColumnsRepo{
		action: &models.ActionRegistry{
			ID:          "action-1",
			DisplayName: "Test Action",
			InputParameterSchema: mustInputSchema(t, []map[string]interface{}{
				{"name": "p1", "displayName": "Email", "dataSemanticType": "email"},
				{"name": "p2", "displayName": "Email", "dataSemanticType": "email"},
			}),
		},
		table: &models.TableInstance{
			ID: "table-1",
			Columns: []models.TableColumn{
				{ID: "col-1", ColumnName: "email", DisplayName: "Email"},
				{ID: "col-2", ColumnName: "email_alt", DisplayName: "Email Alternate"},
			},
		},
	}

	svc := &service{repo: repo}
	resp, err := svc.RecommendColumns(context.Background(), "action-1", &requests.RecommendColumnsRequest{TableID: "table-1", WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("RecommendColumns returned error: %v", err)
	}

	if len(resp.Mappings) != 2 {
		t.Fatalf("expected 2 mappings, got %d", len(resp.Mappings))
	}

	if len(resp.Mappings[0].RecommendedColumns) == 0 {
		t.Fatalf("expected first mapping to have recommendations")
	}
	if len(resp.Mappings[1].RecommendedColumns) == 0 {
		t.Fatalf("expected second mapping to have recommendations")
	}

	firstCol := resp.Mappings[0].RecommendedColumns[0].ColumnID
	secondCol := resp.Mappings[1].RecommendedColumns[0].ColumnID
	if firstCol == secondCol {
		t.Fatalf("expected unique top recommendations, got duplicate column %s", firstCol)
	}
}

func TestRecommendColumns_DoesNotSuggestCreateColumnWhenNoUniqueColumnLeft(t *testing.T) {
	repo := &recommendColumnsRepo{
		action: &models.ActionRegistry{
			ID:          "action-1",
			DisplayName: "Test Action",
			InputParameterSchema: mustInputSchema(t, []map[string]interface{}{
				{"name": "p1", "displayName": "Email", "dataSemanticType": "email"},
				{"name": "p2", "displayName": "Email", "dataSemanticType": "email"},
			}),
		},
		table: &models.TableInstance{
			ID: "table-1",
			Columns: []models.TableColumn{
				{ID: "col-1", ColumnName: "email", DisplayName: "Email"},
			},
		},
	}

	svc := &service{repo: repo}
	resp, err := svc.RecommendColumns(context.Background(), "action-1", &requests.RecommendColumnsRequest{TableID: "table-1", WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("RecommendColumns returned error: %v", err)
	}

	if len(resp.Mappings) != 2 {
		t.Fatalf("expected 2 mappings, got %d", len(resp.Mappings))
	}

	if len(resp.Mappings[0].RecommendedColumns) == 0 {
		t.Fatalf("expected first mapping to get the shared matching column")
	}
	if len(resp.Mappings[1].RecommendedColumns) != 0 {
		t.Fatalf("expected second mapping to have no unique columns left")
	}
	if resp.Mappings[1].CreateColumn != nil {
		t.Fatalf("expected second mapping to not receive createColumn suggestion")
	}
}
