package secretsmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/redis/go-redis/v9"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
)

// Get retrieves a secret value
// If keyName is empty, returns the entire secret as map[string]interface{}
// If keyName is provided (e.g., "workspaceId/providerId"), returns the specific key value
func (c *client) Get(ctx context.Context, secretName string, keyName string) (interface{}, error) {
	cacheKey := buildCacheKey(secretName, keyName)

	// Try to get from Redis cache first
	if c.redis != nil {
		cached, err := c.redis.Get(ctx, cacheKey)
		if err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to get secret from cache, falling back to Secrets Manager")
		} else if cached != "" {
			c.logger.Debug(ctx, "Secret retrieved from cache")

			// If no keyName, return the entire cached map
			if keyName == "" {
				var jsonData map[string]interface{}
				if err := json.Unmarshal([]byte(cached), &jsonData); err != nil {
					return nil, fmt.Errorf("failed to parse cached secret: %w", err)
				}
				return jsonData, nil
			}

			// Return cached value for specific key
			var value interface{}
			if err := json.Unmarshal([]byte(cached), &value); err == nil {
				return value, nil
			}
			// If unmarshal fails, return as string
			return cached, nil
		}
	}

	// Cache miss or error - fetch from Secrets Manager
	input := &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(secretName),
	}

	result, err := c.smClient.GetSecretValue(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to get secret %s: %w", secretName, err)
	}

	if result.SecretString == nil {
		return nil, fmt.Errorf("secret %s has no string value", secretName)
	}

	secretValue := *result.SecretString

	// Parse the secret as JSON (should always be JSON in our structure)
	var jsonData map[string]interface{}
	if err := json.Unmarshal([]byte(secretValue), &jsonData); err != nil {
		// If it's not JSON, treat it as a plain string
		c.logger.Debug(ctx, "Secret is plain string format")
		if keyName == "" {
			// Cache and return the plain string
			if c.redis != nil {
				if err := c.redis.Set(ctx, cacheKey, secretValue, c.cacheTTL); err != nil {
					c.logger.WithError(ctx, err).Warn("Failed to cache secret in Redis")
				}
			}
			return secretValue, nil
		}
		return nil, fmt.Errorf("secret %s is not a JSON object, cannot extract key %s", secretName, keyName)
	}

	c.logger.Debug(ctx, "Secret is JSON format")

	// If no keyName, return the entire JSON object
	if keyName == "" {
		// Cache the entire JSON object
		if c.redis != nil {
			if err := c.redis.Set(ctx, cacheKey, secretValue, c.cacheTTL); err != nil {
				c.logger.WithError(ctx, err).Warn("Failed to cache secret in Redis")
			}
		}
		return jsonData, nil
	}

	// Extract the specific key
	value, exists := jsonData[keyName]
	if !exists {
		return nil, fmt.Errorf("key %s not found in secret %s", keyName, secretName)
	}

	// Cache the extracted value
	if c.redis != nil {
		var cacheValue string
		if valueBytes, err := json.Marshal(value); err == nil {
			cacheValue = string(valueBytes)
		} else {
			cacheValue = fmt.Sprintf("%v", value)
		}
		if err := c.redis.Set(ctx, cacheKey, cacheValue, c.cacheTTL); err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to cache secret in Redis")
		}
	}

	return value, nil
}

// Update updates or creates a key within a secret
// If the secret doesn't exist, it creates it with the key-value pair
// If keyName is empty, it replaces the entire secret with the value
// If keyName is provided (e.g., "workspaceId/providerId"), it updates that specific key
func (c *client) Update(ctx context.Context, secretName string, keyName string, value interface{}) error {
	var secretValue string

	if keyName == "" {
		// Replace the entire secret with the value
		switch v := value.(type) {
		case string:
			secretValue = v
		case map[string]interface{}:
			data, err := json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal value to JSON: %w", err)
			}
			secretValue = string(data)
		default:
			// Marshal any other type to JSON
			data, err := json.Marshal(value)
			if err != nil {
				return fmt.Errorf("failed to marshal value to JSON: %w", err)
			}
			secretValue = string(data)
		}
	} else {
		// Update a specific key within the secret
		// First, get the existing secret
		var existingData map[string]interface{}

		input := &secretsmanager.GetSecretValueInput{
			SecretId: aws.String(secretName),
		}

		result, err := c.smClient.GetSecretValue(ctx, input)
		if err != nil {
			// Check if secret doesn't exist
			if !strings.Contains(err.Error(), "ResourceNotFoundException") {
				return fmt.Errorf("failed to get existing secret %s: %w", secretName, err)
			}
			// Secret doesn't exist, create new map with this key
			existingData = make(map[string]interface{})
		} else {
			// Secret exists, parse it
			if result.SecretString == nil {
				return fmt.Errorf("secret %s has no string value", secretName)
			}

			if err := json.Unmarshal([]byte(*result.SecretString), &existingData); err != nil {
				// If existing secret is not JSON, we can't add a key to it
				return fmt.Errorf("existing secret %s is not a JSON object, cannot update key: %w", secretName, err)
			}
		}

		// Update or add the key
		existingData[keyName] = value
		// Marshal the updated map
		data, err := json.Marshal(existingData)
		if err != nil {
			return fmt.Errorf("failed to marshal updated secret: %w", err)
		}
		secretValue = string(data)
	}

	// Try to update existing secret first
	updateInput := &secretsmanager.PutSecretValueInput{
		SecretId:     aws.String(secretName),
		SecretString: aws.String(secretValue),
	}

	_, err := c.smClient.PutSecretValue(ctx, updateInput)
	if err != nil {
		// Check if secret doesn't exist
		if strings.Contains(err.Error(), "ResourceNotFoundException") {
			// Secret doesn't exist, create it
			createInput := &secretsmanager.CreateSecretInput{
				Name:         aws.String(secretName),
				SecretString: aws.String(secretValue),
			}

			_, createErr := c.smClient.CreateSecret(ctx, createInput)
			if createErr != nil {
				return fmt.Errorf("failed to create secret %s: %w", secretName, createErr)
			}

			if keyName == "" {
				c.logger.Infof(ctx, "Secret created successfully: %s", secretName)
			} else {
				c.logger.Infof(ctx, "Secret created with key %s: %s", keyName, secretName)
			}
		} else {
			return fmt.Errorf("failed to update secret %s: %w", secretName, err)
		}
	} else {
		if keyName == "" {
			c.logger.Infof(ctx, "Secret updated successfully: %s", secretName)
		} else {
			c.logger.Infof(ctx, "Secret key updated successfully: %s/%s", secretName, keyName)
		}
	}

	// Invalidate all related cache entries
	c.invalidateCache(ctx, secretName, keyName)

	return nil
}

