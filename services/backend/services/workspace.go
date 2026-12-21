package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/wsslug"
	tablesse "github.com/texauhq/texau-v3-workflows/services/backend/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"golang.org/x/sync/errgroup"
)

// assignFreePlan sets up the default plan while the onboarding lock is held.
// If setup fails, /users/me retries it.
func (s *service) assignFreePlan(ctx context.Context, workspaceID, orgID string) *starterGrant {
	if _, err := s.attachStarterSubscriptionLocked(ctx, workspaceID, orgID); err != nil {
		s.logger.WithError(ctx, err).WithField("workspace_id", workspaceID).Error("Failed to assign self-host plan; workspace created without a subscription")
	}
	return nil
}

// WorkspaceSlugStatus returns "" when slug is free for a new workspace, else wsslug.Invalid,
// wsslug.Reserved or wsslug.Taken. Slugs are unique across all workspaces, so the answer tells
// the caller that some workspace uses the slug, but never which one. The route is rate limited.
func (s *service) WorkspaceSlugStatus(ctx context.Context, slug string) (string, error) {
	if problem := wsslug.Problem(slug); problem != "" {
		return problem, nil
	}
	taken, err := s.repo.WorkspaceSlugExists(ctx, slug)
	if err != nil {
		return "", err
	}
	if taken {
		return wsslug.Taken, nil
	}
	return "", nil
}

// workspaceNameCounterPattern matches "name N" to extract base name and counter
var workspaceNameCounterPattern = regexp.MustCompile(`^(.+) (\d+)$`)

// ==================== WORKSPACE OPERATIONS ====================

const systemOrganizationID = "00000000-0000-4000-8000-000000000001"

// CreateWorkspace creates a workspace in the given organization. Without organisationId it goes
// to the organization of the oldest workspace the user owns, and a user who owns none gets their
// own organization too, also while an invite or a colleague's workspace is waiting.
func (s *service) CreateWorkspace(ctx context.Context, userID string, userEmail string, req *requests.CreateWorkspaceRequest) (*responses.CreateWorkspaceResult, error) {
	if userID == "" {
		return nil, backendErrors.NewUnauthorizedError("Authentication required")
	}
	if err := s.validateCreateWorkspace(req); err != nil {
		return nil, err
	}
	delete(req.Settings, models.WorkspaceSettingCheckoutFailed) // only the server sets it
	orgID := req.OrganisationID
	if orgID == "" {
		owned, _, err := s.findWorkspace(ctx, userID, true)
		if err != nil {
			return nil, err
		}
		if owned != nil {
			orgID = owned.OrgID
		}
	}

	withCheckout := false
	var workspace *models.Workspace
	var err error
	if orgID == "" {
		workspace, err = s.createFirstWorkspace(ctx, userID, req, withCheckout)
	} else {
		workspace, err = s.createWorkspaceInOrganization(ctx, userID, orgID, req, withCheckout)
	}
	switch {
	case errors.Is(err, data.ErrWorkspaceSlugTaken):
		return nil, backendErrors.NewConflictError("This workspace URL is taken by another workspace.", map[string]interface{}{"slug": wsslug.Taken})
	case err != nil && isOnboardingLockBusy(err):
		return nil, unavailableError(err)
	case err != nil:
		return nil, err
	}

	// Convert workspace to response format
	workspaceResponse := responses.ToWorkspaceResponse(workspace, nil)

	// Create result with workspace
	result := &responses.CreateWorkspaceResult{
		Workspace: workspaceResponse,
	}

	user, _ := s.repo.GetUserByID(ctx, userID)
	actorName := userID
	if user != nil {
		if fullName := strings.TrimSpace(user.FirstName + " " + user.LastName); fullName != "" {
			actorName = fullName
		}
	}
	details := map[string]interface{}{"userID": userID, "userEmail": userEmail, "workspaceID": workspace.ID, "workspaceName": workspace.Name}
	message := fmt.Sprintf("Workspace %s was created by %s", workspace.Name, actorName)
	source := models.AuditSourceSystem
	auditLog := models.AuditLog{
		CreatedAt:   time.Now(),
		EventType:   models.EventTypeTableColumnUpdated,
		WorkspaceID: &workspace.ID,
		Details:     &details,
		Message:     &message,
		Source:      &source,
	}
	_ = s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog))

	return result, nil
}

// validateCreateWorkspace checks the slug and optional redirect URLs before any writes.
func (s *service) validateCreateWorkspace(req *requests.CreateWorkspaceRequest) error {
	if req.PlanKey != nil && *req.PlanKey != "" {
		if req.SuccessUrl == nil || *req.SuccessUrl == "" {
			return backendErrors.NewValidationError("successUrl is required when planKey is provided", nil)
		}
		if req.CancelUrl == nil || *req.CancelUrl == "" {
			return backendErrors.NewValidationError("cancelUrl is required when planKey is provided", nil)
		}
		const placeholderWorkspaceID = "00000000-0000-0000-0000-000000000000"
		previewSuccess := strings.ReplaceAll(*req.SuccessUrl, "{WORKSPACE_ID}", placeholderWorkspaceID)
		previewCancel := strings.ReplaceAll(*req.CancelUrl, "{WORKSPACE_ID}", placeholderWorkspaceID)
		frontendURL := ""
		if s.config != nil {
			frontendURL = s.config.FrontendURL
		}
		if !utils.IsAllowedRedirectURL(previewSuccess, frontendURL) || !utils.IsAllowedRedirectURL(previewCancel, frontendURL) {
			return backendErrors.NewValidationError("Invalid redirect URL", nil)
		}
	}
	if req.Slug != nil && *req.Slug != "" {
		if problem := wsslug.Problem(*req.Slug); problem != "" {
			return backendErrors.NewValidationError("This workspace URL cannot be used.", map[string]interface{}{"slug": problem})
		}
	}
	return nil
}

// createFirstWorkspace serializes first-workspace creation under the onboarding lock.
func (s *service) createFirstWorkspace(ctx context.Context, userID string, req *requests.CreateWorkspaceRequest, withCheckout bool) (*models.Workspace, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return nil, backendErrors.NewUnauthorizedError("Authentication required")
	}
	result, err := s.provisionWorkspace(ctx, user, workspaceOptions{
		Name: req.Name, Slug: requestedSlug(req), ForceOwn: true, description: req.Description, settings: req.Settings,
	})
	if err != nil {
		return nil, err
	}
	return result.workspace, nil
}

// requestedSlug is nil when the repository has to pick a slug from the name.
func requestedSlug(req *requests.CreateWorkspaceRequest) *string {
	if req.Slug == nil || *req.Slug == "" {
		return nil
	}
	return req.Slug
}

// createWorkspaceInOrganization adds a workspace to an organization the user may manage.
func (s *service) createWorkspaceInOrganization(ctx context.Context, userID, orgID string, req *requests.CreateWorkspaceRequest, withCheckout bool) (*models.Workspace, error) {
	org, err := s.repo.GetOrganizationByID(ctx, orgID)
	if err != nil || org == nil {
		return nil, backendErrors.NewNotFoundError("Organization")
	}
	if org.ID == systemOrganizationID || org.Slug == "__system__" {
		return nil, backendErrors.NewNotFoundError("Organization")
	}
	if org.UserID != userID {
		if err := s.requireOrganizationAccess(ctx, userID, org.ID, true); err != nil {
			return nil, err
		}
	}

	workspace := &models.Workspace{
		Slug:        requestedSlug(req),
		Description: req.Description,
		Settings:    req.Settings,
		OrgID:       org.ID,
		UserID:      userID,
		IsActive:    true,
	}

	// The lock and the transaction keep a parallel /users/me from seeing the workspace before it
	// has its owner and plan.
	var grant *starterGrant
	var unpaid *models.Workspace
	if err := s.withWorkspaceOnboardingLock(ctx, userID, func(lockCtx context.Context) error {
		return s.repo.WithTransaction(lockCtx, func(txCtx context.Context) error {
			// Before the insert: the new row references the organization, and two parallel
			// inserts that then ask for this lock would deadlock.
			if _, err := s.repo.GetOrganizationByIDForUpdate(txCtx, org.ID); err != nil {
				return err
			}

			// Name conflict: generate unique name with counter
			workspace.Name = req.Name
			existingWorkspace, err := s.repo.GetWorkspaceByNameAndOrgID(txCtx, workspace.Name, org.ID)
			if err != nil {
				return fmt.Errorf("failed to check workspace name: %w", err)
			}
			if existingWorkspace != nil {
				if workspace.Name, err = s.generateUniqueWorkspaceName(txCtx, workspace.Name, org.ID); err != nil {
					return err
				}
			}

			if err := s.repo.CreateWorkspace(txCtx, workspace); err != nil {
				return err
			}
			if err := s.repo.CreateWorkspaceMember(txCtx, &models.WorkspaceMember{
				WorkspaceID: workspace.ID,
				UserID:      userID,
				Role:        models.WorkspaceRoleOwner,
			}); err != nil {
				return fmt.Errorf("failed to create workspace owner: %w", err)
			}
			if !withCheckout {
				grant = s.assignFreePlan(txCtx, workspace.ID, org.ID)
			}
			return nil
		})
	}); err != nil {
		return nil, err
	}
	if unpaid != nil {
		return unpaid, nil
	}

	// Track Workspace Created event in PostHog
	if err := s.TrackWorkspaceCreated(ctx, userID, workspace.ID, workspace.Name, "signup", org.PlanTier); err != nil {
		// Log error but don't fail the workspace creation
		s.logger.WithError(ctx, err).Warn("Failed to track Workspace Created event")
	}

	// Track User Added to Workspace event in PostHog (owner added when workspace created)
	if err := s.TrackUserAddedToWorkspace(ctx, userID, workspace.ID, "signup", string(models.WorkspaceRoleOwner), 1); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to track User Added to Workspace event")
	}

	if err := s.finishStarterGrant(ctx, grant); err != nil {
		s.logger.WithError(ctx, err).WithField("workspace_id", workspace.ID).Error("Failed to finish the workspace plan; the next /users/me retries")
	}
	return workspace, nil
}

