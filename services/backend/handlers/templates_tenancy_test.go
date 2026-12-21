package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const (
	tenancyTemplateID = "1f1c1a0e-6d1a-4d64-9a6b-0f1b6d8a4c11"
	tenancyVictimWS   = "3a4b5c6d-7e8f-4a1b-9c2d-3e4f5a6b7c8d"
)

// tenancyTemplateServiceMock records the workspace the template handlers forward to the
// service layer. The embedded interface is nil: any method the tests do not exercise
// panics instead of silently returning a zero value.
type tenancyTemplateServiceMock struct {
	services.Service

	listReq         *requests.GetTemplatesRequest
	getWorkspace    string
	cloneReq        *requests.CloneTemplateRequest
	deleteWorkspace string
}

func (m *tenancyTemplateServiceMock) GetTemplates(ctx context.Context, userID string, req *requests.GetTemplatesRequest) (*responses.GetTemplatesResponse, error) {
	m.listReq = req
	return &responses.GetTemplatesResponse{Data: []responses.TemplateResponse{}}, nil
}

func (m *tenancyTemplateServiceMock) GetTemplateByID(ctx context.Context, userID string, workspaceID string, templateID string) (*responses.TemplateResponse, error) {
	m.getWorkspace = workspaceID
	return &responses.TemplateResponse{ID: templateID}, nil
}

func (m *tenancyTemplateServiceMock) CloneTemplateToWorkflow(ctx context.Context, userID string, templateID string, req *requests.CloneTemplateRequest) (*responses.CloneTemplateResponse, error) {
	m.cloneReq = req
	return &responses.CloneTemplateResponse{TableInstanceID: "table-1", WorkbookID: "wb-1", WorkbookIDCamel: "wb-1", Columns: []string{"Name"}}, nil
}

func (m *tenancyTemplateServiceMock) DeleteTemplate(ctx context.Context, userID string, templateID string, workspaceID string) error {
	m.deleteWorkspace = workspaceID
	return nil
}

// newTemplateTenancyHandler builds a handler wired with only the service and a silent logger.
func newTemplateTenancyHandler(service services.Service) *handler {
	lr := logrus.New()
	lr.SetOutput(discardWriter{})

	return &handler{
		service: service,
		logger:  &clients.Logger{Logger: lr},
		config:  &entities.Config{},
	}
}

// newTemplateTenancyContext returns a gin context carrying the workspace the membership
// middleware validated, plus the attacker-controlled header, query and body values.
func newTemplateTenancyContext(t *testing.T, method, path string, body interface{}) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("failed to marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Workspace-Id", tenancyVictimWS)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Set("user_id", "user-attacker")
	c.Set("workspace_id", "ws-attacker")
	c.Set("organization_id", "org-attacker")

	return c, rec
}

// TC-HTP400: GetTemplates must list the workspace the membership middleware validated,
// never the one named in the query string.
func TestTCHTP400_GetTemplatesIgnoresQueryWorkspaceID(t *testing.T) {
	mock := &tenancyTemplateServiceMock{}
	h := newTemplateTenancyHandler(mock)

	c, rec := newTemplateTenancyContext(t, http.MethodGet, "/api/v1/templates?workspaceId="+tenancyVictimWS, nil)

	h.GetTemplates(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if mock.listReq == nil {
		t.Fatal("service was never called")
	}
	if mock.listReq.WorkspaceID != "ws-attacker" {
		t.Fatalf("templates listed for the wrong workspace: got %q, want %q", mock.listReq.WorkspaceID, "ws-attacker")
	}
}

// TC-HTP401: GetTemplate must scope the lookup to the validated workspace, not to the
// workspaceId query parameter.
func TestTCHTP401_GetTemplateUsesValidatedWorkspace(t *testing.T) {
	mock := &tenancyTemplateServiceMock{}
	h := newTemplateTenancyHandler(mock)

	c, rec := newTemplateTenancyContext(t, http.MethodGet, "/api/v1/templates/"+tenancyTemplateID+"?workspaceId="+tenancyVictimWS, nil)
	c.Params = gin.Params{{Key: "id", Value: tenancyTemplateID}}

	h.GetTemplate(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if mock.getWorkspace != "ws-attacker" {
		t.Fatalf("template fetched for the wrong workspace: got %q, want %q", mock.getWorkspace, "ws-attacker")
	}
}

// TC-HTP402: CloneTemplate must clone into the validated workspace, never into the one
// supplied in the request body.
func TestTCHTP402_CloneTemplateIgnoresBodyWorkspaceID(t *testing.T) {
	mock := &tenancyTemplateServiceMock{}
	h := newTemplateTenancyHandler(mock)

	c, rec := newTemplateTenancyContext(t, http.MethodPost, "/api/v1/templates/"+tenancyTemplateID+"/clone", requests.CloneTemplateRequest{
		WorkspaceID: tenancyVictimWS,
	})
	c.Params = gin.Params{{Key: "id", Value: tenancyTemplateID}}

	h.CloneTemplate(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if mock.cloneReq == nil {
		t.Fatal("service was never called")
	}
	if mock.cloneReq.WorkspaceID != "ws-attacker" {
		t.Fatalf("clone targeted the wrong workspace: got %q, want %q", mock.cloneReq.WorkspaceID, "ws-attacker")
	}
}

// TC-HTP403: DeleteTemplate must act on the validated workspace, not on the raw
// X-Workspace-Id header.
func TestTCHTP403_DeleteTemplateUsesValidatedWorkspace(t *testing.T) {
	mock := &tenancyTemplateServiceMock{}
	h := newTemplateTenancyHandler(mock)

	c, rec := newTemplateTenancyContext(t, http.MethodDelete, "/api/v1/templates/"+tenancyTemplateID, nil)
	c.Params = gin.Params{{Key: "id", Value: tenancyTemplateID}}

	h.DeleteTemplate(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if mock.deleteWorkspace != "ws-attacker" {
		t.Fatalf("delete targeted the wrong workspace: got %q, want %q", mock.deleteWorkspace, "ws-attacker")
	}
}

func (m *tenancyTemplateServiceMock) GetTemplatePreview(ctx context.Context, userID string, workspaceID string, templateID string) (*responses.TemplatePreviewResponse, error) {
	m.getWorkspace = workspaceID
	return &responses.TemplatePreviewResponse{}, nil
}

// TC-HTP404: GetTemplatePreview must scope the lookup to the validated workspace.
func TestTCHTP404_GetTemplatePreviewUsesValidatedWorkspace(t *testing.T) {
	mock := &tenancyTemplateServiceMock{}
	h := newTemplateTenancyHandler(mock)

	c, rec := newTemplateTenancyContext(t, http.MethodGet, "/api/v1/templates/"+tenancyTemplateID+"/preview", nil)
	c.Params = gin.Params{{Key: "id", Value: tenancyTemplateID}}

	h.GetTemplatePreview(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status mismatch: got %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if mock.getWorkspace != "ws-attacker" {
		t.Fatalf("preview read for the wrong workspace: got %q, want %q", mock.getWorkspace, "ws-attacker")
	}
}
