package services

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

type unpackRepoFake struct {
	ingestRepoFake
}

func (r *unpackRepoFake) CreateWebhookEvent(ctx context.Context, event *models.WebhookEvent) error {
	if r.createErr != nil {
		return r.createErr
	}
	if event.ID == "" {
		event.ID = whEventID
	}
	r.createdEvents = append(r.createdEvents, event)
	return nil
}

func newUnpackTestService(config *models.WebhookConfig) (*service, *unpackRepoFake, *webhookProducerFake) {
	repo := &unpackRepoFake{ingestRepoFake: ingestRepoFake{webhookRepoFake: webhookRepoFake{config: config}}}
	producer := &webhookProducerFake{}
	svc := newWebhookTestService(&repo.webhookRepoFake, producer)
	svc.repo = repo
	return svc, repo, producer
}

func TestIngestWebhook_ItemsPathUnpacksArrayAndSetsPerItemIdempotency(t *testing.T) {
	config := newWebhookConfig(models.Base64JSONB{
		"event_type":       "insert_row",
		"items_path":       "data.leads",
		"idempotency_path": "lead_id",
	}, nil)
	config.OrganizationID = "019aa605-0000-7000-8000-0000000000o1"

	svc, repo, producer := newUnpackTestService(config)
	svc.redisClient = &memRedisClient{data: map[string]string{}}

	body := `{
		"batch_id": "b-1",
		"data": {
			"leads": [
				{"lead_id": "L1", "email": "one@example.com"},
				{"lead_id": "L2", "email": "two@example.com"},
				{"lead_id": "L1", "email": "one-dup@example.com"}
			]
		}
	}`

	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: utils.UUIDToSlug(whConfigID),
		Body:       []byte(body),
	})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
	assert.Equal(t, 2, resp.UnpackedCount)
	require.Len(t, resp.EventIDs, 2)
	assert.Equal(t, resp.EventIDs[0], resp.EventID)

	// Only 2 non-duplicate items should be persisted and published.
	require.Len(t, repo.createdEvents, 2)
	require.Len(t, producer.webhookEvents, 2)
	assert.Equal(t, "one@example.com", producer.webhookEvents[0].Payload["email"])
	assert.Equal(t, "two@example.com", producer.webhookEvents[1].Payload["email"])

	// Re-sending the same payload should see all items as duplicates.
	respDup, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: utils.UUIDToSlug(whConfigID),
		Body:       []byte(body),
	})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusDuplicate, respDup.Status)
	assert.Len(t, repo.createdEvents, 2)
}

func TestIngestWebhook_ItemsPathRejectsOver500Items(t *testing.T) {
	config := newWebhookConfig(models.Base64JSONB{
		"event_type": "insert_row",
		"items_path": "items",
	}, nil)
	svc, repo, producer := newUnpackTestService(config)

	items := make([]map[string]interface{}, 501)
	for i := range items {
		items[i] = map[string]interface{}{"email": fmt.Sprintf("u%d@example.com", i)}
	}
	raw, err := json.Marshal(map[string]interface{}{"items": items})
	require.NoError(t, err)

	_, err = svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: utils.UUIDToSlug(whConfigID),
		Body:       raw,
	})
	require.Error(t, err)
	assertDomainStatus(t, err, http.StatusBadRequest)
	assert.Contains(t, strings.ToLower(err.Error()), "500")
	assert.Empty(t, repo.createdEvents)
	assert.Empty(t, producer.webhookEvents)
}

func TestIngestWebhook_ItemsPathAcceptsExactly500Items(t *testing.T) {
	config := newWebhookConfig(models.Base64JSONB{
		"event_type": "insert_row",
		"items_path": "items",
	}, nil)
	svc, repo, producer := newUnpackTestService(config)

	items := make([]map[string]interface{}, 500)
	for i := range items {
		items[i] = map[string]interface{}{"idx": i}
	}
	raw, err := json.Marshal(map[string]interface{}{"items": items})
	require.NoError(t, err)

	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: utils.UUIDToSlug(whConfigID),
		Body:       raw,
	})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
	assert.Equal(t, 500, resp.UnpackedCount)
	assert.Len(t, repo.createdEvents, 500)
	assert.Len(t, producer.webhookEvents, 500)
}

