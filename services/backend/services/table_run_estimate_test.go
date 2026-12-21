package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type estimateRepo struct {
	runSelectionRepo
	table *models.TableInstance
}

func (r *estimateRepo) GetTableByIDWithColumns(_ context.Context, _ string, _ string) (*models.TableInstance, error) {
	return r.table, nil
}

func TestEstimateRun_MatchesRunSelection(t *testing.T) {
	table := runSelectionTable()
	table.CreditCostEstimate = 2000
	repo := &estimateRepo{table: table, runSelectionRepo: runSelectionRepo{
		rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}, {ID: "r3"}},
		cells: []models.CellData{
			{RowID: "r1", ColumnID: "enrich", ProcessingStatus: "completed", ValueText: strPtr("done")},
		},
	}}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo

	got, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{ColumnIDs: []string{"enrich"}, OnlyEmpty: true})
	require.NoError(t, err)
	require.Equal(t, 2, got.WillRun)
	require.Equal(t, 1, got.Skipped)
	require.NotNil(t, got.Lookups)
	require.Empty(t, got.Lookups)
	require.Zero(t, got.AiUsd)

	want, err := svc.runCredits(context.Background(), table, "ws1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn}, []string{"enrich"}, 2, false)
	require.NoError(t, err)
	require.Positive(t, want)
	require.InDelta(t, float64(want)/milicreditsPerCredit, got.Credits, 1e-9)
	require.InDelta(t, 4.0, got.Credits, 1e-9) // 2 rows x 2000 milicredits fallback
}

func TestQA11EstimateAndRunAgreeOnEligibleRows(t *testing.T) {
	table := runSelectionTable()
	repo := &estimateRepo{table: table}
	expected := make([]string, 0, 900)
	for index := 0; index < 1000; index++ {
		id := fmt.Sprintf("r%04d", index)
		repo.rows = append(repo.rows, models.TableRow{ID: id})
		if index%10 == 0 {
			repo.cells = append(repo.cells, models.CellData{
				RowID: id, ColumnID: "enrich", ProcessingStatus: "completed", ValueText: strPtr("filled"),
			})
		} else {
			expected = append(expected, id)
		}
	}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo
	ctx := context.Background()
	columns := []string{"enrich"}
	estimate, err := svc.EstimateRun(ctx, "t1", "ws1", &requests.RunEstimateRequest{ColumnIDs: columns, OnlyEmpty: true})
	require.NoError(t, err)
	require.Equal(t, 900, estimate.WillRun)
	require.Equal(t, 100, estimate.Skipped)

	selection, err := svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn, ColumnIDs: columns, OnlyEmpty: true,
	}, table)
	require.NoError(t, err)
	require.Equal(t, expected, selection.rows)
}

func TestEstimateRun_NothingToRun(t *testing.T) {
	repo := &estimateRepo{table: runSelectionTable(), runSelectionRepo: runSelectionRepo{
		rows:  []models.TableRow{{ID: "r1"}},
		cells: []models.CellData{{RowID: "r1", ColumnID: "enrich", ProcessingStatus: "completed", ValueText: strPtr("x")}},
	}}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo

	got, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{ColumnIDs: []string{"enrich"}, OnlyEmpty: true})
	require.NoError(t, err)
	require.Equal(t, 0, got.WillRun)
	require.Equal(t, 1, got.Skipped)
	require.Zero(t, got.Credits)
}

func TestEstimateRun_RejectsCellFilterOnWholeTable(t *testing.T) {
	repo := &estimateRepo{table: runSelectionTable(), runSelectionRepo: runSelectionRepo{rows: []models.TableRow{{ID: "r1"}}}}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo

	_, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{OnlyEmpty: true})
	require.Error(t, err)
}

func TestRunEstimateRequest_DefaultsTargetType(t *testing.T) {
	require.Equal(t, requests.JobTargetTypeColumn, (&requests.RunEstimateRequest{ColumnIDs: []string{"c1"}}).RunRequest().TargetType)
	require.Equal(t, requests.JobTargetTypeTable, (&requests.RunEstimateRequest{ColumnIDs: []string{"c1", "c2"}}).RunRequest().TargetType)
	require.Equal(t, requests.JobTargetTypeRow, (&requests.RunEstimateRequest{TargetType: requests.JobTargetTypeRow}).RunRequest().TargetType)
}

