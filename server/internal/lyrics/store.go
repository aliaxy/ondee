// Package lyrics provides keyless on-demand synced LRC lyrics lookup via LRCLIB
// backed by a bounded local disk cache and negative-miss caching.
package lyrics

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aliaxy/ondee/server/internal/protocol"
)

const (
	defaultBaseURL     = "https://lrclib.net/api/get"
	requestTimeout     = 3500 * time.Millisecond
	maxResponseBytes   = 256 * 1024
	maxDiskCacheFiles  = 200
	maxMemCacheEntries = 32
	negativeCacheTTL   = 24 * time.Hour
	errorBackoffTTL    = 5 * time.Minute
)

var (
	validHashRe = regexp.MustCompile(`^[0-9a-f]{16}$`)
	lrcTagRe    = regexp.MustCompile(`\[(\d{1,3}):(\d{2})(?:[.:](\d{1,3}))?\]`)
)

type cacheEntry struct {
	Hash      string               `json:"hash"`
	Title     string               `json:"title,omitempty"`
	Artist    string               `json:"artist,omitempty"`
	Synced    bool                 `json:"synced"`
	Lines     []protocol.LyricLine `json:"lines,omitempty"`
	FetchedAt int64                `json:"fetched_at"`
}

type lrclibResponse struct {
	SyncedLyrics string `json:"syncedLyrics"`
	PlainLyrics  string `json:"plainLyrics"`
	Instrumental bool   `json:"instrumental"`
}

// Store fetches synced LRC lyrics on demand and caches results on disk under <config-dir>/lyrics-cache/.
type Store struct {
	cacheDir string
	baseURL  string
	client   *http.Client

	mu       sync.Mutex
	mem      map[string]*cacheEntry
	memOrder []string
	errUntil map[string]time.Time
}

// NewStore creates a bounded disk-backed lyrics cache rooted at cacheDir.
func NewStore(cacheDir string) *Store {
	return &Store{
		cacheDir: cacheDir,
		baseURL:  defaultBaseURL,
		client:   &http.Client{Timeout: requestTimeout},
		mem:      make(map[string]*cacheEntry, maxMemCacheEntries),
		errUntil: make(map[string]time.Time),
	}
}

// TrackHash returns a deterministic 16-hex-char cache key for (title, artist).
func TrackHash(title, artist string) string {
	t := strings.ToLower(strings.TrimSpace(title))
	a := strings.ToLower(strings.TrimSpace(artist))
	if t == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(a + "\x00" + t))
	return hex.EncodeToString(sum[:8])
}

// TrackHash implements hub.LyricsProvider.
func (s *Store) TrackHash(title, artist string) string {
	return TrackHash(title, artist)
}

// GetByHash returns cached synced lyrics for hash if available in memory or disk cache.
func (s *Store) GetByHash(hash string) (*protocol.LyricsPayload, bool) {
	if !validHashRe.MatchString(hash) {
		return nil, false
	}
	s.mu.Lock()
	if ent, ok := s.mem[hash]; ok {
		s.mu.Unlock()
		return entryToPayload(ent)
	}
	s.mu.Unlock()

	ent, ok := s.readDiskEntry(hash)
	if !ok {
		return nil, false
	}
	s.putMem(ent)
	return entryToPayload(ent)
}

// Lookup returns synced lyrics for (title, artist), checking memory cache, disk cache, and
// performing at most one 3.5s LRCLIB request on miss. Plain-only / instrumental / 404 results
// are negatively cached for 24h so clients gracefully fall back to the standard media layout.
func (s *Store) Lookup(ctx context.Context, title, artist string, durationMS int64) (*protocol.LyricsPayload, bool) {
	hash := TrackHash(title, artist)
	if hash == "" {
		return nil, false
	}
	now := time.Now()

	s.mu.Lock()
	if ent, ok := s.mem[hash]; ok && !isNegativeExpired(ent, now) {
		s.mu.Unlock()
		return entryToPayload(ent)
	}
	if until, failed := s.errUntil[hash]; failed && now.Before(until) {
		s.mu.Unlock()
		return nil, false
	}
	s.mu.Unlock()

	if ent, ok := s.readDiskEntry(hash); ok && !isNegativeExpired(ent, now) {
		s.putMem(ent)
		return entryToPayload(ent)
	}

	ent, transientErr := s.fetchLRCLIB(ctx, hash, title, artist, durationMS)
	if transientErr {
		s.mu.Lock()
		s.errUntil[hash] = time.Now().Add(errorBackoffTTL)
		s.mu.Unlock()
		return nil, false
	}
	s.putMem(ent)
	s.writeDiskEntry(ent)
	return entryToPayload(ent)
}

