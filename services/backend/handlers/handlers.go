package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	svix "github.com/svix/svix-webhooks/go"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
	"github.com/texauhq/texau-v3-workflows/services/backend/cache"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/validation"
)

// handler implements Handler interface
type handler struct {
	repo             data.RepositoryManager
	service          services.Service
	formulaService   services.FormulaService
	copilotService   services.CopilotService
	validator        validation.Validator
	logger           *clients.Logger
	config           *entities.Config
	cache            cache.CacheManager
	formulaHandler   *FormulaHandler
	growthbookClient growthbook.Client
	redisClient      clients.RedisClient
	sseManager       *sse.SSEManager
}

// NewHandler creates a single handler instance for all HTTP endpoints
func NewHandler(
	repo data.RepositoryManager,
	service services.Service,
	formulaService services.FormulaService,
	copilotService services.CopilotService,
	validator validation.Validator,
	logger *clients.Logger,
	config *entities.Config,
	cacheManager cache.CacheManager,
	gbClient growthbook.Client,
	redisClient clients.RedisClient,
	sseManager *sse.SSEManager,
) Handler {
	formulaHandler := NewFormulaHandler(formulaService, logger)

	return &handler{
		repo:             repo,
		service:          service,
		formulaService:   formulaService,
		copilotService:   copilotService,
		validator:        validator,
		logger:           logger,
		config:           config,
		cache:            cacheManager,
		formulaHandler:   formulaHandler,
		growthbookClient: gbClient,
		redisClient:      redisClient,
		sseManager:       sseManager,
	}
}

// effectiveCallerRole returns the caller's effective role on a table or column response:
// workbook_role takes precedence when set by WorkbookMember middleware, falling back to
// workspace membership_role only for standalone tables outside a workbook.
func effectiveCallerRole(ctx *gin.Context) models.WorkspaceRole {
	if wbRole := ctx.GetString("workbook_role"); wbRole != "" {
		return models.WorkspaceRole(wbRole)
	}
	return models.WorkspaceRole(ctx.GetString("membership_role"))
}

// callerAuthContext propagates the authenticated caller's user_id and membership_role from
// Gin context into the request context so downstream services can enforce RBAC.
func callerAuthContext(ctx *gin.Context) context.Context {
	reqCtx := ctx.Request.Context()
	if userID := ctx.GetString("user_id"); userID != "" {
		reqCtx = context.WithValue(reqCtx, contextkeys.UserID, userID)
	}
	if role := ctx.GetString("membership_role"); role != "" {
		reqCtx = context.WithValue(reqCtx, contextkeys.WorkspaceRole, role)
	}
	return reqCtx
}

// toTableResponseForCaller decrypts HTTP endpoint headers only for EDITOR+ effective callers.
// VIEWER callers receive "__ENCRYPTED__" sentinels instead of secret header values.
// A personal access token gets responses.AgentTableResponse instead: schema and
// server-derived column facts, no configs, settings or other users.
func (h *handler) toTableResponseForCaller(ctx *gin.Context, table *models.TableInstance) interface{} {
	if middleware.IsAgentRequest(ctx) {
		infos := h.service.AgentColumnInsights(ctx.Request.Context(), table.Columns)
		return responses.AgentSafeTable(responses.ToTableResponse(table, ""), infos)
	}
	encKey := ""
	editor := middleware.HasRoleOrAbove(effectiveCallerRole(ctx), models.WorkspaceRoleEditor)
	if h.config != nil && editor {
		encKey = h.config.EncryptionKey
	}
	resp := responses.ToTableResponse(table, encKey)
	if !editor {
		// Viewers get no header value, also not one stored in clear.
		responses.RedactTableHTTPHeaders(resp)
	}
	return resp
}

// workspaceIDFromContext returns the workspace id the workspace membership middleware
// validated for this request. It never reads request headers, query or body: a handler
// that needs a workspace must sit behind that middleware, otherwise the result is empty.
func workspaceIDFromContext(ctx *gin.Context) string {
	return ctx.GetString("workspace_id")
}

