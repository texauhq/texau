package mcpbridge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// accountTools are the read-only tools about the signed-in user and the workspace's account:
// whoami, get_credit_balance and list_integrations.
func accountTools(cfg Config, c *Client) []Tool {
	workspaceProp := uuidProperty(workspaceIDDescription)
	return []Tool{
		{
			Name: "whoami",
			Description: "Show who texau-mcp acts as: the signed-in user, the workspace it uses (id, name, your role, plan), " +
				"the API host, which opt-ins are on (writes, side-effect actions, auto-run), the import folder, and the per-run " +
				"credit and row caps plus the remaining session budget. Never shows the session token.",
			InputSchema: objectSchema(map[string]any{"workspace_id": workspaceProp}),
			ReadOnly:    true,
			Handler:     whoamiHandler(cfg, c),
		},
		{
			Name: "get_credit_balance",
			Description: "Get the workspace's credit balance in credits (not the stored millicredits): available, total, used, " +
				"reserved by running jobs, and the split between recurring plan credits and add-on credits. " +
				"With billing off, returns metered=false and the session budget without a workspace balance.",
			InputSchema: objectSchema(map[string]any{"workspace_id": workspaceProp}),
			ReadOnly:    true,
			Handler:     creditBalanceHandler(c),
		},
		{
			Name: "list_integrations",
			Description: "List the workspace's connected integrations (provider accounts and API keys): id, provider, name, " +
				"auth type and status. Use an id as integration_id in add_column. Keys, tokens and other secrets are never returned.",
			InputSchema: objectSchema(map[string]any{"workspace_id": workspaceProp}),
			ReadOnly:    true,
			Handler:     listIntegrationsHandler(c),
		},
	}
}

