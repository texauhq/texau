package consumer

import (
	"context"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

type recordingEmailProvider struct{ body string }

func (r *recordingEmailProvider) SendEmail(_ context.Context, _ []string, _ string, body string) error {
	r.body = body
	return nil
}

func TestNotificationHandler_LogoHotlink(t *testing.T) {
	const page = `<img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/texau_v3_logo.png"><img src="https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/master-logo_main_outlined.png">`

	cases := []struct {
		name        string
		features    edition.Features
		frontendURL string
		wantLogo    bool
	}{
		{"self-hosted uses the web app logo", edition.Defaults(edition.OSS), "https://texau.example.com/", true},
		{"self-hosted without a frontend URL keeps the link", edition.Defaults(edition.OSS), "", false},
		{"hosted keeps the hosted logo", edition.Defaults(edition.Hosted), "https://app.texau.com", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingEmailProvider{}
			h := NewNotificationHandler(rec, nil, nil, nil, tc.frontendURL, nil, nil, &entities.Config{Features: tc.features})
			if err := h.emailProvider.SendEmail(context.Background(), []string{"a@b.c"}, "subject", page); err != nil {
				t.Fatal(err)
			}
			if tc.wantLogo {
				if strings.Contains(rec.body, "texau-v3-public-assets") {
					t.Fatalf("hosted bucket link left in body: %s", rec.body)
				}
				if got := strings.Count(rec.body, "https://texau.example.com/assets/brand/logo.png"); got != 2 {
					t.Fatalf("logo URL appears %d times, want 2: %s", got, rec.body)
				}
				return
			}
			if rec.body != page {
				t.Fatalf("body changed: %s", rec.body)
			}
		})
	}
}

func TestHandleAccessGranted_WelcomeLinkFallsBackToFrontendURL(t *testing.T) {
	cases := []struct {
		name string
		cfg  entities.Config
		want string
	}{
		{"app URL set", entities.Config{AppURL: "https://app.example.com/"}, `href="https://app.example.com/"`},
		{"app URL empty", entities.Config{}, `href="https://web.example.com/"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingEmailProvider{}
			cfg := tc.cfg
			cfg.Features = edition.Defaults(edition.Hosted)
			h := NewNotificationHandler(rec, nil, nil, newTestLogger(), "https://web.example.com", nil, nil, &cfg)
			if err := h.HandleAccessGranted(context.Background(), &NotificationPayload{RecipientIDs: []string{"a@b.c"}}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(rec.body, tc.want) {
				t.Fatalf("welcome link %s not in body", tc.want)
			}
			if strings.Contains(rec.body, "{{WELCOME_URL}}") {
				t.Fatal("placeholder left in body")
			}
		})
	}
}
