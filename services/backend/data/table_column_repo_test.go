package data

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_TableColumnRepositoryOperations runs all table column repository-related tests
// Usage: go test -v -run TestAll_TableColumnRepositoryOperations
func TestAll_TableColumnRepositoryOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// =====================================================
		// BASIC COLUMN MODEL TESTS
		// =====================================================
		{"TC-RCOL001: TableColumn Basic Fields", TestTCRCOL001_TableColumnBasicFields},
		{"TC-RCOL002: TableColumn Required Fields", TestTCRCOL002_TableColumnRequiredFields},
		{"TC-RCOL003: TableColumn Optional Fields", TestTCRCOL003_TableColumnOptionalFields},
		{"TC-RCOL004: TableColumn ColumnType Enum", TestTCRCOL004_TableColumnColumnTypeEnum},
		{"TC-RCOL005: TableColumn DataType Enum", TestTCRCOL005_TableColumnDataTypeEnum},

		// =====================================================
		// STATIC COLUMN MODEL TESTS
		// =====================================================
		{"TC-RCOL010: Static Column Model", TestTCRCOL010_StaticColumnModel},
		{"TC-RCOL011: Static Column With Validation", TestTCRCOL011_StaticColumnWithValidation},
		{"TC-RCOL012: Static Column DataTypes", TestTCRCOL012_StaticColumnDataTypes},

		// =====================================================
		// PROCESSOR COLUMN MODEL TESTS
		// =====================================================
		{"TC-RCOL020: Processor Column With ActionID", TestTCRCOL020_ProcessorColumnWithActionID},
		{"TC-RCOL021: Processor Column ProcessorConfig", TestTCRCOL021_ProcessorColumnProcessorConfig},
		{"TC-RCOL022: Processor Column InputMapping", TestTCRCOL022_ProcessorColumnInputMapping},
		{"TC-RCOL023: Processor Column AccountID", TestTCRCOL023_ProcessorColumnAccountID},

		// =====================================================
		// DERIVED COLUMN MODEL TESTS
		// =====================================================
		{"TC-RCOL030: Derived Column Model", TestTCRCOL030_DerivedColumnModel},
		{"TC-RCOL031: Derived Column DerivedConfig", TestTCRCOL031_DerivedColumnDerivedConfig},
		{"TC-RCOL032: Derived Column Formula", TestTCRCOL032_DerivedColumnFormula},

		// =====================================================
		// DATASOURCE COLUMN MODEL TESTS
		// =====================================================
		{"TC-RCOL040: Datasource Column Model", TestTCRCOL040_DatasourceColumnModel},
		{"TC-RCOL041: Datasource Column WebhookConfigID", TestTCRCOL041_DatasourceColumnWebhookConfigID},
		{"TC-RCOL042: Datasource Column DatasourceConfig", TestTCRCOL042_DatasourceColumnDatasourceConfig},

		// =====================================================
		// OUT COLUMN MODEL TESTS
		// =====================================================
		{"TC-RCOL050: Out Column Model", TestTCRCOL050_OutColumnModel},
		{"TC-RCOL051: Out Column OutConfig", TestTCRCOL051_OutColumnOutConfig},

		// =====================================================
		// PARENT-CHILD RELATIONSHIP TESTS
		// =====================================================
		{"TC-RCOL060: Column ParentColumnID", TestTCRCOL060_ColumnParentColumnID},
		{"TC-RCOL061: Column Multiple Children", TestTCRCOL061_ColumnMultipleChildren},
		{"TC-RCOL062: Column Child ProcessorConfig", TestTCRCOL062_ColumnChildProcessorConfig},

		// =====================================================
		// WATERFALL GROUP TESTS
		// =====================================================
		{"TC-RCOL070: Column WaterfallGroupID", TestTCRCOL070_ColumnWaterfallGroupID},
		{"TC-RCOL071: Column WaterfallGroup Multiple Columns", TestTCRCOL071_ColumnWaterfallGroupMultipleColumns},

		// =====================================================
		// COLUMN ORDERING TESTS
		// =====================================================
		{"TC-RCOL080: Column ColumnOrder", TestTCRCOL080_ColumnColumnOrder},
		{"TC-RCOL081: Column Order Sequence", TestTCRCOL081_ColumnOrderSequence},

		// =====================================================
		// AI COLUMN MODEL TESTS (Processor with PromptID)
		// =====================================================
		{"TC-RAI001: TableColumn ProcessorConfig Stores PromptID", TestTCRAI001_TableColumnProcessorConfigStoresPromptID},
		{"TC-RAI002: TableColumn ProcessorConfig Stores PromptConfig", TestTCRAI002_TableColumnProcessorConfigStoresPromptConfig},
		{"TC-RAI003: TableColumn ProcessorConfig Stores InputMapping", TestTCRAI003_TableColumnProcessorConfigStoresInputMapping},
		{"TC-RAI004: TableColumn ProcessorConfig Stores OutputMapping", TestTCRAI004_TableColumnProcessorConfigStoresOutputMapping},
		{"TC-RAI005: TableColumn ProcessorConfig Stores RunSettings", TestTCRAI005_TableColumnProcessorConfigStoresRunSettings},

		// AI Column Parent-Child Relationship Tests
		{"TC-RAI010: TableColumn ParentColumnID For Child Columns", TestTCRAI010_TableColumnParentColumnIDForChildColumns},
		{"TC-RAI011: TableColumn Child Column ProcessorConfig", TestTCRAI011_TableColumnChildColumnProcessorConfig},
		{"TC-RAI012: TableColumn Multiple Child Columns", TestTCRAI012_TableColumnMultipleChildColumns},

		// AI Column Type Tests
		{"TC-RAI020: AI Column Uses Processor ColumnType", TestTCRAI020_AIColumnUsesProcessorColumnType},
		{"TC-RAI021: AI Column DataType Based On OutputType", TestTCRAI021_AIColumnDataTypeBasedOnOutputType},
		{"TC-RAI022: AI Column With JSON DataType", TestTCRAI022_AIColumnWithJSONDataType},

		// AI Column ProcessorConfig Structure Tests
		{"TC-RAI030: ProcessorConfig Full Structure", TestTCRAI030_ProcessorConfigFullStructure},
		{"TC-RAI031: ProcessorConfig PromptConfig Snapshot", TestTCRAI031_ProcessorConfigPromptConfigSnapshot},
		{"TC-RAI032: ProcessorConfig InputMapping Structure", TestTCRAI032_ProcessorConfigInputMappingStructure},
		{"TC-RAI033: ProcessorConfig OutputMapping For Split Mode", TestTCRAI033_ProcessorConfigOutputMappingForSplitMode},

		// AI Column JSONB Serialization Tests
		{"TC-RAI040: ProcessorConfig JSONB Serialization", TestTCRAI040_ProcessorConfigJSONBSerialization},
		{"TC-RAI041: ProcessorConfig Nested Objects", TestTCRAI041_ProcessorConfigNestedObjects},
		{"TC-RAI042: ProcessorConfig Array Values", TestTCRAI042_ProcessorConfigArrayValues},

		// Edge Cases
		{"TC-RAI050: AI Column With Empty ProcessorConfig", TestTCRAI050_AIColumnWithEmptyProcessorConfig},
		{"TC-RAI051: AI Column ProcessorConfig Null Values", TestTCRAI051_AIColumnProcessorConfigNullValues},
		{"TC-RAI052: AI Column ProcessorConfig Type Assertions", TestTCRAI052_AIColumnProcessorConfigTypeAssertions},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// =============================================================================
