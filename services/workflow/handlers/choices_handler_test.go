package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func newTestLogger() *clients.Logger {
	config := &entities.Config{LogLevel: "info"}
	return clients.NewLogger(config)
}

// mockDataManager implements data.Manager for testing
type mockDataManager struct {
	actionRegistries map[string]*entities.ActionRegistry
	actionPackages   map[string]*entities.ActionPackage
	orgApiKeys       map[string]*entities.OrganizationApiKey
}

func (m *mockDataManager) GetActionRegistryFromDB(ctx context.Context, actionID string) (*entities.ActionRegistry, error) {
	if action, ok := m.actionRegistries[actionID]; ok {
		return action, nil
	}
	return nil, fmt.Errorf("action not found: %s", actionID)
}

func (m *mockDataManager) GetActionPackageFromDB(ctx context.Context, packageID string) (*entities.ActionPackage, error) {
	if pkg, ok := m.actionPackages[packageID]; ok {
		return pkg, nil
	}
	return nil, fmt.Errorf("package not found: %s", packageID)
}

// Implement other required methods with empty implementations
func (m *mockDataManager) SaveCellResult(ctx context.Context, cell entities.CellData) error {
	return nil
}
func (m *mockDataManager) SaveCellResultVersioned(ctx context.Context, cell entities.CellData) (int, error) {
	return 0, nil
}
func (m *mockDataManager) BulkUpsertCells(ctx context.Context, cells []entities.CellData) error {
	return nil
}
func (m *mockDataManager) SkipQueuedCells(ctx context.Context, jobID string, rowIDs []string, message string) error {
	return nil
}
func (m *mockDataManager) GetCell(ctx context.Context, rowID string, columnID string) (*entities.CellData, error) {
	return nil, nil
}
func (m *mockDataManager) GetCellsByRow(ctx context.Context, rowID string, fields []string) (map[string]*entities.CellData, error) {
	return nil, nil
}
func (m *mockDataManager) GetLastNCellsByColumn(ctx context.Context, columnID string, n int, fields []string) ([]*entities.CellData, error) {
	return nil, nil
}
func (m *mockDataManager) GetCellsByRowsAndColumns(ctx context.Context, rowIDs []string, columnIDs []string, fields []string) ([]*entities.CellData, error) {
	return nil, nil
}
func (m *mockDataManager) GetTableColumns(ctx context.Context, tableInstanceID string) ([]*entities.TableColumn, error) {
	return nil, nil
}
func (m *mockDataManager) GetTableInstance(ctx context.Context, tableInstanceID string, fields []string) (*entities.TableInstanceData, error) {
	return &entities.TableInstanceData{}, nil
}
func (m *mockDataManager) UpdateDatasourceOffset(ctx context.Context, columnID, expected, next string) (bool, error) {
	return true, nil
}
func (m *mockDataManager) MarkColumnActionUsageIncremented(ctx context.Context, columnID string, actionID string) error {
	return nil
}
func (m *mockDataManager) UpdateJobQueue(ctx context.Context, job entities.JobQueue) error {
	return nil
}
func (m *mockDataManager) GetJobQueueStatus(ctx context.Context, jobID string) (string, error) {
	return "", nil
}
func (m *mockDataManager) GetTotalCreditsUsedByJobID(ctx context.Context, jobID string) (int, error) {
	return 0, nil
}
func (m *mockDataManager) StartJob(ctx context.Context, jobID string, startedAt time.Time) (bool, error) {
	return true, nil
}
func (m *mockDataManager) TouchJobs(ctx context.Context, jobIDs []string) error { return nil }
func (m *mockDataManager) ListStaleJobs(ctx context.Context, cutoff entities.StaleJobCutoff, afterID string, limit int) ([]entities.JobQueue, error) {
	return nil, nil
}
func (m *mockDataManager) FailLostJob(ctx context.Context, jobID, tableInstanceID, errMsg string, cutoff entities.StaleJobCutoff) (bool, error) {
	return false, nil
}
func (m *mockDataManager) RedriveLostJob(ctx context.Context, jobID, tableInstanceID string, cutoff entities.StaleJobCutoff, maxAttempts int) (bool, error) {
	return false, nil
}
func (m *mockDataManager) UpdateTableInstanceStatus(ctx context.Context, tableInstanceID string, status string) error {
	return nil
}
func (m *mockDataManager) GetWaterfallTemplateFromDB(ctx context.Context, waterfallID string) (*entities.WaterfallTemplate, error) {
	return nil, nil
}
func (m *mockDataManager) GetOrganizationApiKeyFromDB(ctx context.Context, organizationID, workspaceID, packageID string) (*entities.OrganizationApiKey, error) {
	return nil, nil
}
func (m *mockDataManager) GetOrganizationApiKeyByID(ctx context.Context, id string) (*entities.OrganizationApiKey, error) {
	if key, ok := m.orgApiKeys[id]; ok {
		return key, nil
	}
	return nil, fmt.Errorf("api key not found: %s", id)
}
func (m *mockDataManager) GetAllActionRegistries(ctx context.Context) (map[string]*entities.ActionRegistry, error) {
	return nil, nil
}
func (m *mockDataManager) GetAllActionPackages(ctx context.Context) (map[string]*entities.ActionPackage, error) {
	return nil, nil
}
func (m *mockDataManager) GetAllWaterfallTemplates(ctx context.Context) (map[string]*entities.WaterfallTemplate, error) {
	return nil, nil
}
func (m *mockDataManager) GetAllOrganizationApiKeys(ctx context.Context) (map[string]*entities.OrganizationApiKey, error) {
	return nil, nil
}
func (m *mockDataManager) GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error) {
	return "", nil
}
func (m *mockDataManager) GetActiveRichAPIWorkspaceKey(ctx context.Context, workspaceID string) (*entities.OrganizationApiKey, error) {
	return nil, nil
}

