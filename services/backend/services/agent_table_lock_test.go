package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// lockingPolicyRepo is a policyRepo whose WithTableLock is an in-process lock per table (the
// Postgres version is tested in data/table_lock_test.go), whose column reads can be held at
// a barrier, and whose columns can be changed by the test.
type lockingPolicyRepo struct {
	*policyRepo
	mu       sync.Mutex
	locks    map[string]*sync.Mutex
	onRead   func()
	lockedBy []string
}

func (r *lockingPolicyRepo) WithTableLock(ctx context.Context, tableID string, _, _ time.Duration, _ data.TableLockSlot, fn func(context.Context) error) error {
	r.mu.Lock()
	if r.locks == nil {
		r.locks = map[string]*sync.Mutex{}
	}
	l, ok := r.locks[tableID]
	if !ok {
		l = &sync.Mutex{}
		r.locks[tableID] = l
	}
	r.lockedBy = append(r.lockedBy, tableID)
	r.mu.Unlock()
	l.Lock()
	defer l.Unlock()
	return fn(ctx)
}

func (r *lockingPolicyRepo) GetAllTableColumns(ctx context.Context, tableID, workspaceID string, f *data.ColumnFilters) ([]models.TableColumn, error) {
	r.mu.Lock()
	cols, err := r.policyRepo.GetAllTableColumns(ctx, tableID, workspaceID, f)
	hook := r.onRead
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return cols, err
}

func (r *lockingPolicyRepo) apply(id string, change func(c *models.TableColumn)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.columns {
		if r.columns[i].ID == id {
			change(&r.columns[i])
		}
	}
}

// barrier makes every reader wait until n readers arrived, so both guards read the same state
// however the goroutines are scheduled.
func barrier(n int) func() {
	var mu sync.Mutex
	arrived := 0
	all := make(chan struct{})
	return func() {
		mu.Lock()
		arrived++
		if arrived == n {
			close(all)
		}
		mu.Unlock()
		<-all
	}
}

// N1 write skew: turning auto_trigger on for column 2 (with column 4 not yet wired to it)
// and wiring column 4 to depend on column 2 (where CRM column 3 auto-triggers on column 4)
// each pass against the same state, but together make the CRM column run on every edit.
// Run concurrently, the two token changes must not both pass: under the table lock the second
// guard reads the first change.
func TestAgentColumnChanges_SerializedPerTable(t *testing.T) {
	setAutoTrigger := &requests.UpdateColumnRequest{ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}}
	wireBridge := &requests.UpdateColumnRequest{DerivedConfig: map[string]interface{}{"formula": "{{" + colID(2) + "}}", "run_settings": map[string]interface{}{"depends_on": []interface{}{colID(2)}}}}
	type colUpdate struct {
		target string
		req    *requests.UpdateColumnRequest
	}
	ops := []colUpdate{{target: colID(2), req: setAutoTrigger}, {target: colID(4), req: wireBridge}}
	applyChange := func(repo *lockingPolicyRepo, op colUpdate) {
		repo.apply(op.target, func(c *models.TableColumn) {
			if op.req.ProcessorConfig != nil {
				cfg := map[string]interface{}{}
				for k, v := range normalizeConfigMap(c.ProcessorConfig) {
					cfg[k] = v
				}
				cfg["run_settings"] = map[string]interface{}{"auto_trigger": true}
				c.ProcessorConfig = cfg
			}
			if op.req.DerivedConfig != nil {
				c.DerivedConfig = op.req.DerivedConfig
			}
		})
	}
	run := func(s *service, repo *lockingPolicyRepo, serialize bool) []error {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, op := range ops {
			wg.Add(1)
			go func(i int, op colUpdate) {
				defer wg.Done()
				change := func(ctx context.Context) error {
					if err := s.agentGuardColumnUpdate(ctx, polTable, polWS, op.target, op.req); err != nil {
						return err
					}
					applyChange(repo, op)
					return nil
				}
				if serialize {
					errs[i] = s.withAgentTableLock(agentCtx(), polTable, polWS, change)
				} else {
					errs[i] = change(agentCtx())
				}
			}(i, op)
		}
		wg.Wait()
		return errs
	}
	// Without the lock, both guards are held until both have read the columns (the race made
	// certain). With it, no barrier: the second guard cannot read before the first change.
	newRepo := func(t *testing.T, race bool) (*service, *lockingPolicyRepo) {
		bridge := models.TableColumn{ID: colID(4), TableInstanceID: polTable, ColumnType: "derived", ColumnOrder: 4, DerivedConfig: map[string]interface{}{"formula": "1"}}
		crm := autoTrigger(actionCol(3, 5, actCRM), colID(4))
		s, base := newPolicyService(t, staticCol(1, 0), actionCol(2, 9, actEnrich), crm, bridge)
		repo := &lockingPolicyRepo{policyRepo: base}
		if race {
			repo.onRead = barrier(2)
		}
		s.repo = repo
		return s, repo
	}

	t.Run("without the lock both pass (the race is real)", func(t *testing.T) {
		s, repo := newRepo(t, true)
		errs := run(s, repo, false)
		assert.NoError(t, errs[0])
		assert.NoError(t, errs[1])
	})

	t.Run("with the lock exactly one passes", func(t *testing.T) {
		s, repo := newRepo(t, false)
		errs := run(s, repo, true)
		passed := 0
		for _, err := range errs {
			if err == nil {
				passed++
			} else {
				requireRefused(t, err)
			}
		}
		assert.Equal(t, 1, passed)
	})
}

