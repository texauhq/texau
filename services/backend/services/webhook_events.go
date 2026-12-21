package services

import (
	"context"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tidwall/gjson"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Incoming webhook event types, stored in WebhookConfig.Event["event_type"]
const (
	webhookEventInsertRow = "insert_row"
	webhookEventUpdateRow = "update_row"
)

// ProcessWebhookEvent writes a queued incoming webhook event into its table (inserting a row,
// or updating the row matched by the configured upsert key), notifies SSE clients and runs the
// table for the affected row.
func (s *service) ProcessWebhookEvent(ctx context.Context, msg *events.WebhookEventPayload) error {
	return s.processWebhookEvent(ctx, msg, false)
}

func (s *service) processWebhookEvent(ctx context.Context, msg *events.WebhookEventPayload, manualReplay bool) error {
	event, err := s.repo.GetWebhookEventByID(ctx, msg.EventID)
	if err != nil {
		return fmt.Errorf("failed to get webhook event: %w", err)
	}
	if event == nil {
		return fmt.Errorf("webhook event not found: %s", msg.EventID)
	}
	if !event.Status.CanTransitionTo(models.WebhookEventStatusSuccess) {
		// Redelivered message for an event that was already processed
		s.logger.WithFields(ctx, map[string]interface{}{
			"event_id": event.ID,
			"status":   event.Status,
		}).Info("Skipping webhook event that is not awaiting processing")
		return nil
	}

	// Batched run requests are held until the event's final status is written, so a failed flush
	// cannot be overwritten by that write.
	ctx, after := withWebhookAfterStatus(ctx)
	runErr, err := s.processIncomingWebhook(ctx, msg, manualReplay)
	if errors.Is(err, ErrWebhookBusy) {
		// Not a failure: leave the event as is so the consumer can defer it.
		return err
	}
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"event_id": event.ID, "table_id": msg.TableID}).Error("Webhook event processing failed")
		errMsg := webhookFailureMessage(err)
		next := models.WebhookEventStatusFailed
		if msg.WillRetry && !WebhookDestinationUnavailable(err) && event.Status.CanTransitionTo(models.WebhookEventStatusRetrying) {
			next = models.WebhookEventStatusRetrying
		}
		// Fresh ctx: a handler deadline may already have expired ctx, and the failure must still be recorded.
		fctx, cancelFail := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelFail()
		if updateErr := s.repo.UpdateWebhookEventStatus(fctx, event.ID, next, &errMsg); updateErr != nil {
			s.logger.WithError(ctx, updateErr).WithFields(map[string]interface{}{"event_id": event.ID}).Error("Failed to update webhook event after failure")
		}
		if next == models.WebhookEventStatusFailed {
			// Let the sender's retry through instead of reporting it as a duplicate
			s.releaseWebhookIdempotencyKey(fctx, msg.IdempotencyKey)
		}
		return err
	}

	// The row exists, so the event is a success; a failed auto-run is recorded on it so it is not
	// shown as a plain success.
	var runErrMsg *string
	if runErr != nil {
		s.logger.WithError(ctx, runErr).WithFields(map[string]interface{}{"event_id": event.ID, "table_id": msg.TableID}).Warn("Automatic table run after webhook row failed")
		m := webhookRunFailedMessage(runErr)
		runErrMsg = &m
	}
	if err := s.repo.UpdateWebhookEventStatus(ctx, event.ID, models.WebhookEventStatusSuccess, runErrMsg); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"event_id": event.ID}).Error("Failed to mark webhook event as successful")
	}
	after.run()

	s.logger.WithFields(ctx, map[string]interface{}{
		"event_id": event.ID,
		"table_id": msg.TableID,
	}).Info("Webhook event processed successfully")
	return nil
}

// webhookRunFailedMessage is the text on an event whose row was stored but whose run was refused. A
// validation error is written for the customer. Any other error stays in the log.
func webhookRunFailedMessage(err error) string {
	reason := "Run the table manually or check its run settings and credits."
	if refused, ok := backendErrors.IsDomainError(err); ok && refused.Code == backendErrors.CodeValidationFailed && refused.StatusCode == http.StatusBadRequest {
		reason = refused.Message
	}
	return "Row received, but the automatic table run failed. " + reason
}

