package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/prerequisites"
	"github.com/texauhq/texau-v3-workflows/services/workflow/publisher"
)

// Executor defines the interface for workflow execution
type Executor interface {
	// ExecuteWorkflow executes all columns for all rows in the workflow
	ExecuteWorkflow(ctx context.Context, workflowMsg *entities.WorkflowMessage) error

	// ExecuteColumn executes a single column for a specific row
	ExecuteColumn(ctx context.Context, workflowmsg *entities.WorkflowMessage, columnID string, rowID string, rowIndex int) error

	// StartCancellationSubscriber subscribes to Redis pub/sub for job cancellation signals.
	// Must be called once at service startup.
	StartCancellationSubscriber(ctx context.Context)

	// HeartbeatJobs stamps the heartbeat of the jobs this pod holds.
	HeartbeatJobs(ctx context.Context, jobIDs []string) error

	// RecoverLostJobs fails jobs no pod holds any more and returns them, so the caller can give
	// back the workspace concurrency slot each one may hold.
	RecoverLostJobs(ctx context.Context) []entities.LostJob
}

// WorkflowExecutor handles the actual workflow execution logic
type WorkflowExecutor struct {
	dataManager data.Manager
	logger      *clients.Logger
	config      *entities.Config
	redisClient clients.RedisClient
	publisher   publisher.Publisher

	// Condition evaluator for RunConditions
	conditionEvaluator *prerequisites.Evaluator

	// Engine factory
	engineFactory *EngineFactory

	// LRU cache manager for job-level and row-level caching
	lruCacheManager lru.CacheManager

	// PostHog client for event tracking
	postHogClient posthog.Client

	// Backend gRPC client for backend service calls
	backendGRPCClient *clients.BackendGRPCClient

	// Tracing client for distributed tracing
	tracingClient tracing.Client

	// Metrics client for workflow execution metrics
	metricsClient *clients.MetricsClient

	// RabbitMQ client for publishing SSE broadcast events
	rabbitMQ *clients.RabbitMQClient

	// tableCompletionPublishHook is an optional test hook invoked when publishing table completion events.
	tableCompletionPublishHook func(tableCompletionPayload)

	// Cache of optional action parameters by action ID
	optionalActionFieldCache sync.Map

	// cancelledJobs tracks jobs cancelled via Redis pub/sub signal (jobID → struct{})
	cancelledJobs sync.Map

	// jobCancels tracks active per-job context cancel funcs (jobID → context.CancelFunc)
	jobCancels sync.Map

	// cancelPolledAt holds the last DB cancel check per running job (jobID → *atomic.Int64 unix nanos)
	cancelPolledAt sync.Map

	// staleJobs holds the job IDs the previous lost-job sweep saw stale (sweep goroutine only)
	staleJobs map[string]bool

	// deferredBatches holds per-job end-of-chain batch output collectors (jobID -> *deferredBatchCollector)
	deferredBatches sync.Map

	// batchOutputExecutor optionally overrides how a deferred batch column executes a chunk of rows.
	batchOutputExecutor func(ctx context.Context, workflowMsg *entities.WorkflowMessage, node *entities.Node) (OutputBatchFunc, error)

	// redrivePublish optionally overrides how RecoverLostJobs publishes re-driven jobs to RabbitMQ (for tests).
	redrivePublish func(ctx context.Context, body []byte) error
}

// NewWorkflowExecutor creates a new workflow executor
func NewWorkflowExecutor(
	dataManager data.Manager,
	logger *clients.Logger,
	config *entities.Config,
	redisClient clients.RedisClient,
	publisher publisher.Publisher,
	conditionEvaluator *prerequisites.Evaluator,
	engineFactory *EngineFactory,
	lruCacheManager lru.CacheManager,
	postHogClient posthog.Client,
	backendGRPCClient *clients.BackendGRPCClient,
	tracingClient tracing.Client,
	metricsClient *clients.MetricsClient,
	rabbitMQ *clients.RabbitMQClient,
) Executor {
	return &WorkflowExecutor{
		dataManager:        dataManager,
		logger:             logger,
		config:             config,
		redisClient:        redisClient,
		publisher:          publisher,
		conditionEvaluator: conditionEvaluator,
		engineFactory:      engineFactory,
		lruCacheManager:    lruCacheManager,
		postHogClient:      postHogClient,
		backendGRPCClient:  backendGRPCClient,
		tracingClient:      tracingClient,
		metricsClient:      metricsClient,
		rabbitMQ:           rabbitMQ,
	}
}

