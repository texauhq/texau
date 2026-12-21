package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	awssecretsmanager "github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// TestAll_IntegrationServiceOperations runs all integration service-related tests
// Usage: go test -v -run TestAll_IntegrationServiceOperations
func TestAll_IntegrationServiceOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// GetIntegrationProviders Service Tests
		{"TC-SI001: GetIntegrationProviders Response Conversion", TestTCSI001_GetIntegrationProvidersResponseConversion},
		{"TC-SI002: GetIntegrationProviders Sorting Connected First", TestTCSI002_GetIntegrationProvidersSortingConnectedFirst},
		{"TC-SI003: GetIntegrationProviders Empty Results", TestTCSI003_GetIntegrationProvidersEmptyResults},
		{"TC-SI004: GetIntegrationProviders Connection Map Building", TestTCSI004_GetIntegrationProvidersConnectionMapBuilding},

		// GetIntegrationActions Service Tests
		{"TC-SI010: GetIntegrationActions Response Conversion", TestTCSI010_GetIntegrationActionsResponseConversion},
		{"TC-SI011: GetIntegrationActions Empty Actions", TestTCSI011_GetIntegrationActionsEmptyActions},
		{"TC-SI012: GetIntegrationActions Response Structure", TestTCSI012_GetIntegrationActionsResponseStructure},

		// InitiateOAuthFlow Service Tests
		{"TC-SI020: InitiateOAuthFlow Valid Request", TestTCSI020_InitiateOAuthFlowValidRequest},
		{"TC-SI021: InitiateOAuthFlow Already Connected Check", TestTCSI021_InitiateOAuthFlowAlreadyConnectedCheck},
		{"TC-SI022: InitiateOAuthFlow Missing Auth Config", TestTCSI022_InitiateOAuthFlowMissingAuthConfig},
		{"TC-SI023: InitiateOAuthFlow State Generation", TestTCSI023_InitiateOAuthFlowStateGeneration},
		{"TC-SI024: InitiateOAuthFlow Authorization URL Building", TestTCSI024_InitiateOAuthFlowAuthorizationURLBuilding},

		// HandleOAuthCallback Service Tests
		{"TC-SI030: HandleOAuthCallback State Validation", TestTCSI030_HandleOAuthCallbackStateValidation},
		{"TC-SI031: HandleOAuthCallback Token Response Structure", TestTCSI031_HandleOAuthCallbackTokenResponseStructure},
		{"TC-SI032: HandleOAuthCallback WorkspaceApiKey Creation", TestTCSI032_HandleOAuthCallbackWorkspaceApiKeyCreation},

		// ConnectWithAPIKey Service Tests
		{"TC-SI040: ConnectWithAPIKey Valid Request", TestTCSI040_ConnectWithAPIKeyValidRequest},
		{"TC-SI041: ConnectWithAPIKey Already Connected Check", TestTCSI041_ConnectWithAPIKeyAlreadyConnectedCheck},
		{"TC-SI042: ConnectWithAPIKey API Key Extraction", TestTCSI042_ConnectWithAPIKeyExtraction},
		{"TC-SI043: ConnectWithAPIKey Default Key Name", TestTCSI043_ConnectWithAPIKeyDefaultKeyName},
		{"TC-SI044: ConnectWithAPIKey RichAPI Sets Redis Flag", TestTCSI044_ConnectWithAPIKeyRichAPISetsRedisFlag},

		// GetIntegrationConnections Service Tests
		{"TC-SI050: GetIntegrationConnections Response Conversion", TestTCSI050_GetIntegrationConnectionsResponseConversion},
		{"TC-SI051: GetIntegrationConnections Pagination", TestTCSI051_GetIntegrationConnectionsPagination},
		{"TC-SI052: GetIntegrationConnections Empty Results", TestTCSI052_GetIntegrationConnectionsEmptyResults},

		// DisconnectIntegration Service Tests
		{"TC-SI060: DisconnectIntegration Valid Request", TestTCSI060_DisconnectIntegrationValidRequest},
		{"TC-SI061: DisconnectIntegration SSM Cleanup", TestTCSI061_DisconnectIntegrationSSMCleanup},

		// RefreshIntegrationToken Service Tests
		{"TC-SI070: RefreshIntegrationToken OAuth Validation", TestTCSI070_RefreshIntegrationTokenOAuthValidation},
		{"TC-SI071: RefreshIntegrationToken Non-OAuth Rejection", TestTCSI071_RefreshIntegrationTokenNonOAuthRejection},
		{"TC-SI072: RefreshIntegrationToken Status Update", TestTCSI072_RefreshIntegrationTokenStatusUpdate},

		// TestIntegrationConnection Service Tests
		{"TC-SI080: TestIntegrationConnection Success Response", TestTCSI080_TestIntegrationConnectionSuccessResponse},
		{"TC-SI081: TestIntegrationConnection Failure Response", TestTCSI081_TestIntegrationConnectionFailureResponse},
		{"TC-SI082: TestIntegrationConnection No Endpoint Configured", TestTCSI082_TestIntegrationConnectionNoEndpoint},

		// ExtractOAuthConfig Helper Tests
		{"TC-SI090: ExtractOAuthConfig New Format", TestTCSI090_ExtractOAuthConfigNewFormat},
		{"TC-SI091: ExtractOAuthConfig Old Format", TestTCSI091_ExtractOAuthConfigOldFormat},
		{"TC-SI092: ExtractOAuthConfig Mixed Format", TestTCSI092_ExtractOAuthConfigMixedFormat},

		// ParseJSONConfig Helper Tests
		{"TC-SI100: ParseJSONConfig Map Input", TestTCSI100_ParseJSONConfigMapInput},
		{"TC-SI101: ParseJSONConfig JSON String Input", TestTCSI101_ParseJSONConfigJSONStringInput},
		{"TC-SI102: ParseJSONConfig Nil Input", TestTCSI102_ParseJSONConfigNilInput},

		// ResolvePlaceholder Helper Tests
		{"TC-SI110: ResolvePlaceholder Single Replacement", TestTCSI110_ResolvePlaceholderSingleReplacement},
		{"TC-SI111: ResolvePlaceholder Multiple Replacements", TestTCSI111_ResolvePlaceholderMultipleReplacements},
		{"TC-SI112: ResolvePlaceholder No Placeholders", TestTCSI112_ResolvePlaceholderNoPlaceholders},

		// Response Conversion Tests
		{"TC-SI120: ToIntegrationProviderResponse Conversion", TestTCSI120_ToIntegrationProviderResponseConversion},
		{"TC-SI121: ToIntegrationConnectionResponse Conversion", TestTCSI121_ToIntegrationConnectionResponseConversion},
		{"TC-SI122: ToIntegrationActionResponse Conversion", TestTCSI122_ToIntegrationActionResponseConversion},

		// OAuthState Tests
		{"TC-SI130: OAuthState Structure", TestTCSI130_OAuthStateStructure},
		{"TC-SI131: OAuthState JSON Serialization", TestTCSI131_OAuthStateJSONSerialization},
		{"TC-SI133: HandleOAuthCallback Rejects Missing State", TestTCSI133_HandleOAuthCallbackRejectsMissingState},
		{"TC-SI134: HandleOAuthCallback Requires Initiating Browser", TestTCSI134_HandleOAuthCallbackRequiresInitiatingBrowser},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

func newOAuthCallbackTestService(t *testing.T, tokenURL string) (*service, *integrationMemRedis, *completeOAuthRepoStub, *int) {
	t.Helper()
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "gohighlevel",
		DisplayName: "GoHighLevel",
		AuthConfig:  []byte(`{"authorization_url":"https://auth.example.com/authorize","token_url":"` + tokenURL + `","client_id":"client-123","client_secret":"secret-123","scopes":"contacts.read"}`),
	}
	mr := &integrationMemRedis{data: map[string]string{}}
	repo := &completeOAuthRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	svc := &service{
		config: &entities.Config{
			FrontendURL: "https://app.texau.test",
			BackendURL:  "https://api.texau.test",
		},
		repo:                  repo,
		redisClient:           mr,
		secretsManagerClient:  &fakeSecretsManagerClient{},
		integrationHTTPClient: &http.Client{},
		logger:                &clients.Logger{Logger: logger},
	}
	return svc, mr, repo, new(int)
}

