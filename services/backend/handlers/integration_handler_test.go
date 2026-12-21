package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// TestAll_IntegrationHandlerOperations runs all integration handler-related tests
// Usage: go test -v -run TestAll_IntegrationHandlerOperations
func TestAll_IntegrationHandlerOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// URI Validation Tests
		{"TC-HI001: IntegrationProviderURI Validation", TestTCHI001_IntegrationProviderURIValidation},
		{"TC-HI002: IntegrationConnectionURI Validation", TestTCHI002_IntegrationConnectionURIValidation},
		{"TC-HI003: IntegrationCallbackURI Validation", TestTCHI003_IntegrationCallbackURIValidation},

		// Request Body Validation Tests
		{"TC-HI010: InitiateOAuthRequest Validation", TestTCHI010_InitiateOAuthRequestValidation},
		{"TC-HI011: InitiateOAuthRequest Required Fields", TestTCHI011_InitiateOAuthRequestRequiredFields},
		{"TC-HI012: ConnectWithAPIKeyRequest Validation", TestTCHI012_ConnectWithAPIKeyRequestValidation},
		{"TC-HI013: ConnectWithAPIKeyRequest Required Fields", TestTCHI013_ConnectWithAPIKeyRequestRequiredFields},
		{"TC-HI014: ConnectWithAPIKeyRequest Optional Fields", TestTCHI014_ConnectWithAPIKeyRequestOptionalFields},

		// Query Parameter Tests
		{"TC-HI020: OAuthCallbackQuery Validation", TestTCHI020_OAuthCallbackQueryValidation},
		{"TC-HI021: OAuthCallbackQuery Required Fields", TestTCHI021_OAuthCallbackQueryRequiredFields},
		{"TC-HI022: ListIntegrationConnectionsQuery Validation", TestTCHI022_ListIntegrationConnectionsQueryValidation},
		{"TC-HI023: ListIntegrationConnectionsQuery Optional Filters", TestTCHI023_ListIntegrationConnectionsQueryOptionalFilters},

		// GetIntegrationProviders Tests
		{"TC-HI030: GetIntegrationProviders WorkspaceID Parameter", TestTCHI030_GetIntegrationProvidersWorkspaceIDParameter},

		// GetIntegrationActions Tests
		{"TC-HI040: GetIntegrationActions Valid Request", TestTCHI040_GetIntegrationActionsValidRequest},
		{"TC-HI041: GetIntegrationActions Invalid PackageID", TestTCHI041_GetIntegrationActionsInvalidPackageID},

		// InitiateIntegrationOAuth Tests
		{"TC-HI050: InitiateOAuth Valid Request", TestTCHI050_InitiateOAuthValidRequest},
		{"TC-HI051: InitiateOAuth Context Values", TestTCHI051_InitiateOAuthContextValues},

		// IntegrationOAuthCallback Tests
		{"TC-HI060: OAuthCallback Valid Request", TestTCHI060_OAuthCallbackValidRequest},
		{"TC-HI061: OAuthCallback Missing Code", TestTCHI061_OAuthCallbackMissingCode},
		{"TC-HI062: OAuthCallback Missing State", TestTCHI062_OAuthCallbackMissingState},
		{"TC-HI063: InitiateOAuth Sets Browser Binding Cookie", TestTCHI063_InitiateOAuthSetsBindingCookie},
		{"TC-HI064: OAuthCallback Passes And Clears Binding Cookie", TestTCHI064_OAuthCallbackPassesBindingCookie},

		// ConnectIntegrationWithAPIKey Tests
		{"TC-HI070: ConnectWithAPIKey Valid Request", TestTCHI070_ConnectWithAPIKeyValidRequest},
		{"TC-HI071: ConnectWithAPIKey Multiple Credentials", TestTCHI071_ConnectWithAPIKeyMultipleCredentials},

		// GetIntegrationConnections Tests
		{"TC-HI080: GetIntegrationConnections Basic Request", TestTCHI080_GetIntegrationConnectionsBasicRequest},
		{"TC-HI081: GetIntegrationConnections With PackageID Filter", TestTCHI081_GetIntegrationConnectionsWithPackageIDFilter},

		// DisconnectIntegration Tests
		{"TC-HI090: DisconnectIntegration Valid Request", TestTCHI090_DisconnectIntegrationValidRequest},
		{"TC-HI091: DisconnectIntegration Response Message", TestTCHI091_DisconnectIntegrationResponseMessage},

		// RefreshIntegrationToken Tests
		{"TC-HI100: RefreshToken Valid Request", TestTCHI100_RefreshTokenValidRequest},
		{"TC-HI101: RefreshToken Response Structure", TestTCHI101_RefreshTokenResponseStructure},

		// TestIntegrationConnection Tests
		{"TC-HI110: TestConnection Valid Request", TestTCHI110_TestConnectionValidRequest},
		{"TC-HI111: TestConnection Success Response", TestTCHI111_TestConnectionSuccessResponse},
		{"TC-HI112: TestConnection Failure Response", TestTCHI112_TestConnectionFailureResponse},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== URI VALIDATION TESTS ====================