// getOrCreateJobCache gets or creates job-level cache
func (we *WorkflowExecutor) getOrCreateJobCache(ctx context.Context, jobID string, tableInstanceID string, columns []*entities.TableColumn) *entities.JobCache {
	// Check if already exists in LRU cache
	if cache, exists := we.lruCacheManager.GetJobCache(jobID); exists {
		return cache
	}

	// Fetch column mapping and workspace ID from TableInstance in a single query
	columnMapping := make(map[string]string)
	workspaceID := ""
	raw, err := we.dataManager.GetTableInstance(ctx, tableInstanceID, []string{"columnMapping", "workspaceId", "name"})
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_instance_id": tableInstanceID,
		}).Error("Failed to fetch TableInstance metadata, using empty defaults")
	} else {
		workspaceID = raw.WorkspaceID
		var parseErr error
		columnMapping, parseErr = parseColumnMapping(raw.ColumnMappingJSON)
		if parseErr != nil {
			we.logger.WithError(ctx, parseErr).Error("Failed to parse column mapping, using empty map")
			columnMapping = make(map[string]string)
		}
	}

	tableName := ""
	if raw != nil {
		tableName = raw.Name
	}

	// Create new job cache
	cache := &entities.JobCache{
		Columns:          make(map[string]*entities.TableColumn),
		ColumnSequence:   make([]string, 0, len(columns)),
		ColumnMapping:    columnMapping,
		WorkspaceID:      workspaceID,
		TableName:        tableName,
		CreditsPerAction: make(map[string]int64),
	}

	// Populate cache and normalize ColumnConfig and RunSettings from type-specific configs
	for _, col := range columns {
		// Extract both ColumnConfig and RunSettings from type-specific configs if not already populated
		if (col.ColumnConfig == nil || *col.ColumnConfig == "") || (col.RunSettings == nil || *col.RunSettings == "") {
			extractColumnConfigAndRunSettings(col)
		}
		// Once per column per job: a config in which two keys set one field does not run,
		// and its run_settings (auto_trigger, depends_on) are not used for planning.
		col.ConfigKeysErr = checkColumnConfigKeys(col)
		col.ConfigKeysChecked = true
		if col.ConfigKeysErr != nil {
			none := ""
			col.RunSettings = &none
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":         col.ID,
				"table_instance_id": col.TableInstanceID,
				"job_id":            jobID,
			}).Warn("Column config has conflicting keys; the column will fail")
		}
		cache.Columns[col.ID] = col
	}

	cache.ColumnSequence = we.topologicalSortColumnSequence(ctx, jobID, columns, cache.Columns)

	// Store in LRU cache
	we.lruCacheManager.SetJobCache(jobID, cache)
	return cache
}

