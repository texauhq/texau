package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// adminUserAuthService records what the admin account-recovery handlers pass on.
// The embedded interface is nil: any other method panics.
type adminUserAuthService struct {
	services.Service
	calls    int
	userID   string
	password string
	email    string
	err      error
}

func (m *adminUserAuthService) AdminResetUserPassword(ctx context.Context, userID, password string) (*responses.AdminResetPasswordResponse, error) {
	m.calls++
	m.userID, m.password = userID, password
	if m.err != nil {
		return nil, m.err
	}
	method := responses.AdminPasswordResetSet
	if password == "" {
		method = responses.AdminPasswordResetEmailSent
	}
	return &responses.AdminResetPasswordResponse{UserID: userID, Method: method}, nil
}

func (m *adminUserAuthService) AdminChangeUserEmail(ctx context.Context, userID, email string) (*responses.AdminChangeEmailResponse, error) {
	m.calls++
	m.userID, m.email = userID, email
	if m.err != nil {
		return nil, m.err
	}
	return &responses.AdminChangeEmailResponse{UserID: userID, Email: email, PreviousEmail: "old@example.com", EmailVerified: true}, nil
}

func serveAdminUserAuth(t *testing.T, svc services.Service, method, path, route, body string, fn func(h *handler) gin.HandlerFunc) (*httptest.ResponseRecorder, map[string]interface{}) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := newLocalAuthHandler(svc)
	r := gin.New()
	r.Handle(method, route, func(c *gin.Context) { c.Set("user_id", "admin-1") }, fn(h))

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	out := map[string]interface{}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

const resetRoute = "/api/v1/admin/users/:userId/reset-password"
const emailRoute = "/api/v1/admin/users/:userId/email"

func resetHandler(h *handler) gin.HandlerFunc { return h.AdminResetUserPassword }
func emailHandler(h *handler) gin.HandlerFunc { return h.AdminChangeUserEmail }

func TestAdminResetUserPasswordHandler_WithPassword(t *testing.T) {
	svc := &adminUserAuthService{}
	rec, out := serveAdminUserAuth(t, svc, http.MethodPost, "/api/v1/admin/users/u1/reset-password", resetRoute,
		`{"password":"new-password-123"}`, resetHandler)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "u1", svc.userID)
	assert.Equal(t, "new-password-123", svc.password)
	data := out["data"].(map[string]interface{})
	assert.Equal(t, responses.AdminPasswordResetSet, data["method"])
	assert.NotContains(t, rec.Body.String(), "new-password-123", "the password is never echoed back")
}

func TestAdminResetUserPasswordHandler_EmptyBodySendsLink(t *testing.T) {
	svc := &adminUserAuthService{}
	rec, out := serveAdminUserAuth(t, svc, http.MethodPost, "/api/v1/admin/users/u1/reset-password", resetRoute, "", resetHandler)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, 1, svc.calls)
	assert.Empty(t, svc.password)
	assert.Equal(t, responses.AdminPasswordResetEmailSent, out["data"].(map[string]interface{})["method"])
}

func TestAdminResetUserPasswordHandler_MalformedBody(t *testing.T) {
	svc := &adminUserAuthService{}
	rec, _ := serveAdminUserAuth(t, svc, http.MethodPost, "/api/v1/admin/users/u1/reset-password", resetRoute, `{"password":`, resetHandler)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Zero(t, svc.calls)
}

func TestAdminResetUserPasswordHandler_ServiceErrorStatus(t *testing.T) {
	svc := &adminUserAuthService{err: backendErrors.NewDomainError(backendErrors.CodeNotFound, "User not found", http.StatusNotFound, nil)}
	rec, out := serveAdminUserAuth(t, svc, http.MethodPost, "/api/v1/admin/users/nope/reset-password", resetRoute,
		`{"password":"new-password-123"}`, resetHandler)

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "User not found", out["message"])
	assert.Equal(t, string(backendErrors.CodeNotFound), out["code"])
}

func TestAdminChangeUserEmailHandler_Success(t *testing.T) {
	svc := &adminUserAuthService{}
	rec, out := serveAdminUserAuth(t, svc, http.MethodPatch, "/api/v1/admin/users/u1/email", emailRoute,
		`{"email":"new@example.com"}`, emailHandler)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "u1", svc.userID)
	assert.Equal(t, "new@example.com", svc.email)
	data := out["data"].(map[string]interface{})
	assert.Equal(t, "new@example.com", data["email"])
	assert.Equal(t, "old@example.com", data["previousEmail"])
	assert.Equal(t, true, data["emailVerified"])
}

func TestAdminChangeUserEmailHandler_MissingEmail(t *testing.T) {
	for _, body := range []string{"", `{}`, `{"email":""}`} {
		svc := &adminUserAuthService{}
		rec, _ := serveAdminUserAuth(t, svc, http.MethodPatch, "/api/v1/admin/users/u1/email", emailRoute, body, emailHandler)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body %q", body)
		assert.Zero(t, svc.calls, "body %q", body)
	}
}

func TestAdminChangeUserEmailHandler_Conflict(t *testing.T) {
	svc := &adminUserAuthService{err: backendErrors.NewDomainError(backendErrors.CodeEmailTaken, "Another account already uses this email", http.StatusConflict, nil)}
	rec, out := serveAdminUserAuth(t, svc, http.MethodPatch, "/api/v1/admin/users/u1/email", emailRoute,
		`{"email":"taken@example.com"}`, emailHandler)

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, string(backendErrors.CodeEmailTaken), out["code"])
}
