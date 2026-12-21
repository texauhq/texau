package services

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"gorm.io/gorm"
)

func nullableUserIDPtr(id string) *string {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// GetEffectiveWorkbookRole resolves the caller's effective role on a workbook,
// binding workbookID to workspaceID. Workspace OWNER/ADMIN always retain their workspace role.
func (s *service) GetEffectiveWorkbookRole(
	ctx context.Context,
	workbookID, workspaceID, userID string,
	workspaceRole models.WorkspaceRole,
) (models.WorkspaceRole, error) {
	if wb, err := s.repo.GetWorkbookByID(ctx, workbookID, workspaceID); err != nil || wb == nil {
		return "", errors.NewNotFoundError("Workbook not found")
	}

	if workspaceRole == models.WorkspaceRoleOwner || workspaceRole == models.WorkspaceRoleAdmin {
		return workspaceRole, nil
	}

	member, err := s.repo.GetWorkbookMember(ctx, workbookID, userID)
	if err != nil {
		return "", fmt.Errorf("failed to check workbook membership: %w", err)
	}
	if member != nil {
		return member.Role, nil
	}

	count, err := s.repo.CountWorkbookMembers(ctx, workbookID)
	if err != nil {
		return "", fmt.Errorf("failed to count workbook members: %w", err)
	}
	if count > 0 {
		return "", errors.NewForbiddenError("You do not have access to this workbook", nil)
	}
	return workspaceRole, nil
}

// requireWorkbookRoleIfRestricted enforces minRole on workbookID when explicit WorkbookMember rows exist
// or when the caller's workspace membership is found.
func (s *service) requireWorkbookRoleIfRestricted(
	ctx context.Context,
	workbookID, workspaceID, userID string,
	minRole models.WorkspaceRole,
) error {
	wsMember, _ := s.repo.GetWorkspaceMember(ctx, workspaceID, userID)
	if wsMember != nil {
		role, err := s.GetEffectiveWorkbookRole(ctx, workbookID, workspaceID, userID, wsMember.Role)
		if err != nil {
			return err
		}
		if !models.HasWorkspaceRoleOrAbove(role, minRole) {
			return errors.NewForbiddenError("You do not have permission to perform this action on this workbook", nil)
		}
		return nil
	}

	count, err := s.repo.CountWorkbookMembers(ctx, workbookID)
	if err != nil {
		return fmt.Errorf("failed to count workbook members: %w", err)
	}
	if count == 0 {
		return nil
	}
	member, err := s.repo.GetWorkbookMember(ctx, workbookID, userID)
	if err != nil || member == nil || !models.HasWorkspaceRoleOrAbove(member.Role, minRole) {
		return errors.NewForbiddenError("You do not have permission to perform this action on this workbook", nil)
	}
	return nil
}

// canAccessWorkbookInList returns true if userID can view workbookID in workspaceID, caching per workbookID.
func (s *service) canAccessWorkbookInList(
	ctx context.Context,
	workbookID, workspaceID, userID string,
	cache map[string]bool,
) bool {
	if allowed, ok := cache[workbookID]; ok {
		return allowed
	}
	if wsMember, _ := s.repo.GetWorkspaceMember(ctx, workspaceID, userID); wsMember != nil {
		if wsMember.Role == models.WorkspaceRoleOwner || wsMember.Role == models.WorkspaceRoleAdmin {
			cache[workbookID] = true
			return true
		}
	}
	count, err := s.repo.CountWorkbookMembers(ctx, workbookID)
	if err != nil {
		return false
	}
	if count == 0 {
		cache[workbookID] = true
		return true
	}
	member, err := s.repo.GetWorkbookMember(ctx, workbookID, userID)
	allowed := err == nil && member != nil
	cache[workbookID] = allowed
	return allowed
}

// ListWorkbookMembers returns all active WorkbookMember rows for a workbook.
func (s *service) ListWorkbookMembers(
	ctx context.Context,
	workbookID, workspaceID, actorUserID string,
	actorWorkspaceRole models.WorkspaceRole,
) ([]models.WorkbookMember, error) {
	role, err := s.GetEffectiveWorkbookRole(ctx, workbookID, workspaceID, actorUserID, actorWorkspaceRole)
	if err != nil {
		return nil, err
	}
	if !models.HasWorkspaceRoleOrAbove(role, models.WorkspaceRoleViewer) {
		return nil, errors.NewForbiddenError("You do not have permission to view workbook members", nil)
	}
	return s.repo.ListWorkbookMembers(ctx, workbookID, workspaceID)
}

func (s *service) checkWorkbookMemberManagePermission(
	actorEffectiveRole, actorWorkspaceRole, targetRole models.WorkspaceRole,
) error {
	if !models.HasWorkspaceRoleOrAbove(actorEffectiveRole, models.WorkspaceRoleAdmin) {
		return errors.NewForbiddenError("Admin or owner role on the workbook is required", nil)
	}
	// Only workspace OWNER/ADMIN or workbook OWNER can assign/modify/remove OWNER or ADMIN roles.
	if targetRole == models.WorkspaceRoleOwner || targetRole == models.WorkspaceRoleAdmin {
		isWSPrivilege := actorWorkspaceRole == models.WorkspaceRoleOwner || actorWorkspaceRole == models.WorkspaceRoleAdmin
		if !isWSPrivilege && actorEffectiveRole != models.WorkspaceRoleOwner {
			return errors.NewForbiddenError("Only a workbook or workspace owner can manage OWNER or ADMIN roles", nil)
		}
	}
	return nil
}

// UpsertWorkbookMember adds or updates a WorkbookMember, verifying workspace membership and role hierarchy.
func (s *service) UpsertWorkbookMember(
	ctx context.Context,
	workbookID, workspaceID, actorUserID string,
	actorWorkspaceRole models.WorkspaceRole,
	req *requests.UpsertWorkbookMemberRequest,
) (*models.WorkbookMember, error) {
	actorRole, err := s.GetEffectiveWorkbookRole(ctx, workbookID, workspaceID, actorUserID, actorWorkspaceRole)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkbookMemberManagePermission(actorRole, actorWorkspaceRole, req.Role); err != nil {
		return nil, err
	}

	wsMember, err := s.repo.GetWorkspaceMember(ctx, workspaceID, req.UserID)
	if err != nil || wsMember == nil {
		return nil, errors.NewForbiddenError("Target user must be a member of this workspace", nil)
	}

	if existing, err := s.repo.GetWorkbookMember(ctx, workbookID, req.UserID); err == nil && existing != nil {
		if err := s.checkWorkbookMemberManagePermission(actorRole, actorWorkspaceRole, existing.Role); err != nil {
			return nil, err
		}
	}

	member := &models.WorkbookMember{
		ID:              uuid.Must(uuid.NewV7()).String(),
		WorkbookID:      workbookID,
		WorkspaceID:     workspaceID,
		UserID:          req.UserID,
		Role:            req.Role,
		CreatedByUserID: nullableUserIDPtr(actorUserID),
	}
	if err := s.repo.UpsertWorkbookMember(ctx, member); err != nil {
		return nil, fmt.Errorf("failed to save workbook member: %w", err)
	}
	return member, nil
}

// UpdateWorkbookMemberRole updates an existing WorkbookMember's role, returning 404 if not found.
func (s *service) UpdateWorkbookMemberRole(
	ctx context.Context,
	workbookID, workspaceID, actorUserID string,
	actorWorkspaceRole models.WorkspaceRole,
	targetUserID string,
	req *requests.UpdateWorkbookMemberRoleRequest,
) (*models.WorkbookMember, error) {
	actorRole, err := s.GetEffectiveWorkbookRole(ctx, workbookID, workspaceID, actorUserID, actorWorkspaceRole)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkbookMemberManagePermission(actorRole, actorWorkspaceRole, req.Role); err != nil {
		return nil, err
	}

	existing, err := s.repo.GetWorkbookMember(ctx, workbookID, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("failed to check workbook member: %w", err)
	}
	if existing == nil {
		return nil, errors.NewNotFoundError("Workbook member not found")
	}
	if err := s.checkWorkbookMemberManagePermission(actorRole, actorWorkspaceRole, existing.Role); err != nil {
		return nil, err
	}

	existing.Role = req.Role
	if err := s.repo.UpsertWorkbookMember(ctx, existing); err != nil {
		return nil, fmt.Errorf("failed to update workbook member role: %w", err)
	}
	return existing, nil
}

// DeleteWorkbookMember removes a user's explicit WorkbookMember assignment, preventing removal of the last member.
func (s *service) DeleteWorkbookMember(
	ctx context.Context,
	workbookID, workspaceID, actorUserID string,
	actorWorkspaceRole models.WorkspaceRole,
	targetUserID string,
) error {
	actorRole, err := s.GetEffectiveWorkbookRole(ctx, workbookID, workspaceID, actorUserID, actorWorkspaceRole)
	if err != nil {
		return err
	}
	if !models.HasWorkspaceRoleOrAbove(actorRole, models.WorkspaceRoleAdmin) {
		return errors.NewForbiddenError("Admin or owner role on the workbook is required", nil)
	}

	existing, err := s.repo.GetWorkbookMember(ctx, workbookID, targetUserID)
	if err != nil {
		return fmt.Errorf("failed to check workbook member: %w", err)
	}
	if existing == nil {
		return errors.NewNotFoundError("Workbook member not found")
	}
	if err := s.checkWorkbookMemberManagePermission(actorRole, actorWorkspaceRole, existing.Role); err != nil {
		return err
	}

	return s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		if _, err := s.repo.LockWorkbookForUpdate(txCtx, workbookID, workspaceID); err != nil {
			if stderrors.Is(err, gorm.ErrRecordNotFound) {
				return errors.NewNotFoundError("Workbook not found")
			}
			return fmt.Errorf("failed to lock workbook: %w", err)
		}

		count, err := s.repo.CountWorkbookMembers(txCtx, workbookID)
		if err != nil {
			return fmt.Errorf("failed to count workbook members: %w", err)
		}
		if count <= 1 {
			return errors.NewValidationError("Cannot remove the last member of a restricted workbook", nil)
		}

		if err := s.repo.DeleteWorkbookMember(txCtx, workbookID, workspaceID, targetUserID); err != nil {
			if stderrors.Is(err, gorm.ErrRecordNotFound) {
				return errors.NewNotFoundError("Workbook member not found")
			}
			return err
		}
		return nil
	})
}

