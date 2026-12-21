package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const runTestTableID = "0b9e3c1a-2f4d-4e5a-8b6c-7d8e9f0a1b2c"

// runServiceMock records the workspace and body the run handlers pass to the service.
type runServiceMock struct {
	services.Service
	workspaceID string
	estimateReq *requests.RunEstimateRequest
}

func (m *runServiceMock) EstimateRun(_ context.Context, _ string, workspaceID string, req *requests.RunEstimateRequest) (*responses.RunEstimateResponse, error) {
	m.workspaceID = workspaceID
	m.estimateReq = req
	return &responses.RunEstimateResponse{WillRun: 2, Skipped: 1, Credits: 1.5, Lookups: []responses.RunEstimateLookup{}}, nil
}

func (m *runServiceMock) GetActiveJobs(_ context.Context, _ string, workspaceID string) (*responses.ActiveJobsResponse, error) {
	m.workspaceID = workspaceID
	return &responses.ActiveJobsResponse{Jobs: []responses.ActiveJob{{JobID: "j1", ColumnIDs: []string{"c1"}}}}, nil
}

func (m *runServiceMock) GetColumnStats(_ context.Context, _ string, workspaceID string) (*responses.ColumnStatsResponse, error) {
	m.workspaceID = workspaceID
	return &responses.ColumnStatsResponse{Columns: map[string]responses.ColumnStat{"c1": {Empty: 3, Failed: 1}}}, nil
}

func newRunTestContext(t *testing.T, method, path string, body interface{}) (*gin.Context, *httptest.ResponseRecorder) {
	c, rec := newTemplateTenancyContext(t, method, path, body)
	c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}}
	return c, rec
}

func TestRunEstimate_UsesValidatedWorkspaceAndReturnsShape(t *testing.T) {
	mock := &runServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := newRunTestContext(t, http.MethodPost, "/api/v1/tables/"+runTestTableID+"/run-estimate",
		map[string]interface{}{"columnIds": []string{"c1"}, "onlyEmpty": true, "statusIn": []string{"failed"}})

	h.RunEstimate(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.workspaceID != "ws-attacker" {
		t.Fatalf("estimate scoped to the wrong workspace: got %q", mock.workspaceID)
	}
	if !mock.estimateReq.OnlyEmpty || len(mock.estimateReq.StatusIn) != 1 {
		t.Fatalf("body not passed through: %+v", mock.estimateReq)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"willRun", "skipped", "credits", "lookups", "aiUsd"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("response misses %q: %s", key, rec.Body.String())
		}
	}
}

func TestRunEstimate_RejectsUnsupportedStatus(t *testing.T) {
	mock := &runServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := newRunTestContext(t, http.MethodPost, "/api/v1/tables/"+runTestTableID+"/run-estimate",
		map[string]interface{}{"statusIn": []string{"completed"}})

	h.RunEstimate(c)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status mismatch: got %d, want 400", rec.Code)
	}
	if mock.estimateReq != nil {
		t.Fatal("service must not be called on an invalid body")
	}
}

func TestGetActiveJobs_UsesValidatedWorkspace(t *testing.T) {
	mock := &runServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := newRunTestContext(t, http.MethodGet, "/api/v1/tables/"+runTestTableID+"/jobs/active", nil)

	h.GetActiveJobs(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.workspaceID != "ws-attacker" {
		t.Fatalf("jobs listed for the wrong workspace: got %q", mock.workspaceID)
	}
	var got struct {
		Jobs []struct {
			JobID     string   `json:"jobId"`
			ColumnIDs []string `json:"columnIds"`
			StartedAt string   `json:"startedAt"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Jobs) != 1 || got.Jobs[0].JobID != "j1" {
		t.Fatalf("unexpected body %s (err %v)", rec.Body.String(), err)
	}
}

func TestGetColumnStats_UsesValidatedWorkspace(t *testing.T) {
	mock := &runServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := newRunTestContext(t, http.MethodGet, "/api/v1/tables/"+runTestTableID+"/column-stats", nil)

	h.GetColumnStats(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.workspaceID != "ws-attacker" {
		t.Fatalf("stats read for the wrong workspace: got %q", mock.workspaceID)
	}
	if want := `{"columns":{"c1":{"empty":3,"failed":1}}}`; rec.Body.String() != want {
		t.Fatalf("body mismatch: got %s, want %s", rec.Body.String(), want)
	}
}
