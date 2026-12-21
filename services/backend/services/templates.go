package services

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jaswdr/faker"
	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/generator"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"golang.org/x/sync/errgroup"
	"gopkg.in/yaml.v3"
)

// GetTemplates retrieves all templates with filtering and pagination
func (s *service) GetTemplates(ctx context.Context, userID string, req *requests.GetTemplatesRequest) (*responses.GetTemplatesResponse, error) {
	// Handle isFavorite filter
	var favoriteIDs []string
	if req.IsFavorite != nil && *req.IsFavorite {
		// For favorite filtering, workspaceId from header is ONLY used for fetching favorites
		// It does NOT affect which templates are returned (public vs workspace)
		workspaceID := req.WorkspaceID
		if workspaceID == "" {
			if wsID := ctx.Value(contextkeys.WorkspaceID); wsID != nil {
				workspaceID = wsID.(string)
			}
		}
		// Require workspaceId for fetching favorites (from header or query param)
		if workspaceID == "" {
			return nil, fmt.Errorf("workspaceId is required when filtering by favorites")
		}
		// Get favorite template IDs
		var err error
		favoriteIDs, err = s.repo.GetFavoriteItemIDs(ctx, userID, workspaceID, models.FavoriteItemTypeTableTemplate)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get favorite template IDs")
			return nil, fmt.Errorf("failed to get favorite templates: %w", err)
		}
		if len(favoriteIDs) == 0 {
			// No favorites, return empty response
			return &responses.GetTemplatesResponse{
				Data: []responses.TemplateResponse{},
				Pagination: responses.PaginationMeta{
					Total:      0,
					Page:       req.Page,
					Limit:      req.Limit,
					TotalPages: 0,
				},
			}, nil
		}
	}

	// Build filters
	filters := make(map[string]interface{})
	if req.Search != "" {
		filters["search"] = req.Search
	}
	if len(req.Tags) > 0 {
		filters["tags"] = req.Tags
	}
	if req.Category != "" {
		filters["category"] = req.Category
	}
	if req.OrganizationID != "" {
		filters["organizationId"] = req.OrganizationID
	}
	if req.WorkspaceID != "" {
		filters["workspaceId"] = req.WorkspaceID
	}
	// If workspaceId is not set AND not filtering by favorites, isPublic should always be true
	// If workspaceId is set OR filtering by favorites, completely remove isPublic from filters
	// When filtering by favorites, we let the favoriteIds determine what to return (both public + workspace)
	if req.WorkspaceID == "" && (req.IsFavorite == nil || !*req.IsFavorite) {
		// When workspaceId is not set and not filtering by favorites, always set isPublic to true
		filters["isPublic"] = true
	}
	// When workspaceId is set or filtering by favorites, isPublic is not added to filters (removed from query)
	if req.IsSystemTemplate != nil {
		filters["isSystemTemplate"] = *req.IsSystemTemplate
	}
	if req.IsFeatured != nil {
		filters["isFeatured"] = *req.IsFeatured
	}
	if req.IsActive != nil {
		filters["isActive"] = *req.IsActive
	}
	if req.GetDefault != nil {
		filters["getDefault"] = *req.GetDefault
	}
	if req.Role != "" {
		filters["role"] = req.Role
	}
	if len(req.Goal) > 0 {
		filters["goal"] = req.Goal
	}
	filters["isDeleted"] = false

	// Add favorite IDs to filters (after filters map is created)
	if len(favoriteIDs) > 0 {
		filters["favoriteIds"] = favoriteIDs
	}

	// Validate sortBy field
	validSortFields := map[string]bool{
		"popular":   true,
		"name":      true,
		"createdAt": true,
		"usedCount": true,
	}
	if !validSortFields[req.SortBy] {
		req.SortBy = "createdAt"
	}

	// Validate sortOrder
	req.SortOrder = strings.ToLower(req.SortOrder)
	if req.SortOrder != "asc" && req.SortOrder != "desc" {
		req.SortOrder = "desc"
	}

	// Calculate skip from page
	skip := (req.Page - 1) * req.Limit

	// Determine which fields to select based on minimal flag
	var selectFields []string
	if req.Minimal {
		// Include visibility fields when filtering favorites without workspaceId so tenant filtering works
		if req.IsFavorite != nil && *req.IsFavorite && req.WorkspaceID == "" {
			selectFields = []string{"id", "templateName", "isPublic", "isSystemTemplate", "workspaceId"}
		} else {
			// Only fetch id and templateName for minimal responses
			selectFields = []string{"id", "templateName"}
		}
	}
	// If selectFields is empty, all fields will be fetched (default behavior)

	templates, total, err := s.repo.GetTemplates(ctx, filters, req.Limit, skip, req.SortBy, req.SortOrder, selectFields...)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get templates")
		return nil, fmt.Errorf("failed to get templates: %w", err)
	}

	// Enforce tenant visibility when filtering by favorites without an explicit workspaceId filter
	if req.IsFavorite != nil && *req.IsFavorite && req.WorkspaceID == "" {
		ctxWorkspaceID, _ := ctx.Value(contextkeys.WorkspaceID).(string)
		visibleTemplates := make([]models.TableTemplate, 0, len(templates))
		filteredOut := 0
		for _, tmpl := range templates {
			if isTemplateVisibleToWorkspace(&tmpl, ctxWorkspaceID) {
				visibleTemplates = append(visibleTemplates, tmpl)
			} else {
				filteredOut++
			}
		}
		templates = visibleTemplates
		if filteredOut > 0 {
			total -= filteredOut
			if total < len(templates) {
				total = len(templates)
			}
		}
	}

	// Convert to response format
	templateResponses := make([]responses.TemplateResponse, len(templates))
	for i, tmpl := range templates {
		templateResponses[i] = *responses.ToTemplateResponse(&tmpl)
	}

	// Populate isFavorite field if workspaceID is provided
	// Get workspace ID from request or context (from header)
	workspaceID := req.WorkspaceID
	if workspaceID == "" {
		if wsID := ctx.Value(contextkeys.WorkspaceID); wsID != nil {
			workspaceID = wsID.(string)
		}
	}
	if workspaceID != "" && userID != "" {
		templateIDs := make([]string, len(templates))
		for i, tmpl := range templates {
			templateIDs[i] = tmpl.ID
		}
		favoriteMap, err := s.repo.GetFavoritesByItemIDs(ctx, userID, workspaceID, models.FavoriteItemTypeTableTemplate, templateIDs)
		if err == nil {
			for i := range templateResponses {
				templateResponses[i].IsFavorite = favoriteMap[templateResponses[i].ID]
			}
		}
	}

	// Calculate total pages
	totalPages := total / req.Limit
	if total%req.Limit > 0 {
		totalPages++
	}

	return &responses.GetTemplatesResponse{
		Data: templateResponses,
		Pagination: responses.PaginationMeta{
			Total:      total,
			Page:       req.Page,
			Limit:      req.Limit,
			TotalPages: totalPages,
		},
	}, nil
}

// isTemplateVisibleToWorkspace reports whether a template may be read from workspaceID.
// Public and system templates are shared catalogue entries; every other template belongs
// to the workspace that created it.
func isTemplateVisibleToWorkspace(template *models.TableTemplate, workspaceID string) bool {
	if template.IsPublic || template.IsSystemTemplate {
		return true
	}
	return template.WorkspaceID != nil && *template.WorkspaceID == workspaceID
}

// GetTemplateByID retrieves a single template by ID
func (s *service) GetTemplateByID(ctx context.Context, userID string, workspaceID string, templateID string) (*responses.TemplateResponse, error) {
	template, err := s.repo.GetTemplateByID(ctx, templateID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get template by ID")
		return nil, fmt.Errorf("failed to get template: %w", err)
	}

	// An empty workspaceID means the caller is not workspace-scoped (admin routes)
	if workspaceID != "" && !isTemplateVisibleToWorkspace(template, workspaceID) {
		return nil, backenderr.NewNotFoundError("template not found")
	}

	response := responses.ToTemplateResponse(template)

	// Populate isFavorite field if workspaceID and userID are provided
	if workspaceID != "" && userID != "" {
		isFavorite, err := s.repo.CheckIsFavorite(ctx, userID, workspaceID, models.FavoriteItemTypeTableTemplate, templateID)
		if err == nil {
			response.IsFavorite = isFavorite
		}
	}

	return response, nil
}

// validateTemplateMetadataInput validates input values for template metadata updates
func (s *service) validateTemplateMetadataInput(req *requests.UpdateTemplateMetadataRequest) error {
	// Validate TemplateName
	if req.TemplateName != nil {
		trimmed := strings.TrimSpace(*req.TemplateName)
		if trimmed == "" {
			return fmt.Errorf("templateName cannot be empty")
		}
		if len(trimmed) > 255 {
			return fmt.Errorf("templateName cannot exceed 255 characters")
		}
	}

	// Validate Description
	if req.Description != nil {
		trimmed := strings.TrimSpace(*req.Description)
		if trimmed == "" {
			return fmt.Errorf("description cannot be empty")
		}
		if len(trimmed) > 10000 {
			return fmt.Errorf("description cannot exceed 10000 characters")
		}
	}

	// Validate Category
	if req.Category != nil {
		trimmed := strings.TrimSpace(*req.Category)
		if trimmed == "" {
			return fmt.Errorf("category cannot be empty")
		}
		if len(trimmed) > 100 {
			return fmt.Errorf("category cannot exceed 100 characters")
		}
	}

	// Validate Tags
	if req.Tags != nil {
		for i, tag := range req.Tags {
			trimmed := strings.TrimSpace(tag)
			if trimmed == "" {
				return fmt.Errorf("tags[%d] cannot be empty", i)
			}
		}
	}

	// Validate UseCase
	if req.UseCase != nil {
		trimmed := strings.TrimSpace(*req.UseCase)
		if trimmed == "" {
			return fmt.Errorf("useCase cannot be empty")
		}
		if len(trimmed) > 10000 {
			return fmt.Errorf("useCase cannot exceed 10000 characters")
		}
	}

	// Validate TargetPersona sub-fields
	if req.TargetPersona != nil {
		if req.TargetPersona.Goals != nil {
			trimmed := strings.TrimSpace(*req.TargetPersona.Goals)
			if trimmed == "" {
				return fmt.Errorf("targetPersona.goals cannot be empty")
			}
		}
		if req.TargetPersona.Industry != nil {
			trimmed := strings.TrimSpace(*req.TargetPersona.Industry)
			if trimmed == "" {
				return fmt.Errorf("targetPersona.industry cannot be empty")
			}
		}
		for i, role := range req.TargetPersona.Roles {
			trimmed := strings.TrimSpace(role)
			if trimmed == "" {
				return fmt.Errorf("targetPersona.roles[%d] cannot be empty", i)
			}
		}
	}

	// Validate PreviewImageURL
	if req.PreviewImageURL != nil {
		trimmed := strings.TrimSpace(*req.PreviewImageURL)
		if trimmed == "" {
			return fmt.Errorf("previewImageUrl cannot be empty")
		}
		if len(trimmed) > 500 {
			return fmt.Errorf("previewImageUrl cannot exceed 500 characters")
		}
		if err := validateURL(trimmed); err != nil {
			return fmt.Errorf("previewImageUrl is invalid: %w", err)
		}
	}

	// Validate VideoDemoURL
	if req.VideoDemoURL != nil {
		trimmed := strings.TrimSpace(*req.VideoDemoURL)
		if trimmed == "" {
			return fmt.Errorf("videoDemoUrl cannot be empty")
		}
		if len(trimmed) > 500 {
			return fmt.Errorf("videoDemoUrl cannot exceed 500 characters")
		}
		if err := validateURL(trimmed); err != nil {
			return fmt.Errorf("videoDemoUrl is invalid: %w", err)
		}
	}

	// Validate CreditCostEstimate
	if req.CreditCostEstimate != nil {
		if *req.CreditCostEstimate < 0 {
			return fmt.Errorf("creditCostEstimate must be non-negative")
		}
		if *req.CreditCostEstimate > 10_000_000 {
			return fmt.Errorf("creditCostEstimate cannot exceed 10000000")
		}
	}

	// Validate Steps
	if len(req.Steps) > 0 {
		for i, step := range req.Steps {
			trimmed := strings.TrimSpace(step)
			if trimmed == "" {
				return fmt.Errorf("steps[%d] cannot be empty", i)
			}
		}
	}

	// Validate Integrations
	if len(req.Integrations) > 0 {
		for i, integration := range req.Integrations {
			trimmed := strings.TrimSpace(integration)
			if trimmed == "" {
				return fmt.Errorf("integrations[%d] cannot be empty", i)
			}
		}
	}

	return nil
}

