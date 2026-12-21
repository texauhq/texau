package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const (
	deleteRowsWorkspaceID = "11111111-1111-4111-8111-111111111111"
	deleteRowsTableID     = "22222222-2222-4222-8222-222222222222"
	deleteRowsRowID       = "33333333-3333-4333-8333-333333333333"
)

// deleteRowsServiceMock records the selection the handler forwards. The embedded
// Service is nil so an unexpected method panics.
type deleteRowsServiceMock struct {
	services.Service
	calls       int
	workspaceID string
	tableID     string
	sel         *requests.RowSelection
}

func (m *deleteRowsServiceMock) DeleteTableRowsFromWorkspace(_ context.Context, workspaceID string, tableID string, sel *requests.RowSelection) (map[string]interface{}, error) {
	m.calls++
	m.workspaceID = workspaceID
	m.tableID = tableID
	m.sel = sel
	result := map[string]interface{}{"deletedCount": 0}
	if sel != nil && sel.Mode == "ids" {
		result["deletedCount"] = len(sel.RowIDs)
		result["rowIds"] = append([]string(nil), sel.RowIDs...)
	}
	return result, nil
}

func deleteRowsContext(t *testing.T, body string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/"+deleteRowsWorkspaceID+"/tables/"+deleteRowsTableID+"/rows", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Params = gin.Params{
		{Key: "workspaceId", Value: deleteRowsWorkspaceID},
		{Key: "tableId", Value: deleteRowsTableID},
	}
	return c, rec
}

func TestDeleteTableRowsFromWorkspace_RejectsBodyWithBothRowIDsAndSelection(t *testing.T) {
	mock := &deleteRowsServiceMock{}
	h := newTemplateTenancyHandler(mock)
	body := `{"rowIds":["` + deleteRowsRowID + `"],"selection":{"mode":"all"}}`
	c, rec := deleteRowsContext(t, body)

	h.DeleteTableRowsFromWorkspace(c)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status mismatch: got %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.calls != 0 {
		t.Fatal("service must not be called when rowIds and selection are both set")
	}
	if !strings.Contains(rec.Body.String(), "exactly one of rowIds or selection") {
		t.Fatalf("body %s does not say exactly one of rowIds or selection is required", rec.Body.String())
	}
}

func TestDeleteTableRowsFromWorkspace_RejectsBodyWithNeitherRowIDsNorSelection(t *testing.T) {
	mock := &deleteRowsServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := deleteRowsContext(t, `{}`)

	h.DeleteTableRowsFromWorkspace(c)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status mismatch: got %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.calls != 0 {
		t.Fatal("service must not be called when the body has neither rowIds nor selection")
	}
	if !strings.Contains(rec.Body.String(), "exactly one of rowIds or selection") {
		t.Fatalf("body %s does not say exactly one of rowIds or selection is required", rec.Body.String())
	}
}

func TestDeleteTableRowsFromWorkspace_SelectionAllIsAccepted(t *testing.T) {
	mock := &deleteRowsServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := deleteRowsContext(t, `{"selection":{"mode":"all"}}`)

	h.DeleteTableRowsFromWorkspace(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.calls != 1 {
		t.Fatalf("service calls = %d, want 1", mock.calls)
	}
	if mock.sel == nil || mock.sel.Mode != "all" || len(mock.sel.RowIDs) != 0 {
		t.Fatalf("handler forwarded %#v", mock.sel)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["rowIds"]; ok {
		t.Fatalf("all mode response includes rowIds: %s", rec.Body.String())
	}
}

func TestDeleteTableRowsFromWorkspace_OldRowIDsBodyStillReturnsRowIDs(t *testing.T) {
	mock := &deleteRowsServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := deleteRowsContext(t, `{"rowIds":["`+deleteRowsRowID+`"]}`)

	h.DeleteTableRowsFromWorkspace(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.calls != 1 {
		t.Fatalf("service calls = %d, want 1", mock.calls)
	}
	if mock.sel == nil || mock.sel.Mode != "ids" || len(mock.sel.RowIDs) != 1 || mock.sel.RowIDs[0] != deleteRowsRowID {
		t.Fatalf("handler forwarded %#v", mock.sel)
	}
	var got struct {
		DeletedCount int      `json:"deletedCount"`
		RowIDs       []string `json:"rowIds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.DeletedCount != 1 || len(got.RowIDs) != 1 || got.RowIDs[0] != deleteRowsRowID {
		t.Fatalf("response %#v", got)
	}
}
