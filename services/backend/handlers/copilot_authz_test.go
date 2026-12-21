package handlers

import (
	"context"
	"github.com/stretchr/testify/require"
	"net"
	"testing"
	"time"

	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"gorm.io/gorm"
)

// fakeCopilotRepo answers only the two lookups the Copilot authorization needs.
type fakeCopilotRepo struct {
	data.RepositoryManager
	ws      *models.Workspace
	members map[string]models.WorkspaceRole // userID -> role
}

func (f *fakeCopilotRepo) GetWorkspaceByID(_ context.Context, id string) (*models.Workspace, error) {
	if f.ws == nil || f.ws.ID != id {
		return nil, gorm.ErrRecordNotFound
	}
	return f.ws, nil
}

func (f *fakeCopilotRepo) GetWorkspaceMember(_ context.Context, _ string, userID string) (*models.WorkspaceMember, error) {
	role, ok := f.members[userID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return &models.WorkspaceMember{UserID: userID, Role: role}, nil
}

func TestCopilotAuthorizeWorkspace(t *testing.T) {
	h := newHandlerWithQuota(nil)
	h.repo = &fakeCopilotRepo{
		ws:      &models.Workspace{ID: "ws-1", OrgID: "org-1", IsActive: true},
		members: map[string]models.WorkspaceRole{"editor": models.WorkspaceRoleEditor, "viewer": models.WorkspaceRoleViewer},
	}
	ctx := context.Background()
	cases := []struct {
		name            string
		ws, org, user   string
		wantCode        codes.Code
		requireUserForm bool
	}{
		{"editor ok", "ws-1", "org-1", "editor", codes.OK, true},
		{"viewer denied", "ws-1", "org-1", "viewer", codes.PermissionDenied, true},
		{"non-member denied", "ws-1", "org-1", "stranger", codes.PermissionDenied, true},
		{"foreign workspace", "ws-2", "org-1", "editor", codes.PermissionDenied, true},
		{"org mismatch", "ws-1", "org-2", "editor", codes.PermissionDenied, true},
		{"missing user", "ws-1", "org-1", "", codes.InvalidArgument, true},
		{"no user, workspace only", "ws-1", "org-1", "", codes.Unauthenticated, false},
		{"viewer, org mismatch", "ws-1", "org-2", "viewer", codes.PermissionDenied, false},
	}
	for _, c := range cases {
		var err error
		if c.requireUserForm {
			err = h.authorizeWorkspaceUser(ctx, c.ws, c.org, c.user, models.WorkspaceRoleEditor)
		} else {
			err = h.authorizeWorkspace(ctx, c.ws, c.org, c.user, models.WorkspaceRoleViewer)
		}
		if got := status.Code(err); got != c.wantCode {
			t.Errorf("%s: got %v, want %v", c.name, got, c.wantCode)
		}
	}
}

func TestCopilotRPCsRejectForeignPrincipal(t *testing.T) {
	h := newHandlerWithQuota(nil)
	h.repo = &fakeCopilotRepo{ws: &models.Workspace{ID: "ws-1", OrgID: "org-1", IsActive: true}}
	ctx := context.Background()

	if _, err := h.CreatePrompt(ctx, &agentpb.CreatePromptRequest{WorkspaceId: "ws-1", UserId: "stranger"}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("CreatePrompt: %v", err)
	}
	if _, err := h.CloneTemplate(ctx, &agentpb.CloneTemplateRequest{WorkspaceId: "ws-1", OrganizationId: "org-1", UserId: "stranger"}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("CloneTemplate: %v", err)
	}
	if _, err := h.GetCsvRows(metadata.NewIncomingContext(ctx, metadata.Pairs("user-id", "stranger")), &agentpb.GetCsvRowsRequest{WorkspaceId: "ws-other", FileId: "ws-other/x.csv"}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("GetCsvRows: %v", err)
	}
	h.quota = &fakeQuotaService{initiateFn: func(context.Context, string, string, string, string, int, string, int) (*interfaces.ReserveDecision, error) {
		t.Error("quota reserved for a mismatched organization")
		return nil, nil
	}}
	if _, err := h.ReserveCredits(metadata.NewIncomingContext(ctx, metadata.Pairs("user-id", "stranger")), &agentpb.ReserveCreditsRequest{WorkspaceId: "ws-1", OrganizationId: "org-victim", JobId: "j", EstimatedCredits: 1, Fingerprint: "f"}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("ReserveCredits: %v", err)
	}
}

func TestCopilotMetadataMembershipAndRole(t *testing.T) {
	h := newHandlerWithQuota(nil)
	h.repo = &fakeCopilotRepo{
		ws:      &models.Workspace{ID: "ws-1", OrgID: "org-1", IsActive: true},
		members: map[string]models.WorkspaceRole{"viewer": models.WorkspaceRoleViewer, "editor": models.WorkspaceRoleEditor},
	}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "viewer", "organization-id", "org-1"))
	if err := h.authorizeWorkspace(ctx, "ws-1", "", "", models.WorkspaceRoleViewer); err != nil {
		t.Fatal(err)
	}
	if err := h.authorizeWorkspace(ctx, "ws-1", "", "", models.WorkspaceRoleEditor); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("viewer was allowed to write: %v", err)
	}
	if err := h.authorizeWorkspace(ctx, "ws-1", "", "editor", models.WorkspaceRoleEditor); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("conflicting identities were accepted: %v", err)
	}
	h.repo.(*fakeCopilotRepo).ws.IsActive = false
	if err := h.authorizeWorkspace(ctx, "ws-1", "", "", models.WorkspaceRoleViewer); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("inactive workspace was accepted: %v", err)
	}
}

