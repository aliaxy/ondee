package tray

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestTrayIconGenerators(t *testing.T) {
	pngBytes := buildTemplateIconPNG()
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode template icon: %v", err)
	}
	if img.Bounds().Dx() != 22 || img.Bounds().Dy() != 22 {
		t.Fatalf("unexpected template icon size: %v", img.Bounds())
	}

	icoBytes := buildWindowsIconICO()
	const expectedDIBSize = 40 + 32*32*4 + 32*4
	if len(icoBytes) != 6+16+expectedDIBSize {
		t.Fatalf("unexpected ICO size: got %d want %d", len(icoBytes), 6+16+expectedDIBSize)
	}
	if binary.LittleEndian.Uint16(icoBytes[0:2]) != 0 ||
		binary.LittleEndian.Uint16(icoBytes[2:4]) != 1 ||
		binary.LittleEndian.Uint16(icoBytes[4:6]) != 1 {
		t.Fatalf("invalid ICONDIR header: %x", icoBytes[:6])
	}
	if icoBytes[6] != 32 || icoBytes[7] != 32 {
		t.Fatalf("unexpected ICO entry dimensions: %dx%d", icoBytes[6], icoBytes[7])
	}
	if gotSize := binary.LittleEndian.Uint32(icoBytes[14:18]); gotSize != expectedDIBSize {
		t.Fatalf("dwBytesInRes = %d, want %d", gotSize, expectedDIBSize)
	}
	if gotOff := binary.LittleEndian.Uint32(icoBytes[18:22]); gotOff != 22 {
		t.Fatalf("dwImageOffset = %d, want 22", gotOff)
	}
	if biSize := binary.LittleEndian.Uint32(icoBytes[22:26]); biSize != 40 {
		t.Fatalf("biSize = %d, want 40", biSize)
	}
	if biHeight := int32(binary.LittleEndian.Uint32(icoBytes[30:34])); biHeight != 64 {
		t.Fatalf("biHeight = %d, want 64", biHeight)
	}
}
