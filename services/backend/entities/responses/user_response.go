package responses

import "time"

// SimpleWorkspaceResponse represents a simplified workspace in user response
type SimpleWorkspaceResponse struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Slug           *string                `json:"slug,omitempty"`
	OrganizationID string                 `json:"orgId"`
	MemberID       string                 `json:"memberId,omitempty"`
	Role           string                 `json:"role,omitempty"`
	IsReadOnly     bool                   `json:"isReadOnly"`
	ReadOnlyReason string                 `json:"readOnlyReason,omitempty"`
	Entitlements   map[string]interface{} `json:"entitlements,omitempty"`
	MemberCount    int                    `json:"memberCount"`
	LastOpened     *time.Time             `json:"lastOpened"` // when this user last opened the workspace; null if never recorded
}

// UserDataResponse represents the response for GetMe endpoint
type UserDataResponse struct {
	ID                  string                    `json:"id"`
	Email               string                    `json:"email"`
	FirstName           string                    `json:"firstName"`
	LastName            string                    `json:"lastName"`
	IsOnboarded         bool                      `json:"isOnboarded"`
	EmailVerified       bool                      `json:"emailVerified"`
	IsPlatformAdmin     bool                      `json:"isPlatformAdmin"`
	Workspace           []SimpleWorkspaceResponse `json:"Workspace"` // Capital W to match the desired response format
	AvailableWorkspaces []SimpleWorkspaceResponse `json:"availableWorkspaces"`
}

// GetMeResponse wraps the user data in a standard response
type GetMeResponse struct {
	Message string           `json:"message"`
	Data    UserDataResponse `json:"data"`
}
type GetUserWorkspacesByEmailResponse struct {
	Message string                 `json:"message"`
	Data    map[string]interface{} `json:"data"`
}

// Admin password reset outcomes.
const (
	AdminPasswordResetSet       = "password_set"
	AdminPasswordResetEmailSent = "reset_email_sent"
)

// AdminResetPasswordResponse reports what POST /admin/users/:userId/reset-password did.
type AdminResetPasswordResponse struct {
	UserID string `json:"userId"`
	// Method is AdminPasswordResetSet or AdminPasswordResetEmailSent.
	Method string `json:"method"`
}

// AdminChangeEmailResponse reports the result of PATCH /admin/users/:userId/email.
type AdminChangeEmailResponse struct {
	UserID        string `json:"userId"`
	Email         string `json:"email"`
	PreviousEmail string `json:"previousEmail"`
	// EmailVerified is false for local accounts until the user clicks the verify link sent to the new address.
	EmailVerified bool `json:"emailVerified"`
}