func (m *mockDataManager) GetVerifiedWorkspaceAPIKeyByPackageKey(ctx context.Context, workspaceID, packageKey string) (*entities.OrganizationApiKey, error) {
	return nil, nil
}
func (m *mockDataManager) GetAIModelFromDB(ctx context.Context, modelID string) (*entities.AIModel, error) {
	return nil, nil
}
func (m *mockDataManager) GetPrompt(ctx context.Context, promptID string) (*entities.Prompt, error) {
	return nil, nil
}
func (m *mockDataManager) GetAllAIModels(ctx context.Context) (map[string]*entities.AIModel, error) {
	return nil, nil
}
func (m *mockDataManager) BulkCreateTableRows(ctx context.Context, rows []entities.TableRow) error {
	return nil
}
func (m *mockDataManager) BulkCreateTableRowsWithCells(ctx context.Context, rows []entities.TableRow, cells []entities.CellData) error {
	return nil
}
func (m *mockDataManager) GetTableRowCount(ctx context.Context, tableInstanceID string) (int, error) {
	return 0, nil
}
func (m *mockDataManager) GetTableRowIDs(ctx context.Context, tableInstanceID string, limit int) ([]string, error) {
	return nil, nil
}
func (m *mockDataManager) ReserveExpansionRowsWithCells(ctx context.Context, tableInstanceID string, rowCells []entities.ExpansionRow, createdByUserID string) ([]string, int, error) {
	return nil, 0, nil
}
func (m *mockDataManager) GetRowExpansionKeys(ctx context.Context, rowIDs []string) (map[string]string, error) {
	return nil, nil
}
func (m *mockDataManager) MatchExpansionKeys(ctx context.Context, tableInstanceID string, keys []string) (map[string]string, error) {
	return nil, nil
}
func (m *mockDataManager) SetRowExpansionKey(ctx context.Context, rowID, key string) error {
	return nil
}
func (m *mockDataManager) GetExpansionChildRowIDs(ctx context.Context, tableInstanceID, sourceRowID, columnID, jobID string) ([]string, error) {
	return nil, nil
}
func (m *mockDataManager) GetCellByTableAndColumn(ctx context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error) {
	return nil, nil
}
func (m *mockDataManager) LookupCellByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error) {
	return nil, nil
}
func (m *mockDataManager) LookupCountByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error) {
	return 0, nil
}
func (m *mockDataManager) UpsertRowByKey(ctx context.Context, sourceTableID, targetTableID, dedupKeyColumnID, dedupKeyValue, createdByUserID string, cellValues map[string]any) (string, bool, error) {
	return "", false, nil
}
func (m *mockDataManager) CreateJobQueue(ctx context.Context, job *entities.JobQueue) error {
	return nil
}
func (m *mockDataManager) CheckCrossTableTarget(ctx context.Context, sourceTableID, targetTableID, columnID string) error {
	return nil
}
func (m *mockDataManager) GetRowIDByIndex(ctx context.Context, tableInstanceID string, rowIndex int) (string, error) {
	return "", nil
}
func (m *mockDataManager) GetOrCreateRowIDByIndex(ctx context.Context, tableInstanceID string, rowIndex int, createdByUserID string) (string, error) {
	return "", nil
}
func (m *mockDataManager) GetRowIndexByID(ctx context.Context, tableInstanceID string, rowID string) (int, error) {
	return 0, nil
}
func (m *mockDataManager) GetEnrichmentCache(ctx context.Context, provider string, actionType string, inputHash string) (*entities.EnrichmentCache, error) {
	return nil, nil
}
func (m *mockDataManager) SetEnrichmentCache(ctx context.Context, entry *entities.EnrichmentCache) error {
	return nil
}

// mockSecretsManager implements secretsmanager.Client for testing
type mockSecretsManager struct {
	gets    int
	secrets map[string]string
}

func (m *mockSecretsManager) Get(ctx context.Context, secretName string, keyName string) (interface{}, error) {
	m.gets++
	if secret, ok := m.secrets[secretName]; ok {
		if keyName == "" {
			return secret, nil
		}
		// For testing, return the secret value even with keyName
		return secret, nil
	}
	return nil, fmt.Errorf("secret not found: %s", secretName)
}