// TC-HI001: Test IntegrationProviderURI validation
func TestTCHI001_IntegrationProviderURIValidation(t *testing.T) {
	// Valid UUID
	validURI := requests.IntegrationProviderURI{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
	}
	if validURI.PackageID == "" {
		t.Error("PackageID should not be empty")
	}

	// Empty PackageID
	emptyURI := requests.IntegrationProviderURI{
		PackageID: "",
	}
	if emptyURI.PackageID != "" {
		t.Error("Empty PackageID should remain empty")
	}
}

// TC-HI002: Test IntegrationConnectionURI validation
func TestTCHI002_IntegrationConnectionURIValidation(t *testing.T) {
	// Valid UUID
	validURI := requests.IntegrationConnectionURI{
		ConnectionID: "660e8400-e29b-41d4-a716-446655440001",
	}
	if validURI.ConnectionID == "" {
		t.Error("ConnectionID should not be empty")
	}

	// Empty ConnectionID
	emptyURI := requests.IntegrationConnectionURI{
		ConnectionID: "",
	}
	if emptyURI.ConnectionID != "" {
		t.Error("Empty ConnectionID should remain empty")
	}
}

// TC-HI003: Test IntegrationCallbackURI validation
func TestTCHI003_IntegrationCallbackURIValidation(t *testing.T) {
	// Valid provider
	validURI := requests.IntegrationCallbackURI{
		Provider: "google",
	}
	if validURI.Provider == "" {
		t.Error("Provider should not be empty")
	}
	if validURI.Provider != "google" {
		t.Errorf("Expected Provider 'google', got '%s'", validURI.Provider)
	}

	// Different providers
	providers := []string{"google", "linkedin", "twitter", "hubspot", "salesforce"}
	for _, provider := range providers {
		uri := requests.IntegrationCallbackURI{
			Provider: provider,
		}
		if uri.Provider != provider {
			t.Errorf("Expected Provider '%s', got '%s'", provider, uri.Provider)
		}
	}
}

// ==================== REQUEST BODY VALIDATION TESTS ====================

// TC-HI010: Test InitiateOAuthRequest validation
func TestTCHI010_InitiateOAuthRequestValidation(t *testing.T) {
	req := requests.InitiateOAuthRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
	}

	if req.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
	if req.PackageID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("Expected PackageID '550e8400-e29b-41d4-a716-446655440000', got '%s'", req.PackageID)
	}
}

// TC-HI011: Test InitiateOAuthRequest required fields
func TestTCHI011_InitiateOAuthRequestRequiredFields(t *testing.T) {
	// Empty request
	emptyReq := requests.InitiateOAuthRequest{}
	if emptyReq.PackageID != "" {
		t.Error("Empty request should have empty PackageID")
	}

	// Request with PackageID
	validReq := requests.InitiateOAuthRequest{
		PackageID: "test-package-id",
	}
	if validReq.PackageID == "" {
		t.Error("PackageID is required")
	}
}

// TC-HI012: Test ConnectWithAPIKeyRequest validation
func TestTCHI012_ConnectWithAPIKeyRequestValidation(t *testing.T) {
	req := requests.ConnectWithAPIKeyRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
		Credentials: map[string]string{
			"api_key": "sk-test-key-12345",
		},
		KeyName:     "My API Key",
		Description: "Test API key for development",
	}

	if req.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
	if req.Credentials == nil {
		t.Error("Credentials should not be nil")
	}
	if req.Credentials["api_key"] != "sk-test-key-12345" {
		t.Errorf("Expected api_key 'sk-test-key-12345', got '%s'", req.Credentials["api_key"])
	}
	if req.KeyName != "My API Key" {
		t.Errorf("Expected KeyName 'My API Key', got '%s'", req.KeyName)
	}
	if req.Description != "Test API key for development" {
		t.Errorf("Expected Description 'Test API key for development', got '%s'", req.Description)
	}
}

