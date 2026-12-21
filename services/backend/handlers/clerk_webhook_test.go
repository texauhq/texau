package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// clerkWebhookServiceMock records how often the unauthenticated webhook route reached the
// service layer. The embedded interface is nil: any other method panics instead of
// silently returning a zero value.
type clerkWebhookServiceMock struct {
	services.Service

	calls     int
	eventType string
}

func (m *clerkWebhookServiceMock) HandleClerkWebhook(ctx context.Context, eventType string, data map[string]interface{}) error {
	m.calls++
	m.eventType = eventType
	return nil
}

// clerkWebhookTestSecret is a Svix-style signing secret: the "whsec_" prefix followed by
// the base64 of the HMAC key.
const clerkWebhookTestSecret = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"

// signClerkWebhook builds the Svix headers Clerk sends: the message id, the unix
// timestamp and the versioned base64 HMAC-SHA256 over "{id}.{timestamp}.{body}".
func signClerkWebhook(t *testing.T, secret, msgID string, timestamp time.Time, body []byte) map[string]string {
	t.Helper()

	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		t.Fatalf("decode signing secret: %v", err)
	}

	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s.%d.%s", msgID, timestamp.Unix(), body)

	return map[string]string{
		"svix-id":        msgID,
		"svix-timestamp": strconv.FormatInt(timestamp.Unix(), 10),
		"svix-signature": "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	}
}

// newClerkWebhookRouter wires only the webhook route, exactly as router.go registers it:
// inside the auth group, with no authentication middleware in front of it.
func newClerkWebhookRouter(secret string, svc services.Service) *gin.Engine {
	gin.SetMode(gin.TestMode)

	lr := logrus.New()
	lr.SetOutput(discardWriter{})

	h := &handler{
		service: svc,
		logger:  &clients.Logger{Logger: lr},
		config:  &entities.Config{ClerkWebhookSecret: secret},
	}

	router := gin.New()
	router.POST("/api/v1/auth/clerk/webhook", h.ClerkWebhook)
	return router
}

func postClerkWebhook(router *gin.Engine, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/clerk/webhook", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestClerkWebhookRejectsUnsignedRequest(t *testing.T) {
	svc := &clerkWebhookServiceMock{}
	router := newClerkWebhookRouter(clerkWebhookTestSecret, svc)

	body := []byte(`{"type":"user.deleted","data":{"id":"user_victim"}}`)
	w := postClerkWebhook(router, body, nil)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("unsigned webhook: expected status %d, got %d (body %s)", http.StatusUnauthorized, w.Code, w.Body.String())
	}
	if svc.calls != 0 {
		t.Errorf("unsigned webhook reached the service layer: %d calls (event %q)", svc.calls, svc.eventType)
	}
}

func TestClerkWebhookRejectsWrongSignature(t *testing.T) {
	svc := &clerkWebhookServiceMock{}
	router := newClerkWebhookRouter(clerkWebhookTestSecret, svc)

	body := []byte(`{"type":"user.deleted","data":{"id":"user_victim"}}`)
	headers := signClerkWebhook(t, "whsec_dGhpcyBpcyBub3QgdGhlIHJlYWwga2V5", "msg_1", time.Now(), body)
	w := postClerkWebhook(router, body, headers)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("wrongly signed webhook: expected status %d, got %d (body %s)", http.StatusUnauthorized, w.Code, w.Body.String())
	}
	if svc.calls != 0 {
		t.Errorf("wrongly signed webhook reached the service layer: %d calls (event %q)", svc.calls, svc.eventType)
	}
}

func TestClerkWebhookRejectsReplayedSignature(t *testing.T) {
	svc := &clerkWebhookServiceMock{}
	router := newClerkWebhookRouter(clerkWebhookTestSecret, svc)

	body := []byte(`{"type":"user.deleted","data":{"id":"user_victim"}}`)
	headers := signClerkWebhook(t, clerkWebhookTestSecret, "msg_2", time.Now().Add(-30*time.Minute), body)
	w := postClerkWebhook(router, body, headers)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("replayed webhook: expected status %d, got %d (body %s)", http.StatusUnauthorized, w.Code, w.Body.String())
	}
	if svc.calls != 0 {
		t.Errorf("replayed webhook reached the service layer: %d calls (event %q)", svc.calls, svc.eventType)
	}
}

func TestClerkWebhookRejectsWhenSigningSecretMissing(t *testing.T) {
	svc := &clerkWebhookServiceMock{}
	router := newClerkWebhookRouter("", svc)

	// An empty secret decodes to an empty HMAC key, which anyone can sign with.
	body := []byte(`{"type":"user.deleted","data":{"id":"user_victim"}}`)
	headers := signClerkWebhook(t, "", "msg_3", time.Now(), body)
	w := postClerkWebhook(router, body, headers)

	if w.Code == http.StatusOK {
		t.Errorf("webhook accepted with no signing secret configured: status %d (body %s)", w.Code, w.Body.String())
	}
	if svc.calls != 0 {
		t.Errorf("webhook with no signing secret reached the service layer: %d calls (event %q)", svc.calls, svc.eventType)
	}
}

func TestClerkWebhookAcceptsValidSignature(t *testing.T) {
	svc := &clerkWebhookServiceMock{}
	router := newClerkWebhookRouter(clerkWebhookTestSecret, svc)

	body := []byte(`{"type":"user.updated","data":{"id":"user_victim","first_name":"Ada"}}`)
	headers := signClerkWebhook(t, clerkWebhookTestSecret, "msg_4", time.Now(), body)
	w := postClerkWebhook(router, body, headers)

	if w.Code != http.StatusOK {
		t.Fatalf("correctly signed webhook: expected status %d, got %d (body %s)", http.StatusOK, w.Code, w.Body.String())
	}
	if svc.calls != 1 {
		t.Fatalf("correctly signed webhook: expected 1 service call, got %d", svc.calls)
	}
	if svc.eventType != "user.updated" {
		t.Errorf("expected event type %q, got %q", "user.updated", svc.eventType)
	}
}
