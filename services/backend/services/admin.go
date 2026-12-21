package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// AdminDeleteUser soft-deletes a user by their internal user ID:
//  1. Soft-deletes the user (audited as an admin action) to handle ownership transfers and DB soft-delete.
//  2. Deletes the user from Clerk so they cannot log back in.
func (s *service) AdminDeleteUser(ctx context.Context, userID string) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return fmt.Errorf("user not found")
	}

	// Run the existing soft-delete flow (ownership transfer, audit log, etc.)
	if err := s.softDeleteUser(ctx, user.ClerkUserID, models.AuditSourceAdminAction); err != nil {
		return fmt.Errorf("failed to soft delete user: %w", err)
	}

	disconnectUserStreams(userID)

	// Delete from Clerk so the user cannot sign in again. Local accounts
	// (ClerkUserID "local:<id>") have no Clerk user to delete.
	if user.ClerkUserID != "" && !strings.HasPrefix(user.ClerkUserID, "local:") {
		if err := s.clerkClient.DeleteUser(ctx, user.ClerkUserID); err != nil {
			// Log but don't fail — DB is already cleaned up
			s.logger.WithError(ctx, err).WithFields(logrus.Fields{
				"user_id":       userID,
				"clerk_user_id": user.ClerkUserID,
			}).Warn("Failed to delete user from Clerk during admin delete")
		}
	}

	return nil
}

// AdminDeleteWorkspace clears credentials and cached data, then soft-deletes the workspace.
func (s *service) AdminDeleteWorkspace(ctx context.Context, workspaceID string) error {
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get workspace: %w", err)
	}
	if workspace == nil {
		return fmt.Errorf("workspace not found")
	}

	// Delete integration credentials from Secret Manager
	if s.secretsManagerClient != nil {
		org, orgErr := s.repo.GetOrganizationByID(ctx, workspace.OrgID)
		if orgErr != nil {
			s.logger.WithError(ctx, orgErr).Warn("Failed to get org for Secret Manager cleanup on admin workspace delete")
		} else if org != nil {
			integrations, intErr := s.repo.GetWorkspaceIntegrationConnections(ctx, workspaceID, "")
			if intErr != nil {
				s.logger.WithError(ctx, intErr).Warn("Failed to get integrations for Secret Manager cleanup on admin workspace delete")
			} else {
				for _, conn := range integrations {
					if authType, _ := conn.AuthConfig["auth_type"].(string); authType == "composio" {
						continue
					}
					if err := clients.DeleteCrmCredentials(ctx, s.secretsManagerClient, org.ID, workspaceID, conn.PackageID); err != nil {
						s.logger.WithError(ctx, err).Warn("Failed to delete Secret Manager key on admin workspace delete")
					}
				}
			}
		}
	}

	// Revoke Composio connected accounts for this workspace before soft-deleting DB records
	s.revokeWorkspaceComposioConnections(ctx, workspaceID)

	// Soft-delete the workspace
	if err := s.repo.SoftDeleteWorkspace(ctx, workspaceID); err != nil {
		return fmt.Errorf("failed to soft delete workspace: %w", err)
	}

	// Clear Redis cache keys for this workspace
	if err := s.redisClient.DeleteByPattern(ctx, fmt.Sprintf("*%s*", workspaceID)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to clear Redis keys on admin workspace delete")
	}

	return nil
}

