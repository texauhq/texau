package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const (
	testWorkspaceID = "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22"
	testTableID     = "2f1f0b1e-8c52-4b25-9a1d-1f6a0c9f8a11"
)

// wave4Service records calls to the run log, trash, fill rate and usage methods.
// The embedded interface is nil: any other method panics.
type wave4Service struct {
	services.Service
	workspaceID string
	runFilter   models.RunLogFilter
	runs        []models.RunLogEntry
	total       int
	scope       string
}

func (s *wave4Service) ListRuns(_ context.Context, workspaceID string, f models.RunLogFilter) ([]models.RunLogEntry, int, error) {
	s.workspaceID, s.runFilter = workspaceID, f
	return s.runs, s.total, nil
}

func TestListRuns_PassesFiltersAndPaging(t *testing.T) {
	svc := &wave4Service{runs: []models.RunLogEntry{{ID: "r1", Status: "completed", Columns: []models.RunLogColumn{}}}, total: 41}
	w := serveRunLog(t, svc, "?tableId="+testTableID+"&page=3&limit=20")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, testWorkspaceID, svc.workspaceID)
	assert.Equal(t, models.RunLogFilter{TableID: testTableID, Limit: 20, Offset: 40}, svc.runFilter)

	var body struct {
		Data       []map[string]any   `json:"data"`
		Pagination map[string]float64 `json:"pagination"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Data, 1)
	assert.Equal(t, "r1", body.Data[0]["id"])
	assert.Equal(t, map[string]float64{"page": 3, "limit": 20, "total": 41, "totalPages": 3}, body.Pagination)
}

func TestListRuns_DefaultsAndCaps(t *testing.T) {
	svc := &wave4Service{}
	w := serveRunLog(t, svc, "?limit=500")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, models.RunLogFilter{Limit: 100}, svc.runFilter)
	assert.JSONEq(t, `[]`, string(mustField(t, w, "data")))
}

func TestListRuns_RejectsBadIDs(t *testing.T) {
	for _, q := range []string{"?tableId=nope", "?userId=1"} {
		w := serveRunLog(t, &wave4Service{}, q)
		assert.Equal(t, http.StatusBadRequest, w.Code, q)
	}
}

func serveRunLog(t *testing.T, svc *wave4Service, query string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+testWorkspaceID+"/runs"+query, nil)
	ctx.Params = gin.Params{{Key: "workspaceId", Value: testWorkspaceID}}
	newLocalAuthHandler(svc).ListRuns(ctx)
	return w
}

func mustField(t *testing.T, w *httptest.ResponseRecorder, key string) json.RawMessage {
	t.Helper()
	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body[key]
}

func (s *wave4Service) ListTrash(_ context.Context, workspaceID string) ([]models.TrashItem, error) {
	s.workspaceID = workspaceID
	return nil, nil
}

func (s *wave4Service) RestoreWorkbook(_ context.Context, workspaceID, workbookID string) (*models.Workbook, error) {
	s.workspaceID = workspaceID
	return &models.Workbook{ID: workbookID, Name: "Q4"}, nil
}

func serveWave4(t *testing.T, svc *wave4Service, method, target string, params gin.Params, call func(*handler, *gin.Context)) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(method, target, nil)
	ctx.Params = params
	call(newLocalAuthHandler(svc), ctx)
	return w
}

func TestListTrash_ReturnsEmptyList(t *testing.T) {
	svc := &wave4Service{}
	w := serveWave4(t, svc, http.MethodGet, "/trash", gin.Params{{Key: "workspaceId", Value: testWorkspaceID}}, (*handler).ListTrash)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, testWorkspaceID, svc.workspaceID)
	assert.JSONEq(t, `{"items":[],"retentionDays":30}`, w.Body.String())
}

func TestRestoreWorkbook_ValidatesIDs(t *testing.T) {
	svc := &wave4Service{}
	bad := serveWave4(t, svc, http.MethodPut, "/restore", gin.Params{{Key: "workspaceId", Value: testWorkspaceID}, {Key: "workbookId", Value: "x"}}, (*handler).RestoreWorkbook)
	assert.Equal(t, http.StatusBadRequest, bad.Code)

	ok := serveWave4(t, svc, http.MethodPut, "/restore", gin.Params{{Key: "workspaceId", Value: testWorkspaceID}, {Key: "workbookId", Value: testTableID}}, (*handler).RestoreWorkbook)
	require.Equal(t, http.StatusOK, ok.Code, ok.Body.String())
	assert.Equal(t, testWorkspaceID, svc.workspaceID)
	assert.Contains(t, ok.Body.String(), `"name":"Q4"`)
}

func (s *wave4Service) GetActionFillRates(_ context.Context, workspaceID, scope string) ([]models.ActionFillRate, error) {
	s.workspaceID, s.scope = workspaceID, scope
	return nil, nil
}

func TestGetActionFillRates_PassesScope(t *testing.T) {
	svc := &wave4Service{}
	w := serveWave4(t, svc, http.MethodGet, "/fill-rates?scope=global", gin.Params{{Key: "workspaceId", Value: testWorkspaceID}}, (*handler).GetActionFillRates)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "global", svc.scope)
	assert.Equal(t, testWorkspaceID, svc.workspaceID)
	assert.JSONEq(t, `{"scope":"global","windowDays":90,"items":[]}`, w.Body.String())
}