func (m *mockSecretsManager) Update(ctx context.Context, secretName string, keyName string, value interface{}) error {
	if m.secrets == nil {
		m.secrets = make(map[string]string)
	}
	m.secrets[secretName] = fmt.Sprintf("%v", value)
	return nil
}

func (m *mockSecretsManager) DeleteKey(ctx context.Context, secretName string, keyName string) error {
	// For testing, just remove the secret
	delete(m.secrets, secretName)
	return nil
}

func (m *mockSecretsManager) DeleteWorkspaceKeys(ctx context.Context, secretName string, workspaceID string) error {
	// For testing, just remove the secret
	delete(m.secrets, secretName)
	return nil
}

func (m *mockSecretsManager) DeleteSecret(ctx context.Context, secretName string, recoveryWindowDays int64) error {
	delete(m.secrets, secretName)
	return nil
}

func (m *mockSecretsManager) List(ctx context.Context, namePrefix ...string) ([]secretsmanager.SecretMetadata, error) {
	var result []secretsmanager.SecretMetadata
	for name := range m.secrets {
		if len(namePrefix) == 0 || strings.HasPrefix(name, namePrefix[0]) {
			result = append(result, secretsmanager.SecretMetadata{Name: name})
		}
	}
	return result, nil
}

func TestChoicesHandler_Handle_InvalidPath(t *testing.T) {
	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	handler := NewChoicesHandler(logger, &mockDataManager{}, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	tests := []struct {
		name string
		path string
	}{
		{"empty path", "/workflow/actions/"},
		{"missing param name", "/workflow/actions/action-123/input-parameters/choices"},
		{"missing choices", "/workflow/actions/action-123/input-parameters/param1"},
		{"invalid format", "/workflow/actions/action-123/invalid/param1/choices"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			w := httptest.NewRecorder()

			handler.Handle(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
			}
		})
	}
}

func TestChoicesHandler_Handle_ActionNotFound(t *testing.T) {
	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	dataManager := &mockDataManager{
		actionRegistries: make(map[string]*entities.ActionRegistry),
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/non-existent/input-parameters/param1/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestChoicesHandler_Handle_ParameterNotFound(t *testing.T) {
	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"otherParam","type":"text"}]`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123": paramAction,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/non-existent/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestChoicesHandler_Handle_NotDynamicSelect(t *testing.T) {
	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"param1","type":"text"}]`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123": paramAction,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/param1/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestChoicesHandler_Handle_MissingSelectConfig(t *testing.T) {
	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"param1","type":"dynamic_select"}]`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123": paramAction,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/param1/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestChoicesHandler_Handle_Success_WithOutputSchemaNames(t *testing.T) {
	// Mock API server that returns choices data
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]interface{}{
			"data": map[string]interface{}{
				"contacts": []map[string]interface{}{
					{"contact_id": "1", "contact_firstname": "John"},
					{"contact_id": "2", "contact_firstname": "Jane"},
					{"contact_id": "3", "contact_firstname": "Bob"},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	// Param action with dynamic_select
	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"contact","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"contact_id","labelPath":"firstname"}}]`,
	}

	// Choices action with output schema
	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET"}`
	choicesAction := &entities.ActionRegistry{
		ID:                    "choices-action-456",
		PackageID:             "package-123",
		ActionConfig:          &actionConfigJSON,
		InputParameterSchema:  `[]`,
		OutputParameterSchema: `[{"name":"contact_id","outputPath":"$.data.contacts[*].contact_id"},{"name":"firstname","outputPath":"$.data.contacts[*].contact_firstname"}]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/contact/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
		return
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	choicesRaw, ok := response["choices"]
	if !ok {
		t.Fatalf("response missing 'choices' field")
	}

	choicesArray, ok := choicesRaw.([]interface{})
	if !ok {
		t.Fatalf("choices field is not an array")
	}

	result := make([]map[string]interface{}, len(choicesArray))
	for i, item := range choicesArray {
		result[i] = item.(map[string]interface{})
	}

	if len(result) != 3 {
		t.Errorf("expected 3 choices, got %d", len(result))
	}

	expectedChoices := []map[string]interface{}{
		{"value": "1", "label": "John"},
		{"value": "2", "label": "Jane"},
		{"value": "3", "label": "Bob"},
	}

	for i, choice := range result {
		if choice["value"] != expectedChoices[i]["value"] {
			t.Errorf("choice %d: expected value %v, got %v", i, expectedChoices[i]["value"], choice["value"])
		}
		if choice["label"] != expectedChoices[i]["label"] {
			t.Errorf("choice %d: expected label %v, got %v", i, expectedChoices[i]["label"], choice["label"])
		}
	}
}

func TestChoicesHandler_Handle_Success_WithDirectJSONPaths(t *testing.T) {
	// Mock API server
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]interface{}{
			"items": []map[string]interface{}{
				{"id": "a", "name": "Alpha"},
				{"id": "b", "name": "Beta"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"item","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"$.items[*].id","labelPath":"$.items[*].name"}}]`,
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET"}`
	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		ActionConfig:         &actionConfigJSON,
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/item/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
		return
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	choicesRaw, ok := response["choices"]
	if !ok {
		t.Fatalf("response missing 'choices' field")
	}

	choicesArray, ok := choicesRaw.([]interface{})
	if !ok {
		t.Fatalf("choices field is not an array")
	}

	result := make([]map[string]interface{}, len(choicesArray))
	for i, item := range choicesArray {
		result[i] = item.(map[string]interface{})
	}

	if len(result) != 2 {
		t.Errorf("expected 2 choices, got %d", len(result))
	}
}

