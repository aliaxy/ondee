package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

// RenderAppIcon draws the canonical "Lueur Pane" (Ondee · Liquid Glass) application icon:
// a deep rain-night glass squircle with moonlight bloom, a frosted glass window pane,
// and a refractive crystal raindrop with specular and caustic highlights.
func RenderAppIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := float64(size) / 512.0

	for y := range size {
		for x := range size {
			// Map pixel center into canonical 512x512 icon space.
			sx := (float64(x) + 0.5) / scale
			sy := (float64(y) + 0.5) / scale

			// Outer macOS Tahoe squircle: [28..484], rx=104.
			outerD := roundedRectSDF(sx-256, sy-256, 228, 228, 104)
			edgeAA := 1.0 / scale
			if outerD > edgeAA {
				continue
			}
			outerAlpha := clamp01(0.5 - outerD/edgeAA)

			// 1. Deep nocturnal twilight-indigo diagonal gradient (#17335E -> #0E1E3B -> #070E1F).
			diagT := clamp01(((sx-28)*0.76 + (sy-28)*0.90) / (456.0 * 1.58))
			var r, g, b float64
			if diagT < 0.48 {
				u := diagT / 0.48
				r, g, b = lerp(23, 14, u), lerp(51, 30, u), lerp(94, 59, u)
			} else {
				u := (diagT - 0.48) / 0.52
				r, g, b = lerp(14, 7, u), lerp(30, 14, u), lerp(59, 31, u)
			}

			// 2. Top-left moonlight radial bloom (#7DD3FC).
			mDist := math.Hypot((sx-146)/292.0, (sy-110)/292.0)
			if mDist < 1.0 {
				w := (1.0 - mDist) * (1.0 - mDist) * 0.48
				r, g, b = blendRGB(r, g, b, 125, 211, 252, w)
			}

			// 3. Lower caustic light pool beneath the raindrop (#7DD3FC).
			cDist := math.Hypot((sx-256)/145.0, (sy-368)/76.0)
			if cDist < 1.0 {
				w := (1.0 - cDist) * (1.0 - cDist) * 0.42
				r, g, b = blendRGB(r, g, b, 125, 211, 252, w)
			}

			// 4. Floating frosted glass window pane: [108..404] x [102..410], rx=68.
			paneD := roundedRectSDF(sx-256, sy-256, 148, 154, 68)
			if paneD < edgeAA {
				paneCov := clamp01(0.5 - paneD/edgeAA)
				py := clamp01((sy - 102) / 308.0)
				px := clamp01((sx - 108) / 296.0)
				pt := clamp01(px*0.45 + py*0.55)
				if pt < 0.55 {
					r, g, b = blendRGB(r, g, b, 224, 242, 254, lerp(0.22, 0.08, pt/0.55)*paneCov)
				} else {
					r, g, b = blendRGB(r, g, b, 15, 23, 42, lerp(0.06, 0.28, (pt-0.55)/0.45)*paneCov)
				}

				// Subtle horizontal window mullion light line at y=256.
				if sx >= 124 && sx <= 388 {
					mullD := math.Abs(sy-256) - 1.6
					if mullD < edgeAA {
						mCov := clamp01(0.5 - mullD/edgeAA)
						r, g, b = blendRGB(r, g, b, 224, 242, 254, 0.14*mCov*paneCov)
					}
				}
			}

			// Frosted window pane top-lit specular border (stroke width ~5).
			paneRimD := math.Abs(paneD) - 2.6
			if paneRimD < edgeAA {
				rimCov := clamp01(0.5 - paneRimD/edgeAA)
				py := clamp01((sy - 102) / 308.0)
				rimA := lerp(0.72, 0.16, math.Pow(py, 0.85)) * rimCov
				r, g, b = blendRGB(r, g, b, 240, 249, 255, rimA)
			}

			// 5. Refractive crystal raindrop (smooth tangent teardrop, tip y=150, belly center y=294, R=72).
			dropD := teardropSDF(sx-256, 294-sy, 72, 3.0, 141)
			if dropD < edgeAA {
				dropCov := clamp01(0.5 - dropD/edgeAA)
				dy := clamp01((sy - 150) / 216.0)
				dx := clamp01((sx - 184) / 144.0)
				dt := clamp01(dx*0.32 + dy*0.68)

				var dr, dg, db float64
				switch {
				case dt < 0.36:
					u := dt / 0.36
					dr, dg, db = lerp(240, 147, u), lerp(249, 197, u), lerp(255, 253, u)
				case dt < 0.72:
					u := (dt - 0.36) / 0.36
					dr, dg, db = lerp(147, 56, u), lerp(197, 189, u), lerp(253, 248, u)
				default:
					u := (dt - 0.72) / 0.28
					dr, dg, db = lerp(56, 2, u), lerp(189, 132, u), lerp(248, 199, u)
				}

				// Inner optical meniscus luminance.
				innerD := teardropSDF(sx-256, 292-sy, 60, 2.5, 126)
				if innerD < 0 {
					iy := clamp01((sy - 164) / 190.0)
					menA := 0.42 * (1.0 - math.Sin(iy*math.Pi)*0.65)
					dr, dg, db = blendRGB(dr, dg, db, 244, 251, 255, menA)
				}

				// Crisp outer droplet highlight border.
				if dropD > -4.2 {
					edgeW := clamp01((dropD + 4.2) / 4.2)
					dr, dg, db = blendRGB(dr, dg, db, 240, 249, 255, 0.72*edgeW)
				}

				// Specular top-left crescent & pinpoint dot inside droplet.
				ang := math.Atan2(sy-294, sx-256)
				rad := math.Hypot(sx-256, sy-294)
				if ang > 2.65 || ang < -2.35 {
					// Normalize angle across pi boundary for left-upper arc.
					aNorm := ang
					if aNorm < 0 {
						aNorm += 2 * math.Pi
					}
					if aNorm >= 2.74 && aNorm <= 3.68 {
						arcDist := math.Abs(rad - 48.0)
						taper := math.Sin((aNorm - 2.74) / (3.68 - 2.74) * math.Pi)
						if arcDist < 6.0*taper+edgeAA {
							cCov := clamp01((6.0*taper - arcDist) / (edgeAA * 1.4))
							dr, dg, db = blendRGB(dr, dg, db, 255, 255, 255, 0.92*cCov)
						}
					}
				}
				dotD := math.Hypot(sx-228, sy-242) - 6.2
				if dotD < edgeAA {
					dCov := clamp01(0.5 - dotD/edgeAA)
					dr, dg, db = blendRGB(dr, dg, db, 255, 255, 255, 0.92*dCov)
				}

				// Bottom caustic glow crescent inside droplet.
				if ang >= 0.95 && ang <= 2.19 {
					causticArc := math.Abs(rad - 54.0)
					taper := math.Sin((ang - 0.95) / (2.19 - 0.95) * math.Pi)
					if causticArc < 4.5*taper+edgeAA {
						cCov := clamp01((4.5*taper - causticArc) / (edgeAA * 1.4))
						dr, dg, db = blendRGB(dr, dg, db, 224, 242, 254, 0.85*cCov)
					}
				}

				r, g, b = blendRGB(r, g, b, dr, dg, db, dropCov)
			}

			// 6. Razor-sharp outer glass squircle specular rim (top bright, bottom subtle dark).
			if outerD > -5.5 {
				rimCov := clamp01((outerD + 5.5) / 5.5)
				ny := clamp01((sy - 28) / 456.0)
				if ny < 0.55 {
					r, g, b = blendRGB(r, g, b, 224, 242, 254, lerp(0.62, 0.14, ny/0.55)*rimCov)
				} else {
					r, g, b = blendRGB(r, g, b, 2, 6, 23, lerp(0.10, 0.48, (ny-0.55)/0.45)*rimCov)
				}
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(clamp255(r)),
				G: uint8(clamp255(g)),
				B: uint8(clamp255(b)),
				A: uint8(clamp255(outerAlpha * 255)),
			})
		}
	}
	return img
}

