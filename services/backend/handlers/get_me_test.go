package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type getMeService struct {
	services.Service
	own     []responses.SimpleWorkspaceResponse
	askedBy string
}

func (s *getMeService) GetUserDataWithWorkspaces(context.Context, string) (*responses.GetMeResponse, error) {
	return &responses.GetMeResponse{Data: responses.UserDataResponse{Workspace: s.own}}, nil
}

func (s *getMeService) GetAvailableWorkspaces(_ context.Context, userID string) ([]models.Workspace, error) {
	s.askedBy = userID
	return []models.Workspace{{ID: "ws-colleague", Name: "Acme", OrgID: "org-1"}}, nil
}

func (s *getMeService) AddWorkspaceListMeta(context.Context, string, []responses.SimpleWorkspaceResponse) {
}

// GetMe offers exactly what the service says can be joined, and only to a user without a workspace.
func TestGetMe_AvailableWorkspaces(t *testing.T) {
	for name, tc := range map[string]struct {
		own     []responses.SimpleWorkspaceResponse
		askedBy string
		want    []string
	}{
		"no workspace":  {askedBy: "user-1", want: []string{"ws-colleague"}},
		"has workspace": {own: []responses.SimpleWorkspaceResponse{{ID: "ws-own"}}, want: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &getMeService{own: tc.own}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/users/me", nil)
			c.Set("user_id", "user-1")

			(&handler{service: svc}).GetMe(c)

			require.Equal(t, http.StatusOK, rec.Code)
			var body responses.GetMeResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			got := []string{}
			for _, ws := range body.Data.AvailableWorkspaces {
				got = append(got, ws.ID)
			}
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.askedBy, svc.askedBy)
		})
	}
}
