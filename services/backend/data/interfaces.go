package data

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// RepositoryManager defines all database operations
// Single interface for all data access
type RepositoryManager interface {
	// Transaction support
	WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error
	// WithTableLock runs fn holding the table's advisory lock (see table_lock.go).
	WithTableLock(ctx context.Context, tableID string, wait, hold time.Duration, slot TableLockSlot, fn func(ctx context.Context) error) error

	// Health check
	Ping(ctx context.Context) error

	// User operations
	GetUserByID(ctx context.Context, id string) (*models.User, error)
	SetUserPassword(ctx context.Context, userID string, hash string) error
	MarkUserEmailVerified(ctx context.Context, userID string, at time.Time) error
	// UpdateUserEmail sets email and emailVerifiedAt (nil clears it). Returns ErrUserEmailTaken on a unique violation.
	UpdateUserEmail(ctx context.Context, userID string, email string, verifiedAt *time.Time) error
	// UpdateUserEmailFromClerk is UpdateUserEmail for a Clerk event: it skips a deleted user and an event older than the last one applied.
	UpdateUserEmailFromClerk(ctx context.Context, userID string, email string, verifiedAt time.Time, eventAt time.Time) error
	SetUserEmailFree(ctx context.Context, userID, email string, free bool) error
	GetUserByIDWithWorkspaces(ctx context.Context, id string) (*models.User, error)
	GetUserByEmail(ctx context.Context, email string) (*models.User, error)
	GetUserByClerkID(ctx context.Context, clerkUserID string) (*models.User, error)
	CreateUser(ctx context.Context, user *models.User) error
	UpdateUser(ctx context.Context, userID string, firstName string, lastName string, isOnboarded bool, onboardingAnswers map[string]interface{}) error
	UpdateUserLastLogin(ctx context.Context, clerkUserID string) error
	UpdateUserByClerkID(ctx context.Context, clerkUserID string, firstName string, lastName string) error
	// ApplyClerkBan mirrors a Clerk ban (banned) or unban event at eventAt onto the user with
	// this Clerk id, unless an event at or after eventAt was already applied. A ban suspends
	// and records the reason and previous status; an unban restores that status only for a
	// live user this mirror suspended.
	ApplyClerkBan(ctx context.Context, clerkUserID string, banned bool, eventAt time.Time) error
	GetPendingInvitesByEmail(ctx context.Context, email string) ([]models.WorkspaceInvite, error)
	GetOrganizationsByUserID(ctx context.Context, userID string) ([]models.Organization, error)
	SoftDeleteUser(ctx context.Context, userID string, deletedEmail string) error
	AdminListUsers(ctx context.Context, search string, page int, limit int) ([]models.User, int64, error)
	AdminListWorkspaces(ctx context.Context, search string, page int, limit int) ([]models.Workspace, int64, error)

	// Organization operations
	GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error)
	GetOrganizationBySlug(ctx context.Context, slug string) (*models.Organization, error)
	GetOrganizationByUserID(ctx context.Context, userID string) (*models.Organization, error)
	CreateOrganization(ctx context.Context, org *models.Organization) error
	GetOrganizationByIDForUpdate(ctx context.Context, id string) (*models.Organization, error)
	UpdateOrganization(ctx context.Context, id string, updates map[string]interface{}) (*models.Organization, error)
	GetOrganizationAdminMembers(ctx context.Context, orgID string, excludeUserID string) ([]models.WorkspaceMember, error)
	GetOrganizationAnyMembers(ctx context.Context, orgID string, excludeUserID string) ([]models.WorkspaceMember, error)

	// Workspace operations
	GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]interface{}, error)
	GetWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error)
	CreateWorkspace(ctx context.Context, workspace *models.Workspace) error
	GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error)
	GetWorkspaceFields(ctx context.Context, workspaceID string, fields ...string) (*models.Workspace, error)
	GetWorkspaceByNameAndOrgID(ctx context.Context, name string, orgID string) (*models.Workspace, error)
	WorkspaceSlugExists(ctx context.Context, slug string) (bool, error)
	UpdateWorkspace(ctx context.Context, workspaceID string, updates map[string]interface{}) error
	DeleteWorkspace(ctx context.Context, workspaceID string) error
	SoftDeleteWorkspace(ctx context.Context, workspaceID string) error
	GetWorkspaceTableCount(ctx context.Context, workspaceID string) (int64, error)
	GetWorkspaceRowCount(ctx context.Context, workspaceID string) (int64, error)
	GetWorkspaceTablesWithPagination(ctx context.Context, workspaceID string, page int, limit int, search string, workbookID string, sortBy string, sortOrder string) ([]models.TableInstance, int, map[string]map[string]int, error)
	DeleteTableColumn(ctx context.Context, tableID string, columnID string) error
	GetAllWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error)
	// Workspace member operations
	CreateWorkspaceMember(ctx context.Context, member *models.WorkspaceMember) error
	GetWorkspaceMember(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error)
	GetWorkspaceMemberWithUser(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error)
	GetWorkspaceMemberRolesByWorkspaceIDs(ctx context.Context, userID string, workspaceIDs []string) (map[string]models.WorkspaceRole, error)
	GetWorkspaceMemberWithWorkspace(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, string, error)
	GetWorkspaceMemberByEmail(ctx context.Context, workspaceID string, email string) (*models.WorkspaceMember, error)
	GetWorkspaceMembers(ctx context.Context, workspaceID string, page, limit int, search string) ([]models.WorkspaceMember, error)
	CountWorkspaceMembers(ctx context.Context, workspaceID string, search string) (int64, error)
	UpdateWorkspaceMemberRole(ctx context.Context, workspaceID string, userID string, role models.WorkspaceRole) error
	GetRemovedWorkspaceIDs(ctx context.Context, userID string) ([]string, error)
	GetWorkspaceIDsWithFreeSeat(ctx context.Context, workspaceIDs []string) ([]string, error)
	DeleteWorkspaceMember(ctx context.Context, workspaceID string, userID string) error
	GetWorkspaceAdminMembers(ctx context.Context, workspaceID string, excludeUserID string) ([]models.WorkspaceMember, error)
	GetWorkspaceAnyMembers(ctx context.Context, workspaceID string, excludeUserID string) ([]models.WorkspaceMember, error)
	SoftDeleteWorkspaceMembersByUserID(ctx context.Context, userID string) error

	// Workspace invite operations
	CreateWorkspaceInvite(ctx context.Context, invite *models.WorkspaceInvite) error
	GetWorkspaceInviteByID(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error)
	GetWorkspaceInviteByIDIncludingDeleted(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error)
	GetWorkspaceInviteByAcceptanceTokenHash(ctx context.Context, hash string) (*models.WorkspaceInvite, error)
	SetWorkspaceInviteAcceptanceTokenHash(ctx context.Context, inviteID, hash string) error
	GetWorkspaceInvites(ctx context.Context, workspaceID string) ([]models.WorkspaceInvite, error)
	CountActiveWorkspaceInvites(ctx context.Context, workspaceID string) (int, error)
	GetPendingInvitesByEmailAndWorkspaceWithLock(ctx context.Context, workspaceID string, email string) ([]models.WorkspaceInvite, error)
	UpdateWorkspaceInvite(ctx context.Context, inviteID string, updates map[string]interface{}) error
	AcceptWorkspaceInvite(ctx context.Context, inviteID string) error
	DeclineWorkspaceInvite(ctx context.Context, inviteID string) error
	RestoreDeclinedWorkspaceInvite(ctx context.Context, inviteID string) error
	CancelWorkspaceInvite(ctx context.Context, inviteID string) error
	SoftDeleteWorkspaceInvitesByInviterID(ctx context.Context, userID string) error

	// Table operations
	CreateTable(ctx context.Context, table *models.TableInstance) error
	GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error)
	GetTableByIDWithColumns(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error)
	UpdateTable(ctx context.Context, id string, workspaceID string, updates map[string]interface{}) error
	DeleteTable(ctx context.Context, id string, workspaceID string, hard bool) ([]string, error)
	RestoreTable(ctx context.Context, id string, workspaceID string) error

	// Run log: JobQueue batches grouped into runs (data/run_log_repo.go)
	ListRuns(ctx context.Context, workspaceID string, f models.RunLogFilter) ([]models.RunLogEntry, int, error)

	// Trash (data/trash_repo.go)
	ListTrash(ctx context.Context, workspaceID string, since time.Time) ([]models.TrashItem, error)
	// CountWorkbookTablesToRestore counts the tables RestoreWorkbook would bring back.
	CountWorkbookTablesToRestore(ctx context.Context, workbookID, workspaceID string, since time.Time) (int, error)
	RestoreWorkbook(ctx context.Context, workbookID, workspaceID string, since time.Time) error

	// Action fill rates (data/fill_rate_repo.go)
	GetActionFillRates(ctx context.Context, workspaceID string, since time.Time, minAttempts int) ([]models.ActionFillRate, error)
	GetTableRowAndColumnCountsByTableIDs(ctx context.Context, tableIDs []string) (map[string]map[string]int, error)

	// Table row operations
	CreateTableRows(ctx context.Context, tableID string, userID string, count int) ([]models.TableRow, error)
	GetTableRows(ctx context.Context, tableID string, workspaceID string, page int, limit int) ([]models.TableRow, int, error)
	GetTableRowsKeyset(ctx context.Context, tableID string, workspaceID string, cursorCreatedAt *time.Time, cursorID string, limit int) ([]models.TableRow, bool, *time.Time, string, error)
	CountTableRows(ctx context.Context, tableID string) (int, error)
	GetTableRowIDs(ctx context.Context, tableID string, workspaceID string, limit int) ([]string, int, error)
	GetRowsByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error)
	GetRowMetadataByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error)
	GetTableRowsByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string, page int, limit int) ([]models.TableRow, int, error)
	GetTableRowsSorted(ctx context.Context, tableID string, workspaceID string, sortColumnID string, sortOrder string, sortDataType string, page int, limit int) ([]models.TableRow, int, error)
	GetTableRowsSortedFiltered(ctx context.Context, tableID string, workspaceID string, rowIDs []string, sortColumnID string, sortOrder string, sortDataType string, page int, limit int) ([]models.TableRow, int, error)
	DeleteTableRows(ctx context.Context, rowIDs []string) (int, error)

	// Cell operations
	UpsertCell(ctx context.Context, cell *models.CellData) error
	// UpsertCellVersioned writes one cell and bumps the row version in the same statement. old is nil when the cell did not exist.
	UpsertCellVersioned(ctx context.Context, cell *models.CellData) (rowVersion int, old *models.CellData, err error)
	// BulkUpsertCellsVersioned writes many cells in one transaction. versions is keyed by row id, olds by rowId + ":" + columnId.
	BulkUpsertCellsVersioned(ctx context.Context, cells []*models.CellData) (versions map[string]int, olds map[string]*models.CellData, err error)
	// SetCellManualOverride updates only isManualOverride and rowVersion without altering cell value, status, or provider metadata.
	SetCellManualOverride(ctx context.Context, rowID, columnID string, isManualOverride bool) (rowVersion int, err error)
	FindRowIDByCellValue(ctx context.Context, tableID string, columnID string, value interface{}) (string, error)
	BulkUpsertCellData(ctx context.Context, cells []*models.CellData) error
	// Cell history
	CreateCellHistory(ctx context.Context, entries []models.CellHistory) error
	ListRowHistory(ctx context.Context, tableID, rowID string, page, limit int) ([]models.CellHistory, int, error)
	DeleteCellHistoryBefore(ctx context.Context, cutoff time.Time, batch int) (int64, error)
	MarkCellsQueued(ctx context.Context, jobID string, rowIDs []string, columnIDs []string, waitingOn map[string]string) error
	ReleaseQueuedCells(ctx context.Context, jobIDs []string) error
	CountJobCellStatuses(ctx context.Context, jobID string) (map[string]map[string]int, error)
	CountColumnCellStats(ctx context.Context, tableID string) (map[string]models.ColumnCellStats, error)
	GetCellByID(ctx context.Context, cellID string) (*models.CellData, error)
	GetCellsByRowID(ctx context.Context, rowID string) ([]models.CellData, error)
	GetCellsByColumnID(ctx context.Context, tableID string, columnID string) ([]models.CellData, error)
	GetCellsByColumnIDs(ctx context.Context, tableID string, workspaceID string, columnIDs []string) ([]models.CellData, error)
	GetCellsByColumnIDsAndRowIDs(ctx context.Context, tableID string, workspaceID string, columnIDs []string, rowIDs []string) ([]models.CellData, error)
	GetCellsByColumnAndRowIDs(ctx context.Context, tableID string, columnID string, rowIDs []string) ([]models.CellData, error)
	SearchTableCells(ctx context.Context, tableID string, workspaceID string, searchQuery string) ([]string, error)

	// Column operations
	GetColumnByID(ctx context.Context, columnID string) (*models.TableColumn, error)
	CreateTableColumn(ctx context.Context, column *models.TableColumn) error
	UpdateTableColumn(ctx context.Context, columnID string, updates map[string]interface{}) error
	GetColumnByTableIDAndColumnID(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error)
	GetColumnByTableIDAndDisplayName(ctx context.Context, tableID string, displayName string) (*models.TableColumn, error)
	GetMaxColumnOrder(ctx context.Context, tableID string) (int, error)
	ReorderColumnsOnInsertByCount(ctx context.Context, tableID string, newColumnOrder int, count int) error
	GetColumnsByParentColumnID(ctx context.Context, tableID string, parentColumnID string) ([]models.TableColumn, error)
	GetColumnsByWaterfallGroupID(ctx context.Context, tableID string, waterfallGroupID string) ([]models.TableColumn, error)
	GetAllTableColumns(ctx context.Context, tableID string, workspaceID string, filters *ColumnFilters) ([]models.TableColumn, error)
	GetTableColumnNameMetadata(ctx context.Context, tableID string, workspaceID string) ([]models.TableColumn, error)
	BulkUpdateColumnVisibility(ctx context.Context, tableID string, columnIDs []string, isVisible bool) error
	GetAllActionColumnsCount(ctx context.Context, tableID string) (int64, error)

	// WaterfallGroup operations
	CreateWaterfallGroup(ctx context.Context, group *models.WaterfallGroup) error
	GetWaterfallGroupByID(ctx context.Context, id string) (*models.WaterfallGroup, error)
	UpdateWaterfallGroup(ctx context.Context, id string, updates map[string]interface{}) error
	DeleteWaterfallGroup(ctx context.Context, id string) error

	// Job queue operations
	CreateJobQueue(ctx context.Context, job *models.JobQueue) error
	GetJobByID(ctx context.Context, jobID string) (*models.JobQueue, error)
	GetJobQueueByScheduledJobID(ctx context.Context, scheduledJobID string, page int, limit int) ([]models.JobQueue, int, error)
	GetJobsByTableInstanceID(ctx context.Context, tableInstanceID string, statuses []string) ([]models.JobQueue, error)
	BulkUpdateJobStatus(ctx context.Context, jobIDs []string, status string) error

	// Additional row operations
	GetAllTableRows(ctx context.Context, tableID string, workspaceID string) ([]models.TableRow, error)
	FilterRowIDsWithCells(ctx context.Context, rowIDs []string) ([]string, error)
	DeleteEmptyRowsForTable(ctx context.Context, tableInstanceID string) (int64, error)
	BulkCreateTableRowsRaw(ctx context.Context, rows []models.TableRow) error

	// Onboarding operations
	GetUserOnboardingAnswers(ctx context.Context, userID string) ([]models.UserOnboardingAnswer, error)
	UpsertOnboardingAnswer(ctx context.Context, answer *models.UserOnboardingAnswer) error

	// Action registry operations
	GetActionsList(ctx context.Context, filters map[string]interface{}, limit int, skip int, sortBy string, sortOrder string, selectFields ...string) ([]models.ActionRegistry, int, error)
	GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error)
	GetActionsByIDs(ctx context.Context, ids []string) ([]models.ActionRegistry, error)
	GetActionsByKeys(ctx context.Context, keys []string) ([]models.ActionRegistry, error)
	CreateAction(ctx context.Context, action *models.ActionRegistry) error
	UpdateAction(ctx context.Context, id string, action *models.ActionRegistry) error

	// Import operations
	CountColumnsByNames(ctx context.Context, tableID string, columnNames []string) (int, error)
	CountColumnsByType(ctx context.Context, tableID string, columnType string) (int, error)
	GetTableWithColumnCount(ctx context.Context, tableID string, workspaceID string) (*models.TableInstance, int, error)
	TableExistsByNameInWorkbook(ctx context.Context, workbookID string, tableName string) (bool, error)
	GenerateUniqueTableName(ctx context.Context, workspaceID string, workbookID *string, tableName string) string

	// Export operations
	CreateExportCSVJob(ctx context.Context, job *models.ExportCSVJob) error
	GetExportCSVJobByID(ctx context.Context, exportID, workspaceID string) (*models.ExportCSVJob, error)
	UpdateExportCSVJob(ctx context.Context, exportID, workspaceID string, updates map[string]interface{}) error
	UpdateExportCSVJobProgress(ctx context.Context, exportID, workspaceID string, processedCount int) error

	// Package operations
	GetPackages(ctx context.Context, filters map[string]interface{}, limit int, skip int, sortBy string, sortOrder string, selectFields ...string) ([]models.ActionPackage, int, error)
	CreatePackage(ctx context.Context, pkg *models.ActionPackage) error
	UpdatePackage(ctx context.Context, id string, updates map[string]interface{}) error

	// Template operations
	GetTemplates(ctx context.Context, filters map[string]interface{}, limit int, offset int, sortBy string, sortOrder string, selectFields ...string) ([]models.TableTemplate, int, error)
	GetTemplateByID(ctx context.Context, id string) (*models.TableTemplate, error)
	GetPreviewTableByTemplateID(ctx context.Context, templateID string) (*models.TableInstance, error)
	CreateTableTemplate(ctx context.Context, template *models.TableTemplate) (string, error)
	SetTableInstanceIsPreview(ctx context.Context, tableInstanceID string, isPreview bool) error
	DeleteTemplate(ctx context.Context, templateID string, userID string, workspaceID string) error
	// Bulk import operations
	BulkCreateTableColumns(ctx context.Context, columns []models.TableColumn) error
	BulkCreateCellData(ctx context.Context, cells []models.CellData) error
	GetColumnsByIDs(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error)

	// Webhook operations
	CountWebhooksByWorkspace(ctx context.Context, workspaceID string) (int64, error)
	GetWebhooksByWorkspace(ctx context.Context, workspaceID string, page int, limit int, tableInstanceID string, webhookType models.WebhookDirection) ([]models.WebhookConfig, int, error)
	GetWebhookByID(ctx context.Context, workspaceID string, webhookID string) (*models.WebhookConfig, error)
	CreateWebhookConfig(ctx context.Context, webhook *models.WebhookConfig) error
	UpdateWebhookConfig(ctx context.Context, webhookID string, workspaceID string, updates map[string]interface{}) (*models.WebhookConfig, error)
	GetWebhookByColumnID(ctx context.Context, columnID string) (*models.WebhookConfig, error)
	GetWebhooksByTableID(ctx context.Context, tableInstanceID string) ([]models.WebhookConfig, error)
	DeleteWebhookConfig(ctx context.Context, webhookID string, workspaceID string) error
	GetWebhookEventsByWebhookID(ctx context.Context, webhookID string, page int, limit int, status models.WebhookEventStatus) ([]models.WebhookEvent, int, error)
	GetWebhookStatusByTableIDs(ctx context.Context, tableInstanceIDs []string) (map[string]bool, error)
	GetWebhookConfigByIDUnscoped(ctx context.Context, webhookID string) (*models.WebhookConfig, error)
	CreateWebhookEvent(ctx context.Context, event *models.WebhookEvent) error
	GetWebhookEventByID(ctx context.Context, eventID string) (*models.WebhookEvent, error)
	UpdateWebhookEventStatus(ctx context.Context, eventID string, status models.WebhookEventStatus, errorMessage *string) error

	// Scheduled job operations
	CreateScheduledJob(ctx context.Context, job *models.ScheduledJob) error
	GetScheduledJobByID(ctx context.Context, scheduledJobID string) (*models.ScheduledJob, error)
	GetScheduledJobByIDAndWorkspace(ctx context.Context, scheduledJobID string, workspaceID string) (*models.ScheduledJob, error)
	GetScheduledJobsByWorkspace(ctx context.Context, workspaceID string, page int, limit int, tableInstanceID string, status models.ScheduledJobStatus, mode models.ScheduledJobMode) ([]models.ScheduledJob, int, error)
	GetScheduledJobsByTableID(ctx context.Context, tableInstanceID string) ([]models.ScheduledJob, error)
	GetAllActivePeriodicJobs(ctx context.Context) ([]models.ScheduledJob, error)
	GetActiveScheduledJobByTableID(ctx context.Context, tableInstanceID string) (*models.ScheduledJob, error)
	GetSchedulerStatusByTableIDs(ctx context.Context, tableInstanceIDs []string) (map[string]bool, error)
	ScheduledJobExistsByNameAndWorkspace(ctx context.Context, name string, workspaceID string) (bool, error)
	UpdateScheduledJob(ctx context.Context, scheduledJobID string, updates map[string]interface{}) error
	// UpdateRunningScheduledJob applies updates only while the schedule is still running
	// the run that started at lastExecutionAt; it reports whether a row was updated.
	UpdateRunningScheduledJob(ctx context.Context, scheduledJobID string, lastExecutionAt time.Time, updates map[string]interface{}) (bool, error)
	// ClaimScheduledJobRun marks the run started at startTime as running, but only when no
	// run started at or after tickStart; it reports whether this caller won the tick.
	ClaimScheduledJobRun(ctx context.Context, scheduledJobID string, tickStart, startTime time.Time) (bool, error)
	DeleteScheduledJob(ctx context.Context, scheduledJobID string) error

	// Template clone operations
	GetWaterfallTemplate(ctx context.Context, templateID string) (*WaterfallTemplate, error)

	// Waterfall template operations
	GetWaterfallTemplates(ctx context.Context, filters map[string]interface{}, limit int, offset int, sortBy string, sortOrder string) ([]models.WaterfallTemplate, int, error)
	GetWaterfallTemplateByID(ctx context.Context, id string) (*models.WaterfallTemplate, error)
	GetWaterfallTemplateByKey(ctx context.Context, templateKey string) (*models.WaterfallTemplate, error)
	CreateWaterfallTemplate(ctx context.Context, template *models.WaterfallTemplate) error
	UpdateWaterfallTemplate(ctx context.Context, template *models.WaterfallTemplate) error
	GetOrganizationApiKey(ctx context.Context, workspaceID, packageID string) (*OrganizationApiKey, error)
	GetTexauProviderApiKey(ctx context.Context, texauWorkspaceID, packageID string) (*OrganizationApiKey, error)
	GetPackageByID(ctx context.Context, packageID string) (*models.ActionPackage, error)
	CountEnrichmentCacheHits(ctx context.Context, provider, actionType string, inputHashes []string) (int, error)
	ExecuteRawSQL(ctx context.Context, sql string) error
	UpdateTemplateUsageStats(ctx context.Context, templateID string) error
	UpdateTemplate(ctx context.Context, templateID string, updates map[string]interface{}) (*models.TableTemplate, error)
	GenerateCloneSQL(ctx context.Context, template *models.TableTemplate, tableInstanceID string, organizationID string, workspaceID string, userID string, texauWorkflowID string) (string, []string, error)
	ValidateCloneRequest(ctx context.Context, templateID string, tableInstanceID string, organizationID string, workspaceID string, userID string) error
	ValidateTemplateOnSave(ctx context.Context, nodes []Node) error

	// Workbook operations
	CreateWorkbook(ctx context.Context, workbook *models.Workbook) error
	GetWorkbookByID(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error)
	GetWorkbooksByIDs(ctx context.Context, ids []string, workspaceID string) ([]models.Workbook, error)
	BulkDeleteWorkbooks(ctx context.Context, workbookIDs []string, workspaceID string) ([]string, error)
	GetWorkbookWithTables(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error)
	GetWorkspaceWorkbooks(ctx context.Context, workspaceID string, page int, limit int, search string, sortBy string, sortOrder string, favoriteIDs []string) ([]models.Workbook, int64, error)
	WorkbookNameExists(ctx context.Context, workspaceID string, name string, excludeWorkbookID string) (bool, error)
	GenerateUniqueWorkbookName(ctx context.Context, workspaceID string, name string) string
	GetWorkspaceWorkbookCount(ctx context.Context, workspaceID string) (int64, error)
	UpdateWorkbook(ctx context.Context, workbookID string, workspaceID string, updates map[string]interface{}) (*models.Workbook, error)
	DeleteWorkbook(ctx context.Context, workbookID string, workspaceID string) ([]string, error)
	ReorderWorkbookTables(ctx context.Context, workbookID string, tableOrders []requests.WorkbookTableOrder) error
	GetTablesInWorkbook(ctx context.Context, workbookID string) ([]models.TableInstance, error)
	GetTableCountsByWorkbookIDs(ctx context.Context, workbookIDs []string) (map[string]int, error)
	CopyRowsAndCells(ctx context.Context, sourceTableID string, destTableID string, rowIDs []string, columnIDMap map[string]string) (int, error)

	// WorkbookMember operations (agency per-workbook RBAC)
	LockWorkbookForUpdate(ctx context.Context, workbookID string, workspaceID string) (*models.Workbook, error)
	GetWorkbookMember(ctx context.Context, workbookID, userID string) (*models.WorkbookMember, error)
	CountWorkbookMembers(ctx context.Context, workbookID string) (int64, error)
	ListWorkbookMembers(ctx context.Context, workbookID, workspaceID string) ([]models.WorkbookMember, error)
	UpsertWorkbookMember(ctx context.Context, member *models.WorkbookMember) error
	DeleteWorkbookMember(ctx context.Context, workbookID, workspaceID, userID string) error

	// Table view operations
	LockTableForUpdate(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error)
	UpdateTableViews(ctx context.Context, id string, workspaceID string, views models.TableViewList) error

	// Audit log operations
	CreateAuditLog(ctx context.Context, log models.AuditLog) error
	GetAuditLogs(ctx context.Context, filters map[string]interface{}, limit int, offset int) ([]models.AuditLog, int, error)
	GetAuditLogsByUserId(ctx context.Context, userID string, limit int) ([]models.AuditLog, error)

	// Notification operations
	CreateNotification(ctx context.Context, notification *models.Notification) error

	// In-app notification feed operations (AuditLog-backed, NotificationRead for read state)
	GetNotificationsForUser(ctx context.Context, userID string, registeredEventTypes []string, page, limit int) ([]NotificationRow, int, error)
	GetNotificationReadMap(ctx context.Context, userID string, auditLogIDs []string) (map[string]bool, error)
	GetUnreadNotificationCount(ctx context.Context, userID string, registeredEventTypes []string) (int, error)
	MarkNotificationsRead(ctx context.Context, userID string, auditLogIDs []string) error
	MarkAllNotificationsRead(ctx context.Context, userID string, registeredEventTypes []string) ([]string, error)
	MarkNotificationsUnread(ctx context.Context, userID string, auditLogIDs []string) error

	// Recipient resolution helpers used by the notification dispatcher
	GetNotificationWorkspaceMemberUserIDs(ctx context.Context, workspaceID string) ([]string, error)
	GetNotificationOrganizationMemberUserIDs(ctx context.Context, organizationID string) ([]string, error)

	// Integration operations (works with any ActionPackage)
	GetActionPackageByKey(ctx context.Context, packageKey string) (*models.ActionPackage, error)
	GetPackagesWithAuthConfig(ctx context.Context) ([]models.ActionPackage, error)
	GetActionsByPackageID(ctx context.Context, packageID string) ([]models.ActionRegistry, error)

	// Workspace API Key operations for integrations
	GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID string, packageID string) (*models.WorkspaceApiKey, error)
	GetWorkspaceIntegrationConnections(ctx context.Context, workspaceID string, packageID string) ([]models.WorkspaceApiKey, error)
	CreateWorkspaceApiKey(ctx context.Context, apiKey *models.WorkspaceApiKey) error
	UpdateWorkspaceApiKey(ctx context.Context, id string, updates map[string]interface{}) error
	DeleteWorkspaceApiKey(ctx context.Context, id string) error
	GetWorkspaceApiKeyByID(ctx context.Context, id string) (*models.WorkspaceApiKey, error)
	GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id string, workspaceID string) (*models.WorkspaceApiKey, error)
	GetKeyDependents(ctx context.Context, workspaceID, keyID string) (columns []string, schedules []string, err error)
	GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error)

	// AI Model operations
	GetAIModelByID(ctx context.Context, modelID string) (*models.AIModel, error)
	GetAllActiveAIModels(ctx context.Context) ([]models.AIModel, error)

	// Prompt operations
	GetPromptsByWorkspace(ctx context.Context, workspaceID string, texauWorkspaceID string, page int, limit int, search string, source models.PromptSource, tags []string, isPublic *bool, modelID string) ([]models.Prompt, int, error)
	GetPromptByID(ctx context.Context, workspaceID string, texauWorkspaceID string, promptID string) (*models.Prompt, error)
	CreatePrompt(ctx context.Context, prompt *models.Prompt) error
	UpdatePrompt(ctx context.Context, promptID string, workspaceID string, updates map[string]interface{}) (*models.Prompt, error)
	DeletePrompt(ctx context.Context, promptID string, workspaceID string) error
	CheckPromptNameExists(ctx context.Context, workspaceID string, name string, excludeID string) (bool, error)
	IncrementPromptUsageCount(ctx context.Context, promptID string) error
	// Billing: plans
	GetPlanByKey(ctx context.Context, planKey string) (*models.Plan, error)
	GetAllCurrentPlans(ctx context.Context) ([]models.Plan, error)
	GetPlanByID(ctx context.Context, planID string, fields ...string) (*models.Plan, error)
	GetPlanWorkspaceEntitlementsByPlanIDs(ctx context.Context, planIDs []string) (map[string]*models.PlanWorkspaceEntitlement, error)

	// Billing: subscriptions
	CreateSubscription(ctx context.Context, subscription *models.Subscription) error
	GetSubscriptionByWorkspaceID(ctx context.Context, workspaceID string) (*models.Subscription, error)
	FindSubscriptionByWorkspaceID(ctx context.Context, workspaceID string) (*models.Subscription, error)
	GetSubscriptionsByWorkspaceIDs(ctx context.Context, workspaceIDs []string) (map[string]*models.Subscription, error)

	// Workspace Entitlement operations
	GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error)
	UpsertWorkspaceEntitlement(ctx context.Context, entitlement *models.WorkspaceEntitlement) error
	CreateWorkspaceEntitlement(ctx context.Context, entitlement *models.WorkspaceEntitlement) error
	UpdateWorkspaceEntitlement(ctx context.Context, workspaceID string, updates map[string]interface{}) error
	ListAllWorkspaceEntitlements(ctx context.Context) ([]models.WorkspaceEntitlement, error)
	PruneExpiredCellRawLogs(ctx context.Context, workspaceID string, cutoff time.Time, batchLimit int) (int64, error)
	PruneExpiredWebhookEvents(ctx context.Context, workspaceID string, cutoff time.Time, batchLimit int) (int64, error)
	EstimateWorkspaceDbBytes(ctx context.Context) (map[string]int64, error)
	GetWorkspaceMemberCount(ctx context.Context, workspaceID string) (int, error)
	GetWorkspaceMemberCounts(ctx context.Context, workspaceIDs []string) (map[string]int, error)
	GetWorkspaceActiveTableCount(ctx context.Context, workspaceID string) (int, error)
	GetWorkspaceActiveScheduleCount(ctx context.Context, workspaceID string) (int, error)
	GetWorkspaceByIDIncludingDeleted(ctx context.Context, workspaceID string) (*models.Workspace, error)
	GetActiveTablesByWorkspaceID(ctx context.Context, workspaceID string) ([]models.TableInstance, error)

	// Plan Entitlement operations
	GetPlanWorkspaceEntitlement(ctx context.Context, planID string) (*models.PlanWorkspaceEntitlement, error)

	// Favorite operations
	CreateFavorite(ctx context.Context, favorite *models.Favorite) error
	DeleteFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) error
	CheckIsFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) (bool, error)
	GetFavoritesByItemIDs(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemIDs []string) (map[string]bool, error)
	GetFavoriteItemIDs(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType) ([]string, error)

	// Legacy User Plan operations
	GetLegacyUserPlanByEmail(ctx context.Context, email string) (*models.LegacyUserPlan, error)

	// TTL hard deletion operations (permanently removes soft-deleted records)
	GetSoftDeletedRecordsBefore(ctx context.Context, modelName string, before time.Time) ([]string, error)
	HardDeleteTableInstance(ctx context.Context, id string) error
	HardDeleteTableColumn(ctx context.Context, id string) error
	HardDeleteTableRow(ctx context.Context, id string) error
	HardDeleteWorkspace(ctx context.Context, id string) error
	HardDeleteTableTemplate(ctx context.Context, id string) error
	HardDeletePrompt(ctx context.Context, id string) error

	// Copilot Chat operations
	CreateCopilotChat(ctx context.Context, chat *models.CopilotChat) error
	GetCopilotChatByID(ctx context.Context, chatID string) (*models.CopilotChat, error)
	GetCopilotChatsByWorkspaceID(ctx context.Context, workspaceID string, page int, limit int) ([]models.CopilotChat, int, error)
	AdminGetCopilotChats(
		ctx context.Context,
		page int,
		limit int,
		order string,
		search string,
		workspaceID string,
		organizationID string,
		userID string,
		includeDeleted bool,
	) ([]models.CopilotChat, int, error)
	UpdateCopilotChat(ctx context.Context, chatID string, updates map[string]interface{}) error
	DeleteCopilotChat(ctx context.Context, chatID string) error

	// Copilot Message operations
	CreateCopilotMessage(ctx context.Context, message *models.CopilotMessage) error
	GetCopilotMessagesByChatID(ctx context.Context, chatID string, page int, limit int) ([]models.CopilotMessage, int, error)
	AdminGetCopilotMessagesByChatID(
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
	) ([]models.CopilotMessage, int, error)
	BulkCreateCopilotMessages(ctx context.Context, messages []models.CopilotMessage) error
	// SaveStateSnapshot writes the encrypted state blob to the most recent AI message.
	// Empty snapshot string clears the field (NULL) — used after pipeline finalization.
	SaveStateSnapshot(ctx context.Context, chatID string, snapshot string) error

	// Column soft-delete & restore (30-day window)
	GetDeletedColumnsByTableID(ctx context.Context, tableID string, since time.Time) ([]models.TableColumn, error)
	GetColumnByIDUnscoped(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error)
	RestoreTableColumn(ctx context.Context, tableID string, columnID string) error

	// Full-table row clear (used by CSV replace mode) and normalized upsert lookup
	DeleteAllTableRows(ctx context.Context, tableID string) (int64, error)
	FindRowIDByCellValueNormalized(ctx context.Context, tableID string, columnID string, value interface{}) (string, error)

	// SuppressionList operations
	AddSuppressionEntries(ctx context.Context, entries []models.SuppressionList) error
	RemoveSuppressionEntry(ctx context.Context, workspaceID string, entryID string) error
	ListSuppressionEntries(ctx context.Context, workspaceID string, kind string) ([]models.SuppressionList, error)
	IsSuppressed(ctx context.Context, workspaceID string, kind string, value string) (bool, error)

	// TableAlertRule operations (T34: zero-credit monitors)
	CreateTableAlertRule(ctx context.Context, rule *models.TableAlertRule) error
	GetTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) (*models.TableAlertRule, error)
	ListTableAlertRules(ctx context.Context, workspaceID string, tableID string) ([]models.TableAlertRule, error)
	UpdateTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string, updates map[string]interface{}) (*models.TableAlertRule, error)
	DeleteTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) error
	RecordTableAlertRuleTrigger(ctx context.Context, workspaceID string, ruleID string, triggeredAt time.Time) error

	// TableConfigVersion operations (T41: auto-snapshots & rollback)
	CreateTableConfigVersion(ctx context.Context, version *models.TableConfigVersion) error
	ListTableConfigVersions(ctx context.Context, workspaceID string, tableID string, limit int) ([]models.TableConfigVersion, error)
	GetTableConfigVersion(ctx context.Context, workspaceID string, tableID string, versionID string) (*models.TableConfigVersion, error)
	GetLatestTableConfigVersionNumber(ctx context.Context, workspaceID string, tableID string) (int, error)

	// WorkspaceFunction operations (T41: reusable subworkflows)
	CreateWorkspaceFunction(ctx context.Context, fn *models.WorkspaceFunction) error
	GetWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) (*models.WorkspaceFunction, error)
	GetWorkspaceFunctionBySlug(ctx context.Context, workspaceID string, slug string) (*models.WorkspaceFunction, error)
	ListWorkspaceFunctions(ctx context.Context, workspaceID string) ([]models.WorkspaceFunction, error)
	UpdateWorkspaceFunction(ctx context.Context, workspaceID string, fnID string, updates map[string]interface{}) (*models.WorkspaceFunction, error)
	DeleteWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) error
}

