package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// ==================== WEBHOOK OPERATIONS ====================

func callerUserIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	userID, _ := ctx.Value(contextkeys.UserID).(string)
	return userID
}

// resolveWebhookWorkbookID returns the workbook ID of webhook's table, or "" when the table is
// standalone (outside any workbook). Fail closed if loading the table fails.
func (s *service) resolveWebhookWorkbookID(
	ctx context.Context,
	workspaceID string,
	webhook *models.WebhookConfig,
	tableWBCache map[string]string,
) (string, error) {
	if webhook == nil {
		return "", nil
	}
	if webhook.TableInstance != nil {
		if webhook.TableInstance.WorkbookID == nil {
			return "", nil
		}
		return *webhook.TableInstance.WorkbookID, nil
	}
	if webhook.TableInstanceID == "" {
		return "", nil
	}
	if tableWBCache != nil {
		if wbID, ok := tableWBCache[webhook.TableInstanceID]; ok {
			return wbID, nil
		}
	}
	tbl, err := s.repo.GetTableByID(ctx, webhook.TableInstanceID, workspaceID)
	if err != nil {
		return "", err
	}
	wbID := ""
	if tbl != nil && tbl.WorkbookID != nil {
		wbID = *tbl.WorkbookID
	}
	if tableWBCache != nil {
		tableWBCache[webhook.TableInstanceID] = wbID
	}
	return wbID, nil
}

// requireWebhookWorkbookAccess enforces minRole on webhook's parent workbook when restricted.
func (s *service) requireWebhookWorkbookAccess(
	ctx context.Context,
	workspaceID string,
	webhook *models.WebhookConfig,
	minRole models.WorkspaceRole,
) error {
	wbID, err := s.resolveWebhookWorkbookID(ctx, workspaceID, webhook, nil)
	if err != nil {
		if errors.Is(err, data.ErrTableNotFound) {
			return backenderr.NewNotFoundError("webhook not found")
		}
		return fmt.Errorf("failed to resolve webhook table: %w", err)
	}
	if wbID == "" {
		return nil
	}
	return s.requireWorkbookRoleIfRestricted(ctx, wbID, workspaceID, callerUserIDFromContext(ctx), minRole)
}

