package services

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pgvector/pgvector-go"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/openai"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/cache"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	formulaValidator "github.com/texauhq/texau-v3-workflows/services/backend/internal/formula/validator"
	"gorm.io/gorm"
)

// Package-level constants and variables
const (
	maxExamplesForPrompt   = 5    // Maximum examples to include in LLM prompt
	maxTokensForFormula    = 500  // Maximum tokens for formula generation
	defaultConfidenceScore = 0.70 // Confidence when no examples found
	baseConfidenceScore    = 0.85 // Base confidence with examples
	retryConfidenceScore   = 0.80 // Lower confidence after retry
)

// FormulaService handles formula generation from natural language
type FormulaService interface {
	GenerateFormula(ctx context.Context, req *requests.GenerateFormulaRequest) (*responses.GenerateFormulaResponse, error)
	FindSimilarExamples(ctx context.Context, prompt string, limit int) ([]*models.FormulaExample, error)
	ValidateFormula(ctx context.Context, formula string, columns []requests.ColumnInfo) error
}

type formulaService struct {
	db                   *gorm.DB
	repo                 data.RepositoryManager
	openai               *openai.Client
	cache                cache.CacheManager
	logger               *clients.Logger
	defaultModel         string
	secretsManagerClient secretsmanager.Client
	config               *entities.Config
	providerFactory      ai.ProviderFactory
	redis                clients.RedisClient // daily cap on platform-key calls; optional
}

// SetRedis enables the per-workspace daily cap on platform-key LLM calls.
func (s *formulaService) SetRedis(r clients.RedisClient) { s.redis = r }

type formulaGenerationContext struct {
	workspaceID   string
	cleanedPrompt string
	promptRefs    []string
	columnInfo    []requests.ColumnInfo
	columnTypes   map[string]string
	mapForReply   func(string) string
}

type formulaLLMTarget struct {
	providerName  string
	apiKey        string
	modelKey      string
	useOpenAI     bool
	localProvider ai.Provider
}

func (t *formulaLLMTarget) provider(lookup func(string) (ai.Provider, error)) (ai.Provider, error) {
	if t.localProvider != nil {
		return t.localProvider, nil
	}
	return lookup(t.providerName)
}

// NewFormulaService creates a new formula service
func NewFormulaService(
	db *gorm.DB,
	repo data.RepositoryManager,
	openaiClient *openai.Client,
	cacheManager cache.CacheManager,
	logger *clients.Logger,
	defaultModel string,
	secretsManagerClient secretsmanager.Client,
	config *entities.Config,
) FormulaService {
	if defaultModel == "" {
		defaultModel = "gpt-4o-mini"
	}
	return &formulaService{
		db:                   db,
		repo:                 repo,
		openai:               openaiClient,
		cache:                cacheManager,
		logger:               logger,
		defaultModel:         defaultModel,
		secretsManagerClient: secretsManagerClient,
		config:               config,
		providerFactory:      newCatalogAIProviderFactory(config, 60*time.Second),
	}
}

// GenerateFormula generates a formula from natural language
func (s *formulaService) GenerateFormula(ctx context.Context, req *requests.GenerateFormulaRequest) (*responses.GenerateFormulaResponse, error) {
	startTime := time.Now()

	genCtx, err := s.resolveFormulaGenerationContext(ctx, req)
	if err != nil {
		if s.logger != nil {
			s.logger.WithError(ctx, err).Error("Formula generation context resolution failed")
		}
		return nil, err
	}

	// Set defaults
	if req.Model == "" {
		req.Model = s.defaultModel
	}
	if req.Options == nil {
		req.Options = &requests.FormulaGenerationOptions{
			IncludeExplanation:  true,
			IncludeAlternatives: false,
			MaxAlternatives:     2,
			Temperature:         0.3,
		}
	}

	target, err := s.resolveFormulaLLMTarget(ctx, genCtx.workspaceID, req.Model)
	if err != nil {
		return nil, err
	}

	// Find similar examples for few-shot learning (use cleaned prompt for semantic search)
	examples, err := s.FindSimilarExamples(ctx, genCtx.cleanedPrompt, maxExamplesForPrompt)
	if err != nil {
		if s.logger != nil {
			s.logger.WithError(ctx, err).Warn("Failed to find similar examples, proceeding without them")
		}
		examples = []*models.FormulaExample{}
	}

	// Build the system prompt with converted columnInfo
	systemPrompt := s.buildSystemPrompt(examples, genCtx.columnInfo)
	userPrompt := genCtx.cleanedPrompt

	if s.logger != nil {
		s.logger.WithFields(ctx, map[string]interface{}{
			"original_prompt":   req.Prompt,
			"cleaned_prompt":    genCtx.cleanedPrompt,
			"examples_found":    len(examples),
			"provider":          target.providerName,
			"model":             target.modelKey,
			"available_columns": len(genCtx.columnInfo),
			"prompt_refs":       genCtx.promptRefs,
			"table_instance_id": req.TableInstanceID,
		}).Info("Generating formula with LLM")
	}

	content, tokensUsed, err := s.callFormulaLLM(ctx, target, systemPrompt, userPrompt, req.Options.Temperature)
	if err != nil {
		if s.logger != nil {
			s.logger.WithError(ctx, err).Error("Failed to generate formula with LLM")
		}
		return nil, fmt.Errorf("failed to generate formula: %w", err)
	}

	generatedFormula := s.cleanFormula(strings.TrimSpace(content))

	// Validate the formula using the resolved backend context.
	if err := s.validateFormulaWithMetadata(generatedFormula, genCtx.columnTypes); err != nil {
		if s.logger != nil {
			s.logger.WithError(ctx, err).Warn("Generated formula failed validation")
		}

		// Don't retry on semantic/type errors - return error directly
		// These indicate the user's prompt has invalid type comparisons
		errMsg := err.Error()
		if strings.Contains(errMsg, "Cannot compare") ||
			strings.Contains(errMsg, "type") ||
			strings.Contains(errMsg, "Type") {
			return nil, newFormulaValidationError("invalid formula: " + err.Error())
		}

		// Only retry for syntax errors (unbalanced parentheses, unknown functions, etc.)
		return s.retryWithErrorContext(ctx, req, genCtx, target, examples, systemPrompt, userPrompt, generatedFormula, err.Error())
	}

	return s.finalizeFormulaResponse(ctx, req, genCtx, target, examples, generatedFormula, tokensUsed, startTime), nil
}

