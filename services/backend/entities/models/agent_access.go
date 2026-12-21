package models

import (
	"context"
	"time"

	"github.com/lib/pq"
)

// AgentClientKind says how a grant was obtained. Only personal grants are created today; the
// OAuth kinds are reserved for the authorization server in the agent-access design.
type AgentClientKind string

// Agent client kinds.
const (
	AgentClientKindPersonal AgentClientKind = "personal"
	AgentClientKindCIMD     AgentClientKind = "cimd"
	AgentClientKindDCR      AgentClientKind = "dcr"
)

// AgentTokenKind is the kind of a bearer token issued under a grant.
type AgentTokenKind string

// Agent token kinds. Only personal tokens are issued today.
const (
	AgentTokenKindPersonal AgentTokenKind = "personal"
	AgentTokenKindAccess   AgentTokenKind = "access"
	AgentTokenKindRefresh  AgentTokenKind = "refresh"
)

// AgentScope is a permission a grant can hold. The effective permission of a call is the
// granted scope intersected with the owner's current workspace role and the route's guards.
type AgentScope string

// Agent scopes. The list is fixed; anything else is refused at creation.
const (
	AgentScopeTablesRead             AgentScope = "tables:read"
	AgentScopeTablesWrite            AgentScope = "tables:write"
	AgentScopeRowsWrite              AgentScope = "rows:write"
	AgentScopeRunsExecute            AgentScope = "runs:execute"
	AgentScopeTablesBuild            AgentScope = "tables:build"
	AgentScopeColumnsAI              AgentScope = "columns:ai"
	AgentScopeColumnsHTTP            AgentScope = "columns:http"
	AgentScopeAdminIntegrationsRead  AgentScope = "admin:integrations:read"
	AgentScopeAdminIntegrationsWrite AgentScope = "admin:integrations:write"
)

// agentScopeMinRole is the lowest workspace role that may hold or use each scope.
var agentScopeMinRole = map[AgentScope]WorkspaceRole{
	AgentScopeTablesRead:             WorkspaceRoleViewer,
	AgentScopeTablesWrite:            WorkspaceRoleEditor,
	AgentScopeRowsWrite:              WorkspaceRoleEditor,
	AgentScopeRunsExecute:            WorkspaceRoleEditor,
	AgentScopeTablesBuild:            WorkspaceRoleEditor,
	AgentScopeColumnsAI:              WorkspaceRoleEditor,
	AgentScopeColumnsHTTP:            WorkspaceRoleEditor,
	AgentScopeAdminIntegrationsRead:  WorkspaceRoleViewer,
	AgentScopeAdminIntegrationsWrite: WorkspaceRoleViewer,
}

// AgentScopes returns every grantable scope in a stable order.
func AgentScopes() []AgentScope {
	return []AgentScope{
		AgentScopeTablesRead,
		AgentScopeTablesWrite,
		AgentScopeRowsWrite,
		AgentScopeRunsExecute,
		AgentScopeTablesBuild,
		AgentScopeColumnsAI,
		AgentScopeColumnsHTTP,
		AgentScopeAdminIntegrationsRead,
		AgentScopeAdminIntegrationsWrite,
	}
}

// IsPlatformAdminScope reports whether a scope requires platform-admin status to mint and use.
func IsPlatformAdminScope(s AgentScope) bool {
	return s == AgentScopeAdminIntegrationsRead || s == AgentScopeAdminIntegrationsWrite
}

// AgentScopeMinRole returns the minimum workspace role for a scope; ok is false for an unknown scope.
func AgentScopeMinRole(s AgentScope) (WorkspaceRole, bool) {
	r, ok := agentScopeMinRole[s]
	return r, ok
}