func TestChoicesHandler_Handle_AuthRequired_NoAccountID(t *testing.T) {
	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"contact","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"contact_id","labelPath":"firstname"}}]`,
		PackageID:            "package-123",
	}

	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"api_key"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/contact/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d. Body: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestChoicesHandler_Handle_AuthRequired_NoWorkspaceID(t *testing.T) {
	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"contact","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"contact_id","labelPath":"firstname"}}]`,
		PackageID:            "package-123",
	}

	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"api_key"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	// accountId is present but the backend did not say which workspace is asking.
	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/contact/choices?accountId=acct-1", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d. Body: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestChoicesHandler_Handle_APIReturnsError(t *testing.T) {
	// Mock API server that returns error
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"internal server error"}`))
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"contact","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"$.items[*].id","labelPath":"$.items[*].name"}}]`,
		PackageID:            "package-123",
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET"}`
	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		ActionConfig:         &actionConfigJSON,
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/contact/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusBadGateway {
		t.Errorf("expected status %d, got %d", http.StatusBadGateway, w.Code)
	}
}

func TestChoicesHandler_Handle_InvalidJSONResponse(t *testing.T) {
	// Mock API server that returns invalid JSON
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`invalid json`))
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		PackageID:            "package-123",
		InputParameterSchema: `[{"name":"contact","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"$.items[*].id","labelPath":"$.items[*].name"}}]`,
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET"}`
	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		ActionConfig:         &actionConfigJSON,
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/contact/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, w.Code)
	}
}

func TestChoicesHandler_Handle_InvalidValuePath(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		PackageID:            "package-123",
		InputParameterSchema: `[{"name":"contact","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"[invalid","labelPath":"$.items[*].name"}}]`,
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET"}`
	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		ActionConfig:         &actionConfigJSON,
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/contact/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, w.Code)
	}
}

func TestChoicesHandler_Handle_MismatchedArrayLengths(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]interface{}{
			"values": []string{"a", "b", "c"},
			"labels": []string{"Alpha", "Beta"}, // Missing one label
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		PackageID:            "package-123",
		InputParameterSchema: `[{"name":"item","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"$.values[*]","labelPath":"$.labels[*]"}}]`,
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET"}`
	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		ActionConfig:         &actionConfigJSON,
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/item/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
		return
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	choicesRaw, ok := response["choices"]
	if !ok {
		t.Fatalf("response missing 'choices' field")
	}

	choicesArray, ok := choicesRaw.([]interface{})
	if !ok {
		t.Fatalf("choices field is not an array")
	}

	result := make([]map[string]interface{}, len(choicesArray))
	for i, item := range choicesArray {
		result[i] = item.(map[string]interface{})
	}

	// Should have 3 items (from values array), with last label being empty
	if len(result) != 3 {
		t.Errorf("expected 3 choices, got %d", len(result))
	}
	if result[2]["label"] != "" {
		t.Errorf("expected empty label for third item, got %v", result[2]["label"])
	}
}

