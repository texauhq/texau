package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTask10WorkspaceMemberRejectsBlankRouteWorkspace(t *testing.T) {
	engine := gin.New()
	engine.GET("/workspaces/:workspaceId/resource", NewWorkspaceMember(nil, nil).Handler(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	request := httptest.NewRequest(http.MethodGet, "/workspaces/%20/resource", nil)
	request.Header.Set("X-Workspace-Id", "workspace-a")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	require.Equal(t, http.StatusBadRequest, response.Code)
}
