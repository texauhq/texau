package services

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// The locked section has a deadline below the lock TTL, and a wait timeout yields ErrWebhookBusy.
func TestLockWebhookUpsert_DeadlineAndBusy(t *testing.T) {
	svc := newWebhookTestService(newWebhookRepo(newWebhookConfig(models.Base64JSONB{}, models.Base64JSONB{})), &webhookProducerFake{})
	svc.redisClient = nil // in-process path
	sctx, unlock, err := svc.lockWebhookUpsert(context.Background(), whTableID, whEmailCol, "busy@example.com")
	if err != nil {
		t.Fatal(err)
	}
	dl, ok := sctx.Deadline()
	if !ok || time.Until(dl) > webhookUpsertSectionTimeout || webhookUpsertSectionTimeout >= webhookUpsertLockTTL {
		t.Fatalf("locked section must have a deadline below the lock TTL (deadline=%v ok=%v)", dl, ok)
	}
	start := time.Now()
	_, _, err = svc.lockWebhookUpsert(context.Background(), whTableID, whEmailCol, "busy@example.com")
	if !errors.Is(err, ErrWebhookBusy) {
		t.Fatalf("expected ErrWebhookBusy, got %v", err)
	}
	if time.Since(start) < webhookUpsertLockWait-time.Second {
		t.Fatal("returned before the wait elapsed")
	}
	unlock()
}

// A waiter on one key must not block an unrelated key that hashes to the same stripe.
func TestLockWebhookUpsert_OtherKeyNotBlockedByWaiter(t *testing.T) {
	svc := newWebhookTestService(newWebhookRepo(newWebhookConfig(models.Base64JSONB{}, models.Base64JSONB{})), &webhookProducerFake{})
	svc.redisClient = nil
	_, unlock, err := svc.lockWebhookUpsert(context.Background(), whTableID, whEmailCol, "holder")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	done := make(chan struct{})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		_, _, _ = svc.lockWebhookUpsert(ctx, whTableID, whEmailCol, "holder") // waiter
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	_, unlock2, err := svc.lockWebhookUpsert(context.Background(), whTableID, whEmailCol, "different")
	if err != nil {
		t.Fatal(err)
	}
	unlock2()
	<-done
}

type upsertRawRedis struct {
	*memRedisClient
	rdb *redis.Client
}

func (r upsertRawRedis) GetRawClient() *redis.Client { return r.rdb }

func (r upsertRawRedis) SetNX(ctx context.Context, key, value string, ttl time.Duration) (bool, error) {
	return r.rdb.SetNX(ctx, key, value, ttl).Result()
}

// Release must not delete a lock another holder took after ours expired.
func TestLockWebhookUpsert_ReleaseKeepsOtherHoldersLock(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	svc := newWebhookTestService(newWebhookRepo(newWebhookConfig(models.Base64JSONB{}, models.Base64JSONB{})), &webhookProducerFake{})
	svc.redisClient = upsertRawRedis{memRedisClient: &memRedisClient{data: map[string]string{}}, rdb: rdb}
	ctx := context.Background()
	val := "other-" + time.Now().Format("150405.000000")
	_, unlock, err := svc.lockWebhookUpsert(ctx, whTableID, whEmailCol, val)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha1.Sum([]byte(val))
	name := fmt.Sprintf("backend:webhook:upsert:%s:%s:%x", whTableID, whEmailCol, sum)
	t.Cleanup(func() { rdb.Del(ctx, name) })
	rdb.Set(ctx, name, "someone-else", time.Minute) // ours "expired"; another holder took it
	unlock()
	if got, _ := rdb.Get(ctx, name).Result(); got != "someone-else" {
		t.Fatalf("release deleted another holder's lock, value=%q", got)
	}
}
