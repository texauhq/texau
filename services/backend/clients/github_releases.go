package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

const (
	githubAPIBase          = "https://api.github.com"
	githubReleasesTimeout  = 5 * time.Second
	githubReleasesMaxBytes = 4 << 20
	githubUserAgent        = "texau-update-check"
)

var githubRepoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// Release is one GitHub release, reduced to the fields the update check reads.
type Release struct {
	Tag         string    `json:"tag"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	Prerelease  bool      `json:"prerelease"`
	Draft       bool      `json:"draft"`
	PublishedAt time.Time `json:"publishedAt"`
}

// ReleaseLister lists the releases of a GitHub repository, newest first.
type ReleaseLister interface {
	ListReleases(ctx context.Context, repo string) ([]Release, error)
}

// GitHubReleases lists releases through the public GitHub API. It sends no credentials and no
// identifier: a plain GET with a fixed User-Agent. It does not retry; the caller tries again
// at its next scheduled run.
type GitHubReleases struct {
	baseURL string
	client  *http.Client
}

// NewGitHubReleases returns a lister that talks to api.github.com.
func NewGitHubReleases() *GitHubReleases {
	return &GitHubReleases{baseURL: githubAPIBase, client: &http.Client{Timeout: githubReleasesTimeout}}
}

type githubReleaseJSON struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	HTMLURL     string    `json:"html_url"`
	Prerelease  bool      `json:"prerelease"`
	Draft       bool      `json:"draft"`
	PublishedAt time.Time `json:"published_at"`
}

// ListReleases implements ReleaseLister. repo is "owner/name".
func (g *GitHubReleases) ListReleases(ctx context.Context, repo string) ([]Release, error) {
	if !githubRepoPattern.MatchString(repo) {
		return nil, fmt.Errorf("invalid repository %q: want owner/name", repo)
	}
	ctx, cancel := context.WithTimeout(ctx, githubReleasesTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+"/repos/"+repo+"/releases?per_page=30", nil)
	if err != nil {
		return nil, fmt.Errorf("build releases request: %w", err)
	}
	req.Header.Set("User-Agent", githubUserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch releases: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		// 403 and 429 are rate limits; no body is needed to report them.
		return nil, fmt.Errorf("fetch releases: unexpected status %d", resp.StatusCode)
	}

	var raw []githubReleaseJSON
	if err := json.NewDecoder(io.LimitReader(resp.Body, githubReleasesMaxBytes)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode releases: %w", err)
	}
	out := make([]Release, 0, len(raw))
	for _, r := range raw {
		out = append(out, Release{
			Tag: r.TagName, Name: r.Name, URL: r.HTMLURL,
			Prerelease: r.Prerelease, Draft: r.Draft, PublishedAt: r.PublishedAt,
		})
	}
	return out, nil
}
