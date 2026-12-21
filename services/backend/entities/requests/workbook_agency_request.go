package requests

import "github.com/texauhq/texau-v3-workflows/services/backend/entities/models"

// WorkbookMemberURI captures :workbookId and :userId path params.
type WorkbookMemberURI struct {
	WorkbookID string `uri:"workbookId" binding:"required,uuid"`
	UserID     string `uri:"userId" binding:"required,uuid"`
}

// UpsertWorkbookMemberRequest adds or updates a WorkbookMember role.
type UpsertWorkbookMemberRequest struct {
	UserID string               `json:"userId" binding:"required,uuid"`
	Role   models.WorkspaceRole `json:"role" binding:"required,oneof=OWNER ADMIN EDITOR VIEWER"`
}

// UpdateWorkbookMemberRoleRequest updates an existing WorkbookMember role.
type UpdateWorkbookMemberRoleRequest struct {
	Role models.WorkspaceRole `json:"role" binding:"required,oneof=OWNER ADMIN EDITOR VIEWER"`
}

// CloneWorkbookRequest clones a workbook into the same or another workspace.
type CloneWorkbookRequest struct {
	TargetWorkspaceID string `json:"targetWorkspaceId" binding:"required,uuid"`
	Name              string `json:"name" binding:"omitempty,max=255"`
}

// HandoverWorkbookRequest transfers/clones a workbook to a client workspace and optionally assigns a new owner.
type HandoverWorkbookRequest struct {
	TargetWorkspaceID string `json:"targetWorkspaceId" binding:"required,uuid"`
	Name              string `json:"name" binding:"omitempty,max=255"`
	NewOwnerUserID    string `json:"newOwnerUserId" binding:"omitempty,uuid"`
	ArchiveSource     bool   `json:"archiveSource"`
}