// validateURL validates that a string is a valid HTTP/HTTPS URL
func validateURL(urlStr string) error {
	if urlStr == "" {
		return fmt.Errorf("URL cannot be empty")
	}

	// Trim whitespace
	urlStr = strings.TrimSpace(urlStr)

	// Minimum length check
	if len(urlStr) < 4 {
		return fmt.Errorf("URL is too short")
	}

	// Check for dangerous schemes
	lowerURL := strings.ToLower(urlStr)
	dangerousSchemes := []string{
		"javascript:", "data:", "vbscript:", "file:", "ftp://",
		"mailto:", "about:", "blob:", "tel:", "ssh://", "git://",
	}
	for _, scheme := range dangerousSchemes {
		if strings.HasPrefix(lowerURL, scheme) {
			return fmt.Errorf("URL contains dangerous scheme: %s", scheme)
		}
	}

	// Check for invalid characters
	invalidChars := []string{"<", ">", "{", "}", "|", "\\", "^", "`", "[", "]"}
	for _, char := range invalidChars {
		if strings.Contains(urlStr, char) {
			return fmt.Errorf("URL contains invalid character: %s", char)
		}
	}

	// Add protocol if missing to make URL parsing work
	urlToParse := urlStr
	if !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") {
		// Check if it looks like a domain before adding protocol
		if !strings.Contains(urlStr, ".") {
			return fmt.Errorf("URL must be a valid HTTP or HTTPS URL")
		}
		urlToParse = "https://" + urlStr
	}

	// Validate scheme is only http or https
	if strings.Contains(urlStr, "://") && !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") {
		return fmt.Errorf("URL must use HTTP or HTTPS scheme")
	}

	// Parse URL
	parsedURL, err := url.Parse(urlToParse)
	if err != nil {
		return fmt.Errorf("invalid URL format: %w", err)
	}

	// Must have a hostname
	if parsedURL.Hostname() == "" {
		return fmt.Errorf("URL must have a valid hostname")
	}

	// Check for non-ASCII characters in hostname
	for _, r := range parsedURL.Hostname() {
		if r > 127 {
			return fmt.Errorf("URL hostname contains invalid characters")
		}
	}

	return nil
}

// UpdateTemplateMetadata updates template metadata fields for system templates
func (s *service) UpdateTemplateMetadata(ctx context.Context, userID string, templateID string, req *requests.UpdateTemplateMetadataRequest) (*responses.TemplateResponse, error) {
	// Step 1: Get existing template
	template, err := s.repo.GetTemplateByID(ctx, templateID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get template for update")
		return nil, fmt.Errorf("failed to get template: %w", err)
	}

	// Step 2.5: Validate input values
	if err := s.validateTemplateMetadataInput(req); err != nil {
		return nil, err
	}

	// Step 3: Parse existing metadata JSONB
	var metadataMap map[string]interface{}
	if err := json.Unmarshal([]byte(template.Metadata), &metadataMap); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to parse existing metadata, using empty map")
		metadataMap = make(map[string]interface{})
	}

	// Step 4: Build updates map for direct fields
	updates := make(map[string]interface{})

	// Update direct fields if provided
	if req.TemplateName != nil {
		trimmed := strings.TrimSpace(*req.TemplateName)
		updates["templateName"] = trimmed
		// Update metadata name
		metadataMap["name"] = trimmed
	}

	if req.Description != nil {
		trimmed := strings.TrimSpace(*req.Description)
		updates["description"] = trimmed
		metadataMap["description"] = trimmed
	}

	if req.Category != nil {
		trimmed := strings.TrimSpace(*req.Category)
		updates["category"] = trimmed
		metadataMap["category"] = trimmed
	}

	if req.Tags != nil {
		// Trim all tags
		trimmedTags := make([]string, len(req.Tags))
		for i, tag := range req.Tags {
			trimmedTags[i] = strings.TrimSpace(tag)
		}
		updates["tags"] = models.StringArray(trimmedTags)
		metadataMap["tags"] = trimmedTags
	}

	if req.UseCase != nil {
		trimmed := strings.TrimSpace(*req.UseCase)
		updates["useCase"] = trimmed
		metadataMap["use_case"] = trimmed
	}

	if req.TargetPersona != nil {
		// Start with existing targetPersona to preserve fields not being updated
		targetPersonaMap := make(models.JSONMap)
		if template.TargetPersona != nil {
			for k, v := range template.TargetPersona {
				targetPersonaMap[k] = v
			}
		}
		// Update only the fields provided in the request
		if req.TargetPersona.Goals != nil {
			targetPersonaMap["goals"] = strings.TrimSpace(*req.TargetPersona.Goals)
		}
		if len(req.TargetPersona.Roles) > 0 {
			// Trim all roles
			trimmedRoles := make([]string, len(req.TargetPersona.Roles))
			for i, role := range req.TargetPersona.Roles {
				trimmedRoles[i] = strings.TrimSpace(role)
			}
			targetPersonaMap["roles"] = trimmedRoles
		}
		if req.TargetPersona.Industry != nil {
			targetPersonaMap["industry"] = strings.TrimSpace(*req.TargetPersona.Industry)
		}
		updates["targetPersona"] = targetPersonaMap
	}

	if req.IsPublic != nil {
		updates["isPublic"] = *req.IsPublic
		metadataMap["is_public"] = *req.IsPublic
	}

	if req.IsSystemTemplate != nil {
		updates["isSystemTemplate"] = *req.IsSystemTemplate
	}

	if req.IsFeatured != nil {
		updates["isFeatured"] = *req.IsFeatured
	}

	if req.IsActive != nil {
		updates["isActive"] = *req.IsActive
		metadataMap["is_active"] = *req.IsActive
	}

	if req.PreviewImageURL != nil {
		trimmed := strings.TrimSpace(*req.PreviewImageURL)
		updates["previewImageUrl"] = trimmed
		metadataMap["preview_image_url"] = trimmed
	}

	if req.VideoDemoURL != nil {
		trimmed := strings.TrimSpace(*req.VideoDemoURL)
		updates["videoDemoUrl"] = trimmed
		metadataMap["video_demo_url"] = trimmed
	}

	if req.IsPremium != nil {
		updates["isPremium"] = *req.IsPremium
		metadataMap["is_premium"] = *req.IsPremium
	}

	if req.CreditCostEstimate != nil {
		updates["creditCostEstimate"] = *req.CreditCostEstimate
		metadataMap["credit_cost_estimate"] = *req.CreditCostEstimate
	}

	// Update metadata-only fields (steps and integrations)
	if len(req.Steps) > 0 {
		// Trim all steps
		trimmedSteps := make([]string, len(req.Steps))
		for i, step := range req.Steps {
			trimmedSteps[i] = strings.TrimSpace(step)
		}
		metadataMap["steps"] = trimmedSteps
	}

	if len(req.Integrations) > 0 {
		// Trim all integrations
		trimmedIntegrations := make([]string, len(req.Integrations))
		for i, integration := range req.Integrations {
			trimmedIntegrations[i] = strings.TrimSpace(integration)
		}
		metadataMap["integrations"] = trimmedIntegrations
	}

	// Step 5: Update metadata JSONB field
	metadataJSON, err := json.Marshal(metadataMap)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to marshal updated metadata")
		return nil, fmt.Errorf("failed to marshal metadata: %w", err)
	}
	updates["metadata"] = string(metadataJSON)

	// Step 6: Perform the update
	updatedTemplate, err := s.repo.UpdateTemplate(ctx, templateID, updates)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update template")
		return nil, fmt.Errorf("failed to update template: %w", err)
	}

	// Step 7: Return updated template response
	return responses.ToTemplateResponse(updatedTemplate), nil
}

// GetTemplatePreview retrieves template preview with graphStructure, columns, and preview table data
// If preview table is not found, it will automatically generate one using refresh-preview
func (s *service) GetTemplatePreview(ctx context.Context, userID string, workspaceID string, templateID string) (*responses.TemplatePreviewResponse, error) {
	// Validate template exists
	template, err := s.repo.GetTemplateByID(ctx, templateID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get template for preview")
		return nil, fmt.Errorf("failed to get template preview: %w", err)
	}

	// An empty workspaceID means the caller is not workspace-scoped (internal gRPC).
	if workspaceID != "" && !isTemplateVisibleToWorkspace(template, workspaceID) {
		return nil, backenderr.NewNotFoundError("template not found")
	}

	// Fetch graphStructure from template.GraphStructure field
	// The graphStructure is already stored as JSON/JSONB in the database
	graphStructure := template.GraphStructure

	// Fetch preview table to get columns and data
	previewTable, err := s.repo.GetPreviewTableByTemplateID(ctx, templateID)
	if err != nil {
		// Preview table not found - generate it using refresh-preview
		s.logger.WithFields(ctx, map[string]interface{}{
			"template_id": templateID,
		}).Info("Preview table not found, generating preview using refresh-preview")

		// Generate the preview table directly (template visibility was already verified above)
		refreshResult := s.refreshTemplatePreview(ctx, userID, templateID, workspaceID, true)
		if refreshResult.Error != "" {
			return nil, fmt.Errorf("failed to generate preview table: %s", refreshResult.Error)
		}

		// Now fetch the newly created preview table
		previewTable, err = s.repo.GetPreviewTableByTemplateID(ctx, templateID)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get newly created preview table")
			return nil, fmt.Errorf("failed to get preview table after generation: %w", err)
		}
	}

	// Enrich columns with iconURL from action registry
	for i := range previewTable.Columns {
		col := &previewTable.Columns[i]
		if col.ActionID != nil && *col.ActionID != "" {
			action, err := s.repo.GetActionByID(ctx, *col.ActionID)
			if err == nil && action != nil && action.IconURL != nil {
				col.IconURL = action.IconURL
			}
		}
	}

	// Convert columns to response format (preview is viewable by any workspace viewer, so redact HTTP secrets and curl_command)
	columns := make([]responses.ColumnResponse, len(previewTable.Columns))
	for i := range previewTable.Columns {
		columns[i] = *responses.ToColumnResponse(&previewTable.Columns[i])
		columns[i].ProcessorConfig = responses.RedactHTTPHeaderValues(columns[i].ProcessorConfig)
	}

	// Fetch preview table data using GetTableData service method
	// Get first 10 rows of preview data
	tableData, err := s.GetTableData(ctx, previewTable.ID, previewTable.WorkspaceID, 1, 10, nil, "", "", "")
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get preview table data")
		return nil, fmt.Errorf("failed to get preview table data: %w", err)
	}

	return &responses.TemplatePreviewResponse{
		GraphStructure: graphStructure,
		Columns:        columns,
		TableData:      tableData,
	}, nil
}

// extractActionIDsFromTemplateNodes extracts all action IDs referenced in template nodes.
// It decodes the nodes into data.Node, the type template clone decodes them into
// (generateTableColumnsFromInputConfig), so it reads the same keys clone uses: encoding/json
// matches them in any case and keeps the last of several twins.
func extractActionIDsFromTemplateNodes(nodesJSON string) []string {
	if nodesJSON == "" {
		return nil
	}

	var nodes []data.Node
	if err := json.Unmarshal([]byte(nodesJSON), &nodes); err != nil {
		return nil
	}

	var actionIDs []string
	for _, node := range nodes {
		if node.ColumnConfig != nil && node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != "" {
			actionIDs = append(actionIDs, *node.ColumnConfig.ActionID)
		}
	}

	return actionIDs
}

// validateTemplateActionsEntitlement validates all actions in a template against workspace entitlement
func (s *service) validateTemplateActionsEntitlement(ctx context.Context, template *models.TableTemplate, workspaceID string) error {
	actionIDs := extractActionIDsFromTemplateNodes(template.Nodes)

	for _, actionID := range actionIDs {
		action, err := s.repo.GetActionByID(ctx, actionID)
		if err != nil {
			continue
		}
		if err := s.validateActionEntitlementCompatibility(ctx, workspaceID, action); err != nil {
			return err
		}
	}
	return nil
}

