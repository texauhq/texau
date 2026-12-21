package services

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
)

// SchedulerClient defines the interface for scheduling operations
// This interface is implemented by scheduler.SchedulerService
type SchedulerClient interface {
	// ScheduleJob schedules a job based on its mode (once or interval)
	ScheduleJob(ctx context.Context, job *models.ScheduledJob, organizationID string) error
	// CancelJob cancels a scheduled job
	CancelJob(ctx context.Context, job *models.ScheduledJob) error
	// RescheduleJob cancels existing schedule and creates new one
	RescheduleJob(ctx context.Context, job *models.ScheduledJob, organizationID string) error
	// PauseJob pauses a scheduled job (cancels pending tasks)
	PauseJob(ctx context.Context, job *models.ScheduledJob) error
	// ResumeJob resumes a paused scheduled job
	ResumeJob(ctx context.Context, job *models.ScheduledJob, organizationID string) error
	// ScheduleInviteReminders schedules 48h and 5-day reminder emails for an invite
	ScheduleInviteReminders(ctx context.Context, inviteID, workspaceID string) error
}

// Service defines all business logic operations
type Service interface {
	BillingService

	// AgentColumnInsights derives what a personal access token may see about each column:
	// whether it may use it, why not, auto-run, and same-table dependencies.
	AgentColumnInsights(ctx context.Context, cols []models.TableColumn) map[string]responses.AgentColumnInfo

	// Update check (self-host only)
	RefreshUpdateStatus(ctx context.Context) error
	GetUpdateStatus(ctx context.Context) (UpdateStatus, error)

	// User operations
	GetUserDataWithWorkspaces(ctx context.Context, userID string) (*responses.GetMeResponse, error)
	GetOrganizationByID(ctx context.Context, userID, id string) (*models.Organization, error)
	UpdateOrganization(ctx context.Context, userID, id string, req *requests.UpdateOrganizationRequest) (*models.Organization, error)
	UpdateUser(ctx context.Context, userID string, firstName string, lastName string, isOnboarded bool, onboardingAnswers map[string]interface{}) error
	TrackOnboardingCompleted(ctx context.Context, userID string, answers map[string]interface{}) error
	GetPendingInvites(ctx context.Context, email string) ([]models.WorkspaceInvite, error)
	GetWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error)
	GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]models.Workspace, error)
	GetAvailableWorkspaces(ctx context.Context, userID string) ([]models.Workspace, error)

	// Auth operations with Clerk
	VerifyClerkToken(ctx context.Context, token string) (string, error)

	// Local auth (AUTH_PROVIDER=local)
	VerifyLocalToken(ctx context.Context, token string) (string, error)
	LocalSignup(ctx context.Context, req *requests.LocalSignupRequest) (*responses.LocalAuthResponse, error)
	LocalLogin(ctx context.Context, req *requests.LocalLoginRequest) (*responses.LocalAuthResponse, error)
	LocalLogout(ctx context.Context, token string) error
	LocalChangePassword(ctx context.Context, userID, currentPassword, newPassword string) (*responses.LocalAuthResponse, error)
	SignupOpen(ctx context.Context) (bool, error)
	LocalForgotPassword(ctx context.Context, email string) error
	LocalResetPassword(ctx context.Context, token, password string) error
	LocalVerifyEmail(ctx context.Context, token string) error
	SendLocalVerifyEmail(ctx context.Context, userID string) error
	AuthWithClerk(ctx context.Context, token string, firstName, lastName string) (map[string]interface{}, error)
	HandleClerkWebhook(ctx context.Context, eventType string, data map[string]interface{}) error
	SoftDeleteUserByClerkID(ctx context.Context, clerkUserID string) error

	// User creation with activation
	CreateUserWithActivation(ctx context.Context, req *requests.CreateUserWithActivationRequest) (map[string]interface{}, error)

	// Admin operations
	AdminDeleteUser(ctx context.Context, userID string) error
	AdminResetUserPassword(ctx context.Context, userID, password string) (*responses.AdminResetPasswordResponse, error)
	AdminChangeUserEmail(ctx context.Context, userID, email string) (*responses.AdminChangeEmailResponse, error)
	AdminDeleteWorkspace(ctx context.Context, workspaceID string) error
	AdminListUsers(ctx context.Context, search string, page int, limit int) (map[string]interface{}, error)
	AdminListWorkspaces(ctx context.Context, search string, page int, limit int) (map[string]interface{}, error)
	AdminGetWorkspace(ctx context.Context, workspaceID string) (map[string]interface{}, error)
	AdminGetCopilotMessages(ctx context.Context, chatID string, req *requests.AdminGetCopilotMessagesRequest) (map[string]interface{}, error)
	AdminGetCopilotChats(ctx context.Context, req *requests.AdminGetCopilotChatsRequest) (map[string]interface{}, error)

	// Table operations
	CreateTable(ctx context.Context, table *models.TableInstance) error
	CheckTableQuota(ctx context.Context, workspaceID string) error
	CheckWorkbookQuota(ctx context.Context, workspaceID string) error
	GetTableByID(ctx context.Context, tableID string, workspaceID string) (*models.TableInstance, error)
	GetTableByIDWithFlags(ctx context.Context, tableID string, workspaceID string) (*models.TableInstance, error)
	GetTableData(ctx context.Context, tableID string, workspaceID string, page int, limit int, filter map[string]interface{}, search string, sortBy string, sortOrder string) (map[string]interface{}, error)
	GetTableDataKeyset(ctx context.Context, tableID string, workspaceID string, cursorCreatedAt *time.Time, cursorID string, limit int) (map[string]interface{}, error)
	UpdateTable(ctx context.Context, tableID string, workspaceID string, updates map[string]interface{}) (*models.TableInstance, error)
	DuplicateTable(ctx context.Context, tableID string, workspaceID string, userID string) (*models.TableInstance, error)
	UpdateCell(ctx context.Context, tableID string, workspaceID string, userID string, organizationID string, rowID string, columnID string, value interface{}, onlyUpdatedCell bool) (map[string]interface{}, error)
	UpdateCellWithOverride(ctx context.Context, tableID string, workspaceID string, userID string, organizationID string, rowID string, columnID string, value interface{}, onlyUpdatedCell bool, isManualOverride *bool) (map[string]interface{}, error)
	SetCellManualOverride(ctx context.Context, tableID string, workspaceID string, userID string, rowID string, columnID string, isManualOverride bool, onlyUpdatedCell bool) (map[string]interface{}, error)
	BulkUpdateCells(ctx context.Context, tableID string, workspaceID string, userID string, organizationID string, req *requests.BulkUpdateCellsRequest) (*responses.BulkUpdateCellsResponse, error)
	GetRowHistory(ctx context.Context, tableID string, workspaceID string, rowID string, page int, limit int) (*responses.RowHistoryResponse, error)
	PruneCellHistory(ctx context.Context) (int64, error)
	GetStatus(ctx context.Context, tableID string, workspaceID string, userID string, targetType string, rowIDs []string, cellID string, columnID string, jobID string) (map[string]interface{}, error)

	// Table row operations
	AddRowsToTable(ctx context.Context, tableID string, workspaceID string, userID string, req requests.CreateTableRowRequest, maxRows int) ([]models.TableRow, error)

	// Table execution operations
	RunTable(ctx context.Context, tableID string, userID string, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error)
	TestAI(ctx context.Context, workspaceID string, tableID string, req *requests.TestAIRequest) (*responses.TestAIResponse, error)
	CancelTableJobs(ctx context.Context, tableID string, workspaceID string, jobID string) (int, error)
	EstimateRun(ctx context.Context, tableID string, workspaceID string, req *requests.RunEstimateRequest) (*responses.RunEstimateResponse, error)
	GetActiveJobs(ctx context.Context, tableID string, workspaceID string) (*responses.ActiveJobsResponse, error)
	GetColumnStats(ctx context.Context, tableID string, workspaceID string) (*responses.ColumnStatsResponse, error)

	// Workspace operations
	CreateWorkspace(ctx context.Context, userID string, userEmail string, req *requests.CreateWorkspaceRequest) (*responses.CreateWorkspaceResult, error)
	GetUserWorkspaces(ctx context.Context, userID string) ([]map[string]interface{}, error)
	RecordWorkspaceOpened(ctx context.Context, userID, workspaceID string)
	AddWorkspaceListMeta(ctx context.Context, userID string, workspaces []responses.SimpleWorkspaceResponse)
	WorkspaceSlugStatus(ctx context.Context, slug string) (string, error)
	GetWorkspaceByIDOnly(ctx context.Context, workspaceID string) (*models.Workspace, error)
	UpdateWorkspace(ctx context.Context, workspaceID string, req *requests.UpdateWorkspaceRequest) (*models.Workspace, error)
	DeleteWorkspace(ctx context.Context, workspaceID string, userID string) error
	GetWorkspaceTables(ctx context.Context, workspaceID string, page int, limit int, userID string, search string, workbookID string, sortBy string, sortOrder string) (map[string]interface{}, error)
	DeleteTableFromWorkspace(ctx context.Context, workspaceID string, tableID string, userID string, hard bool) (map[string]interface{}, error)
	DeleteTableColumnFromWorkspace(ctx context.Context, workspaceID string, tableID string, columnID string, mode string) (map[string]interface{}, error)
	RestoreTableInWorkspace(ctx context.Context, workspaceID string, tableID string) (*models.TableInstance, error)
	ListRuns(ctx context.Context, workspaceID string, f models.RunLogFilter) ([]models.RunLogEntry, int, error)
	ListTrash(ctx context.Context, workspaceID string) ([]models.TrashItem, error)
	RestoreWorkbook(ctx context.Context, workspaceID, workbookID string) (*models.Workbook, error)
	GetActionFillRates(ctx context.Context, workspaceID, scope string) ([]models.ActionFillRate, error)
	DeleteTableRowsFromWorkspace(ctx context.Context, workspaceID string, tableID string, sel *requests.RowSelection) (map[string]interface{}, error)

	// Workspace member operations
	InviteUserToWorkspace(ctx context.Context, workspaceID string, req *requests.InviteUserRequest, inviterID string, inviterEmail string) (*responses.InviteCreatedResponse, error)
	GetWorkspaceInvites(ctx context.Context, workspaceID string) ([]models.WorkspaceInvite, error)
	JoinWorkspace(ctx context.Context, workspaceID string, userID string) error
	AcceptInvite(ctx context.Context, inviteID string, userID string, userEmail string) error
	DeclineInvite(ctx context.Context, inviteID string, userEmail string) error
	LookupInvite(ctx context.Context, token string) (*responses.InviteLookupResponse, error)
	IssueInviteDeclineUndoToken(ctx context.Context, userID, inviteID string) (string, error)
	UndoInviteDecline(ctx context.Context, userID, token string) error
	CancelInvite(ctx context.Context, workspaceID string, inviteID string, userID string) error
	RegenerateInviteLink(ctx context.Context, workspaceID, inviteID, userID string) (*responses.InviteCreatedResponse, error)
	SendInviteReminderEmail(ctx context.Context, inviteID string, isFinal bool) error
	GetWorkspaceMembers(ctx context.Context, workspaceID string, page, limit int, search string) (map[string]interface{}, error)
	UpdateMemberRole(ctx context.Context, workspaceID string, memberID string, role models.WorkspaceRole, requesterUserID string) (*models.WorkspaceMember, error)
	RemoveMember(ctx context.Context, workspaceID string, memberID string) error

	// Table column operations
	CreateTableColumn(ctx context.Context, tableID string, workspaceID string, req *requests.CreateColumnRequest) (*models.TableColumn, error)
	UpdateTableColumn(ctx context.Context, tableID string, workspaceID string, columnID string, req *requests.UpdateColumnRequest) (*models.TableColumn, error)
	GetTableColumnConfig(ctx context.Context, tableID string, workspaceID string, columnID string) (*models.TableColumn, error)
	BulkUpdateColumnVisibility(ctx context.Context, tableID string, workspaceID string, req *requests.BulkUpdateColumnVisibilityRequest) error

	// Formula validation operations
	ValidateFormula(ctx context.Context, tableID string, workspaceID string, formula string) (*responses.FormulaValidationResponse, error)

	// Onboarding operations
	GetUserOnboardingAnswers(ctx context.Context, userID string) ([]models.UserOnboardingAnswer, error)
	SubmitOnboardingAnswer(ctx context.Context, userID string, questionID string, req *requests.SubmitAnswerRequest) (*models.UserOnboardingAnswer, error)
	PushOnboardingMemory(ctx context.Context, userID, workspaceID string, req *requests.OnboardingMemoryRequest) (bool, error)

	// Action registry operations
	GetAllActions(ctx context.Context, req *requests.GetActionsRequest) ([]models.ActionRegistry, int, error)
	GetAllActionsWithSuggestions(ctx context.Context, req *requests.GetActionsRequest) (*ActionListResult, error)
	GetActionByID(ctx context.Context, actionID string) (*models.ActionRegistry, error)
	RecommendColumns(ctx context.Context, actionID string, req *requests.RecommendColumnsRequest) (*responses.RecommendColumnsResponse, error)
	GetChoices(ctx context.Context, workspaceID, actionID, paramName, accountID string) ([]byte, error)

	// Import operations
	ValidateAndUploadCSV(ctx context.Context, fileBuffer []byte, filename string, mimetype string, workspaceID string, maxRows int) (*responses.UploadCSVResponse, error)
	EnqueueImportJob(ctx context.Context, req *requests.CreateImportRequest, userID string) (*responses.CreateImportResponse, error)
	HandleImportMessage(ctx context.Context, payload *events.CSVImportPayload) error
	PreviewClayImport(ctx context.Context, req ClayTableImportRequest) (*ClayImportMappingResult, error)
	CompareCSVParity(ctx context.Context, sourceCSV, targetCSV []byte, opts CSVParityOptions) (*CSVParityReport, error)

	// Export operations
	CreateExportCSVJob(ctx context.Context, req requests.CreateExportRequest) (*models.ExportCSVJob, error)
	GetExportCSVJob(ctx context.Context, exportID, workspaceID, userID string) (*models.ExportCSVJob, error)

	// Package operations
	GetAllPackages(ctx context.Context, req *requests.GetPackagesRequest) (*responses.GetPackagesResponse, error)
	GetPackageByID(ctx context.Context, packageID string) (*responses.PackageResponse, error)
	CreatePackage(ctx context.Context, req *requests.CreatePackageRequest) (*responses.CreatePackageResponse, error)
	GeneratePackage(ctx context.Context, req *requests.GeneratePackageRequest) (*responses.GeneratePackageResponse, error)
	UpdatePackage(ctx context.Context, packageID string, req *requests.UpdatePackageRequest) (*responses.UpdatePackageResponse, error)
	AIEditPackage(ctx context.Context, packageID string, req *requests.AIEditPackageRequest) (*responses.AIEditPackageResponse, error)

	// Template operations
	GetTemplates(ctx context.Context, userID string, req *requests.GetTemplatesRequest) (*responses.GetTemplatesResponse, error)
	GetTemplateByID(ctx context.Context, userID string, workspaceID string, templateID string) (*responses.TemplateResponse, error)
	GetTemplatePreview(ctx context.Context, userID string, workspaceID string, templateID string) (*responses.TemplatePreviewResponse, error)
	CloneTemplateToWorkflow(ctx context.Context, userID string, templateID string, req *requests.CloneTemplateRequest) (*responses.CloneTemplateResponse, error)
	CreateTemplateWithPreview(ctx context.Context, userID, orgID string, req *requests.CreateTemplateRequest) (*responses.CreateTemplateResponse, error)
	RefreshTemplatePreview(ctx context.Context, userID string, req *requests.RefreshTemplatePreviewRequest) (*responses.RefreshTemplatePreviewResponse, error)
	SaveTableAsTemplate(ctx context.Context, userID, workspaceID, organizationID, tableID string, req *requests.SaveTableAsTemplateRequest) (*responses.SaveTableAsTemplateResponse, error)
	UpdateTemplateMetadata(ctx context.Context, userID string, templateID string, req *requests.UpdateTemplateMetadataRequest) (*responses.TemplateResponse, error)
	DeleteTemplate(ctx context.Context, userID string, templateID string, workspaceID string) error
	// Custom function operations
	CleanDomain(ctx context.Context, req *requests.CleanDomainRequest) (*responses.CleanDomainResponse, error)
	PredictGender(ctx context.Context, req *requests.PredictGenderRequest) (*responses.PredictGenderResponse, error)
	EncodeURIComponents(ctx context.Context, req *requests.EncodeURIComponentsRequest) (*responses.EncodeURIComponentsResponse, error)
	CountOccurrences(ctx context.Context, req *requests.CountOccurrencesRequest) (*responses.CountOccurrencesResponse, error)
	FindSitemapURLs(ctx context.Context, req *requests.FindSitemapURLsRequest) (*responses.FindSitemapURLsResponse, error)
	NormalizeDeduplicateList(ctx context.Context, req *requests.NormalizeDeduplicateListRequest) (*responses.NormalizeDeduplicateListResponse, error)
	IdentifyEmailType(ctx context.Context, req *requests.IdentifyEmailTypeRequest) (*responses.IdentifyEmailTypeResponse, error)
	ExtractURLsEmails(ctx context.Context, req *requests.ExtractURLsEmailsRequest) (*responses.ExtractURLsEmailsResponse, error)
	NormalizePhoneNumber(ctx context.Context, req *requests.NormalizePhoneNumberRequest) (*responses.NormalizePhoneNumberResponse, error)
	NormalizeCompanyName(ctx context.Context, req *requests.NormalizeCompanyNameRequest) (*responses.NormalizeCompanyNameResponse, error)
	RemoveExtraWhitespace(ctx context.Context, req *requests.RemoveExtraWhitespaceRequest) (*responses.RemoveExtraWhitespaceResponse, error)
	FormatDateTime(ctx context.Context, req *requests.FormatDateTimeRequest) (*responses.FormatDateTimeResponse, error)
	FindRedirectPage(ctx context.Context, req *requests.FindRedirectPageRequest) (*responses.FindRedirectPageResponse, error)
	DistributeLeadsRoundRobin(ctx context.Context, req *requests.DistributeLeadsRoundRobinRequest) (*responses.DistributeLeadsRoundRobinResponse, error)

	// Webhook operations
	GetWebhooksByWorkspace(ctx context.Context, workspaceID string, req *requests.ListWebhooksQuery) (*responses.WebhookListResponse, error)
	GetWebhookByID(ctx context.Context, workspaceID string, webhookID string) (*responses.WebhookResponse, error)
	CreateWebhook(ctx context.Context, workspaceID string, organizationID string, userID string, req *requests.CreateWebhookRequest) (*responses.WebhookResponse, error)
	UpdateWebhook(ctx context.Context, workspaceID string, webhookID string, req *requests.UpdateWebhookRequest) (*responses.WebhookResponse, error)
	DeleteWebhook(ctx context.Context, workspaceID string, webhookID string) error
	GetWebhookEvents(ctx context.Context, workspaceID string, webhookID string, req *requests.WebhookEventsQuery) (*responses.WebhookEventListResponse, error)
	ReplayWebhookEvent(ctx context.Context, workspaceID string, webhookID string, eventID string) (*responses.WebhookEventResponse, error)
	GetWebhookPresets() []WebhookPreset
	IngestWebhook(ctx context.Context, req *requests.WebhookIngestRequest) (*responses.WebhookIngestResponse, error)
	ProcessWebhookEvent(ctx context.Context, msg *events.WebhookEventPayload) error
	// FlushWebhookRuns runs every table run still waiting in the webhook batcher (shutdown)
	FlushWebhookRuns(ctx context.Context)

	// Scheduled job operations
	CreateScheduledJob(ctx context.Context, workspaceID string, userID string, req *requests.CreateScheduledJobRequest) (*models.ScheduledJob, error)
	GetScheduledJobByID(ctx context.Context, workspaceID string, scheduledJobID string) (*models.ScheduledJob, error)
	GetScheduledJobsByWorkspace(ctx context.Context, workspaceID string, req *requests.ListScheduledJobsQuery) (*responses.ScheduledJobListResponse, error)
	UpdateScheduledJob(ctx context.Context, workspaceID string, scheduledJobID string, userID string, req *requests.UpdateScheduledJobRequest) (*models.ScheduledJob, error)
	DeleteScheduledJob(ctx context.Context, workspaceID string, scheduledJobID string) error
	GetScheduledJobHistory(ctx context.Context, workspaceID string, scheduledJobID string, req *requests.ScheduledJobHistoryQuery) (*responses.ScheduledJobHistoryResponse, error)

	// Admin: workspace scheduling config override
	UpdateWorkspaceSchedulingConfig(ctx context.Context, workspaceID string, minIntervalSeconds *int, maxConcurrentSchedules *int) error

	// Integration operations (works with any ActionPackage that has auth config)
	GetIntegrationProviders(ctx context.Context, workspaceID string, category string, excludeCategory string) (*responses.IntegrationProvidersResponse, error)
	GetIntegrationActions(ctx context.Context, packageID string) (*responses.IntegrationActionsResponse, error)
	InitiateOAuthFlow(ctx context.Context, workspaceID, orgID, userID string, packageID string) (*responses.OAuthInitiateResponse, error)
	StartOAuthFlow(ctx context.Context, state, userID string) (string, error)
	HandleOAuthCallback(ctx context.Context, provider, code, state, browserState, accountsServer string) (redirectURL string, err error)
	HandleComposioCallback(ctx context.Context, state, connectedAccountID, status, browserState string) (redirectURL string, err error)
	ConnectWithAPIKey(ctx context.Context, workspaceID, orgID, userID string, req *requests.ConnectWithAPIKeyRequest) (*responses.IntegrationConnectionResponse, error)
	GetIntegrationConnections(ctx context.Context, workspaceID string, packageID string) (*responses.IntegrationConnectionListResponse, error)
	DisconnectIntegration(ctx context.Context, workspaceID, connectionID string) error
	ReplaceAPIKey(ctx context.Context, workspaceID, connectionID string, credentials map[string]string) (*responses.IntegrationConnectionResponse, error)
	RefreshIntegrationToken(ctx context.Context, workspaceID, connectionID string) (*responses.IntegrationConnectionResponse, error)
	TestIntegrationConnection(ctx context.Context, workspaceID, connectionID string) (*responses.TestConnectionResponse, error)
	TestProviderKey(ctx context.Context, packageRef string, credentials map[string]string) (*responses.KeyTestResponse, error)
	TestSavedKey(ctx context.Context, userID, workspaceID, connectionID string) (*responses.KeyTestResponse, error)
	GetKeyDependents(ctx context.Context, workspaceID, keyID string) (*responses.KeyDependentsResponse, error)
	GetIntegrationCredentials(ctx context.Context, workspaceID, packageID string) (*clients.CrmCredentials, error)

	// AI Model operations
	GetAllActiveAIModels(ctx context.Context) (*responses.AIModelListResponse, error)

	// Prompt operations
	GetPromptsByWorkspace(ctx context.Context, workspaceID string, userID string, req *requests.ListPromptsQuery) (*responses.PromptListResponse, error)
	GetPromptByID(ctx context.Context, workspaceID string, promptID string) (*responses.PromptResponse, error)
	CreatePrompt(ctx context.Context, workspaceID string, userID string, req *requests.CreatePromptRequest) (*responses.PromptResponse, error)
	UpdatePrompt(ctx context.Context, workspaceID string, promptID string, userID string, req *requests.UpdatePromptRequest) (*responses.PromptResponse, error)
	DeletePrompt(ctx context.Context, workspaceID string, promptID string) error
	GeneratePromptFromDescription(ctx context.Context, workspaceID string, req *requests.GeneratePromptRequest) (*responses.GeneratePromptResponse, error)

	// Favorite operations
	ToggleFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) (bool, error)
	CheckIsFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) (bool, error)

	// Action Generator methods
	GenerateAction(ctx context.Context, req *requests.GenerateActionRequest) (*responses.GenerateActionResponse, error)
	EditActionJson(ctx context.Context, req *requests.EditActionJsonRequest) (*responses.EditActionJsonResponse, error)
	SaveAction(ctx context.Context, req *requests.SaveActionRequest) (*responses.SaveActionResponse, error)
	UpdateAction(ctx context.Context, actionID string, req *requests.UpdateActionRequest) (*responses.UpdateActionResponse, error)
	ValidateActionData(ctx context.Context, req *requests.ValidateActionRequest) (*responses.ValidateActionResponse, error)
	CloneAction(ctx context.Context, actionID string) (*responses.CloneActionResponse, error)
	BatchGenerateActions(ctx context.Context, req *requests.BatchGenerateActionsRequest) (*responses.BatchGenerateResponse, error)
	ExecuteCurl(ctx context.Context, req *requests.ExecuteCurlRequest) (*responses.ExecuteCurlResponse, error)
	TestAction(ctx context.Context, req *requests.TestActionRequest) (*responses.TestActionResponse, error)

	// Portable integration bundle export/import
	ExportBundle(ctx context.Context, params BundleExportParams) (*bundlevalidator.IntegrationBundle, error)
	ImportBundle(ctx context.Context, bundle *bundlevalidator.IntegrationBundle, opts BundleImportOptions) (*BundleImportResult, error)

	// gRPC operations (for inter-service communication)
	CheckAndAwardMilestone(ctx context.Context, workspaceID string, milestoneType string, metadata map[string]string) (*MilestoneResult, error)

	// Milestone progress
	GetMilestoneProgress(ctx context.Context, workspaceID string) (*responses.MilestoneProgressResponse, error)

	// Audit Log operations
	GetAuditLogs(ctx context.Context, filters map[string]interface{}, limit int, offset int) ([]models.AuditLog, int, error)

	// In-app notification feed operations
	ListNotifications(ctx context.Context, userID string, page, limit int) (*responses.NotificationListResponse, error)
	GetUnreadNotificationCount(ctx context.Context, userID string) (int, error)
	MarkNotificationsRead(ctx context.Context, userID string, auditLogIDs []string) error
	MarkAllNotificationsRead(ctx context.Context, userID string) (undoToken string, err error)
	UndoMarkAllNotificationsRead(ctx context.Context, userID, undoToken string) error

	// Waterfall template operations
	GetWaterfallTemplates(ctx context.Context, userID string, req *requests.GetWaterfallTemplatesRequest) (*responses.GetWaterfallTemplatesResponse, error)
	GetWaterfallTemplateByID(ctx context.Context, userID string, templateID string) (*responses.WaterfallTemplateResponse, error)
	SaveWaterfallAsTemplate(ctx context.Context, tableID string, workspaceID string, groupID string, userID string, organizationID string, req *requests.SaveWaterfallAsTemplateRequest) (*responses.WaterfallTemplateResponse, error)
	CreateWaterfallTemplateAdmin(ctx context.Context, userID string, req *requests.CreateWaterfallTemplateAdminRequest) (*responses.WaterfallTemplateAdminResponse, error)
	UpdateWaterfallTemplateAdmin(ctx context.Context, templateID string, req *requests.UpdateWaterfallTemplateAdminRequest) (*responses.WaterfallTemplateAdminResponse, error)

	// Waterfall group operations
	CreateWaterfallGroup(ctx context.Context, tableID string, workspaceID string, req *requests.CreateWaterfallGroupRequest) (*responses.WaterfallGroupResponse, error)
	GetWaterfallGroupByID(ctx context.Context, tableID string, workspaceID string, groupID string) (*responses.WaterfallGroupResponse, error)
	UpdateWaterfallGroup(ctx context.Context, tableID string, workspaceID string, groupID string, req *requests.UpdateWaterfallGroupRequest) (*responses.WaterfallGroupResponse, error)
	DeleteWaterfallGroup(ctx context.Context, tableID string, workspaceID string, groupID string, force bool) error

	// Workbook operations
	CreateWorkbook(ctx context.Context, req *requests.CreateWorkbookRequest, userID string) (*responses.WorkbookResponse, error)
	GetWorkbook(ctx context.Context, workbookID string, workspaceID string, userID string) (*responses.WorkbookResponse, error)
	GetWorkbookWithTables(ctx context.Context, workbookID string, workspaceID string, userID string) (*responses.WorkbookResponse, error)
	GetWorkspaceWorkbooks(ctx context.Context, workspaceID string, userID string, page int, limit int, search string, sortBy string, sortOrder string, isFavorite *bool) (*responses.WorkbookListResponse, error)
	UpdateWorkbook(ctx context.Context, workbookID string, workspaceID string, req *requests.UpdateWorkbookRequest, userID string) (*responses.WorkbookResponse, error)
	BulkDeleteWorkbooks(ctx context.Context, workbookIDs []string, workspaceID string) error
	ReorderWorkbookTables(ctx context.Context, workbookID string, workspaceID string, req *requests.ReorderWorkbookTablesRequest) error
	GetWorkbookGraph(ctx context.Context, workbookID string, workspaceID string) (*responses.WorkbookGraphResponse, error)

	// Agency WorkbookMember RBAC, cross-workspace clone & client handover
	GetEffectiveWorkbookRole(ctx context.Context, workbookID, workspaceID, userID string, workspaceRole models.WorkspaceRole) (models.WorkspaceRole, error)
	ListWorkbookMembers(ctx context.Context, workbookID, workspaceID, actorUserID string, actorWorkspaceRole models.WorkspaceRole) ([]models.WorkbookMember, error)
	UpsertWorkbookMember(ctx context.Context, workbookID, workspaceID, actorUserID string, actorWorkspaceRole models.WorkspaceRole, req *requests.UpsertWorkbookMemberRequest) (*models.WorkbookMember, error)
	UpdateWorkbookMemberRole(ctx context.Context, workbookID, workspaceID, actorUserID string, actorWorkspaceRole models.WorkspaceRole, targetUserID string, req *requests.UpdateWorkbookMemberRoleRequest) (*models.WorkbookMember, error)
	DeleteWorkbookMember(ctx context.Context, workbookID, workspaceID, actorUserID string, actorWorkspaceRole models.WorkspaceRole, targetUserID string) error
	CloneWorkbook(ctx context.Context, workbookID, sourceWorkspaceID, userID string, actorWorkspaceRole models.WorkspaceRole, req *requests.CloneWorkbookRequest) (*responses.WorkbookResponse, error)
	HandoverWorkbook(ctx context.Context, workbookID, sourceWorkspaceID, actorUserID string, actorWorkspaceRole models.WorkspaceRole, req *requests.HandoverWorkbookRequest) (*responses.WorkbookResponse, error)

	// Saved table view operations (named filter+sort configs, max 3 per table)
	ListTableViews(ctx context.Context, tableID string, workspaceID string) ([]responses.TableViewResponse, error)
	CreateTableView(ctx context.Context, tableID string, req *requests.CreateTableViewRequest, userID string) (*responses.TableViewResponse, error)
	UpdateTableView(ctx context.Context, tableID string, viewID string, req *requests.UpdateTableViewRequest, userID string) (*responses.TableViewResponse, error)
	DeleteTableView(ctx context.Context, tableID string, viewID string, workspaceID string) error

	// Cross-table copy (guided table setup "Get data from existing table")
	CopyColumnsFromTable(ctx context.Context, targetTableID string, req *requests.CopyColumnsFromTableRequest, userID string) (*responses.TableResponse, error)

	// CRM two-way sync operations (HubSpot)
	GetTableCRMSync(ctx context.Context, workspaceID, tableID string) (*CRMSyncConfig, error)
	CreateTableCRMSync(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error)
	UpdateTableCRMSync(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error)
	DeleteTableCRMSync(ctx context.Context, workspaceID, tableID string) error
	RunTableCRMSync(ctx context.Context, workspaceID, tableID string) (*CRMSyncRunResult, error)
	// RunCRMSyncPoll runs every active CRM sync config (periodic 15-minute poll).
	RunCRMSyncPoll(ctx context.Context) error
	ProcessHubSpotWebhook(ctx context.Context, method, uri string, body []byte, timestampHeader, signatureHeader string) (*HubSpotWebhookProcessResult, error)
}

