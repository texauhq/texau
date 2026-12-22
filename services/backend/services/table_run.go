package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	clientconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	gatewayinterfaces "github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/utils"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

const (
	DefaultMaxRowsPerBatch = 100
	maxRowsPerBatchEnvKey  = "TABLE_RUN_MAX_ROWS_PER_BATCH"

	runIdempotencyTTL    = 15 * time.Minute
	runIdemInflightValue = "__inflight__"
	runIdemInflightWait  = 10 * time.Second
	runClaimTTL          = 2 * time.Minute
	runIdemPollInterval  = 20 * time.Millisecond
)

var errProcessorPerRecordMissingMaxCount = errors.New("processor per_record action missing pagination.max_count")

// richAPIPackageKey identifies the ActionPackage that real RichAPI-backed
// ActionRegistry rows execute under (distinct from the connect-only "richapi" package
// key used for the Integrations-tab connection flow — see
// data/integration_repo.go's GetVerifiedRichAPIWorkspaceKeyID).
const richAPIPackageKey = "texau-v3-package"

// richAPINotConnectedValue mirrors the negative-cache value written by
// services/workflow/processor/engines/richapi_verification.go: a workspace with no
// verified RichAPI connection gets this literal string cached (not just a Redis miss),
// so repeat reservation checks skip the DB entirely.
const richAPINotConnectedValue = "false"

// redisChannelJobCancel is the Redis pub/sub channel the workflow service subscribes to
// for instant job cancellation signals. Must match jobCancelChannel in
// services/workflow/processor/cancellation.go.
const redisChannelJobCancel = "job.cancel"

// RunTable creates job queue entries and publishes messages to RabbitMQ for table execution
// RunTable takes the table lock for a token request (withAgentTableLock) and then runs
// runTable, whose agent guard therefore reads current state.
func (s *service) RunTable(ctx context.Context, tableID string, userID string, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
	idemKey := ""
	if req != nil {
		idemKey = req.IdempotencyKey
	}
	return s.withRunIdempotency(ctx, workspaceID, tableID, idemKey, func() ([]map[string]interface{}, error) {
		var out []map[string]interface{}
		run := func() error {
			return s.withAgentTableLock(ctx, tableID, workspaceID, func(ctx context.Context) error {
				var err error
				out, err = s.runTable(ctx, tableID, userID, workspaceID, req)
				return err
			})
		}
		// Only user-started runs take the claim: a burst of background runs on one table
		// (pasted rows, webhook events) must not queue behind it and time out.
		if req == nil || !req.SkipInFlightCells {
			return out, run()
		}
		err := s.withRunClaim(ctx, workspaceID, tableID, run)
		return out, err
	})
}

// withRunClaim serializes run requests per table from the in-flight check to the queued-cell
// marking, so two requests for the same cells cannot both pass dropActiveRunCells.
// One short Redis lock per table; per-cell claims if runs on one table must overlap longer.
func (s *service) withRunClaim(ctx context.Context, workspaceID, tableID string, fn func() error) error {
	if s.redisClient == nil {
		return fn()
	}
	key := fmt.Sprintf("run:claim:%s:%s", workspaceID, tableID)
	token := uuid.NewString()
	deadline := time.Now().Add(runIdemInflightWait)
	for {
		ok, err := s.redisClient.SetNX(ctx, key, token, runClaimTTL)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to take run claim; proceeding without it")
			return fn()
		}
		if ok {
			defer func() {
				cleanCtx, cancel := cleanupContext(ctx)
				defer cancel()
				// Release only our own claim: after runClaimTTL the key may belong to a later run.
				// Get-then-del is not atomic; a Lua compare-and-delete if that window matters.
				if held, gErr := s.redisClient.Get(cleanCtx, key); gErr == nil && held == token {
					_ = s.redisClient.Del(cleanCtx, key)
				}
			}()
			return fn()
		}
		if time.Now().After(deadline) {
			// Not a conflict: nothing of this run is in flight, so callers must retry it. A 409
			// reads as "already running" in the web app and as permanent in the drip worker.
			return backenderr.NewDomainError(backenderr.CodeUnavailable, "Another run on this table is starting. Try again in a moment.", http.StatusServiceUnavailable, nil)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (s *service) withRunIdempotency(
	ctx context.Context,
	workspaceID string,
	tableID string,
	key string,
	fn func() ([]map[string]interface{}, error),
) ([]map[string]interface{}, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" || s.redisClient == nil {
		return fn()
	}

	redisKey := fmt.Sprintf("run:idem:%s:%s:%s", workspaceID, tableID, trimmed)
	deadline := time.Now().Add(runIdemInflightWait)

	for {
		acquired, err := s.redisClient.SetNX(ctx, redisKey, runIdemInflightValue, runIdempotencyTTL)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to acquire run idempotency key; proceeding without idempotency cache")
			return fn()
		}
		if acquired {
			out, runErr := fn()
			if runErr != nil {
				cleanCtx, cancel := cleanupContext(ctx)
				_ = s.redisClient.Del(cleanCtx, redisKey)
				cancel()
				return nil, runErr
			}
			if encoded, mErr := json.Marshal(out); mErr == nil {
				cleanCtx, cancel := cleanupContext(ctx)
				if sErr := s.redisClient.Set(cleanCtx, redisKey, string(encoded), runIdempotencyTTL); sErr != nil {
					s.logger.WithError(ctx, sErr).Warn("Failed to cache idempotent run response")
					_ = s.redisClient.Del(cleanCtx, redisKey)
				}
				cancel()
			} else {
				cleanCtx, cancel := cleanupContext(ctx)
				_ = s.redisClient.Del(cleanCtx, redisKey)
				cancel()
			}
			return out, nil
		}

		raw, gErr := s.redisClient.Get(ctx, redisKey)
		if gErr == nil && raw != "" && raw != runIdemInflightValue {
			var cached []map[string]interface{}
			if uErr := json.Unmarshal([]byte(raw), &cached); uErr == nil {
				return cached, nil
			}
		}

		if time.Now().After(deadline) {
			return nil, backenderr.NewDomainError(
				"IDEMPOTENCY_IN_FLIGHT",
				"A run with this Idempotency-Key is already in progress",
				http.StatusConflict,
				nil,
			)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(runIdemPollInterval):
		}
	}
}

func (s *service) runTable(ctx context.Context, tableID string, userID string, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
	// Verify table exists
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, backenderr.NewNotFoundError("Table not found")
	}
	// RunDownstream is only valid for column-level execution
	if req.RunDownstream && req.TargetType != requests.JobTargetTypeColumn {
		return nil, backenderr.NewValidationError("runDownstream is only supported for column-level execution", nil)
	}

	// partialRun is not supported for cell-level runs (user explicitly selected specific cells)
	if req.PartialRun && req.TargetType == requests.JobTargetTypeCell {
		return nil, backenderr.NewValidationError("partialRun is not supported for cell-level runs", nil)
	}

	sel, err := s.selectRunRows(ctx, tableID, workspaceID, req, table)
	if err != nil {
		return nil, err
	}
	if sel.emptyErr != nil {
		return nil, sel.emptyErr
	}
	// A personal access token may not start a run that can reach a column it may not use. The
	// check reads the payload createJobBatches publishes, before anything is written.
	plan := s.planRun(req, table, sel.columns)
	approved, err := s.agentApproveRun(ctx, table, plan)
	if err != nil {
		return nil, err
	}
	if approved != nil {
		// The payloads carry the approved columns; the workflow service runs no other.
		req = withAgentApproval(ctx, req, approved)
	}
	targetRows, targetColumns, targetCellID, isDatasourceColumnRun := sel.rows, sel.columns, sel.cellID, sel.datasourceRun
	if req.SkipInFlightCells && !isDatasourceColumnRun {
		if targetRows, err = s.dropActiveRunCells(ctx, table, workspaceID, targetColumns, targetRows); err != nil {
			return nil, err
		}
	}

	if err := s.validateCrossTableExecutionPermissions(ctx, table, plan, userID); err != nil {
		return nil, err
	}

	table, plan, skipped, err := s.leaveOutPerRecordWaterfalls(ctx, req, table, plan, targetColumns)
	if err != nil {
		return nil, err
	}
	if len(skipped) > 0 {
		cp := *req
		cp.SkipColumnIDs = skipped
		req = &cp
	}

	// Validate and auto-assign accounts, and apply the RichAPI gate (runCheckScope: a token's
	// run on every column it executes; a session's as on the release branch, never wider).
	accountColumns, tolerateMissing, gateColumns := runCheckScope(isAgentCaller(ctx), req, table, plan, targetColumns)
	// Columns with no connection are left out of a run that has others to run; their failed
	// cells are written once the rows are known.
	var unconnected []unconnectedColumn
	if req, table, plan, targetColumns, unconnected, err = s.leaveOutUnconnectedColumns(ctx, req, table, plan, targetColumns, accountColumns, tolerateMissing); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to validate datasource/processor accounts")
		return nil, err
	}
	if len(unconnected) > 0 {
		_, _, gateColumns = runCheckScope(isAgentCaller(ctx), req, table, plan, targetColumns)
	}
	if err := s.refuseUnservableWaterfalls(ctx, table, plan); err != nil {
		s.logger.WithError(ctx, err).Error("No provider of a waterfall can run")
		return nil, err
	}
	if err := s.requireRichAPIForRun(ctx, workspaceID, table, gateColumns); err != nil {
		return nil, err
	}

	// Fetch plan tier for fair scheduling (best-effort — defaults to empty string on failure)
	planTier := ""
	if sub, subErr := s.repo.GetSubscriptionByWorkspaceID(ctx, workspaceID); subErr == nil && sub.PlanId != nil {
		if plan, planErr := s.repo.GetPlanByID(ctx, *sub.PlanId, "id", "key"); planErr == nil {
			planTier = plan.Key
		}
	}
	if ent, entErr := s.getWorkspaceEntitlement(ctx, workspaceID); entErr == nil && ent != nil {
		if planTier == "" && ent.PlanKey != "" {
			planTier = ent.PlanKey
		}
		if !ent.IsSelfHost() && ent.MonthlyCellRunsLimit != nil && *ent.MonthlyCellRunsLimit > 0 && s.redisClient != nil {
			now := time.Now().UTC()
			cellKey := fmt.Sprintf("quota:ws:%s:cell_runs:%04d-%02d", workspaceID, now.Year(), now.Month())
			if raw, rErr := s.redisClient.Get(ctx, cellKey); rErr == nil && raw != "" {
				if used, pErr := strconv.ParseInt(raw, 10, 64); pErr == nil && used >= int64(*ent.MonthlyCellRunsLimit) {
					return nil, backenderr.NewPlanLimitError(
						backenderr.CodeLimitCellRuns,
						fmt.Sprintf("monthly cell execution limit reached (%d/%d). Upgrade your plan for higher run volume.", used, *ent.MonthlyCellRunsLimit),
						int64(*ent.MonthlyCellRunsLimit),
						used,
					)
				}
			}
		}
	}

	// Pre-flight credit check: compare affordable rows against total rows before batching.
	// This avoids mid-batch quota leakage where earlier batches would reserve credits
	// and a later batch denial leaves those reservations dangling.
	originalRowCount := len(targetRows)
	billingEnabled := s.config != nil && s.config.Features.BillingEnabled
	if billingEnabled && (s.gateway == nil || s.gateway.QuotaService == nil) {
		s.logger.Error(ctx, "Billing enabled but quota service is unavailable, refusing run")
		return nil, backenderr.NewDomainError(backenderr.CodeUnavailable, "Quota service unavailable. Try again.", http.StatusServiceUnavailable, nil)
	}
	if s.gateway != nil && s.gateway.QuotaService != nil {
		if isDatasourceColumnRun {
			creditsNeeded, creditErr := s.runCredits(ctx, table, workspaceID, req, targetColumns, 1, true)
			if creditErr != nil {
				s.logger.WithError(ctx, creditErr).Error("Failed to calculate datasource credits, refusing run")
				return nil, backenderr.NewDomainError(backenderr.CodeUnavailable, "Could not check credits. Try again.", http.StatusServiceUnavailable, nil)
			}
			if creditsNeeded > 0 {
				remaining, remErr := s.gateway.QuotaService.GetRemainingCredits(ctx, req.OrganizationID, workspaceID, "credits")
				if remErr != nil {
					s.logger.WithError(ctx, remErr).Error("Failed to get remaining credits for datasource run, refusing run")
					return nil, backenderr.NewDomainError(backenderr.CodeUnavailable, "Could not check credits. Try again.", http.StatusServiceUnavailable, nil)
				}
				if remaining < creditsNeeded {
					s.createQuotaDeniedJobRecord(ctx, table, userID, workspaceID, req, targetRows, targetColumns, targetCellID, planTier)
					return nil, backenderr.NewInsufficientCreditsError(0)
				}
			}
		} else {
			affordableRows, creditErr := s.calculateAffordableRows(ctx, req.OrganizationID, workspaceID, table, req, targetColumns)
			if creditErr != nil {
				s.logger.WithError(ctx, creditErr).Error("Failed to calculate affordable rows, refusing run")
				return nil, backenderr.NewDomainError(backenderr.CodeUnavailable, "Could not check credits. Try again.", http.StatusServiceUnavailable, nil)
			} else if affordableRows < len(targetRows) {
				if affordableRows == 0 {
					s.createQuotaDeniedJobRecord(ctx, table, userID, workspaceID, req, targetRows, targetColumns, targetCellID, planTier)
					return nil, backenderr.NewInsufficientCreditsError(0)
				}
				if req.ScheduledJobID != nil {
					// Scheduled jobs run unattended — automatically truncate to affordable rows
					// without requiring user confirmation.
					targetRows = targetRows[:affordableRows]
					s.logger.WithFields(ctx, map[string]interface{}{
						"table_id":         tableID,
						"total_rows":       originalRowCount,
						"affordable_rows":  affordableRows,
						"scheduled_job_id": *req.ScheduledJobID,
					}).Warn("Scheduled job partial run: truncated target rows to affordable count due to insufficient credits")
				} else if !req.PartialRun {
					// Manual run without confirmation — record the failed attempt and surface
					// the error so the frontend can prompt the user to re-send with partialRun=true.
					s.createQuotaDeniedJobRecord(ctx, table, userID, workspaceID, req, targetRows, targetColumns, targetCellID, planTier)
					return nil, backenderr.NewInsufficientCreditsError(affordableRows)
				} else {
					// Manual run with partialRun=true — truncate to affordable rows.
					targetRows = targetRows[:affordableRows]
					s.logger.WithFields(ctx, map[string]interface{}{
						"table_id":        tableID,
						"total_rows":      originalRowCount,
						"affordable_rows": affordableRows,
					}).Info("Partial run: truncated target rows to affordable count")
				}
			}
		}
	}

	// Create jobs for all batches
	jobBatches, err := s.createJobBatches(ctx, table, userID, workspaceID, planTier, req, targetRows, targetColumns, targetCellID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create job batches")
		return nil, err
	}

	// Mark cells queued before publishing, so the workflow's own status writes always land last
	s.markRunCellsQueued(ctx, table, workspaceID, targetColumns, jobBatches)
	s.writeUnconnectedCells(ctx, table, workspaceID, unconnected, jobBatches)

	if err := s.publishJobBatches(ctx, jobBatches); err != nil {
		return nil, err
	}

	// Activate table after successful job publishing (idempotent - will update only if not already active)
	if !table.IsActive {
		if err := s.repo.UpdateTable(ctx, tableID, workspaceID, map[string]interface{}{"isActive": true}); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to activate table after successful run")
			// Don't fail the entire operation since jobs are already published
		} else {
			s.logger.WithFields(ctx, map[string]interface{}{
				"table_id": tableID,
			}).Info("Table activated after successful job publishing")
		}
	}

	// Format response
	result := make([]map[string]interface{}, len(jobBatches))
	for i, batch := range jobBatches {
		rowCount := 0
		if batch.Payload.RowIDs != nil {
			rowCount = len(batch.Payload.RowIDs)
		}
		result[i] = map[string]interface{}{
			"jobId":    batch.JobID,
			"rowCount": rowCount,
		}
	}

	// Note: the table_ran AuditLog (which drives the in-app notification feed)
	// is intentionally NOT created here at queue time. It's created by the
	// TableCompletionConsumer once the workflow finishes — and only when the
	// run was a full-table run that had failures. This avoids spamming users
	// with notifications for successful runs and partial (row/column/cell)
	// runs, per QA feedback.

	return result, nil
}

