package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/zohodc"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
)

// CredentialsUpdater persists updated OAuth credentials (e.g. rotated refresh tokens)
// back to the credentials store. Implemented by engines.CredentialsHelper.
type CredentialsUpdater interface {
	UpdateRefreshToken(ctx context.Context, accountID string, newRefreshToken string) error
}

// CredentialsFetcher resolves stored auth credentials for an account.
type CredentialsFetcher interface {
	GetCredentials(ctx context.Context, workspaceID, accountID, expectedPackageID, authType string, authConfig map[string]interface{}) (map[string]interface{}, error)
}

const zohoActionPackageID = "019c896e-90ee-7cd5-a72c-8f239e82a76d"

// AuthHelper provides shared authentication and request building functionality
// for both processor engine and choices handler
type AuthHelper struct {
	logger             *clients.Logger
	httpClient         *http.Client
	tokenCache         clients.LRUCache   // LRU cache for OAuth2 access tokens keyed by accountID
	credentialsUpdater CredentialsUpdater // optional: persists rotated refresh tokens back to Secrets Manager
}

// NewAuthHelper creates a new auth helper
func NewAuthHelper(logger *clients.Logger, httpClient *http.Client) *AuthHelper {
	return &AuthHelper{
		logger:     logger,
		httpClient: httpClient,
		tokenCache: clients.NewLRUCache(512), // 512 concurrent OAuth accounts per engine instance
	}
}

// SetCredentialsUpdater wires in the component that persists rotated refresh tokens
// back to Secrets Manager. Should be called once right after NewAuthHelper.
func (h *AuthHelper) SetCredentialsUpdater(u CredentialsUpdater) {
	h.credentialsUpdater = u
}

// InjectAuth injects authentication credentials into request (same logic as processor engine)
func (h *AuthHelper) InjectAuth(queryParams, headers map[string]string, body *[]byte, authConfig, authCredentials map[string]interface{}) {
	if authConfig == nil {
		return
	}

	authType := GetString(authConfig, "type")

	switch authType {
	case "none":
		return

	case "api_key", "bearer_token":
		fields, ok := authConfig["fields"].([]interface{})
		if !ok {
			return
		}

		for _, field := range fields {
			fieldMap, ok := field.(map[string]interface{})
			if !ok {
				continue
			}

			fieldName := GetString(fieldMap, "name")
			placement := GetString(fieldMap, "placement")

			credValue, exists := authCredentials[fieldName]
			if !exists {
				continue
			}

			credStr := fmt.Sprintf("%v", credValue)

			switch placement {
			case "query":
				queryParams[fieldName] = credStr
			case "header":
				headers[fieldName] = credStr
			case "body":
				if body != nil && len(*body) > 0 {
					var bodyMap map[string]interface{}
					if err := json.Unmarshal(*body, &bodyMap); err == nil {
						bodyMap[fieldName] = credValue
						if newBody, err := json.Marshal(bodyMap); err == nil {
							*body = newBody
						}
					}
				}
			}
		}

	case "oauth2":
		if authHeader, exists := authCredentials["Authorization"]; exists {
			headers["Authorization"] = fmt.Sprintf("%v", authHeader)
		}
	}
}

