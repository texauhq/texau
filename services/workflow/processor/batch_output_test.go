package workflow

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	procengine "github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestBatchOutput_IsEndOfChainBatchEligible(t *testing.T) {
	endNode := entities.Node{
		ID:   "col-out",
		Name: "Push to Salesforce",
		Type: "out",
		ColumnConfig: &entities.ColumnConfig{
			BatchConfig: &entities.BatchConfig{Enabled: true, MaxBatchSize: 100},
		},
		RunSettings: &entities.RunSettings{
			DependsOn: []string{"col-email"},
		},
	}

	emailNode := entities.Node{
		ID:   "col-email",
		Name: "Email",
		Type: "static",
	}

	t.Run("eligible when batch_config enabled and zero downstream dependents", func(t *testing.T) {
		assert.True(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode}))
	})

	t.Run("ineligible when batch_config is missing or disabled", func(t *testing.T) {
		disabled := endNode
		disabled.ColumnConfig = &entities.ColumnConfig{
			BatchConfig: &entities.BatchConfig{Enabled: false},
		}
		assert.False(t, IsEndOfChainBatchEligible(&disabled, []entities.Node{emailNode, disabled}))

		noCfg := endNode
		noCfg.ColumnConfig = &entities.ColumnConfig{}
		assert.False(t, IsEndOfChainBatchEligible(&noCfg, []entities.Node{emailNode, noCfg}))
	})

	t.Run("mid-chain node rejected when another node depends via DependsOn", func(t *testing.T) {
		downstream := entities.Node{
			ID:   "col-downstream",
			Type: "processor",
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"col-out"},
			},
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, downstream}))
	})

	t.Run("mid-chain node rejected when another node depends via InputMapping", func(t *testing.T) {
		downstream := entities.Node{
			ID:   "col-downstream",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{"record_id": "col-out"},
			},
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, downstream}))
	})

	t.Run("mid-chain node rejected when another node is a child column", func(t *testing.T) {
		parentID := "col-out"
		child := entities.Node{
			ID:             "col-child",
			Type:           "derived",
			ParentColumnID: &parentID,
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, child}))
	})

	t.Run("mid-chain node rejected when another node references it in Formula", func(t *testing.T) {
		downstream := entities.Node{
			ID:   "col-formula",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "UPPER({{col-out}})",
			},
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, downstream}))
	})

	t.Run("mid-chain node rejected when another node references it in PromptConfig UserPrompt or SystemPrompt", func(t *testing.T) {
		userPromptDep := entities.Node{
			ID:   "col-ai-user",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				PromptConfig: &entities.PromptConfig{
					UserPrompt: "Summarize {{col-out?}}",
				},
			},
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, userPromptDep}))

		sysPromptDep := entities.Node{
			ID:   "col-ai-sys",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				PromptConfig: &entities.PromptConfig{
					SystemPrompt: "Context: {{ col-out }}",
				},
			},
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, sysPromptDep}))
	})

	t.Run("mid-chain node rejected when another node references it in RunSettings RunConditions", func(t *testing.T) {
		strCondDep := entities.Node{
			ID:   "col-cond-str",
			Type: "processor",
			RunSettings: &entities.RunSettings{
				RunConditions: "{{col-out}} != null",
			},
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, strCondDep}))

		advFilterDep := entities.Node{
			ID:   "col-cond-adv",
			Type: "processor",
			RunSettings: &entities.RunSettings{
				RunConditions: map[string]any{
					"operator": "and",
					"groups": []any{
						map[string]any{
							"operator": "or",
							"conditions": []any{
								map[string]any{"columnId": "col-out", "operator": "is_not_empty"},
							},
						},
					},
				},
			},
		}
		assert.False(t, IsEndOfChainBatchEligible(&endNode, []entities.Node{emailNode, endNode, advFilterDep}))
	})

	t.Run("prefix-similar column ID does not falsely block unrelated end-of-chain node", func(t *testing.T) {
		col1 := entities.Node{
			ID:   "col-1",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				BatchConfig: &entities.BatchConfig{Enabled: true},
			},
		}
		other := entities.Node{
			ID:   "col-ai",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				PromptConfig: &entities.PromptConfig{
					UserPrompt: "Use {{col-10}}",
				},
			},
			RunSettings: &entities.RunSettings{
				RunConditions: map[string]any{
					"operator": "and",
					"conditions": []any{
						map[string]any{"columnId": "col-10", "operator": "is_not_empty"},
					},
				},
			},
		}
		assert.True(t, IsEndOfChainBatchEligible(&col1, []entities.Node{col1, other}))
	})

	t.Run("nil node rejected", func(t *testing.T) {
		assert.False(t, IsEndOfChainBatchEligible(nil, []entities.Node{emailNode}))
	})
}

func TestBatchOutput_Execute250RowsAtMost3Calls(t *testing.T) {
	items := make([]BatchOutputItem, 250)
	for i := range items {
		items[i] = BatchOutputItem{
			RowID:   fmt.Sprintf("row-%03d", i),
			Payload: map[string]any{"email": fmt.Sprintf("user%d@example.com", i)},
		}
	}

	var chunkSizes []int
	results, err := ExecuteOutputBatch(context.Background(), items, 0, func(_ context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
		chunkSizes = append(chunkSizes, len(chunk))
		out := make([]BatchOutputResult, len(chunk))
		for i, item := range chunk {
			out[i] = BatchOutputResult{
				RowID: item.RowID,
				Data:  map[string]any{"synced": true, "row": item.RowID},
			}
		}
		return out, nil
	})

	require.NoError(t, err)
	assert.Equal(t, []int{100, 100, 50}, chunkSizes, "250 rows must execute in <= 3 calls (100, 100, 50)")
	require.Len(t, results, 250)
	for i, res := range results {
		assert.Equal(t, fmt.Sprintf("row-%03d", i), res.RowID)
		assert.NoError(t, res.Err)
		assert.NotNil(t, res.Data)
	}
}

