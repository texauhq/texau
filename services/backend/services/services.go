package services

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/openai"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
	"github.com/texauhq/texau-v3-workflows/pkg/semantic_formatter"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/producer"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// service implements Service interface
type service struct {
	config *entities.Config
	// agentLockGateOnce builds agentLockGate (see agent_table_lock.go) on first use.
	agentLockGateOnce sync.Once
	agentLockGate     *agentLockGate
	// autoTriggerRuns counts the auto-triggered runs started in the background
	// (runAutoTriggerAsync), so tests can wait for them to end.
	autoTriggerRuns       sync.WaitGroup
	repo                  data.RepositoryManager
	logger                *clients.Logger
	clerkClient           *clients.ClerkClient
	runTableFn            func(ctx context.Context, tableID, userID, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error) // test seam for synchronous /enrich
	eventProducer         producer.EventProducer
	s3Client              clients.S3Client
	gateway               *gateway.Gateway
	schedulerClient       SchedulerClient
	secretsManagerClient  secretsmanager.Client
	redisClient           clients.RedisClient
	postHogClient         posthog.Client
	openAIClient          *clients.OpenAIClient
	qdrantClient          clients.QdrantClient
	pkgOpenAIClient       *openai.Client
	composioClient        composio.Client
	adminHTTPClient       *http.Client
	integrationHTTPClient *http.Client
	sitemapHTTPClient     *http.Client
	releaseLister         clients.ReleaseLister
	aiProviderFactory     ai.ProviderFactory // test seam for getAIProvider

	// clerkJWKSMu guards clerkJWKSCache, which holds the JWKS of the configured
	// Clerk issuer so token verification does not fetch it on every request.
	clerkJWKSMu    sync.RWMutex
	clerkJWKSCache map[string]*clerkJWKSCacheEntry
	// clerkJWKSLastRefresh is when a kid miss last forced a JWKS refetch.
	clerkJWKSLastRefresh time.Time

	// notifEventTypes caches the registered event types for notification feed queries.
	// Populated via SetNotificationRegistry from main.go after FX wiring so the large
	// NewService signature does not need an additional parameter.
	notifEventTypes []string

	// webhookRateLimiters holds one *rate.Limiter per incoming webhook endpoint ID
	webhookRateLimiters sync.Map

	// webhookBatcher coalesces per-event table runs (see webhook_run_batcher.go)
	webhookBatcherOnce sync.Once
	webhookBatcher     *webhookRunBatcher

	// crmSyncSvc lazily initializes the HubSpot two-way CRM sync service.
	crmSyncOnce sync.Once
	crmSyncSvc  *CRMSyncService
}

// NewService creates a single service instance for all business logic
func NewService(
	config *entities.Config,
	repo data.RepositoryManager,
	logger *clients.Logger,
	clerkClient *clients.ClerkClient,
	eventProducer producer.EventProducer,
	s3Client clients.S3Client,
	gateway *gateway.Gateway,
	schedulerClient SchedulerClient,
	secretsManagerClient secretsmanager.Client,
	redisClient clients.RedisClient,
	postHogClient posthog.Client,
	qdrantClient clients.QdrantClient,
	pkgOpenAIClient *openai.Client,
) Service {
	// Initialize OpenAI client for sample data generation
	var openAIClient *clients.OpenAIClient
	if config.OpenAIAPIKey != "" {
		openAIClient = clients.NewOpenAIClient(config.OpenAIAPIKey, config.OpenAIModel)
	}

	// Initialize Composio client when COMPOSIO_API_KEY is configured (nil otherwise).
	var composioClient composio.Client
	if config != nil && strings.TrimSpace(config.ComposioAPIKey) != "" {
		composioBaseURL, cErr := qamock.ResolveComposioBaseURL(config.ComposioBaseURL, config.QAMockProviderURL, config.QAMockSkipHosts, config.AppEnv)
		if cErr != nil {
			if logger != nil {
				logger.WithError(context.Background(), cErr).Error("Invalid QA mock config for Composio client; refusing to initialize")
			}
		} else {
			composioClient = composio.NewClient(composio.Config{
				APIKey:  config.ComposioAPIKey,
				BaseURL: composioBaseURL,
			})
		}
	}

	svc := &service{
		config:               config,
		repo:                 repo,
		logger:               logger,
		clerkClient:          clerkClient,
		eventProducer:        eventProducer,
		s3Client:             s3Client,
		gateway:              gateway,
		schedulerClient:      schedulerClient,
		secretsManagerClient: secretsManagerClient,
		redisClient:          redisClient,
		postHogClient:        postHogClient,
		openAIClient:         openAIClient,
		qdrantClient:         qdrantClient,
		pkgOpenAIClient:      pkgOpenAIClient,
		composioClient:       composioClient,
		releaseLister:        clients.NewGitHubReleases(),
	}
	svc.initAdminHTTPClient()
	return svc
}

// ==================== USER OPERATIONS ====================

func (s *service) GetUserDataWithWorkspaces(ctx context.Context, userID string) (*responses.GetMeResponse, error) {
	user, err := s.repo.GetUserByIDWithWorkspaces(ctx, userID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get user data with workspaces")
		return nil, fmt.Errorf("failed to get user data: %w", err)
	}

	// Safety net: an interrupted sign-up, a declined or expired invite, or a deleted workspace
	// leaves a user without a workspace. This read is the first reliable point to catch it.
	if user, err = s.repairMissingWorkspace(ctx, user); err != nil {
		return nil, err
	}

	// Get all workspace IDs
	workspaceIDs := make([]string, 0, len(user.Members))
	for _, member := range user.Members {
		if member.Workspace != nil {
			workspaceIDs = append(workspaceIDs, member.Workspace.ID)
		}
	}

	// Batch fetch all subscriptions
	subscriptions, err := s.repo.GetSubscriptionsByWorkspaceIDs(ctx, workspaceIDs)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get subscriptions")
		subscriptions = make(map[string]*models.Subscription)
	} else {
		subscriptions = s.repairMissingSubscriptions(ctx, user, subscriptions)
	}

	// Collect all plan IDs for batch fetch
	planIDs := make([]string, 0)
	for _, subscription := range subscriptions {
		if subscription != nil && subscription.PlanId != nil {
			planIDs = append(planIDs, *subscription.PlanId)
		}
	}

	// Batch fetch all entitlements
	entitlements, err := s.repo.GetPlanWorkspaceEntitlementsByPlanIDs(ctx, planIDs)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get entitlements")
		entitlements = make(map[string]*models.PlanWorkspaceEntitlement)
	}

	// Transform members to workspace responses
	workspaceResponses := make([]responses.SimpleWorkspaceResponse, 0, len(user.Members))
	for _, member := range user.Members {
		if member.Workspace == nil {
			continue
		}

		// Check if workspace has subscription
		subscription, hasSubscription := subscriptions[member.Workspace.ID]
		if !hasSubscription || subscription == nil || subscription.PlanId == nil {
			continue // Skip workspaces without subscriptions
		}

		// Check if plan has entitlements
		entitlement, hasEntitlement := entitlements[*subscription.PlanId]
		if !hasEntitlement || entitlement == nil {
			continue // Skip workspaces without entitlements
		}

		// Build workspace response
		workspaceResp := responses.SimpleWorkspaceResponse{
			ID:             member.Workspace.ID,
			Name:           member.Workspace.Name,
			Slug:           member.Workspace.Slug,
			OrganizationID: member.Workspace.OrgID,
			MemberID:       member.ID,
			Role:           string(member.Role),
			IsReadOnly:     member.Workspace.IsReadOnly,
			ReadOnlyReason: derefString(member.Workspace.ReadOnlyReason),
		}

		// Convert entitlement to map
		entitlementsMap := map[string]interface{}{
			"totalLiveTables":       entitlement.TotalLiveTables,
			"rowsPerTable":          entitlement.RowsPerTable,
			"integrationsStandard":  entitlement.IntegrationsStandard,
			"integrationsPremium":   entitlement.IntegrationsPremium,
			"crmSyncDirection":      entitlement.CrmSyncDirection,
			"crmSyncSchedule":       entitlement.CrmSyncSchedule,
			"outboundSyncDirection": entitlement.OutboundSyncDirection,
			"webhooksEnabled":       entitlement.WebhooksEnabled,
			"httpApiEnabled":        entitlement.HTTPAPIEnabled,
			"schedulingInterval":    entitlement.SchedulingInterval,
			"aiModelsStandard":      entitlement.AIModelsStandard,
			"aiModelsPremium":       entitlement.AIModelsPremium,
			"enrichmentsStandard":   entitlement.EnrichmentsStandard,
			"enrichmentsPremium":    entitlement.EnrichmentsPremium,
			"supportLevel":          entitlement.SupportLevel,
			"migrationSupport":      entitlement.MigrationSupport,
		}
		if entitlement.TotalMembers != nil {
			entitlementsMap["totalMembers"] = *entitlement.TotalMembers
		}
		if entitlement.WebhookCreditCost != nil {
			entitlementsMap["webhookCreditCost"] = *entitlement.WebhookCreditCost
		}
		if entitlement.HTTPAPICreditCost != nil {
			entitlementsMap["httpApiCreditCost"] = *entitlement.HTTPAPICreditCost
		}
		workspaceResp.Entitlements = entitlementsMap
		workspaceResponses = append(workspaceResponses, workspaceResp)
	}

	return &responses.GetMeResponse{
		Message: "User Found Successfully",
		Data: responses.UserDataResponse{
			ID:              user.ID,
			Email:           user.Email,
			FirstName:       user.FirstName,
			LastName:        user.LastName,
			IsOnboarded:     user.IsOnboarded,
			EmailVerified:   user.EmailVerifiedAt != nil,
			IsPlatformAdmin: user.IsPlatformAdmin(),
			Workspace:       workspaceResponses,
		},
	}, nil
}

func (s *service) UpdateUser(ctx context.Context, userID string, firstName string, lastName string, isOnboarded bool, onboardingAnswers map[string]interface{}) error {
	if err := s.repo.UpdateUser(ctx, userID, firstName, lastName, isOnboarded, onboardingAnswers); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update user")
		return fmt.Errorf("failed to update user: %w", err)
	}
	return nil
}

// GetPendingInvites lists the invites the user can still accept and then use. An invite to a
// workspace that is deleted or has no plan is left out: /users/me would hide that workspace.
func (s *service) GetPendingInvites(ctx context.Context, email string) ([]models.WorkspaceInvite, error) {
	// Local addresses are not verified. Listing by email would hand the invite
	// id to anyone who signed up as that address. Acceptance uses a separate
	// secret, read from the invite link.
	if s.unverifiedLocalEmail() {
		return []models.WorkspaceInvite{}, nil
	}
	invites, err := s.repo.GetPendingInvitesByEmail(ctx, email)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get pending invites")
		return nil, fmt.Errorf("failed to get pending invites: %w", err)
	}
	if len(invites) == 0 {
		return invites, nil
	}

	workspaceIDs := make([]string, 0, len(invites))
	for _, invite := range invites {
		workspaceIDs = append(workspaceIDs, invite.WorkspaceID)
	}
	usable, err := s.workspacesWithPlan(ctx, workspaceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to check the plans of invited workspaces: %w", err)
	}
	open := make([]models.WorkspaceInvite, 0, len(invites))
	for _, invite := range invites {
		if usable[invite.WorkspaceID] && (invite.Workspace == nil || invite.Workspace.DeletedAt == nil) {
			open = append(open, invite)
		}
	}
	return open, nil
}

func (s *service) GetWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	workspaces, err := s.repo.GetWorkspacesByUserId(ctx, userID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspaces for user")
		return nil, fmt.Errorf("failed to get workspaces: %w", err)
	}
	return workspaces, nil
}

func (s *service) GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]models.Workspace, error) {
	if orgID == "" {
		return nil, fmt.Errorf("organization ID cannot be empty")
	}
	workspacesInterface, err := s.repo.GetWorkspacesByOrganization(ctx, orgID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspaces by organization")
		return nil, fmt.Errorf("failed to get workspaces by organization: %w", err)
	}

	workspaces := make([]models.Workspace, len(workspacesInterface))
	for i, ws := range workspacesInterface {
		if workspace, ok := ws.(models.Workspace); ok {
			workspaces[i] = workspace
		} else {
			return nil, fmt.Errorf("failed to convert workspace to models.Workspace: got type %T", ws)
		}
	}
	return workspaces, nil
}

// GetAvailableWorkspaces lists the workspaces /users/me offers to join through the company domain.
// It is empty for someone who already belongs to a workspace.
func (s *service) GetAvailableWorkspaces(ctx context.Context, userID string) ([]models.Workspace, error) {
	user, err := s.userWithoutWorkspace(ctx, userID)
	if err != nil || user == nil {
		return nil, err
	}
	return s.joinableWorkspaces(ctx, user)
}

// userWithoutWorkspace returns nil when the user belongs to a workspace or does not exist, and
// always on installs with local sign-in, where nobody joins through a domain.
func (s *service) userWithoutWorkspace(ctx context.Context, userID string) (*models.User, error) {
	if s.unverifiedLocalEmail() {
		return nil, nil
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, nil
	}
	live, _, err := s.findWorkspace(ctx, userID, false)
	if err != nil || live != nil {
		return nil, err
	}
	return user, nil
}

// ==================== CLERK AUTH OPERATIONS ====================

// ClerkTokenClaims represents Clerk JWT token claims
type ClerkTokenClaims struct {
	Sub             string `json:"sub"` // Clerk user ID
	AuthorizedParty string `json:"azp"`
	jwt.RegisteredClaims
}

// JWKS structures for Clerk public keys
type JWKS struct {
	Keys []JWK `json:"keys"`
}

type JWK struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// clerkJWKSCacheTTL is how long a fetched JWKS stays usable before it is refetched.
const clerkJWKSCacheTTL = 15 * time.Minute

// clerkJWKSRefreshInterval is the minimum gap between refetches forced by an
// unknown kid, so tokens with made-up kids cannot flood the Clerk endpoint.
const clerkJWKSRefreshInterval = time.Minute

type clerkJWKSCacheEntry struct {
	jwks      *JWKS
	expiresAt time.Time
}

// cachedClerkJWKS returns the cached JWKS for the issuer if it has not expired
func (s *service) cachedClerkJWKS(issuer string) *JWKS {
	s.clerkJWKSMu.RLock()
	defer s.clerkJWKSMu.RUnlock()

	entry, ok := s.clerkJWKSCache[issuer]
	if !ok || time.Now().After(entry.expiresAt) {
		return nil
	}

	return entry.jwks
}

// dropClerkJWKSForRefresh clears the cached JWKS after an unknown kid, so the next
// fetch picks up rotated keys. It returns false when a refresh ran too recently.
func (s *service) dropClerkJWKSForRefresh(issuer string) bool {
	s.clerkJWKSMu.Lock()
	defer s.clerkJWKSMu.Unlock()

	if time.Since(s.clerkJWKSLastRefresh) < clerkJWKSRefreshInterval {
		return false
	}
	s.clerkJWKSLastRefresh = time.Now()
	delete(s.clerkJWKSCache, issuer)
	return true
}

// storeClerkJWKS caches the JWKS against the issuer it was fetched from
func (s *service) storeClerkJWKS(issuer string, jwks *JWKS) {
	s.clerkJWKSMu.Lock()
	defer s.clerkJWKSMu.Unlock()

	if s.clerkJWKSCache == nil {
		s.clerkJWKSCache = make(map[string]*clerkJWKSCacheEntry)
	}
	s.clerkJWKSCache[issuer] = &clerkJWKSCacheEntry{
		jwks:      jwks,
		expiresAt: time.Now().Add(clerkJWKSCacheTTL),
	}
}

// fetchClerkJWKS fetches the public keys from Clerk's JWKS endpoint
func (s *service) fetchClerkJWKS(ctx context.Context, issuer string) (*JWKS, error) {
	if cached := s.cachedClerkJWKS(issuer); cached != nil {
		return cached, nil
	}

	jwksURL := fmt.Sprintf("%s/.well-known/jwks.json", issuer)

	req, err := http.NewRequestWithContext(ctx, "GET", jwksURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create JWKS request: %w", err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch JWKS: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JWKS endpoint returned status %d", resp.StatusCode)
	}

	var jwks JWKS
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return nil, fmt.Errorf("failed to decode JWKS: %w", err)
	}

	s.storeClerkJWKS(issuer, &jwks)

	return &jwks, nil
}

