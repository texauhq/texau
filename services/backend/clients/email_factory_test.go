package clients

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestNewEmailProvider_None(t *testing.T) {
	logger := NewLogger(&entities.Config{LogLevel: "debug"})
	var buf bytes.Buffer
	logger.SetOutput(&buf)

	p, err := NewEmailProvider(&entities.Config{EmailProvider: "none"}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*NoopEmailProvider); !ok {
		t.Fatalf("got %T, want *NoopEmailProvider", p)
	}
	recipients := []string{"a@b.c", "c@d.e"}
	if err := p.SendEmail(context.Background(), recipients, "subject", "body"); err != nil {
		t.Fatal(err)
	}
	logged := buf.String()
	if !strings.Contains(logged, "recipient_count") || !strings.Contains(logged, "2") {
		t.Fatalf("debug log missing recipient count: %s", logged)
	}
}

func TestNewEmailProvider_SMTP(t *testing.T) {
	p, err := NewEmailProvider(&entities.Config{EmailProvider: "smtp"}, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*SMTPClient); !ok {
		t.Fatalf("got %T, want *SMTPClient", p)
	}
}

func TestNewEmailProvider_SMTPUppercase(t *testing.T) {
	p, err := NewEmailProvider(&entities.Config{EmailProvider: "SMTP"}, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*SMTPClient); !ok {
		t.Fatalf("got %T, want *SMTPClient", p)
	}
}

func TestNewEmailProvider_DefaultIsCustomerIO(t *testing.T) {
	p, err := NewEmailProvider(&entities.Config{}, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*CustomerIOClient); !ok {
		t.Fatalf("got %T, want *CustomerIOClient", p)
	}
}

func TestLoadConfig_EmailProvider_OSSUnsetIsNone(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("EDITION", "oss")
	t.Setenv("EMAIL_PROVIDER", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EmailProvider != "none" {
		t.Fatalf("EmailProvider = %q, want none", cfg.EmailProvider)
	}
}

func TestLoadConfig_EmailProvider_OSSExplicitWins(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("EDITION", "oss")
	t.Setenv("EMAIL_PROVIDER", "smtp")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EmailProvider != "smtp" {
		t.Fatalf("EmailProvider = %q, want smtp", cfg.EmailProvider)
	}
}

func TestLoadConfig_SMTPDefaults(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_TLS", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SMTPPort != 587 || cfg.SMTPTLSMode != "starttls" {
		t.Fatalf("smtp defaults = port %d tls %q", cfg.SMTPPort, cfg.SMTPTLSMode)
	}
}

func TestNewEmailProvider_UnconfigurableProvidersAreRejected(t *testing.T) {
	for _, name := range []string{"sendgrid", "aws-ses", "ses", "SendGrid"} {
		p, err := NewEmailProvider(&entities.Config{EmailProvider: name}, discardLogger())
		if err == nil {
			t.Fatalf("%s: expected an error, got provider %T", name, p)
		}
		if !strings.Contains(err.Error(), "supported: customerio, bird, resend, smtp, none") {
			t.Fatalf("%s: error does not name the supported values: %v", name, err)
		}
	}
}
