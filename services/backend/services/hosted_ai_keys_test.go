package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const hostedAIWorkspace = "ws-own-key"

// ownAIKeys is a workspace with its own verified OpenAI and OpenRouter keys.
func ownAIKeys() (*formulaBYOKRepoStub, *formulaBYOKSecretStore) {
	repo := &formulaBYOKRepoStub{
		nopRepo:     &nopRepo{},
		packages:    map[string]*models.ActionPackage{},
		connections: map[string]*models.WorkspaceApiKey{},
		aiModels:    map[string]*models.AIModel{"model-or": {ModelKey: "openai/gpt-4o-mini", Provider: "openrouter", IsActive: true}},
	}
	sm := &formulaBYOKSecretStore{secrets: map[string]interface{}{}}
	for _, provider := range []string{"openai", "openrouter"} {
		ref := hostedAIWorkspace + "/pkg-" + provider
		repo.packages[provider] = &models.ActionPackage{ID: "pkg-" + provider, PackageKey: provider}
		repo.connections[hostedAIWorkspace+":pkg-"+provider] = &models.WorkspaceApiKey{
			ID: provider, OrganizationID: "org-1", PackageID: "pkg-" + provider,
			ExternalSecretReference: &ref, IsActive: true, VerificationStatus: models.VerificationStatusVerified,
		}
		sm.secrets["org-1:"+ref] = "own-" + provider
	}
	return repo, sm
}

func TestPickLLMTarget_HostedUsesOnlyTexauKey(t *testing.T) {
	platform := entities.Config{TexauOrganizationID: "org-texau", TexauWorkspaceID: "ws-texau"}
	withEnv := platform
	withEnv.OpenRouterAPIKey = "texau-env"

	for _, tc := range []struct {
		name   string
		cfg    entities.Config
		model  string
		hosted string // the key on hosted
		oss    string // the key on self-host
	}{
		{"bare model, env key", withEnv, "gpt-4o-mini", "texau-env", "own-openai"},
		{"prefixed model, env key", withEnv, "openai/gpt-4o", "texau-env", "own-openrouter"},
		{"bare model, stored key", platform, "gpt-4o-mini", "texau-stored", "own-openai"},
		{"other vendor, stored key", platform, "anthropic/claude-3.5-sonnet", "texau-stored", "own-openrouter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, sm := ownAIKeys()
			sm.secrets["org-texau:ws-texau/openrouter"] = "texau-stored"

			tc.cfg.Features = edition.Defaults(edition.Hosted)
			target, system, err := pickLLMTarget(context.Background(), &tc.cfg, repo, sm, false, hostedAIWorkspace, tc.model)
			require.NoError(t, err)
			assert.Equal(t, tc.hosted, target.apiKey)
			assert.True(t, system, "a call on TexAu's key counts against the daily limit")

			tc.cfg.Features = edition.Defaults(edition.OSS)
			target, system, err = pickLLMTarget(context.Background(), &tc.cfg, repo, sm, false, hostedAIWorkspace, tc.model)
			require.NoError(t, err)
			assert.Equal(t, tc.oss, target.apiKey)
			assert.False(t, system)
		})
	}
}

// Prompt generation with a chosen model resolves its key through resolveAIProviderAPIKey.
func TestGeneratePrompt_HostedUsesOnlyTexauKey(t *testing.T) {
	for _, modelID := range []string{"", "model-or"} {
		for ed, want := range map[edition.Edition]string{edition.Hosted: "texau-env", edition.OSS: "own-openrouter"} {
			t.Run(string(ed)+"/"+modelID, func(t *testing.T) {
				repo, sm := ownAIKeys()
				delete(repo.packages, "openai")
				provider := &capturePromptProvider{name: "openrouter"}
				svc := newGeneratePromptSvc(&entities.Config{OpenRouterAPIKey: "texau-env", Features: edition.Defaults(ed)}, repo, sm, provider)
				req := generatePromptReq()
				req.ModelID = modelID
				_, err := svc.GeneratePromptFromDescription(context.Background(), hostedAIWorkspace, req)
				require.NoError(t, err)
				assert.Equal(t, want, provider.got.APIKey)
			})
		}
	}
}