// bodyWorkspaceMatches reports whether a workspace id supplied in a request body or form
// agrees with the one the membership middleware validated. An empty value means the
// client did not send one. On a mismatch it writes the 400 response and returns false.
func bodyWorkspaceMatches(ctx *gin.Context, bodyWorkspaceID string) bool {
	if bodyWorkspaceID == "" || bodyWorkspaceID == workspaceIDFromContext(ctx) {
		return true
	}
	ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId does not match the workspace of this request"})
	return false
}

// HealthCheck handles GET /health
func (h *handler) HealthCheck(ctx *gin.Context) {
	status := "ok"
	services := make(map[string]string)

	// Check database
	if err := h.repo.Ping(ctx.Request.Context()); err != nil {
		status = "degraded"
		services["database"] = "unhealthy"
		h.logger.WithError(ctx.Request.Context(), err).Error("Database health check failed")
	} else {
		services["database"] = "healthy"
	}

	// Set status code based on overall status
	statusCode := http.StatusOK
	if status == "degraded" {
		statusCode = http.StatusServiceUnavailable
	}

	ctx.JSON(statusCode, gin.H{
		"status":   status,
		"services": services,
	})
}

// ==================== USER ENDPOINTS ====================

// GetMe handles GET /api/v1/users/me
func (h *handler) GetMe(ctx *gin.Context) {
	// Get user ID from context (set by auth middleware)
	userID := ctx.GetString("user_id")

	// Get user data with workspaces in a single query
	response, err := h.service.GetUserDataWithWorkspaces(ctx.Request.Context(), userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get user data")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to get user data",
		})
		return
	}

	// Workspaces to join through the company domain, for a user who sees none of their own
	availableWorkspaces := []responses.SimpleWorkspaceResponse{}
	if len(response.Data.Workspace) == 0 {
		available, err := h.service.GetAvailableWorkspaces(ctx.Request.Context(), userID)
		if err != nil {
			h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get available workspaces")
		}
		for _, ws := range available {
			// MemberID and Role are empty since user is not a member yet
			availableWorkspaces = append(availableWorkspaces, responses.SimpleWorkspaceResponse{
				ID:             ws.ID,
				Name:           ws.Name,
				OrganizationID: ws.OrgID,
			})
		}
	}

	// Add available workspaces to response
	response.Data.AvailableWorkspaces = availableWorkspaces
	h.service.AddWorkspaceListMeta(ctx.Request.Context(), userID, response.Data.Workspace)
	h.service.AddWorkspaceListMeta(ctx.Request.Context(), userID, response.Data.AvailableWorkspaces)

	ctx.JSON(http.StatusOK, response)
}

// UpdateMe handles PUT /api/v1/users/me
func (h *handler) UpdateMe(ctx *gin.Context) {
	// Get user ID from context (set by auth middleware)
	userID := ctx.GetString("user_id")
	currentFirstName := ctx.GetString("first_name")
	currentLastName := ctx.GetString("last_name")
	currentIsOnboarded := ctx.GetBool("is_onboarded")

	// Parse request body
	var req requests.UpdateUserRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Start with current values
	firstName := currentFirstName
	lastName := currentLastName
	isOnboarded := currentIsOnboarded

	// Override with individual fields if provided. An empty name keeps the stored one, which is
	// itself empty for people who signed up with an emailed code and gave no name.
	if req.FirstName != "" {
		firstName = req.FirstName
	}
	if req.LastName != "" {
		lastName = req.LastName
	}

	if req.IsOnboarded != nil {
		isOnboarded = *req.IsOnboarded
	}

	// Update user
	if err := h.service.UpdateUser(ctx.Request.Context(), userID, firstName, lastName, isOnboarded, req.OnboardingAnswers); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update user")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to update user",
		})
		return
	}

	// Track PostHog event when onboarding is completed for the first time
	if isOnboarded && !currentIsOnboarded {
		if err := h.service.TrackOnboardingCompleted(ctx.Request.Context(), userID, req.OnboardingAnswers); err != nil {
			h.logger.WithError(ctx.Request.Context(), err).Warn("Failed to track onboarding completed event")
		}
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "User Updated Successfully",
		"data": gin.H{
			"firstName": firstName,
			"lastName":  lastName,
		},
	})
}

