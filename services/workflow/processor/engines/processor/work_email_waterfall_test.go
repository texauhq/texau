package processor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// Fixtures mirror db/migrations/0058_work_email_waterfall.sql (AI Ark, first) and
// db/seeds/0005_action_registry.sql + 0041_richapi_action_fixes.sql (RichAPI, second).
const (
	weAIArkActionID   = "019e0056-0000-7000-8000-000000000002"
	weRichAPIActionID = "019dde20-d7b3-70f5-b9d0-67e9d065a885"

	weAIArkConfig  = `{"url": "https://api.ai-ark.com/api/developer-portal/v1/people/export/single", "body": {"url": "{{linkedin_url}}"}, "method": "POST", "headers": {"Accept": "application/json", "Content-Type": "application/json"}, "retryConfig": {"maxRetries": 3, "retryDelay": 1000, "retryBackoff": "exponential", "maxRetryDelay": 10000, "retryableErrors": ["ECONNRESET", "ETIMEDOUT", "ENOTFOUND"], "backoffMultiplier": 2, "retryOnNetworkError": true, "retryableStatusCodes": [429, 500, 502, 503, 504]}}`
	weAIArkOutputs = `[{"name": "email", "type": "string", "optional": false, "outputPath": "$.email.output[0].address", "displayName": "Email", "valueMustExist": true, "dataSemanticType": "email"}, {"name": "email_status", "type": "string", "optional": true, "outputPath": "$.email.output[0].domainType", "displayName": "Email Status", "dataSemanticType": "text", "transform": [{"function": "IF('CATCH_ALL','catch_all','valid')"}]}]`

	weRichAPIConfig  = `{"url": "https://api.richapi.ai/api/v1/email_finder", "body": {"company_name": "{{company}}", "linkedin_url": "{{linkedin_url}}"}, "method": "POST", "headers": {"accept": "application/json", "Content-Type": "application/json"}, "retryConfig": {"maxRetries": 0, "retryDelay": 0}}`
	weRichAPIOutputs = `[{"name": "email", "type": "string", "optional": false, "outputPath": "$.result.email", "displayName": "Email", "dataSemanticType": "email"}, {"name": "email_status", "type": "string", "optional": false, "outputPath": "$.result.email_status", "displayName": "Email Status", "dataSemanticType": "text"}]`
)

type weResp struct {
	status int
	body   string
}