// CloneWorkbook clones a workbook (and its tables, columns, waterfall groups, and views) into targetWorkspaceID.
// When cloning across workspaces, all credentials, secrets, and cross-workspace references are stripped.
func (s *service) CloneWorkbook(
	ctx context.Context,
	workbookID, sourceWorkspaceID, userID string,
	actorWorkspaceRole models.WorkspaceRole,
	req *requests.CloneWorkbookRequest,
) (*responses.WorkbookResponse, error) {
	effectiveRole, err := s.GetEffectiveWorkbookRole(ctx, workbookID, sourceWorkspaceID, userID, actorWorkspaceRole)
	if err != nil {
		return nil, err
	}
	if !models.HasWorkspaceRoleOrAbove(effectiveRole, models.WorkspaceRoleEditor) {
		return nil, errors.NewForbiddenError("Editor role or above on the source workbook is required to clone", nil)
	}

	if err := s.validateTargetWorkspaceAccess(ctx, req.TargetWorkspaceID, userID, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	srcWB, err := s.repo.GetWorkbookWithTables(ctx, workbookID, sourceWorkspaceID)
	if err != nil || srcWB == nil {
		return nil, errors.NewNotFoundError("Workbook not found")
	}

	if err := s.CheckWorkbookQuota(ctx, req.TargetWorkspaceID); err != nil {
		return nil, err
	}
	if len(srcWB.Tables) > 0 {
		if err := s.checkTableCapacity(ctx, req.TargetWorkspaceID, len(srcWB.Tables)); err != nil {
			return nil, err
		}
	}

	stripSecrets := req.TargetWorkspaceID != sourceWorkspaceID
	return s.executeWorkbookClone(ctx, srcWB, sourceWorkspaceID, req.TargetWorkspaceID, userID, req.Name, stripSecrets, nil, "", false)
}

// HandoverWorkbook transfers a copy of an agency workbook to a different client workspace,
// stripping all agency secrets/credentials and atomically assigning a client owner if requested.
func (s *service) HandoverWorkbook(
	ctx context.Context,
	workbookID, sourceWorkspaceID, actorUserID string,
	actorWorkspaceRole models.WorkspaceRole,
	req *requests.HandoverWorkbookRequest,
) (*responses.WorkbookResponse, error) {
	if req.TargetWorkspaceID == sourceWorkspaceID {
		return nil, errors.NewValidationError("Target workspace must be different from source workspace for handover", nil)
	}

	effectiveRole, err := s.GetEffectiveWorkbookRole(ctx, workbookID, sourceWorkspaceID, actorUserID, actorWorkspaceRole)
	if err != nil {
		return nil, err
	}
	if !models.HasWorkspaceRoleOrAbove(effectiveRole, models.WorkspaceRoleAdmin) {
		return nil, errors.NewForbiddenError("Admin or owner role on the source workbook is required for handover", nil)
	}

	if err := s.validateTargetWorkspaceAccess(ctx, req.TargetWorkspaceID, actorUserID, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	if req.NewOwnerUserID != "" {
		ownerMember, _, err := s.repo.GetWorkspaceMemberWithWorkspace(ctx, req.TargetWorkspaceID, req.NewOwnerUserID)
		if err != nil || ownerMember == nil {
			return nil, errors.NewForbiddenError("New owner must be an active member of the target workspace", nil)
		}
	}

	srcWB, err := s.repo.GetWorkbookWithTables(ctx, workbookID, sourceWorkspaceID)
	if err != nil || srcWB == nil {
		return nil, errors.NewNotFoundError("Workbook not found")
	}

	if err := s.CheckWorkbookQuota(ctx, req.TargetWorkspaceID); err != nil {
		return nil, err
	}
	if len(srcWB.Tables) > 0 {
		if err := s.checkTableCapacity(ctx, req.TargetWorkspaceID, len(srcWB.Tables)); err != nil {
			return nil, err
		}
	}

	extraSettings := map[string]interface{}{
		"handedOverFromWorkspaceId": sourceWorkspaceID,
		"handedOverByUserId":        actorUserID,
		"handedOverAt":              time.Now().UTC().Format(time.RFC3339),
	}

	return s.executeWorkbookClone(ctx, srcWB, sourceWorkspaceID, req.TargetWorkspaceID, actorUserID, req.Name, true, extraSettings, req.NewOwnerUserID, req.ArchiveSource)
}

func (s *service) validateTargetWorkspaceAccess(
	ctx context.Context,
	targetWorkspaceID, userID string,
	minRole models.WorkspaceRole,
) error {
	member, _, err := s.repo.GetWorkspaceMemberWithWorkspace(ctx, targetWorkspaceID, userID)
	if err != nil || member == nil || !models.HasWorkspaceRoleOrAbove(member.Role, minRole) {
		return errors.NewForbiddenError("You do not have permission to clone into the target workspace", nil)
	}
	ws, err := s.repo.GetWorkspaceByID(ctx, targetWorkspaceID)
	if err != nil || ws == nil || !ws.IsActive {
		return errors.NewForbiddenError("Target workspace is unavailable", nil)
	}
	if ws.IsReadOnly {
		return errors.NewForbiddenError("Target workspace is read-only", nil)
	}
	return nil
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}

func (s *service) executeWorkbookClone(
	ctx context.Context,
	srcWB *models.Workbook,
	sourceWorkspaceID, targetWorkspaceID, userID, requestedName string,
	stripSecrets bool,
	extraSettings map[string]interface{},
	handoverOwnerUserID string,
	archiveSource bool,
) (*responses.WorkbookResponse, error) {
	cloneName := strings.TrimSpace(requestedName)
	if cloneName == "" {
		cloneName = truncateCopyName(srcWB.Name, " (Copy)")
	}
	cloneName = truncateRunes(cloneName, 240)

	wbSettings := cloneJSONB(srcWB.Settings)
	if stripSecrets {
		wbSettings = stripSecretsFromJSONB(wbSettings, nil)
	}
	for k, v := range extraSettings {
		wbSettings[k] = v
	}

	var newWB *models.Workbook
	var clonedTables []responses.TableResponse
	var cancelled []string

	err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		uniqueName := s.repo.GenerateUniqueWorkbookName(txCtx, targetWorkspaceID, cloneName)
		if uniqueName != "" {
			cloneName = uniqueName
		}

		userPtr := nullableUserIDPtr(userID)
		newWB = &models.Workbook{
			ID:              uuid.Must(uuid.NewV7()).String(),
			WorkspaceID:     targetWorkspaceID,
			Name:            cloneName,
			Description:     srcWB.Description,
			Settings:        wbSettings,
			IsActive:        true,
			CreatedByUserID: userPtr,
			UpdatedByUserID: userPtr,
		}
		if err := s.repo.CreateWorkbook(txCtx, newWB); err != nil {
			return fmt.Errorf("failed to create cloned workbook: %w", err)
		}

		// Pre-fetch all tables' columns and pre-assign all table/column IDs so cross-table
		// references (e.g. write_to_table.dedupKeyColumnId, columnMappings, LOOKUP) remap cleanly.
		tableIDMap := make(map[string]string, len(srcWB.Tables))
		clonedTableIDSet := make(map[string]struct{}, len(srcWB.Tables))
		colsByTable := make(map[string][]models.TableColumn, len(srcWB.Tables))
		allColIDMap := make(map[string]string)
		for i := range srcWB.Tables {
			srcTbl := &srcWB.Tables[i]
			newTID := uuid.Must(uuid.NewV7()).String()
			tableIDMap[srcTbl.ID] = newTID
			clonedTableIDSet[newTID] = struct{}{}

			cols, err := s.repo.GetAllTableColumns(txCtx, srcTbl.ID, sourceWorkspaceID, nil)
			if err != nil {
				return fmt.Errorf("failed to load columns for table %s: %w", srcTbl.ID, err)
			}
			colsByTable[srcTbl.ID] = cols
			for _, c := range cols {
				allColIDMap[c.ID] = uuid.Must(uuid.NewV7()).String()
			}
		}

		replacerPairs := make([]string, 0, (len(allColIDMap)+len(tableIDMap))*2)
		for oldCID, newCID := range allColIDMap {
			replacerPairs = append(replacerPairs, oldCID, newCID)
		}
		for oldTID, newTID := range tableIDMap {
			replacerPairs = append(replacerPairs, oldTID, newTID)
		}
		allReplacer := strings.NewReplacer(replacerPairs...)

		for i := range srcWB.Tables {
			srcTbl := &srcWB.Tables[i]
			newTableID := tableIDMap[srcTbl.ID]
			cols := colsByTable[srcTbl.ID]

			tblSettings := cloneJSONB(srcTbl.Settings)
			if stripSecrets {
				tblSettings = stripSecretsFromJSONB(tblSettings, clonedTableIDSet)
			}

			newTbl := &models.TableInstance{
				ID:                 newTableID,
				WorkspaceID:        targetWorkspaceID,
				WorkbookID:         &newWB.ID,
				WorkbookOrder:      srcTbl.WorkbookOrder,
				Name:               srcTbl.Name,
				Description:        srcTbl.Description,
				TemplateID:         srcTbl.TemplateID,
				CreditCostEstimate: srcTbl.CreditCostEstimate,
				DefaultRowLimit:    srcTbl.DefaultRowLimit,
				MaxRowLimit:        srcTbl.MaxRowLimit,
				GraphStructure:     remapJSONBWithReplacer(srcTbl.GraphStructure, allReplacer),
				ColumnMapping:      remapJSONBWithReplacer(srcTbl.ColumnMapping, allReplacer),
				Views:              remapViews(srcTbl.Views, allColIDMap),
				Settings:           tblSettings,
				IsActive:           true,
				CreatedByUserID:    userPtr,
				UpdatedByUserID:    userPtr,
			}
			if err := s.createTableRecord(txCtx, newTbl); err != nil {
				return fmt.Errorf("failed to clone table %s: %w", srcTbl.Name, err)
			}

			// Clone waterfall groups referenced by columns so WaterfallGroupID references remain valid.
			wfGroupMap := make(map[string]string)
			seenWF := make(map[string]struct{})
			for idx := range cols {
				if cols[idx].WaterfallGroupID == nil || *cols[idx].WaterfallGroupID == "" {
					continue
				}
				oldGroupID := *cols[idx].WaterfallGroupID
				if _, ok := seenWF[oldGroupID]; ok {
					continue
				}
				seenWF[oldGroupID] = struct{}{}
				srcWF, err := s.repo.GetWaterfallGroupByID(txCtx, oldGroupID)
				if err != nil || srcWF == nil {
					continue
				}
				newGroupID := uuid.Must(uuid.NewV7()).String()
				newWF := cloneWaterfallGroup(srcWF, newGroupID, newTbl.ID, allColIDMap, allReplacer)
				if err := s.repo.CreateWaterfallGroup(txCtx, newWF); err != nil {
					return fmt.Errorf("failed to clone waterfall group %s: %w", srcWF.Name, err)
				}
				if !srcWF.StopOnFirstSuccess {
					if err := s.repo.UpdateWaterfallGroup(txCtx, newGroupID, map[string]interface{}{"stopOnFirstSuccess": false}); err != nil {
						return fmt.Errorf("failed to clone waterfall group %s: %w", srcWF.Name, err)
					}
				}
				wfGroupMap[srcWF.ID] = newGroupID
			}

			// Insert parents before children so TableColumn_parentColumnId_fkey is always satisfied.
			orderedCols := topologicalSortColumns(cols)
			for idx := range orderedCols {
				c := &orderedCols[idx]
				dsCfg := cloneAndRemapConfig(c.DatasourceConfig, allColIDMap, allReplacer)
				procCfg, err := s.cloneAndRemapProcessorConfig(c.ProcessorConfig, allColIDMap, allReplacer)
				if err != nil {
					if !stripSecrets {
						return fmt.Errorf("failed to remap processor config for column %s: %w", c.DisplayName, err)
					}
					procCfg = cloneAndRemapConfig(c.ProcessorConfig, allColIDMap, allReplacer)
				}
				derCfg := cloneAndRemapConfig(c.DerivedConfig, allColIDMap, allReplacer)
				outCfg := cloneAndRemapConfig(c.OutConfig, allColIDMap, allReplacer)
				valRules := cloneAndRemapConfig(c.ValidationRules, allColIDMap, allReplacer)

				if stripSecrets {
					dsCfg = stripSecretsFromValueWithAllowedTables(dsCfg, clonedTableIDSet)
					procCfg = stripSecretsFromValueWithAllowedTables(procCfg, clonedTableIDSet)
					derCfg = stripSecretsFromValueWithAllowedTables(derCfg, clonedTableIDSet)
					outCfg = stripWorkbookOutConfig(outCfg, clonedTableIDSet)
					valRules = stripSecretsFromValueWithAllowedTables(valRules, clonedTableIDSet)
				}

				var parentID *string
				if c.ParentColumnID != nil && *c.ParentColumnID != "" {
					if mapped, ok := allColIDMap[*c.ParentColumnID]; ok {
						parentID = &mapped
					}
				}
				var wfGroupID *string
				if c.WaterfallGroupID != nil && *c.WaterfallGroupID != "" {
					if mapped, ok := wfGroupMap[*c.WaterfallGroupID]; ok {
						wfGroupID = &mapped
					}
				}
				var accountID *string
				if !stripSecrets {
					accountID = c.AccountID
				}

				newCol := &models.TableColumn{
					ID:                allColIDMap[c.ID],
					TableInstanceID:   newTbl.ID,
					ColumnName:        c.ColumnName,
					DisplayName:       c.DisplayName,
					ColumnType:        c.ColumnType,
					DataType:          c.DataType,
					DataSemanticType:  c.DataSemanticType,
					SkipFormatting:    c.SkipFormatting,
					ColumnOrder:       c.ColumnOrder,
					IsVisible:         c.IsVisible,
					IsRequired:        c.IsRequired,
					IsHiddenByDefault: c.IsHiddenByDefault,
					ParentColumnID:    parentID,
					WaterfallGroupID:  wfGroupID,
					ActionID:          c.ActionID,
					AutoUpdate:        c.AutoUpdate,
					AccountID:         accountID,
					DatasourceConfig:  dsCfg,
					ProcessorConfig:   procCfg,
					DerivedConfig:     derCfg,
					OutConfig:         outCfg,
					ValidationRules:   valRules,
				}
				if err := s.repo.CreateTableColumn(txCtx, newCol); err != nil {
					return fmt.Errorf("failed to clone column %s: %w", c.DisplayName, err)
				}
				if !c.IsVisible {
					if err := s.repo.UpdateTableColumn(txCtx, newCol.ID, map[string]interface{}{"isVisible": false}); err != nil {
						return fmt.Errorf("failed to preserve column visibility %s: %w", c.DisplayName, err)
					}
				}
			}

			clonedTables = append(clonedTables, responses.TableResponse{
				ID:       newTbl.ID,
				Name:     newTbl.Name,
				IsActive: newTbl.IsActive,
			})
		}

		if handoverOwnerUserID != "" {
			ownerEntry := &models.WorkbookMember{
				ID:              uuid.Must(uuid.NewV7()).String(),
				WorkbookID:      newWB.ID,
				WorkspaceID:     targetWorkspaceID,
				UserID:          handoverOwnerUserID,
				Role:            models.WorkspaceRoleOwner,
				CreatedByUserID: userPtr,
			}
			if err := s.repo.UpsertWorkbookMember(txCtx, ownerEntry); err != nil {
				return fmt.Errorf("failed to assign handover owner: %w", err)
			}
		}

		if archiveSource {
			var deleteErr error
			cancelled, deleteErr = s.repo.DeleteWorkbook(txCtx, srcWB.ID, sourceWorkspaceID)
			if deleteErr != nil {
				return fmt.Errorf("failed to archive source workbook: %w", deleteErr)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	s.publishJobCancellations(ctx, cancelled)
	// Webhook cleanup runs after commit: the repo deletes and Redis cache invalidation are not
	// transaction-aware, so inside the tx a rollback would leave the source webhooks gone.
	// Archived tables already reject incoming rows, so this window is safe.
	if archiveSource {
		for i := range srcWB.Tables {
			if err := s.deleteTableWebhooks(ctx, sourceWorkspaceID, srcWB.Tables[i].ID); err != nil {
				s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"workbook_id": srcWB.ID, "table_id": srcWB.Tables[i].ID}).Error("Failed to delete archived table webhooks")
			}
		}
	}

	return s.buildWorkbookResponse(newWB, len(clonedTables), clonedTables), nil
}

// sensitiveConfigKeys are stripped whenever a workbook is cloned or handed over across workspaces.
var sensitiveConfigKeys = map[string]struct{}{
	"ACCESSTOKEN":   {},
	"ACCOUNTID":     {},
	"APIKEY":        {},
	"APIKEYNAME":    {},
	"AUTHORIZATION": {},
	"BEARERTOKEN":   {},
	"CLIENTSECRET":  {},
	"CONNECTIONID":  {},
	"COOKIE":        {},
	"CREDENTIALID":  {},
	"CREDENTIALS":   {},
	"CURLCOMMAND":   {},
	"FUNCTIONID":    {},
	"HMACKEYNAME":   {},
	"OAUTHTOKEN":    {},
	"PASSWORD":      {},
	"PRIVATEKEY":    {},
	"PROMPTID":      {},
	"REFRESHTOKEN":  {},
	"SECRET":        {},
	"SECRETS":       {},
	"SIGNINGSECRET": {},
	"SSMPATH":       {},
	"TOKEN":         {},
	"WEBHOOKID":     {},
	"WEBHOOKSECRET": {},
}

func foldWorkbookConfigKey(key string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, columncfg.Fold(key))
}

func stripWorkbookOutConfig(value any, allowedTableIDs map[string]struct{}) any {
	cleaned := stripSecretsFromValueWithAllowedTables(value, allowedTableIDs)
	cfg, ok := cleaned.(models.JSONB)
	if !ok {
		return cleaned
	}
	disable := func(webhook map[string]any) {
		for key := range webhook {
			switch foldWorkbookConfigKey(key) {
			case "URL", "EXAMPLEPAYLOAD", "WEBHOOKID", "ISACTIVE":
				delete(webhook, key)
			}
		}
		webhook["isActive"] = false
	}
	for key := range toConfigMap(value) {
		if foldWorkbookConfigKey(key) == "WEBHOOKID" {
			disable(cfg)
			break
		}
	}
	for key, value := range cfg {
		switch foldWorkbookConfigKey(key) {
		case "TYPE":
			kind, _ := value.(string)
			if folded := foldWorkbookConfigKey(kind); folded == "OUTGOING" || folded == "WEBHOOK" {
				disable(cfg)
			}
		case "WEBHOOK", "OUTCONFIGWEBHOOK":
			if webhook, ok := value.(map[string]any); ok {
				disable(webhook)
			}
		}
	}
	return cfg
}

func stripSecretsFromJSONB(in models.JSONB, allowedTableIDs map[string]struct{}) models.JSONB {
	if in == nil {
		return models.JSONB{}
	}
	cleaned := stripSecretsFromMap(map[string]interface{}(in), allowedTableIDs)
	return models.JSONB(cleaned)
}

func stripSecretsFromValueWithAllowedTables(v interface{}, allowedTableIDs map[string]struct{}) interface{} {
	res := stripSecretsFromValue(v, allowedTableIDs)
	if m, ok := res.(map[string]interface{}); ok {
		return models.JSONB(m)
	}
	return res
}

func stripSecretsFromMap(m map[string]interface{}, allowedTableIDs map[string]struct{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		key := foldWorkbookConfigKey(k)
		if _, isSensitive := sensitiveConfigKeys[key]; isSensitive {
			continue
		}
		if key == "TARGETTABLEID" || key == "TABLEINSTANCEID" {
			id, ok := v.(string)
			if _, allowed := allowedTableIDs[id]; !ok || !allowed {
				continue
			}
		}
		if key == "HEADERS" || key == "QUERYPARAMS" {
			if entries, ok := v.(map[string]any); ok {
				cleaned := make(map[string]any)
				for name, value := range entries {
					if _, sensitive := sensitiveConfigKeys[foldWorkbookConfigKey(name)]; sensitive {
						continue
					}
					if text, ok := value.(string); ok && !utils.IsEncrypted(text) &&
						(responses.IsPureHeaderPlaceholder(text) || (key == "HEADERS" && text == "")) {
						cleaned[name] = text
					}
				}
				out[k] = cleaned
				continue
			}
			// A malformed parameter list cannot safely preserve templated entries.
			continue
		}
		if rawStr, ok := v.(string); ok && utils.IsEncrypted(rawStr) {
			continue
		}
		out[k] = stripSecretsFromValue(v, allowedTableIDs)
	}
	return out
}

func stripSecretsFromValue(v interface{}, allowedTableIDs map[string]struct{}) interface{} {
	switch typed := v.(type) {
	case map[string]interface{}:
		return stripSecretsFromMap(typed, allowedTableIDs)
	case models.JSONB:
		return stripSecretsFromMap(map[string]interface{}(typed), allowedTableIDs)
	case []interface{}:
		res := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok && utils.IsEncrypted(s) {
				continue
			}
			res = append(res, stripSecretsFromValue(item, allowedTableIDs))
		}
		return res
	case []string:
		res := make([]string, 0, len(typed))
		for _, item := range typed {
			if !utils.IsEncrypted(item) {
				res = append(res, item)
			}
		}
		return res
	case string:
		if utils.IsEncrypted(typed) {
			return ""
		}
		return typed
	default:
		return v
	}
}

