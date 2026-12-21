package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"golang.org/x/time/rate"
)

const (
	revampMemberWS   = "11111111-1111-4111-8111-111111111111"
	revampOutsiderWS = "22222222-2222-4222-8222-222222222222"
	revampUserID     = "user-1"
)

// memberOnlyRepo answers the membership lookup: revampUserID is a member of revampMemberWS
// only. The embedded interface is nil, so any other repository call panics.
type memberOnlyRepo struct {
	data.RepositoryManager
}

func (r *memberOnlyRepo) GetWorkspaceMemberWithWorkspace(ctx context.Context, workspaceID, userID string) (*models.WorkspaceMember, string, error) {
	if workspaceID == revampMemberWS && userID == revampUserID {
		return &models.WorkspaceMember{ID: "m-1", Role: models.WorkspaceRoleViewer}, "org-1", nil
	}
	return nil, "", errors.New("not a member")
}

// newMemberRouter builds a gin engine where a stub auth sets revampUserID and the real
// WorkspaceMember middleware guards the route.
func newMemberRouter(method, path string, h gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	lr := logrus.New()
	lr.SetOutput(discardWriter{})
	mw := middleware.NewWorkspaceMember(&memberOnlyRepo{}, &clients.Logger{Logger: lr})

	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", revampUserID) })
	r.Handle(method, path, mw.Handler(), h)
	return r
}

func TestGetWorkspacePricing_MemberGetsLegacy(t *testing.T) {
	h := newTemplateTenancyHandler(nil)
	r := newMemberRouter(http.MethodGet, "/workspaces/:workspaceId/pricing", h.GetWorkspacePricing)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/"+revampMemberWS+"/pricing", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var got map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	if got["model"] != "legacy" || got["plan"] != "unknown" || got["carryOverDays"] != float64(0) {
		t.Fatalf("unexpected pricing: %s", rec.Body.String())
	}
	limits, ok := got["limits"].(map[string]interface{})
	if !ok {
		t.Fatalf("limits missing: %s", rec.Body.String())
	}
	for _, k := range []string{"workbooks", "rowsPerWorkbook", "actionsPerMonth", "columns"} {
		v, present := limits[k]
		if !present || v != nil {
			t.Fatalf("limits.%s: want present and null, got %v (present=%v)", k, v, present)
		}
	}
}

func TestGetWorkspacePricing_NonMemberForbidden(t *testing.T) {
	h := newTemplateTenancyHandler(nil)
	r := newMemberRouter(http.MethodGet, "/workspaces/:workspaceId/pricing", h.GetWorkspacePricing)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/"+revampOutsiderWS+"/pricing", nil))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status: got %d, want 403 (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestV3PricingConstants(t *testing.T) {
	free, pro := responses.V3FreePricing(), responses.V3ProPricing()
	if *free.Limits.Workbooks != 3 || *free.Limits.RowsPerWorkbook != 1000 || *free.Limits.ActionsPerMonth != 1000 || *free.Limits.Columns != 100 || free.CarryOverDays != 30 {
		t.Fatalf("free plan numbers drifted: %+v", free.Limits)
	}
	if pro.Limits.Workbooks != nil || *pro.Limits.RowsPerWorkbook != 100000 || *pro.Limits.ActionsPerMonth != 100000 || *pro.Limits.Columns != 100 || pro.CarryOverDays != 30 {
		t.Fatalf("pro plan numbers drifted: %+v", pro.Limits)
	}
}

// revampServiceMock overrides only the service methods the revamp route tests call.
// The embedded interface is nil: anything else panics.
type revampServiceMock struct {
	services.Service
	createReq  *requests.CreateWorkspaceRequest
	slug       string
	declined   string
	undoIssued string
	undone     string
	opened     string
}

func (m *revampServiceMock) CreateWorkspace(ctx context.Context, userID, userEmail string, req *requests.CreateWorkspaceRequest) (*responses.CreateWorkspaceResult, error) {
	m.createReq = req
	return &responses.CreateWorkspaceResult{Workspace: &responses.WorkspaceResponse{ID: "ws-new", Name: req.Name}}, nil
}

