package processor

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const richAPIGateWorkspaceID = "workspace-1"

var verifiedRichAPIStatus = "verified"

// countingTransport records HTTP calls. The gate must return before any request.
type countingTransport struct {
	calls int
}

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.calls++
	return nil, errors.New("http client must not be called")
}

// newRichAPIGateEngine builds an engine the way richapi_account_override_test.go
// fakes Redis and the data manager. actionConfig is attached to the registry so
// a caller can force a post-gate failure (invalid JSON) without reaching HTTP.
func newRichAPIGateEngine(t *testing.T, features edition.Features, verifiedAccountID string, actionConfig *string) (*Engine, *mocks.MockDataManager, *countingTransport) {
	t.Helper()

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}
	dataManager := mocks.NewMockDataManager(t)
	if verifiedAccountID != "" {
		_ = redisClient.Set(context.Background(), "richapi:verified:"+richAPIGateWorkspaceID, verifiedAccountID, 0)
		dataManager.EXPECT().GetActiveRichAPIWorkspaceKey(mock.Anything, richAPIGateWorkspaceID).
			Return(&entities.OrganizationApiKey{ID: verifiedAccountID, PackageID: "pkg-richapi-connect", VerificationStatus: &verifiedRichAPIStatus}, nil)
	} else if !features.PlatformProvidersEnabled {
		dataManager.EXPECT().
			GetActiveRichAPIWorkspaceKey(mock.Anything, richAPIGateWorkspaceID).
			Return(nil, gorm.ErrRecordNotFound)
	}

	cache := mocks.NewMockRedisCacheManager(t)
	cache.EXPECT().GetActionRegistry(mock.Anything, "action-1").Return(&entities.ActionRegistry{
		ID:           "action-1",
		PackageID:    "pkg-1",
		IsActive:     true,
		ActionConfig: actionConfig,
	}, nil)
	cache.EXPECT().GetActionPackage(mock.Anything, "pkg-1").Return(&entities.ActionPackage{
		ID:         "pkg-1",
		PackageKey: richAPIPackageKey,
		AuthConfig: "",
	}, nil)

	transport := &countingTransport{}
	httpClient := &http.Client{Transport: transport}
	engine := &Engine{
		dataManager:       dataManager,
		cacheManager:      cache,
		redisClient:       redisClient,
		logger:            logger,
		httpClient:        httpClient,
		credentialsHelper: engines.NewCredentialsHelper(dataManager, stubSecretsManager{}, logger, nil),
		authHelper:        utils.NewAuthHelper(logger, httpClient),
		config: &entities.Config{
			Features:         features,
			LogLevel:         "error",
			MockModeStrategy: "off",
		},
	}
	return engine, dataManager, transport
}

func richAPIGateRequest() *utils.ExecutionRequest {
	return &utils.ExecutionRequest{
		WorkspaceID: richAPIGateWorkspaceID,
		RowId:       "row-1",
		JobID:       "job-1",
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				AccountID: "platform-default-account",
				ActionID:  "action-1",
			},
		},
	}
}

func TestExecuteAPICall_PlatformOff_NoKey_FailsWithCode(t *testing.T) {
	engine, dataManager, transport := newRichAPIGateEngine(t, edition.Defaults(edition.OSS), "", nil)

	result, err := engine.executeAPICall(context.Background(), richAPIGateRequest(), "action-1")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, entities.CellStatusFailed, result.Status)
	require.Error(t, result.Error)
	assert.True(t, strings.HasPrefix(result.Error.Error(), data.RichAPINotConnectedPrefix), result.Error.Error())
	assert.Equal(t, 0, transport.calls, "http client must not be called")
	dataManager.AssertNotCalled(t, "GetOrganizationApiKeyByID", mock.Anything, mock.Anything)
}

func TestExecuteAPICall_PlatformOff_WithKey_Proceeds(t *testing.T) {
	// Invalid action config is parsed after the gate. A prefix error means the
	// gate fired; a parse error means execution continued.
	bad := "not-json"
	engine, _, _ := newRichAPIGateEngine(t, edition.Defaults(edition.OSS), "user-own-account-id", &bad)

	result, err := engine.executeAPICall(context.Background(), richAPIGateRequest(), "action-1")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Error(t, result.Error)
	assert.NotContains(t, result.Error.Error(), data.RichAPINotConnectedPrefix)
	assert.Contains(t, result.Error.Error(), "failed to parse action config")
}

func TestExecuteAPICall_Hosted_MissingPlatformCredentialsFailsClosed(t *testing.T) {
	bad := "not-json"
	engine, _, _ := newRichAPIGateEngine(t, edition.Defaults(edition.Hosted), "", &bad)

	result, err := engine.executeAPICall(context.Background(), richAPIGateRequest(), "action-1")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Error(t, result.Error)
	assert.NotContains(t, result.Error.Error(), data.RichAPINotConnectedPrefix)
	assert.Contains(t, result.Error.Error(), "platform credentials are not configured")
}
