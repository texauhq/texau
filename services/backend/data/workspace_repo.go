package data

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/wsslug"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== WORKSPACE OPERATIONS ====================

func (m *postgresRepositoryManager) GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]interface{}, error) {
	var workspaces []models.Workspace
	if err := m.getDB(ctx).
		Where("\"orgId\" = ? AND \"deletedAt\" IS NULL", orgID).
		Order("\"createdAt\" DESC").
		Find(&workspaces).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspaces by organization")
		return nil, fmt.Errorf("failed to get workspaces: %w", err)
	}

	result := make([]interface{}, len(workspaces))
	for i, workspace := range workspaces {
		result[i] = workspace
	}
	return result, nil
}

func (m *postgresRepositoryManager) GetWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	var workspaces []models.Workspace

	// Query workspaces where the user is the creator (userId column)
	// or is a member through WorkspaceMember table
	if err := m.db.WithContext(ctx).
		Where("\"userId\" = ? AND \"deletedAt\" IS NULL", userID).
		Order("\"createdAt\" DESC").
		Find(&workspaces).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspaces by user ID")
		return nil, fmt.Errorf("failed to get workspaces: %w", err)
	}

	return workspaces, nil
}
func (m *postgresRepositoryManager) GetAllWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	var workspaces []models.Workspace

	// Find workspaces where the user is the creator or is a member via WorkspaceMember
	if err := m.getDB(ctx).
		Table("\"Workspace\" w").
		Select("DISTINCT w.*").
		Joins("LEFT JOIN \"WorkspaceMember\" wm ON wm.\"workspaceId\" = w.id AND wm.\"userId\" = ? AND wm.\"deletedAt\" IS NULL", userID).
		Where("(w.\"userId\" = ? OR wm.\"userId\" = ?) AND w.\"deletedAt\" IS NULL", userID, userID).
		Order("w.\"createdAt\" DESC").
		Find(&workspaces).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspaces by user ID")
		return nil, fmt.Errorf("failed to get workspaces: %w", err)
	}

	return workspaces, nil
}

// ErrWorkspaceSlugTaken means another live workspace already has the slug.
var ErrWorkspaceSlugTaken = errors.New("workspace slug is taken")

// CreateWorkspace inserts the workspace. With Slug set, a taken slug returns ErrWorkspaceSlugTaken.
// With Slug nil, it picks the first free slug from the name: name, name-2, name-3 and so on.
func (m *postgresRepositoryManager) CreateWorkspace(ctx context.Context, workspace *models.Workspace) error {
	if workspace.Slug != nil {
		return m.insertWorkspace(ctx, workspace)
	}
	base := wsslug.From(workspace.Name)
	var used []string
	if err := m.getDB(ctx).Model(&models.Workspace{}).
		Where("\"deletedAt\" IS NULL AND (slug = ? OR slug LIKE ?)", base, base+"-%").
		Pluck("slug", &used).Error; err != nil {
		return fmt.Errorf("failed to list workspace slugs: %w", err)
	}
	taken := make(map[string]bool, len(used))
	for _, s := range used {
		taken[s] = true
	}
	// A concurrent create can take the picked slug between the read and the insert; try the next one.
	for n, tries := 1, 0; tries < 5; n++ {
		slug := wsslug.WithSuffix(base, n)
		if taken[slug] || wsslug.Problem(slug) != "" {
			continue
		}
		workspace.Slug = &slug
		err := m.insertWorkspace(ctx, workspace)
		if !errors.Is(err, ErrWorkspaceSlugTaken) {
			return err
		}
		taken[slug] = true
		tries++
	}
	workspace.Slug = nil
	return fmt.Errorf("failed to create workspace: no free slug for %q", base)
}

func (m *postgresRepositoryManager) insertWorkspace(ctx context.Context, workspace *models.Workspace) error {
	// Inside a transaction this is a savepoint: after a slug conflict the transaction stays usable
	// and CreateWorkspace can try the next slug.
	if err := m.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(workspace).Error
	}); err != nil {
		if isWorkspaceSlugConflict(err) {
			return ErrWorkspaceSlugTaken
		}
		m.logger.WithError(ctx, err).Error("Failed to create workspace")
		return fmt.Errorf("failed to create workspace: %w", err)
	}
	return nil
}

// isWorkspaceSlugConflict matches a unique violation (SQLSTATE 23505) on the slug index.
func isWorkspaceSlugConflict(err error) bool {
	return IsUniqueViolation(err) && strings.Contains(err.Error(), "slug")
}

