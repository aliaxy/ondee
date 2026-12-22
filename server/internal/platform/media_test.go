package platform

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestMediaArtCacheAndAppCleaning(t *testing.T) {
	cache := newMediaArtCache()
	src := image.NewRGBA(image.Rect(0, 0, 200, 120))
	for y := range 120 {
		for x := range 200 {
			src.SetRGBA(x, y, color.RGBA{R: 52, G: 211, B: 153, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	hash, err := cache.PutRaw("Spotify|Track|Artist", buf.Bytes())
	if err != nil || hash == "" {
		t.Fatalf("PutRaw = (%q, %v)", hash, err)
	}
	if got, ok := cache.LookupTrack("Spotify|Track|Artist"); !ok || got != hash {
		t.Fatalf("LookupTrack = (%q, %v), want %q", got, ok, hash)
	}
	jpgBytes, ok := cache.Get(hash)
	if !ok {
		t.Fatal("expected cached jpeg bytes")
	}
	dec, err := jpeg.Decode(bytes.NewReader(jpgBytes))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	if dec.Bounds().Dx() != mediaArtSize || dec.Bounds().Dy() != mediaArtSize {
		t.Fatalf("expected %dx%d square art, got %dx%d", mediaArtSize, mediaArtSize, dec.Bounds().Dx(), dec.Bounds().Dy())
	}

	if got := cleanMediaAppName("SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify"); got != "Spotify" {
		t.Fatalf("cleanMediaAppName spotify = %q", got)
	}
	if got := cleanMediaAppName("chrome.exe"); got != "Chrome" {
		t.Fatalf("cleanMediaAppName chrome = %q", got)
	}
}
