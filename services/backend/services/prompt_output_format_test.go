package services

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// promptFormatRepo records the prompt row and the update map the service hands the repository.
type promptFormatRepo struct {
	nopRepo
	model   *models.AIModel
	current *models.Prompt
	created *models.Prompt
	updates map[string]interface{}
	updated bool
}

func (r *promptFormatRepo) GetAIModelByID(ctx context.Context, modelID string) (*models.AIModel, error) {
	return r.model, nil
}

func (r *promptFormatRepo) CreatePrompt(ctx context.Context, prompt *models.Prompt) error {
	copied := *prompt
	r.created = &copied
	return nil
}

func (r *promptFormatRepo) GetPromptByID(ctx context.Context, workspaceID string, texauWorkspaceID string, promptID string) (*models.Prompt, error) {
	if r.current != nil {
		return r.current, nil
	}
	if r.created != nil {
		return r.created, nil
	}
	return nil, nil
}

func (r *promptFormatRepo) UpdatePrompt(ctx context.Context, promptID string, workspaceID string, updates map[string]interface{}) (*models.Prompt, error) {
	r.updated = true
	r.updates = updates
	copied := *r.current
	return &copied, nil
}

func newPromptFormatService(repo *promptFormatRepo) *service {
	return &service{
		config: &entities.Config{},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:   repo,
	}
}

func validCreatePromptRequest() *requests.CreatePromptRequest {
	return &requests.CreatePromptRequest{
		Name:              "Weekly summary",
		Description:       "Summarise the week",
		ModelID:           "model-1",
		UserPrompt:        "Summarise {{notes}}",
		SystemPrompt:      "Be brief",
		OutputType:        "text",
		Temperature:       "0.2",
		MaxInputCharacter: 100,
		MaxOutputTokens:   100,
	}
}

func TestCreatePrompt_MissingOutputColumnFormatStoresEmptyObject(t *testing.T) {
	repo := &promptFormatRepo{
		model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
	}
	svc := newPromptFormatService(repo)

	resp, err := svc.CreatePrompt(context.Background(), "ws-1", "user-1", validCreatePromptRequest())

	require.NoError(t, err)
	require.NotNil(t, repo.created)
	assert.Equal(t, json.RawMessage(`{}`), repo.created.OutputColumnFormat)
	assert.Equal(t, json.RawMessage(`{}`), resp.OutputColumnFormat)
}

func TestCreatePrompt_ObjectOutputColumnFormatStoresObject(t *testing.T) {
	repo := &promptFormatRepo{
		model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
	}
	svc := newPromptFormatService(repo)
	req := validCreatePromptRequest()
	req.OutputColumnFormat = map[string]interface{}{
		"response_format": map[string]interface{}{"type": "json_schema"},
	}

	_, err := svc.CreatePrompt(context.Background(), "ws-1", "user-1", req)

	require.NoError(t, err)
	require.NotNil(t, repo.created)
	assert.JSONEq(t, `{"response_format":{"type":"json_schema"}}`, string(repo.created.OutputColumnFormat))
}

func TestCreatePrompt_EmptyRawMessageOutputColumnFormatStoresEmptyObject(t *testing.T) {
	repo := &promptFormatRepo{
		model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
	}
	svc := newPromptFormatService(repo)
	req := validCreatePromptRequest()
	req.OutputColumnFormat = json.RawMessage(nil)

	_, err := svc.CreatePrompt(context.Background(), "ws-1", "user-1", req)

	require.NoError(t, err)
	require.NotNil(t, repo.created)
	assert.Equal(t, json.RawMessage(`{}`), repo.created.OutputColumnFormat)
}

func TestCreatePrompt_StringOutputColumnFormatStoresEmptyObject(t *testing.T) {
	repo := &promptFormatRepo{
		model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
	}
	svc := newPromptFormatService(repo)
	req := validCreatePromptRequest()
	req.OutputColumnFormat = "text"

	_, err := svc.CreatePrompt(context.Background(), "ws-1", "user-1", req)

	require.NoError(t, err)
	require.NotNil(t, repo.created)
	assert.Equal(t, json.RawMessage(`{}`), repo.created.OutputColumnFormat)
}

func TestCreatePrompt_RawMessageArrayOutputColumnFormatStoresEmptyObject(t *testing.T) {
	repo := &promptFormatRepo{
		model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
	}
	svc := newPromptFormatService(repo)
	req := validCreatePromptRequest()
	req.OutputColumnFormat = json.RawMessage(`[{"name":"a"}]`)

	_, err := svc.CreatePrompt(context.Background(), "ws-1", "user-1", req)

	require.NoError(t, err)
	require.NotNil(t, repo.created)
	assert.Equal(t, json.RawMessage(`{}`), repo.created.OutputColumnFormat)
}

func TestCreatePrompt_RawMessageObjectOutputColumnFormatStoresObject(t *testing.T) {
	repo := &promptFormatRepo{
		model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
	}
	svc := newPromptFormatService(repo)
	req := validCreatePromptRequest()
	req.OutputColumnFormat = json.RawMessage(`{"type":"json"}`)

	_, err := svc.CreatePrompt(context.Background(), "ws-1", "user-1", req)

	require.NoError(t, err)
	require.NotNil(t, repo.created)
	assert.JSONEq(t, `{"type":"json"}`, string(repo.created.OutputColumnFormat))
}