// dripDownstream returns the columns of this job that read colID, directly or through other
// columns, in sequence order, for the resume of colID after a rate limit. Readers placed anywhere
// in the sequence count, because the gate skipped them all while colID waited. Output children
// are left out (their parent fills them). A waterfall provider stands for its parent: the parent
// runs the group. Datasource columns are left out, and a datasource colID gets none, because
// they cannot run in a multi-column resume. skip drops columns the job itself leaves alone in
// this row (a filtered multi-column run).
func (we *WorkflowExecutor) dripDownstream(jobCache *entities.JobCache, colID string, skip func(*entities.TableColumn) bool) []string {
	if jobCache == nil || jobCache.Columns[colID] == nil || jobCache.Columns[colID].ColumnType == "datasource" {
		return nil
	}
	parentOf := func(c *entities.TableColumn) string {
		if c == nil || c.ParentColumnID == nil {
			return ""
		}
		return *c.ParentColumnID
	}
	reached := map[string]bool{colID: true}
	if start := jobCache.Columns[colID]; start.IsWaterfallProvider() {
		reached[parentOf(start)] = true
	}
	// reads reports whether col reads a reached column or an output child of one.
	reads := func(col *entities.TableColumn) bool {
		for _, dep := range we.columnDependenciesForCache(col, jobCache.Columns) {
			depCol := jobCache.Columns[dep]
			if reached[dep] || (depCol != nil && !depCol.IsWaterfallProvider() && reached[parentOf(depCol)]) {
				return true
			}
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		for _, id := range jobCache.ColumnSequence {
			col := jobCache.Columns[id]
			if col == nil || reached[id] || !reads(col) {
				continue
			}
			reached[id], changed = true, true
			if col.IsWaterfallProvider() {
				reached[parentOf(col)] = true
			}
		}
	}
	var out []string
	for _, id := range jobCache.ColumnSequence {
		col := jobCache.Columns[id]
		if id == colID || col == nil || !reached[id] || parentOf(col) != "" || col.ColumnType == "datasource" {
			continue // output children and providers have a parent; it runs them
		}
		if skip != nil && skip(col) {
			continue
		}
		out = append(out, id)
	}
	return out
}

var workflowTemplateRefRe = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

// columnDependenciesForCache returns deduplicated in-table dependency column IDs for col.
// Columns with ConfigKeysErr != nil return nil so conflicting configs do not participate in planning.
func (we *WorkflowExecutor) columnDependenciesForCache(col *entities.TableColumn, allCols map[string]*entities.TableColumn) []string {
	if col == nil || col.ConfigKeysErr != nil {
		return nil
	}
	seen := make(map[string]bool)
	var deps []string
	add := func(id string) {
		id = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(id), "?"))
		if id == "" || id == col.ID || seen[id] {
			return
		}
		if allCols != nil && allCols[id] == nil {
			return
		}
		seen[id] = true
		deps = append(deps, id)
	}

	if rs := we.parseRunSettings(col); rs != nil {
		for _, dep := range rs.DependsOn {
			add(dep)
		}
		if rcMap, ok := rs.RunConditions.(map[string]interface{}); ok {
			for _, id := range extractRunConditionColIDs(rcMap) {
				add(id)
			}
		}
	}

	extractFromConfigJSON := func(raw *string) {
		if raw == nil || *raw == "" {
			return
		}
		var cfg entities.ColumnConfig
		if err := json.Unmarshal([]byte(*raw), &cfg); err != nil {
			return
		}
		if cfg.Formula != "" {
			for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(cfg.Formula, -1) {
				if len(m) > 1 {
					add(m[1])
				}
			}
		}
		for _, val := range cfg.InputMapping {
			matches := workflowTemplateRefRe.FindAllStringSubmatch(val, -1)
			if len(matches) > 0 {
				for _, m := range matches {
					if len(m) > 1 {
						add(m[1])
					}
				}
			} else if allCols != nil && allCols[val] != nil {
				add(val)
			}
		}
		if cfg.HTTPEndpoint != nil {
			for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(cfg.HTTPEndpoint.URL, -1) {
				if len(m) > 1 {
					add(m[1])
				}
			}
			for _, v := range cfg.HTTPEndpoint.Headers {
				for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(v, -1) {
					if len(m) > 1 {
						add(m[1])
					}
				}
			}
			for _, v := range cfg.HTTPEndpoint.QueryParams {
				for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(v, -1) {
					if len(m) > 1 {
						add(m[1])
					}
				}
			}
			for _, v := range cfg.HTTPEndpoint.PathParams {
				for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(v, -1) {
					if len(m) > 1 {
						add(m[1])
					}
				}
			}
			if len(cfg.HTTPEndpoint.Body) > 0 {
				for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(string(cfg.HTTPEndpoint.Body), -1) {
					if len(m) > 1 {
						add(m[1])
					}
				}
			}
		}
		if cfg.PromptConfig != nil {
			for _, prompt := range []string{cfg.PromptConfig.UserPrompt, cfg.PromptConfig.SystemPrompt} {
				for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(prompt, -1) {
					if len(m) > 1 {
						add(m[1])
					}
				}
			}
		}
		if cfg.WriteToTable != nil {
			for _, val := range cfg.WriteToTable.ColumnMappings {
				matches := workflowTemplateRefRe.FindAllStringSubmatch(val, -1)
				if len(matches) > 0 {
					for _, m := range matches {
						if len(m) > 1 {
							add(m[1])
						}
					}
				} else if allCols != nil && allCols[val] != nil {
					add(val)
				}
			}
		}
	}

	if col.ColumnConfig != nil && *col.ColumnConfig != "" {
		extractFromConfigJSON(col.ColumnConfig)
	} else {
		switch col.ColumnType {
		case "static", "processor":
			extractFromConfigJSON(col.ProcessorConfig)
		case "derived":
			extractFromConfigJSON(col.DerivedConfig)
		case "datasource":
			extractFromConfigJSON(col.DatasourceConfig)
		case "out":
			extractFromConfigJSON(col.OutConfig)
		}
	}

	return deps
}