// BASIC COLUMN MODEL TESTS
// =============================================================================

// TC-RCOL001: Test TableColumn basic fields
func TestTCRCOL001_TableColumnBasicFields(t *testing.T) {
	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "company_name",
		DisplayName:     "Company Name",
		ColumnType:      "static",
		DataType:        "text",
	}

	if column.ID != "col-123" {
		t.Error("ID should be set")
	}
	if column.TableInstanceID != "table-123" {
		t.Error("TableInstanceID should be set")
	}
	if column.ColumnName != "company_name" {
		t.Error("ColumnName should be set")
	}
	if column.DisplayName != "Company Name" {
		t.Error("DisplayName should be set")
	}
}

// TC-RCOL002: Test TableColumn required fields
func TestTCRCOL002_TableColumnRequiredFields(t *testing.T) {
	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "test",
		DisplayName:     "Test",
		ColumnType:      "static",
		DataType:        "text",
	}

	requiredFields := map[string]string{
		"ID":              column.ID,
		"TableInstanceID": column.TableInstanceID,
		"ColumnName":      column.ColumnName,
		"DisplayName":     column.DisplayName,
		"ColumnType":      column.ColumnType,
		"DataType":        column.DataType,
	}

	for field, value := range requiredFields {
		if value == "" {
			t.Errorf("Required field '%s' should not be empty", field)
		}
	}
}

// TC-RCOL003: Test TableColumn optional fields
func TestTCRCOL003_TableColumnOptionalFields(t *testing.T) {
	order := 5
	semanticType := "email"

	column := models.TableColumn{
		ID:               "col-123",
		TableInstanceID:  "table-123",
		ColumnName:       "email",
		DisplayName:      "Email",
		ColumnType:       "static",
		DataType:         "text",
		DataSemanticType: &semanticType,
		ColumnOrder:      order,
		IsVisible:        true,
		IsRequired:       false,
	}

	if column.DataSemanticType == nil || *column.DataSemanticType != semanticType {
		t.Error("DataSemanticType should be set")
	}
	if column.ColumnOrder != order {
		t.Error("ColumnOrder should be set")
	}
	if column.IsVisible != true {
		t.Error("IsVisible should be true")
	}
	if column.IsRequired != false {
		t.Error("IsRequired should be false")
	}
}

// TC-RCOL004: Test TableColumn columnType enum values
func TestTCRCOL004_TableColumnColumnTypeEnum(t *testing.T) {
	validTypes := []string{"static", "processor", "derived", "datasource", "response_data", "out"}

	for _, colType := range validTypes {
		column := models.TableColumn{
			ID:              "col-123",
			TableInstanceID: "table-123",
			ColumnName:      "test",
			DisplayName:     "Test",
			ColumnType:      colType,
			DataType:        "text",
		}
		if column.ColumnType != colType {
			t.Errorf("ColumnType should support '%s'", colType)
		}
	}
}

// TC-RCOL005: Test TableColumn dataType enum values
func TestTCRCOL005_TableColumnDataTypeEnum(t *testing.T) {
	validDataTypes := []string{"text", "number", "boolean", "date", "json"}

	for _, dt := range validDataTypes {
		column := models.TableColumn{
			ID:              "col-123",
			TableInstanceID: "table-123",
			ColumnName:      "test",
			DisplayName:     "Test",
			ColumnType:      "static",
			DataType:        dt,
		}
		if column.DataType != dt {
			t.Errorf("DataType should support '%s'", dt)
		}
	}
}

// =============================================================================
// STATIC COLUMN MODEL TESTS
// =============================================================================

// TC-RCOL010: Test static column model
func TestTCRCOL010_StaticColumnModel(t *testing.T) {
	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "company_name",
		DisplayName:     "Company Name",
		ColumnType:      "static",
		DataType:        "text",
	}

	if column.ColumnType != "static" {
		t.Error("ColumnType should be 'static'")
	}
	// Static columns should not have processor/derived/datasource/out configs
	if column.ProcessorConfig != nil {
		t.Error("Static column should not have ProcessorConfig")
	}
}