// CloneTemplateToWorkflow clones a template into a new table instance directly
func (s *service) CloneTemplateToWorkflow(ctx context.Context, userID string, templateID string, req *requests.CloneTemplateRequest) (*responses.CloneTemplateResponse, error) {
	overallStartTime := time.Now()

	if templateID == "" {
		return nil, fmt.Errorf("template ID is required")
	}

	// Fetch workspace to get organization ID
	workspace, err := s.repo.GetWorkspaceByID(ctx, req.WorkspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get workspace for cloning")
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}
	orgID := workspace.OrgID

	// Generate new table instance ID (UUID v7 for ordering)
	tableInstanceID := uuid.Must(uuid.NewV7()).String()

	s.logger.WithFields(ctx, map[string]interface{}{
		"template_id":       templateID,
		"table_instance_id": tableInstanceID,
		"workspace_id":      req.WorkspaceID,
		"organization_id":   orgID,
		"user_id":           userID,
	}).Info("Processing template clone request (NEW DIRECT FLOW)")

	// STEP 1: Only the shared catalogue and the workspace's own templates can be cloned. This
	// runs before validation, whose errors would tell whether another workspace's template
	// exists and what state it is in; a missing template gets the same answer.
	template, err := s.repo.GetTemplateByID(ctx, templateID)
	if err != nil || template == nil {
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to get template for cloning")
		}
		return nil, backenderr.NewNotFoundError("template not found")
	}
	if !isTemplateVisibleToWorkspace(template, req.WorkspaceID) {
		return nil, backenderr.NewNotFoundError("template not found")
	}

	// STEP 2: Validate clone request (ported from workflow service)
	// This validates template existence, active status, credit cost, node structure,
	// dependencies, and simulates clone to ensure UUID resolution will succeed
	// NOTE: Action existence validation removed - workflow uses Redis cache
	if err := s.repo.ValidateCloneRequest(ctx, templateID, tableInstanceID, orgID, req.WorkspaceID, userID); err != nil {
		s.logger.WithError(ctx, err).Warn("Clone request validation failed")
		return nil, fmt.Errorf("Validation failed: %w", err) //nolint:staticcheck // user-facing message
	}

	// STEP 2.5: Validate all actions in template against workspace entitlement
	if err := s.validateTemplateActionsEntitlement(ctx, template, req.WorkspaceID); err != nil {
		return nil, err
	}

	// Hosted: an email search by LinkedIn URL runs through the Work Email Finder waterfall.
	// Rewritten before the token guard, which must see the columns the clone creates.
	if s.config != nil && s.config.Features.PlatformProvidersEnabled {
		copied := *template
		copied.Nodes = useWorkEmailWaterfallInTemplate(template.Nodes)
		template = &copied
	}

	// STEP 2.55: tokens may only clone templates whose columns they could create by hand.
	if err := s.agentGuardTemplateClone(ctx, template); err != nil {
		return nil, err
	}

	// STEP 2.6: Template cloning creates 1 initial row (or up to 5 sample rows) — enforce workspace row & storage limits.
	sampleRowCount := countTemplateSampleRows(template.SampleRows)
	rowQuota := 1
	if sampleRowCount > 0 {
		rowQuota = sampleRowCount
	}
	if err := s.CheckRowLimit(ctx, req.WorkspaceID, "", rowQuota, 0); err != nil {
		return nil, err
	}

	// STEP 3: Generate clone SQL
	sql, rowIDs, err := s.repo.GenerateCloneSQL(
		ctx,
		template,
		tableInstanceID,
		orgID,
		req.WorkspaceID,
		userID,
		s.config.TexauWorkspaceID,
	)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to generate clone SQL")
		return nil, fmt.Errorf("failed to generate clone SQL: %w", err)
	}

	// STEP 4: Execute SQL inside strict transactional quota lock.
	if err := s.withTableQuotaLock(ctx, req.WorkspaceID, func(txCtx context.Context) error {
		if err := s.repo.ExecuteRawSQL(txCtx, sql); err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to execute clone SQL transaction")
			return fmt.Errorf("failed to execute clone SQL: %w", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// STEP 5: Create the workbook and link the cloned table to it atomically.
	// If either step fails, both must roll back so we don't leave orphan workbooks
	// or an un-linked table behind.
	workbookName := template.TemplateName
	if req.Name != nil && *req.Name != "" {
		workbookName = *req.Name
	}
	// Auto-append a numeric suffix when the name is already taken, mirroring table/workbook creation.
	workbookName = s.repo.GenerateUniqueWorkbookName(ctx, req.WorkspaceID, workbookName)
	workbook := &models.Workbook{
		WorkspaceID:     req.WorkspaceID,
		Name:            workbookName,
		Description:     req.Description,
		Settings:        models.JSONB{},
		IsActive:        true,
		CreatedByUserID: &userID,
		UpdatedByUserID: &userID,
	}
	if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := s.repo.CreateWorkbook(txCtx, workbook); err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to create workbook for cloned template")
			return fmt.Errorf("failed to create workbook: %w", err)
		}
		if err := s.repo.UpdateTable(txCtx, tableInstanceID, req.WorkspaceID, map[string]interface{}{
			"workbookId": workbook.ID,
		}); err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to link cloned table to workbook")
			return fmt.Errorf("failed to link table to workbook: %w", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"template_id":       templateID,
		"table_instance_id": tableInstanceID,
		"workbook_id":       workbook.ID,
		"total_duration_ms": time.Since(overallStartTime).Milliseconds(),
	}).Info("Template cloned successfully")

	clonedSampleRows := 0
	if sampleRowCount > 0 {
		clonedSampleRows = len(rowIDs)
		if clonedSampleRows == 0 {
			clonedSampleRows = sampleRowCount
		}
	}
	return &responses.CloneTemplateResponse{
		TableInstanceID: tableInstanceID,
		WorkbookID:      workbook.ID,
		WorkbookIDCamel: workbook.ID,
		Columns:         s.clonedColumnNames(ctx, tableInstanceID, req.WorkspaceID),
		SampleRows:      clonedSampleRows,
	}, nil
}

const maxTemplateSampleRows = 5

// countTemplateSampleRows parses a template's sampleRows JSON array and returns the capped row count.
func countTemplateSampleRows(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return 0
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &rows); err != nil || len(rows) == 0 {
		return 0
	}
	if len(rows) > maxTemplateSampleRows {
		return maxTemplateSampleRows
	}
	return len(rows)
}

// clonedColumnNames lists the visible top-level column names of a cloned table.
// The clone has already succeeded, so a lookup failure is logged and gives an empty list.
func (s *service) clonedColumnNames(ctx context.Context, tableID, workspaceID string) []string {
	names := []string{}
	cols, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to list cloned template columns")
		return names
	}
	for _, c := range cols {
		if c.ParentColumnID == nil && c.IsVisible {
			names = append(names, c.DisplayName)
		}
	}
	return names
}

// CreateTemplateWithPreview creates a new template from YAML and generates a preview instance with fake data
func (s *service) CreateTemplateWithPreview(ctx context.Context, userID, orgID string, req *requests.CreateTemplateRequest) (*responses.CreateTemplateResponse, error) {
	overallStartTime := time.Now()

	// Step 1: Parse YAML content to JSON
	s.logger.Info(ctx, "Processing 'new' request - parsing YAML to JSON")
	templateJSON, err := parseYAMLToJSON(req.YAMLContent)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse YAML")
		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}

	// Extract metadata from YAML
	metadata, _ := templateJSON["metadata"].(map[string]interface{})

	// Extract template name and key
	templateName := getStringFromMap(metadata, "name", "")
	if templateName == "" {
		return nil, fmt.Errorf("template name is required in metadata")
	}
	templateKey := generateTemplateKey(templateName)
	description := getStringPtrFromMap(metadata, "description")
	category := getStringPtrFromMap(metadata, "category")
	useCase := getStringPtrFromMap(metadata, "use_case")

	// Extract boolean flags
	// Note: is_public from YAML is ignored - templates are workspace-scoped and private.
	// is_system_template is honoured only for platform admins (the role is read from the
	// database row), so tenants cannot promote their own templates to system templates.
	isSystemTemplate := false
	if getBoolFromMap(metadata, "is_system_template", false) && userID != "" {
		if user, userErr := s.repo.GetUserByID(ctx, userID); userErr == nil && user != nil && user.IsPlatformAdmin() {
			isSystemTemplate = true
		}
	}
	_ = getBoolFromMap(metadata, "is_public", false)
	isPremium := getBoolFromMap(metadata, "is_premium", false)
	isActive := getBoolFromMap(metadata, "is_active", true)

	// Extract media URLs
	previewImageURL := getStringPtrFromMap(metadata, "preview_image_url")
	videoDemoURL := getStringPtrFromMap(metadata, "video_demo_url")

	// Extract credit cost
	creditCostEstimate := getIntPtrFromMap(metadata, "credit_cost_estimate")

	if creditCostEstimate == nil {
		defaultCost := 0
		creditCostEstimate = &defaultCost
		s.logger.Info(ctx, "No credit_cost_estimate provided in YAML, defaulting to 0")
	}

	// Extract tags array
	tags := getStringArrayFromMap(metadata, "tags")

	// Extract target_persona as JSONMap
	var targetPersonaMap models.JSONMap
	if targetPersona, ok := metadata["target_persona"].(map[string]interface{}); ok {
		targetPersonaMap = models.JSONMap(targetPersona)
	} else {
		targetPersonaMap = make(models.JSONMap)
	}

	// Marshal nodes to JSON
	nodesJSON := "[]"
	if nodes, ok := templateJSON["nodes"]; ok {
		if bytes, err := json.Marshal(nodes); err == nil {
			nodesJSON = string(bytes)
		} else {
			s.logger.WithError(ctx, err).Error("Failed to marshal nodes to JSON")
			return nil, fmt.Errorf("failed to marshal nodes: %w", err)
		}
	}

	// Marshal complete metadata to JSON
	var metadataJSON string
	if bytes, err := json.Marshal(metadata); err == nil {
		metadataJSON = string(bytes)
	} else {
		s.logger.WithError(ctx, err).Error("Failed to marshal metadata to JSON")
		return nil, fmt.Errorf("failed to marshal metadata: %w", err)
	}

	// Step 2: Generate UI layout using generator (from backend's generator package)
	s.logger.Info(ctx, "Generating UI layout from YAML")
	uiLayoutJSON, err := generateUILayoutFromYAML(req.YAMLContent)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to generate UI layout")
		return nil, fmt.Errorf("failed to generate UI layout: %w", err)
	}

	// Step 3: Create TableTemplate
	s.logger.Info(ctx, "Creating TableTemplate in database")
	tableTemplateID := uuid.Must(uuid.NewV7()).String()
	now := time.Now()
	template := &models.TableTemplate{
		ID:            tableTemplateID,
		TemplateKey:   templateKey,
		TemplateName:  templateName,
		Description:   description,
		TargetPersona: targetPersonaMap,
		// Platform admins only; never trusted from tenant YAML
		IsSystemTemplate:   isSystemTemplate,
		IsPublic:           false, // Always false - templates are workspace-scoped, not public
		OrganizationID:     &orgID,
		WorkspaceID:        &req.WorkspaceID,
		Category:           category,
		Tags:               tags,
		UseCase:            useCase,
		Nodes:              nodesJSON,
		Metadata:           metadataJSON,
		GraphStructure:     uiLayoutJSON,
		PreviewImageURL:    previewImageURL,
		VideoDemoURL:       videoDemoURL,
		IsPremium:          isPremium,
		CreditCostEstimate: creditCostEstimate,
		IsActive:           isActive,
		CreatedByUserID:    &userID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	_, err = s.repo.CreateTableTemplate(ctx, template)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to insert TableTemplate")
		return nil, fmt.Errorf("failed to create template: %w", err)
	}
	s.logger.WithFields(ctx, map[string]interface{}{
		"template_id": tableTemplateID,
		"name":        templateName,
		"key":         templateKey,
	}).Info("TableTemplate created successfully")

	// Step 4: Clone the template to create preview instance
	s.logger.Info(ctx, "Cloning template to create preview instance")
	previewTableInstanceID := uuid.Must(uuid.NewV7()).String()

	// Validate and generate clone SQL
	if err := s.repo.ValidateCloneRequest(ctx, tableTemplateID, previewTableInstanceID, orgID, req.WorkspaceID, userID); err != nil {
		s.logger.WithError(ctx, err).Warn("Clone request validation failed for preview instance")
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	sql, rowIDs, err := s.repo.GenerateCloneSQL(
		ctx,
		template,
		previewTableInstanceID,
		orgID,
		req.WorkspaceID,
		userID,
		s.config.TexauWorkspaceID,
	)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to generate clone SQL for preview")
		return nil, fmt.Errorf("failed to generate clone SQL: %w", err)
	}

	// Execute SQL transaction
	if err := s.repo.ExecuteRawSQL(ctx, sql); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to execute clone SQL transaction for preview")
		return nil, fmt.Errorf("failed to execute clone SQL: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"preview_table_instance_id": previewTableInstanceID,
		"row_count":                 len(rowIDs),
	}).Info("Preview instance created successfully")

	// Step 5: Populate preview data
	s.logger.Info(ctx, "Populating preview data with fake data")
	if err := s.PopulatePreviewData(ctx, previewTableInstanceID, rowIDs); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to populate preview data")
		return nil, fmt.Errorf("failed to populate preview data: %w", err)
	}

	// Step 6: Set isPreview flag to true
	s.logger.Info(ctx, "Setting isPreview flag to true")
	if err := s.repo.SetTableInstanceIsPreview(ctx, previewTableInstanceID, true); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to set isPreview flag")
		return nil, fmt.Errorf("failed to set isPreview flag: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"template_id":               tableTemplateID,
		"preview_table_instance_id": previewTableInstanceID,
		"total_duration_ms":         time.Since(overallStartTime).Milliseconds(),
	}).Info("Template with preview created successfully")

	return &responses.CreateTemplateResponse{
		TemplateID:             tableTemplateID,
		PreviewTableInstanceID: previewTableInstanceID,
	}, nil
}

func (s *service) DeleteTemplate(ctx context.Context, userID string, templateID string, workspaceID string) error {
	// Validate template existence
	template, err := s.repo.GetTemplateByID(ctx, templateID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get template for deletion")
		return fmt.Errorf("failed to get template: %w", err)
	}

	// Only system templates cannot be deleted
	if template.IsSystemTemplate {
		return fmt.Errorf("System templates cannot be deleted") //nolint:staticcheck // user-facing message
	}

	// A template can only be deleted from the workspace that owns it
	if template.WorkspaceID == nil || *template.WorkspaceID != workspaceID {
		return backenderr.NewNotFoundError("template not found")
	}

	// Perform deletion
	if err := s.repo.DeleteTemplate(ctx, templateID, userID, workspaceID); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to delete template")
		return fmt.Errorf("failed to delete template: %w", err)
	}
	if err := s.repo.DeleteFavorite(ctx, userID, workspaceID, models.FavoriteItemTypeTableTemplate, templateID); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to delete favorite")
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"template_id": templateID,
		"user_id":     userID,
	}).Info("Template deleted successfully")

	return nil
}

const (
	maxTemplatePreviewBatch   = 20
	maxTemplatePreviewWorkers = 4
)