func TestRunCredits_MultiColumnSumsEachColumn(t *testing.T) {
	table := runSelectionTable()
	table.CreditCostEstimate = 2000
	svc := newRunSelectionService(&runSelectionRepo{})
	one, err := svc.runCredits(context.Background(), table, "ws1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn}, []string{"enrich"}, 3, false)
	require.NoError(t, err)
	both := &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich", "enrich"}}
	got, err := svc.runCredits(context.Background(), table, "ws1", both, both.ColumnIDs, 3, false)
	require.NoError(t, err)
	require.Equal(t, 2*one, got)
}

type cacheHitEstimateRepo struct {
	estimateRepo
	actionRegistry *models.ActionRegistry
	cacheHits      int
	seenHashes     []string
}

func (r *cacheHitEstimateRepo) GetActionByID(_ context.Context, _ string) (*models.ActionRegistry, error) {
	return r.actionRegistry, nil
}

func (r *cacheHitEstimateRepo) GetCellsByColumnIDsAndRowIDs(_ context.Context, _, _ string, _, _ []string) ([]models.CellData, error) {
	return r.cells, nil
}

func (r *cacheHitEstimateRepo) CountEnrichmentCacheHits(_ context.Context, _ string, _ string, inputHashes []string) (int, error) {
	r.seenHashes = append([]string{}, inputHashes...)
	return r.cacheHits, nil
}

func TestEstimateRun_DeductsBatchCacheHits(t *testing.T) {
	emailColID := "11111111-1111-1111-1111-111111111111"
	enrichColID := "22222222-2222-2222-2222-222222222222"
	actionID := "33333333-3333-3333-3333-333333333333"
	procCfg := `{"action_id":"` + actionID + `","input_mapping":{"email":"{{` + emailColID + `}}"}}`

	table := &models.TableInstance{
		ID:                 "t1",
		WorkspaceID:        "ws1",
		CreditCostEstimate: 2000,
		Columns: []models.TableColumn{
			{ID: emailColID, ColumnType: "static", ColumnOrder: 0},
			{ID: enrichColID, ColumnType: "processor", ColumnOrder: 1, ActionID: &actionID, ProcessorConfig: &procCfg},
		},
	}

	repo := &cacheHitEstimateRepo{
		estimateRepo: estimateRepo{
			table: table,
			runSelectionRepo: runSelectionRepo{
				rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}, {ID: "r3"}},
				cells: []models.CellData{
					{RowID: "r1", ColumnID: emailColID, ProcessingStatus: "completed", ValueText: strPtr("a@x.com")},
					{RowID: "r2", ColumnID: emailColID, ProcessingStatus: "completed", ValueText: strPtr("b@x.com")},
					{RowID: "r3", ColumnID: emailColID, ProcessingStatus: "completed", ValueText: strPtr("c@x.com")},
				},
			},
		},
		actionRegistry: &models.ActionRegistry{
			ID:            actionID,
			ActionKey:     "enrich_person",
			Categories:    models.StringArray{"enrichment"},
			Package:       &models.ActionPackage{PackageKey: "apollo"},
			PricingConfig: models.JSONBRaw(`{"credits":{"basic":2}}`),
		},
		cacheHits: 2,
	}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo

	got, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{ColumnIDs: []string{enrichColID}})
	require.NoError(t, err)
	require.Equal(t, 3, got.WillRun)
	require.Equal(t, 2, got.CacheHits)
	require.Len(t, repo.seenHashes, 3)
	// 1 full-price row (2.0) + 2 cached rows at 50% (2 * 1.0) = 4.0 credits
	require.InDelta(t, 4.0, got.Credits, 1e-9)
}

func TestEstimateRun_DomainURLNormalizationAndDirectLiteralInputs(t *testing.T) {
	domainColID := "11111111-1111-1111-1111-111111111111"
	enrichColID := "22222222-2222-2222-2222-222222222222"
	actionID := "33333333-3333-3333-3333-333333333333"
	procCfg := `{"action_id":"` + actionID + `","input_mapping":{"company_domain":"{{` + domainColID + `}}","country":"US"}}`

	table := &models.TableInstance{
		ID:                 "t1",
		WorkspaceID:        "ws1",
		CreditCostEstimate: 2000,
		Columns: []models.TableColumn{
			{ID: domainColID, ColumnType: "static", ColumnOrder: 0},
			{ID: enrichColID, ColumnType: "processor", ColumnOrder: 1, ActionID: &actionID, ProcessorConfig: &procCfg},
		},
	}

	repo := &cacheHitEstimateRepo{
		estimateRepo: estimateRepo{
			table: table,
			runSelectionRepo: runSelectionRepo{
				rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}, {ID: "r3"}},
				cells: []models.CellData{
					{RowID: "r1", ColumnID: domainColID, ProcessingStatus: "completed", ValueText: strPtr("https://www.Acme.com/about")},
					{RowID: "r2", ColumnID: domainColID, ProcessingStatus: "completed", ValueText: strPtr("acme.com")},
					// r3 has no cell value (nil), so it must be omitted rather than hashing "".
				},
			},
		},
		actionRegistry: &models.ActionRegistry{
			ID:            actionID,
			ActionKey:     "enrich_company",
			Categories:    models.StringArray{"enrichment"},
			Package:       &models.ActionPackage{PackageKey: "clearbit"},
			PricingConfig: models.JSONBRaw(`{"credits":{"basic":2}}`),
		},
		cacheHits: 2,
	}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo

	got, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{ColumnIDs: []string{enrichColID}})
	require.NoError(t, err)
	require.Equal(t, 2, got.CacheHits)
	// r1 and r2 normalize to identical domain + literal country; r3 omitted its nil ref (only literal country).
	require.Len(t, repo.seenHashes, 3)
	require.Equal(t, repo.seenHashes[0], repo.seenHashes[1])
	require.NotEqual(t, repo.seenHashes[0], repo.seenHashes[2])
}

