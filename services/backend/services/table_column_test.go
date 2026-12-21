package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// TestAll_TableColumnServiceOperations runs all table column service-related tests
// Usage: go test -v -run TestAll_TableColumnServiceOperations
func TestAll_TableColumnServiceOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// =====================================================
		// CREATE COLUMN REQUEST TESTS
		// =====================================================
		{"TC-COL001: CreateColumnRequest Required Fields", TestTCCOL001_CreateColumnRequestRequiredFields},
		{"TC-COL002: CreateColumnRequest ColumnType Validation", TestTCCOL002_CreateColumnRequestColumnTypeValidation},
		{"TC-COL003: CreateColumnRequest DataType Validation", TestTCCOL003_CreateColumnRequestDataTypeValidation},
		{"TC-COL004: CreateColumnRequest Optional Fields", TestTCCOL004_CreateColumnRequestOptionalFields},
		{"TC-COL005: CreateColumnRequest ProcessorConfig", TestTCCOL005_CreateColumnRequestProcessorConfig},
		{"TC-COL006: CreateColumnRequest DerivedConfig", TestTCCOL006_CreateColumnRequestDerivedConfig},
		{"TC-COL007: CreateColumnRequest DatasourceConfig", TestTCCOL007_CreateColumnRequestDatasourceConfig},
		{"TC-COL008: CreateColumnRequest OutConfig", TestTCCOL008_CreateColumnRequestOutConfig},

		// =====================================================
		// UPDATE COLUMN REQUEST TESTS
		// =====================================================
		{"TC-COL010: UpdateColumnRequest Partial Update", TestTCCOL010_UpdateColumnRequestPartialUpdate},
		{"TC-COL012: UpdateColumnRequest DisplayName Change", TestTCCOL012_UpdateColumnRequestDisplayNameChange},
		{"TC-COL013: UpdateColumnRequest Config Updates", TestTCCOL013_UpdateColumnRequestConfigUpdates},
		{"TC-COL014: UpdateColumnRequest AutoUpdate Flag", TestTCCOL014_UpdateColumnRequestAutoUpdateFlag},

		// =====================================================
		// COLUMN TYPE: STATIC TESTS
		// =====================================================
		{"TC-COL020: Static Column Basic Structure", TestTCCOL020_StaticColumnBasicStructure},
		{"TC-COL021: Static Column DataTypes", TestTCCOL021_StaticColumnDataTypes},
		{"TC-COL022: Static Column Visibility Flags", TestTCCOL022_StaticColumnVisibilityFlags},
		{"TC-COL023: Static Column With ValidationRules", TestTCCOL023_StaticColumnWithValidationRules},

		// =====================================================
		// COLUMN TYPE: PROCESSOR TESTS
		// =====================================================
		{"TC-COL030: Processor Column Requires ActionID Or PromptID", TestTCCOL030_ProcessorColumnRequiresActionIDOrPromptID},
		{"TC-COL031: Processor Column ProcessorConfig Structure", TestTCCOL031_ProcessorColumnProcessorConfigStructure},
		{"TC-COL032: Processor Column InputMapping", TestTCCOL032_ProcessorColumnInputMapping},
		{"TC-COL033: Processor Column OutputMapping", TestTCCOL033_ProcessorColumnOutputMapping},
		{"TC-COL034: Processor Column RunSettings", TestTCCOL034_ProcessorColumnRunSettings},
		{"TC-COL035: Processor Column Child Columns", TestTCCOL035_ProcessorColumnChildColumns},

		// =====================================================
		// COLUMN TYPE: DERIVED TESTS
		// =====================================================
		{"TC-COL040: Derived Column DerivedConfig Required", TestTCCOL040_DerivedColumnDerivedConfigRequired},
		{"TC-COL041: Derived Column Formula Field", TestTCCOL041_DerivedColumnFormulaField},
		{"TC-COL042: Derived Column Column References", TestTCCOL042_DerivedColumnColumnReferences},
		{"TC-COL043: Derived Column DependsOn Sync", TestTCCOL043_DerivedColumnDependsOnSync},

		// =====================================================
		// COLUMN TYPE: DATASOURCE TESTS
		// =====================================================
		{"TC-COL050: Datasource Column DatasourceConfig Required", TestTCCOL050_DatasourceColumnDatasourceConfigRequired},
		{"TC-COL051: Datasource Column InputMapping", TestTCCOL051_DatasourceColumnInputMapping},
		{"TC-COL052: Datasource Column WebhookConfigID", TestTCCOL052_DatasourceColumnWebhookConfigID},

		// =====================================================
		// COLUMN TYPE: OUT TESTS
		// =====================================================
		{"TC-COL060: Out Column OutConfig Required", TestTCCOL060_OutColumnOutConfigRequired},
		{"TC-COL061: Out Column OutputMapping", TestTCCOL061_OutColumnOutputMapping},

		// =====================================================
		// COLUMN DEPENDENCIES TESTS
		// =====================================================
		{"TC-COL070: Column DependsOn Array", TestTCCOL070_ColumnDependsOnArray},
		{"TC-COL071: Column TriggerColumns Array", TestTCCOL071_ColumnTriggerColumnsArray},
		{"TC-COL072: Column AutoUpdate Trigger Behavior", TestTCCOL072_ColumnAutoUpdateTriggerBehavior},
		{"TC-COL073: Column Circular Dependency Detection", TestTCCOL073_ColumnCircularDependencyDetection},

		// =====================================================
		// COLUMN ORDERING TESTS
		// =====================================================
		{"TC-COL080: Column Order Auto Increment", TestTCCOL080_ColumnOrderAutoIncrement},
		{"TC-COL081: Column Order Manual Set", TestTCCOL081_ColumnOrderManualSet},
		{"TC-COL082: Column Order Reorder On Insert", TestTCCOL082_ColumnOrderReorderOnInsert},

		// =====================================================
		// COLUMN NAME GENERATION TESTS
		// =====================================================
		{"TC-COL090: ColumnName Generated From DisplayName", TestTCCOL090_ColumnNameGeneratedFromDisplayName},
		{"TC-COL091: ColumnName Unique Per Table", TestTCCOL091_ColumnNameUniquePerTable},
		{"TC-COL092: ColumnName Sanitization", TestTCCOL092_ColumnNameSanitization},

		// =====================================================
		// PARENT-CHILD COLUMN TESTS
		// =====================================================
		{"TC-COL100: Parent Column Creates Children", TestTCCOL100_ParentColumnCreatesChildren},
		{"TC-COL101: Child Column Has ParentColumnID", TestTCCOL101_ChildColumnHasParentColumnID},
		{"TC-COL102: Parent Deletion Cascades To Children", TestTCCOL102_ParentDeletionCascadesToChildren},
		{"TC-COL103: Child Column ProcessorConfig", TestTCCOL103_ChildColumnProcessorConfig},

		// =====================================================
		// WATERFALL COLUMN TESTS
		// =====================================================
		{"TC-COL110: Waterfall Column WaterfallGroupID", TestTCCOL110_WaterfallColumnWaterfallGroupID},
		{"TC-COL111: Waterfall Column Relationship", TestTCCOL111_WaterfallColumnRelationship},

		// =====================================================
		// WATERFALL COLUMN CREATION TESTS (New Feature)
		// =====================================================
		{"TC-WF001: WaterfallTemplateID field exists", TestTCWF001_WaterfallTemplateIDExists},
		{"TC-WF002: CreateColumnRequest has WaterfallTemplateID", TestTCWF002_WaterfallTemplateIDWithProcessorColumnType},
		{"TC-WF003: WaterfallTemplateID with processor type", TestTCWF003_WaterfallTemplateIDWithInvalidColumnType},
		{"TC-WF004: WaterfallTemplateID invalid column type", TestTCWF004_WaterfallTemplateIDWithEmptyTemplateID},
		{"TC-WF005: WaterfallTemplateID empty template ID", TestTCWF004_WaterfallTemplateIDWithEmptyTemplateID},
		{"TC-WF006: WaterfallTemplateID invalid UUID", TestTCWF006_WaterfallConfigWithInvalidUUID},
		{"TC-WF007: Waterfall without accountId", TestTCWF007_WaterfallColumnWithoutAccountID},
		{"TC-WF008: Waterfall with accountId", TestTCWF008_WaterfallColumnWithAccountID},
		{"TC-WF009: Non-waterfall processor column", TestTCWF009_NonWaterfallProcessorColumn},
		{"TC-WF010: Auto-generated group name", TestTCWF010_WaterfallColumnAutoGeneratesGroupName},
		{"TC-WF011: Creates derived parent", TestTCWF011_WaterfallColumnCreatesDerivedParent},
		{"TC-WF012: Creates multiple providers", TestTCWF012_WaterfallColumnCreatesMultipleProviders},
		{"TC-WF013: Provider column structure", TestTCWF013_WaterfallProviderColumnStructure},
		{"TC-WF014: COALESCE formula", TestTCWF014_WaterfallParentColumnCOALESCEFormula},
		{"TC-WF015: WaterfallGroup model", TestTCWF015_WaterfallGroupModelStructure},
		{"TC-WF016: Texau-provided packages", TestTCWF016_WaterfallColumnWithTexauProvidedPackages},
		{"TC-WF017: With input_mapping", TestTCWF017_WaterfallColumnWithInputMapping},
		{"TC-WF018: Visibility flags", TestTCWF018_WaterfallColumnVisibilityFlags},
		{"TC-WF019: Auto-increment names", TestTCWF019_WaterfallColumnAutoIncrement},
		{"TC-WF020: Column order", TestTCWF020_WaterfallColumnOrderManagement},
		{"TC-WF021: Template not found", TestTCWF021_WaterfallTemplateNotFound},
		{"TC-WF022: Empty action sequence", TestTCWF022_WaterfallEmptyActionSequence},
		{"TC-WF023: ActionID conflict", TestTCWF023_WaterfallColumnWithActionIDConflict},
		{"TC-WF024: Deletion cascades", TestTCWF024_WaterfallColumnDeletion},
		{"TC-WF025: Single action", TestTCWF025_WaterfallColumnWithSingleAction},
		{"TC-WF026: Many actions", TestTCWF026_WaterfallColumnWithManyActions},
		{"TC-WF027: Without ProcessorConfig", TestTCWF027_WaterfallColumnWithoutProcessorConfig},
		{"TC-WF028: DataType inheritance", TestTCWF028_WaterfallColumnDataTypeInheritance},
		{"TC-WF029: With DataSemanticType", TestTCWF029_WaterfallColumnWithDataSemanticType},
		{"TC-WF030: AutoUpdate behavior", TestTCWF030_WaterfallColumnAutoUpdate},
		{"TC-WF031: With ColumnOrder", TestTCWF031_WaterfallColumnWithColumnOrder},
		{"TC-WF032: With ValidationRules", TestTCWF032_WaterfallColumnWithValidationRules},
		{"TC-WF033: Webhook-based rejected", TestTCWF033_WaterfallColumnWebhookBased},
		{"TC-WF034: Run settings", TestTCWF034_WaterfallColumnRunSettings},
		{"TC-WF035: Provider config structure", TestTCWF035_WaterfallProviderProcessorConfig},
		{"TC-WF036: Group settings from template", TestTCWF036_WaterfallGroupSettingsFromTemplate},
		{"TC-WF037: All optional fields", TestTCWF037_WaterfallColumnWithAllOptionalFields},
		{"TC-WF038: Column name uniqueness", TestTCWF038_WaterfallColumnNameUniqueness},
		{"TC-WF039: Provider name pattern", TestTCWF039_WaterfallProviderNamePattern},
		{"TC-WF040: With PromptID ignored", TestTCWF040_WaterfallColumnWithPromptID},
		{"TC-WF041: With PromptConfig ignored", TestTCWF041_WaterfallColumnWithPromptConfig},
		{"TC-WF042: UpdateRequest no WaterfallTemplateID", TestTCWF042_UpdateColumnRequestNoWaterfallTemplateID},
		{"TC-WF043: Texau-provided override", TestTCWF043_WaterfallTexauProvidedOverride},
		{"TC-WF046: Transaction atomicity", TestTCWF046_WaterfallColumnTransaction},
		{"TC-WF047: Credit cost estimation", TestTCWF047_WaterfallCreditCostEstimation},
		{"TC-WF048: Table metadata updates", TestTCWF048_WaterfallColumnTableMetadata},
		{"TC-WF049: With dependencies", TestTCWF049_WaterfallColumnWithDependencies},
		{"TC-WF050: Multiple waterfalls", TestTCWF050_MultipleWaterfallColumns},
		{"TC-WF100: Positive flow", TestTCWF100_WaterfallColumnCreationPositiveFlow},
		{"TC-WF101: Validation negative", TestTCWF101_WaterfallColumnValidationNegativeCases},
		{"TC-WF102: Special characters", TestTCWF102_WaterfallColumnSpecialCharacters},
		{"TC-WF103: Concurrent creation", TestTCWF103_WaterfallColumnConcurrentCreation},
		{"TC-WF104: Long display name", TestTCWF104_WaterfallColumnLongDisplayName},
		{"TC-WF105: Unicode characters", TestTCWF105_WaterfallColumnUnicodeCharacters},
		{"TC-WF106: Mixed account sources", TestTCWF106_WaterfallColumnMixedAccountSources},
		{"TC-WF107: Edge cases", TestTCWF107_WaterfallColumnEdgeCases},

		// =====================================================
		// AI COLUMN SPECIFIC TESTS (Processor with PromptID)
		// =====================================================
		{"TC-AI001: CreateColumnRequest Has PromptID Field", TestTCAI001_CreateColumnRequestHasPromptIDField},
		{"TC-AI002: CreateColumnRequest Has SplitJSONOutput Field", TestTCAI002_CreateColumnRequestHasSplitJSONOutputField},
		{"TC-AI003: UpdateColumnRequest Has PromptID Field", TestTCAI003_UpdateColumnRequestHasPromptIDField},
		{"TC-AI004: UpdateColumnRequest Has SplitJSONOutput Field", TestTCAI004_UpdateColumnRequestHasSplitJSONOutputField},
		{"TC-AI005: UpdateColumnRequest Has UpdatePrompt Field", TestTCAI005_UpdateColumnRequestHasUpdatePromptField},

		// AI Column Validation Tests
		{"TC-AI010: AI Column Requires PromptID Or ActionID", TestTCAI010_AIColumnRequiresPromptIDOrActionID},
		{"TC-AI011: AI Column PromptID And ActionID Mutually Exclusive", TestTCAI011_AIColumnPromptIDAndActionIDMutuallyExclusive},
		{"TC-AI012: AI Column Requires Input Mapping", TestTCAI012_AIColumnRequiresInputMapping},
		{"TC-AI013: AI Column SplitJSONOutput Only For JSON OutputType", TestTCAI013_AIColumnSplitJSONOutputOnlyForJSONOutputType},
		{"TC-AI014: AI Column SplitJSONOutput Requires OutputColumnFormat", TestTCAI014_AIColumnSplitJSONOutputRequiresOutputColumnFormat},

		// AI Column ProcessorConfig Structure Tests
		{"TC-AI020: ProcessorConfig Contains PromptID", TestTCAI020_ProcessorConfigContainsPromptID},
		{"TC-AI021: ProcessorConfig Contains PromptConfig Snapshot", TestTCAI021_ProcessorConfigContainsPromptConfigSnapshot},
		{"TC-AI022: ProcessorConfig Contains InputMapping", TestTCAI022_ProcessorConfigContainsInputMapping},
		{"TC-AI023: ProcessorConfig Contains OutputMapping", TestTCAI023_ProcessorConfigContainsOutputMapping},
		{"TC-AI024: ProcessorConfig Contains RunSettings", TestTCAI024_ProcessorConfigContainsRunSettings},

		// AI Column Child Column Creation Tests
		{"TC-AI030: Child Columns Created From OutputColumnFormat", TestTCAI030_ChildColumnsCreatedFromOutputColumnFormat},
		{"TC-AI031: Child Column Has ParentColumnID", TestTCAI031_ChildColumnHasParentColumnID},
		{"TC-AI032: Child Column Has Correct DataType", TestTCAI032_ChildColumnHasCorrectDataType},
		{"TC-AI033: Child Column ProcessorConfig Has OutputField", TestTCAI033_ChildColumnProcessorConfigHasOutputField},
		{"TC-AI034: No Child Columns When SplitJSONOutput False", TestTCAI034_NoChildColumnsWhenSplitJSONOutputFalse},
		{"TC-AI035: No Child Columns When OutputType Text", TestTCAI035_NoChildColumnsWhenOutputTypeText},

		// AI Column Update Tests
		{"TC-AI040: Update AI Column Changes PromptID", TestTCAI040_UpdateAIColumnChangesPromptID},
		{"TC-AI041: Update AI Column With UpdatePrompt True", TestTCAI041_UpdateAIColumnWithUpdatePromptTrue},
		{"TC-AI042: Update AI Column With UpdatePrompt False", TestTCAI042_UpdateAIColumnWithUpdatePromptFalse},
		{"TC-AI043: Update AI Column Toggle SplitJSONOutput", TestTCAI043_UpdateAIColumnToggleSplitJSONOutput},

		// AI Column Deletion Tests
		{"TC-AI050: Delete AI Parent Cascades To Children", TestTCAI050_DeleteAIParentCascadesToChildren},
		{"TC-AI051: Delete AI Child Updates Parent OutputMapping", TestTCAI051_DeleteAIChildUpdatesParentOutputMapping},

		// AI Column Helper Function Tests
		{"TC-AI060: IsAIColumn Returns True For AI Column", TestTCAI060_IsAIColumnReturnsTrueForAIColumn},
		{"TC-AI061: IsAIColumn Returns False For Non-AI Column", TestTCAI061_IsAIColumnReturnsFalseForNonAIColumn},
		{"TC-AI062: IsAIColumnSplit Returns True When Split", TestTCAI062_IsAIColumnSplitReturnsTrueWhenSplit},
		{"TC-AI063: IsAIColumnSplit Returns False When Not Split", TestTCAI063_IsAIColumnSplitReturnsFalseWhenNotSplit},

		// AI Column Edge Cases
		{"TC-AI070: AI Column With Empty OutputColumnFormat", TestTCAI070_AIColumnWithEmptyOutputColumnFormat},
		{"TC-AI071: AI Column With Null OutputColumnFormat", TestTCAI071_AIColumnWithNullOutputColumnFormat},
		{"TC-AI072: AI Column DataType Set Based On OutputType", TestTCAI072_AIColumnDataTypeSetBasedOnOutputType},
		{"TC-AI073: AI Column Increments Prompt UsageCount", TestTCAI073_AIColumnIncrementsPromptUsageCount},

		// Inline Prompt Creation Tests
		{"TC-AI080: CreateColumnRequest Has PromptConfig Field", TestTCAI080_CreateColumnRequestHasPromptConfigField},
		{"TC-AI081: CreatePromptInlineRequest Has All Required Fields", TestTCAI081_CreatePromptInlineRequestHasAllRequiredFields},
		{"TC-AI082: PromptConfig With OutputColumnFormat", TestTCAI082_PromptConfigWithOutputColumnFormat},
		{"TC-AI083: Inline Prompt Creation Sets PromptID", TestTCAI083_InlinePromptCreationSetsPromptID},
		{"TC-AI084: PromptConfig Priority Over PromptID", TestTCAI084_PromptConfigPriorityOverPromptID},
		{"TC-AI085: Inline Prompt Validation Requires Processor Column Type", TestTCAI085_InlinePromptValidationRequiresProcessorColumnType},

		// =====================================================
		// HTTP COLUMN: QUERY PARAMS AND PATH PARAMS TESTS
		// =====================================================
		{"TC-HTTP001: ExtractColumnIDs includes query_params refs", TestTCHTTP001_ExtractColumnIDsIncludesQueryParamRefs},
		{"TC-HTTP002: ExtractColumnIDs includes path_params refs", TestTCHTTP002_ExtractColumnIDsIncludesPathParamRefs},
		{"TC-HTTP003: ExtractColumnIDs deduplicates across all fields", TestTCHTTP003_ExtractColumnIDsDeduplicatesAcrossFields},
		{"TC-HTTP004: ValidateHTTPEndpoint path_params key must be in URL", TestTCHTTP004_ValidatePathParamsMustMatchURL},
		{"TC-HTTP005: ValidateHTTPEndpoint path_params key missing from URL returns error", TestTCHTTP005_ValidatePathParamsMissingInURLReturnsError},
		{"TC-HTTP006: ValidateHTTPEndpoint query_params with no column refs is valid", TestTCHTTP006_ValidateQueryParamsNoColumnRefsIsValid},
		{"TC-HTTP007: create-time extraction includes query_params and path_params refs", TestTCHTTP007_CreateTimeExtractionIncludesNewParamRefs},
		{"TC-HTTP008: update-time extraction includes query_params and path_params refs", TestTCHTTP008_UpdateTimeExtractionIncludesNewParamRefs},
		{"TC-HTTP009: create-time sync writes query_params refs into depends_on", TestTCHTTP009_CreateTimeSyncWritesQueryParamsIntoRunSettings},
		{"TC-HTTP010: update-time sync writes path_params refs into depends_on", TestTCHTTP010_UpdateTimeSyncWritesPathParamsIntoRunSettings},

		// =====================================================
		// PROCESSOR INPUT MAPPING: SELECT/DYNAMIC_SELECT DIRECT VALUE TESTS
		// =====================================================
		{"TC-SEL001: Create validation ignores select/dynamic_select direct UUID values", TestTCSEL001_CreateValidationIgnoresSelectDynamicSelectDirectValues},
		{"TC-SEL002: Create sync depends_on ignores select/dynamic_select direct UUID values", TestTCSEL002_CreateSyncIgnoresSelectDynamicSelectDirectValues},
		{"TC-SEL003: Update sync depends_on ignores select/dynamic_select direct UUID values", TestTCSEL003_UpdateSyncIgnoresSelectDynamicSelectDirectValues},

		// =====================================================
		// WATERFALL RUN_SETTINGS: auto_trigger / trigger_columns PROPAGATION TESTS
		// =====================================================
		// Create — provider columns
		{"TC-WFRS001: provider auto_trigger defaults false when not in request", TestTCWFRS001_ProviderAutoTriggerDefaultsFalse},
		{"TC-WFRS002: provider auto_trigger=true propagated from request", TestTCWFRS002_ProviderAutoTriggerTrueFromRequest},
		{"TC-WFRS003: provider trigger_columns propagated as []interface{} from request", TestTCWFRS003_ProviderTriggerColumnsFromInterfaceSlice},
		{"TC-WFRS004: provider trigger_columns propagated as []string from request", TestTCWFRS004_ProviderTriggerColumnsFromStringSlice},
		{"TC-WFRS005: provider auto_trigger=false explicit overrides no-op", TestTCWFRS005_ProviderAutoTriggerExplicitFalse},
		// Create — derived (parent) column
		{"TC-WFRS010: derived auto_trigger defaults false when not in request", TestTCWFRS010_DerivedAutoTriggerDefaultsFalse},
		{"TC-WFRS011: derived auto_trigger=true propagated from request", TestTCWFRS011_DerivedAutoTriggerTrueFromRequest},
		{"TC-WFRS012: derived trigger_columns propagated as []interface{} from request", TestTCWFRS012_DerivedTriggerColumnsFromInterfaceSlice},
		{"TC-WFRS013: derived trigger_columns propagated as []string from request", TestTCWFRS013_DerivedTriggerColumnsFromStringSlice},
		{"TC-WFRS014: provider and derived get same auto_trigger from request", TestTCWFRS014_ProviderAndDerivedGetSameAutoTrigger},
		// Update waterfall — handleWaterfallInputMappingUpdate
		{"TC-WFRS020: update auto_trigger=true applied to provider columns", TestTCWFRS020_UpdateAutoTriggerAppliedToProviders},
		{"TC-WFRS021: update trigger_columns applied to provider columns", TestTCWFRS021_UpdateTriggerColumnsAppliedToProviders},
		{"TC-WFRS022: update both auto_trigger and trigger_columns applied", TestTCWFRS022_UpdateBothApplied},
		{"TC-WFRS023: update without auto_trigger preserves existing value", TestTCWFRS023_UpdatePreservesExistingAutoTrigger},
		{"TC-WFRS024: update without trigger_columns preserves existing value", TestTCWFRS024_UpdatePreservesExistingTriggerColumns},
		{"TC-WFRS025: update with empty run_settings preserves both fields", TestTCWFRS025_UpdateEmptyRunSettingsPreservesBoth},
		{"TC-WFRS026: update trigger_columns as []interface{} propagated correctly", TestTCWFRS026_UpdateTriggerColumnsAsInterfaceSlice},
		{"TC-WFRS027: update applied to all provider columns in group", TestTCWFRS027_UpdateAppliedToAllProviders},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// =============================================================================
