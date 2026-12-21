package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
	"gorm.io/gorm"
)

type byokAIQuotaStub struct {
	interfaces.QuotaService
	remaining int
	remErr    error
}

func (q *byokAIQuotaStub) GetRemainingCredits(context.Context, string, string, string) (int, error) {
	return q.remaining, q.remErr
}

type byokTableRunRepo struct {
	nopRepo
	table        *models.TableInstance
	aiModels     map[string]*models.AIModel
	packages     map[string]*models.ActionPackage
	connections  map[string]*models.WorkspaceApiKey // workspaceID + ":" + packageID
	actions      map[string]*models.ActionRegistry
	richAPIKeyID string
	richAPIErr   error
	jobs         int
}

func (r *byokTableRunRepo) GetTableByIDWithColumns(context.Context, string, string) (*models.TableInstance, error) {
	return r.table, nil
}

func (r *byokTableRunRepo) GetRowsByIDs(context.Context, string, string, []string) ([]models.TableRow, error) {
	return []models.TableRow{{ID: "r1"}}, nil
}

func (r *byokTableRunRepo) GetSubscriptionByWorkspaceID(context.Context, string) (*models.Subscription, error) {
	return nil, errors.New("no subscription")
}

func (r *byokTableRunRepo) CreateJobQueue(context.Context, *models.JobQueue) error {
	r.jobs++
	return nil
}

func (r *byokTableRunRepo) GetAIModelByID(_ context.Context, modelID string) (*models.AIModel, error) {
	if m, ok := r.aiModels[modelID]; ok {
		return m, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *byokTableRunRepo) GetActionPackageByKey(_ context.Context, packageKey string) (*models.ActionPackage, error) {
	if p, ok := r.packages[packageKey]; ok {
		return p, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *byokTableRunRepo) GetWorkspaceIntegrationConnection(_ context.Context, workspaceID, packageID string) (*models.WorkspaceApiKey, error) {
	if c, ok := r.connections[workspaceID+":"+packageID]; ok {
		return c, nil
	}
	return nil, nil
}

func (r *byokTableRunRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	if a, ok := r.actions[id]; ok {
		return a, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *byokTableRunRepo) GetVerifiedRichAPIWorkspaceKeyID(context.Context, string) (string, error) {
	if r.richAPIErr != nil {
		return "", r.richAPIErr
	}
	if r.richAPIKeyID == "" {
		return "", gorm.ErrRecordNotFound
	}
	return r.richAPIKeyID, nil
}

func TestGetAIOrHttpColumnCredits_BYOKReturnsZero(t *testing.T) {
	ctx := context.Background()
	modelID := "model-or-byok"
	col := &models.TableColumn{
		ID:         "col-ai-1",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"prompt_config": map[string]interface{}{
				"model_id":       modelID,
				"use_web_search": true,
			},
		},
	}

	wsByok := "ws-byok"
	repo := &byokTableRunRepo{
		aiModels: map[string]*models.AIModel{
			modelID: {
				ID:                 modelID,
				Provider:           "openrouter",
				CreditCostEstimate: 1000,
			},
		},
		packages: map[string]*models.ActionPackage{
			"openrouter": {ID: "pkg-or", PackageKey: "openrouter"},
		},
		connections: map[string]*models.WorkspaceApiKey{
			"ws-byok:pkg-or": {
				ID:                 "key-1",
				WorkspaceID:        &wsByok,
				PackageID:          "pkg-or",
				IsActive:           true,
				VerificationStatus: models.VerificationStatusVerified,
			},
		},
	}

	s := newTableRunCreditTestService(map[string]string{
		"aimodelid:" + modelID: `{"id":"model-or-byok","provider":"openrouter","creditCostEstimate":1000}`,
	})
	s.repo = repo

	// Verified BYOK workspace: 0 credits (even with use_web_search: true)
	credits, err := s.getAIOrHttpColumnCredits(ctx, "ws-byok", col)
	require.NoError(t, err)
	assert.Equal(t, 0, credits)

	// Non-BYOK workspace: base 1000 + web search 1000 = 2000 credits
	creditsNoBYOK, err := s.getAIOrHttpColumnCredits(ctx, "ws-system", col)
	require.NoError(t, err)
	assert.Equal(t, 2000, creditsNoBYOK)

	s.config = &entities.Config{Features: edition.Defaults(edition.Hosted)}
	for _, cached := range []bool{true, false} {
		if !cached {
			s.redisClient = &memRedisClient{data: map[string]string{}}
		}
		credits, err := s.getAIOrHttpColumnCredits(ctx, wsByok, col)
		require.NoError(t, err)
		assert.Equal(t, 2000, credits, "hosted AI uses platform credits (cached model: %t)", cached)
	}
}

func TestRunTable_BillingEnabledNilQuotaService_Returns503(t *testing.T) {
	repo := &byokTableRunRepo{
		table: &models.TableInstance{
			ID:          "t1",
			WorkspaceID: "ws1",
			Columns: []models.TableColumn{{
				ID:          "col-proc",
				ColumnType:  "processor",
				DisplayName: "Enrich",
			}},
		},
	}

	for _, gw := range []*gateway.Gateway{nil, {QuotaService: nil}} {
		svc := &service{
			config: &entities.Config{
				Features: edition.Features{
					BillingEnabled:           true,
					PlatformProvidersEnabled: true,
				},
			},
			repo:          repo,
			logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
			eventProducer: &stubEventProducer{},
			gateway:       gw,
		}

		batches, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", &requests.RunTableRequest{
			OrganizationID: "org-1",
			TargetType:     requests.JobTargetTypeColumn,
			ColumnIDs:      []string{"col-proc"},
			RowIDs:         []string{"r1"},
			JobType:        "run",
		})

		require.Error(t, err)
		var domainErr *backenderr.DomainError
		require.ErrorAs(t, err, &domainErr)
		assert.Equal(t, http.StatusServiceUnavailable, domainErr.StatusCode)
		assert.Equal(t, backenderr.CodeUnavailable, domainErr.Code)
		assert.Empty(t, batches)
	}
}

