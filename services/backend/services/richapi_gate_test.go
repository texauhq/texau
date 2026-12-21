package services

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
)

const (
	richAPIGateSystemWS  = "system-workspace"
	richAPIGateUserAcct  = "user-account"
	richAPIGatePlatform  = "platform-key"
	richAPIGatePackageID = "pkg-richapi"
	richAPIGateActionID  = "action-richapi"
	richAPIGateColumnID  = "col-richapi"
	richAPIGateTableID   = "table-1"
	richAPIGateWS        = "workspace-1"
)

type richAPIGateRepo struct {
	nopRepo
	action       *models.ActionRegistry
	verifiedID   string
	verifiedErr  error
	platformKey  *data.OrganizationApiKey
	platformErr  error
	platformHits []string
	created      *models.TableColumn
	table        *models.TableInstance
	// workspaceKeys maps a connection id to the workspace that owns it.
	workspaceKeys map[string]string
	// keyPackageTexauProvided is the IsTexauProvided flag of the package every stored key has.
	keyPackageTexauProvided bool
	planKey                 string
	connection              *models.WorkspaceApiKey
}

func (r *richAPIGateRepo) GetWorkspaceIntegrationConnection(context.Context, string, string) (*models.WorkspaceApiKey, error) {
	return r.connection, nil
}

func (r *richAPIGateRepo) GetSubscriptionByWorkspaceID(context.Context, string) (*models.Subscription, error) {
	return nil, gorm.ErrRecordNotFound
}

func (r *richAPIGateRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	if r.planKey == "" {
		return nil, nil
	}
	return &models.WorkspaceEntitlement{PlanKey: r.planKey}, nil
}

func (r *richAPIGateRepo) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id string, workspaceID string) (*models.WorkspaceApiKey, error) {
	if owner, ok := r.workspaceKeys[id]; ok && owner == workspaceID {
		return &models.WorkspaceApiKey{
			ID:              id,
			WorkspaceID:     &owner,
			IsActive:        true,
			IsTexauProvider: workspaceID == richAPIGateSystemWS,
			Package:         &models.ActionPackage{ID: richAPIGatePackageID, IsTexauProvided: r.keyPackageTexauProvided},
		}, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *richAPIGateRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	if r.action != nil && r.action.ID == id {
		return r.action, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *richAPIGateRepo) GetPackageByID(_ context.Context, id string) (*models.ActionPackage, error) {
	if r.action != nil && r.action.Package != nil && r.action.Package.ID == id {
		return r.action.Package, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *richAPIGateRepo) GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error) {
	return r.verifiedID, r.verifiedErr
}

func (r *richAPIGateRepo) GetTexauProviderApiKey(ctx context.Context, workspaceID, packageID string) (*data.OrganizationApiKey, error) {
	r.platformHits = append(r.platformHits, workspaceID)
	if r.platformErr != nil {
		return nil, r.platformErr
	}
	return r.platformKey, nil
}

func (r *richAPIGateRepo) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	if r.table == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return r.table, nil
}

func (r *richAPIGateRepo) GetTableByIDWithColumns(ctx context.Context, id, workspaceID string) (*models.TableInstance, error) {
	return r.GetTableByID(ctx, id, workspaceID)
}

func (r *richAPIGateRepo) CreateTableColumn(ctx context.Context, column *models.TableColumn) error {
	copied := *column
	r.created = &copied
	return nil
}

func (r *richAPIGateRepo) GetColumnByID(ctx context.Context, columnID string) (*models.TableColumn, error) {
	if r.created != nil && r.created.ID == columnID {
		return r.created, nil
	}
	return &models.TableColumn{ID: columnID, ColumnName: "created"}, nil
}

func richAPIGateAction(packageKey string) *models.ActionRegistry {
	pkgID := richAPIGatePackageID
	return &models.ActionRegistry{
		ID:                    richAPIGateActionID,
		OutputParameterSchema: models.JSONBRaw(`[{"name":"email","type":"string"}]`),
		PackageID:             &pkgID,
		Package: &models.ActionPackage{
			ID:              pkgID,
			PackageKey:      packageKey,
			DisplayName:     "RichAPI",
			IsTexauProvided: true,
		},
	}
}

func richAPIGateTable(actionID string) *models.TableInstance {
	id := actionID
	return &models.TableInstance{
		ID:          richAPIGateTableID,
		WorkspaceID: richAPIGateWS,
		Name:        "People",
		Columns: []models.TableColumn{{
			ID:         richAPIGateColumnID,
			ActionID:   &id,
			ColumnType: "processor",
		}},
	}
}

func newRichAPIGateService(features edition.Features, repo *richAPIGateRepo, redis map[string]string) *service {
	var redisClient clients.RedisClient
	if redis != nil {
		redisClient = &memRedisClient{data: redis}
	}
	return &service{
		config:      &entities.Config{Features: features, TexauWorkspaceID: richAPIGateSystemWS},
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:        repo,
		redisClient: redisClient,
	}
}

func TestRequireRichAPIForRun_HostedSkips(t *testing.T) {
	repo := &richAPIGateRepo{action: richAPIGateAction(richAPIPackageKey), verifiedErr: gorm.ErrRecordNotFound, planKey: "trial_plan"}
	s := newRichAPIGateService(edition.Defaults(edition.Hosted), repo, map[string]string{})
	err := s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), []string{richAPIGateColumnID})
	assert.NoError(t, err)
}