func (s *service) GetUserWorkspaces(ctx context.Context, userID string) ([]map[string]interface{}, error) {
	// Get workspaces where user is creator OR member (via JOIN)
	workspaces, err := s.repo.GetAllWorkspacesByUserId(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Get all workspace IDs
	workspaceIDs := make([]string, 0, len(workspaces))
	for _, ws := range workspaces {
		workspaceIDs = append(workspaceIDs, ws.ID)
	}

	// Batch fetch all member roles (eliminates N+1 per-workspace GetWorkspaceMember calls)
	memberRoles, err := s.repo.GetWorkspaceMemberRolesByWorkspaceIDs(ctx, userID, workspaceIDs)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspace member roles")
		memberRoles = make(map[string]models.WorkspaceRole)
	}

	result := make([]map[string]interface{}, 0, len(workspaces))
	for _, ws := range workspaces {
		// Look up user's role from batch result (no DB call)
		var role *models.WorkspaceRole
		if r, ok := memberRoles[ws.ID]; ok {
			role = &r
		}

		wsResponse := responses.ToWorkspaceResponse(&ws, role)
		result = append(result, map[string]interface{}{
			"id":          wsResponse.ID,
			"name":        wsResponse.Name,
			"orgId":       wsResponse.OrgID,
			"description": wsResponse.Description,
			"settings":    wsResponse.Settings,
			"isActive":    wsResponse.IsActive,
			"role":        wsResponse.Role,
			"createdAt":   wsResponse.CreatedAt,
			"updatedAt":   wsResponse.UpdatedAt,
		})
	}

	return result, nil
}

// GetWorkspaceByIDOnly returns workspace without membership check (use when guard already verified access)
func (s *service) GetWorkspaceByIDOnly(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}
	return workspace, nil
}

func (s *service) UpdateWorkspace(ctx context.Context, workspaceID string, req *requests.UpdateWorkspaceRequest) (*models.Workspace, error) {
	updates := make(map[string]interface{})

	if req.Name != nil {
		// Check if workspace with the same name already exists in this organization
		workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
		if err != nil {
			return nil, fmt.Errorf("failed to get workspace: %w", err)
		}

		existingWorkspace, err := s.repo.GetWorkspaceByNameAndOrgID(ctx, *req.Name, workspace.OrgID)
		if err != nil {
			return nil, fmt.Errorf("failed to check existing workspace: %w", err)
		}
		// Only block if a different workspace has this name
		if existingWorkspace != nil && existingWorkspace.ID != workspaceID {
			return nil, fmt.Errorf("workspace with name '%s' already exists in this organization", *req.Name)
		}

		updates["name"] = *req.Name
	}
	if req.Slug != nil && *req.Slug != "" {
		if problem := wsslug.Problem(*req.Slug); problem != "" {
			return nil, backendErrors.NewValidationError("This workspace URL cannot be used.", map[string]interface{}{"slug": problem})
		}
		updates["slug"] = *req.Slug
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Settings != nil {
		// Discard the reserved key from client-provided settings.
		delete(req.Settings, models.WorkspaceSettingCheckoutFailed)
		updates["settings"] = req.Settings
	}
	if req.IsActive != nil {
		updates["isActive"] = *req.IsActive
	}

	if err := s.repo.UpdateWorkspace(ctx, workspaceID, updates); err != nil {
		if errors.Is(err, data.ErrWorkspaceSlugTaken) {
			return nil, backendErrors.NewConflictError("This workspace URL is taken by another workspace.", map[string]interface{}{"slug": wsslug.Taken})
		}
		return nil, err
	}

	// Fetch updated workspace
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	details := map[string]interface{}{"workspaceID": workspace.ID, "updates": updates}
	message := fmt.Sprintf("Worskpaces %s was updated , here are the updates %v", workspace.Name, updates)
	source := userAuditSource(ctx)
	auditLog := models.AuditLog{
		CreatedAt:   time.Now(),
		WorkspaceID: &workspaceID,
		EventType:   models.EventTypeWorkspaceUpdation,
		Details:     details,
		Message:     &message,
		Source:      &source,
		SourceIP:    stringPtr(clientIPFromContext(ctx)),
	}

	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log")
	}
	return workspace, nil
}

func (s *service) DeleteWorkspace(ctx context.Context, workspaceID string, userID string) error {
	// Verify user is the owner
	member, err := s.repo.GetWorkspaceMember(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if member == nil || member.Role != models.WorkspaceRoleOwner {
		return fmt.Errorf("only workspace owner can delete the workspace")
	}

	// Get workspace details before deletion for tracking
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get workspace for deletion tracking")
	}

	// Get organization to retrieve plan tier
	var planTier string
	if workspace != nil {
		org, err := s.repo.GetOrganizationByID(ctx, workspace.OrgID)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to get organization for deletion tracking")
		}
		if org != nil {
			planTier = org.PlanTier
		}
	}

	// Clean up integration credentials from SecretManager for this workspace
	if workspace != nil && s.secretsManagerClient != nil {
		integrations, intErr := s.repo.GetWorkspaceIntegrationConnections(ctx, workspaceID, "")
		if intErr != nil {
			s.logger.WithError(ctx, intErr).Warn("Failed to get integration connections for Secret Manager cleanup")
		} else {
			org, orgErr := s.repo.GetOrganizationByID(ctx, workspace.OrgID)
			if orgErr != nil {
				s.logger.WithError(ctx, orgErr).Warn("Failed to get org for Secret Manager cleanup")
			} else if org != nil {
				for _, conn := range integrations {
					if authType, _ := conn.AuthConfig["auth_type"].(string); authType == "composio" {
						continue
					}
					if err := clients.DeleteCrmCredentials(ctx, s.secretsManagerClient, org.ID, workspaceID, conn.PackageID); err != nil {
						s.logger.WithError(ctx, err).Warn("Failed to delete Secret Manager key on workspace delete")
					}
				}
			}
		}
	}

	// Revoke Composio connected accounts for this workspace before deleting DB records
	s.revokeWorkspaceComposioConnections(ctx, workspaceID)

	// Delete the workspace
	if err := s.repo.DeleteWorkspace(ctx, workspaceID); err != nil {
		return err
	}

	tablesse.Disconnect("", workspaceID)

	// Clear Redis cache keys for the workspace
	if s.redisClient != nil {
		if err := s.redisClient.DeleteByPattern(ctx, fmt.Sprintf("*%s*", workspaceID)); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to clear Redis keys for deleted workspace")
		}
	}

	// Track Workspace Deleted event in PostHog
	if workspace != nil && s.postHogClient != nil {
		if err := s.TrackWorkspaceDeleted(ctx, userID, workspaceID, workspace.Name, planTier); err != nil {
			// Log error but don't fail the deletion
			s.logger.WithError(ctx, err).Warn("Failed to track Workspace Deleted event")
		}
	}
	user, _ := s.repo.GetUserByID(ctx, userID)
	details := map[string]interface{}{"workspaceID": workspaceID, "workspaceName": workspace.Name, "userID": userID, "userEmail": user.Email}
	message := fmt.Sprintf("Workspace %s deleted by user %s", workspace.Name, strings.TrimSpace(user.FirstName+" "+user.LastName))
	source := userAuditSource(ctx)
	auditLog := models.AuditLog{
		EventType:         models.EventTypeUserDeletion,
		InitiatedByUserID: &user.ID,
		Details:           details,
		Message:           &message,
		Source:            &source,
		// OrganizationID, WorkspaceID, InitiatedByUserID, SourceIP remain nil (not set)
	}
	_ = s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog))
	return nil
}

// revokeWorkspaceComposioConnections lists all workspace WorkspaceApiKeys with auth_type == "composio"
// and revokes each connected account upstream on Composio. HTTP 404 is treated as already revoked;
// transient errors are logged as warnings so workspace deletion is never blocked.
func (s *service) revokeWorkspaceComposioConnections(ctx context.Context, workspaceID string) {
	if s.composioClient == nil || s.repo == nil {
		return
	}
	connections, err := s.repo.GetWorkspaceIntegrationConnections(ctx, workspaceID, "")
	if err != nil {
		if s.logger != nil {
			s.logger.WithError(ctx, err).Warn("Failed to list workspace integration connections for Composio revocation")
		}
		return
	}
	for _, conn := range connections {
		if conn.AuthConfig == nil {
			continue
		}
		authType, _ := conn.AuthConfig["auth_type"].(string)
		if authType != "composio" {
			continue
		}
		connectedAccountID, _ := conn.AuthConfig["composio_connected_account_id"].(string)
		connectedAccountID = strings.TrimSpace(connectedAccountID)
		if connectedAccountID == "" {
			continue
		}
		if delErr := s.composioClient.DeleteConnectedAccount(ctx, connectedAccountID); delErr != nil {
			var apiErr *composio.APIError
			if errors.As(delErr, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
				if s.logger != nil {
					s.logger.WithError(ctx, delErr).Info("Composio connected account already deleted upstream (404) during workspace deletion")
				}
				continue
			}
			if s.logger != nil {
				s.logger.WithError(ctx, delErr).WithFields(map[string]interface{}{
					"workspace_id":         workspaceID,
					"connection_id":        conn.ID,
					"connected_account_id": connectedAccountID,
				}).Warn("Failed to revoke Composio connected account during workspace deletion")
			}
		}
	}
}

