package engines

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/zohodc"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// CredentialsHelper provides common credential retrieval functionality
// for engines that need to authenticate with external APIs
type CredentialsHelper struct {
	dataManager          data.Manager
	secretsManagerClient secretsmanager.Client
	logger               *clients.Logger
	// platformWorkspaceID is the workspace that holds the platform-provided provider keys
	// (SYSTEM_WORKSPACE_ID / TEXAU_WORKSPACE_ID). Those keys are usable from any workspace.
	platformWorkspaceID      string
	platformProvidersEnabled bool
}

// NewCredentialsHelper creates a new credentials helper
func NewCredentialsHelper(dataManager data.Manager, secretsManagerClient secretsmanager.Client, logger *clients.Logger, config *entities.Config) *CredentialsHelper {
	platformWorkspaceID := pkgconfig.FirstNonEmpty(os.Getenv("SYSTEM_WORKSPACE_ID"), os.Getenv("TEXAU_WORKSPACE_ID"))
	if config != nil && config.TexauWorkspaceID != "" {
		platformWorkspaceID = config.TexauWorkspaceID
	}
	return &CredentialsHelper{
		dataManager:              dataManager,
		secretsManagerClient:     secretsManagerClient,
		logger:                   logger,
		platformWorkspaceID:      platformWorkspaceID,
		platformProvidersEnabled: config != nil && config.Features.PlatformProvidersEnabled,
	}
}

// platformAccountID finds the active platform credential for the action package.
func (h *CredentialsHelper) platformAccountID(ctx context.Context, organizationID, packageID string) (string, error) {
	if h == nil || h.dataManager == nil || h.platformWorkspaceID == "" || organizationID == "" || packageID == "" {
		return "", fmt.Errorf("platform credentials are not configured for package %s", packageID)
	}
	key, err := h.dataManager.GetOrganizationApiKeyFromDB(ctx, organizationID, h.platformWorkspaceID, packageID)
	if err != nil {
		return "", fmt.Errorf("could not load platform credentials for package %s: %w", packageID, err)
	}
	if key == nil || key.ID == "" || !key.IsActive || !key.IsTexauProvider || key.PackageID != packageID ||
		key.WorkspaceID == nil || *key.WorkspaceID != h.platformWorkspaceID {
		return "", fmt.Errorf("no active platform credential for package %s", packageID)
	}
	return key.ID, nil
}

// usableFromWorkspace reports whether a stored connection may be used by workspaceID: it
// belongs to that workspace, or it is a platform-provided key.
func (h *CredentialsHelper) usableFromWorkspace(key *entities.OrganizationApiKey, workspaceID string) bool {
	if key == nil || key.WorkspaceID == nil || *key.WorkspaceID == "" {
		return false
	}
	if h.platformWorkspaceID != "" && *key.WorkspaceID == h.platformWorkspaceID {
		return h.platformProvidersEnabled && key.IsTexauProvider
	}
	return *key.WorkspaceID == workspaceID
}

