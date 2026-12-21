package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// waterfallHubTable: src (static) | p1 (provider on the integration package, no account) |
// p2 (provider, TexAu) -> wf (waterfall parent) | en (TexAu).
func waterfallHubTable() *models.TableInstance {
	act := func(id string) *string { return &id }
	group, parent := "wg-1", "wf"
	return &models.TableInstance{
		ID: "t1", WorkspaceID: "ws1", IsActive: true,
		Columns: []models.TableColumn{
			{ID: "src", ColumnType: "static", DisplayName: "Source", ColumnOrder: 0},
			{ID: "p1", ColumnType: "processor", DisplayName: "Hub provider", ActionID: act("act-hub"), WaterfallGroupID: &group, ParentColumnID: &parent, ColumnOrder: 1},
			{ID: "p2", ColumnType: "processor", DisplayName: "Provider", ActionID: act("act-ai"), WaterfallGroupID: &group, ParentColumnID: &parent, ColumnOrder: 2},
			{ID: "wf", ColumnType: "derived", DisplayName: "Waterfall", WaterfallGroupID: &group, WaterfallGroup: &models.WaterfallGroup{ID: group}, ColumnOrder: 3},
			{ID: "en", ColumnType: "processor", DisplayName: "Enrich", ActionID: act("act-ai"), ColumnOrder: 4},
		},
	}
}

func newWaterfallHubService(hubConnected bool) (*service, *runShapesRepo) {
	svc, repo := newRunShapesService(false, hubConnected)
	repo.table = waterfallHubTable()
	return svc, repo
}

// F2: a signed-in user's run of a waterfall parent is not refused because one of its
// providers has no connected account (the waterfall falls through to the next provider at
// run time), and no account is assigned to a provider the release branch did not assign.
// A provider the user named, and row and table runs, are checked as on the release branch.
func TestRunTable_SessionWaterfallProviderWithoutAccount(t *testing.T) {
	cases := []struct {
		name      string
		req       *requests.RunTableRequest
		connected bool
		refused   bool
		assigned  []string
	}{
		{"Run column on the parent", runShapeRequest(requests.JobTargetTypeColumn, nil, "wf"), false, false, nil},
		{"Run column on the parent, connected", runShapeRequest(requests.JobTargetTypeColumn, nil, "wf"), true, false, nil},
		{"Run cell on the parent", runShapeRequest(requests.JobTargetTypeCell, []string{"r1"}, "wf"), false, false, nil},
		// The release branch checked every column of a cell run: the provider got its account.
		{"Run cell on the parent, connected", runShapeRequest(requests.JobTargetTypeCell, []string{"r1"}, "wf"), true, false, []string{"p1"}},
		{"selected columns, parent and another", runShapeRequest(requests.JobTargetTypeColumn, nil, "wf", "en"), false, false, nil},
		{"selected columns naming the provider", runShapeRequest(requests.JobTargetTypeColumn, nil, "p1", "p2", "wf", "en"), false, true, nil},
		{"Run column on the provider", runShapeRequest(requests.JobTargetTypeColumn, nil, "p1"), false, true, nil},
		{"Run row", runShapeRequest(requests.JobTargetTypeRow, []string{"r1"}), false, true, nil},
		{"Run table", runShapeRequest(requests.JobTargetTypeTable, nil), false, true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := newWaterfallHubService(tc.connected)
			req := *tc.req
			_, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", &req)
			if tc.refused {
				var be *backenderr.DomainError
				require.True(t, errors.As(err, &be), "%v", err)
				assert.Equal(t, backenderr.MissingIntegrationAccount("Hub provider").Code, be.Code)
				assert.Equal(t, "Hub provider", be.Details["columnName"])
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.assigned, repo.assigned)
		})
	}
}

// For a personal access token the account check stays on every column the run executes,
// providers included: a token's run of a waterfall parent is refused when a provider has no
// connection. The RichAPI gate looks at the same columns.
func TestRunCheckScope(t *testing.T) {
	table := waterfallHubTable()
	s := &service{}
	col := func(ids ...string) *requests.RunTableRequest {
		return &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: ids}
	}
	cell := &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell, RowIDs: []string{"r1"}, ColumnIDs: []string{"wf"}}

	// Token: the plan, providers strict.
	for _, req := range []*requests.RunTableRequest{col("wf"), cell} {
		plan := s.planRun(req, table, req.ColumnIDs)
		accounts, tolerate, gate := runCheckScope(true, req, table, plan, req.ColumnIDs)
		assert.ElementsMatch(t, []string{"p1", "p2", "wf"}, accounts)
		assert.Empty(t, tolerate)
		assert.ElementsMatch(t, []string{"p1", "p2", "wf"}, gate)
	}

	// Session, as on the release branch: a column run checks the named columns, and the
	// RichAPI gate the named columns.
	req := col("wf")
	accounts, tolerate, gate := runCheckScope(false, req, table, s.planRun(req, table, req.ColumnIDs), req.ColumnIDs)
	assert.Equal(t, []string{"wf"}, accounts)
	assert.Empty(t, tolerate)
	assert.Equal(t, []string{"wf"}, gate)

	// Session cell run: the columns that run; providers it pulls in are skipped when they have
	// no account.
	accounts, tolerate, gate = runCheckScope(false, cell, table, s.planRun(cell, table, cell.ColumnIDs), cell.ColumnIDs)
	assert.ElementsMatch(t, []string{"p1", "p2", "wf"}, accounts)
	assert.Equal(t, map[string]bool{"p1": true, "p2": true}, tolerate)
	assert.Equal(t, []string{"wf"}, gate)

	// Session row run: every column, nothing skipped.
	row := &requests.RunTableRequest{TargetType: requests.JobTargetTypeRow, RowIDs: []string{"r1"}}
	accounts, tolerate, gate = runCheckScope(false, row, table, s.planRun(row, table, nil), nil)
	assert.Nil(t, accounts)
	assert.Empty(t, tolerate)
	assert.Nil(t, gate)
}

