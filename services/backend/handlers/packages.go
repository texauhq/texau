package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== PACKAGE OPERATIONS ====================

// GetPackages handles GET /api/v1/admin/packages (full authConfig and testConfig).
func (h *handler) GetPackages(ctx *gin.Context) { h.getPackages(ctx, false) }

// GetPublicPackages handles GET /api/v1/packages for any signed-in user.
// It never returns testConfig and only the type and fields of authConfig.
func (h *handler) GetPublicPackages(ctx *gin.Context) { h.getPackages(ctx, true) }

func (h *handler) getPackages(ctx *gin.Context, public bool) {
	var req requests.GetPackagesRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	// categories uses comma-separated format: ?categories=a,b,c
	if categoriesStr := ctx.Query("categories"); categoriesStr != "" {
		req.Categories = strings.Split(categoriesStr, ",")
		for i := range req.Categories {
			req.Categories[i] = strings.TrimSpace(req.Categories[i])
		}
	}

	// Get packages (database will only fetch minimal fields if req.Minimal is true)
	response, err := h.service.GetAllPackages(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get packages")
		middleware.HandleError(ctx, err)
		return
	}

	if public {
		for i := range response.Data {
			response.Data[i].RedactForPublic()
		}
	}

	// If minimal response requested, return only id and displayName (strip zero values)
	if req.Minimal {
		minimalData := make([]map[string]interface{}, len(response.Data))
		for i, pkg := range response.Data {
			minimalData[i] = map[string]interface{}{
				"id":          pkg.ID,
				"displayName": pkg.DisplayName,
			}
		}

		ctx.JSON(http.StatusOK, map[string]interface{}{
			"data": minimalData,
			"pagination": map[string]interface{}{
				"total":      response.Pagination.Total,
				"page":       response.Pagination.Page,
				"limit":      response.Pagination.Limit,
				"totalPages": response.Pagination.TotalPages,
			},
		})
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// GetPackageForAdmin handles GET /api/v1/admin/packages/:id
// Returns full package details including testConfig and authConfig
func (h *handler) GetPackageForAdmin(ctx *gin.Context) {
	var uri requests.PackageURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	packageResponse, err := h.service.GetPackageByID(ctx.Request.Context(), uri.PackageID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get package by ID for admin")
		statusCode := http.StatusInternalServerError
		if err.Error() == "package not found" {
			statusCode = http.StatusNotFound
		}
		ctx.JSON(statusCode, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    packageResponse,
	})
}

// CreatePackage handles POST /api/v1/admin/packages
func (h *handler) CreatePackage(ctx *gin.Context) {
	var req requests.CreatePackageRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.CreatePackage(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	ctx.JSON(statusCode, response)
}

// GeneratePackage handles POST /api/v1/admin/packages/generate
func (h *handler) GeneratePackage(ctx *gin.Context) {
	var req requests.GeneratePackageRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.GeneratePackage(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	ctx.JSON(statusCode, response)
}

// UpdatePackage handles PATCH /api/v1/admin/packages/:id
func (h *handler) UpdatePackage(ctx *gin.Context) {
	var uri requests.PackageURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	var req requests.UpdatePackageRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.UpdatePackage(ctx.Request.Context(), uri.PackageID, &req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	ctx.JSON(statusCode, response)
}

// AIEditPackage handles POST /api/v1/admin/packages/:id/ai-edit
func (h *handler) AIEditPackage(ctx *gin.Context) {
	var uri requests.PackageURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	var req requests.AIEditPackageRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	response, err := h.service.AIEditPackage(ctx.Request.Context(), uri.PackageID, &req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"errors":  []string{err.Error()},
		})
		return
	}

	statusCode := http.StatusOK
	if !response.Success {
		statusCode = http.StatusBadRequest
	}

	ctx.JSON(statusCode, response)
}
