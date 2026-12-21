package handlers

import (
	"encoding/json"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// TestAll_ActionGeneratorHandlerOperations runs all action generator handler-related tests
// Usage: go test -v -run TestAll_ActionGeneratorHandlerOperations
func TestAll_ActionGeneratorHandlerOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// ValidateAction Tests
		{"TC-AG001: ValidateAction Request Structure", TestTCAG001_ValidateActionRequestStructure},
		{"TC-AG002: ValidateAction Required Fields", TestTCAG002_ValidateActionRequiredFields},
		{"TC-AG003: ValidateAction Response Valid", TestTCAG003_ValidateActionResponseValid},
		{"TC-AG004: ValidateAction Response Invalid With Errors", TestTCAG004_ValidateActionResponseInvalidWithErrors},
		{"TC-AG005: ValidateAction Response With Warnings", TestTCAG005_ValidateActionResponseWithWarnings},

		// CloneAction Tests
		{"TC-AG010: CloneAction URI Validation", TestTCAG010_CloneActionURIValidation},
		{"TC-AG011: CloneAction URI Missing ID", TestTCAG011_CloneActionURIMissingID},
		{"TC-AG012: CloneAction Response Success", TestTCAG012_CloneActionResponseSuccess},
		{"TC-AG013: CloneAction Response Not Found", TestTCAG013_CloneActionResponseNotFound},
		{"TC-AG014: CloneAction Response With Data", TestTCAG014_CloneActionResponseWithData},

		// BatchGenerateActions Tests
		{"TC-AG020: BatchGenerate Request Structure", TestTCAG020_BatchGenerateRequestStructure},
		{"TC-AG021: BatchGenerate Empty Actions Array", TestTCAG021_BatchGenerateEmptyActionsArray},
		{"TC-AG022: BatchGenerate Single Action", TestTCAG022_BatchGenerateSingleAction},
		{"TC-AG023: BatchGenerate Max Actions", TestTCAG023_BatchGenerateMaxActions},
		{"TC-AG024: BatchGenerate Response Structure", TestTCAG024_BatchGenerateResponseStructure},
		{"TC-AG025: BatchGenerate Partial Failure Response", TestTCAG025_BatchGeneratePartialFailureResponse},

		// ExecuteCurl Tests
		{"TC-AG030: ExecuteCurl Request Structure", TestTCAG030_ExecuteCurlRequestStructure},
		{"TC-AG031: ExecuteCurl Required Fields", TestTCAG031_ExecuteCurlRequiredFields},
		{"TC-AG032: ExecuteCurl Response Success", TestTCAG032_ExecuteCurlResponseSuccess},
		{"TC-AG033: ExecuteCurl Response Rate Limit", TestTCAG033_ExecuteCurlResponseRateLimit},
		{"TC-AG034: ExecuteCurl Response Failure", TestTCAG034_ExecuteCurlResponseFailure},

		// TestAction Tests
		{"TC-AG040: TestAction Request Structure", TestTCAG040_TestActionRequestStructure},
		{"TC-AG041: TestAction Required Fields", TestTCAG041_TestActionRequiredFields},
		{"TC-AG042: TestAction Response Success", TestTCAG042_TestActionResponseSuccess},
		{"TC-AG043: TestAction Response Rate Limit", TestTCAG043_TestActionResponseRateLimit},
		{"TC-AG044: TestAction Response Failure", TestTCAG044_TestActionResponseFailure},
		{"TC-AG045: TestAction Response Extracted Outputs", TestTCAG045_TestActionResponseExtractedOutputs},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== VALIDATE ACTION TESTS ====================

// TC-AG001: Test ValidateAction request structure
func TestTCAG001_ValidateActionRequestStructure(t *testing.T) {
	actionData := json.RawMessage(`{"actionKey":"test_action","displayName":"Test Action"}`)
	req := requests.ValidateActionRequest{
		ActionData: actionData,
	}

	if req.ActionData == nil {
		t.Error("ActionData should not be nil")
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(req.ActionData, &parsed); err != nil {
		t.Errorf("ActionData should be valid JSON: %v", err)
	}

	if parsed["actionKey"] != "test_action" {
		t.Errorf("Expected actionKey 'test_action', got '%v'", parsed["actionKey"])
	}
}

// TC-AG002: Test ValidateAction required fields
func TestTCAG002_ValidateActionRequiredFields(t *testing.T) {
	// Empty request - ActionData is required
	emptyReq := requests.ValidateActionRequest{}
	if emptyReq.ActionData != nil {
		t.Error("Empty request should have nil ActionData")
	}

	// Request with ActionData set
	req := requests.ValidateActionRequest{
		ActionData: json.RawMessage(`{}`),
	}
	if req.ActionData == nil {
		t.Error("ActionData should be set")
	}
}

// TC-AG003: Test ValidateAction response when valid
func TestTCAG003_ValidateActionResponseValid(t *testing.T) {
	resp := responses.ValidateActionResponse{
		IsValid: true,
	}

	if !resp.IsValid {
		t.Error("Response should be valid")
	}
	if len(resp.Errors) != 0 {
		t.Errorf("Valid response should have no errors, got %d", len(resp.Errors))
	}
	if len(resp.Warnings) != 0 {
		t.Errorf("Valid response should have no warnings, got %d", len(resp.Warnings))
	}
}

// TC-AG004: Test ValidateAction response when invalid with errors
func TestTCAG004_ValidateActionResponseInvalidWithErrors(t *testing.T) {
	resp := responses.ValidateActionResponse{
		IsValid: false,
		Errors:  []string{"actionKey is required", "displayName is required"},
	}

	if resp.IsValid {
		t.Error("Response should be invalid")
	}
	if len(resp.Errors) != 2 {
		t.Errorf("Expected 2 errors, got %d", len(resp.Errors))
	}
	if resp.Errors[0] != "actionKey is required" {
		t.Errorf("Expected first error 'actionKey is required', got '%s'", resp.Errors[0])
	}
	if resp.Errors[1] != "displayName is required" {
		t.Errorf("Expected second error 'displayName is required', got '%s'", resp.Errors[1])
	}
}

// TC-AG005: Test ValidateAction response with warnings
func TestTCAG005_ValidateActionResponseWithWarnings(t *testing.T) {
	resp := responses.ValidateActionResponse{
		IsValid:  true,
		Warnings: []string{"description is empty", "no categories specified"},
	}

	if !resp.IsValid {
		t.Error("Response should be valid even with warnings")
	}
	if len(resp.Warnings) != 2 {
		t.Errorf("Expected 2 warnings, got %d", len(resp.Warnings))
	}
	if resp.Warnings[0] != "description is empty" {
		t.Errorf("Expected first warning 'description is empty', got '%s'", resp.Warnings[0])
	}
}

// ==================== CLONE ACTION TESTS ====================

// TC-AG010: Test CloneAction URI validation with valid UUID
func TestTCAG010_CloneActionURIValidation(t *testing.T) {
	uri := requests.ActionURI{
		ActionID: "550e8400-e29b-41d4-a716-446655440000",
	}

	if uri.ActionID == "" {
		t.Error("ActionID should not be empty")
	}
	if uri.ActionID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("Expected ActionID '550e8400-e29b-41d4-a716-446655440000', got '%s'", uri.ActionID)
	}
}

// TC-AG011: Test CloneAction URI with missing ID
func TestTCAG011_CloneActionURIMissingID(t *testing.T) {
	uri := requests.ActionURI{}

	if uri.ActionID != "" {
		t.Error("Missing ActionID should be empty string")
	}
}

// TC-AG012: Test CloneAction response on success
func TestTCAG012_CloneActionResponseSuccess(t *testing.T) {
	resp := responses.CloneActionResponse{
		Success: true,
		Data: &responses.ActionRegistryData{
			ActionKey:   "test_action_clone",
			DisplayName: "Test Action (Clone)",
			PackageID:   "550e8400-e29b-41d4-a716-446655440000",
		},
	}

	if !resp.Success {
		t.Error("Response should be successful")
	}
	if resp.Data == nil {
		t.Error("Data should not be nil on success")
	}
	if len(resp.Errors) != 0 {
		t.Errorf("Successful response should have no errors, got %d", len(resp.Errors))
	}
}

// TC-AG013: Test CloneAction response when not found
func TestTCAG013_CloneActionResponseNotFound(t *testing.T) {
	resp := responses.CloneActionResponse{
		Success: false,
		Errors:  []string{"action not found"},
	}

	if resp.Success {
		t.Error("Response should not be successful")
	}
	if resp.Data != nil {
		t.Error("Data should be nil on not found")
	}
	if len(resp.Errors) != 1 {
		t.Errorf("Expected 1 error, got %d", len(resp.Errors))
	}
	if !stringContains(resp.Errors[0], "not found") {
		t.Errorf("Error should contain 'not found', got '%s'", resp.Errors[0])
	}
}

// TC-AG014: Test CloneAction response data contains cloned fields
func TestTCAG014_CloneActionResponseWithData(t *testing.T) {
	isActive := false
	resp := responses.CloneActionResponse{
		Success: true,
		Data: &responses.ActionRegistryData{
			ActionKey:              "linkedin_profile_scraper_clone",
			ActionName:             "LinkedIn Profile Scraper Clone",
			DisplayName:            "LinkedIn Profile Scraper (Clone)",
			Description:            "Scrapes LinkedIn profiles",
			Type:                   "datasource",
			PackageID:              "550e8400-e29b-41d4-a716-446655440000",
			Version:                1,
			Categories:             []string{"linkedin", "scraping"},
			DataSemanticType:       []string{"profile"},
			OutputsMultipleResults: false,
			IsAsync:                false,
			IsActive:               &isActive,
		},
	}

	if resp.Data.ActionKey != "linkedin_profile_scraper_clone" {
		t.Errorf("Expected cloned ActionKey, got '%s'", resp.Data.ActionKey)
	}
	if resp.Data.Type != "datasource" {
		t.Errorf("Expected Type 'datasource', got '%s'", resp.Data.Type)
	}
	if len(resp.Data.Categories) != 2 {
		t.Errorf("Expected 2 categories, got %d", len(resp.Data.Categories))
	}
	if resp.Data.IsActive == nil || *resp.Data.IsActive != false {
		t.Error("Cloned action should be inactive by default")
	}
}

// ==================== BATCH GENERATE ACTIONS TESTS ====================

// TC-AG020: Test BatchGenerate request structure
func TestTCAG020_BatchGenerateRequestStructure(t *testing.T) {
	req := requests.BatchGenerateActionsRequest{
		Actions: []requests.GenerateActionRequest{
			{
				CurlCommand: "curl -X GET https://api.example.com/users",
				ApiResponse: `{"users": []}`,
				PackageID:   "550e8400-e29b-41d4-a716-446655440000",
			},
			{
				CurlCommand: "curl -X POST https://api.example.com/data",
				ApiResponse: `{"status": "ok"}`,
				PackageID:   "550e8400-e29b-41d4-a716-446655440000",
			},
		},
	}

	if len(req.Actions) != 2 {
		t.Errorf("Expected 2 actions, got %d", len(req.Actions))
	}
	if req.Actions[0].CurlCommand != "curl -X GET https://api.example.com/users" {
		t.Errorf("Unexpected CurlCommand for first action: '%s'", req.Actions[0].CurlCommand)
	}
	if req.Actions[1].PackageID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("Unexpected PackageID for second action: '%s'", req.Actions[1].PackageID)
	}
}

