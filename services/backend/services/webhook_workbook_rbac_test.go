package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

type webhookWorkbookRBACRepo struct {
	nopRepo
	tables         map[string]*models.TableInstance
	workbooks      map[string]*models.Workbook
	wsMembers      map[string]models.WorkspaceRole            // userID -> WorkspaceRole
	wbMemberCounts map[string]int64                           // workbookID -> member count
	wbMembers      map[string]map[string]models.WorkspaceRole // workbookID -> userID -> role
	webhooks       map[string]*models.WebhookConfig
	webhookEvents  map[string]*models.WebhookEvent
	entitlement    *models.WorkspaceEntitlement
}

func (r *webhookWorkbookRBACRepo) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	t, ok := r.tables[tableID]
	if !ok || (workspaceID != "" && t.WorkspaceID != workspaceID) {
		return nil, errors.New("table not found")
	}
	return t, nil
}

func (r *webhookWorkbookRBACRepo) LockTableForUpdate(ctx context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	return r.GetTableByID(ctx, tableID, workspaceID)
}

func (r *webhookWorkbookRBACRepo) GetWorkbookByID(_ context.Context, wbID, wsID string) (*models.Workbook, error) {
	wb, ok := r.workbooks[wbID]
	if !ok || (wsID != "" && wb.WorkspaceID != wsID) {
		return nil, errors.New("workbook not found")
	}
	return wb, nil
}

func (r *webhookWorkbookRBACRepo) GetWorkspaceMember(_ context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
	role, ok := r.wsMembers[userID]
	if !ok {
		return nil, nil
	}
	return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: role}, nil
}

func (r *webhookWorkbookRBACRepo) CountWorkbookMembers(_ context.Context, wbID string) (int64, error) {
	return r.wbMemberCounts[wbID], nil
}

func (r *webhookWorkbookRBACRepo) GetWorkbookMember(_ context.Context, wbID, userID string) (*models.WorkbookMember, error) {
	if r.wbMembers[wbID] == nil {
		return nil, nil
	}
	role, ok := r.wbMembers[wbID][userID]
	if !ok {
		return nil, nil
	}
	return &models.WorkbookMember{WorkbookID: wbID, UserID: userID, Role: role}, nil
}

func (r *webhookWorkbookRBACRepo) GetWorkspaceEntitlement(_ context.Context, wsID string) (*models.WorkspaceEntitlement, error) {
	if r.entitlement != nil {
		return r.entitlement, nil
	}
	return &models.WorkspaceEntitlement{WorkspaceID: wsID, PlanKey: "self_host_plan", TotalLiveTables: 100, CrmSyncDirection: "two_way"}, nil
}

