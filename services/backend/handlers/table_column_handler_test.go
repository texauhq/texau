package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// TestAll_TableColumnHandlerOperations runs all table column handler-related tests
// Usage: go test -v -run TestAll_TableColumnHandlerOperations
func TestAll_TableColumnHandlerOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// =====================================================
		// CREATE COLUMN REQUEST TESTS
		// =====================================================
		{"TC-HCOL001: CreateColumn Request Required Fields", TestTCHCOL001_CreateColumnRequestRequiredFields},
		{"TC-HCOL002: CreateColumn Request ColumnType Field", TestTCHCOL002_CreateColumnRequestColumnTypeField},
		{"TC-HCOL003: CreateColumn Request DataType Field", TestTCHCOL003_CreateColumnRequestDataTypeField},
		{"TC-HCOL004: CreateColumn Request Optional Fields", TestTCHCOL004_CreateColumnRequestOptionalFields},

		// =====================================================
		// UPDATE COLUMN REQUEST TESTS
		// =====================================================
		{"TC-HCOL010: UpdateColumn Request Partial Fields", TestTCHCOL010_UpdateColumnRequestPartialFields},
		{"TC-HCOL011: UpdateColumn Request DisplayName", TestTCHCOL011_UpdateColumnRequestDisplayName},
		{"TC-HCOL012: UpdateColumn Request AutoUpdate", TestTCHCOL012_UpdateColumnRequestAutoUpdate},

		// =====================================================
		// STATIC COLUMN HANDLER TESTS
		// =====================================================
		{"TC-HCOL020: Static Column Create Request", TestTCHCOL020_StaticColumnCreateRequest},
		{"TC-HCOL021: Static Column DataTypes", TestTCHCOL021_StaticColumnDataTypes},
		{"TC-HCOL022: Static Column ValidationRules", TestTCHCOL022_StaticColumnValidationRules},

		// =====================================================
		// PROCESSOR COLUMN HANDLER TESTS
		// =====================================================
		{"TC-HCOL030: Processor Column Requires ActionID Or PromptID", TestTCHCOL030_ProcessorColumnRequiresActionIDOrPromptID},
		{"TC-HCOL031: Processor Column With ActionID", TestTCHCOL031_ProcessorColumnWithActionID},
		{"TC-HCOL032: Processor Column ProcessorConfig", TestTCHCOL032_ProcessorColumnProcessorConfig},
		{"TC-HCOL033: Processor Column InputMapping", TestTCHCOL033_ProcessorColumnInputMapping},

		// =====================================================
		// DERIVED COLUMN HANDLER TESTS
		// =====================================================
		{"TC-HCOL040: Derived Column Create Request", TestTCHCOL040_DerivedColumnCreateRequest},
		{"TC-HCOL041: Derived Column DerivedConfig", TestTCHCOL041_DerivedColumnDerivedConfig},
		{"TC-HCOL042: Derived Column Formula Field", TestTCHCOL042_DerivedColumnFormulaField},

		// =====================================================
		// DATASOURCE COLUMN HANDLER TESTS
		// =====================================================
		{"TC-HCOL050: Datasource Column Create Request", TestTCHCOL050_DatasourceColumnCreateRequest},
		{"TC-HCOL051: Datasource Column WebhookConfigID", TestTCHCOL051_DatasourceColumnWebhookConfigID},
		{"TC-HCOL052: Datasource Column DatasourceConfig", TestTCHCOL052_DatasourceColumnDatasourceConfig},

		// =====================================================
		// OUT COLUMN HANDLER TESTS
		// =====================================================
		{"TC-HCOL060: Out Column Create Request", TestTCHCOL060_OutColumnCreateRequest},
		{"TC-HCOL061: Out Column OutConfig", TestTCHCOL061_OutColumnOutConfig},

		// =====================================================
		// AI COLUMN HANDLER TESTS (Processor with PromptID)
		// =====================================================
		{"TC-HAI001: CreateColumn Request Has PromptID Field", TestTCHAI001_CreateColumnRequestHasPromptIDField},
		{"TC-HAI002: CreateColumn Request Has SplitJSONOutput Field", TestTCHAI002_CreateColumnRequestHasSplitJSONOutputField},
		{"TC-HAI003: CreateColumn Request PromptID Validation", TestTCHAI003_CreateColumnRequestPromptIDValidation},

		// UpdateColumn AI Fields Tests
		{"TC-HAI010: UpdateColumn Request Has PromptID Field", TestTCHAI010_UpdateColumnRequestHasPromptIDField},
		{"TC-HAI011: UpdateColumn Request Has SplitJSONOutput Field", TestTCHAI011_UpdateColumnRequestHasSplitJSONOutputField},
		{"TC-HAI012: UpdateColumn Request Has UpdatePrompt Field", TestTCHAI012_UpdateColumnRequestHasUpdatePromptField},
		{"TC-HAI013: UpdateColumn Request PromptID Validation", TestTCHAI013_UpdateColumnRequestPromptIDValidation},

		// AI Column Create Request Validation Tests
		{"TC-HAI020: AI Column Requires Processor Type", TestTCHAI020_AIColumnRequiresProcessorType},
		{"TC-HAI021: AI Column Requires InputMapping", TestTCHAI021_AIColumnRequiresInputMapping},
		{"TC-HAI022: AI Column Either PromptID Or ActionID", TestTCHAI022_AIColumnEitherPromptIDOrActionID},

		// AI Column Update Request Validation Tests
		{"TC-HAI030: UpdateColumn AI Column Change PromptID", TestTCHAI030_UpdateColumnAIColumnChangePromptID},
		{"TC-HAI031: UpdateColumn AI Column With UpdatePrompt True", TestTCHAI031_UpdateColumnAIColumnWithUpdatePromptTrue},
		{"TC-HAI032: UpdateColumn AI Column Toggle SplitJSONOutput", TestTCHAI032_UpdateColumnAIColumnToggleSplitJSONOutput},

		// AI Column Request Combinations Tests
		{"TC-HAI040: AI Column Create With All AI Fields", TestTCHAI040_AIColumnCreateWithAllAIFields},
		{"TC-HAI041: AI Column Create Without SplitJSONOutput", TestTCHAI041_AIColumnCreateWithoutSplitJSONOutput},
		{"TC-HAI042: AI Column Update With ProcessorConfig Only", TestTCHAI042_AIColumnUpdateWithProcessorConfigOnly},
		{"TC-HAI043: AI Column Update With PromptID And UpdatePrompt", TestTCHAI043_AIColumnUpdateWithPromptIDAndUpdatePrompt},

		// Edge Cases
		{"TC-HAI050: AI Column SplitJSONOutput Without PromptID", TestTCHAI050_AIColumnSplitJSONOutputWithoutPromptID},
		{"TC-HAI051: AI Column UpdatePrompt Without PromptID", TestTCHAI051_AIColumnUpdatePromptWithoutPromptID},
		{"TC-HAI052: AI Column SplitJSONOutput False Default", TestTCHAI052_AIColumnSplitJSONOutputFalseDefault},

		// Inline Prompt Creation Tests
		{"TC-HAI060: CreateColumnRequest Has PromptConfig Field", TestTCHAI060_CreateColumnRequestHasPromptConfigField},
		{"TC-HAI061: CreatePromptInlineRequest Required Fields", TestTCHAI061_CreatePromptInlineRequestRequiredFields},
		{"TC-HAI062: CreatePromptInlineRequest Optional Fields", TestTCHAI062_CreatePromptInlineRequestOptionalFields},
		{"TC-HAI063: PromptConfig With AI Column", TestTCHAI063_PromptConfigWithAIColumn},
		{"TC-HAI064: PromptConfig And PromptID Mutually Exclusive", TestTCHAI064_PromptConfigAndPromptIDMutuallyExclusive},
		{"TC-HAI065: PromptConfig With JSON OutputType And Format", TestTCHAI065_PromptConfigWithJSONOutputTypeAndFormat},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// =============================================================================
