package clients

import (
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func discardLogger() *Logger {
	logger := NewLogger(&entities.Config{LogLevel: "error"})
	logger.SetOutput(io.Discard)
	return logger
}

func TestSMTPClient_SendsMessage(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	dataCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		data, err := serveFakeSMTP(conn)
		if err != nil {
			errCh <- err
			return
		}
		dataCh <- data
	}()

	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	const body = "<p>smtp-body-marker</p>"
	client := NewSMTPClient(&entities.Config{
		SMTPHost:    host,
		SMTPPort:    port,
		SMTPFrom:    "from@example.com",
		SMTPTLSMode: "none",
	}, discardLogger())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.SendEmail(ctx, []string{"to@example.com"}, "Hello", body); err != nil {
		t.Fatalf("SendEmail: %v", err)
	}

	select {
	case err := <-errCh:
		t.Fatalf("fake smtp: %v", err)
	case data := <-dataCh:
		if !strings.Contains(data, "Subject:") || !strings.Contains(data, body) {
			t.Fatalf("DATA missing subject or body: %q", data)
		}
		if !strings.Contains(data, "Date: ") || !strings.Contains(data, "Message-ID: <") {
			t.Fatalf("DATA missing Date or Message-ID: %q", data)
		}
		if !strings.Contains(data, "Content-Type: text/html; charset=UTF-8") {
			t.Fatalf("DATA missing html content type: %q", data)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for SMTP DATA")
	}
}

func TestSMTPClient_RejectsHeaderInjection(t *testing.T) {
	client := NewSMTPClient(&entities.Config{
		SMTPHost:    "127.0.0.1",
		SMTPPort:    1,
		SMTPFrom:    "from@example.com",
		SMTPTLSMode: "none",
	}, discardLogger())

	err := client.SendEmail(context.Background(), []string{"to@example.com"}, "bad\r\nBcc: x@y.z", "<p>x</p>")
	if err == nil {
		t.Fatal("expected error for subject containing CR LF")
	}
	if strings.Contains(err.Error(), "connection refused") || strings.Contains(err.Error(), "connect:") {
		t.Fatalf("header injection dialed the network: %v", err)
	}
}

// serveFakeSMTP speaks just enough SMTP for EHLO/MAIL/RCPT/DATA/QUIT and returns the DATA payload.
func serveFakeSMTP(conn net.Conn) (string, error) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("220 localhost ESMTP\r\n")); err != nil {
		return "", err
	}

	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 1024)
	var data strings.Builder
	inData := false
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil && len(buf) == 0 {
			return data.String(), err
		}
		for {
			if inData {
				idx := strings.Index(string(buf), "\r\n.\r\n")
				if idx < 0 {
					break
				}
				data.Write(buf[:idx])
				buf = buf[idx+5:]
				inData = false
				if _, werr := conn.Write([]byte("250 OK\r\n")); werr != nil {
					return data.String(), werr
				}
				continue
			}
			idx := strings.Index(string(buf), "\r\n")
			if idx < 0 {
				break
			}
			line := string(buf[:idx])
			buf = buf[idx+2:]
			cmd := strings.ToUpper(strings.TrimSpace(line))
			var reply string
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				reply = "250 localhost\r\n"
			case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"):
				reply = "250 OK\r\n"
			case strings.HasPrefix(cmd, "DATA"):
				reply = "354 End data with <CR><LF>.<CR><LF>\r\n"
				inData = true
			case strings.HasPrefix(cmd, "QUIT"):
				_, werr := conn.Write([]byte("221 Bye\r\n"))
				return data.String(), werr
			default:
				reply = "250 OK\r\n"
			}
			if _, werr := conn.Write([]byte(reply)); werr != nil {
				return data.String(), werr
			}
		}
		if err != nil {
			return data.String(), err
		}
	}
}
