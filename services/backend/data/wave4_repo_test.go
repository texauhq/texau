package data

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// wave4Seed inserts rows for the run log, trash, fill rate and usage tests.
type wave4Seed struct {
	t  *testing.T
	db *gorm.DB
}

func (s wave4Seed) exec(query string, args ...any) {
	s.t.Helper()
	require.NoError(s.t, s.db.Exec(query, args...).Error, query)
}

// workspace creates an organization and a workspace and returns (orgID, workspaceID).
func (s wave4Seed) workspace() (string, string) {
	s.t.Helper()
	orgID, wsID := uuid.NewString(), uuid.NewString()
	s.exec(`INSERT INTO "Organization" (id, name, slug, "updatedAt") VALUES (?, 'test', ?, now())`, orgID, "test-"+orgID)
	s.exec(`INSERT INTO "Workspace" (id, name, "orgId", "updatedAt") VALUES (?, 'test', ?, now())`, wsID, orgID)
	return orgID, wsID
}

func (s wave4Seed) user(first string) string {
	s.t.Helper()
	id := uuid.NewString()
	s.exec(`INSERT INTO "User" (id, email, "clerkUserId", "firstName", "lastName", "updatedAt") VALUES (?, ?, ?, ?, 'Tester', now())`,
		id, id+"@example.com", "clerk_"+id, first)
	return id
}

func (s wave4Seed) workbook(wsID, name string) string {
	s.t.Helper()
	id := uuid.NewString()
	s.exec(`INSERT INTO "Workbook" (id, "workspaceId", name, "updatedAt") VALUES (?, ?, ?, now())`, id, wsID, name)
	return id
}

// table creates a table; workbookID may be "".
func (s wave4Seed) table(wsID, workbookID, name string) string {
	s.t.Helper()
	id := uuid.NewString()
	var wb any
	if workbookID != "" {
		wb = workbookID
	}
	s.exec(`INSERT INTO "TableInstance" (id, "workspaceId", "workbookId", name, "updatedAt") VALUES (?, ?, ?, ?, now())`, id, wsID, wb, name)
	return id
}

// column creates a column; actionID and parentID may be "".
func (s wave4Seed) column(tableID, name, actionID, parentID string) string {
	s.t.Helper()
	id := uuid.NewString()
	var action, parent any
	if actionID != "" {
		action = actionID
	}
	if parentID != "" {
		parent = parentID
	}
	s.exec(`INSERT INTO "TableColumn" (id, "tableInstanceId", "columnName", "displayName", "columnType", "actionId", "parentColumnId", "updatedAt")
		VALUES (?, ?, ?, ?, 'datasource', ?, ?, now())`, id, tableID, name, name, action, parent)
	return id
}

// action inserts an action package and an action and returns the action id.
func (s wave4Seed) action(name string) string {
	s.t.Helper()
	pkgID, id := uuid.NewString(), uuid.NewString()
	s.exec(`INSERT INTO "ActionPackage" (id, "packageKey", "displayName", "testConfig", "authConfig") VALUES (?, ?, ?, '{}', '{}')`,
		pkgID, "pkg_"+pkgID, name+" provider")
	s.exec(`INSERT INTO "ActionRegistry" (id, "actionKey", "actionName", "displayName", "packageId", "inputParameterSchema", "outputParameterSchema")
		VALUES (?, ?, ?, ?, ?, '{}', '{}')`, id, "key_"+id, name, name, pkgID)
	return id
}

