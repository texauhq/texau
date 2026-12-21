package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type tableAlertRuleURI struct {
	TableID string `uri:"tableId" binding:"required,uuid"`
	RuleID  string `uri:"ruleId" binding:"required,uuid"`
}

type tableVersionURI struct {
	TableID   string `uri:"tableId" binding:"required,uuid"`
	VersionID string `uri:"versionId" binding:"required,uuid"`
}

type workspaceFunctionURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	FunctionID  string `uri:"functionId" binding:"required,uuid"`
}

// CreateTableAlertRule handles POST /api/v1/tables/:tableId/alerts (T34: zero-credit monitor).
func (h *handler) CreateTableAlertRule(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req services.CreateTableAlertRuleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	rule, err := h.service.CreateTableAlertRule(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID, ctx.GetString("user_id"), &req)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"data": rule})
}

// ListTableAlertRules handles GET /api/v1/tables/:tableId/alerts.
func (h *handler) ListTableAlertRules(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	rules, err := h.service.ListTableAlertRules(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	if !canEditTableConfig(ctx) {
		rules = slices.Clone(rules)
		for i := range rules {
			rules[i].Destination = models.JSONB{"configured": len(rules[i].Destination) != 0}
		}
	}
	ctx.JSON(http.StatusOK, gin.H{"data": rules})
}

// UpdateTableAlertRule handles PATCH /api/v1/tables/:tableId/alerts/:ruleId.
func (h *handler) UpdateTableAlertRule(ctx *gin.Context) {
	var uri tableAlertRuleURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req services.UpdateTableAlertRuleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	rule, err := h.service.UpdateTableAlertRule(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID, uri.RuleID, &req)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": rule})
}

// DeleteTableAlertRule handles DELETE /api/v1/tables/:tableId/alerts/:ruleId.
func (h *handler) DeleteTableAlertRule(ctx *gin.Context) {
	var uri tableAlertRuleURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	if err := h.service.DeleteTableAlertRule(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID, uri.RuleID); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Alert rule deleted"})
}

// EvaluateTableAlertRules handles POST /api/v1/tables/:tableId/alerts/evaluate (zero credits).
func (h *handler) EvaluateTableAlertRules(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var event services.TableAlertEvent
	if err := ctx.ShouldBindJSON(&event); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	results, err := h.service.EvaluateTableAlertRules(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID, event)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": results, "creditsCharged": 0})
}

// EnrichTableSync handles POST /api/v1/tables/:tableId/enrich (T42: synchronous bounded-latency enrich).
func (h *handler) EnrichTableSync(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req services.EnrichTableSyncRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	req.OrganizationID = ctx.GetString("organization_id")
	req.IdempotencyKey = strings.TrimSpace(ctx.GetHeader("Idempotency-Key"))

	resp, err := h.service.EnrichTableSync(ctx.Request.Context(), uri.TableID, ctx.GetString("user_id"), workspaceIDFromContext(ctx), &req)
	if err != nil {
		var domainErr *backenderr.DomainError
		if errors.As(err, &domainErr) && domainErr.Code == backenderr.CodeInsufficientCredits {
			ctx.JSON(http.StatusPaymentRequired, gin.H{
				"message":        domainErr.Message,
				"code":           domainErr.Code,
				"affordableRows": domainErr.Details["affordableRows"],
			})
			return
		}
		middleware.HandleError(ctx, err)
		return
	}

	statusCode := http.StatusOK
	if resp.TimedOut {
		statusCode = http.StatusAccepted
	}
	ctx.JSON(statusCode, gin.H{"data": resp})
}

func sanitizeTableConfigVersion(v models.TableConfigVersion) models.TableConfigVersion {
	if len(v.Snapshot) == 0 {
		return v
	}
	raw := responses.RedactStoredConfig(v.Snapshot)
	if len(raw) == 0 {
		v.Snapshot = models.JSONB{}
		return v
	}
	var scrubbed models.JSONB
	if err := json.Unmarshal(raw, &scrubbed); err != nil {
		v.Snapshot = models.JSONB{}
		return v
	}
	v.Snapshot = scrubbed
	return v
}

// ListTableConfigVersions handles GET /api/v1/tables/:tableId/versions (T41).
func (h *handler) ListTableConfigVersions(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	limit := 25
	if rawLimit := strings.TrimSpace(ctx.Query("limit")); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	versions, err := h.service.ListTableConfigVersions(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID, limit)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	versions = slices.Clone(versions)
	for i := range versions {
		versions[i] = sanitizeTableConfigVersion(versions[i])
	}
	ctx.JSON(http.StatusOK, gin.H{"data": versions})
}

// SnapshotTableConfig handles POST /api/v1/tables/:tableId/versions (T41).
func (h *handler) SnapshotTableConfig(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = ctx.ShouldBindJSON(&body)
	if strings.TrimSpace(body.Reason) == "" {
		body.Reason = "manual"
	}
	version, err := h.service.SnapshotTableConfig(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID, ctx.GetString("user_id"), body.Reason)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	if version != nil {
		sanitized := sanitizeTableConfigVersion(*version)
		version = &sanitized
	}
	ctx.JSON(http.StatusCreated, gin.H{"data": version})
}

// RollbackTableConfig handles POST /api/v1/tables/:tableId/versions/:versionId/rollback (T41).
func (h *handler) RollbackTableConfig(ctx *gin.Context) {
	var uri tableVersionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	version, err := h.service.RollbackTableConfig(ctx.Request.Context(), workspaceIDFromContext(ctx), uri.TableID, uri.VersionID, ctx.GetString("user_id"))
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	if version != nil {
		sanitized := sanitizeTableConfigVersion(*version)
		version = &sanitized
	}
	ctx.JSON(http.StatusOK, gin.H{"data": version})
}

// CreateWorkspaceFunction handles POST /api/v1/workspaces/:workspaceId/functions (T41).
func (h *handler) CreateWorkspaceFunction(ctx *gin.Context) {
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req services.CreateWorkspaceFunctionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	fn, err := h.service.CreateWorkspaceFunction(ctx.Request.Context(), uri.WorkspaceID, ctx.GetString("user_id"), &req)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"data": fn})
}