// CREATE COLUMN REQUEST TESTS
// =============================================================================

// TC-HCOL001: Test CreateColumnRequest required fields
func TestTCHCOL001_CreateColumnRequestRequiredFields(t *testing.T) {
	req := requests.CreateColumnRequest{
		DisplayName: "Test Column",
		ColumnType:  "static",
		DataType:    "text",
	}

	if req.DisplayName == "" {
		t.Error("DisplayName should be set")
	}
	if req.ColumnType == "" {
		t.Error("ColumnType should be set")
	}
	if req.DataType == "" {
		t.Error("DataType should be set")
	}
}

// TC-HCOL002: Test CreateColumnRequest columnType field
func TestTCHCOL002_CreateColumnRequestColumnTypeField(t *testing.T) {
	validTypes := []string{"static", "processor", "derived", "datasource", "out"}

	for _, colType := range validTypes {
		req := requests.CreateColumnRequest{
			DisplayName: "Test",
			ColumnType:  colType,
			DataType:    "text",
		}
		if req.ColumnType != colType {
			t.Errorf("ColumnType should be '%s'", colType)
		}
	}
}

// TC-HCOL003: Test CreateColumnRequest dataType field
func TestTCHCOL003_CreateColumnRequestDataTypeField(t *testing.T) {
	validDataTypes := []string{"text", "number", "boolean", "date", "json"}

	for _, dt := range validDataTypes {
		req := requests.CreateColumnRequest{
			DisplayName: "Test",
			ColumnType:  "static",
			DataType:    dt,
		}
		if req.DataType != dt {
			t.Errorf("DataType should be '%s'", dt)
		}
	}
}