// GetPendingInvites handles GET /api/v1/users/invites
func (h *handler) GetPendingInvites(ctx *gin.Context) {
	// Get user email from context (set by auth middleware)
	userEmail := ctx.GetString("user_email")

	// Get pending invites from service
	invites, err := h.service.GetPendingInvites(ctx.Request.Context(), userEmail)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get pending invites")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to get pending invites",
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Pending Invites Fetched Successfully",
		"data":    invites,
	})
}

func (h *handler) GetUserWorkspacesByEmail(ctx *gin.Context) {
	var req requests.GetUserWorkspacesByEmailRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Invalid query params")
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid query parameters"})
		return
	}
	user, err := h.repo.GetUserByEmail(ctx.Request.Context(), req.Email)
	if err != nil || user == nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to fetch user")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to fetch user"})
		return
	}

	workspaces, err := h.repo.GetAllWorkspacesByUserId(ctx.Request.Context(), user.ID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to fetch user workspaces by email")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to fetch workspaces"})
		return
	}
	data := map[string]interface{}{
		"user":       user,
		"workspaces": workspaces,
	}

	resp := responses.GetUserWorkspacesByEmailResponse{
		Message: "Workspaces Fetched Successfully",
		Data:    data,
	}
	ctx.JSON(http.StatusOK, resp)
}

// ==================== AUTH ENDPOINTS ====================

// AuthWithClerk handles POST /api/v1/auth/clerk
func (h *handler) AuthWithClerk(ctx *gin.Context) {
	// Parse request body
	var req requests.ClerkAuthRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Process Clerk authentication
	result, err := h.service.AuthWithClerk(ctx.Request.Context(), req.Token, req.FirstName, req.LastName)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to authenticate with Clerk")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, result)
}

// ClerkWebhook handles POST /api/v1/auth/clerk/webhook
func (h *handler) ClerkWebhook(ctx *gin.Context) {
	// An empty secret decodes to an empty signing key, which anyone can sign with,
	// so refuse to serve the endpoint at all when it is not configured
	if h.config.ClerkWebhookSecret == "" {
		h.logger.Error(ctx.Request.Context(), "CLERK_WEBHOOK_SECRET is not configured, rejecting webhook")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Webhook verification is not configured",
		})
		return
	}

	// Reject unsigned requests before reading the body
	if ctx.GetHeader("svix-signature") == "" {
		h.logger.Error(ctx.Request.Context(), "Clerk webhook received without a signature header")
		ctx.JSON(http.StatusUnauthorized, gin.H{
			"message": "Missing webhook signature",
		})
		return
	}

	// Cap request body to 1 MiB to prevent OOM on oversized payloads
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 1<<20)

	// Read raw body for signature verification
	body, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"message": "Request body too large",
			})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Failed to read request body",
		})
		return
	}

	// Create Svix webhook verifier with Clerk webhook secret
	wh, err := svix.NewWebhook(h.config.ClerkWebhookSecret)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create webhook verifier")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to initialize webhook verification",
		})
		return
	}

	// Verify webhook signature using Svix headers (svix-id, svix-timestamp, svix-signature).
	// Verify also enforces the timestamp tolerance, which rejects replayed deliveries
	if err = wh.Verify(body, ctx.Request.Header); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Webhook signature verification failed")
		ctx.JSON(http.StatusUnauthorized, gin.H{
			"message": "Invalid webhook signature",
		})
		return
	}

	// Parse webhook body
	var webhookData struct {
		Type string                 `json:"type"`
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(body, &webhookData); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Process webhook
	if err := h.service.HandleClerkWebhook(ctx.Request.Context(), webhookData.Type, webhookData.Data); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to handle Clerk webhook")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to process webhook",
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Webhook processed successfully",
	})
}

// CreateUserWithActivation handles POST /api/v1/auth/create-user
func (h *handler) CreateUserWithActivation(ctx *gin.Context) {
	// Parse request body
	var req requests.CreateUserWithActivationRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		handleValidationError(ctx, err)
		return
	}

	// Process user creation with activation
	result, err := h.service.CreateUserWithActivation(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create user with activation")
		handleError(ctx, err, "Failed to create user with activation")
		return
	}

	ctx.JSON(http.StatusCreated, result)
}