func apiHost(cfg Config) string {
	u, err := url.Parse(cfg.APIURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func whoamiHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args workspaceArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		if c.apiMode() {
			return whoamiForToken(ctx, cfg, c, args)
		}
		// GET /workspaces first: GET /users/me creates a default workspace for an account that
		// has none, so whoami does not call it then, and otherwise always sends a workspace.
		var workspaces []responses.WorkspaceResponse
		if err := c.DoPaced(ctx, http.MethodGet, "/workspaces", nil, "", nil, &workspaces); err != nil {
			return nil, err
		}
		result := map[string]any{
			"user":             nil,
			"apiHost":          apiHost(cfg),
			"writesEnabled":    cfg.EnableWrites,
			"maxCreditsPerRun": cfg.MaxCreditsPerRun,
			"maxRowsPerRun":    effectiveMaxRowsPerRun(cfg),
			"workspace":        nil,
			// The opt-ins the person set, so they can ask the agent what is enabled.
			"optIns": map[string]any{
				"writes":            cfg.EnableWrites,
				"sideEffectActions": cfg.AllowSideEffectActions,
				"autoRun":           cfg.AllowAutoRun,
				"insecureHttp":      cfg.AllowInsecureHTTP,
			},
			"importDir":     nil,
			"sessionBudget": c.budget.summary(),
			"authKind":      string(AuthSession),
		}
		if cfg.ImportDir != "" {
			// Only the folder's own name: the full path shows the local user name and folder layout.
			result["importDir"] = filepath.Base(cfg.ImportDir)
		}
		if len(workspaces) == 0 {
			result["hint"] = "This account has no workspace yet. Sign in to the TexAu app once to create one."
			return &ToolResult{Structured: result}, nil
		}
		// The workspace is optional here: whoami must answer even before one is chosen.
		workspaceID := ""
		if strings.TrimSpace(args.WorkspaceID) != "" || cfg.WorkspaceID != "" {
			ws, err := workspaceFor(ctx, c, args.WorkspaceID)
			if err != nil {
				return nil, err
			}
			workspaceID = ws
		}
		header := workspaces[0].ID
		if workspaceID != "" {
			known := false
			for _, w := range workspaces {
				if strings.EqualFold(w.ID, workspaceID) {
					known = true
				}
			}
			if !known {
				return nil, &ToolError{Code: "not_found", Message: "workspace " + workspaceID + " is not one of yours; call list_workspaces"}
			}
			header = workspaceID
		}
		// GetMe writes responses.GetMeResponse directly; its own "data" member holds the user.
		var me responses.UserDataResponse
		if err := c.DoPaced(ctx, http.MethodGet, "/users/me", nil, header, nil, &me); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(me.FirstName + " " + me.LastName)
		user := map[string]any{"id": me.ID, "name": name}
		if me.Email != "" {
			user["email"] = me.Email
		}
		result["user"] = user
		if workspaceID == "" {
			result["hint"] = "No workspace is set. Call list_workspaces and pass workspace_id, or set TEXAU_WORKSPACE_ID."
			return &ToolResult{Structured: result}, nil
		}
		var found *responses.SimpleWorkspaceResponse
		for i := range me.Workspace {
			if strings.EqualFold(me.Workspace[i].ID, workspaceID) {
				found = &me.Workspace[i]
			}
		}
		if found == nil {
			return nil, &ToolError{Code: "not_found", Message: "workspace " + workspaceID + " is not one of yours; call list_workspaces"}
		}
		ws := map[string]any{
			"id":       found.ID,
			"role":     found.Role,
			"readOnly": found.IsReadOnly,
			"plan":     nil,
		}
		// The plan is best effort: a workspace without a subscription answers an error here.
		// GetSubscriptionStatus writes SubscriptionStatusResponse directly.
		var status responses.SubscriptionStatusResponse
		if err := c.DoRaw(ctx, http.MethodGet, "/billing/subscriptions/status/"+workspaceID, nil, workspaceID, nil, &status); err == nil && status.Plan != nil {
			ws["plan"] = map[string]any{"key": status.Plan.Key, "name": status.Plan.Title}
		}
		result["workspace"] = ws
		// Any member can name the workspace: the name is untrusted text.
		result["notice"] = UntrustedNotice
		result["data"] = map[string]any{"workspaceName": capString(found.Name, 200)}
		return &ToolResult{Structured: result}, nil
	}
}

// whoamiForToken is whoami with an API token: what the server says about the token (GET
// /agent-tokens/self, read fresh so an expired or revoked token shows here), never the token.
func whoamiForToken(ctx context.Context, cfg Config, c *Client, args workspaceArgs) (*ToolResult, error) {
	if strings.TrimSpace(args.WorkspaceID) != "" {
		if _, err := workspaceFor(ctx, c, args.WorkspaceID); err != nil {
			return nil, err
		}
	}
	info, err := c.APITokenInfo(ctx, true)
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"authKind":         string(AuthAPIToken),
		"user":             nil,
		"apiHost":          apiHost(cfg),
		"writesEnabled":    cfg.EnableWrites,
		"maxCreditsPerRun": cfg.MaxCreditsPerRun,
		"maxRowsPerRun":    effectiveMaxRowsPerRun(cfg),
		"optIns": map[string]any{
			"writes":            cfg.EnableWrites,
			"sideEffectActions": cfg.AllowSideEffectActions,
			"autoRun":           cfg.AllowAutoRun,
			"insecureHttp":      cfg.AllowInsecureHTTP,
		},
		"importDir":     nil,
		"sessionBudget": c.budget.summary(),
		"apiToken": map[string]any{
			"id":        info.ID,
			"scopes":    info.Scopes,
			"expiresAt": info.ExpiresAt,
		},
		// An API token cannot read the workspace's name, the member's role or the plan.
		"workspace": map[string]any{"id": info.WorkspaceID, "role": nil, "plan": nil},
		"notice":    UntrustedNotice,
		"data":      map[string]any{"tokenName": capString(info.Name, 200)},
	}
	if cfg.ImportDir != "" {
		result["importDir"] = filepath.Base(cfg.ImportDir)
	}
	if cfg.WorkspaceID != "" && !strings.EqualFold(cfg.WorkspaceID, info.WorkspaceID) {
		result["hint"] = "TEXAU_WORKSPACE_ID names another workspace than the API token's: the person must unset it or set it " +
			"to " + info.WorkspaceID + "; every other tool refuses until then."
	}
	if cfg.AllowSideEffectActions {
		result["hint"] = "TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS has no effect with an API token: the server lets a token use " +
			"only plain, formula, waterfall and enrichment-action columns."
	}
	return &ToolResult{Structured: result}, nil
}

