package processor

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// These tests cover the cross-table output_mapping resolution used by the processor
// engine. The goal is to lock in the following behaviour so future changes can't
// silently break it:
//
//   - source row N must write to target row N (absolute position in source table,
//     NOT the batch index — single-row triggers must not always land on row 0)
//   - the source row's position is looked up once per execution and cached
//   - target rows are auto-created when the target has fewer rows than the source
//   - every failure path is surfaced as an error (never silently swallowed)

// newCrossTableEngine builds a minimal *Engine wired only with the pieces the
// cross-table resolver needs: a mocked data manager and a logger.
func newCrossTableEngine(t *testing.T) (*Engine, *mocks.MockDataManager) {
	t.Helper()
	engine, dm := newCrossTableEngineNoScope(t)
	// Every target in these tests is in scope; scope refusal has its own tests.
	dm.EXPECT().CheckCrossTableTarget(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	return engine, dm
}

// newCrossTableEngineNoScope is newCrossTableEngine without the in-scope default, so a test
// can set its own CheckCrossTableTarget answer.
func newCrossTableEngineNoScope(t *testing.T) (*Engine, *mocks.MockDataManager) {
	t.Helper()
	dm := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &Engine{
		dataManager: dm,
		logger:      logger,
		config:      &entities.Config{},
	}, dm
}

func newCrossTableRequest() *utils.ExecutionRequest {
	return &utils.ExecutionRequest{
		JobID:   "job-1",
		RowId:   "source-row-id",
		TableID: "source-table-id",
		UserID:  "user-1",
	}
}

// TestResolveCrossTableTargetRow_MapsSourceRowToAlignedTargetRow verifies the core
// contract: source row N → target row N (by absolute position in source table).
func TestResolveCrossTableTargetRow_MapsSourceRowToAlignedTargetRow(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	idxCache := -1

	// Source row is at absolute position 3 in its table.
	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(3, nil).
		Once()
	// Target row at position 3 must be looked up (or created) in the target table.
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-table-id", 3, "user-1").
		Return("target-row-3", nil).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", &idxCache)
	require.NoError(t, err)
	assert.Equal(t, "target-row-3", got)
	assert.Equal(t, 3, idxCache, "source index must be cached after first lookup")
}

// TestResolveCrossTableTargetRow_CachesSourceIndexAcrossCalls locks in the
// optimization: when several child columns for the same source row resolve
// cross-table targets, GetRowIndexByID must be called at most once.
func TestResolveCrossTableTargetRow_CachesSourceIndexAcrossCalls(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(5, nil).
		Once() // must only fire once across all calls
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-a", 5, "user-1").
		Return("target-a-row-5", nil).
		Once()
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-b", 5, "user-1").
		Return("target-b-row-5", nil).
		Once()

	gotA, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-a", "target-col-id", &idxCache)
	require.NoError(t, err)
	gotB, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-b", "target-col-id", &idxCache)
	require.NoError(t, err)

	assert.Equal(t, "target-a-row-5", gotA)
	assert.Equal(t, "target-b-row-5", gotB)
}

// TestResolveCrossTableTargetRow_FirstRowIndexZero guards against off-by-one —
// absolute index 0 is a valid, already-cached value and must NOT retrigger
// GetRowIndexByID on a subsequent call.
func TestResolveCrossTableTargetRow_FirstRowIndexZero(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(0, nil).
		Once()
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-x", 0, "user-1").
		Return("target-x-row-0", nil).
		Twice()

	for i := 0; i < 2; i++ {
		got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-x", "target-col-id", &idxCache)
		require.NoError(t, err)
		assert.Equal(t, "target-x-row-0", got)
	}
	assert.Equal(t, 0, idxCache)
}

// TestResolveCrossTableTargetRow_AutoCreatesMissingTargetRow is the critical
// scenario from the original bug report: source table has 5 rows, target has 2.
// Processing source row 3 must create a new target row at index 3 instead of
// silently skipping the output.
func TestResolveCrossTableTargetRow_AutoCreatesMissingTargetRow(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(3, nil).
		Once()
	// GetOrCreateRowIDByIndex is what guarantees creation — the mock returns a
	// fresh id representing the newly-created placeholder row.
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-table-id", 3, "user-1").
		Return("newly-created-target-row", nil).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", &idxCache)
	require.NoError(t, err)
	assert.Equal(t, "newly-created-target-row", got)
}

// TestResolveCrossTableTargetRow_SourceIndexLookupFailure makes sure a failing
// source-index lookup is propagated as an error (not swallowed) AND the cache
// is not poisoned with a half-resolved value.
func TestResolveCrossTableTargetRow_SourceIndexLookupFailure(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(0, errors.New("row not found")).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", &idxCache)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resolve source row index")
	assert.Empty(t, got)
	assert.Equal(t, -1, idxCache, "cache must stay unresolved after a failure so the caller can retry on a new request")
}