// ResolveAuthCredentials fetches credentials for the request account and injects
// OAuth2 Authorization when needed. Zoho OAuth2 uses "Zoho-oauthtoken" prefix.
func (h *AuthHelper) ResolveAuthCredentials(
	ctx context.Context,
	req *ExecutionRequest,
	authType string,
	authConfig map[string]interface{},
	actionPackageID string,
	credentialsFetcher CredentialsFetcher,
) (map[string]interface{}, error) {
	if authType == "none" {
		h.logger.Debug(ctx, "Auth type is 'none', skipping authentication")
		return nil, nil
	}

	accountID := ""
	if req != nil && req.Node != nil && req.Node.ColumnConfig != nil {
		accountID = req.Node.ColumnConfig.AccountID
	}
	workspaceID := ""
	if req != nil {
		workspaceID = req.WorkspaceID
	}

	var authCredentials map[string]interface{}
	if accountID != "" && credentialsFetcher != nil {
		creds, err := credentialsFetcher.GetCredentials(ctx, workspaceID, accountID, actionPackageID, authType, authConfig)
		if err != nil {
			return nil, fmt.Errorf("failed to get credentials: %w", err)
		}
		if creds == nil {
			h.logger.WithFields(ctx, map[string]any{
				"account_id": accountID,
			}).Error("Credentials not found - API call will fail with authentication error")
		} else {
			authCredentials = creds
		}
	}

	if authType == "oauth2" && authCredentials != nil {
		token, err := h.GetOAuth2Token(ctx, accountID, authConfig, authCredentials)
		if err != nil {
			h.logger.WithError(ctx, err).Error("Failed to get OAuth2 token")
			return nil, fmt.Errorf("failed to get OAuth2 token: %w", err)
		}
		if actionPackageID == zohoActionPackageID {
			authCredentials["Authorization"] = "Zoho-oauthtoken " + token
		} else {
			authCredentials["Authorization"] = "Bearer " + token
		}
	}

	return authCredentials, nil
}

// GetOAuth2Token returns a valid OAuth2 access token for the given account.
// It checks the in-memory LRU cache first so that the token endpoint is only
// called when the cached token is absent or has expired (with a 5-minute
// safety buffer). The TTL is derived from the expires_in field returned by
// the token endpoint, falling back to authConfig["tokenExpiresIn"], then 3600 s.
func (h *AuthHelper) GetOAuth2Token(ctx context.Context, accountID string, authConfig, authCredentials map[string]interface{}) (string, error) {
	// Fast path: return a valid cached token
	if accountID != "" {
		if cached, ok := h.tokenCache.Get(accountID); ok {
			if entry, ok := cached.(*entities.OAuthTokenCacheEntry); ok && time.Now().Before(entry.ExpiresAt) {
				h.logger.WithFields(ctx, map[string]any{
					"account_id": accountID,
				}).Debug("Reusing cached OAuth2 access token")
				return entry.Token, nil
			}
		}
	}

	endpoints, ok := authConfig["endpoints"].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("oauth2 endpoints not found in auth config")
	}

	tokenURL := GetString(endpoints, "token")
	if tokenURL == "" {
		return "", fmt.Errorf("token endpoint not found")
	}

	// Zoho: refresh on the data center stored with the connection.
	if multi, _ := authConfig["multiDataCenter"].(bool); multi {
		accounts, _ := authCredentials["accounts_server"].(string)
		if accounts == "" {
			accounts = zohodc.DefaultAccountsServer
		}
		rebased, ok := zohodc.Rebase(tokenURL, accounts)
		if !ok {
			return "", fmt.Errorf("accounts server is not an allowed data center")
		}
		tokenURL = rebased
	}

	var token string
	var err error

	refreshToken, hasRefresh := authCredentials["refresh_token"]

	// Scenario 1: Refresh token if available (prioritize refresh over using potentially expired access_token)
	if hasRefresh && refreshToken != nil && refreshToken != "" {
		h.logger.Debug(ctx, "Refreshing OAuth2 token using refresh_token")
		var newRefreshToken string
		token, newRefreshToken, err = h.RefreshOAuth2Token(ctx, tokenURL, authCredentials, authConfig)
		if newRefreshToken != "" && accountID != "" && h.credentialsUpdater != nil {
			if updErr := h.credentialsUpdater.UpdateRefreshToken(ctx, accountID, newRefreshToken); updErr != nil {
				h.logger.WithError(ctx, updErr).WithFields(map[string]any{
					"account_id": accountID,
				}).Warn("Failed to persist rotated refresh token to Secrets Manager")
			}
		}
	} else {
		// Get grant type from authConfig
		grantType := GetString(authConfig, "grantType")
		clientID, hasClientID := authCredentials["client_id"]
		clientSecret, hasClientSecret := authCredentials["client_secret"]

		// Scenario 2: Authorization code flow with code
		authCode, hasAuthCode := authCredentials["code"]
		if hasAuthCode && authCode != nil && authCode != "" && hasClientID && hasClientSecret {
			h.logger.Debug(ctx, "Exchanging authorization code for access token")
			token, err = h.ExchangeAuthCodeForToken(ctx, tokenURL, authCredentials, authConfig)
		} else if hasClientID && hasClientSecret && clientID != nil && clientSecret != nil && clientID != "" && clientSecret != "" {
			// Scenario 3: Client credentials flow (for machine-to-machine auth)
			switch grantType {
			case "client_credentials":
				h.logger.Debug(ctx, "Using OAuth2 client credentials flow (grantType: client_credentials)")
				token, err = h.GetClientCredentialsToken(ctx, tokenURL, authCredentials, authConfig)
			case "authorization_code":
				h.logger.WithFields(ctx, map[string]any{
					"grant_type": grantType,
				}).Error("OAuth2 authorization_code flow requires user authorization - no access_token, refresh_token, or code found")
				return "", fmt.Errorf("OAuth2 authorization_code flow requires user authorization: missing access_token, refresh_token, or authorization code. Please authenticate via OAuth2 authorization flow first")
			default:
				h.logger.WithFields(ctx, map[string]any{
					"grant_type": grantType,
				}).Warn("Unknown grantType, attempting client credentials flow as fallback")
				token, err = h.GetClientCredentialsToken(ctx, tokenURL, authCredentials, authConfig)
			}
		} else {
			return "", fmt.Errorf("insufficient credentials: need either access_token, refresh_token, authorization code, or (client_id + client_secret for client_credentials grant type)")
		}
	}

	if err != nil {
		return "", err
	}

	// Store the new token in the LRU cache
	if accountID != "" && token != "" {
		ttl := 0
		if v, ok := authConfig["tokenExpiresIn"]; ok {
			ttl = GetIntFromInterface(v)
		}
		if ttl <= 0 {
			ttl = 3600 // Default: 1 hour
		}
		// Subtract 5-minute safety buffer so we never use a token right before expiry
		if ttl > 300 {
			ttl -= 300
		}
		h.tokenCache.Set(accountID, &entities.OAuthTokenCacheEntry{
			Token:     token,
			ExpiresAt: time.Now().Add(time.Duration(ttl) * time.Second),
		})
		h.logger.WithFields(ctx, map[string]any{
			"account_id":  accountID,
			"ttl_seconds": ttl,
		}).Debug("Cached new OAuth2 access token")
	}

	return token, nil
}

