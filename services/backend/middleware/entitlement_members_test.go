package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// This check runs before AcceptInvite and JoinWorkspace, so the browser sees its code and not theirs.
func TestRequireQuota_FullWorkspaceIsMemberLimitReached(t *testing.T) {
	seats := 2
	for members, want := range map[int]int{1: http.StatusOK, 2: http.StatusForbidden} {
		repo := &datamocks.RepositoryManager{}
		repo.On("GetWorkspaceEntitlement", mock.Anything, "ws-1").Return(&models.WorkspaceEntitlement{TotalMembers: &seats}, nil)
		repo.On("GetWorkspaceMemberCount", mock.Anything, "ws-1").Return(members, nil)
		mw := NewWorkspaceEntitlement(repo, clients.NewLogger(&entities.Config{LogLevel: "panic"}), nil)

		r := gin.New()
		r.POST("/workspaces/:workspaceId/join", mw.RequireQuota(QuotaMembers), func(c *gin.Context) { c.Status(http.StatusOK) })
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/join", nil))
		require.Equal(t, want, rec.Code)
		if want == http.StatusForbidden {
			var body struct {
				Code string `json:"code"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, "MEMBER_LIMIT_REACHED", body.Code)
		}
	}
}
