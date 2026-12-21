package services

import (
	"context"
	"errors"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// nopRepo is a test helper that satisfies data.RepositoryManager with zero-value returns.
// Embed it in a test mock struct and override only the methods your test needs.
type nopRepo struct {
	deleteTableFn        func(ctx context.Context, id, wsID string, hard bool) error
	getAllTableColumnsFn func(ctx context.Context, tableID, wsID string, filters *data.ColumnFilters) ([]models.TableColumn, error)
	withTransactionFn    func(ctx context.Context, fn func(context.Context) error) error
	countTableRowsFn     func(ctx context.Context, tableID string) (int, error)
}

func (r *nopRepo) WithTableLock(ctx context.Context, tableID string, wait, _ time.Duration, _ data.TableLockSlot, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *nopRepo) WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	if r.withTransactionFn != nil {
		return r.withTransactionFn(ctx, fn)
	}
	return fn(ctx)
}

func (r *nopRepo) Ping(ctx context.Context) error {
	return nil
}

func (r *nopRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	return nil, nil
}

func (r *nopRepo) SetUserPassword(ctx context.Context, userID string, hash string) error {
	return nil
}
func (r *nopRepo) UpdateUserEmail(ctx context.Context, userID string, email string, verifiedAt *time.Time) error {
	return nil
}
func (r *nopRepo) UpdateUserEmailFromClerk(context.Context, string, string, time.Time, time.Time) error {
	return nil
}
func (r *nopRepo) SetUserEmailFree(context.Context, string, string, bool) error {
	return nil
}
func (r *nopRepo) MarkUserEmailVerified(ctx context.Context, userID string, at time.Time) error {
	return nil
}
func (r *nopRepo) GetUserByIDWithWorkspaces(ctx context.Context, id string) (*models.User, error) {
	return nil, nil
}

func (r *nopRepo) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	return nil, nil
}

func (r *nopRepo) GetUserByClerkID(ctx context.Context, clerkUserID string) (*models.User, error) {
	return nil, nil
}

func (r *nopRepo) CreateUser(ctx context.Context, user *models.User) error {
	return nil
}

func (r *nopRepo) UpdateUser(ctx context.Context, userID string, firstName string, lastName string, isOnboarded bool, onboardingAnswers map[string]interface{}) error {
	return nil
}

func (r *nopRepo) UpdateUserLastLogin(ctx context.Context, clerkUserID string) error {
	return nil
}

func (r *nopRepo) UpdateUserByClerkID(ctx context.Context, clerkUserID string, firstName string, lastName string) error {
	return nil
}

func (r *nopRepo) ApplyClerkBan(ctx context.Context, clerkUserID string, banned bool, eventAt time.Time) error {
	return nil
}

func (r *nopRepo) GetPendingInvitesByEmail(ctx context.Context, email string) ([]models.WorkspaceInvite, error) {
	return nil, nil
}

func (r *nopRepo) GetOrganizationsByUserID(ctx context.Context, userID string) ([]models.Organization, error) {
	return nil, nil
}

func (r *nopRepo) SoftDeleteUser(ctx context.Context, userID string, deletedEmail string) error {
	return nil
}

func (r *nopRepo) AdminListUsers(ctx context.Context, search string, page int, limit int) ([]models.User, int64, error) {
	return nil, 0, nil
}

func (r *nopRepo) AdminListWorkspaces(ctx context.Context, search string, page int, limit int) ([]models.Workspace, int64, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error) {
	return nil, nil
}

func (r *nopRepo) GetOrganizationBySlug(ctx context.Context, slug string) (*models.Organization, error) {
	return nil, nil
}

func (r *nopRepo) GetOrganizationByUserID(ctx context.Context, userID string) (*models.Organization, error) {
	return nil, nil
}

func (r *nopRepo) CreateOrganization(ctx context.Context, org *models.Organization) error {
	return nil
}

func (r *nopRepo) GetOrganizationByIDForUpdate(ctx context.Context, id string) (*models.Organization, error) {
	return &models.Organization{ID: id}, nil
}

func (r *nopRepo) GetWorkspaceIDsWithFreeSeat(ctx context.Context, workspaceIDs []string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) GetRemovedWorkspaceIDs(ctx context.Context, userID string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) UpdateOrganization(ctx context.Context, id string, updates map[string]interface{}) (*models.Organization, error) {
	return nil, nil
}

func (r *nopRepo) GetOrganizationAdminMembers(ctx context.Context, orgID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) GetOrganizationAnyMembers(ctx context.Context, orgID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]interface{}, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	return nil, nil
}

func (r *nopRepo) CreateWorkspace(ctx context.Context, workspace *models.Workspace) error {
	return nil
}

func (r *nopRepo) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceFields(ctx context.Context, workspaceID string, fields ...string) (*models.Workspace, error) {
	return nil, nil
}

func (r *nopRepo) WorkspaceSlugExists(ctx context.Context, slug string) (bool, error) {
	return false, nil
}

func (r *nopRepo) GetWorkspaceByNameAndOrgID(ctx context.Context, name string, orgID string) (*models.Workspace, error) {
	return nil, nil
}

func (r *nopRepo) UpdateWorkspace(ctx context.Context, workspaceID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) DeleteWorkspace(ctx context.Context, workspaceID string) error {
	return nil
}

func (r *nopRepo) SoftDeleteWorkspace(ctx context.Context, workspaceID string) error {
	return nil
}

func (r *nopRepo) GetWorkspaceTableCount(ctx context.Context, workspaceID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) GetWorkspaceTablesWithPagination(ctx context.Context, workspaceID string, page int, limit int, search string, workbookID string, sortBy string, sortOrder string) ([]models.TableInstance, int, map[string]map[string]int, error) {
	return nil, 0, nil, nil
}