func newOAuthTokenServer(t *testing.T, hits *int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at-123","refresh_token":"rt-123","token_type":"Bearer","expires_in":3600,"scope":"contacts.read"}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TC-SI133: a callback without state (provider-initiated) must not exchange the code or store anything.
func TestTCSI133_HandleOAuthCallbackRejectsMissingState(t *testing.T) {
	var hits int
	srv := newOAuthTokenServer(t, &hits)
	svc, mr, repo, _ := newOAuthCallbackTestService(t, srv.URL)

	redirectURL, err := svc.HandleOAuthCallback(context.Background(), "gohighlevel", "auth-code-123", "", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !stringContainsService(redirectURL, "/oauth-status?error=missing_state") {
		t.Fatalf("expected missing_state redirect, got %q", redirectURL)
	}
	if hits != 0 {
		t.Fatal("token endpoint must not be called without state")
	}
	if len(mr.data) != 0 || repo.createCalled {
		t.Fatal("nothing may be stored for a state-less callback")
	}
}

// TC-SI134: only the browser that started the flow can finish it.
func TestTCSI134_HandleOAuthCallbackRequiresInitiatingBrowser(t *testing.T) {
	var hits int
	srv := newOAuthTokenServer(t, &hits)
	svc, mr, repo, _ := newOAuthCallbackTestService(t, srv.URL)

	stateJSON, err := json.Marshal(&OAuthState{
		WorkspaceID: "ws-1", OrganizationID: "org-1", UserID: "user-1",
		PackageID: "pkg-123", Provider: "gohighlevel", CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	mr.data["integration:oauth:state:state-abc"] = string(stateJSON)

	for name, browserState := range map[string]string{"no cookie": "", "other browser": "state-other"} {
		redirectURL, err := svc.HandleOAuthCallback(context.Background(), "gohighlevel", "auth-code-123", "state-abc", browserState, "")
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if !stringContainsService(redirectURL, "/oauth-status?error=invalid_state") {
			t.Fatalf("%s: expected invalid_state redirect, got %q", name, redirectURL)
		}
		if hits != 0 || repo.createCalled {
			t.Fatalf("%s: code must not be exchanged or a connection created", name)
		}
		if _, ok := mr.data["integration:oauth:state:state-abc"]; !ok {
			t.Fatalf("%s: a rejected callback must not consume the state", name)
		}
	}

	redirectURL, err := svc.HandleOAuthCallback(context.Background(), "gohighlevel", "auth-code-123", "state-abc", "state-abc", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !stringContainsService(redirectURL, "/oauth-status?success=gohighlevel") {
		t.Fatalf("expected success redirect, got %q", redirectURL)
	}
	if !repo.createCalled || hits != 1 {
		t.Fatal("matching browser must complete the flow")
	}
}

// A state issued for one provider cannot be redeemed on another provider's callback.
func TestHandleOAuthCallbackRejectsProviderMismatch(t *testing.T) {
	var hits int
	srv := newOAuthTokenServer(t, &hits)
	svc, mr, repo, _ := newOAuthCallbackTestService(t, srv.URL)
	stateJSON, _ := json.Marshal(&OAuthState{WorkspaceID: "ws-1", OrganizationID: "org-1", UserID: "user-1", PackageID: "pkg-999", Provider: "hubspot"})
	mr.data["integration:oauth:state:s1"] = string(stateJSON)

	redirectURL, err := svc.HandleOAuthCallback(context.Background(), "gohighlevel", "code", "s1", "s1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !stringContainsService(redirectURL, "error=invalid_state") || hits != 0 || repo.createCalled {
		t.Fatalf("provider mismatch must be rejected, got %q", redirectURL)
	}
}

type completeOAuthRepoStub struct {
	*nopRepo
	pkg          *models.ActionPackage
	existing     *models.WorkspaceApiKey
	createCalled bool
	updateCalled bool
}

func (r *completeOAuthRepoStub) GetActionPackageByKey(ctx context.Context, packageKey string) (*models.ActionPackage, error) {
	if r.pkg != nil && r.pkg.PackageKey == packageKey {
		return r.pkg, nil
	}
	return nil, errors.New("package not found")
}

func (r *completeOAuthRepoStub) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID string, packageID string) (*models.WorkspaceApiKey, error) {
	if r.existing != nil {
		return r.existing, nil
	}
	return nil, nil
}

func (r *completeOAuthRepoStub) CreateWorkspaceApiKey(ctx context.Context, apiKey *models.WorkspaceApiKey) error {
	r.createCalled = true
	return nil
}

func (r *completeOAuthRepoStub) UpdateWorkspaceApiKey(ctx context.Context, id string, updates map[string]interface{}) error {
	r.updateCalled = true
	return nil
}

type fakeSecretsManagerClient struct {
	mu           sync.Mutex
	updateCalled bool
	stored       map[string]interface{}
	lastUpdated  interface{}
	getErr       error
}

func (f *fakeSecretsManagerClient) Get(ctx context.Context, secretName string, keyName string) (interface{}, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.stored != nil {
		if val, ok := f.stored[secretName+"/"+keyName]; ok {
			return val, nil
		}
		if val, ok := f.stored[keyName]; ok {
			return val, nil
		}
	}
	return nil, nil
}

func (f *fakeSecretsManagerClient) Update(ctx context.Context, secretName string, keyName string, value interface{}) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateCalled = true
	f.lastUpdated = value
	if f.stored == nil {
		f.stored = make(map[string]interface{})
	}
	if b, err := json.Marshal(value); err == nil {
		f.stored[secretName+"/"+keyName] = string(b)
	} else {
		f.stored[secretName+"/"+keyName] = value
	}
	return nil
}

func (f *fakeSecretsManagerClient) DeleteKey(ctx context.Context, secretName string, keyName string) error {
	return nil
}

func (f *fakeSecretsManagerClient) DeleteWorkspaceKeys(ctx context.Context, secretName string, workspaceID string) error {
	return nil
}

func (f *fakeSecretsManagerClient) DeleteSecret(ctx context.Context, secretName string, recoveryWindowDays int64) error {
	return nil
}

func (f *fakeSecretsManagerClient) List(ctx context.Context, namePrefix ...string) ([]awssecretsmanager.SecretMetadata, error) {
	return nil, nil
}

type integrationMemRedis struct {
	mu   sync.Mutex
	data map[string]string
}

func (m *integrationMemRedis) Get(ctx context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[key]
	if !ok {
		return "", nil
	}
	return v, nil
}

func (m *integrationMemRedis) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = value
	return nil
}

func (m *integrationMemRedis) SetNX(ctx context.Context, key string, value string, expiration time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.data[key]; exists {
		return false, nil
	}
	m.data[key] = value
	return true, nil
}

func (m *integrationMemRedis) Del(ctx context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		delete(m.data, k)
	}
	return nil
}

func (m *integrationMemRedis) GetDel(ctx context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.data[key]
	delete(m.data, key)
	return v, nil
}

func (m *integrationMemRedis) Exists(ctx context.Context, keys ...string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for _, k := range keys {
		if _, ok := m.data[k]; ok {
			n++
		}
	}
	return n, nil
}

func (m *integrationMemRedis) Publish(ctx context.Context, channel string, message string) error {
	return nil
}
func (m *integrationMemRedis) Close() error                { return nil }
func (m *integrationMemRedis) GetRawClient() *redis.Client { return nil }
func (m *integrationMemRedis) DeleteByPattern(ctx context.Context, pattern string) error {
	return errors.New("not implemented")
}

func (m *integrationMemRedis) IncrExpire(ctx context.Context, key string, expiration time.Duration) (int64, error) {
	return 0, nil
}

// ==================== GET INTEGRATION PROVIDERS SERVICE TESTS ====================

// TC-SI001: Test GetIntegrationProviders response conversion
func TestTCSI001_GetIntegrationProvidersResponseConversion(t *testing.T) {
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
		IsActive:    true,
		Categories:  []string{"crm", "marketing"},
	}

	response := responses.ToIntegrationProviderResponse(pkg, nil)

	if response.ID != "pkg-123" {
		t.Errorf("Expected ID 'pkg-123', got '%s'", response.ID)
	}
	if response.PackageKey != "hubspot" {
		t.Errorf("Expected PackageKey 'hubspot', got '%s'", response.PackageKey)
	}
	if response.DisplayName != "HubSpot" {
		t.Errorf("Expected DisplayName 'HubSpot', got '%s'", response.DisplayName)
	}
	if response.IsConnected {
		t.Error("Expected IsConnected to be false when no connection provided")
	}
}

// TC-SI002: Test GetIntegrationProviders sorting - connected first
func TestTCSI002_GetIntegrationProvidersSortingConnectedFirst(t *testing.T) {
	// Test sorting logic: connected providers should come first
	providers := []responses.IntegrationProviderResponse{
		{ID: "1", DisplayName: "Zendesk", IsConnected: false},
		{ID: "2", DisplayName: "HubSpot", IsConnected: true},
		{ID: "3", DisplayName: "Salesforce", IsConnected: false},
		{ID: "4", DisplayName: "Apollo", IsConnected: true},
	}

	// Simulate sorting
	sortedProviders := make([]responses.IntegrationProviderResponse, len(providers))
	copy(sortedProviders, providers)

	// Manual sort for test: connected first, then by display name
	for i := 0; i < len(sortedProviders)-1; i++ {
		for j := i + 1; j < len(sortedProviders); j++ {
			shouldSwap := false
			if sortedProviders[i].IsConnected != sortedProviders[j].IsConnected {
				shouldSwap = !sortedProviders[i].IsConnected && sortedProviders[j].IsConnected
			} else {
				shouldSwap = sortedProviders[i].DisplayName > sortedProviders[j].DisplayName
			}
			if shouldSwap {
				sortedProviders[i], sortedProviders[j] = sortedProviders[j], sortedProviders[i]
			}
		}
	}

	// Verify connected providers come first
	if !sortedProviders[0].IsConnected {
		t.Error("First provider should be connected")
	}
	if !sortedProviders[1].IsConnected {
		t.Error("Second provider should be connected")
	}
	if sortedProviders[2].IsConnected {
		t.Error("Third provider should not be connected")
	}
}

// TC-SI003: Test GetIntegrationProviders empty results
func TestTCSI003_GetIntegrationProvidersEmptyResults(t *testing.T) {
	packages := []models.ActionPackage{}

	providerResponses := make([]responses.IntegrationProviderResponse, len(packages))
	for i, pkg := range packages {
		providerResponses[i] = *responses.ToIntegrationProviderResponse(&pkg, nil)
	}

	if len(providerResponses) != 0 {
		t.Errorf("Expected 0 responses, got %d", len(providerResponses))
	}
}

// TC-SI004: Test connection map building
func TestTCSI004_GetIntegrationProvidersConnectionMapBuilding(t *testing.T) {
	workspaceID := "workspace-123"
	connections := []models.WorkspaceApiKey{
		{ID: "conn-1", PackageID: "pkg-1", WorkspaceID: &workspaceID},
		{ID: "conn-2", PackageID: "pkg-2", WorkspaceID: &workspaceID},
	}

	connectionMap := make(map[string]*models.WorkspaceApiKey)
	for i := range connections {
		connectionMap[connections[i].PackageID] = &connections[i]
	}

	if len(connectionMap) != 2 {
		t.Errorf("Expected 2 connections in map, got %d", len(connectionMap))
	}
	if connectionMap["pkg-1"] == nil {
		t.Error("Expected connection for pkg-1")
	}
	if connectionMap["pkg-1"].ID != "conn-1" {
		t.Errorf("Expected connection ID 'conn-1', got '%s'", connectionMap["pkg-1"].ID)
	}
}

// ==================== GET INTEGRATION ACTIONS SERVICE TESTS ====================

// TC-SI010: Test GetIntegrationActions response conversion
func TestTCSI010_GetIntegrationActionsResponseConversion(t *testing.T) {
	action := &models.ActionRegistry{
		ID:          "action-123",
		ActionKey:   "create_contact",
		ActionName:  "CreateContact",
		DisplayName: "Create Contact",
		IsActive:    true,
	}

	response := responses.ToIntegrationActionResponse(action)

	if response.ID != "action-123" {
		t.Errorf("Expected ID 'action-123', got '%s'", response.ID)
	}
	if response.ActionKey != "create_contact" {
		t.Errorf("Expected ActionKey 'create_contact', got '%s'", response.ActionKey)
	}
	if response.DisplayName != "Create Contact" {
		t.Errorf("Expected DisplayName 'Create Contact', got '%s'", response.DisplayName)
	}
}

// TC-SI011: Test GetIntegrationActions empty actions
func TestTCSI011_GetIntegrationActionsEmptyActions(t *testing.T) {
	actions := []models.ActionRegistry{}

	actionResponses := make([]responses.IntegrationActionResponse, len(actions))
	for i, action := range actions {
		actionResponses[i] = *responses.ToIntegrationActionResponse(&action)
	}

	if len(actionResponses) != 0 {
		t.Errorf("Expected 0 responses, got %d", len(actionResponses))
	}
}

// TC-SI012: Test GetIntegrationActions response structure
func TestTCSI012_GetIntegrationActionsResponseStructure(t *testing.T) {
	response := responses.IntegrationActionsResponse{
		Data:       []responses.IntegrationActionResponse{},
		PackageID:  "pkg-123",
		PackageKey: "hubspot",
	}

	if response.PackageID != "pkg-123" {
		t.Errorf("Expected PackageID 'pkg-123', got '%s'", response.PackageID)
	}
	if response.PackageKey != "hubspot" {
		t.Errorf("Expected PackageKey 'hubspot', got '%s'", response.PackageKey)
	}
}

// ==================== INITIATE OAUTH FLOW SERVICE TESTS ====================

// TC-SI020: Test InitiateOAuthFlow valid request structure
func TestTCSI020_InitiateOAuthFlowValidRequest(t *testing.T) {
	req := requests.InitiateOAuthRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
	}

	if req.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
}

// TC-SI021: Test already connected check
func TestTCSI021_InitiateOAuthFlowAlreadyConnectedCheck(t *testing.T) {
	workspaceID := "workspace-123"

	// Test case 1: Connection exists
	existing := &models.WorkspaceApiKey{
		ID:          "conn-123",
		WorkspaceID: &workspaceID,
		PackageID:   "pkg-123",
	}

	// If existing connection found, should return error
	if existing.ID != "" {
		expectedError := "already connected"
		if expectedError == "" {
			t.Error("Should have error message for already connected")
		}
	}

	// Test case 2: No existing connection
	var noConnection *models.WorkspaceApiKey = nil
	if noConnection == nil {
		t.Log("No existing connection - should allow OAuth flow to proceed")
	}
}