// runWorkEmailWaterfall runs the two providers in order, as the row executor does for a
// stopOnFirstSuccess template (processor/row_executor.go: stop once a provider returns a value).
// It returns the winning result, the per-host call counts and the credit events.
func runWorkEmailWaterfall(t *testing.T, aiArk, richAPI weResp, aiArkOutputSchema ...string) (win *utils.ExecutionResult, calls map[string]int, redisClient *stubRedisClient, results []*utils.ExecutionResult) {
	t.Helper()
	calls = map[string]int{}
	platformWS, workspace := "platform-ws", "ws-1"
	config := &entities.Config{LogLevel: "error", Features: edition.Defaults(edition.Hosted),
		TexauOrganizationID: "platform-org", TexauWorkspaceID: platformWS}
	dm := mocks.NewMockDataManager(t)
	keyRef := "api-key"
	secrets := &multiSecretStub{secrets: map[string]interface{}{
		"platform-org:api-key": "platform-secret", "org-1:api-key": "workspace-secret",
	}}
	verified := "verified"
	dm.EXPECT().GetActiveRichAPIWorkspaceKey(mock.Anything, workspace).Return(&entities.OrganizationApiKey{
		ID: "workspace-richapi", PackageID: "connect-richapi", VerificationStatus: &verified,
	}, nil).Maybe()
	dm.EXPECT().GetOrganizationApiKeyByID(mock.Anything, "workspace-richapi").Return(&entities.OrganizationApiKey{
		ID: "workspace-richapi", PackageID: "connect-richapi", WorkspaceID: &workspace,
		IsActive: true, OrganizationID: "org-1", ExternalSecretReference: &keyRef,
	}, nil).Maybe()
	dm.EXPECT().GetOrganizationApiKeyByID(mock.Anything, "workspace-aiark").Return(&entities.OrganizationApiKey{
		ID: "workspace-aiark", PackageID: "pkg-" + weAIArkActionID, WorkspaceID: &workspace,
		IsActive: true, OrganizationID: "org-1", ExternalSecretReference: &keyRef,
	}, nil).Maybe()
	resp := map[string]weResp{"api.ai-ark.com": aiArk, "api.richapi.ai": richAPI}
	httpClient := &http.Client{Transport: creditTestTransport(func(r *http.Request) (*http.Response, error) {
		_, _ = io.Copy(io.Discard, r.Body)
		calls[r.URL.Host]++
		require.Equal(t, "platform-secret", r.Header.Get("X-Api-Key"))
		rs, ok := resp[r.URL.Host]
		require.True(t, ok, "unexpected host %s", r.URL.Host)
		return &http.Response{
			StatusCode: rs.status,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(rs.body)),
			Request:    r,
		}, nil
	})}

	cache := mocks.NewMockRedisCacheManager(t)
	for _, a := range []struct{ id, cfg, outs, price, key string }{
		{weAIArkActionID, weAIArkConfig, weAIArkOutputs, "0.77", "ai-ark"},
		{weRichAPIActionID, weRichAPIConfig, weRichAPIOutputs, "1", richAPIPackageKey},
	} {
		cfg := a.cfg
		if a.id == weAIArkActionID && len(aiArkOutputSchema) > 0 {
			a.outs = aiArkOutputSchema[0]
		}
		cache.EXPECT().GetActionRegistry(mock.Anything, a.id).Return(&entities.ActionRegistry{
			ID: a.id, PackageID: "pkg-" + a.id, IsActive: true, ActionConfig: &cfg,
			OutputParameterSchema: a.outs,
			PricingConfig:         `{"credits":{"basic":` + a.price + `,"success_only":true}}`,
		}, nil).Maybe()
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-"+a.id).Return(&entities.ActionPackage{
			ID: "pkg-" + a.id, PackageKey: a.key, IsTexauProvided: true,
			AuthConfig: `{"type":"api_key","fields":[{"name":"X-Api-Key","placement":"header"}]}`,
		}, nil).Maybe()
		key := &entities.OrganizationApiKey{ID: "platform-" + a.key, PackageID: "pkg-" + a.id,
			WorkspaceID: &platformWS, OrganizationID: "platform-org", IsActive: true,
			IsTexauProvider: true, ExternalSecretReference: &keyRef}
		dm.EXPECT().GetOrganizationApiKeyFromDB(mock.Anything, "platform-org", platformWS, key.PackageID).Return(key, nil).Maybe()
		dm.EXPECT().GetOrganizationApiKeyByID(mock.Anything, key.ID).Return(key, nil).Maybe()
	}

	// WaterfallTemplate from 0058: AI Ark first, RichAPI second, both extract "email".
	cost := 1000
	cache.EXPECT().GetWaterfallTemplate(mock.Anything, "work-email-finder").Return(&entities.WaterfallTemplate{
		ID: "work-email-finder", TemplateKey: "work-email-finder", StopOnFirstSuccess: true,
		ActionSequence:     []string{weAIArkActionID, weRichAPIActionID},
		ActionOutputFields: `{"` + weAIArkActionID + `": "email", "` + weRichAPIActionID + `": "email"}`,
		CreditCostEstimate: &cost,
	}, nil).Maybe()

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient = &stubRedisClient{}
	authHelper := utils.NewAuthHelper(logger, httpClient)
	engine := &Engine{
		cacheManager:      cache,
		redisClient:       redisClient,
		logger:            logger,
		httpClient:        httpClient,
		authHelper:        authHelper,
		httpHelper:        utils.NewHTTPHelper(logger, authHelper),
		rateLimiter:       stubRateLimiter{},
		config:            config,
		dataManager:       dm,
		credentialsHelper: engines.NewCredentialsHelper(dm, secrets, logger, config),
	}

	for i, id := range []string{weAIArkActionID, weRichAPIActionID} {
		req := &utils.ExecutionRequest{
			JobID: "job-we", RowId: "row-we", OrganizationID: "org-1", WorkspaceID: "ws-1",
			UserID: "user-1", TableID: "table-1",
			Node: &entities.Node{
				ID:   []string{"prov-aiark", "prov-richapi"}[i],
				Type: "processor",
				ColumnConfig: &entities.ColumnConfig{
					ActionID:            id,
					AccountID:           []string{"workspace-aiark", "workspace-richapi"}[i],
					WaterfallTemplateID: "work-email-finder",
					InputMapping:        entities.FlexibleStringMap{"linkedin_url": "https://example.com/in/jane-doe"},
				},
			},
		}
		res, err := engine.Execute(context.Background(), req)
		require.NoError(t, err)
		results = append(results, res)
		if res.Status == entities.CellStatusCompleted && res.Value != nil {
			return res, calls, redisClient, results
		}
	}
	return nil, calls, redisClient, results
}

