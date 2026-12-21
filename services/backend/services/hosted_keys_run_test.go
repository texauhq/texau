package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

const hostedKeysTexauWS = "texau-ws"

// hostedKeysRepo backs RunTable for a hosted trial. Action "act-hub" belongs to an
// integration package; every other action to a TexAu-provided one, priced 1 credit a row.
type hostedKeysRepo struct {
	runShapesRepo
	pkgKey     string // package key of the TexAu-provided package
	authConfig string
	keyErr     error                    // error of the TexAu key lookup
	ownKeys    []models.WorkspaceApiKey // connections of the workspace, for the TexAu-provided package
	ownErr     error                    // error of the workspace connection lookups
	texauKeys  []models.WorkspaceApiKey // rows of the TexAu workspace, for the by-id lookup
	pricing    string                   // pricingConfig of the TexAu-provided actions
	stored     map[string]string        // column id -> accountId written
	jobs       int
}

func (r *hostedKeysRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	return &models.WorkspaceEntitlement{PlanKey: "trial_plan"}, nil
}

func (r *hostedKeysRepo) GetPackageByID(_ context.Context, id string) (*models.ActionPackage, error) {
	if id == "pkg-hub" {
		return &models.ActionPackage{ID: id, PackageKey: "hub", DisplayName: "Hub", AuthConfig: []byte(`{"type":"oauth2"}`)}, nil
	}
	return &models.ActionPackage{ID: id, PackageKey: r.pkgKey, DisplayName: "Rich Api", IsTexauProvided: true, AuthConfig: []byte(r.authConfig)}, nil
}

func (r *hostedKeysRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	if id == "act-deleted" {
		return nil, data.ErrActionNotFound
	}
	pricing := r.pricing
	if id == "act-per-record" {
		pricing = `{"credits":{"basic":0,"per_record":1}}`
	}
	action, err := r.runShapesRepo.GetActionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	action.DisplayName = "Lead Search"
	action.OutputParameterSchema = []byte(`[{"name":"email","type":"string"}]`)
	action.PricingConfig = []byte(pricing)
	action.Package, err = r.GetPackageByID(ctx, *action.PackageID)
	return action, err
}

// GetTexauProviderApiKey answers for the TexAu workspace only. GetOrganizationApiKey (nopRepo)
// does not filter on isActive and isTexauProvider and must not be used to bind a TexAu key.
func (r *hostedKeysRepo) GetTexauProviderApiKey(_ context.Context, workspaceID, packageID string) (*data.OrganizationApiKey, error) {
	if r.keyErr != nil {
		return nil, r.keyErr
	}
	if workspaceID != hostedKeysTexauWS {
		return nil, gorm.ErrRecordNotFound
	}
	return &data.OrganizationApiKey{ID: "texau-" + packageID, WorkspaceID: workspaceID, PackageID: packageID}, nil
}