// WorkspaceSlugExists reports whether a live workspace has the slug.
func (m *postgresRepositoryManager) WorkspaceSlugExists(ctx context.Context, slug string) (bool, error) {
	var n int64
	if err := m.db.WithContext(ctx).Model(&models.Workspace{}).
		Where("slug = ? AND \"deletedAt\" IS NULL", slug).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("failed to check workspace slug: %w", err)
	}
	return n > 0, nil
}

func (m *postgresRepositoryManager) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	var workspace models.Workspace
	if err := m.db.WithContext(ctx).Where("id = ? AND \"deletedAt\" IS NULL", workspaceID).First(&workspace).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("workspace not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace by ID")
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}
	return &workspace, nil
}

func (m *postgresRepositoryManager) GetWorkspaceFields(ctx context.Context, workspaceID string, fields ...string) (*models.Workspace, error) {
	var workspace models.Workspace
	result := m.db.WithContext(ctx).
		Select(fields).
		Where("id = ? AND \"deletedAt\" IS NULL", workspaceID).
		First(&workspace)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, nil
		}
		m.logger.WithError(ctx, result.Error).Error("Failed to get workspace fields")
		return nil, fmt.Errorf("failed to get workspace fields: %w", result.Error)
	}
	return &workspace, nil
}

func (m *postgresRepositoryManager) GetWorkspaceByNameAndOrgID(ctx context.Context, name string, orgID string) (*models.Workspace, error) {
	var workspace models.Workspace
	if err := m.getDB(ctx).Where("name = ? AND \"orgId\" = ? AND \"deletedAt\" IS NULL", name, orgID).First(&workspace).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Return nil, nil when not found (not an error)
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace by name and org ID")
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}
	return &workspace, nil
}