// ==================== TABLE ENDPOINTS ====================

// CreateTable handles POST /api/v1/tables
func (h *handler) CreateTable(ctx *gin.Context) {
	var req requests.CreateTableRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		handleValidationError(ctx, err)
		return
	}

	if !bodyWorkspaceMatches(ctx, req.WorkspaceID) {
		return
	}

	// Get user ID from context
	userID := ctx.GetString("user_id")

	table := &models.TableInstance{
		WorkspaceID:     workspaceIDFromContext(ctx),
		WorkbookID:      req.WorkbookID,
		Name:            req.Name,
		Description:     req.Description,
		TemplateID:      req.TemplateID,
		DefaultRowLimit: req.DefaultRowLimit,
		MaxRowLimit:     req.MaxRowLimit,
		Settings:        req.Settings,
		CreatedByUserID: &userID,
		UpdatedByUserID: &userID,
	}

	if req.IsActive != nil {
		table.IsActive = *req.IsActive
	} else {
		table.IsActive = false
	}

	if err := h.service.CreateTable(ctx.Request.Context(), table); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create table")
		handleError(ctx, err, "Failed to create table")
		return
	}

	// Create a default column and row unless the caller opts out.
	// Defaults to true when the flag is omitted to preserve existing behavior.
	createDefaults := req.CreateDefaults == nil || *req.CreateDefaults
	if createDefaults {
		// Create a default text column
		columnReq := &requests.CreateColumnRequest{
			DisplayName: "New Column",
			ColumnType:  "static",
			DataType:    "text",
		}
		reqCtx := context.WithValue(ctx.Request.Context(), contextkeys.UserID, userID)
		if column, err := h.service.CreateTableColumn(reqCtx, table.ID, table.WorkspaceID, columnReq); err != nil {
			h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create default column")
			// Continue even if column creation fails - table was created successfully
		} else {
			// Add column to table for response
			table.Columns = append(table.Columns, *column)
		}

		// Create a default row
		// Use a large maxRows value since creating a single default row is always acceptable for new tables
		if _, err := h.service.AddRowsToTable(ctx.Request.Context(), table.ID, table.WorkspaceID, userID, requests.CreateTableRowRequest{Count: 1}, 1000000); err != nil {
			h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create default row")
			// Continue even if row creation fails - table was created successfully
		}
	}

	respondCreated(ctx, "Table instance created successfully", h.toTableResponseForCaller(ctx, table))
}

// GetTable handles GET /api/v1/tables/:tableId
func (h *handler) GetTable(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	table, err := h.service.GetTableByIDWithFlags(ctx.Request.Context(), uri.TableID, workspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get table")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Table instance retrieved successfully",
		"data":    h.toTableResponseForCaller(ctx, table),
	})
}