// FindSimilarExamples finds similar formula examples using vector search
func (s *formulaService) FindSimilarExamples(ctx context.Context, prompt string, limit int) ([]*models.FormulaExample, error) {
	if !s.hasConfiguredOpenAIClient() || s.db == nil {
		return []*models.FormulaExample{}, nil
	}

	// Generate embedding for the prompt
	embeddings, err := s.openai.CreateEmbedding(ctx, []string{prompt})
	if err != nil {
		return nil, fmt.Errorf("failed to create embedding: %w", err)
	}

	if len(embeddings) == 0 || len(embeddings[0]) == 0 {
		return nil, fmt.Errorf("no embedding generated")
	}

	embedding := pgvector.NewVector(embeddings[0])

	// Perform vector similarity search
	var examples []*models.FormulaExample
	query := `
		SELECT *, (embedding <=> ?) as distance
		FROM "FormulaExample"
		WHERE embedding IS NOT NULL
		ORDER BY distance
		LIMIT ?
	`

	err = s.db.WithContext(ctx).
		Raw(query, embedding, limit).
		Scan(&examples).Error

	if err != nil {
		return nil, fmt.Errorf("failed to find similar examples: %w", err)
	}

	return examples, nil
}

// ValidateFormula validates formula syntax, column references, and semantic types
func (s *formulaService) ValidateFormula(ctx context.Context, formula string, columns []requests.ColumnInfo) error {
	// Basic check
	if formula == "" {
		return newFormulaValidationError("formula cannot be empty")
	}

	// Build column metadata map: columnName -> dataType
	columnMetadata := make(map[string]string)
	for _, col := range columns {
		dataType := col.Type
		if dataType == "" {
			dataType = "text" // Default to text if not specified
		}
		columnMetadata[col.Name] = dataType
	}

	return s.validateFormulaWithMetadata(formula, columnMetadata)
}

func (s *formulaService) validateFormulaWithMetadata(formula string, columnMetadata map[string]string) error {
	validator := formulaValidator.NewWithMetadata(columnMetadata)
	validationResult := validator.Validate(formula)

	// Check if validation passed
	if !validationResult.Valid {
		// Collect all error messages
		var errMsgs []string
		for _, err := range validationResult.Errors {
			errMsgs = append(errMsgs, err.Message)
		}
		return newFormulaValidationError(fmt.Sprintf("formula validation failed: %s", strings.Join(errMsgs, "; ")))
	}

	return nil
}

func (s *formulaService) resolveFormulaGenerationContext(ctx context.Context, req *requests.GenerateFormulaRequest) (*formulaGenerationContext, error) {
	if strings.TrimSpace(req.TableInstanceID) != "" {
		return s.resolveTableFormulaGenerationContext(ctx, req)
	}
	return s.resolveLogicalFormulaGenerationContext(req)
}

func (s *formulaService) resolveTableFormulaGenerationContext(ctx context.Context, req *requests.GenerateFormulaRequest) (*formulaGenerationContext, error) {
	if s.repo == nil {
		return nil, newFormulaValidationError("table lookup is unavailable")
	}

	// The workspace is required: an empty one would let GetTableByID read any workspace's table.
	workspaceID := strings.TrimSpace(req.WorkspaceID)
	if workspaceID == "" {
		return nil, newFormulaValidationError("workspace_id is required with table_instance_id")
	}
	table, err := s.repo.GetTableByID(ctx, req.TableInstanceID, workspaceID)
	if err != nil || table == nil {
		return nil, newFormulaValidationError("table not found")
	}

	uuidToName := s.buildUUIDToColumnNameMap(req.AvailableColumns)
	promptRefs := s.extractUUIDsFromPrompt(req.Prompt)

	dbColumns, err := s.validateColumnsExist(ctx, req.AvailableColumns, req.TableInstanceID)
	if err != nil {
		return nil, err
	}

	cleanedPrompt, err := s.cleanPrompt(req.Prompt, uuidToName)
	if err != nil {
		return nil, err
	}

	columnInfo := s.convertColumnsToColumnInfo(dbColumns)
	columnTypes := make(map[string]string, len(columnInfo))
	for _, col := range columnInfo {
		dataType := col.Type
		if dataType == "" {
			dataType = "text"
		}
		columnTypes[col.Name] = dataType
	}

	return &formulaGenerationContext{
		workspaceID:   workspaceID,
		cleanedPrompt: cleanedPrompt,
		promptRefs:    promptRefs,
		columnInfo:    columnInfo,
		columnTypes:   columnTypes,
		mapForReply: func(formula string) string {
			return s.replaceColumnNamesWithUUIDs(formula, req.AvailableColumns)
		},
	}, nil
}