// buildTemplateIconPNG renders a crisp 22x22 monochrome rain-window template glyph
// for the macOS menu bar.
func buildTemplateIconPNG() []byte {
	const size = 22
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			px := float64(x) + 0.5
			py := float64(y) + 0.5
			// Rounded window frame outline + crisp central raindrop.
			frameD := math.Abs(roundedRectSDF(px-11, py-11, 7.8, 7.8, 3.6)) - 0.85
			dropD := teardropSDF(px-11, 13.4-py, 3.3, 0.35, 6.2)
			cov := math.Max(clamp01(0.5-frameD), clamp01(0.5-dropD))
			if cov > 0.02 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(clamp255(cov * 255))})
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// buildWindowsIconICO renders a 32x32 Lueur Pane tray icon encoded as a
// Windows .ico container with a 32-bit BGRA DIB and 1-bit AND mask.
func buildWindowsIconICO() []byte {
	return encodeICO32(RenderAppIcon(32))
}

func roundedRectSDF(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - bx + r
	qy := math.Abs(py) - by + r
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

// teardropSDF computes an exact C1-smooth uneven-capsule signed distance with belly radius r1 at
// (0, 0) and rounded apex radius r2 at (0, h).
func teardropSDF(px, py, r1, r2, h float64) float64 {
	ax := math.Abs(px)
	b := (r1 - r2) / h
	a := math.Sqrt(math.Max(0, 1.0-b*b))
	k := ax*(-b) + py*a
	if k < 0 {
		return math.Hypot(ax, py) - r1
	}
	if k > a*h {
		return math.Hypot(ax, py-h) - r2
	}
	return ax*a + py*b - r1
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func blendRGB(r, g, b, sr, sg, sb, alpha float64) (float64, float64, float64) {
	a := clamp01(alpha)
	return r*(1-a) + sr*a, g*(1-a) + sg*a, b*(1-a) + sb*a
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

func clamp255(v float64) float64 {
	return math.Max(0, math.Min(255, math.Round(v)))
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
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biCompression (BI_RGB)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(xorBytes+andBytes)) //nolint:gosec // G115: fixed 32x32 pixel data size
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                  // biXPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                  // biYPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biClrUsed
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biClrImportant

	// XOR pixel data (bottom-up BGRA).
	for y := h - 1; y >= 0; y-- {
		for x := range w {
			c := img.NRGBAAt(x, y)
			buf.WriteByte(c.B)
			buf.WriteByte(c.G)
			buf.WriteByte(c.R)
			buf.WriteByte(c.A)
		}
	}

	// 1-bit AND mask (bottom-up, 1 = transparent, 0 = opaque).
	for y := h - 1; y >= 0; y-- {
		row := make([]byte, maskStride)
		for x := range w {
			if img.NRGBAAt(x, y).A < 128 {
				row[x/8] |= 1 << (7 - uint(x%8))
			}
		}
		buf.Write(row)
	}

	return buf.Bytes()
}