func (s *service) GetWorkspaceTables(ctx context.Context, workspaceID string, page int, limit int, userID string, search string, workbookID string, sortBy string, sortOrder string) (map[string]interface{}, error) {
	tables, total, countData, err := s.repo.GetWorkspaceTablesWithPagination(ctx, workspaceID, page, limit, search, workbookID, sortBy, sortOrder)
	if err != nil {
		return nil, err
	}

	if userID != "" && len(tables) > 0 {
		filtered := make([]models.TableInstance, 0, len(tables))
		accessCache := make(map[string]bool)
		for i := range tables {
			if tables[i].WorkbookID == nil || *tables[i].WorkbookID == "" {
				filtered = append(filtered, tables[i])
				continue
			}
			if s.canAccessWorkbookInList(ctx, *tables[i].WorkbookID, workspaceID, userID, accessCache) {
				filtered = append(filtered, tables[i])
			}
		}
		if removed := len(tables) - len(filtered); removed > 0 {
			total -= removed
			if total < 0 {
				total = 0
			}
		}
		tables = filtered
	}

	// Collect all table IDs for batch queries
	tableIDs := make([]string, len(tables))
	for i, table := range tables {
		tableIDs[i] = table.ID
	}

	// Fetch all enrichment data in parallel (scheduler, webhook, favorites, credits)
	// Before: 4 sequential DB queries (~20ms total)
	// After: 4 concurrent queries (~5ms total)
	var schedulerStatusMap map[string]bool
	var webhookStatusMap map[string]bool
	var favoriteMap map[string]bool
	var creditsConsumedMap tableCreditTotals

	eg, egCtx := errgroup.WithContext(ctx)

	eg.Go(func() error {
		var err error
		schedulerStatusMap, err = s.repo.GetSchedulerStatusByTableIDs(egCtx, tableIDs)
		if err != nil {
			s.logger.WithError(egCtx, err).Warn("Failed to batch check scheduler status for tables")
			schedulerStatusMap = make(map[string]bool)
		}
		return nil // non-fatal, use empty map
	})

	eg.Go(func() error {
		var err error
		webhookStatusMap, err = s.repo.GetWebhookStatusByTableIDs(egCtx, tableIDs)
		if err != nil {
			s.logger.WithError(egCtx, err).Warn("Failed to batch check webhook status for tables")
			webhookStatusMap = make(map[string]bool)
		}
		return nil
	})

	eg.Go(func() error {
		var err error
		favoriteMap, err = s.repo.GetFavoritesByItemIDs(egCtx, userID, workspaceID, models.FavoriteItemTypeTableInstance, tableIDs)
		if err != nil {
			s.logger.WithError(egCtx, err).Warn("Failed to batch check favorite status for tables")
			favoriteMap = make(map[string]bool)
		}
		return nil
	})

	// Safe to discard: each goroutine logs errors internally and returns nil,
	// so eg.Wait() always returns nil. Non-fatal failures default to empty maps above.
	_ = eg.Wait()

	// Convert tables to response format with additional fields
	tableResponses := make([]*responses.TableResponse, 0, len(tables))
	for _, table := range tables {
		// Get favorite status from batch result
		isFavorite := favoriteMap[table.ID]

		tableResponse := responses.ToTableResponse(&table, "")
		responses.RedactTableHTTPHeaders(tableResponse) // listing is open to viewers
		tableResponse.TotalCreditConsumed = creditsConsumedMap.credits(table.ID)

		// Lookup scheduler and webhook status from batch results
		tableResponse.HasScheduler = schedulerStatusMap[table.ID]
		tableResponse.HasWebhook = webhookStatusMap[table.ID]
		tableResponse.IsFavorite = isFavorite

		// Set row and column counts from countData
		if counts, exists := countData[table.ID]; exists {
			tableResponse.RowCount = counts["rows"]
			tableResponse.ColumnCount = counts["columns"]
		} else {
			// Default to 0 if not found
			tableResponse.RowCount = 0
			tableResponse.ColumnCount = 0
		}

		tableResponses = append(tableResponses, tableResponse)
	}

	totalPages := (total + limit - 1) / limit

	return map[string]interface{}{
		"data": tableResponses,
		"pagination": map[string]interface{}{
			"total":      total,
			"page":       page,
			"limit":      limit,
			"totalPages": totalPages,
		},
	}, nil
}

type tableCreditTotals map[string]int

// A missing measurement is distinct from a measured zero.
func (totals tableCreditTotals) credits(id string) *float64 {
	units, ok := totals[id]
	if !ok {
		return nil
	}
	credits := float64(units) / milicreditsPerCredit
	return &credits
}

// deleteTableWebhooks removes every webhook attached to a table. A single webhook that fails to
// delete is logged and skipped so the rest still go.
func (s *service) deleteTableWebhooks(ctx context.Context, workspaceID, tableID string) error {
	webhooks, err := s.repo.GetWebhooksByTableID(ctx, tableID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get webhooks for table")
		return fmt.Errorf("failed to get webhooks: %w", err)
	}
	for i := range webhooks {
		if err := s.deleteWebhookRecord(ctx, workspaceID, &webhooks[i]); err != nil {
			s.logger.WithError(ctx, err).WithField("webhookId", webhooks[i].ID).Error("Failed to delete webhook")
		}
	}
	return nil
}

func (s *service) DeleteTableFromWorkspace(ctx context.Context, workspaceID string, tableID string, userID string, hard bool) (map[string]interface{}, error) {
	// The table must exist in this workspace before anything is deleted. A table that is missing,
	// or that belongs to another workspace, is a plain not found.
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		if err.Error() == "table not found" {
			return nil, backendErrors.NewNotFoundError("table not found")
		}
		s.logger.WithError(ctx, err).Error("Failed to look up table for deletion")
		return nil, fmt.Errorf("failed to get table: %w", err)
	}
	if table == nil {
		return nil, backendErrors.NewNotFoundError("table not found")
	}

	// Get all scheduled jobs for this table
	scheduledJobs, err := s.repo.GetScheduledJobsByTableID(ctx, tableID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get scheduled jobs for table")
		return nil, fmt.Errorf("failed to get scheduled jobs: %w", err)
	}

	// Delete all scheduled jobs
	for _, job := range scheduledJobs {
		if err := s.DeleteScheduledJob(ctx, workspaceID, job.ID); err != nil {
			s.logger.WithError(ctx, err).WithField("scheduledJobId", job.ID).Error("Failed to delete scheduled job")
			// Continue with other deletions even if one fails
		}
	}

	cancelled, err := s.repo.DeleteTable(ctx, tableID, workspaceID, hard)
	if err != nil {
		return nil, err
	}
	s.publishJobCancellations(ctx, cancelled)
	if err := s.deleteTableWebhooks(ctx, workspaceID, tableID); err != nil {
		s.logger.WithError(ctx, err).WithField("table_id", tableID).Error("Failed to clean up disabled table webhooks")
	}

	result := map[string]interface{}{
		"id": tableID,
	}

	if hard {
		result["hardDeleted"] = true
	} else {
		result["deletedAt"] = time.Now()
	}
	// The table is already deleted; the audit entry must not fail the request when a lookup misses.
	workspaceName, userEmail, userName := "", "", ""
	if workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID); err == nil && workspace != nil {
		workspaceName = workspace.Name
	}
	if user, err := s.repo.GetUserByID(ctx, userID); err == nil && user != nil {
		userEmail = user.Email
		userName = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}
	details := map[string]interface{}{"tableID": tableID, "workspaceID": workspaceID, "workspaceName": workspaceName, "userID": userID, "userEmail": userEmail, "hardDelete": hard}
	message := fmt.Sprintf("Table %s deleted from Workspace %s by user %s", table.Name, workspaceName, userName)
	source := userAuditSource(ctx)
	auditLog := models.AuditLog{
		CreatedAt:   time.Now(),
		EventType:   models.EventTypeTableDeleted,
		WorkspaceID: &workspaceID,
		Details:     &details,
		Message:     &message,
		Source:      &source,
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithFields(ctx, map[string]interface{}{"error": err}).Warn("Failed to create audit log")
	}

	return result, nil
}

// DeleteTableColumnFromWorkspace takes the table lock for a token request (withAgentTableLock) and then runs
// deleteTableColumnFromWorkspace, whose agent guard therefore reads current state.
func (s *service) DeleteTableColumnFromWorkspace(ctx context.Context, workspaceID string, tableID string, columnID string, mode string) (map[string]interface{}, error) {
	var out map[string]interface{}
	err := s.withAgentTableLock(ctx, tableID, workspaceID, func(ctx context.Context) error {
		var err error
		out, err = s.deleteTableColumnFromWorkspace(ctx, workspaceID, tableID, columnID, mode)
		return err
	})
	return out, err
}

func (s *service) deleteTableColumnFromWorkspace(ctx context.Context, workspaceID string, tableID string, columnID string, mode string) (map[string]interface{}, error) {
	// Validate that the table belongs to the specified workspace
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil || table.IsPreview {
		s.logger.WithError(ctx, err).Error("Failed to validate table workspace access")
		return nil, fmt.Errorf("table not found or access denied: %w", err)
	}

	// Get the column to be deleted
	column, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID)
	if err != nil {
		return nil, NewColumnNotFoundError(columnID)
	}

	// Update table's updatedByUserID
	userID, _ := ctx.Value(contextkeys.UserID).(string)

	tableUpdates := map[string]interface{}{
		"updatedByUserId": userID,
	}
	if err := s.repo.UpdateTable(ctx, tableID, workspaceID, tableUpdates); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to update table's updatedByUserID")
	}

	var m map[string]interface{}
	var e error
	// Route to appropriate deletion handler based on mode
	switch mode {
	case "cascade":

		m, e = s.deleteColumnCascade(ctx, workspaceID, tableID, column)
	case "parent-only":
		m, e = s.deleteColumnParentOnly(ctx, workspaceID, tableID, column)
	default:
		// Default: Current blocking behavior
		m, e = s.deleteColumnDefault(ctx, workspaceID, tableID, column)
	}
	user, _ := s.repo.GetUserByID(ctx, userID)
	message := fmt.Sprintf("Column '%s' deleted from table '%s' by user '%s'", column.ColumnName, table.Name, strings.TrimSpace(user.FirstName+" "+user.LastName))
	details := map[string]interface{}{"ColumnId": column.ID, "ColumnName": column.ColumnName, "tableId": table.ID, "tableName": table.Name, "workspaceId": workspaceID}
	source := userAuditSource(ctx)
	auditLog := models.AuditLog{
		EventType:   models.EventTypeTableColumnUpdated,
		Details:     &details,
		WorkspaceID: &workspaceID,
		Message:     &message,
		Source:      &source,
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithFields(ctx, map[string]interface{}{"error": err}).Warn("Failed to create audit log")
	}
	return m, e

}

// deleteColumnDefault implements the current blocking deletion behavior
func (s *service) deleteColumnDefault(ctx context.Context, workspaceID string, tableID string, column *models.TableColumn) (map[string]interface{}, error) {
	columnID := column.ID

	// Check 1: Does this column HAVE trigger_columns? (non-empty)
	triggerColumnIDs, err := s.checkIfColumnIsTriggerPoint(column)
	if err != nil {
		return nil, fmt.Errorf("failed to check if column is trigger point: %w", err)
	}
	if len(triggerColumnIDs) > 0 {
		// Get valid (non-deleted) trigger columns with aligned IDs and names
		validTriggerIDs, validTriggerNames := s.getValidTriggerColumns(ctx, triggerColumnIDs)
		// Only block if there are valid trigger columns
		if len(validTriggerIDs) > 0 {
			return nil, NewTriggerPointError(columnID, column.DisplayName, validTriggerIDs, validTriggerNames)
		}
	}

	// Check 2: Do other columns have this in depends_on?
	// Exception: If this is a waterfall action, the parent having it in depends_on is OK
	dependencies, err := s.checkDependsOn(ctx, tableID, workspaceID, columnID)
	if err != nil {
		return nil, fmt.Errorf("failed to check dependencies: %w", err)
	}

	// Filter out waterfall parent dependency (if this column has a parent)
	filteredDeps := []ColumnDependency{}
	if column.ParentColumnID != nil {
		for _, dep := range dependencies {
			// Skip if dependency is the waterfall parent
			if dep.ColumnID != *column.ParentColumnID {
				filteredDeps = append(filteredDeps, dep)
			}
		}
	} else {
		filteredDeps = dependencies
	}

	if len(filteredDeps) > 0 {
		// Group dependencies by waterfall
		waterfallGroups := []string{}
		waterfallMap := make(map[string]bool)
		for _, dep := range filteredDeps {
			if dep.WaterfallGroup != "" && !waterfallMap[dep.WaterfallGroup] {
				waterfallMap[dep.WaterfallGroup] = true
				waterfallGroups = append(waterfallGroups, dep.WaterfallGroup)
			}
		}
		return nil, NewDependencyError(columnID, column.DisplayName, filteredDeps, waterfallGroups)
	}

	// Proceed with deletion (existing logic)
	return s.executeColumnDeletion(ctx, workspaceID, tableID, column)
}