// GetCredentials retrieves credentials for an account ID on behalf of workspaceID.
// It checks workspace, activity, and package binding before resolving the credential.
func (h *CredentialsHelper) GetCredentials(ctx context.Context, workspaceID, accountID, expectedPackageID, authType string, authConfig map[string]interface{}) (map[string]interface{}, error) {
	if accountID == "" {
		return nil, nil
	}

	var authCredentials map[string]interface{}

	// Get organization API key to retrieve organizationID and secret reference
	apiKey, err := h.dataManager.GetOrganizationApiKeyByID(ctx, accountID)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]any{
			"account_id": accountID,
		}).Warn("Failed to get OrganizationApiKey")
		return nil, nil
	}

	if !h.usableFromWorkspace(apiKey, workspaceID) {
		h.logger.WithFields(ctx, map[string]any{
			"account_id":   accountID,
			"workspace_id": workspaceID,
		}).Warn("Connection does not belong to the executing workspace")
		return nil, fmt.Errorf("connection %s is not available in workspace %s", accountID, workspaceID)
	}

	if !apiKey.IsActive || (expectedPackageID != "" && apiKey.PackageID != expectedPackageID) {
		return nil, fmt.Errorf("connection %s is not active for the requested package", accountID)
	}

	// Composio connections store connected account metadata in AuthConfig and do not
	// store OAuth tokens in AWS Secrets Manager (ExternalSecretReference is nil).
	// Composio OAuth grants require an exact workspace match, even for platform accounts.
	if strings.EqualFold(strings.TrimSpace(authType), "composio") {
		if workspaceID == "" || apiKey.WorkspaceID == nil || *apiKey.WorkspaceID != workspaceID {
			h.logger.WithFields(ctx, map[string]any{
				"account_id":   accountID,
				"workspace_id": workspaceID,
			}).Warn("Composio connection is not strictly bound to the executing workspace")
			return nil, fmt.Errorf("composio connection %s is not bound to workspace %s", accountID, workspaceID)
		}
		return h.resolveComposioCredentials(ctx, accountID, apiKey, authConfig)
	}

	if apiKey.ExternalSecretReference == nil || *apiKey.ExternalSecretReference == "" {
		h.logger.WithFields(ctx, map[string]any{
			"account_id": accountID,
		}).Warn("OrganizationApiKey has no ExternalSecretReference")
		return nil, nil
	}

	// Directly get credentials from Secrets Manager using organizationID as secret name
	// and ExternalSecretReference as key name
	value, err := h.secretsManagerClient.Get(ctx, apiKey.OrganizationID, *apiKey.ExternalSecretReference)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]any{
			"account_id":      accountID,
			"organization_id": apiKey.OrganizationID,
		}).Error("Failed to get credentials from Secrets Manager")
		return nil, fmt.Errorf("failed to get credentials from Secrets Manager: %w", err)
	}

	// Parse the value into CrmCredentials structure
	creds := &clients.CrmCredentials{}
	if strValue, ok := value.(string); ok {
		if err := json.Unmarshal([]byte(strValue), creds); err != nil {
			// Not JSON, treat as plain API key
			creds.APIKey = strValue
		}
	} else if mapValue, ok := value.(map[string]interface{}); ok {
		// Already parsed as map, convert to CrmCredentials
		jsonBytes, err := json.Marshal(mapValue)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal credentials: %w", err)
		}
		if err := json.Unmarshal(jsonBytes, creds); err != nil {
			return nil, fmt.Errorf("failed to unmarshal credentials: %w", err)
		}
	} else {
		return nil, fmt.Errorf("unexpected value type from Secrets Manager: %T", value)
	}

	// Parse credentials based on auth type
	switch authType {
	case "api_key":
		// If JSON parsing fails, try to use the value directly with the field name from config
		if fields, ok := authConfig["fields"].([]interface{}); ok && len(fields) > 0 {
			if fieldMap, ok := fields[0].(map[string]interface{}); ok {
				fieldName := utils.GetString(fieldMap, "name")
				authCredentials = map[string]interface{}{
					fieldName: creds.APIKey,
				}
			}
		}
	case "bearer_token":
		// If JSON parsing fails, treat as raw token value and add Bearer prefix
		if fields, ok := authConfig["fields"].([]interface{}); ok && len(fields) > 0 {
			if fieldMap, ok := fields[0].(map[string]interface{}); ok {
				fieldName := utils.GetString(fieldMap, "name")
				bearerValue := creds.APIKey
				if !strings.HasPrefix(creds.APIKey, "Bearer ") {
					bearerValue = "Bearer " + creds.APIKey
				}
				authCredentials = map[string]interface{}{
					fieldName: bearerValue,
				}
			}
		}
	case "oauth2":
		authCredentials = map[string]interface{}{
			"access_token":  creds.AccessToken,
			"token_type":    creds.TokenType,
			"expires_in":    creds.ExpiresIn,
			"issued_at":     creds.IssuedAt,
			"client_id":     creds.ClientId,
			"client_secret": creds.ClientSecret,
			"refresh_token": creds.RefreshToken,
		}
		// Inject location_id from AuthConfig (GHL stores it as metadata in the
		// OrganizationApiKey row; it is not a secret so it is not in Secrets Manager)
		if apiKey.AuthConfig != nil && *apiKey.AuthConfig != "" {
			var authMeta map[string]interface{}
			if err := json.Unmarshal([]byte(*apiKey.AuthConfig), &authMeta); err != nil {
				h.logger.WithFields(ctx, map[string]any{
					"account_id": accountID,
					"auth_type":  authType,
				}).Warn(fmt.Sprintf("Failed to parse auth config JSON for location_id: %v", err))
			} else {
				if locID, ok := authMeta["location_id"].(string); ok && locID != "" {
					authCredentials["location_id"] = locID
				} else if rawLocID, exists := authMeta["location_id"]; exists && rawLocID != nil {
					h.logger.WithFields(ctx, map[string]any{
						"account_id": accountID,
						"auth_type":  authType,
					}).Warn("Auth config contains non-string or empty location_id")
				}
			}
		}
		applyDataCenter(authCredentials, apiKey.AuthConfig, authConfig)
	default:
		h.logger.WithFields(ctx, map[string]any{
			"account_id": accountID,
			"auth_type":  authType,
		}).Warn("Unsupported auth type for credentials retrieval")
		return nil, fmt.Errorf("unsupported auth type: %s", authType)
	}

	return authCredentials, nil
}

