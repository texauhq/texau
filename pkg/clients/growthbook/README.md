# GrowthBook Feature Flag Client

A Go client for integrating GrowthBook feature flags into your services with built-in caching and webhook support.

## Features

- Lazy loading cache (fetch on-demand, cache indefinitely)
- Webhook support for real-time updates
- Webhook signature verification
- Targeting rules with attribute-based evaluation
- Graceful degradation with no-op client
- Thread-safe caching
- Multiple evaluation methods

## Configuration

```go
import (
    "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
    "github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
)

cfg := &config.GrowthBookConfig{
    ClientKey:     "sdk-abc123",                // Required: Your GrowthBook client key
    APIHost:       "https://cdn.growthbook.io", // Optional: defaults to cdn.growthbook.io
    Disabled:      false,                        // Optional: disable feature flags
    WebhookSecret: "your-webhook-secret",       // Optional: for webhook verification
}
```

## Usage

### Initialize the Client

```go
import (
    "github.com/sirupsen/logrus"
    "github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
    "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

logger := logging.NewLogger(logging.Config{
    Level: logrus.InfoLevel,
})
client, err := growthbook.NewClient(cfg, logger)
if err != nil {
    log.Fatal(err)
}
defer client.Close()
```

### Check if a Feature is Enabled

```go
enabled, err := client.IsFeatureEnabled(ctx, "new-dashboard")
if err != nil {
    // Feature not found or error
    log.Error(err)
}

if enabled {
    // Show new dashboard
}
```

### Get a Feature Flag

```go
feature, err := client.GetFeature(ctx, "button-color")
if err != nil {
    // Feature not found
    log.Error(err)
}

// Access feature properties
color := feature.DefaultValue
```

### Evaluate Feature with Attributes (Targeting)

The `EvaluateFeature` method evaluates feature flags with targeting rules based on user/workspace attributes. This is useful for:
- Per-workspace or per-user targeting
- Rollout percentages (e.g., enable for 20% of users)
- A/B testing with variations

```go
// Example 1: Simple targeting by workspace
attributes := map[string]interface{}{
    "workspaceId": "workspace-123",
    "userId":      "user-456",
    "plan":        "enterprise",
}

value, err := client.EvaluateFeature(ctx, "new-dashboard", attributes)
if err != nil {
    // Handle error
}

// Use the value (can be bool, string, number, etc.)
if enabled, ok := value.(bool); ok && enabled {
    // Enable new dashboard for this workspace
}

// Example 2: A/B test variation
attributes := map[string]interface{}{
    "userId": "user-789",
}

buttonColor, err := client.EvaluateFeature(ctx, "button-color", attributes)
// Returns one of: "red", "blue", "green" based on A/B test configuration
```

**Common Attributes:**
- `userId` / `user_id` - For per-user targeting
- `workspaceId` / `workspace_id` - For per-workspace targeting
- `organizationId` / `organization_id` - For per-organization targeting
- `email` - For email-based rules
- `plan` - For plan-based targeting (e.g., "free", "pro", "enterprise")
- `country` - For geographic targeting
- Any custom attributes you define in GrowthBook

### Get All Features

```go
features, err := client.GetAllFeatures(ctx)
if err != nil {
    log.Error(err)
}

for key, feature := range features {
    fmt.Printf("Feature: %s, Default: %v\n", key, feature.DefaultValue)
}
```

### Manual Cache Refresh

```go
if err := client.RefreshCache(ctx); err != nil {
    log.Error("Failed to refresh cache:", err)
}
```

## Webhook Integration

GrowthBook can send webhooks when features are updated, allowing for real-time cache updates.

### Setup Webhook Handler

```go
import "net/http"

// Create webhook handler
webhookHandler := growthbook.NewWebhookHandler(client, cfg.WebhookSecret)

// Option 1: Use the built-in HTTP handler
http.HandleFunc("/api/webhooks/growthbook", webhookHandler.HTTPHandler())

// Option 2: Use in your own handler
http.HandleFunc("/api/webhooks/growthbook", func(w http.ResponseWriter, r *http.Request) {
    if err := webhookHandler.HandleWebhook(r); err != nil {
        log.Error(err)
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    w.WriteHeader(http.StatusOK)
})
```