// deleteColumnCascade implements force deletion of parent + all children + clean references
func (s *service) deleteColumnCascade(ctx context.Context, workspaceID string, tableID string, column *models.TableColumn) (map[string]interface{}, error) {
	columnID := column.ID

	// Use transaction for atomicity
	var result map[string]interface{}
	err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		// 1. Collect all column IDs to be deleted (parent + all children recursively)
		allDeletedIDs := []string{columnID}
		childIDs, err := s.collectAllChildColumnIDs(txCtx, tableID, columnID)
		if err != nil {
			return fmt.Errorf("failed to collect child column IDs: %w", err)
		}
		allDeletedIDs = append(allDeletedIDs, childIDs...)

		// 2. Clean references to ALL deleted columns from other columns
		if err := s.cleanupColumnReferences(txCtx, tableID, workspaceID, allDeletedIDs); err != nil {
			s.logger.WithError(txCtx, err).Warn("Failed to cleanup column references")
			// Continue with deletion even if cleanup partially fails
		}

		// 3. Snapshot and clean up table instance config BEFORE soft-deleting columns
		// (UpdateTableColumn filters out rows with deletedAt IS NOT NULL).
		if err := s.cleanupTableInstanceConfigForMultipleColumns(txCtx, tableID, workspaceID, allDeletedIDs); err != nil {
			s.logger.WithError(txCtx, err).Warn("Failed to cleanup table instance config")
		}

		// 4. Delete all child columns first
		for _, childID := range childIDs {
			// Decrement credit cost for action columns
			childCol, err := s.repo.GetColumnByID(txCtx, childID)
			if err != nil {
				s.logger.WithError(txCtx, err).Warnf("Failed to get child column %s for credit cost decrement", childID)
			} else if childCol != nil {
				s.decrementCreditCostForColumn(txCtx, workspaceID, tableID, childCol)
			}
			if err := s.repo.DeleteTableColumn(txCtx, tableID, childID); err != nil {
				return fmt.Errorf("failed to delete child column %s: %w", childID, err)
			}
		}

		// 5. Decrement credit cost for the parent column
		s.decrementCreditCostForColumn(txCtx, workspaceID, tableID, column)

		// 6. Delete the parent column
		if err := s.repo.DeleteTableColumn(txCtx, tableID, columnID); err != nil {
			return fmt.Errorf("failed to delete column: %w", err)
		}

		result = map[string]interface{}{
			"id":             columnID,
			"tableId":        tableID,
			"deletedAt":      time.Now(),
			"mode":           "cascade",
			"deletedColumns": len(allDeletedIDs),
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return result, nil
}

// deleteColumnParentOnly deletes parent and converts children to static columns
func (s *service) deleteColumnParentOnly(ctx context.Context, workspaceID string, tableID string, column *models.TableColumn) (map[string]interface{}, error) {
	columnID := column.ID

	// Use transaction for atomicity
	var result map[string]interface{}
	err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		// 1. Convert children to static columns
		if err := s.convertChildrenToStatic(txCtx, tableID, columnID, []string{columnID}); err != nil {
			return fmt.Errorf("failed to convert children to static: %w", err)
		}

		// 2. Clean references to the deleted parent from other columns (ONLY the parent, not children)
		if err := s.cleanupColumnReferences(txCtx, tableID, workspaceID, []string{columnID}); err != nil {
			s.logger.WithError(txCtx, err).Warn("Failed to cleanup column references")
		}

		// 3. Decrement credit cost for the parent column
		s.decrementCreditCostForColumn(txCtx, workspaceID, tableID, column)

		// 4. Snapshot and clean up table instance config BEFORE soft-deleting the column
		if err := s.cleanupTableInstanceConfig(txCtx, tableID, workspaceID, columnID); err != nil {
			s.logger.WithError(txCtx, err).Warn("Failed to cleanup table instance config")
		}

		// 5. Delete the parent column
		if err := s.repo.DeleteTableColumn(txCtx, tableID, columnID); err != nil {
			return fmt.Errorf("failed to delete column: %w", err)
		}

		result = map[string]interface{}{
			"id":        columnID,
			"tableId":   tableID,
			"deletedAt": time.Now(),
			"mode":      "parent-only",
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return result, nil
}

// executeColumnDeletion performs the actual column deletion (shared logic from default mode)
func (s *service) executeColumnDeletion(ctx context.Context, workspaceID string, tableID string, column *models.TableColumn) (map[string]interface{}, error) {
	columnID := column.ID

	// Check 3: If waterfall parent (derived with waterfallGroupId), cascade delete children
	if column.ColumnType == "derived" && column.WaterfallGroupID != nil {
		if err := s.softDeleteChildColumns(ctx, tableID, columnID); err != nil {
			return nil, fmt.Errorf("failed to delete child columns: %w", err)
		}
	}

	// Check 4: If waterfall action (has parentColumnId), update parent's COALESCE formula
	if column.ParentColumnID != nil {
		parentColumn, err := s.repo.GetColumnByID(ctx, *column.ParentColumnID)
		if err != nil {
			return nil, fmt.Errorf("failed to get parent column: %w", err)
		}
		if err := s.updateParentDerivedColumn(ctx, parentColumn, columnID, column.DisplayName); err != nil {
			return nil, err // Returns structured error (e.g., LastActionError)
		}
	}

	// Check 5: Decrement credit cost estimate
	s.decrementCreditCostForColumn(ctx, workspaceID, tableID, column)

	// Check 6: If column has webhookConfigId, delete the webhook config
	if column.WebhookConfigID != nil && *column.WebhookConfigID != "" {
		if err := s.repo.DeleteWebhookConfig(ctx, *column.WebhookConfigID, workspaceID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to delete webhook config associated with column")
		} else {
			s.invalidateWebhookMetaCache(ctx, *column.WebhookConfigID)
			s.logger.WithFields(ctx, map[string]interface{}{
				"webhookId": *column.WebhookConfigID,
				"columnId":  columnID,
			}).Info("Deleted webhook config associated with column")
		}
	}

	// Snapshot/clean up table instance config BEFORE soft-deleting the column inside a transaction.
	if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		if cErr := s.cleanupTableInstanceConfig(txCtx, tableID, workspaceID, columnID); cErr != nil {
			s.logger.WithError(txCtx, cErr).Warn("Failed to cleanup table instance config")
		}
		return s.repo.DeleteTableColumn(txCtx, tableID, columnID)
	}); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":        columnID,
		"tableId":   tableID,
		"deletedAt": time.Now(),
	}, nil
}

// decrementCreditCostForColumn decrements the table's credit cost estimate for a column
func (s *service) decrementCreditCostForColumn(ctx context.Context, workspaceID string, tableID string, column *models.TableColumn) {
	if (column.ColumnType == "processor" || column.ColumnType == "datasource" || column.ColumnType == "out") && column.ActionID != nil {
		credits, credErr := s.calculateActionColumnCreditEstimate(ctx, workspaceID, column.ColumnType, *column.ActionID, column.DatasourceConfig)
		if credErr != nil {
			s.logger.WithError(ctx, credErr).Warn("Failed to calculate action credit cost estimate")
			return
		}
		if credits > 0 {
			table, tableErr := s.repo.GetTableByID(ctx, tableID, workspaceID)
			if tableErr != nil {
				s.logger.WithError(ctx, tableErr).Warn("Failed to get table for credit cost estimate")
				return
			}
			newCreditCostEstimate := table.CreditCostEstimate - credits
			if newCreditCostEstimate < 0 {
				newCreditCostEstimate = 0
			}
			tableUpdates := map[string]interface{}{
				"creditCostEstimate": newCreditCostEstimate,
			}
			if updateErr := s.repo.UpdateTable(ctx, tableID, workspaceID, tableUpdates); updateErr != nil {
				s.logger.WithError(ctx, updateErr).Warn("Failed to update table credit cost estimate")
			}
		}
	}
	// Special case: If processor column has AI prompt config, decrement AI credits as well
	if column.ColumnType == "processor" && column.ProcessorConfig != nil {
		processorConfig, err := s.parseJSONBToMap(column.ProcessorConfig)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse processor config")
			return
		}
		if promptConfig, ok := processorConfig["prompt_config"].(map[string]interface{}); ok {
			if modelID, ok := promptConfig["model_id"].(string); ok && modelID != "" {
				aiModel, modelErr := s.repo.GetAIModelByID(ctx, modelID)
				if modelErr != nil {
					s.logger.WithError(ctx, modelErr).Warn("Failed to get AI model for credit decrement")
				} else if aiModel.CreditCostEstimate > 0 {
					table, tableErr := s.repo.GetTableByID(ctx, tableID, workspaceID)
					if tableErr != nil {
						s.logger.WithError(ctx, tableErr).Warn("Failed to get table for AI credit cost estimate")
					} else {
						credits := aiModel.CreditCostEstimate
						if useWebSearch, _ := promptConfig["use_web_search"].(bool); useWebSearch {
							credits += milicreditsPerCredit
						}
						newCreditCostEstimate := table.CreditCostEstimate - credits
						if newCreditCostEstimate < 0 {
							newCreditCostEstimate = 0
						}
						tableUpdates := map[string]interface{}{
							"creditCostEstimate": newCreditCostEstimate,
						}
						if updateErr := s.repo.UpdateTable(ctx, tableID, workspaceID, tableUpdates); updateErr != nil {
							s.logger.WithError(ctx, updateErr).Warn("Failed to update table AI credit cost estimate")
						}
					}
				}
			}
		}
		if _, ok := processorConfig["http_endpoint"].(map[string]interface{}); ok {
			credits := milicreditsPerCredit
			table, tableErr := s.repo.GetTableByID(ctx, tableID, workspaceID)
			if tableErr != nil {
				s.logger.WithError(ctx, tableErr).Warn("Failed to get table for HTTP endpoint credit decrement")
				return
			}
			newCreditCostEstimate := table.CreditCostEstimate - credits
			if newCreditCostEstimate < 0 {
				newCreditCostEstimate = 0
			}
			tableUpdates := map[string]interface{}{
				"creditCostEstimate": newCreditCostEstimate,
			}
			if updateErr := s.repo.UpdateTable(ctx, tableID, workspaceID, tableUpdates); updateErr != nil {
				s.logger.WithError(ctx, updateErr).Warn("Failed to update table credit cost estimate for HTTP endpoint decrement")
			}
		}
	}
	// Special case: If out column is an active outgoing webhook, decrement 1 credit
	if column.ColumnType == "out" && column.OutConfig != nil {
		outConfigMap, err := s.parseJSONBToMap(column.OutConfig)
		if err == nil {
			if configType, ok := outConfigMap["type"].(string); ok && configType == "OUTGOING" {
				if isActive, ok := outConfigMap["isActive"].(bool); ok && isActive {
					table, tableErr := s.repo.GetTableByID(ctx, tableID, workspaceID)
					if tableErr != nil {
						s.logger.WithError(ctx, tableErr).Warn("Failed to get table for outgoing webhook credit decrement")
					} else {
						newCreditCostEstimate := table.CreditCostEstimate - milicreditsPerCredit
						if newCreditCostEstimate < 0 {
							newCreditCostEstimate = 0
						}
						tableUpdates := map[string]interface{}{
							"creditCostEstimate": newCreditCostEstimate,
						}
						if updateErr := s.repo.UpdateTable(ctx, tableID, workspaceID, tableUpdates); updateErr != nil {
							s.logger.WithError(ctx, updateErr).Warn("Failed to update table credit cost estimate for outgoing webhook decrement")
						}
					}
				}
			}
		}
	}
}