func TestTexauProvidersFor_AllWorkspacePlans(t *testing.T) {
	ctx := context.Background()
	for _, plan := range []string{"", "trial_plan", "platform_plan", "cloud_plan", "enterprise_plan"} {
		for _, enabled := range []bool{false, true} {
			s := newRichAPIGateService(edition.Features{PlatformProvidersEnabled: enabled}, &richAPIGateRepo{planKey: plan}, nil)
			assert.Equal(t, enabled, s.texauProvidersFor(ctx, richAPIGateWS), "plan %q, enabled %t", plan, enabled)
		}
	}
	s := newRichAPIGateService(edition.Defaults(edition.Hosted), &richAPIGateRepo{planKey: "cloud_plan"}, nil)
	assert.False(t, s.texauProvidersFor(ctx, ""))
	assert.False(t, (&service{}).texauProvidersFor(ctx, richAPIGateWS))
}

func TestRunTable_HostedTrialRichAPIWithoutCredits_Returns402(t *testing.T) {
	action := richAPIGateAction(richAPIPackageKey)
	action.PricingConfig = models.JSONBRaw(`{"credits":{"basic":5}}`)
	table := richAPIGateTable(action.ID)
	table.Columns[0].ColumnType = "datasource"
	repo := &richAPIGateRepo{action: action, table: table, verifiedErr: gorm.ErrRecordNotFound, planKey: "trial_plan",
		platformKey: &data.OrganizationApiKey{ID: richAPIGatePlatform}}
	s := newRichAPIGateService(edition.Defaults(edition.Hosted), repo, map[string]string{})
	producer := &stubEventProducer{}
	s.eventProducer = producer
	s.gateway = &gateway.Gateway{QuotaService: &byokAIQuotaStub{remaining: 0}}

	batches, err := s.RunTable(context.Background(), richAPIGateTableID, "user-1", richAPIGateWS, &requests.RunTableRequest{
		OrganizationID: "org-1",
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      []string{richAPIGateColumnID},
		JobType:        "run",
	})
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusPaymentRequired, domainErr.StatusCode)
	assert.Equal(t, backenderr.CodeInsufficientCredits, domainErr.Code)
	assert.Empty(t, batches)
	assert.Zero(t, producer.PublishTableExecutionCount())
}

func TestRequireRichAPIForRun_OSS_NotConnected(t *testing.T) {
	repo := &richAPIGateRepo{action: richAPIGateAction(richAPIPackageKey), verifiedErr: gorm.ErrRecordNotFound}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, map[string]string{})
	err := s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), []string{richAPIGateColumnID})
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backenderr.CodeRichAPINotConnected, domainErr.Code)
	assert.Equal(t, http.StatusConflict, domainErr.StatusCode)
	assert.Equal(t, "Connect your RichAPI key in Integrations to run enrichments.", domainErr.Message)
}

func TestRequireRichAPIForRun_OSS_Connected(t *testing.T) {
	repo := &richAPIGateRepo{action: richAPIGateAction(richAPIPackageKey), verifiedID: "ws-key-1"}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, map[string]string{})
	err := s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), []string{richAPIGateColumnID})
	assert.NoError(t, err)
}

func TestRequireRichAPIForRun_OSS_NonRichAPIColumn(t *testing.T) {
	action := richAPIGateAction("other-package")
	action.Package.IsTexauProvided = false
	repo := &richAPIGateRepo{action: action, verifiedErr: gorm.ErrRecordNotFound}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, map[string]string{})
	err := s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), []string{richAPIGateColumnID})
	assert.NoError(t, err)
}

