package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	procengine "github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// DefaultOutputBatchSize is the default maximum number of rows combined into a single
// batched external output call (matches backend DefaultMaxRowsPerBatch = 100).
const DefaultOutputBatchSize = 100

// MaxOutputBatchSize is the hard upper bound on rows combined into a single batched
// external output call. Callers passing a larger maxBatchSize are clamped to this limit.
const MaxOutputBatchSize = 100

// BatchOutputItem represents a single row's resolved payload queued for a batched output call.
type BatchOutputItem struct {
	RowID   string
	Payload map[string]any
}

// BatchOutputResult represents the fanned-out per-row outcome from a batched output call.
// Partial failures are represented by setting Err on only the affected rows while other rows
// in the same chunk succeed with Data populated and Err == nil.
type BatchOutputResult struct {
	RowID string
	Data  any
	Err   error
}

// OutputBatchFunc executes one batched external call (e.g., Google Sheets batchUpdate or
// Composio proxy Salesforce SObject Collections) for a single chunk of rows.
type OutputBatchFunc func(ctx context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error)

// IsEndOfChainBatchEligible reports whether node is eligible for single-message cross-row
// output batching. A node is eligible if and only if:
//  1. It has batch_config.enabled == true, AND
//  2. No other node in allNodes depends on it (zero downstream dependents).
func IsEndOfChainBatchEligible(node *entities.Node, allNodes []entities.Node) bool {
	if node == nil || strings.TrimSpace(node.ID) == "" {
		return false
	}
	if node.ColumnConfig == nil || node.ColumnConfig.BatchConfig == nil || !node.ColumnConfig.BatchConfig.Enabled {
		return false
	}

	targetID := node.ID
	placeholder := "{{" + targetID + "}}"

	nodeTriggers := make(map[string]struct{})
	if node.RunSettings != nil {
		for _, trig := range node.RunSettings.TriggerColumns {
			if trig != "" && trig != targetID {
				nodeTriggers[trig] = struct{}{}
			}
		}
	}

	for i := range allNodes {
		other := &allNodes[i]
		if other.ID == targetID {
			continue
		}
		if _, triggered := nodeTriggers[other.ID]; triggered {
			return false
		}
		if nodeDependsOn(other, targetID, placeholder) {
			return false
		}
	}

	return true
}

func nodeDependsOn(other *entities.Node, targetID, placeholder string) bool {
	if other.ParentColumnID != nil && *other.ParentColumnID == targetID {
		return true
	}

	if other.RunSettings != nil {
		for _, dep := range other.RunSettings.DependsOn {
			if dep == targetID {
				return true
			}
		}
		if runConditionsDependsOn(other.RunSettings.RunConditions, targetID) {
			return true
		}
	}

	if other.ColumnConfig != nil {
		for _, mapped := range other.ColumnConfig.InputMapping {
			if mapped == targetID || containsTemplateRef(mapped, targetID, placeholder) {
				return true
			}
		}
		if containsTemplateRef(other.ColumnConfig.Formula, targetID, placeholder) {
			return true
		}
		if pc := other.ColumnConfig.PromptConfig; pc != nil {
			if containsTemplateRef(pc.UserPrompt, targetID, placeholder) || containsTemplateRef(pc.SystemPrompt, targetID, placeholder) {
				return true
			}
		}
		if ep := other.ColumnConfig.HTTPEndpoint; ep != nil {
			if containsTemplateRef(ep.URL, targetID, placeholder) || containsTemplateRef(string(ep.Body), targetID, placeholder) {
				return true
			}
			for _, v := range ep.Headers {
				if utils.IsEncrypted(v) {
					if decrypted, err := utils.DecryptStrict(v); err == nil {
						v = decrypted
					}
				}
				if containsTemplateRef(v, targetID, placeholder) {
					return true
				}
			}
			for _, v := range ep.QueryParams {
				if containsTemplateRef(v, targetID, placeholder) {
					return true
				}
			}
			for _, v := range ep.PathParams {
				if containsTemplateRef(v, targetID, placeholder) {
					return true
				}
			}
		}
		if wtt := other.ColumnConfig.WriteToTable; wtt != nil {
			for _, mapped := range wtt.ColumnMappings {
				if mapped == targetID || containsTemplateRef(mapped, targetID, placeholder) {
					return true
				}
			}
		}
	}

	return false
}