func TestRunTable_DatasourcePreflightInsufficientCredits_Returns402(t *testing.T) {
	actionID := "act-ds-paid"
	repo := &byokTableRunRepo{
		table: &models.TableInstance{
			ID:          "t1",
			WorkspaceID: "ws1",
			Columns: []models.TableColumn{{
				ID:          "col-ds",
				ColumnType:  "datasource",
				DisplayName: "Import",
				ActionID:    &actionID,
			}},
		},
		actions: map[string]*models.ActionRegistry{
			actionID: func() *models.ActionRegistry {
				a := buildActionForCreditTest(t, `{"credits":{"basic":5}}`, "", "")
				a.ID = actionID
				a.Package = &models.ActionPackage{PackageKey: "otherpkg"}
				return a
			}(),
		},
	}
	quota := &byokAIQuotaStub{remaining: 1000}
	svc := &service{
		config: &entities.Config{
			Features: edition.Features{
				BillingEnabled:           true,
				PlatformProvidersEnabled: true,
			},
		},
		repo:          repo,
		logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
		redisClient:   &memRedisClient{data: map[string]string{}},
		eventProducer: &stubEventProducer{},
		gateway:       &gateway.Gateway{QuotaService: quota},
	}

	batches, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", &requests.RunTableRequest{
		OrganizationID: "org-1",
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      []string{"col-ds"},
		JobType:        "run",
	})

	require.Error(t, err)
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusPaymentRequired, domainErr.StatusCode)
	assert.Equal(t, backenderr.CodeInsufficientCredits, domainErr.Code)
	assert.Empty(t, batches)
	assert.Equal(t, 1, repo.jobs)
}

func TestDatasourceRichAPIConnected_ZeroCreditsParity(t *testing.T) {
	actionID := "act-ds-richapi"
	table := &models.TableInstance{
		ID:          "t1",
		WorkspaceID: "ws-rich",
		Columns: []models.TableColumn{{
			ID:          "col-ds",
			ColumnType:  "datasource",
			DisplayName: "RichAPI Search",
			ActionID:    &actionID,
		}},
	}
	repo := &byokTableRunRepo{
		table:        table,
		richAPIKeyID: "wsapikey-rich-1",
		actions: map[string]*models.ActionRegistry{
			actionID: func() *models.ActionRegistry {
				a := buildActionForCreditTest(t, `{"credits":{"basic":5}}`, "", "")
				a.ID = actionID
				a.Package = &models.ActionPackage{PackageKey: richAPIPackageKey}
				return a
			}(),
		},
	}
	svc := newTableRunCreditTestService(map[string]string{})
	svc.repo = repo

	credits, err := svc.singleColumnCredits(context.Background(), table, "ws-rich", "col-ds", 1, true)
	require.NoError(t, err)
	assert.Equal(t, 0, credits)
}