// RefreshTemplatePreview refreshes previews for selected templates, all templates
// (platform admins only), or adds sample data to selected table instances.
func (s *service) RefreshTemplatePreview(ctx context.Context, userID string, req *requests.RefreshTemplatePreviewRequest) (*responses.RefreshTemplatePreviewResponse, error) {
	overallStartTime := time.Now()

	tableIDs, err := uniqueTemplatePreviewIDs(req.TableInstanceIDs, maxTemplatePreviewBatch)
	if err != nil {
		return nil, err
	}
	templateIDs, err := uniqueTemplatePreviewIDs(req.TemplateIDs, maxTemplatePreviewBatch-len(tableIDs))
	if err != nil {
		return nil, err
	}

	workspaceID, _ := ctx.Value(contextkeys.WorkspaceID).(string)
	isPlatformAdmin := false
	if userID != "" {
		if user, err := s.repo.GetUserByID(ctx, userID); err == nil && user != nil && user.IsPlatformAdmin() {
			isPlatformAdmin = true
		}
	}

	if !isPlatformAdmin {
		if req.All {
			return nil, backenderr.NewForbiddenError("only platform admins can refresh previews for all templates", nil)
		}
		if workspaceID == "" {
			return nil, backenderr.NewForbiddenError("workspace context is required", nil)
		}
	}

	if len(tableIDs) > 0 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"user_id":              userID,
			"table_instance_ids":   tableIDs,
			"table_instance_count": len(tableIDs),
		}).Info("Adding sample data to table instances")

		response := runTemplatePreviewBatch(tableIDs, func(tableID string) responses.RefreshTemplatePreviewResult {
			return s.addSampleDataToTableInstance(ctx, userID, tableID, workspaceID, isPlatformAdmin, req.ForceRegenerate)
		})
		s.logger.WithFields(ctx, map[string]interface{}{
			"total_tables":      response.TotalCount,
			"success_count":     response.SuccessCount,
			"failure_count":     response.FailureCount,
			"total_duration_ms": time.Since(overallStartTime).Milliseconds(),
		}).Info("Sample data addition completed")
		return response, nil
	}

	if req.All {
		templates, _, err := s.repo.GetTemplates(ctx, map[string]interface{}{}, maxTemplatePreviewBatch+1, 0, "createdAt", "desc", "id")
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get all templates")
			return nil, fmt.Errorf("failed to get templates: %w", err)
		}
		if len(templates) > maxTemplatePreviewBatch {
			return nil, templatePreviewBatchLimitError()
		}
		templateIDs = make([]string, 0, len(templates))
		for _, tmpl := range templates {
			templateIDs = append(templateIDs, tmpl.ID)
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"user_id":        userID,
		"all":            req.All,
		"template_ids":   templateIDs,
		"template_count": len(templateIDs),
	}).Info("Processing template preview refresh request")

	response := runTemplatePreviewBatch(templateIDs, func(templateID string) responses.RefreshTemplatePreviewResult {
		return s.refreshTemplatePreview(ctx, userID, templateID, workspaceID, isPlatformAdmin)
	})
	s.logger.WithFields(ctx, map[string]interface{}{
		"total_templates":   response.TotalCount,
		"success_count":     response.SuccessCount,
		"failure_count":     response.FailureCount,
		"total_duration_ms": time.Since(overallStartTime).Milliseconds(),
	}).Info("Template preview refresh completed")
	return response, nil
}

func templatePreviewBatchLimitError() error {
	return backenderr.NewValidationError(fmt.Sprintf("preview refresh batch cannot exceed %d items", maxTemplatePreviewBatch), nil)
}

func uniqueTemplatePreviewIDs(ids []string, limit int) ([]string, error) {
	unique := make([]string, 0, min(len(ids), limit))
	seen := make(map[string]bool, cap(unique))
	for _, id := range ids {
		normalized := canonicalID(id)
		if seen[normalized] {
			continue
		}
		if len(unique) == limit {
			return nil, templatePreviewBatchLimitError()
		}
		seen[normalized] = true
		unique = append(unique, normalized)
	}
	return unique, nil
}

func runTemplatePreviewBatch(ids []string, refresh func(string) responses.RefreshTemplatePreviewResult) *responses.RefreshTemplatePreviewResponse {
	results := make([]responses.RefreshTemplatePreviewResult, len(ids))
	var group errgroup.Group
	group.SetLimit(maxTemplatePreviewWorkers)
	for index, id := range ids {
		group.Go(func() error {
			results[index] = refresh(id)
			return nil
		})
	}
	_ = group.Wait()

	var failures int
	for _, result := range results {
		if result.Error != "" {
			failures++
		}
	}
	return &responses.RefreshTemplatePreviewResponse{
		Results:      results,
		TotalCount:   len(results),
		SuccessCount: len(results) - failures,
		FailureCount: failures,
	}
}

// refreshTemplatePreview refreshes or creates preview for a single template
// WorkspaceID and OrganizationID are fetched from the template itself
func (s *service) refreshTemplatePreview(ctx context.Context, userID string, templateID string, callerWorkspaceID string, isPlatformAdmin bool) responses.RefreshTemplatePreviewResult {
	startTime := time.Now()

	// Get template
	template, err := s.repo.GetTemplateByID(ctx, templateID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get template for preview refresh")
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: "",
			Message:                fmt.Sprintf("Failed to get template: %s", templateID),
			WasCreated:             false,
			Error:                  err.Error(),
		}
	}

	if !isPlatformAdmin {
		if template.IsSystemTemplate || template.WorkspaceID == nil || *template.WorkspaceID != callerWorkspaceID {
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: "",
				Message:                "Not authorized to refresh preview for this template",
				WasCreated:             false,
				Error:                  "template not found or not owned by workspace",
			}
		}
	}

	// Extract workspaceID and orgID from template
	// For system templates, we need to use Texau's workspace
	var workspaceID, orgID string

	if template.IsSystemTemplate {
		// System templates use Texau's workspace for preview
		workspaceID = s.config.TexauWorkspaceID

		// Get organization ID from Texau workspace
		workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get Texau workspace for system template")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: "",
				Message:                "Failed to get system workspace",
				WasCreated:             false,
				Error:                  fmt.Sprintf("system workspace not found: %v", err),
			}
		}
		orgID = workspace.OrgID

		s.logger.WithFields(ctx, map[string]interface{}{
			"template_id":  templateID,
			"is_system":    true,
			"workspace_id": workspaceID,
			"org_id":       orgID,
		}).Info("Using system workspace for system template preview")
	} else {
		// User templates should have these fields set
		if template.WorkspaceID == nil || *template.WorkspaceID == "" {
			s.logger.WithFields(ctx, map[string]interface{}{
				"template_id": templateID,
			}).Error("Template does not have workspaceId set")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: "",
				Message:                "Template does not have workspaceId set",
				WasCreated:             false,
				Error:                  "template workspaceId is required for non-system templates",
			}
		}

		if template.OrganizationID == nil || *template.OrganizationID == "" {
			s.logger.WithFields(ctx, map[string]interface{}{
				"template_id": templateID,
			}).Error("Template does not have organizationId set")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: "",
				Message:                "Template does not have organizationId set",
				WasCreated:             false,
				Error:                  "template organizationId is required for non-system templates",
			}
		}

		workspaceID = *template.WorkspaceID
		orgID = *template.OrganizationID
	}

	// Check if preview table exists for this template
	previewTable, err := s.repo.GetPreviewTableByTemplateID(ctx, templateID)

	// If no preview table exists, create one
	if err != nil || previewTable == nil {
		// Preview table doesn't exist - create it
		s.logger.WithFields(ctx, map[string]interface{}{
			"template_id": templateID,
		}).Info("Preview table not found, creating new preview instance")

		previewTableInstanceID := uuid.Must(uuid.NewV7()).String()

		// Validate and generate clone SQL
		if err := s.repo.ValidateCloneRequest(ctx, templateID, previewTableInstanceID, orgID, workspaceID, userID); err != nil {
			s.logger.WithError(ctx, err).Warn("Clone request validation failed for preview instance")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: "",
				Message:                "Validation failed",
				WasCreated:             false,
				Error:                  err.Error(),
			}
		}

		sql, rowIDs, err := s.repo.GenerateCloneSQL(
			ctx,
			template,
			previewTableInstanceID,
			orgID,
			workspaceID,
			userID,
			s.config.TexauWorkspaceID,
		)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to generate clone SQL for preview")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: "",
				Message:                "Failed to generate clone SQL",
				WasCreated:             false,
				Error:                  err.Error(),
			}
		}

		// Execute SQL transaction
		if err := s.repo.ExecuteRawSQL(ctx, sql); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to execute clone SQL transaction for preview")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: "",
				Message:                "Failed to execute clone SQL",
				WasCreated:             false,
				Error:                  err.Error(),
			}
		}

		// GenerateCloneSQL creates only 1 row; add 9 more for a 10-row preview
		additionalRows, err := s.repo.CreateTableRows(ctx, previewTableInstanceID, userID, 9)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to create additional preview rows, continuing with 1 row")
		} else {
			for _, r := range additionalRows {
				rowIDs = append(rowIDs, r.ID)
			}
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"preview_table_instance_id": previewTableInstanceID,
			"row_count":                 len(rowIDs),
		}).Info("Preview instance created successfully")

		// Populate preview data
		s.logger.Info(ctx, "Populating preview data with fake data")
		if err := s.PopulatePreviewData(ctx, previewTableInstanceID, rowIDs); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to populate preview data")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: previewTableInstanceID,
				Message:                "Failed to populate preview data",
				WasCreated:             true,
				Error:                  err.Error(),
			}
		}

		// Set isPreview flag to true
		s.logger.Info(ctx, "Setting isPreview flag to true")
		if err := s.repo.SetTableInstanceIsPreview(ctx, previewTableInstanceID, true); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to set isPreview flag")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: previewTableInstanceID,
				Message:                "Failed to set isPreview flag",
				WasCreated:             true,
				Error:                  err.Error(),
			}
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"template_id":               templateID,
			"preview_table_instance_id": previewTableInstanceID,
			"total_duration_ms":         time.Since(startTime).Milliseconds(),
		}).Info("Preview table created successfully")

		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: previewTableInstanceID,
			Message:                "Preview table created successfully with sample data",
			WasCreated:             true,
		}
	}

	// Preview table exists - refresh it
	s.logger.WithFields(ctx, map[string]interface{}{
		"preview_table_instance_id": previewTable.ID,
		"template_id":               templateID,
	}).Info("Preview table found, refreshing data")

	// Check if rows exist
	rows, _, err := s.repo.GetTableRows(ctx, previewTable.ID, previewTable.WorkspaceID, 1, 10)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table rows")
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: previewTable.ID,
			Message:                "Failed to get table rows",
			WasCreated:             false,
			Error:                  err.Error(),
		}
	}

	if len(rows) == 0 {
		// No rows exist - create 10 rows and populate
		s.logger.Info(ctx, "No rows found, creating 10 rows")

		newRows, err := s.repo.CreateTableRows(ctx, previewTable.ID, userID, 10)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to create table rows")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: previewTable.ID,
				Message:                "Failed to create table rows",
				WasCreated:             false,
				Error:                  err.Error(),
			}
		}

		rowIDs := make([]string, len(newRows))
		for i, row := range newRows {
			rowIDs[i] = row.ID
		}

		// Populate preview data
		s.logger.Info(ctx, "Populating preview data with fake data")
		if err := s.PopulatePreviewData(ctx, previewTable.ID, rowIDs); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to populate preview data")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: previewTable.ID,
				Message:                "Failed to populate preview data",
				WasCreated:             false,
				Error:                  err.Error(),
			}
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"preview_table_instance_id": previewTable.ID,
			"rows_created":              len(newRows),
			"total_duration_ms":         time.Since(startTime).Milliseconds(),
		}).Info("Preview data populated in new rows successfully")

		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: previewTable.ID,
			Message:                "Rows created and populated with sample data",
			WasCreated:             false,
		}
	}

	// Rows exist - refresh the data in existing rows (limit to 10)
	s.logger.WithFields(ctx, map[string]interface{}{
		"existing_row_count": len(rows),
	}).Info("Rows found, refreshing preview data")

	if len(rows) > 10 {
		rows = rows[:10]
	}

	rowIDs := make([]string, len(rows))
	for i, row := range rows {
		rowIDs[i] = row.ID
	}

	// Populate preview data (this will overwrite existing cell data)
	s.logger.Info(ctx, "Refreshing preview data with new fake data")
	if err := s.PopulatePreviewData(ctx, previewTable.ID, rowIDs); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to refresh preview data")
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: previewTable.ID,
			Message:                "Failed to refresh preview data",
			WasCreated:             false,
			Error:                  err.Error(),
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"preview_table_instance_id": previewTable.ID,
		"rows_refreshed":            len(rows),
		"total_duration_ms":         time.Since(startTime).Milliseconds(),
	}).Info("Preview data refreshed successfully")

	return responses.RefreshTemplatePreviewResult{
		PreviewTableInstanceID: previewTable.ID,
		Message:                "Preview data refreshed successfully",
		WasCreated:             false,
	}
}