func extractRunConditionColIDs(filterMap map[string]interface{}) []string {
	var ids []string
	if conditions, ok := filterMap["conditions"].([]interface{}); ok {
		for _, cond := range conditions {
			if cm, ok := cond.(map[string]interface{}); ok {
				if colID, ok := cm["columnId"].(string); ok && colID != "" {
					ids = append(ids, colID)
				}
			}
		}
	}
	if groups, ok := filterMap["groups"].([]interface{}); ok {
		for _, g := range groups {
			if gm, ok := g.(map[string]interface{}); ok {
				ids = append(ids, extractRunConditionColIDs(gm)...)
			}
		}
	}
	return ids
}

// topologicalSortColumnSequence orders columns using Kahn's algorithm with ColumnOrder as the
// tiebreaker. If a legacy DB cycle prevents progress, the unplaced column with the lowest
// ColumnOrder (and original index) is chosen to break the cycle gracefully.
func (we *WorkflowExecutor) topologicalSortColumnSequence(ctx context.Context, jobID string, columns []*entities.TableColumn, allCols map[string]*entities.TableColumn) []string {
	n := len(columns)
	if n == 0 {
		return nil
	}

	origIdx := make(map[string]int, n)
	inDegree := make(map[string]int, n)
	adj := make(map[string][]string, n)

	for i, col := range columns {
		origIdx[col.ID] = i
		inDegree[col.ID] = 0
	}

	for _, col := range columns {
		deps := we.columnDependenciesForCache(col, allCols)
		for _, depID := range deps {
			adj[depID] = append(adj[depID], col.ID)
			inDegree[col.ID]++
		}
	}

	lessNode := func(a, b string) bool {
		ca, cb := allCols[a], allCols[b]
		if ca.ColumnOrder != cb.ColumnOrder {
			return ca.ColumnOrder < cb.ColumnOrder
		}
		return origIdx[a] < origIdx[b]
	}

	placed := make(map[string]bool, n)
	ordered := make([]string, 0, n)
	loggedCycle := false

	for len(ordered) < n {
		best := ""
		for _, col := range columns {
			if placed[col.ID] || inDegree[col.ID] > 0 {
				continue
			}
			if best == "" || lessNode(col.ID, best) {
				best = col.ID
			}
		}
		if best == "" {
			// Legacy cycle in DB: pick the lowest ColumnOrder unplaced column to break the cycle.
			for _, col := range columns {
				if placed[col.ID] {
					continue
				}
				if best == "" || lessNode(col.ID, best) {
					best = col.ID
				}
			}
			if !loggedCycle && we.logger != nil {
				loggedCycle = true
				we.logger.WithFields(ctx, map[string]interface{}{
					"job_id":          jobID,
					"tiebreak_col_id": best,
				}).Warn("Legacy dependency cycle detected at runtime; breaking cycle by columnOrder")
			}
		}

		placed[best] = true
		ordered = append(ordered, best)
		for _, next := range adj[best] {
			if !placed[next] && inDegree[next] > 0 {
				inDegree[next]--
			}
		}
	}

	return ordered
}

// checkColumnConfigKeys rejects a column whose stored configs have two keys that set one
// field (an exact duplicate, or spellings that differ only in case). encoding/json would keep
// one of them silently, possibly not the one the backend validated.
func checkColumnConfigKeys(col *entities.TableColumn) error {
	for _, c := range []struct {
		name string
		raw  *string
	}{
		{"processorConfig", col.ProcessorConfig},
		{"derivedConfig", col.DerivedConfig},
		{"datasourceConfig", col.DatasourceConfig},
		{"outConfig", col.OutConfig},
	} {
		if c.raw == nil {
			continue
		}
		if err := entities.CheckColumnConfigKeys(*c.raw); err != nil {
			return fmt.Errorf("invalid column configuration (%s): %w", c.name, err)
		}
	}
	return nil
}

// columnConfigKeysError returns the cached checkColumnConfigKeys result, or computes it for
// a column that did not come from a job cache.
func columnConfigKeysError(col *entities.TableColumn) error {
	if col.ConfigKeysChecked {
		return col.ConfigKeysErr
	}
	return checkColumnConfigKeys(col)
}

