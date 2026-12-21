package middleware

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// WorkspaceEntitlement validates that workspace has required feature entitlements
type WorkspaceEntitlement struct {
	repo    data.RepositoryManager
	logger  *clients.Logger
	service services.Service
}

// NewWorkspaceEntitlement creates a new workspace entitlement middleware
func NewWorkspaceEntitlement(repo data.RepositoryManager, logger *clients.Logger, service services.Service) *WorkspaceEntitlement {
	return &WorkspaceEntitlement{
		repo:    repo,
		logger:  logger,
		service: service,
	}
}

// RequireFeature returns a middleware handler that checks if workspace has a specific feature
func (m *WorkspaceEntitlement) RequireFeature(feature models.EntitlementFeature) gin.HandlerFunc {
	return func(c *gin.Context) {
		workspaceID := getWorkspaceID(c)
		if workspaceID == "" {
			AbortWithDomainError(c, errors.NewValidationError("Workspace ID is required", nil))
			return
		}

		// Check per-request cache first (avoids duplicate DB queries when middlewares are chained)
		entitlement, err := m.getCachedOrFetchEntitlement(c, workspaceID)
		if err != nil {
			m.logger.WithError(c.Request.Context(), err).Error("Failed to get workspace entitlement")
			AbortWithDomainError(c, errors.NewInternalError("Unable to verify workspace plan", err))
			return
		}

		// Check if workspace has the required feature
		if !entitlement.HasFeature(feature) {
			m.logger.WithContext(c.Request.Context()).Warn("Workspace does not have required feature: " + string(feature))
			AbortWithDomainError(c, errors.NewForbiddenError("Your workspace plan does not include access to this feature. Please upgrade your plan.", nil))
			return
		}

		c.Next()
	}
}

// RequireMultipleFeatures returns a middleware that checks if workspace has ALL specified features
func (m *WorkspaceEntitlement) RequireMultipleFeatures(features ...models.EntitlementFeature) gin.HandlerFunc {
	return func(c *gin.Context) {
		workspaceID := getWorkspaceID(c)
		if workspaceID == "" {
			AbortWithDomainError(c, errors.NewValidationError("Workspace ID is required", nil))
			return
		}

		// Check per-request cache first (avoids duplicate DB queries when middlewares are chained)
		entitlement, err := m.getCachedOrFetchEntitlement(c, workspaceID)
		if err != nil {
			m.logger.WithError(c.Request.Context(), err).Error("Failed to get workspace entitlement")
			AbortWithDomainError(c, errors.NewInternalError("Unable to verify workspace plan", err))
			return
		}

		// Check each required feature
		var missingFeatures []string
		for _, feature := range features {
			if !entitlement.HasFeature(feature) {
				missingFeatures = append(missingFeatures, string(feature))
			}
		}

		if len(missingFeatures) > 0 {
			m.logger.WithContext(c.Request.Context()).Warn("Workspace missing required features")
			AbortWithDomainError(c, errors.NewForbiddenError("Your workspace plan does not include access to these features. Please upgrade your plan.", nil))
			return
		}

		c.Next()
	}
}

// QuotaType represents the type of quota to check
type QuotaType string

const (
	QuotaTables    QuotaType = "tables"
	QuotaWorkbooks QuotaType = "workbooks"
	QuotaMembers   QuotaType = "members"
	QuotaTableRun  QuotaType = "table_run"
	QuotaSchedules QuotaType = "schedules"
)

