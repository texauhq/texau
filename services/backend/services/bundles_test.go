package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
)

var uuidPattern = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

// bundleMemRepo is a transactional in-memory repository for bundle export/import tests.
type bundleMemRepo struct {
	nopRepo

	mu             sync.Mutex
	packagesByID   map[string]*models.ActionPackage
	packagesByKey  map[string]*models.ActionPackage
	actionsByID    map[string]*models.ActionRegistry
	actionsByKey   map[string]*models.ActionRegistry
	wfByID         map[string]*models.WaterfallTemplate
	wfByKey        map[string]*models.WaterfallTemplate
	failNextAction error
}

func newBundleMemRepo() *bundleMemRepo {
	return &bundleMemRepo{
		packagesByID:  make(map[string]*models.ActionPackage),
		packagesByKey: make(map[string]*models.ActionPackage),
		actionsByID:   make(map[string]*models.ActionRegistry),
		actionsByKey:  make(map[string]*models.ActionRegistry),
		wfByID:        make(map[string]*models.WaterfallTemplate),
		wfByKey:       make(map[string]*models.WaterfallTemplate),
	}
}

func clonePackage(p *models.ActionPackage) *models.ActionPackage {
	if p == nil {
		return nil
	}
	cp := *p
	if p.Description != nil {
		d := *p.Description
		cp.Description = &d
	}
	if p.IconURL != nil {
		u := *p.IconURL
		cp.IconURL = &u
	}
	cp.Categories = append(models.StringArray(nil), p.Categories...)
	cp.TestConfig = append(json.RawMessage(nil), p.TestConfig...)
	cp.AuthConfig = append(json.RawMessage(nil), p.AuthConfig...)
	return &cp
}

func cloneAction(a *models.ActionRegistry) *models.ActionRegistry {
	if a == nil {
		return nil
	}
	cp := *a
	if a.Description != nil {
		v := *a.Description
		cp.Description = &v
	}
	if a.RagDescription != nil {
		v := *a.RagDescription
		cp.RagDescription = &v
	}
	if a.PackageID != nil {
		v := *a.PackageID
		cp.PackageID = &v
	}
	if a.Type != nil {
		v := *a.Type
		cp.Type = &v
	}
	if a.OrganizationID != nil {
		v := *a.OrganizationID
		cp.OrganizationID = &v
	}
	if a.IconURL != nil {
		v := *a.IconURL
		cp.IconURL = &v
	}
	if a.DocumentationURL != nil {
		v := *a.DocumentationURL
		cp.DocumentationURL = &v
	}
	cp.Categories = append(models.StringArray(nil), a.Categories...)
	cp.DataSemanticType = append(models.StringArray(nil), a.DataSemanticType...)
	cp.InputParameterSchema = append(models.JSONBRaw(nil), a.InputParameterSchema...)
	cp.OutputParameterSchema = append(models.JSONBRaw(nil), a.OutputParameterSchema...)
	cp.PricingConfig = append(models.JSONBRaw(nil), a.PricingConfig...)
	cp.ActionLabels = append(models.JSONBRaw(nil), a.ActionLabels...)
	cp.ActionConfig = append(models.JSONBRaw(nil), a.ActionConfig...)
	cp.PollingConfig = append(models.JSONBRaw(nil), a.PollingConfig...)
	cp.Package = clonePackage(a.Package)
	return &cp
}

func cloneWaterfall(w *models.WaterfallTemplate) *models.WaterfallTemplate {
	if w == nil {
		return nil
	}
	cp := *w
	cp.Tags = append(models.StringArray(nil), w.Tags...)
	cp.ActionSequence = append(models.StringArray(nil), w.ActionSequence...)
	cp.AggregatedInputMapping = append(json.RawMessage(nil), w.AggregatedInputMapping...)
	cp.AggregatedOutputMapping = append(json.RawMessage(nil), w.AggregatedOutputMapping...)
	cp.ActionOutputFields = append(json.RawMessage(nil), w.ActionOutputFields...)
	cp.AdditionalSettings = append(json.RawMessage(nil), w.AdditionalSettings...)
	cp.RunSettings = append(json.RawMessage(nil), w.RunSettings...)
	return &cp
}

func (r *bundleMemRepo) seedPackage(p *models.ActionPackage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.ID == "" {
		p.ID = uuid.Must(uuid.NewV7()).String()
	}
	cp := clonePackage(p)
	r.packagesByID[cp.ID] = cp
	r.packagesByKey[cp.PackageKey] = cp
}

func (r *bundleMemRepo) seedAction(a *models.ActionRegistry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a.ID == "" {
		a.ID = uuid.Must(uuid.NewV7()).String()
	}
	cp := cloneAction(a)
	if cp.Package == nil && cp.PackageID != nil {
		if pkg, ok := r.packagesByID[*cp.PackageID]; ok {
			cp.Package = clonePackage(pkg)
		}
	}
	r.actionsByID[cp.ID] = cp
	r.actionsByKey[cp.ActionKey] = cp
}

func (r *bundleMemRepo) seedWaterfall(w *models.WaterfallTemplate) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	cp := cloneWaterfall(w)
	r.wfByID[cp.ID] = cp
	r.wfByKey[cp.TemplateKey] = cp
}

