package router

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestCopilotRoutes_HostedPresent(t *testing.T) {
	engine := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:   "local",
		Features: edition.Defaults(edition.Hosted),
	})

	routes := routeSet(engine)
	assert.True(t, routes["GET /api/v1/copilot/chats"], "hosted must register /api/v1/copilot/chats")
	assert.True(t, routes["POST /api/v1/copilot/chats"])
	assert.True(t, routes["GET /api/v1/admin/copilot/chats"])
	assert.True(t, routes["GET /api/v1/admin/copilot/chats/:chatId/messages"])
}

func TestCopilotRoutes_OSSAbsent(t *testing.T) {
	engine := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:   "local",
		Features: edition.Defaults(edition.OSS),
	})

	routes := routeSet(engine)
	assert.False(t, routes["GET /api/v1/copilot/chats"], "oss must not register /api/v1/copilot/chats")
	assert.False(t, routes["POST /api/v1/copilot/chats"])
	assert.False(t, routes["GET /api/v1/admin/copilot/chats"])
	assert.False(t, routes["GET /api/v1/admin/copilot/chats/:chatId/messages"])
}