func (h *CredentialsHelper) resolveComposioCredentials(
	ctx context.Context,
	accountID string,
	apiKey *entities.OrganizationApiKey,
	authConfig map[string]interface{},
) (map[string]interface{}, error) {
	if apiKey.AuthConfig == nil || strings.TrimSpace(*apiKey.AuthConfig) == "" {
		h.logger.WithFields(ctx, map[string]any{
			"account_id": accountID,
		}).Warn("Composio OrganizationApiKey has no AuthConfig")
		return nil, fmt.Errorf("composio connection %s has no auth config", accountID)
	}

	var authMeta map[string]interface{}
	if err := json.Unmarshal([]byte(*apiKey.AuthConfig), &authMeta); err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]any{
			"account_id": accountID,
		}).Warn("Failed to parse Composio AuthConfig JSON")
		return nil, fmt.Errorf("failed to parse composio auth config for account %s: %w", accountID, err)
	}

	storedAuthType := strings.TrimSpace(utils.GetString(authMeta, "auth_type"))
	if !strings.EqualFold(storedAuthType, "composio") {
		h.logger.WithFields(ctx, map[string]any{
			"account_id":       accountID,
			"stored_auth_type": storedAuthType,
		}).Warn("Composio connection AuthConfig has invalid auth_type")
		return nil, fmt.Errorf("composio connection %s has invalid auth_type %q", accountID, storedAuthType)
	}

	connectedAccountID := strings.TrimSpace(utils.GetString(authMeta, "composio_connected_account_id"))
	if connectedAccountID == "" {
		h.logger.WithFields(ctx, map[string]any{
			"account_id": accountID,
		}).Warn("Composio AuthConfig is missing composio_connected_account_id")
		return nil, fmt.Errorf("composio connection %s is missing composio_connected_account_id", accountID)
	}

	composioUserID := strings.TrimSpace(utils.GetString(authMeta, "composio_user_id"))
	storedToolkit := strings.TrimSpace(utils.GetString(authMeta, "toolkit"))
	expectedToolkit := ""
	if authConfig != nil {
		expectedToolkit = strings.TrimSpace(utils.GetString(authConfig, "toolkit"))
	}
	if expectedToolkit != "" && !strings.EqualFold(storedToolkit, expectedToolkit) {
		h.logger.WithFields(ctx, map[string]any{
			"account_id":       accountID,
			"stored_toolkit":   storedToolkit,
			"expected_toolkit": expectedToolkit,
		}).Warn("Composio connection toolkit does not match action toolkit")
		return nil, fmt.Errorf("composio connection %s toolkit %q does not match expected toolkit %q", accountID, storedToolkit, expectedToolkit)
	}

	toolkit := storedToolkit
	if toolkit == "" {
		toolkit = expectedToolkit
	}

	return map[string]interface{}{
		"auth_type":                     "composio",
		"composio_connected_account_id": connectedAccountID,
		"composio_user_id":              composioUserID,
		"toolkit":                       toolkit,
	}, nil
}