func (s *service) RestoreTableInWorkspace(ctx context.Context, workspaceID string, tableID string) (*models.TableInstance, error) {
	// A restored table counts against the plan like a new one; without this, delete+create+restore exceeds the cap.
	if err := s.CheckTableQuota(ctx, workspaceID); err != nil {
		return nil, backendErrors.NewDomainError(backendErrors.CodeQuotaExceeded, err.Error(), http.StatusForbidden, nil)
	}
	if err := s.repo.RestoreTable(ctx, tableID, workspaceID); err != nil {
		return nil, err
	}

	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		return nil, err
	}

	return table, nil
}

func (s *service) DeleteTableRowsFromWorkspace(ctx context.Context, workspaceID string, tableID string, sel *requests.RowSelection) (map[string]interface{}, error) {
	// Resolve the selection in batches of at most 5,000 and delete each batch.
	// The repo locks rows ORDER BY id, so the batch keeps that lock order and
	// no statement receives more than 5,000 ids.
	deletedCount := 0
	var deletedIDs []string
	_, err := s.forEachSelectedRowIDBatch(ctx, tableID, workspaceID, sel, func(ids []string) error {
		n, delErr := s.repo.DeleteTableRows(ctx, ids)
		if delErr != nil {
			s.logger.WithError(ctx, delErr).WithFields(map[string]interface{}{
				"table_id":     tableID,
				"workspace_id": workspaceID,
				"batch_size":   len(ids),
			}).Error("Failed to delete selected table rows")
			return fmt.Errorf("delete table rows: %w", delErr)
		}
		deletedCount += n
		if sel.Mode == "ids" {
			deletedIDs = append(deletedIDs, ids...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	result := map[string]interface{}{
		"deletedCount": deletedCount,
	}
	if sel != nil && sel.Mode == "ids" {
		if deletedIDs == nil {
			deletedIDs = []string{}
		}
		result["rowIds"] = deletedIDs
	}
	return result, nil
}

// ==================== WORKSPACE MEMBER OPERATIONS ====================

// inviteResendCooldown is the minimum gap between emails for the same pending invite.
const inviteResendCooldown = 5 * time.Minute

func (s *service) InviteUserToWorkspace(ctx context.Context, workspaceID string, req *requests.InviteUserRequest, userID string, userEmail string) (*responses.InviteCreatedResponse, error) {
	// Normalize emails for case-insensitive comparison
	normalizedInviteeEmail := strings.ToLower(strings.TrimSpace(req.Email))
	normalizedUserEmail := strings.ToLower(strings.TrimSpace(userEmail))

	// Check if user is trying to invite themselves
	if normalizedUserEmail == normalizedInviteeEmail {
		return nil, backendErrors.CannotInviteSelf()
	}

	expiresAt := time.Now().Add(7 * 24 * time.Hour) // 7 days

	// Check if user is already a member by email (using normalized email)
	existingMember, err := s.repo.GetWorkspaceMemberByEmail(ctx, workspaceID, normalizedInviteeEmail)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing member: %w", err)
	}
	if existingMember != nil {
		return nil, backendErrors.AlreadyMember()
	}

	var created *responses.InviteCreatedResponse
	// prepare runs inside the transaction and records what to send once it commits.
	send := func() (string, error) { return "", nil }
	prepare := func(txCtx context.Context, inviteID string) error {
		token, err := s.prepareInvite(txCtx, inviteID)
		if err != nil {
			return err
		}
		send = func() (string, error) {
			// The invite is committed by now: a client that hung up must not cancel its email,
			// or the row stays without one and the resend cooldown refuses a retry.
			return s.sendInviteNotification(context.WithoutCancel(ctx), workspaceID, inviteID, req.Email, string(req.Role), userID, userEmail, token)
		}
		return nil
	}
	// Use transaction with SELECT FOR UPDATE to prevent race conditions
	err = s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		// SELECT FOR UPDATE - locks rows, serializes concurrent requests
		existingInvites, err := s.repo.GetPendingInvitesByEmailAndWorkspaceWithLock(txCtx, workspaceID, normalizedInviteeEmail)
		if err != nil {
			return fmt.Errorf("failed to check existing invites: %w", err)
		}

		// Filter expired vs non-expired invites
		var nonExpiredInvites []models.WorkspaceInvite
		now := time.Now()
		for _, invite := range existingInvites {
			if !now.After(invite.ExpiresAt) {
				nonExpiredInvites = append(nonExpiredInvites, invite)
			}
		}

		if len(nonExpiredInvites) == 0 {
			// For a brand-new invite (no existing active invite for this email),
			// enforce seat reservation using members + active pending invites.
			// Lock order remains consistent with AcceptInvite:
			// invite row lock(s) first, entitlement lock second.
			if err := s.validateWorkspaceInviteCapacityWithEntitlementLock(txCtx, workspaceID); err != nil {
				return err
			}

			// All invites are expired - create a new one
			invite := &models.WorkspaceInvite{
				WorkspaceID:   workspaceID,
				Email:         normalizedInviteeEmail,
				Role:          req.Role,
				InviterUserID: userID,
				ExpiresAt:     expiresAt,
			}
			if err := s.repo.CreateWorkspaceInvite(txCtx, invite); err != nil {
				return fmt.Errorf("failed to create invite: %w", err)
			}
			return prepare(txCtx, invite.ID)
		}

		// Update the most recent non-expired invite (already sorted DESC by createdAt)
		inviteToUpdate := nonExpiredInvites[0]
		if len(nonExpiredInvites) > 1 {
			s.logger.WithFields(ctx, map[string]interface{}{
				"workspace_id": workspaceID,
				"email":        normalizedInviteeEmail,
				"count":        len(nonExpiredInvites),
			}).Warn("Multiple non-expired invites found, updating most recent")
		}

		// A re-invite re-sends the email; without a cooldown an admin can mail-bomb one address.
		if time.Since(inviteToUpdate.UpdatedAt) < inviteResendCooldown {
			return backendErrors.NewDomainError(backendErrors.CodeRateLimited, "An invite was sent to this address a moment ago. Try again in a few minutes.", http.StatusTooManyRequests, nil)
		}

		updates := map[string]interface{}{
			"role":      req.Role,
			"expiresAt": expiresAt,
		}
		if err := s.repo.UpdateWorkspaceInvite(txCtx, inviteToUpdate.ID, updates); err != nil {
			return fmt.Errorf("failed to update invite: %w", err)
		}
		return prepare(txCtx, inviteToUpdate.ID)
	})
	if err != nil {
		return nil, err
	}
	// Send the email only after the transaction committed; a rollback must not mail anyone.
	link, err := send()
	if err != nil {
		return nil, err
	}
	if link != "" {
		created = &responses.InviteCreatedResponse{InviteLink: link}
	}
	return created, nil
}

// prepareInvite stores the local acceptance secret (inside the invite transaction) and
// returns it. Hosted mode stores nothing extra and returns an empty token.
func (s *service) prepareInvite(ctx context.Context, inviteID string) (string, error) {
	if !s.unverifiedLocalEmail() {
		return "", nil
	}
	token, err := newInviteAcceptanceToken()
	if err != nil {
		return "", err
	}
	if err := s.repo.SetWorkspaceInviteAcceptanceTokenHash(ctx, inviteID, hashInviteAcceptanceToken(token)); err != nil {
		return "", err
	}
	return token, nil
}

// validateWorkspaceInviteCapacityWithEntitlementLock serializes invite-capacity checks
// by locking the workspace entitlement row, then enforcing:
// active members + active pending invites < total member seats.
func (s *service) validateWorkspaceInviteCapacityWithEntitlementLock(ctx context.Context, workspaceID string) error {
	entitlement, err := s.repo.GetWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get workspace entitlement: %w", err)
	}

	return s.validateWorkspaceSeatCapacity(ctx, workspaceID, entitlement, true)
}

func (s *service) validateWorkspaceSeatCapacity(ctx context.Context, workspaceID string, entitlement *models.WorkspaceEntitlement, reservePendingInvites bool) error {
	// nil TotalMembers means unlimited seats on this plan.
	if entitlement.TotalMembers == nil {
		return nil
	}

	usedSeats, err := s.repo.GetWorkspaceMemberCount(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to check member quota: %w", err)
	}

	if reservePendingInvites {
		activePendingInvites, err := s.repo.CountActiveWorkspaceInvites(ctx, workspaceID)
		if err != nil {
			return fmt.Errorf("failed to check pending invite quota: %w", err)
		}
		usedSeats += activePendingInvites
	}

	if usedSeats >= *entitlement.TotalMembers {
		return backendErrors.SeatLimitReached(usedSeats, *entitlement.TotalMembers)
	}

	return nil
}

