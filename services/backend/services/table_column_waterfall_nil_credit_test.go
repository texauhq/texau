package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type waterfallCreateNilCreditRepo struct {
	nopRepo
	template *data.WaterfallTemplate
	actions  map[string]*models.ActionRegistry
	pkg      *models.ActionPackage
}

func (r *waterfallCreateNilCreditRepo) GetWaterfallTemplate(_ context.Context, _ string) (*data.WaterfallTemplate, error) {
	return r.template, nil
}

func (r *waterfallCreateNilCreditRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	return r.actions[id], nil
}

func (r *waterfallCreateNilCreditRepo) GetPackageByID(_ context.Context, _ string) (*models.ActionPackage, error) {
	return r.pkg, nil
}

func (r *waterfallCreateNilCreditRepo) GetTableColumnNameMetadata(_ context.Context, _, _ string) ([]models.TableColumn, error) {
	return nil, nil
}

func TestCreateWaterfallColumnsFromTemplate_NilCreditCostEstimate(t *testing.T) {
	tplID := "wt-nil-credit-1"
	pkgID := "pkg-1"
	actionID := "action-1"
	colID := "11111111-1111-1111-1111-111111111111"

	inputSchema, err := json.Marshal([]map[string]any{
		{"name": "email", "type": "string", "optional": false},
	})
	require.NoError(t, err)

	repo := &waterfallCreateNilCreditRepo{
		template: &data.WaterfallTemplate{
			ID:                 tplID,
			TemplateKey:        "qa-nil-credit",
			TemplateName:       "Nil Credit Waterfall",
			IsPublic:           true,
			StopOnFirstSuccess: true,
			ActionSequence:     models.StringArray{actionID},
			ActionOutputFields: json.RawMessage(`{"action-1":"linkedin_url"}`),
			CreditCostEstimate: nil,
		},
		pkg: &models.ActionPackage{
			ID:          pkgID,
			DisplayName: "Mock Provider",
		},
		actions: map[string]*models.ActionRegistry{
			actionID: {
				ID:                   actionID,
				ActionKey:            "mock-action",
				DisplayName:          "Mock Action",
				PackageID:            &pkgID,
				InputParameterSchema: inputSchema,
			},
		},
	}

	s := newTestService()
	s.repo = repo

	table := &models.TableInstance{
		ID:          "table-1",
		WorkspaceID: "ws-1",
		ColumnMapping: models.JSONB{
			colID: "email",
		},
	}
	req := &requests.CreateColumnRequest{
		DisplayName:         "LinkedIn URL",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: &tplID,
		ProcessorConfig: map[string]any{
			"input_mapping": map[string]any{
				"email": colID,
			},
			"run_settings": map[string]any{
				"auto_trigger": false,
			},
		},
	}

	parentCol, providerCols, _, wfGroup, creditCost, err := s.createWaterfallColumnsFromTemplate(
		context.Background(),
		table.ID,
		table.WorkspaceID,
		"parent-col-1",
		req,
		table,
	)
	require.NoError(t, err)
	require.NotNil(t, parentCol)
	require.NotNil(t, wfGroup)
	require.Len(t, providerCols, 1)
	assert.Equal(t, 0, creditCost)
	assert.Equal(t, 0, wfGroup.CreditCostEstimate)
}
