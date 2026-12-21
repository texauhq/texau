package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/fieldenc"
	"gorm.io/gorm"
)

// ==================== TEMPLATE CLONE CONSTANTS ====================

// MultiOutputParentSuccessKey is the output field key used by multi-output parent columns
// to indicate successful execution. This key maps to the parent column's UUID in the
// output_mapping, allowing the processor execution logic to signal completion status.
const MultiOutputParentSuccessKey = "success"

// ==================== TEMPLATE CLONE TYPES ====================

// Node represents a single column/node in the workflow DAG (parsed from template nodes JSON)
type Node struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	Type             string        `json:"type"` // static, datasource, processor, derived, out
	IsInput          bool          `json:"is_input"`
	DataType         string        `json:"data_type"`
	DataSemanticType string        `json:"data_semantic_type"`
	ColumnConfig     *ColumnConfig `json:"column_config,omitempty"`
	RunSettings      *RunSettings  `json:"run_settings,omitempty"`
}

// ColumnConfig contains configuration specific to the node type
type ColumnConfig struct {
	ActionID             *string             `json:"action_id"` // Removed omitempty to allow null
	WaterfallTemplateID  string              `json:"waterfall_template_id,omitempty"`
	AccountID            string              `json:"account_id,omitempty"`
	PromptID             string              `json:"prompt_id,omitempty"`
	InputMapping         map[string]string   `json:"input_mapping,omitempty"`
	OutputMapping        map[string]string   `json:"output_mapping,omitempty"`
	Formula              string              `json:"formula,omitempty"`
	CurrentOffset        string              `json:"current_offset,omitempty"`
	Type                 string              `json:"type,omitempty"` // webhook, http_endpoint, etc.
	Webhook              *WebhookConfig      `json:"webhook,omitempty"`
	OutConfigWebhook     *WebhookConfig      `json:"out_config_webhook,omitempty"` // Outgoing webhook config for out type columns
	HTTPEndpoint         *HTTPEndpointConfig `json:"http_endpoint,omitempty"`
	PromptConfig         *PromptConfig       `json:"prompt_config,omitempty"`
	SelectedOutputFields []string            `json:"selected_output_fields,omitempty"` // If empty, all fields are created
	ExpandResults        *bool               `json:"expand_results,omitempty"`         // false keeps list results in one cell instead of creating rows
}

// PromptConfig contains AI prompt configuration
type PromptConfig struct {
	ModelID           string `json:"model_id,omitempty"`
	UserPrompt        string `json:"user_prompt,omitempty"`
	SystemPrompt      string `json:"system_prompt,omitempty"`
	Temperature       string `json:"temperature,omitempty"`
	MaxOutputTokens   int    `json:"max_output_tokens,omitempty"`
	MaxInputCharacter int    `json:"max_input_character,omitempty"`
	OutputType        string `json:"output_type,omitempty"`
	OutputFormat      string `json:"output_format,omitempty"`
}

// WebhookConfig defines webhook configuration for datasource or out columns
type WebhookConfig struct {
	IsActive         bool                   `json:"isActive"`
	URL              string                 `json:"url,omitempty"`
	Method           string                 `json:"method,omitempty"`
	Auth             *WebhookAuth           `json:"auth,omitempty"`
	BodyExample      string                 `json:"body_example,omitempty"`
	BodyMapping      map[string]interface{} `json:"body_mapping,omitempty"`
	ValidationSchema string                 `json:"validation_schema,omitempty"`
	Event            *WebhookEvent          `json:"event,omitempty"`
}

// BodyMappingField defines the structure for each field in webhook body mapping
type BodyMappingField struct {
	DataType         string `json:"data_type"`
	DataSemanticType string `json:"data_semantic_type,omitempty"`
	Name             string `json:"name"`
}

// WebhookAuth defines webhook authentication configuration
type WebhookAuth struct {
	Type        string `json:"type"`
	HmacKeyName string `json:"hmac_key_name,omitempty"`
	ApiKeyName  string `json:"api_key_name,omitempty"`
}

// WebhookEvent defines webhook event configuration
type WebhookEvent struct {
	EventType string   `json:"event_type"`
	UpsertKey []string `json:"upsert_key,omitempty"`
}

// HTTPEndpointConfig defines HTTP endpoint configuration for processor columns.
// Body is stored as json.RawMessage because the frontend may send either a JSON
// string or a JSON object. All internal processing serialises it to a string.
type HTTPEndpointConfig struct {
	URL                string            `json:"url"`                             // URL with {{column}} placeholders and optional :param_name segments
	Method             string            `json:"method"`                          // GET, POST, PUT, PATCH, DELETE
	Headers            map[string]string `json:"headers,omitempty"`               // Custom headers with {{}} support
	Body               json.RawMessage   `json:"body,omitempty"`                  // Request body for POST/PUT/PATCH (string or JSON object)
	Timeout            int               `json:"timeout,omitempty"`               // Request timeout in seconds (default: 30)
	CurlCommand        string            `json:"curl_command,omitempty"`          // Original curl command for reference
	QueryParams        map[string]string `json:"query_params,omitempty"`          // Query parameters appended to URL; values support {{column_id}} placeholders
	PathParams         map[string]string `json:"path_params,omitempty"`           // Path parameters substituted into :param_name segments in the URL; values support {{column_id}} placeholders
	RateLimitPerMinute int               `json:"rate_limit_per_minute,omitempty"` // Per workspace+domain limit; 0 = default (60)
}

// RunSettings defines when and how this node should execute
type RunSettings struct {
	RunConditions  interface{} `json:"run_conditions"` // Can be string (legacy) or AdvancedFilter structure
	DependsOn      []string    `json:"depends_on"`
	AutoTrigger    bool        `json:"auto_trigger"`
	TriggerColumns []string    `json:"trigger_columns"`
}

