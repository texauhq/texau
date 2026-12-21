package sse

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type memberRepo struct {
	data.RepositoryManager
	member      *models.WorkspaceMember
	err         error
	table       *models.TableInstance
	tableErr    error
	wbMember    *models.WorkbookMember
	wbMemberErr error
	wbCount     int64
	wbCountErr  error
	entitlement *models.WorkspaceEntitlement
}

func (r memberRepo) GetWorkspaceMember(context.Context, string, string) (*models.WorkspaceMember, error) {
	return r.member, r.err
}

func (r memberRepo) GetTableByID(context.Context, string, string) (*models.TableInstance, error) {
	return r.table, r.tableErr
}

func (r memberRepo) GetWorkbookMember(context.Context, string, string) (*models.WorkbookMember, error) {
	return r.wbMember, r.wbMemberErr
}

func (r memberRepo) CountWorkbookMembers(context.Context, string) (int64, error) {
	return r.wbCount, r.wbCountErr
}

func (r memberRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	return r.entitlement, nil
}

type dynamicWorkbookRepo struct {
	memberRepo
	revoked *atomic.Bool
}

func (r dynamicWorkbookRepo) GetWorkbookMember(context.Context, string, string) (*models.WorkbookMember, error) {
	if r.revoked.Load() {
		return nil, nil
	}
	return &models.WorkbookMember{WorkbookID: "wb-1", UserID: "u-editor", Role: models.WorkspaceRoleViewer}, nil
}

func (r dynamicWorkbookRepo) CountWorkbookMembers(context.Context, string) (int64, error) {
	return 1, nil
}

func TestStillAuthorized(t *testing.T) {
	ctx := context.Background()
	ok := func(context.Context, string) bool { return true }
	no := func(context.Context, string) bool { return false }
	wbID := "wb-1"
	cases := []struct {
		name    string
		check   SessionCheck
		repo    memberRepo
		tableID string
		want    bool
	}{
		{"member and session ok", ok, memberRepo{member: &models.WorkspaceMember{}}, "", true},
		{"session ended", no, memberRepo{member: &models.WorkspaceMember{}}, "", false},
		{"removed from workspace", ok, memberRepo{}, "", false},
		{"lookup error keeps stream", ok, memberRepo{err: errors.New("db")}, "", true},
		{"standalone table ok", ok, memberRepo{member: &models.WorkspaceMember{Role: models.WorkspaceRoleEditor}, table: &models.TableInstance{ID: "t1"}}, "t1", true},
		{"unrestricted workbook ok", ok, memberRepo{member: &models.WorkspaceMember{Role: models.WorkspaceRoleEditor}, table: &models.TableInstance{ID: "t1", WorkbookID: &wbID}, wbCount: 0}, "t1", true},
		{"restricted workbook member ok", ok, memberRepo{member: &models.WorkspaceMember{Role: models.WorkspaceRoleEditor}, table: &models.TableInstance{ID: "t1", WorkbookID: &wbID}, wbCount: 1, wbMember: &models.WorkbookMember{Role: models.WorkspaceRoleViewer}}, "t1", true},
		{"restricted workbook revoked closes", ok, memberRepo{member: &models.WorkspaceMember{Role: models.WorkspaceRoleEditor}, table: &models.TableInstance{ID: "t1", WorkbookID: &wbID}, wbCount: 1, wbMember: nil}, "t1", false},
		{"workspace admin retains restricted workbook access", ok, memberRepo{member: &models.WorkspaceMember{Role: models.WorkspaceRoleAdmin}}, "t1", true},
		{"table deleted closes", ok, memberRepo{member: &models.WorkspaceMember{Role: models.WorkspaceRoleEditor}, tableErr: data.ErrTableNotFound}, "t1", false},
		{"table lookup transient error keeps stream", ok, memberRepo{member: &models.WorkspaceMember{Role: models.WorkspaceRoleEditor}, tableErr: errors.New("db")}, "t1", true},
	}
	for _, c := range cases {
		h := &Handler{repo: c.repo, sessionCheck: c.check}
		if got := h.stillAuthorized(ctx, "tok", "u", "w", c.tableID); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

type syncRecorder struct {
	*httptest.ResponseRecorder
}

func (s *syncRecorder) Flush() {}

func TestSubscribe_DisconnectsOnWorkbookRevocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origInterval := recheckInterval
	recheckInterval = 15 * time.Millisecond
	t.Cleanup(func() { recheckInterval = origInterval })

	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)
	wbID := "wb-1"
	var revoked atomic.Bool
	repo := dynamicWorkbookRepo{
		memberRepo: memberRepo{
			member: &models.WorkspaceMember{WorkspaceID: wsID, UserID: "u-editor", Role: models.WorkspaceRoleEditor},
			table:  &models.TableInstance{ID: tableID, WorkspaceID: wsID, WorkbookID: &wbID},
		},
		revoked: &revoked,
	}

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mgr := newSSEManager(logger)
	h := NewHandler(mgr, logger, repo)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rec := &syncRecorder{ResponseRecorder: httptest.NewRecorder()}
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/tables/"+tableID+"/subscribe", nil).WithContext(ctx)
	c.Params = gin.Params{{Key: "tableId", Value: tableID}}
	c.Set("user_id", "u-editor")
	c.Request.Header.Set("X-Workspace-Id", wsID)

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Subscribe(c)
	}()

	// Wait until initial connected frame is sent, then revoke workbook membership.
	deadline := time.After(500 * time.Millisecond)
	for mgr.GetClientCount(tableID) == 0 {
		select {
		case <-deadline:
			t.Fatal("client never subscribed")
		case <-time.After(5 * time.Millisecond):
		}
	}

	revoked.Store(true)

	select {
	case <-done:
		// Stream exited promptly on workbook revocation.
	case <-time.After(500 * time.Millisecond):
		cancel()
		<-done
		t.Fatal("Subscribe did not close stream after workbook access revocation")
	}

	if got := mgr.GetClientCount(tableID); got != 0 {
		t.Fatalf("expected 0 remaining clients after revocation, got %d", got)
	}
}
