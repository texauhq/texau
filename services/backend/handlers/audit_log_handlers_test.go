package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// auditLogHandlerService records the GetAuditLogs call. The embedded interface is nil: any
// other method panics.
type auditLogHandlerService struct {
	services.Service
	logs    []models.AuditLog
	total   int
	err     error
	filters map[string]interface{}
	limit   int
	offset  int
}

func (s *auditLogHandlerService) GetAuditLogs(_ context.Context, filters map[string]interface{}, limit, offset int) ([]models.AuditLog, int, error) {
	s.filters, s.limit, s.offset = filters, limit, offset
	return s.logs, s.total, s.err
}

func serveAdminAuditLogs(t *testing.T, svc *auditLogHandlerService, query string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit-logs"+query, nil)
	newLocalAuthHandler(svc).AdminListAuditLogs(ctx)
	return w
}

func TestAdminListAuditLogs_IncludesRowsWithoutWorkspace(t *testing.T) {
	email := "ada@example.com"
	svc := &auditLogHandlerService{
		logs: []models.AuditLog{
			{ID: "a1", EventType: models.EventTypeUserLogin, AffectedUserEmail: &email, Status: "success", CreatedAt: time.Now()},
			{ID: "a2", EventType: models.EventTypeWorkspaceCreation, WorkspaceID: new(string), Status: "success", CreatedAt: time.Now()},
		},
		total: 2,
	}

	w := serveAdminAuditLogs(t, svc, "")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "", svc.filters["workspaceId"], "no workspace filter unless the caller sets one")
	var body struct {
		Data       []map[string]interface{} `json:"data"`
		Message    string                   `json:"message"`
		Pagination map[string]float64       `json:"pagination"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Data, 2)
	assert.Equal(t, "user_login", body.Data[0]["eventType"])
	assert.NotContains(t, body.Data[0], "workspaceId")
	assert.Equal(t, "Audit logs fetched successfully", body.Message)
	assert.Equal(t, map[string]float64{"page": 1, "limit": 50, "total": 2, "totalPages": 1}, body.Pagination)
}

func TestAdminListAuditLogs_PassesFilters(t *testing.T) {
	svc := &auditLogHandlerService{}
	const user = "2f1f0b1e-8c52-4b25-9a1d-1f6a0c9f8a11"
	const workspace = "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22"

	w := serveAdminAuditLogs(t, svc, "?action=user_login&userId="+user+"&workspaceId="+workspace+
		"&from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z&page=3&limit=10")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "user_login", svc.filters["eventType"])
	assert.Equal(t, user, svc.filters["userId"])
	assert.Equal(t, workspace, svc.filters["workspaceId"])
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), svc.filters["createdFrom"])
	assert.Equal(t, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), svc.filters["createdTo"])
	assert.Equal(t, 10, svc.limit)
	assert.Equal(t, 20, svc.offset)
}

func TestAdminListAuditLogs_LimitIsCapped(t *testing.T) {
	cases := map[string]int{"": 50, "?limit=0": 50, "?limit=200": 200, "?limit=1000": 200}
	for query, want := range cases {
		svc := &auditLogHandlerService{}
		w := serveAdminAuditLogs(t, svc, query)
		require.Equal(t, http.StatusOK, w.Code, query)
		assert.Equal(t, want, svc.limit, "query %q", query)
	}
}

func TestAdminListAuditLogs_RejectsBadInput(t *testing.T) {
	for _, query := range []string{"?from=yesterday", "?to=2026-01-01", "?userId=not-a-uuid", "?workspaceId=x"} {
		svc := &auditLogHandlerService{}
		w := serveAdminAuditLogs(t, svc, query)
		assert.Equal(t, http.StatusBadRequest, w.Code, query)
		assert.Nil(t, svc.filters, "service must not run for %q", query)
	}
}

func TestAdminListAuditLogs_ServiceErrorIs500(t *testing.T) {
	w := serveAdminAuditLogs(t, &auditLogHandlerService{err: errors.New("db down")}, "")
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// serveWorkspaceAuditLogs returns the one invite row the workspace endpoint serves to role,
// and the filters the handler passed to the service.
func serveWorkspaceAuditLogs(t *testing.T, role, query string) (map[string]interface{}, map[string]interface{}) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	email, msg := "invitee@example.com", "Ann invited invitee@example.com to join workspace W"
	inviteeID := "11111111-1111-1111-1111-111111111111"
	svc := &auditLogHandlerService{
		logs: []models.AuditLog{{
			ID: "a1", EventType: models.EventTypeWorkspaceMemberInvited, AffectedUserEmail: &email, Message: &msg,
			AffectedUserID: &inviteeID,
			Details:        []byte(`{"InviteeEmail":"invitee@example.com","InviteID":"tok-123","Role":"viewer"}`),
			Status:         "success",
		}},
		total: 1,
	}
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws1/audit-logs"+query, nil)
	ctx.Params = gin.Params{{Key: "workspaceId", Value: "ws1"}}
	ctx.Set("workspace_id", "ws1")
	ctx.Set("membership_role", role)
	newLocalAuthHandler(svc).GetAuditLogs(ctx)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Data []map[string]interface{} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Data, 1)
	return body.Data[0], svc.filters
}

func TestGetAuditLogs_RedactsInviteSecretsForViewer(t *testing.T) {
	row, _ := serveWorkspaceAuditLogs(t, string(models.WorkspaceRoleViewer), "")
	assert.NotContains(t, row, "affectedUserEmail")
	assert.NotContains(t, row, "affectedUserId")
	details := row["details"].(map[string]interface{})
	assert.NotContains(t, details, "InviteID")
	assert.NotContains(t, details, "InviteeEmail")
	assert.Equal(t, "viewer", details["Role"])
	assert.NotContains(t, row["message"], "invitee@example.com")
}

func TestGetAuditLogs_AdminSeesFullInviteRow(t *testing.T) {
	row, _ := serveWorkspaceAuditLogs(t, string(models.WorkspaceRoleAdmin), "")
	assert.Equal(t, "invitee@example.com", row["affectedUserEmail"])
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", row["affectedUserId"])
	details := row["details"].(map[string]interface{})
	assert.Equal(t, "tok-123", details["InviteID"])
	assert.Equal(t, "invitee@example.com", details["InviteeEmail"])
}

// A viewer must not confirm an invitee by filtering on the affected user and reading the count.
func TestGetAuditLogs_AffectedUserFilterSkipsInviteRowsForViewer(t *testing.T) {
	invite := []string{models.EventTypeWorkspaceMemberInvited, models.EventTypeWorkspaceInviteLinkRegenerated}
	for _, query := range []string{"?affectedUserEmail=invitee@example.com", "?affectedUserId=11111111-1111-1111-1111-111111111111"} {
		_, filters := serveWorkspaceAuditLogs(t, string(models.WorkspaceRoleViewer), query)
		assert.Equal(t, invite, filters["excludeEventTypes"], query)

		_, filters = serveWorkspaceAuditLogs(t, string(models.WorkspaceRoleAdmin), query)
		assert.NotContains(t, filters, "excludeEventTypes", query)
	}
	_, filters := serveWorkspaceAuditLogs(t, string(models.WorkspaceRoleViewer), "")
	assert.NotContains(t, filters, "excludeEventTypes")
}