// getPublicKeyFromJWKS retrieves the public key for a given kid
func (s *service) getPublicKeyFromJWKS(jwks *JWKS, kid string) (*rsa.PublicKey, error) {
	for _, key := range jwks.Keys {
		if key.Kid == kid {
			// Decode n (modulus)
			nBytes, err := base64.RawURLEncoding.DecodeString(key.N)
			if err != nil {
				return nil, fmt.Errorf("failed to decode modulus: %w", err)
			}

			// Decode e (exponent)
			eBytes, err := base64.RawURLEncoding.DecodeString(key.E)
			if err != nil {
				return nil, fmt.Errorf("failed to decode exponent: %w", err)
			}

			// Convert exponent bytes to int
			var eInt int
			for _, b := range eBytes {
				eInt = eInt<<8 + int(b)
			}

			// Create RSA public key
			publicKey := &rsa.PublicKey{
				N: new(big.Int).SetBytes(nBytes),
				E: eInt,
			}

			return publicKey, nil
		}
	}

	return nil, fmt.Errorf("key with kid %s not found", kid)
}

// errClerkKeysUnavailable means the token could not be checked because Clerk's public keys could
// not be fetched. The token itself may be valid.
var errClerkKeysUnavailable = errors.New("failed to fetch JWKS")

// VerifyClerkToken verifies and parses a Clerk JWT token
func (s *service) VerifyClerkToken(ctx context.Context, tokenString string) (string, error) {
	clerkIssuer := s.config.ClerkIssuer

	// Parse token to extract header
	token, err := jwt.ParseWithClaims(tokenString, &ClerkTokenClaims{}, func(token *jwt.Token) (interface{}, error) {
		// Verify signing method is RS256
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}

		// Get issuer from claims to construct JWKS URL
		claims, ok := token.Claims.(*ClerkTokenClaims)
		if !ok {
			return nil, fmt.Errorf("invalid token claims")
		}

		// The claims are decoded before the signature is checked, so the issuer is
		// still attacker controlled here. Only the configured Clerk instance may
		// ever decide which key material this token is verified against.
		if clerkIssuer == "" {
			return nil, fmt.Errorf("clerk issuer is not configured")
		}
		if claims.Issuer != clerkIssuer {
			return nil, fmt.Errorf("unexpected token issuer: %s", claims.Issuer)
		}

		// Fetch JWKS from Clerk
		jwks, err := s.fetchClerkJWKS(ctx, clerkIssuer)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errClerkKeysUnavailable, err)
		}

		// Get kid from token header
		kid, ok := token.Header["kid"].(string)
		if !ok {
			return nil, fmt.Errorf("kid not found in token header")
		}

		// Get public key for this kid
		publicKey, err := s.getPublicKeyFromJWKS(jwks, kid)
		if err != nil && s.dropClerkJWKSForRefresh(clerkIssuer) {
			// Clerk may have rotated its keys since the JWKS was cached.
			if jwks, err = s.fetchClerkJWKS(ctx, clerkIssuer); err != nil {
				return nil, fmt.Errorf("%w: %w", errClerkKeysUnavailable, err)
			}
			publicKey, err = s.getPublicKeyFromJWKS(jwks, kid)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get public key: %w", err)
		}

		return publicKey, nil
	},
		jwt.WithIssuer(clerkIssuer),
		jwt.WithExpirationRequired(),
	)

	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to parse Clerk token")
		return "", fmt.Errorf("invalid clerk token: %w", err)
	}

	claims, ok := token.Claims.(*ClerkTokenClaims)
	if !ok || !token.Valid {
		return "", fmt.Errorf("invalid clerk token claims")
	}

	if headerType, _ := token.Header["typ"].(string); headerType != "JWT" {
		return "", fmt.Errorf("invalid clerk token type")
	}
	if strings.TrimSpace(claims.Sub) == "" {
		return "", fmt.Errorf("clerk token subject is required")
	}
	if expected := strings.TrimSpace(os.Getenv("CLERK_AUDIENCE")); expected != "" && !slices.Contains(claims.Audience, expected) {
		return "", fmt.Errorf("invalid clerk token audience")
	}
	if configured := strings.TrimSpace(os.Getenv("CLERK_AUTHORIZED_PARTIES")); configured != "" {
		allowed := slices.ContainsFunc(strings.Split(configured, ","), func(party string) bool {
			return claims.AuthorizedParty != "" && claims.AuthorizedParty == strings.TrimSpace(party)
		})
		if !allowed {
			return "", fmt.Errorf("invalid clerk token authorized party")
		}
	}
	return claims.Sub, nil
}

func (s *service) HandleClerkWebhook(ctx context.Context, eventType string, data map[string]interface{}) error {
	switch eventType {
	case "session.created":
		clerkUserID, ok := data["user_id"].(string)
		if !ok {
			return fmt.Errorf("invalid user_id in webhook data")
		}
		if err := s.repo.UpdateUserLastLogin(ctx, clerkUserID); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to update user last login")
			return fmt.Errorf("failed to update user last login: %w", err)
		}

		// Track Signed In event in PostHog
		user, err := s.repo.GetUserByClerkID(ctx, clerkUserID)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to get user for Signed In tracking")
		} else {
			if user != nil {
				// Get user's primary workspace for grouping
				workspaces, err := s.repo.GetWorkspacesByUserId(ctx, user.ID)
				if err == nil && len(workspaces) > 0 {
					userName := user.FirstName + " " + user.LastName
					if err := s.TrackSignedIn(ctx, user.ID, userName, user.Email, workspaces[0].ID); err != nil {
						s.logger.WithError(ctx, err).Warn("Failed to track Signed In event")
					}
				}
			} else {
				s.logger.Error(ctx, fmt.Sprintf("user not found with clerkUserId: %s", clerkUserID))
			}
		}

	case "session.removed":
		clerkUserID, ok := data["user_id"].(string)
		if !ok {
			s.logger.WithContext(ctx).Warn("Invalid user_id in session.removed webhook")
			return nil // Don't fail webhook processing
		}

		// Track Signed Out event in PostHog
		user, err := s.repo.GetUserByClerkID(ctx, clerkUserID)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to get user for Signed Out tracking")
		} else {
			if user != nil {
				// Get user's primary workspace for context
				workspaces, err := s.repo.GetWorkspacesByUserId(ctx, user.ID)
				if err == nil && len(workspaces) > 0 {
					userName := user.FirstName + " " + user.LastName
					if err := s.TrackSignedOut(ctx, user.ID, userName, workspaces[0].ID); err != nil {
						s.logger.WithError(ctx, err).Warn("Failed to track Signed Out event")
					}
				}
			} else {
				s.logger.Error(ctx, fmt.Sprintf("user not found with clerkUserId: %s", clerkUserID))
			}
		}

	case "user.updated":
		clerkUserID, ok := data["id"].(string)
		if !ok {
			return fmt.Errorf("invalid id in webhook data")
		}
		firstName, _ := data["first_name"].(string)
		lastName, _ := data["last_name"].(string)

		if err := s.repo.UpdateUserByClerkID(ctx, clerkUserID, firstName, lastName); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to update user")
			return fmt.Errorf("failed to update user: %w", err)
		}
		// The user sync above is stored first. The ban mirror is a separate statement whose
		// failure (for example migration 0037 not applied yet) must never fail the webhook:
		// Clerk would retry and could disable the endpoint. It runs before the email sync so a
		// failed email write cannot hold back a ban, and because it records the event time
		// that the email sync is ordered by.
		s.mirrorClerkBan(ctx, clerkUserID, data)
		if err := s.syncClerkPrimaryEmail(ctx, clerkUserID, data); err != nil {
			return err
		}

	case "user.deleted":
		clerkUserID, ok := data["id"].(string)
		if !ok {
			return fmt.Errorf("invalid id in webhook data")
		}
		if err := s.SoftDeleteUserByClerkID(ctx, clerkUserID); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to soft delete user")
			return fmt.Errorf("failed to soft delete user: %w", err)
		}

	default:
		s.logger.WithContext(ctx).Warn("Unhandled webhook event type: " + eventType)
	}

	return nil
}

// syncClerkPrimaryEmail copies a changed, verified primary email from a Clerk user.updated event
// to the users table. Events without email data, an unverified address, an unchanged address and
// an address another user already owns leave the row alone (the last is logged, not retried). So
// do a deleted user, whose row keeps a tombstone address, and an event older than the last one
// applied: Clerk sends several user.updated events for one email change and retries failed ones.
func (s *service) syncClerkPrimaryEmail(ctx context.Context, clerkUserID string, payload map[string]interface{}) error {
	primaryID, _ := payload["primary_email_address_id"].(string)
	addresses, _ := payload["email_addresses"].([]interface{})
	email := ""
	for _, a := range addresses {
		addr, _ := a.(map[string]interface{})
		if id, _ := addr["id"].(string); id == "" || id != primaryID {
			continue
		}
		if v, _ := addr["verification"].(map[string]interface{}); v["status"] == "verified" {
			email, _ = addr["email_address"].(string)
		}
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil
	}
	user, err := s.repo.GetUserByClerkID(ctx, clerkUserID)
	if err != nil {
		return fmt.Errorf("failed to load user for email sync: %w", err)
	}
	if user == nil || user.DeletedAt != nil || strings.EqualFold(user.Email, email) {
		return nil
	}
	eventAt, _ := clerkEventTime(payload["updated_at"]) // zero when missing: not ordered
	if err := s.repo.UpdateUserEmailFromClerk(ctx, user.ID, email, time.Now(), eventAt); err != nil {
		if errors.Is(err, data.ErrUserEmailTaken) {
			s.logger.WithFields(ctx, map[string]interface{}{"clerk_user_id": clerkUserID}).Warn("Clerk email change skipped: address belongs to another user")
			return nil
		}
		return fmt.Errorf("failed to update user email: %w", err)
	}
	return nil
}

// mirrorClerkBan mirrors a Clerk ban as user status SUSPENDED, which personal access token
// authentication and session auth refuse. Only "banned" counts: a Clerk lock (too many failed
// sign-ins) is temporary and does not change the status. Lifting the ban undoes only a
// suspension this mirror made, restoring the status it replaced; a user suspended for another
// reason, or deleted, stays suspended. Events are ordered by Clerk's updated_at: one older
// than the last applied is ignored. An unban without updated_at is not applied; a ban without
// it is applied as of now. Errors are logged (ids and SQLSTATE only) and not returned.
func (s *service) mirrorClerkBan(ctx context.Context, clerkUserID string, data map[string]interface{}) {
	banned, ok := data["banned"].(bool)
	if !ok {
		return
	}
	eventAt, hasTime := clerkEventTime(data["updated_at"])
	if !hasTime {
		if !banned {
			s.logger.WithFields(ctx, map[string]interface{}{"clerk_user_id": clerkUserID}).
				Warn("Clerk unban without updated_at not applied")
			return
		}
		eventAt = time.Now()
	}
	if err := s.repo.ApplyClerkBan(ctx, clerkUserID, banned, eventAt); err != nil {
		fields := map[string]interface{}{"clerk_user_id": clerkUserID, "banned": banned}
		var pgErr interface{ SQLState() string }
		if errors.As(err, &pgErr) {
			fields["sqlstate"] = pgErr.SQLState()
		}
		s.logger.WithFields(ctx, fields).Warn("Clerk ban mirror failed; webhook still accepted")
	}
}

// clerkEventTime reads Clerk's updated_at (epoch milliseconds).
func clerkEventTime(v interface{}) (time.Time, bool) {
	var ms int64
	switch n := v.(type) {
	case float64:
		ms = int64(n)
	case int64:
		ms = n
	case int:
		ms = int64(n)
	case json.Number:
		parsed, err := n.Int64()
		if err != nil {
			return time.Time{}, false
		}
		ms = parsed
	default:
		return time.Time{}, false
	}
	if ms <= 0 {
		return time.Time{}, false
	}
	return time.UnixMilli(ms).UTC(), true
}

// Helper function to split email
func splitEmail(email string) []string {
	result := []string{}
	atIndex := -1
	for i, c := range email {
		if c == '@' {
			atIndex = i
			break
		}
	}
	if atIndex > 0 && atIndex < len(email)-1 {
		result = append(result, email[:atIndex])
		result = append(result, email[atIndex+1:])
	}
	return result
}

// ==================== TABLE OPERATIONS ====================

func (s *service) withTableQuotaLock(ctx context.Context, workspaceID string, fn func(txCtx context.Context) error) error {
	if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		// Force a quota re-check inside the transaction and bypass any cached entitlement
		// loaded earlier in request middleware. This guarantees the check reads with lock.
		quotaCtx := context.WithValue(txCtx, contextkeys.WorkspaceEntitlement, (*models.WorkspaceEntitlement)(nil))
		if err := s.CheckTableQuota(quotaCtx, workspaceID); err != nil {
			return backendErrors.NewDomainError(backendErrors.CodeQuotaExceeded, err.Error(), http.StatusForbidden, nil)
		}

		return fn(txCtx)
	}); err != nil {
		return err
	}
	return nil
}

const maxTablesPerWorkbook = 10

func (s *service) createTableRecord(ctx context.Context, table *models.TableInstance) error {
	// Enforce workbook ownership and the per-workbook table limit when the table belongs to a workbook.
	if table.WorkbookID != nil && *table.WorkbookID != "" {
		// GetWorkbooksByIDs reads through the transaction in ctx, so a workbook created
		// earlier in the same transaction (CreateWorkbook with a default table) is visible.
		workbooks, err := s.repo.GetWorkbooksByIDs(ctx, []string{*table.WorkbookID}, table.WorkspaceID)
		if err != nil {
			return fmt.Errorf("failed to verify workbook: %w", err)
		}
		if len(workbooks) == 0 {
			return backendErrors.NewNotFoundError("workbook not found")
		}
		existing, err := s.repo.GetTablesInWorkbook(ctx, *table.WorkbookID)
		if err != nil {
			return fmt.Errorf("failed to check workbook table count: %w", err)
		}
		if len(existing) >= maxTablesPerWorkbook {
			return backendErrors.NewDomainError(
				backendErrors.CodeQuotaExceeded,
				fmt.Sprintf("Workbook has reached the maximum limit of %d tables.", maxTablesPerWorkbook),
				http.StatusForbidden,
				nil,
			)
		}
	}

	// Generate unique table name if the provided name already exists.
	table.Name = s.repo.GenerateUniqueTableName(ctx, table.WorkspaceID, table.WorkbookID, table.Name)

	if err := s.repo.CreateTable(ctx, table); err != nil {
		var workbookID string
		if table.WorkbookID != nil {
			workbookID = *table.WorkbookID
		}
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":     table.ID,
			"table_name":   table.Name,
			"workspace_id": table.WorkspaceID,
			"workbook_id":  workbookID,
		}).Error("Failed to create table")
		return fmt.Errorf("failed to create table: %w", err)
	}
	return nil
}

func (s *service) createTableWithQuota(ctx context.Context, table *models.TableInstance) error {
	return s.withTableQuotaLock(ctx, table.WorkspaceID, func(txCtx context.Context) error {
		return s.createTableRecord(txCtx, table)
	})
}

func (s *service) CreateTable(ctx context.Context, table *models.TableInstance) error {
	if table.WorkbookID != nil && *table.WorkbookID != "" && table.CreatedByUserID != nil && *table.CreatedByUserID != "" {
		if err := s.requireWorkbookRoleIfRestricted(ctx, *table.WorkbookID, table.WorkspaceID, *table.CreatedByUserID, models.WorkspaceRoleEditor); err != nil {
			return err
		}
	}
	if err := s.createTableWithQuota(ctx, table); err != nil {
		return err
	}

	workspace, _ := s.repo.GetWorkspaceByID(ctx, table.WorkspaceID)
	details := map[string]interface{}{"workspaceID": table.WorkspaceID, "tableID": table.ID, "tableName": table.Name}
	message := fmt.Sprintf("Table %s was created in Workspace %s ", table.Name, workspace.Name)
	source := userAuditSource(ctx)
	auditLog := models.AuditLog{
		CreatedAt:   time.Now(),
		WorkspaceID: &table.WorkspaceID,
		EventType:   models.EventTypeWorkspaceUpdation,
		Details:     details,
		Message:     &message,
		Source:      &source,
		SourceIP:    stringPtr(clientIPFromContext(ctx)),
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log")
	}

	// Track table creation event in PostHog (async)
	if table.CreatedByUserID != nil {
		columnCount := len(table.Columns)
		tableType := "workflow" // Default table type
		go func() {
			if err := s.TrackTableCreated(context.Background(), *table.CreatedByUserID, table.WorkspaceID, table.ID, tableType, columnCount); err != nil {
				s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"user_id":      *table.CreatedByUserID,
					"workspace_id": table.WorkspaceID,
					"table_id":     table.ID,
				}).Warn("Failed to track table created event")
			}
		}()
	}

	return nil
}