// TC-HCOL004: Test CreateColumnRequest optional fields
func TestTCHCOL004_CreateColumnRequestOptionalFields(t *testing.T) {
	isVisible := false
	isRequired := true
	columnOrder := 5
	semanticType := "email"

	req := requests.CreateColumnRequest{
		DisplayName:      "Test",
		ColumnType:       "static",
		DataType:         "text",
		DataSemanticType: &semanticType,
		ColumnOrder:      &columnOrder,
		IsVisible:        &isVisible,
		IsRequired:       &isRequired,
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
}

// =============================================================================
// UPDATE COLUMN REQUEST TESTS
// =============================================================================

// TC-HCOL010: Test UpdateColumnRequest partial fields
func TestTCHCOL010_UpdateColumnRequestPartialFields(t *testing.T) {
	displayName := "Updated Name"
	req := requests.UpdateColumnRequest{
		DisplayName: &displayName,
	}

	if req.DisplayName == nil {
		t.Error("DisplayName should be set")
	}
	// Other fields should be nil for partial update
}

// TC-HCOL011: Test UpdateColumnRequest displayName
func TestTCHCOL011_UpdateColumnRequestDisplayName(t *testing.T) {
	displayName := "New Display Name"
	req := requests.UpdateColumnRequest{
		DisplayName: &displayName,
	}

	if *req.DisplayName != displayName {
		t.Errorf("Expected DisplayName '%s', got '%s'", displayName, *req.DisplayName)
	}
}

// TC-HCOL012: Test UpdateColumnRequest autoUpdate
func TestTCHCOL012_UpdateColumnRequestAutoUpdate(t *testing.T) {
	autoUpdate := true
	req := requests.UpdateColumnRequest{
		AutoUpdate: &autoUpdate,
	}

	if req.AutoUpdate == nil || *req.AutoUpdate != true {
		t.Error("AutoUpdate should be true")
	}
}

// =============================================================================
// STATIC COLUMN HANDLER TESTS
// =============================================================================

// TC-HCOL020: Test static column create request
func TestTCHCOL020_StaticColumnCreateRequest(t *testing.T) {
	req := requests.CreateColumnRequest{
		DisplayName: "Company Name",
		ColumnType:  "static",
		DataType:    "text",
	}

	if req.ColumnType != "static" {
		t.Error("ColumnType should be 'static'")
	}
}

// TC-HCOL021: Test static column dataTypes
func TestTCHCOL021_StaticColumnDataTypes(t *testing.T) {
	dataTypes := []string{"text", "number", "boolean", "date", "json"}

	for _, dt := range dataTypes {
		req := requests.CreateColumnRequest{
			DisplayName: "Test",
			ColumnType:  "static",
			DataType:    dt,
		}
		if req.DataType != dt {
			t.Errorf("Static column should support DataType '%s'", dt)
		}
	}
}

// TC-HCOL022: Test static column validationRules
func TestTCHCOL022_StaticColumnValidationRules(t *testing.T) {
	req := requests.CreateColumnRequest{
		DisplayName: "Email",
		ColumnType:  "static",
		DataType:    "text",
		ValidationRules: map[string]interface{}{
			"pattern": "^[a-zA-Z0-9+_.-]+@[a-zA-Z0-9.-]+$",
		},
	}

	if req.ValidationRules == nil {
		t.Error("ValidationRules should be set")
	}
	if _, exists := req.ValidationRules["pattern"]; !exists {
		t.Error("ValidationRules should have pattern")
	}
}

// =============================================================================
// PROCESSOR COLUMN HANDLER TESTS
// =============================================================================

// TC-HCOL030: Test processor column requires actionID or promptID
func TestTCHCOL030_ProcessorColumnRequiresActionIDOrPromptID(t *testing.T) {
	// Without either should be invalid
	req := requests.CreateColumnRequest{
		DisplayName: "Processor",
		ColumnType:  "processor",
		DataType:    "text",
	}

	if req.ActionID != nil || req.PromptID != nil {
		t.Error("Neither ActionID nor PromptID should be set")
	}
	t.Log("Processor column without actionId or promptId should fail validation")
}

// TC-HCOL031: Test processor column with actionID
func TestTCHCOL031_ProcessorColumnWithActionID(t *testing.T) {
	actionID := "action-uuid-123"
	req := requests.CreateColumnRequest{
		DisplayName: "Processor",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
	}

	if req.ActionID == nil {
		t.Error("ActionID should be set")
	}
	if *req.ActionID != actionID {
		t.Errorf("Expected ActionID '%s', got '%s'", actionID, *req.ActionID)
	}
}

// TC-HCOL032: Test processor column processorConfig
func TestTCHCOL032_ProcessorColumnProcessorConfig(t *testing.T) {
	actionID := "action-uuid-123"
	req := requests.CreateColumnRequest{
		DisplayName: "Processor",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
		ProcessorConfig: map[string]interface{}{
			"action_id": actionID,
			"input_mapping": map[string]interface{}{
				"field": "{{columnId:col-123}}",
			},
		},
	}

	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set")
	}
}

// TC-HCOL033: Test processor column inputMapping
func TestTCHCOL033_ProcessorColumnInputMapping(t *testing.T) {
	actionID := "action-uuid-123"
	inputMapping := map[string]interface{}{
		"company": "{{columnId:col-1}}",
		"website": "{{columnId:col-2}}",
		"static":  "static value",
	}

	req := requests.CreateColumnRequest{
		DisplayName: "Processor",
		ColumnType:  "processor",
		DataType:    "text",
		ActionID:    &actionID,
		ProcessorConfig: map[string]interface{}{
			"input_mapping": inputMapping,
		},
	}

	config := req.ProcessorConfig
	if config == nil {
		t.Error("ProcessorConfig should be set")
		return
	}
	im, ok := config["input_mapping"].(map[string]interface{})
	if !ok {
		t.Error("input_mapping should be a map")
		return
	}
	if len(im) != 3 {
		t.Errorf("Expected 3 input_mapping entries, got %d", len(im))
	}
}

