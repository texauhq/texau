package services

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// ingestRepoFake extends webhookRepoFake with webhook event creation
type ingestRepoFake struct {
	webhookRepoFake
	createdEvents []*models.WebhookEvent
	createErr     error
}

func (r *ingestRepoFake) CreateWebhookEvent(ctx context.Context, event *models.WebhookEvent) error {
	if r.createErr != nil {
		return r.createErr
	}
	event.ID = whEventID
	r.createdEvents = append(r.createdEvents, event)
	return nil
}

func newIngestTestService(config *models.WebhookConfig) (*service, *ingestRepoFake, *webhookProducerFake) {
	repo := &ingestRepoFake{webhookRepoFake: webhookRepoFake{config: config}}
	producer := &webhookProducerFake{}
	svc := newWebhookTestService(&repo.webhookRepoFake, producer)
	svc.repo = repo
	return svc, repo, producer
}

func assertDomainStatus(t *testing.T, err error, status int) {
	t.Helper()
	domainErr, ok := backendErrors.IsDomainError(err)
	require.True(t, ok, "expected a DomainError, got %v", err)
	assert.Equal(t, status, domainErr.StatusCode)
}

func TestIngestWebhook_Accepted(t *testing.T) {
	config := newWebhookConfig(models.Base64JSONB{"event_type": "insert_row"}, nil)
	config.OrganizationID = "019aa605-0000-7000-8000-0000000000o1"
	svc, repo, producer := newIngestTestService(config)

	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: utils.UUIDToSlug(whConfigID),
		Body:       []byte(`{"email":"a@example.com"}`),
	})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
	assert.Equal(t, whEventID, resp.EventID)

	require.Len(t, repo.createdEvents, 1)
	assert.Equal(t, models.WebhookEventStatusProcessing, repo.createdEvents[0].Status)
	assert.Equal(t, whConfigID, repo.createdEvents[0].WebhookConfigID)

	require.Len(t, producer.webhookEvents, 1)
	msg := producer.webhookEvents[0]
	assert.Equal(t, "INCOMING", producer.directions[0])
	assert.Equal(t, whEventID, msg.EventID)
	assert.Equal(t, whTableID, msg.TableID)
	assert.Equal(t, whWebhookCol, msg.ColumnID)
	assert.Equal(t, whUserID, msg.UserID)
	assert.Equal(t, config.OrganizationID, msg.OrganizationID)
	assert.Equal(t, "insert_row", msg.EventType["event_type"])
	assert.Equal(t, "a@example.com", msg.Payload["email"])
}