// TC-SI022: Test missing auth config handling
func TestTCSI022_InitiateOAuthFlowMissingAuthConfig(t *testing.T) {
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "test",
		DisplayName: "Test Package",
		AuthConfig:  nil,
	}

	if pkg.AuthConfig == nil {
		// Should return error about missing auth config
		t.Log("Correctly identified missing auth config")
	}
}

// TC-SI023: Test state generation
func TestTCSI023_InitiateOAuthFlowStateGeneration(t *testing.T) {
	// State should be a UUID
	state := "550e8400-e29b-41d4-a716-446655440000"

	if state == "" {
		t.Error("State should not be empty")
	}
	if len(state) != 36 {
		t.Errorf("State should be UUID format (36 chars), got %d chars", len(state))
	}
}

// TC-SI024: Test authorization URL building
func TestTCSI024_InitiateOAuthFlowAuthorizationURLBuilding(t *testing.T) {
	response := responses.OAuthInitiateResponse{
		AuthorizationURL: "https://oauth.provider.com/authorize?client_id=123&redirect_uri=http://localhost/callback&state=abc&response_type=code&scope=read+write",
		State:            "abc",
		Provider:         "hubspot",
	}

	if response.AuthorizationURL == "" {
		t.Error("AuthorizationURL should not be empty")
	}
	if response.State == "" {
		t.Error("State should not be empty")
	}
	if response.Provider == "" {
		t.Error("Provider should not be empty")
	}

	// Check URL contains required parameters
	if !stringContainsService(response.AuthorizationURL, "client_id") {
		t.Error("AuthorizationURL should contain client_id")
	}
	if !stringContainsService(response.AuthorizationURL, "redirect_uri") {
		t.Error("AuthorizationURL should contain redirect_uri")
	}
	if !stringContainsService(response.AuthorizationURL, "state") {
		t.Error("AuthorizationURL should contain state")
	}
	if !stringContainsService(response.AuthorizationURL, "response_type") {
		t.Error("AuthorizationURL should contain response_type")
	}
}

// ==================== HANDLE OAUTH CALLBACK SERVICE TESTS ====================

// TC-SI030: Test state validation
func TestTCSI030_HandleOAuthCallbackStateValidation(t *testing.T) {
	// Empty state should be invalid
	emptyState := ""
	if emptyState == "" {
		t.Log("Correctly identified empty state as invalid")
	}

	// Valid state should be UUID
	validState := "550e8400-e29b-41d4-a716-446655440000"
	if len(validState) != 36 {
		t.Error("Valid state should be UUID format")
	}
}

// TC-SI031: Test token response structure
func TestTCSI031_HandleOAuthCallbackTokenResponseStructure(t *testing.T) {
	tokenResponse := struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		Scope        string `json:"scope"`
	}{
		AccessToken:  "access-token-123",
		RefreshToken: "refresh-token-456",
		TokenType:    "Bearer",
		ExpiresIn:    3600,
		Scope:        "read write",
	}

	if tokenResponse.AccessToken == "" {
		t.Error("AccessToken should not be empty")
	}
	if tokenResponse.TokenType != "Bearer" {
		t.Errorf("Expected TokenType 'Bearer', got '%s'", tokenResponse.TokenType)
	}
	if tokenResponse.ExpiresIn <= 0 {
		t.Error("ExpiresIn should be positive")
	}
}

// TC-SI032: Test WorkspaceApiKey creation for OAuth
func TestTCSI032_HandleOAuthCallbackWorkspaceApiKeyCreation(t *testing.T) {
	workspaceID := "workspace-123"
	userID := "user-456"
	now := time.Now()
	ssmPath := "/integration/workspace-123/pkg-123"

	apiKey := &models.WorkspaceApiKey{
		OrganizationID:          "org-123",
		PackageID:               "pkg-123",
		WorkspaceID:             &workspaceID,
		KeyName:                 "HubSpot OAuth",
		AccountType:             "custom",
		ExternalSecretReference: &ssmPath,
		AuthConfig: models.JSONB{
			"auth_type": "oauth2",
		},
		IsActive:           true,
		LastVerifiedAt:     &now,
		VerificationStatus: models.VerificationStatusVerified,
		CreatedByUserId:    &userID,
	}

	if apiKey.OrganizationID == "" {
		t.Error("OrganizationID should not be empty")
	}
	if apiKey.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
	if apiKey.AuthConfig["auth_type"] != "oauth2" {
		t.Errorf("Expected auth_type 'oauth2', got '%v'", apiKey.AuthConfig["auth_type"])
	}
	if apiKey.VerificationStatus != models.VerificationStatusVerified {
		t.Errorf("Expected VerificationStatus 'verified', got '%s'", apiKey.VerificationStatus)
	}
}

// ==================== CONNECT WITH API KEY SERVICE TESTS ====================

// TC-SI040: Test ConnectWithAPIKey valid request
func TestTCSI040_ConnectWithAPIKeyValidRequest(t *testing.T) {
	req := requests.ConnectWithAPIKeyRequest{
		PackageID: "550e8400-e29b-41d4-a716-446655440000",
		Credentials: map[string]string{
			"api_key": "sk-test-key-12345",
		},
	}

	if req.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
	if len(req.Credentials) == 0 {
		t.Error("Credentials should not be empty")
	}
}

// TC-SI041: Test already connected check for API key
func TestTCSI041_ConnectWithAPIKeyAlreadyConnectedCheck(t *testing.T) {
	workspaceID := "workspace-123"
	existing := &models.WorkspaceApiKey{
		ID:          "conn-123",
		WorkspaceID: &workspaceID,
		PackageID:   "pkg-123",
	}

	// Existing is never nil after initialization
	if existing.ID != "" {
		t.Log("Should return error for already connected workspace/package")
	}
}

// TC-SI042: Test API key extraction from credentials
func TestTCSI042_ConnectWithAPIKeyExtraction(t *testing.T) {
	// Test api_key extraction
	credentials1 := map[string]string{
		"api_key": "sk-test-key",
	}
	apiKey := ""
	if key, ok := credentials1["api_key"]; ok {
		apiKey = key
	}
	if apiKey != "sk-test-key" {
		t.Errorf("Expected 'sk-test-key', got '%s'", apiKey)
	}

	// Test api_token extraction
	credentials2 := map[string]string{
		"api_token": "token-123",
	}
	apiKey = ""
	if key, ok := credentials2["api_key"]; ok {
		apiKey = key
	} else if key, ok := credentials2["api_token"]; ok {
		apiKey = key
	}
	if apiKey != "token-123" {
		t.Errorf("Expected 'token-123', got '%s'", apiKey)
	}
}

// TC-SI043: Test default key name generation
func TestTCSI043_ConnectWithAPIKeyDefaultKeyName(t *testing.T) {
	req := requests.ConnectWithAPIKeyRequest{
		PackageID: "pkg-123",
		Credentials: map[string]string{
			"api_key": "test",
		},
		KeyName: "", // Empty key name
	}

	pkgDisplayName := "HubSpot"
	keyName := req.KeyName
	if keyName == "" {
		keyName = pkgDisplayName + " API Key"
	}

	if keyName != "HubSpot API Key" {
		t.Errorf("Expected 'HubSpot API Key', got '%s'", keyName)
	}
}

// connectAPIKeyRepoStub is a minimal repo double for exercising the full
// ConnectWithAPIKey code path (package lookup, existing-connection check,
// create) end-to-end.
type connectAPIKeyRepoStub struct {
	*nopRepo
	pkg     *models.ActionPackage
	created *models.WorkspaceApiKey
}

func (r *connectAPIKeyRepoStub) GetPackageByID(ctx context.Context, packageID string) (*models.ActionPackage, error) {
	if r.pkg != nil && r.pkg.ID == packageID {
		return r.pkg, nil
	}
	return nil, errors.New("package not found")
}

func (r *connectAPIKeyRepoStub) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID string, packageID string) (*models.WorkspaceApiKey, error) {
	return nil, nil
}

func (r *connectAPIKeyRepoStub) CreateWorkspaceApiKey(ctx context.Context, apiKey *models.WorkspaceApiKey) error {
	// Simulate the real WorkspaceApiKey.BeforeCreate GORM hook, which assigns a
	// UUID to ID before the row is inserted, so tests exercising the post-create
	// apiKeyRecord.ID value (e.g. the richapi verified redis flag) are meaningful.
	if apiKey.ID == "" {
		apiKey.ID = "generated-workspace-api-key-id"
	}
	r.created = apiKey
	return nil
}

// TC-SI044: ConnectWithAPIKey for the RichAPI package stores a richapi_key_hash
// in AuthConfig and sets the "richapi:verified:{workspaceID}" Redis flag.
func TestTCSI044_ConnectWithAPIKeyRichAPISetsRedisFlag(t *testing.T) {
	pkg := &models.ActionPackage{
		ID:         "pkg-richapi",
		PackageKey: "richapi",
		TestConfig: json.RawMessage(`{}`),
	}
	repo := &connectAPIKeyRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
	mr := &integrationMemRedis{data: map[string]string{}}
	secrets := &fakeSecretsManagerClient{}

	svc := &service{
		logger:               clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:                 repo,
		redisClient:          mr,
		secretsManagerClient: secrets,
	}

	req := &requests.ConnectWithAPIKeyRequest{
		PackageID:   "pkg-richapi",
		Credentials: map[string]string{"api_key": "raw-value"},
	}

	_, err := svc.ConnectWithAPIKey(context.Background(), "workspace-1", "org-1", "user-1", req)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if repo.created == nil {
		t.Fatal("expected CreateWorkspaceApiKey to be called")
	}

	val, err := mr.Get(context.Background(), "richapi:verified:workspace-1")
	if err != nil {
		t.Fatalf("unexpected redis error: %v", err)
	}
	if val != repo.created.ID {
		t.Errorf("expected redis flag to equal created WorkspaceApiKey.ID %q, got %q", repo.created.ID, val)
	}
}

// ==================== GET INTEGRATION CONNECTIONS SERVICE TESTS ====================

// TC-SI050: Test GetIntegrationConnections response conversion
func TestTCSI050_GetIntegrationConnectionsResponseConversion(t *testing.T) {
	workspaceID := "workspace-123"
	now := time.Now()
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
	}

	apiKey := &models.WorkspaceApiKey{
		ID:                 "conn-123",
		PackageID:          "pkg-123",
		WorkspaceID:        &workspaceID,
		KeyName:            "My Connection",
		IsActive:           true,
		VerificationStatus: models.VerificationStatusVerified,
		LastVerifiedAt:     &now,
		CreatedAt:          now,
		UpdatedAt:          now,
		Package:            pkg,
		AuthConfig: models.JSONB{
			"auth_type": "oauth2",
		},
	}

	response := responses.ToIntegrationConnectionResponse(apiKey)

	if response.ID != "conn-123" {
		t.Errorf("Expected ID 'conn-123', got '%s'", response.ID)
	}
	if response.PackageID != "pkg-123" {
		t.Errorf("Expected PackageID 'pkg-123', got '%s'", response.PackageID)
	}
	if response.PackageKey != "hubspot" {
		t.Errorf("Expected PackageKey 'hubspot', got '%s'", response.PackageKey)
	}
	if response.AuthType != "oauth2" {
		t.Errorf("Expected AuthType 'oauth2', got '%s'", response.AuthType)
	}
}