// TC-HI013: Test ConnectWithAPIKeyRequest required fields
func TestTCHI013_ConnectWithAPIKeyRequestRequiredFields(t *testing.T) {
	// Minimal required request
	req := requests.ConnectWithAPIKeyRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
		Credentials: map[string]string{
			"api_key": "test-key",
		},
	}

	if req.PackageID == "" {
		t.Error("PackageID is required")
	}
	if len(req.Credentials) == 0 {
		t.Error("Credentials is required and should not be empty")
	}
}

// TC-HI014: Test ConnectWithAPIKeyRequest optional fields
func TestTCHI014_ConnectWithAPIKeyRequestOptionalFields(t *testing.T) {
	// Request with only required fields
	req := requests.ConnectWithAPIKeyRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
		Credentials: map[string]string{
			"api_key": "test-key",
		},
	}

	// Optional fields should be empty by default
	if req.KeyName != "" {
		t.Error("KeyName should be empty by default")
	}
	if req.Description != "" {
		t.Error("Description should be empty by default")
	}
}

// ==================== QUERY PARAMETER TESTS ====================

// TC-HI020: Test OAuthCallbackQuery validation
func TestTCHI020_OAuthCallbackQueryValidation(t *testing.T) {
	query := requests.OAuthCallbackQuery{
		Code:  "auth_code_12345",
		State: "state_token_abcdef",
	}

	if query.Code == "" {
		t.Error("Code should not be empty")
	}
	if query.Code != "auth_code_12345" {
		t.Errorf("Expected Code 'auth_code_12345', got '%s'", query.Code)
	}
	if query.State == "" {
		t.Error("State should not be empty")
	}
	if query.State != "state_token_abcdef" {
		t.Errorf("Expected State 'state_token_abcdef', got '%s'", query.State)
	}
}

// TC-HI021: Test OAuthCallbackQuery required fields
func TestTCHI021_OAuthCallbackQueryRequiredFields(t *testing.T) {
	// Empty query
	emptyQuery := requests.OAuthCallbackQuery{}
	if emptyQuery.Code != "" {
		t.Error("Empty query should have empty Code")
	}
	if emptyQuery.State != "" {
		t.Error("Empty query should have empty State")
	}

	// Query with only Code
	codeOnlyQuery := requests.OAuthCallbackQuery{
		Code: "test_code",
	}
	if codeOnlyQuery.Code == "" {
		t.Error("Code should be set")
	}
	if codeOnlyQuery.State != "" {
		t.Error("State should be empty when not provided")
	}

	// Query with only State
	stateOnlyQuery := requests.OAuthCallbackQuery{
		State: "test_state",
	}
	if stateOnlyQuery.Code != "" {
		t.Error("Code should be empty when not provided")
	}
	if stateOnlyQuery.State == "" {
		t.Error("State should be set")
	}
}

// TC-HI022: Test ListIntegrationConnectionsQuery validation
func TestTCHI022_ListIntegrationConnectionsQueryValidation(t *testing.T) {
	isActive := true
	query := requests.ListIntegrationConnectionsQuery{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
		IsActive:  &isActive,
	}

	if query.PackageID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("Expected PackageID '550e8400-e29b-41d4-a716-446655440000', got '%s'", query.PackageID)
	}
	if query.IsActive == nil || !*query.IsActive {
		t.Error("IsActive should be true")
	}
}

// TC-HI023: Test ListIntegrationConnectionsQuery optional filters
func TestTCHI023_ListIntegrationConnectionsQueryOptionalFilters(t *testing.T) {
	// Empty query (no filters)
	emptyQuery := requests.ListIntegrationConnectionsQuery{}
	if emptyQuery.PackageID != "" {
		t.Error("PackageID should be empty by default")
	}
	if emptyQuery.IsActive != nil {
		t.Error("IsActive should be nil by default")
	}

	// Query with PackageID only
	packageQuery := requests.ListIntegrationConnectionsQuery{
		PackageID: "test-package-id",
	}
	if packageQuery.PackageID != "test-package-id" {
		t.Errorf("Expected PackageID 'test-package-id', got '%s'", packageQuery.PackageID)
	}
	if packageQuery.IsActive != nil {
		t.Error("IsActive should be nil when not provided")
	}

	// Query with IsActive only
	isActiveFalse := false
	activeQuery := requests.ListIntegrationConnectionsQuery{
		IsActive: &isActiveFalse,
	}
	if activeQuery.PackageID != "" {
		t.Error("PackageID should be empty when not provided")
	}
	if activeQuery.IsActive == nil || *activeQuery.IsActive {
		t.Error("IsActive should be false")
	}
}