// runSelection is the set of rows and columns a run touches.
// RunTable and the run estimate both build it with selectRunRows, so they never disagree.
type runSelection struct {
	rows          []string
	columns       []string
	cellID        *string
	datasourceRun bool
	// candidates is the row count before the row-data and cell filters.
	candidates int
	// emptyErr is set when nothing is left to run; RunTable returns it, the estimate does not.
	emptyErr error
}

// selectRunRows resolves the target rows of a run and applies the row-data,
// onlyEmpty and statusIn filters. It has no side effects.
func (s *service) selectRunRows(ctx context.Context, tableID string, workspaceID string, req *requests.RunTableRequest, table *models.TableInstance) (*runSelection, error) {
	if req.ScheduledJobID != nil {
		sel := req.Selection
		if len(req.RowIDs) > 0 || (sel != nil && (sel.Mode != "all" || len(sel.Filter) > 0 ||
			sel.Search != "" || len(sel.ExcludedRowIDs) > 0 || sel.FirstN != nil)) {
			if err := rejectScheduledDatasourceRowScope(req.ColumnIDs, table.Columns); err != nil {
				return nil, err
			}
		}
	}
	if err := s.checkCellFilterRun(req, table); err != nil {
		return nil, err
	}

	// Resolve target data based on target type
	targetRows, targetColumns, targetCellID, err := s.resolveTargetData(ctx, tableID, workspaceID, req, table)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to resolve target data")
		return nil, err
	}

	// Check if this is a datasource column run - workflow service resolves rows itself
	isDatasourceColumnRun := false
	if req.TargetType == requests.JobTargetTypeColumn && len(targetColumns) > 0 {
		for _, col := range table.Columns {
			if col.ID == targetColumns[0] && col.ColumnType == "datasource" {
				isDatasourceColumnRun = true
				break
			}
		}
	}

	// partialRun is not supported for datasource column runs — the workflow service resolves
	// its own rows internally and credits are a flat fee, not per-row.
	if req.PartialRun && isDatasourceColumnRun {
		return nil, backenderr.NewValidationError("partialRun is not supported for datasource column runs", nil)
	}

	if isDatasourceColumnRun {
		targetRows = []string{}
	}

	// Validate we have rows to process (skip for datasource column runs)
	sel := &runSelection{columns: targetColumns, cellID: targetCellID, datasourceRun: isDatasourceColumnRun, candidates: len(targetRows)}
	if len(targetRows) == 0 && !isDatasourceColumnRun {
		sel.emptyErr = backenderr.NewValidationError("no rows found to process for the specified target", nil)
		return sel, nil
	}

	// Check if we're targeting datasource columns that are not webhooks
	// If so, skip filtering and validation as datasource columns may not have existing cells
	shouldSkipFiltering := false

	// Determine which columns to check
	columnsToCheck := targetColumns
	if len(columnsToCheck) == 0 {
		// For row/table targets without specific columns, check all columns in the table
		columnsToCheck = make([]string, len(table.Columns))
		for i, col := range table.Columns {
			columnsToCheck[i] = col.ID
		}
	}

	if len(columnsToCheck) > 0 {
		// Create a map for O(1) lookups instead of O(n) linear search
		columnMap := make(map[string]*models.TableColumn, len(table.Columns))
		for i := range table.Columns {
			columnMap[table.Columns[i].ID] = &table.Columns[i]
		}

		// Check each column
		for _, colID := range columnsToCheck {
			if col, exists := columnMap[colID]; exists {
				// Check if it's a datasource column that's not a webhook
				if col.ColumnType == "datasource" && (col.WebhookConfigID == nil || *col.WebhookConfigID == "") {
					shouldSkipFiltering = true
					break
				}
				// Processor columns (AI columns) can run on rows with empty cells —
				if col.ColumnType == "processor" {
					shouldSkipFiltering = true
					break
				}
			}
		}
	}

	// Filter out rows that don't have any cells (skip for non-webhook datasource columns and datasource column runs)
	if !shouldSkipFiltering && !isDatasourceColumnRun {
		targetRows, err = s.repo.FilterRowIDsWithCells(ctx, targetRows)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to filter rows with cells")
			return nil, err
		}

		// Validate we still have rows after filtering
		if len(targetRows) == 0 {
			sel.emptyErr = backenderr.NewValidationError("no rows with data found to process for the specified target", nil)
			return sel, nil
		}
	}

	if req.HasCellFilter() && !isDatasourceColumnRun {
		targetRows, err = s.filterRowsByCellState(ctx, tableID, workspaceID, req, table, targetColumns, targetRows)
		if err != nil {
			return nil, err
		}
		if len(targetRows) == 0 {
			sel.emptyErr = backenderr.NewValidationError("no cells match the run filter", nil)
			return sel, nil
		}
	}

	sel.rows = targetRows
	return sel, nil
}

// filterRowsByCellState keeps rows where at least one checked cell is empty
// (onlyEmpty) or failed (statusIn). Checked columns are the target columns,
// or every runnable column when the run names none.
func (s *service) filterRowsByCellState(ctx context.Context, tableID string, workspaceID string, req *requests.RunTableRequest, table *models.TableInstance, targetColumns []string, rows []string) ([]string, error) {
	columns := targetColumns
	if len(columns) == 0 {
		for _, col := range table.Columns {
			if isRunnableColumnType(col.ColumnType) {
				columns = append(columns, col.ID)
			}
		}
	}
	// Loads every cell of the checked columns; push the filter into SQL if tables outgrow memory.
	cells, err := s.repo.GetCellsByColumnIDs(ctx, tableID, workspaceID, columns)
	if err != nil {
		return nil, fmt.Errorf("failed to load cells for run filter: %w", err)
	}
	jobs, err := s.repo.GetJobsByTableInstanceID(ctx, tableID, activeJobStatuses)
	if err != nil {
		return nil, fmt.Errorf("failed to load active jobs for run filter: %w", err)
	}
	freeStaleQueuedCells(cells, jobs)
	return rowsMatchingCellFilter(rows, columns, cells, req.OnlyEmpty, req.FailedOnly()), nil
}