// getWorkspaceEntitlement returns the workspace entitlement for workspaceID.
// It checks the Go context first (populated by LoadEntitlement middleware for HTTP requests)
// to avoid a repeated DB query within the same request. Falls back to the DB for background
// tasks (consumers, scheduled jobs) where no middleware context is present.
func (s *service) getWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	if ent, ok := ctx.Value(contextkeys.WorkspaceEntitlement).(*models.WorkspaceEntitlement); ok && ent != nil {
		return ent, nil
	}
	return s.repo.GetWorkspaceEntitlement(ctx, workspaceID)
}

// CheckTableQuota validates if the workspace can create a new table
// This checks both the active table limit and the total table limit (active + draft)
func (s *service) CheckTableQuota(ctx context.Context, workspaceID string) error {
	return s.checkTableCapacity(ctx, workspaceID, 1)
}

// checkTableCapacity fails unless the workspace has room for n more tables.
func (s *service) checkTableCapacity(ctx context.Context, workspaceID string, n int) error {
	const maxTableMultiplier = 3

	// Get workspace entitlements
	entitlement, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspace entitlement")
		return fmt.Errorf("unable to verify workspace plan: %w", err)
	}
	if entitlement == nil {
		return fmt.Errorf("unable to verify workspace plan: entitlement not found")
	}
	if entitlement.IsSelfHost() {
		return nil
	}

	// Unlimited tables when Enterprise has no MaxTotalTables cap.
	if entitlement.MaxTotalTables == nil && entitlement.PlanKey == "enterprise_plan" {
		return nil
	}

	totalLiveTables := entitlement.TotalLiveTables

	// Check cumulative table count (active + draft)
	cumulativeTableCount, err := s.repo.GetWorkspaceTableCount(ctx, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get cumulative table count")
		return fmt.Errorf("failed to check quota: %w", err)
	}

	maxTotalTables := maxTableMultiplier * totalLiveTables
	if entitlement.MaxTotalTables != nil {
		maxTotalTables = *entitlement.MaxTotalTables
	}

	if cumulativeTableCount+int64(n) > int64(maxTotalTables) {
		return fmt.Errorf("you have reached your total table limit (%d/%d). Please upgrade your plan to add more tables",
			cumulativeTableCount, maxTotalTables)
	}

	return nil
}

// CheckWorkbookQuota validates if the workspace can create a new workbook.
// Uses TotalDraftTables from the entitlement as the cumulative (live + draft) cap.
func (s *service) CheckWorkbookQuota(ctx context.Context, workspaceID string) error {
	entitlement, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspace entitlement")
		return fmt.Errorf("unable to verify workspace plan: %w", err)
	}
	if isUnlimitedWorkbookPlan(entitlement) {
		return nil
	}

	workbookLimit := entitlement.TotalDraftTables
	if entitlement.MaxWorkbooks != nil {
		workbookLimit = *entitlement.MaxWorkbooks
	}
	if workbookLimit <= 0 {
		return nil
	}

	count, err := s.repo.GetWorkspaceWorkbookCount(ctx, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspace workbook count")
		return fmt.Errorf("failed to check quota: %w", err)
	}

	if int(count) >= workbookLimit {
		planName := "your current"
		if entitlement.SourcePlanID != nil {
			if plan, planErr := s.repo.GetPlanByID(ctx, *entitlement.SourcePlanID); planErr == nil && plan != nil {
				planName = plan.Title
			}
		}
		return backendErrors.WorkbookLimitReached(workbookLimit, planName)
	}

	return nil
}

func (s *service) GetTableByID(ctx context.Context, tableID string, workspaceID string) (*models.TableInstance, error) {
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		return nil, s.tableLookupError(ctx, err)
	}

	// Enrich columns with credits and iconURL
	// Single pass through columns to handle both action-based and AI columns
	for i := range table.Columns {
		col := &table.Columns[i]

		// Handle derived waterfall columns: credits fetched from preloaded WaterfallGroup
		if col.ColumnType == "derived" && col.WaterfallGroup != nil {
			credits := col.WaterfallGroup.CreditCostEstimate
			col.Credits = &credits
		}

		// Handle action-based columns (processor, datasource, out with actionID)
		if col.ActionID != nil && *col.ActionID != "" {
			action, err := s.repo.GetActionByID(ctx, *col.ActionID)
			if err == nil && action != nil {
				if len(action.InputParameterSchema) > 0 {
					col.ActionInputSchema = action.InputParameterSchema
				}

				// Set isCrm when action has "crm" category
				for _, category := range action.Categories {
					if strings.EqualFold(category, "crm") {
						isCrm := true
						col.IsCrm = &isCrm
						break
					}
				}

				// Same "outgoing" label the CRM export list filters on (crmDirection).
				var labels struct {
					Direction string `json:"direction"`
				}
				if json.Unmarshal(action.ActionLabels, &labels) == nil && labels.Direction == "outgoing" {
					isOutgoing := true
					col.IsOutgoing = &isOutgoing
				}

				// Set iconURL from action
				if action.IconURL != nil {
					col.IconURL = action.IconURL
				}

				// Extract credits from PricingConfig using parseJSONBToMap
				credits := 0
				if action.PricingConfig != nil {
					pricingConfig, parseErr := s.parseJSONBToMap(action.PricingConfig)
					if parseErr == nil && pricingConfig != nil {
						if creditsMap, ok := pricingConfig["credits"].(map[string]interface{}); ok {
							if basic, ok := parsePricingCreditsValue(creditsMap["basic"]); ok {
								credits = basic
							}
						}
					}
				}
				// A RichAPI-connected workspace is billed 0 platform credits for this
				// action (see calculateProcessorActionCredits in table_run.go) — reflect
				// that here too, otherwise the frontend's client-side "not enough
				// credits" pre-check (which reads this displayed value, not a live
				// reservation) blocks the run before it ever reaches the backend.
				if !s.texauProvidersFor(ctx, workspaceID) && action.Package != nil && action.Package.PackageKey == richAPIPackageKey && s.isRichAPIConnected(ctx, workspaceID) {
					credits = 0
				}
				col.Credits = &credits
			}
		}

		// Handle AI processor columns (processor with ProcessorConfig containing prompt_config)
		if col.ColumnType == "processor" && col.ProcessorConfig != nil {
			processorConfig, parseErr := s.parseJSONBToMap(col.ProcessorConfig)
			if parseErr != nil {
				continue
			}

			// Extract prompt_config and model_id
			promptConfig, ok := processorConfig["prompt_config"].(map[string]interface{})
			if !ok {
				continue
			}

			modelID, ok := promptConfig["model_id"].(string)
			if !ok || modelID == "" {
				continue
			}

			// Try Redis first, then database
			credits := 0
			creditsFound := false

			redisKey := fmt.Sprintf("aimodelid:%s", modelID)
			modelDataJSON, err := s.redisClient.Get(ctx, redisKey)
			if err == nil && modelDataJSON != "" {
				modelData, parseErr := s.parseJSONBToMap(modelDataJSON)
				if parseErr == nil && modelData != nil {
					if creditCostEstimate, ok := modelData["creditCostEstimate"]; ok {
						switch v := creditCostEstimate.(type) {
						case float64:
							credits = int(v)
							creditsFound = true
						case int:
							credits = v
							creditsFound = true
						case int64:
							credits = int(v)
							creditsFound = true
						case string:
							if _, err := fmt.Sscanf(v, "%d", &credits); err == nil {
								creditsFound = true
							}
						}
					}
				}
			}

			// Fallback to database
			if !creditsFound {
				aiModel, err := s.repo.GetAIModelByID(ctx, modelID)
				if err == nil && aiModel != nil {
					credits = aiModel.CreditCostEstimate
					creditsFound = true
				}
			}

			if creditsFound {
				useWebSearch, _ := promptConfig["use_web_search"].(bool)
				if useWebSearch {
					credits += milicreditsPerCredit
				}
				col.Credits = &credits
			}
		}
	}

	// The frontend uses this estimate for row runs. Use reservation pricing for hosted
	// workspaces so datasource costs are excluded, and for connected workspaces so
	// the RichAPI discount applies.
	if s.texauProvidersFor(ctx, workspaceID) || s.isRichAPIConnected(ctx, workspaceID) {
		if liveEstimate, err := s.calculateCreditsForColumns(ctx, table, 1, nil); err == nil {
			table.CreditCostEstimate = liveEstimate
		} else {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"table_id":    table.ID,
				"workspaceId": workspaceID,
			}).Warn("GetTableByID: failed to recompute row-run credit estimate")
		}
	}

	return table, nil
}

// GetTableByIDWithFlags loads a table via GetTableByID and populates its transient
// HasScheduler and HasWebhook flags for single-table API responses.
func (s *service) GetTableByIDWithFlags(ctx context.Context, tableID string, workspaceID string) (*models.TableInstance, error) {
	table, err := s.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return nil, err
	}

	s.populateTableFlags(ctx, table)

	return table, nil
}

// populateTableFlags sets HasScheduler and HasWebhook on a single TableInstance using the same
// repository methods and non-fatal error semantics as the workspace and workbook list endpoints.
func (s *service) populateTableFlags(ctx context.Context, table *models.TableInstance) {
	if table == nil || table.ID == "" || s.repo == nil {
		return
	}

	tableIDs := []string{table.ID}
	var (
		wg              sync.WaitGroup
		schedulerStatus map[string]bool
		webhookStatus   map[string]bool
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		status, err := s.repo.GetSchedulerStatusByTableIDs(ctx, tableIDs)
		if err != nil {
			if s.logger != nil {
				s.logger.WithError(ctx, err).Warn("Failed to check scheduler status for table")
			}
			return
		}
		schedulerStatus = status
	}()

	go func() {
		defer wg.Done()
		status, err := s.repo.GetWebhookStatusByTableIDs(ctx, tableIDs)
		if err != nil {
			if s.logger != nil {
				s.logger.WithError(ctx, err).Warn("Failed to check webhook status for table")
			}
			return
		}
		webhookStatus = status
	}()

	wg.Wait()

	table.HasScheduler = schedulerStatus[table.ID]
	table.HasWebhook = webhookStatus[table.ID]
}

// tableLookupError turns a failed table lookup into the error a table-scoped read should return.
// A table that is missing, or belongs to another workspace, is a plain 404 that reveals nothing
// about the other workspace; anything else is logged and returned as an internal failure.
func (s *service) tableLookupError(ctx context.Context, err error) error {
	if err.Error() == "table not found" {
		return backendErrors.NewNotFoundError("table not found")
	}
	s.logger.WithError(ctx, err).Error("Failed to look up table")
	return fmt.Errorf("failed to get table: %w", err)
}

func (s *service) GetTableData(ctx context.Context, tableID string, workspaceID string, page int, limit int, filter map[string]interface{}, search string, sortBy string, sortOrder string) (map[string]interface{}, error) {
	emptyResult := func() map[string]interface{} {
		return map[string]interface{}{
			"data": []map[string]interface{}{},
			"pagination": map[string]interface{}{
				"total":      0,
				"page":       page,
				"limit":      limit,
				"totalPages": 0,
			},
		}
	}

	// Fetch table columns to map columnID to actionID for iconURL lookup
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		return nil, s.tableLookupError(ctx, err)
	}

	columnActionMap, lookupActionIconURL := s.prepareTableActionIcons(ctx, table)

	filteredRowIDs, limited, err := s.resolveFilteredRowIDs(ctx, tableID, workspaceID, filter, search)
	if err != nil {
		return nil, err
	}
	if limited && len(filteredRowIDs) == 0 {
		return emptyResult(), nil
	}

	// Get rows with optional filter and sorting
	// Sort is pushed to SQL ORDER BY to avoid loading all rows into memory
	var rows []models.TableRow
	var total int

	// Resolve the sort column's DataType for type-aware SQL sorting
	var sortDataType string
	if sortBy != "" {
		for _, col := range table.Columns {
			if col.ID == sortBy {
				sortDataType = col.DataType
				break
			}
		}
	}

	if sortBy != "" && len(filteredRowIDs) > 0 {
		// Filtered + sorted: SQL sort within filtered row set
		rows, total, err = s.repo.GetTableRowsSortedFiltered(ctx, tableID, workspaceID, filteredRowIDs, sortBy, sortOrder, sortDataType, page, limit)
	} else if sortBy != "" {
		// Sorted without filter: SQL sort on all rows
		rows, total, err = s.repo.GetTableRowsSorted(ctx, tableID, workspaceID, sortBy, sortOrder, sortDataType, page, limit)
	} else if len(filteredRowIDs) > 0 {
		// Filtered without sort: paginate filtered rows
		rows, total, err = s.repo.GetTableRowsByIDs(ctx, tableID, workspaceID, filteredRowIDs, page, limit)
	} else {
		// No filter, no sort: default pagination
		rows, total, err = s.repo.GetTableRows(ctx, tableID, workspaceID, page, limit)
	}

	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table data")
		return nil, fmt.Errorf("failed to get table data: %w", err)
	}

	s.releaseStaleQueuedRows(ctx, tableID, rows)
	data := formatTableDataRows(tableID, rows, columnActionMap, lookupActionIconURL)

	totalPages := (total + limit - 1) / limit

	return map[string]interface{}{
		"data": data,
		"pagination": map[string]interface{}{
			"total":      total,
			"page":       page,
			"limit":      limit,
			"totalPages": totalPages,
		},
	}, nil
}

// GetTableDataKeyset retrieves paginated table data using keyset ("createdAt", "id") cursor pagination,
// skipping unconditional COUNT(*) and returning hasMore + nextCursorCreatedAt/nextCursorId via limit+1 lookahead.
func (s *service) GetTableDataKeyset(ctx context.Context, tableID string, workspaceID string, cursorCreatedAt *time.Time, cursorID string, limit int) (map[string]interface{}, error) {
	if limit <= 0 {
		limit = 50
	}
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		return nil, s.tableLookupError(ctx, err)
	}

	columnActionMap, lookupActionIconURL := s.prepareTableActionIcons(ctx, table)
	rows, hasMore, nextCreatedAt, nextID, err := s.repo.GetTableRowsKeyset(ctx, tableID, workspaceID, cursorCreatedAt, cursorID, limit)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table data by keyset")
		return nil, fmt.Errorf("failed to get table data: %w", err)
	}

	s.releaseStaleQueuedRows(ctx, tableID, rows)
	data := formatTableDataRows(tableID, rows, columnActionMap, lookupActionIconURL)

	return map[string]interface{}{
		"data": data,
		"pagination": map[string]interface{}{
			"limit":               limit,
			"hasMore":             hasMore,
			"nextCursorCreatedAt": nextCreatedAt,
			"nextCursorId":        nextID,
		},
	}, nil
}

func (s *service) prepareTableActionIcons(ctx context.Context, table *models.TableInstance) (map[string]string, func(string) *string) {
	columnActionMap := make(map[string]string)
	uniqueActionIDs := make(map[string]bool)
	for _, column := range table.Columns {
		if column.ActionID != nil {
			columnActionMap[column.ID] = *column.ActionID
			uniqueActionIDs[*column.ActionID] = true
		}
	}

	actionIconCache := make(map[string]*string)
	if len(uniqueActionIDs) > 0 {
		actionIDList := make([]string, 0, len(uniqueActionIDs))
		for id := range uniqueActionIDs {
			actionIDList = append(actionIDList, id)
		}
		actions, err := s.repo.GetActionsByIDs(ctx, actionIDList)
		if err == nil {
			for i := range actions {
				if actions[i].IconURL != nil {
					actionIconCache[actions[i].ID] = actions[i].IconURL
				}
			}
		}
	}
	lookupActionIconURL := func(actionID string) *string {
		if iconURL, exists := actionIconCache[actionID]; exists {
			return iconURL
		}
		return nil
	}
	return columnActionMap, lookupActionIconURL
}

func formatTableDataRows(tableID string, rows []models.TableRow, columnActionMap map[string]string, lookupActionIconURL func(string) *string) []map[string]interface{} {
	data := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		rowData := map[string]interface{}{
			"id":         row.ID,
			"tableId":    tableID,
			"createdAt":  row.CreatedAt,
			"updatedAt":  row.UpdatedAt,
			"rowVersion": row.Version,
		}

		for _, cell := range row.CellDatas {
			value := extractCellValue(&cell)
			cellData := map[string]interface{}{
				"value":                         value,
				"status":                        cell.ProcessingStatus,
				"userErrorMessage":              cell.UserErrorMessage,
				"validationError":               cell.ValidationError,
				"waterfallSuccessfulProviderId": cell.WaterfallSuccessfulProviderID,
				"isManualOverride":              cell.IsManualOverride,
				"isStale":                       cell.IsStale,
			}
			withQueuedFields(cellData, &cell)

			if cell.WaterfallSuccessfulProviderID != nil && *cell.WaterfallSuccessfulProviderID != "" {
				if actionID, exists := columnActionMap[*cell.WaterfallSuccessfulProviderID]; exists {
					if iconURL := lookupActionIconURL(actionID); iconURL != nil {
						cellData["iconURL"] = *iconURL
					}
				}
			}

			rowData[cell.ColumnID] = cellData
		}

		data = append(data, rowData)
	}
	return data
}