func creditBalanceHandler(c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args workspaceArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		// Only an explicit false means unmetered. Older servers may omit this capability.
		var cfg struct {
			BillingEnabled *bool `json:"billingEnabled"`
		}
		if err := c.roundTrip(ctx, http.MethodGet, "/config", nil, "", nil, "", &cfg, false); err == nil && cfg.BillingEnabled != nil && !*cfg.BillingEnabled {
			// Public config cannot establish workspace membership or token scope.
			if err := c.DoRaw(ctx, http.MethodGet, "/workspaces/"+workspaceID+"/tables", url.Values{"page": {"1"}, "limit": {"1"}}, workspaceID, nil, nil); err != nil {
				return nil, err
			}
			return &ToolResult{Structured: map[string]any{
				"metered":       false,
				"sessionBudget": c.budget.summary(),
				"hint":          "TexAu billing is off. Session limits still apply and providers may charge your own keys.",
			}}, nil
		}
		// GetCurrentCredits writes CreditBalanceResponse directly. The service already divides
		// the stored millicredits by 1000, so every number is in credits.
		var bal responses.CreditBalanceResponse
		if err := c.DoRaw(ctx, http.MethodGet, "/billing/credits/current/"+workspaceID, nil, workspaceID, nil, &bal); err != nil {
			return nil, err
		}
		bucket := func(b responses.CreditsBucket) map[string]any {
			return map[string]any{"total": b.Total, "used": b.Used, "available": b.Available}
		}
		return &ToolResult{Structured: map[string]any{
			"metered":   true,
			"unit":      "credits",
			"available": bal.Available,
			"total":     bal.Total,
			"used":      bal.Used,
			"reserved":  bal.InFlightUsage,
			"recurring": bucket(bal.Recurring),
			"addon":     bucket(bal.Addon),
			// This texau-mcp process's own budget, separate from the workspace's credits.
			"sessionBudget": c.budget.summary(),
		}}, nil
	}
}

func listIntegrationsHandler(c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args workspaceArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		// GetIntegrationConnections writes IntegrationConnectionListResponse directly. Only the
		// fields below are copied: anything else the server adds (keys, tokens) never reaches the agent.
		var body responses.IntegrationConnectionListResponse
		if err := c.DoRaw(ctx, http.MethodGet, "/workspaces/"+workspaceID+"/integrations/connections", nil, workspaceID, nil, &body); err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(body.Data))
		for _, conn := range body.Data {
			items = append(items, map[string]any{
				"id":          conn.ID,
				"provider":    capString(conn.ProviderName, 200),
				"providerKey": capString(conn.PackageKey, 200),
				"packageId":   conn.PackageID,
				"name":        capString(conn.KeyName, 200),
				"authType":    conn.AuthType,
				"active":      conn.IsActive,
				"status":      string(conn.VerificationStatus),
				"expiresAt":   conn.ExpiresAt,
			})
		}
		// Integration names are typed by workspace members: untrusted text, under data.
		return &ToolResult{Structured: fitList(map[string]any{"notice": UntrustedNotice}, "data", items)}, nil
	}
}

// capString returns s cut to at most limit bytes of valid UTF-8.
func capString(s string, limit int) string {
	return validPrefix(s, limit)
}
