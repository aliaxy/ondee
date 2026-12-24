// Command gen-icns renders the ondee macOS .icns application icon (256x256 + 512x512 PNG chunks)
// in pure Go so macOS ondee.app bundles can be packaged identically on Linux CI and macOS.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	outPath := flag.String("o", "ondee.icns", "output .icns file path")
	flag.Parse()

	png256, err := renderIconPNG(256)
	if err != nil {
		fmt.Fprintf(os.Stderr, "render 256px icon: %v\n", err)
		os.Exit(1)
	}
	png512, err := renderIconPNG(512)
	if err != nil {
		fmt.Fprintf(os.Stderr, "render 512px icon: %v\n", err)
		os.Exit(1)
	}

	var body bytes.Buffer
	writeChunk(&body, "ic08", png256)
	writeChunk(&body, "ic09", png512)

	var icns bytes.Buffer
	icns.WriteString("icns")
	_ = binary.Write(&icns, binary.BigEndian, uint32(8+body.Len())) //nolint:gosec // bounded icon buffer
	icns.Write(body.Bytes())

	if err := os.WriteFile(*outPath, icns.Bytes(), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *outPath, err)
		os.Exit(1)
	}
}

func writeChunk(dst *bytes.Buffer, fourCC string, payload []byte) {
	dst.WriteString(fourCC)
	_ = binary.Write(dst, binary.BigEndian, uint32(8+len(payload))) //nolint:gosec // bounded chunk payload
	dst.Write(payload)
}

// renderIconPNG draws a calm, restrained Liquid Glass macOS squircle with a moonlight window pane
// and two clean telemetry light bars.
func renderIconPNG(size int) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	margin := s * 0.08
	inner := s - 2*margin
	radius := inner * 0.225

	for y := range size {
		for x := range size {
			fx := float64(x) + 0.5
			fy := float64(y) + 0.5
			d := roundedRectSDF(fx-s/2, fy-s/2, inner/2, inner/2, radius)
			if d > 1.0 {
				continue
			}
			alpha := clamp01(0.5 - d)
			ny := clamp01((fy - margin) / inner)
			nx := clamp01((fx - margin) / inner)

			// Calm rain-night blue-slate gradient with soft top-left moonlight wash.
			glow := math.Exp(-((nx-0.25)*(nx-0.25) + (ny-0.18)*(ny-0.18)) / 0.22)
			r := lerp(11, 22, 1-ny) + glow*32
			g := lerp(16, 33, 1-ny) + glow*54
			b := lerp(28, 56, 1-ny) + glow*82

			// Subtle 1px-equivalent top specular glass rim.
			if d > -s*0.012 && ny < 0.55 {
				rim := (1.0 - ny/0.55) * 0.32
				r = lerp(r, 224, rim)
				g = lerp(g, 242, rim)
				b = lerp(b, 254, rim)
			}

			// Inner frosted glass panel frame.
			pd := roundedRectSDF(fx-s/2, fy-s*0.47, inner*0.33, inner*0.23, inner*0.07)
			if pd < 0 {
				r = lerp(r, 28, 0.45)
				g = lerp(g, 41, 0.45)
				b = lerp(b, 66, 0.45)
				if pd > -s*0.012 {
					r = lerp(r, 186, 0.35)
					g = lerp(g, 230, 0.35)
					b = lerp(b, 253, 0.35)
				}
			}

			// Two soft moonlight metric pills inside the glass frame.
			bar1 := roundedRectSDF(fx-s*0.45, fy-s*0.42, inner*0.18, inner*0.032, inner*0.032)
			if bar1 < 0 {
				r, g, b = 125, 211, 252
			}
			bar2 := roundedRectSDF(fx-s*0.49, fy-s*0.52, inner*0.22, inner*0.032, inner*0.032)
			if bar2 < 0 {
				r, g, b = 52, 211, 153
			}

			// Desk stand pill below the panel.
			stand := roundedRectSDF(fx-s/2, fy-s*0.77, inner*0.16, inner*0.022, inner*0.022)
			if stand < 0 {
				r, g, b = 148, 179, 218
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(clamp255(r)),
				G: uint8(clamp255(g)),
				B: uint8(clamp255(b)),
				A: uint8(clamp255(alpha * 255)),
			})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func roundedRectSDF(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - bx + r
	qy := math.Abs(py) - by + r
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

func clamp255(v float64) float64 {
	return math.Max(0, math.Min(255, math.Round(v)))
}