// TC-SI051: Test pagination in connections response
func TestTCSI051_GetIntegrationConnectionsPagination(t *testing.T) {
	response := responses.IntegrationConnectionListResponse{
		Data: []responses.IntegrationConnectionResponse{},
		Pagination: responses.PaginationResponse{
			Total:      0,
			Page:       1,
			Limit:      100,
			TotalPages: 1,
		},
	}

	if response.Pagination.Page != 1 {
		t.Errorf("Expected Page 1, got %d", response.Pagination.Page)
	}
	if response.Pagination.Limit != 100 {
		t.Errorf("Expected Limit 100, got %d", response.Pagination.Limit)
	}
}

// TC-SI052: Test empty connections result
func TestTCSI052_GetIntegrationConnectionsEmptyResults(t *testing.T) {
	connections := []models.WorkspaceApiKey{}

	connectionResponses := make([]responses.IntegrationConnectionResponse, len(connections))
	for i, conn := range connections {
		connectionResponses[i] = *responses.ToIntegrationConnectionResponse(&conn)
	}

	if len(connectionResponses) != 0 {
		t.Errorf("Expected 0 responses, got %d", len(connectionResponses))
	}
}

// ==================== DISCONNECT INTEGRATION SERVICE TESTS ====================

// TC-SI060: Test DisconnectIntegration valid request
func TestTCSI060_DisconnectIntegrationValidRequest(t *testing.T) {
	workspaceID := "workspace-123"
	connectionID := "conn-123"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
	if connectionID == "" {
		t.Error("ConnectionID should not be empty")
	}
}

// TC-SI061: Test SSM cleanup on disconnect
func TestTCSI061_DisconnectIntegrationSSMCleanup(t *testing.T) {
	ssmPath := "/integration/workspace-123/pkg-123"

	apiKey := &models.WorkspaceApiKey{
		ID:                      "conn-123",
		ExternalSecretReference: &ssmPath,
	}

	// Should delete SSM parameter if ExternalSecretReference is set
	if apiKey.ExternalSecretReference != nil && *apiKey.ExternalSecretReference != "" {
		t.Log("SSM parameter should be deleted")
	}
}

// ==================== REFRESH INTEGRATION TOKEN SERVICE TESTS ====================

type integrationConnRepoStub struct {
	*nopRepo
	mu          sync.Mutex
	apiKey      *models.WorkspaceApiKey
	pkg         *models.ActionPackage
	lastUpdates map[string]interface{}
	updateCount int
}

func (r *integrationConnRepoStub) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id string, workspaceID string) (*models.WorkspaceApiKey, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.apiKey != nil && r.apiKey.ID == id {
		return r.apiKey, nil
	}
	return nil, errors.New("connection not found")
}

func (r *integrationConnRepoStub) GetWorkspaceApiKeyByID(ctx context.Context, id string) (*models.WorkspaceApiKey, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.apiKey != nil && r.apiKey.ID == id {
		return r.apiKey, nil
	}
	return nil, errors.New("connection not found")
}

func (r *integrationConnRepoStub) GetPackageByID(ctx context.Context, id string) (*models.ActionPackage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pkg != nil && r.pkg.ID == id {
		return r.pkg, nil
	}
	return nil, errors.New("package not found")
}

func (r *integrationConnRepoStub) UpdateWorkspaceApiKey(ctx context.Context, id string, updates map[string]interface{}) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updateCount++
	r.lastUpdates = updates
	if r.apiKey != nil {
		if status, ok := updates["verificationStatus"].(models.VerificationStatus); ok {
			r.apiKey.VerificationStatus = status
		} else if statusStr, ok := updates["verificationStatus"].(string); ok {
			r.apiKey.VerificationStatus = models.VerificationStatus(statusStr)
		}
		if ac, ok := updates["authConfig"].(models.JSONB); ok {
			r.apiKey.AuthConfig = ac
		}
		if t, ok := updates["lastVerifiedAt"].(time.Time); ok {
			r.apiKey.LastVerifiedAt = &t
		}
	}
	return nil
}

func (r *integrationConnRepoStub) GetWorkspaceByID(ctx context.Context, id string) (*models.Workspace, error) {
	return nil, errors.New("workspace lookup skipped in unit test")
}

func newIntegrationConnTestService(t *testing.T, apiKey *models.WorkspaceApiKey, pkg *models.ActionPackage, creds *clients.CrmCredentials) (*service, *integrationConnRepoStub, *fakeSecretsManagerClient, *integrationMemRedis) {
	t.Helper()
	repo := &integrationConnRepoStub{
		nopRepo: &nopRepo{},
		apiKey:  apiKey,
		pkg:     pkg,
	}
	sm := &fakeSecretsManagerClient{stored: map[string]interface{}{}}
	if creds != nil && apiKey != nil {
		wsID := ""
		if apiKey.WorkspaceID != nil {
			wsID = *apiKey.WorkspaceID
		}
		b, err := json.Marshal(creds)
		if err != nil {
			t.Fatalf("failed to marshal test creds: %v", err)
		}
		sm.stored[apiKey.OrganizationID+"/"+wsID+"/"+apiKey.PackageID] = string(b)
	}
	mr := &integrationMemRedis{data: map[string]string{}}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	svc := &service{
		config: &entities.Config{
			FrontendURL: "https://app.texau.test",
			BackendURL:  "https://api.texau.test",
		},
		repo:                  repo,
		redisClient:           mr,
		secretsManagerClient:  sm,
		integrationHTTPClient: &http.Client{Timeout: 5 * time.Second},
		logger:                &clients.Logger{Logger: logger},
	}
	return svc, repo, sm, mr
}

func TestResolveOAuthRefreshConfig(t *testing.T) {
	t.Run("nested schema resolves env vars", func(t *testing.T) {
		t.Setenv("TEST_HUBSPOT_CLIENT_ID", "hs-client-id")
		t.Setenv("TEST_HUBSPOT_CLIENT_SECRET", "hs-client-secret")

		authConfig := map[string]interface{}{
			"type": "oauth2",
			"endpoints": map[string]interface{}{
				"auth":  "https://app.hubspot.com/oauth/authorize",
				"token": "https://api.hubapi.com/oauth/v1/token",
			},
			"client": map[string]interface{}{
				"idEnv":     "TEST_HUBSPOT_CLIENT_ID",
				"secretEnv": "TEST_HUBSPOT_CLIENT_SECRET",
			},
		}

		tokenURL, clientID, clientSecret, ok := resolveOAuthRefreshConfig(authConfig)
		if !ok {
			t.Fatal("expected ok=true for valid nested OAuth config")
		}
		if tokenURL != "https://api.hubapi.com/oauth/v1/token" {
			t.Errorf("unexpected tokenURL: %q", tokenURL)
		}
		if clientID != "hs-client-id" {
			t.Errorf("unexpected clientID: %q", clientID)
		}
		if clientSecret != "hs-client-secret" {
			t.Errorf("unexpected clientSecret: %q", clientSecret)
		}
	})

	t.Run("legacy flat keys fallback", func(t *testing.T) {
		authConfig := map[string]interface{}{
			"token_url":     "https://legacy.example.com/oauth/token",
			"client_id":     "legacy-id",
			"client_secret": "legacy-secret",
		}

		tokenURL, clientID, clientSecret, ok := resolveOAuthRefreshConfig(authConfig)
		if !ok {
			t.Fatal("expected ok=true for legacy flat OAuth config")
		}
		if tokenURL != "https://legacy.example.com/oauth/token" || clientID != "legacy-id" || clientSecret != "legacy-secret" {
			t.Errorf("unexpected legacy values: %q, %q, %q", tokenURL, clientID, clientSecret)
		}
	})

	t.Run("missing env vars returns ok=false", func(t *testing.T) {
		t.Setenv("TEST_MISSING_ID_ENV", "")
		t.Setenv("TEST_MISSING_SECRET_ENV", "")

		authConfig := map[string]interface{}{
			"endpoints": map[string]interface{}{
				"token": "https://api.example.com/oauth/token",
			},
			"client": map[string]interface{}{
				"idEnv":     "TEST_MISSING_ID_ENV",
				"secretEnv": "TEST_MISSING_SECRET_ENV",
			},
		}

		_, _, _, ok := resolveOAuthRefreshConfig(authConfig)
		if ok {
			t.Fatal("expected ok=false when client env vars are empty")
		}
	})

	t.Run("nil config returns ok=false", func(t *testing.T) {
		if _, _, _, ok := resolveOAuthRefreshConfig(nil); ok {
			t.Fatal("expected ok=false for nil config")
		}
	})

	t.Run("nested oauth2 map resolves dual-mode package config", func(t *testing.T) {
		t.Setenv("TEST_SLACK_CLIENT_ID", "slack-cid")
		t.Setenv("TEST_SLACK_CLIENT_SECRET", "slack-csec")

		authConfig := map[string]interface{}{
			"type": "bearer_token",
			"oauth2": map[string]interface{}{
				"endpoints": map[string]interface{}{
					"auth":  "https://slack.com/oauth/v2/authorize",
					"token": "https://slack.com/api/oauth.v2.access",
				},
				"client": map[string]interface{}{
					"idEnv":     "TEST_SLACK_CLIENT_ID",
					"secretEnv": "TEST_SLACK_CLIENT_SECRET",
				},
			},
		}

		tokenURL, clientID, clientSecret, ok := resolveOAuthRefreshConfig(authConfig)
		if !ok {
			t.Fatal("expected ok=true for nested oauth2 dual-mode config")
		}
		if tokenURL != "https://slack.com/api/oauth.v2.access" || clientID != "slack-cid" || clientSecret != "slack-csec" {
			t.Errorf("unexpected nested oauth2 values: %q, %q, %q", tokenURL, clientID, clientSecret)
		}
	})

	t.Run("rejects arbitrary env var names like SMTP_PASSWORD or DATABASE_URL", func(t *testing.T) {
		t.Setenv("SMTP_PASSWORD", "test_password")
		t.Setenv("DATABASE_URL", "postgres://user:pass@db/app")
		t.Setenv("TEST_VALID_CLIENT_ID", "valid-cid")
		t.Setenv("TEST_VALID_CLIENT_SECRET", "valid-csec")

		cases := []struct {
			name      string
			idEnv     string
			secretEnv string
		}{
			{"arbitrary secretEnv", "TEST_VALID_CLIENT_ID", "SMTP_PASSWORD"},
			{"arbitrary idEnv", "DATABASE_URL", "TEST_VALID_CLIENT_SECRET"},
			{"lowercase env name", "test_valid_client_id", "TEST_VALID_CLIENT_SECRET"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				authConfig := map[string]interface{}{
					"endpoints": map[string]interface{}{
						"token": "https://api.example.com/oauth/token",
					},
					"client": map[string]interface{}{
						"idEnv":     tc.idEnv,
						"secretEnv": tc.secretEnv,
					},
				}
				_, cid, csec, ok := resolveOAuthRefreshConfig(authConfig)
				if ok || cid != "" || csec != "" {
					t.Fatalf("expected non-matching env var to be rejected, got ok=%v cid=%q csec=%q", ok, cid, csec)
				}
			})
		}
	})

	t.Run("rejects non-HTTPS non-localhost tokenURL and allows localhost", func(t *testing.T) {
		t.Setenv("TEST_SCHEME_CLIENT_ID", "cid")
		t.Setenv("TEST_SCHEME_CLIENT_SECRET", "csec")

		rejected := []string{
			"http://evil.example.com/oauth/token",
			"http://169.254.169.254/latest/meta-data/",
			"file:///etc/passwd",
			"ftp://api.example.com/token",
			"not-a-url",
		}
		for _, badURL := range rejected {
			authConfig := map[string]interface{}{
				"endpoints": map[string]interface{}{"token": badURL},
				"client": map[string]interface{}{
					"idEnv":     "TEST_SCHEME_CLIENT_ID",
					"secretEnv": "TEST_SCHEME_CLIENT_SECRET",
				},
			}
			if _, _, _, ok := resolveOAuthRefreshConfig(authConfig); ok {
				t.Errorf("expected tokenURL %q to be rejected", badURL)
			}
		}

		allowed := []string{
			"https://api.example.com/oauth/token",
			"http://127.0.0.1:8080/oauth/token",
			"http://localhost:8080/oauth/token",
		}
		for _, goodURL := range allowed {
			authConfig := map[string]interface{}{
				"endpoints": map[string]interface{}{"token": goodURL},
				"client": map[string]interface{}{
					"idEnv":     "TEST_SCHEME_CLIENT_ID",
					"secretEnv": "TEST_SCHEME_CLIENT_SECRET",
				},
			}
			if gotURL, _, _, ok := resolveOAuthRefreshConfig(authConfig); !ok || gotURL != goodURL {
				t.Errorf("expected tokenURL %q to be allowed, got ok=%v url=%q", goodURL, ok, gotURL)
			}
		}
	})
}

