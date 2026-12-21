package requests

import (
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// WorkspaceURI represents the URL parameters for workspace routes
type WorkspaceURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
}

// WorkspaceInviteURI represents the URL parameters for workspace invite routes
type WorkspaceInviteURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	InviteID    string `uri:"inviteId" binding:"required,uuid"`
}

// WorkspaceMemberURI represents the URL parameters for workspace member routes
type WorkspaceMemberURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	MemberID    string `uri:"memberId" binding:"required,uuid"`
}

// WorkspaceTableURI represents the URL parameters for workspace table routes
type WorkspaceTableURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	TableID     string `uri:"tableId" binding:"required,uuid"`
}

// GetWorkspaceTablesQuery represents the query parameters for listing workspace tables
type GetWorkspaceTablesQuery struct {
	PaginationQuery
	SortQuery
	WorkbookID string `form:"workbookId" binding:"omitempty,uuid"`
}

// WorkspaceTableColumnURI represents the URL parameters for workspace table column routes
type WorkspaceTableColumnURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	TableID     string `uri:"tableId" binding:"required,uuid"`
	ColumnID    string `uri:"columnId" binding:"required,uuid"`
}

// CreateWorkspaceRequest represents the request to create a workspace
type CreateWorkspaceRequest struct {
	OrganisationID string                 `json:"organisationId" binding:"omitempty,uuid"` // optional; empty means the user's own organization
	Name           string                 `json:"name" binding:"required"`
	Slug           *string                `json:"slug,omitempty"` // optional; picked from the name when absent
	Description    *string                `json:"description,omitempty"`
	Settings       map[string]interface{} `json:"settings,omitempty"`
	// Optional plan and redirect fields retained for API compatibility.
	PlanKey    *string `json:"planKey,omitempty"`
	Term       *string `json:"term,omitempty"` // "MONTHLY" or "YEARLY"
	SuccessUrl *string `json:"successUrl,omitempty"`
	CancelUrl  *string `json:"cancelUrl,omitempty"`
	PromoCode  *string `json:"promoCode,omitempty"`
}

// UpdateWorkspaceRequest represents the request to update a workspace
type UpdateWorkspaceRequest struct {
	Name        *string                `json:"name,omitempty"`
	Slug        *string                `json:"slug,omitempty"`
	Description *string                `json:"description,omitempty"`
	Settings    map[string]interface{} `json:"settings,omitempty"`
	IsActive    *bool                  `json:"isActive,omitempty"`
}

// InviteUserRequest represents the request to invite a user to a workspace
type InviteUserRequest struct {
	Email string               `json:"email" binding:"required,email"`
	Role  models.WorkspaceRole `json:"role" binding:"required,oneof=ADMIN EDITOR VIEWER"`
}

// UpdateMemberRoleRequest represents the request to update a member's role
type UpdateMemberRoleRequest struct {
	Role models.WorkspaceRole `json:"role" binding:"required,oneof=ADMIN EDITOR VIEWER"`
}

// DeleteTableRequest represents the request to delete a table
type DeleteTableRequest struct {
	Hard bool `json:"hard"`
}

// DeleteRowsRequest is the body of DELETE /workspaces/:ws/tables/:tableId/rows.
// Exactly one of RowIDs and Selection is set. A bare RowIDs list is the old
// shape and means a selection of mode "ids".
type DeleteRowsRequest struct {
	RowIDs    []string      `json:"rowIds"`
	Selection *RowSelection `json:"selection"`
}

// ToSelection turns the body into one selection.
// Both fields, or neither, is an error. A bare rowIds list becomes mode "ids".
func (r *DeleteRowsRequest) ToSelection() (*RowSelection, error) {
	if r == nil {
		return nil, fmt.Errorf("exactly one of rowIds or selection is required")
	}
	hasRowIDs := len(r.RowIDs) > 0
	hasSelection := r.Selection != nil
	if hasRowIDs == hasSelection {
		return nil, fmt.Errorf("exactly one of rowIds or selection is required")
	}
	if hasRowIDs {
		sel := &RowSelection{Mode: "ids", RowIDs: r.RowIDs}
		if err := sel.Validate(); err != nil {
			return nil, err
		}
		return sel, nil
	}
	if err := r.Selection.Validate(); err != nil {
		return nil, err
	}
	return r.Selection, nil
}

// DeleteColumnQuery represents query parameters for column deletion
type DeleteColumnQuery struct {
	Mode string `form:"mode" binding:"omitempty,oneof=cascade parent-only"`
}

// UndoRequest is the body of POST /invites/undo and POST /notifications/undo-read.
type UndoRequest struct {
	UndoToken string `json:"undoToken" binding:"required"`
}