// RequireQuota checks if workspace has quota available for the specified resource
func (m *WorkspaceEntitlement) RequireQuota(quotaType QuotaType) gin.HandlerFunc {
	return func(c *gin.Context) {
		workspaceID := getWorkspaceID(c)
		if workspaceID == "" {
			AbortWithDomainError(c, errors.NewValidationError("Workspace ID is required", nil))
			return
		}

		// Check per-request cache first (avoids duplicate DB queries when middlewares are chained)
		entitlement, err := m.getCachedOrFetchEntitlement(c, workspaceID)
		if err != nil {
			m.logger.WithError(c.Request.Context(), err).Error("Failed to get workspace entitlement")
			AbortWithDomainError(c, errors.NewInternalError("Unable to verify workspace plan", err))
			return
		}

		// Check quota based on type
		var hasQuota bool
		var errorMsg string
		var totalLiveTables int
		var totalMembers *int

		// Extract quota values from entitlement
		var maxConcurrentSchedules *int
		switch ent := entitlement.(type) {
		case *models.WorkspaceEntitlement:
			totalLiveTables = ent.TotalLiveTables
			totalMembers = ent.TotalMembers
			maxConcurrentSchedules = ent.MaxConcurrentSchedules
		case *models.PlanWorkspaceEntitlement:
			totalLiveTables = ent.TotalLiveTables
			totalMembers = ent.TotalMembers
			maxConcurrentSchedules = ent.MaxConcurrentSchedules
		}

		switch quotaType {
		case QuotaSchedules:
			if maxConcurrentSchedules == nil {
				// Unlimited — no quota check needed
				hasQuota = true
				break
			}
			currentCount, err := m.repo.GetWorkspaceActiveScheduleCount(c.Request.Context(), workspaceID)
			if err != nil {
				m.logger.WithError(c.Request.Context(), err).Error("Failed to get active schedule count")
				AbortWithDomainError(c, errors.NewInternalError("Failed to check quota", err))
				return
			}
			hasQuota = currentCount < *maxConcurrentSchedules
			errorMsg = fmt.Sprintf("You have reached your scheduled job limit (%d/%d). Please pause or delete an existing schedule to create a new one, or upgrade your plan.",
				currentCount, *maxConcurrentSchedules)

		case QuotaTables:
			// Use the service's CheckTableQuota method
			if err := m.service.CheckTableQuota(c.Request.Context(), workspaceID); err != nil {
				m.logger.WithContext(c.Request.Context()).Warn("Workspace quota exceeded for tables")
				AbortWithDomainError(c, errors.NewDomainError(errors.CodeQuotaExceeded, err.Error(), http.StatusForbidden, nil))
				return
			}
			hasQuota = true

		case QuotaWorkbooks:
			if err := m.service.CheckWorkbookQuota(c.Request.Context(), workspaceID); err != nil {
				m.logger.WithContext(c.Request.Context()).Warn("Workspace quota exceeded for workbooks")
				AbortWithDomainError(c, errors.Transform(err))
				return
			}
			hasQuota = true

		case QuotaMembers:
			currentCount, err := m.repo.GetWorkspaceMemberCount(c.Request.Context(), workspaceID)
			if err != nil {
				m.logger.WithError(c.Request.Context(), err).Error("Failed to get member count")
				AbortWithDomainError(c, errors.NewInternalError("Failed to check quota", err))
				return
			}
			// nil means unlimited members
			if totalMembers != nil && currentCount >= *totalMembers {
				m.logger.WithContext(c.Request.Context()).Warn("Workspace quota exceeded for members")
				AbortWithDomainError(c, errors.SeatLimitReached(currentCount, *totalMembers))
				return
			}
			hasQuota = true

		case QuotaTableRun:
			// Get tableId from URL params
			tableID := c.Param("tableId")
			if tableID == "" {
				AbortWithDomainError(c, errors.NewValidationError("Table ID is required", nil))
				return
			}

			// Get the table to check if it's already active
			table, err := m.repo.GetTableByID(c.Request.Context(), tableID, workspaceID)
			if err != nil {
				m.logger.WithError(c.Request.Context(), err).Error("Failed to get table")
				AbortWithDomainError(c, errors.NewNotFoundError("Table not found"))
				return
			}

			// If table is already active, allow the run (it's already counted in quota)
			if table.IsActive {
				hasQuota = true
			} else {
				// Table is not active, check if we have quota to run it
				currentCount, err := m.repo.GetWorkspaceActiveTableCount(c.Request.Context(), workspaceID)
				if err != nil {
					m.logger.WithError(c.Request.Context(), err).Error("Failed to get active table count")
					AbortWithDomainError(c, errors.NewInternalError("Failed to check quota", err))
					return
				}
				hasQuota = currentCount < totalLiveTables
				errorMsg = fmt.Sprintf("You have reached your active table limit (%d/%d). Please delete an existing table or upgrade your plan to run more tables.",
					currentCount, totalLiveTables)
			}

		default:
			// Handle unexpected quota types explicitly to avoid confusing quota errors
			m.logger.WithContext(c.Request.Context()).Warn("Unsupported quota type: " + string(quotaType))
			AbortWithDomainError(c, errors.NewValidationError("Unsupported quota type", nil))
			return
		}

		if !hasQuota {
			m.logger.WithContext(c.Request.Context()).Warn("Workspace quota exceeded for " + string(quotaType))
			AbortWithDomainError(c, errors.NewDomainError(errors.CodeQuotaExceeded, errorMsg, http.StatusForbidden, nil))
			return
		}

		c.Next()
	}
}

