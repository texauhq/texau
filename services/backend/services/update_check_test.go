package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/buildinfo"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestComputeUpdateStatus(t *testing.T) {
	rel := func(tag, name string, pre bool) clients.Release {
		return clients.Release{Tag: tag, Name: name, Prerelease: pre, URL: "https://github.com/o/r/releases/tag/" + tag}
	}
	cases := []struct {
		name     string
		current  string
		releases []clients.Release
		latest   string
		avail    bool
		sec      bool
	}{
		{"newer patch", "0.2.0", []clients.Release{rel("v0.2.1", "v0.2.1", false)}, "0.2.1", true, false},
		{"same", "0.2.1", []clients.Release{rel("v0.2.1", "v0.2.1", false)}, "0.2.1", false, false},
		{"ahead of releases", "0.3.0", []clients.Release{rel("v0.2.1", "v0.2.1", false)}, "0.2.1", false, false},
		{"dev build", "dev", []clients.Release{rel("v0.2.1", "v0.2.1", false)}, "0.2.1", false, false},
		{"dev build never sees security", "dev", []clients.Release{rel("v0.2.1", "v0.2.1 [security]", false)}, "0.2.1", false, false},
		{"prerelease ignored", "0.2.0", []clients.Release{rel("v0.3.0-rc.1", "v0.3.0-rc.1", true)}, "", false, false},
		{"prerelease tag without flag ignored", "0.2.0", []clients.Release{rel("v0.3.0-rc.1", "v0.3.0-rc.1", false)}, "", false, false},
		{"draft ignored", "0.2.0", []clients.Release{{Tag: "v0.3.0", Draft: true}}, "", false, false},
		{"skipped security release", "0.2.0", []clients.Release{
			rel("v0.2.3", "v0.2.3", false), rel("v0.2.2", "v0.2.2 [security]", false), rel("v0.2.1", "v0.2.1", false)},
			"0.2.3", true, true},
		{"old security release does not count", "0.2.2", []clients.Release{
			rel("v0.2.3", "v0.2.3", false), rel("v0.2.2", "v0.2.2 [security]", false)}, "0.2.3", true, false},
		{"0.10 beats 0.9", "0.9.0", []clients.Release{rel("v0.10.0", "v0.10.0", false)}, "0.10.0", true, false},
		{"garbage tag ignored", "0.2.0", []clients.Release{rel("nightly", "nightly", false)}, "", false, false},
		{"no releases", "0.2.0", nil, "", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeUpdateStatus(tc.current, tc.releases)
			assert.Equal(t, tc.current, got.Current)
			assert.Equal(t, tc.latest, got.Latest)
			assert.Equal(t, tc.avail, got.UpdateAvailable)
			assert.Equal(t, tc.sec, got.Security)
			if tc.latest != "" {
				assert.Equal(t, "https://github.com/o/r/releases/tag/v"+tc.latest, got.ReleaseURL)
			} else {
				assert.Empty(t, got.ReleaseURL)
			}
		})
	}
}

type fakeReleaseLister struct {
	releases []clients.Release
	err      error
	repo     string
	calls    int
}

func (f *fakeReleaseLister) ListReleases(_ context.Context, repo string) ([]clients.Release, error) {
	f.calls++
	f.repo = repo
	return f.releases, f.err
}

func newUpdateCheckService(t *testing.T, current string, cfg entities.Config, lister clients.ReleaseLister) (*service, *logtest.Hook, *memRedisClient) {
	t.Helper()
	prev := buildinfo.Version
	buildinfo.Version = current
	t.Cleanup(func() { buildinfo.Version = prev })

	base := logrus.New()
	base.SetOutput(io.Discard)
	hook := logtest.NewLocal(base)
	redis := &memRedisClient{data: map[string]string{}}
	return &service{
		config:        &cfg,
		logger:        &clients.Logger{Logger: base},
		redisClient:   redis,
		releaseLister: lister,
	}, hook, redis
}

func ossConfig() entities.Config {
	return entities.Config{Features: edition.Defaults(edition.OSS), UpdateCheckEnabled: true, UpdateCheckRepo: "owner/repo"}
}

func TestRefreshUpdateStatus_StoresStatus(t *testing.T) {
	lister := &fakeReleaseLister{releases: []clients.Release{{Tag: "v0.2.1", Name: "v0.2.1"}}}
	svc, _, redis := newUpdateCheckService(t, "0.2.0", ossConfig(), lister)

	require.NoError(t, svc.RefreshUpdateStatus(context.Background()))

	assert.Equal(t, "owner/repo", lister.repo)
	require.Contains(t, redis.data, updateStatusCacheKey)
	got, err := svc.GetUpdateStatus(context.Background())
	require.NoError(t, err)
	assert.True(t, got.Enabled)
	assert.True(t, got.UpdateAvailable)
	assert.Equal(t, "0.2.1", got.Latest)
	require.NotNil(t, got.CheckedAt)
}