func (r *webhookWorkbookRBACRepo) GetWebhooksByWorkspace(_ context.Context, wsID string, page int, limit int, tableInstanceID string, _ models.WebhookDirection) ([]models.WebhookConfig, int, error) {
	var all []models.WebhookConfig
	for _, wh := range r.webhooks {
		if wh.WorkspaceID != wsID {
			continue
		}
		if tableInstanceID != "" && wh.TableInstanceID != tableInstanceID {
			continue
		}
		all = append(all, *wh)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].ID < all[j].ID
	})
	total := len(all)
	if limit <= 0 {
		return all, total, nil
	}
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit
	if offset >= total {
		return []models.WebhookConfig{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

func (r *webhookWorkbookRBACRepo) GetWebhookByID(_ context.Context, wsID, webhookID string) (*models.WebhookConfig, error) {
	wh, ok := r.webhooks[webhookID]
	if !ok || wh.WorkspaceID != wsID {
		return nil, errors.New("webhook not found")
	}
	cp := *wh
	return &cp, nil
}

func (r *webhookWorkbookRBACRepo) CreateWebhookConfig(_ context.Context, webhook *models.WebhookConfig) error {
	cp := *webhook
	cp.TableInstance = r.tables[webhook.TableInstanceID]
	r.webhooks[webhook.ID] = &cp
	return nil
}

func (r *webhookWorkbookRBACRepo) UpdateWebhookConfig(_ context.Context, webhookID, wsID string, updates map[string]interface{}) (*models.WebhookConfig, error) {
	wh, ok := r.webhooks[webhookID]
	if !ok || wh.WorkspaceID != wsID {
		return nil, errors.New("webhook not found")
	}
	if active, ok := updates["isActive"].(bool); ok {
		wh.IsActive = active
	}
	cp := *wh
	return &cp, nil
}

func (r *webhookWorkbookRBACRepo) DeleteWebhookConfig(_ context.Context, webhookID, wsID string) error {
	wh, ok := r.webhooks[webhookID]
	if !ok || wh.WorkspaceID != wsID {
		return errors.New("webhook not found")
	}
	delete(r.webhooks, webhookID)
	return nil
}

func (r *webhookWorkbookRBACRepo) GetWebhookEventsByWebhookID(_ context.Context, webhookID string, _ int, _ int, _ models.WebhookEventStatus) ([]models.WebhookEvent, int, error) {
	var out []models.WebhookEvent
	for _, ev := range r.webhookEvents {
		if ev.WebhookConfigID == webhookID {
			out = append(out, *ev)
		}
	}
	return out, len(out), nil
}

func (r *webhookWorkbookRBACRepo) GetWebhookEventByID(_ context.Context, eventID string) (*models.WebhookEvent, error) {
	ev, ok := r.webhookEvents[eventID]
	if !ok {
		return nil, nil
	}
	cp := *ev
	return &cp, nil
}

func (r *webhookWorkbookRBACRepo) UpdateWebhookEventStatus(_ context.Context, eventID string, status models.WebhookEventStatus, errMsg *string) error {
	if ev, ok := r.webhookEvents[eventID]; ok {
		ev.Status = status
		ev.ErrorMessage = errMsg
	}
	return nil
}

func (r *webhookWorkbookRBACRepo) GetWebhookConfigByIDUnscoped(_ context.Context, webhookID string) (*models.WebhookConfig, error) {
	wh, ok := r.webhooks[webhookID]
	if !ok {
		return nil, errors.New("webhook not found")
	}
	cp := *wh
	return &cp, nil
}

func (r *webhookWorkbookRBACRepo) GetWorkspaceFields(_ context.Context, wsID string, _ ...string) (*models.Workspace, error) {
	return &models.Workspace{ID: wsID, IsReadOnly: false}, nil
}

func newWebhookWorkbookRBACFixture() (*service, *webhookWorkbookRBACRepo) {
	const (
		wsID = "019aa605-0000-7000-8000-000000000001"
	)
	wbRestricted := "wb-restricted"
	wbOpen := "wb-open"

	tblRestricted := &models.TableInstance{ID: "019aa605-0000-7000-8000-000000000011", WorkspaceID: wsID, WorkbookID: &wbRestricted, IsActive: true, Name: "Secret Leads"}
	tblOpen := &models.TableInstance{ID: "019aa605-0000-7000-8000-000000000012", WorkspaceID: wsID, WorkbookID: &wbOpen, IsActive: true, Name: "Open Leads"}
	tblStandalone := &models.TableInstance{ID: "019aa605-0000-7000-8000-000000000013", WorkspaceID: wsID, WorkbookID: nil, IsActive: true, Name: "Standalone"}

	whRestrictedID := "019aa605-0000-7000-8000-000000000101"
	whOpenID := "019aa605-0000-7000-8000-000000000102"
	whStandaloneID := "019aa605-0000-7000-8000-000000000103"
	evRestrictedID := "019aa605-0000-7000-8000-000000000201"

	repo := &webhookWorkbookRBACRepo{
		tables: map[string]*models.TableInstance{
			tblRestricted.ID: tblRestricted,
			tblOpen.ID:       tblOpen,
			tblStandalone.ID: tblStandalone,
		},
		workbooks: map[string]*models.Workbook{
			wbRestricted: {ID: wbRestricted, WorkspaceID: wsID, Name: "Restricted"},
			wbOpen:       {ID: wbOpen, WorkspaceID: wsID, Name: "Open"},
		},
		wsMembers: map[string]models.WorkspaceRole{
			"user-nonmember": models.WorkspaceRoleEditor,
			"user-wb-viewer": models.WorkspaceRoleEditor,
			"user-wb-editor": models.WorkspaceRoleEditor,
			"user-ws-admin":  models.WorkspaceRoleAdmin,
		},
		wbMemberCounts: map[string]int64{
			wbRestricted: 2,
			wbOpen:       0,
		},
		wbMembers: map[string]map[string]models.WorkspaceRole{
			wbRestricted: {
				"user-wb-viewer": models.WorkspaceRoleViewer,
				"user-wb-editor": models.WorkspaceRoleEditor,
			},
		},
		webhooks: map[string]*models.WebhookConfig{
			whRestrictedID: {
				ID:              whRestrictedID,
				TableInstanceID: tblRestricted.ID,
				ColumnID:        "col-r",
				WorkspaceID:     wsID,
				Type:            models.WebhookDirectionIncoming,
				IsActive:        true,
				TableInstance:   tblRestricted,
			},
			whOpenID: {
				ID:              whOpenID,
				TableInstanceID: tblOpen.ID,
				ColumnID:        "col-o",
				WorkspaceID:     wsID,
				Type:            models.WebhookDirectionIncoming,
				IsActive:        true,
				TableInstance:   tblOpen,
			},
			whStandaloneID: {
				ID:              whStandaloneID,
				TableInstanceID: tblStandalone.ID,
				ColumnID:        "col-s",
				WorkspaceID:     wsID,
				Type:            models.WebhookDirectionIncoming,
				IsActive:        true,
				TableInstance:   tblStandalone,
			},
		},
		webhookEvents: map[string]*models.WebhookEvent{
			evRestrictedID: {
				ID:              evRestrictedID,
				WebhookConfigID: whRestrictedID,
				Payload:         map[string]interface{}{"email": "a@b.com"},
				Status:          models.WebhookEventStatusFailed,
			},
		},
	}

	cfg := &entities.Config{LogLevel: "error"}
	svc := &service{
		config:        cfg,
		repo:          repo,
		logger:        clients.NewLogger(cfg),
		eventProducer: &stubEventProducer{},
	}
	return svc, repo
}

func assertForbidden(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	de, ok := backenderr.IsDomainError(err)
	require.True(t, ok, "expected DomainError, got %T: %v", err, err)
	assert.Equal(t, http.StatusForbidden, de.StatusCode)
}

func TestWebhookWorkbookRBAC_ListFiltering(t *testing.T) {
	const wsID = "019aa605-0000-7000-8000-000000000001"
	svc, _ := newWebhookWorkbookRBACFixture()

	nonMemberCtx := context.WithValue(context.Background(), contextkeys.UserID, "user-nonmember")
	res, err := svc.GetWebhooksByWorkspace(nonMemberCtx, wsID, &requests.ListWebhooksQuery{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, res.Pagination.Total)
	for _, item := range res.Data {
		assert.NotEqual(t, "019aa605-0000-7000-8000-000000000101", item.ID, "non-member must not see restricted workbook webhook")
	}

	viewerCtx := context.WithValue(context.Background(), contextkeys.UserID, "user-wb-viewer")
	resViewer, err := svc.GetWebhooksByWorkspace(viewerCtx, wsID, &requests.ListWebhooksQuery{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20},
	})
	require.NoError(t, err)
	assert.Equal(t, 3, resViewer.Pagination.Total)
	assert.Len(t, resViewer.Data, 3)
}

func TestWebhookWorkbookRBAC_MultiPagePaginationExactAndLeakFree(t *testing.T) {
	const wsID = "019aa605-0000-7000-8000-000000000001"
	svc, repo := newWebhookWorkbookRBACFixture()
	tblRestricted := repo.tables["019aa605-0000-7000-8000-000000000011"]
	tblOpen := repo.tables["019aa605-0000-7000-8000-000000000012"]
	tblStandalone := repo.tables["019aa605-0000-7000-8000-000000000013"]

	// Replace webhooks with 5 restricted webhooks sorted BEFORE 4 accessible webhooks so SQL LIMIT=2 on page=1
	// would only return restricted rows and starve page 1 if filtering occurred after SQL LIMIT/OFFSET.
	repo.webhooks = map[string]*models.WebhookConfig{}
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("019aa605-0000-7000-8000-00000000000%d", i)
		repo.webhooks[id] = &models.WebhookConfig{
			ID:              id,
			TableInstanceID: tblRestricted.ID,
			ColumnID:        "col-r",
			WorkspaceID:     wsID,
			Type:            models.WebhookDirectionIncoming,
			IsActive:        true,
			TableInstance:   tblRestricted,
		}
	}
	accessibleIDs := []string{
		"019aa605-0000-7000-8000-000000000101",
		"019aa605-0000-7000-8000-000000000102",
		"019aa605-0000-7000-8000-000000000103",
		"019aa605-0000-7000-8000-000000000104",
	}
	for idx, id := range accessibleIDs {
		tbl := tblOpen
		if idx%2 == 1 {
			tbl = tblStandalone
		}
		repo.webhooks[id] = &models.WebhookConfig{
			ID:              id,
			TableInstanceID: tbl.ID,
			ColumnID:        "col-a",
			WorkspaceID:     wsID,
			Type:            models.WebhookDirectionIncoming,
			IsActive:        true,
			TableInstance:   tbl,
		}
	}

	nonMemberCtx := context.WithValue(context.Background(), contextkeys.UserID, "user-nonmember")

	p1, err := svc.GetWebhooksByWorkspace(nonMemberCtx, wsID, &requests.ListWebhooksQuery{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 2},
	})
	require.NoError(t, err)
	assert.Equal(t, 4, p1.Pagination.Total, "total must exclude restricted webhooks")
	assert.Equal(t, 2, p1.Pagination.TotalPages)
	require.Len(t, p1.Data, 2, "page 1 must be full even when earlier SQL rows were restricted")
	assert.Equal(t, accessibleIDs[0], p1.Data[0].ID)
	assert.Equal(t, accessibleIDs[1], p1.Data[1].ID)

	p2, err := svc.GetWebhooksByWorkspace(nonMemberCtx, wsID, &requests.ListWebhooksQuery{
		PaginationQuery: requests.PaginationQuery{Page: 2, Limit: 2},
	})
	require.NoError(t, err)
	assert.Equal(t, 4, p2.Pagination.Total)
	assert.Equal(t, 2, p2.Pagination.TotalPages)
	require.Len(t, p2.Data, 2)
	assert.Equal(t, accessibleIDs[2], p2.Data[0].ID)
	assert.Equal(t, accessibleIDs[3], p2.Data[1].ID)

	p3, err := svc.GetWebhooksByWorkspace(nonMemberCtx, wsID, &requests.ListWebhooksQuery{
		PaginationQuery: requests.PaginationQuery{Page: 3, Limit: 2},
	})
	require.NoError(t, err)
	assert.Equal(t, 4, p3.Pagination.Total)
	assert.Equal(t, 2, p3.Pagination.TotalPages)
	assert.Empty(t, p3.Data)
}

