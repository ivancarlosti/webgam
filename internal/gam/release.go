package gam

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Asset is one downloadable GAM archive.
type Asset struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Arch   string `json:"arch"`
	GLIBC  string `json:"glibc"`
	Legacy bool   `json:"legacy"`
}

// Release is one GAM version published on GitHub.
type Release struct {
	Version     string    `json:"version"`
	Tag         string    `json:"tag"`
	PublishedAt time.Time `json:"published_at"`
	URL         string    `json:"url"`
	Assets      []Asset   `json:"assets"`
}

// ReleaseClient reads the GitHub releases API. GAM publishes one archive per
// architecture *and* per glibc level, each with a sha256 digest.
type ReleaseClient struct {
	Repo  string
	Token string
	HTTP  *http.Client

	mu       sync.Mutex
	cache    map[string]cachedRelease
	cacheTTL time.Duration
}

type cachedRelease struct {
	release *Release
	at      time.Time
}

// NewReleaseClient builds a client for owner/repository.
func NewReleaseClient(repo, token string) *ReleaseClient {
	return &ReleaseClient{
		Repo:     repo,
		Token:    token,
		HTTP:     &http.Client{Timeout: 30 * time.Second},
		cache:    map[string]cachedRelease{},
		cacheTTL: 10 * time.Minute,
	}
}

// Latest returns the newest published release (GitHub skips drafts and
// pre-releases).
func (c *ReleaseClient) Latest(ctx context.Context) (*Release, error) {
	return c.fetch(ctx, "https://api.github.com/repos/"+c.Repo+"/releases/latest")
}

// ByTag returns one release by tag; the leading `v` is optional.
func (c *ReleaseClient) ByTag(ctx context.Context, tag string) (*Release, error) {
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	return c.fetch(ctx, "https://api.github.com/repos/"+c.Repo+"/releases/tags/"+tag)
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt time.Time     `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
	Message     string        `json:"message"`
}

func (c *ReleaseClient) fetch(ctx context.Context, url string) (*Release, error) {
	c.mu.Lock()
	if cached, ok := c.cache[url]; ok && time.Since(cached.at) < c.cacheTTL {
		release := cached.release
		c.mu.Unlock()
		return release, nil
	}
	c.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("gam: cannot build the release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "webgam")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gam: cannot reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("gam: cannot read the release response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var payload githubRelease
		_ = json.Unmarshal(body, &payload)
		message := payload.Message
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("gam: GitHub returned %d: %s", resp.StatusCode, message)
	}
	var payload githubRelease
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("gam: cannot decode the release: %w", err)
	}
	release := &Release{
		Version:     strings.TrimPrefix(payload.TagName, "v"),
		Tag:         payload.TagName,
		PublishedAt: payload.PublishedAt,
		URL:         payload.HTMLURL,
	}
	for _, asset := range payload.Assets {
		if parsed, ok := parseAsset(asset); ok {
			release.Assets = append(release.Assets, parsed)
		}
	}
	sort.Slice(release.Assets, func(i, j int) bool { return release.Assets[i].Name < release.Assets[j].Name })
	c.mu.Lock()
	c.cache[url] = cachedRelease{release: release, at: time.Now()}
	c.mu.Unlock()
	return release, nil
}
