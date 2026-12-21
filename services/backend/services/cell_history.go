package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const (
	// cellHistoryPruneBatch is how many history rows one delete statement removes.
	cellHistoryPruneBatch = 5000
	// RowHistoryDefaultLimit and RowHistoryMaxLimit bound a history page; the handler uses them too.
	RowHistoryDefaultLimit = 50
	RowHistoryMaxLimit     = 100
)

// cellWrite is one committed cell write: the row version it produced and the cell before and after.
type cellWrite struct {
	RowID      string
	ColumnID   string
	RowVersion int
	Old        *models.CellData // nil when the cell did not exist
	New        *models.CellData
}

// actorFor returns the actor of a write: the one carried by ctx (set by an agent or webhook
// caller), otherwise the signed-in user.
func actorFor(ctx context.Context, userID string) models.Actor {
	if actor, ok := models.ActorFromContext(ctx); ok {
		return actor
	}
	return models.Actor{Type: models.ActorUser, ID: userID}
}

// cellHistorySource names how a write reached the backend. An agent writes through the API, a
// webhook through its endpoint; a user's source is the one the request states, "manual" when none.
func cellHistorySource(actor models.Actor, requested string) string {
	switch actor.Type {
	case models.ActorAgent:
		return models.CellSourceAPI
	case models.ActorWebhook:
		return models.CellSourceWebhook
	}
	if requested != "" {
		return requested
	}
	return models.CellSourceManual
}

// cellJSON renders a cell value as JSON for history and events; nil for an empty cell.
func cellJSON(cell *models.CellData) json.RawMessage {
	if cell == nil {
		return nil
	}
	value := extractCellValue(cell)
	if value == nil {
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return b
}

// afterCellWrites records history and publishes the change to every open browser. It runs after
// the write committed and never fails it: errors are logged as warnings.
func (s *service) afterCellWrites(ctx context.Context, tableID, source, clientRequestID string, actor models.Actor, writes []cellWrite) {
	if len(writes) == 0 {
		return
	}
	s.recordCellHistory(ctx, tableID, source, clientRequestID, actor, writes)
	s.publishCellChanges(ctx, tableID, actor, writes)
}

func (s *service) recordCellHistory(ctx context.Context, tableID, source, clientRequestID string, actor models.Actor, writes []cellWrite) {
	entries := make([]models.CellHistory, 0, len(writes))
	for _, w := range writes {
		entry := models.CellHistory{
			TableInstanceID: tableID,
			RowID:           w.RowID,
			ColumnID:        w.ColumnID,
			RowVersion:      w.RowVersion,
			OldValue:        cellJSON(w.Old),
			NewValue:        cellJSON(w.New),
			ActorType:       string(actor.Type),
			ActorID:         actor.ID,
			Source:          source,
		}
		if actor.Label != "" {
			label := actor.Label
			entry.ActorLabel = &label
		}
		if _, err := uuid.Parse(clientRequestID); err == nil {
			id := clientRequestID
			entry.ClientRequestID = &id
		}
		entries = append(entries, entry)
	}
	if err := s.repo.CreateCellHistory(ctx, entries); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":   tableID,
			"actor_type": actor.Type,
			"actor_id":   actor.ID,
			"cells":      len(entries),
		}).Warn("Failed to record cell history; the cell write succeeded")
	}
}

func (s *service) publishCellChanges(ctx context.Context, tableID string, actor models.Actor, writes []cellWrite) {
	if s.eventProducer == nil {
		return
	}
	rowIDs := make([]string, 0, len(writes))
	seen := make(map[string]struct{}, len(writes))
	changes := make([]events.CellChange, 0, len(writes))
	rows := make(map[string]map[string]map[string]interface{}, len(writes))
	for _, w := range writes {
		if _, ok := seen[w.RowID]; !ok {
			seen[w.RowID] = struct{}{}
			rowIDs = append(rowIDs, w.RowID)
		}
		value := cellJSON(w.New)
		if value == nil {
			value = json.RawMessage("null")
		}
		changes = append(changes, events.CellChange{
			RowID: w.RowID, ColumnID: w.ColumnID, RowVersion: w.RowVersion, Value: value, Actor: actor,
		})
		if rows[w.RowID] == nil {
			rows[w.RowID] = make(map[string]map[string]interface{})
		}
		rows[w.RowID][w.ColumnID] = writtenCellObject(w)
	}
	// rows carries each written cell's full current object, in the shape the workflow service
	// sends, so other browsers also refresh status and error text, not only the value.
	rowsJSON, err := json.Marshal(rows)
	if err != nil {
		rowsJSON = nil
	}
	if err := s.eventProducer.PublishTableData(ctx, &events.TableDataEventPayload{
		EventType: "cell_updated",
		TableID:   tableID,
		RowIDs:    rowIDs,
		Timestamp: time.Now(),
		Rows:      rowsJSON,
		Cells:     changes,
	}); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":   tableID,
			"actor_type": actor.Type,
			"cells":      len(changes),
		}).Warn("Failed to publish cell update event; the cell write succeeded")
	}
}

