package platform

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"
)

func makeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 12, G: 180, B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestIconCachePutGetAndMemo(t *testing.T) {
	cache, err := NewIconCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}

	if _, err := cache.PutPNG([]byte("not-a-png")); !errors.Is(err, ErrInvalidPNG) {
		t.Fatalf("expected ErrInvalidPNG, got %v", err)
	}

	raw := makeTestPNG(t)
	h1, err := cache.PutPNG(raw)
	if err != nil {
		t.Fatalf("PutPNG(1): %v", err)
	}
	h2, err := cache.PutPNG(raw)
	if err != nil {
		t.Fatalf("PutPNG(2): %v", err)
	}
	if h1 != h2 || len(h1) != 16 {
		t.Fatalf("unexpected hash: h1=%q h2=%q", h1, h2)
	}

	got, err := cache.GetPNG(h1)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("GetPNG mismatch: err=%v len=%d", err, len(got))
	}

	if _, err := cache.GetPNG("../etc/passwd"); !errors.Is(err, ErrInvalidIconHash) {
		t.Fatalf("expected ErrInvalidIconHash for traversal, got %v", err)
	}
	if _, err := cache.GetPNG("0123456789abcdef"); !errors.Is(err, ErrIconNotFound) {
		t.Fatalf("expected ErrIconNotFound, got %v", err)
	}

	mt := time.Now().UTC().Truncate(time.Second)
	cache.RememberSource("/Applications/Test.app", mt, h1)
	if gotHash, ok := cache.LookupSource("/Applications/Test.app", mt); !ok || gotHash != h1 {
		t.Fatalf("LookupSource failed: ok=%v hash=%q", ok, gotHash)
	}
	if _, ok := cache.LookupSource("/Applications/Test.app", mt.Add(time.Second)); ok {
		t.Fatal("expected stale mtime to miss memo cache")
	}
}