// GetTableData handles GET /api/v1/tables/:tableId/data
func (h *handler) GetTableData(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid table ID",
		})
		return
	}

	var pagination requests.PaginationQuery
	if err := ctx.ShouldBindQuery(&pagination); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Parse optional filter parameter from query string (JSON)
	var filterData map[string]interface{}
	if filterStr := ctx.Query("filter"); filterStr != "" {
		if err := json.Unmarshal([]byte(filterStr), &filterData); err != nil {
			h.logger.WithError(ctx.Request.Context(), err).Warn("Invalid filter format")
			ctx.JSON(http.StatusBadRequest, gin.H{
				"message": "Invalid filter format",
			})
			return
		}
	}

	sortBy := ctx.Query("sortBy")
	rawSortOrder := ctx.Query("sortOrder")
	var sortOrder string

	// Only interpret and validate sortOrder when sortBy is provided
	if sortBy != "" {
		if rawSortOrder == "" {
			sortOrder = "asc" // Default to ascending when a sort column is specified
		} else {
			sortOrder = rawSortOrder
		}

		if sortOrder != "asc" && sortOrder != "desc" {
			ctx.JSON(http.StatusBadRequest, gin.H{
				"message": "sortOrder must be 'asc' or 'desc'",
			})
			return
		}
	}

	workspaceID := workspaceIDFromContext(ctx)

	cursorCreatedAtStr := ctx.Query("cursorCreatedAt")
	cursorID := ctx.Query("cursorId")
	useCursor := ctx.Query("cursor") == "true" || cursorCreatedAtStr != "" || cursorID != ""

	var result map[string]interface{}
	var err error
	if useCursor && sortBy == "" && len(filterData) == 0 && pagination.Search == "" {
		if (cursorCreatedAtStr == "") != (cursorID == "") {
			ctx.JSON(http.StatusBadRequest, gin.H{
				"message": "cursorCreatedAt and cursorId must both be provided together",
			})
			return
		}
		var cursorCreatedAt *time.Time
		if cursorCreatedAtStr != "" {
			parsed, parseErr := time.Parse(time.RFC3339Nano, cursorCreatedAtStr)
			if parseErr != nil {
				ctx.JSON(http.StatusBadRequest, gin.H{
					"message": "Invalid cursorCreatedAt timestamp (expected RFC3339)",
				})
				return
			}
			cursorCreatedAt = &parsed
			if _, uuidErr := uuid.Parse(cursorID); uuidErr != nil {
				ctx.JSON(http.StatusBadRequest, gin.H{
					"message": "Invalid cursorId (expected UUID)",
				})
				return
			}
		}
		result, err = h.service.GetTableDataKeyset(ctx.Request.Context(), uri.TableID, workspaceID, cursorCreatedAt, cursorID, pagination.Limit)
	} else {
		result, err = h.service.GetTableData(ctx.Request.Context(), uri.TableID, workspaceID, pagination.Page, pagination.Limit, filterData, pagination.Search, sortBy, sortOrder)
	}
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get table data")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, result)
}

// GetTableStatus handles GET /api/v1/tables/:tableId/status
func (h *handler) GetTableStatus(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid table ID",
		})
		return
	}

	var req requests.GetStatusRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid query parameters",
		})
		return
	}

	// Validate request based on targetType
	if validationErrors := req.Validate(); len(validationErrors) > 0 {
		// Return first validation error for backward compatibility
		for _, msg := range validationErrors {
			ctx.JSON(http.StatusBadRequest, gin.H{
				"message": msg,
			})
			return
		}
	}

	userID := ctx.GetString("user_id")
	workspaceID := workspaceIDFromContext(ctx)

	result, err := h.service.GetStatus(ctx.Request.Context(), uri.TableID, workspaceID, userID, req.TargetType, req.ParseRowIDs(), req.CellID, req.ColumnID, req.JobID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get status")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":         "Status retrieved successfully",
		"shouldPoll":      result["shouldPoll"],
		"data":            result["data"],
		"jobErrorMessage": result["jobErrorMessage"],
	})
}

// UpdateTable handles PATCH /api/v1/tables/:tableId
func (h *handler) UpdateTable(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid table ID",
		})
		return
	}

	var updates map[string]interface{}
	if err := ctx.ShouldBindJSON(&updates); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	// Allowlist only legitimate client-mutable fields to prevent mass assignment
	// (e.g. overwriting workspaceId, id, isPreview, status, limits, or ownership fields).
	allowedTableUpdateFields := map[string]bool{
		"name":          true,
		"description":   true,
		"settings":      true,
		"workbookId":    true,
		"workbookOrder": true,
		"isActive":      true,
	}
	sanitized := make(map[string]interface{}, len(updates)+1)
	for k, v := range updates {
		if allowedTableUpdateFields[k] {
			sanitized[k] = v
		}
	}

	// Auto-inject updatedByUserId from authenticated user
	userID := ctx.GetString("user_id")
	sanitized["updatedByUserId"] = userID

	table, err := h.service.UpdateTable(ctx.Request.Context(), uri.TableID, workspaceID, sanitized)
	if err != nil {
		handleError(ctx, err, "Failed to update table")
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Table instance updated successfully",
		"data":    h.toTableResponseForCaller(ctx, table),
	})
}