func (m *postgresRepositoryManager) UpdateWorkspace(ctx context.Context, workspaceID string, updates map[string]interface{}) error {
	if err := m.getDB(ctx).Model(&models.Workspace{}).Where("id = ?", workspaceID).Updates(updates).Error; err != nil {
		if isWorkspaceSlugConflict(err) {
			return ErrWorkspaceSlugTaken
		}
		m.logger.WithError(ctx, err).Error("Failed to update workspace")
		return fmt.Errorf("failed to update workspace: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) DeleteWorkspace(ctx context.Context, workspaceID string) error {
	if err := m.db.WithContext(ctx).Where("id = ?", workspaceID).Delete(&models.Workspace{}).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete workspace")
		return fmt.Errorf("failed to delete workspace: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) SoftDeleteWorkspace(ctx context.Context, workspaceID string) error {
	now := time.Now()
	if err := m.db.WithContext(ctx).
		Model(&models.Workspace{}).
		Where("id = ?", workspaceID).
		Updates(map[string]interface{}{
			"deletedAt": &now,
			"isActive":  false,
		}).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to soft delete workspace")
		return fmt.Errorf("failed to soft delete workspace: %w", err)
	}
	return nil
}

// ==================== WORKSPACE MEMBER OPERATIONS ====================

func (m *postgresRepositoryManager) CreateWorkspaceMember(ctx context.Context, member *models.WorkspaceMember) error {
	if err := m.getDB(ctx).Create(member).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create workspace member")
		return fmt.Errorf("failed to create workspace member: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetWorkspaceMember(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error) {
	var member models.WorkspaceMember
	if err := m.getDB(ctx).
		Where("\"workspaceId\" = ? AND \"userId\" = ? AND \"deletedAt\" IS NULL", workspaceID, userID).
		First(&member).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Not an error, just no membership
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace member")
		return nil, fmt.Errorf("failed to get workspace member: %w", err)
	}
	return &member, nil
}

// GetRemovedWorkspaceIDs lists the workspaces in which the user had a membership that was deleted.
func (m *postgresRepositoryManager) GetRemovedWorkspaceIDs(ctx context.Context, userID string) ([]string, error) {
	var ids []string
	if err := m.getDB(ctx).Unscoped().Model(&models.WorkspaceMember{}).
		Where("\"userId\" = ? AND \"deletedAt\" IS NOT NULL", userID).
		Distinct().Pluck("\"workspaceId\"", &ids).Error; err != nil {
		return nil, fmt.Errorf("failed to list removed memberships: %w", err)
	}
	return ids, nil
}

// GetWorkspaceMemberRolesByWorkspaceIDs batch-fetches user roles across multiple workspaces in a single query.
// Returns a map of workspaceID -> role. Used to eliminate N+1 queries in GetUserWorkspaces.
func (m *postgresRepositoryManager) GetWorkspaceMemberRolesByWorkspaceIDs(ctx context.Context, userID string, workspaceIDs []string) (map[string]models.WorkspaceRole, error) {
	if len(workspaceIDs) == 0 {
		return make(map[string]models.WorkspaceRole), nil
	}
	var members []models.WorkspaceMember
	if err := m.db.WithContext(ctx).
		Select("\"workspaceId\"", "role").
		Where("\"userId\" = ? AND \"workspaceId\" IN ? AND \"deletedAt\" IS NULL", userID, workspaceIDs).
		Find(&members).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspace member roles by workspace IDs")
		return nil, fmt.Errorf("failed to get workspace member roles: %w", err)
	}
	result := make(map[string]models.WorkspaceRole, len(members))
	for _, member := range members {
		result[member.WorkspaceID] = member.Role
	}
	return result, nil
}

// GetWorkspaceMemberWithWorkspace validates workspace existence and membership in a single JOIN query.
// Returns the member, the workspace's orgID, and an error.
// This replaces the 2-query pattern (GetWorkspaceByID + GetWorkspaceMember) in workspace middleware.
func (m *postgresRepositoryManager) GetWorkspaceMemberWithWorkspace(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, string, error) {
	var member models.WorkspaceMember
	var orgID string

	// Single query: JOIN WorkspaceMember with Workspace to validate both exist and are not deleted
	row := m.db.WithContext(ctx).
		Table("\"WorkspaceMember\" wm").
		Select("wm.id", "wm.\"workspaceId\"", "wm.\"userId\"", "wm.role", "w.\"orgId\"").
		Joins("INNER JOIN \"Workspace\" w ON w.id = wm.\"workspaceId\"").
		Where("wm.\"workspaceId\" = ? AND wm.\"userId\" = ? AND wm.\"deletedAt\" IS NULL AND w.\"deletedAt\" IS NULL", workspaceID, userID).
		Row()

	if err := row.Scan(&member.ID, &member.WorkspaceID, &member.UserID, &member.Role, &orgID); err != nil {
		if err == sql.ErrNoRows {
			return nil, "", nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace member with workspace")
		return nil, "", fmt.Errorf("failed to get workspace member with workspace: %w", err)
	}
	return &member, orgID, nil
}

// GetWorkspaceMemberWithUser retrieves a workspace member with the User relation preloaded.
// Use this only when the User data is needed in the response (e.g., UpdateMemberRole).
// For authorization checks (middleware), use GetWorkspaceMember instead — it skips the JOIN.
func (m *postgresRepositoryManager) GetWorkspaceMemberWithUser(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error) {
	var member models.WorkspaceMember
	if err := m.db.WithContext(ctx).
		Preload("User").
		Where("\"workspaceId\" = ? AND \"userId\" = ? AND \"deletedAt\" IS NULL", workspaceID, userID).
		First(&member).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace member with user")
		return nil, fmt.Errorf("failed to get workspace member: %w", err)
	}
	return &member, nil
}

func (m *postgresRepositoryManager) GetWorkspaceMemberByEmail(ctx context.Context, workspaceID string, email string) (*models.WorkspaceMember, error) {
	var member models.WorkspaceMember
	if err := m.db.WithContext(ctx).
		Joins("JOIN \"User\" ON \"User\".id = \"WorkspaceMember\".\"userId\"").
		Preload("User").
		Where("\"WorkspaceMember\".\"workspaceId\" = ? AND \"User\".email = ? AND \"WorkspaceMember\".\"deletedAt\" IS NULL", workspaceID, email).
		First(&member).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Not an error, just no membership
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace member by email")
		return nil, fmt.Errorf("failed to get workspace member by email: %w", err)
	}
	return &member, nil
}

