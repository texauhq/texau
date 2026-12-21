package handlers

import (
	"crypto/subtle"
	"html"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const (
	oauthStateCookieName = "texau_oauth_state"
	oauthStateCookiePath = "/api/v1/integrations"
)

// ==================== INTEGRATION ENDPOINTS ====================
// These handlers work with any ActionPackage that has auth configuration in the database.
// The auth configuration (OAuth URLs, API key settings) comes from ActionPackage.AuthConfig.

// GetIntegrationProviders handles GET /api/v1/integrations/providers
// Returns all ActionPackages that have auth configuration, with connection status for the workspace
func (h *handler) GetIntegrationProviders(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceId")

	// Bind query parameters
	var query requests.ListIntegrationProvidersQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid query parameters",
		})
		return
	}

	providers, err := h.service.GetIntegrationProviders(ctx.Request.Context(), workspaceID, query.Category, query.ExcludeCategory)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get integration providers")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to get integration providers",
		})
		return
	}

	ctx.JSON(http.StatusOK, providers)
}

// GetIntegrationActions handles GET /api/v1/integrations/providers/:packageId/actions
// Returns all actions for a specific ActionPackage
func (h *handler) GetIntegrationActions(ctx *gin.Context) {
	var uri requests.IntegrationProviderURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid package ID",
		})
		return
	}

	actions, err := h.service.GetIntegrationActions(ctx.Request.Context(), uri.PackageID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get integration actions")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, actions)
}

// InitiateIntegrationOAuth handles POST /api/v1/workspaces/:workspaceId/integrations/oauth/initiate
// Initiates OAuth flow for any ActionPackage that supports OAuth (has authorization_url in AuthConfig)
func (h *handler) InitiateIntegrationOAuth(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceId")
	userID := ctx.GetString("user_id")
	orgID := ctx.GetString("organization_id")

	var req requests.InitiateOAuthRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid request body",
		})
		return
	}

	response, err := h.service.InitiateOAuthFlow(ctx.Request.Context(), workspaceID, orgID, userID, req.PackageID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to initiate OAuth flow")
		middleware.HandleError(ctx, err)
		return
	}

	h.setOAuthStateCookie(ctx, response.State, int(services.OAuthStateTTL.Seconds()))
	ctx.JSON(http.StatusOK, response)
}

// StartIntegrationOAuth handles POST /api/v1/integrations/oauth/start. The web app submits a form
// (state + the user's token) in the new tab. This response is a top-level navigation on the backend's
// own site, so the state cookie sticks, and the provider's redirect to the callback sends it back.
func (h *handler) StartIntegrationOAuth(ctx *gin.Context) {
	// The form carries its own token, so a page on another site could start a flow for an
	// attacker's workspace in the victim's browser. Accept only posts from the web app.
	if !oauthStartOriginAllowed(ctx.GetHeader("Origin"), h.config.FrontendURL, h.config.CORSAllowedOrigins) {
		ctx.Redirect(http.StatusSeeOther, h.config.FrontendURL+"/oauth-status?error=link_expired")
		return
	}
	state := ctx.PostForm("state")
	providerURL, err := h.service.StartOAuthFlow(ctx.Request.Context(), state, ctx.GetString("user_id"))
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Rejected OAuth start")
		ctx.Redirect(http.StatusSeeOther, h.config.FrontendURL+"/oauth-status?error=link_expired")
		return
	}
	h.setOAuthStateCookie(ctx, state, int(services.OAuthStateTTL.Seconds()))
	ctx.Header("Cache-Control", "no-store")
	// Not a 303: browsers check a form post's redirects against the web app's CSP form-action,
	// which cannot list every provider. A page that navigates on its own is not a form redirect.
	ctx.Header("Referrer-Policy", "no-referrer")
	ctx.Data(http.StatusOK, "text/html; charset=utf-8", oauthRedirectPage(providerURL))
}

// oauthRedirectPage returns a page that opens providerURL, with a link if meta refresh is off.
func oauthRedirectPage(providerURL string) []byte {
	u := html.EscapeString(providerURL)
	return []byte(`<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=` + u +
		`"><title>Redirecting</title><p><a href="` + u + `">Continue to sign in</a></p>`)
}