func (s *service) UpdateTable(ctx context.Context, tableID string, workspaceID string, updates map[string]interface{}) (*models.TableInstance, error) {
	if colsRaw, hasCols := updates["columns"]; hasCols && colsRaw != nil {
		if cols, ok := extractTableColumnsForCycleCheck(colsRaw); ok {
			if err := s.hasCycleInColumns(ctx, cols); err != nil {
				return nil, err
			}
		}
	}
	if workbookIDVal, exists := updates["workbookId"]; exists && workbookIDVal != nil {
		workbookID, ok := workbookIDVal.(string)
		if !ok {
			return nil, backendErrors.NewValidationError("invalid workbookId", nil)
		}
		if workbookID != "" {
			wb, err := s.repo.GetWorkbookByID(ctx, workbookID, workspaceID)
			if err != nil || wb == nil {
				return nil, backendErrors.NewNotFoundError("workbook not found")
			}

			// When moving to a different workbook, check the per-workbook cap and place the
			// moved table at the end of the destination strip unless order was supplied.
			cur, curErr := s.repo.GetTableByID(ctx, tableID, workspaceID)
			if curErr != nil {
				return nil, s.tableLookupError(ctx, curErr)
			}
			if cur == nil {
				return nil, backendErrors.NewNotFoundError("table not found")
			}
			if cur.WorkbookID == nil || *cur.WorkbookID != workbookID {
				// Cap check, order assignment and update run in one transaction holding the
				// workspace entitlement row lock (GetWorkspaceEntitlement locks FOR UPDATE inside a
				// tx), so concurrent moves/creates cannot both pass the 10-table cap.
				// CheckTableQuota is skipped: a move creates no table.
				moveErr := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
					if _, err := s.repo.GetWorkspaceEntitlement(txCtx, workspaceID); err != nil {
						return fmt.Errorf("failed to lock workspace: %w", err)
					}
					existing, listErr := s.repo.GetTablesInWorkbook(txCtx, workbookID)
					if listErr != nil {
						return fmt.Errorf("failed to check workbook table count: %w", listErr)
					}
					if len(existing) >= maxTablesPerWorkbook {
						return backendErrors.NewDomainError(
							backendErrors.CodeQuotaExceeded,
							fmt.Sprintf("Workbook has reached the maximum limit of %d tables.", maxTablesPerWorkbook),
							http.StatusForbidden,
							nil,
						)
					}
					if _, hasOrder := updates["workbookOrder"]; !hasOrder {
						updates["workbookOrder"] = nextWorkbookOrder(existing)
					}
					return s.repo.UpdateTable(txCtx, tableID, workspaceID, updates)
				})
				return s.finishTableUpdate(ctx, tableID, workspaceID, updates, moveErr)
			}
		}
	}

	return s.finishTableUpdate(ctx, tableID, workspaceID, updates, s.repo.UpdateTable(ctx, tableID, workspaceID, updates))
}

// finishTableUpdate maps the update error (if any) to a domain error, or returns the refreshed table.
func (s *service) finishTableUpdate(ctx context.Context, tableID, workspaceID string, updates map[string]interface{}, updateErr error) (*models.TableInstance, error) {
	if updateErr != nil {
		var de *backendErrors.DomainError
		if errors.As(updateErr, &de) {
			return nil, updateErr
		}
		err := updateErr
		s.logger.WithError(ctx, err).Error("Failed to update table")

		// Check if this is a duplicate key constraint error for table name
		errStr := strings.ToLower(err.Error())
		if strings.Contains(errStr, "duplicate key") && strings.Contains(errStr, "unique constraint") && strings.Contains(errStr, "tableinstance_workspaceid_name_key") {
			// Extract table name from updates if available
			tableName := ""
			if nameVal, exists := updates["name"]; exists {
				if name, ok := nameVal.(string); ok {
					tableName = name
				} else {
					tableName = fmt.Sprintf("%v", nameVal)
				}
			}

			if tableName != "" {
				return nil, backendErrors.New("duplicate_table", tableName)
			}
			// Fallback to generic conflict error if we can't extract the name
			return nil, backendErrors.New("conflict")
		}
		return nil, fmt.Errorf("failed to update table: %w", err)
	}

	// Fetch and return updated table
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get updated table")
		return nil, fmt.Errorf("failed to get updated table: %w", err)
	}
	details := map[string]interface{}{"workspaceID": workspaceID, "updates": updates}
	message := fmt.Sprintf("Table %s was updated , here are the updates : %v", table.Name, updates)
	source := userAuditSource(ctx)
	auditLog := models.AuditLog{
		CreatedAt:   time.Now(),
		WorkspaceID: &workspaceID,
		EventType:   models.EventTypeTableUpdated,
		Details:     details,
		Message:     &message,
		Source:      &source,
		// OrganizationID, WorkspaceID, InitiatedByUserID, SourceIP remain nil (not set)
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log")
	}
	s.populateTableFlags(ctx, table)
	return table, nil
}

// DuplicateTable clones a table's metadata, columns (remapping IDs, parent links, and
// formula/input/dependency column ID references), waterfall groups, and rows/cells into the
// same workbook with a unique "<name> (Copy)" or "<name> (Copy N)" name.
func (s *service) DuplicateTable(ctx context.Context, tableID string, workspaceID string, userID string) (*models.TableInstance, error) {
	src, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		return nil, s.tableLookupError(ctx, err)
	}

	columnIDMap := make(map[string]string, len(src.Columns))
	for i := range src.Columns {
		columnIDMap[src.Columns[i].ID] = uuid.Must(uuid.NewV7()).String()
	}
	replacer := buildColumnIDReplacer(columnIDMap)

	var newTable *models.TableInstance
	var clonedCols []models.TableColumn

	err = s.withTableQuotaLock(ctx, workspaceID, func(txCtx context.Context) error {
		var existingNames []string
		nextOrder := 0
		var workbookIDPtr *string

		if src.WorkbookID != nil && *src.WorkbookID != "" {
			wbID := *src.WorkbookID
			workbookIDPtr = &wbID

			workbooks, wbErr := s.repo.GetWorkbooksByIDs(txCtx, []string{wbID}, workspaceID)
			if wbErr != nil {
				return fmt.Errorf("failed to verify workbook: %w", wbErr)
			}
			if len(workbooks) == 0 {
				return backendErrors.NewNotFoundError("workbook not found")
			}

			existingTables, listErr := s.repo.GetTablesInWorkbook(txCtx, wbID)
			if listErr != nil {
				return fmt.Errorf("failed to check workbook table count: %w", listErr)
			}
			if len(existingTables) >= maxTablesPerWorkbook {
				return backendErrors.NewDomainError(
					backendErrors.CodeQuotaExceeded,
					fmt.Sprintf("Workbook has reached the maximum limit of %d tables.", maxTablesPerWorkbook),
					http.StatusForbidden,
					nil,
				)
			}

			nextOrder = nextWorkbookOrder(existingTables)
			existingNames = make([]string, 0, len(existingTables))
			for _, t := range existingTables {
				existingNames = append(existingNames, t.Name)
			}
		} else {
			if wsTables, _, _, listErr := s.repo.GetWorkspaceTablesWithPagination(txCtx, workspaceID, 1, 1000, "", "", "", ""); listErr == nil {
				existingNames = make([]string, 0, len(wsTables))
				for _, t := range wsTables {
					existingNames = append(existingNames, t.Name)
				}
			}
		}

		baseName := strings.TrimSpace(src.Name)
		if baseName == "" {
			baseName = "Table"
		}
		copyName := uniqueCopyTableName(baseName, existingNames)

		var createdByPtr *string
		var updatedByPtr *string
		if userID != "" {
			u := userID
			createdByPtr = &u
			updatedByPtr = &u
		}

		newTable = &models.TableInstance{
			ID:                 uuid.Must(uuid.NewV7()).String(),
			WorkspaceID:        workspaceID,
			WorkbookID:         workbookIDPtr,
			WorkbookOrder:      nextOrder,
			Name:               copyName,
			Description:        copyStringPtr(src.Description),
			DefaultRowLimit:    copyIntPtr(src.DefaultRowLimit),
			MaxRowLimit:        copyIntPtr(src.MaxRowLimit),
			Settings:           cloneJSONBMap(src.Settings),
			IsActive:           src.IsActive,
			CreditCostEstimate: src.CreditCostEstimate,
			GraphStructure:     remapJSONBMap(src.GraphStructure, columnIDMap, replacer),
			ColumnMapping:      remapColumnMapping(src.ColumnMapping, columnIDMap, replacer),
			IsPreview:          false,
			Status:             models.TableInstanceStatusDraft,
			Views:              remapTableViews(src.Views, columnIDMap, replacer),
			CreatedByUserID:    createdByPtr,
			UpdatedByUserID:    updatedByPtr,
		}

		if err := s.repo.CreateTable(txCtx, newTable); err != nil {
			return fmt.Errorf("failed to create duplicated table: %w", err)
		}

		// Clone waterfall groups referenced by source columns before creating columns (FK order).
		wfGroupMap := make(map[string]string)
		for i := range src.Columns {
			srcCol := &src.Columns[i]
			if srcCol.WaterfallGroupID == nil || *srcCol.WaterfallGroupID == "" {
				continue
			}
			oldGroupID := *srcCol.WaterfallGroupID
			if _, seen := wfGroupMap[oldGroupID]; seen {
				continue
			}
			srcWF := srcCol.WaterfallGroup
			if srcWF == nil {
				if fetchedWF, wfErr := s.repo.GetWaterfallGroupByID(txCtx, oldGroupID); wfErr == nil {
					srcWF = fetchedWF
				}
			}
			if srcWF == nil {
				continue
			}
			newGroupID := uuid.Must(uuid.NewV7()).String()
			newWF := cloneWaterfallGroup(srcWF, newGroupID, newTable.ID, columnIDMap, replacer)
			if err := s.repo.CreateWaterfallGroup(txCtx, newWF); err != nil {
				return fmt.Errorf("failed to clone waterfall group '%s': %w", srcWF.Name, err)
			}
			// GORM omits zero values on columns with a `default:true` tag, so restore an explicit false.
			if !srcWF.StopOnFirstSuccess {
				if err := s.repo.UpdateWaterfallGroup(txCtx, newGroupID, map[string]interface{}{"stopOnFirstSuccess": false}); err != nil {
					return fmt.Errorf("failed to clone waterfall group '%s': %w", srcWF.Name, err)
				}
			}
			wfGroupMap[oldGroupID] = newGroupID
		}

		// Insert parents before children so TableColumn_parentColumnId_fkey is always satisfied.
		orderedCols := topologicalSortColumns(src.Columns)
		clonedCols = make([]models.TableColumn, 0, len(orderedCols))
		for i := range orderedCols {
			srcCol := &orderedCols[i]
			newCol := *srcCol
			newCol.ID = columnIDMap[srcCol.ID]
			newCol.TableInstanceID = newTable.ID
			newCol.WebhookConfigID = nil
			newCol.ActionUsageIncremented = false
			newCol.WaterfallGroup = nil
			newCol.CreatedAt = time.Time{}
			newCol.UpdatedAt = time.Time{}

			if srcCol.ParentColumnID != nil && *srcCol.ParentColumnID != "" {
				if mappedParent, ok := columnIDMap[*srcCol.ParentColumnID]; ok {
					newCol.ParentColumnID = &mappedParent
				} else {
					newCol.ParentColumnID = nil
				}
			} else {
				newCol.ParentColumnID = nil
			}

			if srcCol.WaterfallGroupID != nil && *srcCol.WaterfallGroupID != "" {
				if mappedWF, ok := wfGroupMap[*srcCol.WaterfallGroupID]; ok {
					newCol.WaterfallGroupID = &mappedWF
				} else {
					newCol.WaterfallGroupID = nil
				}
			} else {
				newCol.WaterfallGroupID = nil
			}

			newCol.ValidationRules = cloneAndRemapConfig(srcCol.ValidationRules, columnIDMap, replacer)
			remappedProcCfg, err := s.cloneAndRemapProcessorConfig(srcCol.ProcessorConfig, columnIDMap, replacer)
			if err != nil {
				return fmt.Errorf("failed to remap processor config for column '%s': %w", srcCol.DisplayName, err)
			}
			newCol.ProcessorConfig = remappedProcCfg
			newCol.DerivedConfig = cloneAndRemapConfig(srcCol.DerivedConfig, columnIDMap, replacer)
			newCol.DatasourceConfig = cloneAndRemapConfig(srcCol.DatasourceConfig, columnIDMap, replacer)
			newCol.OutConfig = cloneAndRemapConfig(srcCol.OutConfig, columnIDMap, replacer)

			if err := s.repo.CreateTableColumn(txCtx, &newCol); err != nil {
				return fmt.Errorf("failed to clone column '%s': %w", srcCol.DisplayName, err)
			}
			// GORM omits zero values on columns with a `default:true` tag, so restore an explicit false.
			if !srcCol.IsVisible {
				if err := s.repo.UpdateTableColumn(txCtx, newCol.ID, map[string]interface{}{"isVisible": false}); err != nil {
					return fmt.Errorf("failed to clone column '%s': %w", srcCol.DisplayName, err)
				}
			}
			clonedCols = append(clonedCols, newCol)
		}

		rowIDs, _, err := s.repo.GetTableRowIDs(txCtx, src.ID, workspaceID, -1)
		if err != nil {
			return fmt.Errorf("failed to load source rows: %w", err)
		}
		if len(rowIDs) > 0 {
			if err := s.CheckRowLimit(txCtx, workspaceID, "", len(rowIDs), 0); err != nil {
				return err
			}
			if _, err := s.repo.CopyRowsAndCells(txCtx, src.ID, newTable.ID, rowIDs, columnIDMap); err != nil {
				return fmt.Errorf("failed to copy rows and cells: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(clonedCols, func(i, j int) bool {
		return clonedCols[i].ColumnOrder < clonedCols[j].ColumnOrder
	})
	newTable.Columns = clonedCols
	newTable.Workbook = src.Workbook

	details := map[string]interface{}{
		"workspaceID":   workspaceID,
		"sourceTableID": src.ID,
		"tableID":       newTable.ID,
		"tableName":     newTable.Name,
	}
	message := fmt.Sprintf("Table %s was duplicated from %s", newTable.Name, src.Name)
	source := userAuditSource(ctx)
	if auditErr := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, models.AuditLog{
		CreatedAt:   time.Now(),
		WorkspaceID: &workspaceID,
		EventType:   models.EventTypeWorkspaceUpdation,
		Details:     details,
		Message:     &message,
		Source:      &source,
		SourceIP:    stringPtr(clientIPFromContext(ctx)),
	})); auditErr != nil {
		s.logger.WithError(ctx, auditErr).Warn("Failed to create audit log for duplicate table")
	}

	// Reload from DB when available so associations (Workbook, WaterfallGroup, users) are populated.
	if reloaded, reloadErr := s.repo.GetTableByIDWithColumns(ctx, newTable.ID, workspaceID); reloadErr == nil && reloaded != nil && len(reloaded.Columns) == len(clonedCols) {
		return reloaded, nil
	}
	return newTable, nil
}

func nextWorkbookOrder(tables []models.TableInstance) int {
	maxOrder := -1
	for _, t := range tables {
		if t.WorkbookOrder > maxOrder {
			maxOrder = t.WorkbookOrder
		}
	}
	return maxOrder + 1
}

func uniqueCopyTableName(baseName string, existingNames []string) string {
	taken := make(map[string]bool, len(existingNames))
	for _, name := range existingNames {
		taken[strings.ToLower(name)] = true
	}

	candidate := truncateCopyName(baseName, " (Copy)")
	if !taken[strings.ToLower(candidate)] {
		return candidate
	}

	for n := 2; ; n++ {
		suffix := fmt.Sprintf(" (Copy %d)", n)
		candidate = truncateCopyName(baseName, suffix)
		if !taken[strings.ToLower(candidate)] {
			return candidate
		}
	}
}

func truncateCopyName(baseName, suffix string) string {
	const maxLen = 255
	baseRunes := []rune(baseName)
	suffixRunes := []rune(suffix)
	if len(baseRunes)+len(suffixRunes) <= maxLen {
		return baseName + suffix
	}
	keep := maxLen - len(suffixRunes)
	if keep < 0 {
		keep = 0
	}
	return string(baseRunes[:keep]) + suffix
}

