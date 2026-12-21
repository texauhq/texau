package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

type memRedisClient struct {
	mu   sync.Mutex
	data map[string]string
}

func (r *memRedisClient) Get(ctx context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.data[key]; ok {
		return v, nil
	}
	return "", nil
}

func (r *memRedisClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[key] = value
	return nil
}

func (r *memRedisClient) SetNX(ctx context.Context, key string, value string, expiration time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.data[key]; ok {
		return false, nil
	}
	r.data[key] = value
	return true, nil
}

func (r *memRedisClient) Del(ctx context.Context, keys ...string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, key := range keys {
		delete(r.data, key)
	}
	return nil
}
func (r *memRedisClient) GetDel(ctx context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.data[key]
	delete(r.data, key)
	return v, nil
}

func (r *memRedisClient) Exists(ctx context.Context, keys ...string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for _, key := range keys {
		if _, ok := r.data[key]; ok {
			n++
		}
	}
	return n, nil
}
func (r *memRedisClient) Publish(ctx context.Context, channel string, message string) error {
	return nil
}
func (r *memRedisClient) Close() error { return nil }
func (r *memRedisClient) GetRawClient() *redis.Client {
	return nil
}
func (r *memRedisClient) DeleteByPattern(ctx context.Context, pattern string) error { return nil }

func (r *memRedisClient) IncrExpire(ctx context.Context, key string, expiration time.Duration) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data == nil {
		r.data = map[string]string{}
	}
	n, _ := strconv.Atoi(r.data[key])
	n++
	r.data[key] = strconv.Itoa(n)
	return int64(n), nil
}

func newTableRunCreditTestService(redisData map[string]string) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{
		logger:      logger,
		redisClient: &memRedisClient{data: redisData},
	}
}

type actionPricingRepo struct {
	nopRepo
	actions map[string]*models.ActionRegistry
}

func (r *actionPricingRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	return r.actions[id], nil
}

func newTableRunCreditTestServiceWithActions(actions map[string]*models.ActionRegistry) *service {
	s := newTableRunCreditTestService(map[string]string{})
	s.repo = &actionPricingRepo{actions: actions}
	return s
}

type actionCreditEstimateRepo struct {
	nopRepo
	actions      map[string]*models.ActionRegistry
	table        *models.TableInstance
	tableUpdates map[string]interface{}
}

func (r *actionCreditEstimateRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	return r.actions[id], nil
}

func (r *actionCreditEstimateRepo) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return r.table, nil
}

func (r *actionCreditEstimateRepo) UpdateTable(ctx context.Context, id string, workspaceID string, updates map[string]interface{}) error {
	r.tableUpdates = updates
	if v, ok := updates["creditCostEstimate"].(int); ok {
		r.table.CreditCostEstimate = v
	}
	return nil
}

func newActionCreditEstimateTestService(repo *actionCreditEstimateRepo) *service {
	s := newTableRunCreditTestService(map[string]string{})
	s.repo = repo
	return s
}

func buildActionForCreditTest(t *testing.T, pricingConfig, actionLabels, actionConfig string) *models.ActionRegistry {
	t.Helper()
	action := &models.ActionRegistry{}
	if pricingConfig != "" {
		action.PricingConfig = models.JSONBRaw(json.RawMessage(pricingConfig))
	}
	if actionLabels != "" {
		action.ActionLabels = models.JSONBRaw(json.RawMessage(actionLabels))
	}
	if actionConfig != "" {
		action.ActionConfig = models.JSONBRaw(json.RawMessage(actionConfig))
	}
	return action
}