// DuplicateTable handles POST /api/v1/tables/:tableId/duplicate
func (h *handler) DuplicateTable(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	table, err := h.service.DuplicateTable(ctx.Request.Context(), uri.TableID, workspaceID, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to duplicate table")
		middleware.HandleError(ctx, err)
		return
	}

	respondCreated(ctx, "Table instance duplicated successfully", h.toTableResponseForCaller(ctx, table))
}

// UpdateCell handles PATCH /api/v1/tables/:tableId/cell
func (h *handler) UpdateCell(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid table ID",
		})
		return
	}

	var req requests.UpdateCellRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")
	organizationID := ctx.GetString("organization_id")

	var query requests.UpdateCellQueryRequest
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var result map[string]interface{}
	var err error
	if req.OverrideOnly && req.IsManualOverride != nil {
		result, err = h.service.SetCellManualOverride(ctx.Request.Context(), uri.TableID, workspaceID, userID, req.RowID, req.ColumnID, *req.IsManualOverride, query.OnlyUpdatedCell)
	} else {
		result, err = h.service.UpdateCellWithOverride(ctx.Request.Context(), uri.TableID, workspaceID, userID, organizationID, req.RowID, req.ColumnID, req.Value, query.OnlyUpdatedCell, req.IsManualOverride)
	}
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update cell")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Cell updated successfully",
		"data":    result,
	})
}

// SetCellManualOverride handles PATCH /api/v1/tables/:tableId/cell/lock
func (h *handler) SetCellManualOverride(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid table ID"})
		return
	}

	var req requests.SetCellLockRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var query requests.UpdateCellQueryRequest
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	result, err := h.service.SetCellManualOverride(ctx.Request.Context(), uri.TableID, workspaceID, userID, req.RowID, req.ColumnID, req.IsManualOverride, query.OnlyUpdatedCell)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update cell lock")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Cell lock updated successfully",
		"data":    result,
	})
}

// UpdateCellsBulk handles PATCH /api/v1/tables/:tableId/cells/bulk
func (h *handler) UpdateCellsBulk(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid table ID"})
		return
	}

	var req requests.BulkUpdateCellsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")
	organizationID := ctx.GetString("organization_id")

	resp, err := h.service.BulkUpdateCells(ctx.Request.Context(), uri.TableID, workspaceID, userID, organizationID, &req)
	if err != nil {
		// atomic=true with validation failures: return 422 with the full response body
		if domainErr, ok := backenderr.IsDomainError(err); ok && domainErr.StatusCode == http.StatusUnprocessableEntity && resp != nil {
			ctx.JSON(http.StatusUnprocessableEntity, resp)
			return
		}
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, resp)
}

// GetRowHistory handles GET /api/v1/tables/:tableId/rows/:rowId/history
func (h *handler) GetRowHistory(ctx *gin.Context) {
	var uri requests.RowHistoryURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid table or row ID"})
		return
	}
	var query requests.RowHistoryQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "page and limit must be positive whole numbers"})
		return
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Limit < 1 {
		query.Limit = services.RowHistoryDefaultLimit
	}
	if query.Limit > services.RowHistoryMaxLimit {
		query.Limit = services.RowHistoryMaxLimit
	}

	result, err := h.service.GetRowHistory(ctx.Request.Context(), uri.TableID, workspaceIDFromContext(ctx), uri.RowID, query.Page, query.Limit)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get row history")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, result)
}

// AddRowsToTable handles POST /api/v1/tables/:tableId/rows
func (h *handler) AddRowsToTable(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		handleValidationError(ctx, err)
		return
	}
	userID := ctx.GetString("user_id")

	var req requests.CreateTableRowRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		handleValidationError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	// Get max rows from context (set by entitlement middleware)
	maxRows, exists := ctx.Get("max_rows_per_table")
	if !exists {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "max rows limit not found"})
		return
	}
	maxRowsInt, ok := maxRows.(int)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "invalid max rows type"})
		return
	}

	rows, err := h.service.AddRowsToTable(ctx.Request.Context(), uri.TableID, workspaceID, userID, req, maxRowsInt)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to add rows to table")
		handleError(ctx, err, "Failed to add rows to table")
		return
	}

	// Convert to response format
	rowResponses := make([]responses.TableRowResponse, len(rows))
	for i, row := range rows {
		rowResponses[i] = responses.TableRowResponse{
			ID:        row.ID,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		}
	}

	respondCreated(ctx, fmt.Sprintf("%d rows added successfully to table %s", req.Count, uri.TableID), rowResponses)
}