func buildColumnIDReplacer(columnIDMap map[string]string) *strings.Replacer {
	if len(columnIDMap) == 0 {
		return strings.NewReplacer()
	}
	keys := make([]string, 0, len(columnIDMap))
	for k := range columnIDMap {
		if k != "" {
			keys = append(keys, k)
		}
	}
	// Longest keys first so "col-10" matches before "col-1" in single-pass replacement.
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	pairs := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		pairs = append(pairs, k, columnIDMap[k])
	}
	return strings.NewReplacer(pairs...)
}

func cloneAndRemapConfig(cfg interface{}, columnIDMap map[string]string, replacer *strings.Replacer) interface{} {
	if cfg == nil {
		return nil
	}
	val := reflect.ValueOf(cfg)
	switch val.Kind() {
	case reflect.Ptr, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		if val.IsNil() {
			return nil
		}
	}

	switch raw := cfg.(type) {
	case *interface{}:
		return cloneAndRemapConfig(*raw, columnIDMap, replacer)
	case []byte:
		if len(raw) == 0 {
			return nil
		}
		var parsed interface{}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return raw
		}
		return remapJSONValue(parsed, columnIDMap, replacer)
	case json.RawMessage:
		if len(raw) == 0 {
			return nil
		}
		var parsed interface{}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return raw
		}
		return remapJSONValue(parsed, columnIDMap, replacer)
	case string:
		if raw == "" {
			return nil
		}
		var parsed interface{}
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return remapJSONValue(raw, columnIDMap, replacer)
		}
		return remapJSONValue(parsed, columnIDMap, replacer)
	default:
		return remapJSONValue(cfg, columnIDMap, replacer)
	}
}

func (s *service) cloneAndRemapProcessorConfig(cfg interface{}, columnIDMap map[string]string, replacer *strings.Replacer) (interface{}, error) {
	remapped := cloneAndRemapConfig(cfg, columnIDMap, replacer)
	if remapped == nil {
		return nil, nil
	}
	var procMap map[string]interface{}
	switch m := remapped.(type) {
	case map[string]interface{}:
		procMap = m
	case models.JSONB:
		procMap = m
	default:
		return remapped, nil
	}

	var encKey, prevKey string
	if s != nil && s.config != nil {
		encKey = s.config.EncryptionKey
		prevKey = s.config.EncryptionKeyPrevious
	}

	for topK, topV := range procMap {
		if columncfg.Fold(topK) != "HTTP_ENDPOINT" && columncfg.Fold(topK) != "HTTPENDPOINT" {
			continue
		}
		ep, ok := topV.(map[string]interface{})
		if !ok || ep == nil {
			continue
		}
		for epK, epV := range ep {
			if columncfg.Fold(epK) != "HEADERS" {
				continue
			}
			hdrs, ok := epV.(map[string]interface{})
			if !ok || hdrs == nil {
				continue
			}
			for hk, hv := range hdrs {
				vStr, ok := hv.(string)
				if !ok || vStr == "" || !strings.HasPrefix(vStr, "enc:") {
					continue
				}
				decrypted, err := utils.DecryptStrictWithKeys(vStr, encKey, prevKey)
				if err != nil {
					return nil, fmt.Errorf("failed to decrypt http_endpoint header %q: %w", hk, err)
				}
				remappedVal := replacer.Replace(decrypted)
				if encKey == "" {
					return nil, fmt.Errorf("ENCRYPTION_KEY is not configured; cannot re-encrypt http_endpoint header %q", hk)
				}
				encrypted, err := utils.Encrypt(remappedVal, encKey)
				if err != nil {
					return nil, fmt.Errorf("failed to encrypt http_endpoint header %q: %w", hk, err)
				}
				hdrs[hk] = encrypted
			}
		}
	}
	return remapped, nil
}

func remapJSONValue(v interface{}, columnIDMap map[string]string, replacer *strings.Replacer) interface{} {
	switch val := v.(type) {
	case string:
		if mapped, ok := columnIDMap[val]; ok {
			return mapped
		}
		return replacer.Replace(val)
	case map[string]interface{}:
		out := make(map[string]interface{}, len(val))
		for k, item := range val {
			out[k] = remapJSONValue(item, columnIDMap, replacer)
		}
		return out
	case models.JSONB:
		out := make(models.JSONB, len(val))
		for k, item := range val {
			out[k] = remapJSONValue(item, columnIDMap, replacer)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(val))
		for i, item := range val {
			out[i] = remapJSONValue(item, columnIDMap, replacer)
		}
		return out
	case []string:
		out := make([]string, len(val))
		for i, item := range val {
			out[i] = remapJSONValue(item, columnIDMap, replacer).(string)
		}
		return out
	default:
		return v
	}
}

func cloneJSONBMap(m models.JSONB) models.JSONB {
	if len(m) == 0 {
		return models.JSONB{}
	}
	res := remapJSONValue(m, nil, strings.NewReplacer())
	if out, ok := res.(models.JSONB); ok {
		return out
	}
	return models.JSONB{}
}

func remapJSONBMap(m models.JSONB, columnIDMap map[string]string, replacer *strings.Replacer) models.JSONB {
	if len(m) == 0 {
		return models.JSONB{}
	}
	res := remapJSONValue(m, columnIDMap, replacer)
	if out, ok := res.(models.JSONB); ok {
		return out
	}
	return models.JSONB{}
}

func remapColumnMapping(cm models.JSONB, columnIDMap map[string]string, replacer *strings.Replacer) models.JSONB {
	if len(cm) == 0 {
		return models.JSONB{}
	}
	out := make(models.JSONB, len(cm))
	for k, v := range cm {
		newKey := k
		if mapped, ok := columnIDMap[k]; ok {
			newKey = mapped
		}
		out[newKey] = remapJSONValue(v, columnIDMap, replacer)
	}
	return out
}

func remapTableViews(views models.TableViewList, columnIDMap map[string]string, replacer *strings.Replacer) models.TableViewList {
	if len(views) == 0 {
		return models.TableViewList{}
	}
	out := make(models.TableViewList, 0, len(views))
	for _, v := range views {
		viewCopy := v
		viewCopy.ID = uuid.Must(uuid.NewV7()).String()
		if v.SortBy != nil {
			if mapped, ok := columnIDMap[*v.SortBy]; ok {
				viewCopy.SortBy = &mapped
			} else {
				sCopy := *v.SortBy
				viewCopy.SortBy = &sCopy
			}
		}
		if v.SortOrder != nil {
			so := *v.SortOrder
			viewCopy.SortOrder = &so
		}
		viewCopy.AdvancedFilter = remapJSONBMap(v.AdvancedFilter, columnIDMap, replacer)
		out = append(out, viewCopy)
	}
	return out
}

func cloneWaterfallGroup(src *models.WaterfallGroup, newGroupID string, newTableID string, columnIDMap map[string]string, replacer *strings.Replacer) *models.WaterfallGroup {
	cp := *src
	cp.ID = newGroupID
	cp.TableInstanceID = &newTableID
	cp.Description = copyStringPtr(src.Description)
	cp.MaxProvidersToTry = copyIntPtr(src.MaxProvidersToTry)
	cp.TableInstance = nil
	cp.TableColumns = nil
	cp.JobQueues = nil
	cp.CreatedAt = time.Time{}
	cp.UpdatedAt = time.Time{}

	if len(src.AggregatedRequiredInputColumnIDs) > 0 {
		remapped := make(models.StringArray, len(src.AggregatedRequiredInputColumnIDs))
		for i, id := range src.AggregatedRequiredInputColumnIDs {
			if mapped, ok := columnIDMap[id]; ok {
				remapped[i] = mapped
			} else {
				remapped[i] = id
			}
		}
		cp.AggregatedRequiredInputColumnIDs = remapped
	}
	if len(src.AggregatedRequiredInputColumnNames) > 0 {
		cp.AggregatedRequiredInputColumnNames = append(models.StringArray(nil), src.AggregatedRequiredInputColumnNames...)
	}
	if len(src.AggregatedInputMapping) > 0 {
		var parsed interface{}
		if err := json.Unmarshal(src.AggregatedInputMapping, &parsed); err == nil {
			if encoded, mErr := json.Marshal(remapJSONValue(parsed, columnIDMap, replacer)); mErr == nil {
				cp.AggregatedInputMapping = encoded
			}
		}
	}
	cp.ValidationConfig = cloneAndRemapConfig(src.ValidationConfig, columnIDMap, replacer)
	cp.AdditionalSettings = remapJSONBMap(src.AdditionalSettings, columnIDMap, replacer)
	cp.RunSettings = remapJSONBMap(src.RunSettings, columnIDMap, replacer)
	cp.ConditionConfig = cloneAndRemapConfig(src.ConditionConfig, columnIDMap, replacer)
	return &cp
}

func topologicalSortColumns(cols []models.TableColumn) []models.TableColumn {
	sorted := make([]models.TableColumn, len(cols))
	copy(sorted, cols)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ColumnOrder != sorted[j].ColumnOrder {
			return sorted[i].ColumnOrder < sorted[j].ColumnOrder
		}
		return sorted[i].ID < sorted[j].ID
	})

	inTable := make(map[string]bool, len(sorted))
	for i := range sorted {
		inTable[sorted[i].ID] = true
	}

	placed := make(map[string]bool, len(sorted))
	result := make([]models.TableColumn, 0, len(sorted))
	for len(result) < len(sorted) {
		progressed := false
		for i := range sorted {
			c := sorted[i]
			if placed[c.ID] {
				continue
			}
			if c.ParentColumnID == nil || *c.ParentColumnID == "" || !inTable[*c.ParentColumnID] || placed[*c.ParentColumnID] {
				result = append(result, c)
				placed[c.ID] = true
				progressed = true
			}
		}
		if !progressed {
			// Fallback for any unexpected cycle: append remaining columns in order.
			for i := range sorted {
				if !placed[sorted[i].ID] {
					result = append(result, sorted[i])
					placed[sorted[i].ID] = true
				}
			}
		}
	}
	return result
}

func copyStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copyIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// UpdateCell takes the table lock for a token request (withAgentTableLock) and then runs
// updateCell, whose agent guard therefore reads current state.
func (s *service) UpdateCell(ctx context.Context, tableID string, workspaceID string, userID string, organizationID string, rowID string, columnID string, value interface{}, onlyUpdatedCell bool) (map[string]interface{}, error) {
	return s.UpdateCellWithOverride(ctx, tableID, workspaceID, userID, organizationID, rowID, columnID, value, onlyUpdatedCell, nil)
}

func (s *service) UpdateCellWithOverride(ctx context.Context, tableID string, workspaceID string, userID string, organizationID string, rowID string, columnID string, value interface{}, onlyUpdatedCell bool, isManualOverride *bool) (map[string]interface{}, error) {
	var out map[string]interface{}
	err := s.withAgentTableLock(ctx, tableID, workspaceID, func(ctx context.Context) error {
		var err error
		out, err = s.updateCell(ctx, tableID, workspaceID, userID, organizationID, rowID, columnID, value, onlyUpdatedCell, isManualOverride)
		return err
	})
	return out, err
}

// SetCellManualOverride toggles isManualOverride for a cell without modifying its value,
// resetting its processingStatus or provider metadata, or triggering downstream columns.
func (s *service) SetCellManualOverride(ctx context.Context, tableID string, workspaceID string, _ string, rowID string, columnID string, isManualOverride bool, onlyUpdatedCell bool) (map[string]interface{}, error) {
	rows, err := s.repo.GetRowMetadataByIDs(ctx, tableID, workspaceID, []string{rowID})
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("row not found for this table")
	}
	if _, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID); err != nil {
		return nil, fmt.Errorf("column not found for this table")
	}

	rowVersion, err := s.repo.SetCellManualOverride(ctx, rowID, columnID, isManualOverride)
	if err != nil {
		return nil, fmt.Errorf("failed to update cell lock: %w", err)
	}

	if onlyUpdatedCell {
		row := rows[0]
		return map[string]interface{}{
			"id":         row.ID,
			"tableId":    tableID,
			"createdAt":  row.CreatedAt,
			"updatedAt":  row.UpdatedAt,
			"rowVersion": rowVersion,
			columnID: map[string]interface{}{
				"isManualOverride": isManualOverride,
			},
		}, nil
	}

	updatedRows, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, []string{rowID})
	if err != nil || len(updatedRows) == 0 {
		return nil, fmt.Errorf("failed to fetch updated row")
	}
	updatedRow := updatedRows[0]
	rowData := make(map[string]interface{}, len(updatedRow.CellDatas)+5)
	rowData["id"] = updatedRow.ID
	rowData["tableId"] = tableID
	rowData["createdAt"] = updatedRow.CreatedAt
	rowData["updatedAt"] = updatedRow.UpdatedAt
	rowData["rowVersion"] = rowVersion
	for _, c := range updatedRow.CellDatas {
		rowData[c.ColumnID] = map[string]interface{}{
			"value":            extractCellValue(&c),
			"status":           c.ProcessingStatus,
			"validationError":  c.ValidationError,
			"isManualOverride": c.IsManualOverride,
			"isStale":          c.IsStale,
		}
	}
	return rowData, nil
}

func (s *service) updateCell(ctx context.Context, tableID string, workspaceID string, userID string, organizationID string, rowID string, columnID string, value interface{}, onlyUpdatedCell bool, isManualOverride *bool) (map[string]interface{}, error) {
	// A personal access token may not write a cell whose auto-triggered run can reach a
	// column it may not use.
	if err := s.agentGuardCellWrites(ctx, tableID, workspaceID, []agentCellEdit{{RowID: rowID, ColumnID: columnID}}); err != nil {
		return nil, err
	}
	// Validate row belongs to table
	rows, err := s.repo.GetRowMetadataByIDs(ctx, tableID, workspaceID, []string{rowID})
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("row not found for this table")
	}

	// Validate column belongs to table
	column, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID)
	if err != nil {
		return nil, fmt.Errorf("column not found for this table")
	}

	if msg := numberCellError(column, value); msg != "" {
		return nil, backendErrors.NewFieldValidationError(columnID, msg)
	}

	cell, _, shouldEvaluateAutoTrigger := applyCellEdit(column, rowID, columnID, value)
	if isManualOverride != nil {
		cell.IsManualOverride = *isManualOverride
	} else {
		cell.IsManualOverride = column.ColumnType != "static" && shouldEvaluateAutoTrigger
	}
	cell.IsStale = false
	cell.ForceOverwriteManualOverride = true

	// Upsert cell; the write bumps the row version in the same statement
	rowVersion, oldCell, err := s.repo.UpsertCellVersioned(ctx, cell)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to upsert cell")
		return nil, fmt.Errorf("failed to update cell: %w", err)
	}
	actor := actorFor(ctx, userID)
	s.afterCellWrites(ctx, tableID, cellHistorySource(actor, ""), "", actor, []cellWrite{{
		RowID: rowID, ColumnID: columnID, RowVersion: rowVersion, Old: oldCell, New: cell,
	}})

	var targetColumnIDs []string
	if shouldEvaluateAutoTrigger {
		var targetErr error
		targetColumnIDs, targetErr = s.findAutoTriggerTargetColumnIDs(ctx, tableID, workspaceID, columnID)
		if targetErr != nil && s.logger != nil {
			s.logger.WithError(ctx, targetErr).WithFields(map[string]interface{}{
				"table_id":     tableID,
				"workspace_id": workspaceID,
				"column_id":    columnID,
			}).Warn("Failed to resolve auto-trigger target columns")
		}
	}

	if len(targetColumnIDs) > 0 {
		if userID == "" || organizationID == "" {
			if s.logger != nil {
				s.logger.WithFields(ctx, map[string]interface{}{
					"table_id":        tableID,
					"workspace_id":    workspaceID,
					"row_id":          rowID,
					"column_id":       columnID,
					"user_id":         userID,
					"organization_id": organizationID,
				}).Warn("Skipping auto-trigger run due to missing actor context")
			}
		} else {
			for _, targetColumnID := range targetColumnIDs {
				runReq := &requests.RunTableRequest{
					OrganizationID: organizationID,
					TargetType:     requests.JobTargetTypeColumn,
					RowIDs:         []string{rowID},
					ColumnIDs:      []string{targetColumnID},
					JobType:        "auto_trigger",
					RunDownstream:  true,
				}

				s.runAutoTriggerAsync(ctx, tableID, workspaceID, rowID, columnID, userID, organizationID, targetColumnID, runReq)
			}
		}
	}

	if onlyUpdatedCell {
		row := rows[0]
		cellMap := make(map[string]interface{}, 5)
		cellMap["value"] = extractCellValue(cell)
		cellMap["status"] = cell.ProcessingStatus
		cellMap["validationError"] = cell.ValidationError
		cellMap["isManualOverride"] = cell.IsManualOverride
		cellMap["isStale"] = cell.IsStale

		rowData := make(map[string]interface{}, 6)
		rowData["id"] = row.ID
		rowData["tableId"] = tableID
		rowData["createdAt"] = row.CreatedAt
		rowData["updatedAt"] = row.UpdatedAt
		rowData["rowVersion"] = rowVersion
		rowData[columnID] = cellMap
		return rowData, nil
	}

	// Fetch updated row with all cells
	updatedRows, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, []string{rowID})
	if err != nil || len(updatedRows) == 0 {
		return nil, fmt.Errorf("failed to fetch updated row")
	}

	updatedRow := updatedRows[0]
	rowData := make(map[string]interface{}, len(updatedRow.CellDatas)+5)
	rowData["id"] = updatedRow.ID
	rowData["tableId"] = tableID
	rowData["createdAt"] = updatedRow.CreatedAt
	rowData["updatedAt"] = updatedRow.UpdatedAt
	rowData["rowVersion"] = rowVersion

	for _, c := range updatedRow.CellDatas {
		value := extractCellValue(&c)
		cellMap := make(map[string]interface{}, 5)
		cellMap["value"] = value
		cellMap["status"] = c.ProcessingStatus
		cellMap["validationError"] = c.ValidationError
		cellMap["isManualOverride"] = c.IsManualOverride
		cellMap["isStale"] = c.IsStale
		rowData[c.ColumnID] = cellMap
	}

	return rowData, nil
}

