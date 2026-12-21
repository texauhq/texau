package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// ---- repo mock ----

type bulkCellRepoMock struct {
	nopRepo
	mock.Mock
}

func (r *bulkCellRepoMock) GetRowMetadataByIDs(ctx context.Context, tableID, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	args := r.Called(ctx, tableID, workspaceID, rowIDs)
	if rows, ok := args.Get(0).([]models.TableRow); ok {
		return rows, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *bulkCellRepoMock) GetAllTableColumns(ctx context.Context, tableID, workspaceID string, filters *data.ColumnFilters) ([]models.TableColumn, error) {
	args := r.Called(ctx, tableID, workspaceID, filters)
	if cols, ok := args.Get(0).([]models.TableColumn); ok {
		return cols, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *bulkCellRepoMock) BulkUpsertCellsVersioned(ctx context.Context, cells []*models.CellData) (map[string]int, map[string]*models.CellData, error) {
	args := r.Called(ctx, cells)
	versions, _ := args.Get(0).(map[string]int)
	olds, _ := args.Get(1).(map[string]*models.CellData)
	return versions, olds, args.Error(2)
}

// ---- Redis stub ----

type stubRedis struct {
	data map[string]string
}

func newStubRedis() *stubRedis { return &stubRedis{data: make(map[string]string)} }

func (s *stubRedis) Get(_ context.Context, key string) (string, error) {
	return s.data[key], nil
}
func (s *stubRedis) Set(_ context.Context, key, value string, _ time.Duration) error {
	s.data[key] = value
	return nil
}
func (s *stubRedis) SetNX(_ context.Context, key, value string, _ time.Duration) (bool, error) {
	if _, ok := s.data[key]; ok {
		return false, nil
	}
	s.data[key] = value
	return true, nil
}
func (s *stubRedis) Del(_ context.Context, _ ...string) error             { return nil }
func (s *stubRedis) GetDel(_ context.Context, _ string) (string, error)   { return "", nil }
func (s *stubRedis) Exists(_ context.Context, _ ...string) (int64, error) { return 0, nil }
func (s *stubRedis) Publish(_ context.Context, _, _ string) error         { return nil }
func (s *stubRedis) Close() error                                         { return nil }
func (s *stubRedis) GetRawClient() *goredis.Client                        { return nil }
func (s *stubRedis) DeleteByPattern(_ context.Context, _ string) error    { return nil }
func (s *stubRedis) IncrExpire(_ context.Context, _ string, _ time.Duration) (int64, error) {
	return 0, nil
}

// stubRedis must satisfy clients.RedisClient
var _ clients.RedisClient = (*stubRedis)(nil)

// ---- helpers ----

func newBulkTestService(repo *bulkCellRepoMock, redis clients.RedisClient) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{
		repo:        repo,
		logger:      logger,
		redisClient: redis,
	}
}

func bulkReq(clientID, source string, atomic bool, edits []requests.BulkCellEdit) *requests.BulkUpdateCellsRequest {
	return &requests.BulkUpdateCellsRequest{
		ClientRequestID: clientID,
		Source:          source,
		Atomic:          atomic,
		Edits:           edits,
	}
}

func edit(rowID, colID string, value interface{}) requests.BulkCellEdit {
	return requests.BulkCellEdit{RowID: rowID, ColumnID: colID, Value: value}
}

const (
	testTableID     = "00000000-0000-0000-0000-000000000001"
	testWorkspaceID = "00000000-0000-0000-0000-000000000002"
	testClientID    = "00000000-0000-0000-0000-000000000003"
	testRow1        = "00000000-0000-0000-0000-000000000010"
	testRow2        = "00000000-0000-0000-0000-000000000011"
	testCol1        = "00000000-0000-0000-0000-000000000020"
	testCol2        = "00000000-0000-0000-0000-000000000021"
)

// TestBulkUpdateCells_Deduplicate: 3 edits to the same cell → last value wins,
// deduplicated count = 2, applied = 1.
func TestBulkUpdateCells_Deduplicate(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{{ID: testCol1}}, nil).Once()
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.MatchedBy(func(cells []*models.CellData) bool {
		return len(cells) == 1 && cells[0].ValueText != nil && *cells[0].ValueText == "last"
	})).Return(map[string]int{}, map[string]*models.CellData{}, nil).Once()

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "first"),
		edit(testRow1, testCol1, "middle"),
		edit(testRow1, testCol1, "last"),
	})
	resp, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.NoError(t, err)
	assert.Equal(t, 3, resp.Summary.Received)
	assert.Equal(t, 2, resp.Summary.Deduplicated)
	assert.Equal(t, 1, resp.Summary.Applied)
	assert.Equal(t, 0, resp.Summary.Failed)
	repo.AssertExpectations(t)
}

