package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

const (
	histTableID = "00000000-0000-0000-0000-0000000000a1"
	histWSID    = "00000000-0000-0000-0000-0000000000a2"
	histRowID   = "00000000-0000-0000-0000-0000000000a3"
	histRow2ID  = "00000000-0000-0000-0000-0000000000a4"
	histColID   = "00000000-0000-0000-0000-0000000000a5"
	histCol2ID  = "00000000-0000-0000-0000-0000000000a6"
)

// historyRepo records the history and cell writes of the services under test.
type historyRepo struct {
	nopRepo

	mu             sync.Mutex
	rowVersion     int
	old            *models.CellData
	historyErr     error
	history        []models.CellHistory
	historyCalls   int
	bulkVersions   map[string]int
	bulkOlds       map[string]*models.CellData
	bulkCalls      int
	deleteBatches  []int
	deleteCutoffs  []time.Time
	deleteResults  []int64
	listEntries    []models.CellHistory
	listTotal      int
	listPage       int
	listLimit      int
	rows           []models.TableRow
	users          map[string]*models.User
	getUserCalls   int
	columns        []models.TableColumn
	upsertedByCall []*models.CellData
}

func (r *historyRepo) GetRowMetadataByIDs(_ context.Context, _, _ string, rowIDs []string) ([]models.TableRow, error) {
	if r.rows != nil {
		return r.rows, nil
	}
	rows := make([]models.TableRow, len(rowIDs))
	for i, id := range rowIDs {
		rows[i] = models.TableRow{ID: id}
	}
	return rows, nil
}

func (r *historyRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	return &models.TableColumn{ID: columnID, TableInstanceID: tableID}, nil
}

func (r *historyRepo) GetAllTableColumns(_ context.Context, _ string, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
	return r.columns, nil
}

func (r *historyRepo) UpsertCellVersioned(_ context.Context, cell *models.CellData) (int, *models.CellData, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.upsertedByCall = append(r.upsertedByCall, cell)
	return r.rowVersion, r.old, nil
}

func (r *historyRepo) BulkUpsertCellsVersioned(_ context.Context, _ []*models.CellData) (map[string]int, map[string]*models.CellData, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bulkCalls++
	return r.bulkVersions, r.bulkOlds, nil
}

func (r *historyRepo) CreateCellHistory(_ context.Context, entries []models.CellHistory) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.historyCalls++
	if r.historyErr != nil {
		return r.historyErr
	}
	r.history = append(r.history, entries...)
	return nil
}

func (r *historyRepo) DeleteCellHistoryBefore(_ context.Context, cutoff time.Time, batch int) (int64, error) {
	r.deleteCutoffs = append(r.deleteCutoffs, cutoff)
	r.deleteBatches = append(r.deleteBatches, batch)
	if len(r.deleteResults) == 0 {
		return 0, nil
	}
	n := r.deleteResults[0]
	r.deleteResults = r.deleteResults[1:]
	return n, nil
}

func (r *historyRepo) ListRowHistory(_ context.Context, _, _ string, page, limit int) ([]models.CellHistory, int, error) {
	r.listPage, r.listLimit = page, limit
	return r.listEntries, r.listTotal, nil
}

func (r *historyRepo) GetUserByID(_ context.Context, id string) (*models.User, error) {
	r.getUserCalls++
	if u, ok := r.users[id]; ok {
		return u, nil
	}
	return nil, errors.New("not found")
}

// recordingProducer records PublishTableData calls.
type recordingProducer struct {
	stubEventProducer
	pmu       sync.Mutex
	published []*events.TableDataEventPayload
	err       error
}

func (p *recordingProducer) PublishTableData(_ context.Context, payload *events.TableDataEventPayload) error {
	p.pmu.Lock()
	defer p.pmu.Unlock()
	p.published = append(p.published, payload)
	return p.err
}

func newHistoryService(repo *historyRepo, producer *recordingProducer, cfg *entities.Config) (*service, *logtest.Hook) {
	base := logrus.New()
	base.SetOutput(io.Discard)
	hook := logtest.NewLocal(base)
	if cfg == nil {
		cfg = &entities.Config{}
	}
	return &service{
		config:        cfg,
		repo:          repo,
		logger:        &clients.Logger{Logger: base},
		eventProducer: producer,
	}, hook
}

func warnEntries(hook *logtest.Hook) []*logrus.Entry {
	var out []*logrus.Entry
	for _, e := range hook.AllEntries() {
		if e.Level == logrus.WarnLevel {
			out = append(out, e)
		}
	}
	return out
}