func TestIngestWebhook_AcceptsPlainUUIDEndpoint(t *testing.T) {
	svc, _, _ := newIngestTestService(newWebhookConfig(nil, nil))

	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{}`)})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
}

func TestIngestWebhook_Rejections(t *testing.T) {
	inactive := newWebhookConfig(nil, nil)
	inactive.IsActive = false
	outgoing := newWebhookConfig(nil, nil)
	outgoing.Type = models.WebhookDirectionOutgoing
	hmacConfig := newWebhookConfig(nil, nil)
	hmacConfig.Auth = models.Base64JSONB{"type": "hmac", "secret": "s3cret"}
	schemaConfig := newWebhookConfig(nil, nil)
	schemaConfig.ValidationSchema = models.Base64JSONB{
		"type":       "object",
		"properties": map[string]interface{}{"email": map[string]interface{}{"type": "string"}},
		"required":   []interface{}{"email"},
	}

	tests := []struct {
		name       string
		config     *models.WebhookConfig
		endpointID string
		body       string
		signature  string
		wantStatus int
	}{
		{"invalid endpoint id", newWebhookConfig(nil, nil), "not-a-slug", `{}`, "", http.StatusBadRequest},
		{"unknown webhook", nil, whConfigID, `{}`, "", http.StatusNotFound},
		{"outgoing webhook", outgoing, whConfigID, `{}`, "", http.StatusNotFound},
		{"inactive webhook", inactive, whConfigID, `{}`, "", http.StatusForbidden},
		{"bad hmac signature", hmacConfig, whConfigID, `{}`, "sha256=00", http.StatusUnauthorized},
		{"empty body", newWebhookConfig(nil, nil), whConfigID, ``, "", http.StatusBadRequest},
		{"invalid json", newWebhookConfig(nil, nil), whConfigID, `{not json`, "", http.StatusBadRequest},
		{"schema violation", schemaConfig, whConfigID, `{"name":"x"}`, "", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, producer := newIngestTestService(tt.config)

			_, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
				EndpointID: tt.endpointID,
				Body:       []byte(tt.body),
				Signature:  tt.signature,
			})
			assertDomainStatus(t, err, tt.wantStatus)
			assert.Empty(t, repo.createdEvents)
			assert.Empty(t, producer.webhookEvents)
		})
	}
}

func TestIngestWebhook_ValidHMACSignature(t *testing.T) {
	config := newWebhookConfig(nil, nil)
	config.Auth = models.Base64JSONB{"type": "hmac", "secret": "s3cret"}
	svc, _, _ := newIngestTestService(config)

	body := []byte(`{"email":"a@example.com"}`)
	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: whConfigID,
		Body:       body,
		Signature:  "sha256=" + hex.EncodeToString(signWebhookPayload(body, "s3cret")),
	})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
}

func TestIngestWebhook_Idempotency(t *testing.T) {
	svc, repo, _ := newIngestTestService(newWebhookConfig(nil, nil))
	ctx := context.Background()

	first, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{}`), IdempotencyKey: "key-1"})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusAccepted, first.Status)

	// Same key from the header is a duplicate
	dup, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{}`), IdempotencyKey: "key-1"})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusDuplicate, dup.Status)

	// Key from the payload is honoured when the header is absent
	_, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{"idempotency_key":"key-2"}`)})
	require.NoError(t, err)
	dup, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{"idempotency_key":"key-2"}`)})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusDuplicate, dup.Status)

	assert.Len(t, repo.createdEvents, 2)
}

func TestIngestWebhook_PublishFailureMarksEventFailed(t *testing.T) {
	svc, repo, producer := newIngestTestService(newWebhookConfig(nil, nil))
	producer.publishErr = errors.New("rabbitmq down")

	_, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{}`)})
	assertDomainStatus(t, err, http.StatusServiceUnavailable)
	assert.Equal(t, []models.WebhookEventStatus{models.WebhookEventStatusFailed}, repo.statuses)
	require.NotNil(t, repo.errorMessages[0])
	assert.NotContains(t, *repo.errorMessages[0], "rabbitmq")
}

func TestIngestWebhook_RateLimitPerEndpoint(t *testing.T) {
	svc, _, _ := newIngestTestService(newWebhookConfig(nil, nil))
	svc.config.WebhookEndpointRPS = 2
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		_, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{}`)})
		require.NoError(t, err)
	}
	_, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{}`)})
	assertDomainStatus(t, err, http.StatusTooManyRequests)

	// Other endpoints have their own budget
	assert.NotSame(t, svc.webhookEndpointLimiter(whConfigID), svc.webhookEndpointLimiter(whEventID))
}