// ListWorkspaceFunctions handles GET /api/v1/workspaces/:workspaceId/functions (T41).
func (h *handler) ListWorkspaceFunctions(ctx *gin.Context) {
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	readCtx := services.WithWorkspaceFunctionReaderRole(ctx.Request.Context(), models.WorkspaceRole(ctx.GetString("membership_role")))
	fns, err := h.service.ListWorkspaceFunctions(readCtx, uri.WorkspaceID)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": fns})
}

// GetWorkspaceFunction handles GET /api/v1/workspaces/:workspaceId/functions/:functionId (T41).
func (h *handler) GetWorkspaceFunction(ctx *gin.Context) {
	var uri workspaceFunctionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	readCtx := services.WithWorkspaceFunctionReaderRole(ctx.Request.Context(), models.WorkspaceRole(ctx.GetString("membership_role")))
	fn, err := h.service.GetWorkspaceFunction(readCtx, uri.WorkspaceID, uri.FunctionID)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": fn})
}

// UpdateWorkspaceFunction handles PATCH /api/v1/workspaces/:workspaceId/functions/:functionId (T41).
func (h *handler) UpdateWorkspaceFunction(ctx *gin.Context) {
	var uri workspaceFunctionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req services.UpdateWorkspaceFunctionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	fn, err := h.service.UpdateWorkspaceFunction(ctx.Request.Context(), uri.WorkspaceID, uri.FunctionID, &req)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": fn})
}

// DeleteWorkspaceFunction handles DELETE /api/v1/workspaces/:workspaceId/functions/:functionId (T41).
func (h *handler) DeleteWorkspaceFunction(ctx *gin.Context) {
	var uri workspaceFunctionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	if err := h.service.DeleteWorkspaceFunction(ctx.Request.Context(), uri.WorkspaceID, uri.FunctionID); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Workspace function deleted"})
}
