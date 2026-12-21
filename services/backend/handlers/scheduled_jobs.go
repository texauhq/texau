package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== SCHEDULED JOB ENDPOINTS ====================

// CreateScheduledJob handles POST /api/v1/workspaces/:workspaceId/schedules
// Creates a new scheduled job for the specified workspace
func (h *handler) CreateScheduledJob(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	// Parse workspace ID from URL
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId must be a valid UUID",
		})
		return
	}

	// Parse request body
	var req requests.CreateScheduledJobRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Validate mode-specific required fields
	if err := req.Validate(); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Create scheduled job
	job, err := h.service.CreateScheduledJob(ctx.Request.Context(), uri.WorkspaceID, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create scheduled job")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Scheduled job created successfully",
		"data":    responses.ToScheduledJobResponse(job),
	})
}

// GetScheduledJob handles GET /api/v1/workspaces/:workspaceId/schedules/:scheduledJobId
// Retrieves a single scheduled job by ID
func (h *handler) GetScheduledJob(ctx *gin.Context) {
	// Parse URL parameters
	var uri requests.ScheduledJobURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and scheduledJobId must be valid UUIDs",
		})
		return
	}

	// Get scheduled job
	job, err := h.service.GetScheduledJobByID(ctx.Request.Context(), uri.WorkspaceID, uri.ScheduledJobID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get scheduled job")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Scheduled job fetched successfully",
		"data":    responses.ToScheduledJobResponse(job),
	})
}

// ListScheduledJobs handles GET /api/v1/workspaces/:workspaceId/schedules
// Lists all scheduled jobs for a workspace with pagination and filters
func (h *handler) ListScheduledJobs(ctx *gin.Context) {
	// Get workspace ID from header
	workspaceID := workspaceIDFromContext(ctx)

	// Parse query parameters
	var query requests.ListScheduledJobsQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get scheduled jobs
	result, err := h.service.GetScheduledJobsByWorkspace(ctx.Request.Context(), workspaceID, &query)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get scheduled jobs")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Scheduled jobs fetched successfully",
		"data":       result.Data,
		"pagination": result.Pagination,
	})
}

// UpdateScheduledJob handles PUT /api/v1/workspaces/:workspaceId/schedules/:scheduledJobId
// Updates an existing scheduled job
func (h *handler) UpdateScheduledJob(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	// Parse URL parameters
	var uri requests.ScheduledJobURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and scheduledJobId must be valid UUIDs",
		})
		return
	}

	// Parse request body
	var req requests.UpdateScheduledJobRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Update scheduled job
	job, err := h.service.UpdateScheduledJob(ctx.Request.Context(), uri.WorkspaceID, uri.ScheduledJobID, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update scheduled job")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Scheduled job updated successfully",
		"data":    responses.ToScheduledJobResponse(job),
	})
}

// DeleteScheduledJob handles DELETE /api/v1/workspaces/:workspaceId/schedules/:scheduledJobId
// Soft deletes a scheduled job
func (h *handler) DeleteScheduledJob(ctx *gin.Context) {
	// Parse URL parameters
	var uri requests.ScheduledJobURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and scheduledJobId must be valid UUIDs",
		})
		return
	}

	// Delete scheduled job
	err := h.service.DeleteScheduledJob(ctx.Request.Context(), uri.WorkspaceID, uri.ScheduledJobID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete scheduled job")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Scheduled job deleted successfully",
	})
}

// GetScheduledJobHistory handles GET /api/v1/workspaces/:workspaceId/schedules/:scheduledJobId/history
// Retrieves the execution history (job queue entries) for a scheduled job
func (h *handler) GetScheduledJobHistory(ctx *gin.Context) {
	// Parse URL parameters
	var uri requests.ScheduledJobURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and scheduledJobId must be valid UUIDs",
		})
		return
	}

	// Parse query parameters
	var query requests.ScheduledJobHistoryQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get job history
	result, err := h.service.GetScheduledJobHistory(ctx.Request.Context(), uri.WorkspaceID, uri.ScheduledJobID, &query)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get scheduled job history")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Scheduled job history fetched successfully",
		"data":       result.Data,
		"pagination": result.Pagination,
	})
}

// UpdateWorkspaceSchedulingConfig handles PATCH /api/v1/admin/workspaces/:workspaceId/scheduling-config
// Allows admins to override the minIntervalSeconds and/or maxConcurrentSchedules for a specific workspace
// without changing the plan template.
func (h *handler) UpdateWorkspaceSchedulingConfig(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceId")
	if workspaceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId is required"})
		return
	}

	var body struct {
		MinIntervalSeconds     *int `json:"minIntervalSeconds"`
		MaxConcurrentSchedules *int `json:"maxConcurrentSchedules"`
	}
	if err := ctx.ShouldBindJSON(&body); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	if err := h.service.UpdateWorkspaceSchedulingConfig(ctx.Request.Context(), workspaceID, body.MinIntervalSeconds, body.MaxConcurrentSchedules); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update workspace scheduling config")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Workspace scheduling config updated successfully"})
}