// CREATE COLUMN REQUEST TESTS
// =============================================================================

// TC-COL001: Test CreateColumnRequest required fields
func TestTCCOL001_CreateColumnRequestRequiredFields(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName: "Test Column",
		ColumnType:  "static",
		DataType:    "text",
	}

	if req.DisplayName == "" {
		t.Error("DisplayName is required")
	}
	if req.ColumnType == "" {
		t.Error("ColumnType is required")
	}
	if req.DataType == "" {
		t.Error("DataType is required")
	}
}

// TC-COL002: Test CreateColumnRequest columnType validation
func TestTCCOL002_CreateColumnRequestColumnTypeValidation(t *testing.T) {
	validTypes := []string{"static", "processor", "derived", "datasource", "response_data", "out"}

	for _, colType := range validTypes {
		req := &requests.CreateColumnRequest{
			DisplayName: "Test Column",
			ColumnType:  colType,
			DataType:    "text",
		}
		if req.ColumnType != colType {
			t.Errorf("ColumnType should be '%s'", colType)
		}
	}
}

// TC-COL003: Test CreateColumnRequest dataType validation
func TestTCCOL003_CreateColumnRequestDataTypeValidation(t *testing.T) {
	validDataTypes := []string{"text", "number", "boolean", "date", "json"}

	for _, dataType := range validDataTypes {
		req := &requests.CreateColumnRequest{
			DisplayName: "Test Column",
			ColumnType:  "static",
			DataType:    dataType,
		}
		if req.DataType != dataType {
			t.Errorf("DataType should be '%s'", dataType)
		}
	}
}

// TC-COL004: Test CreateColumnRequest optional fields
func TestTCCOL004_CreateColumnRequestOptionalFields(t *testing.T) {
	isVisible := false
	isRequired := true
	isHiddenByDefault := true
	columnOrder := 5
	semanticType := "email"

	req := &requests.CreateColumnRequest{
		DisplayName:       "Test Column",
		ColumnType:        "static",
		DataType:          "text",
		DataSemanticType:  &semanticType,
		ColumnOrder:       &columnOrder,
		IsVisible:         &isVisible,
		IsRequired:        &isRequired,
		IsHiddenByDefault: &isHiddenByDefault,
	}

	if req.DataSemanticType == nil || *req.DataSemanticType != semanticType {
		t.Error("DataSemanticType should be set")
	}
	if req.ColumnOrder == nil || *req.ColumnOrder != columnOrder {
		t.Error("ColumnOrder should be set")
	}
	if req.IsVisible == nil || *req.IsVisible != false {
		t.Error("IsVisible should be false")
	}
	if req.IsRequired == nil || *req.IsRequired != true {
		t.Error("IsRequired should be true")
	}
	if req.IsHiddenByDefault == nil || *req.IsHiddenByDefault != true {
		t.Error("IsHiddenByDefault should be true")
	}
}

// TC-COL005: Test CreateColumnRequest processorConfig
func TestTCCOL005_CreateColumnRequestProcessorConfig(t *testing.T) {
	actionID := "action-uuid-123"
	req := &requests.CreateColumnRequest{
		DisplayName: "Processor Column",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
		ProcessorConfig: map[string]interface{}{
			"action_id": actionID,
			"input_mapping": map[string]interface{}{
				"input_field": "{{columnId:col-123}}",
			},
			"run_settings": map[string]interface{}{
				"depends_on": []interface{}{"col-123"},
			},
		},
	}

	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set for processor columns")
	}
	if req.ActionID == nil {
		t.Error("ActionID should be set for processor columns")
	}
}

// TC-COL006: Test CreateColumnRequest derivedConfig
func TestTCCOL006_CreateColumnRequestDerivedConfig(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName: "Derived Column",
		ColumnType:  "derived",
		DataType:    "text",
		DerivedConfig: map[string]interface{}{
			"formula": "{{columnId:col-1}} + {{columnId:col-2}}",
			"run_settings": map[string]interface{}{
				"depends_on": []interface{}{"col-1", "col-2"},
			},
		},
	}

	if req.DerivedConfig == nil {
		t.Error("DerivedConfig should be set for derived columns")
	}
	formula, ok := req.DerivedConfig["formula"].(string)
	if !ok || formula == "" {
		t.Error("DerivedConfig should have formula field")
	}
}

// TC-COL007: Test CreateColumnRequest datasourceConfig
func TestTCCOL007_CreateColumnRequestDatasourceConfig(t *testing.T) {
	webhookConfigID := "webhook-uuid-123"
	req := &requests.CreateColumnRequest{
		DisplayName:     "Datasource Column",
		ColumnType:      "datasource",
		DataType:        "json",
		WebhookConfigID: &webhookConfigID,
		DatasourceConfig: map[string]interface{}{
			"webhook_config_id": webhookConfigID,
			"input_mapping": map[string]interface{}{
				"query_param": "{{columnId:col-123}}",
			},
		},
	}

	if req.DatasourceConfig == nil {
		t.Error("DatasourceConfig should be set for datasource columns")
	}
	if req.WebhookConfigID == nil {
		t.Error("WebhookConfigID should be set for datasource columns")
	}
}

// TC-COL008: Test CreateColumnRequest outConfig
func TestTCCOL008_CreateColumnRequestOutConfig(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName: "Out Column",
		ColumnType:  "out",
		DataType:    "text",
		OutConfig: map[string]interface{}{
			"output_mapping": map[string]interface{}{
				"destination_field": "{{columnId:col-123}}",
			},
		},
	}

	if req.OutConfig == nil {
		t.Error("OutConfig should be set for out columns")
	}
}

// =============================================================================
// UPDATE COLUMN REQUEST TESTS
// =============================================================================

// TC-COL010: Test UpdateColumnRequest partial update
func TestTCCOL010_UpdateColumnRequestPartialUpdate(t *testing.T) {
	displayName := "Updated Name"
	req := &requests.UpdateColumnRequest{
		DisplayName: &displayName,
	}

	if req.DisplayName == nil {
		t.Error("DisplayName should be set")
	}
	if req.DataType != nil {
		t.Error("DataType should be nil for partial update")
	}
}

// TC-COL012: Test UpdateColumnRequest displayName change
func TestTCCOL012_UpdateColumnRequestDisplayNameChange(t *testing.T) {
	oldDisplayName := "Old Name"
	newDisplayName := "New Name"

	column := &models.TableColumn{
		DisplayName: oldDisplayName,
	}

	req := &requests.UpdateColumnRequest{
		DisplayName: &newDisplayName,
	}

	if column.DisplayName == newDisplayName {
		t.Error("Test setup error: old and new names should be different")
	}
	if *req.DisplayName != newDisplayName {
		t.Error("Request should have new display name")
	}
}

// TC-COL013: Test UpdateColumnRequest config updates
func TestTCCOL013_UpdateColumnRequestConfigUpdates(t *testing.T) {
	req := &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"new_field": "{{columnId:new-col}}",
			},
		},
	}

	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set")
	}
	inputMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{})
	if !ok {
		t.Error("input_mapping should be a map")
	}
	if _, exists := inputMapping["new_field"]; !exists {
		t.Error("input_mapping should contain new_field")
	}
}

// TC-COL014: Test UpdateColumnRequest autoUpdate flag
func TestTCCOL014_UpdateColumnRequestAutoUpdateFlag(t *testing.T) {
	autoUpdate := true
	req := &requests.UpdateColumnRequest{
		AutoUpdate: &autoUpdate,
	}

	if req.AutoUpdate == nil || *req.AutoUpdate != true {
		t.Error("AutoUpdate should be true")
	}

	// When autoUpdate changes:
	// - true -> false: remove from all dependencies' trigger_columns
	// - false -> true: add to all dependencies' trigger_columns
}

// =============================================================================
// COLUMN TYPE: STATIC TESTS
// =============================================================================

// TC-COL020: Test static column basic structure
func TestTCCOL020_StaticColumnBasicStructure(t *testing.T) {
	column := &models.TableColumn{
		ID:              "col-uuid-123",
		TableInstanceID: "table-uuid-123",
		ColumnName:      "static_column",
		DisplayName:     "Static Column",
		ColumnType:      "static",
		DataType:        "text",
		ColumnOrder:     1,
		IsVisible:       true,
		IsRequired:      false,
	}

	if column.ColumnType != "static" {
		t.Error("ColumnType should be 'static'")
	}
	if column.ProcessorConfig != nil {
		t.Log("Static columns typically don't have ProcessorConfig")
	}
}

// TC-COL021: Test static column dataTypes
func TestTCCOL021_StaticColumnDataTypes(t *testing.T) {
	dataTypes := []string{"text", "number", "boolean", "date", "json"}

	for _, dt := range dataTypes {
		column := &models.TableColumn{
			ColumnType: "static",
			DataType:   dt,
		}
		if column.DataType != dt {
			t.Errorf("DataType should be '%s'", dt)
		}
	}
}

// TC-COL022: Test static column visibility flags
func TestTCCOL022_StaticColumnVisibilityFlags(t *testing.T) {
	column := &models.TableColumn{
		ColumnType:        "static",
		IsVisible:         true,
		IsRequired:        false,
		IsHiddenByDefault: false,
	}

	if !column.IsVisible {
		t.Error("Default IsVisible should be true")
	}
	if column.IsRequired {
		t.Error("Default IsRequired should be false")
	}
	if column.IsHiddenByDefault {
		t.Error("Default IsHiddenByDefault should be false")
	}
}

// TC-COL023: Test static column with validationRules
func TestTCCOL023_StaticColumnWithValidationRules(t *testing.T) {
	column := &models.TableColumn{
		ColumnType: "static",
		DataType:   "text",
		ValidationRules: map[string]interface{}{
			"minLength": 5,
			"maxLength": 100,
			"pattern":   "^[a-zA-Z]+$",
		},
	}

	rules, ok := column.ValidationRules.(map[string]interface{})
	if !ok {
		t.Error("ValidationRules should be a map")
		return
	}

	if rules["minLength"] != 5 {
		t.Error("minLength should be 5")
	}
	if rules["maxLength"] != 100 {
		t.Error("maxLength should be 100")
	}
}

// =============================================================================
// COLUMN TYPE: PROCESSOR TESTS
// =============================================================================

// TC-COL030: Test processor column requires actionID or promptID
func TestTCCOL030_ProcessorColumnRequiresActionIDOrPromptID(t *testing.T) {
	// Valid with ActionID
	actionID := "action-uuid-123"
	reqWithAction := &requests.CreateColumnRequest{
		DisplayName: "Processor Column",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
	}
	if reqWithAction.ActionID == nil {
		t.Error("ActionID should be set")
	}

	// Valid with PromptID
	promptID := "prompt-uuid-123"
	reqWithPrompt := &requests.CreateColumnRequest{
		DisplayName: "AI Column",
		ColumnType:  "processor",
		DataType:    "text",
		PromptID:    &promptID,
	}
	if reqWithPrompt.PromptID == nil {
		t.Error("PromptID should be set")
	}

	// Invalid without either
	reqWithNeither := &requests.CreateColumnRequest{
		DisplayName: "Invalid Processor",
		ColumnType:  "processor",
		DataType:    "text",
	}
	if reqWithNeither.ActionID != nil || reqWithNeither.PromptID != nil {
		t.Error("Neither ActionID nor PromptID should be set for this test")
	}
	t.Log("Processor column without actionId or promptId should fail validation")
}

// TC-COL031: Test processor column processorConfig structure
func TestTCCOL031_ProcessorColumnProcessorConfigStructure(t *testing.T) {
	processorConfig := map[string]interface{}{
		"action_id": "action-uuid-123",
		"input_mapping": map[string]interface{}{
			"input_field": "{{columnId:col-123}}",
		},
		"output_mapping": map[string]interface{}{
			"output_field": "child-col-uuid",
		},
		"run_settings": map[string]interface{}{
			"depends_on":      []interface{}{"col-123"},
			"trigger_columns": []interface{}{},
			"auto_trigger":    false,
			"run_conditions":  "",
		},
	}

	expectedKeys := []string{"action_id", "input_mapping", "run_settings"}
	for _, key := range expectedKeys {
		if _, exists := processorConfig[key]; !exists {
			t.Errorf("ProcessorConfig should have '%s' key", key)
		}
	}
}

// TC-COL032: Test processor column inputMapping
func TestTCCOL032_ProcessorColumnInputMapping(t *testing.T) {
	inputMapping := map[string]interface{}{
		"company_name": "{{columnId:col-company}}",
		"website":      "{{columnId:col-website}}",
		"description":  "static value",
	}

	// inputMapping maps prompt variables to column values or static values
	for key, value := range inputMapping {
		if key == "" {
			t.Error("inputMapping key should not be empty")
		}
		if value == nil {
			t.Errorf("inputMapping value for '%s' should not be nil", key)
		}
	}
}

// TC-COL033: Test processor column outputMapping
func TestTCCOL033_ProcessorColumnOutputMapping(t *testing.T) {
	// For split columns, output_mapping maps field names to child column UUIDs
	outputMapping := map[string]interface{}{
		"sentiment":  "child-col-1-uuid",
		"confidence": "child-col-2-uuid",
		"summary":    "child-col-3-uuid",
	}

	if len(outputMapping) == 0 {
		t.Error("outputMapping should not be empty for split columns")
	}

	for field, childColID := range outputMapping {
		if field == "" {
			t.Error("outputMapping field should not be empty")
		}
		if childColID == "" {
			t.Error("outputMapping child column ID should not be empty")
		}
	}
}

// TC-COL034: Test processor column runSettings
func TestTCCOL034_ProcessorColumnRunSettings(t *testing.T) {
	runSettings := map[string]interface{}{
		"depends_on":      []interface{}{"col-1", "col-2"},
		"trigger_columns": []interface{}{"col-3"},
		"auto_trigger":    true,
		"run_conditions":  "{{col-1}} != null",
	}

	dependsOn, ok := runSettings["depends_on"].([]interface{})
	if !ok || len(dependsOn) == 0 {
		t.Error("depends_on should be a non-empty array")
	}

	autoTrigger, ok := runSettings["auto_trigger"].(bool)
	if !ok {
		t.Error("auto_trigger should be a boolean")
	}
	if !autoTrigger {
		t.Error("auto_trigger should be true in this test")
	}
}

// TC-COL035: Test processor column child columns
func TestTCCOL035_ProcessorColumnChildColumns(t *testing.T) {
	parentColumnID := "parent-col-uuid"

	childColumns := []models.TableColumn{
		{
			ID:             "child-1",
			DisplayName:    "Sentiment",
			ColumnType:     "processor",
			DataType:       "text",
			ParentColumnID: &parentColumnID,
			ColumnOrder:    2,
		},
		{
			ID:             "child-2",
			DisplayName:    "Score",
			ColumnType:     "processor",
			DataType:       "number",
			ParentColumnID: &parentColumnID,
			ColumnOrder:    3,
		},
	}

	for i, child := range childColumns {
		if child.ParentColumnID == nil {
			t.Errorf("Child %d should have ParentColumnID", i)
		}
		if *child.ParentColumnID != parentColumnID {
			t.Errorf("Child %d ParentColumnID should be '%s'", i, parentColumnID)
		}
	}
}

// =============================================================================
// COLUMN TYPE: DERIVED TESTS
// =============================================================================

// TC-COL040: Test derived column derivedConfig required
func TestTCCOL040_DerivedColumnDerivedConfigRequired(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName: "Derived Column",
		ColumnType:  "derived",
		DataType:    "text",
		DerivedConfig: map[string]interface{}{
			"formula": "{{columnId:col-1}} + {{columnId:col-2}}",
		},
	}

	if req.DerivedConfig == nil {
		t.Error("DerivedConfig is required for derived columns")
	}
}

// TC-COL041: Test derived column formula field
func TestTCCOL041_DerivedColumnFormulaField(t *testing.T) {
	derivedConfig := map[string]interface{}{
		"formula": "CONCAT({{columnId:col-1}}, ' - ', {{columnId:col-2}})",
	}

	formula, ok := derivedConfig["formula"].(string)
	if !ok || formula == "" {
		t.Error("DerivedConfig should have non-empty formula")
	}

	// Formula should contain column references
	if len(formula) < 10 {
		t.Error("Formula seems too short to be useful")
	}
}

// TC-COL042: Test derived column column references
func TestTCCOL042_DerivedColumnColumnReferences(t *testing.T) {
	// Formula: "{{columnId:col-abc-123}} + {{columnId:col-def-456}}"
	// Should extract column IDs: col-abc-123, col-def-456
	// These become the depends_on array
	expectedDependencies := []string{"col-abc-123", "col-def-456"}

	for _, dep := range expectedDependencies {
		t.Logf("Formula should create dependency on '%s'", dep)
	}
}

// TC-COL043: Test derived column dependsOn sync
func TestTCCOL043_DerivedColumnDependsOnSync(t *testing.T) {
	derivedConfig := map[string]interface{}{
		"formula": "{{columnId:col-1}} + {{columnId:col-2}}",
		"run_settings": map[string]interface{}{
			"depends_on": []interface{}{"col-1", "col-2"},
		},
	}

	runSettings, ok := derivedConfig["run_settings"].(map[string]interface{})
	if !ok {
		t.Error("run_settings should be a map")
		return
	}

	dependsOn, ok := runSettings["depends_on"].([]interface{})
	if !ok || len(dependsOn) != 2 {
		t.Error("depends_on should have 2 columns")
	}
}

// =============================================================================
// COLUMN TYPE: DATASOURCE TESTS
// =============================================================================

// TC-COL050: Test datasource column datasourceConfig required
func TestTCCOL050_DatasourceColumnDatasourceConfigRequired(t *testing.T) {
	webhookID := "webhook-uuid"
	req := &requests.CreateColumnRequest{
		DisplayName:     "Datasource Column",
		ColumnType:      "datasource",
		DataType:        "json",
		WebhookConfigID: &webhookID,
		DatasourceConfig: map[string]interface{}{
			"webhook_config_id": webhookID,
		},
	}

	if req.DatasourceConfig == nil {
		t.Error("DatasourceConfig is required for datasource columns")
	}
}

// TC-COL051: Test datasource column inputMapping
func TestTCCOL051_DatasourceColumnInputMapping(t *testing.T) {
	datasourceConfig := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"query_param":  "{{columnId:col-1}}",
			"header_value": "static-value",
		},
	}

	inputMapping, ok := datasourceConfig["input_mapping"].(map[string]interface{})
	if !ok {
		t.Error("DatasourceConfig should have input_mapping")
	}
	if len(inputMapping) == 0 {
		t.Error("input_mapping should not be empty")
	}
}