func (r *hostedKeysRepo) GetWorkspaceApiKeyByIDAndWorkspace(_ context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	if r.ownErr != nil {
		return nil, r.ownErr
	}
	for i := range r.ownKeys {
		if r.ownKeys[i].ID == id && workspaceID != hostedKeysTexauWS {
			return &r.ownKeys[i], nil
		}
	}
	for i := range r.texauKeys {
		if r.texauKeys[i].ID == id && workspaceID == hostedKeysTexauWS {
			return &r.texauKeys[i], nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *hostedKeysRepo) GetVerifiedRichAPIWorkspaceKeyID(context.Context, string) (string, error) {
	return "", gorm.ErrRecordNotFound
}

func (r *hostedKeysRepo) UpdateTableColumn(_ context.Context, columnID string, updates map[string]interface{}) error {
	if id, ok := updates["accountId"].(string); ok {
		r.stored[columnID] = id
	}
	return nil
}

func (r *hostedKeysRepo) CreateJobQueue(context.Context, *models.JobQueue) error {
	r.jobs++
	return nil
}

func newHostedKeysService(features edition.Features) (*service, *hostedKeysRepo) {
	svc, shapes := newRunShapesService(false, false)
	repo := &hostedKeysRepo{runShapesRepo: *shapes, pkgKey: richAPIPackageKey, authConfig: `{"type":"api_key"}`, pricing: `{"credits":{"basic":1}}`, stored: map[string]string{}}
	features.BillingEnabled = false // no quota gateway unless the test adds one
	svc.repo = repo
	svc.config.Features = features
	svc.config.TexauWorkspaceID = hostedKeysTexauWS
	svc.redisClient = &memRedisClient{data: map[string]string{}}
	return svc, repo
}

func runHostedKeys(svc *service, req *requests.RunTableRequest) error {
	r := *req
	_, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", &r)
	return err
}

func accountOf(table *models.TableInstance, columnID string) string {
	for _, c := range table.Columns {
		if c.ID == columnID && c.AccountID != nil {
			return *c.AccountID
		}
	}
	return ""
}

// A TexAu-provided column runs on TexAu's account whatever it has stored: nothing (made while
// trials had to bring a key), the customer's own old account, or a foreign or unusable one. The
// account is set for the run only.
func TestRunTable_HostedTrialRunsOnTexauAccount(t *testing.T) {
	own := models.WorkspaceApiKey{ID: "own", PackageID: "pkg-texau", IsActive: true, VerificationStatus: models.VerificationStatusVerified}
	for _, pkgKey := range []string{richAPIPackageKey, "ai-ark"} {
		for _, stored := range []string{"", "own", "other-tenant", "inactive", "not-provider"} {
			t.Run(fmt.Sprintf("%s, stored %q", pkgKey, stored), func(t *testing.T) {
				svc, repo := newHostedKeysService(edition.Defaults(edition.Hosted))
				repo.pkgKey, repo.ownKeys, repo.texauKeys = pkgKey, []models.WorkspaceApiKey{own}, unusableTexauKeys()
				if stored != "" {
					setAccount(repo.table, "after", stored)
				}
				require.NoError(t, runHostedKeys(svc, runShapeRequest(requests.JobTargetTypeColumn, nil, "after")))
				assert.Equal(t, "texau-pkg-texau", accountOf(repo.table, "after"))
				assert.Empty(t, repo.stored, "the column is not rewritten")
			})
		}
	}
}

func TestRunTable_HostedWithoutTexauKeyIsAClearError(t *testing.T) {
	req := runShapeRequest(requests.JobTargetTypeColumn, nil, "after")
	for name, setup := range map[string]func(*service, *hostedKeysRepo){
		"no key stored":      func(_ *service, r *hostedKeysRepo) { r.keyErr = gorm.ErrRecordNotFound },
		"no TexAu workspace": func(s *service, _ *hostedKeysRepo) { s.config.TexauWorkspaceID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo := newHostedKeysService(edition.Defaults(edition.Hosted))
			setup(svc, repo)
			err := runHostedKeys(svc, req)
			var domainErr *backenderr.DomainError
			require.ErrorAs(t, err, &domainErr)
			assert.Equal(t, http.StatusServiceUnavailable, domainErr.StatusCode)
			assert.Contains(t, domainErr.Message, "Rich Api")
			assert.Zero(t, repo.jobs)
		})
	}
	t.Run("database error", func(t *testing.T) {
		svc, repo := newHostedKeysService(edition.Defaults(edition.Hosted))
		repo.keyErr = errors.New("db down")
		require.ErrorIs(t, runHostedKeys(svc, req), repo.keyErr)
	})
}

// waterfallRuns are the runs of a signed-in user that reach waterfall wf without naming a provider.
func waterfallRuns() map[string]*requests.RunTableRequest {
	downstream := runShapeRequest(requests.JobTargetTypeColumn, nil, "wf")
	downstream.RunDownstream = true
	return map[string]*requests.RunTableRequest{
		"parent column": runShapeRequest(requests.JobTargetTypeColumn, nil, "wf"),
		"cell":          runShapeRequest(requests.JobTargetTypeCell, []string{"r1"}, "wf"),
		"runDownstream": downstream,
	}
}

// keyedRepo is hostedKeysRepo with a package per action ("act-x" is in "pkg-x"), so each provider
// of a waterfall can have its own TexAu key or connection.
type keyedRepo struct {
	*hostedKeysRepo
	keyErrs   map[string]error // by package; nil: TexAu has a key
	connected bool             // the workspace has a connection for pkg-hub
}

func (r *keyedRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	if id == "act-deleted" {
		return nil, data.ErrActionNotFound
	}
	pkg := strings.Replace(id, "act-", "pkg-", 1)
	return &models.ActionRegistry{ID: id, PackageID: &pkg}, nil
}

func (r *keyedRepo) GetPackageByID(_ context.Context, id string) (*models.ActionPackage, error) {
	pkg := &models.ActionPackage{ID: id, PackageKey: id, DisplayName: "Name of " + id, IsTexauProvided: true, AuthConfig: []byte(`{"type":"api_key"}`)}
	switch id {
	case "pkg-hub":
		pkg.IsTexauProvided = false
	case "pkg-open":
		pkg.IsTexauProvided, pkg.AuthConfig = false, []byte(`{"type":"none"}`)
	}
	return pkg, nil
}

func (r *keyedRepo) GetTexauProviderApiKey(_ context.Context, _, packageID string) (*data.OrganizationApiKey, error) {
	if err := r.keyErrs[packageID]; err != nil {
		return nil, err
	}
	return &data.OrganizationApiKey{ID: "texau-" + packageID, PackageID: packageID}, nil
}

func (r *keyedRepo) GetWorkspaceIntegrationConnection(_ context.Context, _, packageID string) (*models.WorkspaceApiKey, error) {
	if r.ownErr != nil {
		return nil, r.ownErr
	}
	if !r.connected || packageID != "pkg-hub" {
		return nil, nil
	}
	return &models.WorkspaceApiKey{ID: "own-hub", PackageID: packageID}, nil
}

// A waterfall run is queued as long as one provider can run, because the worker passes over the
// others. When TexAu has no key for the providers that are left, nothing could run: the run is
// refused before anything is queued.
func TestRunTable_HostedWaterfallNeedsOneProvider(t *testing.T) {
	noKey, dbDown := gorm.ErrRecordNotFound, errors.New("db down")
	for _, tc := range []struct {
		name      string
		providers [2]string // action of p1 and p2
		keyErrs   map[string]error
		connected bool
		ownErr    error
		refused   bool
		dbErr     bool
	}{
		{name: "no TexAu key for either", providers: [2]string{"act-a", "act-b"}, keyErrs: map[string]error{"pkg-a": noKey, "pkg-b": noKey}, refused: true},
		{name: "a TexAu key for the second", providers: [2]string{"act-a", "act-b"}, keyErrs: map[string]error{"pkg-a": noKey}},
		{name: "an integration with a connection", providers: [2]string{"act-hub", "act-b"}, keyErrs: map[string]error{"pkg-b": noKey}, connected: true},
		{name: "an integration without a connection", providers: [2]string{"act-hub", "act-b"}, keyErrs: map[string]error{"pkg-b": noKey}, refused: true},
		{name: "a provider that needs no account", providers: [2]string{"act-open", "act-b"}, keyErrs: map[string]error{"pkg-b": noKey}},
		{name: "a deleted action", providers: [2]string{"act-deleted", "act-b"}, keyErrs: map[string]error{"pkg-b": noKey}, refused: true},
		{name: "a failed lookup and a TexAu key", providers: [2]string{"act-a", "act-b"}, keyErrs: map[string]error{"pkg-a": dbDown}},
		{name: "a failed lookup and no TexAu key", providers: [2]string{"act-a", "act-b"}, keyErrs: map[string]error{"pkg-a": dbDown, "pkg-b": noKey}, dbErr: true},
	} {
		for run, req := range waterfallRuns() {
			for _, inConfig := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, %s, action in config %t", tc.name, run, inConfig), func(t *testing.T) {
					svc, base := newHostedKeysService(edition.Defaults(edition.Hosted))
					base.table = waterfallHubTable()
					for i := range base.table.Columns {
						c := &base.table.Columns[i]
						var action string
						switch c.ID {
						case "p1":
							action = tc.providers[0]
						case "p2":
							action = tc.providers[1]
						default:
							continue
						}
						if c.ActionID = &action; inConfig {
							c.ActionID, c.ProcessorConfig = nil, []byte(`{"action_id":"`+action+`"}`)
						} else if action == "act-deleted" {
							t.Skip("a column with a deleted action fails the account check already")
						}
					}
					svc.repo = &keyedRepo{hostedKeysRepo: base, keyErrs: tc.keyErrs, connected: tc.connected}

					err := runHostedKeys(svc, req)
					switch {
					case tc.refused:
						var domainErr *backenderr.DomainError
						require.ErrorAs(t, err, &domainErr)
						assert.Equal(t, http.StatusServiceUnavailable, domainErr.StatusCode)
						assert.Equal(t, "Name of pkg-b is not available right now. Contact TexAu support.", strings.Replace(domainErr.Message, "pkg-a", "pkg-b", 1))
					case tc.dbErr:
						require.ErrorIs(t, err, dbDown)
					default:
						require.NoError(t, err)
						assert.NotZero(t, base.jobs)
						return
					}
					assert.Zero(t, base.jobs, "nothing queued")
				})
			}
		}
	}
}

