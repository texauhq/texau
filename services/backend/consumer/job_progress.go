package consumer

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

const (
	// jobProgressInterval is the shortest gap between two job_progress events of one table.
	jobProgressInterval = 500 * time.Millisecond
	// jobProgressTimeout bounds one emit (database reads and broadcast).
	jobProgressTimeout = 5 * time.Second
	// endedJobTTL is how long a job stays in ended; its running events stop well before.
	endedJobTTL = 10 * time.Minute
)

// jobProgress publishes job_progress SSE events. Progress is read from the job's cells
// in the database, so every backend instance reports the same numbers.
type jobProgress struct {
	repo    data.RepositoryManager
	manager *sse.SSEManager
	logger  *clients.Logger

	mu      sync.Mutex
	pending map[string]bool // tableID -> an emit is scheduled or running

	sendMu sync.Mutex
	ended  map[string]time.Time // jobID -> when its final event was sent
}

func newJobProgress(repo data.RepositoryManager, manager *sse.SSEManager, logger *clients.Logger) *jobProgress {
	return &jobProgress{repo: repo, manager: manager, logger: logger, pending: map[string]bool{}, ended: map[string]time.Time{}}
}

// cellsChanged schedules one progress emit for the table's running jobs, at most every
// jobProgressInterval. Tables with no SSE client on this instance are skipped.
func (p *jobProgress) cellsChanged(tableID string) {
	if p.repo == nil || p.manager.GetClientCount(tableID) == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending[tableID] {
		return
	}
	p.pending[tableID] = true
	time.AfterFunc(jobProgressInterval, func() {
		ctx, cancel := context.WithTimeout(context.Background(), jobProgressTimeout)
		defer cancel()
		p.emitRunning(ctx, tableID)
		p.mu.Lock()
		delete(p.pending, tableID)
		p.mu.Unlock()
	})
}

func (p *jobProgress) emitRunning(ctx context.Context, tableID string) {
	jobs, err := p.repo.GetJobsByTableInstanceID(ctx, tableID, []string{"queued", "running"})
	if err != nil {
		p.logger.WithError(ctx, err).Warn("job_progress: failed to load running jobs")
		return
	}
	for i := range jobs {
		p.emit(ctx, &jobs[i], "")
	}
}

// jobEnded sends the last event of a job, with its reason.
func (p *jobProgress) jobEnded(ctx context.Context, tableID, jobID, status, errorMessage string) {
	if p.repo == nil || jobID == "" || p.manager.GetClientCount(tableID) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, jobProgressTimeout)
	defer cancel()
	job, err := p.repo.GetJobByID(ctx, jobID)
	if err != nil || job == nil {
		p.logger.WithError(ctx, err).Warn("job_progress: failed to load ended job")
		return
	}
	p.emit(ctx, job, jobEndReason(status, errorMessage))
}

func (p *jobProgress) emit(ctx context.Context, job *models.JobQueue, reason string) {
	counts, err := p.repo.CountJobCellStatuses(ctx, job.ID)
	if err != nil {
		p.logger.WithError(ctx, err).Warn("job_progress: failed to count job cells")
		return
	}
	columnIDs := make([]string, 0, len(counts))
	for id := range counts {
		columnIDs = append(columnIDs, id)
	}
	if len(columnIDs) == 0 {
		return
	}
	columns, err := p.repo.GetColumnsByIDs(ctx, columnIDs, job.TableInstanceID)
	if err != nil {
		p.logger.WithError(ctx, err).Warn("job_progress: failed to load job columns")
		return
	}
	p.send(job, buildJobProgress(job, columns, counts, reason), reason != "")
}

// send broadcasts a job's events. Nothing goes out for a job after its final event,
// so a slow running emit cannot land after the job-end event.
func (p *jobProgress) send(job *models.JobQueue, events []*sse.JobProgressEvent, final bool) {
	p.sendMu.Lock()
	defer p.sendMu.Unlock()
	if _, done := p.ended[job.ID]; done {
		return
	}
	if final {
		now := time.Now()
		for id, at := range p.ended {
			if now.Sub(at) > endedJobTTL {
				delete(p.ended, id)
			}
		}
		p.ended[job.ID] = now
	}
	wsID := resolveTableWorkspaceID(context.Background(), p.repo, job.TableInstanceID, "")
	for _, event := range events {
		p.manager.BroadcastNamedWorkspace(job.TableInstanceID, wsID, event.ToSSEFormat(), "job_progress")
	}
}

// buildJobProgress turns a job's cell status counts into one event per column.
// Waterfall providers and an action's output columns are left out; their parent column reports the result.
func buildJobProgress(job *models.JobQueue, columns []models.TableColumn, counts map[string]map[string]int, reason string) []*sse.JobProgressEvent {
	inJob := make(map[string]bool, len(columns))
	for i := range columns {
		inJob[columns[i].ID] = true
	}
	var events []*sse.JobProgressEvent
	for i := range columns {
		col := &columns[i]
		if col.WaterfallGroupID != nil && col.ParentColumnID != nil {
			continue
		}
		if col.ParentColumnID != nil && inJob[*col.ParentColumnID] {
			continue
		}
		c := counts[col.ID]
		e := &sse.JobProgressEvent{
			JobID:    job.ID,
			ColumnID: col.ID,
			Kind:     columnKind(col),
			Found:    c["completed"],
			NoMatch:  c["not_found"],
			Failed:   c["failed"] + c["validation_failed"],
			// A dependency or run condition skip did not run; it is not a provider "no match".
			NotRun: c["skipped"] + c["condition_not_met"],
			Reason: reason,
		}
		e.Done = e.Found + e.NoMatch + e.Failed + e.NotRun
		e.Total = len(job.TargetRows)
		if inJob := sumCounts(c); inJob > e.Total {
			e.Total = inJob
		}
		if reason != "" {
			// cells the job never reached did not run
			e.NotRun += e.Total - e.Done
			e.Done = e.Total
		}
		events = append(events, e)
	}
	if reason != "" && len(events) == 1 {
		// The workflow bills per job, not per column; multi-column jobs report 0 until it does.
		events[0].Spent = float64(job.ActualCreditsUsed) / 1000
	}
	return events
}

func sumCounts(c map[string]int) int {
	total := 0
	for _, n := range c {
		total += n
	}
	return total
}

// columnKind: AI columns are processors with a prompt and no action; every other run column is a lookup.
func columnKind(col *models.TableColumn) string {
	if col.ColumnType == "processor" && (col.ActionID == nil || *col.ActionID == "") && col.ProcessorConfig != nil {
		return "ai"
	}
	return "lookup"
}

// jobEndReason maps a terminal job status to the job_progress reason.
func jobEndReason(status, errorMessage string) string {
	switch status {
	case "completed":
		return "finished"
	case "cancelled":
		return "user_stopped"
	}
	if strings.Contains(strings.ToLower(errorMessage), "credit") {
		return "out_of_balance"
	}
	return "interrupted"
}