// DeleteKey deletes a specific key from a secret (e.g., "workspaceId/providerId")
func (c *client) DeleteKey(ctx context.Context, secretName string, keyName string) error {
	if keyName == "" {
		return fmt.Errorf("keyName cannot be empty for DeleteKey operation")
	}

	// Get the existing secret
	input := &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(secretName),
	}

	result, err := c.smClient.GetSecretValue(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to get secret %s: %w", secretName, err)
	}

	if result.SecretString == nil {
		return fmt.Errorf("secret %s has no string value", secretName)
	}

	// Parse the secret as JSON
	var jsonData map[string]interface{}
	if err := json.Unmarshal([]byte(*result.SecretString), &jsonData); err != nil {
		return fmt.Errorf("secret %s is not a JSON object: %w", secretName, err)
	}

	// Check if key exists
	if _, exists := jsonData[keyName]; !exists {
		return fmt.Errorf("key %s not found in secret %s", keyName, secretName)
	}

	// Delete the key
	delete(jsonData, keyName)

	// If the secret is now empty, delete the entire secret
	if len(jsonData) == 0 {
		c.logger.Infof(ctx, "Secret %s is now empty after deleting key %s, deleting entire secret", secretName, keyName)
		c.invalidateCache(ctx, secretName, keyName)
		return c.DeleteSecret(ctx, secretName, 30)
	}

	// Update the secret with the key removed
	data, err := json.Marshal(jsonData)
	if err != nil {
		return fmt.Errorf("failed to marshal updated secret: %w", err)
	}

	updateInput := &secretsmanager.PutSecretValueInput{
		SecretId:     aws.String(secretName),
		SecretString: aws.String(string(data)),
	}

	_, err = c.smClient.PutSecretValue(ctx, updateInput)
	if err != nil {
		return fmt.Errorf("failed to update secret after deleting key: %w", err)
	}

	// Invalidate the cache
	c.invalidateCache(ctx, secretName, keyName)

	c.logger.Infof(ctx, "Key deleted successfully: %s/%s", secretName, keyName)
	return nil
}

// DeleteWorkspaceKeys deletes all keys for a workspace (e.g., all keys starting with "workspaceId/")
func (c *client) DeleteWorkspaceKeys(ctx context.Context, secretName string, workspaceID string) error {
	if workspaceID == "" {
		return fmt.Errorf("workspaceID cannot be empty")
	}

	// Get the existing secret
	input := &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(secretName),
	}

	result, err := c.smClient.GetSecretValue(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to get secret %s: %w", secretName, err)
	}

	if result.SecretString == nil {
		return fmt.Errorf("secret %s has no string value", secretName)
	}

	// Parse the secret as JSON
	var jsonData map[string]interface{}
	if err := json.Unmarshal([]byte(*result.SecretString), &jsonData); err != nil {
		return fmt.Errorf("secret %s is not a JSON object: %w", secretName, err)
	}

	// Delete all keys starting with workspaceID/
	prefix := workspaceID + "/"
	deletedCount := 0
	for key := range jsonData {
		if strings.HasPrefix(key, prefix) {
			delete(jsonData, key)
			deletedCount++
		}
	}

	if deletedCount == 0 {
		c.logger.Infof(ctx, "No keys found for workspace %s in secret %s", workspaceID, secretName)
		return nil
	}

	// If the secret is now empty, delete the entire secret
	if len(jsonData) == 0 {
		c.logger.Infof(ctx, "Secret %s is now empty after deleting workspace keys, deleting entire secret", secretName)
		return c.DeleteSecret(ctx, secretName, 30)
	}

	// Update the secret with the keys removed
	data, err := json.Marshal(jsonData)
	if err != nil {
		return fmt.Errorf("failed to marshal updated secret: %w", err)
	}

	updateInput := &secretsmanager.PutSecretValueInput{
		SecretId:     aws.String(secretName),
		SecretString: aws.String(string(data)),
	}

	_, err = c.smClient.PutSecretValue(ctx, updateInput)
	if err != nil {
		return fmt.Errorf("failed to update secret after deleting workspace keys: %w", err)
	}

	// Invalidate the base cache
	c.invalidateCache(ctx, secretName, "")

	c.logger.Infof(ctx, "Deleted %d keys for workspace %s from secret %s", deletedCount, workspaceID, secretName)
	return nil
}

