package output

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type recordingEventPublisher struct {
	events []publishedEvent
}

type publishedEvent struct {
	exchange   string
	routingKey string
	payload    entities.EventPayload
}

func (p *recordingEventPublisher) PublishWithRoutingKey(_ context.Context, exchange, routingKey string, body []byte) error {
	var payload entities.EventPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return err
	}
	p.events = append(p.events, publishedEvent{
		exchange:   exchange,
		routingKey: routingKey,
		payload:    payload,
	})
	return nil
}

func strPtrOut(s string) *string { return &s }

func TestWriteToTable_UpsertAndAutoTriggerAndHopPropagation(t *testing.T) {
	dm := mocks.NewMockDataManager(t)
	pub := &recordingEventPublisher{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	eng := NewEngine(dm, nil, nil, nil, logger, nil, nil)
	eng.SetEventPublisher(pub)

	const (
		srcTableID  = "tbl-src"
		destTableID = "tbl-dest"
		srcEmailCol = "col-src-email"
		srcNameCol  = "col-src-name"
		dedupColID  = "col-dest-email"
		destNameCol = "col-dest-name"
		autoTrigCol = "col-dest-enrich"
		manualCol   = "col-dest-manual"
		destRowID   = "dest-row-1"
	)

	// Target scope validation for dedupKeyColumnId and mapped columns.
	dm.EXPECT().CheckCrossTableTarget(mock.Anything, srcTableID, destTableID, dedupColID).Return(nil).Once()
	dm.EXPECT().CheckCrossTableTarget(mock.Anything, srcTableID, destTableID, destNameCol).Return(nil).Once()

	// Upsert via dedupKeyColumnId returns existing/created row ID.
	dm.EXPECT().UpsertRowByKey(
		mock.Anything,
		srcTableID,
		destTableID,
		dedupColID,
		"alice@acme.com",
		"user-1",
		mock.MatchedBy(func(vals map[string]any) bool {
			return vals[dedupColID] == "alice@acme.com" && vals[destNameCol] == "Alice"
		}),
	).Return(destRowID, true, nil).Once()

	// Destination columns include one auto_trigger processor depending on destNameCol and one manual column.
	dm.EXPECT().GetTableColumns(mock.Anything, destTableID).Return([]*entities.TableColumn{
		{ID: dedupColID, TableInstanceID: destTableID, ColumnType: "static", ColumnOrder: 0},
		{ID: destNameCol, TableInstanceID: destTableID, ColumnType: "static", ColumnOrder: 1},
		{
			ID:              autoTrigCol,
			TableInstanceID: destTableID,
			ColumnType:      "processor",
			ColumnOrder:     2,
			ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["` + destNameCol + `"]}}`),
		},
		{
			ID:              manualCol,
			TableInstanceID: destTableID,
			ColumnType:      "processor",
			ColumnOrder:     3,
			ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":false,"depends_on":["` + destNameCol + `"]}}`),
		},
	}, nil).Once()

	// JobQueue row must be created for the destination auto_trigger column.
	dm.EXPECT().CreateJobQueue(mock.Anything, mock.MatchedBy(func(job *entities.JobQueue) bool {
		return job != nil &&
			job.TableInstanceID == destTableID &&
			job.JobType == "auto_trigger" &&
			job.Status == "queued" &&
			len(job.TargetRows) == 1 && job.TargetRows[0] == destRowID &&
			len(job.TargetColumns) == 1 && job.TargetColumns[0] == autoTrigCol
	})).Return(nil).Once()

	req := &utils.ExecutionRequest{
		JobID:                  "job-src-1",
		RowId:                  "src-row-1",
		TableID:                srcTableID,
		UserID:                 "user-1",
		OrganizationID:         "org-1",
		WorkspaceID:            "ws-1",
		HopDepth:               2, // Current hop is 2 -> next hop propagated must be 3.
		PlanTier:               "teams_plan",
		MaxConcurrentJobs:      12,
		MonthlyCellRunsLimit:   50000,
		MaxCellPayloadBytes:    131072,
		PriorityQueue:          true,
		AgentRestricted:        true,
		AgentApprovedColumnIDs: []string{autoTrigCol},
		AgentGrantID:           "grant-pat-1",
		Node: &entities.Node{
			ID:   "out-wtt",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				Type: "write_to_table",
				WriteToTable: &entities.WriteToTableConfig{
					TargetTableID:    destTableID,
					DedupKeyColumnID: dedupColID,
					ColumnMappings: map[string]string{
						dedupColID:  srcEmailCol,
						destNameCol: srcNameCol,
					},
				},
			},
		},
		CellData: map[string]*entities.CellData{
			srcEmailCol: {Value: "alice@acme.com"},
			srcNameCol:  {Value: "Alice"},
		},
	}

	res, err := eng.Execute(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, entities.CellStatusCompleted, res.Status)

	require.Len(t, pub.events, 1)
	evt := pub.events[0]
	assert.Equal(t, "texau.events", evt.exchange)
	assert.Equal(t, "table.run.priority", evt.routingKey)
	assert.Equal(t, destTableID, evt.payload.TableInstanceID)
	require.NotNil(t, evt.payload.ColumnID)
	assert.Equal(t, autoTrigCol, *evt.payload.ColumnID)
	assert.Equal(t, []string{destRowID}, evt.payload.RowIDs)
	assert.True(t, evt.payload.RunDownstream)
	assert.True(t, evt.payload.AutoTriggerOnly)
	assert.Equal(t, 3, evt.payload.HopDepth)
	assert.Equal(t, "teams_plan", evt.payload.PlanTier)
	assert.Equal(t, 12, evt.payload.MaxConcurrentJobs)
	assert.Equal(t, 50000, evt.payload.MonthlyCellRunsLimit)
	assert.Equal(t, 131072, evt.payload.MaxCellPayloadBytes)
	assert.True(t, evt.payload.PriorityQueue)
	assert.True(t, evt.payload.AgentRestricted)
	assert.Equal(t, []string{autoTrigCol}, evt.payload.AgentApprovedColumnIDs)
	assert.Equal(t, "grant-pat-1", evt.payload.AgentGrantID)
}