func successCredits(r *stubRedisClient) int {
	n := 0
	for _, m := range r.messages {
		if m["event"] == "success" {
			n += m["delta"].(int)
		}
	}
	return n
}

const richAPIHit = `{"is_success":true,"result":{"email":"jane@richapi-hit.com","email_status":"valid"}}`

func assertFellThroughToRichAPI(t *testing.T, win *utils.ExecutionResult, calls map[string]int, r *stubRedisClient) {
	t.Helper()
	require.NotNil(t, win, "the waterfall must produce a value from RichAPI")
	require.Equal(t, 1, calls["api.ai-ark.com"])
	require.Equal(t, 1, calls["api.richapi.ai"])
	require.Equal(t, "jane@richapi-hit.com", win.Value)
}

func TestWorkEmailWaterfall_AIArk404_UsesRichAPI(t *testing.T) {
	win, calls, r, results := runWorkEmailWaterfall(t,
		weResp{404, `{"error":"no email found"}`}, weResp{200, richAPIHit})
	require.Equal(t, entities.CellStatusNotFound, results[0].Status)
	assertFellThroughToRichAPI(t, win, calls, r)
}

func TestWorkEmailWaterfall_AIArkEmptyOutput_UsesRichAPI(t *testing.T) {
	win, calls, r, results := runWorkEmailWaterfall(t,
		weResp{200, `{"email":{"state":"DONE","output":[]}}`}, weResp{200, richAPIHit})
	require.Equal(t, entities.CellStatusNotFound, results[0].Status)
	assertFellThroughToRichAPI(t, win, calls, r)
}

func TestWorkEmailWaterfall_AIArk401_UsesRichAPI(t *testing.T) {
	win, calls, r, results := runWorkEmailWaterfall(t,
		weResp{401, `{"error":"unauthorized"}`}, weResp{200, richAPIHit})
	require.NotEqual(t, entities.CellStatusCompleted, results[0].Status)
	// The row executor treats this as an auth error in a waterfall provider and moves on
	// instead of failing the row (row_executor.go "continuing to next provider").
	errMsg := ""
	if results[0].Error != nil {
		errMsg = results[0].Error.Error()
	}
	require.True(t, utils.IsAuthError(errMsg), "401 must be classified as an auth error, got %q", errMsg)
	assertFellThroughToRichAPI(t, win, calls, r)
}

func TestWorkEmailWaterfall_AIArkCatchAll_StopsAtAIArk(t *testing.T) {
	win, calls, r, _ := runWorkEmailWaterfall(t,
		weResp{200, `{"email":{"state":"DONE","output":[{"address":"jane@aiark-hit.com","domainType":"CATCH_ALL"}]}}`},
		weResp{200, richAPIHit})
	require.NotNil(t, win)
	require.Equal(t, "jane@aiark-hit.com", win.Value)
	require.Equal(t, 1, calls["api.ai-ark.com"])
	require.Equal(t, 0, calls["api.richapi.ai"], "RichAPI must not be called after AI Ark returns an email")
	if engines.CreditStreamEnabled() {
		require.Equal(t, 770, successCredits(r))
	} else {
		require.Empty(t, r.messages)
	}
	// email_status comes from the AI Ark output param's transform in the migration.
	var outs []map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(weAIArkOutputs), &outs))
	eng := &Engine{logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	require.Equal(t, "catch_all", eng.applyParameterTransforms("CATCH_ALL", outs[1]))
	require.Equal(t, "valid", eng.applyParameterTransforms("SERVER", outs[1]))
}

