package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const (
	whTableID     = "019aa605-0000-7000-8000-000000000001"
	whWebhookCol  = "019aa605-0000-7000-8000-0000000000a0"
	whEmailCol    = "019aa605-0000-7000-8000-0000000000a1"
	whNameCol     = "019aa605-0000-7000-8000-0000000000a2"
	whConfigID    = "019aa605-0000-7000-8000-0000000000c1"
	whEventID     = "019aa605-0000-7000-8000-0000000000e1"
	whWorkspaceID = "019aa605-0000-7000-8000-0000000000f1"
	whUserID      = "019aa605-0000-7000-8000-0000000000d1"
)

// webhookRepoFake records the writes made while processing a webhook event
type webhookRepoFake struct {
	nopRepo
	event   *models.WebhookEvent
	config  *models.WebhookConfig
	columns []models.TableColumn

	tableErr error

	existingRowID string
	lookupTableID string
	lookupColumn  string
	lookupValue   interface{}

	createdRows   []models.TableRow
	createdCells  []models.CellData
	upsertedCells []models.CellData
	statuses      []models.WebhookEventStatus
	errorMessages []*string
	runTableIDs   []string
	createCellErr error

	workspaceReadOnly bool
	entitlement       *models.WorkspaceEntitlement
}

func (r *webhookRepoFake) GetWorkspaceFields(ctx context.Context, workspaceID string, fields ...string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, IsReadOnly: r.workspaceReadOnly}, nil
}

func (r *webhookRepoFake) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	return r.entitlement, nil
}

func (r *webhookRepoFake) WithTransaction(ctx context.Context, write func(context.Context) error) error {
	rows, cells, updates := len(r.createdRows), len(r.createdCells), len(r.upsertedCells)
	if err := write(ctx); err != nil {
		r.createdRows = r.createdRows[:rows]
		r.createdCells = r.createdCells[:cells]
		r.upsertedCells = r.upsertedCells[:updates]
		return err
	}
	return nil
}

func (r *webhookRepoFake) GetWebhookEventByID(ctx context.Context, eventID string) (*models.WebhookEvent, error) {
	return r.event, nil
}

func (r *webhookRepoFake) GetWebhookConfigByIDUnscoped(ctx context.Context, webhookID string) (*models.WebhookConfig, error) {
	return r.config, nil
}

func (r *webhookRepoFake) GetColumnsByIDs(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error) {
	return r.columns, nil
}

func (r *webhookRepoFake) BulkCreateTableRowsRaw(ctx context.Context, rows []models.TableRow) error {
	r.createdRows = append(r.createdRows, rows...)
	return nil
}

func (r *webhookRepoFake) BulkCreateCellData(ctx context.Context, cells []models.CellData) error {
	if r.createCellErr != nil {
		return r.createCellErr
	}
	r.createdCells = append(r.createdCells, cells...)
	return nil
}

func (r *webhookRepoFake) UpsertCellVersioned(ctx context.Context, cell *models.CellData) (int, *models.CellData, error) {
	r.upsertedCells = append(r.upsertedCells, *cell)
	return 2, nil, nil
}

func (r *webhookRepoFake) FindRowIDByCellValue(ctx context.Context, tableID string, columnID string, value interface{}) (string, error) {
	r.lookupTableID, r.lookupColumn, r.lookupValue = tableID, columnID, value
	return r.existingRowID, nil
}

func (r *webhookRepoFake) UpdateWebhookEventStatus(ctx context.Context, eventID string, status models.WebhookEventStatus, errorMessage *string) error {
	r.statuses = append(r.statuses, status)
	r.errorMessages = append(r.errorMessages, errorMessage)
	if r.event != nil && r.event.ID == eventID {
		r.event.Status = status
		r.event.ErrorMessage = errorMessage
	}
	return nil
}