// checkCellFilterRun rejects onlyEmpty/statusIn unless the run computes exactly one column.
// The filter only picks rows; the workflow then runs every column of the run in those rows,
// so with more columns it would rerun (and bill) cells that already hold a value.
// auto_trigger makes the workflow append later columns, same as runDownstream. A later
// column that run would execute, datasource included, is billed. A column with nothing
// the executor would run after it may take the filter.
// Stopgap; carry the filter in the workflow payload and skip cells there to lift it.
func (s *service) checkCellFilterRun(req *requests.RunTableRequest, table *models.TableInstance) error {
	if isMultiColumnRun(req) {
		return checkMultiColumnRun(req, table)
	}
	if !req.HasCellFilter() {
		return nil
	}
	reject := backenderr.NewValidationError("onlyEmpty and statusIn need a run of exactly one runnable column with runDownstream off (no waterfall parent, no auto-trigger column)", nil)
	if req.RunDownstream || len(req.ColumnIDs) != 1 ||
		(req.TargetType != requests.JobTargetTypeColumn && req.TargetType != requests.JobTargetTypeCell) {
		return reject
	}
	for i := range table.Columns {
		col := &table.Columns[i]
		if col.ID != req.ColumnIDs[0] {
			continue
		}
		waterfallParent := col.WaterfallGroupID != nil && *col.WaterfallGroupID != "" && (col.ParentColumnID == nil || *col.ParentColumnID == "")
		if !isRunnableColumnType(col.ColumnType) || waterfallParent || (columnAutoTrigger(col) && hasLaterRunnableColumn(table, col)) {
			return reject
		}
		return nil
	}
	return reject
}

// isMultiColumnRun reports whether the run computes several chosen columns in one job.
// The workflow runs them in table order in each row and applies the cell filter per cell,
// so a column never starts before the columns it reads from finish in that row.
func isMultiColumnRun(req *requests.RunTableRequest) bool {
	return req.TargetType == requests.JobTargetTypeColumn && len(req.ColumnIDs) > 1 && !req.RunDownstream
}

// checkMultiColumnRun rejects a multi-column run that names a column the row loop cannot compute.
// A datasource column fills many rows from one call, so it runs on its own.
func checkMultiColumnRun(req *requests.RunTableRequest, table *models.TableInstance) error {
	for i := range table.Columns {
		col := &table.Columns[i]
		if slices.Contains(req.ColumnIDs, col.ID) && col.ColumnType == "datasource" {
			return backenderr.NewValidationError("run a datasource column on its own, not together with other columns", nil)
		}
	}
	return nil
}

// hasLaterRunnableColumn reports whether a later column would execute on this column-level run.
// Uses the same DAG cascade plan as planRun so cell-filter checks match workflow execution.
func hasLaterRunnableColumn(table *models.TableInstance, col *models.TableColumn) bool {
	if table == nil || col == nil {
		return false
	}
	plan := planRunColumns(&requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{col.ID},
	}, table, []string{col.ID}, false)
	for _, id := range plan.Columns {
		if id == col.ID {
			continue
		}
		for i := range table.Columns {
			if table.Columns[i].ID == id && columnLevelRunExecutes(&table.Columns[i]) {
				return true
			}
		}
	}
	for _, id := range plan.FollowingUnrun {
		if id == col.ID {
			continue
		}
		for i := range table.Columns {
			if table.Columns[i].ID == id && columnLevelRunExecutes(&table.Columns[i]) {
				return true
			}
		}
	}
	return false
}

// columnLevelRunExecutes reports whether the workflow runs this column on a column-level job.
// auto_trigger appends every later column. The row loop skips static columns. It skips a
// datasource column only when the run is not column-level. A regular child is filled by its parent.
func columnLevelRunExecutes(col *models.TableColumn) bool {
	if col.ColumnType == "static" {
		return false
	}
	if col.ParentColumnID != nil && *col.ParentColumnID != "" &&
		(col.WaterfallGroupID == nil || *col.WaterfallGroupID == "") {
		return false
	}
	return true
}

// isRunnableColumnType reports whether a run computes cells of this column type.
func isRunnableColumnType(columnType string) bool {
	return columnType == "processor" || columnType == "derived" || columnType == "out"
}

// rowsMatchingCellFilter keeps rows with at least one cell in columns that is
// empty (onlyEmpty) or failed (failedOnly). A missing cell counts as empty.
// Cells in flight (processing, queued) never match, so a filtered run does not
// run them twice.
func rowsMatchingCellFilter(rows []string, columns []string, cells []models.CellData, onlyEmpty bool, failedOnly bool) []string {
	byKey := make(map[[2]string]*models.CellData, len(cells))
	for i := range cells {
		byKey[[2]string{cells[i].RowID, cells[i].ColumnID}] = &cells[i]
	}
	kept := make([]string, 0, len(rows))
	for _, rowID := range rows {
		for _, colID := range columns {
			if cellMatchesRunFilter(byKey[[2]string{rowID, colID}], onlyEmpty, failedOnly) {
				kept = append(kept, rowID)
				break
			}
		}
	}
	return kept
}

// cellMatchesRunFilter: empty = missing, no value, or not_found; failed = failed or validation_failed.
func cellMatchesRunFilter(cell *models.CellData, onlyEmpty bool, failedOnly bool) bool {
	if cell == nil {
		return onlyEmpty
	}
	switch cell.ProcessingStatus {
	case "processing", "queued":
		return false
	case "failed", "validation_failed":
		if failedOnly {
			return true
		}
	case "not_found":
		return onlyEmpty
	}
	return onlyEmpty && isEmptyCellValue(cell)
}

func isEmptyCellValue(cell *models.CellData) bool {
	v := extractCellValue(cell)
	return v == nil || v == ""
}

// cleanupTimeout bounds cleanup that runs after the request's context ended.
const cleanupTimeout = 10 * time.Second

// cleanupContext returns a context for cleanup after a failure: the request's values without
// its cancellation or deadline, bounded by cleanupTimeout.
func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
}

type JobBatch struct {
	JobID   string
	Payload *events.TableExecutionPayload
}

// publishJobBatches publishes each batch to RabbitMQ. If one fails, the run reports an error,
// so nothing of it may keep going: batches already published are cancelled (the workflow stops
// them through the cancel signal or its DB check), the rest are failed, and every queued cell is
// released.
func (s *service) publishJobBatches(ctx context.Context, jobBatches []JobBatch) error {
	for i, batch := range jobBatches {
		err := s.eventProducer.PublishTableExecution(ctx, batch.Payload)
		if err == nil {
			continue
		}
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id": batch.JobID,
		}).Error("Failed to publish job to RabbitMQ")
		// The request's context may be what ended the publish (a client gone, or the hard
		// time limit of a token's table lock): clean up on a fresh, short-lived one.
		ctx, cancel := cleanupContext(ctx)
		defer cancel()

		published := make([]string, 0, i)
		for _, b := range jobBatches[:i] {
			published = append(published, b.JobID)
		}
		unpublished := make([]string, 0, len(jobBatches)-i)
		for _, b := range jobBatches[i:] {
			unpublished = append(unpublished, b.JobID)
		}
		if len(published) > 0 {
			if updErr := s.repo.BulkUpdateJobStatus(ctx, published, "cancelled"); updErr != nil {
				s.logger.WithError(ctx, updErr).WithFields(map[string]interface{}{"job_ids": published}).Error("Failed to cancel published jobs after a publish failure")
			}
			for _, jobID := range published {
				if pubErr := s.redisClient.Publish(ctx, redisChannelJobCancel, jobID); pubErr != nil {
					s.logger.WithError(ctx, pubErr).WithFields(map[string]interface{}{"job_id": jobID}).Warn("Failed to publish job cancellation signal — workflow service will detect via DB")
				}
			}
		}
		if updErr := s.repo.BulkUpdateJobStatus(ctx, unpublished, "failed"); updErr != nil {
			s.logger.WithError(ctx, updErr).WithFields(map[string]interface{}{"job_ids": unpublished}).Error("Failed to fail unpublished jobs")
		}
		// No workflow will ever end the unpublished jobs, so give their credit hold back now.
		// Published jobs give theirs back when the workflow picks them up: it sees "cancelled" and
		// ends them through terminateWorkflow, which sends job_completed (or the lost-job sweep does,
		// if the message never arrives). A second release of the same job is a no-op.
		if s.gateway != nil && s.gateway.QuotaService != nil {
			for _, b := range jobBatches[i:] {
				if _, qErr := s.gateway.QuotaService.TrackQuotaJobFailed(ctx, b.Payload.OrganizationID, b.Payload.WorkspaceID, "credits", b.JobID); qErr != nil {
					s.logger.WithError(ctx, qErr).WithFields(map[string]interface{}{"job_id": b.JobID}).Warn("Failed to release the credit hold of an unpublished job")
				}
			}
		}
		s.releaseQueuedCells(ctx, append(published, unpublished...))
		return fmt.Errorf("failed to publish job: %w", err)
	}
	return nil
}

func (s *service) resolveTargetData(ctx context.Context, tableID string, workspaceID string, req *requests.RunTableRequest, table *models.TableInstance) ([]string, []string, *string, error) {
	if err := rejectRunSelection(req); err != nil {
		return nil, nil, nil, err
	}
	// Every target type must only name columns of this table; the job and run log are
	// written from these ids.
	if len(req.ColumnIDs) > 0 {
		owned := make(map[string]struct{}, len(table.Columns))
		for _, c := range table.Columns {
			owned[c.ID] = struct{}{}
		}
		for _, id := range req.ColumnIDs {
			if _, ok := owned[id]; !ok {
				return nil, nil, nil, backenderr.NewValidationError("one or more columnIds do not belong to this table", nil)
			}
		}
	}
	switch req.TargetType {
	case requests.JobTargetTypeCell:
		return s.resolveCellTarget(ctx, tableID, workspaceID, req)
	case requests.JobTargetTypeColumn:
		return s.resolveColumnTarget(ctx, tableID, workspaceID, req, table)
	case requests.JobTargetTypeRow:
		return s.resolveRowTarget(ctx, tableID, workspaceID, req)
	case requests.JobTargetTypeTable:
		return s.resolveTableTarget(ctx, tableID, workspaceID, req)
	default:
		return nil, nil, nil, fmt.Errorf("unsupported target type: %s", req.TargetType)
	}
}

func (s *service) resolveCellTarget(ctx context.Context, tableID string, workspaceID string, req *requests.RunTableRequest) ([]string, []string, *string, error) {
	if len(req.RowIDs) == 0 || len(req.ColumnIDs) == 0 {
		return nil, nil, nil, fmt.Errorf("row ID and column ID is required for cell target type")
	}

	// Validate that row IDs exist and belong to this table
	validRows, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, req.RowIDs)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to validate row IDs: %w", err)
	}
	if len(validRows) == 0 {
		return nil, nil, nil, fmt.Errorf("no valid rows found for the specified row IDs")
	}

	// Validate that column IDs exist and belong to this table
	validColumns, err := s.repo.GetColumnsByIDs(ctx, req.ColumnIDs, tableID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to validate column IDs: %w", err)
	}
	if len(validColumns) == 0 {
		return nil, nil, nil, fmt.Errorf("no valid columns found for the specified column IDs")
	}

	// Extract valid row IDs
	validRowIDs := make([]string, len(validRows))
	for i, row := range validRows {
		validRowIDs[i] = row.ID
	}

	// Extract valid column IDs
	validColumnIDs := make([]string, len(validColumns))
	for i, col := range validColumns {
		validColumnIDs[i] = col.ID
	}

	return validRowIDs, validColumnIDs, nil, nil
}