// setOAuthStateCookie binds an OAuth flow to the browser that started it. The cookie is only sent
// back to the callback path (Lax allows the provider's top-level redirect).
func (h *handler) setOAuthStateCookie(ctx *gin.Context, value string, maxAge int) {
	secure := strings.HasPrefix(h.config.BackendURL, "https://")
	ctx.SetSameSite(http.SameSiteLaxMode)
	ctx.SetCookie(oauthStateCookieName, value, maxAge, oauthStateCookiePath, "", secure, true)
}

// IntegrationOAuthCallback handles GET /api/v1/integrations/callback/:provider
// OAuth callback handler - receives authorization code from OAuth provider
func (h *handler) IntegrationOAuthCallback(ctx *gin.Context) {
	var uri requests.IntegrationCallbackURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid provider",
		})
		return
	}

	browserState, _ := ctx.Cookie(oauthStateCookieName)
	if providerError := ctx.Query("error"); providerError != "" || ctx.Query("message") != "" {
		code := "provider_error"
		if providerError == "access_denied" {
			code = "link_expired"
			if browserState != "" && subtle.ConstantTimeCompare([]byte(browserState), []byte(ctx.Query("state"))) == 1 {
				h.setOAuthStateCookie(ctx, "", -1)
				code = "access_denied"
			}
		}
		ctx.Redirect(http.StatusTemporaryRedirect, h.config.FrontendURL+"/oauth-status?error="+code)
		return
	}

	var query requests.OAuthCallbackQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.Redirect(http.StatusTemporaryRedirect, h.config.FrontendURL+"/oauth-status?error=missing_required_parameters")
		return
	}

	h.setOAuthStateCookie(ctx, "", -1)

	redirectURL, err := h.service.HandleOAuthCallback(ctx.Request.Context(), uri.Provider, query.Code, query.State, browserState, query.AccountsServer)
	if err != nil {
		h.logger.WithFields(ctx.Request.Context(), map[string]interface{}{"provider": uri.Provider}).Error("OAuth callback failed")
		ctx.Redirect(http.StatusTemporaryRedirect, h.config.FrontendURL+"/oauth-status?error=callback_failed")
		return
	}

	ctx.Redirect(http.StatusTemporaryRedirect, redirectURL)
}

// IntegrationComposioCallback handles GET /api/v1/integrations/composio/callback
// Composio hosted connect callback handler - verifies state cookie and connected account workspace ownership.
func (h *handler) IntegrationComposioCallback(ctx *gin.Context) {
	state := ctx.Query("state")
	connectedAccountID := ctx.Query("connectedAccountId")
	if connectedAccountID == "" {
		connectedAccountID = ctx.Query("connected_account_id")
	}
	status := ctx.Query("status")

	browserState, _ := ctx.Cookie(oauthStateCookieName)
	h.setOAuthStateCookie(ctx, "", -1)

	redirectURL, err := h.service.HandleComposioCallback(ctx.Request.Context(), state, connectedAccountID, status, browserState)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Composio callback failed")
		ctx.Redirect(http.StatusTemporaryRedirect, h.config.FrontendURL+"/oauth-status?error=callback_failed")
		return
	}

	ctx.Redirect(http.StatusTemporaryRedirect, redirectURL)
}

// ConnectIntegrationWithAPIKey handles POST /api/v1/workspaces/:workspaceId/integrations/connect/api-key
// Connects to any ActionPackage using API key authentication
func (h *handler) ConnectIntegrationWithAPIKey(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceId")
	userID := ctx.GetString("user_id")
	orgID := ctx.GetString("organization_id")

	var req requests.ConnectWithAPIKeyRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Invalid request body",
		})
		return
	}

	connection, err := h.service.ConnectWithAPIKey(ctx.Request.Context(), workspaceID, orgID, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to connect with API key")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Connected successfully",
		"data":    connection,
	})
}

// GetIntegrationConnections handles GET /api/v1/workspaces/:workspaceId/integrations/connections
// Returns all integration connections for a workspace
func (h *handler) GetIntegrationConnections(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceId")

	// Optional filter by packageId
	packageID := ctx.Query("packageId")

	connections, err := h.service.GetIntegrationConnections(ctx.Request.Context(), workspaceID, packageID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get integration connections")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to get connections",
		})
		return
	}

	ctx.JSON(http.StatusOK, connections)
}

