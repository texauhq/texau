package responses

// LocalAuthUser is the user object on a local signup or login response.
type LocalAuthUser struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// LocalAuthResponse is the contract body for POST /auth/signup and /auth/login.
type LocalAuthResponse struct {
	Token     string        `json:"token"`
	ExpiresAt string        `json:"expiresAt"`
	User      LocalAuthUser `json:"user"`
}
