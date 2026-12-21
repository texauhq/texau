package processor

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
)

// TestResolveRichAPIAccountOverride exercises Task 5.3 of the RichAPI integration:
// when the action's package is RichAPI and the workspace has a verified connection,
// the column's originally-configured AccountID must be overridden with the user's own
// verified WorkspaceApiKey ID so the real HTTP call (and credential resolution in
// utils/auth_helper.go's GetCredentials) routes through and is billed to their own
// RichAPI account instead of TexAu's platform key.
func TestResolveRichAPIAccountOverride(t *testing.T) {
	tests := []struct {
		name                string
		packageKey          string
		workspaceID         string
		verifiedAccountID   string // empty means redis flag absent
		initialAccountID    string
		nilNode             bool
		nilColumnConfig     bool
		expectUsedOwnAcctID bool
		expectFinalAcctID   string
	}{
		{
			name:                "verified richapi workspace overrides account id",
			packageKey:          "texau-v3-package",
			workspaceID:         "workspace-1",
			verifiedAccountID:   "user-own-account-id",
			initialAccountID:    "platform-default-account",
			expectUsedOwnAcctID: true,
			expectFinalAcctID:   "user-own-account-id",
		},
		{
			name:                "unverified richapi workspace leaves account id untouched",
			packageKey:          "texau-v3-package",
			workspaceID:         "workspace-1",
			verifiedAccountID:   "",
			initialAccountID:    "platform-default-account",
			expectUsedOwnAcctID: false,
			expectFinalAcctID:   "platform-default-account",
		},
		{
			name:                "non-richapi package never overrides, even if flag happens to be set",
			packageKey:          "some-other-package",
			workspaceID:         "workspace-1",
			verifiedAccountID:   "user-own-account-id",
			initialAccountID:    "platform-default-account",
			expectUsedOwnAcctID: false,
			expectFinalAcctID:   "platform-default-account",
		},
		{
			name:                "empty workspaceID fails closed",
			packageKey:          "texau-v3-package",
			workspaceID:         "",
			verifiedAccountID:   "user-own-account-id",
			initialAccountID:    "platform-default-account",
			expectUsedOwnAcctID: false,
			expectFinalAcctID:   "platform-default-account",
		},
		{
			name:                "nil node stays unchanged",
			packageKey:          "texau-v3-package",
			workspaceID:         "workspace-1",
			verifiedAccountID:   "user-own-account-id",
			nilNode:             true,
			expectUsedOwnAcctID: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			redisClient := &stubRedisClient{}
			dataManager := mocks.NewMockDataManager(t)
			if tt.verifiedAccountID != "" {
				_ = redisClient.Set(context.Background(), "richapi:verified:"+tt.workspaceID, tt.verifiedAccountID, 0)
			} else if tt.workspaceID != "" {
				dataManager.EXPECT().GetActiveRichAPIWorkspaceKey(mock.Anything, tt.workspaceID).
					Return(nil, gorm.ErrRecordNotFound)
			}
			if tt.expectUsedOwnAcctID {
				dataManager.EXPECT().GetActiveRichAPIWorkspaceKey(mock.Anything, tt.workspaceID).
					Return(&entities.OrganizationApiKey{ID: tt.verifiedAccountID, PackageID: "pkg-richapi-connect", VerificationStatus: &verifiedRichAPIStatus}, nil)
			}
			pkg := &entities.ActionPackage{PackageKey: tt.packageKey}

			var node *entities.Node
			if !tt.nilNode {
				node = &entities.Node{ColumnConfig: &entities.ColumnConfig{AccountID: tt.initialAccountID}}
				if tt.nilColumnConfig {
					node.ColumnConfig = nil
				}
			}

			resolvedNode, credentialPackageID, err := engines.ResolveRichAPIAccountOverride(context.Background(), redisClient, dataManager, tt.workspaceID, pkg, node)

			if tt.workspaceID == "" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			if tt.expectUsedOwnAcctID {
				assert.Equal(t, "pkg-richapi-connect", credentialPackageID)
			} else {
				assert.Empty(t, credentialPackageID)
			}
			if resolvedNode != nil && resolvedNode.ColumnConfig != nil {
				assert.Equal(t, tt.expectFinalAcctID, resolvedNode.ColumnConfig.AccountID, "AccountID")
				assert.Equal(t, tt.initialAccountID, node.ColumnConfig.AccountID, "original account")
			}
		})
	}
}

