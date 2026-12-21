package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"gorm.io/gorm"
)

type formulaBYOKRepoStub struct {
	*nopRepo
	tables      map[string]*models.TableInstance
	columns     map[string][]models.TableColumn
	packages    map[string]*models.ActionPackage
	connections map[string]*models.WorkspaceApiKey // key: workspaceID + ":" + packageID
	aiModels    map[string]*models.AIModel
}

func (r *formulaBYOKRepoStub) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	tbl, ok := r.tables[id]
	if !ok {
		return nil, errors.New("table not found")
	}
	if workspaceID != "" && tbl.WorkspaceID != workspaceID {
		return nil, errors.New("table not found")
	}
	return tbl, nil
}

func (r *formulaBYOKRepoStub) GetColumnsByIDs(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error) {
	return r.columns[tableInstanceID], nil
}

func (r *formulaBYOKRepoStub) GetActionPackageByKey(ctx context.Context, packageKey string) (*models.ActionPackage, error) {
	pkg, ok := r.packages[packageKey]
	if !ok {
		return nil, errors.New("package not found")
	}
	return pkg, nil
}

func (r *formulaBYOKRepoStub) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID string, packageID string) (*models.WorkspaceApiKey, error) {
	conn, ok := r.connections[workspaceID+":"+packageID]
	if !ok {
		return nil, nil
	}
	return conn, nil
}

func (r *formulaBYOKRepoStub) GetAIModelByID(ctx context.Context, modelID string) (*models.AIModel, error) {
	m, ok := r.aiModels[modelID]
	if !ok {
		return nil, errors.New("model not found")
	}
	return m, nil
}

type formulaBYOKSecretStore struct {
	secrets map[string]interface{} // key: secretName + ":" + keyName
}

func (s *formulaBYOKSecretStore) Get(_ context.Context, secretName, keyName string) (interface{}, error) {
	v, ok := s.secrets[secretName+":"+keyName]
	if !ok {
		return nil, errors.New("secret not found")
	}
	return v, nil
}
func (s *formulaBYOKSecretStore) Update(context.Context, string, string, interface{}) error {
	return nil
}
func (s *formulaBYOKSecretStore) DeleteKey(context.Context, string, string) error { return nil }
func (s *formulaBYOKSecretStore) DeleteWorkspaceKeys(context.Context, string, string) error {
	return nil
}
func (s *formulaBYOKSecretStore) DeleteSecret(context.Context, string, int64) error { return nil }
func (s *formulaBYOKSecretStore) List(context.Context, ...string) ([]secretsmanager.SecretMetadata, error) {
	return nil, nil
}

type stubFormulaProviderFactory struct {
	providers map[string]ai.Provider
}

func (f *stubFormulaProviderFactory) GetProvider(name string) (ai.Provider, error) {
	p, ok := f.providers[name]
	if !ok {
		return nil, errors.New("unsupported AI provider: " + name)
	}
	return p, nil
}

func newTestLogger() *clients.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return &clients.Logger{Logger: l}
}

func TestFormulaServiceBYOK_NoKeysReturnsValidationError(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
		colID   = "33333333-3333-4333-8333-333333333333"
	)
	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		tables: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID},
		},
		columns: map[string][]models.TableColumn{
			tableID: {{ID: colID, TableInstanceID: tableID, ColumnName: "email", DataType: "text"}},
		},
		packages:    map[string]*models.ActionPackage{},
		connections: map[string]*models.WorkspaceApiKey{},
	}
	sm := &formulaBYOKSecretStore{secrets: map[string]interface{}{}}
	cfg := &entities.Config{OpenAIAPIKey: "", OpenRouterAPIKey: ""}

	svc := NewFormulaService(nil, repo, nil, nil, newTestLogger(), "gpt-4o-mini", sm, cfg)

	_, err := svc.GenerateFormula(context.Background(), &requests.GenerateFormulaRequest{
		WorkspaceID:      wsID,
		Prompt:           "Lowercase {{" + colID + "}}",
		TableInstanceID:  tableID,
		AvailableColumns: map[string]string{"email": colID},
	})
	require.Error(t, err)

	var domainErr *backendErrors.DomainError
	require.ErrorAs(t, err, &domainErr, "missing AI key must return a DomainError validation error, not generic 500")
	assert.Equal(t, backendErrors.CodeValidationFailed, domainErr.Code)
	assert.Contains(t, domainErr.Message, "No AI provider key configured")
}

