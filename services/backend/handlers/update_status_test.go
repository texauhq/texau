package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type updateStatusService struct {
	services.Service
	status services.UpdateStatus
	err    error
}

func (s *updateStatusService) GetUpdateStatus(context.Context) (services.UpdateStatus, error) {
	return s.status, s.err
}

func serveUpdateStatus(t *testing.T, svc *updateStatusService) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/update-status", nil)
	newLocalAuthHandler(svc).AdminGetUpdateStatus(ctx)
	return w
}

func TestAdminGetUpdateStatus_ReturnsStatus(t *testing.T) {
	w := serveUpdateStatus(t, &updateStatusService{status: services.UpdateStatus{Current: "0.2.0", Latest: "0.2.1", UpdateAvailable: true, Enabled: true}})

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "0.2.0", body["current"])
	assert.Equal(t, "0.2.1", body["latest"])
	assert.Equal(t, true, body["updateAvailable"])
	assert.Equal(t, true, body["enabled"])
}

func TestAdminGetUpdateStatus_ServiceErrorIs500(t *testing.T) {
	w := serveUpdateStatus(t, &updateStatusService{err: errors.New("redis down")})

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.NotContains(t, w.Body.String(), "redis down")
}
