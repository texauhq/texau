package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// GetAllActions retrieves all actions with filtering and pagination.
// All actions are returned regardless of workspace entitlement;
// entitlement checks are performed at write-time (column creation, template clone).
func (s *service) GetAllActions(ctx context.Context, req *requests.GetActionsRequest) ([]models.ActionRegistry, int, error) {
	// Calculate skip
	skip := (req.Page - 1) * req.Limit

	actions, total, err := s.repo.GetActionsList(ctx, s.actionListFilters(ctx, req), req.Limit, skip, req.SortBy, req.SortOrder, selectActionListFields(req)...)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get actions")
		return nil, 0, backenderr.NewInternalError("Failed to get actions", err)
	}

	return actions, total, nil
}

// ActionListResult contains the primary search results plus optional fallback suggestions.
type ActionListResult struct {
	Actions   []models.ActionRegistry
	Suggested []models.ActionRegistry
	Total     int
}

// GetAllActionsWithSuggestions retrieves actions and, for an empty searched result,
// suggests the most-used actions that match the same non-search filters.
func (s *service) GetAllActionsWithSuggestions(ctx context.Context, req *requests.GetActionsRequest) (*ActionListResult, error) {
	skip := (req.Page - 1) * req.Limit
	filters := s.actionListFilters(ctx, req)
	selectFields := selectActionListFields(req)

	actions, total, err := s.repo.GetActionsList(ctx, filters, req.Limit, skip, req.SortBy, req.SortOrder, selectFields...)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get actions")
		return nil, backenderr.NewInternalError("Failed to get actions", err)
	}

	result := &ActionListResult{
		Actions:   actions,
		Suggested: []models.ActionRegistry{},
		Total:     total,
	}

	if req.Minimal || strings.TrimSpace(req.Search) == "" || total > 0 {
		return result, nil
	}

	suggestionFilters := cloneActionListFilters(filters)
	delete(suggestionFilters, "search")

	suggestedActions, _, err := s.repo.GetActionsList(ctx, suggestionFilters, 5, 0, "usageCount", "desc", selectFields...)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get suggested actions")
		return nil, backenderr.NewInternalError("Failed to get suggested actions", err)
	}

	result.Suggested = suggestedActions
	return result, nil
}

// actionListFilters adds the server rule to the request filters: actions of an OAuth app this
// server cannot connect (no client ID/secret) are not offered.
func (s *service) actionListFilters(ctx context.Context, req *requests.GetActionsRequest) map[string]interface{} {
	filters := buildActionListFilters(req)
	if ids := s.unconfiguredOAuthPackageIDs(ctx); len(ids) > 0 {
		filters["excludePackageIds"] = ids
	}
	return filters
}

func buildActionListFilters(req *requests.GetActionsRequest) map[string]interface{} {
	filters := make(map[string]interface{})
	if req.Search != "" {
		filters["search"] = req.Search
	}
	if req.PackageID != "" {
		filters["packageId"] = req.PackageID
	}
	if len(req.Categories) > 0 {
		filters["categories"] = req.Categories
	}
	if len(req.Tags) > 0 {
		filters["tags"] = req.Tags
	}
	if len(req.DataSemanticTypes) > 0 {
		filters["dataSemanticTypes"] = req.DataSemanticTypes
	}
	// True-only featured filter:
	// apply only when explicitly requested as true.
	if req.IsFeatured != nil && *req.IsFeatured {
		filters["isFeatured"] = true
	}
	// Always filter by isPublic = true (public actions only)
	isPublic := true
	filters["isPublic"] = &isPublic
	if req.IsActive != nil {
		filters["isActive"] = req.IsActive
	}
	if req.OutputsMultipleResults != nil {
		filters["outputsMultipleResults"] = req.OutputsMultipleResults
	}
	if req.CRMDirection != "" {
		filters["crmDirection"] = req.CRMDirection
	}

	return filters
}

func selectActionListFields(req *requests.GetActionsRequest) []string {
	if req.Minimal {
		// Only fetch id and displayName for minimal responses
		return []string{"id", "displayName"}
	}
	// If selectFields is empty, all fields will be fetched (default behavior)
	return nil
}

func cloneActionListFilters(filters map[string]interface{}) map[string]interface{} {
	clone := make(map[string]interface{}, len(filters))
	for key, value := range filters {
		clone[key] = value
	}
	return clone
}

