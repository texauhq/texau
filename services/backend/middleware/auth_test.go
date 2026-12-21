package middleware

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// newAuthTestMiddleware wires the auth middleware against a mock repository. The
// config deliberately carries the example JWT secret so a forged token is signed
// with exactly the key a misconfigured deployment would be using.
func newAuthTestMiddleware(t *testing.T, repo *mocks.RepositoryManager) *Auth {
	t.Helper()

	config := &entities.Config{
		AppEnv:      "production",
		LogLevel:    "error",
		JWTSecret:   "your-secret-key",
		ClerkIssuer: "https://legit.clerk.accounts.dev",
	}
	logger := clients.NewLogger(config)
	svc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil)

	return NewAuth(svc, repo, logger, config)
}

// forgedHS256Token mints the token an attacker can build offline: HS256, an
// admin role claim, no expiry and no issuer.
func forgedHS256Token(t *testing.T, secret string) string {
	t.Helper()

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id":         "u1",
		"email":           "attacker@example.com",
		"organization_id": "org-victim",
		"role":            "admin",
	})
	signed, err := token.SignedString([]byte(secret))
	require.NoError(t, err)

	return signed
}

// A self-signed HS256 token must not authenticate at all: only Clerk issues
// session tokens for this API.
func TestHandlerRejectsSelfSignedHS256Token(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByID", mock.Anything, mock.Anything).
		Return(&models.User{ID: "u1", Role: "member"}, nil).Maybe()
	repo.On("GetUserByClerkID", mock.Anything, mock.Anything).
		Return(nil, nil).Maybe()

	auth := newAuthTestMiddleware(t, repo)

	router := gin.New()
	router.GET("/api/v1/admin/users", auth.Handler(), auth.RequireAdmin(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+forgedHS256Token(t, "your-secret-key"))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code, "a self-signed HS256 token must never authenticate")
}

// RequireAdmin must take the role from the database row, never from whatever the
// auth layer left in the request context.
func TestRequireAdminReadsRoleFromDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByID", mock.Anything, "u1").
		Return(&models.User{ID: "u1", Role: "member"}, nil).Once()

	auth := newAuthTestMiddleware(t, repo)

	router := gin.New()
	router.GET("/api/v1/admin/users", func(c *gin.Context) {
		c.Set("user_id", "u1")
		c.Set("user_role", "admin")
		c.Next()
	}, auth.RequireAdmin(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code, "a non-admin row must not reach an admin route")
	repo.AssertNumberOfCalls(t, "GetUserByID", 1)
}

const localAuthTestSecret = "0123456789abcdef0123456789abcdef"

func newAuthTestMiddlewareWithFeatures(t *testing.T, repo *mocks.RepositoryManager, features edition.Features) *Auth {
	t.Helper()

	config := &entities.Config{
		AppEnv:      "production",
		LogLevel:    "error",
		JWTSecret:   localAuthTestSecret,
		ClerkIssuer: "https://legit.clerk.accounts.dev",
		Features:    features,
	}
	logger := clients.NewLogger(config)
	svc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, emptyRevocationRedis{}, nil, nil, nil)

	return NewAuth(svc, repo, logger, config)
}

// emptyRevocationRedis is a healthy revocation store with nothing revoked.
type emptyRevocationRedis struct{ clients.RedisClient }

func (emptyRevocationRedis) Exists(context.Context, ...string) (int64, error) { return 0, nil }

func (emptyRevocationRedis) Get(context.Context, string) (string, error) { return "", nil }

func serveWithToken(t *testing.T, auth *Auth, token string) (*httptest.ResponseRecorder, gin.H) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	got := gin.H{}
	router := gin.New()
	router.GET("/me", auth.Handler(), func(c *gin.Context) {
		got["user_id"], _ = c.Get("user_id")
		got["user_role"], _ = c.Get("user_role")
		got["user_email"], _ = c.Get("user_email")
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	return rec, got
}

func TestHandler_LocalMode_AcceptsLocalToken(t *testing.T) {
	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByID", mock.Anything, "u1").
		Return(&models.User{ID: "u1", Role: "admin", Email: "a@x.io"}, nil)
	auth := newAuthTestMiddlewareWithFeatures(t, repo, edition.Defaults(edition.OSS))

	token, _, err := localauth.IssueToken(localAuthTestSecret, "u1", time.Now())
	require.NoError(t, err)

	rec, got := serveWithToken(t, auth, token)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "u1", got["user_id"])
	assert.Equal(t, "admin", got["user_role"])
	assert.Equal(t, "a@x.io", got["user_email"])
}