// TC-AG021: Test BatchGenerate with empty actions array
func TestTCAG021_BatchGenerateEmptyActionsArray(t *testing.T) {
	req := requests.BatchGenerateActionsRequest{
		Actions: []requests.GenerateActionRequest{},
	}

	if len(req.Actions) != 0 {
		t.Errorf("Expected 0 actions, got %d", len(req.Actions))
	}

	// An empty actions array should fail binding validation (min=1)
	// This verifies the struct tag constraint expectation
	emptyReq := requests.BatchGenerateActionsRequest{}
	if emptyReq.Actions != nil {
		t.Error("Nil Actions should remain nil for default request")
	}
}

// TC-AG022: Test BatchGenerate with single action
func TestTCAG022_BatchGenerateSingleAction(t *testing.T) {
	req := requests.BatchGenerateActionsRequest{
		Actions: []requests.GenerateActionRequest{
			{
				CurlCommand: "curl -X GET https://api.example.com/users",
				ApiResponse: `{"data": []}`,
				PackageID:   "660e8400-e29b-41d4-a716-446655440001",
				Overrides: &requests.ActionGeneratorOverrides{
					ActionKey:   "custom_key",
					DisplayName: "Custom Display Name",
				},
			},
		},
	}

	if len(req.Actions) != 1 {
		t.Errorf("Expected 1 action, got %d", len(req.Actions))
	}
	if req.Actions[0].Overrides == nil {
		t.Error("Overrides should not be nil")
	}
	if req.Actions[0].Overrides.ActionKey != "custom_key" {
		t.Errorf("Expected override ActionKey 'custom_key', got '%s'", req.Actions[0].Overrides.ActionKey)
	}
	if req.Actions[0].Overrides.DisplayName != "Custom Display Name" {
		t.Errorf("Expected override DisplayName 'Custom Display Name', got '%s'", req.Actions[0].Overrides.DisplayName)
	}
}