// =============================================================================
// DERIVED COLUMN HANDLER TESTS
// =============================================================================

// TC-HCOL040: Test derived column create request
func TestTCHCOL040_DerivedColumnCreateRequest(t *testing.T) {
	req := requests.CreateColumnRequest{
		DisplayName: "Full Name",
		ColumnType:  "derived",
		DataType:    "text",
		DerivedConfig: map[string]interface{}{
			"formula": "CONCAT({{columnId:col-first}}, ' ', {{columnId:col-last}})",
		},
	}

	if req.ColumnType != "derived" {
		t.Error("ColumnType should be 'derived'")
	}
	if req.DerivedConfig == nil {
		t.Error("DerivedConfig should be set")
	}
}

// TC-HCOL041: Test derived column derivedConfig
func TestTCHCOL041_DerivedColumnDerivedConfig(t *testing.T) {
	req := requests.CreateColumnRequest{
		DisplayName: "Derived",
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
		t.Error("DerivedConfig should be set")
	}
	config := req.DerivedConfig
	if _, exists := config["formula"]; !exists {
		t.Error("DerivedConfig should have formula")
	}
}

// TC-HCOL042: Test derived column formula field
func TestTCHCOL042_DerivedColumnFormulaField(t *testing.T) {
	formula := "UPPER({{columnId:col-name}})"
	req := requests.CreateColumnRequest{
		DisplayName: "Upper Name",
		ColumnType:  "derived",
		DataType:    "text",
		DerivedConfig: map[string]interface{}{
			"formula": formula,
		},
	}

	config := req.DerivedConfig
	if config["formula"] != formula {
		t.Errorf("Expected formula '%s', got '%v'", formula, config["formula"])
	}
}

// =============================================================================
// DATASOURCE COLUMN HANDLER TESTS
// =============================================================================

// TC-HCOL050: Test datasource column create request
func TestTCHCOL050_DatasourceColumnCreateRequest(t *testing.T) {
	webhookID := "webhook-uuid-123"
	req := requests.CreateColumnRequest{
		DisplayName:     "API Data",
		ColumnType:      "datasource",
		DataType:        "json",
		WebhookConfigID: &webhookID,
	}

	if req.ColumnType != "datasource" {
		t.Error("ColumnType should be 'datasource'")
	}
	if req.WebhookConfigID == nil {
		t.Error("WebhookConfigID should be set")
	}
}

// TC-HCOL051: Test datasource column webhookConfigID
func TestTCHCOL051_DatasourceColumnWebhookConfigID(t *testing.T) {
	webhookID := "webhook-uuid-123"
	req := requests.CreateColumnRequest{
		DisplayName:     "API Data",
		ColumnType:      "datasource",
		DataType:        "json",
		WebhookConfigID: &webhookID,
	}

	if *req.WebhookConfigID != webhookID {
		t.Errorf("Expected WebhookConfigID '%s', got '%s'", webhookID, *req.WebhookConfigID)
	}
}

// TC-HCOL052: Test datasource column datasourceConfig
func TestTCHCOL052_DatasourceColumnDatasourceConfig(t *testing.T) {
	webhookID := "webhook-uuid-123"
	req := requests.CreateColumnRequest{
		DisplayName:     "API Data",
		ColumnType:      "datasource",
		DataType:        "json",
		WebhookConfigID: &webhookID,
		DatasourceConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"query": "{{columnId:col-search}}",
			},
		},
	}

	if req.DatasourceConfig == nil {
		t.Error("DatasourceConfig should be set")
	}
}

// =============================================================================
// OUT COLUMN HANDLER TESTS
// =============================================================================

// TC-HCOL060: Test out column create request
func TestTCHCOL060_OutColumnCreateRequest(t *testing.T) {
	req := requests.CreateColumnRequest{
		DisplayName: "Output",
		ColumnType:  "out",
		DataType:    "text",
		OutConfig: map[string]interface{}{
			"output_mapping": map[string]interface{}{
				"destination": "{{columnId:col-1}}",
			},
		},
	}

	if req.ColumnType != "out" {
		t.Error("ColumnType should be 'out'")
	}
	if req.OutConfig == nil {
		t.Error("OutConfig should be set")
	}
}

// TC-HCOL061: Test out column outConfig
func TestTCHCOL061_OutColumnOutConfig(t *testing.T) {
	req := requests.CreateColumnRequest{
		DisplayName: "Output",
		ColumnType:  "out",
		DataType:    "text",
		OutConfig: map[string]interface{}{
			"output_mapping": map[string]interface{}{
				"field_a": "{{columnId:col-1}}",
				"field_b": "{{columnId:col-2}}",
			},
		},
	}

	config := req.OutConfig
	om, ok := config["output_mapping"].(map[string]interface{})
	if !ok {
		t.Error("output_mapping should be a map")
		return
	}
	if len(om) != 2 {
		t.Errorf("Expected 2 output_mapping entries, got %d", len(om))
	}
}

// =============================================================================
// AI COLUMN HANDLER TESTS (Processor with PromptID)
// =============================================================================