func TestWorkEmailWaterfall_NoResultChargesZero(t *testing.T) {
	win, _, redis, _ := runWorkEmailWaterfall(t,
		weResp{404, `{"error":"no email found"}`}, weResp{404, `{"error":"no email found"}`})
	require.Nil(t, win)
	require.Zero(t, successCredits(redis))
}

func TestWorkEmailWaterfall_InvalidResponseUsesRichAPI(t *testing.T) {
	for _, tc := range []struct {
		name, body, schema string
	}{
		{"non-JSON body", "<html>upstream error</html>", weAIArkOutputs},
		{"malformed schema", `{"email":{"output":[{"address":"jane@example.com"}]}}`, "{"},
		{"invalid email", `{"email":{"output":[{"address":"invalid"}]}}`, weAIArkOutputs},
		{"missing output field", `"jane@example.com"`, "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win, calls, r, results := runWorkEmailWaterfall(t,
				weResp{200, tc.body}, weResp{200, richAPIHit}, tc.schema)
			require.Equal(t, entities.CellStatusNotFound, results[0].Status)
			assertFellThroughToRichAPI(t, win, calls, r)
		})
	}
}

func TestWorkEmailWaterfall_InvalidResponsesDoNotCharge(t *testing.T) {
	win, calls, r, results := runWorkEmailWaterfall(t,
		weResp{200, `{"email":{"output":[]}}`},
		weResp{200, `{"is_success":true,"result":{"email":"invalid"}}`})
	require.Nil(t, win)
	require.Equal(t, 1, calls["api.richapi.ai"])
	require.Equal(t, entities.CellStatusNotFound, results[1].Status)
	require.Zero(t, successCredits(r))
}

func TestWorkEmailWaterfall_CachedMissReleasesFullReservation(t *testing.T) {
	for _, tc := range []struct {
		name, body string
	}{
		{"invalid JSON", "invalid response"},
		{"not found indicator", `{"error":{"status":404}}`},
		{"provider error", `{"ok":false,"error":"provider failed"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const templateID = "work-email-finder"
			cost := 1000
			template := &entities.WaterfallTemplate{
				TemplateKey:        templateID,
				ActionSequence:     []string{weAIArkActionID, weRichAPIActionID},
				CreditCostEstimate: &cost,
			}
			cache := mocks.NewMockRedisCacheManager(t)
			cache.EXPECT().GetWaterfallTemplate(mock.Anything, templateID).Return(template, nil).Once()
			redis := &stubRedisClient{}
			config := &entities.Config{LogLevel: "error", Features: edition.Defaults(edition.Hosted)}
			engine := &Engine{cacheManager: cache, redisClient: redis, config: config, logger: clients.NewLogger(config)}
			req := &utils.ExecutionRequest{
				JobID: "job-we", RowId: "row-we", OrganizationID: "org-1", WorkspaceID: "ws-1",
				Node: &entities.Node{
					ID: "prov-richapi",
					ColumnConfig: &entities.ColumnConfig{
						ActionID: weRichAPIActionID, WaterfallTemplateID: templateID,
					},
				},
			}
			action := &entities.ActionRegistry{PricingConfig: `{"credits":{"basic":1}}`}

			result, err := engine.processAPIResponse(context.Background(), req, []byte(tc.body), true, action, template)

			require.NoError(t, err)
			require.Equal(t, entities.CellStatusNotFound, result.Status)
			require.Equal(t, 0, result.Metadata["credits_consumed"])
		})
	}
}
