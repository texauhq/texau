package workflow

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestQA14DeletedDestinationStopsTheNextProviderCall(t *testing.T) {
	dm := new(MockDataManager)
	dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(1, nil)
	dm.mock.On("GetCellsByRow", mock.Anything, "row").Return(nil, nil)
	dm.mock.On("GetJobQueueStatus", mock.Anything, "job").Return(entities.JobStatusRunning, nil).Once()
	dm.mock.On("GetJobQueueStatus", mock.Anything, "job").Return(entities.JobStatusCancelled, nil).Once()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var first atomic.Bool
	engine := &countingStubEngine{engineType: "processor", fn: func(ctx context.Context, _ *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
		if !first.Swap(true) {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return utils.NewCompletedResult("paid outcome", nil), nil
	}}
	we := newMemoizationTestExecutor(t, dm, &countingStubEngine{engineType: "derived"}, engine)
	jobCtx, cancelJob := context.WithCancel(ctx)
	defer cancelJob()
	we.registerJobCancel("job", cancelJob)
	config := `{"action_id":"enrich_person"}`
	cache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			"first":  {ID: "first", ColumnType: "processor", ProcessorConfig: &config},
			"second": {ID: "second", ColumnType: "processor", ProcessorConfig: &config},
		},
		ColumnSequence: []string{"first", "second"},
	}
	message := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: "job", TableInstanceID: "table"}}
	go func() {
		finished <- we.executeRow(jobCtx, message, cache, "row", 0, map[string]*entities.CellData{})
	}()
	select {
	case <-started:
		close(release)
	case <-ctx.Done():
		t.Fatal("the first provider call did not start")
	}
	require.ErrorIs(t, <-finished, context.Canceled)
	require.EqualValues(t, 1, engine.calls.Load())
}