func TestFormulaServiceBYOK_ResolvesWorkspaceOpenRouterKey(t *testing.T) {
	wsID := "22222222-2222-4222-8222-222222222222"
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		orgID   = "44444444-4444-4444-8444-444444444444"
		pkgID   = "55555555-5555-4555-8555-555555555555"
		colID   = "33333333-3333-4333-8333-333333333333"
	)

	var capturedAuth, capturedModel string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		capturedModel = payload.Model
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message":       map[string]any{"role": "assistant", "content": "LOWER({{email}})"},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	defer server.Close()

	secretRef := wsID + "/" + pkgID
	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		tables: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID},
		},
		columns: map[string][]models.TableColumn{
			tableID: {{ID: colID, TableInstanceID: tableID, ColumnName: "email", DataType: "text"}},
		},
		packages: map[string]*models.ActionPackage{
			"openrouter": {ID: pkgID, PackageKey: "openrouter"},
		},
		connections: map[string]*models.WorkspaceApiKey{
			wsID + ":" + pkgID: {
				ID:                      "conn-1",
				OrganizationID:          orgID,
				PackageID:               pkgID,
				WorkspaceID:             &wsID,
				ExternalSecretReference: &secretRef,
				IsActive:                true,
				VerificationStatus:      models.VerificationStatusVerified,
			},
		},
	}
	sm := &formulaBYOKSecretStore{
		secrets: map[string]interface{}{
			orgID + ":" + secretRef: map[string]interface{}{"api_key": "sk-or-byok-123"},
		},
	}
	cfg := &entities.Config{OpenAIAPIKey: "", OpenAIModel: "gpt-4o"}

	svc := NewFormulaService(nil, repo, nil, nil, newTestLogger(), cfg.OpenAIModel, sm, cfg).(*formulaService)
	svc.providerFactory = &stubFormulaProviderFactory{
		providers: map[string]ai.Provider{
			"openrouter": ai.NewOpenRouterProviderWithConfig(server.URL, server.Client()),
		},
	}

	resp, err := svc.GenerateFormula(context.Background(), &requests.GenerateFormulaRequest{
		WorkspaceID:      wsID,
		Prompt:           "Lowercase {{" + colID + "}}",
		TableInstanceID:  tableID,
		AvailableColumns: map[string]string{"email": colID},
	})
	require.NoError(t, err)
	assert.Equal(t, "Bearer sk-or-byok-123", capturedAuth)
	assert.True(t, strings.HasPrefix(capturedModel, "openai/"), "OpenRouter model must include vendor prefix, got %q", capturedModel)
	assert.Equal(t, "LOWER({{"+colID+"}})", resp.Formula)
	assert.NotEmpty(t, resp.Explanation)
	assert.NotEmpty(t, resp.SuggestedPrompts)
}