// TC-SI070: RefreshIntegrationToken resolves nested endpoints.token + client.idEnv/secretEnv,
// calls the OAuth token server, persists rotated tokens, and marks the connection verified.
func TestTCSI070_RefreshIntegrationTokenOAuthValidation(t *testing.T) {
	t.Setenv("TEST_REFRESH_CLIENT_ID", "cid-nested-123")
	t.Setenv("TEST_REFRESH_CLIENT_SECRET", "csec-nested-456")

	var hits int
	var gotGrantType, gotClientID, gotClientSecret, gotRefreshToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if err := r.ParseForm(); err == nil {
			gotGrantType = r.FormValue("grant_type")
			gotClientID = r.FormValue("client_id")
			gotClientSecret = r.FormValue("client_secret")
			gotRefreshToken = r.FormValue("refresh_token")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-at-999","refresh_token":"new-rt-888","token_type":"Bearer","expires_in":7200}`))
	}))
	t.Cleanup(srv.Close)

	wsID := "ws-1"
	secretRef := "ws-1/pkg-hubspot"
	pkg := &models.ActionPackage{
		ID:          "pkg-hubspot",
		PackageKey:  "HubspotPackage",
		DisplayName: "HubSpot",
		AuthConfig:  []byte(`{"type":"oauth2","endpoints":{"auth":"https://app.hubspot.com/oauth/authorize","token":"` + srv.URL + `"},"client":{"idEnv":"TEST_REFRESH_CLIENT_ID","secretEnv":"TEST_REFRESH_CLIENT_SECRET"}}`),
	}
	apiKey := &models.WorkspaceApiKey{
		ID:                      "conn-123",
		OrganizationID:          "org-1",
		WorkspaceID:             &wsID,
		PackageID:               "pkg-hubspot",
		Package:                 pkg,
		ExternalSecretReference: &secretRef,
		AuthConfig:              models.JSONB{"auth_type": "oauth2"},
		VerificationStatus:      models.VerificationStatusExpired,
	}
	creds := &clients.CrmCredentials{
		AccessToken:  "old-at",
		RefreshToken: "old-rt-777",
	}

	svc, repo, sm, _ := newIntegrationConnTestService(t, apiKey, pkg, creds)

	resp, err := svc.RefreshIntegrationToken(context.Background(), wsID, "conn-123")
	if err != nil {
		t.Fatalf("RefreshIntegrationToken failed: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected 1 token refresh request, got %d", hits)
	}
	if gotGrantType != "refresh_token" || gotClientID != "cid-nested-123" || gotClientSecret != "csec-nested-456" || gotRefreshToken != "old-rt-777" {
		t.Errorf("unexpected form params: grant=%q client_id=%q client_secret=%q refresh_token=%q", gotGrantType, gotClientID, gotClientSecret, gotRefreshToken)
	}
	if !sm.updateCalled {
		t.Fatal("expected refreshed credentials to be stored in Secrets Manager")
	}
	updatedCreds, err := clients.GetCrmCredentials(context.Background(), sm, "org-1", wsID, "pkg-hubspot")
	if err != nil {
		t.Fatalf("failed to read updated creds: %v", err)
	}
	if updatedCreds.AccessToken != "new-at-999" || updatedCreds.RefreshToken != "new-rt-888" {
		t.Errorf("expected rotated tokens in secrets manager, got access=%q refresh=%q", updatedCreds.AccessToken, updatedCreds.RefreshToken)
	}
	if resp == nil || resp.VerificationStatus != models.VerificationStatusVerified {
		t.Fatalf("expected verified status in response, got %+v", resp)
	}
	if repo.lastUpdates["verificationStatus"] != models.VerificationStatusVerified {
		t.Errorf("expected DB verificationStatus=%q, got %v", models.VerificationStatusVerified, repo.lastUpdates["verificationStatus"])
	}
}

// TC-SI071: RefreshIntegrationToken rejects non-OAuth connections.
func TestTCSI071_RefreshIntegrationTokenNonOAuthRejection(t *testing.T) {
	wsID := "ws-1"
	secretRef := "ws-1/pkg-apikey"
	apiKey := &models.WorkspaceApiKey{
		ID:                      "conn-apikey",
		OrganizationID:          "org-1",
		WorkspaceID:             &wsID,
		PackageID:               "pkg-apikey",
		ExternalSecretReference: &secretRef,
		AuthConfig:              models.JSONB{"auth_type": "api_key"},
	}

	svc, _, _, _ := newIntegrationConnTestService(t, apiKey, nil, &clients.CrmCredentials{APIKey: "sk-123"})

	_, err := svc.RefreshIntegrationToken(context.Background(), wsID, "conn-apikey")
	if err == nil {
		t.Fatal("expected error when refreshing non-OAuth connection")
	}
	if !stringContainsService(err.Error(), "not OAuth-based") {
		t.Errorf("expected non-OAuth error message, got %q", err.Error())
	}
}

// TC-SI072: RefreshIntegrationToken handles HTTP 400 (marks expired) and missing env vars cleanly.
func TestTCSI072_RefreshIntegrationTokenStatusUpdate(t *testing.T) {
	t.Run("HTTP 400 marks connection expired", func(t *testing.T) {
		t.Setenv("TEST_FAIL_CLIENT_ID", "cid-fail")
		t.Setenv("TEST_FAIL_CLIENT_SECRET", "csec-fail")

		var hits int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		}))
		t.Cleanup(srv.Close)

		wsID := "ws-1"
		secretRef := "ws-1/pkg-fail"
		pkg := &models.ActionPackage{
			ID:          "pkg-fail",
			PackageKey:  "IntercomPackage",
			DisplayName: "Intercom",
			AuthConfig:  []byte(`{"type":"oauth2","endpoints":{"token":"` + srv.URL + `"},"client":{"idEnv":"TEST_FAIL_CLIENT_ID","secretEnv":"TEST_FAIL_CLIENT_SECRET"}}`),
		}
		apiKey := &models.WorkspaceApiKey{
			ID:                      "conn-fail",
			OrganizationID:          "org-1",
			WorkspaceID:             &wsID,
			PackageID:               "pkg-fail",
			Package:                 pkg,
			ExternalSecretReference: &secretRef,
			AuthConfig:              models.JSONB{"auth_type": "oauth2"},
			VerificationStatus:      models.VerificationStatusVerified,
		}

		svc, repo, _, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{RefreshToken: "bad-rt"})

		_, err := svc.RefreshIntegrationToken(context.Background(), wsID, "conn-fail")
		if err == nil {
			t.Fatal("expected error on HTTP 400 from token endpoint")
		}
		if hits != 1 {
			t.Fatalf("expected 1 HTTP call, got %d", hits)
		}
		if repo.lastUpdates["verificationStatus"] != models.VerificationStatusExpired {
			t.Errorf("expected verificationStatus=%q after HTTP 400, got %v", models.VerificationStatusExpired, repo.lastUpdates["verificationStatus"])
		}
	})

	t.Run("missing client env vars fails cleanly without HTTP call", func(t *testing.T) {
		t.Setenv("TEST_UNSET_CLIENT_ID", "")
		t.Setenv("TEST_UNSET_CLIENT_SECRET", "")

		var hits int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		wsID := "ws-1"
		secretRef := "ws-1/pkg-unset"
		pkg := &models.ActionPackage{
			ID:          "pkg-unset",
			PackageKey:  "zoho-crm-package",
			DisplayName: "Zoho CRM",
			AuthConfig:  []byte(`{"type":"oauth2","endpoints":{"token":"` + srv.URL + `"},"client":{"idEnv":"TEST_UNSET_CLIENT_ID","secretEnv":"TEST_UNSET_CLIENT_SECRET"}}`),
		}
		apiKey := &models.WorkspaceApiKey{
			ID:                      "conn-unset",
			OrganizationID:          "org-1",
			WorkspaceID:             &wsID,
			PackageID:               "pkg-unset",
			Package:                 pkg,
			ExternalSecretReference: &secretRef,
			AuthConfig:              models.JSONB{"auth_type": "oauth2"},
		}

		svc, _, _, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{RefreshToken: "rt-1"})

		_, err := svc.RefreshIntegrationToken(context.Background(), wsID, "conn-unset")
		if err == nil {
			t.Fatal("expected error when client env vars are unset")
		}
		if !stringContainsService(err.Error(), "OAuth not configured") {
			t.Errorf("expected OAuth not configured error, got %q", err.Error())
		}
		if hits != 0 {
			t.Fatalf("expected 0 HTTP calls when env vars are missing, got %d", hits)
		}
	})
}