// GetWebhooksByWorkspace retrieves all accessible webhooks for a workspace with exact pagination
// after filtering out webhooks attached to restricted workbooks the caller cannot view.
func (s *service) GetWebhooksByWorkspace(ctx context.Context, workspaceID string, req *requests.ListWebhooksQuery) (*responses.WebhookListResponse, error) {
	// Fetch all workspace webhooks in batches so restricted-workbook filtering runs before
	// pagination slicing; otherwise SQL LIMIT/OFFSET produces short pages and leaks hidden counts.
	const webhookFetchBatch = 500
	var allWebhooks []models.WebhookConfig
	for fetchPage := 1; ; fetchPage++ {
		batch, rawTotal, err := s.repo.GetWebhooksByWorkspace(ctx, workspaceID, fetchPage, webhookFetchBatch, req.TableInstanceID, req.Type)
		if err != nil {
			return nil, fmt.Errorf("failed to get webhooks: %w", err)
		}
		allWebhooks = append(allWebhooks, batch...)
		if len(batch) < webhookFetchBatch || len(allWebhooks) >= rawTotal {
			break
		}
	}

	userID := callerUserIDFromContext(ctx)
	accessCache := make(map[string]bool)
	tableWBCache := make(map[string]string)
	accessible := make([]models.WebhookConfig, 0, len(allWebhooks))
	for i := range allWebhooks {
		wbID, wbErr := s.resolveWebhookWorkbookID(ctx, workspaceID, &allWebhooks[i], tableWBCache)
		if wbErr != nil {
			// Fail closed on table lookup failure or deleted table so inaccessible/orphan webhooks aren't leaked.
			continue
		}
		if wbID != "" && !s.canAccessWorkbookInList(ctx, wbID, workspaceID, userID, accessCache) {
			continue
		}
		accessible = append(accessible, allWebhooks[i])
	}

	total := len(accessible)
	page := req.Page
	if page < 1 {
		page = 1
	}
	limit := req.Limit
	if limit < 1 {
		limit = 20
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	var pageItems []models.WebhookConfig
	start := (page - 1) * limit
	if start < total {
		end := start + limit
		if end > total {
			end = total
		}
		pageItems = accessible[start:end]
	}

	// Convert to response format
	webhookResponses := make([]responses.WebhookListItemResponse, len(pageItems))
	for i, webhook := range pageItems {
		webhookResponses[i] = *responses.ToWebhookListItemResponse(&webhook)
	}

	return &responses.WebhookListResponse{
		Data: webhookResponses,
		Pagination: responses.PaginationResponse{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

// GetWebhookByID retrieves a single webhook by ID within a workspace
func (s *service) GetWebhookByID(ctx context.Context, workspaceID string, webhookID string) (*responses.WebhookResponse, error) {
	webhook, err := s.repo.GetWebhookByID(ctx, workspaceID, webhookID)
	if err != nil {
		return nil, err
	}
	if err := s.requireWebhookWorkbookAccess(ctx, workspaceID, webhook, models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	return responses.ToWebhookResponse(webhook), nil
}

// CreateWebhook creates a new webhook configuration with an associated column
func (s *service) CreateWebhook(ctx context.Context, workspaceID string, organizationID string, userID string, req *requests.CreateWebhookRequest) (*responses.WebhookResponse, error) {
	// Validate the request
	if err := req.Validate(); err != nil {
		return nil, backenderr.NewValidationError(err.Error(), nil)
	}

	// Verify table exists and belongs to the workspace
	table, err := s.repo.GetTableByID(ctx, req.TableInstanceID, workspaceID)
	if err != nil || table == nil {
		return nil, backenderr.NewNotFoundError("table not found or does not belong to this workspace")
	}

	if table.WorkbookID != nil && *table.WorkbookID != "" {
		effectiveUserID := userID
		if effectiveUserID == "" {
			effectiveUserID = callerUserIDFromContext(ctx)
		}
		if err := s.requireWorkbookRoleIfRestricted(ctx, *table.WorkbookID, workspaceID, effectiveUserID, models.WorkspaceRoleEditor); err != nil {
			return nil, err
		}
	}

	// Get entitlement once to check both webhook support and live table quota
	entitlement, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return nil, backenderr.NewInternalError("Unable to verify workspace plan", err)
	}

	// Check webhook entitlement based on plan (2-way vs 1-way)
	// If plan only supports 1-way (incoming) webhooks, reject outgoing webhook creation
	if req.Type == models.WebhookDirectionOutgoing && entitlement.CrmSyncDirection == "one_way" {
		return nil, backenderr.NewForbiddenError("your plan only supports incoming webhooks. Please upgrade to enable outgoing webhooks", nil)
	}

	// Enforce per-plan webhook endpoint count cap (self_host_plan or nil = unlimited).
	if entitlement != nil && !entitlement.IsSelfHost() && entitlement.MaxWebhooks != nil {
		if *entitlement.MaxWebhooks <= 0 {
			return nil, backenderr.NewPlanLimitError(
				backenderr.CodeLimitWebhooks,
				"webhooks are not enabled on your current plan. Please upgrade to create webhooks.",
				0,
				0,
			)
		}
		existingCount, cErr := s.repo.CountWebhooksByWorkspace(ctx, workspaceID)
		if cErr != nil {
			return nil, backenderr.NewInternalError("Failed to check webhook quota", cErr)
		}
		if existingCount >= int64(*entitlement.MaxWebhooks) {
			return nil, backenderr.NewPlanLimitError(
				backenderr.CodeLimitWebhooks,
				fmt.Sprintf("you have reached your webhook limit (%d/%d). Please upgrade your plan to add more webhooks.", existingCount, *entitlement.MaxWebhooks),
				int64(*entitlement.MaxWebhooks),
				existingCount,
			)
		}
	}

	// For incoming webhooks: if the table is not yet active (not a live table),
	// verify the workspace has live table quota available before allowing the webhook.
	if req.Type == models.WebhookDirectionIncoming && !table.IsActive {
		activeTableCount, err := s.repo.GetWorkspaceActiveTableCount(ctx, workspaceID)
		if err != nil {
			return nil, backenderr.NewInternalError("Failed to check live table quota", err)
		}
		if activeTableCount >= entitlement.TotalLiveTables {
			return nil, backenderr.NewForbiddenError(fmt.Sprintf("you have reached your active table limit (%d/%d). Please upgrade your plan to use more live tables",
				activeTableCount, entitlement.TotalLiveTables), nil)
		}
	}

	// Validate that only one webhook of each type can exist per table (single DB call)
	existingWebhooks, err := s.repo.GetWebhooksByTableID(ctx, req.TableInstanceID)
	if err != nil {
		return nil, backenderr.NewInternalError("Failed to check for existing webhooks", err)
	}
	for _, w := range existingWebhooks {
		if w.Type == req.Type {
			return nil, backenderr.NewConflictError(fmt.Sprintf("table can only have one %s webhook", strings.ToLower(string(req.Type))), nil)
		}
	}

	// Generate column name and type for the webhook
	// INCOMING webhooks use "datasource" column type (data coming in)
	// OUTGOING webhooks use "out" column type (data going out)
	var columnDisplayName, columnType string
	if req.Type == models.WebhookDirectionIncoming {
		columnDisplayName = "Incoming Webhook"
		columnType = "datasource"
	} else {
		columnDisplayName = "Outgoing Webhook"
		columnType = "out"
	}

	// INCOMING webhook columns are pinned to position 0 (first column).
	// OUTGOING webhook columns are appended at the end.
	var columnOrder int
	if req.Type == models.WebhookDirectionIncoming {
		columnOrder = 0
	} else {
		columns, err := s.repo.GetAllTableColumns(ctx, req.TableInstanceID, workspaceID, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to get existing columns: %w", err)
		}
		columnOrder = len(columns)
	}

	// Generate IDs upfront so we can link webhook and column together
	columnID := uuid.Must(uuid.NewV7()).String()
	webhookID := uuid.Must(uuid.NewV7()).String()

	// Create the column directly via repo (bypassing service validation)
	// This is necessary because datasource columns require webhookConfigId
	columnName := s.sanitizeColumnName(columnDisplayName)
	column := &models.TableColumn{
		ID:              columnID,
		TableInstanceID: req.TableInstanceID,
		ColumnName:      columnName,
		DisplayName:     columnDisplayName,
		ColumnType:      columnType,
		DataType:        "json",
		ColumnOrder:     columnOrder,
		IsVisible:       true,
		WebhookConfigID: &webhookID,
	}

	// Build webhook config before transaction
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	// No schema is generated from the body mapping: mapped fields are optional and
	// of any type, so normal payloads must not be rejected at ingest.
	validationSchema := make(map[string]interface{})

	method := models.HTTPMethod("POST")
	if req.Method != nil {
		method = *req.Method
	}

	url := ""
	if req.URL != nil {
		url = *req.URL
	}

	var auth = req.Auth
	switch req.Type {
	case models.WebhookDirectionIncoming:
		normalized, err := normalizeIncomingWebhookAuth(req.Auth, nil)
		if err != nil {
			return nil, err
		}
		if err := s.encryptWebhookAuthSecret(normalized); err != nil {
			return nil, fmt.Errorf("failed to encrypt webhook auth secret: %w", err)
		}
		auth = normalized
	case models.WebhookDirectionOutgoing:
		normalized, err := s.normalizeOutgoingWebhookAuth(req.Auth, nil)
		if err != nil {
			return nil, err
		}
		auth = normalized
	default:
		if err := s.encryptWebhookAuthSecret(auth); err != nil {
			return nil, fmt.Errorf("failed to encrypt webhook auth secret: %w", err)
		}
	}

	webhook := &models.WebhookConfig{
		ID:               webhookID,
		TableInstanceID:  req.TableInstanceID,
		ColumnID:         columnID,
		WorkspaceID:      workspaceID,
		OrganizationID:   organizationID,
		CreatedByUserID:  userID,
		Type:             req.Type,
		URL:              url,
		Method:           method,
		Auth:             models.ToBase64JSONB(auth),
		ValidationSchema: models.ToBase64JSONB(validationSchema),
		Event:            models.ToBase64JSONB(req.Event),
		BodyMapping:      models.ToBase64JSONB(req.BodyMapping),
		ExamplePayload:   models.ToBase64JSONB(req.ExamplePayload),
		RunConditions:    models.ToBase64JSONB(req.RunConditions),
		IsActive:         isActive,
	}

	// For OUTGOING webhooks, embed OutConfig directly on the column so no
	// separate UPDATE is needed after the INSERT.
	if req.Type == models.WebhookDirectionOutgoing {
		column.OutConfig = s.buildOutConfigFromWebhook(webhook)
	}

	if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		// Shift existing columns right to make room at position 0 for INCOMING webhook
		if req.Type == models.WebhookDirectionIncoming {
			if err := s.repo.ReorderColumnsOnInsertByCount(txCtx, req.TableInstanceID, 0, 1); err != nil {
				return fmt.Errorf("failed to reorder columns for incoming webhook: %w", err)
			}
		}

		if err := s.repo.CreateTableColumn(txCtx, column); err != nil {
			return fmt.Errorf("failed to create webhook column: %w", err)
		}

		if err := s.addColumnToColumnMapping(txCtx, table, column); err != nil {
			return fmt.Errorf("failed to update column mapping: %w", err)
		}

		if err := s.repo.CreateWebhookConfig(txCtx, webhook); err != nil {
			return fmt.Errorf("failed to create webhook config: %w", err)
		}

		// Mark the table as active (live) when an incoming webhook is configured on a draft table.
		// This claims the live table slot immediately at trigger-config time, so the quota is
		// consumed before the first execution and stays consistent regardless of execution path.
		if req.Type == models.WebhookDirectionIncoming && !table.IsActive {
			if err := s.repo.UpdateTable(txCtx, req.TableInstanceID, workspaceID, map[string]interface{}{"isActive": true}); err != nil {
				return fmt.Errorf("failed to activate table on incoming webhook creation: %w", err)
			}
		}

		if req.Type == models.WebhookDirectionOutgoing {
			newCreditCostEstimate := table.CreditCostEstimate + milicreditsPerCredit
			if err := s.repo.UpdateTable(txCtx, req.TableInstanceID, workspaceID, map[string]interface{}{
				"creditCostEstimate": newCreditCostEstimate,
			}); err != nil {
				return fmt.Errorf("failed to update table credit cost estimate: %w", err)
			}
			s.logger.WithFields(txCtx, map[string]interface{}{
				"webhookId":             webhookID,
				"columnId":              columnID,
				"oldCreditCostEstimate": table.CreditCostEstimate,
				"newCreditCostEstimate": newCreditCostEstimate,
			}).Info("Incremented table credit cost estimate for outgoing webhook")
		}

		return nil
	}); err != nil {
		return nil, err
	}

	// Fetch the complete webhook with relations
	createdWebhook, err := s.repo.GetWebhookByID(ctx, workspaceID, webhook.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch created webhook: %w", err)
	}

	return responses.ToWebhookResponse(createdWebhook), nil
}

// UpdateWebhook updates an existing webhook configuration
func (s *service) UpdateWebhook(ctx context.Context, workspaceID string, webhookID string, req *requests.UpdateWebhookRequest) (*responses.WebhookResponse, error) {
	// Get current webhook to access its column and table
	currentWebhook, err := s.repo.GetWebhookByID(ctx, workspaceID, webhookID)
	if err != nil {
		return nil, err
	}
	if err := s.requireWebhookWorkbookAccess(ctx, workspaceID, currentWebhook, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	// For OUTGOING webhooks, validate that url and method are provided
	if currentWebhook.Type == models.WebhookDirectionOutgoing {
		if req.URL != nil && *req.URL == "" {
			return nil, backenderr.NewValidationError("url cannot be empty for outgoing webhooks", nil)
		}
		if req.Method != nil && *req.Method == "" {
			return nil, backenderr.NewValidationError("method cannot be empty for outgoing webhooks", nil)
		}
	}

	// Build updates map
	updates := make(map[string]interface{})

	if req.URL != nil {
		updates["url"] = *req.URL
	}

	if req.Method != nil {
		updates["method"] = *req.Method
	}

	if req.Auth != nil {
		if currentWebhook.Type == models.WebhookDirectionIncoming {
			storedAuth := s.decryptedWebhookAuthCopy(currentWebhook.Auth)
			normalized, err := normalizeIncomingWebhookAuth(req.Auth, storedAuth)
			if err != nil {
				return nil, err
			}
			if err := s.encryptWebhookAuthSecret(normalized); err != nil {
				return nil, fmt.Errorf("failed to encrypt webhook auth secret: %w", err)
			}
			updates["auth"] = normalized
		} else {
			normalized, err := s.normalizeOutgoingWebhookAuth(req.Auth, currentWebhook.Auth)
			if err != nil {
				return nil, err
			}
			updates["auth"] = normalized
		}
	}

	// Changing the mapping clears a schema left over from older auto-generation (it required every
	// mapped field to be a string). A schema that was set on purpose is kept.
	if req.BodyMapping != nil && isLegacyGeneratedWebhookSchema(currentWebhook.ValidationSchema, currentWebhook.BodyMapping) {
		updates["validationSchema"] = map[string]interface{}{}
	}

	if req.Event != nil {
		updates["event"] = req.Event
	}
	if req.BodyMapping != nil {
		updates["bodyMapping"] = req.BodyMapping
	}
	if req.ExamplePayload != nil {
		updates["examplePayload"] = req.ExamplePayload
	}
	if req.RunConditions != nil {
		updates["runConditions"] = req.RunConditions
	}
	if req.IsActive != nil {
		updates["isActive"] = *req.IsActive
	}

	if len(updates) == 0 {
		// No updates provided, just return current webhook
		return s.GetWebhookByID(ctx, workspaceID, webhookID)
	}

	// Handle bodyMapping changes - create/update child columns based on mapped fields
	if req.BodyMapping != nil {
		if err := s.syncWebhookChildColumns(ctx, currentWebhook, req.BodyMapping); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to sync webhook child columns")
			return nil, fmt.Errorf("failed to sync webhook columns: %w", err)
		}
	}

	// Apply updates to an in-memory copy so we can build OutConfig without an extra SELECT
	updatedWebhook := s.applyWebhookUpdates(currentWebhook, updates)

	if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		if _, err := s.repo.UpdateWebhookConfig(txCtx, webhookID, workspaceID, updates); err != nil {
			return err
		}

		if updatedWebhook.Type == models.WebhookDirectionOutgoing {
			outConfig := s.buildOutConfigFromWebhook(updatedWebhook)
			if err := s.repo.UpdateTableColumn(txCtx, updatedWebhook.ColumnID, map[string]interface{}{
				"outConfig": outConfig,
			}); err != nil {
				return fmt.Errorf("failed to sync OutConfig for outgoing webhook: %w", err)
			}
		}

		return nil
	}); err != nil {
		return nil, err
	}

	s.invalidateWebhookMetaCache(ctx, webhookID)
	return responses.ToWebhookResponse(updatedWebhook), nil
}

