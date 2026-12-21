package handlers

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== CUSTOM FUNCTION OPERATIONS ====================

// CleanDomain handles POST /api/v1/custom-functions/clean-domain
func (h *handler) CleanDomain(ctx *gin.Context) {
	var req requests.CleanDomainRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		// Check if it's a validation error and format a custom error message for invalid URLs
		if validationErrors, ok := err.(validator.ValidationErrors); ok {
			for _, fieldError := range validationErrors {
				if fieldError.Tag() == "is_valid_url" {
					value := fieldError.Value()

					message := fmt.Sprintf(
						"URL must be a valid URL with a valid domain name. IP addresses and localhost are not allowed. %v is not a valid URL.",
						value,
					)
					ctx.JSON(http.StatusBadRequest, gin.H{
						"message": message,
					})
					return
				}
			}
		}
		// Fallback for other validation errors
		middleware.HandleError(ctx, err)
		return
	}

	req.MessyURL = strings.TrimSpace(req.MessyURL)
	req.MessyURL = strings.ReplaceAll(req.MessyURL, " ", "")

	response, err := h.service.CleanDomain(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to clean domain")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// PredictGender handles POST /api/v1/custom-functions/predict-gender
func (h *handler) PredictGender(ctx *gin.Context) {
	var req requests.PredictGenderRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.PredictGender(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to predict gender")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// EncodeURIComponents handles POST /api/v1/custom-functions/encode-uri-components
func (h *handler) EncodeURIComponents(ctx *gin.Context) {
	var req requests.EncodeURIComponentsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.EncodeURIComponents(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to encode URI components")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// CountOccurrences handles POST /api/v1/custom-functions/count-occurrences
func (h *handler) CountOccurrences(ctx *gin.Context) {
	var req requests.CountOccurrencesRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.CountOccurrences(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to count occurrences")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// FindSitemapURLs handles POST /api/v1/custom-functions/find-sitemap-urls
func (h *handler) FindSitemapURLs(ctx *gin.Context) {
	var req requests.FindSitemapURLsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.FindSitemapURLs(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to find sitemap URLs")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// NormalizeDeduplicateList handles POST /api/v1/custom-functions/normalize-deduplicate-list
func (h *handler) NormalizeDeduplicateList(ctx *gin.Context) {
	var req requests.NormalizeDeduplicateListRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.NormalizeDeduplicateList(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to normalize and deduplicate list")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// IdentifyEmailType handles POST /api/v1/custom-functions/identify-email-type
func (h *handler) IdentifyEmailType(ctx *gin.Context) {
	var req requests.IdentifyEmailTypeRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.IdentifyEmailType(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to identify email type")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// ExtractURLsEmails handles POST /api/v1/custom-functions/extract-urls-emails
func (h *handler) ExtractURLsEmails(ctx *gin.Context) {
	var req requests.ExtractURLsEmailsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.ExtractURLsEmails(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to extract URLs and emails")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// NormalizePhoneNumber handles POST /api/v1/custom-functions/normalize-phone-number
func (h *handler) NormalizePhoneNumber(ctx *gin.Context) {
	var req requests.NormalizePhoneNumberRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.NormalizePhoneNumber(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to normalize phone number")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// NormalizeCompanyName handles POST /api/v1/custom-functions/normalize-company-name
func (h *handler) NormalizeCompanyName(ctx *gin.Context) {
	var req requests.NormalizeCompanyNameRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.NormalizeCompanyName(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to normalize company name")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// RemoveExtraWhitespace handles POST /api/v1/custom-functions/remove-extra-whitespace
func (h *handler) RemoveExtraWhitespace(ctx *gin.Context) {
	var req requests.RemoveExtraWhitespaceRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.RemoveExtraWhitespace(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to remove extra whitespace")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// FormatDateTime handles POST /api/v1/custom-functions/format-date-time
func (h *handler) FormatDateTime(ctx *gin.Context) {
	var req requests.FormatDateTimeRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.FormatDateTime(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to format date/time")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// FindRedirectPage handles POST /api/v1/custom-functions/find-redirect-page
func (h *handler) FindRedirectPage(ctx *gin.Context) {
	var req requests.FindRedirectPageRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.FindRedirectPage(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to find redirect page")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// DistributeLeadsRoundRobin handles POST /api/v1/custom-functions/distribute-leads-round-robin
func (h *handler) DistributeLeadsRoundRobin(ctx *gin.Context) {
	var req requests.DistributeLeadsRoundRobinRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	response, err := h.service.DistributeLeadsRoundRobin(ctx.Request.Context(), &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to distribute leads round-robin")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}