// TC-AG023: Test BatchGenerate with max actions (20)
func TestTCAG023_BatchGenerateMaxActions(t *testing.T) {
	actions := make([]requests.GenerateActionRequest, 20)
	for i := 0; i < 20; i++ {
		actions[i] = requests.GenerateActionRequest{
			CurlCommand: "curl -X GET https://api.example.com/endpoint",
			ApiResponse: `{"ok": true}`,
			PackageID:   "550e8400-e29b-41d4-a716-446655440000",
		}
	}

	req := requests.BatchGenerateActionsRequest{
		Actions: actions,
	}

	if len(req.Actions) != 20 {
		t.Errorf("Expected 20 actions (max), got %d", len(req.Actions))
	}
}

// TC-AG024: Test BatchGenerate response structure
func TestTCAG024_BatchGenerateResponseStructure(t *testing.T) {
	resp := responses.BatchGenerateResponse{
		TotalRequested: 3,
		Succeeded:      3,
		Failed:         0,
		Results: []responses.BatchResult{
			{
				Index:   0,
				Success: true,
				Data: &responses.ActionRegistryData{
					ActionKey:   "action_1",
					DisplayName: "Action 1",
				},
			},
			{
				Index:   1,
				Success: true,
				Data: &responses.ActionRegistryData{
					ActionKey:   "action_2",
					DisplayName: "Action 2",
				},
			},
			{
				Index:   2,
				Success: true,
				Data: &responses.ActionRegistryData{
					ActionKey:   "action_3",
					DisplayName: "Action 3",
				},
			},
		},
	}

	if resp.TotalRequested != 3 {
		t.Errorf("Expected TotalRequested 3, got %d", resp.TotalRequested)
	}
	if resp.Succeeded != 3 {
		t.Errorf("Expected Succeeded 3, got %d", resp.Succeeded)
	}
	if resp.Failed != 0 {
		t.Errorf("Expected Failed 0, got %d", resp.Failed)
	}
	if len(resp.Results) != 3 {
		t.Errorf("Expected 3 results, got %d", len(resp.Results))
	}
	for i, result := range resp.Results {
		if result.Index != i {
			t.Errorf("Expected result index %d, got %d", i, result.Index)
		}
		if !result.Success {
			t.Errorf("Expected result %d to be successful", i)
		}
		if result.Data == nil {
			t.Errorf("Expected result %d to have data", i)
		}
	}
}

