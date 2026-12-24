// Package update implements strictly on-demand GitHub Releases update checks with bounded local
// disk caching (8h TTL) and zero background goroutines.
package update

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultReleaseURL = "https://api.github.com/repos/aliaxy/ondee/releases/latest"
	cacheFileName     = "update-cache.json"
	cacheTTL          = 8 * time.Hour
	requestTimeout    = 5 * time.Second
	maxResponseBytes  = 128 * 1024
)

// ClientVersionInfo summarizes one connected client's reported app version and lag status.
type ClientVersionInfo struct {
	DeviceID   string `json:"device_id"`
	AppVersion string `json:"app_version"`
	Outdated   bool   `json:"outdated"`
}

// CheckResult is returned by GET /api/console/update-check.
type CheckResult struct {
	CurrentVersion  string              `json:"current_version"`
	LatestVersion   string              `json:"latest_version,omitempty"`
	UpdateAvailable bool                `json:"update_available"`
	ReleaseURL      string              `json:"release_url,omitempty"`
	CheckedAt       int64               `json:"checked_at"`
	FromCache       bool                `json:"from_cache"`
	Error           string              `json:"error,omitempty"`
	AndroidOutdated bool                `json:"android_outdated"`
	OutdatedClients []ClientVersionInfo `json:"outdated_clients"`
}

type cachedRelease struct {
	LatestVersion string `json:"latest_version"`
	ReleaseURL    string `json:"release_url"`
	CheckedAt     int64  `json:"checked_at"`
}

type githubReleaseResp struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

// Checker performs on-demand GitHub Releases checks cached on disk under <config-dir>/update-cache.json.
type Checker struct {
	configDir      string
	currentVersion string
	releaseURL     string
	client         *http.Client

	mu sync.Mutex
}

// NewChecker creates an on-demand update checker (zero goroutines).
func NewChecker(configDir, currentVersion string) *Checker {
	return &Checker{
		configDir:      configDir,
		currentVersion: strings.TrimSpace(currentVersion),
		releaseURL:     defaultReleaseURL,
		client:         &http.Client{Timeout: requestTimeout},
	}
}

// Check returns cached release info if fresh (< 8h) and !force; otherwise performs a single 5s HTTP GET.
// Connected client versions are evaluated against the server version (and latest version when newer).
func (c *Checker) Check(ctx context.Context, force bool, clientVersions map[string]string) CheckResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	var (
		rel       *cachedRelease
		fromCache bool
		fetchErr  string
	)

	if !force {
		if disk, ok := c.readCache(); ok && now.Sub(time.Unix(disk.CheckedAt, 0)) < cacheTTL {
			rel = disk
			fromCache = true
		}
	}

	if rel == nil {
		fetched, err := c.fetchLatest(ctx)
		if err != nil {
			fetchErr = err.Error()
			// Fall back to stale cache if present so UI stays informative offline.
			if disk, ok := c.readCache(); ok {
				rel = disk
				fromCache = true
			}
		} else {
			rel = fetched
			c.writeCache(rel)
		}
	}

	res := CheckResult{
		CurrentVersion:  c.currentVersion,
		CheckedAt:       now.Unix(),
		FromCache:       fromCache,
		Error:           fetchErr,
		OutdatedClients: []ClientVersionInfo{},
	}
	if rel != nil {
		res.LatestVersion = rel.LatestVersion
		res.ReleaseURL = rel.ReleaseURL
		res.CheckedAt = rel.CheckedAt
		res.UpdateAvailable = CompareSemver(c.currentVersion, rel.LatestVersion) < 0
	}

	targetVer := c.currentVersion
	if res.LatestVersion != "" && CompareSemver(targetVer, res.LatestVersion) < 0 {
		targetVer = res.LatestVersion
	}
	for devID, ver := range clientVersions {
		v := strings.TrimSpace(ver)
		if v == "" {
			continue
		}
		lag := CompareSemver(v, targetVer) < 0
		if lag {
			res.AndroidOutdated = true
		}
		res.OutdatedClients = append(res.OutdatedClients, ClientVersionInfo{
			DeviceID:   devID,
			AppVersion: v,
			Outdated:   lag,
		})
	}
	return res
}

func (c *Checker) fetchLatest(ctx context.Context) (*cachedRelease, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.releaseURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ondee/"+c.currentVersion)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpStatusError{code: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}
	var gh githubReleaseResp
	if err := json.Unmarshal(body, &gh); err != nil {
		return nil, err
	}
	return &cachedRelease{
		LatestVersion: strings.TrimPrefix(strings.TrimSpace(gh.TagName), "v"),
		ReleaseURL:    strings.TrimSpace(gh.HTMLURL),
		CheckedAt:     time.Now().Unix(),
	}, nil
}

type httpStatusError struct {
	code int
}

func (e *httpStatusError) Error() string {
	return "HTTP " + strconv.Itoa(e.code)
}

func (c *Checker) readCache() (*cachedRelease, bool) {
	if c.configDir == "" {
		return nil, false
	}
	root, err := os.OpenRoot(c.configDir)
	if err != nil {
		return nil, false
	}
	defer root.Close()
	f, err := root.Open(cacheFileName)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxResponseBytes))
	if err != nil {
		return nil, false
	}
	var cr cachedRelease
	if err := json.Unmarshal(data, &cr); err != nil || cr.LatestVersion == "" {
		return nil, false
	}
	return &cr, true
}

func (c *Checker) writeCache(cr *cachedRelease) {
	if c.configDir == "" || cr == nil {
		return
	}
	if err := os.MkdirAll(c.configDir, 0o700); err != nil {
		return
	}
	data, err := json.Marshal(cr)
	if err != nil {
		return
	}
	root, err := os.OpenRoot(c.configDir)
	if err != nil {
		return
	}
	defer root.Close()
	if f, err := root.OpenFile(cacheFileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
		_, _ = f.Write(data)
		_ = f.Close()
	}
}

// CompareSemver compares two semantic versions (e.g. "0.6.0", "v0.7.0", "0.7.0-dev").
// Returns -1 if a < b, 0 if equal, 1 if a > b. Pre-release suffixes sort below the same release.
func CompareSemver(a, b string) int {
	pa, preA := parseSemver(a)
	pb, preB := parseSemver(b)
	for i := range 3 {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	if preA == preB {
		return 0
	}
	if preA != "" && preB == "" {
		return -1
	}
	if preA == "" && preB != "" {
		return 1
	}
	return strings.Compare(preA, preB)
}

func parseSemver(raw string) ([3]int, string) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var nums [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		if v, err := strconv.Atoi(parts[i]); err == nil && v >= 0 {
			nums[i] = v
		}
	}
	return nums, pre
}
