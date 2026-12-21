package router

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTask10AuditWorkspacelessRouteIsNotFound(t *testing.T) {
	env := newPATEnv(t, false, nil)
	require.True(t, env.engine.RemoveExtraSlash)
	response := env.call(http.MethodGet, "/api/v1/workspaces/audit-logs", env.session, "", "X-Workspace-Id", patWorkspace)
	require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
}