### Configure Webhook in GrowthBook

1. Go to your GrowthBook project settings
2. Navigate to Webhooks
3. Add a new webhook endpoint: `https://yourapp.com/api/webhooks/growthbook`
4. Set the webhook secret (same as `WebhookSecret` in config)
5. Enable the webhook

### Webhook Security

The client verifies webhook signatures using HMAC-SHA256. Ensure you set the `WebhookSecret` in your configuration to match the secret in GrowthBook.

## Targeting Rules & Conditions

The `EvaluateFeature` method supports GrowthBook's targeting rules and conditions.

### Supported Operators

**Comparison:**
- `$eq` - Equals
- `$ne` - Not equals
- `$gt` - Greater than
- `$gte` - Greater than or equal
- `$lt` - Less than
- `$lte` - Less than or equal

**Membership:**
- `$in` - In array
- `$nin` - Not in array
- `$exists` - Field exists

**Logical:**
- `$and` - All conditions must match
- `$or` - At least one condition must match
- `$not` - Negate condition

### Example Targeting Rules

In GrowthBook, you can define rules like:

```json
{
  "workspaceId": {"$eq": "workspace-123"}
}
```

```json
{
  "$and": [
    {"plan": {"$in": ["pro", "enterprise"]}},
    {"country": {"$eq": "US"}}
  ]
}
```

The client automatically evaluates these rules when you call `EvaluateFeature()` with matching attributes.

## Caching Behavior

The client uses a **lazy loading** cache strategy:

1. **On initialization**: Fetches all features to warm up cache
2. **On cache miss**: If a feature is not in cache, automatically fetches all features from API
3. **Webhook updates**: Real-time updates when features change in GrowthBook
4. **Manual refresh**: Call `RefreshCache()` to force update

### Benefits:
- ✅ No periodic polling - more efficient
- ✅ Features stay in cache indefinitely until updated
- ✅ Automatic fetch on first access
- ✅ Real-time updates via webhooks
- ✅ Thread-safe concurrent access

## Graceful Degradation

The client implements graceful degradation:
- If `ClientKey` is missing, returns a no-op client
- If `Disabled` is true, returns a no-op client
- If initial fetch fails, returns a no-op client
- No-op client methods return safe defaults (false, empty, errors)

This ensures your application continues to work even if GrowthBook is unavailable.

## Example: Complete Integration

```go
package main

import (
    "context"
    "log"
    "net/http"
    "time"

    "github.com/sirupsen/logrus"
    "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
    "github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
    "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

func main() {
    // Initialize logger
    logger := logging.NewLogger(logging.Config{
        Level: logrus.InfoLevel,
    })

    // Configure GrowthBook
    cfg := &config.GrowthBookConfig{
        ClientKey:     "sdk-abc123",
        CacheTTL:      5 * time.Minute,
        WebhookSecret: "my-secret",
    }

    // Create client
    client, err := growthbook.NewClient(cfg, logger)
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    // Setup webhook handler
    webhookHandler := growthbook.NewWebhookHandler(client, cfg.WebhookSecret)
    http.HandleFunc("/api/webhooks/growthbook", webhookHandler.HTTPHandler())

    // Use in your application
    ctx := context.Background()

    if enabled, _ := client.IsFeatureEnabled(ctx, "new-ui"); enabled {
        log.Println("New UI is enabled")
    }

    // Start server
    http.ListenAndServe(":8080", nil)
}
```

## Best Practices

1. **Single Instance**: Create one GrowthBook client instance per service and reuse it
2. **Cache TTL**: Set `CacheTTL` based on your update frequency needs (5-10 minutes is recommended)
3. **Webhooks**: Use webhooks for real-time updates in production
4. **Error Handling**: Always handle errors from feature flag checks
5. **Default Values**: Always provide fallback behavior when features are disabled
6. **Graceful Degradation**: The no-op client ensures your app works without GrowthBook

## Thread Safety

All client methods are thread-safe and can be called concurrently from multiple goroutines.

## Getting Your Client Key

1. Log in to GrowthBook
2. Go to Features → SDKs
3. Find your SDK Connection or create a new one
4. Copy the Client Key (starts with `sdk-`)