func (s *service) resolveColumnTarget(ctx context.Context, tableID string, workspaceID string, req *requests.RunTableRequest, table *models.TableInstance) ([]string, []string, *string, error) {
	// For datasource columns, skip fetching rows - workflow service resolves rows itself
	if len(req.ColumnIDs) > 0 {
		for _, col := range table.Columns {
			if col.ID == req.ColumnIDs[0] && col.ColumnType == "datasource" {
				return []string{}, req.ColumnIDs, nil, nil
			}
		}
	}

	if req.Selection != nil {
		ids, err := s.selectedRunRowIDs(ctx, tableID, workspaceID, req.Selection)
		if err != nil {
			return nil, nil, nil, err
		}
		return ids, req.ColumnIDs, nil, nil
	}

	var targetRows []string

	// Get all row IDs if rowIds not provided
	if len(req.RowIDs) == 0 && len(req.ColumnIDs) > 0 {
		ids, _, err := s.repo.GetTableRowIDs(ctx, tableID, workspaceID, -1)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("failed to get table rows: %w", err)
		}
		targetRows = ids
	} else if len(req.RowIDs) > 0 {
		// Validate that row IDs exist and belong to this table, only return valid ones
		validRows, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, req.RowIDs)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("failed to validate row IDs: %w", err)
		}
		targetRows = make([]string, len(validRows))
		for i, row := range validRows {
			targetRows[i] = row.ID
		}
	}

	return targetRows, req.ColumnIDs, nil, nil
}

func (s *service) resolveRowTarget(ctx context.Context, tableID string, workspaceID string, req *requests.RunTableRequest) ([]string, []string, *string, error) {
	if req.Selection != nil {
		ids, err := s.selectedRunRowIDs(ctx, tableID, workspaceID, req.Selection)
		if err != nil {
			return nil, nil, nil, err
		}
		return ids, req.ColumnIDs, nil, nil
	}

	if len(req.RowIDs) == 0 {
		return nil, nil, nil, fmt.Errorf("row IDs are required for row target type")
	}

	// Validate that row IDs exist and belong to this table, only return valid ones
	validRows, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, req.RowIDs)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to validate row IDs: %w", err)
	}

	// Extract only the valid row IDs
	validRowIDs := make([]string, len(validRows))
	for i, row := range validRows {
		validRowIDs[i] = row.ID
	}

	return validRowIDs, req.ColumnIDs, nil, nil
}

func (s *service) resolveTableTarget(ctx context.Context, tableID string, workspaceID string, req *requests.RunTableRequest) ([]string, []string, *string, error) {
	// A table run over selected rows sends selection or rowIds; otherwise run every row
	if req.Selection != nil || len(req.RowIDs) > 0 {
		return s.resolveRowTarget(ctx, tableID, workspaceID, req)
	}
	ids, _, err := s.repo.GetTableRowIDs(ctx, tableID, workspaceID, -1)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to get table rows: %w", err)
	}
	return ids, req.ColumnIDs, nil, nil
}

// rejectRunSelection rejects a selection combined with rowIds, or used on a
// cell run. Row, column, and table runs resolve the selection instead of rowIds.
func rejectRunSelection(req *requests.RunTableRequest) error {
	if req == nil || req.Selection == nil {
		return nil
	}
	if len(req.RowIDs) > 0 {
		return backenderr.NewValidationError("selection cannot be combined with rowIds", nil)
	}
	switch req.TargetType {
	case requests.JobTargetTypeRow, requests.JobTargetTypeColumn, requests.JobTargetTypeTable:
		return nil
	default:
		return backenderr.NewValidationError("selection is only supported for row, column, and table target types", nil)
	}
}

// selectedRunRowIDs collects the selection in id order. Callers must not load
// the page of rows the client already has.
func (s *service) selectedRunRowIDs(ctx context.Context, tableID, workspaceID string, sel *requests.RowSelection) ([]string, error) {
	var ids []string
	_, err := s.forEachSelectedRowIDBatch(ctx, tableID, workspaceID, sel, func(batch []string) error {
		ids = append(ids, batch...)
		return nil
	})
	if err != nil {
		if isInvalidSelection(err) {
			return nil, backenderr.NewValidationError(err.Error(), nil)
		}
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":     tableID,
			"workspace_id": workspaceID,
		}).Error("Failed to resolve selected run rows")
		return nil, fmt.Errorf("resolve selected rows: %w", err)
	}
	return ids, nil
}

func isInvalidSelection(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return msg == "selection is required" || strings.HasPrefix(msg, "invalid selection")
}

func (s *service) createJobBatches(ctx context.Context, table *models.TableInstance, userID string, workspaceID string, planTier string, req *requests.RunTableRequest, targetRows []string, targetColumns []string, targetCellID *string) (_ []JobBatch, err error) {
	jobBatches := make([]JobBatch, 0)

	// Any failure after earlier batches reserved credits must give those holds back and fail
	// their queue rows; otherwise they stay pending until the reservation TTL.
	defer func() {
		if err == nil || len(jobBatches) == 0 {
			return
		}
		cleanupCtx, cancel := cleanupContext(ctx)
		defer cancel()
		ids := make([]string, 0, len(jobBatches))
		for _, b := range jobBatches {
			ids = append(ids, b.JobID)
			if s.gateway != nil && s.gateway.QuotaService != nil {
				if _, qErr := s.gateway.QuotaService.TrackQuotaJobFailed(cleanupCtx, req.OrganizationID, workspaceID, "credits", b.JobID); qErr != nil {
					s.logger.WithError(cleanupCtx, qErr).WithFields(map[string]interface{}{"job_id": b.JobID}).Warn("Failed to release the credit hold of an earlier batch")
				}
			}
		}
		if updErr := s.repo.BulkUpdateJobStatus(cleanupCtx, ids, "failed"); updErr != nil {
			s.logger.WithError(cleanupCtx, updErr).WithFields(map[string]interface{}{"job_ids": ids}).Error("Failed to fail earlier batches after a batch error")
		}
	}()

	// Check if this is a datasource column run
	isDatasourceColumnRun := false
	if req.TargetType == requests.JobTargetTypeColumn && len(targetColumns) > 0 {
		for _, col := range table.Columns {
			if col.ID == targetColumns[0] && col.ColumnType == "datasource" {
				isDatasourceColumnRun = true
				break
			}
		}
	}

	// For datasource column runs, create a single job without row batching
	// For all other runs, batch rows as usual
	var rowBatches [][]string
	if isDatasourceColumnRun {
		rowBatches = [][]string{{}} // single batch with empty rows
	} else {
		rowBatches = s.batchRows(targetRows)
	}

	for _, rowBatch := range rowBatches {
		jobID := uuid.Must(uuid.NewV7()).String()

		// Track quota if gateway is available
		if s.gateway != nil && s.gateway.QuotaService != nil {
			// Generate fingerprint for this job request
			fingerprint := utils.GenerateJobFingerprint(utils.JobFingerprintParams{
				OrgID:         req.OrganizationID,
				WorkspaceID:   workspaceID,
				TableID:       table.ID,
				TargetType:    string(req.TargetType),
				TargetColumns: targetColumns,
				TargetRows:    rowBatch,
				AdditionalData: map[string]interface{}{
					"jobType":     req.JobType,
					"rowLimit":    req.RowLimit,
					"startingRow": req.StartingRow,
					"priority":    req.Priority,
				},
			})
			credits, err := s.runCredits(ctx, table, workspaceID, req, targetColumns, len(rowBatch), isDatasourceColumnRun)
			if err != nil {
				return nil, err
			}

			// total no. of action cells to be processed per row
			actionColumnsCount, err := s.repo.GetAllActionColumnsCount(ctx, table.ID)
			if err != nil {
				s.logger.WithError(ctx, err).Error("Failed to get action columns count")
				// Don't fail the whole operation, just log warning and continue
				actionColumnsCount = 0
			}
			if len(req.SkipColumnIDs) > 0 {
				actionColumnsCount = actionCellsPerRow(table, req.SkipColumnIDs)
			}
			s.logger.WithFields(ctx, map[string]interface{}{
				"job_id":               jobID,
				"org_id":               req.OrganizationID,
				"credits":              credits,
				"credit_cost_estimate": table.CreditCostEstimate,
				"batch_row_count":      len(rowBatch),
				"action_columns_count": actionColumnsCount,
				"fingerprint":          fingerprint,
			}).Info("Reserving quota")

			totalCells := 0
			if !isDatasourceColumnRun {
				// For cell/column runs only the target column(s) are processed; for row/table
				// runs the workflow processes all action columns for each row.
				switch req.TargetType {
				case requests.JobTargetTypeCell, requests.JobTargetTypeColumn:
					totalCells = len(targetColumns) * len(rowBatch)
				default:
					totalCells = int(actionColumnsCount) * len(rowBatch)
				}
			}

			// Reserve quota using workspace ID from header
			result, err := s.gateway.QuotaService.TrackQuotaInitiate(
				ctx,
				req.OrganizationID,
				workspaceID,
				"credits",
				jobID,
				credits,
				fingerprint,
				totalCells,
			)
			if err != nil {
				s.logger.WithError(ctx, err).Error("Failed to track quota")
				return nil, fmt.Errorf("failed to track quota: %w", err)
			}

			if !result.Allowed {
				if result.Status == gatewayinterfaces.ReserveStatusDailyCeilingExceeded {
					return nil, backenderr.NewAgentDailyCreditCeilingExceededError()
				}
				// The pre-flight check passed but credits were consumed by a concurrent
				// operation before this batch could reserve them.
				s.logger.WithFields(ctx, map[string]interface{}{
					"job_id":       jobID,
					"workspace_id": workspaceID,
					"org_id":       req.OrganizationID,
					"batch":        len(rowBatch),
				}).Warn("Mid-batch quota denial after pre-flight passed — concurrent credit consumption detected")
				return nil, backenderr.NewCreditsConcurrentlyConsumedError()
			}

			s.logger.WithFields(ctx, map[string]interface{}{
				"job_id":               jobID,
				"workspace_id":         workspaceID,
				"org_id":               req.OrganizationID,
				"credits":              credits,
				"credit_cost_estimate": table.CreditCostEstimate,
				"batch_row_count":      len(rowBatch),
				"fingerprint":          fingerprint,
			}).Info("Quota reserved successfully")
		}

		// Create job queue entry
		priority := 5
		if req.Priority != nil {
			priority = *req.Priority
		}

		startingRow := 1
		if req.StartingRow != nil {
			startingRow = *req.StartingRow
		}

		job := &models.JobQueue{
			ID:              jobID,
			OrganizationID:  req.OrganizationID,
			TableInstanceID: table.ID,
			JobType:         req.JobType,
			TargetType:      models.JobTargetType(req.TargetType),
			TargetRows:      models.StringArray(rowBatch),
			TargetColumns:   models.StringArray(targetColumns),
			TargetCellID:    targetCellID,
			RowLimit:        req.RowLimit,
			StartingRow:     startingRow,
			Priority:        priority,
			Status:          "queued",
			CreatedByUserID: &userID,
			ScheduledJobID:  req.ScheduledJobID,
		}

		if err := s.repo.CreateJobQueue(ctx, job); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to create job queue entry")
			// Cancel quota reservation on job creation failure, on a fresh context: the
			// request's may be what ended the insert.
			if s.gateway != nil && s.gateway.QuotaService != nil {
				cleanupCtx, cancel := cleanupContext(ctx)
				// Calls Job Complete which would handle canceling the reservation of remaining delta
				_, _ = s.gateway.QuotaService.TrackQuotaJobFailed(cleanupCtx, req.OrganizationID, workspaceID, "credits", jobID)
				cancel()
			}
			return nil, fmt.Errorf("failed to create job: %w", err)
		}

		// Build RabbitMQ payload
		payload := s.workflowPayload(jobID, userID, workspaceID, planTier, table, req, targetColumns, rowBatch)
		if ent, entErr := s.getWorkspaceEntitlement(ctx, workspaceID); entErr == nil && ent != nil && !ent.IsSelfHost() {
			if ent.MaxConcurrentTableRuns != nil && *ent.MaxConcurrentTableRuns > 0 {
				payload.MaxConcurrentJobs = *ent.MaxConcurrentTableRuns
			}
			if ent.MonthlyCellRunsLimit != nil && *ent.MonthlyCellRunsLimit > 0 {
				payload.MonthlyCellRunsLimit = *ent.MonthlyCellRunsLimit
			}
			if ent.MaxCellPayloadBytes != nil && *ent.MaxCellPayloadBytes > 0 {
				payload.MaxCellPayloadBytes = *ent.MaxCellPayloadBytes
			}
		}
		if planTier == "enterprise_plan" || (req != nil && req.IsWebhookTrigger) {
			payload.PriorityQueue = true
		}

		jobBatches = append(jobBatches, JobBatch{
			JobID:   jobID,
			Payload: payload,
		})
	}

	return jobBatches, nil
}