func (r *webhookRepoFake) GetWebhookByID(ctx context.Context, workspaceID string, webhookID string) (*models.WebhookConfig, error) {
	if r.config != nil && r.config.ID == webhookID && r.config.WorkspaceID == workspaceID {
		return r.config, nil
	}
	return nil, errors.New("webhook not found")
}

func (r *webhookRepoFake) LockTableForUpdate(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return r.GetTableByID(ctx, id, workspaceID)
}

func (r *webhookRepoFake) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	if r.tableErr != nil {
		return nil, r.tableErr
	}
	return &models.TableInstance{ID: id, WorkspaceID: whWorkspaceID}, nil
}

// GetTableByIDWithColumns is the first call RunTable makes; recording it proves the webhook
// row was handed to RunTable. Failing here keeps the rest of RunTable out of these tests.
func (r *webhookRepoFake) GetTableByIDWithColumns(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	r.runTableIDs = append(r.runTableIDs, id+"/"+workspaceID)
	return nil, errors.New("not needed in webhook tests")
}

// webhookProducerFake records published webhook and table data events
type webhookProducerFake struct {
	stubEventProducer
	tableData     []*events.TableDataEventPayload
	webhookEvents []*events.WebhookEventPayload
	directions    []string
	publishErr    error
}

func (p *webhookProducerFake) PublishSendEmail(_ context.Context, _ *events.SendEmailPayload) error {
	return nil
}

func (p *webhookProducerFake) PublishTableData(_ context.Context, payload *events.TableDataEventPayload) error {
	p.tableData = append(p.tableData, payload)
	return p.publishErr
}

func (p *webhookProducerFake) PublishWebhookEvent(_ context.Context, direction string, payload *events.WebhookEventPayload) error {
	if p.publishErr != nil {
		return p.publishErr
	}
	p.directions = append(p.directions, direction)
	p.webhookEvents = append(p.webhookEvents, payload)
	return nil
}

func newWebhookTestService(repo *webhookRepoFake, producer *webhookProducerFake) *service {
	cfg := &entities.Config{LogLevel: "error", WebhookEndpointRPS: 100, WebhookIdempotencyTTLSec: 60}
	return &service{
		config:        cfg,
		repo:          repo,
		logger:        clients.NewLogger(cfg),
		eventProducer: producer,
		redisClient:   &memRedisClient{data: map[string]string{}},
	}
}

func newWebhookConfig(event models.Base64JSONB, mapping models.Base64JSONB) *models.WebhookConfig {
	return &models.WebhookConfig{
		ID:              whConfigID,
		TableInstanceID: whTableID,
		ColumnID:        whWebhookCol,
		WorkspaceID:     whWorkspaceID,
		Type:            models.WebhookDirectionIncoming,
		Event:           event,
		BodyMapping:     mapping,
		CreatedByUserID: whUserID,
		IsActive:        true,
	}
}

func newWebhookRepo(config *models.WebhookConfig) *webhookRepoFake {
	return &webhookRepoFake{
		event:  &models.WebhookEvent{ID: whEventID, WebhookConfigID: whConfigID, Status: models.WebhookEventStatusProcessing},
		config: config,
		columns: []models.TableColumn{
			{ID: whEmailCol, TableInstanceID: whTableID},
			{ID: whNameCol, TableInstanceID: whTableID},
		},
	}
}

func newWebhookMessage(payload map[string]interface{}, eventType models.Base64JSONB) *events.WebhookEventPayload {
	return &events.WebhookEventPayload{
		EventID:   whEventID,
		ConfigID:  whConfigID,
		TableID:   whTableID,
		ColumnID:  whWebhookCol,
		Payload:   payload,
		EventType: eventType,
		UserID:    whUserID,
	}
}

func cellsByColumn(cells []models.CellData) map[string]models.CellData {
	out := make(map[string]models.CellData, len(cells))
	for _, c := range cells {
		out[c.ColumnID] = c
	}
	return out
}