func containsTemplateRef(s, targetID, placeholder string) bool {
	if s == "" || !strings.Contains(s, targetID) {
		return false
	}
	if strings.Contains(s, placeholder) || strings.Contains(s, "{{"+targetID+"?}}") {
		return true
	}
	start := 0
	for {
		open := strings.Index(s[start:], "{{")
		if open < 0 {
			return false
		}
		open += start + 2
		closeIdx := strings.Index(s[open:], "}}")
		if closeIdx < 0 {
			return false
		}
		inner := strings.TrimSpace(s[open : open+closeIdx])
		inner = strings.TrimSpace(strings.TrimSuffix(inner, "?"))
		if inner == targetID {
			return true
		}
		start = open + closeIdx + 2
	}
}

func runConditionsDependsOn(cond any, targetID string) bool {
	if cond == nil || targetID == "" {
		return false
	}
	placeholder := "{{" + targetID + "}}"
	switch v := cond.(type) {
	case string:
		if containsTemplateRef(v, targetID, placeholder) {
			return true
		}
		trimmed := strings.TrimSpace(v)
		if strings.HasPrefix(trimmed, "{") {
			var parsed map[string]any
			if json.Unmarshal([]byte(trimmed), &parsed) == nil {
				return runConditionsMapDependsOn(parsed, targetID)
			}
		}
		return false
	case map[string]any:
		return runConditionsMapDependsOn(v, targetID)
	case []any:
		for _, elem := range v {
			if runConditionsDependsOn(elem, targetID) {
				return true
			}
		}
		return false
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return false
		}
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return false
		}
		return runConditionsDependsOn(decoded, targetID)
	}
}

func runConditionsMapDependsOn(m map[string]any, targetID string) bool {
	for k, val := range m {
		if k == "columnId" || k == "column_id" {
			if s, ok := val.(string); ok && strings.TrimSpace(s) == targetID {
				return true
			}
		}
		if runConditionsDependsOn(val, targetID) {
			return true
		}
	}
	return false
}

// ExecuteOutputBatch chunks items into batches of up to maxBatchSize (defaulting to
// DefaultOutputBatchSize = 100 when <= 0), invokes fn once per chunk, fans out per-row
// success and partial-error results in input order, and respects ctx.Done() between chunks.
func ExecuteOutputBatch(
	ctx context.Context,
	items []BatchOutputItem,
	maxBatchSize int,
	fn OutputBatchFunc,
) ([]BatchOutputResult, error) {
	if len(items) == 0 {
		return nil, nil
	}
	if fn == nil {
		return nil, errors.New("output batch function is required")
	}
	if maxBatchSize <= 0 {
		maxBatchSize = DefaultOutputBatchSize
	} else if maxBatchSize > MaxOutputBatchSize {
		maxBatchSize = MaxOutputBatchSize
	}

	results := make([]BatchOutputResult, 0, len(items))

	for start := 0; start < len(items); start += maxBatchSize {
		if err := ctx.Err(); err != nil {
			for _, remaining := range items[start:] {
				results = append(results, BatchOutputResult{
					RowID: remaining.RowID,
					Err:   err,
				})
			}
			return results, err
		}

		end := start + maxBatchSize
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]

		chunkResults, chunkErr := fn(ctx, chunk)

		byRowID := make(map[string]BatchOutputResult, len(chunkResults))
		for _, r := range chunkResults {
			byRowID[r.RowID] = r
		}

		for _, item := range chunk {
			if r, ok := byRowID[item.RowID]; ok {
				results = append(results, r)
				continue
			}
			if chunkErr != nil {
				results = append(results, BatchOutputResult{
					RowID: item.RowID,
					Err:   chunkErr,
				})
				continue
			}
			results = append(results, BatchOutputResult{
				RowID: item.RowID,
				Err:   fmt.Errorf("missing batch output result for row %s", item.RowID),
			})
		}

		if chunkErr != nil && (errors.Is(chunkErr, context.Canceled) || errors.Is(chunkErr, context.DeadlineExceeded)) {
			for _, remaining := range items[end:] {
				results = append(results, BatchOutputResult{
					RowID: remaining.RowID,
					Err:   chunkErr,
				})
			}
			return results, chunkErr
		}
	}

	return results, nil
}