func (s *formulaService) resolveLogicalFormulaGenerationContext(req *requests.GenerateFormulaRequest) (*formulaGenerationContext, error) {
	if len(req.AvailableColumns) == 0 {
		return nil, newFormulaValidationError("available_columns is required and cannot be empty")
	}

	displayNames := make([]string, 0, len(req.AvailableColumns))
	for displayName := range req.AvailableColumns {
		displayNames = append(displayNames, displayName)
	}
	sort.Strings(displayNames)

	columnInfo := make([]requests.ColumnInfo, 0, len(displayNames))
	columnTypes := make(map[string]string, len(displayNames))
	seenCanonicalRefs := make(map[string]string, len(displayNames))

	for _, displayName := range displayNames {
		canonicalRef := strings.TrimSpace(req.AvailableColumns[displayName])
		displayName = strings.TrimSpace(displayName)
		if displayName == "" {
			return nil, newFormulaValidationError("available_columns contains an empty display name")
		}
		if canonicalRef == "" {
			return nil, newFormulaValidationError(fmt.Sprintf("available_columns[%q] cannot be empty", displayName))
		}
		if previous, exists := seenCanonicalRefs[canonicalRef]; exists {
			return nil, newFormulaValidationError(fmt.Sprintf("duplicate canonical formula ref %q for display names %q and %q", canonicalRef, previous, displayName))
		}
		seenCanonicalRefs[canonicalRef] = displayName
		columnInfo = append(columnInfo, requests.ColumnInfo{
			Name:        canonicalRef,
			Type:        "unknown",
			Description: displayName,
		})
		columnTypes[canonicalRef] = ""
	}

	return &formulaGenerationContext{
		workspaceID:   strings.TrimSpace(req.WorkspaceID),
		cleanedPrompt: req.Prompt,
		promptRefs:    s.extractUUIDsFromPrompt(req.Prompt),
		columnInfo:    columnInfo,
		columnTypes:   columnTypes,
		mapForReply: func(formula string) string {
			return formula
		},
	}, nil
}

// ==================== NEW HELPER FUNCTIONS FOR PROMPT PROCESSING ====================

// extractUUIDsFromPrompt extracts all UUIDs from {{uuid}} patterns in prompt
func (s *formulaService) extractUUIDsFromPrompt(prompt string) []string {
	pattern := regexp.MustCompile(`\{\{([^}]+)\}\}`)
	matches := pattern.FindAllStringSubmatch(prompt, -1)

	var uuids []string
	seen := make(map[string]bool)

	for _, match := range matches {
		if len(match) > 1 {
			uuid := strings.TrimSpace(match[1])
			if !seen[uuid] {
				seen[uuid] = true
				uuids = append(uuids, uuid)
			}
		}
	}
	return uuids
}

// buildUUIDToColumnNameMap creates a reverse lookup map from available_columns
func (s *formulaService) buildUUIDToColumnNameMap(availableColumns map[string]string) map[string]string {
	result := make(map[string]string)
	for columnName, uuid := range availableColumns {
		result[uuid] = columnName
	}
	return result
}

// cleanPrompt replaces {{uuid}} with {{columnName}} using the map
func (s *formulaService) cleanPrompt(prompt string, uuidToName map[string]string) (string, error) {
	pattern := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	var missingUUIDs []string
	result := pattern.ReplaceAllStringFunc(prompt, func(match string) string {
		// Extract UUID from {{uuid}}
		inner := match[2 : len(match)-2]
		uuid := strings.TrimSpace(inner)

		if columnName, exists := uuidToName[uuid]; exists {
			return fmt.Sprintf("{{%s}}", columnName)
		}
		missingUUIDs = append(missingUUIDs, uuid)
		return match // Keep original if not found
	})

	if len(missingUUIDs) > 0 {
		return "", newFormulaValidationError(fmt.Sprintf("column UUIDs not found in available_columns: %v", missingUUIDs))
	}

	return result, nil
}

// replaceColumnNamesWithUUIDs replaces {{columnName}} with {{UUID}} in the formula
func (s *formulaService) replaceColumnNamesWithUUIDs(formula string, nameToUUID map[string]string) string {
	pattern := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	result := pattern.ReplaceAllStringFunc(formula, func(match string) string {
		// Extract column name from {{columnName}}
		inner := match[2 : len(match)-2]
		columnName := strings.TrimSpace(inner)

		if uuid, exists := nameToUUID[columnName]; exists {
			return fmt.Sprintf("{{%s}}", uuid)
		}
		return match // Keep original if not found (shouldn't happen after validation)
	})

	return result
}