// processIncomingWebhook maps the payload onto the table's columns and inserts or updates a row
func (s *service) processIncomingWebhook(ctx context.Context, msg *events.WebhookEventPayload, manualReplay bool) (runErr error, err error) {
	var config *models.WebhookConfig
	config, err = s.repo.GetWebhookConfigByIDUnscoped(ctx, msg.ConfigID)
	if err != nil {
		return nil, fmt.Errorf("failed to get webhook config: %w", err)
	}
	if config == nil {
		notFound := backendErrors.WebhookNotFound()
		notFound.Cause = data.ErrWebhookDestinationInactive
		return nil, notFound
	}
	if !config.IsActive && !manualReplay {
		inactive := backendErrors.WebhookInactive()
		inactive.Cause = data.ErrWebhookDestinationInactive
		return nil, inactive
	}
	if config.Type != models.WebhookDirectionIncoming {
		return nil, fmt.Errorf("unsupported webhook type: %s", config.Type)
	}
	// Queued events can outlive a suspension or downgrade; re-check before writing rows or running the table.
	if err := s.checkWebhookWorkspaceAllowed(ctx, config.WorkspaceID, s.loadWorkspaceWebhookLimits(ctx, config.WorkspaceID)); err != nil {
		return nil, err
	}

	eventType, _ := msg.EventType["event_type"].(string)
	if eventType == "" {
		eventType = webhookEventInsertRow
	}
	if eventType != webhookEventInsertRow && eventType != webhookEventUpdateRow {
		return nil, backendErrors.NewValidationError(fmt.Sprintf("unsupported event type: %s", eventType), nil)
	}

	cells, err := s.buildWebhookMappedCells(ctx, config, msg)
	if err != nil {
		return nil, err
	}

	writeCtx := ctx
	if eventType == webhookEventUpdateRow {
		// Two events with the same key must not both miss the lookup and insert twice, so the
		// lookup and the write happen under one per-key lock.
		if columnID, value, ok := webhookUpsertKey(config, cells); ok {
			lockedCtx, unlock, lockErr := s.lockWebhookUpsert(ctx, msg.TableID, columnID, value)
			if lockErr != nil {
				return nil, lockErr
			}
			defer unlock()
			writeCtx = lockedCtx
		}
	}

	var rowID string
	var writes []cellWrite
	err = s.repo.WithTransaction(writeCtx, func(txCtx context.Context) error {
		if _, lockErr := s.repo.LockTableForUpdate(txCtx, msg.TableID, config.WorkspaceID); lockErr != nil {
			if errors.Is(lockErr, data.ErrTableNotFound) {
				notFound := backendErrors.NewNotFoundError("table deleted")
				notFound.Cause = ErrWebhookTableDeleted
				return notFound
			}
			return fmt.Errorf("lock webhook destination: %w", lockErr)
		}
		// Reload after taking the table lock. A delete followed by restore may have disabled the endpoint.
		current, configErr := s.repo.GetWebhookConfigByIDUnscoped(txCtx, msg.ConfigID)
		if configErr != nil {
			return fmt.Errorf("reload webhook config: %w", configErr)
		}
		if current == nil || (!current.IsActive && !manualReplay) {
			inactive := backendErrors.WebhookInactive()
			inactive.Cause = data.ErrWebhookDestinationInactive
			return inactive
		}

		if eventType == webhookEventUpdateRow {
			rowID, err = s.findWebhookUpsertRow(txCtx, config, cells)
			if err != nil {
				return err
			}
			if rowID != "" {
				writes, err = s.updateWebhookRow(txCtx, rowID, cells)
				return err
			}
		}
		rowID, cells, err = s.insertWebhookRow(txCtx, msg, cells)
		eventType = webhookEventInsertRow
		return err
	})
	if err != nil {
		return nil, err
	}
	if eventType == webhookEventUpdateRow {
		actor := models.Actor{Type: models.ActorWebhook, ID: msg.ConfigID}
		s.recordCellHistory(ctx, msg.TableID, cellHistorySource(actor, ""), "", actor, writes)
		return s.notifyWebhookRowChange(ctx, "row_updated", msg, rowID, cells), nil
	}
	return s.notifyWebhookRowChange(ctx, "row_added", msg, rowID, cells), nil
}