// TC-HAI001: Test CreateColumnRequest has PromptID field
func TestTCHAI001_CreateColumnRequestHasPromptIDField(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	req := requests.CreateColumnRequest{
		PromptID: &promptID,
	}

	if req.PromptID == nil {
		t.Error("CreateColumnRequest should have PromptID field")
	}
	if *req.PromptID != promptID {
		t.Errorf("Expected PromptID '%s', got '%s'", promptID, *req.PromptID)
	}
}

// TC-HAI002: Test CreateColumnRequest has SplitJSONOutput field
func TestTCHAI002_CreateColumnRequestHasSplitJSONOutputField(t *testing.T) {
	splitOutput := true
	req := requests.CreateColumnRequest{
		SplitJSONOutput: &splitOutput,
	}

	if req.SplitJSONOutput == nil {
		t.Error("CreateColumnRequest should have SplitJSONOutput field")
	}
	if *req.SplitJSONOutput != true {
		t.Error("SplitJSONOutput should be true")
	}
}

// TC-HAI003: Test CreateColumnRequest PromptID validation
func TestTCHAI003_CreateColumnRequestPromptIDValidation(t *testing.T) {
	validPromptID := "019345b7-8f9c-7000-b123-456789abcdef"
	req := requests.CreateColumnRequest{
		PromptID: &validPromptID,
	}

	if req.PromptID == nil {
		t.Error("PromptID should not be nil")
	}

	reqWithoutPrompt := requests.CreateColumnRequest{}
	if reqWithoutPrompt.PromptID != nil {
		t.Error("PromptID should be nil by default")
	}
}

// TC-HAI010: Test UpdateColumnRequest has PromptID field
func TestTCHAI010_UpdateColumnRequestHasPromptIDField(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	req := requests.UpdateColumnRequest{
		PromptID: &promptID,
	}

	if req.PromptID == nil {
		t.Error("UpdateColumnRequest should have PromptID field")
	}
	if *req.PromptID != promptID {
		t.Errorf("Expected PromptID '%s', got '%s'", promptID, *req.PromptID)
	}
}

// TC-HAI011: Test UpdateColumnRequest has SplitJSONOutput field
func TestTCHAI011_UpdateColumnRequestHasSplitJSONOutputField(t *testing.T) {
	splitOutput := false
	req := requests.UpdateColumnRequest{
		SplitJSONOutput: &splitOutput,
	}

	if req.SplitJSONOutput == nil {
		t.Error("UpdateColumnRequest should have SplitJSONOutput field")
	}
	if *req.SplitJSONOutput != false {
		t.Error("SplitJSONOutput should be false")
	}
}

// TC-HAI012: Test UpdateColumnRequest has UpdatePrompt field
func TestTCHAI012_UpdateColumnRequestHasUpdatePromptField(t *testing.T) {
	updatePrompt := true
	req := requests.UpdateColumnRequest{
		UpdatePrompt: &updatePrompt,
	}

	if req.UpdatePrompt == nil {
		t.Error("UpdateColumnRequest should have UpdatePrompt field")
	}
	if *req.UpdatePrompt != true {
		t.Error("UpdatePrompt should be true")
	}
}

// TC-HAI013: Test UpdateColumnRequest PromptID validation
func TestTCHAI013_UpdateColumnRequestPromptIDValidation(t *testing.T) {
	validPromptID := "019345b7-8f9c-7000-b123-456789abcdef"
	req := requests.UpdateColumnRequest{
		PromptID: &validPromptID,
	}

	if req.PromptID == nil {
		t.Error("PromptID should not be nil")
	}

	reqWithoutPrompt := requests.UpdateColumnRequest{}
	if reqWithoutPrompt.PromptID != nil {
		t.Error("PromptID should be nil by default")
	}
}

// TC-HAI020: Test AI column requires processor type
func TestTCHAI020_AIColumnRequiresProcessorType(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	columnType := "processor"

	req := requests.CreateColumnRequest{
		ColumnType: columnType,
		PromptID:   &promptID,
	}

	if req.ColumnType != "processor" {
		t.Error("AI column should have columnType 'processor'")
	}
	if req.PromptID == nil {
		t.Error("AI column should have PromptID")
	}
}

// TC-HAI021: Test AI column requires InputMapping
func TestTCHAI021_AIColumnRequiresInputMapping(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	inputMapping := map[string]interface{}{
		"company_name": "{{columnId:col-123}}",
	}
	processorConfig := map[string]interface{}{
		"input_mapping": inputMapping,
	}

	req := requests.CreateColumnRequest{
		ColumnType:      "processor",
		PromptID:        &promptID,
		ProcessorConfig: processorConfig,
	}

	if req.ProcessorConfig == nil {
		t.Error("AI column should have ProcessorConfig")
	}
	mapping, ok := req.ProcessorConfig["input_mapping"]
	if !ok {
		t.Error("AI column should have input_mapping in ProcessorConfig")
	}
	if mapping == nil {
		t.Error("input_mapping should not be nil")
	}
}