func TestIngestWebhook_CustomHeaderAndAuthTypes(t *testing.T) {
	secret := "0123456789abcdef"
	body := []byte(`{"event_type":"form_response","email":"alex@acme.com"}`)

	t.Run("intercom hmac_sha1 with X-Hub-Signature", func(t *testing.T) {
		config := newWebhookConfig(nil, nil)
		config.Auth = models.Base64JSONB{
			"type":   webhookAuthTypeHMACSHA1,
			"secret": secret,
			"header": "X-Hub-Signature",
		}
		svc, _, _ := newIngestTestService(config)

		headers := http.Header{}
		headers.Set("X-Hub-Signature", "sha1="+hex.EncodeToString(signWebhookPayloadSHA1(body, secret)))

		resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       body,
			Headers:    headers,
		})
		require.NoError(t, err)
		assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
	})

	t.Run("typeform hmac_sha256_base64 with Typeform-Signature", func(t *testing.T) {
		config := newWebhookConfig(nil, nil)
		config.Auth = models.Base64JSONB{
			"type":   webhookAuthTypeHMACSHA256Base64,
			"secret": secret,
			"header": "Typeform-Signature",
		}
		svc, _, _ := newIngestTestService(config)

		headers := http.Header{}
		headers.Set("Typeform-Signature", "sha256="+base64.StdEncoding.EncodeToString(signWebhookPayload(body, secret)))

		resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       body,
			Headers:    headers,
		})
		require.NoError(t, err)
		assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
	})

	t.Run("custom header configured rejects signature only in default header", func(t *testing.T) {
		config := newWebhookConfig(nil, nil)
		config.Auth = models.Base64JSONB{
			"type":   webhookAuthTypeHMACSHA256Base64,
			"secret": secret,
			"header": "Typeform-Signature",
		}
		svc, _, _ := newIngestTestService(config)

		sig := "sha256=" + base64.StdEncoding.EncodeToString(signWebhookPayload(body, secret))
		headers := http.Header{}
		headers.Set(WebhookSignatureHeader, sig)

		_, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       body,
			Signature:  sig,
			Headers:    headers,
		})
		assertDomainStatus(t, err, http.StatusUnauthorized)
	})
}

func TestIngestWebhook_BlockedWorkspace(t *testing.T) {
	zero := 0
	tests := []struct {
		name  string
		setup func(r *ingestRepoFake)
	}{
		{"read-only workspace", func(r *ingestRepoFake) { r.workspaceReadOnly = true }},
		{"plan without webhooks", func(r *ingestRepoFake) {
			r.entitlement = &models.WorkspaceEntitlement{PlanKey: "free", WebhooksEnabled: false}
		}},
		{"zero event quota", func(r *ingestRepoFake) {
			r.entitlement = &models.WorkspaceEntitlement{PlanKey: "pro", WebhooksEnabled: true, WebhookEventsPerMonth: &zero}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, producer := newIngestTestService(newWebhookConfig(nil, nil))
			tt.setup(repo)
			_, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{EndpointID: whConfigID, Body: []byte(`{"a":1}`)})
			require.Error(t, err)
			domainErr, ok := backendErrors.IsDomainError(err)
			require.True(t, ok)
			assert.Contains(t, []int{http.StatusForbidden, http.StatusPaymentRequired}, domainErr.StatusCode)
			assert.Empty(t, repo.createdEvents)
			assert.Empty(t, producer.webhookEvents)
		})
	}
}

type ttlRecordingRedis struct {
	memRedisClient
	ttls map[string]time.Duration
}

func (r *ttlRecordingRedis) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	r.mu.Lock()
	if r.ttls == nil {
		r.ttls = map[string]time.Duration{}
	}
	r.ttls[key] = expiration
	r.mu.Unlock()
	return r.memRedisClient.Set(ctx, key, value, expiration)
}

type countingIngestRepo struct {
	ingestRepoFake
	configLookups      int
	entLookups         int
	wsFieldLookups     int
	getConfigErr       error
	deletedFromStorage bool
}

func (r *countingIngestRepo) GetWebhookConfigByIDUnscoped(ctx context.Context, webhookID string) (*models.WebhookConfig, error) {
	r.configLookups++
	if r.getConfigErr != nil {
		return nil, r.getConfigErr
	}
	if r.deletedFromStorage {
		return nil, nil
	}
	return r.ingestRepoFake.GetWebhookConfigByIDUnscoped(ctx, webhookID)
}