func TestCalculateCreditsForColumns_WaterfallSingleGroupChargedOnce(t *testing.T) {
	s := newTableRunCreditTestService(map[string]string{
		"action:act-provider:credits": "3000",
	})

	groupID := "wg-1"
	group := &models.WaterfallGroup{
		ID:                 groupID,
		CreditCostEstimate: 5000,
	}

	table := &models.TableInstance{
		Columns: []models.TableColumn{
			{
				ID:               "provider-1",
				ColumnType:       "processor",
				ActionID:         strPtr("act-provider"),
				WaterfallGroupID: &groupID,
				WaterfallGroup:   group,
			},
			{
				ID:               "parent-1",
				ColumnType:       "derived",
				WaterfallGroupID: &groupID,
				WaterfallGroup:   group,
			},
		},
	}

	got, err := s.calculateCreditsForColumns(context.Background(), table, 2, nil)
	if err != nil {
		t.Fatalf("calculateCreditsForColumns returned error: %v", err)
	}
	want := 10000 // 5000 per row x 2 rows, charged once for the group
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateCreditsForColumns_RunDownstreamWaterfallChargedOnce(t *testing.T) {
	s := newTableRunCreditTestService(map[string]string{
		"action:act-provider:credits": "3000",
	})

	groupID := "wg-1"
	group := &models.WaterfallGroup{
		ID:                 groupID,
		CreditCostEstimate: 5000,
	}

	table := &models.TableInstance{
		Columns: []models.TableColumn{
			{
				ID:         "static-before",
				ColumnType: "static",
			},
			{
				ID:               "provider-1",
				ColumnType:       "processor",
				ActionID:         strPtr("act-provider"),
				WaterfallGroupID: &groupID,
				WaterfallGroup:   group,
			},
			{
				ID:               "parent-1",
				ColumnType:       "derived",
				WaterfallGroupID: &groupID,
				WaterfallGroup:   group,
			},
			{
				ID:         "outgoing-1",
				ColumnType: "out",
				OutConfig: map[string]interface{}{
					"type":     "OUTGOING",
					"isActive": true,
				},
			},
		},
	}

	got, err := s.calculateCreditsForColumns(context.Background(), table, 1, []string{"provider-1", "parent-1", "outgoing-1"})
	if err != nil {
		t.Fatalf("calculateCreditsForColumns returned error: %v", err)
	}
	want := 6000 // 5000 waterfall group once + 1000 outgoing webhook
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateCreditsForColumns_MultipleWaterfallGroupsEachOnce(t *testing.T) {
	s := newTableRunCreditTestService(map[string]string{
		"action:act-provider-a:credits": "2000",
		"action:act-provider-b:credits": "1000",
	})

	groupAID := "wg-a"
	groupBID := "wg-b"
	groupA := &models.WaterfallGroup{
		ID:                 groupAID,
		CreditCostEstimate: 4000,
	}
	groupB := &models.WaterfallGroup{
		ID:                 groupBID,
		CreditCostEstimate: 7000,
	}

	table := &models.TableInstance{
		Columns: []models.TableColumn{
			{
				ID:               "provider-a",
				ColumnType:       "processor",
				ActionID:         strPtr("act-provider-a"),
				WaterfallGroupID: &groupAID,
				WaterfallGroup:   groupA,
			},
			{
				ID:               "parent-a",
				ColumnType:       "derived",
				WaterfallGroupID: &groupAID,
				WaterfallGroup:   groupA,
			},
			{
				ID:               "provider-b",
				ColumnType:       "processor",
				ActionID:         strPtr("act-provider-b"),
				WaterfallGroupID: &groupBID,
				WaterfallGroup:   groupB,
			},
			{
				ID:               "parent-b",
				ColumnType:       "derived",
				WaterfallGroupID: &groupBID,
				WaterfallGroup:   groupB,
			},
		},
	}

	got, err := s.calculateCreditsForColumns(context.Background(), table, 1, nil)
	if err != nil {
		t.Fatalf("calculateCreditsForColumns returned error: %v", err)
	}
	want := 11000 // 4000 + 7000 (once per group)
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateProcessorActionCredits_MultiOutputPerRecordTakesPrecedence(t *testing.T) {
	actionID := "act-multi-basic"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"basic":2,"per_record":1}}`,
			`{"isProcessorMultiOutput":true}`,
			`{"pagination":{"max_count":10}}`,
		),
	})

	got, err := s.calculateProcessorActionCredits(context.Background(), "workspace-1", "col-1", actionID, 3)
	if err != nil {
		t.Fatalf("calculateProcessorActionCredits returned error: %v", err)
	}
	want := 30000 // per_record 1 credit x max_count 10 x 3 rows
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateProcessorActionCredits_MultiOutputPerRecordUsesMaxCount(t *testing.T) {
	actionID := "act-multi-per-record"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"per_record":0.5}}`,
			`{"isProcessorMultiOutput":true}`,
			`{"pagination":{"max_count":4}}`,
		),
	})

	got, err := s.calculateProcessorActionCredits(context.Background(), "workspace-1", "col-1", actionID, 3)
	if err != nil {
		t.Fatalf("calculateProcessorActionCredits returned error: %v", err)
	}
	want := 6000 // 0.5 credits x max_count 4 x 3 rows
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateProcessorActionCredits_MultiOutputPerRecordRequiresMaxCount(t *testing.T) {
	actionID := "act-multi-missing-max"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"per_record":1}}`,
			`{"isProcessorMultiOutput":true}`,
			`{}`,
		),
	})

	_, err := s.calculateProcessorActionCredits(context.Background(), "workspace-1", "col-1", actionID, 1)
	if err == nil {
		t.Fatal("expected error for per_record processor action without pagination.max_count")
	}
}

func TestCalculateProcessorActionCredits_NonMultiOutputUsesBasic(t *testing.T) {
	actionID := "act-basic"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"basic":1}}`,
			`{"isProcessorMultiOutput":false}`,
			`{"pagination":{"max_count":10}}`,
		),
	})

	got, err := s.calculateProcessorActionCredits(context.Background(), "workspace-1", "col-1", actionID, 2)
	if err != nil {
		t.Fatalf("calculateProcessorActionCredits returned error: %v", err)
	}
	want := 2000 // basic 1 credit x 2 rows
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateActionColumnCreditEstimate_ProcessorMultiOutputPerRecordTakesPrecedence(t *testing.T) {
	actionID := "act-create-multi-basic"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"basic":2,"per_record":1}}`,
			`{"isProcessorMultiOutput":true}`,
			`{"pagination":{"max_count":10}}`,
		),
	})

	got, err := s.calculateActionColumnCreditEstimate(context.Background(), "", "processor", actionID, nil)
	if err != nil {
		t.Fatalf("calculateActionColumnCreditEstimate returned error: %v", err)
	}
	want := 10000 // per_record 1 credit x max_count 10
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateActionColumnCreditEstimate_DatasourcePerRecordUsesMaxCount(t *testing.T) {
	actionID := "act-create-datasource-per-record"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"per_record":0.5}}`,
			`{}`,
			`{"pagination":{"max_count":4}}`,
		),
	})

	got, err := s.calculateActionColumnCreditEstimate(context.Background(), "", "datasource", actionID, nil)
	if err != nil {
		t.Fatalf("calculateActionColumnCreditEstimate returned error: %v", err)
	}
	want := 2000 // 0.5 credits x max_count 4
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateActionColumnCreditEstimate_NonMultiOutputProcessorUsesBasic(t *testing.T) {
	actionID := "act-create-basic"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"basic":2,"per_record":1}}`,
			`{"isProcessorMultiOutput":false}`,
			`{"pagination":{"max_count":10}}`,
		),
	})

	got, err := s.calculateActionColumnCreditEstimate(context.Background(), "", "processor", actionID, nil)
	if err != nil {
		t.Fatalf("calculateActionColumnCreditEstimate returned error: %v", err)
	}
	want := 2000 // basic 2 credits
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateActionColumnCreditEstimate_DatasourceBasicFallback(t *testing.T) {
	actionID := "act-create-datasource-basic"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"basic":3}}`,
			`{}`,
			`{}`,
		),
	})

	got, err := s.calculateActionColumnCreditEstimate(context.Background(), "", "datasource", actionID, nil)
	if err != nil {
		t.Fatalf("calculateActionColumnCreditEstimate returned error: %v", err)
	}
	want := 3000 // basic 3 credits
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestCalculateActionColumnCreditEstimate_PerRecordRequiresMaxCount(t *testing.T) {
	actionID := "act-create-missing-max"
	s := newTableRunCreditTestServiceWithActions(map[string]*models.ActionRegistry{
		actionID: buildActionForCreditTest(t,
			`{"credits":{"per_record":1}}`,
			`{"isProcessorMultiOutput":true}`,
			`{}`,
		),
	})

	_, err := s.calculateActionColumnCreditEstimate(context.Background(), "", "processor", actionID, nil)
	if err == nil {
		t.Fatal("expected error for per_record action without pagination.max_count")
	}
}