// normalizeOutgoingWebhookAuth validates and encrypts the auth configuration for an
// outgoing webhook. Supported types are none, hmac, api_key, and bearer. On update,
// omitting the secret (or header) when keeping the same auth type preserves the stored
// encrypted value.
func (s *service) normalizeOutgoingWebhookAuth(auth interface{}, stored models.Base64JSONB) (map[string]interface{}, error) {
	if auth == nil {
		return nil, nil
	}
	raw, ok := auth.(map[string]interface{})
	if !ok {
		return nil, backenderr.NewValidationError("auth must be an object", nil)
	}

	authType, _ := raw["type"].(string)
	switch authType {
	case "", webhookAuthTypeNone:
		return map[string]interface{}{"type": webhookAuthTypeNone}, nil
	case webhookAuthTypeHMAC, "api_key", webhookAuthTypeBearer:
	default:
		return nil, backenderr.NewValidationError(`auth type must be "none", "hmac", "api_key", or "bearer"`, nil)
	}

	storedType, _ := stored["type"].(string)
	secret, _ := raw["secret"].(string)
	fromStored := false
	if secret == "" && storedType == authType {
		secret, _ = stored["secret"].(string)
		fromStored = true
	}
	if secret == "" {
		return nil, backenderr.NewValidationError("auth secret is required", nil)
	}

	if !fromStored {
		if s.config == nil || strings.TrimSpace(s.config.EncryptionKey) == "" {
			return nil, backenderr.NewInternalError("encryption key is not configured", nil)
		}
		encrypted, err := utils.Encrypt(secret, s.config.EncryptionKey)
		if err != nil {
			return nil, backenderr.NewInternalError("Failed to encrypt webhook auth secret", err)
		}
		secret = encrypted
	}

	result := map[string]interface{}{
		"type":   authType,
		"secret": secret,
	}

	if rawHeader, exists := raw["header"]; exists {
		if rawHeader != nil {
			headerStr, ok := rawHeader.(string)
			if !ok {
				return nil, backenderr.NewValidationError("auth header must be a string", nil)
			}
			headerStr = strings.TrimSpace(headerStr)
			if headerStr != "" {
				if !isValidWebhookHeaderName(headerStr) {
					return nil, backenderr.NewValidationError("auth header must be a valid HTTP header name", nil)
				}
				result["header"] = headerStr
			}
		}
	} else if storedType == authType {
		if storedHeader, ok := stored["header"].(string); ok {
			storedHeader = strings.TrimSpace(storedHeader)
			if storedHeader != "" && isValidWebhookHeaderName(storedHeader) {
				result["header"] = storedHeader
			}
		}
	}

	return result, nil
}