// MapSalesforceCollectionsResponse maps a Salesforce SObject Collections HTTP 200 response
// array strictly by positional index onto chunk.
//
// Salesforce returns HTTP 200 even when individual records fail (success: false, errors: [...]).
// This mapper enforces len(records) == len(chunk) so silent row misalignment never happens,
// and converts any record with success != true into a per-row BatchOutputResult.Err while
// preserving successful rows in the same chunk.
func MapSalesforceCollectionsResponse(
	chunk []BatchOutputItem,
	records []map[string]any,
) ([]BatchOutputResult, error) {
	if len(records) != len(chunk) {
		return nil, fmt.Errorf(
			"salesforce collections response length mismatch: expected %d records, got %d",
			len(chunk),
			len(records),
		)
	}

	results := make([]BatchOutputResult, len(chunk))
	for i, item := range chunk {
		rec := records[i]
		success, ok := rec["success"].(bool)
		if ok && success {
			results[i] = BatchOutputResult{
				RowID: item.RowID,
				Data:  rec,
			}
			continue
		}

		errMsg := extractSalesforceRecordErrors(rec)
		results[i] = BatchOutputResult{
			RowID: item.RowID,
			Err:   errors.New(errMsg),
		}
	}

	return results, nil
}

func extractSalesforceRecordErrors(rec map[string]any) string {
	if rec == nil {
		return "salesforce record returned nil response"
	}

	rawErrors, exists := rec["errors"]
	if !exists || rawErrors == nil {
		return "salesforce record failed without error details"
	}

	var msgs []string
	appendErrEntry := func(entry any) {
		switch e := entry.(type) {
		case map[string]any:
			code, _ := e["statusCode"].(string)
			msg, _ := e["message"].(string)
			code = strings.TrimSpace(code)
			msg = strings.TrimSpace(msg)
			switch {
			case code != "" && msg != "":
				msgs = append(msgs, fmt.Sprintf("%s: %s", code, msg))
			case msg != "":
				msgs = append(msgs, msg)
			case code != "":
				msgs = append(msgs, code)
			}
		case string:
			if trimmed := strings.TrimSpace(e); trimmed != "" {
				msgs = append(msgs, trimmed)
			}
		default:
			if formatted := strings.TrimSpace(fmt.Sprintf("%v", e)); formatted != "" {
				msgs = append(msgs, formatted)
			}
		}
	}

	switch errs := rawErrors.(type) {
	case []any:
		for _, entry := range errs {
			appendErrEntry(entry)
		}
	case []map[string]any:
		for _, entry := range errs {
			appendErrEntry(entry)
		}
	case []string:
		for _, entry := range errs {
			appendErrEntry(entry)
		}
	case string:
		appendErrEntry(errs)
	default:
		appendErrEntry(errs)
	}

	if len(msgs) == 0 {
		return "salesforce record failed without error details"
	}
	return strings.Join(msgs, "; ")
}

// deferredBatchColumn holds the node metadata and queued row payloads for one end-of-chain
// batch-eligible output column during a workflow job.
type deferredBatchColumn struct {
	node  *entities.Node
	items []BatchOutputItem
}

// deferredBatchCollector safely collects per-row payloads across parallel row workers for
// all end-of-chain batch-eligible columns in a single job.
type deferredBatchCollector struct {
	mu          sync.Mutex
	columnOrder []string
	columns     map[string]*deferredBatchColumn
}

func (c *deferredBatchCollector) hasColumn(columnID string) bool {
	if c == nil {
		return false
	}
	_, ok := c.columns[columnID]
	return ok
}

func (c *deferredBatchCollector) enqueue(columnID string, item BatchOutputItem) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if col, ok := c.columns[columnID]; ok {
		col.items = append(col.items, item)
	}
}