// TestBulkUpdateCells_ValidationWarning_StillWrites: one edit has an invalid email —
// matching single-cell behavior, it is still written (with validationError stored on cell)
// and reported in errors[] as a warning. Both edits count as applied.
func TestBulkUpdateCells_ValidationWarning_StillWrites(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	emailType := "email"
	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}, {ID: testRow2}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{
			{ID: testCol1, DataSemanticType: &emailType},
			{ID: testCol2},
		}, nil).Once()
	// Both cells are written — invalid email cell has validationError stored on it
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.MatchedBy(func(cells []*models.CellData) bool {
		return len(cells) == 2
	})).Return(map[string]int{}, map[string]*models.CellData{}, nil).Once()

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "not-an-email"),
		edit(testRow2, testCol2, "plain text"),
	})
	resp, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.NoError(t, err)
	assert.Equal(t, 2, resp.Summary.Received)
	assert.Equal(t, 2, resp.Summary.Applied) // both written
	assert.Equal(t, 0, resp.Summary.Failed)  // no hard failures
	// Validation warning reported in errors[] for frontend to show inline
	require.Len(t, resp.Errors, 1)
	assert.Equal(t, testRow1, resp.Errors[0].RowID)
	assert.Equal(t, string(backendErrors.CodeValidationFailed), resp.Errors[0].Code)
	repo.AssertExpectations(t)
}

// TestBulkUpdateCells_AtomicTrue_RejectsOnAnyError: atomic=true with one invalid edit
// (including validation errors) must return 422 and write nothing.
func TestBulkUpdateCells_AtomicTrue_RejectsOnAnyError(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	emailType := "email"
	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{{ID: testCol1, DataSemanticType: &emailType}}, nil).Once()
	// BulkUpsertCellsVersioned must NOT be called

	req := bulkReq(testClientID, "paste", true, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "not-an-email"),
	})
	resp, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.Error(t, err)
	domainErr, ok := backendErrors.IsDomainError(err)
	require.True(t, ok)
	assert.Equal(t, http.StatusUnprocessableEntity, domainErr.StatusCode)
	require.NotNil(t, resp)
	assert.Equal(t, 0, resp.Summary.Applied)
	assert.Equal(t, 1, resp.Summary.Failed) // atomic rejection counts all cellErrors as failed
	require.Len(t, resp.Errors, 1)
	repo.AssertExpectations(t) // BulkUpsertCellsVersioned was not called
}

// TestBulkUpdateCells_RowNotFound: edit whose rowID doesn't belong to the table
// results in a per-item CodeNotFound error.
func TestBulkUpdateCells_RowNotFound(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{}, nil).Once() // row not in table
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{{ID: testCol1}}, nil).Once()

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "hello"),
	})
	resp, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.NoError(t, err)
	assert.Equal(t, 0, resp.Summary.Applied)
	assert.Equal(t, 1, resp.Summary.Failed)
	require.Len(t, resp.Errors, 1)
	assert.Equal(t, string(backendErrors.CodeNotFound), resp.Errors[0].Code)
	repo.AssertExpectations(t)
}

// TestBulkUpdateCells_ColumnNotFound: edit whose columnID doesn't belong to the table
// results in a per-item CodeNotFound error.
func TestBulkUpdateCells_ColumnNotFound(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	unknownColID := "00000000-0000-0000-0000-000000000099"
	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{}, nil).Once() // no columns

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, unknownColID, "hello"),
	})
	resp, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.NoError(t, err)
	assert.Equal(t, 0, resp.Summary.Applied)
	require.Len(t, resp.Errors, 1)
	assert.Equal(t, string(backendErrors.CodeNotFound), resp.Errors[0].Code)
	repo.AssertExpectations(t)
}

// TestBulkUpdateCells_IdempotentReplay: same clientRequestId + same payload returns the
// cached response without hitting BulkUpsertCellsVersioned a second time.
func TestBulkUpdateCells_IdempotentReplay(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	redis := newStubRedis()
	svc := newBulkTestService(repo, redis)

	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{{ID: testCol1}}, nil).Once()
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.Anything).Return(map[string]int{}, map[string]*models.CellData{}, nil).Once()

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "hello"),
	})

	// First call — processes and caches
	resp1, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)
	require.NoError(t, err)
	assert.Equal(t, 1, resp1.Summary.Applied)

	// Second call with same requestId — must return cached response, no extra DB call
	resp2, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)
	require.NoError(t, err)
	assert.Equal(t, 1, resp2.Summary.Applied)

	repo.AssertExpectations(t) // BulkUpsertCellsVersioned called exactly once
}

// TestBulkUpdateCells_IdempotencyConflict: same clientRequestId but different payload → 409.
func TestBulkUpdateCells_IdempotencyConflict(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	redis := newStubRedis()
	svc := newBulkTestService(repo, redis)

	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{{ID: testCol1}}, nil).Once()
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.Anything).Return(map[string]int{}, map[string]*models.CellData{}, nil).Once()

	// First request succeeds and caches
	req1 := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "original"),
	})
	_, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req1)
	require.NoError(t, err)

	// Second request reuses the same clientRequestId with a different payload
	req2 := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "different-value"),
	})
	_, err = svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req2)
	require.Error(t, err)
	domainErr, ok := backendErrors.IsDomainError(err)
	require.True(t, ok)
	assert.Equal(t, http.StatusConflict, domainErr.StatusCode)

	repo.AssertExpectations(t) // BulkUpsertCellsVersioned called exactly once (for the first request)
}

