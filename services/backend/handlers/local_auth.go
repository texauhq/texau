package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// writeContractError writes the open-source route error body.
func writeContractError(ctx *gin.Context, err *backenderr.DomainError) {
	status := err.StatusCode
	if status == 0 {
		status = http.StatusInternalServerError
	}
	msg := err.Message
	ctx.JSON(status, gin.H{
		"success": false,
		"error":   msg,
		"message": msg,
		"code":    string(err.Code),
	})
}

// LocalSignup handles POST /api/v1/auth/signup.
func (h *handler) LocalSignup(ctx *gin.Context) {
	var req requests.LocalSignupRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeContractError(ctx, backenderr.NewDomainError(backenderr.CodeValidationFailed, "Validation failed", http.StatusBadRequest, nil))
		return
	}
	req.ClientIP = ctx.ClientIP()
	result, err := h.service.LocalSignup(ctx.Request.Context(), &req)
	if err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, result)
}

// LocalLogin handles POST /api/v1/auth/login.
func (h *handler) LocalLogin(ctx *gin.Context) {
	var req requests.LocalLoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeContractError(ctx, backenderr.NewDomainError(backenderr.CodeValidationFailed, "Validation failed", http.StatusBadRequest, nil))
		return
	}
	req.ClientIP = ctx.ClientIP()
	result, err := h.service.LocalLogin(ctx.Request.Context(), &req)
	if err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, result)
}

// LocalLogout handles POST /api/v1/auth/logout.
func (h *handler) LocalLogout(ctx *gin.Context) {
	token := bearerToken(ctx)
	if err := h.service.LocalLogout(ctx.Request.Context(), token); err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": true})
}

// LocalChangePassword handles POST /api/v1/auth/change-password for the signed-in user. It
// ends the user's other sessions and returns a new token for the caller.
func (h *handler) LocalChangePassword(ctx *gin.Context) {
	var req requests.LocalChangePasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeContractError(ctx, backenderr.NewDomainError(backenderr.CodeValidationFailed, "Validation failed", http.StatusBadRequest, nil))
		return
	}
	session, err := h.service.LocalChangePassword(ctx.Request.Context(), ctx.GetString("user_id"), req.CurrentPassword, req.NewPassword)
	if err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": true, "token": session.Token, "expiresAt": session.ExpiresAt})
}

// LocalForgotPassword handles POST /api/v1/auth/forgot. It answers ok whether or not the account exists.
func (h *handler) LocalForgotPassword(ctx *gin.Context) {
	var req requests.LocalForgotRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeContractError(ctx, backenderr.NewDomainError(backenderr.CodeValidationFailed, "Validation failed", http.StatusBadRequest, nil))
		return
	}
	if err := h.service.LocalForgotPassword(ctx.Request.Context(), req.Email); err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": true})
}

// LocalResetPassword handles POST /api/v1/auth/reset.
func (h *handler) LocalResetPassword(ctx *gin.Context) {
	var req requests.LocalResetRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeContractError(ctx, backenderr.NewDomainError(backenderr.CodeValidationFailed, "Validation failed", http.StatusBadRequest, nil))
		return
	}
	if err := h.service.LocalResetPassword(ctx.Request.Context(), req.Token, req.Password); err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": true})
}

// LocalVerifyEmail handles POST /api/v1/auth/verify.
func (h *handler) LocalVerifyEmail(ctx *gin.Context) {
	var req requests.LocalVerifyRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeContractError(ctx, backenderr.NewDomainError(backenderr.CodeValidationFailed, "Validation failed", http.StatusBadRequest, nil))
		return
	}
	if err := h.service.LocalVerifyEmail(ctx.Request.Context(), req.Token); err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": true})
}

// LocalResendVerifyEmail handles POST /api/v1/auth/verify/resend for the signed-in user.
func (h *handler) LocalResendVerifyEmail(ctx *gin.Context) {
	if err := h.service.SendLocalVerifyEmail(ctx.Request.Context(), ctx.GetString("user_id")); err != nil {
		h.writeLocalAuthError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *handler) writeLocalAuthError(ctx *gin.Context, err error) {
	if h.logger != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Local auth request failed")
	}
	var domainErr *backenderr.DomainError
	if errors.As(err, &domainErr) {
		writeContractError(ctx, domainErr)
		return
	}
	writeContractError(ctx, backenderr.NewDomainError(backenderr.CodeInternalError, "Internal error", http.StatusInternalServerError, nil))
}

func bearerToken(ctx *gin.Context) string {
	parts := strings.SplitN(ctx.GetHeader("Authorization"), " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