// WaterfallTemplate represents a waterfall template from the database
// This uses the same definition as models.WaterfallTemplate
type WaterfallTemplate struct {
	ID                      string             `gorm:"column:id" json:"id"`
	TemplateKey             string             `gorm:"column:templateKey" json:"templateKey"`
	TemplateName            string             `gorm:"column:templateName" json:"templateName"`
	Description             *string            `gorm:"column:description" json:"description,omitempty"`
	IsSystemTemplate        bool               `gorm:"column:isSystemTemplate" json:"isSystemTemplate"`
	IsPublic                bool               `gorm:"column:isPublic" json:"isPublic"`
	OrganizationID          *string            `gorm:"column:organizationId" json:"organizationId,omitempty"`
	WorkspaceID             *string            `gorm:"column:workspaceId" json:"workspaceId,omitempty"`
	Category                *string            `gorm:"column:category" json:"category,omitempty"`
	Tags                    models.StringArray `gorm:"column:tags" json:"tags"`
	UseCase                 *string            `gorm:"column:useCase" json:"useCase,omitempty"`
	Version                 int                `gorm:"column:version" json:"version"`
	StopOnFirstSuccess      bool               `gorm:"column:stopOnFirstSuccess" json:"stopOnFirstSuccess"`
	MaxProvidersToTry       *int               `gorm:"column:maxProvidersToTry" json:"maxProvidersToTry,omitempty"`
	AggregatedInputMapping  json.RawMessage    `gorm:"column:aggregatedInputMapping" json:"aggregatedInputMapping"`
	AggregatedOutputMapping json.RawMessage    `gorm:"column:aggregatedOutputMapping" json:"aggregatedOutputMapping"`
	ActionOutputFields      json.RawMessage    `gorm:"column:actionOutputFields" json:"actionOutputFields"`
	ValidationConfig        interface{}        `gorm:"column:validationConfig" json:"validationConfig,omitempty"`
	ActionSequence          models.StringArray `gorm:"column:actionSequence" json:"actionSequence"`
	AdditionalSettings      json.RawMessage    `gorm:"column:additionalSettings" json:"additionalSettings"`
	RunSettings             json.RawMessage    `gorm:"column:runSettings" json:"runSettings"`
	ConditionConfig         interface{}        `gorm:"column:conditionConfig" json:"conditionConfig,omitempty"`
	UsageCount              int                `gorm:"column:usageCount" json:"usageCount"`
	LastUsedAt              *time.Time         `gorm:"column:lastUsedAt" json:"lastUsedAt,omitempty"`
	IsPremium               bool               `gorm:"column:isPremium" json:"isPremium"`
	CreditCostEstimate      *int               `gorm:"column:creditCostEstimate" json:"creditCostEstimate,omitempty"`
	IsActive                bool               `gorm:"column:isActive" json:"isActive"`
	IsFeatured              bool               `gorm:"column:isFeatured" json:"isFeatured"`
	CreatedAt               time.Time          `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt               time.Time          `gorm:"column:updatedAt" json:"updatedAt"`
	CreatedByUserID         *string            `gorm:"column:createdByUserId" json:"createdByUserId,omitempty"`
}

// OrganizationApiKey represents an API key for organization
type OrganizationApiKey struct {
	ID                      string  `json:"id"`
	OrganizationID          string  `json:"organizationId"`
	WorkspaceID             string  `json:"workspaceId"`
	PackageID               string  `json:"packageId"`
	ExternalSecretReference *string `json:"externalSecretReference,omitempty"`
}

// ColumnMappingEntry represents an entry in column mapping
type ColumnMappingEntry struct {
	Key      string `json:"key"`
	Sequence int    `json:"sequence"`
	// child marks an output-field column of a multi-output action. Its key is the bare field
	// name, which can equal another node's id, so references prefer top-level columns.
	child bool
	// inputColumnID is the child column an input mapping reads when it names this
	// multi-output parent: the field in the node's output_mapping, not the whole response.
	inputColumnID string
}

// expandedColumn holds information about a column being generated
type expandedColumn struct {
	UUID                   string
	Node                   Node
	IsWaterfall            bool
	IsWaterfallParent      bool
	IsWaterfallOutputChild bool // True if this is a static output child column for a waterfall parent
	WaterfallID            string
	ParentColumnID         string
	ActionID               string
	Action                 *models.ActionRegistry
	InputParamSchema       string
	OutputParamSchema      string
	ProviderName           string
	SequenceOrder          int
	PackageID              string
	AccountID              string
	ProviderColumnIDs      []string
	ProviderColumnKeys     []string
	IsWebhook              bool
	IsWebhookChild         bool
	WebhookConfigID        string
	WebhookFieldKey        string
	IsMultiOutputParent    bool   // True if this is a parent column for multi-output processor
	IsMultiOutputChild     bool   // True if this is a child column for multi-output processor
	MultiOutputGroupID     string // Shared ID for parent and all children in multi-output group
	OutputFieldKey         string // The specific output field this child column handles
	ChildDataType          string // Data type for this specific output field
	ChildDataSemanticType  string // Semantic type for this specific output field
	IsAIColumn             bool
	PromptID               string
	Prompt                 *models.Prompt
	NewPrompt              bool // Prompt comes from the node's inline prompt_config and is inserted by the clone
}

// waterfallGroupData holds waterfall group information
type waterfallGroupData struct {
	ID                  string
	Name                string
	WaterfallTemplateID string
	WaterfallTemplate   *WaterfallTemplate
	InputColumnMapping  map[string]string
	OutputColumnMapping map[string]string
}

type waterfallAggregatedOutputField struct {
	Name             string
	DisplayName      string
	Type             string
	DataSemanticType string
}

// visibleTo reports whether workspaceID may use the waterfall template: a public or system
// template, one without a workspace (legacy), or the workspace's own.
func (w *WaterfallTemplate) visibleTo(workspaceID string) bool {
	return w.IsPublic || w.IsSystemTemplate || w.WorkspaceID == nil || *w.WorkspaceID == workspaceID
}

// ==================== TEMPLATE CLONE REPOSITORY METHODS ====================

// GetWaterfallTemplate retrieves a waterfall template by ID
func (m *postgresRepositoryManager) GetWaterfallTemplate(ctx context.Context, templateID string) (*WaterfallTemplate, error) {
	var result WaterfallTemplate

	err := m.db.WithContext(ctx).
		Table("\"WaterfallTemplate\"").
		Where("id = ?", templateID).
		First(&result).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get waterfall template")
		return nil, fmt.Errorf("failed to get waterfall_template: %w", err)
	}

	return &result, nil
}

// GetOrganizationApiKey retrieves an workspace API key by workspace ID and package ID
func (m *postgresRepositoryManager) GetOrganizationApiKey(ctx context.Context, workspaceID, packageID string) (*OrganizationApiKey, error) {
	var result OrganizationApiKey

	err := m.db.WithContext(ctx).
		Table("\"OrganizationApiKey\"").
		Where("\"workspaceId\" = ? AND \"packageId\" = ?", workspaceID, packageID).
		First(&result).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get workspace_api_key: %w", err)
	}

	return &result, nil
}

// GetTexauProviderApiKey retrieves the key TexAu provides for a package: an active row of the
// TexAu workspace marked isTexauProvider. The workflow service refuses any other row of that
// workspace. The error wraps gorm.ErrRecordNotFound when there is none.
func (m *postgresRepositoryManager) GetTexauProviderApiKey(ctx context.Context, texauWorkspaceID, packageID string) (*OrganizationApiKey, error) {
	var result OrganizationApiKey
	err := m.getDB(ctx).
		Table("\"OrganizationApiKey\"").
		Where("\"workspaceId\" = ? AND \"packageId\" = ? AND \"isActive\" AND \"isTexauProvider\"", texauWorkspaceID, packageID).
		First(&result).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get the TexAu provider key: %w", err)
	}
	return &result, nil
}

// GetPackageByID retrieves an action package by ID with Redis caching
func (m *postgresRepositoryManager) GetPackageByID(ctx context.Context, packageID string) (*models.ActionPackage, error) {
	startTime := time.Now()
	cacheKey := fmt.Sprintf("packageid:%s", packageID)

	// Try to get from Redis cache first
	var cached string
	cached, err := m.redisClient.Get(ctx, cacheKey)
	if err == nil && cached != "" {
		var pkg models.ActionPackage
		if unmarshalErr := json.Unmarshal([]byte(cached), &pkg); unmarshalErr == nil {
			m.logger.WithFields(ctx, map[string]interface{}{
				"package_id":  packageID,
				"source":      "redis_cache",
				"duration_ms": time.Since(startTime).Milliseconds(),
			}).Debug("Retrieved ActionPackage from Redis cache")
			return &pkg, nil
		} else {
			// Log unmarshal error to debug cache corruption
			previewLen := 200
			if len(cached) < previewLen {
				previewLen = len(cached)
			}
			m.logger.WithError(ctx, unmarshalErr).WithFields(map[string]interface{}{
				"package_id":    packageID,
				"cached_sample": cached[:previewLen], // First 200 chars
				"cached_length": len(cached),
			}).Warn("Failed to unmarshal cached ActionPackage, falling back to DB")
		}
	} else if err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_id": packageID,
		}).Debug("Redis get error, fetching from DB")
	}

	// Not in cache or unmarshal failed, get from DB
	m.logger.WithFields(ctx, map[string]interface{}{
		"package_id": packageID,
	}).Debug("Cache miss, fetching ActionPackage from DB")

	var pkg models.ActionPackage
	dbStartTime := time.Now()
	if err := m.db.WithContext(ctx).Where("id = ?", packageID).First(&pkg).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_id":  packageID,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to get package by ID from DB")
		return nil, fmt.Errorf("failed to get package by ID: %w", err)
	}

	// Store in Redis for future use
	if data, err := json.Marshal(pkg); err == nil {
		if err := m.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err != nil {
			m.logger.WithError(ctx, err).Warn("Failed to cache ActionPackage in Redis")
		} else {
			m.logger.WithFields(ctx, map[string]interface{}{
				"package_id":        packageID,
				"source":            "db",
				"db_duration_ms":    time.Since(dbStartTime).Milliseconds(),
				"total_duration_ms": time.Since(startTime).Milliseconds(),
			}).Debug("Retrieved ActionPackage from DB and cached in Redis")
		}
	}

	return &pkg, nil
}

// ExecuteRawSQL executes a raw SQL statement within a GORM transaction
func (m *postgresRepositoryManager) ExecuteRawSQL(ctx context.Context, sql string) error {
	// If we're already in a transaction, execute directly on that transaction so
	// callers can compose quota lock + clone atomically in one transaction.
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		if err := m.getDB(ctx).Exec(sql).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to execute raw SQL in existing transaction")
			return fmt.Errorf("failed to execute SQL: %w", err)
		}
		return nil
	}

	db := m.db.WithContext(ctx)

	tx := db.Begin()
	if tx.Error != nil {
		m.logger.WithError(ctx, tx.Error).Error("Failed to begin transaction")
		return fmt.Errorf("failed to begin transaction: %w", tx.Error)
	}

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			m.logger.WithFields(ctx, map[string]interface{}{
				"panic": r,
			}).Error("Panic during SQL execution, rolled back transaction")
			panic(r)
		}
	}()

	if err := tx.Exec(sql).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to execute raw SQL")
		if rbErr := tx.Rollback().Error; rbErr != nil {
			m.logger.WithError(ctx, rbErr).Error("Failed to rollback transaction")
		}
		return fmt.Errorf("failed to execute SQL: %w", err)
	}

	if err := tx.Commit().Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to commit transaction")
		if rbErr := tx.Rollback().Error; rbErr != nil {
			m.logger.WithError(ctx, rbErr).Error("Failed to rollback after commit failure")
		}
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// GenerateUniqueTableName generates a unique table name by appending incrementing numbers
// If "My Table" exists, it returns "My Table 1". If "My Table 98" is the highest, it returns "My Table 99".
// Includes soft-deleted tables to avoid DB unique constraint violations.
// When workbookID is provided, uniqueness is scoped to the workbook; otherwise it falls back to workspace scope.
func (m *postgresRepositoryManager) GenerateUniqueTableName(ctx context.Context, workspaceID string, workbookID *string, tableName string) string {
	// Fetch all table names matching the base name pattern in a single query.
	// This matches: exact name, or name followed by space and numbers (e.g., "Table", "Table 1", "Table 99").
	// Use Unscoped() to include soft-deleted tables to avoid DB unique constraint violations.
	var names []string
	pattern := tableName + " %"

	q := m.getDB(ctx).Unscoped().Model(&models.TableInstance{})
	if workbookID != nil && *workbookID != "" {
		// Workbook-scoped: only check names within the same workbook.
		q = q.Where("\"workbookId\" = ? AND (name = ? OR name LIKE ?)", *workbookID, tableName, pattern)
	} else {
		// Workspace-scoped fallback: used when the table has no workbook (e.g. template clone).
		q = q.Where("\"workspaceId\" = ? AND (name = ? OR name LIKE ?)", workspaceID, tableName, pattern)
	}
	err := q.Pluck("name", &names).Error

	if err != nil {
		m.logger.WithError(ctx, err).Warn("Failed to fetch table names, using original name")
		return tableName
	}

	// If no matching names exist, base name is available
	if len(names) == 0 {
		return tableName
	}

	// Check if exact base name exists and find the highest number suffix
	baseNameExists := false
	maxNumber := 0
	prefix := tableName + " "

	for _, name := range names {
		if name == tableName {
			baseNameExists = true
			continue
		}
		// Extract number suffix from names like "Table 1", "Table 99"
		if strings.HasPrefix(name, prefix) {
			suffix := strings.TrimPrefix(name, prefix)
			if num, err := strconv.Atoi(suffix); err == nil && num > maxNumber {
				maxNumber = num
			}
		}
	}

	// If base name doesn't exist, use it
	if !baseNameExists {
		return tableName
	}

	// Return base name with (highest number + 1)
	return fmt.Sprintf("%s %d", tableName, maxNumber+1)
}

// UpdateTemplateUsageStats updates the usage count and last used at for a template
func (m *postgresRepositoryManager) UpdateTemplateUsageStats(ctx context.Context, templateID string) error {
	return m.db.WithContext(ctx).
		Table("\"TableTemplate\"").
		Where("id = ?", templateID).
		Updates(map[string]interface{}{
			"lastUsedAt": time.Now(),
			"usageCount": m.db.Raw("\"usageCount\" + 1"),
		}).Error
}

// GenerateCloneSQL generates SQL statements to clone a template into an instance
func (m *postgresRepositoryManager) GenerateCloneSQL(
	ctx context.Context,
	template *models.TableTemplate,
	tableInstanceID string,
	organizationID string,
	workspaceID string,
	userID string,
	texauWorkflowID string,
) (string, []string, error) {
	now := time.Now().UTC().Format(time.RFC3339)

	var sqlBuilder strings.Builder
	var rowIDs []string

	// Update LastUsedAt and increment UsageCount for the TableTemplate
	sqlBuilder.WriteString("-- Update LastUsedAt and increment UsageCount for the TableTemplate\n")
	fmt.Fprintf(&sqlBuilder, `UPDATE public."TableTemplate"
SET "lastUsedAt" = '%s', "usageCount" = "usageCount" + 1
WHERE "id" = '%s';
`, now, template.ID)

	columnSQL, columnMapping, graphStructure, webhookSQL, err := m.generateTableColumnsFromInputConfig(
		ctx,
		template.Nodes,
		template.GraphStructure,
		tableInstanceID,
		organizationID,
		workspaceID,
		userID,
		texauWorkflowID,
		now,
	)
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate table columns SQL: %w", err)
	}

	columnMappingJSON, _ := json.Marshal(columnMapping)

	// Get description as SQL value
	descriptionSQL := "NULL"
	if template.Description != nil && *template.Description != "" {
		descriptionSQL = fmt.Sprintf("'%s'", escapeSQL(*template.Description))
	}

	// Get credit cost estimate as SQL value
	creditCostSQL := "NULL"
	if template.CreditCostEstimate != nil {
		creditCostSQL = fmt.Sprintf("%d", *template.CreditCostEstimate)
	}

	// Generate a unique name using incremental numbering
	templateName := "Untitled"
	if template.TemplateName != "" {
		templateName = template.TemplateName
	}
	uniqueName := m.GenerateUniqueTableName(ctx, workspaceID, nil, templateName)

	sqlBuilder.WriteString("-- 1. Clone TableTemplate to TableInstance\n")
	fmt.Fprintf(&sqlBuilder, `INSERT INTO public."TableInstance" (
    "id",
    "workspaceId",
    "name",
    "description",
    "templateId",
    "defaultRowLimit",
    "maxRowLimit",
    "settings",
    "columnMapping",
    "graphStructure",
    "creditCostEstimate",
    "isActive",
    "createdByUserId",
    "updatedByUserId",
    "createdAt",
    "updatedAt"
) VALUES (
    '%s',
    '%s',
    '%s',
    %s,
    '%s',
    1000,
    10000,
    '{}',
    '%s'::jsonb,
    '%s'::jsonb,
    %s,
    false,
    '%s',
    '%s',
    '%s',
    '%s'
);

`,
		tableInstanceID,
		workspaceID,
		escapeSQL(uniqueName),
		descriptionSQL,
		template.ID,
		escapeSQLForJSON(string(columnMappingJSON)),
		escapeSQLForJSON(graphStructure),
		creditCostSQL,
		userID,
		userID,
		now,
		now,
	)

	sqlBuilder.WriteString("-- 2. Create TableColumns and WaterfallGroups\n")
	sqlBuilder.WriteString(columnSQL)

	// Add webhook configurations if any
	if webhookSQL != "" {
		sqlBuilder.WriteString("-- 3. Create WebhookConfigs\n")
		sqlBuilder.WriteString(webhookSQL)
	}

	sampleRows := parseTemplateSampleRows(template.SampleRows, 5)
	if len(sampleRows) > 0 {
		rowIDs = appendSampleRowsSQL(&sqlBuilder, sampleRows, columnMapping, tableInstanceID, userID, now)
	} else {
		// Add 1 initial empty row to the new table instance
		sqlBuilder.WriteString("-- 4. Create 1 initial empty row for the table instance\n")

		rowUUID, _ := uuid.NewV7()
		rowID := rowUUID.String()
		rowIDs = append(rowIDs, rowID)

		sqlBuilder.WriteString(formatInsertTableRowSQL(rowID, tableInstanceID, userID, now))
	}

	return sqlBuilder.String(), rowIDs, nil
}

const maxCloneSampleRows = 5

func parseTemplateSampleRows(raw string, maxRows int) []map[string]interface{} {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return nil
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &rows); err != nil || len(rows) == 0 {
		return nil
	}
	if maxRows > 0 && len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	return rows
}

func formatInsertTableRowSQL(rowID, tableInstanceID, userID, now string) string {
	return fmt.Sprintf(`INSERT INTO public."TableRow" (
    "id",
    "tableInstanceId",
    "version",
    "executionCount",
    "createdByUserId",
    "updatedByUserId",
    "createdAt",
    "updatedAt"
) VALUES (
    '%s',
    '%s',
    1,
    0,
    '%s',
    '%s',
    '%s',
    '%s'
);

`,
		rowID,
		tableInstanceID,
		userID,
		userID,
		now,
		now,
	)
}

func appendSampleRowsSQL(
	sqlBuilder *strings.Builder,
	sampleRows []map[string]interface{},
	columnMapping map[string]ColumnMappingEntry,
	tableInstanceID string,
	userID string,
	now string,
) []string {
	keyToColumnID := make(map[string]string, len(columnMapping))
	for colID, entry := range columnMapping {
		if !entry.child && entry.Key != "" {
			keyToColumnID[entry.Key] = colID
		}
	}

	fmt.Fprintf(sqlBuilder, "-- 4. Create %d sample rows for the table instance\n", len(sampleRows))
	rowIDs := make([]string, 0, len(sampleRows))
	for _, row := range sampleRows {
		rowUUID, _ := uuid.NewV7()
		rowID := rowUUID.String()
		rowIDs = append(rowIDs, rowID)
		sqlBuilder.WriteString(formatInsertTableRowSQL(rowID, tableInstanceID, userID, now))

		if len(row) == 0 {
			continue
		}
		keys := make([]string, 0, len(row))
		for k := range row {
			if _, ok := keyToColumnID[k]; ok && row[k] != nil {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			cellUUID, _ := uuid.NewV7()
			valText, valNum, valBool, valJSON := formatSampleCellValuesSQL(row[k])
			fmt.Fprintf(sqlBuilder, `INSERT INTO public."CellData" (
    "id",
    "rowId",
    "columnId",
    "valueText",
    "valueNumber",
    "valueBoolean",
    "valueJson",
    "processingStatus",
    "createdAt",
    "updatedAt"
) VALUES (
    '%s',
    '%s',
    '%s',
    %s,
    %s,
    %s,
    %s,
    'idle',
    '%s',
    '%s'
);

`,
				cellUUID.String(),
				rowID,
				keyToColumnID[k],
				valText,
				valNum,
				valBool,
				valJSON,
				now,
				now,
			)
		}
	}
	return rowIDs
}

func formatSampleCellValuesSQL(val interface{}) (valText, valNum, valBool, valJSON string) {
	valText, valNum, valBool, valJSON = "NULL", "NULL", "NULL", "NULL"
	switch v := val.(type) {
	case string:
		valText = fmt.Sprintf("'%s'", escapeSQL(v))
	case float64:
		valNum = strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		valBool = strconv.FormatBool(v)
	default:
		if raw, err := json.Marshal(v); err == nil {
			valJSON = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(raw)))
		}
	}
	return valText, valNum, valBool, valJSON
}

func (m *postgresRepositoryManager) generateTableColumnsFromInputConfig(
	ctx context.Context,
	nodesJSON string,
	graphStructureJSON string,
	tableInstanceID string,
	organizationID string,
	workspaceID string,
	userID string,
	texauWorkspaceID string,
	now string,
) (string, map[string]ColumnMappingEntry, string, string, error) {
	var nodes []Node
	if err := json.Unmarshal([]byte(nodesJSON), &nodes); err != nil {
		return "", nil, "", "", fmt.Errorf("failed to parse nodes: %w", err)
	}

	if len(nodes) == 0 {
		return "-- No columns to create\n\n", make(map[string]ColumnMappingEntry), graphStructureJSON, "", nil
	}

	sql, columnMapping, webhookSQL, err := m.generateTableColumnsSQL(ctx, nodes, tableInstanceID, organizationID, workspaceID, userID, texauWorkspaceID, now)
	if err != nil {
		return "", nil, "", "", err
	}

	return sql, columnMapping, graphStructureJSON, webhookSQL, nil
}

func (m *postgresRepositoryManager) generateTableColumnsSQL(
	ctx context.Context,
	nodes []Node,
	tableInstanceID string,
	organizationID string,
	workspaceID string,
	userID string,
	texauWorkspaceID string,
	now string,
) (string, map[string]ColumnMappingEntry, string, error) {
	expandedColumns, columnMapping, waterfallGroups, err := m.expandTableColumnsForClone(ctx, nodes, workspaceID, texauWorkspaceID)
	if err != nil {
		return "", nil, "", err
	}

	lookupIndexes := buildTableColumnLookupIndexes(expandedColumns, columnMapping, waterfallGroups)
	waterfallGroupsSQL := generateWaterfallGroupsSQL(waterfallGroups, lookupIndexes, tableInstanceID, now)
	promptsSQL := generateInlinePromptsSQL(expandedColumns, columnMapping, workspaceID, userID, now)
	tableColumnsSQL, err := generateTableColumnsInsertsSQL(expandedColumns, columnMapping, lookupIndexes, tableInstanceID, now)
	if err != nil {
		return "", nil, "", err
	}
	webhookSQL := generateWebhookConfigsSQL(
		expandedColumns,
		columnMapping,
		lookupIndexes,
		tableInstanceID,
		organizationID,
		workspaceID,
		userID,
		now,
	)

	return promptsSQL + waterfallGroupsSQL + tableColumnsSQL, columnMapping, webhookSQL, nil
}

// promptFromInlineConfig builds the prompt of a template AI node that carries prompt_config
// instead of a prompt_id.
func promptFromInlineConfig(id string, node Node) *models.Prompt {
	pc := node.ColumnConfig.PromptConfig
	outputType := pc.OutputType
	if outputType == "" {
		outputType = "text"
	}
	temperature := pc.Temperature
	if temperature == "" {
		temperature = "0.7"
	}
	return &models.Prompt{
		ID:                id,
		Name:              node.Name,
		ModelID:           pc.ModelID,
		Source:            models.PromptSourceUser,
		UserPrompt:        pc.UserPrompt,
		SystemPrompt:      pc.SystemPrompt,
		OutputType:        outputType,
		Temperature:       temperature,
		MaxInputCharacter: pc.MaxInputCharacter,
		MaxOutputTokens:   pc.MaxOutputTokens,
	}
}

// generateInlinePromptsSQL inserts the prompts of AI nodes that carried an inline prompt_config.
// They belong to the cloning workspace and are private. The credit cost, and a missing input
// limit, come from the model, as when the app creates a prompt.
func generateInlinePromptsSQL(expandedColumns []expandedColumn, columnMapping map[string]ColumnMappingEntry, workspaceID, userID, now string) string {
	var b strings.Builder
	for _, col := range expandedColumns {
		if !col.NewPrompt {
			continue
		}
		p := col.Prompt
		model := fmt.Sprintf("(SELECT %%s FROM public.\"AIModel\" WHERE id = '%s')", escapeSQL(p.ModelID))
		maxInput := fmt.Sprintf(model, `"maxInputCharacter"`)
		if p.MaxInputCharacter > 0 {
			maxInput = fmt.Sprintf("%d", p.MaxInputCharacter)
		}
		maxOutput := fmt.Sprintf(model, `"maxOutputTokens"`)
		if p.MaxOutputTokens > 0 {
			maxOutput = fmt.Sprintf("%d", p.MaxOutputTokens)
		}
		fmt.Fprintf(&b, `INSERT INTO public."Prompt" (id, name, description, tags, "modelId", source, "creditCostEstimate", "userPrompt", "systemPrompt", "outputType", temperature, "maxInputCharacter", "maxOutputTokens", "isPublic", "outPutColumnFormat", "workspaceId", "createdByUserId", "createdAt", "updatedAt")
VALUES ('%s', '%s', '', '{}', '%s', 'user', COALESCE(%s, 0), '%s', '%s', '%s', '%s', %s, %s, false, '{}'::jsonb, '%s', '%s', '%s', '%s');
`,
			p.ID, escapeSQL(p.Name), escapeSQL(p.ModelID), fmt.Sprintf(model, `"creditCostEstimate"`),
			escapeSQL(convertFormulaIDsToUUIDs(p.UserPrompt, columnMapping)), escapeSQL(p.SystemPrompt),
			escapeSQL(p.OutputType), escapeSQL(p.Temperature), maxInput, maxOutput,
			escapeSQL(workspaceID), escapeSQL(userID), now, now)
	}
	return b.String()
}

type tableColumnLookupIndexes struct {
	columnIDByLookupKey          map[string]string
	columnNameByID               map[string]string
	multiOutputChildByParent     map[string]map[string]string
	webhookChildTemplateByParent map[string]map[string]string
	waterfallGroupByID           map[string]waterfallGroupData
}

func (m *postgresRepositoryManager) expandTableColumnsForClone(
	ctx context.Context,
	nodes []Node,
	workspaceID string,
	texauWorkspaceID string,
) ([]expandedColumn, map[string]ColumnMappingEntry, []waterfallGroupData, error) {
	columnMapping := make(map[string]ColumnMappingEntry)
	var expandedColumns []expandedColumn
	var waterfallGroups []waterfallGroupData
	sequence := 1

	for _, node := range nodes {
		if node.ColumnConfig != nil && node.ColumnConfig.WaterfallTemplateID != "" {
			waterfallTemplate, err := m.GetWaterfallTemplate(ctx, node.ColumnConfig.WaterfallTemplateID)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("failed to get waterfall template %s: %w", node.ColumnConfig.WaterfallTemplateID, err)
			}
			if !waterfallTemplate.visibleTo(workspaceID) {
				return nil, nil, nil, fmt.Errorf("waterfall template %s not found", node.ColumnConfig.WaterfallTemplateID)
			}

			waterfallGroupUUID, _ := uuid.NewV7()
			waterfallGroupID := waterfallGroupUUID.String()

			parentColumnUUID, _ := uuid.NewV7()
			parentColumnID := parentColumnUUID.String()

			var providerColumnIDs []string
			var providerColumnKeys []string

			// Waterfall doesn't use action schema, so pass empty map for selectDirectFields
			inputColumnMapping := resolveInputMapping(node.ColumnConfig.InputMapping, columnMapping, nil)

			// Output mapping behavior:
			// - single-output waterfall: providers map directly to themselves (legacy behavior)
			// - multi-output waterfall: providers map output fields to dedicated static child columns
			outputColumnMapping := make(map[string]string)
			aggregatedOutputFields := parseWaterfallAggregatedOutputFields(waterfallTemplate.AggregatedOutputMapping)
			aggregatedOutputFieldByName := make(map[string]waterfallAggregatedOutputField, len(aggregatedOutputFields))
			for _, field := range aggregatedOutputFields {
				aggregatedOutputFieldByName[field.Name] = field
			}

			expandedColumns = append(expandedColumns, expandedColumn{
				UUID:               parentColumnID,
				Node:               node,
				IsWaterfallParent:  true,
				WaterfallID:        waterfallGroupID,
				ProviderColumnIDs:  []string{},
				ProviderColumnKeys: []string{},
			})
			parentColumnIndex := len(expandedColumns) - 1

			columnMapping[parentColumnID] = ColumnMappingEntry{
				Key:      normalizeID(node.ID),
				Sequence: sequence,
			}
			sequence++

			for i, actionID := range waterfallTemplate.ActionSequence {
				action, accountID, err := m.resolveActionAndAccount(ctx, actionID, workspaceID, texauWorkspaceID)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("failed to resolve action %s: %w", actionID, err)
				}

				pkg, err := m.GetPackageByID(ctx, *action.PackageID)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("failed to get package %s: %w", *action.PackageID, err)
				}

				providerColumnUUID, _ := uuid.NewV7()
				providerColumnID := providerColumnUUID.String()

				providerColumnName := pkg.DisplayName
				normalizedID := normalizeID(node.ID)
				providerKey := fmt.Sprintf("%s_%s", normalizedID, pkg.PackageKey)

				providerColumnIDs = append(providerColumnIDs, providerColumnID)
				providerColumnKeys = append(providerColumnKeys, providerKey)

				expandedColumns = append(expandedColumns, expandedColumn{
					UUID:           providerColumnID,
					Node:           node,
					IsWaterfall:    true,
					WaterfallID:    waterfallGroupID,
					ParentColumnID: parentColumnID,
					ActionID:       actionID,
					Action:         action,
					ProviderName:   providerColumnName,
					SequenceOrder:  i,
					PackageID:      *action.PackageID,
					AccountID:      accountID,
				})

				columnMapping[providerColumnID] = ColumnMappingEntry{
					Key:      providerKey,
					Sequence: sequence,
				}
				sequence++
			}

			expandedColumns[parentColumnIndex].ProviderColumnIDs = providerColumnIDs
			expandedColumns[parentColumnIndex].ProviderColumnKeys = providerColumnKeys

			// Decide whether to materialize waterfall output child columns.
			// Guard keeps single-output waterfalls unchanged.
			shouldCreateWaterfallOutputChildren := len(node.ColumnConfig.OutputMapping) > 1 || len(aggregatedOutputFields) > 1

			if shouldCreateWaterfallOutputChildren {
				parentKey := node.ID
				normalizedParentKey := normalizeID(parentKey)
				seenChildKeys := make(map[string]string) // normalized key -> original key

				// If the template node already carries explicit output mapping, preserve it.
				// Otherwise, fallback to all fields from the waterfall template's aggregated output mapping.
				if len(node.ColumnConfig.OutputMapping) > 0 {
					outputFields := make([]string, 0, len(node.ColumnConfig.OutputMapping))
					for fieldName := range node.ColumnConfig.OutputMapping {
						outputFields = append(outputFields, fieldName)
					}
					sort.Strings(outputFields)

					for _, fieldName := range outputFields {
						childKey := node.ColumnConfig.OutputMapping[fieldName]
						if childKey == "" {
							childKey = fieldName
						}
						normalizedChildKey := normalizeID(childKey)

						if childKey == parentKey || normalizedChildKey == normalizedParentKey {
							return nil, nil, nil, fmt.Errorf("invalid waterfall output mapping for node %s: child key %q conflicts with parent key %q", node.ID, childKey, node.ID)
						}
						if previousField, exists := seenChildKeys[normalizedChildKey]; exists {
							return nil, nil, nil, fmt.Errorf("invalid waterfall output mapping for node %s: duplicate child key %q used by fields %q and %q", node.ID, childKey, previousField, fieldName)
						}
						seenChildKeys[normalizedChildKey] = fieldName

						fieldMeta, hasMeta := aggregatedOutputFieldByName[fieldName]
						displayName := fieldName
						dataType := "text"
						dataSemanticType := ""
						if hasMeta {
							if fieldMeta.DisplayName != "" {
								displayName = fieldMeta.DisplayName
							}
							if fieldMeta.Type != "" {
								dataType = fieldMeta.Type
							}
							dataSemanticType = fieldMeta.DataSemanticType
						}

						childColumnUUID, _ := uuid.NewV7()
						childColumnID := childColumnUUID.String()

						childNode := Node{
							ID:               childKey,
							Name:             displayName,
							Type:             "static",
							DataType:         dataType,
							DataSemanticType: dataSemanticType,
						}

						expandedColumns = append(expandedColumns, expandedColumn{
							UUID:                   childColumnID,
							Node:                   childNode,
							IsWaterfallOutputChild: true,
							WaterfallID:            waterfallGroupID,
							ParentColumnID:         parentColumnID,
							OutputFieldKey:         fieldName,
							ChildDataType:          dataType,
							ChildDataSemanticType:  dataSemanticType,
						})

						columnMapping[childColumnID] = ColumnMappingEntry{
							Key:      childKey,
							Sequence: sequence,
						}
						sequence++

						outputColumnMapping[fieldName] = childColumnID
					}
				} else {
					for _, field := range aggregatedOutputFields {
						fieldName := field.Name
						if fieldName == "" {
							continue
						}

						childKey := fieldName
						normalizedChildKey := normalizeID(childKey)
						if childKey == parentKey || normalizedChildKey == normalizedParentKey {
							return nil, nil, nil, fmt.Errorf("invalid waterfall aggregated output field for node %s: child key %q conflicts with parent key %q", node.ID, childKey, node.ID)
						}
						if previousField, exists := seenChildKeys[normalizedChildKey]; exists {
							return nil, nil, nil, fmt.Errorf("invalid waterfall aggregated output mapping for node %s: duplicate child key %q used by fields %q and %q", node.ID, childKey, previousField, fieldName)
						}
						seenChildKeys[normalizedChildKey] = fieldName

						displayName := field.DisplayName
						if displayName == "" {
							displayName = fieldName
						}
						dataType := field.Type
						if dataType == "" {
							dataType = "text"
						}

						childColumnUUID, _ := uuid.NewV7()
						childColumnID := childColumnUUID.String()

						childNode := Node{
							ID:               childKey,
							Name:             displayName,
							Type:             "static",
							DataType:         dataType,
							DataSemanticType: field.DataSemanticType,
						}

						expandedColumns = append(expandedColumns, expandedColumn{
							UUID:                   childColumnID,
							Node:                   childNode,
							IsWaterfallOutputChild: true,
							WaterfallID:            waterfallGroupID,
							ParentColumnID:         parentColumnID,
							OutputFieldKey:         fieldName,
							ChildDataType:          dataType,
							ChildDataSemanticType:  field.DataSemanticType,
						})

						columnMapping[childColumnID] = ColumnMappingEntry{
							Key:      childKey,
							Sequence: sequence,
						}
						sequence++

						outputColumnMapping[fieldName] = childColumnID
					}
				}
			} else {
				// Legacy single-output behavior
				for outputKey := range node.ColumnConfig.OutputMapping {
					outputColumnMapping[outputKey] = outputKey
				}
			}

			waterfallGroups = append(waterfallGroups, waterfallGroupData{
				ID:                  waterfallGroupID,
				Name:                node.Name,
				WaterfallTemplateID: node.ColumnConfig.WaterfallTemplateID,
				WaterfallTemplate:   waterfallTemplate,
				InputColumnMapping:  inputColumnMapping,
				OutputColumnMapping: outputColumnMapping,
			})

		} else if node.ColumnConfig != nil && node.ColumnConfig.Type == "webhook" && node.ColumnConfig.Webhook != nil {
			webhookUUID, _ := uuid.NewV7()
			webhookConfigID := webhookUUID.String()

			columnUUID, _ := uuid.NewV7()
			columnID := columnUUID.String()

			expandedColumns = append(expandedColumns, expandedColumn{
				UUID:            columnID,
				Node:            node,
				IsWebhook:       true,
				WebhookConfigID: webhookConfigID,
			})

			columnMapping[columnID] = ColumnMappingEntry{
				Key:      node.ID,
				Sequence: sequence,
			}
			sequence++

			if node.Type == "datasource" {
				webhookConfig := node.ColumnConfig.Webhook
				bodyMappingFields := parseBodyMappingFields(webhookConfig.BodyMapping)

				for fieldKey, fieldConfig := range bodyMappingFields {
					childColumnUUID, _ := uuid.NewV7()
					childColumnID := childColumnUUID.String()

					normalizedFieldKey := normalizeID(fieldKey)

					childNode := Node{
						ID:               normalizedFieldKey,
						Name:             fieldConfig.Name,
						Type:             "static",
						DataType:         fieldConfig.DataType,
						DataSemanticType: fieldConfig.DataSemanticType,
					}

					expandedColumns = append(expandedColumns, expandedColumn{
						UUID:            childColumnID,
						Node:            childNode,
						IsWebhookChild:  true,
						ParentColumnID:  columnID,
						WebhookFieldKey: fieldKey,
					})

					columnMapping[childColumnID] = ColumnMappingEntry{
						Key:      normalizedFieldKey,
						Sequence: sequence,
					}
					sequence++
				}
			}

		} else if node.ColumnConfig != nil && node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != "" {
			action, accountID, err := m.resolveActionAndAccount(ctx, *node.ColumnConfig.ActionID, workspaceID, texauWorkspaceID)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("failed to resolve action %s: %w", *node.ColumnConfig.ActionID, err)
			}

			inputParamSchema := ""
			outputParamSchema := ""
			if action.InputParameterSchema != nil {
				if schemaBytes, err := json.Marshal(action.InputParameterSchema); err == nil {
					inputParamSchema = string(schemaBytes)
				}
			}
			if action.OutputParameterSchema != nil {
				if schemaBytes, err := json.Marshal(action.OutputParameterSchema); err == nil {
					outputParamSchema = string(schemaBytes)
				}
			}

			packageID := ""
			if action.PackageID != nil {
				packageID = *action.PackageID
			}

			// Check if this is an action column with multiple output fields
			var outputFields []map[string]interface{}
			isActionColumn := node.Type == "processor" || node.Type == "datasource"
			hasMultipleOutputs := false
			hasSelectedOutputFields := node.ColumnConfig != nil && len(node.ColumnConfig.SelectedOutputFields) > 0

			if isActionColumn && len(action.OutputParameterSchema) > 0 {
				// Unmarshal directly from json.RawMessage
				// Handle both direct array and double-encoded JSON string cases
				if err := json.Unmarshal(action.OutputParameterSchema, &outputFields); err != nil {
					// Try double-encoded JSON string
					var schemaString string
					if err2 := json.Unmarshal(action.OutputParameterSchema, &schemaString); err2 == nil {
						if err3 := json.Unmarshal([]byte(schemaString), &outputFields); err3 == nil {
							hasMultipleOutputs = len(outputFields) > 1
						} else {
							m.logger.WithError(ctx, err3).WithFields(map[string]interface{}{
								"action_id":  *node.ColumnConfig.ActionID,
								"error_type": "double_encoded_unmarshal",
							}).Error("Failed to unmarshal OutputParameterSchema (double-encoded)")
						}
					} else {
						m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
							"action_id":  *node.ColumnConfig.ActionID,
							"error_type": "initial_unmarshal",
						}).Error("Failed to unmarshal OutputParameterSchema")
					}
				} else {
					hasMultipleOutputs = len(outputFields) > 1
				}
			}

			// If action column with multiple outputs OR with selected_output_fields, create parent + child columns
			// This handles both multi-output columns and single-output columns with explicit field selection
			if isActionColumn && len(outputFields) > 0 && (hasMultipleOutputs || hasSelectedOutputFields) {
				// Create multi-output group ID
				multiOutputGroupUUID, _ := uuid.NewV7()
				multiOutputGroupID := multiOutputGroupUUID.String()

				// Create parent column ID
				parentColumnUUID, _ := uuid.NewV7()
				parentColumnID := parentColumnUUID.String()

				var childColumnIDs []string
				var childColumnKeys []string

				// Add parent column to expandedColumns
				actionIDStr := ""
				if node.ColumnConfig.ActionID != nil {
					actionIDStr = *node.ColumnConfig.ActionID
				}
				expandedColumns = append(expandedColumns, expandedColumn{
					UUID:                parentColumnID,
					Node:                node,
					IsMultiOutputParent: true,
					MultiOutputGroupID:  multiOutputGroupID,
					ActionID:            actionIDStr,
					Action:              action,
					InputParamSchema:    inputParamSchema,
					OutputParamSchema:   outputParamSchema,
					PackageID:           packageID,
					AccountID:           accountID,
					ProviderColumnIDs:   []string{},
					ProviderColumnKeys:  []string{},
				})
				parentColumnIndex := len(expandedColumns) - 1

				columnMapping[parentColumnID] = ColumnMappingEntry{
					Key:      node.ID,
					Sequence: sequence,
				}
				sequence++

				// Create a map for quick lookup of selected fields
				selectedFieldsMap := make(map[string]bool)
				if node.ColumnConfig != nil && len(node.ColumnConfig.SelectedOutputFields) > 0 {
					for _, fieldName := range node.ColumnConfig.SelectedOutputFields {
						selectedFieldsMap[fieldName] = true
					}
				}

				// Create child columns for each output field
				for i, outputField := range outputFields {
					fieldName, ok := outputField["name"].(string)
					if !ok || fieldName == "" {
						continue
					}
					fieldDisplayName, displayNameOk := outputField["displayName"].(string)
					if !displayNameOk {
						continue
					}

					// Filter: if selected_output_fields is specified, only create columns for those fields
					if len(selectedFieldsMap) > 0 && !selectedFieldsMap[fieldName] {
						continue
					}

					// Extract data_type and data_semantic_type from output field
					fieldDataType := ""
					if dt, ok := outputField["type"].(string); ok {
						fieldDataType = dt
					}
					fieldSemanticType := ""
					if dst, ok := outputField["dataSemanticType"].(string); ok {
						fieldSemanticType = dst
					}

					childColumnUUID, _ := uuid.NewV7()
					childColumnID := childColumnUUID.String()

					normalizedNodeID := normalizeID(node.ID)
					childKey := fmt.Sprintf("%s_%s", normalizedNodeID, normalizeID(fieldName))

					childColumnIDs = append(childColumnIDs, childColumnID)
					childColumnKeys = append(childColumnKeys, childKey)

					// Add child column
					// Child columns are static and don't have actionId or accountId
					expandedColumns = append(expandedColumns, expandedColumn{
						UUID:                  childColumnID,
						Node:                  node,
						IsMultiOutputChild:    true,
						MultiOutputGroupID:    multiOutputGroupID,
						ParentColumnID:        parentColumnID,
						ActionID:              "", // Static child columns don't have actionId
						Action:                action,
						InputParamSchema:      inputParamSchema,
						OutputParamSchema:     outputParamSchema,
						ProviderName:          fieldDisplayName,
						OutputFieldKey:        fieldName,
						SequenceOrder:         i,
						PackageID:             packageID,
						AccountID:             "", // Static child columns don't have accountId
						ChildDataType:         fieldDataType,
						ChildDataSemanticType: fieldSemanticType,
					})

					columnMapping[childColumnID] = ColumnMappingEntry{
						Key:      fieldName, // Use just field name in original format (don't normalize dashes)
						Sequence: sequence,
						child:    true,
					}
					if _, isMain := node.ColumnConfig.OutputMapping[fieldName]; isMain {
						parent := columnMapping[parentColumnID]
						parent.inputColumnID = childColumnID
						columnMapping[parentColumnID] = parent
					}
					sequence++
				}

				// Update parent with all child IDs
				expandedColumns[parentColumnIndex].ProviderColumnIDs = childColumnIDs
				expandedColumns[parentColumnIndex].ProviderColumnKeys = childColumnKeys
			} else {
				// Single output or non-processor: create single column as before
				columnUUID, _ := uuid.NewV7()
				columnID := columnUUID.String()

				actionIDStr := ""
				if node.ColumnConfig.ActionID != nil {
					actionIDStr = *node.ColumnConfig.ActionID
				}
				expandedColumns = append(expandedColumns, expandedColumn{
					UUID:              columnID,
					Node:              node,
					ActionID:          actionIDStr,
					Action:            action,
					InputParamSchema:  inputParamSchema,
					OutputParamSchema: outputParamSchema,
					PackageID:         packageID,
					AccountID:         accountID,
				})

				columnMapping[columnID] = ColumnMappingEntry{
					Key:      node.ID,
					Sequence: sequence,
				}
				sequence++
			}
		} else if node.ColumnConfig != nil && (node.ColumnConfig.PromptID != "" || node.ColumnConfig.PromptConfig != nil) {
			// This is an AI column - create a single processor column
			promptID := node.ColumnConfig.PromptID
			var prompt *models.Prompt
			newPrompt := false
			if promptID != "" {
				// A template node may name any prompt id, so resolve it only among the cloning
				// workspace's prompts and the system prompts.
				var err error
				prompt, err = m.GetPromptByID(ctx, workspaceID, texauWorkspaceID, promptID)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("failed to get prompt %s: %w", promptID, err)
				}
			} else {
				// An inline prompt becomes a prompt of the cloning workspace, the way the AI column
				// modal creates one: the workflow runs a column as AI only when it has a prompt_id.
				promptUUID, _ := uuid.NewV7()
				promptID = promptUUID.String()
				prompt = promptFromInlineConfig(promptID, node)
				newPrompt = true
			}

			columnUUID, _ := uuid.NewV7()
			columnID := columnUUID.String()

			expandedColumns = append(expandedColumns, expandedColumn{
				UUID:       columnID,
				Node:       node,
				IsAIColumn: true,
				PromptID:   promptID,
				Prompt:     prompt,
				NewPrompt:  newPrompt,
			})

			columnMapping[columnID] = ColumnMappingEntry{
				Key:      node.ID,
				Sequence: sequence,
			}
			sequence++
		} else if node.Type == "out" && node.ColumnConfig != nil && node.ColumnConfig.OutConfigWebhook != nil {
			// Out type column with outgoing webhook config
			webhookUUID, _ := uuid.NewV7()
			webhookConfigID := webhookUUID.String()

			columnUUID, _ := uuid.NewV7()
			columnID := columnUUID.String()

			expandedColumns = append(expandedColumns, expandedColumn{
				UUID:            columnID,
				Node:            node,
				WebhookConfigID: webhookConfigID,
			})

			columnMapping[columnID] = ColumnMappingEntry{
				Key:      node.ID,
				Sequence: sequence,
			}
			sequence++
		} else {
			columnUUID, _ := uuid.NewV7()
			columnID := columnUUID.String()

			expandedColumns = append(expandedColumns, expandedColumn{
				UUID: columnID,
				Node: node,
			})

			columnMapping[columnID] = ColumnMappingEntry{
				Key:      node.ID,
				Sequence: sequence,
			}
			sequence++
		}
	}

	return expandedColumns, columnMapping, waterfallGroups, nil
}

func buildTableColumnLookupIndexes(
	expandedColumns []expandedColumn,
	columnMapping map[string]ColumnMappingEntry,
	waterfallGroups []waterfallGroupData,
) tableColumnLookupIndexes {
	columnIDByLookupKey := make(map[string]string)
	columnSeqByLookupKey := make(map[string]int)
	for colID, mapping := range columnMapping {
		candidateKeys := []string{mapping.Key, normalizeID(mapping.Key)}
		for _, key := range candidateKeys {
			if key == "" {
				continue
			}
			existingSeq, exists := columnSeqByLookupKey[key]
			if !exists || mapping.Sequence < existingSeq {
				columnIDByLookupKey[key] = colID
				columnSeqByLookupKey[key] = mapping.Sequence
			}
		}
	}

	columnNameByID := make(map[string]string, len(expandedColumns))
	multiOutputChildByParent := make(map[string]map[string]string)
	webhookChildTemplateByParent := make(map[string]map[string]string)
	for _, col := range expandedColumns {
		columnNameByID[col.UUID] = col.Node.Name

		if col.IsMultiOutputChild && col.ParentColumnID != "" && col.OutputFieldKey != "" {
			if _, ok := multiOutputChildByParent[col.ParentColumnID]; !ok {
				multiOutputChildByParent[col.ParentColumnID] = make(map[string]string)
			}
			multiOutputChildByParent[col.ParentColumnID][col.OutputFieldKey] = col.UUID
		}

		if col.IsWebhookChild && col.ParentColumnID != "" && col.WebhookFieldKey != "" {
			if _, ok := webhookChildTemplateByParent[col.ParentColumnID]; !ok {
				webhookChildTemplateByParent[col.ParentColumnID] = make(map[string]string)
			}
			webhookChildTemplateByParent[col.ParentColumnID][col.WebhookFieldKey] = fmt.Sprintf("{{%s}}", col.UUID)
		}
	}

	waterfallGroupByID := make(map[string]waterfallGroupData, len(waterfallGroups))
	for _, wfGroup := range waterfallGroups {
		waterfallGroupByID[wfGroup.ID] = wfGroup
	}

	return tableColumnLookupIndexes{
		columnIDByLookupKey:          columnIDByLookupKey,
		columnNameByID:               columnNameByID,
		multiOutputChildByParent:     multiOutputChildByParent,
		webhookChildTemplateByParent: webhookChildTemplateByParent,
		waterfallGroupByID:           waterfallGroupByID,
	}
}

func generateWaterfallGroupsSQL(
	waterfallGroups []waterfallGroupData,
	lookupIndexes tableColumnLookupIndexes,
	tableInstanceID string,
	now string,
) string {
	var sqlBuilder strings.Builder

	for _, wfGroup := range waterfallGroups {
		var aggregatedInputMapping []map[string]any
		var aggregatedRequiredInputColumnIds []string
		var aggregatedRequiredInputColumnNames []string
		creditCostEstimate := 0
		if wfGroup.WaterfallTemplate.CreditCostEstimate != nil {
			creditCostEstimate = *wfGroup.WaterfallTemplate.CreditCostEstimate
		}
		requiredParamNames := make(map[string]bool)
		if err := json.Unmarshal(wfGroup.WaterfallTemplate.AggregatedInputMapping, &aggregatedInputMapping); err == nil {
			for _, inputParam := range aggregatedInputMapping {
				paramName, ok := inputParam["name"].(string)
				if !ok || paramName == "" {
					continue
				}
				optional := false
				if optVal, ok := inputParam["optional"].(bool); ok {
					optional = optVal
				}
				if !optional {
					requiredParamNames[paramName] = true
					requiredParamNames[normalizeID(paramName)] = true
				}
			}
		}

		seenRequiredColumnIDs := make(map[string]bool)
		mappingParamNames := make([]string, 0, len(wfGroup.InputColumnMapping))
		for paramName := range wfGroup.InputColumnMapping {
			mappingParamNames = append(mappingParamNames, paramName)
		}
		sort.Strings(mappingParamNames)

		for _, paramName := range mappingParamNames {
			columnID := wfGroup.InputColumnMapping[paramName]
			if columnID == "" {
				continue
			}
			if !requiredParamNames[paramName] && !requiredParamNames[normalizeID(paramName)] {
				continue
			}
			if seenRequiredColumnIDs[columnID] {
				continue
			}
			seenRequiredColumnIDs[columnID] = true

			aggregatedRequiredInputColumnIds = append(aggregatedRequiredInputColumnIds, columnID)
			if colName, exists := lookupIndexes.columnNameByID[columnID]; exists {
				aggregatedRequiredInputColumnNames = append(aggregatedRequiredInputColumnNames, colName)
			}
		}

		aggregatedInputMappingJSON := "{}"
		if len(wfGroup.InputColumnMapping) > 0 {
			if mappingBytes, err := json.Marshal(wfGroup.InputColumnMapping); err == nil {
				aggregatedInputMappingJSON = string(mappingBytes)
			}
		}

		inputColumnIdsSQL := "NULL"
		inputColumnNamesSQL := "NULL"
		if len(aggregatedRequiredInputColumnIds) > 0 {
			inputColumnIdsSQL = fmt.Sprintf("'{%s}'", strings.Join(aggregatedRequiredInputColumnIds, ","))
		}
		if len(aggregatedRequiredInputColumnNames) > 0 {
			escapedNames := make([]string, len(aggregatedRequiredInputColumnNames))
			for i, name := range aggregatedRequiredInputColumnNames {
				escapedNames[i] = fmt.Sprintf("\"%s\"", escapeSQL(name))
			}
			inputColumnNamesSQL = fmt.Sprintf("'{%s}'", strings.Join(escapedNames, ","))
		}

		fmt.Fprintf(&sqlBuilder, `INSERT INTO public."WaterfallGroup" (
	"id",
	"tableInstanceId",
	"name",
	"stopOnFirstSuccess",
	"maxProvidersToTry",
	"aggregatedRequiredInputColumnIds",
	"aggregatedRequiredInputColumnNames",
	"aggregatedInputMapping",
	"runSettings",
	"additionalSettings",
	"creditCostEstimate",
	"createdAt",
	"updatedAt"
) VALUES (
	'%s',
	'%s',
	'%s',
	%t,
	%s,
	%s,
	%s,
	'%s',
	'%s',
	'%s',
	%d,
	'%s',
	'%s'
);

`,
			wfGroup.ID,
			tableInstanceID,
			escapeSQL(wfGroup.Name),
			wfGroup.WaterfallTemplate.StopOnFirstSuccess,
			toSQLNullableInt(wfGroup.WaterfallTemplate.MaxProvidersToTry),
			inputColumnIdsSQL,
			inputColumnNamesSQL,
			escapeSQLForJSON(aggregatedInputMappingJSON),
			escapeSQLForJSON(string(wfGroup.WaterfallTemplate.RunSettings)),
			escapeSQLForJSON(string(wfGroup.WaterfallTemplate.AdditionalSettings)),
			creditCostEstimate,
			now,
			now,
		)
	}

	return sqlBuilder.String()
}

func generateTableColumnsInsertsSQL(
	expandedColumns []expandedColumn,
	columnMapping map[string]ColumnMappingEntry,
	lookupIndexes tableColumnLookupIndexes,
	tableInstanceID string,
	now string,
) (string, error) {
	var sqlBuilder strings.Builder

	for _, col := range expandedColumns {
		dataType := normalizeDataType(col.Node.DataType)
		dataSemanticType := col.Node.DataSemanticType

		// For multi-output child columns, use child-specific data types if available
		if col.IsMultiOutputChild {
			if col.ChildDataType != "" {
				dataType = normalizeDataType(col.ChildDataType)
			}
			if col.ChildDataSemanticType != "" {
				dataSemanticType = col.ChildDataSemanticType
			}
		}

		var processorConfig, derivedConfig, datasourceConfig, outConfig, accountID, webhookConfigId = "NULL", "NULL", "NULL", "NULL", "NULL", "NULL"
		var actionIDVal, waterfallGroupID, dataSemanticTypeSQL = "NULL", "NULL", "NULL"
		parentColumnID := "NULL"

		// Use Node.ID for columnName (snake_case) and Node.Name for displayName
		columnName := col.Node.ID
		displayName := col.Node.Name
		columnType := col.Node.Type
		if !validColumnTypes[columnType] {
			columnType = "static"
		}

		if validDataSemanticTypes[dataSemanticType] {
			dataSemanticTypeSQL = fmt.Sprintf("'%s'", escapeSQL(dataSemanticType))
		}

		if col.IsWebhook {
			if col.WebhookConfigID != "" {
				webhookConfigId = fmt.Sprintf("'%s'", col.WebhookConfigID)
			}
			if col.Node.Type == "datasource" {
				dataType = "boolean"
			}
		} else if col.IsWebhookChild {
			if col.ParentColumnID != "" {
				parentColumnID = fmt.Sprintf("'%s'", col.ParentColumnID)
			}
		} else if col.IsWaterfallOutputChild {
			columnType = "static"
			if col.ParentColumnID != "" {
				parentColumnID = fmt.Sprintf("'%s'", col.ParentColumnID)
			}
			if col.WaterfallID != "" {
				waterfallGroupID = fmt.Sprintf("'%s'", col.WaterfallID)
			}
		} else if col.IsWaterfallParent {
			// Waterfall parent columns should always be of type "derived"
			columnType = "derived"
			waterfallGroupID = fmt.Sprintf("'%s'", col.WaterfallID)

			if len(col.ProviderColumnIDs) > 0 {
				var formulaParts []string
				for _, providerID := range col.ProviderColumnIDs {
					formulaParts = append(formulaParts, fmt.Sprintf("{{%s}}", providerID))
				}
				formula := fmt.Sprintf("COALESCE(%s)", strings.Join(formulaParts, ", "))

				runSettingsMap := map[string]any{
					"depends_on":      col.ProviderColumnIDs,
					"auto_trigger":    false,
					"run_conditions":  "",
					"trigger_columns": []string{},
				}

				derivedConfigMap := map[string]any{
					"formula":      formula,
					"run_settings": runSettingsMap,
				}
				derivedConfigBytes, _ := json.Marshal(derivedConfigMap)
				derivedConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(derivedConfigBytes)))
			}
		} else if col.IsWaterfall {
			columnName = col.ProviderName
			displayName = col.ProviderName
			actionIDVal = fmt.Sprintf("'%s'", col.ActionID)
			waterfallGroupID = fmt.Sprintf("'%s'", col.WaterfallID)

			if col.ParentColumnID != "" {
				parentColumnID = fmt.Sprintf("'%s'", col.ParentColumnID)
			}

			if wfGroup, exists := lookupIndexes.waterfallGroupByID[col.WaterfallID]; exists {
				var inputColumnIDs []string
				for _, columnID := range wfGroup.InputColumnMapping {
					inputColumnIDs = append(inputColumnIDs, columnID)
				}

				processorConfigMap := buildWaterfallProcessorConfig(
					col.Node.ColumnConfig.WaterfallTemplateID,
					wfGroup.InputColumnMapping,
					wfGroup.OutputColumnMapping,
					col.UUID,
					inputColumnIDs,
				)
				configBytes, _ := json.Marshal(processorConfigMap)
				processorConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))
			}

			if col.AccountID != "" {
				accountID = fmt.Sprintf("'%s'", col.AccountID)
			}
		} else if col.IsMultiOutputParent {
			// Multi-output parent columns should use the node's type with boolean data semantic
			columnType = col.Node.Type
			dataType = "boolean"
			dataSemanticTypeSQL = "'boolean'"

			if col.ActionID != "" {
				actionIDVal = fmt.Sprintf("'%s'", col.ActionID)
			}

			// Build mapping of output field names to child column IDs
			outputFieldToChildColumnMap := make(map[string]string)
			if childMap, exists := lookupIndexes.multiOutputChildByParent[col.UUID]; exists {
				for fieldKey, childID := range childMap {
					outputFieldToChildColumnMap[fieldKey] = childID
				}
			}

			if col.Node.Type == "datasource" {
				// Build datasource config for parent (executes action and outputs to child columns)
				datasourceConfigMap := buildMultiOutputParentDatasourceConfig(
					col.Node.ColumnConfig,
					col.UUID,
					outputFieldToChildColumnMap,
					col.Node.RunSettings,
					col.InputParamSchema,
					columnMapping,
				)
				configBytes, _ := json.Marshal(datasourceConfigMap)
				datasourceConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))
			} else {
				// Build processor config for parent (executes action and outputs to child columns)
				processorConfigMap := buildMultiOutputParentProcessorConfig(
					col.Node.ColumnConfig,
					col.UUID,
					outputFieldToChildColumnMap,
					col.Node.RunSettings,
					col.InputParamSchema,
					columnMapping,
				)
				configBytes, _ := json.Marshal(processorConfigMap)
				processorConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))
			}

			if col.AccountID != "" {
				accountID = fmt.Sprintf("'%s'", col.AccountID)
			}
		} else if col.IsMultiOutputChild {
			// Multi-output child columns are static type - they store the output values from the parent action column
			// They have ProcessorConfig with run_settings to track dependency on the parent column
			columnType = "static"
			columnName = col.ProviderName
			displayName = col.ProviderName

			// Static child columns don't have actionId or accountId
			actionIDVal = "NULL"
			accountID = "NULL"

			if col.ParentColumnID != "" {
				parentColumnID = fmt.Sprintf("'%s'", col.ParentColumnID)
			}

			// Build minimal processor config with only run_settings containing depends_on pointing to parent
			processorConfigMap := map[string]interface{}{
				"run_settings": map[string]interface{}{
					"depends_on":      []string{col.ParentColumnID},
					"trigger_columns": []interface{}{},
					"auto_trigger":    false,
					"run_conditions":  "",
				},
			}
			configBytes, _ := json.Marshal(processorConfigMap)
			processorConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))
		} else if col.IsAIColumn {
			// AI columns are always stored as a single processor column.
			aiProcessorConfigMap := buildAIProcessorConfig(
				col.PromptID,
				col.Node.ColumnConfig,
				col.Prompt,
				col.UUID,
				col.Node.RunSettings,
				columnMapping,
			)
			configBytes, _ := json.Marshal(aiProcessorConfigMap)
			processorConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))
		} else if col.Node.Type == "processor" && col.Node.ColumnConfig != nil {
			if col.ActionID != "" {
				actionIDVal = fmt.Sprintf("'%s'", col.ActionID)
			}

			processorConfigMap, err := buildProcessorConfig(
				col.Node.ColumnConfig,
				col.UUID,
				col.Node.RunSettings,
				col.InputParamSchema,
				columnMapping,
				false,
			)
			if err != nil {
				return "", err
			}
			configBytes, _ := json.Marshal(processorConfigMap)
			processorConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))

			if col.AccountID != "" {
				accountID = fmt.Sprintf("'%s'", col.AccountID)
			}
		} else if col.Node.Type == "derived" && col.Node.ColumnConfig != nil && col.Node.ColumnConfig.Formula != "" {
			convertedFormula := convertFormulaIDsToUUIDs(col.Node.ColumnConfig.Formula, columnMapping)

			derivedConfigMap := map[string]any{
				"formula": convertedFormula,
			}

			if runSettings := convertRunSettingsToUUIDs(col.Node.RunSettings, columnMapping); runSettings != nil {
				derivedConfigMap["run_settings"] = runSettings
			}

			derivedConfigBytes, _ := json.Marshal(derivedConfigMap)
			derivedConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(derivedConfigBytes)))
		} else if col.Node.Type == "datasource" && col.Node.ColumnConfig != nil {
			if col.ActionID != "" {
				actionIDVal = fmt.Sprintf("'%s'", col.ActionID)
			}

			datasourceConfigMap, err := buildProcessorConfig(
				col.Node.ColumnConfig,
				col.UUID,
				col.Node.RunSettings,
				col.InputParamSchema,
				columnMapping,
				true,
			)
			if err != nil {
				return "", err
			}
			configBytes, _ := json.Marshal(datasourceConfigMap)
			datasourceConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))

			if col.AccountID != "" {
				accountID = fmt.Sprintf("'%s'", col.AccountID)
			}
		} else if col.Node.Type == "datasource" && col.Node.RunSettings != nil {
			datasourceConfigMap := map[string]any{}

			if col.ActionID != "" {
				datasourceConfigMap["action_id"] = col.ActionID
				actionIDVal = fmt.Sprintf("'%s'", col.ActionID)
			}

			if runSettings := convertRunSettingsToUUIDs(col.Node.RunSettings, columnMapping); runSettings != nil {
				datasourceConfigMap["run_settings"] = runSettings
			}

			datasourceConfigBytes, _ := json.Marshal(datasourceConfigMap)
			datasourceConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(datasourceConfigBytes)))

			if col.AccountID != "" {
				accountID = fmt.Sprintf("'%s'", col.AccountID)
			}
		} else if col.Node.Type == "out" {
			if col.Node.ColumnConfig != nil {
				if col.ActionID != "" {
					actionIDVal = fmt.Sprintf("'%s'", col.ActionID)
				}

				outConfigMap, err := buildProcessorConfig(
					col.Node.ColumnConfig,
					col.UUID,
					col.Node.RunSettings,
					col.InputParamSchema,
					columnMapping,
					false,
				)
				if err != nil {
					return "", err
				}

				// Add webhookId for outgoing webhooks
				if col.WebhookConfigID != "" && col.Node.ColumnConfig.OutConfigWebhook != nil {
					// Remove output_mapping and action_id for outgoing webhooks (not needed)
					delete(outConfigMap, "output_mapping")
					delete(outConfigMap, "action_id")
					webhookConfigId = fmt.Sprintf("'%s'", col.WebhookConfigID)
					outConfigMap["webhookId"] = col.WebhookConfigID
					// Also add other outgoing webhook fields to the out config
					outConfigMap["type"] = "OUTGOING"
					if col.Node.ColumnConfig.OutConfigWebhook.URL != "" {
						outConfigMap["url"] = col.Node.ColumnConfig.OutConfigWebhook.URL
					}
					if col.Node.ColumnConfig.OutConfigWebhook.Method != "" {
						outConfigMap["method"] = col.Node.ColumnConfig.OutConfigWebhook.Method
					}
					outConfigMap["isActive"] = col.Node.ColumnConfig.OutConfigWebhook.IsActive
					if col.Node.ColumnConfig.OutConfigWebhook.Auth != nil {
						outConfigMap["auth"] = map[string]interface{}{
							"type": col.Node.ColumnConfig.OutConfigWebhook.Auth.Type,
						}
						if col.Node.ColumnConfig.OutConfigWebhook.Auth.HmacKeyName != "" {
							outConfigMap["auth"].(map[string]interface{})["hmac_key_name"] = col.Node.ColumnConfig.OutConfigWebhook.Auth.HmacKeyName
						}
						if col.Node.ColumnConfig.OutConfigWebhook.Auth.ApiKeyName != "" {
							outConfigMap["auth"].(map[string]interface{})["api_key_name"] = col.Node.ColumnConfig.OutConfigWebhook.Auth.ApiKeyName
						}
					}
					if col.Node.ColumnConfig.OutConfigWebhook.ValidationSchema != "" {
						var validationSchema map[string]interface{}
						if err := json.Unmarshal([]byte(col.Node.ColumnConfig.OutConfigWebhook.ValidationSchema), &validationSchema); err == nil {
							outConfigMap["validationSchema"] = validationSchema
						}
					}
					if len(col.Node.ColumnConfig.OutConfigWebhook.BodyMapping) > 0 {
						// Convert body mapping values from {{key}} to {{uuid}}
						convertedBodyMapping := make(map[string]interface{})
						for key, value := range col.Node.ColumnConfig.OutConfigWebhook.BodyMapping {
							if valueStr, ok := value.(string); ok {
								convertedBodyMapping[key] = convertFormulaIDsToUUIDs(valueStr, columnMapping)
							} else {
								convertedBodyMapping[key] = value
							}
						}
						outConfigMap["bodyMapping"] = convertedBodyMapping
					}
					if col.Node.ColumnConfig.OutConfigWebhook.BodyExample != "" {
						var examplePayload map[string]interface{}
						if err := json.Unmarshal([]byte(col.Node.ColumnConfig.OutConfigWebhook.BodyExample), &examplePayload); err == nil {
							outConfigMap["examplePayload"] = examplePayload
						}
					}
				}

				configBytes, _ := json.Marshal(outConfigMap)
				outConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))

				if col.AccountID != "" {
					accountID = fmt.Sprintf("'%s'", col.AccountID)
				}
			} else if col.Node.RunSettings != nil {
				outConfigMap := map[string]any{}

				if col.ActionID != "" {
					outConfigMap["action_id"] = col.ActionID
					actionIDVal = fmt.Sprintf("'%s'", col.ActionID)
				}

				if runSettingsMap := convertRunSettingsToUUIDs(col.Node.RunSettings, columnMapping); runSettingsMap != nil {
					outConfigMap["run_settings"] = runSettingsMap
				}

				outConfigBytes, _ := json.Marshal(outConfigMap)
				outConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(outConfigBytes)))

				if col.AccountID != "" {
					accountID = fmt.Sprintf("'%s'", col.AccountID)
				}
			}
		} else if col.Node.Type == "static" {
			if col.Node.RunSettings != nil {
				processorConfigMap := map[string]any{}

				if runSettingsMap := convertRunSettingsToUUIDs(col.Node.RunSettings, columnMapping); runSettingsMap != nil {
					processorConfigMap["run_settings"] = runSettingsMap
				}

				configBytes, _ := json.Marshal(processorConfigMap)
				processorConfig = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(configBytes)))
			}
		}

		fmt.Fprintf(&sqlBuilder, `INSERT INTO public."TableColumn" (
	"id",
	"tableInstanceId",
	"columnName",
	"displayName",
	"columnType",
	"dataType",
	"dataSemanticType",
	"columnOrder",
	"isVisible",
	"isRequired",
	"waterfallGroupId",
	"parentColumnId",
	"actionId",
	"processorConfig",
	"derivedConfig",
	"datasourceConfig",
	"outConfig",
	"webhookConfigId",
	"accountId",
	"createdAt",
	"updatedAt"
) VALUES (
	'%s',
	'%s',
	'%s',
	'%s',
	'%s',
	'%s',
	%s,
	%d,
	true,
	false,
	%s,
	%s,
	%s,
	%s,
	%s,
	%s,
	%s,
	%s,
	%s,
	'%s',
	'%s'
);

`,
			col.UUID,
			tableInstanceID,
			escapeSQL(columnName),
			escapeSQL(displayName),
			escapeSQL(columnType),
			escapeSQL(dataType),
			dataSemanticTypeSQL,
			columnMapping[col.UUID].Sequence,
			waterfallGroupID,
			parentColumnID,
			actionIDVal,
			processorConfig,
			derivedConfig,
			datasourceConfig,
			outConfig,
			webhookConfigId,
			accountID,
			now,
			now,
		)
	}

	return sqlBuilder.String(), nil
}

func generateWebhookConfigsSQL(
	expandedColumns []expandedColumn,
	columnMapping map[string]ColumnMappingEntry,
	lookupIndexes tableColumnLookupIndexes,
	tableInstanceID string,
	organizationID string,
	workspaceID string,
	userID string,
	now string,
) string {
	var webhookSQLBuilder strings.Builder
	for _, col := range expandedColumns {
		if col.Node.ColumnConfig != nil && col.Node.ColumnConfig.Type == "webhook" && col.Node.ColumnConfig.Webhook != nil {
			webhookConfig := col.Node.ColumnConfig.Webhook

			webhookType := "INCOMING"
			if col.Node.Type == "out" {
				webhookType = "OUTGOING"
			}

			// Use the same webhookConfigID that was assigned to the column in the first pass
			webhookID := col.WebhookConfigID

			authJSON := "NULL"
			if webhookConfig.Auth != nil {
				authMap := map[string]interface{}{
					"type": webhookConfig.Auth.Type,
				}
				if webhookConfig.Auth.HmacKeyName != "" {
					authMap["hmac_key_name"] = webhookConfig.Auth.HmacKeyName
				}
				if webhookConfig.Auth.ApiKeyName != "" {
					authMap["api_key_name"] = webhookConfig.Auth.ApiKeyName
				}
				authBytes, _ := json.Marshal(authMap)
				authJSON = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(authBytes)))
			}

			validationSchemaJSON := "NULL"
			if webhookConfig.ValidationSchema != "" {
				validationSchemaJSON = fmt.Sprintf("'%s'", escapeSQL(webhookConfig.ValidationSchema))
			}

			eventJSON := "NULL"
			if webhookConfig.Event != nil {
				eventMap := map[string]interface{}{
					"event_type": webhookConfig.Event.EventType,
				}
				if len(webhookConfig.Event.UpsertKey) > 0 {
					upsertKeyUUIDs := resolveColumnReferences(webhookConfig.Event.UpsertKey, columnMapping)
					eventMap["upsert_key"] = upsertKeyUUIDs
				}
				eventBytes, _ := json.Marshal(eventMap)
				eventJSON = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(eventBytes)))
			}

			bodyMappingJSON := "NULL"
			if len(webhookConfig.BodyMapping) > 0 {
				bodyMappingConverted := make(map[string]string)

				if webhookType == "INCOMING" {
					if childTemplateMap, exists := lookupIndexes.webhookChildTemplateByParent[col.UUID]; exists {
						for fieldKey, templateVal := range childTemplateMap {
							bodyMappingConverted[fieldKey] = templateVal
						}
					}
				} else {
					for key, value := range webhookConfig.BodyMapping {
						if valueStr, ok := value.(string); ok {
							bodyMappingConverted[key] = convertFormulaIDsToUUIDs(valueStr, columnMapping)
						}
					}
				}

				if len(bodyMappingConverted) > 0 {
					bodyMappingBytes, _ := json.Marshal(bodyMappingConverted)
					bodyMappingJSON = fmt.Sprintf("'%s'", escapeSQLForJSON(string(bodyMappingBytes)))
				}
			}

			examplePayloadJSON := "NULL"
			if webhookConfig.BodyExample != "" {
				examplePayloadJSON = fmt.Sprintf("'%s'", escapeSQL(webhookConfig.BodyExample))
			}

			isActive := webhookConfig.IsActive

			fmt.Fprintf(&webhookSQLBuilder, `INSERT INTO public."WebhookConfig" (
	"id",
	"tableInstanceId",
	"columnId",
	"workspaceId",
	"organizationId",
	"createdByUserId",
	"type",
	"auth",
	"validationSchema",
	"event",
	"bodyMapping",
	"examplePayload",
	"isActive",
	"createdAt",
	"updatedAt"
) VALUES (
	'%s',
	'%s',
	'%s',
	'%s',
	'%s',
	'%s',
	'%s',
	%s,
	%s,
	%s,
	%s,
	%s,
	%t,
	'%s',
	'%s'
);

`,
				webhookID,
				tableInstanceID,
				col.UUID,
				workspaceID,
				organizationID,
				userID,
				webhookType,
				authJSON,
				validationSchemaJSON,
				eventJSON,
				bodyMappingJSON,
				examplePayloadJSON,
				isActive,
				now,
				now,
			)
		}

		// Handle outgoing webhooks (out type columns with OutConfigWebhook)
		if col.Node.Type == "out" && col.Node.ColumnConfig != nil && col.Node.ColumnConfig.OutConfigWebhook != nil && col.WebhookConfigID != "" {
			webhookConfig := col.Node.ColumnConfig.OutConfigWebhook
			webhookID := col.WebhookConfigID

			authJSON := "NULL"
			if webhookConfig.Auth != nil {
				authMap := map[string]interface{}{
					"type": webhookConfig.Auth.Type,
				}
				if webhookConfig.Auth.HmacKeyName != "" {
					authMap["hmac_key_name"] = webhookConfig.Auth.HmacKeyName
				}
				if webhookConfig.Auth.ApiKeyName != "" {
					authMap["api_key_name"] = webhookConfig.Auth.ApiKeyName
				}
				authBytes, _ := json.Marshal(authMap)
				authJSON = fmt.Sprintf("'%s'::jsonb", escapeSQLForJSON(string(authBytes)))
			}

			validationSchemaJSON := "NULL"
			if webhookConfig.ValidationSchema != "" {
				validationSchemaJSON = fmt.Sprintf("'%s'", escapeSQL(webhookConfig.ValidationSchema))
			}

			// For outgoing webhooks, event is typically null
			eventJSON := "NULL"

			// Convert body mapping with column references
			bodyMappingJSON := "NULL"
			if len(webhookConfig.BodyMapping) > 0 {
				bodyMappingConverted := make(map[string]string)
				for key, value := range webhookConfig.BodyMapping {
					if valueStr, ok := value.(string); ok {
						bodyMappingConverted[key] = convertFormulaIDsToUUIDs(valueStr, columnMapping)
					}
				}

				if len(bodyMappingConverted) > 0 {
					bodyMappingBytes, _ := json.Marshal(bodyMappingConverted)
					bodyMappingJSON = fmt.Sprintf("'%s'", escapeSQLForJSON(string(bodyMappingBytes)))
				}
			}

			examplePayloadJSON := "NULL"
			if webhookConfig.BodyExample != "" {
				examplePayloadJSON = fmt.Sprintf("'%s'", escapeSQL(webhookConfig.BodyExample))
			}

			// Build URL JSON
			urlJSON := "NULL"
			if webhookConfig.URL != "" {
				urlJSON = fmt.Sprintf("'%s'", escapeSQL(webhookConfig.URL))
			}

			isActive := webhookConfig.IsActive
			webhookType := "OUTGOING"
			const defaultWebhookMethod = "POST"
			method := defaultWebhookMethod
			if validWebhookMethods[webhookConfig.Method] {
				method = webhookConfig.Method
			}

			fmt.Fprintf(&webhookSQLBuilder, `INSERT INTO public."WebhookConfig" (
	"id",
	"tableInstanceId",
	"columnId",
	"workspaceId",
	"organizationId",
	"createdByUserId",
	"type",
	"url",
	"method",
	"auth",
	"validationSchema",
	"event",
	"bodyMapping",
	"examplePayload",
	"isActive",
	"createdAt",
	"updatedAt"
) VALUES (
	'%s', -- id
	'%s', -- tableInstanceId
	'%s', -- columnId
	'%s', -- workspaceId
	'%s', -- organizationId
	'%s', -- userId
	'%s', -- type
	%s,   -- url (JSON)
	'%s', -- method
	%s,   -- auth (JSON)
	%s,   -- validationSchema (JSON)
	%s,   -- event (JSON)
	%s,   -- bodyMapping (JSON)
	%s,   -- examplePayload (JSON)
	%t,   -- isActive
	'%s', -- createdAt
	'%s'  -- updatedAt
);

`,
				webhookID,
				tableInstanceID,
				col.UUID,
				workspaceID,
				organizationID,
				userID,
				webhookType,
				urlJSON,
				method,
				authJSON,
				validationSchemaJSON,
				eventJSON,
				bodyMappingJSON,
				examplePayloadJSON,
				isActive,
				now,
				now,
			)
		}
	}

	return webhookSQLBuilder.String()
}

// resolveActionAndAccount returns the action and the account to store on its cloned column.
func (m *postgresRepositoryManager) resolveActionAndAccount(ctx context.Context, actionID string, workspaceID string, texauWorkspaceID string) (*models.ActionRegistry, string, error) {
	if actionID == "" {
		return nil, "", nil
	}

	action, err := m.GetActionByID(ctx, actionID)
	if err != nil {
		return nil, "", err
	}

	var accountID string
	if action.PackageID != nil {
		pkg, err := m.GetPackageByID(ctx, *action.PackageID)
		if err == nil && pkg.IsTexauProvided && texauWorkspaceID != "" {
			if accountID, err = m.clonedColumnAccountID(ctx, workspaceID, texauWorkspaceID, *action.PackageID); err != nil {
				return nil, "", err
			}
		}
	}

	return action, accountID, nil
}

// clonedColumnAccountID is the TexAu account for a cloned column of a TexAu-provided package, or
// "" when there is none.
func (m *postgresRepositoryManager) clonedColumnAccountID(ctx context.Context, workspaceID, texauWorkspaceID, packageID string) (string, error) {
	lookup := m.GetTexauProviderApiKey
	if workspaceID == texauWorkspaceID {
		// The system workspace itself: any key it has is its own.
		lookup = m.GetOrganizationApiKey
	}
	apiKey, err := lookup(ctx, texauWorkspaceID, packageID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && apiKey == nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get the TexAu account: %w", err)
	}
	return apiKey.ID, nil
}

// ==================== HELPER FUNCTIONS ====================

func resolveColumnReference(columnRef string, columnMapping map[string]ColumnMappingEntry) string {
	normalizedRef := normalizeID(columnRef)
	if id := exactColumnReference(columnRef, columnMapping); id != "" {
		return id
	}
	return bestColumnMatch(columnMapping, func(m ColumnMappingEntry) bool {
		return strings.HasSuffix(m.Key, "_"+normalizedRef)
	})
}

// exactColumnReference finds the column whose key is columnRef. A top-level node wins over
// an output-field column with the same key, then the earlier column, so the result does not
// depend on map order.
func exactColumnReference(columnRef string, columnMapping map[string]ColumnMappingEntry) string {
	normalizedRef := normalizeID(columnRef)
	return bestColumnMatch(columnMapping, func(m ColumnMappingEntry) bool {
		return m.Key == columnRef || m.Key == normalizedRef
	})
}

func bestColumnMatch(columnMapping map[string]ColumnMappingEntry, match func(ColumnMappingEntry) bool) string {
	best := ""
	var bestEntry ColumnMappingEntry
	for colID, m := range columnMapping {
		if !match(m) {
			continue
		}
		if best == "" || (bestEntry.child && !m.child) ||
			(bestEntry.child == m.child && (m.Sequence < bestEntry.Sequence || (m.Sequence == bestEntry.Sequence && colID < best))) {
			best, bestEntry = colID, m
		}
	}
	return best
}

func resolveColumnReferences(columnRefs []string, columnMapping map[string]ColumnMappingEntry) []string {
	var resolvedIDs []string
	for _, colRef := range columnRefs {
		if uuid := resolveColumnReference(colRef, columnMapping); uuid != "" {
			resolvedIDs = append(resolvedIDs, uuid)
		}
	}
	return resolvedIDs
}

func resolveInputMapping(inputMapping map[string]string, columnMapping map[string]ColumnMappingEntry, selectDirectFields map[string]bool) map[string]string {
	resolved := make(map[string]string)
	for key, columnRef := range inputMapping {
		// Check if this field uses direct mapping (select/dynamic_select)
		if selectDirectFields != nil && selectDirectFields[key] {
			// If a template maps a column node key to a direct/select/dynamic_select field,
			// resolve it to that column's UUID (following inputColumnID for multi-output parents).
			// Otherwise preserve the literal direct value.
			normalizedRef := normalizeID(columnRef)
			if uuid := bestColumnMatch(columnMapping, func(m ColumnMappingEntry) bool {
				return !m.child && (m.Key == columnRef || m.Key == normalizedRef)
			}); uuid != "" {
				if child := columnMapping[uuid].inputColumnID; child != "" {
					uuid = child
				}
				resolved[key] = uuid
				continue
			}
			resolved[key] = columnRef
			continue
		}

		// Resolve the column reference to a UUID. A multi-output parent holds the whole
		// response, so an input reads its main output field column instead.
		if uuid := resolveColumnReference(columnRef, columnMapping); uuid != "" {
			if child := columnMapping[uuid].inputColumnID; child != "" {
				uuid = child
			}
			resolved[key] = uuid
		}
	}
	return resolved
}

func convertRunSettingsToUUIDs(runSettings *RunSettings, columnMapping map[string]ColumnMappingEntry) map[string]any {
	if runSettings == nil {
		return nil
	}

	result := map[string]any{
		"run_conditions": translateRunConditionsColumnIDsToUUIDs(runSettings.RunConditions, columnMapping),
		"auto_trigger":   runSettings.AutoTrigger,
	}

	if len(runSettings.TriggerColumns) > 0 {
		result["trigger_columns"] = resolveColumnReferences(runSettings.TriggerColumns, columnMapping)
	} else {
		result["trigger_columns"] = []string{}
	}

	if len(runSettings.DependsOn) > 0 {
		result["depends_on"] = resolveColumnReferences(runSettings.DependsOn, columnMapping)
	} else {
		result["depends_on"] = []string{}
	}

	return result
}

// translateRunConditionsColumnIDsToUUIDs recursively walks a run_conditions structure
// and replaces every "columnId" template key with its UUID from columnMapping.
func translateRunConditionsColumnIDsToUUIDs(v interface{}, columnMapping map[string]ColumnMappingEntry) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{}, len(val))
		for k, child := range val {
			if k == "columnId" {
				if key, ok := child.(string); ok {
					if uuid := resolveColumnReference(key, columnMapping); uuid != "" {
						if inputColID := columnMapping[uuid].inputColumnID; inputColID != "" {
							uuid = inputColID
						}
						result[k] = uuid
						continue
					}
				}
			}
			result[k] = translateRunConditionsColumnIDsToUUIDs(child, columnMapping)
		}
		return result
	case []interface{}:
		result := make([]interface{}, len(val))
		for i, item := range val {
			result[i] = translateRunConditionsColumnIDsToUUIDs(item, columnMapping)
		}
		return result
	default:
		return v
	}
}

func normalizeID(id string) string {
	return strings.ToLower(strings.ReplaceAll(id, "-", "_"))
}

func convertFormulaIDsToUUIDs(formula string, columnMapping map[string]ColumnMappingEntry) string {
	re := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	result := re.ReplaceAllStringFunc(formula, func(match string) string {
		colRef := match[2 : len(match)-2]
		colRef = strings.TrimSpace(colRef)
		optional := ""
		if strings.HasSuffix(colRef, "?") {
			colRef = strings.TrimSpace(strings.TrimSuffix(colRef, "?"))
			optional = "?"
		}

		if colID := exactColumnReference(colRef, columnMapping); colID != "" {
			if child := columnMapping[colID].inputColumnID; child != "" {
				colID = child
			}
			return fmt.Sprintf("{{%s%s}}", colID, optional)
		}

		return match
	})

	return result
}

func toSQLNullableInt(val *int) string {
	if val == nil {
		return "NULL"
	}
	return fmt.Sprintf("%d", *val)
}

func normalizeDataType(dataType string) string {
	if dataType == "" {
		return "text"
	}
	switch dataType {
	case "string":
		return "text"
	case "integer", "int", "float", "decimal":
		return "number"
	case "datetime", "timestamp":
		return "date"
	case "bool":
		return "boolean"
	case "object", "array":
		return "json"
	default:
		if validDataTypes[dataType] {
			return dataType
		}
		return "text"
	}
}

func escapeSQL(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "'", "''")
	return s
}

// TODO: Need to escape properly for a potential SQL injection
func escapeSQLForJSON(s string) string {
	// Only escape single quotes for SQL string literals
	// Do NOT escape backslashes - they are part of valid JSON encoding from json.Marshal
	// (e.g., \" for quotes, \u003e for unicode sequences)
	return strings.ReplaceAll(s, "'", "''")
}

func buildProcessorConfig(
	columnConfig *ColumnConfig,
	outputColumnID string,
	runSettings *RunSettings,
	inputParamSchema string,
	columnMapping map[string]ColumnMappingEntry,
	isDatasource bool,
) (map[string]any, error) {
	config := map[string]any{
		"action_id": columnConfig.ActionID,
	}
	if columnConfig.ExpandResults != nil {
		config["expand_results"] = *columnConfig.ExpandResults
	}

	if columnConfig.Type != "" {
		config["type"] = columnConfig.Type
	}

	if resolvedRunSettings := convertRunSettingsToUUIDs(runSettings, columnMapping); resolvedRunSettings != nil {
		config["run_settings"] = resolvedRunSettings
	}

	// Identify select/dynamic_select fields that use direct mapping
	selectDirectFields := models.DirectValueInputFields(inputParamSchema)

	var inputMapping map[string]string

	if len(columnConfig.InputMapping) > 0 {
		if isDatasource {
			// Datasource input_mapping uses direct values
			inputMapping = columnConfig.InputMapping
		} else {
			inputMapping = resolveInputMapping(columnConfig.InputMapping, columnMapping, selectDirectFields)
		}
	} else if !isDatasource && inputParamSchema != "" && runSettings != nil && len(runSettings.DependsOn) > 0 {
		inputMapping = make(map[string]string)
		var inputParams []map[string]interface{}
		if err := json.Unmarshal([]byte(inputParamSchema), &inputParams); err == nil {
			for _, param := range inputParams {
				paramName, ok := param["name"].(string)
				if !ok || paramName == "" {
					continue
				}

				normalizedParamName := normalizeID(paramName)
				for _, dependsOnCol := range runSettings.DependsOn {
					if uuid := resolveColumnReference(dependsOnCol, columnMapping); uuid != "" {
						normalizedDepCol := normalizeID(dependsOnCol)
						if normalizedDepCol == normalizedParamName ||
							dependsOnCol == paramName ||
							strings.Contains(normalizedDepCol, normalizedParamName) ||
							strings.Contains(normalizedParamName, normalizedDepCol) {
							inputMapping[paramName] = uuid
							break
						}
					}
				}
			}
		}
	}

	if len(inputMapping) > 0 {
		config["input_mapping"] = inputMapping
	}

	if len(columnConfig.OutputMapping) > 0 {
		for outputField, targetColumnRef := range columnConfig.OutputMapping {
			if uuid := resolveColumnReference(targetColumnRef, columnMapping); uuid != "" {
				config["output_mapping"] = map[string]string{
					outputField: uuid,
				}
			}
			break
		}
	} else if outputColumnID != "" {
		if entry, found := columnMapping[outputColumnID]; found {
			config["output_mapping"] = map[string]string{
				entry.Key: outputColumnID,
			}
		}
	}

	// Restore http_endpoint config, converting template key references back to UUIDs
	if columnConfig.HTTPEndpoint != nil {
		ep := *columnConfig.HTTPEndpoint // shallow copy — safe; we'll replace string fields
		ep.URL = convertFormulaIDsToUUIDs(ep.URL, columnMapping)
		if len(ep.Headers) > 0 {
			resolved := make(map[string]string, len(ep.Headers))
			encKey := os.Getenv(fieldenc.EnvEncryptionKey)
			prevKey := os.Getenv(fieldenc.EnvEncryptionKeyPrevious)
			for k, v := range ep.Headers {
				if v == "" {
					resolved[k] = ""
					continue
				}
				plaintext := v
				if fieldenc.IsEncrypted(v) {
					decrypted, err := fieldenc.DecryptStrictWithKeys(v, encKey, prevKey)
					if err != nil {
						return nil, fmt.Errorf("failed to decrypt cloned http_endpoint header %q: %w", k, err)
					}
					plaintext = decrypted
				}
				val := convertFormulaIDsToUUIDs(plaintext, columnMapping)
				if val != "" {
					if encKey == "" {
						return nil, fmt.Errorf("ENCRYPTION_KEY is not configured; cannot encrypt cloned http_endpoint header %q", k)
					}
					encrypted, err := fieldenc.EncryptV1WithKey(val, encKey)
					if err != nil {
						return nil, fmt.Errorf("failed to encrypt cloned http_endpoint header %q: %w", k, err)
					}
					val = encrypted
				}
				resolved[k] = val
			}
			ep.Headers = resolved
		}
		if len(ep.Body) > 0 {
			ep.Body = json.RawMessage(convertFormulaIDsToUUIDs(string(ep.Body), columnMapping))
		}
		if len(ep.QueryParams) > 0 {
			resolved := make(map[string]string, len(ep.QueryParams))
			for k, v := range ep.QueryParams {
				resolved[k] = convertFormulaIDsToUUIDs(v, columnMapping)
			}
			ep.QueryParams = resolved
		}
		if len(ep.PathParams) > 0 {
			resolved := make(map[string]string, len(ep.PathParams))
			for k, v := range ep.PathParams {
				resolved[k] = convertFormulaIDsToUUIDs(v, columnMapping)
			}
			ep.PathParams = resolved
		}
		config["http_endpoint"] = ep
	}

	return config, nil
}

func buildAIProcessorConfig(
	promptID string,
	columnConfig *ColumnConfig,
	prompt *models.Prompt,
	outputColumnID string,
	runSettings *RunSettings,
	columnMapping map[string]ColumnMappingEntry,
) map[string]any {
	config := map[string]any{}

	// Add prompt_id at the top level (required for AI columns)
	if promptID != "" {
		config["prompt_id"] = promptID
	}

	// Replace {{name}} references in user_prompt with {{uuid}} using the column mapping
	userPrompt := convertFormulaIDsToUUIDs(prompt.UserPrompt, columnMapping)

	// AI columns are single-column only (output_format = whole).
	promptConfig := map[string]any{
		"model_id":            prompt.ModelID,
		"user_prompt":         userPrompt,
		"output_type":         prompt.OutputType,
		"temperature":         prompt.Temperature,
		"max_output_tokens":   prompt.MaxOutputTokens,
		"max_input_character": prompt.MaxInputCharacter,
		"output_format":       "whole",
	}

	if prompt.SystemPrompt != "" {
		promptConfig["system_prompt"] = prompt.SystemPrompt
	}

	config["prompt_config"] = promptConfig

	// Add run_settings if present
	if resolvedRunSettings := convertRunSettingsToUUIDs(runSettings, columnMapping); resolvedRunSettings != nil {
		config["run_settings"] = resolvedRunSettings
	}

	// Handle input_mapping - use from ColumnConfig if present, otherwise build from prompt variables
	var inputMapping map[string]string

	if columnConfig != nil && len(columnConfig.InputMapping) > 0 {
		// Use input_mapping from node's ColumnConfig (already in key format, need to convert to UUIDs)
		// AI columns don't use action schema for input mapping, so pass empty map
		inputMapping = resolveInputMapping(columnConfig.InputMapping, columnMapping, nil)
	} else {
		// Build input_mapping from prompt variables and depends_on (fallback)
		inputMapping = make(map[string]string)

		// Extract variables from user prompt
		userPromptVars := extractTemplateVariables(prompt.UserPrompt)
		if prompt.SystemPrompt != "" {
			systemPromptVars := extractTemplateVariables(prompt.SystemPrompt)
			// Merge system prompt variables
			userPromptVars = append(userPromptVars, systemPromptVars...)
		}

		// Map variables to column IDs from depends_on
		if runSettings != nil && len(runSettings.DependsOn) > 0 {
			for _, varName := range userPromptVars {
				normalizedVarName := normalizeID(varName)
				for _, dependsOnCol := range runSettings.DependsOn {
					if uuid := resolveColumnReference(dependsOnCol, columnMapping); uuid != "" {
						normalizedDepCol := normalizeID(dependsOnCol)
						if normalizedDepCol == normalizedVarName ||
							dependsOnCol == varName ||
							strings.Contains(normalizedDepCol, normalizedVarName) ||
							strings.Contains(normalizedVarName, normalizedDepCol) {
							if child := columnMapping[uuid].inputColumnID; child != "" {
								uuid = child
							}
							inputMapping[varName] = uuid
							break
						}
					}
				}
			}
		}
	}

	if len(inputMapping) > 0 {
		config["input_mapping"] = inputMapping
	}

	// Add output_mapping (single column maps to itself).
	if outputColumnID != "" {
		if entry, found := columnMapping[outputColumnID]; found {
			config["output_mapping"] = map[string]string{
				entry.Key: outputColumnID,
			}
		}
	}

	return config
}

// extractTemplateVariables extracts {{variable}} patterns from a string
func extractTemplateVariables(text string) []string {
	var variables []string
	seen := make(map[string]bool)

	// Simple regex-like extraction for {{variable}}
	for i := 0; i < len(text)-1; i++ {
		if text[i] == '{' && text[i+1] == '{' {
			// Found opening {{
			start := i + 2
			end := start
			for end < len(text)-1 {
				if text[end] == '}' && text[end+1] == '}' {
					// Found closing }}
					varName := strings.TrimSpace(text[start:end])
					if varName != "" && !seen[varName] {
						variables = append(variables, varName)
						seen[varName] = true
					}
					i = end + 1
					break
				}
				end++
			}
		}
	}

	return variables
}

func buildWaterfallProcessorConfig(
	waterfallTemplateID string,
	inputColumnMapping map[string]string,
	outputColumnMapping map[string]string,
	providerColumnUUID string,
	inputColumnIDs []string,
) map[string]any {
	config := map[string]any{
		"waterfall_template_id": waterfallTemplateID,
	}

	if len(inputColumnMapping) > 0 {
		config["input_mapping"] = inputColumnMapping
	}

	if len(outputColumnMapping) > 0 {
		outputMapping := make(map[string]string)
		for outputKey, mappedColumnID := range outputColumnMapping {
			normalizedMappedColumnID := strings.TrimSpace(mappedColumnID)
			normalizedMappedColumnID = strings.TrimPrefix(normalizedMappedColumnID, "{")
			normalizedMappedColumnID = strings.TrimSuffix(normalizedMappedColumnID, "}")

			if parsedUUID, err := uuid.Parse(normalizedMappedColumnID); err == nil {
				// Multi-output waterfall: map action output field -> dedicated static child column UUID
				outputMapping[outputKey] = parsedUUID.String()
				continue
			}
			// Legacy single-output waterfall behavior
			outputMapping[outputKey] = providerColumnUUID
		}
		config["output_mapping"] = outputMapping
	}

	if len(inputColumnIDs) > 0 {
		config["run_settings"] = map[string]any{
			"depends_on":      inputColumnIDs,
			"auto_trigger":    false,
			"run_conditions":  "",
			"trigger_columns": []string{},
		}
	}

	return config
}

func buildMultiOutputParentProcessorConfig(
	columnConfig *ColumnConfig,
	outputColumnID string,
	outputFieldToChildColumnMap map[string]string,
	runSettings *RunSettings,
	inputParamSchema string,
	columnMapping map[string]ColumnMappingEntry,
) map[string]any {
	config := map[string]any{
		"action_id": columnConfig.ActionID,
	}
	if columnConfig.ExpandResults != nil {
		config["expand_results"] = *columnConfig.ExpandResults
	}

	// Set run settings - parent should NOT depend on child columns, use node's depends_on instead
	dependsOn := []string{}
	if runSettings != nil && len(runSettings.DependsOn) > 0 {
		dependsOn = resolveColumnReferences(runSettings.DependsOn, columnMapping)
	}

	runSettingsMap := map[string]any{
		"depends_on":      dependsOn,
		"auto_trigger":    false,
		"run_conditions":  "",
		"trigger_columns": []string{},
	}

	if runSettings != nil {
		rc := runSettings.RunConditions
		if strVal, ok := rc.(string); ok && strVal == "" {
			rc = nil // normalise empty string → null
		}
		runSettingsMap["run_conditions"] = translateRunConditionsColumnIDsToUUIDs(rc, columnMapping)
		if runSettings.AutoTrigger {
			runSettingsMap["auto_trigger"] = runSettings.AutoTrigger
		}
		if len(runSettings.TriggerColumns) > 0 {
			runSettingsMap["trigger_columns"] = resolveColumnReferences(runSettings.TriggerColumns, columnMapping)
		}
	}

	config["run_settings"] = runSettingsMap

	// Handle input mapping (same as buildProcessorConfig)
	var inputMapping map[string]string

	if len(columnConfig.InputMapping) > 0 {
		// Identify select/dynamic_select fields that use direct mapping
		selectDirectFields := models.DirectValueInputFields(inputParamSchema)
		inputMapping = resolveInputMapping(columnConfig.InputMapping, columnMapping, selectDirectFields)
	} else if inputParamSchema != "" && runSettings != nil && len(runSettings.DependsOn) > 0 {
		inputMapping = make(map[string]string)
		var inputParams []map[string]interface{}
		if err := json.Unmarshal([]byte(inputParamSchema), &inputParams); err == nil {
			for _, param := range inputParams {
				paramName, ok := param["name"].(string)
				if !ok || paramName == "" {
					continue
				}

				normalizedParamName := normalizeID(paramName)
				for _, dependsOnCol := range runSettings.DependsOn {
					if uuid := resolveColumnReference(dependsOnCol, columnMapping); uuid != "" {
						normalizedDepCol := normalizeID(dependsOnCol)
						if normalizedDepCol == normalizedParamName ||
							dependsOnCol == paramName ||
							strings.Contains(normalizedDepCol, normalizedParamName) ||
							strings.Contains(normalizedParamName, normalizedDepCol) {
							inputMapping[paramName] = uuid
							break
						}
					}
				}
			}
		}
	}

	if len(inputMapping) > 0 {
		config["input_mapping"] = inputMapping
	}

	// Output mapping: Map each selected output field to its child column UUID
	// Use the outputFieldToChildColumnMap which was built from child columns
	if len(outputFieldToChildColumnMap) > 0 {
		config["output_mapping"] = outputFieldToChildColumnMap
	} else {
		// Fallback: if no child columns, set empty output mapping (shouldn't happen for multi-output)
		config["output_mapping"] = map[string]string{}
	}

	return config
}

func buildMultiOutputParentDatasourceConfig(
	columnConfig *ColumnConfig,
	outputColumnID string,
	outputFieldToChildColumnMap map[string]string,
	runSettings *RunSettings,
	inputParamSchema string,
	columnMapping map[string]ColumnMappingEntry,
) map[string]any {
	config := map[string]any{
		"action_id": columnConfig.ActionID,
	}

	// Set run settings - parent should NOT depend on child columns, use node's depends_on instead
	dependsOn := []string{}
	if runSettings != nil && len(runSettings.DependsOn) > 0 {
		dependsOn = resolveColumnReferences(runSettings.DependsOn, columnMapping)
	}

	runSettingsMap := map[string]any{
		"depends_on":      dependsOn,
		"auto_trigger":    false,
		"run_conditions":  "",
		"trigger_columns": []string{},
	}

	if runSettings != nil {
		rc := runSettings.RunConditions
		if strVal, ok := rc.(string); ok && strVal == "" {
			rc = nil // normalise empty string → null
		}
		runSettingsMap["run_conditions"] = translateRunConditionsColumnIDsToUUIDs(rc, columnMapping)
		if runSettings.AutoTrigger {
			runSettingsMap["auto_trigger"] = runSettings.AutoTrigger
		}
		if len(runSettings.TriggerColumns) > 0 {
			runSettingsMap["trigger_columns"] = resolveColumnReferences(runSettings.TriggerColumns, columnMapping)
		}
	}

	config["run_settings"] = runSettingsMap

	// Datasource input_mapping uses direct values
	if len(columnConfig.InputMapping) > 0 {
		config["input_mapping"] = columnConfig.InputMapping
	}

	// Output mapping: Map each selected output field to its child column UUID
	if len(outputFieldToChildColumnMap) > 0 {
		config["output_mapping"] = outputFieldToChildColumnMap
	} else {
		config["output_mapping"] = map[string]string{}
	}

	return config
}

func parseWaterfallAggregatedOutputFields(raw json.RawMessage) []waterfallAggregatedOutputField {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == "[]" || string(raw) == "null" {
		return nil
	}

	var rawFields []map[string]interface{}
	if err := json.Unmarshal(raw, &rawFields); err != nil {
		return nil
	}

	fields := make([]waterfallAggregatedOutputField, 0, len(rawFields))
	for _, rawField := range rawFields {
		name, _ := rawField["name"].(string)
		if name == "" {
			continue
		}

		displayName, _ := rawField["displayName"].(string)
		fieldType, _ := rawField["type"].(string)
		dataSemanticType, _ := rawField["dataSemanticType"].(string)
		if dataSemanticType == "" {
			// Backward compatibility: some payloads use snake_case
			dataSemanticType, _ = rawField["data_semantic_type"].(string)
		}

		fields = append(fields, waterfallAggregatedOutputField{
			Name:             name,
			DisplayName:      displayName,
			Type:             fieldType,
			DataSemanticType: dataSemanticType,
		})
	}

	return fields
}

func parseBodyMappingFields(bodyMapping map[string]interface{}) map[string]BodyMappingField {
	result := make(map[string]BodyMappingField)

	for key, value := range bodyMapping {
		switch v := value.(type) {
		case map[string]interface{}:
			fieldConfig := BodyMappingField{}

			if dataType, ok := v["data_type"].(string); ok {
				fieldConfig.DataType = dataType
			}
			if dataSemanticType, ok := v["data_semantic_type"].(string); ok {
				fieldConfig.DataSemanticType = dataSemanticType
			}
			if name, ok := v["name"].(string); ok {
				fieldConfig.Name = name
			}

			if fieldConfig.DataType != "" && fieldConfig.Name != "" {
				result[key] = fieldConfig
			}

		case map[interface{}]interface{}:
			fieldConfig := BodyMappingField{}

			if dataType, ok := v["data_type"].(string); ok {
				fieldConfig.DataType = dataType
			}
			if dataSemanticType, ok := v["data_semantic_type"].(string); ok {
				fieldConfig.DataSemanticType = dataSemanticType
			}
			if name, ok := v["name"].(string); ok {
				fieldConfig.Name = name
			}

			if fieldConfig.DataType != "" && fieldConfig.Name != "" {
				result[key] = fieldConfig
			}

		case string:
			continue
		}
	}

	return result
}
