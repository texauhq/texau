package responses

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// UserResponse represents basic user information in responses
type UserResponse struct {
	ID        string  `json:"id"`
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	Email     string  `json:"email"`
	AvatarUrl *string `json:"avatarUrl,omitempty"`
}

// TableResponse represents the response for a table instance
type TableResponse struct {
	ID                  string                 `json:"id"`
	Name                string                 `json:"name"`
	Description         *string                `json:"description,omitempty"`
	DefaultRowLimit     *int                   `json:"defaultRowLimit,omitempty"`
	MaxRowLimit         *int                   `json:"maxRowLimit,omitempty"`
	Settings            map[string]interface{} `json:"settings,omitempty"`
	IsActive            bool                   `json:"isActive"`
	Status              string                 `json:"status"`
	HasScheduler        bool                   `json:"hasScheduler"`
	HasWebhook          bool                   `json:"hasWebhook"`
	CreditCostEstimate  float64                `json:"creditCostEstimate"`
	TotalCreditConsumed *float64               `json:"totalCreditConsumed"`
	IsFavorite          bool                   `json:"isFavorite"`
	Columns             []ColumnResponse       `json:"columns"`
	CreatedBy           *UserResponse          `json:"createdBy,omitempty"`
	UpdatedBy           *UserResponse          `json:"updatedBy,omitempty"`
	CreatedAt           time.Time              `json:"createdAt"`
	UpdatedAt           time.Time              `json:"updatedAt"`
	RowCount            int                    `json:"rowCount"`
	ColumnCount         int                    `json:"columnCount"`
	WorkbookID          *string                `json:"workbookId,omitempty"`
	WorkbookOrder       int                    `json:"workbookOrder"`
	WorkbookName        string                 `json:"workbookName,omitempty"`
	Views               []TableViewResponse    `json:"views"`
}

// ColumnResponse represents the response for a table column
type ColumnResponse struct {
	ID                string                  `json:"id"`
	ColumnName        string                  `json:"columnName"`
	DisplayName       string                  `json:"displayName"`
	ColumnType        string                  `json:"columnType"`
	DataType          string                  `json:"dataType"`
	ActionID          *string                 `json:"actionId,omitempty"`
	WebhookConfigID   *string                 `json:"webhookConfigId,omitempty"`
	ParentColumnID    *string                 `json:"parentColumnId,omitempty"`
	WaterfallGroupID  *string                 `json:"waterfallGroupId,omitempty"`
	AccountID         *string                 `json:"accountId,omitempty"`
	ColumnOrder       int                     `json:"columnOrder"`
	IsVisible         bool                    `json:"isVisible"`
	IsRequired        bool                    `json:"isRequired"`
	IsHiddenByDefault bool                    `json:"isHiddenByDefault"`
	DataSemanticType  *string                 `json:"dataSemanticType,omitempty"`
	ValidationRules   map[string]interface{}  `json:"validationRules,omitempty"`
	ProcessorConfig   map[string]interface{}  `json:"processorConfig,omitempty"`
	DerivedConfig     map[string]interface{}  `json:"derivedConfig,omitempty"`
	DatasourceConfig  map[string]interface{}  `json:"datasourceConfig,omitempty"`
	OutConfig         map[string]interface{}  `json:"outConfig,omitempty"`
	WaterfallGroup    *WaterfallGroupResponse `json:"waterfallGroup,omitempty"`
	Credits           *float64                `json:"credits,omitempty"`
	IconURL           *string                 `json:"iconUrl,omitempty"`
	IsCrm             *bool                   `json:"isCrm,omitempty"`
	IsOutgoing        *bool                   `json:"isOutgoing,omitempty"`
	CreatedAt         time.Time               `json:"createdAt"`
	UpdatedAt         time.Time               `json:"updatedAt"`
}