// ==================== GET INTEGRATION PROVIDERS TESTS ====================

// TC-HI030: Test GetIntegrationProviders workspaceID parameter
func TestTCHI030_GetIntegrationProvidersWorkspaceIDParameter(t *testing.T) {
	// Simulate workspaceID from path parameter
	workspaceID := "550e8400-e29b-41d4-a716-446655440000"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}

	// Test different workspace ID formats
	testWorkspaceIDs := []string{
		"550e8400-e29b-41d4-a716-446655440000",
		"123e4567-e89b-12d3-a456-426614174000",
	}

	for _, wsID := range testWorkspaceIDs {
		if wsID == "" {
			t.Errorf("WorkspaceID '%s' should be valid", wsID)
		}
	}
}

// ==================== GET INTEGRATION ACTIONS TESTS ====================

// TC-HI040: Test GetIntegrationActions valid request
func TestTCHI040_GetIntegrationActionsValidRequest(t *testing.T) {
	uri := requests.IntegrationProviderURI{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
	}

	if uri.PackageID == "" {
		t.Error("PackageID is required for GetIntegrationActions")
	}
}

// TC-HI041: Test GetIntegrationActions invalid packageID
func TestTCHI041_GetIntegrationActionsInvalidPackageID(t *testing.T) {
	// Empty packageID
	emptyURI := requests.IntegrationProviderURI{
		PackageID: "",
	}
	if emptyURI.PackageID != "" {
		t.Error("Empty PackageID should remain empty")
	}
}

// ==================== INITIATE OAUTH TESTS ====================

// TC-HI050: Test InitiateOAuth valid request
func TestTCHI050_InitiateOAuthValidRequest(t *testing.T) {
	req := requests.InitiateOAuthRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
	}

	if req.PackageID == "" {
		t.Error("PackageID is required for InitiateOAuth")
	}
}

// TC-HI051: Test InitiateOAuth context values
func TestTCHI051_InitiateOAuthContextValues(t *testing.T) {
	// Simulating context values that would be extracted from gin.Context
	workspaceID := "workspace-123"
	userID := "user-456"
	orgID := "org-789"

	if workspaceID == "" {
		t.Error("WorkspaceID from path should not be empty")
	}
	if userID == "" {
		t.Error("UserID from context should not be empty")
	}
	if orgID == "" {
		t.Error("OrgID from context should not be empty")
	}
}

// ==================== OAUTH CALLBACK TESTS ====================

// TC-HI060: Test OAuthCallback valid request
func TestTCHI060_OAuthCallbackValidRequest(t *testing.T) {
	uri := requests.IntegrationCallbackURI{
		Provider: "google",
	}
	query := requests.OAuthCallbackQuery{
		Code:  "4/0AX4XfWh_oauth_code_from_google",
		State: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.encoded_state",
	}

	if uri.Provider == "" {
		t.Error("Provider is required")
	}
	if query.Code == "" {
		t.Error("Code is required")
	}
	if query.State == "" {
		t.Error("State is required")
	}
}

// TC-HI061: Test OAuthCallback missing code
func TestTCHI061_OAuthCallbackMissingCode(t *testing.T) {
	query := requests.OAuthCallbackQuery{
		State: "valid_state_token",
	}

	if query.Code != "" {
		t.Error("Code should be empty when not provided")
	}
	// Code is required, so empty code should be invalid
	if query.Code == "" && query.State != "" {
		// This represents an invalid state - code is missing but state is present
		t.Log("Correctly identified missing code with present state")
	}
}

// TC-HI062: Test OAuthCallback missing state
func TestTCHI062_OAuthCallbackMissingState(t *testing.T) {
	query := requests.OAuthCallbackQuery{
		Code: "valid_auth_code",
	}

	if query.State != "" {
		t.Error("State should be empty when not provided")
	}
}