// syncWebhookChildColumns creates or updates child columns based on webhook bodyMapping
// bodyMapping structure: { "fieldName": "{{columnId}}" } or { "fieldName": true }
// When a field is set to true, we create a new child column for that field
func (s *service) syncWebhookChildColumns(ctx context.Context, webhook *models.WebhookConfig, bodyMapping interface{}) error {
	mapping, ok := bodyMapping.(map[string]interface{})
	if !ok {
		return nil // Invalid mapping format, skip
	}

	// Get existing child columns for this webhook
	existingChildren, err := s.repo.GetColumnsByParentColumnID(ctx, webhook.TableInstanceID, webhook.ColumnID)
	if err != nil {
		return fmt.Errorf("failed to get existing child columns: %w", err)
	}

	// Create a map of existing children by their column name for quick lookup
	existingByName := make(map[string]*models.TableColumn)
	for i := range existingChildren {
		existingByName[existingChildren[i].ColumnName] = &existingChildren[i]
	}

	// Track which fields are in the new mapping
	newMappingFields := make(map[string]bool)

	// Process each field in the bodyMapping
	for fieldName, value := range mapping {
		newMappingFields[fieldName] = true

		// Check if the value is a boolean true (meaning we should create a column)
		if boolVal, isBool := value.(bool); isBool && boolVal {
			// Check if a child column already exists for this field
			columnName := s.sanitizeColumnName(fieldName)
			if existing, exists := existingByName[columnName]; exists {
				// A column from an earlier, partly failed save: map the field to it like a fresh create
				mapping[fieldName] = fmt.Sprintf("{{%s}}", existing.ID)
			} else {
				// Create a new child column for this field
				columnReq := &requests.CreateColumnRequest{
					DisplayName:     fieldName,
					ColumnType:      "static",
					DataType:        "text",
					ParentColumnID:  &webhook.ColumnID,
					WebhookConfigID: &webhook.ID,
				}

				newColumn, err := s.CreateTableColumn(ctx, webhook.TableInstanceID, webhook.WorkspaceID, columnReq)
				if err != nil {
					s.logger.WithFields(ctx, map[string]interface{}{
						"fieldName": fieldName,
						"webhookId": webhook.ID,
						"error":     err.Error(),
					}).Warn("Failed to create child column for webhook field")
					return fmt.Errorf("failed to create column for webhook field %q: %w", fieldName, err)
				}

				// Update the bodyMapping to reference the new column ID
				mapping[fieldName] = fmt.Sprintf("{{%s}}", newColumn.ID)
			}
		}
	}

	return nil
}