func TestUpdateCell_WritesHistoryWithActorAndPublishes(t *testing.T) {
	repo := &historyRepo{rowVersion: 7, old: &models.CellData{ValueText: strPtr("before")}}
	producer := &recordingProducer{}
	svc, _ := newHistoryService(repo, producer, nil)
	actor := models.Actor{Type: models.ActorAgent, ID: "grant-1", Label: "Claude"}
	ctx := models.WithActor(context.Background(), actor)

	resp, err := svc.UpdateCell(ctx, histTableID, histWSID, "user-1", "org-1", histRowID, histColID, "after", true)
	require.NoError(t, err)

	require.Len(t, repo.history, 1)
	h := repo.history[0]
	assert.Equal(t, 7, h.RowVersion)
	assert.JSONEq(t, `"before"`, string(h.OldValue))
	assert.JSONEq(t, `"after"`, string(h.NewValue))
	assert.Equal(t, "agent", h.ActorType)
	assert.Equal(t, "grant-1", h.ActorID)
	require.NotNil(t, h.ActorLabel)
	assert.Equal(t, "Claude", *h.ActorLabel)
	assert.Equal(t, "api", h.Source)
	assert.Equal(t, histTableID, h.TableInstanceID)
	assert.Equal(t, histRowID, h.RowID)
	assert.Equal(t, histColID, h.ColumnID)

	require.Len(t, producer.published, 1)
	p := producer.published[0]
	assert.Equal(t, "cell_updated", p.EventType)
	assert.Equal(t, histTableID, p.TableID)
	assert.Equal(t, []string{histRowID}, p.RowIDs)
	require.Len(t, p.Cells, 1)
	assert.Equal(t, histRowID, p.Cells[0].RowID)
	assert.Equal(t, histColID, p.Cells[0].ColumnID)
	assert.Equal(t, 7, p.Cells[0].RowVersion)
	assert.JSONEq(t, `"after"`, string(p.Cells[0].Value))
	// rows holds the written cell's full object in the workflow producer's shape.
	assert.JSONEq(t, `{"`+histRowID+`": {"`+histColID+`": {
		"value": "after", "status": "idle", "userErrorMessage": null, "validationError": null,
		"waterfallSuccessfulProviderId": null, "rowVersion": 7,
		"isManualOverride": true, "isStale": false}}}`, string(p.Rows))
	assert.Equal(t, actor, p.Cells[0].Actor)

	assert.Equal(t, 7, resp["rowVersion"])
}

func TestUpdateCell_DefaultsToUserActor(t *testing.T) {
	repo := &historyRepo{rowVersion: 2}
	producer := &recordingProducer{}
	svc, _ := newHistoryService(repo, producer, nil)

	_, err := svc.UpdateCell(context.Background(), histTableID, histWSID, "user-1", "org-1", histRowID, histColID, "hello", true)
	require.NoError(t, err)

	require.Len(t, repo.history, 1)
	assert.Equal(t, "user", repo.history[0].ActorType)
	assert.Equal(t, "user-1", repo.history[0].ActorID)
	assert.Nil(t, repo.history[0].ActorLabel)
	assert.Equal(t, "manual", repo.history[0].Source)
	assert.Nil(t, repo.history[0].OldValue, "a new cell has no old value")
	require.Len(t, producer.published, 1)
	assert.Equal(t, models.Actor{Type: models.ActorUser, ID: "user-1"}, producer.published[0].Cells[0].Actor)
}

func TestUpdateCell_HistoryFailureDoesNotFailWrite(t *testing.T) {
	repo := &historyRepo{rowVersion: 3, historyErr: errors.New("history table down")}
	producer := &recordingProducer{}
	svc, hook := newHistoryService(repo, producer, nil)

	resp, err := svc.UpdateCell(context.Background(), histTableID, histWSID, "user-1", "org-1", histRowID, histColID, "hello", true)
	require.NoError(t, err)
	assert.Equal(t, 3, resp["rowVersion"])
	assert.Equal(t, 1, repo.historyCalls)
	assert.Len(t, producer.published, 1, "the event is still published")

	warns := warnEntries(hook)
	require.Len(t, warns, 1)
	assert.Equal(t, histTableID, warns[0].Data["table_id"])
	assert.Equal(t, models.ActorUser, warns[0].Data["actor_type"])
	assert.Contains(t, warns[0].Data[logrus.ErrorKey].(error).Error(), "history table down")
}