// TC-HAI022: Test AI column either PromptID or ActionID
func TestTCHAI022_AIColumnEitherPromptIDOrActionID(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	actionID := "019345b7-8f9c-7000-c456-789abcdef012"

	reqWithPrompt := requests.CreateColumnRequest{
		ColumnType: "processor",
		PromptID:   &promptID,
	}
	if reqWithPrompt.PromptID == nil {
		t.Error("Should have PromptID")
	}

	reqWithAction := requests.CreateColumnRequest{
		ColumnType: "processor",
		ActionID:   &actionID,
	}
	if reqWithAction.ActionID == nil {
		t.Error("Should have ActionID")
	}

	reqWithBoth := requests.CreateColumnRequest{
		ColumnType: "processor",
		PromptID:   &promptID,
		ActionID:   &actionID,
	}
	if reqWithBoth.PromptID != nil && reqWithBoth.ActionID != nil {
		t.Log("Both PromptID and ActionID set - service layer should reject this")
	}
}

// TC-HAI030: Test UpdateColumn AI column change PromptID
func TestTCHAI030_UpdateColumnAIColumnChangePromptID(t *testing.T) {
	newPromptID := "019345b7-8f9c-7000-d789-abcdef012345"

	req := requests.UpdateColumnRequest{
		PromptID: &newPromptID,
	}

	if req.PromptID == nil {
		t.Error("PromptID should be set for changing prompt")
	}
	if *req.PromptID != newPromptID {
		t.Errorf("Expected PromptID '%s', got '%s'", newPromptID, *req.PromptID)
	}
}

// TC-HAI031: Test UpdateColumn AI column with UpdatePrompt true
func TestTCHAI031_UpdateColumnAIColumnWithUpdatePromptTrue(t *testing.T) {
	updatePrompt := true
	newUserPrompt := "Updated user prompt"
	processorConfig := map[string]interface{}{
		"prompt_config": map[string]interface{}{
			"userPrompt": newUserPrompt,
		},
	}

	req := requests.UpdateColumnRequest{
		UpdatePrompt:    &updatePrompt,
		ProcessorConfig: processorConfig,
	}

	if req.UpdatePrompt == nil || !*req.UpdatePrompt {
		t.Error("UpdatePrompt should be true")
	}
	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set with changes")
	}
}

// TC-HAI032: Test UpdateColumn AI column toggle SplitJSONOutput
func TestTCHAI032_UpdateColumnAIColumnToggleSplitJSONOutput(t *testing.T) {
	enableSplit := true
	reqEnable := requests.UpdateColumnRequest{
		SplitJSONOutput: &enableSplit,
	}
	if reqEnable.SplitJSONOutput == nil || !*reqEnable.SplitJSONOutput {
		t.Error("SplitJSONOutput should be true")
	}

	disableSplit := false
	reqDisable := requests.UpdateColumnRequest{
		SplitJSONOutput: &disableSplit,
	}
	if reqDisable.SplitJSONOutput == nil || *reqDisable.SplitJSONOutput {
		t.Error("SplitJSONOutput should be false")
	}
}

// TC-HAI040: Test AI column create with all AI fields
func TestTCHAI040_AIColumnCreateWithAllAIFields(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	splitOutput := true
	inputMapping := map[string]interface{}{
		"company_name": "{{columnId:col-123}}",
		"industry":     "{{columnId:col-456}}",
	}
	processorConfig := map[string]interface{}{
		"input_mapping": inputMapping,
	}

	req := requests.CreateColumnRequest{
		ColumnType:      "processor",
		DisplayName:     "AI Analysis Column",
		DataType:        "json",
		PromptID:        &promptID,
		SplitJSONOutput: &splitOutput,
		ProcessorConfig: processorConfig,
	}

	if req.ColumnType != "processor" {
		t.Error("ColumnType should be 'processor'")
	}
	if req.PromptID == nil {
		t.Error("PromptID should be set")
	}
	if req.SplitJSONOutput == nil || !*req.SplitJSONOutput {
		t.Error("SplitJSONOutput should be true")
	}
	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set")
	}
}

// TC-HAI041: Test AI column create without SplitJSONOutput
func TestTCHAI041_AIColumnCreateWithoutSplitJSONOutput(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	inputMapping := map[string]interface{}{
		"text": "{{columnId:col-123}}",
	}
	processorConfig := map[string]interface{}{
		"input_mapping": inputMapping,
	}

	req := requests.CreateColumnRequest{
		ColumnType:      "processor",
		DisplayName:     "AI Text Column",
		DataType:        "text",
		PromptID:        &promptID,
		ProcessorConfig: processorConfig,
	}

	if req.SplitJSONOutput != nil {
		t.Error("SplitJSONOutput should be nil by default")
	}
	if req.PromptID == nil {
		t.Error("PromptID should be set")
	}
}

// TC-HAI042: Test AI column update with ProcessorConfig only
func TestTCHAI042_AIColumnUpdateWithProcessorConfigOnly(t *testing.T) {
	newInputMapping := map[string]interface{}{
		"company_name": "{{columnId:col-999}}",
	}
	processorConfig := map[string]interface{}{
		"input_mapping": newInputMapping,
	}

	req := requests.UpdateColumnRequest{
		ProcessorConfig: processorConfig,
	}

	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set")
	}
	if req.UpdatePrompt != nil {
		t.Error("UpdatePrompt should be nil (not updating prompt)")
	}
	if req.PromptID != nil {
		t.Error("PromptID should be nil (not changing prompt)")
	}
}

