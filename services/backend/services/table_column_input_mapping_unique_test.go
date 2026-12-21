package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type inputMappingValidationRepo struct {
	nopRepo
	action            *models.ActionRegistry
	columnsByID       map[string]*models.TableColumn
	waterfallTemplate *data.WaterfallTemplate
}

func (r *inputMappingValidationRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	return r.action, nil
}

func (r *inputMappingValidationRepo) GetColumnByTableIDAndColumnID(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	col, ok := r.columnsByID[columnID]
	if !ok || col.TableInstanceID != tableID {
		return nil, nil
	}
	return col, nil
}

func (r *inputMappingValidationRepo) GetColumnsByIDs(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error) {
	cols := make([]models.TableColumn, 0, len(columnIDs))
	for _, id := range columnIDs {
		col, ok := r.columnsByID[id]
		if !ok || col.TableInstanceID != tableInstanceID {
			continue
		}
		cols = append(cols, *col)
	}
	return cols, nil
}

func (r *inputMappingValidationRepo) GetWaterfallTemplate(ctx context.Context, templateID string) (*data.WaterfallTemplate, error) {
	return r.waterfallTemplate, nil
}

func strPtrForUniqueTests(v string) *string {
	return &v
}

func mustJSONRaw(t *testing.T, v interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("failed to marshal json: %v", err)
	}
	return b
}

func TestInputMappingUnique_ActionCreateRejectsDuplicateColumnReference(t *testing.T) {
	colID := "11111111-1111-1111-1111-111111111111"

	repo := &inputMappingValidationRepo{
		action: &models.ActionRegistry{
			InputParameterSchema: mustJSONRaw(t, []map[string]interface{}{
				{"name": "first_name", "type": "text", "optional": false},
				{"name": "last_name", "type": "text", "optional": false},
			}),
		},
		columnsByID: map[string]*models.TableColumn{
			colID: {ID: colID, TableInstanceID: "table-1", DisplayName: "LinkedIn URL"},
		},
	}

	s := newTestService()
	s.repo = repo

	processorConfig := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"first_name": colID,
			"last_name":  colID,
		},
	}

	err := s.validateProcessorActionSchema(context.Background(), "table-1", "action-1", processorConfig)
	if err == nil {
		t.Fatal("expected duplicate input_mapping error for action create, got nil")
	}
	if !strings.Contains(err.Error(), "reference the same column") {
		t.Fatalf("expected duplicate mapping error, got: %v", err)
	}
	if !strings.Contains(err.Error(), "LinkedIn URL") {
		t.Fatalf("expected duplicate mapping error to include column name, got: %v", err)
	}
}

func TestInputMappingUnique_ActionUpdateRejectsDuplicateColumnReference(t *testing.T) {
	colID := "11111111-1111-1111-1111-111111111111"
	column := &models.TableColumn{
		ID:          "parent-col",
		ColumnType:  "processor",
		ActionID:    strPtrForUniqueTests("action-1"),
		ColumnOrder: 1,
	}

	req := &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"email":    colID,
				"username": colID,
			},
		},
	}

	s := newTestService()
	s.repo = &nopRepo{}

	err := s.validateColumnUpdate(context.Background(), "table-1", column.ID, column, req)
	if err == nil {
		t.Fatal("expected duplicate input_mapping error for action update, got nil")
	}
	if !strings.Contains(err.Error(), "reference the same column") {
		t.Fatalf("expected duplicate mapping error, got: %v", err)
	}
}

func TestInputMappingUnique_WaterfallCreateRejectsDuplicateColumnReference(t *testing.T) {
	colID := "11111111-1111-1111-1111-111111111111"
	templateID := "wf-template-1"

	repo := &inputMappingValidationRepo{
		waterfallTemplate: &data.WaterfallTemplate{
			ID: templateID,
			AggregatedInputMapping: mustJSONRaw(t, []map[string]interface{}{
				{"name": "domain", "type": "text", "optional": false, "displayName": "Domain"},
				{"name": "company", "type": "text", "optional": false, "displayName": "Company"},
			}),
		},
	}

	s := newTestService()
	s.repo = repo

	req := &requests.CreateColumnRequest{
		ColumnType:          "processor",
		WaterfallTemplateID: &templateID,
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"domain":  colID,
				"company": colID,
			},
		},
	}

	err := s.validateWaterfallInputMapping(context.Background(), "table-1", req)
	if err == nil {
		t.Fatal("expected duplicate input_mapping error for waterfall create, got nil")
	}
	if !strings.Contains(err.Error(), "reference the same column") {
		t.Fatalf("expected duplicate mapping error, got: %v", err)
	}
}

