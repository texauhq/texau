package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// GetActionRegistry retrieves ActionRegistry from cache or DB with fallback
func (cm *cacheManager) GetActionRegistry(ctx context.Context, actionID string) (*entities.ActionRegistry, error) {
	cacheKey := fmt.Sprintf("actionid:%s", actionID)

	// Try to get from Redis first
	var cached string
	if err := cm.redisClient.Get(ctx, cacheKey, &cached); err == nil && cached != "" {
		var action entities.ActionRegistry
		if err := json.Unmarshal([]byte(cached), &action); err == nil {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"action_id": actionID,
				"source":    "cache",
			}).Debug("Retrieved ActionRegistry from cache")
			return &action, nil
		}
	}

	// Not in cache or unmarshal failed, get from DB
	action, err := cm.pgManager.GetActionRegistryFromDB(ctx, actionID)
	if err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_id": actionID,
		}).Error("Failed to get ActionRegistry from DB")
		return nil, err
	}

	// Store in Redis for future use
	if data, err := json.Marshal(action); err == nil {
		if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err != nil {
			cm.logger.WithError(ctx, err).Warn("Failed to cache ActionRegistry in Redis")
		} else {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"action_id": actionID,
				"source":    "db",
			}).Debug("Retrieved ActionRegistry from DB and cached")
		}
	}

	return action, nil
}

// GetActionPackage retrieves ActionPackage from cache or DB with fallback
func (cm *cacheManager) GetActionPackage(ctx context.Context, packageID string) (*entities.ActionPackage, error) {
	cacheKey := fmt.Sprintf("packageid:%s", packageID)

	// Try to get from Redis first
	var cached string
	if err := cm.redisClient.Get(ctx, cacheKey, &cached); err == nil && cached != "" {
		var pkg entities.ActionPackage
		if err := json.Unmarshal([]byte(cached), &pkg); err == nil {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"package_id": packageID,
				"source":     "cache",
			}).Debug("Retrieved ActionPackage from cache")
			return &pkg, nil
		}
	}

	// Not in cache or unmarshal failed, get from DB
	pkg, err := cm.pgManager.GetActionPackageFromDB(ctx, packageID)
	if err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_id": packageID,
		}).Error("Failed to get ActionPackage from DB")
		return nil, err
	}

	// Store in Redis for future use
	if data, err := json.Marshal(pkg); err == nil {
		if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err != nil {
			cm.logger.WithError(ctx, err).Warn("Failed to cache ActionPackage in Redis")
		} else {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"package_id": packageID,
				"source":     "db",
			}).Debug("Retrieved ActionPackage from DB and cached")
		}
	}

	return pkg, nil
}

// GetWaterfallTemplate retrieves WaterfallTemplate from cache or DB with fallback
func (cm *cacheManager) GetWaterfallTemplate(ctx context.Context, waterfallID string) (*entities.WaterfallTemplate, error) {
	cacheKey := fmt.Sprintf("waterfalltemplateid:%s", waterfallID)

	// Try to get from Redis first
	var cached string
	if err := cm.redisClient.Get(ctx, cacheKey, &cached); err == nil && cached != "" {
		var waterfall entities.WaterfallTemplate
		if err := json.Unmarshal([]byte(cached), &waterfall); err == nil {
			// SELF-HEALING: If ActionOutputFields is missing/empty, it might be a stale cache entry
			// from before the field was added. Skip returning from cache to force DB fetch.
			// This ensures the new field is populated if it exists in DB.
			if waterfall.ActionOutputFields != "" {
				cm.logger.WithFields(ctx, map[string]interface{}{
					"waterfall_id": waterfallID,
					"source":       "cache",
				}).Debug("Retrieved WaterfallTemplate from cache")
				return &waterfall, nil
			}
		}
	}

	// Not in cache or unmarshal failed, get from DB
	waterfall, err := cm.pgManager.GetWaterfallTemplateFromDB(ctx, waterfallID)
	if err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"waterfall_id": waterfallID,
		}).Error("Failed to get WaterfallTemplate from DB")
		return nil, err
	}

	// Store in Redis for future use
	if data, err := json.Marshal(waterfall); err == nil {
		if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err != nil {
			cm.logger.WithError(ctx, err).Warn("Failed to cache WaterfallTemplate in Redis")
		} else {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"waterfall_id": waterfallID,
				"source":       "db",
			}).Debug("Retrieved WaterfallTemplate from DB and cached")
		}
	}

	return waterfall, nil
}