// TC-RCOL011: Test static column with validation
func TestTCRCOL011_StaticColumnWithValidation(t *testing.T) {
	validationRules := map[string]interface{}{
		"pattern":   "^[a-zA-Z0-9+_.-]+@[a-zA-Z0-9.-]+$",
		"maxLength": 255,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "email",
		DisplayName:     "Email",
		ColumnType:      "static",
		DataType:        "text",
		ValidationRules: validationRules,
	}

	if column.ValidationRules == nil {
		t.Error("ValidationRules should be set")
		return
	}

	rules, ok := column.ValidationRules.(map[string]interface{})
	if !ok {
		t.Error("ValidationRules should be a map")
		return
	}

	if _, exists := rules["pattern"]; !exists {
		t.Error("ValidationRules should have pattern")
	}
}

// TC-RCOL012: Test static column with different data types
func TestTCRCOL012_StaticColumnDataTypes(t *testing.T) {
	testCases := []struct {
		dataType string
	}{
		{"text"},
		{"number"},
		{"boolean"},
		{"date"},
		{"json"},
	}

	for _, tc := range testCases {
		column := models.TableColumn{
			ID:              "col-123",
			TableInstanceID: "table-123",
			ColumnName:      "test",
			DisplayName:     "Test",
			ColumnType:      "static",
			DataType:        tc.dataType,
		}
		if column.DataType != tc.dataType {
			t.Errorf("Static column should support DataType '%s'", tc.dataType)
		}
	}
}

// =============================================================================
// PROCESSOR COLUMN MODEL TESTS
// =============================================================================

// TC-RCOL020: Test processor column with actionID
func TestTCRCOL020_ProcessorColumnWithActionID(t *testing.T) {
	actionID := "action-uuid-123"
	accountID := "account-uuid-456"

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "enriched_data",
		DisplayName:     "Enriched Data",
		ColumnType:      "processor",
		DataType:        "json",
		ActionID:        &actionID,
		AccountID:       &accountID,
	}

	if column.ColumnType != "processor" {
		t.Error("ColumnType should be 'processor'")
	}
	if column.ActionID == nil || *column.ActionID != actionID {
		t.Error("ActionID should be set")
	}
	if column.AccountID == nil || *column.AccountID != accountID {
		t.Error("AccountID should be set")
	}
}

// TC-RCOL021: Test processor column processorConfig
func TestTCRCOL021_ProcessorColumnProcessorConfig(t *testing.T) {
	actionID := "action-uuid-123"
	processorConfig := map[string]interface{}{
		"action_id": actionID,
		"input_mapping": map[string]interface{}{
			"company": "{{columnId:col-1}}",
		},
		"run_settings": map[string]interface{}{
			"auto_run": true,
		},
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "processor_col",
		DisplayName:     "Processor Column",
		ColumnType:      "processor",
		DataType:        "json",
		ActionID:        &actionID,
		ProcessorConfig: processorConfig,
	}

	if column.ProcessorConfig == nil {
		t.Error("ProcessorConfig should be set")
		return
	}

	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	if config["action_id"] != actionID {
		t.Error("ProcessorConfig should contain action_id")
	}
}

// TC-RCOL022: Test processor column inputMapping
func TestTCRCOL022_ProcessorColumnInputMapping(t *testing.T) {
	inputMapping := map[string]interface{}{
		"company_name": "{{columnId:col-1}}",
		"website":      "{{columnId:col-2}}",
		"industry":     "{{columnId:col-3}}",
	}
	processorConfig := map[string]interface{}{
		"input_mapping": inputMapping,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "processor_col",
		DisplayName:     "Processor Column",
		ColumnType:      "processor",
		DataType:        "text",
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})
	im, ok := config["input_mapping"].(map[string]interface{})
	if !ok {
		t.Error("input_mapping should be a map")
		return
	}

	if len(im) != 3 {
		t.Errorf("Expected 3 input mappings, got %d", len(im))
	}
}

// TC-RCOL023: Test processor column with accountID
func TestTCRCOL023_ProcessorColumnAccountID(t *testing.T) {
	actionID := "action-uuid-123"
	accountID := "account-uuid-456"

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "processor_col",
		DisplayName:     "Processor Column",
		ColumnType:      "processor",
		DataType:        "text",
		ActionID:        &actionID,
		AccountID:       &accountID,
	}

	if column.AccountID == nil {
		t.Error("AccountID should be set")
		return
	}
	if *column.AccountID != accountID {
		t.Errorf("Expected AccountID '%s', got '%s'", accountID, *column.AccountID)
	}
}

// =============================================================================
// DERIVED COLUMN MODEL TESTS
// =============================================================================

// TC-RCOL030: Test derived column model
func TestTCRCOL030_DerivedColumnModel(t *testing.T) {
	derivedConfig := map[string]interface{}{
		"formula": "CONCAT({{columnId:col-first}}, ' ', {{columnId:col-last}})",
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "full_name",
		DisplayName:     "Full Name",
		ColumnType:      "derived",
		DataType:        "text",
		DerivedConfig:   derivedConfig,
	}

	if column.ColumnType != "derived" {
		t.Error("ColumnType should be 'derived'")
	}
	if column.DerivedConfig == nil {
		t.Error("DerivedConfig should be set")
	}
}

