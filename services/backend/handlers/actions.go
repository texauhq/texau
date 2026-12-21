package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== ACTION REGISTRY OPERATIONS ====================

// GetActions handles GET /api/v1/actions
func (h *handler) GetActions(ctx *gin.Context) {
	var req requests.GetActionsRequest

	// Bind query parameters
	if err := ctx.ShouldBindQuery(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Parse comma-separated arrays manually since Gin doesn't do this automatically
	if categoriesStr := ctx.Query("categories"); categoriesStr != "" {
		req.Categories = strings.Split(categoriesStr, ",")
		for i := range req.Categories {
			req.Categories[i] = strings.TrimSpace(req.Categories[i])
		}
	}

	if dataSemanticTypesStr := ctx.Query("dataSemanticTypes"); dataSemanticTypesStr != "" {
		req.DataSemanticTypes = strings.Split(dataSemanticTypesStr, ",")
		for i := range req.DataSemanticTypes {
			req.DataSemanticTypes[i] = strings.TrimSpace(req.DataSemanticTypes[i])
		}
	}

	if tagsStr := ctx.Query("tags"); tagsStr != "" {
		req.Tags = strings.Split(tagsStr, ",")
		for i := range req.Tags {
			req.Tags[i] = strings.TrimSpace(req.Tags[i])
		}
	}

	// A personal access token gets ids and names only: full actions carry raw actionConfig.
	if middleware.IsAgentRequest(ctx) {
		req.Minimal = true
	}

	result, err := h.service.GetAllActionsWithSuggestions(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get actions")
		middleware.HandleError(ctx, err)
		return
	}

	// Calculate pagination
	totalPages := int(math.Ceil(float64(result.Total) / float64(req.Limit)))

	// If minimal response is requested (for admin dropdowns), return only id and displayName
	if req.Minimal {
		minimalData := make([]map[string]interface{}, len(result.Actions))
		for i, action := range result.Actions {
			minimalData[i] = map[string]interface{}{
				"id":          action.ID,
				"displayName": action.DisplayName,
			}
		}
		ctx.JSON(http.StatusOK, map[string]interface{}{
			"data": minimalData,
			"pagination": map[string]interface{}{
				"total":      result.Total,
				"page":       req.Page,
				"limit":      req.Limit,
				"totalPages": totalPages,
			},
		})
		return
	}

	// Convert to response format
	actionResponses := make([]responses.ActionResponse, len(result.Actions))
	for i, action := range result.Actions {
		actionResponses[i] = *responses.ToActionResponse(&action)
	}
	suggestedResponses := make([]responses.ActionResponse, len(result.Suggested))
	for i, action := range result.Suggested {
		suggestedResponses[i] = *responses.ToActionResponse(&action)
	}

	ctx.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"all":       actionResponses,
			"suggested": suggestedResponses,
		},
		"pagination": gin.H{
			"total":      result.Total,
			"page":       req.Page,
			"limit":      req.Limit,
			"totalPages": totalPages,
		},
	})
}

// GetActionByID handles GET /api/v1/actions/:id
func (h *handler) GetActionByID(ctx *gin.Context) {
	var uri requests.ActionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	action, err := h.service.GetActionByID(ctx.Request.Context(), uri.ActionID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get action by ID")
		middleware.HandleError(ctx, err)
		return
	}

	// Convert to response (excluding actionConfig)
	// Note: IconURL from the registry is automatically included in the response via ToActionResponse
	actionResponse := responses.ToActionResponse(action)
	// Remove actionConfig from response
	actionResponse.ActionConfig = nil
	// Remove Package relation from response for consistency with list API
	actionResponse.Package = nil

	// Check if tableId query parameter is provided for column recommendations
	tableID := ctx.Query("tableId")
	workspaceID := ctx.GetHeader("X-Workspace-Id")
	if workspaceID == "" {
		workspaceID = ctx.GetHeader("workspaceId")
	}
	if tableID != "" {
		// Recommendations need a workspace the caller belongs to. Without one, omit them
		// and still return the action, as a failed recommendation always did.
		authorized := workspaceID != "" && h.repo != nil
		if authorized {
			member, memberErr := h.repo.GetWorkspaceMember(ctx.Request.Context(), workspaceID, ctx.GetString("user_id"))
			authorized = memberErr == nil && member != nil
		}
		if !authorized {
			h.logger.WithContext(ctx.Request.Context()).Warn("Skipping column recommendations: no accessible workspace for tableId")
			tableID = ""
		}
	}
	if tableID != "" {
		recommendReq := requests.RecommendColumnsRequest{
			TableID:     tableID,
			WorkspaceID: workspaceID,
		}

		recommendations, err := h.service.RecommendColumns(ctx.Request.Context(), uri.ActionID, &recommendReq)
		if err != nil {
			// Log error but don't fail the request - just omit recommendations
			h.logger.WithError(ctx.Request.Context(), err).Warn("Failed to get column recommendations, omitting from response")
		} else {
			// Enrich inputParameterSchema with recommendations
			if err := h.enrichInputParameterSchemaWithRecommendations(actionResponse, recommendations); err != nil {
				h.logger.WithError(ctx.Request.Context(), err).Warn("Failed to enrich inputParameterSchema with recommendations")
			}
		}
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Action retrieved successfully",
		"data":    actionResponse,
	})
}