// BillingService defines all billing business logic operations.
type BillingService interface {
	GetSubscriptionStatus(ctx context.Context, workspaceID string) (*responses.SubscriptionStatusResponse, error)
	PruneExpiredRawLogs(ctx context.Context) error
	MeterWorkspaceStorageBytes(ctx context.Context) error

	// ─── Data hygiene: column restore, dedupe & suppression ─────────────────
	ListDeletedTableColumns(ctx context.Context, workspaceID, tableID string) ([]models.TableColumn, error)
	RestoreTableColumn(ctx context.Context, workspaceID, tableID, columnID string) (*models.TableColumn, error)
	DedupeTable(ctx context.Context, req DedupeTableRequest) (*DedupeTableResult, error)
	AddSuppressionEntries(ctx context.Context, workspaceID, userID string, entries []SuppressionEntryInput) error
	ListSuppressionEntries(ctx context.Context, workspaceID, kind string) ([]models.SuppressionList, error)
	RemoveSuppressionEntry(ctx context.Context, workspaceID, entryID string) error
	IsSuppressedValue(ctx context.Context, workspaceID, kind, value string) (bool, error)

	// ─── T34: Monitors & zero-credit TableAlertRule ─────────────────────────
	CreateTableAlertRule(ctx context.Context, workspaceID, tableID, userID string, req *CreateTableAlertRuleRequest) (*models.TableAlertRule, error)
	ListTableAlertRules(ctx context.Context, workspaceID, tableID string) ([]models.TableAlertRule, error)
	UpdateTableAlertRule(ctx context.Context, workspaceID, tableID, ruleID string, req *UpdateTableAlertRuleRequest) (*models.TableAlertRule, error)
	DeleteTableAlertRule(ctx context.Context, workspaceID, tableID, ruleID string) error
	EvaluateTableAlertRules(ctx context.Context, workspaceID, tableID string, event TableAlertEvent) ([]TableAlertEvaluationResult, error)

	// ─── T42: Synchronous /enrich ───────────────────────────────────────────
	EnrichTableSync(ctx context.Context, tableID, userID, workspaceID string, req *EnrichTableSyncRequest) (*EnrichTableSyncResponse, error)

	// ─── T41: TableConfigVersion & WorkspaceFunction ────────────────────────
	SnapshotTableConfig(ctx context.Context, workspaceID, tableID, userID, reason string) (*models.TableConfigVersion, error)
	ListTableConfigVersions(ctx context.Context, workspaceID, tableID string, limit int) ([]models.TableConfigVersion, error)
	RollbackTableConfig(ctx context.Context, workspaceID, tableID, versionID, userID string) (*models.TableConfigVersion, error)

	CreateWorkspaceFunction(ctx context.Context, workspaceID, userID string, req *CreateWorkspaceFunctionRequest) (*models.WorkspaceFunction, error)
	GetWorkspaceFunction(ctx context.Context, workspaceID, fnID string) (*models.WorkspaceFunction, error)
	ListWorkspaceFunctions(ctx context.Context, workspaceID string) ([]models.WorkspaceFunction, error)
	UpdateWorkspaceFunction(ctx context.Context, workspaceID, fnID string, req *UpdateWorkspaceFunctionRequest) (*models.WorkspaceFunction, error)
	DeleteWorkspaceFunction(ctx context.Context, workspaceID, fnID string) error
}