// Every token entry point that changes columns or starts a run takes the table lock before
// its guard; a session does not.
func TestAgentEntryPoints_TakeTheTableLock(t *testing.T) {
	sentinel := errors.New("lock taken")
	s, base := newPolicyService(t, staticCol(1, 0))
	var locked []string
	s.repo = &tableLockSpy{policyRepo: base, fn: func(tableID string) error {
		locked = append(locked, tableID)
		return sentinel
	}}
	ctx := agentCtx()
	calls := map[string]error{}
	_, calls["create"] = s.CreateTableColumn(ctx, polTable, polWS, &requests.CreateColumnRequest{ColumnType: "static"})
	_, calls["update"] = s.UpdateTableColumn(ctx, polTable, polWS, colID(1), &requests.UpdateColumnRequest{})
	_, calls["delete"] = s.DeleteTableColumnFromWorkspace(ctx, polWS, polTable, colID(1), "")
	_, calls["run"] = s.RunTable(ctx, polTable, "u1", polWS, &requests.RunTableRequest{TargetType: requests.JobTargetTypeTable})
	_, calls["cell"] = s.UpdateCell(ctx, polTable, polWS, "u1", "o1", "r1", colID(1), "x", false)
	_, calls["cells"] = s.BulkUpdateCells(ctx, polTable, polWS, "u1", "o1", &requests.BulkUpdateCellsRequest{})
	for name, err := range calls {
		assert.ErrorIs(t, err, sentinel, name)
	}
	assert.Len(t, locked, len(calls))

	locked = nil
	called := false
	require.NoError(t, s.withAgentTableLock(context.Background(), polTable, polWS, func(context.Context) error { called = true; return nil }))
	assert.True(t, called)
	assert.Empty(t, locked, "a session takes no lock")
}

// R4-m7: a token takes a table's lock only for a table of its own workspace. For any other
// table id, fn runs without the lock and refuses as usual; a lookup failure fails closed.
func TestWithAgentTableLock_OnlyForOwnWorkspaceTables(t *testing.T) {
	s, base := newPolicyService(t, staticCol(1, 0))
	var locked []string
	s.repo = &tableLockSpy{policyRepo: base, fn: func(tableID string) error {
		locked = append(locked, tableID)
		return nil
	}}
	ran := 0
	fn := func(context.Context) error { ran++; return nil }
	require.NoError(t, s.withAgentTableLock(agentCtx(), polTable, "other-ws", fn))
	require.NoError(t, s.withAgentTableLock(agentCtx(), "other-table", polWS, fn))
	assert.Empty(t, locked, "no lock key is taken for another workspace's table")
	assert.Equal(t, 2, ran)

	base.tableErr = errors.New("db down")
	assert.ErrorIs(t, s.withAgentTableLock(agentCtx(), polTable, polWS, fn), ErrAgentAccessUnavailable)
	assert.Equal(t, 2, ran)
}