func TestFormulaServiceBYOK_ResolvesWorkspaceOpenAIKey(t *testing.T) {
	wsID := "22222222-2222-4222-8222-222222222222"
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		orgID   = "44444444-4444-4444-8444-444444444444"
		pkgID   = "66666666-6666-4666-8666-666666666666"
		colID   = "33333333-3333-4333-8333-333333333333"
	)

	var capturedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message":       map[string]any{"role": "assistant", "content": "UPPER({{email}})"},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	defer server.Close()

	secretRef := wsID + "/" + pkgID
	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		tables: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID},
		},
		columns: map[string][]models.TableColumn{
			tableID: {{ID: colID, TableInstanceID: tableID, ColumnName: "email", DataType: "text"}},
		},
		packages: map[string]*models.ActionPackage{
			"openai": {ID: pkgID, PackageKey: "openai"},
		},
		connections: map[string]*models.WorkspaceApiKey{
			wsID + ":" + pkgID: {
				ID:                      "conn-2",
				OrganizationID:          orgID,
				PackageID:               pkgID,
				WorkspaceID:             &wsID,
				ExternalSecretReference: &secretRef,
				IsActive:                true,
				VerificationStatus:      models.VerificationStatusVerified,
			},
		},
	}
	sm := &formulaBYOKSecretStore{
		secrets: map[string]interface{}{
			orgID + ":" + secretRef: map[string]interface{}{"api_key": "sk-openai-byok-456"},
		},
	}
	cfg := &entities.Config{OpenAIAPIKey: "", OpenAIModel: "gpt-4o-mini"}

	svc := NewFormulaService(nil, repo, nil, nil, newTestLogger(), cfg.OpenAIModel, sm, cfg).(*formulaService)
	svc.providerFactory = &stubFormulaProviderFactory{
		providers: map[string]ai.Provider{
			"openai": ai.NewOpenAIProviderWithConfig(server.URL, server.Client()),
		},
	}

	resp, err := svc.GenerateFormula(context.Background(), &requests.GenerateFormulaRequest{
		WorkspaceID:      wsID,
		Prompt:           "Uppercase {{" + colID + "}}",
		TableInstanceID:  tableID,
		AvailableColumns: map[string]string{"email": colID},
	})
	require.NoError(t, err)
	assert.Equal(t, "Bearer sk-openai-byok-456", capturedAuth)
	assert.Equal(t, "UPPER({{"+colID+"}})", resp.Formula)
	assert.NotEmpty(t, resp.Explanation)
	assert.NotEmpty(t, resp.SuggestedPrompts)
}

func TestTestAI_ResolvesBYOKBeforeEnvForAllProviders(t *testing.T) {
	wsID := "ws-ai-test"
	orgID := "org-ai-test"
	pkgID := "pkg-openrouter"
	secretRef := wsID + "/" + pkgID

	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		packages: map[string]*models.ActionPackage{
			"openrouter": {ID: pkgID, PackageKey: "openrouter"},
		},
		connections: map[string]*models.WorkspaceApiKey{
			wsID + ":" + pkgID: {
				ID:                      "conn-or",
				OrganizationID:          orgID,
				PackageID:               pkgID,
				WorkspaceID:             &wsID,
				ExternalSecretReference: &secretRef,
				IsActive:                true,
				VerificationStatus:      models.VerificationStatusVerified,
			},
		},
		aiModels: map[string]*models.AIModel{
			"model-or": {
				ID:       "model-or",
				Provider: "openrouter",
				ModelKey: "openai/gpt-4o-mini",
				IsActive: true,
			},
		},
	}
	sm := &formulaBYOKSecretStore{
		secrets: map[string]interface{}{
			orgID + ":" + secretRef: map[string]interface{}{"api_key": "sk-or-workspace"},
		},
	}

	svc := &service{
		config: &entities.Config{
			OpenRouterAPIKey: "sk-or-env-fallback",
			OpenAIAPIKey:     "sk-oa-env",
			AnthropicAPIKey:  "sk-ant-env",
			GeminiAPIKey:     "sk-gem-env",
			PerplexityAPIKey: "sk-pplx-env",
		},
		repo:                 repo,
		secretsManagerClient: sm,
		logger:               newTestLogger(),
	}

	got, err := svc.resolveAIProviderAPIKey(context.Background(), wsID, "openrouter")
	require.NoError(t, err)
	assert.Equal(t, "sk-or-workspace", got)

	gotFallback, err := svc.resolveAIProviderAPIKey(context.Background(), "other-ws", "openrouter")
	require.NoError(t, err)
	assert.Equal(t, "sk-or-env-fallback", gotFallback)

	for provider, want := range map[string]string{
		"openai":     "sk-oa-env",
		"anthropic":  "sk-ant-env",
		"gemini":     "sk-gem-env",
		"perplexity": "sk-pplx-env",
	} {
		k, err := svc.resolveAIProviderAPIKey(context.Background(), wsID, provider)
		require.NoError(t, err)
		assert.Equal(t, want, k)
	}
}