// DeleteSecret deletes the entire secret (orgId level) with optional recovery window
// Set recoveryWindowDays to 0 to force immediate deletion (7 days minimum in AWS)
func (c *client) DeleteSecret(ctx context.Context, secretName string, recoveryWindowDays int64) error {
	input := &secretsmanager.DeleteSecretInput{
		SecretId: aws.String(secretName),
	}

	// Set recovery window (AWS minimum is 7 days, default is 30)
	if recoveryWindowDays > 0 {
		if recoveryWindowDays < 7 {
			recoveryWindowDays = 7
		}
		input.RecoveryWindowInDays = aws.Int64(recoveryWindowDays)
	} else {
		// Force immediate deletion (actually 7 days in AWS)
		input.ForceDeleteWithoutRecovery = aws.Bool(true)
	}

	_, err := c.smClient.DeleteSecret(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to delete secret %s: %w", secretName, err)
	}

	// Invalidate all cache entries for this secret
	c.invalidateCache(ctx, secretName, "")

	c.logger.Infof(ctx, "Secret deleted successfully: %s", secretName)
	return nil
}

// List lists all secrets (optionally filtered by name prefix)
func (c *client) List(ctx context.Context, namePrefix ...string) ([]SecretMetadata, error) {
	input := &secretsmanager.ListSecretsInput{}

	// Apply filter if namePrefix is provided
	if len(namePrefix) > 0 && namePrefix[0] != "" {
		input.Filters = []types.Filter{
			{
				Key:    types.FilterNameStringTypeName,
				Values: []string{namePrefix[0]},
			},
		}
	}

	var secrets []SecretMetadata
	paginator := secretsmanager.NewListSecretsPaginator(c.smClient, input)

	for paginator.HasMorePages() {
		output, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list secrets: %w", err)
		}

		for _, secret := range output.SecretList {
			metadata := SecretMetadata{
				ARN:         aws.ToString(secret.ARN),
				Name:        aws.ToString(secret.Name),
				Description: aws.ToString(secret.Description),
				CreatedDate: secret.CreatedDate,
				LastChanged: secret.LastChangedDate,
			}
			secrets = append(secrets, metadata)
		}
	}

	c.logger.Infof(ctx, "Listed %d secrets", len(secrets))
	return secrets, nil
}

// invalidateCache invalidates Redis cache entries for a secret
func (c *client) invalidateCache(ctx context.Context, secretName string, keyName string) {
	if c.redis == nil {
		return
	}

	// Invalidate the base cache key (entire secret)
	baseCacheKey := buildCacheKey(secretName, "")
	if err := c.redis.Del(ctx, baseCacheKey); err != nil {
		c.logger.WithError(ctx, err).Warn("Failed to invalidate base secret cache")
	}

	// No specific key (delete / full update / bulk delete): evict every per-key entry too, otherwise
	// Get() keeps serving deleted or replaced credentials from sm:cache:<secret>:<key> until the TTL.
	if keyName == "" {
		keys, err := scanCacheKeys(ctx, c.redis, buildCacheKey(secretName, "")+":*")
		if err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to scan secret key cache for invalidation")
		}
		for _, k := range keys {
			if err := c.redis.Del(ctx, k); err != nil {
				c.logger.WithError(ctx, err).Warn("Failed to invalidate secret key cache")
			}
		}
	}

	// If a specific key was provided, invalidate that too
	if keyName != "" {
		keyCacheKey := buildCacheKey(secretName, keyName)
		if err := c.redis.Del(ctx, keyCacheKey); err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to invalidate secret key cache")
		}
	}
}

// keyScanner lets a cache implementation list keys by pattern; without it the raw go-redis client is scanned.
type keyScanner interface {
	ScanKeys(ctx context.Context, pattern string) ([]string, error)
}

func scanCacheKeys(ctx context.Context, r interface{ GetRawClient() *redis.Client }, pattern string) ([]string, error) {
	if ks, ok := r.(keyScanner); ok {
		return ks.ScanKeys(ctx, pattern)
	}
	raw := r.GetRawClient()
	if raw == nil {
		return nil, nil
	}
	var keys []string
	iter := raw.Scan(ctx, 0, pattern, 100).Iterator()
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}
	return keys, iter.Err()
}