func TestQA14QueuedWebhookDoesNotWriteToAnInactiveDestination(t *testing.T) {
	config := newWebhookConfig(nil, nil)
	config.IsActive = false
	repo := newWebhookRepo(config)
	producer := &webhookProducerFake{}
	service := newWebhookTestService(repo, producer)
	message := newWebhookMessage(map[string]interface{}{"email": "qa@example.test"}, nil)
	message.WillRetry = true

	err := service.ProcessWebhookEvent(context.Background(), message)
	require.Error(t, err)
	require.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusFailed}, repo.statuses)
	require.Empty(t, repo.createdRows)
	require.Empty(t, repo.upsertedCells)
	require.Empty(t, producer.tableData)
}

func TestProcessWebhookEvent_InsertRow(t *testing.T) {
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}", "name": whNameCol}
	repo := newWebhookRepo(newWebhookConfig(nil, mapping))
	producer := &webhookProducerFake{}
	svc := newWebhookTestService(repo, producer)

	payload := map[string]interface{}{"email": "  a@example.com ", "name": "Alice", "ignored": true}
	err := svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(payload, nil))
	require.NoError(t, err)

	require.Len(t, repo.createdRows, 1)
	row := repo.createdRows[0]
	assert.Equal(t, whTableID, row.TableInstanceID)
	require.NotNil(t, row.CreatedByUserID)
	assert.Equal(t, whUserID, *row.CreatedByUserID)

	cells := cellsByColumn(repo.createdCells)
	require.Len(t, cells, 3)
	for _, c := range repo.createdCells {
		assert.Equal(t, row.ID, c.RowID)
	}

	webhookCell := cells[whWebhookCol]
	assert.Equal(t, "completed", webhookCell.ProcessingStatus)
	assert.NotNil(t, webhookCell.ValueText)
	assert.Equal(t, payload, webhookCell.RowResponse)

	require.NotNil(t, cells[whEmailCol].ValueText)
	assert.Equal(t, "a@example.com", *cells[whEmailCol].ValueText)
	require.NotNil(t, cells[whNameCol].ValueText)
	assert.Equal(t, "Alice", *cells[whNameCol].ValueText)

	require.Len(t, producer.tableData, 1)
	assert.Equal(t, "row_added", producer.tableData[0].EventType)
	assert.Equal(t, []string{row.ID}, producer.tableData[0].RowIDs)
	var rows map[string]map[string]map[string]interface{}
	require.NoError(t, json.Unmarshal(producer.tableData[0].Rows, &rows))
	assert.Equal(t, "Alice", rows[row.ID][whNameCol]["value"])

	assert.Equal(t, []string{whTableID + "/" + whWorkspaceID}, repo.runTableIDs)
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusSuccess}, repo.statuses)
}

func TestProcessWebhookEvent_InsertRowWithNestedPath(t *testing.T) {
	mapping := models.Base64JSONB{"form_response.answers[0].email": "{{" + whEmailCol + "}}"}
	repo := newWebhookRepo(newWebhookConfig(nil, mapping))
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	payload := map[string]interface{}{
		"form_response": map[string]interface{}{
			"answers": []interface{}{map[string]interface{}{"email": "typeform@example.com"}},
		},
	}
	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(payload, nil)))

	cells := cellsByColumn(repo.createdCells)
	require.NotNil(t, cells[whEmailCol].ValueText)
	assert.Equal(t, "typeform@example.com", *cells[whEmailCol].ValueText)
}

func TestProcessWebhookEvent_SkipsColumnsOutsideTable(t *testing.T) {
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}", "other": "{{019aa605-0000-7000-8000-0000000000ff}}"}
	repo := newWebhookRepo(newWebhookConfig(nil, mapping))
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	payload := map[string]interface{}{"email": "a@example.com", "other": "x"}
	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(payload, nil)))

	cells := cellsByColumn(repo.createdCells)
	assert.Len(t, cells, 2) // webhook column + email
	assert.NotContains(t, cells, "019aa605-0000-7000-8000-0000000000ff")
}