// validateActionEntitlementCompatibility checks if an action's outbound sync requirements
// are compatible with the workspace's entitlement. Returns an error if the action requires
// two_way sync but the workspace only has one_way entitlement.
func (s *service) validateActionEntitlementCompatibility(ctx context.Context, workspaceID string, action *models.ActionRegistry) error {
	// Parse actionLabels first to check if action even has outboundSyncDirection
	var labels map[string]interface{}
	if err := json.Unmarshal(action.ActionLabels, &labels); err != nil {
		return nil
	}

	actionSyncDir, _ := labels["outboundSyncDirection"].(string)

	// If action doesn't have outboundSyncDirection set, no check needed
	if actionSyncDir == "" {
		return nil
	}

	// Action has outboundSyncDirection — fetch workspace entitlement to compare
	entitlement, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return backenderr.NewInternalError("Failed to verify workspace entitlement", err)
	}

	// If workspace has two_way, all actions are allowed
	if entitlement.OutboundSyncDirection == "two_way" {
		return nil
	}

	// For one_way workspaces, block two_way actions
	if actionSyncDir == "two_way" {
		return backenderr.NewForbiddenError("You don't have outbound CRM sync capability in your plan. Upgrade to get outbound CRM sync", nil)
	}

	return nil
}

// GetActionByID retrieves a single action by ID
func (s *service) GetActionByID(ctx context.Context, actionID string) (*models.ActionRegistry, error) {
	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get action by ID")
		return nil, backenderr.NewInternalError("Failed to get action by ID", err)
	}

	return action, nil
}

// RecommendColumns recommends table columns for action input parameters
// using lexical matching between parameter names and table column names.
func (s *service) RecommendColumns(ctx context.Context, actionID string, req *requests.RecommendColumnsRequest) (*responses.RecommendColumnsResponse, error) {
	// 1. Validate actionID, tableID, and workspaceID
	if actionID == "" {
		return nil, backenderr.NewValidationError("actionId is required", nil)
	}
	if req.TableID == "" {
		return nil, backenderr.NewValidationError("tableId is required", nil)
	}
	if req.WorkspaceID == "" {
		return nil, backenderr.NewValidationError("workspaceId is required", nil)
	}

	// 2. Load action + table context
	recCtx, err := s.loadRecommendationContext(ctx, actionID, req)
	if err != nil {
		return nil, err
	}

	// 3. Parse action input parameter schema
	params, err := s.parseInputParameters(ctx, recCtx.action.InputParameterSchema)
	if err != nil {
		return nil, err
	}

	if len(params) == 0 {
		return &responses.RecommendColumnsResponse{
			ActionID:   recCtx.action.ID,
			ActionName: recCtx.action.DisplayName,
			Mappings:   []responses.ParameterMapping{},
		}, nil
	}

	// 4. Score candidate matches
	paramMatches, allMatches := buildParameterMatches(params, recCtx.table.Columns)

	// 5. Assign unique primary columns across parameters
	primaryAssigned, usedColumns := assignUniquePrimaryMatches(allMatches)

	// 6. Build response mappings
	mappings := buildParameterMappings(params, paramMatches, primaryAssigned, usedColumns, recommendationTopK)

	// 7. Build and return response
	return &responses.RecommendColumnsResponse{
		ActionID:   recCtx.action.ID,
		ActionName: recCtx.action.DisplayName,
		Mappings:   mappings,
	}, nil
}

const (
	recommendationMatchThreshold = 0.3
	recommendationTopK           = 3
)

type recommendationContext struct {
	action *models.ActionRegistry
	table  *models.TableInstance
}

type parameterCandidate struct {
	name             string
	displayName      string
	dataSemanticType string
	isRequired       bool
}

type columnMatch struct {
	paramIndex int
	column     models.TableColumn
	nameScore  float64
	matchScore float64
}

func (s *service) loadRecommendationContext(ctx context.Context, actionID string, req *requests.RecommendColumnsRequest) (*recommendationContext, error) {
	if req.WorkspaceID == "" {
		return nil, backenderr.NewValidationError("workspaceId is required", nil)
	}

	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		if err.Error() == "action not found" {
			return nil, backenderr.NewNotFoundError("action not found")
		}
		s.logger.WithError(ctx, err).Error("Failed to get action by ID")
		return nil, backenderr.NewInternalError("Failed to get action", err)
	}

	table, err := s.repo.GetTableByIDWithColumns(ctx, req.TableID, req.WorkspaceID)
	if err != nil {
		if err.Error() == "table not found" {
			return nil, backenderr.NewNotFoundError("table not found")
		}
		s.logger.WithError(ctx, err).Error("Failed to get table with columns")
		return nil, backenderr.NewInternalError("Failed to get table", err)
	}

	return &recommendationContext{
		action: action,
		table:  table,
	}, nil
}