func TestChoicesHandler_Handle_SkipsMissingValues(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]interface{}{
			"values": []interface{}{"a", nil, "c"}, // nil value in middle
			"labels": []string{"Alpha", "Beta", "Charlie"},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		PackageID:            "package-123",
		InputParameterSchema: `[{"name":"item","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"$.values[*]","labelPath":"$.labels[*]"}}]`,
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET"}`
	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-456",
		PackageID:            "package-123",
		ActionConfig:         &actionConfigJSON,
		InputParameterSchema: `[]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-123":   paramAction,
			"choices-action-456": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/item/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
		return
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	choicesRaw, ok := response["choices"]
	if !ok {
		t.Fatalf("response missing 'choices' field")
	}

	choicesArray, ok := choicesRaw.([]interface{})
	if !ok {
		t.Fatalf("choices field is not an array")
	}

	result := make([]map[string]interface{}, len(choicesArray))
	for i, item := range choicesArray {
		result[i] = item.(map[string]interface{})
	}

	// Should skip the item with nil value, so only 2 items
	if len(result) != 2 {
		t.Errorf("expected 2 choices (skipping nil value), got %d", len(result))
	}
}

func TestChoicesHandler_Handle_HeyReachAppliesSchemaDefaults(t *testing.T) {
	var capturedBody map[string]interface{}
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { _ = r.Body.Close() }()
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, hasOffset := capturedBody["offset"]; !hasOffset {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"offset is required"}`))
			return
		}
		if _, hasLimit := capturedBody["limit"]; !hasLimit {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"limit is required"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"totalCount":2,"items":[{"id":101,"name":"Outbound Q4"},{"id":9007199254740993,"name":"Founders List"}]}`))
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "heyreach-get-leads-from-campaign",
		PackageID:            "package-123",
		InputParameterSchema: `[{"name":"campaign_id","type":"dynamic_select","optional":false,"selectConfig":{"actionId":"heyreach-get-all-campaigns","valuePath":"campaign_id","labelPath":"campaign_name"}}]`,
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"POST","body":{"limit":"{{limit}}","offset":"{{offset}}"}}`
	choicesAction := &entities.ActionRegistry{
		ID:                    "heyreach-get-all-campaigns",
		PackageID:             "package-123",
		ActionConfig:          &actionConfigJSON,
		InputParameterSchema:  `[{"name":"offset","type":"number","optional":true,"input_type":"direct","defaultValue":0},{"name":"limit","type":"number","optional":true,"input_type":"direct","defaultValue":10}]`,
		OutputParameterSchema: `[{"name":"campaign_id","type":"array","outputPath":"$.items[*].id"},{"name":"campaign_name","type":"array","outputPath":"$.items[*].name"}]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"heyreach-get-leads-from-campaign": paramAction,
			"heyreach-get-all-campaigns":       choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/heyreach-get-leads-from-campaign/input-parameters/campaign_id/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d. Body: %s (capturedBody=%v)", http.StatusOK, w.Code, w.Body.String(), capturedBody)
	}

	if capturedBody["offset"] != float64(0) || capturedBody["limit"] != float64(10) {
		t.Fatalf("expected body {offset:0, limit:10}, got %#v", capturedBody)
	}

	var response struct {
		Choices []struct {
			Value interface{} `json:"value"`
			Label string      `json:"label"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(response.Choices) != 2 {
		t.Fatalf("expected 2 choices, got %d", len(response.Choices))
	}
	if response.Choices[0].Value != "101" || response.Choices[0].Label != "Outbound Q4" {
		t.Fatalf("unexpected first choice: %+v", response.Choices[0])
	}
	if response.Choices[1].Value != "9007199254740993" || response.Choices[1].Label != "Founders List" {
		t.Fatalf("unexpected second choice: %+v", response.Choices[1])
	}
}

func TestChoicesHandler_Handle_NumericAndBooleanQueryAndHeaderDefaults(t *testing.T) {
	var capturedQuery string
	var capturedLimitHeader string
	var capturedActiveHeader string

	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedQuery = r.URL.RawQuery
		capturedLimitHeader = r.Header.Get("X-Limit")
		capturedActiveHeader = r.Header.Get("X-Active")
		if r.URL.Query().Get("limit") != "1000000" || r.URL.Query().Get("offset") != "0" || r.URL.Query().Get("active") != "true" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"missing query defaults"}`))
			return
		}
		if capturedLimitHeader != "1000000" || capturedActiveHeader != "true" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"missing header defaults"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"1","name":"One"}]}`))
	}))
	defer apiServer.Close()

	logger := newTestLogger()
	config := &entities.Config{ServerPort: "8080"}

	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-qh",
		PackageID:            "package-123",
		InputParameterSchema: `[{"name":"item","type":"dynamic_select","selectConfig":{"actionId":"choices-action-qh","valuePath":"$.items[*].id","labelPath":"$.items[*].name"}}]`,
	}

	actionConfigJSON := `{"url":"` + apiServer.URL + `","method":"GET","query":{"limit":"{{limit}}","offset":"{{offset}}","active":"{{active}}"},"headers":{"X-Limit":"{{limit}}","X-Active":"{{active}}"}}`
	choicesAction := &entities.ActionRegistry{
		ID:                   "choices-action-qh",
		PackageID:            "package-123",
		ActionConfig:         &actionConfigJSON,
		InputParameterSchema: `[{"name":"offset","type":"number","optional":true,"input_type":"direct","defaultValue":0},{"name":"limit","type":"number","optional":true,"input_type":"direct","defaultValue":1000000},{"name":"active","type":"boolean","optional":true,"input_type":"direct","defaultValue":true}]`,
	}

	actionPackage := &entities.ActionPackage{
		ID:         "package-123",
		AuthConfig: `{"type":"none"}`,
	}

	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"param-action-qh":   paramAction,
			"choices-action-qh": choicesAction,
		},
		actionPackages: map[string]*entities.ActionPackage{
			"package-123": actionPackage,
		},
	}

	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, config, nil, nil)

	handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-qh/input-parameters/item/choices", nil)
	w := httptest.NewRecorder()

	handler.Handle(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d. Body: %s (query=%q, X-Limit=%q, X-Active=%q)",
			http.StatusOK, w.Code, w.Body.String(), capturedQuery, capturedLimitHeader, capturedActiveHeader)
	}
}