// insertWebhookRow stores the row and its cells in the caller's transaction.
func (s *service) insertWebhookRow(ctx context.Context, msg *events.WebhookEventPayload, mappedCells []models.CellData) (string, []models.CellData, error) {
	if err := s.CheckRowLimit(ctx, msg.WorkspaceID, msg.TableID, 1, 0); err != nil {
		return "", nil, err
	}

	row := models.TableRow{
		ID:              uuid.Must(uuid.NewV7()).String(),
		TableInstanceID: msg.TableID,
	}
	if msg.UserID != "" {
		row.CreatedByUserID = &msg.UserID
	}
	if err := s.repo.BulkCreateTableRowsRaw(ctx, []models.TableRow{row}); err != nil {
		return "", nil, fmt.Errorf("failed to create table row: %w", err)
	}

	receivedAt := time.Now().UTC().Format("Jan 2, 2006 3:04 PM MST")
	cells := make([]models.CellData, 0, len(mappedCells)+1)
	cells = append(cells, models.CellData{
		RowID:            row.ID,
		ColumnID:         msg.ColumnID,
		ValueText:        &receivedAt,
		RowResponse:      msg.Payload,
		ProcessingStatus: "completed",
	})
	for _, cell := range mappedCells {
		cell.RowID = row.ID
		cells = append(cells, cell)
	}
	if err := s.repo.BulkCreateCellData(ctx, cells); err != nil {
		return "", nil, fmt.Errorf("failed to create cell data: %w", err)
	}
	return row.ID, cells, nil
}

func (s *service) updateWebhookRow(ctx context.Context, rowID string, cells []models.CellData) ([]cellWrite, error) {
	writes := make([]cellWrite, 0, len(cells))
	for i := range cells {
		cells[i].RowID = rowID
		rowVersion, oldCell, err := s.repo.UpsertCellVersioned(ctx, &cells[i])
		if err != nil {
			return nil, fmt.Errorf("failed to upsert cell: %w", err)
		}
		writes = append(writes, cellWrite{RowID: rowID, ColumnID: cells[i].ColumnID, RowVersion: rowVersion, Old: oldCell, New: &cells[i]})
	}
	return writes, nil
}

// buildWebhookMappedCells turns the config's body mapping into cells (without a row ID), formatting
// and validating each value against its column exactly like a manual cell edit
func (s *service) buildWebhookMappedCells(ctx context.Context, config *models.WebhookConfig, msg *events.WebhookEventPayload) ([]models.CellData, error) {
	columnIDs := make([]string, 0, len(config.BodyMapping))
	for _, dst := range config.BodyMapping {
		if columnID, ok := webhookMappedColumnID(dst); ok {
			columnIDs = append(columnIDs, columnID)
		}
	}
	if len(columnIDs) == 0 {
		return nil, nil
	}

	columns, err := s.repo.GetColumnsByIDs(ctx, columnIDs, msg.TableID)
	if err != nil {
		return nil, fmt.Errorf("failed to get mapped columns: %w", err)
	}
	columnsByID := make(map[string]*models.TableColumn, len(columns))
	for i := range columns {
		columnsByID[columns[i].ID] = &columns[i]
	}

	cells := make([]models.CellData, 0, len(columnIDs))
	for srcField, dst := range config.BodyMapping {
		columnID, ok := webhookMappedColumnID(dst)
		if !ok {
			continue
		}
		column, ok := columnsByID[columnID]
		if !ok {
			s.logger.WithFields(ctx, map[string]interface{}{
				"table_id":  msg.TableID,
				"column_id": columnID,
			}).Warn("Skipping webhook mapping to a column that is not in the table")
			continue
		}
		value, exists := extractWebhookPayloadValue(msg.Payload, srcField)
		if !exists {
			continue
		}
		cell, _, _ := applyCellEdit(column, "", columnID, value)
		cells = append(cells, *cell)
	}
	return cells, nil
}

// webhookUpsertKey returns the configured upsert-key column and the incoming value for it
func webhookUpsertKey(config *models.WebhookConfig, cells []models.CellData) (string, interface{}, bool) {
	keys, _ := config.Event["upsert_key"].([]interface{})
	if len(keys) == 0 {
		return "", nil, false
	}
	key, _ := keys[0].(string)
	columnID, ok := webhookMappedColumnID(config.BodyMapping[key])
	if !ok {
		return "", nil, false
	}
	for _, cell := range cells {
		if cell.ColumnID != columnID {
			continue
		}
		value := extractCellValue(&cell)
		return columnID, value, value != nil
	}
	return "", nil, false
}

// findWebhookUpsertRow returns the ID of the row whose upsert-key column already holds the
// incoming value, or "" when there is none
func (s *service) findWebhookUpsertRow(ctx context.Context, config *models.WebhookConfig, cells []models.CellData) (string, error) {
	columnID, value, ok := webhookUpsertKey(config, cells)
	if !ok {
		return "", nil
	}
	rowID, err := s.repo.FindRowIDByCellValue(ctx, config.TableInstanceID, columnID, value)
	if err != nil {
		return "", fmt.Errorf("failed to find row by upsert key: %w", err)
	}
	return rowID, nil
}