// addSampleDataToTableInstance adds sample data to an existing table instance
// If the table has no rows, creates 10 rows and populates them with sample data
// If the table has rows but no data, populates existing rows with sample data
func (s *service) addSampleDataToTableInstance(ctx context.Context, userID string, tableInstanceID string, callerWorkspaceID string, isPlatformAdmin bool, forceRegenerate bool) responses.RefreshTemplatePreviewResult {
	startTime := time.Now()

	// First, get table to retrieve workspaceID (without columns for efficiency)
	lookupWorkspaceID := callerWorkspaceID
	if isPlatformAdmin {
		lookupWorkspaceID = ""
	}
	table, err := s.repo.GetTableByID(ctx, tableInstanceID, lookupWorkspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table instance")
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: tableInstanceID,
			Message:                "Failed to get table instance",
			WasCreated:             false,
			Error:                  fmt.Sprintf("table not found: %v", err),
		}
	}

	if !isPlatformAdmin && !table.IsPreview {
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: tableInstanceID,
			Message:                "Only preview tables can be refreshed",
			WasCreated:             false,
			Error:                  "table is not a preview table",
		}
	}

	// Now fetch table with columns using workspaceID for validation
	table, err = s.repo.GetTableByIDWithColumns(ctx, tableInstanceID, table.WorkspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table instance with columns")
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: tableInstanceID,
			Message:                "Failed to get table instance",
			WasCreated:             false,
			Error:                  fmt.Sprintf("table not found: %v", err),
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"workspace_id":      table.WorkspaceID,
	}).Info("Adding sample data to table instance")

	// Check if rows exist
	rows, _, err := s.repo.GetTableRows(ctx, tableInstanceID, table.WorkspaceID, 1, 10)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table rows")
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: tableInstanceID,
			Message:                "Failed to get table rows",
			WasCreated:             false,
			Error:                  err.Error(),
		}
	}

	if len(rows) == 0 {
		// No rows exist - create 10 rows and populate
		s.logger.Info(ctx, "No rows found, creating 10 rows with sample data")

		newRows, err := s.repo.CreateTableRows(ctx, tableInstanceID, userID, 10)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to create table rows")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: tableInstanceID,
				Message:                "Failed to create table rows",
				WasCreated:             false,
				Error:                  err.Error(),
			}
		}

		rowIDs := make([]string, len(newRows))
		for i, row := range newRows {
			rowIDs[i] = row.ID
		}

		// Populate sample data
		if err := s.PopulatePreviewData(ctx, tableInstanceID, rowIDs); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to populate sample data")
			return responses.RefreshTemplatePreviewResult{
				PreviewTableInstanceID: tableInstanceID,
				Message:                "Failed to populate sample data",
				WasCreated:             false,
				Error:                  err.Error(),
			}
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"rows_created":      len(newRows),
			"total_duration_ms": time.Since(startTime).Milliseconds(),
		}).Info("Sample data added successfully (new rows created)")

		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: tableInstanceID,
			Message:                "Created 10 rows and populated with sample data",
			WasCreated:             false,
		}
	}

	// Rows exist - check if they have data
	s.logger.WithFields(ctx, map[string]interface{}{
		"existing_row_count": len(rows),
	}).Info("Rows found, checking for existing data")

	// Limit to 10 rows
	if len(rows) > 10 {
		rows = rows[:10]
	}

	rowIDs := make([]string, len(rows))
	for i, row := range rows {
		rowIDs[i] = row.ID
	}

	// Check if rows already have cell data
	firstRowCells, err := s.repo.GetCellsByRowID(ctx, rowIDs[0])
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to check existing cell data, will populate anyway")
	}

	// Check if data was generated using OpenAI by looking at table settings
	hasOpenAIData := false
	if settings, ok := table.Settings["previewDataGeneratedWith"].(string); ok && settings == "openai" {
		hasOpenAIData = true
	}

	// If OpenAI-generated data already exists and not forcing regeneration, skip
	if len(firstRowCells) > 0 && hasOpenAIData && !forceRegenerate {
		s.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"rows_with_data":    len(rows),
			"generated_with":    "openai",
			"force_regenerate":  forceRegenerate,
		}).Info("Preview data already exists (generated with OpenAI), skipping regeneration to save credits")

		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: tableInstanceID,
			Message:                fmt.Sprintf("Preview data already exists for %d rows (generated with OpenAI), skipped regeneration. Use forceRegenerate=true to regenerate.", len(rows)),
			WasCreated:             false,
		}
	}

	// Log if we're regenerating
	if len(firstRowCells) > 0 {
		if forceRegenerate {
			s.logger.WithFields(ctx, map[string]interface{}{
				"table_instance_id": tableInstanceID,
				"has_openai_data":   hasOpenAIData,
			}).Info("Force regenerating preview data (forceRegenerate=true)")
		} else {
			s.logger.Info(ctx, "Data exists but was not generated with OpenAI, regenerating")
		}
	} else {
		s.logger.Info(ctx, "No data found in rows, adding sample data")
	}

	if err := s.PopulatePreviewData(ctx, tableInstanceID, rowIDs); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to populate sample data")
		return responses.RefreshTemplatePreviewResult{
			PreviewTableInstanceID: tableInstanceID,
			Message:                "Failed to populate sample data",
			WasCreated:             false,
			Error:                  err.Error(),
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"rows_populated":    len(rows),
		"total_duration_ms": time.Since(startTime).Milliseconds(),
	}).Info("Sample data added successfully")

	return responses.RefreshTemplatePreviewResult{
		PreviewTableInstanceID: tableInstanceID,
		Message:                fmt.Sprintf("Sample data populated in %d existing rows", len(rows)),
		WasCreated:             false,
	}
}

// PopulatePreviewData populates sample data for preview tables using OpenAI
// It generates 10 rows of realistic data based on column dataType and dataSemanticType
// Falls back to faker library if OpenAI is not available
func (s *service) PopulatePreviewData(ctx context.Context, tableInstanceID string, rowIDs []string) error {
	if tableInstanceID == "" {
		return fmt.Errorf("table instance ID is required")
	}

	if len(rowIDs) == 0 {
		return fmt.Errorf("row IDs are required")
	}

	// Limit to 10 rows as specified
	if len(rowIDs) > 10 {
		rowIDs = rowIDs[:10]
	}

	// Fetch table with columns
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableInstanceID, "")
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table for populating preview data")
		return fmt.Errorf("failed to get table: %w", err)
	}

	// Try to use OpenAI for generating sample data
	if s.openAIClient != nil {
		s.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"rows":              len(rowIDs),
			"columns":           len(table.Columns),
		}).Info("Generating sample data using OpenAI")

		allCellData, err := s.generateSampleDataWithOpenAI(ctx, table, rowIDs)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to generate sample data with OpenAI, falling back to faker")
			// Fall back to faker if OpenAI fails
			return s.populatePreviewDataWithFaker(ctx, tableInstanceID, rowIDs, table)
		}

		// Bulk upsert all cell data at once
		if err := s.repo.BulkUpsertCellData(ctx, allCellData); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to bulk upsert cell data for preview")
			return fmt.Errorf("failed to bulk upsert cell data: %w", err)
		}

		// Mark that this preview data was generated using OpenAI
		if err := s.markPreviewDataSource(ctx, tableInstanceID, "openai"); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to mark preview data source, but data was generated successfully")
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"total_cells": len(allCellData),
		}).Info("Successfully populated sample data with OpenAI")

		return nil
	}

	// Fall back to faker if OpenAI client is not available
	s.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
	}).Info("OpenAI not available, using faker for sample data")
	return s.populatePreviewDataWithFaker(ctx, tableInstanceID, rowIDs, table)
}

// populatePreviewDataWithFaker is the original faker-based implementation (fallback)
func (s *service) populatePreviewDataWithFaker(ctx context.Context, tableInstanceID string, rowIDs []string, table *models.TableInstance) error {
	totalCells := len(rowIDs) * len(table.Columns)

	// Pre-allocate slice with exact capacity
	allCellData := make([]*models.CellData, totalCells)

	// Use goroutines to generate fake data in parallel for each row
	var wg sync.WaitGroup

	for rowIndex, rowID := range rowIDs {
		wg.Add(1)
		go func(rowIdx int, rID string) {
			defer wg.Done()

			// Each goroutine gets its own faker instance with unique seed
			// Use current time + row index to ensure different data for each row
			fake := faker.NewWithSeed(rand.NewSource(time.Now().UnixNano() + int64(rowIdx)))

			// Calculate the starting index for this row's cells
			startIdx := rowIdx * len(table.Columns)

			// Generate cell data for all columns in this row
			for colIdx, column := range table.Columns {
				cellData := &models.CellData{
					RowID:            rID,
					ColumnID:         column.ID,
					ProcessingStatus: "idle",
				}

				// Generate fake data based on dataType and dataSemanticType
				s.generateFakeData(fake, cellData, column.DataType, column.DataSemanticType)

				// Write to pre-allocated position (no mutex needed - each goroutine writes to unique index)
				allCellData[startIdx+colIdx] = cellData
			}
		}(rowIndex, rowID)
	}

	// Wait for all goroutines to complete
	wg.Wait()

	// Bulk upsert all cell data at once for maximum performance
	s.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"total_cells":       len(allCellData),
		"rows":              len(rowIDs),
		"columns":           len(table.Columns),
	}).Info("Bulk upserting cell data")

	if err := s.repo.BulkUpsertCellData(ctx, allCellData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to bulk upsert cell data for preview")
		return fmt.Errorf("failed to bulk upsert cell data: %w", err)
	}

	// Mark that this preview data was generated using faker
	if err := s.markPreviewDataSource(ctx, tableInstanceID, "faker"); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to mark preview data source, but data was generated successfully")
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"total_cells": len(allCellData),
	}).Info("Successfully bulk upserted cell data")

	return nil
}

// markPreviewDataSource updates the table settings to track which method was used to generate preview data
func (s *service) markPreviewDataSource(ctx context.Context, tableInstanceID string, source string) error {
	// Get the current table to preserve existing settings
	table, err := s.repo.GetTableByID(ctx, tableInstanceID, "")
	if err != nil {
		return fmt.Errorf("failed to get table: %w", err)
	}

	// Update the settings with the data source
	if table.Settings == nil {
		table.Settings = models.JSONB{}
	}
	table.Settings["previewDataGeneratedWith"] = source

	// Update the table in the database using UpdateTable
	updates := map[string]interface{}{
		"settings": table.Settings,
	}
	if err := s.repo.UpdateTable(ctx, tableInstanceID, table.WorkspaceID, updates); err != nil {
		return fmt.Errorf("failed to update table settings: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"datasource":        source,
	}).Info("Marked preview data source")

	return nil
}

// generateSampleDataWithOpenAI uses OpenAI to generate realistic sample data for all rows at once
func (s *service) generateSampleDataWithOpenAI(ctx context.Context, table *models.TableInstance, rowIDs []string) ([]*models.CellData, error) {
	// Build column descriptions for the prompt
	type columnInfo struct {
		Name         string  `json:"name"`
		DataType     string  `json:"dataType"`
		SemanticType *string `json:"semanticType,omitempty"`
	}

	columnInfos := make([]columnInfo, len(table.Columns))
	for i, col := range table.Columns {
		columnInfos[i] = columnInfo{
			Name:         col.ColumnName,
			DataType:     col.DataType,
			SemanticType: col.DataSemanticType,
		}
	}

	columnsJSON, err := json.Marshal(columnInfos)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal column info: %w", err)
	}

	// Build prompt for OpenAI
	prompt := fmt.Sprintf(`IMPORTANT: You MUST generate EXACTLY %d rows of sample data. Do not generate fewer or more rows.

Generate %d rows of realistic sample data for a table with the following columns:

%s

Requirements:
1. CRITICAL: Generate EXACTLY %d rows in your response - not %d, not %d, but EXACTLY %d rows
2. Generate realistic, English-language data that matches the semantic type of each column
3. For URL fields (like linkedinProfileUrl, companyLinkedinUrl, etc.), generate actual valid URLs, NOT lorem ipsum text
4. For email fields, generate realistic email addresses
5. For name fields, generate realistic person/company names
6. For description/tagline fields, generate realistic business descriptions in proper English
7. For numeric fields, use appropriate ranges based on the semantic type
8. For date fields, use ISO 8601 format (YYYY-MM-DDTHH:MM:SSZ)
9. Make the data diverse and realistic - vary the values across rows
10. Ensure data quality is high - no placeholder text like "lorem ipsum" or "eos voluptate"

Return the data as a JSON object with a "rows" array containing EXACTLY %d row objects. Each row should be an object with column names as keys.
For text fields, use the key "text". For number fields, use "number". For boolean fields, use "boolean". For date fields, use "date" (ISO 8601 string).

Example format (showing the structure, but you must generate EXACTLY %d rows):
{
  "rows": [
    {
      "columnName1": {"text": "actual value"},
      "columnName2": {"number": 123},
      "columnName3": {"boolean": true},
      "columnName4": {"date": "2024-01-15T10:30:00Z"}
    }
    ... (continue until you have EXACTLY %d rows total)
  ]
}`, len(rowIDs), len(rowIDs), string(columnsJSON), len(rowIDs), len(rowIDs)-1, len(rowIDs)+1, len(rowIDs), len(rowIDs), len(rowIDs), len(rowIDs))

	// Call OpenAI
	responseText, err := s.openAIClient.GenerateContent(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("OpenAI API call failed: %w", err)
	}

	// Parse the response
	var response struct {
		Rows []map[string]interface{} `json:"rows"`
	}

	if err := json.Unmarshal([]byte(responseText), &response); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"response": responseText,
		}).Error("Failed to parse OpenAI response")
		return nil, fmt.Errorf("failed to parse OpenAI response: %w", err)
	}

	if len(response.Rows) == 0 {
		return nil, fmt.Errorf("OpenAI returned no rows")
	}

	// Log warning if OpenAI returned fewer rows than requested
	if len(response.Rows) < len(rowIDs) {
		s.logger.WithFields(ctx, map[string]interface{}{
			"requested_rows": len(rowIDs),
			"received_rows":  len(response.Rows),
		}).Warn("OpenAI returned fewer rows than requested, will use faker for remaining rows")
	}

	// Convert the response to CellData objects
	allCellData := make([]*models.CellData, 0, len(rowIDs)*len(table.Columns))

	for rowIdx, rowID := range rowIDs {
		var rowData map[string]interface{}

		// Use OpenAI data if available, otherwise use empty map (will generate with faker later)
		if rowIdx < len(response.Rows) {
			rowData = response.Rows[rowIdx]
		} else {
			// For rows beyond what OpenAI returned, use faker
			s.logger.WithFields(ctx, map[string]interface{}{
				"row_index": rowIdx,
			}).Debug("Using faker for row beyond OpenAI response")

			// Generate fake data for this row
			fake := faker.NewWithSeed(rand.NewSource(time.Now().UnixNano() + int64(rowIdx)))
			for _, column := range table.Columns {
				cellData := &models.CellData{
					RowID:            rowID,
					ColumnID:         column.ID,
					ProcessingStatus: "idle",
				}
				s.generateFakeData(fake, cellData, column.DataType, column.DataSemanticType)
				allCellData = append(allCellData, cellData)
			}
			continue
		}

		for _, column := range table.Columns {
			cellData := &models.CellData{
				RowID:            rowID,
				ColumnID:         column.ID,
				ProcessingStatus: "idle",
			}

			// Get the value for this column from the response
			if cellValue, ok := rowData[column.ColumnName]; ok {
				if cellMap, ok := cellValue.(map[string]interface{}); ok {
					// Extract value based on type
					if textVal, ok := cellMap["text"].(string); ok {
						cellData.ValueText = &textVal
					} else if numVal, ok := cellMap["number"].(float64); ok {
						cellData.ValueNumber = numVal
					} else if boolVal, ok := cellMap["boolean"].(bool); ok {
						cellData.ValueBoolean = &boolVal
					} else if dateStr, ok := cellMap["date"].(string); ok {
						// Parse ISO 8601 date
						parsedDate, err := time.Parse(time.RFC3339, dateStr)
						if err == nil {
							cellData.ValueDate = &parsedDate
						} else {
							// If parsing fails, try alternative format
							parsedDate, err = time.Parse("2006-01-02", dateStr)
							if err == nil {
								cellData.ValueDate = &parsedDate
							}
						}
					} else if jsonVal, ok := cellMap["json"]; ok {
						cellData.ValueJson = jsonVal
					}
				}
			}

			allCellData = append(allCellData, cellData)
		}
	}

	return allCellData, nil
}