// UpdateRefreshToken persists a rotated refresh token back to Secrets Manager.
// Called by AuthHelper after a successful token refresh when the provider returns a new refresh token.
func (h *CredentialsHelper) UpdateRefreshToken(ctx context.Context, accountID string, newRefreshToken string) error {
	apiKey, err := h.dataManager.GetOrganizationApiKeyByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("failed to look up account %s: %w", accountID, err)
	}
	if apiKey == nil || apiKey.ExternalSecretReference == nil || *apiKey.ExternalSecretReference == "" {
		return fmt.Errorf("account %s has no ExternalSecretReference", accountID)
	}

	// Fetch current credentials so we only overwrite the refresh_token field
	value, err := h.secretsManagerClient.Get(ctx, apiKey.OrganizationID, *apiKey.ExternalSecretReference)
	if err != nil {
		return fmt.Errorf("failed to fetch current credentials: %w", err)
	}

	creds := &clients.CrmCredentials{}
	switch v := value.(type) {
	case string:
		if err := json.Unmarshal([]byte(v), creds); err != nil {
			return fmt.Errorf("failed to parse credentials: %w", err)
		}
	case map[string]interface{}:
		b, _ := json.Marshal(v)
		if err := json.Unmarshal(b, creds); err != nil {
			return fmt.Errorf("failed to parse credentials: %w", err)
		}
	default:
		return fmt.Errorf("unexpected credential type %T for account %s", value, accountID)
	}

	creds.RefreshToken = newRefreshToken

	if err := h.secretsManagerClient.Update(ctx, apiKey.OrganizationID, *apiKey.ExternalSecretReference, creds); err != nil {
		return fmt.Errorf("failed to update refresh token in Secrets Manager: %w", err)
	}

	h.logger.WithFields(ctx, map[string]any{
		"account_id":      accountID,
		"organization_id": apiKey.OrganizationID,
	}).Info("Persisted rotated refresh token to Secrets Manager")

	return nil
}

// applyDataCenter adds the Zoho data-center hosts stored on the connection (non-secret metadata in
// AuthConfig) for packages with multiDataCenter set. Connections made before the data center was
// stored default to India. Stored values are re-checked against the allowlist before use.
func applyDataCenter(creds map[string]interface{}, storedAuthConfig *string, packageAuthConfig map[string]interface{}) {
	if multi, _ := packageAuthConfig["multiDataCenter"].(bool); !multi {
		return
	}
	var meta map[string]interface{}
	if storedAuthConfig != nil && *storedAuthConfig != "" {
		_ = json.Unmarshal([]byte(*storedAuthConfig), &meta)
	}
	accounts, ok := zohodc.AccountsServer(utils.GetString(meta, "accounts_server"))
	if !ok {
		accounts = zohodc.DefaultAccountsServer
	}
	api, ok := zohodc.APIDomain(utils.GetString(meta, "api_domain"))
	if !ok {
		api, _ = zohodc.APIDomainFor(accounts)
	}
	creds["accounts_server"] = accounts
	creds["api_domain"] = api
}