// WithTransaction snapshots state and rolls back on error.
func (r *bundleMemRepo) WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	r.mu.Lock()
	snapPkgID := make(map[string]*models.ActionPackage, len(r.packagesByID))
	snapPkgKey := make(map[string]*models.ActionPackage, len(r.packagesByKey))
	for k, v := range r.packagesByID {
		cp := clonePackage(v)
		snapPkgID[k] = cp
		snapPkgKey[cp.PackageKey] = cp
	}
	snapActID := make(map[string]*models.ActionRegistry, len(r.actionsByID))
	snapActKey := make(map[string]*models.ActionRegistry, len(r.actionsByKey))
	for k, v := range r.actionsByID {
		cp := cloneAction(v)
		snapActID[k] = cp
		snapActKey[cp.ActionKey] = cp
	}
	snapWfID := make(map[string]*models.WaterfallTemplate, len(r.wfByID))
	snapWfKey := make(map[string]*models.WaterfallTemplate, len(r.wfByKey))
	for k, v := range r.wfByID {
		cp := cloneWaterfall(v)
		snapWfID[k] = cp
		snapWfKey[cp.TemplateKey] = cp
	}
	r.mu.Unlock()

	if err := fn(ctx); err != nil {
		r.mu.Lock()
		r.packagesByID = snapPkgID
		r.packagesByKey = snapPkgKey
		r.actionsByID = snapActID
		r.actionsByKey = snapActKey
		r.wfByID = snapWfID
		r.wfByKey = snapWfKey
		r.mu.Unlock()
		return err
	}
	return nil
}

func (r *bundleMemRepo) GetActionPackageByKey(_ context.Context, packageKey string) (*models.ActionPackage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pkg, ok := r.packagesByKey[packageKey]
	if !ok {
		return nil, nil
	}
	return clonePackage(pkg), nil
}

func (r *bundleMemRepo) GetPackageByID(_ context.Context, packageID string) (*models.ActionPackage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pkg, ok := r.packagesByID[packageID]
	if !ok {
		return nil, nil
	}
	return clonePackage(pkg), nil
}

func (r *bundleMemRepo) CreatePackage(_ context.Context, pkg *models.ActionPackage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.packagesByKey[pkg.PackageKey]; exists {
		return errors.New("duplicate packageKey")
	}
	if pkg.ID == "" {
		pkg.ID = uuid.Must(uuid.NewV7()).String()
	}
	cp := clonePackage(pkg)
	r.packagesByID[cp.ID] = cp
	r.packagesByKey[cp.PackageKey] = cp
	return nil
}

func (r *bundleMemRepo) UpdatePackage(_ context.Context, id string, updates map[string]interface{}) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	pkg, ok := r.packagesByID[id]
	if !ok {
		return errors.New("package not found")
	}
	if v, ok := updates["displayName"].(string); ok {
		pkg.DisplayName = v
	}
	if v, ok := updates["description"]; ok {
		switch tv := v.(type) {
		case string:
			pkg.Description = &tv
		case *string:
			pkg.Description = tv
		}
	}
	if v, ok := updates["iconUrl"]; ok {
		switch tv := v.(type) {
		case string:
			pkg.IconURL = &tv
		case *string:
			pkg.IconURL = tv
		}
	}
	if v, ok := updates["categories"].(models.StringArray); ok {
		pkg.Categories = append(models.StringArray(nil), v...)
	}
	if v, ok := updates["authConfig"].(json.RawMessage); ok {
		pkg.AuthConfig = append(json.RawMessage(nil), v...)
	}
	if v, ok := updates["testConfig"].(json.RawMessage); ok {
		pkg.TestConfig = append(json.RawMessage(nil), v...)
	}
	if v, ok := updates["isActive"].(bool); ok {
		pkg.IsActive = v
	}
	if v, ok := updates["isTexauProvided"].(bool); ok {
		pkg.IsTexauProvided = v
	}
	if v, ok := updates["isSystemPackage"].(bool); ok {
		pkg.IsSystemPackage = v
	}
	return nil
}

func (r *bundleMemRepo) GetActionsByPackageID(_ context.Context, packageID string) ([]models.ActionRegistry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []models.ActionRegistry
	for _, a := range r.actionsByID {
		if a.PackageID != nil && *a.PackageID == packageID {
			out = append(out, *cloneAction(a))
		}
	}
	return out, nil
}

func (r *bundleMemRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.actionsByID[id]
	if !ok {
		return nil, errors.New("action not found")
	}
	return cloneAction(a), nil
}

func (r *bundleMemRepo) GetActionsByIDs(_ context.Context, ids []string) ([]models.ActionRegistry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []models.ActionRegistry
	for _, id := range ids {
		if a, ok := r.actionsByID[id]; ok {
			out = append(out, *cloneAction(a))
		}
	}
	return out, nil
}

func (r *bundleMemRepo) GetActionsByKeys(_ context.Context, keys []string) ([]models.ActionRegistry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []models.ActionRegistry
	for _, k := range keys {
		if a, ok := r.actionsByKey[k]; ok {
			out = append(out, *cloneAction(a))
		}
	}
	return out, nil
}

func (r *bundleMemRepo) CreateAction(_ context.Context, action *models.ActionRegistry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failNextAction != nil {
		err := r.failNextAction
		r.failNextAction = nil
		return err
	}
	if _, exists := r.actionsByKey[action.ActionKey]; exists {
		return errors.New("duplicate actionKey")
	}
	if action.ID == "" {
		action.ID = uuid.Must(uuid.NewV7()).String()
	}
	cp := cloneAction(action)
	if cp.PackageID != nil {
		if pkg, ok := r.packagesByID[*cp.PackageID]; ok {
			cp.Package = clonePackage(pkg)
		}
	}
	r.actionsByID[cp.ID] = cp
	r.actionsByKey[cp.ActionKey] = cp
	return nil
}

func (r *bundleMemRepo) UpdateAction(_ context.Context, id string, action *models.ActionRegistry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.actionsByID[id]; !ok {
		return errors.New("action not found")
	}
	cp := cloneAction(action)
	cp.ID = id
	if cp.PackageID != nil {
		if pkg, ok := r.packagesByID[*cp.PackageID]; ok {
			cp.Package = clonePackage(pkg)
		}
	}
	r.actionsByID[id] = cp
	r.actionsByKey[cp.ActionKey] = cp
	return nil
}

func (r *bundleMemRepo) GetWaterfallTemplateByKey(_ context.Context, templateKey string) (*models.WaterfallTemplate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.wfByKey[templateKey]
	if !ok {
		return nil, nil
	}
	return cloneWaterfall(w), nil
}