// TestBulkUpdateCells_NullClearSemantics: null value clears the cell (all value fields nil).
func TestBulkUpdateCells_NullClearSemantics(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{{ID: testCol1}}, nil).Once()
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.MatchedBy(func(cells []*models.CellData) bool {
		c := cells[0]
		return c.ValueText == nil && c.ValueNumber == nil && c.ValueBoolean == nil && c.ValueJson == nil
	})).Return(map[string]int{}, map[string]*models.CellData{}, nil).Once()

	req := bulkReq(testClientID, "clear", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, nil),
	})
	resp, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.NoError(t, err)
	assert.Equal(t, 1, resp.Summary.Applied)
	repo.AssertExpectations(t)
}

// TestBulkUpdateCells_SummaryMath verifies the summary counts are consistent.
func TestBulkUpdateCells_SummaryMath(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	emailType := "email"
	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}, {ID: testRow2}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{
			{ID: testCol1, DataSemanticType: &emailType},
			{ID: testCol2},
		}, nil).Once()
	// 4 edits: 1 duplicate (testRow1/testCol2 appears twice), 1 validation warning
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.MatchedBy(func(cells []*models.CellData) bool {
		return len(cells) == 3 // all 3 unique cells written (including the validation-warned one)
	})).Return(map[string]int{}, map[string]*models.CellData{}, nil).Once()

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "bad-email"), // validation warning — still written
		edit(testRow2, testCol2, "hello"),     // valid
		edit(testRow1, testCol2, "first"),     // will be deduped
		edit(testRow1, testCol2, "second"),    // wins dedup
	})
	resp, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.NoError(t, err)
	assert.Equal(t, 4, resp.Summary.Received)
	assert.Equal(t, 1, resp.Summary.Deduplicated) // 1 pair deduped
	assert.Equal(t, 3, resp.Summary.Applied)      // all 3 unique cells written
	assert.Equal(t, 0, resp.Summary.Failed)       // no hard failures
	require.Len(t, resp.Errors, 1)                // 1 validation warning in errors[]
	repo.AssertExpectations(t)
}

// TestBulkUpdateCells_RepoError: DB failure returns a wrapped error.
func TestBulkUpdateCells_RepoError(t *testing.T) {
	ctx := context.Background()
	repo := &bulkCellRepoMock{}
	svc := newBulkTestService(repo, nil)

	repo.On("GetRowMetadataByIDs", mock.Anything, testTableID, testWorkspaceID, mock.Anything).
		Return([]models.TableRow{{ID: testRow1}}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, testTableID, testWorkspaceID, (*data.ColumnFilters)(nil)).
		Return([]models.TableColumn{{ID: testCol1}}, nil).Once()
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.Anything).
		Return(nil, nil, errors.New("connection reset")).Once()

	req := bulkReq(testClientID, "paste", false, []requests.BulkCellEdit{
		edit(testRow1, testCol1, "hello"),
	})
	_, err := svc.BulkUpdateCells(ctx, testTableID, testWorkspaceID, "", "", req)

	require.Error(t, err)
	repo.AssertExpectations(t)
}

// ---- idempotency record round-trip ----

func TestComputeBulkEditHash_OrderIndependent(t *testing.T) {
	req1 := &requests.BulkUpdateCellsRequest{Edits: []requests.BulkCellEdit{
		edit(testRow1, testCol1, "a"),
		edit(testRow2, testCol2, "b"),
	}}
	req2 := &requests.BulkUpdateCellsRequest{Edits: []requests.BulkCellEdit{
		edit(testRow2, testCol2, "b"),
		edit(testRow1, testCol1, "a"),
	}}
	assert.Equal(t, computeBulkEditHash(req1), computeBulkEditHash(req2))
}

// TestComputeBulkEditHash_AtomicDistinguishes: same edits with different Atomic values
// must produce different hashes, so a retry that flips Atomic is treated as a 409 conflict
// rather than served the prior response.
func TestComputeBulkEditHash_AtomicDistinguishes(t *testing.T) {
	edits := []requests.BulkCellEdit{edit(testRow1, testCol1, "a")}
	nonAtomic := &requests.BulkUpdateCellsRequest{Edits: edits, Atomic: false}
	atomic := &requests.BulkUpdateCellsRequest{Edits: edits, Atomic: true}
	assert.NotEqual(t, computeBulkEditHash(nonAtomic), computeBulkEditHash(atomic))
}

func TestBulkCellIdempotencyRecord_RoundTrip(t *testing.T) {
	builtResp := buildBulkResponse(testClientID, testTableID, false, 2, 0, 2, 0, nil, nil)
	original := bulkCellIdempotencyRecord{
		PayloadHash: "abc123",
		Response:    *builtResp,
	}
	b, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded bulkCellIdempotencyRecord
	require.NoError(t, json.Unmarshal(b, &decoded))
	assert.Equal(t, original.PayloadHash, decoded.PayloadHash)
	assert.Equal(t, original.Response.Summary.Applied, decoded.Response.Summary.Applied)
}