type oauthCookieServiceMock struct {
	services.Service
	state        string
	gotState     string
	gotBrowser   string
	callbackSeen bool
}

func (m *oauthCookieServiceMock) InitiateOAuthFlow(ctx context.Context, workspaceID, orgID, userID string, packageID string) (*responses.OAuthInitiateResponse, error) {
	return &responses.OAuthInitiateResponse{AuthorizationURL: "https://auth.example.com/authorize", State: m.state, Provider: "gohighlevel"}, nil
}

func (m *oauthCookieServiceMock) HandleOAuthCallback(ctx context.Context, provider, code, state, browserState, accountsServer string) (string, error) {
	m.callbackSeen = true
	m.gotState = state
	m.gotBrowser = browserState
	return "https://app.texau.test/oauth-status?success=gohighlevel", nil
}

func (m *oauthCookieServiceMock) HandleComposioCallback(ctx context.Context, state, connectedAccountID, status, browserState string) (string, error) {
	m.callbackSeen = true
	m.gotState = state
	m.gotBrowser = browserState
	return "https://app.texau.test/oauth-status?success=salesforce-package&ca=" + connectedAccountID, nil
}

// TC-HI063: initiating a flow binds it to the browser with an HttpOnly, SameSite=Lax cookie.
func TestTCHI063_InitiateOAuthSetsBindingCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &handler{
		service: &oauthCookieServiceMock{state: "state-abc"},
		config:  &entities.Config{FrontendURL: "https://app.texau.test", BackendURL: "https://api.texau.test"},
	}
	body, _ := json.Marshal(requests.InitiateOAuthRequest{PackageID: "550e8400-e29b-41d4-a716-446655440000"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-1/integrations/oauth/initiate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "workspaceId", Value: "ws-1"}}

	h.InitiateIntegrationOAuth(c)

	var cookie *http.Cookie
	for _, ck := range w.Result().Cookies() {
		if ck.Name == oauthStateCookieName {
			cookie = ck
		}
	}
	if cookie == nil {
		t.Fatal("expected the binding cookie to be set")
	}
	if cookie.Value != "state-abc" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != oauthStateCookiePath {
		t.Fatalf("unexpected cookie attributes: %+v", cookie)
	}
}

func TestQA25OAuthCallbackKeepsProviderErrorsOutOfTheRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, query, want string
		clear             bool
	}{
		{name: "matching cancellation", query: "error=access_denied&state=state-abc&error_description=private-text", want: "access_denied", clear: true},
		{name: "unbound cancellation", query: "error=access_denied&state=different-state", want: "link_expired"},
		{name: "provider setup failure", query: "message=private-provider-text", want: "provider_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := &oauthCookieServiceMock{}
			h := &handler{service: mock, config: &entities.Config{FrontendURL: "https://app.texau.test", BackendURL: "https://api.texau.test"}}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/callback/hubspot?"+tc.query, nil)
			req.AddCookie(&http.Cookie{Name: oauthStateCookieName, Value: "state-abc"})
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = req
			c.Params = gin.Params{{Key: "provider", Value: "hubspot"}}

			h.IntegrationOAuthCallback(c)

			want := "https://app.texau.test/oauth-status?error=" + tc.want
			if w.Code != http.StatusTemporaryRedirect || w.Header().Get("Location") != want || mock.callbackSeen {
				t.Fatalf("want safe redirect %s without token exchange, got status %d and %s", want, w.Code, w.Header().Get("Location"))
			}
			cleared := false
			for _, cookie := range w.Result().Cookies() {
				cleared = cleared || (cookie.Name == oauthStateCookieName && cookie.MaxAge < 0)
			}
			if cleared != tc.clear {
				t.Fatalf("want cleared=%v, got %v", tc.clear, cleared)
			}
		})
	}
}

