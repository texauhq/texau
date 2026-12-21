package engines

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// RichAPIPackageKey is the ActionPackage.PackageKey identifying the real RichAPI
// execution package (as opposed to the connect-only "richapi" package).
const RichAPIPackageKey = "texau-v3-package"

// richAPINotConnectedValue is cached in Redis for workspaces with no verified RichAPI
// connection, so repeat checks skip the DB entirely (negative caching). Only an
// explicit connect (backend writes the WorkspaceApiKey ID) or an explicit
// disconnect/first-ever DB miss (writes this value) changes the cached result.
const richAPINotConnectedValue = "false"

// IsRichAPIVerified reports whether the workspace has a currently-verified RichAPI
// connection. Never errors — a Redis/DB miss or error is treated as "not verified"
// (fail closed, no discount).
func IsRichAPIVerified(ctx context.Context, redisClient clients.RedisClient, dataManager data.Manager, workspaceID string) bool {
	_, ok := GetVerifiedRichAPIAccountID(ctx, redisClient, dataManager, workspaceID)
	return ok
}

// GetVerifiedRichAPIAccountID returns the WorkspaceApiKey ID for the workspace's
// verified RichAPI connection, and whether one is present. It checks the shared
// "richapi:verified:{workspaceID}" Redis flag first (set by the backend service on
// connect, cleared to richAPINotConnectedValue on disconnect); on a Redis miss it falls
// back to Postgres and caches whatever it finds so subsequent checks skip the DB.
// RichAPI never notifies us of connection changes, so this DB fallback — not a webhook
// — is the only source of truth once the cache misses. Fails closed (ok=false) on any
// error, and on nil dependencies or an empty workspaceID (an empty workspaceID would
// otherwise read/write the single literal key "richapi:verified:", corrupting state
// shared across every caller that hit this path with a missing workspaceID).
func GetVerifiedRichAPIAccountID(ctx context.Context, redisClient clients.RedisClient, dataManager data.Manager, workspaceID string) (string, bool) {
	if redisClient == nil || dataManager == nil || workspaceID == "" {
		return "", false
	}
	key := fmt.Sprintf("richapi:verified:%s", workspaceID)

	var val string
	if err := redisClient.Get(ctx, key, &val); err != nil {
		return "", false
	}
	if val == richAPINotConnectedValue {
		return "", false
	}
	if val != "" {
		return val, true
	}

	// Redis miss - fall back to DB. Only negative-cache a genuine "no connection
	// found" result (gorm.ErrRecordNotFound) - the Redis key has no TTL, so caching
	// "false" for a transient DB error (timeout, connection blip) would permanently
	// mark a truly-connected workspace as disconnected until someone manually clears
	// the key. On any other error, fail closed for this call only and let the next
	// check retry the DB.
	accountID, err := dataManager.GetVerifiedRichAPIWorkspaceKeyID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			_ = redisClient.Set(ctx, key, richAPINotConnectedValue, 0)
		}
		return "", false
	}
	_ = redisClient.Set(ctx, key, accountID, 0)
	return accountID, true
}

// ResolveActionAccount binds hosted services to platform credentials and applies the
// workspace RichAPI override only on self-hosted installs. A nonempty credentialPackageID
// indicates that RichAPI bills the workspace key directly.
func ResolveActionAccount(
	ctx context.Context,
	redisClient clients.RedisClient,
	dataManager data.Manager,
	config *entities.Config,
	credentials *CredentialsHelper,
	workspaceID string,
	actionPackage *entities.ActionPackage,
	node *entities.Node,
) (*entities.Node, string, error) {
	if config == nil || !config.Features.PlatformProvidersEnabled {
		return ResolveRichAPIAccountOverride(ctx, redisClient, dataManager, workspaceID, actionPackage, node)
	}
	if actionPackage == nil || node == nil || node.ColumnConfig == nil ||
		(!actionPackage.IsTexauProvided && actionPackage.PackageKey != RichAPIPackageKey) {
		return node, "", nil
	}
	accountID, err := credentials.platformAccountID(ctx, config.TexauOrganizationID, actionPackage.ID)
	if err != nil {
		return node, "", err
	}
	nodeCopy := *node
	columnConfig := *node.ColumnConfig
	columnConfig.AccountID = accountID
	nodeCopy.ColumnConfig = &columnConfig
	return &nodeCopy, "", nil
}

// ResolveRichAPIAccountOverride binds a RichAPI execution action to the workspace's
// verified connect-only account. The returned package ID is the credential binding.
func ResolveRichAPIAccountOverride(
	ctx context.Context,
	redisClient clients.RedisClient,
	dataManager data.Manager,
	workspaceID string,
	actionPackage *entities.ActionPackage,
	node *entities.Node,
) (resolvedNode *entities.Node, credentialPackageID string, err error) {
	if actionPackage == nil || actionPackage.PackageKey != RichAPIPackageKey || node == nil || node.ColumnConfig == nil {
		return node, "", nil
	}
	if workspaceID == "" || dataManager == nil {
		return node, "", fmt.Errorf("%s workspace connection unavailable", data.RichAPINotConnectedPrefix)
	}
	account, err := dataManager.GetActiveRichAPIWorkspaceKey(ctx, workspaceID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// If a formerly verified account was revoked, stop instead of switching
		// credentials while the connection is still selected.
		if redisClient != nil {
			var cachedID string
			if redisClient.Get(ctx, fmt.Sprintf("richapi:verified:%s", workspaceID), &cachedID) == nil &&
				cachedID != "" && cachedID != richAPINotConnectedValue {
				return node, "", fmt.Errorf("%s reconnect the RichAPI key in workspace integrations", data.RichAPINotConnectedPrefix)
			}
		}
		return node, "", nil
	}
	if err != nil {
		return node, "", fmt.Errorf("could not check the workspace RichAPI connection: %w", err)
	}
	if account == nil || account.ID == "" || account.PackageID == "" {
		return node, "", fmt.Errorf("%s workspace connection unavailable", data.RichAPINotConnectedPrefix)
	}
	if account.VerificationStatus == nil || *account.VerificationStatus != "verified" {
		return node, "", fmt.Errorf("%s reconnect the RichAPI key in workspace integrations", data.RichAPIInvalidKeyPrefix)
	}
	nodeCopy := *node
	columnConfig := *node.ColumnConfig
	columnConfig.AccountID = account.ID
	nodeCopy.ColumnConfig = &columnConfig
	return &nodeCopy, account.PackageID, nil
}