func TestRefreshUpdateStatus_KeepsLastGoodOnError(t *testing.T) {
	lister := &fakeReleaseLister{releases: []clients.Release{{Tag: "v0.2.1", Name: "v0.2.1"}}}
	svc, hook, redis := newUpdateCheckService(t, "0.2.0", ossConfig(), lister)
	require.NoError(t, svc.RefreshUpdateStatus(context.Background()))
	before := redis.data[updateStatusCacheKey]

	lister.releases, lister.err = nil, errors.New("status 429")
	err := svc.RefreshUpdateStatus(context.Background())

	require.Error(t, err)
	assert.Equal(t, before, redis.data[updateStatusCacheKey], "cached status must not change")
	warned := false
	for _, e := range hook.AllEntries() {
		warned = warned || e.Level == logrus.WarnLevel
	}
	assert.True(t, warned, "a failed check logs a warning")
	got, gerr := svc.GetUpdateStatus(context.Background())
	require.NoError(t, gerr)
	assert.True(t, got.UpdateAvailable, "last good answer is still served")
}

func TestRefreshUpdateStatus_DisabledDoesNotCallGitHub(t *testing.T) {
	lister := &fakeReleaseLister{}
	cfg := ossConfig()
	cfg.UpdateCheckEnabled = false
	svc, _, redis := newUpdateCheckService(t, "0.2.0", cfg, lister)

	require.NoError(t, svc.RefreshUpdateStatus(context.Background()))

	assert.Zero(t, lister.calls)
	assert.Empty(t, redis.data)
}

func TestGetUpdateStatus_DisabledReturnsEnabledFalse(t *testing.T) {
	disabled := ossConfig()
	disabled.UpdateCheckEnabled = false
	hosted := ossConfig()
	hosted.Features = edition.Defaults(edition.Hosted)

	for name, cfg := range map[string]entities.Config{"flag off": disabled, "billing on": hosted} {
		t.Run(name, func(t *testing.T) {
			svc, _, redis := newUpdateCheckService(t, "0.2.0", cfg, &fakeReleaseLister{})
			// A stale cached answer must not leak out while the check is off.
			redis.data[updateStatusCacheKey] = `{"current":"0.2.0","latest":"9.9.9","updateAvailable":true}`

			got, err := svc.GetUpdateStatus(context.Background())

			require.NoError(t, err)
			assert.Equal(t, UpdateStatus{Current: "0.2.0", Enabled: false}, got)
			raw, _ := json.Marshal(got)
			assert.Contains(t, string(raw), `"enabled":false`)
			assert.Contains(t, string(raw), `"updateAvailable":false`)
		})
	}
}

func TestGetUpdateStatus_NothingCachedYet(t *testing.T) {
	svc, _, _ := newUpdateCheckService(t, "0.2.0", ossConfig(), &fakeReleaseLister{})

	got, err := svc.GetUpdateStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "0.2.0", got.Current)
	assert.True(t, got.Enabled)
	assert.False(t, got.UpdateAvailable)
	assert.Nil(t, got.CheckedAt)
}

func TestGetUpdateStatus_CurrentFollowsRunningBinary(t *testing.T) {
	lister := &fakeReleaseLister{releases: []clients.Release{{Tag: "v0.2.1", Name: "v0.2.1"}}}
	svc, _, _ := newUpdateCheckService(t, "0.2.0", ossConfig(), lister)
	require.NoError(t, svc.RefreshUpdateStatus(context.Background()))

	buildinfo.Version = "0.2.1" // upgraded; the cached answer predates it
	got, err := svc.GetUpdateStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "0.2.1", got.Current)
	assert.False(t, got.UpdateAvailable)
	assert.WithinDuration(t, time.Now(), *got.CheckedAt, time.Minute)
}

func TestRefreshUpdateStatus_UnconfiguredRepoSkipsGitHub(t *testing.T) {
	cfg := ossConfig()
	cfg.UpdateCheckRepo = ""
	lister := &fakeReleaseLister{}
	svc, _, _ := newUpdateCheckService(t, "0.2.0", cfg, lister)

	require.NoError(t, svc.RefreshUpdateStatus(context.Background()))
	assert.Zero(t, lister.calls)
	status, err := svc.GetUpdateStatus(context.Background())
	require.NoError(t, err)
	assert.False(t, status.Enabled)
}