// noConnectionRepo: the workspace has no connection for any package.
type noConnectionRepo struct{ assignRepo }

func (r *noConnectionRepo) GetWorkspaceIntegrationConnection(context.Context, string, string) (*models.WorkspaceApiKey, error) {
	return nil, nil
}

// A skipped provider is skipped only when it has no account at all: one that references a
// connection of another workspace is still refused, or the run would use that reference.
func TestValidateAndAssignAccountsSkipping_ForeignAccountStillRefused(t *testing.T) {
	base := foreignBindingRepo()
	base.action.Package.IsTexauProvided = false
	repo := &noConnectionRepo{assignRepo{richAPIGateRepo: base}}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), base, nil)
	s.repo = repo
	skip := map[string]bool{richAPIGateColumnID: true}

	table := assignTable("")
	require.NoError(t, s.validateAndAssignAccountsSkipping(context.Background(), table, nil, skip))
	require.Error(t, s.validateAndAssignAccounts(context.Background(), table, nil), "not skipped: refused")

	table = assignTable(foreignAccount)
	require.Error(t, s.validateAndAssignAccountsSkipping(context.Background(), table, nil, skip))
}

// A session's run of an auto-trigger column still checks the later columns that run (the
// column config key fix), but not a waterfall provider among them it did not name.
func TestRunTable_SessionAutoTriggerRunChecksLaterColumnsNotProviders(t *testing.T) {
	act := func(id string) *string { return &id }
	auto := []byte(`{"run_settings":{"auto_trigger":true}}`)
	autoFromAu := []byte(`{"run_settings":{"auto_trigger":true,"depends_on":["au"]}}`)
	group, parent := "wg-1", "wf"
	tableWith := func(laterHub bool) *models.TableInstance {
		t := &models.TableInstance{ID: "t1", WorkspaceID: "ws1", IsActive: true, Columns: []models.TableColumn{
			{ID: "src", ColumnType: "static", DisplayName: "Source", ColumnOrder: 0},
			{ID: "au", ColumnType: "processor", DisplayName: "Auto", ActionID: act("act-ai"), ProcessorConfig: auto, ColumnOrder: 1},
			{ID: "p1", ColumnType: "processor", DisplayName: "Hub provider", ActionID: act("act-hub"), WaterfallGroupID: &group, ParentColumnID: &parent, ColumnOrder: 2},
			{ID: "wf", ColumnType: "derived", DisplayName: "Waterfall", WaterfallGroupID: &group, WaterfallGroup: &models.WaterfallGroup{ID: group}, DerivedConfig: autoFromAu, ColumnOrder: 3},
		}}
		if laterHub {
			t.Columns = append(t.Columns, models.TableColumn{ID: "hub", ColumnType: "processor", DisplayName: "HubSpot", ActionID: act("act-hub"), ProcessorConfig: autoFromAu, ColumnOrder: 4})
		}
		return t
	}
	run := func(laterHub, connected bool, req *requests.RunTableRequest) (*runShapesRepo, error) {
		svc, repo := newRunShapesService(false, connected)
		repo.table = tableWith(laterHub)
		r := *req
		_, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", &r)
		return repo, err
	}
	column := runShapeRequest(requests.JobTargetTypeColumn, nil, "au")
	cell := runShapeRequest(requests.JobTargetTypeCell, []string{"r1"}, "au")

	repo, err := run(false, false, column)
	require.NoError(t, err, "a later provider without an account does not refuse the run")
	assert.Empty(t, repo.assigned)
	repo, err = run(false, true, column)
	require.NoError(t, err)
	assert.Empty(t, repo.assigned, "no account assigned to a provider the release branch did not check")

	_, err = run(true, false, column)
	require.NoError(t, err, "a later integration column without a connection is left out, the named column runs")

	repo, err = run(false, false, cell)
	require.NoError(t, err)
	assert.Empty(t, repo.assigned)
	repo, err = run(false, true, cell)
	require.NoError(t, err)
	assert.Equal(t, []string{"p1"}, repo.assigned, "a cell run assigns as the release branch did")
}