// sanitizeColumnName converts a display name to a valid column name
func (s *service) sanitizeColumnName(name string) string {
	// Convert to lowercase and replace spaces/special chars with underscores
	result := ""
	for _, c := range name {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			result += string(c)
		} else if c == ' ' || c == '-' || c == '_' {
			result += "_"
		}
	}
	// Ensure we never return an empty column name; use a sensible default if needed.
	if result == "" {
		result = "column"
	}
	return result
}

// DeleteWebhook deletes a webhook configuration and its associated column
func (s *service) DeleteWebhook(ctx context.Context, workspaceID string, webhookID string) error {
	// Get the webhook to find the associated column
	webhook, err := s.repo.GetWebhookByID(ctx, workspaceID, webhookID)
	if err != nil {
		return err
	}
	if err := s.requireWebhookWorkbookAccess(ctx, workspaceID, webhook, models.WorkspaceRoleEditor); err != nil {
		return err
	}
	return s.deleteWebhookRecord(ctx, workspaceID, webhook)
}

// deleteWebhookRecord deletes a fetched webhook config, invalidates its ingest cache, and cleans
// up its associated column. Callers already holding authorization (including post-archive table/
// workbook cleanup where the parent table is already soft-deleted) invoke this directly.
func (s *service) deleteWebhookRecord(ctx context.Context, workspaceID string, webhook *models.WebhookConfig) error {
	if webhook == nil {
		return nil
	}
	// Delete the webhook (cascade will handle WebhookEvent deletion)
	if err := s.repo.DeleteWebhookConfig(ctx, webhook.ID, workspaceID); err != nil {
		return fmt.Errorf("failed to delete webhook: %w", err)
	}
	s.invalidateWebhookMetaCache(ctx, webhook.ID)

	// Also delete the associated column if it exists
	if webhook.ColumnID != "" {
		if err := s.repo.DeleteTableColumn(ctx, webhook.TableInstanceID, webhook.ColumnID); err != nil {
			s.logger.WithFields(ctx, map[string]interface{}{
				"webhookId": webhook.ID,
				"columnId":  webhook.ColumnID,
				"error":     err.Error(),
			}).Warn("Failed to delete webhook column - webhook was deleted successfully")
			// Don't return error - webhook was deleted successfully
		}
	}

	return nil
}