func organizationApiKeyCacheKey(organizationID, workspaceID, packageID string) string {
	return fmt.Sprintf("orgapikey:%s:%s:%s", organizationID, workspaceID, packageID)
}

// GetOrganizationApiKey retrieves OrganizationApiKey from cache or DB with fallback
func (cm *cacheManager) GetOrganizationApiKey(ctx context.Context, organizationID, workspaceID, packageID string) (*entities.OrganizationApiKey, error) {
	cacheKey := organizationApiKeyCacheKey(organizationID, workspaceID, packageID)

	// Try to get from Redis first
	var cached string
	if err := cm.redisClient.Get(ctx, cacheKey, &cached); err == nil && cached != "" {
		var apiKey entities.OrganizationApiKey
		if err := json.Unmarshal([]byte(cached), &apiKey); err == nil {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"organization_id": organizationID,
				"workspace_id":    workspaceID,
				"package_id":      packageID,
				"source":          "cache",
			}).Debug("Retrieved OrganizationApiKey from cache")
			return &apiKey, nil
		}
	}

	// Not in cache or unmarshal failed, get from DB
	apiKey, err := cm.pgManager.GetOrganizationApiKeyFromDB(ctx, organizationID, workspaceID, packageID)
	if err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"organization_id": organizationID,
			"workspace_id":    workspaceID,
			"package_id":      packageID,
		}).Error("Failed to get OrganizationApiKey from DB")
		return nil, err
	}

	// Store in Redis for future use
	if data, err := json.Marshal(apiKey); err == nil {
		if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err != nil {
			cm.logger.WithError(ctx, err).Warn("Failed to cache OrganizationApiKey in Redis")
		} else {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"organization_id": organizationID,
				"workspace_id":    workspaceID,
				"package_id":      packageID,
				"source":          "db",
			}).Debug("Retrieved OrganizationApiKey from DB and cached")
		}
	}

	return apiKey, nil
}

// GetAIModel retrieves AIModel from cache or DB with fallback
func (cm *cacheManager) GetAIModel(ctx context.Context, modelID string) (*entities.AIModel, error) {
	cacheKey := fmt.Sprintf("aimodelid:%s", modelID)

	// Try to get from Redis first
	var cached string
	if err := cm.redisClient.Get(ctx, cacheKey, &cached); err == nil && cached != "" {
		var model entities.AIModel
		if err := json.Unmarshal([]byte(cached), &model); err == nil {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"model_id": modelID,
				"source":   "cache",
			}).Debug("Retrieved AIModel from cache")
			return &model, nil
		}
	}

	// Not in cache or unmarshal failed, get from DB
	model, err := cm.pgManager.GetAIModelFromDB(ctx, modelID)
	if err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"model_id": modelID,
		}).Error("Failed to get AIModel from DB")
		return nil, err
	}

	// Store in Redis for future use
	if data, err := json.Marshal(model); err == nil {
		if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err != nil {
			cm.logger.WithError(ctx, err).Warn("Failed to cache AIModel in Redis")
		} else {
			cm.logger.WithFields(ctx, map[string]interface{}{
				"model_id": modelID,
				"source":   "db",
			}).Debug("Retrieved AIModel from DB and cached")
		}
	}

	return model, nil
}