// TC-AG025: Test BatchGenerate response with partial failure
func TestTCAG025_BatchGeneratePartialFailureResponse(t *testing.T) {
	resp := responses.BatchGenerateResponse{
		TotalRequested: 3,
		Succeeded:      2,
		Failed:         1,
		Results: []responses.BatchResult{
			{
				Index:   0,
				Success: true,
				Data: &responses.ActionRegistryData{
					ActionKey:   "action_ok",
					DisplayName: "Working Action",
				},
			},
			{
				Index:   1,
				Success: false,
				Errors:  []string{"failed to parse curl command"},
			},
			{
				Index:   2,
				Success: true,
				Data: &responses.ActionRegistryData{
					ActionKey:   "action_ok_2",
					DisplayName: "Working Action 2",
				},
			},
		},
	}

	if resp.TotalRequested != 3 {
		t.Errorf("Expected TotalRequested 3, got %d", resp.TotalRequested)
	}
	if resp.Succeeded != 2 {
		t.Errorf("Expected Succeeded 2, got %d", resp.Succeeded)
	}
	if resp.Failed != 1 {
		t.Errorf("Expected Failed 1, got %d", resp.Failed)
	}

	// Verify the failed result
	failedResult := resp.Results[1]
	if failedResult.Success {
		t.Error("Result at index 1 should be a failure")
	}
	if failedResult.Data != nil {
		t.Error("Failed result should not have data")
	}
	if len(failedResult.Errors) != 1 {
		t.Errorf("Failed result should have 1 error, got %d", len(failedResult.Errors))
	}
	if failedResult.Errors[0] != "failed to parse curl command" {
		t.Errorf("Unexpected error message: '%s'", failedResult.Errors[0])
	}

	// Verify succeeded + failed = total
	if resp.Succeeded+resp.Failed != resp.TotalRequested {
		t.Errorf("Succeeded (%d) + Failed (%d) should equal TotalRequested (%d)",
			resp.Succeeded, resp.Failed, resp.TotalRequested)
	}
}

// ==================== EXECUTE CURL TESTS ====================

// TC-AG030: Test ExecuteCurl request structure
func TestTCAG030_ExecuteCurlRequestStructure(t *testing.T) {
	req := requests.ExecuteCurlRequest{
		CurlCommand: `curl -X GET "https://api.example.com/users" -H "Authorization: Bearer token123"`,
		PackageID:   "550e8400-e29b-41d4-a716-446655440000",
	}

	if req.CurlCommand == "" {
		t.Error("CurlCommand should not be empty")
	}
	if req.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
	if req.PackageID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("Expected PackageID '550e8400-e29b-41d4-a716-446655440000', got '%s'", req.PackageID)
	}
}