func TestBatchOutput_PartialRowFailuresFannedOutAccurately(t *testing.T) {
	items := []BatchOutputItem{
		{RowID: "row-1", Payload: map[string]any{"email": "ok1@example.com"}},
		{RowID: "row-2", Payload: map[string]any{"email": "bad@example.com"}},
		{RowID: "row-3", Payload: map[string]any{"email": "ok3@example.com"}},
	}

	row2Err := errors.New("DUPLICATE_VALUE: duplicate lead")
	results, err := ExecuteOutputBatch(context.Background(), items, 100, func(_ context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
		return []BatchOutputResult{
			{RowID: "row-1", Data: map[string]any{"id": "00Q1"}},
			{RowID: "row-2", Err: row2Err},
			{RowID: "row-3", Data: map[string]any{"id": "00Q3"}},
		}, nil
	})

	require.NoError(t, err)
	require.Len(t, results, 3)

	assert.Equal(t, "row-1", results[0].RowID)
	assert.NoError(t, results[0].Err)
	assert.Equal(t, map[string]any{"id": "00Q1"}, results[0].Data)

	assert.Equal(t, "row-2", results[1].RowID)
	assert.ErrorIs(t, results[1].Err, row2Err)
	assert.Nil(t, results[1].Data)

	assert.Equal(t, "row-3", results[2].RowID)
	assert.NoError(t, results[2].Err)
	assert.Equal(t, map[string]any{"id": "00Q3"}, results[2].Data)
}

func TestBatchOutput_ChunkErrorFannedOutToChunkRows(t *testing.T) {
	items := []BatchOutputItem{
		{RowID: "row-1"},
		{RowID: "row-2"},
		{RowID: "row-3"},
	}

	chunk1Err := errors.New("upstream 503")
	calls := 0
	results, err := ExecuteOutputBatch(context.Background(), items, 2, func(_ context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
		calls++
		if calls == 1 {
			return nil, chunk1Err
		}
		return []BatchOutputResult{{RowID: chunk[0].RowID, Data: "ok"}}, nil
	})

	require.NoError(t, err)
	assert.Equal(t, 2, calls)
	require.Len(t, results, 3)
	assert.ErrorIs(t, results[0].Err, chunk1Err)
	assert.ErrorIs(t, results[1].Err, chunk1Err)
	assert.NoError(t, results[2].Err)
	assert.Equal(t, "ok", results[2].Data)
}

func TestBatchOutput_RespectsContextCancellation(t *testing.T) {
	items := make([]BatchOutputItem, 250)
	for i := range items {
		items[i] = BatchOutputItem{RowID: fmt.Sprintf("row-%03d", i)}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	calls := 0
	results, err := ExecuteOutputBatch(ctx, items, 100, func(_ context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
		calls++
		out := make([]BatchOutputResult, len(chunk))
		for i, item := range chunk {
			out[i] = BatchOutputResult{RowID: item.RowID, Data: "ok"}
		}
		// Cancel after first chunk finishes so chunks 2 and 3 must not run.
		cancel()
		return out, nil
	})

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, calls, "subsequent chunks must not execute after context cancellation")
	require.Len(t, results, 250)
	for i := 0; i < 100; i++ {
		assert.NoError(t, results[i].Err)
		assert.Equal(t, "ok", results[i].Data)
	}
	for i := 100; i < 250; i++ {
		assert.ErrorIs(t, results[i].Err, context.Canceled)
	}
}

func TestBatchOutput_ClampsMaxBatchSizeTo100(t *testing.T) {
	items := make([]BatchOutputItem, 250)
	for i := range items {
		items[i] = BatchOutputItem{RowID: fmt.Sprintf("row-%03d", i)}
	}

	var chunkSizes []int
	results, err := ExecuteOutputBatch(context.Background(), items, 500, func(_ context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
		chunkSizes = append(chunkSizes, len(chunk))
		out := make([]BatchOutputResult, len(chunk))
		for i, item := range chunk {
			out[i] = BatchOutputResult{RowID: item.RowID, Data: "ok"}
		}
		return out, nil
	})

	require.NoError(t, err)
	assert.Equal(t, []int{100, 100, 50}, chunkSizes, "maxBatchSize > 100 must be clamped to MaxOutputBatchSize (100)")
	require.Len(t, results, 250)
}

func TestMapSalesforceCollectionsResponse_MixedSuccessAndPartialFailure(t *testing.T) {
	chunk := []BatchOutputItem{
		{RowID: "row-1", Payload: map[string]any{"LastName": "Ada"}},
		{RowID: "row-2", Payload: map[string]any{"LastName": ""}},
		{RowID: "row-3", Payload: map[string]any{"LastName": "Grace"}},
	}

	records := []map[string]any{
		{
			"id":      "00Q000000000001AAA",
			"success": true,
			"errors":  []any{},
		},
		{
			"success": false,
			"errors": []any{
				map[string]any{
					"statusCode": "REQUIRED_FIELD_MISSING",
					"message":    "Required fields are missing: [LastName]",
					"fields":     []any{"LastName"},
				},
			},
		},
		{
			"id":      "00Q000000000003AAA",
			"success": true,
			"errors":  []any{},
		},
	}

	results, err := MapSalesforceCollectionsResponse(chunk, records)
	require.NoError(t, err)
	require.Len(t, results, 3)

	assert.Equal(t, "row-1", results[0].RowID)
	assert.NoError(t, results[0].Err)
	assert.Equal(t, records[0], results[0].Data)

	assert.Equal(t, "row-2", results[1].RowID)
	require.Error(t, results[1].Err)
	assert.Contains(t, results[1].Err.Error(), "REQUIRED_FIELD_MISSING")
	assert.Contains(t, results[1].Err.Error(), "Required fields are missing: [LastName]")
	assert.Nil(t, results[1].Data)

	assert.Equal(t, "row-3", results[2].RowID)
	assert.NoError(t, results[2].Err)
	assert.Equal(t, records[2], results[2].Data)
}

func TestMapSalesforceCollectionsResponse_LengthMismatchReturnsError(t *testing.T) {
	chunk := []BatchOutputItem{
		{RowID: "row-1"},
		{RowID: "row-2"},
	}
	records := []map[string]any{
		{"id": "00Q000000000001AAA", "success": true, "errors": []any{}},
	}

	results, err := MapSalesforceCollectionsResponse(chunk, records)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "length mismatch")
	assert.Nil(t, results)
}