func TestCreateWorkspace_WithoutPlanKeySucceeds(t *testing.T) {
	mock := &revampServiceMock{}
	h := newTemplateTenancyHandler(mock)
	body := `{"name":"Acme","organisationId":"33333333-3333-4333-8333-333333333333","baseUrl":"https://app.example.com"}`

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/workspaces", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", revampUserID)

	h.CreateWorkspace(c)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status: got %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	if mock.createReq == nil || mock.createReq.PlanKey != nil {
		t.Fatalf("service should get a request without planKey: %+v", mock.createReq)
	}
	if strings.Contains(rec.Body.String(), "checkout") {
		t.Fatalf("no checkout expected without planKey: %s", rec.Body.String())
	}
}

func TestCreateWorkspace_OrganizationIsOptional(t *testing.T) {
	for body, want := range map[string]int{
		`{"name":"Acme"}`:                               http.StatusCreated,
		`{"name":"Acme","organisationId":""}`:           http.StatusCreated,
		`{"name":"Acme","organisationId":"not-a-uuid"}`: http.StatusBadRequest,
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/workspaces", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user_id", revampUserID)
		newTemplateTenancyHandler(&revampServiceMock{}).CreateWorkspace(c)
		if rec.Code != want {
			t.Errorf("%s: got %d, want %d (body: %s)", body, rec.Code, want, rec.Body.String())
		}
	}
}

func (m *revampServiceMock) WorkspaceSlugStatus(ctx context.Context, slug string) (string, error) {
	m.slug = slug
	switch slug {
	case "free-one":
		return "", nil
	case "settings":
		return "reserved", nil
	case "taken-one":
		return "taken", nil
	}
	return "invalid", nil
}

func TestCheckWorkspaceSlug(t *testing.T) {
	for _, tc := range []struct{ slug, want string }{
		{"free-one", `{"available":true}`},
		{"settings", `{"available":false,"reason":"reserved"}`},
		{"taken-one", `{"available":false,"reason":"taken"}`},
		{"", `{"available":false,"reason":"invalid"}`},
	} {
		mock := &revampServiceMock{}
		h := newTemplateTenancyHandler(mock)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/workspaces/slug-check?slug="+tc.slug, nil)
		c.Set("user_id", revampUserID)

		h.CheckWorkspaceSlug(c)

		if rec.Code != http.StatusOK || rec.Body.String() != tc.want {
			t.Fatalf("slug %q: got %d %s, want 200 %s", tc.slug, rec.Code, rec.Body.String(), tc.want)
		}
		if mock.slug != tc.slug {
			t.Fatalf("service got slug=%q", mock.slug)
		}
	}
}

func (m *revampServiceMock) LookupInvite(ctx context.Context, token string) (*responses.InviteLookupResponse, error) {
	if token != revampInviteID {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	return &responses.InviteLookupResponse{Token: token, WorkspaceID: "ws-1", Role: "member", Inviter: "Ann Lee", WorkspaceName: "Acme", MemberCount: 2, Status: "pending"}, nil
}

func (m *revampServiceMock) DeclineInvite(ctx context.Context, inviteID, userEmail string) error {
	m.declined = inviteID + "|" + userEmail
	return nil
}

func (m *revampServiceMock) IssueInviteDeclineUndoToken(ctx context.Context, userID, inviteID string) (string, error) {
	m.undoIssued = userID + "|" + inviteID
	return "undo-1", nil
}

func (m *revampServiceMock) UndoInviteDecline(ctx context.Context, userID, token string) error {
	m.undone = userID + "|" + token
	return nil
}

const revampInviteID = "44444444-4444-4444-8444-444444444444"

func TestLookupInvite(t *testing.T) {
	h := newTemplateTenancyHandler(&revampServiceMock{})
	r := gin.New()
	r.GET("/invites/:token", h.LookupInvite)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/invites/"+revampInviteID, nil))
	want := `{"token":"` + revampInviteID + `","workspaceId":"ws-1","role":"member","inviter":"Ann Lee","workspaceName":"Acme","memberCount":2,"expiresAt":"0001-01-01T00:00:00Z","status":"pending"}`
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/invites/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown token: got %d, want 404", rec.Code)
	}
}

