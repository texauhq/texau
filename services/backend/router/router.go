package router

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/hibiken/asynq"
	"github.com/hibiken/asynqmon"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/validation"
	"golang.org/x/time/rate"
)

// SetupRouter configures all routes and middleware
func SetupRouter(
	config *entities.Config,
	handler handlers.Handler, // Single handler for all endpoints
	recoveryMW *middleware.Recovery,
	requestIDMW *middleware.RequestID,
	tracingMW *middleware.Tracing,
	loggingMW *middleware.Logging,
	corsMW *middleware.CORS,
	cacheControlMW *middleware.CacheControl,
	authMW *middleware.Auth,
	apiGatewayMW *middleware.APIGateway,
	workspaceMemberMW *middleware.WorkspaceMember,
	workspaceReadOnlyMW *middleware.WorkspaceReadOnly,
	entitlementMW *middleware.WorkspaceEntitlement,
	backpressureMW *middleware.Backpressure,
	sseHandler *sse.Handler, // SSE handler for real-time table updates
	notifSSEHandler *notifsse.Handler, // SSE handler for per-user notification stream
	agentTokenHandler *handlers.AgentTokenHandler, // Personal access tokens; routes exist only with AGENT_ACCESS_ENABLED
	rateEnforcer middleware.QuotaChecker, // Shared per-workspace limiter. Nil fails open.
	logger *clients.Logger,
) *gin.Engine {
	// Set Gin mode based on environment
	if config.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	router := gin.New()
	router.RemoveExtraSlash = true
	applyTrustedProxies(router, config.TrustedProxies, config.Features.AuthProvider)

	// Register custom validators
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		if err := v.RegisterValidation("is_valid_url", validation.IsValidURL); err != nil {
			log.Printf("Failed to register validation: %v", err)
		}
	}

	// Global middleware (applied to all routes)
	router.Use(recoveryMW.Handler())
	router.Use(requestIDMW.Handler())
	router.Use(tracingMW.Handler())
	router.Use(loggingMW.Handler())
	router.Use(middleware.ClientIPContext())
	router.Use(middleware.MaxBody())

	// Open streams re-prove their session every 30s so a sign-out on another replica ends them.
	sseHandler.SetSessionCheck(authMW.StreamSessionValid)
	notifSSEHandler.SetSessionCheck(authMW.StreamSessionValid)
	router.Use(corsMW.Handler())

	// API v1 routes
	v1 := router.Group("/api/v1")
	{
		// API Gateway middleware (if enabled)
		v1.Use(apiGatewayMW.Handler())

		// Copilot chat endpoints. Absent when copilot is off so the agent is never required.
		if config.Features.CopilotEnabled {
			copilot := v1.Group("/copilot")
			copilot.Use(cacheControlMW.Sensitive())
			copilot.Use(authMW.Handler())
			{
				copilot.POST("/chats", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.CreateChat)
				copilot.GET("/chats", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetChats)
				copilot.GET("/chats/:chatId/messages", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetMessages)
				copilot.POST("/chats/:chatId/query", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.QueryChat)
				copilot.PATCH("/chats/:chatId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.UpdateChat)
				copilot.DELETE("/chats/:chatId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.DeleteChat)
				copilot.GET("/suggestions", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetSuggestions)
			}
		}

		// Health check endpoint
		v1.GET("", handler.HealthCheck)

		// Public deployment capabilities (edition, auth provider, billing, ...) for the frontend
		v1.GET("/config", handler.GetPublicConfig)

		// Auth routes. Clerk mode keeps today's routes; local mode replaces them.
		auth := v1.Group("/auth")
		{
			if config.Features.AuthProvider == edition.AuthProviderLocal {
				auth.POST("/signup", cacheControlMW.Sensitive(), middleware.PerIPRateLimit(rate.Every(12*time.Second), 5), handler.LocalSignup)
				auth.POST("/login", cacheControlMW.Sensitive(), middleware.PerIPRateLimit(rate.Every(12*time.Second), 5), handler.LocalLogin)
				auth.POST("/logout", authMW.Handler(), handler.LocalLogout)
				auth.POST("/change-password", authMW.Handler(), cacheControlMW.Sensitive(), middleware.PerIPRateLimit(rate.Every(12*time.Second), 5), handler.LocalChangePassword)
				auth.POST("/forgot", cacheControlMW.Sensitive(), middleware.PerIPRateLimit(rate.Every(12*time.Second), 5), handler.LocalForgotPassword)
				auth.POST("/reset", cacheControlMW.Sensitive(), middleware.PerIPRateLimit(rate.Every(12*time.Second), 5), handler.LocalResetPassword)
				auth.POST("/verify", cacheControlMW.Sensitive(), middleware.PerIPRateLimit(rate.Every(12*time.Second), 5), handler.LocalVerifyEmail)
				auth.POST("/verify/resend", authMW.Handler(), middleware.PerIPRateLimit(rate.Every(12*time.Second), 5), handler.LocalResendVerifyEmail)
			} else {
				auth.POST("/clerk", cacheControlMW.Sensitive(), handler.AuthWithClerk)
				auth.POST("/clerk/webhook", handler.ClerkWebhook)
			}
		}

		// Feature flag webhook (no auth middleware - verified by X-GrowthBook-Signature HMAC in the handler)
		featureFlag := v1.Group("/feature-flag")
		{
			featureFlag.POST("/webhook", handler.GrowthBookWebhook)
		}
		// Provider webhook callbacks (no auth - called by external providers)
		v1.POST("/providers/webhooks/:correlationId", handler.ProviderWebhookCallback)

		// Admin routes
		admin := v1.Group("/admin")
		admin.Use(cacheControlMW.Sensitive())
		admin.Use(authMW.Handler())
		admin.Use(authMW.RequireAdmin())
		{
			admin.GET("/templates", handler.GetTemplates)
			admin.GET("/templates/:id", handler.GetTemplateForAdmin)
			admin.PATCH("/templates/:id", handler.UpdateTemplateMetadata)
			if config.Features.AuthProvider != edition.AuthProviderLocal {
				admin.POST("/create-user", handler.CreateUserWithActivation)
			}

			// Action admin routes
			admin.GET("/actions", handler.GetActions)
			admin.GET("/actions/:id", handler.GetActionForAdmin)
			admin.GET("/actions/:id/clone", handler.CloneAction)
			admin.PATCH("/actions/:id", handler.UpdateAction)

			// Package admin routes
			admin.GET("/packages", handler.GetPackages)
			admin.GET("/packages/:id", handler.GetPackageForAdmin)
			admin.POST("/packages", handler.CreatePackage)
			admin.POST("/packages/generate", handler.GeneratePackage)
			admin.PATCH("/packages/:id", handler.UpdatePackage)
			admin.POST("/packages/:id/ai-edit", handler.AIEditPackage)
			// Get User data and workspaces by user email
			admin.GET("/users", handler.GetUserWorkspacesByEmail)
			// Admin user and workspace management
			admin.GET("/users/list", handler.AdminListUsers)
			admin.DELETE("/users", handler.AdminDeleteUser)
			// Account recovery: works for Clerk and local accounts
			admin.POST("/users/:userId/reset-password", handler.AdminResetUserPassword)
			admin.PATCH("/users/:userId/email", handler.AdminChangeUserEmail)
			admin.GET("/workspaces", handler.AdminListWorkspaces)
			admin.GET("/workspaces/:workspaceID", handler.AdminGetWorkspace)
			admin.DELETE("/workspaces/:workspaceID", handler.AdminDeleteWorkspace)
			admin.GET("/audit-logs", handler.AdminListAuditLogs)
			admin.GET("/update-status", handler.AdminGetUpdateStatus)
			if config.Features.CopilotEnabled {
				admin.GET("/copilot/chats", handler.AdminGetCopilotChats)
				admin.GET("/copilot/chats/:chatId/messages", handler.AdminGetCopilotMessages)
			}

			// Action Generator routes
			admin.POST("/action-generator/generate", handler.GenerateAction)
			admin.POST("/action-generator/edit", handler.EditActionJson)
			admin.POST("/action-generator/save", handler.SaveAction)
			admin.POST("/action-generator/validate", handler.ValidateAction)
			admin.POST("/action-generator/batch", handler.BatchGenerateActions)
			admin.POST("/action-generator/execute-curl", handler.ExecuteCurl)
			admin.POST("/action-generator/test", handler.TestAction)

			// Waterfall template admin routes
			admin.POST("/waterfall-templates", handler.CreateWaterfallTemplateAdmin)
			admin.PATCH("/waterfall-templates/:id", handler.UpdateWaterfallTemplateAdmin)

			// Portable integration bundle export/import routes
			admin.GET("/bundles/export", handler.ExportBundle)
			admin.POST("/bundles/import", handler.ImportBundle)

			// Workspace scheduling config override (TODO: mover to the new billig after port from nestjs)
			admin.PATCH("/workspaces/:workspaceId/scheduling-config", handler.UpdateWorkspaceSchedulingConfig)
		}

		// User routes
		users := v1.Group("/users")
		users.Use(cacheControlMW.Sensitive())
		users.Use(authMW.Handler())
		{
			users.GET("/me", handler.GetMe)
			users.PUT("/me", handler.UpdateMe)
			users.GET("/invites", handler.GetPendingInvites)
		}

		// Invite link routes. The lookup is public (the invite page opens before sign-in) and
		// rate limited per IP; undo needs the user who declined.
		invites := v1.Group("/invites")
		invites.Use(cacheControlMW.Sensitive())
		{
			invites.GET("/:token", middleware.PerIPRateLimit(rate.Every(6*time.Second), 10), handler.LookupInvite)
			invites.POST("/undo", authMW.Handler(), handler.UndoInviteDecline)
		}

		// Onboarding routes
		onboarding := v1.Group("/onboarding")
		onboarding.Use(cacheControlMW.Sensitive())
		onboarding.Use(authMW.Handler())
		{
			onboarding.GET("/questionnaire", handler.GetQuestionnaire)
			onboarding.POST("/questionnaire/:questionId", handler.SubmitAnswer)
			// Batched Discovery answers from the Copilot-style onboarding flow.
			// Forwarded to the agent service as long-lived Mem0 facts.
			onboarding.POST("/memory", workspaceMemberMW.Handler(), handler.PostOnboardingMemory)
		}

		// Action registry routes
		actions := v1.Group("/actions")
		actions.Use(authMW.Handler())
		{
			actions.GET("", cacheControlMW.PrivateShort(), handler.GetActions)
			actions.GET("/:id", cacheControlMW.PrivateShort(), handler.GetActionByID)
			actions.POST("/:id/recommend-columns", workspaceMemberMW.Handler(), handler.RecommendColumns)
			actions.GET("/:id/input-parameters/:paramName/choices", workspaceMemberMW.Handler(), handler.GetChoices)
		}

		// Package routes
		packages := v1.Group("/packages")
		packages.Use(authMW.Handler())
		{
			packages.GET("", cacheControlMW.PrivateShort(), handler.GetPublicPackages)
		}

		// Favorite routes
		favorites := v1.Group("/favorites")
		favorites.Use(cacheControlMW.Sensitive())
		favorites.Use(authMW.Handler())
		{
			favorites.PUT("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.ToggleFavorite)
		}

		// Template routes
		templates := v1.Group("/templates")
		templates.Use(cacheControlMW.Sensitive())
		templates.Use(authMW.Handler())
		{

			templates.POST("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.CreateTemplate)
			templates.GET("", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetTemplates)
			templates.GET("/:id", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetTemplate)
			templates.GET("/:id/preview", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetTemplatePreview)
			templates.POST("/:id/clone", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), entitlementMW.RequireQuota(middleware.QuotaTables), handler.CloneTemplate)
			templates.POST("/refresh-preview", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.RefreshTemplatePreview)
			templates.DELETE("/:id", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.DeleteTemplate)
		}

		// Waterfall template routes
		waterfallTemplates := v1.Group("/waterfall-templates")
		waterfallTemplates.Use(cacheControlMW.Sensitive())
		waterfallTemplates.Use(authMW.Handler())
		{
			waterfallTemplates.GET("", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetWaterfallTemplates)
			waterfallTemplates.GET("/:id", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetWaterfallTemplate)
		}

		// Custom function routes require either the internal workflow shared secret
		// (X-TexAu-Internal-Secret) or a valid user Bearer token, with a 1 MiB body cap.
		customFunctions := v1.Group("/custom-functions")
		customFunctions.Use(cacheControlMW.Sensitive())
		customFunctions.Use(middleware.CustomFunctionsAuth(config, authMW))
		{
			customFunctions.POST("/clean-domain", handler.CleanDomain)
			customFunctions.POST("/predict-gender", handler.PredictGender)
			customFunctions.POST("/encode-uri-components", handler.EncodeURIComponents)
			customFunctions.POST("/count-occurrences", handler.CountOccurrences)
			customFunctions.POST("/find-sitemap-urls", handler.FindSitemapURLs)
			customFunctions.POST("/normalize-deduplicate-list", handler.NormalizeDeduplicateList)
			customFunctions.POST("/identify-email-type", handler.IdentifyEmailType)
			customFunctions.POST("/extract-urls-emails", handler.ExtractURLsEmails)
			customFunctions.POST("/normalize-phone-number", handler.NormalizePhoneNumber)
			customFunctions.POST("/normalize-company-name", handler.NormalizeCompanyName)
			customFunctions.POST("/remove-extra-whitespace", handler.RemoveExtraWhitespace)
			customFunctions.POST("/format-date-time", handler.FormatDateTime)
			customFunctions.POST("/find-redirect-page", handler.FindRedirectPage)
			customFunctions.POST("/distribute-leads-round-robin", handler.DistributeLeadsRoundRobin)
		}

		// Table routes
		workbookMemberMW := middleware.NewWorkbookMember(workspaceMemberMW.Repo(), logger)
		tables := v1.Group("/tables")
		tables.Use(cacheControlMW.Sensitive())
		tables.Use(authMW.Handler())
		runLimit := middleware.WorkspaceRateLimit(rateEnforcer, logger, "run", config.WorkspaceRunRPM, time.Minute)
		readLimit := middleware.WorkspaceRateLimit(rateEnforcer, logger, "read", config.WorkspaceReadRPM, time.Minute)
		{
			tables.POST("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), entitlementMW.RequireQuota(middleware.QuotaTables), handler.CreateTable)
			tables.GET("/:tableId", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.GetTable)
			tables.GET("/:tableId/data", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.GetTableData)
			tables.GET("/:tableId/status", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.GetTableStatus)
			tables.PATCH("/:tableId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateTable)
			tables.POST("/:tableId/duplicate", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), entitlementMW.RequireQuota(middleware.QuotaTables), handler.DuplicateTable)
			tables.PATCH("/:tableId/cell", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateCell)
			tables.PATCH("/:tableId/cell/lock", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.SetCellManualOverride)
			tables.PATCH("/:tableId/cells/bulk", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateCellsBulk)
			tables.GET("/:tableId/rows/:rowId/history", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.GetRowHistory)
			tables.POST("/:tableId/rows", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), entitlementMW.RequireRowLimit(), handler.AddRowsToTable)
			tables.POST("/:tableId/run", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), runLimit, entitlementMW.RequireQuota(middleware.QuotaTableRun), handler.RunTable)
			tables.POST("/:tableId/enrich", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), runLimit, entitlementMW.RequireRowLimit(), entitlementMW.RequireQuota(middleware.QuotaTableRun), handler.EnrichTableSync)
			tables.POST("/:tableId/run-estimate", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), runLimit, handler.RunEstimate)
			tables.GET("/:tableId/jobs/active", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), readLimit, handler.GetActiveJobs)
			tables.GET("/:tableId/column-stats", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), readLimit, handler.GetColumnStats)
			tables.POST("/:tableId/cancel-jobs", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), runLimit, handler.CancelTableJobs)

			// SSE endpoint for real-time table updates
			tables.GET("/:tableId/subscribe", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), cacheControlMW.Stream(), sseHandler.Subscribe)

			// Table column routes
			tables.POST("/:tableId/columns", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.CreateTableColumn)
			tables.PATCH("/:tableId/columns/:columnId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateTableColumn)
			tables.PATCH("/:tableId/columns/visibility", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.BulkUpdateColumnVisibility)
			tables.GET("/:tableId/columns/:columnId/config", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.GetTableColumnConfig)

			// Formula validation route
			tables.POST("/:tableId/formula/validate", workspaceMemberMW.Handler(), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.ValidateFormula)

			// Table template routes
			tables.POST("/:tableId/save-as-template", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireTableRole(models.WorkspaceRoleAdmin), handler.SaveTableAsTemplate)

			// Saved table views (named filter+sort configs, shared per table, max 3)
			tables.GET("/:tableId/views", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.ListTableViews)
			tables.POST("/:tableId/views", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.CreateTableView)
			tables.PUT("/:tableId/views/:viewId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateTableView)
			tables.DELETE("/:tableId/views/:viewId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.DeleteTableView)

			// Copy columns from an existing table in the same workbook (guided table setup).
			// Optional ?tableId=<uuid> query param: when present, copy into that existing table;
			// when absent, create a new table (newTableName required) and copy into it.
			// Table quota is enforced in the service when a new table is created.
			tables.POST("/copy-columns-from", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.CopyColumnsFromTable)

			// Waterfall group routes
			tables.POST("/:tableId/waterfall-groups", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.CreateWaterfallGroup)
			tables.GET("/:tableId/waterfall-groups/:groupId", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.GetWaterfallGroup)
			tables.PATCH("/:tableId/waterfall-groups/:groupId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateWaterfallGroup)
			tables.DELETE("/:tableId/waterfall-groups/:groupId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireTableRole(models.WorkspaceRoleAdmin), handler.DeleteWaterfallGroup)
			tables.POST("/:tableId/waterfall-groups/:groupId/save-as-template", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireTableRole(models.WorkspaceRoleAdmin), handler.SaveWaterfallAsTemplate)

			// CSV Export route
			tables.POST("/:tableId/export", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), middleware.PerUserRateLimit(rate.Every(3*time.Second), 10), handler.CreateExport)

			// T34: Zero-credit TableAlertRule routes
			tables.GET("/:tableId/alerts", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.ListTableAlertRules)
			tables.POST("/:tableId/alerts", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.CreateTableAlertRule)
			tables.PATCH("/:tableId/alerts/:ruleId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateTableAlertRule)
			tables.DELETE("/:tableId/alerts/:ruleId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.DeleteTableAlertRule)
			tables.POST("/:tableId/alerts/evaluate", middleware.PerUserRateLimit(rate.Every(6*time.Second), 10), workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.EvaluateTableAlertRules)

			// T41: TableConfigVersion auto-snapshots & rollback routes
			tables.GET("/:tableId/versions", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.ListTableConfigVersions)
			tables.POST("/:tableId/versions", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.SnapshotTableConfig)
			tables.POST("/:tableId/versions/:versionId/rollback", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.RollbackTableConfig)
		}

		// Export status routes (separate from tables group)
		exports := v1.Group("/exports")
		exports.Use(cacheControlMW.Sensitive())
		exports.Use(authMW.Handler())
		{
			exports.GET("/:exportId", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetExport)
		}

		// Formula routes (requires authentication)
		formulas := v1.Group("/formulas")
		formulas.Use(cacheControlMW.Sensitive())
		formulas.Use(authMW.Handler())
		{
			formulas.POST("/generate", middleware.PerUserRateLimit(rate.Every(6*time.Second), 10), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.GenerateFormula)
			formulas.POST("/validate", workspaceMemberMW.Handler(), handler.ValidateFormula)
		}

		// Organization routes
		organizations := v1.Group("/organizations")
		organizations.Use(cacheControlMW.Sensitive())
		organizations.Use(authMW.Handler())
		{
			// GET /api/v1/organizations/:id - Get organization by ID
			organizations.GET("/:id", handler.GetOrganizationByID)

			// PATCH /api/v1/organizations/:id - Update organization
			organizations.PATCH("/:id", handler.UpdateOrganization)
		}

		// Workspace routes
		workspaces := v1.Group("/workspaces")
		workspaces.Use(cacheControlMW.Sensitive())
		workspaces.Use(authMW.Handler())
		workspaces.Use(func(c *gin.Context) {
			// A workspace-less audit URL normalizes to the workspace detail route.
			if c.Request.Method == http.MethodGet && c.FullPath() == "/api/v1/workspaces/:workspaceId" && c.Param("workspaceId") == "audit-logs" {
				c.AbortWithStatus(http.StatusNotFound)
			}
		})
		workspaces.Use(entitlementMW.LoadEntitlement())
		{
			// Workspace CRUD operations (no workspace guard for create/list)
			workspaces.POST("", handler.CreateWorkspace)
			workspaces.GET("", handler.GetUserWorkspaces)
			workspaces.GET("/milestone-progress", workspaceMemberMW.Handler(), handler.GetMilestoneProgress)
			workspaces.GET("/slug-check", middleware.PerUserRateLimit(rate.Every(time.Second), 30), handler.CheckWorkspaceSlug)
			workspaces.POST("/:workspaceId/imports/upload", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), entitlementMW.RequireRowLimit(), handler.UploadCSV)
			workspaces.POST("/:workspaceId/imports/create", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.CreateImport)
			workspaces.POST("/:workspaceId/imports/clay/preview", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.PreviewClayImport)
			workspaces.POST("/:workspaceId/imports/csv-parity", middleware.PerUserRateLimit(rate.Every(time.Second), 10), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.CheckCSVParity)

			// Routes requiring workspace membership (viewer level)
			workspaces.GET("/:workspaceId", workspaceMemberMW.Handler(), handler.GetWorkspaceByID)
			workspaces.GET("/:workspaceId/pricing", workspaceMemberMW.Handler(), handler.GetWorkspacePricing)
			workspaces.GET("/:workspaceId/invites", workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.GetWorkspaceInvites)
			workspaces.GET("/:workspaceId/tables", workspaceMemberMW.Handler(), handler.GetWorkspaceTables)
			workspaces.GET("/:workspaceId/audit-logs", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetAuditLogs)

			// Routes requiring EDITOR role or above
			workspaces.POST("/test-ai", middleware.PerUserRateLimit(rate.Every(6*time.Second), 10), workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.TestAI)
			workspaces.DELETE("/:workspaceId/tables/:tableId/column/:columnId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.DeleteTableColumnFromWorkspace)
			workspaces.GET("/:workspaceId/tables/:tableId/columns/deleted", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.ListDeletedTableColumns)
			workspaces.POST("/:workspaceId/tables/:tableId/column/:columnId/restore", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.RestoreTableColumn)
			workspaces.POST("/:workspaceId/tables/:tableId/dedupe", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.DedupeTable)
			workspaces.GET("/:workspaceId/suppression-list", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.ListSuppressionEntries)
			workspaces.POST("/:workspaceId/suppression-list", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.AddSuppressionEntries)
			workspaces.DELETE("/:workspaceId/suppression-list/:entryId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.RemoveSuppressionEntry)
			workspaces.DELETE("/:workspaceId/tables/:tableId/rows", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.DeleteTableRowsFromWorkspace)

			// T41: Reusable WorkspaceFunction subworkflows
			workspaces.GET("/:workspaceId/functions", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.ListWorkspaceFunctions)
			workspaces.POST("/:workspaceId/functions", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.CreateWorkspaceFunction)
			workspaces.GET("/:workspaceId/functions/:functionId", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetWorkspaceFunction)
			workspaces.PATCH("/:workspaceId/functions/:functionId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.UpdateWorkspaceFunction)
			workspaces.DELETE("/:workspaceId/functions/:functionId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.DeleteWorkspaceFunction)

			// CRM two-way sync routes (HubSpot)
			workspaces.GET("/:workspaceId/tables/:tableId/sync", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleViewer), handler.GetTableCRMSync)
			workspaces.POST("/:workspaceId/tables/:tableId/sync", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.CreateTableCRMSync)
			workspaces.PUT("/:workspaceId/tables/:tableId/sync", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.UpdateTableCRMSync)
			workspaces.DELETE("/:workspaceId/tables/:tableId/sync", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireTableRole(models.WorkspaceRoleAdmin), handler.DeleteTableCRMSync)
			workspaces.POST("/:workspaceId/tables/:tableId/sync/run", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireTableRole(models.WorkspaceRoleEditor), handler.RunTableCRMSync)

			// Routes requiring ADMIN role or above
			workspaces.PUT("/:workspaceId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.UpdateWorkspace)
			workspaces.POST("/:workspaceId/invites", middleware.PerUserRateLimit(rate.Every(6*time.Second), 10), workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), entitlementMW.RequireQuota(middleware.QuotaMembers), handler.InviteUserToWorkspace)
			workspaces.GET("/:workspaceId/members", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetWorkspaceMembers)
			workspaces.DELETE("/:workspaceId/tables/:tableId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireTableRole(models.WorkspaceRoleAdmin), handler.DeleteTableFromWorkspace)
			workspaces.PUT("/:workspaceId/tables/restore/:tableId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), entitlementMW.RequireQuota(middleware.QuotaTables), handler.RestoreTableInWorkspace)

			// Run log (N4): one row per run, any member may read
			workspaces.GET("/:workspaceId/runs", workspaceMemberMW.Handler(), handler.ListRuns)

			// Trash (N5): deleted workbooks and tables of the last 30 days
			workspaces.GET("/:workspaceId/trash", workspaceMemberMW.Handler(), handler.ListTrash)
			workspaces.PUT("/:workspaceId/workbooks/restore/:workbookId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), entitlementMW.RequireQuota(middleware.QuotaWorkbooks), handler.RestoreWorkbook)

			// Action fill rates (E4): share of attempts that found data, workspace or global
			workspaces.GET("/:workspaceId/actions/fill-rates", workspaceMemberMW.Handler(), handler.GetActionFillRates)

			// Routes requiring OWNER role
			workspaces.DELETE("/:workspaceId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleOwner), handler.DeleteWorkspace)
			workspaces.PATCH("/:workspaceId/members/:memberId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleOwner), handler.UpdateMemberRole)
			workspaces.DELETE("/:workspaceId/members/:memberId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleOwner), handler.RemoveMember)

			// Routes that don't require existing membership (joining/accepting/declining invites)
			workspaces.POST("/:workspaceId/join", entitlementMW.RequireQuota(middleware.QuotaMembers), handler.JoinWorkspace)
			workspaces.POST("/:workspaceId/invites/:inviteId/accept", entitlementMW.RequireQuota(middleware.QuotaMembers), handler.AcceptInvite)
			workspaces.POST("/:workspaceId/invites/:inviteId/decline", handler.DeclineInvite)
			workspaces.POST("/:workspaceId/invites/:inviteId/cancel", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.CancelInvite)
			workspaces.POST("/:workspaceId/invites/:inviteId/link", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.RegenerateInviteLink)
		}

		// Webhook preset catalog (read-only, authenticated)
		webhookPresets := v1.Group("/webhooks")
		webhookPresets.Use(authMW.Handler())
		{
			webhookPresets.GET("/presets", cacheControlMW.PrivateShort(), handler.ListWebhookPresets)
		}

		// Webhook routes (nested under workspaces)
		webhooks := workspaces.Group("/:workspaceId/webhooks")
		webhooks.Use(authMW.Handler())
		{
			// List webhooks for a workspace (requires viewer access)
			webhooks.GET("", workspaceMemberMW.Handler(), entitlementMW.RequireFeature(models.FeatureWebhooks), handler.ListWebhooks)

			// Get a single webhook by ID (requires viewer access)
			webhooks.GET("/:webhookId", workspaceMemberMW.Handler(), entitlementMW.RequireFeature(models.FeatureWebhooks), handler.GetWebhook)

			// Get webhook events/history (requires viewer access)
			webhooks.GET("/:webhookId/events", workspaceMemberMW.Handler(), entitlementMW.RequireFeature(models.FeatureWebhooks), handler.GetWebhookEvents)

			// Replay a stored webhook event (requires editor access)
			webhooks.POST("/:webhookId/events/:eventId/replay", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), entitlementMW.RequireFeature(models.FeatureWebhooks), handler.ReplayWebhookEvent)

			// Create a new webhook (requires editor access)
			webhooks.POST("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), entitlementMW.RequireFeature(models.FeatureWebhooks), handler.CreateWebhook)

			// Update a webhook (requires editor access)
			webhooks.PUT("/:webhookId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), entitlementMW.RequireFeature(models.FeatureWebhooks), handler.UpdateWebhook)

			// Delete a webhook (requires admin access)
			webhooks.DELETE("/:webhookId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), entitlementMW.RequireFeature(models.FeatureWebhooks), handler.DeleteWebhook)
		}

		// Scheduled job routes (nested under workspaces)
		scheduledJobs := workspaces.Group("/:workspaceId/schedules")
		{
			setScheduledJobCaller := func(c *gin.Context) {
				ctx := services.WithScheduledJobCaller(c.Request.Context(), c.GetString("workspace_id"), c.GetString("user_id"), models.WorkspaceRole(c.GetString("membership_role")))
				c.Request = c.Request.WithContext(ctx)
			}
			scheduledJobs.GET("", workspaceMemberMW.Handler(), setScheduledJobCaller, handler.ListScheduledJobs)
			scheduledJobs.GET("/:scheduledJobId", workspaceMemberMW.Handler(), setScheduledJobCaller, handler.GetScheduledJob)
			scheduledJobs.GET("/:scheduledJobId/history", workspaceMemberMW.Handler(), setScheduledJobCaller, handler.GetScheduledJobHistory)
			scheduledJobs.POST("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.Handler(), setScheduledJobCaller, entitlementMW.RequireQuota(middleware.QuotaSchedules), handler.CreateScheduledJob)
			scheduledJobs.PUT("/:scheduledJobId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.Handler(), setScheduledJobCaller, handler.UpdateScheduledJob)
			scheduledJobs.DELETE("/:scheduledJobId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.Handler(), setScheduledJobCaller, handler.DeleteScheduledJob)
		}

		// Integration routes (nested under workspaces) - works with any ActionPackage
		integrationsWorkspace := workspaces.Group("/:workspaceId/integrations")
		{
			// List connections (requires viewer access)
			integrationsWorkspace.GET("/connections", workspaceMemberMW.Handler(), handler.GetIntegrationConnections)
			// List integration providers with optional category filter (requires viewer access)
			integrationsWorkspace.GET("/providers", workspaceMemberMW.Handler(), handler.GetIntegrationProviders)

			// Initiate OAuth (requires admin access)
			integrationsWorkspace.POST("/oauth/initiate", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.InitiateIntegrationOAuth)

			// Connect with API key (requires admin access)
			integrationsWorkspace.POST("/connect/api-key", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.ConnectIntegrationWithAPIKey)

			// Disconnect integration (requires admin access)
			integrationsWorkspace.DELETE("/connections/:connectionId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.DisconnectIntegration)

			// Replace the key of an API-key connection in place (requires admin access)
			integrationsWorkspace.PUT("/connections/:connectionId/api-key", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.ReplaceIntegrationAPIKey)

			// Refresh token (requires admin access)
			integrationsWorkspace.POST("/connections/:connectionId/refresh", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.RefreshIntegrationToken)

			// Test connection (requires admin access)
			integrationsWorkspace.POST("/connections/:connectionId/test", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.TestIntegrationConnection)
		}

		// Prompt routes (nested under workspaces)
		prompts := workspaces.Group("/:workspaceId/prompts")
		{
			// List prompts (requires viewer access)
			prompts.GET("", workspaceMemberMW.Handler(), handler.ListPrompts)

			// Get a single prompt (requires viewer access)
			prompts.GET("/:promptId", workspaceMemberMW.Handler(), handler.GetPrompt)

			// Generate prompt from description using AI (requires editor access)
			prompts.POST("/generate", middleware.PerUserRateLimit(rate.Every(6*time.Second), 10), workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.GeneratePrompt)

			// Create a new prompt (requires editor access)
			prompts.POST("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.CreatePrompt)

			// Update a prompt (requires editor access)
			prompts.PUT("/:promptId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.UpdatePrompt)

			// Delete a prompt (requires admin access)
			prompts.DELETE("/:promptId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.DeletePrompt)
		}

		// Integration routes (not workspace-scoped)
		integrations := v1.Group("/integrations")
		integrations.Use(authMW.Handler())
		{
			// Get actions for a provider
			integrations.GET("/providers/:packageId/actions", cacheControlMW.PrivateShort(), handler.GetIntegrationActions)

			// Test a provider key without storing it (create-workspace and Keys screens).
			// A raw key needs no workspace: the setup screen calls it before a workspace exists.
			// A saved key (connectionId) checks workspace membership in the service, any role.
			integrations.POST("/test", middleware.PerUserRateLimit(rate.Every(6*time.Second), 10), handler.TestProviderKey)

			// Columns and schedules using a key; workspace comes from X-Workspace-Id
			integrations.GET("/keys/:id/dependents", workspaceMemberMW.Handler(), handler.GetKeyDependents)

			// OAuth start: a form post in the new tab carries the token (a navigation cannot send the
			// Authorization header), then the backend sets the state cookie and forwards to the provider.
			v1.POST("/integrations/oauth/start", middleware.FormTokenAsBearer(), authMW.Handler(), handler.StartIntegrationOAuth)

			// OAuth callback (no auth required - comes from OAuth provider)
			v1.GET("/integrations/callback/:provider", handler.IntegrationOAuthCallback)

			// Composio callback (no auth required - comes from Composio hosted connect redirect;
			// verified via texau_oauth_state cookie and Composio connected account user_id)
			v1.GET("/integrations/composio/callback", handler.IntegrationComposioCallback)
		}

		// AI Model routes (not workspace-scoped)
		aiModels := v1.Group("/ai-models")
		aiModels.Use(authMW.Handler())
		{
			// List all active AI models
			aiModels.GET("", cacheControlMW.PrivateShort(), handler.ListAIModels)
		}

		// Billing routes
		billing := v1.Group("/billing")
		billing.Use(cacheControlMW.Sensitive())
		{

			// Authenticated billing routes
			billingAuth := billing.Group("")
			billingAuth.Use(authMW.Handler())
			billingAuth.GET("/subscriptions/status/:workspaceId", workspaceMemberMW.Handler(), handler.GetSubscriptionStatus)
		}

		// Workbook routes
		workbooks := v1.Group("/workbooks")
		workbooks.Use(cacheControlMW.Sensitive())
		workbooks.Use(authMW.Handler())
		{
			workbooks.POST("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor), entitlementMW.RequireQuota(middleware.QuotaTables), entitlementMW.RequireQuota(middleware.QuotaWorkbooks), handler.CreateWorkbook)
			workbooks.GET("", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.ListWorkspaceWorkbooks)
			workbooks.GET("/:workbookId", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetWorkbook)
			workbooks.PATCH("/:workbookId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.UpdateWorkbook)
			workbooks.DELETE("", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.BulkDeleteWorkbooks)
			workbooks.PATCH("/:workbookId/tables/reorder", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.ReorderWorkbookTables)
			workbooks.GET("/:workbookId/graph", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.GetWorkbookGraph)

			// Agency WorkbookMember RBAC, cross-workspace clone & client handover
			workbooks.GET("/:workbookId/members", workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireRole(models.WorkspaceRoleViewer), handler.ListWorkbookMembers)
			workbooks.POST("/:workbookId/members", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.UpsertWorkbookMember)
			workbooks.PATCH("/:workbookId/members/:userId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.UpdateWorkbookMemberRole)
			workbooks.DELETE("/:workbookId/members/:userId", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.DeleteWorkbookMember)
			workbooks.POST("/:workbookId/clone", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleViewer), workbookMemberMW.RequireRole(models.WorkspaceRoleEditor), handler.CloneWorkbook)
			workbooks.POST("/:workbookId/handover", workspaceReadOnlyMW.Handler(), workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin), workbookMemberMW.RequireRole(models.WorkspaceRoleAdmin), handler.HandoverWorkbook)
		}

		// Personal access tokens. Absent (404) unless AGENT_ACCESS_ENABLED. Management needs a
		// session: a token is refused by the allow-list in the auth middleware and again by
		// RejectAgentTokens. GET /self is for a token to read its own workspace and scopes.
		if config.AgentAccessEnabled {
			agentTokens := v1.Group("/agent-tokens")
			agentTokens.Use(cacheControlMW.Sensitive())
			agentTokens.Use(authMW.Handler())
			{
				agentTokens.POST("", middleware.RejectAgentTokens(), middleware.PerUserRateLimit(rate.Every(6*time.Second), 10), agentTokenHandler.Create)
				agentTokens.GET("", middleware.RejectAgentTokens(), agentTokenHandler.List)
				agentTokens.DELETE("/:id", middleware.RejectAgentTokens(), agentTokenHandler.Revoke)
				agentTokens.GET("/self", agentTokenHandler.Self)
			}

			mcpAPIURL := strings.TrimRight(strings.TrimSpace(config.BackendURL), "/")
			if mcpAPIURL != "" {
				mcpAPIURL += "/api/v1"
			} else {
				port := config.ServerPort
				if port == "" {
					port = "8080"
				}
				mcpAPIURL = fmt.Sprintf("http://127.0.0.1:%s/api/v1", port)
			}
			v1.POST("/mcp", cacheControlMW.Sensitive(), authMW.Handler(), agentTokenHandler.HandleMCP(mcpAPIURL, config.AgentPersonalTokensAllowHTTP, config.Features.PlatformProvidersEnabled))
		}

		// In-app notification feed routes (user-scoped, no workspace-member check)
		notifications := v1.Group("/notifications")
		notifications.Use(cacheControlMW.Sensitive())
		notifications.Use(authMW.Handler())
		{
			notifications.GET("", handler.ListNotifications)
			notifications.GET("/unread-count", handler.GetUnreadNotificationCount)
			notifications.GET("/subscribe", cacheControlMW.Stream(), notifSSEHandler.Subscribe)
			notifications.POST("/mark-read", handler.MarkNotificationsRead)
			notifications.POST("/mark-all-read", handler.MarkAllNotificationsRead)
			notifications.POST("/undo-read", handler.UndoMarkAllNotificationsRead)
		}
	}

	// HubSpot CRM two-way sync webhook (public; verified via X-HubSpot-Signature-v3, routed by portalId)
	router.POST("/webhooks/hubspot", backpressureMW.Handler(), handler.HubSpotWebhook)

	// Incoming webhook deliveries (public; each webhook authenticates with its own HMAC/bearer secret)
	router.POST("/webhooks/:endpoint_id", backpressureMW.Handler(), handler.IngestWebhook)

	// Asynqmon - Asynq monitoring UI (opt-in only, admin access)
	if config.EnableAsynqmon {
		h := asynqmon.New(asynqmon.Options{
			RootPath: "/monitoring/asynq",
			RedisConnOpt: asynq.RedisClientOpt{
				Addr:     fmt.Sprintf("%s:%s", config.RedisHost, config.RedisPort),
				Password: config.RedisPassword,
				DB:       config.RedisDB,
			},
		})

		monitoring := router.Group("/monitoring")
		monitoring.Use(cacheControlMW.Sensitive())
		monitoring.Use(authMW.Handler())
		monitoring.Use(authMW.RequireAdmin())
		{
			monitoring.Any("/asynq/*path", gin.WrapH(h))
		}
	}

	return router
}
