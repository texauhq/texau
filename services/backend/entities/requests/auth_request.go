package requests

// ClerkAuthRequest represents the request to authenticate with Clerk
type ClerkAuthRequest struct {
	Token     string `json:"token" binding:"required"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

// LocalSignupRequest is the body of POST /api/v1/auth/signup.
type LocalSignupRequest struct {
	Email       string `json:"email" binding:"required"`
	Password    string `json:"password" binding:"required"`
	Name        string `json:"name" binding:"required"`
	InviteToken string `json:"inviteToken"`
	ClientIP    string `json:"-"`
}

// LocalForgotRequest is the body of POST /api/v1/auth/forgot.
type LocalForgotRequest struct {
	Email string `json:"email" binding:"required"`
}

// LocalResetRequest is the body of POST /api/v1/auth/reset.
type LocalResetRequest struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// LocalVerifyRequest is the body of POST /api/v1/auth/verify.
type LocalVerifyRequest struct {
	Token string `json:"token" binding:"required"`
}

// LocalChangePasswordRequest is the body of POST /api/v1/auth/change-password.
type LocalChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword" binding:"required"`
	NewPassword     string `json:"newPassword" binding:"required"`
}

// LocalLoginRequest is the body of POST /api/v1/auth/login.
type LocalLoginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
	ClientIP string `json:"-"`
}

// CreateUserWithActivationRequest represents the request to create a new user with activation
type CreateUserWithActivationRequest struct {
	Email     string `json:"email" binding:"required,email"`
	FirstName string `json:"firstName" binding:"required"`
	LastName  string `json:"lastName" binding:"required"`
}