func (r *countingIngestRepo) GetWebhookByID(ctx context.Context, workspaceID string, webhookID string) (*models.WebhookConfig, error) {
	if r.deletedFromStorage || r.config == nil || r.config.ID != webhookID || r.config.WorkspaceID != workspaceID {
		return nil, backendErrors.WebhookNotFound()
	}
	return r.config, nil
}

func (r *countingIngestRepo) UpdateWebhookConfig(ctx context.Context, webhookID string, workspaceID string, updates map[string]interface{}) (*models.WebhookConfig, error) {
	if isActive, ok := updates["isActive"].(bool); ok && r.config != nil {
		r.config.IsActive = isActive
	}
	return r.config, nil
}

func (r *countingIngestRepo) DeleteWebhookConfig(ctx context.Context, webhookID string, workspaceID string) error {
	r.deletedFromStorage = true
	return nil
}

func (r *countingIngestRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	r.entLookups++
	return r.ingestRepoFake.GetWorkspaceEntitlement(ctx, workspaceID)
}

func (r *countingIngestRepo) GetWorkspaceFields(ctx context.Context, workspaceID string, fields ...string) (*models.Workspace, error) {
	r.wsFieldLookups++
	return r.ingestRepoFake.GetWorkspaceFields(ctx, workspaceID, fields...)
}