// applyWebhookUpdates returns a shallow copy of webhook with the given updates applied in-memory.
// Relations (TableInstance, Column) are preserved so the result can be passed to ToWebhookResponse.
func (s *service) applyWebhookUpdates(webhook *models.WebhookConfig, updates map[string]interface{}) *models.WebhookConfig {
	cp := *webhook
	for key, val := range updates {
		switch key {
		case "url":
			if v, ok := val.(string); ok {
				cp.URL = v
			}
		case "method":
			if v, ok := val.(models.HTTPMethod); ok {
				cp.Method = v
			}
		case "auth":
			cp.Auth = models.ToBase64JSONB(val)
		case "validationSchema":
			cp.ValidationSchema = models.ToBase64JSONB(val)
		case "event":
			cp.Event = models.ToBase64JSONB(val)
		case "bodyMapping":
			cp.BodyMapping = models.ToBase64JSONB(val)
		case "examplePayload":
			cp.ExamplePayload = models.ToBase64JSONB(val)
		case "runConditions":
			cp.RunConditions = models.ToBase64JSONB(val)
		case "isActive":
			if v, ok := val.(bool); ok {
				cp.IsActive = v
			}
		}
	}
	return &cp
}

// extractColumnIDsFromBodyMapping extracts column IDs from bodyMapping
// bodyMapping structure: { "fieldName": "{{columnId}}" }
func (s *service) extractColumnIDsFromBodyMapping(bodyMapping map[string]interface{}) []string {
	if bodyMapping == nil {
		return []string{}
	}

	columnIDs := make([]string, 0)
	for _, value := range bodyMapping {
		if strVal, ok := value.(string); ok {
			// Check if the value is a column reference in the format {{columnId}}
			if len(strVal) > 2 && strVal[0:2] == "{{" && strVal[len(strVal)-2:] == "}}" {
				columnID := strVal[2 : len(strVal)-2]
				columnIDs = append(columnIDs, columnID)
			}
		}
	}

	return columnIDs
}

// extractColumnIDsFromRunConditions extracts column IDs from runConditions
// runConditions structure: { "conditions": [{ "columnId": "xxx", ... }], "operator": "and" }
func (s *service) extractColumnIDsFromRunConditions(runConditions interface{}) []string {
	if runConditions == nil {
		return []string{}
	}

	// Parse runConditions as a map
	var conditionsMap map[string]interface{}
	switch v := runConditions.(type) {
	case map[string]interface{}:
		conditionsMap = v
	default:
		// Try to marshal and unmarshal to convert to map
		bytes, err := json.Marshal(runConditions)
		if err != nil {
			return []string{}
		}
		if err := json.Unmarshal(bytes, &conditionsMap); err != nil {
			return []string{}
		}
	}

	columnIDs := make([]string, 0)

	// Extract from conditions array
	if conditions, ok := conditionsMap["conditions"].([]interface{}); ok {
		for _, cond := range conditions {
			if condMap, ok := cond.(map[string]interface{}); ok {
				if columnID, ok := condMap["columnId"].(string); ok {
					columnIDs = append(columnIDs, columnID)
				}
			}
		}
	}

	// Extract from nested groups
	if groups, ok := conditionsMap["groups"].([]interface{}); ok {
		for _, group := range groups {
			if groupMap, ok := group.(map[string]interface{}); ok {
				// Recursively extract from nested group
				nestedIDs := s.extractColumnIDsFromRunConditions(groupMap)
				columnIDs = append(columnIDs, nestedIDs...)
			}
		}
	}

	return columnIDs
}

// mergeAndDeduplicateColumnIDs merges two slices of column IDs and removes duplicates
func (s *service) mergeAndDeduplicateColumnIDs(slices ...[]string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0)

	for _, slice := range slices {
		for _, id := range slice {
			if !seen[id] {
				seen[id] = true
				result = append(result, id)
			}
		}
	}

	return result
}