// DisconnectIntegration handles DELETE /api/v1/workspaces/:workspaceId/integrations/connections/:connectionId
// Disconnects an integration and removes credentials from SSM
func (h *handler) DisconnectIntegration(ctx *gin.Context) {
	var uri requests.WorkspaceConnectionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	if err := h.service.DisconnectIntegration(ctx.Request.Context(), uri.WorkspaceID, uri.ConnectionID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to disconnect integration")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Disconnected successfully",
	})
}

// ReplaceIntegrationAPIKey handles PUT /api/v1/workspaces/:workspaceId/integrations/connections/:connectionId/api-key
// Swaps the key in place, so the connection id that columns point at stays the same.
func (h *handler) ReplaceIntegrationAPIKey(ctx *gin.Context) {
	var uri requests.WorkspaceConnectionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.ReplaceAPIKeyRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request body"})
		return
	}
	connection, err := h.service.ReplaceAPIKey(ctx.Request.Context(), uri.WorkspaceID, uri.ConnectionID, req.Credentials)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to replace API key")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Key replaced", "data": connection})
}

// RefreshIntegrationToken handles POST /api/v1/workspaces/:workspaceId/integrations/connections/:connectionId/refresh
// Refreshes OAuth token for an integration connection
func (h *handler) RefreshIntegrationToken(ctx *gin.Context) {
	var uri requests.WorkspaceConnectionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	connection, err := h.service.RefreshIntegrationToken(ctx.Request.Context(), uri.WorkspaceID, uri.ConnectionID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to refresh integration token")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Token refreshed successfully",
		"data":    connection,
	})
}

// TestIntegrationConnection handles POST /api/v1/workspaces/:workspaceId/integrations/connections/:connectionId/test
// Tests if an integration connection is valid
func (h *handler) TestIntegrationConnection(ctx *gin.Context) {
	var uri requests.WorkspaceConnectionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.TestIntegrationConnection(ctx.Request.Context(), uri.WorkspaceID, uri.ConnectionID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to test integration connection")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to test connection",
		})
		return
	}

	statusCode := http.StatusOK
	if !result.Success {
		statusCode = http.StatusBadRequest
	}

	ctx.JSON(statusCode, result)
}

// TestProviderKey handles POST /integrations/test. It checks a provider key without
// storing it or charging credits. A rejected key is 200 with ok:false.
func (h *handler) TestProviderKey(ctx *gin.Context) {
	var req requests.TestProviderKeyRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	if req.ConnectionID != "" {
		result, err := h.service.TestSavedKey(ctx.Request.Context(), ctx.GetString("user_id"), req.WorkspaceID, req.ConnectionID)
		if err != nil {
			middleware.HandleError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, result)
		return
	}
	ref := req.IntegrationCatalogID
	if ref == "" {
		ref = req.Provider
	}
	creds := req.Credentials
	if creds == nil {
		creds = map[string]string{}
	}
	if req.Key != "" && creds["api_key"] == "" {
		creds["api_key"] = req.Key
	}
	if ref == "" || len(creds) == 0 {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "integrationCatalogId and credentials are required"})
		return
	}

	result, err := h.service.TestProviderKey(ctx.Request.Context(), ref, creds)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, result)
}

// GetKeyDependents handles GET /integrations/keys/:id/dependents for the workspace set by
// the WorkspaceMember middleware (X-Workspace-Id header).
func (h *handler) GetKeyDependents(ctx *gin.Context) {
	result, err := h.service.GetKeyDependents(ctx.Request.Context(), ctx.GetString("workspace_id"), ctx.Param("id"))
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, result)
}

// oauthStartOriginAllowed reports whether origin is the web app: FRONTEND_URL or an explicit
// CORS origin (a "*" entry allows nothing here). A missing or "null" origin is refused.
func oauthStartOriginAllowed(origin, frontendURL string, corsOrigins []string) bool {
	origin = strings.TrimSuffix(origin, "/")
	if origin == "" || origin == "null" {
		return false
	}
	for _, allowed := range append([]string{frontendURL}, corsOrigins...) {
		if allowed = strings.TrimSuffix(allowed, "/"); allowed != "*" && strings.EqualFold(origin, allowed) {
			return true
		}
	}
	return false
}