// sendInviteNotification publishes an invite notification to the notification queue.
// acceptanceToken is the local-mode secret. It goes in the email link only, never
// in the audit log or the notification details. Hosted passes an empty token.
func (s *service) sendInviteNotification(ctx context.Context, workspaceID, inviteID, inviteeEmail, role, inviterUserID, inviterEmail, acceptanceToken string) (string, error) {
	// Get workspace details for the notification
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get workspace for invite notification, continuing without workspace name")
	}

	// Get inviter user details
	inviter, err := s.repo.GetUserByID(ctx, inviterUserID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get inviter user for invite notification, continuing without inviter name")
	}

	workspaceName := ""
	if workspace != nil {
		workspaceName = workspace.Name
	}

	inviterName := ""
	if inviter != nil {
		inviterName = inviter.Name
		if inviterName == "" {
			inviterName = fmt.Sprintf("%s %s", inviter.FirstName, inviter.LastName)
		}
	}

	payload := &events.NotificationPayload{
		Type:            events.NotificationTypeInvite,
		NotificationID:  uuid.New().String(),
		RecipientIDs:    []string{inviteeEmail},
		WorkspaceID:     workspaceID,
		WorkspaceName:   workspaceName,
		InviterName:     inviterName,
		InviterEmail:    inviterEmail,
		Role:            role,
		InviteID:        inviteID,
		AcceptanceToken: acceptanceToken,
		DaysUntilExpiry: 7, // Default expiry: 7 days
	}
	link := ""
	if acceptanceToken != "" {
		frontendURL := ""
		if s.config != nil {
			frontendURL = s.config.FrontendURL
		}
		link = localInviteLink(frontendURL, inviterName, workspaceName, acceptanceToken)
	}

	if err := s.eventProducer.PublishNotification(ctx, payload); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"invitee_email": inviteeEmail,
			"workspace_id":  workspaceID,
			"invite_id":     inviteID,
		}).Error("Failed to send invite notification email")
		// Don't return error - the invite was created successfully, email failure shouldn't block the response
		return link, nil
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"invitee_email":  inviteeEmail,
		"workspace_id":   workspaceID,
		"workspace_name": workspaceName,
		"invite_id":      inviteID,
	}).Info("Invite notification sent successfully")

	// Schedule 48h and 5-day reminder emails
	if s.schedulerClient != nil {
		if err := s.schedulerClient.ScheduleInviteReminders(ctx, inviteID, workspaceID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to schedule invite reminder emails")
			// Non-fatal
		}
	}

	// Track Invite Sent event in PostHog
	if err := s.TrackInviteSent(ctx, inviterUserID, inviteeEmail, role); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to track Invite Sent event")
	}

	// Write audit log so the notification dispatcher fires for the invitee.
	// The invitee may not have an account yet — look them up and set AffectedUserID only if found.
	source := models.AuditSourceSystem
	message := fmt.Sprintf("%s invited %s to join workspace %s", inviterName, inviteeEmail, workspaceName)
	details := map[string]interface{}{
		"InviteeEmail":  inviteeEmail,
		"InvitedByName": inviterName,
		"WorkspaceName": workspaceName,
		"Role":          role,
	}
	// The acceptance secret must not appear in audit logs or notifications.
	// In local mode the invite id is also omitted: a pre-registered account
	// must not receive an acceptable id.
	if acceptanceToken == "" {
		details["InviteID"] = inviteID
	}
	auditLog := models.AuditLog{
		EventType:         models.EventTypeWorkspaceMemberInvited,
		WorkspaceID:       &workspaceID,
		InitiatedByUserID: &inviterUserID,
		AffectedUserEmail: &inviteeEmail,
		Details:           &details,
		Message:           &message,
		Source:            &source,
	}
	if acceptanceToken == "" {
		if invitee, lookupErr := s.repo.GetUserByEmail(ctx, inviteeEmail); lookupErr == nil && invitee != nil {
			auditLog.AffectedUserID = &invitee.ID
		}
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log for workspace invite")
	}

	return link, nil
}

// SendInviteReminderEmail checks if an invite is still pending and sends the appropriate reminder.
// Called by the Asynq worker at +48h and +5d after invite creation.
func (s *service) SendInviteReminderEmail(ctx context.Context, inviteID string, isFinal bool) error {
	invite, err := s.repo.GetWorkspaceInviteByID(ctx, inviteID)
	if err != nil {
		return fmt.Errorf("invite not found: %w", err)
	}

	// Skip if already accepted, deleted, or expired
	if invite.AcceptedAt != nil {
		s.logger.WithFields(ctx, map[string]interface{}{"invite_id": inviteID}).Info("Invite already accepted, skipping reminder")
		return nil
	}
	if invite.DeletedAt.Valid {
		s.logger.WithFields(ctx, map[string]interface{}{"invite_id": inviteID}).Info("Invite declined/cancelled, skipping reminder")
		return nil
	}
	if time.Now().After(invite.ExpiresAt) {
		s.logger.WithFields(ctx, map[string]interface{}{"invite_id": inviteID}).Info("Invite expired, skipping reminder")
		return nil
	}

	// Get workspace and inviter details
	workspace, err := s.repo.GetWorkspaceByID(ctx, invite.WorkspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get workspace for invite reminder")
	}

	inviter, err := s.repo.GetUserByID(ctx, invite.InviterUserID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get inviter for invite reminder")
	}

	workspaceName := ""
	if workspace != nil {
		workspaceName = workspace.Name
	}

	inviterName := ""
	if inviter != nil {
		inviterName = inviter.Name
		if inviterName == "" {
			inviterName = fmt.Sprintf("%s %s", inviter.FirstName, inviter.LastName)
		}
	}

	daysUntilExpiry := int(time.Until(invite.ExpiresAt).Hours() / 24)
	if daysUntilExpiry < 0 {
		daysUntilExpiry = 0
	}

	// Email off: do not rotate the secret. The admin's copied link must keep working.
	// Email on: a reminder replaces the previous link, because only the hash is stored.
	acceptanceToken := ""
	if s.unverifiedLocalEmail() {
		if s.config == nil || s.config.EmailProvider == "" || s.config.EmailProvider == "none" {
			return nil
		}
		token, err := newInviteAcceptanceToken()
		if err != nil {
			return err
		}
		if err := s.repo.SetWorkspaceInviteAcceptanceTokenHash(ctx, invite.ID, hashInviteAcceptanceToken(token)); err != nil {
			return err
		}
		acceptanceToken = token
	}

	notifType := events.NotificationTypeInviteReminder
	if isFinal {
		notifType = events.NotificationTypeInviteFinal
	}

	payload := &events.NotificationPayload{
		Type:            notifType,
		NotificationID:  uuid.New().String(),
		RecipientIDs:    []string{invite.Email},
		WorkspaceID:     invite.WorkspaceID,
		WorkspaceName:   workspaceName,
		InviterName:     inviterName,
		Role:            string(invite.Role),
		InviteID:        invite.ID,
		AcceptanceToken: acceptanceToken,
		DaysUntilExpiry: daysUntilExpiry,
	}

	if err := s.eventProducer.PublishNotification(ctx, payload); err != nil {
		return fmt.Errorf("failed to publish invite reminder notification: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"invite_id":    inviteID,
		"invitee":      invite.Email,
		"workspace_id": invite.WorkspaceID,
		"is_final":     isFinal,
	}).Info("Invite reminder email sent")

	return nil
}

func (s *service) GetWorkspaceInvites(ctx context.Context, workspaceID string) ([]models.WorkspaceInvite, error) {
	return s.repo.GetWorkspaceInvites(ctx, workspaceID)
}

// validateMemberSeatWithEntitlementLock serializes seat claims by locking the workspace
// entitlement row, then re-checks membership and seat quota under that lock.
func (s *service) validateMemberSeatWithEntitlementLock(ctx context.Context, workspaceID string, userID string, reservePendingInvites bool) error {
	entitlement, err := s.repo.GetWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get workspace entitlement: %w", err)
	}

	// Re-check membership after entitlement lock is acquired so stale pre-lock reads
	// cannot cause duplicate member inserts under concurrency.
	existingMember, err := s.repo.GetWorkspaceMember(ctx, workspaceID, userID)
	if err != nil {
		return fmt.Errorf("failed to check existing member: %w", err)
	}
	if existingMember != nil {
		return fmt.Errorf("already a member of this workspace")
	}

	return s.validateWorkspaceSeatCapacity(ctx, workspaceID, entitlement, reservePendingInvites)
}

// authorizeWorkspaceJoin allows the workspaces /users/me can offer in availableWorkspaces. It
// ignores seats: the caller checks them under a lock, and someone whose offer was taken by another
// person gets MEMBER_LIMIT_REACHED instead of FORBIDDEN.
func (s *service) authorizeWorkspaceJoin(ctx context.Context, workspaceID string, userID string) error {
	user, err := s.userWithoutWorkspace(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return backendErrors.Forbidden()
	}
	workspaces, err := s.domainWorkspaces(ctx, user)
	if err != nil {
		return err
	}
	if !slices.Contains(workspaceIDs(workspaces), workspaceID) {
		return backendErrors.Forbidden()
	}
	return nil
}

// withWorkspaceOnboardingLock serializes domain joins and orphan bootstraps for the same
// user, even when the requests target different workspaces or reach different backend replicas.
func (s *service) withWorkspaceOnboardingLock(ctx context.Context, userID string, fn func(context.Context) error) error {
	const wait = 5 * time.Second
	deadline := time.Now().Add(wait)
	gate := s.lockGate()
	slot := func(ctx context.Context) (func(), error) { return gate.acquire(ctx, deadline) }
	return s.repo.WithTableLock(ctx, "workspace-onboarding:"+userID, wait, s.agentTableLockHold(), slot, fn)
}

func (s *service) JoinWorkspace(ctx context.Context, workspaceID string, userID string) error {
	if err := s.withWorkspaceOnboardingLock(ctx, userID, func(lockCtx context.Context) error {
		return s.repo.WithTransaction(lockCtx, func(txCtx context.Context) error {
			if err := s.authorizeWorkspaceJoin(txCtx, workspaceID, userID); err != nil {
				return err
			}
			if err := s.validateMemberSeatWithEntitlementLock(txCtx, workspaceID, userID, true); err != nil {
				return err
			}

			member := &models.WorkspaceMember{
				WorkspaceID: workspaceID,
				UserID:      userID,
				Role:        models.WorkspaceRoleViewer,
			}
			if err := s.repo.CreateWorkspaceMember(txCtx, member); err != nil {
				return fmt.Errorf("failed to create workspace member: %w", err)
			}
			return nil
		})
	}); err != nil {
		return err
	}

	// Get workspace members count for seat tracking
	seatsUsedAfter, err := s.repo.CountWorkspaceMembers(ctx, workspaceID, "")
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get workspace members for seat tracking")
	}

	// Track User Added to Workspace event in PostHog
	if err := s.TrackUserAddedToWorkspace(ctx, userID, workspaceID, "signup", string(models.WorkspaceRoleViewer), int(seatsUsedAfter)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to track User Added to Workspace event")
	}

	if err := s.notifyMemberJoined(ctx, workspaceID, userID); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"workspace_id": workspaceID, "user_id": userID}).Warn("Failed to tell the workspace owner about a new member")
	}

	return nil
}

