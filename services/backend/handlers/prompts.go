package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== PROMPT ENDPOINTS ====================

// ListPrompts handles GET /api/v1/workspaces/:workspaceId/prompts
// Returns a paginated list of prompts for the specified workspace
func (h *handler) ListPrompts(ctx *gin.Context) {
	// Parse workspace ID from URL
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId must be a valid UUID",
		})
		return
	}

	// Parse query parameters
	var query requests.ListPromptsQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get user ID from context
	userID := ctx.GetString("user_id")

	// Get prompts from service
	result, err := h.service.GetPromptsByWorkspace(ctx.Request.Context(), uri.WorkspaceID, userID, &query)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get prompts")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Prompts fetched successfully",
		"data":       result.Data,
		"pagination": result.Pagination,
	})
}

// GetPrompt handles GET /api/v1/workspaces/:workspaceId/prompts/:promptId
// Returns a single prompt by its ID
func (h *handler) GetPrompt(ctx *gin.Context) {
	// Parse workspace ID and prompt ID from URL
	var uri requests.PromptURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and promptId must be valid UUIDs",
		})
		return
	}

	// Get prompt from service
	prompt, err := h.service.GetPromptByID(ctx.Request.Context(), uri.WorkspaceID, uri.PromptID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get prompt")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Prompt fetched successfully",
		"data":    prompt,
	})
}

// CreatePrompt handles POST /api/v1/workspaces/:workspaceId/prompts
// Creates a new prompt for the specified workspace
func (h *handler) CreatePrompt(ctx *gin.Context) {
	// Parse workspace ID from URL
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId must be a valid UUID",
		})
		return
	}

	// Parse request body
	var req requests.CreatePromptRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get user ID from context
	userID := ctx.GetString("user_id")

	// Create prompt via service
	prompt, err := h.service.CreatePrompt(ctx.Request.Context(), uri.WorkspaceID, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create prompt")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Prompt created successfully",
		"data":    prompt,
	})
}

// UpdatePrompt handles PUT /api/v1/workspaces/:workspaceId/prompts/:promptId
// Updates an existing prompt
func (h *handler) UpdatePrompt(ctx *gin.Context) {
	// Parse workspace ID and prompt ID from URL
	var uri requests.PromptURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and promptId must be valid UUIDs",
		})
		return
	}

	// Parse request body
	var req requests.UpdatePromptRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get user ID from context
	userID := ctx.GetString("user_id")

	// Update prompt via service
	prompt, err := h.service.UpdatePrompt(ctx.Request.Context(), uri.WorkspaceID, uri.PromptID, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update prompt")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Prompt updated successfully",
		"data":    prompt,
	})
}

// DeletePrompt handles DELETE /api/v1/workspaces/:workspaceId/prompts/:promptId
// Soft deletes a prompt (tables using this prompt won't be affected)
func (h *handler) DeletePrompt(ctx *gin.Context) {
	// Parse workspace ID and prompt ID from URL
	var uri requests.PromptURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and promptId must be valid UUIDs",
		})
		return
	}

	// Delete prompt via service
	err := h.service.DeletePrompt(ctx.Request.Context(), uri.WorkspaceID, uri.PromptID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete prompt")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Prompt deleted successfully. Tables using this prompt won't be affected.",
	})
}

// ListAIModels handles GET /api/v1/ai-models
// Returns all active AI models
func (h *handler) ListAIModels(ctx *gin.Context) {
	// Get AI models from service
	result, err := h.service.GetAllActiveAIModels(ctx.Request.Context())
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get AI models")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "AI models fetched successfully",
		"data":    result.Data,
	})
}

// GeneratePrompt handles POST /api/v1/workspaces/:workspaceId/prompts/generate
// Generates optimized prompts using AI based on user description and available columns
func (h *handler) GeneratePrompt(ctx *gin.Context) {
	// Parse workspace ID from URL
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId must be a valid UUID",
		})
		return
	}

	// Parse request body
	var req requests.GeneratePromptRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		handleValidationError(ctx, err)
		return
	}

	// Generate prompt via service
	result, err := h.service.GeneratePromptFromDescription(ctx.Request.Context(), uri.WorkspaceID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to generate prompt")
		errMsg := err.Error()
		statusCode := categorizeAIError(errMsg)

		// Special handling for parse errors - log the original error for debugging
		if strings.Contains(errMsg, "failed to parse") {
			h.logger.WithError(ctx.Request.Context(), err).WithFields(map[string]interface{}{
				"original_error": errMsg,
			}).Error("AI response parsing failed - check response format")
			errMsg = "Unable to process the AI response. Please try again or select a different model"
			statusCode = http.StatusBadGateway
		}

		ctx.JSON(statusCode, gin.H{
			"message": errMsg,
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Prompt generated successfully",
		"data":    result,
	})
}