// promptConfigFormatRepo records the prompt update written by a column prompt-config edit.
type promptConfigFormatRepo struct {
	nopRepo
	updates map[string]interface{}
	updated bool
}

func (r *promptConfigFormatRepo) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return &models.TableInstance{ID: id, WorkspaceID: workspaceID}, nil
}

func (r *promptConfigFormatRepo) UpdatePrompt(ctx context.Context, promptID string, workspaceID string, updates map[string]interface{}) (*models.Prompt, error) {
	r.updated = true
	r.updates = updates
	return &models.Prompt{ID: promptID}, nil
}

func TestHandlePromptConfigUpdate_StringOutputColumnFormatStoresEmptyObject(t *testing.T) {
	repo := &promptConfigFormatRepo{}
	svc := &service{
		config: &entities.Config{},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:   repo,
	}
	column := &models.TableColumn{
		ProcessorConfig: map[string]interface{}{
			"prompt_id": "prompt-1",
		},
	}

	err := svc.handlePromptConfigUpdate(context.Background(), "table-1", "ws-1", "col-1", column, map[string]interface{}{
		"prompt_config": map[string]interface{}{
			"output_column_format": "text",
		},
	})

	require.NoError(t, err)
	require.True(t, repo.updated)
	assert.Equal(t, json.RawMessage(`{}`), repo.updates["outPutColumnFormat"])
}

func invalidOutputColumnFormats() []struct {
	name  string
	value interface{}
} {
	return []struct {
		name  string
		value interface{}
	}{
		{"number", float64(1)},
		{"bool", true},
		{"array", []interface{}{}},
	}
}

func assertOutputColumnFormatValidationFailed(t *testing.T, err error) {
	t.Helper()
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backenderr.CodeValidationFailed, domainErr.Code)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
}

func TestCreatePrompt_InvalidOutputColumnFormatIsValidationFailed(t *testing.T) {
	for _, tc := range invalidOutputColumnFormats() {
		t.Run(tc.name, func(t *testing.T) {
			repo := &promptFormatRepo{
				model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
			}
			svc := newPromptFormatService(repo)
			req := validCreatePromptRequest()
			req.OutputColumnFormat = tc.value

			_, err := svc.CreatePrompt(context.Background(), "ws-1", "user-1", req)

			assertOutputColumnFormatValidationFailed(t, err)
			assert.Nil(t, repo.created)
		})
	}
}

func TestUpdatePrompt_MissingOutputColumnFormatLeavesStoredValue(t *testing.T) {
	workspaceID := "ws-1"
	repo := &promptFormatRepo{
		model: &models.AIModel{ID: "model-1", MaxInputCharacter: 1000, MaxOutputTokens: 1000},
		current: &models.Prompt{
			ID:                 "prompt-1",
			Name:               "Weekly summary",
			WorkspaceID:        &workspaceID,
			ModelID:            "model-1",
			Source:             models.PromptSourceUser,
			OutputColumnFormat: json.RawMessage(`"text"`),
		},
	}
	svc := newPromptFormatService(repo)
	description := "Updated description"

	_, err := svc.UpdatePrompt(context.Background(), workspaceID, "prompt-1", "user-1", &requests.UpdatePromptRequest{
		Description: &description,
	})

	require.NoError(t, err)
	require.True(t, repo.updated)
	_, present := repo.updates["outPutColumnFormat"]
	assert.False(t, present, "an omitted outputColumnFormat must not be written")
}

func TestUpdatePrompt_ObjectOutputColumnFormatStoresObject(t *testing.T) {
	workspaceID := "ws-1"
	repo := &promptFormatRepo{
		current: &models.Prompt{
			ID:                 "prompt-1",
			Name:               "Weekly summary",
			WorkspaceID:        &workspaceID,
			ModelID:            "model-1",
			Source:             models.PromptSourceUser,
			OutputColumnFormat: json.RawMessage(`{}`),
		},
	}
	svc := newPromptFormatService(repo)

	_, err := svc.UpdatePrompt(context.Background(), workspaceID, "prompt-1", "user-1", &requests.UpdatePromptRequest{
		OutputColumnFormat: map[string]interface{}{"tools": []interface{}{map[string]interface{}{"type": "web_search"}}},
	})

	require.NoError(t, err)
	require.True(t, repo.updated)
	stored, ok := repo.updates["outPutColumnFormat"].(json.RawMessage)
	require.True(t, ok)
	assert.JSONEq(t, `{"tools":[{"type":"web_search"}]}`, string(stored))
}

func TestUpdatePrompt_InvalidOutputColumnFormatIsValidationFailed(t *testing.T) {
	for _, tc := range invalidOutputColumnFormats() {
		t.Run(tc.name, func(t *testing.T) {
			workspaceID := "ws-1"
			repo := &promptFormatRepo{
				current: &models.Prompt{
					ID:                 "prompt-1",
					Name:               "Weekly summary",
					WorkspaceID:        &workspaceID,
					ModelID:            "model-1",
					Source:             models.PromptSourceUser,
					OutputColumnFormat: json.RawMessage(`{}`),
				},
			}
			svc := newPromptFormatService(repo)

			_, err := svc.UpdatePrompt(context.Background(), workspaceID, "prompt-1", "user-1", &requests.UpdatePromptRequest{
				OutputColumnFormat: tc.value,
			})

			assertOutputColumnFormatValidationFailed(t, err)
			assert.False(t, repo.updated)
		})
	}
}
