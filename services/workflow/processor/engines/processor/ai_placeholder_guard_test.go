package processor

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestFindAIPlaceholder(t *testing.T) {
	cases := []struct {
		name, text, prompt, want string
	}{
		{"your name", "Best,\n[Your Name]", "", "[Your Name]"},
		{"company name", "Hi [Company Name]", "", "[Company Name]"},
		{"first name", "Hi [First Name],", "", "[First Name]"},
		{"lowercase title", "[your title] here", "", "[your title]"},
		{"insert", "[Insert company details]", "", "[Insert"},
		{"markdown link", "see [Company Name](https://x.com)", "", ""},
		{"merge tag is valid", "Hi {{first_name}}", "", ""},
		{"plain brackets", "items [1] and [two]", "", ""},
		{"clean email", "Hi Ana, thanks for your time. Best, Sam", "", ""},
		{"in own prompt", "Hi [Company]", "write [Company] style", ""},
		{"in own prompt but other placeholder remains", "[Your Name] [Company Name]", "keep [Company Name]", "[Your Name]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, findAIPlaceholder(tc.text, tc.prompt))
		})
	}
}

// runAIPlaceholderColumn serves the scripted replies in order and returns the result,
// the number of provider calls, the credits committed and the second call's user prompt.
func runAIPlaceholderColumn(t *testing.T, userPrompt string, replies ...string) (*utils.ExecutionResult, int, int64, string) {
	t.Helper()
	calls := 0
	secondBody := ""
	orig := http.DefaultTransport
	http.DefaultTransport = creditTestTransport(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if calls == 1 {
			secondBody = string(body)
		}
		reply := replies[min(calls, len(replies)-1)]
		calls++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"choices":[{"message":{"role":"assistant","content":%q},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`, reply))),
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = orig })

	cache := mocks.NewMockRedisCacheManager(t)
	cache.EXPECT().GetAIModel(mock.Anything, "m1").Return(&entities.AIModel{
		ID: "m1", Provider: "openrouter", ModelKey: "openai/gpt-4o-mini",
		CreditCostEstimate: 1000, MaxInputCharacter: 1000, MaxOutputTokens: 200, IsActive: true,
	}, nil)
	dm := mocks.NewMockDataManager(t)
	dm.EXPECT().GetVerifiedWorkspaceAPIKeyByPackageKey(mock.Anything, "ws-1", "openrouter").Return(nil, fmt.Errorf("not found"))

	engine := &Engine{
		dataManager: dm, cacheManager: cache, redisClient: &stubRedisClient{},
		secretsManagerClient: &multiSecretStub{secrets: map[string]interface{}{"sys-org:sys-ws/openrouter": "k"}},
		logger:               clients.NewLogger(&entities.Config{LogLevel: "error"}),
		config:               &entities.Config{MockModeStrategy: "off", TexauOrganizationID: "sys-org", TexauWorkspaceID: "sys-ws"},
		mockDataGenerator:    NewMockDataGenerator(),
	}
	var acc int64
	var mu sync.Mutex
	req := &utils.ExecutionRequest{
		JobID: "j", RowId: "r", OrganizationID: "org-1", WorkspaceID: "ws-1", UserID: "u", TableID: "t",
		CreditAccumulator: &acc, CreditsPerAction: map[string]int64{}, CreditsPerActionMu: &mu,
		Node: &entities.Node{ID: "c", ColumnConfig: &entities.ColumnConfig{PromptConfig: &entities.PromptConfig{
			ModelID: "m1", UserPrompt: userPrompt, Temperature: "0.2", MaxOutputTokens: 50, OutputType: "text",
		}}},
	}
	res, err := engine.executeAIColumn(context.Background(), req, "p1")
	require.NoError(t, err)
	return res, calls, acc, secondBody
}

func TestExecuteAIColumn_NoPlaceholderCallsOnce(t *testing.T) {
	res, calls, acc, _ := runAIPlaceholderColumn(t, "Write", "Hi Ana")
	assert.Equal(t, entities.CellStatusCompleted, res.Status)
	assert.Equal(t, 1, calls)
	assert.Equal(t, int64(1000), acc)
}

func TestExecuteAIColumn_PlaceholderThenCleanRetryCompletes(t *testing.T) {
	res, calls, acc, second := runAIPlaceholderColumn(t, "Write", "Best, [Your Name]", "Best, Sam")
	assert.Equal(t, entities.CellStatusCompleted, res.Status)
	assert.Equal(t, "Best, Sam", res.Value)
	assert.Equal(t, 2, calls)
	assert.Equal(t, int64(1000), acc, "one flat charge for the cell")
	assert.Contains(t, second, "Do not use placeholders or square brackets")
	assert.Equal(t, 14, res.Metadata["tokens_used"], "tokens of both calls")
}

func TestExecuteAIColumn_PlaceholderTwiceFails(t *testing.T) {
	res, calls, acc, _ := runAIPlaceholderColumn(t, "Write", "Best, [Your Name]", "Best, [Your Name]")
	assert.Equal(t, entities.CellStatusFailed, res.Status)
	require.Error(t, res.Error)
	assert.Equal(t, aiPlaceholderFailMsg, res.Error.Error())
	assert.Equal(t, 2, calls)
	assert.Equal(t, int64(0), acc, "fail releases the reservation")
	assert.Equal(t, "ai_provider", res.Metadata["source"])
}

func TestExecuteAIColumn_PlaceholderInOwnPromptIsAllowed(t *testing.T) {
	res, calls, _, _ := runAIPlaceholderColumn(t, "Reply with [Company Name] literally", "[Company Name]")
	assert.Equal(t, entities.CellStatusCompleted, res.Status)
	assert.Equal(t, 1, calls)
}
