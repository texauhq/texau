package processor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type mockWFDataManager struct {
	*mocks.MockDataManager
	fns map[string]*data.WorkspaceFunctionRecord
}

func (m *mockWFDataManager) GetWorkspaceFunction(_ context.Context, workspaceID, functionID string) (*data.WorkspaceFunctionRecord, error) {
	rec, ok := m.fns[functionID]
	if !ok || rec.WorkspaceID != workspaceID {
		return nil, errors.New("workspace function not found")
	}
	return rec, nil
}

func TestExecuteWorkspaceFunctionSteps_SequentialChainingAndOutputMapping(t *testing.T) {
	steps := []WorkspaceFunctionStep{
		{
			ID:        "step-1",
			Type:      "transform",
			OutputKey: "normalized",
			Config: map[string]interface{}{
				"template": "https://{{input.domain}}",
			},
		},
		{
			ID:        "step-2",
			Type:      "action",
			OutputKey: "company",
			Config: map[string]interface{}{
				"action_id": "enrich-company",
				"url":       "{{steps.normalized}}",
			},
		},
	}
	outputMapping := map[string]string{
		"companyName": "{{steps.company.name}}",
		"sourceUrl":   "{{steps.normalized}}",
	}

	runner := func(_ context.Context, step WorkspaceFunctionStep, resolvedConfig map[string]interface{}) (interface{}, error) {
		assert.Equal(t, "https://acme.com", resolvedConfig["url"])
		return map[string]interface{}{
			"name": "Acme Corp",
		}, nil
	}

	out, err := ExecuteWorkspaceFunctionSteps(
		context.Background(),
		steps,
		map[string]interface{}{"domain": "acme.com"},
		outputMapping,
		runner,
		0,
	)
	require.NoError(t, err)
	assert.Equal(t, "Acme Corp", out["companyName"])
	assert.Equal(t, "https://acme.com", out["sourceUrl"])
}

func TestExecuteWorkspaceFunctionSteps_EnforcesMaxDepth(t *testing.T) {
	_, err := ExecuteWorkspaceFunctionSteps(
		context.Background(),
		[]WorkspaceFunctionStep{{ID: "s1", Type: "transform", OutputKey: "k"}},
		map[string]interface{}{},
		nil,
		nil,
		maxSubworkflowDepth+1,
	)
	require.Error(t, err)
}

