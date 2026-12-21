package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== ORGANIZATION HANDLERS ====================

// GetOrganizationByID handles GET /api/v1/organizations/:id
func (h *handler) GetOrganizationByID(ctx *gin.Context) {
	// Step 1: Get ID from URL parameter
	var uriParams requests.GetOrganizationByIDRequest
	if err := ctx.ShouldBindUri(&uriParams); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Invalid organization ID in URI")
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid organization ID format",
		})
		return
	}

	// Step 2: Validate ID
	if err := h.validator.ValidateOrganizationID(uriParams.ID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Organization ID validation failed")
		middleware.HandleError(ctx, err)
		return
	}

	// Step 3: Call service to get organization
	org, err := h.service.GetOrganizationByID(ctx.Request.Context(), ctx.GetString("user_id"), uriParams.ID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			ctx.JSON(http.StatusNotFound, gin.H{
				"message": "Organization not found",
			})
			return
		}
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get organization")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to fetch organization",
		})
		return
	}

	// Step 4: Build response
	response := responses.GetOrganizationResponse{
		Message: "Organization Fetched Successfully",
		Data: responses.OrganizationResponse{
			ID:        org.ID,
			Name:      org.Name,
			Slug:      org.Slug,
			IsActive:  org.IsActive,
			CreatedAt: org.CreatedAt,
			UpdatedAt: org.UpdatedAt,
			DeletedAt: nil,
		},
	}

	if org.DeletedAt != nil {
		response.Data.DeletedAt = org.DeletedAt
	}

	// Step 5: Return response
	ctx.JSON(http.StatusOK, response)
}

// UpdateOrganization handles PATCH /api/v1/organizations/:id
func (h *handler) UpdateOrganization(ctx *gin.Context) {
	// Step 1: Get ID from URL parameter
	var uriParams requests.GetOrganizationByIDRequest
	if err := ctx.ShouldBindUri(&uriParams); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Invalid organization ID in URI")
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid organization ID format",
		})
		return
	}

	// Step 2: Validate ID
	if err := h.validator.ValidateOrganizationID(uriParams.ID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Organization ID validation failed")
		middleware.HandleError(ctx, err)
		return
	}

	// Step 3: Parse request body
	var updateReq requests.UpdateOrganizationRequest
	if err := ctx.ShouldBindJSON(&updateReq); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Failed to parse update request")
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid request body",
		})
		return
	}

	// Step 4: Validate update request
	if err := h.validator.ValidateUpdateOrganization(&updateReq); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Update request validation failed")
		middleware.HandleError(ctx, err)
		return
	}

	// Step 5: Call service to update organization
	updatedOrg, err := h.service.UpdateOrganization(ctx.Request.Context(), ctx.GetString("user_id"), uriParams.ID, &updateReq)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			ctx.JSON(http.StatusNotFound, gin.H{
				"message": "Organization not found",
			})
			return
		}
		if strings.Contains(err.Error(), "already taken") {
			middleware.HandleError(ctx, err)
			return
		}
		var domainErr *backenderr.DomainError
		if errors.As(err, &domainErr) {
			middleware.HandleError(ctx, err)
			return
		}
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update organization")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to update organization",
		})
		return
	}

	// Step 6: Build response
	response := responses.UpdateOrganizationResponse{
		Message: "Organization Updated Successfully",
		Data: responses.OrganizationResponse{
			ID:        updatedOrg.ID,
			Name:      updatedOrg.Name,
			Slug:      updatedOrg.Slug,
			IsActive:  updatedOrg.IsActive,
			CreatedAt: updatedOrg.CreatedAt,
			UpdatedAt: updatedOrg.UpdatedAt,
			DeletedAt: nil,
		},
	}

	if updatedOrg.DeletedAt != nil {
		response.Data.DeletedAt = updatedOrg.DeletedAt
	}

	// Step 7: Return response
	ctx.JSON(http.StatusOK, response)
}