func TestWriteToTable_FiveHopCycleGuardRejectsSixthHop(t *testing.T) {
	dm := mocks.NewMockDataManager(t)
	pub := &recordingEventPublisher{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	eng := NewEngine(dm, nil, nil, nil, logger, nil, nil)
	eng.SetEventPublisher(pub)

	// Simulate a 5-hop chain reaching HopDepth=5 (already completed 5 cross-table hops);
	// attempting another Write to Table (hop 6 > 5) must fail immediately with zero DB writes or triggers.
	req := &utils.ExecutionRequest{
		JobID:          "job-hop-5",
		RowId:          "row-5",
		TableID:        "tbl-a",
		UserID:         "user-1",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		HopDepth:       5,
		Node: &entities.Node{
			ID:   "out-wtt-cycle",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				Type: "write_to_table",
				WriteToTable: &entities.WriteToTableConfig{
					TargetTableID:    "tbl-b",
					DedupKeyColumnID: "col-b-key",
					ColumnMappings: map[string]string{
						"col-b-key": "col-a-key",
					},
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-a-key": {Value: "acme.com"},
		},
	}

	res, err := eng.Execute(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, entities.CellStatusFailed, res.Status)
	require.Error(t, res.Error)
	assert.True(t, errors.Is(res.Error, ErrCrossTableHopLimitExceeded) || strings.Contains(strings.ToLower(res.Error.Error()), "hop"),
		"expected hop limit error, got: %v", res.Error)
	assert.Empty(t, pub.events, "must not fire any destination auto_trigger when hop limit exceeded")
}

func TestWriteToTable_MultiHopChainHaltsAfterFifthHop(t *testing.T) {
	dm := mocks.NewMockDataManager(t)
	pub := &recordingEventPublisher{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	eng := NewEngine(dm, nil, nil, nil, logger, nil, nil)
	eng.SetEventPublisher(pub)

	// Allow hops 1..5 (incoming HopDepth 0..4), verify hop 6 (incoming HopDepth 5) halts.
	for hop := 0; hop < MaxCrossTableHopDepth; hop++ {
		srcTbl := "tbl-a"
		dstTbl := "tbl-b"
		if hop%2 == 1 {
			srcTbl, dstTbl = "tbl-b", "tbl-a"
		}
		dm.EXPECT().CheckCrossTableTarget(mock.Anything, srcTbl, dstTbl, "col-key").Return(nil).Once()
		dm.EXPECT().UpsertRowByKey(mock.Anything, srcTbl, dstTbl, "col-key", "k1", "user-1", mock.Anything).Return("r-dst", false, nil).Once()
		dm.EXPECT().GetTableColumns(mock.Anything, dstTbl).Return([]*entities.TableColumn{
			{ID: "col-key", TableInstanceID: dstTbl, ColumnType: "static", ColumnOrder: 0},
			{
				ID:              "col-next-wtt",
				TableInstanceID: dstTbl,
				ColumnType:      "out",
				ColumnOrder:     1,
				OutConfig:       strPtrOut(`{"type":"write_to_table","run_settings":{"auto_trigger":true,"depends_on":["col-key"]}}`),
			},
		}, nil).Once()
		dm.EXPECT().CreateJobQueue(mock.Anything, mock.Anything).Return(nil).Once()

		res, err := eng.Execute(context.Background(), &utils.ExecutionRequest{
			JobID:          "job-chain",
			RowId:          "row-1",
			TableID:        srcTbl,
			UserID:         "user-1",
			OrganizationID: "org-1",
			WorkspaceID:    "ws-1",
			HopDepth:       hop,
			Node: &entities.Node{
				ID:   "wtt",
				Type: "out",
				ColumnConfig: &entities.ColumnConfig{
					Type: "write_to_table",
					WriteToTable: &entities.WriteToTableConfig{
						TargetTableID:    dstTbl,
						DedupKeyColumnID: "col-key",
						ColumnMappings:   map[string]string{"col-key": "src-key"},
					},
				},
			},
			CellData: map[string]*entities.CellData{"src-key": {Value: "k1"}},
		})
		require.NoError(t, err)
		assert.Equal(t, entities.CellStatusCompleted, res.Status)
		assert.Equal(t, hop+1, pub.events[len(pub.events)-1].payload.HopDepth)
	}

	// Now HopDepth == 5 (next hop = 6 > 5): must fail without touching DB or RabbitMQ.
	res, err := eng.Execute(context.Background(), &utils.ExecutionRequest{
		JobID:          "job-chain-6",
		RowId:          "row-1",
		TableID:        "tbl-b",
		UserID:         "user-1",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		HopDepth:       MaxCrossTableHopDepth,
		Node: &entities.Node{
			ID:   "wtt",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				Type: "write_to_table",
				WriteToTable: &entities.WriteToTableConfig{
					TargetTableID:    "tbl-a",
					DedupKeyColumnID: "col-key",
					ColumnMappings:   map[string]string{"col-key": "src-key"},
				},
			},
		},
		CellData: map[string]*entities.CellData{"src-key": {Value: "k1"}},
	})
	require.NoError(t, err)
	assert.Equal(t, entities.CellStatusFailed, res.Status)
	assert.ErrorIs(t, res.Error, ErrCrossTableHopLimitExceeded)
	assert.Len(t, pub.events, MaxCrossTableHopDepth)
}

func TestWriteToTable_ValidateAndEdgeCases(t *testing.T) {
	eng := &Engine{}

	// Valid WriteToTable node passes Validate.
	require.NoError(t, eng.Validate(&entities.Node{
		ID:   "wtt-ok",
		Type: "out",
		ColumnConfig: &entities.ColumnConfig{
			Type: "write_to_table",
			WriteToTable: &WriteToTableConfig{
				TargetTableID:    "tbl-dst",
				DedupKeyColumnID: "col-key",
				ColumnMappings:   map[string]string{"col-key": "col-src"},
				HopDepth:         0,
			},
		},
	}))

	// Missing targetTableId fails Validate.
	assert.Error(t, eng.Validate(&entities.Node{
		ID:   "wtt-no-target",
		Type: "out",
		ColumnConfig: &entities.ColumnConfig{
			Type: "write_to_table",
			WriteToTable: &WriteToTableConfig{
				ColumnMappings: map[string]string{"col-key": "col-src"},
			},
		},
	}))

	// HopDepth > 5 fails Validate.
	err := eng.Validate(&entities.Node{
		ID:   "wtt-deep",
		Type: "out",
		ColumnConfig: &entities.ColumnConfig{
			Type: "write_to_table",
			WriteToTable: &WriteToTableConfig{
				TargetTableID:  "tbl-dst",
				ColumnMappings: map[string]string{"col-key": "col-src"},
				HopDepth:       6,
			},
		},
	})
	assert.ErrorIs(t, err, ErrCrossTableHopLimitExceeded)
}

type failingEventPublisher struct {
	err error
}

func (p *failingEventPublisher) PublishWithRoutingKey(_ context.Context, _, _ string, _ []byte) error {
	return p.err
}

func TestWriteToTable_PublishFailureMarksJobQueueFailed(t *testing.T) {
	dm := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	eng := NewEngine(dm, nil, nil, nil, logger, nil, nil)
	eng.SetEventPublisher(&failingEventPublisher{err: errors.New("broker unavailable")})

	const (
		srcTableID  = "tbl-src"
		destTableID = "tbl-dest"
		dedupColID  = "col-dest-email"
		autoTrigCol = "col-dest-enrich"
		destRowID   = "dest-row-1"
	)

	dm.EXPECT().CheckCrossTableTarget(mock.Anything, srcTableID, destTableID, dedupColID).Return(nil).Once()
	dm.EXPECT().UpsertRowByKey(
		mock.Anything, srcTableID, destTableID, dedupColID, "alice@acme.com", "user-1", mock.Anything,
	).Return(destRowID, true, nil).Once()
	dm.EXPECT().GetTableColumns(mock.Anything, destTableID).Return([]*entities.TableColumn{
		{ID: dedupColID, TableInstanceID: destTableID, ColumnType: "static", ColumnOrder: 0},
		{
			ID:              autoTrigCol,
			TableInstanceID: destTableID,
			ColumnType:      "processor",
			ColumnOrder:     1,
			ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["` + dedupColID + `"]}}`),
		},
	}, nil).Once()

	dm.EXPECT().CreateJobQueue(mock.Anything, mock.AnythingOfType("*entities.JobQueue")).Return(nil).Once()
	dm.EXPECT().UpdateJobQueue(mock.Anything, mock.MatchedBy(func(job entities.JobQueue) bool {
		return job.Status == entities.JobStatusFailed && job.ErrorMessage != nil && strings.Contains(*job.ErrorMessage, "broker unavailable")
	})).Return(nil).Once()

	req := &utils.ExecutionRequest{
		JobID:          "job-src-fail",
		RowId:          "src-row-1",
		TableID:        srcTableID,
		UserID:         "user-1",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		Node: &entities.Node{
			ID:   "out-wtt",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				Type: "write_to_table",
				WriteToTable: &entities.WriteToTableConfig{
					TargetTableID:    destTableID,
					DedupKeyColumnID: dedupColID,
					ColumnMappings:   map[string]string{dedupColID: "col-src-email"},
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-src-email": {Value: "alice@acme.com"},
		},
	}

	res, err := eng.Execute(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, entities.CellStatusFailed, res.Status)
	assert.Error(t, res.Error)
}

func TestExtractDestColumnDeps_IncludesPromptHTTPEndpointAndRunConditions(t *testing.T) {
	col := &entities.TableColumn{
		ID:         "dest-col",
		ColumnType: "processor",
		ProcessorConfig: strPtrOut(`{
			"prompt_config": {
				"user_prompt": "Analyze {{col-prompt-user}}",
				"system_prompt": "Context {{col-prompt-sys}}"
			},
			"http_endpoint": {
				"url": "https://example.com/{{col-http-url}}",
				"headers": {"X-Key": "{{col-http-hdr}}"},
				"query_params": {"q": "{{col-http-qp}}"},
				"path_params": {"id": "{{col-http-pp}}"},
				"body": "{\"name\":\"{{col-http-body}}\"}"
			}
		}`),
	}
	rs := &entities.RunSettings{
		AutoTrigger: true,
		RunConditions: map[string]interface{}{
			"conditions": []interface{}{
				map[string]interface{}{"columnId": "col-rc-direct"},
			},
			"groups": []interface{}{
				map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{"columnId": "col-rc-nested"},
					},
				},
			},
		},
	}

	deps := extractDestColumnDeps(col, rs)
	for _, expected := range []string{
		"col-prompt-user",
		"col-prompt-sys",
		"col-http-url",
		"col-http-hdr",
		"col-http-qp",
		"col-http-pp",
		"col-http-body",
		"col-rc-direct",
		"col-rc-nested",
	} {
		assert.Contains(t, deps, expected)
	}
}

func TestWriteToTable_PrunesOverlappingAutoTriggerTargets(t *testing.T) {
	dm := mocks.NewMockDataManager(t)
	pub := &recordingEventPublisher{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	eng := NewEngine(dm, nil, nil, nil, logger, nil, nil)
	eng.SetEventPublisher(pub)

	const (
		srcTableID  = "tbl-src"
		destTableID = "tbl-dest"
		colW        = "col-dest-w"
		colX        = "col-dest-x"
		colY        = "col-dest-y"
		destRowID   = "dest-row-1"
	)

	dm.EXPECT().CheckCrossTableTarget(mock.Anything, srcTableID, destTableID, colW).Return(nil).Once()
	dm.EXPECT().UpsertRowByKey(
		mock.Anything, srcTableID, destTableID, colW, "alice@acme.com", "user-1", mock.Anything,
	).Return(destRowID, true, nil).Once()

	// X reads W; Y reads W and X. Both have auto_trigger=true.
	// Queuing X already runs Y via X's auto-cascade, so only X may be queued.
	dm.EXPECT().GetTableColumns(mock.Anything, destTableID).Return([]*entities.TableColumn{
		{ID: colW, TableInstanceID: destTableID, ColumnType: "static", ColumnOrder: 0},
		{
			ID:              colX,
			TableInstanceID: destTableID,
			ColumnType:      "processor",
			ColumnOrder:     1,
			ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["` + colW + `"]}}`),
		},
		{
			ID:              colY,
			TableInstanceID: destTableID,
			ColumnType:      "processor",
			ColumnOrder:     2,
			ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["` + colW + `","` + colX + `"]}}`),
		},
	}, nil).Once()

	dm.EXPECT().CreateJobQueue(mock.Anything, mock.MatchedBy(func(job *entities.JobQueue) bool {
		return job != nil && len(job.TargetColumns) == 1 && job.TargetColumns[0] == colX
	})).Return(nil).Once()

	req := &utils.ExecutionRequest{
		JobID:          "job-src-overlap",
		RowId:          "src-row-1",
		TableID:        srcTableID,
		UserID:         "user-1",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		Node: &entities.Node{
			ID:   "out-wtt",
			Type: "out",
			ColumnConfig: &entities.ColumnConfig{
				Type: "write_to_table",
				WriteToTable: &entities.WriteToTableConfig{
					TargetTableID:    destTableID,
					DedupKeyColumnID: colW,
					ColumnMappings:   map[string]string{colW: "col-src-w"},
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-src-w": {Value: "alice@acme.com"},
		},
	}

	res, err := eng.Execute(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, entities.CellStatusCompleted, res.Status)

	require.Len(t, pub.events, 1, "only X should be queued so Y is not executed and billed twice")
	require.NotNil(t, pub.events[0].payload.ColumnID)
	assert.Equal(t, colX, *pub.events[0].payload.ColumnID)
}

func TestFindDestinationAutoTriggerColumns_PrunesDownstreamTargets(t *testing.T) {
	t.Run("prunes Y reached through pure derived intermediate D", func(t *testing.T) {
		cols := []*entities.TableColumn{
			{ID: "W", ColumnType: "static", ColumnOrder: 0},
			{ID: "X", ColumnType: "processor", ColumnOrder: 1, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W"]}}`)},
			{ID: "D", ColumnType: "derived", ColumnOrder: 2, DerivedConfig: strPtrOut(`{"formula":"UPPER({{X}})"}`)},
			{ID: "Y", ColumnType: "processor", ColumnOrder: 3, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W","D"]}}`)},
		}
		assert.Equal(t, []string{"X"}, findDestinationAutoTriggerColumns(cols, []string{"W"}, false))
	})

	t.Run("does not prune Y when non-auto-trigger processor blocks cascade", func(t *testing.T) {
		cols := []*entities.TableColumn{
			{ID: "W", ColumnType: "static", ColumnOrder: 0},
			{ID: "X", ColumnType: "processor", ColumnOrder: 1, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W"]}}`)},
			{ID: "M", ColumnType: "processor", ColumnOrder: 2, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":false,"depends_on":["X"]}}`)},
			{ID: "Y", ColumnType: "processor", ColumnOrder: 3, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W","M"]}}`)},
		}
		assert.Equal(t, []string{"X", "Y"}, findDestinationAutoTriggerColumns(cols, []string{"W"}, false))
	})

	t.Run("prunes Y even when Y has lower ColumnOrder than X", func(t *testing.T) {
		cols := []*entities.TableColumn{
			{ID: "W", ColumnType: "static", ColumnOrder: 0},
			{ID: "Y", ColumnType: "processor", ColumnOrder: 1, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W","X"]}}`)},
			{ID: "X", ColumnType: "processor", ColumnOrder: 2, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W"]}}`)},
		}
		assert.Equal(t, []string{"X"}, findDestinationAutoTriggerColumns(cols, []string{"W"}, false))
	})

	t.Run("keeps independent auto_trigger siblings", func(t *testing.T) {
		cols := []*entities.TableColumn{
			{ID: "W", ColumnType: "static", ColumnOrder: 0},
			{ID: "X", ColumnType: "processor", ColumnOrder: 1, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W"]}}`)},
			{ID: "Z", ColumnType: "processor", ColumnOrder: 2, ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["W"]}}`)},
		}
		assert.Equal(t, []string{"X", "Z"}, findDestinationAutoTriggerColumns(cols, []string{"W"}, false))
	})
}
