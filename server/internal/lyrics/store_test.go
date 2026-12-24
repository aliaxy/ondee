package lyrics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestParseLRC(t *testing.T) {
	raw := `
[ti:Rainy Morning]
[ar:Onde]
[00:12.50][01:05.00]Soft rain on glass
[00:05.1]First light appears
[00:18.250]Quiet desk glow
`
	lines := ParseLRC(raw)
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d: %+v", len(lines), lines)
	}
	if lines[0].TimeMS != 5100 || lines[0].Text != "First light appears" {
		t.Fatalf("unexpected line[0]: %+v", lines[0])
	}
	if lines[1].TimeMS != 12500 || lines[3].TimeMS != 65000 {
		t.Fatalf("multi-timestamp expansion failed: %+v", lines)
	}
}

func TestStoreLookupCacheAndPlainDegradation(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Query().Get("track_name") {
		case "Synced Song":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"syncedLyrics": "[00:01.00]Line one\n[00:04.50]Line two",
			})
		case "Plain Only":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"plainLyrics": "Unsynced text only",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	st := NewStore(dir)
	st.baseURL = srv.URL

	// 1. Synced track fetched once, then served from cache across new Store instances.
	payload, ok := st.Lookup(context.Background(), "Synced Song", "Artist A", 180000)
	if !ok || payload == nil || !payload.Synced || len(payload.Lines) != 2 {
		t.Fatalf("expected synced lyrics payload, got ok=%v payload=%+v", ok, payload)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", hits.Load())
	}

	st2 := NewStore(dir)
	st2.baseURL = srv.URL
	cached, ok := st2.GetByHash(payload.Hash)
	if !ok || cached == nil || len(cached.Lines) != 2 {
		t.Fatalf("expected disk-cached lyrics on fresh store, got ok=%v cached=%+v", ok, cached)
	}
	if hits.Load() != 1 {
		t.Fatalf("disk cache hit should not issue HTTP requests, hits=%d", hits.Load())
	}

	// 2. Plain-only track degrades gracefully and is negatively cached (no repeat HTTP hit).
	if p, found := st.Lookup(context.Background(), "Plain Only", "Artist B", 120000); found || p != nil {
		t.Fatalf("plain-only track must degrade to unavailable, got found=%v p=%+v", found, p)
	}
	if _, found := st.Lookup(context.Background(), "Plain Only", "Artist B", 120000); found {
		t.Fatal("negative cache lookup should stay unavailable")
	}
	if hits.Load() != 2 {
		t.Fatalf("negative cache should prevent repeat HTTP hits, got hits=%d", hits.Load())
	}
}
