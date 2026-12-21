package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/ohler55/ojg/jp"
	"github.com/ohler55/ojg/oj"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	procengine "github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// ChoicesHandler handles requests for fetching choices for dynamic_select input parameters
type ChoicesHandler struct {
	logger               *clients.Logger
	dataManager          data.Manager
	secretsManagerClient secretsmanager.Client
	credentialsHelper    *engines.CredentialsHelper
	authHelper           *utils.AuthHelper
	httpHelper           *utils.HTTPHelper
	httpClient           *http.Client
	internalHTTPClient   *http.Client
	internalSecret       string
	config               *entities.Config
	composioClient       composio.Client
	// composioExecutor (optional) applies the monthly fair-use cap to Composio calls; when nil
	// (Composio disabled / tests) calls go straight to composioClient.
	composioExecutor *procengine.ComposioExecutor
}

// maxChoicesResponseBytes caps provider responses read into memory.
const maxChoicesResponseBytes = 5 << 20

// NewChoicesHandler creates a new choices handler
func NewChoicesHandler(
	logger *clients.Logger,
	dataManager data.Manager,
	secretsManagerClient secretsmanager.Client,
	config *entities.Config,
	composioClient composio.Client,
	composioExecutor *procengine.ComposioExecutor,
) *ChoicesHandler {
	httpClient := engines.NewCatalogHTTPClient(60*time.Second, config)
	internalSecret := ""
	if config != nil {
		internalSecret = config.GRPCSharedSecret
	}
	authHelper := utils.NewAuthHelper(logger, httpClient)
	credentialsHelper := engines.NewCredentialsHelper(dataManager, secretsManagerClient, logger, config)
	authHelper.SetCredentialsUpdater(credentialsHelper)
	httpHelper := utils.NewHTTPHelper(logger, authHelper)
	if config != nil {
		httpHelper.ConfigureInternalBackend(config.GRPCSharedSecret, config.BackendGRPCAddress)
		httpHelper.ConfigureInternalBackendOrigin(config.WebhookBaseURL)
	}
	return &ChoicesHandler{
		logger:               logger,
		dataManager:          dataManager,
		secretsManagerClient: secretsManagerClient,
		credentialsHelper:    credentialsHelper,
		authHelper:           authHelper,
		httpHelper:           httpHelper,
		httpClient:           httpClient,
		internalHTTPClient: &http.Client{
			Timeout:       60 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		internalSecret:   internalSecret,
		config:           config,
		composioClient:   composioClient,
		composioExecutor: composioExecutor,
	}
}

// Handle processes GET /workflow/actions/:actionId/input-parameters/:paramName/choices
func (h *ChoicesHandler) Handle(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	// Parse path: /workflow/actions/:actionId/input-parameters/:paramName/choices
	path := r.URL.Path
	path = strings.TrimPrefix(path, "/workflow/actions/")
	parts := strings.Split(path, "/")

	if len(parts) < 4 || parts[0] == "" || parts[1] != "input-parameters" || parts[2] == "" || parts[3] != "choices" {
		h.sendErrorResponse(ctx, w, http.StatusBadRequest, "invalid path format. Expected: /workflow/actions/:actionId/input-parameters/:paramName/choices")
		return
	}

	actionID := parts[0]
	paramName := parts[2]

	// Parse query: accountId (optional - only needed if action requires auth)
	accountID := r.URL.Query().Get("accountId")
	// workspaceId is set by the backend from the caller's validated workspace. The
	// connection must belong to it before its credentials are read.
	workspaceID := r.URL.Query().Get("workspaceId")

	h.logger.WithFields(ctx, map[string]interface{}{
		"action_id":    actionID,
		"param_name":   paramName,
		"account_id":   accountID,
		"workspace_id": workspaceID,
	}).Info("Fetching choices for dynamic_select parameter")

	// Step 1: Load param action from registry
	paramAction, err := h.dataManager.GetActionRegistryFromDB(ctx, actionID)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_id": actionID,
		}).Error("Failed to load param action from registry")
		h.sendErrorResponse(ctx, w, http.StatusNotFound, fmt.Sprintf("action not found: %s", actionID))
		return
	}

	// Step 2: Parse inputParameterSchema and find param
	var inputParams []map[string]interface{}
	if err := json.Unmarshal([]byte(paramAction.InputParameterSchema), &inputParams); err != nil {
		h.logger.WithError(ctx, err).Error("Failed to parse input parameter schema")
		h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to parse input parameter schema")
		return
	}

	var param map[string]interface{}
	for _, p := range inputParams {
		if name, ok := p["name"].(string); ok && name == paramName {
			param = p
			break
		}
	}

	if param == nil {
		h.sendErrorResponse(ctx, w, http.StatusNotFound, fmt.Sprintf("parameter '%s' not found in action schema", paramName))
		return
	}

	// Step 3: Check type is dynamic_select
	paramType, _ := param["type"].(string)
	if paramType != "dynamic_select" {
		h.sendErrorResponse(ctx, w, http.StatusBadRequest, fmt.Sprintf("parameter '%s' is not of type 'dynamic_select' (got: %s)", paramName, paramType))
		return
	}

	// Step 4: Read selectConfig
	selectConfigRaw, ok := param["selectConfig"]
	if !ok {
		h.sendErrorResponse(ctx, w, http.StatusBadRequest, fmt.Sprintf("parameter '%s' missing selectConfig", paramName))
		return
	}

	selectConfig, ok := selectConfigRaw.(map[string]interface{})
	if !ok {
		h.sendErrorResponse(ctx, w, http.StatusBadRequest, fmt.Sprintf("parameter '%s' selectConfig must be an object", paramName))
		return
	}

	choicesActionID, _ := selectConfig["actionId"].(string)
	valuePathOrName, _ := selectConfig["valuePath"].(string)
	labelPathOrName, _ := selectConfig["labelPath"].(string)

	if choicesActionID == "" || valuePathOrName == "" || labelPathOrName == "" {
		h.sendErrorResponse(ctx, w, http.StatusBadRequest, fmt.Sprintf("parameter '%s' selectConfig missing required fields: actionId, valuePath, or labelPath", paramName))
		return
	}

	// Step 5: Load choices action from registry
	choicesAction, err := h.dataManager.GetActionRegistryFromDB(ctx, choicesActionID)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"choices_action_id": choicesActionID,
		}).Error("Failed to load choices action from registry")
		h.sendErrorResponse(ctx, w, http.StatusNotFound, fmt.Sprintf("choices action not found: %s", choicesActionID))
		return
	}

	// Step 5a: Parse OutputParameterSchema and create lookup map (name -> outputPath)
	outputPathLookup := make(map[string]string)
	if choicesAction.OutputParameterSchema != "" {
		var outputParams []map[string]interface{}
		if err := json.Unmarshal([]byte(choicesAction.OutputParameterSchema), &outputParams); err == nil {
			for _, param := range outputParams {
				if name, ok := param["name"].(string); ok {
					if outputPath, ok := param["outputPath"].(string); ok && outputPath != "" {
						outputPathLookup[name] = outputPath
					}
				}
			}
		}
	}

	// Step 5b: Resolve valuePath and labelPath - check if they're names in OutputParameterSchema first
	// If found, use the outputPath from schema; otherwise, treat as direct JSONPath (backward compatibility)
	valuePath := valuePathOrName
	if resolvedPath, found := outputPathLookup[valuePathOrName]; found {
		valuePath = resolvedPath
		h.logger.WithFields(ctx, map[string]interface{}{
			"value_name":    valuePathOrName,
			"resolved_path": valuePath,
		}).Debug("Resolved valuePath from OutputParameterSchema")
	}

	labelPath := labelPathOrName
	if resolvedPath, found := outputPathLookup[labelPathOrName]; found {
		labelPath = resolvedPath
		h.logger.WithFields(ctx, map[string]interface{}{
			"label_name":    labelPathOrName,
			"resolved_path": labelPath,
		}).Debug("Resolved labelPath from OutputParameterSchema")
	}

	// Step 6: Load action package for auth config
	actionPackage, err := h.dataManager.GetActionPackageFromDB(ctx, choicesAction.PackageID)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_id": choicesAction.PackageID,
		}).Error("Failed to load action package")
		h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to load action package")
		return
	}

	// Step 7: Parse actionConfig and authConfig
	var actionConfig map[string]interface{}
	if choicesAction.ActionConfig != nil && *choicesAction.ActionConfig != "" {
		if err := json.Unmarshal([]byte(*choicesAction.ActionConfig), &actionConfig); err != nil {
			h.logger.WithError(ctx, err).Error("Failed to parse action config")
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to parse action config")
			return
		}
	}

	var authConfig map[string]interface{}
	if actionPackage.AuthConfig != "" {
		if err := json.Unmarshal([]byte(actionPackage.AuthConfig), &authConfig); err != nil {
			h.logger.WithError(ctx, err).Error("Failed to parse auth config")
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to parse auth config")
			return
		}
	}

	// Step 8: Get credentials and handle OAuth2
	authType := utils.GetString(authConfig, "type")
	var authCredentials map[string]interface{}

	if authType != "none" {
		if accountID == "" {
			// Auth is required but accountId not provided
			h.logger.WithFields(ctx, map[string]interface{}{
				"auth_type": authType,
			}).Warn("Auth required but accountId not provided")
			h.sendErrorResponse(ctx, w, http.StatusBadRequest, "accountId is required when action requires authentication")
			return
		}
		if workspaceID == "" {
			h.sendErrorResponse(ctx, w, http.StatusBadRequest, "workspaceId is required when action requires authentication")
			return
		}

		if choicesAction.PackageID == "" {
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "choices action has no package")
			return
		}
		creds, err := h.credentialsHelper.GetCredentials(ctx, workspaceID, accountID, choicesAction.PackageID, authType, authConfig)
		if err != nil {
			h.logger.WithError(ctx, err).Warn("Failed to get credentials")
			h.sendErrorResponse(ctx, w, http.StatusUnauthorized, fmt.Sprintf("failed to get credentials: %v", err))
			return
		}
		if creds == nil {
			h.logger.WithFields(ctx, map[string]interface{}{
				"account_id": accountID,
			}).Error("Credentials not found")
			h.sendErrorResponse(ctx, w, http.StatusUnauthorized, "credentials not found")
			return
		}
		authCredentials = creds

		// Handle OAuth2 token generation
		if authType == "oauth2" {
			token, err := h.authHelper.GetOAuth2Token(ctx, accountID, authConfig, authCredentials)
			if err != nil {
				h.logger.WithError(ctx, err).Error("Failed to get OAuth2 token")
				h.sendErrorResponse(ctx, w, http.StatusUnauthorized, fmt.Sprintf("failed to get OAuth2 token: %v", err))
				return
			}
			authCredentials["Authorization"] = "Bearer " + token
		}
	}

	// Step 9: Perform template substitution and remove unreplaced optional placeholders
	// Parse input parameter schema to get optional fields, defaults, types, and transforms
	var optionalFields map[string]bool
	var defaultValues map[string]interface{}
	var variableTypes map[string]string
	var transformMap map[string][]interface{}
	if choicesAction.InputParameterSchema != "" {
		schema, warnings, err := utils.ParseInputParameterSchema(choicesAction.InputParameterSchema)
		if err != nil {
			h.logger.WithError(ctx, err).Warn("Failed to parse input parameter schema for choices action")
		} else {
			for _, w := range warnings {
				h.logger.WithFields(ctx, map[string]interface{}{"warning": w}).Warn("Input parameter schema warning")
			}
			optionalFields = schema.OptionalFields()
		}
		defaultValues = utils.BuildInputDefaultsFromSchema(choicesAction.InputParameterSchema, h.logger, ctx)
		variableTypes = utils.BuildVariableTypesFromSchema(choicesAction.InputParameterSchema, h.logger, ctx)
		transformMap = utils.BuildTransformMapFromSchema(choicesAction.InputParameterSchema, h.logger, ctx)
	}

	// Choices only fetch the first page. The row executor normally supplies these
	// placeholders, but it does not run when a user opens a dropdown.
	if paging, _ := entities.ParsePaginationConfig(choicesAction.ActionConfig); paging != nil {
		firstPage := map[string]any{"offset": 0, "page": 1}
		if paging.ZeroBasedIndex {
			firstPage["page"] = 0
		}
		if paging.PageSize > 0 {
			firstPage["limit"] = paging.PageSize
		}
		maps.Copy(firstPage, defaultValues)
		defaultValues = firstPage
		if optionalFields == nil {
			optionalFields = make(map[string]bool)
		}
		optionalFields["after"], optionalFields["cursor"] = true, true
	}

	// Create empty execution request (no row data for choices API)
	emptyReq := &utils.ExecutionRequest{}

	// Build substitution options
	subOpts := utils.SubstitutionOptions{
		InputMappingMode: utils.InputMappingModeDirect,
		OptionalFields:   optionalFields,
		DefaultValues:    defaultValues,
		VariableTypes:    variableTypes,
		TransformMap:     transformMap,
	}

	// Substitute URL
	// Zoho: the data-center host comes from the connection, not from inputs.
	urlStr, err := utils.ResolveDataCenterURL(utils.GetString(actionConfig, "url"), authCredentials)
	if err != nil {
		h.sendErrorResponse(ctx, w, http.StatusBadRequest, err.Error())
		return
	}
	if urlStr != "" {
		urlStr, _ = utils.SubstituteString(urlStr, emptyReq, subOpts)
	}

	// Substitute query parameters and remove unreplaced optional ones
	queryParams := make(map[string]string)
	if queryMap, ok := actionConfig["query"].(map[string]interface{}); ok {
		substitutedQuery, _ := utils.SubstituteMap(queryMap, emptyReq, subOpts)
		queryParams = substitutedMapToStringMap(substitutedQuery)
	}

	// Substitute headers and remove unreplaced optional ones
	headers := make(map[string]string)
	if headerMap, ok := actionConfig["headers"].(map[string]interface{}); ok {
		substitutedHeaders, _ := utils.SubstituteMap(headerMap, emptyReq, subOpts)
		headers = substitutedMapToStringMap(substitutedHeaders)
	}

	// Substitute body if present
	var bodyBytes []byte
	if actionConfig["body"] != nil {
		var substitutedBody interface{}
		emptyBody := []byte("{}")
		switch body := actionConfig["body"].(type) {
		case map[string]interface{}:
			substitutedBody, _ = utils.SubstituteMap(body, emptyReq, subOpts)
		case []interface{}:
			emptyBody = []byte("[]")
			substitutedBody, _ = utils.SubstituteArray(body, emptyReq, subOpts)
		default:
			substitutedBody = body
		}

		substitutedBody = utils.PruneNilAndEmpty(substitutedBody)
		if substitutedBody != nil {
			var err error
			bodyBytes, err = json.Marshal(substitutedBody)
			if err != nil {
				h.logger.WithError(ctx, err).Error("Failed to marshal substituted body")
				h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to process body")
				return
			}
		} else {
			bodyBytes = emptyBody
		}
	}

	// Step 10-12: Execute request (Composio tool/proxy vs direct HTTP) and parse JSON response
	var responseJSON interface{}

	isComposio := strings.EqualFold(strings.TrimSpace(authType), "composio") ||
		strings.EqualFold(strings.TrimSpace(utils.GetString(authCredentials, "auth_type")), "composio") ||
		strings.EqualFold(strings.TrimSpace(utils.GetString(actionConfig, "provider")), "composio")

	if isComposio {
		var ok bool
		responseJSON, ok = h.executeComposioChoices(
			ctx,
			w,
			choicesAction,
			actionConfig,
			authCredentials,
			emptyReq,
			subOpts,
			queryParams,
			headers,
			workspaceID,
		)
		if !ok {
			return
		}
	} else {
		// Step 10: Build HTTP request with substituted values
		httpReq, err := h.httpHelper.BuildHTTPRequest(ctx, utils.BuildHTTPRequestOptions{
			PackageID:       actionPackage.ID,
			URL:             urlStr,
			Method:          utils.GetString(actionConfig, "method"),
			QueryParams:     queryParams,
			Headers:         headers,
			BodyBytes:       bodyBytes,
			AuthConfig:      authConfig,
			AuthCredentials: authCredentials,
			AllowedHosts:    utils.ExtractPackageAllowedHosts(actionPackage.TestConfig, actionPackage.AuthConfig),
			UseURLParse:     true, // Use url.Parse for robust query building (automatically handles URL escaping)
		})
		if err != nil {
			h.logger.WithError(ctx, err).Error("Failed to build HTTP request")
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, fmt.Sprintf("failed to build request: %v", err))
			return
		}

		// Step 11: Execute request
		resp, err := h.clientFor(httpReq).Do(httpReq)
		if err != nil {
			h.logger.WithError(ctx, err).Error("Failed to execute HTTP request")
			h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("failed to execute request: %v", err))
			return
		}
		defer func() {
			_ = resp.Body.Close()
		}()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			errBodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxChoicesResponseBytes))
			h.logger.WithFields(ctx, map[string]interface{}{
				"status_code": resp.StatusCode,
				"response":    redact.Reply(resp.StatusCode, errBodyBytes, 500),
			}).Error("Choices API returned non-2xx status")
			h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("choices API returned status %d", resp.StatusCode))
			return
		}

		// Step 12: Parse response
		responseBody, err := io.ReadAll(io.LimitReader(resp.Body, maxChoicesResponseBytes))
		if err != nil {
			h.logger.WithError(ctx, err).Error("Failed to read response body")
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to read response")
			return
		}

		responseJSON, err = oj.Parse(responseBody)
		if err != nil {
			h.logger.WithError(ctx, err).Error("Failed to parse response as JSON")
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to parse response as JSON")
			return
		}
	}

	// Step 13: Query valuePath and labelPath directly on entire responseJSON to get arrays, then zip by index
	// Normalize paths: if they don't start with $, treat as "." + path
	normalizedValuePath := valuePath
	if !strings.HasPrefix(valuePath, "$") {
		normalizedValuePath = "$." + valuePath
	}
	normalizedLabelPath := labelPath
	if !strings.HasPrefix(labelPath, "$") {
		normalizedLabelPath = "$." + labelPath
	}

	// Parse and query valuePath
	valuePathParsed, err := jp.ParseString(normalizedValuePath)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"value_path": valuePath,
		}).Error("Failed to parse valuePath")
		h.sendErrorResponse(ctx, w, http.StatusInternalServerError, fmt.Sprintf("invalid valuePath: %s", valuePath))
		return
	}
	valueResults := valuePathParsed.Get(responseJSON)

	// Parse and query labelPath
	labelPathParsed, err := jp.ParseString(normalizedLabelPath)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"label_path": labelPath,
		}).Error("Failed to parse labelPath")
		h.sendErrorResponse(ctx, w, http.StatusInternalServerError, fmt.Sprintf("invalid labelPath: %s", labelPath))
		return
	}
	labelResults := labelPathParsed.Get(responseJSON)

	// Zip arrays by index
	maxLen := len(valueResults)
	if len(labelResults) > maxLen {
		maxLen = len(labelResults)
	}

	choices := make([]map[string]interface{}, 0, maxLen)
	for i := 0; i < maxLen; i++ {
		var value interface{}
		if i < len(valueResults) {
			value = valueResults[i]
		}

		// Skip items where value is missing (required)
		if value == nil {
			h.logger.WithFields(ctx, map[string]interface{}{
				"value_path": valuePath,
				"index":      i,
			}).Debug("Skipping item with missing value")
			continue
		}

		var label interface{}
		if i < len(labelResults) {
			label = labelResults[i]
		}

		choices = append(choices, map[string]interface{}{
			"value": h.toString(value),
			"label": h.toString(label),
		})
	}

	// Step 15: Return normalized choices
	response := map[string]interface{}{
		"choices": choices,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(response)
}