// validateColumnsExist validates that all column UUIDs exist in the table and column names match
func (s *formulaService) validateColumnsExist(ctx context.Context, availableColumns map[string]string, tableInstanceID string) ([]models.TableColumn, error) {
	if len(availableColumns) == 0 {
		return nil, nil
	}

	// Extract all UUIDs from the map
	columnUUIDs := make([]string, 0, len(availableColumns))
	for _, uuid := range availableColumns {
		columnUUIDs = append(columnUUIDs, uuid)
	}

	columns, err := s.repo.GetColumnsByIDs(ctx, columnUUIDs, tableInstanceID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate columns: %w", err)
	}

	// Build map of UUID -> actual ColumnName from database
	dbColumnMap := make(map[string]string) // UUID -> ColumnName
	for _, col := range columns {
		dbColumnMap[col.ID] = col.ColumnName
	}

	// Validate: check UUIDs exist and column names match
	var missingUUIDs []string
	var mismatchedNames []string

	for providedName, uuid := range availableColumns {
		actualName, exists := dbColumnMap[uuid]
		if !exists {
			missingUUIDs = append(missingUUIDs, uuid)
		} else if actualName != providedName {
			mismatchedNames = append(mismatchedNames, fmt.Sprintf("'%s' (expected '%s' for UUID %s)", providedName, actualName, uuid))
		}
	}

	if len(missingUUIDs) > 0 {
		return nil, newFormulaValidationError(fmt.Sprintf("columns not found in table: %v", missingUUIDs))
	}

	if len(mismatchedNames) > 0 {
		return nil, newFormulaValidationError(fmt.Sprintf("column name mismatch: %v", mismatchedNames))
	}

	return columns, nil
}

// convertColumnsToColumnInfo converts database columns to ColumnInfo for internal use
func (s *formulaService) convertColumnsToColumnInfo(columns []models.TableColumn) []requests.ColumnInfo {
	result := make([]requests.ColumnInfo, len(columns))
	for i, col := range columns {
		result[i] = requests.ColumnInfo{
			Name:        col.ColumnName,
			Type:        col.DataType,
			Description: "",
		}
	}
	return result
}

// ==================== END NEW HELPER FUNCTIONS ====================

// buildSystemPrompt constructs the system prompt for the LLM
func (s *formulaService) buildSystemPrompt(examples []*models.FormulaExample, columns []requests.ColumnInfo) string {
	prompt := `You are a formula generation expert for TexAu, a GTM data enrichment platform. Your task is to convert natural language requests into precise, executable formulas.

## SUPPORTED FUNCTIONS

### String Functions
- LOWER(text) - Convert to lowercase
- UPPER(text) - Convert to uppercase  
- CONTAINS(text, search) - Returns true if text contains search string
- INCLUDES(text, search) - Alias for CONTAINS
- CONCAT(str1, str2, ...) - Join multiple strings
- SPLIT(text, delimiter, index) - Split text and get part by index (0-based)
- SUBSTRING(text, start, length) - Extract portion of text
- AFTER(text, delimiter) - Get text after delimiter
- TRIM(text) - Remove leading/trailing whitespace
- REPLACE(text, old, new) - Replace occurrences
- LEN(text) / LENGTH(text) - Get string length

### Math Functions
- MIN(a, b, ...) - Minimum value
- MAX(a, b, ...) - Maximum value
- ABS(number) - Absolute value
- ROUND(number, decimals) - Round to decimals
- FLOOR(number) - Round down
- CEIL(number) - Round up
- Arithmetic: +, -, *, /

### Logical Functions
- IF(condition, true_value, false_value) - Conditional logic
- AND(cond1, cond2, ...) - All conditions must be true
- OR(cond1, cond2, ...) - At least one condition true
- NOT(condition) - Negate condition
- Comparisons: ==, !=, <, >, <=, >=

## SYNTAX RULES

1. **Column References**: Always use {{column_name}} syntax
2. **Strings**: Use double quotes: "text", "Personal", "Enterprise"
3. **Numbers**: No quotes: 42, 3.14, 1000
4. **Booleans**: Use true/false or string comparisons
5. **Nested IFs**: IF(cond1, result1, IF(cond2, result2, default))
6. **OR/AND as operators**: {{a}} == "x" OR {{b}} == "y"

## COMMON PATTERNS

- Classification: IF(condition, "CategoryA", IF(condition2, "CategoryB", "Other"))
- Contains check: IF(CONTAINS(LOWER({{field}}), "search"), "Yes", "No")
- Range bucketing: IF({{num}} < 50, "Small", IF({{num}} < 500, "Medium", "Large"))
- Concatenation: CONCAT({{first}}, " ", {{last}})
- Null handling: IF(LEN({{field}}) > 0, {{field}}, "N/A")

`

	// Add examples if available
	if len(examples) > 0 {
		prompt += "EXAMPLES:\n"
		for i, ex := range examples {
			if i >= maxExamplesForPrompt {
				break
			}
			prompt += fmt.Sprintf("Example %d:\n", i+1)
			prompt += fmt.Sprintf("  Prompt: %s\n", ex.Prompt)
			prompt += fmt.Sprintf("  Formula: %s\n\n", ex.Formula)
		}
	}

	// Add column context if available
	if len(columns) > 0 {
		prompt += "AVAILABLE COLUMNS:\n"
		for _, col := range columns {
			desc := col.Description
			if desc == "" {
				desc = "No description"
			}
			prompt += fmt.Sprintf("- {{%s}} (type: %s) - %s\n", col.Name, col.Type, desc)
		}
		prompt += "\n"
	}

	prompt += `IMPORTANT: Return ONLY the formula, no explanation or additional text. The formula should be ready to use as-is.`

	return prompt
}