// AgentAccessService issues, lists, revokes and authenticates personal access tokens
// (txp_ bearer tokens bound to one workspace and a set of scopes).
type AgentAccessService interface {
	// CreatePersonalToken creates a grant and its token for userID. The plaintext token is in
	// the result and nowhere else.
	CreatePersonalToken(ctx context.Context, userID string, req *requests.CreateAgentTokenRequest) (*responses.CreatedAgentTokenResponse, error)
	// ListPersonalTokens lists userID's own tokens, or with workspaceID every personal token in
	// that workspace (admins and owners only).
	ListPersonalTokens(ctx context.Context, userID, workspaceID string) ([]responses.AgentTokenResponse, error)
	// RevokePersonalToken revokes a token owned by userID or in a workspace userID administers.
	RevokePersonalToken(ctx context.Context, userID, grantID string) error
	// Authenticate resolves a txp_ token to its principal. Every refusal is ErrAgentTokenInvalid;
	// ErrAgentAccessUnavailable means a dependency failed and the caller must fail closed.
	Authenticate(ctx context.Context, token string) (*AgentPrincipal, error)
	// CheckRateLimit counts one call (two for a write) against the token's grant and against
	// its owner across all of the owner's tokens, and refuses when either is over the limit.
	CheckRateLimit(ctx context.Context, p *AgentPrincipal, write bool) error
	// CheckRunBrake counts one run start against the grant and the owner, and refuses when
	// either is over the hourly limit.
	CheckRunBrake(ctx context.Context, p *AgentPrincipal) error
	// RecordUse stores last-used time and IP at most once a minute per token.
	RecordUse(ctx context.Context, p *AgentPrincipal, ip string)
	// Reauthorize checks, from the database, that p's grant is still live, p's token is still
	// its token, its owner is still an active member of its workspace with a role that may
	// write (editor or above), and the workspace is not read-only. Refusal is
	// ErrAgentTokenInvalid; ErrAgentAccessUnavailable means the check could not run.
	Reauthorize(ctx context.Context, p *AgentPrincipal) error
}