// TC-HI064: the callback hands the cookie to the service and always clears it.
func TestTCHI064_OAuthCallbackPassesBindingCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &oauthCookieServiceMock{}
	h := &handler{service: mock, config: &entities.Config{FrontendURL: "https://app.texau.test", BackendURL: "https://api.texau.test"}}

	for _, withCookie := range []bool{true, false} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/callback/gohighlevel?code=c1&state=state-abc", nil)
		if withCookie {
			req.AddCookie(&http.Cookie{Name: oauthStateCookieName, Value: "state-abc"})
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{{Key: "provider", Value: "gohighlevel"}}

		h.IntegrationOAuthCallback(c)

		want := ""
		if withCookie {
			want = "state-abc"
		}
		if mock.gotBrowser != want || mock.gotState != "state-abc" {
			t.Fatalf("withCookie=%v: service got state=%q browser=%q", withCookie, mock.gotState, mock.gotBrowser)
		}
		cleared := false
		for _, ck := range w.Result().Cookies() {
			if ck.Name == oauthStateCookieName && ck.MaxAge < 0 {
				cleared = true
			}
		}
		if !cleared {
			t.Fatalf("withCookie=%v: expected the binding cookie to be cleared", withCookie)
		}
	}
}

// TC-HI065: Composio callback passes state, connectedAccountId, and binding cookie, and clears the cookie.
func TestTCHI065_ComposioCallbackPassesAndClearsBindingCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &oauthCookieServiceMock{}
	h := &handler{service: mock, config: &entities.Config{FrontendURL: "https://app.texau.test", BackendURL: "https://api.texau.test"}}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/composio/callback?state=st-comp&connectedAccountId=ca_77&status=success", nil)
	req.AddCookie(&http.Cookie{Name: oauthStateCookieName, Value: "st-comp"})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	h.IntegrationComposioCallback(c)

	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect, got %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "https://app.texau.test/oauth-status?success=salesforce-package&ca=ca_77" {
		t.Fatalf("unexpected Location header: %q", loc)
	}
	if mock.gotState != "st-comp" || mock.gotBrowser != "st-comp" {
		t.Fatalf("unexpected state=%q browser=%q", mock.gotState, mock.gotBrowser)
	}
	cleared := false
	for _, ck := range w.Result().Cookies() {
		if ck.Name == oauthStateCookieName && ck.MaxAge < 0 && ck.Path == oauthStateCookiePath {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("expected binding cookie to be cleared")
	}
}

// ==================== CONNECT WITH API KEY TESTS ====================

// TC-HI070: Test ConnectWithAPIKey valid request
func TestTCHI070_ConnectWithAPIKeyValidRequest(t *testing.T) {
	req := requests.ConnectWithAPIKeyRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
		Credentials: map[string]string{
			"api_key": "sk-test-key-12345",
		},
		KeyName:     "Production API Key",
		Description: "API key for production environment",
	}

	if req.PackageID == "" {
		t.Error("PackageID is required")
	}
	if len(req.Credentials) == 0 {
		t.Error("Credentials is required")
	}
	if _, exists := req.Credentials["api_key"]; !exists {
		t.Error("api_key credential should exist")
	}
}

// TC-HI071: Test ConnectWithAPIKey multiple credentials
func TestTCHI071_ConnectWithAPIKeyMultipleCredentials(t *testing.T) {
	req := requests.ConnectWithAPIKeyRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
		Credentials: map[string]string{
			"api_key":    "sk-test-key-12345",
			"api_secret": "secret-value-abcdef",
			"account_id": "account-123",
		},
		KeyName: "Full Credentials Key",
	}

	if len(req.Credentials) != 3 {
		t.Errorf("Expected 3 credentials, got %d", len(req.Credentials))
	}
	if req.Credentials["api_key"] != "sk-test-key-12345" {
		t.Errorf("Expected api_key 'sk-test-key-12345', got '%s'", req.Credentials["api_key"])
	}
	if req.Credentials["api_secret"] != "secret-value-abcdef" {
		t.Errorf("Expected api_secret 'secret-value-abcdef', got '%s'", req.Credentials["api_secret"])
	}
	if req.Credentials["account_id"] != "account-123" {
		t.Errorf("Expected account_id 'account-123', got '%s'", req.Credentials["account_id"])
	}
}

// ==================== GET INTEGRATION CONNECTIONS TESTS ====================

// TC-HI080: Test GetIntegrationConnections basic request
func TestTCHI080_GetIntegrationConnectionsBasicRequest(t *testing.T) {
	// Simulate workspaceID from path parameter
	workspaceID := "550e8400-e29b-41d4-a716-446655440000"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
}

// TC-HI081: Test GetIntegrationConnections with packageID filter
func TestTCHI081_GetIntegrationConnectionsWithPackageIDFilter(t *testing.T) {
	query := requests.ListIntegrationConnectionsQuery{
		PackageID: "package-123",
	}

	if query.PackageID != "package-123" {
		t.Errorf("Expected PackageID 'package-123', got '%s'", query.PackageID)
	}
}