// GetRowHistory returns one page of a row's cell history, newest first. The row must belong to a
// table of the workspace, otherwise the result is not found.
func (s *service) GetRowHistory(ctx context.Context, tableID, workspaceID, rowID string, page, limit int) (*responses.RowHistoryResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = RowHistoryDefaultLimit
	}
	if limit > RowHistoryMaxLimit {
		limit = RowHistoryMaxLimit
	}

	rows, err := s.repo.GetRowMetadataByIDs(ctx, tableID, workspaceID, []string{rowID})
	if err != nil {
		return nil, fmt.Errorf("failed to check row: %w", err)
	}
	if len(rows) == 0 {
		return nil, backendErrors.NewNotFoundError("row not found for this table")
	}

	entries, total, err := s.repo.ListRowHistory(ctx, tableID, rowID, page, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list row history: %w", err)
	}

	items := make([]responses.RowHistoryItem, 0, len(entries))
	userLabels := map[string]string{}
	for _, e := range entries {
		actor := models.Actor{Type: models.ActorType(e.ActorType), ID: e.ActorID}
		if e.ActorLabel != nil {
			actor.Label = *e.ActorLabel
		}
		if actor.Type == models.ActorUser && actor.Label == "" {
			actor.Label = s.userDisplayName(ctx, actor.ID, userLabels)
		}
		items = append(items, responses.RowHistoryItem{
			ID: e.ID, ColumnID: e.ColumnID, RowVersion: e.RowVersion,
			OldValue: e.OldValue, NewValue: e.NewValue,
			Actor: actor, Source: e.Source, CreatedAt: e.CreatedAt,
		})
	}
	return &responses.RowHistoryResponse{Items: items, Page: page, Limit: limit, Total: total}, nil
}

// userDisplayName looks a user up once per request and returns their display name, "" when unknown.
func (s *service) userDisplayName(ctx context.Context, userID string, cache map[string]string) string {
	if label, ok := cache[userID]; ok {
		return label
	}
	label := ""
	if user, err := s.repo.GetUserByID(ctx, userID); err == nil && user != nil {
		label = userLabel(user)
	}
	cache[userID] = label
	return label
}

// PruneCellHistory deletes history older than CELL_HISTORY_RETENTION_DAYS, in batches. Zero
// retention keeps everything.
func (s *service) PruneCellHistory(ctx context.Context) (int64, error) {
	days := s.config.CellHistoryRetentionDays
	if days <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, fmt.Errorf("cell history prune interrupted: %w", err)
		}
		deleted, err := s.repo.DeleteCellHistoryBefore(ctx, cutoff, cellHistoryPruneBatch)
		if err != nil {
			return total, fmt.Errorf("failed to prune cell history: %w", err)
		}
		total += deleted
		if deleted == 0 {
			break
		}
	}
	s.logger.WithFields(ctx, map[string]interface{}{
		"deleted":        total,
		"retention_days": days,
	}).Info("Pruned cell history")
	return total, nil
}

// userLabel is the name shown next to a user's history entries.
func userLabel(user *models.User) string {
	return strings.TrimSpace(user.FirstName + " " + user.LastName)
}

// writtenCellObject is the cell as the write left it, with the fields of the GET /data cell object.
// A user, agent or webhook write replaces the value and clears the error text and the provider
// (the upsert statements do the same), so those fields are null.
func writtenCellObject(w cellWrite) map[string]interface{} {
	status := "idle"
	var validationErr, value interface{}
	if w.New != nil {
		value = extractCellValue(w.New)
		if w.New.ProcessingStatus != "" {
			status = w.New.ProcessingStatus
		}
		if w.New.ValidationError != nil {
			validationErr = *w.New.ValidationError
		}
	}
	return map[string]interface{}{
		"value":                         value,
		"status":                        status,
		"userErrorMessage":              nil,
		"validationError":               validationErr,
		"waterfallSuccessfulProviderId": nil,
		"rowVersion":                    w.RowVersion,
		"isManualOverride":              w.New != nil && w.New.IsManualOverride,
		"isStale":                       w.New != nil && w.New.IsStale,
	}
}
