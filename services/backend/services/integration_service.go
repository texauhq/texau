package services

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/zohodc"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// OAuthStateTTL is the TTL for OAuth state in Redis (10 minutes)
const OAuthStateTTL = 10 * time.Minute

// OAuthState stores state for OAuth flow in Redis
type OAuthState struct {
	WorkspaceID        string    `json:"workspace_id"`
	OrganizationID     string    `json:"organization_id"`
	UserID             string    `json:"user_id"`
	PackageID          string    `json:"package_id"`
	Provider           string    `json:"provider"`
	ConnectedAccountID string    `json:"connected_account_id,omitempty"`
	Toolkit            string    `json:"toolkit,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

type composioPackageAuthConfig struct {
	Toolkit         string
	AuthConfigIDEnv string
	AuthConfigID    string
}

func (s *service) composioManagedAuthAllowed() bool {
	if s.config == nil {
		return false
	}
	return s.config.Features.ComposioManagedAuthAllowed
}

// composioConfigured checks whether a Composio-backed ActionPackage can be connected on this server.
// Fails closed when COMPOSIO_API_KEY is unset (or client is nil), or when managed auth is disallowed
// (hosted Cloud default) and the package's authConfigIdEnv is unset.
func (s *service) composioConfigured(authCfg map[string]interface{}) (composioPackageAuthConfig, bool) {
	if s.config == nil || strings.TrimSpace(s.config.ComposioAPIKey) == "" || s.composioClient == nil {
		return composioPackageAuthConfig{}, false
	}

	toolkit, _ := authCfg["toolkit"].(string)
	toolkit = strings.TrimSpace(toolkit)
	authConfigIDEnv, _ := authCfg["authConfigIdEnv"].(string)
	authConfigIDEnv = strings.TrimSpace(authConfigIDEnv)

	var authConfigID string
	if authConfigIDEnv != "" {
		authConfigID = strings.TrimSpace(os.Getenv(authConfigIDEnv))
	}

	if !s.composioManagedAuthAllowed() && authConfigID == "" {
		return composioPackageAuthConfig{}, false
	}

	return composioPackageAuthConfig{
		Toolkit:         toolkit,
		AuthConfigIDEnv: authConfigIDEnv,
		AuthConfigID:    authConfigID,
	}, true
}

// composioUpstreamError is shown when Composio rejects a connect request. Without it the
// generic error mapper calls "failed to initiate X connection" a database error.
func composioUpstreamError(displayName string) error {
	return backenderr.NewDomainError(backenderr.CodeUnavailable,
		fmt.Sprintf("Could not start the %s connection. Composio rejected the request. Please try again later.", displayName),
		http.StatusBadGateway, nil)
}

// oauthUnconfigured is true for an OAuth or Composio package whose required server-side
// credentials/config are not set on this server. Nobody can connect it.
func (s *service) oauthUnconfigured(pkg *models.ActionPackage) bool {
	if pkg.AuthConfig == nil {
		return false
	}
	cfg, err := s.parseJSONConfig(pkg.AuthConfig)
	if err != nil || cfg == nil {
		return false
	}
	switch t, _ := cfg["type"].(string); t {
	case "oauth2":
		_, clientID, _, clientSecret, _ := s.extractOAuthConfig(cfg)
		return clientID == "" || clientSecret == ""
	case "composio":
		_, ok := s.composioConfigured(cfg)
		return !ok
	default:
		return false
	}
}

// unconfiguredOAuthPackageIDs lists the packages oauthUnconfigured rejects. Their actions are hidden.
// One small query per action list; cache it if the action list gets hot.
func (s *service) unconfiguredOAuthPackageIDs(ctx context.Context) []string {
	packages, err := s.repo.GetPackagesWithAuthConfig(ctx)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Could not check OAuth packages; showing all actions")
		return nil
	}
	ids := []string{}
	for i := range packages {
		if s.oauthUnconfigured(&packages[i]) {
			ids = append(ids, packages[i].ID)
		}
	}
	return ids
}

// GetIntegrationProviders returns all packages that have auth configuration with connection status
func (s *service) GetIntegrationProviders(ctx context.Context, workspaceID string, category string, excludeCategory string) (*responses.IntegrationProvidersResponse, error) {
	// Get all packages that have auth configuration
	packages, err := s.repo.GetPackagesWithAuthConfig(ctx)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get integration providers")
		return nil, fmt.Errorf("failed to get integration providers: %w", err)
	}

	// Get existing connections for this workspace (if workspaceID provided)
	var connectionMap map[string]*models.WorkspaceApiKey

	connections, err := s.repo.GetWorkspaceIntegrationConnections(ctx, workspaceID, "")
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspace connections")
		return nil, fmt.Errorf("failed to get connections: %w", err)
	}

	connectionMap = make(map[string]*models.WorkspaceApiKey)
	for i := range connections {
		connectionMap[connections[i].PackageID] = &connections[i]
	}

	// Build response with optional category filtering
	providerResponses := make([]responses.IntegrationProviderResponse, 0, len(packages))
	for _, pkg := range packages {
		// Filter by category if specified
		if category != "" {
			hasCategory := false
			for _, cat := range pkg.Categories {
				if cat == category {
					hasCategory = true
					break
				}
			}
			if !hasCategory {
				continue
			}
		}

		// Exclude by category if specified
		if excludeCategory != "" {
			hasExcludedCategory := false
			for _, cat := range pkg.Categories {
				if cat == excludeCategory {
					hasExcludedCategory = true
					break
				}
			}
			if hasExcludedCategory {
				continue
			}
		}

		connection := connectionMap[pkg.ID]
		// An existing connection stays listed so it can be managed or removed.
		if connection == nil && s.oauthUnconfigured(&pkg) {
			continue
		}
		providerResponses = append(providerResponses, *responses.ToIntegrationProviderResponse(&pkg, connection))
	}

	// Sort providers: connected ones first, then by display name
	sort.Slice(providerResponses, func(i, j int) bool {
		if providerResponses[i].IsConnected != providerResponses[j].IsConnected {
			return providerResponses[i].IsConnected
		}
		return providerResponses[i].DisplayName < providerResponses[j].DisplayName
	})

	return &responses.IntegrationProvidersResponse{
		Data: providerResponses,
	}, nil
}

// GetIntegrationActions returns all actions for a specific package
func (s *service) GetIntegrationActions(ctx context.Context, packageID string) (*responses.IntegrationActionsResponse, error) {
	// Get the package first
	pkg, err := s.repo.GetPackageByID(ctx, packageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get package")
		return nil, fmt.Errorf("package not found: %w", err)
	}

	// Get actions for the package
	actions, err := s.repo.GetActionsByPackageID(ctx, packageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get actions for package")
		return nil, fmt.Errorf("failed to get actions: %w", err)
	}

	// Build response
	actionResponses := make([]responses.IntegrationActionResponse, 0, len(actions))
	for _, action := range actions {
		actionResponses = append(actionResponses, *responses.ToIntegrationActionResponse(&action))
	}

	return &responses.IntegrationActionsResponse{
		Data:       actionResponses,
		PackageID:  packageID,
		PackageKey: pkg.PackageKey,
	}, nil
}

func oauthStartKey(state string) string { return "integration:oauth:start:" + state }

// InitiateOAuthFlow starts an OAuth or Composio connection. It keeps the provider URL in Redis for
// StartOAuthFlow: the browser opens the provider through the backend, so the backend can set the
// state cookie on its own site. A cookie set by the cross-site initiate fetch is dropped.
func (s *service) InitiateOAuthFlow(ctx context.Context, workspaceID, orgID, userID string, packageID string) (*responses.OAuthInitiateResponse, error) {
	resp, err := s.initiateOAuthFlow(ctx, workspaceID, orgID, userID, packageID)
	if err != nil || resp == nil || s.redisClient == nil {
		return resp, err
	}
	if err := s.redisClient.Set(ctx, oauthStartKey(resp.State), resp.AuthorizationURL, OAuthStateTTL); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to store OAuth start URL in Redis")
		return nil, fmt.Errorf("failed to store OAuth state: %w", err)
	}
	return resp, nil
}

// StartOAuthFlow returns the provider URL for a connection that userID started. A link works once,
// and only for the user who started it, so a link sent by someone else cannot bind their workspace.
func (s *service) StartOAuthFlow(ctx context.Context, state, userID string) (string, error) {
	state = strings.TrimSpace(state)
	if state == "" || userID == "" || s.redisClient == nil {
		return "", errors.New("oauth start: missing state or user")
	}
	stateJSON, err := s.redisClient.Get(ctx, fmt.Sprintf("integration:oauth:state:%s", state))
	if err != nil || stateJSON == "" {
		return "", errors.New("oauth start: state not found or expired")
	}
	var oauthState OAuthState
	if err := json.Unmarshal([]byte(stateJSON), &oauthState); err != nil {
		return "", fmt.Errorf("oauth start: bad state: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(oauthState.UserID), []byte(userID)) != 1 {
		return "", errors.New("oauth start: state belongs to another user")
	}
	providerURL, err := s.redisClient.GetDel(ctx, oauthStartKey(state))
	if err != nil || providerURL == "" {
		return "", errors.New("oauth start: link already used or expired")
	}
	return providerURL, nil
}

func (s *service) initiateOAuthFlow(ctx context.Context, workspaceID, orgID, userID string, packageID string) (*responses.OAuthInitiateResponse, error) {
	// Get the package to determine the provider and OAuth config
	pkg, err := s.repo.GetPackageByID(ctx, packageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get package")
		return nil, fmt.Errorf("package not found: %w", err)
	}

	// Check if already connected
	existing, err := s.repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, packageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to check existing connection")
		return nil, fmt.Errorf("failed to check existing connection: %w", err)
	}
	if existing != nil {
		return nil, fmt.Errorf("already connected to %s", pkg.DisplayName)
	}

	if err := s.checkIntegrationQuota(ctx, workspaceID); err != nil {
		return nil, err
	}

	// Get OAuth config from package authConfig
	if pkg.AuthConfig == nil {
		return nil, fmt.Errorf("%s does not have auth configuration", pkg.DisplayName)
	}

	authConfig, err := s.parseJSONConfig(pkg.AuthConfig)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse auth config")
		return nil, fmt.Errorf("%s has invalid auth configuration: %w", pkg.DisplayName, err)
	}

	if authType, _ := authConfig["type"].(string); authType == "composio" {
		return s.initiateComposioFlow(ctx, workspaceID, orgID, userID, pkg, authConfig)
	}

	// Extract OAuth configuration - support both old and new formats
	authURL, clientID, scopes, _, _ := s.extractOAuthConfig(authConfig)

	if authURL == "" || clientID == "" {
		return nil, fmt.Errorf("%s OAuth is not configured", pkg.DisplayName)
	}

	// Generate state token
	state := uuid.Must(uuid.NewV7()).String()

	// Store state in Redis
	oauthState := &OAuthState{
		WorkspaceID:    workspaceID,
		OrganizationID: orgID,
		UserID:         userID,
		PackageID:      packageID,
		Provider:       pkg.PackageKey,
		CreatedAt:      time.Now(),
	}

	stateJSON, err := json.Marshal(oauthState)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal OAuth state: %w", err)
	}

	if err := s.redisClient.Set(ctx, fmt.Sprintf("integration:oauth:state:%s", state), string(stateJSON), OAuthStateTTL); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to store OAuth state in Redis")
		return nil, fmt.Errorf("failed to store OAuth state: %w", err)
	}

	// Build authorization URL with query parameters
	redirectURI := resolveOAuthRedirectURI(s.config.BackendURL, authConfig, pkg.PackageKey)

	authURLParsed, err := url.Parse(authURL)
	if err != nil {
		return nil, fmt.Errorf("invalid authorization URL: %w", err)
	}

	q := authURLParsed.Query()
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("response_type", "code")
	if scopes != "" {
		q.Set("scope", scopes)
	}
	authURLParsed.RawQuery = q.Encode()

	return &responses.OAuthInitiateResponse{
		AuthorizationURL: authURLParsed.String(),
		State:            state,
		Provider:         pkg.PackageKey,
	}, nil
}

// resolveOAuthRedirectURI resolves the OAuth redirect_uri in priority order:
// 1. <PREFIX>_REDIRECT_URI env var derived from authConfig.client.idEnv (replacing _CLIENT_ID with _REDIRECT_URI)
// 2. authConfig.params.defaultRedirectUri when non-empty
// 3. <backendURL>/api/v1/integrations/callback/<packageKey>
func resolveOAuthRedirectURI(backendURL string, authConfig map[string]interface{}, packageKey string) string {
	if client, ok := authConfig["client"].(map[string]interface{}); ok {
		if idEnv, ok := client["idEnv"].(string); ok {
			idEnv = strings.TrimSpace(idEnv)
			if idEnv != "" {
				redirectEnv := idEnv + "_REDIRECT_URI"
				if strings.HasSuffix(idEnv, "_CLIENT_ID") {
					redirectEnv = strings.TrimSuffix(idEnv, "_CLIENT_ID") + "_REDIRECT_URI"
				}
				if override := strings.TrimSpace(os.Getenv(redirectEnv)); override != "" {
					return override
				}
			}
		}
	}
	if params, ok := authConfig["params"].(map[string]interface{}); ok {
		if defaultURI, ok := params["defaultRedirectUri"].(string); ok {
			if trimmed := strings.TrimSpace(defaultURI); trimmed != "" {
				return trimmed
			}
		}
	}
	return fmt.Sprintf("%s/api/v1/integrations/callback/%s", strings.TrimRight(backendURL, "/"), packageKey)
}

func normalizeOAuthProviderKey(provider string) string {
	s := strings.ToLower(strings.TrimSpace(provider))
	s = strings.TrimSuffix(s, "-package")
	s = strings.TrimSuffix(s, "_package")
	s = strings.TrimSuffix(s, "package")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	return s
}

func oauthProvidersMatch(a, b string) bool {
	if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) {
		return strings.TrimSpace(a) != ""
	}
	na := normalizeOAuthProviderKey(a)
	nb := normalizeOAuthProviderKey(b)
	return na != "" && na == nb
}

func (s *service) lookupActionPackageForOAuthCallback(ctx context.Context, provider string, oauthState *OAuthState) (*models.ActionPackage, error) {
	if pkg, err := s.repo.GetActionPackageByKey(ctx, provider); err == nil && pkg != nil {
		return pkg, nil
	}
	if oauthState != nil && oauthState.Provider != "" && oauthState.Provider != provider && oauthProvidersMatch(oauthState.Provider, provider) {
		if pkg, err := s.repo.GetActionPackageByKey(ctx, oauthState.Provider); err == nil && pkg != nil {
			return pkg, nil
		}
	}
	if packages, err := s.repo.GetPackagesWithAuthConfig(ctx); err == nil {
		for i := range packages {
			if strings.EqualFold(packages[i].PackageKey, provider) {
				return &packages[i], nil
			}
		}
		for i := range packages {
			if oauthProvidersMatch(packages[i].PackageKey, provider) {
				return &packages[i], nil
			}
		}
	}
	if oauthState != nil && oauthState.PackageID != "" {
		if pkg, err := s.repo.GetPackageByID(ctx, oauthState.PackageID); err == nil && pkg != nil && oauthProvidersMatch(pkg.PackageKey, provider) {
			return pkg, nil
		}
	}
	slug := strings.ToLower(strings.TrimSpace(provider))
	if slug != "" {
		candidates := []string{
			slug,
			strings.ToUpper(slug[:1]) + slug[1:] + "Package",
			slug + "-package",
		}
		for _, candidate := range candidates {
			if candidate == provider {
				continue
			}
			if pkg, err := s.repo.GetActionPackageByKey(ctx, candidate); err == nil && pkg != nil {
				return pkg, nil
			}
		}
	}
	return nil, fmt.Errorf("package not found: %s", provider)
}

// extractOAuthConfig extracts OAuth configuration from authConfig, supporting both old and new formats
func (s *service) extractOAuthConfig(authConfig map[string]interface{}) (authURL, clientID, scopes, clientSecret, tokenURL string) {
	// Try new format first: endpoints.auth, client.idEnv, params.scopes
	if endpoints, ok := authConfig["endpoints"].(map[string]interface{}); ok {
		authURL, _ = endpoints["auth"].(string)
	}
	if endpoints, ok := authConfig["endpoints"].(map[string]interface{}); ok {
		tokenURL, _ = endpoints["token"].(string)
	}

	// Get client Secret from environment variable reference
	if client, ok := authConfig["client"].(map[string]interface{}); ok {
		if secretEnv, ok := client["secretEnv"].(string); ok {
			// Look up the environment variable
			clientSecret = os.Getenv(secretEnv)
		}
	}

	// Get client ID from environment variable reference
	if client, ok := authConfig["client"].(map[string]interface{}); ok {
		if idEnv, ok := client["idEnv"].(string); ok {
			// Look up the environment variable
			clientID = os.Getenv(idEnv)
		}
	}

	// Get scopes from params.scopes (array) and join them
	if params, ok := authConfig["params"].(map[string]interface{}); ok {
		if scopesArr, ok := params["scopes"].([]interface{}); ok {
			scopeStrs := make([]string, 0, len(scopesArr))
			for _, scope := range scopesArr {
				if scopeStr, ok := scope.(string); ok {
					scopeStrs = append(scopeStrs, scopeStr)
				}
			}
			scopes = strings.Join(scopeStrs, " ")
		}
	}

	// Fall back to old format if new format fields are empty
	if authURL == "" {
		authURL, _ = authConfig["authorization_url"].(string)
	}
	if tokenURL == "" {
		tokenURL, _ = authConfig["token_url"].(string)
	}
	if clientID == "" {
		clientID, _ = authConfig["client_id"].(string)
	}
	if clientSecret == "" {
		clientSecret, _ = authConfig["client_secret"].(string)
	}
	if scopes == "" {
		scopes, _ = authConfig["scopes"].(string)
	}

	return authURL, clientID, scopes, clientSecret, tokenURL
}

// HandleOAuthCallback handles the OAuth callback from any provider. browserState is the value of the
// binding cookie set when the flow was initiated; it must equal state, so only the browser that
// started the flow can finish it. A callback without state (provider-initiated) is rejected.
func (s *service) HandleOAuthCallback(ctx context.Context, provider, code, state, browserState, accountsServer string) (string, error) {
	if strings.TrimSpace(code) == "" {
		return s.config.FrontendURL + "/oauth-status?error=missing_required_parameters", nil
	}
	if strings.TrimSpace(state) == "" {
		return s.config.FrontendURL + "/oauth-status?error=missing_state", nil
	}
	if subtle.ConstantTimeCompare([]byte(state), []byte(browserState)) != 1 {
		s.logger.WithFields(ctx, logrus.Fields{"provider": provider}).Warn("OAuth callback state does not match the initiating browser")
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}

	// Retrieve and validate state from Redis
	stateKey := fmt.Sprintf("integration:oauth:state:%s", state)
	stateJSON, err := s.redisClient.Get(ctx, stateKey)
	if err != nil || stateJSON == "" {
		s.logger.WithError(ctx, err).Error("OAuth state not found or expired")
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}

	// Delete state from Redis (one-time use)
	_ = s.redisClient.Del(ctx, stateKey)

	var oauthState OAuthState
	if err := json.Unmarshal([]byte(stateJSON), &oauthState); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to unmarshal OAuth state")
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}
	if !oauthProvidersMatch(oauthState.Provider, provider) {
		s.logger.WithFields(ctx, logrus.Fields{"provider": provider, "state_provider": oauthState.Provider}).Warn("OAuth callback provider does not match the initiated flow")
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}

	// Get the package to get OAuth config (allowing case-insensitive / slug fallback)
	pkg, err := s.lookupActionPackageForOAuthCallback(ctx, provider, &oauthState)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get package")
		return s.config.FrontendURL + "/oauth-status?error=provider_not_found", nil
	}

	// Get OAuth config from package authConfig
	if pkg.AuthConfig == nil {
		return s.config.FrontendURL + "/oauth-status?error=provider_not_configured", nil
	}

	authConfig, err := s.parseJSONConfig(pkg.AuthConfig)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse auth config")
		return s.config.FrontendURL + "/oauth-status?error=provider_not_configured", nil
	}

	// Extract OAuth configuration - support both old and new formats
	authURL, clientID, scopes, clientSecret, tokenURL := s.extractOAuthConfig(authConfig)

	if authURL == "" || scopes == "" || tokenURL == "" || clientID == "" || clientSecret == "" {
		return s.config.FrontendURL + "/oauth-status?error=provider_not_configured", nil
	}

	// Exchange code for tokens
	redirectURI := resolveOAuthRedirectURI(s.config.BackendURL, authConfig, pkg.PackageKey)
	multiDC := isMultiDataCenter(authConfig)
	if multiDC {
		// Zoho reports the user's data center in accounts-server; only allowlisted Zoho hosts are used.
		// Without it the code was issued by the configured host, so it is redeemed there.
		as, ok := zohodc.DefaultAccountsServer, false
		if u, err := url.Parse(tokenURL); err == nil {
			if host, valid := zohodc.AccountsServer(u.Scheme + "://" + u.Host); valid {
				as = host
			}
		}
		if strings.TrimSpace(accountsServer) != "" {
			if as, ok = zohodc.AccountsServer(accountsServer); !ok {
				s.logger.WithFields(ctx, logrus.Fields{"provider": provider}).Warn("OAuth callback accounts-server is not an allowed data center")
				return s.config.FrontendURL + "/oauth-status?error=invalid_accounts_server", nil
			}
		}
		accountsServer = as
		tokenURL, _ = zohodc.Rebase(tokenURL, as)
	}
	tokenResp, err := s.exchangeCodeForToken(ctx, tokenURL, clientID, clientSecret, code, redirectURI)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to exchange code for token")
		return s.config.FrontendURL + "/oauth-status?error=token_exchange_failed", nil
	}

	// Store credentials in Secrets Manager
	secretReference := clients.BuildSecretReference(oauthState.OrganizationID, oauthState.WorkspaceID, pkg.ID)
	creds := &clients.CrmCredentials{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		TokenType:    tokenResp.TokenType,
		ExpiresIn:    tokenResp.ExpiresIn,
		IssuedAt:     time.Now().Format(time.RFC3339),
		ClientId:     clientID,
		ClientSecret: clientSecret,
	}

	if err := clients.StoreCrmCredentials(ctx, s.secretsManagerClient, oauthState.OrganizationID, oauthState.WorkspaceID, pkg.ID, creds); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to store credentials in Secrets Manager")
		return s.config.FrontendURL + "/oauth-status?error=storage_failed", nil
	}

	// Calculate expiration time
	expiresAt := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	// Build AuthConfig — include GHL locationId when present
	authConfigData := models.JSONB{
		"auth_type":  "oauth2",
		"scopes":     []string{tokenResp.Scope},
		"expires_at": expiresAt.Format(time.RFC3339),
		"issued_at":  time.Now().Format(time.RFC3339),
	}
	if tokenResp.LocationID != "" {
		authConfigData["location_id"] = tokenResp.LocationID
	}
	if multiDC {
		authConfigData["accounts_server"] = accountsServer
		authConfigData["api_domain"] = resolveAPIDomain(tokenResp.APIDomain, accountsServer)
	}
	if oauthProvidersMatch(pkg.PackageKey, "hubspot") || strings.Contains(strings.ToLower(pkg.PackageKey), "hubspot") {
		portalID, err := FetchHubSpotPortalIDWithClient(ctx, HubSpotAPIBaseURL, tokenResp.AccessToken, s.getIntegrationHTTPClient())
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to fetch HubSpot portal_id during OAuth callback")
		} else if portalID != "" {
			authConfigData["portal_id"] = portalID
		}
	}

	// Create WorkspaceApiKey record
	apiKey := &models.WorkspaceApiKey{
		OrganizationID:          oauthState.OrganizationID,
		PackageID:               oauthState.PackageID,
		WorkspaceID:             &oauthState.WorkspaceID,
		KeyName:                 fmt.Sprintf("%s OAuth", pkg.DisplayName),
		Description:             stringPtr(fmt.Sprintf("Connected via OAuth on %s", time.Now().Format("2006-01-02"))),
		AccountType:             "custom",
		ExternalSecretReference: &secretReference,
		AuthConfig:              authConfigData,
		IsActive:                true,
		LastVerifiedAt:          timePtr(time.Now()),
		VerificationStatus:      models.VerificationStatusVerified,
		CreatedByUserId:         &oauthState.UserID,
	}

	if err := s.repo.CreateWorkspaceApiKey(ctx, apiKey); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create workspace API key")
		return s.config.FrontendURL + "/oauth-status?error=database_error", nil
	}

	// Redirect to success page
	return fmt.Sprintf("%s/oauth-status?success=%s", s.config.FrontendURL, provider), nil
}

// initiateComposioFlow initiates a Composio hosted connect link for a "type": "composio" ActionPackage.
func (s *service) initiateComposioFlow(
	ctx context.Context,
	workspaceID, orgID, userID string,
	pkg *models.ActionPackage,
	authConfig map[string]interface{},
) (*responses.OAuthInitiateResponse, error) {
	composioCfg, ok := s.composioConfigured(authConfig)
	if !ok {
		return nil, fmt.Errorf("%s integration is not configured", pkg.DisplayName)
	}

	state := uuid.Must(uuid.NewV7()).String()
	composioUserID := "ws_" + workspaceID
	callbackURL := fmt.Sprintf("%s/api/v1/integrations/composio/callback?state=%s",
		strings.TrimRight(s.config.BackendURL, "/"),
		url.QueryEscape(state),
	)

	if composioCfg.AuthConfigID == "" {
		// Composio's connect link API requires an auth config ID. Without one set in the
		// env (managed auth), use the project's Composio-managed auth config for the toolkit.
		managedID, err := s.composioClient.ManagedAuthConfigID(ctx, composioCfg.Toolkit)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to resolve Composio auth config")
			return nil, composioUpstreamError(pkg.DisplayName)
		}
		composioCfg.AuthConfigID = managedID
	}

	linkResp, err := s.composioClient.CreateConnectLink(ctx, composio.ConnectLinkRequest{
		AuthConfigID: composioCfg.AuthConfigID,
		Toolkit:      composioCfg.Toolkit,
		UserID:       composioUserID,
		CallbackURL:  callbackURL,
	})
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create Composio connect link")
		return nil, composioUpstreamError(pkg.DisplayName)
	}
	if linkResp == nil || strings.TrimSpace(linkResp.RedirectURL) == "" {
		return nil, fmt.Errorf("failed to initiate %s connection: empty redirect URL", pkg.DisplayName)
	}

	oauthState := &OAuthState{
		WorkspaceID:        workspaceID,
		OrganizationID:     orgID,
		UserID:             userID,
		PackageID:          pkg.ID,
		Provider:           pkg.PackageKey,
		ConnectedAccountID: strings.TrimSpace(linkResp.ConnectedAccountID),
		Toolkit:            composioCfg.Toolkit,
		CreatedAt:          time.Now(),
	}

	stateJSON, err := json.Marshal(oauthState)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal OAuth state: %w", err)
	}

	if err := s.redisClient.Set(ctx, fmt.Sprintf("integration:oauth:state:%s", state), string(stateJSON), OAuthStateTTL); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to store Composio OAuth state in Redis")
		return nil, fmt.Errorf("failed to store OAuth state: %w", err)
	}

	return &responses.OAuthInitiateResponse{
		AuthorizationURL: linkResp.RedirectURL,
		State:            state,
		Provider:         pkg.PackageKey,
	}, nil
}

// HandleComposioCallback verifies the browser state cookie, confirms tenant ownership of the
// Composio connected account (account.UserID == "ws_" + workspaceID), and persists WorkspaceApiKey.
func (s *service) HandleComposioCallback(ctx context.Context, state, connectedAccountID, status, browserState string) (string, error) {
	if strings.TrimSpace(state) == "" {
		return s.config.FrontendURL + "/oauth-status?error=missing_state", nil
	}
	stateKey := fmt.Sprintf("integration:oauth:state:%s", state)
	if subtle.ConstantTimeCompare([]byte(state), []byte(browserState)) != 1 {
		s.logger.WithFields(ctx, logrus.Fields{"provider": "composio"}).Warn("Composio callback state does not match the initiating browser")
		if s.redisClient != nil {
			if stateJSON, err := s.redisClient.Get(ctx, stateKey); err == nil && stateJSON != "" {
				var oauthState OAuthState
				if unmarshalErr := json.Unmarshal([]byte(stateJSON), &oauthState); unmarshalErr == nil &&
					(strings.TrimSpace(oauthState.ConnectedAccountID) != "" || strings.TrimSpace(oauthState.Toolkit) != "") {
					consumedJSON, delErr := s.redisClient.GetDel(ctx, stateKey)
					if delErr != nil {
						s.logger.WithError(ctx, delErr).Warn("Failed to delete Composio OAuth state on cookie mismatch")
					}
					if (delErr != nil || consumedJSON != "") && s.composioClient != nil {
						if acctID := strings.TrimSpace(oauthState.ConnectedAccountID); acctID != "" {
							if delAcctErr := s.composioClient.DeleteConnectedAccount(ctx, acctID); delAcctErr != nil {
								s.logger.WithError(ctx, delAcctErr).Warn("Failed to revoke Composio connected account on cookie mismatch")
							}
						}
					}
				}
			}
		}
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}

	stateJSON, err := s.redisClient.GetDel(ctx, stateKey)
	if err != nil || stateJSON == "" {
		s.logger.WithError(ctx, err).Error("Composio OAuth state not found or expired")
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}

	var oauthState OAuthState
	if err := json.Unmarshal([]byte(stateJSON), &oauthState); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to unmarshal Composio OAuth state")
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}

	if status != "" && (strings.EqualFold(status, "failed") || strings.EqualFold(status, "error")) {
		// Only the server-created account from the consumed state is trusted for cleanup
		s.deleteOrphanedComposioAccount(ctx, oauthState.ConnectedAccountID)
		return s.config.FrontendURL + "/oauth-status?error=composio_auth_failed", nil
	}

	connectedAccountID = strings.TrimSpace(connectedAccountID)
	if connectedAccountID == "" {
		connectedAccountID = strings.TrimSpace(oauthState.ConnectedAccountID)
	}
	if connectedAccountID == "" {
		return s.config.FrontendURL + "/oauth-status?error=missing_required_parameters", nil
	}
	if oauthState.ConnectedAccountID != "" && connectedAccountID != oauthState.ConnectedAccountID {
		s.logger.WithFields(ctx, logrus.Fields{
			"workspace_id": oauthState.WorkspaceID,
		}).Warn("Composio callback connected account ID does not match initiated link")
		return s.config.FrontendURL + "/oauth-status?error=invalid_state", nil
	}

	if s.composioClient == nil {
		return s.config.FrontendURL + "/oauth-status?error=provider_not_configured", nil
	}

	account, err := s.composioClient.GetConnectedAccount(ctx, connectedAccountID)
	if err != nil || account == nil {
		s.logger.WithError(ctx, err).Error("Failed to fetch Composio connected account")
		return s.config.FrontendURL + "/oauth-status?error=composio_verification_failed", nil
	}

	// Strict tenant isolation check: connected account MUST belong to this workspace.
	expectedUserID := "ws_" + oauthState.WorkspaceID
	if account.UserID != expectedUserID {
		s.logger.WithFields(ctx, logrus.Fields{
			"expected_user_id": expectedUserID,
			"actual_user_id":   account.UserID,
			"workspace_id":     oauthState.WorkspaceID,
		}).Warn("Composio callback connected account user_id mismatch")
		return s.config.FrontendURL + "/oauth-status?error=tenant_mismatch", nil
	}

	if !strings.EqualFold(account.Status, "ACTIVE") {
		s.logger.WithFields(ctx, logrus.Fields{
			"workspace_id": oauthState.WorkspaceID,
			"status":       account.Status,
		}).Warn("Composio connected account is not ACTIVE")
		s.deleteOrphanedComposioAccount(ctx, accountIDOrFallback(account.ID, connectedAccountID))
		return s.config.FrontendURL + "/oauth-status?error=connection_not_active", nil
	}

	pkg, err := s.repo.GetPackageByID(ctx, oauthState.PackageID)
	if err != nil || pkg == nil {
		s.logger.WithError(ctx, err).Error("Failed to get package for Composio callback")
		s.deleteOrphanedComposioAccount(ctx, accountIDOrFallback(account.ID, connectedAccountID))
		return s.config.FrontendURL + "/oauth-status?error=provider_not_found", nil
	}

	toolkit := ""
	if account.Toolkit != nil && strings.TrimSpace(account.Toolkit.Slug) != "" {
		toolkit = strings.TrimSpace(account.Toolkit.Slug)
	}
	if toolkit == "" {
		toolkit = strings.TrimSpace(oauthState.Toolkit)
	}
	if toolkit == "" && pkg.AuthConfig != nil {
		if cfg, parseErr := s.parseJSONConfig(pkg.AuthConfig); parseErr == nil && cfg != nil {
			if t, ok := cfg["toolkit"].(string); ok {
				toolkit = strings.TrimSpace(t)
			}
		}
	}
	if toolkit == "" {
		toolkit = pkg.PackageKey
	}

	accountID := strings.TrimSpace(account.ID)
	if accountID == "" {
		accountID = connectedAccountID
	}

	authConfigData := models.JSONB{
		"auth_type":                     "composio",
		"composio_connected_account_id": accountID,
		"composio_user_id":              expectedUserID,
		"toolkit":                       toolkit,
	}

	apiKey := &models.WorkspaceApiKey{
		OrganizationID:     oauthState.OrganizationID,
		PackageID:          oauthState.PackageID,
		WorkspaceID:        &oauthState.WorkspaceID,
		KeyName:            fmt.Sprintf("%s (Composio)", pkg.DisplayName),
		Description:        stringPtr(fmt.Sprintf("Connected via Composio on %s", time.Now().Format("2006-01-02"))),
		AccountType:        "custom",
		AuthConfig:         authConfigData,
		IsActive:           true,
		LastVerifiedAt:     timePtr(time.Now()),
		VerificationStatus: models.VerificationStatusVerified,
		CreatedByUserId:    &oauthState.UserID,
	}

	if err := s.repo.CreateWorkspaceApiKey(ctx, apiKey); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create Composio workspace API key")
		s.deleteOrphanedComposioAccount(ctx, accountID)
		return s.config.FrontendURL + "/oauth-status?error=database_error", nil
	}
	s.auditIntegration(ctx, models.EventTypeIntegrationConnected, oauthState.WorkspaceID, oauthState.OrganizationID, oauthState.UserID, apiKey.ID, pkg.PackageKey)

	return fmt.Sprintf("%s/oauth-status?success=%s", s.config.FrontendURL, url.QueryEscape(pkg.PackageKey)), nil
}

func accountIDOrFallback(id, fallback string) string {
	if id = strings.TrimSpace(id); id != "" {
		return id
	}
	return fallback
}

// deleteOrphanedComposioAccount best-effort removes a Composio connected account that was created
// for an OAuth flow that then failed, so it is not left behind unreferenced.
func (s *service) deleteOrphanedComposioAccount(ctx context.Context, accountID string) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || s.composioClient == nil {
		return
	}
	if err := s.composioClient.DeleteConnectedAccount(ctx, accountID); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to delete orphaned Composio connected account after callback failure")
	}
}

// TokenResponse represents the OAuth token response
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	// GHL-specific fields returned by GoHighLevel OAuth
	LocationID string `json:"locationId,omitempty"`
	// APIDomain is returned by Zoho and names the CRM API host for the user's data center.
	APIDomain string `json:"api_domain,omitempty"`
}

// isMultiDataCenter reports whether the package keeps one OAuth host per account data center (Zoho).
func isMultiDataCenter(authConfig map[string]interface{}) bool {
	v, _ := authConfig["multiDataCenter"].(bool)
	return v
}

// refreshTokenURL points a multi-data-center package's token URL at the accounts server stored at
// connect time; connections made before that was stored default to India. Other packages pass through.
func refreshTokenURL(tokenURL string, authConfig, stored map[string]interface{}) (string, bool) {
	if !isMultiDataCenter(authConfig) {
		return tokenURL, true
	}
	as, _ := stored["accounts_server"].(string)
	if as == "" {
		as = zohodc.DefaultAccountsServer
	}
	return zohodc.Rebase(tokenURL, as)
}

// connectionTestEndpoint points a multi-data-center package's test endpoint (seeded on India) at
// the API domain stored with the connection. Old connections and other packages pass through.
func connectionTestEndpoint(endpoint string, authConfig, stored map[string]interface{}) string {
	if !isMultiDataCenter(authConfig) {
		return endpoint
	}
	raw, _ := stored["api_domain"].(string)
	if d, ok := zohodc.APIDomain(raw); ok {
		return strings.Replace(endpoint, zohodc.DefaultAPIDomain, d, 1)
	}
	return endpoint
}

// resolveAPIDomain prefers the token reply's api_domain when it is an allowed Zoho host,
// otherwise the API domain that belongs to the accounts server.
func resolveAPIDomain(fromReply, accountsServer string) string {
	if d, ok := zohodc.APIDomain(fromReply); ok {
		return d
	}
	if d, ok := zohodc.APIDomainFor(accountsServer); ok {
		return d
	}
	return zohodc.DefaultAPIDomain
}

// exchangeCodeForToken exchanges an authorization code for tokens
func (s *service) exchangeCodeForToken(ctx context.Context, tokenURL, clientID, clientSecret, code, redirectURI string) (*TokenResponse, error) {
	data := url.Values{}
	data.Set("grant_type", "authorization_code")
	data.Set("client_id", clientID)
	data.Set("client_secret", clientSecret)
	data.Set("code", code)
	data.Set("redirect_uri", redirectURI)

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create token request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	client := s.getIntegrationHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("failed to read token response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token exchange failed with status %d: %s", resp.StatusCode, string(body))
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
	}

	return &tokenResp, nil
}

// ConnectWithAPIKey connects to any ActionPackage using API key authentication
func (s *service) ConnectWithAPIKey(ctx context.Context, workspaceID, orgID, userID string, req *requests.ConnectWithAPIKeyRequest) (*responses.IntegrationConnectionResponse, error) {
	// Get the package
	pkg, err := s.repo.GetPackageByID(ctx, req.PackageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get package")
		return nil, fmt.Errorf("package not found: %w", err)
	}

	checkAvailable := func(ctx context.Context) error {
		existing, err := s.repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, pkg.ID)
		if err != nil {
			return fmt.Errorf("failed to check existing connection: %w", err)
		}
		if existing != nil {
			return backenderr.NewConflictError(fmt.Sprintf("already connected to %s", pkg.DisplayName), nil)
		}
		return nil
	}
	if err := checkAvailable(ctx); err != nil {
		return nil, err
	}

	if err := s.checkIntegrationQuota(ctx, workspaceID); err != nil {
		return nil, err
	}

	// Validate the API key before storing
	apiKeyToStore, err := s.checkedAPIKey(ctx, pkg, req.Credentials)
	if err != nil {
		return nil, err
	}

	// Store credentials in Secrets Manager
	secretReference := clients.BuildSecretReference(orgID, workspaceID, pkg.ID)
	creds := &clients.CrmCredentials{
		APIKey: apiKeyToStore,
	}

	// Create WorkspaceApiKey record
	keyName := req.KeyName
	if keyName == "" {
		keyName = fmt.Sprintf("%s API Key", pkg.DisplayName)
	}

	authConfig := models.JSONB{"auth_type": "api_key"}

	apiKeyRecord := &models.WorkspaceApiKey{
		OrganizationID:          orgID,
		PackageID:               req.PackageID,
		WorkspaceID:             &workspaceID,
		KeyName:                 keyName,
		Description:             stringPtr(req.Description),
		AccountType:             "custom",
		ExternalSecretReference: &secretReference,
		AuthConfig:              authConfig,
		IsActive:                true,
		LastVerifiedAt:          timePtr(time.Now()),
		VerificationStatus:      models.VerificationStatusVerified,
		CreatedByUserId:         &userID,
	}

	// A competing request can finish during validation. Recheck before writing the shared secret.
	lockKey := "integration:" + strings.ToLower(workspaceID+":"+pkg.ID)
	err = s.repo.WithTableLock(ctx, lockKey, 0, 30*time.Second, nil, func(ctx context.Context) error {
		if err := checkAvailable(ctx); err != nil {
			return err
		}
		if err := clients.StoreCrmCredentials(ctx, s.secretsManagerClient, orgID, workspaceID, pkg.ID, creds); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to store credentials in Secrets Manager")
			return fmt.Errorf("failed to store credentials: %w", err)
		}

		if err := s.repo.CreateWorkspaceApiKey(ctx, apiKeyRecord); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to create workspace API key")
			return fmt.Errorf("failed to save connection: %w", err)
		}
		return nil
	})
	if errors.Is(err, data.ErrTableLockTimeout) {
		return nil, backenderr.NewConflictError("Connection already in progress", nil)
	}
	if err != nil {
		return nil, err
	}
	s.auditIntegration(ctx, models.EventTypeIntegrationConnected, workspaceID, orgID, userID, apiKeyRecord.ID, pkg.PackageKey)

	// Set the shared "richapi:verified:{workspaceID}" Redis flag so the workflow
	// service (and this service's own credit-reservation check) can read verification
	// status without a network call. The value is the verified WorkspaceApiKey's own ID
	// (not a literal "1") so callers can use it directly as the AccountID override to
	// route the real API call through the user's own RichAPI key. There is no proactive
	// revoke signal from RichAPI — this flag only changes on an explicit disconnect, or
	// implicitly by negative-caching a "not connected" result on first check (see
	// richapi_verification.go on the workflow side and the equivalent backend check).
	if pkg.PackageKey == "richapi" {
		if err := s.redisClient.Set(ctx, fmt.Sprintf("richapi:verified:%s", workspaceID), apiKeyRecord.ID, 0); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to set richapi verified redis flag")
		}
	}

	// Reload with package info
	apiKeyRecord.Package = pkg

	return responses.ToIntegrationConnectionResponse(apiKeyRecord), nil
}

// errKeyTestUnavailable means the package has no key test, so the key was not checked.
var errKeyTestUnavailable = errors.New("key test not available")

// errProviderRejectedKey marks a key the provider rejected (4xx other than 429, or a
// failed successPath). Its text must not match errors.Transform's 401 keywords.
var errProviderRejectedKey = errors.New("provider rejected API key")

var errRichAPIProbeQuota = errors.New("RichAPI probe quota exhausted")
var errRichAPIProbeRateLimit = errors.New("RichAPI probe rate limited")

// validateAPIKey validates an API key by making a test request to the provider.
// A package with no key test is not a rejection: saving the key still succeeds.
func (s *service) validateAPIKey(ctx context.Context, pkg *models.ActionPackage, credentials map[string]string) error {
	_, err := s.probeAPIKey(ctx, pkg, credentials)
	if errors.Is(err, errKeyTestUnavailable) {
		return nil
	}
	return err
}

// probeAPIKey calls the package testConfig endpoint with the credentials and returns the
// response body. A package with no test config returns errKeyTestUnavailable.
func (s *service) probeAPIKey(ctx context.Context, pkg *models.ActionPackage, credentials map[string]string) ([]byte, error) {
	// Get testConfig from package - handle both map and base64-encoded string
	testConfig, err := s.parseJSONConfig(pkg.TestConfig)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to parse testConfig, skipping validation")
		return nil, errKeyTestUnavailable
	}
	if len(testConfig) == 0 {
		// No test config available, skip validation
		s.logger.WithContext(ctx).Info("No testConfig available for package, skipping API key validation")
		return nil, errKeyTestUnavailable
	}

	// Extract test config fields
	endpoint, _ := testConfig["endpoint"].(string)
	method, _ := testConfig["method"].(string)
	if endpoint == "" {
		// No endpoint configured, skip validation
		return nil, nil
	}
	// Resolve placeholders in endpoint (supports both {{key}} and {key}) with URL escaping
	resolvedEndpoint := s.resolveURLPlaceholder(endpoint, credentials)
	authApplied := resolvedEndpoint != endpoint
	endpoint = resolvedEndpoint
	if method == "" {
		method = "GET"
	}

	// Build the request
	var reqBody io.Reader
	if bodyConfig, ok := testConfig["body"].(map[string]interface{}); ok && len(bodyConfig) > 0 {
		// Replace placeholders in body
		origBodyBytes, _ := json.Marshal(bodyConfig)
		bodyWithValues := s.replacePlaceholders(bodyConfig, credentials)
		bodyBytes, err := json.Marshal(bodyWithValues)
		if err != nil {
			return nil, fmt.Errorf("failed to build request body: %w", err)
		}
		if !bytes.Equal(origBodyBytes, bodyBytes) {
			authApplied = true
		}
		reqBody = strings.NewReader(string(bodyBytes))
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create validation request: %w", sanitizeHTTPError(err))
	}

	// Set headers from testConfig
	if headers, ok := testConfig["headers"].(map[string]interface{}); ok {
		for key, value := range headers {
			if strValue, ok := value.(string); ok {
				// Replace placeholders like {{api_key}} or {api_key} with actual values
				resolvedValue := s.resolvePlaceholder(strValue, credentials)
				if resolvedValue != strValue {
					authApplied = true
				}
				req.Header.Set(key, resolvedValue)
			}
		}
	}

	// Auto-inject credentials from pkg.AuthConfig when no explicit placeholder was present
	if !authApplied && pkg != nil && len(pkg.AuthConfig) > 0 {
		if authConfig, parseErr := s.parseJSONConfig(pkg.AuthConfig); parseErr == nil && len(authConfig) > 0 {
			applyAuthConfigAutoInject(req, authConfig, credentials)
		}
	}

	// Set default Content-Type if not specified
	if req.Header.Get("Content-Type") == "" && reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	// Make the validation request
	client := s.getIntegrationHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("validation request failed: %w", sanitizeHTTPError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	// Read response body for error messages
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	// The provider body never goes into the error: Transform matches words like
	// "unauthorized" in it and answers 401, which signs the user out.
	if resp.StatusCode >= 400 {
		s.logger.WithFields(ctx, logrus.Fields{"status": resp.StatusCode}).Warn("API key probe failed")
		s.logger.WithFields(ctx, logrus.Fields{"status": resp.StatusCode, "body": truncateForLog(body)}).Debug("API key probe failure body")
		if pkg.PackageKey == richAPIConnectPackageKey {
			switch resp.StatusCode {
			case http.StatusPaymentRequired:
				return nil, errRichAPIProbeQuota
			case http.StatusTooManyRequests:
				return nil, errRichAPIProbeRateLimit
			}
		}
		// 5xx and 429 are the provider's trouble, not a bad key.
		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			return nil, fmt.Errorf("validation failed: provider returned status %d", resp.StatusCode)
		}
		return nil, errProviderRejectedKey
	}

	if err := checkProbeSuccessPath(testConfig, body); err != nil {
		s.logger.WithFields(ctx, logrus.Fields{"status": resp.StatusCode}).Warn("API key probe successPath failed")
		s.logger.WithFields(ctx, logrus.Fields{"body": truncateForLog(body)}).Debug("API key probe successPath body")
		return nil, err
	}

	return body, nil
}

// parseJSONConfig parses a config which can be a map, JSON string, []byte, *[]uint8, or base64-encoded JSON string
func (s *service) parseJSONConfig(configRaw interface{}) (map[string]interface{}, error) {
	if configRaw == nil {
		return nil, nil
	}

	// If it's already a map, return it
	if configMap, ok := configRaw.(map[string]interface{}); ok {
		return configMap, nil
	}

	// Extract the actual value - handle pointer and interface wrapping
	var configStr string
	switch v := configRaw.(type) {
	case []byte:
		configStr = string(v)
	case *[]byte: // same as *[]uint8
		if v != nil {
			configStr = string(*v)
		}
	case string:
		configStr = v
	case *string:
		if v != nil {
			configStr = *v
		}
	case json.RawMessage:
		configStr = string(v)
	default:
		// Try to use reflection to handle *interface{} -> *[]uint8 case
		configStr = extractStringFromInterface(configRaw)
		if configStr == "" {
			return nil, fmt.Errorf("config is unsupported type: %T", configRaw)
		}
	}

	if strings.TrimSpace(configStr) == "" {
		return nil, nil
	}

	// Try to parse as JSON object first
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(configStr), &result); err == nil {
		return result, nil
	}

	// Handle potentially multiple levels of JSON string encoding
	currentStr := configStr
	for range 3 { // Try up to 3 levels of unwrapping
		var jsonStr string
		if err := json.Unmarshal([]byte(currentStr), &jsonStr); err == nil {
			// Successfully decoded a JSON string, try to parse as JSON object
			if err := json.Unmarshal([]byte(jsonStr), &result); err == nil {
				return result, nil
			}
			// Not a JSON object yet, continue unwrapping
			currentStr = jsonStr
		} else {
			break
		}
	}

	// Try base64 decode then JSON parse
	decoded, err := base64.StdEncoding.DecodeString(configStr)
	if err != nil {
		return nil, fmt.Errorf("failed to base64 decode config: %w", err)
	}

	if err := json.Unmarshal(decoded, &result); err != nil {
		return nil, fmt.Errorf("failed to parse decoded config as JSON: %w", err)
	}

	return result, nil
}

// extractStringFromInterface handles nested pointer/interface types using reflection
func extractStringFromInterface(v interface{}) string {
	if v == nil {
		return ""
	}

	// Try json.RawMessage which is []byte underneath
	if raw, ok := v.(json.RawMessage); ok {
		return string(raw)
	}

	// If it looks like byte array representation, try direct conversion
	if bytes, ok := v.([]uint8); ok {
		return string(bytes)
	}

	// Use reflection to handle pointer types and nested interfaces
	rv := reflect.ValueOf(v)

	// Dereference pointers until we get to the actual value
	for rv.Kind() == reflect.Ptr || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return ""
		}
		rv = rv.Elem()
	}

	// Now check if it's a byte slice
	if rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
		return string(rv.Bytes())
	}

	// If it's a string, return it
	if rv.Kind() == reflect.String {
		return rv.String()
	}

	// Last resort: use fmt.Sprintf
	str := fmt.Sprintf("%s", v)
	if str != "" && len(str) > 0 && str[0] == '{' {
		return str
	}

	return ""
}

// resolvePlaceholder replaces placeholders like {{api_key}} (double-brace) and {api_key} (legacy single-brace)
// with the actual value from credentials. Double-brace placeholders are replaced first so inner braces are not left behind.
func (s *service) resolvePlaceholder(template string, credentials map[string]string) string {
	result := template
	for key, value := range credentials {
		result = strings.ReplaceAll(result, "{{"+key+"}}", value)
		result = strings.ReplaceAll(result, "{"+key+"}", value)
	}
	return result
}

// resolveURLPlaceholder replaces placeholders like {{api_key}} and {api_key} in an endpoint URL with
// URL-escaped values so characters like &, #, and + do not corrupt query strings.
func (s *service) resolveURLPlaceholder(template string, credentials map[string]string) string {
	result := template
	for key, value := range credentials {
		doublePlaceholder := "{{" + key + "}}"
		singlePlaceholder := "{" + key + "}"
		if strings.Contains(result, doublePlaceholder) || strings.Contains(result, singlePlaceholder) {
			escaped := url.QueryEscape(value)
			result = strings.ReplaceAll(result, doublePlaceholder, escaped)
			result = strings.ReplaceAll(result, singlePlaceholder, escaped)
		}
	}
	return result
}

// applyAuthConfigAutoInject injects credentials into req according to pkg.AuthConfig
// (type + fields[0].name + placement, with legacy auth_type/location fallbacks) when
// testConfig did not explicitly template any credential placeholder.
func applyAuthConfigAutoInject(req *http.Request, authConfig map[string]interface{}, credentials map[string]string) bool {
	if req == nil || len(authConfig) == 0 || len(credentials) == 0 {
		return false
	}

	authType, _ := authConfig["type"].(string)
	authType = strings.TrimSpace(authType)
	if authType == "" {
		authType, _ = authConfig["auth_type"].(string)
		authType = strings.TrimSpace(authType)
	}

	switch authType {
	case "bearer_token":
		token := firstNonEmptyCred(credentials, "api_key", "access_token", "token", "api_token")
		if token == "" {
			return false
		}
		if !strings.HasPrefix(token, "Bearer ") {
			token = "Bearer " + token
		}
		req.Header.Set("Authorization", token)
		return true

	case "oauth2":
		token := firstNonEmptyCred(credentials, "access_token", "api_key", "token")
		if token == "" {
			return false
		}
		if !strings.HasPrefix(token, "Bearer ") {
			token = "Bearer " + token
		}
		req.Header.Set("Authorization", token)
		return true

	case "api_key":
		fields, ok := authConfig["fields"].([]interface{})
		if !ok || len(fields) == 0 {
			return false
		}
		fieldMap, ok := fields[0].(map[string]interface{})
		if !ok {
			return false
		}
		fieldName, _ := fieldMap["name"].(string)
		fieldName = strings.TrimSpace(fieldName)
		if fieldName == "" {
			return false
		}
		placement, _ := fieldMap["placement"].(string)
		placement = strings.TrimSpace(placement)
		if placement == "" {
			placement, _ = fieldMap["location"].(string)
			placement = strings.TrimSpace(placement)
		}
		val := firstNonEmptyCred(credentials, fieldName, "api_key", "api_token", "token", "access_token")
		if val == "" {
			return false
		}
		switch placement {
		case "query":
			q := req.URL.Query()
			q.Set(fieldName, val)
			req.URL.RawQuery = q.Encode()
		default:
			req.Header.Set(fieldName, val)
		}
		return true

	case "basic":
		username := credentials["username"]
		password := credentials["password"]
		if username == "" && password == "" {
			if key := firstNonEmptyCred(credentials, "api_key", "token"); key != "" {
				req.SetBasicAuth(key, "")
				return true
			}
			return false
		}
		req.SetBasicAuth(username, password)
		return true
	}

	return false
}

func firstNonEmptyCred(creds map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(creds[k]); v != "" {
			return v
		}
	}
	return ""
}

// replacePlaceholders recursively replaces placeholders in a map
func (s *service) replacePlaceholders(data map[string]interface{}, credentials map[string]string) map[string]interface{} {
	result := make(map[string]interface{})
	for key, value := range data {
		switch v := value.(type) {
		case string:
			result[key] = s.resolvePlaceholder(v, credentials)
		case map[string]interface{}:
			result[key] = s.replacePlaceholders(v, credentials)
		default:
			result[key] = value
		}
	}
	return result
}

// GetIntegrationConnections returns all connections for a workspace, optionally filtered by packageID
func (s *service) GetIntegrationConnections(ctx context.Context, workspaceID string, packageID string) (*responses.IntegrationConnectionListResponse, error) {
	connections, err := s.repo.GetWorkspaceIntegrationConnections(ctx, workspaceID, packageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get integration connections")
		return nil, fmt.Errorf("failed to get connections: %w", err)
	}

	connectionResponses := make([]responses.IntegrationConnectionResponse, 0, len(connections))
	for _, conn := range connections {
		connectionResponses = append(connectionResponses, *responses.ToIntegrationConnectionResponse(&conn))
	}

	return &responses.IntegrationConnectionListResponse{
		Data: connectionResponses,
		Pagination: responses.PaginationResponse{
			Total:      len(connectionResponses),
			Page:       1,
			Limit:      100,
			TotalPages: 1,
		},
	}, nil
}

func (s *service) checkIntegrationQuota(ctx context.Context, workspaceID string) error {
	if workspaceID == "" {
		return nil
	}
	ent, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil || ent == nil || ent.IsSelfHost() {
		return nil
	}
	if ent.MaxIntegrations == nil || *ent.MaxIntegrations <= 0 {
		return nil
	}
	connections, cErr := s.repo.GetWorkspaceIntegrationConnections(ctx, workspaceID, "")
	if cErr != nil {
		return fmt.Errorf("failed to check integration connections: %w", cErr)
	}
	if len(connections) >= *ent.MaxIntegrations {
		return backenderr.NewPlanLimitError(
			backenderr.CodeLimitIntegrations,
			fmt.Sprintf("you have reached your connected integrations limit (%d/%d). Please disconnect an integration or upgrade your plan.", len(connections), *ent.MaxIntegrations),
			int64(*ent.MaxIntegrations),
			int64(len(connections)),
		)
	}
	return nil
}

// lemlistPackageID is the Lemlist package. Lemlist wants Basic auth.
const lemlistPackageID = "019d9ad4-3eb0-78eb-9081-afa792bea305"

// gongPackageID is the Gong package. Gong wants Basic auth (base64(access_key:access_key_secret)).
const gongPackageID = "019e0019-0000-7000-8000-000000000002"

// storedAPIKey pulls the key out of credentials and returns the form kept in Secrets
// Manager. Lemlist and Gong want Basic auth, so their keys are stored encoded with the
// "Basic " prefix so workflow execution injects a complete Authorization header.
func storedAPIKey(pkg *models.ActionPackage, credentials map[string]string) (string, error) {
	apiKey := credentials["api_key"]
	if apiKey == "" {
		apiKey = credentials["api_token"]
	}
	if apiKey == "" {
		return "", fmt.Errorf("API key is required")
	}
	if strings.EqualFold(strings.TrimSpace(pkg.ID), lemlistPackageID) {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+apiKey)), nil
	}
	if strings.EqualFold(strings.TrimSpace(pkg.ID), gongPackageID) {
		trimmed := strings.TrimSpace(apiKey)
		if len(trimmed) >= 6 && strings.EqualFold(trimmed[:6], "basic ") {
			return "Basic " + trimmed[6:], nil
		}
		if strings.Contains(trimmed, ":") {
			return "Basic " + base64.StdEncoding.EncodeToString([]byte(trimmed)), nil
		}
		return "Basic " + trimmed, nil
	}
	return apiKey, nil
}

// checkedAPIKey validates the key with the provider and returns the stored form.
func (s *service) checkedAPIKey(ctx context.Context, pkg *models.ActionPackage, credentials map[string]string) (string, error) {
	stored, err := storedAPIKey(pkg, credentials)
	if err != nil {
		return "", err
	}
	validationCreds := credentials
	if stored != credentials["api_key"] && stored != credentials["api_token"] {
		validationCreds = make(map[string]string, len(credentials)+1)
		for k, v := range credentials {
			validationCreds[k] = v
		}
		validationCreds["api_key"] = stored
	}
	if err := s.validateAPIKey(ctx, pkg, validationCreds); err != nil {
		s.logger.WithError(ctx, err).Error("API key validation failed")
		// 422, not 401: the web client signs the user out on 401.
		if errors.Is(err, errProviderRejectedKey) {
			return "", backenderr.NewDomainError(backenderr.CodeInvalidAPIKey, "The API key was rejected by the provider. Check the key and try again.", http.StatusUnprocessableEntity, nil)
		}
		return "", fmt.Errorf("invalid API key: %w", err)
	}
	return stored, nil
}

// ReplaceAPIKey swaps the key behind an existing API-key connection. The connection
// keeps its id, so columns and schedules that point at it keep working.
func (s *service) ReplaceAPIKey(ctx context.Context, workspaceID, connectionID string, credentials map[string]string) (*responses.IntegrationConnectionResponse, error) {
	conn, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connectionID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("connection not found: %w", err)
	}
	if conn.AuthConfig["auth_type"] != "api_key" {
		return nil, fmt.Errorf("only API key connections can be replaced")
	}
	pkg, err := s.repo.GetPackageByID(ctx, conn.PackageID)
	if err != nil {
		return nil, fmt.Errorf("package not found: %w", err)
	}
	stored, err := s.checkedAPIKey(ctx, pkg, credentials)
	if err != nil {
		return nil, err
	}
	if err := clients.StoreCrmCredentials(ctx, s.secretsManagerClient, conn.OrganizationID, workspaceID, pkg.ID, &clients.CrmCredentials{APIKey: stored}); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to store credentials in Secrets Manager")
		return nil, fmt.Errorf("failed to store credentials: %w", err)
	}
	now := time.Now()
	if err := s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
		"lastVerifiedAt":     now,
		"verificationStatus": models.VerificationStatusVerified,
		"isActive":           true,
	}); err != nil {
		return nil, fmt.Errorf("failed to update connection: %w", err)
	}
	conn.LastVerifiedAt = &now
	conn.VerificationStatus = models.VerificationStatusVerified
	conn.IsActive = true
	conn.Package = pkg
	s.auditIntegration(ctx, models.EventTypeIntegrationUpdated, workspaceID, conn.OrganizationID, "", connectionID, pkg.PackageKey)
	return responses.ToIntegrationConnectionResponse(conn), nil
}

// DisconnectIntegration disconnects an integration and removes credentials from SSM
func (s *service) DisconnectIntegration(ctx context.Context, workspaceID, connectionID string) error {
	// Get the connection
	apiKey, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connectionID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get integration connection")
		return fmt.Errorf("connection not found: %w", err)
	}

	// Revoke Composio connected account or delete credentials from Secrets Manager
	if authType, _ := apiKey.AuthConfig["auth_type"].(string); authType == "composio" {
		connectedAccountID, _ := apiKey.AuthConfig["composio_connected_account_id"].(string)
		if s.composioClient == nil {
			// Without COMPOSIO_API_KEY the remote revoke cannot run; still let the user remove the local record
			s.logger.WithContext(ctx).Warn("Composio is not configured: removing local connection without revoking the remote connected account")
		} else if strings.TrimSpace(connectedAccountID) != "" {
			if err := s.composioClient.DeleteConnectedAccount(ctx, strings.TrimSpace(connectedAccountID)); err != nil {
				var apiErr *composio.APIError
				if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
					s.logger.WithError(ctx, err).Error("Failed to delete Composio connected account")
					return fmt.Errorf("failed to revoke Composio connection: %w", err)
				}
				s.logger.WithError(ctx, err).Info("Composio connected account already deleted upstream (404); proceeding with local disconnect")
			}
		}
	} else {
		if err := clients.DeleteCrmCredentials(ctx, s.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to delete credentials from Secrets Manager")
			// Don't fail the operation if delete fails
		}
	}

	// Delete the database record
	if err := s.repo.DeleteWorkspaceApiKey(ctx, connectionID); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to delete integration connection")
		return fmt.Errorf("failed to disconnect: %w", err)
	}
	packageKey := ""
	if apiKey.Package != nil {
		packageKey = apiKey.Package.PackageKey
	}
	s.auditIntegration(ctx, models.EventTypeIntegrationDeleted, workspaceID, apiKey.OrganizationID, "", connectionID, packageKey)

	// Explicitly mark the shared "richapi:verified:{workspaceID}" Redis flag as
	// disconnected so the workflow/backend credit checks stop routing calls through
	// (or discounting for) a key that no longer exists, without waiting for a DB
	// re-check (the flag has no TTL, so it would otherwise stay stale forever).
	if apiKey.Package != nil && apiKey.Package.PackageKey == "richapi" {
		if err := s.redisClient.Set(ctx, fmt.Sprintf("richapi:verified:%s", workspaceID), "false", 0); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to set richapi verified redis flag to false on disconnect")
		}
	}

	return nil
}

// RefreshIntegrationToken refreshes an OAuth token for an integration connection
func (s *service) RefreshIntegrationToken(ctx context.Context, workspaceID, connectionID string) (*responses.IntegrationConnectionResponse, error) {
	// Get the connection
	apiKey, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connectionID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get integration connection")
		return nil, fmt.Errorf("connection not found: %w", err)
	}

	// Check if it's an OAuth connection
	authType, _ := apiKey.AuthConfig["auth_type"].(string)
	if authType != "oauth2" {
		return nil, fmt.Errorf("connection is not OAuth-based")
	}

	// Get current credentials from Secrets Manager
	if apiKey.ExternalSecretReference == nil || *apiKey.ExternalSecretReference == "" {
		return nil, fmt.Errorf("no credentials stored for this connection")
	}

	creds, err := clients.GetCrmCredentials(ctx, s.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get credentials from Secrets Manager")
		return nil, fmt.Errorf("failed to get credentials: %w", err)
	}

	if creds.RefreshToken == "" {
		return nil, fmt.Errorf("no refresh token available")
	}

	// Get package OAuth config
	pkg := apiKey.Package
	if pkg == nil {
		pkg, err = s.repo.GetPackageByID(ctx, apiKey.PackageID)
		if err != nil {
			return nil, fmt.Errorf("failed to get package: %w", err)
		}
	}

	authConfig, err := s.parseJSONConfig(pkg.AuthConfig)
	if err != nil {
		return nil, fmt.Errorf("OAuth not configured for this provider")
	}
	tokenURL, clientID, clientSecret, ok := resolveOAuthRefreshConfig(authConfig)
	if !ok {
		return nil, fmt.Errorf("OAuth not configured for this provider")
	}
	if tokenURL, ok = refreshTokenURL(tokenURL, authConfig, apiKey.AuthConfig); !ok {
		return nil, fmt.Errorf("stored accounts server is not an allowed data center")
	}

	// Refresh the token
	tokenResp, err := s.refreshAccessToken(ctx, tokenURL, clientID, clientSecret, creds.RefreshToken)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to refresh token")

		// Update status to expired
		_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
			"verificationStatus": models.VerificationStatusExpired,
		})

		return nil, fmt.Errorf("failed to refresh token: %w", err)
	}

	// Update credentials in Secrets Manager or SSM
	creds.AccessToken = tokenResp.AccessToken
	if tokenResp.RefreshToken != "" {
		creds.RefreshToken = tokenResp.RefreshToken
	}
	creds.ExpiresIn = tokenResp.ExpiresIn
	creds.IssuedAt = time.Now().Format(time.RFC3339)

	if err := clients.StoreCrmCredentials(ctx, s.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID, creds); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update credentials in Secrets Manager")
		return nil, fmt.Errorf("failed to store refreshed credentials: %w", err)
	}

	// Update expiration in database
	expiresAt := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
	now := time.Now()

	updatedAuthConfig := apiKey.AuthConfig
	updatedAuthConfig["expires_at"] = expiresAt.Format(time.RFC3339)
	updatedAuthConfig["issued_at"] = now.Format(time.RFC3339)

	if err := s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
		"authConfig":         updatedAuthConfig,
		"lastVerifiedAt":     now,
		"verificationStatus": models.VerificationStatusVerified,
	}); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update API key record")
		return nil, fmt.Errorf("failed to update connection: %w", err)
	}

	// Reload the connection
	apiKey, _ = s.repo.GetWorkspaceApiKeyByID(ctx, connectionID)
	return responses.ToIntegrationConnectionResponse(apiKey), nil
}

var (
	oauthClientEnvVarPattern     = regexp.MustCompile(`^[A-Z0-9_]+_(CLIENT_ID|CLIENT_SECRET)$`)
	unresolvedPlaceholderPattern = regexp.MustCompile(`\{[^{}]+\}`)
)

func isAllowedOAuthTokenURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return true
	case "http":
		host := strings.ToLower(u.Hostname())
		return host == "127.0.0.1" || host == "localhost" || host == "::1"
	default:
		return false
	}
}

func readAllowedOAuthEnv(envName string) string {
	trimmed := strings.TrimSpace(envName)
	if !oauthClientEnvVarPattern.MatchString(trimmed) {
		return ""
	}
	return os.Getenv(trimmed)
}

// resolveOAuthRefreshConfig extracts the OAuth token refresh URL and client credentials
// from package authConfig. It supports both top-level and nested authConfig["oauth2"]
// schemas (endpoints.token, client.idEnv -> os.Getenv, client.secretEnv -> os.Getenv)
// and falls back to legacy flat keys (token_url, client_id, client_secret).
// Env var names must match ^[A-Z0-9_]+_(CLIENT_ID|CLIENT_SECRET)$ and tokenURL must
// use https:// (or http://127.0.0.1 / http://localhost for local/test servers).
func resolveOAuthRefreshConfig(authConfig map[string]interface{}) (tokenURL, clientID, clientSecret string, ok bool) {
	if authConfig == nil {
		return "", "", "", false
	}

	extractNested := func(cfg map[string]interface{}) {
		if cfg == nil {
			return
		}
		if tokenURL == "" {
			if endpoints, exists := cfg["endpoints"].(map[string]interface{}); exists {
				tokenURL, _ = endpoints["token"].(string)
			}
		}
		if client, exists := cfg["client"].(map[string]interface{}); exists {
			if clientID == "" {
				if idEnv, exists := client["idEnv"].(string); exists {
					clientID = readAllowedOAuthEnv(idEnv)
				}
			}
			if clientSecret == "" {
				if secretEnv, exists := client["secretEnv"].(string); exists {
					clientSecret = readAllowedOAuthEnv(secretEnv)
				}
			}
		}
	}

	extractNested(authConfig)
	if oauth2Cfg, exists := authConfig["oauth2"].(map[string]interface{}); exists {
		extractNested(oauth2Cfg)
	}

	// Fallback to legacy flat keys
	if tokenURL == "" {
		tokenURL, _ = authConfig["token_url"].(string)
	}
	if clientID == "" {
		clientID, _ = authConfig["client_id"].(string)
	}
	if clientSecret == "" {
		clientSecret, _ = authConfig["client_secret"].(string)
	}

	tokenURL = strings.TrimSpace(tokenURL)
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)

	if tokenURL == "" || clientID == "" || clientSecret == "" || !isAllowedOAuthTokenURL(tokenURL) {
		return "", "", "", false
	}
	return tokenURL, clientID, clientSecret, true
}

// refreshAccessToken refreshes an OAuth access token
func (s *service) refreshAccessToken(ctx context.Context, tokenURL, clientID, clientSecret, refreshToken string) (*TokenResponse, error) {
	data := url.Values{}
	data.Set("grant_type", "refresh_token")
	data.Set("client_id", clientID)
	data.Set("client_secret", clientSecret)
	data.Set("refresh_token", refreshToken)

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create refresh request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	client := s.getIntegrationHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("refresh request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("failed to read refresh response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token refresh failed with status %d: %s", resp.StatusCode, string(body))
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse refresh response: %w", err)
	}

	return &tokenResp, nil
}

// TestIntegrationConnection tests if an integration connection is valid
func (s *service) TestIntegrationConnection(ctx context.Context, workspaceID, connectionID string) (*responses.TestConnectionResponse, error) {
	// Get the connection
	apiKey, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connectionID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get integration connection")
		return nil, fmt.Errorf("connection not found: %w", err)
	}

	if authType, _ := apiKey.AuthConfig["auth_type"].(string); authType == "composio" {
		return s.testComposioConnection(ctx, workspaceID, connectionID, apiKey)
	}

	// Get credentials from Secrets Manager or SSM
	if apiKey.ExternalSecretReference == nil || *apiKey.ExternalSecretReference == "" {
		return &responses.TestConnectionResponse{
			Success: false,
			Message: "No credentials stored for this connection",
		}, nil
	}

	creds, err := clients.GetCrmCredentials(ctx, s.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get credentials from Secrets Manager")
		return &responses.TestConnectionResponse{
			Success: false,
			Message: "Failed to retrieve credentials",
		}, nil
	}

	// Get package for test endpoint config
	pkg := apiKey.Package
	if pkg == nil {
		pkg, err = s.repo.GetPackageByID(ctx, apiKey.PackageID)
		if err != nil {
			return &responses.TestConnectionResponse{
				Success: false,
				Message: "Failed to get provider configuration",
			}, nil
		}
	}

	// Get test endpoint from package TestConfig (primary), falling back to legacy AuthConfig["test_endpoint"].
	// Fail closed if TestConfig is non-empty but malformed or missing an "endpoint" key.
	var testEndpoint string
	testConfig, parseErr := s.parseJSONConfig(pkg.TestConfig)
	if parseErr != nil {
		s.logger.WithError(ctx, parseErr).Warn("Malformed package testConfig; failing closed")
		return &responses.TestConnectionResponse{
			Success: false,
			Message: "Invalid test endpoint configuration",
		}, nil
	}
	if len(testConfig) > 0 {
		testEndpoint, _ = testConfig["endpoint"].(string)
		testEndpoint = strings.TrimSpace(testEndpoint)
		if testEndpoint == "" {
			s.logger.WithContext(ctx).Warn("Package testConfig is non-empty but missing endpoint; failing closed")
			return &responses.TestConnectionResponse{
				Success: false,
				Message: "Invalid test endpoint configuration",
			}, nil
		}
	}
	if testEndpoint == "" {
		if authConfigMap, err := s.parseJSONConfig(pkg.AuthConfig); err == nil && len(authConfigMap) > 0 {
			testEndpoint, _ = authConfigMap["test_endpoint"].(string)
			testEndpoint = strings.TrimSpace(testEndpoint)
		}
	}

	if testEndpoint == "" {
		// No test endpoint configured, assume connection is valid
		now := time.Now()
		_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
			"lastVerifiedAt":     now,
			"verificationStatus": models.VerificationStatusVerified,
		})

		return &responses.TestConnectionResponse{
			Success: true,
			Message: "Connection verified (no test endpoint configured)",
		}, nil
	}

	// Make test request
	var authConfigMap map[string]interface{}
	if len(pkg.AuthConfig) > 0 {
		authConfigMap, _ = s.parseJSONConfig(pkg.AuthConfig)
	}
	testEndpoint = connectionTestEndpoint(testEndpoint, authConfigMap, apiKey.AuthConfig)
	if err := s.testIntegrationEndpointWithAuthConfig(ctx, testEndpoint, testConfig, authConfigMap, creds); err != nil {
		s.recordKeyTest(ctx, connectionID, false)

		// Send integration disconnected email (frequency-capped via Redis, 1 per 3 days)
		providerName := apiKey.PackageID
		if apiKey.Package != nil {
			providerName = apiKey.Package.DisplayName
		}
		if s.redisClient != nil {
			go func() {
				bgCtx := context.Background()
				cacheKey := fmt.Sprintf("email:integration_disconnected:%s:%s", workspaceID, connectionID)
				count, _ := s.redisClient.Exists(bgCtx, cacheKey)
				if count == 0 {
					if emailErr := s.SendIntegrationDisconnectedEmail(bgCtx, workspaceID, providerName, nil, ""); emailErr != nil {
						s.logger.WithError(bgCtx, emailErr).Warn("Failed to send integration disconnected email")
					} else {
						_ = s.redisClient.Set(bgCtx, cacheKey, "1", 3*24*time.Hour)
					}
				}
			}()
		}

		s.logger.WithError(ctx, err).Warn("Integration connection test failed")
		message := "Connection test failed: unable to reach provider endpoint"
		var statusErr *integrationTestStatusError
		if errors.As(err, &statusErr) {
			// The provider answered, so the problem is the credentials or access, not reachability.
			message = fmt.Sprintf("Connection test failed: provider returned status %d", statusErr.StatusCode)
		}
		return &responses.TestConnectionResponse{
			Success: false,
			Message: message,
		}, nil
	}

	s.recordKeyTest(ctx, connectionID, true)

	return &responses.TestConnectionResponse{
		Success: true,
		Message: "Connection is valid",
	}, nil
}

// testComposioConnection verifies a Composio-backed WorkspaceApiKey via GetConnectedAccount.
func (s *service) testComposioConnection(ctx context.Context, workspaceID, connectionID string, apiKey *models.WorkspaceApiKey) (*responses.TestConnectionResponse, error) {
	if s.composioClient == nil {
		_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
			"verificationStatus": models.VerificationStatusError,
		})
		return &responses.TestConnectionResponse{
			Success: false,
			Message: "Composio is not configured",
		}, nil
	}

	connectedAccountID, _ := apiKey.AuthConfig["composio_connected_account_id"].(string)
	connectedAccountID = strings.TrimSpace(connectedAccountID)
	if connectedAccountID == "" {
		_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
			"verificationStatus": models.VerificationStatusError,
		})
		return &responses.TestConnectionResponse{
			Success: false,
			Message: "Missing Composio connected account ID",
		}, nil
	}

	account, err := s.composioClient.GetConnectedAccount(ctx, connectedAccountID)
	if err != nil || account == nil {
		s.logger.WithError(ctx, err).Warn("Composio connection test failed")
		_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
			"verificationStatus": models.VerificationStatusError,
		})
		return &responses.TestConnectionResponse{
			Success: false,
			Message: "Connection test failed: unable to verify Composio account",
		}, nil
	}

	expectedUserID := "ws_" + workspaceID
	if account.UserID != expectedUserID {
		_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
			"verificationStatus": models.VerificationStatusError,
		})
		return &responses.TestConnectionResponse{
			Success: false,
			Message: "Connection test failed: account workspace mismatch",
		}, nil
	}

	if strings.EqualFold(account.Status, "ACTIVE") {
		now := time.Now()
		_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
			"lastVerifiedAt":     now,
			"verificationStatus": models.VerificationStatusVerified,
		})
		return &responses.TestConnectionResponse{
			Success:   true,
			Message:   "Connection is valid",
			AccountID: account.ID,
		}, nil
	}

	_ = s.repo.UpdateWorkspaceApiKey(ctx, connectionID, map[string]interface{}{
		"verificationStatus": models.VerificationStatusError,
	})
	return &responses.TestConnectionResponse{
		Success:   false,
		Message:   fmt.Sprintf("Connection is not active (status: %s)", account.Status),
		AccountID: account.ID,
	}, nil
}

func buildCredentialPlaceholders(creds *clients.CrmCredentials) map[string]string {
	m := map[string]string{}
	if creds == nil {
		return m
	}
	if creds.APIKey != "" {
		m["api_key"] = creds.APIKey
		m["apiKey"] = creds.APIKey
		m["token"] = creds.APIKey
		m["Authorization"] = creds.APIKey
	}
	if creds.APIToken != "" {
		m["api_token"] = creds.APIToken
		if m["token"] == "" {
			m["token"] = creds.APIToken
		}
		if m["api_key"] == "" {
			m["api_key"] = creds.APIToken
		}
	}
	if creds.AccessToken != "" {
		m["access_token"] = creds.AccessToken
		m["token"] = creds.AccessToken
		if m["api_key"] == "" {
			m["api_key"] = creds.AccessToken
		}
		if m["apiKey"] == "" {
			m["apiKey"] = creds.AccessToken
		}
		if m["Authorization"] == "" {
			m["Authorization"] = "Bearer " + creds.AccessToken
		}
	}
	return m
}

// testIntegrationEndpointWithConfig executes the provider test probe using optional
// testConfig method, headers, and body templates, falling back to default Bearer/token
// auth when testConfig does not inject credentials itself.
func (s *service) testIntegrationEndpointWithConfig(ctx context.Context, endpoint string, testConfig map[string]interface{}, creds *clients.CrmCredentials) error {
	return s.testIntegrationEndpointWithAuthConfig(ctx, endpoint, testConfig, nil, creds)
}

func (s *service) testIntegrationEndpointWithAuthConfig(ctx context.Context, endpoint string, testConfig map[string]interface{}, authConfig map[string]interface{}, creds *clients.CrmCredentials) error {
	credMap := buildCredentialPlaceholders(creds)
	resolvedEndpoint := s.resolveURLPlaceholder(endpoint, credMap)
	authApplied := resolvedEndpoint != endpoint

	method := http.MethodGet
	if testConfig != nil {
		if m, ok := testConfig["method"].(string); ok && strings.TrimSpace(m) != "" {
			method = strings.ToUpper(strings.TrimSpace(m))
		}
	}

	var reqBody io.Reader
	if testConfig != nil {
		if bodyConfig, ok := testConfig["body"].(map[string]interface{}); ok && len(bodyConfig) > 0 {
			origBodyBytes, _ := json.Marshal(bodyConfig)
			bodyWithValues := s.replacePlaceholders(bodyConfig, credMap)
			bodyBytes, err := json.Marshal(bodyWithValues)
			if err != nil {
				return fmt.Errorf("failed to build test request body: %w", err)
			}
			if !bytes.Equal(origBodyBytes, bodyBytes) {
				authApplied = true
			}
			reqBody = strings.NewReader(string(bodyBytes))
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, resolvedEndpoint, reqBody)
	if err != nil {
		return fmt.Errorf("failed to create test request: %w", sanitizeHTTPError(err))
	}

	// Apply headers from testConfig if present
	if testConfig != nil {
		if headers, ok := testConfig["headers"].(map[string]interface{}); ok {
			for key, value := range headers {
				if strValue, ok := value.(string); ok {
					resolvedValue := s.resolvePlaceholder(strValue, credMap)
					// Some seeds name the placeholder after the header itself (x-api-token: "{x-api-token}" or "{{x-api-token}}").
					// It stands for the stored key; sending it unfilled would fail a valid connection.
					trimmed := strings.TrimSpace(strValue)
					if (strings.EqualFold(trimmed, "{"+key+"}") || strings.EqualFold(trimmed, "{{"+key+"}}")) && credMap["api_key"] != "" {
						resolvedValue = credMap["api_key"]
					}
					if strings.EqualFold(key, "Authorization") && unresolvedPlaceholderPattern.MatchString(resolvedValue) {
						return fmt.Errorf("unresolved credential placeholder in Authorization header")
					}
					req.Header.Set(key, resolvedValue)
					if resolvedValue != strValue {
						authApplied = true
					}
				}
			}
		}
	}

	if reqBody != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	// Auto-inject from pkg.AuthConfig first when no explicit placeholder was present
	if !authApplied && len(authConfig) > 0 {
		authApplied = applyAuthConfigAutoInject(req, authConfig, credMap)
	}

	// Default authorization header/query param when testConfig and authConfig didn't inject credentials
	if !authApplied && creds != nil {
		if creds.AccessToken != "" {
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", creds.AccessToken))
		} else if creds.APIKey != "" {
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", creds.APIKey))
		} else if creds.APIToken != "" {
			q := req.URL.Query()
			q.Set("api_token", creds.APIToken)
			req.URL.RawQuery = q.Encode()
		}
	}

	client := s.getIntegrationHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("test request failed: %w", sanitizeHTTPError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return &integrationTestStatusError{StatusCode: resp.StatusCode, Body: string(body)}
	}

	if testConfig != nil {
		if successPath, _ := testConfig["successPath"].(string); strings.TrimSpace(successPath) != "" {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			if err := checkProbeSuccessPath(testConfig, body); err != nil {
				return &integrationTestStatusError{StatusCode: resp.StatusCode, Body: string(body)}
			}
		}
	}

	return nil
}

func truncateForLog(b []byte) string {
	if len(b) > 300 {
		return string(b[:300]) + "..."
	}
	return string(b)
}

// checkProbeSuccessPath validates an optional boolean field in a 2xx JSON probe response
// when testConfig["successPath"] is set (e.g. "ok" for Slack Web API endpoints that return
// HTTP 200 with {"ok": false, "error": "invalid_auth"}).
func checkProbeSuccessPath(testConfig map[string]interface{}, body []byte) error {
	if testConfig == nil {
		return nil
	}
	successPath, _ := testConfig["successPath"].(string)
	successPath = strings.TrimSpace(successPath)
	if successPath == "" {
		return nil
	}
	var doc interface{}
	if err := json.Unmarshal(body, &doc); err != nil {
		// A non-JSON 2xx (maintenance page, proxy) says nothing about the key; do not mark it rejected.
		return fmt.Errorf("validation failed: expected JSON for successPath %q", successPath)
	}
	current := doc
	for _, seg := range strings.Split(successPath, ".") {
		m, ok := current.(map[string]interface{})
		if !ok {
			return fmt.Errorf("%w: response missing successPath %q", errProviderRejectedKey, successPath)
		}
		next, exists := m[seg]
		if !exists {
			return fmt.Errorf("%w: response missing successPath %q", errProviderRejectedKey, successPath)
		}
		current = next
	}
	okVal, isBool := current.(bool)
	if !isBool || !okVal {
		return fmt.Errorf("%w: %s is not true", errProviderRejectedKey, successPath)
	}
	return nil
}

// integrationTestStatusError reports a test request that reached the provider but got
// an error status, so callers can tell rejected credentials from unreachable endpoints.
type integrationTestStatusError struct {
	StatusCode int
	Body       string
}

func (e *integrationTestStatusError) Error() string {
	return fmt.Sprintf("test failed with status %d: %s", e.StatusCode, e.Body)
}

// GetIntegrationCredentials retrieves credentials for a workspace and package
func (s *service) GetIntegrationCredentials(ctx context.Context, workspaceID, packageID string) (*clients.CrmCredentials, error) {
	// Get the connection
	apiKey, err := s.repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, packageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if apiKey == nil {
		return nil, fmt.Errorf("no connection found")
	}

	// Get credentials from Secrets Manager
	if apiKey.ExternalSecretReference == nil || *apiKey.ExternalSecretReference == "" {
		return nil, fmt.Errorf("no credentials stored")
	}

	creds, err := clients.GetCrmCredentials(ctx, s.secretsManagerClient, apiKey.OrganizationID, workspaceID, packageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get credentials from Secrets Manager: %w", err)
	}

	return creds, nil
}

// HubSpotAPIBaseURL is the default base URL for HubSpot API requests; overridable in tests.
var HubSpotAPIBaseURL = "https://api.hubapi.com"

// FetchHubSpotPortalID calls GET {HubSpotAPIBaseURL}/oauth/v1/access-tokens/{token}
// and returns the HubSpot portal (hub) ID as a string.
func FetchHubSpotPortalID(ctx context.Context, accessToken string) (string, error) {
	return FetchHubSpotPortalIDWithClient(ctx, HubSpotAPIBaseURL, accessToken, nil)
}

// FetchHubSpotPortalIDWithClient calls GET {baseURL}/oauth/v1/access-tokens/{token}
// using an explicit base URL and HTTP client.
func FetchHubSpotPortalIDWithClient(ctx context.Context, baseURL, accessToken string, httpClient *http.Client) (string, error) {
	token := strings.TrimSpace(accessToken)
	if token == "" {
		return "", errors.New("hubspot access token is required")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://api.hubapi.com"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	endpoint := fmt.Sprintf("%s/oauth/v1/access-tokens/%s", base, url.PathEscape(token))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("failed to build hubspot portal id request: %w", sanitizeHTTPError(err))
	}
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch hubspot portal id: %w", sanitizeHTTPError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("failed to read hubspot portal id response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("hubspot token info returned status %d", resp.StatusCode)
	}

	var payload struct {
		HubID    json.RawMessage `json:"hub_id"`
		PortalID json.RawMessage `json:"portal_id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("failed to parse hubspot token info response: %w", err)
	}

	rawID := payload.HubID
	if len(rawID) == 0 || string(rawID) == "null" {
		rawID = payload.PortalID
	}
	portalID := parseHubSpotJSONID(rawID)
	if portalID == "" {
		return "", errors.New("hubspot token info response missing hub_id")
	}
	return portalID, nil
}