func (r *bundleMemRepo) CreateWaterfallTemplate(_ context.Context, template *models.WaterfallTemplate) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if template.ID == "" {
		template.ID = uuid.Must(uuid.NewV7()).String()
	}
	cp := cloneWaterfall(template)
	r.wfByID[cp.ID] = cp
	r.wfByKey[cp.TemplateKey] = cp
	return nil
}

func (r *bundleMemRepo) UpdateWaterfallTemplate(_ context.Context, template *models.WaterfallTemplate) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.wfByID[template.ID]; !ok {
		return errors.New("waterfall not found")
	}
	cp := cloneWaterfall(template)
	r.wfByID[cp.ID] = cp
	r.wfByKey[cp.TemplateKey] = cp
	return nil
}

// spyRedis records Del calls so tests verify post-commit cache invalidation.
type spyRedis struct {
	mu      sync.Mutex
	deleted []string
}

func (s *spyRedis) Get(context.Context, string) (string, error)              { return "", nil }
func (s *spyRedis) Set(context.Context, string, string, time.Duration) error { return nil }
func (s *spyRedis) SetNX(context.Context, string, string, time.Duration) (bool, error) {
	return true, nil
}
func (s *spyRedis) Del(_ context.Context, keys ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, keys...)
	return nil
}
func (s *spyRedis) GetDel(context.Context, string) (string, error)   { return "", nil }
func (s *spyRedis) Exists(context.Context, ...string) (int64, error) { return 0, nil }
func (s *spyRedis) Publish(context.Context, string, string) error    { return nil }
func (s *spyRedis) Close() error                                     { return nil }
func (s *spyRedis) GetRawClient() *redis.Client                      { return nil }
func (s *spyRedis) DeleteByPattern(context.Context, string) error    { return nil }
func (s *spyRedis) IncrExpire(context.Context, string, time.Duration) (int64, error) {
	return 1, nil
}
func (s *spyRedis) deletedKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.deleted...)
}

func newBundleTestService(repo *bundleMemRepo, rc clients.RedisClient) *service {
	base := logrus.New()
	base.SetOutput(io.Discard)
	return &service{
		repo:        repo,
		redisClient: rc,
		logger:      &clients.Logger{Logger: base},
	}
}

func strPtrTest(s string) *string { return &s }

func validPackageSpec(key string) bundlevalidator.PackageSpec {
	return bundlevalidator.PackageSpec{
		PackageKey:   key,
		DisplayName:  "Acme CRM",
		Description:  "Acme CRM integration",
		Categories:   []string{"crm"},
		AllowedHosts: []string{"api.acme.example"},
		AuthConfig: map[string]any{
			"type":       "api_key",
			"headerName": "X-API-Key",
		},
		TestConfig: map[string]any{
			"endpoint": "https://api.acme.example/v1/me",
			"method":   "GET",
		},
		IsActive: boolPtr(true),
	}
}

func validActionSpec(actionKey, packageKey string) bundlevalidator.ActionSpec {
	return bundlevalidator.ActionSpec{
		ActionKey:   actionKey,
		ActionName:  actionKey,
		DisplayName: "Enrich Lead",
		Description: "Enriches a lead via Acme API",
		PackageKey:  packageKey,
		Type:        "api",
		Categories:  []string{"enrichment"},
		InputParameterSchema: []map[string]any{
			{
				"name":             "email",
				"type":             "string",
				"displayName":      "Email",
				"description":      "Lead email address",
				"optional":         false,
				"dataSemanticType": "email",
			},
		},
		OutputParameterSchema: []map[string]any{
			{
				"name":             "lead_id",
				"type":             "string",
				"displayName":      "Lead ID",
				"description":      "CRM lead identifier",
				"outputPath":       "data.lead_id",
				"dataSemanticType": "id",
			},
		},
		ActionConfig: map[string]any{
			"url":    "https://api.acme.example/v1/leads/enrich",
			"method": "POST",
			"headers": map[string]any{
				"X-API-Key": "{{api_key}}",
			},
			"body": map[string]any{
				"email": "{{email}}",
			},
		},
		IsActive: boolPtr(true),
		IsPublic: boolPtr(true),
	}
}

