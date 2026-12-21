package handlers

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// CreateExport handles POST /api/v1/tables/:tableId/export
func (h *handler) CreateExport(ctx *gin.Context) {
	// Get tableId from URL param
	tableID := ctx.Param("tableId")
	if tableID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "tableId is required",
		})
		return
	}

	// Get workspace ID and user ID from context (set by middleware)
	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	if workspaceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "X-Workspace-Id header is required",
		})
		return
	}

	if userID == "" {
		ctx.JSON(http.StatusUnauthorized, gin.H{
			"message": "Unauthorized",
		})
		return
	}

	// Parse request body for optional fields (columnIds, rowIds, filter)
	var bodyReq requests.CreateExportRequest
	if err := ctx.ShouldBindJSON(&bodyReq); err != nil {
		// Empty body is acceptable (all fields are optional)
		// But malformed JSON should fail
		if err != io.EOF {
			h.logger.WithError(ctx.Request.Context(), err).Warn("Invalid request body")
			ctx.JSON(http.StatusBadRequest, gin.H{
				"message": "Invalid request body",
			})
			return
		}
	}

	// Validate request
	if err := bodyReq.Validate(); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Create export request with parsed fields
	req := requests.CreateExportRequest{
		TableID:     tableID,
		WorkspaceID: workspaceID,
		UserID:      userID,
		ColumnIDs:   bodyReq.ColumnIDs,
		Filter:      bodyReq.Filter,
	}

	// Call service to create export job with 30-second timeout
	requestCtx, cancel := context.WithTimeout(ctx.Request.Context(), 30*time.Second)
	defer cancel()

	job, err := h.service.CreateExportCSVJob(requestCtx, req)
	if err != nil {
		h.logger.WithError(requestCtx, err).Error("Failed to create export job")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Export job created successfully",
		"data":    job,
	})
}

// GetExport handles GET /api/v1/exports/:exportId
func (h *handler) GetExport(ctx *gin.Context) {
	// Get exportId from URL param
	exportID := ctx.Param("exportId")
	if exportID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "exportId is required",
		})
		return
	}

	// Get workspace ID from context (set by middleware)
	workspaceID := workspaceIDFromContext(ctx)

	if workspaceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "X-Workspace-Id header is required",
		})
		return
	}

	// The id column is a uuid: a malformed id is a missing job, not a database failure.
	if _, err := uuid.Parse(exportID); err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{
			"message": "Export job not found",
		})
		return
	}

	// Call service to get export job with 10-second timeout
	requestCtx, cancel := context.WithTimeout(ctx.Request.Context(), 10*time.Second)
	defer cancel()

	job, err := h.service.GetExportCSVJob(requestCtx, exportID, workspaceID, ctx.GetString("user_id"))
	if err != nil {
		h.logger.WithError(requestCtx, err).Error("Failed to get export job")
		if _, ok := backendErrors.IsDomainError(err); !ok {
			ctx.JSON(http.StatusInternalServerError, gin.H{
				"message": "Failed to get export job",
			})
			return
		}
		ctx.JSON(http.StatusNotFound, gin.H{
			"message": "Export job not found",
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Export job retrieved successfully",
		"data":    job,
	})
}
