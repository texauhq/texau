package data

import (
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_TableOperations runs all table-related data validation tests
// Usage: go test -v -run TestAll_TableOperations
func TestAll_TableOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		{"TC-041: TableInstance Model Structure", TestTC041_TableInstanceModelStructure},
		{"TC-042: TableInstance Required Fields", TestTC042_TableInstanceRequiredFields},
		{"TC-043: TableInstance JSONB Fields", TestTC043_TableInstanceJSONBFields},
		{"TC-044: TableInstance IsPreview Flag", TestTC044_TableInstanceIsPreviewFlag},
		{"TC-045: TableInstance Credit Cost", TestTC045_TableInstanceCreditCost},
		{"TC-046: TableColumn Model Structure", TestTC046_TableColumnModelStructure},
		{"TC-047: TableColumn Types", TestTC047_TableColumnTypes},
		{"TC-048: TableColumn Data Types", TestTC048_TableColumnDataTypes},
		{"TC-049: TableColumn Visibility Flags", TestTC049_TableColumnVisibilityFlags},
		{"TC-050: TableColumn Order", TestTC050_TableColumnOrder},
		{"TC-051: TableRow Model Structure", TestTC051_TableRowModelStructure},
		{"TC-052: TableRow Execution Tracking", TestTC052_TableRowExecutionTracking},
		{"TC-053: TableRow Version Control", TestTC053_TableRowVersionControl},
		{"TC-054: CellData Model Structure", TestTC054_CellDataModelStructure},
		{"TC-055: CellData Value Types", TestTC055_CellDataValueTypes},
		{"TC-056: CellData Processing Status", TestTC056_CellDataProcessingStatus},
		{"TC-057: CellData Error Handling", TestTC057_CellDataErrorHandling},
		{"TC-058: CellData Completed Status", TestTC058_CellDataCompletedStatus},
		{"TC-059: CellData Waterfall Execution", TestTC059_CellDataWaterfallExecution},
		{"TC-060: Table Relationships", TestTC060_TableRelationships},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// TC-041: Test TableInstance model structure
func TestTC041_TableInstanceModelStructure(t *testing.T) {
	table := models.TableInstance{
		ID:          "table-123",
		WorkspaceID: "workspace-123",
		Name:        "Test Table",
		IsActive:    false,
		IsPreview:   false,
	}

	if table.ID != "table-123" {
		t.Errorf("Expected ID 'table-123', got '%s'", table.ID)
	}
	if table.WorkspaceID != "workspace-123" {
		t.Errorf("Expected WorkspaceID 'workspace-123', got '%s'", table.WorkspaceID)
	}
	if table.Name != "Test Table" {
		t.Errorf("Expected Name 'Test Table', got '%s'", table.Name)
	}
	if table.IsActive {
		t.Error("Expected IsActive to be false by default")
	}
	if table.IsPreview {
		t.Error("Expected IsPreview to be false")
	}
}

// TC-042: Test TableInstance required fields
func TestTC042_TableInstanceRequiredFields(t *testing.T) {
	table := models.TableInstance{
		WorkspaceID: "workspace-123",
		Name:        "Required Table",
	}

	if table.WorkspaceID == "" {
		t.Error("WorkspaceID should be required and not empty")
	}
	if table.Name == "" {
		t.Error("Name should be required and not empty")
	}
}

// TC-043: Test TableInstance JSONB fields
func TestTC043_TableInstanceJSONBFields(t *testing.T) {
	settings := models.JSONB{"autoRefresh": true, "pageSize": 50}
	graphStructure := models.JSONB{"nodes": []string{"node1", "node2"}}
	columnMapping := models.JSONB{"col1": "field1"}

	table := models.TableInstance{
		WorkspaceID:    "workspace-123",
		Name:           "JSONB Table",
		Settings:       settings,
		GraphStructure: graphStructure,
		ColumnMapping:  columnMapping,
	}

	if table.Settings == nil {
		t.Error("Settings should be settable")
	}
	if table.GraphStructure == nil {
		t.Error("GraphStructure should be settable")
	}
	if table.ColumnMapping == nil {
		t.Error("ColumnMapping should be settable")
	}

	if table.Settings["autoRefresh"] != true {
		t.Error("Settings should contain autoRefresh value")
	}
}

// TC-044: Test TableInstance IsPreview flag
func TestTC044_TableInstanceIsPreviewFlag(t *testing.T) {
	// Regular table
	regularTable := models.TableInstance{
		WorkspaceID: "workspace-123",
		Name:        "Regular Table",
		IsPreview:   false,
	}

	if regularTable.IsPreview {
		t.Error("Regular table should have IsPreview set to false")
	}

	// Preview table
	previewTable := models.TableInstance{
		WorkspaceID: "workspace-123",
		Name:        "Preview Table",
		IsPreview:   true,
	}

	if !previewTable.IsPreview {
		t.Error("Preview table should have IsPreview set to true")
	}
}

// TC-045: Test TableInstance credit cost estimate
func TestTC045_TableInstanceCreditCost(t *testing.T) {
	table := models.TableInstance{
		WorkspaceID:        "workspace-123",
		Name:               "Cost Table",
		CreditCostEstimate: 100,
	}

	if table.CreditCostEstimate != 100 {
		t.Errorf("Expected CreditCostEstimate 100, got %d", table.CreditCostEstimate)
	}

	// Test default value
	defaultTable := models.TableInstance{
		WorkspaceID: "workspace-123",
		Name:        "Default Cost Table",
	}

	if defaultTable.CreditCostEstimate != 0 {
		t.Errorf("Expected default CreditCostEstimate 0, got %d", defaultTable.CreditCostEstimate)
	}
}

// TC-046: Test TableColumn model structure
func TestTC046_TableColumnModelStructure(t *testing.T) {
	column := models.TableColumn{
		ID:              "column-123",
		TableInstanceID: "table-123",
		ColumnName:      "email",
		DisplayName:     "Email Address",
		ColumnType:      "input",
		DataType:        "text",
		ColumnOrder:     1,
		IsVisible:       true,
	}

	if column.ID != "column-123" {
		t.Errorf("Expected ID 'column-123', got '%s'", column.ID)
	}
	if column.TableInstanceID != "table-123" {
		t.Errorf("Expected TableInstanceID 'table-123', got '%s'", column.TableInstanceID)
	}
	if column.ColumnName != "email" {
		t.Errorf("Expected ColumnName 'email', got '%s'", column.ColumnName)
	}
	if column.DisplayName != "Email Address" {
		t.Errorf("Expected DisplayName 'Email Address', got '%s'", column.DisplayName)
	}
	if column.ColumnType != "input" {
		t.Errorf("Expected ColumnType 'input', got '%s'", column.ColumnType)
	}
}

// TC-047: Test TableColumn types
func TestTC047_TableColumnTypes(t *testing.T) {
	columnTypes := []string{"input", "action", "derived", "datasource", "output", "response"}

	for i, colType := range columnTypes {
		column := models.TableColumn{
			TableInstanceID: "table-123",
			ColumnName:      "col" + string(rune(i)),
			DisplayName:     "Column " + string(rune(i)),
			ColumnType:      colType,
			DataType:        "text",
		}

		if column.ColumnType != colType {
			t.Errorf("Expected ColumnType '%s', got '%s'", colType, column.ColumnType)
		}
	}
}

// TC-048: Test TableColumn data types
func TestTC048_TableColumnDataTypes(t *testing.T) {
	dataTypes := []string{"text", "number", "boolean", "date", "json"}

	for _, dataType := range dataTypes {
		column := models.TableColumn{
			TableInstanceID: "table-123",
			ColumnName:      "test_column",
			DisplayName:     "Test Column",
			ColumnType:      "input",
			DataType:        dataType,
		}

		if column.DataType != dataType {
			t.Errorf("Expected DataType '%s', got '%s'", dataType, column.DataType)
		}
	}
}

// TC-049: Test TableColumn visibility flags
func TestTC049_TableColumnVisibilityFlags(t *testing.T) {
	visibleColumn := models.TableColumn{
		TableInstanceID:   "table-123",
		ColumnName:        "visible_col",
		DisplayName:       "Visible Column",
		ColumnType:        "input",
		IsVisible:         true,
		IsHiddenByDefault: false,
	}

	if !visibleColumn.IsVisible {
		t.Error("Visible column should have IsVisible set to true")
	}
	if visibleColumn.IsHiddenByDefault {
		t.Error("Visible column should have IsHiddenByDefault set to false")
	}

	hiddenColumn := models.TableColumn{
		TableInstanceID:   "table-123",
		ColumnName:        "hidden_col",
		DisplayName:       "Hidden Column",
		ColumnType:        "derived",
		IsVisible:         true,
		IsHiddenByDefault: true,
	}

	if !hiddenColumn.IsVisible {
		t.Error("Hidden column should still be visible")
	}
	if !hiddenColumn.IsHiddenByDefault {
		t.Error("Hidden column should have IsHiddenByDefault set to true")
	}
}

// TC-050: Test TableColumn order
func TestTC050_TableColumnOrder(t *testing.T) {
	columns := []models.TableColumn{
		{ColumnName: "col1", ColumnOrder: 1},
		{ColumnName: "col2", ColumnOrder: 2},
		{ColumnName: "col3", ColumnOrder: 3},
	}

	for i, column := range columns {
		if column.ColumnOrder != i+1 {
			t.Errorf("Expected ColumnOrder %d, got %d", i+1, column.ColumnOrder)
		}
	}
}

// TC-051: Test TableRow model structure
func TestTC051_TableRowModelStructure(t *testing.T) {
	row := models.TableRow{
		ID:              "row-123",
		TableInstanceID: "table-123",
		Version:         1,
		ExecutionCount:  0,
	}

	if row.ID != "row-123" {
		t.Errorf("Expected ID 'row-123', got '%s'", row.ID)
	}
	if row.TableInstanceID != "table-123" {
		t.Errorf("Expected TableInstanceID 'table-123', got '%s'", row.TableInstanceID)
	}
	if row.Version != 1 {
		t.Errorf("Expected Version 1, got %d", row.Version)
	}
	if row.ExecutionCount != 0 {
		t.Errorf("Expected ExecutionCount 0, got %d", row.ExecutionCount)
	}
}

// TC-052: Test TableRow execution tracking
func TestTC052_TableRowExecutionTracking(t *testing.T) {
	executionTime := time.Now()

	row := models.TableRow{
		ID:              "row-123",
		TableInstanceID: "table-123",
		ExecutionCount:  3,
		LastExecutionAt: &executionTime,
	}

	if row.ExecutionCount != 3 {
		t.Errorf("Expected ExecutionCount 3, got %d", row.ExecutionCount)
	}
	if row.LastExecutionAt == nil {
		t.Error("LastExecutionAt should be set")
	}
	if row.LastExecutionAt.IsZero() {
		t.Error("LastExecutionAt should have a valid timestamp")
	}
}

// TC-053: Test TableRow version control
func TestTC053_TableRowVersionControl(t *testing.T) {
	// New row - version 1
	newRow := models.TableRow{
		ID:              "row-new",
		TableInstanceID: "table-123",
		Version:         1,
	}

	if newRow.Version != 1 {
		t.Errorf("New row should have Version 1, got %d", newRow.Version)
	}

	// Updated row - version 2
	updatedRow := models.TableRow{
		ID:              "row-updated",
		TableInstanceID: "table-123",
		Version:         2,
	}

	if updatedRow.Version != 2 {
		t.Errorf("Updated row should have Version 2, got %d", updatedRow.Version)
	}
}

// TC-054: Test CellData model structure
func TestTC054_CellDataModelStructure(t *testing.T) {
	cell := models.CellData{
		ID:               "cell-123",
		RowID:            "row-123",
		ColumnID:         "column-123",
		ProcessingStatus: "idle",
	}

	if cell.ID != "cell-123" {
		t.Errorf("Expected ID 'cell-123', got '%s'", cell.ID)
	}
	if cell.RowID != "row-123" {
		t.Errorf("Expected RowID 'row-123', got '%s'", cell.RowID)
	}
	if cell.ColumnID != "column-123" {
		t.Errorf("Expected ColumnID 'column-123', got '%s'", cell.ColumnID)
	}
	if cell.ProcessingStatus != "idle" {
		t.Errorf("Expected ProcessingStatus 'idle', got '%s'", cell.ProcessingStatus)
	}
}

// TC-055: Test CellData value types
func TestTC055_CellDataValueTypes(t *testing.T) {
	textValue := "Hello World"
	boolValue := true
	dateValue := time.Now()
	jsonValue := map[string]interface{}{"key": "value"}

	// Text value
	textCell := models.CellData{
		RowID:            "row-123",
		ColumnID:         "column-text",
		ValueText:        &textValue,
		ProcessingStatus: "completed",
	}

	if textCell.ValueText == nil || *textCell.ValueText != textValue {
		t.Error("ValueText should be set correctly")
	}

	// Boolean value
	boolCell := models.CellData{
		RowID:            "row-123",
		ColumnID:         "column-bool",
		ValueBoolean:     &boolValue,
		ProcessingStatus: "completed",
	}

	if boolCell.ValueBoolean == nil || *boolCell.ValueBoolean != boolValue {
		t.Error("ValueBoolean should be set correctly")
	}

	// Date value
	dateCell := models.CellData{
		RowID:            "row-123",
		ColumnID:         "column-date",
		ValueDate:        &dateValue,
		ProcessingStatus: "completed",
	}

	if dateCell.ValueDate == nil {
		t.Error("ValueDate should be set")
	}

	// JSON value
	jsonCell := models.CellData{
		RowID:            "row-123",
		ColumnID:         "column-json",
		ValueJson:        jsonValue,
		ProcessingStatus: "completed",
	}

	if jsonCell.ValueJson == nil {
		t.Error("ValueJson should be set")
	}
}

// TC-056: Test CellData processing status
func TestTC056_CellDataProcessingStatus(t *testing.T) {
	statuses := []string{"idle", "processing", "completed", "failed", "queued"}

	for _, status := range statuses {
		cell := models.CellData{
			RowID:            "row-123",
			ColumnID:         "column-123",
			ProcessingStatus: status,
		}

		if cell.ProcessingStatus != status {
			t.Errorf("Expected ProcessingStatus '%s', got '%s'", status, cell.ProcessingStatus)
		}
	}
}

// TC-057: Test CellData error handling
func TestTC057_CellDataErrorHandling(t *testing.T) {
	errorMsg := "Failed to process data"
	userErrorMsg := "Please check your input"

	cell := models.CellData{
		RowID:            "row-123",
		ColumnID:         "column-123",
		ProcessingStatus: "failed",
		ErrorMessage:     &errorMsg,
		UserErrorMessage: &userErrorMsg,
	}

	if cell.ErrorMessage == nil {
		t.Error("ErrorMessage should be set for failed cell")
	}
	if *cell.ErrorMessage != errorMsg {
		t.Errorf("Expected ErrorMessage '%s', got '%s'", errorMsg, *cell.ErrorMessage)
	}
	if cell.UserErrorMessage == nil {
		t.Error("UserErrorMessage should be set")
	}
	if *cell.UserErrorMessage != userErrorMsg {
		t.Errorf("Expected UserErrorMessage '%s', got '%s'", userErrorMsg, *cell.UserErrorMessage)
	}
}

// TC-058: Test CellData completed status
func TestTC058_CellDataCompletedStatus(t *testing.T) {
	cell := models.CellData{
		RowID:            "row-123",
		ColumnID:         "column-123",
		ProcessingStatus: "completed",
	}

	if cell.ProcessingStatus != "completed" {
		t.Errorf("Expected ProcessingStatus completed, got %s", cell.ProcessingStatus)
	}

	// Default status can be set to idle
	defaultCell := models.CellData{
		RowID:            "row-123",
		ColumnID:         "column-123",
		ProcessingStatus: "idle",
	}

	if defaultCell.ProcessingStatus != "idle" {
		t.Errorf("Expected default ProcessingStatus idle, got %s", defaultCell.ProcessingStatus)
	}
}

// TC-059: Test CellData waterfall execution
func TestTC059_CellDataWaterfallExecution(t *testing.T) {
	providerID := "provider-123"
	waterfallLog := []map[string]interface{}{
		{"provider": "provider1", "status": "failed"},
		{"provider": "provider2", "status": "success"},
	}

	cell := models.CellData{
		RowID:                         "row-123",
		ColumnID:                      "column-123",
		ProcessingStatus:              "completed",
		WaterfallAttempts:             2,
		WaterfallSuccessfulProviderID: &providerID,
		WaterfallExecutionLog:         waterfallLog,
	}

	if cell.WaterfallAttempts != 2 {
		t.Errorf("Expected WaterfallAttempts 2, got %d", cell.WaterfallAttempts)
	}
	if cell.WaterfallSuccessfulProviderID == nil {
		t.Error("WaterfallSuccessfulProviderID should be set")
	}
	if *cell.WaterfallSuccessfulProviderID != providerID {
		t.Errorf("Expected WaterfallSuccessfulProviderID '%s', got '%s'", providerID, *cell.WaterfallSuccessfulProviderID)
	}
	if cell.WaterfallExecutionLog == nil {
		t.Error("WaterfallExecutionLog should be set")
	}
}

// TC-060: Test Table relationships
func TestTC060_TableRelationships(t *testing.T) {
	columns := []models.TableColumn{
		{
			ID:              "column-1",
			TableInstanceID: "table-123",
			ColumnName:      "name",
			DisplayName:     "Name",
			ColumnType:      "input",
		},
		{
			ID:              "column-2",
			TableInstanceID: "table-123",
			ColumnName:      "email",
			DisplayName:     "Email",
			ColumnType:      "input",
		},
	}

	table := models.TableInstance{
		ID:          "table-123",
		WorkspaceID: "workspace-123",
		Name:        "Test Table",
		Columns:     columns,
	}

	if table.Columns == nil {
		t.Error("Columns should be settable")
	}
	if len(table.Columns) != 2 {
		t.Errorf("Expected 2 columns, got %d", len(table.Columns))
	}
	if table.Columns[0].TableInstanceID != table.ID {
		t.Error("Column should reference parent table")
	}
}