func isColumnOrCellTarget(req *requests.RunTableRequest) bool {
	return req.TargetType == requests.JobTargetTypeColumn || req.TargetType == requests.JobTargetTypeCell
}

// runCredits returns the milicredits a run of rowCount rows reserves. createJobBatches calls it
// per batch; the run estimate calls it once for every selected row.
func (s *service) runCredits(ctx context.Context, table *models.TableInstance, workspaceID string, req *requests.RunTableRequest, targetColumns []string, rowCount int, isDatasourceColumnRun bool) (int, error) {
	if isMultiColumnRun(req) {
		// Each named column is priced on its own (a waterfall parent with its group). The
		// workflow runs exactly the named columns and their providers (planRun): an
		// auto_trigger on a named column does not add later columns to a multi-column run.
		total := 0
		for _, id := range multiColumnPriced(table, targetColumns) {
			credits, err := s.singleColumnCredits(ctx, table, workspaceID, id, rowCount, false)
			if err != nil {
				return 0, err
			}
			total += credits
		}
		return total, nil
	}
	// A datasource column run is priced as the datasource call unless runDownstream is set,
	// as on the release branch (see runPlan: going downstream, the workflow runs nothing).
	// A cell run on an auto-trigger column runs the same columns as a column run.
	if plan := s.planRun(req, table, targetColumns); plan.pricesDownstream(req, targetColumns, isDatasourceColumnRun) {
		// Downstream: credits for the columns the run plan executes
		return s.calculateCreditsForColumns(ctx, table, rowCount, plan.pricedColumns())
	}
	if isColumnOrCellTarget(req) && len(targetColumns) > 0 {
		// One column (a waterfall parent's providers are priced through its group). A cell run
		// is priced like a column run of the same column: the workflow runs that column alone
		// in the row. A run naming several columns that is not a multi-column run runs the
		// first only (buildPayload sends it as the one column).
		return s.singleColumnCredits(ctx, table, workspaceID, targetColumns[0], rowCount, isDatasourceColumnRun)
	}
	// Row/table run: calculate credits per column type
	return s.calculateCreditsForColumns(ctx, table, rowCount, nil)
}

// multiColumnPriced returns the columns a multi-column run is priced for, one by one, as the
// workflow runs them (selectColumnSequence):
//   - a waterfall whose parent is named runs every provider of the group: it is priced once,
//     through its parent (the group estimate), whatever order its members are named in;
//   - a provider named without its parent runs on its own and is priced at its own action
//     price;
//   - any other named column is priced on its own (named twice, twice, as before).
func multiColumnPriced(table *models.TableInstance, targetColumns []string) []string {
	byID := make(map[string]*models.TableColumn, len(table.Columns))
	for i := range table.Columns {
		byID[table.Columns[i].ID] = &table.Columns[i]
	}
	named := make(map[string]bool, len(targetColumns))
	for _, id := range targetColumns {
		named[id] = true
	}
	out := []string{}
	seen := map[string]bool{}
	for _, id := range targetColumns {
		c := byID[id]
		if c == nil {
			continue
		}
		priced := id
		if isWaterfallProviderColumn(c) && named[*c.ParentColumnID] && byID[*c.ParentColumnID] != nil {
			priced = *c.ParentColumnID // the whole group runs: price it through its parent
		}
		if isWaterfallParentColumn(byID[priced]) {
			if seen[priced] {
				continue // the group is priced once
			}
			seen[priced] = true
		}
		out = append(out, priced)
	}
	return out
}

// isRichAPISearchAction reports whether actionKey is one of the hosted RichAPI V2 search
// actions whose credit reservation and settlement use the column's requested limit.
func isRichAPISearchAction(actionKey string) bool {
	switch actionKey {
	case "texau-lead-search", "texau-company-search", "texau-job-search":
		return true
	default:
		return false
	}
}

// perRecordCount is the number of records a per_record datasource column is held and estimated
// on: max_count, or for a hosted search action the limit the column asks for when that is lower.
func (s *service) perRecordCount(ctx context.Context, workspaceID string, pricing ActionPricing, datasourceConfig interface{}) int {
	count := pricing.MaxCount
	if !isRichAPISearchAction(pricing.ActionKey) || datasourceConfig == nil || !s.texauProvidersFor(ctx, workspaceID) {
		return count
	}
	config, _ := s.parseJSONBToMap(datasourceConfig)
	inputs, _ := config["input_mapping"].(map[string]interface{})
	if limit, err := strconv.Atoi(fmt.Sprint(inputs["limit"])); err == nil && limit > 0 && limit < count {
		count = limit
	}
	return count
}

// singleColumnCredits prices a run of one column over rowCount rows.
func (s *service) singleColumnCredits(ctx context.Context, table *models.TableInstance, workspaceID, columnID string, rowCount int, isDatasourceColumnRun bool) (int, error) {
	billingEnabled := s.config != nil && s.config.Features.BillingEnabled
	var credits int
	// Find the column in the table
	var column *models.TableColumn
	for i := range table.Columns {
		if table.Columns[i].ID == columnID {
			column = &table.Columns[i]
			break
		}
	}
	if column != nil && column.ColumnType == "out" && s.isOutgoingWebhookColumn(column) {
		// Outgoing webhook columns: flat 1 credit in milicredits, multiplied by rows
		credits = milicreditsPerCredit * rowCount
	} else if column != nil && column.ColumnType == "derived" && column.WaterfallGroup != nil {
		// Derived waterfall column: use creditCostEstimate directly from preloaded WaterfallGroup
		credits = column.WaterfallGroup.CreditCostEstimate * rowCount
	} else if column != nil && column.ActionID != nil && *column.ActionID != "" {
		if column.ColumnType == "datasource" {
			if !s.texauProvidersFor(ctx, workspaceID) && s.isRichAPIActionColumn(ctx, *column.ActionID) && s.isRichAPIConnected(ctx, workspaceID) {
				s.logger.WithFields(ctx, map[string]interface{}{
					"action_id":   *column.ActionID,
					"column_id":   column.ID,
					"workspaceId": workspaceID,
				}).Info("RichAPI-connected workspace: reserving 0 platform credits for datasource action")
				return 0, nil
			}
			// Datasource columns: use getActionPricing to support per_record pricing.
			// per_record takes priority when > 0 (applies to actions with outputsMultipleResults=true).
			pricing, credErr := s.getActionPricing(ctx, *column.ActionID)
			if credErr != nil {
				if billingEnabled {
					return 0, credErr
				}
				s.logger.WithError(ctx, credErr).Warn("Failed to get action pricing for datasource column, falling back to table credit cost estimate")
				credits = table.CreditCostEstimate
			} else if pricing.PerRecord > 0 {
				if pricing.MaxCount <= 0 {
					return 0, backenderr.NewValidationError(fmt.Sprintf("action %s has per_record pricing (%d milicredits) but no max_count configured in pagination config", *column.ActionID, pricing.PerRecord), nil)
				}
				count := s.perRecordCount(ctx, workspaceID, pricing, column.DatasourceConfig)
				credits = pricing.PerRecord * count
				s.logger.WithFields(ctx, map[string]interface{}{
					"action_id":        *column.ActionID,
					"column_id":        column.ID,
					"pricing_type":     "per_record",
					"per_record":       pricing.PerRecord,
					"result_count":     count,
					"credits_reserved": credits,
				}).Info("Datasource column credit reservation: per_record x result count")
			} else {
				// Flat basic credits -- no per-row charge
				credits = pricing.Basic
				s.logger.WithFields(ctx, map[string]interface{}{
					"action_id":        *column.ActionID,
					"column_id":        column.ID,
					"pricing_type":     "basic",
					"credits_reserved": credits,
				}).Info("Datasource column credit reservation: basic (flat)")
			}
		} else {
			if column.ColumnType == "processor" {
				var credErr error
				credits, credErr = s.calculateProcessorActionCredits(ctx, workspaceID, column.ID, *column.ActionID, rowCount)
				if credErr != nil {
					if billingEnabled || errors.Is(credErr, errProcessorPerRecordMissingMaxCount) {
						return 0, credErr
					}
					s.logger.WithError(ctx, credErr).Warn("Failed to get processor action pricing for column, falling back to table credit cost estimate")
					credits = table.CreditCostEstimate * rowCount
				}
			} else {
				colCredits, credErr := s.getActionBasicCredits(ctx, *column.ActionID)
				if credErr != nil {
					if billingEnabled {
						return 0, credErr
					}
					s.logger.WithError(ctx, credErr).Warn("Failed to get action credits for column, falling back to table credit cost estimate")
					credits = table.CreditCostEstimate * rowCount
				} else {
					credits = colCredits * rowCount
				}
			}
		}
	} else if column != nil && column.ColumnType == "processor" && column.ProcessorConfig != nil {
		// AI column (processor with promptConfig): get credits from AI model or Http Config
		colCredits, credErr := s.getAIOrHttpColumnCredits(ctx, workspaceID, column)
		if credErr != nil {
			if billingEnabled {
				return 0, credErr
			}
			s.logger.WithError(ctx, credErr).Warn("Failed to get AI model credits for processor column, falling back to table credit cost estimate")
			credits = table.CreditCostEstimate * rowCount
		} else {
			// AI processor columns: model credits * number of rows
			credits = colCredits * rowCount
		}
	} else {
		// No action ID, fallback
		if isDatasourceColumnRun {
			credits = table.CreditCostEstimate
		} else {
			credits = table.CreditCostEstimate * rowCount
		}
	}
	return credits, nil
}