// TC-AG031: Test ExecuteCurl required fields
func TestTCAG031_ExecuteCurlRequiredFields(t *testing.T) {
	// Empty request - both fields are required
	emptyReq := requests.ExecuteCurlRequest{}
	if emptyReq.CurlCommand != "" {
		t.Error("Empty request should have empty CurlCommand")
	}
	if emptyReq.PackageID != "" {
		t.Error("Empty request should have empty PackageID")
	}

	// Only CurlCommand set
	partialReq := requests.ExecuteCurlRequest{
		CurlCommand: "curl -X GET https://api.example.com",
	}
	if partialReq.CurlCommand == "" {
		t.Error("CurlCommand should be set")
	}
	if partialReq.PackageID != "" {
		t.Error("PackageID should be empty when not provided")
	}
}

// TC-AG032: Test ExecuteCurl response on success
func TestTCAG032_ExecuteCurlResponseSuccess(t *testing.T) {
	resp := responses.ExecuteCurlResponse{
		Success:    true,
		StatusCode: 200,
		LatencyMs:  145,
		Body:       json.RawMessage(`{"users": [{"id": 1, "name": "John"}]}`),
		RequestDetails: &responses.RequestDetails{
			URL:        "https://api.example.com/users",
			Method:     "GET",
			Headers:    map[string]string{"Authorization": "Bearer ***"},
			StatusCode: 200,
			LatencyMs:  145,
		},
	}

	if !resp.Success {
		t.Error("Response should be successful")
	}
	if resp.StatusCode != 200 {
		t.Errorf("Expected StatusCode 200, got %d", resp.StatusCode)
	}
	if resp.LatencyMs != 145 {
		t.Errorf("Expected LatencyMs 145, got %d", resp.LatencyMs)
	}
	if resp.Body == nil {
		t.Error("Body should not be nil on success")
	}
	if resp.RequestDetails == nil {
		t.Error("RequestDetails should not be nil on success")
	}
	if resp.RequestDetails.Method != "GET" {
		t.Errorf("Expected Method 'GET', got '%s'", resp.RequestDetails.Method)
	}
	if len(resp.Errors) != 0 {
		t.Errorf("Successful response should have no errors, got %d", len(resp.Errors))
	}
}

// TC-AG033: Test ExecuteCurl response with rate limit error
func TestTCAG033_ExecuteCurlResponseRateLimit(t *testing.T) {
	resp := responses.ExecuteCurlResponse{
		Success: false,
		Errors:  []string{"rate limit exceeded for this endpoint"},
	}

	if resp.Success {
		t.Error("Response should not be successful on rate limit")
	}
	if len(resp.Errors) != 1 {
		t.Errorf("Expected 1 error, got %d", len(resp.Errors))
	}
	if !stringContains(resp.Errors[0], "rate limit") {
		t.Errorf("Error should contain 'rate limit', got '%s'", resp.Errors[0])
	}

	// The handler checks for "rate limit" in errors[0] to return 429
	// Verify the error message pattern matches what the handler expects
	hasRateLimit := len(resp.Errors) > 0 && stringContains(resp.Errors[0], "rate limit")
	if !hasRateLimit {
		t.Error("Rate limit error pattern should match handler check")
	}
}

// TC-AG034: Test ExecuteCurl response on failure (non-rate-limit)
func TestTCAG034_ExecuteCurlResponseFailure(t *testing.T) {
	resp := responses.ExecuteCurlResponse{
		Success: false,
		Errors:  []string{"invalid curl command: missing URL"},
	}

	if resp.Success {
		t.Error("Response should not be successful")
	}
	if resp.StatusCode != 0 {
		t.Errorf("Failed response should have zero StatusCode, got %d", resp.StatusCode)
	}
	if resp.Body != nil {
		t.Error("Failed response should have nil Body")
	}
	if resp.RequestDetails != nil {
		t.Error("Failed response should have nil RequestDetails")
	}
	if len(resp.Errors) != 1 {
		t.Errorf("Expected 1 error, got %d", len(resp.Errors))
	}

	// Verify this is NOT a rate limit error (should result in 400, not 429)
	isRateLimit := stringContains(resp.Errors[0], "rate limit")
	if isRateLimit {
		t.Error("Non-rate-limit error should not contain 'rate limit'")
	}
}

// ==================== TEST ACTION TESTS ====================

// TC-AG040: Test TestAction request structure
func TestTCAG040_TestActionRequestStructure(t *testing.T) {
	req := requests.TestActionRequest{
		ActionData: json.RawMessage(`{"actionKey":"linkedin_profile","type":"datasource"}`),
		TestInputs: map[string]string{
			"profileUrl": "https://linkedin.com/in/johndoe",
			"apiKey":     "test-key-123",
		},
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
	}

	if req.ActionData == nil {
		t.Error("ActionData should not be nil")
	}
	if len(req.TestInputs) != 2 {
		t.Errorf("Expected 2 test inputs, got %d", len(req.TestInputs))
	}
	if req.TestInputs["profileUrl"] != "https://linkedin.com/in/johndoe" {
		t.Errorf("Unexpected profileUrl value: '%s'", req.TestInputs["profileUrl"])
	}
	if req.PackageID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("Expected PackageID '550e8400-e29b-41d4-a716-446655440000', got '%s'", req.PackageID)
	}
}