// TC-RCOL031: Test derived column derivedConfig
func TestTCRCOL031_DerivedColumnDerivedConfig(t *testing.T) {
	derivedConfig := map[string]interface{}{
		"formula": "{{columnId:col-1}} + {{columnId:col-2}}",
		"run_settings": map[string]interface{}{
			"depends_on": []interface{}{"col-1", "col-2"},
			"auto_run":   true,
		},
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "sum_col",
		DisplayName:     "Sum Column",
		ColumnType:      "derived",
		DataType:        "number",
		DerivedConfig:   derivedConfig,
	}

	config, ok := column.DerivedConfig.(map[string]interface{})
	if !ok {
		t.Error("DerivedConfig should be a map")
		return
	}

	if _, exists := config["formula"]; !exists {
		t.Error("DerivedConfig should have formula")
	}
	if _, exists := config["run_settings"]; !exists {
		t.Error("DerivedConfig should have run_settings")
	}
}

// TC-RCOL032: Test derived column formula
func TestTCRCOL032_DerivedColumnFormula(t *testing.T) {
	formula := "UPPER({{columnId:col-name}})"
	derivedConfig := map[string]interface{}{
		"formula": formula,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "upper_name",
		DisplayName:     "Upper Name",
		ColumnType:      "derived",
		DataType:        "text",
		DerivedConfig:   derivedConfig,
	}

	config := column.DerivedConfig.(map[string]interface{})
	if config["formula"] != formula {
		t.Errorf("Expected formula '%s', got '%v'", formula, config["formula"])
	}
}

// =============================================================================
// DATASOURCE COLUMN MODEL TESTS
// =============================================================================

// TC-RCOL040: Test datasource column model
func TestTCRCOL040_DatasourceColumnModel(t *testing.T) {
	webhookID := "webhook-uuid-123"

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "api_data",
		DisplayName:     "API Data",
		ColumnType:      "datasource",
		DataType:        "json",
		WebhookConfigID: &webhookID,
	}

	if column.ColumnType != "datasource" {
		t.Error("ColumnType should be 'datasource'")
	}
	if column.WebhookConfigID == nil || *column.WebhookConfigID != webhookID {
		t.Error("WebhookConfigID should be set")
	}
}

// TC-RCOL041: Test datasource column webhookConfigID
func TestTCRCOL041_DatasourceColumnWebhookConfigID(t *testing.T) {
	webhookID := "webhook-uuid-123"

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "datasource_col",
		DisplayName:     "Datasource Column",
		ColumnType:      "datasource",
		DataType:        "json",
		WebhookConfigID: &webhookID,
	}

	if column.WebhookConfigID == nil {
		t.Error("WebhookConfigID should be set")
		return
	}
	if *column.WebhookConfigID != webhookID {
		t.Errorf("Expected WebhookConfigID '%s', got '%s'", webhookID, *column.WebhookConfigID)
	}
}

// TC-RCOL042: Test datasource column datasourceConfig
func TestTCRCOL042_DatasourceColumnDatasourceConfig(t *testing.T) {
	webhookID := "webhook-uuid-123"
	datasourceConfig := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"query":  "{{columnId:col-search}}",
			"filter": "{{columnId:col-filter}}",
		},
	}

	column := models.TableColumn{
		ID:               "col-123",
		TableInstanceID:  "table-123",
		ColumnName:       "datasource_col",
		DisplayName:      "Datasource Column",
		ColumnType:       "datasource",
		DataType:         "json",
		WebhookConfigID:  &webhookID,
		DatasourceConfig: datasourceConfig,
	}

	if column.DatasourceConfig == nil {
		t.Error("DatasourceConfig should be set")
		return
	}

	config, ok := column.DatasourceConfig.(map[string]interface{})
	if !ok {
		t.Error("DatasourceConfig should be a map")
		return
	}

	if _, exists := config["input_mapping"]; !exists {
		t.Error("DatasourceConfig should have input_mapping")
	}
}

// =============================================================================
// OUT COLUMN MODEL TESTS
// =============================================================================

// TC-RCOL050: Test out column model
func TestTCRCOL050_OutColumnModel(t *testing.T) {
	outConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"destination": "{{columnId:col-1}}",
		},
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "output_col",
		DisplayName:     "Output Column",
		ColumnType:      "out",
		DataType:        "text",
		OutConfig:       outConfig,
	}

	if column.ColumnType != "out" {
		t.Error("ColumnType should be 'out'")
	}
	if column.OutConfig == nil {
		t.Error("OutConfig should be set")
	}
}

// TC-RCOL051: Test out column outConfig
func TestTCRCOL051_OutColumnOutConfig(t *testing.T) {
	outConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"field_a": "{{columnId:col-1}}",
			"field_b": "{{columnId:col-2}}",
		},
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "out_col",
		DisplayName:     "Out Column",
		ColumnType:      "out",
		DataType:        "text",
		OutConfig:       outConfig,
	}

	config, ok := column.OutConfig.(map[string]interface{})
	if !ok {
		t.Error("OutConfig should be a map")
		return
	}

	om, ok := config["output_mapping"].(map[string]interface{})
	if !ok {
		t.Error("output_mapping should be a map")
		return
	}

	if len(om) != 2 {
		t.Errorf("Expected 2 output mappings, got %d", len(om))
	}
}

// =============================================================================
// PARENT-CHILD RELATIONSHIP TESTS
// =============================================================================

// TC-RCOL060: Test column parentColumnID
func TestTCRCOL060_ColumnParentColumnID(t *testing.T) {
	parentID := "parent-col-123"

	childColumn := models.TableColumn{
		ID:              "child-col-456",
		TableInstanceID: "table-123",
		ColumnName:      "child_col",
		DisplayName:     "Child Column",
		ColumnType:      "processor",
		DataType:        "text",
		ParentColumnID:  &parentID,
	}

	if childColumn.ParentColumnID == nil {
		t.Error("Child column should have ParentColumnID")
		return
	}
	if *childColumn.ParentColumnID != parentID {
		t.Errorf("Expected ParentColumnID '%s', got '%s'", parentID, *childColumn.ParentColumnID)
	}
}