// Self-host keeps the fall-through: its providers are checked by the worker.
func TestRunTable_SelfHostedWaterfallIsNotRefused(t *testing.T) {
	for run, req := range waterfallRuns() {
		t.Run(run, func(t *testing.T) {
			svc, base := newHostedKeysService(edition.Defaults(edition.OSS))
			base.table = waterfallHubTable()
			svc.repo = &keyedRepo{hostedKeysRepo: base, keyErrs: map[string]error{"pkg-ai": gorm.ErrRecordNotFound}}
			require.NoError(t, runHostedKeys(svc, req))
			assert.NotZero(t, base.jobs)
		})
	}
}

// A provider passed over because of a database error is in the log.
func TestRunTable_WaterfallKeyLookupErrorIsLogged(t *testing.T) {
	for run, req := range waterfallRuns() {
		t.Run(run, func(t *testing.T) {
			svc, base := newHostedKeysService(edition.Defaults(edition.Hosted))
			base.table = waterfallHubTable()
			logger := logrus.New()
			logger.SetOutput(io.Discard)
			hook := logtest.NewLocal(logger)
			svc.logger = &clients.Logger{Logger: logger}
			dbDown := errors.New("db down")
			svc.repo = &keyedRepo{hostedKeysRepo: base, keyErrs: map[string]error{"pkg-a": dbDown}}
			failing := "act-a"
			base.table.Columns[1].ActionID = &failing
			require.NoError(t, runHostedKeys(svc, req))
			logged := 0
			for _, entry := range hook.AllEntries() {
				if err, ok := entry.Data[logrus.ErrorKey].(error); ok && errors.Is(err, dbDown) {
					assert.Equal(t, "p1", entry.Data["column_id"])
					logged++
				}
			}
			assert.NotZero(t, logged)
		})
	}
}

