package gateway

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// rawRedis is a RedisClient whose raw client is non-nil but never dialled.
type rawRedis struct{}

func (rawRedis) Get(context.Context, string) (string, error) { return "", nil }
func (rawRedis) Set(context.Context, string, string, time.Duration) error {
	return nil
}
func (rawRedis) SetNX(context.Context, string, string, time.Duration) (bool, error) {
	return false, nil
}
func (rawRedis) Del(context.Context, ...string) error             { return nil }
func (rawRedis) GetDel(context.Context, string) (string, error)   { return "", nil }
func (rawRedis) Exists(context.Context, ...string) (int64, error) { return 0, nil }
func (rawRedis) Publish(context.Context, string, string) error    { return nil }
func (rawRedis) Close() error                                     { return nil }
func (rawRedis) DeleteByPattern(context.Context, string) error    { return nil }
func (rawRedis) IncrExpire(context.Context, string, time.Duration) (int64, error) {
	return 0, nil
}
func (rawRedis) GetRawClient() *redis.Client {
	return redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
}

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