func TestEstimateRun_RunDownstreamDoesNotDiscountDownstreamColumns(t *testing.T) {
	emailColID := "11111111-1111-1111-1111-111111111111"
	upstreamID := "22222222-2222-2222-2222-222222222222"
	downstreamID := "44444444-4444-4444-4444-444444444444"
	actionID := "33333333-3333-3333-3333-333333333333"
	upCfg := `{"action_id":"` + actionID + `","input_mapping":{"email":"{{` + emailColID + `}}"}}`
	downCfg := `{"action_id":"` + actionID + `","input_mapping":{"email":"{{` + upstreamID + `}}"}}`

	table := &models.TableInstance{
		ID:                 "t1",
		WorkspaceID:        "ws1",
		CreditCostEstimate: 2000,
		Columns: []models.TableColumn{
			{ID: emailColID, ColumnType: "static", ColumnOrder: 0},
			{ID: upstreamID, ColumnType: "processor", ColumnOrder: 1, ActionID: &actionID, ProcessorConfig: &upCfg},
			{ID: downstreamID, ColumnType: "processor", ColumnOrder: 2, ActionID: &actionID, ProcessorConfig: &downCfg},
		},
	}

	repo := &cacheHitEstimateRepo{
		estimateRepo: estimateRepo{
			table: table,
			runSelectionRepo: runSelectionRepo{
				rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}},
				cells: []models.CellData{
					{RowID: "r1", ColumnID: emailColID, ProcessingStatus: "completed", ValueText: strPtr("a@x.com")},
					{RowID: "r2", ColumnID: emailColID, ProcessingStatus: "completed", ValueText: strPtr("b@x.com")},
				},
			},
		},
		actionRegistry: &models.ActionRegistry{
			ID:            actionID,
			ActionKey:     "enrich_person",
			Categories:    models.StringArray{"enrichment"},
			Package:       &models.ActionPackage{PackageKey: "apollo"},
			PricingConfig: models.JSONBRaw(`{"credits":{"basic":2}}`),
		},
		cacheHits: 2,
	}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo

	got, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{
		ColumnIDs:     []string{upstreamID},
		RunDownstream: true,
	})
	require.NoError(t, err)
	// Upstream (2 rows * 1.0 half-credit = 2.0) + Downstream (2 rows * 2.0 full-credit = 4.0) = 6.0 credits.
	require.InDelta(t, 6.0, got.Credits, 1e-9)
}

func TestEstimateRun_SkipsIneligibleGlobalCache(t *testing.T) {
	emailColID := "11111111-1111-1111-1111-111111111111"
	enrichColID := "22222222-2222-2222-2222-222222222222"
	actionID := "33333333-3333-3333-3333-333333333333"
	paginatedCfg := `{"action_id":"` + actionID + `","input_mapping":{"email":"{{` + emailColID + `}}"},"paginationConfig":{"type":"page"}}`

	table := &models.TableInstance{
		ID:                 "t1",
		WorkspaceID:        "ws1",
		CreditCostEstimate: 2000,
		Columns: []models.TableColumn{
			{ID: emailColID, ColumnType: "static", ColumnOrder: 0},
			{ID: enrichColID, ColumnType: "processor", ColumnOrder: 1, ActionID: &actionID, ProcessorConfig: &paginatedCfg},
		},
	}

	repo := &cacheHitEstimateRepo{
		estimateRepo: estimateRepo{
			table: table,
			runSelectionRepo: runSelectionRepo{
				rows:  []models.TableRow{{ID: "r1"}},
				cells: []models.CellData{{RowID: "r1", ColumnID: emailColID, ProcessingStatus: "completed", ValueText: strPtr("a@x.com")}},
			},
		},
		actionRegistry: &models.ActionRegistry{
			ID:            actionID,
			ActionKey:     "enrich_person",
			Categories:    models.StringArray{"enrichment"},
			Package:       &models.ActionPackage{PackageKey: "apollo"},
			PricingConfig: models.JSONBRaw(`{"credits":{"basic":2}}`),
		},
		cacheHits: 1,
	}
	svc := newRunSelectionService(&repo.runSelectionRepo)
	svc.repo = repo

	got, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{ColumnIDs: []string{enrichColID}})
	require.NoError(t, err)
	require.Equal(t, 0, got.CacheHits)
	require.Empty(t, repo.seenHashes)
	require.InDelta(t, 2.0, got.Credits, 1e-9)
}
