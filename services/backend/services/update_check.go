package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/mod/semver"

	"github.com/texauhq/texau-v3-workflows/services/backend/buildinfo"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	updateStatusCacheKey = "backend:update:status"
	updateStatusCacheTTL = 7 * 24 * time.Hour
	securityMarker       = "[security]"
)

// UpdateStatus tells a platform admin whether a newer release exists.
type UpdateStatus = responses.UpdateStatusResponse

// updateCacheEntry is what is kept in Redis: the releases as last fetched, not the verdict, so
// the verdict follows the running binary after an upgrade.
type updateCacheEntry struct {
	Releases  []clients.Release `json:"releases"`
	CheckedAt time.Time         `json:"checkedAt"`
}

// ComputeUpdateStatus compares the running version with the published releases. It is pure.
// Drafts, pre-releases and tags that are not semver are ignored. A "dev" or otherwise
// non-semver current version never reports an update.
func ComputeUpdateStatus(current string, releases []clients.Release) UpdateStatus {
	status := UpdateStatus{Current: current, Enabled: true}
	cur := "v" + strings.TrimPrefix(current, "v")
	curValid := semver.IsValid(cur)

	var latest *clients.Release
	for i := range releases {
		r := &releases[i]
		if r.Draft || r.Prerelease || !semver.IsValid(r.Tag) || semver.Prerelease(r.Tag) != "" {
			continue
		}
		if latest == nil || semver.Compare(r.Tag, latest.Tag) > 0 {
			latest = r
		}
		if curValid && semver.Compare(r.Tag, cur) > 0 && strings.HasSuffix(strings.TrimSpace(r.Name), securityMarker) {
			status.Security = true
		}
	}
	if latest == nil {
		return status
	}
	status.Latest = strings.TrimPrefix(latest.Tag, "v")
	status.ReleaseURL = latest.URL
	status.UpdateAvailable = curValid && semver.Compare(latest.Tag, cur) > 0
	return status
}

// RefreshUpdateStatus fetches the releases and caches them. On any failure (network, 403, 429,
// bad body) the cached answer is left as it was and the error is returned for the caller to log.
func (s *service) RefreshUpdateStatus(ctx context.Context) error {
	if !s.config.UpdateCheckActive() {
		return nil
	}
	releases, err := s.releaseLister.ListReleases(ctx, s.config.UpdateCheckRepo)
	if err != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"repo":   s.config.UpdateCheckRepo,
			"action": "update_check",
			"status": "failed",
		}).WithError(err).Warn("update check failed; keeping the last answer")
		return fmt.Errorf("update check: %w", err)
	}
	payload, err := json.Marshal(updateCacheEntry{Releases: releases, CheckedAt: time.Now().UTC()})
	if err != nil {
		return fmt.Errorf("encode update status: %w", err)
	}
	if err := s.redisClient.Set(ctx, updateStatusCacheKey, string(payload), updateStatusCacheTTL); err != nil {
		return fmt.Errorf("cache update status: %w", err)
	}
	return nil
}

// GetUpdateStatus returns the cached verdict for the running version. With the check disabled
// or billing on it returns {current, enabled: false}.
func (s *service) GetUpdateStatus(ctx context.Context) (UpdateStatus, error) {
	if !s.config.UpdateCheckActive() {
		return UpdateStatus{Current: buildinfo.Version}, nil
	}
	raw, err := s.redisClient.Get(ctx, updateStatusCacheKey)
	if err != nil {
		return UpdateStatus{}, fmt.Errorf("read update status: %w", err)
	}
	if raw == "" {
		return UpdateStatus{Current: buildinfo.Version, Enabled: true}, nil
	}
	var entry updateCacheEntry
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		// A bad cache entry is not worth an error page: treat it as "no answer yet".
		s.logger.WithFields(ctx, logrus.Fields{"action": "update_status"}).WithError(err).Warn("discarding unreadable update status cache")
		return UpdateStatus{Current: buildinfo.Version, Enabled: true}, nil
	}
	status := ComputeUpdateStatus(buildinfo.Version, entry.Releases)
	checkedAt := entry.CheckedAt
	status.CheckedAt = &checkedAt
	return status, nil
}