func TestIngestWebhook_ItemsPathNonArrayReturnsBadRequest(t *testing.T) {
	config := newWebhookConfig(models.Base64JSONB{
		"event_type": "insert_row",
		"items_path": "data.items",
	}, nil)
	svc, _, _ := newUnpackTestService(config)

	_, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: utils.UUIDToSlug(whConfigID),
		Body:       []byte(`{"data":{"items":"not-an-array"}}`),
	})
	require.Error(t, err)
	assertDomainStatus(t, err, http.StatusBadRequest)
}

func TestIngestWebhook_TopLevelArrayAndNestedIdempotencyPath(t *testing.T) {
	config := newWebhookConfig(models.Base64JSONB{
		"event_type":       "insert_row",
		"items_path":       "$",
		"idempotency_path": "meta.event_id",
	}, nil)
	svc, repo, producer := newUnpackTestService(config)
	rds := &memRedisClient{data: map[string]string{}}
	svc.redisClient = rds

	body := `[{"meta":{"event_id":"ev-1"},"email":"a@example.com"},{"meta":{"event_id":"ev-2"},"email":"b@example.com"}]`
	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: utils.UUIDToSlug(whConfigID),
		Body:       []byte(body),
	})
	require.NoError(t, err)
	assert.Equal(t, 2, resp.UnpackedCount)
	assert.Len(t, repo.createdEvents, 2)
	assert.Len(t, producer.webhookEvents, 2)

	// Verify workspace-scoped idempotency key in Redis.
	assert.Contains(t, rds.data, webhookIdempotencyKeyPrefix+whWorkspaceID+":"+whConfigID+":ev-1")
	assert.Contains(t, rds.data, webhookIdempotencyKeyPrefix+whWorkspaceID+":"+whConfigID+":ev-2")
}

func TestIngestWebhook_ReqIdempotencyKeyFallbackAndPartialFailureReleasesReplay(t *testing.T) {
	config := newWebhookConfig(models.Base64JSONB{
		"event_type": "insert_row",
		"items_path": "items",
	}, nil)
	config.Auth = models.Base64JSONB{"type": "hmac", "secret": "s3cret"}
	svc, _, _ := newUnpackTestService(config)
	rds := &memRedisClient{data: map[string]string{}}
	svc.redisClient = rds

	// Fallback to req.IdempotencyKey:<idx>
	body := []byte(`{"items":[{"email":"x@example.com"},{"email":"y@example.com"}]}`)
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	sig := "sha256=" + hex.EncodeToString(signWebhookPayload([]byte(ts+"."+string(body)), "s3cret"))

	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID:     utils.UUIDToSlug(whConfigID),
		Body:           body,
		IdempotencyKey: "req-batch-1",
		Headers:        http.Header{WebhookTimestampHeader: []string{ts}, "X-Webhook-Signature": []string{sig}},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, resp.UnpackedCount)
	assert.Contains(t, rds.data, webhookIdempotencyKeyPrefix+whWorkspaceID+":"+whConfigID+":req-batch-1:0")
	assert.Contains(t, rds.data, webhookIdempotencyKeyPrefix+whWorkspaceID+":"+whConfigID+":req-batch-1:1")

	// Partial batch failure must release replayKey so sender can retry.
	svc2, repo2, _ := newUnpackTestService(config)
	rds2 := &memRedisClient{data: map[string]string{}}
	svc2.redisClient = rds2
	repo2.createErr = errors.New("db hiccup")
	body2 := []byte(`{"items":[{"email":"z@example.com"}]}`)
	sig2 := "sha256=" + hex.EncodeToString(signWebhookPayload([]byte(ts+"."+string(body2)), "s3cret"))
	_, err = svc2.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID:     utils.UUIDToSlug(whConfigID),
		Body:           body2,
		IdempotencyKey: "req-batch-2",
		Headers:        http.Header{WebhookTimestampHeader: []string{ts}, "X-Webhook-Signature": []string{sig2}},
	})
	require.Error(t, err)
	for k := range rds2.data {
		assert.NotContains(t, k, "replay:")
	}
}