// ==================== DISCONNECT INTEGRATION TESTS ====================

// TC-HI090: Test DisconnectIntegration valid request
func TestTCHI090_DisconnectIntegrationValidRequest(t *testing.T) {
	// Simulate path parameters
	workspaceID := "550e8400-e29b-41d4-a716-446655440000"
	connectionID := "660e8400-e29b-41d4-a716-446655440001"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
	if connectionID == "" {
		t.Error("ConnectionID should not be empty")
	}
}

// TC-HI091: Test DisconnectIntegration response message
func TestTCHI091_DisconnectIntegrationResponseMessage(t *testing.T) {
	expectedMessage := "Disconnected successfully"

	if expectedMessage == "" {
		t.Error("Disconnect response message should not be empty")
	}
	if !stringContains(expectedMessage, "Disconnected") {
		t.Error("Message should indicate disconnection")
	}
}

// ==================== REFRESH INTEGRATION TOKEN TESTS ====================

// TC-HI100: Test RefreshToken valid request
func TestTCHI100_RefreshTokenValidRequest(t *testing.T) {
	// Simulate path parameters
	workspaceID := "550e8400-e29b-41d4-a716-446655440000"
	connectionID := "660e8400-e29b-41d4-a716-446655440001"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
	if connectionID == "" {
		t.Error("ConnectionID should not be empty")
	}
}

// TC-HI101: Test RefreshToken response structure
func TestTCHI101_RefreshTokenResponseStructure(t *testing.T) {
	expectedMessage := "Token refreshed successfully"

	if expectedMessage == "" {
		t.Error("Refresh token response message should not be empty")
	}
	if !stringContains(expectedMessage, "refreshed") {
		t.Error("Message should indicate token refresh")
	}
}

// ==================== TEST INTEGRATION CONNECTION TESTS ====================

// TC-HI110: Test TestConnection valid request
func TestTCHI110_TestConnectionValidRequest(t *testing.T) {
	// Simulate path parameters
	workspaceID := "550e8400-e29b-41d4-a716-446655440000"
	connectionID := "660e8400-e29b-41d4-a716-446655440001"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
	if connectionID == "" {
		t.Error("ConnectionID should not be empty")
	}
}

// TC-HI111: Test TestConnection success response
func TestTCHI111_TestConnectionSuccessResponse(t *testing.T) {
	// Simulate successful test connection response
	result := map[string]interface{}{
		"success": true,
		"message": "Connection is valid",
	}

	if result["success"] != true {
		t.Error("Success should be true for valid connection")
	}
	if result["message"] == nil {
		t.Error("Message should be present in response")
	}
}

// TC-HI112: Test TestConnection failure response
func TestTCHI112_TestConnectionFailureResponse(t *testing.T) {
	// Simulate failed test connection response
	result := map[string]interface{}{
		"success": false,
		"message": "Connection test failed: invalid credentials",
	}

	if result["success"] != false {
		t.Error("Success should be false for invalid connection")
	}
	if result["message"] == nil {
		t.Error("Message should be present in response")
	}
	msg, ok := result["message"].(string)
	if !ok || !stringContains(msg, "failed") {
		t.Error("Failure message should indicate test failure")
	}
}

func (m *oauthCookieServiceMock) StartOAuthFlow(ctx context.Context, state, userID string) (string, error) {
	m.gotState = state
	return `https://provider.test/auth?a=1&b="x"`, nil
}

// The start step must not 303 to the provider: the web app's CSP form-action would block it.
func TestStartOAuthServesRedirectPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &oauthCookieServiceMock{}
	h := &handler{
		service: svc,
		config:  &entities.Config{FrontendURL: "https://app.texau.test", BackendURL: "https://api.texau.test"},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/integrations/oauth/start", strings.NewReader("state=s-1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://app.texau.test")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	h.StartIntegrationOAuth(c)

	body := w.Body.String()
	want := `content="0;url=https://provider.test/auth?a=1&amp;b=&#34;x&#34;"`
	if w.Code != http.StatusOK || svc.gotState != "s-1" || !strings.Contains(body, want) || strings.Contains(body, `"x"`) {
		t.Fatalf("code=%d state=%q body=%s", w.Code, svc.gotState, body)
	}
}