func TestHostedRichAPIChargesWithVerifiedWorkspaceKey(t *testing.T) {
	ctx := context.Background()
	actionID := "hosted-richapi"
	action := buildActionForCreditTest(t, `{"credits":{"basic":2}}`, "", "")
	action.Package = &models.ActionPackage{PackageKey: richAPIPackageKey}
	table := &models.TableInstance{WorkspaceID: "ws-rich", Columns: []models.TableColumn{
		{ID: "ds", ColumnType: "datasource", ActionID: &actionID},
		{ID: "proc", ColumnType: "processor", ActionID: &actionID},
	}}
	svc := newTableRunCreditTestService(map[string]string{})
	svc.config = &entities.Config{Features: edition.Defaults(edition.Hosted)}
	svc.repo = &byokTableRunRepo{table: table, actions: map[string]*models.ActionRegistry{actionID: action}, richAPIKeyID: "own-key"}

	for _, col := range table.Columns {
		credits, err := svc.singleColumnCredits(ctx, table, table.WorkspaceID, col.ID, 1, col.ColumnType == "datasource")
		require.NoError(t, err)
		assert.Equal(t, 2000, credits, col.ColumnType)
	}
	got, err := svc.GetTableByID(ctx, table.ID, table.WorkspaceID)
	require.NoError(t, err)
	for _, col := range got.Columns {
		require.NotNil(t, col.Credits)
		assert.Equal(t, 2000, *col.Credits, col.ColumnType)
	}
}

func TestBatchRunPricingLookupFailure(t *testing.T) {
	ctx := context.Background()
	actionID := "missing-action"
	for _, tc := range []struct {
		name string
		col  models.TableColumn
	}{
		{name: "processor", col: models.TableColumn{ID: "processor", ColumnType: "processor", ActionID: &actionID}},
		{name: "AI model", col: models.TableColumn{ID: "ai", ColumnType: "processor", ProcessorConfig: map[string]interface{}{
			"prompt_config": map[string]interface{}{"model_id": "missing-model"},
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := &models.TableInstance{WorkspaceID: "ws", Columns: []models.TableColumn{tc.col}}
			svc := newTableRunCreditTestService(nil)
			svc.repo = &byokTableRunRepo{}
			req := &requests.RunTableRequest{TargetType: requests.JobTargetTypeTable}

			svc.config = &entities.Config{Features: edition.Defaults(edition.OSS)}
			credits, err := svc.runCredits(ctx, table, table.WorkspaceID, req, nil, 2, false)
			require.NoError(t, err)
			assert.Zero(t, credits)

			svc.config.Features = edition.Defaults(edition.Hosted)
			credits, err = svc.runCredits(ctx, table, table.WorkspaceID, req, nil, 2, false)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			assert.Zero(t, credits)
		})
	}
}

type singleLookupActionPricingRepo struct {
	actionPricingRepo
	lookups int
}

func (r *singleLookupActionPricingRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	r.lookups++
	if r.lookups > 1 {
		return nil, errors.New("action unavailable after pricing lookup")
	}
	return r.actionPricingRepo.GetActionByID(ctx, id)
}

func TestHostedLeadSearchReservationUsesResultLimit(t *testing.T) {
	actionID := "lead-search"
	action := buildActionForCreditTest(t, `{"credits":{"per_record":0.42}}`, "", `{"pagination":{"max_count":1000}}`)
	action.Package = &models.ActionPackage{PackageKey: "ai-ark"}
	action.ActionKey = "texau-lead-search"
	svc := newTableRunCreditTestService(nil)
	svc.config = &entities.Config{Features: edition.Defaults(edition.Hosted)}
	for _, tc := range []struct {
		limit string
		want  int
	}{{"25", 10500}, {"2000", 420000}, {"", 420000}, {"0", 420000}} {
		repo := &singleLookupActionPricingRepo{actionPricingRepo: actionPricingRepo{actions: map[string]*models.ActionRegistry{actionID: action}}}
		svc.repo = repo
		table := &models.TableInstance{WorkspaceID: "ws", Columns: []models.TableColumn{{
			ID: "search", ColumnType: "datasource", ActionID: &actionID,
			DatasourceConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"limit": tc.limit}},
		}}}
		got, err := svc.singleColumnCredits(context.Background(), table, table.WorkspaceID, "search", 1, true)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got, "result limit %q", tc.limit)
		assert.Equal(t, 1, repo.lookups, "result limit %q", tc.limit)
		// The table's cost estimate follows the same rule as the hold.
		svc.repo = &actionPricingRepo{actions: map[string]*models.ActionRegistry{actionID: action}}
		estimate, err := svc.calculateActionColumnCreditEstimate(context.Background(), table.WorkspaceID, "datasource", actionID, table.Columns[0].DatasourceConfig)
		require.NoError(t, err)
		assert.Equal(t, tc.want, estimate, "estimate for result limit %q", tc.limit)
	}
}

