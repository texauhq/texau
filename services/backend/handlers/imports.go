package handlers

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// ==================== IMPORT OPERATIONS ====================

const (
	// maxUploadFileSize is the default largest CSV accepted by UploadCSV when no plan limit overrides it.
	maxUploadFileSize = 10 * 1024 * 1024
	// maxUploadBodyBytes caps the whole multipart request (up to 50MB Enterprise file + headers).
	maxUploadBodyBytes = 55 * 1024 * 1024
)

// UploadCSV handles POST /api/v1/imports/upload
func (h *handler) UploadCSV(ctx *gin.Context) {
	workspaceID := workspaceIDFromContext(ctx)

	// Get max rows from context (set by entitlement middleware)
	maxRows, exists := ctx.Get("max_rows_per_table")
	if !exists {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "max rows limit not found"})
		return
	}
	maxRowsInt, ok := maxRows.(int)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "invalid max rows type"})
		return
	}

	// Determine plan-aware upload size cap (default 10MB; unlimited for self_host_plan).
	allowedFileBytes := int64(maxUploadFileSize)
	if ent, ok := ctx.Request.Context().Value(contextkeys.WorkspaceEntitlement).(*models.WorkspaceEntitlement); ok && ent != nil {
		if ent.IsSelfHost() {
			allowedFileBytes = 0
		} else if ent.MaxFileUploadBytes != nil && *ent.MaxFileUploadBytes > 0 {
			allowedFileBytes = int64(*ent.MaxFileUploadBytes)
		}
	}

	// Cap the body before parsing, so an oversized upload is cut off instead of
	// being spooled to disk in full.
	bodyCap := int64(maxUploadBodyBytes)
	if allowedFileBytes > 0 && allowedFileBytes+(1<<20) < bodyCap {
		bodyCap = allowedFileBytes + (1 << 20)
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, bodyCap)

	// Parse multipart form
	file, header, err := ctx.Request.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			limitMsg := "file size exceeds plan upload limit"
			if allowedFileBytes > 0 && allowedFileBytes%(1024*1024) == 0 {
				limitMsg = fmt.Sprintf("file size exceeds %dMB limit", allowedFileBytes/(1024*1024))
			}
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": limitMsg})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "file is required"})
		return
	}
	defer func() { _ = file.Close() }()

	// Check file size against plan entitlement
	if allowedFileBytes > 0 && header.Size > allowedFileBytes {
		limitMsg := "file size exceeds plan upload limit"
		if allowedFileBytes%(1024*1024) == 0 {
			limitMsg = fmt.Sprintf("file size exceeds %dMB limit", allowedFileBytes/(1024*1024))
		}
		ctx.JSON(http.StatusUnprocessableEntity, gin.H{"message": limitMsg})
		return
	}

	// Read file into buffer
	fileBuffer, err := io.ReadAll(file)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to read uploaded file")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "failed to read file"})
		return
	}

	// Validate and upload
	response, err := h.service.ValidateAndUploadCSV(ctx.Request.Context(), fileBuffer, header.Filename, header.Header.Get("Content-Type"), workspaceID, maxRowsInt)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to validate and upload CSV")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// CreateImport handles POST /api/v1/imports/create
func (h *handler) CreateImport(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var req requests.CreateImportRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// The import runs in the workspace the membership middleware validated; a different
	// workspaceId in the body is rejected rather than followed.
	if !bodyWorkspaceMatches(ctx, req.WorkspaceID) {
		return
	}
	req.WorkspaceID = workspaceIDFromContext(ctx)

	// Enqueue the import job
	response, err := h.service.EnqueueImportJob(ctx.Request.Context(), &req, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to enqueue import job")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// PreviewClayImport handles POST /api/v1/workspaces/:workspaceId/imports/clay/preview
func (h *handler) PreviewClayImport(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 2*1024*1024)
	var req services.ClayTableImportRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.PreviewClayImport(ctx.Request.Context(), req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Invalid Clay import preview request")
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid clay import configuration"})
		return
	}
	ctx.JSON(http.StatusOK, result)
}

type csvParityRequest struct {
	SourceCSV       string `json:"sourceCsv" binding:"required"`
	TargetCSV       string `json:"targetCsv" binding:"required"`
	KeyColumn       string `json:"keyColumn"`
	CaseInsensitive bool   `json:"caseInsensitive"`
	TrimWhitespace  bool   `json:"trimWhitespace"`
}

// CheckCSVParity handles POST /api/v1/workspaces/:workspaceId/imports/csv-parity
func (h *handler) CheckCSVParity(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 22*1024*1024)
	var req csvParityRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	report, err := h.service.CompareCSVParity(ctx.Request.Context(), []byte(req.SourceCSV), []byte(req.TargetCSV), services.CSVParityOptions{
		KeyColumn:       req.KeyColumn,
		CaseInsensitive: req.CaseInsensitive,
		TrimWhitespace:  req.TrimWhitespace,
	})
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Invalid CSV parity request")
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid csv parity request"})
		return
	}
	ctx.JSON(http.StatusOK, report)
}