func (s wave4Seed) row(tableID string) string {
	s.t.Helper()
	id := uuid.NewString()
	s.exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "updatedAt") VALUES (?, ?, now())`, id, tableID)
	return id
}

// cell inserts a cell with a status; value "" leaves valueText NULL.
func (s wave4Seed) cell(rowID, columnID, jobID, status, value string) {
	s.t.Helper()
	var job, val any
	if jobID != "" {
		job = jobID
	}
	if value != "" {
		val = value
	}
	s.exec(`INSERT INTO "CellData" (id, "rowId", "columnId", "jobId", "processingStatus", "valueText", "updatedAt")
		VALUES (?, ?, ?, ?, ?, ?, now())`, uuid.NewString(), rowID, columnID, job, status, val)
}

func TestRestoreTable_RestoresTableAndItsColumns(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	_, wsID := s.workspace()
	tableID := s.table(wsID, "", "Leads")
	keep := s.column(tableID, "email", "", "")
	dropped := s.column(tableID, "old", "", "")
	s.exec(`UPDATE "TableColumn" SET "deletedAt" = now() - interval '1 day' WHERE id = ?`, dropped)

	_, deleteErr := repo.DeleteTable(ctx, tableID, wsID, false)
	require.NoError(t, deleteErr)
	require.NoError(t, repo.RestoreTable(ctx, tableID, wsID))

	var liveTables, liveKeep, liveDropped int64
	db.Raw(`SELECT count(*) FROM "TableInstance" WHERE id = ? AND "deletedAt" IS NULL`, tableID).Scan(&liveTables)
	db.Raw(`SELECT count(*) FROM "TableColumn" WHERE id = ? AND "deletedAt" IS NULL`, keep).Scan(&liveKeep)
	db.Raw(`SELECT count(*) FROM "TableColumn" WHERE id = ? AND "deletedAt" IS NULL`, dropped).Scan(&liveDropped)
	require.EqualValues(t, 1, liveTables, "table restored")
	require.EqualValues(t, 1, liveKeep, "column deleted with the table restored")
	require.EqualValues(t, 0, liveDropped, "column deleted earlier stays deleted")
}

func TestRestoreTable_OtherWorkspaceIsNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	_, wsID := s.workspace()
	_, otherWS := s.workspace()
	tableID := s.table(wsID, "", "Leads")
	col := s.column(tableID, "email", "", "")
	_, deleteErr := repo.DeleteTable(ctx, tableID, wsID, false)
	require.NoError(t, deleteErr)

	err := repo.RestoreTable(ctx, tableID, otherWS)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var liveCols int64
	db.Raw(`SELECT count(*) FROM "TableColumn" WHERE id = ? AND "deletedAt" IS NULL`, col).Scan(&liveCols)
	require.EqualValues(t, 0, liveCols, "columns of another workspace's table stay deleted")
}

// job inserts a JobQueue batch created `ago` before now.
func (s wave4Seed) job(orgID, tableID, userID, status string, ago time.Duration, credits int, rows, cols []string) string {
	s.t.Helper()
	id := uuid.NewString()
	s.exec(`INSERT INTO "JobQueue" (id, "organizationId", "tableInstanceId", "jobType", "targetType", "targetRows", "targetColumns",
		status, "actualCreditsUsed", "createdByUserId", "createdAt", "completedAt")
		VALUES (?, ?, ?, 'enrichment', 'column', ?::uuid[], ?::uuid[], ?, ?, ?, now() - ?::interval, now() - ?::interval)`,
		id, orgID, tableID, pgArray(rows), pgArray(cols), status, credits, userID,
		fmt.Sprintf("%d milliseconds", ago.Milliseconds()), fmt.Sprintf("%d milliseconds", ago.Milliseconds()))
	return id
}

func pgArray(ids []string) string { return "{" + strings.Join(ids, ",") + "}" }

func TestListRuns_GroupsBatchesAndCountsRows(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	orgID, wsID := s.workspace()
	alice := s.user("Alice")
	tableID := s.table(wsID, "", "Leads")
	email := s.column(tableID, "Work email", s.action("Find email"), "")
	child := s.column(tableID, "Email status", "", email)
	r1, r2, r3, r4 := s.row(tableID), s.row(tableID), s.row(tableID), s.row(tableID)

	// One run split into two batches 1s apart, one hour ago.
	b1 := s.job(orgID, tableID, alice, "completed", time.Hour+time.Second, 2000, []string{r1, r2}, []string{email})
	b2 := s.job(orgID, tableID, alice, "failed", time.Hour, 1000, []string{r3, r4}, []string{email})
	s.cell(r1, email, b1, "completed", "a@x.com")
	s.cell(r1, child, b1, "completed", "valid") // child column cells are not counted
	s.cell(r2, email, b1, "completed", "")      // completed with no value = not found
	s.cell(r3, email, b2, "not_found", "")
	s.cell(r4, email, b2, "failed", "")
	// A later run of the same column, ten minutes ago, still running.
	s.job(orgID, tableID, alice, "running", 10*time.Minute, 0, []string{r1}, []string{email})

	// Another workspace's run must not show.
	otherOrg, otherWS := s.workspace()
	otherTable := s.table(otherWS, "", "Other")
	s.job(otherOrg, otherTable, alice, "completed", time.Minute, 500, nil, nil)

	runs, total, err := repo.ListRuns(ctx, wsID, models.RunLogFilter{Limit: 20})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, runs, 2)

	latest, first := runs[0], runs[1]
	require.Equal(t, "running", latest.Status)
	require.Nil(t, latest.CompletedAt)

	require.Equal(t, b1, first.ID)
	require.Equal(t, []string{b1, b2}, first.JobIDs)
	require.Equal(t, "failed", first.Status)
	require.Equal(t, "Leads", first.TableName)
	require.Equal(t, 4, first.Rows)
	require.Equal(t, 1, first.Found)
	require.Equal(t, 2, first.NotFound)
	require.Equal(t, 1, first.Failed)
	require.InDelta(t, 3.0, first.CreditsUsed, 0.0001)
	require.Equal(t, []models.RunLogColumn{{ID: email, Name: "Work email"}}, first.Columns)
	require.NotNil(t, first.User)
	require.Equal(t, "Alice", first.User.FirstName)
}

func TestListRuns_FiltersAndPaging(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	orgID, wsID := s.workspace()
	alice, bob := s.user("Alice"), s.user("Bob")
	leads := s.table(wsID, "", "Leads")
	accounts := s.table(wsID, "", "Accounts")
	s.job(orgID, leads, alice, "completed", 3*time.Hour, 1000, nil, nil)
	s.job(orgID, leads, bob, "completed", 2*time.Hour, 0, nil, nil)
	s.job(orgID, accounts, alice, "completed", time.Hour, 0, nil, nil)

	runs, total, err := repo.ListRuns(ctx, wsID, models.RunLogFilter{TableID: leads, Limit: 20})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, runs, 2)

	runs, total, err = repo.ListRuns(ctx, wsID, models.RunLogFilter{UserID: alice, Limit: 1})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, runs, 1)
	require.Equal(t, "Accounts", runs[0].TableName)

	runs, total, err = repo.ListRuns(ctx, wsID, models.RunLogFilter{UserID: alice, Limit: 1, Offset: 5})
	require.NoError(t, err)
	require.Equal(t, 2, total, "total survives paging past the end")
	require.Empty(t, runs)

	runs, total, err = repo.ListRuns(ctx, wsID, models.RunLogFilter{BilledOnly: true, Limit: 20})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.InDelta(t, 1.0, runs[0].CreditsUsed, 0.0001)
}

func TestTrash_ListAndRestoreWorkbook(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()
	since := time.Now().Add(-TrashRetention)

	_, wsID := s.workspace()
	_, otherWS := s.workspace()
	wb := s.workbook(wsID, "Q4 Leads")
	kept := s.table(wsID, wb, "Leads")
	early := s.table(wsID, wb, "Scratch")
	loose := s.table(wsID, "", "Loose")
	col := s.column(kept, "email", "", "")
	s.workbook(otherWS, "Not mine")

	// "Scratch" was deleted a day before the workbook; "Loose" is a table outside any workbook.
	_, deleteErr := repo.DeleteTable(ctx, early, wsID, false)
	require.NoError(t, deleteErr)
	s.exec(`UPDATE "TableInstance" SET "deletedAt" = "deletedAt" - interval '1 day' WHERE id = ?`, early)
	_, deleteErr = repo.DeleteTable(ctx, loose, wsID, false)
	require.NoError(t, deleteErr)
	_, deleteErr = repo.BulkDeleteWorkbooks(ctx, []string{wb}, wsID)
	require.NoError(t, deleteErr)
	// Someone reuses the freed name before the restore.
	s.workbook(wsID, "Q4 Leads")
	// A workbook deleted 31 days ago is past the window.
	old := s.workbook(wsID, "Ancient")
	s.exec(`UPDATE "Workbook" SET "deletedAt" = now() - interval '31 days' WHERE id = ?`, old)

	items, err := repo.ListTrash(ctx, wsID, since)
	require.NoError(t, err)
	require.Len(t, items, 2, "workbook and loose table; tables inside the deleted workbook and old items are hidden")
	byID := map[string]models.TrashItem{}
	for _, it := range items {
		byID[it.ID] = it
	}
	require.Equal(t, "workbook", byID[wb].Type)
	require.Equal(t, "Q4 Leads", byID[wb].Name, "delete suffix stripped")
	require.Equal(t, 1, byID[wb].TableCount, "only the table deleted with the workbook")
	require.WithinDuration(t, byID[wb].DeletedAt.Add(TrashRetention), byID[wb].PurgeAt, time.Second)
	require.Equal(t, "table", byID[loose].Type)
	require.Nil(t, byID[loose].WorkbookID)

	other, err := repo.ListTrash(ctx, otherWS, since)
	require.NoError(t, err)
	require.Empty(t, other)

	// Restore from the wrong workspace or past the window fails.
	require.ErrorIs(t, repo.RestoreWorkbook(ctx, wb, otherWS, since), gorm.ErrRecordNotFound)
	require.ErrorIs(t, repo.RestoreWorkbook(ctx, old, wsID, since), gorm.ErrRecordNotFound)

	require.NoError(t, repo.RestoreWorkbook(ctx, wb, wsID, since))
	restored, err := repo.GetWorkbookByID(ctx, wb, wsID)
	require.NoError(t, err)
	require.Equal(t, "Q4 Leads 1", restored.Name, "freed name was reused, so the restore gets a new one")

	live := map[string]bool{}
	for _, id := range []string{kept, early, col} {
		var n int64
		db.Raw(`SELECT (SELECT count(*) FROM "TableInstance" WHERE id = ? AND "deletedAt" IS NULL) +
		               (SELECT count(*) FROM "TableColumn" WHERE id = ? AND "deletedAt" IS NULL)`, id, id).Scan(&n)
		live[id] = n == 1
	}
	require.True(t, live[kept], "table deleted with the workbook is back")
	require.True(t, live[col], "its columns were never deleted")
	require.False(t, live[early], "table deleted before the workbook stays deleted")

	require.ErrorIs(t, repo.RestoreWorkbook(ctx, wb, wsID, since), gorm.ErrRecordNotFound, "a live workbook is not in the trash")
}

func TestGetActionFillRates_WorkspaceAndGlobal(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()
	since := time.Now().Add(-90 * 24 * time.Hour)

	_, wsA := s.workspace()
	_, wsB := s.workspace()
	findEmail := s.action("Find email")

	tableA := s.table(wsA, "", "A")
	colA := s.column(tableA, "Email", findEmail, "")
	childA := s.column(tableA, "Email status", findEmail, colA)
	for i, st := range []struct{ status, value string }{
		{"completed", "a@x.com"}, {"completed", "b@x.com"}, {"completed", ""}, {"not_found", ""}, {"failed", ""}, {"idle", ""},
	} {
		r := s.row(tableA)
		s.cell(r, colA, "", st.status, st.value)
		if i == 0 {
			s.cell(r, childA, "", "completed", "valid") // child columns never count
		}
	}
	// An old cell outside the window.
	old := s.row(tableA)
	s.cell(old, colA, "", "completed", "z@x.com")
	s.exec(`UPDATE "CellData" SET "updatedAt" = now() - interval '91 days' WHERE "rowId" = ?`, old)

	tableB := s.table(wsB, "", "B")
	colB := s.column(tableB, "Email", findEmail, "")
	for _, v := range []string{"c@x.com", "d@x.com"} {
		s.cell(s.row(tableB), colB, "", "completed", v)
	}

	got, err := repo.GetActionFillRates(ctx, wsA, since, 1)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, findEmail, got[0].ActionID)
	require.Equal(t, "Find email", got[0].ActionName)
	require.Equal(t, 5, got[0].Attempts)
	require.Equal(t, 2, got[0].Found)
	require.Equal(t, 2, got[0].NotFound)
	require.Equal(t, 1, got[0].Failed)
	require.InDelta(t, 0.5, got[0].FillRate, 0.0001)

	global, err := repo.GetActionFillRates(ctx, "", since, 1)
	require.NoError(t, err)
	var mine *models.ActionFillRate
	for i := range global {
		if global[i].ActionID == findEmail {
			mine = &global[i]
		}
	}
	require.NotNil(t, mine)
	require.Equal(t, 4, mine.Found)
	require.InDelta(t, 4.0/6.0, mine.FillRate, 0.0001)

	none, err := repo.GetActionFillRates(ctx, wsA, since, 6)
	require.NoError(t, err)
	require.Empty(t, none, "below the minimum attempts")
}

func TestGetUsageByColumn_GroupsByTableAndAction(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	orgID, wsID := s.workspace()
	otherOrg, otherWS := s.workspace()
	findEmail, findPhone := s.action("Find email"), s.action("Find phone")
	leads := s.table(wsID, "", "Leads")
	emailCol := s.column(leads, "Work email", findEmail, "")
	s.column(leads, "Email status", findEmail, emailCol) // child column, not listed
	s.column(leads, "Phone", findPhone, "")
	otherTable := s.table(otherWS, "", "Other")

	usage := func(org, ws, table, action string, units int, ago time.Duration) {
		s.exec(`INSERT INTO "CustomerUsageEvent" (id, "orgId", "workspaceId", "tableId", "actionId", "metricKey", units, "eventTime", "updatedAt")
			VALUES (?, ?, ?, ?, ?, 'credits', ?, now() - ?::interval, now())`,
			uuid.NewString(), org, ws, table, action, units, fmt.Sprintf("%d seconds", int(ago.Seconds())))
	}
	usage(orgID, wsID, leads, findEmail, 3000, time.Hour)
	usage(orgID, wsID, leads, findEmail, 2000, time.Minute)
	usage(orgID, wsID, leads, findPhone, 1000, 48*time.Hour)
	usage(otherOrg, otherWS, otherTable, findEmail, 9000, time.Minute)

	rows, err := repo.GetUsageByColumn(ctx, wsID, time.Time{}, time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, leads, rows[0].TableID)
	require.Equal(t, "Find email", deref(rows[0].ActionName))
	require.Equal(t, 2, rows[0].EventCount)
	require.InDelta(t, 5000, rows[0].TotalUnits, 0.001)
	require.Equal(t, []models.RunLogColumn{{ID: emailCol, Name: "Work email"}}, rows[0].Columns)

	recent, err := repo.GetUsageByColumn(ctx, wsID, time.Now().Add(-24*time.Hour), time.Time{})
	require.NoError(t, err)
	require.Len(t, recent, 1, "phone usage is older than the window")
}

func TestRestoreTable_RefusesExpiredAndPreviewTables(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	_, wsID := s.workspace()
	expired := s.table(wsID, "", "Old")
	preview := s.table(wsID, "", "Preview")
	s.exec(`UPDATE "TableInstance" SET "deletedAt" = now() - interval '31 days' WHERE id = ?`, expired)
	s.exec(`UPDATE "TableInstance" SET "deletedAt" = now(), "isPreview" = true WHERE id = ?`, preview)

	require.ErrorIs(t, repo.RestoreTable(ctx, expired, wsID), gorm.ErrRecordNotFound)
	require.ErrorIs(t, repo.RestoreTable(ctx, preview, wsID), gorm.ErrRecordNotFound)
}

func TestQA13RestoreTableRequiresLiveWorkbook(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	_, wsID := s.workspace()
	workbookID := s.workbook(wsID, "Parent")
	tableID := s.table(wsID, workbookID, "Leads")
	columnID := s.column(tableID, "email", "", "")
	_, deleteErr := repo.DeleteTable(ctx, tableID, wsID, false)
	require.NoError(t, deleteErr)
	_, err := repo.DeleteWorkbook(ctx, workbookID, wsID)
	require.NoError(t, err)

	require.ErrorIs(t, repo.RestoreTable(ctx, tableID, wsID), gorm.ErrRecordNotFound)
	var visibleColumns int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM "TableColumn" WHERE id = ? AND "deletedAt" IS NULL`, columnID).Scan(&visibleColumns).Error)
	require.Zero(t, visibleColumns)
}

