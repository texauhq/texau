package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/pkg/formula"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	maxSubworkflowDepth = 5
	maxSubworkflowSteps = 25
)

// WorkspaceFunctionGetter is an optional capability on data.Manager for loading WorkspaceFunction rows.
type WorkspaceFunctionGetter interface {
	GetWorkspaceFunction(ctx context.Context, workspaceID, functionID string) (*data.WorkspaceFunctionRecord, error)
}

// WorkspaceFunctionStep represents one step in a reusable WorkspaceFunction subworkflow.
type WorkspaceFunctionStep struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name,omitempty"`
	Type      string                 `json:"type"` // transform, formula, action, http_endpoint, ai
	OutputKey string                 `json:"outputKey"`
	Config    map[string]interface{} `json:"config"`
}

// StepRunnerFunc executes an external step (e.g., action, http_endpoint, ai) with resolved config.
type StepRunnerFunc func(ctx context.Context, step WorkspaceFunctionStep, resolvedConfig map[string]interface{}) (interface{}, error)

var fnTemplateVarRegex = regexp.MustCompile(`\{\{([a-zA-Z0-9_.-]+)\}\}`)

// ExecuteWorkspaceFunctionSteps executes a WorkspaceFunction's steps sequentially with
// template interpolation across {{input.<key>}} and {{steps.<outputKey>[.<field>]}}.
func ExecuteWorkspaceFunctionSteps(
	ctx context.Context,
	steps []WorkspaceFunctionStep,
	inputs map[string]interface{},
	outputMapping map[string]string,
	runner StepRunnerFunc,
	depth int,
) (output map[string]interface{}, err error) {
	var stepID string
	defer func() {
		if recovered := recover(); recovered != nil {
			output = nil
			err = fmt.Errorf("workspace function step %q panicked (%T)", stepID, recovered)
		}
	}()

	if depth > maxSubworkflowDepth {
		return nil, fmt.Errorf("workspace function max recursion depth (%d) exceeded", maxSubworkflowDepth)
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("workspace function has no steps")
	}
	if len(steps) > maxSubworkflowSteps {
		return nil, fmt.Errorf("workspace function exceeds max steps (%d)", maxSubworkflowSteps)
	}

	stepOutputs := make(map[string]interface{}, len(steps))
	for i, step := range steps {
		stepID = step.ID
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resolved := resolveFnConfigMap(step.Config, inputs, stepOutputs)
		outKey := strings.TrimSpace(step.OutputKey)
		if outKey == "" {
			outKey = fmt.Sprintf("step_%d", i)
		}

		var result interface{}
		switch strings.TrimSpace(step.Type) {
		case "transform":
			result = resolved["template"]
		case "formula":
			if expr, ok := resolved["expression"].(string); ok {
				evalVals := make(map[string]interface{}, len(inputs)+len(stepOutputs))
				for k, v := range inputs {
					evalVals["input."+k] = v
					evalVals[k] = v
				}
				for k, v := range stepOutputs {
					evalVals["steps."+k] = v
				}
				evalRes, err := formula.Evaluate(expr, &formula.EvalContext{Values: evalVals})
				if err != nil {
					return nil, fmt.Errorf("workspace function formula step %q failed: %w", step.ID, err)
				}
				if resultStr, ok := evalRes.(string); ok && len(resultStr) > formula.MaxFormulaStringBytes {
					return nil, fmt.Errorf("workspace function formula step %q exceeds maximum string length (%d bytes)", step.ID, formula.MaxFormulaStringBytes)
				}
				result = evalRes
			} else {
				result = resolved["value"]
			}
		default:
			if runner == nil {
				return nil, fmt.Errorf("no step runner configured for step %q (type %q)", step.ID, step.Type)
			}
			var err error
			result, err = runner(ctx, step, resolved)
			if err != nil {
				return nil, fmt.Errorf("workspace function step %q failed: %w", step.ID, err)
			}
		}
		stepOutputs[outKey] = result
	}

	if len(outputMapping) == 0 {
		return stepOutputs, nil
	}

	finalOut := make(map[string]interface{}, len(outputMapping))
	for k, expr := range outputMapping {
		finalOut[k] = resolveFnTemplateValue(expr, inputs, stepOutputs)
	}
	return finalOut, nil
}

func resolveFnConfigMap(cfg map[string]interface{}, inputs map[string]interface{}, stepOutputs map[string]interface{}) map[string]interface{} {
	if len(cfg) == 0 {
		return map[string]interface{}{}
	}
	out := make(map[string]interface{}, len(cfg))
	for k, v := range cfg {
		out[k] = resolveFnConfigValue(v, inputs, stepOutputs)
	}
	return out
}