func (r *nopRepo) DeleteTableColumn(ctx context.Context, tableID string, columnID string) error {
	return nil
}

func (r *nopRepo) GetAllWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	return nil, nil
}

func (r *nopRepo) CreateWorkspaceMember(ctx context.Context, member *models.WorkspaceMember) error {
	return nil
}

func (r *nopRepo) GetWorkspaceMember(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceMemberWithUser(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceMemberRolesByWorkspaceIDs(ctx context.Context, userID string, workspaceIDs []string) (map[string]models.WorkspaceRole, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceMemberWithWorkspace(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, string, error) {
	return nil, "", nil
}

func (r *nopRepo) GetWorkspaceMemberByEmail(ctx context.Context, workspaceID string, email string) (*models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceMembers(ctx context.Context, workspaceID string, page, limit int, search string) ([]models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) CountWorkspaceMembers(ctx context.Context, workspaceID string, search string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) UpdateWorkspaceMemberRole(ctx context.Context, workspaceID string, userID string, role models.WorkspaceRole) error {
	return nil
}

func (r *nopRepo) DeleteWorkspaceMember(ctx context.Context, workspaceID string, userID string) error {
	return nil
}

func (r *nopRepo) GetWorkspaceAdminMembers(ctx context.Context, workspaceID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceAnyMembers(ctx context.Context, workspaceID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	return nil, nil
}

func (r *nopRepo) SoftDeleteWorkspaceMembersByUserID(ctx context.Context, userID string) error {
	return nil
}

func (r *nopRepo) CreateWorkspaceInvite(ctx context.Context, invite *models.WorkspaceInvite) error {
	return nil
}

func (r *nopRepo) GetWorkspaceInviteByID(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceInvites(ctx context.Context, workspaceID string) ([]models.WorkspaceInvite, error) {
	return nil, nil
}

func (r *nopRepo) CountActiveWorkspaceInvites(ctx context.Context, workspaceID string) (int, error) {
	return 0, nil
}

func (r *nopRepo) GetPendingInvitesByEmailAndWorkspaceWithLock(ctx context.Context, workspaceID string, email string) ([]models.WorkspaceInvite, error) {
	return nil, nil
}

func (r *nopRepo) UpdateWorkspaceInvite(ctx context.Context, inviteID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) AcceptWorkspaceInvite(ctx context.Context, inviteID string) error {
	return nil
}

func (r *nopRepo) GetWorkspaceInviteByIDIncludingDeleted(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceInviteByAcceptanceTokenHash(ctx context.Context, hash string) (*models.WorkspaceInvite, error) {
	return nil, errors.New("invite not found")
}

func (r *nopRepo) SetWorkspaceInviteAcceptanceTokenHash(ctx context.Context, inviteID, hash string) error {
	return nil
}

func (r *nopRepo) RestoreDeclinedWorkspaceInvite(ctx context.Context, inviteID string) error {
	return nil
}

func (r *nopRepo) GetWorkspaceMemberCounts(ctx context.Context, workspaceIDs []string) (map[string]int, error) {
	return map[string]int{}, nil
}

func (r *nopRepo) DeclineWorkspaceInvite(ctx context.Context, inviteID string) error {
	return nil
}

func (r *nopRepo) CancelWorkspaceInvite(ctx context.Context, inviteID string) error {
	return nil
}

func (r *nopRepo) SoftDeleteWorkspaceInvitesByInviterID(ctx context.Context, userID string) error {
	return nil
}

func (r *nopRepo) CreateTable(ctx context.Context, table *models.TableInstance) error {
	return nil
}

func (r *nopRepo) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return nil, nil
}

func (r *nopRepo) GetTableByIDWithColumns(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return nil, nil
}

func (r *nopRepo) UpdateTable(ctx context.Context, id string, workspaceID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) DeleteTable(ctx context.Context, id string, workspaceID string, hard bool) ([]string, error) {
	if r.deleteTableFn != nil {
		return nil, r.deleteTableFn(ctx, id, workspaceID, hard)
	}
	return nil, nil
}

func (r *nopRepo) RestoreTable(ctx context.Context, id string, workspaceID string) error {
	return nil
}

func (r *nopRepo) CreateTableRows(ctx context.Context, tableID string, userID string, count int) ([]models.TableRow, error) {
	return nil, nil
}

func (r *nopRepo) GetTableRows(ctx context.Context, tableID string, workspaceID string, page int, limit int) ([]models.TableRow, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetTableRowsKeyset(ctx context.Context, tableID string, workspaceID string, cursorCreatedAt *time.Time, cursorID string, limit int) ([]models.TableRow, bool, *time.Time, string, error) {
	return nil, false, nil, "", nil
}

func (r *nopRepo) CountTableRows(ctx context.Context, tableID string) (int, error) {
	if r.countTableRowsFn != nil {
		return r.countTableRowsFn(ctx, tableID)
	}
	return 0, nil
}

func (r *nopRepo) GetTableRowIDs(ctx context.Context, tableID string, workspaceID string, limit int) ([]string, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetRowsByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	return nil, nil
}

func (r *nopRepo) GetRowMetadataByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	return nil, nil
}

func (r *nopRepo) GetTableRowsByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string, page int, limit int) ([]models.TableRow, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetTableRowsSorted(ctx context.Context, tableID string, workspaceID string, sortColumnID string, sortOrder string, sortDataType string, page int, limit int) ([]models.TableRow, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetTableRowsSortedFiltered(ctx context.Context, tableID string, workspaceID string, rowIDs []string, sortColumnID string, sortOrder string, sortDataType string, page int, limit int) ([]models.TableRow, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) DeleteTableRows(ctx context.Context, rowIDs []string) (int, error) {
	return 0, nil
}

func (r *nopRepo) UpsertCell(ctx context.Context, cell *models.CellData) error {
	return nil
}

func (r *nopRepo) BulkUpsertCellData(ctx context.Context, cells []*models.CellData) error {
	return nil
}

func (r *nopRepo) UpsertCellVersioned(ctx context.Context, cell *models.CellData) (int, *models.CellData, error) {
	return 0, nil, nil
}

func (r *nopRepo) BulkUpsertCellsVersioned(ctx context.Context, cells []*models.CellData) (map[string]int, map[string]*models.CellData, error) {
	return map[string]int{}, map[string]*models.CellData{}, nil
}

func (r *nopRepo) SetCellManualOverride(ctx context.Context, rowID, columnID string, isManualOverride bool) (int, error) {
	return 1, nil
}

func (r *nopRepo) CreateCellHistory(ctx context.Context, entries []models.CellHistory) error {
	return nil
}

func (r *nopRepo) ListRowHistory(ctx context.Context, tableID, rowID string, page, limit int) ([]models.CellHistory, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) DeleteCellHistoryBefore(ctx context.Context, cutoff time.Time, batch int) (int64, error) {
	return 0, nil
}

func (r *nopRepo) GetCellByID(ctx context.Context, cellID string) (*models.CellData, error) {
	return nil, nil
}

func (r *nopRepo) GetCellsByRowID(ctx context.Context, rowID string) ([]models.CellData, error) {
	return nil, nil
}

func (r *nopRepo) GetCellsByColumnID(ctx context.Context, tableID string, columnID string) ([]models.CellData, error) {
	return nil, nil
}

func (r *nopRepo) GetCellsByColumnIDs(ctx context.Context, tableID string, workspaceID string, columnIDs []string) ([]models.CellData, error) {
	return nil, nil
}

func (r *nopRepo) GetCellsByColumnIDsAndRowIDs(ctx context.Context, tableID string, workspaceID string, columnIDs []string, rowIDs []string) ([]models.CellData, error) {
	return nil, nil
}

func (r *nopRepo) GetCellsByColumnAndRowIDs(ctx context.Context, tableID string, columnID string, rowIDs []string) ([]models.CellData, error) {
	return nil, nil
}

func (r *nopRepo) SearchTableCells(ctx context.Context, tableID string, workspaceID string, searchQuery string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) GetColumnByID(ctx context.Context, columnID string) (*models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) CreateTableColumn(ctx context.Context, column *models.TableColumn) error {
	return nil
}

func (r *nopRepo) UpdateTableColumn(ctx context.Context, columnID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) GetColumnByTableIDAndColumnID(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) GetColumnByTableIDAndDisplayName(ctx context.Context, tableID string, displayName string) (*models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) GetMaxColumnOrder(ctx context.Context, tableID string) (int, error) {
	return 0, nil
}

func (r *nopRepo) ReorderColumnsOnInsertByCount(ctx context.Context, tableID string, newColumnOrder int, count int) error {
	return nil
}

func (r *nopRepo) GetColumnsByParentColumnID(ctx context.Context, tableID string, parentColumnID string) ([]models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) GetColumnsByWaterfallGroupID(ctx context.Context, tableID string, waterfallGroupID string) ([]models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) GetAllTableColumns(ctx context.Context, tableID string, workspaceID string, filters *data.ColumnFilters) ([]models.TableColumn, error) {
	if r.getAllTableColumnsFn != nil {
		return r.getAllTableColumnsFn(ctx, tableID, workspaceID, filters)
	}
	return nil, nil
}

func (r *nopRepo) CountEnrichmentCacheHits(_ context.Context, _ string, _ string, _ []string) (int, error) {
	return 0, nil
}

func (r *nopRepo) GetTableColumnNameMetadata(ctx context.Context, tableID string, workspaceID string) ([]models.TableColumn, error) {
	if r.getAllTableColumnsFn != nil {
		return r.getAllTableColumnsFn(ctx, tableID, workspaceID, nil)
	}
	return nil, nil
}

func (r *nopRepo) BulkUpdateColumnVisibility(ctx context.Context, tableID string, columnIDs []string, isVisible bool) error {
	return nil
}

func (r *nopRepo) GetAllActionColumnsCount(ctx context.Context, tableID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) CreateWaterfallGroup(ctx context.Context, group *models.WaterfallGroup) error {
	return nil
}

func (r *nopRepo) GetWaterfallGroupByID(ctx context.Context, id string) (*models.WaterfallGroup, error) {
	return nil, nil
}

func (r *nopRepo) UpdateWaterfallGroup(ctx context.Context, id string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) DeleteWaterfallGroup(ctx context.Context, id string) error {
	return nil
}

func (r *nopRepo) CreateJobQueue(ctx context.Context, job *models.JobQueue) error {
	return nil
}

func (r *nopRepo) GetJobByID(ctx context.Context, jobID string) (*models.JobQueue, error) {
	return nil, nil
}

func (r *nopRepo) GetJobQueueByScheduledJobID(ctx context.Context, scheduledJobID string, page int, limit int) ([]models.JobQueue, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetJobsByTableInstanceID(ctx context.Context, tableInstanceID string, statuses []string) ([]models.JobQueue, error) {
	return nil, nil
}

func (r *nopRepo) BulkUpdateJobStatus(ctx context.Context, jobIDs []string, status string) error {
	return nil
}

func (r *nopRepo) GetAllTableRows(ctx context.Context, tableID string, workspaceID string) ([]models.TableRow, error) {
	return nil, nil
}

func (r *nopRepo) FilterRowIDsWithCells(ctx context.Context, rowIDs []string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) DeleteEmptyRowsForTable(ctx context.Context, tableInstanceID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) BulkCreateTableRowsRaw(ctx context.Context, rows []models.TableRow) error {
	return nil
}

func (r *nopRepo) GetUserOnboardingAnswers(ctx context.Context, userID string) ([]models.UserOnboardingAnswer, error) {
	return nil, nil
}

func (r *nopRepo) UpsertOnboardingAnswer(ctx context.Context, answer *models.UserOnboardingAnswer) error {
	return nil
}

func (r *nopRepo) GetActionsList(ctx context.Context, filters map[string]interface{}, limit int, skip int, sortBy string, sortOrder string, selectFields ...string) ([]models.ActionRegistry, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	return nil, nil
}

func (r *nopRepo) GetActionsByIDs(ctx context.Context, ids []string) ([]models.ActionRegistry, error) {
	return nil, nil
}

func (r *nopRepo) CreateAction(ctx context.Context, action *models.ActionRegistry) error {
	return nil
}

func (r *nopRepo) UpdateAction(ctx context.Context, id string, action *models.ActionRegistry) error {
	return nil
}

func (r *nopRepo) CountColumnsByNames(ctx context.Context, tableID string, columnNames []string) (int, error) {
	return 0, nil
}

func (r *nopRepo) CountColumnsByType(ctx context.Context, tableID string, columnType string) (int, error) {
	return 0, nil
}

func (r *nopRepo) GetTableWithColumnCount(ctx context.Context, tableID string, workspaceID string) (*models.TableInstance, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) TableExistsByNameInWorkbook(ctx context.Context, workbookID string, tableName string) (bool, error) {
	return false, nil
}

func (r *nopRepo) GenerateUniqueTableName(ctx context.Context, workspaceID string, workbookID *string, tableName string) string {
	return ""
}

func (r *nopRepo) CreateExportCSVJob(ctx context.Context, job *models.ExportCSVJob) error {
	return nil
}

func (r *nopRepo) GetExportCSVJobByID(ctx context.Context, exportID, workspaceID string) (*models.ExportCSVJob, error) {
	return nil, nil
}

func (r *nopRepo) UpdateExportCSVJob(ctx context.Context, exportID, workspaceID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) UpdateExportCSVJobProgress(ctx context.Context, exportID, workspaceID string, processedCount int) error {
	return nil
}

func (r *nopRepo) GetPackages(ctx context.Context, filters map[string]interface{}, limit int, skip int, sortBy string, sortOrder string, selectFields ...string) ([]models.ActionPackage, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) CreatePackage(ctx context.Context, pkg *models.ActionPackage) error {
	return nil
}

func (r *nopRepo) UpdatePackage(ctx context.Context, id string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) GetTemplates(ctx context.Context, filters map[string]interface{}, limit int, offset int, sortBy string, sortOrder string, selectFields ...string) ([]models.TableTemplate, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetTemplateByID(ctx context.Context, id string) (*models.TableTemplate, error) {
	return nil, nil
}

func (r *nopRepo) GetPreviewTableByTemplateID(ctx context.Context, templateID string) (*models.TableInstance, error) {
	return nil, nil
}

func (r *nopRepo) CreateTableTemplate(ctx context.Context, template *models.TableTemplate) (string, error) {
	return "", nil
}

func (r *nopRepo) SetTableInstanceIsPreview(ctx context.Context, tableInstanceID string, isPreview bool) error {
	return nil
}

func (r *nopRepo) DeleteTemplate(ctx context.Context, templateID string, userID string, workspaceID string) error {
	return nil
}

func (r *nopRepo) BulkCreateTableColumns(ctx context.Context, columns []models.TableColumn) error {
	return nil
}

func (r *nopRepo) BulkCreateCellData(ctx context.Context, cells []models.CellData) error {
	return nil
}

func (r *nopRepo) GetColumnsByIDs(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) GetWebhooksByWorkspace(ctx context.Context, workspaceID string, page int, limit int, tableInstanceID string, webhookType models.WebhookDirection) ([]models.WebhookConfig, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetWebhookByID(ctx context.Context, workspaceID string, webhookID string) (*models.WebhookConfig, error) {
	return nil, nil
}

func (r *nopRepo) CreateWebhookConfig(ctx context.Context, webhook *models.WebhookConfig) error {
	return nil
}

func (r *nopRepo) UpdateWebhookConfig(ctx context.Context, webhookID string, workspaceID string, updates map[string]interface{}) (*models.WebhookConfig, error) {
	return nil, nil
}

func (r *nopRepo) GetWebhookByColumnID(ctx context.Context, columnID string) (*models.WebhookConfig, error) {
	return nil, nil
}

func (r *nopRepo) GetWebhooksByTableID(ctx context.Context, tableInstanceID string) ([]models.WebhookConfig, error) {
	return nil, nil
}

func (r *nopRepo) DeleteWebhookConfig(ctx context.Context, webhookID string, workspaceID string) error {
	return nil
}

func (r *nopRepo) GetWebhookEventsByWebhookID(ctx context.Context, webhookID string, page int, limit int, status models.WebhookEventStatus) ([]models.WebhookEvent, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetWebhookStatusByTableIDs(ctx context.Context, tableInstanceIDs []string) (map[string]bool, error) {
	return nil, nil
}

func (r *nopRepo) CreateScheduledJob(ctx context.Context, job *models.ScheduledJob) error {
	return nil
}

func (r *nopRepo) GetScheduledJobByID(ctx context.Context, scheduledJobID string) (*models.ScheduledJob, error) {
	return nil, nil
}

func (r *nopRepo) GetScheduledJobByIDAndWorkspace(ctx context.Context, scheduledJobID string, workspaceID string) (*models.ScheduledJob, error) {
	return nil, nil
}

func (r *nopRepo) GetScheduledJobsByWorkspace(ctx context.Context, workspaceID string, page int, limit int, tableInstanceID string, status models.ScheduledJobStatus, mode models.ScheduledJobMode) ([]models.ScheduledJob, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetScheduledJobsByTableID(ctx context.Context, tableInstanceID string) ([]models.ScheduledJob, error) {
	return nil, nil
}

func (r *nopRepo) GetAllActivePeriodicJobs(ctx context.Context) ([]models.ScheduledJob, error) {
	return nil, nil
}

func (r *nopRepo) GetActiveScheduledJobByTableID(ctx context.Context, tableInstanceID string) (*models.ScheduledJob, error) {
	return nil, nil
}

func (r *nopRepo) GetSchedulerStatusByTableIDs(ctx context.Context, tableInstanceIDs []string) (map[string]bool, error) {
	return nil, nil
}

func (r *nopRepo) GetTableRowAndColumnCountsByTableIDs(ctx context.Context, tableIDs []string) (map[string]map[string]int, error) {
	return nil, nil
}

func (r *nopRepo) ScheduledJobExistsByNameAndWorkspace(ctx context.Context, name string, workspaceID string) (bool, error) {
	return false, nil
}

func (r *nopRepo) ClaimScheduledJobRun(context.Context, string, time.Time, time.Time) (bool, error) {
	return false, nil
}

func (r *nopRepo) UpdateRunningScheduledJob(context.Context, string, time.Time, map[string]interface{}) (bool, error) {
	return false, nil
}

func (r *nopRepo) UpdateScheduledJob(ctx context.Context, scheduledJobID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) DeleteScheduledJob(ctx context.Context, scheduledJobID string) error {
	return nil
}

func (r *nopRepo) GetWaterfallTemplate(ctx context.Context, templateID string) (*data.WaterfallTemplate, error) {
	return nil, nil
}

func (r *nopRepo) GetWaterfallTemplates(ctx context.Context, filters map[string]interface{}, limit int, offset int, sortBy string, sortOrder string) ([]models.WaterfallTemplate, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetWaterfallTemplateByID(ctx context.Context, id string) (*models.WaterfallTemplate, error) {
	return nil, nil
}

func (r *nopRepo) GetWaterfallTemplateByKey(ctx context.Context, templateKey string) (*models.WaterfallTemplate, error) {
	return nil, nil
}

func (r *nopRepo) CreateWaterfallTemplate(ctx context.Context, template *models.WaterfallTemplate) error {
	return nil
}

func (r *nopRepo) UpdateWaterfallTemplate(ctx context.Context, template *models.WaterfallTemplate) error {
	return nil
}

func (r *nopRepo) GetActionsByKeys(ctx context.Context, keys []string) ([]models.ActionRegistry, error) {
	return nil, nil
}

func (r *nopRepo) GetTexauProviderApiKey(ctx context.Context, texauWorkspaceID, packageID string) (*data.OrganizationApiKey, error) {
	return nil, nil
}

func (r *nopRepo) GetOrganizationApiKey(ctx context.Context, workspaceID, packageID string) (*data.OrganizationApiKey, error) {
	return nil, nil
}

func (r *nopRepo) GetPackageByID(ctx context.Context, packageID string) (*models.ActionPackage, error) {
	return nil, nil
}

func (r *nopRepo) ExecuteRawSQL(ctx context.Context, sql string) error {
	return nil
}

func (r *nopRepo) UpdateTemplateUsageStats(ctx context.Context, templateID string) error {
	return nil
}

func (r *nopRepo) UpdateTemplate(ctx context.Context, templateID string, updates map[string]interface{}) (*models.TableTemplate, error) {
	return nil, nil
}

func (r *nopRepo) GenerateCloneSQL(ctx context.Context, template *models.TableTemplate, tableInstanceID string, organizationID string, workspaceID string, userID string, texauWorkflowID string) (string, []string, error) {
	return "", nil, nil
}

func (r *nopRepo) ValidateCloneRequest(ctx context.Context, templateID string, tableInstanceID string, organizationID string, workspaceID string, userID string) error {
	return nil
}

func (r *nopRepo) ValidateTemplateOnSave(ctx context.Context, nodes []data.Node) error {
	return nil
}

func (r *nopRepo) CreateWorkbook(ctx context.Context, workbook *models.Workbook) error {
	return nil
}

func (r *nopRepo) GetWorkbookByID(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkbooksByIDs(ctx context.Context, ids []string, workspaceID string) ([]models.Workbook, error) {
	return nil, nil
}

func (r *nopRepo) BulkDeleteWorkbooks(ctx context.Context, workbookIDs []string, workspaceID string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkbookWithTables(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceWorkbooks(ctx context.Context, workspaceID string, page int, limit int, search string, sortBy string, sortOrder string, favoriteIDs []string) ([]models.Workbook, int64, error) {
	return nil, 0, nil
}

func (r *nopRepo) UpdateWorkbook(ctx context.Context, workbookID string, workspaceID string, updates map[string]interface{}) (*models.Workbook, error) {
	return nil, nil
}

func (r *nopRepo) DeleteWorkbook(ctx context.Context, workbookID string, workspaceID string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) ReorderWorkbookTables(ctx context.Context, workbookID string, tableOrders []requests.WorkbookTableOrder) error {
	return nil
}

func (r *nopRepo) GetTablesInWorkbook(ctx context.Context, workbookID string) ([]models.TableInstance, error) {
	return nil, nil
}

func (r *nopRepo) GetTableCountsByWorkbookIDs(ctx context.Context, workbookIDs []string) (map[string]int, error) {
	return map[string]int{}, nil
}

func (r *nopRepo) CopyRowsAndCells(ctx context.Context, sourceTableID string, destTableID string, rowIDs []string, columnIDMap map[string]string) (int, error) {
	return 0, nil
}

func (r *nopRepo) LockTableForUpdate(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return nil, nil
}

func (r *nopRepo) LockWorkbookForUpdate(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error) {
	return nil, nil
}

func (r *nopRepo) UpdateTableViews(ctx context.Context, id string, workspaceID string, views models.TableViewList) error {
	return nil
}

func (r *nopRepo) CreateAuditLog(ctx context.Context, log models.AuditLog) error {
	return nil
}

func (r *nopRepo) CreateNotification(ctx context.Context, notification *models.Notification) error {
	return nil
}

func (r *nopRepo) GetNotificationsForUser(ctx context.Context, userID string, registeredEventTypes []string, page, limit int) ([]data.NotificationRow, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetNotificationReadMap(ctx context.Context, userID string, auditLogIDs []string) (map[string]bool, error) {
	return nil, nil
}

func (r *nopRepo) GetUnreadNotificationCount(ctx context.Context, userID string, registeredEventTypes []string) (int, error) {
	return 0, nil
}

func (r *nopRepo) MarkNotificationsRead(ctx context.Context, userID string, auditLogIDs []string) error {
	return nil
}

func (r *nopRepo) MarkAllNotificationsRead(ctx context.Context, userID string, registeredEventTypes []string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) MarkNotificationsUnread(ctx context.Context, userID string, auditLogIDs []string) error {
	return nil
}

func (r *nopRepo) GetNotificationWorkspaceMemberUserIDs(ctx context.Context, workspaceID string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) GetNotificationOrganizationMemberUserIDs(ctx context.Context, organizationID string) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) GetAuditLogs(ctx context.Context, filters map[string]interface{}, limit int, offset int) ([]models.AuditLog, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetAuditLogsByUserId(ctx context.Context, userID string, limit int) ([]models.AuditLog, error) {
	return nil, nil
}

func (r *nopRepo) GetActionPackageByKey(ctx context.Context, packageKey string) (*models.ActionPackage, error) {
	return nil, nil
}

func (r *nopRepo) GetPackagesWithAuthConfig(ctx context.Context) ([]models.ActionPackage, error) {
	return nil, nil
}

func (r *nopRepo) GetActionsByPackageID(ctx context.Context, packageID string) ([]models.ActionRegistry, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID string, packageID string) (*models.WorkspaceApiKey, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceIntegrationConnections(ctx context.Context, workspaceID string, packageID string) ([]models.WorkspaceApiKey, error) {
	return nil, nil
}

func (r *nopRepo) CreateWorkspaceApiKey(ctx context.Context, apiKey *models.WorkspaceApiKey) error {
	return nil
}

func (r *nopRepo) UpdateWorkspaceApiKey(ctx context.Context, id string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) DeleteWorkspaceApiKey(ctx context.Context, id string) error {
	return nil
}

func (r *nopRepo) GetWorkspaceApiKeyByID(ctx context.Context, id string) (*models.WorkspaceApiKey, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id string, workspaceID string) (*models.WorkspaceApiKey, error) {
	return nil, nil
}

func (r *nopRepo) GetKeyDependents(ctx context.Context, workspaceID, keyID string) ([]string, []string, error) {
	return nil, nil, nil
}

func (r *nopRepo) GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error) {
	return "", nil
}

func (r *nopRepo) GetAIModelByID(ctx context.Context, modelID string) (*models.AIModel, error) {
	return nil, nil
}

func (r *nopRepo) GetAllActiveAIModels(ctx context.Context) ([]models.AIModel, error) {
	return nil, nil
}

func (r *nopRepo) GetPromptsByWorkspace(ctx context.Context, workspaceID string, texauWorkspaceID string, page int, limit int, search string, source models.PromptSource, tags []string, isPublic *bool, modelID string) ([]models.Prompt, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) GetPromptByID(ctx context.Context, workspaceID string, texauWorkspaceID string, promptID string) (*models.Prompt, error) {
	return nil, nil
}

func (r *nopRepo) CreatePrompt(ctx context.Context, prompt *models.Prompt) error {
	return nil
}

func (r *nopRepo) UpdatePrompt(ctx context.Context, promptID string, workspaceID string, updates map[string]interface{}) (*models.Prompt, error) {
	return nil, nil
}

func (r *nopRepo) DeletePrompt(ctx context.Context, promptID string, workspaceID string) error {
	return nil
}

func (r *nopRepo) CheckPromptNameExists(ctx context.Context, workspaceID string, name string, excludeID string) (bool, error) {
	return false, nil
}

func (r *nopRepo) IncrementPromptUsageCount(ctx context.Context, promptID string) error {
	return nil
}

func (r *nopRepo) GetPlanByKey(ctx context.Context, planKey string) (*models.Plan, error) {
	return nil, nil
}

func (r *nopRepo) GetAllCurrentPlans(ctx context.Context) ([]models.Plan, error) {
	return nil, nil
}

func (r *nopRepo) GetPlanByID(ctx context.Context, planID string, fields ...string) (*models.Plan, error) {
	return nil, nil
}

func (r *nopRepo) CreateSubscription(ctx context.Context, subscription *models.Subscription) error {
	return nil
}

func (r *nopRepo) GetSubscriptionByWorkspaceID(ctx context.Context, workspaceID string) (*models.Subscription, error) {
	return nil, nil
}

func (r *nopRepo) GetSubscriptionsByWorkspaceIDs(ctx context.Context, workspaceIDs []string) (map[string]*models.Subscription, error) {
	return nil, nil
}

func (r *nopRepo) GetPlanWorkspaceEntitlementsByPlanIDs(ctx context.Context, planIDs []string) (map[string]*models.PlanWorkspaceEntitlement, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	return nil, nil
}

func (r *nopRepo) UpsertWorkspaceEntitlement(ctx context.Context, entitlement *models.WorkspaceEntitlement) error {
	return nil
}

func (r *nopRepo) CreateWorkspaceEntitlement(ctx context.Context, entitlement *models.WorkspaceEntitlement) error {
	return nil
}

func (r *nopRepo) UpdateWorkspaceEntitlement(ctx context.Context, workspaceID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) GetWorkspaceMemberCount(ctx context.Context, workspaceID string) (int, error) {
	return 0, nil
}

func (r *nopRepo) GetWorkspaceActiveTableCount(ctx context.Context, workspaceID string) (int, error) {
	return 0, nil
}

func (r *nopRepo) GetWorkspaceActiveScheduleCount(ctx context.Context, workspaceID string) (int, error) {
	return 0, nil
}

func (r *nopRepo) GetPlanWorkspaceEntitlement(ctx context.Context, planID string) (*models.PlanWorkspaceEntitlement, error) {
	return nil, nil
}

func (r *nopRepo) CreateFavorite(ctx context.Context, favorite *models.Favorite) error {
	return nil
}

func (r *nopRepo) DeleteFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) error {
	return nil
}

func (r *nopRepo) CheckIsFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) (bool, error) {
	return false, nil
}

func (r *nopRepo) GetFavoritesByItemIDs(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemIDs []string) (map[string]bool, error) {
	return nil, nil
}

func (r *nopRepo) GetFavoriteItemIDs(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) GetLegacyUserPlanByEmail(ctx context.Context, email string) (*models.LegacyUserPlan, error) {
	return nil, nil
}

func (r *nopRepo) CreateCopilotChat(ctx context.Context, chat *models.CopilotChat) error {
	return nil
}

func (r *nopRepo) GetCopilotChatByID(ctx context.Context, chatID string) (*models.CopilotChat, error) {
	return nil, nil
}

func (r *nopRepo) GetCopilotChatsByWorkspaceID(ctx context.Context, workspaceID string, page int, limit int) ([]models.CopilotChat, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) AdminGetCopilotChats(
	ctx context.Context,
	page int,
	limit int,
	order string,
	search string,
	workspaceID string,
	organizationID string,
	userID string,
	includeDeleted bool,
) ([]models.CopilotChat, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) UpdateCopilotChat(ctx context.Context, chatID string, updates map[string]interface{}) error {
	return nil
}

func (r *nopRepo) DeleteCopilotChat(ctx context.Context, chatID string) error {
	return nil
}

func (r *nopRepo) CreateCopilotMessage(ctx context.Context, message *models.CopilotMessage) error {
	return nil
}

func (r *nopRepo) GetCopilotMessagesByChatID(ctx context.Context, chatID string, page int, limit int) ([]models.CopilotMessage, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) AdminGetCopilotMessagesByChatID(
	ctx context.Context,
	chatID string,
	page int,
	limit int,
	order string,
	messageTypes []string,
	role string,
	isError *bool,
	isFinal *bool,
	includeDeleted bool,
	search string,
	metadataSearch string,
) ([]models.CopilotMessage, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) BulkCreateCopilotMessages(ctx context.Context, messages []models.CopilotMessage) error {
	return nil
}

func (r *nopRepo) SaveStateSnapshot(ctx context.Context, chatID string, snapshot string) error {
	return nil
}

func (r *nopRepo) GetSoftDeletedRecordsBefore(ctx context.Context, modelName string, before time.Time) ([]string, error) {
	return nil, nil
}

func (r *nopRepo) HardDeleteTableInstance(ctx context.Context, id string) error { return nil }
func (r *nopRepo) HardDeleteTableColumn(ctx context.Context, id string) error   { return nil }
func (r *nopRepo) HardDeleteTableRow(ctx context.Context, id string) error      { return nil }
func (r *nopRepo) HardDeleteWorkspace(ctx context.Context, id string) error     { return nil }
func (r *nopRepo) HardDeleteTableTemplate(ctx context.Context, id string) error { return nil }
func (r *nopRepo) HardDeletePrompt(ctx context.Context, id string) error        { return nil }

func (r *nopRepo) WorkbookNameExists(ctx context.Context, workspaceID string, name string, excludeWorkbookID string) (bool, error) {
	return false, nil
}
func (r *nopRepo) GenerateUniqueWorkbookName(ctx context.Context, workspaceID string, name string) string {
	return name
}
func (r *nopRepo) GetWorkspaceWorkbookCount(ctx context.Context, workspaceID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) GetWebhookConfigByIDUnscoped(ctx context.Context, webhookID string) (*models.WebhookConfig, error) {
	return nil, nil
}

func (r *nopRepo) CreateWebhookEvent(ctx context.Context, event *models.WebhookEvent) error {
	return nil
}

func (r *nopRepo) GetWebhookEventByID(ctx context.Context, eventID string) (*models.WebhookEvent, error) {
	return nil, nil
}

func (r *nopRepo) UpdateWebhookEventStatus(ctx context.Context, eventID string, status models.WebhookEventStatus, errorMessage *string) error {
	return nil
}

func (r *nopRepo) FindRowIDByCellValue(ctx context.Context, tableID string, columnID string, value interface{}) (string, error) {
	return "", nil
}

func (r *nopRepo) FindSubscriptionByWorkspaceID(ctx context.Context, workspaceID string) (*models.Subscription, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceByIDIncludingDeleted(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return nil, nil
}

func (r *nopRepo) GetActiveTablesByWorkspaceID(ctx context.Context, workspaceID string) ([]models.TableInstance, error) {
	return nil, nil
}

func (r *nopRepo) MarkCellsQueued(ctx context.Context, jobID string, rowIDs []string, columnIDs []string, waitingOn map[string]string) error {
	return nil
}

func (r *nopRepo) ReleaseQueuedCells(ctx context.Context, jobIDs []string) error {
	return nil
}

func (r *nopRepo) CountColumnCellStats(ctx context.Context, tableID string) (map[string]models.ColumnCellStats, error) {
	return nil, nil
}

func (r *nopRepo) CountJobCellStatuses(ctx context.Context, jobID string) (map[string]map[string]int, error) {
	return nil, nil
}

func (r *nopRepo) ListRuns(ctx context.Context, workspaceID string, f models.RunLogFilter) ([]models.RunLogEntry, int, error) {
	return nil, 0, nil
}

func (r *nopRepo) ListTrash(ctx context.Context, workspaceID string, since time.Time) ([]models.TrashItem, error) {
	return nil, nil
}

func (r *nopRepo) RestoreWorkbook(ctx context.Context, workbookID, workspaceID string, since time.Time) error {
	return nil
}

func (r *nopRepo) GetActionFillRates(ctx context.Context, workspaceID string, since time.Time, minAttempts int) ([]models.ActionFillRate, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceRowCount(ctx context.Context, workspaceID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) CountWebhooksByWorkspace(ctx context.Context, workspaceID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) ListAllWorkspaceEntitlements(ctx context.Context) ([]models.WorkspaceEntitlement, error) {
	return nil, nil
}

func (r *nopRepo) PruneExpiredCellRawLogs(ctx context.Context, workspaceID string, cutoff time.Time, batchLimit int) (int64, error) {
	return 0, nil
}

func (r *nopRepo) PruneExpiredWebhookEvents(ctx context.Context, workspaceID string, cutoff time.Time, batchLimit int) (int64, error) {
	return 0, nil
}

func (r *nopRepo) EstimateWorkspaceDbBytes(ctx context.Context) (map[string]int64, error) {
	return nil, nil
}

func (r *nopRepo) CountWorkbookTablesToRestore(ctx context.Context, workbookID, workspaceID string, since time.Time) (int, error) {
	return 0, nil
}

func (r *nopRepo) GetDeletedColumnsByTableID(ctx context.Context, tableID string, since time.Time) ([]models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) GetColumnByIDUnscoped(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	return nil, nil
}

func (r *nopRepo) RestoreTableColumn(ctx context.Context, tableID string, columnID string) error {
	return nil
}

func (r *nopRepo) DeleteAllTableRows(ctx context.Context, tableID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) FindRowIDByCellValueNormalized(ctx context.Context, tableID string, columnID string, value interface{}) (string, error) {
	return "", nil
}

func (r *nopRepo) AddSuppressionEntries(ctx context.Context, entries []models.SuppressionList) error {
	return nil
}

func (r *nopRepo) RemoveSuppressionEntry(ctx context.Context, workspaceID string, entryID string) error {
	return nil
}

func (r *nopRepo) ListSuppressionEntries(ctx context.Context, workspaceID string, kind string) ([]models.SuppressionList, error) {
	return nil, nil
}

func (r *nopRepo) IsSuppressed(ctx context.Context, workspaceID string, kind string, value string) (bool, error) {
	return false, nil
}

func (r *nopRepo) GetWorkbookMember(ctx context.Context, workbookID, userID string) (*models.WorkbookMember, error) {
	return nil, nil
}

func (r *nopRepo) CountWorkbookMembers(ctx context.Context, workbookID string) (int64, error) {
	return 0, nil
}

func (r *nopRepo) ListWorkbookMembers(ctx context.Context, workbookID, workspaceID string) ([]models.WorkbookMember, error) {
	return nil, nil
}

func (r *nopRepo) UpsertWorkbookMember(ctx context.Context, member *models.WorkbookMember) error {
	return nil
}

func (r *nopRepo) DeleteWorkbookMember(ctx context.Context, workbookID, workspaceID, userID string) error {
	return nil
}

func (r *nopRepo) CreateTableAlertRule(ctx context.Context, rule *models.TableAlertRule) error {
	return nil
}

func (r *nopRepo) GetTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) (*models.TableAlertRule, error) {
	return nil, nil
}

func (r *nopRepo) ListTableAlertRules(ctx context.Context, workspaceID string, tableID string) ([]models.TableAlertRule, error) {
	return nil, nil
}

func (r *nopRepo) UpdateTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string, updates map[string]interface{}) (*models.TableAlertRule, error) {
	return nil, nil
}

func (r *nopRepo) DeleteTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) error {
	return nil
}

func (r *nopRepo) RecordTableAlertRuleTrigger(ctx context.Context, workspaceID string, ruleID string, triggeredAt time.Time) error {
	return nil
}

func (r *nopRepo) CreateTableConfigVersion(ctx context.Context, version *models.TableConfigVersion) error {
	return nil
}

func (r *nopRepo) ListTableConfigVersions(ctx context.Context, workspaceID string, tableID string, limit int) ([]models.TableConfigVersion, error) {
	return nil, nil
}

func (r *nopRepo) GetTableConfigVersion(ctx context.Context, workspaceID string, tableID string, versionID string) (*models.TableConfigVersion, error) {
	return nil, nil
}

func (r *nopRepo) GetLatestTableConfigVersionNumber(ctx context.Context, workspaceID string, tableID string) (int, error) {
	return 0, nil
}

func (r *nopRepo) CreateWorkspaceFunction(ctx context.Context, fn *models.WorkspaceFunction) error {
	return nil
}

func (r *nopRepo) GetWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) (*models.WorkspaceFunction, error) {
	return nil, nil
}

func (r *nopRepo) GetWorkspaceFunctionBySlug(ctx context.Context, workspaceID string, slug string) (*models.WorkspaceFunction, error) {
	return nil, nil
}

func (r *nopRepo) ListWorkspaceFunctions(ctx context.Context, workspaceID string) ([]models.WorkspaceFunction, error) {
	return nil, nil
}

func (r *nopRepo) UpdateWorkspaceFunction(ctx context.Context, workspaceID string, fnID string, updates map[string]interface{}) (*models.WorkspaceFunction, error) {
	return nil, nil
}

func (r *nopRepo) DeleteWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) error {
	return nil
}