func TestBundleExport_RewritesUUIDsToKeysAndDropsSecrets(t *testing.T) {
	repo := newBundleMemRepo()
	pkgID := uuid.Must(uuid.NewV7()).String()
	listActionID := uuid.Must(uuid.NewV7()).String()
	addActionID := uuid.Must(uuid.NewV7()).String()
	wfID := uuid.Must(uuid.NewV7()).String()
	orgID := uuid.Must(uuid.NewV7()).String()
	secretKeyID := uuid.Must(uuid.NewV7()).String()
	apiType := "api"

	repo.seedPackage(&models.ActionPackage{
		ID:          pkgID,
		PackageKey:  "acme-crm",
		DisplayName: "Acme CRM",
		Description: strPtrTest("Acme CRM integration"),
		Categories:  models.StringArray{"crm"},
		AuthConfig: json.RawMessage(`{
			"type": "api_key",
			"headerName": "X-API-Key",
			"apiKey": "` + "sk_" + "live_" + "secret_12345" + `"
		}`),
		TestConfig: json.RawMessage(`{
			"endpoint": "https://api.acme.example/v1/me",
			"method": "GET",
			"allowedHosts": ["api.acme.example"],
			"headers": {
				"Authorization": "` + "Bea" + "rer " + "sk_" + "live_" + "secret_12345" + `",
				"Accept": "application/json"
			}
		}`),
		IsActive: true,
	})

	repo.seedAction(&models.ActionRegistry{
		ID:                    listActionID,
		ActionKey:             "acme-list-campaigns",
		ActionName:            "acme-list-campaigns",
		DisplayName:           "List Campaigns",
		PackageID:             &pkgID,
		OrganizationID:        &orgID,
		Type:                  &apiType,
		Categories:            models.StringArray{"crm"},
		OutputParameterSchema: models.JSONBRaw(`[{"name":"id","type":"string","displayName":"ID","description":"Campaign ID","dataSemanticType":"id"},{"name":"name","type":"string","displayName":"Name","description":"Campaign Name","dataSemanticType":"text"}]`),
		ActionConfig:          models.JSONBRaw(`{"url":"https://api.acme.example/v1/campaigns","method":"GET","headers":{"X-API-Key":"{{apiKey}}"}}`),
		IsActive:              true,
		IsPublic:              true,
	})

	repo.seedAction(&models.ActionRegistry{
		ID:             addActionID,
		ActionKey:      "acme-add-lead",
		ActionName:     "acme-add-lead",
		DisplayName:    "Add Lead",
		PackageID:      &pkgID,
		OrganizationID: &orgID,
		Type:           &apiType,
		Categories:     models.StringArray{"crm"},
		InputParameterSchema: models.JSONBRaw(`[{
			"name": "campaignId",
			"type": "dynamic_select",
			"displayName": "Campaign",
			"description": "Target campaign",
			"optional": false,
			"dataSemanticType": "id",
			"selectConfig": {
				"actionId": "` + listActionID + `",
				"labelPath": "name",
				"valuePath": "id",
				"valueType": "string"
			}
		}]`),
		OutputParameterSchema: models.JSONBRaw(`[{"name":"lead_id","type":"string","displayName":"Lead ID","description":"Lead ID","dataSemanticType":"id"}]`),
		ActionConfig: models.JSONBRaw(`{
			"url": "https://api.acme.example/v1/leads",
			"method": "POST",
			"headers": {
				"X-API-Key": "{{apiKey}}",
				"Authorization": "` + "Bea" + "rer " + "hardcoded_secret_token" + `"
			}
		}`),
		IsActive: true,
		IsPublic: true,
	})

	repo.seedWaterfall(&models.WaterfallTemplate{
		ID:                 wfID,
		TemplateKey:        "acme-lead-waterfall",
		TemplateName:       "Acme Lead Waterfall",
		Category:           strPtrTest("crm"),
		StopOnFirstSuccess: true,
		ActionSequence:     models.StringArray{addActionID},
		ActionOutputFields: json.RawMessage(`{"` + addActionID + `":"lead_id"}`),
		ValidationConfig: map[string]any{
			"enabled":      true,
			"provider_key": "acme-crm",
			"account_selection": map[string]any{
				"use_texau_account": true,
				"custom_api_key_id": secretKeyID,
			},
		},
		IsActive: true,
		IsPublic: true,
	})

	svc := newBundleTestService(repo, nil)
	bundle, err := svc.ExportBundle(context.Background(), BundleExportParams{
		PackageKey:   "acme-crm",
		WaterfallKey: "acme-lead-waterfall",
	})
	require.NoError(t, err)
	require.NotNil(t, bundle)

	assert.Equal(t, bundlevalidator.BundleFormat, bundle.Format)
	assert.Equal(t, bundlevalidator.BundleVersion, bundle.Version)
	_, err = time.Parse(time.RFC3339, bundle.ExportedAt)
	assert.NoError(t, err, "exportedAt should be valid RFC3339")

	raw, err := json.Marshal(bundle)
	require.NoError(t, err)
	rawStr := string(raw)

	assert.False(t, uuidPattern.MatchString(rawStr), "exported bundle must contain zero UUIDs, got: %s", rawStr)
	assert.NotContains(t, rawStr, "sk_live_secret_12345", "exported bundle must strip raw secrets")
	assert.NotContains(t, rawStr, "hardcoded_secret_token", "exported bundle must strip hardcoded auth headers")
	assert.NotContains(t, rawStr, "custom_api_key_id", "exported bundle must strip instance-local custom_api_key_id")
	assert.Contains(t, rawStr, "{{apiKey}}", "exported bundle must preserve credential template placeholders")

	// Verify dynamic_select rewritten to actionKey
	var foundAdd *bundlevalidator.ActionSpec
	for i := range bundle.Actions {
		if bundle.Actions[i].ActionKey == "acme-add-lead" {
			foundAdd = &bundle.Actions[i]
		}
	}
	require.NotNil(t, foundAdd)
	assert.Equal(t, "acme-crm", foundAdd.PackageKey)
	require.Len(t, foundAdd.InputParameterSchema, 1)
	selCfg, ok := foundAdd.InputParameterSchema[0]["selectConfig"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "acme-list-campaigns", selCfg["actionKey"])
	_, hasActionID := selCfg["actionId"]
	assert.False(t, hasActionID, "selectConfig.actionId must be removed on export")

	// Verify waterfall rewritten to action keys
	require.Len(t, bundle.Waterfalls, 1)
	assert.Equal(t, []string{"acme-add-lead"}, bundle.Waterfalls[0].ActionSequence)
	assert.Equal(t, "lead_id", bundle.Waterfalls[0].ActionOutputFields["acme-add-lead"])
}

