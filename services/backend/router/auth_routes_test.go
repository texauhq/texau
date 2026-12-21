package router

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestAuthRoutes_ClerkMode(t *testing.T) {
	engine := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:    "local",
		RedisHost: "localhost",
		RedisPort: "6379",
		Features:  edition.Defaults(edition.Hosted),
	})

	routes := routeSet(engine)
	assert.True(t, routes["POST /api/v1/auth/clerk"], "clerk sign-in must stay registered")
	assert.True(t, routes["POST /api/v1/admin/create-user"], "admin create-user must stay registered")
	assert.False(t, routes["POST /api/v1/auth/login"], "local login must be absent in clerk mode")
	assert.False(t, routes["POST /api/v1/auth/change-password"], "change password must be absent in clerk mode")
}

func TestAuthRoutes_LocalMode(t *testing.T) {
	engine := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:    "local",
		RedisHost: "localhost",
		RedisPort: "6379",
		Features:  edition.Defaults(edition.OSS),
	})

	routes := routeSet(engine)
	assert.True(t, routes["POST /api/v1/auth/signup"])
	assert.True(t, routes["POST /api/v1/auth/login"])
	assert.True(t, routes["POST /api/v1/auth/logout"])
	assert.True(t, routes["POST /api/v1/auth/change-password"])
	assert.False(t, routes["POST /api/v1/auth/clerk"])
	assert.False(t, routes["POST /api/v1/auth/clerk/webhook"])
	assert.False(t, routes["POST /api/v1/admin/create-user"])
}

func routeSet(engine *gin.Engine) map[string]bool {
	set := make(map[string]bool)
	for _, route := range engine.Routes() {
		set[route.Method+" "+route.Path] = true
	}
	return set
}

func TestAuthRoutes_ClerkMode_WebhookStays(t *testing.T) {
	engine := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:   "local",
		Features: edition.Defaults(edition.Hosted),
	})
	require.True(t, routeSet(engine)["POST /api/v1/auth/clerk/webhook"])
}