type stubChoicesComposioClient struct {
	toolCalls  int
	proxyCalls int
	toolFn     func(ctx context.Context, toolSlug string, req composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error)
	proxyFn    func(ctx context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error)
}

func (s *stubChoicesComposioClient) HealthCheck(context.Context) error { return nil }
func (s *stubChoicesComposioClient) ManagedAuthConfigID(context.Context, string) (string, error) {
	return "", nil
}

func (s *stubChoicesComposioClient) CreateConnectLink(context.Context, composio.ConnectLinkRequest) (*composio.ConnectLinkResponse, error) {
	return nil, nil
}
func (s *stubChoicesComposioClient) GetConnectedAccount(context.Context, string) (*composio.ConnectedAccount, error) {
	return nil, nil
}
func (s *stubChoicesComposioClient) DeleteConnectedAccount(context.Context, string) error { return nil }
func (s *stubChoicesComposioClient) ExecuteTool(ctx context.Context, toolSlug string, req composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
	s.toolCalls++
	if s.toolFn != nil {
		return s.toolFn(ctx, toolSlug, req)
	}
	return &composio.ExecuteToolResponse{Successful: true, Data: map[string]any{}}, nil
}
func (s *stubChoicesComposioClient) ExecuteProxy(ctx context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
	s.proxyCalls++
	if s.proxyFn != nil {
		return s.proxyFn(ctx, req)
	}
	return &composio.ExecuteProxyResponse{Status: 200, Data: map[string]any{}}, nil
}