func (s *formulaService) getProviderFactory() ai.ProviderFactory {
	if s.providerFactory != nil {
		return s.providerFactory
	}
	return newCatalogAIProviderFactory(s.config, 60*time.Second)
}

func normalizeOpenRouterFormulaModel(model string) string {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return "openai/gpt-4o-mini"
	}
	if strings.Contains(trimmed, "/") {
		return trimmed
	}
	return "openai/" + trimmed
}

func (s *formulaService) hasConfiguredOpenAIClient() bool {
	return s.openai != nil && s.openai.HasAPIKey() && (s.config == nil || envAIKeyForProvider(s.config, "openai") != "")
}

// resolveFormulaLLMTarget picks the LLM and key; a target on a platform key is charged to the
// workspace's daily cap, one on its own (BYOK) key is not.
func (s *formulaService) resolveFormulaLLMTarget(ctx context.Context, workspaceID, requestedModel string) (*formulaLLMTarget, error) {
	t, system, err := s.pickFormulaLLMTarget(ctx, workspaceID, requestedModel)
	if err == nil && system {
		if qErr := chargeSystemAIKey(ctx, s.config, s.redis, workspaceID); qErr != nil {
			return nil, qErr
		}
	}
	return t, err
}

func (s *formulaService) pickFormulaLLMTarget(ctx context.Context, workspaceID, requestedModel string) (*formulaLLMTarget, bool, error) {
	model := strings.TrimSpace(requestedModel)
	if model == "" {
		model = s.defaultModel
	}
	return pickLLMTarget(ctx, s.config, s.repo, s.secretsManagerClient, s.hasConfiguredOpenAIClient(), workspaceID, model)
}

// pickLLMTarget is the AI key ladder shared by formula and prompt generation: the operator's local
// model, instance OpenAI, workspace BYOK (self-host only: hosted uses TexAu's keys), env OpenRouter,
// then system keys. The bool is true when a platform key is used (the caller must charge the
// workspace's daily cap); a workspace's own key and the operator's local model are never charged.
// model must already be defaulted. hasOpenAIClient selects the pre-built OpenAI client path.
func pickLLMTarget(
	ctx context.Context,
	cfg *entities.Config,
	repo data.RepositoryManager,
	sm secretsmanager.Client,
	hasOpenAIClient bool,
	workspaceID, model string,
) (*formulaLLMTarget, bool, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gpt-4o-mini"
	}
	// Only the instance operator can set this endpoint. Never forward a workspace key.
	if cfg != nil && cfg.LocalAIBaseURL != "" {
		client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}
		return &formulaLLMTarget{
			providerName: "local", modelKey: cfg.LocalAIModel, apiKey: cfg.LocalAIKey,
			localProvider: ai.NewOpenAIProviderWithConfig(cfg.LocalAIBaseURL, client),
		}, false, nil
	}
	envOpenAI := envAIKeyForProvider(cfg, "openai")
	envOpenRouter := envAIKeyForProvider(cfg, "openrouter")

	// Preserve direct OpenAI path when an instance OpenAI key/client is configured
	// unless a vendor-prefixed model requires OpenRouter.
	if !strings.Contains(model, "/") {
		if hasOpenAIClient {
			return &formulaLLMTarget{
				providerName: "openai",
				modelKey:     model,
				useOpenAI:    true,
			}, true, nil
		}
		if envOpenAI != "" {
			return &formulaLLMTarget{
				providerName: "openai",
				apiKey:       envOpenAI,
				modelKey:     model,
			}, true, nil
		}
	}

	// Check workspace BYOK credentials before instance-level OpenRouter env/system keys.
	// OpenAI can only serve bare model names or "openai/..." ones; other vendor-prefixed
	// models (e.g. anthropic/claude-3.5-sonnet) must go through OpenRouter.
	openAICompatible := !strings.Contains(model, "/") || strings.HasPrefix(model, "openai/")
	byokOrder := []string{"openai", "openrouter"}
	if strings.Contains(model, "/") {
		byokOrder = []string{"openrouter", "openai"}
	}
	for _, providerName := range byokOrder {
		if providerName == "openai" && !openAICompatible {
			continue
		}
		if byokKey := resolveWorkspaceBYOKAIKey(ctx, cfg, repo, sm, workspaceID, providerName); byokKey != "" {
			if providerName == "openrouter" {
				return &formulaLLMTarget{
					providerName: "openrouter",
					apiKey:       byokKey,
					modelKey:     normalizeOpenRouterFormulaModel(model),
				}, false, nil
			}
			return &formulaLLMTarget{
				providerName: "openai",
				apiKey:       byokKey,
				modelKey:     strings.TrimPrefix(model, "openai/"),
			}, false, nil
		}
	}

	if envOpenRouter != "" {
		return &formulaLLMTarget{
			providerName: "openrouter",
			apiKey:       envOpenRouter,
			modelKey:     normalizeOpenRouterFormulaModel(model),
		}, true, nil
	}

	if sysOpenAI := resolveSystemAIKey(ctx, sm, cfg, "openai"); sysOpenAI != "" && openAICompatible {
		return &formulaLLMTarget{
			providerName: "openai",
			apiKey:       sysOpenAI,
			modelKey:     strings.TrimPrefix(model, "openai/"),
		}, true, nil
	}
	if sysOpenRouter := resolveSystemAIKey(ctx, sm, cfg, "openrouter"); sysOpenRouter != "" {
		return &formulaLLMTarget{
			providerName: "openrouter",
			apiKey:       sysOpenRouter,
			modelKey:     normalizeOpenRouterFormulaModel(model),
		}, true, nil
	}

	if onlyPlatformAIKeys(cfg) {
		return nil, false, errTexauAIKeyMissing()
	}
	if !openAICompatible {
		return nil, false, backendErrors.NewValidationError(fmt.Sprintf("Model %q requires an OpenRouter key. Add an OpenRouter key in Settings -> Integrations or pick an OpenAI model.", model), nil)
	}
	return nil, false, backendErrors.NewValidationError("No AI provider key configured. Add an OpenRouter or OpenAI key in Settings -> Integrations.", nil)
}