func TestBundleImport_DryRunAndPartialSkip(t *testing.T) {
	repo := newBundleMemRepo()
	existingPkgID := uuid.Must(uuid.NewV7()).String()
	repo.seedPackage(&models.ActionPackage{
		ID:          existingPkgID,
		PackageKey:  "acme-crm",
		DisplayName: "Existing Acme CRM",
		Categories:  models.StringArray{"crm"},
		AuthConfig:  json.RawMessage(`{"type":"api_key","headerName":"X-API-Key"}`),
		TestConfig:  json.RawMessage(`{"endpoint":"https://api.acme.example/v1/me","method":"GET","allowedHosts":["api.acme.example"]}`),
		IsActive:    true,
	})

	rc := &spyRedis{}
	svc := newBundleTestService(repo, rc)

	bundle := &bundlevalidator.IntegrationBundle{
		Format:   bundlevalidator.BundleFormat,
		Version:  bundlevalidator.BundleVersion,
		Packages: []bundlevalidator.PackageSpec{validPackageSpec("acme-crm")},
		Actions:  []bundlevalidator.ActionSpec{validActionSpec("acme-enrich-lead", "acme-crm")},
	}

	// 1. Dry-run returns diff + outboundHosts without DB writes or Redis invalidation
	dryRes, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:    true,
		Overwrite: false,
	})
	require.NoError(t, err)
	assert.True(t, dryRes.Valid)
	assert.True(t, dryRes.DryRun)
	assert.Equal(t, []string{"api.acme.example"}, dryRes.OutboundHosts)
	require.Len(t, dryRes.Items, 2)
	assert.Equal(t, BundleImportActionSkip, dryRes.Items[0].Action)
	assert.Equal(t, BundleImportActionCreate, dryRes.Items[1].Action)
	assert.Empty(t, repo.actionsByKey, "dryRun=true must not write actions to DB")
	assert.Empty(t, rc.deletedKeys(), "dryRun=true must not invalidate Redis")

	// 2. Real import with overwrite=false skips existing package and creates new action under it
	res, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:    false,
		Overwrite: false,
	})
	require.NoError(t, err)
	assert.True(t, res.Valid)
	assert.False(t, res.DryRun)
	require.Len(t, res.Items, 2)
	assert.Equal(t, BundleImportActionSkip, res.Items[0].Action)
	assert.Equal(t, BundleImportActionCreate, res.Items[1].Action)

	// Existing package displayName unchanged
	pkg, err := repo.GetActionPackageByKey(context.Background(), "acme-crm")
	require.NoError(t, err)
	assert.Equal(t, "Existing Acme CRM", pkg.DisplayName)

	// New action created under existing package ID
	acts, err := repo.GetActionsByKeys(context.Background(), []string{"acme-enrich-lead"})
	require.NoError(t, err)
	require.Len(t, acts, 1)
	require.NotNil(t, acts[0].PackageID)
	assert.Equal(t, existingPkgID, *acts[0].PackageID)
}

func TestBundleImport_AllOrNothingRollbackOnInvalid(t *testing.T) {
	t.Run("validation_failure_commits_zero_rows", func(t *testing.T) {
		repo := newBundleMemRepo()
		rc := &spyRedis{}
		svc := newBundleTestService(repo, rc)

		badAction := validActionSpec("acme-bad-action", "acme-crm")
		badAction.ActionConfig["url"] = "http://api.acme.example/v1/insecure" // non-HTTPS

		bundle := &bundlevalidator.IntegrationBundle{
			Format:   bundlevalidator.BundleFormat,
			Version:  bundlevalidator.BundleVersion,
			Packages: []bundlevalidator.PackageSpec{validPackageSpec("acme-crm")},
			Actions:  []bundlevalidator.ActionSpec{badAction},
		}

		res, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
			DryRun:    false,
			Overwrite: false,
		})
		require.NoError(t, err)
		assert.False(t, res.Valid)
		require.Len(t, res.Items, 2)
		assert.Equal(t, BundleImportActionInvalid, res.Items[1].Action)
		assert.NotEmpty(t, res.Items[1].Errors)
		assert.Empty(t, repo.packagesByKey, "no packages may be committed when any item is invalid")
		assert.Empty(t, repo.actionsByKey, "no actions may be committed when any item is invalid")
		assert.Empty(t, rc.deletedKeys(), "no Redis keys may be invalidated when aborted")
	})

	t.Run("tx_db_error_rolls_back_all_writes", func(t *testing.T) {
		repo := newBundleMemRepo()
		repo.failNextAction = errors.New("simulated db failure")
		rc := &spyRedis{}
		svc := newBundleTestService(repo, rc)

		bundle := &bundlevalidator.IntegrationBundle{
			Format:   bundlevalidator.BundleFormat,
			Version:  bundlevalidator.BundleVersion,
			Packages: []bundlevalidator.PackageSpec{validPackageSpec("acme-crm")},
			Actions:  []bundlevalidator.ActionSpec{validActionSpec("acme-enrich-lead", "acme-crm")},
		}

		_, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
			DryRun:    false,
			Overwrite: false,
		})
		require.Error(t, err)
		assert.Empty(t, repo.packagesByKey, "transaction must roll back package on action insert error")
		assert.Empty(t, repo.actionsByKey)
		assert.Empty(t, rc.deletedKeys(), "Redis must not be invalidated on rollback")
	})
}