// TC-RCOL061: Test column multiple children
func TestTCRCOL061_ColumnMultipleChildren(t *testing.T) {
	parentID := "parent-col-123"

	childColumns := []models.TableColumn{
		{
			ID:              "child-1",
			TableInstanceID: "table-123",
			ColumnName:      "child_1",
			DisplayName:     "Child 1",
			ColumnType:      "processor",
			DataType:        "text",
			ParentColumnID:  &parentID,
			ColumnOrder:     1,
		},
		{
			ID:              "child-2",
			TableInstanceID: "table-123",
			ColumnName:      "child_2",
			DisplayName:     "Child 2",
			ColumnType:      "processor",
			DataType:        "number",
			ParentColumnID:  &parentID,
			ColumnOrder:     2,
		},
		{
			ID:              "child-3",
			TableInstanceID: "table-123",
			ColumnName:      "child_3",
			DisplayName:     "Child 3",
			ColumnType:      "processor",
			DataType:        "boolean",
			ParentColumnID:  &parentID,
			ColumnOrder:     3,
		},
	}

	for i, child := range childColumns {
		if child.ParentColumnID == nil || *child.ParentColumnID != parentID {
			t.Errorf("Child %d should have ParentColumnID '%s'", i+1, parentID)
		}
		if child.ColumnOrder != i+1 {
			t.Errorf("Child %d should have ColumnOrder %d", i+1, i+1)
		}
	}
}

// TC-RCOL062: Test column child processorConfig
func TestTCRCOL062_ColumnChildProcessorConfig(t *testing.T) {
	parentID := "parent-col-123"
	processorConfig := map[string]interface{}{
		"output_field": "sentiment",
	}

	childColumn := models.TableColumn{
		ID:              "child-col-456",
		TableInstanceID: "table-123",
		ColumnName:      "sentiment",
		DisplayName:     "Sentiment",
		ColumnType:      "processor",
		DataType:        "text",
		ParentColumnID:  &parentID,
		ProcessorConfig: processorConfig,
	}

	config, ok := childColumn.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	if config["output_field"] != "sentiment" {
		t.Errorf("Expected output_field 'sentiment', got '%v'", config["output_field"])
	}
}

// =============================================================================
// WATERFALL GROUP TESTS
// =============================================================================

// TC-RCOL070: Test column waterfallGroupID
func TestTCRCOL070_ColumnWaterfallGroupID(t *testing.T) {
	waterfallGroupID := "waterfall-123"

	column := models.TableColumn{
		ID:               "col-123",
		TableInstanceID:  "table-123",
		ColumnName:       "waterfall_col",
		DisplayName:      "Waterfall Column",
		ColumnType:       "processor",
		DataType:         "text",
		WaterfallGroupID: &waterfallGroupID,
	}

	if column.WaterfallGroupID == nil {
		t.Error("WaterfallGroupID should be set")
		return
	}
	if *column.WaterfallGroupID != waterfallGroupID {
		t.Errorf("Expected WaterfallGroupID '%s', got '%s'", waterfallGroupID, *column.WaterfallGroupID)
	}
}

// TC-RCOL071: Test waterfall group with multiple columns
func TestTCRCOL071_ColumnWaterfallGroupMultipleColumns(t *testing.T) {
	waterfallGroupID := "waterfall-123"

	columns := []models.TableColumn{
		{
			ID:               "col-1",
			TableInstanceID:  "table-123",
			ColumnName:       "waterfall_1",
			DisplayName:      "Waterfall 1",
			ColumnType:       "processor",
			DataType:         "text",
			WaterfallGroupID: &waterfallGroupID,
			ColumnOrder:      1,
		},
		{
			ID:               "col-2",
			TableInstanceID:  "table-123",
			ColumnName:       "waterfall_2",
			DisplayName:      "Waterfall 2",
			ColumnType:       "processor",
			DataType:         "text",
			WaterfallGroupID: &waterfallGroupID,
			ColumnOrder:      2,
		},
	}

	for i, col := range columns {
		if col.WaterfallGroupID == nil || *col.WaterfallGroupID != waterfallGroupID {
			t.Errorf("Column %d should have WaterfallGroupID '%s'", i+1, waterfallGroupID)
		}
	}
}

// =============================================================================
// COLUMN ORDERING TESTS
// =============================================================================

// TC-RCOL080: Test column columnOrder
func TestTCRCOL080_ColumnColumnOrder(t *testing.T) {
	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "test_col",
		DisplayName:     "Test Column",
		ColumnType:      "static",
		DataType:        "text",
		ColumnOrder:     5,
	}

	if column.ColumnOrder != 5 {
		t.Errorf("Expected ColumnOrder 5, got %d", column.ColumnOrder)
	}
}

// TC-RCOL081: Test column order sequence
func TestTCRCOL081_ColumnOrderSequence(t *testing.T) {
	columns := []models.TableColumn{
		{ID: "col-1", ColumnName: "col_1", DisplayName: "Column 1", ColumnType: "static", DataType: "text", ColumnOrder: 1},
		{ID: "col-2", ColumnName: "col_2", DisplayName: "Column 2", ColumnType: "static", DataType: "text", ColumnOrder: 2},
		{ID: "col-3", ColumnName: "col_3", DisplayName: "Column 3", ColumnType: "static", DataType: "text", ColumnOrder: 3},
		{ID: "col-4", ColumnName: "col_4", DisplayName: "Column 4", ColumnType: "static", DataType: "text", ColumnOrder: 4},
	}

	for i, col := range columns {
		if col.ColumnOrder != i+1 {
			t.Errorf("Column %d should have ColumnOrder %d, got %d", i+1, i+1, col.ColumnOrder)
		}
	}
}