// A failed lookup must not make a customer's own CRM or email account count as foreign.
func TestRunTable_AccountLookupErrorKeepsTheAccount(t *testing.T) {
	for _, e := range []edition.Edition{edition.Hosted, edition.OSS} {
		svc, repo := newHostedKeysService(edition.Defaults(e))
		repo.table, repo.ownErr = waterfallHubTable(), errors.New("db down")
		setAccount(repo.table, "p1", "own-crm")
		require.ErrorIs(t, runHostedKeys(svc, runShapeRequest(requests.JobTargetTypeColumn, nil, "p1")), repo.ownErr)
		assert.Equal(t, "own-crm", accountOf(repo.table, "p1"))
		assert.Empty(t, repo.stored)
		assert.Zero(t, repo.jobs)
	}
}

// Self-hosted is unchanged: no TexAu account, and the RichAPI key is still required.
func TestRunTable_SelfHostedNeverBindsTexauAccount(t *testing.T) {
	svc, repo := newHostedKeysService(edition.Defaults(edition.OSS))
	err := runHostedKeys(svc, runShapeRequest(requests.JobTargetTypeColumn, nil, "after"))
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backenderr.CodeRichAPINotConnected, domainErr.Code)
	assert.Empty(t, repo.stored)
}

type emptyQuota struct{ interfaces.QuotaService }

func (emptyQuota) GetRemainingCredits(context.Context, string, string, string) (int, error) {
	return 0, nil
}

func TestRunTable_HostedTrialWithoutCreditsIsRefused(t *testing.T) {
	svc, repo := newHostedKeysService(edition.Defaults(edition.Hosted))
	svc.config.Features.BillingEnabled = true
	svc.gateway = &gateway.Gateway{QuotaService: emptyQuota{}}

	err := runHostedKeys(svc, runShapeRequest(requests.JobTargetTypeColumn, nil, "after"))

	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backenderr.CodeInsufficientCredits, domainErr.Code)
	assert.Equal(t, 1, repo.jobs, "only the refused run's record")
}

func setAccount(table *models.TableInstance, columnID, accountID string) {
	for i := range table.Columns {
		if table.Columns[i].ID == columnID {
			table.Columns[i].AccountID = &accountID
		}
	}
}

const perRecordRefusal = "Lead Search is priced per record and cannot be used in a waterfall. Add it as its own column."

func requirePerRecordRefusal(t *testing.T, err error) {
	t.Helper()
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backenderr.CodeValidationFailed, domainErr.Code)
	assert.Equal(t, perRecordRefusal, domainErr.Message)
}

