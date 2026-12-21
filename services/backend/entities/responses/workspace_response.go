package responses

import (
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// WorkspaceResponse represents the response for a workspace
type WorkspaceResponse struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Slug        *string                `json:"slug,omitempty"`
	OrgID       string                 `json:"orgId"`
	Description *string                `json:"description,omitempty"`
	Settings    map[string]interface{} `json:"settings,omitempty"`
	IsActive    bool                   `json:"isActive"`
	Role        *string                `json:"role,omitempty"`
	CreatedAt   time.Time              `json:"createdAt"`
	UpdatedAt   time.Time              `json:"updatedAt"`
}

type CreateWorkspaceResult struct {
	Workspace *WorkspaceResponse `json:"workspace"`
}

// WorkspaceMemberResponse represents the response for a workspace member
type WorkspaceMemberResponse struct {
	ID          string               `json:"id"`
	WorkspaceID string               `json:"workspaceId"`
	UserID      string               `json:"userId"`
	Role        models.WorkspaceRole `json:"role"`
	User        *UserBasicInfo       `json:"user,omitempty"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

// UserBasicInfo represents basic user information
type UserBasicInfo struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

// WorkspaceInviteResponse represents the response for a workspace invite
type WorkspaceInviteResponse struct {
	ID            string               `json:"id"`
	WorkspaceID   string               `json:"workspaceId"`
	Email         string               `json:"email"`
	Role          models.WorkspaceRole `json:"role"`
	InviterUserID string               `json:"inviterUserId"`
	Inviter       *UserBasicInfo       `json:"inviter,omitempty"`
	ExpiresAt     time.Time            `json:"expiresAt"`
	AcceptedAt    *time.Time           `json:"acceptedAt,omitempty"`
	CreatedAt     time.Time            `json:"createdAt"`
	UpdatedAt     time.Time            `json:"updatedAt"`
}

// DeletedResponse represents a generic deleted entity response
type DeletedResponse struct {
	ID        string     `json:"id"`
	DeletedAt *time.Time `json:"deletedAt"`
}

// DeleteRowsResponse represents the response for deleting rows
type DeleteRowsResponse struct {
	DeletedCount int      `json:"deletedCount"`
	RowIDs       []string `json:"rowIds"`
}

// ColumnDependencyInfo represents a single column dependency
type ColumnDependencyInfo struct {
	ColumnID       string `json:"columnId"`
	ColumnName     string `json:"columnName"`
	DisplayName    string `json:"displayName"`
	DependencyType string `json:"dependencyType"` // "input_mapping", "trigger_columns", "formula", etc.
	WaterfallGroup string `json:"waterfallGroup,omitempty"`
}

// DeleteColumnErrorResponse represents the error response when column deletion fails due to dependencies
type DeleteColumnErrorResponse struct {
	Success          bool                   `json:"success"`
	Message          string                 `json:"message"`
	Code             string                 `json:"code"` // "COLUMN_HAS_DEPENDENCIES", "LAST_ACTION_IN_WATERFALL", etc.
	ColumnID         string                 `json:"columnId"`
	ColumnName       string                 `json:"columnName"`
	DependentColumns []ColumnDependencyInfo `json:"dependentColumns,omitempty"`
	WaterfallGroups  []string               `json:"waterfallGroups,omitempty"`
}

// ToWorkspaceResponse converts a Workspace model to WorkspaceResponse
func ToWorkspaceResponse(workspace *models.Workspace, role *models.WorkspaceRole) *WorkspaceResponse {
	response := &WorkspaceResponse{
		ID:          workspace.ID,
		Name:        workspace.Name,
		Slug:        workspace.Slug,
		OrgID:       workspace.OrgID,
		Description: workspace.Description,
		IsActive:    workspace.IsActive,
		CreatedAt:   workspace.CreatedAt,
		UpdatedAt:   workspace.UpdatedAt,
	}

	// Convert settings
	if workspace.Settings != nil {
		response.Settings = workspace.Settings
	}

	// Add role if provided
	if role != nil {
		roleStr := string(*role)
		response.Role = &roleStr
	}

	return response
}

// ToWorkspaceMemberResponse converts a WorkspaceMember model to WorkspaceMemberResponse
func ToWorkspaceMemberResponse(member *models.WorkspaceMember) *WorkspaceMemberResponse {
	response := &WorkspaceMemberResponse{
		ID:          member.ID,
		WorkspaceID: member.WorkspaceID,
		UserID:      member.UserID,
		Role:        member.Role,
		CreatedAt:   member.CreatedAt,
		UpdatedAt:   member.UpdatedAt,
	}

	// Add user info if available
	if member.User != nil {
		response.User = &UserBasicInfo{
			ID:        member.User.ID,
			Email:     member.User.Email,
			FirstName: member.User.FirstName,
			LastName:  member.User.LastName,
		}
	}

	return response
}

// ToWorkspaceInviteResponse converts a WorkspaceInvite model to WorkspaceInviteResponse
func ToWorkspaceInviteResponse(invite *models.WorkspaceInvite) *WorkspaceInviteResponse {
	response := &WorkspaceInviteResponse{
		ID:            invite.ID,
		WorkspaceID:   invite.WorkspaceID,
		Email:         invite.Email,
		Role:          invite.Role,
		InviterUserID: invite.InviterUserID,
		ExpiresAt:     invite.ExpiresAt,
		AcceptedAt:    invite.AcceptedAt,
		CreatedAt:     invite.CreatedAt,
		UpdatedAt:     invite.UpdatedAt,
	}

	// Add inviter info if available
	if invite.Inviter != nil {
		response.Inviter = &UserBasicInfo{
			ID:        invite.Inviter.ID,
			Email:     invite.Inviter.Email,
			FirstName: invite.Inviter.FirstName,
			LastName:  invite.Inviter.LastName,
		}
	}

	return response
}

// InviteLookupResponse is the public view of an invite for GET /invites/:token.
// Role is "member" or "admin"; Status is "pending", "accepted", "declined" or "expired".
type InviteLookupResponse struct {
	Token         string    `json:"token"`
	WorkspaceID   string    `json:"workspaceId"`
	Role          string    `json:"role"`
	Inviter       string    `json:"inviter"`
	WorkspaceName string    `json:"workspaceName"`
	MemberCount   int       `json:"memberCount"`
	ExpiresAt     time.Time `json:"expiresAt"`
	Status        string    `json:"status"`
}

// InviteCreatedResponse is the create-invite body. InviteLink is set only in
// local mode, and only in this response. Lists do not carry it.
type InviteCreatedResponse struct {
	InviteLink string `json:"inviteLink,omitempty"`
}