// RunTable handles POST /api/v1/tables/:tableId/run
func (h *handler) RunTable(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid table ID",
		})
		return
	}

	userID := ctx.GetString("user_id")
	workspaceID := workspaceIDFromContext(ctx)

	var req requests.RunTableRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// The organization is the one the membership middleware resolved for the workspace;
	// a client-supplied value would let a run bill or reserve credits on another org.
	req.OrganizationID = ctx.GetString("organization_id")
	req.IdempotencyKey = strings.TrimSpace(ctx.GetHeader("Idempotency-Key"))
	req.SkipInFlightCells = true

	// Run table execution for the validated workspace
	jobBatches, err := h.service.RunTable(ctx.Request.Context(), uri.TableID, userID, workspaceID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to run table execution")

		var domainErr *backenderr.DomainError
		if errors.As(err, &domainErr) {
			switch domainErr.Code {
			case backenderr.CodeInsufficientCredits:
				resp := gin.H{
					"message":        domainErr.Message,
					"code":           domainErr.Code,
					"affordableRows": domainErr.Details["affordableRows"],
				}
				ctx.JSON(http.StatusPaymentRequired, resp)
				return
			case backenderr.CodeCreditsConcurrentlyConsumed:
				ctx.JSON(http.StatusConflict, gin.H{
					"message": domainErr.Message,
					"code":    domainErr.Code,
				})
				return
			case backenderr.CodeRichAPINotConnected:
				writeContractError(ctx, domainErr)
				return
			}
		}

		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": fmt.Sprintf("%d job(s) created and queued successfully", len(jobBatches)),
		"data":    jobBatches,
	})
}

// RunEstimate handles POST /api/v1/tables/:tableId/run-estimate.
// It returns how many rows a run would touch and what it would cost, with no side effects.
func (h *handler) RunEstimate(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid table ID"})
		return
	}

	var req requests.RunEstimateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	estimate, err := h.service.EstimateRun(ctx.Request.Context(), uri.TableID, ctx.GetString("workspace_id"), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to estimate table run")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, estimate)
}

// GetActiveJobs handles GET /api/v1/tables/:tableId/jobs/active.
func (h *handler) GetActiveJobs(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid table ID"})
		return
	}

	jobs, err := h.service.GetActiveJobs(ctx.Request.Context(), uri.TableID, ctx.GetString("workspace_id"))
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list active table jobs")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, jobs)
}

// GetColumnStats handles GET /api/v1/tables/:tableId/column-stats.
func (h *handler) GetColumnStats(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid table ID"})
		return
	}

	stats, err := h.service.GetColumnStats(ctx.Request.Context(), uri.TableID, ctx.GetString("workspace_id"))
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to count column cells")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, stats)
}

// CancelTableJobs handles POST /api/v1/tables/:tableId/cancel-jobs
func (h *handler) CancelTableJobs(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid table ID",
		})
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	// Optional body {jobId}: cancel only that job. No body cancels every job on the table.
	var body struct {
		JobID string `json:"jobId"`
	}
	if ctx.Request.ContentLength != 0 {
		if err := ctx.ShouldBindJSON(&body); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request body"})
			return
		}
	}

	cancelledCount, err := h.service.CancelTableJobs(ctx.Request.Context(), uri.TableID, workspaceID, body.JobID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to cancel table jobs")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("Cancelled %d job(s)", cancelledCount),
		"data": gin.H{
			"cancelledCount": cancelledCount,
		},
	})
}

