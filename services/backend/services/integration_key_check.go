package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// richAPIConnectPackageKey is the connect-only RichAPI package (db/seeds/0004_action_packages.sql).
const richAPIConnectPackageKey = "richapi"

// TestProviderKey checks provider credentials against the package testConfig endpoint
// without storing them. It never spends TexAu credits. Only RichAPI reports a balance.
// packageRef is a package ID (UUID) or a packageKey.
func (s *service) TestProviderKey(ctx context.Context, packageRef string, credentials map[string]string) (*responses.KeyTestResponse, error) {
	getPkg := s.repo.GetActionPackageByKey
	if _, err := uuid.Parse(packageRef); err == nil {
		getPkg = s.repo.GetPackageByID
	}
	pkg, err := getPkg(ctx, packageRef)
	if err != nil || pkg == nil {
		return nil, backendErrors.NewNotFoundError("Integration not found")
	}
	return s.testKey(ctx, pkg, credentials), nil
}

// TestSavedKey tests the key behind a saved API-key connection. Any member of the
// workspace can run it. A non-member, or a connection from another workspace, gets 404,
// so the route never tells a caller that a connection exists. The "richapi" alias
// resolves the workspace's verified RichAPI connection. The key is never returned.
func (s *service) TestSavedKey(ctx context.Context, userID, workspaceID, connectionID string) (*responses.KeyTestResponse, error) {
	notFound := backendErrors.NewNotFoundError("Key not found")
	_, idErr := uuid.Parse(connectionID)
	if (idErr != nil && connectionID != richAPIConnectPackageKey) || workspaceID == "" || userID == "" {
		return nil, notFound
	}
	if m, _, err := s.repo.GetWorkspaceMemberWithWorkspace(ctx, workspaceID, userID); err != nil || m == nil {
		return nil, notFound
	}
	resolveRichAPI := connectionID == richAPIConnectPackageKey
	if resolveRichAPI {
		id, err := s.repo.GetVerifiedRichAPIWorkspaceKeyID(ctx, workspaceID)
		if err != nil || id == "" {
			if s.texauProvidersFor(ctx, workspaceID) {
				return &responses.KeyTestResponse{Message: "RichAPI runs on TexAu credits. You do not need a key."}, nil
			}
			return &responses.KeyTestResponse{Message: "Reconnect your RichAPI key in Integrations."}, nil
		}
		connectionID = id
	}
	conn, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connectionID, workspaceID)
	if err != nil || conn == nil {
		return nil, notFound
	}
	pkg := conn.Package
	if pkg == nil {
		if pkg, err = s.repo.GetPackageByID(ctx, conn.PackageID); err != nil || pkg == nil {
			return nil, notFound
		}
	}
	if resolveRichAPI && (!conn.IsActive || pkg.PackageKey != richAPIConnectPackageKey) {
		return nil, notFound
	}
	failed := &responses.KeyTestResponse{Ok: false, Success: false, Message: "Key test failed"}
	// A Composio connection stores no key to probe; check the connected account instead of
	// reporting a healthy connection as failed.
	if authType, _ := conn.AuthConfig["auth_type"].(string); authType == "composio" {
		res, err := s.testComposioConnection(ctx, workspaceID, connectionID, conn)
		if err != nil || res == nil {
			return failed, nil
		}
		return &responses.KeyTestResponse{Ok: res.Success, Success: res.Success, Message: res.Message}, nil
	}
	secretRef := clients.BuildSecretReference(conn.OrganizationID, workspaceID, conn.PackageID)
	if conn.ExternalSecretReference != nil && *conn.ExternalSecretReference != "" {
		secretRef = *conn.ExternalSecretReference
	}
	creds, err := clients.GetCrmCredentialsByReference(ctx, s.secretsManagerClient, conn.OrganizationID, secretRef)
	if err != nil || creds == nil || creds.APIKey == "" {
		// Could not read the key; that says nothing about whether it works.
		return failed, nil
	}
	raw := rawAPIKey(pkg, creds.APIKey)
	token := raw
	if creds.APIToken != "" {
		token = creds.APIToken
	}
	res, probeErr := s.probeKey(ctx, pkg, map[string]string{"api_key": raw, "api_token": token})
	// Only a clear answer is saved: a pass, or the provider rejecting the key. A 5xx, 429,
	// timeout or a package with no key test must not switch off a working key.
	if probeErr == nil {
		s.recordKeyTest(ctx, connectionID, true)
	} else if errors.Is(probeErr, errProviderRejectedKey) {
		s.recordKeyTest(ctx, connectionID, false)
	}
	return res, nil
}

// recordKeyTest saves the test result so the key list shows a fresh "last checked" date.
// A failed save is logged and never changes the test response.
func (s *service) recordKeyTest(ctx context.Context, connectionID string, ok bool) {
	updates := map[string]interface{}{"verificationStatus": models.VerificationStatusError, "lastVerifiedAt": time.Now()}
	if ok {
		updates["verificationStatus"] = models.VerificationStatusVerified
	}
	if err := s.repo.UpdateWorkspaceApiKey(ctx, connectionID, updates); err != nil {
		s.logger.WithError(ctx, err).Warn("Could not save key test result")
	}
}