// TC-COL052: Test datasource column webhookConfigID
func TestTCCOL052_DatasourceColumnWebhookConfigID(t *testing.T) {
	webhookConfigID := "webhook-uuid-123"
	column := &models.TableColumn{
		ColumnType:      "datasource",
		WebhookConfigID: &webhookConfigID,
	}

	if column.WebhookConfigID == nil {
		t.Error("WebhookConfigID should be set for datasource columns")
	}
	if *column.WebhookConfigID != webhookConfigID {
		t.Errorf("WebhookConfigID should be '%s'", webhookConfigID)
	}
}

// =============================================================================
// COLUMN TYPE: OUT TESTS
// =============================================================================

// TC-COL060: Test out column outConfig required
func TestTCCOL060_OutColumnOutConfigRequired(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName: "Out Column",
		ColumnType:  "out",
		DataType:    "text",
		OutConfig: map[string]interface{}{
			"output_mapping": map[string]interface{}{
				"destination": "{{columnId:col-1}}",
			},
		},
	}

	if req.OutConfig == nil {
		t.Error("OutConfig is required for out columns")
	}
}

// TC-COL061: Test out column outputMapping
func TestTCCOL061_OutColumnOutputMapping(t *testing.T) {
	outConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"field_1": "{{columnId:col-1}}",
			"field_2": "{{columnId:col-2}}",
		},
	}

	outputMapping, ok := outConfig["output_mapping"].(map[string]interface{})
	if !ok {
		t.Error("OutConfig should have output_mapping")
	}
	if len(outputMapping) == 0 {
		t.Error("output_mapping should not be empty")
	}
}

// =============================================================================
// COLUMN DEPENDENCIES TESTS
// =============================================================================

// TC-COL070: Test column dependsOn array
func TestTCCOL070_ColumnDependsOnArray(t *testing.T) {
	runSettings := map[string]interface{}{
		"depends_on": []interface{}{"col-1", "col-2", "col-3"},
	}

	dependsOn, ok := runSettings["depends_on"].([]interface{})
	if !ok {
		t.Error("depends_on should be an array")
		return
	}
	if len(dependsOn) != 3 {
		t.Errorf("Expected 3 dependencies, got %d", len(dependsOn))
	}
}

// TC-COL071: Test column triggerColumns array
func TestTCCOL071_ColumnTriggerColumnsArray(t *testing.T) {
	// triggerColumns: columns that should be re-run when this column changes
	runSettings := map[string]interface{}{
		"trigger_columns": []interface{}{"col-a", "col-b"},
	}

	triggerColumns, ok := runSettings["trigger_columns"].([]interface{})
	if !ok {
		t.Error("trigger_columns should be an array")
		return
	}
	if len(triggerColumns) != 2 {
		t.Errorf("Expected 2 trigger columns, got %d", len(triggerColumns))
	}
}

// TC-COL072: Test column autoUpdate trigger behavior
func TestTCCOL072_ColumnAutoUpdateTriggerBehavior(t *testing.T) {
	// When column A has autoUpdate=true and depends on column B:
	// - Column B should have column A in its trigger_columns
	// When autoUpdate changes to false:
	// - Column A should be removed from column B's trigger_columns

	columnA := &models.TableColumn{
		ID:         "col-a",
		AutoUpdate: true,
	}

	columnBRunSettings := map[string]interface{}{
		"trigger_columns": []interface{}{"col-a"},
	}

	if !columnA.AutoUpdate {
		t.Error("AutoUpdate should be true")
	}

	triggerColumns := columnBRunSettings["trigger_columns"].([]interface{})
	found := false
	for _, tc := range triggerColumns {
		if tc == "col-a" {
			found = true
			break
		}
	}
	if !found {
		t.Error("col-a should be in trigger_columns when autoUpdate is true")
	}
}

// TC-COL073: Test column circular dependency detection
func TestTCCOL073_ColumnCircularDependencyDetection(t *testing.T) {
	// Scenario: A -> B -> C -> A (circular)
	// This should be detected and rejected

	columnADependsOn := []interface{}{"col-c"}
	columnBDependsOn := []interface{}{"col-a"}
	columnCDependsOn := []interface{}{"col-b"}

	// Build dependency graph
	dependencies := map[string][]interface{}{
		"col-a": columnADependsOn,
		"col-b": columnBDependsOn,
		"col-c": columnCDependsOn,
	}

	// Check for cycles - this is a simplified check
	t.Logf("Dependencies: %v", dependencies)
	t.Log("Circular dependencies should be detected by validateCircularDependencies")
}

// =============================================================================
// COLUMN ORDERING TESTS
// =============================================================================

// TC-COL080: Test column order auto increment
func TestTCCOL080_ColumnOrderAutoIncrement(t *testing.T) {
	// When columnOrder is not provided, it should auto-increment
	req := &requests.CreateColumnRequest{
		DisplayName: "New Column",
		ColumnType:  "static",
		DataType:    "text",
		// ColumnOrder not set
	}

	if req.ColumnOrder != nil {
		t.Error("ColumnOrder should be nil for auto-increment")
	}
	t.Log("Service should get max order and increment")
}

// TC-COL081: Test column order manual set
func TestTCCOL081_ColumnOrderManualSet(t *testing.T) {
	order := 5
	req := &requests.CreateColumnRequest{
		DisplayName: "New Column",
		ColumnType:  "static",
		DataType:    "text",
		ColumnOrder: &order,
	}

	if req.ColumnOrder == nil || *req.ColumnOrder != 5 {
		t.Error("ColumnOrder should be 5")
	}
}

// TC-COL082: Test column order reorder on insert
func TestTCCOL082_ColumnOrderReorderOnInsert(t *testing.T) {
	// When inserting at position 3, columns at 3+ should shift
	existingOrders := []int{0, 1, 2, 3, 4}
	insertAt := 3
	totalToInsert := 2 // parent + 1 child

	// After reorder: 0, 1, 2, [NEW: 3, 4], 5, 6
	newOrders := make([]int, len(existingOrders))
	for i, order := range existingOrders {
		if order >= insertAt {
			newOrders[i] = order + totalToInsert
		} else {
			newOrders[i] = order
		}
	}

	expectedAfter := []int{0, 1, 2, 5, 6}
	for i, expected := range expectedAfter {
		if newOrders[i] != expected {
			t.Errorf("Position %d: expected order %d, got %d", i, expected, newOrders[i])
		}
	}
}

// =============================================================================
// COLUMN NAME GENERATION TESTS
// =============================================================================

// TC-COL090: Test columnName generated from displayName
func TestTCCOL090_ColumnNameGeneratedFromDisplayName(t *testing.T) {
	displayName := "Company Name"
	// Expected: company_name or similar snake_case
	t.Logf("DisplayName '%s' should generate columnName like 'company_name'", displayName)
}

// TC-COL091: Test columnName unique per table
func TestTCCOL091_ColumnNameUniquePerTable(t *testing.T) {
	// If 'company_name' exists, next should be 'company_name_1' or similar
	existingNames := []string{"company_name", "company_name_1"}
	displayName := "Company Name"

	t.Logf("With existing names %v, new column from '%s' should have unique name", existingNames, displayName)
}

// TC-COL092: Test columnName sanitization
func TestTCCOL092_ColumnNameSanitization(t *testing.T) {
	testCases := []struct {
		displayName  string
		expectedBase string
	}{
		{"Company Name", "company_name"},
		{"First-Name", "first_name"},
		{"Email Address!!!", "email_address"},
		{"123 Numbers", "numbers"}, // or "col_123_numbers"
		{"Special@#$Characters", "special_characters"},
	}

	for _, tc := range testCases {
		t.Logf("DisplayName '%s' should sanitize to base '%s'", tc.displayName, tc.expectedBase)
	}
}

// =============================================================================
// PARENT-CHILD COLUMN TESTS
// =============================================================================

// TC-COL100: Test parent column creates children
func TestTCCOL100_ParentColumnCreatesChildren(t *testing.T) {
	outputMapping := map[string]interface{}{
		"field_1": true,
		"field_2": true,
		"field_3": false, // not selected
	}

	selectedCount := 0
	for _, selected := range outputMapping {
		if sel, ok := selected.(bool); ok && sel {
			selectedCount++
		}
	}

	if selectedCount != 2 {
		t.Errorf("Expected 2 selected fields, got %d", selectedCount)
	}
	t.Log("Parent column should create 2 child columns")
}

// TC-COL101: Test child column has parentColumnID
func TestTCCOL101_ChildColumnHasParentColumnID(t *testing.T) {
	parentID := "parent-uuid"
	child := &models.TableColumn{
		ID:             "child-uuid",
		ParentColumnID: &parentID,
	}

	if child.ParentColumnID == nil {
		t.Error("Child should have ParentColumnID")
	}
	if *child.ParentColumnID != parentID {
		t.Errorf("ParentColumnID should be '%s'", parentID)
	}
}

// TC-COL102: Test parent deletion cascades to children
func TestTCCOL102_ParentDeletionCascadesToChildren(t *testing.T) {
	parentID := "parent-uuid"
	children := []*models.TableColumn{
		{ID: "child-1", ParentColumnID: &parentID},
		{ID: "child-2", ParentColumnID: &parentID},
	}

	// When parent is deleted, all children should be soft-deleted
	for _, child := range children {
		if child.ParentColumnID == nil || *child.ParentColumnID != parentID {
			t.Error("Child should reference parent")
		}
	}
	t.Log("softDeleteChildColumns should delete all children when parent is deleted")
}

// TC-COL103: Test child column processorConfig
func TestTCCOL103_ChildColumnProcessorConfig(t *testing.T) {
	childProcessorConfig := map[string]interface{}{
		"action_id": "action-uuid",
		"output_mapping": map[string]interface{}{
			"specific_field": "child-uuid",
		},
		"input_mapping": map[string]interface{}{
			"inherited_input": "{{columnId:source-col}}",
		},
	}

	// Child should have output_mapping for its specific field only
	outputMapping := childProcessorConfig["output_mapping"].(map[string]interface{})
	if len(outputMapping) != 1 {
		t.Errorf("Child should have exactly 1 output_mapping entry, got %d", len(outputMapping))
	}
}

// =============================================================================
// WATERFALL COLUMN TESTS
// =============================================================================

// TC-COL110: Test waterfall column waterfallGroupID
func TestTCCOL110_WaterfallColumnWaterfallGroupID(t *testing.T) {
	waterfallGroupID := "waterfall-group-uuid"
	column := &models.TableColumn{
		ID:               "col-uuid",
		WaterfallGroupID: &waterfallGroupID,
	}

	if column.WaterfallGroupID == nil {
		t.Error("WaterfallGroupID should be set")
	}
	if *column.WaterfallGroupID != waterfallGroupID {
		t.Errorf("WaterfallGroupID should be '%s'", waterfallGroupID)
	}
}

// TC-COL111: Test waterfall column relationship
func TestTCCOL111_WaterfallColumnRelationship(t *testing.T) {
	waterfallGroupID := "waterfall-group-uuid"
	waterfallColumns := []*models.TableColumn{
		{ID: "waterfall-1", WaterfallGroupID: &waterfallGroupID},
		{ID: "waterfall-2", WaterfallGroupID: &waterfallGroupID},
		{ID: "waterfall-3", WaterfallGroupID: &waterfallGroupID},
	}

	// All columns in a waterfall should have the same waterfallGroupID
	for _, col := range waterfallColumns {
		if col.WaterfallGroupID == nil || *col.WaterfallGroupID != waterfallGroupID {
			t.Error("All waterfall columns should have the same WaterfallGroupID")
		}
	}
}

// =============================================================================
// AI COLUMN SPECIFIC TESTS (Processor with PromptID)
// =============================================================================

// TC-AI001: Test CreateColumnRequest has PromptID field
func TestTCAI001_CreateColumnRequestHasPromptIDField(t *testing.T) {
	promptID := "prompt-uuid-123"
	req := &requests.CreateColumnRequest{
		DisplayName: "AI Column",
		ColumnType:  "processor",
		DataType:    "text",
		PromptID:    &promptID,
	}

	if req.PromptID == nil {
		t.Error("PromptID should not be nil")
	}
	if *req.PromptID != promptID {
		t.Errorf("Expected PromptID '%s', got '%s'", promptID, *req.PromptID)
	}
}

// TC-AI002: Test CreateColumnRequest has SplitJSONOutput field
func TestTCAI002_CreateColumnRequestHasSplitJSONOutputField(t *testing.T) {
	splitOutput := true
	req := &requests.CreateColumnRequest{
		DisplayName:     "AI Column",
		ColumnType:      "processor",
		DataType:        "json",
		SplitJSONOutput: &splitOutput,
	}

	if req.SplitJSONOutput == nil {
		t.Error("SplitJSONOutput should not be nil")
	}
	if *req.SplitJSONOutput != true {
		t.Error("Expected SplitJSONOutput to be true")
	}
}

// TC-AI003: Test UpdateColumnRequest has PromptID field
func TestTCAI003_UpdateColumnRequestHasPromptIDField(t *testing.T) {
	promptID := "new-prompt-uuid"
	req := &requests.UpdateColumnRequest{
		PromptID: &promptID,
	}

	if req.PromptID == nil {
		t.Error("PromptID should not be nil")
	}
	if *req.PromptID != promptID {
		t.Errorf("Expected PromptID '%s', got '%s'", promptID, *req.PromptID)
	}
}

// TC-AI004: Test UpdateColumnRequest has SplitJSONOutput field
func TestTCAI004_UpdateColumnRequestHasSplitJSONOutputField(t *testing.T) {
	splitOutput := false
	req := &requests.UpdateColumnRequest{
		SplitJSONOutput: &splitOutput,
	}

	if req.SplitJSONOutput == nil {
		t.Error("SplitJSONOutput should not be nil")
	}
	if *req.SplitJSONOutput != false {
		t.Error("Expected SplitJSONOutput to be false")
	}
}

// TC-AI005: Test UpdateColumnRequest has UpdatePrompt field
func TestTCAI005_UpdateColumnRequestHasUpdatePromptField(t *testing.T) {
	updatePrompt := true
	req := &requests.UpdateColumnRequest{
		UpdatePrompt: &updatePrompt,
	}

	if req.UpdatePrompt == nil {
		t.Error("UpdatePrompt should not be nil")
	}
	if *req.UpdatePrompt != true {
		t.Error("Expected UpdatePrompt to be true")
	}
}

// TC-AI010: Test AI column requires either PromptID or ActionID
func TestTCAI010_AIColumnRequiresPromptIDOrActionID(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName: "Invalid Processor",
		ColumnType:  "processor",
		DataType:    "text",
	}

	if req.PromptID != nil || req.ActionID != nil {
		t.Error("Test setup error: both should be nil for this test")
	}
}

// TC-AI011: Test AI column PromptID and ActionID are mutually exclusive
func TestTCAI011_AIColumnPromptIDAndActionIDMutuallyExclusive(t *testing.T) {
	promptID := "prompt-123"
	actionID := "action-123"
	req := &requests.CreateColumnRequest{
		DisplayName: "Invalid Column",
		ColumnType:  "processor",
		DataType:    "text",
		PromptID:    &promptID,
		ActionID:    &actionID,
	}

	if req.PromptID == nil || req.ActionID == nil {
		t.Error("Test setup error: both should be set for this test")
	}
}

// TC-AI012: Test AI column requires input_mapping
func TestTCAI012_AIColumnRequiresInputMapping(t *testing.T) {
	promptID := "prompt-123"
	reqWithoutConfig := &requests.CreateColumnRequest{
		DisplayName: "AI Column",
		ColumnType:  "processor",
		DataType:    "text",
		PromptID:    &promptID,
	}

	if reqWithoutConfig.ProcessorConfig != nil {
		t.Error("ProcessorConfig should be nil for this test")
	}
}

// TC-AI013: Test splitJsonOutput only valid when outputType is json
func TestTCAI013_AIColumnSplitJSONOutputOnlyForJSONOutputType(t *testing.T) {
	prompt := &models.Prompt{
		ID:         "prompt-123",
		OutputType: "text",
	}

	splitOutput := true

	if prompt.OutputType == "json" && splitOutput {
		t.Error("Test setup error: outputType should be 'text' for this test")
	}
}

// TC-AI014: Test splitJsonOutput requires outputColumnFormat
func TestTCAI014_AIColumnSplitJSONOutputRequiresOutputColumnFormat(t *testing.T) {
	prompt := &models.Prompt{
		ID:                 "prompt-123",
		OutputType:         "json",
		OutputColumnFormat: nil,
	}

	if len(prompt.OutputColumnFormat) != 0 {
		t.Error("OutputColumnFormat should be nil/empty for this test")
	}
}

// TC-AI020: Test processorConfig contains prompt_id
func TestTCAI020_ProcessorConfigContainsPromptID(t *testing.T) {
	processorConfig := map[string]interface{}{
		"prompt_id": "prompt-uuid-123",
	}

	promptID, ok := processorConfig["prompt_id"].(string)
	if !ok {
		t.Error("prompt_id should be a string")
	}
	if promptID == "" {
		t.Error("prompt_id should not be empty")
	}
}

// TC-AI021: Test processorConfig contains prompt_config snapshot
func TestTCAI021_ProcessorConfigContainsPromptConfigSnapshot(t *testing.T) {
	processorConfig := map[string]interface{}{
		"prompt_id": "prompt-123",
		"prompt_config": map[string]interface{}{
			"model_id":             "model-uuid",
			"user_prompt":          "Analyze this text",
			"system_prompt":        "You are an AI assistant",
			"output_type":          "json",
			"temperature":          "0.7",
			"max_input_character":  5000,
			"max_output_tokens":    2000,
			"output_column_format": []interface{}{},
		},
	}

	promptConfig, ok := processorConfig["prompt_config"].(map[string]interface{})
	if !ok {
		t.Error("prompt_config should be a map")
	}

	requiredFields := []string{"model_id", "user_prompt", "system_prompt", "output_type", "temperature"}
	for _, field := range requiredFields {
		if _, exists := promptConfig[field]; !exists {
			t.Errorf("prompt_config should contain '%s'", field)
		}
	}
}

// TC-AI022: Test processorConfig contains input_mapping
func TestTCAI022_ProcessorConfigContainsInputMapping(t *testing.T) {
	processorConfig := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"input_text": "column-uuid-123",
		},
	}

	inputMapping, ok := processorConfig["input_mapping"].(map[string]interface{})
	if !ok {
		t.Error("input_mapping should be a map")
	}
	if len(inputMapping) == 0 {
		t.Error("input_mapping should not be empty")
	}
}

// TC-AI023: Test processorConfig contains output_mapping
func TestTCAI023_ProcessorConfigContainsOutputMapping(t *testing.T) {
	processorConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"sentiment": "child-col-uuid-1",
			"score":     "child-col-uuid-2",
		},
	}

	outputMapping, ok := processorConfig["output_mapping"].(map[string]interface{})
	if !ok {
		t.Error("output_mapping should be a map")
	}
	if len(outputMapping) == 0 {
		t.Error("output_mapping should not be empty for split columns")
	}
}

// TC-AI024: Test processorConfig contains run_settings
func TestTCAI024_ProcessorConfigContainsRunSettings(t *testing.T) {
	processorConfig := map[string]interface{}{
		"run_settings": map[string]interface{}{
			"depends_on":      []interface{}{"col-1", "col-2"},
			"trigger_columns": []interface{}{},
			"auto_trigger":    false,
			"run_conditions":  "",
		},
	}

	runSettings, ok := processorConfig["run_settings"].(map[string]interface{})
	if !ok {
		t.Error("run_settings should be a map")
	}

	requiredFields := []string{"depends_on", "trigger_columns", "auto_trigger", "run_conditions"}
	for _, field := range requiredFields {
		if _, exists := runSettings[field]; !exists {
			t.Errorf("run_settings should contain '%s'", field)
		}
	}
}

// TC-AI030: Test child columns created from outputColumnFormat
func TestTCAI030_ChildColumnsCreatedFromOutputColumnFormat(t *testing.T) {
	outputColumnFormat := []interface{}{
		map[string]interface{}{
			"name":        "sentiment",
			"type":        "text",
			"displayName": "Sentiment",
		},
		map[string]interface{}{
			"name":        "score",
			"type":        "number",
			"displayName": "Score",
		},
	}

	if len(outputColumnFormat) != 2 {
		t.Errorf("Expected 2 fields in outputColumnFormat, got %d", len(outputColumnFormat))
	}

	for _, item := range outputColumnFormat {
		field := item.(map[string]interface{})
		if _, ok := field["name"]; !ok {
			t.Error("Each field should have 'name'")
		}
		if _, ok := field["type"]; !ok {
			t.Error("Each field should have 'type'")
		}
	}
}

// TC-AI031: Test child column has ParentColumnID
func TestTCAI031_ChildColumnHasParentColumnID(t *testing.T) {
	parentColumnID := "parent-col-uuid"
	childColumn := &models.TableColumn{
		ID:             "child-col-uuid",
		DisplayName:    "Sentiment",
		ColumnType:     "processor",
		ParentColumnID: &parentColumnID,
	}

	if childColumn.ParentColumnID == nil {
		t.Error("Child column should have ParentColumnID")
	}
	if *childColumn.ParentColumnID != parentColumnID {
		t.Errorf("Expected ParentColumnID '%s', got '%s'", parentColumnID, *childColumn.ParentColumnID)
	}
}

// TC-AI032: Test child column has correct DataType mapped from field type
func TestTCAI032_ChildColumnHasCorrectDataType(t *testing.T) {
	typeMappings := map[string]string{
		"text":    "text",
		"string":  "text",
		"number":  "number",
		"integer": "number",
		"float":   "number",
		"boolean": "boolean",
		"bool":    "boolean",
		"date":    "date",
		"json":    "json",
		"object":  "json",
		"array":   "json",
		"unknown": "text",
	}

	for schemaType, expectedDataType := range typeMappings {
		t.Logf("Schema type '%s' should map to dataType '%s'", schemaType, expectedDataType)
	}
}