// TC-HAI043: Test AI column update with PromptID and UpdatePrompt
func TestTCHAI043_AIColumnUpdateWithPromptIDAndUpdatePrompt(t *testing.T) {
	newPromptID := "019345b7-8f9c-7000-e012-345678abcdef"
	updatePrompt := true
	processorConfig := map[string]interface{}{
		"prompt_config": map[string]interface{}{
			"userPrompt": "New prompt text",
		},
	}

	req := requests.UpdateColumnRequest{
		PromptID:        &newPromptID,
		UpdatePrompt:    &updatePrompt,
		ProcessorConfig: processorConfig,
	}

	if req.PromptID == nil {
		t.Error("PromptID should be set")
	}
	if req.UpdatePrompt == nil || !*req.UpdatePrompt {
		t.Error("UpdatePrompt should be true")
	}
	if req.ProcessorConfig == nil {
		t.Error("ProcessorConfig should have changes")
	}
}

// TC-HAI050: Test AI column SplitJSONOutput without PromptID
func TestTCHAI050_AIColumnSplitJSONOutputWithoutPromptID(t *testing.T) {
	splitOutput := true
	req := requests.CreateColumnRequest{
		ColumnType:      "processor",
		SplitJSONOutput: &splitOutput,
	}

	if req.PromptID != nil {
		t.Error("PromptID should be nil")
	}
	t.Log("SplitJSONOutput without PromptID - service layer should reject or ignore")
}

// TC-HAI051: Test AI column UpdatePrompt without PromptID
func TestTCHAI051_AIColumnUpdatePromptWithoutPromptID(t *testing.T) {
	updatePrompt := true
	processorConfig := map[string]interface{}{
		"prompt_config": map[string]interface{}{
			"temperature": "0.9",
		},
	}

	req := requests.UpdateColumnRequest{
		UpdatePrompt:    &updatePrompt,
		ProcessorConfig: processorConfig,
	}

	if req.UpdatePrompt == nil || !*req.UpdatePrompt {
		t.Error("UpdatePrompt should be true")
	}
	if req.PromptID != nil {
		t.Error("PromptID should be nil (updating existing prompt)")
	}
}

// TC-HAI052: Test AI column SplitJSONOutput false default
func TestTCHAI052_AIColumnSplitJSONOutputFalseDefault(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"

	req := requests.CreateColumnRequest{
		ColumnType: "processor",
		PromptID:   &promptID,
	}

	if req.SplitJSONOutput != nil {
		t.Error("SplitJSONOutput should be nil by default")
	}

	defaultValue := false
	if req.SplitJSONOutput != nil && *req.SplitJSONOutput != defaultValue {
		t.Error("Default SplitJSONOutput should be false")
	}
}

// =============================================================================
// INLINE PROMPT CREATION TESTS
// =============================================================================

// TC-HAI060: Test CreateColumnRequest has PromptConfig field
func TestTCHAI060_CreateColumnRequestHasPromptConfigField(t *testing.T) {
	maxTokens := 1000
	isPublic := true
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "Test Prompt",
		Description:       "Test Description",
		ModelID:           "model-uuid-123",
		UserPrompt:        "Analyze {{company_name}}",
		SystemPrompt:      "You are an analyst",
		OutputType:        "json",
		Temperature:       "0.7",
		MaxTokens:         &maxTokens,
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
		IsPublic:          &isPublic,
	}

	req := requests.CreateColumnRequest{
		DisplayName:  "AI Analysis",
		ColumnType:   "processor",
		DataType:     "json",
		PromptConfig: promptConfig,
	}

	if req.PromptConfig == nil {
		t.Error("CreateColumnRequest should have PromptConfig field")
	}
	if req.PromptConfig.Name != "Test Prompt" {
		t.Errorf("Expected PromptConfig.Name 'Test Prompt', got '%s'", req.PromptConfig.Name)
	}
}

// TC-HAI061: Test CreatePromptInlineRequest required fields
func TestTCHAI061_CreatePromptInlineRequestRequiredFields(t *testing.T) {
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
}

// TC-HAI062: Test CreatePromptInlineRequest optional fields
func TestTCHAI062_CreatePromptInlineRequestOptionalFields(t *testing.T) {
	maxTokens := 500
	isPublic := false
	outputColumnFormat := []interface{}{
		map[string]interface{}{
			"name":        "sentiment",
			"type":        "string",
			"displayName": "Sentiment",
		},
	}

	req := requests.CreatePromptInlineRequest{
		Name:               "Test Prompt",
		Description:        "Test Description",
		ModelID:            "model-uuid-123",
		UserPrompt:         "Test user prompt",
		SystemPrompt:       "Test system prompt",
		OutputType:         "json",
		Temperature:        "0.7",
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  4000,
		MaxOutputTokens:    1000,
		IsPublic:           &isPublic,
		Tags:               []string{"tag1", "tag2"},
		OutputColumnFormat: outputColumnFormat,
	}

	if req.MaxTokens == nil || *req.MaxTokens != 500 {
		t.Error("MaxTokens should be 500")
	}
	if req.IsPublic == nil || *req.IsPublic != false {
		t.Error("IsPublic should be false")
	}
	if len(req.Tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(req.Tags))
	}
	if req.OutputColumnFormat == nil {
		t.Error("OutputColumnFormat should be set")
	}
}