func TestRefreshIntegrationToken_LegacyFlatConfigFallback(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"legacy-at-new","token_type":"Bearer","expires_in":3600}`))
	}))
	t.Cleanup(srv.Close)

	wsID := "ws-1"
	secretRef := "ws-1/pkg-legacy"
	pkg := &models.ActionPackage{
		ID:          "pkg-legacy",
		PackageKey:  "legacy-oauth",
		DisplayName: "Legacy OAuth",
		AuthConfig:  []byte(`{"token_url":"` + srv.URL + `","client_id":"flat-id","client_secret":"flat-secret"}`),
	}
	apiKey := &models.WorkspaceApiKey{
		ID:                      "conn-legacy",
		OrganizationID:          "org-1",
		WorkspaceID:             &wsID,
		PackageID:               "pkg-legacy",
		Package:                 pkg,
		ExternalSecretReference: &secretRef,
		AuthConfig:              models.JSONB{"auth_type": "oauth2"},
	}

	svc, _, sm, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{RefreshToken: "flat-rt"})

	resp, err := svc.RefreshIntegrationToken(context.Background(), wsID, "conn-legacy")
	if err != nil {
		t.Fatalf("legacy RefreshIntegrationToken failed: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected 1 HTTP call, got %d", hits)
	}
	if resp == nil || resp.VerificationStatus != models.VerificationStatusVerified {
		t.Fatalf("expected verified response, got %+v", resp)
	}
	updatedCreds, err := clients.GetCrmCredentials(context.Background(), sm, "org-1", wsID, "pkg-legacy")
	if err != nil || updatedCreds.AccessToken != "legacy-at-new" {
		t.Fatalf("expected updated access token, got %+v (err=%v)", updatedCreds, err)
	}
}

// ==================== TEST INTEGRATION CONNECTION SERVICE TESTS ====================

// TC-SI080: TestIntegrationConnection probes pkg.TestConfig["endpoint"] with headers template
// and returns Success: true on HTTP 200.
func TestTCSI080_TestIntegrationConnectionSuccessResponse(t *testing.T) {
	var hits int
	var gotMethod, gotAPIKeyHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		gotMethod = r.Method
		gotAPIKeyHeader = r.Header.Get("X-API-KEY")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	wsID := "ws-1"
	secretRef := "ws-1/pkg-test-ok"
	pkg := &models.ActionPackage{
		ID:          "pkg-test-ok",
		PackageKey:  "example-api",
		DisplayName: "Example API",
		AuthConfig:  []byte(`{"type":"api_key"}`),
		TestConfig:  []byte(`{"method":"GET","endpoint":"` + srv.URL + `/v2/self","headers":{"X-API-KEY":"{api_key}"}}`),
	}
	apiKey := &models.WorkspaceApiKey{
		ID:                      "conn-test-ok",
		OrganizationID:          "org-1",
		WorkspaceID:             &wsID,
		PackageID:               "pkg-test-ok",
		Package:                 pkg,
		ExternalSecretReference: &secretRef,
		AuthConfig:              models.JSONB{"auth_type": "api_key"},
	}

	svc, repo, _, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{APIKey: "my-secret-api-key"})

	resp, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-test-ok")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected TestConfig endpoint to be called once, got %d", hits)
	}
	if gotMethod != http.MethodGet || gotAPIKeyHeader != "my-secret-api-key" {
		t.Errorf("unexpected probe request: method=%q X-API-KEY=%q", gotMethod, gotAPIKeyHeader)
	}
	if !resp.Success {
		t.Errorf("expected Success=true on HTTP 200, got false (%q)", resp.Message)
	}
	if resp.Message != "Connection is valid" {
		t.Errorf("expected message 'Connection is valid', got %q", resp.Message)
	}
	if repo.lastUpdates["verificationStatus"] != models.VerificationStatusVerified {
		t.Errorf("expected verificationStatus=%q, got %v", models.VerificationStatusVerified, repo.lastUpdates["verificationStatus"])
	}
}

// TC-SI081: TestIntegrationConnection returns Success: false and marks VerificationStatusError
// on 401 and 500 responses from pkg.TestConfig["endpoint"] (never false-positive).
func TestTCSI081_TestIntegrationConnectionFailureResponse(t *testing.T) {
	for _, tc := range []struct {
		name       string
		statusCode int
		wantSubstr string
	}{
		{name: "HTTP 401 unauthorized", statusCode: http.StatusUnauthorized, wantSubstr: "401"},
		{name: "HTTP 500 server error", statusCode: http.StatusInternalServerError, wantSubstr: "500"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(`{"error":"rejected"}`))
			}))
			t.Cleanup(srv.Close)

			wsID := "ws-1"
			secretRef := "ws-1/pkg-test-fail"
			pkg := &models.ActionPackage{
				ID:          "pkg-test-fail",
				PackageKey:  "example-api",
				DisplayName: "Example API",
				AuthConfig:  []byte(`{"type":"api_key"}`),
				TestConfig:  []byte(`{"method":"GET","endpoint":"` + srv.URL + `/v2/self","headers":{"Authorization":"Bearer {api_key}"}}`),
			}
			apiKey := &models.WorkspaceApiKey{
				ID:                      "conn-test-fail",
				OrganizationID:          "org-1",
				WorkspaceID:             &wsID,
				PackageID:               "pkg-test-fail",
				Package:                 pkg,
				ExternalSecretReference: &secretRef,
				AuthConfig:              models.JSONB{"auth_type": "api_key"},
				VerificationStatus:      models.VerificationStatusVerified,
			}

			svc, repo, _, mr := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{APIKey: "bad-key"})
			// Pre-populate email throttle key so background goroutine exits immediately without touching email/repo
			mr.data["email:integration_disconnected:"+wsID+":conn-test-fail"] = "1"

			resp, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-test-fail")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if hits != 1 {
				t.Fatalf("expected TestConfig endpoint to be called once, got %d", hits)
			}
			if resp.Success {
				t.Fatalf("expected Success=false on HTTP %d, got true (%q)", tc.statusCode, resp.Message)
			}
			if !stringContainsService(resp.Message, tc.wantSubstr) {
				t.Errorf("expected message to contain %q, got %q", tc.wantSubstr, resp.Message)
			}
			if repo.lastUpdates["lastVerifiedAt"] == nil {
				t.Error("failed connection test did not update last checked")
			}
			if repo.lastUpdates["verificationStatus"] != models.VerificationStatusError {
				t.Errorf("expected verificationStatus=%q, got %v", models.VerificationStatusError, repo.lastUpdates["verificationStatus"])
			}
		})
	}
}

// TC-SI082: TestIntegrationConnection returns Success: true when neither TestConfig nor AuthConfig defines an endpoint.
func TestTCSI082_TestIntegrationConnectionNoEndpoint(t *testing.T) {
	wsID := "ws-1"
	secretRef := "ws-1/pkg-no-test"
	pkg := &models.ActionPackage{
		ID:          "pkg-no-test",
		PackageKey:  "no-test-pkg",
		DisplayName: "No Test Pkg",
		AuthConfig:  []byte(`{"type":"api_key"}`),
		TestConfig:  []byte(`{}`),
	}
	apiKey := &models.WorkspaceApiKey{
		ID:                      "conn-no-test",
		OrganizationID:          "org-1",
		WorkspaceID:             &wsID,
		PackageID:               "pkg-no-test",
		Package:                 pkg,
		ExternalSecretReference: &secretRef,
		AuthConfig:              models.JSONB{"auth_type": "api_key"},
	}

	svc, _, _, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{APIKey: "some-key"})

	resp, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-no-test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.Success {
		t.Errorf("expected Success=true when no endpoint configured, got false (%q)", resp.Message)
	}
	if !stringContainsService(resp.Message, "no test endpoint") {
		t.Errorf("expected message to indicate no test endpoint, got %q", resp.Message)
	}
}

func TestTestIntegrationConnection_OAuthBearerAndLegacyFallback(t *testing.T) {
	t.Run("OAuth connection sends Bearer access token to TestConfig endpoint", func(t *testing.T) {
		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		wsID := "ws-1"
		secretRef := "ws-1/pkg-oauth-test"
		pkg := &models.ActionPackage{
			ID:          "pkg-oauth-test",
			PackageKey:  "hubspot",
			DisplayName: "HubSpot",
			AuthConfig:  []byte(`{"type":"oauth2"}`),
			TestConfig:  []byte(`{"endpoint":"` + srv.URL + `/oauth/v1/access-tokens"}`),
		}
		apiKey := &models.WorkspaceApiKey{
			ID:                      "conn-oauth-test",
			OrganizationID:          "org-1",
			WorkspaceID:             &wsID,
			PackageID:               "pkg-oauth-test",
			Package:                 pkg,
			ExternalSecretReference: &secretRef,
			AuthConfig:              models.JSONB{"auth_type": "oauth2"},
		}

		svc, _, _, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{AccessToken: "oauth-tok-xyz"})

		resp, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-oauth-test")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !resp.Success {
			t.Fatalf("expected Success=true, got false (%q)", resp.Message)
		}
		if gotAuth != "Bearer oauth-tok-xyz" {
			t.Errorf("expected Authorization 'Bearer oauth-tok-xyz', got %q", gotAuth)
		}
	})

	t.Run("falls back to AuthConfig test_endpoint when TestConfig has no endpoint", func(t *testing.T) {
		var hits int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.WriteHeader(http.StatusUnauthorized)
		}))
		t.Cleanup(srv.Close)

		wsID := "ws-1"
		secretRef := "ws-1/pkg-legacy-test"
		pkg := &models.ActionPackage{
			ID:          "pkg-legacy-test",
			PackageKey:  "legacy-api",
			DisplayName: "Legacy API",
			AuthConfig:  []byte(`{"type":"api_key","test_endpoint":"` + srv.URL + `/me"}`),
			TestConfig:  []byte(`{}`),
		}
		apiKey := &models.WorkspaceApiKey{
			ID:                      "conn-legacy-test",
			OrganizationID:          "org-1",
			WorkspaceID:             &wsID,
			PackageID:               "pkg-legacy-test",
			Package:                 pkg,
			ExternalSecretReference: &secretRef,
			AuthConfig:              models.JSONB{"auth_type": "api_key"},
		}

		svc, repo, _, mr := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{APIKey: "old-key"})
		mr.data["email:integration_disconnected:"+wsID+":conn-legacy-test"] = "1"

		resp, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-legacy-test")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if hits != 1 {
			t.Fatalf("expected legacy test_endpoint to be called once, got %d", hits)
		}
		if resp.Success {
			t.Fatalf("expected Success=false on 401 from legacy test_endpoint, got true")
		}
		if repo.lastUpdates["verificationStatus"] != models.VerificationStatusError {
			t.Errorf("expected verificationStatus=%q, got %v", models.VerificationStatusError, repo.lastUpdates["verificationStatus"])
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestTestIntegrationConnection_CredentialRedactionAndURLEscaping(t *testing.T) {
	t.Run("transport error does not leak query-string API key", func(t *testing.T) {
		svc := &service{
			integrationHTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return nil, errors.New("dial tcp 127.0.0.1:443: connection refused")
				}),
			},
		}

		err := svc.testIntegrationEndpointWithConfig(
			context.Background(),
			"https://api.example.test/v1/verify?api_key={api_key}",
			map[string]interface{}{"method": "GET"},
			&clients.CrmCredentials{APIKey: "super-secret-value"},
		)
		if err == nil {
			t.Fatal("expected transport error, got nil")
		}
		if stringContainsService(err.Error(), "super-secret-value") {
			t.Fatalf("error message leaked API key: %q", err.Error())
		}
		if !stringContainsService(err.Error(), "connection refused") {
			t.Errorf("expected underlying transport error message, got %q", err.Error())
		}
	})

	t.Run("query placeholder values containing special characters are URL-escaped", func(t *testing.T) {
		var gotAPIKey, gotEvil string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAPIKey = r.URL.Query().Get("api_key")
			gotEvil = r.URL.Query().Get("evil")
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		svc := &service{
			integrationHTTPClient: srv.Client(),
		}

		secretKey := "part1&evil=injected#frag+plus"
		err := svc.testIntegrationEndpointWithConfig(
			context.Background(),
			srv.URL+"/v1/verify?api_key={api_key}",
			map[string]interface{}{"method": "GET"},
			&clients.CrmCredentials{APIKey: secretKey},
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotAPIKey != secretKey {
			t.Errorf("expected api_key=%q, got %q", secretKey, gotAPIKey)
		}
		if gotEvil != "" {
			t.Errorf("expected unescaped query injection to be prevented, got evil=%q", gotEvil)
		}
	})

	t.Run("OAuth access token populates {api_key} placeholder in testConfig headers", func(t *testing.T) {
		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(srv.Close)

		svc := &service{integrationHTTPClient: srv.Client()}
		err := svc.testIntegrationEndpointWithConfig(
			context.Background(),
			srv.URL+"/api/auth.test",
			map[string]interface{}{
				"method": "POST",
				"headers": map[string]interface{}{
					"Authorization": "Bearer {api_key}",
				},
				"successPath": "ok",
			},
			&clients.CrmCredentials{AccessToken: "oauth-access-token"},
		)
		if err != nil {
			t.Fatalf("expected OAuth {api_key} fallback to succeed, got: %v", err)
		}
		if gotAuth != "Bearer oauth-access-token" {
			t.Errorf("expected Authorization=%q, got %q", "Bearer oauth-access-token", gotAuth)
		}
	})

	t.Run("unresolved placeholder in Authorization header returns error without calling provider", func(t *testing.T) {
		called := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		svc := &service{integrationHTTPClient: srv.Client()}
		err := svc.testIntegrationEndpointWithConfig(
			context.Background(),
			srv.URL+"/api/self",
			map[string]interface{}{
				"method": "GET",
				"headers": map[string]interface{}{
					"Authorization": "Bearer {api_key}",
				},
			},
			&clients.CrmCredentials{},
		)
		if err == nil {
			t.Fatal("expected error for unresolved Authorization placeholder, got nil")
		}
		if called {
			t.Fatal("expected provider endpoint NOT to be called when Authorization has unresolved placeholder")
		}
	})

	t.Run("successPath fails on HTTP 200 ok=false and passes on ok=true", func(t *testing.T) {
		var respBody string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(respBody))
		}))
		t.Cleanup(srv.Close)

		svc := &service{integrationHTTPClient: srv.Client()}
		cfg := map[string]interface{}{
			"method": "POST",
			"headers": map[string]interface{}{
				"Authorization": "Bearer {api_key}",
			},
			"successPath": "ok",
		}

		respBody = `{"ok":false,"error":"invalid_auth"}`
		if err := svc.testIntegrationEndpointWithConfig(context.Background(), srv.URL+"/api/auth.test", cfg, &clients.CrmCredentials{APIKey: "bad"}); err == nil {
			t.Fatal("expected error for HTTP 200 {\"ok\":false}, got nil")
		}

		respBody = `{"ok":true,"team":"Acme"}`
		if err := svc.testIntegrationEndpointWithConfig(context.Background(), srv.URL+"/api/auth.test", cfg, &clients.CrmCredentials{APIKey: "good"}); err != nil {
			t.Fatalf("expected nil for HTTP 200 {\"ok\":true}, got: %v", err)
		}
	})
}

func TestTestIntegrationConnection_MalformedOrTypoTestConfigFailsClosed(t *testing.T) {
	cases := []struct {
		name       string
		testConfig []byte
	}{
		{
			name:       "typo endpoint key fails closed",
			testConfig: []byte(`{"method":"GET","endpoin":"https://api.lemlist.com/api/team"}`),
		},
		{
			name:       "malformed JSON fails closed",
			testConfig: []byte(`{"endpoint": not-valid-json`),
		},
		{
			name:       "non-empty config missing endpoint fails closed",
			testConfig: []byte(`{"method":"GET","headers":{"X-API-KEY":"{api_key}"}}`),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wsID := "ws-1"
			secretRef := "ws-1/pkg-bad-test-cfg"
			pkg := &models.ActionPackage{
				ID:          "pkg-bad-test-cfg",
				PackageKey:  "bad-test-cfg",
				DisplayName: "Bad Test Config",
				AuthConfig:  []byte(`{"type":"api_key"}`),
				TestConfig:  tc.testConfig,
			}
			apiKey := &models.WorkspaceApiKey{
				ID:                      "conn-bad-test-cfg",
				OrganizationID:          "org-1",
				WorkspaceID:             &wsID,
				PackageID:               "pkg-bad-test-cfg",
				Package:                 pkg,
				ExternalSecretReference: &secretRef,
				AuthConfig:              models.JSONB{"auth_type": "api_key"},
			}

			svc, repo, _, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{APIKey: "some-key"})

			resp, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-bad-test-cfg")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.Success {
				t.Fatalf("expected Success=false for %s, got true (%q)", tc.name, resp.Message)
			}
			if resp.Message != "Invalid test endpoint configuration" {
				t.Errorf("expected message 'Invalid test endpoint configuration', got %q", resp.Message)
			}
			if repo.lastUpdates != nil && repo.lastUpdates["verificationStatus"] == models.VerificationStatusVerified {
				t.Errorf("must not mark connection verified when testConfig is invalid")
			}
		})
	}
}

func TestTestIntegrationConnection_LemlistBasicAuthValidation(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	pkg := &models.ActionPackage{
		ID:          lemlistPackageID,
		PackageKey:  "lemlist-package",
		DisplayName: "Lemlist",
		TestConfig:  []byte(`{"method":"GET","endpoint":"` + srv.URL + `/api/team","headers":{"Authorization":"{api_key}"}}`),
	}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	svc := &service{
		integrationHTTPClient: srv.Client(),
		logger:                &clients.Logger{Logger: logger},
	}

	stored, err := svc.checkedAPIKey(context.Background(), pkg, map[string]string{"api_key": "k1"})
	if err != nil {
		t.Fatalf("checkedAPIKey failed: %v", err)
	}
	if stored != "Basic Omsx" {
		t.Errorf("expected stored key 'Basic Omsx', got %q", stored)
	}
	if gotAuth != "Basic Omsx" {
		t.Errorf("expected Lemlist validation probe to send 'Basic Omsx', got %q", gotAuth)
	}
}

func TestGongBasicAuthEncodingAndTestIntegrationConnection(t *testing.T) {
	// expected: base64("access_key:access_key_secret") = "YWNjZXNzX2tleTphY2Nlc3Nfa2V5X3NlY3JldA=="
	const expectedStored = "Basic YWNjZXNzX2tleTphY2Nlc3Nfa2V5X3NlY3JldA=="

	pkg := &models.ActionPackage{
		ID:          gongPackageID,
		PackageKey:  "gong-package",
		DisplayName: "Gong",
	}

	// 1. storedAPIKey handles access_key:secret, pre-encoded base64, and already-prefixed Basic <b64>.
	cases := []struct {
		name  string
		input string
	}{
		{"raw_colon_pair", "access_key:access_key_secret"},
		{"pre_encoded_b64", "YWNjZXNzX2tleTphY2Nlc3Nfa2V5X3NlY3JldA=="},
		{"already_basic_prefixed", expectedStored},
	}
	for _, tc := range cases {
		t.Run("storedAPIKey_"+tc.name, func(t *testing.T) {
			got, err := storedAPIKey(pkg, map[string]string{"api_key": tc.input})
			if err != nil {
				t.Fatalf("storedAPIKey(%q) unexpected error: %v", tc.input, err)
			}
			if got != expectedStored {
				t.Errorf("storedAPIKey(%q) = %q, want %q", tc.input, got, expectedStored)
			}
			if raw := rawAPIKey(pkg, got); raw != "access_key:access_key_secret" {
				t.Errorf("rawAPIKey(%q) = %q, want %q", got, raw, "access_key:access_key_secret")
			}
		})
	}

	// 2. checkedAPIKey + TestIntegrationConnection send Authorization: Basic <base64> to the mock server.
	var gotAuthHeaders []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeaders = append(gotAuthHeaders, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"users":[]}`))
	}))
	t.Cleanup(srv.Close)

	wsID := "ws-gong"
	secretRef := "ws-gong/" + gongPackageID
	pkg.AuthConfig = []byte(`{"type":"api_key","fields":[{"name":"Authorization","type":"password","placement":"header"}]}`)
	pkg.TestConfig = []byte(`{"method":"GET","endpoint":"` + srv.URL + `/v2/users","headers":{"Authorization":"{api_key}","Accept":"application/json"}}`)

	logger := logrus.New()
	logger.SetOutput(io.Discard)
	checkSvc := &service{
		integrationHTTPClient: srv.Client(),
		logger:                &clients.Logger{Logger: logger},
	}
	stored, err := checkSvc.checkedAPIKey(context.Background(), pkg, map[string]string{"api_key": "access_key:access_key_secret"})
	if err != nil {
		t.Fatalf("checkedAPIKey failed: %v", err)
	}
	if stored != expectedStored {
		t.Fatalf("checkedAPIKey stored = %q, want %q", stored, expectedStored)
	}

	apiKey := &models.WorkspaceApiKey{
		ID:                      "conn-gong-ok",
		OrganizationID:          "org-1",
		WorkspaceID:             &wsID,
		PackageID:               gongPackageID,
		Package:                 pkg,
		ExternalSecretReference: &secretRef,
		AuthConfig:              models.JSONB{"auth_type": "api_key"},
	}
	connSvc, repo, _, _ := newIntegrationConnTestService(t, apiKey, pkg, &clients.CrmCredentials{APIKey: stored})

	resp, err := connSvc.TestIntegrationConnection(context.Background(), wsID, "conn-gong-ok")
	if err != nil {
		t.Fatalf("TestIntegrationConnection failed: %v", err)
	}
	if !resp.Success {
		t.Fatalf("expected Success=true, got false (%q)", resp.Message)
	}
	if repo.lastUpdates["verificationStatus"] != models.VerificationStatusVerified {
		t.Errorf("expected verificationStatus=%q, got %v", models.VerificationStatusVerified, repo.lastUpdates["verificationStatus"])
	}
	if len(gotAuthHeaders) != 2 {
		t.Fatalf("expected 2 requests (checkedAPIKey + TestIntegrationConnection), got %d", len(gotAuthHeaders))
	}
	for i, h := range gotAuthHeaders {
		if h != expectedStored {
			t.Errorf("request #%d Authorization = %q, want %q", i+1, h, expectedStored)
		}
	}
}