// A waterfall charges nothing for a provider priced per record, so a group that already has one
// may not run, whatever the balance. Where credits are not charged the rule does not apply.
func TestRunTable_PerRecordWaterfallProviderIsRefused(t *testing.T) {
	newService := func(billing bool) (*service, *hostedKeysRepo) {
		svc, repo := newHostedKeysService(edition.Defaults(edition.Hosted))
		repo.table = waterfallHubTable()
		setAccount(repo.table, "p1", "own")
		repo.ownKeys = []models.WorkspaceApiKey{{ID: "own"}}
		repo.pricing = `{"credits":{"basic":0,"per_record":1}}`
		svc.config.Features.BillingEnabled = billing
		if billing {
			svc.gateway = &gateway.Gateway{QuotaService: emptyQuota{}}
		}
		return svc, repo
	}
	for name, req := range map[string]*requests.RunTableRequest{
		"column":          runShapeRequest(requests.JobTargetTypeColumn, nil, "wf"),
		"cell":            runShapeRequest(requests.JobTargetTypeCell, []string{"r1"}, "wf"),
		"provider":        runShapeRequest(requests.JobTargetTypeColumn, nil, "p2"),
		"provider cell":   runShapeRequest(requests.JobTargetTypeCell, []string{"r1"}, "p2"),
		"several columns": runShapeRequest(requests.JobTargetTypeColumn, nil, "wf", "en"),
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo := newService(true)
			requirePerRecordRefusal(t, runHostedKeys(svc, req))
			assert.Zero(t, repo.jobs, "nothing queued")
			assert.Empty(t, repo.stored, "nothing written")

			svc, _ = newService(false)
			require.NoError(t, runHostedKeys(svc, req), "billing off")
		})
	}
	// The workflow service reads processorConfig.action_id when the column has no action.
	t.Run("action only in the config", func(t *testing.T) {
		for _, tc := range []struct {
			actionID string
			refused  bool
		}{{"act-ai", true}, {"act-deleted", false}} {
			svc, repo := newService(true)
			for i := range repo.table.Columns {
				if c := &repo.table.Columns[i]; isWaterfallProviderColumn(c) {
					c.ActionID = nil
					c.ProcessorConfig = []byte(`{"action_id":"` + tc.actionID + `"}`)
				}
			}
			req := runShapeRequest(requests.JobTargetTypeColumn, nil, "wf")
			_, _, _, err := svc.leaveOutPerRecordWaterfalls(context.Background(), req, repo.table, svc.planRun(req, repo.table, []string{"wf"}), []string{"wf"})
			if tc.refused {
				requirePerRecordRefusal(t, err)
			} else {
				require.NoError(t, err, "a deleted action fails its provider, not the run")
			}
		}
	})
	t.Run("as its own column it is charged, not refused", func(t *testing.T) {
		svc, repo := newService(true)
		repo.pricing = `{"credits":{"basic":1,"per_record":1}}`
		err := runHostedKeys(svc, runShapeRequest(requests.JobTargetTypeColumn, nil, "en"))
		var domainErr *backenderr.DomainError
		require.ErrorAs(t, err, &domainErr)
		assert.Equal(t, backenderr.CodeInsufficientCredits, domainErr.Code)
	})
}

// creditQuota has credits and adds up what the run reserves, in milicredits.
type creditQuota struct {
	interfaces.QuotaService
	reserved *int
	cells    *int
}

func (creditQuota) GetRemainingCredits(context.Context, string, string, string) (int, error) {
	return 1_000_000, nil
}

func (q creditQuota) TrackQuotaInitiate(_ context.Context, _, _, _, _ string, delta int, _ string, totalCells int) (*interfaces.ReserveDecision, error) {
	*q.reserved += delta
	*q.cells += totalCells
	return &interfaces.ReserveDecision{Allowed: true}, nil
}

// perRecordWaterfallTable: src (static) | start | p1, p2, wf (p2 is priced per record; p1 reads
// start) | en (reads start) | tail (reads wf only).
func perRecordWaterfallTable() *models.TableInstance {
	table := waterfallHubTable()
	perRecord, enrich := "act-per-record", "act-ai"
	reads := func(id string) []byte {
		return []byte(`{"input_mapping":{"q":"{{` + id + `}}"},"run_settings":{"auto_trigger":true}}`)
	}
	for i := range table.Columns {
		c := &table.Columns[i]
		c.ColumnOrder += 10
		switch c.ID {
		case "src":
			c.ColumnOrder = 0
		case "p1":
			c.ProcessorConfig = reads("start")
		case "p2":
			c.ActionID = &perRecord
		case "wf":
			c.WaterfallGroup.CreditCostEstimate = 50_000
			c.DerivedConfig = []byte(`{"formula":"COALESCE({{p1}}, {{p2}})","run_settings":{"auto_trigger":true}}`)
		case "en":
			c.ProcessorConfig = reads("start")
		}
	}
	start := models.TableColumn{ID: "start", ColumnType: "processor", DisplayName: "Start", ActionID: &enrich, ColumnOrder: 1, ProcessorConfig: []byte(`{}`)}
	tail := models.TableColumn{ID: "tail", ColumnType: "processor", DisplayName: "Tail", ActionID: &enrich, ColumnOrder: 20, ProcessorConfig: reads("wf")}
	columns := append([]models.TableColumn{table.Columns[0], start}, table.Columns[1:]...)
	table.Columns = append(columns, tail)
	return table
}