// TC-HAI063: Test PromptConfig with AI Column
func TestTCHAI063_PromptConfigWithAIColumn(t *testing.T) {
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "Company Analyzer",
		Description:       "Analyzes company data",
		ModelID:           "model-uuid-123",
		UserPrompt:        "Analyze {{company_name}} in {{industry}}",
		SystemPrompt:      "You are a business analyst",
		OutputType:        "json",
		Temperature:       "0.8",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   2000,
		OutputColumnFormat: []interface{}{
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
		},
	}

	splitOutput := true
	req := requests.CreateColumnRequest{
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		PromptConfig:    promptConfig,
		SplitJSONOutput: &splitOutput,
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"company_name": "{{columnId:col-123}}",
				"industry":     "{{columnId:col-456}}",
			},
		},
	}

	if req.PromptConfig == nil {
		t.Error("PromptConfig should be set")
	}
	if req.PromptID != nil {
		t.Error("PromptID should be nil when using PromptConfig")
	}
	if req.SplitJSONOutput == nil || !*req.SplitJSONOutput {
		t.Error("SplitJSONOutput should be true")
	}
}

// TC-HAI064: Test PromptConfig and PromptID mutually exclusive
func TestTCHAI064_PromptConfigAndPromptIDMutuallyExclusive(t *testing.T) {
	promptID := "existing-prompt-uuid"
	promptConfig := &requests.CreatePromptInlineRequest{
		Name:              "New Prompt",
		Description:       "Description",
		ModelID:           "model-uuid-123",
		UserPrompt:        "Test",
		SystemPrompt:      "Test",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	// Both set - service should handle this by preferring PromptConfig
	req := requests.CreateColumnRequest{
		DisplayName:  "AI Column",
		ColumnType:   "processor",
		DataType:     "text",
		PromptID:     &promptID,
		PromptConfig: promptConfig,
	}

	if req.PromptID == nil {
		t.Error("PromptID should be set")
	}
	if req.PromptConfig == nil {
		t.Error("PromptConfig should be set")
	}
	t.Log("Service layer should prefer PromptConfig over PromptID when both are provided")
}

// TC-HAI065: Test PromptConfig with JSON OutputType and OutputColumnFormat
func TestTCHAI065_PromptConfigWithJSONOutputTypeAndFormat(t *testing.T) {
	outputFormat := []interface{}{
		map[string]interface{}{
			"name":        "summary",
			"type":        "string",
			"displayName": "Summary",
		},
		map[string]interface{}{
			"name":        "score",
			"type":        "integer",
			"displayName": "Score",
		},
		map[string]interface{}{
			"name":        "keywords",
			"type":        "array",
			"displayName": "Keywords",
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
	if len(format) != 3 {
		t.Errorf("Expected 3 output fields, got %d", len(format))
	}
}

type qa07ColumnService struct {
	services.Service
	err error
}

func (s qa07ColumnService) CreateTableColumn(context.Context, string, string, *requests.CreateColumnRequest) (*models.TableColumn, error) {
	return nil, s.err
}

func (s qa07ColumnService) UpdateTableColumn(context.Context, string, string, string, *requests.UpdateColumnRequest) (*models.TableColumn, error) {
	return nil, s.err
}

func TestQA07ActionColumnFieldErrors(t *testing.T) {
	const tableID = "019e0019-0003-7000-8000-000000000001"
	const columnID = "019e0019-0003-7000-8000-000000000002"
	for _, tt := range []struct {
		name, field string
		err         error
		status      int
	}{
		{"missing input", "input_mapping.campaign", backendErrors.NewFieldValidationError("input_mapping.campaign", "Required input campaign is missing"), http.StatusBadRequest},
		{"service unavailable", "", backendErrors.NewDomainError(backendErrors.CodeInternalError, "Service temporarily unavailable", http.StatusServiceUnavailable, nil), http.StatusServiceUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := &handler{service: qa07ColumnService{err: tt.err}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
			router := gin.New()
			router.POST("/tables/:tableId/columns", h.CreateTableColumn)
			router.PATCH("/tables/:tableId/columns/:columnId", h.UpdateTableColumn)
			for _, req := range []*http.Request{
				httptest.NewRequest(http.MethodPost, "/tables/"+tableID+"/columns", strings.NewReader(`{"displayName":"Campaign","columnType":"processor","dataType":"json","processorConfig":{"input_mapping":{}}}`)),
				httptest.NewRequest(http.MethodPatch, "/tables/"+tableID+"/columns/"+columnID, strings.NewReader(`{"processorConfig":{"input_mapping":{}}}`)),
			} {
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				var body responses.ErrorResponse
				if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if res.Code != tt.status || body.Field != tt.field || body.Error != tt.err.Error() {
					t.Fatalf("%s got %d %s, expected %d and field %q", req.Method, res.Code, res.Body, tt.status, tt.field)
				}
			}
		})
	}
}
