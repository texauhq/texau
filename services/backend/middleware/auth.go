package middleware

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// Auth middleware
type Auth struct {
	service        services.Service
	repo           data.RepositoryManager
	logger         *clients.Logger
	config         *entities.Config
	agent          services.AgentAccessService // nil: every personal access token is refused
	trustedProxies []*net.IPNet
	inflight       agentInflight
}

// NewAuth creates a new auth middleware that refuses personal access tokens.
func NewAuth(service services.Service, repo data.RepositoryManager, logger *clients.Logger, config *entities.Config) *Auth {
	return NewAuthWithAgentAccess(service, repo, logger, config, nil)
}

// NewAuthWithAgentAccess creates the auth middleware with personal access token support. The
// tokens are still refused while AGENT_ACCESS_ENABLED is off.
func NewAuthWithAgentAccess(service services.Service, repo data.RepositoryManager, logger *clients.Logger, config *entities.Config, agent services.AgentAccessService) *Auth {
	return &Auth{
		service:        service,
		repo:           repo,
		logger:         logger,
		config:         config,
		agent:          agent,
		trustedProxies: parseTrustedProxies(config.TrustedProxies),
	}
}

// Handler returns the Gin auth middleware handler
func (a *Auth) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get token from Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
				Success: false,
				Error:   "Authorization header required",
				Code:    "UNAUTHORIZED",
			})
			return
		}

		// Extract token (Bearer <token>)
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
				Success: false,
				Error:   "Invalid authorization header format",
				Code:    "UNAUTHORIZED",
			})
			return
		}

		token := parts[1]

		// Personal access tokens take their own path and never reach JWT parsing.
		if strings.HasPrefix(token, services.PersonalTokenPrefix) {
			a.handleAgentToken(c, token)
			return
		}

		var user *models.User
		if a.config.Features.AuthProvider == edition.AuthProviderLocal {
			// Local edition: only backend-issued HS256 tokens are accepted
			userID, err := a.service.VerifyLocalToken(c.Request.Context(), token)
			if err != nil {
				if errors.Is(err, services.ErrSessionCheckUnavailable) {
					a.logger.WithError(c.Request.Context(), err).Error("Session revocation check unavailable, rejecting request")
					c.AbortWithStatusJSON(http.StatusServiceUnavailable, responses.ErrorResponse{
						Success: false,
						Error:   "Sign-in is temporarily unavailable",
						Code:    "SERVICE_UNAVAILABLE",
					})
					return
				}
				a.logger.WithError(c.Request.Context(), err).Warn("Invalid token")
				a.abortUnauthorized(c, "Invalid or expired token")
				return
			}
			var dbErr error
			user, dbErr = a.repo.GetUserByID(c.Request.Context(), userID)
			if dbErr != nil || user == nil {
				a.logger.WithError(c.Request.Context(), dbErr).Warn("User not found for local token")
				a.abortUnauthorized(c, "User not found")
				return
			}
			if user.DeletedAt != nil || user.Status == "SUSPENDED" {
				a.abortUnauthorized(c, "User not found")
				return
			}
			// With email set up, an unverified user may only read itself, resend the link, or sign out.
			if a.config.EmailConfigured() && user.EmailVerifiedAt == nil && !unverifiedAllowed[c.Request.Method+" "+c.FullPath()] {
				c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
					Success: false,
					Error:   "Verify your email to continue",
					Code:    "EMAIL_NOT_VERIFIED",
				})
				return
			}
		} else {
			// Clerk is the only issuer of session tokens for this API
			clerkUserID, err := a.service.VerifyClerkToken(c.Request.Context(), token)
			if err != nil {
				a.logger.WithError(c.Request.Context(), err).Warn("Invalid token")
				a.abortUnauthorized(c, "Invalid or expired token")
				return
			}

			// Get user by Clerk ID from database
			var dbErr error
			user, dbErr = a.repo.GetUserByClerkID(c.Request.Context(), clerkUserID)
			if dbErr != nil || user == nil {
				a.logger.WithError(c.Request.Context(), dbErr).Warn("User not found for Clerk ID")
				a.abortUnauthorized(c, "User not found")
				return
			}
			if user.DeletedAt != nil || user.Status == "SUSPENDED" {
				a.abortUnauthorized(c, "User not found")
				return
			}
		}

		// Validate user ID is not empty
		if user.ID == "" {
			a.logger.WithContext(c.Request.Context()).Error("User ID is empty after authentication")
			c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
				Success: false,
				Error:   "Invalid token: user ID is empty",
				Code:    "UNAUTHORIZED",
			})
			return
		}

		// Set user in context
		setAuthenticatedUser(c, user.ID)
		c.Set("user_email", user.Email)
		c.Set("first_name", user.FirstName)
		c.Set("last_name", user.LastName)
		c.Set("is_onboarded", user.IsOnboarded)
		c.Set("user_role", user.Role)

		c.Next()
	}
}

// StreamSessionValid re-runs the token and user checks of Handler for a stream that has been
// open for a while. It reports false when the session ended or the user is gone or suspended.
// An unreadable revocation store keeps the stream (the next tick retries). Personal access
// tokens are not re-checked here; they are rejected on the next request.
func (a *Auth) StreamSessionValid(ctx context.Context, token string) bool {
	if strings.HasPrefix(token, services.PersonalTokenPrefix) {
		return true
	}
	var user *models.User
	if a.config.Features.AuthProvider == edition.AuthProviderLocal {
		userID, err := a.service.VerifyLocalToken(ctx, token)
		if err != nil {
			return errors.Is(err, services.ErrSessionCheckUnavailable)
		}
		user, err = a.repo.GetUserByID(ctx, userID)
		if err != nil {
			return true // database blip: keep the stream, the next tick retries
		}
	} else {
		clerkUserID, err := a.service.VerifyClerkToken(ctx, token)
		if err != nil {
			return false
		}
		user, err = a.repo.GetUserByClerkID(ctx, clerkUserID)
		if err != nil {
			return true
		}
	}
	return user != nil && user.DeletedAt == nil && user.Status != "SUSPENDED"
}

// unverifiedAllowed are the routes an unverified local user can still call.
var unverifiedAllowed = map[string]bool{
	"GET /api/v1/users/me":            true,
	"POST /api/v1/auth/verify/resend": true,
	"POST /api/v1/auth/logout":        true,
}

func (a *Auth) abortUnauthorized(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
		Success: false,
		Error:   msg,
		Code:    "UNAUTHORIZED",
	})
}

// RequireAdmin returns a middleware handler that requires admin role
func (a *Auth) RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get user ID from context (set by auth middleware)
		userID, exists := c.Get("user_id")
		if !exists || userID == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
				Success: false,
				Error:   "Unauthorized",
				Code:    "UNAUTHORIZED",
			})
			return
		}

		// The role always comes from the database row, never from the request context
		user, err := a.repo.GetUserByID(c.Request.Context(), userID.(string))
		if err != nil || user == nil || user.DeletedAt != nil || user.Status == "SUSPENDED" {
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false,
				Error:   "Forbidden",
				Code:    "FORBIDDEN",
			})
			return
		}

		if !user.IsPlatformAdmin() {
			a.logger.WithContext(c.Request.Context()).Warn("User is not an admin")
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false,
				Error:   "You don't have permission to access this resource.",
				Code:    "FORBIDDEN",
			})
			return
		}

		c.Next()
	}
}