const (
	webhookUpsertLockTTL = 30 * time.Second
	// webhookUpsertSectionTimeout bounds the locked find+write so it ends before the Redis lock's TTL.
	webhookUpsertSectionTimeout = 20 * time.Second
)

var webhookUpsertLockWait = 10 * time.Second

// ErrWebhookBusy means the upsert key stayed locked past the wait; the consumer defers the event
// instead of failing it.
var ErrWebhookBusy = errors.New("webhook upsert key busy")

// webhookUpsertStripes serializes upserts per key (hashed to a stripe) inside this process when
// Redis is not available.
var webhookUpsertStripes [256]sync.Mutex

// releaseUpsertLockScript deletes the lock only if it still holds our token.
var releaseUpsertLockScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('DEL', KEYS[1])
end
return 0`)

// lockWebhookUpsert serializes find+write for one upsert key and returns a context bounded by
// webhookUpsertSectionTimeout for the locked section. Redis (when configured) holds a cross-replica
// lock with a TTL so a crashed holder cannot block the key; if Redis errors or is absent, an
// in-process stripe lock is used instead (best effort). Waiting never holds a stripe mutex while
// polling Redis. A wait past webhookUpsertLockWait returns ErrWebhookBusy.
func (s *service) lockWebhookUpsert(ctx context.Context, tableID, columnID string, value interface{}) (context.Context, func(), error) {
	sum := sha1.Sum([]byte(fmt.Sprintf("%v", value)))
	name := fmt.Sprintf("backend:webhook:upsert:%s:%s:%x", tableID, columnID, sum)
	section := func(release func()) (context.Context, func(), error) {
		sctx, cancel := context.WithTimeout(ctx, webhookUpsertSectionTimeout)
		return sctx, func() { cancel(); release() }, nil
	}

	token := uuid.NewString()
	useRedis := s.redisClient != nil
	local := &webhookUpsertStripes[sum[0]]
	deadline := time.Now().Add(webhookUpsertLockWait)
	for {
		if useRedis {
			ok, err := s.redisClient.SetNX(ctx, name, token, webhookUpsertLockTTL)
			if err != nil {
				s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"table_id": tableID}).Warn("Webhook upsert lock: Redis unavailable, using in-process lock only")
				useRedis = false
				continue
			}
			if ok {
				return section(func() { s.releaseUpsertLock(ctx, name, token) })
			}
		} else if local.TryLock() {
			return section(local.Unlock)
		}
		if time.Now().After(deadline) {
			return nil, nil, fmt.Errorf("%w: %s", ErrWebhookBusy, name)
		}
		select {
		case <-ctx.Done():
			return nil, nil, fmt.Errorf("waiting for webhook upsert lock: %w", ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (s *service) releaseUpsertLock(ctx context.Context, name, token string) {
	// Fresh context: ctx may be done and the lock must still be released.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if raw := s.redisClient.GetRawClient(); raw != nil {
		if err := releaseUpsertLockScript.Run(rctx, raw, []string{name}, token).Err(); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"lock": name}).Warn("Lock release failed; TTL will expire it")
		}
		return
	}
	// Clients without a raw handle (test fakes): non-atomic fallback.
	if cur, err := s.redisClient.Get(rctx, name); err == nil && cur == token {
		_ = s.redisClient.Del(rctx, name)
	}
}

// webhookAfterStatus holds work that must run only after the event's status is written
type webhookAfterStatus struct {
	mu  sync.Mutex
	fns []func()
}

type webhookAfterStatusKey struct{}

func withWebhookAfterStatus(ctx context.Context) (context.Context, *webhookAfterStatus) {
	a := &webhookAfterStatus{}
	return context.WithValue(ctx, webhookAfterStatusKey{}, a), a
}

func (a *webhookAfterStatus) run() {
	a.mu.Lock()
	fns := a.fns
	a.fns = nil
	a.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// notifyWebhookRowChange broadcasts the written cells to SSE clients on every backend instance and
// runs the table for the affected row. Both are best-effort: the row is already persisted, so a
// failed run is returned for the caller to record on the event rather than failing it.
func (s *service) notifyWebhookRowChange(ctx context.Context, eventType string, msg *events.WebhookEventPayload, rowID string, cells []models.CellData) error {
	rows, err := json.Marshal(map[string]map[string]interface{}{rowID: webhookSSECells(cells)})
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to marshal webhook SSE rows payload")
	}
	if err := s.eventProducer.PublishTableData(ctx, &events.TableDataEventPayload{
		EventType: eventType,
		TableID:   msg.TableID,
		RowIDs:    []string{rowID},
		Timestamp: time.Now(),
		Rows:      rows,
	}); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"table_id": msg.TableID}).Warn("Failed to publish webhook table data event")
	}

	table, err := s.repo.GetTableByID(ctx, msg.TableID, "")
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"table_id": msg.TableID}).Error("Failed to load table for webhook run")
		return fmt.Errorf("failed to load table: %w", err)
	}
	if b := s.runBatcher(); b != nil {
		// Run is deferred and coalesced; a failed flush is recorded on the event by flushWebhookRun
		add := func() {
			b.add(webhookBatchKey{tableID: msg.TableID, userID: msg.UserID, workspaceID: table.WorkspaceID, orgID: msg.OrganizationID}, rowID, msg.EventID)
		}
		if after, ok := ctx.Value(webhookAfterStatusKey{}).(*webhookAfterStatus); ok {
			after.mu.Lock()
			after.fns = append(after.fns, add)
			after.mu.Unlock()
		} else {
			add()
		}
		return nil
	}
	if _, err := s.RunTable(ctx, msg.TableID, msg.UserID, table.WorkspaceID, &requests.RunTableRequest{
		OrganizationID:   msg.OrganizationID,
		TargetType:       requests.JobTargetTypeRow,
		RowIDs:           []string{rowID},
		JobType:          "webhook",
		IsWebhookTrigger: true,
	}); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id": msg.TableID,
			"row_id":   rowID,
		}).Error("Failed to run table for webhook row")
		return err
	}
	return nil
}

// webhookSSECells converts cells to the column map used by the GET /tables/:tableId/data response
func webhookSSECells(cells []models.CellData) map[string]interface{} {
	columns := make(map[string]interface{}, len(cells))
	for i := range cells {
		cell := &cells[i]
		columns[cell.ColumnID] = withQueuedFields(map[string]interface{}{
			"value":                         extractCellValue(cell),
			"status":                        cell.ProcessingStatus,
			"userErrorMessage":              cell.UserErrorMessage,
			"validationError":               cell.ValidationError,
			"waterfallSuccessfulProviderId": cell.WaterfallSuccessfulProviderID,
			"isManualOverride":              cell.IsManualOverride,
			"isStale":                       cell.IsStale,
		}, cell)
	}
	return columns
}

// webhookMappedColumnID extracts the column ID from a body mapping target ("{{columnId}}" or "columnId")
func webhookMappedColumnID(dst interface{}) (string, bool) {
	target, ok := dst.(string)
	if !ok {
		return "", false
	}
	target = strings.TrimSpace(target)
	if strings.HasPrefix(target, "{{") && strings.HasSuffix(target, "}}") {
		target = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(target, "{{"), "}}"))
	}
	return target, target != ""
}

// extractWebhookPayloadValue reads a field from the payload by direct key, or by a nested path
// such as "answers[0].email" or "items[*].name"
func extractWebhookPayloadValue(payload map[string]interface{}, path string) (interface{}, bool) {
	if val, exists := payload[path]; exists {
		return val, true
	}
	if !strings.ContainsAny(path, ".[") {
		return nil, false
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, false
	}
	result := gjson.GetBytes(jsonBytes, normalizeWebhookJSONPath(path))
	if !result.Exists() {
		return nil, false
	}
	return result.Value(), true
}

// normalizeWebhookJSONPath converts bracket notation to GJSON paths:
// "answers[0].email" -> "answers.0.email", "items[*].name" -> "items.#.name"
func normalizeWebhookJSONPath(path string) string {
	normalized := strings.ReplaceAll(path, "[", ".")
	normalized = strings.ReplaceAll(normalized, "]", "")
	normalized = strings.ReplaceAll(normalized, ".*", ".#")
	return strings.TrimPrefix(normalized, ".")
}

// ErrWebhookTableDeleted marks an event whose table no longer exists; retrying cannot succeed.
var ErrWebhookTableDeleted = errors.New("webhook table deleted")

// WebhookDestinationUnavailable reports deliveries that cannot succeed on retry.
func WebhookDestinationUnavailable(err error) bool {
	return errors.Is(err, ErrWebhookTableDeleted) || errors.Is(err, data.ErrWebhookDestinationInactive)
}

// webhookFailureMessage is what the event shows to users: a domain error's own message (written for
// users), otherwise a plain message so database or network details never reach the API response
func webhookFailureMessage(err error) string {
	if domainErr, ok := backendErrors.IsDomainError(err); ok && domainErr.Message != "" {
		return domainErr.Message
	}
	return "The webhook data could not be added to the table. Please try again or contact support."
}