func TestProcessWebhookEvent_UpdateRowUpsertsCells(t *testing.T) {
	event := models.Base64JSONB{"event_type": "update_row", "upsert_key": []interface{}{"email"}}
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}", "name": "{{" + whNameCol + "}}"}
	repo := newWebhookRepo(newWebhookConfig(event, mapping))
	repo.existingRowID = "019aa605-0000-7000-8000-0000000000b1"
	producer := &webhookProducerFake{}
	svc := newWebhookTestService(repo, producer)

	payload := map[string]interface{}{"email": "a@example.com", "name": "Alice Updated"}
	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(payload, event)))

	assert.Equal(t, whTableID, repo.lookupTableID)
	assert.Equal(t, whEmailCol, repo.lookupColumn)
	assert.Equal(t, "a@example.com", repo.lookupValue)
	assert.Empty(t, repo.createdRows)

	cells := cellsByColumn(repo.upsertedCells)
	require.Len(t, cells, 2)
	assert.Equal(t, repo.existingRowID, cells[whNameCol].RowID)
	assert.Equal(t, "Alice Updated", *cells[whNameCol].ValueText)
	assert.Equal(t, "idle", cells[whNameCol].ProcessingStatus)

	require.Len(t, producer.tableData, 1)
	assert.Equal(t, "row_updated", producer.tableData[0].EventType)
	assert.Equal(t, []string{repo.existingRowID}, producer.tableData[0].RowIDs)
	assert.Len(t, repo.runTableIDs, 1)
}

func TestProcessWebhookEvent_UpdateRowInsertsWhenNotFound(t *testing.T) {
	event := models.Base64JSONB{"event_type": "update_row", "upsert_key": []interface{}{"email"}}
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}"}
	repo := newWebhookRepo(newWebhookConfig(event, mapping))
	producer := &webhookProducerFake{}
	svc := newWebhookTestService(repo, producer)

	payload := map[string]interface{}{"email": "new@example.com"}
	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(payload, event)))

	assert.Empty(t, repo.upsertedCells)
	require.Len(t, repo.createdRows, 1)
	assert.Len(t, repo.createdCells, 2)
	require.Len(t, producer.tableData, 1)
	assert.Equal(t, "row_added", producer.tableData[0].EventType)
}

func TestProcessWebhookEvent_UnsupportedEventTypeFailsEvent(t *testing.T) {
	event := models.Base64JSONB{"event_type": "delete_row"}
	repo := newWebhookRepo(newWebhookConfig(event, nil))
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	err := svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(map[string]interface{}{}, event))
	require.Error(t, err)

	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusFailed}, repo.statuses)
	require.NotNil(t, repo.errorMessages[0])
	assert.Contains(t, *repo.errorMessages[0], "unsupported event type")
	assert.Empty(t, repo.createdRows)
}

func TestProcessIncomingWebhook_DeletedTableFails(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	repo.tableErr = data.ErrTableNotFound
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	msg := newWebhookMessage(map[string]interface{}{}, nil)
	msg.WillRetry = true // a deleted table must not be retried
	err := svc.ProcessWebhookEvent(context.Background(), msg)
	require.Error(t, err)

	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusFailed}, repo.statuses)
	require.NotNil(t, repo.errorMessages[0])
	assert.Contains(t, *repo.errorMessages[0], "table deleted")
	assert.Empty(t, repo.createdRows)
}

func TestProcessWebhookEvent_WriteFailureFailsEvent(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	repo.createCellErr = errors.New("db down")
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	err := svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(map[string]interface{}{}, nil))
	require.Error(t, err)
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusFailed}, repo.statuses)
	assert.Empty(t, repo.runTableIDs)
	assert.Empty(t, repo.createdRows, "the row and its cells roll back together")
}