// A run that only includes such a waterfall leaves it out and runs the rest. The payload names the
// columns, because the workflow service would run them and charge nothing.
func TestRunTable_PerRecordWaterfallIsLeftOut(t *testing.T) {
	newService := func() (*service, *hostedKeysRepo, creditQuota) {
		svc, repo := newHostedKeysService(edition.Defaults(edition.Hosted))
		repo.table = perRecordWaterfallTable()
		svc.config.Features.BillingEnabled = true
		quota := creditQuota{reserved: new(int), cells: new(int)}
		svc.gateway = &gateway.Gateway{QuotaService: quota}
		return svc, repo, quota
	}
	schedule := "schedule-1"
	scheduled := runShapeRequest(requests.JobTargetTypeTable, nil)
	scheduled.ScheduledJobID = &schedule
	webhook := runShapeRequest(requests.JobTargetTypeRow, []string{"r1"})
	webhook.JobType, webhook.IsWebhookTrigger = "webhook", true
	downstream := runShapeRequest(requests.JobTargetTypeColumn, []string{"r1"}, "start")
	downstream.RunDownstream = true
	cellEdit := runShapeRequest(requests.JobTargetTypeColumn, []string{"r1"}, "start")
	cellEdit.RunDownstream, cellEdit.JobType = true, "auto_trigger"

	waterfall := []string{"p1", "p2", "wf"}
	for name, tc := range map[string]struct {
		req     *requests.RunTableRequest
		skipped []string
		credits int // reserved, in credits: 1 a row for each of the columns that run
	}{
		"table":     {runShapeRequest(requests.JobTargetTypeTable, nil), waterfall, 2 * 3},
		"row":       {runShapeRequest(requests.JobTargetTypeRow, []string{"r1"}), waterfall, 3},
		"scheduled": {scheduled, waterfall, 2 * 3},
		"webhook":   {webhook, waterfall, 3},
		// tail is reached only through the waterfall, so nothing changed for it.
		"downstream": {downstream, append(waterfall[:3:3], "tail"), 2},
		"cell edit":  {cellEdit, append(waterfall[:3:3], "tail"), 2},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, quota := newService()
			require.NoError(t, runHostedKeys(svc, tc.req))
			payload := svc.eventProducer.(*stubEventProducer).LastPayload()
			require.NotNil(t, payload)
			assert.Equal(t, tc.skipped, payload.SkipColumnIDs)
			assert.Equal(t, tc.credits*milicreditsPerCredit, *quota.reserved)
			if tc.req.TargetType != requests.JobTargetTypeColumn {
				assert.Equal(t, tc.credits, *quota.cells, "one cell for each credit")
			}
		})
	}
	t.Run("estimate", func(t *testing.T) {
		svc, _, _ := newService()
		got, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{})
		require.NoError(t, err)
		assert.InDelta(t, 2*3, got.Credits, 1e-9)
	})
	t.Run("nothing left to run", func(t *testing.T) {
		svc, repo, _ := newService()
		repo.table.Columns = slices.DeleteFunc(repo.table.Columns, func(c models.TableColumn) bool {
			return c.ID == "start" || c.ID == "en" || c.ID == "tail"
		})
		requirePerRecordRefusal(t, runHostedKeys(svc, runShapeRequest(requests.JobTargetTypeTable, nil)))
		assert.Zero(t, repo.jobs, "nothing queued")
	})
	t.Run("a waterfall without such a provider runs", func(t *testing.T) {
		svc, repo, _ := newService()
		plain := "act-ai"
		for i := range repo.table.Columns {
			if repo.table.Columns[i].ActionID != nil {
				repo.table.Columns[i].ActionID = &plain
			}
		}
		require.NoError(t, runHostedKeys(svc, runShapeRequest(requests.JobTargetTypeTable, nil)))
		assert.Empty(t, svc.eventProducer.(*stubEventProducer).LastPayload().SkipColumnIDs)
	})
}

// hostedCreateRepo serves column and waterfall creation on a hosted workspace.
type hostedCreateRepo struct {
	*hostedKeysRepo
	group   *models.WaterfallGroup
	columns []*models.TableColumn
}

func (r *hostedCreateRepo) GetTableByID(context.Context, string, string) (*models.TableInstance, error) {
	return r.table, nil
}

func (r *hostedCreateRepo) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *hostedCreateRepo) CreateWaterfallGroup(_ context.Context, g *models.WaterfallGroup) error {
	g.ID = "wg-new"
	r.group = g
	return nil
}

func (r *hostedCreateRepo) GetWaterfallGroupByID(context.Context, string) (*models.WaterfallGroup, error) {
	tableID := r.table.ID
	return &models.WaterfallGroup{ID: "wg-1", TableInstanceID: &tableID}, nil
}