// RecommendColumns handles POST /api/v1/actions/:id/recommend-columns
func (h *handler) RecommendColumns(ctx *gin.Context) {
	var uri requests.ActionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Bind request body
	var req requests.RecommendColumnsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Extract workspace ID from headers
	workspaceID := workspaceIDFromContext(ctx)
	req.WorkspaceID = workspaceID

	// Call service
	result, err := h.service.RecommendColumns(ctx.Request.Context(), uri.ActionID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to recommend columns")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Column recommendations retrieved successfully",
		"data":    result,
	})
}

// enrichInputParameterSchemaWithRecommendations adds recommendedColumns and createColumn to each parameter
func (h *handler) enrichInputParameterSchemaWithRecommendations(
	actionResponse *responses.ActionResponse,
	recommendations *responses.RecommendColumnsResponse,
) error {
	// Parse inputParameterSchema
	var inputParams []map[string]interface{}
	if len(actionResponse.InputParameterSchema) == 0 {
		return nil // No parameters to enrich
	}

	// Try to parse as JSON array directly
	if err := json.Unmarshal(actionResponse.InputParameterSchema, &inputParams); err != nil {
		// Try double-encoded JSON string
		var schemaString string
		if err2 := json.Unmarshal(actionResponse.InputParameterSchema, &schemaString); err2 == nil {
			if err3 := json.Unmarshal([]byte(schemaString), &inputParams); err3 != nil {
				return fmt.Errorf("failed to parse input parameter schema: %w", err3)
			}
		} else {
			return fmt.Errorf("failed to parse input parameter schema: %w", err)
		}
	}

	// Create a map of parameter name to recommendations for quick lookup
	recommendationsMap := make(map[string]*responses.ParameterMapping)
	for i := range recommendations.Mappings {
		mapping := &recommendations.Mappings[i]
		recommendationsMap[mapping.InputParameterName] = mapping
	}

	// Enrich each parameter with its recommendations
	for i := range inputParams {
		paramName, ok := inputParams[i]["name"].(string)
		if !ok || paramName == "" {
			continue
		}

		// Find matching recommendations
		if mapping, exists := recommendationsMap[paramName]; exists {
			// Convert RecommendedColumn to map for JSON
			recommendedColumns := make([]map[string]interface{}, len(mapping.RecommendedColumns))
			for j, col := range mapping.RecommendedColumns {
				recommendedColumns[j] = map[string]interface{}{
					"columnId":            col.ColumnID,
					"columnName":          col.ColumnName,
					"displayName":         col.DisplayName,
					"currentSemanticType": col.CurrentSemanticType,
					"matchScore":          col.MatchScore,
					"semanticTypeMatch":   col.SemanticTypeMatch,
					"nameScore":           col.NameScore,
				}
			}
			inputParams[i]["recommendedColumns"] = recommendedColumns

			// Add createColumn suggestion if present
			if mapping.CreateColumn != nil {
				inputParams[i]["createColumn"] = map[string]interface{}{
					"suggestedDisplayName": mapping.CreateColumn.SuggestedDisplayName,
					"requiredSemanticType": mapping.CreateColumn.RequiredSemanticType,
				}
			} else {
				inputParams[i]["createColumn"] = nil
			}
		}
	}

	// Marshal back to JSON
	enrichedSchema, err := json.Marshal(inputParams)
	if err != nil {
		return fmt.Errorf("failed to marshal enriched schema: %w", err)
	}

	actionResponse.InputParameterSchema = enrichedSchema
	return nil
}

// GetChoices handles GET /api/v1/actions/:id/input-parameters/:paramName/choices
func (h *handler) GetChoices(ctx *gin.Context) {
	// Extract actionID and paramName from URL parameters
	actionID := ctx.Param("id")
	paramName := ctx.Param("paramName")

	// Extract accountID from query parameters (optional - only needed if action requires auth)
	accountID := ctx.Query("accountId")

	// Call service with the workspace the membership middleware validated
	responseBody, err := h.service.GetChoices(ctx.Request.Context(), workspaceIDFromContext(ctx), actionID, paramName, accountID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).WithFields(map[string]interface{}{
			"action_id":  actionID,
			"param_name": paramName,
			"account_id": accountID,
		}).Error("Failed to get choices")

		var domainErr *backenderr.DomainError
		if errors.As(err, &domainErr) {
			middleware.HandleError(ctx, err)
			return
		}

		// Determine status code based on error message
		statusCode := http.StatusInternalServerError
		errorMsg := err.Error()

		if strings.Contains(errorMsg, "status 404") {
			statusCode = http.StatusNotFound
		} else if strings.Contains(errorMsg, "status 400") {
			statusCode = http.StatusBadRequest
		} else if strings.Contains(errorMsg, "workflow service request failed") {
			statusCode = http.StatusBadGateway
		}

		ctx.JSON(statusCode, gin.H{"error": errorMsg})
		return
	}

	// Parse response to validate it's valid JSON
	var jsonResponse interface{}
	if err := json.Unmarshal(responseBody, &jsonResponse); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to parse choices response as JSON")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "invalid response from workflow service"})
		return
	}

	// Return the response as-is (proxy)
	ctx.Data(http.StatusOK, "application/json", responseBody)
}