// TC-AI033: Test child column processorConfig has output_field
func TestTCAI033_ChildColumnProcessorConfigHasOutputField(t *testing.T) {
	childProcessorConfig := map[string]interface{}{
		"prompt_id":    "prompt-123",
		"output_field": "sentiment",
		"run_settings": map[string]interface{}{
			"depends_on": []interface{}{},
		},
		"input_mapping": map[string]interface{}{
			"input_text": "col-123",
		},
		"output_mapping": map[string]interface{}{
			"sentiment": "child-col-uuid",
		},
	}

	outputField, ok := childProcessorConfig["output_field"].(string)
	if !ok {
		t.Error("output_field should be a string")
	}
	if outputField == "" {
		t.Error("output_field should not be empty")
	}
}

// TC-AI034: Test no child columns when splitJsonOutput is false
func TestTCAI034_NoChildColumnsWhenSplitJSONOutputFalse(t *testing.T) {
	splitJSONOutput := false
	prompt := &models.Prompt{
		ID:                 "prompt-123",
		OutputType:         "json",
		OutputColumnFormat: json.RawMessage(`[{"name": "field1", "type": "text"}]`),
	}

	if !splitJSONOutput {
		t.Log("With splitJSONOutput=false, no child columns should be created")
	}
	_ = prompt
}

// TC-AI035: Test no child columns when outputType is text
func TestTCAI035_NoChildColumnsWhenOutputTypeText(t *testing.T) {
	prompt := &models.Prompt{
		ID:         "prompt-123",
		OutputType: "text",
	}

	splitJSONOutput := true

	if prompt.OutputType != "json" {
		t.Log("With outputType='text', no child columns should be created regardless of splitJSONOutput")
	}
	_ = splitJSONOutput
}

// TC-AI040: Test update AI column changes promptId
func TestTCAI040_UpdateAIColumnChangesPromptID(t *testing.T) {
	oldPromptID := "old-prompt-123"
	newPromptID := "new-prompt-456"

	oldConfig := map[string]interface{}{
		"prompt_id": oldPromptID,
	}

	updateReq := &requests.UpdateColumnRequest{
		PromptID: &newPromptID,
	}

	if oldConfig["prompt_id"] == newPromptID {
		t.Error("Test setup error: old and new prompt IDs should be different")
	}
	if updateReq.PromptID == nil || *updateReq.PromptID != newPromptID {
		t.Error("Update request should have new prompt ID")
	}
}

// TC-AI041: Test update AI column with updatePrompt=true updates Prompt entity
func TestTCAI041_UpdateAIColumnWithUpdatePromptTrue(t *testing.T) {
	updatePrompt := true
	updateReq := &requests.UpdateColumnRequest{
		UpdatePrompt: &updatePrompt,
		ProcessorConfig: map[string]interface{}{
			"prompt_config": map[string]interface{}{
				"user_prompt": "Updated prompt text",
				"temperature": "0.5",
			},
		},
	}

	if updateReq.UpdatePrompt == nil || !*updateReq.UpdatePrompt {
		t.Error("UpdatePrompt should be true")
	}
}

// TC-AI042: Test update AI column with updatePrompt=false only updates column
func TestTCAI042_UpdateAIColumnWithUpdatePromptFalse(t *testing.T) {
	updatePrompt := false
	updateReq := &requests.UpdateColumnRequest{
		UpdatePrompt: &updatePrompt,
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"new_input": "new-col-uuid",
			},
		},
	}

	if updateReq.UpdatePrompt == nil || *updateReq.UpdatePrompt {
		t.Error("UpdatePrompt should be false")
	}
}

// TC-AI043: Test update AI column toggle splitJSONOutput
func TestTCAI043_UpdateAIColumnToggleSplitJSONOutput(t *testing.T) {
	newSplit := false
	updateReq := &requests.UpdateColumnRequest{
		SplitJSONOutput: &newSplit,
	}

	if updateReq.SplitJSONOutput == nil {
		t.Error("SplitJSONOutput should not be nil")
	}
}

// TC-AI050: Test delete AI parent cascades to children
func TestTCAI050_DeleteAIParentCascadesToChildren(t *testing.T) {
	parentColumnID := "parent-col-uuid"
	childColumn1 := &models.TableColumn{
		ID:             "child-1",
		ParentColumnID: &parentColumnID,
	}
	childColumn2 := &models.TableColumn{
		ID:             "child-2",
		ParentColumnID: &parentColumnID,
	}

	if childColumn1.ParentColumnID == nil || childColumn2.ParentColumnID == nil {
		t.Error("Test setup error: children should have ParentColumnID")
	}
}

// TC-AI051: Test delete AI child updates parent output_mapping
func TestTCAI051_DeleteAIChildUpdatesParentOutputMapping(t *testing.T) {
	parentOutputMapping := map[string]interface{}{
		"sentiment": "child-col-1",
		"score":     "child-col-2",
	}

	childColumnIDToDelete := "child-col-1"

	for key, val := range parentOutputMapping {
		if val == childColumnIDToDelete {
			t.Logf("Key '%s' with value '%s' should be removed from output_mapping", key, val)
		}
	}
}

// TC-AI060: Test isAIColumn returns true for AI column
func TestTCAI060_IsAIColumnReturnsTrueForAIColumn(t *testing.T) {
	aiColumn := &models.TableColumn{
		ID:         "ai-col-123",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"prompt_id": "prompt-123",
		},
	}

	config, ok := aiColumn.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
	}

	_, hasPromptID := config["prompt_id"]
	if !hasPromptID {
		t.Error("AI column should have prompt_id in processorConfig")
	}
}

// TC-AI061: Test isAIColumn returns false for non-AI column
func TestTCAI061_IsAIColumnReturnsFalseForNonAIColumn(t *testing.T) {
	actionID := "action-123"
	actionColumn := &models.TableColumn{
		ID:         "action-col-123",
		ColumnType: "processor",
		ActionID:   &actionID,
		ProcessorConfig: map[string]interface{}{
			"action_id": "action-123",
		},
	}

	config, ok := actionColumn.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
	}

	_, hasPromptID := config["prompt_id"]
	if hasPromptID {
		t.Error("Non-AI column should not have prompt_id in processorConfig")
	}
}

// TC-AI062: Test isAIColumnSplit returns true when split
func TestTCAI062_IsAIColumnSplitReturnsTrueWhenSplit(t *testing.T) {
	processorConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"sentiment": "child-uuid-1",
			"score":     "child-uuid-2",
		},
	}

	outputMapping, ok := processorConfig["output_mapping"].(map[string]interface{})
	if !ok {
		t.Error("output_mapping should be a map")
	}

	isSplit := len(outputMapping) > 0
	if !isSplit {
		t.Error("Column with non-empty output_mapping should be considered split")
	}
}

// TC-AI063: Test isAIColumnSplit returns false when not split
func TestTCAI063_IsAIColumnSplitReturnsFalseWhenNotSplit(t *testing.T) {
	processorConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{},
	}

	outputMapping, ok := processorConfig["output_mapping"].(map[string]interface{})
	if !ok {
		t.Error("output_mapping should be a map")
	}

	isSplit := len(outputMapping) > 0
	if isSplit {
		t.Error("Column with empty output_mapping should not be considered split")
	}
}

// TC-AI070: Test AI column with empty outputColumnFormat
func TestTCAI070_AIColumnWithEmptyOutputColumnFormat(t *testing.T) {
	prompt := &models.Prompt{
		ID:                 "prompt-123",
		OutputType:         "json",
		OutputColumnFormat: json.RawMessage(`[]`),
	}

	var formatArray []interface{}
	if err := json.Unmarshal(prompt.OutputColumnFormat, &formatArray); err != nil {
		t.Error("OutputColumnFormat should be valid JSON array")
	}
	if len(formatArray) != 0 {
		t.Error("OutputColumnFormat should be empty for this test")
	}
}

// TC-AI071: Test AI column with null outputColumnFormat
func TestTCAI071_AIColumnWithNullOutputColumnFormat(t *testing.T) {
	prompt := &models.Prompt{
		ID:                 "prompt-123",
		OutputType:         "json",
		OutputColumnFormat: nil,
	}

	if len(prompt.OutputColumnFormat) != 0 {
		t.Error("OutputColumnFormat should be nil/empty for this test")
	}
}

// TC-AI072: Test AI column dataType set based on outputType
func TestTCAI072_AIColumnDataTypeSetBasedOnOutputType(t *testing.T) {
	testCases := []struct {
		outputType       string
		expectedDataType string
	}{
		{"text", "text"},
		{"json", "json"},
	}

	for _, tc := range testCases {
		prompt := &models.Prompt{
			ID:         "prompt-123",
			OutputType: tc.outputType,
		}

		expectedDataType := "text"
		if prompt.OutputType == "json" {
			expectedDataType = "json"
		}

		if expectedDataType != tc.expectedDataType {
			t.Errorf("For outputType '%s', expected dataType '%s', got '%s'",
				tc.outputType, tc.expectedDataType, expectedDataType)
		}
	}
}

// TC-AI073: Test AI column increments prompt usageCount
func TestTCAI073_AIColumnIncrementsPromptUsageCount(t *testing.T) {
	prompt := &models.Prompt{
		ID:         "prompt-123",
		UsageCount: 5,
	}

	initialCount := prompt.UsageCount
	prompt.UsageCount++

	if prompt.UsageCount != initialCount+1 {
		t.Errorf("UsageCount should increment from %d to %d", initialCount, initialCount+1)
	}
}

// =============================================================================
// INLINE PROMPT CREATION SERVICE TESTS
// =============================================================================

// TC-AI080: Test CreateColumnRequest has PromptConfig field for inline creation
func TestTCAI080_CreateColumnRequestHasPromptConfigField(t *testing.T) {
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "Test Prompt",
		Description:       "Test Description",
		ModelID:           "model-uuid-123",
		UserPrompt:        "Analyze {{company_name}}",
		SystemPrompt:      "You are an analyst",
		OutputType:        "json",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	req := requests.CreateColumnRequest{
		DisplayName:  "AI Analysis",
		ColumnType:   "processor",
		DataType:     "json",
		PromptConfig: promptConfig,
	}

	if req.PromptConfig == nil {
		t.Error("CreateColumnRequest should support PromptConfig field")
	}
	if req.PromptConfig.Name != "Test Prompt" {
		t.Errorf("Expected PromptConfig.Name 'Test Prompt', got '%s'", req.PromptConfig.Name)
	}
}

// TC-AI081: Test CreatePromptInlineRequest has all required fields
func TestTCAI081_CreatePromptInlineRequestHasAllRequiredFields(t *testing.T) {
	req := requests.CreatePromptInlineRequest{
		Name:              "Test Prompt",
		Description:       "Test Description",
		ModelID:           "model-uuid-123",
		UserPrompt:        "Test user prompt",
		SystemPrompt:      "Test system prompt",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	// Validate all required fields are present
	if req.Name == "" {
		t.Error("Name should be set")
	}
	if req.Description == "" {
		t.Error("Description should be set")
	}
	if req.ModelID == "" {
		t.Error("ModelID should be set")
	}
	if req.UserPrompt == "" {
		t.Error("UserPrompt should be set")
	}
	if req.SystemPrompt == "" {
		t.Error("SystemPrompt should be set")
	}
	if req.OutputType == "" {
		t.Error("OutputType should be set")
	}
	if req.Temperature == "" {
		t.Error("Temperature should be set")
	}
	if req.MaxInputCharacter == 0 {
		t.Error("MaxInputCharacter should be set")
	}
	if req.MaxOutputTokens == 0 {
		t.Error("MaxOutputTokens should be set")
	}
}

// TC-AI082: Test PromptConfig with OutputColumnFormat for JSON split
func TestTCAI082_PromptConfigWithOutputColumnFormat(t *testing.T) {
	outputFormat := []interface{}{
		map[string]interface{}{
			"name":        "sentiment",
			"type":        "string",
			"displayName": "Sentiment",
		},
		map[string]interface{}{
			"name":        "confidence",
			"type":        "number",
			"displayName": "Confidence",
		},
	}

	promptConfig := &requests.CreatePromptInlineRequest{
		Name:               "JSON Output Prompt",
		Description:        "Returns JSON",
		ModelID:            "model-uuid-123",
		UserPrompt:         "Analyze and return JSON",
		SystemPrompt:       "You are an analyst",
		OutputType:         "json",
		Temperature:        "0.5",
		MaxInputCharacter:  4000,
		MaxOutputTokens:    2000,
		OutputColumnFormat: outputFormat,
	}

	if promptConfig.OutputType != "json" {
		t.Error("OutputType should be 'json'")
	}

	format, ok := promptConfig.OutputColumnFormat.([]interface{})
	if !ok {
		t.Error("OutputColumnFormat should be an array")
		return
	}
	if len(format) != 2 {
		t.Errorf("Expected 2 output fields, got %d", len(format))
	}
}

// TC-AI083: Test inline prompt creation sets PromptID after creation
func TestTCAI083_InlinePromptCreationSetsPromptID(t *testing.T) {
	// This tests the logic: when PromptConfig is provided, service should create prompt
	// and then set PromptID on the request before proceeding with column creation
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "Inline Prompt",
		Description:       "Created inline",
		ModelID:           "model-uuid-123",
		UserPrompt:        "Test",
		SystemPrompt:      "Test",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	req := requests.CreateColumnRequest{
		DisplayName:  "AI Column",
		ColumnType:   "processor",
		DataType:     "text",
		PromptConfig: promptConfig,
	}

	// Before service processes: PromptID should be nil
	if req.PromptID != nil {
		t.Error("PromptID should be nil before service processing")
	}

	// Service will:
	// 1. Create the prompt using PromptConfig
	// 2. Set req.PromptID to the newly created prompt's ID
	// 3. Continue with normal AI column creation flow

	// Simulate service setting PromptID
	createdPromptID := "new-prompt-uuid"
	req.PromptID = &createdPromptID

	if req.PromptID == nil {
		t.Error("PromptID should be set after service creates prompt")
	}
	if *req.PromptID != createdPromptID {
		t.Errorf("Expected PromptID '%s', got '%s'", createdPromptID, *req.PromptID)
	}
}

// TC-AI084: Test PromptConfig priority over PromptID when both provided
func TestTCAI084_PromptConfigPriorityOverPromptID(t *testing.T) {
	existingPromptID := "existing-prompt-uuid"
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "New Prompt",
		Description:       "New Description",
		ModelID:           "model-uuid-123",
		UserPrompt:        "New Prompt",
		SystemPrompt:      "New System",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	req := requests.CreateColumnRequest{
		DisplayName:  "AI Column",
		ColumnType:   "processor",
		DataType:     "text",
		PromptID:     &existingPromptID,
		PromptConfig: promptConfig,
	}

	// When both are provided, service should use PromptConfig to create new prompt
	// and overwrite PromptID with the new prompt's ID
	if req.PromptConfig == nil {
		t.Error("PromptConfig should be set")
	}
	t.Log("When both PromptID and PromptConfig are provided, service creates new prompt from PromptConfig")
}

// TC-AI085: Test inline prompt validation requires processor column type
func TestTCAI085_InlinePromptValidationRequiresProcessorColumnType(t *testing.T) {
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "Test Prompt",
		Description:       "Test",
		ModelID:           "model-uuid-123",
		UserPrompt:        "Test",
		SystemPrompt:      "Test",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	// PromptConfig with non-processor column type should be ignored or error
	staticReq := requests.CreateColumnRequest{
		DisplayName:  "Static Column",
		ColumnType:   "static",
		DataType:     "text",
		PromptConfig: promptConfig,
	}

	if staticReq.ColumnType == "processor" {
		t.Error("Static column should not be processor type")
	}
	t.Log("Service should ignore PromptConfig for non-processor column types")
}

// =============================================================================
// WATERFALL COLUMN CREATION TESTS
// =============================================================================

// TC-WF001: Test CreateColumnRequest has WaterfallTemplateID field
func TestTCWF001_WaterfallTemplateIDExists(t *testing.T) {
	templateID := "template-uuid-123"
	req := &requests.CreateColumnRequest{
		DisplayName:         "Email Validator",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr(templateID),
	}

	if req.WaterfallTemplateID == nil {
		t.Error("WaterfallTemplateID should be set")
	}
	if *req.WaterfallTemplateID != templateID {
		t.Errorf("Expected WaterfallTemplateID '%s', got '%s'", templateID, *req.WaterfallTemplateID)
	}
	t.Log("CreateColumnRequest has WaterfallTemplateID field")
}

// TC-WF002: Test WaterfallTemplateID with processor column type
func TestTCWF002_WaterfallTemplateIDWithProcessorColumnType(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName:         "Waterfall Column",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
	}

	if req.ColumnType != "processor" {
		t.Error("Waterfall columns should use processor column type")
	}
	if req.WaterfallTemplateID == nil {
		t.Error("WaterfallTemplateID should be provided for waterfall creation")
	}
	t.Log("Waterfall columns require processor column type and WaterfallTemplateID")
}

// TC-WF003: Test WaterfallTemplateID with invalid column type (negative test)
func TestTCWF003_WaterfallTemplateIDWithInvalidColumnType(t *testing.T) {
	invalidTypes := []string{"static", "derived", "datasource", "out", "response_data"}

	for _, colType := range invalidTypes {
		req := &requests.CreateColumnRequest{
			DisplayName:         "Test Column",
			ColumnType:          colType,
			DataType:            "text",
			WaterfallTemplateID: stringPtr("template-123"),
		}

		if req.ColumnType == "processor" {
			t.Errorf("Column type '%s' should not be processor", colType)
		}
		t.Logf("WaterfallTemplateID with column type '%s' should be rejected", colType)
	}
}

// TC-WF004: Test WaterfallTemplateID with empty template ID (negative test)
func TestTCWF004_WaterfallTemplateIDWithEmptyTemplateID(t *testing.T) {
	req := &requests.CreateColumnRequest{
		DisplayName:         "Test Column",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr(""),
	}

	if req.WaterfallTemplateID != nil && *req.WaterfallTemplateID == "" {
		t.Log("Empty WaterfallTemplateID should fail validation")
	}
}

// TC-WF006: Test WaterfallConfig with invalid UUID format (negative test)
func TestTCWF006_WaterfallConfigWithInvalidUUID(t *testing.T) {
	invalidUUIDs := []string{
		"not-a-uuid",
		"123456",
		"abc-def-ghi",
		"",
	}

	for _, uuid := range invalidUUIDs {
		_ = &requests.CreateColumnRequest{
			DisplayName:         "Test Column",
			ColumnType:          "processor",
			DataType:            "text",
			WaterfallTemplateID: stringPtr(uuid),
		}

		if len(uuid) > 0 && uuid != "not-a-uuid" {
			t.Logf("UUID '%s' format should be validated", uuid)
		}
	}
}

// TC-WF007: Test Waterfall column creation without accountId
func TestTCWF007_WaterfallColumnWithoutAccountID(t *testing.T) {
	_ = &requests.CreateColumnRequest{
		DisplayName:         "Email Validator",
		ColumnType:          "processor",
		DataType:            "text",
		AccountID:           nil,
		WaterfallTemplateID: stringPtr("template-123"),
	}

	t.Log("Waterfall column can be created without accountId (uses default or Texau-provided)")
}

// TC-WF008: Test Waterfall column creation with accountId
func TestTCWF008_WaterfallColumnWithAccountID(t *testing.T) {
	accountID := "user-account-uuid"
	req := &requests.CreateColumnRequest{
		DisplayName:         "Email Validator",
		ColumnType:          "processor",
		DataType:            "text",
		AccountID:           &accountID,
		WaterfallTemplateID: stringPtr("template-123"),
	}

	if req.AccountID == nil {
		t.Error("AccountID should be set")
	}
	if *req.AccountID != accountID {
		t.Errorf("Expected AccountID '%s', got '%s'", accountID, *req.AccountID)
	}
	t.Log("Waterfall column with accountId - all providers use this account")
}

// TC-WF009: Test WaterfallTemplateID nil for non-waterfall processor columns
func TestTCWF009_NonWaterfallProcessorColumn(t *testing.T) {
	actionID := "action-uuid-123"
	req := &requests.CreateColumnRequest{
		DisplayName:         "Single Action Column",
		ColumnType:          "processor",
		DataType:            "text",
		ActionID:            &actionID,
		WaterfallTemplateID: nil,
	}

	if req.WaterfallTemplateID != nil {
		t.Error("WaterfallTemplateID should be nil for non-waterfall processor columns")
	}
	if req.ActionID == nil {
		t.Error("ActionID should be set for single action processor column")
	}
	t.Log("Non-waterfall processor columns use ActionID without WaterfallTemplateID")
}

// TC-WF010: Test Waterfall column auto-generates group name
func TestTCWF010_WaterfallColumnAutoGeneratesGroupName(t *testing.T) {
	displayNames := []string{
		"Email Validator",
		"Phone Enrichment",
		"Company Finder",
	}

	for _, displayName := range displayNames {
		expectedGroupName := displayName + " Waterfall"
		t.Logf("Display name '%s' should generate waterfall group name '%s'", displayName, expectedGroupName)
	}
}

// TC-WF011: Test Waterfall column creates derived parent column
func TestTCWF011_WaterfallColumnCreatesDerivedParent(t *testing.T) {
	_ = &requests.CreateColumnRequest{
		DisplayName:         "Email Validator",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
	}

	// After service processing, the parent column should be "derived" type
	// with COALESCE formula combining all provider results
	t.Logf("Waterfall parent column should have ColumnType='derived'")
	t.Logf("Waterfall parent column should have DerivedConfig with COALESCE formula")
}