func TestIngestWebhook_UsesRedisEndpointCacheAndNegativeCache(t *testing.T) {
	t.Run("valid endpoint cached 5m and guards run before further DB access", func(t *testing.T) {
		cfg := newWebhookConfig(nil, nil)
		cfg.Auth = models.Base64JSONB{"type": "hmac", "secret": "s3cret"}
		maxBytes := 64
		epRPS := 2

		repo := &countingIngestRepo{
			ingestRepoFake: ingestRepoFake{
				webhookRepoFake: webhookRepoFake{
					config: cfg,
					entitlement: &models.WorkspaceEntitlement{
						WorkspaceID:            whWorkspaceID,
						PlanKey:                "platform_plan",
						WebhooksEnabled:        true,
						WebhookEndpointRps:     &epRPS,
						WebhookMaxPayloadBytes: &maxBytes,
					},
				},
			},
		}
		producer := &webhookProducerFake{}
		rds := &ttlRecordingRedis{memRedisClient: memRedisClient{data: map[string]string{}}}
		svc := newWebhookTestService(&repo.webhookRepoFake, producer)
		svc.repo = repo
		svc.redisClient = rds

		ctx := context.Background()
		smallBody := []byte(`{"email":"a@example.com"}`)
		smallSig := "sha256=" + hex.EncodeToString(signWebhookPayload(smallBody, "s3cret"))

		// 1st call: cold cache -> loads config & entitlement from DB and caches webhook:cfg:{id} for 5m.
		resp, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       smallBody,
			Signature:  smallSig,
		})
		require.NoError(t, err)
		assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
		assert.Equal(t, 1, repo.configLookups)
		assert.Equal(t, 1, repo.entLookups)
		assert.Equal(t, 1, repo.wsFieldLookups)
		assert.Len(t, repo.createdEvents, 1)
		assert.Equal(t, 5*time.Minute, rds.ttls["webhook:cfg:"+whConfigID])
		assert.NotEmpty(t, rds.data["webhook:cfg:"+whConfigID])
		assert.NotEqual(t, "NOT_FOUND", rds.data["webhook:cfg:"+whConfigID])

		// 2nd call: oversized payload -> hits Redis config & limits cache, rejects 413 before any DB read/write.
		oversizedBody := make([]byte, 80)
		for i := range oversizedBody {
			oversizedBody[i] = 'a'
		}
		_, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       oversizedBody,
		})
		assertDomainStatus(t, err, http.StatusRequestEntityTooLarge)
		assert.Equal(t, 1, repo.configLookups, "second call must not hit GetWebhookConfigByIDUnscoped")
		assert.Equal(t, 1, repo.entLookups, "second call must use cached entitlement")
		assert.Equal(t, 1, repo.wsFieldLookups, "byte-cap rejection must happen before workspace DB read")
		assert.Len(t, repo.createdEvents, 1, "byte-cap rejection must happen before DB writes")

		// 3rd call: valid call uses cached config (RPS=2 -> accepted).
		resp, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       smallBody,
			Signature:  smallSig,
		})
		require.NoError(t, err)
		assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
		assert.Equal(t, 1, repo.configLookups)
		assert.Equal(t, 2, repo.wsFieldLookups)
		assert.Len(t, repo.createdEvents, 2)

		// 4th call: hits RPS limit (3 > 2) immediately after cache read, before any DB read/write.
		_, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       smallBody,
			Signature:  smallSig,
		})
		assertDomainStatus(t, err, http.StatusTooManyRequests)
		assert.Equal(t, 1, repo.configLookups)
		assert.Equal(t, 2, repo.wsFieldLookups, "RPS rejection must happen before workspace DB read")
		assert.Len(t, repo.createdEvents, 2, "RPS rejection must happen before DB writes")
	})

	t.Run("negative cache stores NOT_FOUND for 60s and skips Postgres on repeat", func(t *testing.T) {
		missingID := "019aa605-0000-7000-8000-000000000999"
		repo := &countingIngestRepo{ingestRepoFake: ingestRepoFake{webhookRepoFake: webhookRepoFake{config: nil}}}
		producer := &webhookProducerFake{}
		rds := &ttlRecordingRedis{memRedisClient: memRedisClient{data: map[string]string{}}}
		svc := newWebhookTestService(&repo.webhookRepoFake, producer)
		svc.repo = repo
		svc.redisClient = rds

		ctx := context.Background()

		// 1st call: DB miss -> caches NOT_FOUND for 60s.
		_, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: missingID,
			Body:       []byte(`{}`),
		})
		assertDomainStatus(t, err, http.StatusNotFound)
		assert.Equal(t, 1, repo.configLookups)
		assert.Equal(t, "NOT_FOUND", rds.data["webhook:cfg:"+missingID])
		assert.Equal(t, 60*time.Second, rds.ttls["webhook:cfg:"+missingID])

		// 2nd call: served from negative cache without hitting Postgres.
		_, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: missingID,
			Body:       []byte(`{}`),
		})
		assertDomainStatus(t, err, http.StatusNotFound)
		assert.Equal(t, 1, repo.configLookups, "repeat call for missing endpoint must not hit Postgres")
		assert.Empty(t, repo.createdEvents)
	})

	t.Run("invalidates cache on webhook update and delete", func(t *testing.T) {
		cfg := newWebhookConfig(nil, nil)
		repo := &countingIngestRepo{ingestRepoFake: ingestRepoFake{webhookRepoFake: webhookRepoFake{config: cfg}}}
		producer := &webhookProducerFake{}
		rds := &ttlRecordingRedis{memRedisClient: memRedisClient{data: map[string]string{}}}
		svc := newWebhookTestService(&repo.webhookRepoFake, producer)
		svc.repo = repo
		svc.redisClient = rds

		ctx := context.Background()

		// Populate cache.
		_, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       []byte(`{}`),
		})
		require.NoError(t, err)
		require.Contains(t, rds.data, "webhook:cfg:"+whConfigID)

		// Update webhook (deactivate) -> invalidates cache.
		inactive := false
		_, err = svc.UpdateWebhook(ctx, whWorkspaceID, whConfigID, &requests.UpdateWebhookRequest{IsActive: &inactive})
		require.NoError(t, err)
		assert.NotContains(t, rds.data, "webhook:cfg:"+whConfigID)

		// Next ingest reloads fresh inactive config from DB and rejects with 403.
		_, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       []byte(`{}`),
		})
		assertDomainStatus(t, err, http.StatusForbidden)
		assert.Equal(t, 2, repo.configLookups)
		assert.Contains(t, rds.data, "webhook:cfg:"+whConfigID)

		// Delete webhook -> invalidates cache; next ingest hits DB and negative-caches NOT_FOUND.
		require.NoError(t, svc.DeleteWebhook(ctx, whWorkspaceID, whConfigID))
		assert.NotContains(t, rds.data, "webhook:cfg:"+whConfigID)

		_, err = svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       []byte(`{}`),
		})
		assertDomainStatus(t, err, http.StatusNotFound)
		assert.Equal(t, 3, repo.configLookups)
		assert.Equal(t, "NOT_FOUND", rds.data["webhook:cfg:"+whConfigID])
	})

	t.Run("DB error is not negative cached", func(t *testing.T) {
		repo := &countingIngestRepo{
			ingestRepoFake: ingestRepoFake{webhookRepoFake: webhookRepoFake{config: newWebhookConfig(nil, nil)}},
			getConfigErr:   errors.New("postgres temporary failure"),
		}
		producer := &webhookProducerFake{}
		rds := &ttlRecordingRedis{memRedisClient: memRedisClient{data: map[string]string{}}}
		svc := newWebhookTestService(&repo.webhookRepoFake, producer)
		svc.repo = repo
		svc.redisClient = rds

		ctx := context.Background()

		_, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       []byte(`{}`),
		})
		require.Error(t, err)
		assert.NotContains(t, rds.data, "webhook:cfg:"+whConfigID)

		// Clear DB error -> next call queries DB and succeeds.
		repo.getConfigErr = nil
		resp, err := svc.IngestWebhook(ctx, &requests.WebhookIngestRequest{
			EndpointID: whConfigID,
			Body:       []byte(`{}`),
		})
		require.NoError(t, err)
		assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
		assert.Equal(t, 2, repo.configLookups)
	})
}

