package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ListNotifications returns the paginated in-app notification feed for the authenticated user.
// GET /notifications?page=1&limit=20
func (h *handler) ListNotifications(c *gin.Context) {
	userID, ok := h.requireUserID(c)
	if !ok {
		return
	}

	var req requests.ListNotificationsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.service.ListNotifications(c.Request.Context(), userID, req.Page, req.Limit)
	if err != nil {
		h.logger.WithError(c.Request.Context(), err).Error("ListNotifications failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch notifications"})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// GetUnreadNotificationCount returns the unread badge count for the authenticated user.
// GET /notifications/unread-count
func (h *handler) GetUnreadNotificationCount(c *gin.Context) {
	userID, ok := h.requireUserID(c)
	if !ok {
		return
	}

	count, err := h.service.GetUnreadNotificationCount(c.Request.Context(), userID)
	if err != nil {
		h.logger.WithError(c.Request.Context(), err).Error("GetUnreadNotificationCount failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch unread count"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"count": count})
}

// MarkNotificationsRead marks specific notifications as read.
// POST /notifications/mark-read
func (h *handler) MarkNotificationsRead(c *gin.Context) {
	userID, ok := h.requireUserID(c)
	if !ok {
		return
	}

	var req requests.MarkReadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.MarkNotificationsRead(c.Request.Context(), userID, req.AuditLogIDs); err != nil {
		h.logger.WithError(c.Request.Context(), err).Error("MarkNotificationsRead failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark notifications as read"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

// MarkAllNotificationsRead marks all notifications as read for the authenticated user.
// POST /notifications/mark-all-read
func (h *handler) MarkAllNotificationsRead(c *gin.Context) {
	userID, ok := h.requireUserID(c)
	if !ok {
		return
	}

	undoToken, err := h.service.MarkAllNotificationsRead(c.Request.Context(), userID)
	if err != nil {
		h.logger.WithError(c.Request.Context(), err).Error("MarkAllNotificationsRead failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark all notifications as read"})
		return
	}

	var token *string
	if undoToken != "" {
		token = &undoToken
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "undoToken": token})
}

// UndoMarkAllNotificationsRead marks the notifications from one mark-all-read unread again.
// POST /notifications/undo-read
func (h *handler) UndoMarkAllNotificationsRead(c *gin.Context) {
	userID, ok := h.requireUserID(c)
	if !ok {
		return
	}

	var req requests.UndoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UndoMarkAllNotificationsRead(c.Request.Context(), userID, req.UndoToken); err != nil {
		middleware.HandleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// requireUserID extracts user_id from the Gin context (set by auth middleware) and
// writes a 401 if absent. Returns the ID and true on success.
func (h *handler) requireUserID(c *gin.Context) (string, bool) {
	v, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return "", false
	}
	id, ok := v.(string)
	if !ok || id == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return "", false
	}
	return id, true
}