// sendErrorResponse sends a JSON error response
func (h *ChoicesHandler) sendErrorResponse(ctx context.Context, w http.ResponseWriter, statusCode int, message string) {
	h.logger.WithFields(ctx, map[string]interface{}{
		"status_code": statusCode,
		"error":       message,
	}).Warn("Choices handler error")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"error": message,
	})
}

// substitutedMapToStringMap converts substituted map values (strings, numbers, booleans)
// into strings suitable for HTTP query parameters or headers.
func substitutedMapToStringMap(m map[string]interface{}) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		if str, ok := utils.FormatScalarValue(v); ok {
			out[k] = str
		}
	}
	return out
}

func (h *ChoicesHandler) toString(v interface{}) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

// executeComposioChoices resolves dynamic_select choices backed by a Composio tool or proxy action.
// Workspace isolation and non-nil workspace checks are enforced upstream by CredentialsHelper.GetCredentials.
func (h *ChoicesHandler) executeComposioChoices(
	ctx context.Context,
	w http.ResponseWriter,
	choicesAction *entities.ActionRegistry,
	actionConfig map[string]interface{},
	authCredentials map[string]interface{},
	emptyReq *utils.ExecutionRequest,
	subOpts utils.SubstitutionOptions,
	queryParams map[string]string,
	headers map[string]string,
	workspaceID string,
) (interface{}, bool) {
	if h.composioClient == nil {
		h.sendErrorResponse(ctx, w, http.StatusServiceUnavailable, "Composio is not configured (set COMPOSIO_API_KEY)")
		return nil, false
	}

	connectedAccountID := strings.TrimSpace(utils.GetString(authCredentials, "composio_connected_account_id"))
	if connectedAccountID == "" {
		h.sendErrorResponse(ctx, w, http.StatusUnauthorized, "composio connected_account_id is missing")
		return nil, false
	}

	mode := strings.ToLower(strings.TrimSpace(utils.GetString(actionConfig, "mode")))
	var rawData any

	if mode == "proxy" {
		endpoint := strings.TrimSpace(utils.GetString(actionConfig, "endpoint"))
		if endpoint == "" {
			endpoint = strings.TrimSpace(utils.GetString(actionConfig, "url"))
		}
		if endpoint == "" {
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "composio proxy choices action missing endpoint")
			return nil, false
		}
		endpoint, _ = utils.SubstituteString(endpoint, emptyReq, subOpts)

		method := strings.ToUpper(strings.TrimSpace(utils.GetString(actionConfig, "method")))
		if method == "" {
			method = http.MethodGet
		}

		params := make([]composio.ProxyParameter, 0, len(queryParams)+len(headers))
		for k, v := range queryParams {
			params = append(params, composio.ProxyParameter{Name: k, Value: v, In: "query"})
		}
		for k, v := range headers {
			params = append(params, composio.ProxyParameter{Name: k, Value: v, In: "header"})
		}

		var body any
		if rawBody, exists := actionConfig["body"]; exists && rawBody != nil {
			switch b := rawBody.(type) {
			case map[string]interface{}:
				subBody, _ := utils.SubstituteMap(b, emptyReq, subOpts)
				body = utils.PruneNilAndEmpty(subBody)
			case []interface{}:
				subBody, _ := utils.SubstituteArray(b, emptyReq, subOpts)
				body = utils.PruneNilAndEmpty(subBody)
			default:
				body = rawBody
			}
		}

		proxyReq := composio.ExecuteProxyRequest{
			ConnectedAccountID: connectedAccountID,
			Endpoint:           endpoint,
			Method:             method,
			Body:               body,
			Parameters:         params,
		}
		var resp *composio.ExecuteProxyResponse
		var err error
		if h.composioExecutor != nil {
			resp, err = h.composioExecutor.ExecuteComposioProxy(ctx, workspaceID, connectedAccountID, proxyReq)
			if errors.Is(err, procengine.ErrComposioCapExceeded) {
				h.sendErrorResponse(ctx, w, http.StatusTooManyRequests, err.Error())
				return nil, false
			}
		} else {
			resp, err = h.composioClient.ExecuteProxy(ctx, proxyReq)
		}
		if err != nil {
			if resp != nil && resp.Status >= 400 {
				h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("composio proxy choices API returned status %d", resp.Status))
				return nil, false
			}
			h.logger.WithError(ctx, err).Error("Failed to execute Composio proxy for choices")
			h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("failed to execute composio proxy: %v", err))
			return nil, false
		}
		if resp == nil || resp.Status >= 400 {
			status := 0
			if resp != nil {
				status = resp.Status
			}
			h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("composio proxy choices API returned status %d", status))
			return nil, false
		}
		rawData = resp.Data
	} else {
		toolSlug := strings.TrimSpace(utils.GetString(actionConfig, "tool_slug"))
		if toolSlug == "" {
			toolSlug = strings.TrimSpace(utils.GetString(actionConfig, "toolSlug"))
		}
		if toolSlug == "" && choicesAction != nil {
			toolSlug = strings.TrimSpace(choicesAction.ActionKey)
		}
		if toolSlug == "" {
			h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "composio choices action missing tool_slug")
			return nil, false
		}

		args := map[string]any{}
		var argTemplate map[string]interface{}
		if m, ok := actionConfig["arguments"].(map[string]interface{}); ok {
			argTemplate = m
		} else if m, ok := actionConfig["body"].(map[string]interface{}); ok {
			argTemplate = m
		}
		if len(argTemplate) > 0 {
			subArgs, _ := utils.SubstituteMap(argTemplate, emptyReq, subOpts)
			if pruned, ok := utils.PruneNilAndEmpty(subArgs).(map[string]interface{}); ok {
				args = pruned
			}
		}

		var resp *composio.ExecuteToolResponse
		var err error
		if h.composioExecutor != nil {
			resp, err = h.composioExecutor.ExecuteComposioAction(ctx, workspaceID, connectedAccountID, toolSlug, args)
			if errors.Is(err, procengine.ErrComposioCapExceeded) {
				h.sendErrorResponse(ctx, w, http.StatusTooManyRequests, err.Error())
				return nil, false
			}
			if err != nil && resp != nil && !resp.Successful {
				h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("composio choices tool %s failed", toolSlug))
				return nil, false
			}
		} else {
			resp, err = h.composioClient.ExecuteTool(ctx, toolSlug, composio.ExecuteToolRequest{
				ConnectedAccountID: connectedAccountID,
				Arguments:          args,
			})
		}
		if err != nil {
			h.logger.WithError(ctx, err).Error("Failed to execute Composio tool for choices")
			h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("failed to execute composio tool: %v", err))
			return nil, false
		}
		if resp == nil || !resp.Successful {
			h.sendErrorResponse(ctx, w, http.StatusBadGateway, fmt.Sprintf("composio choices tool %s failed", toolSlug))
			return nil, false
		}
		rawData = resp.Data
	}

	rawBytes, err := json.Marshal(rawData)
	if err != nil {
		h.logger.WithError(ctx, err).Error("Failed to marshal Composio choices response")
		h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to process composio response")
		return nil, false
	}

	responseJSON, err := oj.Parse(rawBytes)
	if err != nil {
		h.logger.WithError(ctx, err).Error("Failed to parse Composio choices response as JSON")
		h.sendErrorResponse(ctx, w, http.StatusInternalServerError, "failed to parse composio response as JSON")
		return nil, false
	}
	return responseJSON, true
}

// clientFor returns the no-redirect internal client only for authenticated calls
// to the backend's custom-functions API, and the SSRF-guarded client otherwise.
func (h *ChoicesHandler) clientFor(req *http.Request) *http.Client {
	if h.internalSecret != "" && req.URL != nil && strings.HasPrefix(req.URL.Path, "/api/v1/custom-functions/") {
		got := req.Header.Get(utils.InternalSecretHeader)
		if got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(h.internalSecret)) == 1 {
			return h.internalHTTPClient
		}
	}
	return h.httpClient
}