type tableLockSpy struct {
	*policyRepo
	fn   func(tableID string) error
	jobs chan *models.JobQueue
}

func (r *tableLockSpy) CreateJobQueue(_ context.Context, job *models.JobQueue) error {
	if r.jobs != nil {
		r.jobs <- job
	}
	return nil
}

func (r *tableLockSpy) WithTableLock(_ context.Context, tableID string, _, _ time.Duration, _ data.TableLockSlot, _ func(context.Context) error) error {
	return r.fn(tableID)
}

func TestWithAgentTableLock_Errors(t *testing.T) {
	s, base := newPolicyService(t)
	s.repo = &tableLockSpy{policyRepo: base, fn: func(string) error { return data.ErrTableLockTimeout }}
	err := s.withAgentTableLock(agentCtx(), polTable, polWS, func(context.Context) error { return nil })
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Equal(t, "agent_table_busy", code)

	s.repo = &tableLockSpy{policyRepo: base, fn: func(string) error { return data.ErrTableLockUnavailable }}
	assert.ErrorIs(t, s.withAgentTableLock(agentCtx(), polTable, polWS, func(context.Context) error { return nil }), ErrAgentAccessUnavailable)
}

// N1b: the run a token's cell write auto-triggers keeps the token's identity, so RunTable
// checks the policy again (and takes the table lock) when it builds that run's payload.
func TestRunAutoTriggerAsync_KeepsAgentActor(t *testing.T) {
	s, base := newPolicyService(t, staticCol(1, 0))
	seen := make(chan bool, 1)
	s.repo = &tableLockSpy{policyRepo: base, fn: func(string) error {
		seen <- true
		return errors.New("stop")
	}}
	ctx := WithAgentReauthorize(agentCtx(), func(context.Context) error { return nil })
	s.runAutoTriggerAsync(ctx, polTable, polWS, "r1", colID(1), "u1", "o1", colID(1), &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell})
	s.autoTriggerRuns.Wait()
	select {
	case agent := <-seen:
		assert.True(t, agent, "the auto-triggered run took the agent table lock")
	default:
		t.Fatal("the auto-triggered run did not run as the agent")
	}
}

// R4-m3: a token's auto-triggered run is authorised again when it fires. If the grant was
// revoked, the token expired or the user was suspended in between, it is dropped; a token
// context without a re-check is dropped too (fail closed).
func TestRunAutoTriggerAsync_ReauthorisesWhenItFires(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"refused":     WithAgentReauthorize(agentCtx(), func(context.Context) error { return ErrAgentTokenInvalid }),
		"unavailable": WithAgentReauthorize(agentCtx(), func(context.Context) error { return ErrAgentAccessUnavailable }),
		"no re-check": agentCtx(),
	} {
		t.Run(name, func(t *testing.T) {
			s, base := newPolicyService(t, staticCol(1, 0))
			started := make(chan struct{}, 1)
			s.repo = &tableLockSpy{policyRepo: base, fn: func(string) error {
				started <- struct{}{}
				return errors.New("stop")
			}}
			s.runAutoTriggerAsync(ctx, polTable, polWS, "r1", colID(1), "u1", "o1", colID(1), &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell})
			s.autoTriggerRuns.Wait() // the background run has ended, one way or the other
			select {
			case <-started:
				t.Fatal("a run started for a token that is no longer authorised")
			default:
			}
		})
	}
}