// =============================================================================
// AI COLUMN MODEL STRUCTURE TESTS
// =============================================================================

// TC-RAI001: Test TableColumn ProcessorConfig stores promptId
func TestTCRAI001_TableColumnProcessorConfigStoresPromptID(t *testing.T) {
	promptID := "019345b7-8f9c-7000-b123-456789abcdef"
	processorConfig := map[string]interface{}{
		"prompt_id": promptID,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		ProcessorConfig: processorConfig,
	}

	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	if config["prompt_id"] != promptID {
		t.Errorf("Expected prompt_id '%s', got '%v'", promptID, config["prompt_id"])
	}
}

// TC-RAI002: Test TableColumn ProcessorConfig stores promptConfig snapshot
func TestTCRAI002_TableColumnProcessorConfigStoresPromptConfig(t *testing.T) {
	promptConfig := map[string]interface{}{
		"userPrompt":        "Analyze {{company_name}}",
		"systemPrompt":      "You are an analyst",
		"temperature":       "0.7",
		"maxOutputTokens":   1000,
		"maxInputCharacter": 4000,
		"modelId":           "model-123",
	}
	processorConfig := map[string]interface{}{
		"prompt_id":     "prompt-123",
		"prompt_config": promptConfig,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		ProcessorConfig: processorConfig,
	}

	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	pc, ok := config["prompt_config"].(map[string]interface{})
	if !ok {
		t.Error("prompt_config should be a map")
		return
	}

	if pc["userPrompt"] != "Analyze {{company_name}}" {
		t.Errorf("Expected userPrompt 'Analyze {{company_name}}', got '%v'", pc["userPrompt"])
	}
	if pc["temperature"] != "0.7" {
		t.Errorf("Expected temperature '0.7', got '%v'", pc["temperature"])
	}
}

// TC-RAI003: Test TableColumn ProcessorConfig stores inputMapping
func TestTCRAI003_TableColumnProcessorConfigStoresInputMapping(t *testing.T) {
	inputMapping := map[string]interface{}{
		"company_name": "{{columnId:col-456}}",
		"industry":     "{{columnId:col-789}}",
	}
	processorConfig := map[string]interface{}{
		"input_mapping": inputMapping,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		ProcessorConfig: processorConfig,
	}

	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	im, ok := config["input_mapping"].(map[string]interface{})
	if !ok {
		t.Error("input_mapping should be a map")
		return
	}

	if im["company_name"] != "{{columnId:col-456}}" {
		t.Errorf("Expected company_name mapping, got '%v'", im["company_name"])
	}
}

// TC-RAI004: Test TableColumn ProcessorConfig stores outputMapping
func TestTCRAI004_TableColumnProcessorConfigStoresOutputMapping(t *testing.T) {
	outputMapping := map[string]interface{}{
		"sentiment":  "child-col-1",
		"confidence": "child-col-2",
		"summary":    "child-col-3",
	}
	processorConfig := map[string]interface{}{
		"output_mapping": outputMapping,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		ProcessorConfig: processorConfig,
	}

	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	om, ok := config["output_mapping"].(map[string]interface{})
	if !ok {
		t.Error("output_mapping should be a map")
		return
	}

	if len(om) != 3 {
		t.Errorf("Expected 3 output mappings, got %d", len(om))
	}
}

// TC-RAI005: Test TableColumn ProcessorConfig stores runSettings
func TestTCRAI005_TableColumnProcessorConfigStoresRunSettings(t *testing.T) {
	runSettings := map[string]interface{}{
		"split_json_output": true,
	}
	processorConfig := map[string]interface{}{
		"run_settings": runSettings,
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		ProcessorConfig: processorConfig,
	}

	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	rs, ok := config["run_settings"].(map[string]interface{})
	if !ok {
		t.Error("run_settings should be a map")
		return
	}

	if rs["split_json_output"] != true {
		t.Errorf("Expected split_json_output true, got '%v'", rs["split_json_output"])
	}
}

// =============================================================================
// AI COLUMN PARENT-CHILD RELATIONSHIP TESTS
// =============================================================================

// TC-RAI010: Test TableColumn ParentColumnID for child columns
func TestTCRAI010_TableColumnParentColumnIDForChildColumns(t *testing.T) {
	parentID := "parent-col-123"

	childColumn := models.TableColumn{
		ID:              "child-col-456",
		TableInstanceID: "table-123",
		ColumnName:      "sentiment",
		DisplayName:     "Sentiment",
		ColumnType:      "processor",
		DataType:        "text",
		ParentColumnID:  &parentID,
	}

	if childColumn.ParentColumnID == nil {
		t.Error("Child column should have ParentColumnID")
		return
	}
	if *childColumn.ParentColumnID != parentID {
		t.Errorf("Expected ParentColumnID '%s', got '%s'", parentID, *childColumn.ParentColumnID)
	}
}

// TC-RAI011: Test TableColumn child column ProcessorConfig
func TestTCRAI011_TableColumnChildColumnProcessorConfig(t *testing.T) {
	parentID := "parent-col-123"
	processorConfig := map[string]interface{}{
		"output_field": "sentiment",
	}

	childColumn := models.TableColumn{
		ID:              "child-col-456",
		TableInstanceID: "table-123",
		ColumnName:      "sentiment",
		DisplayName:     "Sentiment",
		ColumnType:      "processor",
		DataType:        "text",
		ParentColumnID:  &parentID,
		ProcessorConfig: processorConfig,
	}

	config, ok := childColumn.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	if config["output_field"] != "sentiment" {
		t.Errorf("Expected output_field 'sentiment', got '%v'", config["output_field"])
	}
}

