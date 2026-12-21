package datasource

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const aiArkPeopleSearchInputSchema = `[
  {"name":"title","type":"string","optional":false,"splitOnComma":true,"displayName":"Job Title","description":"Job titles to search for (comma-separated for multiple).","dataSemanticType":"jobTitle"},
  {"name":"location","type":"string","optional":true,"splitOnComma":true,"displayName":"Location","description":"Locations (comma-separated, e.g. United States, Germany).","dataSemanticType":"text"},
  {"name":"seniority","type":"string","optional":true,"splitOnComma":true,"displayName":"Seniority","description":"Seniority levels (comma-separated, e.g. c_suite, vp, director).","dataSemanticType":"text"},
  {"name":"company_name","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Name","description":"Company names (comma-separated).","dataSemanticType":"companyName"},
  {"name":"company_domain","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Domain","description":"Company domains (comma-separated, e.g. stripe.com, openai.com).","dataSemanticType":"text"},
  {"name":"industry","type":"string","optional":true,"splitOnComma":true,"displayName":"Industry","description":"Company industries (comma-separated).","dataSemanticType":"text"},
  {"name":"keywords","type":"string","optional":true,"splitOnComma":true,"displayName":"Keywords","description":"Company keywords (comma-separated).","dataSemanticType":"text"},
  {"name":"limit","type":"number","optional":false,"defaultValue":25,"displayName":"Max Results","description":"Maximum number of leads to retrieve.","dataSemanticType":"number"}
]`

const aiArkPeopleSearchActionConfigJSON = `{
  "url": "https://api.ai-ark.com/api/developer-portal/v1/people",
  "method": "POST",
  "headers": {
    "Accept": "application/json",
    "Content-Type": "application/json"
  },
  "pagination": {
    "type": "page",
    "page_size": 25,
    "max_count": 1000,
    "zero_based_index": true
  },
  "body": {
    "contact": {
      "experience": {
        "current": {
          "title": {
            "any": {
              "include": {
                "mode": "SMART",
                "content": ["{{title}}"]
              }
            }
          }
        }
      },
      "location": {
        "any": {
          "include": ["{{location}}"]
        }
      },
      "seniority": {
        "any": {
          "include": ["{{seniority}}"]
        }
      }
    },
    "account": {
      "name": {
        "any": {
          "include": {
            "mode": "SMART",
            "content": ["{{company_name}}"]
          }
        }
      },
      "domain": {
        "any": {
          "include": ["{{company_domain}}"]
        }
      },
      "industries": {
        "any": {
          "include": {
            "mode": "SMART",
            "content": ["{{industry}}"]
          }
        }
      },
      "keyword": {
        "any": {
          "include": {
            "sources": [
              {"mode": "SMART", "source": "DESCRIPTION"},
              {"mode": "SMART", "source": "SEO"},
              {"mode": "SMART", "source": "INDUSTRY"}
            ],
            "content": ["{{keywords}}"]
          }
        }
      }
    },
    "page": "{{page}}",
    "size": "{{limit}}"
  }
}`

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func aiArkTestActionConfigMap(t *testing.T) map[string]interface{} {
	t.Helper()
	var cfg map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(aiArkPeopleSearchActionConfigJSON), &cfg))
	return cfg
}

func aiArkTestAuthConfigMap() map[string]interface{} {
	return map[string]interface{}{
		"type": "api_key",
		"fields": []interface{}{
			map[string]interface{}{
				"name":      "X-TOKEN",
				"type":      "password",
				"placement": "header",
				"required":  true,
			},
		},
	}
}