func (s *service) parseInputParameters(ctx context.Context, inputParameterSchema models.JSONBRaw) ([]parameterCandidate, error) {
	if len(inputParameterSchema) == 0 {
		return []parameterCandidate{}, nil
	}

	var rawParams []map[string]interface{}
	if err := json.Unmarshal(inputParameterSchema, &rawParams); err != nil {
		// Try double-encoded JSON string
		var schemaString string
		if err2 := json.Unmarshal(inputParameterSchema, &schemaString); err2 == nil {
			if err3 := json.Unmarshal([]byte(schemaString), &rawParams); err3 != nil {
				s.logger.WithError(ctx, err3).Error("Failed to parse input parameter schema")
				return nil, backenderr.NewValidationError("failed to parse input parameter schema", nil)
			}
		} else {
			s.logger.WithError(ctx, err).Error("Failed to parse input parameter schema")
			return nil, backenderr.NewValidationError("failed to parse input parameter schema", nil)
		}
	}

	params := make([]parameterCandidate, 0, len(rawParams))
	for _, rawParam := range rawParams {
		name, ok := rawParam["name"].(string)
		if !ok || name == "" {
			continue
		}

		displayName, _ := rawParam["displayName"].(string)
		if displayName == "" {
			displayName = name
		}

		dataSemanticType, _ := rawParam["dataSemanticType"].(string)
		optional, _ := rawParam["optional"].(bool)

		params = append(params, parameterCandidate{
			name:             name,
			displayName:      displayName,
			dataSemanticType: dataSemanticType,
			isRequired:       !optional,
		})
	}

	return params, nil
}

func buildParameterMatches(params []parameterCandidate, columns []models.TableColumn) ([][]columnMatch, []columnMatch) {
	paramMatches := make([][]columnMatch, 0, len(params))
	allMatches := make([]columnMatch, 0)

	for paramIndex, param := range params {
		matches := make([]columnMatch, 0)
		for _, column := range columns {
			nameScore := calculateColumnNameScore(param.displayName, column.DisplayName)
			matchScore := nameScore

			if matchScore >= recommendationMatchThreshold {
				match := columnMatch{
					paramIndex: paramIndex,
					column:     column,
					nameScore:  nameScore,
					matchScore: matchScore,
				}
				matches = append(matches, match)
				allMatches = append(allMatches, match)
			}
		}

		sortCandidateMatches(matches)
		paramMatches = append(paramMatches, matches)
	}

	return paramMatches, allMatches
}

func sortCandidateMatches(matches []columnMatch) {
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].matchScore != matches[j].matchScore {
			return matches[i].matchScore > matches[j].matchScore
		}
		if matches[i].nameScore != matches[j].nameScore {
			return matches[i].nameScore > matches[j].nameScore
		}
		if matches[i].column.DisplayName != matches[j].column.DisplayName {
			return matches[i].column.DisplayName < matches[j].column.DisplayName
		}
		return matches[i].column.ID < matches[j].column.ID
	})
}

func sortGlobalCandidates(matches []columnMatch) {
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].matchScore != matches[j].matchScore {
			return matches[i].matchScore > matches[j].matchScore
		}
		if matches[i].nameScore != matches[j].nameScore {
			return matches[i].nameScore > matches[j].nameScore
		}
		if matches[i].paramIndex != matches[j].paramIndex {
			return matches[i].paramIndex < matches[j].paramIndex
		}
		if matches[i].column.DisplayName != matches[j].column.DisplayName {
			return matches[i].column.DisplayName < matches[j].column.DisplayName
		}
		return matches[i].column.ID < matches[j].column.ID
	})
}

func assignUniquePrimaryMatches(allMatches []columnMatch) (map[int]columnMatch, map[string]struct{}) {
	sortGlobalCandidates(allMatches)

	usedColumns := make(map[string]struct{})
	primaryAssigned := make(map[int]columnMatch)

	for _, candidate := range allMatches {
		if _, hasPrimary := primaryAssigned[candidate.paramIndex]; hasPrimary {
			continue
		}
		if _, columnUsed := usedColumns[candidate.column.ID]; columnUsed {
			continue
		}

		primaryAssigned[candidate.paramIndex] = candidate
		usedColumns[candidate.column.ID] = struct{}{}
	}

	return primaryAssigned, usedColumns
}

