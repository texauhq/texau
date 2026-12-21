package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type updateMeService struct {
	services.Service
	first, last string
	onboarded   bool
	answers     map[string]interface{}
	tracked     int
}

func (s *updateMeService) UpdateUser(_ context.Context, _, first, last string, onboarded bool, answers map[string]interface{}) error {
	s.first, s.last, s.onboarded, s.answers = first, last, onboarded, answers
	return nil
}

func (s *updateMeService) TrackOnboardingCompleted(context.Context, string, map[string]interface{}) error {
	s.tracked++
	return nil
}

func TestUpdateMe_Names(t *testing.T) {
	for _, tc := range []struct {
		name, storedFirst, storedLast, body, wantFirst, wantLast string
	}{
		{"nameless user finishes onboarding", "", "", `{"isOnboarded":true,"onboardingAnswers":{"version":1,"skipped":true}}`, "", ""},
		{"stored names are kept", "Ann", "Lee", `{"isOnboarded":true,"firstName":""}`, "Ann", "Lee"},
		{"one name is enough", "", "", `{"isOnboarded":true,"firstName":"Ann"}`, "Ann", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &updateMeService{}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPut, "/users/me", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("user_id", "user-1")
			c.Set("first_name", tc.storedFirst)
			c.Set("last_name", tc.storedLast)

			(&handler{service: svc}).UpdateMe(c)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, tc.wantFirst, svc.first)
			assert.Equal(t, tc.wantLast, svc.last)
			assert.True(t, svc.onboarded)
			assert.Equal(t, 1, svc.tracked)
		})
	}
}

// User.settings holds flags the server owns, so the body has no way to write it.
func TestUpdateMe_SettingsAreIgnored(t *testing.T) {
	svc := &updateMeService{}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPut, "/users/me", strings.NewReader(`{"firstName":"Ann","settings":{"_emailFree":false}}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", "user-1")

	(&handler{service: svc}).UpdateMe(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "Ann", svc.first)
	assert.Nil(t, svc.answers)
	assert.NotContains(t, rec.Body.String(), "_emailFree")
}