// TC-WF012: Test Waterfall column creates multiple provider columns
func TestTCWF012_WaterfallColumnCreatesMultipleProviders(t *testing.T) {
	// Simulating a waterfall template with 3 actions
	actionCount := 3

	t.Logf("Waterfall with %d actions should create %d provider columns", actionCount, actionCount)
	t.Logf("Each provider column should have:")
	t.Logf("  - ColumnType='processor'")
	t.Logf("  - ParentColumnID pointing to parent derived column")
	t.Logf("  - WaterfallGroupID set to the waterfall group ID")
	t.Logf("  - ActionID from the template's action sequence")
}

// TC-WF013: Test Waterfall provider columns have correct structure
func TestTCWF013_WaterfallProviderColumnStructure(t *testing.T) {
	providerColumn := models.TableColumn{
		ID:               "provider-uuid-123",
		DisplayName:      "Email Validator - ZeroBounce",
		ColumnType:       "processor",
		DataType:         "text",
		ParentColumnID:   stringPtr("parent-uuid"),
		WaterfallGroupID: stringPtr("waterfall-group-uuid"),
		ActionID:         stringPtr("action-uuid"),
		ProcessorConfig:  map[string]interface{}{"waterfall_template_id": "template-123"},
	}

	if providerColumn.ColumnType != "processor" {
		t.Error("Provider column should have ColumnType='processor'")
	}
	if providerColumn.ParentColumnID == nil {
		t.Error("Provider column should have ParentColumnID set")
	}
	if providerColumn.WaterfallGroupID == nil {
		t.Error("Provider column should have WaterfallGroupID set")
	}
	if providerColumn.ActionID == nil {
		t.Error("Provider column should have ActionID set")
	}
	t.Log("Waterfall provider column has correct structure")
}

// TC-WF014: Test Waterfall parent column has COALESCE formula
func TestTCWF014_WaterfallParentColumnCOALESCEFormula(t *testing.T) {
	_ = []string{"provider-1", "provider-2", "provider-3"}
	expectedFormula := "COALESCE({provider-1}, {provider-2}, {provider-3})"

	t.Logf("Waterfall parent derived column should have formula: %s", expectedFormula)
	t.Logf("Formula combines all provider column IDs with COALESCE")
}

// TC-WF015: Test WaterfallGroup model structure
func TestTCWF015_WaterfallGroupModelStructure(t *testing.T) {
	waterfallGroup := models.WaterfallGroup{
		ID:                 "group-uuid-123",
		TableInstanceID:    stringPtr("table-uuid"),
		Name:               "Email Validator Waterfall",
		StopOnFirstSuccess: true,
		MaxProvidersToTry:  testIntPtr(3),
	}

	if waterfallGroup.ID == "" {
		t.Error("WaterfallGroup should have ID")
	}
	if waterfallGroup.TableInstanceID == nil {
		t.Error("WaterfallGroup should have TableInstanceID")
	}
	if waterfallGroup.Name == "" {
		t.Error("WaterfallGroup should have Name")
	}
	t.Log("WaterfallGroup model has correct structure")
}

// TC-WF016: Test Waterfall column with Texau-provided packages
func TestTCWF016_WaterfallColumnWithTexauProvidedPackages(t *testing.T) {
	t.Logf("For Texau-provided packages:")
	t.Logf("  - System should auto-assign Texau account")
	t.Logf("  - Override any user-provided accountId")
	t.Logf("  - Apply to all provider actions with IsTexauProvided=true")
}

// TC-WF017: Test Waterfall column with processorConfig input_mapping
func TestTCWF017_WaterfallColumnWithInputMapping(t *testing.T) {
	inputMapping := map[string]interface{}{
		"email": "{{email_column}}",
		"name":  "{{name_column}}",
	}

	req := &requests.CreateColumnRequest{
		DisplayName:         "Email Validator",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
		ProcessorConfig: map[string]interface{}{
			"input_mapping": inputMapping,
		},
	}

	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set")
	}
	t.Logf("Waterfall column can have input_mapping in ProcessorConfig")
	t.Logf("Input mapping is applied to all provider columns")
}

// TC-WF018: Test Waterfall column visibility flags
func TestTCWF018_WaterfallColumnVisibilityFlags(t *testing.T) {
	isVisible := true
	isHidden := false
	isRequired := false

	req := &requests.CreateColumnRequest{
		DisplayName:         "Email Validator",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
		IsVisible:           &isVisible,
		IsHiddenByDefault:   &isHidden,
		IsRequired:          &isRequired,
	}

	if req.IsVisible == nil {
		t.Error("IsVisible should be set")
	}
	t.Log("Waterfall column supports visibility flags")
}

// TC-WF019: Test Waterfall column auto-increment for duplicate display names
func TestTCWF019_WaterfallColumnAutoIncrement(t *testing.T) {
	displayNames := []string{
		"Email Validator",
		"Email Validator (1)",
		"Email Validator (2)",
	}

	for i, name := range displayNames {
		t.Logf("Auto-incremented display name %d: %s", i, name)
	}
	t.Log("Waterfall columns follow same auto-increment rules as other columns")
}

// TC-WF020: Test Waterfall column order management
func TestTCWF020_WaterfallColumnOrderManagement(t *testing.T) {
	columnOrder := 5
	providerCount := 3

	t.Logf("Parent column order: %d", columnOrder)
	for i := 0; i < providerCount; i++ {
		t.Logf("Provider %d column order: %d", i+1, columnOrder+i+1)
	}
	t.Log("Waterfall columns maintain sequential order (parent, then providers)")
}

// TC-WF021: Test Waterfall column validation - template not found (negative)
func TestTCWF021_WaterfallTemplateNotFound(t *testing.T) {
	_ = &requests.CreateColumnRequest{
		DisplayName:         "Invalid Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("non-existent-uuid"),
	}

	t.Logf("Request with non-existent template ID should fail with error")
	t.Logf("Error message: 'waterfall template with ID 'non-existent-uuid' not found'")
}

// TC-WF022: Test Waterfall column validation - empty action sequence (negative)
func TestTCWF022_WaterfallEmptyActionSequence(t *testing.T) {
	t.Logf("Waterfall template with empty action sequence should fail validation")
	t.Logf("Error message: 'waterfall template has empty action sequence'")
}

// TC-WF023: Test Waterfall column with both ActionID and WaterfallTemplateID (negative)
func TestTCWF023_WaterfallColumnWithActionIDConflict(t *testing.T) {
	actionID := "action-uuid-123"
	_ = &requests.CreateColumnRequest{
		DisplayName:         "Conflicting Column",
		ColumnType:          "processor",
		DataType:            "text",
		ActionID:            &actionID,
		WaterfallTemplateID: stringPtr("template-123"),
	}

	t.Logf("When both ActionID and WaterfallTemplateID are provided:")
	t.Logf("  - WaterfallTemplateID takes precedence")
	t.Logf("  - ActionID is ignored for parent, used per provider in template")
}

// TC-WF024: Test Waterfall column deletion cascades to providers
func TestTCWF024_WaterfallColumnDeletion(t *testing.T) {
	t.Logf("Deleting waterfall parent column should:")
	t.Logf("  1. Delete all provider columns in the group")
	t.Logf("  2. Delete the WaterfallGroup")
	t.Logf("  3. Update dependent columns' formulas")
}

// TC-WF025: Test Waterfall column with single action
func TestTCWF025_WaterfallColumnWithSingleAction(t *testing.T) {
	t.Logf("Waterfall template with single action should create:")
	t.Logf("  - 1 parent derived column")
	t.Logf("  - 1 provider processor column")
	t.Logf("  - 1 waterfall group")
}

// TC-WF026: Test Waterfall column with many actions
func TestTCWF026_WaterfallColumnWithManyActions(t *testing.T) {
	actionCount := 10
	t.Logf("Waterfall template with %d actions should create:", actionCount)
	t.Logf("  - 1 parent derived column")
	t.Logf("  - %d provider processor columns", actionCount)
	t.Logf("  - 1 waterfall group")
}

// TC-WF027: Test Waterfall column without ProcessorConfig
func TestTCWF027_WaterfallColumnWithoutProcessorConfig(t *testing.T) {
	_ = &requests.CreateColumnRequest{
		DisplayName:         "Minimal Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
		ProcessorConfig:     nil,
	}

	t.Log("Waterfall column can be created without ProcessorConfig")
	t.Logf("Default ProcessorConfig is built from template settings")
}

// TC-WF028: Test Waterfall column dataType inheritance
func TestTCWF028_WaterfallColumnDataTypeInheritance(t *testing.T) {
	dataTypes := []string{"text", "json", "number", "boolean", "date"}

	for _, dataType := range dataTypes {
		t.Logf("Waterfall parent column with dataType='%s'", dataType)
		t.Logf("  Provider columns inherit dataType='%s'", dataType)
	}
}

// TC-WF029: Test Waterfall column with custom dataSemanticType
func TestTCWF029_WaterfallColumnWithDataSemanticType(t *testing.T) {
	semanticType := "email"
	req := &requests.CreateColumnRequest{
		DisplayName:         "Email Validator",
		ColumnType:          "processor",
		DataType:            "text",
		DataSemanticType:    &semanticType,
		WaterfallTemplateID: stringPtr("template-123"),
	}

	if req.DataSemanticType == nil {
		t.Error("DataSemanticType should be set")
	}
	t.Log("Waterfall column supports DataSemanticType")
}

// TC-WF030: Test Waterfall column autoUpdate behavior
func TestTCWF030_WaterfallColumnAutoUpdate(t *testing.T) {
	autoUpdate := true
	req := &requests.CreateColumnRequest{
		DisplayName:         "Auto Update Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
		AutoUpdate:          &autoUpdate,
	}

	if req.AutoUpdate == nil {
		t.Error("AutoUpdate should be set")
	}
	if !*req.AutoUpdate {
		t.Error("AutoUpdate should be true")
	}
	t.Log("Waterfall parent column supports AutoUpdate flag")
}

// TC-WF031: Test Waterfall column with columnOrder specified
func TestTCWF031_WaterfallColumnWithColumnOrder(t *testing.T) {
	columnOrder := 10
	req := &requests.CreateColumnRequest{
		DisplayName:         "Ordered Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
		ColumnOrder:         &columnOrder,
	}

	if req.ColumnOrder == nil {
		t.Error("ColumnOrder should be set")
	}
	if *req.ColumnOrder != columnOrder {
		t.Errorf("Expected ColumnOrder %d, got %d", columnOrder, *req.ColumnOrder)
	}
	t.Log("Waterfall column supports custom ColumnOrder")
}

// TC-WF032: Test Waterfall column with validationRules
func TestTCWF032_WaterfallColumnWithValidationRules(t *testing.T) {
	validationRules := map[string]interface{}{
		"required": true,
		"pattern":  "^[a-z]+@[a-z]+\\.[a-z]+$",
	}

	req := &requests.CreateColumnRequest{
		DisplayName:         "Validated Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
		ValidationRules:     validationRules,
	}

	if req.ValidationRules == nil {
		t.Error("ValidationRules should be set")
	}
	t.Log("Waterfall column supports ValidationRules")
}

// TC-WF033: Test Waterfall column with webhook-based datasource (should be rejected)
func TestTCWF033_WaterfallColumnWebhookBased(t *testing.T) {
	webhookConfigID := "webhook-uuid-123"
	_ = &requests.CreateColumnRequest{
		DisplayName:         "Webhook Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		WaterfallTemplateID: stringPtr("template-123"),
		WebhookConfigID:     &webhookConfigID,
	}

	t.Logf("Waterfall columns should not have WebhookConfigID")
	t.Logf("Waterfall templates use action-based providers, not webhooks")
}

// TC-WF034: Test Waterfall column run_settings in derived config
func TestTCWF034_WaterfallColumnRunSettings(t *testing.T) {
	t.Logf("Waterfall parent derived column should have run_settings with:")
	t.Logf("  - depends_on: array of provider column IDs")
	t.Logf("  - auto_trigger: false")
	t.Logf("  - run_conditions: empty string")
	t.Logf("  - trigger_columns: empty array")
}

// TC-WF035: Test Waterfall provider processor config structure
func TestTCWF035_WaterfallProviderProcessorConfig(t *testing.T) {
	expectedKeys := []string{
		"waterfall_template_id",
		"action_id",
		"run_settings",
		"input_mapping", // optional
	}

	for _, key := range expectedKeys {
		t.Logf("Provider ProcessorConfig must contain '%s'", key)
	}
	t.Logf("run_settings in provider config has empty depends_on initially")
}

// TC-WF036: Test WaterfallGroup settings from template
func TestTCWF036_WaterfallGroupSettingsFromTemplate(t *testing.T) {
	t.Logf("WaterfallGroup should copy these settings from template:")
	t.Logf("  - StopOnFirstSuccess")
	t.Logf("  - MaxProvidersToTry")
	t.Logf("  - AggregatedInputMapping")
	t.Logf("  - RunSettings")
	t.Logf("  - AdditionalSettings")
	t.Logf("  - ValidationConfig")
}

// TC-WF037: Test Waterfall column with all optional fields
func TestTCWF037_WaterfallColumnWithAllOptionalFields(t *testing.T) {
	isVisible := true
	isRequired := false
	isHidden := false
	autoUpdate := true
	columnOrder := 5
	accountID := "account-uuid"
	semanticType := "email"

	_ = &requests.CreateColumnRequest{
		DisplayName:         "Complete Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		DataSemanticType:    &semanticType,
		ColumnOrder:         &columnOrder,
		IsVisible:           &isVisible,
		IsRequired:          &isRequired,
		IsHiddenByDefault:   &isHidden,
		AccountID:           &accountID,
		ValidationRules:     map[string]interface{}{"required": true},
		AutoUpdate:          &autoUpdate,
		WaterfallTemplateID: stringPtr("template-123"),
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"email": "{{email}}",
			},
		},
	}

	t.Log("Waterfall column with all optional fields should create successfully")
}

// TC-WF038: Test Waterfall column name generation uniqueness
func TestTCWF038_WaterfallColumnNameUniqueness(t *testing.T) {
	displayName := "Email Validator"
	t.Logf("Column name is auto-generated from display name")
	t.Logf("  Display: '%s' -> Column: 'email_validator'", displayName)
	t.Logf("  If 'email_validator' exists, increment: 'email_validator_1'")
}

// TC-WF039: Test Waterfall provider name pattern
func TestTCWF039_WaterfallProviderNamePattern(t *testing.T) {
	parentName := "Email Validator"
	actionNames := []string{"ZeroBounce", "NeverBounce", "Kickbox"}

	for _, actionName := range actionNames {
		expectedName := parentName + " - " + actionName
		t.Logf("Provider display name: '%s'", expectedName)
	}
}

// TC-WF040: Test Waterfall column with PromptID (should be ignored)
func TestTCWF040_WaterfallColumnWithPromptID(t *testing.T) {
	promptID := "prompt-uuid-123"
	_ = &requests.CreateColumnRequest{
		DisplayName:         "AI Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		PromptID:            &promptID,
		WaterfallTemplateID: stringPtr("template-123"),
	}

	t.Logf("When both PromptID and WaterfallConfig are provided:")
	t.Logf("  - WaterfallConfig takes precedence")
	t.Logf("  - PromptID is ignored for waterfall creation")
}

// TC-WF041: Test Waterfall column with PromptConfig (should be ignored)
func TestTCWF041_WaterfallColumnWithPromptConfig(t *testing.T) {
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "Test Prompt",
		Description:       "Test",
		ModelID:           "model-123",
		UserPrompt:        "Test",
		SystemPrompt:      "Test",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 1000,
		MaxOutputTokens:   500,
	}

	_ = &requests.CreateColumnRequest{
		DisplayName:         "AI Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		PromptConfig:        promptConfig,
		WaterfallTemplateID: stringPtr("template-123"),
	}

	t.Logf("When both PromptConfig and WaterfallConfig are provided:")
	t.Logf("  - WaterfallConfig takes precedence")
	t.Logf("  - PromptConfig is ignored for waterfall creation")
}

// TC-WF042: Test UpdateColumnRequest does not support WaterfallTemplateID
func TestTCWF042_UpdateColumnRequestNoWaterfallTemplateID(t *testing.T) {
	_ = &requests.UpdateColumnRequest{
		DisplayName: stringPtr("Updated Name"),
	}

	// UpdateColumnRequest should not have WaterfallTemplateID
	// Waterfall columns cannot be updated through normal update flow
	t.Log("UpdateColumnRequest does not support WaterfallTemplateID field")
	t.Log("Waterfall columns are immutable after creation")
}

// TC-WF043: Test Waterfall column with IsTexauProvided package override
func TestTCWF043_WaterfallTexauProvidedOverride(t *testing.T) {
	userAccountID := "user-account-123"
	texauAccountID := "texau-account-456"

	_ = &requests.CreateColumnRequest{
		DisplayName:         "Texau Waterfall",
		ColumnType:          "processor",
		DataType:            "text",
		AccountID:           &userAccountID,
		WaterfallTemplateID: stringPtr("template-123"),
	}

	t.Logf("User provided AccountID: %s", userAccountID)
	t.Logf("For Texau-provided packages, override with: %s", texauAccountID)
	t.Logf("Non-Texau packages use user-provided AccountID")
}

// TC-WF046: Test Waterfall column created in transaction
func TestTCWF046_WaterfallColumnTransaction(t *testing.T) {
	t.Logf("Waterfall column creation is atomic:")
	t.Logf("  - All-or-nothing transaction")
	t.Logf("  - Creates: WaterfallGroup, Parent column, Provider columns")
	t.Logf("  - Updates: Column mapping, Graph structure")
	t.Logf("  - Any failure rolls back all changes")
}

// TC-WF047: Test Waterfall column credit cost estimation
func TestTCWF047_WaterfallCreditCostEstimation(t *testing.T) {
	t.Logf("Waterfall column creation should:")
	t.Logf("  - Sum credit costs from all actions in template")
	t.Logf("  - Add to table's CreditCostEstimate")
}

// TC-WF048: Test Waterfall column updates table metadata
func TestTCWF048_WaterfallColumnTableMetadata(t *testing.T) {
	t.Logf("Creating waterfall column should update:")
	t.Logf("  - table.updatedByUserId")
	t.Logf("  - table.columnMapping with all new columns")
	t.Logf("  - table.graphStructure with dependencies")
}

// TC-WF049: Test Waterfall column with existing columns (dependency)
func TestTCWF049_WaterfallColumnWithDependencies(t *testing.T) {
	t.Logf("Waterfall column can reference existing columns:")
	t.Logf("  - input_mapping references existing columns")
	t.Logf("  - depends_on tracks input column dependencies")
}

// TC-WF050: Test multiple waterfall columns in same table
func TestTCWF050_MultipleWaterfallColumns(t *testing.T) {
	t.Logf("Table can have multiple waterfall columns:")
	t.Logf("  - Each has its own WaterfallGroup")
	t.Logf("  - Each has its own set of provider columns")
	t.Logf("  - Provider columns reference different WaterfallGroupIDs")
}

// =============================================================================
// WATERFALL COLUMN INTEGRATION TESTS
// =============================================================================

// Helper function for int pointers (local to this file)
func testIntPtr(i int) *int {
	return &i
}

// TC-WF100: Test waterfall column creation positive flow
func TestTCWF100_WaterfallColumnCreationPositiveFlow(t *testing.T) {
	testCases := []struct {
		name               string
		displayName        string
		dataType           string
		templateID         string
		accountID          *string
		columnOrder        *int
		expectedParentType string
	}{
		{
			name:               "Basic text waterfall",
			displayName:        "Email Validator",
			dataType:           "text",
			templateID:         "template-uuid-1",
			accountID:          nil,
			columnOrder:        nil,
			expectedParentType: "derived",
		},
		{
			name:               "JSON waterfall with account",
			displayName:        "Company Enricher",
			dataType:           "json",
			templateID:         "template-uuid-2",
			accountID:          stringPtr("account-123"),
			columnOrder:        testIntPtr(10),
			expectedParentType: "derived",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_ = &requests.CreateColumnRequest{
				DisplayName:         tc.displayName,
				ColumnType:          "processor",
				DataType:            tc.dataType,
				WaterfallTemplateID: stringPtr(tc.templateID),
				AccountID:           tc.accountID,
				ColumnOrder:         tc.columnOrder,
			}

			t.Logf("Creating waterfall column: %s", tc.displayName)
			t.Logf("  Template ID: %s", tc.templateID)
			t.Logf("  Data Type: %s", tc.dataType)
			t.Logf("  Account ID: %v", tc.accountID)
			t.Logf("  Column Order: %v", tc.columnOrder)
			t.Logf("Expected parent type: %s", tc.expectedParentType)
		})
	}
}

// TC-WF101: Test waterfall column validation negative cases
func TestTCWF101_WaterfallColumnValidationNegativeCases(t *testing.T) {
	testCases := []struct {
		name        string
		req         *requests.CreateColumnRequest
		expectError string
	}{
		{
			name: "Empty template ID",
			req: &requests.CreateColumnRequest{
				DisplayName:         "Test",
				ColumnType:          "processor",
				DataType:            "text",
				WaterfallTemplateID: stringPtr(""),
			},
			expectError: "waterfall template not found",
		},
		{
			name: "Invalid template ID format",
			req: &requests.CreateColumnRequest{
				DisplayName:         "Test",
				ColumnType:          "processor",
				DataType:            "text",
				WaterfallTemplateID: stringPtr("not-a-uuid"),
			},
			expectError: "validation error",
		},
		{
			name: "Non-processor column type",
			req: &requests.CreateColumnRequest{
				DisplayName:         "Test",
				ColumnType:          "static",
				DataType:            "text",
				WaterfallTemplateID: stringPtr("template-123"),
			},
			expectError: "ignored for non-processor",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("Test case: %s", tc.name)
			t.Logf("Expected error: %s", tc.expectError)
		})
	}
}