// TableRowResponse represents the response for a table row
type TableRowResponse struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CellValueResponse represents the value and status of a cell
type CellValueResponse struct {
	Value            interface{} `json:"value"`
	Status           string      `json:"status"`
	UserErrorMessage *string     `json:"userErrorMessage,omitempty"`
}

// TableDataResponse represents table data with pagination
type TableDataResponse struct {
	Data       []map[string]interface{} `json:"data"`
	Pagination PaginationResponse       `json:"pagination"`
}

// PaginationResponse represents pagination metadata
type PaginationResponse struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"totalPages"`
}

// TableStatusResponse represents the status response for a table entity
type TableStatusResponse struct {
	Data       []map[string]interface{} `json:"data"`
	ShouldPoll bool                     `json:"shouldPoll"`
}

// ColumnConfigResponse represents the response for column configuration
type ColumnConfigResponse struct {
	ID               string                 `json:"id"`
	ColumnName       string                 `json:"columnName"`
	DisplayName      string                 `json:"displayName"`
	ColumnType       string                 `json:"columnType"`
	ProcessorConfig  map[string]interface{} `json:"processorConfig,omitempty"`
	DerivedConfig    map[string]interface{} `json:"derivedConfig,omitempty"`
	DatasourceConfig map[string]interface{} `json:"datasourceConfig,omitempty"`
	OutConfig        map[string]interface{} `json:"outConfig,omitempty"`
	CreatedAt        time.Time              `json:"createdAt"`
	UpdatedAt        time.Time              `json:"updatedAt"`
}

// normalizeConfig normalizes various JSONB formats (map, []byte, string, json.RawMessage) to map[string]interface{}
func normalizeConfig(config interface{}) map[string]interface{} {
	if config == nil {
		return nil
	}

	// Handle pointer to interface{}
	if ptr, ok := config.(*interface{}); ok {
		if ptr == nil {
			return nil
		}
		return normalizeConfig(*ptr)
	}

	switch v := config.(type) {
	case map[string]interface{}:
		// Already parsed
		return v
	case []byte:
		// Raw JSON bytes - unmarshal
		if len(v) == 0 {
			return nil
		}
		var configMap map[string]interface{}
		if err := json.Unmarshal(v, &configMap); err != nil {
			logrus.WithError(err).Warn("normalizeConfig: failed to unmarshal []byte config")
			return nil
		}
		return configMap
	case string:
		// JSON string - unmarshal
		if v == "" {
			return nil
		}
		var configMap map[string]interface{}
		if err := json.Unmarshal([]byte(v), &configMap); err != nil {
			logrus.WithError(err).Warn("normalizeConfig: failed to unmarshal string config")
			return nil
		}
		return configMap
	case json.RawMessage:
		// json.RawMessage - unmarshal
		var configMap map[string]interface{}
		if err := json.Unmarshal(v, &configMap); err != nil {
			logrus.WithError(err).Warn("normalizeConfig: failed to unmarshal json.RawMessage config")
			return nil
		}
		return configMap
	default:
		return nil
	}
}

// sanitizeProcessorConfig returns a safe processorConfig for API responses.
// For system-prompt AI columns it redacts the sensitive prompt_config block and
// returns only public metadata (promptId, promptName, source, input_mapping, run_settings).
// For user-prompt AI columns and all other columns it returns the config unchanged.
func sanitizeProcessorConfig(config map[string]interface{}) map[string]interface{} {
	if config == nil {
		return nil
	}

	source, _ := config["source"].(string)
	if source != "system" {
		return config
	}

	// Extract safe fields only
	safe := map[string]interface{}{}

	if v, ok := config["prompt_id"]; ok {
		safe["promptId"] = v
	}
	if v, ok := config["prompt_name"]; ok {
		safe["promptName"] = v
	}
	if v, ok := config["source"]; ok {
		safe["source"] = v
	}
	if v, ok := config["input_mapping"]; ok {
		safe["input_mapping"] = v
	}
	if v, ok := config["run_settings"]; ok {
		safe["run_settings"] = v
	}

	// Extract description from prompt_config if available
	if promptConfig, ok := config["prompt_config"].(map[string]interface{}); ok {
		if desc, ok := promptConfig["description"].(string); ok && desc != "" {
			safe["description"] = desc
		}
	}

	return safe
}

func addInputSchemaToProcessorConfig(config map[string]interface{}, actionInputSchema models.JSONBRaw) map[string]interface{} {
	if len(actionInputSchema) == 0 {
		return config
	}

	var parsedSchema interface{}
	if err := json.Unmarshal(actionInputSchema, &parsedSchema); err != nil {
		logrus.WithError(err).Warn("addInputSchemaToProcessorConfig: failed to parse input schema")
		return config
	}

	if config == nil {
		config = map[string]interface{}{}
	}

	config["input_schema"] = parsedSchema
	return config
}

// mapHTTPEndpoints applies stripCurl and transformHeaders across every folded http_endpoint entry
// in config without mutating any input map.
func mapHTTPEndpoints(
	config map[string]interface{},
	stripCurl bool,
	transformHeaders func(map[string]interface{}) (map[string]interface{}, bool),
) map[string]interface{} {
	if config == nil {
		return nil
	}
	var out map[string]interface{}
	for k, v := range config {
		if columncfg.Fold(k) != foldHTTPEndpoint {
			continue
		}
		endpoint, ok := v.(map[string]interface{})
		if !ok || endpoint == nil {
			continue
		}
		var clonedEndpoint map[string]interface{}
		for hk, hv := range endpoint {
			if stripCurl && columncfg.Fold(hk) == foldCurlCommand {
				if clonedEndpoint == nil {
					clonedEndpoint = cloneMap(endpoint)
				}
				delete(clonedEndpoint, hk)
				continue
			}
			if columncfg.Fold(hk) != foldHeaders {
				continue
			}
			headers, ok := hv.(map[string]interface{})
			if !ok || headers == nil {
				continue
			}
			clonedHeaders, changed := transformHeaders(headers)
			if !changed {
				continue
			}
			if clonedEndpoint == nil {
				clonedEndpoint = cloneMap(endpoint)
			}
			clonedEndpoint[hk] = clonedHeaders
		}
		if clonedEndpoint == nil {
			continue
		}
		if out == nil {
			out = cloneMap(config)
		}
		out[k] = clonedEndpoint
	}
	if out == nil {
		return config
	}
	return out
}

// mapEncryptedHTTPHeaders returns a transform function for mapHTTPEndpoints that decrypts
// enc:-prefixed header values when encKey != "" or masks them with "__ENCRYPTED__".
func mapEncryptedHTTPHeaders(encKey string) func(map[string]interface{}) (map[string]interface{}, bool) {
	return func(headers map[string]interface{}) (map[string]interface{}, bool) {
		clonedHeaders := make(map[string]interface{}, len(headers))
		changed := false
		for hName, hVal := range headers {
			if vStr, ok := hVal.(string); ok && strings.HasPrefix(vStr, "enc:") {
				changed = true
				if encKey != "" {
					if decrypted, err := utils.Decrypt(vStr, encKey); err == nil {
						clonedHeaders[hName] = decrypted
						continue
					}
				}
				clonedHeaders[hName] = "__ENCRYPTED__"
				continue
			}
			clonedHeaders[hName] = hVal
		}
		return clonedHeaders, changed
	}
}

// decryptHTTPEndpointConfig decrypts encrypted header values in a processorConfig map
// when encKey is provided, or masks them with "__ENCRYPTED__" when encKey is empty.
// When encKey is empty (unprivileged/viewer response paths), any http_endpoint curl_command
// entry is also removed so raw cURL credentials cannot leak.
// Clones maps before mutating so shared in-memory model maps remain untouched.
func decryptHTTPEndpointConfig(config map[string]interface{}, encKey string) map[string]interface{} {
	return mapHTTPEndpoints(config, encKey == "", mapEncryptedHTTPHeaders(encKey))
}

// maskEncryptedHTTPHeaders masks enc:-prefixed header values while preserving curl_command
// for non-table column responses returned to editors (GetTableColumnConfig / Create / Update).
func maskEncryptedHTTPHeaders(config map[string]interface{}) map[string]interface{} {
	return mapHTTPEndpoints(config, false, mapEncryptedHTTPHeaders(""))
}

// RedactHTTPHeaderValues returns config with every static http_endpoint header value
// replaced by "__ENCRYPTED__", encrypted or not (values referencing columns via {{...}}
// are kept), and every curl_command entry removed. For callers that must not see header
// secrets: a header or raw cURL command stored in clear (for example under a variant key
// that skipped encryption on write) is not returned either.
// Every spelling of http_endpoint, headers, and curl_command is redacted, so a stored config
// with two keys for one field (which the workflow merged) leaks neither headers nor curl_command.
// Maps are cloned, the input is not modified.
func RedactHTTPHeaderValues(config map[string]interface{}) map[string]interface{} {
	return mapHTTPEndpoints(config, true, func(headers map[string]interface{}) (map[string]interface{}, bool) {
		if len(headers) == 0 {
			return nil, false
		}
		clonedHeaders := make(map[string]interface{}, len(headers))
		for name, value := range headers {
			if vStr, ok := value.(string); ok && vStr != "" && !IsPureHeaderPlaceholder(vStr) {
				clonedHeaders[name] = "__ENCRYPTED__"
				continue
			}
			clonedHeaders[name] = value
		}
		return clonedHeaders, true
	})
}

var (
	foldHTTPEndpoint = columncfg.Fold("http_endpoint")
	foldHeaders      = columncfg.Fold("headers")
	foldCurlCommand  = columncfg.Fold("curl_command")
)

func cloneMap(m map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// RedactTableHTTPHeaders applies RedactHTTPHeaderValues to every column of resp.
func RedactTableHTTPHeaders(resp *TableResponse) {
	if resp == nil {
		return
	}
	for i := range resp.Columns {
		resp.Columns[i].ProcessorConfig = RedactHTTPHeaderValues(resp.Columns[i].ProcessorConfig)
	}
}

// sanitizeOutConfig removes secret and ssm_path from OutConfig["auth"] while preserving secretSet.
func sanitizeOutConfig(config map[string]interface{}) map[string]interface{} {
	if config == nil {
		return nil
	}
	rawAuth, exists := config["auth"]
	if !exists || rawAuth == nil {
		return config
	}
	var authMap models.Base64JSONB
	switch a := rawAuth.(type) {
	case map[string]interface{}:
		authMap = models.Base64JSONB(a)
	case models.JSONB:
		authMap = models.Base64JSONB(a)
	case models.Base64JSONB:
		authMap = a
	default:
		return config
	}
	cloned := make(map[string]interface{}, len(config))
	for k, v := range config {
		cloned[k] = v
	}
	cloned["auth"] = sanitizeAuth(authMap)
	return cloned
}

// ToTableResponse converts a TableInstance model to TableResponse
func ToTableResponse(table *models.TableInstance, encKey string) *TableResponse {
	response := &TableResponse{
		ID:                  table.ID,
		Name:                table.Name,
		Description:         table.Description,
		DefaultRowLimit:     table.DefaultRowLimit,
		MaxRowLimit:         table.MaxRowLimit,
		IsActive:            table.IsActive,
		Status:              string(table.Status),
		HasScheduler:        table.HasScheduler, // Populated by service layer (single-table reads or batch list endpoints)
		HasWebhook:          table.HasWebhook,   // Populated by service layer (single-table reads or batch list endpoints)
		CreditCostEstimate:  float64(table.CreditCostEstimate) / milicreditsPerCredit,
		TotalCreditConsumed: table.TotalCreditConsumed,
		IsFavorite:          false, // Intentionally defaulted; populated by caller in service layer
		Columns:             make([]ColumnResponse, 0),
		CreatedAt:           table.CreatedAt,
		UpdatedAt:           table.UpdatedAt,
	}

	// Workbook fields
	response.WorkbookID = table.WorkbookID
	response.WorkbookOrder = table.WorkbookOrder
	if table.Workbook != nil {
		response.WorkbookName = table.Workbook.Name
	}

	// Saved views ride along on the table row, so they cost no extra query.
	response.Views = ToTableViewResponses(table.Views)

	// Convert settings
	if len(table.Settings) > 0 {
		response.Settings = map[string]interface{}(table.Settings)
	}

	// Convert createdBy user
	if table.CreatedBy != nil {
		response.CreatedBy = &UserResponse{
			ID:        table.CreatedBy.ID,
			FirstName: table.CreatedBy.FirstName,
			LastName:  table.CreatedBy.LastName,
			Email:     table.CreatedBy.Email,
			AvatarUrl: table.CreatedBy.AvatarUrl,
		}
	}

	// Convert updatedBy user
	if table.UpdatedBy != nil {
		response.UpdatedBy = &UserResponse{
			ID:        table.UpdatedBy.ID,
			FirstName: table.UpdatedBy.FirstName,
			LastName:  table.UpdatedBy.LastName,
			Email:     table.UpdatedBy.Email,
			AvatarUrl: table.UpdatedBy.AvatarUrl,
		}
	}

	// Convert columns
	for _, col := range table.Columns {
		colResponse := ColumnResponse{
			ID:                col.ID,
			ColumnName:        col.ColumnName,
			DisplayName:       col.DisplayName,
			ColumnType:        col.ColumnType,
			DataType:          col.DataType,
			ActionID:          col.ActionID,
			WebhookConfigID:   col.WebhookConfigID,
			ParentColumnID:    col.ParentColumnID,
			WaterfallGroupID:  col.WaterfallGroupID,
			AccountID:         col.AccountID,
			ColumnOrder:       col.ColumnOrder,
			IsVisible:         col.IsVisible,
			IsRequired:        col.IsRequired,
			IsHiddenByDefault: col.IsHiddenByDefault,
			DataSemanticType:  col.DataSemanticType,
			Credits:           milicreditsPtrToCredits(col.Credits),
			IconURL:           col.IconURL,
			IsCrm:             col.IsCrm,
			IsOutgoing:        col.IsOutgoing,
			CreatedAt:         col.CreatedAt,
			UpdatedAt:         col.UpdatedAt,
		}

		// Convert validation rules
		colResponse.ValidationRules = normalizeConfig(col.ValidationRules)

		// Convert processor config (contains prompt_id for AI columns)
		colResponse.ProcessorConfig = sanitizeProcessorConfig(decryptHTTPEndpointConfig(normalizeConfig(col.ProcessorConfig), encKey))
		if col.ColumnType == "processor" {
			colResponse.ProcessorConfig = addInputSchemaToProcessorConfig(colResponse.ProcessorConfig, col.ActionInputSchema)
		}

		// Convert derived config
		colResponse.DerivedConfig = normalizeConfig(col.DerivedConfig)

		// Convert datasource config (for webhook datasource columns)
		colResponse.DatasourceConfig = normalizeConfig(col.DatasourceConfig)

		// Convert out config (for outgoing webhook columns)
		colResponse.OutConfig = sanitizeOutConfig(normalizeConfig(col.OutConfig))

		// Map waterfall group if present
		if col.WaterfallGroup != nil {
			colResponse.WaterfallGroup = &WaterfallGroupResponse{
				ID:                 col.WaterfallGroup.ID,
				Name:               col.WaterfallGroup.Name,
				Description:        col.WaterfallGroup.Description,
				StopOnFirstSuccess: col.WaterfallGroup.StopOnFirstSuccess,
				MaxProvidersToTry:  col.WaterfallGroup.MaxProvidersToTry,
				CreatedAt:          col.WaterfallGroup.CreatedAt,
				UpdatedAt:          col.WaterfallGroup.UpdatedAt,
			}
		}

		response.Columns = append(response.Columns, colResponse)
	}

	return response
}

// ToColumnResponse converts a TableColumn model to ColumnResponse
func ToColumnResponse(col *models.TableColumn) *ColumnResponse {
	response := &ColumnResponse{
		ID:                col.ID,
		ColumnName:        col.ColumnName,
		DisplayName:       col.DisplayName,
		ColumnType:        col.ColumnType,
		DataType:          col.DataType,
		ActionID:          col.ActionID,
		WebhookConfigID:   col.WebhookConfigID,
		ParentColumnID:    col.ParentColumnID,
		WaterfallGroupID:  col.WaterfallGroupID,
		AccountID:         col.AccountID,
		ColumnOrder:       col.ColumnOrder,
		IsVisible:         col.IsVisible,
		IsRequired:        col.IsRequired,
		IsHiddenByDefault: col.IsHiddenByDefault,
		DataSemanticType:  col.DataSemanticType,
		Credits:           milicreditsPtrToCredits(col.Credits),
		IconURL:           col.IconURL,
		IsCrm:             col.IsCrm,
		IsOutgoing:        col.IsOutgoing,
		CreatedAt:         col.CreatedAt,
		UpdatedAt:         col.UpdatedAt,
	}

	// Convert validation rules
	response.ValidationRules = normalizeConfig(col.ValidationRules)

	// Convert processor config (contains prompt_id for AI columns)
	response.ProcessorConfig = sanitizeProcessorConfig(maskEncryptedHTTPHeaders(normalizeConfig(col.ProcessorConfig)))
	if col.ColumnType == "processor" {
		response.ProcessorConfig = addInputSchemaToProcessorConfig(response.ProcessorConfig, col.ActionInputSchema)
	}

	// Convert derived config
	response.DerivedConfig = normalizeConfig(col.DerivedConfig)

	// Convert datasource config (for webhook datasource columns)
	response.DatasourceConfig = normalizeConfig(col.DatasourceConfig)

	// Convert out config (for outgoing webhook columns)
	response.OutConfig = sanitizeOutConfig(normalizeConfig(col.OutConfig))

	// Map waterfall group if present
	if col.WaterfallGroup != nil {
		response.WaterfallGroup = &WaterfallGroupResponse{
			ID:                 col.WaterfallGroup.ID,
			Name:               col.WaterfallGroup.Name,
			Description:        col.WaterfallGroup.Description,
			StopOnFirstSuccess: col.WaterfallGroup.StopOnFirstSuccess,
			MaxProvidersToTry:  col.WaterfallGroup.MaxProvidersToTry,
			CreatedAt:          col.WaterfallGroup.CreatedAt,
			UpdatedAt:          col.WaterfallGroup.UpdatedAt,
		}
	}

	return response
}

// ToColumnConfigResponse converts a TableColumn model to ColumnConfigResponse
func ToColumnConfigResponse(col *models.TableColumn) *ColumnConfigResponse {
	response := &ColumnConfigResponse{
		ID:          col.ID,
		ColumnName:  col.ColumnName,
		DisplayName: col.DisplayName,
		ColumnType:  col.ColumnType,
		CreatedAt:   col.CreatedAt,
		UpdatedAt:   col.UpdatedAt,
	}

	// Add config based on column type
	response.ProcessorConfig = sanitizeProcessorConfig(maskEncryptedHTTPHeaders(normalizeConfig(col.ProcessorConfig)))
	response.DerivedConfig = normalizeConfig(col.DerivedConfig)
	response.DatasourceConfig = normalizeConfig(col.DatasourceConfig)
	response.OutConfig = sanitizeOutConfig(normalizeConfig(col.OutConfig))

	return response
}
