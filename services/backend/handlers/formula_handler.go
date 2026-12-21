package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// FormulaHandler handles formula-related endpoints
type FormulaHandler struct {
	formulaService services.FormulaService
	logger         *clients.Logger
}

// NewFormulaHandler creates a new formula handler
func NewFormulaHandler(formulaService services.FormulaService, logger *clients.Logger) *FormulaHandler {
	return &FormulaHandler{
		formulaService: formulaService,
		logger:         logger,
	}
}

// GenerateFormula handles POST /api/v1/formulas/generate
// @Summary Generate formula from natural language
// @Description Converts natural language description to formula syntax using AI
// @Tags formulas
// @Accept json
// @Produce json
// @Param request body requests.GenerateFormulaRequest true "Generation request"
// @Success 200 {object} responses.GenerateFormulaResponse
// @Failure 400 {object} map[string]interface{} "Bad request"
// @Failure 422 {object} responses.FormulaValidationError "Validation error"
// @Failure 500 {object} map[string]interface{} "Internal server error"
// @Router /api/v1/formulas/generate [post]
func (h *FormulaHandler) GenerateFormula(c *gin.Context) {
	ctx := c.Request.Context()

	var req requests.GenerateFormulaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.WithError(ctx, err).Warn("Invalid request body")
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_request",
			"message": "Invalid request body. Provide prompt and available_columns. If available_columns maps display names to table column UUIDs, table_instance_id is required. Without table_instance_id, available_columns must map display names to canonical formula refs.",
		})
		return
	}

	// Validate prompt
	if strings.TrimSpace(req.Prompt) == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "missing_prompt",
			"message": "prompt is required and cannot be empty",
		})
		return
	}

	if len(req.Prompt) < 3 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_prompt",
			"message": "prompt must be at least 3 characters long",
		})
		return
	}

	if len(req.Prompt) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "prompt_too_long",
			"message": "prompt must be less than 500 characters",
		})
		return
	}

	// Validate available_columns
	if len(req.AvailableColumns) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "missing_available_columns",
			"message": "available_columns is required and cannot be empty",
		})
		return
	}

	req.WorkspaceID = workspaceIDFromContext(c)

	h.logger.WithFields(ctx, map[string]interface{}{
		"prompt":            req.Prompt,
		"table_instance_id": req.TableInstanceID,
		"available_columns": len(req.AvailableColumns),
	}).Info("Generating formula from natural language")

	// Generate formula
	resp, err := h.formulaService.GenerateFormula(ctx, &req)
	if err != nil {
		h.logger.WithError(ctx, err).Error("Failed to generate formula")

		// Check if it's a validation error
		if isValidationError(err) {
			errResp := responses.FormulaValidationError{
				Error:   "validation_failed",
				Message: err.Error(),
			}
			if !strings.Contains(err.Error(), "No AI provider key configured") {
				errResp.Suggestions = []string{
					"Try simplifying your prompt",
					"Specify the column names you want to use",
					"Check that your column references are correct",
				}
			}
			c.JSON(http.StatusUnprocessableEntity, errResp)
			return
		}

		var domainErr *backendErrors.DomainError
		if errors.As(err, &domainErr) && domainErr.StatusCode > 0 && domainErr.StatusCode < http.StatusInternalServerError {
			c.JSON(domainErr.StatusCode, gin.H{
				"error":   domainErr.GetCode(),
				"message": domainErr.GetMessage(),
			})
			return
		}

		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "generation_failed",
			"message": "Failed to generate formula. Please try again.",
		})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ValidateFormula handles POST /api/v1/formulas/validate
// @Summary Validate formula syntax
// @Description Validates formula syntax and column references
// @Tags formulas
// @Accept json
// @Produce json
// @Param request body map[string]interface{} true "Validation request with formula and columns"
// @Success 200 {object} map[string]interface{} "Validation result"
// @Failure 400 {object} map[string]interface{} "Bad request"
// @Failure 422 {object} responses.FormulaValidationError "Validation error"
// @Router /api/v1/formulas/validate [post]
func (h *FormulaHandler) ValidateFormula(c *gin.Context) {
	ctx := c.Request.Context()

	var req struct {
		Formula string                `json:"formula" binding:"required"`
		Columns []requests.ColumnInfo `json:"columns"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(c, err)
		return
	}

	err := h.formulaService.ValidateFormula(ctx, req.Formula, req.Columns)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, responses.FormulaValidationError{
			Error:   "validation_failed",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"valid":   true,
		"message": "Formula is valid",
	})
}

// isValidationError checks if error is a validation error
func isValidationError(err error) bool {
	if err == nil {
		return false
	}
	var domainErr *backendErrors.DomainError
	if !errors.As(err, &domainErr) {
		return false
	}
	return domainErr.Code == backendErrors.CodeValidationFailed
}