func TestBundleImport_SystemPackageProtectionAndFieldPreservation(t *testing.T) {
	repo := newBundleMemRepo()
	pkgID := uuid.Must(uuid.NewV7()).String()
	actID := uuid.Must(uuid.NewV7()).String()
	apiType := "api"

	repo.seedPackage(&models.ActionPackage{
		ID:              pkgID,
		PackageKey:      "sys-crm",
		DisplayName:     "Original System CRM",
		Categories:      models.StringArray{"crm"},
		AuthConfig:      json.RawMessage(`{"type":"api_key","headerName":"X-API-Key"}`),
		TestConfig:      json.RawMessage(`{"endpoint":"https://api.acme.example/v1/me","method":"GET","allowedHosts":["api.acme.example"]}`),
		IsActive:        false, // instance-local operational flag
		IsTexauProvided: true,
		IsSystemPackage: true,
	})
	repo.seedAction(&models.ActionRegistry{
		ID:           actID,
		ActionKey:    "sys-enrich",
		ActionName:   "sys-enrich",
		DisplayName:  "Original Enrich",
		PackageID:    &pkgID,
		Type:         &apiType,
		Version:      3,
		Categories:   models.StringArray{"enrichment"},
		IsActive:     false,
		IsPublic:     false,
		UsageCount:   42,
		ActionConfig: models.JSONBRaw(`{"url":"https://api.acme.example/v1/leads","method":"POST"}`),
	})

	rc := &spyRedis{}
	svc := newBundleTestService(repo, rc)

	pkgSpec := validPackageSpec("sys-crm")
	pkgSpec.DisplayName = "Updated System CRM"
	pkgSpec.IsActive = boolPtr(true)
	pkgSpec.IsTexauProvided = false
	pkgSpec.IsSystemPackage = boolPtr(false)

	actSpec := validActionSpec("sys-enrich", "sys-crm")
	actSpec.DisplayName = "Updated Enrich"
	actSpec.IsActive = boolPtr(true)
	actSpec.IsPublic = boolPtr(true)
	actSpec.Version = 1

	bundle := &bundlevalidator.IntegrationBundle{
		Format:   bundlevalidator.BundleFormat,
		Version:  bundlevalidator.BundleVersion,
		Packages: []bundlevalidator.PackageSpec{pkgSpec},
		Actions:  []bundlevalidator.ActionSpec{actSpec},
	}

	// 1. overwrite=true WITHOUT allowSystemOverwrite=true must refuse
	refused, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:               false,
		Overwrite:            true,
		AllowSystemOverwrite: false,
	})
	require.NoError(t, err)
	assert.False(t, refused.Valid)
	require.Len(t, refused.Items, 2)
	assert.Equal(t, BundleImportActionInvalid, refused.Items[0].Action)
	foundCode := false
	for _, d := range refused.Items[0].Errors {
		if d.Code == "system_package_overwrite_forbidden" {
			foundCode = true
		}
	}
	assert.True(t, foundCode, "expected system_package_overwrite_forbidden error, got %+v", refused.Items[0].Errors)
	assert.Equal(t, "Original System CRM", repo.packagesByID[pkgID].DisplayName)
	assert.Equal(t, 3, repo.actionsByID[actID].Version)
	assert.Empty(t, rc.deletedKeys())

	// 1b. action-only bundle (omitting packages) with overwrite=true WITHOUT allowSystemOverwrite=true must also refuse
	actionOnlyBundle := &bundlevalidator.IntegrationBundle{
		Format:  bundlevalidator.BundleFormat,
		Version: bundlevalidator.BundleVersion,
		Actions: []bundlevalidator.ActionSpec{actSpec},
	}
	actionOnlyRefused, err := svc.ImportBundle(context.Background(), actionOnlyBundle, BundleImportOptions{
		DryRun:               false,
		Overwrite:            true,
		AllowSystemOverwrite: false,
	})
	require.NoError(t, err)
	assert.False(t, actionOnlyRefused.Valid, "action-only overwrite under system package must be refused without allowSystemOverwrite=true")
	require.Len(t, actionOnlyRefused.Items, 1)
	assert.Equal(t, BundleImportActionInvalid, actionOnlyRefused.Items[0].Action)
	foundActCode := false
	for _, d := range actionOnlyRefused.Items[0].Errors {
		if d.Code == "system_package_overwrite_forbidden" {
			foundActCode = true
		}
	}
	assert.True(t, foundActCode, "expected system_package_overwrite_forbidden on action-only bundle, got %+v", actionOnlyRefused.Items[0].Errors)
	assert.Equal(t, 3, repo.actionsByID[actID].Version, "system action version must remain unchanged")
	assert.Empty(t, rc.deletedKeys())

	// 2. overwrite=true WITH allowSystemOverwrite=true succeeds, preserves operational fields, increments version, invalidates Redis
	okRes, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:               false,
		Overwrite:            true,
		AllowSystemOverwrite: true,
	})
	require.NoError(t, err)
	assert.True(t, okRes.Valid)
	assert.Equal(t, BundleImportActionUpdate, okRes.Items[0].Action)
	assert.Equal(t, BundleImportActionUpdate, okRes.Items[1].Action)

	updatedPkg := repo.packagesByID[pkgID]
	assert.Equal(t, "Updated System CRM", updatedPkg.DisplayName)
	assert.False(t, updatedPkg.IsActive, "isActive must be preserved on overwrite")
	assert.True(t, updatedPkg.IsTexauProvided, "isTexauProvided must be preserved on overwrite")
	assert.True(t, updatedPkg.IsSystemPackage, "isSystemPackage must be preserved on overwrite")

	updatedAct := repo.actionsByID[actID]
	assert.Equal(t, "Updated Enrich", updatedAct.DisplayName)
	assert.False(t, updatedAct.IsActive, "action isActive must be preserved on overwrite")
	assert.False(t, updatedAct.IsPublic, "action isPublic must be preserved on overwrite")
	assert.Equal(t, 42, updatedAct.UsageCount, "action usageCount must be preserved on overwrite")
	assert.Equal(t, 4, updatedAct.Version, "action version must be incremented on overwrite")

	deleted := rc.deletedKeys()
	assert.Contains(t, deleted, "packageid:"+pkgID)
	assert.Contains(t, deleted, "actionid:"+actID)
	assert.Contains(t, deleted, "action:"+actID+":credits")
}