func TestFormulaServiceBYOK_EnvOpenRouterFallbackAndRetry(t *testing.T) {
	wsID := "22222222-2222-4222-8222-222222222222"
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		colID   = "33333333-3333-4333-8333-333333333333"
	)

	attempts := 0
	var capturedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		capturedAuth = r.Header.Get("Authorization")
		formula := "LOWER({{email}}" // unbalanced parenthesis to trigger syntax retry
		if attempts > 1 {
			formula = "LOWER({{email}})"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message":       map[string]any{"role": "assistant", "content": formula},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	defer server.Close()

	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		tables: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID},
		},
		columns: map[string][]models.TableColumn{
			tableID: {{ID: colID, TableInstanceID: tableID, ColumnName: "email", DataType: "text"}},
		},
		packages:    map[string]*models.ActionPackage{},
		connections: map[string]*models.WorkspaceApiKey{},
	}
	sm := &formulaBYOKSecretStore{secrets: map[string]interface{}{}}
	cfg := &entities.Config{OpenAIAPIKey: "", OpenRouterAPIKey: "sk-or-env-999", OpenAIModel: "gpt-4o-mini"}

	svc := NewFormulaService(nil, repo, nil, nil, newTestLogger(), cfg.OpenAIModel, sm, cfg).(*formulaService)
	svc.providerFactory = &stubFormulaProviderFactory{
		providers: map[string]ai.Provider{
			"openrouter": ai.NewOpenRouterProviderWithConfig(server.URL, server.Client()),
		},
	}

	resp, err := svc.GenerateFormula(context.Background(), &requests.GenerateFormulaRequest{
		WorkspaceID:      wsID,
		Prompt:           "Lowercase {{" + colID + "}}",
		TableInstanceID:  tableID,
		AvailableColumns: map[string]string{"email": colID},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, attempts)
	assert.Equal(t, "Bearer sk-or-env-999", capturedAuth)
	assert.Equal(t, "LOWER({{"+colID+"}})", resp.Formula)
	assert.NotEmpty(t, resp.Explanation)
	assert.NotEmpty(t, resp.SuggestedPrompts)
}

func TestFormulaServiceBYOK_RejectsCrossWorkspaceTable(t *testing.T) {
	wsOwner := "22222222-2222-4222-8222-222222222222"
	wsCaller := "99999999-9999-4999-8999-999999999999"
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		colID   = "33333333-3333-4333-8333-333333333333"
	)

	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		tables: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsOwner},
		},
		columns: map[string][]models.TableColumn{
			tableID: {{ID: colID, TableInstanceID: tableID, ColumnName: "email", DataType: "text"}},
		},
	}
	svc := NewFormulaService(nil, repo, nil, nil, newTestLogger(), "gpt-4o-mini", nil, &entities.Config{})

	for _, tc := range []struct{ workspaceID, wantErr string }{
		{wsCaller, "table not found"},
		// Copilot gRPC calls arrive without middleware; no workspace must not mean any workspace.
		{"", "workspace_id is required"},
	} {
		_, err := svc.GenerateFormula(context.Background(), &requests.GenerateFormulaRequest{
			WorkspaceID:      tc.workspaceID,
			Prompt:           "Lowercase {{" + colID + "}}",
			TableInstanceID:  tableID,
			AvailableColumns: map[string]string{"email": colID},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), tc.wantErr)
	}
}