func TestQA21RichAPIDurableLookupFailureAndStaleConnection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		lookupErr error
		want      string
	}{
		{name: "store outage", lookupErr: errors.New("db unavailable"), want: "could not check the workspace RichAPI connection"},
		{name: "stale cached connection", lookupErr: gorm.ErrRecordNotFound, want: "reconnect the RichAPI key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			redisClient := &stubRedisClient{}
			require.NoError(t, redisClient.Set(ctx, "richapi:verified:workspace-1", "stale", 0))
			dm := mocks.NewMockDataManager(t)
			dm.EXPECT().GetActiveRichAPIWorkspaceKey(ctx, "workspace-1").Return(nil, tc.lookupErr)
			pkg := &entities.ActionPackage{PackageKey: engines.RichAPIPackageKey}
			node := &entities.Node{ColumnConfig: &entities.ColumnConfig{AccountID: "hosted-account"}}
			resolvedNode, packageID, err := engines.ResolveRichAPIAccountOverride(ctx, redisClient, dm, "workspace-1", pkg, node)
			require.ErrorContains(t, err, tc.want)
			assert.Empty(t, packageID)
			assert.Same(t, node, resolvedNode)
		})
	}
}

func TestQA21ProcessorRowCacheUsesBoundAccount(t *testing.T) {
	req := richAPIGateRequest()
	before := processorRowAPICacheKey("action-1", req)
	req.Node.ColumnConfig.AccountID = "verified-account"
	require.NotEqual(t, before, processorRowAPICacheKey("action-1", req))
}

type failedRichAPICache struct{ stubRedisClient }

func (*failedRichAPICache) Get(context.Context, string, *string) error {
	return errors.New("Redis timeout")
}

func TestQA21InvalidActiveRichAPIAccountStopsHostedFallback(t *testing.T) {
	invalid := "error"
	for _, tc := range []struct {
		name   string
		cache  clients.RedisClient
		status *string
	}{
		{name: "cache unavailable", cache: &failedRichAPICache{}, status: &invalid},
		{name: "cache empty", cache: &stubRedisClient{}, status: &invalid},
		{name: "verification pending", cache: &stubRedisClient{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			dm := mocks.NewMockDataManager(t)
			dm.EXPECT().GetActiveRichAPIWorkspaceKey(ctx, "workspace-1").
				Return(&entities.OrganizationApiKey{ID: "invalid-account", PackageID: "richapi-connect", IsActive: true, VerificationStatus: tc.status}, nil).Once()
			pkg := &entities.ActionPackage{PackageKey: engines.RichAPIPackageKey}
			node := &entities.Node{ColumnConfig: &entities.ColumnConfig{AccountID: "hosted-account"}}
			got, packageID, err := engines.ResolveRichAPIAccountOverride(ctx, tc.cache, dm, "workspace-1", pkg, node)
			require.ErrorContains(t, err, data.RichAPIInvalidKeyPrefix)
			require.Empty(t, packageID)
			require.Same(t, node, got)
		})
	}
}

func TestQA21HostedFallbackRequiresDurableAbsenceDuringCacheFailure(t *testing.T) {
	ctx := context.Background()
	dm := mocks.NewMockDataManager(t)
	dm.EXPECT().GetActiveRichAPIWorkspaceKey(ctx, "workspace-1").Return(nil, gorm.ErrRecordNotFound).Once()
	pkg := &entities.ActionPackage{PackageKey: engines.RichAPIPackageKey}
	node := &entities.Node{ColumnConfig: &entities.ColumnConfig{AccountID: "hosted-account"}}
	got, packageID, err := engines.ResolveRichAPIAccountOverride(ctx, &failedRichAPICache{}, dm, "workspace-1", pkg, node)
	require.NoError(t, err)
	require.Empty(t, packageID)
	require.Same(t, node, got)
}