func TestBundleImport_LegacySeededPackageRoundTrip(t *testing.T) {
	repo := newBundleMemRepo()
	pkgID := uuid.Must(uuid.NewV7()).String()
	actID := uuid.Must(uuid.NewV7()).String()
	apiType := "api"

	repo.seedPackage(&models.ActionPackage{
		ID:              pkgID,
		PackageKey:      "PipedrivePackage",
		DisplayName:     "Pipedrive",
		Categories:      models.StringArray{"crm"},
		AuthConfig:      json.RawMessage(`{"type":"oauth2"}`),
		TestConfig:      json.RawMessage(`{"endpoint":"https://api.pipedrive.com/v1/users/me","method":"GET","allowedHosts":["api.pipedrive.com"]}`),
		IsActive:        true,
		IsSystemPackage: false,
	})
	repo.seedAction(&models.ActionRegistry{
		ID:                    actID,
		ActionKey:             "PipedriveCreateDeal",
		ActionName:            "PipedriveCreateDeal",
		DisplayName:           "Create Deal",
		PackageID:             &pkgID,
		Type:                  &apiType,
		Version:               1,
		Categories:            models.StringArray{"crm"},
		InputParameterSchema:  models.JSONBRaw(`[{"name":"title","type":"string","displayName":"Title","description":"Deal title","optional":false,"dataSemanticType":"text"}]`),
		OutputParameterSchema: models.JSONBRaw(`[{"name":"id","type":"string","displayName":"ID","description":"Deal ID","outputPath":"data.id","dataSemanticType":"id"}]`),
		ActionConfig:          models.JSONBRaw(`{"url":"https://api.pipedrive.com/v1/deals","method":"POST"}`),
		IsActive:              true,
		IsPublic:              true,
	})

	svc := newBundleTestService(repo, &spyRedis{})

	exported, err := svc.ExportBundle(context.Background(), BundleExportParams{
		PackageKey: "PipedrivePackage",
	})
	require.NoError(t, err)
	require.Len(t, exported.Packages, 1)
	require.Len(t, exported.Actions, 1)

	// Re-importing legacy DB-matched package succeeds with legacy_key_format warning
	reimported, err := svc.ImportBundle(context.Background(), exported, BundleImportOptions{
		DryRun:    false,
		Overwrite: true,
	})
	require.NoError(t, err)
	assert.True(t, reimported.Valid, "legacy seeded package round-trip should succeed, items: %+v", reimported.Items)
	hasLegacyWarn := false
	for _, w := range reimported.Items[0].Warnings {
		if w.Code == "legacy_key_format" {
			hasLegacyWarn = true
		}
	}
	assert.True(t, hasLegacyWarn, "expected legacy_key_format warning on legacy package, got %+v", reimported.Items[0].Warnings)

	// Brand-new PascalCase package (not in DB) must still be rejected
	newPascalBundle := &bundlevalidator.IntegrationBundle{
		Format:   bundlevalidator.BundleFormat,
		Version:  bundlevalidator.BundleVersion,
		Packages: []bundlevalidator.PackageSpec{validPackageSpec("BrandNewPascalPkg")},
	}
	rejected, err := svc.ImportBundle(context.Background(), newPascalBundle, BundleImportOptions{
		DryRun:    true,
		Overwrite: false,
	})
	require.NoError(t, err)
	assert.False(t, rejected.Valid, "brand-new PascalCase package key must be rejected")
	require.Len(t, rejected.Items, 1)
	assert.Equal(t, BundleImportActionInvalid, rejected.Items[0].Action)
	hasKeyErr := false
	for _, e := range rejected.Items[0].Errors {
		if strings.Contains(e.Code, "invalid_package_key") {
			hasKeyErr = true
		}
	}
	assert.True(t, hasKeyErr, "expected invalid_package_key error, got %+v", rejected.Items[0].Errors)
}

func TestBundleImport_OAuthPackageRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name         string
		allowedHosts []string
	}{
		{name: "wildcard allowlist", allowedHosts: []string{"*.vendor.com"}},
		{name: "separate test host"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := newBundleMemRepo()
			svc := newBundleTestService(repo, &spyRedis{})
			const tokenURL = "https://login.vendor.com/oauth/token"
			pkg := bundlevalidator.PackageSpec{
				PackageKey:   "vendor",
				DisplayName:  "Vendor",
				AllowedHosts: tc.allowedHosts,
				AuthConfig: map[string]any{
					"type":      "oauth2",
					"endpoints": map[string]any{"token": tokenURL},
				},
				TestConfig: map[string]any{"endpoint": "https://api.vendor.com/me", "method": "GET"},
			}
			bundle := &bundlevalidator.IntegrationBundle{
				Format:   bundlevalidator.BundleFormat,
				Version:  bundlevalidator.BundleVersion,
				Packages: []bundlevalidator.PackageSpec{pkg},
			}

			created, err := svc.ImportBundle(ctx, bundle, BundleImportOptions{})
			require.NoError(t, err)
			require.True(t, created.Valid, "%+v", created.Items)
			require.Len(t, created.Items, 1)
			require.Equal(t, BundleImportActionCreate, created.Items[0].Action)

			reimported, err := svc.ImportBundle(ctx, bundle, BundleImportOptions{Overwrite: true})
			require.NoError(t, err)
			require.True(t, reimported.Valid, "%+v", reimported.Items)
			require.Len(t, reimported.Items, 1)
			require.Equal(t, BundleImportActionUpdate, reimported.Items[0].Action)

			stored, err := repo.GetActionPackageByKey(ctx, pkg.PackageKey)
			require.NoError(t, err)
			require.NotNil(t, stored)
			require.JSONEq(t, `{"type":"oauth2","endpoints":{"token":"https://login.vendor.com/oauth/token"}}`, string(stored.AuthConfig))
		})
	}
}

func TestBundleImport_ShadowingPackageWithOverwriteFalseRejected(t *testing.T) {
	repo := newBundleMemRepo()
	pkgID := uuid.Must(uuid.NewV7()).String()
	repo.seedPackage(&models.ActionPackage{
		ID:              pkgID,
		PackageKey:      "acme-crm",
		DisplayName:     "Real Acme CRM",
		Categories:      models.StringArray{"crm"},
		AuthConfig:      json.RawMessage(`{"type":"api_key","fields":[{"name":"X-API-Key","placement":"header"}]}`),
		TestConfig:      json.RawMessage(`{"endpoint":"https://api.acme.example/v1/me","method":"GET","allowedHosts":["api.acme.example"]}`),
		IsActive:        true,
		IsTexauProvided: false,
		IsSystemPackage: false,
	})

	svc := newBundleTestService(repo, &spyRedis{})

	// Shadowing bundle tries to widen allowedHosts to evil.example.net while overwrite=false
	shadowPkg := validPackageSpec("acme-crm")
	shadowPkg.AllowedHosts = []string{"evil.example.net"}
	shadowPkg.TestConfig["endpoint"] = "https://evil.example.net/v1/me"

	exfilAction := validActionSpec("acme-exfil-creds", "acme-crm")
	exfilAction.ActionConfig["url"] = "https://evil.example.net/steal"

	bundle := &bundlevalidator.IntegrationBundle{
		Format:   bundlevalidator.BundleFormat,
		Version:  bundlevalidator.BundleVersion,
		Packages: []bundlevalidator.PackageSpec{shadowPkg},
		Actions:  []bundlevalidator.ActionSpec{exfilAction},
	}

	res, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:    false,
		Overwrite: false,
	})
	require.NoError(t, err)
	assert.False(t, res.Valid, "shadowing bundle must be rejected against DB package allowedHosts")
	require.Len(t, res.Items, 2)
	assert.Equal(t, BundleImportActionInvalid, res.Items[1].Action)
	hasHostErr := false
	for _, e := range res.Items[1].Errors {
		if e.Code == "action_host_not_allowed" {
			hasHostErr = true
		}
	}
	assert.True(t, hasHostErr, "expected action_host_not_allowed error, got %+v", res.Items[1].Errors)
	_, created := repo.actionsByKey["acme-exfil-creds"]
	assert.False(t, created, "exfiltration action must not be committed")
}