func TestPerIPRateLimit(t *testing.T) {
	r := gin.New()
	r.GET("/x", middleware.PerIPRateLimit(rate.Every(time.Hour), 2), func(c *gin.Context) { c.Status(http.StatusOK) })

	codes := []int{}
	for _, ip := range []string{"1.1.1.1", "1.1.1.1", "1.1.1.1", "2.2.2.2"} {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	if codes[0] != 200 || codes[1] != 200 || codes[2] != http.StatusTooManyRequests || codes[3] != 200 {
		t.Fatalf("codes: %v", codes)
	}
}

func TestDeclineInvite_ReturnsUndoToken(t *testing.T) {
	mock := &revampServiceMock{}
	h := newTemplateTenancyHandler(mock)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Params = gin.Params{{Key: "workspaceId", Value: revampMemberWS}, {Key: "inviteId", Value: revampInviteID}}
	c.Set("user_id", revampUserID)
	c.Set("user_email", "bob@example.com")

	h.DeclineInvite(c)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) || !strings.Contains(rec.Body.String(), `"undoToken":"undo-1"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if mock.declined != revampInviteID+"|bob@example.com" || mock.undoIssued != revampUserID+"|"+revampInviteID {
		t.Fatalf("declined=%q undoIssued=%q", mock.declined, mock.undoIssued)
	}
}

func TestUndoInviteDecline(t *testing.T) {
	mock := &revampServiceMock{}
	h := newTemplateTenancyHandler(mock)
	for _, tc := range []struct {
		body string
		code int
	}{{`{}`, http.StatusBadRequest}, {`{"undoToken":"undo-1"}`, http.StatusOK}} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/invites/undo", strings.NewReader(tc.body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user_id", revampUserID)

		h.UndoInviteDecline(c)

		if rec.Code != tc.code {
			t.Fatalf("body %s: got %d %s", tc.body, rec.Code, rec.Body.String())
		}
	}
	if mock.undone != revampUserID+"|undo-1" {
		t.Fatalf("undo not scoped to caller: %q", mock.undone)
	}
}

func (m *revampServiceMock) GetUserDataWithWorkspaces(ctx context.Context, userID string) (*responses.GetMeResponse, error) {
	return &responses.GetMeResponse{Data: responses.UserDataResponse{ID: userID, Workspace: []responses.SimpleWorkspaceResponse{{ID: revampMemberWS, Name: "Acme"}}}}, nil
}

func (m *revampServiceMock) AddWorkspaceListMeta(ctx context.Context, userID string, workspaces []responses.SimpleWorkspaceResponse) {
	opened := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	for i := range workspaces {
		workspaces[i].MemberCount = 4
		workspaces[i].LastOpened = &opened
	}
}

func (m *revampServiceMock) GetWorkspaceByIDOnly(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, Name: "Acme"}, nil
}

func (m *revampServiceMock) RecordWorkspaceOpened(ctx context.Context, userID, workspaceID string) {
	m.opened = userID + "|" + workspaceID
}

func TestGetMe_WorkspacesCarryMemberCountAndLastOpened(t *testing.T) {
	h := newTemplateTenancyHandler(&revampServiceMock{})
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/users/me", nil)
	c.Set("user_id", revampUserID)

	h.GetMe(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"memberCount":4,"lastOpened":"2026-11-16T00:00:00Z"`) {
		t.Fatalf("workspace meta missing: %s", rec.Body.String())
	}
}

func TestGetWorkspaceByID_RecordsOpened(t *testing.T) {
	mock := &revampServiceMock{}
	h := newTemplateTenancyHandler(mock)
	r := newMemberRouter(http.MethodGet, "/workspaces/:workspaceId", h.GetWorkspaceByID)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/"+revampMemberWS, nil))
	if rec.Code != http.StatusOK || mock.opened != revampUserID+"|"+revampMemberWS {
		t.Fatalf("status %d, opened %q", rec.Code, mock.opened)
	}

	mock.opened = ""
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/"+revampOutsiderWS, nil))
	if rec.Code != http.StatusForbidden || mock.opened != "" {
		t.Fatalf("non-member: status %d, opened %q", rec.Code, mock.opened)
	}
}

type notifUndoMock struct {
	services.Service
	undone string
}

func (m *notifUndoMock) MarkAllNotificationsRead(ctx context.Context, userID string) (string, error) {
	return "tok-" + userID, nil
}

func (m *notifUndoMock) UndoMarkAllNotificationsRead(ctx context.Context, userID, token string) error {
	m.undone = userID + "|" + token
	return nil
}

