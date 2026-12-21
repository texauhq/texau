package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

type listRunsQuery struct {
	TableID string `form:"tableId" binding:"omitempty,uuid"`
	UserID  string `form:"userId" binding:"omitempty,uuid"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

// pageAndLimit applies the run log paging rules: page from 1, limit 20 by default, at most 100.
func pageAndLimit(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}

func writePage(ctx *gin.Context, data any, message string, total, page, limit int) {
	ctx.JSON(http.StatusOK, responses.PaginatedResponse{
		Data:    data,
		Message: message,
		Pagination: responses.PaginationInfo{
			Page: page, Limit: limit, Total: total, TotalPages: (total + limit - 1) / limit,
		},
	})
}

// ListRuns handles GET /workspaces/:workspaceId/runs.
func (h *handler) ListRuns(ctx *gin.Context) {
	var q listRunsQuery
	if err := ctx.ShouldBindQuery(&q); err != nil {
		handleValidationError(ctx, err)
		return
	}
	page, limit := pageAndLimit(q.Page, q.Limit)

	runs, total, err := h.service.ListRuns(ctx.Request.Context(), ctx.Param("workspaceId"), models.RunLogFilter{
		TableID: q.TableID, UserID: q.UserID, Limit: limit, Offset: (page - 1) * limit,
	})
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list runs")
		handleError(ctx, err, "Failed to list runs")
		return
	}
	if runs == nil {
		runs = []models.RunLogEntry{}
	}
	writePage(ctx, runs, "Runs fetched successfully", total, page, limit)
}