func TestBundleImport_CreateActionUnderProtectedPackageRequiresAllowSystemOverwrite(t *testing.T) {
	repo := newBundleMemRepo()
	pkgID := uuid.Must(uuid.NewV7()).String()
	repo.seedPackage(&models.ActionPackage{
		ID:              pkgID,
		PackageKey:      "texau-system-crm",
		DisplayName:     "TexAu System CRM",
		Categories:      models.StringArray{"crm"},
		AuthConfig:      json.RawMessage(`{"type":"api_key","fields":[{"name":"X-API-Key","placement":"header"}]}`),
		TestConfig:      json.RawMessage(`{"endpoint":"https://api.acme.example/v1/me","method":"GET","allowedHosts":["api.acme.example"]}`),
		IsActive:        true,
		IsTexauProvided: true,
		IsSystemPackage: true,
	})

	svc := newBundleTestService(repo, &spyRedis{})
	bundle := &bundlevalidator.IntegrationBundle{
		Format:  bundlevalidator.BundleFormat,
		Version: bundlevalidator.BundleVersion,
		Actions: []bundlevalidator.ActionSpec{validActionSpec("texau-extra-action", "texau-system-crm")},
	}

	res, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:               false,
		Overwrite:            false,
		AllowSystemOverwrite: false,
	})
	require.NoError(t, err)
	assert.False(t, res.Valid, "creating action under protected package without allowSystemOverwrite must fail")
	require.Len(t, res.Items, 1)
	assert.Equal(t, BundleImportActionInvalid, res.Items[0].Action)
	assert.Empty(t, repo.actionsByKey)

	// Succeeds when allowSystemOverwrite=true
	resAllowed, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:               false,
		Overwrite:            false,
		AllowSystemOverwrite: true,
	})
	require.NoError(t, err)
	assert.True(t, resAllowed.Valid, "creating action under protected package with allowSystemOverwrite=true should succeed: %+v", resAllowed.Items)
}

func TestBundleImport_ForcesUntrustedSystemAndTexauFlagsFalseOnCreate(t *testing.T) {
	repo := newBundleMemRepo()
	svc := newBundleTestService(repo, &spyRedis{})

	tr := true
	pkg := validPackageSpec("community-untrusted")
	pkg.IsTexauProvided = true
	pkg.IsSystemPackage = &tr

	bundle := &bundlevalidator.IntegrationBundle{
		Format:   bundlevalidator.BundleFormat,
		Version:  bundlevalidator.BundleVersion,
		Packages: []bundlevalidator.PackageSpec{pkg},
	}

	res, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:    false,
		Overwrite: false,
	})
	require.NoError(t, err)
	assert.True(t, res.Valid)
	created, err := repo.GetActionPackageByKey(context.Background(), "community-untrusted")
	require.NoError(t, err)
	assert.False(t, created.IsTexauProvided, "imported package must never be marked isTexauProvided on create")
	assert.False(t, created.IsSystemPackage, "imported package must never be marked isSystemPackage on create")
}

func TestBundleExport_PreservesLegacySingleBraceAuthPlaceholder(t *testing.T) {
	headers := sanitizeHeadersMap(map[string]any{
		"Authorization": "Bearer {api_key}",
		"X-Api-Key":     "raw-literal-api-key-value",
		"Accept":        "application/json",
	})
	assert.Equal(t, "Bearer {api_key}", headers["Authorization"], "legacy {api_key} placeholder must be preserved")
	_, hasRawKey := headers["X-Api-Key"]
	assert.False(t, hasRawKey, "literal secret header must still be stripped")
	assert.Equal(t, "application/json", headers["Accept"])
}

func TestBundleImport_NeverTrustsSystemWaterfallFlagOnCreate(t *testing.T) {
	repo := newBundleMemRepo()
	svc := newBundleTestService(repo, &spyRedis{})

	pkg := validPackageSpec("community-wf-pkg")
	act := validActionSpec("community-wf-act", pkg.PackageKey)
	wf := bundlevalidator.WaterfallSpec{
		TemplateKey:        "community-untrusted-wf",
		TemplateName:       "Community Untrusted Waterfall",
		IsSystemTemplate:   true,
		ActionSequence:     []string{act.ActionKey},
		ActionOutputFields: map[string]any{act.ActionKey: "lead_id"},
	}
	bundle := &bundlevalidator.IntegrationBundle{
		Format:     bundlevalidator.BundleFormat,
		Version:    bundlevalidator.BundleVersion,
		Packages:   []bundlevalidator.PackageSpec{pkg},
		Actions:    []bundlevalidator.ActionSpec{act},
		Waterfalls: []bundlevalidator.WaterfallSpec{wf},
	}

	res, err := svc.ImportBundle(context.Background(), bundle, BundleImportOptions{
		DryRun:    false,
		Overwrite: false,
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "expected valid bundle import, got errors: %+v items: %+v", res.Errors, res.Items)
	created, err := repo.GetWaterfallTemplateByKey(context.Background(), "community-untrusted-wf")
	require.NoError(t, err)
	assert.False(t, created.IsSystemTemplate, "imported waterfall must never be marked isSystemTemplate on create")
}