func (s *Store) fetchLRCLIB(ctx context.Context, hash, title, artist string, durationMS int64) (*cacheEntry, bool) {
	u, err := url.Parse(s.baseURL)
	if err != nil {
		return nil, true
	}
	q := u.Query()
	q.Set("track_name", strings.TrimSpace(title))
	if strings.TrimSpace(artist) != "" {
		q.Set("artist_name", strings.TrimSpace(artist))
	}
	if durationMS > 0 {
		q.Set("duration", strconv.FormatInt(durationMS/1000, 10))
	}
	u.RawQuery = q.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return nil, true
	}
	req.Header.Set("User-Agent", "ondee/0.7.0 (https://github.com/aliaxy/ondee)")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, true
	}
	defer resp.Body.Close()

	neg := &cacheEntry{
		Hash:      hash,
		Title:     strings.TrimSpace(title),
		Artist:    strings.TrimSpace(artist),
		Synced:    false,
		FetchedAt: time.Now().Unix(),
	}

	if resp.StatusCode == http.StatusNotFound {
		return neg, false
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, true
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, true
	}
	var parsed lrclibResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, true
	}
	if parsed.Instrumental || strings.TrimSpace(parsed.SyncedLyrics) == "" {
		// Gracefully degrade plainLyrics-only or instrumental tracks to standard media layout.
		return neg, false
	}
	lines := ParseLRC(parsed.SyncedLyrics)
	if len(lines) == 0 {
		return neg, false
	}
	return &cacheEntry{
		Hash:      hash,
		Title:     strings.TrimSpace(title),
		Artist:    strings.TrimSpace(artist),
		Synced:    true,
		Lines:     lines,
		FetchedAt: time.Now().Unix(),
	}, false
}

// ParseLRC parses standard LRC synced lyric text into sorted LyricLine entries.
func ParseLRC(raw string) []protocol.LyricLine {
	var out []protocol.LyricLine
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		matches := lrcTagRe.FindAllStringSubmatchIndex(line, -1)
		if len(matches) == 0 {
			continue
		}
		text := strings.TrimSpace(lrcTagRe.ReplaceAllString(line, ""))
		if text == "" {
			continue
		}
		for _, m := range matches {
			minVal, err1 := strconv.ParseInt(line[m[2]:m[3]], 10, 64)
			secVal, err2 := strconv.ParseInt(line[m[4]:m[5]], 10, 64)
			if err1 != nil || err2 != nil {
				continue
			}
			var fracMS int64
			if m[6] >= 0 && m[7] > m[6] {
				frac := line[m[6]:m[7]]
				switch len(frac) {
				case 1:
					frac += "00"
				case 2:
					frac += "0"
				}
				if v, err := strconv.ParseInt(frac, 10, 64); err == nil {
					fracMS = v
				}
			}
			tsMS := (minVal*60+secVal)*1000 + fracMS
			out = append(out, protocol.LyricLine{TimeMS: tsMS, Text: text})
		}
	}
	slices.SortStableFunc(out, func(a, b protocol.LyricLine) int {
		if a.TimeMS < b.TimeMS {
			return -1
		}
		if a.TimeMS > b.TimeMS {
			return 1
		}
		return 0
	})
	return out
}

func entryToPayload(ent *cacheEntry) (*protocol.LyricsPayload, bool) {
	if ent == nil || !ent.Synced || len(ent.Lines) == 0 {
		return nil, false
	}
	return &protocol.LyricsPayload{
		Hash:   ent.Hash,
		Title:  ent.Title,
		Artist: ent.Artist,
		Synced: true,
		Lines:  slices.Clone(ent.Lines),
	}, true
}

func isNegativeExpired(ent *cacheEntry, now time.Time) bool {
	if ent == nil || ent.Synced {
		return false
	}
	return now.Sub(time.Unix(ent.FetchedAt, 0)) > negativeCacheTTL
}

func (s *Store) putMem(ent *cacheEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.mem[ent.Hash]; !exists {
		if len(s.memOrder) >= maxMemCacheEntries {
			evict := s.memOrder[0]
			s.memOrder = s.memOrder[1:]
			delete(s.mem, evict)
		}
		s.memOrder = append(s.memOrder, ent.Hash)
	}
	s.mem[ent.Hash] = ent
}

func (s *Store) readDiskEntry(hash string) (*cacheEntry, bool) {
	if s.cacheDir == "" || !validHashRe.MatchString(hash) {
		return nil, false
	}
	root, err := os.OpenRoot(s.cacheDir)
	if err != nil {
		return nil, false
	}
	defer root.Close()

	f, err := root.Open(hash + ".json")
	if err != nil {
		return nil, false
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxResponseBytes))
	if err != nil {
		return nil, false
	}
	var ent cacheEntry
	if err := json.Unmarshal(data, &ent); err != nil {
		return nil, false
	}
	return &ent, true
}

func (s *Store) writeDiskEntry(ent *cacheEntry) {
	if s.cacheDir == "" || ent == nil || !validHashRe.MatchString(ent.Hash) {
		return
	}
	if err := os.MkdirAll(s.cacheDir, 0o700); err != nil {
		return
	}
	data, err := json.Marshal(ent)
	if err != nil {
		return
	}
	root, err := os.OpenRoot(s.cacheDir)
	if err != nil {
		return
	}
	defer root.Close()
	if f, err := root.OpenFile(ent.Hash+".json", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
		_, _ = f.Write(data)
		_ = f.Close()
	}
	s.pruneDiskCache()
}

func (s *Store) pruneDiskCache() {
	entries, err := os.ReadDir(s.cacheDir)
	if err != nil || len(entries) <= maxDiskCacheFiles {
		return
	}
	type fileAge struct {
		name string
		mod  time.Time
	}
	var files []fileAge
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		info, infoErr := de.Info()
		if infoErr != nil {
			continue
		}
		files = append(files, fileAge{name: de.Name(), mod: info.ModTime()})
	}
	if len(files) <= maxDiskCacheFiles {
		return
	}
	slices.SortFunc(files, func(a, b fileAge) int {
		return a.mod.Compare(b.mod)
	})
	removeCount := len(files) - maxDiskCacheFiles
	for i := range removeCount {
		_ = os.Remove(filepath.Join(s.cacheDir, files[i].name))
	}
}