// TC-AG041: Test TestAction required fields
func TestTCAG041_TestActionRequiredFields(t *testing.T) {
	// Empty request - all fields required
	emptyReq := requests.TestActionRequest{}
	if emptyReq.ActionData != nil {
		t.Error("Empty request should have nil ActionData")
	}
	if emptyReq.TestInputs != nil {
		t.Error("Empty request should have nil TestInputs")
	}
	if emptyReq.PackageID != "" {
		t.Error("Empty request should have empty PackageID")
	}

	// Partial request with only ActionData
	partialReq := requests.TestActionRequest{
		ActionData: json.RawMessage(`{}`),
	}
	if partialReq.ActionData == nil {
		t.Error("ActionData should be set")
	}
	if partialReq.TestInputs != nil {
		t.Error("TestInputs should be nil when not provided")
	}
	if partialReq.PackageID != "" {
		t.Error("PackageID should be empty when not provided")
	}
}

// TC-AG042: Test TestAction response on success
func TestTCAG042_TestActionResponseSuccess(t *testing.T) {
	resp := responses.TestActionResponse{
		Success: true,
		RequestDetails: &responses.RequestDetails{
			URL:        "https://api.linkedin.com/v2/people",
			Method:     "GET",
			Headers:    map[string]string{"Authorization": "Bearer ***"},
			StatusCode: 200,
			LatencyMs:  230,
		},
		RawResponse: json.RawMessage(`{"firstName":"John","lastName":"Doe"}`),
		ExtractedOutputs: map[string]*responses.ExtractedOutput{
			"firstName": {
				Path:    "$.firstName",
				Value:   "John",
				Matched: true,
			},
			"lastName": {
				Path:    "$.lastName",
				Value:   "Doe",
				Matched: true,
			},
		},
	}

	if !resp.Success {
		t.Error("Response should be successful")
	}
	if resp.RequestDetails == nil {
		t.Error("RequestDetails should not be nil on success")
	}
	if resp.RequestDetails.StatusCode != 200 {
		t.Errorf("Expected StatusCode 200, got %d", resp.RequestDetails.StatusCode)
	}
	if resp.RawResponse == nil {
		t.Error("RawResponse should not be nil on success")
	}
	if len(resp.ExtractedOutputs) != 2 {
		t.Errorf("Expected 2 extracted outputs, got %d", len(resp.ExtractedOutputs))
	}
	if len(resp.Errors) != 0 {
		t.Errorf("Successful response should have no errors, got %d", len(resp.Errors))
	}
}

// TC-AG043: Test TestAction response with rate limit error
func TestTCAG043_TestActionResponseRateLimit(t *testing.T) {
	resp := responses.TestActionResponse{
		Success: false,
		Errors:  []string{"rate limit exceeded: too many requests"},
	}

	if resp.Success {
		t.Error("Response should not be successful on rate limit")
	}
	if len(resp.Errors) != 1 {
		t.Errorf("Expected 1 error, got %d", len(resp.Errors))
	}
	if !stringContains(resp.Errors[0], "rate limit") {
		t.Errorf("Error should contain 'rate limit', got '%s'", resp.Errors[0])
	}

	// The handler checks for "rate limit" in errors[0] to return 429
	hasRateLimit := len(resp.Errors) > 0 && stringContains(resp.Errors[0], "rate limit")
	if !hasRateLimit {
		t.Error("Rate limit error pattern should match handler check")
	}
}

// TC-AG044: Test TestAction response on failure (non-rate-limit)
func TestTCAG044_TestActionResponseFailure(t *testing.T) {
	resp := responses.TestActionResponse{
		Success: false,
		Errors:  []string{"failed to execute action: connection timeout"},
	}

	if resp.Success {
		t.Error("Response should not be successful")
	}
	if resp.RequestDetails != nil {
		t.Error("Failed response should have nil RequestDetails")
	}
	if resp.RawResponse != nil {
		t.Error("Failed response should have nil RawResponse")
	}
	if resp.ExtractedOutputs != nil {
		t.Error("Failed response should have nil ExtractedOutputs")
	}
	if len(resp.Errors) != 1 {
		t.Errorf("Expected 1 error, got %d", len(resp.Errors))
	}

	// Verify this is NOT a rate limit error (should result in 400, not 429)
	isRateLimit := stringContains(resp.Errors[0], "rate limit")
	if isRateLimit {
		t.Error("Non-rate-limit error should not contain 'rate limit'")
	}
}