func TestFormulaServiceBYOK_EmptyPkgOpenAIClientFallsBackToOpenRouterBYOK(t *testing.T) {
	wsID := "22222222-2222-4222-8222-222222222222"
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		orgID   = "44444444-4444-4444-8444-444444444444"
		pkgID   = "55555555-5555-4555-8555-555555555555"
		colID   = "33333333-3333-4333-8333-333333333333"
	)

	var capturedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message":       map[string]any{"role": "assistant", "content": "LOWER({{email}})"},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	defer server.Close()

	secretRef := wsID + "/" + pkgID
	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		tables: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID},
		},
		columns: map[string][]models.TableColumn{
			tableID: {{ID: colID, TableInstanceID: tableID, ColumnName: "email", DataType: "text"}},
		},
		packages: map[string]*models.ActionPackage{
			"openrouter": {ID: pkgID, PackageKey: "openrouter"},
		},
		connections: map[string]*models.WorkspaceApiKey{
			wsID + ":" + pkgID: {
				ID:                      "conn-di-1",
				OrganizationID:          orgID,
				PackageID:               pkgID,
				WorkspaceID:             &wsID,
				ExternalSecretReference: &secretRef,
				IsActive:                true,
				VerificationStatus:      models.VerificationStatusVerified,
			},
		},
	}
	sm := &formulaBYOKSecretStore{
		secrets: map[string]interface{}{
			orgID + ":" + secretRef: map[string]interface{}{"api_key": "sk-or-di-byok"},
		},
	}
	cfg := &entities.Config{OpenAIAPIKey: "", OpenAIModel: "gpt-4o-mini"}
	pkgOpenAI := clients.NewPkgOpenAIClient(cfg)
	require.NotNil(t, pkgOpenAI, "NewPkgOpenAIClient matches main.go DI behavior by returning non-nil client")

	// Include a non-nil *gorm.DB to verify FindSimilarExamples also skips OpenAI embeddings when OpenAIAPIKey is empty.
	svc := NewFormulaService(&gorm.DB{}, repo, pkgOpenAI, nil, newTestLogger(), cfg.OpenAIModel, sm, cfg).(*formulaService)
	svc.providerFactory = &stubFormulaProviderFactory{
		providers: map[string]ai.Provider{
			"openrouter": ai.NewOpenRouterProviderWithConfig(server.URL, server.Client()),
		},
	}

	examples, err := svc.FindSimilarExamples(context.Background(), "Lowercase email", 5)
	require.NoError(t, err)
	assert.Empty(t, examples)

	resp, err := svc.GenerateFormula(context.Background(), &requests.GenerateFormulaRequest{
		WorkspaceID:      wsID,
		Prompt:           "Lowercase {{" + colID + "}}",
		TableInstanceID:  tableID,
		AvailableColumns: map[string]string{"email": colID},
	})
	require.NoError(t, err)
	assert.Equal(t, "Bearer sk-or-di-byok", capturedAuth)
	assert.Equal(t, "LOWER({{"+colID+"}})", resp.Formula)
}

func TestFormulaServiceBYOK_EmptyPkgOpenAIClientAndNoKeysReturnsValidationError(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
		colID   = "33333333-3333-4333-8333-333333333333"
	)
	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		tables: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID},
		},
		columns: map[string][]models.TableColumn{
			tableID: {{ID: colID, TableInstanceID: tableID, ColumnName: "email", DataType: "text"}},
		},
		packages:    map[string]*models.ActionPackage{},
		connections: map[string]*models.WorkspaceApiKey{},
	}
	sm := &formulaBYOKSecretStore{secrets: map[string]interface{}{}}
	cfg := &entities.Config{OpenAIAPIKey: "", OpenRouterAPIKey: "", OpenAIModel: "gpt-4o-mini"}
	pkgOpenAI := clients.NewPkgOpenAIClient(cfg)

	svc := NewFormulaService(nil, repo, pkgOpenAI, nil, newTestLogger(), cfg.OpenAIModel, sm, cfg)

	_, err := svc.GenerateFormula(context.Background(), &requests.GenerateFormulaRequest{
		WorkspaceID:      wsID,
		Prompt:           "Lowercase {{" + colID + "}}",
		TableInstanceID:  tableID,
		AvailableColumns: map[string]string{"email": colID},
	})
	require.Error(t, err)

	var domainErr *backendErrors.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backendErrors.CodeValidationFailed, domainErr.Code)
	assert.Contains(t, domainErr.Message, "No AI provider key configured")
}

