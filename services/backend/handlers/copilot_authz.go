package handlers

import (
	"context"
	"errors"
	"strings"

	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"gorm.io/gorm"
)

type copilotSystemCallKey struct{}
type copilotCaller struct{ userID, organizationID string }
type copilotCallerKey struct{}

// CopilotIdentityInterceptor binds the trusted agent's identity metadata to workspace requests.
// Register it after the interceptor that authenticates the agent's shared secret.
func CopilotIdentityInterceptor(allowSystemOverride bool) grpc.UnaryServerInterceptor {
	type workspaceRequest interface {
		GetWorkspaceId() string
		GetUserId() string
		GetOrganizationId() string
		ProtoReflect() protoreflect.Message
	}
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		scoped, ok := req.(workspaceRequest)
		if !ok || !strings.HasPrefix(info.FullMethod, "/copilot.") {
			return next(ctx, req)
		}
		userID, orgID, err := copilotIdentity(ctx, scoped.GetUserId(), scoped.GetOrganizationId())
		if err != nil {
			return nil, err
		}
		ctx = context.WithValue(ctx, copilotCallerKey{}, copilotCaller{userID, orgID})
		message := scoped.ProtoReflect()
		for field, value := range map[protoreflect.Name]string{"user_id": userID, "organization_id": orgID} {
			if value != "" {
				message.Set(message.Descriptor().Fields().ByName(field), protoreflect.ValueOfString(value))
			}
		}

		if allowSystemOverride && userID == "" {
			md, _ := metadata.FromIncomingContext(ctx)
			if values := md.Get("x-copilot-system"); len(values) == 1 && values[0] == "true" {
				ctx = context.WithValue(ctx, copilotSystemCallKey{}, true)
			}
		}
		return next(ctx, req)
	}
}

func copilotIdentity(ctx context.Context, userID, organizationID string) (string, string, error) {
	if caller, ok := ctx.Value(copilotCallerKey{}).(copilotCaller); ok {
		return caller.userID, caller.organizationID, nil
	}
	md, _ := metadata.FromIncomingContext(ctx)
	userID, err := copilotIdentityValue(md, userID, "x-user-id", "user-id")
	if err != nil {
		return "", "", err
	}
	organizationID, err = copilotIdentityValue(md, organizationID, "x-organization-id", "organization-id")
	return userID, organizationID, err
}

func copilotIdentityValue(md metadata.MD, body string, keys ...string) (string, error) {
	value := strings.TrimSpace(body)
	for _, key := range keys {
		for _, raw := range md.Get(key) {
			incoming := strings.TrimSpace(raw)
			if incoming == "" || (value != "" && value != incoming) {
				return "", status.Error(codes.PermissionDenied, "conflicting Copilot caller identity")
			}
			value = incoming
		}
	}
	return value, nil
}

// authorizeWorkspace verifies the active workspace, organization and caller's minimum role.
func (h *CopilotGRPCHandler) authorizeWorkspace(ctx context.Context, workspaceID, organizationID, userID string, minRole models.WorkspaceRole) error {
	if workspaceID == "" {
		return status.Error(codes.InvalidArgument, "workspace_id is required")
	}
	userID, organizationID, err := copilotIdentity(ctx, userID, organizationID)
	if err != nil {
		return err
	}
	systemCall, _ := ctx.Value(copilotSystemCallKey{}).(bool)
	if userID == "" && !systemCall {
		return status.Error(codes.Unauthenticated, "user_id is required")
	}

	ws, err := h.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil || ws == nil || !ws.IsActive || ws.DeletedAt != nil {
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			h.logger.WithError(ctx, err).WithField("workspace_id", workspaceID).Warn("Copilot authz: workspace lookup failed")
		}
		return status.Error(codes.PermissionDenied, "workspace access denied")
	}
	if organizationID != "" && organizationID != ws.OrgID {
		return status.Error(codes.PermissionDenied, "workspace access denied")
	}
	if userID == "" {
		return nil
	}

	method, _ := grpc.Method(ctx)
	switch method {
	case agentpb.CreditsService_ReserveCredits_FullMethodName, agentpb.CreditsService_FinalizeCredits_FullMethodName:
		minRole = models.WorkspaceRoleEditor
	}
	member, err := h.repo.GetWorkspaceMember(ctx, workspaceID, userID)
	if err != nil || member == nil || member.DeletedAt.Valid || !models.HasWorkspaceRoleOrAbove(member.Role, minRole) {
		return status.Error(codes.PermissionDenied, "workspace access denied")
	}
	return nil
}

// authorizeWorkspaceUser requires a user for RPCs whose write must be attributed to one.
func (h *CopilotGRPCHandler) authorizeWorkspaceUser(ctx context.Context, workspaceID, organizationID, userID string, minRole models.WorkspaceRole) error {
	userID, organizationID, err := copilotIdentity(ctx, userID, organizationID)
	if err != nil {
		return err
	}
	if userID == "" {
		return status.Error(codes.InvalidArgument, "user_id is required")
	}
	return h.authorizeWorkspace(ctx, workspaceID, organizationID, userID, minRole)
}