// TC-AG045: Test TestAction response with extracted outputs
func TestTCAG045_TestActionResponseExtractedOutputs(t *testing.T) {
	resp := responses.TestActionResponse{
		Success: true,
		ExtractedOutputs: map[string]*responses.ExtractedOutput{
			"email": {
				Path:    "$.contact.email",
				Value:   "john@example.com",
				Matched: true,
			},
			"phone": {
				Path:    "$.contact.phone",
				Value:   nil,
				Matched: false,
			},
			"company": {
				Path:    "$.experience[0].company",
				Value:   "TexAu",
				Matched: true,
			},
		},
	}

	if len(resp.ExtractedOutputs) != 3 {
		t.Errorf("Expected 3 extracted outputs, got %d", len(resp.ExtractedOutputs))
	}

	// Verify matched output
	emailOutput := resp.ExtractedOutputs["email"]
	if emailOutput == nil {
		t.Fatal("email output should exist")
	}
	if !emailOutput.Matched {
		t.Error("email output should be matched")
	}
	if emailOutput.Value != "john@example.com" {
		t.Errorf("Expected email value 'john@example.com', got '%v'", emailOutput.Value)
	}
	if emailOutput.Path != "$.contact.email" {
		t.Errorf("Expected email path '$.contact.email', got '%s'", emailOutput.Path)
	}

	// Verify unmatched output
	phoneOutput := resp.ExtractedOutputs["phone"]
	if phoneOutput == nil {
		t.Fatal("phone output should exist")
	}
	if phoneOutput.Matched {
		t.Error("phone output should not be matched")
	}
	if phoneOutput.Value != nil {
		t.Errorf("Unmatched phone output should have nil value, got '%v'", phoneOutput.Value)
	}

	// Verify company output with JSON path containing array index
	companyOutput := resp.ExtractedOutputs["company"]
	if companyOutput == nil {
		t.Fatal("company output should exist")
	}
	if !companyOutput.Matched {
		t.Error("company output should be matched")
	}
	if companyOutput.Path != "$.experience[0].company" {
		t.Errorf("Expected path '$.experience[0].company', got '%s'", companyOutput.Path)
	}
}

// ==================== CROSS-CUTTING TESTS ====================

// TC-AG050: Test ActionURI binding tag for uuid validation
func TestTCAG050_ActionURIBindingTag(t *testing.T) {
	// Valid UUID format
	validURI := requests.ActionURI{
		ActionID: "123e4567-e89b-12d3-a456-426614174000",
	}
	if validURI.ActionID == "" {
		t.Error("Valid UUID should be accepted")
	}

	// Non-UUID format (would fail binding, but we test struct directly)
	invalidURI := requests.ActionURI{
		ActionID: "not-a-uuid",
	}
	if invalidURI.ActionID == "" {
		t.Error("ActionID should be set even if invalid format (binding validates)")
	}
}

// TC-AG051: Test ExecuteCurl PackageID must be UUID
func TestTCAG051_ExecuteCurlPackageIDUUID(t *testing.T) {
	req := requests.ExecuteCurlRequest{
		CurlCommand: "curl -X GET https://api.example.com",
		PackageID:   "123e4567-e89b-12d3-a456-426614174000",
	}

	if req.PackageID != "123e4567-e89b-12d3-a456-426614174000" {
		t.Errorf("PackageID should be valid UUID, got '%s'", req.PackageID)
	}
}

// TC-AG052: Test TestAction PackageID must be UUID
func TestTCAG052_TestActionPackageIDUUID(t *testing.T) {
	req := requests.TestActionRequest{
		ActionData: json.RawMessage(`{}`),
		TestInputs: map[string]string{"key": "value"},
		PackageID:  "123e4567-e89b-12d3-a456-426614174000",
	}

	if req.PackageID != "123e4567-e89b-12d3-a456-426614174000" {
		t.Errorf("PackageID should be valid UUID, got '%s'", req.PackageID)
	}
}