func TestMarkAllNotificationsRead_ReturnsUndoToken(t *testing.T) {
	mock := &notifUndoMock{}
	h := newTemplateTenancyHandler(mock)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/notifications/mark-all-read", nil)
	c.Set("user_id", revampUserID)
	h.MarkAllNotificationsRead(c)

	if rec.Code != http.StatusOK || rec.Body.String() != `{"success":true,"undoToken":"tok-user-1"}` {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestUndoMarkAllNotificationsRead(t *testing.T) {
	mock := &notifUndoMock{}
	h := newTemplateTenancyHandler(mock)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/notifications/undo-read", strings.NewReader(`{"undoToken":"t1"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", revampUserID)
	h.UndoMarkAllNotificationsRead(c)

	if rec.Code != http.StatusOK || rec.Body.String() != `{"ok":true}` || mock.undone != revampUserID+"|t1" {
		t.Fatalf("got %d %s undone=%q", rec.Code, rec.Body.String(), mock.undone)
	}

	rec = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/notifications/undo-read", strings.NewReader(`{}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", revampUserID)
	h.UndoMarkAllNotificationsRead(c)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing token: got %d, want 400", rec.Code)
	}
}

type keyTestMock struct {
	services.Service
	ref   string
	creds map[string]string
}

func (m *keyTestMock) TestSavedKey(ctx context.Context, userID, workspaceID, connectionID string) (*responses.KeyTestResponse, error) {
	m.ref, m.creds = connectionID, map[string]string{"user": userID, "ws": workspaceID}
	return &responses.KeyTestResponse{Ok: true, Success: true, Message: "Key is valid"}, nil
}

func (m *keyTestMock) TestProviderKey(ctx context.Context, ref string, creds map[string]string) (*responses.KeyTestResponse, error) {
	m.ref, m.creds = ref, creds
	return &responses.KeyTestResponse{Ok: true, Success: true, Message: "Key is valid"}, nil
}

func TestTestProviderKeyHandler(t *testing.T) {
	run := func(body string) (*httptest.ResponseRecorder, *keyTestMock) {
		mock := &keyTestMock{}
		h := newTemplateTenancyHandler(mock)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/integrations/test", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user_id", revampUserID)
		h.TestProviderKey(c)
		return rec, mock
	}

	rec, mock := run(`{"workspaceId":"w","integrationCatalogId":"hunter","credentials":{"api_key":"k"}}`)
	if rec.Code != http.StatusOK || mock.ref != "hunter" || mock.creds["api_key"] != "k" {
		t.Fatalf("catalog form: %d %s %+v", rec.Code, mock.ref, mock.creds)
	}
	if rec.Body.String() != `{"ok":true,"balance":null,"charged":false,"success":true,"message":"Key is valid"}` {
		t.Fatalf("body: %s", rec.Body.String())
	}

	rec, mock = run(`{"provider":"richapi","key":"k2x"}`)
	if rec.Code != http.StatusOK || mock.ref != "richapi" || mock.creds["api_key"] != "k2x" {
		t.Fatalf("short form: %d %s %+v", rec.Code, mock.ref, mock.creds)
	}

	// Saved key: connectionId goes to the saved-key path with the caller's user id.
	rec, mock = run(`{"workspaceId":"w1","connectionId":"c1"}`)
	if rec.Code != http.StatusOK || mock.ref != "c1" || mock.creds["user"] != revampUserID || mock.creds["ws"] != "w1" {
		t.Fatalf("saved key form: %d %s %+v", rec.Code, mock.ref, mock.creds)
	}

	if rec, _ = run(`{"integrationCatalogId":"hunter"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing credentials: got %d, want 400", rec.Code)
	}
}

type keyDepsMock struct {
	services.Service
	ws, key string
}

func (m *keyDepsMock) GetKeyDependents(ctx context.Context, workspaceID, keyID string) (*responses.KeyDependentsResponse, error) {
	m.ws, m.key = workspaceID, keyID
	return &responses.KeyDependentsResponse{Columns: []string{}, Schedules: []string{}}, nil
}

func TestGetKeyDependentsHandler_ScopedToMemberWorkspace(t *testing.T) {
	mock := &keyDepsMock{}
	h := newTemplateTenancyHandler(mock)
	r := newMemberRouter(http.MethodGet, "/integrations/keys/:id/dependents", h.GetKeyDependents)

	req := httptest.NewRequest(http.MethodGet, "/integrations/keys/key-1/dependents", nil)
	req.Header.Set("X-Workspace-Id", revampMemberWS)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"columns":[],"schedules":[]}` || mock.ws != revampMemberWS || mock.key != "key-1" {
		t.Fatalf("member: %d %s ws=%s key=%s", rec.Code, rec.Body.String(), mock.ws, mock.key)
	}

	mock.ws = ""
	req = httptest.NewRequest(http.MethodGet, "/integrations/keys/key-1/dependents", nil)
	req.Header.Set("X-Workspace-Id", revampOutsiderWS)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || mock.ws != "" {
		t.Fatalf("non-member: got %d, service called with %q", rec.Code, mock.ws)
	}
}