// createQuotaDeniedJobRecord writes a single failed JobQueue entry to preserve the audit
// trail when a pre-flight credit check rejects a run before any batches are created.
func (s *service) createQuotaDeniedJobRecord(ctx context.Context, table *models.TableInstance, userID, workspaceID string, req *requests.RunTableRequest, targetRows, targetColumns []string, targetCellID *string, planTier string) {
	jobID := uuid.Must(uuid.NewV7()).String()
	errorMsg := "oops! you have reached your credit limit. please buy more credits to continue"
	now := time.Now()

	priority := 5
	if req.Priority != nil {
		priority = *req.Priority
	}
	startingRow := 1
	if req.StartingRow != nil {
		startingRow = *req.StartingRow
	}

	failedJob := &models.JobQueue{
		ID:              jobID,
		OrganizationID:  req.OrganizationID,
		TableInstanceID: table.ID,
		JobType:         req.JobType,
		TargetType:      models.JobTargetType(req.TargetType),
		TargetRows:      models.StringArray(targetRows),
		TargetColumns:   models.StringArray(targetColumns),
		TargetCellID:    targetCellID,
		RowLimit:        req.RowLimit,
		StartingRow:     startingRow,
		Priority:        priority,
		Status:          "failed",
		QueuedAt:        now,
		StartedAt:       &now,
		CompletedAt:     &now,
		ErrorMessage:    &errorMsg,
		CreatedByUserID: &userID,
		ScheduledJobID:  req.ScheduledJobID,
	}

	if err := s.repo.CreateJobQueue(ctx, failedJob); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id":       jobID,
			"workspace_id": workspaceID,
		}).Warn("Failed to create quota-denied job queue entry")
	}
}

func (s *service) batchRows(rows []string) [][]string {
	batches := make([][]string, 0)
	maxRowsPerBatch := clientconfig.GetEnvInt(maxRowsPerBatchEnvKey, DefaultMaxRowsPerBatch)
	if maxRowsPerBatch <= 0 {
		maxRowsPerBatch = DefaultMaxRowsPerBatch
	}

	for i := 0; i < len(rows); i += maxRowsPerBatch {
		end := i + maxRowsPerBatch
		if end > len(rows) {
			end = len(rows)
		}
		batches = append(batches, rows[i:end])
	}
	return batches
}

// workflowPayload builds the message createJobBatches publishes for one batch of rows. The
// column policy for personal access tokens reads the same payload (payloadRunStarts), so what
// it checks is what the workflow service runs.
func (s *service) workflowPayload(jobID, userID, workspaceID, planTier string, table *models.TableInstance, req *requests.RunTableRequest, targetColumns []string, rowBatch []string) *events.TableExecutionPayload {
	payload := s.buildPayload(jobID, userID, req.OrganizationID, workspaceID, planTier, table.ID, req.TargetType, targetColumns, rowBatch, req.ScheduledJobID, req.RunDownstream)
	payload.ForceRerun = req.ForceRerun
	payload.RecomputeFormulas = req.RecomputeFormulas
	if req.JobType == "auto_trigger" {
		payload.AutoTriggerOnly = true
	}
	if isMultiColumnRun(req) {
		payload.ColumnIDs = targetColumns
		payload.OnlyEmpty = req.OnlyEmpty
		payload.FailedOnly = req.FailedOnly()
	}
	if req.AgentRestricted {
		payload.AgentRestricted = true
		payload.AgentApprovedColumnIDs = append([]string{}, req.AgentApprovedColumnIDs...)
		payload.AgentGrantID = req.AgentGrantID
	}
	payload.SkipColumnIDs = req.SkipColumnIDs
	payload.DripAttempt = req.DripAttempt
	if s.repo != nil {
		if ws, wsErr := s.repo.GetWorkspaceByID(context.Background(), workspaceID); wsErr == nil && ws != nil && ws.Settings != nil {
			if rawCtx, exists := ws.Settings["aiContext"]; exists && rawCtx != nil {
				switch v := rawCtx.(type) {
				case string:
					payload.WorkspaceAIContext = strings.TrimSpace(v)
				default:
					if b, err := json.Marshal(v); err == nil {
						payload.WorkspaceAIContext = string(b)
					}
				}
			}
		}
	}
	return payload
}

func (s *service) buildPayload(jobID, userID, organizationID, workspaceID, planTier, tableID string, targetType requests.JobTargetType, columnIDs []string, rowIDs []string, schedulerID *string, runDownstream bool) *events.TableExecutionPayload {
	timestamp := time.Now().UTC().Format(time.RFC3339)

	var columnID *string
	if len(columnIDs) > 0 {
		columnID = &columnIDs[0]
	}

	payload := &events.TableExecutionPayload{
		EventType:       "workflow",
		TableInstanceID: tableID,
		JobID:           jobID,
		OrganizationID:  organizationID,
		UserID:          userID,
		WorkspaceID:     workspaceID,
		PlanTier:        planTier,
		ColumnID:        columnID,
		SchedulerID:     schedulerID,
		RunDownstream:   runDownstream,
		Timestamp:       timestamp,
	}

	switch targetType {
	case requests.JobTargetTypeCell:
		payload.RowIDs = rowIDs
		payload.ColumnID = columnID
	case requests.JobTargetTypeRow:
		payload.RowIDs = rowIDs
		payload.ColumnID = nil
	case requests.JobTargetTypeColumn:
		if len(rowIDs) > 0 {
			payload.RowIDs = rowIDs
		}
	case requests.JobTargetTypeTable:
		payload.RowIDs = rowIDs
		payload.ColumnID = nil
	}

	return payload
}

// validateAndAssignAccounts checks datasource or processor columns for missing accountId
// and attempts to auto-assign: the TexAu account, for this run only, for a TexAu-provided
// package on hosted, and the workspace's integration connection for any other.
// Webhook datasource, ai, derived and output columns are skipped as they don't require an account.
// validateAndAssignAccounts checks the columns in only, or every column when only is empty.
func (s *service) validateAndAssignAccounts(ctx context.Context, table *models.TableInstance, only []string) error {
	return s.validateAndAssignAccountsSkipping(ctx, table, only, nil)
}

// validateAndAssignAccountsSkipping is validateAndAssignAccounts, except that a column in
// skipMissing with no account and no connection to assign is left as it is instead of refusing
// the run. One that references a connection of another workspace is still refused: the stored
// reference would otherwise be used.
func (s *service) validateAndAssignAccountsSkipping(ctx context.Context, table *models.TableInstance, only []string, skipMissing map[string]bool) error {
	for i := range table.Columns {
		col := &table.Columns[i]
		if len(only) > 0 && !slices.Contains(only, col.ID) {
			continue
		}

		// Only check datasource or processor columns
		if col.ColumnType != "datasource" && col.ColumnType != "processor" {
			continue
		}

		// Skip webhook datasource columns (they don't need an account)
		if col.WebhookConfigID != nil && *col.WebhookConfigID != "" {
			continue
		}

		// An accountId already on the column is kept only when this workspace may use it.
		// One from another workspace (set before the bind check existed, or through a
		// crafted request) or a TexAu key that is no longer active is treated as unset, so
		// it is replaced below or the run stops.
		hosted := s.texauProvidersFor(ctx, table.WorkspaceID)
		usableAccount, foreignAccount := false, false
		if col.AccountID != nil && *col.AccountID != "" {
			var err error
			usableAccount, err = s.accountUsableInWorkspace(ctx, table.WorkspaceID, *col.AccountID)
			if err != nil {
				return fmt.Errorf("column %s: %w", col.DisplayName, err)
			}
			if usableAccount && !hosted {
				continue
			}
			if !usableAccount {
				foreignAccount = true
				s.logger.WithFields(ctx, map[string]interface{}{
					"column_id":    col.ID,
					"account_id":   *col.AccountID,
					"workspace_id": table.WorkspaceID,
				}).Warn("Column references a connection its workspace cannot use; ignoring it")
				col.AccountID = nil
			}
		}

		// Must have an actionId to look up the package
		if col.ActionID == nil || *col.ActionID == "" {
			continue
		}

		// Get the action to find its packageId
		action, err := s.repo.GetActionByID(ctx, *col.ActionID)
		if err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id": col.ID,
				"action_id": *col.ActionID,
			}).Error("Failed to get action for datasource/processor column")
			return fmt.Errorf("failed to get action for column %s: %w", col.DisplayName, err)
		}

		if action.PackageID == nil || *action.PackageID == "" {
			// Action doesn't have a package, skip account validation
			continue
		}

		// get the package to check if it's Texau provided (Texau provided packages don't require workspace integration accounts)
		pkg, err := s.repo.GetPackageByID(ctx, *action.PackageID)
		if err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":  col.ID,
				"action_id":  *col.ActionID,
				"package_id": *action.PackageID,
			}).Error("Failed to get package for datasource/processor column")
			return fmt.Errorf("failed to get package for column %s: %w", col.DisplayName, err)
		}

		if hosted && runsOnTexauAccount(pkg) {
			// Bind this run only. The worker resolves the current key again at execution.
			col.AccountID = nil
			accountID, err := s.texauAccountFor(ctx, pkg, *action.PackageID)
			if err != nil {
				if skipMissing[col.ID] {
					// The waterfall falls through to its next provider. texauAccountFor has logged
					// a missing key; refuseUnservableWaterfalls refuses when no provider is left.
					if _, missing := backenderr.IsDomainError(err); !missing {
						s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
							"column_id":  col.ID,
							"package_id": *action.PackageID,
						}).Error("Failed to look up the TexAu account of a waterfall provider")
					}
					continue
				}
				return err
			}
			col.AccountID = &accountID
			continue
		}
		if usableAccount {
			continue
		}

		if pkg != nil {
			// Self-hosted AI Ark uses a workspace connection even though the catalog
			// marks the package TexAu-provided for hosted.
			if pkg.IsTexauProvided && pkg.PackageKey != "ai-ark" {
				continue
			}
			authConfig, err := s.parseJSONConfig(pkg.AuthConfig)
			if err != nil {
				s.logger.WithError(ctx, err).Error("Failed to parse auth config")
				return fmt.Errorf("%s has invalid auth configuration: %w", pkg.DisplayName, err)
			}
			// If the package has an auth config with type "none", it doesn't require an account
			if authConfig != nil {
				if authType, ok := authConfig["type"].(string); ok && authType == "none" {
					continue
				}
			}
		}

		// Try to get workspace integration connection
		connection, err := s.repo.GetWorkspaceIntegrationConnection(ctx, table.WorkspaceID, *action.PackageID)
		if err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":    col.ID,
				"workspace_id": table.WorkspaceID,
				"package_id":   *action.PackageID,
			}).Error("Failed to get workspace integration connection")
			return fmt.Errorf("failed to check integration connection for column %s: %w", col.DisplayName, err)
		}

		if connection == nil {
			if skipMissing[col.ID] && !foreignAccount {
				// A waterfall provider the run pulls in: the waterfall falls through to its
				// next provider at run time.
				s.logger.WithFields(ctx, map[string]interface{}{
					"column_id":  col.ID,
					"package_id": *action.PackageID,
				}).Info("Waterfall provider has no connected account; the run goes ahead without it")
				continue
			}
			// No connection found - return error that account must be configured
			return backenderr.MissingIntegrationAccount(col.DisplayName)
		}

		// Found a connection - update the column with the accountId
		s.logger.WithFields(ctx, map[string]interface{}{
			"column_id":     col.ID,
			"connection_id": connection.ID,
			"workspace_id":  table.WorkspaceID,
			"package_id":    *action.PackageID,
		}).Info("Auto-assigning account to datasource/processor column")

		if err := s.repo.UpdateTableColumn(ctx, col.ID, map[string]interface{}{
			"accountId": connection.ID,
		}); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":     col.ID,
				"connection_id": connection.ID,
			}).Error("Failed to update column with accountId")
			return fmt.Errorf("failed to assign account to column %s: %w", col.DisplayName, err)
		}

		// Update the in-memory column as well
		col.AccountID = &connection.ID
	}

	return nil
}