// RefreshOAuth2Token refreshes an OAuth2 token using refresh_token.
// Returns the new access token, a new refresh token if the provider rotated it (empty string if not), and any error.
func (h *AuthHelper) RefreshOAuth2Token(ctx context.Context, tokenURL string, authCredentials, authConfig map[string]interface{}) (string, string, error) {
	clientID := authCredentials["client_id"]
	clientSecret := authCredentials["client_secret"]
	refreshToken := authCredentials["refresh_token"]

	data := url.Values{}
	data.Set("grant_type", "refresh_token")
	data.Set("client_id", fmt.Sprintf("%v", clientID))
	data.Set("client_secret", fmt.Sprintf("%v", clientSecret))
	data.Set("refresh_token", fmt.Sprintf("%v", refreshToken))

	// Add redirect_uri if needed (some OAuth providers require it even for refresh)
	if redirectURI, hasRedirect := authCredentials["redirect_uri"]; hasRedirect && redirectURI != nil && redirectURI != "" {
		data.Set("redirect_uri", fmt.Sprintf("%v", redirectURI))
	} else if params, ok := authConfig["params"].(map[string]interface{}); ok {
		if redirectURI := GetString(params, "defaultRedirectUri"); redirectURI != "" {
			data.Set("redirect_uri", redirectURI)
		}
	}

	h.logger.WithFields(ctx, map[string]any{
		"token_url":         tokenURL,
		"grant_type":        "refresh_token",
		"has_client_id":     clientID != nil && clientID != "",
		"has_client_secret": clientSecret != nil && clientSecret != "",
		"has_refresh_token": refreshToken != nil && refreshToken != "",
	}).Debug("Initiating OAuth2 token refresh")

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return "", "", fmt.Errorf("failed to create token request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("token request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("failed to read token response (HTTP status %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", oauthTokenStatusError("token request", resp.StatusCode, body, authCredentials)
	}

	var tokenResp map[string]interface{}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", "", fmt.Errorf("failed to parse token response (HTTP status %d)", resp.StatusCode)
	}

	tokenStrategy, _ := authConfig["tokenStrategy"].(map[string]interface{})
	accessTokenField := "access_token"
	refreshTokenField := "refresh_token"
	if tokenStrategy != nil {
		if field := GetString(tokenStrategy, "accessTokenField"); field != "" {
			accessTokenField = field
		}
		if field := GetString(tokenStrategy, "refreshTokenField"); field != "" {
			refreshTokenField = field
		}
	}

	accessToken, ok := tokenResp[accessTokenField]
	if !ok {
		return "", "", missingAccessTokenError(resp.StatusCode, tokenResp)
	}

	// Check for a rotated refresh token — some providers (e.g. Salesforce, HubSpot)
	// issue a new refresh token on each refresh. If we don't persist it, the next
	// refresh will fail with "invalid_grant".
	newRefreshToken := ""
	if rt, exists := tokenResp[refreshTokenField]; exists && rt != nil && fmt.Sprintf("%v", rt) != "" {
		newRefreshToken = fmt.Sprintf("%v", rt)
	}

	h.logger.WithFields(ctx, map[string]any{
		"has_new_refresh_token": newRefreshToken != "",
	}).Info("Successfully refreshed OAuth2 access token")

	return fmt.Sprintf("%v", accessToken), newRefreshToken, nil
}

