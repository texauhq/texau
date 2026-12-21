# PostHog Client

A robust PostHog analytics client for tracking customer events across all Texau V3 services.

## Features

- ✅ Event tracking (Capture, Identify, Alias)
- ✅ Graceful degradation (noop client when disabled or API key missing)
- ✅ Environment-based disabling (useful for dev/test)
- ✅ Batching support (30-second intervals)
- ✅ Custom PostHog host configuration
- ✅ Thread-safe operations
- ✅ Helper functions for common operations
- ✅ Mock client for testing

## Local setup

The services use the modules in this checkout. From the repository root, run the tests with Go 1.26 or later.

```sh
go -C pkg/clients test ./...
```

## Configuration

### Environment Variables

```bash
POSTHOG_API_KEY=your-api-key        # Required (unless disabled)
POSTHOG_HOST=https://app.posthog.com # Optional: defaults to PostHog cloud
POSTHOG_DISABLED=false               # Optional: set to true to disable tracking
```

### Loading Configuration

```go
import "github.com/texauhq/texau-v3-workflows/pkg/clients/config"

// Load from environment
cfg := config.LoadPostHogConfigFromEnv()

// Or create manually
cfg := &config.PostHogConfig{
    APIKey:   "your-api-key",
    Host:     "https://app.posthog.com",
    Disabled: false,
}
```

## Usage

### Basic Usage

```go
package main

import (
    "context"
    "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
    "github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
    "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

func main() {
    // Create logger
    logger := logging.NewLogger()

    // Load config
    cfg := config.LoadPostHogConfigFromEnv()

    // Create client
    client, err := posthog.NewClient(cfg, logger)
    if err != nil {
        panic(err)
    }
    defer client.Close() // Important: flush events on shutdown

    ctx := context.Background()

    // Track events
    client.Capture(ctx, posthog.CaptureEvent{
        DistinctID: "user-123",
        Event:      "workflow_executed",
        Properties: map[string]interface{}{
            "workflow_id": "wf-456",
            "status":      "success",
        },
    })
}
```

### Tracking Events

```go
// Capture a custom event
err := client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: "user-123",
    Event:      "workflow_executed",
    Properties: map[string]interface{}{
        "workflow_id":   "wf-456",
        "workflow_name": "Data Import",
        "status":        "success",
        "duration_ms":   1234,
        "error":         nil,
    },
})
```

### Identifying Users

```go
// Associate user properties
err := client.Identify(ctx, posthog.IdentifyEvent{
    DistinctID: "user-123",
    Properties: map[string]interface{}{
        "email":      "user@example.com",
        "name":       "John Doe",
        "plan":       "enterprise",
        "company":    "Acme Corp",
        "created_at": "2024-01-01",
    },
})
```

### Creating Aliases

```go
// Link anonymous ID to user ID
err := client.Alias(ctx, posthog.AliasEvent{
    DistinctID: "user-123",
    Alias:      "anonymous-xyz",
})
```

### Using Helper Functions

```go
// Helper for creating capture events
event := posthog.NewCaptureEvent("user-123", "button_clicked", map[string]interface{}{
    "button": "submit",
    "page":   "checkout",
})
client.Capture(ctx, event)

// Helper with custom timestamp
timestamp := time.Now().Add(-1 * time.Hour)
event := posthog.NewCaptureEventWithTimestamp(
    "user-123",
    "past_event",
    map[string]interface{}{"key": "value"},
    timestamp,
)
client.Capture(ctx, event)

// Helper for identify events
identifyEvent := posthog.NewIdentifyEvent("user-123", map[string]interface{}{
    "email": "user@example.com",
})
client.Identify(ctx, identifyEvent)

// Helper for alias events
aliasEvent := posthog.NewAliasEvent("user-123", "anonymous-xyz")
client.Alias(ctx, aliasEvent)
```

## Common Event Patterns

### Workflow Events

```go
// Workflow execution started
client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: workspaceID,
    Event:      "workflow_execution_started",
    Properties: map[string]interface{}{
        "workflow_id":       workflowID,
        "workflow_template": templateID,
        "triggered_by":      userID,
    },
})

// Workflow execution completed
client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: workspaceID,
    Event:      "workflow_execution_completed",
    Properties: map[string]interface{}{
        "workflow_id": workflowID,
        "status":      "success",
        "duration_ms": executionTime,
        "rows_processed": rowCount,
    },
})

// Workflow execution failed
client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: workspaceID,
    Event:      "workflow_execution_failed",
    Properties: map[string]interface{}{
        "workflow_id": workflowID,
        "error_type":  errorType,
        "error_msg":   errorMsg,
    },
})
```

### User Action Events

```go
// User login
client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: userID,
    Event:      "user_logged_in",
    Properties: map[string]interface{}{
        "method": "oauth",
        "provider": "google",
    },
})

// Template created
client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: workspaceID,
    Event:      "template_created",
    Properties: map[string]interface{}{
        "template_id": templateID,
        "template_name": templateName,
        "created_by": userID,
    },
})
```

