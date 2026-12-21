# Workspace Entitlement Middleware

This document explains the workspace entitlement system that checks workspace plan features and enforces access control at the API level.

## Overview

The entitlement system ensures that API requests are validated against the workspace's plan features. If a workspace doesn't have access to a feature, the middleware will reject the request with a clear error message.

## Components

### 1. WorkspaceEntitlement Model

**Location**: `entities/models/workspace_entitlement.go`

Represents the snapshot of entitlements for a workspace subscription with features like:

- **Quotas**: `TotalLiveTables`, `RowsPerTable`, `TotalMembers`
- **Integrations**: `IntegrationsStandard`, `IntegrationsPremium`, `CrmSyncDirection`, `CrmSyncSchedule`
- **API Features**: `WebhooksEnabled`, `HTTPAPIEnabled`, `SchedulingInterval`
- **AI & Enrichments**: `AIModelsStandard`, `AIModelsPremium`, `EnrichmentsStandard`, `EnrichmentsPremium`
- **Support**: `SupportLevel`, `MigrationSupport`

#### Available Feature Constants

```go
const (
	FeatureWebhooks              // Webhook access
	FeatureHTTPAPI               // HTTP API access
	FeatureIntegrationsStandard  // Standard integrations
	FeatureIntegrationsPremium   // Premium integrations
	FeatureAIModelsStandard      // Standard AI models
	FeatureAIModelsPremium       // Premium AI models
	FeatureEnrichmentsStandard   // Standard enrichments
	FeatureEnrichmentsPremium    // Premium enrichments
	FeatureCRMTwoWaySync         // Two-way CRM sync
	FeatureCRMHourlySync         // Hourly CRM sync
	FeatureScheduling15Min       // 15-minute scheduling
)
```

### 2. Repository Methods

**Location**: `data/workspace_entitlement_repo.go`

Provides database operations for entitlements:

- `GetWorkspaceEntitlement(ctx, workspaceID)` - Retrieve entitlement for a workspace
- `CreateWorkspaceEntitlement(ctx, entitlement)` - Create entitlement record
- `UpdateWorkspaceEntitlement(ctx, workspaceID, updates)` - Update entitlement
- `GetWorkspaceMemberCount(ctx, workspaceID)` - Count workspace members
- `GetWorkspaceActiveTableCount(ctx, workspaceID)` - Count active tables

### 3. Entitlement Middleware

**Location**: `middleware/entitlement.go`

Provides three middleware functions:

#### a. RequireFeature

Checks if workspace has a specific feature enabled.

```go
entitlementMW.RequireFeature(models.FeatureWebhooks)
```

#### b. RequireMultipleFeatures

Checks if workspace has ALL specified features.

```go
entitlementMW.RequireMultipleFeatures(
	models.FeatureAIModelsPremium,
	models.FeatureEnrichmentsPremium,
)
```

#### c. RequireQuota

Checks if workspace has quota available for a resource (tables or members).

```go
entitlementMW.RequireQuota(middleware.QuotaTables)
entitlementMW.RequireQuota(middleware.QuotaMembers)
```

## Usage Examples

### 1. Protect Webhook Routes

```go
webhooks := workspaces.Group("/:workspaceId/webhooks")
{
	// Require webhook entitlement for all webhook operations
	webhooks.GET("",
		workspaceMemberMW.Handler(),
		entitlementMW.RequireFeature(models.FeatureWebhooks),
		handler.ListWebhooks,
	)

	webhooks.POST("",
		workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor),
		entitlementMW.RequireFeature(models.FeatureWebhooks),
		handler.CreateWebhook,
	)
}
```

### 2. Check Quota Before Creating Tables

```go
tables.POST("",
	workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor),
	entitlementMW.RequireQuota(middleware.QuotaTables),
	handler.CreateTable,
)
```

### 3. Check Member Quota Before Inviting

```go
workspaces.POST("/:workspaceId/invites",
	workspaceMemberMW.RequireRole(models.WorkspaceRoleAdmin),
	entitlementMW.RequireQuota(middleware.QuotaMembers),
	handler.InviteUserToWorkspace,
)
```

### 4. Access Entitlement in Handlers

```go
func (h *Handler) CreateScheduledJob(c *gin.Context) {
	// Get entitlement from context (set by middleware)
	entitlementValue, _ := c.Get("workspace_entitlement")
	entitlement := entitlementValue.(*models.WorkspaceEntitlement)

	// Check scheduling interval
	if interval == "15_min" && entitlement.SchedulingInterval != "15_min" {
		return responses.ErrorResponse{
			Error: "Your plan only supports hourly scheduling",
		}
	}

	// Proceed with job creation
}
```

