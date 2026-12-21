package responses

import (
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// WaterfallActionSequenceDetail represents detailed information about an action in the sequence
type WaterfallActionSequenceDetail struct {
	ActionID      string  `json:"actionId"`
	ActionName    string  `json:"actionName"`
	IconURL       string  `json:"iconUrl"`
	SequenceOrder int     `json:"sequenceOrder"`
	PackageID     *string `json:"packageId,omitempty"`
	PackageName   *string `json:"packageName,omitempty"`
}

// WaterfallTemplateResponse represents a single waterfall template in the response
type WaterfallTemplateResponse struct {
	ID                     string                          `json:"id"`
	TemplateKey            string                          `json:"templateKey"`
	TemplateName           string                          `json:"templateName"`
	Description            *string                         `json:"description,omitempty"`
	IsSystemTemplate       bool                            `json:"isSystemTemplate"`
	IsPublic               bool                            `json:"isPublic"`
	OrganizationID         *string                         `json:"organizationId,omitempty"`
	ParentID               *string                         `json:"parentId,omitempty"`
	Category               *string                         `json:"category,omitempty"`
	Tags                   []string                        `json:"tags"`
	UseCase                *string                         `json:"useCase,omitempty"`
	Version                int                             `json:"version"`
	StopOnFirstSuccess     bool                            `json:"stopOnFirstSuccess"`
	MaxProvidersToTry      *int                            `json:"maxProvidersToTry,omitempty"`
	AggregatedInputMapping json.RawMessage                 `json:"aggregatedInputMapping"`
	ValidationConfig       interface{}                     `json:"validationConfig,omitempty"`
	ActionSequence         []string                        `json:"actionSequence"`
	ActionSequenceDetails  []WaterfallActionSequenceDetail `json:"actionSequenceDetails,omitempty"`
	AdditionalSettings     json.RawMessage                 `json:"additionalSettings"`
	RunSettings            json.RawMessage                 `json:"runSettings"`
	ConditionConfig        interface{}                     `json:"conditionConfig,omitempty"`
	UsageCount             int                             `json:"usageCount"`
	LastUsedAt             *time.Time                      `json:"lastUsedAt,omitempty"`
	IsPremium              bool                            `json:"isPremium"`
	CreditCostEstimate     *float64                        `json:"creditCostEstimate,omitempty"`
	IsActive               bool                            `json:"isActive"`
	IsFeatured             bool                            `json:"isFeatured"`
	CreatedAt              time.Time                       `json:"createdAt"`
	UpdatedAt              time.Time                       `json:"updatedAt"`
	CreatedByUserID        *string                         `json:"createdByUserId,omitempty"`
}

// GetWaterfallTemplatesResponse represents the response for getting waterfall templates
type GetWaterfallTemplatesResponse struct {
	Data       []WaterfallTemplateResponse `json:"data"`
	Pagination PaginationMeta              `json:"pagination"`
}

// WaterfallTemplateAdminResponse represents the response for platform-admin waterfall template create/update operations.
type WaterfallTemplateAdminResponse struct {
	Success  bool                       `json:"success"`
	Data     *WaterfallTemplateResponse `json:"data,omitempty"`
	Errors   []string                   `json:"errors,omitempty"`
	Warnings []string                   `json:"warnings,omitempty"`
}

// ToWaterfallTemplateResponse converts a models.WaterfallTemplate to WaterfallTemplateResponse
func ToWaterfallTemplateResponse(tmpl *models.WaterfallTemplate) *WaterfallTemplateResponse {
	if tmpl == nil {
		return nil
	}

	return &WaterfallTemplateResponse{
		ID:                     tmpl.ID,
		TemplateKey:            tmpl.TemplateKey,
		TemplateName:           tmpl.TemplateName,
		Description:            tmpl.Description,
		IsSystemTemplate:       tmpl.IsSystemTemplate,
		IsPublic:               tmpl.IsPublic,
		OrganizationID:         tmpl.OrganizationID,
		ParentID:               tmpl.ParentID,
		Category:               tmpl.Category,
		Tags:                   tmpl.Tags,
		UseCase:                tmpl.UseCase,
		Version:                tmpl.Version,
		StopOnFirstSuccess:     tmpl.StopOnFirstSuccess,
		MaxProvidersToTry:      tmpl.MaxProvidersToTry,
		AggregatedInputMapping: tmpl.AggregatedInputMapping,
		ValidationConfig:       tmpl.ValidationConfig,
		ActionSequence:         tmpl.ActionSequence,
		AdditionalSettings:     tmpl.AdditionalSettings,
		RunSettings:            tmpl.RunSettings,
		ConditionConfig:        tmpl.ConditionConfig,
		UsageCount:             tmpl.UsageCount,
		LastUsedAt:             tmpl.LastUsedAt,
		IsPremium:              tmpl.IsPremium,
		CreditCostEstimate:     milicreditsPtrToCredits(tmpl.CreditCostEstimate),
		IsActive:               tmpl.IsActive,
		IsFeatured:             tmpl.IsFeatured,
		CreatedAt:              tmpl.CreatedAt,
		UpdatedAt:              tmpl.UpdatedAt,
		CreatedByUserID:        tmpl.CreatedByUserID,
	}
}

// ToWaterfallTemplateResponseWithActions converts a models.WaterfallTemplate to WaterfallTemplateResponse with action details
func ToWaterfallTemplateResponseWithActions(tmpl *models.WaterfallTemplate, actions []models.ActionRegistry) *WaterfallTemplateResponse {
	if tmpl == nil {
		return nil
	}

	response := &WaterfallTemplateResponse{
		ID:                     tmpl.ID,
		TemplateKey:            tmpl.TemplateKey,
		TemplateName:           tmpl.TemplateName,
		Description:            tmpl.Description,
		IsSystemTemplate:       tmpl.IsSystemTemplate,
		IsPublic:               tmpl.IsPublic,
		OrganizationID:         tmpl.OrganizationID,
		ParentID:               tmpl.ParentID,
		Category:               tmpl.Category,
		Tags:                   tmpl.Tags,
		UseCase:                tmpl.UseCase,
		Version:                tmpl.Version,
		StopOnFirstSuccess:     tmpl.StopOnFirstSuccess,
		MaxProvidersToTry:      tmpl.MaxProvidersToTry,
		AggregatedInputMapping: tmpl.AggregatedInputMapping,
		ValidationConfig:       tmpl.ValidationConfig,
		ActionSequence:         tmpl.ActionSequence,
		AdditionalSettings:     tmpl.AdditionalSettings,
		RunSettings:            tmpl.RunSettings,
		ConditionConfig:        tmpl.ConditionConfig,
		UsageCount:             tmpl.UsageCount,
		LastUsedAt:             tmpl.LastUsedAt,
		IsPremium:              tmpl.IsPremium,
		CreditCostEstimate:     milicreditsPtrToCredits(tmpl.CreditCostEstimate),
		IsActive:               tmpl.IsActive,
		IsFeatured:             tmpl.IsFeatured,
		CreatedAt:              tmpl.CreatedAt,
		UpdatedAt:              tmpl.UpdatedAt,
		CreatedByUserID:        tmpl.CreatedByUserID,
	}

	// Build action details map
	actionMap := make(map[string]*models.ActionRegistry)
	for i := range actions {
		actionMap[actions[i].ID] = &actions[i]
	}

	// Populate action sequence details
	response.ActionSequenceDetails = make([]WaterfallActionSequenceDetail, 0)
	for sequenceOrder, actionID := range tmpl.ActionSequence {
		if action, exists := actionMap[actionID]; exists {
			iconURL := ""
			if action.IconURL != nil {
				iconURL = *action.IconURL
			}
			var packageName *string
			if action.Package != nil {
				packageName = &action.Package.DisplayName
			}
			response.ActionSequenceDetails = append(response.ActionSequenceDetails, WaterfallActionSequenceDetail{
				ActionID:      action.ID,
				ActionName:    action.DisplayName,
				IconURL:       iconURL,
				SequenceOrder: sequenceOrder,
				PackageID:     action.PackageID,
				PackageName:   packageName,
			})
		}
	}

	return response
}

// ==================== WATERFALL GROUP RESPONSES ====================

// WaterfallGroupColumnResponse represents a table column that's part of a waterfall group
type WaterfallGroupColumnResponse struct {
	ID          string  `json:"id"`
	ColumnName  string  `json:"columnName"`
	DisplayName string  `json:"displayName"`
	ColumnType  string  `json:"columnType"`
	DataType    string  `json:"dataType"`
	ColumnOrder int     `json:"columnOrder"`
	ActionID    *string `json:"actionId,omitempty"`
	AccountID   *string `json:"accountId,omitempty"`
}

// WaterfallActionSequenceResponse represents an action sequence in a waterfall group
type WaterfallActionSequenceResponse struct {
	ActionID      string `json:"actionId"`
	ActionOutKey  string `json:"actionOutKey"`
	AttributeType string `json:"attributeType"`
	SequenceOrder int    `json:"sequenceOrder"`
}

// WaterfallGroupResponse represents a waterfall group in the response
type WaterfallGroupResponse struct {
	ID                                 string                            `json:"id"`
	TableInstanceID                    string                            `json:"tableInstanceId"`
	Name                               string                            `json:"name"`
	Description                        *string                           `json:"description,omitempty"`
	StopOnFirstSuccess                 bool                              `json:"stopOnFirstSuccess"`
	MaxProvidersToTry                  *int                              `json:"maxProvidersToTry,omitempty"`
	AggregatedRequiredInputColumnIDs   []string                          `json:"aggregatedRequiredInputColumnIds,omitempty"`
	AggregatedRequiredInputColumnNames []string                          `json:"aggregatedRequiredInputColumnNames,omitempty"`
	AggregatedInputMapping             map[string]interface{}            `json:"aggregatedInputMapping,omitempty"`
	TemplateAggregatedInputMapping     interface{}                       `json:"templateAggregatedInputMapping,omitempty"`
	ValidationConfig                   map[string]interface{}            `json:"validationConfig,omitempty"`
	AdditionalSettings                 map[string]interface{}            `json:"additionalSettings,omitempty"`
	RunSettings                        map[string]interface{}            `json:"runSettings,omitempty"`
	ConditionConfig                    map[string]interface{}            `json:"conditionConfig,omitempty"`
	CreditCostEstimate                 int                               `json:"creditCostEstimate"`
	TableColumns                       []WaterfallGroupColumnResponse    `json:"tableColumns,omitempty"`
	WaterFallActionSequences           []WaterfallActionSequenceResponse `json:"waterFallActionSequences"`
	ActionSequenceDetails              []WaterfallActionSequenceDetail   `json:"actionSequenceDetails"`
	CreatedAt                          time.Time                         `json:"createdAt"`
	UpdatedAt                          time.Time                         `json:"updatedAt"`
}

// ToWaterfallGroupResponse converts a models.WaterfallGroup to WaterfallGroupResponse
func ToWaterfallGroupResponse(group *models.WaterfallGroup) *WaterfallGroupResponse {
	if group == nil {
		return nil
	}

	// Convert table columns
	columns := make([]WaterfallGroupColumnResponse, len(group.TableColumns))
	for i, col := range group.TableColumns {
		columns[i] = WaterfallGroupColumnResponse{
			ID:          col.ID,
			ColumnName:  col.ColumnName,
			DisplayName: col.DisplayName,
			ColumnType:  col.ColumnType,
			DataType:    col.DataType,
			ColumnOrder: col.ColumnOrder,
			ActionID:    col.ActionID,
			AccountID:   col.AccountID,
		}
	}

	// Convert processor columns to action sequences
	actionSequences := make([]WaterfallActionSequenceResponse, 0)
	for _, col := range group.TableColumns {
		if col.ColumnType == "processor" && col.ActionID != nil && col.ProcessorConfig != nil {
			if processorConfigMap, ok := col.ProcessorConfig.(map[string]interface{}); ok {
				actionOutKey := ""
				if attrPath, ok := processorConfigMap["action_output_key"].(string); ok {
					actionOutKey = attrPath
				}

				// Use ColumnOrder to determine sequence order
				// The first processor column should be sequenceOrder 1
				actionSequences = append(actionSequences, WaterfallActionSequenceResponse{
					ActionID:      *col.ActionID,
					ActionOutKey:  actionOutKey,
					AttributeType: col.DataType,
					SequenceOrder: col.ColumnOrder,
				})
			}
		}
	}

	// Sort action sequences by sequence order
	sortActionSequences(actionSequences)

	// Convert ValidationConfig
	var validationConfig map[string]interface{}
	if group.ValidationConfig != nil {
		if vMap, ok := group.ValidationConfig.(map[string]interface{}); ok {
			validationConfig = vMap
		}
	}

	// Convert ConditionConfig
	var conditionConfig map[string]interface{}
	if group.ConditionConfig != nil {
		if cMap, ok := group.ConditionConfig.(map[string]interface{}); ok {
			conditionConfig = cMap
		}
	}

	return &WaterfallGroupResponse{
		ID:                                 group.ID,
		TableInstanceID:                    *group.TableInstanceID,
		Name:                               group.Name,
		Description:                        group.Description,
		StopOnFirstSuccess:                 group.StopOnFirstSuccess,
		MaxProvidersToTry:                  group.MaxProvidersToTry,
		AggregatedRequiredInputColumnIDs:   group.AggregatedRequiredInputColumnIDs,
		AggregatedRequiredInputColumnNames: group.AggregatedRequiredInputColumnNames,
		AggregatedInputMapping:             convertJSONBToMap(group.AggregatedInputMapping),
		TemplateAggregatedInputMapping:     nil,
		ValidationConfig:                   validationConfig,
		AdditionalSettings:                 map[string]interface{}(group.AdditionalSettings),
		RunSettings:                        map[string]interface{}(group.RunSettings),
		ConditionConfig:                    conditionConfig,
		CreditCostEstimate:                 group.CreditCostEstimate,
		TableColumns:                       columns,
		WaterFallActionSequences:           actionSequences,
		ActionSequenceDetails:              nil, // Will be populated by ToWaterfallGroupResponseWithActions
		CreatedAt:                          group.CreatedAt,
		UpdatedAt:                          group.UpdatedAt,
	}
}

// ToWaterfallGroupResponseWithActions converts a models.WaterfallGroup to WaterfallGroupResponse with action details
func ToWaterfallGroupResponseWithActions(group *models.WaterfallGroup, actions []models.ActionRegistry) *WaterfallGroupResponse {
	if group == nil {
		return nil
	}

	// Convert table columns
	columns := make([]WaterfallGroupColumnResponse, len(group.TableColumns))
	for i, col := range group.TableColumns {
		columns[i] = WaterfallGroupColumnResponse{
			ID:          col.ID,
			ColumnName:  col.ColumnName,
			DisplayName: col.DisplayName,
			ColumnType:  col.ColumnType,
			DataType:    col.DataType,
			ColumnOrder: col.ColumnOrder,
			ActionID:    col.ActionID,
			AccountID:   col.AccountID,
		}
	}

	// Convert processor columns to action sequences
	actionSequences := make([]WaterfallActionSequenceResponse, 0)
	for _, col := range group.TableColumns {
		if col.ColumnType == "processor" && col.ActionID != nil {
			actionOutKey := ""
			// Safely extract action_output_key from ProcessorConfig
			if col.ProcessorConfig != nil {
				if processorConfigMap, ok := col.ProcessorConfig.(map[string]interface{}); ok {
					if attrPath, ok := processorConfigMap["action_output_key"].(string); ok {
						actionOutKey = attrPath
					}
				}
			}

			// Use ColumnOrder to determine sequence order
			// The first processor column should be sequenceOrder 1
			actionSequences = append(actionSequences, WaterfallActionSequenceResponse{
				ActionID:      *col.ActionID,
				ActionOutKey:  actionOutKey,
				AttributeType: col.DataType,
				SequenceOrder: col.ColumnOrder,
			})
		}
	}

	// Sort action sequences by sequence order
	sortActionSequences(actionSequences)

	// Build action details map
	actionMap := make(map[string]*models.ActionRegistry)
	for i := range actions {
		actionMap[actions[i].ID] = &actions[i]
	}

	// Populate action sequence details using the sorted actionSequences
	responseActionSequenceDetails := make([]WaterfallActionSequenceDetail, 0)
	for _, actionSeq := range actionSequences {
		if action, exists := actionMap[actionSeq.ActionID]; exists {
			iconURL := ""
			if action.IconURL != nil {
				iconURL = *action.IconURL
			}
			var packageName *string
			if action.Package != nil {
				packageName = &action.Package.DisplayName
			}
			responseActionSequenceDetails = append(responseActionSequenceDetails, WaterfallActionSequenceDetail{
				ActionID:      action.ID,
				ActionName:    action.DisplayName,
				IconURL:       iconURL,
				SequenceOrder: actionSeq.SequenceOrder,
				PackageID:     action.PackageID,
				PackageName:   packageName,
			})
		}
	}

	// Convert ValidationConfig
	var validationConfig map[string]interface{}
	if group.ValidationConfig != nil {
		if vMap, ok := group.ValidationConfig.(map[string]interface{}); ok {
			validationConfig = vMap
		}
	}

	// Convert ConditionConfig
	var conditionConfig map[string]interface{}
	if group.ConditionConfig != nil {
		if cMap, ok := group.ConditionConfig.(map[string]interface{}); ok {
			conditionConfig = cMap
		}
	}

	return &WaterfallGroupResponse{
		ID:                                 group.ID,
		TableInstanceID:                    *group.TableInstanceID,
		Name:                               group.Name,
		Description:                        group.Description,
		StopOnFirstSuccess:                 group.StopOnFirstSuccess,
		MaxProvidersToTry:                  group.MaxProvidersToTry,
		AggregatedRequiredInputColumnIDs:   group.AggregatedRequiredInputColumnIDs,
		AggregatedRequiredInputColumnNames: group.AggregatedRequiredInputColumnNames,
		AggregatedInputMapping:             convertJSONBToMap(group.AggregatedInputMapping),
		TemplateAggregatedInputMapping:     nil,
		ValidationConfig:                   validationConfig,
		AdditionalSettings:                 map[string]interface{}(group.AdditionalSettings),
		RunSettings:                        map[string]interface{}(group.RunSettings),
		ConditionConfig:                    conditionConfig,
		CreditCostEstimate:                 group.CreditCostEstimate,
		TableColumns:                       columns,
		WaterFallActionSequences:           actionSequences,
		ActionSequenceDetails:              responseActionSequenceDetails,
		CreatedAt:                          group.CreatedAt,
		UpdatedAt:                          group.UpdatedAt,
	}
}

// sortActionSequences sorts action sequences by sequence order
func sortActionSequences(seqs []WaterfallActionSequenceResponse) {
	for i := 0; i < len(seqs); i++ {
		for j := i + 1; j < len(seqs); j++ {
			if seqs[i].SequenceOrder > seqs[j].SequenceOrder {
				seqs[i], seqs[j] = seqs[j], seqs[i]
			}
		}
	}
}

// convertJSONBToMap converts json.RawMessage to map[string]interface{}
func convertJSONBToMap(data json.RawMessage) map[string]interface{} {
	if data == nil {
		return nil
	}
	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil
	}
	return result
}
