package middleware

import "github.com/texauhq/texau-v3-workflows/services/backend/entities/models"

// agentScopeAnyToken marks a route any valid personal access token may call, whatever its scopes.
const agentScopeAnyToken models.AgentScope = ""

// agentRoute is one entry of the personal access token allow-list.
type agentRoute struct {
	Scope    models.AgentScope
	RunStart bool // counts against the per-grant hourly run brake
}

// agentRouteAllowList is the complete set of /api/v1 routes a personal access token may call,
// keyed by HTTP method and Gin route pattern (c.FullPath()). Anything not listed is refused
// with 403 agent_route_not_allowed, including every route added in the future.
// router/agent_routes_test.go fails when an entry names a route that does not exist.
//
// Each listed handler was checked for two things before it was added: the response carries no
// secrets, credentials, billing details or other users' emails (handlers project table and
// column responses through agentSafe* for agent callers), and every resource id in the path is
// looked up together with the workspace the middleware put in context.
// The token management routes, auth, billing writes, members, invites, integrations and
// provider keys, admin, webhooks, exports, schedules, workspace settings, SSE streams and
// uploads are deliberately absent.
var agentRouteAllowList = map[string]agentRoute{
	// Introspection: what this token is, so a client can find its workspace.
	"GET /api/v1/agent-tokens/self": {Scope: agentScopeAnyToken},
	// Streamable HTTP MCP transport (tool calls enforce their underlying route scopes).
	"POST /api/v1/mcp": {Scope: agentScopeAnyToken},

	// tables:read
	"GET /api/v1/workspaces/:workspaceId/tables": {Scope: models.AgentScopeTablesRead},
	"GET /api/v1/tables/:tableId":                {Scope: models.AgentScopeTablesRead},
	"GET /api/v1/tables/:tableId/data":           {Scope: models.AgentScopeTablesRead},
	"GET /api/v1/tables/:tableId/jobs/active":    {Scope: models.AgentScopeTablesRead},
	"GET /api/v1/actions":                        {Scope: models.AgentScopeTablesRead},

	// tables:write
	"PATCH /api/v1/tables/:tableId/cells/bulk": {Scope: models.AgentScopeTablesWrite},

	// rows:write
	"POST /api/v1/tables/:tableId/rows": {Scope: models.AgentScopeRowsWrite},

	// runs:execute
	"POST /api/v1/tables/:tableId/run-estimate": {Scope: models.AgentScopeRunsExecute},
	"POST /api/v1/tables/:tableId/run":          {Scope: models.AgentScopeRunsExecute, RunStart: true},
	"POST /api/v1/tables/:tableId/cancel-jobs":  {Scope: models.AgentScopeRunsExecute},

	// tables:build
	"POST /api/v1/workbooks":                          {Scope: models.AgentScopeTablesBuild},
	"POST /api/v1/tables":                             {Scope: models.AgentScopeTablesBuild},
	"POST /api/v1/tables/:tableId/columns":            {Scope: models.AgentScopeTablesBuild},
	"PATCH /api/v1/tables/:tableId/columns/:columnId": {Scope: models.AgentScopeTablesBuild},
	"GET /api/v1/templates":                           {Scope: models.AgentScopeTablesBuild},
	"POST /api/v1/templates/:id/clone":                {Scope: models.AgentScopeTablesBuild},

	// admin:integrations:read (platform admin only)
	"GET /api/v1/admin/packages":                   {Scope: models.AgentScopeAdminIntegrationsRead},
	"GET /api/v1/admin/packages/:id":               {Scope: models.AgentScopeAdminIntegrationsRead},
	"GET /api/v1/admin/actions":                    {Scope: models.AgentScopeAdminIntegrationsRead},
	"GET /api/v1/admin/actions/:id":                {Scope: models.AgentScopeAdminIntegrationsRead},
	"POST /api/v1/admin/action-generator/validate": {Scope: models.AgentScopeAdminIntegrationsRead},
	"GET /api/v1/admin/bundles/export":             {Scope: models.AgentScopeAdminIntegrationsRead},

	// admin:integrations:write (platform admin only)
	"POST /api/v1/admin/packages":                      {Scope: models.AgentScopeAdminIntegrationsWrite},
	"PATCH /api/v1/admin/packages/:id":                 {Scope: models.AgentScopeAdminIntegrationsWrite},
	"POST /api/v1/admin/action-generator/test":         {Scope: models.AgentScopeAdminIntegrationsWrite},
	"POST /api/v1/admin/action-generator/execute-curl": {Scope: models.AgentScopeAdminIntegrationsWrite},
	"POST /api/v1/admin/action-generator/save":         {Scope: models.AgentScopeAdminIntegrationsWrite},
	"PATCH /api/v1/admin/actions/:id":                  {Scope: models.AgentScopeAdminIntegrationsWrite},
	"POST /api/v1/admin/waterfall-templates":           {Scope: models.AgentScopeAdminIntegrationsWrite},
	"PATCH /api/v1/admin/waterfall-templates/:id":      {Scope: models.AgentScopeAdminIntegrationsWrite},
	"POST /api/v1/admin/bundles/import":                {Scope: models.AgentScopeAdminIntegrationsWrite},
}

// AgentAllowedRoutes returns a copy of the allow-list as "METHOD /path" -> scope, for tests and docs.
func AgentAllowedRoutes() map[string]models.AgentScope {
	out := make(map[string]models.AgentScope, len(agentRouteAllowList))
	for k, v := range agentRouteAllowList {
		out[k] = v.Scope
	}
	return out
}
