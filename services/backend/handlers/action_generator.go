package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// GenerateAction handles the action generation request
func (h *handler) GenerateAction(c *gin.Context) {
	var req requests.GenerateActionRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.GenerateAction(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	c.JSON(statusCode, response)
}

// EditActionJson handles the action JSON editing request
func (h *handler) EditActionJson(c *gin.Context) {
	var req requests.EditActionJsonRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.EditActionJson(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	c.JSON(statusCode, response)
}

// SaveAction handles saving an ActionRegistry to the database
func (h *handler) SaveAction(c *gin.Context) {
	var req requests.SaveActionRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.SaveAction(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		// Check if it's a duplicate key error (409 Conflict)
		if len(response.Errors) > 0 {
			for _, errMsg := range response.Errors {
				if stringContains(errMsg, "already exists") {
					statusCode = http.StatusConflict
					c.JSON(statusCode, response)
					return
				}
			}
		}
		statusCode = http.StatusBadRequest
	}

	c.JSON(statusCode, response)
}

// GetActionForAdmin handles GET /api/v1/admin/actions/:id
// Returns full action details including actionConfig (unlike public endpoint)
func (h *handler) GetActionForAdmin(c *gin.Context) {
	var uri requests.ActionURI
	if err := c.ShouldBindUri(&uri); err != nil {
		c.JSON(http.StatusBadRequest, &responses.GetActionForAdminResponse{
			Success: false,
			Errors:  []string{err.Error()},
		})
		return
	}

	action, err := h.service.GetActionByID(c.Request.Context(), uri.ActionID)
	if err != nil {
		h.logger.WithError(c.Request.Context(), err).Error("Failed to get action by ID for admin")
		statusCode := http.StatusInternalServerError
		if err.Error() == "action not found" {
			statusCode = http.StatusNotFound
		}
		c.JSON(statusCode, &responses.GetActionForAdminResponse{
			Success: false,
			Errors:  []string{err.Error()},
		})
		return
	}

	// Convert to response format (including actionConfig)
	actionResponse := responses.ToActionResponse(action)

	// Convert to admin response format with parsed JSONB fields
	adminResponse := responses.ToActionResponseForAdmin(actionResponse)

	c.JSON(http.StatusOK, &responses.GetActionForAdminResponse{
		Success: true,
		Data:    adminResponse,
	})
}

// UpdateAction handles PATCH /api/v1/admin/actions/:id
func (h *handler) UpdateAction(c *gin.Context) {
	var uri requests.ActionURI
	if err := c.ShouldBindUri(&uri); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	var req requests.UpdateActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.UpdateAction(c.Request.Context(), uri.ActionID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	c.JSON(statusCode, response)
}

// ValidateAction handles POST /api/v1/admin/action-generator/validate
func (h *handler) ValidateAction(c *gin.Context) {
	var req requests.ValidateActionRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.ValidateActionData(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	c.JSON(http.StatusOK, response)
}

// CloneAction handles GET /api/v1/admin/actions/:id/clone
func (h *handler) CloneAction(c *gin.Context) {
	var uri requests.ActionURI
	if err := c.ShouldBindUri(&uri); err != nil {
		c.JSON(http.StatusBadRequest, &responses.CloneActionResponse{
			Success: false,
			Errors:  []string{err.Error()},
		})
		return
	}

	response, err := h.service.CloneAction(c.Request.Context(), uri.ActionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, &responses.CloneActionResponse{
			Success: false,
			Errors:  []string{err.Error()},
		})
		return
	}

	if !response.Success {
		statusCode := http.StatusBadRequest
		if len(response.Errors) > 0 {
			for _, errMsg := range response.Errors {
				if strings.Contains(errMsg, "not found") {
					statusCode = http.StatusNotFound
					break
				}
			}
		}
		c.JSON(statusCode, response)
		return
	}

	c.JSON(http.StatusOK, response)
}

// BatchGenerateActions handles POST /api/v1/admin/action-generator/batch
func (h *handler) BatchGenerateActions(c *gin.Context) {
	var req requests.BatchGenerateActionsRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.BatchGenerateActions(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	c.JSON(http.StatusOK, response)
}

// resolveAdminWorkspaceID validates X-Workspace-Id for credential-injecting admin test endpoints.
// PAT requests are already pinned to their grant's workspace by middleware; session requests
// specifying X-Workspace-Id must prove workspace membership and are audit-logged.
func (h *handler) resolveAdminWorkspaceID(c *gin.Context, action string) (string, bool) {
	wsID := strings.TrimSpace(c.GetHeader("X-Workspace-Id"))
	if wsID == "" {
		return "", true
	}
	if grantID := c.GetString(middleware.CtxAgentGrantID); grantID != "" {
		return wsID, true
	}
	userID := c.GetString("user_id")
	if userID == "" || h.repo == nil {
		if h.logger != nil {
			h.logger.WithContext(c.Request.Context()).Warn("Rejected admin workspace credential access: missing user or repository", "action", action, "workspaceId", wsID, "userId", userID)
		}
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"errors":  []string{"forbidden: not a member of requested workspace"},
		})
		return "", false
	}
	member, err := h.repo.GetWorkspaceMember(c.Request.Context(), wsID, userID)
	if err != nil || member == nil {
		if h.logger != nil {
			h.logger.WithContext(c.Request.Context()).Warn("Rejected admin workspace credential access: caller is not a workspace member", "action", action, "workspaceId", wsID, "userId", userID)
		}
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"errors":  []string{"forbidden: not a member of requested workspace"},
		})
		return "", false
	}
	if h.logger != nil {
		h.logger.WithContext(c.Request.Context()).Warn("Admin session using workspace credentials for integration test", "action", action, "workspaceId", wsID, "userId", userID)
	}
	return wsID, true
}

// ExecuteCurl handles POST /api/v1/admin/action-generator/execute-curl
func (h *handler) ExecuteCurl(c *gin.Context) {
	var req requests.ExecuteCurlRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	if userID, exists := c.Get("user_id"); exists {
		req.AdminUserID, _ = userID.(string)
	}

	wsID, ok := h.resolveAdminWorkspaceID(c, "execute-curl")
	if !ok {
		return
	}
	reqCtx := services.WithAdminWorkspaceID(c.Request.Context(), wsID)
	response, err := h.service.ExecuteCurl(reqCtx, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	if len(response.Errors) > 0 && strings.Contains(response.Errors[0], "rate limit") {
		c.JSON(http.StatusTooManyRequests, response)
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	c.JSON(statusCode, response)
}

// TestAction handles POST /api/v1/admin/action-generator/test
func (h *handler) TestAction(c *gin.Context) {
	var req requests.TestActionRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	if userID, exists := c.Get("user_id"); exists {
		req.AdminUserID, _ = userID.(string)
	}

	wsID, ok := h.resolveAdminWorkspaceID(c, "test-action")
	if !ok {
		return
	}
	reqCtx := services.WithAdminWorkspaceID(c.Request.Context(), wsID)
	response, err := h.service.TestAction(reqCtx, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	if len(response.Errors) > 0 && strings.Contains(response.Errors[0], "rate limit") {
		c.JSON(http.StatusTooManyRequests, response)
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	c.JSON(statusCode, response)
}