func buildParameterMappings(
	params []parameterCandidate,
	paramMatches [][]columnMatch,
	primaryAssigned map[int]columnMatch,
	usedColumns map[string]struct{},
	topK int,
) []responses.ParameterMapping {
	mappings := make([]responses.ParameterMapping, 0, len(params))

	for paramIndex, param := range params {
		recommendedColumns := make([]responses.RecommendedColumn, 0, topK)

		addRecommendation := func(match columnMatch) {
			recommendedColumns = append(recommendedColumns, toRecommendedColumn(match))
			usedColumns[match.column.ID] = struct{}{}
		}

		if primary, ok := primaryAssigned[paramIndex]; ok {
			addRecommendation(primary)
		}

		for _, match := range paramMatches[paramIndex] {
			if len(recommendedColumns) >= topK {
				break
			}
			if _, exists := usedColumns[match.column.ID]; exists {
				continue
			}
			addRecommendation(match)
		}

		mappings = append(mappings, responses.ParameterMapping{
			InputParameterName:        param.name,
			InputParameterDisplayName: param.displayName,
			RequiredSemanticType:      param.dataSemanticType,
			IsRequired:                param.isRequired,
			RecommendedColumns:        recommendedColumns,
		})
	}

	return mappings
}

func toRecommendedColumn(match columnMatch) responses.RecommendedColumn {
	return responses.RecommendedColumn{
		ColumnID:            match.column.ID,
		ColumnName:          match.column.ColumnName,
		DisplayName:         match.column.DisplayName,
		CurrentSemanticType: match.column.DataSemanticType,
		MatchScore:          match.matchScore,
		// Kept for response compatibility. Matching is lexical-only now.
		SemanticTypeMatch: false,
		NameScore:         match.nameScore,
	}
}

// GetChoices calls the workflow service to fetch choices for a dynamic_select parameter.
// accountID, when given, must be a connection the workspace may use; the workflow service
// checks the same binding again before it reads the connection's credentials.
func (s *service) GetChoices(ctx context.Context, workspaceID, actionID, paramName, accountID string) ([]byte, error) {
	if err := s.requireAccountInWorkspace(ctx, workspaceID, &accountID); err != nil {
		return nil, err
	}

	// Build URL for workflow service
	baseURL := fmt.Sprintf("%s/workflow/actions/%s/input-parameters/%s/choices", s.config.WorkflowServiceURL, url.PathEscape(actionID), url.PathEscape(paramName))

	// Add query parameter (only if accountID is provided)
	u, err := url.Parse(baseURL)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse workflow service URL")
		return nil, backenderr.NewInternalError("Failed to parse workflow service URL", err)
	}

	if accountID != "" {
		q := u.Query()
		q.Set("accountId", accountID)
		q.Set("workspaceId", workspaceID)
		u.RawQuery = q.Encode()
	}
	fullURL := u.String()

	s.logger.WithFields(ctx, map[string]interface{}{
		"action_id":    actionID,
		"param_name":   paramName,
		"account_id":   accountID,
		"workflow_url": fullURL,
	}).Info("Calling workflow service for choices")

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create GetChoices HTTP request")
		return nil, backenderr.NewInternalError("Failed to create GetChoices HTTP request", err)
	}

	// Set headers
	httpReq.Header.Set("Content-Type", "application/json")
	if s.config.GRPCSharedSecret != "" {
		httpReq.Header.Set("X-TexAu-Internal-Secret", s.config.GRPCSharedSecret)
	}

	// Make HTTP request
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to call workflow service")
		return nil, backenderr.NewInternalError("Workflow service request failed", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to read workflow service response")
		return nil, backenderr.NewInternalError("Failed to read workflow service response", err)
	}

	// Check for HTTP errors
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
			"response":    string(body),
		}).Error("Workflow service returned non-2xx status")
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = fmt.Sprintf("workflow service returned status %d", resp.StatusCode)
		}
		switch resp.StatusCode {
		case http.StatusBadRequest:
			return nil, backenderr.NewValidationError(msg, nil)
		case http.StatusUnauthorized:
			return nil, backenderr.NewUnauthorizedError(msg)
		case http.StatusForbidden:
			return nil, backenderr.NewForbiddenError(msg, nil)
		case http.StatusNotFound:
			return nil, backenderr.NewNotFoundError(msg)
		case http.StatusConflict:
			return nil, backenderr.NewConflictError(msg, nil)
		default:
			if resp.StatusCode >= 400 && resp.StatusCode < 500 {
				return nil, backenderr.NewValidationError(msg, nil)
			}
			return nil, backenderr.NewInternalError(fmt.Sprintf("workflow service returned status %d", resp.StatusCode), nil)
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"status_code": resp.StatusCode,
		"body_length": len(body),
	}).Info("Successfully received choices from workflow service")

	return body, nil
}