func TestRequireRichAPIForRun_OSS_AIArkWithoutKey(t *testing.T) {
	repo := &richAPIGateRepo{action: richAPIGateAction("ai-ark"), verifiedErr: gorm.ErrRecordNotFound}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, map[string]string{})
	err := s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), []string{richAPIGateColumnID})
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
	assert.Equal(t, backenderr.CodeMissingIntegrationAccount, domainErr.Code, "not the RichAPI code: the web opens the RichAPI key dialog for it")
	assert.Equal(t, "Connect your RichAPI key in Integrations to run this column.", domainErr.Message)

	repo.connection = &models.WorkspaceApiKey{ID: "k"}
	assert.NoError(t, s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), nil))
}

func TestRequireRichAPIForRun_HostedAIArkSkips(t *testing.T) {
	repo := &richAPIGateRepo{action: richAPIGateAction("ai-ark")}
	s := newRichAPIGateService(edition.Defaults(edition.Hosted), repo, map[string]string{})
	assert.NoError(t, s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), nil))
}

func TestRequireRichAPIForRun_OSS_WaterfallProviderPasses(t *testing.T) {
	repo := &richAPIGateRepo{action: richAPIGateAction("ai-ark")}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, map[string]string{})
	table := richAPIGateTable(richAPIGateActionID)
	parent := "parent"
	group := "group"
	table.Columns[0].ParentColumnID = &parent
	table.Columns[0].WaterfallGroupID = &group
	assert.NoError(t, s.requireRichAPIForRun(context.Background(), richAPIGateWS, table, nil))
}

func TestRefuseStandaloneEmailFinder(t *testing.T) {
	finder := richAPIEmailFinderLinkedinActionID
	other := "other"
	group := "g"
	hosted := newRichAPIGateService(edition.Defaults(edition.Hosted), &richAPIGateRepo{}, nil)
	assert.Error(t, hosted.refuseStandaloneEmailFinder(nil, &finder, nil, nil))
	assert.NoError(t, hosted.refuseStandaloneEmailFinder(nil, &finder, &group, &group))
	assert.NoError(t, hosted.refuseStandaloneEmailFinder(nil, &other, nil, nil))
	// An existing standalone finder column stays editable; a write that makes one is refused.
	name := "renamed"
	legacy := &models.TableColumn{ActionID: &finder, DisplayName: name}
	assert.NoError(t, hosted.refuseStandaloneEmailFinder(legacy, nil, nil, nil))
	assert.NoError(t, hosted.refuseStandaloneEmailFinder(legacy, &finder, nil, nil))
	assert.Error(t, hosted.refuseStandaloneEmailFinder(&models.TableColumn{ActionID: &other}, &finder, nil, nil))
	none := ""
	provider := &models.TableColumn{ActionID: &finder, WaterfallGroupID: &group, ParentColumnID: &group}
	assert.NoError(t, hosted.refuseStandaloneEmailFinder(provider, nil, nil, nil))
	assert.Error(t, hosted.refuseStandaloneEmailFinder(provider, nil, nil, &none), "detaching a provider makes a standalone finder")
	upper := strings.ToUpper(finder)
	assert.Error(t, hosted.refuseStandaloneEmailFinder(nil, &upper, nil, nil), "the database matches a UUID in any case")
	oss := newRichAPIGateService(edition.Defaults(edition.OSS), &richAPIGateRepo{}, nil)
	assert.NoError(t, oss.refuseStandaloneEmailFinder(nil, &finder, nil, nil))

	// A waterfall the user builds: the finder only after the Work Email Finder's first provider.
	seq := func(ids ...string) []requests.WaterfallActionSequence {
		out := make([]requests.WaterfallActionSequence, len(ids))
		for i, id := range ids {
			out[i] = requests.WaterfallActionSequence{ActionID: id, SequenceOrder: i + 1}
		}
		return out
	}
	assert.Error(t, hosted.refuseEmailFinderOutsideWorkEmailWaterfall(seq(finder)))
	assert.Error(t, hosted.refuseEmailFinderOutsideWorkEmailWaterfall(seq(upper, other)))
	assert.Error(t, hosted.refuseEmailFinderOutsideWorkEmailWaterfall(seq(finder, workEmailLinkedinActionID)))
	assert.NoError(t, hosted.refuseEmailFinderOutsideWorkEmailWaterfall(seq(workEmailLinkedinActionID, finder)))
	assert.NoError(t, hosted.refuseEmailFinderOutsideWorkEmailWaterfall(seq(other)))
	assert.NoError(t, hosted.refuseEmailFinderOutsideWorkEmailWaterfall(nil))
	assert.NoError(t, oss.refuseEmailFinderOutsideWorkEmailWaterfall(seq(finder)))
}