func TestProcessWebhookEvent_PublishFailureDoesNotFailEvent(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	svc := newWebhookTestService(repo, &webhookProducerFake{publishErr: errors.New("rabbitmq down")})

	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(map[string]interface{}{}, nil)))
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusSuccess}, repo.statuses)
	assert.Len(t, repo.runTableIDs, 1)
}

func TestProcessWebhookEvent_FailureWithRetryKeepsEventRetryable(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	repo.createCellErr = errors.New("db down")
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	msg := newWebhookMessage(map[string]interface{}{}, nil)
	msg.WillRetry = true
	require.Error(t, svc.ProcessWebhookEvent(context.Background(), msg))
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusRetrying}, repo.statuses)

	// redelivery of a RETRYING event is reprocessed, and fails terminally on the last attempt
	repo.event.Status = models.WebhookEventStatusRetrying
	repo.statuses = nil
	msg.WillRetry = false
	require.Error(t, svc.ProcessWebhookEvent(context.Background(), msg))
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusFailed}, repo.statuses)

	// and a redelivery that now succeeds completes the event
	repo.createCellErr = nil
	repo.event.Status = models.WebhookEventStatusRetrying
	repo.statuses = nil
	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), msg))
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusSuccess}, repo.statuses)
}

func TestProcessWebhookEvent_SkipsAlreadyProcessedEvent(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	repo.event.Status = models.WebhookEventStatusSuccess
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(map[string]interface{}{}, nil)))
	assert.Empty(t, repo.createdRows)
	assert.Empty(t, repo.statuses)
}

func TestWebhookMappedColumnID(t *testing.T) {
	tests := []struct {
		dst    interface{}
		want   string
		wantOK bool
	}{
		{"{{" + whEmailCol + "}}", whEmailCol, true},
		{"{{ " + whEmailCol + " }}", whEmailCol, true},
		{whEmailCol, whEmailCol, true},
		{"", "", false},
		{"{{}}", "", false},
		{42, "", false},
		{nil, "", false},
	}
	for _, tt := range tests {
		got, ok := webhookMappedColumnID(tt.dst)
		assert.Equal(t, tt.want, got)
		assert.Equal(t, tt.wantOK, ok)
	}
}

func TestProcessWebhookEvent_RunFailureIsRecordedOnEvent(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	// the fake's RunTable fails, so the row is stored but the auto-run is not
	require.NoError(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(map[string]interface{}{}, nil)))
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusSuccess}, repo.statuses)
	require.NotNil(t, repo.errorMessages[0])
	assert.Contains(t, *repo.errorMessages[0], "automatic table run failed")
	assert.NotContains(t, *repo.errorMessages[0], "run table") // no internal error text
}

func TestWebhookRunFailedMessage(t *testing.T) {
	refused := backendErrors.NewValidationError("Lead Search cannot be used in a waterfall.", nil)
	assert.Equal(t, "Row received, but the automatic table run failed. Lead Search cannot be used in a waterfall.",
		webhookRunFailedMessage(fmt.Errorf("run table: %w", refused)))

	for name, err := range map[string]error{
		"internal":       errors.New("pq: connection refused"),
		"other code":     backendErrors.NewInternalError("secret detail", nil),
		"validation 500": backendErrors.NewDomainError(backendErrors.CodeValidationFailed, "secret detail", 500, nil),
	} {
		assert.Equal(t, "Row received, but the automatic table run failed. Run the table manually or check its run settings and credits.",
			webhookRunFailedMessage(err), name)
	}
}

func TestProcessWebhookEvent_FailureReleasesIdempotencyKey(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	repo.createCellErr = errors.New("db down")
	svc := newWebhookTestService(repo, &webhookProducerFake{})
	redis := &memRedisDel{memRedisClient{data: map[string]string{"k": "1"}}}
	svc.redisClient = redis

	msg := newWebhookMessage(map[string]interface{}{}, nil)
	msg.IdempotencyKey = "k"
	require.Error(t, svc.ProcessWebhookEvent(context.Background(), msg))
	assert.NotContains(t, redis.data, "k")
}

