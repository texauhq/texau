package clients

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// SMTPClient sends HTML mail over SMTP.
type SMTPClient struct {
	host     string
	port     int
	username string
	password string
	from     string
	tlsMode  string
	logger   *Logger
}

// NewSMTPClient builds an SMTP mailer. Port 0 means 587. An empty TLS mode means starttls.
func NewSMTPClient(cfg *entities.Config, logger *Logger) *SMTPClient {
	port := cfg.SMTPPort
	if port == 0 {
		port = 587
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.SMTPTLSMode))
	if mode == "" {
		mode = "starttls"
	}
	return &SMTPClient{
		host:     cfg.SMTPHost,
		port:     port,
		username: cfg.SMTPUsername,
		password: cfg.SMTPPassword,
		from:     cfg.SMTPFrom,
		tlsMode:  mode,
		logger:   logger,
	}
}

// SendEmail sends an HTML message. PlainAuth is used only when a username is set.
// tls mode dials with tls.Dialer so the context can cancel the handshake.
// starttls upgrades after the greeting; none stays cleartext.
// The connection deadline comes from ctx, or 30s when ctx has none, so a stalled
// server cannot hold an email worker forever.
func (c *SMTPClient) SendEmail(ctx context.Context, recipients []string, subject, body string) error {
	if c.host == "" || c.from == "" {
		return fmt.Errorf("smtp: SMTP_HOST and SMTP_FROM are required")
	}
	if err := rejectHeaderCRLF("from", c.from); err != nil {
		return err
	}
	if err := rejectHeaderCRLF("subject", subject); err != nil {
		return err
	}
	if len(recipients) == 0 {
		return fmt.Errorf("smtp: recipients list cannot be empty")
	}
	for _, rcpt := range recipients {
		if err := rejectHeaderCRLF("recipient", rcpt); err != nil {
			return err
		}
	}

	addr := net.JoinHostPort(c.host, strconv.Itoa(c.port))
	conn, err := c.dial(ctx, addr)
	if err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, c.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp handshake: %w", err)
	}
	defer func() { _ = client.Close() }()

	if c.tlsMode == "starttls" {
		if err := client.StartTLS(&tls.Config{ServerName: c.host}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if c.username != "" {
		if err := client.Auth(smtp.PlainAuth("", c.username, c.password, c.host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(c.from); err != nil {
		return fmt.Errorf("smtp MAIL: %w", err)
	}
	for _, rcpt := range recipients {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("smtp RCPT: %w", err)
		}
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	if _, err := w.Write([]byte(buildSMTPMessage(c.from, recipients, subject, body))); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp data close: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("smtp quit: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"recipient_count": len(recipients),
		"host":            c.host,
	}).Info("Email sent via SMTP")
	return nil
}

func (c *SMTPClient) dial(ctx context.Context, addr string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	var (
		conn net.Conn
		err  error
	)
	switch c.tlsMode {
	case "tls":
		conn, err = (&tls.Dialer{
			NetDialer: dialer,
			Config:    &tls.Config{ServerName: c.host},
		}).DialContext(ctx, "tcp", addr)
	case "none", "starttls":
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	default:
		return nil, fmt.Errorf("smtp: unsupported SMTP_TLS mode %q", c.tlsMode)
	}
	if err != nil {
		return nil, fmt.Errorf("smtp dial: %w", err)
	}
	if err := conn.SetDeadline(smtpDeadline(ctx)); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("smtp deadline: %w", err)
	}
	return conn, nil
}

func smtpDeadline(ctx context.Context) time.Time {
	if dl, ok := ctx.Deadline(); ok {
		return dl
	}
	return time.Now().Add(30 * time.Second)
}

func buildSMTPMessage(from string, recipients []string, subject, body string) string {
	var b strings.Builder
	b.WriteString("From: ")
	b.WriteString(from)
	b.WriteString("\r\nTo: ")
	b.WriteString(strings.Join(recipients, ", "))
	b.WriteString("\r\nSubject: ")
	b.WriteString(mime.QEncoding.Encode("utf-8", subject))
	b.WriteString("\r\nDate: ")
	b.WriteString(time.Now().UTC().Format(time.RFC1123Z))
	b.WriteString("\r\nMessage-ID: <")
	b.WriteString(smtpMessageID())
	b.WriteString(">\r\nMIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\r\n") {
		b.WriteString("\r\n")
	}
	return b.String()
}

func smtpMessageID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d@texau.local", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf) + "@texau.local"
}

func rejectHeaderCRLF(name, value string) error {
	if strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("smtp: %s contains CR or LF", name)
	}
	return nil
}

// NoopEmailProvider drops mail. Used when EMAIL_PROVIDER=none.
type NoopEmailProvider struct {
	logger *Logger
}

// SendEmail logs the recipient count at debug and does not send.
func (p *NoopEmailProvider) SendEmail(ctx context.Context, recipients []string, _, _ string) error {
	p.logger.WithFields(ctx, map[string]interface{}{
		"recipient_count": len(recipients),
	}).Debug("email provider is none; skipping send")
	return nil
}

var (
	_ EmailProvider = (*SMTPClient)(nil)
	_ EmailProvider = (*NoopEmailProvider)(nil)
)
