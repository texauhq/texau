package ssm

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// GetParameter retrieves a parameter value from SSM
func (c *client) GetParameter(ctx context.Context, name string) (string, error) {
	input := &ssm.GetParameterInput{
		Name:           aws.String(name),
		WithDecryption: aws.Bool(true),
	}

	result, err := c.ssmClient.GetParameter(ctx, input)
	if err != nil {
		return "", fmt.Errorf("failed to get SSM parameter %s: %w", name, err)
	}

	if result.Parameter == nil || result.Parameter.Value == nil {
		return "", fmt.Errorf("SSM parameter %s not found", name)
	}

	return *result.Parameter.Value, nil
}

// PutParameter stores a parameter value in SSM
func (c *client) PutParameter(ctx context.Context, name string, value string, overwrite bool) error {
	input := &ssm.PutParameterInput{
		Name:      aws.String(name),
		Value:     aws.String(value),
		Type:      "SecureString",
		Overwrite: aws.Bool(overwrite),
	}

	_, err := c.ssmClient.PutParameter(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to put SSM parameter %s: %w", name, err)
	}

	c.logger.Infof(ctx, "SSM parameter stored successfully: %s", name)
	return nil
}

// DeleteParameter removes a parameter from SSM and invalidates the cache
func (c *client) DeleteParameter(ctx context.Context, name string) error {
	input := &ssm.DeleteParameterInput{
		Name: aws.String(name),
	}

	_, err := c.ssmClient.DeleteParameter(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to delete SSM parameter %s: %w", name, err)
	}

	// Invalidate the cache
	if c.redis != nil {
		cacheKey := buildCacheKey(name)
		if err := c.redis.Del(ctx, cacheKey); err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to invalidate credentials cache")
		}
	}

	c.logger.Infof(ctx, "SSM parameter deleted successfully: %s", name)
	return nil
}

// GetCrmCredentials retrieves CRM credentials from SSM with Redis caching
func (c *client) GetCrmCredentials(ctx context.Context, path string) (*CrmCredentials, error) {
	cacheKey := buildCacheKey(path)

	// Try to get from Redis cache first
	if c.redis != nil {
		cached, err := c.redis.Get(ctx, cacheKey)
		if err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to get credentials from cache, falling back to SSM")
		} else if cached != "" {
			var creds CrmCredentials
			if err := json.Unmarshal([]byte(cached), &creds); err != nil {
				c.logger.Debug(ctx, "Cached value is not JSON, treating as plain string API key")
				creds.APIKey = cached
			}
			c.logger.Debug(ctx, "Credentials retrieved from cache")
			return &creds, nil
		}
	}

	// Cache miss or error - fetch from SSM
	value, err := c.GetParameter(ctx, path)
	if err != nil {
		return nil, err
	}

	var creds CrmCredentials
	if err := json.Unmarshal([]byte(value), &creds); err != nil {
		c.logger.Debug(ctx, "SSM value is not JSON, treating as plain string API key")
		creds.APIKey = value
	}

	// Store in Redis cache for future requests
	if c.redis != nil {
		if err := c.redis.Set(ctx, cacheKey, value, c.cacheTTL); err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to cache credentials in Redis")
		} else {
			c.logger.Debug(ctx, "Credentials cached successfully")
		}
	}

	return &creds, nil
}

// StoreCrmCredentials stores CRM credentials in SSM and updates the cache
func (c *client) StoreCrmCredentials(ctx context.Context, path string, creds *CrmCredentials) error {
	data, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("failed to marshal CRM credentials: %w", err)
	}

	// Store in SSM
	if err := c.PutParameter(ctx, path, string(data), true); err != nil {
		return err
	}

	// Update the cache with new credentials
	if c.redis != nil {
		cacheKey := buildCacheKey(path)
		if err := c.redis.Set(ctx, cacheKey, string(data), c.cacheTTL); err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to update credentials cache")
		}
	}

	return nil
}

// BuildCrmSecretPath builds the SSM path for CRM credentials
func (c *client) BuildCrmSecretPath(workspaceID, provider string) string {
	return fmt.Sprintf("/%s/%s", workspaceID, provider)
}