// generateFakeData generates fake data based on dataType and dataSemanticType
func (s *service) generateFakeData(fake faker.Faker, cellData *models.CellData, dataType string, semanticType *string) {
	// If no semantic type, use basic data type
	if semanticType == nil || *semanticType == "" {
		s.generateByDataType(fake, cellData, dataType)
		return
	}

	// Generate based on semantic type
	switch *semanticType {
	// IDENTIFIERS & KEYS
	case "id":
		text := strconv.Itoa(fake.IntBetween(1000, 9999))
		cellData.ValueText = &text
	case "uuid":
		text := fake.UUID().V4()
		cellData.ValueText = &text
	case "externalId":
		text := fake.UUID().V4()
		cellData.ValueText = &text

	// PERSON - BASIC INFO
	case "firstName":
		text := fake.Person().FirstName()
		cellData.ValueText = &text
	case "lastName":
		text := fake.Person().LastName()
		cellData.ValueText = &text
	case "fullName":
		text := fake.Person().Name()
		cellData.ValueText = &text
	case "middleName":
		text := fake.Person().FirstName()
		cellData.ValueText = &text
	case "namePrefix":
		prefixes := []string{"Dr.", "Mr.", "Ms.", "Mrs.", "Prof."}
		text := prefixes[fake.IntBetween(0, len(prefixes)-1)]
		cellData.ValueText = &text
	case "nameSuffix":
		suffixes := []string{"Jr.", "Sr.", "III", "IV", "PhD"}
		text := suffixes[fake.IntBetween(0, len(suffixes)-1)]
		cellData.ValueText = &text

	// PERSON - CONTACT
	case "email", "workEmail", "personalEmail":
		text := fake.Internet().Email()
		cellData.ValueText = &text
	case "phone", "mobilePhone", "workPhone", "officePhone", "homePhone":
		text := fake.Phone().Number()
		cellData.ValueText = &text
	case "phoneExtension":
		text := strconv.Itoa(fake.IntBetween(100, 9999))
		cellData.ValueText = &text

	// PERSON - PROFESSIONAL
	case "jobTitle":
		text := fake.Person().TitleMale()
		cellData.ValueText = &text
	case "jobLevel":
		levels := []string{"Junior", "Mid-level", "Senior", "Lead", "Principal"}
		text := levels[fake.IntBetween(0, len(levels)-1)]
		cellData.ValueText = &text
	case "department":
		depts := []string{"Engineering", "Sales", "Marketing", "HR", "Finance", "Operations", "Product"}
		text := depts[fake.IntBetween(0, len(depts)-1)]
		cellData.ValueText = &text
	case "seniorityLevel":
		levels := []string{"C-Level", "VP", "Director", "Manager", "Individual Contributor"}
		text := levels[fake.IntBetween(0, len(levels)-1)]
		cellData.ValueText = &text
	case "employmentStatus":
		statuses := []string{"Full-time", "Part-time", "Contract", "Freelance"}
		text := statuses[fake.IntBetween(0, len(statuses)-1)]
		cellData.ValueText = &text
	case "yearsExperience":
		num := float64(fake.IntBetween(0, 30))
		cellData.ValueNumber = num
	case "startDate":
		date := fake.Time().TimeBetween(time.Now().AddDate(-5, 0, 0), time.Now())
		cellData.ValueDate = &date

	// PERSON - EDUCATION
	case "educationLevel":
		levels := []string{"High School", "Bachelor's", "Master's", "PhD", "Associate"}
		text := levels[fake.IntBetween(0, len(levels)-1)]
		cellData.ValueText = &text
	case "university":
		text := fake.Company().Name() + " University"
		cellData.ValueText = &text
	case "degree":
		degrees := []string{"BS", "BA", "MS", "MA", "MBA", "PhD"}
		text := degrees[fake.IntBetween(0, len(degrees)-1)]
		cellData.ValueText = &text
	case "fieldOfStudy":
		fields := []string{"Computer Science", "Business", "Engineering", "Psychology", "Marketing", "Finance"}
		text := fields[fake.IntBetween(0, len(fields)-1)]
		cellData.ValueText = &text
	case "graduationYear":
		year := fake.IntBetween(1990, 2024)
		text := strconv.Itoa(year)
		cellData.ValueText = &text
	case "certifications":
		certs := []string{"PMP", "AWS Certified", "CPA", "Six Sigma", "Scrum Master"}
		text := certs[fake.IntBetween(0, len(certs)-1)]
		cellData.ValueText = &text

	// PERSON - SOCIAL PROFILES
	case "linkedinProfileUrl":
		text := "https://linkedin.com/in/" + fake.Internet().User()
		cellData.ValueText = &text
	case "twitterUrl":
		text := "https://twitter.com/" + fake.Internet().User()
		cellData.ValueText = &text
	case "twitterHandle":
		text := "@" + fake.Internet().User()
		cellData.ValueText = &text
	case "facebookUrl":
		text := "https://facebook.com/" + fake.Internet().User()
		cellData.ValueText = &text
	case "instagramUrl":
		text := "https://instagram.com/" + fake.Internet().User()
		cellData.ValueText = &text
	case "instagramHandle":
		text := "@" + fake.Internet().User()
		cellData.ValueText = &text
	case "githubUrl":
		text := "https://github.com/" + fake.Internet().User()
		cellData.ValueText = &text
	case "githubUsername":
		text := fake.Internet().User()
		cellData.ValueText = &text
	case "youtubeUrl", "youtubeChannelUrl":
		text := "https://youtube.com/@" + fake.Internet().User()
		cellData.ValueText = &text
	case "tiktokUrl":
		text := "https://tiktok.com/@" + fake.Internet().User()
		cellData.ValueText = &text
	case "mediumUrl":
		text := "https://medium.com/@" + fake.Internet().User()
		cellData.ValueText = &text
	case "personalWebsite":
		text := "https://" + fake.Internet().Domain()
		cellData.ValueText = &text

	// COMPANY - BASIC INFO
	case "companyName":
		text := fake.Company().Name()
		cellData.ValueText = &text
	case "companyDomain":
		text := fake.Internet().Domain()
		cellData.ValueText = &text
	case "companyWebsite":
		text := "https://" + fake.Internet().Domain()
		cellData.ValueText = &text
	case "companyLinkedinUrl":
		text := "https://linkedin.com/company/" + strings.ToLower(strings.ReplaceAll(fake.Company().Name(), " ", "-"))
		cellData.ValueText = &text
	case "companyDescription":
		descriptions := []string{
			"Leading provider of cloud-based enterprise software solutions for modern businesses",
			"Innovative technology company specializing in AI-powered automation and analytics",
			"Global leader in digital transformation and consulting services for Fortune 500 companies",
			"Provider of cutting-edge cybersecurity solutions protecting enterprise clients worldwide",
			"SaaS platform helping businesses streamline operations and improve productivity",
			"Data analytics company empowering organizations with actionable insights and real-time reporting",
			"Mobile-first platform connecting consumers with local service providers in their area",
			"B2B marketplace revolutionizing procurement and supply chain management",
			"Developer tools and cloud infrastructure platform for modern software development teams",
			"Customer engagement platform powering personalized experiences for e-commerce businesses",
		}
		text := descriptions[fake.IntBetween(0, len(descriptions)-1)]
		cellData.ValueText = &text
	case "companyTagline":
		taglines := []string{
			"Empowering businesses through innovation",
			"Building the future of work",
			"Where technology meets human connection",
			"Simplifying complexity, amplifying results",
			"Data-driven decisions, delivered",
			"Your partner in digital transformation",
			"Making automation accessible to everyone",
			"Connecting people, powering progress",
			"Intelligence at scale",
			"The smarter way to grow your business",
		}
		text := taglines[fake.IntBetween(0, len(taglines)-1)]
		cellData.ValueText = &text

	// COMPANY - IDENTIFIERS
	case "stockTicker":
		// Generate realistic stock ticker symbols (2-5 uppercase letters)
		tickers := []string{"AAPL", "MSFT", "GOOGL", "AMZN", "META", "TSLA", "NVDA", "NFLX", "CRM", "ORCL", "IBM", "INTC", "AMD", "SHOP", "SQ", "PYPL"}
		text := tickers[fake.IntBetween(0, len(tickers)-1)]
		cellData.ValueText = &text
	case "dunsNumber":
		text := strconv.Itoa(fake.IntBetween(100000000, 999999999))
		cellData.ValueText = &text
	case "einTaxId":
		text := fmt.Sprintf("%02d-%07d", fake.IntBetween(10, 99), fake.IntBetween(1000000, 9999999))
		cellData.ValueText = &text
	case "vatNumber":
		text := "VAT" + strconv.Itoa(fake.IntBetween(100000000, 999999999))
		cellData.ValueText = &text
	case "companyRegistrationNumber":
		text := strconv.Itoa(fake.IntBetween(10000000, 99999999))
		cellData.ValueText = &text
	case "crunchbaseUrl":
		text := "https://crunchbase.com/organization/" + strings.ToLower(strings.ReplaceAll(fake.Company().Name(), " ", "-"))
		cellData.ValueText = &text

	// COMPANY - FIRMOGRAPHICS
	case "employeeCount":
		num := float64(fake.IntBetween(10, 10000))
		cellData.ValueNumber = num
	case "employeeRange":
		ranges := []string{"1-10", "11-50", "51-200", "201-500", "501-1000", "1001-5000", "5000+"}
		text := ranges[fake.IntBetween(0, len(ranges)-1)]
		cellData.ValueText = &text
	case "annualRevenue":
		num := float64(fake.IntBetween(100000, 100000000))
		cellData.ValueNumber = num
	case "revenueRange":
		ranges := []string{"$0-$1M", "$1M-$10M", "$10M-$50M", "$50M-$100M", "$100M-$500M", "$500M+"}
		text := ranges[fake.IntBetween(0, len(ranges)-1)]
		cellData.ValueText = &text
	case "companyIndustry", "industryVertical":
		industries := []string{"Technology", "Healthcare", "Finance", "Retail", "Manufacturing", "Education", "Real Estate"}
		text := industries[fake.IntBetween(0, len(industries)-1)]
		cellData.ValueText = &text
	case "naicsCode":
		text := strconv.Itoa(fake.IntBetween(100000, 999999))
		cellData.ValueText = &text
	case "sicCode":
		text := strconv.Itoa(fake.IntBetween(1000, 9999))
		cellData.ValueText = &text
	case "businessModel":
		models := []string{"B2B", "B2C", "B2B2C", "Marketplace", "SaaS"}
		text := models[fake.IntBetween(0, len(models)-1)]
		cellData.ValueText = &text
	case "companyType":
		types := []string{"Public", "Private", "Non-profit", "Government"}
		text := types[fake.IntBetween(0, len(types)-1)]
		cellData.ValueText = &text

	// COMPANY - FUNDING
	case "fundingStage":
		stages := []string{"Pre-seed", "Seed", "Series A", "Series B", "Series C", "IPO"}
		text := stages[fake.IntBetween(0, len(stages)-1)]
		cellData.ValueText = &text
	case "fundingAmount", "totalFunding":
		num := float64(fake.IntBetween(100000, 50000000))
		cellData.ValueNumber = num
	case "lastFundingDate":
		date := fake.Time().TimeBetween(time.Now().AddDate(-3, 0, 0), time.Now())
		cellData.ValueDate = &date
	case "investorNames":
		text := fake.Company().Name() + " Ventures"
		cellData.ValueText = &text

	// COMPANY - OPERATIONAL
	case "yearFounded", "companyFoundedYear":
		year := fake.IntBetween(1950, 2023)
		text := strconv.Itoa(year)
		cellData.ValueText = &text
	case "numberOfLocations":
		num := float64(fake.IntBetween(1, 50))
		cellData.ValueNumber = num
	case "headquartersLocation":
		text := fake.Address().City() + ", " + fake.Address().State()
		cellData.ValueText = &text
	case "technologiesUsed":
		techs := []string{"React", "Node.js", "Python", "AWS", "Kubernetes", "PostgreSQL"}
		text := techs[fake.IntBetween(0, len(techs)-1)]
		cellData.ValueText = &text

	// LOCATION - ADDRESS
	case "streetAddress", "addressLine1":
		text := fake.Address().StreetAddress()
		cellData.ValueText = &text
	case "addressLine2":
		text := fake.Address().SecondaryAddress()
		cellData.ValueText = &text
	case "city":
		text := fake.Address().City()
		cellData.ValueText = &text
	case "stateProvince":
		text := fake.Address().State()
		cellData.ValueText = &text
	case "postalCode":
		text := fake.Address().PostCode()
		cellData.ValueText = &text
	case "country":
		text := fake.Address().Country()
		cellData.ValueText = &text
	case "countryCode":
		text := fake.Address().CountryCode()
		cellData.ValueText = &text
	case "region":
		regions := []string{"APAC", "EMEA", "Americas", "LATAM"}
		text := regions[fake.IntBetween(0, len(regions)-1)]
		cellData.ValueText = &text
	case "metroArea":
		text := fake.Address().City() + " Metro Area"
		cellData.ValueText = &text
	case "timezone":
		timezones := []string{"America/New_York", "America/Los_Angeles", "Europe/London", "Asia/Tokyo"}
		text := timezones[fake.IntBetween(0, len(timezones)-1)]
		cellData.ValueText = &text
	case "latitude":
		num := fake.Address().Latitude()
		cellData.ValueNumber = num
	case "longitude":
		num := fake.Address().Longitude()
		cellData.ValueNumber = num

	// QUALIFICATION & SCORING
	case "leadScore", "fitScore", "engagementScore", "intentScore":
		num := float64(fake.IntBetween(0, 100))
		cellData.ValueNumber = num
	case "leadGrade":
		grades := []string{"A", "B", "C", "D", "F"}
		text := grades[fake.IntBetween(0, len(grades)-1)]
		cellData.ValueText = &text
	case "leadStatus":
		statuses := []string{"New", "Contacted", "Qualified", "Unqualified", "Converted"}
		text := statuses[fake.IntBetween(0, len(statuses)-1)]
		cellData.ValueText = &text
	case "lifecycleStage":
		stages := []string{"Subscriber", "Lead", "MQL", "SQL", "Opportunity", "Customer"}
		text := stages[fake.IntBetween(0, len(stages)-1)]
		cellData.ValueText = &text
	case "priorityLevel":
		levels := []string{"Low", "Medium", "High", "Critical"}
		text := levels[fake.IntBetween(0, len(levels)-1)]
		cellData.ValueText = &text

	// SALES & REVENUE
	case "dealValue", "contractValue", "annualContractValue", "lifetimeValue":
		num := float64(fake.IntBetween(1000, 100000))
		cellData.ValueNumber = num
	case "monthlyRecurringRevenue":
		num := float64(fake.IntBetween(100, 10000))
		cellData.ValueNumber = num
	case "annualRecurringRevenue":
		num := float64(fake.IntBetween(1000, 120000))
		cellData.ValueNumber = num
	case "paymentStatus":
		statuses := []string{"Paid", "Pending", "Overdue", "Failed"}
		text := statuses[fake.IntBetween(0, len(statuses)-1)]
		cellData.ValueText = &text
	case "subscriptionTier":
		tiers := []string{"Free", "Basic", "Pro", "Enterprise"}
		text := tiers[fake.IntBetween(0, len(tiers)-1)]
		cellData.ValueText = &text

	// CATEGORIZATION
	case "tags":
		tags := []string{"VIP", "Hot Lead", "Cold", "Churned", "Champion"}
		text := tags[fake.IntBetween(0, len(tags)-1)]
		cellData.ValueText = &text
	case "personaTag":
		personas := []string{"Decision Maker", "Influencer", "End User", "Blocker"}
		text := personas[fake.IntBetween(0, len(personas)-1)]
		cellData.ValueText = &text
	case "accountTier":
		tiers := []string{"Enterprise", "Mid-Market", "SMB", "Startup"}
		text := tiers[fake.IntBetween(0, len(tiers)-1)]
		cellData.ValueText = &text
	case "segment":
		segments := []string{"Enterprise", "SMB", "Consumer", "Government"}
		text := segments[fake.IntBetween(0, len(segments)-1)]
		cellData.ValueText = &text
	case "category":
		categories := []string{"Software", "Services", "Hardware", "Consulting"}
		text := categories[fake.IntBetween(0, len(categories)-1)]
		cellData.ValueText = &text
	case "productInterest":
		products := []string{"Product A", "Product B", "Product C", "Enterprise Suite"}
		text := products[fake.IntBetween(0, len(products)-1)]
		cellData.ValueText = &text
	case "useCase":
		useCases := []string{"Marketing Automation", "Sales Enablement", "Customer Support", "Analytics"}
		text := useCases[fake.IntBetween(0, len(useCases)-1)]
		cellData.ValueText = &text
	case "painPoints":
		pains := []string{"Inefficient processes", "Lack of integration", "High costs", "Poor user experience"}
		text := pains[fake.IntBetween(0, len(pains)-1)]
		cellData.ValueText = &text
	case "buyingStage":
		stages := []string{"Awareness", "Consideration", "Decision", "Purchase"}
		text := stages[fake.IntBetween(0, len(stages)-1)]
		cellData.ValueText = &text

	// DATES & TEMPORAL
	case "date", "datetime", "timestamp", "dateCreated", "dateModified", "dateContacted", "lastActivityDate":
		date := fake.Time().TimeBetween(time.Now().AddDate(-1, 0, 0), time.Now())
		cellData.ValueDate = &date
	case "dateConverted":
		date := fake.Time().TimeBetween(time.Now().AddDate(0, -6, 0), time.Now())
		cellData.ValueDate = &date
	case "contractStartDate":
		date := fake.Time().TimeBetween(time.Now().AddDate(-2, 0, 0), time.Now())
		cellData.ValueDate = &date
	case "contractEndDate", "renewalDate":
		date := fake.Time().TimeBetween(time.Now(), time.Now().AddDate(2, 0, 0))
		cellData.ValueDate = &date
	case "birthday", "anniversaryDate":
		date := fake.Time().TimeBetween(time.Now().AddDate(-50, 0, 0), time.Now().AddDate(-18, 0, 0))
		cellData.ValueDate = &date
	case "nextFollowUpDate":
		date := fake.Time().TimeBetween(time.Now(), time.Now().AddDate(0, 1, 0))
		cellData.ValueDate = &date

	// COMPLIANCE & PRIVACY
	case "gdprConsent", "marketingConsent", "emailOptIn", "smsOptIn":
		val := fake.Bool()
		cellData.ValueBoolean = &val
	case "doNotContact", "unsubscribed":
		val := fake.Bool()
		cellData.ValueBoolean = &val
	case "bounceStatus":
		statuses := []string{"None", "Soft Bounce", "Hard Bounce"}
		text := statuses[fake.IntBetween(0, len(statuses)-1)]
		cellData.ValueText = &text
	case "emailDeliverabilityStatus":
		statuses := []string{"Deliverable", "Undeliverable", "Risky", "Unknown"}
		text := statuses[fake.IntBetween(0, len(statuses)-1)]
		cellData.ValueText = &text
	case "dataSource":
		sources := []string{"Website", "Import", "API", "Manual Entry", "Third Party"}
		text := sources[fake.IntBetween(0, len(sources)-1)]
		cellData.ValueText = &text
	case "dataQualityScore":
		num := float64(fake.IntBetween(0, 100))
		cellData.ValueNumber = num

	// METRICS & MEASUREMENTS
	case "count":
		num := float64(fake.IntBetween(0, 1000))
		cellData.ValueNumber = num
	case "percentage":
		num := float64(fake.IntBetween(0, 100))
		cellData.ValueNumber = num
	case "currency":
		num := float64(fake.IntBetween(0, 100000))
		cellData.ValueNumber = num
	case "number", "decimal":
		num := float64(fake.IntBetween(0, 10000))
		cellData.ValueNumber = num
	case "boolean":
		val := fake.Bool()
		cellData.ValueBoolean = &val
	case "rating":
		num := float64(fake.IntBetween(1, 5))
		cellData.ValueNumber = num
	case "npsScore":
		num := float64(fake.IntBetween(0, 10))
		cellData.ValueNumber = num
	case "csatScore":
		num := float64(fake.IntBetween(1, 5))
		cellData.ValueNumber = num

	// TEXT & CONTENT
	case "text", "description", "notes", "summary", "comment":
		descriptions := []string{
			"Successfully completed the Q3 objectives ahead of schedule",
			"Follow up required on the customer feedback from last week",
			"Updated the project roadmap based on stakeholder input",
			"Meeting scheduled to discuss implementation strategy",
			"Reviewed and approved the final deliverables",
			"Action items identified during the team retrospective",
			"Documentation needs to be updated with latest changes",
			"Customer requested additional features for next release",
			"Performance metrics show significant improvement",
			"Waiting for approval from the product team",
		}
		text := descriptions[fake.IntBetween(0, len(descriptions)-1)]
		cellData.ValueText = &text
	case "bio":
		bios := []string{
			"Experienced software engineer with a passion for building scalable systems. Specializes in cloud architecture and distributed computing. Previously worked at leading tech companies.",
			"Marketing professional with 10+ years of experience in digital strategy and brand development. Led successful campaigns for Fortune 500 companies.",
			"Product manager focused on user experience and data-driven decision making. Background in both engineering and business strategy.",
			"Sales executive with proven track record in enterprise software. Expert in consultative selling and building long-term client relationships.",
			"Data scientist specializing in machine learning and predictive analytics. Published researcher with experience in healthcare and finance sectors.",
			"Creative director with award-winning portfolio in digital media. Passionate about storytelling and brand identity design.",
			"Operations leader skilled in process optimization and team building. Managed global teams across multiple time zones.",
			"Customer success manager dedicated to driving product adoption and client satisfaction. Strong background in SaaS and B2B relationships.",
		}
		text := bios[fake.IntBetween(0, len(bios)-1)]
		cellData.ValueText = &text
	case "messageBody":
		messages := []string{
			"Thanks for reaching out! I'd be happy to discuss this further. Let me know when you're available for a quick call.",
			"I've reviewed the proposal and have a few questions. Could we schedule a meeting to go over the details?",
			"Great work on the presentation! The team was really impressed with the insights you shared.",
			"Following up on our conversation from yesterday. Here are the next steps we discussed.",
			"I wanted to share some updates on the project timeline. We're making good progress and should be on track for the launch date.",
			"Could you please provide more information about the requirements? I want to make sure we're aligned on expectations.",
			"Thank you for your patience. I'll have the requested information ready by end of day tomorrow.",
			"Just checking in to see if you had any questions about the documentation I sent over last week.",
		}
		text := messages[fake.IntBetween(0, len(messages)-1)]
		cellData.ValueText = &text
	case "htmlContent":
		htmlContents := []string{
			"<p>Welcome to our platform! We're excited to have you here.</p>",
			"<h2>Product Features</h2><p>Our solution offers comprehensive analytics and reporting capabilities.</p>",
			"<p><strong>Important:</strong> Please review the updated terms of service.</p>",
			"<div><p>Thank you for your feedback. We've implemented the requested improvements.</p></div>",
			"<p>Join us for our upcoming webinar on <em>Digital Transformation Strategies</em>.</p>",
		}
		text := htmlContents[fake.IntBetween(0, len(htmlContents)-1)]
		cellData.ValueText = &text
	case "markdownContent":
		markdownContents := []string{
			"# Getting Started\n\nFollow these steps to set up your account and begin using the platform.",
			"## Release Notes\n\nVersion 2.0 includes improved performance and new collaboration features.",
			"# Project Overview\n\nThis document outlines the key objectives and deliverables for Q4.",
			"## Best Practices\n\nHere are some recommended approaches for optimizing your workflow.",
			"# Documentation\n\nComprehensive guide covering all features and API endpoints.",
		}
		text := markdownContents[fake.IntBetween(0, len(markdownContents)-1)]
		cellData.ValueText = &text
	case "jsonData":
		jsonOptions := []map[string]interface{}{
			{"status": "active", "count": 42, "type": "premium"},
			{"name": "Configuration", "enabled": true, "priority": "high"},
			{"category": "analytics", "value": 1250, "unit": "events"},
			{"version": "2.1.0", "stable": true, "release_date": "2024-01-15"},
			{"user_type": "enterprise", "features": []string{"api", "sso", "support"}, "tier": "gold"},
		}
		cellData.ValueJson = jsonOptions[fake.IntBetween(0, len(jsonOptions)-1)]
	case "xmlData":
		xmlContents := []string{
			"<response><status>success</status><code>200</code></response>",
			"<config><setting name=\"timeout\">30</setting><enabled>true</enabled></config>",
			"<user><id>12345</id><role>admin</role><active>true</active></user>",
			"<product><name>Enterprise Plan</name><price>99.00</price></product>",
		}
		text := xmlContents[fake.IntBetween(0, len(xmlContents)-1)]
		cellData.ValueText = &text
	case "csvData":
		csvContents := []string{
			"January,Revenue,45000",
			"Q1,Sales,125",
			"North America,Enterprise,Active",
			"Product A,Software,In Stock",
			"User123,Premium,Subscribed",
		}
		text := csvContents[fake.IntBetween(0, len(csvContents)-1)]
		cellData.ValueText = &text

	// FILES & MEDIA
	case "url":
		text := "https://" + fake.Internet().Domain() + "/" + fake.Internet().Slug()
		cellData.ValueText = &text
	case "imageUrl", "avatarUrl", "logoUrl":
		text := "https://picsum.photos/200/300?random=" + strconv.Itoa(fake.IntBetween(1, 1000))
		cellData.ValueText = &text
	case "videoUrl":
		text := "https://youtube.com/watch?v=" + fake.Hash().MD5()[:11]
		cellData.ValueText = &text
	case "documentUrl", "fileUrl":
		text := "https://" + fake.Internet().Domain() + "/files/" + fake.Hash().MD5() + ".pdf"
		cellData.ValueText = &text

	// OTHER
	case "ipAddress":
		text := fake.Internet().Ipv4()
		cellData.ValueText = &text
	case "userAgent":
		agents := []string{
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36",
			"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36",
		}
		text := agents[fake.IntBetween(0, len(agents)-1)]
		cellData.ValueText = &text
	case "referrerUrl":
		text := "https://" + fake.Internet().Domain()
		cellData.ValueText = &text
	case "utmSource":
		sources := []string{"google", "facebook", "twitter", "linkedin", "email"}
		text := sources[fake.IntBetween(0, len(sources)-1)]
		cellData.ValueText = &text
	case "utmMedium":
		mediums := []string{"cpc", "email", "social", "organic", "referral"}
		text := mediums[fake.IntBetween(0, len(mediums)-1)]
		cellData.ValueText = &text
	case "utmCampaign":
		campaigns := []string{
			"spring_sale_2024",
			"product_launch",
			"webinar_series",
			"holiday_promo",
			"new_feature_announcement",
			"customer_referral",
			"brand_awareness",
			"lead_generation",
			"retargeting_campaign",
			"newsletter_signup",
		}
		text := campaigns[fake.IntBetween(0, len(campaigns)-1)]
		cellData.ValueText = &text
	case "utmTerm":
		terms := []string{
			"enterprise software",
			"cloud computing",
			"data analytics",
			"project management",
			"crm solution",
			"automation tools",
			"business intelligence",
			"saas platform",
			"digital marketing",
			"customer success",
		}
		text := terms[fake.IntBetween(0, len(terms)-1)]
		cellData.ValueText = &text
	case "utmContent":
		contents := []string{
			"hero_banner",
			"sidebar_cta",
			"email_footer",
			"blog_post_inline",
			"landing_page_form",
			"video_thumbnail",
			"text_link",
			"button_primary",
			"header_nav",
			"popup_modal",
		}
		text := contents[fake.IntBetween(0, len(contents)-1)]
		cellData.ValueText = &text

	default:
		// Fallback to data type if semantic type not recognized
		s.generateByDataType(fake, cellData, dataType)
	}
}