func TestSingleColumnRunPricingLookupFailure(t *testing.T) {
	ctx := context.Background()
	actionID := "missing-action"
	for _, tc := range []struct {
		col      models.TableColumn
		fallback int
	}{
		{models.TableColumn{ID: "datasource", ColumnType: "datasource", ActionID: &actionID}, 7000},
		{models.TableColumn{ID: "processor", ColumnType: "processor", ActionID: &actionID}, 14000},
		{models.TableColumn{ID: "out", ColumnType: "out", ActionID: &actionID}, 14000},
		{models.TableColumn{ID: "ai", ColumnType: "processor", ProcessorConfig: map[string]interface{}{
			"prompt_config": map[string]interface{}{"model_id": "missing-model"},
		}}, 14000},
	} {
		t.Run(tc.col.ID, func(t *testing.T) {
			table := &models.TableInstance{WorkspaceID: "ws", CreditCostEstimate: 7000, Columns: []models.TableColumn{tc.col}}
			svc := newTableRunCreditTestService(nil)
			svc.repo = &byokTableRunRepo{}
			req := &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn}
			targets := []string{tc.col.ID}

			svc.config = &entities.Config{Features: edition.Defaults(edition.OSS)}
			credits, err := svc.runCredits(ctx, table, table.WorkspaceID, req, targets, 2, tc.col.ColumnType == "datasource")
			require.NoError(t, err)
			assert.Equal(t, tc.fallback, credits)

			svc.config.Features = edition.Defaults(edition.Hosted)
			credits, err = svc.runCredits(ctx, table, table.WorkspaceID, req, targets, 2, tc.col.ColumnType == "datasource")
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			assert.Zero(t, credits)
		})
	}
}

func TestHostedRowEstimateMatchesReservation(t *testing.T) {
	ctx := context.Background()
	datasourceID, processorID := "lead-search", "processor"
	table := &models.TableInstance{ID: "table", WorkspaceID: "ws", CreditCostEstimate: 422000, Columns: []models.TableColumn{
		{ID: datasourceID, ColumnType: "datasource", ActionID: &datasourceID},
		{ID: processorID, ColumnType: "processor", ActionID: &processorID},
	}}
	svc := newTableRunCreditTestService(map[string]string{})
	svc.repo = &byokTableRunRepo{table: table, actions: map[string]*models.ActionRegistry{
		datasourceID: buildActionForCreditTest(t, `{"credits":{"per_record":0.42}}`, "", `{"pagination":{"max_count":1000}}`),
		processorID:  buildActionForCreditTest(t, `{"credits":{"basic":2}}`, "", ""),
	}}

	svc.config = &entities.Config{Features: edition.Defaults(edition.OSS)}
	oss, err := svc.GetTableByID(ctx, table.ID, table.WorkspaceID)
	require.NoError(t, err)
	assert.Equal(t, 422000, oss.CreditCostEstimate)

	svc.config.Features = edition.Defaults(edition.Hosted)
	req := &requests.RunTableRequest{TargetType: requests.JobTargetTypeRow}
	reservation, err := svc.runCredits(ctx, table, table.WorkspaceID, req, nil, 1, false)
	require.NoError(t, err)
	require.Equal(t, 2000, reservation)
	hosted, err := svc.GetTableByID(ctx, table.ID, table.WorkspaceID)
	require.NoError(t, err)
	assert.Equal(t, reservation, hosted.CreditCostEstimate)
}