// buildOutConfigFromWebhook creates an OutConfig map from webhook configuration
// This is used to store webhook config in the column's OutConfig field for OUTGOING webhooks
func (s *service) buildOutConfigFromWebhook(webhook *models.WebhookConfig) map[string]interface{} {
	outConfig := map[string]interface{}{
		"webhookId": webhook.ID,
		"type":      string(webhook.Type),
		"isActive":  webhook.IsActive,
	}

	if webhook.URL != "" {
		outConfig["url"] = webhook.URL
	}

	if webhook.Method != "" {
		outConfig["method"] = string(webhook.Method)
	}

	if webhook.Auth != nil {
		outConfig["auth"] = map[string]interface{}(webhook.Auth)
	}
	if webhook.ValidationSchema != nil {
		outConfig["validationSchema"] = map[string]interface{}(webhook.ValidationSchema)
	}
	if webhook.Event != nil {
		outConfig["event"] = map[string]interface{}(webhook.Event)
	}
	if webhook.BodyMapping != nil {
		outConfig["bodyMapping"] = map[string]interface{}(webhook.BodyMapping)
	}
	if webhook.ExamplePayload != nil {
		outConfig["examplePayload"] = map[string]interface{}(webhook.ExamplePayload)
	}

	// Extract column IDs from bodyMapping for depends_on
	// Need to convert Base64JSONB to map[string]interface{} first
	dependsOn := []string{}
	if webhook.BodyMapping != nil {
		bodyMappingMap := map[string]interface{}(webhook.BodyMapping)
		dependsOn = s.extractColumnIDsFromBodyMapping(bodyMappingMap)
	}

	// Extract column IDs from runConditions and add to depends_on
	if webhook.RunConditions != nil {
		// Base64JSONB is already map[string]interface{}, just pass it directly
		runConditionsColumnIDs := s.extractColumnIDsFromRunConditions(webhook.RunConditions)
		// Merge and deduplicate column IDs
		dependsOn = s.mergeAndDeduplicateColumnIDs(dependsOn, runConditionsColumnIDs)
	}

	// Build run_settings - use run_conditions from webhook if provided
	runSettings := map[string]interface{}{
		"auto_trigger":    false,
		"depends_on":      dependsOn,
		"trigger_columns": []string{},
		"run_conditions":  nil,
	}

	// Set run_conditions from webhook config if present
	if webhook.RunConditions != nil {
		runSettings["run_conditions"] = map[string]interface{}(webhook.RunConditions)
	}

	outConfig["run_settings"] = runSettings

	return outConfig
}