func TestAIArk_BuildHTTPRequest_PrunesEmptyFiltersAndUsesZeroBasedPagination(t *testing.T) {
	engine := newTestEngine()

	pagCfgStr := aiArkPeopleSearchActionConfigJSON
	pagCfg, err := entities.ParsePaginationConfig(&pagCfgStr)
	require.NoError(t, err)
	require.NotNil(t, pagCfg)
	require.True(t, pagCfg.ZeroBasedIndex)

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "datasource-col-ai-ark",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "019df74c-bcc3-71f0-af88-76b0b0d96ddb",
				InputMapping: entities.FlexibleStringMap{
					"title": "CTO",
					"limit": "25",
				},
			},
		},
		PaginationConfig: pagCfg,
	}

	actionRegistry := &entities.ActionRegistry{
		ID:                   "019df74c-bcc3-71f0-af88-76b0b0d96ddb",
		ActionConfig:         &pagCfgStr,
		InputParameterSchema: aiArkPeopleSearchInputSchema,
	}

	httpReq, err := engine.buildHTTPRequest(
		context.Background(),
		req,
		aiArkTestActionConfigMap(t),
		aiArkTestAuthConfigMap(),
		map[string]interface{}{"X-TOKEN": "test-ark-key"},
		&entities.ActionPackage{ID: "019e0001-0000-7000-8000-000000000001", PackageKey: "ai-ark"},
		actionRegistry,
		0,
		"",
		25,
	)
	require.NoError(t, err)
	require.Equal(t, http.MethodPost, httpReq.Method)
	require.Equal(t, "https://api.ai-ark.com/api/developer-portal/v1/people", httpReq.URL.String())
	require.Equal(t, "test-ark-key", httpReq.Header.Get("X-TOKEN"))

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)

	wantJSON := `{"contact":{"experience":{"current":{"title":{"any":{"include":{"mode":"SMART","content":["CTO"]}}}}}},"page":0,"size":25}`
	require.JSONEq(t, wantJSON, string(bodyBytes))
}

func TestAIArk_BuildHTTPRequest_CommaSeparatedInputsExpandToArrays(t *testing.T) {
	engine := newTestEngine()

	pagCfgStr := aiArkPeopleSearchActionConfigJSON
	pagCfg, err := entities.ParsePaginationConfig(&pagCfgStr)
	require.NoError(t, err)

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "datasource-col-ai-ark",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "019df74c-bcc3-71f0-af88-76b0b0d96ddb",
				InputMapping: entities.FlexibleStringMap{
					"title":          "CTO, VP Engineering",
					"location":       "United States, Germany",
					"seniority":      "c_suite, vp",
					"company_name":   "Stripe, Linear",
					"company_domain": "stripe.com, linear.app",
					"industry":       "software development, financial services",
					"keywords":       "saas, devtools",
					"limit":          "50",
				},
			},
		},
		PaginationConfig: pagCfg,
	}

	actionRegistry := &entities.ActionRegistry{
		ID:                   "019df74c-bcc3-71f0-af88-76b0b0d96ddb",
		ActionConfig:         &pagCfgStr,
		InputParameterSchema: aiArkPeopleSearchInputSchema,
	}

	httpReq, err := engine.buildHTTPRequest(
		context.Background(),
		req,
		aiArkTestActionConfigMap(t),
		aiArkTestAuthConfigMap(),
		map[string]interface{}{"X-TOKEN": "test-ark-key"},
		&entities.ActionPackage{ID: "019e0001-0000-7000-8000-000000000001", PackageKey: "ai-ark"},
		actionRegistry,
		25,
		"25",
		25,
	)
	require.NoError(t, err)

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)

	wantJSON := `{
	  "contact": {
	    "experience": {
	      "current": {
	        "title": {"any": {"include": {"mode": "SMART", "content": ["CTO", "VP Engineering"]}}}
	      }
	    },
	    "location": {"any": {"include": ["United States", "Germany"]}},
	    "seniority": {"any": {"include": ["c_suite", "vp"]}}
	  },
	  "account": {
	    "name": {"any": {"include": {"mode": "SMART", "content": ["Stripe", "Linear"]}}},
	    "domain": {"any": {"include": ["stripe.com", "linear.app"]}},
	    "industries": {"any": {"include": {"mode": "SMART", "content": ["software development", "financial services"]}}},
	    "keyword": {
	      "any": {
	        "include": {
	          "sources": [
	            {"mode": "SMART", "source": "DESCRIPTION"},
	            {"mode": "SMART", "source": "SEO"},
	            {"mode": "SMART", "source": "INDUSTRY"}
	          ],
	          "content": ["saas", "devtools"]
	        }
	      }
	    }
	  },
	  "page": 1,
	  "size": 25
	}`
	require.JSONEq(t, wantJSON, string(bodyBytes))
}