func TestHandler_LocalMode_RejectsClerkStyleToken(t *testing.T) {
	repo := &mocks.RepositoryManager{}
	auth := newAuthTestMiddlewareWithFeatures(t, repo, edition.Defaults(edition.OSS))

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "u1", "iss": "https://legit.clerk.accounts.dev", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(key)
	require.NoError(t, err)

	rec, _ := serveWithToken(t, auth, token)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestHandler_LocalMode_RejectsMissingUser(t *testing.T) {
	token, _, err := localauth.IssueToken(localAuthTestSecret, "u1", time.Now())
	require.NoError(t, err)

	t.Run("nil user", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetUserByID", mock.Anything, "u1").Return(nil, nil)
		auth := newAuthTestMiddlewareWithFeatures(t, repo, edition.Defaults(edition.OSS))
		rec, _ := serveWithToken(t, auth, token)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
	t.Run("db error", func(t *testing.T) {
		repo := &mocks.RepositoryManager{}
		repo.On("GetUserByID", mock.Anything, "u1").Return(nil, assert.AnError)
		auth := newAuthTestMiddlewareWithFeatures(t, repo, edition.Defaults(edition.OSS))
		rec, _ := serveWithToken(t, auth, token)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestHandler_LocalMode_RejectsDeletedUser(t *testing.T) {
	deleted := time.Now()
	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByID", mock.Anything, "u1").
		Return(&models.User{ID: "u1", Role: "admin", DeletedAt: &deleted}, nil)
	auth := newAuthTestMiddlewareWithFeatures(t, repo, edition.Defaults(edition.OSS))

	token, _, err := localauth.IssueToken(localAuthTestSecret, "u1", time.Now())
	require.NoError(t, err)

	rec, _ := serveWithToken(t, auth, token)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// Hosted Clerk sign-in must also reject soft-deleted users so revoked accounts
// cannot continue using unexpired JWTs.
func TestHandler_ClerkMode_RejectsSoftDeletedUser(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(services.JWKS{Keys: []services.JWK{{
			Kid: "clerk-kid",
			Kty: "RSA",
			Use: "sig",
			N:   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	jwks := httptest.NewServer(mux)
	t.Cleanup(jwks.Close)

	deleted := time.Now()
	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByClerkID", mock.Anything, "user_clerk").
		Return(&models.User{ID: "u1", Role: "admin", Email: "a@x.io", DeletedAt: &deleted}, nil)

	config := &entities.Config{
		AppEnv:      "production",
		LogLevel:    "error",
		JWTSecret:   localAuthTestSecret,
		ClerkIssuer: jwks.URL,
		Features:    edition.Defaults(edition.Hosted),
	}
	logger := clients.NewLogger(config)
	svc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	auth := NewAuth(svc, repo, logger, config)

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, &services.ClerkTokenClaims{
		Sub: "user_clerk",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    jwks.URL,
			Subject:   "user_clerk",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	})
	token.Header["kid"] = "clerk-kid"
	signed, err := token.SignedString(key)
	require.NoError(t, err)

	rec, _ := serveWithToken(t, auth, signed)

	assert.Equal(t, http.StatusUnauthorized, rec.Code, "hosted Clerk sign-in must reject a soft-deleted user")
	repo.AssertCalled(t, "GetUserByClerkID", mock.Anything, "user_clerk")
}

func TestHandler_ClerkMode_RejectsLocalToken(t *testing.T) {
	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByClerkID", mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	repo.On("GetUserByID", mock.Anything, mock.Anything).
		Return(&models.User{ID: "u1", Role: "admin"}, nil).Maybe()
	auth := newAuthTestMiddlewareWithFeatures(t, repo, edition.Defaults(edition.Hosted))

	token, _, err := localauth.IssueToken(localAuthTestSecret, "u1", time.Now())
	require.NoError(t, err)

	rec, _ := serveWithToken(t, auth, token)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestHandler_LocalMode_UnverifiedEmailGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	unverified := &models.User{ID: "u1", Email: "a@x.io"}
	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByID", mock.Anything, "u1").Return(unverified, nil)
	auth := newAuthTestMiddlewareWithFeatures(t, repo, edition.Defaults(edition.OSS))
	token, _, err := localauth.IssueToken(localAuthTestSecret, "u1", time.Now())
	require.NoError(t, err)

	router := gin.New()
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	router.GET("/api/v1/workspaces", auth.Handler(), ok)
	router.GET("/api/v1/users/me", auth.Handler(), ok)
	call := func(path string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	// Email off: unverified users work as before.
	assert.Equal(t, http.StatusOK, call("/api/v1/workspaces"))

	// Email on: blocked except for reading themselves.
	auth.config.EmailProvider = "smtp"
	auth.config.SMTPHost = "smtp.example.com"
	auth.config.SMTPFrom = "noreply@example.com"
	assert.Equal(t, http.StatusForbidden, call("/api/v1/workspaces"))
	assert.Equal(t, http.StatusOK, call("/api/v1/users/me"))

	// Verified: open again.
	now := time.Now()
	unverified.EmailVerifiedAt = &now
	assert.Equal(t, http.StatusOK, call("/api/v1/workspaces"))
}

// APP_ENV=local must not skip authentication: a request without a token is rejected.
func TestHandlerLocalAppEnvDoesNotBypassAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	config := &entities.Config{AppEnv: "local", LogLevel: "error", JWTSecret: "test-secret-key"}
	logger := clients.NewLogger(config)
	auth := NewAuth(nil, &mocks.RepositoryManager{}, logger, config)

	router := gin.New()
	router.GET("/protected", auth.Handler(), func(c *gin.Context) { c.Status(http.StatusOK) })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// A valid local token is refused with 503 while the revocation store cannot be read.
func TestHandlerLocalTokenRejectedWhenRevocationStoreUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)

	config := &entities.Config{
		AppEnv:    "production",
		LogLevel:  "error",
		JWTSecret: "test-secret-key",
		Features:  edition.Defaults(edition.OSS),
	}
	logger := clients.NewLogger(config)
	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByID", mock.Anything, "u1").Return(&models.User{ID: "u1"}, nil).Maybe()
	svc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil)
	auth := NewAuth(svc, repo, logger, config)

	token, _, err := localauth.IssueToken(config.JWTSecret, "u1", time.Now())
	require.NoError(t, err)

	router := gin.New()
	router.GET("/protected", auth.Handler(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}
