package workflow

import (
	"context"
	"fmt"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"testing"

	"github.com/stretchr/testify/mock"
	obsTracing "github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type listPageStore struct {
	*MockDataManager
	ids    []string
	cursor string
}

func (s *listPageStore) ReserveExpansionRowsWithCells(_ context.Context, _ string, rows []entities.ExpansionRow, _ string) ([]string, int, error) {
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = *row.Cells[len(row.Cells)-1].ValueText
	}
	s.ids = append(s.ids, ids...)
	return ids, len(ids), nil
}

func (s *listPageStore) UpdateDatasourceOffset(_ context.Context, _, expected, next string) (bool, error) {
	if s.cursor != expected {
		return false, nil
	}
	s.cursor = next
	return true, nil
}

func TestQA08ListPages(t *testing.T) {
	for _, tc := range []struct {
		name              string
		limit, want       int
		sizes             []int
		tokens            []string
		repeatID, timeout bool
		wantError, cursor string
	}{
		{name: "500 records", limit: 500, want: 500, sizes: []int{100, 100, 100, 100, 100}, tokens: []string{"p2", "p3", "p4", "p5", ""}, cursor: "p5"},
		{name: "limit 205", limit: 205, want: 205, sizes: []int{100, 100, 5}, tokens: []string{"p2", "p3", "p4"}, cursor: "p4"},
		{name: "overreturned last page keeps committed cursor", limit: 205, want: 205, sizes: []int{100, 100, 100}, tokens: []string{"p2", "p3", "p4"}, cursor: "p3"},
		{name: "short page with cursor", limit: 500, want: 2, sizes: []int{1, 1, 0}, tokens: []string{"p2", "p3", ""}, cursor: "p3"},
		{name: "empty page with cursor", limit: 500, want: 1, sizes: []int{0, 1}, tokens: []string{"p2", ""}, cursor: "p2"},
		{name: "repeated cursor", limit: 500, want: 2, sizes: []int{1, 1}, tokens: []string{"p2", "p2"}, wantError: "repeated", cursor: "p2"},
		{name: "duplicate across pages", limit: 500, want: 3, sizes: []int{2, 2}, tokens: []string{"p2", ""}, repeatID: true, cursor: "p2"},
		{name: "timeout on page two", limit: 500, want: 1, sizes: []int{1, 0}, tokens: []string{"p2", ""}, timeout: true, wantError: "Partial import saved 1 row", cursor: "p2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &listPageStore{MockDataManager: new(MockDataManager)}
			config := fmt.Sprintf(`{"type":"cursor","max_count":%d,"page_size":100,"dedup_key":"email","next_value_path":"$.paging.next.after"}`, tc.limit)
			setupPaginationMocks(t, store.MockDataManager, "action", nil, config)
			eng := &paginationMockEngine{}
			id := 0
			for i, size := range tc.sizes {
				records := make([]any, 0, size)
				for j := 0; j < size; j++ {
					if !tc.repeatID || i != 1 || j != 0 {
						id++
					}
					records = append(records, map[string]any{"email": fmt.Sprintf("id-%d", id)})
				}
				eng.responses = append(eng.responses, utils.NewCompletedResult(map[string]any{"results": records}, map[string]any{"next_cursor": tc.tokens[i], "own_richapi_account": true}))
				eng.errors = append(eng.errors, nil)
			}
			if tc.timeout {
				eng.errors[1] = context.DeadlineExceeded
			}
			ex := createPaginationTestExecutor(store, eng)
			count, err := ex.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn("action"), &entities.JobCache{})
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, len(tc.sizes), eng.calls)
			require.Equal(t, tc.want, count)
			require.Equal(t, tc.cursor, store.cursor)
			if tc.limit == 205 {
				require.Equal(t, 5, eng.requests[2].PageSize)
			}
			expectedIDs := make([]string, tc.want)
			for i := range expectedIDs {
				expectedIDs[i] = fmt.Sprintf("id-%d", i+1)
			}
			require.Equal(t, expectedIDs, store.ids)
		})
	}
}