func TestIngestWebhook_EncryptedAuthSecretAndRotation(t *testing.T) {
	const oldKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const newKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const rawSecret = "whsec_super_secret_123456"

	encSecret, err := utils.EncryptV1WithKey(rawSecret, oldKey)
	require.NoError(t, err)

	config := newWebhookConfig(nil, nil)
	config.Auth = models.Base64JSONB{"type": "hmac", "secret": encSecret}
	svc, _, _ := newIngestTestService(config)
	svc.config.EncryptionKey = newKey
	svc.config.EncryptionKeyPrevious = oldKey

	body := []byte(`{"email":"a@example.com"}`)
	resp, err := svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: whConfigID,
		Body:       body,
		Signature:  "sha256=" + hex.EncodeToString(signWebhookPayload(body, rawSecret)),
	})
	require.NoError(t, err)
	assert.Equal(t, responses.WebhookIngestStatusAccepted, resp.Status)
	assert.Equal(t, encSecret, config.Auth["secret"], "stored encrypted secret must not be mutated in memory")

	// Without EncryptionKeyPrevious, decryption fails closed.
	svc.config.EncryptionKeyPrevious = ""
	_, err = svc.IngestWebhook(context.Background(), &requests.WebhookIngestRequest{
		EndpointID: whConfigID,
		Body:       body,
		Signature:  "sha256=" + hex.EncodeToString(signWebhookPayload(body, rawSecret)),
	})
	assertDomainStatus(t, err, http.StatusUnauthorized)
}

func TestWebhookSchemaReferencePolicy(t *testing.T) {
	for _, ref := range []string{"http://schema.invalid/example", "https://schema.invalid/example", "file:///etc/passwd", "relative.json", "#/definitions/Foo", "#"} {
		t.Run(ref, func(t *testing.T) {
			schema := map[string]any{"allOf": []any{map[string]any{"$ref": ref}}}
			assert.Equal(t, ref[0] == '#', webhookSchemaReferencesAreLocal(schema))
		})
	}
	schema := models.Base64JSONB{
		"definitions": map[string]any{"Foo": map[string]any{"type": "object"}},
		"$ref":        "#/definitions/Foo",
	}
	require.NoError(t, validateWebhookPayload(schema, map[string]any{}))
}