// TestResolveCrossTableTargetRow_TargetCreateFailure makes sure a failing
// GetOrCreateRowIDByIndex is propagated, not swallowed.
func TestResolveCrossTableTargetRow_TargetCreateFailure(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(7, nil).
		Once()
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-table-id", 7, "user-1").
		Return("", errors.New("db down")).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", &idxCache)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "get-or-create target row")
	assert.Empty(t, got)
	// Source index WAS resolved successfully so it stays cached — a retry on the
	// next child should only redo the get-or-create call.
	assert.Equal(t, 7, idxCache)
}

// TestResolveCrossTableTargetRow_EmptyTargetTableIDIsError guards against the
// helper being called with an empty targetTableID (caller bug) — callers are
// supposed to check `if targetTableID != ""` before dispatching, but the helper
// itself must still be defensive so it can't accidentally get interpreted as a
// same-table operation and overwrite the wrong row.
func TestResolveCrossTableTargetRow_EmptyTargetTableIDIsError(t *testing.T) {
	engine, _ := newCrossTableEngine(t)
	req := newCrossTableRequest()
	idxCache := -1

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "", "target-col-id", &idxCache)
	require.Error(t, err)
	assert.Empty(t, got)
}

// TestResolveCrossTableTargetRow_NilCacheIsError guards the (&sourceRowIndex)
// pointer contract from callers — passing nil should not cause a panic, but a
// clear error.
func TestResolveCrossTableTargetRow_NilCacheIsError(t *testing.T) {
	engine, _ := newCrossTableEngine(t)
	req := newCrossTableRequest()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", nil)
	require.Error(t, err)
	assert.Empty(t, got)
}

// TestResolveCrossTableTargetRow_UserIDPropagated locks in that req.UserID is
// passed through to GetOrCreateRowIDByIndex so placeholder rows carry correct
// createdByUserID attribution when auto-created.
func TestResolveCrossTableTargetRow_UserIDPropagated(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	req.UserID = "attribution-user-42"
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(1, nil).
		Once()
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-table-id", 1, "attribution-user-42").
		Return("target-row", nil).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", &idxCache)
	require.NoError(t, err)
	assert.Equal(t, "target-row", got)
}

// TestResolveCrossTableTargetRow_EmptyUserIDPropagated exercises the
// system-created-row case (no user attribution).
func TestResolveCrossTableTargetRow_EmptyUserIDPropagated(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	req.UserID = ""
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(2, nil).
		Once()
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-table-id", 2, "").
		Return("target-row", nil).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", &idxCache)
	require.NoError(t, err)
	assert.Equal(t, "target-row", got)
}

// TestResolveCrossTableTargetRow_DoesNotUseBatchRowIndex is a regression guard
// against the original bug. Under the old implementation, req.RowIndex (the
// batch index, often 0 for single-row triggers) was passed to the target
// lookup — which meant every single-row trigger wrote to target row 0 no matter
// which source row was actually running.
//
// Here req.RowIndex is 0 but the source row's absolute position is 4; the
// helper must hit position 4 in the target, not 0.
func TestResolveCrossTableTargetRow_DoesNotUseBatchRowIndex(t *testing.T) {
	engine, dm := newCrossTableEngine(t)
	req := newCrossTableRequest()
	req.RowIndex = 0 // single-row trigger: batch has just this one row
	idxCache := -1

	dm.EXPECT().
		GetRowIndexByID(context.Background(), "source-table-id", "source-row-id").
		Return(4, nil). // the real position of this row in its table
		Once()
	dm.EXPECT().
		GetOrCreateRowIDByIndex(context.Background(), "target-table-id", 4, "user-1").
		Return("target-row-4", nil).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "target-table-id", "target-col-id", &idxCache)
	require.NoError(t, err)
	assert.Equal(t, "target-row-4", got)
}

// A target outside the workspace of the table being run (or a column not in the target table)
// is refused before any row lookup or creation: GetRowIndexByID and GetOrCreateRowIDByIndex
// are not expected, so the strict mock fails the test if they are called.
func TestResolveCrossTableTargetRow_OutOfScopeTargetIsRefusedBeforeAnyRowAccess(t *testing.T) {
	engine, dm := newCrossTableEngineNoScope(t)
	req := newCrossTableRequest()
	idxCache := -1

	dm.EXPECT().
		CheckCrossTableTarget(context.Background(), "source-table-id", "foreign-table-id", "foreign-col-id").
		Return(data.ErrCrossTableRefOutOfScope).
		Once()

	got, err := engine.resolveCrossTableTargetRow(context.Background(), req, "foreign-table-id", "foreign-col-id", &idxCache)
	require.ErrorIs(t, err, data.ErrCrossTableRefOutOfScope)
	assert.Empty(t, got)
}