// Same grammar as the grid's parseGridNumber (web .../TableTabs/gridNumber.ts).
var plainNumberRe = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

// numberCellError returns a user-facing message when value cannot be stored in a Number column
// (anything but a plain decimal or exponent number). Empty clears the cell.
// Columns with a formatting semantic type (currency, ...) do their own parsing and are skipped.
func numberCellError(column *models.TableColumn, value interface{}) string {
	if column == nil || column.DataType != "number" || (column.DataSemanticType != nil && *column.DataSemanticType != "" && *column.DataSemanticType != "number") {
		return ""
	}
	switch v := value.(type) {
	case nil, float64, float32, int, int32, int64:
		return ""
	case string:
		t := strings.TrimSpace(v)
		if t == "" {
			return ""
		}
		// The "number" formatter strips thousands separators before it stores the value,
		// so "1,234" is a number here whenever that formatter will run.
		if column.DataSemanticType != nil && *column.DataSemanticType == "number" && !column.SkipFormatting {
			t = strings.NewReplacer(",", "", " ", "").Replace(t)
		}
		if plainNumberRe.MatchString(t) {
			return ""
		}
	}
	return column.DisplayName + " expects a number"
}

// applyCellEdit trims, coerces, and validates a value against a column definition.
// It returns the prepared CellData (with ValidationError set if applicable), a non-empty
// errMsg when semantic validation failed, and whether a non-empty value warrants auto-trigger.
func applyCellEdit(column *models.TableColumn, rowID, columnID string, value interface{}) (cell *models.CellData, validationErrMsg string, shouldAutoTrigger bool) {
	trimmed := value
	if s, ok := value.(string); ok {
		trimmed = strings.TrimSpace(s)
	}
	shouldAutoTrigger = !isEmptyUpdatedCellValue(trimmed)

	var storedValidationErr *string
	if column.DataSemanticType != nil && *column.DataSemanticType != "" {
		if strVal, ok := trimmed.(string); ok {
			formatted, valErr := semantic_formatter.FormatAndValidateCellValue(
				*column.DataSemanticType,
				strVal,
				column.SkipFormatting,
			)
			trimmed = formatted
			if valErr != "" {
				storedValidationErr = &valErr
				validationErrMsg = valErr
			}
		}
	}

	cell = &models.CellData{
		RowID:            rowID,
		ColumnID:         columnID,
		ProcessingStatus: "idle",
		ValidationError:  storedValidationErr,
	}
	switch v := trimmed.(type) {
	case string:
		cell.ValueText = &v
	case float64, int:
		cell.ValueNumber = trimmed
	case bool:
		cell.ValueBoolean = &v
	case nil:
		// All value fields stay nil (clear semantics)
	default:
		cell.ValueJson = trimmed
	}
	return
}

const (
	bulkCellIdempotencyTTL = 15 * time.Minute
	// Short-lived marker claimed by SetNX while a bulk request is in-flight. Concurrent
	// retries with the same ClientRequestID see this marker and fail fast with 409
	// instead of re-running auto-triggers and re-broadcasting SSE.
	bulkCellProcessingTTL = 60 * time.Second
)

type bulkCellIdempotencyRecord struct {
	PayloadHash string                            `json:"payloadHash"`
	Response    responses.BulkUpdateCellsResponse `json:"response"`
}

// computeBulkEditHash hashes the canonical form of a request. Atomic is included
// because it changes server semantics (full-or-nothing vs. partial). Source is
// informational only (UX label) and intentionally excluded.
func computeBulkEditHash(req *requests.BulkUpdateCellsRequest) string {
	sorted := make([]requests.BulkCellEdit, len(req.Edits))
	copy(sorted, req.Edits)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].RowID != sorted[j].RowID {
			return sorted[i].RowID < sorted[j].RowID
		}
		return sorted[i].ColumnID < sorted[j].ColumnID
	})
	canonical := struct {
		Atomic bool                    `json:"atomic"`
		Edits  []requests.BulkCellEdit `json:"edits"`
	}{
		Atomic: req.Atomic,
		Edits:  sorted,
	}
	b, _ := json.Marshal(canonical)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func buildBulkResponse(requestID, tableID string, atomic bool, received, deduplicated, applied, failed int, updatedRows []responses.BulkUpdatedRow, cellErrors []responses.BulkCellError) *responses.BulkUpdateCellsResponse {
	if updatedRows == nil {
		updatedRows = []responses.BulkUpdatedRow{}
	}
	if cellErrors == nil {
		cellErrors = []responses.BulkCellError{}
	}
	return &responses.BulkUpdateCellsResponse{
		Message:   "Bulk cell update processed",
		RequestID: requestID,
		TableID:   tableID,
		Atomic:    atomic,
		Summary: responses.BulkCellSummary{
			Received:     received,
			Deduplicated: deduplicated,
			Applied:      applied,
			Failed:       failed,
		},
		UpdatedRows: updatedRows,
		Errors:      cellErrors,
	}
}

// BulkUpdateCells takes the table lock for a token request (withAgentTableLock) and then runs
// bulkUpdateCells, whose agent guard therefore reads current state.
func (s *service) BulkUpdateCells(ctx context.Context, tableID, workspaceID, userID, organizationID string, req *requests.BulkUpdateCellsRequest) (*responses.BulkUpdateCellsResponse, error) {
	var out *responses.BulkUpdateCellsResponse
	err := s.withAgentTableLock(ctx, tableID, workspaceID, func(ctx context.Context) error {
		var err error
		out, err = s.bulkUpdateCells(ctx, tableID, workspaceID, userID, organizationID, req)
		return err
	})
	return out, err
}

func (s *service) bulkUpdateCells(ctx context.Context, tableID, workspaceID, userID, organizationID string, req *requests.BulkUpdateCellsRequest) (*responses.BulkUpdateCellsResponse, error) {
	if isAgentCaller(ctx) {
		edits := make([]agentCellEdit, 0, len(req.Edits))
		for _, e := range req.Edits {
			edits = append(edits, agentCellEdit{RowID: e.RowID, ColumnID: e.ColumnID})
		}
		if err := s.agentGuardCellWrites(ctx, tableID, workspaceID, edits); err != nil {
			return nil, err
		}
	}
	start := time.Now()
	received := len(req.Edits)

	// Idempotency gate via SetNX. Claims the key with a short-lived "processing" marker
	// (Response left as zero value). On contention:
	//   - same hash + populated Response → replay the cached completed result
	//   - same hash + zero Response       → concurrent in-flight request, 409 fail-fast
	//   - different hash                  → 409 conflict
	// The final success path overwrites the marker with the completed record (15-min TTL).
	idempotencyKey := bulkCellIdempotencyKey(workspaceID, tableID, req.ClientRequestID)
	incomingHash := computeBulkEditHash(req)
	if s.redisClient != nil {
		processingRecord := bulkCellIdempotencyRecord{PayloadHash: incomingHash}
		processingJSON, _ := json.Marshal(processingRecord)
		claimed, claimErr := s.redisClient.SetNX(ctx, idempotencyKey, string(processingJSON), bulkCellProcessingTTL)
		if claimErr != nil {
			s.logger.WithError(ctx, claimErr).Warn("Bulk cell idempotency SetNX failed; proceeding without gate")
		} else if !claimed {
			cachedVal, getErr := s.redisClient.Get(ctx, idempotencyKey)
			if getErr != nil {
				s.logger.WithError(ctx, getErr).Warn("Bulk cell idempotency Get failed after SetNX miss; proceeding")
			} else if cachedVal != "" {
				var record bulkCellIdempotencyRecord
				if jsonErr := json.Unmarshal([]byte(cachedVal), &record); jsonErr == nil {
					if record.PayloadHash != incomingHash {
						return nil, backendErrors.NewConflictError("clientRequestId already used with a different payload", nil)
					}
					if record.Response.RequestID != "" {
						return &record.Response, nil
					}
					return nil, backendErrors.NewConflictError("request with this clientRequestId is currently processing", nil)
				}
			}
		}
	}

	// Deduplicate — last write wins, preserve first-seen order
	type editKey struct{ rowID, columnID string }
	lastEdit := make(map[editKey]requests.BulkCellEdit, received)
	editOrder := make([]editKey, 0, received)
	for _, e := range req.Edits {
		k := editKey{e.RowID, e.ColumnID}
		if _, exists := lastEdit[k]; !exists {
			editOrder = append(editOrder, k)
		}
		lastEdit[k] = e
	}
	deduplicated := received - len(editOrder)

	// Batch-validate ownership — 2 queries for any number of edits
	uniqueRowIDs := make([]string, 0, len(editOrder))
	rowIDSet := make(map[string]struct{}, len(editOrder))
	for _, k := range editOrder {
		if _, ok := rowIDSet[k.rowID]; !ok {
			rowIDSet[k.rowID] = struct{}{}
			uniqueRowIDs = append(uniqueRowIDs, k.rowID)
		}
	}

	rows, err := s.repo.GetRowMetadataByIDs(ctx, tableID, workspaceID, uniqueRowIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to validate row ownership: %w", err)
	}
	validRowIDs := make(map[string]bool, len(rows))
	for _, r := range rows {
		validRowIDs[r.ID] = true
	}

	cols, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch table columns: %w", err)
	}
	colMap := make(map[string]*models.TableColumn, len(cols))
	for i := range cols {
		colMap[cols[i].ID] = &cols[i]
	}

	// Per-edit validation and coercion.
	// Cells that fail semantic validation are still written (matching single-cell behavior —
	// the validationError is stored on the cell for the frontend to display). Only cells
	// whose row or column cannot be found are skipped entirely (hard failures).
	var (
		cellErrors       []responses.BulkCellError
		validCells       []*models.CellData
		hardFailCount    int // rows/columns not found — not written
		touchedRowSet    = make(map[string]struct{})
		autoTriggerPairs = make(map[string]map[string]struct{}) // rowID → source columnIDs
	)

	for _, k := range editOrder {
		edit := lastEdit[k]

		if !validRowIDs[edit.RowID] {
			cellErrors = append(cellErrors, responses.BulkCellError{
				RowID:    edit.RowID,
				ColumnID: edit.ColumnID,
				Code:     string(backendErrors.CodeNotFound),
				Message:  "row not found in this table",
			})
			hardFailCount++
			continue
		}

		col, ok := colMap[edit.ColumnID]
		if !ok {
			cellErrors = append(cellErrors, responses.BulkCellError{
				RowID:    edit.RowID,
				ColumnID: edit.ColumnID,
				Code:     string(backendErrors.CodeNotFound),
				Message:  "column not found in this table",
			})
			hardFailCount++
			continue
		}

		if msg := numberCellError(col, edit.Value); msg != "" {
			cellErrors = append(cellErrors, responses.BulkCellError{
				RowID:    edit.RowID,
				ColumnID: edit.ColumnID,
				Code:     string(backendErrors.CodeValidationFailed),
				Message:  msg,
			})
			hardFailCount++
			continue
		}

		cell, errMsg, shouldAutoTrigger := applyCellEdit(col, edit.RowID, edit.ColumnID, edit.Value)
		cell.IsManualOverride = col.ColumnType != "static" && shouldAutoTrigger
		cell.IsStale = false
		cell.ForceOverwriteManualOverride = true
		// Report validation issues in errors[] so the frontend can show inline warnings,
		// but still write the cell (same as single-cell UpdateCell which stores validationError).
		if errMsg != "" {
			cellErrors = append(cellErrors, responses.BulkCellError{
				RowID:    edit.RowID,
				ColumnID: edit.ColumnID,
				Code:     string(backendErrors.CodeValidationFailed),
				Message:  errMsg,
			})
		}

		validCells = append(validCells, cell)
		touchedRowSet[edit.RowID] = struct{}{}
		if shouldAutoTrigger {
			if autoTriggerPairs[edit.RowID] == nil {
				autoTriggerPairs[edit.RowID] = make(map[string]struct{})
			}
			autoTriggerPairs[edit.RowID][edit.ColumnID] = struct{}{}
		}
	}

	// Atomic mode: reject if any edit has a hard failure or validation error.
	// Failed reflects the full rejection (hard failures + validation errors), not just
	// hardFailCount, so the summary is not contradicted by the HTTP 422 status.
	if req.Atomic && len(cellErrors) > 0 {
		resp := buildBulkResponse(req.ClientRequestID, tableID, true, received, deduplicated, 0, len(cellErrors), nil, cellErrors)
		return resp, backendErrors.NewDomainError(
			backendErrors.CodeValidationFailed,
			"atomic bulk update failed: one or more edits are invalid",
			http.StatusUnprocessableEntity,
			nil,
		)
	}

	// Persist all cells (including those with validation warnings)
	applied := len(validCells)
	var (
		rowVersions map[string]int
		oldCells    map[string]*models.CellData
	)
	if applied > 0 {
		var persistErr error
		if req.Atomic {
			persistErr = s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
				var err error
				rowVersions, oldCells, err = s.repo.BulkUpsertCellsVersioned(txCtx, validCells)
				return err
			})
		} else {
			rowVersions, oldCells, persistErr = s.repo.BulkUpsertCellsVersioned(ctx, validCells)
		}
		if persistErr != nil {
			return nil, fmt.Errorf("failed to persist bulk cell edits: %w", persistErr)
		}

		// The writes are committed: record who made them and tell every open browser.
		writes := make([]cellWrite, 0, len(validCells))
		for _, cell := range validCells {
			writes = append(writes, cellWrite{
				RowID: cell.RowID, ColumnID: cell.ColumnID, RowVersion: rowVersions[cell.RowID],
				Old: oldCells[cell.RowID+":"+cell.ColumnID], New: cell,
			})
		}
		actor := actorFor(ctx, userID)
		s.afterCellWrites(ctx, tableID, cellHistorySource(actor, req.Source), req.ClientRequestID, actor, writes)
	}

	// Fire auto-triggers — deduplicated per (rowID, targetColumnID) pair.
	// Target column lookup depends only on srcColID, so resolve once per unique
	// source column before the per-row loop (avoids an N+1 across rows).
	if userID != "" && organizationID != "" {
		uniqueSrcCols := make(map[string]struct{})
		for _, srcColIDs := range autoTriggerPairs {
			for srcColID := range srcColIDs {
				uniqueSrcCols[srcColID] = struct{}{}
			}
		}
		srcToTargets := make(map[string][]string, len(uniqueSrcCols))
		for srcColID := range uniqueSrcCols {
			targetColIDs, autoErr := s.findAutoTriggerTargetColumnIDs(ctx, tableID, workspaceID, srcColID)
			if autoErr != nil || len(targetColIDs) == 0 {
				continue
			}
			srcToTargets[srcColID] = targetColIDs
		}

		firedPairs := make(map[string]struct{})
		for rowID, srcColIDs := range autoTriggerPairs {
			for srcColID := range srcColIDs {
				targetColIDs, ok := srcToTargets[srcColID]
				if !ok {
					continue
				}
				for _, targetColID := range targetColIDs {
					pairKey := rowID + ":" + targetColID
					if _, fired := firedPairs[pairKey]; fired {
						continue
					}
					firedPairs[pairKey] = struct{}{}
					runReq := &requests.RunTableRequest{
						OrganizationID: organizationID,
						TargetType:     requests.JobTargetTypeColumn,
						RowIDs:         []string{rowID},
						ColumnIDs:      []string{targetColID},
						JobType:        "auto_trigger",
						RunDownstream:  true,
					}
					s.runAutoTriggerAsync(ctx, tableID, workspaceID, rowID, srcColID, userID, organizationID, targetColID, runReq)
				}
			}
		}
	}

	// Build response
	updatedRows := make([]responses.BulkUpdatedRow, 0, len(touchedRowSet))
	for rowID := range touchedRowSet {
		updatedRows = append(updatedRows, responses.BulkUpdatedRow{ID: rowID})
	}
	resp := buildBulkResponse(req.ClientRequestID, tableID, req.Atomic, received, deduplicated, applied, hardFailCount, updatedRows, cellErrors)
	if len(rowVersions) > 0 {
		resp.RowVersions = rowVersions
	}

	// Overwrite the processing marker with the final record (longer TTL). Only on
	// successful writes — failed runs let the short processing TTL expire so retries
	// can recover without a 15-minute lockout.
	if applied > 0 && s.redisClient != nil {
		record := bulkCellIdempotencyRecord{
			PayloadHash: incomingHash,
			Response:    *resp,
		}
		if recordJSON, jsonErr := json.Marshal(record); jsonErr == nil {
			if setErr := s.redisClient.Set(ctx, idempotencyKey, string(recordJSON), bulkCellIdempotencyTTL); setErr != nil {
				s.logger.WithError(ctx, setErr).Warn("Bulk cell idempotency Set failed")
			}
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"request_id":          req.ClientRequestID,
		"table_id":            tableID,
		"workspace_id":        workspaceID,
		"source":              req.Source,
		"received":            received,
		"deduplicated":        deduplicated,
		"applied":             applied,
		"failed":              hardFailCount,
		"validation_warnings": len(cellErrors) - hardFailCount,
		"duration_ms":         time.Since(start).Milliseconds(),
	}).Info("Bulk cell update processed")

	return resp, nil
}

