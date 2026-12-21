package consumer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

func TestBuildJobProgress(t *testing.T) {
	action := "a1"
	group := "g1"
	parent := "wf"
	job := &models.JobQueue{ID: "j1", TargetRows: models.StringArray{"r1", "r2", "r3", "r4", "r5"}, ActualCreditsUsed: 2500}
	columns := []models.TableColumn{
		{ID: "lookup", ColumnType: "processor", ActionID: &action},
		{ID: "ai", ColumnType: "processor", ProcessorConfig: map[string]interface{}{"promptConfig": map[string]interface{}{}}},
		{ID: "provider", ColumnType: "processor", ActionID: &action, WaterfallGroupID: &group, ParentColumnID: &parent},
	}
	counts := map[string]map[string]int{
		"lookup":   {"completed": 1, "not_found": 1, "condition_not_met": 1, "failed": 1, "queued": 1},
		"ai":       {"completed": 2, "skipped": 1, "processing": 2},
		"provider": {"completed": 5},
	}

	running := buildJobProgress(job, columns, counts, "")
	require.Len(t, running, 2)
	require.Equal(t, "lookup", running[0].Kind)
	require.Equal(t, 5, running[0].Total)
	require.Equal(t, 4, running[0].Done)
	require.Equal(t, 1, running[0].Found)
	require.Equal(t, 1, running[0].NoMatch)
	require.Equal(t, 1, running[0].NotRun) // condition_not_met
	require.Equal(t, 1, running[0].Failed)
	require.Equal(t, "", running[0].Reason)
	require.Equal(t, "ai", running[1].Kind)
	require.Equal(t, 3, running[1].Done)
	require.Equal(t, 1, running[1].NotRun)

	final := buildJobProgress(job, columns, counts, "user_stopped")
	require.Equal(t, "user_stopped", final[0].Reason)
	require.Equal(t, 5, final[0].Done)
	require.Equal(t, 2, final[0].NotRun) // condition_not_met + the queued cell never ran
	require.Equal(t, 3, final[1].NotRun) // skipped + 2 in flight
	require.Zero(t, final[0].Spent)      // two columns: spend not attributable

	single := buildJobProgress(job, columns[:1], counts, "finished")
	require.InDelta(t, 2.5, single[0].Spent, 1e-9)

	// An action's output columns ran in the same job: only the action column reports, and gets the spend.
	lookup := "lookup"
	withOutputs := append([]models.TableColumn{}, columns[0],
		models.TableColumn{ID: "email", ColumnType: "static", ParentColumnID: &lookup},
		models.TableColumn{ID: "phone", ColumnType: "static", ParentColumnID: &lookup},
	)
	counts["email"] = map[string]int{"not_found": 5}
	counts["phone"] = map[string]int{"not_found": 5}
	outputs := buildJobProgress(job, withOutputs, counts, "finished")
	require.Len(t, outputs, 1)
	require.Equal(t, "lookup", outputs[0].ColumnID)
	require.InDelta(t, 2.5, outputs[0].Spent, 1e-9)
}

func TestJobEndReason(t *testing.T) {
	require.Equal(t, "finished", jobEndReason("completed", ""))
	require.Equal(t, "user_stopped", jobEndReason("cancelled", "Job cancelled by user"))
	require.Equal(t, "out_of_balance", jobEndReason("failed", "oops! you have reached your credit limit"))
	require.Equal(t, "interrupted", jobEndReason("failed", "worker crashed"))
}

func TestJobProgress_NoRunningEventAfterFinal(t *testing.T) {
	repo := datamocks.NewRepositoryManager(t)
	job := models.JobQueue{ID: "j1", TableInstanceID: "t1", Status: "running", TargetRows: models.StringArray{"r1"}}
	repo.On("GetJobByID", mock.Anything, "j1").Return(&job, nil)
	// a stale read still lists the job as running after it ended
	repo.On("GetJobsByTableInstanceID", mock.Anything, "t1", mock.Anything).Return([]models.JobQueue{job}, nil)
	repo.On("CountJobCellStatuses", mock.Anything, "j1").Return(map[string]map[string]int{"c1": {"completed": 1}}, nil)
	repo.On("GetColumnsByIDs", mock.Anything, mock.Anything, "t1").Return([]models.TableColumn{{ID: "c1", ColumnType: "processor"}}, nil)
	repo.On("GetTableByID", mock.Anything, "t1", "").Return(&models.TableInstance{ID: "t1", WorkspaceID: "ws-1"}, nil).Maybe()

	manager := sse.NewSSEManager(newTestLogger())
	client := &sse.SSEClient{ID: "c", TableID: "t1", Channel: make(chan []byte, 10), Done: make(chan bool)}
	require.NoError(t, manager.AddClient("t1", client))
	defer close(client.Done)
	p := newJobProgress(repo, manager, newTestLogger())

	p.emitRunning(context.Background(), "t1")
	p.jobEnded(context.Background(), "t1", "j1", "completed", "")
	p.emitRunning(context.Background(), "t1")
	p.jobEnded(context.Background(), "t1", "j1", "completed", "")

	require.Len(t, client.Channel, 2)
	<-client.Channel
	require.Contains(t, string(<-client.Channel), `"reason":"finished"`)
}