func TestWorkflowExecutor_ExecuteDeferredBatchOutputs_MultiRowPartialFailure(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	var savedMu sync.Mutex
	savedByRow := make(map[string]entities.CellData)
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.AnythingOfType("entities.CellData")).
		Run(func(args mock.Arguments) {
			cell := args.Get(1).(entities.CellData)
			savedMu.Lock()
			savedByRow[cell.RowID] = cell
			savedMu.Unlock()
		}).
		Return(1, nil)

	outCfg := `{"action_id":"act-sf-batch","account_id":"acct-1","input_mapping":{"Email":"col-email"},"batch_config":{"enabled":true,"max_batch_size":2}}`
	outRunSettings := `{"depends_on":["col-email"]}`

	jobCache := &entities.JobCache{
		WorkspaceID: "ws-1",
		ColumnSequence: []string{
			"col-email",
			"col-out",
		},
		Columns: map[string]*entities.TableColumn{
			"col-email": {
				ID:         "col-email",
				ColumnName: "Email",
				ColumnType: "static",
			},
			"col-out": {
				ID:           "col-out",
				ColumnName:   "Push to Salesforce",
				ColumnType:   "out",
				ColumnConfig: &outCfg,
				RunSettings:  &outRunSettings,
			},
		},
	}

	collector := initDeferredBatches(jobCache, nil)
	require.NotNil(t, collector, "end-of-chain batch_config.enabled column must be detected")
	assert.True(t, collector.hasColumn("col-out"))
	assert.False(t, collector.hasColumn("col-email"))

	// Enqueue 3 rows (max_batch_size=2 => 2 batch calls: [row-1, row-2] and [row-3]).
	collector.enqueue("col-out", BatchOutputItem{RowID: "row-1", Payload: map[string]any{"Email": "ada@example.com"}})
	collector.enqueue("col-out", BatchOutputItem{RowID: "row-2", Payload: map[string]any{"Email": "bad-email"}})
	collector.enqueue("col-out", BatchOutputItem{RowID: "row-3", Payload: map[string]any{"Email": "grace@example.com"}})

	var batchChunkSizes []int
	executor.batchOutputExecutor = func(_ context.Context, _ *entities.WorkflowMessage, node *entities.Node) (OutputBatchFunc, error) {
		assert.Equal(t, "col-out", node.ID)
		return func(_ context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
			batchChunkSizes = append(batchChunkSizes, len(chunk))
			sfRecords := make([]map[string]any, len(chunk))
			for i, item := range chunk {
				if item.RowID == "row-2" {
					sfRecords[i] = map[string]any{
						"success": false,
						"errors": []any{
							map[string]any{
								"statusCode": "INVALID_EMAIL_ADDRESS",
								"message":    "Email: invalid email address",
							},
						},
					}
				} else {
					sfRecords[i] = map[string]any{
						"id":      "00Q_" + item.RowID,
						"success": true,
						"errors":  []any{},
					}
				}
			}
			return MapSalesforceCollectionsResponse(chunk, sfRecords)
		}, nil
	}

	workflowMsg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{
			JobId:           "job-batch-1",
			TableInstanceID: "table-1",
			WorkspaceID:     "ws-1",
		},
	}

	executor.executeDeferredBatchOutputs(context.Background(), workflowMsg, jobCache, collector)

	assert.Equal(t, []int{2, 1}, batchChunkSizes, "3 rows with max_batch_size=2 must execute in 2 chunks")

	savedMu.Lock()
	defer savedMu.Unlock()
	require.Len(t, savedByRow, 3)

	assert.Equal(t, entities.CellStatusCompleted, savedByRow["row-1"].ProcessingStatus)
	assert.Equal(t, "col-out", savedByRow["row-1"].ColumnID)

	assert.Equal(t, entities.CellStatusFailed, savedByRow["row-2"].ProcessingStatus)
	require.NotNil(t, savedByRow["row-2"].ErrorMessage)
	assert.Contains(t, *savedByRow["row-2"].ErrorMessage, "INVALID_EMAIL_ADDRESS")

	assert.Equal(t, entities.CellStatusCompleted, savedByRow["row-3"].ProcessingStatus)
}

func TestBuildDeferredBatchRowPayload_RejectsMissingOrFailedUpstreamCell(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	emailColID := "0193f111-2222-7333-8444-555566667777"
	outCfg := fmt.Sprintf(`{"input_mapping":{"Email":%q,"LeadSource":"Web"}}`, emailColID)
	outCol := &entities.TableColumn{
		ID:           "col-out",
		ColumnName:   "Push to Salesforce",
		ColumnType:   "out",
		ColumnConfig: &outCfg,
	}
	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			emailColID: {ID: emailColID, ColumnName: "Email", ColumnType: "processor"},
			"col-out":  outCol,
		},
	}

	t.Run("missing upstream cell fails instead of sending column UUID", func(t *testing.T) {
		payload, err := executor.buildDeferredBatchRowPayload("row-missing", outCol, jobCache)
		require.Error(t, err)
		assert.Nil(t, payload)
		assert.Contains(t, err.Error(), emailColID)
	})

	t.Run("failed upstream cell fails instead of sending column UUID", func(t *testing.T) {
		executor.lruCacheManager.SetColumnCache("row-failed", emailColID, &entities.ColumnCacheEntry{
			CellData: &entities.CellData{
				RowID:            "row-failed",
				ColumnID:         emailColID,
				ProcessingStatus: entities.CellStatusFailed,
			},
			Value: nil,
		})
		payload, err := executor.buildDeferredBatchRowPayload("row-failed", outCol, jobCache)
		require.Error(t, err)
		assert.Nil(t, payload)
		assert.Contains(t, err.Error(), "not completed")
	})

	t.Run("completed upstream cell resolves value and preserves literal fields", func(t *testing.T) {
		executor.lruCacheManager.SetColumnCache("row-ok", emailColID, &entities.ColumnCacheEntry{
			CellData: &entities.CellData{
				RowID:            "row-ok",
				ColumnID:         emailColID,
				ProcessingStatus: entities.CellStatusCompleted,
				Value:            "ada@example.com",
			},
			Value: "ada@example.com",
		})
		payload, err := executor.buildDeferredBatchRowPayload("row-ok", outCol, jobCache)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{
			"Email":      "ada@example.com",
			"LeadSource": "Web",
		}, payload)
	})
}

func TestParseActionBatchConfig(t *testing.T) {
	cfg := ParseActionBatchConfig(`{"mode":"proxy","batch_config":{"enabled":true,"max_batch_size":50}}`)
	require.NotNil(t, cfg)
	assert.True(t, cfg.Enabled)
	assert.Equal(t, 50, cfg.MaxBatchSize)
	assert.Nil(t, ParseActionBatchConfig(`{"mode":"proxy"}`))
	assert.Nil(t, ParseActionBatchConfig(`not json`))
	assert.Nil(t, ParseActionBatchConfig(``))
}