func (s *formulaService) callFormulaLLM(ctx context.Context, target *formulaLLMTarget, systemPrompt, userPrompt string, temperature float64) (string, int, error) {
	if target.useOpenAI && s.hasConfiguredOpenAIClient() {
		chatResp, err := s.openai.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
			Model: target.modelKey,
			Messages: []openai.ChatMessage{
				{Role: "system", Content: systemPrompt},
				{Role: "user", Content: userPrompt},
			},
			Temperature: temperature,
			MaxTokens:   maxTokensForFormula,
		})
		if err != nil {
			return "", 0, err
		}
		if len(chatResp.Choices) == 0 {
			return "", 0, fmt.Errorf("no formula generated by LLM")
		}
		return chatResp.Choices[0].Message.Content, chatResp.Usage.TotalTokens, nil
	}

	provider, err := target.provider(s.getProviderFactory().GetProvider)
	if err != nil {
		return "", 0, err
	}

	resp, err := provider.Call(ctx, &ai.ProviderRequest{
		SystemPrompt:    systemPrompt,
		UserPrompt:      userPrompt,
		Temperature:     temperature,
		MaxOutputTokens: maxTokensForFormula,
		OutputType:      "text",
		APIKey:          target.apiKey,
		ModelKey:        target.modelKey,
	})
	if err != nil {
		return "", 0, err
	}
	return resp.Content, resp.TokensUsed, nil
}

func (s *formulaService) finalizeFormulaResponse(
	ctx context.Context,
	req *requests.GenerateFormulaRequest,
	genCtx *formulaGenerationContext,
	target *formulaLLMTarget,
	examples []*models.FormulaExample,
	validatedFormula string,
	tokensUsed int,
	startTime time.Time,
) *responses.GenerateFormulaResponse {
	mappedFormula := genCtx.mapForReply(validatedFormula)
	usedColumns := s.extractUsedColumns(mappedFormula)

	explanation := ""
	if req.Options == nil || req.Options.IncludeExplanation {
		// Explain against human-readable column names before UUID replacement.
		explanation = s.generateExplanation(validatedFormula, genCtx.columnInfo)
	}
	suggestedPrompts := s.generateSuggestedPrompts(genCtx.columnInfo, examples)

	if s.logger != nil {
		internalResult := &responses.FormulaGenerationResult{
			Formula:          mappedFormula,
			Explanation:      explanation,
			Confidence:       s.calculateConfidence(mappedFormula, examples),
			UsedColumns:      usedColumns,
			SuggestedPrompts: suggestedPrompts,
			Metadata: responses.FormulaMetadata{
				Model:             target.modelKey,
				TokensUsed:        tokensUsed,
				LatencyMs:         time.Since(startTime).Milliseconds(),
				ExamplesRetrieved: len(examples),
				ValidationPassed:  true,
			},
		}
		s.logger.WithFields(ctx, map[string]interface{}{
			"formula":     mappedFormula,
			"latency_ms":  internalResult.Metadata.LatencyMs,
			"tokens_used": internalResult.Metadata.TokensUsed,
			"confidence":  internalResult.Confidence,
			"explanation": internalResult.Explanation,
		}).Info("Formula generated successfully")
	}

	return &responses.GenerateFormulaResponse{
		Formula:          mappedFormula,
		Explanation:      explanation,
		SuggestedPrompts: suggestedPrompts,
	}
}

