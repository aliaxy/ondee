package photo

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPhotoManagerManifestDownscaleCacheAndSecurity(t *testing.T) {
	photoDir := t.TempDir()
	cacheDir := t.TempDir()

	// Write an 800x600 PNG image + a non-image file that should be ignored.
	src := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := range 600 {
		for x := range 800 {
			src.SetRGBA(x, y, color.RGBA{R: 56, G: 189, B: 248, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(photoDir, "sample.png"), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(photoDir, "notes.txt"), []byte("ignore me"), 0o600); err != nil {
		t.Fatalf("write txt: %v", err)
	}

	mgr, err := NewManager(cacheDir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	count, err := mgr.CheckDir(photoDir)
	if err != nil || count != 1 {
		t.Fatalf("CheckDir = (%d, %v), want (1, nil)", count, err)
	}

	items, errMsg := mgr.Manifest(photoDir)
	if errMsg != "" || len(items) != 1 {
		t.Fatalf("Manifest = (%+v, %q)", items, errMsg)
	}

	jpgBytes, err := mgr.GetJPEG(items[0].Hash)
	if err != nil {
		t.Fatalf("GetJPEG: %v", err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(jpgBytes))
	if err != nil {
		t.Fatalf("decode cached jpeg: %v", err)
	}
	b := decoded.Bounds()
	if b.Dx() != 400 || b.Dy() != 300 {
		t.Fatalf("expected downscaled 400x300, got %dx%d", b.Dx(), b.Dy())
	}

	// Path traversal or unknown hashes must be rejected.
	if _, err := mgr.GetJPEG("../etc/passwd"); err == nil {
		t.Fatal("expected invalid hash error for traversal attempt")
	}
	if _, err := mgr.GetJPEG("0123456789abcdef"); err == nil {
		t.Fatal("expected not found for unknown hash")
	}
}

func TestEXIFOrientationRotate90CW(t *testing.T) {
	// Build a minimal JPEG with an APP1 Exif Orientation=6 (Rotate 90 CW) segment.
	src := image.NewRGBA(image.Rect(0, 0, 40, 20))
	src.SetRGBA(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var base bytes.Buffer
	if err := jpeg.Encode(&base, src, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	raw := base.Bytes()

	// Construct little-endian TIFF header + 1 IFD0 entry for tag 0x0112 = 6.
	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(42))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(8))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(1))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x0112))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(3)) // SHORT
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(6)) // Rotate 90 CW
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(0))

	var app1 bytes.Buffer
	app1.Write([]byte{0xFF, 0xE1})
	segPayload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	_ = binary.Write(&app1, binary.BigEndian, uint16(len(segPayload)+2))
	app1.Write(segPayload)

	withExif := make([]byte, 0, len(raw)+app1.Len())
	withExif = append(withExif, raw[:2]...)
	withExif = append(withExif, app1.Bytes()...)
	withExif = append(withExif, raw[2:]...)

	if got := readJPEGEXIFOrientation(withExif); got != 6 {
		t.Fatalf("readJPEGEXIFOrientation = %d, want 6", got)
	}
	outBytes, err := decodeAndDownscaleJPEG(withExif, MaxPhotoDimension)
	if err != nil {
		t.Fatalf("decodeAndDownscaleJPEG: %v", err)
	}
	dec, err := jpeg.Decode(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatalf("decode rotated jpeg: %v", err)
	}
	if dec.Bounds().Dx() != 20 || dec.Bounds().Dy() != 40 {
		t.Fatalf("expected 90-CW rotated 20x40, got %dx%d", dec.Bounds().Dx(), dec.Bounds().Dy())
	}
}
