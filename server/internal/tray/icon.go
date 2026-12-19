package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// buildTemplateIconPNG renders a crisp 22x22 monochrome desk-panel template glyph
// for the macOS menu bar.
func buildTemplateIconPNG() []byte {
	const size = 22
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{R: 0, G: 0, B: 0, A: 255}

	// Outer display bezel (x: 2..19, y: 4..15).
	for x := 2; x <= 19; x++ {
		img.SetNRGBA(x, 4, ink)
		img.SetNRGBA(x, 5, ink)
		img.SetNRGBA(x, 14, ink)
		img.SetNRGBA(x, 15, ink)
	}
	for y := 4; y <= 15; y++ {
		img.SetNRGBA(2, y, ink)
		img.SetNRGBA(3, y, ink)
		img.SetNRGBA(18, y, ink)
		img.SetNRGBA(19, y, ink)
	}
	// Two metric bars inside display.
	for x := 6; x <= 12; x++ {
		img.SetNRGBA(x, 8, ink)
		img.SetNRGBA(x, 9, ink)
	}
	for x := 6; x <= 15; x++ {
		img.SetNRGBA(x, 11, ink)
		img.SetNRGBA(x, 12, ink)
	}
	// Stand neck and base.
	for x := 7; x <= 14; x++ {
		img.SetNRGBA(x, 18, ink)
		img.SetNRGBA(x, 19, ink)
	}
	img.SetNRGBA(10, 16, ink)
	img.SetNRGBA(11, 16, ink)
	img.SetNRGBA(10, 17, ink)
	img.SetNRGBA(11, 17, ink)

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// buildWindowsIconICO renders a 32x32 high-contrast desk-panel icon encoded as
// a Windows .ico container with a 32-bit BGRA DIB and 1-bit AND mask.
func buildWindowsIconICO() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	border := color.NRGBA{R: 226, G: 232, B: 240, A: 255} // light slate bezel
	screen := color.NRGBA{R: 15, G: 23, B: 42, A: 255}    // dark navy interior
	barA := color.NRGBA{R: 56, G: 189, B: 248, A: 255}    // sky blue metric bar
	barB := color.NRGBA{R: 52, G: 211, B: 153, A: 255}    // emerald metric bar
	stand := color.NRGBA{R: 203, G: 213, B: 225, A: 255}  // stand

	// Display bezel (x: 2..29, y: 4..23) and interior screen (x: 5..26, y: 7..20).
	fillRect(img, 2, 4, 29, 23, border)
	fillRect(img, 5, 7, 26, 20, screen)

	// Metric bars inside display.
	fillRect(img, 8, 10, 19, 12, barA)
	fillRect(img, 8, 15, 23, 17, barB)

	// Stand neck and base.
	fillRect(img, 14, 24, 17, 26, stand)
	fillRect(img, 9, 27, 22, 29, stand)

	return encodeICO32(img)
}

func fillRect(img *image.NRGBA, x0, y0, x1, y1 int, c color.NRGBA) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func encodeICO32(img *image.NRGBA) []byte {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()

	xorBytes := w * h * 4
	maskStride := ((w + 31) / 32) * 4
	andBytes := maskStride * h
	dibSize := 40 + xorBytes + andBytes

	var buf bytes.Buffer
	buf.Grow(6 + 16 + dibSize)

	// ICONDIR (6 bytes).
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // type = ICO
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // count = 1

	// ICONDIRENTRY (16 bytes).
	buf.WriteByte(byte(w & 0xff))
	buf.WriteByte(byte(h & 0xff))
	buf.WriteByte(0)                                             // color count
	buf.WriteByte(0)                                             // reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))       // color planes
	_ = binary.Write(&buf, binary.LittleEndian, uint16(32))      // bits per pixel
	_ = binary.Write(&buf, binary.LittleEndian, uint32(dibSize)) //nolint:gosec // G115: fixed 32x32 icon DIB size
	_ = binary.Write(&buf, binary.LittleEndian, uint32(6+16))    // image offset

	// BITMAPINFOHEADER (40 bytes).
	_ = binary.Write(&buf, binary.LittleEndian, uint32(40))                // biSize
	_ = binary.Write(&buf, binary.LittleEndian, int32(w))                  //nolint:gosec // G115: fixed 32x32 icon width
	_ = binary.Write(&buf, binary.LittleEndian, int32(h*2))                //nolint:gosec // G115: ICO DIB height is 2*h (XOR+AND)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))                 // biPlanes
	_ = binary.Write(&buf, binary.LittleEndian, uint16(32))                // biBitCount
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // uncompressed BI_RGB
	_ = binary.Write(&buf, binary.LittleEndian, uint32(xorBytes+andBytes)) //nolint:gosec // G115: fixed 32x32 icon payload size
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                  // biXPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                  // biYPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biClrUsed
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biClrImportant

	// XOR color bitmap (bottom-up BGRA).
	for y := h - 1; y >= 0; y-- {
		for x := range w {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}

	// AND mask (bottom-up 1-bit per pixel, 1 = transparent).
	row := make([]byte, maskStride)
	for y := h - 1; y >= 0; y-- {
		clear(row)
		for x := range w {
			if img.NRGBAAt(x, y).A == 0 {
				row[x/8] |= 1 << (7 - uint(x%8))
			}
		}
		buf.Write(row)
	}

	return buf.Bytes()
}