func TestInputMappingUnique_WaterfallUpdateRejectsDuplicateColumnReference(t *testing.T) {
	colID := "11111111-1111-1111-1111-111111111111"
	waterfallGroupID := "wf-group-1"

	column := &models.TableColumn{
		ID:               "wf-parent",
		ColumnType:       "derived",
		WaterfallGroupID: &waterfallGroupID,
		ColumnOrder:      1,
	}

	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"domain":  colID,
				"company": colID,
			},
		},
	}

	s := newTestService()
	s.repo = &nopRepo{}

	err := s.validateColumnUpdate(context.Background(), "table-1", column.ID, column, req)
	if err == nil {
		t.Fatal("expected duplicate input_mapping error for waterfall update, got nil")
	}
	if !strings.Contains(err.Error(), "reference the same column") {
		t.Fatalf("expected duplicate mapping error, got: %v", err)
	}
}

func TestInputMappingUnique_ValidUniqueMappingsPass(t *testing.T) {
	colID1 := "11111111-1111-1111-1111-111111111111"
	colID2 := "22222222-2222-2222-2222-222222222222"
	templateID := "wf-template-2"

	repo := &inputMappingValidationRepo{
		action: &models.ActionRegistry{
			InputParameterSchema: mustJSONRaw(t, []map[string]interface{}{
				{"name": "first_name", "type": "text", "optional": false},
				{"name": "last_name", "type": "text", "optional": false},
			}),
		},
		columnsByID: map[string]*models.TableColumn{
			colID1: {ID: colID1, TableInstanceID: "table-1"},
			colID2: {ID: colID2, TableInstanceID: "table-1"},
		},
		waterfallTemplate: &data.WaterfallTemplate{
			ID: templateID,
			AggregatedInputMapping: mustJSONRaw(t, []map[string]interface{}{
				{"name": "domain", "type": "text", "optional": false, "displayName": "Domain"},
				{"name": "company", "type": "text", "optional": false, "displayName": "Company"},
			}),
		},
	}

	s := newTestService()
	s.repo = repo

	actionProcessorConfig := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"first_name": colID1,
			"last_name":  colID2,
		},
	}
	if err := s.validateProcessorActionSchema(context.Background(), "table-1", "action-1", actionProcessorConfig); err != nil {
		t.Fatalf("expected unique action input_mapping to pass, got: %v", err)
	}

	waterfallReq := &requests.CreateColumnRequest{
		ColumnType:          "processor",
		WaterfallTemplateID: &templateID,
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"domain":  colID1,
				"company": colID2,
			},
		},
	}
	if err := s.validateWaterfallInputMapping(context.Background(), "table-1", waterfallReq); err != nil {
		t.Fatalf("expected unique waterfall input_mapping to pass, got: %v", err)
	}
}

func TestInputMappingUnique_StaticLiteralValuesCanRepeat(t *testing.T) {
	s := newTestService()

	inputMapping := map[string]interface{}{
		"country": "India",
		"region":  "India",
	}

	if err := s.validateUniqueInputMappingColumnReferences(context.Background(), "table-1", inputMapping, nil); err != nil {
		t.Fatalf("expected repeated static literal values to pass, got: %v", err)
	}
}

func TestInputMappingUnique_CrossTableDuplicateReferenceRejected(t *testing.T) {
	colID := "11111111-1111-1111-1111-111111111111"
	s := newTestService()

	inputMapping := map[string]interface{}{
		"domain": map[string]interface{}{
			"tableInstanceId": "table-2",
			"columnId":        colID,
		},
		"company": map[string]interface{}{
			"tableInstanceId": "table-2",
			"columnId":        colID,
		},
	}

	err := s.validateUniqueInputMappingColumnReferences(context.Background(), "table-1", inputMapping, nil)
	if err == nil {
		t.Fatal("expected duplicate cross-table mapping error, got nil")
	}
	if !strings.Contains(err.Error(), "reference the same column") {
		t.Fatalf("expected duplicate mapping error, got: %v", err)
	}
}

func TestInputMappingUnique_MixedSameAndCrossEncodingSameTableRejected(t *testing.T) {
	colID := "11111111-1111-1111-1111-111111111111"
	s := newTestService()

	inputMapping := map[string]interface{}{
		"linkedin_url": colID,
		"domain": map[string]interface{}{
			"tableInstanceId": "table-1",
			"columnId":        colID,
		},
	}

	err := s.validateUniqueInputMappingColumnReferences(context.Background(), "table-1", inputMapping, nil)
	if err == nil {
		t.Fatal("expected duplicate mixed-encoding mapping error, got nil")
	}
	if !strings.Contains(err.Error(), "reference the same column") {
		t.Fatalf("expected duplicate mapping error, got: %v", err)
	}
}