// notifyMemberJoined tells the workspace's owners, by email and in the app, that someone joined
// through the company domain.
func (s *service) notifyMemberJoined(ctx context.Context, workspaceID, userID string) error {
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("get workspace: %w", err)
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("get new member: %w", err)
	}
	if workspace == nil || user == nil {
		return errors.New("workspace or new member not found")
	}
	members, err := s.repo.GetWorkspaceMembers(ctx, workspaceID, 1, 0, "")
	if err != nil {
		return fmt.Errorf("get workspace owners: %w", err)
	}
	memberName := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if memberName == "" {
		memberName = user.Email
	}

	var failed error
	for _, owner := range members {
		if owner.Role != models.WorkspaceRoleOwner || owner.User == nil {
			continue
		}
		if err := s.eventProducer.PublishNotification(ctx, &events.NotificationPayload{
			Type:           events.NotificationTypeMemberJoined,
			NotificationID: uuid.New().String(),
			RecipientIDs:   []string{owner.User.Email},
			WorkspaceID:    workspaceID,
			WorkspaceName:  workspace.Name,
			MemberName:     memberName,
		}); err != nil {
			failed = errors.Join(failed, fmt.Errorf("publish email: %w", err))
		}

		// The in-app notification is made from the audit log.
		source := models.AuditSourceSystem
		message := fmt.Sprintf("%s joined workspace %s", memberName, workspace.Name)
		details := map[string]interface{}{"MemberName": memberName, "WorkspaceName": workspace.Name, "Role": string(models.WorkspaceRoleViewer)}
		if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, models.AuditLog{
			EventType:         models.EventTypeWorkspaceMemberJoined,
			WorkspaceID:       &workspaceID,
			InitiatedByUserID: &userID,
			AffectedUserID:    &owner.UserID,
			Details:           &details,
			Message:           &message,
			Source:            &source,
		})); err != nil {
			failed = errors.Join(failed, fmt.Errorf("create audit log: %w", err))
		}
	}
	return failed
}

func (s *service) AcceptInvite(ctx context.Context, inviteID string, userID string, userEmail string) error {
	// Hosted: the invite id is the token the email link carries.
	// Local: the email link carries a separate random secret, stored hashed.
	// The invite id alone must not accept.
	if inviteID == "" {
		return backendErrors.NewNotFoundError("Invite not found")
	}
	var invite *models.WorkspaceInvite
	if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		lockedInvite, err := s.inviteForAcceptance(txCtx, inviteID)
		if err != nil {
			return err
		}
		if lockedInvite.DeletedAt.Valid {
			return backendErrors.NewNotFoundError("Invite not found")
		}

		// Normalize emails for case-insensitive comparison
		normalizedInviteEmail := strings.ToLower(strings.TrimSpace(lockedInvite.Email))
		normalizedUserEmail := strings.ToLower(strings.TrimSpace(userEmail))

		if normalizedInviteEmail != normalizedUserEmail {
			return backendErrors.EmailMismatch(lockedInvite.Email, userEmail)
		}

		// Check if already accepted
		if err := inviteStateError(lockedInvite); err != nil {
			return err
		}

		// Acceptance consumes the seat already reserved by this invite.
		if err := s.validateMemberSeatWithEntitlementLock(txCtx, lockedInvite.WorkspaceID, userID, false); err != nil {
			return err
		}

		// Create workspace member only after quota lock/check.
		member := &models.WorkspaceMember{
			WorkspaceID: lockedInvite.WorkspaceID,
			UserID:      userID,
			Role:        lockedInvite.Role,
		}
		if err := s.repo.CreateWorkspaceMember(txCtx, member); err != nil {
			return fmt.Errorf("failed to create workspace member: %w", err)
		}

		// Mark invite as accepted in the same transaction.
		if err := s.repo.AcceptWorkspaceInvite(txCtx, lockedInvite.ID); err != nil {
			return err
		}

		invite = lockedInvite
		return nil
	}); err != nil {
		return err
	}

	// Get workspace members count for seat tracking
	seatsUsedAfterCount, err := s.repo.CountWorkspaceMembers(ctx, invite.WorkspaceID, "")
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get workspace members for seat tracking")
	}
	seatsUsedAfter := int(seatsUsedAfterCount)

	// Track Invite Accepted event in PostHog
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get user for Invite Accepted tracking")
	} else {
		// Determine if user is new (created recently) - if created in last 5 minutes, consider new
		isNewUser := time.Since(user.CreatedAt) < 5*time.Minute

		// Signup method is always Clerk for this application
		signupMethod := "clerk"

		if err := s.TrackInviteAccepted(ctx, userID, invite.WorkspaceID, invite.ID, userEmail, invite.InviterUserID, string(invite.Role), signupMethod, isNewUser); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to track Invite Accepted event")
		}
	}

	// Track User Added to Workspace event in PostHog
	if err := s.TrackUserAddedToWorkspace(ctx, userID, invite.WorkspaceID, "invite", string(invite.Role), seatsUsedAfter); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to track User Added to Workspace event")
	}

	return nil
}

func (s *service) DeclineInvite(ctx context.Context, inviteID string, userEmail string) error {
	invite, err := s.inviteForAcceptance(ctx, inviteID)
	if err != nil {
		return err
	}
	if invite.DeletedAt.Valid {
		return backendErrors.NewNotFoundError("Invite not found")
	}

	// Normalize emails for case-insensitive comparison
	normalizedInviteEmail := strings.ToLower(strings.TrimSpace(invite.Email))
	normalizedUserEmail := strings.ToLower(strings.TrimSpace(userEmail))

	// Only the invitee can decline the invite
	if normalizedInviteEmail != normalizedUserEmail {
		return backendErrors.EmailMismatch(invite.Email, userEmail)
	}

	// Check if already accepted
	if err := inviteStateError(invite); err != nil {
		return err
	}

	if err := s.repo.DeclineWorkspaceInvite(ctx, invite.ID); err != nil {
		return err
	}

	return s.bootstrapWorkspaceIfOrphaned(ctx, userEmail)
}

// LookupInvite is the public invite view behind GET /invites/:token. Hosted tokens
// are the invite id. Local tokens are the acceptance secret. Unknown tokens and
// invites whose workspace is gone are a 404. A soft-deleted invite reports "declined".
func (s *service) LookupInvite(ctx context.Context, token string) (*responses.InviteLookupResponse, error) {
	notFound := backendErrors.NewNotFoundError("Invite not found")
	var invite *models.WorkspaceInvite
	var err error
	if s.unverifiedLocalEmail() {
		if !isInviteAcceptanceToken(token) {
			return nil, notFound
		}
		invite, err = s.repo.GetWorkspaceInviteByAcceptanceTokenHash(ctx, hashInviteAcceptanceToken(token))
	} else {
		if _, parseErr := uuid.Parse(token); parseErr != nil {
			return nil, notFound
		}
		invite, err = s.repo.GetWorkspaceInviteByIDIncludingDeleted(ctx, token)
	}
	if err != nil {
		if s.unverifiedLocalEmail() {
			return nil, notFound
		}
		return nil, err
	}
	if invite == nil || invite.Workspace == nil || invite.Workspace.DeletedAt != nil {
		return nil, notFound
	}

	memberCount, err := s.repo.GetWorkspaceMemberCount(ctx, invite.WorkspaceID)
	if err != nil {
		return nil, err
	}

	role := "member"
	if invite.Role == models.WorkspaceRoleAdmin || invite.Role == models.WorkspaceRoleOwner {
		role = "admin"
	}

	// The route is public, so never fall back to the inviter's email.
	inviter := ""
	if invite.Inviter != nil {
		inviter = strings.TrimSpace(invite.Inviter.FirstName + " " + invite.Inviter.LastName)
	}
	if inviter == "" {
		inviter = "A teammate"
	}

	status := "pending"
	switch {
	case invite.AcceptedAt != nil:
		status = "accepted"
	case invite.DeletedAt.Valid:
		status = "declined"
	case time.Now().After(invite.ExpiresAt):
		status = "expired"
	}

	return &responses.InviteLookupResponse{
		Token:         token,
		WorkspaceID:   invite.WorkspaceID,
		Role:          role,
		Inviter:       inviter,
		WorkspaceName: invite.Workspace.Name,
		MemberCount:   memberCount,
		ExpiresAt:     invite.ExpiresAt,
		Status:        status,
	}, nil
}

// bootstrapWorkspaceIfOrphaned creates a default workspace for a user who has no workspace
// memberships or pending invites.
func (s *service) bootstrapWorkspaceIfOrphaned(ctx context.Context, email string) error {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil || user == nil {
		return nil
	}
	if _, _, err := s.ensureWorkspace(ctx, user, workspaceOptions{}); err != nil {
		s.reportOnboardingFailure(ctx, user.ID, onboardingStepEnsureWorkspace, err)
	}
	return nil
}

func (s *service) CancelInvite(ctx context.Context, workspaceID string, inviteID string, userID string) error {
	invite, err := s.repo.GetWorkspaceInviteByID(ctx, inviteID)
	if err != nil {
		return err
	}

	// The route's ADMIN check only proves the caller administers the workspace in the path,
	// so the invite has to belong to that same workspace and the caller has to still hold an
	// admin role in it.
	if invite == nil || invite.WorkspaceID != workspaceID {
		return backendErrors.Forbidden()
	}

	member, err := s.repo.GetWorkspaceMember(ctx, invite.WorkspaceID, userID)
	if err != nil {
		return fmt.Errorf("failed to check workspace membership: %w", err)
	}
	if member == nil || (member.Role != models.WorkspaceRoleAdmin && member.Role != models.WorkspaceRoleOwner) {
		return backendErrors.Forbidden()
	}

	return s.repo.CancelWorkspaceInvite(ctx, inviteID)
}