// TestAI handles POST /api/v1/workspaces/test-ai
func (h *handler) TestAI(ctx *gin.Context) {
	var req requests.TestAIRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		handleValidationError(ctx, err)
		return
	}

	// Call service to test AI
	response, err := h.service.TestAI(ctx.Request.Context(), workspaceIDFromContext(ctx), "", &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to test AI")
		middleware.HandleError(ctx, err)
		return
	}

	// Check if all results have errors - if so, return error status
	if response != nil && len(response.Results) > 0 {
		allFailed := true
		var firstError string
		for _, result := range response.Results {
			if result.Error == nil {
				allFailed = false
				break
			}
			if firstError == "" && result.Error != nil {
				firstError = *result.Error
			}
		}

		if allFailed && firstError != "" {
			ctx.JSON(categorizeAIError(firstError), gin.H{
				"message": firstError,
			})
			return
		}
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "AI test completed successfully",
		"data":    response,
	})
}

// ==================== FORMULA ENDPOINTS ====================

// GenerateFormula delegates to FormulaHandler
func (h *handler) GenerateFormula(ctx *gin.Context) {
	h.formulaHandler.GenerateFormula(ctx)
}

// ==================== ADMIN ENDPOINTS ====================

// AdminDeleteUser handles DELETE /api/v1/admin/users?userId=...
func (h *handler) AdminDeleteUser(ctx *gin.Context) {
	userID := ctx.Query("userId")
	if userID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "userId is required"})
		return
	}

	if err := h.service.AdminDeleteUser(ctx.Request.Context(), userID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to admin delete user")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "User deleted successfully"})
}

// AdminListUsers handles GET /api/v1/admin/users/list?search=&page=&limit=
func (h *handler) AdminListUsers(ctx *gin.Context) {
	var query requests.PaginationQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.AdminListUsers(ctx.Request.Context(), query.Search, query.Page, query.Limit)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list users")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to list users"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Users fetched successfully", "data": result["data"], "pagination": result["pagination"]})
}

// AdminListWorkspaces handles GET /api/v1/admin/workspaces?search=&page=&limit=
func (h *handler) AdminListWorkspaces(ctx *gin.Context) {
	var query requests.PaginationQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.AdminListWorkspaces(ctx.Request.Context(), query.Search, query.Page, query.Limit)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list workspaces")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to list workspaces"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Workspaces fetched successfully", "data": result["data"], "pagination": result["pagination"]})
}

// AdminGetWorkspace handles GET /api/v1/admin/workspaces/:workspaceID
func (h *handler) AdminGetWorkspace(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceID")
	if workspaceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceID is required"})
		return
	}

	result, err := h.service.AdminGetWorkspace(ctx.Request.Context(), workspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get workspace")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to get workspace"})
		return
	}
	if result == nil {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "Workspace not found"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Workspace fetched successfully", "data": result})
}

// AdminDeleteWorkspace handles DELETE /api/v1/admin/workspaces/:workspaceID
func (h *handler) AdminDeleteWorkspace(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceID")
	if workspaceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceID is required"})
		return
	}

	if err := h.service.AdminDeleteWorkspace(ctx.Request.Context(), workspaceID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to admin delete workspace")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Workspace deleted successfully"})
}

// AdminGetCopilotChats handles
// GET /api/v1/admin/copilot/chats
func (h *handler) AdminGetCopilotChats(ctx *gin.Context) {
	var req requests.AdminGetCopilotChatsRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	req.SetDefaults()
	if validationMsg := req.Validate(); validationMsg != "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": validationMsg})
		return
	}

	result, err := h.service.AdminGetCopilotChats(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list admin copilot chats")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to list copilot chats"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Copilot chats fetched successfully",
		"data":       result["data"],
		"pagination": result["pagination"],
	})
}

// AdminGetCopilotMessages handles
// GET /api/v1/admin/copilot/chats/:chatId/messages
func (h *handler) AdminGetCopilotMessages(ctx *gin.Context) {
	var uri requests.CopilotChatURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "chatId must be a valid UUID"})
		return
	}

	var req requests.AdminGetCopilotMessagesRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	req.SetDefaults()
	if validationMsg := req.Validate(); validationMsg != "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": validationMsg})
		return
	}

	result, err := h.service.AdminGetCopilotMessages(ctx.Request.Context(), uri.ChatID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list admin copilot messages")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to list copilot messages"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Copilot messages fetched successfully",
		"data":       result["data"],
		"pagination": result["pagination"],
	})
}
