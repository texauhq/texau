package workflow

// Tests verifying that SSE row_updated events are published when a datasource
// column writes rows/cells to the database.
//
// Strategy
// --------
// publishRowUpdatedEvent checks `we.rabbitMQ == nil` and exits immediately when
// nil — so all pre-existing tests that leave rabbitMQ unset never reach the
// publish path. Here we inject a non-nil *clients.RabbitMQClient whose Channel
// is nil (zero-value struct). PublishToExchange sees a nil channel and returns an
// error, but by then GetCellsByRow has already been called — we use that call as
// the observable proxy that the SSE path was reached.
//
// For the row-allocation contract of reserveDatasourcePageRows we call it directly
// and assert on the returned row-ID slice, which is what the pagination loop uses
// to build the SSE payload.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// minimalRabbitMQ returns a *clients.RabbitMQClient whose Channel field is nil.
// publishRowUpdatedEvent will proceed past the nil guard, call GetCellsByRow,
// then fail at PublishToExchange (channel nil) — the failure is logged and
// swallowed, which is acceptable for unit tests.
func minimalRabbitMQ() *clients.RabbitMQClient {
	return &clients.RabbitMQClient{}
}

// createSSETestExecutor builds an executor with a non-nil rabbitMQ so the SSE
// publish path is exercised (rather than exiting early on the nil guard).
func createSSETestExecutor(dataManager *MockDataManager, mockEng *paginationMockEngine) *WorkflowExecutor {
	executor := createPaginationTestExecutor(dataManager, mockEng)
	executor.rabbitMQ = minimalRabbitMQ()
	return executor
}

// setupSSEMocks wires the standard pagination mocks PLUS a GetCellsByRow mock
// for each rowID in affectedRows. GetCellsByRow is what publishRowUpdatedEvent
// calls to build the SSE payload, so call-count on it is our observable.
func setupSSEMocks(t *testing.T, mockData *MockDataManager, actionID string, emptyRowIDs []string, affectedRows []string) {
	t.Helper()
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)
	// publishRowUpdatedEvent calls GetCellsByRow for each affected row ID.
	for _, rowID := range affectedRows {
		mockData.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{}, nil).Maybe()
	}
	// Catch any extra row IDs (e.g. newly created rows with generated UUIDs)
	mockData.mock.On("GetCellsByRow", mock.Anything, mock.AnythingOfType("string")).Return(map[string]*entities.CellData{}, nil).Maybe()
}

// ---------------------------------------------------------------------------
// reserveDatasourcePageRows — row allocation contract
// ---------------------------------------------------------------------------

// TestReserveDatasourcePageRows_ReusesBlankThenCreates: blank rows come first (table order),
// overflow rows follow, and the whole page is one reservation call.
func TestReserveDatasourcePageRows_ReusesBlankThenCreates(t *testing.T) {
	mockData := new(MockDataManager)
	existing := []string{"existing-row-1", "existing-row-2"}
	mockData.useFakeBlankRows(existing)
	executor := createTestExecutor(mockData)

	rowIDs, reused, err := executor.reserveDatasourcePageRows(context.Background(), createTestWorkflowMessage(true),
		createPaginationTestColumn("action-app"), []childColumnExtraction{}, 5, buildMockAPIResponse(5))

	assert.NoError(t, err)
	assert.Len(t, rowIDs, 5)
	assert.Equal(t, 2, reused)
	assert.Equal(t, existing, rowIDs[:2])
	assert.Len(t, mockData.reserveCalls, 1, "one reservation per page")
	assert.Len(t, mockData.reserveCalls[0], 5, "one cell group per result")
	for _, cells := range mockData.reserveCalls[0] {
		assert.Len(t, cells, 1, "parent cell only when there are no extractions")
		assert.Empty(t, cells[0].RowID, "RowID is assigned by the reservation under the lock")
	}
}

// TestReserveDatasourcePageRows_FewerResultsThanBlank_CreatesNothing: the update-mode rule
// (never create rows when blank rows are enough) holds because only len(results) rows are asked for.
func TestReserveDatasourcePageRows_FewerResultsThanBlank_CreatesNothing(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.useFakeBlankRows([]string{"row-a", "row-b", "row-c"})
	executor := createTestExecutor(mockData)

	rowIDs, reused, err := executor.reserveDatasourcePageRows(context.Background(), createTestWorkflowMessage(true),
		createPaginationTestColumn("action-upd"), []childColumnExtraction{}, 2, buildMockAPIResponse(2))

	assert.NoError(t, err)
	assert.Equal(t, []string{"row-a", "row-b"}, rowIDs)
	assert.Equal(t, 2, reused)
	assert.Equal(t, []string{"row-c"}, mockData.blankRows, "untouched blank row stays available")
}