// AdminListUsers returns a paginated, searchable list of users for the admin panel.
func (s *service) AdminListUsers(ctx context.Context, search string, page int, limit int) (map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	users, total, err := s.repo.AdminListUsers(ctx, search, page, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	return map[string]interface{}{
		"data": users,
		"pagination": map[string]interface{}{
			"page":       page,
			"limit":      limit,
			"total":      total,
			"totalPages": totalPages,
		},
	}, nil
}

// AdminListWorkspaces returns a paginated, searchable list of workspaces for the admin panel.
func (s *service) AdminListWorkspaces(ctx context.Context, search string, page int, limit int) (map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	workspaces, total, err := s.repo.AdminListWorkspaces(ctx, search, page, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list workspaces: %w", err)
	}

	result := make([]map[string]interface{}, 0, len(workspaces))
	for _, ws := range workspaces {
		result = append(result, map[string]interface{}{
			"id":        ws.ID,
			"name":      ws.Name,
			"orgId":     ws.OrgID,
			"userId":    ws.UserID,
			"isActive":  ws.IsActive,
			"createdAt": ws.CreatedAt,
		})
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	return map[string]interface{}{
		"data": result,
		"pagination": map[string]interface{}{
			"page":       page,
			"limit":      limit,
			"total":      total,
			"totalPages": totalPages,
		},
	}, nil
}

// AdminGetWorkspace returns a single workspace enriched with its subscription (including plan name)
// and all workspace members for the admin panel.
func (s *service) AdminGetWorkspace(ctx context.Context, workspaceID string) (map[string]interface{}, error) {
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}
	if workspace == nil {
		return nil, nil
	}

	result := map[string]interface{}{
		"id":        workspace.ID,
		"name":      workspace.Name,
		"orgId":     workspace.OrgID,
		"userId":    workspace.UserID,
		"isActive":  workspace.IsActive,
		"createdAt": workspace.CreatedAt,
	}

	// Fetch subscription and resolve plan name
	sub, subErr := s.repo.GetSubscriptionByWorkspaceID(ctx, workspaceID)
	if subErr != nil {
		s.logger.WithError(ctx, subErr).Warn("Failed to fetch subscription for admin workspace detail")
	} else if sub != nil {
		subEntry := map[string]interface{}{
			"id":               sub.ID,
			"status":           sub.Status,
			"planId":           sub.PlanId,
			"term":             sub.Term,
			"currentPeriodEnd": sub.CurrentPeriodEnd,
		}
		if sub.PlanId != nil && *sub.PlanId != "" {
			if plan, planErr := s.repo.GetPlanByID(ctx, *sub.PlanId); planErr == nil && plan != nil {
				subEntry["planName"] = plan.Title
			}
		}
		result["subscription"] = subEntry
	}

	// Fetch workspace members with user info
	members, membErr := s.repo.GetWorkspaceMembers(ctx, workspaceID, 0, 0, "")
	if membErr != nil {
		s.logger.WithError(ctx, membErr).Warn("Failed to fetch members for admin workspace detail")
	} else {
		memberList := make([]map[string]interface{}, 0, len(members))
		for _, m := range members {
			entry := map[string]interface{}{
				"id":        m.ID,
				"userId":    m.UserID,
				"role":      m.Role,
				"createdAt": m.CreatedAt,
			}
			if m.User != nil {
				entry["user"] = map[string]interface{}{
					"id":        m.User.ID,
					"email":     m.User.Email,
					"firstName": m.User.FirstName,
					"lastName":  m.User.LastName,
					"avatarUrl": m.User.AvatarUrl,
				}
			}
			memberList = append(memberList, entry)
		}
		result["members"] = memberList
	}

	return result, nil
}

// AdminGetCopilotMessages returns a paginated, filterable admin list of copilot chat messages.
func (s *service) AdminGetCopilotMessages(ctx context.Context, chatID string, req *requests.AdminGetCopilotMessagesRequest) (map[string]interface{}, error) {
	messages, total, err := s.repo.AdminGetCopilotMessagesByChatID(
		ctx,
		chatID,
		req.Page,
		req.Limit,
		req.Order,
		req.MessageTypes,
		req.Role,
		req.IsError,
		req.IsFinal,
		req.IncludeDeleted,
		req.Search,
		req.MetadataSearch,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get copilot messages: %w", err)
	}

	totalPages := total / req.Limit
	if total%req.Limit != 0 {
		totalPages++
	}

	return map[string]interface{}{
		"data": responses.ToAdminCopilotMessagesResponse(messages),
		"pagination": map[string]interface{}{
			"page":       req.Page,
			"limit":      req.Limit,
			"total":      total,
			"totalPages": totalPages,
		},
	}, nil
}

// AdminGetCopilotChats returns a paginated, filterable admin list of copilot chats.
func (s *service) AdminGetCopilotChats(ctx context.Context, req *requests.AdminGetCopilotChatsRequest) (map[string]interface{}, error) {
	chats, total, err := s.repo.AdminGetCopilotChats(
		ctx,
		req.Page,
		req.Limit,
		req.Order,
		req.Search,
		req.WorkspaceID,
		req.OrganizationID,
		req.UserID,
		req.IncludeDeleted,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get copilot chats: %w", err)
	}

	totalPages := total / req.Limit
	if total%req.Limit != 0 {
		totalPages++
	}

	return map[string]interface{}{
		"data": responses.ToAdminCopilotChatsResponse(chats),
		"pagination": map[string]interface{}{
			"page":       req.Page,
			"limit":      req.Limit,
			"total":      total,
			"totalPages": totalPages,
		},
	}, nil
}