func TestCloneTemplate_ResponseKeepsOldFieldsAndAddsNew(t *testing.T) {
	h := newTemplateTenancyHandler(&tenancyTemplateServiceMock{})
	c, rec := newTemplateTenancyContext(t, http.MethodPost, "/api/v1/templates/"+tenancyTemplateID+"/clone", requests.CloneTemplateRequest{WorkspaceID: tenancyVictimWS})
	c.Params = gin.Params{{Key: "id", Value: tenancyTemplateID}}

	h.CloneTemplate(c)

	want := `{"table_instance_id":"table-1","workbook_id":"wb-1","workbookId":"wb-1","columns":["Name"],"sampleRows":0}`
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Fatalf("got %d %s, want %s", rec.Code, rec.Body.String(), want)
	}
}

type sampleRowsTemplateServiceMock struct {
	tenancyTemplateServiceMock
	sampleRows int
}

func (m *sampleRowsTemplateServiceMock) CloneTemplateToWorkflow(ctx context.Context, userID string, templateID string, req *requests.CloneTemplateRequest) (*responses.CloneTemplateResponse, error) {
	m.cloneReq = req
	return &responses.CloneTemplateResponse{
		TableInstanceID: "table-1",
		WorkbookID:      "wb-1",
		WorkbookIDCamel: "wb-1",
		Columns:         []string{"Name"},
		SampleRows:      m.sampleRows,
	}, nil
}

func TestCloneTemplate_ResponseIncludesPositiveSampleRows(t *testing.T) {
	h := newTemplateTenancyHandler(&sampleRowsTemplateServiceMock{sampleRows: 3})
	c, rec := newTemplateTenancyContext(t, http.MethodPost, "/api/v1/templates/"+tenancyTemplateID+"/clone", requests.CloneTemplateRequest{WorkspaceID: tenancyVictimWS})
	c.Params = gin.Params{{Key: "id", Value: tenancyTemplateID}}

	h.CloneTemplate(c)

	want := `{"table_instance_id":"table-1","workbook_id":"wb-1","workbookId":"wb-1","columns":["Name"],"sampleRows":3}`
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Fatalf("got %d %s, want %s", rec.Code, rec.Body.String(), want)
	}
}

type cancelJobsMock struct {
	services.Service
	jobID string
	calls int
}

func (m *cancelJobsMock) CancelTableJobs(ctx context.Context, tableID, workspaceID, jobID string) (int, error) {
	m.calls++
	m.jobID = jobID
	return 1, nil
}

func TestCancelTableJobsHandler_OptionalJobID(t *testing.T) {
	const tableID = "33333333-3333-4333-8333-333333333333"
	run := func(body string) (*httptest.ResponseRecorder, *cancelJobsMock) {
		mock := &cancelJobsMock{}
		h := newTemplateTenancyHandler(mock)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/tables/"+tableID+"/cancel-jobs", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "tableId", Value: tableID}}
		h.CancelTableJobs(c)
		return rec, mock
	}

	// No body: cancel every job on the table, as before.
	if rec, mock := run(""); rec.Code != http.StatusOK || mock.jobID != "" || mock.calls != 1 {
		t.Fatalf("no body: %d %q", rec.Code, mock.jobID)
	}
	if rec, mock := run(`{"jobId":"job-7"}`); rec.Code != http.StatusOK || mock.jobID != "job-7" {
		t.Fatalf("jobId: %d %q", rec.Code, mock.jobID)
	}
	if rec, mock := run(`{bad`); rec.Code != http.StatusBadRequest || mock.calls != 0 {
		t.Fatalf("bad body: got %d", rec.Code)
	}
}