func resolveFnConfigValue(v interface{}, inputs map[string]interface{}, stepOutputs map[string]interface{}) interface{} {
	switch typed := v.(type) {
	case string:
		return resolveFnTemplateValue(typed, inputs, stepOutputs)
	case map[string]interface{}:
		return resolveFnConfigMap(typed, inputs, stepOutputs)
	case []interface{}:
		out := make([]interface{}, len(typed))
		for i, item := range typed {
			out[i] = resolveFnConfigValue(item, inputs, stepOutputs)
		}
		return out
	default:
		return v
	}
}

func resolveFnTemplateValue(expr string, inputs map[string]interface{}, stepOutputs map[string]interface{}) interface{} {
	trimmed := strings.TrimSpace(expr)
	if strings.HasPrefix(trimmed, "{{") && strings.HasSuffix(trimmed, "}}") && strings.Count(trimmed, "{{") == 1 {
		path := strings.TrimSuffix(strings.TrimPrefix(trimmed, "{{"), "}}")
		if val, ok := lookupFnTemplatePath(strings.TrimSpace(path), inputs, stepOutputs); ok {
			return val
		}
	}
	return interpolateFnString(expr, inputs, stepOutputs)
}

func interpolateFnString(tmpl string, inputs map[string]interface{}, stepOutputs map[string]interface{}) string {
	return fnTemplateVarRegex.ReplaceAllStringFunc(tmpl, func(match string) string {
		path := strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}")
		if val, ok := lookupFnTemplatePath(strings.TrimSpace(path), inputs, stepOutputs); ok && val != nil {
			return fmt.Sprintf("%v", val)
		}
		return match
	})
}

func lookupFnTemplatePath(path string, inputs map[string]interface{}, stepOutputs map[string]interface{}) (interface{}, bool) {
	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return nil, false
	}
	var current interface{}
	switch parts[0] {
	case "input":
		current = inputs
	case "steps":
		current = stepOutputs
	default:
		return nil, false
	}
	for _, part := range parts[1:] {
		m, ok := current.(map[string]interface{})
		if !ok {
			return nil, false
		}
		val, exists := m[part]
		if !exists {
			return nil, false
		}
		current = val
	}
	return current, true
}

func (e *Engine) executeWorkspaceFunction(ctx context.Context, req *utils.ExecutionRequest, functionID string) (*utils.ExecutionResult, error) {
	getter, ok := e.dataManager.(WorkspaceFunctionGetter)
	if !ok {
		return utils.NewFailedResult(fmt.Errorf("workspace function lookup is not supported by dataManager")), nil
	}
	fnRec, err := getter.GetWorkspaceFunction(ctx, req.WorkspaceID, functionID)
	if err != nil {
		return utils.NewFailedResult(fmt.Errorf("failed to load workspace function %s: %w", functionID, err)), nil
	}
	if !fnRec.IsActive {
		return utils.NewFailedResult(fmt.Errorf("workspace function %s is inactive", functionID)), nil
	}

	var steps []WorkspaceFunctionStep
	if err := json.Unmarshal(fnRec.Steps, &steps); err != nil {
		return utils.NewFailedResult(fmt.Errorf("invalid workspace function steps: %w", err)), nil
	}

	outputMapping := map[string]string{}
	if len(fnRec.OutputMapping) > 0 {
		var rawMap map[string]interface{}
		if err := json.Unmarshal(fnRec.OutputMapping, &rawMap); err == nil {
			for k, v := range rawMap {
				if s, ok := v.(string); ok {
					outputMapping[k] = s
				}
			}
		}
	}

	inputs := make(map[string]interface{})
	for k, v := range req.InputData {
		inputs[k] = v
	}
	for k, cell := range req.CellData {
		if cell != nil {
			inputs[k] = cell.Value
		}
	}
	if req.Node != nil && req.Node.ColumnConfig != nil {
		for k, src := range req.Node.ColumnConfig.InputMapping {
			if val, exists := inputs[src]; exists {
				inputs[k] = val
			} else if _, already := inputs[k]; !already {
				inputs[k] = src
			}
		}
	}

	stepIdx := 0
	runner := func(stepCtx context.Context, step WorkspaceFunctionStep, resolvedCfg map[string]interface{}) (interface{}, error) {
		currentIdx := stepIdx
		stepIdx++
		switch strings.TrimSpace(step.Type) {
		case "http_endpoint":
			rawCfg, err := json.Marshal(resolvedCfg)
			if err != nil {
				return nil, err
			}
			var httpCfg entities.HTTPEndpointConfig
			if err := json.Unmarshal(rawCfg, &httpCfg); err != nil {
				return nil, err
			}
			subReq := *req
			if req.Node != nil {
				nodeCopy := *req.Node
				nodeCopy.ID = stepNodeID(nodeCopy.ID, currentIdx)
				subReq.Node = &nodeCopy
			} else {
				subReq.Node = &entities.Node{ID: stepNodeID("", currentIdx)}
			}
			res, err := e.executeHTTPEndpoint(stepCtx, &subReq, &httpCfg)
			if err != nil {
				return nil, err
			}
			if res.Status != entities.CellStatusCompleted {
				if res.Error != nil {
					return nil, res.Error
				}
				return nil, fmt.Errorf("http_endpoint step failed with status %s", res.Status)
			}
			return res.Value, nil
		case "action":
			actionID, _ := resolvedCfg["action_id"].(string)
			if strings.TrimSpace(actionID) == "" {
				return nil, fmt.Errorf("action step %q missing action_id", step.ID)
			}
			subReq := buildActionStepRequest(req, actionID, resolvedCfg, currentIdx)
			res, err := e.executeAPICall(stepCtx, subReq, actionID)
			if err != nil {
				return nil, err
			}
			if res.Status != entities.CellStatusCompleted {
				if res.Error != nil {
					return nil, res.Error
				}
				return nil, fmt.Errorf("action step failed with status %s", res.Status)
			}
			return res.Value, nil
		default:
			return nil, fmt.Errorf("unsupported workspace function step type %q", step.Type)
		}
	}

	out, err := ExecuteWorkspaceFunctionSteps(ctx, steps, inputs, outputMapping, runner, 0)
	if err != nil {
		return utils.NewFailedResult(err), nil
	}
	return utils.NewCompletedResult(out, nil), nil
}