// generateByDataType generates fake data based on data type only (when no semantic type is available)
func (s *service) generateByDataType(fake faker.Faker, cellData *models.CellData, dataType string) {
	switch dataType {
	case "text":
		// Use realistic sample text instead of lorem ipsum
		textSamples := []string{
			fake.Person().Name(),
			fake.Company().Name(),
			fake.Internet().Email(),
			fake.Address().City() + ", " + fake.Address().State(),
			fake.Phone().Number(),
			"Sample item " + strconv.Itoa(fake.IntBetween(1, 100)),
		}
		text := textSamples[fake.IntBetween(0, len(textSamples)-1)]
		cellData.ValueText = &text
	case "number":
		num := float64(fake.IntBetween(0, 10000))
		cellData.ValueNumber = num
	case "boolean":
		val := fake.Bool()
		cellData.ValueBoolean = &val
	case "date":
		date := fake.Time().TimeBetween(time.Now().AddDate(-1, 0, 0), time.Now())
		cellData.ValueDate = &date
	case "json":
		jsonMap := map[string]interface{}{
			"name":   fake.Person().Name(),
			"value":  fake.IntBetween(1, 100),
			"status": "active",
		}
		cellData.ValueJson = jsonMap
	default:
		// Default to person name for unknown types
		text := fake.Person().Name()
		cellData.ValueText = &text
	}
}