func TestQA13ConcurrentRestoreAndWorkbookDeletion(t *testing.T) {
	for _, bulk := range []bool{false, true} {
		name := "single"
		if bulk {
			name = "bulk"
		}
		t.Run(name, func(t *testing.T) {
			db := openTestPool(t)
			s := wave4Seed{t, db}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			orgID, wsID := s.workspace()
			t.Cleanup(func() { _ = db.Exec(`DELETE FROM "Organization" WHERE id = ?`, orgID).Error })
			workbookID := s.workbook(wsID, "Parent")
			tableID := s.table(wsID, workbookID, "Leads")
			_, deleteErr := newTestRepo(db).DeleteTable(ctx, tableID, wsID, false)
			require.NoError(t, deleteErr)

			restore := db.WithContext(ctx).Begin()
			require.NoError(t, restore.Error)
			defer restore.Rollback()
			require.NoError(t, newTestRepo(restore).RestoreTable(ctx, tableID, wsID))

			deletion := db.WithContext(ctx).Begin()
			require.NoError(t, deletion.Error)
			var pid int
			require.NoError(t, deletion.Raw("SELECT pg_backend_pid()").Scan(&pid).Error)
			finished := make(chan error, 1)
			go func() {
				defer deletion.Rollback()
				repo := newTestRepo(deletion)
				var err error
				if bulk {
					_, err = repo.BulkDeleteWorkbooks(ctx, []string{workbookID}, wsID)
				} else {
					_, err = repo.DeleteWorkbook(ctx, workbookID, wsID)
				}
				if err == nil {
					err = deletion.Commit().Error
				}
				finished <- err
			}()
			require.Eventually(t, func() bool {
				var waiting bool
				return db.Raw("SELECT cardinality(pg_blocking_pids(?)) > 0", pid).Scan(&waiting).Error == nil && waiting
			}, 5*time.Second, 10*time.Millisecond)
			require.NoError(t, restore.Commit().Error)
			require.NoError(t, <-finished)
			var live int64
			require.NoError(t, db.Raw(`SELECT count(*) FROM "TableInstance" WHERE id = ? AND "deletedAt" IS NULL`, tableID).Scan(&live).Error)
			require.Zero(t, live)
		})
	}
}