func TestInitDeferredBatches_ActionConfigBatchWithColumnOverride(t *testing.T) {
	mk := func(colCfg string) *entities.JobCache {
		return &entities.JobCache{
			ColumnSequence: []string{"col-out"},
			Columns: map[string]*entities.TableColumn{
				"col-out": {ID: "col-out", ColumnType: "out", ColumnConfig: &colCfg},
			},
		}
	}
	resolve := func(string) *entities.BatchConfig { return &entities.BatchConfig{Enabled: true} }

	assert.Nil(t, initDeferredBatches(mk(`{"action_id":"a1"}`), nil), "no resolver and no column batch_config => not batched")
	assert.NotNil(t, initDeferredBatches(mk(`{"action_id":"a1"}`), resolve), "action batch_config enables batching")
	assert.Nil(t, initDeferredBatches(mk(`{"action_id":"a1","batch_config":{"enabled":false}}`), resolve), "column config overrides action config")
}

func TestBuildNodesFromJobCache_FallbackConfigsAndOverrides(t *testing.T) {
	outCfg := `{"action_id":"old-act","account_id":"old-acct","input_mapping":{"Email":"col-email"}}`
	procCfg := `{"prompt_config":{"user_prompt":"Hi {{col-out}}"}}`
	dsCfg := `{"action_id":"ds-act"}`
	derivedCfg := `{"formula":"UPPER({{col-email}})"}`
	topAction := "top-act"
	topAccount := "top-acct"
	topOnlyAction := "top-only-act"

	jobCache := &entities.JobCache{
		ColumnSequence: []string{"col-ds", "col-derived", "col-proc", "col-out", "col-top-only"},
		Columns: map[string]*entities.TableColumn{
			"col-ds": {
				ID:               "col-ds",
				ColumnType:       "datasource",
				DatasourceConfig: &dsCfg,
			},
			"col-derived": {
				ID:            "col-derived",
				ColumnType:    "derived",
				DerivedConfig: &derivedCfg,
			},
			"col-proc": {
				ID:              "col-proc",
				ColumnType:      "processor",
				ProcessorConfig: &procCfg,
			},
			"col-out": {
				ID:         "col-out",
				ColumnType: "out",
				ActionID:   &topAction,
				AccountID:  &topAccount,
				OutConfig:  &outCfg,
			},
			"col-top-only": {
				ID:         "col-top-only",
				ColumnType: "out",
				ActionID:   &topOnlyAction,
				AccountID:  &topAccount,
			},
		},
	}

	var resolvedActions []string
	_, nodeByID := buildNodesFromJobCache(jobCache, func(actionID string) *entities.BatchConfig {
		resolvedActions = append(resolvedActions, actionID)
		if actionID == topAction || actionID == topOnlyAction {
			return &entities.BatchConfig{Enabled: true, MaxBatchSize: 50}
		}
		return nil
	})

	require.NotNil(t, nodeByID["col-ds"].ColumnConfig)
	assert.Equal(t, "ds-act", nodeByID["col-ds"].ColumnConfig.ActionID)

	require.NotNil(t, nodeByID["col-derived"].ColumnConfig)
	assert.Equal(t, "UPPER({{col-email}})", nodeByID["col-derived"].ColumnConfig.Formula)

	require.NotNil(t, nodeByID["col-proc"].ColumnConfig)
	require.NotNil(t, nodeByID["col-proc"].ColumnConfig.PromptConfig)
	assert.Equal(t, "Hi {{col-out}}", nodeByID["col-proc"].ColumnConfig.PromptConfig.UserPrompt)

	require.NotNil(t, nodeByID["col-out"].ColumnConfig)
	assert.Equal(t, topAction, nodeByID["col-out"].ColumnConfig.ActionID)
	assert.Equal(t, topAccount, nodeByID["col-out"].ColumnConfig.AccountID)
	assert.Equal(t, entities.FlexibleStringMap{"Email": "col-email"}, nodeByID["col-out"].ColumnConfig.InputMapping)
	require.NotNil(t, nodeByID["col-out"].ColumnConfig.BatchConfig)
	assert.True(t, nodeByID["col-out"].ColumnConfig.BatchConfig.Enabled)

	require.NotNil(t, nodeByID["col-top-only"].ColumnConfig)
	assert.Equal(t, topOnlyAction, nodeByID["col-top-only"].ColumnConfig.ActionID)
	assert.Equal(t, topAccount, nodeByID["col-top-only"].ColumnConfig.AccountID)
	require.NotNil(t, nodeByID["col-top-only"].ColumnConfig.BatchConfig)
	assert.True(t, nodeByID["col-top-only"].ColumnConfig.BatchConfig.Enabled)

	assert.Contains(t, resolvedActions, topAction)
	assert.Contains(t, resolvedActions, topOnlyAction)
	assert.NotContains(t, resolvedActions, "old-act")
}

func TestBuildDeferredBatchRowPayload_OutConfigFallback(t *testing.T) {
	executor := createTestExecutor(new(MockDataManager))
	emailColID := "0193f111-2222-7333-8444-555566667777"
	outCfg := fmt.Sprintf(`{"input_mapping":{"Email":%q,"LeadSource":"Outbound"}}`, emailColID)
	topAction := "act-top"
	topAccount := "acct-top"
	outCol := &entities.TableColumn{
		ID:         "col-out",
		ColumnName: "Push to CRM",
		ColumnType: "out",
		ActionID:   &topAction,
		AccountID:  &topAccount,
		OutConfig:  &outCfg,
	}
	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			emailColID: {ID: emailColID, ColumnName: "Email", ColumnType: "static"},
			"col-out":  outCol,
		},
	}

	executor.lruCacheManager.SetColumnCache("row-1", emailColID, &entities.ColumnCacheEntry{
		CellData: &entities.CellData{
			RowID:            "row-1",
			ColumnID:         emailColID,
			ProcessingStatus: entities.CellStatusCompleted,
			Value:            "grace@example.com",
		},
		Value: "grace@example.com",
	})

	payload, err := executor.buildDeferredBatchRowPayload("row-1", outCol, jobCache)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"Email":      "grace@example.com",
		"LeadSource": "Outbound",
	}, payload)
}