// GetClientCredentialsToken obtains an access token using OAuth2 client credentials flow.
// Returns the access token and any error.
func (h *AuthHelper) GetClientCredentialsToken(ctx context.Context, tokenURL string, authCredentials, authConfig map[string]interface{}) (string, error) {
	clientID := authCredentials["client_id"]
	clientSecret := authCredentials["client_secret"]

	payload := map[string]interface{}{
		"grant_type":    "client_credentials",
		"client_id":     clientID,
		"client_secret": clientSecret,
	}

	// Add scope if provided in credentials or config
	scopeValue := ""

	// Check authCredentials for "scope" (string) or "scopes" (array)
	if scope, hasScope := authCredentials["scope"]; hasScope && scope != nil && scope != "" {
		scopeValue = fmt.Sprintf("%v", scope)
		h.logger.WithFields(ctx, map[string]any{
			"scope_source": "authCredentials.scope",
			"scope":        scopeValue,
		}).Debug("Using scope from credentials")
	} else if scopes, hasScopes := authCredentials["scopes"]; hasScopes && scopes != nil {
		scopeValue = h.FormatScopes(scopes)
		h.logger.WithFields(ctx, map[string]any{
			"scope_source": "authCredentials.scopes",
			"scope":        scopeValue,
		}).Debug("Using scopes from credentials")
	}

	// Check authConfig["params"] for "scope" or "scopes"
	if scopeValue == "" {
		if params, ok := authConfig["params"].(map[string]interface{}); ok {
			if scope := GetString(params, "scope"); scope != "" {
				scopeValue = scope
				h.logger.WithFields(ctx, map[string]any{
					"scope_source": "authConfig.params.scope",
					"scope":        scopeValue,
				}).Debug("Using scope from authConfig params")
			} else if scopes, hasScopes := params["scopes"]; hasScopes && scopes != nil {
				scopeValue = h.FormatScopes(scopes)
				h.logger.WithFields(ctx, map[string]any{
					"scope_source": "authConfig.params.scopes",
					"scope":        scopeValue,
				}).Debug("Using scopes from authConfig params")
			}
		}
	}

	// Check authConfig["endpoints"] as fallback
	if scopeValue == "" {
		if endpoints, ok := authConfig["endpoints"].(map[string]interface{}); ok {
			if scope := GetString(endpoints, "scope"); scope != "" {
				scopeValue = scope
				h.logger.WithFields(ctx, map[string]any{
					"scope_source": "authConfig.endpoints.scope",
					"scope":        scopeValue,
				}).Debug("Using scope from authConfig endpoints")
			} else if scopes, hasScopes := endpoints["scopes"]; hasScopes && scopes != nil {
				scopeValue = h.FormatScopes(scopes)
				h.logger.WithFields(ctx, map[string]any{
					"scope_source": "authConfig.endpoints.scopes",
					"scope":        scopeValue,
				}).Debug("Using scopes from authConfig endpoints")
			}
		}
	}

	// Check root authConfig as fallback
	if scopeValue == "" {
		if scope := GetString(authConfig, "scope"); scope != "" {
			scopeValue = scope
			h.logger.WithFields(ctx, map[string]any{
				"scope_source": "authConfig.root.scope",
				"scope":        scopeValue,
			}).Debug("Using scope from authConfig root")
		} else if scopes, hasScopes := authConfig["scopes"]; hasScopes && scopes != nil {
			scopeValue = h.FormatScopes(scopes)
			h.logger.WithFields(ctx, map[string]any{
				"scope_source": "authConfig.root.scopes",
				"scope":        scopeValue,
			}).Debug("Using scopes from authConfig root")
		}
	}

	if scopeValue != "" {
		payload["scope"] = scopeValue
	} else {
		h.logger.Warn(ctx, "No scope found in credentials or authConfig - OAuth2 request may fail if scope is required")
	}

	// Add any additional parameters from authCredentials
	for key, value := range authCredentials {
		if key != "client_id" && key != "client_secret" && key != "scope" && key != "access_token" && key != "refresh_token" && key != "code" {
			if value != nil && value != "" {
				payload[key] = value
			}
		}
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal client credentials payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, bytes.NewReader(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create client credentials request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("client credentials request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read token response (HTTP status %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", oauthTokenStatusError("client credentials request", resp.StatusCode, body, authCredentials)
	}

	var tokenResp map[string]interface{}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", fmt.Errorf("failed to parse token response (HTTP status %d)", resp.StatusCode)
	}

	tokenStrategy, _ := authConfig["tokenStrategy"].(map[string]interface{})
	accessTokenField := "access_token"
	if tokenStrategy != nil {
		if field := GetString(tokenStrategy, "accessTokenField"); field != "" {
			accessTokenField = field
		}
	}

	accessToken, ok := tokenResp[accessTokenField]
	if !ok {
		return "", missingAccessTokenError(resp.StatusCode, tokenResp)
	}

	h.logger.Info(ctx, "Successfully obtained OAuth2 access token via client credentials flow")

	return fmt.Sprintf("%v", accessToken), nil
}

// ExchangeAuthCodeForToken exchanges an authorization code for an access token.
// Returns the access token and any error.
func (h *AuthHelper) ExchangeAuthCodeForToken(ctx context.Context, tokenURL string, authCredentials, authConfig map[string]interface{}) (string, error) {
	clientID := authCredentials["client_id"]
	clientSecret := authCredentials["client_secret"]
	authCode := authCredentials["code"]

	data := url.Values{}
	data.Set("grant_type", "authorization_code")
	data.Set("client_id", fmt.Sprintf("%v", clientID))
	data.Set("client_secret", fmt.Sprintf("%v", clientSecret))
	data.Set("code", fmt.Sprintf("%v", authCode))

	// Add redirect_uri (required for authorization code exchange)
	if redirectURI, hasRedirect := authCredentials["redirect_uri"]; hasRedirect && redirectURI != nil && redirectURI != "" {
		data.Set("redirect_uri", fmt.Sprintf("%v", redirectURI))
	} else if params, ok := authConfig["params"].(map[string]interface{}); ok {
		if redirectURI := GetString(params, "defaultRedirectUri"); redirectURI != "" {
			data.Set("redirect_uri", redirectURI)
		}
	} else if endpoints, ok := authConfig["endpoints"].(map[string]interface{}); ok {
		if redirectURI := GetString(endpoints, "redirect_uri"); redirectURI != "" {
			data.Set("redirect_uri", redirectURI)
		}
	}

	h.logger.WithFields(ctx, map[string]any{
		"token_url":  tokenURL,
		"grant_type": "authorization_code",
		"has_code":   authCode != nil && authCode != "",
	}).Debug("Exchanging authorization code for access token")

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return "", fmt.Errorf("failed to create authorization code exchange request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("authorization code exchange failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read token response (HTTP status %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", oauthTokenStatusError("authorization code exchange", resp.StatusCode, body, authCredentials)
	}

	var tokenResp map[string]interface{}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", fmt.Errorf("failed to parse token response (HTTP status %d)", resp.StatusCode)
	}

	tokenStrategy, _ := authConfig["tokenStrategy"].(map[string]interface{})
	accessTokenField := "access_token"
	refreshTokenField := "refresh_token"
	if tokenStrategy != nil {
		if field := GetString(tokenStrategy, "accessTokenField"); field != "" {
			accessTokenField = field
		}
		if field := GetString(tokenStrategy, "refreshTokenField"); field != "" {
			refreshTokenField = field
		}
	}

	accessToken, ok := tokenResp[accessTokenField]
	if !ok {
		return "", missingAccessTokenError(resp.StatusCode, tokenResp)
	}

	// Log if we also received a refresh token (useful for debugging)
	if refreshToken, hasRefresh := tokenResp[refreshTokenField]; hasRefresh && refreshToken != nil {
		h.logger.Debug(ctx, "Also received refresh_token in response (should be stored for future use)")
	}

	h.logger.Info(ctx, "Successfully exchanged authorization code for access token")

	return fmt.Sprintf("%v", accessToken), nil
}

func oauthTokenStatusError(operation string, status int, body []byte, authCredentials map[string]any) error {
	var response struct {
		Code        string `json:"error"`
		Description string `json:"error_description"`
	}
	if json.Unmarshal(body, &response) == nil {
		switch response.Code {
		case "invalid_request", "invalid_client", "invalid_grant", "unauthorized_client", "unsupported_grant_type", "invalid_scope":
			description := response.Description
			for _, key := range []string{"client_secret", "refresh_token", "access_token", "code"} {
				if secret := GetString(authCredentials, key); secret != "" {
					description = strings.ReplaceAll(description, secret, "[REDACTED]")
				}
			}
			if description = redact.Message(description, 200); description != "" {
				return fmt.Errorf("%s returned status %d (%s): %s", operation, status, response.Code, description)
			}
			return fmt.Errorf("%s returned status %d (%s)", operation, status, response.Code)
		}
	}
	return fmt.Errorf("%s returned status %d", operation, status)
}

func missingAccessTokenError(status int, response map[string]any) error {
	keys := make([]string, 0, len(response))
	for key := range response {
		keys = append(keys, redact.Message(key, 200))
	}
	sort.Strings(keys)
	return fmt.Errorf("access_token not found in response (HTTP status %d, JSON keys %q)", status, keys)
}

// FormatScopes converts a scopes value (string or array) to a space-separated string
func (h *AuthHelper) FormatScopes(scopes interface{}) string {
	switch v := scopes.(type) {
	case string:
		return v
	case []interface{}:
		var scopeStrs []string
		for _, scope := range v {
			if scopeStr, ok := scope.(string); ok {
				scopeStrs = append(scopeStrs, scopeStr)
			}
		}
		return strings.Join(scopeStrs, " ")
	case []string:
		return strings.Join(v, " ")
	default:
		return fmt.Sprintf("%v", scopes)
	}
}

// Note: GetString is defined in map_utils.go, so we reuse it here instead of duplicating logic.

// ResolveDataCenterURL swaps the {{zoho_api_domain}} placeholder for the connection's API host.
// It goes in before any row-value substitution, so an input named zoho_api_domain can never pick
// the host. A URL with the placeholder and no allowlisted Zoho host on the connection is an error.
func ResolveDataCenterURL(rawURL string, authCredentials map[string]interface{}) (string, error) {
	const placeholder = "{{zoho_api_domain}}"
	if !strings.Contains(rawURL, placeholder) {
		return rawURL, nil
	}
	raw, _ := authCredentials["api_domain"].(string)
	apiDomain, ok := zohodc.APIDomain(raw)
	if !ok {
		return "", fmt.Errorf("connection has no valid Zoho data center for this action")
	}
	return strings.ReplaceAll(rawURL, placeholder, apiDomain), nil
}