func (c *deferredBatchCollector) snapshot(columnID string) (*entities.Node, []BatchOutputItem) {
	if c == nil {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	col, ok := c.columns[columnID]
	if !ok {
		return nil, nil
	}
	itemsCopy := make([]BatchOutputItem, len(col.items))
	copy(itemsCopy, col.items)
	return col.node, itemsCopy
}

// buildNodesFromJobCache converts all TableColumns in jobCache into entities.Node values
// so dependency and batch-eligibility checks can inspect ColumnConfig and RunSettings.
//
// resolveActionBatch (optional) supplies the action-level batch_config for a column's actionId;
// it is used only when the column's own batch_config is absent (column config overrides action config).
func buildNodesFromJobCache(jobCache *entities.JobCache, resolveActionBatch func(actionID string) *entities.BatchConfig) ([]entities.Node, map[string]*entities.Node) {
	if jobCache == nil || len(jobCache.Columns) == 0 {
		return nil, nil
	}
	allNodes := make([]entities.Node, 0, len(jobCache.Columns))
	nodeByID := make(map[string]*entities.Node, len(jobCache.Columns))
	for _, col := range jobCache.Columns {
		if col == nil {
			continue
		}
		node := entities.Node{
			ID:             col.ID,
			Name:           col.ColumnName,
			Type:           col.ColumnType,
			ParentColumnID: col.ParentColumnID,
		}
		cfg, _, _, _ := parseColumnConfigRaw(col)
		cfg = applyColumnConfigOverrides(cfg, col)
		if resolveActionBatch != nil && cfg != nil && cfg.BatchConfig == nil && cfg.ActionID != "" {
			cfg.BatchConfig = resolveActionBatch(cfg.ActionID)
		}
		node.ColumnConfig = cfg
		if col.WebhookConfigId != nil && *col.WebhookConfigId != "" {
			node.WebhookID = *col.WebhookConfigId
		}
		if col.RunSettings != nil && *col.RunSettings != "" {
			var rs entities.RunSettings
			if err := json.Unmarshal([]byte(*col.RunSettings), &rs); err == nil {
				node.RunSettings = &rs
			}
		}
		allNodes = append(allNodes, node)
	}
	for i := range allNodes {
		nodeByID[allNodes[i].ID] = &allNodes[i]
	}
	return allNodes, nodeByID
}

// ParseActionBatchConfig extracts the optional "batch_config" object from an ActionRegistry
// actionConfig JSON string. Returns nil when absent or malformed.
func ParseActionBatchConfig(actionConfigJSON string) *entities.BatchConfig {
	if strings.TrimSpace(actionConfigJSON) == "" {
		return nil
	}
	var wrapper struct {
		BatchConfig *entities.BatchConfig `json:"batch_config"`
	}
	if err := json.Unmarshal([]byte(actionConfigJSON), &wrapper); err != nil {
		return nil
	}
	return wrapper.BatchConfig
}

// initDeferredBatches scans jobCache.ColumnSequence for end-of-chain batch-eligible columns.
// Returns nil when no columns qualify so normal workflows incur zero overhead.
func initDeferredBatches(jobCache *entities.JobCache, resolveActionBatch func(actionID string) *entities.BatchConfig) *deferredBatchCollector {
	if jobCache == nil || len(jobCache.ColumnSequence) == 0 {
		return nil
	}
	allNodes, nodeByID := buildNodesFromJobCache(jobCache, resolveActionBatch)
	if len(allNodes) == 0 {
		return nil
	}

	collector := &deferredBatchCollector{
		columns: make(map[string]*deferredBatchColumn),
	}
	for _, colID := range jobCache.ColumnSequence {
		node := nodeByID[colID]
		// A column whose config has conflicting keys is not batched: it runs per row, where
		// executeColumnWithOverrides fails its cell.
		if col := jobCache.Columns[colID]; col != nil && columnConfigKeysError(col) != nil {
			continue
		}
		if IsEndOfChainBatchEligible(node, allNodes) {
			collector.columnOrder = append(collector.columnOrder, colID)
			collector.columns[colID] = &deferredBatchColumn{node: node}
		}
	}
	if len(collector.columnOrder) == 0 {
		return nil
	}
	return collector
}

var salesforceIdentifierRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ExecuteSalesforceCollectionsBatch executes a single Salesforce SObject Collections proxy
// batch via ComposioExecutor (allOrNone: false) and fans out per-row outcomes strictly by
// positional index via MapSalesforceCollectionsResponse.
//
// Rows are validated against Salesforce identifier rules and partitioned by
// (sobject_type, external_id_field) so heterogeneous chunks never misroute rows.
func ExecuteSalesforceCollectionsBatch(
	ctx context.Context,
	exec *procengine.ComposioExecutor,
	workspaceID string,
	connectedAccountID string,
	endpoint string,
	method string,
	sobjectType string,
	chunk []BatchOutputItem,
) ([]BatchOutputResult, error) {
	if exec == nil {
		return nil, errors.New("Composio is not configured (set COMPOSIO_API_KEY)") //nolint:staticcheck // user-facing message
	}
	if len(chunk) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(method) == "" {
		method = "POST"
	}

	needsSObjectType := strings.Contains(endpoint, "{{sobject_type}}")
	needsExternalIDField := strings.Contains(endpoint, "{{external_id_field}}")

	type sfBatchKey struct {
		sobjectType     string
		externalIDField string
	}
	type sfBatchGroup struct {
		key     sfBatchKey
		indices []int
		items   []BatchOutputItem
		records []map[string]any
	}

	results := make([]BatchOutputResult, len(chunk))
	groupOrder := make([]sfBatchKey, 0, 1)
	groups := make(map[sfBatchKey]*sfBatchGroup)
	hasRowErr := false

	for i, item := range chunk {
		rowSObject, rowExtID, rowErr := extractAndValidateSalesforceBatchMeta(item.Payload, sobjectType, needsSObjectType, needsExternalIDField)
		if rowErr != nil {
			results[i] = BatchOutputResult{RowID: item.RowID, Err: rowErr}
			hasRowErr = true
			continue
		}

		rec, recErr := salesforceRowRecord(item.Payload)
		if recErr != nil {
			results[i] = BatchOutputResult{RowID: item.RowID, Err: recErr}
			hasRowErr = true
			continue
		}
		if rowSObject != "" {
			if _, hasAttr := rec["attributes"]; !hasAttr {
				rec["attributes"] = map[string]any{"type": rowSObject}
			}
		}

		key := sfBatchKey{sobjectType: rowSObject, externalIDField: rowExtID}
		g, ok := groups[key]
		if !ok {
			g = &sfBatchGroup{key: key}
			groups[key] = g
			groupOrder = append(groupOrder, key)
		}
		g.indices = append(g.indices, i)
		g.items = append(g.items, item)
		g.records = append(g.records, rec)
	}

	upperMethod := strings.ToUpper(strings.TrimSpace(method))
	var abortErr error

	for _, key := range groupOrder {
		g := groups[key]
		if abortErr != nil {
			for idxPos, origIdx := range g.indices {
				results[origIdx] = BatchOutputResult{RowID: g.items[idxPos].RowID, Err: abortErr}
			}
			continue
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			abortErr = ctxErr
			for idxPos, origIdx := range g.indices {
				results[origIdx] = BatchOutputResult{RowID: g.items[idxPos].RowID, Err: ctxErr}
			}
			continue
		}

		groupEndpoint := endpoint
		if key.sobjectType != "" {
			groupEndpoint = strings.ReplaceAll(groupEndpoint, "{{sobject_type}}", url.PathEscape(key.sobjectType))
		}
		if key.externalIDField != "" {
			groupEndpoint = strings.ReplaceAll(groupEndpoint, "{{external_id_field}}", url.PathEscape(key.externalIDField))
		}
		if strings.Contains(groupEndpoint, "{{") || strings.Contains(groupEndpoint, "}}") {
			err := fmt.Errorf("unresolved placeholder in Salesforce collections endpoint %q", groupEndpoint)
			if len(groupOrder) == 1 && !hasRowErr {
				return nil, err
			}
			for idxPos, origIdx := range g.indices {
				results[origIdx] = BatchOutputResult{RowID: g.items[idxPos].RowID, Err: err}
			}
			continue
		}

		resp, err := exec.ExecuteComposioProxy(ctx, workspaceID, connectedAccountID, composio.ExecuteProxyRequest{
			Endpoint: groupEndpoint,
			Method:   upperMethod,
			Body: map[string]any{
				"allOrNone": false,
				"records":   g.records,
			},
		})
		if err != nil {
			if len(groupOrder) == 1 && !hasRowErr {
				return nil, err
			}
			for idxPos, origIdx := range g.indices {
				results[origIdx] = BatchOutputResult{RowID: g.items[idxPos].RowID, Err: err}
			}
			if errors.Is(err, procengine.ErrComposioRateLimited) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				abortErr = err
			}
			continue
		}

		sfRecords, err := coerceSalesforceCollectionsRecords(resp.Data)
		if err != nil {
			if len(groupOrder) == 1 && !hasRowErr {
				return nil, err
			}
			for idxPos, origIdx := range g.indices {
				results[origIdx] = BatchOutputResult{RowID: g.items[idxPos].RowID, Err: err}
			}
			continue
		}

		groupResults, err := MapSalesforceCollectionsResponse(g.items, sfRecords)
		if err != nil {
			if len(groupOrder) == 1 && !hasRowErr {
				return nil, err
			}
			for idxPos, origIdx := range g.indices {
				results[origIdx] = BatchOutputResult{RowID: g.items[idxPos].RowID, Err: err}
			}
			continue
		}

		for idxPos, origIdx := range g.indices {
			results[origIdx] = groupResults[idxPos]
		}
	}

	return results, abortErr
}