func TestResolveFormulaLLMTarget_VendorPrefixedModelNeverGoesToOpenAI(t *testing.T) {
	// Only a system OpenAI key exists (no OpenRouter, no BYOK).
	cfg := &entities.Config{TexauOrganizationID: "org", TexauWorkspaceID: "sysws"}
	sm := &formulaBYOKSecretStore{secrets: map[string]interface{}{"org:sysws/openai": "sk-sys-openai"}}
	svc := NewFormulaService(nil, &formulaBYOKRepoStub{nopRepo: &nopRepo{}}, nil, nil, newTestLogger(), "gpt-4o-mini", sm, cfg).(*formulaService)

	_, err := svc.resolveFormulaLLMTarget(context.Background(), "ws", "anthropic/claude-3.5-sonnet")
	require.Error(t, err)

	target, err := svc.resolveFormulaLLMTarget(context.Background(), "ws", "openai/gpt-4o")
	require.NoError(t, err)
	assert.Equal(t, "openai", target.providerName)
	assert.Equal(t, "gpt-4o", target.modelKey)
}

// Formula calls on a workspace's own key are never counted against the system-key cap.
func TestResolveFormulaLLMTarget_BYOKNotCountedSystemIs(t *testing.T) {
	t.Setenv("AI_SYSTEM_KEY_DAILY_LIMIT", "1")
	const wsID, pkgID, orgID = "ws-byok", "pkg-or", "org-1"
	secretRef := wsID + "/" + pkgID
	repo := &formulaBYOKRepoStub{
		nopRepo:  &nopRepo{},
		packages: map[string]*models.ActionPackage{"openrouter": {ID: pkgID, PackageKey: "openrouter"}},
		connections: map[string]*models.WorkspaceApiKey{
			wsID + ":" + pkgID: {ID: "c", OrganizationID: orgID, PackageID: pkgID, WorkspaceID: &[]string{wsID}[0],
				ExternalSecretReference: &secretRef, IsActive: true, VerificationStatus: models.VerificationStatusVerified},
		},
	}
	sm := &formulaBYOKSecretStore{secrets: map[string]interface{}{orgID + ":" + secretRef: map[string]interface{}{"api_key": "sk-or-ws"}}}
	cfg := &entities.Config{OpenRouterAPIKey: "sk-or-env", OpenAIModel: "gpt-4o-mini"}
	svc := NewFormulaService(nil, repo, nil, nil, newTestLogger(), cfg.OpenAIModel, sm, cfg).(*formulaService)
	svc.SetRedis(newInMemRedis())

	for i := 0; i < 3; i++ {
		_, err := svc.resolveFormulaLLMTarget(context.Background(), wsID, "openai/gpt-4o")
		require.NoError(t, err, "BYOK call %d must not be counted", i)
	}
	_, err := svc.resolveFormulaLLMTarget(context.Background(), "ws-system", "openai/gpt-4o")
	require.NoError(t, err)
	_, err = svc.resolveFormulaLLMTarget(context.Background(), "ws-system", "openai/gpt-4o")
	var de *backendErrors.DomainError
	require.ErrorAs(t, err, &de)
	assert.Equal(t, http.StatusTooManyRequests, de.StatusCode)
}

func TestLocalGenerator(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer local-test", r.Header.Get("Authorization"))
		var body map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "local/model", body["model"])
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"1+1"}}]}`)
	}))
	defer server.Close()
	cfg := &entities.Config{LocalAIBaseURL: server.URL + "/v1", LocalAIModel: "local/model", LocalAIKey: "local-test", OpenAIAPIKey: "unused-cloud-key"}
	target, system, err := pickLLMTarget(context.Background(), cfg, nil, nil, true, "ws", "gpt-4o-mini")
	require.NoError(t, err)
	require.False(t, system, "the operator's own model must not count against the platform daily cap")
	s := &formulaService{}
	got, _, err := s.callFormulaLLM(context.Background(), target, "system", "prompt", 0)
	require.NoError(t, err)
	require.Equal(t, "1+1", got)
}
