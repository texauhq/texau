package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// AdminResetUserPassword handles POST /api/v1/admin/users/:userId/reset-password.
// Body (optional): {"password": "..."}. Without a password a local account is emailed a reset link.
func (h *handler) AdminResetUserPassword(ctx *gin.Context) {
	var req requests.AdminResetPasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		handleValidationError(ctx, err)
		return
	}

	userID := ctx.Param("userId")
	result, err := h.service.AdminResetUserPassword(ctx.Request.Context(), userID, req.Password)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).WithFields(logrus.Fields{
			"admin_id": ctx.GetString("user_id"),
			"user_id":  userID,
		}).Error("Admin password reset failed")
		middleware.HandleError(ctx, err)
		return
	}

	h.logger.WithContext(ctx.Request.Context()).WithFields(logrus.Fields{
		"admin_id": ctx.GetString("user_id"),
		"user_id":  result.UserID,
		"method":   result.Method,
	}).Info("Admin reset user password")
	ctx.JSON(http.StatusOK, gin.H{"message": "Password reset successfully", "data": result})
}

// AdminChangeUserEmail handles PATCH /api/v1/admin/users/:userId/email.
// Body: {"email": "new@example.com"}.
func (h *handler) AdminChangeUserEmail(ctx *gin.Context) {
	var req requests.AdminChangeEmailRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		handleValidationError(ctx, err)
		return
	}

	userID := ctx.Param("userId")
	result, err := h.service.AdminChangeUserEmail(ctx.Request.Context(), userID, req.Email)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).WithFields(logrus.Fields{
			"admin_id": ctx.GetString("user_id"),
			"user_id":  userID,
		}).Error("Admin email change failed")
		middleware.HandleError(ctx, err)
		return
	}

	h.logger.WithContext(ctx.Request.Context()).WithFields(logrus.Fields{
		"admin_id": ctx.GetString("user_id"),
		"user_id":  result.UserID,
	}).Info("Admin changed user email")
	ctx.JSON(http.StatusOK, gin.H{"message": "Email changed successfully", "data": result})
}