func TestQA26AIArkExecuteDistinguishesMissingResultsAndProviderFailure(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	cache := mocks.NewMockRedisCacheManager(t)

	actionID := "019df74c-bcc3-71f0-af88-76b0b0d96ddb"
	packageID := "019e0001-0000-7000-8000-000000000001"
	actionConfig := aiArkTestActionConfigMap(t)
	actionConfig["retryConfig"] = map[string]int{"retryDelay": 0}
	actionCfgBytes, err := json.Marshal(actionConfig)
	require.NoError(t, err)
	actionCfg := string(actionCfgBytes)
	authCfgBytes, err := json.Marshal(aiArkTestAuthConfigMap())
	require.NoError(t, err)

	cache.EXPECT().GetActionRegistry(mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID:                   actionID,
		ActionKey:            "texau-lead-search",
		PackageID:            packageID,
		IsActive:             true,
		ActionConfig:         &actionCfg,
		InputParameterSchema: aiArkPeopleSearchInputSchema,
		PricingConfig:        `{"credits":{"basic":0,"success_only":false}}`,
	}, nil)
	cache.EXPECT().GetActionPackage(mock.Anything, packageID).Return(&entities.ActionPackage{
		ID:         packageID,
		PackageKey: "ai-ark",
		AuthConfig: string(authCfgBytes),
	}, nil)

	wsID, secretRef := "ws-1", "mock-ai-ark-reference"
	dm := &dsReplayDataManager{apiKeys: map[string]*entities.OrganizationApiKey{
		"ai-ark-account": {
			ID: "ai-ark-account", WorkspaceID: &wsID, IsActive: true, PackageID: packageID,
			OrganizationID: "org-1", ExternalSecretReference: &secretRef,
		},
	}}
	sm := &dsReplaySecretsManager{secrets: map[string]string{secretRef: `{"api_key":"mock-ai-ark-key"}`}}

	for _, tc := range []struct {
		name       string
		httpStatus int
		cellStatus string
		calls      int
	}{
		{name: "no matches", httpStatus: http.StatusNotFound, cellStatus: entities.CellStatusNotFound, calls: 1},
		{name: "upstream failure", httpStatus: http.StatusBadGateway, cellStatus: entities.CellStatusFailed, calls: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			httpClient := &http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					calls++
					require.Equal(t, "mock-ai-ark-key", req.Header.Get("X-TOKEN"))
					return &http.Response{
						StatusCode: tc.httpStatus,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader(`{"message":"No data found"}`)),
						Request:    req,
					}, nil
				}),
			}

			engine := NewEngine(dm, cache, nil, sm, logger, nil)
			engine.httpClient = httpClient

			pagCfg, err := entities.ParsePaginationConfig(&actionCfg)
			require.NoError(t, err)

			res, err := engine.Execute(context.Background(), &utils.ExecutionRequest{
				JobID:               "job-ai-ark",
				TableID:             "table-1",
				WorkspaceID:         wsID,
				IsColumnLevel:       true,
				PageSize:            25,
				PaginationConfig:    pagCfg,
				SkipCreditDeduction: true,
				Node: &entities.Node{
					ID: "col-1",
					ColumnConfig: &entities.ColumnConfig{
						ActionID:  actionID,
						AccountID: "ai-ark-account",
						InputMapping: entities.FlexibleStringMap{
							"title": "UnicornAstronautCEO",
							"limit": "25",
						},
					},
				},
			})
			require.NoError(t, err)
			require.Equal(t, tc.calls, calls)
			require.Equal(t, tc.cellStatus, res.Status)
			if tc.httpStatus == http.StatusBadGateway {
				require.Error(t, res.Error)
			}
		})
	}
}

func TestBuildHTTPRequest_CommaNotSplitWithoutSplitOnComma(t *testing.T) {
	engine := newTestEngine()
	cfg := `{"url":"https://example.com/search","method":"POST","body":{"searchStringsArray":["{{query}}"]}}`
	var cfgMap map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(cfg), &cfgMap))
	req := &utils.ExecutionRequest{Node: &entities.Node{ID: "c", ColumnConfig: &entities.ColumnConfig{
		ActionID:     "a",
		InputMapping: entities.FlexibleStringMap{"query": "restaurants in Austin, TX"},
	}}}
	reg := &entities.ActionRegistry{ID: "a", InputParameterSchema: `[{"name":"query","type":"string","optional":false}]`}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, cfgMap, map[string]interface{}{}, map[string]interface{}{}, nil, reg, 0, "", 25)
	require.NoError(t, err)
	b, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"searchStringsArray":["restaurants in Austin, TX"]}`, string(b))
}
