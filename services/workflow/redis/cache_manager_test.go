package redis

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
)

func TestGetActionRegistry_CacheHit(t *testing.T) {
	ctx := context.Background()
	actionID := "test-action-123"

	// Create mock objects
	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	// Create test data
	expectedAction := &entities.ActionRegistry{
		ID:         actionID,
		ActionName: "Test Action",
	}
	cachedData, _ := json.Marshal(expectedAction)
	cachedString := string(cachedData)

	// Setup mock expectations
	mockRedis.EXPECT().
		Get(ctx, "actionid:test-action-123", mock.AnythingOfType("*string")).
		Run(func(ctx context.Context, key string, dest *string) {
			*dest = cachedString
		}).
		Return(nil)

	// Execute
	result, err := cm.GetActionRegistry(ctx, actionID)

	// Assert
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, actionID, result.ID)
	assert.Equal(t, "Test Action", result.ActionName)
}

func TestGetActionRegistry_CacheMiss_DBSuccess(t *testing.T) {
	ctx := context.Background()
	actionID := "test-action-456"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedAction := &entities.ActionRegistry{
		ID:         actionID,
		ActionName: "Test Action from DB",
	}

	// Setup mock expectations - cache miss
	mockRedis.EXPECT().
		Get(ctx, "actionid:test-action-456", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	// DB returns the action
	mockDataManager.EXPECT().
		GetActionRegistryFromDB(ctx, actionID).
		Return(expectedAction, nil)

	// Cache set should be called
	mockRedis.EXPECT().
		Set(ctx, "actionid:test-action-456", mock.Anything, mock.Anything).
		Return(nil)

	// Execute
	result, err := cm.GetActionRegistry(ctx, actionID)

	// Assert
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, actionID, result.ID)
	assert.Equal(t, "Test Action from DB", result.ActionName)
}

func TestGetActionRegistry_CacheMiss_DBError(t *testing.T) {
	ctx := context.Background()
	actionID := "test-action-789"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	// Setup mock expectations - cache miss
	mockRedis.EXPECT().
		Get(ctx, "actionid:test-action-789", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	// DB returns error
	mockDataManager.EXPECT().
		GetActionRegistryFromDB(ctx, actionID).
		Return(nil, errors.New("database error"))

	// Execute
	result, err := cm.GetActionRegistry(ctx, actionID)

	// Assert
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "database error")
}

func TestGetActionPackage_CacheHit(t *testing.T) {
	ctx := context.Background()
	packageID := "test-package-123"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedPackage := &entities.ActionPackage{
		ID:          packageID,
		DisplayName: "Test Package",
	}
	cachedData, _ := json.Marshal(expectedPackage)
	cachedString := string(cachedData)

	mockRedis.EXPECT().
		Get(ctx, "packageid:test-package-123", mock.AnythingOfType("*string")).
		Run(func(ctx context.Context, key string, dest *string) {
			*dest = cachedString
		}).
		Return(nil)

	result, err := cm.GetActionPackage(ctx, packageID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, packageID, result.ID)
	assert.Equal(t, "Test Package", result.DisplayName)
}

