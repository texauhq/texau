package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func newClerkSignupService(t *testing.T) (*service, *localAuthRepo, *clerkStub) {
	t.Helper()
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)
	svc.config = &entities.Config{Features: edition.Defaults(edition.Hosted)}
	clerk := newClerkStub(t)
	clerk.attach(svc)
	return svc, repo, clerk
}

func TestAuthWithClerk_ErrorCodes(t *testing.T) {
	cases := []struct {
		name         string
		verification string
		emailable    http.HandlerFunc
		token        string // "" signs a good one
		keysDown     bool
		clerkID      string
		code         string
		status       int
	}{
		{name: "unverified address", verification: "unverified", clerkID: "ck_1", code: "EMAIL_NOT_VERIFIED", status: 403},
		{name: "disposable address", verification: "verified", clerkID: "ck_1", emailable: emailableVerdict(`{"state":"deliverable","disposable":true,"free":false}`), code: "DISPOSABLE_EMAIL", status: 403},
		{name: "clerk api down", verification: "verified", clerkID: "ck_unknown", code: "SERVICE_UNAVAILABLE", status: 503},
		{name: "clerk keys down", verification: "verified", clerkID: "ck_1", keysDown: true, code: "SERVICE_UNAVAILABLE", status: 503},
		{name: "bad token", verification: "verified", token: "nonsense", code: "UNAUTHORIZED", status: 401},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, clerk := newClerkSignupService(t)
			clerk.put("ck_1", "ann@acme.com", "Ann", "Lee", tc.verification)
			if tc.emailable != nil {
				emailable(t, svc, tc.emailable)
			}
			token := tc.token
			if token == "" {
				token = signClerkToken(t, clerkTestKey(), "kid", svc.config.ClerkIssuer, tc.clerkID)
			}
			if tc.keysDown {
				clerk.jwks.Close()
			}

			_, err := svc.AuthWithClerk(context.Background(), token, "", "")
			requireCode(t, fmt.Errorf("handler: %w", err), tc.code, tc.status)
			assert.Empty(t, repo.created)
			for _, call := range clerk.calls {
				assert.NotContains(t, call, http.MethodDelete, "the Clerk account must be kept")
			}
		})
	}
}

// Clerk has just verified the address with a code, so "undeliverable" proves nothing. An answer
// without the flags, or an error status, is no verdict at all.
func TestAuthWithClerk_OnlyDisposableBlocks(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"undeliverable": emailableVerdict(`{"state":"undeliverable","disposable":false,"free":false}`),
		"no flags":      emailableVerdict(`{"message":"Your request is taking longer than normal"}`),
		"error status":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusPaymentRequired) },
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, clerk := newClerkSignupService(t)
			emailable(t, svc, handler)
			clerk.put("ck_1", "Ann@Acme.com", "Ann", "Lee", "verified")
			_, err := svc.AuthWithClerk(context.Background(), signClerkToken(t, clerkTestKey(), "kid", svc.config.ClerkIssuer, "ck_1"), "", "")
			require.NoError(t, err)
			require.Len(t, repo.created, 1)
			assert.Equal(t, "ann@acme.com", repo.created[0].Email)
		})
	}
}

func TestCheckEmail_Verdict(t *testing.T) {
	svc, _, _ := newClerkSignupService(t)
	emailable(t, svc, emailableVerdict(`{"state":"deliverable","disposable":false,"free":true}`))
	verdict, err := svc.checkEmail(context.Background(), "a@isp.tld")
	require.NoError(t, err)
	assert.Equal(t, emailVerdict{free: true}, *verdict)

	emailable(t, svc, emailableVerdict(`{"state":"deliverable","disposable":false}`))
	verdict, err = svc.checkEmail(context.Background(), "a@isp.tld")
	require.Error(t, err, "a missing free flag must not read as a company")
	assert.Nil(t, verdict)
}

func TestTrackOnboardingCompleted_SetsPersonProperties(t *testing.T) {
	svc, _, _ := newClerkSignupService(t)
	ph := &recordingPostHog{}
	svc.postHogClient = ph
	svc.repo = &bootstrapTestRepo{user: &models.User{ID: "user-1"}}

	require.NoError(t, svc.TrackOnboardingCompleted(context.Background(), "user-1", map[string]interface{}{
		"version": 1, "role": "revops_gtm", "teamSize": "11_50", "goals": []string{"import_list"},
	}))
	require.NoError(t, svc.TrackOnboardingCompleted(context.Background(), "user-1", map[string]interface{}{"version": 1, "skipped": true}))

	events := ph.named("Onboarding Completed")
	require.Len(t, events, 2)
	assert.True(t, events[0].ShouldIdentify)
	assert.Equal(t, map[string]interface{}{"role": "revops_gtm", "team_size": "11_50", "goals": []string{"import_list"}}, events[0].IdentifyProperties)
	assert.Equal(t, map[string]interface{}{"onboarding_skipped": true}, events[1].IdentifyProperties)
}