func TestUpdateCell_PublishFailureDoesNotFailWrite(t *testing.T) {
	repo := &historyRepo{rowVersion: 3}
	producer := &recordingProducer{err: errors.New("broker down")}
	svc, hook := newHistoryService(repo, producer, nil)

	resp, err := svc.UpdateCell(context.Background(), histTableID, histWSID, "user-1", "org-1", histRowID, histColID, "hello", true)
	require.NoError(t, err)
	assert.Equal(t, 3, resp["rowVersion"])
	assert.Len(t, repo.history, 1, "history is still recorded")

	warns := warnEntries(hook)
	require.Len(t, warns, 1)
	assert.Equal(t, histTableID, warns[0].Data["table_id"])
	assert.Equal(t, 1, warns[0].Data["cells"])
}

func TestBulkUpdateCells_OneHistoryRowPerEdit_OnePublish(t *testing.T) {
	repo := &historyRepo{
		columns:      []models.TableColumn{{ID: histColID}, {ID: histCol2ID}},
		bulkVersions: map[string]int{histRowID: 5, histRow2ID: 9},
		bulkOlds: map[string]*models.CellData{
			histRowID + ":" + histColID: {ValueText: strPtr("old")},
		},
	}
	producer := &recordingProducer{}
	svc, _ := newHistoryService(repo, producer, nil)

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(histRowID, histColID, "a"),
		edit(histRowID, histCol2ID, "b"),
		edit(histRow2ID, histColID, "c"),
	})
	resp, err := svc.BulkUpdateCells(context.Background(), histTableID, histWSID, "user-1", "org-1", req)
	require.NoError(t, err)

	require.Len(t, repo.history, 3)
	byCell := map[string]models.CellHistory{}
	for _, h := range repo.history {
		byCell[h.RowID+":"+h.ColumnID] = h
		assert.Equal(t, "paste", h.Source)
		assert.Equal(t, "user", h.ActorType)
		require.NotNil(t, h.ClientRequestID)
		assert.Equal(t, testClientID, *h.ClientRequestID)
	}
	assert.Equal(t, 5, byCell[histRowID+":"+histColID].RowVersion)
	assert.Equal(t, 5, byCell[histRowID+":"+histCol2ID].RowVersion)
	assert.Equal(t, 9, byCell[histRow2ID+":"+histColID].RowVersion)
	assert.JSONEq(t, `"old"`, string(byCell[histRowID+":"+histColID].OldValue))
	assert.Nil(t, byCell[histRowID+":"+histCol2ID].OldValue)

	require.Len(t, producer.published, 1)
	p := producer.published[0]
	assert.Equal(t, "cell_updated", p.EventType)
	assert.ElementsMatch(t, []string{histRowID, histRow2ID}, p.RowIDs)
	assert.Len(t, p.Cells, 3)
	var rows map[string]map[string]map[string]interface{}
	require.NoError(t, json.Unmarshal(p.Rows, &rows))
	require.Len(t, rows, 2)
	assert.Len(t, rows[histRowID], 2)
	assert.Equal(t, float64(9), rows[histRow2ID][histColID]["rowVersion"])
	assert.Contains(t, rows[histRow2ID][histColID], "status")
	assert.Contains(t, rows[histRow2ID][histColID], "userErrorMessage")

	assert.Equal(t, map[string]int{histRowID: 5, histRow2ID: 9}, resp.RowVersions)
}

func TestBulkUpdateCells_ReplayedClientRequestIDWritesNoHistory(t *testing.T) {
	repo := &historyRepo{columns: []models.TableColumn{{ID: histColID}}, bulkVersions: map[string]int{histRowID: 5}}
	producer := &recordingProducer{}
	svc, _ := newHistoryService(repo, producer, nil)
	svc.redisClient = newStubRedis()

	req := func() *requests.BulkUpdateCellsRequest {
		return bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{edit(histRowID, histColID, "a")})
	}
	_, err := svc.BulkUpdateCells(context.Background(), histTableID, histWSID, "user-1", "org-1", req())
	require.NoError(t, err)
	require.Equal(t, 1, repo.bulkCalls)
	require.Len(t, repo.history, 1)
	require.Len(t, producer.published, 1)

	resp, err := svc.BulkUpdateCells(context.Background(), histTableID, histWSID, "user-1", "org-1", req())
	require.NoError(t, err)
	assert.Equal(t, map[string]int{histRowID: 5}, resp.RowVersions, "the cached response is replayed")
	assert.Equal(t, 1, repo.bulkCalls, "no second write")
	assert.Len(t, repo.history, 1, "no second history row")
	assert.Equal(t, 1, repo.historyCalls)
	assert.Len(t, producer.published, 1, "no second event")
}

