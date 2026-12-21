package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type tableFlagsMockService struct {
	services.Service
	table *models.TableInstance
}

func (m *tableFlagsMockService) GetTableByIDWithFlags(_ context.Context, _, _ string) (*models.TableInstance, error) {
	return m.table, nil
}

func (m *tableFlagsMockService) UpdateTable(_ context.Context, _, _ string, _ map[string]interface{}) (*models.TableInstance, error) {
	return m.table, nil
}

func TestGetTable_ReturnsHasSchedulerAndHasWebhook(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)

	cases := []struct {
		name         string
		hasScheduler bool
		hasWebhook   bool
	}{
		{name: "both true", hasScheduler: true, hasWebhook: true},
		{name: "only scheduler", hasScheduler: true, hasWebhook: false},
		{name: "only webhook", hasScheduler: false, hasWebhook: true},
		{name: "neither", hasScheduler: false, hasWebhook: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &tableFlagsMockService{
				table: &models.TableInstance{
					ID:           tableID,
					WorkspaceID:  wsID,
					Name:         "Leads",
					HasScheduler: tc.hasScheduler,
					HasWebhook:   tc.hasWebhook,
				},
			}
			h := newSecretTestHandler(&entities.Config{}, svc, nil)

			r := gin.New()
			r.GET("/api/v1/tables/:tableId", func(c *gin.Context) {
				c.Set("workspace_id", wsID)
				c.Set("membership_role", string(models.WorkspaceRoleViewer))
				c.Next()
			}, h.GetTable)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/tables/"+tableID, nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

			var body struct {
				Message string                 `json:"message"`
				Data    map[string]interface{} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tc.hasScheduler, body.Data["hasScheduler"])
			assert.Equal(t, tc.hasWebhook, body.Data["hasWebhook"])
		})
	}
}

func TestUpdateTable_ReturnsHasSchedulerAndHasWebhook(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)

	svc := &tableFlagsMockService{
		table: &models.TableInstance{
			ID:           tableID,
			WorkspaceID:  wsID,
			Name:         "Renamed",
			HasScheduler: true,
			HasWebhook:   true,
		},
	}
	h := newSecretTestHandler(&entities.Config{}, svc, nil)

	r := gin.New()
	r.PATCH("/api/v1/tables/:tableId", func(c *gin.Context) {
		c.Set("workspace_id", wsID)
		c.Set("user_id", "user-1")
		c.Set("membership_role", string(models.WorkspaceRoleEditor))
		c.Next()
	}, h.UpdateTable)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/tables/"+tableID, strings.NewReader(`{"name":"Renamed"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var body struct {
		Message string                 `json:"message"`
		Data    map[string]interface{} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, true, body.Data["hasScheduler"])
	assert.Equal(t, true, body.Data["hasWebhook"])
}