func TestColumnNames_OnlyOwnWorkspace(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	ctx := context.Background()

	_, wsID := s.workspace()
	_, otherWS := s.workspace()
	mine := s.column(s.table(wsID, "", "Mine"), "Mine col", "", "")
	foreign := s.column(s.table(otherWS, "", "Theirs"), "Secret column name", "", "")

	names, err := repo.columnNames(ctx, wsID, []string{mine, foreign})
	require.NoError(t, err)
	require.Equal(t, "Mine col", names[mine])
	require.NotContains(t, names, foreign, "another workspace's column name must not be returned")
}

func TestDeleteWorkbookCancelsOnlyActiveJobs(t *testing.T) {
	for _, bulk := range []bool{false, true} {
		t.Run(fmt.Sprintf("bulk=%t", bulk), func(t *testing.T) {
			db := openTestDB(t)
			repo := newTestRepo(db)
			s := wave4Seed{t, db}
			org, ws := s.workspace()
			user := s.user("Admin")
			wb := s.workbook(ws, "Leads")
			tbl := s.table(ws, wb, "People")
			other := s.table(ws, "", "Other")
			job := func(table, status string) string { return s.job(org, table, user, status, 0, 0, nil, nil) }
			queued, running, completed, unrelated := job(tbl, "queued"), job(tbl, "running"), job(tbl, "completed"), job(other, "running")
			row := s.row(tbl)
			s.cell(row, s.column(tbl, "email", "", ""), queued, "queued", "")
			wantCancelled := []string{queued, running}
			ctx := context.Background()
			var cancelled []string
			var err error
			if bulk {
				second := s.workbook(ws, "Accounts")
				wantCancelled = append(wantCancelled, job(s.table(ws, second, "Companies"), "queued"))
				cancelled, err = repo.BulkDeleteWorkbooks(ctx, []string{wb, second}, ws)
			} else {
				cancelled, err = repo.DeleteWorkbook(ctx, wb, ws)
			}
			require.NoError(t, err)
			require.ElementsMatch(t, wantCancelled, cancelled)
			var released bool
			require.NoError(t, db.Raw(`SELECT "processingStatus" = 'idle' AND "jobId" IS NULL FROM "CellData" WHERE "rowId" = ?`, row).Scan(&released).Error)
			require.True(t, released)
			for id, want := range map[string]string{queued: "cancelled", running: "cancelled", completed: "completed", unrelated: "running"} {
				var status string
				require.NoError(t, db.Raw(`SELECT status FROM "JobQueue" WHERE id = ?`, id).Scan(&status).Error)
				require.Equal(t, want, status)
			}
		})
	}
}