// SaveTableAsTemplate saves an existing table as a template
func (s *service) SaveTableAsTemplate(ctx context.Context, userID, workspaceID, organizationID, tableID string, req *requests.SaveTableAsTemplateRequest) (*responses.SaveTableAsTemplateResponse, error) {
	// Step 1: Fetch table with columns
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id": tableID,
		}).Error("Failed to get table instance")
		return nil, fmt.Errorf("failed to get table instance: %w", err)
	}

	if len(table.Columns) == 0 {
		return nil, fmt.Errorf("table has no columns to save as template")
	}

	// Check minimum action column requirement for milestone eligibility (at least 2 non-static columns)
	actionColumnCount := 0
	for _, col := range table.Columns {
		if col.ColumnType != "static" {
			actionColumnCount++
		}
	}

	// Step 2: Convert columns to Node structure (accountIds are cleared in converter)
	nodes, graphStructureJSON, err := s.convertTableToNodes(ctx, table)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id": tableID,
		}).Error("Failed to convert table to nodes")
		return nil, fmt.Errorf("failed to convert table to nodes: %w", err)
	}

	// Step 3: Marshal nodes to JSON
	nodesJSON, err := json.Marshal(nodes)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to marshal nodes to JSON")
		return nil, fmt.Errorf("failed to marshal nodes to JSON: %w", err)
	}

	// Step 4: Validate template structure
	if err := s.repo.ValidateTemplateOnSave(ctx, nodes); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id": tableID,
		}).Error("Template validation failed")
		return nil, fmt.Errorf("template validation failed: %w", err)
	}

	// Step 5: Determine if this is a system template (TexAu workspace)
	isSystemTemplate := s.config.TexauWorkspaceID != "" && workspaceID == s.config.TexauWorkspaceID

	// Step 6: Organization ID is already provided from middleware context

	// Step 7: Generate template key from name
	templateKey := generateTemplateKey(req.TemplateName)

	// Step 8: Build metadata object from request fields
	metadataMap := make(map[string]interface{})
	metadataMap["name"] = req.TemplateName
	if req.Description != nil {
		metadataMap["description"] = *req.Description
	}
	if req.Category != nil {
		metadataMap["category"] = *req.Category
	}
	if len(req.Tags) > 0 {
		metadataMap["tags"] = req.Tags
	}
	if req.UseCase != nil {
		metadataMap["use_case"] = *req.UseCase
	}
	metadataMap["is_public"] = false // Always false - templates are workspace-scoped, not public
	metadataMap["is_system_template"] = isSystemTemplate
	metadataMap["is_active"] = true

	metadataJSON := "{}"
	if bytes, err := json.Marshal(metadataMap); err == nil {
		metadataJSON = string(bytes)
	} else {
		s.logger.WithError(ctx, err).Warn("Failed to marshal metadata, using empty object")
	}

	// Step 9: Convert TargetPersona from request to JSONMap
	var targetPersonaMap models.JSONMap
	if req.TargetPersona != nil {
		targetPersonaMap = make(models.JSONMap)
		if req.TargetPersona.Goals != nil {
			targetPersonaMap["goals"] = *req.TargetPersona.Goals
		}
		if len(req.TargetPersona.Roles) > 0 {
			targetPersonaMap["roles"] = req.TargetPersona.Roles
		}
		if req.TargetPersona.Industry != nil {
			targetPersonaMap["industry"] = *req.TargetPersona.Industry
		}
	} else {
		targetPersonaMap = make(models.JSONMap)
	}

	// Step 10: Create TableTemplate record
	templateID := uuid.Must(uuid.NewV7()).String()
	now := time.Now()
	template := &models.TableTemplate{
		ID:                 templateID,
		TemplateKey:        templateKey,
		TemplateName:       req.TemplateName,
		Description:        req.Description,
		TargetPersona:      targetPersonaMap,
		Nodes:              string(nodesJSON),
		Metadata:           metadataJSON, // Now contains meaningful metadata
		GraphStructure:     graphStructureJSON,
		IsPublic:           false, // Always false - templates are workspace-scoped, not public
		IsSystemTemplate:   isSystemTemplate,
		IsActive:           true,
		IsDeleted:          false,
		DeletedAt:          nil,
		OrganizationID:     &organizationID,
		WorkspaceID:        &workspaceID,
		Category:           req.Category,
		Tags:               req.Tags,
		UseCase:            req.UseCase,
		Version:            1,
		UsageCount:         0,
		CreditCostEstimate: &table.CreditCostEstimate,
		CreatedByUserID:    &userID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	// Create the template in the database
	createdTemplateID, err := s.repo.CreateTableTemplate(ctx, template)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"template_name": req.TemplateName,
		}).Error("Failed to create template")
		return nil, fmt.Errorf("failed to create template: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"template_id":        createdTemplateID,
		"template_name":      req.TemplateName,
		"table_id":           tableID,
		"is_public":          false,
		"is_system_template": isSystemTemplate,
		"workspace_id":       workspaceID,
		"action_columns":     actionColumnCount,
	}).Info("Successfully saved table as template")

	// Track table saved as template event in PostHog (async)
	columnCount := len(table.Columns)
	isPublic := false // Templates are workspace-scoped, not public
	go func() {
		if err := s.TrackTableSavedAsTemplate(context.Background(), userID, workspaceID, tableID, createdTemplateID, req.TemplateName, columnCount, isPublic); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"user_id":      userID,
				"workspace_id": workspaceID,
				"table_id":     tableID,
				"template_id":  createdTemplateID,
			}).Warn("Failed to track table saved as template event")
		}
	}()

	// Check and award milestone only if table has at least 2 action columns
	if actionColumnCount >= 2 {
		go func() {
			bgCtx := context.Background()

			milestoneResult, err := s.CheckAndAwardMilestone(bgCtx, workspaceID, pb.MilestoneType_MILESTONE_TYPE_SAVE_TABLE_TEMPLATE.String(), nil)
			if err != nil {
				s.logger.WithError(bgCtx, err).Warn("Failed to check/award milestone for save template")
			} else if milestoneResult != nil && !milestoneResult.AlreadyAwarded {
				s.logger.Infof(bgCtx, "Milestone awarded: %s", milestoneResult.Message)
			}
		}()
	} else {
		s.logger.WithFields(ctx, map[string]interface{}{
			"action_columns": actionColumnCount,
			"required":       2,
		}).Debug("Skipping milestone check - table has less than 2 action columns")
	}

	return &responses.SaveTableAsTemplateResponse{
		TemplateID: createdTemplateID,
		Message:    "Table successfully saved as template",
	}, nil
}

// ==================== HELPER FUNCTIONS ====================

// parseYAMLToJSON parses YAML content and returns it as a map
func parseYAMLToJSON(yamlContent string) (map[string]interface{}, error) {
	var result map[string]interface{}
	err := yaml.Unmarshal([]byte(yamlContent), &result)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// generateTemplateKey generates template_key from template name
// Always appends a UUID fragment to ensure uniqueness
func generateTemplateKey(name string) string {
	// Convert to lowercase
	key := strings.ToLower(name)

	// Remove special characters except spaces and hyphens
	re := regexp.MustCompile(`[^a-z0-9\s-]+`)
	key = re.ReplaceAllString(key, "")

	// Replace spaces with hyphens
	key = strings.ReplaceAll(key, " ", "-")

	// Replace multiple hyphens with single hyphen
	re = regexp.MustCompile(`-+`)
	key = re.ReplaceAllString(key, "-")

	// Trim hyphens from start and end
	key = strings.Trim(key, "-")

	// Append UUID fragment to ensure uniqueness
	uuidFragment := uuid.New().String()[:8]
	return fmt.Sprintf("%s-%s", key, uuidFragment)
}

// getStringFromMap extracts a string value from a map with a default fallback
func getStringFromMap(m map[string]interface{}, key string, defaultValue string) string {
	if m == nil {
		return defaultValue
	}
	if val, ok := m[key].(string); ok {
		return val
	}
	return defaultValue
}

// getStringPtrFromMap extracts a string pointer from a map, returns nil if not found or empty
func getStringPtrFromMap(m map[string]interface{}, key string) *string {
	if m == nil {
		return nil
	}
	if val, ok := m[key].(string); ok && val != "" {
		return &val
	}
	return nil
}

// getBoolFromMap extracts a boolean value from a map with a default fallback
func getBoolFromMap(m map[string]interface{}, key string, defaultValue bool) bool {
	if m == nil {
		return defaultValue
	}
	if val, ok := m[key].(bool); ok {
		return val
	}
	return defaultValue
}

// getIntPtrFromMap extracts an int pointer from a map, returns nil if not found
func getIntPtrFromMap(m map[string]interface{}, key string) *int {
	if m == nil {
		return nil
	}
	// Handle both int and float64 (from JSON unmarshaling)
	switch v := m[key].(type) {
	case int:
		return &v
	case float64:
		intVal := int(v)
		return &intVal
	}
	return nil
}

// getStringArrayFromMap extracts a string array from a map
func getStringArrayFromMap(m map[string]interface{}, key string) []string {
	if m == nil {
		return []string{}
	}
	if val, ok := m[key].([]interface{}); ok {
		strArray := make([]string, 0, len(val))
		for _, item := range val {
			if str, ok := item.(string); ok {
				strArray = append(strArray, str)
			}
		}
		return strArray
	}
	return []string{}
}

// generateUILayoutFromYAML generates UI layout JSON from YAML content using the generator
func generateUILayoutFromYAML(yamlContent string) (string, error) {
	uiLayoutJSON, err := generator.GenerateFromYAML(yamlContent)
	if err != nil {
		return "", fmt.Errorf("failed to generate UI layout: %w", err)
	}
	return uiLayoutJSON, nil
}