func extractAndValidateSalesforceBatchMeta(
	payload map[string]any,
	defaultSObjectType string,
	needsSObjectType bool,
	needsExternalIDField bool,
) (string, string, error) {
	var rowSObject string
	if payload != nil {
		if raw, exists := payload["sobject_type"]; exists && raw != nil {
			s, ok := raw.(string)
			if !ok {
				return "", "", fmt.Errorf("invalid sobject_type: expected string, got %T", raw)
			}
			rowSObject = s
		}
	}
	if rowSObject == "" {
		rowSObject = defaultSObjectType
	}
	if rowSObject == "" {
		if needsSObjectType {
			return "", "", errors.New("missing sobject_type for Salesforce collections batch")
		}
	} else if !salesforceIdentifierRegex.MatchString(rowSObject) {
		return "", "", fmt.Errorf("invalid sobject_type %q: must match ^[A-Za-z_][A-Za-z0-9_]*$", rowSObject)
	}

	var rowExtID string
	if payload != nil {
		if raw, exists := payload["external_id_field"]; exists && raw != nil {
			s, ok := raw.(string)
			if !ok {
				return "", "", fmt.Errorf("invalid external_id_field: expected string, got %T", raw)
			}
			rowExtID = s
		}
	}
	if rowExtID == "" {
		if needsExternalIDField {
			return "", "", errors.New("missing external_id_field for Salesforce collections batch")
		}
	} else if !salesforceIdentifierRegex.MatchString(rowExtID) {
		return "", "", fmt.Errorf("invalid external_id_field %q: must match ^[A-Za-z_][A-Za-z0-9_]*$", rowExtID)
	}

	return rowSObject, rowExtID, nil
}