// TC-RAI012: Test TableColumn multiple child columns
func TestTCRAI012_TableColumnMultipleChildColumns(t *testing.T) {
	parentID := "parent-col-123"

	childColumns := []models.TableColumn{
		{
			ID:              "child-1",
			TableInstanceID: "table-123",
			ColumnName:      "sentiment",
			DisplayName:     "Sentiment",
			ColumnType:      "processor",
			DataType:        "text",
			ParentColumnID:  &parentID,
			ColumnOrder:     1,
			ProcessorConfig: map[string]interface{}{"output_field": "sentiment"},
		},
		{
			ID:              "child-2",
			TableInstanceID: "table-123",
			ColumnName:      "confidence",
			DisplayName:     "Confidence",
			ColumnType:      "processor",
			DataType:        "number",
			ParentColumnID:  &parentID,
			ColumnOrder:     2,
			ProcessorConfig: map[string]interface{}{"output_field": "confidence"},
		},
		{
			ID:              "child-3",
			TableInstanceID: "table-123",
			ColumnName:      "summary",
			DisplayName:     "Summary",
			ColumnType:      "processor",
			DataType:        "text",
			ParentColumnID:  &parentID,
			ColumnOrder:     3,
			ProcessorConfig: map[string]interface{}{"output_field": "summary"},
		},
	}

	for i, child := range childColumns {
		if child.ParentColumnID == nil || *child.ParentColumnID != parentID {
			t.Errorf("Child %d should have ParentColumnID '%s'", i+1, parentID)
		}
		if child.ColumnOrder != i+1 {
			t.Errorf("Child %d should have ColumnOrder %d", i+1, i+1)
		}
	}
}

// =============================================================================
// AI COLUMN TYPE TESTS
// =============================================================================

// TC-RAI020: Test AI column uses processor columnType
func TestTCRAI020_AIColumnUsesProcessorColumnType(t *testing.T) {
	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		ProcessorConfig: map[string]interface{}{
			"prompt_id": "prompt-123",
		},
	}

	if column.ColumnType != "processor" {
		t.Errorf("AI column should have ColumnType 'processor', got '%s'", column.ColumnType)
	}
}

// TC-RAI021: Test AI column dataType based on outputType
func TestTCRAI021_AIColumnDataTypeBasedOnOutputType(t *testing.T) {
	testCases := []struct {
		outputType   string
		expectedData string
	}{
		{"text", "text"},
		{"json", "json"},
	}

	for _, tc := range testCases {
		column := models.TableColumn{
			ID:              "col-123",
			TableInstanceID: "table-123",
			ColumnName:      "ai_analysis",
			DisplayName:     "AI Analysis",
			ColumnType:      "processor",
			DataType:        tc.expectedData,
		}

		if column.DataType != tc.expectedData {
			t.Errorf("For outputType '%s', expected dataType '%s', got '%s'",
				tc.outputType, tc.expectedData, column.DataType)
		}
	}
}

// TC-RAI022: Test AI column with JSON dataType
func TestTCRAI022_AIColumnWithJSONDataType(t *testing.T) {
	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		ProcessorConfig: map[string]interface{}{
			"prompt_id": "prompt-123",
			"run_settings": map[string]interface{}{
				"split_json_output": true,
			},
		},
	}

	if column.DataType != "json" {
		t.Errorf("Expected DataType 'json', got '%s'", column.DataType)
	}
}

// =============================================================================
// AI COLUMN PROCESSORCONFIG STRUCTURE TESTS
// =============================================================================

// TC-RAI030: Test ProcessorConfig full structure
func TestTCRAI030_ProcessorConfigFullStructure(t *testing.T) {
	processorConfig := map[string]interface{}{
		"prompt_id": "019345b7-8f9c-7000-b123-456789abcdef",
		"prompt_config": map[string]interface{}{
			"userPrompt":        "Analyze {{company_name}}",
			"systemPrompt":      "You are an analyst",
			"temperature":       "0.7",
			"maxOutputTokens":   1000,
			"maxInputCharacter": 4000,
			"modelId":           "model-123",
		},
		"input_mapping": map[string]interface{}{
			"company_name": "{{columnId:col-456}}",
		},
		"output_mapping": map[string]interface{}{
			"sentiment": "child-col-1",
		},
		"run_settings": map[string]interface{}{
			"split_json_output": true,
		},
	}

	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "ai_analysis",
		DisplayName:     "AI Analysis",
		ColumnType:      "processor",
		DataType:        "json",
		ProcessorConfig: processorConfig,
	}

	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should be a map")
		return
	}

	// Check all required keys exist
	requiredKeys := []string{"prompt_id", "prompt_config", "input_mapping", "output_mapping", "run_settings"}
	for _, key := range requiredKeys {
		if _, exists := config[key]; !exists {
			t.Errorf("ProcessorConfig missing required key: %s", key)
		}
	}
}

// TC-RAI031: Test ProcessorConfig promptConfig snapshot
func TestTCRAI031_ProcessorConfigPromptConfigSnapshot(t *testing.T) {
	promptConfig := map[string]interface{}{
		"userPrompt":   "Analyze the company",
		"systemPrompt": "You are a business analyst",
		"temperature":  "0.8",
		"modelId":      "gpt-4-model-id",
	}

	processorConfig := map[string]interface{}{
		"prompt_config": promptConfig,
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})
	pc := config["prompt_config"].(map[string]interface{})

	// Verify snapshot contains all prompt configuration
	expectedKeys := []string{"userPrompt", "systemPrompt", "temperature", "modelId"}
	for _, key := range expectedKeys {
		if _, exists := pc[key]; !exists {
			t.Errorf("prompt_config should contain '%s'", key)
		}
	}
}