func cloneJSONB(in interface{}) models.JSONB {
	if in == nil {
		return models.JSONB{}
	}
	raw, err := json.Marshal(in)
	if err != nil || string(raw) == "null" {
		return models.JSONB{}
	}
	var out models.JSONB
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return models.JSONB{}
	}
	return out
}

func remapJSONBWithReplacer(in models.JSONB, replacer *strings.Replacer) models.JSONB {
	if len(in) == 0 {
		return models.JSONB{}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return cloneJSONB(in)
	}
	remapped := replacer.Replace(string(raw))
	var out models.JSONB
	if err := json.Unmarshal([]byte(remapped), &out); err != nil || out == nil {
		return cloneJSONB(in)
	}
	return out
}

func remapViews(views models.TableViewList, colIDMap map[string]string) models.TableViewList {
	if len(views) == 0 {
		return views
	}
	raw, err := json.Marshal(views)
	if err != nil {
		return views
	}
	pairs := make([]string, 0, len(colIDMap)*2)
	for oldID, newID := range colIDMap {
		pairs = append(pairs, oldID, newID)
	}
	remapped := strings.NewReplacer(pairs...).Replace(string(raw))
	var out models.TableViewList
	if err := json.Unmarshal([]byte(remapped), &out); err != nil {
		return views
	}
	return out
}