func TestPruneCellHistory_UsesRetentionAndStopsWhenZero(t *testing.T) {
	repo := &historyRepo{deleteResults: []int64{5000, 12, 0}}
	svc, _ := newHistoryService(repo, &recordingProducer{}, &entities.Config{CellHistoryRetentionDays: 90})

	before := time.Now()
	deleted, err := svc.PruneCellHistory(context.Background())
	after := time.Now()
	require.NoError(t, err)

	assert.EqualValues(t, 5012, deleted)
	assert.Equal(t, []int{5000, 5000, 5000}, repo.deleteBatches)
	require.Len(t, repo.deleteCutoffs, 3)
	assert.False(t, repo.deleteCutoffs[0].Before(before.Add(-90*24*time.Hour)))
	assert.False(t, repo.deleteCutoffs[0].After(after.Add(-90*24*time.Hour)))
	for _, c := range repo.deleteCutoffs {
		assert.True(t, c.Equal(repo.deleteCutoffs[0]), "one cutoff for the whole run")
	}

	for _, days := range []int{0, -1} {
		repo := &historyRepo{deleteResults: []int64{5000}}
		svc, _ := newHistoryService(repo, &recordingProducer{}, &entities.Config{CellHistoryRetentionDays: days})
		deleted, err := svc.PruneCellHistory(context.Background())
		require.NoError(t, err)
		assert.EqualValues(t, 0, deleted)
		assert.Empty(t, repo.deleteBatches, "retention %d keeps everything", days)
	}
}

func TestPruneCellHistory_PropagatesRepoError(t *testing.T) {
	repo := &failingDeleteRepo{}
	svc, _ := newHistoryService(&historyRepo{}, &recordingProducer{}, &entities.Config{CellHistoryRetentionDays: 30})
	svc.repo = repo
	_, err := svc.PruneCellHistory(context.Background())
	require.ErrorIs(t, err, errPruneFailed)
}

var errPruneFailed = errors.New("delete failed")

type failingDeleteRepo struct{ nopRepo }

func (r *failingDeleteRepo) DeleteCellHistoryBefore(context.Context, time.Time, int) (int64, error) {
	return 0, errPruneFailed
}

func TestGetRowHistory_FillsUserLabelsAndClampsPaging(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	repo := &historyRepo{
		listTotal: 2,
		listEntries: []models.CellHistory{
			{ID: "h2", ColumnID: histColID, RowVersion: 3, NewValue: json.RawMessage(`"x"`), ActorType: "user", ActorID: "u1", Source: "manual", CreatedAt: created},
			{ID: "h1", ColumnID: histColID, RowVersion: 2, ActorType: "agent", ActorID: "g1", ActorLabel: strPtr("Claude"), Source: "api", CreatedAt: created},
		},
		users: map[string]*models.User{"u1": {FirstName: "Ada", LastName: "Lovelace"}},
	}
	svc, _ := newHistoryService(repo, &recordingProducer{}, nil)

	resp, err := svc.GetRowHistory(context.Background(), histTableID, histWSID, histRowID, 0, 500)
	require.NoError(t, err)

	assert.Equal(t, 1, repo.listPage)
	assert.Equal(t, 100, repo.listLimit)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, 100, resp.Limit)
	assert.Equal(t, 2, resp.Total)
	require.Len(t, resp.Items, 2)
	assert.Equal(t, models.Actor{Type: models.ActorUser, ID: "u1", Label: "Ada Lovelace"}, resp.Items[0].Actor)
	assert.Equal(t, models.Actor{Type: models.ActorAgent, ID: "g1", Label: "Claude"}, resp.Items[1].Actor)
	assert.Nil(t, resp.Items[1].NewValue)
}

func TestGetRowHistory_RowOutsideTableIsNotFound(t *testing.T) {
	repo := &historyRepo{rows: []models.TableRow{}}
	svc, _ := newHistoryService(repo, &recordingProducer{}, nil)

	_, err := svc.GetRowHistory(context.Background(), histTableID, histWSID, histRowID, 1, 50)
	require.Error(t, err)
	assert.Zero(t, repo.listLimit, "history is not read for a row that is not in the table")
}
