package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

func getPackagesBody(t *testing.T, public bool) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}
	cfg := &entities.Config{}

	repo := &mocks.RepositoryManager{}
	repo.On("GetPackages", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return([]models.ActionPackage{{
		ID:          "p1",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
		AuthConfig:  json.RawMessage(`{"type":"oauth2","clientSecret":"s3cret","client_secret":"s3cret","fields":[{"name":"apiKey"}]}`),
		TestConfig:  json.RawMessage(`{"actionKey":"hubspot-test"}`),
	}}, 1, nil)

	svc := services.NewService(cfg, repo, logger, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := NewHandler(repo, svc, nil, nil, nil, logger, cfg, nil, nil, nil, nil)

	engine := gin.New()
	if public {
		engine.GET("/packages", h.GetPublicPackages)
	} else {
		engine.GET("/packages", h.GetPackages)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/packages?page=1&limit=10", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	return rec.Body.String()
}

func TestGetPackages_NonAdminRedactsSecrets(t *testing.T) {
	body := getPackagesBody(t, true)
	require.NotContains(t, body, "s3cret")
	require.NotContains(t, body, "clientSecret")
	require.NotContains(t, body, "testConfig")

	var payload struct {
		Data []struct {
			AuthConfig map[string]any `json:"authConfig"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &payload))
	require.Equal(t, "oauth2", payload.Data[0].AuthConfig["type"])
	require.NotNil(t, payload.Data[0].AuthConfig["fields"])
}

func TestGetPackages_AdminKeepsFullConfig(t *testing.T) {
	body := getPackagesBody(t, false)
	require.Contains(t, body, "clientSecret")
	require.Contains(t, body, "testConfig")
}