// bulkCellIdempotencyKey names the workspace as well as the table, because the key is claimed
// before the table is looked up in the workspace.
func bulkCellIdempotencyKey(workspaceID, tableID, clientRequestID string) string {
	return fmt.Sprintf("backend:bulkcell:%s:%s:%s", workspaceID, tableID, clientRequestID)
}

func extractTableColumnsForCycleCheck(raw interface{}) ([]models.TableColumn, bool) {
	switch v := raw.(type) {
	case []models.TableColumn:
		return v, true
	case []*models.TableColumn:
		out := make([]models.TableColumn, 0, len(v))
		for _, c := range v {
			if c != nil {
				out = append(out, *c)
			}
		}
		return out, true
	default:
		b, err := json.Marshal(raw)
		if err != nil {
			return nil, false
		}
		var cols []models.TableColumn
		if err := json.Unmarshal(b, &cols); err != nil {
			return nil, false
		}
		return cols, true
	}
}

func (s *service) findFirstAutoTriggerTargetColumnID(ctx context.Context, tableID string, workspaceID string, editedColumnID string) (*string, error) {
	ids, err := s.findAutoTriggerTargetColumnIDs(ctx, tableID, workspaceID, editedColumnID)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	first := ids[0]
	return &first, nil
}

func (s *service) findAutoTriggerTargetColumnIDs(ctx context.Context, tableID string, workspaceID string, editedColumnID string) ([]string, error) {
	runnableTypes := []string{"processor", "derived", "out"}

	cols, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, &data.ColumnFilters{ColumnTypes: runnableTypes})
	if err != nil {
		return nil, err
	}

	byID := make(map[string]*models.TableColumn, len(cols))
	autoTrig := make(map[string]bool, len(cols))
	pureDerived := make(map[string]bool, len(cols))
	dependents := make(map[string][]string, len(cols))
	directMatches := make([]string, 0)

	for i := range cols {
		col := &cols[i]
		byID[col.ID] = col
		runSettings := extractRunSettingsFromColumn(*col)
		if runSettings != nil {
			autoTrigger, _ := runSettings["auto_trigger"].(bool)
			autoTrig[col.ID] = autoTrigger
		}
		pureDerived[col.ID] = col.ColumnType == "derived" && !isWaterfallParentColumn(col)

		deps := s.getColumnCycleDependencies(ctx, col)
		if runSettings != nil {
			for _, tc := range toStringSlice(runSettings["trigger_columns"]) {
				if !containsString(deps, tc) {
					deps = append(deps, tc)
				}
			}
		}
		for _, depID := range deps {
			dependents[depID] = append(dependents[depID], col.ID)
		}
		if col.ID == editedColumnID || containsString(deps, editedColumnID) {
			directMatches = append(directMatches, col.ID)
		}
	}

	// feedsAutoTrigger reports whether startID is an auto_trigger column or a pure derived
	// column that transitively feeds (through pure derived columns) an auto_trigger descendant.
	feedsAutoTrigger := func(startID string) bool {
		if autoTrig[startID] {
			return true
		}
		if !pureDerived[startID] {
			return false
		}
		visited := map[string]bool{startID: true}
		queue := []string{startID}
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			for _, nextID := range dependents[curr] {
				if autoTrig[nextID] {
					return true
				}
				if pureDerived[nextID] && !visited[nextID] {
					visited[nextID] = true
					queue = append(queue, nextID)
				}
			}
		}
		return false
	}

	seen := make(map[string]bool, len(directMatches))
	matchedCols := make([]*models.TableColumn, 0, len(directMatches))
	for _, id := range directMatches {
		if seen[id] {
			continue
		}
		col := byID[id]
		if col == nil || !feedsAutoTrigger(id) {
			continue
		}
		seen[id] = true
		matchedCols = append(matchedCols, col)
	}
	sort.SliceStable(matchedCols, func(i, j int) bool {
		if matchedCols[i].ColumnOrder != matchedCols[j].ColumnOrder {
			return matchedCols[i].ColumnOrder < matchedCols[j].ColumnOrder
		}
		return matchedCols[i].ID < matchedCols[j].ID
	})
	matchedCols = pruneOverlappingAutoTriggerTargets(cols, matchedCols)

	out := make([]string, 0, len(matchedCols))
	for _, col := range matchedCols {
		out = append(out, col.ID)
	}
	return out, nil
}

// pruneOverlappingAutoTriggerTargets drops any target that another surviving target already
// reaches downstream through the auto-cascade graph so overlapping auto_trigger columns (e.g.
// X reads W and Y reads W+X) do not run and bill the downstream target twice.
func pruneOverlappingAutoTriggerTargets(cols []models.TableColumn, targets []*models.TableColumn) []*models.TableColumn {
	if len(targets) <= 1 {
		return targets
	}
	providersByParent := make(map[string][]string)
	for i := range cols {
		c := &cols[i]
		if isWaterfallProviderColumn(c) {
			providersByParent[*c.ParentColumnID] = append(providersByParent[*c.ParentColumnID], c.ID)
		}
	}

	targetSet := make(map[string]bool, len(targets))
	for _, t := range targets {
		targetSet[t.ID] = true
	}

	reachedTargets := make(map[string]map[string]bool, len(targets))
	for _, t := range targets {
		seed := make(map[string]bool)
		reached := make(map[string]bool)
		if isWaterfallParentColumn(t) {
			for _, pid := range providersByParent[t.ID] {
				seed[pid] = true
				if targetSet[pid] && pid != t.ID {
					reached[pid] = true
				}
			}
		}
		for _, descID := range downstreamDescendantIDs(cols, t, seed, false) {
			if targetSet[descID] && descID != t.ID {
				reached[descID] = true
			}
		}
		reachedTargets[t.ID] = reached
	}

	pruned := make(map[string]bool, len(targets))
	for i, target := range targets {
		for j, other := range targets {
			if i == j || pruned[other.ID] {
				continue
			}
			if !reachedTargets[other.ID][target.ID] {
				continue
			}
			if !reachedTargets[target.ID][other.ID] || j < i {
				pruned[target.ID] = true
				break
			}
		}
	}

	out := make([]*models.TableColumn, 0, len(targets))
	for _, t := range targets {
		if !pruned[t.ID] {
			out = append(out, t)
		}
	}
	return out
}

// runAutoTriggerAsync dispatches auto-triggered table runs outside the request path
// to keep UpdateCell latency predictable.
//
// The run keeps ctx's values (not its cancellation): for a personal access token that is the
// agent actor, so RunTable checks the token column policy again on the table as it is when
// the run's payload is built, takes the table lock, and stamps the approved columns.
func (s *service) runAutoTriggerAsync(ctx context.Context, tableID, workspaceID, rowID, editedColumnID, userID, organizationID, targetColumnID string, runReq *requests.RunTableRequest) {
	if runReq == nil {
		return
	}

	runReqCopy := *runReq
	baseCtx := context.WithoutCancel(ctx)
	// A token's run fires after its request ended: authorise it again then. A token request
	// without the re-check is refused (fail closed).
	var reauthorize AgentReauthorize
	agent := isAgentCaller(ctx)
	if agent {
		if reauthorize = AgentReauthorizeFrom(ctx); reauthorize == nil {
			reauthorize = func(context.Context) error { return ErrAgentAccessUnavailable }
		}
	}
	s.autoTriggerRuns.Add(1)
	go func() {
		defer s.autoTriggerRuns.Done()
		runCtx, cancel := context.WithTimeout(baseCtx, 2*time.Minute)
		defer cancel()

		fields := map[string]interface{}{
			"table_id":         tableID,
			"workspace_id":     workspaceID,
			"row_id":           rowID,
			"edited_column_id": editedColumnID,
			"target_column_id": targetColumnID,
			"user_id":          userID,
			"organization_id":  organizationID,
		}
		if a, ok := models.ActorFromContext(runCtx); ok && agent {
			fields["agent_grant_id"] = a.ID
		}
		if reauthorize != nil {
			if err := reauthorize(runCtx); err != nil {
				if s.logger != nil {
					fields["reason"] = agentReauthorizeReason(err)
					s.logger.WithFields(runCtx, fields).Warn("Auto-trigger run dropped: token no longer authorised")
				}
				return
			}
		}

		_, runErr := s.RunTable(runCtx, tableID, userID, workspaceID, &runReqCopy)
		if runErr == nil {
			return
		}
		if s.logger != nil {
			s.logger.WithError(runCtx, runErr).WithFields(fields).Warn("Auto-trigger run failed after successful cell update")
		}
		if agent && isAgentTableBusy(runErr) {
			s.recordFailedRunStart(runCtx, tableID, workspaceID, userID, &runReqCopy,
				"the table was busy with other agent requests; this auto-triggered run was not started")
		}
	}()
}

// agentReauthorizeReason names why a re-check refused, without any token material.
func agentReauthorizeReason(err error) string {
	if errors.Is(err, ErrAgentTokenInvalid) {
		return "token_no_longer_valid"
	}
	return "check_unavailable"
}

func isAgentTableBusy(err error) bool {
	var de *backendErrors.DomainError
	return errors.As(err, &de) && (de.Code == "agent_table_busy" || de.Code == "agent_busy")
}

// recordFailedRunStart writes one failed JobQueue entry for a run that could not start, the
// same record a run refused for credits leaves.
func (s *service) recordFailedRunStart(ctx context.Context, tableID, workspaceID, userID string, req *requests.RunTableRequest, message string) {
	// The run's context may be the one that ran out: write the record on a fresh one.
	ctx, cancel := cleanupContext(ctx)
	defer cancel()
	now := time.Now()
	priority := 5
	if req.Priority != nil {
		priority = *req.Priority
	}
	startingRow := 1
	if req.StartingRow != nil {
		startingRow = *req.StartingRow
	}
	job := &models.JobQueue{
		ID:              uuid.Must(uuid.NewV7()).String(),
		OrganizationID:  req.OrganizationID,
		TableInstanceID: tableID,
		JobType:         req.JobType,
		TargetType:      models.JobTargetType(req.TargetType),
		TargetRows:      models.StringArray(req.RowIDs),
		TargetColumns:   models.StringArray(req.ColumnIDs),
		RowLimit:        req.RowLimit,
		StartingRow:     startingRow,
		Priority:        priority,
		Status:          "failed",
		QueuedAt:        now,
		StartedAt:       &now,
		CompletedAt:     &now,
		ErrorMessage:    &message,
		CreatedByUserID: &userID,
	}
	if err := s.repo.CreateJobQueue(ctx, job); err != nil && s.logger != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id": job.ID, "table_id": tableID, "workspace_id": workspaceID,
		}).Warn("Failed to record a run that could not start")
	}
}

// extractRunSettingsFromColumn returns the column's run_settings as the workflow service
// reads them (columnRunSettings).
func extractRunSettingsFromColumn(column models.TableColumn) map[string]interface{} {
	return columnRunSettings(&column)
}

func normalizeConfigMap(raw interface{}) map[string]interface{} {
	raw = unwrapPointerAndInterface(raw)

	switch v := raw.(type) {
	case nil:
		return nil
	case map[string]interface{}:
		return v
	case models.JSONB:
		return map[string]interface{}(v)
	case []byte:
		var m map[string]interface{}
		if err := json.Unmarshal(v, &m); err == nil {
			return m
		}
	case json.RawMessage:
		var m map[string]interface{}
		if err := json.Unmarshal(v, &m); err == nil {
			return m
		}
	case string:
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(v), &m); err == nil {
			return m
		}
	}
	return nil
}

func unwrapPointerAndInterface(raw interface{}) interface{} {
	current := raw
	for current != nil {
		rv := reflect.ValueOf(current)
		switch rv.Kind() {
		case reflect.Ptr:
			if rv.IsNil() {
				return nil
			}
			current = rv.Elem().Interface()
		case reflect.Interface:
			if rv.IsNil() {
				return nil
			}
			current = rv.Elem().Interface()
		default:
			return current
		}
	}
	return nil
}

