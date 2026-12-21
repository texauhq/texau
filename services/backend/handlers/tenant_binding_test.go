package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/validation"
)

const (
	boundWS      = "11111111-1111-4111-8111-111111111111"
	boundOrg     = "33333333-3333-4333-8333-333333333333"
	foreignWS    = "22222222-2222-4222-8222-222222222222"
	foreignOrg   = "44444444-4444-4444-8444-444444444444"
	boundTableID = "55555555-5555-4555-8555-555555555555"
)

// boundServiceMock records the tenant identifiers each handler hands to the service. The
// embedded interface is nil, so a call the tests do not expect panics.
type boundServiceMock struct {
	services.Service

	runWS        string
	runReq       *requests.RunTableRequest
	importReq    *requests.CreateImportRequest
	scheduleWS   string
	invoiceOrg   string
	usageOrg     string
	usageWS      string
	choicesWS    string
	choicesAcct  string
	milestoneWS  string
	cleanupOrgID string
	orgUserID    string
	orgID        string
	tableUpdates map[string]interface{}
	tableWS      string
}

func (m *boundServiceMock) UpdateTable(_ context.Context, _ string, workspaceID string, updates map[string]interface{}) (*models.TableInstance, error) {
	m.tableWS, m.tableUpdates = workspaceID, updates
	return &models.TableInstance{ID: boundTableID, WorkspaceID: workspaceID}, nil
}

func (m *boundServiceMock) RunTable(_ context.Context, _ string, _ string, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
	m.runWS, m.runReq = workspaceID, req
	return nil, nil
}

func (m *boundServiceMock) EnqueueImportJob(_ context.Context, req *requests.CreateImportRequest, _ string) (*responses.CreateImportResponse, error) {
	m.importReq = req
	return &responses.CreateImportResponse{}, nil
}

func (m *boundServiceMock) GetScheduledJobsByWorkspace(_ context.Context, workspaceID string, _ *requests.ListScheduledJobsQuery) (*responses.ScheduledJobListResponse, error) {
	m.scheduleWS = workspaceID
	return &responses.ScheduledJobListResponse{}, nil
}

func (m *boundServiceMock) GetChoices(_ context.Context, workspaceID, _, _, accountID string) ([]byte, error) {
	m.choicesWS, m.choicesAcct = workspaceID, accountID
	return []byte(`{"choices":[]}`), nil
}

func (m *boundServiceMock) GetMilestoneProgress(_ context.Context, workspaceID string) (*responses.MilestoneProgressResponse, error) {
	m.milestoneWS = workspaceID
	return &responses.MilestoneProgressResponse{}, nil
}

func (m *boundServiceMock) GetOrganizationByID(_ context.Context, userID, id string) (*models.Organization, error) {
	m.orgUserID, m.orgID = userID, id
	return &models.Organization{ID: id}, nil
}

// boundContext returns a gin context for a caller the membership middleware accepted for
// boundWS / boundOrg, while the request itself names foreignWS in the header.
func boundContext(t *testing.T, method, path, body string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Workspace-Id", foreignWS)
	req.Header.Set("X-Org-Id", foreignOrg)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Set("user_id", "user-1")
	c.Set("workspace_id", boundWS)
	c.Set("organization_id", boundOrg)
	return c, rec
}

func TestWorkspaceIDFromContext_IgnoresRequestHeaders(t *testing.T) {
	c, _ := boundContext(t, http.MethodGet, "/x", "")
	assert.Equal(t, boundWS, workspaceIDFromContext(c))

	unguarded, _ := gin.CreateTestContext(httptest.NewRecorder())
	unguarded.Request = httptest.NewRequest(http.MethodGet, "/x?workspaceId="+foreignWS, nil)
	unguarded.Request.Header.Set("X-Workspace-Id", foreignWS)
	unguarded.Request.Header.Set("workspaceId", foreignWS)
	assert.Empty(t, workspaceIDFromContext(unguarded), "without the guard no workspace may be derived from the request")
}