// extractColumnConfigAndRunSettings extracts both the main config and run_settings
// from type-specific configs in a single pass and populates the TableColumn fields
func extractColumnConfigAndRunSettings(col *entities.TableColumn) {
	var configData map[string]any
	var rawConfig *string

	// Get the raw config based on column type
	switch col.ColumnType {
	case "static", "processor":
		rawConfig = col.ProcessorConfig
	case "derived":
		rawConfig = col.DerivedConfig
	case "datasource":
		rawConfig = col.DatasourceConfig
	case "out":
		rawConfig = col.OutConfig
	}

	// Parse the config once
	if rawConfig != nil && *rawConfig != "" {
		if err := json.Unmarshal([]byte(*rawConfig), &configData); err == nil {
			// Extract run_settings before removing it
			if runSettingsData, ok := configData["run_settings"]; ok {
				if rsBytes, err := json.Marshal(runSettingsData); err == nil {
					rsString := string(rsBytes)
					col.RunSettings = &rsString
				}
			}

			// Remove run_settings from the config as it goes to RunSettings field
			delete(configData, "run_settings")

			// Set the main config without run_settings
			if len(configData) > 0 {
				if configBytes, err := json.Marshal(configData); err == nil {
					configString := string(configBytes)
					col.ColumnConfig = &configString
				}
			}
		}
	}
}

// getOrCreateRowCache gets or creates row-level cache
func (we *WorkflowExecutor) getOrCreateRowCache(rowID string) *entities.RowCache {
	// Check if already exists in LRU cache
	if cache, exists := we.lruCacheManager.GetRowCache(rowID); exists {
		return cache
	}

	// Create new row cache
	cache := &entities.RowCache{
		Columns:  make(map[string]*entities.ColumnCacheEntry),
		APICache: make(map[string]*entities.APIResponseCacheEntry),
	}

	// Store in LRU cache
	we.lruCacheManager.SetRowCache(rowID, cache)
	return cache
}

// selectColumnSequence keeps the chosen columns of ColumnSequence, in table order, plus the
// waterfall providers of a chosen waterfall parent.
func selectColumnSequence(jobCache *entities.JobCache, columnIDs []string) []string {
	chosen := make(map[string]bool, len(columnIDs))
	for _, id := range columnIDs {
		chosen[id] = true
	}
	var out []string
	for _, id := range jobCache.ColumnSequence {
		col := jobCache.Columns[id]
		if col == nil {
			continue
		}
		if chosen[id] || (col.IsWaterfallProvider() && chosen[*col.ParentColumnID]) {
			out = append(out, id)
		}
	}
	return out
}

// filterColumnsByDependencies returns the ordered column IDs to execute for a requested column,
// and the upstream column IDs whose existing cell values must be pre-loaded into the LRU cache.
// For column-level execution:
//  1. If the requested column is a waterfall parent, provider columns are prepended.
//  2. The requested column is always included.
//  3. Downstream execution is triggered when runDownstream is true OR when the column's
//     run_settings has auto_trigger=true. In that case, all columns after the requested column
//     in ColumnSequence are appended. The second return value contains any depends_on references
//     from those downstream columns that point to upstream (non-executing) columns — the caller
//     is responsible for pre-loading those cells so dependency checks pass at runtime.
func (we *WorkflowExecutor) filterColumnsByDependencies(
	ctx context.Context,
	requestedColumnID string,
	jobCache *entities.JobCache,
	runDownstream bool,
) ([]string, []string) {
	return we.filterColumnsByDependenciesWithMode(ctx, requestedColumnID, jobCache, runDownstream, false)
}