// AgentGrant is one agent's permission to act for a user in one workspace.
type AgentGrant struct {
	ID                      string          `gorm:"column:id;primaryKey;type:uuid;default:gen_random_uuid()" json:"id"`
	UserID                  string          `gorm:"column:userId;type:uuid;not null" json:"userId"`
	WorkspaceID             string          `gorm:"column:workspaceId;type:uuid;not null" json:"workspaceId"`
	ClientID                *string         `gorm:"column:clientId" json:"clientId,omitempty"`
	ClientName              string          `gorm:"column:clientName;not null" json:"clientName"`
	ClientKind              AgentClientKind `gorm:"column:clientKind;not null" json:"clientKind"`
	Scopes                  pq.StringArray  `gorm:"column:scopes;type:text[]" json:"scopes"`
	DailyCreditCeiling      *int            `gorm:"column:dailyCreditCeiling" json:"dailyCreditCeiling,omitempty"`
	AgentAllowedEgressHosts pq.StringArray  `gorm:"column:agentAllowedEgressHosts;type:text[];default:'{}'" json:"agentAllowedEgressHosts,omitempty"`
	ExpiresAt               *time.Time      `gorm:"column:expiresAt" json:"expiresAt,omitempty"`
	CreatedAt               time.Time       `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	LastUsedAt              *time.Time      `gorm:"column:lastUsedAt" json:"lastUsedAt,omitempty"`
	RevokedAt               *time.Time      `gorm:"column:revokedAt" json:"revokedAt,omitempty"`
	RevokedBy               *string         `gorm:"column:revokedBy;type:uuid" json:"revokedBy,omitempty"`
	RevokeReason            *string         `gorm:"column:revokeReason" json:"revokeReason,omitempty"`
}

// TableName pins the quoted table name.
func (AgentGrant) TableName() string { return "AgentGrant" }

// HasScope reports whether the grant holds scope s.
func (g *AgentGrant) HasScope(s AgentScope) bool {
	for _, v := range g.Scopes {
		if AgentScope(v) == s {
			return true
		}
	}
	return false
}

// AgentToken is a bearer token under a grant. Only the SHA-256 hex digest is stored.
type AgentToken struct {
	ID            string         `gorm:"column:id;primaryKey;type:uuid;default:gen_random_uuid()" json:"id"`
	GrantID       string         `gorm:"column:grantId;type:uuid;not null" json:"grantId"`
	Kind          AgentTokenKind `gorm:"column:kind;not null" json:"kind"`
	TokenHash     string         `gorm:"column:tokenHash;not null" json:"-"`
	DisplayPrefix *string        `gorm:"column:displayPrefix" json:"displayPrefix,omitempty"`
	Resource      *string        `gorm:"column:resource" json:"resource,omitempty"`
	ExpiresAt     time.Time      `gorm:"column:expiresAt;not null" json:"expiresAt"`
	UsedAt        *time.Time     `gorm:"column:usedAt" json:"usedAt,omitempty"`
	LastUsedAt    *time.Time     `gorm:"column:lastUsedAt" json:"lastUsedAt,omitempty"`
	LastUsedIP    *string        `gorm:"column:lastUsedIp" json:"lastUsedIp,omitempty"`
	CreatedAt     time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
}

// TableName pins the quoted table name.
func (AgentToken) TableName() string { return "AgentToken" }

// PersonalAgentToken is a personal grant together with its one token.
type PersonalAgentToken struct {
	Grant AgentGrant
	Token AgentToken
}

// AgentPolicy carries per-grant runtime safety constraints on a request context.
type AgentPolicy struct {
	Scopes             []AgentScope
	AllowedEgressHosts []string
	DailyCreditCeiling *int
}

// HasScope reports whether the policy holds scope s.
func (p *AgentPolicy) HasScope(s AgentScope) bool {
	if p == nil {
		return false
	}
	for _, v := range p.Scopes {
		if v == s {
			return true
		}
	}
	return false
}

type agentPolicyContextKey struct{}

// WithAgentPolicy attaches an AgentPolicy to ctx.
func WithAgentPolicy(ctx context.Context, p AgentPolicy) context.Context {
	return context.WithValue(ctx, agentPolicyContextKey{}, p)
}

// AgentPolicyFromContext returns the AgentPolicy set by WithAgentPolicy.
func AgentPolicyFromContext(ctx context.Context) (AgentPolicy, bool) {
	p, ok := ctx.Value(agentPolicyContextKey{}).(AgentPolicy)
	return p, ok
}

type agentIntentContextKey struct{}

// WithAgentIntent attaches the caller-supplied agent intent telemetry string to ctx.
func WithAgentIntent(ctx context.Context, intent string) context.Context {
	return context.WithValue(ctx, agentIntentContextKey{}, intent)
}

// AgentIntentFromContext returns the agent intent set by WithAgentIntent, or "".
func AgentIntentFromContext(ctx context.Context) string {
	s, _ := ctx.Value(agentIntentContextKey{}).(string)
	return s
}