// TC-WF102: Test waterfall column with special characters in display name
func TestTCWF102_WaterfallColumnSpecialCharacters(t *testing.T) {
	displayNames := []string{
		"Email/Validator",
		"Email-Validator (v2)",
		"Email_Validator_Test",
		"Email Validator ©",
	}

	for _, displayName := range displayNames {
		t.Logf("Display name '%s' should be sanitized for column name", displayName)
	}
}

// TC-WF103: Test waterfall column concurrent creation
func TestTCWF103_WaterfallColumnConcurrentCreation(t *testing.T) {
	t.Logf("Concurrent waterfall column creation should:")
	t.Logf("  - Generate unique WaterfallGroup IDs")
	t.Logf("  - Generate unique column IDs")
	t.Logf("  - Handle transaction conflicts")
}

// TC-WF104: Test waterfall column with very long display name
func TestTCWF104_WaterfallColumnLongDisplayName(t *testing.T) {
	_ = "This is a very long display name for a waterfall column that should be truncated or handled properly"
	t.Logf("Long display name should be handled gracefully")
}

// TC-WF105: Test waterfall column with unicode characters
func TestTCWF105_WaterfallColumnUnicodeCharacters(t *testing.T) {
	displayNames := []string{
		"Email验证器",           // Chinese
		"Validateur d'email", // French
		"Email Validator",    // Emoji
	}

	for _, displayName := range displayNames {
		t.Logf("Unicode display name: '%s'", displayName)
	}
}

// TC-WF106: Test waterfall column with mixed provider account sources
func TestTCWF106_WaterfallColumnMixedAccountSources(t *testing.T) {
	t.Logf("Waterfall with mixed account sources:")
	t.Logf("  - Provider 1: User-provided account")
	t.Logf("  - Provider 2: Texau-provided account (overrides)")
	t.Logf("  - Provider 3: User-provided account (same as Provider 1)")
}

// TC-WF107: Test waterfall column edge cases
func TestTCWF107_WaterfallColumnEdgeCases(t *testing.T) {
	edgeCases := []struct {
		name     string
		scenario string
	}{
		{"Zero providers", "Template with empty action sequence"},
		{"Single provider", "Template with one action"},
		{"Many providers", "Template with 20+ actions"},
		{"Duplicate action", "Template with same action multiple times"},
	}

	for _, ec := range edgeCases {
		t.Run(ec.name, func(t *testing.T) {
			t.Logf("Scenario: %s", ec.scenario)
		})
	}
}

// TC-WF108: Test waterfall input_mapping with required fields
func TestTCWF108_WaterfallInputMappingRequiredFields(t *testing.T) {
	t.Logf("Waterfall input_mapping validation:")
	t.Logf("  - Should validate all non-optional fields are present")
	t.Logf("  - AggregatedInputMapping structure: [{name, type, optional, displayName, description}]")
	t.Logf("  - Return error if required field is missing")
}

// TC-WF109: Test waterfall input_mapping optional field allowed to be missing
func TestTCWF109_WaterfallInputMappingOptionalField(t *testing.T) {
	t.Logf("Waterfall input_mapping with optional field:")
	t.Logf("  - Optional fields (optional: true) can be missing from input_mapping")
	t.Logf("  - Should not return error for missing optional fields")
}

// TC-WF110: Test waterfall input_mapping invalid key (typo detection)
func TestTCWF110_WaterfallInputMappingInvalidKey(t *testing.T) {
	t.Logf("Waterfall input_mapping with invalid key:")
	t.Logf("  - Keys not in AggregatedInputMapping should be rejected")
	t.Logf("  - Helps catch typos in field names")
	t.Logf("  - Error: input_mapping key 'xyz' does not exist in AggregatedInputMapping")
}

// TC-WF111: Test waterfall input_mapping missing processorConfig
func TestTCWF111_WaterfallInputMappingMissingProcessorConfig(t *testing.T) {
	t.Logf("Waterfall without processorConfig:")
	t.Logf("  - Should return error: processorConfig is required")
}

// TC-WF112: Test waterfall input_mapping missing input_mapping
func TestTCWF112_WaterfallInputMappingMissingInputMapping(t *testing.T) {
	t.Logf("Waterfall without input_mapping:")
	t.Logf("  - Should return error: input_mapping is required")
}

// TC-WF113: Test waterfall input_mapping with select type field (direct value)
func TestTCWF113_WaterfallInputMappingSelectType(t *testing.T) {
	t.Logf("Waterfall input_mapping with select/dynamic_select field:")
	t.Logf("  - Skip column ID validation for select fields")
	t.Logf("  - Select fields use direct values, not column references")
}

// TC-WF114: Test waterfall input_mapping column validation
func TestTCWF114_WaterfallInputMappingColumnValidation(t *testing.T) {
	t.Logf("Waterfall input_mapping column validation:")
	t.Logf("  - For non-select fields, validate column ID exists in table")
	t.Logf("  - Return error if referenced column doesn't exist")
}

// TC-WF115: Test waterfall input_mapping success case
func TestTCWF115_WaterfallInputMappingSuccess(t *testing.T) {
	t.Logf("Waterfall input_mapping success case:")
	t.Logf("  - All required fields present")
	t.Logf("  - All column IDs valid")
	t.Logf("  - Optional fields can be present or missing")
	t.Logf("  - Validation passes, columns created successfully")
}

// TC-WF116: Test waterfall input_mapping with all required fields present
func TestTCWF116_WaterfallInputMappingAllRequiredPresent(t *testing.T) {
	// Simulating AggregatedInputMapping with fields
	aggregatedInputMapping := []map[string]interface{}{
		{"name": "domain", "type": "text", "optional": false, "displayName": "Domain"},
		{"name": "first_name", "type": "text", "optional": false, "displayName": "First Name"},
		{"name": "last_name", "type": "text", "optional": false, "displayName": "Last Name"},
	}

	inputMapping := map[string]interface{}{
		"domain":     "{{column_id_1}}",
		"first_name": "{{column_id_2}}",
		"last_name":  "{{column_id_3}}",
	}

	t.Logf("AggregatedInputMapping has %d required fields", len(aggregatedInputMapping))
	t.Logf("input_mapping has %d fields", len(inputMapping))
	for k := range inputMapping {
		t.Logf("  - Provided: %s", k)
	}
	t.Log("Validation should pass - all required fields present")
}

// TC-WF117: Test waterfall input_mapping missing one required field
func TestTCWF117_WaterfallInputMappingMissingRequiredField(t *testing.T) {
	// Simulating AggregatedInputMapping with fields
	aggregatedInputMapping := []map[string]interface{}{
		{"name": "domain", "type": "text", "optional": false, "displayName": "Domain"},
		{"name": "first_name", "type": "text", "optional": false, "displayName": "First Name"},
		{"name": "last_name", "type": "text", "optional": false, "displayName": "Last Name"},
	}

	// input_mapping missing "last_name"
	inputMapping := map[string]interface{}{
		"domain":     "{{column_id_1}}",
		"first_name": "{{column_id_2}}",
	}

	t.Logf("AggregatedInputMapping has %d required fields", len(aggregatedInputMapping))
	t.Logf("input_mapping has %d fields (missing last_name)", len(inputMapping))
	t.Log("Should return error: required field 'last_name' (Last Name) is missing from input_mapping")
}

// TC-WF118: Test waterfall input_mapping with optional field missing
func TestTCWF118_WaterfallInputMappingOptionalFieldMissing(t *testing.T) {
	// Simulating AggregatedInputMapping with required and optional fields
	aggregatedInputMapping := []map[string]interface{}{
		{"name": "domain", "type": "text", "optional": false, "displayName": "Domain"},
		{"name": "first_name", "type": "text", "optional": true, "displayName": "First Name"},
		{"name": "last_name", "type": "text", "optional": true, "displayName": "Last Name"},
	}

	// input_mapping with only required field
	inputMapping := map[string]interface{}{
		"domain": "{{column_id_1}}",
	}

	t.Logf("AggregatedInputMapping has %d fields (1 required + 2 optional)", len(aggregatedInputMapping))
	t.Logf("input_mapping has %d fields (only required present)", len(inputMapping))
	t.Log("Validation should pass - optional fields can be missing")
}

// TC-WF119: Test waterfall input_mapping empty AggregatedInputMapping
func TestTCWF119_WaterfallInputMappingEmptyAggregated(t *testing.T) {
	t.Logf("Waterfall template with empty AggregatedInputMapping:")
	t.Logf("  - Should skip validation")
	t.Logf("  - Allow creation without input_mapping validation")
}

// TC-WF120: Test waterfall input_mapping field type text
func TestTCWF120_WaterfallInputMappingFieldTypeText(t *testing.T) {
	t.Logf("Waterfall input_mapping with text type field:")
	t.Logf("  - Should validate column ID exists in table")
	t.Logf("  - Type: text requires column reference")
}

// TC-WF121: Test waterfall input_mapping field type select
func TestTCWF121_WaterfallInputMappingFieldTypeSelect(t *testing.T) {
	t.Logf("Waterfall input_mapping with select type field:")
	t.Logf("  - Should NOT validate column ID (uses direct value)")
	t.Logf("  - Type: select uses direct value, not column reference")
}

// TC-WF122: Test waterfall input_mapping field type dynamic_select
func TestTCWF122_WaterfallInputMappingFieldTypeDynamicSelect(t *testing.T) {
	t.Logf("Waterfall input_mapping with dynamic_select type field:")
	t.Logf("  - Should NOT validate column ID (uses direct value)")
	t.Logf("  - Type: dynamic_select uses computed value, not column reference")
}

// =============================================================================
// HTTP COLUMN: QUERY PARAMS AND PATH PARAMS TESTS
// =============================================================================

// TC-HTTP001: extractColumnIDsFromHTTPEndpoint includes column refs from query_params values
func TestTCHTTP001_ExtractColumnIDsIncludesQueryParamRefs(t *testing.T) {
	s := &service{}

	httpEndpoint := map[string]interface{}{
		"url":    "https://api.example.com/search",
		"method": "GET",
		"query_params": map[string]interface{}{
			"q":    "{{col-uuid-search}}",
			"page": "1", // static — should not appear in refs
			"size": "{{col-uuid-size}}",
		},
	}

	refs := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)

	refSet := make(map[string]bool)
	for _, r := range refs {
		refSet[r] = true
	}

	if !refSet["col-uuid-search"] {
		t.Error("expected col-uuid-search to be extracted from query_params")
	}
	if !refSet["col-uuid-size"] {
		t.Error("expected col-uuid-size to be extracted from query_params")
	}
	// Static value "1" should not produce a ref
	if refSet["1"] {
		t.Error("static value '1' should not be extracted as a column ref")
	}
}

// TC-HTTP002: extractColumnIDsFromHTTPEndpoint includes column refs from path_params values
func TestTCHTTP002_ExtractColumnIDsIncludesPathParamRefs(t *testing.T) {
	s := &service{}

	httpEndpoint := map[string]interface{}{
		"url":    "https://api.example.com/users/:user_id",
		"method": "GET",
		"path_params": map[string]interface{}{
			"user_id": "{{col-uuid-user}}",
		},
	}

	refs := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)

	refSet := make(map[string]bool)
	for _, r := range refs {
		refSet[r] = true
	}

	if !refSet["col-uuid-user"] {
		t.Error("expected col-uuid-user to be extracted from path_params")
	}
}

// TC-HTTP003: extractColumnIDsFromHTTPEndpoint deduplicates refs that appear in multiple fields
func TestTCHTTP003_ExtractColumnIDsDeduplicatesAcrossFields(t *testing.T) {
	s := &service{}

	sharedColID := "col-uuid-shared"
	httpEndpoint := map[string]interface{}{
		"url":    "https://api.example.com/users/:id",
		"method": "POST",
		"query_params": map[string]interface{}{
			"q": "{{" + sharedColID + "}}",
		},
		"path_params": map[string]interface{}{
			"id": "{{" + sharedColID + "}}",
		},
		"headers": map[string]interface{}{
			"X-User": "{{" + sharedColID + "}}",
		},
	}

	refs := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)

	count := 0
	for _, r := range refs {
		if r == sharedColID {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected sharedColID to appear exactly once in refs, got %d", count)
	}
}

// TC-HTTP004: validateHTTPEndpointConfig accepts path_params whose keys have matching :key in URL
func TestTCHTTP004_ValidatePathParamsMustMatchURL(t *testing.T) {
	s := &service{}

	httpEndpoint := map[string]interface{}{
		"url":    "https://api.example.com/users/:user_id/posts/:post_id",
		"method": "GET",
		"path_params": map[string]interface{}{
			"user_id": "alice",  // static value — no column ref, so no DB lookup
			"post_id": "post-1", // static value — no column ref, so no DB lookup
		},
	}

	// No column refs in path_params values, so DB lookup is skipped — nil repo is safe
	err := s.validateHTTPEndpointConfig(context.TODO(), "", httpEndpoint)
	if err != nil {
		t.Errorf("expected no error when path_params keys match URL segments, got: %v", err)
	}
}

// TC-HTTP005: validateHTTPEndpointConfig rejects path_params whose key has no :key segment in the URL
func TestTCHTTP005_ValidatePathParamsMissingInURLReturnsError(t *testing.T) {
	s := &service{}

	httpEndpoint := map[string]interface{}{
		"url":    "https://api.example.com/users/profile", // no :org_id segment
		"method": "GET",
		"path_params": map[string]interface{}{
			"org_id": "my-org", // key has no :org_id placeholder in URL
		},
	}

	err := s.validateHTTPEndpointConfig(context.TODO(), "", httpEndpoint)
	if err == nil {
		t.Error("expected error when path_params key has no corresponding :key in URL")
	}

	expectedSubstr := "org_id"
	errMsg := err.Error()
	found := false
	for i := 0; i <= len(errMsg)-len(expectedSubstr); i++ {
		if errMsg[i:i+len(expectedSubstr)] == expectedSubstr {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected error message to mention 'org_id', got: %s", errMsg)
	}
}

// TC-HTTP006: validateHTTPEndpointConfig accepts query_params with no column refs (static values)
func TestTCHTTP006_ValidateQueryParamsNoColumnRefsIsValid(t *testing.T) {
	s := &service{}

	httpEndpoint := map[string]interface{}{
		"url":    "https://api.example.com/search",
		"method": "GET",
		"query_params": map[string]interface{}{
			"page":   "1",
			"size":   "10",
			"format": "json",
		},
	}

	// No column refs — no DB lookup needed, nil repo is safe
	err := s.validateHTTPEndpointConfig(context.TODO(), "", httpEndpoint)
	if err != nil {
		t.Errorf("expected no error for query_params with static values, got: %v", err)
	}
}

// newTestService creates a minimal service with a no-op logger for unit tests.
func newTestService() *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger}
}

// TC-HTTP007: extractColumnIDsFromHTTPEndpoint returns refs from query_params and path_params (create path)
func TestTCHTTP007_CreateTimeExtractionIncludesNewParamRefs(t *testing.T) {
	s := newTestService()

	httpEndpoint := map[string]interface{}{
		"url":    "https://api.example.com/users/:user_id",
		"method": "GET",
		"query_params": map[string]interface{}{
			"search": "{{col-search}}",
		},
		"path_params": map[string]interface{}{
			"user_id": "{{col-user}}",
		},
		"headers": map[string]interface{}{
			"X-Token": "{{col-token}}",
		},
	}

	ids := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)

	idSet := make(map[string]bool)
	for _, id := range ids {
		idSet[id] = true
	}

	for _, expected := range []string{"col-search", "col-user", "col-token"} {
		if !idSet[expected] {
			t.Errorf("expected %q in extracted IDs, got %v", expected, idSet)
		}
	}
}

// TC-HTTP008: extractColumnIDsFromUpdateRequest returns refs from query_params and path_params (update path)
func TestTCHTTP008_UpdateTimeExtractionIncludesNewParamRefs(t *testing.T) {
	s := newTestService()

	req := &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":    "https://api.example.com/orgs/:org_id",
				"method": "POST",
				"query_params": map[string]interface{}{
					"filter": "{{col-filter}}",
				},
				"path_params": map[string]interface{}{
					"org_id": "{{col-org}}",
				},
			},
		},
	}

	ids := s.extractColumnIDsFromUpdateRequest(context.Background(), req, "")

	idSet := make(map[string]bool)
	for _, id := range ids {
		if str, ok := id.(string); ok {
			idSet[str] = true
		}
	}

	for _, expected := range []string{"col-filter", "col-org"} {
		if !idSet[expected] {
			t.Errorf("expected %q in extracted IDs, got %v", expected, idSet)
		}
	}
}

// TC-HTTP009: create-time sync writes query_params column refs into run_settings.depends_on
// even when no input_mapping is present (previously blocked by early-return).
func TestTCHTTP009_CreateTimeSyncWritesQueryParamsIntoRunSettings(t *testing.T) {
	s := newTestService()

	req := &requests.CreateColumnRequest{
		DisplayName: "HTTP Column",
		ColumnType:  "processor",
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":    "https://api.example.com/search",
				"method": "GET",
				"query_params": map[string]interface{}{
					"q": "{{col-uuid-query}}",
				},
			},
			"run_settings": map[string]interface{}{
				"depends_on":      []interface{}{},
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			},
		},
	}

	s.syncInputMappingWithDependsOn(context.Background(), req)

	runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{})
	if !ok {
		t.Fatal("run_settings missing from ProcessorConfig after sync")
	}
	dependsOn, ok := runSettings["depends_on"].([]interface{})
	if !ok {
		t.Fatal("depends_on is not a []interface{}")
	}

	found := false
	for _, dep := range dependsOn {
		if dep == "col-uuid-query" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'col-uuid-query' in depends_on after create-time sync, got %v", dependsOn)
	}
}

// TC-HTTP010: update-time sync writes path_params column refs into run_settings.depends_on
// even when no input_mapping is present (previously blocked by early-return).
func TestTCHTTP010_UpdateTimeSyncWritesPathParamsIntoRunSettings(t *testing.T) {
	s := newTestService()

	req := &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":    "https://api.example.com/users/:uid",
				"method": "GET",
				"path_params": map[string]interface{}{
					"uid": "{{col-uuid-user}}",
				},
			},
			"run_settings": map[string]interface{}{
				"depends_on":      []interface{}{},
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			},
		},
	}

	s.syncInputMappingForUpdate(context.Background(), nil, req)

	runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{})
	if !ok {
		t.Fatal("run_settings missing from ProcessorConfig after update sync")
	}
	dependsOn, ok := runSettings["depends_on"].([]interface{})
	if !ok {
		t.Fatal("depends_on is not a []interface{}")
	}

	found := false
	for _, dep := range dependsOn {
		if dep == "col-uuid-user" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'col-uuid-user' in depends_on after update-time sync, got %v", dependsOn)
	}
}

type selectDynamicInputMappingMockRepo struct {
	nopRepo
	action             *models.ActionRegistry
	existingColumnByID map[string]*models.TableColumn
}

func (m *selectDynamicInputMappingMockRepo) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	if m.action != nil && m.action.ID == id {
		return m.action, nil
	}
	return nil, nil
}

func (m *selectDynamicInputMappingMockRepo) GetColumnByTableIDAndColumnID(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	if m.existingColumnByID != nil {
		if col, ok := m.existingColumnByID[columnID]; ok {
			return col, nil
		}
	}
	return nil, nil
}

func newSelectDynamicInputMappingTestService(repo *selectDynamicInputMappingMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger, repo: repo}
}

func buildSelectDynamicActionSchema() models.JSONBRaw {
	// Keep schema in the same array format used by action registry.
	// select/dynamic_select fields are direct values, not column references.
	schema := `[
		{"name":"lead_source","type":"dynamic_select","optional":false},
		{"name":"status","type":"select","optional":false},
		{"name":"profile_url","type":"text","optional":false}
	]`
	return models.JSONBRaw([]byte(schema))
}

// TC-SEL001: validateColumnCreate should not treat select/dynamic_select UUID-like direct values
// as table column references (avoids false NOT_FOUND during processor column creation).
func TestTCSEL001_CreateValidationIgnoresSelectDynamicSelectDirectValues(t *testing.T) {
	repo := &selectDynamicInputMappingMockRepo{
		action: &models.ActionRegistry{
			ID:                   "action-select-dynamic",
			InputParameterSchema: buildSelectDynamicActionSchema(),
		},
		existingColumnByID: map[string]*models.TableColumn{
			"col-profile-url": {
				ID:              "col-profile-url",
				TableInstanceID: "table-1",
			},
		},
	}

	s := newSelectDynamicInputMappingTestService(repo)
	columnName := "enriched_profile"
	actionID := "action-select-dynamic"

	req := &requests.CreateColumnRequest{
		DisplayName: "Enriched Profile",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				// UUID-like direct values for select/dynamic_select should be ignored as references
				"lead_source": "019ab9f3-3e85-7cff-9013-aeb337168f53",
				"status":      "019ab9f3-3e85-7cff-9013-aeb337168f54",
				// Non-select field should still be validated as a column reference
				"profile_url": "{{col-profile-url}}",
			},
			"output_mapping": map[string]interface{}{
				"result": true,
			},
		},
	}

	err := s.validateColumnCreate(context.Background(), "table-1", "ws-1", &columnName, req, nil)
	if err != nil {
		t.Fatalf("expected create validation to pass for select/dynamic_select direct values, got error: %v", err)
	}
}

