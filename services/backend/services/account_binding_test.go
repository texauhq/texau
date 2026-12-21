package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const foreignAccount = "foreign-account"

// foreignBindingRepo owns one connection in richAPIGateWS and one in another workspace.
func foreignBindingRepo() *richAPIGateRepo {
	return &richAPIGateRepo{
		action:        richAPIGateAction("other-package"),
		workspaceKeys: map[string]string{richAPIGateUserAcct: richAPIGateWS, foreignAccount: "other-workspace"},
		table:         &models.TableInstance{ID: richAPIGateTableID, WorkspaceID: richAPIGateWS, Name: "People"},
	}
}

func requireAccountRejected(t *testing.T, err error) {
	t.Helper()
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
}

func TestCreateTableColumn_RejectsAccountFromAnotherWorkspace(t *testing.T) {
	repo := foreignBindingRepo()
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, nil)
	acct := foreignAccount
	actionID := richAPIGateActionID

	col, err := s.CreateTableColumn(context.Background(), richAPIGateTableID, richAPIGateWS, &requests.CreateColumnRequest{
		DisplayName: "Email",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
		AccountID:   &acct,
	})

	requireAccountRejected(t, err)
	assert.Nil(t, col)
	assert.Nil(t, repo.created, "no column may be stored with another workspace's connection")
}

func TestUpdateTableColumn_RejectsAccountFromAnotherWorkspace(t *testing.T) {
	repo := foreignBindingRepo()
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, nil)
	acct := foreignAccount

	col, err := s.UpdateTableColumn(context.Background(), richAPIGateTableID, richAPIGateWS, richAPIGateColumnID, &requests.UpdateColumnRequest{AccountID: &acct})

	requireAccountRejected(t, err)
	assert.Nil(t, col)
}

func TestCreateWaterfallGroup_RejectsAccountFromAnotherWorkspace(t *testing.T) {
	s := newRichAPIGateService(edition.Defaults(edition.OSS), foreignBindingRepo(), nil)
	acct := foreignAccount

	_, err := s.CreateWaterfallGroup(context.Background(), richAPIGateTableID, richAPIGateWS, &requests.CreateWaterfallGroupRequest{
		Name: "Emails",
		WaterFallActionSequences: []requests.WaterfallActionSequence{
			{ActionID: richAPIGateActionID, ActionOutKey: "email", AttributeType: "text", SequenceOrder: 1, AccountID: &acct},
		},
	})

	requireAccountRejected(t, err)
}

func TestUpdateWaterfallGroup_RejectsAccountFromAnotherWorkspace(t *testing.T) {
	s := newRichAPIGateService(edition.Defaults(edition.OSS), foreignBindingRepo(), nil)
	acct := foreignAccount

	_, err := s.UpdateWaterfallGroup(context.Background(), richAPIGateTableID, richAPIGateWS, "group-1", &requests.UpdateWaterfallGroupRequest{
		WaterFallActionSequences: []requests.WaterfallActionSequence{
			{ActionID: richAPIGateActionID, ActionOutKey: "email", AttributeType: "text", SequenceOrder: 1, AccountID: &acct},
		},
	})

	requireAccountRejected(t, err)
}

func TestGetChoices_RejectsAccountFromAnotherWorkspaceWithoutCallingWorkflow(t *testing.T) {
	called := false
	workflow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer workflow.Close()
	s := newRichAPIGateService(edition.Defaults(edition.OSS), foreignBindingRepo(), nil)
	s.config.WorkflowServiceURL = workflow.URL

	_, err := s.GetChoices(context.Background(), richAPIGateWS, "action-1", "param", foreignAccount)

	requireAccountRejected(t, err)
	assert.False(t, called, "the workflow service must not be asked to read another workspace's connection")
}

func TestGetChoices_ForwardsWorkspaceForOwnAccount(t *testing.T) {
	var gotQuery string
	workflow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer workflow.Close()
	s := newRichAPIGateService(edition.Defaults(edition.OSS), foreignBindingRepo(), nil)
	s.config.WorkflowServiceURL = workflow.URL

	_, err := s.GetChoices(context.Background(), richAPIGateWS, "action-1", "param", richAPIGateUserAcct)

	require.NoError(t, err)
	assert.Equal(t, "accountId="+richAPIGateUserAcct+"&workspaceId="+richAPIGateWS, gotQuery)
}

func TestAccountUsableInWorkspace(t *testing.T) {
	repo := foreignBindingRepo()
	repo.workspaceKeys[richAPIGatePlatform] = richAPIGateSystemWS
	repo.keyPackageTexauProvided = true
	repo.planKey = "trial_plan"

	usable := func(s *service, workspaceID, accountID string) bool {
		ok, err := s.accountUsableInWorkspace(context.Background(), workspaceID, accountID)
		require.NoError(t, err)
		return ok
	}
	hosted := newRichAPIGateService(edition.Defaults(edition.Hosted), repo, nil)
	assert.True(t, usable(hosted, richAPIGateWS, richAPIGateUserAcct), "own connection")
	assert.False(t, usable(hosted, richAPIGateWS, foreignAccount), "another workspace's connection")
	assert.True(t, usable(hosted, richAPIGateWS, richAPIGatePlatform), "platform-provided key when platform providers are on")
	repo.planKey = "platform_plan"
	assert.True(t, usable(hosted, richAPIGateWS, richAPIGatePlatform), "Platform plan can use TexAu keys")
	assert.False(t, usable(hosted, "", richAPIGateUserAcct), "no workspace")

	oss := newRichAPIGateService(edition.Defaults(edition.OSS), repo, nil)
	assert.False(t, usable(oss, richAPIGateWS, richAPIGatePlatform), "platform keys are not usable when platform providers are off")

	repo.keyPackageTexauProvided = false
	assert.False(t, usable(hosted, richAPIGateWS, richAPIGatePlatform), "a key in the platform workspace is only shared for platform-provided packages")
}