// RegenerateInviteLink issues a new acceptance token for a pending invite and returns the
// link for it. Only the token's hash is stored, so the previous link stops working. The
// expiry is kept and no email is sent. Links exist only where invites carry an acceptance
// token, so hosted mode answers not found. The route guard has already required the caller
// to administer workspaceID, and the invite has to belong to that workspace.
func (s *service) RegenerateInviteLink(ctx context.Context, workspaceID, inviteID, userID string) (*responses.InviteCreatedResponse, error) {
	if !s.unverifiedLocalEmail() {
		return nil, backendErrors.NewNotFoundError("Invite links are not available")
	}
	invite, err := s.repo.GetWorkspaceInviteByIDIncludingDeleted(ctx, inviteID)
	if err != nil {
		return nil, fmt.Errorf("get invite: %w", err)
	}
	if invite == nil || invite.WorkspaceID != workspaceID {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	if invite.AcceptedAt != nil || invite.DeletedAt.Valid || time.Now().After(invite.ExpiresAt) {
		return nil, backendErrors.NewDomainError(backendErrors.CodeConflict, "This invite is no longer pending", http.StatusConflict, nil)
	}

	token, err := newInviteAcceptanceToken()
	if err != nil {
		return nil, err
	}
	if err := s.repo.SetWorkspaceInviteAcceptanceTokenHash(ctx, invite.ID, hashInviteAcceptanceToken(token)); err != nil {
		return nil, fmt.Errorf("store invite token: %w", err)
	}

	inviterName, workspaceName := "", ""
	if invite.Inviter != nil {
		inviterName = invite.Inviter.Name
		if inviterName == "" {
			inviterName = fmt.Sprintf("%s %s", invite.Inviter.FirstName, invite.Inviter.LastName)
		}
	}
	if invite.Workspace != nil {
		workspaceName = invite.Workspace.Name
	}

	message := fmt.Sprintf("Invite link for %s regenerated", invite.Email)
	s.recordAudit(ctx, models.AuditLog{
		EventType:         models.EventTypeWorkspaceInviteLinkRegenerated,
		WorkspaceID:       &workspaceID,
		InitiatedByUserID: &userID,
		AffectedUserEmail: &invite.Email,
		Message:           &message,
		Details:           map[string]interface{}{"InviteeEmail": invite.Email, "Role": string(invite.Role)},
	})

	return &responses.InviteCreatedResponse{InviteLink: localInviteLink(s.config.FrontendURL, inviterName, workspaceName, token)}, nil
}

func (s *service) GetWorkspaceMembers(ctx context.Context, workspaceID string, page, limit int, search string) (map[string]interface{}, error) {
	members, err := s.repo.GetWorkspaceMembers(ctx, workspaceID, page, limit, search)
	if err != nil {
		return nil, err
	}

	total, err := s.repo.CountWorkspaceMembers(ctx, workspaceID, search)
	if err != nil {
		return nil, err
	}

	result := make([]*responses.WorkspaceMemberResponse, 0, len(members))
	for _, member := range members {
		result = append(result, responses.ToWorkspaceMemberResponse(&member))
	}

	totalPages := (int(total) + limit - 1) / limit

	return map[string]interface{}{
		"data": result,
		"pagination": map[string]interface{}{
			"total":      total,
			"page":       page,
			"limit":      limit,
			"totalPages": totalPages,
		},
	}, nil
}

func (s *service) UpdateMemberRole(ctx context.Context, workspaceID string, memberID string, role models.WorkspaceRole, requesterUserID string) (*models.WorkspaceMember, error) {
	// Validate requesterUserID is provided (required for authorization checks)
	if requesterUserID == "" {
		return nil, fmt.Errorf("requester user ID is required")
	}

	// Role promotions to OWNER are not allowed through this endpoint.
	if role == models.WorkspaceRoleOwner {
		return nil, fmt.Errorf("cannot change member role to OWNER")
	}

	// Get the member first to get their user ID
	members, err := s.repo.GetWorkspaceMembers(ctx, workspaceID, 1, 0, "")
	if err != nil {
		return nil, err
	}

	var targetMember *models.WorkspaceMember
	for _, m := range members {
		if m.ID == memberID {
			targetMember = &m
			break
		}
	}

	if targetMember == nil {
		return nil, fmt.Errorf("member not found")
	}

	// Prevent changing OWNER's role to a non-OWNER role
	if targetMember.Role == models.WorkspaceRoleOwner && role != models.WorkspaceRoleOwner {
		// Provide a more specific error when the owner is trying to demote themselves
		if targetMember.UserID == requesterUserID {
			return nil, fmt.Errorf("As the workspace owner, you can’t change your role to a lower level.") //nolint:staticcheck // user-facing message
		}
		return nil, fmt.Errorf("cannot change workspace owner's role")
	}

	if err := s.repo.UpdateWorkspaceMemberRole(ctx, workspaceID, targetMember.UserID, role); err != nil {
		return nil, err
	}

	// Fetch updated member with User preloaded (needed for JSON response)
	updatedMember, err := s.repo.GetWorkspaceMemberWithUser(ctx, workspaceID, targetMember.UserID)
	if err != nil {
		return nil, err
	}

	// Write audit log so the notification dispatcher fires for the affected member.
	source := userAuditSource(ctx)
	roleStr := string(role)
	message := fmt.Sprintf("Member role changed to %s in workspace", roleStr)
	details := map[string]interface{}{
		"NewRole":     roleStr,
		"WorkspaceID": workspaceID,
	}
	if workspace, wErr := s.repo.GetWorkspaceByID(ctx, workspaceID); wErr == nil && workspace != nil {
		details["WorkspaceName"] = workspace.Name
		message = fmt.Sprintf("Your role in %s was changed to %s", workspace.Name, roleStr)
	}
	auditLog := models.AuditLog{
		EventType:         models.EventTypeWorkspaceMemberRoleChange,
		WorkspaceID:       &workspaceID,
		AffectedUserID:    &targetMember.UserID,
		InitiatedByUserID: &requesterUserID,
		Details:           &details,
		Message:           &message,
		Source:            &source,
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log for role change")
	}

	return updatedMember, nil
}

func (s *service) RemoveMember(ctx context.Context, workspaceID string, memberID string) error {
	// Get the member first to get their user ID
	members, err := s.repo.GetWorkspaceMembers(ctx, workspaceID, 1, 0, "")
	if err != nil {
		return err
	}

	var targetMember *models.WorkspaceMember
	for _, m := range members {
		if m.ID == memberID {
			targetMember = &m
			break
		}
	}

	if targetMember == nil {
		return fmt.Errorf("member not found")
	}

	// Don't allow removing the owner
	if targetMember.Role == models.WorkspaceRoleOwner {
		return fmt.Errorf("cannot remove workspace owner")
	}

	// Get the requester's role for tracking (from context or assume it's done by admin/owner)
	requesterUserID, _ := ctx.Value(contextkeys.UserID).(string)
	var requesterRole string
	if requesterUserID != "" {
		requesterMember, err := s.repo.GetWorkspaceMember(ctx, workspaceID, requesterUserID)
		if err == nil && requesterMember != nil {
			requesterRole = string(requesterMember.Role)
		}
	}

	// Delete the member
	if err := s.repo.DeleteWorkspaceMember(ctx, workspaceID, targetMember.UserID); err != nil {
		return err
	}

	// The removed member's open table streams for this workspace must end now.
	tablesse.Disconnect(targetMember.UserID, workspaceID)

	// Get updated members count for seat tracking
	seatsRemainingCount, err := s.repo.CountWorkspaceMembers(ctx, workspaceID, "")
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get workspace members for seat tracking")
	}
	seatsRemaining := int(seatsRemainingCount)

	// Track User Removed from Workspace event in PostHog
	if err := s.TrackUserRemovedFromWorkspace(ctx, targetMember.UserID, workspaceID, requesterRole, seatsRemaining); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to track User Removed from Workspace event")
	}

	return nil
}

// ==================== MILESTONE PROGRESS ====================

// extractAwardedMilestones extracts the awarded milestones from workspace settings
func extractAwardedMilestones(settings map[string]interface{}) []string {
	if settings == nil {
		return []string{}
	}

	progressMilestone, ok := settings["progress_milestone"].(map[string]interface{})
	if !ok {
		return []string{}
	}

	awardedMilestones, ok := progressMilestone["awarded_milestones"].([]interface{})
	if !ok {
		return []string{}
	}

	result := make([]string, 0, len(awardedMilestones))
	for _, milestone := range awardedMilestones {
		if str, ok := milestone.(string); ok {
			result = append(result, str)
		}
	}

	return result
}

// GetMilestoneProgress fetches the progress of all milestones for a workspace
func (s *service) GetMilestoneProgress(ctx context.Context, workspaceID string) (*responses.MilestoneProgressResponse, error) {
	s.logger.Infof(ctx, "Fetching milestone progress for workspace: %s", workspaceID)

	// Fetch workspace data
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}

	// Parse settings to get awarded milestones
	awardedMilestones := extractAwardedMilestones(workspace.Settings)

	// Create a map of awarded milestones for quick lookup
	awardedMap := make(map[string]bool)
	for _, milestone := range awardedMilestones {
		awardedMap[milestone] = true
	}

	// Build response using shared milestone configuration
	allConfigs := getAllMilestoneConfigs()
	milestones := make([]responses.MilestoneProgressItem, 0, len(allConfigs))

	for _, config := range allConfigs {
		milestones = append(milestones, responses.MilestoneProgressItem{
			Name:        config.Name,
			DisplayName: config.DisplayName,
			Description: config.Description,
			Credits:     config.Credits / 1000, // Convert milicredits to display credits
			Completed:   awardedMap[config.Name],
		})
	}

	return &responses.MilestoneProgressResponse{
		Milestones: milestones,
	}, nil
}

// generateUniqueWorkspaceName generates a unique workspace name by appending counter
// Only called when a name conflict is detected. Uses maxCounter + 1 for efficiency.
// Pattern: "Workspace" -> "Workspace 1" -> "Workspace 2"
func (s *service) generateUniqueWorkspaceName(ctx context.Context, name string, orgID string) (string, error) {
	// Fetch all workspaces in org to find max counter for this name
	workspacesInterface, err := s.repo.GetWorkspacesByOrganization(ctx, orgID)
	if err != nil {
		return "", fmt.Errorf("failed to fetch workspaces: %w", err)
	}

	maxCounter := 0
	for _, ws := range workspacesInterface {
		if workspace, ok := ws.(models.Workspace); ok {
			// Check if workspace name matches pattern "name N"
			if matches := workspaceNameCounterPattern.FindStringSubmatch(workspace.Name); matches != nil && matches[1] == name {
				if counter, err := strconv.Atoi(matches[2]); err == nil && counter > maxCounter {
					maxCounter = counter
				}
			}
		}
	}

	// Return next available counter
	return fmt.Sprintf("%s %d", name, maxCounter+1), nil
}

// inviteForAcceptance resolves the value from the email link. Hosted links carry
// the invite id. Local links carry the acceptance secret.
func (s *service) inviteForAcceptance(ctx context.Context, ref string) (*models.WorkspaceInvite, error) {
	if ref == "" {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	if !s.unverifiedLocalEmail() {
		return s.repo.GetWorkspaceInviteByID(ctx, ref)
	}
	if !isInviteAcceptanceToken(ref) {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	invite, err := s.repo.GetWorkspaceInviteByAcceptanceTokenHash(ctx, hashInviteAcceptanceToken(ref))
	if err != nil || invite == nil {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	return invite, nil
}

// inviteStateError returns a typed 4xx error for an invite that was already used or has expired.
func inviteStateError(invite *models.WorkspaceInvite) error {
	if invite.AcceptedAt != nil {
		name := ""
		if invite.Workspace != nil {
			name = invite.Workspace.Name
		}
		return backendErrors.InviteAlreadyAccepted(name)
	}
	if time.Now().After(invite.ExpiresAt) {
		inviter := ""
		if invite.Inviter != nil {
			inviter = invite.Inviter.Name
		}
		return backendErrors.InviteExpired(7, inviter)
	}
	return nil
}