// GetWebhookEvents retrieves webhook events (history) for a specific webhook
func (s *service) GetWebhookEvents(ctx context.Context, workspaceID string, webhookID string, req *requests.WebhookEventsQuery) (*responses.WebhookEventListResponse, error) {
	// Verify webhook exists, belongs to workspace, and caller has at least VIEWER workbook access
	webhook, err := s.repo.GetWebhookByID(ctx, workspaceID, webhookID)
	if err != nil {
		return nil, err
	}
	if err := s.requireWebhookWorkbookAccess(ctx, workspaceID, webhook, models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	// Get events from repository
	events, total, err := s.repo.GetWebhookEventsByWebhookID(ctx, webhookID, req.Page, req.Limit, req.Status)
	if err != nil {
		return nil, fmt.Errorf("failed to get webhook events: %w", err)
	}

	// Convert to response format
	eventResponses := make([]responses.WebhookEventResponse, len(events))
	for i, event := range events {
		eventResponses[i] = *responses.ToWebhookEventResponse(&event)
	}

	// Calculate total pages
	totalPages := (total + req.Limit - 1) / req.Limit

	return &responses.WebhookEventListResponse{
		Data: eventResponses,
		Pagination: responses.PaginationResponse{
			Page:       req.Page,
			Limit:      req.Limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

// ReplayWebhookEvent reloads a stored incoming WebhookEvent (verifying workspace and webhook
// ownership), resets its status to PROCESSING, re-invokes ProcessWebhookEvent, and returns the
// updated event record.
func (s *service) ReplayWebhookEvent(ctx context.Context, workspaceID string, webhookID string, eventID string) (*responses.WebhookEventResponse, error) {
	// Verify webhook exists and belongs to the workspace
	webhook, err := s.repo.GetWebhookByID(ctx, workspaceID, webhookID)
	if err != nil {
		return nil, backenderr.NewNotFoundError("webhook not found")
	}
	if webhook == nil {
		return nil, backenderr.NewNotFoundError("webhook not found")
	}
	if err := s.requireWebhookWorkbookAccess(ctx, workspaceID, webhook, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}
	if webhook.Type != models.WebhookDirectionIncoming {
		return nil, backenderr.NewValidationError("only incoming webhook events can be replayed", nil)
	}

	// Load stored event and verify it belongs to this webhook
	event, err := s.repo.GetWebhookEventByID(ctx, eventID)
	if err != nil {
		return nil, fmt.Errorf("failed to get webhook event: %w", err)
	}
	if event == nil || event.WebhookConfigID != webhook.ID {
		return nil, backenderr.NewNotFoundError("webhook event not found")
	}
	if event.Status != models.WebhookEventStatusFailed || !event.Status.CanTransitionTo(models.WebhookEventStatusProcessing) {
		return nil, backenderr.NewValidationError(
			fmt.Sprintf("only failed webhook events can be replayed (current status: %s)", event.Status),
			nil,
		)
	}

	payload, err := extractWebhookEventPayload(event.Payload)
	if err != nil {
		return nil, backenderr.NewValidationError("stored webhook event payload is not a valid JSON object", nil)
	}
	// Only follow the key ingest writes for this event. Any other "_s3_key" came from the
	// sender and must not make the backend read another object.
	if s3Key, ok := payload["_s3_key"].(string); ok && s3Key == webhookSpillS3Key(webhook.WorkspaceID, event.ID) && s.s3Client != nil {
		rawBytes, dlErr := s.s3Client.Download(ctx, s3Key)
		if dlErr != nil {
			return nil, fmt.Errorf("failed to download spilled webhook payload from S3: %w", dlErr)
		}
		if uErr := json.Unmarshal(rawBytes, &payload); uErr != nil {
			return nil, backenderr.NewValidationError("stored S3 webhook event payload is not a valid JSON object", nil)
		}
	}

	prevErrMsg := event.ErrorMessage

	// Reset status to PROCESSING so ProcessWebhookEvent's status-transition guard permits re-processing
	if err := s.repo.UpdateWebhookEventStatus(ctx, event.ID, models.WebhookEventStatusProcessing, nil); err != nil {
		return nil, fmt.Errorf("failed to update webhook event status for replay: %w", err)
	}

	msg := &events.WebhookEventPayload{
		EventID:        event.ID,
		ConfigID:       webhook.ID,
		TableID:        webhook.TableInstanceID,
		ColumnID:       webhook.ColumnID,
		Payload:        payload,
		EventType:      webhook.Event,
		UserID:         webhook.CreatedByUserID,
		OrganizationID: webhook.OrganizationID,
		WorkspaceID:    webhook.WorkspaceID,
	}

	if err := s.processWebhookEvent(ctx, msg, true); err != nil {
		if errors.Is(err, ErrWebhookBusy) {
			// Revert from PROCESSING back to FAILED so the event is not stuck and can be replayed again.
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if updateErr := s.repo.UpdateWebhookEventStatus(rctx, event.ID, models.WebhookEventStatusFailed, prevErrMsg); updateErr != nil && s.logger != nil {
				s.logger.WithError(ctx, updateErr).WithFields(map[string]interface{}{"event_id": event.ID}).Error("Failed to revert webhook event status after busy replay")
			}
		}
		return nil, err
	}

	updated, err := s.repo.GetWebhookEventByID(ctx, event.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to reload replayed webhook event: %w", err)
	}
	if updated == nil {
		event.Status = models.WebhookEventStatusSuccess
		event.ErrorMessage = nil
		return responses.ToWebhookEventResponse(event), nil
	}

	return responses.ToWebhookEventResponse(updated), nil
}

// encryptWebhookAuthSecret encrypts auth["secret"] in place with enc:v1: when ENCRYPTION_KEY is configured.
func (s *service) encryptWebhookAuthSecret(auth interface{}) error {
	if s.config == nil || s.config.EncryptionKey == "" || auth == nil {
		return nil
	}
	authMap, ok := auth.(map[string]interface{})
	if !ok || authMap == nil {
		return nil
	}
	secret, ok := authMap["secret"].(string)
	if !ok || secret == "" {
		return nil
	}
	encrypted, err := utils.Encrypt(secret, s.config.EncryptionKey)
	if err != nil {
		return err
	}
	authMap["secret"] = encrypted
	return nil
}

// decryptedWebhookAuthCopy returns a shallow clone of auth with an encrypted secret decrypted so
// normalizeIncomingWebhookAuth validates the real secret length and preserves it when omitted.
func (s *service) decryptedWebhookAuthCopy(auth models.Base64JSONB) models.Base64JSONB {
	if len(auth) == 0 {
		return auth
	}
	secret, ok := auth["secret"].(string)
	if !ok || !utils.IsEncrypted(secret) || s.config == nil || s.config.EncryptionKey == "" {
		return auth
	}
	decrypted, err := utils.DecryptStrictWithKeys(secret, s.config.EncryptionKey, s.config.EncryptionKeyPrevious)
	if err != nil {
		return auth
	}
	cloned := make(models.Base64JSONB, len(auth))
	for k, v := range auth {
		cloned[k] = v
	}
	cloned["secret"] = decrypted
	return cloned
}

// extractWebhookEventPayload normalizes the interface{} stored in WebhookEvent.Payload into a JSON object map.
func extractWebhookEventPayload(raw interface{}) (map[string]interface{}, error) {
	if raw == nil {
		return map[string]interface{}{}, nil
	}
	switch v := raw.(type) {
	case map[string]interface{}:
		return v, nil
	case models.Base64JSONB:
		return map[string]interface{}(v), nil
	case []byte:
		var out map[string]interface{}
		if err := json.Unmarshal(v, &out); err != nil {
			return nil, err
		}
		return out, nil
	case string:
		var out map[string]interface{}
		if err := json.Unmarshal([]byte(v), &out); err != nil {
			return nil, err
		}
		return out, nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		var out map[string]interface{}
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, err
		}
		return out, nil
	}
}