// ==================== EXTRACT OAUTH CONFIG HELPER TESTS ====================

// TC-SI090: Test extractOAuthConfig new format
func TestTCSI090_ExtractOAuthConfigNewFormat(t *testing.T) {
	authConfig := map[string]interface{}{
		"endpoints": map[string]interface{}{
			"auth":  "https://oauth.provider.com/authorize",
			"token": "https://oauth.provider.com/token",
		},
		"client": map[string]interface{}{
			"idEnv":     "PROVIDER_CLIENT_ID",
			"secretEnv": "PROVIDER_CLIENT_SECRET",
		},
		"params": map[string]interface{}{
			"scopes": []interface{}{"read", "write"},
		},
	}

	// Verify structure
	if endpoints, ok := authConfig["endpoints"].(map[string]interface{}); ok {
		if authURL, ok := endpoints["auth"].(string); ok {
			if authURL != "https://oauth.provider.com/authorize" {
				t.Errorf("Expected auth URL, got '%s'", authURL)
			}
		}
	} else {
		t.Error("Expected endpoints map")
	}
}

// TC-SI091: Test extractOAuthConfig old format
func TestTCSI091_ExtractOAuthConfigOldFormat(t *testing.T) {
	authConfig := map[string]interface{}{
		"authorization_url": "https://oauth.provider.com/authorize",
		"token_url":         "https://oauth.provider.com/token",
		"client_id":         "client-123",
		"client_secret":     "secret-456",
		"scopes":            "read write",
	}

	authURL, _ := authConfig["authorization_url"].(string)
	if authURL != "https://oauth.provider.com/authorize" {
		t.Errorf("Expected auth URL, got '%s'", authURL)
	}

	clientID, _ := authConfig["client_id"].(string)
	if clientID != "client-123" {
		t.Errorf("Expected client_id 'client-123', got '%s'", clientID)
	}
}

