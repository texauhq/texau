package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// ExportBundle handles GET /api/v1/admin/bundles/export?packageKey=&actionKey=&waterfallKey=
func (h *handler) ExportBundle(ctx *gin.Context) {
	params := services.BundleExportParams{
		PackageKey:   strings.TrimSpace(ctx.Query("packageKey")),
		ActionKey:    strings.TrimSpace(ctx.Query("actionKey")),
		WaterfallKey: strings.TrimSpace(ctx.Query("waterfallKey")),
	}

	bundle, err := h.service.ExportBundle(ctx.Request.Context(), params)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrBundleExportEmptyFilter):
			ctx.JSON(http.StatusBadRequest, gin.H{
				"error": err.Error(),
			})
		case errors.Is(err, services.ErrBundleExportNotFound):
			ctx.JSON(http.StatusNotFound, gin.H{
				"error": err.Error(),
			})
		default:
			if h.logger != nil {
				h.logger.WithError(ctx.Request.Context(), err).Error("Failed to export integration bundle")
			}
			ctx.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to export integration bundle",
			})
		}
		return
	}

	ctx.JSON(http.StatusOK, bundle)
}

// ImportBundle handles POST /api/v1/admin/bundles/import?dryRun=true|false&overwrite=true|false&allowSystemOverwrite=false
func (h *handler) ImportBundle(ctx *gin.Context) {
	dryRun, err := parseBoolQuery(ctx, "dryRun", false)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	overwrite, err := parseBoolQuery(ctx, "overwrite", false)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	allowSystemOverwrite, err := parseBoolQuery(ctx, "allowSystemOverwrite", false)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Enforce 5 MB max request body.
	limitedBody := http.MaxBytesReader(ctx.Writer, ctx.Request.Body, bundlevalidator.MaxBundleSizeBytes)
	rawBody, err := io.ReadAll(limitedBody)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": fmt.Sprintf("bundle payload exceeds maximum size of %d bytes (5 MB)", bundlevalidator.MaxBundleSizeBytes),
			})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": "failed to read request body",
		})
		return
	}

	var bundle bundlevalidator.IntegrationBundle
	if err := json.Unmarshal(rawBody, &bundle); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("invalid bundle JSON: %v", err),
		})
		return
	}

	opts := services.BundleImportOptions{
		DryRun:               dryRun,
		Overwrite:            overwrite,
		AllowSystemOverwrite: allowSystemOverwrite,
		RawSizeBytes:         len(rawBody),
		UserID:               ctx.GetString("user_id"),
	}

	res, err := h.service.ImportBundle(ctx.Request.Context(), &bundle, opts)
	if err != nil {
		if h.logger != nil {
			h.logger.WithError(ctx.Request.Context(), err).Error("Failed to import integration bundle")
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed to import integration bundle",
		})
		return
	}

	if !res.DryRun && !res.Valid {
		ctx.JSON(http.StatusUnprocessableEntity, res)
		return
	}

	ctx.JSON(http.StatusOK, res)
}

func parseBoolQuery(ctx *gin.Context, key string, defaultVal bool) (bool, error) {
	raw := strings.TrimSpace(ctx.Query(key))
	if raw == "" {
		return defaultVal, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid boolean query parameter %q: %q", key, raw)
	}
	return v, nil
}
