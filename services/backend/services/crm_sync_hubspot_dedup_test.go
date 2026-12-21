package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingPortalRepo struct {
	*InMemoryCRMSyncRepository
	fail bool
}

func (r *failingPortalRepo) ListSyncConfigsByPortalID(ctx context.Context, provider, portalID string) ([]*CRMSyncConfig, error) {
	if r.fail {
		return nil, errors.New("db down")
	}
	return r.InMemoryCRMSyncRepository.ListSyncConfigsByPortalID(ctx, provider, portalID)
}

func TestProcessHubSpotWebhook_EventIDDedup(t *testing.T) {
	const secret, uri = "hs-secret", "https://api.example.com/webhooks/hubspot"
	body := []byte(`[{"eventId":99,"portalId":42,"subscriptionType":"contact.propertyChange","objectId":7}]`)
	repo := &failingPortalRepo{InMemoryCRMSyncRepository: NewInMemoryCRMSyncRepository(), fail: true}
	svc := &service{config: billingOffConfig(), logger: quietLogger(), redisClient: newInMemRedis()}
	svc.config.HubSpotClientSecret = secret
	svc.crmSyncSvc = NewCRMSyncService(repo, "http://unused", http.DefaultClient)

	call := func() (*HubSpotWebhookProcessResult, error) {
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte("POST" + uri + string(body) + ts))
		return svc.ProcessHubSpotWebhook(context.Background(), "POST", uri, body, ts, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	}

	_, err := call()
	require.Error(t, err, "first delivery fails")
	_, _ = call() // the retry is not blocked by a stale claim
	repo.fail = false
	res, err := call()
	require.NoError(t, err)
	assert.Equal(t, 1, res.UnmatchedPortals, "event processed after the failed attempts released the claim")

	res, err = call()
	require.NoError(t, err)
	assert.Equal(t, 0, res.UnmatchedPortals, "same eventId is skipped on redelivery")
}