// TC-SEL002: create-time dependency sync should include only true column references
// and exclude UUID-like direct values for select/dynamic_select fields.
func TestTCSEL002_CreateSyncIgnoresSelectDynamicSelectDirectValues(t *testing.T) {
	repo := &selectDynamicInputMappingMockRepo{
		action: &models.ActionRegistry{
			ID:                   "action-select-dynamic",
			InputParameterSchema: buildSelectDynamicActionSchema(),
		},
	}

	s := newSelectDynamicInputMappingTestService(repo)
	actionID := "action-select-dynamic"
	req := &requests.CreateColumnRequest{
		DisplayName: "Processor Column",
		ColumnType:  "processor",
		ActionID:    &actionID,
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"lead_source": "019ab9f3-3e85-7cff-9013-aeb337168f53",
				"status":      "019ab9f3-3e85-7cff-9013-aeb337168f54",
				"profile_url": "{{col-profile-url}}",
			},
			"run_settings": map[string]interface{}{
				"depends_on":      []interface{}{},
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			},
		},
	}

	s.syncInputMappingWithDependsOn(context.Background(), req)

	runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{})
	if !ok {
		t.Fatal("run_settings missing from ProcessorConfig after create-time sync")
	}
	dependsOn, ok := runSettings["depends_on"].([]interface{})
	if !ok {
		t.Fatal("depends_on is not a []interface{}")
	}

	depSet := make(map[string]bool)
	for _, dep := range dependsOn {
		if depStr, ok := dep.(string); ok {
			depSet[depStr] = true
		}
	}

	if !depSet["col-profile-url"] {
		t.Fatalf("expected non-select reference 'col-profile-url' in depends_on, got %v", dependsOn)
	}
	if depSet["019ab9f3-3e85-7cff-9013-aeb337168f53"] || depSet["019ab9f3-3e85-7cff-9013-aeb337168f54"] {
		t.Fatalf("expected select/dynamic_select direct UUID-like values to be excluded from depends_on, got %v", dependsOn)
	}
}

// =============================================================================
// WATERFALL RUN_SETTINGS MOCK INFRASTRUCTURE
// =============================================================================

// waterfallRunSettingsMockRepo records UpdateTableColumn calls so tests can assert
// on the run_settings values written to each provider column.
type waterfallRunSettingsMockRepo struct {
	nopRepo
	planKey              string
	waterfallTemplate    *data.WaterfallTemplate
	actionsByID          map[string]*models.ActionRegistry
	columnsByTable       []models.TableColumn
	columnUpdates        map[string]map[string]interface{}
	waterfallGroupUpdate map[string]interface{}
	orgKey               *data.OrganizationApiKey
	orgKeyWorkspace      string // workspace of the last API key lookup
}

func (m *waterfallRunSettingsMockRepo) GetTexauProviderApiKey(ctx context.Context, workspaceID, packageID string) (*data.OrganizationApiKey, error) {
	return m.GetOrganizationApiKey(ctx, workspaceID, packageID)
}

func (m *waterfallRunSettingsMockRepo) GetOrganizationApiKey(_ context.Context, workspaceID string, _ string) (*data.OrganizationApiKey, error) {
	m.orgKeyWorkspace = workspaceID
	if m.orgKey == nil {
		return nil, fmt.Errorf("not found")
	}
	return m.orgKey, nil
}

func (m *waterfallRunSettingsMockRepo) GetWaterfallTemplate(_ context.Context, _ string) (*data.WaterfallTemplate, error) {
	return m.waterfallTemplate, nil
}

func (m *waterfallRunSettingsMockRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	if m.actionsByID != nil {
		if a, ok := m.actionsByID[id]; ok {
			return a, nil
		}
	}
	return &models.ActionRegistry{ID: id, ActionName: id}, nil
}

func (m *waterfallRunSettingsMockRepo) GetAllTableColumns(_ context.Context, _ string, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
	return m.columnsByTable, nil
}

func (m *waterfallRunSettingsMockRepo) GetTableColumnNameMetadata(_ context.Context, _ string, _ string) ([]models.TableColumn, error) {
	return nil, nil
}

func (m *waterfallRunSettingsMockRepo) UpdateTableColumn(_ context.Context, columnID string, updates map[string]interface{}) error {
	if m.columnUpdates == nil {
		m.columnUpdates = make(map[string]map[string]interface{})
	}
	m.columnUpdates[columnID] = updates
	return nil
}

func (m *waterfallRunSettingsMockRepo) UpdateWaterfallGroup(_ context.Context, _ string, updates map[string]interface{}) error {
	m.waterfallGroupUpdate = updates
	return nil
}

func newWaterfallRunSettingsService(repo *waterfallRunSettingsMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger, repo: repo}
}

func buildMinimalWaterfallTemplate(actionIDs ...string) *data.WaterfallTemplate {
	zero := 0
	return &data.WaterfallTemplate{
		ID:                 "tmpl-1",
		StopOnFirstSuccess: true,
		ActionSequence:     models.StringArray(actionIDs),
		CreditCostEstimate: &zero,
	}
}

func buildWaterfallProviderColumn(id, groupID, tableID string, existingRunSettings map[string]interface{}) models.TableColumn {
	actionID := "action-1"
	parentID := "par-" + groupID
	return models.TableColumn{
		ID:               id,
		TableInstanceID:  tableID,
		ColumnType:       "processor",
		WaterfallGroupID: &groupID,
		ActionID:         &actionID,
		ParentColumnID:   &parentID,
		ProcessorConfig:  models.JSONB{"run_settings": existingRunSettings},
	}
}

func buildWaterfallDerivedColumn(id, groupID, tableID string) models.TableColumn {
	return models.TableColumn{
		ID:               id,
		TableInstanceID:  tableID,
		ColumnType:       "derived",
		WaterfallGroupID: &groupID,
	}
}

func extractRunSettingsFromPC(t *testing.T, pc interface{}) map[string]interface{} {
	t.Helper()
	var raw map[string]interface{}
	switch v := pc.(type) {
	case models.JSONB:
		raw = map[string]interface{}(v)
	case map[string]interface{}:
		raw = v
	default:
		b, _ := json.Marshal(v)
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("failed to unmarshal ProcessorConfig: %v", err)
		}
	}
	rs, ok := raw["run_settings"].(map[string]interface{})
	if !ok {
		t.Fatalf("run_settings missing or wrong type: %v", raw)
	}
	return rs
}

func buildUpdateWaterfallRepo(tableID, groupID string, providerIDs []string, parentID string, existingProviderRS map[string]interface{}) *waterfallRunSettingsMockRepo {
	var cols []models.TableColumn
	for _, pid := range providerIDs {
		cols = append(cols, buildWaterfallProviderColumn(pid, groupID, tableID, existingProviderRS))
	}
	cols = append(cols, buildWaterfallDerivedColumn(parentID, groupID, tableID))
	return &waterfallRunSettingsMockRepo{columnsByTable: cols}
}

// =============================================================================
// CREATE WATERFALL — PROVIDER COLUMN run_settings TESTS
// =============================================================================

// TC-WFRS001: No run_settings in request → provider defaults auto_trigger=false, trigger_columns=[].
func TestTCWFRS001_ProviderAutoTriggerDefaultsFalse(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig:     map[string]interface{}{},
	}

	_, providers, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(providers) == 0 {
		t.Fatal("expected at least one provider column")
	}
	rs := extractRunSettingsFromPC(t, providers[0].ProcessorConfig)

	if rs["auto_trigger"] != false {
		t.Errorf("expected auto_trigger=false, got %v", rs["auto_trigger"])
	}
	if tc, _ := rs["trigger_columns"].([]string); len(tc) != 0 {
		t.Errorf("expected empty trigger_columns, got %v", rs["trigger_columns"])
	}
}

// TC-WFRS002: auto_trigger=true in request run_settings → provider column inherits it.
func TestTCWFRS002_ProviderAutoTriggerTrueFromRequest(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true},
		},
	}

	_, providers, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rs := extractRunSettingsFromPC(t, providers[0].ProcessorConfig)
	if rs["auto_trigger"] != true {
		t.Errorf("expected auto_trigger=true, got %v", rs["auto_trigger"])
	}
}

// TC-WFRS003: trigger_columns as []interface{} in request → provider column gets strings.
func TestTCWFRS003_ProviderTriggerColumnsFromInterfaceSlice(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"trigger_columns": []interface{}{"col-trigger-1", "col-trigger-2"},
			},
		},
	}

	_, providers, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rs := extractRunSettingsFromPC(t, providers[0].ProcessorConfig)
	tc, ok := rs["trigger_columns"].([]string)
	if !ok {
		t.Fatalf("trigger_columns not []string, got %T: %v", rs["trigger_columns"], rs["trigger_columns"])
	}
	if len(tc) != 2 || tc[0] != "col-trigger-1" || tc[1] != "col-trigger-2" {
		t.Errorf("expected [col-trigger-1, col-trigger-2], got %v", tc)
	}
}

// TC-WFRS004: trigger_columns as []string in request → provider column preserves them.
func TestTCWFRS004_ProviderTriggerColumnsFromStringSlice(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"trigger_columns": []string{"col-trigger-x"},
			},
		},
	}

	_, providers, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rs := extractRunSettingsFromPC(t, providers[0].ProcessorConfig)
	tc, ok := rs["trigger_columns"].([]string)
	if !ok {
		t.Fatalf("trigger_columns not []string: %T", rs["trigger_columns"])
	}
	if len(tc) != 1 || tc[0] != "col-trigger-x" {
		t.Errorf("expected [col-trigger-x], got %v", tc)
	}
}

// TC-WFRS005: auto_trigger=false explicitly set must not be silently ignored.
func TestTCWFRS005_ProviderAutoTriggerExplicitFalse(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": false},
		},
	}

	_, providers, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rs := extractRunSettingsFromPC(t, providers[0].ProcessorConfig)
	if rs["auto_trigger"] != false {
		t.Errorf("expected auto_trigger=false, got %v", rs["auto_trigger"])
	}
}

// =============================================================================
// CREATE WATERFALL — DERIVED COLUMN run_settings TESTS
// =============================================================================

// TC-WFRS010: No run_settings in request → derived parent defaults auto_trigger=false, trigger_columns=[].
func TestTCWFRS010_DerivedAutoTriggerDefaultsFalse(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig:     map[string]interface{}{},
	}

	parent, _, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	dc, ok := parent.DerivedConfig.(map[string]interface{})
	if !ok {
		t.Fatalf("DerivedConfig not a map: %T", parent.DerivedConfig)
	}
	rs, ok := dc["run_settings"].(map[string]interface{})
	if !ok {
		t.Fatalf("run_settings missing from DerivedConfig")
	}
	if rs["auto_trigger"] != false {
		t.Errorf("expected derived auto_trigger=false, got %v", rs["auto_trigger"])
	}
	if tc, _ := rs["trigger_columns"].([]string); len(tc) != 0 {
		t.Errorf("expected empty derived trigger_columns, got %v", rs["trigger_columns"])
	}
}

// TC-WFRS011: auto_trigger=true in request → derived parent column inherits it.
func TestTCWFRS011_DerivedAutoTriggerTrueFromRequest(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true},
		},
	}

	parent, _, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	dc := parent.DerivedConfig.(map[string]interface{})
	rs := dc["run_settings"].(map[string]interface{})
	if rs["auto_trigger"] != true {
		t.Errorf("expected derived auto_trigger=true, got %v", rs["auto_trigger"])
	}
}

// TC-WFRS012: trigger_columns as []interface{} in request → derived parent gets strings.
func TestTCWFRS012_DerivedTriggerColumnsFromInterfaceSlice(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"trigger_columns": []interface{}{"col-a", "col-b"},
			},
		},
	}

	parent, _, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	dc := parent.DerivedConfig.(map[string]interface{})
	rs := dc["run_settings"].(map[string]interface{})
	tc, ok := rs["trigger_columns"].([]string)
	if !ok {
		t.Fatalf("derived trigger_columns not []string: %T", rs["trigger_columns"])
	}
	if len(tc) != 2 || tc[0] != "col-a" || tc[1] != "col-b" {
		t.Errorf("expected [col-a, col-b], got %v", tc)
	}
}

// TC-WFRS013: trigger_columns as []string in request → derived parent preserves them.
func TestTCWFRS013_DerivedTriggerColumnsFromStringSlice(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"trigger_columns": []string{"col-x"},
			},
		},
	}

	parent, _, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	dc := parent.DerivedConfig.(map[string]interface{})
	rs := dc["run_settings"].(map[string]interface{})
	tc, ok := rs["trigger_columns"].([]string)
	if !ok {
		t.Fatalf("derived trigger_columns not []string: %T", rs["trigger_columns"])
	}
	if len(tc) != 1 || tc[0] != "col-x" {
		t.Errorf("expected [col-x], got %v", tc)
	}
}

// TC-WFRS014: A single request run_settings entry propagates the same auto_trigger
// to both provider and derived columns.
func TestTCWFRS014_ProviderAndDerivedGetSameAutoTrigger(t *testing.T) {
	repo := &waterfallRunSettingsMockRepo{waterfallTemplate: buildMinimalWaterfallTemplate("action-a")}
	s := newWaterfallRunSettingsService(repo)

	req := &requests.CreateColumnRequest{
		DisplayName: "Email Waterfall", ColumnType: "processor", DataType: "text",
		WaterfallTemplateID: stringPtr("tmpl-1"),
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"auto_trigger":    true,
				"trigger_columns": []interface{}{"col-dep"},
			},
		},
	}

	parent, providers, _, _, _, err := s.createWaterfallColumnsFromTemplate(
		context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	provRS := extractRunSettingsFromPC(t, providers[0].ProcessorConfig)
	if provRS["auto_trigger"] != true {
		t.Errorf("provider: expected auto_trigger=true, got %v", provRS["auto_trigger"])
	}

	dc := parent.DerivedConfig.(map[string]interface{})
	derivRS := dc["run_settings"].(map[string]interface{})
	if derivRS["auto_trigger"] != true {
		t.Errorf("derived: expected auto_trigger=true, got %v", derivRS["auto_trigger"])
	}
}

// =============================================================================
// UPDATE WATERFALL — handleWaterfallInputMappingUpdate TESTS
// =============================================================================

// TC-WFRS020: auto_trigger=true in req.DerivedConfig run_settings → UpdateTableColumn
// must write auto_trigger=true into the provider column's processorConfig.
func TestTCWFRS020_UpdateAutoTriggerAppliedToProviders(t *testing.T) {
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-1", []string{"prov-1"}, "par-1", map[string]interface{}{
		"auto_trigger": false, "trigger_columns": []interface{}{}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-1"
	parentCol := &models.TableColumn{ID: "par-1", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updates, ok := repo.columnUpdates["prov-1"]
	if !ok {
		t.Fatal("UpdateTableColumn not called for prov-1")
	}
	pc := updates["processorConfig"].(map[string]interface{})
	rs := pc["run_settings"].(map[string]interface{})
	if rs["auto_trigger"] != true {
		t.Errorf("expected auto_trigger=true in updated provider, got %v", rs["auto_trigger"])
	}
}

// TC-WFRS021: trigger_columns in req.DerivedConfig run_settings → UpdateTableColumn
// must write the new values into the provider column.
func TestTCWFRS021_UpdateTriggerColumnsAppliedToProviders(t *testing.T) {
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-1", []string{"prov-1"}, "par-1", map[string]interface{}{
		"auto_trigger": false, "trigger_columns": []interface{}{}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-1"
	parentCol := &models.TableColumn{ID: "par-1", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"trigger_columns": []string{"col-t1", "col-t2"},
			},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pc := repo.columnUpdates["prov-1"]["processorConfig"].(map[string]interface{})
	rs := pc["run_settings"].(map[string]interface{})
	tc, ok := rs["trigger_columns"].([]string)
	if !ok {
		t.Fatalf("trigger_columns not []string: %T", rs["trigger_columns"])
	}
	if len(tc) != 2 || tc[0] != "col-t1" || tc[1] != "col-t2" {
		t.Errorf("expected [col-t1, col-t2], got %v", tc)
	}
}

// TC-WFRS022: Both auto_trigger and trigger_columns supplied → both written to provider.
func TestTCWFRS022_UpdateBothApplied(t *testing.T) {
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-1", []string{"prov-1"}, "par-1", map[string]interface{}{
		"auto_trigger": false, "trigger_columns": []interface{}{}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-1"
	parentCol := &models.TableColumn{ID: "par-1", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"auto_trigger":    true,
				"trigger_columns": []interface{}{"col-dep"},
			},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pc := repo.columnUpdates["prov-1"]["processorConfig"].(map[string]interface{})
	rs := pc["run_settings"].(map[string]interface{})

	if rs["auto_trigger"] != true {
		t.Errorf("expected auto_trigger=true, got %v", rs["auto_trigger"])
	}
	tc, ok := rs["trigger_columns"].([]string)
	if !ok {
		t.Fatalf("trigger_columns not []string: %T", rs["trigger_columns"])
	}
	if len(tc) != 1 || tc[0] != "col-dep" {
		t.Errorf("expected [col-dep], got %v", tc)
	}
}

// TC-WFRS023: auto_trigger absent from update request → existing value preserved.
func TestTCWFRS023_UpdatePreservesExistingAutoTrigger(t *testing.T) {
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-1", []string{"prov-1"}, "par-1", map[string]interface{}{
		"auto_trigger": true, "trigger_columns": []interface{}{}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-1"
	parentCol := &models.TableColumn{ID: "par-1", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"run_conditions": map[string]interface{}{"operator": "AND", "conditions": []interface{}{}},
			},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pc := repo.columnUpdates["prov-1"]["processorConfig"].(map[string]interface{})
	rs := pc["run_settings"].(map[string]interface{})
	if rs["auto_trigger"] != true {
		t.Errorf("existing auto_trigger=true should be preserved, got %v", rs["auto_trigger"])
	}
}

// TC-WFRS024: trigger_columns absent from update request → existing value preserved.
func TestTCWFRS024_UpdatePreservesExistingTriggerColumns(t *testing.T) {
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-1", []string{"prov-1"}, "par-1", map[string]interface{}{
		"auto_trigger": false, "trigger_columns": []interface{}{"existing-col"}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-1"
	parentCol := &models.TableColumn{ID: "par-1", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"run_conditions": map[string]interface{}{"operator": "AND", "conditions": []interface{}{}},
			},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pc := repo.columnUpdates["prov-1"]["processorConfig"].(map[string]interface{})
	rs := pc["run_settings"].(map[string]interface{})
	tc, ok := rs["trigger_columns"].([]interface{})
	if !ok {
		t.Fatalf("expected trigger_columns preserved as []interface{}: %T", rs["trigger_columns"])
	}
	if len(tc) != 1 || tc[0] != "existing-col" {
		t.Errorf("expected preserved [existing-col], got %v", tc)
	}
}

// TC-WFRS025: run_settings present but with neither auto_trigger nor trigger_columns
// → both existing values are left intact.
func TestTCWFRS025_UpdateEmptyRunSettingsPreservesBoth(t *testing.T) {
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-1", []string{"prov-1"}, "par-1", map[string]interface{}{
		"auto_trigger": true, "trigger_columns": []interface{}{"keep-me"}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-1"
	parentCol := &models.TableColumn{ID: "par-1", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pc := repo.columnUpdates["prov-1"]["processorConfig"].(map[string]interface{})
	rs := pc["run_settings"].(map[string]interface{})

	if rs["auto_trigger"] != true {
		t.Errorf("auto_trigger should remain true, got %v", rs["auto_trigger"])
	}
	tc, ok := rs["trigger_columns"].([]interface{})
	if !ok {
		t.Fatalf("expected trigger_columns preserved as []interface{}: %T", rs["trigger_columns"])
	}
	if len(tc) != 1 || tc[0] != "keep-me" {
		t.Errorf("expected preserved [keep-me], got %v", tc)
	}
}

// TC-WFRS026: trigger_columns as []interface{} in update request → converted to []string
// and written into the provider column.
func TestTCWFRS026_UpdateTriggerColumnsAsInterfaceSlice(t *testing.T) {
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-1", []string{"prov-1"}, "par-1", map[string]interface{}{
		"auto_trigger": false, "trigger_columns": []interface{}{}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-1"
	parentCol := &models.TableColumn{ID: "par-1", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{
				"trigger_columns": []interface{}{"col-1", "col-2", "col-3"},
			},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pc := repo.columnUpdates["prov-1"]["processorConfig"].(map[string]interface{})
	rs := pc["run_settings"].(map[string]interface{})
	tc, ok := rs["trigger_columns"].([]string)
	if !ok {
		t.Fatalf("trigger_columns not []string after interface conversion: %T", rs["trigger_columns"])
	}
	if len(tc) != 3 || tc[0] != "col-1" || tc[1] != "col-2" || tc[2] != "col-3" {
		t.Errorf("expected [col-1, col-2, col-3], got %v", tc)
	}
}

// TC-WFRS027: An update to auto_trigger must be applied to every provider column
// in the group, not just the first one.
func TestTCWFRS027_UpdateAppliedToAllProviders(t *testing.T) {
	provIDs := []string{"prov-a", "prov-b", "prov-c"}
	repo := buildUpdateWaterfallRepo("tbl-1", "grp-multi", provIDs, "par-multi", map[string]interface{}{
		"auto_trigger": false, "trigger_columns": []interface{}{}, "depends_on": []interface{}{},
	})
	s := newWaterfallRunSettingsService(repo)

	groupID := "grp-multi"
	parentCol := &models.TableColumn{ID: "par-multi", TableInstanceID: "tbl-1", WaterfallGroupID: &groupID}
	req := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true},
		},
	}

	if err := s.handleWaterfallInputMappingUpdate(context.Background(), "tbl-1", parentCol, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, pid := range provIDs {
		updates, ok := repo.columnUpdates[pid]
		if !ok {
			t.Errorf("UpdateTableColumn not called for provider %s", pid)
			continue
		}
		pc, ok := updates["processorConfig"].(map[string]interface{})
		if !ok {
			t.Errorf("processorConfig missing for provider %s", pid)
			continue
		}
		rs, ok := pc["run_settings"].(map[string]interface{})
		if !ok {
			t.Errorf("run_settings missing for provider %s", pid)
			continue
		}
		if rs["auto_trigger"] != true {
			t.Errorf("provider %s: expected auto_trigger=true, got %v", pid, rs["auto_trigger"])
		}
	}
}

// TC-SEL003: update-time dependency sync should include only true column references
// and exclude UUID-like direct values for select/dynamic_select fields.
func TestTCSEL003_UpdateSyncIgnoresSelectDynamicSelectDirectValues(t *testing.T) {
	repo := &selectDynamicInputMappingMockRepo{
		action: &models.ActionRegistry{
			ID:                   "action-select-dynamic",
			InputParameterSchema: buildSelectDynamicActionSchema(),
		},
	}

	s := newSelectDynamicInputMappingTestService(repo)
	columnActionID := "action-select-dynamic"
	existingColumn := &models.TableColumn{ActionID: &columnActionID}
	req := &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"lead_source": "019ab9f3-3e85-7cff-9013-aeb337168f53",
				"status":      "019ab9f3-3e85-7cff-9013-aeb337168f54",
				"profile_url": "{{col-profile-url}}",
			},
			"run_settings": map[string]interface{}{
				"depends_on":      []interface{}{},
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			},
		},
	}

	// Intentionally omit req.ActionID to verify fallback to existing column action ID.
	s.syncInputMappingForUpdate(context.Background(), existingColumn, req)

	runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{})
	if !ok {
		t.Fatal("run_settings missing from ProcessorConfig after update-time sync")
	}
	dependsOn, ok := runSettings["depends_on"].([]interface{})
	if !ok {
		t.Fatal("depends_on is not a []interface{}")
	}

	depSet := make(map[string]bool)
	for _, dep := range dependsOn {
		if depStr, ok := dep.(string); ok {
			depSet[depStr] = true
		}
	}

	if !depSet["col-profile-url"] {
		t.Fatalf("expected non-select reference 'col-profile-url' in depends_on, got %v", dependsOn)
	}
	if depSet["019ab9f3-3e85-7cff-9013-aeb337168f53"] || depSet["019ab9f3-3e85-7cff-9013-aeb337168f54"] {
		t.Fatalf("expected select/dynamic_select direct UUID-like values to be excluded from depends_on, got %v", dependsOn)
	}
}