func parseHubSpotJSONID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var asStr string
	if err := json.Unmarshal(raw, &asStr); err == nil {
		return strings.TrimSpace(asStr)
	}
	var asNum json.Number
	if err := json.Unmarshal(raw, &asNum); err == nil {
		s := strings.TrimSpace(asNum.String())
		if s != "" && s != "0" {
			return s
		}
	}
	return ""
}

// Helper functions

// sanitizeHTTPError unwraps *url.Error so request URLs and query-string credentials
// are never leaked in error messages, logs, or API responses.
func sanitizeHTTPError(err error) error {
	var urlErr *url.Error
	for errors.As(err, &urlErr) {
		if urlErr.Err == nil {
			return errors.New("http request error")
		}
		err = urlErr.Err
	}
	return err
}

// auditIntegration records a connect, update or delete of an integration connection.
// Credentials never go into the row, only the connection id and provider key. An empty
// userID falls back to the signed-in user in ctx.
func (s *service) auditIntegration(ctx context.Context, eventType, workspaceID, orgID, userID, connectionID, packageKey string) {
	if userID == "" {
		userID = actorFromContext(ctx)
	}
	s.recordAudit(ctx, models.AuditLog{
		EventType:         eventType,
		InitiatedByUserID: stringPtr(userID),
		OrganizationID:    stringPtr(orgID),
		WorkspaceID:       stringPtr(workspaceID),
		Details:           map[string]interface{}{"connectionId": connectionID, "provider": packageKey},
	})
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func timePtr(t time.Time) *time.Time {
	return &t
}