## Testing

### Using Mock Client

```go
import (
    "testing"
    "github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
    "github.com/stretchr/testify/assert"
)

func TestWorkflowService(t *testing.T) {
    // Create mock client
    mockPostHog := posthog.NewMockClient()

    // Use mock in your service
    service := NewWorkflowService(mockPostHog)
    service.ExecuteWorkflow(ctx, "wf-123")

    // Assert events were captured
    events := mockPostHog.GetCaptureEvents()
    assert.Equal(t, 1, len(events))
    assert.Equal(t, "workflow_executed", events[0].Event)

    // Check specific events
    assert.True(t, mockPostHog.HasCaptureEvent("workspace-1", "workflow_executed"))

    // Check call counts
    assert.Equal(t, 1, mockPostHog.GetCaptureCalls())

    // Simulate errors
    mockPostHog.SetCaptureError(errors.New("api error"))

    // Reset for next test
    mockPostHog.Reset()
}
```

## Integration with Services

### Backend Service

```go
type Service struct {
    db       *gorm.DB
    posthog  posthog.Client
    logger   *logging.Logger
}

func NewService(db *gorm.DB, ph posthog.Client, logger *logging.Logger) *Service {
    return &Service{
        db:      db,
        posthog: ph,
        logger:  logger,
    }
}

func (s *Service) CreateWorkflow(ctx context.Context, req CreateWorkflowRequest) error {
    // Create workflow in database
    workflow, err := s.db.CreateWorkflow(req)
    if err != nil {
        return err
    }

    // Track event
    s.posthog.Capture(ctx, posthog.CaptureEvent{
        DistinctID: req.WorkspaceID,
        Event:      "workflow_created",
        Properties: map[string]interface{}{
            "workflow_id": workflow.ID,
            "created_by":  req.UserID,
        },
    })

    return nil
}
```

### Workflow Service

```go
func (s *WorkflowService) ExecuteWorkflow(ctx context.Context, workflowID string) error {
    startTime := time.Now()

    // Track start
    s.posthog.Capture(ctx, posthog.CaptureEvent{
        DistinctID: s.workspaceID,
        Event:      "workflow_execution_started",
        Properties: map[string]interface{}{
            "workflow_id": workflowID,
        },
    })

    // Execute workflow
    result, err := s.executeWorkflowInternal(ctx, workflowID)

    // Track completion
    if err != nil {
        s.posthog.Capture(ctx, posthog.CaptureEvent{
            DistinctID: s.workspaceID,
            Event:      "workflow_execution_failed",
            Properties: map[string]interface{}{
                "workflow_id": workflowID,
                "error":       err.Error(),
                "duration_ms": time.Since(startTime).Milliseconds(),
            },
        })
        return err
    }

    s.posthog.Capture(ctx, posthog.CaptureEvent{
        DistinctID: s.workspaceID,
        Event:      "workflow_execution_completed",
        Properties: map[string]interface{}{
            "workflow_id":    workflowID,
            "status":         "success",
            "duration_ms":    time.Since(startTime).Milliseconds(),
            "rows_processed": result.RowCount,
        },
    })

    return nil
}
```

## Best Practices

1. **Always close the client on shutdown** to flush pending events:
   ```go
   defer client.Close()
   ```

2. **Use workspace/organization ID as DistinctID** for B2B tracking:
   ```go
   DistinctID: workspaceID  // Not userID
   ```

3. **Include relevant context in properties**:
   ```go
   Properties: map[string]interface{}{
       "workflow_id": workflowID,
       "user_id":     userID,      // Include user who triggered it
       "duration_ms": durationMs,
       "status":      status,
   }
   ```

4. **Disable in dev/test environments**:
   ```bash
   POSTHOG_DISABLED=true
   ```

5. **Use the noop client for graceful degradation** - the client will automatically return a noop implementation if:
   - API key is missing
   - `Disabled` flag is set to `true`
   - Client initialization fails

6. **Don't block on event tracking** - PostHog batches events, so calls are non-blocking. However, always handle errors:
   ```go
   if err := client.Capture(ctx, event); err != nil {
       logger.WithError(ctx, err).Warn("Failed to track event")
       // Don't fail the request
   }
   ```

## Error Handling

The client handles errors gracefully:

```go
// Returns error if required fields are missing
err := client.Capture(ctx, posthog.CaptureEvent{
    DistinctID: "",  // Error: required
    Event:      "test",
})

// Logs error but doesn't fail if PostHog API is down
err := client.Capture(ctx, event)
if err != nil {
    // Event wasn't sent, but service continues
    logger.WithError(ctx, err).Warn("Failed to track event")
}
```

## Graceful Degradation

The client automatically falls back to a noop implementation:

- When `POSTHOG_DISABLED=true`
- When `POSTHOG_API_KEY` is empty
- When client initialization fails

This ensures your services don't fail if PostHog is unavailable.

## License

MIT
