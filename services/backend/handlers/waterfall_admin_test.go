package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

func newWaterfallAdminTestEngine(t *testing.T, repo *mocks.RepositoryManager) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}
	cfg := &entities.Config{}

	svc := services.NewService(cfg, repo, logger, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := NewHandler(repo, svc, nil, nil, nil, logger, cfg, nil, nil, nil, nil)

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("user_id", "11111111-1111-4111-8111-111111111111")
		c.Next()
	})
	engine.POST("/api/v1/admin/waterfall-templates", h.CreateWaterfallTemplateAdmin)
	engine.PATCH("/api/v1/admin/waterfall-templates/:id", h.UpdateWaterfallTemplateAdmin)
	return engine
}

func TestWaterfallAdmin_CreateAndUpdate(t *testing.T) {
	act1ID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1"
	act2ID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2"
	tplID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1"

	act1 := models.ActionRegistry{
		ID:                    act1ID,
		ActionKey:             "hunter-find-email",
		DisplayName:           "Hunter Find Email",
		OutputParameterSchema: models.JSONBRaw(`[{"name":"email","type":"string"}]`),
	}
	act2 := models.ActionRegistry{
		ID:                    act2ID,
		ActionKey:             "apollo-find-email",
		DisplayName:           "Apollo Find Email",
		OutputParameterSchema: models.JSONBRaw(`[{"name":"work_email","type":"string"}]`),
	}

	t.Run("creates valid waterfall template and persists it", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetWaterfallTemplateByKey", mock.Anything, "find-work-email").Return(nil, nil).Once()
		repo.On("GetActionsByIDs", mock.Anything, mock.Anything).Return([]models.ActionRegistry{act1, act2}, nil).Maybe()
		repo.On("GetActionsByKeys", mock.Anything, mock.Anything).Return([]models.ActionRegistry{act1, act2}, nil).Maybe()

		var persisted *models.WaterfallTemplate
		repo.On("CreateWaterfallTemplate", mock.Anything, mock.AnythingOfType("*models.WaterfallTemplate")).
			Run(func(args mock.Arguments) {
				tpl := args.Get(1).(*models.WaterfallTemplate)
				if tpl.ID == "" {
					tpl.ID = uuid.Must(uuid.NewV7()).String()
				}
				persisted = tpl
			}).Return(nil).Once()

		engine := newWaterfallAdminTestEngine(t, repo)
		payload := map[string]any{
			"templateKey":      "find-work-email",
			"templateName":     "Find Work Email",
			"description":      "Waterfall to find work emails",
			"isSystemTemplate": true,
			"isPublic":         true,
			"actionSequence":   []string{"hunter-find-email", "apollo-find-email"},
			"actionOutputFields": map[string]any{
				"hunter-find-email": "email",
				"apollo-find-email": "work_email",
			},
			"runSettings": map[string]any{
				"run_condition": "{{work_email}} IS NULL",
			},
		}
		raw, err := json.Marshal(payload)
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/waterfall-templates", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var resp responses.WaterfallTemplateAdminResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.Success)
		require.NotNil(t, resp.Data)
		assert.Equal(t, "find-work-email", resp.Data.TemplateKey)
		require.NotNil(t, persisted)
		assert.Equal(t, models.StringArray{act1ID, act2ID}, persisted.ActionSequence)
		repo.AssertExpectations(t)
	})

	t.Run("rejects invalid actionSequence without persisting", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetActionsByIDs", mock.Anything, mock.Anything).Return([]models.ActionRegistry{}, nil).Maybe()
		repo.On("GetActionsByKeys", mock.Anything, mock.Anything).Return([]models.ActionRegistry{}, nil).Maybe()

		engine := newWaterfallAdminTestEngine(t, repo)
		payload := map[string]any{
			"templateKey":    "broken-waterfall",
			"templateName":   "Broken Waterfall",
			"actionSequence": []string{},
		}
		raw, err := json.Marshal(payload)
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/waterfall-templates", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		var resp responses.WaterfallTemplateAdminResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.False(t, resp.Success)
		assert.NotEmpty(t, resp.Errors)
		repo.AssertNotCalled(t, "CreateWaterfallTemplate", mock.Anything, mock.Anything)
	})

	t.Run("updates existing waterfall template and rejects invalid update", func(t *testing.T) {
		existing := &models.WaterfallTemplate{
			ID:                 tplID,
			TemplateKey:        "find-work-email",
			TemplateName:       "Find Work Email",
			ActionSequence:     models.StringArray{act1ID},
			ActionOutputFields: json.RawMessage(`{"` + act1ID + `":"email"}`),
			StopOnFirstSuccess: true,
			IsActive:           true,
			Version:            1,
		}

		repo := &mocks.RepositoryManager{}
		repo.On("GetWaterfallTemplateByID", mock.Anything, tplID).Return(existing, nil)
		repo.On("GetActionsByIDs", mock.Anything, mock.Anything).Return([]models.ActionRegistry{act1, act2}, nil).Maybe()
		repo.On("GetActionsByKeys", mock.Anything, mock.Anything).Return([]models.ActionRegistry{act1, act2}, nil).Maybe()
		repo.On("UpdateWaterfallTemplate", mock.Anything, mock.AnythingOfType("*models.WaterfallTemplate")).Return(nil).Once()

		engine := newWaterfallAdminTestEngine(t, repo)

		// Valid update adding second action
		validPatch := map[string]any{
			"templateName":   "Find Work Email v2",
			"actionSequence": []string{act1ID, act2ID},
			"actionOutputFields": map[string]any{
				act1ID: "email",
				act2ID: "work_email",
			},
		}
		raw, err := json.Marshal(validPatch)
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/waterfall-templates/"+tplID, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		// Invalid update with unknown action in actionSequence
		badPatch := map[string]any{
			"actionSequence": []string{"nonexistent-action-key"},
		}
		badRaw, err := json.Marshal(badPatch)
		require.NoError(t, err)
		badRec := httptest.NewRecorder()
		badReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/waterfall-templates/"+tplID, bytes.NewReader(badRaw))
		badReq.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(badRec, badReq)
		assert.Equal(t, http.StatusBadRequest, badRec.Code, badRec.Body.String())

		// Verify UpdateWaterfallTemplate was only called once (for the valid patch)
		repo.AssertNumberOfCalls(t, "UpdateWaterfallTemplate", 1)
	})

	_ = context.Background()
}