func TestQA14DeletionStopsJobsAndWebhooksInTheSameTransaction(t *testing.T) {
	for _, mode := range []string{"table", "workbook", "bulk"} {
		t.Run(mode, func(t *testing.T) {
			db := openTestDB(t)
			s := wave4Seed{t, db}
			repo := newTestRepo(db)
			ctx := context.Background()
			org, ws := s.workspace()
			user := s.user("Admin")
			workbookID := s.workbook(ws, "Leads")
			otherWorkbookID := s.workbook(ws, "Other")
			tableID := s.table(ws, workbookID, "People")
			otherTableID := s.table(ws, otherWorkbookID, "Companies")
			newWork := func(table string) (string, string) {
				column := s.column(table, "webhook", "", "")
				webhook := &models.WebhookConfig{
					TableInstanceID: table, ColumnID: column, WorkspaceID: ws,
					Type: models.WebhookDirectionIncoming, Method: models.HTTPMethodPost,
					OrganizationID: org, CreatedByUserID: user,
				}
				require.NoError(t, db.Create(webhook).Error)
				job := s.job(org, table, user, "running", 0, 0, nil, nil)
				return webhook.ID, job
			}
			webhookID, jobID := newWork(tableID)
			otherWebhookID, otherJobID := newWork(otherTableID)
			var cancelled []string
			var err error
			switch mode {
			case "table":
				cancelled, err = repo.DeleteTable(ctx, tableID, ws, false)
			case "workbook":
				cancelled, err = repo.DeleteWorkbook(ctx, workbookID, ws)
			case "bulk":
				cancelled, err = repo.BulkDeleteWorkbooks(ctx, []string{workbookID}, ws)
			}
			require.NoError(t, err)
			require.Equal(t, []string{jobID}, cancelled)
			newEvent := func(endpoint string) *models.WebhookEvent {
				return &models.WebhookEvent{ID: uuid.NewString(), WebhookConfigID: endpoint, Payload: map[string]string{"source": "qa"}, Status: models.WebhookEventStatusProcessing}
			}
			require.ErrorIs(t, repo.CreateWebhookEvent(ctx, newEvent(webhookID)), ErrWebhookDestinationInactive)
			require.NoError(t, repo.CreateWebhookEvent(ctx, newEvent(otherWebhookID)))

			for id, want := range map[string]bool{webhookID: false, otherWebhookID: true} {
				var active bool
				require.NoError(t, db.Raw(`SELECT "isActive" FROM "WebhookConfig" WHERE id = ?`, id).Scan(&active).Error)
				require.Equal(t, want, active)
			}
			for id, want := range map[string]string{jobID: "cancelled", otherJobID: "running"} {
				var status string
				require.NoError(t, db.Raw(`SELECT status FROM "JobQueue" WHERE id = ?`, id).Scan(&status).Error)
				require.Equal(t, want, status)
			}
		})
	}
}