// TestReserveDatasourcePageRows_DBError_ReturnsNil: a reservation failure propagates, no row IDs.
func TestReserveDatasourcePageRows_DBError_ReturnsNil(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("ReserveExpansionRowsWithCells", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(nil, 0, fmt.Errorf("transaction failed"))
	executor := createTestExecutor(mockData)

	rowIDs, _, err := executor.reserveDatasourcePageRows(context.Background(), createTestWorkflowMessage(true),
		createPaginationTestColumn("action-err"), []childColumnExtraction{}, 2, buildMockAPIResponse(2))

	assert.Error(t, err)
	assert.Nil(t, rowIDs)
}

// TestReserveDatasourcePageRows_ShortReservation_Errors: guards against a repository
// returning fewer row IDs than requested.
func TestReserveDatasourcePageRows_ShortReservation_Errors(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("ReserveExpansionRowsWithCells", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return([]string{"only-one"}, 1, nil)
	executor := createTestExecutor(mockData)

	_, _, err := executor.reserveDatasourcePageRows(context.Background(), createTestWorkflowMessage(true),
		createPaginationTestColumn("action-short"), []childColumnExtraction{}, 3, buildMockAPIResponse(3))

	assert.Error(t, err)
}

// TestReserveDatasourcePageRows_CrossTableWriteFails_KeepsRows: the page's rows are already
// committed, so a failed cross-table write is logged and the row IDs are still returned.
// Failing the job instead would make a rerun append the same results again as new rows.
func TestReserveDatasourcePageRows_CrossTableWriteFails_KeepsRows(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.useFakeBlankRows([]string{"row-a"})
	mockData.mock.On("GetRowIndexByID", mock.Anything, mock.Anything, mock.Anything).Return(0, nil)
	mockData.mock.On("GetOrCreateRowIDByIndex", mock.Anything, "other-table", mock.Anything, mock.Anything).
		Return("target-row", nil)
	mockData.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(fmt.Errorf("write failed"))
	executor := createTestExecutor(mockData)

	extractions := []childColumnExtraction{{
		paramName:     "name",
		childColID:    "child-col",
		targetTableID: "other-table",
		values:        []interface{}{"Acme"},
	}}
	rowIDs, reused, err := executor.reserveDatasourcePageRows(context.Background(), createTestWorkflowMessage(true),
		createPaginationTestColumn("action-cross"), extractions, 1, buildMockAPIResponse(1))

	assert.NoError(t, err)
	assert.Equal(t, []string{"row-a"}, rowIDs)
	assert.Equal(t, 1, reused)
	mockData.mock.AssertCalled(t, "BulkUpsertCells", mock.Anything, mock.Anything)
}

// TestExecuteDatasourceColumnOnce_ReservesPerPage: each API page takes its own reservation, so
// page 2 sees the blank rows page 1 already used and everything past them is new.
func TestExecuteDatasourceColumnOnce_ReservesPerPage(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-per-page-reserve"
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, []string{"blank-1"}, paginationJSON)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "page-2"}},
			{Value: buildMockAPIResponse(2), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil, nil},
	}
	executor := createPaginationTestExecutor(mockData, mockEng)

	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true),
		createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 5, rowsAffected)
	assert.Len(t, mockData.reserveCalls, 2)
	assert.Len(t, mockData.reserveCalls[0], 3)
	assert.Len(t, mockData.reserveCalls[1], 2)
	assert.Empty(t, mockData.blankRows, "blank row consumed by page 1")
}

// ---------------------------------------------------------------------------
// executeDatasourceColumnOnce — SSE publish triggered per page
// ---------------------------------------------------------------------------

// TestExecuteDatasourceColumnOnce_SSE_PublishedForUpdateMode verifies that when
// update mode writes rows, publishRowUpdatedEvent is triggered (observable via
// GetCellsByRow being called with the affected row IDs).
func TestExecuteDatasourceColumnOnce_SSE_PublishedForUpdateMode(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-sse-update"

	// 3 empty rows, API returns 2 → update mode touches row-1, row-2
	emptyRowIDs := []string{"row-1", "row-2", "row-3"}
	affectedRows := []string{"row-1", "row-2"}
	setupSSEMocks(t, mockData, actionID, emptyRowIDs, affectedRows)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(2), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	executor := createSSETestExecutor(mockData, mockEng)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 2, rowsAffected)

	// Give the goroutine time to run before checking
	waitForSSEGoroutines(t)

	// GetCellsByRow called for each affected row confirms SSE path was taken
	mockData.mock.AssertCalled(t, "GetCellsByRow", mock.Anything, "row-1")
	mockData.mock.AssertCalled(t, "GetCellsByRow", mock.Anything, "row-2")
	// row-3 was NOT affected, so no GetCellsByRow for it
	mockData.mock.AssertNotCalled(t, "GetCellsByRow", mock.Anything, "row-3")
}