// retryWithErrorContext retries formula generation with validation error context
func (s *formulaService) retryWithErrorContext(
	ctx context.Context,
	req *requests.GenerateFormulaRequest,
	genCtx *formulaGenerationContext,
	target *formulaLLMTarget,
	examples []*models.FormulaExample,
	systemPrompt, userPrompt, failedFormula, validationError string,
) (*responses.GenerateFormulaResponse, error) {
	retryStart := time.Now()
	if s.logger != nil {
		s.logger.WithFields(ctx, map[string]interface{}{
			"failed_formula":   failedFormula,
			"validation_error": validationError,
		}).Info("Retrying formula generation with error context")
	}

	retryUserPrompt := fmt.Sprintf(`%s

The previous attempt generated this formula:
%s

But it failed validation with this error:
%s

Please generate a corrected formula.`, userPrompt, failedFormula, validationError)

	content, tokensUsed, err := s.callFormulaLLM(ctx, target, systemPrompt, retryUserPrompt, 0.1)
	if err != nil {
		return nil, fmt.Errorf("retry failed: %w", err)
	}

	correctedFormula := s.cleanFormula(strings.TrimSpace(content))
	if correctedFormula == "" {
		return nil, fmt.Errorf("no formula generated on retry")
	}

	if err := s.validateFormulaWithMetadata(correctedFormula, genCtx.columnTypes); err != nil {
		return nil, newFormulaValidationError("corrected formula still invalid: " + err.Error())
	}

	return s.finalizeFormulaResponse(ctx, req, genCtx, target, examples, correctedFormula, tokensUsed, retryStart), nil
}

func newFormulaValidationError(message string) error {
	return backendErrors.NewValidationError(message, nil)
}

// extractUsedColumns extracts column names from formula
func (s *formulaService) extractUsedColumns(formula string) []string {
	pattern := regexp.MustCompile(`\{\{([^}]+)\}\}`)
	matches := pattern.FindAllStringSubmatch(formula, -1)

	seen := make(map[string]bool)
	var columns []string

	for _, match := range matches {
		if len(match) > 1 {
			colName := strings.TrimSpace(match[1])
			if !seen[colName] {
				seen[colName] = true
				columns = append(columns, colName)
			}
		}
	}

	return columns
}

// cleanFormula removes markdown code blocks and extra whitespace
func (s *formulaService) cleanFormula(formula string) string {
	// Remove markdown code blocks
	formula = regexp.MustCompile("```[a-z]*\n?").ReplaceAllString(formula, "")
	formula = strings.ReplaceAll(formula, "```", "")

	// Trim whitespace
	formula = strings.TrimSpace(formula)

	return formula
}

// calculateConfidence scores formula length in bytes and the number of examples.
func (s *formulaService) calculateConfidence(formula string, examples []*models.FormulaExample) float64 {
	if len(examples) == 0 {
		return defaultConfidenceScore
	}

	confidence := baseConfidenceScore

	if len(formula) > 200 {
		confidence -= 0.05
	}

	if len(examples) >= 3 {
		confidence += 0.05
	}

	return confidence
}

// generateExplanation generates a human-readable explanation
func (s *formulaService) generateExplanation(formula string, columns []requests.ColumnInfo) string {
	usedCols := s.extractUsedColumns(formula)

	if strings.Contains(formula, "IF(") && len(usedCols) > 0 {
		return fmt.Sprintf("This formula uses conditional logic and references column(s): %s.", strings.Join(usedCols, ", "))
	}
	if strings.Contains(formula, "IF(") {
		return "This formula uses conditional logic to evaluate the result."
	}
	if len(usedCols) > 0 {
		return fmt.Sprintf("This formula operates on column(s): %s.", strings.Join(usedCols, ", "))
	}
	return "Evaluates the generated formula expression."
}