func TestChoicesHandler_Handle_ComposioToolAndProxy(t *testing.T) {
	wsID := "ws-1"
	otherWsID := "ws-other"
	authMeta := `{"auth_type":"composio","composio_connected_account_id":"ca_sheets_1","composio_user_id":"user-1","toolkit":"googlesheets"}`

	makeDataManager := func(actionCfgJSON string, apiKey *entities.OrganizationApiKey) *mockDataManager {
		return &mockDataManager{
			actionRegistries: map[string]*entities.ActionRegistry{
				"param-action": {
					ID:                   "param-action",
					PackageID:            "pkg-sheets",
					InputParameterSchema: `[{"name":"spreadsheetId","type":"dynamic_select","selectConfig":{"actionId":"choices-action","valuePath":"$.files[*].id","labelPath":"$.files[*].name"}}]`,
				},
				"choices-action": {
					ID:                   "choices-action",
					PackageID:            "pkg-sheets",
					ActionKey:            "GOOGLESHEETS_LIST_SPREADSHEETS",
					ActionConfig:         &actionCfgJSON,
					InputParameterSchema: `[]`,
				},
			},
			actionPackages: map[string]*entities.ActionPackage{
				"pkg-sheets": {
					ID:         "pkg-sheets",
					AuthConfig: `{"type":"composio","toolkit":"googlesheets"}`,
				},
			},
			orgApiKeys: map[string]*entities.OrganizationApiKey{
				"acct-1": apiKey,
			},
		}
	}

	t.Run("composio tool mode resolves choices", func(t *testing.T) {
		stub := &stubChoicesComposioClient{
			toolFn: func(_ context.Context, toolSlug string, req composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
				if toolSlug != "GOOGLESHEETS_LIST_SPREADSHEETS" {
					t.Errorf("unexpected toolSlug: %s", toolSlug)
				}
				if req.ConnectedAccountID != "ca_sheets_1" {
					t.Errorf("unexpected connected account id: %s", req.ConnectedAccountID)
				}
				return &composio.ExecuteToolResponse{
					Successful: true,
					Data: map[string]any{
						"files": []map[string]any{
							{"id": "sheet-1", "name": "Q4 Leads"},
							{"id": "sheet-2", "name": "Customers"},
						},
					},
				}, nil
			},
		}

		dm := makeDataManager(`{"provider":"composio","tool_slug":"GOOGLESHEETS_LIST_SPREADSHEETS"}`, &entities.OrganizationApiKey{
			ID:             "acct-1",
			OrganizationID: "org-1",
			PackageID:      "pkg-sheets",
			IsActive:       true,
			WorkspaceID:    &wsID,
			AuthConfig:     &authMeta,
		})
		handler := NewChoicesHandler(newTestLogger(), dm, &mockSecretsManager{}, &entities.Config{ServerPort: "8080"}, stub, nil)
		handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

		req := httptest.NewRequest("GET", "/workflow/actions/param-action/input-parameters/spreadsheetId/choices?accountId=acct-1&workspaceId=ws-1", nil)
		w := httptest.NewRecorder()
		handler.Handle(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if stub.toolCalls != 1 || stub.proxyCalls != 0 {
			t.Fatalf("expected 1 tool call and 0 proxy calls, got %d/%d", stub.toolCalls, stub.proxyCalls)
		}
		var body struct {
			Choices []map[string]interface{} `json:"choices"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if len(body.Choices) != 2 || body.Choices[0]["value"] != "sheet-1" || body.Choices[0]["label"] != "Q4 Leads" {
			t.Fatalf("unexpected choices: %+v", body.Choices)
		}
	})

	t.Run("composio proxy mode resolves choices", func(t *testing.T) {
		stub := &stubChoicesComposioClient{
			proxyFn: func(_ context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
				if req.Endpoint != "/drive/v3/files" || req.Method != http.MethodGet {
					t.Errorf("unexpected proxy request: %+v", req)
				}
				return &composio.ExecuteProxyResponse{
					Status: 200,
					Data: map[string]any{
						"files": []map[string]any{
							{"id": "proxy-1", "name": "Proxy Sheet"},
						},
					},
				}, nil
			},
		}

		dm := makeDataManager(`{"provider":"composio","mode":"proxy","method":"GET","endpoint":"/drive/v3/files"}`, &entities.OrganizationApiKey{
			ID:             "acct-1",
			OrganizationID: "org-1",
			PackageID:      "pkg-sheets",
			IsActive:       true,
			WorkspaceID:    &wsID,
			AuthConfig:     &authMeta,
		})
		handler := NewChoicesHandler(newTestLogger(), dm, &mockSecretsManager{}, &entities.Config{ServerPort: "8080"}, stub, nil)
		handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

		req := httptest.NewRequest("GET", "/workflow/actions/param-action/input-parameters/spreadsheetId/choices?accountId=acct-1&workspaceId=ws-1", nil)
		w := httptest.NewRecorder()
		handler.Handle(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if stub.proxyCalls != 1 || stub.toolCalls != 0 {
			t.Fatalf("expected 1 proxy call and 0 tool calls, got %d/%d", stub.proxyCalls, stub.toolCalls)
		}
	})

	t.Run("rejects cross-workspace and nil-workspace composio connections", func(t *testing.T) {
		cases := []struct {
			name   string
			apiKey *entities.OrganizationApiKey
		}{
			{
				name: "different workspace",
				apiKey: &entities.OrganizationApiKey{
					ID:             "acct-1",
					OrganizationID: "org-1",
					PackageID:      "pkg-sheets",
					IsActive:       true,
					WorkspaceID:    &otherWsID,
					AuthConfig:     &authMeta,
				},
			},
			{
				name: "nil workspace",
				apiKey: &entities.OrganizationApiKey{
					ID:             "acct-1",
					OrganizationID: "org-1",
					PackageID:      "pkg-sheets",
					IsActive:       true,
					WorkspaceID:    nil,
					AuthConfig:     &authMeta,
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stub := &stubChoicesComposioClient{}
				dm := makeDataManager(`{"provider":"composio","tool_slug":"GOOGLESHEETS_LIST_SPREADSHEETS"}`, tc.apiKey)
				handler := NewChoicesHandler(newTestLogger(), dm, &mockSecretsManager{}, &entities.Config{ServerPort: "8080"}, stub, nil)
				handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

				req := httptest.NewRequest("GET", "/workflow/actions/param-action/input-parameters/spreadsheetId/choices?accountId=acct-1&workspaceId=ws-1", nil)
				w := httptest.NewRecorder()
				handler.Handle(w, req)

				if w.Code != http.StatusUnauthorized {
					t.Fatalf("expected 401 for %s, got %d: %s", tc.name, w.Code, w.Body.String())
				}
				if stub.toolCalls != 0 || stub.proxyCalls != 0 {
					t.Fatalf("composio client must not be called for unauthorized workspace")
				}
			})
		}
	})

	t.Run("unconfigured composio returns 503", func(t *testing.T) {
		dm := makeDataManager(`{"provider":"composio","tool_slug":"GOOGLESHEETS_LIST_SPREADSHEETS"}`, &entities.OrganizationApiKey{
			ID:             "acct-1",
			OrganizationID: "org-1",
			PackageID:      "pkg-sheets",
			IsActive:       true,
			WorkspaceID:    &wsID,
			AuthConfig:     &authMeta,
		})
		handler := NewChoicesHandler(newTestLogger(), dm, &mockSecretsManager{}, &entities.Config{ServerPort: "8080"}, nil, nil)
		handler.httpClient = http.DefaultClient // httptest servers listen on loopback, which the SSRF client blocks

		req := httptest.NewRequest("GET", "/workflow/actions/param-action/input-parameters/spreadsheetId/choices?accountId=acct-1&workspaceId=ws-1", nil)
		w := httptest.NewRecorder()
		handler.Handle(w, req)

		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d: %s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "COMPOSIO_API_KEY") {
			t.Fatalf("expected COMPOSIO_API_KEY hint, got %s", w.Body.String())
		}
	})
}

func TestChoicesHandler_Handle_BlocksPrivateIP(t *testing.T) {
	hit := false
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		_, _ = w.Write([]byte(`{"items":[{"id":"1","name":"One"}]}`))
	}))
	defer apiServer.Close() // listens on 127.0.0.1

	logger := newTestLogger()
	paramAction := &entities.ActionRegistry{
		ID:                   "param-action-123",
		InputParameterSchema: `[{"name":"item","type":"dynamic_select","selectConfig":{"actionId":"choices-action-456","valuePath":"$.items[*].id","labelPath":"$.items[*].name"}}]`,
	}
	cfg := `{"url":"` + apiServer.URL + `/not-internal","method":"GET"}`
	choicesAction := &entities.ActionRegistry{ID: "choices-action-456", PackageID: "package-123", ActionConfig: &cfg, InputParameterSchema: `[]`}
	dataManager := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{"param-action-123": paramAction, "choices-action-456": choicesAction},
		actionPackages:   map[string]*entities.ActionPackage{"package-123": {ID: "package-123", AuthConfig: `{"type":"none"}`}},
	}
	// Default (SSRF-guarded) client, no test override.
	handler := NewChoicesHandler(logger, dataManager, &mockSecretsManager{}, &entities.Config{ServerPort: "8080"}, nil, nil)

	req := httptest.NewRequest("GET", "/workflow/actions/param-action-123/input-parameters/item/choices", nil)
	w := httptest.NewRecorder()
	handler.Handle(w, req)

	if hit {
		t.Fatal("request reached a loopback server; SSRF guard did not block it")
	}
	if w.Code == http.StatusOK {
		t.Fatalf("expected an error status, got 200: %s", w.Body.String())
	}
}

func TestChoicesHandler_RejectsInactiveOrCrossPackageAccount(t *testing.T) {
	for _, tc := range []struct {
		name, packageID string
		active          bool
	}{
		{"inactive", "choices-package", false},
		{"other package", "form-package", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace, ref := "ws-1", "connection-ref"
			dm := &mockDataManager{
				actionRegistries: map[string]*entities.ActionRegistry{
					"form":    {PackageID: "form-package", InputParameterSchema: `[{"name":"item","type":"dynamic_select","selectConfig":{"actionId":"choices","valuePath":"$.id","labelPath":"$.name"}}]`},
					"choices": {PackageID: "choices-package"},
				},
				actionPackages: map[string]*entities.ActionPackage{
					"choices-package": {AuthConfig: `{"type":"api_key","fields":[{"name":"api_key"}]}`},
				},
				orgApiKeys: map[string]*entities.OrganizationApiKey{
					"acct": {WorkspaceID: &workspace, PackageID: tc.packageID, IsActive: tc.active, ExternalSecretReference: &ref},
				},
			}
			secrets := &mockSecretsManager{secrets: map[string]string{"": "fixture"}}
			h := NewChoicesHandler(newTestLogger(), dm, secrets, nil, nil, nil)
			w := httptest.NewRecorder()
			h.Handle(w, httptest.NewRequest(http.MethodGet, "/workflow/actions/form/input-parameters/item/choices?accountId=acct&workspaceId=ws-1", nil))
			if w.Code != http.StatusUnauthorized || secrets.gets != 0 {
				t.Fatalf("want unauthorized before secret lookup, got HTTP %d with %d reads", w.Code, secrets.gets)
			}
		})
	}
}

func TestChoicesHandler_ResolvesFirstPageWithoutRowInputs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "1" || r.URL.Query().Get("limit") != "50" {
			t.Errorf("expected first page of 50 campaigns, got %s", r.URL.RawQuery)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`[{"id":123,"name":"Campaign A"}]`))
	}))
	defer server.Close()
	config := `{"url":"` + server.URL + `","method":"GET","query":{"limit":"{{limit}}","page":"{{page}}"},"pagination":{"type":"offset","pagination_param":"page","page_size":50}}`
	store := &mockDataManager{
		actionRegistries: map[string]*entities.ActionRegistry{
			"push":      {ID: "push", PackageID: "reply", InputParameterSchema: `[{"name":"campaign_id","type":"dynamic_select","selectConfig":{"actionId":"campaigns","valuePath":"$[*].id","labelPath":"$[*].name"}}]`},
			"campaigns": {ID: "campaigns", PackageID: "reply", ActionConfig: &config, InputParameterSchema: `[]`},
		},
		actionPackages: map[string]*entities.ActionPackage{"reply": {ID: "reply", AuthConfig: `{"type":"none"}`}},
	}
	handler := NewChoicesHandler(newTestLogger(), store, &mockSecretsManager{}, &entities.Config{}, nil, nil)
	handler.httpClient = http.DefaultClient
	w := httptest.NewRecorder()
	handler.Handle(w, httptest.NewRequest("GET", "/workflow/actions/push/input-parameters/campaign_id/choices", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Campaign A") {
		t.Fatalf("campaign missing, status %d, body %s", w.Code, w.Body)
	}
}