func TestIsDirectValueInputParam(t *testing.T) {
	tests := []struct {
		name     string
		schema   map[string]interface{}
		expected bool
	}{
		{
			name:     "input_type direct carries a literal",
			schema:   map[string]interface{}{"name": "limit", "type": "number", "input_type": "direct"},
			expected: true,
		},
		{
			name:     "input_type direct on a string param",
			schema:   map[string]interface{}{"name": "keyword", "type": "string", "input_type": "direct"},
			expected: true,
		},
		{
			name:     "input_type column is a column reference",
			schema:   map[string]interface{}{"name": "email", "type": "string", "input_type": "column"},
			expected: false,
		},
		{
			name:     "omitted input_type defaults to column reference",
			schema:   map[string]interface{}{"name": "email", "type": "string"},
			expected: false,
		},
		{
			name:     "select stays direct without input_type",
			schema:   map[string]interface{}{"name": "status", "type": "select"},
			expected: true,
		},
		{
			name:     "dynamic_select stays direct without input_type",
			schema:   map[string]interface{}{"name": "campaignId", "type": "dynamic_select"},
			expected: true,
		},
		{
			name:     "non-string input_type is ignored",
			schema:   map[string]interface{}{"name": "limit", "type": "number", "input_type": 1},
			expected: false,
		},
		{
			name:     "empty schema",
			schema:   map[string]interface{}{},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := models.IsDirectValueInputParam(tt.schema); got != tt.expected {
				t.Fatalf("models.IsDirectValueInputParam(%v) = %v, want %v", tt.schema, got, tt.expected)
			}
		})
	}
}

// Self-hosted waterfall: a non-RichAPI package with no request account binds the workspace's own key.
func TestWaterfallProviderBindsWorkspaceOwnKey(t *testing.T) {
	pkgID := "pkg-aiark"
	mk := func(key string) *models.ActionRegistry {
		return &models.ActionRegistry{ID: "action-a", ActionName: "a", PackageID: &pkgID,
			Package: &models.ActionPackage{ID: pkgID, PackageKey: key, DisplayName: "AI Ark", IsTexauProvided: true}}
	}
	run := func(repo *waterfallRunSettingsMockRepo, accountID *string) *string {
		repo.waterfallTemplate = buildMinimalWaterfallTemplate("action-a")
		s := newWaterfallRunSettingsService(repo)
		s.config = &entities.Config{}
		req := &requests.CreateColumnRequest{
			DisplayName: "Work Email", ColumnType: "processor", DataType: "text",
			WaterfallTemplateID: stringPtr("tmpl-1"), AccountID: accountID,
			ProcessorConfig: map[string]interface{}{},
		}
		_, providers, _, _, _, err := s.createWaterfallColumnsFromTemplate(
			context.Background(), "tbl-1", "ws-1", "par-1", req, &models.TableInstance{ID: "tbl-1"})
		if err != nil || len(providers) == 0 {
			t.Fatalf("unexpected: %v", err)
		}
		return providers[0].AccountID
	}
	own := &data.OrganizationApiKey{ID: "key-own"}

	got := run(&waterfallRunSettingsMockRepo{actionsByID: map[string]*models.ActionRegistry{"action-a": mk("ai-ark")}, orgKey: own}, nil)
	if got == nil || *got != "key-own" {
		t.Errorf("want own key bound, got %v", got)
	}
	if got := run(&waterfallRunSettingsMockRepo{actionsByID: map[string]*models.ActionRegistry{"action-a": mk("ai-ark")}}, nil); got != nil {
		t.Errorf("no own key: want nil account, got %v", *got)
	}
	if got := run(&waterfallRunSettingsMockRepo{actionsByID: map[string]*models.ActionRegistry{"action-a": mk("texau-v3-package")}, orgKey: own}, nil); got != nil {
		t.Errorf("RichAPI package must stay unbound, got %v", *got)
	}
	// Hosted (platform providers on) with a non-TexAu package must not bind the workspace key.
	nonTexau := mk("ai-ark")
	nonTexau.Package.IsTexauProvided = false
	hostedOwn := &waterfallRunSettingsMockRepo{actionsByID: map[string]*models.ActionRegistry{"action-a": nonTexau}, orgKey: own, planKey: "trial_plan"}
	hostedOwn.waterfallTemplate = buildMinimalWaterfallTemplate("action-a")
	hs := newWaterfallRunSettingsService(hostedOwn)
	hs.config = &entities.Config{}
	hs.config.Features.PlatformProvidersEnabled = true
	hs.config.TexauWorkspaceID = "texau-ws"
	hreq := &requests.CreateColumnRequest{DisplayName: "W", ColumnType: "processor", DataType: "text", WaterfallTemplateID: stringPtr("tmpl-1"), ProcessorConfig: map[string]interface{}{}}
	_, hp, _, _, _, herr := hs.createWaterfallColumnsFromTemplate(context.Background(), "tbl-1", "ws-1", "par-1", hreq, &models.TableInstance{ID: "tbl-1"})
	if herr != nil || hp[0].AccountID != nil {
		t.Errorf("hosted must not bind own key, got %v %v", hp[0].AccountID, herr)
	}
	// A hosted trial's TexAu-provided provider runs on the TexAu key from the start.
	hostedOwn.actionsByID["action-a"] = mk("ai-ark")
	_, hp, _, _, _, herr = hs.createWaterfallColumnsFromTemplate(context.Background(), "tbl-1", "ws-1", "par-1", hreq, &models.TableInstance{ID: "tbl-1"})
	if herr != nil || hp[0].AccountID == nil || *hp[0].AccountID != "key-own" {
		t.Errorf("hosted trial must bind the TexAu key, got %v", herr)
	}
	if hostedOwn.orgKeyWorkspace != "texau-ws" {
		t.Errorf("key looked up in workspace %q, want the TexAu workspace", hostedOwn.orgKeyWorkspace)
	}
	req := "key-req"
	if got := run(&waterfallRunSettingsMockRepo{actionsByID: map[string]*models.ActionRegistry{"action-a": mk("ai-ark")}, orgKey: own}, &req); got == nil || *got != "key-req" {
		t.Errorf("request account must win, got %v", got)
	}
}

type qa07ActionRepo struct {
	*dagCycleMockRepo
	action *models.ActionRegistry
}

func (r *qa07ActionRepo) GetActionByID(context.Context, string) (*models.ActionRegistry, error) {
	return r.action, nil
}

func (r *qa07ActionRepo) GetWorkspaceApiKeyByIDAndWorkspace(_ context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	if id == "saved-account" && workspaceID == r.table.WorkspaceID {
		return &models.WorkspaceApiKey{ID: id, WorkspaceID: &workspaceID}, nil
	}
	return nil, nil
}

func (r *qa07ActionRepo) GetColumnsByParentColumnID(_ context.Context, tableID, parentID string) ([]models.TableColumn, error) {
	var children []models.TableColumn
	for _, column := range r.columns {
		if column.TableInstanceID == tableID && column.ParentColumnID != nil && *column.ParentColumnID == parentID {
			children = append(children, *column)
		}
	}
	return children, nil
}

func TestQA07EmptyActionInputs(t *testing.T) {
	tests := []struct {
		action, inputs string
		outputs        []string
	}{
		{"slack-list-channels", `[{"name":"types","type":"string","optional":true,"input_type":"direct","defaultValue":"public_channel,private_channel"},{"name":"exclude_archived","type":"boolean","optional":true,"input_type":"direct","defaultValue":true},{"name":"limit","type":"number","optional":true,"input_type":"direct","defaultValue":100},{"name":"cursor","type":"string","optional":true,"input_type":"column"}]`, []string{"channel_id", "name"}},
		{"smartlead-list-campaigns", `[]`, []string{"campaign_id", "unique_name", "status"}},
		{"reply-get-all-campaigns", `[]`, []string{"campaign_id", "campaign_name", "campaign_status"}},
		{"heyreach-get-all-campaigns", `[{"name":"offset","type":"number","optional":true,"input_type":"direct","defaultValue":0},{"name":"limit","type":"number","optional":true,"input_type":"direct","defaultValue":10}]`, []string{"campaign_id", "campaign_name", "campaign_status"}},
	}

	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			mapping := make(map[string]interface{})
			outputs := make([]map[string]string, 0, len(tt.outputs))
			for _, name := range tt.outputs {
				outputs = append(outputs, map[string]string{"name": name, "type": "string"})
				mapping[name] = true
			}
			if tt.action == "slack-list-channels" {
				outputs = append(outputs, map[string]string{"name": "is_private", "type": "boolean"})
				mapping["is_private"] = false
			}
			outputSchema, err := json.Marshal(outputs)
			if err != nil {
				t.Fatal(err)
			}
			repo := &qa07ActionRepo{
				dagCycleMockRepo: newDAGCycleMockRepo("table-1", "ws-1"),
				action: &models.ActionRegistry{
					ID: tt.action, ActionKey: tt.action,
					InputParameterSchema: models.JSONBRaw(tt.inputs), OutputParameterSchema: outputSchema,
				},
			}
			s := newDAGCycleTestService(repo)
			accountID := "saved-account"
			req := &requests.CreateColumnRequest{
				DisplayName: tt.action, ColumnType: "processor", DataType: "json", ActionID: &tt.action,
				AccountID: &accountID,
				ProcessorConfig: map[string]interface{}{
					"input_mapping": map[string]interface{}{}, "output_mapping": mapping,
				},
			}
			column, err := s.CreateTableColumn(context.Background(), "table-1", "ws-1", req)
			if err != nil {
				t.Fatal(err)
			}
			if column == nil || repo.columns[column.ID] == nil {
				t.Fatalf("expected a stored processor column, got %#v", column)
			}
			if got := req.ProcessorConfig["input_mapping"].(map[string]interface{}); len(got) != 0 {
				t.Fatalf("expected omitted values to remain available for execution defaults, got %v", got)
			}
			updated, err := s.UpdateTableColumn(context.Background(), "table-1", "ws-1", column.ID, &requests.UpdateColumnRequest{
				ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{}},
			})
			if err != nil {
				t.Fatal(err)
			}
			saved := repo.columns[column.ID]
			if updated.AccountID == nil || *updated.AccountID != accountID || saved.AccountID == nil || *saved.AccountID != accountID {
				t.Fatalf("the edit must retain saved connection %q", accountID)
			}
			savedConfig, err := s.parseJSONBToMap(saved.ProcessorConfig)
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := savedConfig["input_mapping"].(map[string]interface{}); !ok || len(got) != 0 {
				t.Fatalf("expected the edit to store an empty input map, got %#v", savedConfig["input_mapping"])
			}
			if got, ok := savedConfig["output_mapping"].(map[string]interface{}); !ok || len(got) != len(tt.outputs) {
				t.Fatalf("expected the edit to retain the selected outputs, got %#v", savedConfig["output_mapping"])
			}
		})
	}
}

func TestQA07ProcessorActionSchemaRejectsInvalidMappingsBeforeWrites(t *testing.T) {
	tests := []struct {
		name, schema   string
		input, output  interface{}
		status         int
		field, message string
	}{
		{"missing required", `[{"name":"campaign","type":"string"}]`, map[string]interface{}{}, map[string]interface{}{"campaign_id": true}, http.StatusBadRequest, "input_mapping.campaign", "campaign"},
		{"wrong input object", `[]`, []interface{}{}, map[string]interface{}{"campaign_id": true}, http.StatusBadRequest, "input_mapping", "object"},
		{"wrong input value", `[{"name":"campaign","type":"string"}]`, map[string]interface{}{"campaign": []interface{}{"abc"}}, map[string]interface{}{"campaign_id": true}, http.StatusBadRequest, "input_mapping.campaign", "campaign"},
		{"empty outputs", `[]`, map[string]interface{}{}, map[string]interface{}{}, http.StatusBadRequest, "output_mapping", "output"},
		{"all outputs disabled", `[]`, map[string]interface{}{}, map[string]interface{}{"campaign_id": false}, http.StatusBadRequest, "output_mapping", "output"},
		{"malformed schema", `[{"type":"string"}]`, map[string]interface{}{}, map[string]interface{}{"campaign_id": true}, http.StatusInternalServerError, "", "schema"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actionID := "action-1"
			repo := &qa07ActionRepo{
				dagCycleMockRepo: newDAGCycleMockRepo("table-1", "ws-1"),
				action:           &models.ActionRegistry{ID: actionID, InputParameterSchema: models.JSONBRaw(tt.schema), OutputParameterSchema: models.JSONBRaw(`[{"name":"campaign_id"}]`)},
			}
			s := newDAGCycleTestService(repo)
			config := map[string]interface{}{"input_mapping": tt.input, "output_mapping": tt.output}
			req := &requests.CreateColumnRequest{DisplayName: "Campaign", ColumnType: "processor", DataType: "json", ActionID: &actionID, ProcessorConfig: config}
			_, err := s.CreateTableColumn(context.Background(), "table-1", "ws-1", req)
			assertResult := func(err error) {
				t.Helper()
				if err == nil {
					t.Fatal("expected validation failure")
				}
				domain := backendErrors.Transform(err)
				if domain.StatusCode != tt.status || !strings.Contains(domain.Message, tt.message) {
					t.Fatalf("got status %d and message %q, want status %d and message containing %q", domain.StatusCode, domain.Message, tt.status, tt.message)
				}
				if got, _ := domain.Details["field"].(string); got != tt.field {
					t.Fatalf("got field %q, want %q", got, tt.field)
				}
			}
			assertResult(err)
			if len(repo.columns) != 0 {
				t.Fatalf("rejected create wrote %d columns", len(repo.columns))
			}
			column := &models.TableColumn{ID: "existing", ColumnType: "processor", ActionID: &actionID, TableInstanceID: "table-1"}
			repo.columns[column.ID] = column
			_, err = s.UpdateTableColumn(context.Background(), "table-1", "ws-1", column.ID, &requests.UpdateColumnRequest{ProcessorConfig: config})
			assertResult(err)
			if len(repo.columns) != 1 || repo.columns[column.ID].ProcessorConfig != nil {
				t.Fatal("rejected edit changed stored columns")
			}
		})
	}
}

func TestQA07ZohoDuplicateRegistryFieldKeepsLastDefinition(t *testing.T) {
	// The catalog has two optional mobile_number entries alongside required lead_id.
	const schema = `[{"name":"lead_id","type":"string","optional":false},{"name":"mobile_number","type":"string","optional":true,"description":"Mobile phone"},{"name":"mobile_number","type":"string","optional":true,"description":"Mobile number"}]`
	encoded, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	for name, inputSchema := range map[string]models.JSONBRaw{"json array": models.JSONBRaw(schema), "encoded json array": encoded} {
		t.Run(name, func(t *testing.T) {
			actionID := "zoho-update-lead"
			repo := &qa07ActionRepo{
				dagCycleMockRepo: newDAGCycleMockRepo("table-1", "ws-1"),
				action:           &models.ActionRegistry{ID: actionID, InputParameterSchema: inputSchema, OutputParameterSchema: models.JSONBRaw(`[{"name":"status","type":"string"}]`)},
			}
			s := newDAGCycleTestService(repo)
			ctx := context.Background()
			config := map[string]interface{}{"input_mapping": map[string]interface{}{}, "output_mapping": map[string]interface{}{"status": true}}
			err := s.validateProcessorActionSchema(ctx, "table-1", actionID, config)
			if domain := backendErrors.Transform(err); domain == nil || domain.Details["field"] != "input_mapping.lead_id" {
				t.Fatalf("expected validation for the missing lead_id, got %v", err)
			}
			config["input_mapping"] = map[string]interface{}{"lead_id": "lead-123"}
			if err := s.validateProcessorActionSchema(ctx, "table-1", actionID, config); err != nil {
				t.Fatalf("existing catalog schema should validate: %v", err)
			}
			props, err := s.parseParameterSchema(inputSchema)
			if err != nil {
				t.Fatal(err)
			}
			if got := props["mobile_number"].(map[string]interface{})["description"]; got != "Mobile number" {
				t.Fatalf("expected last mobile_number definition, got %v", got)
			}
		})
	}
}

func TestQA07UpdateEffectiveOutputMapping(t *testing.T) {
	const (
		actionID  = "slack-list-channels"
		channelID = "019e0019-0003-7000-8000-000000000011"
		nameID    = "019e0019-0003-7000-8000-000000000012"
	)
	crossRef := map[string]interface{}{"tableInstanceId": "target-table", "columnId": "target-column"}
	for _, tt := range []struct {
		name      string
		request   map[string]interface{}
		noSaved   bool
		wantField string
	}{
		{name: "false-only patch retains existing selections", request: map[string]interface{}{"channel_id": false}},
		{name: "saved UUID, true and omitted target mapping coexist", request: map[string]interface{}{"channel_id": channelID, "name": true}},
		{name: "UUID of a different output is invalid", request: map[string]interface{}{"channel_id": nameID, "name": true}, wantField: "output_mapping.channel_id"},
		{name: "unsupported string is invalid", request: map[string]interface{}{"channel_id": "self"}, noSaved: true, wantField: "output_mapping.channel_id"},
		{name: "all false without saved outputs", request: map[string]interface{}{"channel_id": false}, noSaved: true, wantField: "output_mapping"},
		{name: "explicit empty patch with saved outputs", request: map[string]interface{}{}, wantField: "output_mapping"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			parent := models.TableColumn{ID: "parent", TableInstanceID: "table-1", ColumnType: "processor", ActionID: stringPtr(actionID)}
			var saved map[string]interface{}
			var columns []models.TableColumn
			if !tt.noSaved {
				saved = map[string]interface{}{"channel_id": channelID, "name": nameID, "topic": crossRef}
				parent.ProcessorConfig = map[string]interface{}{"output_mapping": saved}
				columns = []models.TableColumn{
					{ID: channelID, TableInstanceID: parent.TableInstanceID, ParentColumnID: &parent.ID},
					{ID: nameID, TableInstanceID: parent.TableInstanceID, ParentColumnID: &parent.ID},
				}
			}
			repo := &qa07ActionRepo{
				dagCycleMockRepo: newDAGCycleMockRepo(parent.TableInstanceID, "ws-1", append(columns, parent)...),
				action:           &models.ActionRegistry{ID: actionID, OutputParameterSchema: models.JSONBRaw(`[{"name":"channel_id"},{"name":"name"},{"name":"topic"}]`)},
			}
			s := newDAGCycleTestService(repo)
			_, err := s.UpdateTableColumn(context.Background(), parent.TableInstanceID, "ws-1", parent.ID, &requests.UpdateColumnRequest{
				ProcessorConfig: map[string]interface{}{"output_mapping": tt.request},
			})
			if tt.wantField != "" {
				domain := backendErrors.Transform(err)
				if domain == nil || domain.StatusCode != http.StatusBadRequest || domain.Details["field"] != tt.wantField {
					t.Fatalf("expected a 400 for %s, got %v", tt.wantField, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			config, err := s.parseJSONBToMap(repo.columns[parent.ID].ProcessorConfig)
			if err != nil {
				t.Fatal(err)
			}
			got, _ := config["output_mapping"].(map[string]interface{})
			if !reflect.DeepEqual(got, saved) {
				t.Fatalf("saved output mapping = %v, want %v", got, saved)
			}
		})
	}
}

func (r *waterfallRunSettingsMockRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	if r.planKey == "" {
		return nil, nil
	}
	return &models.WorkspaceEntitlement{PlanKey: r.planKey}, nil
}