func (f *fakeCopilotRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	return nil, nil
}

func TestCopilotGRPCWorkspaceIdentityAndRole(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "override disabled"
		if enabled {
			name = "override enabled"
		}
		t.Run(name, func(t *testing.T) {
			h := newHandlerWithQuota(&fakeQuotaService{
				initiateFn: func(context.Context, string, string, string, string, int, string, int) (*interfaces.ReserveDecision, error) {
					return &interfaces.ReserveDecision{Allowed: true}, nil
				},
			})
			h.repo = &fakeCopilotRepo{
				ws:      &models.Workspace{ID: "ws-1", OrgID: "org-1", IsActive: true},
				members: map[string]models.WorkspaceRole{"viewer": models.WorkspaceRoleViewer, "editor": models.WorkspaceRoleEditor},
			}
			lis := bufconn.Listen(1 << 20)
			server := grpc.NewServer(grpc.UnaryInterceptor(CopilotIdentityInterceptor(enabled)))
			agentpb.RegisterCreditsServiceServer(server, h)
			agentpb.RegisterBillingServiceServer(server, h)
			t.Cleanup(server.Stop)
			go func() { _ = server.Serve(lis) }()
			conn, err := grpc.NewClient("passthrough:///copilot",
				grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
				grpc.WithTransportCredentials(insecure.NewCredentials()))
			require.NoError(t, err)
			t.Cleanup(func() { _ = conn.Close() })

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			billing := agentpb.NewBillingServiceClient(conn)
			credits := agentpb.NewCreditsServiceClient(conn)
			wsReq := &agentpb.WorkspaceEntitlementsRequest{WorkspaceId: "ws-1"}
			creditReq := &agentpb.ReserveCreditsRequest{WorkspaceId: "ws-1", JobId: "job", EstimatedCredits: 1, Fingerprint: "fp"}

			viewerCtx := metadata.AppendToOutgoingContext(ctx, "user-id", "viewer", "x-organization-id", "org-1")
			_, err = billing.GetWorkspaceEntitlements(viewerCtx, wsReq)
			require.NoError(t, err)
			_, err = credits.ReserveCredits(viewerCtx, creditReq)
			require.Equal(t, codes.PermissionDenied, status.Code(err))

			editorCtx := metadata.AppendToOutgoingContext(ctx, "x-user-id", "editor", "organization-id", "org-1")
			reserved, err := credits.ReserveCredits(editorCtx, creditReq)
			require.NoError(t, err)
			require.True(t, reserved.GetAllowed())

			viewer := "viewer"
			_, err = billing.GetWorkspaceEntitlements(ctx, &agentpb.WorkspaceEntitlementsRequest{WorkspaceId: "ws-1", UserId: &viewer})
			require.NoError(t, err)
			_, err = billing.GetWorkspaceEntitlements(editorCtx, &agentpb.WorkspaceEntitlementsRequest{WorkspaceId: "ws-1", UserId: &viewer})
			require.Equal(t, codes.PermissionDenied, status.Code(err))
			_, err = billing.GetWorkspaceEntitlements(ctx, wsReq)
			require.Equal(t, codes.Unauthenticated, status.Code(err))

			systemCtx := metadata.AppendToOutgoingContext(ctx, "x-copilot-system", "true")
			_, err = billing.GetWorkspaceEntitlements(systemCtx, wsReq)
			if enabled {
				require.NoError(t, err)
			} else {
				require.Equal(t, codes.Unauthenticated, status.Code(err))
			}
		})
	}
}