func TestCreateJobQueueDoesNotEnqueueAfterTableDeletion(t *testing.T) {
	db := openTestPool(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	org, ws := s.workspace()
	table := s.table(ws, "", "Queue race")
	t.Cleanup(func() { _ = db.Exec(`DELETE FROM "Organization" WHERE id = ?`, org).Error })

	deleteTx := db.Begin()
	require.NoError(t, deleteTx.Error)
	t.Cleanup(func() { _ = deleteTx.Rollback().Error })
	require.NoError(t, deleteTx.Exec(`UPDATE "TableInstance" SET "deletedAt" = now() WHERE id = ?`, table).Error)

	job := &models.JobQueue{
		OrganizationID:  org,
		TableInstanceID: table,
		JobType:         "test",
		TargetType:      models.JobTargetTypeTable,
		Status:          "queued",
	}
	enqueueDone := make(chan error, 1)
	enqueueStarted := make(chan struct{})
	go func() {
		close(enqueueStarted)
		enqueueDone <- repo.CreateJobQueue(context.Background(), job)
	}()
	<-enqueueStarted

	select {
	case err := <-enqueueDone:
		require.Error(t, err, "enqueue must wait for the table deletion transaction")
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, deleteTx.Commit().Error)

	select {
	case err := <-enqueueDone:
		require.Error(t, err, "a deleted table must not receive a queued job")
	case <-time.After(5 * time.Second):
		t.Fatal("enqueue remained blocked after the deletion committed")
	}
	var count int64
	require.NoError(t, db.Model(&models.JobQueue{}).Where(`"tableInstanceId" = ?`, table).Count(&count).Error)
	require.Zero(t, count)
}

func TestCreateTableColumnTouchesOnlyParentWorkbook(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	s := wave4Seed{t, db}
	_, ws := s.workspace()
	wb, other := s.workbook(ws, "Leads"), s.workbook(ws, "Other")
	tbl := s.table(ws, wb, "People")
	ctx := context.Background()
	updated := func(id string) time.Time {
		w, err := repo.GetWorkbookByID(ctx, id, ws)
		require.NoError(t, err)
		return w.UpdatedAt
	}
	before, unchanged := updated(wb), updated(other)
	require.NoError(t, repo.CreateTableColumn(ctx, &models.TableColumn{ID: uuid.NewString(), TableInstanceID: tbl, ColumnName: "email", DisplayName: "Email", ColumnType: "static"}))
	require.True(t, updated(wb).After(before))
	require.Equal(t, unchanged, updated(other))

	before = updated(wb)
	require.NoError(t, repo.BulkCreateTableColumns(ctx, []models.TableColumn{{ID: uuid.NewString(), TableInstanceID: tbl, ColumnName: "phone", DisplayName: "Phone", ColumnType: "static"}}))
	require.True(t, updated(wb).After(before), "bulk column creation must also update Last edited")
	require.Equal(t, unchanged, updated(other))
}