func (m *postgresRepositoryManager) GetWorkspaceMembers(ctx context.Context, workspaceID string, page, limit int, search string) ([]models.WorkspaceMember, error) {
	q := m.db.WithContext(ctx).
		Model(&models.WorkspaceMember{}).
		Joins("User").
		Where(`"WorkspaceMember"."workspaceId" = ?`, workspaceID)

	if search != "" {
		q = q.Where(`"User".email ILIKE ? OR "User"."firstName" ILIKE ? OR "User"."lastName" ILIKE ?`,
			"%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	q = q.Order(`"WorkspaceMember"."createdAt" ASC`)

	if limit > 0 {
		q = q.Offset((page - 1) * limit).Limit(limit)
	}

	var members []models.WorkspaceMember
	if err := q.Find(&members).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspace members")
		return nil, fmt.Errorf("failed to get workspace members: %w", err)
	}

	return members, nil
}

func (m *postgresRepositoryManager) CountWorkspaceMembers(ctx context.Context, workspaceID string, search string) (int64, error) {
	var total int64

	q := m.db.WithContext(ctx).
		Model(&models.WorkspaceMember{}).
		Where(`"WorkspaceMember"."workspaceId" = ?`, workspaceID)

	if search != "" {
		q = q.Joins("User").
			Where(`"User".email ILIKE ? OR "User"."firstName" ILIKE ? OR "User"."lastName" ILIKE ?`,
				"%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if err := q.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count workspace members")
		return 0, fmt.Errorf("failed to count workspace members: %w", err)
	}

	return total, nil
}

func (m *postgresRepositoryManager) UpdateWorkspaceMemberRole(ctx context.Context, workspaceID string, userID string, role models.WorkspaceRole) error {
	if err := m.db.WithContext(ctx).
		Model(&models.WorkspaceMember{}).
		Where("\"workspaceId\" = ? AND \"userId\" = ?", workspaceID, userID).
		Update("role", role).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update workspace member role")
		return fmt.Errorf("failed to update member role: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) DeleteWorkspaceMember(ctx context.Context, workspaceID string, userID string) error {
	if err := m.db.WithContext(ctx).
		Where("\"workspaceId\" = ? AND \"userId\" = ?", workspaceID, userID).
		Delete(&models.WorkspaceMember{}).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete workspace member")
		return fmt.Errorf("failed to delete workspace member: %w", err)
	}
	return nil
}

// ==================== WORKSPACE INVITE OPERATIONS ====================

func (m *postgresRepositoryManager) CreateWorkspaceInvite(ctx context.Context, invite *models.WorkspaceInvite) error {
	db := m.getDB(ctx) // Use transaction if available
	if err := db.Create(invite).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create workspace invite")
		return fmt.Errorf("failed to create workspace invite: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetWorkspaceInviteByID(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error) {
	var invite models.WorkspaceInvite
	q := m.getDB(ctx).
		Preload("Inviter").
		Preload("Workspace").
		Where("id = ?", inviteID)

	// Lock invite row during transactional operations (accept/decline/cancel)
	// to prevent concurrent state transitions from racing.
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	if err := q.First(&invite).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("invite not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace invite by ID")
		return nil, fmt.Errorf("failed to get workspace invite: %w", err)
	}
	return &invite, nil
}

// GetWorkspaceInviteByAcceptanceTokenHash loads an invite, including a soft-deleted
// one, by the SHA-256 hex digest of its local acceptance secret. The plaintext
// is never stored. Hosted invites have a null hash and are not found here.
func (m *postgresRepositoryManager) GetWorkspaceInviteByAcceptanceTokenHash(ctx context.Context, hash string) (*models.WorkspaceInvite, error) {
	var invite models.WorkspaceInvite
	q := m.getDB(ctx).Unscoped().
		Preload("Inviter").
		Preload("Workspace").
		Where(`"acceptanceTokenHash" = ?`, hash)
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.First(&invite).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("invite not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace invite by acceptance token")
		return nil, fmt.Errorf("failed to get workspace invite: %w", err)
	}
	return &invite, nil
}

// SetWorkspaceInviteAcceptanceTokenHash writes the hash with raw SQL so the
// GORM insert used by hosted invites does not reference the column.
func (m *postgresRepositoryManager) SetWorkspaceInviteAcceptanceTokenHash(ctx context.Context, inviteID, hash string) error {
	res := m.getDB(ctx).Exec(`UPDATE "WorkspaceInvite" SET "acceptanceTokenHash" = ? WHERE id = ? AND "deletedAt" IS NULL`, hash, inviteID)
	if res.Error != nil {
		return fmt.Errorf("set invite acceptance token: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("invite not found")
	}
	return nil
}

func (m *postgresRepositoryManager) GetWorkspaceInvites(ctx context.Context, workspaceID string) ([]models.WorkspaceInvite, error) {
	var invites []models.WorkspaceInvite
	if err := m.getDB(ctx).
		Preload("Inviter").
		Where("\"workspaceId\" = ? AND \"acceptedAt\" IS NULL AND \"expiresAt\" > NOW()", workspaceID).
		Order("\"createdAt\" DESC").
		Find(&invites).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspace invites")
		return nil, fmt.Errorf("failed to get workspace invites: %w", err)
	}
	return invites, nil
}

func (m *postgresRepositoryManager) CountActiveWorkspaceInvites(ctx context.Context, workspaceID string) (int, error) {
	var count int64
	if err := m.getDB(ctx).
		Model(&models.WorkspaceInvite{}).
		Where("\"workspaceId\" = ? AND \"acceptedAt\" IS NULL AND \"deletedAt\" IS NULL AND \"expiresAt\" > NOW()", workspaceID).
		Count(&count).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count active workspace invites")
		return 0, fmt.Errorf("failed to count active workspace invites: %w", err)
	}
	return int(count), nil
}

