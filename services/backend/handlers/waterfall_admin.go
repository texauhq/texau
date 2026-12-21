package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// CreateWaterfallTemplateAdmin handles POST /api/v1/admin/waterfall-templates.
func (h *handler) CreateWaterfallTemplateAdmin(ctx *gin.Context) {
	var req requests.CreateWaterfallTemplateAdminRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	userID := ctx.GetString("user_id")
	resp, err := h.service.CreateWaterfallTemplateAdmin(ctx.Request.Context(), userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create waterfall template")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{"failed to create waterfall template"},
		})
		return
	}

	if !resp.Success {
		statusCode := http.StatusBadRequest
		if len(resp.Errors) > 0 && strings.Contains(strings.ToLower(resp.Errors[0]), "already exists") {
			statusCode = http.StatusConflict
		}
		ctx.JSON(statusCode, resp)
		return
	}

	ctx.JSON(http.StatusCreated, resp)
}

// UpdateWaterfallTemplateAdmin handles PATCH /api/v1/admin/waterfall-templates/:id.
func (h *handler) UpdateWaterfallTemplateAdmin(ctx *gin.Context) {
	var uri requests.WaterfallTemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	var req requests.UpdateWaterfallTemplateAdminRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	resp, err := h.service.UpdateWaterfallTemplateAdmin(ctx.Request.Context(), uri.TemplateID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update waterfall template")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{"failed to update waterfall template"},
		})
		return
	}

	if !resp.Success {
		statusCode := http.StatusBadRequest
		if len(resp.Errors) > 0 && strings.Contains(strings.ToLower(resp.Errors[0]), "not found") {
			statusCode = http.StatusNotFound
		}
		ctx.JSON(statusCode, resp)
		return
	}

	ctx.JSON(http.StatusOK, resp)
}
