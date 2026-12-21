package provider_cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestIsEnrichmentAction(t *testing.T) {
	m := &EnrichmentCacheManager{}

	tests := []struct {
		name       string
		categories []string
		want       bool
	}{
		{"nil action registry", nil, false},
		{"no categories", []string{}, false},
		{"only CRM category", []string{"crm", "contact"}, false},
		{"only utility category", []string{"ai", "utility"}, false},
		{"lowercase enrichment", []string{"enrichment"}, true},
		{"data-enrichment", []string{"data-enrichment", "contact", "phone"}, true},
		{"mixed case enrichment", []string{"Enrichment", "Company"}, true},
		{"enrichment substring in compound", []string{"content", "scraping", "enrichment"}, true},
		{"CRM with enrichment token", []string{"crm", "enrichment"}, true},
		{"data-processing only", []string{"data-processing", "analytics"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var reg *entities.ActionRegistry
			if tt.categories != nil {
				reg = &entities.ActionRegistry{Categories: pq.StringArray(tt.categories)}
			}
			got := m.IsEnrichmentAction(reg)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestShouldCache_GatesOnEnrichmentCategory(t *testing.T) {
	m := &EnrichmentCacheManager{}
	body := []byte(`{"result":"ok"}`)

	enrichmentAction := &entities.ActionRegistry{
		Categories: pq.StringArray{"enrichment", "email"},
	}
	crmAction := &entities.ActionRegistry{
		Categories: pq.StringArray{"crm", "contact"},
	}

	require.True(t, m.ShouldCache(enrichmentAction, body, 200, nil),
		"enrichment action with 2xx response should cache")
	require.False(t, m.ShouldCache(crmAction, body, 200, nil),
		"CRM action must never cache even on 2xx")
}

func TestShouldCache_RejectsErrorsForEnrichmentAction(t *testing.T) {
	m := &EnrichmentCacheManager{}
	enrichmentAction := &entities.ActionRegistry{
		Categories: pq.StringArray{"enrichment"},
	}
	body := []byte(`{"result":"ok"}`)

	tests := []struct {
		name       string
		body       []byte
		statusCode int
		err        error
		want       bool
	}{
		{"2xx success body", body, 200, nil, true},
		{"upstream error present", body, 200, errors.New("upstream fail"), false},
		{"4xx status", body, 400, nil, false},
		{"404 not-found", body, 404, nil, false},
		{"5xx status", body, 500, nil, false},
		{"empty body", []byte{}, 200, nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := m.ShouldCache(enrichmentAction, tt.body, tt.statusCode, tt.err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestShouldCache_NilActionRegistry(t *testing.T) {
	m := &EnrichmentCacheManager{}
	require.False(t, m.ShouldCache(nil, []byte(`{}`), 200, nil),
		"nil action registry must not cache — IsEnrichmentAction returns false")
}

type stubCacheRepo struct {
	entries       []*entities.EnrichmentCache
	lastSet       *entities.EnrichmentCache
	deletedCalled bool
	deletedProv   string
	deletedAction string
}

func (r *stubCacheRepo) Get(_ context.Context, _, _, _ string) (*entities.EnrichmentCache, error) {
	return nil, nil
}
func (r *stubCacheRepo) Set(_ context.Context, entry *entities.EnrichmentCache) error {
	r.lastSet = entry
	return nil
}
func (r *stubCacheRepo) SetRevalidating(_ context.Context, _ string, _ bool) error { return nil }
func (r *stubCacheRepo) IncrementHitCount(_ context.Context, _ string) error       { return nil }
func (r *stubCacheRepo) DeleteExpired(_ context.Context) (int64, error)            { return 0, nil }
func (r *stubCacheRepo) GetByProviderActionType(_ context.Context, _, _ string) ([]*entities.EnrichmentCache, error) {
	return r.entries, nil
}
func (r *stubCacheRepo) GetStaleRevalidatingEntries(_ context.Context, _ int) ([]*entities.EnrichmentCache, error) {
	return nil, nil
}
func (r *stubCacheRepo) DeleteByProviderActionType(_ context.Context, provider, actionType string) (int64, error) {
	r.deletedCalled = true
	r.deletedProv = provider
	r.deletedAction = actionType
	return int64(len(r.entries)), nil
}

type stubCacheRedis struct {
	clients.RedisClient
	deletedKeys []string
	setKeys     []string
}

func (r *stubCacheRedis) Get(_ context.Context, _ string, _ *string) error {
	return errors.New("miss")
}
func (r *stubCacheRedis) Set(_ context.Context, key string, _ string, _ time.Duration) error {
	r.setKeys = append(r.setKeys, key)
	return nil
}
func (r *stubCacheRedis) Del(_ context.Context, key string) error {
	r.deletedKeys = append(r.deletedKeys, key)
	return nil
}

func TestEnrichmentCache_CategoryTTLs(t *testing.T) {
	repo := &stubCacheRepo{}
	redisMock := &stubCacheRedis{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	m := NewEnrichmentCacheManager(repo, redisMock, logger)

	require.Equal(t, 7, m.TTLDaysForAction("zerobounce", "verify_email"))
	require.Equal(t, 7, m.TTLDaysForAction("apollo", "find_contact"))
	require.Equal(t, 30, m.TTLDaysForAction("clearbit", "enrich_company"))
	require.Equal(t, 30, m.TTLDaysForAction("builtwith", "domain_lookup"))
	require.Equal(t, 14, m.TTLDaysForAction("custom", "generic_lookup"))

	err := m.Set(context.Background(), "zerobounce", "verify_email", map[string]any{"email": "a@b.com"}, `{"ok":true}`, `{"ok":true}`)
	require.NoError(t, err)
	require.NotNil(t, repo.lastSet)
	require.Equal(t, 7, repo.lastSet.TtlDays)
}

func TestEnrichmentCache_InvalidateCacheDeletesRedisAndPostgres(t *testing.T) {
	repo := &stubCacheRepo{
		entries: []*entities.EnrichmentCache{
			{ID: "1", Provider: "apollo", ActionType: "enrich_person", InputHash: "hash1"},
			{ID: "2", Provider: "apollo", ActionType: "enrich_person", InputHash: "hash2"},
		},
	}
	redisMock := &stubCacheRedis{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	m := NewEnrichmentCacheManager(repo, redisMock, logger)

	err := m.InvalidateCache(context.Background(), "apollo", "enrich_person")
	require.NoError(t, err)
	require.True(t, repo.deletedCalled, "InvalidateCache must delete entries from PostgreSQL")
	require.Equal(t, "apollo", repo.deletedProv)
	require.Equal(t, "enrich_person", repo.deletedAction)

	kg := utils.NewCacheKeyGenerator()
	require.ElementsMatch(t, []string{
		kg.GenerateRedisKey("apollo", "enrich_person", "hash1"),
		kg.GenerateRedisKey("apollo", "enrich_person", "hash2"),
	}, redisMock.deletedKeys)
}

func TestEnrichmentCache_OptIn48hNotFoundCache(t *testing.T) {
	repo := &stubCacheRepo{}
	redisMock := &stubCacheRedis{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	m := NewEnrichmentCacheManager(repo, redisMock, logger)

	err := m.SetNotFound(context.Background(), "apollo", "enrich_person", map[string]any{"email": "missing@x.com"}, `{"found":false}`)
	require.NoError(t, err)
	require.NotNil(t, repo.lastSet)
	require.True(t, m.IsNotFoundEntry(repo.lastSet))
	require.Equal(t, 2, repo.lastSet.TtlDays)
	ttl := repo.lastSet.ExpiresAt.Sub(repo.lastSet.EnrichedAt)
	require.InDelta(t, (48 * time.Hour).Seconds(), ttl.Seconds(), 5.0)

	normal := "normal-json"
	require.False(t, m.IsNotFoundEntry(&entities.EnrichmentCache{ResultNormalized: &normal}))
}
