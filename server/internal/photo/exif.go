package photo

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

// readJPEGEXIFOrientation extracts the TIFF IFD0 Orientation tag (1..8) from raw JPEG bytes.
// Returns 1 (normal) if no EXIF orientation tag is present.
func readJPEGEXIFOrientation(raw []byte) int {
	if len(raw) < 12 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(raw) {
		if raw[pos] != 0xFF {
			return 1
		}
		for pos < len(raw) && raw[pos] == 0xFF {
			pos++
		}
		if pos >= len(raw) {
			return 1
		}
		marker := raw[pos]
		pos++
		if marker == 0xD9 || marker == 0xDA { // EOI or SOS
			return 1
		}
		if pos+2 > len(raw) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(raw[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(raw) {
			return 1
		}
		if marker == 0xE1 && segLen >= 14 {
			seg := raw[pos+2 : pos+segLen]
			if bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
				if orient := parseTIFFOrientation(seg[6:]); orient >= 1 && orient <= 8 {
					return orient
				}
			}
		}
		pos += segLen
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch {
	case tiff[0] == 'I' && tiff[1] == 'I':
		bo = binary.LittleEndian
	case tiff[0] == 'M' && tiff[1] == 'M':
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < 8 || ifdOff+2 > len(tiff) {
		return 1
	}
	count := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	entryBase := ifdOff + 2
	for i := range count {
		off := entryBase + i*12
		if off+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[off : off+2])
		if tag == 0x0112 { // Orientation
			typ := bo.Uint16(tiff[off+2 : off+4])
			if typ == 3 { // SHORT
				return int(bo.Uint16(tiff[off+8 : off+10]))
			}
		}
	}
	return 1
}

// applyEXIFOrientation transforms src according to EXIF Orientation (1..8) into an *image.RGBA
// flattened over a dark panel background so transparent PNGs/GIFs encode cleanly to JPEG.
func applyEXIFOrientation(src image.Image, orient int) *image.RGBA {
	b := src.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}

	outW, outH := w, h
	if orient >= 5 && orient <= 8 {
		outW, outH = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
	const bgR, bgG, bgB = 13, 17, 26 // Ondee dark card background #0D111A

	for sy := range h {
		for sx := range w {
			dx, dy := mapEXIFCoord(sx, sy, w, h, orient)
			r16, g16, b16, a16 := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
			a := a16 >> 8
			r := r16 >> 8
			g := g16 >> 8
			bl := b16 >> 8
			if a < 255 {
				inv := 255 - a
				r = min(r+(bgR*inv)/255, 255)
				g = min(g+(bgG*inv)/255, 255)
				bl = min(bl+(bgB*inv)/255, 255)
			}
			//nolint:gosec // values are clamped to [0, 255]
			dst.SetRGBA(dx, dy, color.RGBA{R: uint8(r), G: uint8(g), B: uint8(bl), A: 255})
		}
	}
	return dst
}

func mapEXIFCoord(sx, sy, w, h, orient int) (dx, dy int) {
	switch orient {
	case 2: // flip horizontal
		return w - 1 - sx, sy
	case 3: // rotate 180
		return w - 1 - sx, h - 1 - sy
	case 4: // flip vertical
		return sx, h - 1 - sy
	case 5: // transpose
		return sy, sx
	case 6: // rotate 90 CW
		return h - 1 - sy, sx
	case 7: // transverse
		return h - 1 - sy, w - 1 - sx
	case 8: // rotate 270 CW
		return sy, w - 1 - sx
	default:
		return sx, sy
	}
}
