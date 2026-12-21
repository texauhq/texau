package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// localAuthHandlerService records the calls the local auth handlers make.
// The embedded interface is nil: any other method panics.
type localAuthHandlerService struct {
	services.Service
	signupErr error
	logoutErr error
	logoutTok string
}

func (m *localAuthHandlerService) LocalSignup(ctx context.Context, req *requests.LocalSignupRequest) (*responses.LocalAuthResponse, error) {
	return nil, m.signupErr
}

func (m *localAuthHandlerService) LocalLogout(ctx context.Context, token string) error {
	m.logoutTok = token
	return m.logoutErr
}

func (m *localAuthHandlerService) LocalChangePassword(ctx context.Context, userID, currentPassword, newPassword string) (*responses.LocalAuthResponse, error) {
	return &responses.LocalAuthResponse{Token: "fresh-token", ExpiresAt: "2030-01-02T03:04:05Z"}, nil
}

func newLocalAuthHandler(svc services.Service) *handler {
	base := logrus.New()
	base.SetOutput(io.Discard)
	return &handler{service: svc, logger: &clients.Logger{Logger: base}}
}

func TestLocalSignupHandler_ErrorBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	msg := "An account with this email already exists"
	h := newLocalAuthHandler(&localAuthHandlerService{
		signupErr: backendErrors.NewDomainError(backendErrors.CodeEmailTaken, msg, http.StatusConflict, nil),
	})

	body := `{"email":"a@x.io","password":"correct horse","name":"Ada"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = req

	h.LocalSignup(ctx)

	assert.Equal(t, http.StatusConflict, w.Code)
	var got map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, false, got["success"])
	assert.Equal(t, msg, got["error"])
	assert.Equal(t, msg, got["message"])
	assert.Equal(t, "EMAIL_TAKEN", got["code"])
}

func TestLocalLogoutHandler_OK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &localAuthHandlerService{}
	h := newLocalAuthHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = req

	h.LocalLogout(ctx)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"ok":true}`, w.Body.String())
	assert.Equal(t, "test-token", svc.logoutTok)
}

func TestLocalChangePasswordHandler_ReturnsFreshSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newLocalAuthHandler(&localAuthHandlerService{})

	body := `{"currentPassword":"old-password-123","newPassword":"new-password-123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = req

	h.LocalChangePassword(ctx)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"ok":true,"token":"fresh-token","expiresAt":"2030-01-02T03:04:05Z"}`, w.Body.String())
}