// isOutgoingWebhookColumn checks if a column is an active outgoing webhook
func (s *service) isOutgoingWebhookColumn(col *models.TableColumn) bool {
	if col.ColumnType != "out" || col.OutConfig == nil {
		return false
	}

	outConfigMap, err := s.parseJSONConfig(col.OutConfig)
	if err != nil || outConfigMap == nil {
		return false
	}

	// Any reading of a config with two keys for one field counts (the stricter price).
	for _, reading := range columncfg.StoredReadings(outConfigMap) {
		configType, _ := reading["type"].(string)
		isActive, _ := reading["isActive"].(bool)
		if configType == "OUTGOING" && isActive {
			return true
		}
	}
	return false
}

// calculateCreditsForColumns calculates total credits by summing per-column credits.
// With only set, just those columns are included (a downstream run: runPlan.pricedColumns).
// Waterfall groups are charged once per group (using WaterfallGroup.CreditCostEstimate), regardless of
// how many provider/derived columns from that group are present.
// With only nil, all columns are included (row/table run).
func (s *service) calculateCreditsForColumns(ctx context.Context, table *models.TableInstance, rowCount int, only []string) (int, error) {
	totalCredits := 0
	billingEnabled := s.config != nil && s.config.Features.BillingEnabled
	chargedWaterfallGroups := make(map[string]struct{})

	var pick map[string]bool
	if only != nil {
		pick = make(map[string]bool, len(only))
		for _, id := range only {
			pick[id] = true
		}
	}
	examined := 0
	for i := range table.Columns {
		col := &table.Columns[i]
		if pick != nil && !pick[col.ID] {
			continue
		}
		examined++
		if col.WaterfallGroupID != nil && *col.WaterfallGroupID != "" {
			groupID := *col.WaterfallGroupID
			if _, seen := chargedWaterfallGroups[groupID]; !seen {
				if col.WaterfallGroup != nil {
					totalCredits += col.WaterfallGroup.CreditCostEstimate * rowCount
				} else {
					s.logger.WithFields(ctx, map[string]interface{}{
						"column_id":          col.ID,
						"waterfall_group_id": groupID,
					}).Warn("Waterfall group relation not preloaded while calculating credits")
				}
				chargedWaterfallGroups[groupID] = struct{}{}
			}
			continue
		}

		switch col.ColumnType {
		case "out":
			if s.isOutgoingWebhookColumn(col) {
				// Outgoing webhook: flat 1 credit in milicredits, not multiplied by rows
				totalCredits += milicreditsPerCredit * rowCount
			}
			// API-based output columns with actionID are handled below

		case "datasource":
			// Datasource columns: flat credits from action pricing, not multiplied by rows
			continue // Skip as datasource only run on jobtargetTypeColumn and handled in getActionBasicCredits

		case "derived":
			// Derived (non-waterfall) columns: 0 credits.

		case "processor":

			if col.ActionID != nil && *col.ActionID != "" {
				colCredits, err := s.calculateProcessorActionCredits(ctx, table.WorkspaceID, col.ID, *col.ActionID, rowCount)
				if err != nil {
					s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
						"column_id": col.ID,
						"action_id": *col.ActionID,
					}).Warn("Failed to get action credits for processor column")
					if billingEnabled || errors.Is(err, errProcessorPerRecordMissingMaxCount) {
						return 0, err
					}
					continue
				} else {
					totalCredits += colCredits
				}
			} else if col.ProcessorConfig != nil {
				// Check if it's an AI column (has ProcessorConfig with promptConfig)
				colCredits, err := s.getAIOrHttpColumnCredits(ctx, table.WorkspaceID, col)
				if err == nil {
					totalCredits += colCredits * rowCount
				} else {
					s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
						"column_id": col.ID,
					}).Warn("Failed to get AI model credits for processor column")
					if billingEnabled {
						return 0, err
					}
				}
			}
		}
		// static columns: 0 credits
	}

	// Fallback: only when there were no columns to examine at all (can't distinguish
	// "no data to compute from" from "genuinely 0 credits") do we use the stored table
	// estimate. A real 0 total (e.g. an all-static table, or every processor column on
	// it zeroed by a RichAPI connection) must be returned as-is — silently substituting
	// the stale table.CreditCostEstimate here would defeat the RichAPI zero-credit
	// discount on both the real reservation path (createJobBatches,
	// calculateAffordableRows) and the display path (GetTableByID).
	if examined == 0 {
		return table.CreditCostEstimate * rowCount, nil
	}

	return totalCredits, nil
}

// requireRichAPIForRun blocks a run when platform providers are off (self-hosted) and a target
// column executes under a TexAu-provided package without a key: RichAPI without a verified
// workspace key, or any other TexAu-provided package (AI Ark, for one) with no connection in
// the workspace. Waterfall providers are left to the worker, which moves on to the next one.
// An empty target list means every column (row and table runs resolve no column ids).
func (s *service) requireRichAPIForRun(ctx context.Context, workspaceID string, table *models.TableInstance, targetColumns []string) error {
	if s.texauProvidersFor(ctx, workspaceID) {
		return nil
	}
	if table == nil {
		return nil
	}
	ids := targetColumns
	if len(ids) == 0 {
		ids = make([]string, len(table.Columns))
		for i, col := range table.Columns {
			ids[i] = col.ID
		}
	}
	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	richAPI := false
	for _, col := range table.Columns {
		if _, ok := wanted[col.ID]; !ok || col.ActionID == nil || *col.ActionID == "" {
			continue
		}
		if s.isRichAPIActionColumn(ctx, *col.ActionID) {
			richAPI = true
			continue
		}
		if err := s.requireTexauPackageKey(ctx, workspaceID, &col); err != nil {
			return err
		}
	}
	if !richAPI || s.isRichAPIConnected(ctx, workspaceID) {
		return nil
	}
	return backenderr.NewRichAPINotConnectedError()
}

// requireTexauPackageKey refuses a column of a TexAu-provided package (other than RichAPI) when
// the workspace has no key for it, as the call would go out unauthenticated. Packages that need
// no key, columns bound to a key of the workspace and waterfall providers pass.
func (s *service) requireTexauPackageKey(ctx context.Context, workspaceID string, col *models.TableColumn) error {
	if isWaterfallProviderColumn(col) {
		return nil
	}
	action, err := s.repo.GetActionByID(ctx, *col.ActionID)
	if err != nil || action == nil || action.PackageID == nil || *action.PackageID == "" {
		return nil
	}
	pkg, err := s.repo.GetPackageByID(ctx, *action.PackageID)
	if err != nil || pkg == nil || !pkg.IsTexauProvided || pkg.PackageKey == richAPIPackageKey {
		return nil
	}
	if auth, err := s.parseJSONConfig(pkg.AuthConfig); err == nil && auth["type"] == "none" {
		return nil
	}
	if col.AccountID != nil && *col.AccountID != "" {
		if ok, _ := s.accountUsableInWorkspace(ctx, workspaceID, *col.AccountID); ok {
			return nil
		}
	}
	conn, err := s.repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, *action.PackageID)
	if err != nil || conn != nil {
		return nil // a failed lookup lets the worker decide
	}
	// Not RICHAPI_NOT_CONNECTED: the web answers that code with the RichAPI key dialog.
	return backenderr.NewDomainError(
		backenderr.CodeMissingIntegrationAccount,
		fmt.Sprintf("Connect your %s key in Integrations to run this column.", pkg.DisplayName),
		http.StatusBadRequest,
		map[string]interface{}{"packageKey": pkg.PackageKey},
	)
}

// isRichAPIConnected reports whether the workspace has a currently-verified RichAPI
// connection, via the shared "richapi:verified:{workspaceID}" Redis flag (set by
// ConnectWithAPIKey/DisconnectIntegration in integration_service.go). On a Redis miss or error
// it falls back to Postgres and caches whatever it finds (positive or negative) so
// subsequent reservation checks skip the DB. Fails closed (false) on a database error, so a
// lookup failure charges the normal platform price rather than silently zeroing it.
func (s *service) isRichAPIConnected(ctx context.Context, workspaceID string) bool {
	if workspaceID == "" || s.redisClient == nil {
		return false
	}
	key := fmt.Sprintf("richapi:verified:%s", workspaceID)

	val, err := s.redisClient.Get(ctx, key)
	if err == nil && val != "" {
		return val != richAPINotConnectedValue
	}

	// Redis miss or error - fall back to DB. Only negative-cache a genuine "no connection
	// found" result (gorm.ErrRecordNotFound) - the Redis key has no TTL, so caching
	// "false" for a transient DB error (timeout, connection blip) would permanently
	// mark a truly-connected workspace as disconnected until someone manually clears
	// the key. On any other error, fail closed for this call only and let the next
	// check retry the DB.
	accountID, err := s.repo.GetVerifiedRichAPIWorkspaceKeyID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			_ = s.redisClient.Set(ctx, key, richAPINotConnectedValue, 0)
		}
		return false
	}
	_ = s.redisClient.Set(ctx, key, accountID, 0)
	return true
}

// isRichAPIActionColumn reports whether the given action's package is the real
// RichAPI-execution package (as opposed to the connect-only "richapi" package, which
// has zero ActionRegistry rows of its own).
func (s *service) isRichAPIActionColumn(ctx context.Context, actionID string) bool {
	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil || action == nil || action.Package == nil {
		return false
	}
	return action.Package.PackageKey == richAPIPackageKey
}

func (s *service) calculateProcessorActionCredits(ctx context.Context, workspaceID, columnID, actionID string, rowCount int) (int, error) {
	if !s.texauProvidersFor(ctx, workspaceID) && s.isRichAPIActionColumn(ctx, actionID) && s.isRichAPIConnected(ctx, workspaceID) {
		s.logger.WithFields(ctx, map[string]interface{}{
			"action_id":   actionID,
			"column_id":   columnID,
			"workspaceId": workspaceID,
		}).Info("RichAPI-connected workspace: reserving 0 platform credits for this action")
		return 0, nil
	}

	pricing, err := s.getActionPricing(ctx, actionID)
	if err != nil {
		return 0, err
	}

	if pricing.IsProcessorMultiOutput && pricing.PerRecord > 0 {
		if pricing.MaxCount <= 0 {
			return 0, fmt.Errorf("%w: processor action %s has per_record pricing (%d milicredits) but no max_count configured in pagination config", errProcessorPerRecordMissingMaxCount, actionID, pricing.PerRecord)
		}
		credits := pricing.PerRecord * pricing.MaxCount * rowCount
		s.logger.WithFields(ctx, map[string]interface{}{
			"action_id":        actionID,
			"column_id":        columnID,
			"pricing_type":     "per_record",
			"per_record":       pricing.PerRecord,
			"max_count":        pricing.MaxCount,
			"row_count":        rowCount,
			"credits_reserved": credits,
		}).Info("Processor multi-output column credit reservation: per_record x max_count x rows")
		return credits, nil
	}

	if pricing.Basic > 0 {
		credits := pricing.Basic * rowCount
		s.logger.WithFields(ctx, map[string]interface{}{
			"action_id":        actionID,
			"column_id":        columnID,
			"pricing_type":     "basic",
			"credits_reserved": credits,
			"row_count":        rowCount,
		}).Info("Processor column credit reservation: basic x rows")
		return credits, nil
	}

	return 0, nil
}