// assignRepo serves validateAndAssignAccounts: a non-platform package whose workspace
// connection is richAPIGateUserAcct.
type assignRepo struct {
	*richAPIGateRepo
	updates []map[string]interface{}
	pkg     *models.ActionPackage
}

func (r *assignRepo) GetPackageByID(ctx context.Context, packageID string) (*models.ActionPackage, error) {
	if r.pkg != nil {
		return r.pkg, nil
	}
	return &models.ActionPackage{ID: packageID, DisplayName: "Provider", AuthConfig: []byte(`{"type":"api_key"}`)}, nil
}

func (r *assignRepo) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID, packageID string) (*models.WorkspaceApiKey, error) {
	if workspaceID != richAPIGateWS {
		return nil, gorm.ErrRecordNotFound
	}
	return &models.WorkspaceApiKey{ID: richAPIGateUserAcct}, nil
}

func (r *assignRepo) UpdateTableColumn(ctx context.Context, columnID string, updates map[string]interface{}) error {
	r.updates = append(r.updates, updates)
	return nil
}

func assignTable(accountID string) *models.TableInstance {
	actionID := richAPIGateActionID
	return &models.TableInstance{
		ID:          richAPIGateTableID,
		WorkspaceID: richAPIGateWS,
		Columns: []models.TableColumn{{
			ID:         richAPIGateColumnID,
			ColumnType: "datasource",
			ActionID:   &actionID,
			AccountID:  &accountID,
		}},
	}
}

func TestValidateAndAssignAccounts_ReplacesAccountFromAnotherWorkspace(t *testing.T) {
	base := foreignBindingRepo()
	base.action.Package.IsTexauProvided = false
	repo := &assignRepo{richAPIGateRepo: base}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), base, nil)
	s.repo = repo
	table := assignTable(foreignAccount)

	require.NoError(t, s.validateAndAssignAccounts(context.Background(), table, nil))

	require.Len(t, repo.updates, 1, "the foreign connection must be replaced, not kept")
	assert.Equal(t, richAPIGateUserAcct, repo.updates[0]["accountId"])
	assert.Equal(t, richAPIGateUserAcct, *table.Columns[0].AccountID)
}

func TestValidateAndAssignAccounts_KeepsOwnAccount(t *testing.T) {
	base := foreignBindingRepo()
	base.action.Package.IsTexauProvided = false
	repo := &assignRepo{richAPIGateRepo: base}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), base, nil)
	s.repo = repo
	table := assignTable(richAPIGateUserAcct)

	require.NoError(t, s.validateAndAssignAccounts(context.Background(), table, nil))

	assert.Empty(t, repo.updates)
	assert.Equal(t, richAPIGateUserAcct, *table.Columns[0].AccountID)
}

// A column run must not be blocked by an unconnected integration on another column.
func TestValidateAndAssignAccounts_ChecksOnlyTheColumnsThatRun(t *testing.T) {
	base := foreignBindingRepo()
	base.action.Package.IsTexauProvided = false
	repo := &assignRepo{richAPIGateRepo: base}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), base, nil)
	s.repo = repo
	table := assignTable("")
	table.WorkspaceID = "ws-without-connections"
	table.Columns = append(table.Columns, models.TableColumn{ID: "col-ai", ColumnType: "processor"})

	err := s.validateAndAssignAccounts(context.Background(), table, nil)
	require.Error(t, err, "a table run still needs every integration connected")

	require.NoError(t, s.validateAndAssignAccounts(context.Background(), table, []string{"col-ai"}))
}

func TestQA26SelfHostedLeadSearchBindsWorkspaceAccount(t *testing.T) {
	base := foreignBindingRepo()
	repo := &assignRepo{richAPIGateRepo: base, pkg: &models.ActionPackage{
		PackageKey: "ai-ark", IsTexauProvided: true, AuthConfig: []byte(`{"type":"api_key"}`),
	}}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), base, nil)
	s.repo = repo

	table := assignTable("")
	require.NoError(t, s.validateAndAssignAccounts(context.Background(), table, nil))
	require.Len(t, repo.updates, 1)
	assert.Equal(t, richAPIGateUserAcct, *table.Columns[0].AccountID)

	table = assignTable("")
	table.WorkspaceID = "ws-without-connections"
	require.Error(t, s.validateAndAssignAccounts(context.Background(), table, nil))
}

func TestHostedAIArkReplacesStoredWorkspaceAccount(t *testing.T) {
	base := foreignBindingRepo()
	pkg := &models.ActionPackage{PackageKey: "ai-ark", IsTexauProvided: true}
	base.action.Package = pkg
	base.platformKey = &data.OrganizationApiKey{ID: richAPIGatePlatform}
	repo := &assignRepo{richAPIGateRepo: base, pkg: pkg}
	s := newRichAPIGateService(edition.Defaults(edition.Hosted), base, nil)
	s.repo = repo
	table := assignTable(richAPIGateUserAcct)

	require.NoError(t, s.validateAndAssignAccounts(context.Background(), table, nil))
	require.NotNil(t, table.Columns[0].AccountID)
	assert.Equal(t, richAPIGatePlatform, *table.Columns[0].AccountID)
}