func (m *postgresRepositoryManager) GetPendingInvitesByEmailAndWorkspaceWithLock(ctx context.Context, workspaceID string, email string) ([]models.WorkspaceInvite, error) {
	var invites []models.WorkspaceInvite
	db := m.getDB(ctx) // Uses transaction if available
	if err := db.
		Where("\"workspaceId\" = ? AND email = ? AND \"acceptedAt\" IS NULL AND \"deletedAt\" IS NULL AND \"expiresAt\" > NOW()", workspaceID, email).
		Clauses(clause.Locking{Strength: "UPDATE"}). // SELECT FOR UPDATE
		Order("\"createdAt\" DESC").
		Find(&invites).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get pending invites with lock")
		return nil, fmt.Errorf("failed to get pending invites: %w", err)
	}
	return invites, nil
}

func (m *postgresRepositoryManager) UpdateWorkspaceInvite(ctx context.Context, inviteID string, updates map[string]interface{}) error {
	db := m.getDB(ctx) // Use transaction if available
	if err := db.
		Model(&models.WorkspaceInvite{}).
		Where("id = ?", inviteID).
		Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update workspace invite")
		return fmt.Errorf("failed to update invite: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) AcceptWorkspaceInvite(ctx context.Context, inviteID string) error {
	now := time.Now()
	result := m.getDB(ctx).
		Model(&models.WorkspaceInvite{}).
		Where("id = ? AND \"deletedAt\" IS NULL", inviteID).
		Update("acceptedAt", now)
	if result.Error != nil {
		m.logger.WithError(ctx, result.Error).Error("Failed to accept workspace invite")
		return fmt.Errorf("failed to accept invite: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("invite not found or already declined/cancelled")
	}
	return nil
}

// GetWorkspaceInviteByIDIncludingDeleted returns the invite even when it was declined or
// cancelled (soft-deleted). Returns nil, nil when no invite has that ID.
func (m *postgresRepositoryManager) GetWorkspaceInviteByIDIncludingDeleted(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error) {
	var invite models.WorkspaceInvite
	err := m.getDB(ctx).Unscoped().
		Preload("Inviter").
		Preload("Workspace").
		Where("id = ?", inviteID).
		First(&invite).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspace invite including deleted")
		return nil, fmt.Errorf("failed to get invite: %w", err)
	}
	return &invite, nil
}

func (m *postgresRepositoryManager) DeclineWorkspaceInvite(ctx context.Context, inviteID string) error {
	now := time.Now()
	if err := m.db.WithContext(ctx).
		Model(&models.WorkspaceInvite{}).
		Where("id = ?", inviteID).
		Update("deletedAt", now).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to decline workspace invite")
		return fmt.Errorf("failed to decline invite: %w", err)
	}
	return nil
}

// RestoreDeclinedWorkspaceInvite clears deletedAt on a declined invite (decline undo).
// Accepted invites are left alone.
func (m *postgresRepositoryManager) RestoreDeclinedWorkspaceInvite(ctx context.Context, inviteID string) error {
	if err := m.db.WithContext(ctx).Unscoped().
		Model(&models.WorkspaceInvite{}).
		Where("id = ? AND \"deletedAt\" IS NOT NULL AND \"acceptedAt\" IS NULL", inviteID).
		Update("deletedAt", nil).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to restore declined workspace invite")
		return fmt.Errorf("failed to restore invite: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) CancelWorkspaceInvite(ctx context.Context, inviteID string) error {
	now := time.Now()
	if err := m.db.WithContext(ctx).
		Model(&models.WorkspaceInvite{}).
		Where("id = ?", inviteID).
		Update("deletedAt", now).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to cancel workspace invite")
		return fmt.Errorf("failed to cancel invite: %w", err)
	}
	return nil
}

// AdminListWorkspaces returns a paginated list of non-deleted workspaces with optional search.
func (m *postgresRepositoryManager) AdminListWorkspaces(ctx context.Context, search string, page int, limit int) ([]models.Workspace, int64, error) {
	var workspaces []models.Workspace
	var total int64

	q := m.db.WithContext(ctx).Model(&models.Workspace{}).Where("\"deletedAt\" IS NULL")

	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ?", like)
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count workspaces: %w", err)
	}

	offset := (page - 1) * limit
	if err := q.Order("\"createdAt\" DESC").Offset(offset).Limit(limit).Find(&workspaces).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list workspaces: %w", err)
	}

	return workspaces, total, nil
}