// AgentAccessRepository stores agent grants and their tokens. Tokens are looked up by their
// SHA-256 hex digest through a unique index; the plaintext never reaches this layer.
type AgentAccessRepository interface {
	// CreatePersonalToken inserts a personal grant and its token in one transaction. It
	// returns ErrAgentTokenLimit when the user already holds maxLive live personal grants.
	CreatePersonalToken(ctx context.Context, grant *models.AgentGrant, token *models.AgentToken, maxLive int, now time.Time) error
	// ListPersonalTokensByUser returns the user's personal grants, newest first.
	ListPersonalTokensByUser(ctx context.Context, userID string) ([]models.PersonalAgentToken, error)
	// ListPersonalTokensByWorkspace returns every personal grant in a workspace, newest first.
	ListPersonalTokensByWorkspace(ctx context.Context, workspaceID string) ([]models.PersonalAgentToken, error)
	// GetPersonalToken returns one personal grant and its token, or nil when it does not exist.
	GetPersonalToken(ctx context.Context, grantID string) (*models.PersonalAgentToken, error)
	// GetTokenByHash returns the token with this digest and its grant, or nil when none exists.
	GetTokenByHash(ctx context.Context, tokenHash string) (*models.PersonalAgentToken, error)
	// IsGrantLive reports whether a grant exists, is not revoked and has not expired. It is
	// a primary-key read, done on every token request so a revoke is never undone by a cache.
	IsGrantLive(ctx context.Context, grantID string, now time.Time) (bool, error)
	// RevokeGrant marks a live grant revoked; it reports false when it was already revoked.
	RevokeGrant(ctx context.Context, grantID, revokedBy, reason string, now time.Time) (bool, error)
	// TouchTokenUsage records the last use of a token and its grant. firstUse is true when the
	// token had never been used before.
	TouchTokenUsage(ctx context.Context, tokenID, grantID, ip string, now time.Time) (firstUse bool, err error)
}