// salesforceRowRecord builds the one Salesforce record a row sends. The seeded batch upsert action
// takes the record in its "records" input (an object, an array with one object, or the same as a
// JSON string), so that value is unwrapped into the record. Any other payload field is sent as a
// record field. Without this, the record would carry a field named "records" and Salesforce
// would reject it.
func salesforceRowRecord(payload map[string]any) (map[string]any, error) {
	rec := make(map[string]any, len(payload)+1)
	for k, v := range payload {
		switch k {
		case "sobject_type", "external_id_field", "all_or_none", "records":
			continue
		}
		rec[k] = v
	}

	raw, ok := payload["records"]
	if !ok || raw == nil {
		return rec, nil
	}
	if text, isText := raw.(string); isText {
		text = strings.TrimSpace(text)
		if text == "" {
			return rec, nil
		}
		var decoded any
		if err := json.Unmarshal([]byte(text), &decoded); err != nil {
			return nil, fmt.Errorf("records must be a JSON object or an array with one object: %w", err)
		}
		raw = decoded
	}
	if list, isList := raw.([]any); isList {
		if len(list) != 1 {
			return nil, fmt.Errorf("records must hold exactly one record per row for a batched upsert, got %d", len(list))
		}
		raw = list[0]
	}
	obj, isObj := raw.(map[string]any)
	if !isObj {
		return nil, fmt.Errorf("records must be a JSON object or an array with one object, got %T", raw)
	}
	for k, v := range obj {
		rec[k] = v
	}
	return rec, nil
}

func coerceSalesforceCollectionsRecords(data any) ([]map[string]any, error) {
	switch v := data.(type) {
	case []map[string]any:
		return v, nil
	case []any:
		out := make([]map[string]any, len(v))
		for i, elem := range v {
			m, ok := elem.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("salesforce collections response element %d has unexpected type %T", i, elem)
			}
			out[i] = m
		}
		return out, nil
	default:
		return nil, fmt.Errorf("salesforce collections response expected array, got %T", data)
	}
}
