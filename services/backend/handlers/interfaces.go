package handlers

import "github.com/gin-gonic/gin"

// Handler defines all HTTP handler methods
type Handler interface {
	// Health check
	HealthCheck(ctx *gin.Context)

	// Public deployment capabilities
	GetPublicConfig(ctx *gin.Context)

	// User endpoints
	GetMe(ctx *gin.Context)
	UpdateMe(ctx *gin.Context)
	GetPendingInvites(ctx *gin.Context)
	GetOrganizationByID(ctx *gin.Context)
	UpdateOrganization(ctx *gin.Context)
	GetUserWorkspacesByEmail(ctx *gin.Context)

	// Auth endpoints
	AuthWithClerk(ctx *gin.Context)
	ClerkWebhook(ctx *gin.Context)
	LocalSignup(ctx *gin.Context)
	LocalLogin(ctx *gin.Context)
	LocalLogout(ctx *gin.Context)
	LocalChangePassword(ctx *gin.Context)
	LocalForgotPassword(ctx *gin.Context)
	LocalResetPassword(ctx *gin.Context)
	LocalVerifyEmail(ctx *gin.Context)
	LocalResendVerifyEmail(ctx *gin.Context)
	CreateUserWithActivation(ctx *gin.Context)

	// Feature flag webhook
	GrowthBookWebhook(ctx *gin.Context)
	GetTemplateForAdmin(ctx *gin.Context)

	// Table endpoints
	CreateTable(ctx *gin.Context)
	GetTable(ctx *gin.Context)
	GetTableData(ctx *gin.Context)
	GetTableStatus(ctx *gin.Context)
	UpdateTable(ctx *gin.Context)
	DuplicateTable(ctx *gin.Context)
	UpdateCell(ctx *gin.Context)
	SetCellManualOverride(ctx *gin.Context)
	UpdateCellsBulk(ctx *gin.Context)
	GetRowHistory(ctx *gin.Context)
	AddRowsToTable(ctx *gin.Context)
	RunTable(ctx *gin.Context)
	TestAI(ctx *gin.Context)
	CancelTableJobs(ctx *gin.Context)
	RunEstimate(ctx *gin.Context)
	GetActiveJobs(ctx *gin.Context)
	GetColumnStats(ctx *gin.Context)

	// Workspace CRUD endpoints
	CreateWorkspace(ctx *gin.Context)
	GetUserWorkspaces(ctx *gin.Context)
	GetWorkspaceByID(ctx *gin.Context)
	GetWorkspacePricing(ctx *gin.Context)
	CheckWorkspaceSlug(ctx *gin.Context)
	UpdateWorkspace(ctx *gin.Context)
	DeleteWorkspace(ctx *gin.Context)
	GetMilestoneProgress(ctx *gin.Context)

	// Workspace member/invite endpoints
	InviteUserToWorkspace(ctx *gin.Context)
	GetWorkspaceInvites(ctx *gin.Context)
	JoinWorkspace(ctx *gin.Context)
	AcceptInvite(ctx *gin.Context)
	DeclineInvite(ctx *gin.Context)
	LookupInvite(ctx *gin.Context)
	UndoInviteDecline(ctx *gin.Context)
	CancelInvite(ctx *gin.Context)
	RegenerateInviteLink(ctx *gin.Context)
	GetWorkspaceMembers(ctx *gin.Context)
	UpdateMemberRole(ctx *gin.Context)
	RemoveMember(ctx *gin.Context)

	// Workspace table operation endpoints
	GetWorkspaceTables(ctx *gin.Context)
	DeleteTableFromWorkspace(ctx *gin.Context)
	DeleteTableColumnFromWorkspace(ctx *gin.Context)
	ListDeletedTableColumns(ctx *gin.Context)
	RestoreTableColumn(ctx *gin.Context)
	DedupeTable(ctx *gin.Context)
	ListSuppressionEntries(ctx *gin.Context)
	AddSuppressionEntries(ctx *gin.Context)
	RemoveSuppressionEntry(ctx *gin.Context)
	RestoreTableInWorkspace(ctx *gin.Context)
	ListRuns(ctx *gin.Context)
	ListTrash(ctx *gin.Context)
	RestoreWorkbook(ctx *gin.Context)
	GetActionFillRates(ctx *gin.Context)
	DeleteTableRowsFromWorkspace(ctx *gin.Context)

	// Table column endpoints
	CreateTableColumn(ctx *gin.Context)
	UpdateTableColumn(ctx *gin.Context)
	GetTableColumnConfig(ctx *gin.Context)
	BulkUpdateColumnVisibility(ctx *gin.Context)

	// Formula endpoints
	ValidateFormula(ctx *gin.Context)
	GenerateFormula(ctx *gin.Context)

	// Onboarding endpoints
	GetQuestionnaire(ctx *gin.Context)
	SubmitAnswer(ctx *gin.Context)
	PostOnboardingMemory(ctx *gin.Context)

	// Action registry endpoints
	GetActions(ctx *gin.Context)
	GetActionByID(ctx *gin.Context)
	RecommendColumns(ctx *gin.Context)
	GetChoices(ctx *gin.Context)

	// Import endpoints
	UploadCSV(ctx *gin.Context)
	CreateImport(ctx *gin.Context)
	PreviewClayImport(ctx *gin.Context)
	CheckCSVParity(ctx *gin.Context)

	// Export endpoints
	CreateExport(ctx *gin.Context)
	GetExport(ctx *gin.Context)

	// Package endpoints
	GetPackages(ctx *gin.Context)
	GetPackageForAdmin(ctx *gin.Context)
	GetPublicPackages(ctx *gin.Context)
	CreatePackage(ctx *gin.Context)
	GeneratePackage(ctx *gin.Context)
	UpdatePackage(ctx *gin.Context)
	AIEditPackage(ctx *gin.Context)

	// Template endpoints
	GetTemplates(ctx *gin.Context)
	GetTemplate(ctx *gin.Context)
	GetTemplatePreview(ctx *gin.Context)
	CloneTemplate(ctx *gin.Context)
	CreateTemplate(ctx *gin.Context)
	RefreshTemplatePreview(ctx *gin.Context)
	DeleteTemplate(ctx *gin.Context)
	SaveTableAsTemplate(ctx *gin.Context)
	UpdateTemplateMetadata(ctx *gin.Context)

	// Custom function endpoints
	CleanDomain(ctx *gin.Context)
	PredictGender(ctx *gin.Context)
	EncodeURIComponents(ctx *gin.Context)
	CountOccurrences(ctx *gin.Context)
	FindSitemapURLs(ctx *gin.Context)
	NormalizeDeduplicateList(ctx *gin.Context)
	IdentifyEmailType(ctx *gin.Context)
	ExtractURLsEmails(ctx *gin.Context)
	NormalizePhoneNumber(ctx *gin.Context)
	NormalizeCompanyName(ctx *gin.Context)
	RemoveExtraWhitespace(ctx *gin.Context)
	FormatDateTime(ctx *gin.Context)
	FindRedirectPage(ctx *gin.Context)
	DistributeLeadsRoundRobin(ctx *gin.Context)

	// Webhook endpoints
	ListWebhooks(ctx *gin.Context)
	GetWebhook(ctx *gin.Context)
	CreateWebhook(ctx *gin.Context)
	UpdateWebhook(ctx *gin.Context)
	DeleteWebhook(ctx *gin.Context)
	GetWebhookEvents(ctx *gin.Context)
	ReplayWebhookEvent(ctx *gin.Context)
	ListWebhookPresets(ctx *gin.Context)
	IngestWebhook(ctx *gin.Context)

	// Scheduled job endpoints
	CreateScheduledJob(ctx *gin.Context)
	GetScheduledJob(ctx *gin.Context)
	ListScheduledJobs(ctx *gin.Context)
	UpdateScheduledJob(ctx *gin.Context)
	DeleteScheduledJob(ctx *gin.Context)
	GetScheduledJobHistory(ctx *gin.Context)

	// Admin: workspace scheduling config
	UpdateWorkspaceSchedulingConfig(ctx *gin.Context)

	// Admin: user and workspace management
	AdminDeleteUser(ctx *gin.Context)
	AdminResetUserPassword(ctx *gin.Context)
	AdminChangeUserEmail(ctx *gin.Context)
	AdminDeleteWorkspace(ctx *gin.Context)
	AdminListUsers(ctx *gin.Context)
	AdminListWorkspaces(ctx *gin.Context)
	AdminListAuditLogs(ctx *gin.Context)
	AdminGetUpdateStatus(ctx *gin.Context)
	AdminGetWorkspace(ctx *gin.Context)
	AdminGetCopilotMessages(ctx *gin.Context)
	AdminGetCopilotChats(ctx *gin.Context)

	// Admin: waterfall template CRUD
	CreateWaterfallTemplateAdmin(ctx *gin.Context)
	UpdateWaterfallTemplateAdmin(ctx *gin.Context)

	// Integration endpoints (works with any ActionPackage that has auth config)
	GetIntegrationProviders(ctx *gin.Context)
	GetIntegrationActions(ctx *gin.Context)
	InitiateIntegrationOAuth(ctx *gin.Context)
	StartIntegrationOAuth(ctx *gin.Context)
	IntegrationOAuthCallback(ctx *gin.Context)
	IntegrationComposioCallback(ctx *gin.Context)
	ConnectIntegrationWithAPIKey(ctx *gin.Context)
	GetIntegrationConnections(ctx *gin.Context)
	DisconnectIntegration(ctx *gin.Context)
	ReplaceIntegrationAPIKey(ctx *gin.Context)
	RefreshIntegrationToken(ctx *gin.Context)
	TestIntegrationConnection(ctx *gin.Context)
	TestProviderKey(ctx *gin.Context)
	GetKeyDependents(ctx *gin.Context)

	// AI Model endpoints
	ListAIModels(ctx *gin.Context)

	// Prompt endpoints
	ListPrompts(ctx *gin.Context)
	GetPrompt(ctx *gin.Context)
	CreatePrompt(ctx *gin.Context)
	UpdatePrompt(ctx *gin.Context)
	DeletePrompt(ctx *gin.Context)
	GeneratePrompt(ctx *gin.Context)

	// Favorite endpoints
	ToggleFavorite(ctx *gin.Context)

	// Action Generator endpoints
	GenerateAction(ctx *gin.Context)
	EditActionJson(ctx *gin.Context)
	SaveAction(ctx *gin.Context)
	GetActionForAdmin(ctx *gin.Context)
	UpdateAction(ctx *gin.Context)
	ValidateAction(ctx *gin.Context)
	CloneAction(ctx *gin.Context)
	BatchGenerateActions(ctx *gin.Context)
	ExecuteCurl(ctx *gin.Context)
	TestAction(ctx *gin.Context)

	//Audit Log endpoints
	GetAuditLogs(ctx *gin.Context)

	// Waterfall template endpoints
	GetWaterfallTemplates(ctx *gin.Context)
	GetWaterfallTemplate(ctx *gin.Context)

	// Waterfall group endpoints
	CreateWaterfallGroup(ctx *gin.Context)
	GetWaterfallGroup(ctx *gin.Context)
	UpdateWaterfallGroup(ctx *gin.Context)
	DeleteWaterfallGroup(ctx *gin.Context)
	SaveWaterfallAsTemplate(ctx *gin.Context)

	// Copilot chat endpoints
	CreateChat(ctx *gin.Context)
	QueryChat(ctx *gin.Context)
	GetChats(ctx *gin.Context)
	GetMessages(ctx *gin.Context)
	UpdateChat(ctx *gin.Context)
	DeleteChat(ctx *gin.Context)
	GetSuggestions(ctx *gin.Context)

	GetSubscriptionStatus(ctx *gin.Context)

	// Provider webhook callback endpoint (no auth — called by external providers)
	ProviderWebhookCallback(ctx *gin.Context)

	// Workbook endpoints
	CreateWorkbook(ctx *gin.Context)
	GetWorkbook(ctx *gin.Context)
	ListWorkspaceWorkbooks(ctx *gin.Context)
	UpdateWorkbook(ctx *gin.Context)
	BulkDeleteWorkbooks(ctx *gin.Context)
	ReorderWorkbookTables(ctx *gin.Context)
	GetWorkbookGraph(ctx *gin.Context)

	// Agency WorkbookMember RBAC, cross-workspace clone & client handover
	ListWorkbookMembers(ctx *gin.Context)
	UpsertWorkbookMember(ctx *gin.Context)
	UpdateWorkbookMemberRole(ctx *gin.Context)
	DeleteWorkbookMember(ctx *gin.Context)
	CloneWorkbook(ctx *gin.Context)
	HandoverWorkbook(ctx *gin.Context)

	// Table view endpoints
	ListTableViews(ctx *gin.Context)
	CreateTableView(ctx *gin.Context)
	UpdateTableView(ctx *gin.Context)
	DeleteTableView(ctx *gin.Context)
	CopyColumnsFromTable(ctx *gin.Context)

	// In-app notification feed endpoints
	ListNotifications(ctx *gin.Context)
	GetUnreadNotificationCount(ctx *gin.Context)
	MarkNotificationsRead(ctx *gin.Context)
	MarkAllNotificationsRead(ctx *gin.Context)
	UndoMarkAllNotificationsRead(ctx *gin.Context)

	// CRM two-way sync endpoints (HubSpot)
	GetTableCRMSync(ctx *gin.Context)
	CreateTableCRMSync(ctx *gin.Context)
	UpdateTableCRMSync(ctx *gin.Context)
	DeleteTableCRMSync(ctx *gin.Context)
	RunTableCRMSync(ctx *gin.Context)
	HubSpotWebhook(ctx *gin.Context)

	// Portable integration bundle export/import endpoints
	ExportBundle(ctx *gin.Context)
	ImportBundle(ctx *gin.Context)

	// T34: Zero-credit TableAlertRule endpoints
	CreateTableAlertRule(ctx *gin.Context)
	ListTableAlertRules(ctx *gin.Context)
	UpdateTableAlertRule(ctx *gin.Context)
	DeleteTableAlertRule(ctx *gin.Context)
	EvaluateTableAlertRules(ctx *gin.Context)

	// T42: Synchronous /enrich endpoint
	EnrichTableSync(ctx *gin.Context)

	// T41: TableConfigVersion & WorkspaceFunction endpoints
	ListTableConfigVersions(ctx *gin.Context)
	SnapshotTableConfig(ctx *gin.Context)
	RollbackTableConfig(ctx *gin.Context)
	CreateWorkspaceFunction(ctx *gin.Context)
	ListWorkspaceFunctions(ctx *gin.Context)
	GetWorkspaceFunction(ctx *gin.Context)
	UpdateWorkspaceFunction(ctx *gin.Context)
	DeleteWorkspaceFunction(ctx *gin.Context)
}