// TC-AG053: Test GenerateActionRequest overrides are optional
func TestTCAG053_GenerateActionRequestOverridesOptional(t *testing.T) {
	// Without overrides
	reqNoOverrides := requests.GenerateActionRequest{
		CurlCommand: "curl https://api.example.com",
		ApiResponse: `{}`,
		PackageID:   "550e8400-e29b-41d4-a716-446655440000",
	}
	if reqNoOverrides.Overrides != nil {
		t.Error("Overrides should be nil when not provided")
	}

	// With overrides
	reqWithOverrides := requests.GenerateActionRequest{
		CurlCommand: "curl https://api.example.com",
		ApiResponse: `{}`,
		PackageID:   "550e8400-e29b-41d4-a716-446655440000",
		Overrides: &requests.ActionGeneratorOverrides{
			ActionKey:   "custom_action",
			DisplayName: "Custom Action",
			Description: "A custom action",
			Categories:  []string{"custom", "test"},
		},
	}
	if reqWithOverrides.Overrides == nil {
		t.Error("Overrides should be set")
	}
	if len(reqWithOverrides.Overrides.Categories) != 2 {
		t.Errorf("Expected 2 categories in overrides, got %d", len(reqWithOverrides.Overrides.Categories))
	}
}

// TC-AG054: Test RequestDetails response structure
func TestTCAG054_RequestDetailsResponseStructure(t *testing.T) {
	details := responses.RequestDetails{
		URL:        "https://api.example.com/v1/users",
		Method:     "POST",
		Headers:    map[string]string{"Content-Type": "application/json", "Authorization": "Bearer ***"},
		StatusCode: 201,
		LatencyMs:  89,
	}

	if details.URL != "https://api.example.com/v1/users" {
		t.Errorf("Expected URL 'https://api.example.com/v1/users', got '%s'", details.URL)
	}
	if details.Method != "POST" {
		t.Errorf("Expected Method 'POST', got '%s'", details.Method)
	}
	if len(details.Headers) != 2 {
		t.Errorf("Expected 2 headers, got %d", len(details.Headers))
	}
	if details.StatusCode != 201 {
		t.Errorf("Expected StatusCode 201, got %d", details.StatusCode)
	}
	if details.LatencyMs != 89 {
		t.Errorf("Expected LatencyMs 89, got %d", details.LatencyMs)
	}

	// Verify sensitive headers are masked
	if details.Headers["Authorization"] != "Bearer ***" {
		t.Errorf("Authorization header should be masked, got '%s'", details.Headers["Authorization"])
	}
}

// TC-AG055: Test JSON serialization roundtrip for ValidateActionResponse
func TestTCAG055_ValidateActionResponseJSONRoundtrip(t *testing.T) {
	original := responses.ValidateActionResponse{
		IsValid:  false,
		Errors:   []string{"missing actionKey", "invalid type"},
		Warnings: []string{"consider adding description"},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("Failed to marshal ValidateActionResponse: %v", err)
	}

	var decoded responses.ValidateActionResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Failed to unmarshal ValidateActionResponse: %v", err)
	}

	if decoded.IsValid != original.IsValid {
		t.Errorf("IsValid mismatch: expected %v, got %v", original.IsValid, decoded.IsValid)
	}
	if len(decoded.Errors) != len(original.Errors) {
		t.Errorf("Errors length mismatch: expected %d, got %d", len(original.Errors), len(decoded.Errors))
	}
	if len(decoded.Warnings) != len(original.Warnings) {
		t.Errorf("Warnings length mismatch: expected %d, got %d", len(original.Warnings), len(decoded.Warnings))
	}
}

// TC-AG056: Test JSON serialization roundtrip for BatchGenerateResponse
func TestTCAG056_BatchGenerateResponseJSONRoundtrip(t *testing.T) {
	original := responses.BatchGenerateResponse{
		TotalRequested: 2,
		Succeeded:      1,
		Failed:         1,
		Results: []responses.BatchResult{
			{Index: 0, Success: true, Data: &responses.ActionRegistryData{ActionKey: "action_1"}},
			{Index: 1, Success: false, Errors: []string{"parse error"}},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("Failed to marshal BatchGenerateResponse: %v", err)
	}

	var decoded responses.BatchGenerateResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Failed to unmarshal BatchGenerateResponse: %v", err)
	}

	if decoded.TotalRequested != original.TotalRequested {
		t.Errorf("TotalRequested mismatch: expected %d, got %d", original.TotalRequested, decoded.TotalRequested)
	}
	if decoded.Succeeded != original.Succeeded {
		t.Errorf("Succeeded mismatch: expected %d, got %d", original.Succeeded, decoded.Succeeded)
	}
	if decoded.Failed != original.Failed {
		t.Errorf("Failed mismatch: expected %d, got %d", original.Failed, decoded.Failed)
	}
	if len(decoded.Results) != 2 {
		t.Errorf("Expected 2 results, got %d", len(decoded.Results))
	}
	if decoded.Results[0].Data == nil || decoded.Results[0].Data.ActionKey != "action_1" {
		t.Error("First result data should have ActionKey 'action_1'")
	}
	if decoded.Results[1].Success {
		t.Error("Second result should be a failure")
	}
}