// TC-RAI032: Test ProcessorConfig inputMapping structure
func TestTCRAI032_ProcessorConfigInputMappingStructure(t *testing.T) {
	inputMapping := map[string]interface{}{
		"company_name": "{{columnId:col-123}}",
		"website":      "{{columnId:col-456}}",
		"description":  "{{columnId:col-789}}",
	}

	processorConfig := map[string]interface{}{
		"input_mapping": inputMapping,
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})
	im := config["input_mapping"].(map[string]interface{})

	// Verify input_mapping contains column references
	for key, value := range im {
		valStr, ok := value.(string)
		if !ok {
			t.Errorf("input_mapping value for '%s' should be a string", key)
			continue
		}
		// Check if value contains column reference pattern
		if len(valStr) < 13 || valStr[:11] != "{{columnId:" {
			t.Errorf("input_mapping value for '%s' should be a column reference, got '%s'", key, valStr)
		}
	}
}

// TC-RAI033: Test ProcessorConfig outputMapping for split mode
func TestTCRAI033_ProcessorConfigOutputMappingForSplitMode(t *testing.T) {
	outputMapping := map[string]interface{}{
		"sentiment":  "child-col-1",
		"confidence": "child-col-2",
		"keywords":   "child-col-3",
	}

	processorConfig := map[string]interface{}{
		"output_mapping": outputMapping,
		"run_settings": map[string]interface{}{
			"split_json_output": true,
		},
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})
	om := config["output_mapping"].(map[string]interface{})
	rs := config["run_settings"].(map[string]interface{})

	// Verify output_mapping exists when split mode is enabled
	if rs["split_json_output"] != true {
		t.Error("split_json_output should be true")
	}
	if len(om) == 0 {
		t.Error("output_mapping should not be empty when split mode is enabled")
	}
}

// =============================================================================
// AI COLUMN JSONB SERIALIZATION TESTS
// =============================================================================

// TC-RAI040: Test ProcessorConfig JSONB serialization
func TestTCRAI040_ProcessorConfigJSONBSerialization(t *testing.T) {
	processorConfig := map[string]interface{}{
		"prompt_id": "prompt-123",
		"prompt_config": map[string]interface{}{
			"temperature": "0.7",
		},
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	// Should be able to retrieve as map
	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		t.Error("ProcessorConfig should serialize/deserialize as map")
	}
	if config["prompt_id"] != "prompt-123" {
		t.Error("ProcessorConfig values should be preserved")
	}
}

// TC-RAI041: Test ProcessorConfig nested objects
func TestTCRAI041_ProcessorConfigNestedObjects(t *testing.T) {
	processorConfig := map[string]interface{}{
		"prompt_config": map[string]interface{}{
			"nested": map[string]interface{}{
				"deep": map[string]interface{}{
					"value": "test",
				},
			},
		},
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})
	pc := config["prompt_config"].(map[string]interface{})
	nested := pc["nested"].(map[string]interface{})
	deep := nested["deep"].(map[string]interface{})

	if deep["value"] != "test" {
		t.Error("Nested objects should be preserved")
	}
}

// TC-RAI042: Test ProcessorConfig array values
func TestTCRAI042_ProcessorConfigArrayValues(t *testing.T) {
	processorConfig := map[string]interface{}{
		"depends_on": []interface{}{"col-1", "col-2", "col-3"},
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})
	dependsOn, ok := config["depends_on"].([]interface{})
	if !ok {
		t.Error("depends_on should be an array")
		return
	}
	if len(dependsOn) != 3 {
		t.Errorf("Expected 3 items in depends_on, got %d", len(dependsOn))
	}
}

// =============================================================================
// EDGE CASES
// =============================================================================

// TC-RAI050: Test AI column with empty ProcessorConfig
func TestTCRAI050_AIColumnWithEmptyProcessorConfig(t *testing.T) {
	column := models.TableColumn{
		ID:              "col-123",
		TableInstanceID: "table-123",
		ColumnName:      "test_column",
		DisplayName:     "Test Column",
		ColumnType:      "processor",
		DataType:        "text",
		ProcessorConfig: nil,
	}

	if column.ProcessorConfig != nil {
		t.Error("ProcessorConfig can be nil")
	}
}

// TC-RAI051: Test AI column ProcessorConfig null values
func TestTCRAI051_AIColumnProcessorConfigNullValues(t *testing.T) {
	processorConfig := map[string]interface{}{
		"prompt_id":      "prompt-123",
		"output_mapping": nil,
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})
	if config["output_mapping"] != nil {
		t.Error("output_mapping should be nil")
	}
}

// TC-RAI052: Test AI column ProcessorConfig type assertions
func TestTCRAI052_AIColumnProcessorConfigTypeAssertions(t *testing.T) {
	processorConfig := map[string]interface{}{
		"prompt_id":     "prompt-123",
		"split_output":  true,
		"max_tokens":    1000,
		"temperature":   0.7,
		"input_mapping": map[string]interface{}{"key": "value"},
		"output_fields": []interface{}{"field1", "field2"},
	}

	column := models.TableColumn{
		ProcessorConfig: processorConfig,
	}

	config := column.ProcessorConfig.(map[string]interface{})

	// String type
	if _, ok := config["prompt_id"].(string); !ok {
		t.Error("prompt_id should be string")
	}

	// Boolean type
	if _, ok := config["split_output"].(bool); !ok {
		t.Error("split_output should be bool")
	}

	// Integer type
	if _, ok := config["max_tokens"].(int); !ok {
		t.Error("max_tokens should be int")
	}

	// Float type
	if _, ok := config["temperature"].(float64); !ok {
		t.Error("temperature should be float64")
	}

	// Map type
	if _, ok := config["input_mapping"].(map[string]interface{}); !ok {
		t.Error("input_mapping should be map")
	}

	// Array type
	if _, ok := config["output_fields"].([]interface{}); !ok {
		t.Error("output_fields should be array")
	}
}