func TestGetActionPackage_CacheMiss_DBSuccess(t *testing.T) {
	ctx := context.Background()
	packageID := "test-package-456"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedPackage := &entities.ActionPackage{
		ID:          packageID,
		DisplayName: "Test Package from DB",
	}

	mockRedis.EXPECT().
		Get(ctx, "packageid:test-package-456", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	mockDataManager.EXPECT().
		GetActionPackageFromDB(ctx, packageID).
		Return(expectedPackage, nil)

	mockRedis.EXPECT().
		Set(ctx, "packageid:test-package-456", mock.Anything, mock.Anything).
		Return(nil)

	result, err := cm.GetActionPackage(ctx, packageID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, packageID, result.ID)
}

func TestGetActionPackage_DBError(t *testing.T) {
	ctx := context.Background()
	packageID := "test-package-789"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	mockRedis.EXPECT().
		Get(ctx, "packageid:test-package-789", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	mockDataManager.EXPECT().
		GetActionPackageFromDB(ctx, packageID).
		Return(nil, errors.New("database error"))

	result, err := cm.GetActionPackage(ctx, packageID)

	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestGetWaterfallTemplate_CacheHit(t *testing.T) {
	ctx := context.Background()
	waterfallID := "test-waterfall-123"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedTemplate := &entities.WaterfallTemplate{
		ID:                 waterfallID,
		TemplateName:       "Test Waterfall",
		ActionOutputFields: "{}",
	}
	cachedData, _ := json.Marshal(expectedTemplate)
	cachedString := string(cachedData)

	mockRedis.EXPECT().
		Get(ctx, "waterfalltemplateid:test-waterfall-123", mock.AnythingOfType("*string")).
		Run(func(ctx context.Context, key string, dest *string) {
			*dest = cachedString
		}).
		Return(nil)

	result, err := cm.GetWaterfallTemplate(ctx, waterfallID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, waterfallID, result.ID)
}

func TestGetWaterfallTemplate_DBSuccess(t *testing.T) {
	ctx := context.Background()
	waterfallID := "test-waterfall-456"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedTemplate := &entities.WaterfallTemplate{
		ID:           waterfallID,
		TemplateName: "Test Waterfall from DB",
	}

	mockRedis.EXPECT().
		Get(ctx, "waterfalltemplateid:test-waterfall-456", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	mockDataManager.EXPECT().
		GetWaterfallTemplateFromDB(ctx, waterfallID).
		Return(expectedTemplate, nil)

	mockRedis.EXPECT().
		Set(ctx, "waterfalltemplateid:test-waterfall-456", mock.Anything, mock.Anything).
		Return(nil)

	result, err := cm.GetWaterfallTemplate(ctx, waterfallID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, waterfallID, result.ID)
}

func TestGetOrganizationApiKey_CacheHit(t *testing.T) {
	ctx := context.Background()
	orgID := "org-123"
	workspaceID := "ws-123"
	packageID := "pkg-456"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedApiKey := &entities.OrganizationApiKey{
		OrganizationID: orgID,
		WorkspaceID:    &workspaceID,
		PackageID:      packageID,
		KeyName:        "test-api-key",
	}
	cachedData, _ := json.Marshal(expectedApiKey)
	cachedString := string(cachedData)

	mockRedis.EXPECT().
		Get(ctx, "orgapikey:org-123:ws-123:pkg-456", mock.AnythingOfType("*string")).
		Run(func(ctx context.Context, key string, dest *string) {
			*dest = cachedString
		}).
		Return(nil)

	result, err := cm.GetOrganizationApiKey(ctx, orgID, workspaceID, packageID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, orgID, result.OrganizationID)
	assert.Equal(t, packageID, result.PackageID)
	if assert.NotNil(t, result.WorkspaceID) {
		assert.Equal(t, workspaceID, *result.WorkspaceID)
	}
}

func TestGetOrganizationApiKey_DBSuccess(t *testing.T) {
	ctx := context.Background()
	orgID := "org-789"
	workspaceID := "ws-789"
	packageID := "pkg-101"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedApiKey := &entities.OrganizationApiKey{
		OrganizationID: orgID,
		WorkspaceID:    &workspaceID,
		PackageID:      packageID,
		KeyName:        "test-api-key-from-db",
	}

	mockRedis.EXPECT().
		Get(ctx, "orgapikey:org-789:ws-789:pkg-101", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	mockDataManager.EXPECT().
		GetOrganizationApiKeyFromDB(ctx, orgID, workspaceID, packageID).
		Return(expectedApiKey, nil)

	mockRedis.EXPECT().
		Set(ctx, "orgapikey:org-789:ws-789:pkg-101", mock.Anything, mock.Anything).
		Return(nil)

	result, err := cm.GetOrganizationApiKey(ctx, orgID, workspaceID, packageID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, orgID, result.OrganizationID)
	if assert.NotNil(t, result.WorkspaceID) {
		assert.Equal(t, workspaceID, *result.WorkspaceID)
	}
}

func TestGetOrganizationApiKey_WorkspaceIsolation(t *testing.T) {
	ctx := context.Background()
	orgID := "org-1"
	wsA := "ws-a"
	wsB := "ws-b"
	packageID := "pkg-1"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	keyA := &entities.OrganizationApiKey{ID: "key-a", OrganizationID: orgID, WorkspaceID: &wsA, PackageID: packageID, KeyName: "Key A"}
	keyB := &entities.OrganizationApiKey{ID: "key-b", OrganizationID: orgID, WorkspaceID: &wsB, PackageID: packageID, KeyName: "Key B"}
	rawA, _ := json.Marshal(keyA)
	rawB, _ := json.Marshal(keyB)

	mockRedis.EXPECT().
		Get(ctx, "orgapikey:org-1:ws-a:pkg-1", mock.AnythingOfType("*string")).
		Run(func(ctx context.Context, key string, dest *string) { *dest = string(rawA) }).
		Return(nil)
	mockRedis.EXPECT().
		Get(ctx, "orgapikey:org-1:ws-b:pkg-1", mock.AnythingOfType("*string")).
		Run(func(ctx context.Context, key string, dest *string) { *dest = string(rawB) }).
		Return(nil)

	gotA, errA := cm.GetOrganizationApiKey(ctx, orgID, wsA, packageID)
	gotB, errB := cm.GetOrganizationApiKey(ctx, orgID, wsB, packageID)

	assert.NoError(t, errA)
	assert.NoError(t, errB)
	assert.Equal(t, "key-a", gotA.ID)
	assert.Equal(t, "key-b", gotB.ID)
}

func TestGetAIModel_CacheHit(t *testing.T) {
	ctx := context.Background()
	modelID := "model-123"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedModel := &entities.AIModel{
		ID:   modelID,
		Name: "Test AI Model",
	}
	cachedData, _ := json.Marshal(expectedModel)
	cachedString := string(cachedData)

	mockRedis.EXPECT().
		Get(ctx, "aimodelid:model-123", mock.AnythingOfType("*string")).
		Run(func(ctx context.Context, key string, dest *string) {
			*dest = cachedString
		}).
		Return(nil)

	result, err := cm.GetAIModel(ctx, modelID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, modelID, result.ID)
}

func TestGetAIModel_DBSuccess(t *testing.T) {
	ctx := context.Background()
	modelID := "model-456"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	expectedModel := &entities.AIModel{
		ID:   modelID,
		Name: "Test AI Model from DB",
	}

	mockRedis.EXPECT().
		Get(ctx, "aimodelid:model-456", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	mockDataManager.EXPECT().
		GetAIModelFromDB(ctx, modelID).
		Return(expectedModel, nil)

	mockRedis.EXPECT().
		Set(ctx, "aimodelid:model-456", mock.Anything, mock.Anything).
		Return(nil)

	result, err := cm.GetAIModel(ctx, modelID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, modelID, result.ID)
}

func TestGetAIModel_DBError(t *testing.T) {
	ctx := context.Background()
	modelID := "model-789"

	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	mockRedis.EXPECT().
		Get(ctx, "aimodelid:model-789", mock.AnythingOfType("*string")).
		Return(errors.New("cache miss"))

	mockDataManager.EXPECT().
		GetAIModelFromDB(ctx, modelID).
		Return(nil, errors.New("database error"))

	result, err := cm.GetAIModel(ctx, modelID)

	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestNewCacheManager_Creation(t *testing.T) {
	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	assert.NotNil(t, cm)
}

func TestPreloadCache_OrganizationApiKeyMultiWorkspaceIsolation(t *testing.T) {
	mockRedis := mocks.NewMockClientsRedisClient(t)
	mockDataManager := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	cm := NewCacheManager(mockRedis, mockDataManager, logger)

	ws1 := "ws-1"
	ws2 := "ws-2"

	mockDataManager.EXPECT().GetAllActionRegistries(mock.Anything).Return(map[string]*entities.ActionRegistry{}, nil)
	mockDataManager.EXPECT().GetAllActionPackages(mock.Anything).Return(map[string]*entities.ActionPackage{}, nil)
	mockDataManager.EXPECT().GetAllWaterfallTemplates(mock.Anything).Return(map[string]*entities.WaterfallTemplate{}, nil)
	mockDataManager.EXPECT().GetAllOrganizationApiKeys(mock.Anything).Return(map[string]*entities.OrganizationApiKey{
		"org-1-ws-1-pkg-1": {ID: "key-1", OrganizationID: "org-1", WorkspaceID: &ws1, PackageID: "pkg-1", KeyName: "WS1"},
		"org-1-ws-2-pkg-1": {ID: "key-2", OrganizationID: "org-1", WorkspaceID: &ws2, PackageID: "pkg-1", KeyName: "WS2"},
	}, nil)
	mockDataManager.EXPECT().GetAllAIModels(mock.Anything).Return(map[string]*entities.AIModel{}, nil)

	mockRedis.EXPECT().Set(mock.Anything, "orgapikey:org-1:ws-1:pkg-1", mock.Anything, mock.Anything).Return(nil).Once()
	mockRedis.EXPECT().Set(mock.Anything, "orgapikey:org-1:ws-2:pkg-1", mock.Anything, mock.Anything).Return(nil).Once()

	err := cm.PreloadCache()
	assert.NoError(t, err)
}