func TestUseWorkEmailWaterfallInTemplate(t *testing.T) {
	in := `[{"id":"a","column_config":{"action_id":"` + richAPIEmailFinderLinkedinActionID + `","input_mapping":{"linkedin_url":"x"}}},{"id":"b","column_config":{"action_id":"other"}},{"id":"c"}]`
	out := useWorkEmailWaterfallInTemplate(in)
	assert.Contains(t, out, `"waterfall_template_id":"`+workEmailWaterfallTemplateID+`"`)
	assert.Contains(t, out, `"action_id":"other"`)
	assert.NotContains(t, out, richAPIEmailFinderLinkedinActionID)
	assert.Equal(t, `[{"id":"b"}]`, useWorkEmailWaterfallInTemplate(`[{"id":"b"}]`))
	assert.Equal(t, "nope", useWorkEmailWaterfallInTemplate("nope"))
	big := `[{"id":"a","column_config":{"action_id":"` + richAPIEmailFinderLinkedinActionID + `"}},{"id":"h","column_config":{"http_endpoint":{"body":{"urn":7123456789012345678}}}}]`
	assert.Contains(t, useWorkEmailWaterfallInTemplate(big), `7123456789012345678`, "other nodes keep long integers")
}

func TestRequireRichAPIForRun_OSS_EmptyTargetsChecksAllColumns(t *testing.T) {
	repo := &richAPIGateRepo{action: richAPIGateAction(richAPIPackageKey), verifiedErr: gorm.ErrRecordNotFound}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, map[string]string{})
	err := s.requireRichAPIForRun(context.Background(), richAPIGateWS, richAPIGateTable(richAPIGateActionID), nil)
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backenderr.CodeRichAPINotConnected, domainErr.Code)
}

func TestCreateColumn_PlatformOff_SkipsPlatformKeyLookup(t *testing.T) {
	repo := &richAPIGateRepo{
		action:        richAPIGateAction(richAPIPackageKey),
		platformErr:   gorm.ErrRecordNotFound,
		workspaceKeys: map[string]string{richAPIGateUserAcct: richAPIGateWS},
		table: &models.TableInstance{
			ID:          richAPIGateTableID,
			WorkspaceID: richAPIGateWS,
			Name:        "People",
		},
	}
	s := newRichAPIGateService(edition.Defaults(edition.OSS), repo, nil)
	userAcct := richAPIGateUserAcct
	actionID := richAPIGateActionID
	col, err := s.CreateTableColumn(context.Background(), richAPIGateTableID, richAPIGateWS, &requests.CreateColumnRequest{
		DisplayName: "Email",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
		AccountID:   &userAcct,
		ProcessorConfig: map[string]interface{}{
			"input_mapping":  map[string]interface{}{"company": "acme"},
			"output_mapping": map[string]interface{}{"email": true},
		},
	})
	require.NoError(t, err)
	assert.Empty(t, repo.platformHits, "the TexAu key lookup for the system workspace must not be called")
	require.NotNil(t, col)
	require.NotNil(t, col.AccountID)
	assert.Equal(t, richAPIGateUserAcct, *col.AccountID)
}

func TestCreateColumn_HostedTrial_UsesPlatformKey(t *testing.T) {
	repo := &richAPIGateRepo{
		planKey:       "trial_plan",
		action:        richAPIGateAction(richAPIPackageKey),
		workspaceKeys: map[string]string{richAPIGateUserAcct: richAPIGateWS},
		platformKey: &data.OrganizationApiKey{
			ID:          richAPIGatePlatform,
			WorkspaceID: richAPIGateSystemWS,
			PackageID:   richAPIGatePackageID,
		},
		table: &models.TableInstance{
			ID:          richAPIGateTableID,
			WorkspaceID: richAPIGateWS,
			Name:        "People",
		},
	}
	s := newRichAPIGateService(edition.Defaults(edition.Hosted), repo, nil)
	userAcct := richAPIGateUserAcct
	actionID := richAPIGateActionID
	col, err := s.CreateTableColumn(context.Background(), richAPIGateTableID, richAPIGateWS, &requests.CreateColumnRequest{
		DisplayName: "Email",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
		AccountID:   &userAcct,
		ProcessorConfig: map[string]interface{}{
			"input_mapping":  map[string]interface{}{"company": "acme"},
			"output_mapping": map[string]interface{}{"email": true},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{richAPIGateSystemWS}, repo.platformHits)
	require.NotNil(t, col)
	require.NotNil(t, col.AccountID)
	assert.Equal(t, richAPIGatePlatform, *col.AccountID)
}