func TestWebhookReplay_Success(t *testing.T) {
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}", "name": whNameCol}
	repo := newWebhookRepo(newWebhookConfig(nil, mapping))
	prevErr := "temporary failure"
	repo.event = &models.WebhookEvent{
		ID:              whEventID,
		WebhookConfigID: whConfigID,
		Payload:         map[string]interface{}{"email": "replay@acme.com", "name": "Replay User"},
		Status:          models.WebhookEventStatusFailed,
		ErrorMessage:    &prevErr,
	}
	producer := &webhookProducerFake{}
	svc := newWebhookTestService(repo, producer)

	resp, err := svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, whEventID, resp.ID)
	assert.Equal(t, models.WebhookEventStatusSuccess, resp.Status)

	// Status transitioned FAILED -> PROCESSING -> SUCCESS
	assert.Equal(t, []models.WebhookEventStatus{
		models.WebhookEventStatusProcessing,
		models.WebhookEventStatusSuccess,
	}, repo.statuses)
	assert.Len(t, repo.createdRows, 1)

	cells := cellsByColumn(repo.createdCells)
	require.Contains(t, cells, whEmailCol)
	assert.Equal(t, "replay@acme.com", *cells[whEmailCol].ValueText)
	require.Contains(t, cells, whNameCol)
	assert.Equal(t, "Replay User", *cells[whNameCol].ValueText)
}

func TestWebhookReplay_JSONBytesPayload(t *testing.T) {
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}"}
	repo := newWebhookRepo(newWebhookConfig(nil, mapping))
	repo.event = &models.WebhookEvent{
		ID:              whEventID,
		WebhookConfigID: whConfigID,
		Payload:         []byte(`{"email":"bytes@acme.com"}`),
		Status:          models.WebhookEventStatusFailed,
	}
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	resp, err := svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
	require.NoError(t, err)
	assert.Equal(t, models.WebhookEventStatusSuccess, resp.Status)

	cells := cellsByColumn(repo.createdCells)
	require.Contains(t, cells, whEmailCol)
	assert.Equal(t, "bytes@acme.com", *cells[whEmailCol].ValueText)
}

func TestWebhookReplay_OwnershipAndValidation(t *testing.T) {
	t.Run("wrong workspace returns 404", func(t *testing.T) {
		repo := newWebhookRepo(newWebhookConfig(nil, nil))
		svc := newWebhookTestService(repo, &webhookProducerFake{})

		_, err := svc.ReplayWebhookEvent(context.Background(), "019aa605-0000-7000-8000-ffffffffffff", whConfigID, whEventID)
		assertDomainStatus(t, err, 404)
		assert.Empty(t, repo.statuses)
	})

	t.Run("event belonging to different webhook returns 404", func(t *testing.T) {
		repo := newWebhookRepo(newWebhookConfig(nil, nil))
		repo.event = &models.WebhookEvent{
			ID:              whEventID,
			WebhookConfigID: "019aa605-0000-7000-8000-eeeeeeeeeeee",
			Payload:         map[string]interface{}{},
			Status:          models.WebhookEventStatusFailed,
		}
		svc := newWebhookTestService(repo, &webhookProducerFake{})

		_, err := svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
		assertDomainStatus(t, err, 404)
		assert.Empty(t, repo.statuses)
	})

	t.Run("missing event returns 404", func(t *testing.T) {
		repo := newWebhookRepo(newWebhookConfig(nil, nil))
		repo.event = nil
		svc := newWebhookTestService(repo, &webhookProducerFake{})

		_, err := svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
		assertDomainStatus(t, err, 404)
	})

	t.Run("outgoing webhook cannot be replayed", func(t *testing.T) {
		cfg := newWebhookConfig(nil, nil)
		cfg.Type = models.WebhookDirectionOutgoing
		repo := newWebhookRepo(cfg)
		svc := newWebhookTestService(repo, &webhookProducerFake{})

		_, err := svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
		assertDomainStatus(t, err, 400)
	})

	for _, status := range []models.WebhookEventStatus{
		models.WebhookEventStatusPending,
		models.WebhookEventStatusProcessing,
		models.WebhookEventStatusSuccess,
	} {
		t.Run("rejects replay when status is "+string(status), func(t *testing.T) {
			repo := newWebhookRepo(newWebhookConfig(nil, nil))
			repo.event = &models.WebhookEvent{
				ID:              whEventID,
				WebhookConfigID: whConfigID,
				Payload:         map[string]interface{}{"email": "dup@acme.com"},
				Status:          status,
			}
			svc := newWebhookTestService(repo, &webhookProducerFake{})

			_, err := svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
			assertDomainStatus(t, err, 400)
			assert.Empty(t, repo.statuses)
			assert.Empty(t, repo.createdRows)
		})
	}
}

