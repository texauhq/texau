package handlers

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const maxHubSpotWebhookBodyBytes = 5 << 20 // 5 MiB

// ==================== CRM TWO-WAY SYNC ENDPOINTS ====================

// GetTableCRMSync handles GET /api/v1/workspaces/:workspaceId/tables/:tableId/sync
func (h *handler) GetTableCRMSync(ctx *gin.Context) {
	workspaceID, tableID, ok := parseSyncPathIDs(ctx)
	if !ok {
		return
	}

	cfg, err := h.service.GetTableCRMSync(ctx.Request.Context(), workspaceID, tableID)
	if err != nil {
		writeCRMSyncError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "CRM sync configuration fetched successfully",
		"data":    cfg,
	})
}

// CreateTableCRMSync handles POST /api/v1/workspaces/:workspaceId/tables/:tableId/sync
func (h *handler) CreateTableCRMSync(ctx *gin.Context) {
	workspaceID, tableID, ok := parseSyncPathIDs(ctx)
	if !ok {
		return
	}

	var req services.CRMSyncConfig
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "invalid CRM sync configuration payload",
			"error":   err.Error(),
		})
		return
	}
	req.WorkspaceID = workspaceID
	req.TableID = tableID
	// Never trust client-supplied portal_id; service derives it strictly from the workspace connection.
	req.PortalID = ""

	cfg, err := h.service.CreateTableCRMSync(ctx.Request.Context(), &req)
	if err != nil {
		writeCRMSyncError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "CRM sync configuration created successfully",
		"data":    cfg,
	})
}

// UpdateTableCRMSync handles PUT /api/v1/workspaces/:workspaceId/tables/:tableId/sync
func (h *handler) UpdateTableCRMSync(ctx *gin.Context) {
	workspaceID, tableID, ok := parseSyncPathIDs(ctx)
	if !ok {
		return
	}

	// PUT is a partial update: start from the stored config and overlay only the fields the client
	// sent, so {"status":"paused"} (pause/resume) does not wipe mappings or the connection.
	existing, err := h.service.GetTableCRMSync(ctx.Request.Context(), workspaceID, tableID)
	if err != nil {
		writeCRMSyncError(ctx, err)
		return
	}
	req := *existing
	req.FieldMappings = nil // json.Unmarshal would merge into the existing map; replace it instead
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "invalid CRM sync configuration payload",
			"error":   err.Error(),
		})
		return
	}
	if req.FieldMappings == nil {
		req.FieldMappings = existing.FieldMappings
	}
	req.ID = existing.ID
	req.WorkspaceID = workspaceID
	req.TableID = tableID
	// Never trust client-supplied portal_id; service derives it strictly from the workspace connection.
	req.PortalID = ""

	cfg, err := h.service.UpdateTableCRMSync(ctx.Request.Context(), &req)
	if err != nil {
		writeCRMSyncError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "CRM sync configuration updated successfully",
		"data":    cfg,
	})
}

// DeleteTableCRMSync handles DELETE /api/v1/workspaces/:workspaceId/tables/:tableId/sync
func (h *handler) DeleteTableCRMSync(ctx *gin.Context) {
	workspaceID, tableID, ok := parseSyncPathIDs(ctx)
	if !ok {
		return
	}

	if err := h.service.DeleteTableCRMSync(ctx.Request.Context(), workspaceID, tableID); err != nil {
		writeCRMSyncError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "CRM sync configuration deleted successfully",
	})
}

// RunTableCRMSync handles POST /api/v1/workspaces/:workspaceId/tables/:tableId/sync/run
func (h *handler) RunTableCRMSync(ctx *gin.Context) {
	workspaceID, tableID, ok := parseSyncPathIDs(ctx)
	if !ok {
		return
	}

	result, err := h.service.RunTableCRMSync(ctx.Request.Context(), workspaceID, tableID)
	if err != nil {
		writeCRMSyncError(ctx, err)
		return
	}

	ctx.JSON(http.StatusAccepted, gin.H{
		"message": "CRM sync run triggered successfully",
		"data":    result,
	})
}

// HubSpotWebhook handles POST /webhooks/hubspot (public; verified via X-HubSpot-Signature-v3).
func (h *handler) HubSpotWebhook(ctx *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(ctx.Request.Body, maxHubSpotWebhookBodyBytes+1))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "failed to read request body"})
		return
	}
	if len(body) > maxHubSpotWebhookBodyBytes {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "webhook payload too large"})
		return
	}

	requestURI := h.buildExternalRequestURI(ctx)
	sigHeader := ctx.GetHeader("X-HubSpot-Signature-v3")
	tsHeader := ctx.GetHeader("X-HubSpot-Request-Timestamp")

	result, err := h.service.ProcessHubSpotWebhook(
		ctx.Request.Context(),
		ctx.Request.Method,
		requestURI,
		body,
		tsHeader,
		sigHeader,
	)
	if err != nil {
		writeCRMSyncError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "HubSpot webhook processed",
		"data":    result,
	})
}

func parseSyncPathIDs(ctx *gin.Context) (string, string, bool) {
	workspaceID := strings.TrimSpace(ctx.Param("workspaceId"))
	tableID := strings.TrimSpace(ctx.Param("tableId"))
	if _, err := uuid.Parse(workspaceID); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return "", "", false
	}
	if _, err := uuid.Parse(tableID); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "tableId must be a valid UUID"})
		return "", "", false
	}
	return workspaceID, tableID, true
}

// buildExternalRequestURI is the URL HubSpot signed. It is built from the configured public
// BACKEND_URL, never from X-Forwarded-* headers, which any client can set.
func (h *handler) buildExternalRequestURI(ctx *gin.Context) string {
	if h.config != nil {
		if base := strings.TrimRight(strings.TrimSpace(h.config.BackendURL), "/"); base != "" {
			return base + ctx.Request.URL.RequestURI()
		}
	}
	scheme := "http"
	if ctx.Request.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + ctx.Request.Host + ctx.Request.URL.RequestURI()
}

func writeCRMSyncError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrHubSpotSignatureInvalid), errors.Is(err, services.ErrHubSpotTimestampExpired):
		ctx.JSON(http.StatusUnauthorized, gin.H{"message": err.Error()})
	case errors.Is(err, services.ErrHubSpotSecretUnavailable):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"message": err.Error()})
	case errors.Is(err, services.ErrCRMSyncConfigNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
	case errors.Is(err, services.ErrCRMSyncConfigConflict), errors.Is(err, services.ErrCRMSyncRunInProgress):
		ctx.JSON(http.StatusConflict, gin.H{"message": err.Error()})
	case errors.Is(err, services.ErrCRMSyncInvalidInput):
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "CRM sync operation failed"})
	}
}
