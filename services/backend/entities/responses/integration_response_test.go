package responses

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestToIntegrationProviderResponse_StripsSecrets(t *testing.T) {
	pkg := &models.ActionPackage{
		ID:         "p1",
		PackageKey: "x",
		AuthConfig: json.RawMessage(`{"type":"oauth2","fields":[{"key":"api_key"}],"clientId":"x","clientSecret":"s","client_secret":"s","defaultRedirectUri":"u","tokenUrl":"t"}`),
	}
	out, err := json.Marshal(ToIntegrationProviderResponse(pkg, nil))
	require.NoError(t, err)

	var got struct {
		AuthConfig json.RawMessage `json:"authConfig"`
	}
	require.NoError(t, json.Unmarshal(out, &got))
	assert.JSONEq(t, `{"type":"oauth2","fields":[{"key":"api_key"}]}`, string(got.AuthConfig))
}

func TestQA32PublicProviderFields(t *testing.T) {
	for _, authType := range []string{"oauth2", "api_key", "bearer_token", "composio"} {
		t.Run(authType, func(t *testing.T) {
			pkg := &models.ActionPackage{
				ID: "provider-1", PackageKey: "provider", DisplayName: "Example Provider", IsActive: true,
				AuthConfig: json.RawMessage(`{"type":"` + authType + `","clientSecret":"TEST_PRIVATE_TOP_LEVEL",
					"fields":[{"name":"token","type":"password","required":false,"label":"API token",
					"description":"Enter a token","placeholder":"Token","value":"TEST_PRIVATE_VALUE",
					"default":"TEST_PRIVATE_DEFAULT","internal":{"token":"TEST_PRIVATE_NESTED"}}]}`),
			}
			response := ToIntegrationProviderResponse(pkg, &models.WorkspaceApiKey{ID: "connection-1"})
			body, err := json.Marshal(response)
			require.NoError(t, err)
			assert.NotContains(t, string(body), "TEST_PRIVATE_")
			assert.Contains(t, string(body), `"connectionId":"connection-1"`)
			assert.JSONEq(t, `{"type":"`+authType+`","fields":[{"name":"token","type":"password","required":false,
				"label":"API token","description":"Enter a token","placeholder":"Token"}]}`, string(response.AuthConfig))
		})
	}
}

func TestToIntegrationProviderResponse_NoAuthConfig(t *testing.T) {
	for _, raw := range []json.RawMessage{nil, json.RawMessage(`not json`)} {
		out, err := json.Marshal(ToIntegrationProviderResponse(&models.ActionPackage{AuthConfig: raw}, nil))
		require.NoError(t, err)
		assert.NotContains(t, string(out), "authConfig")
	}
}

func TestToIntegrationConnectionResponse_IconURL(t *testing.T) {
	icon := "https://cdn.example.com/x.png"
	got := ToIntegrationConnectionResponse(&models.WorkspaceApiKey{Package: &models.ActionPackage{IconURL: &icon}})
	assert.Equal(t, icon, got.IconURL)

	got = ToIntegrationConnectionResponse(&models.WorkspaceApiKey{Package: &models.ActionPackage{}})
	assert.Empty(t, got.IconURL)
}
