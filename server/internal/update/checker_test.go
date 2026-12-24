package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	if CompareSemver("0.6.0", "0.7.0") >= 0 {
		t.Fatal("0.6.0 should be < 0.7.0")
	}
	if CompareSemver("v0.7.0", "0.7.0") != 0 {
		t.Fatal("v0.7.0 should equal 0.7.0")
	}
	if CompareSemver("0.7.0-dev", "0.7.0") >= 0 {
		t.Fatal("0.7.0-dev should be < 0.7.0")
	}
	if CompareSemver("0.7.1", "0.7.0") <= 0 {
		t.Fatal("0.7.1 should be > 0.7.0")
	}
}

func TestCheckerCachingAndAndroidLag(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.7.0",
			"html_url": "https://github.com/aliaxy/ondee/releases/tag/v0.7.0",
		})
	}))
	defer srv.Close()

	dir := t.TempDir()
	ch := NewChecker(dir, "0.6.0")
	ch.releaseURL = srv.URL

	res1 := ch.Check(context.Background(), false, map[string]string{"lx04": "0.6.0"})
	if !res1.UpdateAvailable || res1.LatestVersion != "0.7.0" || !res1.AndroidOutdated {
		t.Fatalf("unexpected first check result: %+v", res1)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", hits.Load())
	}

	// Second non-forced check hits local disk cache (zero HTTP traffic).
	res2 := ch.Check(context.Background(), false, map[string]string{"lx04": "0.7.0"})
	if !res2.FromCache || res2.AndroidOutdated {
		t.Fatalf("expected cached check with up-to-date Android client: %+v", res2)
	}
	if hits.Load() != 1 {
		t.Fatalf("cache hit must not call GitHub API, hits=%d", hits.Load())
	}

	// Forced check refreshes from server.
	_ = ch.Check(context.Background(), true, nil)
	if hits.Load() != 2 {
		t.Fatalf("forced check should hit API, hits=%d", hits.Load())
	}
}