// PreloadCache loads all reference data into Redis on pod initialization
func (cm *cacheManager) PreloadCache() error {
	ctx := context.Background()
	cm.logger.Info(ctx, "Starting cache preload for reference data")

	startTime := time.Now()
	var totalCached int

	// Preload ActionRegistry
	stepStart := time.Now()
	actionRegistries, err := cm.pgManager.GetAllActionRegistries(ctx)
	if err != nil {
		cm.logger.WithError(ctx, err).Error("Failed to preload ActionRegistry")
		return fmt.Errorf("failed to preload action_registry: %w", err)
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(actionRegistries),
		"query_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Fetched ActionRegistry from DB")

	cacheStart := time.Now()
	for actionID, action := range actionRegistries {
		cacheKey := fmt.Sprintf("actionid:%s", actionID)
		if data, err := json.Marshal(action); err == nil {
			if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err == nil {
				totalCached++
			}
		}
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(actionRegistries),
		"cache_ms": time.Since(cacheStart).Milliseconds(),
		"total_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Preloaded ActionRegistry")

	// Preload ActionPackage
	stepStart = time.Now()
	actionPackages, err := cm.pgManager.GetAllActionPackages(ctx)
	if err != nil {
		cm.logger.WithError(ctx, err).Error("Failed to preload ActionPackage")
		return fmt.Errorf("failed to preload action_package: %w", err)
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(actionPackages),
		"query_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Fetched ActionPackage from DB")

	cacheStart = time.Now()
	for packageID, pkg := range actionPackages {
		cacheKey := fmt.Sprintf("packageid:%s", packageID)
		if data, err := json.Marshal(pkg); err == nil {
			if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err == nil {
				totalCached++
			}
		}
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(actionPackages),
		"cache_ms": time.Since(cacheStart).Milliseconds(),
		"total_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Preloaded ActionPackage")

	// Preload WaterfallTemplate
	stepStart = time.Now()
	waterfallTemplates, err := cm.pgManager.GetAllWaterfallTemplates(ctx)
	if err != nil {
		cm.logger.WithError(ctx, err).Error("Failed to preload WaterfallTemplate")
		return fmt.Errorf("failed to preload waterfall_template: %w", err)
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(waterfallTemplates),
		"query_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Fetched WaterfallTemplate from DB")

	cacheStart = time.Now()
	for waterfallID, waterfall := range waterfallTemplates {
		cacheKey := fmt.Sprintf("waterfalltemplateid:%s", waterfallID)
		if data, err := json.Marshal(waterfall); err == nil {
			if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err == nil {
				totalCached++
			}
		}
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(waterfallTemplates),
		"cache_ms": time.Since(cacheStart).Milliseconds(),
		"total_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Preloaded WaterfallTemplate")

	// Preload OrganizationApiKey
	stepStart = time.Now()
	orgApiKeys, err := cm.pgManager.GetAllOrganizationApiKeys(ctx)
	if err != nil {
		cm.logger.WithError(ctx, err).Error("Failed to preload OrganizationApiKey")
		return fmt.Errorf("failed to preload organization_api_key: %w", err)
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(orgApiKeys),
		"query_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Fetched OrganizationApiKey from DB")

	cacheStart = time.Now()
	for _, apiKey := range orgApiKeys {
		wsID := ""
		if apiKey.WorkspaceID != nil {
			wsID = *apiKey.WorkspaceID
		}
		// Map key is already in format "orgId-workspaceId-packageId"
		// Redis cache key format: "orgapikey:orgId:workspaceId:packageId"
		cacheKey := organizationApiKeyCacheKey(apiKey.OrganizationID, wsID, apiKey.PackageID)
		if data, err := json.Marshal(apiKey); err == nil {
			if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err == nil {
				totalCached++
			}
		}
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(orgApiKeys),
		"cache_ms": time.Since(cacheStart).Milliseconds(),
		"total_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Preloaded OrganizationApiKey")

	// Preload AI Models
	stepStart = time.Now()
	aiModels, err := cm.pgManager.GetAllAIModels(ctx)
	if err != nil {
		cm.logger.WithError(ctx, err).Error("Failed to preload AIModel")
		return fmt.Errorf("failed to preload ai_model: %w", err)
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(aiModels),
		"query_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Fetched AIModel from DB")

	cacheStart = time.Now()
	for modelID, model := range aiModels {
		cacheKey := fmt.Sprintf("aimodelid:%s", modelID)
		if data, err := json.Marshal(model); err == nil {
			if err := cm.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err == nil {
				totalCached++
			}
		}
	}
	cm.logger.WithFields(ctx, map[string]interface{}{
		"count":    len(aiModels),
		"cache_ms": time.Since(cacheStart).Milliseconds(),
		"total_ms": time.Since(stepStart).Milliseconds(),
	}).Info("Preloaded AIModel")

	duration := time.Since(startTime)
	cm.logger.WithFields(ctx, map[string]interface{}{
		"total_cached": totalCached,
		"duration_ms":  duration.Milliseconds(),
	}).Info("Cache preload completed successfully")

	return nil
}