func (r *hostedCreateRepo) GetColumnsByWaterfallGroupID(context.Context, string, string) ([]models.TableColumn, error) {
	return nil, nil
}

func (r *hostedCreateRepo) CreateTableColumn(_ context.Context, c *models.TableColumn) error {
	r.columns = append(r.columns, c)
	return nil
}

func (r *hostedCreateRepo) GetColumnByTableIDAndColumnID(_ context.Context, _, id string) (*models.TableColumn, error) {
	for i := range r.table.Columns {
		if r.table.Columns[i].ID == id {
			return &r.table.Columns[i], nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *hostedCreateRepo) GetColumnByID(_ context.Context, id string) (*models.TableColumn, error) {
	for _, c := range r.columns {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *hostedCreateRepo) GetWaterfallTemplate(context.Context, string) (*data.WaterfallTemplate, error) {
	return buildMinimalWaterfallTemplate("act-ai"), nil
}

func newHostedCreateService() (*service, *hostedCreateRepo) {
	svc, keys := newHostedKeysService(edition.Defaults(edition.Hosted))
	keys.pkgKey = "ai-ark"
	keys.table = waterfallHubTable()
	repo := &hostedCreateRepo{hostedKeysRepo: keys}
	svc.repo = repo
	svc.config.Features.BillingEnabled = true
	return svc, repo
}

func hostedSequence(accountID *string) []requests.WaterfallActionSequence {
	return []requests.WaterfallActionSequence{{ActionID: "act-ai", ActionOutKey: "email", AttributeType: "text", SequenceOrder: 1, AccountID: accountID}}
}

// hostedCreateWays is every service call that binds an account or adds a waterfall provider.
// Each returns the account of the column it made.
var hostedCreateWays = map[string]func(*service, *hostedCreateRepo, *string) (string, error){
	"waterfall create": func(s *service, r *hostedCreateRepo, acct *string) (string, error) {
		_, err := s.CreateWaterfallGroup(context.Background(), "t1", "ws1", &requests.CreateWaterfallGroupRequest{Name: "W", WaterFallActionSequences: hostedSequence(acct)})
		return firstAccount(r.columns), err
	},
	"waterfall update": func(s *service, r *hostedCreateRepo, acct *string) (string, error) {
		_, err := s.UpdateWaterfallGroup(context.Background(), "t1", "ws1", "wg-1", &requests.UpdateWaterfallGroupRequest{WaterFallActionSequences: hostedSequence(acct)})
		return firstAccount(r.columns), err
	},
	"waterfall template": func(s *service, r *hostedCreateRepo, acct *string) (string, error) {
		id := "tmpl-1"
		_, cols, _, _, _, err := s.createWaterfallColumnsFromTemplate(context.Background(), "t1", "ws1", "par", &requests.CreateColumnRequest{
			DisplayName: "W", ColumnType: "processor", DataType: "text", WaterfallTemplateID: &id, AccountID: acct, ProcessorConfig: map[string]interface{}{},
		}, r.table)
		if len(cols) == 0 || cols[0].AccountID == nil {
			return "", err
		}
		return *cols[0].AccountID, err
	},
	"single column": func(s *service, r *hostedCreateRepo, acct *string) (string, error) {
		id := "act-ai"
		_, err := s.CreateTableColumn(context.Background(), "t1", "ws1", &requests.CreateColumnRequest{
			DisplayName: "Email", ColumnType: "processor", DataType: "text", ActionID: &id, AccountID: acct,
			ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"company": "acme"}, "output_mapping": map[string]interface{}{"email": true}},
		})
		return firstAccount(r.columns), err
	},
}

func firstAccount(columns []*models.TableColumn) string {
	for _, c := range columns {
		if c.AccountID != nil {
			return *c.AccountID
		}
	}
	return ""
}

func TestHostedCreateUsesTexauAccount(t *testing.T) {
	for name, create := range hostedCreateWays {
		t.Run(name, func(t *testing.T) {
			svc, repo := newHostedCreateService()
			repo.ownKeys = []models.WorkspaceApiKey{{ID: "own", PackageID: "pkg-texau", IsActive: true, VerificationStatus: models.VerificationStatusVerified}}
			got, err := create(svc, repo, nil)
			require.NoError(t, err)
			assert.Equal(t, "texau-pkg-texau", got)

			svc, repo = newHostedCreateService()
			repo.keyErr = gorm.ErrRecordNotFound
			_, err = create(svc, repo, nil)
			var domainErr *backenderr.DomainError
			require.ErrorAs(t, err, &domainErr)
			assert.Equal(t, http.StatusServiceUnavailable, domainErr.StatusCode)

			if name == "waterfall template" {
				return // CreateTableColumn checks the chosen account before it gets here.
			}
			svc, repo = newHostedCreateService()
			repo.ownErr = errors.New("db down")
			chosen := "own"
			_, err = create(svc, repo, &chosen)
			require.ErrorIs(t, err, repo.ownErr, "a database error is not a refused account")
		})
	}
}

func TestPerRecordActionCannotBeAddedToAWaterfall(t *testing.T) {
	const perRecord = `{"credits":{"basic":0,"per_record":1}}`
	group, parent, action := "wg-1", "wf", "act-ai"
	ways := map[string]func(*service, *hostedCreateRepo) error{
		"column linked to a group": func(s *service, _ *hostedCreateRepo) error {
			_, err := s.CreateTableColumn(context.Background(), "t1", "ws1", &requests.CreateColumnRequest{
				DisplayName: "P", ColumnType: "processor", DataType: "text", ActionID: &action, WaterfallGroupID: &group, ParentColumnID: &parent,
			})
			return err
		},
		"action of a provider changed": func(s *service, _ *hostedCreateRepo) error {
			_, err := s.UpdateTableColumn(context.Background(), "t1", "ws1", "p1", &requests.UpdateColumnRequest{ActionID: &action})
			return err
		},
		"column moved into a group": func(s *service, _ *hostedCreateRepo) error {
			_, err := s.UpdateTableColumn(context.Background(), "t1", "ws1", "en", &requests.UpdateColumnRequest{WaterfallGroupID: &group, ParentColumnID: &parent})
			return err
		},
	}
	for _, name := range []string{"waterfall create", "waterfall update", "waterfall template"} {
		create := hostedCreateWays[name]
		ways[name] = func(s *service, r *hostedCreateRepo) error {
			_, err := create(s, r, nil)
			return err
		}
	}
	for name, add := range ways {
		t.Run(name, func(t *testing.T) {
			svc, repo := newHostedCreateService()
			repo.pricing = perRecord
			requirePerRecordRefusal(t, add(svc, repo))
			assert.Empty(t, repo.columns)
			assert.Nil(t, repo.group)
		})
	}
	for _, name := range []string{"waterfall create", "waterfall update", "waterfall template"} {
		t.Run(name+", billing off", func(t *testing.T) {
			svc, repo := newHostedCreateService()
			repo.pricing = perRecord
			svc.config.Features.BillingEnabled = false
			_, err := hostedCreateWays[name](svc, repo, nil)
			require.NoError(t, err)
		})
	}
}

// unusableTexauKeys are rows of the TexAu workspace that the workflow service refuses.
func unusableTexauKeys() []models.WorkspaceApiKey {
	return []models.WorkspaceApiKey{
		{ID: "inactive", PackageID: "pkg-texau", IsActive: false, IsTexauProvider: true},
		{ID: "not-provider", PackageID: "pkg-texau", IsActive: true, IsTexauProvider: false},
	}
}

func TestClientSentUnusableTexauAccountIsRefused(t *testing.T) {
	for _, key := range unusableTexauKeys() {
		account := key.ID
		t.Run(account+", column PATCH", func(t *testing.T) {
			svc, repo := newHostedCreateService()
			repo.texauKeys = unusableTexauKeys()
			_, err := svc.UpdateTableColumn(context.Background(), "t1", "ws1", "en", &requests.UpdateColumnRequest{AccountID: &account})
			requireAccountRejected(t, err)
			assert.Empty(t, repo.stored)
		})
		t.Run(account+", waterfall create", func(t *testing.T) {
			svc, repo := newHostedCreateService()
			repo.texauKeys = unusableTexauKeys()
			_, err := hostedCreateWays["waterfall create"](svc, repo, &account)
			requireAccountRejected(t, err)
			assert.Nil(t, repo.group)
		})
	}
}

// Hosted runs RichAPI on TexAu's key although the package is not marked TexAu-provided, so the
// key the run binds must also pass the workspace check.
func TestTexauRichAPIKeyIsUsableOnHosted(t *testing.T) {
	svc, repo := newHostedKeysService(edition.Defaults(edition.Hosted))
	repo.texauKeys = []models.WorkspaceApiKey{{ID: "texau-rich", PackageID: "pkg-rich", IsActive: true, IsTexauProvider: true,
		Package: &models.ActionPackage{PackageKey: richAPIPackageKey}}}

	usable, err := svc.accountUsableInWorkspace(context.Background(), "ws1", "texau-rich")
	require.NoError(t, err)
	assert.True(t, usable)
}