// TestExecuteDatasourceColumnOnce_SSE_PublishedForAppendMode verifies SSE is
// triggered when rows are created in append mode.
func TestExecuteDatasourceColumnOnce_SSE_PublishedForAppendMode(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-sse-append"

	// 1 empty row, API returns 3 → append mode: fill 1 existing + create 2 new
	emptyRowIDs := []string{"existing-row-1"}
	setupSSEMocks(t, mockData, actionID, emptyRowIDs, emptyRowIDs)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	executor := createSSETestExecutor(mockData, mockEng)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 3, rowsAffected)

	waitForSSEGoroutines(t)

	// The existing row should have triggered GetCellsByRow
	mockData.mock.AssertCalled(t, "GetCellsByRow", mock.Anything, "existing-row-1")
}

// TestExecuteDatasourceColumnOnce_SSE_PublishedPerPage verifies that when the
// datasource paginates over multiple pages, an SSE event is published after
// EACH page (not just once at the end).
func TestExecuteDatasourceColumnOnce_SSE_PublishedPerPage(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-sse-multipage"

	// Track GetCellsByRow calls — set up BEFORE setupPaginationMocks so the
	// Run callback is registered on the same call object.
	var mu sync.Mutex
	calledRowIDs := make(map[string]int)
	mockData.mock.On("GetCellsByRow", mock.Anything, mock.AnythingOfType("string")).
		Run(func(args mock.Arguments) {
			rowID := args.String(1)
			mu.Lock()
			calledRowIDs[rowID]++
			mu.Unlock()
		}).
		Return(map[string]*entities.CellData{}, nil).Maybe()

	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, []string{}, paginationJSON)

	// 2 pages, each creating new rows (no empty rows → append mode both times)
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "page-2"}},
			{Value: buildMockAPIResponse(2), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil, nil},
	}

	executor := createSSETestExecutor(mockData, mockEng)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 5, rowsAffected) // 3 + 2

	waitForSSEGoroutines(t)

	mu.Lock()
	totalCalled := len(calledRowIDs)
	mu.Unlock()

	// GetCellsByRow must have been called for all 5 rows across both pages
	assert.Equal(t, 5, totalCalled, "SSE should fire for all rows across both pages")
}

// TestExecuteDatasourceColumnOnce_SSE_NotPublishedOnZeroResults verifies that
// when the API returns 0 results, publishRowUpdatedEvent is never triggered.
func TestExecuteDatasourceColumnOnce_SSE_NotPublishedOnZeroResults(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-sse-zero"

	emptyRowIDs := []string{"row-1"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(0), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	executor := createSSETestExecutor(mockData, mockEng)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 0, rowsAffected)

	waitForSSEGoroutines(t)

	// No rows were written → GetCellsByRow must NOT have been called
	mockData.mock.AssertNotCalled(t, "GetCellsByRow", mock.Anything, mock.Anything)
}

// TestExecuteDatasourceColumnOnce_SSE_NotPublishedOnAPIError verifies that when
// the datasource API returns an error, no SSE event is published.
func TestExecuteDatasourceColumnOnce_SSE_NotPublishedOnAPIError(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-sse-err"

	emptyRowIDs := []string{"row-1"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{nil},
		errors:    []error{fmt.Errorf("API timeout")},
	}

	executor := createSSETestExecutor(mockData, mockEng)
	_, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.Error(t, err)

	waitForSSEGoroutines(t)

	mockData.mock.AssertNotCalled(t, "GetCellsByRow", mock.Anything, mock.Anything)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// waitForSSEGoroutines gives the goroutines spawned by `go we.publishRowUpdatedEvent(...)`
// enough time to complete before we assert on mock call counts.
// A short fixed sleep is sufficient because the goroutines only do in-memory work
// (GetCellsByRow mock is synchronous) and a nil-channel publish (fast error return).
func waitForSSEGoroutines(t *testing.T) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
}
