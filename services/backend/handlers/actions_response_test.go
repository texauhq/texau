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

func TestGetActionByID_IncludesOutputsMultipleResults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}
	cfg := &entities.Config{}

	for _, wantMulti := range []bool{true, false} {
		actionID := "11111111-1111-4111-8111-111111111111"
		if !wantMulti {
			actionID = "22222222-2222-4222-8222-222222222222"
		}

		repo := &mocks.RepositoryManager{}
		repo.On("GetActionByID", mock.Anything, actionID).Return(&models.ActionRegistry{
			ID:                     actionID,
			ActionKey:              "zoho-get-campaigns",
			ActionName:             "zoho-get-campaigns",
			DisplayName:            "Get Campaigns (Zoho CRM)",
			OutputsMultipleResults: wantMulti,
			IsPublic:               false,
			IsActive:               true,
		}, nil).Once()

		svc := services.NewService(cfg, repo, logger, nil,
			nil, nil, nil, nil, nil, nil, nil, nil, nil)
		h := NewHandler(repo, svc, nil, nil, nil, logger, cfg, nil, nil, nil, nil)

		engine := gin.New()
		engine.GET("/api/v1/actions/:id", h.GetActionByID)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/actions/"+actionID, nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)

		var payload struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
		val, exists := payload.Data["outputsMultipleResults"]
		require.True(t, exists, "GET /api/v1/actions/:id must include outputsMultipleResults key")
		require.Equal(t, wantMulti, val)
		repo.AssertExpectations(t)
	}
}
