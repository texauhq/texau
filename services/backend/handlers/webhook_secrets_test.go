package handlers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type providerRedisMock struct {
	clients.RedisClient
	published  int
	pending    map[string]bool
	publishErr error
}

func (m *providerRedisMock) Set(ctx context.Context, key string, value string, ttl time.Duration) error {
	if m.pending == nil {
		m.pending = map[string]bool{}
	}
	m.pending[key] = true
	return nil
}

func (m *providerRedisMock) GetDel(ctx context.Context, key string) (string, error) {
	if m.pending[key] {
		delete(m.pending, key)
		return "1", nil
	}
	return "", nil
}

func (m *providerRedisMock) Publish(ctx context.Context, channel string, message string) error {
	if m.publishErr != nil {
		return m.publishErr
	}
	m.published++
	return nil
}

func newSecretTestHandler(cfg *entities.Config, svc services.Service, redis clients.RedisClient) *handler {
	gin.SetMode(gin.TestMode)
	lr := logrus.New()
	lr.SetOutput(discardWriter{})
	return &handler{service: svc, logger: &clients.Logger{Logger: lr}, config: cfg, redisClient: redis}
}

func TestProviderWebhookCallback_RejectsWhenSecretNotConfigured(t *testing.T) {
	redis := &providerRedisMock{}
	h := newSecretTestHandler(&entities.Config{}, nil, redis)
	router := gin.New()
	router.POST("/api/v1/providers/webhooks/:correlationId", h.ProviderWebhookCallback)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/providers/webhooks/7c9e6679-7425-40de-944b-e07fc1f90ae7", bytes.NewReader([]byte(`{}`)))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Zero(t, redis.published, "an unsigned callback must not reach the waiting run")
}

func TestGrowthBookWebhook_RejectsEmptyConfigKeyWrongKeyAndOversizedBody(t *testing.T) {
	post := func(cfg *entities.Config, body string, hdr map[string]string) int {
		h := newSecretTestHandler(cfg, nil, nil)
		r := gin.New()
		r.POST("/api/v1/feature-flag/webhook", h.GrowthBookWebhook)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/feature-flag/webhook", strings.NewReader(body))
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	cfg := &entities.Config{GrowthbookClientKey: "sdk-public-123", GrowthbookWebhookSecret: "whsec-1"}

	assert.Equal(t, http.StatusServiceUnavailable, post(&entities.Config{GrowthbookClientKey: "sdk-public-123"}, `{}`, map[string]string{"X-GrowthBook-ClientKey": "sdk-public-123"}))
	// the public SDK client key alone no longer authenticates
	assert.Equal(t, http.StatusUnauthorized, post(cfg, `{}`, map[string]string{"X-GrowthBook-ClientKey": "sdk-public-123"}))
	assert.Equal(t, http.StatusUnauthorized, post(cfg, `{}`, map[string]string{"X-GrowthBook-Signature": "deadbeef"}))
	assert.Equal(t, http.StatusRequestEntityTooLarge, post(cfg, strings.Repeat("a", (1<<20)+10), nil))

	mac := hmac.New(sha256.New, []byte("whsec-1"))
	mac.Write([]byte(`{}`))
	// valid signature passes auth (then stops at the unconfigured feature flag client)
	assert.Equal(t, http.StatusServiceUnavailable, post(cfg, `{}`, map[string]string{"X-GrowthBook-Signature": hex.EncodeToString(mac.Sum(nil))}))
}

func TestProviderWebhookCallback_SingleUseAndOnlyWhilePending(t *testing.T) {
	const id = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	cfg := &entities.Config{WebhookHMACSecret: "hmac-secret"}
	mac := hmac.New(sha256.New, []byte(cfg.WebhookHMACSecret))
	mac.Write([]byte(id))
	url := "/api/v1/providers/webhooks/" + id + "?sig=" + hex.EncodeToString(mac.Sum(nil))

	redis := &providerRedisMock{}
	h := newSecretTestHandler(cfg, nil, redis)
	router := gin.New()
	router.POST("/api/v1/providers/webhooks/:correlationId", h.ProviderWebhookCallback)
	call := func() int {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(`{}`))))
		return rec.Code
	}

	assert.Equal(t, http.StatusGone, call(), "valid signature without a waiting run is refused")
	assert.Zero(t, redis.published)

	redis.pending = map[string]bool{webhookCallbackPendingPrefix + id: true}
	assert.Equal(t, http.StatusOK, call())
	assert.Equal(t, http.StatusGone, call(), "second use of the same signed URL is refused")
	assert.Equal(t, 1, redis.published)
}

func TestHubSpotRequestURI_IgnoresForwardedHeaders(t *testing.T) {
	h := newSecretTestHandler(&entities.Config{BackendURL: "https://api.example.com/"}, nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/hubspot?a=1", nil)
	req.Header.Set("X-Forwarded-Host", "evil.test")
	req.Header.Set("X-Forwarded-Proto", "http")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = req
	assert.Equal(t, "https://api.example.com/webhooks/hubspot?a=1", h.buildExternalRequestURI(c))
}

func TestProviderWebhookCallback_FailedPublishRestoresMarker(t *testing.T) {
	const id = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	cfg := &entities.Config{WebhookHMACSecret: "hmac-secret"}
	mac := hmac.New(sha256.New, []byte(cfg.WebhookHMACSecret))
	mac.Write([]byte(id))
	redis := &providerRedisMock{pending: map[string]bool{webhookCallbackPendingPrefix + id: true}, publishErr: errors.New("redis down")}
	h := newSecretTestHandler(cfg, nil, redis)
	router := gin.New()
	router.POST("/p/:correlationId", h.ProviderWebhookCallback)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/p/"+id+"?sig="+hex.EncodeToString(mac.Sum(nil)), bytes.NewReader([]byte(`{}`))))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.True(t, redis.pending[webhookCallbackPendingPrefix+id], "provider retry must still be accepted")
}