// When TexAu has no key, or the daily limit is reached, a hosted customer cannot fix it with a key
// of their own. The message must not ask for one.
func TestHostedAIErrorsDoNotAskForAKey(t *testing.T) {
	t.Setenv("AI_SYSTEM_KEY_DAILY_LIMIT", "1")
	ctx := context.Background()
	requireNoKeyAdvice := func(t *testing.T, err error, status int) {
		t.Helper()
		var de *backendErrors.DomainError
		require.ErrorAs(t, err, &de)
		assert.Equal(t, status, de.StatusCode)
		assert.NotContains(t, de.Message, " key ")
		assert.NotContains(t, de.Message, "Integrations")
	}

	repo, sm := ownAIKeys()
	cfg := &entities.Config{Features: edition.Defaults(edition.Hosted)}
	for _, model := range []string{"gpt-4o-mini", "anthropic/claude-3.5-sonnet"} {
		_, _, err := pickLLMTarget(ctx, cfg, repo, sm, false, hostedAIWorkspace, model)
		requireNoKeyAdvice(t, err, http.StatusServiceUnavailable)
	}
	svc := newGeneratePromptSvc(cfg, repo, sm)
	for _, modelID := range []string{"", "model-or"} {
		req := generatePromptReq()
		req.ModelID = modelID
		_, err := svc.GeneratePromptFromDescription(ctx, hostedAIWorkspace, req)
		requireNoKeyAdvice(t, err, http.StatusServiceUnavailable)
	}

}

// OpenRouter refuses TexAu's key: the customer has no key to check.
func TestOpenRouterErrors_HostedDoNotMentionAKey(t *testing.T) {
	for status, oss := range map[int]string{
		http.StatusUnauthorized: "There's a configuration issue with the OpenRouter service. Please check your OpenRouter API key or try a different model",
		http.StatusForbidden:    "The OpenRouter model is not accessible at the moment. Please try a different model or check your API key",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		defer srv.Close()
		for ed, want := range map[edition.Edition]string{
			edition.OSS:    oss,
			edition.Hosted: strings.NewReplacer("check your OpenRouter API key", "contact support", "check your API key", "contact support").Replace(oss),
		} {
			cfg := &entities.Config{Features: edition.Defaults(ed), AppEnv: "development", QAMockProviderURL: srv.URL}
			provider, err := newCatalogAIProviderFactory(cfg, time.Second).GetProvider("openrouter")
			require.NoError(t, err)
			_, err = provider.Call(context.Background(), &ai.ProviderRequest{ModelKey: "openai/gpt-4o-mini", APIKey: "k"})
			assert.EqualError(t, err, want, ed)
		}
	}
}

// noSavedKeyRepo: the workspace has no verified RichAPI connection.
type noSavedKeyRepo struct{ savedKeyRepo }

func (*noSavedKeyRepo) GetVerifiedRichAPIWorkspaceKeyID(context.Context, string) (string, error) {
	return "", nil
}

func TestSavedRichAPIKeyTest_HostedDoesNotAskForAKey(t *testing.T) {
	for ed, want := range map[edition.Edition]string{
		edition.Hosted: "RichAPI runs on TexAu credits. You do not need a key.",
		edition.OSS:    "Reconnect your RichAPI key in Integrations.",
	} {
		s := &service{repo: &noSavedKeyRepo{}, config: &entities.Config{Features: edition.Defaults(ed)}, logger: newTestLogger()}
		res, err := s.TestSavedKey(context.Background(), "member", "ws-1", richAPIConnectPackageKey)
		require.NoError(t, err)
		assert.False(t, res.Ok)
		assert.Equal(t, want, res.Message)
	}
}