type stubBatchComposioClient struct {
	mu      sync.Mutex
	reqs    []composio.ExecuteProxyRequest
	proxyFn func(ctx context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error)
}

func (s *stubBatchComposioClient) HealthCheck(context.Context) error { return nil }
func (s *stubBatchComposioClient) ManagedAuthConfigID(context.Context, string) (string, error) {
	return "", nil
}

func (s *stubBatchComposioClient) CreateConnectLink(context.Context, composio.ConnectLinkRequest) (*composio.ConnectLinkResponse, error) {
	return nil, nil
}
func (s *stubBatchComposioClient) GetConnectedAccount(context.Context, string) (*composio.ConnectedAccount, error) {
	return nil, nil
}
func (s *stubBatchComposioClient) DeleteConnectedAccount(context.Context, string) error { return nil }
func (s *stubBatchComposioClient) ExecuteTool(context.Context, string, composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
	return nil, nil
}
func (s *stubBatchComposioClient) ExecuteProxy(ctx context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
	s.mu.Lock()
	s.reqs = append(s.reqs, req)
	fn := s.proxyFn
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return &composio.ExecuteProxyResponse{Status: 200}, nil
}

func TestExecuteSalesforceCollectionsBatch_ValidationAndPartitioning(t *testing.T) {
	endpointTmpl := "/services/data/v60.0/composite/sobjects/{{sobject_type}}/{{external_id_field}}"

	t.Run("rejects missing or invalid sobject_type and external_id_field without sending", func(t *testing.T) {
		client := &stubBatchComposioClient{}
		compExec := procengine.NewComposioExecutor(client, nil, procengine.ComposioExecutorConfig{})

		chunk := []BatchOutputItem{
			{RowID: "row-traversal-sobj", Payload: map[string]any{"sobject_type": "Lead/../Admin", "external_id_field": "Email", "Email": "a@example.com"}},
			{RowID: "row-bad-ext", Payload: map[string]any{"sobject_type": "Lead", "external_id_field": "Email?foo=bar", "Email": "b@example.com"}},
			{RowID: "row-missing-sobj", Payload: map[string]any{"external_id_field": "Email", "Email": "c@example.com"}},
			{RowID: "row-missing-ext", Payload: map[string]any{"sobject_type": "Lead", "Email": "d@example.com"}},
			{RowID: "row-nonstring", Payload: map[string]any{"sobject_type": 123, "external_id_field": "Email", "Email": "e@example.com"}},
			{RowID: "row-bad-digit", Payload: map[string]any{"sobject_type": "1Lead", "external_id_field": "Email", "Email": "f@example.com"}},
			{RowID: "row-frag", Payload: map[string]any{"sobject_type": "Lead", "external_id_field": "Email#frag", "Email": "g@example.com"}},
		}

		results, err := ExecuteSalesforceCollectionsBatch(context.Background(), compExec, "ws-1", "ca_1", endpointTmpl, "PATCH", "", chunk)
		require.NoError(t, err)
		require.Len(t, results, len(chunk))
		assert.Empty(t, client.reqs, "no proxy call must be issued when all rows fail identifier validation")

		for i, res := range results {
			assert.Equal(t, chunk[i].RowID, res.RowID)
			assert.Error(t, res.Err)
		}
	})

	t.Run("partitions heterogeneous chunk by (sobject_type, external_id_field) and preserves result order", func(t *testing.T) {
		client := &stubBatchComposioClient{
			proxyFn: func(_ context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
				body := req.Body.(map[string]any)
				recs := body["records"].([]map[string]any)
				out := make([]map[string]any, len(recs))
				for i, rec := range recs {
					if rec["Email"] == "fail@example.com" {
						out[i] = map[string]any{
							"success": false,
							"errors":  []any{map[string]any{"statusCode": "INVALID_EMAIL", "message": "bad email"}},
						}
					} else {
						out[i] = map[string]any{
							"id":      fmt.Sprintf("%s_%d", req.Endpoint, i),
							"success": true,
							"errors":  []any{},
						}
					}
				}
				return &composio.ExecuteProxyResponse{Status: 200, Data: out}, nil
			},
		}
		compExec := procengine.NewComposioExecutor(client, nil, procengine.ComposioExecutorConfig{})

		chunk := []BatchOutputItem{
			{RowID: "row-0", Payload: map[string]any{"sobject_type": "Lead", "external_id_field": "Email", "Email": "ok1@example.com", "all_or_none": true}},
			{RowID: "row-bad", Payload: map[string]any{"sobject_type": "Lead/../../Evil", "external_id_field": "Email", "Email": "evil@example.com"}},
			{RowID: "row-1", Payload: map[string]any{"sobject_type": "Contact", "external_id_field": "External_Id__c", "External_Id__c": "ext-1"}},
			{RowID: "row-2", Payload: map[string]any{"sobject_type": "Lead", "external_id_field": "Email", "Email": "fail@example.com"}},
		}

		results, err := ExecuteSalesforceCollectionsBatch(context.Background(), compExec, "ws-1", "ca_1", endpointTmpl, "patch", "", chunk)
		require.NoError(t, err)
		require.Len(t, results, 4)

		require.Len(t, client.reqs, 2, "must dispatch one request per distinct (sobject_type, external_id_field)")
		assert.Equal(t, "/services/data/v60.0/composite/sobjects/Lead/Email", client.reqs[0].Endpoint)
		assert.Equal(t, "PATCH", client.reqs[0].Method)
		leadRecs := client.reqs[0].Body.(map[string]any)["records"].([]map[string]any)
		require.Len(t, leadRecs, 2)
		assert.Equal(t, map[string]any{"type": "Lead"}, leadRecs[0]["attributes"])
		assert.NotContains(t, leadRecs[0], "sobject_type")
		assert.NotContains(t, leadRecs[0], "external_id_field")
		assert.NotContains(t, leadRecs[0], "all_or_none")

		assert.Equal(t, "/services/data/v60.0/composite/sobjects/Contact/External_Id__c", client.reqs[1].Endpoint)
		contactRecs := client.reqs[1].Body.(map[string]any)["records"].([]map[string]any)
		require.Len(t, contactRecs, 1)
		assert.Equal(t, map[string]any{"type": "Contact"}, contactRecs[0]["attributes"])

		assert.Equal(t, "row-0", results[0].RowID)
		assert.NoError(t, results[0].Err)
		assert.Equal(t, "/services/data/v60.0/composite/sobjects/Lead/Email_0", results[0].Data.(map[string]any)["id"])

		assert.Equal(t, "row-bad", results[1].RowID)
		require.Error(t, results[1].Err)
		assert.Contains(t, results[1].Err.Error(), "invalid sobject_type")

		assert.Equal(t, "row-1", results[2].RowID)
		assert.NoError(t, results[2].Err)
		assert.Equal(t, "/services/data/v60.0/composite/sobjects/Contact/External_Id__c_0", results[2].Data.(map[string]any)["id"])

		assert.Equal(t, "row-2", results[3].RowID)
		require.Error(t, results[3].Err)
		assert.Contains(t, results[3].Err.Error(), "INVALID_EMAIL")
	})
}

