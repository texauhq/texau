package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ValidateFormula handles POST /api/v1/formula/validate
func (h *handler) ValidateFormula(ctx *gin.Context) {
	// Bind URI parameters

	// Parse request body
	var req requests.ValidateFormulaRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Extract workspace ID from headers
	workspaceID := workspaceIDFromContext(ctx)

	if workspaceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Workspace ID is required",
		})
		return
	}

	// Validate formula using service
	result, err := h.service.ValidateFormula(ctx.Request.Context(), req.TableID, workspaceID, req.Formula)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to validate formula")
		middleware.HandleError(ctx, err)
		return
	}

	// Set message based on validation result
	message := "Formula is valid"
	if !result.Valid {
		message = "Formula validation failed"
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": message,
		"data":    result,
	})
}
