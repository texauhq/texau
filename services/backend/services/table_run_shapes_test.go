package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// runShapesRepo backs RunTable for the run shapes the web app sends. Action "act-hub" belongs
// to an integration package; hubConnected says whether the workspace has a connection for it.
// Every other action is TexAu provided.
type runShapesRepo struct {
	selectionRunRepo
	hubConnected bool
	assigned     []string // columns that got an accountId assigned
}

func (r *runShapesRepo) GetRowsByIDs(_ context.Context, _, _ string, ids []string) ([]models.TableRow, error) {
	rows := make([]models.TableRow, len(ids))
	for i, id := range ids {
		rows[i] = models.TableRow{ID: id}
	}
	return rows, nil
}

func (r *runShapesRepo) GetColumnsByIDs(_ context.Context, ids []string, _ string) ([]models.TableColumn, error) {
	var out []models.TableColumn
	for _, c := range r.table.Columns {
		for _, id := range ids {
			if c.ID == id {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func (r *runShapesRepo) FilterRowIDsWithCells(_ context.Context, ids []string) ([]string, error) {
	return ids, nil
}

func (r *runShapesRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	pkg := "pkg-texau"
	if id == "act-hub" {
		pkg = "pkg-hub"
	}
	return &models.ActionRegistry{ID: id, PackageID: &pkg}, nil
}

func (r *runShapesRepo) GetPackageByID(_ context.Context, id string) (*models.ActionPackage, error) {
	return &models.ActionPackage{ID: id, DisplayName: id, IsTexauProvided: id == "pkg-texau"}, nil
}

func (r *runShapesRepo) GetWorkspaceIntegrationConnection(_ context.Context, _ string, pkgID string) (*models.WorkspaceApiKey, error) {
	if pkgID == "pkg-texau" {
		return &models.WorkspaceApiKey{ID: "conn-texau"}, nil
	}
	if !r.hubConnected {
		return nil, nil
	}
	return &models.WorkspaceApiKey{ID: "conn-hub"}, nil
}

func (r *runShapesRepo) UpdateTableColumn(_ context.Context, columnID string, updates map[string]interface{}) error {
	if _, ok := updates["accountId"]; ok {
		r.assigned = append(r.assigned, columnID)
	}
	return nil
}

// runShapesTable: src (static) | hub (integration, no account) | ai (auto-trigger as given)
// | after | wf (waterfall parent) with provider p1.
func runShapesTable(autoTrigger bool) *models.TableInstance {
	act := func(id string) *string { return &id }
	aiCfg := []byte(`{"prompt_id":"p","run_settings":{"auto_trigger":false}}`)
	if autoTrigger {
		aiCfg = []byte(`{"prompt_id":"p","run_settings":{"auto_trigger":true}}`)
	}
	group := "wg-1"
	parent := "wf"
	return &models.TableInstance{
		ID: "t1", WorkspaceID: "ws1", IsActive: true,
		Columns: []models.TableColumn{
			{ID: "src", ColumnType: "static", DisplayName: "Source"},
			{ID: "hub", ColumnType: "processor", DisplayName: "HubSpot", ActionID: act("act-hub")},
			{ID: "ai", ColumnType: "processor", DisplayName: "AI", ActionID: act("act-ai"), ProcessorConfig: aiCfg},
			{ID: "after", ColumnType: "processor", DisplayName: "After", ActionID: act("act-ai")},
			{ID: "p1", ColumnType: "processor", DisplayName: "Provider", ActionID: act("act-ai"), WaterfallGroupID: &group, ParentColumnID: &parent},
			{ID: "wf", ColumnType: "derived", DisplayName: "Waterfall", WaterfallGroupID: &group,
				WaterfallGroup: &models.WaterfallGroup{ID: group}},
		},
	}
}

func newRunShapesService(autoTrigger, hubConnected bool) (*service, *runShapesRepo) {
	table := runShapesTable(autoTrigger)
	repo := &runShapesRepo{
		selectionRunRepo: selectionRunRepo{
			runSelectionRepo: runSelectionRepo{rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}}},
			table:            table,
			loaded:           []models.TableRow{{ID: "r1"}, {ID: "r2"}},
			allIDs:           []string{"r1", "r2"},
		},
		hubConnected: hubConnected,
	}
	svc := newSelectionRunService(&repo.selectionRunRepo)
	svc.repo = repo
	return svc, repo
}

func runShapeRequest(target requests.JobTargetType, rows []string, cols ...string) *requests.RunTableRequest {
	return &requests.RunTableRequest{
		OrganizationID: "00000000-0000-4000-8000-0000000000aa",
		TargetType:     target,
		RowIDs:         rows,
		ColumnIDs:      cols,
		JobType:        "manual",
	}
}

// Every run shape the web app sends, on a table whose upstream integration column has no
// connection. Column and cell runs never needed that connection (the column does not run) and
// must keep working; row and table runs run it and keep refusing without it.
func TestRunTable_WebRunShapesStillWork(t *testing.T) {
	type shape struct {
		name    string
		req     *requests.RunTableRequest
		hubRuns bool // the workflow executes the hub column
	}
	shapes := []shape{
		{"single column", runShapeRequest(requests.JobTargetTypeColumn, nil, "ai"), false},
		{"single column, later", runShapeRequest(requests.JobTargetTypeColumn, nil, "after"), false},
		{"selected columns", runShapeRequest(requests.JobTargetTypeColumn, nil, "ai", "after"), false},
		{"waterfall parent", runShapeRequest(requests.JobTargetTypeColumn, nil, "wf"), false},
		{"cell", runShapeRequest(requests.JobTargetTypeCell, []string{"r1"}, "ai"), false},
		{"row", runShapeRequest(requests.JobTargetTypeRow, []string{"r1"}), true},
		{"table", runShapeRequest(requests.JobTargetTypeTable, nil), true},
	}
	for _, autoTrigger := range []bool{false, true} {
		for _, sh := range shapes {
			name := sh.name
			if autoTrigger {
				name += ", auto-trigger"
			}
			t.Run(name, func(t *testing.T) {
				svc, repo := newRunShapesService(autoTrigger, false)
				req := *sh.req
				_, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", &req)
				// A hub column without a connection is left out (failed cells), the others run.
				require.NoError(t, err)
				require.Empty(t, repo.assigned, "no account assigned to columns that do not run")

				svc, repo = newRunShapesService(autoTrigger, true)
				req = *sh.req
				_, err = svc.RunTable(context.Background(), "t1", "user-1", "ws1", &req)
				require.NoError(t, err)
				if sh.hubRuns {
					require.Equal(t, []string{"hub"}, repo.assigned)
				} else {
					require.Empty(t, repo.assigned)
				}
			})
		}
	}
}