func TestEngineExecute_WorkspaceFunction(t *testing.T) {
	cfg := &entities.Config{}
	logger := clients.NewLogger(cfg)
	dm := &mockWFDataManager{
		MockDataManager: &mocks.MockDataManager{},
		fns: map[string]*data.WorkspaceFunctionRecord{
			"fn-1": {
				ID:          "fn-1",
				WorkspaceID: "ws-1",
				Name:        "Format Domain",
				Slug:        "format-domain",
				IsActive:    true,
				Steps: json.RawMessage(`[
					{"id":"s1","type":"transform","outputKey":"url","config":{"template":"https://{{input.domain}}"}}
				]`),
				OutputMapping: json.RawMessage(`{"normalizedUrl":"{{steps.url}}"}`),
			},
			"fn-inactive": {
				ID:          "fn-inactive",
				WorkspaceID: "ws-1",
				IsActive:    false,
			},
		},
	}

	e := NewEngine(dm, nil, nil, nil, logger, &entities.Config{}, nil, nil, nil, nil)

	res, err := e.Execute(context.Background(), &utils.ExecutionRequest{
		WorkspaceID: "ws-1",
		RowId:       "row-1",
		InputData:   map[string]interface{}{"col-domain": "acme.com"},
		Node: &entities.Node{
			ID:   "col-fn",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				FunctionID:   "fn-1",
				InputMapping: entities.FlexibleStringMap{"domain": "col-domain"},
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, res.Status)
	outMap, ok := res.Value.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "https://acme.com", outMap["normalizedUrl"])

	// Inactive function must fail cleanly
	resInactive, err := e.Execute(context.Background(), &utils.ExecutionRequest{
		WorkspaceID: "ws-1",
		RowId:       "row-1",
		Node: &entities.Node{
			ID:   "col-fn",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				FunctionID: "fn-inactive",
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, entities.CellStatusFailed, resInactive.Status)
	require.Error(t, resInactive.Error)
}

func TestResolveFnConfigMap_RecursesSlicesAndBuildActionStepRequest(t *testing.T) {
	resolved := resolveFnConfigMap(
		map[string]interface{}{
			"action_id": "act-1",
			"items":     []interface{}{"https://{{input.domain}}", map[string]interface{}{"ref": "{{steps.step1}}"}},
			"url":       "{{steps.step1}}",
		},
		map[string]interface{}{"domain": "acme.com"},
		map[string]interface{}{"step1": "https://acme.com/api"},
	)
	items, ok := resolved["items"].([]interface{})
	require.True(t, ok)
	assert.Equal(t, "https://acme.com", items[0])
	assert.Equal(t, map[string]interface{}{"ref": "https://acme.com/api"}, items[1])

	parentReq := &utils.ExecutionRequest{
		WorkspaceID: "ws-1",
		CellData:    map[string]*entities.CellData{"orig": {ColumnID: "orig", Value: "keep"}},
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				FunctionID: "fn-1",
			},
		},
	}
	subReq := buildActionStepRequest(parentReq, "act-1", resolved, 0)
	assert.Equal(t, "act-1", subReq.Node.ColumnConfig.ActionID)
	assert.Empty(t, subReq.Node.ColumnConfig.FunctionID)
	synKey := subReq.Node.ColumnConfig.InputMapping["url"]
	assert.Equal(t, uuid.NewSHA1(uuid.NameSpaceOID, []byte("__wf_step_url")).String(), synKey)
	require.Contains(t, subReq.CellData, synKey)
	assert.Equal(t, "https://acme.com/api", subReq.CellData[synKey].Value)
	assert.Equal(t, "fn-1", parentReq.Node.ColumnConfig.FunctionID)
	assert.NotContains(t, parentReq.CellData, synKey, "parent CellData must not be mutated")

	// Prove buildHTTPRequest resolves the synthetic CellData entry into the outbound HTTP request
	// both for column-id mode and for InputType: "direct" (UUID cell-ref lookup in substitution.go).
	eng := &Engine{logger: clients.NewLogger(&entities.Config{})}
	httpReq, err := eng.buildHTTPRequest(
		context.Background(),
		subReq,
		map[string]interface{}{
			"url":    "https://api.example.com/enrich",
			"method": "GET",
			"query": map[string]interface{}{
				"target": "{{url}}",
			},
		},
		nil,
		nil,
		&entities.ActionRegistry{
			ID: "act-1",
			InputParameterSchema: `[
				{"name":"url","type":"string","input_type":"direct"}
			]`,
		},
		0, "", 0,
	)
	require.NoError(t, err)
	assert.Equal(t, "https://acme.com/api", httpReq.URL.Query().Get("target"))

	// Prove formula step evaluates via pkg/formula
	fOut, err := ExecuteWorkspaceFunctionSteps(
		context.Background(),
		[]WorkspaceFunctionStep{
			{ID: "f1", Type: "formula", OutputKey: "upper", Config: map[string]interface{}{"expression": `UPPER("acme")`}},
		},
		map[string]interface{}{},
		nil,
		nil,
		0,
	)
	require.NoError(t, err)
	assert.Equal(t, "ACME", fOut["upper"])
}

func TestBuildActionStepRequest_UniqueCellIDPerStep(t *testing.T) {
	parentReq := &utils.ExecutionRequest{
		WorkspaceID: "ws-1",
		RowId:       "row-1",
		Node: &entities.Node{
			ID:           "col-1",
			ColumnConfig: &entities.ColumnConfig{FunctionID: "fn-1"},
		},
	}

	step0 := buildActionStepRequest(parentReq, "act-1", map[string]interface{}{"q": "one"}, 0)
	step1 := buildActionStepRequest(parentReq, "act-2", map[string]interface{}{"q": "two"}, 1)

	require.NotNil(t, step0.Node)
	require.NotNil(t, step1.Node)
	assert.NotEmpty(t, step0.Node.ID)
	assert.NotEmpty(t, step1.Node.ID)
	assert.NotEqual(t, parentReq.Node.ID, step0.Node.ID)
	assert.NotEqual(t, parentReq.Node.ID, step1.Node.ID)
	assert.NotEqual(t, step0.Node.ID, step1.Node.ID, "2 action steps must produce 2 distinct Node.IDs (and thus cellIDs)")
	assert.NotEqual(t, step0.RowId+"_"+step0.Node.ID, step1.RowId+"_"+step1.Node.ID)
	_, err := uuid.Parse(step0.Node.ID)
	assert.NoError(t, err)
	_, err = uuid.Parse(step1.Node.ID)
	assert.NoError(t, err)

	// Deterministic for same parent Node.ID and step index
	step0Again := buildActionStepRequest(parentReq, "act-1", map[string]interface{}{"q": "one"}, 0)
	assert.Equal(t, step0.Node.ID, step0Again.Node.ID)

	// Empty parent Node.ID falls back to unique random UUIDs
	emptyParent := &utils.ExecutionRequest{WorkspaceID: "ws-1", RowId: "row-1"}
	e0 := buildActionStepRequest(emptyParent, "act-1", map[string]interface{}{}, 0)
	e1 := buildActionStepRequest(emptyParent, "act-2", map[string]interface{}{}, 1)
	assert.NotEmpty(t, e0.Node.ID)
	assert.NotEmpty(t, e1.Node.ID)
	assert.NotEqual(t, e0.Node.ID, e1.Node.ID)
}

func TestExecuteWorkspaceFunctionSteps_ReferenceStringLimit(t *testing.T) {
	steps := []WorkspaceFunctionStep{{ID: "formula", Type: "formula", Config: map[string]any{"expression": "{{text}}"}}}
	inputs := map[string]any{"text": strings.Repeat("x", (1<<20)+1)}
	got, err := ExecuteWorkspaceFunctionSteps(context.Background(), steps, inputs, nil, nil, 0)
	if err == nil || got != nil {
		t.Error("workspace formula accepted a result above the string limit")
	}
}

func TestExecuteWorkspaceFunctionSteps_StepPanic_ReturnsError(t *testing.T) {
	steps := []WorkspaceFunctionStep{{ID: "callback", Type: "action"}}
	runner := func(context.Context, WorkspaceFunctionStep, map[string]any) (any, error) {
		panic("test callback")
	}
	defer func() {
		if recover() != nil {
			t.Error("step panic escaped workspace function execution")
		}
	}()
	got, err := ExecuteWorkspaceFunctionSteps(context.Background(), steps, nil, nil, runner, 0)
	if err == nil || got != nil {
		t.Errorf("expected a failed workspace function, got %v, %v", got, err)
	}
}