// generateSuggestedPrompts generates 3 suggested prompts based on available columns and similar examples
func (s *formulaService) generateSuggestedPrompts(columns []requests.ColumnInfo, examples []*models.FormulaExample) []string {
	suggestions := []string{}

	if len(columns) == 0 {
		// Return generic GTM-focused suggestions if no columns provided
		return []string{
			"Classify {{value}} as 'High Priority' if it meets my criteria, otherwise 'Low Priority'",
			"If {{field}} contains 'gmail' or 'yahoo', return 'Personal Email', else 'Work Email'",
			"Calculate a score by combining multiple fields with different weights",
		}
	}

	// Strategy 1: Use similar examples if available (personalized from vector search)
	if len(examples) > 0 {
		for i, ex := range examples {
			if i >= 3 {
				break
			}
			suggestions = append(suggestions, ex.Prompt)
		}
		return suggestions
	}

	// Strategy 2: Generate contextual suggestions based on column names and types
	// Precompute lowercase column names to avoid repeated allocations
	type columnWithLower struct {
		name      string
		lowerName string
		colType   string
	}

	var stringCols, numberCols []columnWithLower
	for _, col := range columns {
		cwl := columnWithLower{
			name:      col.Name,
			lowerName: strings.ToLower(col.Name),
			colType:   col.Type,
		}
		switch strings.ToLower(col.Type) {
		case "string", "text":
			stringCols = append(stringCols, cwl)
		case "number", "integer", "float", "decimal":
			numberCols = append(numberCols, cwl)
		}
	}

	// Generate smart suggestions based on column patterns

	// Email-related suggestions
	for _, col := range stringCols {
		if strings.Contains(col.lowerName, "email") {
			suggestions = append(suggestions,
				fmt.Sprintf("If {{%s}} contains 'gmail', 'yahoo', or 'hotmail', classify as 'Personal', otherwise 'Work'", col.name))
			break
		}
	}

	// Job title / seniority suggestions
	for _, col := range stringCols {
		if strings.Contains(col.lowerName, "title") || strings.Contains(col.lowerName, "role") || strings.Contains(col.lowerName, "position") {
			if len(suggestions) < 3 {
				suggestions = append(suggestions,
					fmt.Sprintf("If {{%s}} contains 'VP', 'Director', or 'Chief', return 'Decision Maker', else 'Individual Contributor'", col.name))
			}
			break
		}
	}

	// Name-related suggestions
	var firstName, lastName string
	for _, col := range stringCols {
		if strings.Contains(col.lowerName, "first") && strings.Contains(col.lowerName, "name") {
			firstName = col.name
		}
		if strings.Contains(col.lowerName, "last") && strings.Contains(col.lowerName, "name") {
			lastName = col.name
		}
	}
	if firstName != "" && lastName != "" && len(suggestions) < 3 {
		suggestions = append(suggestions,
			fmt.Sprintf("Combine {{%s}} and {{%s}} into a full name with proper formatting", firstName, lastName))
	}

	// Employee count / company size suggestions
	for _, col := range numberCols {
		if strings.Contains(col.lowerName, "employee") || strings.Contains(col.lowerName, "size") || strings.Contains(col.lowerName, "headcount") {
			if len(suggestions) < 3 {
				suggestions = append(suggestions,
					fmt.Sprintf("Classify {{%s}} into 'SMB' (under 50), 'Mid-Market' (50-500), or 'Enterprise' (500+)", col.name))
			}
			break
		}
	}

	// Revenue / amount suggestions
	for _, col := range numberCols {
		if strings.Contains(col.lowerName, "revenue") || strings.Contains(col.lowerName, "amount") || strings.Contains(col.lowerName, "value") || strings.Contains(col.lowerName, "price") {
			if len(suggestions) < 3 {
				suggestions = append(suggestions,
					fmt.Sprintf("Calculate a tier based on {{%s}}: 'Starter' (under $10K), 'Growth' ($10K-$100K), 'Enterprise' ($100K+)", col.name))
			}
			break
		}
	}

	// Score / engagement suggestions
	for _, col := range numberCols {
		if strings.Contains(col.lowerName, "score") || strings.Contains(col.lowerName, "rating") || strings.Contains(col.lowerName, "engagement") {
			if len(suggestions) < 3 {
				suggestions = append(suggestions,
					fmt.Sprintf("If {{%s}} is above 80, return 'Hot Lead', if above 50 return 'Warm Lead', otherwise 'Cold Lead'", col.name))
			}
			break
		}
	}

	// Domain / company suggestions
	for _, col := range stringCols {
		if strings.Contains(col.lowerName, "domain") || strings.Contains(col.lowerName, "website") || strings.Contains(col.lowerName, "url") {
			if len(suggestions) < 3 {
				suggestions = append(suggestions,
					fmt.Sprintf("Extract the company name from {{%s}} by removing common TLDs like .com, .io, .co", col.name))
			}
			break
		}
	}

	// Industry suggestions
	for _, col := range stringCols {
		if strings.Contains(col.lowerName, "industry") || strings.Contains(col.lowerName, "sector") || strings.Contains(col.lowerName, "vertical") {
			if len(suggestions) < 3 {
				suggestions = append(suggestions,
					fmt.Sprintf("If {{%s}} is 'Technology', 'SaaS', or 'Software', mark as 'Target ICP', otherwise 'Non-Target'", col.name))
			}
			break
		}
	}

	// Generic fallbacks with full sentences if we still need more
	if len(suggestions) < 3 && len(stringCols) > 0 {
		suggestions = append(suggestions,
			fmt.Sprintf("Check if {{%s}} contains a specific keyword and return 'Match' or 'No Match'", stringCols[0].name))
	}

	if len(suggestions) < 3 && len(numberCols) > 0 {
		suggestions = append(suggestions,
			fmt.Sprintf("Create ranges for {{%s}}: 'Low' (under 25), 'Medium' (25-75), 'High' (above 75)", numberCols[0].name))
	}

	if len(suggestions) < 3 && len(columns) >= 2 {
		suggestions = append(suggestions,
			fmt.Sprintf("Combine {{%s}} and {{%s}} with a separator to create a unique identifier", columns[0].Name, columns[1].Name))
	}

	// Final fallback
	if len(suggestions) < 3 && len(columns) > 0 {
		suggestions = append(suggestions,
			fmt.Sprintf("If {{%s}} is empty, return 'Unknown', otherwise return the original value", columns[0].Name))
	}

	return suggestions
}