func toStringSlice(raw interface{}) []string {
	switch v := raw.(type) {
	case []string:
		return v
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if str, ok := item.(string); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func isEmptyUpdatedCellValue(v interface{}) bool {
	if v == nil {
		return true
	}

	if str, ok := v.(string); ok {
		return strings.TrimSpace(str) == ""
	}

	return false
}

func (s *service) GetStatus(ctx context.Context, tableID string, workspaceID string, userID string, targetType string, rowIDs []string, cellID string, columnID string, jobID string) (map[string]interface{}, error) {
	// Fetch table with columns (also validates table belongs to workspace)
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table with columns")
		return nil, fmt.Errorf("table not found or access denied: %w", err)
	}

	// Create a map of columnID to actionID for quick lookup
	columnActionMap := make(map[string]string)
	uniqueActionIDs := make(map[string]bool)
	for _, column := range table.Columns {
		if column.ActionID != nil {
			columnActionMap[column.ID] = *column.ActionID
			uniqueActionIDs[*column.ActionID] = true
		}
	}

	// Batch-fetch all action icons in a single query (eliminates N+1)
	actionIconCache := make(map[string]*string)
	if len(uniqueActionIDs) > 0 {
		actionIDList := make([]string, 0, len(uniqueActionIDs))
		for id := range uniqueActionIDs {
			actionIDList = append(actionIDList, id)
		}
		actions, fetchErr := s.repo.GetActionsByIDs(ctx, actionIDList)
		if fetchErr == nil {
			for i := range actions {
				if actions[i].IconURL != nil {
					actionIconCache[actions[i].ID] = actions[i].IconURL
				}
			}
		}
	}
	lookupActionIconURL := func(actionID string) *string {
		if iconURL, exists := actionIconCache[actionID]; exists {
			return iconURL
		}
		return nil
	}

	var data []map[string]interface{}
	var job *models.JobQueue // Used for jobColumn shouldPoll logic

	switch targetType {
	case "row":
		rows, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, rowIDs)
		if err != nil {
			return nil, fmt.Errorf("failed to get row status: %w", err)
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("no rows found for the provided rowIds")
		}
		data = s.formatRowsStatus(ctx, rows, tableID, columnActionMap, lookupActionIconURL)

	case "column":
		data, err = s.getColumnCellsData(ctx, tableID, workspaceID, columnID, columnActionMap, lookupActionIconURL)
		if err != nil {
			return nil, err
		}

	case "jobColumn":
		// First, get the job to check if it exists and get its status
		job, err = s.repo.GetJobByID(ctx, jobID)
		if err != nil {
			return nil, fmt.Errorf("failed to get job: %w", err)
		}

		// Verify job belongs to the specified table
		if job.TableInstanceID != tableID {
			return nil, fmt.Errorf("job does not belong to this table")
		}

		// Get column cells data using the shared helper
		data, err = s.getColumnCellsData(ctx, tableID, workspaceID, columnID, columnActionMap, lookupActionIconURL)
		if err != nil {
			return nil, err
		}

	case "cell":
		cell, err := s.repo.GetCellByID(ctx, cellID)
		if err != nil {
			return nil, fmt.Errorf("failed to get cell status: %w", err)
		}

		rows, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, []string{cell.RowID})
		if err != nil || len(rows) == 0 {
			return nil, fmt.Errorf("cell does not belong to this table")
		}

		row := rows[0]
		cellData := map[string]interface{}{
			"value":  extractCellValue(cell),
			"status": cell.ProcessingStatus,
		}
		withQueuedFields(cellData, cell)

		// Add iconURL if cell has waterfallSuccessfulProviderId
		if cell.WaterfallSuccessfulProviderID != nil && *cell.WaterfallSuccessfulProviderID != "" {
			if actionID, exists := columnActionMap[*cell.WaterfallSuccessfulProviderID]; exists {
				if iconURL := lookupActionIconURL(actionID); iconURL != nil {
					cellData["iconURL"] = *iconURL
				}
			}
		}

		rowData := map[string]interface{}{
			"id":          row.ID,
			"tableId":     tableID,
			"createdAt":   row.CreatedAt,
			"updatedAt":   row.UpdatedAt,
			cell.ColumnID: cellData,
		}
		data = append(data, rowData)

	default:
		return nil, fmt.Errorf("invalid target type: %s", targetType)
	}

	// Check if should poll
	shouldPoll := false
	empty := ""
	error_message := &empty

	if targetType == "jobColumn" {
		// For jobColumn, polling depends on job status only
		// Poll if job is queued or running
		shouldPoll = (job.Status == "queued" || job.Status == "running")
		error_message = job.ErrorMessage
	} else {
		// For other target types, check cell processing status
		// Poll if any cell is processing or pending, or queued while the table has a live job
		// (a queued cell of an ended job is stuck, not busy).
		tableHasActiveJob := sync.OnceValue(func() bool {
			jobs, err := s.repo.GetJobsByTableInstanceID(ctx, tableID, activeJobStatuses)
			return err != nil || len(jobs) > 0
		})
		for _, row := range data {
			for key, val := range row {
				if key == "id" || key == "tableId" || key == "createdAt" || key == "updatedAt" {
					continue
				}
				if cellData, ok := val.(map[string]interface{}); ok {
					if status, ok := cellData["status"].(string); ok {
						if status == "processing" || status == "pending" || (status == cellStatusQueued && tableHasActiveJob()) {
							shouldPoll = true
							break
						}
					}
				}
			}
			if shouldPoll {
				break
			}
		}
	}

	return map[string]interface{}{
		"data":            data,
		"shouldPoll":      shouldPoll,
		"jobErrorMessage": error_message,
	}, nil
}

// getColumnCellsData fetches and formats cell data for a specified column and all subsequent columns.
// This is reused by both "column" and "jobColumn" target types.
func (s *service) getColumnCellsData(ctx context.Context, tableID string, workspaceID string, columnID string, columnActionMap map[string]string, lookupActionIconURL func(actionID string) *string) ([]map[string]interface{}, error) {
	// Get the requested column to find its ColumnOrder
	requestedColumn, err := s.repo.GetColumnByID(ctx, columnID)
	if err != nil {
		return nil, fmt.Errorf("failed to get column: %w", err)
	}

	// Validate column belongs to table
	if requestedColumn.TableInstanceID != tableID {
		return nil, fmt.Errorf("column does not belong to this table")
	}

	// Get all columns for the table ordered by ColumnOrder
	allColumns, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get table columns: %w", err)
	}

	// Find all columns with ColumnOrder >= requestedColumn.ColumnOrder
	// This includes the requested column and all subsequent columns
	subsequentColumnIDs := make([]string, 0)
	for _, col := range allColumns {
		if col.ColumnOrder >= requestedColumn.ColumnOrder {
			subsequentColumnIDs = append(subsequentColumnIDs, col.ID)
		}
	}

	if len(subsequentColumnIDs) == 0 {
		return nil, fmt.Errorf("no columns found")
	}

	// Get all cells for the requested column and subsequent columns
	cells, err := s.repo.GetCellsByColumnIDs(ctx, tableID, workspaceID, subsequentColumnIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get column status: %w", err)
	}

	// Group cells by row and column
	cellsByRowAndColumn := make(map[string]map[string]models.CellData)
	rowIDSet := make(map[string]bool)
	for _, cell := range cells {
		if cellsByRowAndColumn[cell.RowID] == nil {
			cellsByRowAndColumn[cell.RowID] = make(map[string]models.CellData)
		}
		cellsByRowAndColumn[cell.RowID][cell.ColumnID] = cell
		rowIDSet[cell.RowID] = true
	}

	// Get unique row IDs
	rowIDsList := make([]string, 0, len(rowIDSet))
	for rowID := range rowIDSet {
		rowIDsList = append(rowIDsList, rowID)
	}

	// Get row metadata only (without preloading all cells)
	rows, err := s.repo.GetRowMetadataByIDs(ctx, tableID, workspaceID, rowIDsList)
	if err != nil {
		return nil, fmt.Errorf("failed to get rows: %w", err)
	}

	// Build response with cells for requested column and all subsequent columns
	data := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		rowData := map[string]interface{}{
			"id":        row.ID,
			"tableId":   tableID,
			"createdAt": row.CreatedAt,
			"updatedAt": row.UpdatedAt,
		}

		// Add cells for all subsequent columns (including requested column)
		// Maintain column order in the response
		rowCells := cellsByRowAndColumn[row.ID]
		for _, colID := range subsequentColumnIDs {
			if cell, exists := rowCells[colID]; exists {
				value := extractCellValue(&cell)
				cellData := map[string]interface{}{
					"value":            value,
					"status":           cell.ProcessingStatus,
					"userErrorMessage": cell.UserErrorMessage,
				}
				withQueuedFields(cellData, &cell)

				// Add iconURL if cell has waterfallSuccessfulProviderId
				if cell.WaterfallSuccessfulProviderID != nil && *cell.WaterfallSuccessfulProviderID != "" {
					if actionID, exists := columnActionMap[*cell.WaterfallSuccessfulProviderID]; exists {
						if iconURL := lookupActionIconURL(actionID); iconURL != nil {
							cellData["iconURL"] = *iconURL
						}
					}
				}

				rowData[colID] = cellData
			}
		}

		data = append(data, rowData)
	}

	return data, nil
}

// ==================== TABLE ROW OPERATIONS ====================

func (s *service) AddRowsToTable(ctx context.Context, tableID string, workspaceID string, userID string, req requests.CreateTableRowRequest, maxRows int) ([]models.TableRow, error) {
	// Validate that the table belongs to the specified workspace
	_, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to validate table workspace access")
		return nil, fmt.Errorf("table not found or access denied: %w", err)
	}

	if req.SourceRowID != "" && req.Count != 1 {
		return nil, backendErrors.NewValidationError("Copy one row at a time.", nil)
	}
	// Enforce per-table row cap, workspace-wide row cap, and workspace DB byte quota.
	if err := s.CheckRowLimit(ctx, workspaceID, tableID, req.Count, maxRows); err != nil {
		return nil, err
	}

	if req.SourceRowID != "" {
		source, err := s.repo.GetRowsByIDs(ctx, tableID, workspaceID, []string{req.SourceRowID})
		if err != nil {
			return nil, err
		}
		if len(source) != 1 {
			return nil, backendErrors.NewNotFoundError("Row not found in this table.")
		}
		columns, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, &data.ColumnFilters{ColumnType: "static"})
		if err != nil {
			return nil, err
		}
		inputs := make(map[string]bool, len(columns))
		for _, column := range columns {
			// Action outputs also use the static type, but belong to a parent column.
			if column.ParentColumnID == nil && column.WaterfallGroupID == nil && column.WebhookConfigID == nil && column.ActionID == nil {
				inputs[column.ID] = true
			}
		}
		var rows []models.TableRow
		// Copy only input values, without firing the cell edit auto-triggers.
		err = s.repo.WithTransaction(ctx, func(tx context.Context) error {
			var err error
			rows, err = s.repo.CreateTableRows(tx, tableID, userID, 1)
			if err != nil {
				return err
			}
			var cells []models.CellData
			for _, cell := range source[0].CellDatas {
				if inputs[cell.ColumnID] {
					cells = append(cells, models.CellData{
						RowID: rows[0].ID, ColumnID: cell.ColumnID, ValueText: cell.ValueText,
						ValueNumber: cell.ValueNumber, ValueBoolean: cell.ValueBoolean,
						ValueDate: cell.ValueDate, ValueJson: cell.ValueJson, ValidationError: cell.ValidationError,
					})
				}
			}
			return s.repo.BulkCreateCellData(tx, cells)
		})
		if err != nil {
			return nil, err
		}
		return rows, nil
	}

	rows, err := s.repo.CreateTableRows(ctx, tableID, userID, req.Count)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to add rows to table")
		return nil, fmt.Errorf("failed to add rows: %w", err)
	}
	return rows, nil
}

// ==================== HELPER FUNCTIONS ====================

func extractCellValue(cell *models.CellData) interface{} {
	if cell.ValueText != nil {
		return *cell.ValueText
	}
	if cell.ValueBoolean != nil {
		return *cell.ValueBoolean
	}
	if cell.ValueDate != nil {
		return *cell.ValueDate
	}
	if v := nonNilInterface(cell.ValueNumber); v != nil {
		return formatNumber(v)
	}
	if v := nonNilInterface(cell.ValueJson); v != nil {
		// Decode []byte JSON into structured value to avoid base64 in responses
		if pv, ok := v.(*interface{}); ok && pv != nil {
			v = *pv
		}
		if b, ok := v.([]byte); ok {
			var any interface{}
			if err := json.Unmarshal(b, &any); err == nil {
				return any
			}
		}
		return v
	}
	return nil
}

func nonNilInterface(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map:
		if rv.IsNil() {
			return nil
		}
	}
	return v
}

// formatNumber formats a number value from the database to remove excessive precision
// and trailing zeros, returning integers as integers and decimals with minimal precision
func formatNumber(v interface{}) interface{} {
	if v == nil {
		return nil
	}

	// Dereference any nested pointers to get to the actual value
	// This handles cases like *any -> *string -> "value"
	actualValue := v
	for {
		if ptr, ok := actualValue.(*any); ok && ptr != nil {
			actualValue = *ptr
			continue
		}
		if strPtr, ok := actualValue.(*string); ok && strPtr != nil {
			actualValue = *strPtr
			break
		}
		// No more pointers to dereference
		break
	}

	// Re-check for nil after dereferencing
	if actualValue == nil {
		return nil
	}

	var floatVal float64
	var err error

	// Handle different input types
	switch val := actualValue.(type) {
	case float64:
		floatVal = val
	case float32:
		floatVal = float64(val)
	case int:
		return val
	case int64:
		return val
	case int32:
		return val
	case string:
		// Parse string representation (common with decimal types from DB)
		// First try to clean up trailing zeros if it looks like a decimal string
		val = strings.TrimSpace(val)
		floatVal, err = strconv.ParseFloat(val, 64)
		if err != nil {
			return actualValue // Return dereferenced value if parsing fails
		}
	case []uint8:
		// Handle byte slice (another common format from DB)
		floatVal, err = strconv.ParseFloat(string(val), 64)
		if err != nil {
			return actualValue // Return dereferenced value if parsing fails
		}
	default:
		// Try to convert using fmt.Sprint as last resort
		str := fmt.Sprint(actualValue)
		floatVal, err = strconv.ParseFloat(str, 64)
		if err != nil {
			return actualValue // Return dereferenced value if parsing fails
		}
	}

	// Only return exact integers. Near-integer decimals must survive the readback.
	if integer, fraction := math.Modf(floatVal); fraction == 0 && math.Abs(integer) <= 1<<53-1 {
		return int64(integer)
	}
	return floatVal
}

func (s *service) formatRowsStatus(ctx context.Context, rows []models.TableRow, tableID string, columnActionMap map[string]string, lookupActionIconURL func(actionID string) *string) []map[string]interface{} {
	data := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		rowData := map[string]interface{}{
			"id":        row.ID,
			"tableId":   tableID,
			"createdAt": row.CreatedAt,
			"updatedAt": row.UpdatedAt,
		}

		for _, cell := range row.CellDatas {
			value := extractCellValue(&cell)
			cellData := map[string]interface{}{
				"value":            value,
				"status":           cell.ProcessingStatus,
				"userErrorMessage": cell.UserErrorMessage,
			}
			withQueuedFields(cellData, &cell)

			// Add iconURL if cell has waterfallSuccessfulProviderId
			if cell.WaterfallSuccessfulProviderID != nil && *cell.WaterfallSuccessfulProviderID != "" {
				if actionID, exists := columnActionMap[*cell.WaterfallSuccessfulProviderID]; exists {
					if iconURL := lookupActionIconURL(actionID); iconURL != nil {
						cellData["iconURL"] = *iconURL
					}
				}
			}

			rowData[cell.ColumnID] = cellData
		}

		data = append(data, rowData)
	}
	return data
}

func (s *service) evaluateCondition(ctx context.Context, cond filterCondition, cells map[string]*models.CellData, _ map[string]*models.TableColumn) bool {
	return utils.EvaluateCondition(ctx, cond, cells, s.logger)
}

type filterCondition = utils.FilterCondition

const (
	conditionOpIsEmpty    = utils.ConditionOpIsEmpty
	conditionOpIsNotEmpty = utils.ConditionOpIsNotEmpty
	conditionOpFailed     = utils.ConditionOpFailed
)

// searchTableData searches all cell data in a table for the search query
// Returns row IDs that contain the search term in any of their cells
func (s *service) searchTableData(ctx context.Context, tableID string, workspaceID string, searchQuery string) ([]string, error) {
	if searchQuery == "" {
		return nil, nil
	}

	// Use database-level search for efficiency (single query instead of N+1)
	return s.repo.SearchTableCells(ctx, tableID, workspaceID, searchQuery)
}

// intersectRowIDs returns the intersection of two row ID slices
func (s *service) intersectRowIDs(rowIDs1, rowIDs2 []string) []string {
	// Create a map for faster lookup
	rowIDMap := make(map[string]bool)
	for _, id := range rowIDs1 {
		rowIDMap[id] = true
	}

	// Find intersection
	intersection := make([]string, 0)
	for _, id := range rowIDs2 {
		if rowIDMap[id] {
			intersection = append(intersection, id)
		}
	}

	return intersection
}

// CreateUserWithActivation creates a user in Clerk and sends notification
func (s *service) CreateUserWithActivation(ctx context.Context, req *requests.CreateUserWithActivationRequest) (map[string]interface{}, error) {
	email := req.Email
	firstName := req.FirstName
	lastName := req.LastName

	// Check if user already exists
	existingUser, err := s.repo.GetUserByEmail(ctx, email)
	if err == nil && existingUser != nil {
		return nil, fmt.Errorf("user with email %s already exists", email)
	}

	// Create user in Clerk
	clerkUser, err := s.clerkClient.CreateUser(ctx, email, firstName, lastName)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create user in Clerk")
		return nil, fmt.Errorf("failed to create user in Clerk: %w", err)
	}

	s.logger.WithContext(ctx).Info(fmt.Sprintf("Created Clerk user %s for email %s", clerkUser.ID, email))

	// Send access granted email notification
	notificationID := uuid.New().String()
	payload := &events.NotificationPayload{
		Type:               events.NotificationTypeAccessGranted,
		NotificationID:     notificationID,
		RecipientIDs:       []string{email},
		Channel:            events.NotificationChannelEmail,
		RecipientFirstName: firstName,
	}
	if err := s.eventProducer.PublishNotification(ctx, payload); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"email": email,
		}).Error("Failed to send access granted notification email")
		// Don't fail the signup - just log the error
	}

	return map[string]interface{}{
		"message": "User created successfully in Clerk. Please complete signup by logging in.",
		"data": map[string]interface{}{
			"clerkUserId": clerkUser.ID,
			"email":       email,
		},
	}, nil
}

// ==================== Audit Log  OPERATIONS ====================
func (s *service) GetAuditLogs(ctx context.Context, filters map[string]interface{}, limit int, offset int) ([]models.AuditLog, int, error) {
	logs, total, err := s.repo.GetAuditLogs(ctx, filters, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("service failed to fetch audit logs: %w", err)
	}
	return logs, total, nil
}