// TODO: consolidate credit calculation logic into a single function.
// Currently the per-batch credit logic in createJobBatches and calculateCreditsPerRow
// are maintained separately. They should be unified so that createJobBatches calls
// calculateCreditsPerRow(rowCount=len(rowBatch)) internally, eliminating the duplication.
//
// calculateCreditsPerRow returns the credit cost for a single row given the run configuration.
// It mirrors the per-batch credit logic in createJobBatches but with rowCount=1.
// Must not be called for datasource column runs (those are blocked before reaching this point).
func (s *service) calculateCreditsPerRow(ctx context.Context, table *models.TableInstance, req *requests.RunTableRequest, targetColumns []string) (int, error) {
	if isMultiColumnRun(req) {
		total := 0
		for _, id := range multiColumnPriced(table, targetColumns) {
			credits, err := s.singleColumnCreditsPerRow(ctx, table, id)
			if err != nil {
				return 0, err
			}
			total += credits
		}
		return total, nil
	}
	if plan := s.planRun(req, table, targetColumns); plan.pricesDownstream(req, targetColumns, false) {
		return s.calculateCreditsForColumns(ctx, table, 1, plan.pricedColumns())
	}
	if isColumnOrCellTarget(req) && len(targetColumns) > 0 {
		return s.singleColumnCreditsPerRow(ctx, table, targetColumns[0])
	}

	// Row / table run: sum all columns for a single row
	return s.calculateCreditsForColumns(ctx, table, 1, nil)
}

// singleColumnCreditsPerRow is singleColumnCredits for one row.
func (s *service) singleColumnCreditsPerRow(ctx context.Context, table *models.TableInstance, columnID string) (int, error) {
	for i := range table.Columns {
		col := &table.Columns[i]
		if col.ID != columnID {
			continue
		}
		if col.ColumnType == "out" && s.isOutgoingWebhookColumn(col) {
			return milicreditsPerCredit, nil
		}
		if col.ColumnType == "derived" && col.WaterfallGroup != nil {
			return col.WaterfallGroup.CreditCostEstimate, nil
		}
		if col.ActionID != nil && *col.ActionID != "" {
			if col.ColumnType == "datasource" {
				// Datasource column runs are blocked before reaching here.
				return 0, nil
			}
			if col.ColumnType == "processor" {
				credits, err := s.calculateProcessorActionCredits(ctx, table.WorkspaceID, col.ID, *col.ActionID, 1)
				if err != nil {
					if errors.Is(err, errProcessorPerRecordMissingMaxCount) {
						return 0, err
					}
					s.logger.WithError(ctx, err).Warn("Failed to get processor action pricing for per-row estimate, falling back to table estimate")
					return table.CreditCostEstimate, nil
				}
				return credits, nil
			}
			credits, err := s.getActionBasicCredits(ctx, *col.ActionID)
			if err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to get action credits for per-row estimate, falling back to table estimate")
				return table.CreditCostEstimate, nil
			}
			return credits, nil
		}
		if col.ColumnType == "processor" && col.ProcessorConfig != nil {
			credits, err := s.getAIOrHttpColumnCredits(ctx, table.WorkspaceID, col)
			if err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to get AI/HTTP credits for per-row estimate, falling back to table estimate")
				return table.CreditCostEstimate, nil
			}
			return credits, nil
		}
		return table.CreditCostEstimate, nil
	}
	return table.CreditCostEstimate, nil
}

// calculateAffordableRows returns how many rows the workspace can afford to run given
// current credit balance. Returns 0 if no credits are available.
// gatewayAvailable must be true; callers should skip this check when gateway is nil.
func (s *service) calculateAffordableRows(ctx context.Context, orgID, workspaceID string, table *models.TableInstance, req *requests.RunTableRequest, targetColumns []string) (int, error) {
	remaining, err := s.gateway.QuotaService.GetRemainingCredits(ctx, orgID, workspaceID, "credits")
	if err != nil {
		return 0, fmt.Errorf("failed to get remaining credits: %w", err)
	}

	creditsPerRow, err := s.calculateCreditsPerRow(ctx, table, req, targetColumns)
	if err != nil {
		return 0, err
	}
	if creditsPerRow <= 0 {
		// No credit cost — all rows are affordable
		return math.MaxInt32, nil
	}

	affordable := remaining / creditsPerRow
	if affordable < 0 {
		affordable = 0
	}
	return affordable, nil
}

// getAIOrHttpColumnCredits extracts `credit` cost estimate from AI model for processor columns with promptConfig or http endpoint column credits.
// Self-hosted workspaces with a verified AI key pay no TexAu credits.
func (s *service) getAIOrHttpColumnCredits(ctx context.Context, workspaceID string, column *models.TableColumn) (int, error) {
	if column.ProcessorConfig == nil {
		return 0, fmt.Errorf("column has no processor config")
	}

	// Use service method to parse JSONB field (handles various JSONB encodings)
	parsed, err := s.parseJSONBToMap(column.ProcessorConfig)
	if err != nil {
		return 0, fmt.Errorf("failed to parse processor config: %w", err)
	}
	// A stored config with two keys for one field is priced at its most expensive reading.
	best, firstErr := -1, error(nil)
	for _, reading := range columncfg.StoredReadings(parsed) {
		credits, err := s.aiOrHTTPConfigCredits(ctx, workspaceID, column.ID, reading)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if credits > best {
			best = credits
		}
	}
	if best < 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("processor config has no prompt_config")
		}
		return 0, firstErr
	}
	return best, nil
}

func (s *service) hasVerifiedWorkspaceAIKey(ctx context.Context, workspaceID, provider string) bool {
	if s.repo == nil || strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(provider) == "" {
		return false
	}
	pkg, err := s.repo.GetActionPackageByKey(ctx, strings.TrimSpace(strings.ToLower(provider)))
	if err != nil || pkg == nil {
		return false
	}
	conn, err := s.repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, pkg.ID)
	return err == nil && conn != nil && conn.IsActive && conn.VerificationStatus == models.VerificationStatusVerified
}

func (s *service) aiOrHTTPConfigCredits(ctx context.Context, workspaceID, columnID string, processorConfig map[string]interface{}) (int, error) {

	// Extract prompt_config
	promptConfig, ok := processorConfig["prompt_config"].(map[string]interface{})
	if !ok {
		// Check if their is httpendpoint
		_, ok := processorConfig["http_endpoint"].(map[string]interface{})
		if ok {
			// If http endpoint is present, then this is not an AI column, return 1 credit in milicredits.
			return milicreditsPerCredit, nil
		}
		return 0, fmt.Errorf("processor config has no prompt_config")
	}

	// Extract model_id
	modelID, ok := promptConfig["model_id"].(string)
	if !ok || modelID == "" {
		return 0, fmt.Errorf("prompt config has no model_id")
	}

	// Check if web search is enabled for this prompt
	useWebSearch, _ := promptConfig["use_web_search"].(bool)

	// Try to fetch AI model data from Redis first
	redisKey := fmt.Sprintf("aimodelid:%s", modelID)
	if s.redisClient != nil {
		modelDataJSON, err := s.redisClient.Get(ctx, redisKey)
		if err == nil && modelDataJSON != "" {
			// Parse the model data JSON from Redis using parseJSONBToMap
			modelData, parseErr := s.parseJSONBToMap(modelDataJSON)
			if parseErr == nil && modelData != nil {
				provider, _ := modelData["provider"].(string)
				if !s.texauProvidersFor(ctx, workspaceID) && provider == "" && workspaceID != "" && s.repo != nil {
					if aiModel, mErr := s.repo.GetAIModelByID(ctx, modelID); mErr == nil && aiModel != nil {
						provider = aiModel.Provider
					}
				}
				if !s.texauProvidersFor(ctx, workspaceID) && provider != "" && s.hasVerifiedWorkspaceAIKey(ctx, workspaceID, provider) {
					return 0, nil
				}
				// Extract creditCostEstimate
				if creditCostEstimate, ok := modelData["creditCostEstimate"]; ok {
					credits := 0
					switch v := creditCostEstimate.(type) {
					case float64:
						credits = int(v)
					case int:
						credits = v
					case int64:
						credits = int(v)
					case string:
						_, _ = fmt.Sscanf(v, "%d", &credits)
					}
					if credits > 0 {
						if useWebSearch {
							credits += milicreditsPerCredit
						}
						s.logger.WithFields(ctx, map[string]interface{}{
							"column_id":      columnID,
							"model_id":       modelID,
							"credits":        credits,
							"use_web_search": useWebSearch,
							"source":         "redis",
						}).Debug("Retrieved AI model credits from Redis")
						return credits, nil
					}
				}
			}
		}
	}

	// Fallback to database if Redis doesn't have the data
	aiModel, err := s.repo.GetAIModelByID(ctx, modelID)
	if err != nil {
		return 0, fmt.Errorf("failed to get AI model from database: %w", err)
	}

	if aiModel == nil {
		return 0, fmt.Errorf("AI model with ID '%s' not found", modelID)
	}

	if !s.texauProvidersFor(ctx, workspaceID) && s.hasVerifiedWorkspaceAIKey(ctx, workspaceID, aiModel.Provider) {
		return 0, nil
	}

	credits := aiModel.CreditCostEstimate
	if useWebSearch {
		credits += milicreditsPerCredit
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"column_id":      columnID,
		"model_id":       modelID,
		"credits":        credits,
		"use_web_search": useWebSearch,
		"source":         "database",
	}).Debug("Retrieved AI model credits from database")

	return credits, nil
}

// CancelTableJobs cancels all active and queued jobs for a specific table.
// A non-empty jobID cancels only that job. It must be an active job of this table, else 404.
func (s *service) CancelTableJobs(ctx context.Context, tableID string, workspaceID string, jobID string) (int, error) {
	// Verify table exists and user has access
	_, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return 0, backenderr.NewNotFoundError("Table not found")
	}

	// Get all active and queued jobs for this table
	jobs, err := s.repo.GetJobsByTableInstanceID(ctx, tableID, activeJobStatuses)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get jobs for table")
		return 0, fmt.Errorf("failed to get jobs: %w", err)
	}

	if jobID != "" {
		var match []models.JobQueue
		for _, job := range jobs {
			if job.ID == jobID {
				match = append(match, job)
			}
		}
		if len(match) == 0 {
			return 0, backenderr.NewNotFoundError("Job not found")
		}
		jobs = match
	}

	if len(jobs) == 0 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"table_id": tableID,
		}).Info("No active jobs found for table")
		return 0, nil
	}

	// Extract job IDs
	jobIDs := make([]string, len(jobs))
	for i, job := range jobs {
		jobIDs[i] = job.ID
	}

	// Update all jobs to cancelled status
	// The workflow service will handle credit refunds when it detects the cancellation
	if err := s.repo.BulkUpdateJobStatus(ctx, jobIDs, "cancelled"); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to cancel jobs")
		return 0, fmt.Errorf("failed to cancel jobs: %w", err)
	}
	s.releaseQueuedCells(ctx, jobIDs)

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_id":  tableID,
		"job_count": len(jobIDs),
	}).Info("Successfully cancelled jobs for table")

	s.publishJobCancellations(ctx, jobIDs)
	return len(jobIDs), nil
}

func (s *service) publishJobCancellations(ctx context.Context, jobIDs []string) {
	// Publish cancellation signals via Redis pub/sub so the workflow service
	// receives them instantly without polling the DB per row.
	// Fire-and-forget: the DB write above is the durable source of truth.
	if s.redisClient != nil {
		for _, jobID := range jobIDs {
			if err := s.redisClient.Publish(ctx, redisChannelJobCancel, jobID); err != nil {
				s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"job_id": jobID,
				}).Warn("Failed to publish job cancellation signal — workflow service will detect via DB")
			}
		}
	}
}