// getWorkspaceID extracts workspace ID from params or headers
func getWorkspaceID(c *gin.Context) string {
	// Try URL params first
	workspaceID := c.Param("workspaceId")
	if workspaceID != "" {
		return workspaceID
	}

	// Fallback to headers
	if v := c.GetHeader("X-Workspace-Id"); v != "" {
		return v
	}
	if v := c.GetHeader("workspaceId"); v != "" {
		return v
	}

	return ""
}

// LoadEntitlement fetches the raw workspace entitlement once per request and stores it in
// the Go request context so downstream service calls can retrieve it via
// contextkeys.WorkspaceEntitlement instead of hitting the DB again.
// It is a non-blocking middleware: on error it logs a warning and continues.
func (m *WorkspaceEntitlement) LoadEntitlement() gin.HandlerFunc {
	return func(c *gin.Context) {
		workspaceID := getWorkspaceID(c)
		if workspaceID == "" {
			c.Next()
			return
		}
		// Skip if already loaded (e.g. by a previous middleware on the same request)
		if c.Request.Context().Value(contextkeys.WorkspaceEntitlement) != nil {
			c.Next()
			return
		}
		entitlement, err := m.repo.GetWorkspaceEntitlement(c.Request.Context(), workspaceID)
		if err != nil {
			m.logger.WithError(c.Request.Context(), err).Warn("Failed to preload workspace entitlement")
			c.Next()
			return
		}
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), contextkeys.WorkspaceEntitlement, entitlement))
		c.Set("workspace_entitlement", entitlement)
		c.Next()
	}
}

// getCachedOrFetchEntitlement returns the entitlement from the Gin context cache if available,
// otherwise fetches from DB and caches it. This eliminates duplicate DB queries when
// multiple entitlement middlewares (RequireFeature + RequireQuota) are chained on the same route.
func (m *WorkspaceEntitlement) getCachedOrFetchEntitlement(c *gin.Context, workspaceID string) (models.EntitlementChecker, error) {
	// Check Go request context first — set by LoadEntitlement middleware or a prior call.
	if ent, ok := c.Request.Context().Value(contextkeys.WorkspaceEntitlement).(*models.WorkspaceEntitlement); ok && ent != nil {
		return ent, nil
	}
	if cached, exists := c.Get("workspace_entitlement"); exists {
		if ent, ok := cached.(models.EntitlementChecker); ok {
			return ent, nil
		}
		m.logger.WithContext(c.Request.Context()).Warn(fmt.Sprintf("workspace_entitlement cache type assertion failed: got %T", cached))
	}
	entitlement, err := m.getEffectiveEntitlement(c.Request.Context(), workspaceID)
	if err != nil {
		return nil, err
	}
	c.Set("workspace_entitlement", entitlement)
	// Propagate raw WorkspaceEntitlement into the request context so services can read it.
	if we, ok := entitlement.(*models.WorkspaceEntitlement); ok {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), contextkeys.WorkspaceEntitlement, we))
	}
	return entitlement, nil
}

// getEffectiveEntitlement returns the workspace's entitlement snapshot: the plan that is paid for.
// A pending plan change counts only when its payment moves the snapshot (handleInvoicePaid).
func (m *WorkspaceEntitlement) getEffectiveEntitlement(ctx context.Context, workspaceID string) (models.EntitlementChecker, error) {
	workspaceEntitlement, err := m.repo.GetWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get workspace entitlement: %w", err)
	}

	return workspaceEntitlement, nil
}

// RequireRowLimit retrieves and attaches the workspace's row limit (RowsPerTable) to the context
// This generic middleware can be used for CSV upload, add row, and other row-based operations
func (m *WorkspaceEntitlement) RequireRowLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		workspaceID := getWorkspaceID(c)
		if workspaceID == "" {
			AbortWithDomainError(c, errors.NewValidationError("Workspace ID is required", nil))
			return
		}

		// Check per-request cache first (avoids duplicate DB queries when middlewares are chained)
		entitlement, err := m.getCachedOrFetchEntitlement(c, workspaceID)
		if err != nil {
			m.logger.WithError(c.Request.Context(), err).Error("Failed to get workspace entitlement")
			AbortWithDomainError(c, errors.NewInternalError("Unable to verify workspace plan", err))
			return
		}

		// Extract max rows from entitlement
		var maxRows int
		switch ent := entitlement.(type) {
		case *models.WorkspaceEntitlement:
			maxRows = ent.RowsPerTable
		case *models.PlanWorkspaceEntitlement:
			maxRows = ent.RowsPerTable
		}

		// Attach max rows to context for handlers to use
		c.Set("max_rows_per_table", maxRows)

		c.Next()
	}
}