// rawAPIKey undoes storedAPIKey, so a saved key can go through the provider test again.
func rawAPIKey(pkg *models.ActionPackage, stored string) string {
	if strings.EqualFold(strings.TrimSpace(pkg.ID), lemlistPackageID) {
		if b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, "Basic ")); err == nil {
			return strings.TrimPrefix(string(b), ":")
		}
	}
	if strings.EqualFold(strings.TrimSpace(pkg.ID), gongPackageID) {
		trimmed := strings.TrimSpace(stored)
		if len(trimmed) >= 6 && strings.EqualFold(trimmed[:6], "basic ") {
			trimmed = trimmed[6:]
		}
		if b, err := base64.StdEncoding.DecodeString(trimmed); err == nil {
			return string(b)
		}
		return trimmed
	}
	return stored
}

// testKey calls the package test endpoint. Only RichAPI reports a balance.
func (s *service) testKey(ctx context.Context, pkg *models.ActionPackage, credentials map[string]string) *responses.KeyTestResponse {
	res, _ := s.probeKey(ctx, pkg, credentials)
	return res
}

// probeKey is testKey plus the probe error, so callers can tell a rejected key
// (errProviderRejectedKey) from an unclear result (errKeyTestUnavailable, 5xx, timeout).
func (s *service) probeKey(ctx context.Context, pkg *models.ActionPackage, credentials map[string]string) (*responses.KeyTestResponse, error) {
	probeCreds := credentials
	needsStoredEncoding := strings.EqualFold(strings.TrimSpace(pkg.ID), lemlistPackageID) ||
		strings.EqualFold(strings.TrimSpace(pkg.ID), gongPackageID)
	if needsStoredEncoding || credentials["api_key"] != "" || credentials["api_token"] != "" {
		stored, err := storedAPIKey(pkg, credentials)
		if err != nil {
			s.logger.WithError(ctx, err).Info("Provider key test failed")
			return &responses.KeyTestResponse{Ok: false, Success: false, Message: "Key test failed"}, err
		}
		if stored != credentials["api_key"] && stored != credentials["api_token"] {
			probeCreds = make(map[string]string, len(credentials)+1)
			for k, v := range credentials {
				probeCreds[k] = v
			}
			probeCreds["api_key"] = stored
		}
	}
	body, err := s.probeAPIKey(ctx, pkg, probeCreds)
	if errors.Is(err, errKeyTestUnavailable) {
		return &responses.KeyTestResponse{Ok: true, Success: true, Message: "Saved. This provider has no key test."}, err
	}
	if err != nil {
		s.logger.WithError(ctx, err).Info("Provider key test failed")
		message := "Key test failed"
		if pkg.PackageKey == richAPIConnectPackageKey {
			var networkError net.Error
			switch {
			case errors.Is(err, errRichAPIProbeQuota):
				message = "RichAPI credits are exhausted. Top up your balance on RichAPI."
			case errors.Is(err, errRichAPIProbeRateLimit):
				message = "RichAPI rate limit reached. Wait before trying again."
			case errors.Is(err, errProviderRejectedKey):
				message = "RichAPI rejected the saved key. Update it in Integrations."
			case errors.As(err, &networkError) && networkError.Timeout():
				message = "RichAPI took too long to respond. Try again."
			default:
				message = "RichAPI balance check failed. Try again."
			}
		}
		return &responses.KeyTestResponse{Ok: false, Success: false, Message: message}, err
	}
	res := &responses.KeyTestResponse{Ok: true, Success: true, Message: "Key is valid"}
	if pkg.PackageKey == richAPIConnectPackageKey {
		res.Balance = richAPIBalance(body)
	}
	return res, nil
}

// richAPIBalance reads the allowance endpoint's remaining credits and accepts
// older balance payloads saved in package test configurations.
func richAPIBalance(body []byte) *float64 {
	var doc map[string]interface{}
	if json.Unmarshal(body, &doc) != nil {
		return nil
	}
	if remaining, ok := asMap(doc["allowance"])["remaining"].(float64); ok {
		return &remaining
	}
	// Live /api/v1/usage/allowance returns {"plan": ..., "wallet": {"balance": ..., "unit": "credits"}, "spend_limit": ...}.
	walletBal, hasWallet := numericField(asMap(doc["wallet"]), "balance", "remaining", "credits_remaining", "creditsRemaining")
	planRem, hasPlan := numericField(asMap(doc["plan"]), "remaining", "credits_remaining", "creditsRemaining", "balance")
	if hasWallet || hasPlan {
		total := walletBal + planRem
		return &total
	}
	for _, m := range []map[string]interface{}{doc, asMap(doc["data"])} {
		if v, ok := numericField(m, "balance", "credits", "creditsRemaining", "credits_remaining", "remainingCredits"); ok {
			return &v
		}
	}
	return nil
}

func numericField(m map[string]interface{}, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k].(float64); ok {
			return v, true
		}
	}
	return 0, false
}

func asMap(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

// GetKeyDependents lists the columns and schedules in the workspace that use keyID.
// A key outside the workspace is 404, so ids from other workspaces leak nothing.
func (s *service) GetKeyDependents(ctx context.Context, workspaceID, keyID string) (*responses.KeyDependentsResponse, error) {
	if _, err := uuid.Parse(keyID); err != nil {
		return nil, backendErrors.NewNotFoundError("Key not found")
	}
	key, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, keyID, workspaceID)
	if err != nil || key == nil {
		return nil, backendErrors.NewNotFoundError("Key not found")
	}
	columns, schedules, err := s.repo.GetKeyDependents(ctx, workspaceID, keyID)
	if err != nil {
		return nil, fmt.Errorf("get key dependents: %w", err)
	}
	return &responses.KeyDependentsResponse{Columns: columns, Schedules: schedules}, nil
}