func (we *WorkflowExecutor) filterColumnsByDependenciesWithMode(
	ctx context.Context,
	requestedColumnID string,
	jobCache *entities.JobCache,
	runDownstream bool,
	autoTriggerOnly bool,
) ([]string, []string) {
	ordered := []string{}
	var upstreamIDs []string

	// Get the requested column
	requestedColumn, exists := jobCache.Columns[requestedColumnID]
	if !exists {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": requestedColumnID,
		}).Warn("Requested column not found")
		return ordered, nil
	}

	// Step 1: Check if this is a waterfall parent column
	isWaterfallParent := requestedColumn.IsWaterfallParent()

	// Step 2: If waterfall parent, add all provider columns BEFORE the parent
	if isWaterfallParent {
		we.logger.WithFields(ctx, map[string]interface{}{
			"requested_column": requestedColumnID,
			"waterfall_group":  *requestedColumn.WaterfallGroupID,
		}).Info("Requested column is waterfall parent - including provider columns")

		for _, columnID := range jobCache.ColumnSequence {
			column := jobCache.Columns[columnID]
			isProvider := column != nil && column.IsWaterfallProvider() &&
				*column.WaterfallGroupID == *requestedColumn.WaterfallGroupID && *column.ParentColumnID == requestedColumnID

			if isProvider {
				ordered = append(ordered, columnID)
				we.logger.WithFields(ctx, map[string]interface{}{
					"provider_column_id": columnID,
				}).Debug("Added provider column to execution sequence")
			}
		}
	}

	// Step 3: Add the requested column after providers (if waterfall) or first (if not)
	ordered = append(ordered, requestedColumnID)

	// Build dependency graph over jobCache.Columns
	depsOf := make(map[string][]string, len(jobCache.Columns))
	dependents := make(map[string][]string, len(jobCache.Columns))
	regularChildrenOf := make(map[string][]string)

	for _, colID := range jobCache.ColumnSequence {
		col := jobCache.Columns[colID]
		if col == nil {
			continue
		}
		deps := we.columnDependenciesForCache(col, jobCache.Columns)
		depsOf[colID] = deps
		for _, depID := range deps {
			dependents[depID] = append(dependents[depID], colID)
		}
		if col.ParentColumnID != nil && *col.ParentColumnID != "" && !col.IsWaterfallProvider() {
			regularChildrenOf[*col.ParentColumnID] = append(regularChildrenOf[*col.ParentColumnID], colID)
		}
	}

	isAutoTriggerCol := func(col *entities.TableColumn) bool {
		if col == nil || col.ConfigKeysErr != nil {
			return false
		}
		rs := we.parseRunSettings(col)
		return rs != nil && rs.AutoTrigger
	}
	isPureDerived := func(col *entities.TableColumn) bool {
		return col != nil && col.ColumnType == "derived" && !col.IsWaterfallParent()
	}
	isRegularChild := func(col *entities.TableColumn) bool {
		return col != nil && col.ParentColumnID != nil && *col.ParentColumnID != "" && !col.IsWaterfallProvider()
	}

	// Step 4: Determine cascade mode
	requestedAutoTrigger := isAutoTriggerCol(requestedColumn)
	explicitDownstream := runDownstream && !autoTriggerOnly
	autoCascade := autoTriggerOnly || (!runDownstream && requestedAutoTrigger)

	orderedSet := make(map[string]bool, len(ordered))
	for _, colID := range ordered {
		orderedSet[colID] = true
	}

	// Seed set includes the requested column, its waterfall providers (if any), and its regular output children.
	seedSet := make(map[string]bool, len(ordered))
	seedQueue := make([]string, 0, len(ordered))
	addSeed := func(id string) {
		if !seedSet[id] {
			seedSet[id] = true
			seedQueue = append(seedQueue, id)
		}
	}
	for _, id := range ordered {
		addSeed(id)
	}
	for _, childID := range regularChildrenOf[requestedColumnID] {
		addSeed(childID)
	}

	if explicitDownstream || autoCascade {
		fired := make(map[string]bool)

		if explicitDownstream {
			visited := make(map[string]bool, len(seedSet))
			for id := range seedSet {
				visited[id] = true
			}
			q := append([]string(nil), seedQueue...)
			for len(q) > 0 {
				curr := q[0]
				q = q[1:]
				nexts := append([]string(nil), dependents[curr]...)
				nexts = append(nexts, regularChildrenOf[curr]...)
				for _, nextID := range nexts {
					if visited[nextID] {
						continue
					}
					nextCol := jobCache.Columns[nextID]
					if nextCol == nil {
						continue
					}
					visited[nextID] = true
					q = append(q, nextID)
					if !isRegularChild(nextCol) {
						fired[nextID] = true
					}
				}
			}
		} else {
			// Auto-cascade mode: traverse only auto_trigger columns, pure derived columns,
			// and regular output children of fired columns.
			forwardReach := make(map[string]bool)
			visited := make(map[string]bool, len(seedSet))
			for id := range seedSet {
				visited[id] = true
			}
			q := append([]string(nil), seedQueue...)
			for len(q) > 0 {
				curr := q[0]
				q = q[1:]
				nexts := append([]string(nil), dependents[curr]...)
				nexts = append(nexts, regularChildrenOf[curr]...)
				for _, nextID := range nexts {
					if visited[nextID] {
						continue
					}
					nextCol := jobCache.Columns[nextID]
					if nextCol == nil {
						continue
					}
					if !isAutoTriggerCol(nextCol) && !isPureDerived(nextCol) && !isRegularChild(nextCol) {
						continue
					}
					visited[nextID] = true
					forwardReach[nextID] = true
					q = append(q, nextID)
				}
			}

			// Keep auto_trigger columns and pure derived columns that transitively feed them.
			kept := make(map[string]bool)
			for id := range forwardReach {
				if isAutoTriggerCol(jobCache.Columns[id]) {
					kept[id] = true
				}
			}
			changed := true
			for changed {
				changed = false
				for id := range kept {
					for _, depID := range depsOf[id] {
						if forwardReach[depID] && !kept[depID] {
							depCol := jobCache.Columns[depID]
							if isPureDerived(depCol) || isRegularChild(depCol) {
								kept[depID] = true
								changed = true
							}
						}
					}
					// If a kept regular child is depended on, ensure its parent (if in forwardReach) is kept too.
					if col := jobCache.Columns[id]; isRegularChild(col) && col.ParentColumnID != nil {
						pID := *col.ParentColumnID
						if forwardReach[pID] && !kept[pID] && (isPureDerived(jobCache.Columns[pID]) || isAutoTriggerCol(jobCache.Columns[pID])) {
							kept[pID] = true
							changed = true
						}
					}
				}
			}
			for id := range kept {
				if !isRegularChild(jobCache.Columns[id]) {
					fired[id] = true
				}
			}
		}

		// Any fired waterfall parent also brings its waterfall providers.
		for id := range fired {
			col := jobCache.Columns[id]
			if col != nil && col.IsWaterfallParent() {
				for _, cid := range jobCache.ColumnSequence {
					p := jobCache.Columns[cid]
					if p != nil && p.IsWaterfallProvider() && *p.WaterfallGroupID == *col.WaterfallGroupID && *p.ParentColumnID == col.ID {
						fired[cid] = true
					}
				}
			}
		}

		beforeLen := len(ordered)
		for _, colID := range jobCache.ColumnSequence {
			if fired[colID] && !orderedSet[colID] {
				ordered = append(ordered, colID)
				orderedSet[colID] = true
			}
		}

		we.logger.WithFields(ctx, map[string]interface{}{
			"requested_column":         requestedColumnID,
			"downstream_columns_added": len(ordered) - beforeLen,
		}).Info("RunDownstream enabled - added downstream columns to execution sequence")
	}

	// Compute UpstreamColumnIDs: dependencies of executing columns that are NOT in ordered.
	upstreamNeeded := make(map[string]bool)
	for _, colID := range ordered {
		for _, depID := range depsOf[colID] {
			if jobCache.Columns[depID] != nil && !orderedSet[depID] {
				upstreamNeeded[depID] = true
			}
		}
	}
	if len(upstreamNeeded) > 0 {
		for _, colID := range jobCache.ColumnSequence {
			if upstreamNeeded[colID] {
				upstreamIDs = append(upstreamIDs, colID)
			}
		}
		sort.Strings(upstreamIDs)
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"requested_column": requestedColumnID,
		"execution_order":  ordered,
		"run_downstream":   runDownstream,
	}).Debug("Filtered columns for single column request")

	return ordered, upstreamIDs
}

// parseColumnMapping converts the raw columnMapping JSON stored in TableInstance into
// a reverse map of column key -> UUID (e.g. "messy_url" -> "uuid-123").
// Format of the JSON: {"uuid": {"key": "messy_url", "sequence": 1}, ...}
func parseColumnMapping(raw string) (map[string]string, error) {
	if raw == "" {
		return make(map[string]string), nil
	}
	var rawMapping map[string]map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &rawMapping); err != nil {
		return nil, fmt.Errorf("failed to parse column_mapping JSON: %w", err)
	}
	keyToUUID := make(map[string]string, len(rawMapping))
	for id, entry := range rawMapping {
		if key, ok := entry["key"].(string); ok {
			keyToUUID[key] = id
		}
	}
	return keyToUUID, nil
}