func TestWebhookReplay_BusyRevertsStatusToFailed(t *testing.T) {
	origWait := webhookUpsertLockWait
	webhookUpsertLockWait = 30 * time.Millisecond
	t.Cleanup(func() { webhookUpsertLockWait = origWait })

	eventCfg := models.Base64JSONB{"event_type": "update_row", "upsert_key": []interface{}{"email"}}
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}"}
	repo := newWebhookRepo(newWebhookConfig(eventCfg, mapping))
	origErr := "initial failure"
	repo.event = &models.WebhookEvent{
		ID:              whEventID,
		WebhookConfigID: whConfigID,
		Payload:         map[string]interface{}{"email": "busy-replay@acme.com"},
		Status:          models.WebhookEventStatusFailed,
		ErrorMessage:    &origErr,
	}
	svc := newWebhookTestService(repo, &webhookProducerFake{})

	// Hold the per-key upsert lock so ReplayWebhookEvent hits ErrWebhookBusy.
	_, unlock, err := svc.lockWebhookUpsert(context.Background(), whTableID, whEmailCol, "busy-replay@acme.com")
	require.NoError(t, err)
	defer unlock()

	_, err = svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
	require.ErrorIs(t, err, ErrWebhookBusy)
	assert.Equal(t, []models.WebhookEventStatus{
		models.WebhookEventStatusProcessing,
		models.WebhookEventStatusFailed,
	}, repo.statuses)
	assert.Equal(t, models.WebhookEventStatusFailed, repo.event.Status)
	require.NotNil(t, repo.event.ErrorMessage)
	assert.Equal(t, origErr, *repo.event.ErrorMessage)
}

func TestWebhookReplay_S3KeyMustBelongToEvent(t *testing.T) {
	mapping := models.Base64JSONB{"email": "{{" + whEmailCol + "}}"}
	s3 := newInMemS3()
	s3.objects["webhooks/other-ws/secret.json"] = []byte(`{"email":"stolen@other.com"}`)
	s3.objects[webhookSpillS3Key(whWorkspaceID, whEventID)] = []byte(`{"email":"spilled@acme.com"}`)

	replay := func(key string) string {
		repo := newWebhookRepo(newWebhookConfig(nil, mapping))
		repo.event = &models.WebhookEvent{
			ID:              whEventID,
			WebhookConfigID: whConfigID,
			Payload:         map[string]interface{}{"_s3_key": key, "email": "inline@acme.com"},
			Status:          models.WebhookEventStatusFailed,
		}
		svc := newWebhookTestService(repo, &webhookProducerFake{})
		svc.s3Client = s3
		_, err := svc.ReplayWebhookEvent(context.Background(), whWorkspaceID, whConfigID, whEventID)
		require.NoError(t, err)
		return *cellsByColumn(repo.createdCells)[whEmailCol].ValueText
	}

	assert.Equal(t, "inline@acme.com", replay("webhooks/other-ws/secret.json"))
	assert.Equal(t, "spilled@acme.com", replay(webhookSpillS3Key(whWorkspaceID, whEventID)))
}