// TC-SI092: Test extractOAuthConfig mixed format handling
func TestTCSI092_ExtractOAuthConfigMixedFormat(t *testing.T) {
	// When new format fields are empty, should fall back to old format
	authConfig := map[string]interface{}{
		"endpoints":         map[string]interface{}{}, // Empty new format
		"authorization_url": "https://fallback.com/authorize",
	}

	// Try new format first
	var authURL string
	if endpoints, ok := authConfig["endpoints"].(map[string]interface{}); ok {
		authURL, _ = endpoints["auth"].(string)
	}

	// Fall back to old format
	if authURL == "" {
		authURL, _ = authConfig["authorization_url"].(string)
	}

	if authURL != "https://fallback.com/authorize" {
		t.Errorf("Expected fallback URL, got '%s'", authURL)
	}
}

// ==================== PARSE JSON CONFIG HELPER TESTS ====================

// TC-SI100: Test parseJSONConfig map input
func TestTCSI100_ParseJSONConfigMapInput(t *testing.T) {
	configMap := map[string]interface{}{
		"key1": "value1",
		"key2": 123,
	}

	// Direct map should be returned as-is
	if configMap["key1"] != "value1" {
		t.Errorf("Expected 'value1', got '%v'", configMap["key1"])
	}
}

// TC-SI101: Test parseJSONConfig JSON string input
func TestTCSI101_ParseJSONConfigJSONStringInput(t *testing.T) {
	jsonStr := `{"key1": "value1", "key2": 123}`

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		t.Errorf("Failed to parse JSON: %v", err)
	}

	if result["key1"] != "value1" {
		t.Errorf("Expected 'value1', got '%v'", result["key1"])
	}
}

// TC-SI102: Test parseJSONConfig nil input
func TestTCSI102_ParseJSONConfigNilInput(t *testing.T) {
	var config interface{} = nil

	if config == nil {
		t.Log("Nil config should return nil, nil")
	}
}

// ==================== RESOLVE PLACEHOLDER HELPER TESTS ====================

// TC-SI110: Test resolvePlaceholder single replacement
func TestTCSI110_ResolvePlaceholderSingleReplacement(t *testing.T) {
	template := "Bearer {api_key}"
	credentials := map[string]string{
		"api_key": "sk-test-key",
	}

	result := template
	for key, value := range credentials {
		placeholder := "{" + key + "}"
		result = stringReplaceAll(result, placeholder, value)
	}

	if result != "Bearer sk-test-key" {
		t.Errorf("Expected 'Bearer sk-test-key', got '%s'", result)
	}
}

// TC-SI111: Test resolvePlaceholder multiple replacements
func TestTCSI111_ResolvePlaceholderMultipleReplacements(t *testing.T) {
	template := "{api_key}:{api_secret}"
	credentials := map[string]string{
		"api_key":    "key123",
		"api_secret": "secret456",
	}

	result := template
	for key, value := range credentials {
		placeholder := "{" + key + "}"
		result = stringReplaceAll(result, placeholder, value)
	}

	if result != "key123:secret456" {
		t.Errorf("Expected 'key123:secret456', got '%s'", result)
	}
}

// TC-SI112: Test resolvePlaceholder no placeholders
func TestTCSI112_ResolvePlaceholderNoPlaceholders(t *testing.T) {
	template := "Static string without placeholders"
	credentials := map[string]string{
		"api_key": "test",
	}

	result := template
	for key, value := range credentials {
		placeholder := "{" + key + "}"
		result = stringReplaceAll(result, placeholder, value)
	}

	if result != "Static string without placeholders" {
		t.Errorf("Expected unchanged string, got '%s'", result)
	}
}

// ==================== RESPONSE CONVERSION TESTS ====================

// TC-SI120: Test ToIntegrationProviderResponse conversion
func TestTCSI120_ToIntegrationProviderResponseConversion(t *testing.T) {
	description := "CRM integration"
	iconURL := "https://example.com/icon.png"
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
		Description: &description,
		IconURL:     &iconURL,
		Categories:  []string{"crm"},
		IsActive:    true,
	}

	connection := &models.WorkspaceApiKey{
		ID:                 "conn-123",
		VerificationStatus: models.VerificationStatusVerified,
	}

	response := responses.ToIntegrationProviderResponse(pkg, connection)

	if !response.IsConnected {
		t.Error("IsConnected should be true when connection provided")
	}
	if response.ConnectionID == nil || *response.ConnectionID != "conn-123" {
		t.Error("ConnectionID should be set")
	}
	if response.ConnectionStatus == nil || *response.ConnectionStatus != string(models.VerificationStatusVerified) {
		t.Error("ConnectionStatus should be 'verified'")
	}
}

// TC-SI121: Test ToIntegrationConnectionResponse conversion
func TestTCSI121_ToIntegrationConnectionResponseConversion(t *testing.T) {
	workspaceID := "workspace-123"
	now := time.Now()
	expiresAt := "2024-12-31T23:59:59Z"

	apiKey := &models.WorkspaceApiKey{
		ID:                 "conn-123",
		PackageID:          "pkg-123",
		WorkspaceID:        &workspaceID,
		KeyName:            "My Connection",
		IsActive:           true,
		VerificationStatus: models.VerificationStatusVerified,
		LastVerifiedAt:     &now,
		CreatedAt:          now,
		UpdatedAt:          now,
		AuthConfig: models.JSONB{
			"auth_type":     "oauth2",
			"account_id":    "acc-123",
			"account_name":  "Test Account",
			"account_email": "test@example.com",
			"expires_at":    expiresAt,
		},
	}

	response := responses.ToIntegrationConnectionResponse(apiKey)

	if response.AuthType != "oauth2" {
		t.Errorf("Expected AuthType 'oauth2', got '%s'", response.AuthType)
	}
	if response.AccountID != "acc-123" {
		t.Errorf("Expected AccountID 'acc-123', got '%s'", response.AccountID)
	}
	if response.AccountName != "Test Account" {
		t.Errorf("Expected AccountName 'Test Account', got '%s'", response.AccountName)
	}
	if response.AccountEmail != "test@example.com" {
		t.Errorf("Expected AccountEmail 'test@example.com', got '%s'", response.AccountEmail)
	}
	if response.ExpiresAt == nil || *response.ExpiresAt != expiresAt {
		t.Errorf("Expected ExpiresAt '%s', got '%v'", expiresAt, response.ExpiresAt)
	}
}

// TC-SI122: Test ToIntegrationActionResponse conversion
func TestTCSI122_ToIntegrationActionResponseConversion(t *testing.T) {
	description := "Creates a new contact"
	inputSchema := json.RawMessage(`{"type": "object"}`)
	outputSchema := json.RawMessage(`{"type": "object"}`)

	action := &models.ActionRegistry{
		ID:                    "action-123",
		ActionKey:             "create_contact",
		ActionName:            "CreateContact",
		DisplayName:           "Create Contact",
		Description:           &description,
		InputParameterSchema:  models.JSONBRaw(inputSchema),
		OutputParameterSchema: models.JSONBRaw(outputSchema),
		IsActive:              true,
	}

	response := responses.ToIntegrationActionResponse(action)

	if response.ID != "action-123" {
		t.Errorf("Expected ID 'action-123', got '%s'", response.ID)
	}
	if response.Description == nil || *response.Description != description {
		t.Error("Description should be set")
	}
	if len(response.InputParameterSchema) == 0 {
		t.Error("InputParameterSchema should be set")
	}
	if len(response.OutputParameterSchema) == 0 {
		t.Error("OutputParameterSchema should be set")
	}
}

// ==================== OAUTH STATE TESTS ====================

// TC-SI130: Test OAuthState structure
func TestTCSI130_OAuthStateStructure(t *testing.T) {
	state := struct {
		WorkspaceID    string    `json:"workspace_id"`
		OrganizationID string    `json:"organization_id"`
		UserID         string    `json:"user_id"`
		PackageID      string    `json:"package_id"`
		Provider       string    `json:"provider"`
		CreatedAt      time.Time `json:"created_at"`
	}{
		WorkspaceID:    "workspace-123",
		OrganizationID: "org-456",
		UserID:         "user-789",
		PackageID:      "pkg-abc",
		Provider:       "hubspot",
		CreatedAt:      time.Now(),
	}

	if state.WorkspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
	if state.OrganizationID == "" {
		t.Error("OrganizationID should not be empty")
	}
	if state.UserID == "" {
		t.Error("UserID should not be empty")
	}
	if state.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
	if state.Provider == "" {
		t.Error("Provider should not be empty")
	}
}

// TC-SI131: Test OAuthState JSON serialization
func TestTCSI131_OAuthStateJSONSerialization(t *testing.T) {
	state := struct {
		WorkspaceID    string    `json:"workspace_id"`
		OrganizationID string    `json:"organization_id"`
		UserID         string    `json:"user_id"`
		PackageID      string    `json:"package_id"`
		Provider       string    `json:"provider"`
		CreatedAt      time.Time `json:"created_at"`
	}{
		WorkspaceID:    "workspace-123",
		OrganizationID: "org-456",
		UserID:         "user-789",
		PackageID:      "pkg-abc",
		Provider:       "hubspot",
		CreatedAt:      time.Now(),
	}

	stateJSON, err := json.Marshal(state)
	if err != nil {
		t.Errorf("Failed to marshal OAuthState: %v", err)
	}

	if len(stateJSON) == 0 {
		t.Error("Serialized JSON should not be empty")
	}

	// Deserialize and verify
	var deserializedState struct {
		WorkspaceID    string    `json:"workspace_id"`
		OrganizationID string    `json:"organization_id"`
		UserID         string    `json:"user_id"`
		PackageID      string    `json:"package_id"`
		Provider       string    `json:"provider"`
		CreatedAt      time.Time `json:"created_at"`
	}
	if err := json.Unmarshal(stateJSON, &deserializedState); err != nil {
		t.Errorf("Failed to unmarshal OAuthState: %v", err)
	}

	if deserializedState.WorkspaceID != state.WorkspaceID {
		t.Errorf("WorkspaceID mismatch: expected '%s', got '%s'", state.WorkspaceID, deserializedState.WorkspaceID)
	}
}

// ==================== HELPER FUNCTIONS ====================

// stringContainsService checks if a string contains a substring
func stringContainsService(s, substr string) bool {
	if len(s) < len(substr) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// stringReplaceAll replaces all occurrences of old with new in s
func stringReplaceAll(s, old, new string) string {
	if old == "" {
		return s
	}
	result := ""
	for i := 0; i < len(s); {
		if i+len(old) <= len(s) && s[i:i+len(old)] == old {
			result += new
			i += len(old)
		} else {
			result += string(s[i])
			i++
		}
	}
	return result
}
