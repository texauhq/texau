package router

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func (*adminRouteService) CreateExportCSVJob(_ context.Context, req requests.CreateExportRequest) (*models.ExportCSVJob, error) {
	return &models.ExportCSVJob{ID: "job", TableInstanceID: req.TableID}, nil
}

func (*adminRouteService) GetExportCSVJob(_ context.Context, id, workspaceID, userID string) (*models.ExportCSVJob, error) {
	if userID != "viewer" {
		return nil, errors.New("unexpected caller")
	}
	url := "https://example.test/data.csv"
	return &models.ExportCSVJob{ID: id, WorkspaceID: workspaceID, DownloadURL: &url}, nil
}

func TestReadOnlyCSVExport(t *testing.T) {
	const ws = "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22"
	const table = "2f1f0b1e-8c52-4b25-9a1d-1f6a0c9f8a11"
	const job = "5b0c6a8e-3d2f-4e71-9c4a-8f1e2d3c4b5a"
	wb := "book"
	now := time.Now()
	user := &models.User{ID: "viewer", Email: "viewer@example.test", Role: "user", EmailVerifiedAt: &now}
	engine, _, repo := newAdminUserRouteRouterWithRepo(t, user)
	member := &models.WorkspaceMember{UserID: user.ID, Role: models.WorkspaceRoleViewer}
	repo.On("GetWorkspaceEntitlement", mock.Anything, ws).Return(&models.WorkspaceEntitlement{}, nil).Maybe()
	repo.On("GetWorkspaceFields", mock.Anything, ws, "id", "orgId", "isReadOnly").Return(&models.Workspace{ID: ws, IsReadOnly: true}, nil).Maybe()
	repo.On("GetWorkspaceMemberWithWorkspace", mock.Anything, ws, user.ID).Return(member, "org", nil).Times(3)
	repo.On("GetWorkspaceMemberWithWorkspace", mock.Anything, ws, user.ID).Return(nil, "", errors.New("not a member"))
	repo.On("GetTableByID", mock.Anything, table, ws).Return(&models.TableInstance{WorkbookID: &wb}, nil)
	repo.On("GetWorkbookByID", mock.Anything, wb, ws).Return(&models.Workbook{ID: wb}, nil)
	repo.On("GetWorkbookMember", mock.Anything, wb, user.ID).Return(&models.WorkbookMember{Role: models.WorkspaceRoleViewer}, nil).Once()
	repo.On("GetWorkbookMember", mock.Anything, wb, user.ID).Return(nil, nil)
	repo.On("CountWorkbookMembers", mock.Anything, wb).Return(int64(1), nil)
	serve := func(method, path string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tokenFor(t, user.ID))
		req.Header.Set("X-Workspace-Id", ws)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		require.Equal(t, want, rec.Code, rec.Body.String())
		return rec.Body.String()
	}
	const create = "tables/" + table + "/export"
	require.Contains(t, serve(http.MethodPost, create, 200), table)
	require.Contains(t, serve(http.MethodGet, "exports/"+job, 200), "data.csv")
	serve(http.MethodPost, create, 403)
	serve(http.MethodPost, create, 403)
	serve(http.MethodGet, "exports/"+job, 403)
}