func TestQA08ProcessorConsolidatesBilling(t *testing.T) {
	for _, tc := range []struct {
		name, strategy, failure string
		calls                   int
		authFailure             bool
		empty, firstFailure     bool
	}{
		{name: "duplicate offset pages", strategy: "offset", failure: "no new records on five pages", calls: 6},
		{name: "later page auth error", strategy: "cursor", failure: "A later page could not be loaded", calls: 2, authFailure: true},
		{name: "first page failure", strategy: "cursor", failure: "provider unavailable", calls: 1, firstFailure: true},
		{name: "empty membership", strategy: "cursor", calls: 1, empty: true},
		{name: "empty page followed by exhausted cursor", strategy: "cursor", calls: 2, empty: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &listPageStore{MockDataManager: new(MockDataManager)}
			config := fmt.Sprintf(`{"pagination":{"type":%q,"max_count":1000,"page_size":1,"auto_fetch":true,"identity_path":"$.results[*].id"}}`, tc.strategy)
			reg := &entities.ActionRegistry{
				ID: "list-action", ActionConfig: &config, ActionLabels: `{"isProcessorMultiOutput":true}`,
				OutputParameterSchema: `[{"name":"id","outputPath":"$.results[*].id"}]`,
				PricingConfig:         `{"credits":{"per_record":2,"success_only":true}}`,
			}
			store.mock.On("GetActionRegistryFromDB", mock.Anything, reg.ID).Return(reg, nil)
			store.mock.On("GetCellsByRow", mock.Anything, "source-row").Return(map[string]*entities.CellData{}, nil)
			colConfig := buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{"id": {"id-column", "target-table"}})
			col := &entities.TableColumn{
				ID: "list-column", TableInstanceID: "source-table", ColumnType: "processor",
				ActionID: &reg.ID, ProcessorConfig: &colConfig,
			}
			eng := &paginationMockEngine{}
			for range tc.calls {
				eng.responses = append(eng.responses, utils.NewCompletedResult("page", map[string]any{
					"raw_response": `{"results":[{"id":"id-1"}]}`, "next_cursor": "page-2",
				}))
				eng.errors = append(eng.errors, nil)
			}
			if tc.authFailure {
				eng.responses[1] = utils.NewFailedResult(fmt.Errorf("API returned status 401: mock-secret"))
			}
			switch {
			case tc.firstFailure:
				eng.responses[0] = utils.NewFailedResult(fmt.Errorf("provider unavailable"))
			case tc.empty:
				if tc.calls == 2 {
					eng.responses[0] = utils.NewCompletedResult("page", map[string]any{
						"raw_response": `{"results":[]}`, "next_cursor": "page-2",
					})
				}
				eng.responses[tc.calls-1] = utils.NewNotFoundResult(nil, map[string]any{"list_exhausted": true})
			}
			ex := createTestExecutor(store)
			redis := &MockRedisClient{}
			var events []map[string]any
			redis.mock.On("XAdd", mock.Anything, "mystream", mock.Anything).Run(func(args mock.Arguments) {
				events = append(events, args.Get(2).(map[string]any))
			}).Return("message", nil)
			ex.redisClient = redis
			ex.engineFactory = &EngineFactory{processorEngine: eng}
			ex.metricsClient = newTestMetricsClient()
			tracer, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
			require.NoError(t, err)
			ex.tracingClient = tracer
			msg := buildWorkflowMsg("source-table", "job", "user")
			job := &entities.JobCache{CreditsPerAction: map[string]int64{}}
			ex.lruCacheManager.SetJobCache("job", job)

			result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), msg, col, "source-row", 0, job)
			require.NoError(t, err)
			if tc.firstFailure || tc.empty {
				status := entities.CellStatusFailed
				if tc.empty {
					status = entities.CellStatusNotFound
				}
				require.Equal(t, status, result.Status)
				require.Equal(t, tc.calls, eng.calls)
				require.Empty(t, store.ids)
				assertListBillingEvent(t, events, "fail", "source-row_list-column", 2_000_000)
				require.Zero(t, job.TotalCreditsUsed)
				return
			}
			require.Equal(t, entities.CellStatusCompleted, result.Status)
			require.ErrorContains(t, result.Error, tc.failure)
			require.False(t, utils.IsAuthError(result.Error.Error()))
			require.NotContains(t, result.Error.Error(), "mock-secret")
			require.Equal(t, tc.calls, eng.calls)
			for index, request := range eng.requests {
				require.Equal(t, index > 0, request.DisableDripRetry)
			}
			require.Equal(t, []string{"id-1"}, store.ids)
			require.Equal(t, 1, result.Metadata["results_count"])
			assertListBillingEvent(t, events, "success", "source-row_list-column", 2000)
			require.EqualValues(t, 2000, job.TotalCreditsUsed)
		})
	}
}

func TestQA08DatasourceConsolidatesBilling(t *testing.T) {
	for _, tc := range []struct {
		name, event string
		allPages    []*utils.ExecutionResult
		wantRows    int
		credits     int
	}{
		{name: "partial", event: "success", allPages: []*utils.ExecutionResult{
			utils.NewCompletedResult(buildMockAPIResponse(1), map[string]any{"next_cursor": "p2"}),
			utils.NewFailedResult(fmt.Errorf("provider unavailable")),
		}, wantRows: 1, credits: 2000},
		{name: "failed", event: "fail", allPages: []*utils.ExecutionResult{
			utils.NewFailedResult(fmt.Errorf("provider unavailable")),
		}, credits: 2000},
		{name: "empty", event: "fail", allPages: []*utils.ExecutionResult{
			utils.NewCompletedResult(buildMockAPIResponse(0), nil),
		}, credits: 2000},
		{name: "own account", allPages: []*utils.ExecutionResult{
			utils.NewFailedResult(fmt.Errorf("provider unavailable")),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "own account" {
				tc.allPages[0].Metadata = map[string]any{"own_richapi_account": true}
			}
			store := new(MockDataManager)
			setupCreditPaginationMocks(t, store, "list", nil, `{"type":"cursor","max_count":100,"page_size":10}`, `{"credits":{"basic":2,"success_only":true}}`)
			redis := &MockRedisClient{}
			var events []map[string]any
			redis.mock.On("XAdd", mock.Anything, "mystream", mock.Anything).Run(func(args mock.Arguments) {
				events = append(events, args.Get(2).(map[string]any))
			}).Return("message", nil)
			eng := &paginationMockEngine{responses: tc.allPages, errors: make([]error, len(tc.allPages))}
			ex := createPaginationTestExecutorWithRedis(store, eng, redis)

			rows, _ := ex.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn("list"), &entities.JobCache{})
			require.Equal(t, tc.wantRows, rows)
			assertListBillingEvent(t, events, tc.event, "", tc.credits)
		})
	}
}

func assertListBillingEvent(t *testing.T, events []map[string]any, event, cell string, credits int) {
	t.Helper()
	if event == "" || !engines.CreditStreamEnabled() {
		require.Empty(t, events)
		return
	}
	require.Len(t, events, 1)
	require.Equal(t, event, events[0]["event"])
	require.Equal(t, cell, events[0]["cell_id"])
	require.Equal(t, credits, events[0]["delta"])
}