func TestListScheduledJobs_UsesGuardedWorkspace(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := boundContext(t, http.MethodGet, "/workspaces/"+boundWS+"/schedules", "")

	h.ListScheduledJobs(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, boundWS, mock.scheduleWS)
}

func TestGetMilestoneProgress_UsesGuardedWorkspace(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := boundContext(t, http.MethodGet, "/workspaces/milestone-progress", "")

	h.GetMilestoneProgress(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, boundWS, mock.milestoneWS)
}

func TestGetChoices_PassesGuardedWorkspace(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := boundContext(t, http.MethodGet, "/actions/a/input-parameters/p/choices?accountId=acct-1", "")
	c.Params = gin.Params{{Key: "id", Value: "a"}, {Key: "paramName", Value: "p"}}

	h.GetChoices(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, boundWS, mock.choicesWS)
	assert.Equal(t, "acct-1", mock.choicesAcct)
}

func TestRunTable_UsesGuardedOrganization(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	body := `{"organizationId":"` + foreignOrg + `","targetType":"table","jobType":"manual"}`
	c, rec := boundContext(t, http.MethodPost, "/tables/"+boundTableID+"/run", body)
	c.Params = gin.Params{{Key: "tableId", Value: boundTableID}}

	h.RunTable(c)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, mock.runReq)
	assert.Equal(t, boundWS, mock.runWS)
	assert.Equal(t, boundOrg, mock.runReq.OrganizationID)
}

func TestCreateImport_RejectsOtherWorkspaceInBody(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	body := `{"fileId":"` + foreignWS + `/24/01/01/ab12_x.csv","workspaceId":"` + foreignWS + `","columnMappings":[{"csvColumn":"a"}]}`
	c, rec := boundContext(t, http.MethodPost, "/workspaces/"+boundWS+"/imports/create", body)

	h.CreateImport(c)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Nil(t, mock.importReq)
}

func TestCreateImport_UsesGuardedWorkspace(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	body := `{"fileId":"` + boundWS + `/24/01/01/ab12_x.csv","workspaceId":"` + boundWS + `","columnMappings":[{"csvColumn":"a"}]}`
	c, rec := boundContext(t, http.MethodPost, "/workspaces/"+boundWS+"/imports/create", body)

	h.CreateImport(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, mock.importReq)
	assert.Equal(t, boundWS, mock.importReq.WorkspaceID)
}

func TestGetOrganizationByID_PassesCaller(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	h.validator = validation.NewValidator()
	c, rec := boundContext(t, http.MethodGet, "/organizations/"+boundOrg, "")
	c.Params = gin.Params{{Key: "id", Value: boundOrg}}

	h.GetOrganizationByID(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "user-1", mock.orgUserID)
	assert.Equal(t, boundOrg, mock.orgID)
}

func TestUpdateTable_CannotMoveTableToAnotherWorkspace(t *testing.T) {
	mock := &boundServiceMock{}
	h := newTemplateTenancyHandler(mock)
	c, rec := boundContext(t, http.MethodPatch, "/tables/"+boundTableID, `{"name":"Renamed","workspaceId":"`+foreignWS+`","id":"other-id"}`)
	c.Params = gin.Params{{Key: "tableId", Value: boundTableID}}

	h.UpdateTable(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, boundWS, mock.tableWS)
	assert.Equal(t, "Renamed", mock.tableUpdates["name"])
	assert.NotContains(t, mock.tableUpdates, "workspaceId")
	assert.NotContains(t, mock.tableUpdates, "id")
}

func TestCreateTable_RejectsOtherWorkspaceInBody(t *testing.T) {
	h := newTemplateTenancyHandler(&boundServiceMock{})
	c, rec := boundContext(t, http.MethodPost, "/tables", `{"workspaceId":"`+foreignWS+`","workbookId":"`+boundTableID+`","name":"T"}`)

	h.CreateTable(c)

	assert.Equal(t, http.StatusBadRequest, rec.Code, "the mock panics if the service is reached")
}