// R4-m3: a queued auto-triggered run that times out waiting for the table lock is recorded as
// a failed run start (a failed JobQueue entry), not dropped silently.
func TestRunAutoTriggerAsync_LockTimeoutIsRecorded(t *testing.T) {
	s, base := newPolicyService(t, staticCol(1, 0))
	jobs := make(chan *models.JobQueue, 1)
	s.repo = &tableLockSpy{policyRepo: base, fn: func(string) error { return data.ErrTableLockTimeout }, jobs: jobs}
	ctx := WithAgentReauthorize(agentCtx(), func(context.Context) error { return nil })
	s.runAutoTriggerAsync(ctx, polTable, polWS, "r1", colID(1), "u1", "o1", colID(1),
		&requests.RunTableRequest{TargetType: requests.JobTargetTypeCell, OrganizationID: "o1", JobType: "cell", RowIDs: []string{"r1"}, ColumnIDs: []string{colID(1)}})
	s.autoTriggerRuns.Wait()
	select {
	case job := <-jobs:
		assert.Equal(t, "failed", job.Status)
		assert.Equal(t, polTable, job.TableInstanceID)
		require.NotNil(t, job.ErrorMessage)
		assert.Contains(t, *job.ErrorMessage, "busy")
		assert.Equal(t, []string{"r1"}, []string(job.TargetRows))
	default:
		t.Fatal("the timed-out run left no record")
	}
}

// N1c: a token's run payload carries the columns the guard approved; other runs carry none.
func TestAgentApproveRun_StampsPayload(t *testing.T) {
	s, _ := newPolicyService(t, staticCol(1, 0), actionCol(2, 3, actEnrich), actionCol(3, 5, actEnrich))
	table, err := s.repo.GetTableByIDWithColumns(context.Background(), polTable, polWS)
	require.NoError(t, err)

	col := &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{colID(2)}}
	approved, err := s.agentApproveRun(agentCtx(), table, s.planRun(col, table, []string{colID(2)}))
	require.NoError(t, err)
	assert.Equal(t, []string{colID(2)}, approved)

	whole := &requests.RunTableRequest{TargetType: requests.JobTargetTypeTable}
	approved, err = s.agentApproveRun(agentCtx(), table, s.planRun(whole, table, nil))
	require.NoError(t, err)
	want := []string{colID(1), colID(2), colID(3)}
	sort.Strings(want)
	assert.Equal(t, want, approved)

	stamped := withAgentApproval(agentCtx(), col, []string{colID(2)})
	p := s.workflowPayload("j", "u", polWS, "", table, stamped, []string{colID(2)}, []string{"r1"})
	assert.True(t, p.AgentRestricted)
	assert.Equal(t, "grant-1", p.AgentGrantID, "the payload names the grant for completion audit rows")
	assert.Equal(t, []string{colID(2)}, p.AgentApprovedColumnIDs)
	assert.Nil(t, col.AgentApprovedColumnIDs, "the caller's request is not changed")

	approved, err = s.agentApproveRun(context.Background(), table, s.planRun(col, table, []string{colID(2)}))
	require.NoError(t, err)
	assert.Nil(t, approved, "a session run is not restricted")
	p = s.workflowPayload("j", "u", polWS, "", table, col, []string{colID(2)}, []string{"r1"})
	raw, err := json.Marshal(p)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "agent_", "an unrestricted payload is unchanged on the wire")
}

// N4 nit: the update guard merges into a copy; the loaded column's config is not changed.
func TestAgentGuardColumnUpdate_DoesNotChangeLoadedConfig(t *testing.T) {
	col := actionCol(2, 9, actEnrich)
	s, repo := newPolicyService(t, staticCol(1, 0), col)
	require.NoError(t, s.agentGuardColumnUpdate(agentCtx(), polTable, polWS, colID(2), &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}}))
	_, has := normalizeConfigMap(repo.columns[1].ProcessorConfig)["run_settings"]
	assert.False(t, has)
}
