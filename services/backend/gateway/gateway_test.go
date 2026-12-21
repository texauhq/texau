package gateway

import (
	"bytes"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"strings"
	"testing"
)

func gatewayLogger(buf *bytes.Buffer) *clients.Logger {
	logger := clients.NewLogger(&entities.Config{LogLevel: "info"})
	logger.SetOutput(buf)
	return logger
}

func TestNewGateway_BillingOff_NilQuotaService(t *testing.T) {
	var buf bytes.Buffer
	cfg := &entities.Config{Features: edition.Defaults(edition.OSS)}
	// nil redis is fine: the billing-off branch returns before touching it.
	gw := NewGateway(cfg, nil, nil, nil, gatewayLogger(&buf))
	if gw == nil || gw.QuotaService != nil {
		t.Fatalf("billing off gateway = %+v, want nil QuotaService", gw)
	}
	if !strings.Contains(buf.String(), "quota gateway not started") {
		t.Fatalf("expected an info log that the quota gateway was not started, got %q", buf.String())
	}
}
