package requests

// CreateUserRequest represents the request to create a new user
type CreateUserRequest struct {
	Email          string `json:"email" binding:"required,email"`
	Name           string `json:"name" binding:"required"`
	Password       string `json:"password" binding:"required,min=8"`
	OrganizationID string `json:"organization_id" binding:"required,uuid"`
	Role           string `json:"role" binding:"omitempty,oneof=admin user viewer"`
}

// UpdateUserRequest represents the request to update a user
type UpdateUserRequest struct {
	FirstName string `json:"firstName" binding:"omitempty"`
	LastName  string `json:"lastName" binding:"omitempty"`
	// Omitted keeps the current value, so a name-only update does not reset onboarding.
	IsOnboarded       *bool                  `json:"isOnboarded" binding:"omitempty"`
	OnboardingAnswers map[string]interface{} `json:"onboardingAnswers" binding:"omitempty"`
}
type GetUserWorkspacesByEmailRequest struct {
	Email string `form:"email" binding:"required,email"`
}

// AdminResetPasswordRequest is the body of POST /admin/users/:userId/reset-password.
// With a password, it is set directly. Without one, a local account is emailed a reset link;
// Clerk accounts require a password because Clerk has no API to send a reset email.
type AdminResetPasswordRequest struct {
	Password string `json:"password"`
}

// AdminChangeEmailRequest is the body of PATCH /admin/users/:userId/email.
type AdminChangeEmailRequest struct {
	Email string `json:"email" binding:"required"`
}
