package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// AgentTokenHandler serves /api/v1/agent-tokens: personal access token management for a
// signed-in user, and GET /self for a token to learn its own workspace and scopes.
type AgentTokenHandler struct {
	service services.AgentAccessService
	logger  *clients.Logger
}

// NewAgentTokenHandler returns the personal access token handler.
func NewAgentTokenHandler(service services.AgentAccessService, logger *clients.Logger) *AgentTokenHandler {
	return &AgentTokenHandler{service: service, logger: logger}
}

// requireSession refuses a personal access token on a management route. The router also
// keeps these routes off the token allow-list; this is the second lock.
func requireSession(c *gin.Context) bool {
	if middleware.IsAgentRequest(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
			Success: false, Error: "Personal access tokens cannot call this route.", Code: "agent_route_not_allowed",
		})
		return false
	}
	return true
}

// Create handles POST /api/v1/agent-tokens. The plaintext token is in this response only.
func (h *AgentTokenHandler) Create(c *gin.Context) {
	if !requireSession(c) {
		return
	}
	var req requests.CreateAgentTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, responses.ErrorResponse{Success: false, Error: "Invalid request body", Code: "VALIDATION_FAILED"})
		return
	}
	created, err := h.service.CreatePersonalToken(c.Request.Context(), c.GetString("user_id"), &req)
	if err != nil {
		middleware.HandleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"message": "Personal access token created. Copy it now: it is not shown again.",
		"data":    created,
	})
}

// List handles GET /api/v1/agent-tokens[?workspaceId=]. Without workspaceId it lists the
// caller's own tokens; with it, every personal token in that workspace (admins and owners).
func (h *AgentTokenHandler) List(c *gin.Context) {
	if !requireSession(c) {
		return
	}
	list, err := h.service.ListPersonalTokens(c.Request.Context(), c.GetString("user_id"), c.Query("workspaceId"))
	if err != nil {
		middleware.HandleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": list})
}

// Revoke handles DELETE /api/v1/agent-tokens/:id. It takes effect at once on every instance.
func (h *AgentTokenHandler) Revoke(c *gin.Context) {
	if !requireSession(c) {
		return
	}
	if err := h.service.RevokePersonalToken(c.Request.Context(), c.GetString("user_id"), c.Param("id")); err != nil {
		middleware.HandleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Personal access token revoked"})
}

// Self handles GET /api/v1/agent-tokens/self, for personal access tokens only.
func (h *AgentTokenHandler) Self(c *gin.Context) {
	p := middleware.AgentPrincipalFrom(c)
	if p == nil {
		c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
			Success: false, Error: "Only a personal access token can call this route.", Code: "agent_token_required",
		})
		return
	}
	scopes := make([]string, len(p.Scopes))
	for i, s := range p.Scopes {
		scopes[i] = string(s)
	}
	c.JSON(http.StatusOK, gin.H{"data": responses.AgentTokenSelfResponse{
		ID: p.GrantID, Name: p.Name, WorkspaceID: p.WorkspaceID, Scopes: scopes, ExpiresAt: p.ExpiresAt,
	}})
}

type mcpIntentRecorder interface {
	RecordMCPIntent(ctx context.Context, p *services.AgentPrincipal, method, toolName, status, intent string)
}

// HandleMCP serves POST /api/v1/mcp over Streamable HTTP for personal access tokens (txp_).
// Each request gets an isolated in-memory mcpbridge.Client and Server filtered to the token's
// granted scopes. platformProviders: the instance runs AI and RichAPI on TexAu's keys.
func (h *AgentTokenHandler) HandleMCP(apiBaseURL string, allowInsecureHTTP, platformProviders bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		p := middleware.AgentPrincipalFrom(c)
		if !middleware.IsAgentRequest(c) || p == nil {
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false, Error: "This endpoint requires a personal access token (txp_).", Code: "agent_token_required",
			})
			return
		}

		body, err := io.ReadAll(io.LimitReader(c.Request.Body, mcpbridge.MaxRequestLineBytes+1))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, responses.ErrorResponse{
				Success: false, Error: "Failed to read request body.", Code: "invalid_request",
			})
			return
		}
		if len(body) > mcpbridge.MaxRequestLineBytes {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, responses.ErrorResponse{
				Success: false, Error: "Request body too large.", Code: "payload_too_large",
			})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))

		var peek struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(bytes.TrimSpace(body), &peek)

		intent, ierr := mcpbridge.ExtractIntent(c.Request, peek.Params)
		if ierr != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, responses.ErrorResponse{
				Success: false, Error: ierr.Error(), Code: "invalid_intent",
			})
			return
		}

		ctx := c.Request.Context()
		if intent != "" {
			ctx = models.WithAgentIntent(ctx, intent)
			ctx = mcpbridge.WithIntent(ctx, intent)
			c.Request = c.Request.WithContext(ctx)
		}

		rawToken := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
		scopes := make([]string, len(p.Scopes))
		for i, s := range p.Scopes {
			scopes[i] = string(s)
		}
		info := mcpbridge.APITokenInfo{
			ID:          p.GrantID,
			Name:        p.Name,
			WorkspaceID: p.WorkspaceID,
			Scopes:      scopes,
			ExpiresAt:   p.ExpiresAt.UTC().Format(time.RFC3339),
		}
		cfg := mcpbridge.Config{
			APIURL:            strings.TrimRight(apiBaseURL, "/"),
			EnableWrites:      true,
			AllowInsecureHTTP: allowInsecureHTTP,
			PlatformProviders: platformProviders,
		}
		srv := mcpbridge.NewHostedServerForToken(cfg, rawToken, info, nil)
		srv.ServeHTTP(c.Writer, c.Request)

		if intent != "" {
			var toolName string
			if peek.Method == "tools/call" && len(peek.Params) > 0 {
				var tp struct {
					Name string `json:"name"`
				}
				if json.Unmarshal(peek.Params, &tp) == nil {
					toolName = tp.Name
				}
			}
			status := models.AuditStatusSuccess
			if c.Writer.Status() >= 400 {
				status = models.AuditStatusFailed
			}
			if rec, ok := h.service.(mcpIntentRecorder); ok {
				rec.RecordMCPIntent(ctx, p, peek.Method, toolName, status, intent)
			}
		}
	}
}