func TestDefaultBatchOutputFunc_ComposioCredentialValidation(t *testing.T) {
	actionCfg := `{"provider":"composio","mode":"proxy","method":"PATCH","endpoint":"/services/data/v60.0/composite/sobjects/{{sobject_type}}/{{external_id_field}}"}`

	makeNode := func(accountID string) *entities.Node {
		return &entities.Node{
			ID:   "col-out",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				ActionID:  "act-sf-batch",
				AccountID: accountID,
			},
		}
	}

	makeMsg := func(wsID string) *entities.WorkflowMessage {
		return &entities.WorkflowMessage{
			EventPayload: &entities.EventPayload{
				JobId:           "job-1",
				TableInstanceID: "tbl-1",
				WorkspaceID:     wsID,
			},
		}
	}

	t.Run("rejects empty workspaceID", func(t *testing.T) {
		dm := new(MockDataManager)
		exec := createTestExecutor(dm)
		dm.mock.On("GetActionRegistryFromDB", mock.Anything, "act-sf-batch").Return(&entities.ActionRegistry{
			ID:           "act-sf-batch",
			PackageID:    "pkg-sf",
			ActionConfig: &actionCfg,
		}, nil).Once()

		fn, err := exec.defaultBatchOutputFunc(context.Background(), makeMsg(""), &entities.JobCache{}, makeNode("acct-1"))
		require.Error(t, err)
		assert.Nil(t, fn)
		assert.Contains(t, err.Error(), "workspace_id")
	})

	t.Run("rejects non-composio action package auth_type", func(t *testing.T) {
		dm := new(MockDataManager)
		exec := createTestExecutor(dm)
		dm.mock.On("GetActionRegistryFromDB", mock.Anything, "act-sf-batch").Return(&entities.ActionRegistry{
			ID:           "act-sf-batch",
			PackageID:    "pkg-oauth",
			ActionConfig: &actionCfg,
		}, nil).Once()
		dm.mock.On("GetActionPackageFromDB", mock.Anything, "pkg-oauth").Return(&entities.ActionPackage{
			ID:         "pkg-oauth",
			AuthConfig: `{"type":"oauth2"}`,
		}, nil).Once()

		fn, err := exec.defaultBatchOutputFunc(context.Background(), makeMsg("ws-1"), &entities.JobCache{WorkspaceID: "ws-1"}, makeNode("acct-1"))
		require.Error(t, err)
		assert.Nil(t, fn)
		assert.Contains(t, err.Error(), "unsupported auth_type")
	})

	t.Run("rejects cross-workspace, wrong auth_type, and toolkit mismatch connections", func(t *testing.T) {
		ws1 := "ws-1"
		ws2 := "ws-2"

		cases := []struct {
			name    string
			apiKey  *entities.OrganizationApiKey
			wantErr string
		}{
			{
				name: "cross workspace connection",
				apiKey: &entities.OrganizationApiKey{
					ID:          "acct-1",
					IsActive:    true,
					PackageID:   "pkg-sf",
					WorkspaceID: &ws2,
					AuthConfig:  strPtr(`{"auth_type":"composio","composio_connected_account_id":"ca_other","toolkit":"salesforce"}`),
				},
				wantErr: "not available in workspace",
			},
			{
				name: "stored non-composio auth_type",
				apiKey: &entities.OrganizationApiKey{
					ID:          "acct-1",
					IsActive:    true,
					PackageID:   "pkg-sf",
					WorkspaceID: &ws1,
					AuthConfig:  strPtr(`{"auth_type":"oauth2","composio_connected_account_id":"ca_1","toolkit":"salesforce"}`),
				},
				wantErr: "invalid auth_type",
			},
			{
				name: "mismatched toolkit",
				apiKey: &entities.OrganizationApiKey{
					ID:          "acct-1",
					IsActive:    true,
					PackageID:   "pkg-sf",
					WorkspaceID: &ws1,
					AuthConfig:  strPtr(`{"auth_type":"composio","composio_connected_account_id":"ca_gdocs","toolkit":"googledocs"}`),
				},
				wantErr: "does not match expected toolkit",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dm := new(MockDataManager)
				exec := createTestExecutor(dm)
				dm.mock.On("GetActionRegistryFromDB", mock.Anything, "act-sf-batch").Return(&entities.ActionRegistry{
					ID:           "act-sf-batch",
					PackageID:    "pkg-sf",
					ActionConfig: &actionCfg,
				}, nil).Once()
				dm.mock.On("GetActionPackageFromDB", mock.Anything, "pkg-sf").Return(&entities.ActionPackage{
					ID:         "pkg-sf",
					AuthConfig: `{"type":"composio","toolkit":"salesforce"}`,
				}, nil).Once()
				dm.mock.On("GetOrganizationApiKeyByID", mock.Anything, "acct-1").Return(tc.apiKey, nil).Once()

				fn, err := exec.defaultBatchOutputFunc(context.Background(), makeMsg("ws-1"), &entities.JobCache{WorkspaceID: "ws-1"}, makeNode("acct-1"))
				require.Error(t, err)
				assert.Nil(t, fn)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})

	t.Run("resolves matching composio credentials and dispatches batch", func(t *testing.T) {
		ws1 := "ws-1"
		dm := new(MockDataManager)
		exec := createTestExecutor(dm)
		compClient := &stubBatchComposioClient{
			proxyFn: func(_ context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
				assert.Equal(t, "ca_sf_valid", req.ConnectedAccountID)
				assert.Equal(t, "/services/data/v60.0/composite/sobjects/Lead/Email", req.Endpoint)
				return &composio.ExecuteProxyResponse{
					Status: 200,
					Data:   []any{map[string]any{"id": "00Q1", "success": true, "errors": []any{}}},
				}, nil
			},
		}
		compExec := procengine.NewComposioExecutor(compClient, nil, procengine.ComposioExecutorConfig{})
		exec.engineFactory = &EngineFactory{composioExecutor: compExec}

		dm.mock.On("GetActionRegistryFromDB", mock.Anything, "act-sf-batch").Return(&entities.ActionRegistry{
			ID:           "act-sf-batch",
			PackageID:    "pkg-sf",
			ActionConfig: &actionCfg,
		}, nil).Once()
		dm.mock.On("GetActionPackageFromDB", mock.Anything, "pkg-sf").Return(&entities.ActionPackage{
			ID:         "pkg-sf",
			AuthConfig: `{"type":"composio","toolkit":"salesforce"}`,
		}, nil).Once()
		dm.mock.On("GetOrganizationApiKeyByID", mock.Anything, "acct-1").Return(&entities.OrganizationApiKey{
			ID:          "acct-1",
			IsActive:    true,
			PackageID:   "pkg-sf",
			WorkspaceID: &ws1,
			AuthConfig:  strPtr(`{"auth_type":"composio","composio_connected_account_id":"ca_sf_valid","toolkit":"salesforce"}`),
		}, nil).Once()

		fn, err := exec.defaultBatchOutputFunc(context.Background(), makeMsg("ws-1"), &entities.JobCache{WorkspaceID: "ws-1"}, makeNode("acct-1"))
		require.NoError(t, err)
		require.NotNil(t, fn)

		res, err := fn(context.Background(), []BatchOutputItem{
			{RowID: "row-1", Payload: map[string]any{"sobject_type": "Lead", "external_id_field": "Email", "Email": "ada@example.com"}},
		})
		require.NoError(t, err)
		require.Len(t, res, 1)
		assert.NoError(t, res[0].Err)
		assert.Equal(t, "00Q1", res[0].Data.(map[string]any)["id"])
	})
}

type capturingOutputEngine struct {
	mu          sync.Mutex
	seenCellMap map[string]*entities.CellData
}

func (e *capturingOutputEngine) Execute(_ context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	e.mu.Lock()
	e.seenCellMap = make(map[string]*entities.CellData, len(req.CellData))
	for k, v := range req.CellData {
		e.seenCellMap[k] = v
	}
	e.mu.Unlock()
	email := ""
	if cell, ok := req.CellData["col-email"]; ok && cell != nil {
		email, _ = cell.Value.(string)
	}
	return utils.NewCompletedResult("sent:"+email, nil), nil
}

func (e *capturingOutputEngine) GetType() string               { return "out" }
func (e *capturingOutputEngine) Validate(*entities.Node) error { return nil }

func TestExecuteColumnWithOverrides_NilRowCacheFetchesFromDB(t *testing.T) {
	dm := new(MockDataManager)
	exec := newLifecycleTestExecutor(t, dm)
	exec.metricsClient = newTestMetricsClient()
	capEng := &capturingOutputEngine{}
	exec.engineFactory = &EngineFactory{outputEngine: capEng}

	rowID := "row-evicted-1"
	jobID := "job-evicted-1"
	outCfg := `{"action_id":"act-generic-out","input_mapping":{"email":"col-email"},"batch_config":{"enabled":true}}`
	outCol := &entities.TableColumn{
		ID:         "col-out",
		ColumnName: "Out",
		ColumnType: "out",
		OutConfig:  &outCfg,
	}
	jobCache := &entities.JobCache{
		WorkspaceID: "ws-1",
		Columns: map[string]*entities.TableColumn{
			"col-out": outCol,
		},
		CreditsPerAction: map[string]int64{},
	}
	exec.lruCacheManager.SetJobCache(jobID, jobCache)

	// Simulate row LRU eviction before deferred batch fallback runs.
	exec.lruCacheManager.DeleteRowCache(rowID)
	_, hasRowCache := exec.lruCacheManager.GetRowCache(rowID)
	require.False(t, hasRowCache)

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, "act-generic-out").Return(&entities.ActionRegistry{
		ID: "act-generic-out",
	}, nil).Maybe()
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{
		"col-email": {
			ID:               "cell-email-1",
			RowID:            rowID,
			ColumnID:         "col-email",
			ProcessingStatus: entities.CellStatusCompleted,
			Value:            "ada@example.com",
		},
	}, nil).Once()

	msg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{
			JobId:           jobID,
			TableInstanceID: "tbl-1",
			WorkspaceID:     "ws-1",
			RowIDs:          []string{rowID},
		},
	}

	batchFn, err := exec.defaultBatchOutputFunc(context.Background(), msg, jobCache, &entities.Node{
		ID:           "col-out",
		Type:         "out",
		ColumnConfig: &entities.ColumnConfig{ActionID: "act-generic-out"},
	})
	require.NoError(t, err)

	results, err := batchFn(context.Background(), []BatchOutputItem{{RowID: rowID}})
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.NoError(t, results[0].Err)
	assert.Equal(t, "sent:ada@example.com", results[0].Data)
	require.Contains(t, capEng.seenCellMap, "col-email")
	dm.mock.AssertExpectations(t)
}