## Error Responses

### Feature Not Available

When a workspace doesn't have access to a feature:

```json
{
  "success": false,
  "error": "Your workspace plan does not include access to this feature. Please upgrade your plan.",
  "code": "FEATURE_NOT_AVAILABLE",
  "details": {
    "feature": "webhooks",
    "workspaceId": "workspace-uuid"
  }
}
```

### Quota Exceeded

When a workspace has reached its quota limit:

```json
{
  "success": false,
  "error": "You have reached the limit for this resource in your plan. Please upgrade to add more.",
  "code": "QUOTA_EXCEEDED",
  "details": {
    "quotaType": "tables",
    "workspaceId": "workspace-uuid",
    "quota": {
      "current": 10,
      "limit": 10
    }
  }
}
```

## Integration Steps

### Step 1: Create Entitlement Records

When a workspace subscribes to a plan, create a `WorkspaceEntitlement` record:

```go
entitlement := &models.WorkspaceEntitlement{
	WorkspaceID:         workspaceID,
	TotalLiveTables:     10,
	RowsPerTable:        10000,
	TotalMembers:        nil, // unlimited
	WebhooksEnabled:     true,
	IntegrationsStandard: true,
	AIModelsStandard:    true,
	// ... set all fields based on plan
}
err := repo.CreateWorkspaceEntitlement(ctx, entitlement)
```

### Step 2: Update Router

The middleware has been added to the router function signature and applied to routes:

- ✅ Webhook routes now check `FeatureWebhooks`
- ✅ Table creation checks `QuotaTables`
- ✅ Member invites check `QuotaMembers`

### Step 3: Apply to Additional Routes

Add entitlement checks to other routes as needed:

```go
// For premium integrations
integrations.POST("/:packageId/connect",
	workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor),
	entitlementMW.RequireFeature(models.FeatureIntegrationsPremium),
	handler.ConnectIntegration,
)

// For AI features
ai.POST("/:workspaceId/enrich",
	workspaceMemberMW.RequireRole(models.WorkspaceRoleEditor),
	entitlementMW.RequireFeature(models.FeatureAIModelsPremium),
	handler.EnrichData,
)
```

## Database Schema Requirements

Ensure the `WorkspaceEntitlement` table exists with the schema from your Prisma models:

```sql
CREATE TABLE "WorkspaceEntitlement" (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    "workspaceId" UUID NOT NULL UNIQUE REFERENCES "Workspace"(id) ON DELETE CASCADE,
    "totalLiveTables" INTEGER NOT NULL,
    "rowsPerTable" INTEGER NOT NULL,
    "totalMembers" INTEGER,
    "integrationsStandard" BOOLEAN NOT NULL,
    "integrationsPremium" BOOLEAN NOT NULL,
    "webhooksEnabled" BOOLEAN NOT NULL,
    "httpApiEnabled" BOOLEAN NOT NULL,
    -- ... other fields
    "createdAt" TIMESTAMP NOT NULL DEFAULT NOW(),
    "updatedAt" TIMESTAMP NOT NULL DEFAULT NOW()
);
```

## Testing

### Test Feature Check

```bash
# Should fail if webhooks not enabled
curl -X POST http://localhost:8080/api/v1/workspaces/{workspaceId}/webhooks \
  -H "Authorization: Bearer {token}" \
  -H "X-Workspace-Id: {workspaceId}"
```

### Test Quota Check

```bash
# Should fail if table limit reached
curl -X POST http://localhost:8080/api/v1/tables \
  -H "Authorization: Bearer {token}" \
  -H "X-Workspace-Id: {workspaceId}"
```

## Next Steps

1. **Seed Default Entitlements**: Create default entitlements when workspaces are created
2. **Billing Integration**: Update entitlements when subscriptions change
3. **Admin Override**: Add ability to manually adjust entitlements
4. **Analytics**: Track feature usage and quota consumption
5. **Upgrade Prompts**: Add upgrade CTAs in error responses

## Files Modified/Created

✅ **Created**:

- `entities/models/workspace_entitlement.go` - Entitlement model with feature checks
- `data/workspace_entitlement_repo.go` - Repository methods
- `middleware/entitlement.go` - Entitlement middleware
- `router/entitlement_example.go` - Usage examples

✅ **Modified**:

- `data/interfaces.go` - Added entitlement repository interface methods
- `main.go` - Added entitlement middleware to dependency injection
- `router/router.go` - Added entitlement middleware parameter and applied to routes

## Support

For questions or issues, refer to:

- Example usage in `router/entitlement_example.go`
- Model documentation in `entities/models/workspace_entitlement.go`