func stepNodeID(parentNodeID string, stepIdx int) string {
	if parentNodeID != "" {
		return uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("%s:step:%d", parentNodeID, stepIdx))).String()
	}
	return uuid.NewString()
}

// buildActionStepRequest deep-clones req, its CellData, Node, and ColumnConfig so an action
// step receives synthetic CellData entries for resolved step inputs (which buildHTTPRequest
// reads via InputMapping -> CellData) without mutating the parent request.
func buildActionStepRequest(req *utils.ExecutionRequest, actionID string, resolvedCfg map[string]interface{}, stepIdx int) *utils.ExecutionRequest {
	subReq := *req

	cellData := make(map[string]*entities.CellData, len(req.CellData)+len(resolvedCfg))
	for k, c := range req.CellData {
		if c != nil {
			cp := *c
			cellData[k] = &cp
		}
	}

	inputData := make(map[string]any, len(req.InputData)+len(resolvedCfg))
	for k, v := range req.InputData {
		inputData[k] = v
	}

	inputMapping := entities.FlexibleStringMap{}
	injectStepInput := func(k string, v interface{}) {
		if v == nil {
			return
		}
		synKey := uuid.NewSHA1(uuid.NameSpaceOID, []byte("__wf_step_"+k)).String()
		cell := &entities.CellData{
			ColumnID:         synKey,
			Value:            v,
			ProcessingStatus: entities.CellStatusCompleted,
		}
		if s, ok := v.(string); ok {
			cell.ValueText = &s
		}
		cellData[synKey] = cell
		inputMapping[k] = synKey
		inputData[k] = v
	}

	if rawMap, ok := resolvedCfg["input_mapping"].(map[string]interface{}); ok {
		for k, v := range rawMap {
			injectStepInput(k, v)
		}
	}
	for k, v := range resolvedCfg {
		if k == "action_id" || k == "input_mapping" || k == "output_mapping" {
			continue
		}
		if _, exists := inputMapping[k]; !exists {
			injectStepInput(k, v)
		}
	}
	subReq.CellData = cellData
	subReq.InputData = inputData

	var nodeCopy entities.Node
	if req.Node != nil {
		nodeCopy = *req.Node
	}
	nodeCopy.ID = stepNodeID(nodeCopy.ID, stepIdx)
	var colCfgCopy entities.ColumnConfig
	if nodeCopy.ColumnConfig != nil {
		colCfgCopy = *nodeCopy.ColumnConfig
	}
	colCfgCopy.ActionID = actionID
	colCfgCopy.FunctionID = ""
	colCfgCopy.InputMapping = inputMapping
	nodeCopy.ColumnConfig = &colCfgCopy
	subReq.Node = &nodeCopy
	return &subReq
}
