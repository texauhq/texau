package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// AdminGetUpdateStatus handles GET /api/v1/admin/update-status (platform admin).
// It reports whether a newer release exists. It never fails the page for a GitHub problem: the
// service serves the last good answer, or "unknown" when there is none.
func (h *handler) AdminGetUpdateStatus(ctx *gin.Context) {
	ctx.Header("Cache-Control", "private, no-store")
	status, err := h.service.GetUpdateStatus(ctx.Request.Context())
	if err != nil {
		h.logger.WithFields(ctx.Request.Context(), logrus.Fields{"action": "get_update_status"}).WithError(err).Error("failed to read update status")
		ctx.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Could not load update status"})
		return
	}
	ctx.JSON(http.StatusOK, status)
}