func TestWebhookWorkbookRBAC_ReadMutateReplayEnforcement(t *testing.T) {
	const (
		wsID           = "019aa605-0000-7000-8000-000000000001"
		tblRestricted  = "019aa605-0000-7000-8000-000000000011"
		whRestrictedID = "019aa605-0000-7000-8000-000000000101"
		evRestrictedID = "019aa605-0000-7000-8000-000000000201"
	)

	t.Run("workspace editor without restricted workbook access is denied all operations", func(t *testing.T) {
		svc, _ := newWebhookWorkbookRBACFixture()
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-nonmember")

		_, err := svc.GetWebhookByID(ctx, wsID, whRestrictedID)
		assertForbidden(t, err)

		_, err = svc.GetWebhookEvents(ctx, wsID, whRestrictedID, &requests.WebhookEventsQuery{PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 10}})
		assertForbidden(t, err)

		_, err = svc.CreateWebhook(ctx, wsID, "org-1", "user-nonmember", &requests.CreateWebhookRequest{
			TableInstanceID: tblRestricted,
			Type:            models.WebhookDirectionIncoming,
		})
		assertForbidden(t, err)

		inactive := false
		_, err = svc.UpdateWebhook(ctx, wsID, whRestrictedID, &requests.UpdateWebhookRequest{IsActive: &inactive})
		assertForbidden(t, err)

		err = svc.DeleteWebhook(ctx, wsID, whRestrictedID)
		assertForbidden(t, err)

		_, err = svc.ReplayWebhookEvent(ctx, wsID, whRestrictedID, evRestrictedID)
		assertForbidden(t, err)
	})

	t.Run("workspace editor with workbook VIEWER can read/list events but cannot mutate or replay", func(t *testing.T) {
		svc, _ := newWebhookWorkbookRBACFixture()
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-wb-viewer")

		wh, err := svc.GetWebhookByID(ctx, wsID, whRestrictedID)
		require.NoError(t, err)
		assert.Equal(t, whRestrictedID, wh.ID)

		evs, err := svc.GetWebhookEvents(ctx, wsID, whRestrictedID, &requests.WebhookEventsQuery{PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 10}})
		require.NoError(t, err)
		assert.Len(t, evs.Data, 1)

		_, err = svc.CreateWebhook(ctx, wsID, "org-1", "user-wb-viewer", &requests.CreateWebhookRequest{
			TableInstanceID: tblRestricted,
			Type:            models.WebhookDirectionIncoming,
		})
		assertForbidden(t, err)

		inactive := false
		_, err = svc.UpdateWebhook(ctx, wsID, whRestrictedID, &requests.UpdateWebhookRequest{IsActive: &inactive})
		assertForbidden(t, err)

		err = svc.DeleteWebhook(ctx, wsID, whRestrictedID)
		assertForbidden(t, err)

		_, err = svc.ReplayWebhookEvent(ctx, wsID, whRestrictedID, evRestrictedID)
		assertForbidden(t, err)
	})

	t.Run("workspace editor with workbook EDITOR can mutate and replay", func(t *testing.T) {
		svc, _ := newWebhookWorkbookRBACFixture()
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-wb-editor")

		inactive := false
		updated, err := svc.UpdateWebhook(ctx, wsID, whRestrictedID, &requests.UpdateWebhookRequest{IsActive: &inactive})
		require.NoError(t, err)
		assert.False(t, updated.IsActive)

		replayed, err := svc.ReplayWebhookEvent(ctx, wsID, whRestrictedID, evRestrictedID)
		require.NoError(t, err)
		assert.Equal(t, models.WebhookEventStatusSuccess, replayed.Status)

		err = svc.DeleteWebhook(ctx, wsID, whRestrictedID)
		require.NoError(t, err)

		created, err := svc.CreateWebhook(ctx, wsID, "org-1", "user-wb-editor", &requests.CreateWebhookRequest{
			TableInstanceID: tblRestricted,
			Type:            models.WebhookDirectionIncoming,
		})
		require.NoError(t, err)
		assert.Equal(t, tblRestricted, created.TableInstanceID)
	})

	t.Run("workspace admin retains full access to restricted workbook webhooks", func(t *testing.T) {
		svc, _ := newWebhookWorkbookRBACFixture()
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-ws-admin")

		_, err := svc.GetWebhookByID(ctx, wsID, whRestrictedID)
		require.NoError(t, err)

		_, err = svc.ReplayWebhookEvent(ctx, wsID, whRestrictedID, evRestrictedID)
		require.NoError(t, err)

		err = svc.DeleteWebhook(ctx, wsID, whRestrictedID)
		require.NoError(t, err)
	})
}