func TestDecrementCreditCostForColumn_DatasourcePerRecordUsesMaxCount(t *testing.T) {
	actionID := "act-delete-datasource-per-record"
	repo := &actionCreditEstimateRepo{
		actions: map[string]*models.ActionRegistry{
			actionID: buildActionForCreditTest(t,
				`{"credits":{"per_record":0.5}}`,
				`{}`,
				`{"pagination":{"max_count":4}}`,
			),
		},
		table: &models.TableInstance{
			CreditCostEstimate: 7000,
		},
	}
	s := newActionCreditEstimateTestService(repo)

	s.decrementCreditCostForColumn(context.Background(), "workspace-1", "table-1", &models.TableColumn{
		ColumnType: "datasource",
		ActionID:   strPtr(actionID),
	})

	got, ok := repo.tableUpdates["creditCostEstimate"].(int)
	if !ok {
		t.Fatalf("expected creditCostEstimate update, got %#v", repo.tableUpdates)
	}
	want := 5000 // 7000 - (0.5 credits x max_count 4)
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

func TestDecrementCreditCostForColumn_ProcessorMultiOutputPerRecordUsesMaxCount(t *testing.T) {
	actionID := "act-delete-processor-per-record"
	repo := &actionCreditEstimateRepo{
		actions: map[string]*models.ActionRegistry{
			actionID: buildActionForCreditTest(t,
				`{"credits":{"basic":2,"per_record":1}}`,
				`{"isProcessorMultiOutput":true}`,
				`{"pagination":{"max_count":10}}`,
			),
		},
		table: &models.TableInstance{
			CreditCostEstimate: 12000,
		},
	}
	s := newActionCreditEstimateTestService(repo)

	s.decrementCreditCostForColumn(context.Background(), "workspace-1", "table-1", &models.TableColumn{
		ColumnType: "processor",
		ActionID:   strPtr(actionID),
	})

	got, ok := repo.tableUpdates["creditCostEstimate"].(int)
	if !ok {
		t.Fatalf("expected creditCostEstimate update, got %#v", repo.tableUpdates)
	}
	want := 2000 // 12000 - (1 credit x max_count 10)
	if got != want {
		t.Fatalf("expected %d, got %d", want, got)
	}
}

// preflightQuota fails the affordability lookup. A call to TrackQuotaInitiate means
// the run reserved credits after that lookup failed.
type preflightQuota struct {
	interfaces.QuotaService
	initiateCalls int
}

func (q *preflightQuota) GetRemainingCredits(context.Context, string, string, string) (int, error) {
	return 0, errors.New("redis unavailable")
}

func (q *preflightQuota) TrackQuotaInitiate(context.Context, string, string, string, string, int, string, int) (*interfaces.ReserveDecision, error) {
	q.initiateCalls++
	return &interfaces.ReserveDecision{Allowed: true}, nil
}

// preflightCreditRepo serves one processor column and two rows, and counts job records.
type preflightCreditRepo struct {
	nopRepo
	table *models.TableInstance
	jobs  int
}

func (r *preflightCreditRepo) GetTableByIDWithColumns(context.Context, string, string) (*models.TableInstance, error) {
	return r.table, nil
}

func (r *preflightCreditRepo) GetRowsByIDs(context.Context, string, string, []string) ([]models.TableRow, error) {
	return []models.TableRow{{ID: "r1"}, {ID: "r2"}}, nil
}

func (r *preflightCreditRepo) GetSubscriptionByWorkspaceID(context.Context, string) (*models.Subscription, error) {
	return nil, errors.New("no subscription")
}

func (r *preflightCreditRepo) CreateJobQueue(context.Context, *models.JobQueue) error {
	r.jobs++
	return nil
}

func TestRunTable_PreflightError_RefusesRun(t *testing.T) {
	repo := &preflightCreditRepo{table: &models.TableInstance{
		ID:          "t1",
		WorkspaceID: "ws1",
		Columns: []models.TableColumn{{
			ID:          "col-proc",
			ColumnType:  "processor",
			DisplayName: "Enrich",
		}},
	}}
	quota := &preflightQuota{}
	svc := &service{
		config:        &entities.Config{},
		repo:          repo,
		logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
		eventProducer: &stubEventProducer{},
		gateway:       &gateway.Gateway{QuotaService: quota},
	}

	batches, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", &requests.RunTableRequest{
		OrganizationID: "org-1",
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      []string{"col-proc"},
		RowIDs:         []string{"r1", "r2"},
		JobType:        "run",
	})

	require.Error(t, err)
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	require.Equal(t, http.StatusServiceUnavailable, domainErr.StatusCode)
	require.Equal(t, backenderr.CodeUnavailable, domainErr.Code)
	require.Equal(t, "Could not check credits. Try again.", domainErr.Message)
	require.Empty(t, batches)
	require.Zero(t, quota.initiateCalls)
	require.Zero(t, repo.jobs)
}
