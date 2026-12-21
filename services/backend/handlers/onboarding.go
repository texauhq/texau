package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== ONBOARDING OPERATIONS ====================

// GetQuestionnaire handles GET /api/v1/onboarding/questionnaire
func (h *handler) GetQuestionnaire(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	answers, err := h.service.GetUserOnboardingAnswers(ctx.Request.Context(), userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get questionnaire answers")
		middleware.HandleError(ctx, err)
		return
	}

	// Convert to response format
	answerResponses := make([]responses.OnboardingAnswerResponse, len(answers))
	for i, answer := range answers {
		answerResponses[i] = *responses.ToOnboardingAnswerResponse(&answer)
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Answers retrieved successfully",
		"data":    answerResponses,
	})
}

// SubmitAnswer handles POST /api/v1/onboarding/questionnaire/:questionId
func (h *handler) SubmitAnswer(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.QuestionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.SubmitAnswerRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	answer, err := h.service.SubmitOnboardingAnswer(ctx.Request.Context(), userID, uri.QuestionID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to submit answer")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Answer submitted successfully",
		"data":    responses.ToOnboardingAnswerResponse(answer),
	})
}

// PostOnboardingMemory handles POST /api/v1/onboarding/memory.
// Forwards the Discovery questionnaire QA pairs to the agent service so they
// become long-lived Mem0 facts. Always returns 200 — a failed push is logged
// but must not block the user from continuing past the questionnaire.
func (h *handler) PostOnboardingMemory(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	// WorkspaceMember middleware has already validated membership and stored the
	// resolved workspace ID in the gin context.
	workspaceID := ctx.GetString("workspace_id")

	var req requests.OnboardingMemoryRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		// Log the real binding error so FE/Go shape mismatches are diagnosable
		// — middleware.HandleError collapses everything into a generic "Validation failed".
		h.logger.WithError(ctx.Request.Context(), err).Warn("Onboarding memory body failed validation")
		middleware.HandleError(ctx, err)
		return
	}

	stored, _ := h.service.PushOnboardingMemory(ctx.Request.Context(), userID, workspaceID, &req)
	ctx.JSON(http.StatusOK, gin.H{
		"message": "Onboarding memory processed",
		"data":    gin.H{"stored": stored},
	})
}