type noopStaticEngine struct{}

func (noopStaticEngine) Execute(context.Context, *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	return utils.NewCompletedResult("ok", nil), nil
}
func (noopStaticEngine) GetType() string               { return "static" }
func (noopStaticEngine) Validate(*entities.Node) error { return nil }

func TestExecuteWorkflow_CancelledJobFailsEnqueuedDeferredBatchCells(t *testing.T) {
	dm := new(MockDataManager)
	exec := newLifecycleTestExecutor(t, dm)
	exec.metricsClient = &clients.MetricsClient{
		TotalJobs:               prometheus.NewCounter(prometheus.CounterOpts{Name: "tb_total"}),
		CompletedJobs:           prometheus.NewCounter(prometheus.CounterOpts{Name: "tb_completed"}),
		FailedJobs:              prometheus.NewCounter(prometheus.CounterOpts{Name: "tb_failed"}),
		JobDuration:             prometheus.NewHistogram(prometheus.HistogramOpts{Name: "tb_duration"}),
		JobsInProgress:          prometheus.NewGauge(prometheus.GaugeOpts{Name: "tb_in_progress"}),
		ColumnExecutionTotal:    prometheus.NewCounterVec(prometheus.CounterOpts{Name: "tb_col_total"}, []string{"column_type", "status"}),
		ColumnExecutionDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "tb_col_duration"}, []string{"column_type"}),
		ColumnExecutionErrors:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "tb_col_err"}, []string{"column_type", "error_type"}),
	}
	exec.config.EnableParallelRowProcessing = false
	exec.engineFactory = &EngineFactory{staticEngine: noopStaticEngine{}}

	jobID := "job-cancel-batch"
	tableID := "tbl-cancel-batch"
	row1 := "row-1"
	row2 := "row-2"

	outCfg := `{"input_mapping":{"email":"col-email"},"batch_config":{"enabled":true}}`
	outRS := `{"depends_on":["col-email"]}`
	cols := []*entities.TableColumn{
		{ID: "col-email", ColumnName: "Email", ColumnType: "static", ColumnOrder: 1},
		{ID: "col-out", ColumnName: "Batch Out", ColumnType: "out", ColumnOrder: 2, OutConfig: &outCfg, RunSettings: &outRS},
	}

	var batchCalls atomic.Int32
	exec.batchOutputExecutor = func(_ context.Context, _ *entities.WorkflowMessage, _ *entities.Node) (OutputBatchFunc, error) {
		batchCalls.Add(1)
		return func(_ context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
			return nil, nil
		}, nil
	}

	dm.mock.On("GetJobQueueStatus", mock.Anything, jobID).Return(entities.JobStatusQueued, nil).Once()
	dm.mock.On("GetJobQueueStatus", mock.Anything, jobID).Return(entities.JobStatusRunning, nil).Maybe()
	dm.mock.On("StartJob", mock.Anything, jobID, mock.Anything).Return(true, nil).Once()
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, tableID, mock.Anything).Return(nil)
	dm.mock.On("GetTableColumns", mock.Anything, tableID).Return(cols, nil).Once()
	dm.mock.On("GetTableInstance", mock.Anything, tableID).Return(nil, "ws-1", nil).Once()
	dm.mock.On("GetCellsByRowsAndColumns", mock.Anything, []string{row1, row2}, []string(nil)).Return([]*entities.CellData{
		{ID: "c1", RowID: row1, ColumnID: "col-email", ProcessingStatus: entities.CellStatusCompleted, Value: "a@example.com"},
		{ID: "c2", RowID: row2, ColumnID: "col-email", ProcessingStatus: entities.CellStatusCompleted, Value: "b@example.com"},
	}, nil).Once()

	var mu sync.Mutex
	statuses := make([]string, 0)
	var row1OutSaved []entities.CellData
	dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.AnythingOfType("entities.CellData")).
		Run(func(args mock.Arguments) {
			cell := args.Get(1).(entities.CellData)
			if cell.ColumnID == "col-out" && cell.RowID == row1 {
				mu.Lock()
				statuses = append(statuses, cell.ProcessingStatus)
				row1OutSaved = append(row1OutSaved, cell)
				mu.Unlock()
				// Cancel job right after row-1's deferred item is marked processing and enqueued,
				// before row-2 begins.
				if cell.ProcessingStatus == entities.CellStatusProcessing {
					exec.cancelledJobs.Store(jobID, struct{}{})
				}
			}
		}).
		Return(1, nil)
	dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil).Maybe()
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)

	msg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{
			JobId:           jobID,
			TableInstanceID: tableID,
			WorkspaceID:     "ws-1",
			OrganizationID:  "org-1",
			UserID:          "user-1",
			RowIDs:          []string{row1, row2},
		},
	}

	err := exec.ExecuteWorkflow(context.Background(), msg)
	require.NoError(t, err)
	assert.Zero(t, batchCalls.Load(), "cancelled job must skip executeDeferredBatchOutputs")

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []string{entities.CellStatusProcessing, entities.CellStatusFailed}, statuses,
		"enqueued deferred cell must transition from processing to failed on job cancellation")
	require.NotNil(t, row1OutSaved[1].ErrorMessage)
	assert.Contains(t, *row1OutSaved[1].ErrorMessage, "cancelled")

	// Also verify failCancelledDeferredBatches succeeds even if parent ctx is already cancelled.
	t.Run("persists cell failure when ctx is already cancelled", func(t *testing.T) {
		dm2 := new(MockDataManager)
		exec2 := newLifecycleTestExecutor(t, dm2)
		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()

		dm2.mock.On("SaveCellResultVersioned", mock.MatchedBy(func(c context.Context) bool {
			return c.Err() == nil
		}), mock.MatchedBy(func(cell entities.CellData) bool {
			return cell.RowID == "row-ctx" && cell.ColumnID == "col-out" && cell.ProcessingStatus == entities.CellStatusFailed
		})).Return(1, nil).Once()

		collector := &deferredBatchCollector{
			columnOrder: []string{"col-out"},
			columns: map[string]*deferredBatchColumn{
				"col-out": {
					node:  &entities.Node{ID: "col-out"},
					items: []BatchOutputItem{{RowID: "row-ctx"}},
				},
			},
		}
		exec2.failCancelledDeferredBatches(cancelledCtx, msg, collector)
		dm2.mock.AssertExpectations(t)
	})
}

func TestIsEndOfChainBatchEligible_DetectsEncryptedHeaderRef(t *testing.T) {
	const encKey = "0123456789abcdef0123456789abcdef"
	t.Setenv("ENCRYPTION_KEY", encKey)

	encHeader, err := utils.EncryptV1("Bearer {{col-target}}")
	require.NoError(t, err)

	target := entities.Node{
		ID: "col-target",
		ColumnConfig: &entities.ColumnConfig{
			BatchConfig: &entities.BatchConfig{Enabled: true},
		},
	}
	downstream := entities.Node{
		ID: "col-http",
		ColumnConfig: &entities.ColumnConfig{
			HTTPEndpoint: &entities.HTTPEndpointConfig{
				Headers: map[string]string{
					"Authorization": encHeader,
				},
			},
		},
	}

	assert.False(t, IsEndOfChainBatchEligible(&target, []entities.Node{target, downstream}),
		"node referenced inside encrypted http_endpoint.headers must not be treated as end-of-chain")
}
